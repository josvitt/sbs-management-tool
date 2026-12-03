'use strict';

// Phones and power (switch-phonepower.js) against a fake SNMP session,
// seeded with what .253 (C1300-24MGP-4X, 4.1.9.92) answered on 3 Dec 2026:
// PoE group 1 poeBT, class limit, next-port disconnect, legacy and inrush
// test enabled, 375 W with 13 W in use, threshold 95 %; group 2 nonPoe.
// Voice update mode auto, no policies made, ports 23 and 24 advertising
// voice on VLAN 11, priority 5, DSCP 46, tagged.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const pp = require('../switch-phonepower');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const gauge = (n) => [T.Gauge, n];

function sample() {
  const v = {};
  const RL = pp.RL_PSE;
  for (const [c, x] of [[4, 7], [5, 2], [6, 5], [7, 1], [8, 49], [9, 0], [10, 0]]) v[RL + '.' + c + '.1'] = int(x);
  for (const [c, x] of [[4, 4], [5, 0], [6, 0], [7, 0], [8, 32767], [9, 0], [10, 0]]) v[RL + '.' + c + '.2'] = int(x);
  v[pp.PSE + '.2.1'] = gauge(375); v[pp.PSE + '.3.1'] = int(1); v[pp.PSE + '.4.1'] = gauge(13); v[pp.PSE + '.5.1'] = int(95);
  v[pp.PSE + '.2.2'] = gauge(1); v[pp.PSE + '.3.2'] = int(3); v[pp.PSE + '.4.2'] = gauge(0); v[pp.PSE + '.5.2'] = int(95);
  v[pp.MED_VOICE_MODE] = int(1);
  for (const port of [23, 24]) {
    const at = (c) => pp.MED_ADVERTISED + '.' + c + '.' + port + '.2.64.0';
    v[at(2)] = int(11); v[at(3)] = int(5); v[at(4)] = int(46); v[at(5)] = int(2); v[at(6)] = int(1);
  }
  return v;
}

// The switch as an agent: createAndGo or active makes a row active,
// createAndWait leaves it notReady, destroy removes it; hooks.refuse can
// refuse a form.
function agent(v, refuse) {
  const P = pp.MED_POLICY;
  return {
    refuse,
    afterSet(vbs, values) {
      for (const vb of vbs) {
        if (!vb.oid.startsWith(P + '.9.')) continue;
        const n = vb.oid.slice(P.length + 3);
        if (vb.value === 6) { for (const k of Object.keys(values)) if (k.startsWith(P + '.') && k.endsWith('.' + n) && k.split('.').length === P.split('.').length + 2) delete values[k]; continue; }
        values[vb.oid] = int(vb.value === 5 ? 3 : 1);
        if (!values[P + '.8.' + n]) values[P + '.8.' + n] = [T.OctetString, Buffer.alloc(0)];
      }
    }
  };
}

test('readPhonePower reads the PoE group, the voice mode and what ports advertise, as .253 answered', async () => {
  const r = await pp.readPhonePower(fakeSession(sample()));
  assert.deepEqual(r.poe, [{ group: 1, mode: 'class', disconnect: 'next-port', legacy: true, inrushTest: true, guardBandW: 2,
    temperatureC: 49, powerW: 375, status: 'on', usedW: 13, thresholdPct: 95 }]);
  assert.equal(r.voiceAuto, true);
  assert.deepEqual(r.policies, []);
  assert.deepEqual(r.advertised.map((a) => [a.port, a.app, a.vlan, a.priority, a.dscp, a.tagged]), [[23, 'voice', 11, 5, 46, true], [24, 'voice', 11, 5, 46, true]]);
});

test('a PortList puts port 1 in the top bit of the first octet', () => {
  assert.equal(pp.encodePortList([1, 4, 9]).toString('hex'), '9080');
  assert.equal(pp.encodePortList([]).length, 0);
  assert.deepEqual(pp.decodePortList(Buffer.from('9080', 'hex')), [1, 4, 9]);
  assert.deepEqual(pp.appsOfBits([0x40, 0x00]), ['voice']);
  assert.throws(() => pp.encodePortList([0]), /A port must be/);
});

test('the PoE settings go in one PDU and read back', async () => {
  const s = fakeSession(sample());
  const r = await pp.setPoeMain(s, 1, { mode: 'port', legacy: false, thresholdPct: 90 });
  assert.equal(r.via, 'one PDU');
  assert.deepEqual(s.sets[0].map((x) => [x.oid, x.value]), [[pp.RL_PSE + '.6.1', 0], [pp.RL_PSE + '.10.1', 1], [pp.PSE + '.5.1', 90]]);
  const now = (await pp.readPoeMain(s))[0];
  assert.equal(now.mode, 'port');
  assert.equal(now.legacy, false);
  assert.equal(now.thresholdPct, 90);
});

test('PoE settings out of range are refused before any SET', async () => {
  const s = fakeSession(sample());
  await assert.rejects(pp.setPoeMain(s, 1, { mode: 'huge' }), /mode must be port, class or max/);
  await assert.rejects(pp.setPoeMain(s, 1, { thresholdPct: 100 }), /The usage threshold is 1 to 99/);
  await assert.rejects(pp.setPoeMain(s, 1, {}), /Nothing to change/);
  assert.equal(s.sets.length, 0);
});

test('the voice mode is set and read back', async () => {
  const s = fakeSession(sample());
  assert.deepEqual(await pp.setVoiceAuto(s, false), { voiceAuto: false });
  assert.deepEqual(s.sets[0], [{ oid: pp.MED_VOICE_MODE, type: T.Integer, value: 0 }]);
});

