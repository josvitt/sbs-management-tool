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
    ['summary', 'metrics', 'interfaces', 'events', 'hardware', 'connected', 'stp', 'auth']);
});

test('the merged panels are gone as panels and live on as parts', () => {
  const { BUILTIN } = builtins();
  const keys = BUILTIN.map((b) => b.key);
  for (const gone of ['flash', 'ipv6']) assert.ok(!keys.includes(gone), gone);
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const PART_OF = \{ ipv6: 'routing', flash: 'maint' \}/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /key === 'routing'\) \{ paintParts\(s, body, p, \[\['IPv4', paintRoutingPanel\], \['IPv6', paintIpv6Panel\]\]\)/);
  assert.doesNotMatch(read('06-panels.js'), /KEYED_PANELS = new Set\(\[[^\]]*'(flash|ipv6)'/);
});

test('sessions are on Overview and the authentication settings are their own Configuration panel', () => {
  const bodies = read('11-panel-bodies.js');
  const auth = slice(bodies, "case 'auth': {", "\n      }\n");
  assert.doesNotMatch(auth, /buildDot1xGlobal|buildAaaServers/);
  const aaa = slice(bodies, "case 'aaa': {", "\n      }\n");
  assert.match(aaa, /buildDot1xGlobal\(s, body, h, section\)/);
  assert.match(aaa, /buildAaaServers\(s, body, h, section, p\)/);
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
