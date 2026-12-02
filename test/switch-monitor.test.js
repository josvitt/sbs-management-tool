'use strict';

// RMON and sFlow (switch-monitor.js), and loopback detection and jumbo
// frames (switch-ports.js), against a fake session seeded with the rows a
// C1300 made itself in the probe of 2 Dec 2026 (scripts/probe-monitoring.js,
// in the v2.10.0 tag).
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const { fakeSession } = require('./support/fake-snmp');
const mon = require('../switch-monitor');
const ports = require('../switch-ports');

const T = snmp.ObjectType;
const RMON = '1.3.6.1.2.1.16';
const EV = RMON + '.9.1.1', AL = RMON + '.3.1.1', HC = RMON + '.2.1.1';
const SF = '1.3.6.1.4.1.14706.1.1';
const RC = SF + '.4.1', FS = SF + '.5.1', CP = SF + '.6.1';
const K4 = '11.1.3.6.1.2.1.2.2.1.1.4.1';
const K5 = '11.1.3.6.1.2.1.2.2.1.1.5.1';
const buf = (s) => Buffer.from(s, 'latin1');

/** The switch-made rows: event 21 (log), alarm 21 on ifInOctets.4, history 21 on gi1/0/4. */
function rmonRows() {
  return {
    [EV + '.2.21']: [T.OctetString, buf('sbsp-probe')], [EV + '.3.21']: [T.Integer, 2], [EV + '.4.21']: [T.OctetString, buf('Default Community')],
    [EV + '.5.21']: [T.TimeTicks, 0], [EV + '.6.21']: [T.OctetString, buf('sbsp')], [EV + '.7.21']: [T.Integer, 1],
    [AL + '.2.21']: [T.Integer, 60], [AL + '.3.21']: [T.OID, '1.3.6.1.2.1.2.2.1.10.4'], [AL + '.4.21']: [T.Integer, 2], [AL + '.5.21']: [T.Integer, 0],
    [AL + '.6.21']: [T.Integer, 3], [AL + '.7.21']: [T.Integer, 1000000000], [AL + '.8.21']: [T.Integer, 100], [AL + '.9.21']: [T.Integer, 21],
    [AL + '.10.21']: [T.Integer, 21], [AL + '.11.21']: [T.OctetString, buf('sbsp')], [AL + '.12.21']: [T.Integer, 1],
    [HC + '.2.21']: [T.OID, '1.3.6.1.2.1.2.2.1.1.4'], [HC + '.3.21']: [T.Integer, 10], [HC + '.4.21']: [T.Integer, 10],
    [HC + '.5.21']: [T.Integer, 60], [HC + '.6.21']: [T.OctetString, buf('sbsp')], [HC + '.7.21']: [T.Integer, 1]
  };
}
/** Receivers 1 (free, as the switch shows a free row) and 8 (made by "sflow receiver 8 192.0.2.50 port 6344 max-datagram-size 1200"). */
function sflowRows() {
  const v = {};
  const rcv = (i, owner, timeout, max, addr, port) => {
    v[RC + '.2.' + i] = [T.OctetString, buf(owner)]; v[RC + '.3.' + i] = [T.Integer, timeout]; v[RC + '.4.' + i] = [T.Integer, max];
    v[RC + '.5.' + i] = [T.Integer, 1]; v[RC + '.6.' + i] = [T.OctetString, Buffer.from(addr)]; v[RC + '.7.' + i] = [T.Integer, port]; v[RC + '.8.' + i] = [T.Integer, 5];
  };
  rcv(1, '', 0, 1400, [0, 0, 0, 0], 6343);
  rcv(8, 'local', 2147483647, 1200, [192, 0, 2, 50], 6344);
  for (const k of [K4, K5]) {
    v[FS + '.3.' + k] = [T.Integer, 0]; v[FS + '.4.' + k] = [T.Integer, 0]; v[FS + '.5.' + k] = [T.Integer, 128];
    v[CP + '.3.' + k] = [T.Integer, 0]; v[CP + '.4.' + k] = [T.Integer, 0];
  }
  return v;
}

