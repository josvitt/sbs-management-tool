'use strict';
// The port features reader (switch-ports.js) against a fake SNMP session.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const ports = require('../switch-ports');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const str = (s) => [T.OctetString, Buffer.from(s)];

function sample() {
  const v = {};
  const S = ports.SCALARS;
  v[S.errdisInterval] = int(300);
  v[S.lldp] = int(1);
  v[S.cdp] = int(2);
  v[S.eee] = int(1);
  // PoE on port 1.5: on, delivering, high, 7.5 W of a 30 W limit.
  v[ports.PETH + '.3.1.5'] = int(1);
  v[ports.PETH + '.6.1.5'] = int(3);
  v[ports.PETH + '.7.1.5'] = int(2);
  v[ports.PETH + '.10.1.5'] = int(4);
  v[ports.RL_PETH + '.5.1.5'] = int(7500);
  v[ports.RL_PETH + '.6.1.5'] = int(30000);
  v[ports.RL_PETH + '.9.1.5'] = int(30000);
  v[ports.RL_PETH + '.13.1.5'] = int(3);
  // Port security on ifIndex 5: locked, 3 of 10 addresses, dynamic.
  v[ports.SWIF + '.8.5'] = int(1);
  v[ports.SWIF + '.9.5'] = int(1);
  v[ports.SWIF + '.37.5'] = int(2);
  v[ports.SWIF + '.38.5'] = int(10);
  v[ports.SWIF + '.39.5'] = int(3);
  v[ports.SWIF + '.40.5'] = int(99);   // the next column, past the walk
  // ifIndex 5 is a present Ethernet port; 1000 is a port channel.
  v[ports.PRESENT_TYPE + '.5'] = int(6);
  v[ports.PRESENT_TYPE + '.1000'] = int(161);
  v[ports.SWIF + '.8.1000'] = int(2);
  // Storm control on ifIndex 5: broadcast at 10000.
  v[ports.STORM + '.2.5.1'] = [T.Gauge, 10000];
  v[ports.STORM + '.3.5.1'] = int(2);
  v[ports.STORM + '.4.5.1'] = int(1);
  // Errdisable: port-security recovery on; ifIndex 7 shut by BPDU guard.
  v[ports.ERRDIS + '.2.1.2.2'] = int(1);
  v[ports.ERRDIS + '.2.1.2.5'] = int(2);
  v[ports.ERRDIS + '.3.1.1.7'] = int(5);
  v[ports.ERRDIS + '.3.1.2.7'] = int(1);
  v[ports.ERRDIS + '.3.1.3.7'] = int(120);
  v[ports.LLDP_PORTS + '.2.5'] = int(3);
  v[ports.CDP_IF + '.2.5'] = int(1);
  v[ports.EEE_PORTS + '.1.5'] = int(1);
  v[ports.EEE_PORTS + '.4.5'] = int(2);
  // Mirroring: session 1 to ifIndex 24, both directions of ifIndex 5.
  v[ports.SPAN_DEST + '.2.1'] = int(24);
  v[ports.SPAN_DEST + '.3.1'] = int(1);
  v[ports.SPAN_DEST + '.4.1'] = int(2);
  v[ports.SPAN_DEST + '.6.1'] = int(1);
  v[ports.SPAN_SRC + '.4.1.1.5'] = int(3);
  v[ports.SPAN_SRC + '.5.1.1.5'] = int(1);
  // A cable length test on ifIndex 5 and an SFP reading that is not shown.
  v[ports.PHY_GET + '.2.5.4'] = int(2);
  v[ports.PHY_GET + '.3.5.4'] = int(12);
  v[ports.PHY_GET + '.6.5.4'] = str('25-Nov-2026 10:00:00');
  v[ports.PHY_GET + '.2.25.5'] = int(2);
  return v;
}

