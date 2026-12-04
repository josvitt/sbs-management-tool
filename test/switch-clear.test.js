'use strict';
// Reset buttons (switch-clear.js): the exact SET each one sends.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const clr = require('../switch-clear');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;

test('each counter clears with one SET of its action object', async () => {
  const s = fakeSession({});
  await clr.clearCounters(s, 'queues', { ifIndex: 3 });
  await clr.clearCounters(s, 'queues', {});
  await clr.clearCounters(s, 'aclDenies', { ifIndex: 0 });
  await clr.clearCounters(s, 'poe', {});
  await clr.clearCounters(s, 'poe', { ifIndex: 5 });
  await clr.clearCounters(s, 'lldp', { ports: [1, 2, 9] });
  assert.deepEqual(s.sets, [
    [{ oid: clr.OID.queues, type: T.Integer, value: 3 }],
    [{ oid: clr.OID.queues, type: T.Integer, value: 0 }],
    [{ oid: clr.OID.aclDenies, type: T.Integer, value: 0 }],
    [{ oid: clr.OID.poe, type: T.Integer, value: clr.POE_ALL }],
    [{ oid: clr.OID.poe, type: T.Integer, value: 5 }],
    [{ oid: clr.OID.lldp, type: T.OctetString, value: Buffer.from([0xc0, 0x80]).toString() }]]);
});

test('storm control clears one port at a time, every traffic kind with the port in one PDU', async () => {
  const s = fakeSession({});
  await clr.clearCounters(s, 'storm', { ports: [4, 7] });
  assert.deepEqual(s.sets, [
    [{ oid: clr.OID.stormTraffic, type: T.Integer, value: 6 }, { oid: clr.OID.stormPort, type: T.Integer, value: 4 }],
    [{ oid: clr.OID.stormTraffic, type: T.Integer, value: 6 }, { oid: clr.OID.stormPort, type: T.Integer, value: 7 }]]);
});

test('a port’s MAC addresses clear by its ifIndex, never every port at once', async () => {
  const s = fakeSession({});
  await clr.clearPortMacs(s, 12);
  assert.deepEqual(s.sets, [[{ oid: clr.OID.macs, type: T.Integer, value: 12 }]]);
  await assert.rejects(clr.clearPortMacs(s, 0), /must be/);
  await assert.rejects(clr.clearCounters(s, 'storm', { ifIndex: 0 }), /must be/);
  await assert.rejects(clr.clearCounters(s, 'everything', {}), /must be/);
  assert.equal(s.sets.length, 1);
});
