'use strict';
// Design v4's frame: the section list down the left, every built-in card on
// one of its pages, the 30-second checks on Health, and a Ports card in each
// category that can add any port.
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
  vm.runInContext(slice(src, '  const BUILTIN = [', '\n  ];\n').replace('const BUILTIN', 'var BUILTIN'), ctx);
  return ctx.BUILTIN;
}

function nav() {
  const src = read('36-pages.js');
  const ctx = vm.createContext({});
  vm.runInContext(slice(src, '  const NAV = [', '\n  ];\n').replace('const NAV', 'var NAV'), ctx);
  return JSON.parse(JSON.stringify(ctx.NAV));
}

// Every page key the section list can open.
const navPages = () => nav().flatMap((g) => g.items.flatMap((it) => (it.kids ? it.kids.map((k) => k[0]) : [it.key])));

test('the section list is Watch, Configure and Maintain; Configure is the switch web page’s chapters, in its order', () => {
  const n = nav();
  assert.deepEqual(n.map((g) => g.group), ['Watch', 'Configure', 'Maintain']);
  assert.deepEqual(n[0].items.map((i) => i.title), ['Health', 'Events and logs', 'Drops and hardware']);
  assert.deepEqual(n[1].items.map((i) => i.title), ['Administration', 'Port Management', 'VLAN Management', 'Spanning Tree', 'MAC Address Tables', 'Multicast',
    'IPv4 Configuration', 'IPv6 Configuration', 'General IP Configuration', 'Security', 'Access Control', 'Quality of Service', 'SNMP']);
  assert.deepEqual(n[2].items.map((i) => i.title), ['Configuration', 'File Management', 'Reboot', 'Diagnostics', 'Command line', 'Connection']);
  const kids = (g, t) => n[g].items.find((i) => i.title === t).kids.map((k) => k[1]);
  assert.deepEqual(kids(1, 'Administration'), ['User Accounts', 'Time Settings', 'Discovery - LLDP', 'Discovery - CDP']);
  assert.deepEqual(kids(1, 'Port Management'), ['Port Settings', 'Error Recovery Settings', 'Loopback Detection Settings', 'Link Aggregation', 'UDLD', 'PoE', 'Green Ethernet']);
  assert.deepEqual(kids(1, 'VLAN Management'), ['VLAN Settings', 'Port VLAN Membership', 'Voice VLAN']);
  assert.deepEqual(kids(1, 'IPv4 Configuration'), ['IPv4 Interface', 'IPv4 Static Routes', 'IPv4 Forwarding Table', 'ARP', 'DHCP Snooping/Relay']);
  assert.deepEqual(kids(1, 'Security'), ['Login Settings', 'Who is signed in', 'Mgmt Access Method', 'Management Access Authentication',
    'SSL Server', 'SSH Server', 'TCP/UDP Services', 'Port Security', '802.1X Authentication', 'Denial of Service Prevention']);
  assert.deepEqual(kids(2, 'Diagnostics'), ['Onboard Packet Capture', 'SPAN & RSPAN', 'RMON', 'sFlow', 'Ping', 'Traceroute']);
});

// The names the switch's own web page uses (docs/GUI-COVERAGE.md, read from
// a C1300 in Advanced view). A page of the section list takes the switch's
// name for it, apart from the app's own pages and the ones still to be split.
test('every Configure chapter and page, and the switch pages under Maintain, carry the switch web page’s names', () => {
  const doc = fs.readFileSync(path.join(__dirname, '..', 'docs', 'GUI-COVERAGE.md'), 'utf8');
  const tree = doc.slice(doc.indexOf('<!-- gui-menu -->'), doc.indexOf('<!-- /gui-menu -->'));
  const names = new Set(tree.split('\n').map((l) => (l.match(/^\s*- ([^|]+?)(?:\s+\||$)/) || [])[1]).filter(Boolean));
  const appOwn = new Set(['Who is signed in',
    'Configuration', 'Unsaved changes', 'Versions', 'Backup and tech-support', 'Diagnostics', 'Command line', 'Connection']);
  const n = nav();
  for (const g of n.slice(1)) for (const it of g.items) {
    for (const t of [it.title].concat((it.kids || []).map((k) => k[1]))) {
      assert.ok(names.has(t) || appOwn.has(t), t + ' is not a name on the switch web page');
    }
  }
});