test('reads the switch-made RMON rows and sFlow receivers and samplers', async () => {
  const s = fakeSession(Object.assign(rmonRows(), sflowRows(), { [FS + '.3.' + K4]: [T.Integer, 8], [FS + '.4.' + K4]: [T.Integer, 1024] }));
  const d = await mon.readMonitor(s);
  assert.deepEqual(d.rmon.events[0], { index: 21, description: 'sbsp-probe', type: 'log', community: 'Default Community', lastSent: 0, owner: 'sbsp', status: 'valid' });
  const a = d.rmon.alarms[0];
  assert.equal(a.variableName, 'ifInOctets');
  assert.equal(a.variableInstance, '4');
  assert.equal(a.sampleType, 'delta');
  assert.equal(a.rising, 1000000000);
  assert.equal(d.rmon.history[0].ifIndex, 4);
  assert.equal(d.rmon.history[0].bucketsGranted, 10);
  const r8 = d.sflow.receivers.find((r) => r.index === 8);
  assert.equal(r8.address, '192.0.2.50');
  assert.equal(r8.owner, 'local');
  assert.equal(d.sflow.receivers.find((r) => r.index === 1).owner, '');
  const fs4 = d.sflow.samplers.find((x) => x.ifIndex === 4);
  assert.equal(fs4.key, K4);
  assert.equal(fs4.receiver, 8);
  assert.equal(fs4.rate, 1024);
  assert.equal(mon.samplerKey(4, 1), K4);
});

test('an alarm is its event first, then the alarm, each createRequest, columns, valid', async () => {
  const s = fakeSession(rmonRows());
  const r = await mon.addAlarm(s, { variable: 'ifInErrors.4', intervalSec: 60, sampleType: 'delta', rising: 10, falling: 1, action: 'logAndTrap', description: 'errors on gi1/0/4' });
  assert.equal(r.index, 1);
  const plan = s.sets.map((pdu) => pdu.map((v) => v.oid.replace(RMON, 'R') + '=' + v.value));
  assert.deepEqual(plan[0], ['R.9.1.1.7.1=2']);
  assert.deepEqual(plan[1], ['R.9.1.1.2.1=errors on gi1/0/4', 'R.9.1.1.3.1=4', 'R.9.1.1.6.1=sbs-management-tool']);
  assert.deepEqual(plan[2], ['R.9.1.1.7.1=1']);
  assert.deepEqual(plan[3], ['R.3.1.1.12.1=2']);
  assert.deepEqual(plan[4], ['R.3.1.1.2.1=60', 'R.3.1.1.3.1=1.3.6.1.2.1.2.2.1.14.4', 'R.3.1.1.4.1=2', 'R.3.1.1.6.1=3', 'R.3.1.1.7.1=10',
    'R.3.1.1.8.1=1', 'R.3.1.1.9.1=1', 'R.3.1.1.10.1=1', 'R.3.1.1.11.1=sbs-management-tool']);
  assert.equal(s.sets[4][1].type, T.OID);
  assert.deepEqual(plan[5], ['R.3.1.1.12.1=1']);
  assert.equal(plan.length, 6);
});

test('a refused alarm removes the event made for it', async () => {
  const s = fakeSession(rmonRows(), { refuse: (vbs) => (vbs.some((v) => v.oid.startsWith(AL + '.')) ? 'BadValue' : null) });
  await assert.rejects(mon.addAlarm(s, { variable: 'ifInOctets.4', intervalSec: 60, rising: 10, falling: 1, action: 'log', description: 'x' }), /event was removed again/);
  assert.deepEqual(s.sets[s.sets.length - 1].map((v) => v.oid + '=' + v.value), [EV + '.7.1=4']);
});

test('alarm input is checked before anything is sent', async () => {
  const s = fakeSession(rmonRows());
  await assert.rejects(mon.addAlarm(s, { variable: 'ifInOctets.4', intervalSec: 60, rising: 10, falling: 10, action: 'log', description: 'x' }), /below the raise/);
  await assert.rejects(mon.addAlarm(s, { variable: 'noSuchThing.4', intervalSec: 60, rising: 10, falling: 1, action: 'log', description: 'x' }), /Unknown object/);
  await assert.rejects(mon.addAlarm(s, { variable: 'ifInOctets', intervalSec: 60, rising: 10, falling: 1, action: 'log', description: 'x' }), /one instance/);
  assert.equal(s.sets.length, 0);
});