test('readPorts reads PoE, security, storm control, errdisable, discovery, EEE, mirroring and cable tests', async () => {
  const r = await ports.readPorts(fakeSession(sample()));
  assert.deepEqual(r.poe, [{ group: 1, port: 5, admin: true, detection: 'deliveringPower', priority: 'high', powerClass: 3,
    powerMw: 7500, limitMw: 30000, operLimitMw: 30000, poeType: 'poeplus', bt: null }]);
  assert.deepEqual(r.security, [{ ifIndex: 5, locked: true, operLocked: true, mode: 'dynamic', maxMacs: 10, macCount: 3 }]);
  assert.deepEqual(r.ports, [5]);
  assert.deepEqual(r.storm, [{ ifIndex: 5, traffic: { broadcast: { rate: 10000, unit: 2, action: 1 } } }]);
  assert.equal(r.errdisable.intervalSec, 300);
  assert.deepEqual(r.errdisable.causes.map((c) => [c.cause, c.recover]), [['port-security', true], ['stp-bpdu-guard', false]]);
  assert.deepEqual(r.errdisable.ports, [{ ifIndex: 7, reason: 'stp-bpdu-guard', recover: true, secondsLeft: 120 }]);
  assert.deepEqual(r.lldp, { enabled: true, ports: [{ port: 5, admin: 'txAndRx', sends: { basic: null, dot3: null, med: null, medSupported: null }, location: { civic: null, elin: null, coordinate: null } }] }, 'a switch that does not answer what LLDP sends shows none of it');
  assert.deepEqual(r.cdp, { enabled: false, ports: [{ ifIndex: 5, on: true }] });
  assert.deepEqual(r.eee.ports, [{ ifIndex: 5, admin: true, remote: null, oper: false }]);
  assert.deepEqual(r.mirror.destinations, [{ session: 1, ifIndex: 24, reflector: 'span', portType: 'network', remoteVlan: null, rowStatus: 1 }]);
  assert.deepEqual(r.mirror.sources, [{ session: 1, type: 'port', index: 5, direction: 'both', rowStatus: 1 }]);
  assert.deepEqual(r.cableTests, [{ ifIndex: 5, test: 'cableLength', status: 'success', result: 12, units: null, at: '25-Nov-2026 10:00:00' }]);
});

test('readPorts returns empty parts when the switch has none of the tables', async () => {
  const r = await ports.readPorts(fakeSession({}));
  assert.deepEqual(r.poe, []);
  assert.deepEqual(r.mirror, { destinations: [], sources: [] });
  assert.equal(r.lldp.enabled, null);
});

test('setPoe, setPortSecurity and the discovery writes send the columns the switch made', async () => {
  const s = fakeSession(sample());
  await ports.setPoe(s, 1, 5, { admin: false, priority: 'critical', limitMw: 15400 });
  await ports.setPortSecurity(s, 5, { mode: 'secure-permanent', maxMacs: 4, locked: true });
  await ports.setLldpPort(s, 5, 'disabled');
  await ports.setCdpPort(s, 5, false);
  await ports.setEeePort(s, 5, false);
  await ports.setGlobal(s, 'eee', false);
  await ports.setErrdisableInterval(s, 600);
  await ports.setErrdisableCause(s, 'stp-bpdu-guard', true);
  assert.deepEqual(s.sets.map((vbs) => vbs.map((v) => v.oid.replace('1.3.6.1.4.1.9.6.1.101', 'V') + '=' + v.value)), [
    ['1.3.6.1.2.1.105.1.1.1.3.1.5=2', '1.3.6.1.2.1.105.1.1.1.7.1.5=1', 'V.108.1.1.6.1.5=15400'],
    ['V.43.1.1.37.5=3', 'V.43.1.1.38.5=4', 'V.43.1.1.8.5=1'],
    ['1.0.8802.1.1.2.1.1.6.1.2.5=4'],
    ['1.3.6.1.4.1.9.9.23.1.1.1.1.2.5=2'],
    ['V.149.2.1.1.5=2'],
    ['V.149.1.0=2'],
    ['V.128.1.0=600'],
    ['V.128.2.1.2.5=1']
  ]);
});

test('the writes refuse values the switch would not take', async () => {
  const s = fakeSession(sample());
  await assert.rejects(ports.setPoe(s, 1, 5, {}), /Nothing to change/);
  await assert.rejects(ports.setPoe(s, 1, 5, { priority: 'urgent' }), /critical, high or low/);
  await assert.rejects(ports.setPortSecurity(s, 1000, { locked: true }), /front-panel/);
  await assert.rejects(ports.setErrdisableInterval(s, 5), /30 to 86400/);
  await assert.rejects(ports.setLldpPort(s, 5, 'on'), /txAndRx/);
  assert.equal(s.sets.length, 0);
});

