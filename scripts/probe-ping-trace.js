'use strict';

/**
 * Probe: the ARP table, and how a Cisco C1200/C1300 runs a ping and a
 * traceroute over SNMP.
 *
 *   node scripts/probe-ping-trace.js <switch address> [--write] [--trace=<address>]
 *
 * Without --write it only reads: the ARP tables (ipNetToMediaTable,
 * ipNetToPhysicalTable, the Cisco ARP scalars and static table), and every
 * row already in the ping tables (rsPingTable, rsPingInetTable, the standard
 * pingCtlTable) and the traceroute tables (traceRouteCtlTable and its result,
 * hop and history tables, rlTraceRoute). A ping or traceroute run from the
 * switch's own web page leaves rows there: those are the rows the switch made
 * itself (MODULE-STANDARD rule 6), printed byte for byte.
 *
 * With --write (needs Joe's typed OK) it also tries each way of starting a
 * ping (to the switch's own address, which answers, and 192.0.2.1, TEST-NET,
 * which never does) and a traceroute (to --trace, default 8.8.8.8, at most 8
 * hops, one probe a hop), polls each until it finishes, prints what the
 * switch reported, and removes every row it made. Ping and traceroute rows
 * are not configuration: nothing here changes the running configuration, and
 * nothing is saved.
 *
 * Touched, then removed: ping rows for the switch's address and 192.0.2.1,
 * traceroute rows owned by "sbsprobe".
 *
 * Community from SBS_COMM; it is never printed. Last line: CLEAN or NOT CLEAN.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const path = require('path');
const root = path.resolve(__dirname, '..');
const snmp = require(path.join(root, 'node_modules', 'net-snmp'));
const core = require(path.join(root, 'snmp-core'));

const args = process.argv.slice(2);
const host = args.find((a) => !a.startsWith('--'));
const write = args.includes('--write');
const traceTo = (((args.find((a) => a.startsWith('--trace=')) || '').slice(8)) || '8.8.8.8').split(',');
const traceOnly = args.includes('--trace-only');
const community = process.env.SBS_COMM;
if (!host || !community) { console.error('Usage: SBS_COMM=<community> node scripts/probe-ping-trace.js <address> [--write] [--trace=<address>]'); process.exit(2); }
const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
const sess = core.buildSnmpSession(target);

const OT = snmp.ObjectType;
const V = '1.3.6.1.4.1.9.6.1.101';
const T = {
  sysDescr: '1.3.6.1.2.1.1.1.0',
  arpMedia: '1.3.6.1.2.1.4.22.1',
  arpPhys: '1.3.6.1.2.1.4.35.1',
  arpCisco: V + '.26.4',
  ping: V + '.35.4.1.1',       // rsPingTable
  pingInet: V + '.35.4.2.1',   // rsPingInetTable
  pingStd: '1.3.6.1.2.1.80',   // DISMAN-PING-MIB
  trace: '1.3.6.1.2.1.81',     // DISMAN-TRACEROUTE-MIB
  rlTrace: V + '.81',
  traceTuning: V + '.29.8.18'
};
const RS = { active: 1, notInService: 2, createAndGo: 4, createAndWait: 5, destroy: 6 };

const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const say = (m) => console.log('[' + new Date().toISOString().slice(11, 19) + '] ' + String(m).split(community).join('<C>'));
const TYPE_NAME = Object.fromEntries(Object.entries(OT).map(([k, v]) => [v, k]));
function show(vb) {
  if (!vb) return '(none)';
  if (snmp.isVarbindError(vb)) return snmp.varbindError(vb);
  const v = vb.value;
  const t = TYPE_NAME[vb.type] || vb.type;
  if (Buffer.isBuffer(v)) {
    const printable = v.length && /^[\x20-\x7e]*$/.test(v.toString('latin1'));
    return t + ' ' + (v.length ? v.toString('hex') : '(empty)') + ' [' + v.length + ']' + (printable ? ' "' + v.toString('latin1') + '"' : '');
  }
  return t + ' ' + v;
}
function get(oids) {
  return new Promise((resolve) => sess.get(oids, (e, vbs) => resolve(e ? oids.map((o) => ({ oid: o, type: OT.NoSuchObject, value: null, err: e.message })) : vbs)));
}
function set(vbs) {
  return new Promise((resolve) => sess.set(vbs, (e, res) => {
    if (e) return resolve({ ok: false, err: e.message });
    const bad = (res || []).find((vb) => snmp.isVarbindError(vb));
    resolve(bad ? { ok: false, err: snmp.varbindError(bad) } : { ok: true });
  }));
}
function walk(base, max) {
  return new Promise((resolve) => {
    const rows = [];
    sess.subtree(base, 20, (vbs) => {
      for (const vb of vbs) if (!snmp.isVarbindError(vb)) rows.push(vb);
      if (rows.length >= (max || 2000)) return true;
    }, (e) => resolve({ rows, err: e ? e.message : null }));
  });
}
const I = (oid, value) => ({ oid, type: OT.Integer, value });
const U = (oid, value) => ({ oid, type: OT.Gauge, value });
const S = (oid, value) => ({ oid, type: OT.OctetString, value: Buffer.isBuffer(value) ? value : Buffer.from(String(value), 'latin1') });
const ipBytes = (ip) => Buffer.from(ip.split('.').map(Number));
const idxStr = (s) => (s.length ? s.length + '.' + Array.from(Buffer.from(s)).join('.') : '0');

async function dump(label, base, max, limit) {
  const r = await walk(base, max);
  say(label + ' (' + base + '): ' + r.rows.length + ' varbinds' + (r.err ? ', walk ended: ' + r.err : ''));
  r.rows.slice(0, limit || 400).forEach((vb) => say('  ' + vb.oid.slice(base.length) + ' = ' + show(vb)));
  if (r.rows.length > (limit || 400)) say('  ... ' + (r.rows.length - (limit || 400)) + ' more not shown');
  return r.rows;
}
const keyOf = (rows) => rows.map((vb) => vb.oid).sort().join('\n');

// ---- ping --------------------------------------------------------------------

async function pingInet(ip, label) {
  const idx = '1.4.' + ip;   // InetAddressType ipv4(1), InetAddress as length + 4 bytes
  const col = (c) => T.pingInet + '.' + c + '.' + idx;
  const forms = [
    ['count, size, timeout and createAndGo in one PDU', [[I(col(3), 3), I(col(4), 64), I(col(5), 2000), I(col(15), RS.createAndGo)]]],
    ['type, address, count, timeout and createAndGo in one PDU', [[I(col(1), 1), S(col(2), ipBytes(ip)), I(col(3), 3), I(col(5), 2000), I(col(15), RS.createAndGo)]]],
    ['createAndGo alone', [[I(col(15), RS.createAndGo)]]],
    ['createAndWait, count and timeout, then active', [[I(col(15), RS.createAndWait)], [I(col(3), 3), I(col(5), 2000)], [I(col(15), RS.active)]]]
  ];
  return runPing('rsPingInetTable', label, ip, forms, col, { status: 15, sent: 8, recv: 9, min: 10, avg: 11, max: 12, done: 13, stamp: 14 });
}
async function pingV4(ip, label) {
  const col = (c) => T.ping + '.' + c + '.' + ip;
  const forms = [
    ['count, size, timeout and createAndGo in one PDU', [[I(col(2), 3), I(col(3), 64), I(col(4), 2000), I(col(14), RS.createAndGo)]]],
    ['createAndGo alone', [[I(col(14), RS.createAndGo)]]]
  ];
  return runPing('rsPingTable', label, ip, forms, col, { status: 14, sent: 7, recv: 8, min: 9, avg: 10, max: 11, done: 12, stamp: 13 });
}
async function runPing(table, label, ip, forms, col, C) {
  say(table + ': ping ' + label + ' (' + ip + ')');
  const before = await get([col(C.status)]);
  if (before[0] && !snmp.isVarbindError(before[0])) { say('  a row is already there (status ' + before[0].value + '); left alone'); return null; }
  for (const [name, steps] of forms) {
    let ok = true;
    for (let i = 0; i < steps.length; i++) {
      const r = await set(steps[i]);
      if (!r.ok) { say('  form "' + name + '": step ' + (i + 1) + ' refused: ' + r.err); ok = false; break; }
    }
    if (!ok) { await set([I(col(C.status), RS.destroy)]); continue; }
    say('  form "' + name + '": accepted');
    const t0 = Date.now();
    let last = null;
    while (Date.now() - t0 < 25000) {
      await wait(1000);
      const vbs = await get([C.status, C.sent, C.recv, C.min, C.avg, C.max, C.done, C.stamp].map(col));
      last = vbs;
      const line = ['status', 'sent', 'recv', 'min', 'avg', 'max', 'done', 'stamp'].map((n, i) => n + '=' + show(vbs[i])).join(' ');
      say('  +' + Math.round((Date.now() - t0) / 1000) + 's ' + line);
      const done = vbs[6] && !snmp.isVarbindError(vbs[6]) ? Number(vbs[6].value) : null;
      if (done != null && done !== 10 && Number(vbs[1].value) >= 3) break;
    }
    const base = table === 'rsPingTable' ? T.ping : T.pingInet;
    const all = await walk(base);
    all.rows.filter((vb) => vb.oid.endsWith('.' + (table === 'rsPingTable' ? ip : '1.4.' + ip))).forEach((vb) => say('  row ' + vb.oid.slice(base.length) + ' = ' + show(vb)));
    const d = await set([I(col(C.status), RS.destroy)]);
    say('  destroy: ' + (d.ok ? 'ok' : d.err));
    const gone = await get([col(C.status)]);
    say('  after destroy, status reads ' + show(gone[0]));
    return { via: name, last };
  }
  say('  every form refused');
  return null;
}

// ---- traceroute ------------------------------------------------------------

async function trace(ip) {
  const owner = 'sbsprobe';
  const results = [];
  const forms = [
    ['t1', 'target, hops, probes, timeout, enabled, createAndGo in one PDU', (c) => [[
      I(c(3), 1), S(c(4), ipBytes(ip)), U(c(7), 2), U(c(8), 1), U(c(10), 8), I(c(21), 1), I(c(27), RS.createAndGo)]]],
    ['t2', 'target and createAndGo in one PDU, then enabled', (c) => [[
      I(c(3), 1), S(c(4), ipBytes(ip)), I(c(27), RS.createAndGo)], [I(c(21), 1)]]],
    ['t3', 'createAndWait, then target and options, then active, then enabled', (c) => [[I(c(27), RS.createAndWait)],
      [I(c(3), 1), S(c(4), ipBytes(ip)), U(c(7), 2), U(c(8), 1), U(c(10), 8)], [I(c(27), RS.active)], [I(c(21), 1)]]]
  ];
  forms.push(['1', 'web-style index (empty owner, numeric test name), target and createAndGo, then enabled', (c) => [[
    I(c(3), 1), S(c(4), ipBytes(ip)), U(c(10), 8), I(c(27), RS.createAndGo)], [I(c(21), 1)]], '']);
  for (const [name, words, build, own] of forms) {
    const idx = idxStr(own === undefined ? owner : own) + '.' + idxStr(name);
    const c = (n) => T.trace + '.1.2.1.' + n + '.' + idx;
    say('traceRouteCtlTable: traceroute to ' + ip + ', test "' + name + '": ' + words);
    let ok = true;
    const steps = build(c);
    for (let i = 0; i < steps.length; i++) {
      const r = await set(steps[i]);
      if (!r.ok) { say('  step ' + (i + 1) + ' refused: ' + r.err); ok = false; break; }
    }
    if (!ok) { await set([I(c(27), RS.destroy)]); continue; }
    say('  accepted');
    const res = (n) => T.trace + '.1.3.1.' + n + '.' + idx;
    const t0 = Date.now();
    while (Date.now() - t0 < 60000) {
      await wait(2000);
      const vbs = await get([res(1), res(2), res(3), res(6), res(7), c(21), c(27)]);
      say('  +' + Math.round((Date.now() - t0) / 1000) + 's oper=' + show(vbs[0]) + ' hop=' + show(vbs[1]) + ' probe=' + show(vbs[2])
        + ' attempts=' + show(vbs[3]) + ' successes=' + show(vbs[4]) + ' admin=' + show(vbs[5]) + ' row=' + show(vbs[6]));
      if (vbs[0] && !snmp.isVarbindError(vbs[0]) && Number(vbs[0].value) === 2 && Date.now() - t0 > 3000) break;   // completed(2)? confirmed by the print
    }
    for (const sub of ['1.2.1', '1.3.1', '1.4.1', '1.5.1']) {
      const base = T.trace + '.' + sub;
      const w = await walk(base);
      say('  walk ' + sub + ': ' + w.rows.length + ' varbinds' + (w.err ? ' (' + w.err + ')' : ''));
      w.rows.slice(0, 80).forEach((vb) => say('    ' + vb.oid.slice(base.length) + ' = ' + show(vb)));
    }
    // The walks of 2 Dec 2026 came back empty while the row was there, so
    // read the rows by GET too: one GETNEXT from the row's own index, the
    // control and result columns, the hops table (traceRouteHopsTable,
    // index owner.name.hop) and the probe history (owner.name.history.hop.probe).
    const nx = await new Promise((resolve) => sess.getNext([c(2)], (e, v) => resolve(e ? e.message : v)));
    say('  getNext from the row: ' + (Array.isArray(nx) ? nx.map((vb) => vb.oid + ' = ' + show(vb)).join('; ') : nx));
    const ctl = await get(Array.from({ length: 27 }, (_, i) => c(i + 1)));
    say('  control: ' + ctl.map((vb, i) => (i + 1) + '=' + show(vb)).join(' | '));
    const resAll = await get(Array.from({ length: 8 }, (_, i) => res(i + 1)));
    say('  results: ' + resAll.map((vb, i) => (i + 1) + '=' + show(vb)).join(' | '));
    for (let hop = 1; hop <= 9; hop++) {
      const hv = await get(Array.from({ length: 9 }, (_, i) => T.trace + '.1.5.1.' + (i + 2) + '.' + idx + '.' + hop));
      say('  hop ' + hop + ': ' + hv.map((vb, i) => (i + 2) + '=' + show(vb)).join(' | '));
    }
    for (const hist of [0, 1]) {
      for (let hop = 1; hop <= 3; hop++) {
        const pv = await get(Array.from({ length: 6 }, (_, i) => T.trace + '.1.4.1.' + (i + 4) + '.' + idx + '.' + hist + '.' + hop + '.1'));
        say('  history ' + hist + ' hop ' + hop + ' probe 1: ' + pv.map((vb, i) => (i + 4) + '=' + show(vb)).join(' | '));
      }
    }
    const hn = await new Promise((resolve) => sess.getNext([T.trace + '.1.5.1.2.' + idx], (e, v) => resolve(e ? e.message : v)));
    say('  getNext into the hops: ' + (Array.isArray(hn) ? hn.map((vb) => vb.oid + ' = ' + show(vb)).join('; ') : hn));
    const pn = await new Promise((resolve) => sess.getNext([T.trace + '.1.4.1.4.' + idx], (e, v) => resolve(e ? e.message : v)));
    say('  getNext into the history: ' + (Array.isArray(pn) ? pn.map((vb) => vb.oid + ' = ' + show(vb)).join('; ') : pn));
    const d = await set([I(c(27), RS.destroy)]);
    say('  destroy: ' + (d.ok ? 'ok' : d.err));
    const gone = await get([c(27)]);
    say('  after destroy, row reads ' + show(gone[0]));
    results.push(name);
    break;
  }
  return results;
}

// ---- main ----------------------------------------------------------------

(async () => {
  say('probe-ping-trace on ' + host + (write ? ' (with writes)' : ' (read only)'));
  const d = await get([T.sysDescr]);
  say('sysDescr: ' + show(d[0]));

  await dump('ARP ipNetToMediaTable', T.arpMedia, 2000, 24);
  await dump('ARP ipNetToPhysicalTable', T.arpPhys, 2000, 24);
  await dump('ARP Cisco scalars and tables', T.arpCisco, 400, 60);
  await dump('rlTraceRoute', T.rlTrace, 50);
  await dump('traceroute tuning', T.traceTuning, 50);
  const b1 = await dump('rsPingTable', T.ping, 400);
  const b2 = await dump('rsPingInetTable', T.pingInet, 400);
  const b3 = await dump('DISMAN-PING-MIB', T.pingStd, 400);
  const b4 = await dump('DISMAN-TRACEROUTE-MIB', T.trace, 2000);

  if (write) {
    const SAVED = V + '.1.13.0';   // rlRunningCDBequalToStartupCDB: 1 running equals startup
    say('saved flag before: ' + show((await get([SAVED]))[0]));
    const me = host;
    if (!traceOnly) {
      await pingInet(me, 'the switch itself');
      await pingInet('192.0.2.1', 'TEST-NET, never answers');
      await pingV4(me, 'the switch itself');
    }
    for (const t of traceTo) await trace(t);
    say('saved flag after: ' + show((await get([SAVED]))[0]));
  }

  const a1 = await walk(T.ping); const a2 = await walk(T.pingInet); const a3 = await walk(T.pingStd); const a4 = await walk(T.trace);
  const same = keyOf(a1.rows) === keyOf(b1) && keyOf(a2.rows) === keyOf(b2) && keyOf(a3.rows) === keyOf(b3) && keyOf(a4.rows) === keyOf(b4);
  try { sess.close(); } catch (e) {}
  say(same ? 'CLEAN: the ping and traceroute tables hold the same rows as before' : 'NOT CLEAN: the ping or traceroute tables changed');
  process.exit(0);
})().catch((e) => { say('Probe failed: ' + e.message); process.exit(1); });
