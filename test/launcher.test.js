'use strict';

// The launcher (server.js -> launcher.js): it starts the Go starter (on
// Windows a copy of it out of the install folder) and stays with it: passes
// its exit code on, stops it by closing its stdin, and on 75 hands over to
// the server.js now on disk. The update step, restarts and confirming are
// the starter's (go/internal/starter, go/internal/updater, with their own
// tests). The program here is a small stand-in.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const net = require('net');
const { spawn, execFileSync } = require('child_process');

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
    const h = (opts.main || launcher.main)(Object.assign({ log: quiet, signals: false, exit: (code) => resolve({ code, h }) }, opts));
    if (opts.onStart) opts.onStart(h);
  });
}

test('the program is the Go server built for this machine, alone', () => {
  const dir = tmpDir();
  const exe = path.join(dir, 'bin', 'sbs-server-windows-amd64.exe');
  fs.mkdirSync(path.dirname(exe), { recursive: true });
  fs.writeFileSync(exe, '');
  const p = launcher.program(dir, {}, 'win32', 'x64');
  assert.equal(p.command, exe);
  assert.deepEqual(p.args, ['-app', dir]);
  assert.equal(p.env.SBS_NODE, process.execPath);
  assert.deepEqual(p.check, ['-check', '-app', dir]);
  // Windows on Arm runs the x64 build.
  assert.equal(launcher.program(dir, {}, 'win32', 'arm64').file, exe);
  assert.equal(launcher.goProgram(dir, 'linux', 'arm64').name, 'sbs-server-linux-arm64');
  assert.equal(launcher.goProgram(dir, 'aix', 'ppc64'), null);
  assert.equal(launcher.program(dir, { SBS_SERVER_SCRIPT: 'x.js' }).command, process.execPath);
});

