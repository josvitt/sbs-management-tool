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

// A folder's pages are [key, title]; a folder in a folder is { title, kids },
// as the switch's own menu nests them (Port Management, PoE, Properties).
const leaves = (kids) => kids.flatMap((k) => (Array.isArray(k) ? [k] : leaves(k.kids)));
// Every page key the section list can open.
const navPages = () => nav().flatMap((g) => g.items.flatMap((it) => (it.kids ? leaves(it.kids).map((k) => k[0]) : [it.key])));
// A folder's entries as the list shows them: page names and folder names.
const entryNames = (kids) => kids.map((k) => (Array.isArray(k) ? k[1] : k.title));
// Every name in a folder, at every depth.
const allNames = (kids) => kids.flatMap((k) => (Array.isArray(k) ? [k[1]] : [k.title].concat(allNames(k.kids))));

test('the section list is Watch, Configure and Maintain; Configure is the switch web page’s chapters, in its order', () => {
  const n = nav();
  assert.deepEqual(n.map((g) => g.group), ['Watch', 'Configure', 'Maintain']);
  assert.deepEqual(n[0].items.map((i) => i.title), ['Health', 'Events and logs', 'Drops and hardware', 'Statistics']);
  assert.deepEqual(n[1].items.map((i) => i.title), ['Administration', 'Port Management', 'Smartport', 'VLAN Management', 'Spanning Tree', 'MAC Address Tables', 'Multicast',
    'IPv4 Configuration', 'IPv6 Configuration', 'General IP Configuration', 'Security', 'Access Control', 'Quality of Service', 'SNMP']);
  assert.deepEqual(n[2].items.map((i) => i.title), ['Configuration', 'File Management', 'Reboot', 'Diagnostics', 'Command line', 'Connection']);
  const folder = (g, ...path) => {
    let it = n[g].items.find((i) => i.title === path[0]);
    for (const t of path.slice(1)) it = it.kids.find((k) => !Array.isArray(k) && k.title === t);
    return entryNames(it.kids);
  };
  assert.deepEqual(folder(1, 'Administration'), ['System Settings', 'Console Settings', 'Stack Management', 'Bluetooth Settings', 'User Accounts', 'Idle Session Timeout', 'Time Settings',
    'Cisco Business Dashboard Settings', 'PNP', 'Discovery - Bonjour', 'Discovery - LLDP', 'Discovery - CDP']);
  assert.deepEqual(folder(1, 'Administration', 'Time Settings'), ['System Time', 'SNTP Unicast', 'SNTP Multicast/Anycast', 'SNTP Authentication', 'Time Range', 'Recurring Range']);
  assert.deepEqual(folder(1, 'Administration', 'Discovery - CDP'), ['Properties', 'Interface Settings', 'CDP Local Information', 'CDP Neighbor Information', 'CDP Statistics']);
  assert.deepEqual(folder(1, 'Administration', 'Discovery - LLDP'), ['Properties', 'Port Settings', 'LLDP MED Network Policy', 'LLDP MED Port Settings', 'LLDP Port Status', 'LLDP Local Information', 'LLDP Neighbor Information', 'LLDP Statistics', 'LLDP Overloading']);
  assert.deepEqual(folder(1, 'Port Management'), ['Port Settings', 'Error Recovery Settings', 'Loopback Detection Settings', 'Link Aggregation', 'UDLD', 'PoE', 'Green Ethernet']);
  assert.deepEqual(folder(1, 'Port Management', 'PoE'), ['Properties', 'Settings']);
  assert.deepEqual(folder(1, 'Smartport'), ['Properties', 'Smartport Type Settings', 'Interface Settings']);
  assert.deepEqual(folder(1, 'VLAN Management'), ['VLAN Settings', 'Interface Settings', 'Port VLAN Membership', 'VLAN Translation', 'Private VLAN Settings', 'GVRP Settings', 'VLAN Groups', 'Voice VLAN',
    'Auto-Surveillance VLAN', 'Access Port Multicast TV VLAN', 'Customer Port Multicast TV VLAN']);
  assert.deepEqual(folder(1, 'VLAN Management', 'VLAN Translation'), ['VLAN Mapping', 'Protocol Handling']);
  assert.deepEqual(folder(1, 'VLAN Management', 'Access Port Multicast TV VLAN'), ['Multicast Group to VLAN', 'Port Multicast VLAN Membership']);
  assert.deepEqual(folder(1, 'VLAN Management', 'Customer Port Multicast TV VLAN'), ['CPE VLAN to VLAN', 'Port Multicast VLAN Membership']);
  assert.deepEqual(folder(1, 'VLAN Management', 'Voice VLAN'), ['Properties', 'Auto Voice VLAN', 'Telephony OUI Interface']);
  assert.deepEqual(folder(1, 'VLAN Management', 'Auto-Surveillance VLAN'), ['ASV General Settings', 'ASV Interface Settings']);
  assert.deepEqual(folder(1, 'VLAN Management', 'VLAN Groups'), ['MAC-Based Groups', 'MAC-Based Groups to VLAN', 'Subnet-Based Groups', 'Subnet-Based Groups to VLAN',
    'Protocol-Based Groups', 'Protocol-Based Groups to VLAN']);
  assert.deepEqual(folder(1, 'Port Management', 'UDLD'), ['UDLD Global Settings', 'UDLD Interface Settings', 'UDLD Neighbors']);
  assert.deepEqual(folder(1, 'Port Management', 'Green Ethernet'), ['Properties', 'Port Settings']);
  assert.deepEqual(folder(1, 'Spanning Tree'), ['STP Status & Global Settings', 'STP Interface Settings', 'MSTP', 'PVST']);
  assert.deepEqual(folder(1, 'Spanning Tree', 'MSTP'), ['MSTP Properties', 'MSTP Instance Settings', 'MSTP Interface Settings', 'VLAN to MSTP Instance']);
  assert.deepEqual(folder(1, 'Spanning Tree', 'PVST'), ['PVST VLAN Settings', 'PVST Interface Settings', 'PVST Inconsistent Ports']);
  assert.deepEqual(folder(1, 'MAC Address Tables'), ['Dynamic Address Settings', 'Dynamic Addresses', 'Reserved MAC Addresses']);
  assert.deepEqual(folder(1, 'Multicast'), ['Properties', 'MAC Group Address', 'IP Multicast Group Address', 'IPv4 Multicast Configuration', 'IPv6 Multicast Configuration', 'Multicast Router Port', 'Forward All', 'Unregistered Multicast']);
  assert.deepEqual(folder(1, 'IPv6 Configuration'), ['IPv6 Interfaces', 'IPv6 Tunnel', 'IPv6 Addresses', 'IPv6 Router Configuration', 'IPv6 Default Router List',
    'IPv6 Neighbors', 'IPv6 Prefix List', 'IPv6 Access List', 'IPv6 Routes', 'DHCPv6 Relay']);
  assert.deepEqual(folder(1, 'IPv6 Configuration', 'IPv6 Router Configuration'), ['Router Advertisement', 'IPv6 Prefixes']);
  assert.deepEqual(folder(1, 'IPv6 Configuration', 'DHCPv6 Relay'), ['Global Destinations', 'Interface Settings']);
  assert.deepEqual(folder(1, 'IPv4 Configuration'), ['IPv4 Interface', 'IPv4 Static Routes', 'IPv4 Forwarding Table', 'RIPv2', 'Access List', 'ARP', 'ARP Proxy', 'UDP Relay/IP Helper', 'DHCP Snooping/Relay', 'DHCP Server']);
  assert.deepEqual(folder(1, 'IPv4 Configuration', 'RIPv2'), ['RIPv2 Properties', 'RIPv2 Settings', 'RIPv2 Statistics', 'RIPv2 Peer Router Database']);
  assert.deepEqual(folder(1, 'IPv4 Configuration', 'Access List'), ['Access List Settings', 'Source IPv4 Address List']);
  assert.deepEqual(folder(1, 'General IP Configuration'), ['Policy Based Routing', 'DNS', 'IPDT']);
  assert.deepEqual(folder(1, 'General IP Configuration', 'Policy Based Routing'), ['Route Maps', 'Route Map Binding', 'Policy Based Routes']);
  assert.deepEqual(folder(1, 'General IP Configuration', 'IPDT'), ['IP Device Tracking Mapping', 'IP Device Tracking Settings']);
  assert.deepEqual(folder(1, 'IPv4 Configuration', 'DHCP Snooping/Relay'), ['Properties', 'Option 82 Settings']);
  assert.deepEqual(folder(1, 'IPv4 Configuration', 'DHCP Server'), ['Properties', 'Network Pools', 'Excluded Addresses', 'Static Hosts', 'DHCP Options', 'Address Binding']);
  assert.deepEqual(folder(1, 'Security'), ['General', 'TACACS+ Client', 'RADIUS Client', 'RADIUS Server', 'Dynamic Authorization Server', 'Login Settings', 'Login Protection Status', 'Who is signed in',
    'Key Management', 'Mgmt Access Method', 'Management Access Authentication', 'Secure Sensitive Data Management', 'SSL Server', 'SSH Server',
    'SSH Client', 'TCP/UDP Services', 'Storm Control', 'Port Security', '802.1X Authentication', 'Denial of Service Prevention', 'IP Source Guard', 'ARP Inspection', 'IPv6 First Hop Security',
    'Certificate Settings']);
  assert.deepEqual(folder(1, 'Access Control'), ['MAC-Based ACL', 'IPv4-Based ACL', 'IPv6-Based ACL', 'IPv4 per Interface ACL']);
  assert.deepEqual(folder(1, 'Security', '802.1X Authentication'), ['Properties', 'Port Authentication', 'Supplicant Credentials', 'Authenticated Hosts', 'Locked Clients', 'Web Authentication Customization', 'Authenticated Sessions']);
  assert.deepEqual(folder(1, 'Security', 'IP Source Guard'), ['Properties', 'Interface Settings', 'Binding Database']);
  assert.deepEqual(folder(1, 'Security', 'ARP Inspection'), ['Properties', 'Interface Settings', 'ARP Access Control', 'VLAN Settings']);
  assert.deepEqual(folder(1, 'Quality of Service'), ['General', 'QoS Basic Mode', 'QoS Advanced Mode']);
  assert.deepEqual(folder(1, 'SNMP'), ['Engine ID', 'Groups', 'Users', 'Communities', 'Notification Recipients SNMPv1,2', 'Notification Filter']);
  assert.deepEqual(folder(1, 'Quality of Service', 'General'), ['QoS Properties', 'CoS/802.1p to Queue', 'DSCP to Queue', 'Bandwidth', 'Egress Shaping Per Queue',
    'VLAN Ingress Rate Limit', 'iSCSI']);
  assert.deepEqual(folder(2, 'Diagnostics'), ['Onboard Packet Capture', 'SPAN & RSPAN', 'RMON', 'sFlow', 'Ping', 'Traceroute', 'Locate Device']);
  assert.deepEqual(folder(1, 'Security', 'Denial of Service Prevention'), ['Security Suite Settings', 'Martian Addresses', 'SYN Filtering', 'SYN Rate Protection', 'ICMP Filtering', 'IP Fragments Filtering']);
  // The switch's Status and Statistics readings, under Watch with the switch's names.
  assert.deepEqual(folder(0, 'Statistics'), ['Port Utilization', 'Interface', 'Etherlike', 'GVRP', '802.1x EAP', 'RMON Statistics', 'sFlow Statistics', 'Buffer Statistics', 'QoS Statistics']);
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
    for (const t of [it.title].concat(allNames(it.kids || []))) {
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
  // The checks and their presets are the server's (go/internal/checks); the page shows them by preset.
  const goSrc = fs.readFileSync(path.join(__dirname, '..', 'go', 'internal', 'checks', 'checks.go'), 'utf8');
  const CHECKS = [...goSrc.matchAll(/\{ID: "([^"]+)", Label: "([^"]+)",[^}]*?Place: "([a-z]+)"/g)].map((m) => ({ id: m[1], label: m[2], place: m[3] }));
  assert.deepEqual(['Answering', 'Uptime', 'CPU', 'PoE power', 'CPU input rate', 'Configuration saved'],
    CHECKS.filter((c) => c.place === 'fast').map((c) => c.label));
  for (const name of ['Status light', 'PoE port faults', 'PoE budget', 'Temperature', 'Power supplies', 'Fans', 'Flash free', 'Spanning tree', '802.1X lockouts', 'Port errors']) {
    assert.ok(CHECKS.some((c) => c.label === name && c.place === 'full'), name);
  }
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

test('the port popout’s tabs follow the switch’s chapters, and each part of the old Features tab has one home', () => {
  const src = read('06-panels.js');
  const pop = slice(src, '  function openPortDetail(s, detail, opts) {', '\n  }\n');
  const labels = [...pop.matchAll(/label: '([^']+)'|portFeaturesTab\(s, ifn, '([^']+)'|stackedTab\('([^']+)'/g)].map((m) => m[1] || m[2] || m[3]);
  assert.deepEqual(labels.filter((l) => ['Port', 'Green Ethernet', 'VLANs', 'Discovery', 'Security', 'ACL', 'Diagnostics'].includes(l)),
    ['Port', 'Green Ethernet', 'VLANs', 'VLANs', 'Discovery', 'Security', 'ACL', 'Diagnostics']);
  assert.doesNotMatch(pop, /'Features'|'Switchport'|'Counters'/);
  // Every part of the old Features tab is shown on exactly one tab.
  const parts = ['protected', 'loopback', 'udld', 'green', 'eee', 'discovery', 'lldpsends', 'location', 'portsec', 'storm', 'cable'];
  const used = [...pop.matchAll(/\[((?:'[a-z]+'(?:, )?)+)\]/g)].flatMap((m) => m[1].split(', ').map((x) => x.replace(/'/g, '')));
  for (const k of parts) assert.ok(used.includes(k), k);
  assert.match(pop, /focus \? \['protected'\] : \['protected', 'loopback', 'udld'\]/);
  assert.match(pop, /stackedTab\('Security', secParts\)/);
  // Voice VLAN sits under the VLANs tab, and has a tab only where there is none.
  assert.match(pop, /if \(voiceOuiMode\) \{ pane\.appendChild\(el\('div', 'port-detail-sub', 'Voice VLAN'\)\); voiceFill\(pane\); \}/);
  const pf = read('28-port-features.js');
  for (const k of parts) assert.ok(pf.includes("want('" + k + "')"), k);
});

test('a Configure page’s port table opens only that page’s settings for the port', () => {
  const src = read('06-panels.js');
  const focus = slice(src, '  const PORT_FOCUS = {', '\n  };\n');
  for (const k of ['status', 'poe', 'vlans', 'stp', 'qos', 'security', 'trust', 'dot1x']) assert.ok(focus.includes(' ' + k + ': {'), k);
  assert.match(focus, /security: \{ parts: \['portsec'\], label: 'Port Security' \}/);
  assert.match(focus, /storm: \{ parts: \['storm'\], label: 'Storm Control' \}/);
  assert.match(read('35-every-port.js'), /click: \{ open: \(\) => openPortDetail\(s, x\.detail, \{ focus: view\.key \}\) \}/);
  assert.match(read('36-pages.js'), /click: \{ open: \(\) => openPortDetail\(s, x\.detail, \{ focus: cfg\.form \}\) \}/);
  // Every Every port view and feature card form has its focus.
  const views = [...read('35-every-port.js').matchAll(/\{ key: '([a-z]+)', label:/g)].map((m) => m[1]);
  const forms = [...read('36-pages.js').matchAll(/form: '([a-z0-9]+)'/g)].map((m) => m[1]);
  for (const k of views.concat(forms)) assert.ok(focus.includes(' ' + k + ': {'), k);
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
