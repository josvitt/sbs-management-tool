'use strict';

/**
 * The app for the browser tests with the Go server alone (no Node server
 * behind it): the Go server built from go/ (or SBS_GO_SERVER), run from a
 * copy of the app folder, answering SNMP from the recorded switch as a real
 * agent (scripts/snmp-agent.js), as serve.js does for the Node server.
 *
 *   node test/e2e/support/serve-go.js [recording]     (default: switch-253)
 *
 * The control port (E2E_CONTROL_PORT, the app's port + 1) takes POST /reset
 * as serve.js does: the recording back (with any varbinds on top), the
 * Health checks back to the usual ones, the switch saved again and read
 * afresh.
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const http = require('http');
const crypto = require('crypto');
const { spawn, execFileSync } = require('child_process');

const SRC = path.join(__dirname, '..', '..', '..');
const NAME = process.argv[2] || 'switch-253';
const PORT = Number(process.env.E2E_PORT) || 3917;
const CONTROL_PORT = Number(process.env.E2E_CONTROL_PORT) || PORT + 1;
const AGENT_PORT = Number(process.env.SBS_SNMP_AGENT) || PORT + 20;
const HOST = '192.0.2.10';
const COMMUNITY = 'public';
const TOKEN = crypto.randomBytes(24).toString('hex');

const SKIP = new Set(['.git', 'node_modules', 'logs', 'config-history', 'updates', 'test-results', 'playwright-report',
  'state.enc', '.state-key', 'history.json', 'layouts.json', 'checks.json', 'known-hosts.json', 'go', 'dist']);

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-e2e-go-'));
fs.cpSync(SRC, dir, { recursive: true, filter: (src) => !SKIP.has(path.basename(src)) || src === SRC });

let bin = process.env.SBS_GO_SERVER;
if (!bin) {
  bin = path.join(dir, 'sbs-server' + (process.platform === 'win32' ? '.exe' : ''));
  execFileSync('go', ['build', '-o', bin, './cmd/sbs-server'], { cwd: path.join(SRC, 'go'), stdio: 'inherit' });
}

const children = [];
const agent = spawn(process.execPath, [path.join(SRC, 'scripts', 'snmp-agent.js'), NAME, '--port', String(AGENT_PORT)], { stdio: ['ignore', 'inherit', 'inherit'] });
children.push(agent);
const go = spawn(bin, ['-app', dir], {
  cwd: dir,
  stdio: ['pipe', 'inherit', 'inherit'],
  env: Object.assign({}, process.env, {
    PORT: String(PORT), SBS_LAUNCHED: '1',
    SYSLOG_PORT: process.env.SYSLOG_PORT || String(PORT + 10),
    TRAP_PORT: process.env.TRAP_PORT || String(PORT + 11),
    TFTP_PORT: process.env.TFTP_PORT || String(PORT + 12),
    SBS_SNMP_REDIRECT: HOST + '=127.0.0.1:' + AGENT_PORT,
    SBS_TEST_TOKEN: TOKEN,
    SNMP_MAX_RPS: '100000', WRITE_QUIET_MS: '200', COLLECT_INITIAL_DELAY_MS: '200'
  })
});
children.push(go);
go.on('exit', (code) => { console.error('The Go server exited (' + code + ')'); cleanUp(1); });

const api = (method, p, body) => fetch('http://127.0.0.1:' + PORT + p, {
  method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined
}).then((r) => r.json());

const target = { host: HOST, port: 161, version: '2c', community: COMMUNITY };
// The Go server's test hooks (SBS_TEST_TOKEN).
async function hook(step) {
  const r = await fetch('http://127.0.0.1:' + PORT + '/internal/test/' + step, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-SBS-Internal': TOKEN }, body: JSON.stringify({ host: HOST })
  });
  if (!r.ok) throw new Error('the Go server did not take ' + step + ': ' + r.status);
}

async function reset(varbinds) {
  // A save the last test left running finishes first, so it does not land
  // on the switch after the reset.
  await hook('settle');
  const r = await fetch('http://127.0.0.1:' + (AGENT_PORT + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: varbinds || [] }) });
  if (!r.ok) throw new Error('the SNMP agent did not reset: ' + r.status);
  // The Health checks back to the usual ones.
  fs.rmSync(path.join(dir, 'checks.json'), { force: true });
  await api('PUT', '/api/state', { switches: [{ host: HOST, target, interval: 300 }], activeId: null });
  // The settings tables read afresh, as serve.js asks of collector.js.
  await hook('flag-settings');
  await api('POST', '/api/collect/now', { target });
}

http.createServer((rq, rs) => {
  if (rq.method !== 'POST' || rq.url !== '/reset') { rs.statusCode = 404; return rs.end(); }
  let body = '';
  rq.on('data', (c) => { body += c; });
  rq.on('end', () => reset((body ? JSON.parse(body) : {}).varbinds).then(() => rs.end('{"reset":true}'), (e) => { rs.statusCode = 500; rs.end(JSON.stringify({ error: e.message })); }));
}).listen(CONTROL_PORT, '127.0.0.1', () => {
  console.log('Browser-test app (Go) on ' + PORT + ', answering from ' + NAME + '; reset on ' + CONTROL_PORT + '. Copy: ' + dir);
});

let cleaning = false;
function cleanUp(code) {
  if (cleaning) return;
  cleaning = true;
  try { go.stdin.end(); } catch (e) { /* gone */ }
  setTimeout(() => {
    for (const c of children) { try { c.kill(); } catch (e) { /* gone */ } }
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* the temp folder is cleared anyway */ }
    process.exit(code || 0);
  }, 1500);
}
process.on('SIGINT', () => cleanUp(0));
process.on('SIGTERM', () => cleanUp(0));
