'use strict';

/**
 * Ping and traceroute run from the switch itself, over SNMP.
 *
 * Ping: one row of rsPingInetTable (CISCOSB-application.mib), indexed by
 * the target as InetAddressType.length.address. The switch took the count,
 * size, timeout and createAndGo in one PDU, ran the pings, and reported
 * them in the row (probe of 2 Dec 2026 on .253, firmware 4.1.x):
 * rsPingInetCompletionStatus reads incomplete(10) while it runs, then ok(1)
 * or why it failed; the times are in milliseconds. The row stays until it is
 * destroyed, so a run always ends by destroying it.
 *
 * Nothing here is configuration: these rows are not in the running
 * configuration and the switch's saved flag does not change
 * (docs/SWITCH-NOTES.md), and a SET of them tells no write listener
 * (snmp-core TEST_TABLES).
 */

const { setVarbinds, tryForms, getInt, nameIndex, I, G, OCT, ROW } = require('./snmp-write');
const { getChunk } = require('./switch-read');
const snmp = require('net-snmp');

const V = '1.3.6.1.4.1.9.6.1.101';
const PING = V + '.35.4.2.1';   // rsPingInetEntry
const P = { count: 3, size: 4, timeout: 5, sent: 8, received: 9, min: 10, avg: 11, max: 12, completion: 13, status: 15 };
const COMPLETION = { 1: 'ok', 2: 'timeout', 3: 'net-unreachable', 4: 'host-unreachable', 5: 'protocol-unreachable',
  6: 'time-to-live-exceeded', 7: 'reassembly-time-exceeded', 8: 'unable-to-send', 9: 'bad-reply-data', 10: 'incomplete' };
const RUNNING = 10;

const IPV4 = /^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}$/;

function checkAddress(address) {
  const a = String(address == null ? '' : address).trim();
  if (!IPV4.test(a)) throw new Error('The address must be an IPv4 address, such as 192.0.2.1.');
  return a;
}
function checkRange(v, lo, hi, what, dflt) {
  if (v == null || v === '') return dflt;
  const n = Number(v);
  if (!Number.isInteger(n) || n < lo || n > hi) throw new Error(what + ' is ' + lo + ' to ' + hi + '.');
  return n;
}

const pingIndex = (ip) => '1.4.' + ip;
const pingOid = (col, ip) => PING + '.' + col + '.' + pingIndex(ip);
const wait = (ms) => new Promise((r) => setTimeout(r, ms));

/**
 * Ping `address` from the switch: `count` echoes (1 to 10, default 4),
 * each waited for `timeoutMs` (default 2000). Resolves when the switch says
 * the run is done: { address, sent, received, lost, minMs, avgMs, maxMs,
 * result, via }. Times are null when nothing answered.
 */
async function ping(session, address, opts) {
  const o = opts || {};
  const ip = checkAddress(address);
  const count = checkRange(o.count, 1, 10, 'The count', 4);
  const timeoutMs = checkRange(o.timeoutMs, 500, 5000, 'The timeout', 2000);
  const status = pingOid(P.status, ip);
  if ((await getInt(session, status)) != null) throw new Error('A ping to ' + ip + ' is already running on the switch. Try again in a few seconds.');
  const r = await tryForms(session, [
    ['count, size, timeout and createAndGo in one PDU',
      [[I(pingOid(P.count, ip), count), I(pingOid(P.size, ip), 64), I(pingOid(P.timeout, ip), timeoutMs), I(status, ROW.createAndGo)]]]
  ], async () => (await getInt(session, status)) != null, [I(status, ROW.destroy)]);
  try {
    // The switch sends one echo a second or so; give each its timeout and
    // a few seconds over before calling the run lost.
    const limitMs = count * (timeoutMs + 1000) + 5000;
    const until = Date.now() + limitMs;
    const cols = ['sent', 'received', 'min', 'avg', 'max', 'completion'];
    let v = {};
    for (;;) {
      await wait(o.stepMs || 1000);
      const vbs = await getChunk(session, cols.map((c) => pingOid(P[c], ip)));
      v = {};
      cols.forEach((c, i) => { const vb = vbs[i]; v[c] = vb && !snmp.isVarbindError(vb) ? Number(vb.value) : null; });
      if (v.completion != null && v.completion !== RUNNING) break;
      if (Date.now() > until) throw new Error('The switch started the ping but did not finish it in ' + Math.round(limitMs / 1000) + ' s.');
    }
    const answered = (v.received || 0) > 0;
    return {
      address: ip, sent: v.sent, received: v.received, lost: (v.sent || 0) - (v.received || 0),
      minMs: answered ? v.min : null, avgMs: answered ? v.avg : null, maxMs: answered ? v.max : null,
      result: COMPLETION[v.completion] || String(v.completion), via: r.via
    };
  } finally {
    await setVarbinds(session, [I(status, ROW.destroy)]).catch(() => {});
  }
}

// ---- traceroute ----

/*
 * Traceroute: the standard traceRouteCtlTable (DISMAN-TRACEROUTE-MIB),
 * index owner.testName. Proven on .253 on 2 Dec 2026: target, timeout,
 * probes a hop, max TTL, adminStatus enabled and createAndGo in one PDU
 * start it; the results row's operStatus goes from 1 to 2 when done.
 *
 * The switch files the test under an owner of its own: 32 bytes that look
 * like the request's community, NUL-padded, whatever owner was sent. A GET
 * by the index the app sent still answers, so every row is read by GET and
 * nothing here walks these tables or shows an index from them.
 *
 * traceRouteHopsTable is not there; each probe is a row of
 * traceRouteProbeHistoryTable, index owner.test.history.hop.probe, where
 * history counts every probe of the run from 1 ((hop-1) x probes + probe).
 */
