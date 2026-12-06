'use strict';

/**
 * Checks the Go pilot (go/, docs/GO-PILOT.md) offline, against both recorded
 * switches on real SNMP (scripts/snmp-agent.js):
 *
 *   1. every parity case (test/parity) of a pilot route gets its recorded
 *      answer from the pilot;
 *   2. a wider set of requests (scripts/lib/go-pilot.js requests) gets the
 *      same answer from the pilot as from the Node server, with the same
 *      recorded switch behind both.
 *
 * The pilot reads its saved switch from a vault written as vault.js writes
 * one, so that is checked too.
 *
 *   node scripts/go-pilot-check.js [path to a built sbs-server]   (builds it with go when left out)
 *   GO_PILOT_CASES=<regex>   only the parity cases whose file name matches
 *                            (with GO_PILOT_WRITES=1, and the writes whose route matches)
 *
 * Exit 0 when everything matches, 1 otherwise.
 */

const { loadCases, startApp, differences, unredact } = require('./lib/parity');
const { buildPilot, installFolder, startServer, ask, requests, writeRequests, compareServers, STATUS_READS, COLLECTOR_ROUTES, WRITE_ROUTES, GO_COLLECTOR_ENV, waitForSnapshot } = require('./lib/go-pilot');
const fs = require('fs');
const path = require('path');

// A traceroute the check starts is not removed behind its back by the
// server's clean-up later in the run (routes/diag.js TRACE_CLEANUP_MS).
process.env.TRACE_CLEANUP_MS = process.env.TRACE_CLEANUP_MS || '3600000';

/**
 * The SETs as JSON, a traceroute's test name (sbs-<the clock>, owner
 * sbs-tool) written as TEST in each OID: each server names its own.
 */
function setsText(sets) {
  return JSON.stringify(sets).replace(/\.8\.115\.98\.115\.45\.116\.111\.111\.108\.(\d+)((?:\.\d+)+)/g, (m, n, rest) => {
    const parts = rest.slice(1).split('.');
    return '.8.115.98.115.45.116.111.111.108.TEST' + parts.slice(Number(n)).map((x) => '.' + x).join('');
  });
}

// The routes the pilot serves.
const PILOT = new Set(['GET /api/snmp/v3-options', 'GET /api/mib/stats', 'POST /api/ping', 'POST /api/snmp/get', 'POST /api/snmp/walk', 'POST /api/health',
  // The saved switches (/api/state) are checked in go/internal/api/state_test.go
  // against credentials.js: here each server keeps its own install folder and key.
  'GET /api/layout/{host}', 'PUT /api/layout/{host}', 'DELETE /api/layout/{host}']
  .concat(STATUS_READS.map(([route]) => 'POST /api/' + route))
  .concat(COLLECTOR_ROUTES).concat(WRITE_ROUTES));
const WRITES = new Set(WRITE_ROUTES);
const HOST = '192.0.2.10';

/** Wait until none of these servers has logged a read-back or re-read for quietMs (at most maxMs). */
async function settle(servers, quietMs = 3000, maxMs = 60000) {
  const busy = () => servers.map((x) => (x.output().match(/Read back after a write|Re-read after a trap/g) || []).length).join(',');
  const end = Date.now() + maxMs;
  let last = busy(), since = Date.now();
  while (Date.now() < end && Date.now() - since < quietMs) {
    await new Promise((r) => setTimeout(r, 250));
    const now = busy();
    if (now !== last) { last = now; since = Date.now(); }
  }
}