test('removing an alarm removes its event unless another alarm uses it', async () => {
  const v = Object.assign(rmonRows(), { [AL + '.9.22']: [T.Integer, 21], [AL + '.10.22']: [T.Integer, 21], [AL + '.12.22']: [T.Integer, 1], [AL + '.3.22']: [T.OID, '1.3.6.1.2.1.2.2.1.10.5'] });
  const s = fakeSession(v);
  const r = await mon.removeAlarm(s, 21);
  assert.deepEqual(r.events, []);
  assert.deepEqual(s.sets.map((p) => p.map((x) => x.oid + '=' + x.value)), [[AL + '.12.21=4']]);
  const s2 = fakeSession(rmonRows());
  const r2 = await mon.removeAlarm(s2, 21);
  assert.deepEqual(r2.events, [21]);
  assert.deepEqual(s2.sets.map((p) => p.map((x) => x.oid + '=' + x.value)), [[AL + '.12.21=4'], [EV + '.7.21=4']]);
});

test('port history is one row on the port’s ifIndex OID', async () => {
  const s = fakeSession(rmonRows());
  const r = await mon.addHistory(s, { ifIndex: 4, intervalSec: 1800, buckets: 50 });
  assert.equal(r.index, 1);
  assert.deepEqual(s.sets.map((p) => p.map((x) => x.oid.replace(HC, 'H') + '=' + x.value)),
    [['H.7.1=2'], ['H.2.1=1.3.6.1.2.1.2.2.1.1.4', 'H.3.1=50', 'H.5.1=1800', 'H.6.1=sbs-management-tool'], ['H.7.1=1']]);
});

test('a collector is written as the switch makes one: owner local and the longest timeout, then the rest', async () => {
  const s = fakeSession(sflowRows());
  const r = await mon.setReceiver(s, { index: 1, address: '192.0.2.51', port: 6343, maxDatagram: 1400 });
  assert.equal(r.via, 'owner and timeout as the switch makes them, then the rest');
  assert.deepEqual(s.sets[0].map((x) => x.oid.replace(RC, 'R') + '=' + x.value), ['R.2.1=local', 'R.3.1=2147483647']);
  assert.deepEqual(s.sets[1].map((x) => x.oid.replace(RC, 'R')), ['R.4.1', 'R.5.1', 'R.6.1', 'R.7.1']);
  await assert.rejects(mon.setReceiver(s, { index: 1, address: 'collector.example' }), /IPv4/);
});

test('removing a collector stops its ports first, and an empty owner the switch refuses is not the only way tried', async () => {
  const v = Object.assign(sflowRows(), { [FS + '.3.' + K4]: [T.Integer, 8], [FS + '.4.' + K4]: [T.Integer, 1024], [CP + '.3.' + K4]: [T.Integer, 8], [CP + '.4.' + K4]: [T.Integer, 120] });
  // As on .253: an owner set empty is WrongValue; the timeout running out frees the row.
  const s = fakeSession(v, {
    refuse: (vbs) => (vbs.length === 1 && vbs[0].oid === RC + '.2.8' ? 'WrongValue' : null),
    afterSet: (vbs, vals) => { if (vbs.some((x) => x.oid === RC + '.3.8' && x.value === 0)) vals[RC + '.2.8'] = [T.OctetString, Buffer.alloc(0)]; }
  });
  const r = await mon.removeReceiver(s, 8);
  assert.equal(r.via, 'timeout 0');
  assert.deepEqual(s.sets.map((p) => p.map((x) => x.oid + '=' + x.value)), [[FS + '.3.' + K4 + '=0'], [CP + '.3.' + K4 + '=0'], [RC + '.3.8=0']]);
});

test('sampling several ports puts the earlier ports back when a later one is refused', async () => {
  const s = fakeSession(sflowRows(), { refuse: (vbs) => (vbs.some((x) => x.oid === FS + '.3.' + K5) ? 'WrongValue' : null) });
  await assert.rejects(mon.setPortSampling(s, { ifIndexes: [4, 5], receiver: 8, rate: 4096, intervalSec: 30 }), /put back/);
  const last = s.sets.slice(-2).map((p) => p.map((x) => x.oid + '=' + x.value));
  assert.deepEqual(last, [[FS + '.3.' + K4 + '=0'], [CP + '.3.' + K4 + '=0']]);
  await assert.rejects(mon.setPortSampling(fakeSession(sflowRows()), { ifIndexes: [4], receiver: 1, rate: 4096 }), /not set up/);
});

