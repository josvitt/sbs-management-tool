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
  v[S.serverEnable] = int(2); v[S.serverExists] = int(1); v[S.serverMaxClients] = [T.Gauge, 1024]; v[S.serverActive] = [T.Gauge, 0];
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
  assert.deepEqual(r.server, { enabled: false, supported: true, maxClients: 1024, active: 0, pools: [], ranges: [], hosts: [] });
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

// The DHCP server rows .253 made from the CLI in probe run 2: a host pool
// (fixed address), a pool's parameters and an excluded range.
function served() {
  const v = sample();
  const H = (c) => dhcp.SRV_HOST + '.' + c + '.203.0.113.60';
  v[H(1)] = [T.IpAddress, '203.0.113.60']; v[H(2)] = [T.IpAddress, '255.255.255.0']; v[H(3)] = [T.OctetString, Buffer.from('02005e100001', 'hex')];
  v[H(4)] = int(1); v[H(6)] = int(1); v[H(8)] = [T.OctetString, Buffer.from('sbsp-host')]; v[H(10)] = int(1); v[H(12)] = int(2);
  const R = (c) => dhcp.SRV_RANGE + '.' + c + '.' + dhcp.nameIndex('203.0.113.200-203.0.113.210');
  v[R(2)] = [T.IpAddress, '203.0.113.200']; v[R(3)] = [T.IpAddress, '203.0.113.210']; v[R(4)] = [T.IpAddress, '255.255.255.255'];
  v[R(7)] = [T.Gauge, 11]; v[R(8)] = [T.Gauge, 0]; v[R(10)] = int(1);
  const P = (c) => dhcp.SRV_PARAMS + '.' + c + '.' + dhcp.nameIndex('sbsp-net');
  v[P(5)] = [T.OctetString, Buffer.from('203.0.113.1')]; v[P(7)] = [T.OctetString, Buffer.from('203.0.113.53')]; v[P(8)] = [T.OctetString, Buffer.from('sbsp.example')]; v[P(14)] = int(1);
  return v;
}

test('readDhcp reads the server\'s fixed addresses, pools and ranges', async () => {
  const r = await dhcp.readDhcp(fakeSession(served()));
  assert.deepEqual(r.server.hosts, [{ ip: '203.0.113.60', mask: '255.255.255.0', mac: '02:00:5e:10:00:01', name: 'sbsp-host', state: 'in use' }]);
  assert.deepEqual(r.server.pools, [{ name: 'sbsp-net', routers: '203.0.113.1', dns: '203.0.113.53', domain: 'sbsp.example' }]);
  assert.deepEqual(r.server.ranges, [{ name: '203.0.113.200-203.0.113.210', from: '203.0.113.200', to: '203.0.113.210', mask: '255.255.255.255', total: 11, free: 0 }]);
});

test('a fixed address is every writable column and createAndGo in one PDU, as .253 took it', async () => {
  const vals = sample();
  const s = fakeSession(vals, { afterSet(vbs, v) { for (const vb of vbs) if (vb.oid.startsWith(dhcp.SRV_HOST + '.10.')) { if (vb.value === 4) v[vb.oid] = int(1); if (vb.value === 6) delete v[vb.oid]; } } });
  await dhcp.addHost(s, { name: 'printer-1', ip: '192.0.2.60', mask: '255.255.255.0', mac: '02-00-5E-10-00-01' });
  await dhcp.removeHost(s, '192.0.2.60');
  assert.deepEqual(s.sets.map((vbs) => vbs.map((v) => short(v.oid))), [
    ['D.45.1.1.192.0.2.60', 'D.45.1.2.192.0.2.60', 'D.45.1.3.192.0.2.60', 'D.45.1.4.192.0.2.60', 'D.45.1.5.192.0.2.60', 'D.45.1.6.192.0.2.60',
      'D.45.1.8.192.0.2.60', 'D.45.1.9.192.0.2.60', 'D.45.1.13.192.0.2.60', 'D.45.1.10.192.0.2.60'],
    ['D.45.1.10.192.0.2.60']]);
  assert.deepEqual(s.sets[0].map((v) => v.value).slice(-1), [4]);
});

test('the server is not turned on while relay is on, and bad fixed addresses are refused', async () => {
  const s = fakeSession(sample());
  await assert.rejects(dhcp.setServer(s, true), /Turn DHCP relay off first/);
  await assert.rejects(dhcp.addHost(s, { name: 'bad name', ip: '192.0.2.60', mac: '02:00:5e:10:00:01' }), /name must be/);
  await assert.rejects(dhcp.addHost(s, { name: 'pc', ip: '192.0.2.60', mac: '01:00:5e:10:00:01' }), /single device/);
  await assert.rejects(dhcp.addHost(s, { name: 'pc', ip: '192.0.2.60', mask: '255.0.255.0', mac: '02:00:5e:10:00:01' }), /network mask/);
  assert.equal(s.sets.length, 0);
  await dhcp.setServer(s, false);
  assert.deepEqual(s.sets.map((vbs) => vbs.map((v) => short(v.oid) + '=' + v.value)), [['D.30.0=2']]);
});