async function main() {
  const bin = process.argv[2] || buildPilot();
  // A case that first calls a route the Go server does not serve yet (a
  // traceroute read needs its start, a write) waits for that route.
  const served = (c) => PILOT.has(c.name) && !((c.setup && c.setup.before) || []).some((b) => !PILOT.has(b.method + ' ' + b.url));
  // GO_PILOT_CASES=<regex>: only the parity cases whose file matches, and
  // nothing else (while porting).
  const only = process.env.GO_PILOT_CASES ? new RegExp(process.env.GO_PILOT_CASES) : null;
  const cases = loadCases().filter((x) => served(x.case) && (!only || only.test(x.file)));
  const recordings = [...new Set(cases.map((x) => x.case.recording))].sort();
  let failures = 0, checked = 0;
  let port = 4100;
  for (const rec of recordings) {
    const node = await startApp(rec, port);
    const agent = port + 50;
    const dir = installFolder([{ id: 'a1b2c3d4e5f60718', host: HOST, target: { host: HOST, port: 161, version: '2c', community: 'public' }, interval: 300 }]);
    const go = await startServer(bin, [], dir, port + 5, Object.assign({ SBS_SNMP_REDIRECT: HOST + '=127.0.0.1:' + agent }, GO_COLLECTOR_ENV));
    // If it stops before the check ends, say why (its last output).
    let done = false;
    go.proc.on('close', (code, sig) => { if (!done) console.log('The Go server stopped (' + (code != null ? code : sig) + '). Its last output:\n' + go.output().slice(-6000)); });
    try {
      // The collector's first full read, which the snapshot cases need.
      await waitForSnapshot(go.port, HOST);
      console.log('== ' + rec + ': parity cases');
      for (const { file, case: c } of cases.filter((x) => x.case.recording === rec)) {
        const setup = c.setup || {};
        await fetch('http://127.0.0.1:' + (agent + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: setup.varbinds || [] }) });
        // The Health checks back to the usual ones and the switch read afresh,
        // as the Node app's reset does.
        fs.rmSync(path.join(dir, 'checks.json'), { force: true });
        await ask(go.port, { method: 'POST', url: '/api/collect/now', body: { target: { host: HOST, port: 161, version: '2c', community: 'public' } } });
        const write = WRITES.has(c.name);
        const got = await runOn(go.port, c, agent);
        checked++;
        const diff = got.status !== c.expect.status ? ['status ' + got.status + ', expected ' + c.expect.status] : differences(c.expect.body, got.body, c.ignore || []);
        if (write) {
          // The same request to the Node server, from the same switch: the
          // SETs each sent must be the same.
          await fetch('http://127.0.0.1:' + node.control + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: setup.varbinds || [] }) });
          const was = await runOn(node.port, c, agent);
          const a = setsText(was.sets), b = setsText(got.sets);
          if (a !== b) diff.push('SETs differ: Node sent ' + a.slice(0, 600) + ', Go sent ' + b.slice(0, 600));
        }
        console.log((diff.length ? 'FAIL ' : 'PASS ') + file + (write ? ' (' + got.sets.length + ' SETs)' : '') + (diff.length ? ': ' + diff.slice(0, 5).join(', ') : ''));
        if (diff.length) failures++;
      }
      if (only && !process.env.GO_PILOT_WRITES) continue;
      console.log('== ' + rec + ': the same writes as the Node server');
      for (const req of writeRequests(HOST)) {
        if (only && !only.test(req.url)) continue;
        const c = { request: req, setup: req.setup };
        // The switch back to its recording before each server's turn (the
        // agent alone: the Node app's reset also reads the switch afresh,
        // which a write does not need).
        await fetch('http://127.0.0.1:' + (agent + 1) + '/reset', { method: 'POST', body: '{"varbinds":[]}' });
        const a = await runOn(node.port, c, agent);
        await fetch('http://127.0.0.1:' + (agent + 1) + '/reset', { method: 'POST', body: '{"varbinds":[]}' });
        const b = await runOn(go.port, c, agent);
        const diff = a.status !== b.status ? ['status ' + a.status + ' from Node, ' + b.status + ' from Go'] : differences(a.body, b.body, []);
        if (setsText(a.sets) !== setsText(b.sets)) diff.push('SETs differ: Node sent ' + setsText(a.sets).slice(0, 600) + ', Go sent ' + setsText(b.sets).slice(0, 600));
        checked++;
        console.log((diff.length ? 'FAIL ' : 'PASS ') + req.name + ' (' + a.status + ', ' + a.sets.length + ' SETs)' + (diff.length ? ': ' + diff.slice(0, 5).join(', ') + ' | Node: ' + JSON.stringify(a.body).slice(0, 300) + ' | Go: ' + JSON.stringify(b.body).slice(0, 300) : ''));
        if (diff.length) failures++;
      }
      if (only) continue;
      // Each write's read-back runs a moment after the last one (Node's
      // and Go's, WRITE_READBACK_DELAY_MS), and a read-back of many writes
      // re-reads the modules they touched, which takes seconds: wait until
      // neither server has logged a read-back or re-read for 11 s (at most
      // 60 s), or it patches the fresh read below. 11 s is past the trap
      // re-read floor (TRAP_REFRESH_FLOOR_MS, 10 s), within which a re-read
      // is answered from the one before it.
      await settle([node, go], 11000);
      console.log('== ' + rec + ': the same answers as the Node server');
      // Both servers with the switch saved and read afresh (the Node app's
      // reset), so their collectors start the comparison alike.
      fs.rmSync(path.join(dir, 'checks.json'), { force: true });
      await fetch('http://127.0.0.1:' + node.control + '/reset', { method: 'POST', body: '{}' });
      await ask(go.port, { method: 'POST', url: '/api/collect/now', body: { target: { host: HOST, port: 161, version: '2c', community: 'public' } } });
      const list = requests(HOST);
      const problems = await compareServers(node.port, go.port, list, {
        onAnswer: (req, a, b, diff) => console.log((diff.length || a.status !== b.status ? 'FAIL ' : 'PASS ') + req.name + ' (' + a.status + ')')
      });
      checked += list.length;
      failures += problems.length;
      for (const p of problems) console.log('  ' + p);
    } finally {
      done = true;
      node.stop();
      await go.stop();
    }
    port += 100;
  }
  const v3 = only ? { checked: 0, failures: 0 } : await checkV3(bin, port);
  checked += v3.checked;
  failures += v3.failures;
  const term = only ? { checked: 0, failures: 0 } : await checkWebSocket(bin, port + 200);
  checked += term.checked;
  failures += term.failures;
  const page = only && !/page/.test(process.env.GO_PILOT_CASES) ? { checked: 0, failures: 0 } : await checkPage(bin, port + 400);
  checked += page.checked;
  failures += page.failures;
  const upd = only && !/update/.test(process.env.GO_PILOT_CASES) ? { checked: 0, failures: 0 } : await checkUpdater(bin, port + 300);
  checked += upd.checked;
  failures += upd.failures;
  console.log(failures ? failures + ' OF ' + checked + ' CHECKS FAILED' : 'ALL ' + checked + ' CHECKS PASSED');
  process.exit(failures ? 1 : 0);
}