test('without the server program the launcher says how to build it and exits 1', async () => {
  const dir = tmpDir();
  const said = [];
  const { code } = await run({ appDir: dir, env: {}, log: (m) => said.push(m) });
  assert.equal(code, 1);
  assert.match(said.join('\n'), /is missing\. In a copy of the source, build it with: npm run build:server/);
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

test('the starter runs from a copy in updates/run on Windows, and older copies are cleared', () => {
  const dir = tmpDir();
  const exe = path.join(dir, 'bin', 'sbs-server-windows-amd64.exe');
  write(exe, 'program');
  write(path.join(dir, 'updates', 'run', 'sbs-start-1.exe'), 'old copy');
  const copy = launcher.starterCopy(dir, exe, 'win32');
  assert.equal(path.dirname(copy), path.join(dir, 'updates', 'run'));
  assert.equal(read(copy), 'program');
  assert.deepEqual(fs.readdirSync(path.join(dir, 'updates', 'run')), [path.basename(copy)]);
  assert.equal(launcher.starterCopy(dir, exe, 'linux'), exe, 'elsewhere the program runs where it is');
});

test('the server is asked on the address it listens on', () => {
  assert.equal(launcher.answerUrl({}), 'http://127.0.0.1:3000/');
  assert.equal(launcher.answerUrl({ PORT: '4000', SBS_BIND: '0.0.0.0' }), 'http://127.0.0.1:4000/');
  assert.equal(launcher.answerUrl({ SBS_BIND: '10.1.2.3' }), 'http://10.1.2.3:3000/');
  assert.equal(launcher.answerUrl({ SBS_BIND: '::1' }), 'http://[::1]:3000/');
});

// The real files, in an install folder: server.js and launcher.js as shipped, and a stand-in server per version, which the
// launcher runs with Node (SBS_SERVER_SCRIPT).
const STAND_IN = 'stand-in-server.js';
const standInEnv = () => Object.assign({}, process.env, { SBS_SERVER_SCRIPT: STAND_IN });
function installFolder(dir, version, serverSrc) {
  for (const f of ['server.js', 'launcher.js']) write(path.join(dir, f), read(path.join(ROOT, f)));
  write(path.join(dir, 'package.json'), JSON.stringify({ version }));
  write(path.join(dir, STAND_IN), serverSrc);
}

test('when the starter exits 75, the server.js now on disk takes over in the same launcher process', () => {
  const app = tmpDir();
  // Version 1 changes the app's files to version 2, as the starter's swap
  // does, and exits 75.
  const v2 = "console.log('server 2.0.0 launcher pid ' + process.ppid + ' launched ' + (process.env.SBS_LAUNCHED || '')); process.exit(0);";
  installFolder(app, '1.0.0', [
    "const fs = require('fs'); const path = require('path');",
    "console.log('server 1.0.0');",
    "fs.writeFileSync(path.join(__dirname, " + JSON.stringify(STAND_IN) + "), " + JSON.stringify(v2) + ");",
    "fs.writeFileSync(path.join(__dirname, 'package.json'), JSON.stringify({ version: '2.0.0' }));",
    'process.exit(75);'
  ].join('\n'));
  const out = execFileSync(process.execPath, ['-e',
    "console.log('launcher pid ' + process.pid); require(process.argv[1]);", path.join(app, 'server.js')],
  { cwd: app, encoding: 'utf8', env: standInEnv() });
  const lines = out.split('\n').filter((l) => !l.startsWith('[launcher]') && l);
  assert.equal(lines[1], 'server 1.0.0');
  const pid = /^launcher pid (\d+)$/.exec(lines[0])[1];
  assert.equal(lines[2], 'server 2.0.0 launcher pid ' + pid + ' launched 1', 'version 2 started by the same launcher process');
});

test('a starter that keeps exiting 75 is left to the service after a few hand-overs', () => {
  const app = tmpDir();
  installFolder(app, '1.0.0', "console.log('start'); process.exit(75);");
  let code = 0;
  let out = '';
  try {
    out = execFileSync(process.execPath, [path.join(app, 'server.js')], { cwd: app, encoding: 'utf8', env: standInEnv() });
  } catch (e) { code = e.status; out = e.stdout; }
  assert.equal(code, 75);
  assert.equal(out.split('\n').filter((l) => l === 'start').length, launcher.MAX_START_AGAIN + 1);
});

// When the launcher is killed (the service wrapper's TerminateProcess on
// Windows, SIGKILL here), the server must not keep running. On Linux and
// macOS it sees its stdin close and stops on its own; on Windows libuv keeps
// every child in a job object that ends it with its parent.
test('when the launcher is killed, the server does not outlive it', async () => {
  const app = tmpDir();
  const marker = path.join(app, 'server-stopped');
  const pidFile = path.join(app, 'server-pid');
  installFolder(app, '1.0.0',
    "const fs = require('fs'); fs.writeFileSync(" + JSON.stringify(pidFile) + ", String(process.pid));" +
    " const stop = () => { fs.writeFileSync(" + JSON.stringify(marker) + ", 'x'); process.exit(0); };" +
    " process.stdin.on('end', stop); process.stdin.on('error', stop); process.stdin.on('close', stop);" +
    " process.stdin.resume(); console.log('up'); setInterval(() => {}, 1000);");
  const l = spawn(process.execPath, [path.join(app, 'server.js')], { cwd: app, env: standInEnv(), stdio: ['ignore', 'pipe', 'inherit'] });
  await new Promise((resolve) => l.stdout.on('data', (d) => { if (String(d).includes('up')) resolve(); }));
  const pid = Number(read(pidFile));
  l.kill('SIGKILL');
  const running = () => { try { process.kill(pid, 0); return true; } catch (e) { return false; } };
  const t0 = Date.now();
  while (running() && Date.now() - t0 < 5000) await new Promise((r) => setTimeout(r, 50));
  const still = running();
  if (still) process.kill(pid);
  assert.equal(still, false, 'the server stopped when its launcher died');
  if (process.platform !== 'win32') assert.ok(fs.existsSync(marker), 'it stopped on its own, having seen its stdin close');
});

// The real app, started the way the service starts it: it answers, and when
// the launcher is killed the real server stops too and frees its port.
// Run on Windows in CI (SBS_LAUNCHER_SMOKE=1, after npm run build:server);
// it binds ports of its own.
test('the real app: server.js starts the Go server, which answers and stops with its launcher', { skip: !process.env.SBS_LAUNCHER_SMOKE && 'set SBS_LAUNCHER_SMOKE=1' }, async () => {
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

// A real update through the real starter, as the service runs it: a
// prepared release in updates/ is swapped in at start (bin/ included, which
// on Windows works only because the starter runs from its copy), the new
// version's starter takes over and the server answers, having counted the
// start. Run with the Go server built (SBS_LAUNCHER_SMOKE=1, as above).
test('the real app: a prepared update is swapped in by the Go starter and the new version answers', { skip: !process.env.SBS_LAUNCHER_SMOKE && 'set SBS_LAUNCHER_SMOKE=1' }, async () => {
  const prog = launcher.program(ROOT, {});
  const dir = tmpDir();
  for (const f of ['server.js', 'launcher.js', 'service-location.js']) write(path.join(dir, f), read(path.join(ROOT, f)));
  fs.cpSync(path.join(ROOT, 'public'), path.join(dir, 'public'), { recursive: true });
  fs.cpSync(path.join(ROOT, 'rules'), path.join(dir, 'rules'), { recursive: true });
  fs.mkdirSync(path.join(dir, 'bin'));
  fs.copyFileSync(prog.file, path.join(dir, 'bin', prog.name));
  write(path.join(dir, 'package.json'), JSON.stringify({ version: '1.0.0' }));
  const staged = path.join(dir, 'updates', 'staging', '2.0.0');
  for (const f of ['server.js', 'launcher.js', 'service-location.js']) write(path.join(staged, f), read(path.join(ROOT, f)));
  fs.cpSync(path.join(ROOT, 'public'), path.join(staged, 'public'), { recursive: true });
  fs.cpSync(path.join(ROOT, 'rules'), path.join(staged, 'rules'), { recursive: true });
  fs.mkdirSync(path.join(staged, 'bin'));
  fs.copyFileSync(prog.file, path.join(staged, 'bin', prog.name));
  write(path.join(staged, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  write(path.join(dir, 'updates', 'pending.json'), JSON.stringify({ action: 'install', version: '2.0.0', from: '1.0.0', staged: 'staging/2.0.0' }));
  const port = await freePort();
  const env = Object.assign({}, process.env, {
    PORT: String(port), SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12)
  });
  delete env.SBS_SERVER_SCRIPT;
  let out = '';
  const l = spawn(process.execPath, ['server.js'], { cwd: dir, env, stdio: ['pipe', 'pipe', 'pipe'] });
  l.stdout.on('data', (d) => { out += d; });
  l.stderr.on('data', (d) => { out += d; });
  const url = 'http://127.0.0.1:' + port + '/';
  let up = false;
  for (let i = 0; i < 60 && !up; i++) { up = await launcher.answers(url); if (!up) await new Promise((r) => setTimeout(r, 500)); }
  try {
    assert.ok(up, 'the app answered\n' + out);
    assert.equal(JSON.parse(read(path.join(dir, 'package.json'))).version, '2.0.0', out);
    const applied = JSON.parse(read(path.join(dir, 'updates', 'applied.json')));
    assert.equal(applied.version, '2.0.0');
    assert.equal(applied.boots, 1, 'the new version counted its start');
    assert.match(out, /Installed 2\.0\.0/);
    assert.ok(fs.existsSync(path.join(dir, 'updates', 'backup', '1.0.0', 'bin', prog.name)), 'the old bin/ was parked');
  } finally {
    l.kill();
    await new Promise((resolve) => { if (l.exitCode != null || l.signalCode) resolve(); else l.on('exit', resolve); });
  }
  let gone = false;
  for (let i = 0; i < 40 && !gone; i++) { gone = !(await launcher.answers(url)); if (!gone) await new Promise((r) => setTimeout(r, 250)); }
  assert.ok(gone, 'the server stopped with its launcher');
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
});

test('on Windows the launcher sets an old service definition to a fixed restart wait', async () => {
  const dir = tmpDir();
  const xml = path.join(dir, 'daemon', 'sbsmanagementtool.xml');
  const before = '<service>\r\n\t<executable>C:\\node.exe</executable>\r\n\t<argument>C:\\app\\node_modules\\node-windows\\lib\\wrapper.js</argument>\r\n' +
    '\t<argument>--grow</argument>\r\n\t<argument>0.25</argument>\r\n\t<argument>--wait</argument>\r\n\t<argument>1</argument>\r\n</service>\r\n';
  write(xml, before);
  const said = [];
  const { code } = await run({ appDir: dir, platform: 'win32', log: (m) => said.push(m), program: fakeProgram(dir, 'process.exit(0);') });
  assert.equal(code, 0);
  assert.notEqual(read(xml), before);
  assert.ok(said.some((m) => /fixed|again \d+ s after it exits/.test(m)), said.join('\n'));
});

test('on Windows, a folder without service-location.js starts as before and says nothing about it', async () => {
  const dir = tmpDir();
  const said = [];
  const app = tmpDir();
  for (const f of ['launcher.js']) write(path.join(app, f), read(path.join(ROOT, f)));
  const { code } = await run({ appDir: dir, platform: 'win32', log: (m) => said.push(m), program: fakeProgram(dir, 'process.exit(0);'), main: require(path.join(app, 'launcher.js')).main });
  assert.equal(code, 0);
  assert.deepEqual(said.filter((m) => /service/i.test(m)), []);
});