const TRACE = '1.3.6.1.2.1.81.1';
const CTL = TRACE + '.2.1';      // traceRouteCtlEntry
const RES = TRACE + '.3.1';      // traceRouteResultsEntry
const HIST = TRACE + '.4.1';     // traceRouteProbeHistoryEntry
const C = { targetType: 3, target: 4, timeout: 7, probes: 8, maxTtl: 10, admin: 21, status: 27 };
const R = { oper: 1, curHop: 2, successes: 7 };
const HC = { addressType: 4, address: 5, ms: 6, status: 7 };
const RESPONSE_RECEIVED = 1;     // OperationResponseStatus
const OWNER = 'sbs-tool';
const TRACE_TIMEOUT_S = 2;
const TRACE_PROBES = 3;

const testIndex = (test) => nameIndex(OWNER) + '.' + nameIndex(test);
const ctlOid = (col, test) => CTL + '.' + col + '.' + testIndex(test);
const TEST_NAME = /^sbs-[0-9a-z]{4,24}$/;

function checkTest(test) {
  const t = String(test == null ? '' : test);
  if (!TEST_NAME.test(t)) throw new Error('The test must be one this app started.');
  return t;
}

/**
 * Start a traceroute from the switch to `address`, at most `maxHops` hops
 * (1 to 30, default 15), three probes a hop, each waited for 2 s. Resolves
 * { test, address, maxHops, via }; read it with readTrace, end it with
 * stopTrace.
 */
async function startTrace(session, address, opts) {
  const o = opts || {};
  const ip = checkAddress(address);
  const maxHops = checkRange(o.maxHops, 1, 30, 'The number of hops', 15);
  const test = 'sbs-' + Date.now().toString(36) + Math.floor(Math.random() * 1296).toString(36).padStart(2, '0');
  const status = ctlOid(C.status, test);
  const r = await tryForms(session, [
    ['target, timeout, probes, hops, enabled and createAndGo in one PDU', [[
      I(ctlOid(C.targetType, test), 1), OCT(ctlOid(C.target, test), Buffer.from(ip.split('.').map(Number))),
      G(ctlOid(C.timeout, test), TRACE_TIMEOUT_S), G(ctlOid(C.probes, test), TRACE_PROBES), G(ctlOid(C.maxTtl, test), maxHops),
      I(ctlOid(C.admin, test), 1), I(status, ROW.createAndGo)]]]
  ], async () => (await getInt(session, status)) != null, [I(status, ROW.destroy)]);
  return { test, address: ip, maxHops, via: r.via };
}

const ipOf = (v) => (Buffer.isBuffer(v) && v.length === 4 ? Array.from(v).join('.') : null);
const numOf = (vb) => (vb && !snmp.isVarbindError(vb) && vb.value != null ? Number(vb.value) : null);

/**
 * Where a traceroute has got to: { test, address, done, reached, hops: [{
 * hop, address, sent, answered, times: [ms | null per probe] }] }. done once
 * the results row's operStatus reads completed(2).
 */
async function readTrace(session, test) {
  const t = checkTest(test);
  const idx = testIndex(t);
  const head = await getChunk(session, [RES + '.' + R.oper + '.' + idx, RES + '.' + R.curHop + '.' + idx, RES + '.' + R.successes + '.' + idx,
    ctlOid(C.maxTtl, t), ctlOid(C.probes, t), ctlOid(C.target, t)]);
  const maxTtl = numOf(head[3]);
  if (maxTtl == null) throw new Error('That traceroute is no longer on the switch.');
  const done = numOf(head[0]) === 2;
  const probes = numOf(head[4]) || TRACE_PROBES;
  const upTo = Math.min(numOf(head[1]) || 0, maxTtl);
  const address = ipOf(head[5] && head[5].value);
  const hops = [];
  const cols = ['address', 'ms', 'status'];
  for (let hop = 1; hop <= upTo; hop++) {
    const oids = [];
    for (let p = 1; p <= probes; p++) {
      const hist = (hop - 1) * probes + p;
      for (const c of cols) oids.push(HIST + '.' + HC[c] + '.' + idx + '.' + hist + '.' + hop + '.' + p);
    }
    const vbs = await getChunk(session, oids);
    const times = [];
    let at = null;
    let sent = 0;
    for (let p = 0; p < probes; p++) {
      const [a, ms, st] = vbs.slice(p * cols.length, (p + 1) * cols.length);
      if (numOf(st) == null) continue;             // not sent yet
      sent++;
      const ok = numOf(st) === RESPONSE_RECEIVED;
      times.push(ok ? numOf(ms) : null);
      if (ok && !at) at = ipOf(a && a.value);
    }
    if (!sent) break;
    hops.push({ hop, address: at, sent, answered: times.filter((x) => x != null).length, times });
  }
  const reached = (numOf(head[2]) || 0) > 0 || (!!address && hops.some((h) => h.address === address));
  return { test: t, address, done, reached, hops };
}

/** Remove a traceroute's row from the switch (its results and history go with it). */
async function stopTrace(session, test) {
  const t = checkTest(test);
  await setVarbinds(session, [I(ctlOid(C.status, t), ROW.destroy)]);
  return { test: t, removed: true };
}

module.exports = { ping, startTrace, readTrace, stopTrace, checkAddress, PING, COMPLETION, TRACE, OWNER, testIndex };
