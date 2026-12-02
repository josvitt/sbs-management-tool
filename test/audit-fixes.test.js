'use strict';
// The fixes from the v2.10.2 audit that no other test file covers: the port
// routes (admin state checked, a PoE on/off left unsaved), the OPC export
// experiments gone, and the page's lock-out and cleartext rules.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const http = require('http');
const vm = require('vm');
const express = require('express');
const snmp = require('net-snmp');
const core = require('../snmp-core');
const configFetch = require('../config-fetch');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

// A switch that answers every GET with `value` and records every SET.
function fakeSwitch(value) {
  const sets = [];
  core.setSessionFactory(() => ({
    on() {}, close() {},
    get(oids, cb) { cb(null, oids.map((oid) => ({ oid, type: snmp.ObjectType.Integer, value }))); },
    set(vbs, cb) { sets.push(vbs.map((v) => ({ oid: v.oid, value: v.value }))); cb(null, vbs); }
  }));
  return sets;
}

async function withApp(register, fn) {
  const app = express();
  app.use(express.json());
  register(app);
  const server = http.createServer(app);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const post = (url, body) => fetch('http://127.0.0.1:' + server.address().port + url, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
  }).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }));
  try { await fn(post); } finally { server.close(); core.setSessionFactory(null); }
}

test('port admin takes only up or down, on a real interface number', async () => {
  const sets = fakeSwitch(1);
  await withApp(require('../routes/ports'), async (post) => {
    const target = { host: '10.9.9.1', community: 'x' };
    assert.equal((await post('/api/port/admin', { target, ifIndex: 3, action: 'sideways' })).status, 400);
    assert.equal((await post('/api/port/admin', { target, ifIndex: 'abc', action: 'down' })).status, 400);
    assert.equal(sets.length, 0, 'nothing was written');
    const r = await post('/api/port/admin', { target, ifIndex: 3, action: 'down' });
    assert.equal(r.status, 200);
    assert.deepEqual(sets, [[{ oid: '1.3.6.1.2.1.2.2.1.7.3', value: 2 }]]);
  });
});

test('turning PoE off is left unsaved; only a bounce is saved again', async () => {
  fakeSwitch(1);   // the config reads as saved before the change
  const saved = [];
  const real = configFetch.copyConfig;
  configFetch.copyConfig = async () => { saved.push(true); return { ok: true }; };
  try {
    await withApp(require('../routes/ports'), async (post) => {
      const r = await post('/api/port/poe', { target: { host: '10.9.9.2', community: 'x' }, port: 4, action: 'off' });
      assert.equal(r.status, 200);
      assert.equal(r.body.configRestored, null);
      assert.equal(saved.length, 0, 'a PoE off is not saved to startup');
    });
  } finally { configFetch.copyConfig = real; }
});

test('the OPC export experiments and the diagnostic dump are gone', () => {
  const routes = fs.readFileSync(path.join(__dirname, '..', 'routes', 'opc.js'), 'utf8');
  assert.doesNotMatch(routes, /export-to-flash|\/api\/opc\/diag/);
  const opc = require('../opc');
  for (const k of ['planExport', 'planCwTrigger', 'actionRowOids']) assert.equal(opc[k], undefined, k);
});

// ---- the page ----

function fnSource(file, name) {
  const src = read(file);
  const at = src.indexOf('function ' + name + '(');
  assert.ok(at > -1, name + ' in ' + file);
  let depth = 0;
  for (let i = src.indexOf('{', at); i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}' && --depth === 0) return src.slice(at, i + 1);
  }
  throw new Error('unbalanced ' + name);
}

test('privacy is judged from the methods the target names, as the server does', () => {
  const ctx = { el: (t, c, text) => ({ text }) };
  vm.createContext(ctx);
  vm.runInContext(fnSource('01-core.js', 'sessionHasPrivacy') + fnSource('01-core.js', 'cleartextWarning'), ctx);
  const s = (target) => ({ target });
  assert.equal(ctx.sessionHasPrivacy(s({ version: '3', v3: { authProtocol: 'sha', privProtocol: 'aes128' } })), true);
  assert.equal(ctx.sessionHasPrivacy(s({ version: '3', v3: { authProtocol: 'sha', privProtocol: 'none' } })), false);
  assert.equal(ctx.sessionHasPrivacy(s({ version: '3', v3: { level: 'authPriv' } })), true);
  assert.equal(ctx.sessionHasPrivacy(s({ version: '2c', community: 'x' })), false);
  assert.match(ctx.cleartextWarning(s({ version: '2c' }), 'the community string').text, /the community string crosses/);
  assert.equal(ctx.cleartextWarning(s({ version: '3', v3: { privProtocol: 'aes128' } })), null);
  assert.match(read('17-snmp-config.js'), /cleartextWarning\(s, 'the community string'\)/);
});

test('ARP inspection on the management VLAN is locked until an uplink is trusted', () => {
  const src = read('30-switch-security.js');
  const ctx = {};
  vm.createContext(ctx);
  vm.runInContext(fnSource('30-switch-security.js', 'arpInspectsManagement') +
    src.slice(src.indexOf('const arpTrustsAnUplink'), src.indexOf(';', src.indexOf('const arpTrustsAnUplink')) + 1).replace('const ', 'var ') +
    fnSource('30-switch-security.js', 'arpLockReason') +
    'function managementVlan() { return 10; } function uplinkOf(s, ifx) { return ifx === 49 ? "core-sw" : null; }', ctx);
  const d = (arp) => ({ arp });
  // Turning it on for VLAN 10 with no trusted uplink: locked.
  assert.ok(ctx.arpLockReason({}, d({ enabled: true, vlans: [], trusted: [] }), { vlanOn: true }));
  // Turning it on globally while VLAN 10 is listed: locked.
  assert.ok(ctx.arpLockReason({}, d({ enabled: false, vlans: [{ vlan: 10 }], trusted: [5] }), { enabled: true }));
  // The uplink trusted: allowed.
  assert.equal(ctx.arpLockReason({}, d({ enabled: true, vlans: [], trusted: [49] }), { vlanOn: true }), null);
  // Another VLAN only: nothing to protect.
  assert.equal(ctx.arpLockReason({}, d({ enabled: false, vlans: [{ vlan: 20 }], trusted: [] }), { enabled: true }), null);
});

test('locking port security on an uplink is not offered', () => {
  const src = fnSource('28-port-features.js', 'buildPortFeatures');
  assert.match(src, /const uplink = uplinkOf\(s, ifx\);\s*if \(uplink && !sec0\.locked\) lock\.disabled = true;/);
});
