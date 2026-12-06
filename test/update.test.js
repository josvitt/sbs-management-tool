'use strict';
// Offline tests for the start-up half of self-update: the archive reader
// (targz.js) and the swap and rollback at start-up (update-boot.js). The
// check, download and prepare half is the Go server's (go/internal/updater).
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');

const boot = require('../update-boot');
const { extractTarGz } = require('../targz');

const tmpDir = () => fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-update-'));
const write = (file, text) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, text); };
const read = (file) => fs.readFileSync(file, 'utf8');
const quiet = () => {};

// ---- a minimal tar writer, so the tests need no tar program ----
function tarHeader(name, size, type, extra) {
  const h = Buffer.alloc(512);
  h.write(name.slice(0, 100), 0);
  h.write('0000644\0', 100); h.write('0000000\0', 108); h.write('0000000\0', 116);
  h.write(size.toString(8).padStart(11, '0') + '\0', 124);
  h.write('00000000000\0', 136);
  h.write('        ', 148);
  h.write(type, 156);
  if (extra && extra.link) h.write(extra.link, 157);
  h.write('ustar\0', 257); h.write('00', 263);
  if (extra && extra.prefix) h.write(extra.prefix, 345);
  let sum = 0; for (const b of h) sum += b;
  h.write(sum.toString(8).padStart(6, '0') + '\0 ', 148);
  return h;
}
const pad = (buf) => Buffer.concat([buf, Buffer.alloc((512 - (buf.length % 512)) % 512)]);
function makeTarGz(entries) {
  const parts = [];
  for (const e of entries) {
    if (e.pax) {
      const rec = ' path=' + e.pax + '\n';
      let len = rec.length + 3; len = String(len).length + rec.length;
      const body = Buffer.from(len + rec);
      parts.push(tarHeader('PaxHeader', body.length, 'x'), pad(body));
    }
    const data = Buffer.from(e.data || '');
    parts.push(tarHeader(e.name, e.type === '5' || e.type === '2' ? 0 : data.length, e.type || '0', e));
    if (e.type !== '5' && e.type !== '2') parts.push(pad(data));
  }
  parts.push(Buffer.alloc(1024));
  return zlib.gzipSync(Buffer.concat(parts));
}

// A release archive the way GitHub serves it: everything under one folder.
function releaseArchive(version, extra) {
  const top = 'josvitt-sbs-management-tool-abc1234/';
  return makeTarGz([
    { name: top, type: '5' },
    { name: top + 'package.json', data: JSON.stringify({ name: 'sbs-management-tool', version }) },
    { name: top + 'package-lock.json', data: '{}' },
    { name: top + 'server.js', data: '// v' + version },
    { name: top + 'scripts/self-check.js', data: '' },
    ...(extra || [])
  ]);
}

// ---- targz ----

test('targz unpacks a GitHub-style archive, stripping its top folder', () => {
  const dir = tmpDir();
  const long = 'a/' + 'deep/'.repeat(30) + 'file.txt';
  const gz = makeTarGz([
    { name: 'top/', type: '5' },
    { name: 'top/readme.md', data: 'hello' },
    { name: 'ignored-name', pax: 'top/' + long, data: 'long path' },
    { name: 'mid/file.js', prefix: 'top/public', data: 'prefixed' },
    { name: 'top/link', type: '2', link: '/etc/passwd' }
  ]);
  const out = extractTarGz(gz, dir, { strip: 1 });
  assert.equal(read(path.join(dir, 'readme.md')), 'hello');
  assert.equal(read(path.join(dir, long)), 'long path');
  assert.equal(read(path.join(dir, 'public', 'mid', 'file.js')), 'prefixed');
  assert.equal(fs.existsSync(path.join(dir, 'link')), false);
  assert.equal(out.skipped, 1);
});

test('targz refuses an entry that climbs out of the folder', () => {
  const dir = tmpDir();
  for (const bad of ['top/../../escape.txt', '/abs/file', 'top/..\\x', 'C:/x']) {
    assert.throws(() => extractTarGz(makeTarGz([{ name: bad, data: 'x' }]), path.join(dir, 'out'), { strip: 1 }), /unsafe path/);
  }
  assert.equal(fs.existsSync(path.join(dir, 'escape.txt')), false);
});

// ---- update-boot: the swap ----

