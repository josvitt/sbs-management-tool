'use strict';

/**
 * Supervised test of the ARP table, and ping and traceroute from the switch,
 * on one switch. Run it only with the owner's approval, on the test switch.
 *
 *   SBS_COMM=<community> node scripts/switch-test-diag.js <address> [--gateway=<address>] [--far=<address>] [results folder]
 *
 * It starts the app's own routes on 127.0.0.1 and goes through them, so the
 * requests are the ones the dashboard sends:
 *
 *   1. Reads the ARP table the way a full collection does.
 *   2. Pings the switch's own address (answers) and 192.0.2.1 (TEST-NET,
 *      never answers), and checks a host name is refused.
 *   3. Traces to the gateway (default: the first learned ARP entry) and to
 *      --far (default 8.8.8.8, at most 8 hops), reading as the page does,
 *      then removes each trace.
 *   4. Checks no ping or traceroute row is left and the saved flag did not
 *      change. Ping and traceroute rows are not configuration; nothing is
 *      saved. Ends with RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const http = require('http');

const args = process.argv.slice(2);
const host = args.find((a) => !a.startsWith('--'));
const opt = (k) => ((args.find((a) => a.startsWith('--' + k + '=')) || '').split('=')[1] || '');
const outDir = args.filter((a) => !a.startsWith('--'))[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-diag.js <address> [--gateway=<address>] [--far=<address>] [results folder]');
  process.exit(2);
}

const lines = [];
function say(msg) { const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + String(msg).split(community).join('<C>'); lines.push(l); console.log(l); }
const results = [];
function check(name, ok, detail) {
  results.push({ name, ok: !!ok, detail: detail || '' });
  say((ok ? 'PASS ' : 'FAIL ') + name + (detail ? ': ' + detail : ''));
  return !!ok;
}
const wait = (ms) => new Promise((r) => setTimeout(r, ms));

async function startApp() {
  const out = console.log;
  console.log = (...a) => { if (typeof a[0] === 'string' && /^\[[0-9T:.\-Z]+\] \[INFO\]/.test(a[0])) return; out(...a); };
  const app = require('../web');
  require('../routes/health')(app);
  require('../routes/diag')(app);
  const server = http.createServer(app);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  return server;
}

async function main() {
  const server = await startApp();
  const base = 'http://127.0.0.1:' + server.address().port;
  const target = { host, port: 161, version: '2c', community, timeout: 10000, retries: 0 };
  const post = async (p, body) => {
    const r = await fetch(base + p, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ target }, body || {})) });
    const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
    return Object.assign({ httpOk: r.ok, httpStatus: r.status }, b);
  };
  const core = require('../snmp-core');
  const diag = require('../switch-diag');
  const { getInt } = require('../snmp-write');
  const sess = core.buildSnmpSession(target);
  const SAVED = '1.3.6.1.4.1.9.6.1.101.1.13.0';
  const saved0 = await getInt(sess, SAVED);
  say('saved flag before: ' + saved0);
  const traces = [];
  const pinged = [host, '192.0.2.1'];

  try {
    // ---- 1. ARP --------------------------------------------------------------
    const h = await post('/api/health', { only: ['arpTable'] });
    const arp = (h.data || h).arpTable || [];
    check('read the ARP table', h.httpOk && arp.length > 0, h.error || nOf(arp.length));
    const val = (c) => (c ? (c.display !== undefined ? c.display : c.value) : '');
    for (const r of arp.slice(0, 10)) say('  ' + val(r.ip) + '  ' + val(r.mac) + '  VLAN ' + (val(r.vlan) || '-') + '  port ' + (val(r.port) || '-') + '  type ' + val(r.ipNetToMediaType));
    check('every row has an address and a MAC', arp.length && arp.every((r) => r.ip && r.mac));
    const gateway = opt('gateway') || (arp[0] && String(val(arp[0].ip))) || '';

    // ---- 2. ping -------------------------------------------------------------
    const p1 = await post('/api/diag/ping', { address: host, count: 4 });
    check('ping the switch itself: 4 of 4 answered', p1.httpOk && p1.sent === 4 && p1.received === 4, p1.error || JSON.stringify({ sent: p1.sent, received: p1.received, avgMs: p1.avgMs, result: p1.result }));
    const p2 = await post('/api/diag/ping', { address: '192.0.2.1', count: 2 });
    check('ping 192.0.2.1: nothing answers, result timeout', p2.httpOk && p2.received === 0 && p2.result === 'timeout' && p2.avgMs === null, p2.error || JSON.stringify({ sent: p2.sent, received: p2.received, result: p2.result }));
    const p3 = await post('/api/diag/ping', { address: 'gateway.example' });
    check('a host name is refused with 400', p3.httpStatus === 400, p3.error);

    // ---- 3. traceroute -------------------------------------------------------
    const trace = async (address, maxHops) => {
      const st = await post('/api/diag/traceroute/start', { address, maxHops });
      if (!check('start a traceroute to ' + address, st.httpOk && st.test, st.error || 'via ' + st.via)) return null;
      traces.push(st.test);
      let t = null;
      const until = Date.now() + 120000;
      while (Date.now() < until) {
        await wait(2000);
        t = await post('/api/diag/traceroute/read', { test: st.test });
        if (!t.httpOk || t.done) break;
      }
      check('it finishes', t && t.httpOk && t.done, (t && t.error) || '');
      for (const hp of (t && t.hops) || []) say('  hop ' + hp.hop + '  ' + (hp.address || '*') + '  ' + hp.times.map((x) => (x == null ? '*' : x + ' ms')).join(' '));
      const stop = await post('/api/diag/traceroute/stop', { test: st.test });
      check('remove it', stop.httpOk, stop.error);
      const after = await post('/api/diag/traceroute/read', { test: st.test });
      check('it is gone from the switch', !after.httpOk && /no longer/.test(after.error || ''), after.error || 'still there');
      return t;
    };
    if (gateway) {
      const t = await trace(gateway, 4);
      check('the gateway is reached at hop 1', t && t.reached && t.hops[0] && t.hops[0].address === gateway && t.hops[0].answered > 0,
        t ? JSON.stringify(t.hops[0] || null) : '');
    } else say('no gateway in the ARP table; its trace is skipped');
    const far = opt('far') || '8.8.8.8';
    const t2 = await trace(far, 8);
    check('the far trace lists its hops, at most 8', t2 && t2.hops.length > 0 && t2.hops.length <= 8 && t2.hops[0].answered > 0, t2 ? nOf(t2.hops.length) : '');
  } finally {
    // ---- 4. nothing left -----------------------------------------------------
    for (const test of traces) await post('/api/diag/traceroute/stop', { test });
    const leftTraces = [];
    for (const test of traces) if ((await getInt(sess, diag.TRACE + '.2.1.27.' + diag.testIndex(test))) != null) leftTraces.push(test);
    const leftPings = [];
    for (const ip of pinged) if ((await getInt(sess, diag.PING + '.15.1.4.' + ip)) != null) leftPings.push(ip);
    check('no traceroute row is left', !leftTraces.length, leftTraces.join(', '));
    check('no ping row is left', !leftPings.length, leftPings.join(', '));
    const saved1 = await getInt(sess, SAVED);
    check('the saved flag did not change', saved1 === saved0, saved0 + ' then ' + saved1);
    say(!leftTraces.length && !leftPings.length ? 'RESTORED OK' : 'NOT RESTORED');
    try { sess.close(); } catch (e) { /* closing */ }
  }
  finish(server);
}

function nOf(n) { return n + (n === 1 ? ' row' : ' rows'); }

function finish(server) {
  const failed = results.filter((r) => !r.ok).length;
  const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
  console.log(verdict);
  lines.push(verdict);
  console.log('Nothing was saved to startup.');
  if (outDir) {
    fs.mkdirSync(outDir, { recursive: true });
    const file = path.join(outDir, 'switch-test-diag-' + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
    fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
    console.log('Wrote ' + file);
  }
  server.close();
  setTimeout(() => process.exit(failed ? 1 : 0), 200);
}

main().catch((e) => { console.error(e); process.exit(1); });
