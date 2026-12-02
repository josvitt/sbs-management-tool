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

// Traceroute, as .253 ran one on 2 Dec 2026: the control row read back by
// the index sent, the results row operStatus 2 when done, and one probe
// history row a probe, history counting every probe of the run.
const TR = diag.TRACE;
const idx = (test) => diag.testIndex(test);

function tracingSwitch(target, hops) {
  const values = {};
  const s = fakeSession(values, {
    afterSet(vbs, v) {
      for (const vb of vbs) {
        const m = vb.oid.match(/^1\.3\.6\.1\.2\.1\.81\.1\.2\.1\.27\.(.+)$/);
        if (!m) continue;
        const i = m[1];
        if (vb.value === 6) { for (const k of Object.keys(v)) if (k.startsWith('1.3.6.1.2.1.81.1.') && k.includes('.' + i)) delete v[k]; continue; }
        v[TR + '.2.1.27.' + i] = [T.Integer, 1];
        v[TR + '.3.1.1.' + i] = [T.Integer, 2];
        v[TR + '.3.1.2.' + i] = [T.Gauge, hops.length];
        v[TR + '.3.1.7.' + i] = [T.Gauge, hops[hops.length - 1][0] === target ? 3 : 0];
        hops.forEach(([addr, times], h) => times.forEach((ms, p) => {
          const k = '.' + i + '.' + (h * 3 + p + 1) + '.' + (h + 1) + '.' + (p + 1);
          v[TR + '.4.1.4' + k] = [T.Integer, ms == null ? 0 : 1];
          v[TR + '.4.1.5' + k] = [T.OctetString, ms == null ? Buffer.alloc(0) : Buffer.from(addr.split('.').map(Number))];
          v[TR + '.4.1.6' + k] = [T.Gauge, ms == null ? 2000 : ms];
          v[TR + '.4.1.7' + k] = [T.Integer, ms == null ? 4 : 1];
        }));
      }
    }
  });
  return { s, values };
}

test('a traceroute starts in one PDU, reads each probe by GET, and its row is removed', async () => {
  const { s, values } = tracingSwitch('192.0.2.99', [['192.0.2.254', [10, 90, 30]], [null, [null, null, null]], ['192.0.2.99', [10, 10, 30]]]);
  const r = await diag.startTrace(s, '192.0.2.99', { maxHops: 8 });
  assert.match(r.test, /^sbs-[0-9a-z]+$/);
  const c = (n) => TR + '.2.1.' + n + '.' + idx(r.test);
  assert.deepEqual(s.sets[0].map((vb) => [vb.oid, vb.type, vb.value]), [
    [c(3), T.Integer, 1], [c(4), T.OctetString, Buffer.from([192, 0, 2, 99]).toString()], [c(7), T.Gauge, 2], [c(8), T.Gauge, 3],
    [c(10), T.Gauge, 8], [c(21), T.Integer, 1], [c(27), T.Integer, 4]]);
  values[c(10)] = [T.Gauge, 8]; values[c(8)] = [T.Gauge, 3]; values[c(4)] = [T.OctetString, Buffer.from([192, 0, 2, 99])];
  const t = await diag.readTrace(s, r.test);
  assert.equal(t.done, true);
  assert.equal(t.reached, true);
  assert.deepEqual(t.hops, [
    { hop: 1, address: '192.0.2.254', sent: 3, answered: 3, times: [10, 90, 30] },
    { hop: 2, address: null, sent: 3, answered: 0, times: [null, null, null] },
    { hop: 3, address: '192.0.2.99', sent: 3, answered: 3, times: [10, 10, 30] }]);
  assert.ok(!s.asked.some((o) => String(o).startsWith('next:')), 'read by GET, never walked');
  await diag.stopTrace(s, r.test);
  assert.deepEqual(s.sets[s.sets.length - 1].map((vb) => [vb.oid, vb.value]), [[c(27), 6]]);
  await assert.rejects(diag.readTrace(s, r.test), /no longer on the switch/);
});

test('traceroute refuses a test this app did not start and a bad hop count', async () => {
  const { s } = tracingSwitch('192.0.2.99', [['192.0.2.99', [1, 1, 1]]]);
  await assert.rejects(diag.readTrace(s, '../x'), /one this app started/);
  await assert.rejects(diag.stopTrace(s, 'other'), /one this app started/);
  await assert.rejects(diag.startTrace(s, '192.0.2.99', { maxHops: 99 }), /is 1 to 30/);
  assert.equal(s.sets.length, 0);
});
