'use strict';
// The Drops and hardware reader (switch-watch.js) against a fake SNMP
// session in the shapes 192.168.98.253 (C1300-24MGP-4X, 4.1.9.92) answered
// on 3 Dec 2026. Its counters were all 0 then, so the drops here are made up;
// the indexes, types and the TCAM and route figures are the switch's.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const watch = require('../switch-watch');
const { QUEUE_STATS, PHY_GET, PRESENT_TYPE } = require('../switch-ports');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const u32 = (n) => [T.Gauge, n];
const str = (s) => [T.OctetString, Buffer.from(s)];
const c64 = (n) => { const h = n.toString(16); return [T.Counter64, Buffer.from(h.length % 2 ? '0' + h : h, 'hex')]; };
const tcam0 = [5].concat(Array.from(Buffer.from('tcam0'))).join('.');
const tcam1 = [5].concat(Array.from(Buffer.from('tcam1'))).join('.');

function sample() {
  const v = {};
  // Two present Ethernet ports, gi1/0/1 and te1/0/1 (ifIndex 49).
  v[PRESENT_TYPE + '.1'] = int(6);
  v[PRESENT_TYPE + '.49'] = int(6);
  for (const ifx of [1, 49]) {
    for (let q = 1; q <= 8; q++) {
      v[QUEUE_STATS + '.4.' + ifx + '.' + q + '.1'] = c64(ifx === 1 && q === 1 ? 1000000 : 0);
      v[QUEUE_STATS + '.6.' + ifx + '.' + q + '.1'] = c64(ifx === 1 && q === 1 ? 250 : 0);
    }
    for (let t = 1; t <= 6; t++) {
      v[watch.STORM_OPER + '.1.' + ifx + '.' + t] = c64(0);
      v[watch.STORM_OPER + '.2.' + ifx + '.' + t] = c64(ifx === 49 && t === 1 ? 64000 : 0);
      v[watch.STORM_OPER + '.3.' + ifx + '.' + t] = str(ifx === 49 && t === 1 ? '03122026104512' : '');
    }
  }
  // A cable-test row (type 4) on gi1/0/1 and an SFP module's five readings on te1/0/1.
  v[PHY_GET + '.3.1.4'] = int(1);
  v[PHY_GET + '.4.1.4'] = int(13);
  v[PHY_GET + '.5.1.4'] = int(1);
  for (const [t, val, unit, alarm] of [[5, 41, 7, 2], [6, 3300000, 8, 2], [7, 6200, 10, 2], [8, 560, 11, 2], [9, 12, 11, 5]]) {
    v[PHY_GET + '.3.49.' + t] = int(val);
    v[PHY_GET + '.4.49.' + t] = int(unit);
    v[PHY_GET + '.5.49.' + t] = int(alarm);
  }
  // As .253 answered: tcam0 misc 122 of 938, tcam1 router 8 of 132.
  for (const [k, cols] of [[tcam0 + '.4', [0, 36, 122, 938]], [tcam1 + '.1', [36, 0, 8, 132]]]) {
    cols.forEach((n, i) => { v[watch.TCAM + '.' + (i + 3) + '.' + k] = u32(n); });
  }
  // Route types 1 (IPv4) and 2 (IPv6): use, use in hardware, max, max in hardware.
  for (const [t, cols] of [[1, [8, 8, 896, 896]], [2, [0, 0, 224, 896]]]) {
    cols.forEach((n, i) => { v[watch.RESOURCE + '.' + (i + 2) + '.' + t] = u32(n); });
  }
  // The component list as .253 answered with an SFP-10G-SR in te1/0/1: a
  // flash chip (type 4) beside it, the module's fields padded with spaces,
  // its product number raw bytes. te1/0/2 has a module with no readings.
  v[watch.COMPONENTS + '.4.1.4.1'] = str('Macronix');
  v[watch.COMPONENTS + '.5.1.4.1'] = str('MX30LF4G28AD 512MB');
  v[watch.COMPONENTS + '.4.1.5.49'] = str('CISCO-AVAGO     ');
  v[watch.COMPONENTS + '.5.1.5.49'] = str('10G BASE-SR');
  v[watch.COMPONENTS + '.10.1.5.49'] = str('AVA1727A59E     ');
  v[watch.COMPONENTS + '.4.1.5.50'] = str('CISCO-AVAGO     ');
  v[watch.COMPONENTS + '.5.1.5.50'] = str('10G BASE-SR');
  v[watch.COMPONENTS + '.10.1.5.50'] = [T.OctetString, Buffer.from([0x66, 0xb4, 0x0c])];
  return v;
}

