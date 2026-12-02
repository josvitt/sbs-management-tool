'use strict';
// DHCP relay (switch-dhcp.js) against a fake SNMP session that answers the
// way .253 did in probe run 1 (docs/SWITCH-NOTES.md, "DHCP relay and server").
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const dhcp = require('../switch-dhcp');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const D = 'D';
const short = (oid) => oid.replace(dhcp.D, D);

// .253 as the probe found it: relay on, servers 192.0.2.3 and 192.0.2.69
// (documentation stand-ins), relay on VLANs 11 and 123.
function sample() {
  const v = {};
  const S = dhcp.SCALARS;
  v[S.relayEnable] = int(1); v[S.relayExists] = int(1); v[S.relayMaxNonIp] = [T.Gauge, 256]; v[S.relayNonIp] = [T.Gauge, 2];
  v[S.serverEnable] = int(2); v[S.serverExists] = int(1);
  for (const ip of ['192.0.2.3', '192.0.2.69']) { v[dhcp.RELAY_SERVER + '.2.' + ip] = [T.Gauge, 0]; v[dhcp.RELAY_SERVER + '.3.' + ip] = int(1); }
  const lists = [Buffer.alloc(128), Buffer.alloc(128), Buffer.alloc(128), Buffer.alloc(128)];
  for (const vlan of [11, 123]) {
    const b = dhcp.vlanBit(vlan);
    lists[b.col - 3][b.byte] |= b.mask;
    v[dhcp.RELAY_IF + '.2.' + dhcp.vlanIfIndex(vlan)] = int(2);
    v[dhcp.RELAY_IF + '.3.' + dhcp.vlanIfIndex(vlan)] = int(1);
  }
  lists.forEach((buf, i) => { v[dhcp.RELAY_LIST + '.' + (3 + i) + '.1'] = [T.OctetString, buf]; });
  return v;
}

// What the switch did with each write on .253: createAndGo leaves an active
// row, destroy removes it, a VLAN's bit makes its interface row, and
// destroying that row clears the bit.
function switchLike(values) {
  return {
    afterSet(vbs, vals) {
      for (const vb of vbs) {
        if (vb.oid.startsWith(dhcp.RELAY_SERVER + '.3.') || vb.oid.startsWith(dhcp.RELAY_IF + '.3.')) {
          if (vb.value === 4) vals[vb.oid] = int(1);
          if (vb.value === 6) {
            delete vals[vb.oid];
            const idx = vb.oid.split('.').slice(-4).join('.');
            delete vals[dhcp.RELAY_SERVER + '.2.' + idx];
            if (vb.oid.startsWith(dhcp.RELAY_IF)) {
              const vlan = Number(vb.oid.split('.').pop()) - 100000 + 1;
              const b = dhcp.vlanBit(vlan);
              const oid = dhcp.RELAY_LIST + '.' + b.col + '.1';
              const buf = Buffer.from(vals[oid][1]); buf[b.byte] &= ~b.mask; vals[oid] = [T.OctetString, buf];
            }
          }
        }
        if (vb.oid.startsWith(dhcp.RELAY_LIST + '.')) {
          const col = Number(vb.oid.split('.').slice(-2)[0]);
          for (const vlan of dhcp.vlansOf([3, 4, 5, 6].map((c) => (c === col ? vb.value : null)))) {
            vals[dhcp.RELAY_IF + '.3.' + dhcp.vlanIfIndex(vlan)] = int(1);
          }
        }
      }
    }
  };
}

test('a VLAN is bit 0 of byte 0 for VLAN 1, in four 1024-VLAN lists; its interface is 100000 + VLAN - 1', () => {
  assert.deepEqual(dhcp.vlanBit(1), { col: 3, byte: 0, mask: 0x80 });
  assert.deepEqual(dhcp.vlanBit(11), { col: 3, byte: 1, mask: 0x20 });
  assert.deepEqual(dhcp.vlanBit(1025), { col: 4, byte: 0, mask: 0x80 });
  assert.deepEqual(dhcp.vlanBit(4094), { col: 6, byte: 127, mask: 0x04 });
  assert.equal(dhcp.vlanIfIndex(11), 100010);
  assert.equal(dhcp.vlanIfIndex(123), 100122);
  assert.deepEqual(dhcp.vlansOf([Buffer.from([0x20, 0x01]), null, Buffer.from([0x80]), null]), [3, 16, 2049]);
});

test('readDhcp reads relay, its servers and VLANs', async () => {
  const r = await dhcp.readDhcp(fakeSession(sample()));
  assert.deepEqual(r.relay, { enabled: true, supported: true, maxNonIpVlans: 256, nonIpVlans: 2, servers: ['192.0.2.3', '192.0.2.69'], vlans: [11, 123] });
  assert.deepEqual(r.server, { enabled: false, supported: true });
});

test('the relay writes send the rows the switch made, and read them back', async () => {
  const vals = sample();
  const s = fakeSession(vals, switchLike(vals));
  await dhcp.setRelay(s, false);
  await dhcp.addRelayServer(s, '192.0.2.67');
  await dhcp.removeRelayServer(s, '192.0.2.69');
  await dhcp.setRelayVlan(s, 999, true);
  await dhcp.setRelayVlan(s, 11, false);
  const plan = s.sets.map((vbs) => vbs.map((v) => short(v.oid) + '=' + (typeof v.value === 'number' ? v.value : 'bytes')));
  assert.deepEqual(plan, [
    ['D.25.0=2'],
    ['D.27.1.2.192.0.2.67=0', 'D.27.1.3.192.0.2.67=4'],
    ['D.27.1.3.192.0.2.69=6'],
    ['D.29.1.3.1=bytes'],
    ['D.28.1.3.100010=6']
  ]);
  const r = await dhcp.readDhcp(s);
  assert.deepEqual(r.relay.servers, ['192.0.2.3', '192.0.2.67']);
  assert.deepEqual(r.relay.vlans, [123, 999]);
});

test('a VLAN bit the switch does not take is put back as it was', async () => {
  const vals = sample();
  const s = fakeSession(vals);   // no interface row appears
  await assert.rejects(dhcp.setRelayVlan(s, 20, true), /refused every form/);
  const oid = dhcp.RELAY_LIST + '.3.1';
  assert.equal(Buffer.from(vals[oid][1]).toString('hex'), Buffer.from(sample()[oid][1]).toString('hex'));
});

test('the relay writes refuse what the switch would not take', async () => {
  const s = fakeSession(sample());
  await assert.rejects(dhcp.addRelayServer(s, '300.1.1.1'), /IPv4 address/);
  await assert.rejects(dhcp.addRelayServer(s, '255.255.255.255'), /single host/);
  await assert.rejects(dhcp.addRelayServer(s, '0.0.0.1'), /single host/);
  await assert.rejects(dhcp.setRelayVlan(s, 4095, true), /vlan must be/);
  assert.equal(s.sets.length, 0);
});
