'use strict';
// The single-file download (sbs-management-tool.exe, scripts/build-bundle.sh)
// on its own in a folder: opened with no arguments, as a double-click does,
// it hands over to a copy in daemon\, serves the page it carries, writes its
// version to package.json, and takes in a prepared update of itself.
//
// Run on Windows with SBS_SINGLE_EXE naming the built file (CI: the
// "Release bundle (Windows check)" job). It starts and ends sbs-run.exe.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const net = require('net');
const { spawn, spawnSync } = require('child_process');

const EXE = process.env.SBS_SINGLE_EXE;
const read = (f) => fs.readFileSync(f, 'utf8');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function freePort() {
  return new Promise((resolve) => {
    const s = net.createServer().listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}
async function get(url) {
  try { const r = await fetch(url, { signal: AbortSignal.timeout(3000) }); return { status: r.status, text: await r.text() }; } catch (e) { return null; }
}
async function until(fn, ms) {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(500)) if (await fn()) return true;
  return false;
}
const endRun = () => spawnSync('taskkill', ['/im', 'sbs-run.exe', '/t', '/f'], { encoding: 'utf8' });

// A double-click: no arguments, from the program's folder. The program
// hands over and ends; what it said and the copy's output stay in out.
function doubleClick(exe, env) {
  const c = spawn(exe, [], { cwd: path.dirname(exe), env, stdio: ['ignore', 'pipe', 'pipe'] });
  const o = { text: '' };
  c.stdout.on('data', (d) => { o.text += d; });
  c.stderr.on('data', (d) => { o.text += d; });
  return o;
}

test('the single .exe runs alone and updates itself', { skip: !EXE && 'set SBS_SINGLE_EXE to the built sbs-management-tool.exe (Windows)', timeout: 180000 }, async () => {
  const dir = fs.mkdtempSync(path.join(process.env.RUNNER_TEMP || os.tmpdir(), 'sbs-single-'));
  const exe = path.join(dir, 'sbs-management-tool.exe');
  fs.copyFileSync(EXE, exe);
  const version = spawnSync(exe, ['-version'], { encoding: 'utf8' }).stdout.trim();
  assert.match(version, /^\d+\.\d+\.\d+$/);
  const port = await freePort();
  const url = 'http://127.0.0.1:' + port + '/';
  const env = Object.assign({}, process.env, { PORT: String(port), SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12) });
  try {
    let out = doubleClick(exe, env);
    assert.ok(await until(async () => (await get(url)) != null, 30000), 'it answers\n' + out.text);
    const page = await get(url);
    assert.equal(page.status, 200);
    assert.match(page.text, /<title>SBS Management Tool/);
    assert.equal((await get(url + 'mib/oid-db.json')).status, 200, 'the MIB database comes from inside the program');
    assert.equal(JSON.parse(read(path.join(dir, 'package.json'))).version, version);
    assert.equal(JSON.parse((await get(url + 'api/update/status')).text).current, version);
    assert.ok(fs.existsSync(path.join(dir, 'daemon', 'sbs-run.exe')), 'it runs from a copy');
    for (const n of ['public', 'rules', 'bin', 'node_modules']) assert.ok(!fs.existsSync(path.join(dir, n)), n + ' is not needed beside it');
    endRun();
    assert.ok(await until(async () => (await get(url)) == null, 20000), 'it stopped');

    // An update the updater prepared for a single-file install: the program and the version.
    const staged = path.join(dir, 'updates', 'staging', '99.0.0');
    fs.mkdirSync(staged, { recursive: true });
    fs.copyFileSync(EXE, path.join(staged, 'sbs-management-tool.exe'));
    fs.writeFileSync(path.join(staged, 'package.json'), JSON.stringify({ version: '99.0.0' }));
    fs.writeFileSync(path.join(dir, 'updates', 'pending.json'), JSON.stringify({ action: 'install', version: '99.0.0', from: version, staged: 'staging/99.0.0' }));
    out = doubleClick(exe, env);
    assert.ok(await until(async () => (await get(url)) != null, 30000), 'it answers after the update\n' + out.text);
    assert.match(out.text, /Installed 99\.0\.0/);
    assert.equal(JSON.parse(read(path.join(dir, 'updates', 'applied.json'))).version, '99.0.0');
    assert.ok(fs.existsSync(path.join(dir, 'updates', 'backup', version, 'sbs-management-tool.exe')), 'the old program is kept to go back to');
  } finally {
    endRun();
  }
  await until(async () => (await get(url)) == null, 20000);
  fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
});
