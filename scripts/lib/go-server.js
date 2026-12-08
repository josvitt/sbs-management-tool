'use strict';

/**
 * The Go server (go/) for the lab and offline tests: built, given an
 * install folder, started in it, and asked requests.
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');
const http = require('http');
const { spawn, execFileSync } = require('child_process');

const ROOT = path.join(__dirname, '..', '..');
const EXE = process.platform === 'win32' ? '.exe' : '';

/** Build the Go server (needs Go) into a temp folder; returns the program's path. */
function buildServer() {
  const out = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-go-')), 'sbs-server' + EXE);
  execFileSync('go', ['build', '-o', out, './cmd/sbs-server'], { cwd: path.join(ROOT, 'go'), stdio: 'inherit' });
  return out;
}

// What a copy of the app leaves out: what is not the app, and what it writes.
const SKIP = new Set(['.git', 'node_modules', 'logs', 'config-history', 'updates', 'test-results', 'playwright-report',
  'state.enc', '.state-key', 'history.json', 'layouts.json', 'checks.json', 'known-hosts.json', 'go', 'dist']);

/**
 * A copy of the app in a temp folder (node_modules linked), with these
 * switches saved in its vault as vault.js writes it (docs/STORAGE.md):
 * AES-256-GCM under a .state-key, iv | tag | ciphertext.
 */
function installFolder(switches) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-pilot-'));
  fs.cpSync(ROOT, dir, { recursive: true, filter: (src) => !SKIP.has(path.basename(src)) || src === ROOT });
  fs.symlinkSync(path.join(ROOT, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
  const key = crypto.randomBytes(32);
  fs.writeFileSync(path.join(dir, '.state-key'), key, { mode: 0o600 });
  const iv = crypto.randomBytes(12);
  const c = crypto.createCipheriv('aes-256-gcm', key, iv);
  const plain = JSON.stringify({ switches, activeId: null, savedAt: new Date().toISOString() });
  const ct = Buffer.concat([c.update(plain, 'utf8'), c.final()]);
  fs.writeFileSync(path.join(dir, 'state.enc'), Buffer.concat([iv, c.getAuthTag(), ct]), { mode: 0o600 });
  return dir;
}

/**
 * The program built for this machine, put where a folder install has it
 * (bin/sbs-server-<os>-<cpu>), with how to run it there: { file, command,
 * args, env }.
 */
function installProgram(dir, built) {
  const os = { win32: 'windows', linux: 'linux', darwin: 'darwin' }[process.platform];
  const cpu = { x64: 'amd64', arm64: 'arm64' }[process.arch];
  const file = path.join(dir, 'bin', 'sbs-server-' + os + '-' + cpu + (os === 'windows' ? '.exe' : ''));
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.copyFileSync(built, file);
  fs.chmodSync(file, 0o755);
  return { file, command: file, args: ['-app', dir], env: {} };
}

async function waitFor(url, ms, proc, out) {
  const end = Date.now() + ms;
  for (;;) {
    try { await fetch(url); return; } catch (e) { /* not up yet */ }
    if (proc.exitCode != null) throw new Error('the server exited (' + proc.exitCode + '):\n' + out());
    if (Date.now() > end) throw new Error('the server did not answer ' + url + ':\n' + out());
    await new Promise((r) => setTimeout(r, 200));
  }
}

/**
 * Start a server program in an install folder on a port, the way the
 * starter does (stdin a pipe, SBS_LAUNCHED=1). Returns { port, stop, output }.
 */
async function startServer(command, args, dir, port, env) {
  let out = '';
  const p = spawn(command, args, {
    cwd: dir, stdio: ['pipe', 'pipe', 'pipe'],
    env: Object.assign({}, process.env, {
      PORT: String(port), SBS_LAUNCHED: '1',
      SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12)
    }, env || {})
  });
  p.stdout.on('data', (d) => { out += d; });
  p.stderr.on('data', (d) => { out += d; });
  const output = () => out;
  await waitFor('http://127.0.0.1:' + port + '/api/mib/stats', 60000, p, output);
  const stop = () => new Promise((resolve) => {
    if (p.exitCode != null) return resolve();
    p.once('exit', () => resolve());
    p.stdin.end();
    setTimeout(() => { if (p.exitCode == null) p.kill(); }, 10000).unref();
  });
  return { port, stop, output, proc: p };
}

/** One request to a server: { status, body } (text when not JSON). */
function ask(port, req) {
  return new Promise((resolve, reject) => {
    const data = req.body !== undefined ? JSON.stringify(req.body) : null;
    const headers = Object.assign({}, data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {}, req.headers || {});
    const r = http.request({ host: '127.0.0.1', port, method: req.method, path: req.url, headers, timeout: req.timeoutMs || 300000 }, (res) => {
      let text = '';
      res.setEncoding('utf8');
      res.on('data', (d) => { text += d; });
      res.on('end', () => {
        let body;
        try { body = JSON.parse(text); } catch (e) { body = text; }
        resolve({ status: res.statusCode, body });
      });
    });
    r.on('timeout', () => r.destroy(new Error('no answer from port ' + port + ' to ' + req.method + ' ' + req.url + ' in ' + Math.round((req.timeoutMs || 300000) / 1000) + ' s')));
    r.on('error', reject);
    if (data) r.write(data);
    r.end();
  });
}

/** Wait for a server's first snapshot of a switch (its collector's first full read). */
async function waitForSnapshot(port, host, ms) {
  const end = Date.now() + (ms || 120000);
  for (;;) {
    const r = await ask(port, { method: 'GET', url: '/api/collector/snapshot?host=' + encodeURIComponent(host) });
    if (r.status === 200 && r.body && r.body.data) return r.body;
    if (Date.now() > end) throw new Error('no snapshot of ' + host + ' on port ' + port + ': ' + r.status + ' ' + JSON.stringify(r.body).slice(0, 200));
    await new Promise((res) => setTimeout(res, 500));
  }
}

module.exports = { ROOT, buildServer, installFolder, installProgram, startServer, ask, waitForSnapshot };
