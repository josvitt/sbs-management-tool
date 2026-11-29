'use strict';
// Offline tests for the Flash files and Packet capture panels
// (public/src/16-flash-capture.js): their loaders against a fake local server,
// and their registration as keyed panels with their own Refresh.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

function load(reply) {
  const calls = [];
  const repaints = [];
  const ctx = {
    console, Date, Promise, setInterval: () => 1, clearInterval: () => {},
    document: { body: { contains: () => true } },
    apiPost: async (url, payload) => { calls.push(url); return { ok: true, body: reply(url, payload) }; },
    reconcilePanelInPlace: (s, p) => { repaints.push(p.key); return true; },
    repaintPanel: () => {}
  };
  vm.createContext(ctx);
  const api = vm.runInContext(read('16-flash-capture.js') + '\n;({ flashLoad, captureLoad, captureWrite })', ctx);
  const s = { target: { host: '10.0.0.2' }, panels: [{ kind: 'builtin', key: 'maint', _body: {} }, { kind: 'builtin', key: 'capture', _body: {} }] };
  return { api, s, calls, repaints };
}

test('flash loads its listing once at a time, keeps the highlight, and reconciles', async () => {
  const { api, s, calls, repaints } = load(() => ({ files: [{ name: 'a.pcap' }] }));
  const a = api.flashLoad(s, 'flash://a.pcap');
  const b = api.flashLoad(s);
  assert.equal(a, b);
  await a;
  assert.deepEqual(calls, ['/api/flash/list']);
  assert.equal(s._flash.data.files.length, 1);
  assert.equal(s._flash.highlight, 'a.pcap');
  // Flash files is a part of the Files and firmware panel (key maint).
  assert.deepEqual(repaints, ['maint']);
});

test('a failed listing is kept as an error, not as an empty list', async () => {
  const { api, s } = load(() => ({ error: 'timeout' }));
  await api.flashLoad(s);
  assert.equal(s._flash.data.error, 'timeout');
});

test('capture notes whether any capture is running, and a write clears writeBusy', async () => {
  const { api, s } = load((url) => (url === '/api/opc/list'
    ? { captures: [{ name: 'c1', stateText: 'active' }] } : { ok: false, error: 'busy' }));
  await api.captureLoad(s);
  assert.equal(s._capture.anyActive, true);
  const r = await api.captureWrite(s, '/api/opc/action', { name: 'c1', action: 'stop' });
  assert.equal(r.ok, false);
  assert.equal(r.error, 'busy');
  assert.equal(s.writeBusy, false);
});

test('both panels are keyed, no health table repaints them, and the old self-managed helpers are gone', () => {
  // Flash files paints as a part of Files and firmware (key maint).
  assert.match(read('06-panels.js'), /KEYED_PANELS = new Set\(\[[^\]]*'capture', 'maint'/);
  assert.match(read('11-panel-bodies.js'), /key === 'maint'\) \{ paintParts\(s, body, p, \[\['Firmware and reboot', paintMaintPanel\], \['Files on flash', paintFlashPanel\]\]\)/);
  assert.match(read('16-flash-capture.js'), /const PART_OF = \{ ipv6: 'routing', flash: 'maint' \}/);
  const health = read('04-health.js');
  assert.match(health, /snmpcfg: \[\],\s*capture: \[\]/);
  assert.doesNotMatch(health, /selfManagedRender|selfManagedReload/);
  const src = read('16-flash-capture.js');
  assert.doesNotMatch(src, /plainTable|selfManaged|clear\(body\);\n\s*if \(!s\.target\) \{\n/);
  assert.match(src, /mountInto\(body, s, p, 'flash:files'/);
  assert.match(src, /mountInto\(body, s, p, 'capture:list'/);
});

test('a panel that the snapshot already carries does not load on open (v1.6.0)', async () => {
  const { api, s, calls } = load(() => ({ files: [] }));
  const ctx2 = vm.createContext({ console, Date, Promise });
  // It reads the settings panels' table from 16-flash-capture.js.
  const fc = read('16-flash-capture.js');
  vm.runInContext(fc.slice(fc.indexOf('  const SERVER_PANELS = {'), fc.indexOf('\n  };\n', fc.indexOf('  const SERVER_PANELS = {')) + 5).replace('const SERVER_PANELS', 'var SERVER_PANELS'), ctx2);
  // adoptCollectedModules lives in 04-health.js; take just that function.
  const src = fs.readFileSync(path.join(SRC, '04-health.js'), 'utf8');
  const start = src.indexOf('  function adoptCollectedModules(s, body) {');
  const end = src.indexOf('\n  }\n', start) + 4;
  const adopt = vm.runInContext('(' + src.slice(start, end).replace('function adoptCollectedModules', 'function') + ')', ctx2);
  adopt(s, { collectedAt: new Date().toISOString(),
    flash: { ok: true, files: [{ name: 'startup-config' }] },
    captures: { ok: true, captures: [{ name: 'c1', stateText: 'active' }] } });
  assert.equal(s._flash.data.files[0].name, 'startup-config');
  assert.equal(s._capture.anyActive, true);
  // sideEnsure (the on-open load) now leaves it alone.
  const ensure = vm.runInContext(read('16-flash-capture.js') + '\n;sideEnsure', vm.createContext({ console, Date, Promise, setInterval: () => 1, clearInterval: () => {}, document: { body: { contains: () => true } }, apiPost: async (u) => { calls.push(u); return { ok: true, body: {} }; }, reconcilePanelInPlace: () => true, repaintPanel: () => {} }));
  ensure(s, s._flash, api.flashLoad);
  assert.deepEqual(calls, [], 'no listing fetched on open');
  // A live read made after the collection is kept over an older snapshot.
  s._flash.liveAt = Date.now() + 1000;
  adopt(s, { collectedAt: new Date().toISOString(), flash: { ok: true, files: [] } });
  assert.equal(s._flash.data.files.length, 1);
});
