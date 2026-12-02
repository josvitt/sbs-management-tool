'use strict';

// The shared switch-test kit (scripts/lib/switch-test-kit.js), offline: every
// supervised switch test is built on it rather than its own copy, and the kit
// keeps the community out of what it prints, reads raw values, puts them back
// exactly, and writes the results file the scripts always wrote.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const snmp = require('net-snmp');
const core = require('../snmp-core');
const { fakeSession } = require('./support/fake-snmp');
const { createKit, bitOf } = require('../scripts/lib/switch-test-kit');

const T = snmp.ObjectType;
const SCRIPTS = path.join(__dirname, '..', 'scripts');
const scripts = fs.readdirSync(SCRIPTS).filter((f) => /^switch-test.*\.js$/.test(f));

test('every switch test uses the kit and keeps no copy of its pieces', () => {
  assert.ok(scripts.length >= 16, scripts.length + ' scripts');
  for (const f of scripts) {
    const src = fs.readFileSync(path.join(SCRIPTS, f), 'utf8');
    assert.match(src, /require\('\.\/lib\/switch-test-kit'\)/, f + ' requires the kit');
    assert.match(src, /\bcreateKit\(\{ name: '[a-z0-9-]*', host, community, outDir\b/, f + ' makes one kit');
    for (const [what, re] of [
      ['its own log', /const lines = \[\]/],
      ['its own results list', /results\.push\(/],
      ['its own app server', /createServer\(/],
      ['its own results file', /writeFileSync\(/],
      ['its own SNMP session', /buildSnmpSession\((kit\.)?target\)/],
      ['its own port 3000 check', /port: 3000/]
    ]) assert.doesNotMatch(src, re, f + ' has ' + what);
  }
});

function withFake(values, fn) {
  const sess = fakeSession(values);
  core.setSessionFactory(() => sess);
  return Promise.resolve(fn(sess)).finally(() => core.setSessionFactory(null));
}

// Run finish with process.exit caught; resolves with the exit code.
function finishCode(kit, opts) {
  return new Promise((resolve) => {
    const exit = process.exit;
    process.exit = (code) => { process.exit = exit; resolve(code); };
    kit.finish(null, opts);
  });
}
function quiet(fn) {
  const log = console.log;
  console.log = () => {};
  return Promise.resolve().then(fn).finally(() => { console.log = log; });
}

test('the target takes the script\'s timeout and retries, else 5000 ms and 1', () => {
  assert.deepEqual(createKit({ name: 'x', host: '192.0.2.1', community: 'test-comm' }).target,
    { host: '192.0.2.1', port: 161, version: '2c', community: 'test-comm', timeout: 5000, retries: 1 });
  const t = createKit({ name: 'x', host: '192.0.2.1', community: 'test-comm', timeout: 10000, retries: 0 }).target;
  assert.equal(t.timeout, 10000);
  assert.equal(t.retries, 0);
});

test('the community never reaches a printed line', () => quiet(() => {
  const kit = createKit({ name: 'x', host: '192.0.2.1', community: 's3cret-comm' });
  kit.say('target was ' + JSON.stringify(kit.target));
  kit.check('a step', false, 'error mentions s3cret-comm');
  assert.ok(kit.lines.every((l) => !l.includes('s3cret-comm')), kit.lines.join('\n'));
  assert.match(kit.lines[1], /^\[\d\d:\d\d:\d\d\] FAIL a step: error mentions <C>$/);
}));

test('raw reads keep type and bytes, and putBack sets exactly what was read', () => withFake({
  '1.3.6.1.2.1.1.5.0': [T.OctetString, Buffer.from('sw1')],
  '1.3.6.1.2.1.31.1.1.1.18.4': [T.OctetString, Buffer.from('desk')],
  '1.3.6.1.2.1.31.1.1.1.18.5': [T.OctetString, Buffer.from('')],
  '1.3.6.1.4.1.9.6.1.101.43.1.1.14.4': [T.Integer, 2]
}, async (sess) => {
  const kit = createKit({ name: 'x', host: '192.0.2.1', community: 'test-comm' });
  const [name, missing] = await kit.get(['1.3.6.1.2.1.1.5.0', '1.3.6.1.2.1.1.6.0']);
  assert.equal(name.type, T.OctetString);
  assert.equal(name.value.toString(), 'sw1');
  assert.ok(missing.error, 'a missing object has error set');
  assert.equal(await kit.text('1.3.6.1.2.1.1.5.0'), 'sw1');
  assert.equal(await kit.num('1.3.6.1.4.1.9.6.1.101.43.1.1.14.4'), 2);
  const rows = await kit.walk('1.3.6.1.2.1.31.1.1.1.18');
  assert.deepEqual(rows.map((r) => r.oid), ['1.3.6.1.2.1.31.1.1.1.18.4', '1.3.6.1.2.1.31.1.1.1.18.5']);

  const before = await kit.snapshot({ objects: ['1.3.6.1.4.1.9.6.1.101.43.1.1.14.4'], tables: ['1.3.6.1.2.1.31.1.1.1.18'] });
  assert.deepEqual(kit.differences(before, before), []);
  const after = Object.assign({}, before, { '1.3.6.1.2.1.31.1.1.1.18.4': { type: T.OctetString, value: Buffer.from('test') } });
  assert.equal(kit.differences(before, after).length, 1);
  assert.deepEqual(await kit.putBack(before, ['1.3.6.1.2.1.31.1.1.1.18.4']), []);
  assert.deepEqual(sess.sets, [[{ oid: '1.3.6.1.2.1.31.1.1.1.18.4', type: T.OctetString, value: 'desk' }]]);
}));

test('finish writes the results file the scripts always wrote, and the exit code says how it went', () => quiet(async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'kit-'));
  try {
    const a = createKit({ name: 'qos', host: '192.0.2.1', community: 'test-comm', outDir: dir });
    a.check('one', true);
    assert.equal(await finishCode(a), 0);
    const text = fs.readFileSync(path.join(dir, 'switch-test-qos-192.0.2.1.txt'), 'utf8');
    assert.match(text, /ALL 1 CHECKS PASSED/);
    assert.match(text, /Nothing was saved to startup/);

    // switch-test.js keeps its name without an area: switch-test-<address>.txt.
    const b = createKit({ name: '', host: '192.0.2.1', community: 'test-comm', outDir: dir });
    b.check('one', true);
    assert.equal(await finishCode(b, { closing: 'NOT RESTORED', ok: false, note: 'The configuration was not saved.' }), 1);
    const tb = fs.readFileSync(path.join(dir, 'switch-test-192.0.2.1.txt'), 'utf8');
    assert.match(tb, /ALL 1 CHECKS PASSED\n.*NOT RESTORED\n.*The configuration was not saved\./);

    const c = createKit({ name: 'maint', host: '192.0.2.1', community: 'test-comm' });
    c.check('one', false);
    assert.equal(await finishCode(c, { closing: 'RESTORED OK', note: null }), 1);
    assert.ok(!c.lines.some((l) => /Nothing was saved/.test(l)), 'note: null leaves the note out');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}));

test('bitOf reads a PortList bit, bit 1 the top bit of byte 0', () => {
  assert.equal(bitOf('80', 1), true);
  assert.equal(bitOf('80', 2), false);
  assert.equal(bitOf('0010', 12), true);
  assert.equal(bitOf('', 1), false);
});