/**
 * A case's setup requests and its request on one server: { status, body,
 * sets }, sets being the SET PDUs the request itself sent the agent.
 */
async function runOn(port, c, agent) {
  const sets = () => fetch('http://127.0.0.1:' + (agent + 1) + '/sets').then((r) => r.json()).then((j) => j.sets);
  const body = c.request.body ? unredact(c.request.body) : undefined;
  for (const b of (c.setup && c.setup.before) || []) {
    const r = await ask(port, { method: b.method, url: b.url, body: b.body ? unredact(b.body) : undefined });
    for (const [to, from] of Object.entries(b.capture || {})) body[to] = r.body && r.body[from];
  }
  await sets();
  const got = await ask(port, { method: c.request.method, url: c.request.url, body });
  return Object.assign(got, { sets: await sets() });
}

/**
 * SNMPv3: the same requests to both servers with a v3 agent behind them
 * (scripts/lib/v3-agent.js), one user for each pair of methods, and the
 * targets the servers must refuse.
 */
async function checkV3(bin, port) {
  const { startV3Agent } = require('./lib/v3-agent');
  const agentPort = port + 60;
  const agent = startV3Agent(agentPort);
  const dir = installFolder([]);
  const node = await startServer(process.execPath, ['node-server.js'], dir, port, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const go = await startServer(bin, [], dir, port + 5, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const target = (v3) => ({ host: '127.0.0.1', port: agentPort, version: '3', timeout: 1500, retries: 0, v3 });
  const get = (name, v3) => ({ name, method: 'POST', url: '/api/snmp/get', body: { target: target(v3), oids: ['sysName.0', 'sysUpTime.0', 'sysObjectID.0'] } });
  const u0 = agent.users[3];
  const list = agent.users.map((u) => get('v3 get, ' + u.authProtocol + '/' + u.privProtocol, u))
    .concat(agent.users.slice(4, 6).map((u) => ({ name: 'v3 walk, ' + u.authProtocol + '/' + u.privProtocol, method: 'POST', url: '/api/snmp/walk',
      body: { target: target(u), oid: '1.3.6.1.2.1.1' } })))
    .concat([
      get('v3 with no user', {}),
      get('v3 privacy without authentication', Object.assign({}, u0, { authProtocol: 'none' })),
      get('v3 with no privacy password', Object.assign({}, u0, { privKey: '' })),
      get('v3 with no authentication password', Object.assign({}, u0, { authKey: '' })),
      get('v3 with an unknown method', Object.assign({}, u0, { authProtocol: 'sha3' })),
      get('v3 with DES', Object.assign({}, u0, { privProtocol: 'des' })),
      get('v3 level only', { username: agent.users[2].username, authKey: agent.users[2].authKey, level: 'authNoPriv' })
    ]);
  console.log('== SNMPv3: the same answers as the Node server');
  let problems = [];
  try {
    problems = await compareServers(node.port, go.port, list, {
      onAnswer: (req, a, b, diff) => console.log((diff.length || a.status !== b.status ? 'FAIL ' : 'PASS ') + req.name + ' (' + a.status + ')')
    });
    // The methods must really work, not fail alike.
    for (const req of list.slice(0, agent.users.length)) {
      const r = await ask(go.port, req);
      const ok = r.status === 200 && Array.isArray(r.body.results) && r.body.results.some((x) => x.value === 'v3-switch');
      if (!ok) problems.push(req.name + ': Go did not read sysName (' + r.status + ' ' + JSON.stringify(r.body).slice(0, 160) + ')');
    }
  } finally {
    node.stop();
    await go.stop();
    agent.stop();
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ }
  }
  for (const p of problems) console.log('  ' + p);
  return { checked: list.length, failures: problems.length };
}

/**
 * The terminal WebSocket (api/websocket.json): the same three sessions that
 * need no switch, as test/api-contract.test.js opens them (a capture with
 * no session, a console on a port that is not there, SSH to a port nothing
 * listens on), on both servers. Every frame Go sends must fit the contract,
 * and each session's frame types must be Node's, in Node's order.
 */
async function checkWebSocket(bin, port) {
  const WebSocket = require('ws');
  const Ajv2020 = require('ajv/dist/2020');
  const contract = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'api', 'websocket.json'), 'utf8'));
  const serverOk = new Ajv2020({ strict: false }).compile(Object.assign({}, contract, { $ref: '#/$defs/server' }));
  const dir = installFolder([]);
  const node = await startServer(process.execPath, ['node-server.js'], dir, port, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const go = await startServer(bin, [], dir, port + 5, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const closed = port + 43;   // nothing listens here
  const sessions = [
    { name: 'a capture with no session', send: [{ type: 'exec', command: 'show version' }], until: 'exec-error' },
    { name: 'a console on a port that is not there', send: [{ type: 'serial-connect', path: 'COM-not-there', baudRate: 115200 }], until: 'ssh-error' },
    { name: 'SSH to a closed port', send: [{ type: 'connect', host: '127.0.0.1', port: closed, username: 'contract', password: 'x', cols: 80, rows: 24 }], until: 'ended' },
    { name: 'SSH with no password', send: [{ type: 'connect', host: '127.0.0.1', port: closed, username: 'contract' }], until: 'ended' }
  ];
  async function run(p, sess) {
    const sock = new WebSocket('ws://127.0.0.1:' + p + '/', { headers: { Origin: 'http://127.0.0.1:' + p } });
    const frames = [];
    sock.on('message', (d) => frames.push(JSON.parse(String(d))));
    await new Promise((resolve, reject) => { sock.once('open', resolve); sock.once('error', reject); });
    for (const m of sess.send) sock.send(JSON.stringify(m));
    const end = Date.now() + 20000;
    while (!frames.some((f) => f.type === sess.until) && Date.now() < end) await new Promise((r) => setTimeout(r, 50));
    await new Promise((r) => setTimeout(r, 300));
    sock.close();
    return frames;
  }
  console.log('== The terminal WebSocket: the same frames as the Node server');
  const problems = [];
  try {
    for (const sess of sessions) {
      const a = await run(node.port, sess);
      const b = await run(go.port, sess);
      const types = (l) => l.map((f) => f.type).join(', ');
      const diff = [];
      if (types(a) !== types(b)) diff.push('Node sent ' + types(a) + '; Go sent ' + types(b));
      for (const f of b) if (!serverOk(f)) diff.push('not in the contract: ' + JSON.stringify(f));
      console.log((diff.length ? 'FAIL ' : 'PASS ') + sess.name + ' (' + types(b) + ')');
      for (const d of diff) { console.log('  ' + d); problems.push(sess.name + ': ' + d); }
    }
    // A cross-site page may not open one.
    const refused = await new Promise((resolve) => {
      const sock = new WebSocket('ws://127.0.0.1:' + go.port + '/', { headers: { Origin: 'http://evil.example' } });
      sock.once('open', () => { sock.close(); resolve(false); });
      sock.once('error', () => resolve(true));
    });
    console.log((refused ? 'PASS ' : 'FAIL ') + 'a socket from another site is refused');
    if (!refused) problems.push('a socket from another site was accepted');
  } finally {
    node.stop();
    await go.stop();
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ }
  }
  return { checked: sessions.length + 1, failures: problems.length };
}

