'use strict';

/**
 * Runs the live switch tests one after another on the lab switch, unattended
 * (the self-hosted runner, .github/workflows/live-switch-tests.yml;
 * docs/LAB-RUNNER.md). The backup must already exist (scripts/lab-guard.js
 * backup).
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-run.js <address> [--tests=all|name,name] [--results=<folder>] [--dir=<backup folder>]
 *
 * After each test the switch's running and startup configurations are
 * compared with the backup. A test that left anything different is named,
 * and the switch is put back (startup copied back, then a reboot) before the
 * next test, so one test's leftovers never reach another. If that fails, the
 * run stops.
 *
 * Test names are the script names without "switch-test-" ("vlans",
 * "ports"); "routed-port" is scripts/switch-test.js and the probes are
 * "probe-<name>". "all" is every test except the ones in NOT_IN_ALL.
 *
 * Exit 0 when every test passed and the switch matches the backup; 1
 * otherwise; 2 for usage.
 */

const fs = require('fs');
const path = require('path');
const { spawn } = require('child_process');
const { runDir } = require('./lib/lab-guard');

const SCRIPTS = __dirname;

// Left out of "all"; each still runs when named.
const NOT_IN_ALL = {
  'ssh-host-key': 'replaces the SSH host key and cannot be fully undone'
};
// Minutes a test may take before it is stopped.
const TIMEOUT_MIN = { maint: 30, users: 20, 'cert-import': 20, 'go-pilot': 30, 'go-front': 20, receivers: 20, terminal: 20 };
const DEFAULT_TIMEOUT_MIN = 15;
// Arguments a test needs between the address and the results folder.
const EXTRA_ARGS = { 'routed-port': ['4'] };

/** Every runnable test: { name, file, probe }. */
function listTests(dir) {
  return fs.readdirSync(dir || SCRIPTS).filter((f) => /^switch-(test|probe)(-[a-z0-9-]+)?\.js$/.test(f)).sort().map((f) => {
    if (f === 'switch-test.js') return { name: 'routed-port', file: f, probe: false };
    const m = /^switch-(test|probe)-(.+)\.js$/.exec(f);
    return m[1] === 'probe' ? { name: 'probe-' + m[2], file: f, probe: true } : { name: m[2], file: f, probe: false };
  });
}

/** The tests a --tests value asks for, in the order given ("all" sorted). */
function selectTests(spec, all) {
  const want = String(spec || 'all').split(/[\s,]+/).map((s) => s.trim()).filter(Boolean);
  if (!want.length || (want.length === 1 && want[0] === 'all')) return { tests: all.filter((t) => !t.probe && !NOT_IN_ALL[t.name]), unknown: [] };
  const byName = new Map(all.map((t) => [t.name, t]));
  const tests = [], unknown = [];
  for (const w of want) {
    // name@go: the same test with the Go server in front (switch-test-kit startApp).
    // name:flag (maint:roundtrip@go): the test with --flag added.
    const go = /@go$/.test(w);
    const [n0, ...flags] = w.replace(/@go$/, '').split(':');
    const n = n0.replace(/^switch-test-/, '').replace(/\.js$/, '');
    if (!byName.has(n) || flags.some((f) => !/^[a-z0-9-]+$/.test(f))) { unknown.push(w); continue; }
    let t = go ? Object.assign({}, byName.get(n), { name: n + '@go', base: n, server: 'go' }) : byName.get(n);
    if (flags.length) {
      t = Object.assign({}, t, { name: n + flags.map((f) => ':' + f).join('') + (go ? '@go' : ''), base: t.base || n, flags: flags.map((f) => '--' + f) });
    }
    if (!tests.some((x) => x.name === t.name)) tests.push(t);
  }
  return { tests, unknown };
}

function runOne(t, host, resultsDir, minutes) {
  return new Promise((resolve) => {
    const t0 = Date.now();
    const env = t.server ? Object.assign({}, process.env, { SBS_TEST_SERVER: t.server }) : process.env;
    const child = spawn(process.execPath, [path.join(SCRIPTS, t.file), host].concat(EXTRA_ARGS[t.base || t.name] || [], t.flags || [], resultsDir), { stdio: ['ignore', 'pipe', 'pipe'], env });
    let closing = '';
    const onData = (stream) => (d) => {
      const s = d.toString();
      stream.write(s);
      const m = s.match(/\b(RESTORED OK|NOT RESTORED|NOT STARTED)\b/g);
      if (m) closing = m[m.length - 1];
    };
    child.stdout.on('data', onData(process.stdout));
    child.stderr.on('data', onData(process.stderr));
    const timer = setTimeout(() => { closing = 'TIMED OUT'; child.kill(); }, minutes * 60000);
    child.on('close', (code) => {
      clearTimeout(timer);
      resolve({ code: closing === 'TIMED OUT' ? null : code, closing, seconds: Math.round((Date.now() - t0) / 1000) });
    });
  });
}