test('readWatch reads queues, storm drops, SFP readings, TCAM pools and routes', async () => {
  const r = await watch.readWatch(fakeSession(sample()));
  assert.deepEqual(r.queues.map((p) => p.ifIndex), [1, 49]);
  assert.deepEqual(r.queues[0].queues[0], { queue: 1, txPackets: 1000000, droppedPackets: 250 });
  assert.equal(r.queues[0].queues.length, 8);
  assert.equal(r.storm.length, 12, 'six kinds of traffic on each present port');
  assert.deepEqual(r.storm.filter((x) => x.droppedBytes), [{ ifIndex: 49, traffic: 'broadcast', droppedBytes: 64000, lastDrop: '03-12-2026 10:45:12' }]);
  assert.deepEqual(r.sfp, [{
    ifIndex: 49,
    module: { vendor: 'CISCO-AVAGO', kind: '10G BASE-SR', serial: 'AVA1727A59E' },
    temperature: { value: 41, unit: 'degree', alarm: null },
    supply: { value: 3300000, unit: 'microVolt', alarm: null },
    txBias: { value: 6200, unit: 'microAmper', alarm: null },
    txPower: { value: 560, unit: 'microWatt', alarm: null },
    rxPower: { value: 12, unit: 'microWatt', alarm: 'lowAlarm' }
  }, {
    ifIndex: 50,
    module: { vendor: 'CISCO-AVAGO', kind: '10G BASE-SR', serial: null },
    temperature: null, supply: null, txBias: null, txPower: null, rxPower: null
  }], 'the cable-test row is not an SFP reading; a module with no light is listed without readings; raw bytes are not a serial');
  assert.deepEqual(r.tcam, [
    { profile: 'tcam0', pool: 'misc', minimum: 0, fixed: 36, inUse: 122, size: 938 },
    { profile: 'tcam1', pool: 'router', minimum: 36, fixed: 0, inUse: 8, size: 132 }]);
  assert.deepEqual(r.routes, [
    { type: 'ipv4', inUse: 8, inUseHw: 8, max: 896, maxHw: 896 },
    { type: 'ipv6', inUse: 0, inUseHw: 0, max: 224, maxHw: 896 }]);
});

