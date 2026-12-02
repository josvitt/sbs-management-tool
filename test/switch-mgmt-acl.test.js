'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const { fakeSession } = require('./support/fake-snmp');
const acl = require('../switch-mgmt-acl');

const T = snmp.ObjectType;
const idx = (s) => s.length + '.' + Array.from(Buffer.from(s)).join('.');
const R = acl.RULES;

// Rows as the switch made them from configuration lines on .253 (probe of
// 2 Dec 2026): "permit ip-source 192.0.2.0 mask 255.255.255.0 service snmp"
// and "permit ip-source 2001:db8::/32 service ssh".
function switchRow(values, list, pri, c) {
  const o = (col) => R + '.' + col + '.' + idx(list) + '.' + pri;
  values[o(1)] = [T.OctetString, Buffer.from(list)];
  values[o(2)] = [T.Gauge, pri];
  values[o(3)] = [T.Gauge, 0];
  values[o(4)] = [T.Integer, c.type];
  values[o(5)] = [T.OctetString, Buffer.from(c.addr)];
  values[o(6)] = [T.IpAddress, c.mask];
  values[o(7)] = [T.Integer, c.service];
  values[o(8)] = [T.Integer, c.action];
  values[o(9)] = [T.Integer, 1];
  values[o(10)] = [T.Integer, c.prefix];
  values[o(11)] = [T.Gauge, c.port || 0];
}

// The switch's RowStatus: createAndGo makes the row active, destroy removes it.
function rowStatusHooks(values, refuse) {
  return {
    refuse,
    afterSet(vbs) {
      for (const v of vbs) {
        if (!v.oid.startsWith(R + '.9.')) continue;
        const tail = v.oid.slice((R + '.9.').length);
        if (v.value === 4) values[v.oid] = [T.Integer, 1];
        if (v.value === 6) for (const k of Object.keys(values)) if (k.startsWith(R + '.') && k.endsWith('.' + tail) && k.split('.').length === v.oid.split('.').length) delete values[k];
      }
    }
  };
}

test('readRules decodes the rows the switch made, IPv4 and IPv6', async () => {
  const values = {};
  switchRow(values, 'mgmt', 1, { type: 1, addr: [192, 0, 2, 0], mask: '255.255.255.0', service: 2, action: 0, prefix: 24 });
  switchRow(values, 'mgmt', 3, { type: 2, addr: [0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0], mask: '255.255.255.255', service: 5, action: 0, prefix: 32 });
  switchRow(values, 'mgmt', 4, { type: 1, addr: [0, 0, 0, 0], mask: '255.255.255.255', service: 3, action: 1, prefix: 32, port: 4 });
  const rules = await acl.readRules(fakeSession(values));
  assert.deepEqual(rules.map((r) => [r.priority, r.action, r.service, r.family, r.address, r.prefix, r.portIfIndex]), [
    [1, 'permit', 'snmp', 'ipv4', '192.0.2.0', 24, 0],
    [3, 'permit', 'ssh', 'ipv6', '2001:db8::', 32, 0],
    [4, 'deny', 'http', 'ipv4', '', null, 4]
  ]);
});

test('addRule sends every column and createAndGo in one PDU, as the switch took it', async () => {
  const values = {};
  switchRow(values, 'mgmt', 1, { type: 1, addr: [192, 0, 2, 0], mask: '255.255.255.0', service: 2, action: 0, prefix: 24 });
  values[acl.ENABLE] = [T.Integer, 2];
  values[acl.ACTIVE] = [T.OctetString, Buffer.from('')];
  const s = fakeSession(values, rowStatusHooks(values));
  const r = await acl.addRule(s, 'mgmt', { action: 'deny', service: 'telnet', address: '198.51.100.0/25', portIfIndex: 4 }, '192.0.2.10');
  assert.equal(r.priority, 2);
  assert.equal(s.sets.length, 1);
  const o = (c) => R + '.' + c + '.' + idx('mgmt') + '.2';
  assert.deepEqual(s.sets[0].map((v) => [v.oid, v.type]), [
    [o(3), T.Gauge], [o(4), T.Integer], [o(5), T.OctetString], [o(6), T.IpAddress], [o(7), T.Integer],
    [o(8), T.Integer], [o(10), T.Integer], [o(11), T.Gauge], [o(9), T.Integer]]);
  assert.deepEqual(s.sets[0].map((v) => v.value).filter((v, i) => i !== 2), [0, 1, '255.255.255.128', 1, 1, 25, 4, 4]);
  assert.deepEqual(Array.from(values[o(5)][1]), [198, 51, 100, 0]);
});

test('addRule: any address is the all-zero address with mask 255.255.255.255 and prefix 32', async () => {
  const values = { [acl.ENABLE]: [T.Integer, 2] };
  const s = fakeSession(values, rowStatusHooks(values));
  await acl.addRule(s, 'open', { action: 'permit', service: 'any' }, '192.0.2.10');
  const o = (c) => R + '.' + c + '.' + idx('open') + '.1';
  assert.deepEqual(Array.from(values[o(5)][1]), [0, 0, 0, 0]);
  assert.equal(values[o(6)][1], '255.255.255.255');
  assert.equal(values[o(10)][1], 32);
});

test('addRule: a refused row is undone and reported', async () => {
  const values = { [acl.ENABLE]: [T.Integer, 2] };
  const s = fakeSession(values, rowStatusHooks(values, () => 'WrongValue'));
  await assert.rejects(acl.addRule(s, 'x', { action: 'permit', service: 'ssh', address: '192.0.2.1' }, '192.0.2.10'), /did not add the rule.*WrongValue/);
});

