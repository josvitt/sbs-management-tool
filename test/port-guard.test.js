'use strict';

// Protected ports, UDLD and Green Ethernet (switch-ports.js) against a fake
// SNMP session, seeded with what .253 (C1300-24MGP-4X, 4.1.9.92) answered on
// 2 Dec 2026: no port protected; UDLD off switch-wide, every port on the
// default; Green Ethernet off switch-wide, short reach on for ports 17 to 24
// and running on 24 over a cable under 50 m.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const ports = require('../switch-ports');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const u32 = (n) => [T.Gauge, n];
const V = '1.3.6.1.4.1.9.6.1.101';

function sample() {
  const v = {};
  const S = ports.SCALARS;
  for (const ifx of [4, 17, 24, 49]) {
    v[ports.PRESENT_TYPE + '.' + ifx] = int(6);
    v[ports.PROTECTED + '.1.' + ifx] = int(1);
    v[ports.PROTECTED + '.2.' + ifx] = int(0);
    v[ports.UDLD_PORTS + '.2.' + ifx] = int(4);
    v[ports.UDLD_PORTS + '.3.' + ifx] = int(3);
    v[ports.UDLD_PORTS + '.4.' + ifx] = int(1);
    v[ports.UDLD_PORTS + '.5.' + ifx] = int(2);
    v[ports.UDLD_PORTS + '.6.' + ifx] = int(0);
    for (const k of [1, 2]) {
      const shortReachOn = k === 2 && ifx >= 17 && ifx <= 24;
      v[ports.GREEN_PORTS + '.2.' + ifx + '.' + k] = int(shortReachOn ? 1 : 2);
      v[ports.GREEN_PORTS + '.3.' + ifx + '.' + k] = int(k === 2 && ifx === 24 ? 1 : 2);
      v[ports.GREEN_PORTS + '.4.' + ifx + '.' + k] = int(k === 1 ? 8 : (ifx === 49 ? 2 : 7));
      v[ports.GREEN_PORTS + '.5.' + ifx + '.' + k] = int(k === 2 && ifx === 24 ? 1 : 0);
    }
  }
  v[S.udldMode] = int(3);
  v[S.udldMessageTime] = int(15);
  v[S.greenEnergyDetect] = int(2);
  v[S.greenShortReach] = int(2);
  v[S.greenPowerNowMw] = u32(12373);
  v[S.greenPowerWithoutMw] = u32(32033);
  v[S.greenSavedWh] = u32(0);
  return v;
}

test('readPorts reads protected ports, UDLD and Green Ethernet as .253 answered them', async () => {
  const r = await ports.readPorts(fakeSession(sample()));
  assert.deepEqual(r.protected, [4, 17, 24, 49].map((ifIndex) => ({ ifIndex, on: false })));
  assert.equal(r.udld.mode, 'disabled');
  assert.equal(r.udld.messageTimeSec, 15);
  assert.deepEqual(r.udld.ports[0], { ifIndex: 4, admin: 'default', oper: 'disabled', state: 'idle', neighbours: 0 });
  assert.equal(r.green.energyDetect, false);
  assert.equal(r.green.shortReach, false);
  assert.equal(r.green.powerNowMw, 12373);
  assert.equal(r.green.powerWithoutMw, 32033);
  const g = Object.fromEntries(r.green.ports.map((p) => [p.ifIndex, p]));
  assert.deepEqual(g[4], { ifIndex: 4, energyDetect: { admin: false, oper: false, reason: 'unknown' },
    shortReach: { admin: false, oper: false, reason: 'ld' }, cable: null });
  assert.deepEqual(g[24].shortReach, { admin: true, oper: true, reason: null });
  assert.equal(g[24].cable, 'under50m');
  assert.equal(g[49].shortReach.reason, 'lt');
});

test('the writes send the column the switch made and read it back', async () => {
  const s = fakeSession(sample());
  assert.deepEqual(await ports.setProtectedPort(s, 4, true), { ifIndex: 4, protected: true });
  assert.deepEqual(await ports.setUdld(s, { mode: 'normal', messageTimeSec: 30 }), { mode: 'normal', messageTimeSec: 30 });
  assert.deepEqual(await ports.setUdldPort(s, 4, 'aggressive'), { ifIndex: 4, udld: 'aggressive' });
  assert.deepEqual(await ports.setGreen(s, { energyDetect: true }), { energyDetect: true, shortReach: false });
  assert.deepEqual(await ports.setGreenPort(s, 4, 'energyDetect', true), { ifIndex: 4, kind: 'energyDetect', on: true });
  assert.deepEqual(s.sets.map((vbs) => vbs.map((x) => x.oid.replace(V, 'V') + '=' + x.value)), [
    ['V.132.1.1.1.4=2'],
    ['V.218.3.0=1', 'V.218.4.0=30'],
    ['V.218.1.1.2.4=2'],
    ['V.134.1.0=1'],
    ['V.134.8.1.2.4.1=1']
  ]);
});

test('a write the switch takes but does not keep is an error', async () => {
  // The switch answers the SET without error, but the value reads as before.
  const s = fakeSession(sample(), { afterSet: (vbs, values) => { for (const x of vbs) values[x.oid] = sample()[x.oid]; } });
  await assert.rejects(ports.setProtectedPort(s, 4, true), /reads not protected/);
  await assert.rejects(ports.setUdldPort(s, 4, 'normal'), /reads default/);
  await assert.rejects(ports.setGreenPort(s, 4, 'energyDetect', true), /reads off/);
  const r = fakeSession(sample(), { refuse: () => 'GeneralError' });
  await assert.rejects(ports.setGreenPort(r, 4, 'shortReach', true), /refused short reach on this port \(GeneralError\)\. The cause is unknown/);
  await assert.rejects(ports.setUdld(s, { mode: 'normal' }), /UDLD reads disabled/);
});

test('the writes refuse values the switch would not take, and send nothing', async () => {
  const s = fakeSession(sample());
  await assert.rejects(ports.setProtectedPort(s, 1000, true), /front-panel/);
  await assert.rejects(ports.setUdld(s, { mode: 'loud' }), /normal, aggressive or disabled/);
  await assert.rejects(ports.setUdld(s, { messageTimeSec: 5 }), /7, 15, 30, 60/);
  await assert.rejects(ports.setUdld(s, {}), /Nothing to change/);
  await assert.rejects(ports.setUdldPort(s, 4, 'on'), /normal, aggressive, disabled or default/);
  await assert.rejects(ports.setGreen(s, {}), /Nothing to change/);
  await assert.rejects(ports.setGreenPort(s, 4, 'sleep', true), /energyDetect or shortReach/);
  assert.equal(s.sets.length, 0);
});