test('addMirror makes the destination as the switch does, then each source; removeMirror undoes it', async () => {
  const v = sample();
  const s = fakeSession(v);
  await assert.rejects(ports.addMirror(s, 1, 12, [{ ifIndex: 3 }]), /in use/);
  await assert.rejects(ports.addMirror(s, 2, 24, [{ ifIndex: 24 }]), /already a mirroring destination|itself/);
  const r = await ports.addMirror(s, 2, 12, [{ ifIndex: 3, direction: 'rx' }, { ifIndex: 4 }]);
  assert.deepEqual(r, { session: 2, dest: 12, via: 'createAndGo with ifIndex, reflector, port type', refused: [], sources: [{ ifIndex: 3, direction: 'rx' }, { ifIndex: 4, direction: 'both' }] });
  const D = ports.SPAN_DEST, SR = ports.SPAN_SRC;
  assert.deepEqual(s.sets.map((x) => x.map((y) => y.oid + '=' + y.value)), [
    [D + '.6.2=4', D + '.2.2=12', D + '.3.2=1', D + '.4.2=1'],
    [SR + '.5.2.1.3=4', SR + '.4.2.1.3=1'],
    [SR + '.5.2.1.4=4', SR + '.4.2.1.4=3']
  ]);
  // The fake keeps what was set; make the rows look active, as the switch would.
  v[D + '.6.2'] = [T.Integer, 1]; v[SR + '.5.2.1.3'] = [T.Integer, 1]; v[SR + '.5.2.1.4'] = [T.Integer, 1];
  s.sets.length = 0;
  await ports.removeMirror(s, 2);
  assert.deepEqual(s.sets.map((x) => x.map((y) => y.oid + '=' + y.value)), [
    [SR + '.5.2.1.3=6'], [SR + '.5.2.1.4=6'], [D + '.6.2=6']
  ]);
});

test('addMirror removes what it made when the switch refuses a source', async () => {
  const s = fakeSession(sample(), { refuse: (vbs) => (vbs[0].oid.indexOf(ports.SPAN_SRC + '.5.2.1.4') === 0 && vbs[0].value === 4 ? 'InconsistentValue' : null) });
  await assert.rejects(ports.addMirror(s, 2, 12, [{ ifIndex: 3 }, { ifIndex: 4 }]), /removed again/);
  const last = s.sets.slice(-2).map((x) => x.map((y) => y.oid + '=' + y.value));
  assert.deepEqual(last, [[ports.SPAN_SRC + '.5.2.1.3=6'], [ports.SPAN_DEST + '.6.2=6']]);
});

// 802.3bt detail as .253 (C1300-24MGP-4X) answered for port 1.1 on 2 Dec
// 2026: pair set A delivering, class 2, 6 W set aside; B unused.
test('readPorts adds the 802.3bt detail per pair set when the switch has it', async () => {
  const v = sample();
  const B = ports.BT_PORTS;
  const cols = { 1: 1, 2: 3, 3: 3, 4: 3, 5: 6000, 6: 0, 7: 0, 8: 2, 9: 0, 10: 255, 11: 4, 12: 1, 13: 1, 14: 0, 15: 0, 16: 0, 17: 0, 18: 0, 19: 1, 22: 2 };
  for (const [c, n] of Object.entries(cols)) v[B + '.' + c + '.1.5'] = [snmp.ObjectType.Integer, n];
  v[B + '.20.1.5'] = str('Port is on - valid PD');
  v[B + '.21.1.5'] = str('');
  const r = await ports.readPorts(fakeSession(v));
  assert.deepEqual(r.poe[0].bt, {
    method: 'regular',
    a: { detection: 'deliveringPower', measuredClass: '2', assignedClass: '2', allocMw: 6000, invalidSignature: 0, denied: 0, overload: 2, mpsAbsent: 0, status: 'Port is on - valid PD' },
    b: { detection: 'fault', measuredClass: 'none', assignedClass: 'none', allocMw: 0, invalidSignature: 0, denied: 0, overload: 0, mpsAbsent: 0, status: '' }
  });
});

