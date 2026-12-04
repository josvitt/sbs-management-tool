'use strict';
// Offline tests for self-update: the archive reader (targz.js), the swap and
// rollback at start-up (update-boot.js), and the check/prepare half
// (updater.js) with GitHub, npm and the vault replaced by stand-ins.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');
const http = require('http');

const boot = require('../update-boot');
const { extractTarGz } = require('../targz');
const updaterMod = require('../updater');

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

// ---- updater: check and prepare ----

function fakeResponse(status, body, headers) {
  const buf = Buffer.isBuffer(body) ? body : Buffer.from(typeof body === 'string' ? body : JSON.stringify(body || {}));
  const h = new Map(Object.entries(headers || {}));
  return {
    ok: status >= 200 && status < 300, status,
    headers: { get: (k) => h.get(k.toLowerCase()) || null },
    json: async () => JSON.parse(buf.toString()),
    arrayBuffer: async () => buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.length)
  };
}
function makeUpdater(app, routes, extra) {
  const calls = [];
  const u = updaterMod.create(Object.assign({
    appDir: app, log: { info() {}, warn() {}, error() {} },
    fetch: async (url, opts) => {
      calls.push({ url, auth: opts && opts.headers && opts.headers.Authorization });
      for (const [re, fn] of routes) if (re.test(url)) return fn(url, opts);
      return fakeResponse(404, {});
    },
    run: async (cmd, args) => (args.join(' ').includes('self-check') ? 'self-check ok (40 modules)' : ''),
    restart: () => calls.push({ restart: true })
  }, extra || {}));
  return { u, calls };
}
const releaseRoute = (version) => [/\/releases\/latest$/, () => fakeResponse(200, {
  tag_name: 'v' + version, name: 'v' + version, body: 'Notes for ' + version,
  published_at: '2026-11-24T10:00:00Z', html_url: 'https://github.com/x/y/releases/tag/v' + version
})];

test('the public repository is checked with no token at all', async () => {
  const { app } = installedApp();
  const { u, calls } = makeUpdater(app, [releaseRoute('1.2.0')]);
  const st = await u.check();
  assert.equal(st.checkError, null);
  assert.equal(st.available, true);
  assert.equal(st.token, undefined, 'the status says nothing about a token');
  assert.equal(calls[0].auth, undefined, 'no Authorization header');
});

test('a missing release and a used-up rate limit get plain explanations', async () => {
  const { app } = installedApp();
  assert.match((await makeUpdater(app, []).u.check()).checkError, /could not find a release/);
  const limited = makeUpdater(app, [[/releases\/latest$/, () => fakeResponse(403, {}, { 'x-ratelimit-remaining': '0' })]]).u;
  assert.match((await limited.check()).checkError, /hourly limit/);
});

test('no token is kept: an old saved one is removed at start, and no call carries one', async () => {
  const { app } = installedApp();
  fs.mkdirSync(path.join(app, 'updates'), { recursive: true });
  fs.writeFileSync(path.join(app, 'updates', 'token.enc'), 'old encrypted token');
  const { u, calls } = makeUpdater(app, [releaseRoute('1.2.0')]);
  assert.equal(typeof u.saveToken, 'undefined');
  u.start(); u.stop();
  assert.equal(fs.existsSync(path.join(app, 'updates', 'token.enc')), false);
  const st = await u.check();
  assert.equal(st.available, true);
  assert.equal(st.latest.notes, 'Notes for 1.2.0');
  assert.equal(calls[0].auth, undefined);
  // A later failed check keeps showing the release it already found.
  const offline = makeUpdater(app, [[/releases\/latest$/, () => fakeResponse(500, {})]]).u;
  const again = await offline.check();
  assert.match(again.checkError, /HTTP 500/);
  assert.equal(again.available, true);
});

test('the same or an older release is not offered', async () => {
  const { app } = installedApp();
  for (const v of ['1.0.0', '0.9.9']) {
    const { u } = makeUpdater(app, [releaseRoute(v)]);
    assert.equal((await u.check()).available, false);
  }
  const { u } = makeUpdater(app, []);
  assert.equal(u.isNewer('1.10.0', '1.9.9'), true);
  assert.equal(u.isNewer('2.0.0', 'garbage'), false);
});