test('every built-in card sits on a page of the section list, and every page has something to show', () => {
  const BUILTIN = builtins();
  const pages = new Set(navPages());
  for (const b of BUILTIN) {
    assert.ok(pages.has(b.page), b.key + ' is on ' + b.page + ', which the section list does not open');
    for (const extra of Object.keys(b.pages || {})) assert.ok(pages.has(extra), b.key + ' also shows on ' + extra);
  }
  const shown = new Set(BUILTIN.flatMap((b) => [b.page, ...Object.keys(b.pages || {})]));
  for (const pg of pages) assert.ok(shown.has(pg) || ['cli', 'connection'].includes(pg), pg + ' is empty');
  // The panels folded into others are gone for good.
  for (const gone of ['summary', 'interfaces']) assert.ok(!BUILTIN.some((b) => b.key === gone), gone);
});

test('Health keeps the 30-second checks, with no countdown, and the full read on its own interval', () => {
  const health = read('04-health.js');
  assert.match(health, /const PROBE_MS = 30000;/);
  assert.match(health, /s\.probeTimer = setInterval\(\(\) => probeOnce\(s\), PROBE_MS\);/);
  const pages = read('36-pages.js');
  // Edit checks still sorts them by preset (the Checks card does not repeat them).
  assert.match(pages, /fast: 'Every 30 seconds'/);
  // The checks and their presets are the server's (checks.js); the page shows them by preset.
  const { places, CHECKS } = require('../checks');
  const label = (id) => CHECKS.find((c) => c.id === id).label;
  assert.deepEqual(['Answering', 'Uptime', 'CPU', 'PoE power', 'CPU input rate', 'Configuration saved'],
    CHECKS.filter((c) => c.place === 'fast').map((c) => c.label));
  for (const name of ['Status light', 'PoE port faults', 'PoE budget', 'Temperature', 'Power supplies', 'Fans', 'Flash free', 'Spanning tree', '802.1X lockouts', 'Port errors']) {
    assert.ok(CHECKS.some((c) => c.label === name && c.place === 'full'), name);
  }
  assert.equal(typeof places, 'function'); assert.equal(label('reach'), 'Answering');
  // Uptime shows how long the switch has been up, and is not a way into Reboot.
  const uptime = pages.slice(pages.indexOf("key: 'uptime'"), pages.indexOf('return out;', pages.indexOf("key: 'uptime'")));
  assert.match(uptime, /label: 'Uptime'/);
  assert.doesNotMatch(uptime, /go:/);
  assert.match(pages, /for \(const place of \['fast', 'full'\]\)/);
  assert.match(pages, /healthChecks\.filter\(\(x\) => x\.place === place\)/);
  assert.match(pages, /function openEditChecks\(s\)/);
  assert.doesNotMatch(pages, /countdown|next check in/i);
});

