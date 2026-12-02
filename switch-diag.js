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

const { setVarbinds, tryForms, getInt, I, ROW } = require('./snmp-write');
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

module.exports = { ping, checkAddress, PING, COMPLETION };
