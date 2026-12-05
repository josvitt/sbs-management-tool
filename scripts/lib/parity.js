'use strict';

/**
 * The parity cases (test/parity/README.md): a request to the app with a
 * recorded switch behind it, and the answer it must give. Shared by the
 * script that writes them (scripts/parity-record.js) and the test that
 * replays them (test/parity.test.js).
 */

const fs = require('fs');
const path = require('path');
const { spawn } = require('child_process');

const ROOT = path.join(__dirname, '..', '..');
const DIR = path.join(ROOT, 'test', 'parity');
// A secret in a request is stored as <redacted>; the recorded switch is sent
// this lab password in its place (as test/api-contract.test.js does).
const REDACTED = '<redacted>';
const LAB_SECRET = 'Contract-Test-Pass-7q';

function unredact(v) {
  if (v === REDACTED) return LAB_SECRET;
  if (Array.isArray(v)) return v.map(unredact);
  if (!v || typeof v !== 'object') return v;
  return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, unredact(x)]));
}

/** Every case file, as { file, case }. */
function loadCases() {
  const out = [];
  if (!fs.existsSync(DIR)) return out;
  for (const rec of fs.readdirSync(DIR).filter((d) => fs.statSync(path.join(DIR, d)).isDirectory()).sort()) {
    for (const f of fs.readdirSync(path.join(DIR, rec)).filter((x) => x.endsWith('.json')).sort()) {
      out.push({ file: path.join(rec, f), case: JSON.parse(fs.readFileSync(path.join(DIR, rec, f), 'utf8')) });
    }
  }
  return out;
}

async function waitFor(url, ms) {
  const end = Date.now() + ms;
  for (;;) {
    try { const r = await fetch(url); if (r.ok) return; } catch (e) { /* not up yet */ }
    if (Date.now() > end) throw new Error('the app did not answer ' + url);
    await new Promise((r) => setTimeout(r, 200));
  }
}

/**
 * The app answering from a recording, as the browser tests run it
 * (test/e2e/support/serve.js), with the switch behind it on real SNMP
 * (scripts/snmp-agent.js) unless { inProcess: true }.
 */
async function startApp(recording, port, opts) {
  const o = opts || {};
  const children = [];
  const env = Object.assign({}, process.env, { E2E_PORT: String(port), E2E_CONTROL_PORT: String(port + 1),
    SYSLOG_PORT: String(port + 40), TRAP_PORT: String(port + 41), TFTP_PORT: String(port + 42) });
  let out = '';
  const keep = (c) => { c.stdout.on('data', (d) => { out += d; }); c.stderr.on('data', (d) => { out += d; }); children.push(c); };
  if (!o.inProcess) {
    env.SBS_SNMP_AGENT = String(port + 50);
    keep(spawn(process.execPath, [path.join(ROOT, 'scripts', 'snmp-agent.js'), recording, '--port', String(port + 50)], { stdio: ['ignore', 'pipe', 'pipe'] }));
  }
  keep(spawn(process.execPath, [path.join(ROOT, 'test', 'e2e', 'support', 'serve.js'), recording], { env, stdio: ['ignore', 'pipe', 'pipe'] }));
  const stop = () => { for (const c of children) c.kill('SIGTERM'); };
  try { await waitFor('http://127.0.0.1:' + port + '/api/state', 60000); } catch (e) { stop(); throw new Error(e.message + '\n' + out); }
  return { port, control: port + 1, stop, output: () => out };
}

const send = (port, method, url, body) => fetch('http://127.0.0.1:' + port + url, {
  method, headers: body ? { 'Content-Type': 'application/json' } : {},
  body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(30000)
});

/** One case's request, after its setup, from the recording as recorded: { status, body }. */
async function runCase(app, c) {
  const setup = c.setup || {};
  await fetch('http://127.0.0.1:' + app.control + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: setup.varbinds || [] }) });
  const body = c.request.body ? unredact(c.request.body) : null;
  const problems = [];
  for (const b of setup.before || []) {
    const r = await send(app.port, b.method, b.url, unredact(b.body));
    const answer = await r.json().catch(() => ({}));
    if (!r.ok) problems.push('its setup ' + b.url + ' answered ' + r.status + ' ' + (answer.error || ''));
    for (const [to, from] of Object.entries(b.capture || {})) body[to] = answer[from];
  }
  const r = await send(app.port, c.request.method, c.request.url, body);
  const text = await r.text();
  let json;
  try { json = JSON.parse(text); } catch (e) { json = text; }
  return { status: r.status, body: json, problems };
}

/** A JSON pointer with * for any key or index matches path (an array of keys). */
function matches(pointer, at) {
  const parts = pointer.split('/').slice(1).map((p) => p.replace(/~1/g, '/').replace(/~0/g, '~'));
  return parts.length === at.length && parts.every((p, i) => p === '*' || p === String(at[i]));
}
const pointer = (at) => '/' + at.map((k) => String(k).replace(/~/g, '~0').replace(/\//g, '~1')).join('/');

/** Every place a and b differ, as JSON pointers, skipping what `ignore` names. */
function differences(a, b, ignore, at, out) {
  at = at || [];
  out = out || [];
  if ((ignore || []).some((p) => matches(p, at))) return out;
  if (Array.isArray(a) && Array.isArray(b)) {
    if (a.length !== b.length) out.push(pointer(at) + ' (length ' + a.length + ' != ' + b.length + ')');
    for (let i = 0; i < Math.min(a.length, b.length); i++) differences(a[i], b[i], ignore, at.concat(i), out);
  } else if (a && b && typeof a === 'object' && typeof b === 'object' && !Array.isArray(a) && !Array.isArray(b)) {
    for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) {
      if (!(k in a) || !(k in b)) {
        if (!(ignore || []).some((p) => matches(p, at.concat(k)))) out.push(pointer(at.concat(k)) + (k in a ? ' (missing)' : ' (added)'));
      } else differences(a[k], b[k], ignore, at.concat(k), out);
    }
  } else if (JSON.stringify(a) !== JSON.stringify(b)) {
    out.push(pointer(at));
  }
  return out;
}

module.exports = { DIR, loadCases, startApp, runCase, differences, matches, unredact, REDACTED };
