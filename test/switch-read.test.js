'use strict';
// The shared SNMP read helpers (switch-read.js) and the rule that the switch
// modules use them and snmp-write.js instead of keeping copies.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const snmp = require('net-snmp');
const { fakeSession } = require('./support/fake-snmp');
const R = require('../switch-read');

const T = snmp.ObjectType;

test('getScalars names each value and leaves a missing one undefined, in chunks when asked', async () => {
  const sess = fakeSession({ '1.3.6.1.2.1.1.5.0': [T.OctetString, Buffer.from('sw1\0')], '1.3.6.1.2.1.1.3.0': [T.TimeTicks, 42] });
  const map = { name: '1.3.6.1.2.1.1.5.0', up: '1.3.6.1.2.1.1.3.0', none: '1.3.6.1.2.1.1.9.0' };
  const out = await R.getScalars(sess, map, 2);
  assert.equal(R.text(out.name), 'sw1');
  assert.equal(R.num(out.up), 42);
  assert.equal(out.none, undefined);
  assert.equal(sess.asked.length, 3);
});

test('the value converters keep a missing answer apart from a false or zero one', () => {
  assert.equal(R.num(undefined), null);
  assert.equal(R.num(0), 0);
  assert.equal(R.truth(undefined), null);
  assert.equal(R.truth(1), true);
  assert.equal(R.truth(2), false);
  assert.equal(R.text(null), '');
});

test('no module keeps its own copy of the shared SNMP helpers', () => {
  const root = path.join(__dirname, '..');
  const files = fs.readdirSync(root).filter((f) => f.endsWith('.js') && !['snmp-write.js', 'switch-read.js'].includes(f));
  for (const f of files) {
    const src = fs.readFileSync(path.join(root, f), 'utf8');
    assert.doesNotMatch(src, /^function setVarbinds\(/m, f + ' copies setVarbinds');
    assert.doesNotMatch(src, /^function (checkVlan|checkIf|checkIfIndex)\(/m, f + ' copies a VLAN or ifIndex check');
    assert.doesNotMatch(src, /^function getChunk\(|^async function getScalars\(|^async function walkSubtree\(/m, f + ' copies a read helper');
  }
  for (const f of fs.readdirSync(path.join(root, 'routes')).filter((x) => x.endsWith('.js'))) {
    const src = fs.readFileSync(path.join(root, 'routes', f), 'utf8');
    assert.doesNotMatch(src, /^function needTarget\(|^async function withSession\(/m, 'routes/' + f + ' copies a route helper');
  }
});
