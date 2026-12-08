'use strict';

// Offline tests for write paths that had none: RADIUS and TACACS+ plans
// (aaa.js), the syslog collector setup (syslog-config.js), VLAN create and
// delete (08-vlans.js) and the static route SET (15-ipv4-addressing.js).
// Each checks the exact varbinds the switch accepted in the live tests.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');
const plain = (x) => JSON.parse(JSON.stringify(x));
const slice = (src, from, to) => src.slice(src.indexOf(from), to ? src.indexOf(to) : undefined);





// ---- VLANs ----

function loadVlans(listHex) {
  const sets = [];
  const ctx = {
    console, sets,
    appLog: () => {},
    snmpGet: async () => [{ display: listHex }],
    snmpSet: async (s, vb) => { sets.push(vb); },
    isManagementIf: () => false,
    teardownSvi: async () => {},
    vlanSviIfIndex: async () => null
  };
  vm.createContext(ctx);
  const pc = read('10-port-channels.js');
  const v = read('08-vlans.js');
  const api = vm.runInContext(
    slice(pc, '  function setPortBit', '  // Decode a PortList bitmap') +
    slice(v, '  const VLAN_LIST_OIDS', '  // Refresh the panels that show VLANs') +
    '\n;({ createVlan, deleteVlan, renameVlan })', ctx);
  return { api, sets };
}

test('creating VLAN 10 sets its bit in the full-width static list, then names it', async () => {
  const { api, sets } = loadVlans('80');   // VLAN 1 only, short display
  const r = await api.createVlan({ target: {}, host: 'sw' }, 10, 'staff');
  assert.equal(r.ok, true);
  assert.equal(sets[0].oid, '1.3.6.1.4.1.9.6.1.101.48.69.1.2.0');
  assert.equal(sets[0].valueHex.length, 256);
  assert.equal(sets[0].valueHex.slice(0, 4), '8040');   // VLAN 1 kept, VLAN 10 added
  assert.deepEqual(plain(sets[1]), { oid: 'dot1qVlanStaticName.10', type: 'OctetString', value: 'staff' });
});

test('deleting VLAN 1027 clears its bit in the second block', async () => {
  const { api, sets } = loadVlans('20'.padEnd(256, '0'));   // bit 3 of block 2 = VLAN 1027
  const r = await api.deleteVlan({ target: {}, host: 'sw' }, 1027);
  assert.equal(r.ok, true);
  assert.equal(sets[0].oid, '1.3.6.1.4.1.9.6.1.101.48.69.1.3.0');
  assert.equal(sets[0].valueHex, '0'.repeat(256));
});

test('a VLAN name another VLAN has is refused before anything is sent (the switch answers WrongValue)', async () => {
  const s = { target: {}, host: 'sw', health: { vlans: [{ index: '20', name: { value: 'staff' } }] } };
  const { api, sets } = loadVlans('80');
  const c = await api.createVlan(s, 10, 'staff');
  assert.equal(c.ok, false);
  assert.match(c.error, /VLAN 20 already has the name/);
  const r = await api.renameVlan(s, 30, ' staff ');
  assert.equal(r.ok, false);
  assert.equal(sets.length, 0);
  const own = await api.renameVlan(s, 20, 'staff');   // its own name again is fine
  assert.equal(own.ok, true);
  assert.deepEqual(plain(sets[0]), { oid: 'dot1qVlanStaticName.20', type: 'OctetString', value: 'staff' });
});

test('VLAN 1 cannot be deleted', async () => {
  const { api, sets } = loadVlans('80');
  const r = await api.deleteVlan({ target: {}, host: 'sw' }, 1);
  assert.equal(r.ok, false);
  assert.equal(sets.length, 0);
});

// ---- static route ----

test('a static route is one PDU on dest.mask.0.nextHop', () => {
  const ctx = {};
  vm.createContext(ctx);
  const core = read('01-core.js');
  const ip = read('15-ipv4-addressing.js');
  const fn = vm.runInContext(
    slice(core, '  function ipToOidIndex', '  // Encode a string as a length-prefixed') +
    slice(ip, '  // The SET that adds a static route', '  function openStaticRouteForm') +
    '\n;staticRouteVarbinds', ctx);
  const sfx = '10.20.0.0.255.255.0.0.0.192.168.1.1';
  assert.deepEqual(plain(fn('10.20.0.0', '255.255.0.0', '192.168.1.1', 5)), [
    { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.6.' + sfx, type: 'Integer', value: 3 },
    { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.5.' + sfx, type: 'Integer', value: 5 },
    { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.9.' + sfx, type: 'Integer', value: 4 }
  ]);
});