// Error detail and queues as .253 answers them: Counter64, which net-snmp
// hands over as bytes; queues indexed ifIndex.queue.1.
test('readPortErrors reads one port\'s error counters and queues, 64-bit counters included', async () => {
  const v = {};
  const c64 = (n) => { const h = n.toString(16); return [snmp.ObjectType.Counter64, Buffer.from(h.length % 2 ? '0' + h : h, 'hex')]; };
  v[ports.DOT3 + '.3.4'] = c64(12);
  v[ports.DOT3 + '.8.4'] = c64(0);
  v[ports.DOT3 + '.13.4'] = c64(300);
  v[ports.QUEUE_STATS + '.4.4.1.1'] = c64(25359);
  v[ports.QUEUE_STATS + '.5.4.1.1'] = c64(5000000000);
  v[ports.QUEUE_STATS + '.6.4.1.1'] = c64(0);
  v[ports.QUEUE_STATS + '.7.4.1.1'] = c64(0);
  v[ports.QUEUE_STATS + '.4.4.2.1'] = c64(0);
  v[ports.QUEUE_STATS + '.6.4.2.1'] = c64(7);
  const s = fakeSession(v);
  const r = await ports.readPortErrors(s, 4);
  assert.deepEqual(r, { ifIndex: 4, errors: { fcs: 12, lateCollision: 0, tooLong: 300 }, queues: [
    { queue: 1, txPackets: 25359, txBytes: 5000000000, droppedPackets: 0, droppedBytes: 0 },
    { queue: 2, txPackets: 0, txBytes: null, droppedPackets: 7, droppedBytes: null }] });
  assert.equal(s.sets.length, 0);
  await assert.rejects(ports.readPortErrors(s, 'x'), /interface number/);
});

// ---- What LLDP sends (v2.25), as .253 answered on 3 Dec 2026 ----

function lldpSends() {
  const hex = (h) => [T.OctetString, Buffer.from(h, 'hex')];
  const v = {};
  v[ports.PRESENT_TYPE + '.1'] = int(6);
  v[ports.LLDP_PORTS + '.2.1'] = int(3);
  v[ports.LLDP_PORTS + '.4.1'] = hex('f0');
  v[ports.LLDP_DOT3_PORTS + '.1.1'] = hex('40');
  v[ports.LLDP_MED_PORTS + '.1.1'] = hex('f4');
  v[ports.LLDP_MED_PORTS + '.2.1'] = hex('c0');
  return v;
}

test('readPorts names what LLDP sends on each port', async () => {
  const r = await ports.readPorts(fakeSession(lldpSends()));
  assert.deepEqual(r.lldp.ports[0].sends, {
    basic: ['portDesc', 'sysName', 'sysDesc', 'sysCap'], dot3: ['power'], med: ['capabilities', 'networkPolicy'],
    medSupported: ['capabilities', 'networkPolicy', 'location', 'extendedPSE', 'inventory']
  });
});

test('what LLDP sends is one PDU of BITS, bit 0 the MSB, and the read-back decides', async () => {
  const s = fakeSession(lldpSends());
  const r = await ports.setLldpTlvs(s, 1, { dot3: ['macPhy', 'power', 'maxFrameSize'], med: ['capabilities', 'networkPolicy', 'location'] });
  assert.equal(r.via, 'one PDU');
  assert.deepEqual(s.sets[0].map((v) => v.oid), [ports.LLDP_DOT3_PORTS + '.1.1', ports.LLDP_MED_PORTS + '.2.1']);
  assert.equal(ports.bitsOf(['macPhy', 'power', 'maxFrameSize'], ports.LLDP_TLVS.dot3).toString('hex'), 'd0');
  assert.equal(ports.bitsOf(['capabilities', 'networkPolicy', 'location'], ports.LLDP_TLVS.med).toString('hex'), 'e0');
  const after = await ports.readPorts(s);
  assert.deepEqual(after.lldp.ports[0].sends.dot3, ['macPhy', 'power', 'maxFrameSize']);
  assert.deepEqual(after.lldp.ports[0].sends.med, ['capabilities', 'networkPolicy', 'location']);
});

