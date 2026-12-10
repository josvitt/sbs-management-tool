'use strict';
// The shared loader and write path of the server-side settings panels
// (SERVER_PANELS in public/src/16-flash-capture.js).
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
  const dirty = [];
  const ctx = {
    console, Date, Promise, setTimeout, clearTimeout,
    apiPost: async (url, payload) => { calls.push({ url, payload }); return { ok: true, body: reply(url, payload) }; },
    reconcilePanelInPlace: (s, p) => { repaints.push(p.key); return true; },
    repaintPanel: () => {},
    markConfigDirty: (s) => dirty.push(s.host),
    runButtonAction: async (btn, spec) => {
      const r = await spec.run();
      if (!spec.ok(r)) return { failed: spec.error(r) };
      if (spec.onApplied) spec.onApplied(r);
      if (spec.settle) await spec.settle(r);
      return r;
    }
  };
  vm.createContext(ctx);
  const api = vm.runInContext(read('16-flash-capture.js') + '\n;({ SERVER_PANELS, panelLoad, panelWrite, panelWriteAll })', ctx);
  const s = { host: '10.0.0.2', target: { host: '10.0.0.2' },
    panels: Object.keys(api.SERVER_PANELS).concat('routing').map((key) => ({ kind: 'builtin', key, _body: {} })) };
  return { api, s, calls, repaints, dirty };
}

test('every settings panel loads from its own endpoint into its own state and reconciles itself', async () => {
  const { api, s, calls, repaints } = load((url) => ({ from: url }));
  for (const [key, def] of Object.entries(api.SERVER_PANELS)) {
    const a = api.panelLoad(s, key);
    assert.equal(api.panelLoad(s, key), a, key + ': one read at a time');
    await a;
    assert.equal(s[def.state].data.from, def.url);
  }
  assert.deepEqual(calls.map((c) => c.url), Object.values(api.SERVER_PANELS).map((d) => d.url));
  // A part reconciles the panel that shows it (PART_OF): IPv6 is IP addressing's.
  assert.deepEqual(repaints, Object.keys(api.SERVER_PANELS).map((k) => ({ ipv6: 'routing' })[k] || k));
});

test('a write marks the config unsaved and re-reads its panel; only setting the clock does not', async () => {
  const { api, s, calls, dirty } = load((url) => (url.endsWith('/status') ? {} : { ok: true }));
  await api.panelWrite('qos', null, s, '/api/qos/mode', { mode: 'basic' }, 'Set mode');
  assert.deepEqual(calls.map((c) => c.url), ['/api/qos/mode', '/api/qos/status']);
  assert.equal(calls[0].payload.mode, 'basic');
  assert.deepEqual(dirty, ['10.0.0.2']);
  await api.panelWrite('system', null, s, '/api/system/clock', { now: 1 }, 'Set the clock');
  assert.deepEqual(dirty, ['10.0.0.2']);
  await api.panelWrite('system', null, s, '/api/system/pnp', { on: false }, 'Turn off Plug and Play');
  assert.deepEqual(dirty, ['10.0.0.2', '10.0.0.2']);
  assert.equal(s.writeBusy, false);
});

test('several writes stop at the first refusal and report it', async () => {
  const { api, s, calls, dirty } = load((url) => (url === '/api/qos/b' ? { ok: false, error: 'refused' } : { ok: true }));
  const r = await api.panelWriteAll('qos', null, s, [['/api/qos/a', {}], ['/api/qos/b', {}], ['/api/qos/c', {}]], 'Apply');
  assert.deepEqual(r, { failed: 'refused' });
  assert.deepEqual(calls.map((c) => c.url), ['/api/qos/a', '/api/qos/b']);
  assert.deepEqual(dirty, []);
  assert.equal(s.writeBusy, false);
});

test('no settings panel keeps a loader or write helper of its own', () => {
  for (const f of ['26-maint.js', '27-system.js', '28-port-features.js', '29-stp-settings.js', '30-switch-security.js', '31-ipv6-addressing.js', '32-qos.js']) {
    assert.doesNotMatch(read(f), /function \w+(Load|Write|WriteAll|Loaded)\(/, f);
    assert.doesNotMatch(read(f), /sidePost\('\/api\/\w+\/status'/, f);
  }
});
