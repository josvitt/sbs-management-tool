'use strict';

/**
 * The app for the browser tests with the Go server alone (no Node server
 * behind it): the Go server built from go/ (or SBS_GO_SERVER), run from a
 * copy of the app folder, answering SNMP from the recorded switch as a real
 * agent (scripts/snmp-agent.js).
 *
 *   node test/e2e/support/serve-go.js [recording]     (default: switch-253)
 *
 * With SBS_API_SAMPLES naming a file, every JSON answer under /api/ is kept
 * there for the API contract (scripts/api-contract.js check), as
 * test/support/api-samples.js describes: the Go server then listens on the
 * app's port + 30, behind a small recording proxy on the app's port.
 *
 * The control port (E2E_CONTROL_PORT, the app's port + 1) takes POST /reset:
 * the recording back (with any varbinds on top), the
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
const SAMPLES = process.env.SBS_API_SAMPLES || '';
const GO_PORT = SAMPLES ? PORT + 30 : PORT;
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
agent.on('exit', (code) => { if (!cleaning) { console.error('The SNMP agent exited (' + code + ')'); cleanUp(1); } });
// The agent is up once its control port answers; a reset waits for it, so
// the first request never meets a closed SNMP port while the agent loads.
const agentReady = (async () => {
  const end = Date.now() + 60000;
  for (;;) {
    try { await fetch('http://127.0.0.1:' + (AGENT_PORT + 1) + '/ready'); return; } catch (e) { /* not up yet */ }
    if (Date.now() > end) throw new Error('the SNMP agent did not start on ' + AGENT_PORT);
    await new Promise((r) => setTimeout(r, 100));
  }
})();
const go = spawn(bin, ['-app', dir], {
  cwd: dir,
  stdio: ['pipe', 'inherit', 'inherit'],
  env: Object.assign({}, process.env, {
    PORT: String(GO_PORT), SBS_LAUNCHED: '1',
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

const api = (method, p, body) => fetch('http://127.0.0.1:' + GO_PORT + p, {
  method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined
}).then((r) => r.json());

const target = { host: HOST, port: 161, version: '2c', community: COMMUNITY };
// The Go server's test hooks (SBS_TEST_TOKEN).
async function hook(step) {
  const r = await fetch('http://127.0.0.1:' + GO_PORT + '/internal/test/' + step, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-SBS-Internal': TOKEN }, body: JSON.stringify({ host: HOST })
  });
  if (!r.ok) throw new Error('the Go server did not take ' + step + ': ' + r.status);
}

async function reset(varbinds) {
  await agentReady;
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

// ---- the recording proxy (SBS_API_SAMPLES) ----
if (SAMPLES) {
  const net = require('net');
  const { scrub } = require(path.join(SRC, 'test', 'support', 'api-samples'));
  // The route an URL answered on, as the contract names it in the samples
  // (/api/layout/:host), from api/openapi.json's paths.
  const spec = JSON.parse(fs.readFileSync(path.join(SRC, 'api', 'openapi.json'), 'utf8'));
  const routes = [];
  for (const [p, ops] of Object.entries(spec.paths)) {
    const re = new RegExp('^' + p.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{[^}]+\}/g, '[^/]+') + '$');
    for (const m of Object.keys(ops)) routes.push({ method: m.toUpperCase(), re, route: p.replace(/\{([^}]+)\}/g, ':$1'), fixed: !p.includes('{') });
  }
  // A fixed path wins over a pattern (/api/x/status over /api/x/{id}).
  routes.sort((a, b) => Number(b.fixed) - Number(a.fixed));
  const routeOf = (method, pathname) => (routes.find((r) => r.method === method && r.re.test(pathname)) || {}).route || null;

  const proxy = http.createServer((rq, rs) => {
    const chunks = [];
    rq.on('data', (c) => chunks.push(c));
    rq.on('end', () => {
      const reqBody = Buffer.concat(chunks);
      const headers = Object.assign({}, rq.headers);
      delete headers['accept-encoding']; // the answer is read here
      const up = http.request({ host: '127.0.0.1', port: GO_PORT, method: rq.method, path: rq.url, headers }, (ur) => {
        const type = String(ur.headers['content-type'] || '');
        const pathname = rq.url.split('?')[0];
        if (!type.startsWith('application/json') || !pathname.startsWith('/api/')) {
          rs.writeHead(ur.statusCode, ur.headers);
          ur.pipe(rs);
          return;
        }
        const out = [];
        ur.on('data', (c) => out.push(c));
        ur.on('end', () => {
          const raw = Buffer.concat(out);
          try {
            const route = routeOf(rq.method, pathname);
            if (route) {
              let request;
              try { const b = JSON.parse(reqBody.toString('utf8')); if (b && typeof b === 'object' && Object.keys(b).length) request = scrub(b); } catch (e) { /* no JSON body */ }
              fs.appendFileSync(SAMPLES, JSON.stringify({ method: rq.method, route, url: rq.url, request, status: ur.statusCode, body: JSON.parse(raw.toString('utf8')) }) + '\n');
            }
          } catch (e) { /* a sample is never worth failing the request */ }
          rs.writeHead(ur.statusCode, ur.headers);
          rs.end(raw);
        });
      });
      up.on('error', () => { rs.statusCode = 502; rs.end(); });
      up.end(reqBody);
    });
  });
  // The terminals' WebSocket passes straight through.
  proxy.on('upgrade', (rq, sock, head) => {
    const up = net.connect(GO_PORT, '127.0.0.1', () => {
      up.write(rq.method + ' ' + rq.url + ' HTTP/1.1\r\n' + Object.entries(rq.headers).map(([k, v]) => k + ': ' + v).join('\r\n') + '\r\n\r\n');
      if (head && head.length) up.write(head);
      sock.pipe(up).pipe(sock);
    });
    up.on('error', () => sock.destroy());
    sock.on('error', () => up.destroy());
  });
  proxy.listen(PORT, '127.0.0.1');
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
