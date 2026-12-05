'use strict';

/**
 * Self-update from the repository's GitHub releases: the running half.
 *
 * It checks GitHub's newest release (once a day, and when asked), and on the
 * user's click prepares that release beside the running app, under
 * updates/staging/<version>/:
 *
 *   1. download the release's bundle, sbs-management-tool-v<version>.tar.gz:
 *      the app with its production node_modules already installed, built
 *      and checked in CI (scripts/build-bundle.sh, scripts/check-bundle.js),
 *      and check its SHA-256 against the one GitHub gives for the file (the
 *      repository is public, so no token is used);
 *   2. unpack it (targz.js) and check its package.json says that version;
 *   3. its dependencies came with it: nothing is installed. Only a release
 *      without a bundle (the workflow never publishes one, but a release
 *      made by hand could be) falls back to the source archive and
 *      `npm ci --omit=dev`;
 *   4. `node scripts/self-check.js` in it: every module of the new version
 *      must load, from its own folder, before anything is swapped.
 *
 * Only then does it write updates/pending.json and ask server.js to restart.
 * Install answers at once; the work goes on in the background and reports
 * each step, the bytes downloaded, the packages installed and a log through
 * status().progress (update-progress.js), which the Updates window polls.
 * The swap itself, the rollback, and the list of files an update never
 * touches are in update-boot.js, which runs before anything else loads. A
 * failure at any step above leaves the running app exactly as it was.
 *
 * Nothing here installs without a click: autoCheck only checks.
 */

const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const { execFile } = require('child_process');
const boot = require('./update-boot');
const { extractTarGz } = require('./targz');
const progress = require('./update-progress');

const REPO = process.env.SBS_UPDATE_REPO || 'josvitt/sbs-management-tool';
const API = 'https://api.github.com';
const CHECK_EVERY_MS = 24 * 60 * 60 * 1000;
const FIRST_CHECK_MS = 2 * 60 * 1000;
const CONFIRM_AFTER_MS = 60 * 1000;
const MAX_DOWNLOAD = 100 * 1024 * 1024;
const NPM_TIMEOUT_MS = 15 * 60 * 1000;
// Hosts a download may be redirected to: GitHub's own (codeload for the
// source archive, release-assets/objects.githubusercontent.com for a
// release's files).
const GITHUB_HOST = /^https:\/\/([a-z0-9-]+\.)*github(usercontent)?\.com\//i;

/** A release's bundle file name; the release workflow uploads it. */
function bundleName(version) { return 'sbs-management-tool-v' + version + '.tar.gz'; }

/**
 * The bundle among a release's assets (GitHub's release JSON), or null.
 * `digest` is GitHub's own "sha256:<hex>" for the file; `sha256Url` is the
 * <name>.sha256 file the workflow uploads beside it, used when GitHub gives
 * no digest.
 */
function bundleAsset(release, version, repo) {
  const assets = Array.isArray(release && release.assets) ? release.assets : [];
  const name = bundleName(version);
  const prefix = 'https://github.com/' + (repo || REPO) + '/releases/download/';
  const okUrl = (a) => a && typeof a.browser_download_url === 'string' && a.browser_download_url.startsWith(prefix);
  const file = assets.find((a) => a && a.name === name && okUrl(a));
  if (!file) return null;
  const sum = assets.find((a) => a && a.name === name + '.sha256' && okUrl(a));
  const digest = typeof file.digest === 'string' && /^sha256:[0-9a-f]{64}$/i.test(file.digest) ? file.digest.toLowerCase() : null;
  return {
    name, url: file.browser_download_url, size: Number(file.size) || null,
    digest, sha256Url: sum ? sum.browser_download_url : null
  };
}

/**
 * deps: { appDir, fetch, log, run (child-process runner), restart,
 *   confirmHere (false: the launcher marks an update good, not this server) }.
 * Everything that touches the network or a child process is injected so the
 * tests can run it offline.
 */
