'use strict';

/**
 * Collects samples of real API answers for the contract (api/openapi.json):
 * the browser tests' clicks, plus a sweep of every route that only reads,
 * each against the real server answering from a recorded switch
 * (test/e2e/support/serve-go.js, which runs a copy of the app in a temp folder,
 * so nothing here touches this checkout or a real switch).
 *
 *   npm run api:samples            -> api-samples.jsonl (git-ignored)
 *   npm run api:draft              -> redraft api/openapi.json from it
 *
 * The sweep sends each GET as is and each POST that does not write to the
 * switch with the recorded switch as its target. It leaves out the routes
 * that reach beyond the recording (the updater asks GitHub) and the streams.
 */

const fs = require('fs');
const path = require('path');
const { spawn, execFileSync } = require('child_process');
const contract = require('./api-contract');

const ROOT = path.join(__dirname, '..');
const OUT = path.resolve(process.argv[2] || path.join(ROOT, 'api-samples.jsonl'));
const PORT = 3990;
const HOST = '192.0.2.10';
const SKIP = /^\/api\/update\/(check|install|rollback)$|\/stream$/;

// Extra fields a read needs to say something useful.
const BODY = {
  '/api/snmp/walk': { oid: '1.3.6.1.2.1.1' },
  '/api/snmp/get': { oids: ['1.3.6.1.2.1.1.5.0', '1.3.6.1.2.1.1.3.0'] },
  '/api/monitor/history/samples': { index: 1 },
  '/api/ports/errors': { ifIndex: 1 },
  '/api/history': { host: HOST },
  '/api/traps/messages': { host: HOST },
  '/api/syslog/messages': { host: HOST },
  '/api/state': { switches: [{ host: HOST, target: { host: HOST }, interval: 300 }], activeId: null }
};
// The query a GET needs.
const QUERY = {
  '/api/config/history': '?host=' + HOST,
  '/api/history': '?host=' + HOST,
  '/api/collector/snapshot': '?host=' + HOST,
  '/api/events': '?host=' + HOST
};

async function waitFor(url, ms) {
  const end = Date.now() + ms;
  for (;;) {
    try { const r = await fetch(url); if (r.ok) return; } catch (e) { /* not up yet */ }
    if (Date.now() > end) throw new Error('the app did not answer ' + url);
    await new Promise((r) => setTimeout(r, 200));
  }
}

const EXAMPLES = path.join(ROOT, 'api', 'examples.json');
const send = (method, url, body) => fetch('http://127.0.0.1:' + PORT + url, {
  method, headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(Object.assign({ target: { host: HOST } }, body || {})), signal: AbortSignal.timeout(30000)
});

/**
 * Every example in api/examples.json that has a body (the writes no browser
 * test makes), each from the recording as recorded: its varbinds put on top,
 * its `before` requests made, then the request itself. A `before` route's
 * body is its own example's, or a browser test's sample of it.
 */
async function writeSweep(out) {
  const examples = JSON.parse(fs.readFileSync(EXAMPLES, 'utf8'));
  const sampled = (key) => {
    const [method, route] = key.split(' ');
    for (const line of fs.readFileSync(out, 'utf8').split('\n')) {
      if (!line) continue;
      const x = JSON.parse(line);
      if (x.method === method && x.route === route && x.status < 300) {
        const body = Object.assign({}, x.request || {});
        delete body.target;
        return body;
      }
    }
    return null;
  };
  const LAB = 'Contract-Test-Pass-7q';
  const unredact = (v) => JSON.parse(JSON.stringify(v).replace(/"<redacted>"/g, JSON.stringify(LAB)));
  console.log('Sending the example writes...');
  for (const [key, ex] of Object.entries(examples)) {
    if (key.startsWith('_') || !ex.body) continue;
    const [method, route] = key.split(' ');
    await fetch('http://127.0.0.1:' + (PORT + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: ex.varbinds || [] }) });
    const body = Object.assign({}, ex.body);
    try {
      for (const b of ex.before || []) {
        const own = examples[b.route];
        const pre = own && own.body ? own.body : sampled(b.route);
        const [bm, br] = b.route.split(' ');
        const r = await send(bm, (own && own.url) || br, unredact(pre || {}));
        const answer = await r.json().catch(() => ({}));
        if (!r.ok) console.log('    setup ' + b.route + ' answered ' + r.status + ' ' + (answer.error || ''));
        for (const [to, from] of Object.entries(b.capture || {})) body[to] = answer[from];
      }
      const r = await send(method, ex.url || route, unredact(body));
      const answer = await r.json().catch(() => ({}));
      console.log(r.status + ' ' + key + (r.ok ? '' : ': ' + (answer.error || answer.warning || '')));
    } catch (e) {
      console.log('--- ' + key + ': ' + e.message);
    }
  }
}

async function main() {
  fs.rmSync(OUT, { force: true });
  if (!process.argv.includes('--no-browser')) {
    console.log('Browser tests, keeping every answer...');
    execFileSync(process.execPath, [require.resolve('@playwright/test/cli'), 'test', '--trace', 'off', '--reporter', 'dot'], {
      cwd: ROOT, stdio: 'inherit', env: Object.assign({}, process.env, { SBS_API_SAMPLES: OUT })
    });
  }
  console.log('Sweeping the routes that only read...');
  const app = spawn(process.execPath, [path.join(ROOT, 'test', 'e2e', 'support', 'serve-go.js')], {
    env: Object.assign({}, process.env, { E2E_PORT: String(PORT), E2E_CONTROL_PORT: String(PORT + 1), SBS_API_SAMPLES: OUT, SBS_GO_SERVER: contract.goServer(),
      SYSLOG_PORT: String(PORT + 40), TRAP_PORT: String(PORT + 41), TFTP_PORT: String(PORT + 42) }),
    stdio: 'ignore'
  });
  try {
    await waitFor('http://127.0.0.1:' + PORT + '/api/state', 60000);
    await fetch('http://127.0.0.1:' + (PORT + 1) + '/reset', { method: 'POST', body: '{}' });
    // The contract says which routes write to the switch (x-writes-switch).
    const spec = JSON.parse(fs.readFileSync(contract.SPEC, 'utf8'));
    const writes = (r) => { const op = (spec.paths[r.path] || {})[r.method.toLowerCase()]; return !op || op['x-writes-switch']; };
    const routes = contract.routesInChild()
      .filter((r) => !writes(r) && !SKIP.test(r.path) && !r.path.includes('{'))
      // Puts and deletes last: they change what the reads before them read.
      .sort((a, b) => ['PUT', 'DELETE'].indexOf(a.method) - ['PUT', 'DELETE'].indexOf(b.method));
    for (const r of routes) {
      const body = r.method === 'GET' || r.method === 'DELETE' ? undefined
        : JSON.stringify(Object.assign({ target: { host: HOST } }, BODY[r.path] || {}));
      const query = r.method === 'GET' ? QUERY[r.path] || '' : '';
      try {
        const res = await fetch('http://127.0.0.1:' + PORT + r.path + query, {
          method: r.method, headers: body ? { 'Content-Type': 'application/json' } : {}, body, signal: AbortSignal.timeout(30000)
        });
        console.log(res.status + ' ' + r.method + ' ' + r.path);
        await res.arrayBuffer();
      } catch (e) {
        console.log('--- ' + r.method + ' ' + r.path + ': ' + e.message);
      }
    }
    await writeSweep(OUT);
  } finally {
    app.kill('SIGTERM');
  }
  console.log('Samples in ' + path.relative(ROOT, OUT));
}

main().catch((e) => { console.error(e); process.exit(1); });
