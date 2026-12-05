'use strict';

/**
 * Starts the server program the launcher would start in this install folder
 * (launcher.js program), on a free port and with receivers on free ports,
 * checks that it answers, and stops it the launcher's way (its stdin
 * closes). scripts/check-bundle.js runs it in an unpacked release bundle on
 * Linux and on Windows.
 *
 * With the Go server in front it also checks that Go started node-server.js
 * behind itself: the page and /api/state come from Node through Go, and the
 * routes between the two refuse a caller without the token.
 *
 *   node scripts/start-check.js      (prints "start-check ok: <program>")
 */

const net = require('net');
const path = require('path');
const http = require('http');
const { spawn } = require('child_process');

const ROOT = path.join(__dirname, '..');
const prog = require(path.join(ROOT, 'launcher')).program(ROOT);

function fail(msg, out) {
  console.error('start-check failed: ' + msg + (out ? '\n' + out.split('\n').slice(-25).join('\n') : ''));
  process.exit(1);
}

function freePort() {
  return new Promise((resolve, reject) => {
    const s = net.createServer();
    s.on('error', reject);
    s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}

function get(port, p, method) {
  return new Promise((resolve) => {
    const req = http.request({ host: '127.0.0.1', port, path: p, method: method || 'GET', timeout: 5000,
      headers: method === 'POST' ? { 'Content-Type': 'application/json', 'Content-Length': 2 } : {} }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (d) => { body += d; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
    });
    req.on('timeout', () => req.destroy());
    req.on('error', () => resolve(null));
    req.end(method === 'POST' ? '{}' : undefined);
  });
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  const [port, syslog, traps, tftp] = [await freePort(), await freePort(), await freePort(), await freePort()];
  let out = '';
  const child = spawn(prog.command, prog.args, {
    cwd: ROOT, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true,
    env: Object.assign({}, process.env, prog.env || {}, {
      PORT: String(port), SBS_LAUNCHED: '1', SYSLOG_PORT: String(syslog), TRAP_PORT: String(traps), TFTP_PORT: String(tftp),
      // Nothing saved, nothing to read: keep the collector from starting a read.
      COLLECT_INITIAL_DELAY_MS: '3600000'
    })
  });
  child.stdout.on('data', (d) => { out += d; });
  child.stderr.on('data', (d) => { out += d; });
  const exited = new Promise((resolve) => child.on('exit', (code) => resolve(code)));
  const killer = setTimeout(() => { child.kill(); fail('the server did not answer in 60 s', out); }, 60000);

  // The page, from Node (behind Go, or alone).
  let page = null;
  for (;;) {
    page = await get(port, '/');
    if (page && page.status === 200) break;
    if (child.exitCode != null) fail(prog.name + ' exited (' + child.exitCode + ') before it answered', out);
    await sleep(300);
  }
  if (!/<html/i.test(page.body)) fail('the page is not HTML', out);
  const state = await get(port, '/api/state');
  if (!state || state.status !== 200) fail('/api/state answered ' + (state && state.status), out);
  if (prog.check) {
    const stats = await get(port, '/api/mib/stats');
    if (!stats || stats.status !== 200) fail('/api/mib/stats answered ' + (stats && stats.status), out);
    const internal = await get(port, '/internal/collector/reload', 'POST');
    if (!internal || internal.status !== 404) fail('/internal/collector/reload without the token answered ' + (internal && internal.status), out);
    if (!/Node server started behind the Go server/.test(out)) fail('the Go server did not say it started Node', out);
  }
  clearTimeout(killer);

  // Stop it the launcher's way.
  child.stdin.end();
  const stopTimer = setTimeout(() => { child.kill(); fail(prog.name + ' did not stop within 15 s of its stdin closing', out); }, 15000);
  const code = await exited;
  clearTimeout(stopTimer);
  if (code !== 0) fail(prog.name + ' stopped with code ' + code, out);
  // Node behind must be gone too: nothing answers on the port.
  await sleep(500);
  if (await get(port, '/')) fail('something still answers on the port after the stop', out);
  const behind = /Node server started behind the Go server on 127\.0\.0\.1:(\d+)/.exec(out);
  if (behind && await get(Number(behind[1]), '/')) fail('the Node server behind still answers after the stop', out);
  console.log('start-check ok: ' + prog.name);
})().catch((e) => fail(e.message));
