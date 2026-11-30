'use strict';
// The switch page's two pages (Overview and Configuration): every built-in
// panel sits on one, Configuration's under a known group, and the panels that
// became parts of another are no longer panels of their own.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

function slice(src, start, endMark) {
  const a = src.indexOf(start);
  return src.slice(a, src.indexOf(endMark, a) + endMark.length);
}

function builtins() {
  const src = read('04-health.js');
  const ctx = vm.createContext({});
  vm.runInContext(slice(src, '  const BUILTIN = [', '\n  ];\n').replace('const BUILTIN', 'var BUILTIN') +
    slice(src, '  const CONFIG_GROUPS = [', '\n  ];\n').replace('const CONFIG_GROUPS', 'var CONFIG_GROUPS'), ctx);
  return { BUILTIN: ctx.BUILTIN, GROUPS: ctx.CONFIG_GROUPS };
}

test('every built-in panel is on Overview or Configuration, and every Configuration panel has a group', () => {
  const { BUILTIN, GROUPS } = builtins();
  const groups = new Set(GROUPS.map((g) => g.key));
  for (const b of BUILTIN) {
    assert.ok(b.page === 'overview' || b.page === 'config', b.key + ' has no page');
    if (b.page === 'config') assert.ok(groups.has(b.group), b.key + ' has no known group');
    else assert.equal(b.group, undefined, b.key);
  }
  assert.deepEqual(JSON.parse(JSON.stringify(BUILTIN.filter((b) => b.page === 'overview').map((b) => b.key))),
    ['frontpanel', 'summary', 'metrics', 'interfaces', 'events', 'hardware', 'connected', 'stp', 'auth']);
  // Configuration's sections, in the order of the list down its left.
  assert.deepEqual(JSON.parse(JSON.stringify(GROUPS.map((g) => g.title))),
    ['Ports', 'VLANs', 'Spanning tree', 'Security', 'IP and routing', 'QoS', 'Administration', 'Maintenance', 'Diagnostics']);
  // Every section has a panel to show.
  for (const g of GROUPS) assert.ok(BUILTIN.some((b) => b.group === g.key), g.key + ' is empty');
});

test('Configuration shows one section at a time, picked from its list', () => {
  const panels = read('06-panels.js');
  assert.match(panels, /section = configSection\(s, visible\);/);
  assert.match(panels, /visible = visible\.filter\(\(p\) => \{ const d = builtinDef\(p\.key\); return section && d && d\.group === section\.key; \}\)\s*\.sort\(\(a, b\) => at\(a\) - at\(b\)\);/);
  const shell = read('33-shell.js');
  assert.match(shell, /function paintConfigRail\(s, present\)/);
});

test('the header bar saves and compares through the one save path', () => {
  const shell = read('33-shell.js');
  const init = slice(shell, '  function initShell(s) {', '\n  }\n');
  assert.match(init, /addEventListener\('click', \(\) => openConfigDiff\(s\)\)/);
  assert.match(init, /withConfirm\(s\.unsavedSave, \(\) => syncConfigs\(s\), \{ danger: true, confirmText: 'Tap again to overwrite startup' \}\)/);
  // Settings is now Connection.
  assert.match(read('03-tabs.js'), /\{ view: 'creds', label: 'Connection' \}/);
});

test('the Front panel opens a port exactly as its Interfaces row does', () => {
  const shell = read('33-shell.js');
  // The strip under the face opens the same detail the Ports row does.
  assert.match(shell, /const detail = portDetail\(D, r, picked\.poe\);/);
  assert.match(shell, /openPortDetail\(s, detail\)/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /const detail = portDetail\(D, r, poe\);/);
  assert.match(bodies, /case 'frontpanel': paintFrontPanel\(s, body\); return;/);
});

test('IPv6 lives on as a part of IP addressing; Files on flash and Reboot are their own cards', () => {
  const { BUILTIN } = builtins();
  const keys = BUILTIN.map((b) => b.key);
  assert.ok(!keys.includes('ipv6'));
  for (const own of ['flash', 'reboot', 'voice']) assert.ok(keys.includes(own), own);
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const PART_OF = \{ ipv6: 'routing' \}/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /key === 'routing'\) \{ paintParts\(s, body, p, \[\['IPv4', paintRoutingPanel\], \['IPv6', paintIpv6Panel\]\]\)/);
  assert.doesNotMatch(read('06-panels.js'), /KEYED_PANELS = new Set\(\[[^\]]*'ipv6'/);
});

test('sessions are on Overview and the authentication settings are their own Configuration panel', () => {
  const bodies = read('11-panel-bodies.js');
  const auth = slice(bodies, "case 'auth': {", "\n      }\n");
  assert.doesNotMatch(auth, /buildDot1xGlobal|buildAaaServers/);
  const aaa = slice(bodies, "case 'aaa': {", "\n      }\n");
  assert.match(aaa, /buildDot1xGlobal\(s, body, h, p\)/);
  assert.match(aaa, /buildAaaServers\(s, body, h, p\)/);
  assert.doesNotMatch(read('09-aaa.js'), /repaintPanel\(s, 'auth'\)/);
});

test('the Configuration sub-tab shows that page, and a saved layout takes the app\'s panel titles', () => {
  assert.match(read('03-tabs.js'), /\{ view: 'overview', page: 'config', label: 'Configuration' \}/);
  assert.match(read('06-panels.js'), /if \(panelPage\(p\) !== page\) return false;/);
  assert.match(read('04-health.js'), /for \(const pn of s\.panels\) if \(pn\.kind === 'builtin'\) pn\.title = builtinDef\(pn\.key\)\.title;/);
});

test('the port popout offers every per-port setting, in fewer tabs', () => {
  const src = read('06-panels.js');
  const pop = slice(src, '  function openPortDetail(s, detail, opts) {', '\n  }\n');
  assert.match(pop, /stackedTab\('Features', \[portFeaturesTab\(s, Number\(detail\.ifIndex\)\), secPortTab\(s, Number\(detail\.ifIndex\)\)\]\)/);
  assert.match(pop, /tabs\.push\(qosPortTab\(s, Number\(detail\.ifIndex\)\)\)/);
  assert.doesNotMatch(pop, /tabs\.push\(secPortTab/);
  // Voice VLAN sits under Switchport, and has a tab only where there is no Switchport tab.
  assert.match(pop, /if \(voiceOuiMode\) \{ pane\.appendChild\(el\('div', 'port-detail-sub', 'Voice VLAN'\)\); voiceFill\(pane\); \}/);
  for (const [f, fn] of [['28-port-features.js', 'portFeaturesTab'], ['29-stp-settings.js', 'stpPortTab'], ['32-qos.js', 'qosPortTab']]) {
    assert.match(read(f), new RegExp('function ' + fn + '\\(s, ifx\\) \\{\\n    return \\{ label: \'[^\']+\', fill: \\(pane\\) => panelLoaded\\('), f);
  }
});

test('Overview is laid out as drawn: Front panel, main column, and Health with the folded panels beside it', () => {
  const shell = read('33-shell.js');
  assert.match(shell, /const OV_SIDE = new Set\(\['metrics'\]\);/);
  assert.match(shell, /function paintMoreAbout\(s, folded\)/);
  assert.match(read('06-panels.js'), /if \(page === 'overview'\) \{\n      layoutOverview\(s, visible\);/);
  // A layout saved before v1.19 takes the new open and folded panels once.
  assert.match(read('04-health.js'), /if \(v < 3\) \{/);
});
