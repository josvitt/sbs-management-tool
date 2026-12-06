'use strict';
// The HTTP API contract (api/openapi.json, api/README.md):
// - it names every route the app serves, and no route the app does not;
// - it is a well-formed OpenAPI 3.1 file whose schemas compile;
// - every example request it holds, replayed against the real server
//   answering from a recorded switch (test/e2e/support/serve-go.js), gets an
//   answer that fits the contract.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const { spawn } = require('child_process');
const contract = require('../scripts/api-contract');

const spec = JSON.parse(fs.readFileSync(contract.SPEC, 'utf8'));
const ops = [];
for (const [p, byMethod] of Object.entries(spec.paths)) {
  for (const [m, op] of Object.entries(byMethod)) ops.push({ method: m.toUpperCase(), path: p, op });
}

test('the contract names every route the app serves, and nothing else', () => {
  const routes = contract.routesInChild().map((r) => r.method + ' ' + contract.openApiPath(r.path)).sort();
  const listed = ops.map((o) => o.method + ' ' + o.path).sort();
  const missing = routes.filter((r) => !listed.includes(r));
  const extra = listed.filter((r) => !routes.includes(r));
  assert.deepEqual(missing, [], 'routes with no entry in api/openapi.json (run: npm run api:draft)');
  assert.deepEqual(extra, [], 'entries in api/openapi.json for routes the app no longer has');
});

test('the contract is OpenAPI 3.1 and every schema in it compiles', () => {
  assert.equal(spec.openapi, '3.1.0');
  assert.ok(spec.info && spec.info.title && spec.info.version);
  const validate = contract.validatorFor(spec);
  for (const { method, path: p, op } of ops) {
    assert.ok(op.operationId, method + ' ' + p + ' has an operationId');
    assert.ok(op.responses && op.responses['200'] && op.responses.default, method + ' ' + p + ' lists its answers');
    assert.equal(typeof op['x-verified'], 'boolean');
    assert.equal(op['x-verified'], !!op.responses['200'].content, method + ' ' + p + ': x-verified says whether the answer is described');
    // Compiling happens on first use: a refusal compiles the Error schema,
    // an empty object the answer's own (it may fail it; it must compile).
    validate(method, p.replace(/\{([^}]+)\}/g, ':$1'), 500, { error: 'x' });
    if (op['x-verified']) validate(method, p.replace(/\{([^}]+)\}/g, ':$1'), 200, {});
  }
});

test('the drafted schemas accept what they were drafted from and refuse a changed type', () => {
  const a = { n: 1, s: 'x', list: [{ id: 1 }, { id: 2, extra: true }], byHost: { '10.0.0.1': { up: true }, '10.0.0.2': { up: false } } };
  const b = { n: 2.5, s: null, list: [], byHost: {} };
  const schema = contract.merge(contract.infer(a), contract.infer(b));
  assert.deepEqual(schema.properties.n, { type: 'number' });
  assert.deepEqual(schema.properties.s, { type: ['null', 'string'] });
  assert.deepEqual(schema.properties.list.items.required, ['id'], 'a key some items lack is not required');
  assert.ok(schema.properties.byHost.additionalProperties, 'an object keyed by address is a map');
  const Ajv2020 = require('ajv/dist/2020');
  const v = new Ajv2020({ strict: false }).compile(schema);
  assert.ok(v(a) && v(b));
  assert.equal(v({ ...a, n: 'one' }), false, 'a retyped field breaks the contract');
  assert.equal(v({ s: 'x', list: [], byHost: {} }), false, 'a missing field breaks the contract');
  assert.ok(v({ ...a, added: 1 }), 'a new field does not');
  // A field only ever seen as null is left open: its first real value
  // (the update status's checkedAt, say) must not break the contract.
  const open = contract.loosenNullOnly(contract.merge(contract.infer({ at: null, list: [{ x: null }] }), contract.infer({ at: null, list: [] })));
  const vo = new Ajv2020({ strict: false }).compile(open);
  assert.ok(vo({ at: '2026-12-04T21:00:00Z', list: [{ x: 3 }] }));
  assert.equal(vo({ list: [] }), false, 'it is still required');
});

// ---- the examples, replayed against the real server ----

