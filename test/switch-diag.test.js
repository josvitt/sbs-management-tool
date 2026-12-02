'use strict';

// Ping from the switch (switch-diag.js), against a fake switch that runs a
// ping the way .253 did on 2 Dec 2026: the row reads incomplete(10) while
// the echoes go out, then ok(1) or timeout(2), times in milliseconds.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const { fakeSession } = require('./support/fake-snmp');
const diag = require('../switch-diag');

const T = snmp.ObjectType;
const P = diag.PING;
const col = (c, ip) => P + '.' + c + '.1.4.' + ip;

/** A switch that answers a ping to `ip` after `polls` reads, with `received` replies. */
function pingingSwitch(ip, received, polls) {
  const values = {};
  let left = polls;
  const s = fakeSession(values, {
    afterSet(vbs, v) {
      for (const vb of vbs) {
        if (vb.oid === col(15, ip) && vb.value === 4) {
          v[col(15, ip)] = [T.Integer, 1];
          Object.assign(v, { [col(8, ip)]: [T.Counter, 0], [col(9, ip)]: [T.Counter, 0], [col(10, ip)]: [T.Integer, 0],
            [col(11, ip)]: [T.Integer, 0], [col(12, ip)]: [T.Integer, 0], [col(13, ip)]: [T.Integer, 10] });
        }
        if (vb.oid === col(15, ip) && vb.value === 6) for (const k of Object.keys(v)) if (k.endsWith('.1.4.' + ip)) delete v[k];
      }
    }
  });
  const get = s.get.bind(s);
  s.get = (oids, cb) => {
    if (oids.includes(col(13, ip)) && values[col(13, ip)] && --left <= 0) {
      Object.assign(values, { [col(8, ip)]: [T.Counter, 3], [col(9, ip)]: [T.Counter, received], [col(10, ip)]: [T.Integer, 1],
        [col(11, ip)]: [T.Integer, 2], [col(12, ip)]: [T.Integer, 4], [col(13, ip)]: [T.Integer, received ? 1 : 2] });
    }
    return get(oids, cb);
  };
  return { s, values };
}

test('a ping is one PDU with createAndGo, is polled to the end, and its row is removed', async () => {
  const { s, values } = pingingSwitch('192.0.2.10', 3, 2);
  const r = await diag.ping(s, '192.0.2.10', { count: 3, stepMs: 1 });
  assert.deepEqual(s.sets[0], [
    { oid: col(3, '192.0.2.10'), type: T.Integer, value: 3 },
    { oid: col(4, '192.0.2.10'), type: T.Integer, value: 64 },
    { oid: col(5, '192.0.2.10'), type: T.Integer, value: 2000 },
    { oid: col(15, '192.0.2.10'), type: T.Integer, value: 4 }]);
  assert.deepEqual(s.sets[s.sets.length - 1], [{ oid: col(15, '192.0.2.10'), type: T.Integer, value: 6 }]);
  assert.equal(Object.keys(values).length, 0, 'nothing left on the switch');
  assert.deepEqual({ sent: r.sent, received: r.received, lost: r.lost, minMs: r.minMs, avgMs: r.avgMs, maxMs: r.maxMs, result: r.result },
    { sent: 3, received: 3, lost: 0, minMs: 1, avgMs: 2, maxMs: 4, result: 'ok' });
});

test('a ping nothing answers reports no times and the timeout', async () => {
  const { s } = pingingSwitch('192.0.2.1', 0, 1);
  const r = await diag.ping(s, '192.0.2.1', { count: 3, stepMs: 1 });
  assert.equal(r.received, 0);
  assert.equal(r.lost, 3);
  assert.equal(r.avgMs, null);
  assert.equal(r.result, 'timeout');
});

test('a ping refuses a bad address or count before sending anything, and a target already being pinged', async () => {
  const { s, values } = pingingSwitch('192.0.2.10', 3, 1);
  await assert.rejects(diag.ping(s, 'switch.example', {}), /must be an IPv4 address/);
  await assert.rejects(diag.ping(s, '192.0.2.10', { count: 50 }), /is 1 to 10/);
  assert.equal(s.sets.length, 0);
  values[col(15, '192.0.2.10')] = [T.Integer, 1];
  await assert.rejects(diag.ping(s, '192.0.2.10', {}), /already running/);
  assert.equal(s.sets.length, 0);
});
