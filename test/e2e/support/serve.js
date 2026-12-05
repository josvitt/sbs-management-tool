'use strict';

/**
 * The app for the browser tests: the real server, answering SNMP from a
 * recorded switch (test/fixtures/live) that takes writes, with one switch
 * already saved. Playwright starts it (playwright.config.js webServer).
 *
 *   node test/e2e/support/serve.js [recording]     (default: switch-253)
 *
 * The app keeps its saved switches, history and logs next to its own files
 * (vault.js, history.js, logger.js), so it runs from a copy of the app
 * folder in the system temp folder; this checkout is never written to.
 *
 * A second port (E2E_CONTROL_PORT, the app's port + 1) takes
 * POST /reset: the recording back as recorded, the switch saved again and
 * read afresh, and the Health checks back to the usual ones. Every test
 * starts with it (fixtures.js), so no test depends on what another wrote.
 * Its body may carry { varbinds: [[oid, type, value], ...] }, values the
 * switch holds on top of the recording (a setting it was recorded without).
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const http = require('http');

const SRC = path.join(__dirname, '..', '..', '..');
const NAME = process.argv[2] || 'switch-253';
const PORT = Number(process.env.E2E_PORT) || 3917;
const CONTROL_PORT = Number(process.env.E2E_CONTROL_PORT) || PORT + 1;
// A documentation address (RFC 5737): it names the recorded switch only.
const HOST = '192.0.2.10';
const COMMUNITY = 'public';

// What a copy leaves out: what is not the app, and what the app writes.
const SKIP = new Set(['.git', 'node_modules', 'logs', 'config-history', 'updates', 'test-results', 'playwright-report',
  'state.enc', '.state-key', 'history.json', 'layouts.json', 'checks.json', 'known-hosts.json']);

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-e2e-'));
fs.cpSync(SRC, dir, { recursive: true, filter: (src) => !SKIP.has(path.basename(src)) || src === SRC });
fs.symlinkSync(path.join(SRC, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
process.chdir(dir);

Object.assign(process.env, {
  PORT: String(PORT),
  // Ports of its own for the receivers, so a running copy of the app is no obstacle.
  SYSLOG_PORT: process.env.SYSLOG_PORT || String(PORT + 10),
  TRAP_PORT: process.env.TRAP_PORT || String(PORT + 11),
  TFTP_PORT: process.env.TFTP_PORT || String(PORT + 12),
  SNMP_MAX_RPS: '100000',
  // A write holds the switch's next full read for 15 s on a real switch
  // (SERVER-STANDARD 3d); the recording needs no quiet time.
  WRITE_QUIET_MS: '200',
  COLLECT_INITIAL_DELAY_MS: '200'
});

const req = (m) => require(path.join(dir, m));
const { setSessionFactory } = req('snmp-core');
const { recordedSwitch } = req('scripts/lib/recorded-switch');

// The recorded switch: in this process, or (SBS_SNMP_AGENT=port) over real
// SNMP from scripts/snmp-agent.js, which a server in another language uses.
const sw = recordedSwitch(NAME);
const AGENT_PORT = Number(process.env.SBS_SNMP_AGENT) || 0;
if (AGENT_PORT) {
  const snmp = require('net-snmp');
  setSessionFactory((t) => snmp.createSession('127.0.0.1', t.community || COMMUNITY,
    { port: AGENT_PORT, version: snmp.Version2c, timeout: 5000, retries: 1 }));
} else {
  setSessionFactory(() => sw.agent.session());
}

// Every /api answer, kept for the API contract check (api/openapi.json).
if (process.env.SBS_API_SAMPLES) req('web').use(require(path.join(SRC, 'test', 'support', 'api-samples'))(process.env.SBS_API_SAMPLES));
req('node-server');
const collector = req('collector');
const checks = req('checks');

const api = (method, p, body) => fetch('http://127.0.0.1:' + PORT + p, {
  method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined
}).then((r) => r.json());

const target = { host: HOST, port: 161, version: '2c', community: COMMUNITY };
async function reset(varbinds) {
  if (AGENT_PORT) {
    const r = await fetch('http://127.0.0.1:' + (AGENT_PORT + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: varbinds || [] }) });
    if (!r.ok) throw new Error('the SNMP agent did not reset: ' + r.status);
  } else {
    sw.reset(varbinds);
  }
  checks.update({}, true);
  await api('PUT', '/api/state', { switches: [{ host: HOST, target, interval: 300 }], activeId: null });
  collector.flagSettingsChange(HOST);
  await collector.nudge(target);
}

http.createServer((rq, rs) => {
  if (rq.method !== 'POST' || rq.url !== '/reset') { rs.statusCode = 404; return rs.end(); }
  let body = '';
  rq.on('data', (c) => { body += c; });
  rq.on('end', () => reset((body ? JSON.parse(body) : {}).varbinds).then(() => rs.end('{"reset":true}'), (e) => { rs.statusCode = 500; rs.end(JSON.stringify({ error: e.message })); }));
}).listen(CONTROL_PORT, '127.0.0.1', () => {
  console.log('Browser-test app on ' + PORT + ', answering from ' + NAME + '; reset on ' + CONTROL_PORT + '. Copy: ' + dir);
});

function cleanUp() {
  try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* the temp folder is cleared anyway */ }
  process.exit(0);
}
process.on('SIGINT', cleanUp);
process.on('SIGTERM', cleanUp);
