'use strict';

// After a write, the server reads back only what was written (one GET) and
// works the modules out again from their last read (module-collection.js
// readBack), so a page opened after the write shows it.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const { setSessionFactory, buildSnmpSession } = require('../snmp-core');
const { recordedAgent } = require('../scripts/lib/snmp-recording');
const { collectModulesFor, readBack } = require('../module-collection');
const ports = require('../switch-ports');
const sys = require('../switch-system');

const rec = require('./fixtures/live/switch-253-agent.json');
const target = { host: '192.0.2.10', port: 161, version: '2c', community: 'public' };

// The recorded switch, writable, counting what it is asked; and the varbinds
// each SET sent, as the write listener hears them.
function recordedSwitch(t) {
  const counter = {};
  const sent = [];
  const agent = recordedAgent(rec.varbinds, { writable: true });
  setSessionFactory(() => {
    const s = agent.session(counter);
    const set = s.set;
    s.set = (vbs, cb) => set(vbs, (e, r) => { if (!e) sent.push(...vbs); cb(e, r); });
    return s;
  });
  t.after(() => setSessionFactory(null));
  return { counter, sent, reset: () => { for (const k of Object.keys(counter)) delete counter[k]; sent.length = 0; } };
}

async function write(fn) {
  const s = buildSnmpSession(target);
  try { return await fn(s); } finally { s.close(); }
}

test('a changed value is read back with one GET, and the module shows it', async (t) => {
  const sw = recordedSwitch(t);
  const raw = {};
  const before = await collectModulesFor(target, ['ports', 'system'], raw);
  assert.equal(before.ports.poe.find((p) => p.port === 3).priority, 'low');
  assert.ok(raw.ports && raw.system);

  sw.reset();
  await write((s) => ports.setPoe(s, 1, 3, { priority: 'high' }));
  const written = sw.sent.slice();
  sw.reset();
  const r = await readBack(target, written, raw);

  assert.deepEqual(sw.counter, { get: 1 }, 'the switch is asked one GET and nothing else');
  assert.equal(r.modules.ports.poe.find((p) => p.port === 3).priority, 'high');
  assert.equal(r.modules.ports.poe.find((p) => p.port === 4).priority, 'low');
  assert.equal(r.modules.system, undefined, 'a module that holds nothing written is left alone');
  assert.deepEqual(r.stale, []);
  const cell = r.cells.find((c) => c.column === 'pethPsePortPowerPriority');
  assert.equal(cell.index, '1.3');
  assert.equal(cell.value, 2);
  // The replayed read is kept, so the next write builds on it.
  assert.ok(r.raw.ports.varbinds.some(([oid, , v]) => oid === ports.PETH + '.7.1.3' && v === 2));
});

test('an added user changes which rows a read walks, so the module is read again', async (t) => {
  const sw = recordedSwitch(t);
  const raw = {};
  await collectModulesFor(target, ['system'], raw);
  sw.reset();
  await write((s) => sys.addUser(s, 'e2e-tech', 'Fine-pass7', 1));
  const written = sw.sent.slice();
  sw.reset();
  const r = await readBack(target, written, raw);
  // The replay would have to ask for rows the last read never asked for.
  assert.deepEqual(r.stale, ['system']);
  assert.equal(r.modules.system, undefined);
  assert.deepEqual(sw.counter, { get: 1 }, 'readBack itself asks one GET; the collector reads the module');
});

test('nothing written, nothing read', async (t) => {
  const sw = recordedSwitch(t);
  const r = await readBack(target, [], {});
  assert.deepEqual(sw.counter, {});
  assert.deepEqual(r, { cells: [], modules: {}, raw: {}, stale: [] });
});
