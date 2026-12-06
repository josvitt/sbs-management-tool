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

// The routes the pilot serves.
const PILOT = new Set(['GET /api/snmp/v3-options', 'GET /api/mib/stats', 'POST /api/ping', 'POST /api/snmp/get', 'POST /api/snmp/walk', 'POST /api/health']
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
          const a = JSON.stringify(was.sets), b = JSON.stringify(got.sets);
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
        if (JSON.stringify(a.sets) !== JSON.stringify(b.sets)) diff.push('SETs differ: Node sent ' + JSON.stringify(a.sets).slice(0, 600) + ', Go sent ' + JSON.stringify(b.sets).slice(0, 600));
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

main().catch((e) => { console.error(e.stack || e.message); process.exit(1); });