test('the list in use may not be changed to deny this app', async () => {
  const values = {};
  switchRow(values, 'mgmt', 1, { type: 1, addr: [192, 0, 2, 0], mask: '255.255.255.0', service: 2, action: 0, prefix: 24 });
  values[acl.ENABLE] = [T.Integer, 1];
  values[acl.ACTIVE] = [T.OctetString, Buffer.from('mgmt')];
  const s = fakeSession(values, rowStatusHooks(values));
  // Removing the only rule that lets the app in.
  await assert.rejects(acl.deleteRule(s, 'mgmt', 1, '192.0.2.10'), /stop this app reaching the switch/);
  // A deny ahead of it.
  await assert.rejects(acl.addRule(s, 'mgmt', { action: 'deny', service: 'snmp', address: '192.0.2.10', priority: 0 }, '192.0.2.10'), /priority must be/);
  values[R + '.9.' + idx('mgmt') + '.1'] = [T.Integer, 1];
  switchRow(values, 'mgmt', 5, { type: 1, addr: [192, 0, 2, 0], mask: '255.255.255.0', service: 2, action: 0, prefix: 24 });
  delete values[R + '.9.' + idx('mgmt') + '.1'];
  for (const k of Object.keys(values)) if (k.endsWith('.' + idx('mgmt') + '.1')) delete values[k];
  await assert.rejects(acl.addRule(s, 'mgmt', { action: 'deny', service: 'any', address: '192.0.2.0/28', priority: 2 }, '192.0.2.10'), /stop this app/);
  assert.equal(s.sets.length, 0);
  // The list in use may not be deleted.
  await assert.rejects(acl.deleteList(s, 'mgmt'), /in use/);
  // Another list is not guarded.
  await acl.addRule(s, 'spare', { action: 'deny', service: 'any' }, '192.0.2.10');
});

test('permitsApp: first match wins, no match denies, a port-bound permit does not count', () => {
  const r = (priority, action, service, address, prefix, portIfIndex) => ({ priority, action, service, family: address.includes(':') ? 'ipv6' : 'ipv4', address, prefix, portIfIndex: portIfIndex || 0, ifIndex: 0 });
  assert.equal(acl.permitsApp([r(1, 'permit', 'snmp', '192.0.2.0', 24)], '192.0.2.10'), true);
  assert.equal(acl.permitsApp([r(1, 'deny', 'any', '192.0.2.10', 32), r(2, 'permit', 'any', '', null)], '192.0.2.10'), false);
  assert.equal(acl.permitsApp([r(1, 'permit', 'ssh', '', null)], '192.0.2.10'), false);
  assert.equal(acl.permitsApp([r(1, 'permit', 'any', '', null, 4)], '192.0.2.10'), false);
  assert.equal(acl.permitsApp([r(1, 'permit', 'any', '2001:db8::', 32)], '192.0.2.10'), false);
  assert.equal(acl.permitsApp([r(1, 'permit', 'any', '2001:db8::', 32)], '2001:db8::5'), true);
});

test('deleteList destroys every rule and checks they are gone', async () => {
  const values = { [acl.ENABLE]: [T.Integer, 2], [acl.ACTIVE]: [T.OctetString, Buffer.from('')] };
  switchRow(values, 'old', 1, { type: 1, addr: [0, 0, 0, 0], mask: '255.255.255.255', service: 0, action: 0, prefix: 32 });
  switchRow(values, 'old', 2, { type: 1, addr: [0, 0, 0, 0], mask: '255.255.255.255', service: 1, action: 1, prefix: 32 });
  const s = fakeSession(values, rowStatusHooks(values));
  assert.deepEqual(await acl.deleteList(s, 'old'), { deleted: 'old', rules: 2 });
  assert.deepEqual(s.sets.map((p) => p[0].value), [6, 6]);
});

test('checkRule refuses a bad address, prefix or service before anything is sent', () => {
  assert.throws(() => acl.checkRule({ action: 'permit', address: '300.1.1.1' }), /not a valid/);
  assert.throws(() => acl.checkRule({ action: 'permit', address: '192.0.2.0/33' }), /prefix length/);
  assert.throws(() => acl.checkRule({ action: 'permit', service: 'ftp' }), /service must be/);
  assert.throws(() => acl.checkRule({ action: 'allow' }), /permit or deny/);
});

test('setActiveList: the name, then enable, each its own PDU; refused if it would deny this app', async () => {
  const values = { [acl.ENABLE]: [T.Integer, 2], [acl.ACTIVE]: [T.OctetString, Buffer.from('')] };
  switchRow(values, 'mgmt', 1, { type: 1, addr: [192, 0, 2, 0], mask: '255.255.255.0', service: 2, action: 0, prefix: 24 });
  switchRow(values, 'tight', 1, { type: 1, addr: [198, 51, 100, 0], mask: '255.255.255.0', service: 0, action: 0, prefix: 24 });
  const s = fakeSession(values, rowStatusHooks(values));
  await assert.rejects(acl.setActiveList(s, 'tight', '192.0.2.10'), /stop this app/);
  await assert.rejects(acl.setActiveList(s, 'nope', '192.0.2.10'), /no list called/);
  assert.equal(s.sets.length, 0);
  assert.deepEqual(await acl.setActiveList(s, 'mgmt', '192.0.2.10'), { active: 'mgmt', enabled: true });
  assert.deepEqual(s.sets.map((p) => p.map((v) => [v.oid, v.value])), [[[acl.ACTIVE, 'mgmt']], [[acl.ENABLE, 1]]]);
  await acl.setActiveList(s, '', '192.0.2.10');
  assert.deepEqual(s.sets.slice(2).map((p) => p.map((v) => [v.oid, v.value])), [[[acl.ACTIVE, '']], [[acl.ENABLE, 2]]]);
});
