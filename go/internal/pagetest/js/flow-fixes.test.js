'use strict';
// The fixes from the flow audit that are logic, not layout: Find ranks the
// page a word names above a page that only mentions it, an armed button
// always reads "Tap again to <what it does>", and a shut down shows in the
// port's row from the switch's own answer.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

/** One top-level function from a source file, by name. */
function fnSrc(src, name) {
  const a = src.indexOf('  function ' + name + '(');
  assert.ok(a >= 0, name);
  const end = src.indexOf('\n  }\n', a);
  return src.slice(a, end + 4);
}

test('Find puts the page a word names first, and knows everyday words', () => {
  const pages = read('36-pages.js');
  const ctx = vm.createContext({});
  vm.runInContext(fnSrc(pages, 'findMatches'), ctx);
  const all = [
    { label: 'DHCP Snooping/Relay', where: 'Configure, IPv4 Configuration', words: 'option 82 helper' },
    { label: 'Ping', where: 'Maintain, Diagnostics', words: 'reach test' },
    { label: 'Mapping', where: 'Somewhere' },
    { label: 'Firmware Operations', where: 'Maintain, File Management', words: 'upgrade update image software version' },
    { label: 'Name, location and contact', where: 'The switch', words: 'hostname system name rename identity' }
  ];
  const first = (q) => (ctx.findMatches(all, q)[0] || {}).label;
  assert.equal(first('ping'), 'Ping');
  assert.equal(first('upgrade'), 'Firmware Operations');
  assert.equal(first('rename'), 'Name, location and contact');
  assert.equal(first('host name'), 'Name, location and contact');
  assert.equal(first('ping vlan'), undefined, 'no guess when nothing holds every word');
  assert.equal(first('firm op'), 'Firmware Operations');
  // A page that only holds the letters inside a word comes after the page named for it.
  assert.deepEqual(Array.from(ctx.findMatches(all, 'ping'), (x) => x.label), ['Ping', 'DHCP Snooping/Relay', 'Mapping']);
});

test('an armed button reads "Tap again to <what it does>"', () => {
  const core = read('01-core.js');
  const ctx = vm.createContext({});
  vm.runInContext(fnSrc(core, 'tapAgainText'), ctx);
  assert.equal(ctx.tapAgainText('Delete'), 'Tap again to delete');
  assert.equal(ctx.tapAgainText('+ Add rule'), 'Tap again to add rule');
  assert.equal(ctx.tapAgainText('Reset to zero'), 'Tap again to reset to zero');
  assert.equal(ctx.tapAgainText('PoE off'), 'Tap again to PoE off');
  assert.equal(ctx.tapAgainText(''), 'Tap again to confirm');
  // No caller asks with a bare question any more.
  for (const f of fs.readdirSync(SRC).filter((n) => n.endsWith('.js'))) {
    const src = read(f);
    assert.ok(!/confirmText: '[^']*\?'/.test(src), f + ' asks with a question');
    assert.ok(!/confirmText: 'Tap again:/.test(src), f + ' puts the consequence on the button');
    assert.ok(!/'Confirm\?'/.test(src), f + ' says Confirm?');
  }
});

test('a shut down shows in the port’s row from the switch’s own answer', () => {
  const health = read('04-health.js');
  const seen = [];
  const s = { health: { interfaces: [{ index: 5, rlifPresentAdminStatus: { value: 1, display: 'up' }, rlifPresentOperStatus: { value: 1, display: 'up' } }] },
    panels: [], _portWatch: new Set([(ifx) => seen.push(ifx)]) };
  const repainted = [];
  const ctx = vm.createContext({ reconcilePanelInPlace: () => false, repaintPanel: (_s, k) => repainted.push(k) });
  vm.runInContext(fnSrc(health, 'portRowChanged') + fnSrc(health, 'adoptPortAdmin'), ctx);
  ctx.adoptPortAdmin(s, 5, { action: 'down', admin: 2, ifIndex: 5 });
  assert.equal(s.health.interfaces[0].rlifPresentAdminStatus.display, 'down');
  assert.equal(s.health.interfaces[0].rlifPresentOperStatus.display, 'down');
  assert.deepEqual(repainted, ['interfaces', 'frontpanel']);
  assert.deepEqual(seen, [5], 'the open popout is told');
  ctx.adoptPortAdmin(s, 5, { admin: 1 });
  assert.equal(s.health.interfaces[0].rlifPresentAdminStatus.display, 'up');
  // An answer with no admin state changes nothing.
  ctx.adoptPortAdmin(s, 5, {});
  assert.equal(seen.length, 2);
});

test('the port popout names the port’s description once, as the field to edit', () => {
  const bodies = read('11-panel-bodies.js');
  assert.ok(!/Description: dv\(r\.rlifPresentDescr\)/.test(bodies), 'the long name is not called its description');
  assert.match(bodies, /'Full name': dv\(r\.rlifPresentDescr\)/);
});
