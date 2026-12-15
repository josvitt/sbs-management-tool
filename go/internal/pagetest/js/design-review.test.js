'use strict';
// The fixes from the v2.2 design review: one judgement per fact (a PoE
// "fault" counts only with no link, the same on the front panel, the PoE
// reading and the server), the uplink's shutdown says its consequence in
// words, settings pages carry no fact strip that repeats their cards, and
// Versions is its own view.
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

function shellContext() {
  const shell = read('33-shell.js');
  const ctx = vm.createContext({
    cellValue: (c) => (c && typeof c === 'object' ? (c.display !== undefined ? c.display : c.value) : c),
    POE_WORDS: { deliveringPower: 'delivering power', searching: 'searching', fault: 'fault' }
  });
  const consts = shell.match(/  const POE_FAULT = .*\n/)[0] + (shell.match(/  const POE_ON = .*\n/) || [''])[0];
  vm.runInContext(consts.replace(/const /g, 'var ') +
    ['poeFaultAt', 'poeStatusWords', 'frontPortState'].map((n) => fnSrc(shell, n)).join('\n'), ctx);
  return ctx;
}

test('a PoE "fault" on a port with a link is a device that takes no power, not a fault', () => {
  const ctx = shellContext();
  const port = (oper) => ({ rlifPresentAdminStatus: { value: 'up' }, rlifPresentOperStatus: { value: oper } });
  const poe = { pethPsePortDetectionStatus: { value: 'fault' } };
  const up = ctx.frontPortState(port('up'), poe);
  assert.equal(up.fault, undefined);
  assert.equal(up.up, true);
  const down = ctx.frontPortState(port('down'), poe);
  assert.equal(down.fault, true);
  assert.equal(down.word, 'No link');
  assert.equal(ctx.poeFaultAt('fault', true), false);
  assert.equal(ctx.poeFaultAt('fault', false), true);
  assert.match(ctx.poeStatusWords('fault', true), /takes none/);
  assert.equal(ctx.poeStatusWords('fault', false), 'fault');
});

test('the server judges a PoE fault by the same rule', () => {
  const alerts = fs.readFileSync(path.join(__dirname, '..', 'go', 'internal', 'health', 'alerts.go'), 'utf8');
  assert.match(alerts, /if reFault\.MatchString\(status\) && !linkUp\[portIf\] \{/);
});

test('every PoE judgement in the app goes through poeFaultAt', () => {
  for (const f of ['11-panel-bodies.js', '35-every-port.js']) {
    const src = read(f);
    assert.doesNotMatch(src, /POE_FAULT\.test\(det\)\) return \{ pill: 'crit'/, f);
    assert.match(src, /poeFaultAt\(/, f);
  }
});

test('shutting down the uplink says what happens, in words beside the button', () => {
  const core = read('01-core.js');
  assert.match(core, /opts\.explain/);
  assert.match(core, /setAttribute\('role', 'alert'\)/);
  const ports = read('07-ports.js');
  assert.match(ports, /confirmText: 'Tap again to shut down the uplink'/);
  assert.match(ports, /only the console or someone at the switch can turn the port back on/);
  // The popup names the uplink before any action is near.
  assert.match(read('06-panels.js'), /tag: info && info\.uplink \? \{ cls: 'warn', text: 'Uplink' \}/);
});

test('settings pages have no fact strip; watching pages keep theirs', () => {
  const src = read('36-pages.js');
  const strip = fnSrc(src, 'pageStrip');
  for (const gone of ['neighbors', 'system', 'users', 'snmp', 'ports', 'vlans', 'voice', 'ipv4', 'dns', 'config', 'reboot', 'firmware']) {
    assert.doesNotMatch(strip, new RegExp("case '" + gone + "'"), gone);
  }
  for (const kept of ['lldpnbr', 'cdpnbr', 'stp', 'who', 'cfghist', 'flash']) assert.match(strip, new RegExp("case '" + kept + "'"), kept);
  // The spanning-tree mode is said once, as the Mode select says it.
  assert.doesNotMatch(strip, /\['Mode'/);
  assert.match(read('11-panel-bodies.js'), /stpModeWords\(s, MODE_LABEL\[mode\] \|\| mode\)/);
});

test('the tab, the header and the Checks card count the same things', () => {
  const pages = read('36-pages.js');
  assert.match(pages, /function checkRows\(s\)/);
  assert.match(fnSrc(pages, 'paintChecks'), /const all = checkRows\(s\)/);
  assert.match(fnSrc(read('33-shell.js'), 'stateWords'), /checkRows\(s\)/);
  // A reading at the top of Health is not listed again below it, healthy or not.
  assert.match(pages, /const READING_CHECKS = \{ reach: 1, restart: 1, cpu: 1, poe: 1, pps: 1, saved: 1 \}/);
  // No headings in the card: no "Every 30 seconds", no full-read interval.
  assert.doesNotMatch(fnSrc(pages, 'paintChecks'), /Every 30 seconds|fullReadWords|cadence/);
  assert.match(fnSrc(pages, 'paintChecks'), /openEditChecks\(s\)/);
  assert.match(read('04-health.js'), /key: 'checks', title: 'Checks', page: 'home', untitled: true/);
  assert.match(fnSrc(pages, 'paintChecks'), /const rows = all\.filter\(\(r\) => !READING_CHECKS\[r\.id\]\)/);
});

test('Versions shows the stored versions only, and opening it loads them', () => {
  const cfg = read('13-config.js');
  assert.match(cfg, /if \(pageKey\(s\) === 'cfghist'\) \{[\s\S]*?renderConfigHistory\(out, s\);\s*return;/);
  assert.doesNotMatch(cfg, /'History'\)/);
  assert.match(read('03-tabs.js'), /if \(page === 'config' \|\| page === 'cfghist'\) loadConfigPage\(s\);/);
});

test('an IPv6 name server is listed once, under IPv6 DNS servers', () => {
  const v4 = read('15-ipv4-addressing.js');
  assert.match(v4, /filter\(\(r\) => \{ const i = dnsV2ServerIndex\(r\.index\); return !\(i && i\.v6\); \}\)/);
  assert.match(v4, /section\('DNS Server Table'/);
});

test('Health and Ports draw the front panel the same way', () => {
  assert.match(read('35-every-port.js'), /faceClass\(x\.st, x\.uplink\) \+ ' ep-pick'/);
  assert.match(read('33-shell.js'), /el\('button', faceClass\(st, uplink\)/);
});
