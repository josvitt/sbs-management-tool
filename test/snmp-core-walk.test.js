'use strict';

// The speed changes of v1.5.0 in snmp-core.js, which the lab tools read
// with, offline: the per-switch request limiter and the multi-column walk.
// The Go server's collector has its own (go/internal/collector).
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const core = require('../snmp-core');

const T = snmp.ObjectType;
const cmp = core.oidCompare;

// A tiny agent: sorted varbinds, answering GETBULK the way a switch does
// (repetitions run on past the end of a column into whatever follows).
function agent(rows, opts) {
  const o = opts || {};
  const list = rows.map(([oid, value]) => ({ oid, type: T.Integer, value })).sort((a, b) => cmp(a.oid, b.oid));
  const after = (oid) => list.find((vb) => cmp(vb.oid, oid) > 0) || { oid, type: T.EndOfMibView, value: null };
  const stats = { bulk: 0, maxVarbinds: 0 };
  const session = {
    version: snmp.Version2c,
    getBulk(oids, nonRep, reps, cb) {
      stats.bulk++;
      if (o.failMulti && oids.length > 1) return setImmediate(() => cb(new snmp.RequestFailedError('genErr', 5)));
      if (o.tooBigOver && oids.length * reps > o.tooBigOver) return setImmediate(() => cb(new snmp.RequestFailedError('tooBig', 1)));
      stats.maxVarbinds = Math.max(stats.maxVarbinds, oids.length * reps);
      const out = oids.map((start) => {
        const col = [];
        let cur = start;
        for (let i = 0; i < reps; i++) { const n = after(cur); col.push(n); if (n.type === T.EndOfMibView) break; cur = n.oid; }
        return col;
      });
      setImmediate(() => cb(null, out));
    },
    getNext(oids, cb) { setImmediate(() => cb(null, oids.map(after))); }
  };
  return { session, stats };
}

const walk = (session, base, options) => new Promise((resolve, reject) => {
  core.boundedWalk(session, base, Object.assign({ raw: true, paceMs: 0 }, options || {}),
    (error, rows) => (error && !rows.length ? reject(error) : resolve(rows)));
});

// Two columns of different lengths, and a neighbouring table that must never
// leak in (the over-fetch the boundary rule exists for).
const TABLE = [];
for (let i = 1; i <= 3; i++) TABLE.push(['1.3.6.1.4.1.99.1.1.2.' + i, i]);
for (let i = 1; i <= 25; i++) TABLE.push(['1.3.6.1.4.1.99.1.1.3.' + i, 100 + i]);
TABLE.push(['1.3.6.1.4.1.99.2.1.1.1', 999]);
const COL_A = '1.3.6.1.4.1.99.1.1.2';
const COL_B = '1.3.6.1.4.1.99.1.1.3';

test('columns walked together give exactly the rows of separate walks, in fewer requests', async () => {
  const one = agent(TABLE);
  const separate = [...await walk(one.session, COL_A), ...await walk(one.session, COL_B)];
  const before = one.stats.bulk;
  const two = agent(TABLE);
  const together = await walk(two.session, [COL_A, COL_B]);
  assert.deepEqual(together.map((r) => r.oid), separate.map((r) => r.oid));
  assert.ok(!together.some((r) => r.oid.startsWith('1.3.6.1.4.1.99.2.')), 'nothing from the next table');
  assert.ok(two.stats.bulk < before, `together ${two.stats.bulk} < separate ${before}`);
});

test('a reply the switch calls too big is asked for again, smaller', async () => {
  const a = agent(TABLE, { tooBigOver: 10 });
  const rows = await walk(a.session, [COL_A, COL_B]);
  assert.equal(rows.length, 28);
  assert.ok(a.stats.maxVarbinds <= 10);
});

test('an error status on a combined request falls back to one walk per column', async () => {
  const a = agent(TABLE, { failMulti: true });
  const rows = await walk(a.session, [COL_A, COL_B]);
  assert.equal(rows.length, 28);
});

test('maxRows applies to each column of a combined walk', async () => {
  const a = agent(TABLE);
  const rows = await walk(a.session, [COL_A, COL_B], { maxRows: 5 });
  assert.equal(rows.filter((r) => r.oid.startsWith(COL_A + '.')).length, 3);
  assert.equal(rows.filter((r) => r.oid.startsWith(COL_B + '.')).length, 5);
});

test('requests to one switch are spaced to the budget, across sessions', async () => {
  const sent = [];
  const fake = () => ({ get: (oids, cb) => { sent.push(Date.now()); setImmediate(() => cb(null, [])); } });
  const s1 = core.limitRequests(fake(), '192.0.2.50', 161);
  const s2 = core.limitRequests(fake(), '192.0.2.50', 161);
  await Promise.all([0, 1, 2, 3, 4, 5].map((i) => new Promise((res) => (i % 2 ? s1 : s2).get(['1.3'], res))));
  const gap = 1000 / core.MAX_REQUESTS_PER_SEC;
  // Timers may run late under load, never meaningfully early, so the span of
  // the six sends is at least five gaps, less 2 ms of clock rounding: the
  // first send can be stamped a millisecond after its turn was worked out
  // (Date.now ticks in between), and a timer can fire a millisecond before
  // Date.now says its delay is up (its clock is the loop's, kept in whole
  // milliseconds). Node 24 on CI measured 48 for 50 once.
  assert.ok(sent[sent.length - 1] - sent[0] >= 5 * gap - 2, 'span ' + (sent[sent.length - 1] - sent[0]));
});
