'use strict';

// What one read of each recorded switch costs the switch, in SNMP requests.
// Every feature added to the collection spends from the ~100 requests a
// second budget (MODULE-STANDARD §B5a) and adds to how long a read takes, so
// the cost of each recorded switch has a ceiling here: a change that makes a
// read quietly dearer fails `npm test` instead of slowing every poll.
//
// The ceilings are what v2.12.0 measured plus about 10%. When a new feature
// genuinely needs more, raise the number in the same change and say why in
// the release notes.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('path');
const { setSessionFactory } = require('../snmp-core');
const { collectHealthFor } = require('../collection');
const { collectModulesFor } = require('../module-collection');
const { recordedAgent } = require('../scripts/lib/snmp-recording');

// The server's own module lists (server.js: everyCycle + onSettings).
const MODULES = ['captures', 'snmpConfig', 'flash', 'maint', 'system', 'ports', 'stp', 'security', 'ipv6', 'qos', 'dhcp', 'monitor', 'logs', 'watch', 'access', 'phonepower', 'neighbours'];

const BUDGET = {
  // C1300, 24 ports: the vendor interface table lists what exists. Settings
  // rose from 210 to 255 in v2.14.0, measured at 232: the switch log is read
  // every cycle (28) and PoE 802.3bt adds 10. The recording keeps .253's
  // state from before RMON and sFlow rows were made; a fresh read of the
  // switch on 2 Dec 2026 with them cost 313, mostly the monitoring read.
  // v2.16.0: the Drops and hardware read (queues, storm control drops,
  // SFP readings, hardware tables) runs every full read and costs 24 more,
  // measured at 267.
  // v2.21.0: the neighbour checks (short walks of the LLDP extension and
  // LACP tables, then GETs for the ports) and the access list denies cost
  // 24 more, measured at 311.
  // v2.23.0 and v2.24.0: the sign-in methods (four short walks and one GET)
  // and the auto-provisioning scalars, measured at 321; v2.25.0, what LLDP
  // sends on each port (GETs by port), 325.
  'switch-253': { health: 245, settings: 330 },
  // C1300X: no vendor interface table, so the list of ports comes from
  // IF-MIB, which lists the whole stack's ifIndex space. Was 1,017 requests
  // before v2.12.0 read the port list first. Settings rose from 106 to 140
  // in v2.12.2, when its readers found the C1300X's ports at all (the port
  // list from IF-MIB, then each port's settings).
  // v2.16.0: the Drops and hardware read costs 6 more (149 to 155); the
  // C1300X recording holds none of its tables, so each walk ends at once.
  // v2.20.0: open connections (TCP and UDP), the SNMP refusal counters and
  // the time server in use cost 4 more on both switches (170 to 174 here,
  // 283 to 287 on .253).
  // v2.21.0: the neighbour checks and access list denies cost 15 more (174
  // to 189); the recording holds none of their tables.
  // v2.23.0 to v2.25.0: the sign-in methods, the auto-provisioning scalars
  // and what LLDP sends on each port cost 8 more (189 to 197).
  'switch-254': { health: 360, settings: 210 }
};

const count = (counter) => Object.values(counter).reduce((a, b) => a + b, 0);

async function measure(name, fn) {
  const fx = require(path.join(__dirname, 'fixtures', 'live', name + '-agent.json'));
  const agent = recordedAgent(fx.varbinds);
  const counter = {};
  setSessionFactory(() => agent.session(counter));
  try { return { out: await fn({ host: 'budget-' + name, port: 161, version: '2c', community: 'recorded' }), requests: count(counter) }; }
  finally { setSessionFactory(null); }
}

for (const [name, budget] of Object.entries(BUDGET)) {
  test(name + ': a full health collection stays within ' + budget.health + ' requests', async () => {
    const { out, requests } = await measure(name, (t) => collectHealthFor(t, {}));
    console.log(`# ${name}: health ${requests} requests`);
    assert.ok(out.interfaces.length > 0, 'the collection found the ports');
    assert.ok(requests <= budget.health, `${requests} requests, budget ${budget.health}`);
  });

  test(name + ': the settings read stays within ' + budget.settings + ' requests', async () => {
    const { out, requests } = await measure(name, (t) => collectModulesFor(t, MODULES));
    console.log(`# ${name}: settings ${requests} requests`);
    for (const k of MODULES) assert.ok(out[k] !== undefined, 'module ' + k + ' was read');
    assert.ok(requests <= budget.settings, `${requests} requests, budget ${budget.settings}`);
  });
}

test('C1300X: the per-port tables are read for the ports that exist, not the whole ifIndex space', async () => {
  const { out } = await measure('switch-254', (t) => collectHealthFor(t, {}));
  assert.match(String(out.interfacesFrom), /IF-MIB/);
  // Before v2.12.0 each per-port table came back with all 424 slots; now
  // with the interfaces IF-MIB says exist (front-panel ports, port channels,
  // VLAN interfaces), about 60.
  for (const k of ['portModes', 'portAccessVlan', 'portNativeVlan', 'portL2L3', 'lagPortKey']) {
    assert.ok(out[k].length > 0 && out[k].length < 100, k + ': ' + out[k].length + ' rows');
  }
  assert.ok(out.interfaces.length < 100, 'not-present stack slots are dropped: ' + out.interfaces.length);
});

test('C1300X: a refresh of interfaces and a per-port table reads ports by GET too', async () => {
  const { out, requests } = await measure('switch-254', (t) => collectHealthFor(t, { only: ['interfaces', 'portModes'] }));
  assert.ok(out.portModes.length > 0 && out.portModes.length < 100, 'portModes: ' + out.portModes.length + ' rows');
  assert.ok(requests < 60, `${requests} requests`);
});