// .253 with a cabled module in te1/0/1, 3 Dec 2026: a walk of
// rlPhyTestGetTable gave only copper cable-test rows, but a GET of 49.5 to
// 49.9 answered the module's readings, as the CLI showed them.
test('readWatch asks a module for its readings by GET when a walk leaves them out', async () => {
  const v = {};
  v[PRESENT_TYPE + '.49'] = int(6);
  v[PHY_GET + '.3.1.4'] = int(1);
  v[PHY_GET + '.4.1.4'] = int(13);
  v[PHY_GET + '.5.1.4'] = int(1);
  const hidden = {};
  for (const [t, val, unit] of [[5, 37, 7], [6, 3298500, 8], [7, 3326, 10], [8, -2315, 17], [9, -9868, 17]]) {
    hidden[PHY_GET + '.3.49.' + t] = int(val);
    hidden[PHY_GET + '.4.49.' + t] = int(unit);
    hidden[PHY_GET + '.5.49.' + t] = int(2);
  }
  v[watch.COMPONENTS + '.4.1.5.49'] = str('CISCO-AVAGO     ');
  v[watch.COMPONENTS + '.5.1.5.49'] = str('10G BASE-SR');
  v[watch.COMPONENTS + '.10.1.5.49'] = str('AVA1727A59E     ');
  const s = fakeSession(v);
  const get = s.get.bind(s);
  s.get = (oids, cb) => get(oids, (e, vbs) => cb(e, vbs && vbs.map((vb, i) => (oids[i] in hidden
    ? { oid: oids[i], type: hidden[oids[i]][0], value: hidden[oids[i]][1] } : vb))));
  const r = await watch.readWatch(s);
  assert.deepEqual(r.sfp, [{
    ifIndex: 49,
    module: { vendor: 'CISCO-AVAGO', kind: '10G BASE-SR', serial: 'AVA1727A59E' },
    temperature: { value: 37, unit: 'degree', alarm: null },
    supply: { value: 3298500, unit: 'microVolt', alarm: null },
    txBias: { value: 3326, unit: 'microAmper', alarm: null },
    txPower: { value: -2315, unit: 'milidbm', alarm: null },
    rxPower: { value: -9868, unit: 'milidbm', alarm: null }
  }]);
});

test('readWatch asks for the last drop time only where storm control dropped something', async () => {
  const s = fakeSession(sample());
  await watch.readWatch(s);
  const asked = s.asked.filter((o) => o.startsWith(watch.STORM_OPER + '.3.'));
  assert.deepEqual(asked, [watch.STORM_OPER + '.3.49.1']);
});

test('readWatch on a switch that answers none of it is empty, not an error', async () => {
  const r = await watch.readWatch(fakeSession({}));
  assert.deepEqual(r, { queues: [], storm: [], sfp: [], tcam: [], routes: [], aclDenies: null });
});

test('dropTime and stringIndex', () => {
  assert.equal(watch.dropTime(Buffer.from('03122026104512')), '03-12-2026 10:45:12');
  assert.equal(watch.dropTime(Buffer.from('')), null);
  assert.deepEqual(watch.stringIndex([5, 116, 99, 97, 109, 48, 4]), { text: 'tcam0', rest: [4] });
});

// The collector reads `watch` (every cycle) before `ports` over one session,
// and both use the shared list of present interfaces. Each module's
// recording must still hold that list, or a read-back after a port write
// finds the ports reader asking for something it lacks and re-reads it all.
test('each module recorded over one session holds the shared list of present interfaces', async () => {
  process.env.SNMP_MAX_RPS = '100000';
  const { setSessionFactory } = require('../snmp-core');
  const { collectModulesFor } = require('../module-collection');
  const { recordedAgent } = require('../scripts/lib/snmp-recording');
  const fx = require('./fixtures/live/switch-253-agent.json');
  const agent = recordedAgent(fx.varbinds);
  setSessionFactory(() => agent.session({}));
  try {
    const raw = {};
    await collectModulesFor({ host: 'rec', port: 161, version: '2c', community: 'r' }, ['watch', 'ports'], raw);
    for (const k of ['watch', 'ports']) {
      assert.ok(raw[k].varbinds.some(([oid]) => oid.startsWith(PRESENT_TYPE + '.')), k + ' holds the interface list');
    }
  } finally { setSessionFactory(null); }
});

test('readAclDenies reads the denies per port and those on no port', async () => {
  const { recordedAgent } = require('../scripts/lib/snmp-recording');
  const W = require('../switch-watch');
  const agent = recordedAgent([[W.ACL_DENY + '.2.1', 2, 0], [W.ACL_DENY + '.2.2', 2, 37], [W.ACL_DENY_OTHER, 2, 4]]);
  assert.deepEqual(await W.readAclDenies(agent.session({}), [1, 2]), { ports: [{ ifIndex: 1, denied: 0 }, { ifIndex: 2, denied: 37 }], other: 4 });
  assert.equal(await W.readAclDenies(recordedAgent([]).session({}), [1, 2]), null);
});
