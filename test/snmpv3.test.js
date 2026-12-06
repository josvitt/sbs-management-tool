'use strict';
// SNMPv3 offline: the Go server reads through a v3 agent
// (scripts/lib/v3-agent.js) with one user for each pair of methods the app
// offers, and refuses the targets it must (before 2.71.0 this was
// scripts/go-pilot-check.js, which held it to the Node server's answers).
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const { goServer } = require('../scripts/api-contract');
const { installFolder, startServer, ask } = require('../scripts/lib/go-server');
const { startV3Agent } = require('../scripts/lib/v3-agent');

const PORT = 3600 + (process.pid % 20) * 10;

test('SNMPv3: every method reads, and a target it cannot use is refused', { timeout: 300000 }, async () => {
  const agentPort = PORT + 7;
  const agent = startV3Agent(agentPort);
  const dir = installFolder([]);
  const go = await startServer(goServer(), [], dir, PORT, { COLLECT_INITIAL_DELAY_MS: '3600000' });
  const target = (v3) => ({ host: '127.0.0.1', port: agentPort, version: '3', timeout: 1500, retries: 0, v3 });
  const get = (v3) => ({ method: 'POST', url: '/api/snmp/get', body: { target: target(v3), oids: ['sysName.0', 'sysUpTime.0', 'sysObjectID.0'] } });
  const reads = (r) => r.status === 200 && Array.isArray(r.body.results) && r.body.results.some((x) => x.value === 'v3-switch');
  const problems = [];
  try {
    for (const u of agent.users) {
      const r = await ask(PORT, get(u));
      if (!reads(r)) problems.push(u.authProtocol + '/' + u.privProtocol + ': ' + r.status + ' ' + JSON.stringify(r.body).slice(0, 160));
    }
    for (const u of agent.users.slice(4, 6)) {
      const r = await ask(PORT, { method: 'POST', url: '/api/snmp/walk', body: { target: target(u), oid: '1.3.6.1.2.1.1' } });
      if (r.status !== 200) problems.push('walk ' + u.authProtocol + '/' + u.privProtocol + ': ' + r.status);
    }
    const u0 = agent.users[3];
    const refused = {
      'no user': {},
      'privacy without authentication': Object.assign({}, u0, { authProtocol: 'none' }),
      'no privacy password': Object.assign({}, u0, { privKey: '' }),
      'no authentication password': Object.assign({}, u0, { authKey: '' }),
      'an unknown method': Object.assign({}, u0, { authProtocol: 'sha3' }),
      'DES': Object.assign({}, u0, { privProtocol: 'des' })
    };
    for (const [name, v3] of Object.entries(refused)) {
      const r = await ask(PORT, get(v3));
      if (reads(r) || r.status === 200) problems.push(name + ' was not refused: ' + r.status);
    }
  } finally {
    await go.stop();
    agent.stop();
    try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ }
  }
  assert.deepEqual(problems, []);
});