function create(deps) {
  deps = deps || {};
  const appDir = deps.appDir || __dirname;
  const p = boot.paths(appDir);
  const files = {
    settings: path.join(p.dir, 'settings.json'),
    latest: path.join(p.dir, 'latest.json'),
    lastRun: path.join(p.dir, 'last-run.json'),
    timings: path.join(p.dir, 'timings.json')
  };
  const doFetch = deps.fetch || ((...a) => fetch(...a));
  const log = deps.log || { info() {}, warn() {}, error() {} };
  const run = deps.run || runChild;
  const restart = deps.restart || (() => process.exit(boot.RESTART));

  let phase = 'idle';       // idle | checking | downloading | preparing | restarting
  let phaseError = null;
  let timer = null;
  let tracker = null;       // the run in progress (update-progress.js)
  let job = null;           // its promise, for settled()
  const saveRun = () => { try { if (tracker) boot.writeJson(files.lastRun, tracker.run); } catch (e) { /* the run is still in memory */ } };

  // ---- versions ----
  function currentVersion() {
    const pkg = boot.readJson(path.join(appDir, 'package.json'));
    return (pkg && pkg.version) || '0.0.0';
  }
  function parseVersion(v) {
    const m = String(v || '').trim().replace(/^v/, '').match(/^(\d+)\.(\d+)\.(\d+)$/);
    return m ? m.slice(1).map(Number) : null;
  }
  function isNewer(a, b) {   // is a newer than b?
    const x = parseVersion(a); const y = parseVersion(b);
    if (!x || !y) return false;
    for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] > y[i];
    return false;
  }

  // ---- settings ----
  function settings() {
    return Object.assign({ autoCheck: true }, boot.readJson(files.settings) || {});
  }
  function saveSettings(patch) {
    const next = settings();
    if (patch && typeof patch.autoCheck === 'boolean') next.autoCheck = patch.autoCheck;
    boot.writeJson(files.settings, next);
    schedule();
    return next;
  }
  // ---- GitHub ----
  // The repository is public: every call is made without a token. (Versions
  // before 2.2.0 could keep an optional one in updates/token.enc; start()
  // removes that file.)
  const HEADERS = { 'Accept': 'application/vnd.github+json', 'User-Agent': 'sbs-management-tool-updater', 'X-GitHub-Api-Version': '2022-11-28' };
  function api(url, opts) {
    return doFetch(url, Object.assign({}, opts, { headers: HEADERS }));
  }
  function explain(r) {
    const status = r.status;
    const limited = r.headers && r.headers.get && r.headers.get('x-ratelimit-remaining') === '0';
    if (status === 401) return 'GitHub refused the request.';
    if (status === 403 || status === 429) return limited || status === 429
      ? 'GitHub\'s hourly limit for update checks from this address is used up. Try again in an hour.'
      : 'GitHub refused the request (HTTP ' + status + ').';
    if (status === 404) return 'GitHub could not find a release in ' + REPO + '.';
    return 'GitHub answered HTTP ' + status + '.';
  }

  async function check() {
    if (phase !== 'idle') throw new Error('An update is already in progress.');
    phase = 'checking'; phaseError = null;
    // A failed check keeps the release the last good one found, so a passing
    // network problem does not hide an update that is waiting.
    const prior = (boot.readJson(files.latest) || {}).latest || null;
    const record = { checkedAt: new Date().toISOString(), latest: prior, error: null };
    try {
      const r = await api(API + '/repos/' + REPO + '/releases/latest', { signal: AbortSignal.timeout(30000) });
      if (!r.ok) throw new Error(explain(r));
      const b = await r.json();
      const version = String(b.tag_name || '').replace(/^v/, '');
      if (!parseVersion(version)) throw new Error('The newest release is tagged "' + b.tag_name + '", not vX.Y.Z.');
      record.latest = {
        version, tag: b.tag_name, name: b.name || b.tag_name,
        notes: String(b.body || '').slice(0, 20000),
        publishedAt: b.published_at || null, url: b.html_url || null,
        bundle: bundleAsset(b, version, REPO)
      };
      log.info('update', 'Checked for updates', { current: currentVersion(), latest: version });
    } catch (e) {
      record.error = e.name === 'TimeoutError' ? 'GitHub did not answer within 30 seconds.' : e.message;
      log.warn('update', 'Update check failed', { message: record.error });
    } finally {
      phase = 'idle';
    }
    try { boot.writeJson(files.latest, record); } catch (e) { /* the answer is still returned */ }
    return status();
  }

  // One redirect is followed, and only to a GitHub host.
  async function follow(r) {
    if (r.status < 300 || r.status >= 400) return r;
    const loc = r.headers.get('location');
    if (!loc || !GITHUB_HOST.test(loc)) throw new Error('GitHub sent the download somewhere unexpected.');
    return doFetch(loc, { headers: { 'User-Agent': 'sbs-management-tool-updater' }, signal: AbortSignal.timeout(5 * 60000) });
  }
  async function body(res, onProgress, limit) {
    if (!res.ok) throw new Error('Download failed: ' + explain(res));
    const len = Number(res.headers.get('content-length') || 0);
    if (len > limit) throw new Error('The release archive is larger than expected.');
    if (onProgress) onProgress(0, len || null);
    return readLimited(res, limit, (n) => onProgress && onProgress(n, len || null));
  }
  const fileGet = (url) => doFetch(url, { headers: { 'User-Agent': 'sbs-management-tool-updater' },
    redirect: 'manual', signal: AbortSignal.timeout(60000) });

  // The source archive: the API answers with a redirect to codeload.github.com.
  async function download(tag, onProgress) {
    const r = await api(API + '/repos/' + REPO + '/tarball/' + encodeURIComponent(tag),
      { redirect: 'manual', signal: AbortSignal.timeout(60000) });
    return body(await follow(r), onProgress, MAX_DOWNLOAD);
  }

  // The bundle: github.com answers with a redirect to GitHub's file host.
  async function downloadBundle(bundle, onProgress) {
    if (!GITHUB_HOST.test(bundle.url)) throw new Error('GitHub sent the download somewhere unexpected.');
    return body(await follow(await fileGet(bundle.url)), onProgress, MAX_DOWNLOAD);
  }

  // The SHA-256 the bundle must have: GitHub's digest for the file, else the
  // .sha256 file uploaded beside it. A bundle with neither is not installed.
  async function expectedSha256(bundle) {
    if (bundle.digest) return { hex: bundle.digest.slice('sha256:'.length), from: 'GitHub' };
    if (!bundle.sha256Url || !GITHUB_HOST.test(bundle.sha256Url)) {
      throw new Error('The release gives no checksum for ' + bundle.name + ', so it was not installed.');
    }
    const text = (await body(await follow(await fileGet(bundle.sha256Url)), null, 4096))
      .toString('utf8').trim().split(/\s+/)[0].toLowerCase();
    if (!/^[0-9a-f]{64}$/.test(text)) throw new Error('The checksum file for ' + bundle.name + ' could not be read.');
    return { hex: text, from: bundle.name + '.sha256' };
  }

  /**
   * Start preparing the newest release. Answers at once with the status (its
   * `progress` shows the steps); the work goes on in the background, and a
   * failure there leaves the app as it was and shows in progress and
   * phaseError. Refuses (throws) only when there is nothing to install or an
   * update is already running.
   */
  function install() {
    if (phase !== 'idle') return Promise.reject(new Error('An update is already in progress.'));
    const latest = (boot.readJson(files.latest) || {}).latest;
    const from = currentVersion();
    if (!latest || !isNewer(latest.version, from)) return Promise.reject(new Error('There is no newer version to install. Check for updates first.'));
    phaseError = null;
    phase = 'downloading';
    const timings = boot.readJson(files.timings);
    // With a bundle there is nothing to install, so the last npm run's time
    // is no guide to that step.
    const estMs = latest.bundle ? { dependencies: progress.BUNDLED_DEPENDENCIES_MS } : null;
    tracker = progress.createRun({ version: latest.version, from, timings, now: deps.now, estMs });
    tracker.line('Updating from ' + from + ' to ' + latest.version);
    job = prepare(latest, from, timings).catch(() => { /* recorded in progress and phaseError */ });
    return Promise.resolve(status());
  }

  /** Resolves once a running install has finished or failed (tests, shutdown). */
  function settled() { return job || Promise.resolve(); }

  async function prepare(latest, from, timings) {
    const dir = path.join(p.staging, latest.version);
    const t = tracker;
    try {
      const bundle = latest.bundle || null;
      log.info('update', 'Downloading update', { version: latest.version, bundle: bundle ? bundle.name : null });
      t.begin('download', bundle
        ? 'Downloading ' + bundle.name + ' (the app with its dependencies) from GitHub'
        : 'Downloading ' + latest.tag + ' from GitHub (source only: this release has no bundle)');
      saveRun();
      const expected = (bundle && bundle.size) || (timings && timings.bytes);
      const onBytes = (n, total) => {
        const of = total || expected || null;
        t.progress('download', of ? Math.min(0.99, n / of) : null, { bytes: n, total: of, approx: !total && !!of });
      };
      const gz = bundle ? await downloadBundle(bundle, onBytes) : await download(latest.tag, onBytes);
      t.progress('download', 1, { bytes: gz.length, total: gz.length, approx: false });
      if (bundle) {
        const want = await expectedSha256(bundle);
        const got = crypto.createHash('sha256').update(gz).digest('hex');
        if (got !== want.hex) {
          throw new Error('The download does not match the release\'s checksum (SHA-256 ' + got + ', ' + want.from + ' says ' + want.hex + ').');
        }
        t.line('SHA-256 ' + got + ' matches ' + want.from);
      }
      t.end('download', 'Downloaded ' + gz.length + ' bytes' + (bundle ? ', checksum matches' : ''));

      phase = 'preparing';
      t.begin('unpack', 'Unpacking into updates/staging/' + latest.version);
      saveRun();
      boot.remove(p.staging);
      const out = extractTarGz(gz, dir, { strip: 1 });
      t.end('unpack', 'Unpacked' + (out && out.files != null ? ' ' + out.files + ' files' : ''));

      t.begin('verify', 'Checking the release says version ' + latest.version);
      const pkg = boot.readJson(path.join(dir, 'package.json'));
      if (!pkg || pkg.version !== latest.version) {
        throw new Error('The downloaded release says version ' + (pkg && pkg.version) + ', not ' + latest.version + '.');
      }
      for (const n of fs.readdirSync(dir)) if (boot.isProtected(n)) boot.remove(path.join(dir, n));
      t.end('verify', 'It is version ' + pkg.version);

      if (bundle) {
        t.begin('dependencies', 'Checking the dependencies that came with the release');
        const lock = boot.readJson(path.join(dir, 'node_modules', '.package-lock.json'));
        if (!lock || !lock.packages) throw new Error('The release bundle has no installed dependencies (node_modules).');
        const n = Object.keys(lock.packages).filter(Boolean).length;
        t.end('dependencies', 'Included in the release: ' + n + ' packages, nothing to install');
      } else {
        // npm logs one line per package tarball at --loglevel=http; counted
        // against the lockfile's packages, that is how far the install is.
        t.begin('dependencies', 'Running npm ci (installing the new version\'s dependencies)');
        saveRun();
        const lock = boot.readJson(path.join(dir, 'package-lock.json'));
        const total = lock && lock.packages ? Object.entries(lock.packages).filter(([k, v]) => k && !(v && v.dev)).length : 0;
        let done = 0;
        const npmOut = (text) => {
          for (const ln of String(text).split(/\r?\n/)) {
            if (!ln.trim()) continue;
            if (/^npm http (fetch|cache) .*\.tgz/.test(ln)) {
              done++;
              if (total) t.progress('dependencies', Math.min(0.98, done / total), { done: Math.min(done, total), total });
            }
            t.line(ln);
          }
        };
        // Its own cache under updates/: the service account may have no usable
        // home folder, and ProtectSystem=strict allows writes only to the app.
        const npmEnv = Object.assign({}, process.env, { npm_config_cache: path.join(p.dir, 'npm-cache'), npm_config_update_notifier: 'false' });
        await run(process.execPath, [npmCli(), 'ci', '--omit=dev', '--no-audit', '--no-fund', '--loglevel=http'], {
          cwd: dir, timeout: NPM_TIMEOUT_MS,
          env: npmEnv, onOutput: npmOut
        }, 'Installing the new version\'s dependencies failed');
        // The Windows service starts node_modules/node-windows/lib/wrapper.js.
        // Since 2.33.0 it is an optional dependency, so npm ci installs it; a
        // release older than that does not list it, so it is carried over
        // from this install. Without it the service could not start again.
        const nw = boot.readJson(path.join(appDir, 'node_modules', 'node-windows', 'package.json'));
        if (nw && nw.version && !fs.existsSync(path.join(dir, 'node_modules', 'node-windows', 'package.json'))) {
          t.line('Carrying the Windows service helper (node-windows ' + nw.version + ') over');
          await run(process.execPath, [npmCli(), 'install', '--no-save', '--no-audit', '--no-fund', 'node-windows@' + nw.version], {
            cwd: dir, timeout: NPM_TIMEOUT_MS,
            env: npmEnv, onOutput: (x) => t.line(x)
          }, 'Carrying the Windows service helper (node-windows) over failed');
        }
        t.end('dependencies', 'Dependencies installed');
      }

      t.begin('selfcheck', 'Loading every module of the new version (scripts/self-check.js)');
      saveRun();
      const check = await run(process.execPath, [path.join('scripts', 'self-check.js')], { cwd: dir, timeout: 60000 },
        'The new version failed its start-up check');
      if (!/self-check ok/.test(check)) throw new Error('The new version failed its start-up check.');
      t.end('selfcheck', check.trim());

      boot.writeJson(p.pending, { action: 'install', version: latest.version, from, staged: path.relative(p.dir, dir), at: new Date().toISOString() });
      try { boot.writeJson(files.timings, progress.timingsOf(t.run, timings)); } catch (e) { /* only the next estimate */ }
      log.info('update', 'Update prepared; restarting into it', { version: latest.version, from });
      t.begin('restart', 'Restarting: the app swaps the new version in as it starts, then starts again');
      saveRun();
      phase = 'restarting';
      setTimeout(restart, 300);
    } catch (e) {
      phase = 'idle';
      phaseError = e.message;
      t.fail(e.message);
      saveRun();
      boot.remove(p.staging);
      log.error('update', 'Update failed; nothing was changed', { version: latest.version, message: e.message });
      throw e;
    }
  }

  // At start-up: a run that ended in a restart is finished here, as done when
  // this is the version it installed (and its restart time is kept for the
  // next estimate), or as failed when the app came back as another version.
  function finishRestart() {
    const last = boot.readJson(files.lastRun);
    if (!last || last.state !== 'restarting') return;
    const t = progress.track(last, deps.now);
    const outcome = boot.readJson(p.status);
    if (currentVersion() === last.version) {
      t.end('restart', 'Running ' + last.version);
      const timings = boot.readJson(files.timings);
      try { boot.writeJson(files.timings, progress.timingsOf(last, timings)); } catch (e) { /* only the next estimate */ }
    } else {
      t.fail((outcome && outcome.message) || ('The app started again as ' + currentVersion() + ', not ' + last.version + '.'));
    }
    try { boot.writeJson(files.lastRun, last); } catch (e) { /* best effort */ }
  }

  function requestRollback() {
    if (phase !== 'idle') throw new Error('An update is already in progress.');
    const applied = boot.readJson(p.applied);
    if (!applied || !applied.backup || !fs.existsSync(path.join(p.dir, applied.backup))) {
      throw new Error('There is no earlier version to go back to.');
    }
    boot.writeJson(p.pending, { action: 'rollback', at: new Date().toISOString() });
    log.info('update', 'Going back to the previous version; restarting', { from: applied.version, to: applied.from });
    phase = 'restarting';
    setTimeout(restart, 300);
    return status();
  }

  /** Mark a just-installed version good once it has served for a minute. */
  function confirmWhenHealthy() {
    const applied = boot.readJson(p.applied);
    if (!applied || applied.confirmed) return;
    const t = setTimeout(() => {
      const a = boot.readJson(p.applied);
      if (!a || a.confirmed || a.version !== currentVersion()) return;
      a.confirmed = true; a.confirmedAt = new Date().toISOString();
      boot.writeJson(p.applied, a);
      log.info('update', 'Updated version is running normally', { version: a.version, from: a.from });
    }, deps.confirmAfterMs != null ? deps.confirmAfterMs : CONFIRM_AFTER_MS);
    if (t.unref) t.unref();
  }

  function schedule() {
    if (timer) { clearTimeout(timer); timer = null; }
    if (!settings().autoCheck) return;
    const last = Date.parse((boot.readJson(files.latest) || {}).checkedAt || '') || 0;
    const wait = Math.max(FIRST_CHECK_MS, last + CHECK_EVERY_MS - Date.now());
    timer = setTimeout(() => { check().catch(() => {}).finally(schedule); }, wait);
    if (timer.unref) timer.unref();
  }
  function start() {
    // A token saved by an earlier version is no longer used: remove it.
    boot.remove(path.join(p.dir, 'token.enc'));
    finishRestart();
    // Under the launcher (server.js) the launcher does this instead, once the
    // server answers (launcher.js), as it will for a server in another language.
    if (deps.confirmHere !== false) confirmWhenHealthy();
    schedule();
  }
  function stop() { if (timer) clearTimeout(timer); timer = null; }

  const now = () => (deps.now ? deps.now() : Date.now());
  function withEstimate(r) {
    return r ? Object.assign({}, r, { estimate: progress.estimate(r, now()) }) : null;
  }

  function status() {
    const rec = boot.readJson(files.latest) || {};
    const applied = boot.readJson(p.applied);
    const current = currentVersion();
    return {
      current, repo: REPO,
      settings: settings(),
      checkedAt: rec.checkedAt || null,
      checkError: rec.error || null,
      latest: rec.latest || null,
      available: !!(rec.latest && isNewer(rec.latest.version, current)),
      phase, phaseError,
      // The run in progress, else the last one (kept across the restart).
      progress: withEstimate((tracker && tracker.run) || boot.readJson(files.lastRun)),
      now: now(),
      lastOutcome: boot.readJson(p.status),
      previous: applied && applied.backup && fs.existsSync(path.join(p.dir, applied.backup))
        ? { version: applied.from, confirmed: !!applied.confirmed } : null
    };
  }

  return { check, install, settled, requestRollback, status, saveSettings, start, stop, confirmWhenHealthy, isNewer, currentVersion };
}