test('LLDP-MED without capabilities, or an item the port cannot send, is refused before any SET', async () => {
  const s = fakeSession(lldpSends());
  await assert.rejects(ports.setLldpTlvs(s, 1, { med: ['networkPolicy'] }), /must send capabilities/);
  await assert.rejects(ports.setLldpTlvs(s, 1, { med: ['capabilities', 'extendedPD'] }), /cannot send extendedPD/);
  await assert.rejects(ports.setLldpTlvs(s, 1, { dot3: ['speed'] }), /Unknown LLDP item/);
  await assert.rejects(ports.setLldpTlvs(s, 1, {}), /Name what to send/);
  assert.equal(s.sets.length, 0);
});

// ---- Phone location (v2.26): lldpXMedLocLocationTable, empty on .253 ----

test('a civic address is LCI length, what, country, then type-length-value parts, and reads back', () => {
  const b = ports.civicBytes({ country: 'us', city: 'Austin', street: 'Main', number: '12', floor: '2' });
  assert.equal(b.toString('hex'), '18025553030641757374696e06044d61696e130231321b0132');
  assert.equal(b[0], b.length - 1);
  assert.deepEqual(ports.civicOf(b), { country: 'US', city: 'Austin', street: 'Main', number: '12', floor: '2' });
  // Without the LCI length byte, and with a part the panel does not name.
  assert.deepEqual(ports.civicOf(Buffer.from('0244451d0141', 'hex')), { country: 'DE', other: [{ type: 29, value: 'A' }] });
  assert.equal(ports.civicOf(Buffer.from('05024445', 'hex')), null, 'a broken length is not guessed at');
  assert.throws(() => ports.civicBytes({ city: 'Austin' }), /2-letter code/);
  assert.throws(() => ports.civicBytes({ country: 'US', planet: 'Earth' }), /Unknown address part/);
});

test('phone location: one SET per kind on port.subtype, the read-back decides, and readPorts shows it', async () => {
  const s = fakeSession(lldpSends());
  const r = await ports.setLldpLocation(s, 1, 'civic', { country: 'US', city: 'Austin' });
  assert.equal(r.via, 'one SET');
  assert.deepEqual(s.sets[0].map((v) => v.oid), [ports.LLDP_MED_LOCATION + '.2.1.3']);
  await ports.setLldpLocation(s, 1, 'elin', '5125550100');
  assert.deepEqual(s.sets[1].map((v) => [v.oid, v.value]), [[ports.LLDP_MED_LOCATION + '.2.1.4', '5125550100']]);
  const after = await ports.readPorts(s);
  assert.deepEqual(after.lldp.ports[0].location, { civic: { country: 'US', city: 'Austin' }, elin: '5125550100', coordinate: null });
  await ports.setLldpLocation(s, 1, 'elin', null);
  assert.equal(s.sets[2][0].value, '', 'clearing sends an empty string');
  assert.equal((await ports.readPorts(s)).lldp.ports[0].location.elin, null);
});

test('phone location: bad input is refused before any SET, and a refused write puts the old value back', async () => {
  const s = fakeSession(lldpSends());
  await assert.rejects(ports.setLldpLocation(s, 1, 'elin', '911'), /10 to 25 digits/);
  await assert.rejects(ports.setLldpLocation(s, 1, 'coordinate', 'abcd'), /32 hex digits/);
  await assert.rejects(ports.setLldpLocation(s, 1, 'gps', 'x'), /civic, elin or coordinate/);
  assert.equal(s.sets.length, 0);
  const v = lldpSends();
  v[ports.LLDP_MED_LOCATION + '.2.1.4'] = [T.OctetString, Buffer.from('1111111111')];
  const r = fakeSession(v, { refuse: (vbs) => (String(vbs[0].value) === '2222222222' ? 'wrongValue' : null) });
  await assert.rejects(ports.setLldpLocation(r, 1, 'elin', '2222222222'), /refused every form/);
  assert.equal(String(r.sets[r.sets.length - 1][0].value), '1111111111');
});
