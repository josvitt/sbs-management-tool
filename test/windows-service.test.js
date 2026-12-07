'use strict';
// The Windows service in Go (go/internal/service), for real: installed with
// -service install as install-service.bat does, it swaps in a prepared
// update and answers as the new version, takes over from an old
// node-windows service's files, stops and starts with Windows' service
// control, and is removed by -service uninstall.
//
// Installed by install-service.bat, which runs the program from a copy in
// daemon/, so the update swap can rename bin/ while the install still waits.
// Run on Windows as administrator with the Go server built (CI: the
// "Launcher on Windows" job, SBS_SERVICE_SMOKE=1 after npm run build:server).
// It installs and removes the service "SBSManagementTool" on that machine.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const net = require('net');
const { execFileSync, spawnSync } = require('child_process');
const launcher = require('../launcher');

const ROOT = path.join(__dirname, '..');
const write = (f, s) => { fs.mkdirSync(path.dirname(f), { recursive: true }); fs.writeFileSync(f, s); };
const read = (f) => fs.readFileSync(f, 'utf8');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function freePort() {
  return new Promise((resolve) => {
    const s = net.createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}

async function until(fn, ms) {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(500)) if (await fn()) return true;
  return false;
}

const scQuery = () => spawnSync('sc.exe', ['query', 'SBSManagementTool'], { encoding: 'utf8' });

// An app folder at version 1.0.0 with 2.0.0 prepared, as the updater leaves it.
function appFolder(prog) {
  // Outside C:\Users: the service's account cannot run from a profile.
  const base = process.env.RUNNER_TEMP || os.tmpdir();
  const dir = fs.mkdtempSync(path.join(base, 'sbs-service-'));
  const version = (d, v) => {
    fs.cpSync(path.join(ROOT, 'public'), path.join(d, 'public'), { recursive: true });
    fs.cpSync(path.join(ROOT, 'rules'), path.join(d, 'rules'), { recursive: true });
    fs.mkdirSync(path.join(d, 'bin'), { recursive: true });
    fs.copyFileSync(prog.file, path.join(d, 'bin', prog.name));
    write(path.join(d, 'package.json'), JSON.stringify({ version: v }));
  };
  version(dir, '1.0.0');
  version(path.join(dir, 'updates', 'staging', '2.0.0'), '2.0.0');
  write(path.join(dir, 'updates', 'pending.json'), JSON.stringify({ action: 'install', version: '2.0.0', from: '1.0.0', staged: 'staging/2.0.0' }));
  // What node-windows left of an old service of this folder.
  write(path.join(dir, 'daemon', 'sbsmanagementtool.xml'), '<service><id>sbsmanagementtool.exe</id></service>');
  write(path.join(dir, 'daemon', 'sbsmanagementtool.err.log'), 'an old log, kept');
  return dir;
}

test('the Go Windows service installs, updates, stops, starts and uninstalls', { skip: !process.env.SBS_SERVICE_SMOKE && 'set SBS_SERVICE_SMOKE=1 (Windows, as administrator)', timeout: 240000 }, async () => {
  const prog = launcher.program(ROOT, {});
  const dir = appFolder(prog);
  const port = await freePort();
  const env = Object.assign({}, process.env, { PORT: String(port) });
  const exe = path.join(dir, 'bin', prog.name);
  const url = 'http://127.0.0.1:' + port + '/';
  const log = () => { try { return read(path.join(dir, 'daemon', 'sbs-service.log')); } catch (e) { return '(no service log)'; } };
  try {
    // install-service.bat as a person runs it (its pauses read nothing).
    fs.copyFileSync(path.join(ROOT, 'install-service.bat'), path.join(dir, 'install-service.bat'));
    const inst = spawnSync('cmd.exe', ['/c', path.join(dir, 'install-service.bat')], { cwd: dir, env, encoding: 'utf8', timeout: 120000, stdio: ['ignore', 'pipe', 'pipe'] });
    const said = inst.stdout + inst.stderr;
    assert.match(said, /SBS Management Tool service is running/, said + '\n' + log());
    assert.doesNotMatch(said, /Something went wrong/);
    assert.match(scQuery().stdout, /RUNNING/);

    // The update the starter found at start is in, and the new version answers.
    assert.ok(await until(() => launcher.answers(url), 30000), 'it answers\n' + log());
    assert.equal(JSON.parse(read(path.join(dir, 'package.json'))).version, '2.0.0', log());
    assert.equal(JSON.parse(read(path.join(dir, 'updates', 'applied.json'))).boots, 1, log());
    assert.ok(fs.existsSync(path.join(dir, 'daemon', 'sbs-service.exe')));
    assert.ok(fs.readdirSync(path.join(dir, 'updates', 'run')).some((n) => /^sbs-start-\d+\.exe$/.test(n)), 'the starter runs from a copy');

    // The old service's definition is gone, its log kept, and the page no longer asks for a reinstall.
    assert.ok(!fs.existsSync(path.join(dir, 'daemon', 'sbsmanagementtool.xml')));
    assert.ok(fs.existsSync(path.join(dir, 'daemon', 'sbsmanagementtool.err.log')));
    const st = await (await fetch(url + 'api/update/status')).json();
    assert.equal(st.serviceReinstall, false);
    assert.equal(st.current, '2.0.0');

    // Windows' stop stops the server; start brings it back.
    execFileSync('sc.exe', ['stop', 'SBSManagementTool']);
    assert.ok(await until(async () => !(await launcher.answers(url)) && /STOPPED/.test(scQuery().stdout), 40000), 'it stopped\n' + log());
    execFileSync('sc.exe', ['start', 'SBSManagementTool']);
    assert.ok(await until(() => launcher.answers(url), 30000), 'it answers again\n' + log());
    assert.match(log(), /Service started[\s\S]*Service stopped[\s\S]*Service started/);
  } finally {
    const un = spawnSync(exe, ['-service', 'uninstall', '-app', dir], { encoding: 'utf8', timeout: 90000 });
    assert.equal(un.status, 0, un.stdout + un.stderr);
  }
  assert.notEqual(scQuery().status, 0, 'the service is gone');
  assert.ok(await until(async () => !(await launcher.answers(url)), 20000), 'the server stopped with it');
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
});

// start.bat's way: the program copied to daemon\sbs-run.exe and run with
// -run takes in a prepared update (bin\ is renamed while it runs) and
// answers as the new version; when it ends, the server ends with it.
test('-run from a copy in daemon\\ takes in an update and answers', { skip: !process.env.SBS_SERVICE_SMOKE && 'set SBS_SERVICE_SMOKE=1 (Windows)', timeout: 120000 }, async () => {
  const prog = launcher.program(ROOT, {});
  const dir = appFolder(prog);
  const port = await freePort();
  const url = 'http://127.0.0.1:' + port + '/';
  const run = path.join(dir, 'daemon', 'sbs-run.exe');
  fs.copyFileSync(path.join(dir, 'bin', prog.name), run);
  const env = Object.assign({}, process.env, { PORT: String(port), SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12) });
  let out = '';
  const c = require('child_process').spawn(run, ['-run', '-app', dir], { cwd: dir, env, stdio: ['ignore', 'pipe', 'pipe'] });
  c.stdout.on('data', (d) => { out += d; });
  c.stderr.on('data', (d) => { out += d; });
  try {
    assert.ok(await until(() => launcher.answers(url), 30000), 'it answers\n' + out);
    assert.equal(JSON.parse(read(path.join(dir, 'package.json'))).version, '2.0.0', out);
    assert.match(out, /Installed 2\.0\.0/);
  } finally {
    c.kill();
  }
  assert.ok(await until(async () => !(await launcher.answers(url)), 20000), 'the server ended with it\n' + out);
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
});