test('install downloads, prepares and checks the release, then asks for a restart', async () => {
  const { app, keep } = installedApp();
  const archive = releaseArchive('1.2.0');
  const { u, calls } = makeUpdater(app, [
    releaseRoute('1.2.0'),
    [/\/tarball\/v1\.2\.0$/, () => fakeResponse(302, '', { location: 'https://codeload.github.com/x/y/legacy.tar.gz/v1.2.0?token=t' })],
    [/^https:\/\/codeload\.github\.com\//, () => fakeResponse(200, archive)]
  ]);
  await u.check();
  await u.install();
  await u.settled();
  await new Promise((r) => setTimeout(r, 400));
  assert.ok(calls.some((c) => c.restart), 'restart requested');
  assert.ok(calls.every((c) => c.auth === undefined), 'no call carries a token');
  const pending = boot.readJson(path.join(app, 'updates', 'pending.json'));
  assert.equal(pending.version, '1.2.0'); assert.equal(pending.from, '1.0.0');
  assert.equal(read(path.join(app, 'updates', pending.staged, 'server.js')), '// v1.2.0');
  // Nothing in the running app has changed yet.
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
  assertKept(app, keep);
  // And the start-up half finishes it.
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v1.2.0');
  assertKept(app, keep);
});

test('a failed preparation leaves nothing behind and nothing pending', async () => {
  const { app } = installedApp();
  const wrongVersion = releaseArchive('9.9.9');
  const routes = [
    releaseRoute('1.2.0'),
    [/\/tarball\//, () => fakeResponse(302, '', { location: 'https://codeload.github.com/x' })],
    [/^https:\/\/codeload/, () => fakeResponse(200, wrongVersion)]
  ];
  const { u } = makeUpdater(app, routes);
  await u.check();
  await u.install();
  await u.settled();
  assert.match(u.status().progress.error, /says version 9\.9\.9/);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'staging')), false);
  assert.equal(u.status().phase, 'idle');
  assert.match(u.status().phaseError, /9\.9\.9/);

  // npm failing, or the new version failing its start-up check, also stops it.
  const good = releaseArchive('1.2.0');
  routes[2] = [/^https:\/\/codeload/, () => fakeResponse(200, good)];
  const failing = makeUpdater(app, routes, { run: async () => { throw new Error('self-check failed: web.js: boom'); } }).u;
  await failing.check();
  await failing.install();
  await failing.settled();
  assert.match(failing.status().phaseError, /boom/);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
});

