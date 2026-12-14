'use strict';

// The Port Settings link fields the interface editor writes
// (public/src/07-ports.js): Auto Advertisement as AutoNegCapabilitiesBits,
// and one SET per changed field.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');
const plain = (x) => JSON.parse(JSON.stringify(x));

function load() {
  const ctx = {};
  vm.createContext(ctx);
  const ports = read('07-ports.js');
  const code = ports.slice(ports.indexOf("  // The Port Settings page's link fields"), ports.indexOf("  // Fetch this one port's physical settings"));
  return vm.runInContext(code + '\n;({ bitsOfHex, hexOfBits, advertiseHex, advertiseWords, linkSettingsSteps, LINK_OIDS })', ctx);
}

test('the advertisement .253 holds reads back as Max Capability, and Max writes it again', () => {
  const api = load();
  // swIfPortCapabilities 3d0000 (10/100 half and full, 1000 full) and the
  // admin value bd0000 (the same with the default bit) on a copper port.
  assert.equal(api.advertiseWords('bd 00 00'), 'Max Capability');
  assert.equal(api.advertiseHex(true, null, '3d0000'), 'bd0000');
  // The operational value of a port with no link is the unknown bit alone.
  assert.equal(api.advertiseWords('400000'), 'not known while the link is down');
  assert.equal(api.advertiseWords('000000'), 'none');
});

test('chosen speeds are their bits only, three bytes long', () => {
  const api = load();
  // 100 Full (bit 5) and 1000 Full (bit 7): 0000 0101.
  assert.equal(api.advertiseHex(false, new Set([5, 7]), '3d0000'), '050000');
  assert.equal(api.advertiseWords('050000'), '100 Full, 1000 Full');
  // 2500 Full is bit 10, in the second byte.
  assert.equal(api.advertiseHex(false, new Set([10]), '3d2000'), '002000');
  assert.deepEqual(plain(Array.from(api.bitsOfHex('bd0000')).sort((a, b) => a - b)), [0, 2, 3, 4, 5, 7]);
});

test('only what changed is sent, one varbind a step, the advertisement as hex', () => {
  const api = load();
  const was = { linkTrap: 1, msPref: 2, backPressure: 2, advertise: 'bd0000' };
  assert.deepEqual(plain(api.linkSettingsSteps(4, was, Object.assign({}, was))), []);
  const steps = plain(api.linkSettingsSteps(4, was, { linkTrap: 2, msPref: 1, backPressure: 2, advertise: '050000' }));
  assert.deepEqual(steps, [
    ['linkTrap', { oid: api.LINK_OIDS.linkTrap + '.4', type: 'Integer', value: 2 }],
    ['msPref', { oid: api.LINK_OIDS.msPref + '.4', type: 'Integer', value: 1 }],
    ['advertise', { oid: api.LINK_OIDS.advertise + '.4', type: 'OctetString', valueHex: '050000' }]
  ]);
  // A field the port did not report (null) is never sent.
  assert.deepEqual(plain(api.linkSettingsSteps(4, was, { linkTrap: null, backPressure: 1 })).map((x) => x[0]), ['backPressure']);
});
