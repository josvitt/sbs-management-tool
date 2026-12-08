'use strict';
// A folder install (the release bundle unpacked: bin\, with what an older
// folder release also had beside it: the page, a .bat helper, Node's
// launcher) taking an update that makes it the single program
// (go/internal/updater/convert.go, docs/UPDATE-PROTOCOL.md section 3):
// started as the old start.bat started it, the starter swaps in
// sbs-management-tool.exe, moves the folder's release files to
// updates\backup\, starts the single program, and points the sign-in
// start at it. The updater's own choice to convert is tested in Go
// (convert_test.go); this is the swap and the start on Windows.
//
// Run on Windows with SBS_BUNDLE naming the built .tar.gz and
// SBS_SINGLE_EXE the built sbs-management-tool.exe (CI: the "Release
// bundle (Windows check)" job). It starts and ends sbs-run.exe and writes
// and removes one value under HKCU\...\Run.

const test = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const net = require('net');
const { spawn, spawnSync } = require('child_process');

const BUNDLE = process.env.SBS_BUNDLE;
const EXE = process.env.SBS_SINGLE_EXE;
// Windows' own tar: Git Bash's GNU tar reads D:\... as a remote host.
const TAR = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'tar.exe');
const RUN_KEY = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Run';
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
// internal/autostart: Name and Command.
const runName = (dir) => 'SBSManagementTool-' + crypto.createHash('sha256').update(path.normalize(dir).toLowerCase()).digest('hex').slice(0, 12);
const command = (prog, dir) => '"' + prog + '" -tray -app "' + dir + '"';
function runValue(name) {
  const r = spawnSync('reg', ['query', RUN_KEY, '/v', name], { encoding: 'utf8' });
  const m = r.status === 0 && r.stdout.match(/REG_SZ\s+(.*)\r?\n/);
  return m ? m[1].trim() : null;
}

test('a folder install becomes the single program', { skip: !(BUNDLE && EXE) && 'set SBS_BUNDLE and SBS_SINGLE_EXE (Windows)', timeout: 180000 }, async () => {
  const tmp = fs.mkdtempSync(path.join(process.env.RUNNER_TEMP || os.tmpdir(), 'sbs-folder-'));
  assert.equal(spawnSync(TAR, ['-xzf', path.resolve(BUNDLE), '-C', tmp], { encoding: 'utf8' }).status, 0, 'unpacked');
  const app = path.join(tmp, fs.readdirSync(tmp)[0]);
  const version = JSON.parse(read(path.join(app, 'package.json'))).version;
  const bin = path.join(app, 'bin', 'sbs-server-windows-amd64.exe');
  const single = path.join(app, 'sbs-management-tool.exe');
  for (const n of ['bin', 'node_modules']) assert.ok(fs.existsSync(path.join(app, n)), n + ' is in the bundle');
  // What a folder release before 2.80.0 also had.
  for (const [f, text] of [['public/index.html', 'page'], ['start.bat', 'bat'], ['server.js', 'node']]) {
    fs.mkdirSync(path.dirname(path.join(app, f)), { recursive: true });
    fs.writeFileSync(path.join(app, f), text);
  }
  const released = fs.readdirSync(app).filter((n) => n !== 'package.json');
  fs.writeFileSync(path.join(app, 'my-notes.txt'), 'the person\'s own');

  // The sign-in start, as the tray's Start when I sign in wrote it.
  const name = runName(app);
  assert.equal(spawnSync('reg', ['add', RUN_KEY, '/v', name, '/t', 'REG_SZ', '/d', command(bin, app), '/f']).status, 0);

  // What the updater prepares for a folder install it converts.
  const staged = path.join(app, 'updates', 'staging', '99.0.0');
  fs.mkdirSync(staged, { recursive: true });
  fs.copyFileSync(EXE, path.join(staged, 'sbs-management-tool.exe'));
  fs.writeFileSync(path.join(staged, 'package.json'), JSON.stringify({ version: '99.0.0' }));
  fs.writeFileSync(path.join(app, 'updates', 'pending.json'), JSON.stringify({
    action: 'install', version: '99.0.0', from: version, staged: 'staging/99.0.0', convert: true, leaving: released,
  }));

  const port = await freePort();
  const url = 'http://127.0.0.1:' + port + '/';
  const env = Object.assign({}, process.env, { PORT: String(port), SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12) });
  const log = () => { try { return read(path.join(app, 'daemon', 'sbs-run.log')); } catch (e) { return ''; } };
  try {
    // As the old start.bat started it: bin\'s program with -tray.
    spawn(bin, ['-tray', '-app', app], { cwd: app, env, stdio: 'ignore' });
    assert.ok(await until(async () => (await get(url)) != null, 60000), 'it answers after the update\n' + log());
    assert.match(log(), /Installed 99\.0\.0/);
    assert.match(log(), /now the single program/);
    const page = await get(url);
    assert.equal(page.status, 200);
    assert.match(page.text, /<title>SBS Management Tool/);
    assert.equal((await get(url + 'mib/oid-db.json')).status, 200, 'the page comes from inside the program');

    const left = fs.readdirSync(app).sort();
    for (const n of released) assert.ok(!left.includes(n), n + ' left the folder');
    for (const n of ['sbs-management-tool.exe', 'package.json', 'my-notes.txt', 'daemon', 'updates']) assert.ok(left.includes(n), n + ' is there');
    const backup = path.join(app, 'updates', 'backup', version);
    for (const n of released) assert.ok(fs.existsSync(path.join(backup, n)), n + ' is kept to go back to');
    const applied = JSON.parse(read(path.join(app, 'updates', 'applied.json')));
    assert.equal(applied.version, '99.0.0');
    assert.deepEqual(JSON.parse(read(path.join(app, 'updates', 'manifest.json'))).names.sort(), ['package.json', 'sbs-management-tool.exe']);
    assert.equal(runValue(name), command(single, app), 'the sign-in start runs the single program');
  } finally {
    endRun();
    spawnSync('reg', ['delete', RUN_KEY, '/v', name, '/f']);
  }
  await until(async () => (await get(url)) == null, 20000);
  fs.rmSync(tmp, { recursive: true, force: true, maxRetries: 5 });
});