test('each category\'s Ports card lists the ports using it and adds any port through the picker', () => {
  const pages = read('36-pages.js');
  for (const k of ['stpports', 'qosports', 'trustports', 'dot1xports']) assert.match(pages, new RegExp(k + ': \\{ view: '), k);
  assert.match(pages, /function openPortPicker\(s, cfg, pre\)/);
  assert.match(pages, /buildBulkForm\(/);
});

test('the header bar saves and compares through the one save path', () => {
  const shell = read('33-shell.js');
  const init = slice(shell, '  function initShell(s) {', '\n  }\n');
  // Review changes opens the Configuration page, which compares running with startup.
  assert.match(init, /s\.unsavedReview\.addEventListener\('click', \(\) => showPage\(s, 'config'\)\)/);
  assert.match(init, /withConfirm\(s\.unsavedSave, \(\) => syncConfigs\(s\), \{ danger: true, confirmText: 'Tap again to overwrite startup' \}\)/);
  // Connection is the last page of Maintain, and shows the sign-in form.
  assert.match(read('03-tabs.js'), /page === 'connection'/);
});

test('the Front panel opens a port exactly as its Interfaces row does', () => {
  const shell = read('33-shell.js');
  // A click on a port opens the same detail the Ports row does, straight away:
  // no strip under the face, no second click.
  assert.match(shell, /openPortDetail\(s, portDetail\(D, r, poe\)\)/);
  assert.doesNotMatch(shell, /fpPick|frontPick|fp-pick/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /const detail = portDetail\(D, r, poe\);/);
  assert.match(bodies, /case 'frontpanel': paintFrontPanel\(s, body\); return;/);
});

test('IPv6 lives on as a part of IP addressing; Files on flash and Reboot are their own cards', () => {
  const BUILTIN = builtins();
  const keys = BUILTIN.map((b) => b.key);
  assert.ok(!keys.includes('ipv6'));
  for (const own of ['flash', 'reboot', 'voice']) assert.ok(keys.includes(own), own);
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const PART_OF = \{ ipv6: 'routing' \}/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /key === 'routing'\) \{ paintParts\(s, body, p, \[\['IPv4', paintRoutingPanel\], \['IPv6', paintIpv6Panel\]\]\)/);
  assert.doesNotMatch(read('06-panels.js'), /KEYED_PANELS = new Set\(\[[^\]]*'ipv6'/);
});

test('who is signed in and the 802.1X settings are separate cards', () => {
  const bodies = read('11-panel-bodies.js');
  const auth = slice(bodies, "case 'auth': {", "\n      }\n");
  assert.doesNotMatch(auth, /buildDot1xGlobal|buildAaaServers/);
  const aaa = slice(bodies, "case 'aaa': {", "\n      }\n");
  assert.match(aaa, /buildDot1xGlobal\(s, body, h, p\)/);
  assert.match(aaa, /buildAaaServers\(s, body, h, p\)/);
  assert.doesNotMatch(read('09-aaa.js'), /repaintPanel\(s, 'auth'\)/);
});

test('the port popout offers every per-port setting, in fewer tabs', () => {
  const src = read('06-panels.js');
  const pop = slice(src, '  function openPortDetail(s, detail, opts) {', '\n  }\n');
  assert.match(pop, /if \(front && detail\.poe\) tabs\.push\(portPoeTab\(s, Number\(detail\.ifIndex\)\)\)/);
  assert.match(pop, /stackedTab\('Features', \[portFeaturesTab\(s, Number\(detail\.ifIndex\)\), secPortTab\(s, Number\(detail\.ifIndex\)\)\]\)/);
  assert.match(pop, /tabs\.push\(qosPortTab\(s, Number\(detail\.ifIndex\)\)\)/);
  assert.doesNotMatch(pop, /tabs\.push\(secPortTab/);
  // Voice VLAN sits under Switchport, and has a tab only where there is no Switchport tab.
  assert.match(pop, /if \(voiceOuiMode\) \{ pane\.appendChild\(el\('div', 'port-detail-sub', 'Voice VLAN'\)\); voiceFill\(pane\); \}/);
  for (const [f, fn] of [['28-port-features.js', 'portFeaturesTab'], ['28-port-features.js', 'portPoeTab'], ['29-stp-settings.js', 'stpPortTab'], ['32-qos.js', 'qosPortTab']]) {
    assert.match(read(f), new RegExp('function ' + fn + '\\(s, ifx\\) \\{\\n    return \\{ label: \'[^\']+\', fill: \\(pane\\) => panelLoaded\\('), f);
  }
});

test('pages have no description under their title, and Uptime does not send anyone to Reboot', () => {
  const pages = read('36-pages.js');
  const table = slice(pages, 'const PAGES = {', '\n  };\n');
  assert.doesNotMatch(table, /desc:/);
  assert.doesNotMatch(pages, /P\.desc/);
  assert.doesNotMatch(read('35-every-port.js'), /view\.desc|desc: '/);
  const fix = slice(pages, '  function checkFixPage(r) {', '\n  }\n');
  assert.doesNotMatch(fix, /restart/);
  assert.match(pages, /'The switch restarted ' \+ upWords\(up\) \+ ' ago'/);
});