// An installed app at version 1.0.0 with every kind of data an update must keep.
function installedApp() {
  const app = tmpDir();
  write(path.join(app, 'package.json'), JSON.stringify({ version: '1.0.0' }));
  write(path.join(app, 'server.js'), '// v1.0.0');
  write(path.join(app, 'old-only.js'), 'dropped in 2.0.0');
  write(path.join(app, 'node_modules', 'dep', 'index.js'), 'dep v1');
  const keep = {
    'state.enc': 'vault', '.state-key': 'key', 'history.json': '{}', 'layouts.json': '{}',
    'known-hosts.json': '{}', 'logs/app.log': 'log', 'logs/events/10.0.0.1.log': 'event',
    'config-history/10.0.0.1/x.enc': 'cfg', 'daemon/sbsmanagementtool.exe': 'winsw',
    'state.enc.unreadable-123': 'old vault'
  };
  for (const [f, t] of Object.entries(keep)) write(path.join(app, f), t);
  return { app, keep };
}
function stage(app, version, files) {
  const dir = path.join(app, 'updates', 'staging', version);
  write(path.join(dir, 'package.json'), JSON.stringify({ version }));
  write(path.join(dir, 'server.js'), '// v' + version);
  write(path.join(dir, 'node_modules', 'dep', 'index.js'), 'dep v' + version);
  for (const [f, t] of Object.entries(files || {})) write(path.join(dir, f), t);
  boot.writeJson(path.join(app, 'updates', 'pending.json'),
    { action: 'install', version, from: '1.0.0', staged: 'staging/' + version });
}
function assertKept(app, keep) {
  for (const [f, t] of Object.entries(keep)) assert.equal(read(path.join(app, f)), t, f + ' must be untouched');
}

test('with no updates folder, start-up does nothing', () => {
  const { app } = installedApp();
  assert.equal(boot.run({ appDir: app, log: quiet }), 0);
});

test('a prepared update is swapped in at start-up and every data file is kept', () => {
  const { app, keep } = installedApp();
  stage(app, '2.0.0', { 'state.enc': 'a release must never bring this' });
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v2.0.0');
  assert.equal(read(path.join(app, 'node_modules', 'dep', 'index.js')), 'dep v2.0.0');
  assertKept(app, keep);
  // The old version is parked whole, to go back to.
  assert.equal(read(path.join(app, 'updates', 'backup', '1.0.0', 'server.js')), '// v1.0.0');
  assert.equal(read(path.join(app, 'updates', 'backup', '1.0.0', 'node_modules', 'dep', 'index.js')), 'dep v1');
  const applied = boot.readJson(path.join(app, 'updates', 'applied.json'));
  assert.equal(applied.version, '2.0.0'); assert.equal(applied.confirmed, false);
  assert.equal(boot.readJson(path.join(app, 'updates', 'status.json')).kind, 'installed');
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'staging')), false);
  // The next start (the new version) just counts the boot.
  assert.equal(boot.run({ appDir: app, log: quiet }), 0);
});

test('a version that keeps failing to start is rolled back by itself', () => {
  const { app, keep } = installedApp();
  stage(app, '2.0.0');
  boot.run({ appDir: app, log: quiet });
  for (let i = 0; i < boot.MAX_UNCONFIRMED_BOOTS; i++) assert.equal(boot.run({ appDir: app, log: quiet }), 0);
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
  assert.equal(read(path.join(app, 'old-only.js')), 'dropped in 2.0.0');
  assert.equal(read(path.join(app, 'node_modules', 'dep', 'index.js')), 'dep v1');
  assertKept(app, keep);
  const st = boot.readJson(path.join(app, 'updates', 'status.json'));
  assert.equal(st.kind, 'rolled-back'); assert.equal(st.version, '1.0.0');
  assert.equal(fs.existsSync(path.join(app, 'updates', 'applied.json')), false);
  assert.equal(boot.run({ appDir: app, log: quiet }), 0);
});

test('a confirmed version stays, and going back on request restores the old one', () => {
  const { app, keep } = installedApp();
  stage(app, '2.0.0');
  boot.run({ appDir: app, log: quiet });
  const appliedFile = path.join(app, 'updates', 'applied.json');
  const a = boot.readJson(appliedFile); a.confirmed = true; boot.writeJson(appliedFile, a);
  for (let i = 0; i < 6; i++) assert.equal(boot.run({ appDir: app, log: quiet }), 0);
  assert.equal(read(path.join(app, 'server.js')), '// v2.0.0');
  boot.writeJson(path.join(app, 'updates', 'pending.json'), { action: 'rollback' });
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
  assertKept(app, keep);
});