test('a policy is made with every column and createAndGo in one PDU, then deleted', async () => {
  const v = sample();
  v[pp.MED_VOICE_MODE] = int(0);
  const s = fakeSession(v, agent(v));
  const r = await pp.addPolicy(s, { number: 32, app: 'voice', vlan: 11, priority: 5, dscp: 46, tagged: true, ports: [4] });
  assert.equal(r.via, 'createAndGo with every column');
  const P = pp.MED_POLICY;
  assert.deepEqual(s.sets[0].map((x) => x.oid), [2, 3, 4, 5, 7, 8, 9].map((c) => P + '.' + c + '.32'));
  assert.equal(s.sets[0][6].value, 4);
  const got = (await pp.readPolicies(s))[0];
  assert.deepEqual(got, { number: 32, app: 'voice', vlan: 11, priority: 5, dscp: 46, unknown: null, tagged: true, active: true, ports: [4] });
  await assert.rejects(pp.addPolicy(s, { number: 32, app: 'voice' }), /already exists/);
  assert.deepEqual(await pp.deletePolicy(s, 32), { number: 32, deleted: true, via: 'ports off, then destroy', refused: [] });
  assert.deepEqual(await pp.readPolicies(s), []);
});

test('a switch that refuses createAndGo with columns gets createAndWait, the columns, then active', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v, (vbs) => (vbs.some((x) => x.oid.startsWith(pp.MED_POLICY + '.9.') && x.value === 4) ? 'inconsistentValue' : null)));
  const r = await pp.addPolicy(s, { number: 7, app: 'videoconferencing', vlan: 20, priority: 4, dscp: 34, tagged: false, ports: [] });
  assert.equal(r.via, 'createAndWait, the columns, then active');
  assert.equal(r.refused.length, 1);
  assert.equal((await pp.readPolicies(s))[0].app, 'videoconferencing');
});

test('a policy changes in place and is checked before any SET', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  v[pp.MED_VOICE_MODE] = int(0);
  await pp.addPolicy(s, { number: 3, app: 'voice', vlan: 11, priority: 5, dscp: 46, tagged: true, ports: [23, 24] });
  const r = await pp.changePolicy(s, { number: 3, app: 'voice', vlan: 12, priority: 5, dscp: 46, tagged: true, ports: [23] });
  assert.equal(r.via, 'ports off, the values, then the ports');
  const got = (await pp.readPolicies(s))[0];
  assert.equal(got.vlan, 12);
  assert.deepEqual(got.ports, [23]);
  const n = s.sets.length;
  await assert.rejects(pp.changePolicy(s, { number: 4, app: 'voice' }), /does not exist/);
  await assert.rejects(pp.addPolicy(s, { number: 5, app: 'fax' }), /app must be one of/);
  await assert.rejects(pp.addPolicy(s, { number: 5, app: 'voice', vlan: 4095 }), /The VLAN is 0 to 4094/);
  assert.equal(s.sets.length, n);
});

test('a policy number past 32, or a voice policy while voice follows the voice VLAN, is refused before any SET', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  await assert.rejects(pp.addPolicy(s, { number: 33, app: 'streamingVideo' }), /The policy number is 1 to 32/);
  await assert.rejects(pp.addPolicy(s, { number: 1, app: 'voice', vlan: 11 }), /voice policy from the voice VLAN turned off/);
  assert.equal(s.sets.length, 0);
  const r = await pp.addPolicy(s, { number: 1, app: 'voiceSignaling', vlan: 11, priority: 5, dscp: 24, tagged: true, ports: [23] });
  assert.equal(r.via, 'createAndGo with every column');
});

// .253 answered genErr to any change of a policy on a port, and to a
// destroy of one, and took both with the ports taken off first. Modelled here as: only taking the ports off, alone, is
// taken while the row has ports.
function attachedAgent(v) {
  const P = pp.MED_POLICY;
  const a = agent(v, (vbs) => {
    for (const vb of vbs) {
      const m = /\.(\d+)\.(\d+)$/.exec(vb.oid.slice(P.length));
      if (!vb.oid.startsWith(P + '.') || !m) continue;
      const n = m[2], ports = v[P + '.8.' + n];
      const attached = ports && Buffer.isBuffer(ports[1]) && ports[1].some((b) => b);
      const portsOff = vbs.length === 1 && m[1] === '8' && Buffer.isBuffer(vb.value) && !vb.value.some((b) => b);
      if (attached && v[P + '.9.' + n] && !portsOff) return 'genErr';
    }
    return null;
  });
  return a;
}

test('a policy on a port is changed and deleted with its ports taken off first', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  await pp.addPolicy(s, { number: 32, app: 'videoconferencing', vlan: 0, priority: 4, dscp: 34, tagged: false, ports: [4] });
  const s2 = fakeSession(v, attachedAgent(v));
  const n0 = s2.sets.length;
  const c = await pp.changePolicy(s2, { number: 32, app: 'videoconferencing', vlan: 4000, priority: 4, dscp: 34, tagged: true, ports: [4] });
  assert.equal(c.via, 'ports off, the values, then the ports');
  assert.deepEqual(c.refused, [], 'tried first for a policy on a port');
  assert.ok(s2.sets.length > n0);
  const got = (await pp.readPolicies(s2))[0];
  assert.equal(got.vlan, 4000);
  assert.deepEqual(got.ports, [4]);
  const d = await pp.deletePolicy(s2, 32);
  assert.equal(d.via, 'ports off, then destroy');
  assert.deepEqual(d.refused, []);
  assert.deepEqual(await pp.readPolicies(s2), []);
});
