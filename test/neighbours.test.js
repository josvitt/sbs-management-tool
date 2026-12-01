'use strict';

// Which CDP/LLDP neighbours are switches. Only those (and the spanning-tree
// root port) mark a port as facing another switch: phones and access points
// bridge too and used to count.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('path');
const { lldpKind, cdpKind } = require('../health');
const { replayAgent } = require('../scripts/lib/replay');

test('LLDP capabilities name what the neighbour is, enabled before supported', () => {
  assert.equal(lldpKind({ value: '28 00' }), 'switch');          // bridge + router
  assert.equal(lldpKind({ value: '08 00' }), 'router');
  assert.equal(lldpKind(undefined, { value: '24 00' }), 'phone'); // bridge + telephone
  assert.equal(lldpKind({ value: '30 00' }), 'access point');   // bridge + WLAN AP
  assert.equal(lldpKind({ value: '(' }), 'switch');              // 0x28 shown as text
  assert.equal(lldpKind({ value: '01 00' }), 'station');
  assert.equal(lldpKind(undefined, undefined), '');
});

test('CDP capabilities: switch, router, phone', () => {
  assert.equal(cdpKind({ value: '00 00 00 28' }), 'switch');
  assert.equal(cdpKind({ value: '00 00 00 01' }), 'router');
  assert.equal(cdpKind({ value: '00 00 04 90' }), 'phone');
  assert.equal(cdpKind({ value: '00 00 00 10' }), 'station');
});

test('on a recorded switch, the two phones are phones and the uplink is a switch', async () => {
  const fx = require(path.join(__dirname, 'fixtures', 'live', 'switch-253-agent.json'));
  const out = await replayAgent(fx.varbinds, 'switch-253');
  const kinds = out.health.lldp.map((r) => r.localPort.value + ':' + r.kind.value).sort();
  assert.deepEqual(kinds, ['1:phone', '24:switch', '2:phone']);
});