/**
 * The page and its files (web.js): Go serves them now, compressed as Node
 * did. Each file, with each encoding a browser may take, must come back
 * with Node's status and type and, decoded, Node's bytes.
 */
async function checkPage(bin, port) {
  const zlib = require('zlib');
  const dir = installFolder([]);
  const node = await startServer(process.execPath, ['node-server.js'], dir, port, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const go = await startServer(bin, [], dir, port + 5, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const vendor = fs.readdirSync(path.join(dir, 'public', 'vendor')).filter((f) => !f.startsWith('.')).sort()[0];
  const paths = ['/', '/index.html', '/app.js', '/styles.css', '/mib/oid-db.json', '/vendor/' + vendor, '/nothing-here.js', '/.hidden', '/vendor'];
  const encodings = ['identity', 'gzip', 'gzip, deflate, br'];
  const fetchOne = (p, url, enc) => new Promise((resolve, reject) => {
    require('http').get({ host: '127.0.0.1', port: p, path: url, headers: { 'Accept-Encoding': enc } }, (res) => {
      const parts = [];
      res.on('data', (d) => parts.push(d));
      res.on('end', () => {
        let body = Buffer.concat(parts);
        const ce = res.headers['content-encoding'] || '';
        if (ce === 'gzip') body = zlib.gunzipSync(body);
        if (ce === 'br') body = zlib.brotliDecompressSync(body);
        resolve({ status: res.statusCode, type: String(res.headers['content-type'] || '').toLowerCase(), ce, location: res.headers.location, body });
      });
    }).on('error', reject);
  });
  const problems = [];
  console.log('== The page and its files: the same as the Node server');
  try {
    for (const url of paths) {
      for (const enc of encodings) {
        const a = await fetchOne(node.port, url, enc);
        const b = await fetchOne(go.port, url, enc);
        const diff = [];
        if (a.status !== b.status) diff.push('status ' + a.status + ' from Node, ' + b.status + ' from Go');
        if (a.type !== b.type) diff.push('type ' + a.type + ' from Node, ' + b.type + ' from Go');
        if (a.status === 200 && !a.body.equals(b.body)) diff.push('the bytes differ');
        if (a.location !== b.location) diff.push('location ' + a.location + ' from Node, ' + b.location + ' from Go');
        if (enc === 'identity' ? b.ce : (a.ce && !b.ce)) diff.push('encoding ' + a.ce + ' from Node, ' + b.ce + ' from Go');
        console.log((diff.length ? 'FAIL ' : 'PASS ') + url + ' (' + enc + ': ' + b.status + (b.ce ? ', ' + b.ce : '') + ')' + (diff.length ? ': ' + diff.join(', ') : ''));
        if (diff.length) problems.push(url + ' ' + enc + ': ' + diff.join(', '));
      }
    }
    const log = await ask(go.port, { method: 'POST', url: '/api/log', body: { level: 'warn', message: 'pilot check', meta: { password: 'x' } } });
    const text = fs.readFileSync(path.join(dir, 'logs', 'app.log'), 'utf8');
    const ok = log.status === 204 && /\[WARN\] \[client\] pilot check \{"password":"\[REDACTED\]"\}/.test(text);
    console.log((ok ? 'PASS ' : 'FAIL ') + 'the page\'s log line reaches logs/app.log, its secrets redacted');
    if (!ok) problems.push('client log');
  } finally {
    node.stop();
    await go.stop();
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ }
  }
  return { checked: paths.length * encodings.length + 1, failures: problems.length };
}

/**
 * The Updates window's answers (routes/update.js, updater.js status()): Go
 * and Node read the same updates/ files, in each state the window shows,
 * and must answer alike (all but the clock). Refusals too.
 */
async function checkUpdater(bin, port) {
  const updater = require('../updater');
  const boot = require('../update-boot');
  const dir = installFolder([]);
  const go = await startServer(bin, [], dir, port, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const u = path.join(dir, 'updates');
  const current = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8')).version;
  const newer = current.split('.').map(Number).map((n, i) => (i === 0 ? n + 1 : n)).join('.');
  const bundle = { name: 'sbs-management-tool-v' + newer + '.tar.gz', url: 'https://github.com/josvitt/sbs-management-tool/releases/download/v' + newer + '/x.tar.gz', size: 1234, digest: null, sha256Url: null };
  const ran = { version: newer, from: current, startedAt: 1000, endedAt: 9000, state: 'failed', basis: 'guess',
    steps: require('../update-progress').STEPS.map((x, i) => ({ id: x.id, label: x.label, state: i === 0 ? 'done' : i === 1 ? 'failed' : 'pending',
      estMs: 1000 * (i + 1), startedAt: i < 2 ? 1000 + i : null, endedAt: i < 2 ? 2000 + i : null, fraction: i === 0 ? 1 : null, detail: i === 0 ? { bytes: 10, total: 10, approx: false } : null })),
    log: [{ at: 0, text: 'Updating' }, { at: 5, text: 'Stopped: broke' }], error: 'broke' };
  const states = [
    { name: 'nothing checked yet', files: {} },
    { name: 'a newer release found, auto-check off', files: { 'latest.json': { checkedAt: '2026-12-01T10:00:00.000Z', latest: { version: newer, tag: 'v' + newer, name: 'v' + newer, notes: 'n', publishedAt: null, url: null, bundle }, error: null }, 'settings.json': { autoCheck: false } } },
    { name: 'a failed check, an older release', files: { 'latest.json': { checkedAt: '2026-12-01T10:00:00.000Z', latest: { version: '0.1.0', tag: 'v0.1.0', name: 'v0.1.0', notes: '', publishedAt: null, url: null, bundle: null }, error: 'GitHub answered HTTP 500.' } } },
    { name: 'a failed run, an earlier version kept, an outcome', files: { 'last-run.json': ran, 'status.json': { at: '2026-12-01T10:00:00.000Z', kind: 'installed', version: current, from: '0.9.0' },
      'applied.json': { version: current, from: '0.9.0', backup: 'backup/0.9.0', confirmed: true } }, dirs: ['backup/0.9.0'] }
  ];
  const strip = (st) => { const c = JSON.parse(JSON.stringify(st)); delete c.now; return c; };
  const problems = [];
  console.log('== The Updates window: the same answers as the Node server');
  try {
    for (const s of states) {
      fs.rmSync(u, { recursive: true, force: true });
      for (const [f, v] of Object.entries(s.files)) boot.writeJson(path.join(u, f), v);
      for (const d of s.dirs || []) fs.mkdirSync(path.join(u, d), { recursive: true });
      const a = strip(updater.create({ appDir: dir }).status());
      const r = await ask(go.port, { method: 'GET', url: '/api/update/status' });
      const diff = r.status !== 200 ? ['status ' + r.status] : differences(a, strip(r.body), []);
      console.log((diff.length ? 'FAIL ' : 'PASS ') + s.name + (diff.length ? ': ' + diff.slice(0, 5).join(', ') : ''));
      if (diff.length) problems.push(s.name + ': ' + diff.join(', '));
    }
    // The refusals: nothing newer to install, nothing to go back to.
    fs.rmSync(u, { recursive: true, force: true });
    const node = updater.create({ appDir: dir });
    for (const [what, url, fn] of [['install with nothing newer', '/api/update/install', () => node.install()], ['a rollback with nothing to go back to', '/api/update/rollback', () => node.requestRollback()]]) {
      let want = null;
      try { await fn(); } catch (e) { want = e.message; }
      const r = await ask(go.port, { method: 'POST', url, body: {} });
      const ok = r.status === 409 && r.body && r.body.error === want;
      console.log((ok ? 'PASS ' : 'FAIL ') + what + (ok ? '' : ': Go ' + r.status + ' ' + JSON.stringify(r.body) + ', Node ' + want));
      if (!ok) problems.push(what);
    }
    // Going back: pending.json for update-boot.js, then the server exits
    // with 75 so the launcher runs the swap and starts it again.
    boot.writeJson(path.join(u, 'applied.json'), { version: current, from: '0.9.0', backup: 'backup/0.9.0', confirmed: true });
    fs.mkdirSync(path.join(u, 'backup', '0.9.0'), { recursive: true });
    const exited = new Promise((resolve) => go.proc.once('exit', (code) => resolve(code)));
    const r = await ask(go.port, { method: 'POST', url: '/api/update/rollback', body: {} });
    const code = await Promise.race([exited, new Promise((res) => setTimeout(() => res('still running'), 15000))]);
    const pending = boot.readJson(path.join(u, 'pending.json'));
    const ok = r.status === 200 && r.body.phase === 'restarting' && code === 75 && pending && pending.action === 'rollback';
    console.log((ok ? 'PASS ' : 'FAIL ') + 'a rollback asks for it at the next start and exits 75' + (ok ? '' : ': ' + r.status + ', exit ' + code + ', ' + JSON.stringify(pending)));
    if (!ok) problems.push('rollback');
  } finally {
    await go.stop();
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ }
  }
  return { checked: states.length + 3, failures: problems.length };
}

main().catch((e) => { console.error(e.stack || e.message); process.exit(1); });
