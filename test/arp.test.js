'use strict';

// The ARP table (ipNetToMediaTable), read with every full collection. The
// rows here have the shape .253 answered on 2 Dec 2026 (index
// ifIndex.a.b.c.d, a 6-byte MAC, type 3 for dynamic), with documentation
// addresses, added to the recorded switch.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('path');
const { replayAgent } = require('../scripts/lib/replay');

const ARP = '1.3.6.1.2.1.4.22.1';
const arpRow = (ifx, ip, mac, type) => [
  [ARP + '.1.' + ifx + '.' + ip, 2, ifx],
  [ARP + '.2.' + ifx + '.' + ip, 4, { $buf: mac }],
  [ARP + '.3.' + ifx + '.' + ip, 64, ip],
  [ARP + '.4.' + ifx + '.' + ip, 2, type]
];

test('ARP rows name the address, MAC, VLAN and, from the MAC table, the port', async () => {
  const fx = require(path.join(__dirname, 'fixtures', 'live', 'switch-253-agent.json'));
  const extra = [].concat(
    arpRow(100997, '192.0.2.254', '00005e005300', 3),   // in the MAC table on VLAN 998, bridge port 24
    arpRow(100997, '192.0.2.77', '00005e005399', 4));   // not in the MAC table
  const out = await replayAgent(fx.varbinds.concat(extra).sort((a, b) => cmp(a[0], b[0])), 'switch-253-arp');
  const rows = out.health.arpTable;
  assert.equal(rows.length, 2);
  const by = Object.fromEntries(rows.map((r) => [r.ip.value, r]));
  const a = by['192.0.2.254'];
  assert.equal(a.mac.value, '00:00:5E:00:53:00');
  assert.equal(a.vlan.value, '998');
  assert.equal(a.iface.value, '100997');
  assert.ok(a.port, 'the port comes from the MAC table');
  assert.match(String(a.port.display || a.port.value), /24/);
  assert.equal(Number(a.ipNetToMediaType.value), 3);
  const b = by['192.0.2.77'];
  assert.equal(b.port, undefined);
  assert.equal(Number(b.ipNetToMediaType.value), 4);
});

function cmp(a, b) {
  const x = a.split('.').map(Number); const y = b.split('.').map(Number);
  for (let i = 0; i < Math.min(x.length, y.length); i++) if (x[i] !== y[i]) return x[i] - y[i];
  return x.length - y.length;
}