// scripts/lab-guard.js in a process of its own: it binds the TFTP port,
// which the next test may need. Resolves { code, last } (its last line).
function guardStep(verb, host, dir, label) {
  return new Promise((resolve) => {
    const child = spawn(process.execPath, [path.join(SCRIPTS, 'lab-guard.js'), verb, host, '--dir=' + dir, '--label=' + label],
      { stdio: ['ignore', 'pipe', 'pipe'], env: process.env });
    let out = '';
    child.stdout.on('data', (d) => { out += d; process.stdout.write(d); });
    child.stderr.on('data', (d) => { out += d; process.stderr.write(d); });
    child.on('close', (code) => resolve({ code, last: out.trim().split('\n').pop() || '' }));
  });
}

function writeSummary(rows, restoreNote, file) {
  const md = ['## Live switch tests on ' + process.env.SBS_LAB_HOST, '', '| Test | Result | Switch after | Time |', '|---|---|---|---|']
    .concat(rows.map((r) => '| ' + r.name + ' | ' + r.result + ' | ' + r.after + ' | ' + r.seconds + ' s |'))
    .concat(['', restoreNote]).join('\n') + '\n';
  if (file) fs.appendFileSync(file, md);
  return md;
}

async function main() {
  const args = process.argv.slice(2);
  const host = args.find((a) => !a.startsWith('--'));
  const flag = (n) => { const f = args.find((a) => a.startsWith('--' + n + '=')); return f ? f.slice(n.length + 3) : null; };
  if (!host) {
    console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-run.js <address> [--tests=all|name,name] [--results=<folder>] [--dir=<backup folder>]');
    return 2;
  }
  let dir;
  try { dir = runDir(process.env, flag('dir')); } catch (e) { console.error(e.message); return 2; }
  if (!fs.existsSync(path.join(dir, 'running.cfg'))) { console.error('No backup in ' + dir + ': run scripts/lab-guard.js backup first.'); return 2; }

  const all = listTests();
  const { tests, unknown } = selectTests(flag('tests') || process.env.LAB_TESTS, all);
  if (unknown.length) {
    console.error('Unknown test(s): ' + unknown.join(', ') + '. Known: ' + all.map((t) => t.name).join(', '));
    return 2;
  }
  const resultsDir = path.resolve(flag('results') || 'lab-results');
  fs.mkdirSync(resultsDir, { recursive: true });
  console.log('Running ' + tests.length + ' test(s) on ' + host + ': ' + tests.map((t) => t.name).join(', '));

  const rows = [];
  let stopped = null;
  for (const t of tests) {
    console.log('\n======== ' + t.name + ' (' + t.file + ')');
    const r = await runOne(t, host, resultsDir, TIMEOUT_MIN[t.base || t.name] || DEFAULT_TIMEOUT_MIN);
    const result = r.closing === 'TIMED OUT' ? 'TIMED OUT' : r.code === 0 ? 'PASSED' : r.code === 3 ? 'NOT RUN (the app is running on this machine)' : 'FAILED' + (r.closing ? ' (' + r.closing + ')' : '');
    let after;
    const cmp = await guardStep('compare', host, dir, t.name.replace(/[^a-z0-9-]/g, ''));
    if (cmp.code === 0) after = 'as backed up';
    else {
      after = 'left changes: ' + cmp.last.replace(/^DIFFERS: /, '');
      console.log('!!! ' + t.name + ' ' + after + '; putting the switch back before the next test');
      const rs = await guardStep('restore', host, dir, t.name.replace(/[^a-z0-9-]/g, ''));
      after += rs.code === 0 ? '; put back' : '; NOT put back';
      if (rs.code !== 0) stopped = t.name;
    }
    rows.push({ name: t.name, result, after, seconds: r.seconds, ok: result === 'PASSED' });
    console.log('==> ' + t.name + ': ' + result + '; switch ' + after);
    if (stopped) { console.log('STOPPED: the switch could not be put back after ' + t.name + '; no further tests run.'); break; }
  }
  for (const t of tests.slice(rows.length)) rows.push({ name: t.name, result: 'NOT RUN', after: '', seconds: 0, ok: false });

  const passed = rows.filter((r) => r.ok).length;
  const note = (stopped ? '**Stopped after ' + stopped + ': the switch could not be put back.** ' : '') + passed + ' of ' + rows.length + ' test(s) passed.';
  writeSummary(rows, note, process.env.GITHUB_STEP_SUMMARY);
  fs.writeFileSync(path.join(resultsDir, 'summary.json'), JSON.stringify({ host, rows, stopped }, null, 2) + '\n');
  console.log('\n' + note);
  return passed === rows.length && !stopped ? 0 : 1;
}

if (require.main === module) {
  main().then((code) => setTimeout(() => process.exit(code), 200), (e) => {
    console.error('lab-run failed: ' + (process.env.SBS_COMM ? String(e.message).split(process.env.SBS_COMM).join('<C>') : e.message));
    setTimeout(() => process.exit(1), 200);
  });
}

module.exports = { listTests, selectTests, NOT_IN_ALL };
