'use strict';

// A C1300X has no rlifPresentTable, so the list of ports the Port features,
// Spanning tree and QoS readers start from comes from IF-MIB instead
// (switch-ports presentTypes). Before v2.12.2 they found no ports on a
// C1300X: "The switch reports no spanning tree settings for this port."
//
// The recorded C1300X (switch-254) was recorded before anything read ifType,
// so the test adds it, as IF-MIB defines it: 6 for each Ethernet port the
// switch names (gi/te/...), 24 (softwareLoopback) or 1 (other) for the rest.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('path');
const { setSessionFactory } = require('../snmp-core');
const { collectModulesFor } = require('../module-collection');
const { recordedAgent } = require('../scripts/lib/snmp-recording');
const { oidCompare } = require('../snmp-core');

const fx = require(path.join(__dirname, 'fixtures', 'live', 'switch-254-agent.json'));
const IF_NAME = '1.3.6.1.2.1.31.1.1.1.1.';
const IF_TYPE = '1.3.6.1.2.1.2.2.1.3.';

function withIfType() {
  const extra = [];
  for (const [oid, , v] of fx.varbinds) {
    if (!oid.startsWith(IF_NAME)) continue;
    const name = v && v.$buf ? Buffer.from(v.$buf, 'hex').toString() : '';
    const type = /^(gi|te|tw|fo|hu)\d/i.test(name) ? 6 : (/^loopback/i.test(name) ? 24 : 1);
    extra.push([IF_TYPE + oid.slice(IF_NAME.length), 2, type]);
  }
  return fx.varbinds.filter(([oid]) => !oid.startsWith(IF_TYPE)).concat(extra).sort((a, b) => oidCompare(a[0], b[0]));
}

async function modules(varbinds, keys) {
  const agent = recordedAgent(varbinds);
  setSessionFactory(() => agent.session());
  try { return await collectModulesFor({ host: 'c1300x-ports', port: 161, version: '2c', community: 'recorded' }, keys); }
  finally { setSessionFactory(null); }
}

const stpPorts = (m) => ((m.stp && (m.stp.data || m.stp)) || {}).ports || [];

test('C1300X: Spanning tree has a row for each front-panel port, from IF-MIB', async () => {
  const m = await modules(withIfType(), ['stp']);
  const ports = stpPorts(m);
  assert.equal(ports.length, 24, 'one per gi1/0/1-24');
  assert.deepEqual(ports.map((p) => p.ifIndex), Array.from({ length: 24 }, (_, i) => i + 1));
  assert.ok(ports.every((p) => p.priority != null), 'each port has its settings');
});

test('C1300X: Port features reads the front-panel ports, not the stack slots that are not there', async () => {
  const m = await modules(withIfType(), ['ports']);
  const d = (m.ports && (m.ports.data || m.ports)) || {};
  const ifx = d.ports || [];
  assert.ok(ifx.length >= 24, 'ports: ' + ifx.length);
  assert.ok(ifx.every((i) => i >= 1 && i <= 24), 'only gi1/0/1-24: ' + ifx.join(','));
});

test('a switch with rlifPresentTable does not read IF-MIB for the list', async () => {
  const rec = require(path.join(__dirname, 'fixtures', 'live', 'switch-253-agent.json'));
  const agent = recordedAgent(rec.varbinds);
  const asked = [];
  setSessionFactory(() => { const s = agent.session(); const g = s.getBulk; s.getBulk = (oids, ...a) => { asked.push(...oids); return g(oids, ...a); }; return s; });
  try { await collectModulesFor({ host: 'c1300-ports', port: 161, version: '2c', community: 'recorded' }, ['stp']); }
  finally { setSessionFactory(null); }
  assert.ok(!asked.some((o) => o.startsWith(IF_TYPE.slice(0, -1))), 'no ifType walk');
});

test('C1300X: a link trap re-reads the port from IF-MIB', async () => {
  const { readPortRows } = require('../collection');
  const agent = recordedAgent(fx.varbinds);
  setSessionFactory(() => agent.session());
  try {
    const rows = await readPortRows({ host: 'c1300x-link', port: 161, version: '2c', community: 'recorded' }, [1]);
    assert.ok(rows['1'] && rows['1'].rlifPresentOperStatus, JSON.stringify(rows));
    assert.ok(rows['1'].rlifPresentAdminStatus && rows['1'].rlifPresentHighSpeed);
  } finally { setSessionFactory(null); }
});
