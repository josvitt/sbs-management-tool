'use strict';

// The launcher (server.js -> launcher.js): it starts the server program as a
// child, passes its exit code on, stops it by closing its stdin, finishes an
// update the server asked for and hands over to the new server.js, and marks
// an updated version good once the server answers. The server here is a
// small stand-in program, as the Go server will be.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const net = require('net');
const { spawn, execFileSync } = require('child_process');

const boot = require('../update-boot');
const launcher = require('../launcher');

const ROOT = path.join(__dirname, '..');
const tmpDir = () => fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-launcher-'));
const write = (f, s) => { fs.mkdirSync(path.dirname(f), { recursive: true }); fs.writeFileSync(f, s); };
const read = (f) => fs.readFileSync(f, 'utf8');
const quiet = () => {};

/** A stand-in server: node with this source, stopping when its stdin closes. */
function fakeProgram(dir, src) {
  const file = path.join(dir, 'fake-server.js');
  write(file, src);
  return { command: process.execPath, args: [file], name: 'fake-server.js', file };
}
const STOP_ON_STDIN = "process.stdin.on('end', () => { console.log('stopping'); process.exit(0); }); process.stdin.resume();";

function freePort() {
  return new Promise((resolve) => {
    const s = net.createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}

function run(opts) {
  return new Promise((resolve) => {
    const h = launcher.main(Object.assign({ log: quiet, signals: false, exit: (code) => resolve({ code, h }) }, opts));
    if (opts.onStart) opts.onStart(h);
  });
}

test('the server program is node-server.js, and it is in the repository', () => {
  const p = launcher.program(ROOT);
  assert.equal(p.command, process.execPath);
  assert.equal(p.file, path.join(ROOT, 'node-server.js'));
  assert.ok(fs.existsSync(p.file));
});

test('the server\'s exit code is the launcher\'s', async () => {
  const dir = tmpDir();
  const { code } = await run({ appDir: dir, program: fakeProgram(dir, 'process.exit(3);') });
  assert.equal(code, 3);
});

test('stopping closes the server\'s stdin and waits for it to exit', async () => {
  const dir = tmpDir();
  const marker = path.join(dir, 'stopped');
  const prog = fakeProgram(dir, "process.stdin.on('end', () => { require('fs').writeFileSync(" + JSON.stringify(marker) + ", 'x'); process.exit(0); }); process.stdin.resume(); setInterval(() => {}, 1000);");
  const { code } = await run({ appDir: dir, program: prog, onStart: (h) => setTimeout(() => h.stop(), 300) });
  assert.equal(code, 0);
  assert.ok(fs.existsSync(marker), 'the server saw its stdin close and stopped on its own');
});

test('a server that does not stop is ended after the wait', async () => {
  const dir = tmpDir();
  const prog = fakeProgram(dir, "process.stdin.resume(); process.stdin.on('end', () => {}); setInterval(() => {}, 1000);");
  const t0 = Date.now();
  const { code } = await run({ appDir: dir, program: prog, stopWaitMs: 300, onStart: (h) => setTimeout(() => h.stop(), 200) });
  assert.ok(Date.now() - t0 < 5000);
  assert.equal(code, 0, 'a stop the launcher asked for is a clean exit');
});

test('exit 75 with nothing to install starts the server again in the same launcher', async () => {
  const dir = tmpDir();
  const count = path.join(dir, 'starts');
  const prog = fakeProgram(dir, "const fs = require('fs'); const f = " + JSON.stringify(count) + "; const n = (fs.existsSync(f) ? Number(fs.readFileSync(f, 'utf8')) : 0) + 1; fs.writeFileSync(f, String(n)); process.exit(n < 3 ? 75 : 0);");
  const { code } = await run({ appDir: dir, program: prog });
  assert.equal(code, 0);
  assert.equal(read(count), '3');
});

test('a server that keeps asking to restart is left to the service after a few times', async () => {
  const dir = tmpDir();
  const { code } = await run({ appDir: dir, program: fakeProgram(dir, 'process.exit(75);') });
  assert.equal(code, 75);
});

test('a server that answers and keeps running marks the updated version good', async () => {
  const dir = tmpDir();
  const port = await freePort();
  write(path.join(dir, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  boot.writeJson(boot.paths(dir).applied, { version: '2.0.0', from: '1.0.0', boots: 1, confirmed: false });
  const prog = fakeProgram(dir, "require('http').createServer((q, s) => s.end('ok')).listen(" + port + ", '127.0.0.1'); " + STOP_ON_STDIN);
  const { code } = await run({
    appDir: dir, program: prog, env: Object.assign({}, process.env, { PORT: String(port), SBS_BIND: '' }),
    confirmAfterMs: 200, pollMs: 100,
    onStart: (h) => {
      const t = setInterval(() => {
        if ((boot.readJson(boot.paths(dir).applied) || {}).confirmed) { clearInterval(t); h.stop(); }
      }, 50);
    }
  });
  assert.equal(code, 0);
  const a = boot.readJson(boot.paths(dir).applied);
  assert.equal(a.confirmed, true);
  assert.ok(a.confirmedAt);
});

test('a server that exits before the wait is over does not mark the version good', async () => {
  const dir = tmpDir();
  const port = await freePort();
  write(path.join(dir, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  boot.writeJson(boot.paths(dir).applied, { version: '2.0.0', from: '1.0.0', boots: 1, confirmed: false });
  const prog = fakeProgram(dir, "require('http').createServer((q, s) => s.end('ok')).listen(" + port + ", '127.0.0.1', () => setTimeout(() => process.exit(1), 400));");
  const { code } = await run({
    appDir: dir, program: prog, env: Object.assign({}, process.env, { PORT: String(port) }), confirmAfterMs: 2000, pollMs: 50
  });
  assert.equal(code, 1);
  assert.equal(boot.readJson(boot.paths(dir).applied).confirmed, false);
});

test('confirm marks only the version on disk, and only once', () => {
  const dir = tmpDir();
  write(path.join(dir, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  const p = boot.paths(dir);
  boot.writeJson(p.applied, { version: '3.0.0', from: '2.0.0', confirmed: false });
  assert.equal(launcher.confirm(dir, quiet), false);
  boot.writeJson(p.applied, { version: '2.0.0', from: '1.0.0', confirmed: false });
  assert.equal(launcher.confirm(dir, quiet), true);
  assert.equal(launcher.confirm(dir, quiet), false);
});

test('the server is asked on the address it listens on', () => {
  assert.equal(launcher.answerUrl({}), 'http://127.0.0.1:3000/');
  assert.equal(launcher.answerUrl({ PORT: '4000', SBS_BIND: '0.0.0.0' }), 'http://127.0.0.1:4000/');
  assert.equal(launcher.answerUrl({ SBS_BIND: '10.1.2.3' }), 'http://10.1.2.3:3000/');
  assert.equal(launcher.answerUrl({ SBS_BIND: '::1' }), 'http://[::1]:3000/');
});

// The real files, in an install folder: server.js, update-boot.js and
// launcher.js as shipped, and a stand-in node-server.js per version.
function installFolder(dir, version, serverSrc) {
  for (const f of ['server.js', 'update-boot.js', 'launcher.js']) write(path.join(dir, f), read(path.join(ROOT, f)));
  write(path.join(dir, 'package.json'), JSON.stringify({ version }));
  write(path.join(dir, 'node-server.js'), serverSrc);
}

test('after the server prepares an update, the launcher swaps it in and the new version runs, in the same launcher process', () => {
  const app = tmpDir();
  // Version 1's server stages version 2 and asks to restart, as the updater does.
  installFolder(app, '1.0.0', [
    "const boot = require('./update-boot');",
    "console.log('server 1.0.0');",
    "boot.writeJson(boot.paths(__dirname).pending, { action: 'install', version: '2.0.0', from: '1.0.0', staged: 'staging/2.0.0' });",
    'process.exit(75);'
  ].join('\n'));
  installFolder(path.join(app, 'updates', 'staging', '2.0.0'), '2.0.0',
    "console.log('server 2.0.0 launcher pid ' + process.ppid + ' launched ' + (process.env.SBS_LAUNCHED || '')); process.exit(0);");
  const out = execFileSync(process.execPath, ['-e',
    "console.log('launcher pid ' + process.pid); require(process.argv[1]);", path.join(app, 'server.js')],
  { cwd: app, encoding: 'utf8' });
  const lines = out.split('\n').filter((l) => !l.startsWith('[launcher]') && !l.startsWith('[update]') && l);
  assert.equal(lines[1], 'server 1.0.0');
  const pid = /^launcher pid (\d+)$/.exec(lines[0])[1];
  assert.equal(lines[2], 'server 2.0.0 launcher pid ' + pid + ' launched 1', 'version 2 started by the same launcher process');
  assert.equal(JSON.parse(read(path.join(app, 'package.json'))).version, '2.0.0');
  const applied = boot.readJson(boot.paths(app).applied);
  assert.equal(applied.version, '2.0.0');
  assert.equal(applied.boots, 1, 'the new version counted its start');
});

// On Windows, kill() is TerminateProcess: what the service wrapper does on a stop.
test('when the launcher is killed, the server sees its stdin close and stops', async () => {
  const app = tmpDir();
  const marker = path.join(app, 'server-stopped');
  const trace = path.join(app, 'trace');
  installFolder(app, '1.0.0',
    // As node-server.js listens: on Windows a killed launcher's pipe may
    // report an error or a close rather than an end.
    "const fs = require('fs'); const t = (m) => fs.appendFileSync(" + JSON.stringify(trace) + ", m + ' ; ');" +
    " t('pid ' + process.pid + ' ppid ' + process.ppid + ' stdin ' + (process.stdin.constructor && process.stdin.constructor.name));" +
    " const stop = (why) => () => { t('stop ' + why); fs.writeFileSync(" + JSON.stringify(marker) + ", why); process.exit(0); };" +
    " process.stdin.on('end', stop('end')); process.stdin.on('error', (e) => { t('error ' + e.code); stop('error')(); }); process.stdin.on('close', stop('close'));" +
    " process.stdin.resume(); console.log('up'); setInterval(() => t('alive'), 300);");
  const l = spawn(process.execPath, [path.join(app, 'server.js')], { cwd: app, stdio: ['ignore', 'pipe', 'inherit'] });
  await new Promise((resolve) => l.stdout.on('data', (d) => { if (String(d).includes('up')) resolve(); }));
  l.kill('SIGKILL');
  const t0 = Date.now();
  while (!fs.existsSync(marker) && Date.now() - t0 < 5000) await new Promise((r) => setTimeout(r, 50));
  const seen = fs.existsSync(trace) ? read(trace) : '';
  const pid = Number((/^pid (\d+)/.exec(seen) || [])[1]);
  let alive = false;
  if (pid) { try { process.kill(pid, 0); alive = true; } catch (e) { /* gone */ } }
  if (alive && !fs.existsSync(marker)) { try { process.kill(pid); } catch (e) { /* gone */ } }
  assert.ok(fs.existsSync(marker), 'the server stopped on its own when the launcher died; still running: ' + alive + '; it logged: ' + seen.slice(0, 300));
});

// The real app, started the way the service starts it: it answers, and when
// the launcher is killed the real server stops too and frees its port.
// Run on Windows in CI (SBS_LAUNCHER_SMOKE=1); it binds ports of its own.
test('the real app: server.js starts node-server.js, which answers and stops with its launcher', { skip: !process.env.SBS_LAUNCHER_SMOKE && 'set SBS_LAUNCHER_SMOKE=1' }, async () => {
  const SKIP = new Set(['.git', 'node_modules', 'logs', 'config-history', 'updates', 'test-results', 'playwright-report',
    'state.enc', '.state-key', 'history.json', 'layouts.json', 'checks.json', 'known-hosts.json']);
  const dir = tmpDir();
  fs.cpSync(ROOT, dir, { recursive: true, filter: (src) => !SKIP.has(path.basename(src)) || src === ROOT });
  fs.symlinkSync(path.join(ROOT, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
  const port = await freePort();
  const env = Object.assign({}, process.env, {
    PORT: String(port), SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12)
  });
  const l = spawn(process.execPath, ['server.js'], { cwd: dir, env, stdio: 'ignore' });
  const url = 'http://127.0.0.1:' + port + '/';
  let up = false;
  for (let i = 0; i < 60 && !up; i++) { up = await launcher.answers(url); if (!up) await new Promise((r) => setTimeout(r, 500)); }
  assert.ok(up, 'the app answered');
  l.kill();
  let gone = false;
  for (let i = 0; i < 40 && !gone; i++) { await new Promise((r) => setTimeout(r, 250)); gone = !(await launcher.answers(url)); }
  assert.ok(gone, 'the server stopped with its launcher');
  // The port is free again: a new app can start.
  await new Promise((resolve, reject) => { const s = net.createServer().once('error', reject).listen(port, '127.0.0.1', () => s.close(resolve)); });
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
});