test('a file a release dropped is removed by the next update', () => {
  const { app } = installedApp();
  stage(app, '2.0.0', { 'extra.js': 'only in 2' });
  boot.run({ appDir: app, log: quiet });
  stage(app, '3.0.0');
  boot.readJson(path.join(app, 'updates', 'pending.json'));
  boot.writeJson(path.join(app, 'updates', 'pending.json'), { action: 'install', version: '3.0.0', from: '2.0.0', staged: 'staging/3.0.0' });
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(fs.existsSync(path.join(app, 'extra.js')), false);
  assert.equal(read(path.join(app, 'updates', 'backup', '2.0.0', 'extra.js')), 'only in 2');
});

test('a missing prepared copy leaves the app as it was and says why', () => {
  const { app, keep } = installedApp();
  boot.writeJson(path.join(app, 'updates', 'pending.json'), { action: 'install', version: '2.0.0', from: '1.0.0', staged: 'staging/2.0.0' });
  assert.equal(boot.run({ appDir: app, log: quiet }), 0);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
  assertKept(app, keep);
  const st = boot.readJson(path.join(app, 'updates', 'status.json'));
  assert.equal(st.kind, 'install-failed'); assert.match(st.message, /missing/);
});

test('a swap cut off part-way (power cut) is undone at the next start', () => {
  const { app, keep } = installedApp();
  // As if the process died after moving server.js aside and before the rest.
  const parked = path.join(app, 'updates', 'backup', '1.0.0', 'server.js');
  fs.mkdirSync(path.dirname(parked), { recursive: true });
  fs.renameSync(path.join(app, 'server.js'), parked);
  boot.writeJson(path.join(app, 'updates', 'journal.json'), { done: [{ from: path.join(app, 'server.js'), to: parked }] });
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
  assert.equal(fs.existsSync(path.join(app, 'updates', 'journal.json')), false);
  assert.equal(boot.readJson(path.join(app, 'updates', 'status.json')).kind, 'install-failed');
  assertKept(app, keep);
});

// ---- the new version starts in the same process ----
const mainScript = (label) => [
  "'use strict';",
  "const updateBoot = require('./update-boot');",
  'const bootResult = updateBoot.run({ log: () => {} });',
  'if (bootResult === updateBoot.RESTART) {',
  '  if (updateBoot.startAgain(__filename)) return;',
  '  process.exit(bootResult);',
  '}',
  "console.log('running " + label + " pid ' + process.pid + ' handovers ' + (globalThis.__sbsStartAgain || 0));"
].join('\n');

test('after the swap the new version starts in the same process, with no second exit', () => {
  const { execFileSync } = require('child_process');
  const app = tmpDir();
  const bootSrc = read(path.join(__dirname, '..', 'update-boot.js'));
  write(path.join(app, 'package.json'), JSON.stringify({ version: '1.0.0' }));
  write(path.join(app, 'update-boot.js'), bootSrc);
  write(path.join(app, 'server.js'), mainScript('1.0.0'));
  const staged = path.join(app, 'updates', 'staging', '2.0.0');
  write(path.join(staged, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  write(path.join(staged, 'update-boot.js'), bootSrc);
  write(path.join(staged, 'server.js'), mainScript('2.0.0'));
  boot.writeJson(boot.paths(app).pending, { action: 'install', version: '2.0.0', from: '1.0.0', staged: 'staging/2.0.0' });

  const out = execFileSync(process.execPath, [path.join(app, 'server.js')], { cwd: app, encoding: 'utf8' });
  assert.match(out, /^running 2\.0\.0 pid \d+ handovers 1\n$/);
  assert.equal(JSON.parse(read(path.join(app, 'package.json'))).version, '2.0.0');
  assert.equal(boot.readJson(boot.paths(app).applied).boots, 1, 'the new version counted its start');
});

test('startAgain gives up after a few hand-overs in one process, so the caller exits instead', () => {
  const dir = tmpDir();
  const file = path.join(dir, 'main.js');
  write(file, 'globalThis.__sbsMainLoads = (globalThis.__sbsMainLoads || 0) + 1;');
  const before = globalThis.__sbsStartAgain;
  try {
    globalThis.__sbsStartAgain = 0;
    for (let i = 0; i < boot.MAX_START_AGAIN; i++) assert.equal(boot.startAgain(file), true);
    assert.equal(boot.startAgain(file), false);
    assert.equal(globalThis.__sbsMainLoads, boot.MAX_START_AGAIN);
  } finally {
    globalThis.__sbsStartAgain = before;
    delete globalThis.__sbsMainLoads;
  }
});

// ---- updater: release bundles (the app with its node_modules) ----