// A secret in an example is stored as <redacted> (test/support/api-samples.js);
// the recorded switch is sent a lab password in its place.
const LAB_SECRET = 'Contract-Test-Pass-7q';
const { REDACTED } = require('./support/api-samples');
function unredact(v) {
  if (v === REDACTED) return LAB_SECRET;
  if (Array.isArray(v)) return v.map(unredact);
  if (!v || typeof v !== 'object') return v;
  return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, unredact(x)]));
}

const PORT = 3970 + (process.pid % 20) * 2;

function startApp() {
  const child = spawn(process.execPath, [path.join(__dirname, 'e2e', 'support', 'serve-go.js')], {
    env: Object.assign({}, process.env, { E2E_PORT: String(PORT), E2E_CONTROL_PORT: String(PORT + 1), SBS_GO_SERVER: contract.goServer(),
      SYSLOG_PORT: String(PORT + 40), TRAP_PORT: String(PORT + 41), TFTP_PORT: String(PORT + 42) }),
    stdio: ['ignore', 'pipe', 'pipe']
  });
  let out = '';
  child.stdout.on('data', (d) => { out += d; });
  child.stderr.on('data', (d) => { out += d; });
  return { child, output: () => out };
}

// Stop the app and wait until it has gone, so the next test's app can take
// the same ports (a second app started while the first still holds them
// never answers).
function stopApp(app) {
  if (app.child.exitCode !== null || app.child.signalCode !== null) return Promise.resolve();
  const gone = new Promise((resolve) => app.child.once('exit', resolve));
  app.child.kill('SIGTERM');
  const late = setTimeout(() => { try { app.child.kill('SIGKILL'); } catch (e) { /* gone */ } }, 10000);
  return gone.finally(() => clearTimeout(late));
}

async function waitFor(url, ms) {
  const end = Date.now() + ms;
  for (;;) {
    try { const r = await fetch(url); if (r.ok) return; } catch (e) { /* not up yet */ }
    if (Date.now() > end) throw new Error('the app did not answer ' + url);
    await new Promise((r) => setTimeout(r, 200));
  }
}

test('every example request gets an answer that fits the contract', { timeout: 300000 }, async () => {
  const app = startApp();
  try {
    await waitFor('http://127.0.0.1:' + PORT + '/api/state', 60000);
    const reset = async (varbinds) => {
      const r = await fetch('http://127.0.0.1:' + (PORT + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: varbinds || [] }) });
      if (!r.ok) throw new Error('the test app did not reset: ' + r.status + ' ' + await r.text());
    };
    const send = (method, url, body) => fetch('http://127.0.0.1:' + PORT + url, {
      method, headers: body ? { 'Content-Type': 'application/json' } : {},
      body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(30000)
    });
    await reset();
    const validate = contract.validatorFor(spec);
    const failures = [];
    let replayed = 0;
    for (const { method, path: p, op } of ops) {
      const ex = op['x-example'];
      if (!ex) continue;
      // Its setup: values the switch holds on top of the recording, and
      // requests to make first (capture copies fields of their answer into
      // the example's body: a test id the switch gave, say).
      if (ex.varbinds) await reset(ex.varbinds);
      const body = ex.body ? unredact(ex.body) : null;
      for (const b of ex.before || []) {
        const pre = await send(b.method, b.url, unredact(b.body));
        const answer = await pre.json().catch(() => ({}));
        if (!pre.ok) failures.push(method + ' ' + p + ': its setup ' + b.url + ' answered ' + pre.status + ' ' + (answer.error || ''));
        for (const [to, from] of Object.entries(b.capture || {})) body[to] = answer[from];
      }
      const r = await send(method, ex.url, body);
      const answer = await r.json().catch(() => undefined);
      replayed++;
      const route = p.replace(/\{([^}]+)\}/g, ':$1');
      if (r.status !== ex.status) failures.push(method + ' ' + p + ': answered ' + r.status + ', the example got ' + ex.status + (answer && answer.error ? ' (' + answer.error + ')' : ''));
      else {
        const err = validate(method, route, r.status, answer);
        if (err) failures.push(method + ' ' + p + ': ' + err);
      }
      // A write changes the recorded switch; the next example starts from the recording.
      if (op['x-writes-switch'] || method !== 'GET' || ex.varbinds || ex.before) await reset();
    }
    assert.deepEqual(failures, [], 'answers that do not fit api/openapi.json');
    assert.ok(replayed >= ops.filter((o) => o.op['x-example']).length);
  } catch (e) {
    e.message += '\n--- app output (tail) ---\n' + app.output().split('\n').slice(-20).join('\n');
    throw e;
  } finally {
    await stopApp(app);
  }
});

