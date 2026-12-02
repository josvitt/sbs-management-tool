'use strict';

/**
 * Supervised write test for the Spanning tree settings (switch-stp.js,
 * routes/stp-settings.js) on a test switch. Every change is put back, and
 * nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-stp.js <address> [port ifIndex] [--mode] [--vlan=N] [--vlan-only] [results folder]
 *
 * The port (default 4) should have nothing plugged in: its spanning tree is
 * turned off and on again.
 *
 *   1. Reads everything.
 *   2. The port: priority, cost, PortFast, automatic PortFast, BPDU guard and
 *      spanning tree off and on, each changed and put back.
 *   3. The bridge priority for the switch, raised to 61440 (so the switch is
 *      less likely to become root, never more) and put back.
 *   3b. Under PVST, in VLAN N (default 10, never 1): the VLAN's own bridge
 *      priority made, changed and cleared; the port's own cost and priority
 *      in that VLAN made, each changed in place, and cleared, after which
 *      the port's priority running in that VLAN must read 128 again.
 *      Whatever the VLAN and port had of their own before is put back.
 *      --vlan-only runs just this part.
 *   4. With --mode only: the mode changed to RSTP (or MSTP when it is RSTP)
 *      and put back. Every switch on the network rebuilds its tree twice,
 *      which stops traffic for a few seconds each time.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the panel sends.
 * No community is written to the results file.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const http = require('http');

const flags = process.argv.slice(2).filter((a) => a.startsWith('--'));
const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const ifx = /^\d+$/.test(args[1] || '') ? Number(args[1]) : 4;
const outDir = /^\d+$/.test(args[1] || '') ? (args[2] || null) : (args[1] || null);
const tryMode = flags.includes('--mode');
const vlanOnly = flags.includes('--vlan-only');
const testVlan = Number((flags.find((f) => f.startsWith('--vlan=')) || '--vlan=10').slice(7));
if (!Number.isInteger(testVlan) || testVlan < 2 || testVlan > 4094) { console.error('--vlan must be 2 to 4094.'); process.exit(2); }
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-stp.js <address> [port ifIndex] [--mode] [results folder]');
  process.exit(2);
}

const lines = [];
function say(msg) {
  const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + msg;
  lines.push(l);
  console.log(l);
}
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
  require('../routes/stp-settings')(app);
  const server = http.createServer(app);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  return server;
}

const portView = (x) => x && JSON.stringify({ on: x.enabled, pri: x.priority, cost: x.adminCost, edge: x.edge, auto: x.autoEdge, guard: x.bpduGuard });

async function main() {
  const server = await startApp();
  const base = 'http://127.0.0.1:' + server.address().port;
  const target = { host, port: 161, version: '2c', community, timeout: 8000, retries: 1 };
  const post = async (p, body) => {
    const r = await fetch(base + p, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ target }, body || {})) });
    const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
    return Object.assign({ httpOk: r.ok }, b);
  };
  const status = () => post('/api/stp/status');

  // ---- 1. read ----------------------------------------------------------------
  const d0 = await status();
  if (!check('read the spanning tree settings', d0.httpOk && Array.isArray(d0.ports), d0.error || '')) return finish(server);
  const p0 = d0.ports.find((x) => x.ifIndex === ifx);
  if (!check('port ' + ifx + ' has spanning tree settings', !!p0, 'bridge ports: ' + d0.ports.map((x) => x.port + '=' + x.ifIndex).join(','))) return finish(server);
  const bp = p0.port;
  say('  on ' + d0.enabled + ', mode ' + d0.mode + ', priority ' + d0.priority + ', type ' + d0.type + ', supported ' + d0.supportedType);
  say('  port ' + ifx + ' (bridge port ' + bp + '): ' + portView(p0) + ', role ' + p0.role + ', cost in use ' + p0.cost);
  say('  VLAN rows: ' + d0.vlans.map((v) => v.vlan + '@' + v.priority + '/' + v.rowStatus + ' (' + v.ports.length + ' port rows)').join(', '));
  say('  instances: ' + d0.instances.map((i) => i.instance + '@' + i.priority + ' (' + i.ports.length + ' port rows)').join(', '));
  if (p0.role && p0.role !== 'disabled') say('  NOTE: port ' + ifx + ' is ' + p0.role + '; a port with nothing plugged in is better.');

  const portStep = async (label, body, test) => {
    const r = await post('/api/stp/port', Object.assign({ port: bp }, body));
    const x = (await status()).ports.find((y) => y.port === bp);
    return check(label, r.httpOk && x && test(x), r.error || portView(x));
  };

  // ---- 2. the port ----------------------------------------------------------------
  if (!vlanOnly) {
    const pri = p0.priority === 64 ? 96 : 64;
    await portStep('port priority ' + pri, { priority: pri }, (x) => x.priority === pri);
    await portStep('port priority back to ' + p0.priority, { priority: p0.priority }, (x) => x.priority === p0.priority);
    const cost0 = p0.adminCost == null ? 0 : p0.adminCost;
    await portStep('port cost 100000', { cost: 100000 }, (x) => x.adminCost === 100000 || x.cost === 100000);
    await portStep('port cost back to ' + (cost0 || 'automatic'), { cost: cost0 }, (x) => (x.adminCost == null ? 0 : x.adminCost) === cost0);
    await portStep('PortFast ' + (p0.edge ? 'off' : 'on'), { edge: !p0.edge }, (x) => x.edge === !p0.edge);
    await portStep('PortFast back ' + (p0.edge ? 'on' : 'off'), { edge: !!p0.edge }, (x) => x.edge === !!p0.edge);
    if (p0.autoEdge != null) {
      await portStep('automatic PortFast ' + (p0.autoEdge ? 'off' : 'on'), { autoEdge: !p0.autoEdge }, (x) => x.autoEdge === !p0.autoEdge);
      await portStep('automatic PortFast back ' + (p0.autoEdge ? 'on' : 'off'), { autoEdge: !!p0.autoEdge }, (x) => x.autoEdge === !!p0.autoEdge);
    } else say('SKIP automatic PortFast: not reported');
    await portStep('BPDU guard ' + (p0.bpduGuard ? 'off' : 'on'), { bpduGuard: !p0.bpduGuard }, (x) => x.bpduGuard === !p0.bpduGuard);
    await portStep('BPDU guard back ' + (p0.bpduGuard ? 'on' : 'off'), { bpduGuard: !!p0.bpduGuard }, (x) => x.bpduGuard === !!p0.bpduGuard);
    if (p0.enabled !== false) {
      await portStep('spanning tree off on the port', { enabled: false }, (x) => x.enabled === false);
      await portStep('spanning tree on again on the port', { enabled: true }, (x) => x.enabled === true);
    }
  }

  // ---- 3. the switch's bridge priority --------------------------------------------
  if (!vlanOnly) {
    let r = await post('/api/stp/priority', { priority: 61440 });
    let d = await status();
    check('bridge priority 61440', r.httpOk && d.priority === 61440, r.error || 'reads ' + d.priority);
    r = await post('/api/stp/priority', { priority: d0.priority });
    d = await status();
    check('bridge priority back to ' + d0.priority, r.httpOk && d.priority === d0.priority, r.error || 'reads ' + d.priority);
  }

  // ---- 3b. per VLAN (PVST) -----------------------------------------------------------
  if (d0.mode === 'pvst' || d0.mode === 'rapid-pvst') {
    const N = testVlan;
    const core = require('../snmp-core');
    const { getScalars, num } = require('../switch-read');
    const operPri = async () => {
      const sess = core.buildSnmpSession(target);
      try { return num((await getScalars(sess, { p: '1.3.6.1.4.1.9.6.1.101.57.9.4.1.5.' + N + '.' + bp })).p); } finally { try { sess.close(); } catch (e) {} }
    };
    const vRow = (d) => (d.vlans || []).find((v) => v.vlan === N);
    const vPri = (d) => { const v = vRow(d); return v ? v.priority : null; };
    const pRow = (d) => { const v = vRow(d); return v ? (v.ports || []).find((x) => x.port === bp) || null : null; };
    const v0 = vPri(d0), pr0 = pRow(d0);
    say('  VLAN ' + N + ': own priority ' + v0 + '; port ' + ifx + ' in VLAN ' + N + ': ' + JSON.stringify(pr0) + ', priority running ' + (await operPri()));
    const vStep = async (label, priority, want) => {
      const r = await post('/api/stp/vlan-priority', { vlan: N, priority });
      const d = await status();
      return check(label, r.httpOk && vPri(d) === want, r.error || 'reads ' + vPri(d));
    };
    const a = v0 === 40960 ? 45056 : 40960, b2 = v0 === 36864 ? 49152 : 36864;
    await vStep('VLAN ' + N + ' priority ' + a, a, a);
    await vStep('VLAN ' + N + ' priority changed to ' + b2, b2, b2);
    await vStep('VLAN ' + N + ' priority ' + (v0 == null ? 'back to the switch\'s' : 'back to ' + v0), v0, v0);
    const pStep = async (label, body, test) => {
      const r = await post('/api/stp/vlan-port', Object.assign({ vlan: N, port: bp }, body));
      const d = await status();
      const x = pRow(d);
      return check(label, r.httpOk && test(x), r.error || JSON.stringify(x));
    };
    if (pr0) await pStep('port ' + ifx + ' in VLAN ' + N + ': clear what it had', { clear: true }, (x) => !x);
    await pStep('port ' + ifx + ' in VLAN ' + N + ': cost 8, priority 64', { cost: 8, priority: 64 }, (x) => x && x.cost === 8 && x.priority === 64);
    await pStep('port ' + ifx + ' in VLAN ' + N + ': cost 12 in place', { cost: 12 }, (x) => x && x.cost === 12 && x.priority === 64);
    await pStep('port ' + ifx + ' in VLAN ' + N + ': priority 32 in place', { priority: 32 }, (x) => x && x.cost === 12 && x.priority === 32);
    await pStep('port ' + ifx + ' in VLAN ' + N + ': cleared', { clear: true }, (x) => !x);
    const op = await operPri();
    check('port ' + ifx + ' priority running in VLAN ' + N + ' is 128 again', op === 128, 'reads ' + op);
    if (pr0) await pStep('port ' + ifx + ' in VLAN ' + N + ': put back', { cost: pr0.cost, priority: pr0.priority }, (x) => x && x.cost === pr0.cost && x.priority === pr0.priority);
  } else say('SKIP per VLAN: the switch runs ' + d0.mode + ', not PVST');

  // ---- 4. the mode (only with --mode) ------------------------------------------------
  if (tryMode && !vlanOnly) {
    const other = d0.mode === 'rstp' ? 'mstp' : 'rstp';
    let r = await post('/api/stp/mode', { mode: other });
    await wait(5000);
    let d = await status();
    check('mode ' + other, r.httpOk && d.mode === other, r.error || 'reads ' + d.mode);
    r = await post('/api/stp/mode', { mode: d0.mode });
    await wait(5000);
    d = await status();
    check('mode back to ' + d0.mode, r.httpOk && d.mode === d0.mode, r.error || 'reads ' + d.mode);
  } else say('SKIP the mode: run with --mode to try it');

  // ---- the end state ------------------------------------------------------------
  {
    const d = await status();
    const p = d.ports.find((x) => x.port === bp);
    check('port ' + ifx + ' is as it was', portView(p) === portView(p0), portView(p) + ' vs ' + portView(p0));
    check('the switch is as it was', d.priority === d0.priority && d.mode === d0.mode && d.enabled === d0.enabled,
      'priority ' + d.priority + ', mode ' + d.mode + ', on ' + d.enabled);
    const vl = (x) => JSON.stringify((x.vlans || []).map((v) => [v.vlan, v.priority, (v.ports || []).map((q) => [q.port, q.cost, q.priority])]));
    check('the per-VLAN settings are as they were', vl(d) === vl(d0), vl(d) + ' vs ' + vl(d0));
  }
  return finish(server);
}

function finish(server) {
  const failed = results.filter((r) => !r.ok).length;
  const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
  console.log(verdict);
  lines.push(verdict);
  console.log('Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these put-backs.');
  if (outDir) {
    fs.mkdirSync(outDir, { recursive: true });
    const file = path.join(outDir, 'switch-test-stp-' + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
    fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
    console.log('Wrote ' + file);
  }
  server.close();
  setTimeout(() => process.exit(failed ? 1 : 0), 200);
}

main().catch((e) => { console.error(e); process.exit(1); });