test('a download redirected off GitHub is refused', async () => {
  const { app } = installedApp();
  const { u } = makeUpdater(app, [
    releaseRoute('1.2.0'),
    [/\/tarball\//, () => fakeResponse(302, '', { location: 'https://evil.example/x.tar.gz' })]
  ]);
  await u.check();
  await u.install();
  await u.settled();
  assert.match(u.status().phaseError, /somewhere unexpected/);
});

test('install with nothing newer is refused', async () => {
  const { app } = installedApp();
  const { u } = makeUpdater(app, [releaseRoute('1.0.0')]);
  await u.check();
  await assert.rejects(u.install(), /no newer version/);
});

test('the new version is marked good only after it has stayed up', async () => {
  const { app } = installedApp();
  stage(app, '2.0.0');
  boot.run({ appDir: app, log: quiet });
  const { u } = makeUpdater(app, [], { confirmAfterMs: 20 });
  assert.equal(u.status().previous.confirmed, false);
  u.confirmWhenHealthy();
  await new Promise((r) => setTimeout(r, 60));
  // package.json in the app is still 1.0.0 in this fixture (the stand-in
  // release has its own), so make it the installed version first.
  write(path.join(app, 'package.json'), JSON.stringify({ version: '2.0.0' }));
  u.confirmWhenHealthy();
  await new Promise((r) => setTimeout(r, 60));
  assert.equal(u.status().previous.confirmed, true);
  assert.equal(u.status().previous.version, '1.0.0');
});

// ---- routes ----

test('the update routes are behind the request guard, and there is no token route', async () => {
  const app = require('../web');
  const stub = {
    status: () => ({ current: '1.0.0' }),
    install: async () => { throw new Error('must not be reached'); },
    check: async () => ({}), requestRollback: () => ({}), saveSettings: () => {}
  };
  require('../routes/update')(app, stub);
  const server = app.listen(0, '127.0.0.1');
  await new Promise((r) => server.once('listening', r));
  const base = 'http://127.0.0.1:' + server.address().port;
  const call = (p, method, headers) => new Promise((resolve, reject) => {
    const req = http.request(base + p, { method, headers: Object.assign({ 'Content-Type': 'application/json' }, headers), agent: false }, (res) => {
      let body = ''; res.on('data', (d) => { body += d; }); res.on('end', () => resolve({ status: res.statusCode, body }));
    });
    req.on('error', reject); req.end(method === 'POST' ? '{}' : undefined);
  });
  try {
    assert.equal((await call('/api/update/install', 'POST', { Origin: 'http://evil.example' })).status, 403);
    const st = await call('/api/update/status', 'GET', {});
    assert.equal(st.status, 200);
    assert.deepEqual(JSON.parse(st.body), { current: '1.0.0' });
    assert.equal((await call('/api/update/token', 'POST', {})).status, 404);
  } finally {
    server.closeAllConnections();
    await new Promise((r) => server.close(r));
  }
});

test('a release download is abandoned once it passes the size limit, length given or not', async () => {
  const { readLimited } = require('../updater');
  const stream = (sizes) => ({ body: new ReadableStream({ start(c) { for (const n of sizes) c.enqueue(new Uint8Array(n)); c.close(); } }) });
  assert.equal((await readLimited(stream([10, 20]), 100)).length, 30);
  await assert.rejects(readLimited(stream([60, 60]), 100), /larger than expected/);
  await assert.rejects(readLimited({ arrayBuffer: async () => new ArrayBuffer(200) }, 100), /larger than expected/);
});

// ---- progress: steps, estimate, log ----

const progressMod = require('../update-progress');

test('install answers at once and reports each step, the bytes, the packages and a log', async () => {
  const { app } = installedApp();
  const lock = { packages: { '': {}, 'node_modules/a': {}, 'node_modules/b': {}, 'node_modules/c': {}, 'node_modules/dev': { dev: true } } };
  const archive = releaseArchive('1.2.0', [{ name: 'josvitt-sbs-management-tool-abc1234/package-lock.json', data: JSON.stringify(lock) }]);
  let release;
  const gate = new Promise((r) => { release = r; });
  const seen = [];
  const { u, calls } = makeUpdater(app, [
    releaseRoute('1.2.0'),
    [/\/tarball\//, () => fakeResponse(302, '', { location: 'https://codeload.github.com/x/y/legacy.tar.gz/v1.2.0' })],
    [/^https:\/\/codeload/, async () => { await gate; return fakeResponse(200, archive); }]
  ], {
    run: async (cmd, args, opts) => {
      if (args.join(' ').includes('self-check')) return 'self-check ok (40 modules)';
      for (const n of ['a', 'b', 'c']) {
        opts.onOutput('npm http fetch GET 200 https://registry.npmjs.org/' + n + '/-/' + n + '-1.0.0.tgz 5ms (cache hit)');
        seen.push(u.status().progress.steps.find((s) => s.id === 'dependencies').detail);
      }
      opts.onOutput('added 3 packages in 1s');
      return '';
    }
  });
  await u.check();
  const first = await u.install();
  // Answered before the download finished, with the steps laid out.
  assert.equal(first.phase, 'downloading');
  assert.deepEqual(first.progress.steps.map((s) => s.id), ['download', 'unpack', 'verify', 'dependencies', 'selfcheck', 'restart']);
  assert.equal(first.progress.steps[0].state, 'running');
  assert.equal(first.progress.basis, 'guess', 'no update has been timed here yet');
  assert.ok(first.progress.estimate.remainingMs > 0);
  await assert.rejects(u.install(), /already in progress/);
  release();
  await u.settled();

  const st = u.status();
  assert.equal(st.phase, 'restarting');
  const pr = st.progress;
  assert.equal(pr.state, 'restarting');
  assert.deepEqual(pr.steps.map((s) => s.state), ['done', 'done', 'done', 'done', 'done', 'running']);
  assert.equal(pr.steps[0].detail.bytes, archive.length);
  assert.deepEqual(seen, [{ done: 1, total: 3 }, { done: 2, total: 3 }, { done: 3, total: 3 }], 'counted against the non-dev packages');
  assert.ok(pr.log.some((l) => /added 3 packages/.test(l.text)), 'npm output is in the log');
  assert.ok(pr.log.some((l) => /self-check ok/.test(l.text)));
  // Kept on disk for the version that starts next, with this run's timings.
  assert.equal(boot.readJson(path.join(app, 'updates', 'last-run.json')).state, 'restarting');
  const timings = boot.readJson(path.join(app, 'updates', 'timings.json'));
  assert.equal(timings.bytes, archive.length);
  assert.ok(timings.steps.download >= 0 && timings.steps.dependencies >= 0);
  await new Promise((r) => setTimeout(r, 400));
  assert.ok(calls.some((c) => c.restart));

  // The new version starts: the restart step is finished and timed.
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  const next = makeUpdater(app, []).u;
  next.start(); next.stop();
  const after = next.status().progress;
  assert.equal(after.state, 'done');
  assert.equal(after.steps[5].state, 'done');
  assert.equal(after.estimate.fraction, 1);
  assert.ok(boot.readJson(path.join(app, 'updates', 'timings.json')).steps.restart >= 0);
  // And the next run estimates from these timings.
  const again = progressMod.createRun({ version: '1.3.0', from: '1.2.0', timings: boot.readJson(path.join(app, 'updates', 'timings.json')) });
  assert.equal(again.run.basis, 'last');
});

test('a failed install marks the step it stopped at, keeps the log, and changes nothing', async () => {
  const { app } = installedApp();
  const { u } = makeUpdater(app, [
    releaseRoute('1.2.0'),
    [/\/tarball\//, () => fakeResponse(302, '', { location: 'https://codeload.github.com/x' })],
    [/^https:\/\/codeload/, () => fakeResponse(200, releaseArchive('1.2.0'))]
  ], { run: async (cmd, args, opts) => { opts.onOutput('npm ERR! network ETIMEDOUT'); throw new Error('npm failed: ETIMEDOUT'); } });
  await u.check();
  await u.install();
  await u.settled();
  const st = u.status();
  assert.equal(st.phase, 'idle');
  assert.equal(st.progress.state, 'failed');
  assert.deepEqual(st.progress.steps.map((s) => s.state), ['done', 'done', 'done', 'failed', 'pending', 'pending']);
  assert.match(st.progress.error, /ETIMEDOUT/);
  assert.ok(st.progress.log.some((l) => /npm ERR!/.test(l.text)));
  assert.equal(st.progress.estimate.remainingMs, null);
  assert.equal(boot.readJson(path.join(app, 'updates', 'last-run.json')).state, 'failed');
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
});

test('a restart that comes back as another version marks the run failed', () => {
  const { app } = installedApp();
  const t = progressMod.createRun({ version: '2.0.0', from: '1.0.0' });
  for (const id of ['download', 'unpack', 'verify', 'dependencies', 'selfcheck']) { t.begin(id); t.end(id); }
  t.begin('restart');
  boot.writeJson(path.join(app, 'updates', 'last-run.json'), t.run);
  boot.writeJson(path.join(app, 'updates', 'status.json'), { kind: 'install-failed', message: 'the prepared copy of 2.0.0 is missing' });
  const u = makeUpdater(app, []).u;
  u.start(); u.stop();
  const pr = u.status().progress;
  assert.equal(pr.state, 'failed');
  assert.equal(pr.steps[5].state, 'failed');
  assert.match(pr.error, /missing/);
});

test('the estimate follows the timings, a step\'s own fraction, and says when a step runs long', () => {
  let now = 0;
  const clock = () => now;
  const timings = { steps: { download: 10000, unpack: 1000, verify: 1000, dependencies: 20000, selfcheck: 3000, restart: 5000 } };
  const t = progressMod.createRun({ version: '2.0.0', from: '1.0.0', timings, now: clock });
  let e = progressMod.estimate(t.run, now);
  assert.equal(e.remainingMs, 40000);
  assert.equal(e.fraction, 0);
  t.begin('download');
  now = 4000;
  t.progress('download', 0.8, { bytes: 800, total: 1000 });
  e = progressMod.estimate(t.run, now);
  // 80% in 4 s: 1 s more for the download, then the other steps' 30 s.
  assert.equal(e.remainingMs, 31000);
  assert.equal(e.elapsedMs, 4000);
  t.end('download'); t.begin('unpack'); t.end('unpack'); t.begin('verify'); t.end('verify');
  t.begin('dependencies');
  now = 4000 + 40000;   // twice its 20 s, with no fraction reported
  e = progressMod.estimate(t.run, now);
  assert.equal(e.slow, true);
  assert.ok(e.fraction < 1);
  t.fail('stopped');
  e = progressMod.estimate(t.run, now);
  assert.equal(e.remainingMs, null);
});

test('the log keeps the newest lines only', () => {
  const t = progressMod.createRun({ version: '2.0.0', from: '1.0.0' });
  for (let i = 0; i < 1000; i++) t.line('line ' + i);
  assert.equal(t.run.log.length, 400);
  assert.equal(t.run.log[399].text, 'line 999');
});

test('a child\'s output reaches the log a whole line at a time', async () => {
  const { runChild } = require('../updater');
  const lines = [];
  const script = "process.stdout.write('one\\ntw'); setTimeout(() => { process.stdout.write('o\\nthree'); process.stderr.write('err line\\n'); }, 50);";
  const out = await runChild(process.execPath, ['-e', script], { onOutput: (l) => lines.push(l) }, 'failed');
  assert.equal(out, 'one\ntwo\nthree');
  assert.deepEqual(lines.sort(), ['err line', 'one', 'three', 'two']);
});

test('the download reports its bytes as they arrive', async () => {
  const { readLimited } = require('../updater');
  const got = [];
  const res = { body: new ReadableStream({ start(c) { c.enqueue(new Uint8Array(10)); c.enqueue(new Uint8Array(15)); c.close(); } }) };
  await readLimited(res, 100, (n) => got.push(n));
  assert.deepEqual(got, [10, 25]);
});

// The boot block of server.js, as a main script of a given version: after a
// swap it starts the main script now on disk in the same process.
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

const crypto = require('crypto');
const sha256 = (buf) => crypto.createHash('sha256').update(buf).digest('hex');
const DL = 'https://github.com/' + updaterMod.REPO + '/releases/download/';

// A bundle the way scripts/build-bundle.sh makes it: one top folder, the app
// and its installed node_modules.
function bundleArchive(version) {
  const top = 'sbs-management-tool-v' + version + '/';
  return makeTarGz([
    { name: top, type: '5' },
    { name: top + 'package.json', data: JSON.stringify({ name: 'sbs-management-tool', version }) },
    { name: top + 'server.js', data: '// v' + version },
    { name: top + 'node_modules/.package-lock.json', data: JSON.stringify({ packages: { 'node_modules/dep': {}, 'node_modules/node-windows': {} } }) },
    { name: top + 'node_modules/dep/index.js', data: 'dep v' + version },
    { name: top + 'node_modules/node-windows/package.json', data: '{"version":"1.0.0-beta.8"}' }
  ]);
}
const bundleRelease = (version, archive, opts) => {
  opts = opts || {};
  const name = updaterMod.bundleName(version);
  const assets = [{ name, size: archive.length, browser_download_url: DL + 'v' + version + '/' + name,
    digest: opts.digest === undefined ? 'sha256:' + sha256(archive) : opts.digest }];
  if (opts.sumFile) assets.push({ name: name + '.sha256', browser_download_url: DL + 'v' + version + '/' + name + '.sha256' });
  return [/\/releases\/latest$/, () => fakeResponse(200, { tag_name: 'v' + version, name: 'v' + version, body: 'Notes', assets })];
};
const assetRoutes = (archive, sumText) => [
  [/\/releases\/download\/.*\.sha256$/, () => fakeResponse(302, '', { location: 'https://release-assets.githubusercontent.com/sum' })],
  [/\/releases\/download\//, () => fakeResponse(302, '', { location: 'https://release-assets.githubusercontent.com/github-production-release-asset/x?sig=s' })],
  [/^https:\/\/release-assets\.githubusercontent\.com\/sum$/, () => fakeResponse(200, sumText || '')],
  [/^https:\/\/release-assets\.githubusercontent\.com\//, () => fakeResponse(200, archive)]
];

test('a release\'s bundle is found among its files, only at the repository\'s own download address', () => {
  const v = '1.2.0';
  const name = 'sbs-management-tool-v1.2.0.tar.gz';
  const hex = 'ab'.repeat(32);
  const b = updaterMod.bundleAsset({ assets: [
    { name: 'other.zip', browser_download_url: DL + 'v1.2.0/other.zip' },
    { name, size: 5, digest: 'sha256:' + hex.toUpperCase(), browser_download_url: DL + 'v1.2.0/' + name },
    { name: name + '.sha256', browser_download_url: DL + 'v1.2.0/' + name + '.sha256' }
  ] }, v);
  assert.deepEqual(b, { name, url: DL + 'v1.2.0/' + name, size: 5, digest: 'sha256:' + hex, sha256Url: DL + 'v1.2.0/' + name + '.sha256' });
  assert.equal(updaterMod.bundleAsset({ assets: [] }, v), null, 'no bundle: the source archive is used');
  assert.equal(updaterMod.bundleAsset({ assets: [{ name, browser_download_url: 'https://evil.example/' + name }] }, v), null);
  assert.equal(updaterMod.bundleAsset({ assets: [{ name: 'sbs-management-tool-v1.1.0.tar.gz', browser_download_url: DL + 'x' }] }, v), null,
    'only the bundle of the version released');
  assert.equal(updaterMod.bundleAsset({ assets: [{ name, digest: 'md5:00', browser_download_url: DL + name }] }, v).digest, null);
});

test('install from a bundle downloads it, checks its SHA-256, and installs nothing with npm', async () => {
  const { app, keep } = installedApp();
  const archive = bundleArchive('1.2.0');
  const ran = [];
  const { u, calls } = makeUpdater(app, [bundleRelease('1.2.0', archive), ...assetRoutes(archive)], {
    run: async (cmd, args) => { ran.push(args.join(' ')); return args.join(' ').includes('self-check') ? 'self-check ok (40 modules)' : ''; }
  });
  const checked = await u.check();
  assert.equal(checked.latest.bundle.name, 'sbs-management-tool-v1.2.0.tar.gz');
  const first = await u.install();
  assert.equal(first.progress.steps.find((s) => s.id === 'dependencies').estMs, progressMod.BUNDLED_DEPENDENCIES_MS);
  await u.settled();
  assert.equal(u.status().phaseError, null);
  assert.equal(u.status().phase, 'restarting');
  assert.deepEqual(ran, ['scripts/self-check.js'.replace('/', path.sep)], 'only the self-check runs: no npm');
  assert.ok(!calls.some((c) => c.url && /tarball|codeload/.test(c.url)), 'the source archive is not fetched');
  const pr = u.status().progress;
  assert.match(pr.steps.find((s) => s.id === 'download').state, /done/);
  assert.ok(pr.log.some((l) => l.text === 'SHA-256 ' + sha256(archive) + ' matches GitHub'));
  assert.ok(pr.log.some((l) => /Included in the release: 2 packages, nothing to install/.test(l.text)));
  // The start-up half swaps the bundle in, node_modules with it.
  assert.equal(boot.run({ appDir: app, log: quiet }), boot.RESTART);
  assert.equal(read(path.join(app, 'server.js')), '// v1.2.0');
  assert.equal(read(path.join(app, 'node_modules', 'dep', 'index.js')), 'dep v1.2.0');
  assert.ok(fs.existsSync(path.join(app, 'node_modules', 'node-windows', 'package.json')), 'the service wrapper comes with it');
  assertKept(app, keep);
});

test('a bundle whose SHA-256 does not match is not installed', async () => {
  const { app } = installedApp();
  const archive = bundleArchive('1.2.0');
  const { u } = makeUpdater(app, [bundleRelease('1.2.0', archive, { digest: 'sha256:' + '0'.repeat(64) }), ...assetRoutes(archive)]);
  await u.check();
  await u.install();
  await u.settled();
  assert.match(u.status().phaseError, /does not match the release's checksum/);
  assert.equal(u.status().progress.steps[0].state, 'failed');
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'staging')), false);
  assert.equal(read(path.join(app, 'server.js')), '// v1.0.0');
});

test('with no digest from GitHub the .sha256 file is used, and with neither the bundle is refused', async () => {
  const archive = bundleArchive('1.2.0');
  {
    const { app } = installedApp();
    const { u } = makeUpdater(app, [bundleRelease('1.2.0', archive, { digest: null, sumFile: true }),
      ...assetRoutes(archive, sha256(archive) + '  sbs-management-tool-v1.2.0.tar.gz\n')]);
    await u.check();
    await u.install();
    await u.settled();
    assert.equal(u.status().phaseError, null);
    assert.ok(u.status().progress.log.some((l) => /matches sbs-management-tool-v1\.2\.0\.tar\.gz\.sha256/.test(l.text)));
  }
  {
    const { app } = installedApp();
    const { u } = makeUpdater(app, [bundleRelease('1.2.0', archive, { digest: null }), ...assetRoutes(archive)]);
    await u.check();
    await u.install();
    await u.settled();
    assert.match(u.status().phaseError, /gives no checksum/);
  }
});

test('a bundle download redirected off GitHub is refused', async () => {
  const { app } = installedApp();
  const archive = bundleArchive('1.2.0');
  const { u } = makeUpdater(app, [bundleRelease('1.2.0', archive),
    [/\/releases\/download\//, () => fakeResponse(302, '', { location: 'https://evil.example/x.tar.gz' })]]);
  await u.check();
  await u.install();
  await u.settled();
  assert.match(u.status().phaseError, /somewhere unexpected/);
});

test('a bundle without node_modules is refused before anything is swapped', async () => {
  const { app } = installedApp();
  const archive = releaseArchive('1.2.0');   // source only, under the bundle's name
  const { u } = makeUpdater(app, [bundleRelease('1.2.0', archive), ...assetRoutes(archive)]);
  await u.check();
  await u.install();
  await u.settled();
  assert.match(u.status().phaseError, /no installed dependencies/);
  assert.equal(fs.existsSync(path.join(app, 'updates', 'pending.json')), false);
});

test('without a bundle npm ci still runs, and node-windows is carried over only when the release lacks it', async () => {
  for (const releaseHasIt of [false, true]) {
    const { app } = installedApp();
    write(path.join(app, 'node_modules', 'node-windows', 'package.json'), '{"version":"1.0.0-beta.8"}');
    const ran = [];
    const { u } = makeUpdater(app, [
      releaseRoute('1.2.0'),
      [/\/tarball\//, () => fakeResponse(302, '', { location: 'https://codeload.github.com/x' })],
      [/^https:\/\/codeload/, () => fakeResponse(200, releaseArchive('1.2.0'))]
    ], {
      run: async (cmd, args, opts) => {
        const line = args.slice(1).join(' ');
        ran.push(line);
        if (/^ci /.test(line) && releaseHasIt) write(path.join(opts.cwd, 'node_modules', 'node-windows', 'package.json'), '{}');
        return /self-check/.test(args.join(' ')) ? 'self-check ok (40 modules)' : '';
      }
    });
    await u.check();
    await u.install();
    await u.settled();
    assert.equal(u.status().phaseError, null);
    assert.ok(ran.some((l) => /^ci --omit=dev/.test(l)));
    assert.equal(ran.some((l) => /^install --no-save .*node-windows@1\.0\.0-beta\.8/.test(l)), !releaseHasIt);
  }
});