// ---- the WebSocket (api/websocket.json) ----

const ws = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'api', 'websocket.json'), 'utf8'));
const typesIn = (which) => ws.$defs[which].oneOf.map((s) => s.properties.type.const).sort();
function wsValidator(which) {
  const Ajv2020 = require('ajv/dist/2020');
  return new Ajv2020({ strict: false }).compile(Object.assign({}, ws, { $ref: '#/$defs/' + which }));
}

test('the WebSocket contract lists every frame type the server sends and handles', () => {
  const src = fs.readFileSync(path.join(__dirname, '..', 'go', 'internal', 'terminal', 'terminal.go'), 'utf8');
  const sent = [...new Set([...src.matchAll(/send\(map\[string\]any\{"type": "([a-z-]+)"/g)].map((m) => m[1]))].sort();
  // The cases of handle, the switch on a frame's type.
  const handle = src.slice(src.indexOf('func (c *conn) handle('), src.indexOf('\n}\n', src.indexOf('func (c *conn) handle(')));
  const handled = [...new Set([...handle.matchAll(/case "([a-z-]+)"/g)].map((m) => m[1]))].sort();
  assert.deepEqual(typesIn('server'), sent, 'server frames in api/websocket.json');
  assert.deepEqual(typesIn('client'), handled, 'client frames in api/websocket.json');
  // And the browser sends nothing the server does not handle.
  const ui = fs.readdirSync(path.join(__dirname, '..', 'public', 'src')).map((f) => fs.readFileSync(path.join(__dirname, '..', 'public', 'src', f), 'utf8')).join('\n');
  const fromUi = [...new Set([...ui.matchAll(/\.send\(JSON\.stringify\(\{\s*type: '([a-z-]+)'/g)].map((m) => m[1]))];
  for (const t of fromUi) assert.ok(handled.includes(t), 'the page sends ' + t);
});

test('real WebSocket frames fit the contract', { timeout: 120000 }, async () => {
  const WebSocket = require('ws');
  const clientOk = wsValidator('client');
  const serverOk = wsValidator('server');
  const app = startApp();
  try {
    await waitFor('http://127.0.0.1:' + PORT + '/api/state', 60000);
    const frames = [];
    // One socket per case, as a page opens one per session.
    async function open() {
      const sock = new WebSocket('ws://127.0.0.1:' + PORT + '/', { headers: { Origin: 'http://127.0.0.1:' + PORT } });
      sock.on('message', (d) => frames.push(JSON.parse(String(d))));
      await new Promise((resolve, reject) => { sock.once('open', resolve); sock.once('error', reject); });
      return sock;
    }
    const send = (sock, m) => { assert.ok(clientOk(m), 'client frame ' + m.type + ': ' + JSON.stringify(clientOk.errors)); sock.send(JSON.stringify(m)); };
    const until = async (pred, what) => {
      const end = Date.now() + 15000;
      while (!frames.some(pred)) {
        if (Date.now() > end) throw new Error('no ' + what + ' frame; got ' + JSON.stringify(frames));
        await new Promise((r) => setTimeout(r, 50));
      }
    };
    // A capture with no session, a console on a port that is not there, and
    // SSH to a port nothing listens on: each answered, none needing a switch.
    const a = await open();
    send(a, { type: 'exec', command: 'show version' });
    await until((f) => f.type === 'exec-error', 'exec-error');
    send(a, { type: 'client-error', message: 'contract test', meta: { at: 'api-contract.test.js' } });
    a.close();
    const b = await open();
    send(b, { type: 'serial-connect', path: 'COM-not-there', baudRate: 115200 });
    await until((f) => f.type === 'ssh-error', 'ssh-error');
    b.close();
    const c = await open();
    send(c, { type: 'connect', host: '127.0.0.1', port: PORT + 43, username: 'contract', password: 'x', cols: 80, rows: 24 });
    await until((f) => f.type === 'error', 'error');
    send(c, { type: 'disconnect' });
    for (const f of frames) assert.ok(serverOk(f), 'server frame ' + JSON.stringify(f) + ': ' + JSON.stringify(serverOk.errors));
    c.close();
  } catch (e) {
    e.message += '\n--- app output (tail) ---\n' + app.output().split('\n').slice(-20).join('\n');
    throw e;
  } finally {
    await stopApp(app);
  }
});