test('sampling a port sets its flow sampler and counter poller to the collector', async () => {
  const s = fakeSession(sflowRows());
  await mon.setPortSampling(s, { ifIndexes: [4], receiver: 8, rate: 2048, intervalSec: 60 });
  assert.deepEqual(s.sets.map((p) => p.map((x) => x.oid + '=' + x.value)),
    [[FS + '.3.' + K4 + '=8', FS + '.4.' + K4 + '=2048'], [CP + '.3.' + K4 + '=8', CP + '.4.' + K4 + '=60']]);
  const s2 = fakeSession(Object.assign(sflowRows(), { [FS + '.3.' + K4]: [T.Integer, 8], [FS + '.4.' + K4]: [T.Integer, 2048] }));
  await mon.stopPortSampling(s2, 4);
  assert.deepEqual(s2.sets.map((p) => p.map((x) => x.oid + '=' + x.value)), [[FS + '.3.' + K4 + '=0']]);
});

const LBD = '1.3.6.1.4.1.9.6.1.101.127';
const JUMBO = '1.3.6.1.4.1.9.6.1.101.91';

test('loopback detection: switch-wide on and the interval read back; a port is enabled 1 or disabled 2', async () => {
  const s = fakeSession({ [LBD + '.1.0']: [T.Integer, 2], [LBD + '.2.0']: [T.Integer, 30] });
  const r = await ports.setLoopback(s, { on: true, intervalSec: 45 });
  assert.deepEqual(r, { on: true, intervalSec: 45 });
  assert.deepEqual(s.sets[0].map((x) => x.oid + '=' + x.value), [LBD + '.2.0=45', LBD + '.1.0=1']);
  await assert.rejects(ports.setLoopback(s, { intervalSec: 61 }), /5 to 60/);
  const s2 = fakeSession({});
  await ports.setLoopbackPort(s2, 4, true);
  assert.deepEqual(s2.sets[0].map((x) => x.oid + '=' + x.value), [LBD + '.4.1.1.4=1']);
  const back = fakeSession({ [LBD + '.1.0']: [T.Integer, 2], [LBD + '.2.0']: [T.Integer, 30] }, { refuse: () => null, afterSet: (vbs, vals) => { vals[LBD + '.1.0'] = [T.Integer, 2]; } });
  await assert.rejects(ports.setLoopback(back, { on: true }), /reads off/);
});

test('jumbo frames are set for the next restart and say whether a restart is needed', async () => {
  const s = fakeSession({ [JUMBO + '.1.0']: [T.Integer, 2], [JUMBO + '.2.0']: [T.Integer, 2] });
  const r = await ports.setJumbo(s, true);
  assert.deepEqual(r, { afterRestart: true, now: false, restartNeeded: true });
  assert.deepEqual(s.sets.map((p) => p.map((x) => x.oid + '=' + x.value)), [[JUMBO + '.2.0=1']]);
});

test('the port reader carries loopback detection and jumbo frames', async () => {
  const PRESENT = '1.3.6.1.4.1.9.6.1.101.54.43.1.3';
  const s = fakeSession({ [PRESENT + '.4']: [T.Integer, 6], [LBD + '.1.0']: [T.Integer, 1], [LBD + '.2.0']: [T.Integer, 30], [LBD + '.3.0']: [T.Integer, 3],
    [LBD + '.4.1.1.4']: [T.Integer, 1], [LBD + '.4.1.2.4']: [T.Integer, 3], [JUMBO + '.1.0']: [T.Integer, 2], [JUMBO + '.2.0']: [T.Integer, 1] });
  const d = await ports.readPorts(s);
  assert.deepEqual(d.loopback, { enabled: true, intervalSec: 30, mode: 'broadcast-mac-addr', ports: [{ ifIndex: 4, on: true, state: 'loopDetected' }] });
  assert.deepEqual(d.jumbo, { now: false, afterRestart: true });
});
