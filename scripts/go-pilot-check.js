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
 *
 * Exit 0 when everything matches, 1 otherwise.
 */

const { loadCases, startApp, differences, unredact } = require('./lib/parity');
const { buildPilot, installFolder, startServer, ask, requests, compareServers, STATUS_READS, COLLECTOR_ROUTES, GO_COLLECTOR_ENV, waitForSnapshot } = require('./lib/go-pilot');
const fs = require('fs');
const path = require('path');

// The routes the pilot serves.
const PILOT = new Set(['GET /api/snmp/v3-options', 'GET /api/mib/stats', 'POST /api/ping', 'POST /api/snmp/get', 'POST /api/snmp/walk', 'POST /api/health']
  .concat(STATUS_READS.map(([route]) => 'POST /api/' + route))
  .concat(COLLECTOR_ROUTES));
const HOST = '192.0.2.10';

async function main() {
  const bin = process.argv[2] || buildPilot();
  // A case that first calls a route the Go server does not serve yet (a
  // traceroute read needs its start, a write) waits for that route.
  const served = (c) => PILOT.has(c.name) && !((c.setup && c.setup.before) || []).some((b) => !PILOT.has(b.method + ' ' + b.url));
  const cases = loadCases().filter((x) => served(x.case));
  const recordings = [...new Set(cases.map((x) => x.case.recording))].sort();
  let failures = 0, checked = 0;
  let port = 4100;
  for (const rec of recordings) {
    const node = await startApp(rec, port);
    const agent = port + 50;
    const dir = installFolder([{ id: 'a1b2c3d4e5f60718', host: HOST, target: { host: HOST, port: 161, version: '2c', community: 'public' }, interval: 300 }]);
    const go = await startServer(bin, [], dir, port + 5, Object.assign({ SBS_SNMP_REDIRECT: HOST + '=127.0.0.1:' + agent }, GO_COLLECTOR_ENV));
    try {
      // The collector's first full read, which the snapshot cases need.
      await waitForSnapshot(go.port, HOST);
      console.log('== ' + rec + ': parity cases');
      for (const { file, case: c } of cases.filter((x) => x.case.recording === rec)) {
        await fetch('http://127.0.0.1:' + (agent + 1) + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: (c.setup && c.setup.varbinds) || [] }) });
        // The Health checks back to the usual ones, as the Node app's reset does.
        // The Health checks back to the usual ones and the switch read afresh,
        // as the Node app's reset does.
        fs.rmSync(path.join(dir, 'checks.json'), { force: true });
        await ask(go.port, { method: 'POST', url: '/api/collect/now', body: { target: { host: HOST, port: 161, version: '2c', community: 'public' } } });
        const got = await ask(go.port, { method: c.request.method, url: c.request.url, body: c.request.body ? unredact(c.request.body) : undefined });
        checked++;
        const diff = got.status !== c.expect.status ? ['status ' + got.status + ', expected ' + c.expect.status] : differences(c.expect.body, got.body, c.ignore || []);
        console.log((diff.length ? 'FAIL ' : 'PASS ') + file + (diff.length ? ': ' + diff.slice(0, 5).join(', ') : ''));
        if (diff.length) failures++;
      }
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
      node.stop();
      await go.stop();
    }
    port += 100;
  }
  console.log(failures ? failures + ' OF ' + checked + ' CHECKS FAILED' : 'ALL ' + checked + ' CHECKS PASSED');
  process.exit(failures ? 1 : 0);
}

main().catch((e) => { console.error(e.stack || e.message); process.exit(1); });