// The body, read a chunk at a time and abandoned past `limit`: a reply that
// gives no length is not read whole into memory first.
async function readLimited(res, limit, onProgress) {
  const tooBig = () => new Error('The release archive is larger than expected.');
  if (!res.body || typeof res.body.getReader !== 'function') {
    const buf = Buffer.from(await res.arrayBuffer());
    if (buf.length > limit) throw tooBig();
    if (onProgress) onProgress(buf.length);
    return buf;
  }
  const reader = res.body.getReader();
  const chunks = [];
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.length;
    if (total > limit) { try { await reader.cancel(); } catch (e) { /* gone already */ } throw tooBig(); }
    chunks.push(Buffer.from(value));
    if (onProgress) onProgress(total);
  }
  return Buffer.concat(chunks, total);
}

// npm ships beside node: <node dir>/node_modules/npm on Windows,
// <prefix>/lib/node_modules/npm on Linux. SBS_NPM_CLI overrides.
function npmCli() {
  const dir = path.dirname(process.execPath);
  const candidates = [process.env.SBS_NPM_CLI,
    path.join(dir, 'node_modules', 'npm', 'bin', 'npm-cli.js'),
    path.join(dir, '..', 'lib', 'node_modules', 'npm', 'bin', 'npm-cli.js')].filter(Boolean);
  const found = candidates.find((c) => fs.existsSync(c));
  if (!found) throw new Error('npm was not found next to node (' + process.execPath + '). Set SBS_NPM_CLI to npm-cli.js.');
  return found;
}

// opts.onOutput, when given, is handed the child's output (stdout and
// stderr) a line at a time as it arrives, for the update's log.
function runChild(cmd, args, opts, failMessage) {
  const { onOutput, ...execOpts } = opts || {};
  return new Promise((resolve, reject) => {
    const child = execFile(cmd, args, Object.assign({ maxBuffer: 16 * 1024 * 1024, windowsHide: true }, execOpts), (err, stdout, stderr) => {
      if (err) {
        const tail = String(stderr || stdout || err.message).trim().split(/\r?\n/).slice(-3).join(' ');
        return reject(new Error(failMessage + ': ' + tail));
      }
      resolve(String(stdout || ''));
    });
    if (onOutput) {
      // Whole lines only: a chunk can end part-way through one.
      for (const stream of [child.stdout, child.stderr]) {
        if (!stream) continue;
        let rest = '';
        stream.on('data', (d) => {
          const parts = (rest + String(d)).split(/\r?\n/);
          rest = parts.pop();
          for (const ln of parts) if (ln.trim()) onOutput(ln);
        });
        stream.on('end', () => { if (rest.trim()) onOutput(rest); rest = ''; });
      }
    }
  });
}

module.exports = { create, REPO, readLimited, runChild, bundleName, bundleAsset };
