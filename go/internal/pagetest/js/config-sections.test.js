'use strict';
// The rebuilt Configuration sections (v1.20, design v3): setting rows with an
// on/off switch, sub-headings inside a card, actions in a card's header, and
// the Security section laid out as the mock-up draws it.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');
function slice(src, start, endMark) {
  const a = src.indexOf(start);
  assert.ok(a >= 0, 'missing ' + start);
  return src.slice(a, src.indexOf(endMark, a) + endMark.length);
}

// A tiny DOM, enough for the shared pieces in 34-settings.js.
function fakeDom() {
  class Node {
    constructor(tag) { this.tagName = tag; this.children = []; this.attrs = {}; this.dataset = {}; this.listeners = {}; this.className = ''; this.textContent = ''; this.disabled = false; }
    appendChild(c) { this.children.push(c); return c; }
    setAttribute(k, v) { this.attrs[k] = String(v); }
    getAttribute(k) { return this.attrs[k]; }
    addEventListener(t, f) { (this.listeners[t] = this.listeners[t] || []).push(f); }
    click() { for (const f of this.listeners.click || []) f({ stopPropagation() {}, currentTarget: this }); }
    focus() {}
  }
  const el = (tag, cls, text) => { const n = new Node(tag); if (cls) n.className = cls; if (text != null) n.textContent = text; return n; };
  return { el };
}

function settingsCtx(extra) {
  const { el } = fakeDom();
  const confirms = [];
  const ctx = vm.createContext(Object.assign({
    el,
    clear() {},
    withConfirm(btn, run, opts) { confirms.push(opts); btn.addEventListener('click', (e) => run(e)); return btn; },
    selectInput(options, value) { const s = el('select'); s.value = value; s.options = options; return s; },
    mountInto: (...args) => args,
    cellValue: (c) => (c && typeof c === 'object' ? (c.display !== undefined ? c.display : c.value) : c),
    confirms
  }, extra || {}));
  vm.runInContext(read('34-settings.js'), ctx);
  return ctx;
}

test('a switch shows its state as a role="switch" button with On or Off, and runs the change on a tap', () => {
  const ctx = settingsCtx();
  let ran = null;
  const b = ctx.toggleSwitch(true, (btn) => { ran = btn; }, { label: 'DHCP snooping' });
  assert.equal(b.getAttribute('role'), 'switch');
  assert.equal(b.getAttribute('aria-checked'), 'true');
  assert.equal(b.textContent, 'On');
  assert.equal(b.dataset.restLabel, 'On');
  assert.equal(b.getAttribute('aria-label'), 'DHCP snooping');
  b.click();
  assert.equal(ran, b);
  const off = ctx.toggleSwitch(false, () => {});
  assert.equal(off.getAttribute('aria-checked'), 'false');
  assert.equal(off.textContent, 'Off');
});

test('a danger setting asks twice to turn off, but turns on at once', () => {
  const ctx = settingsCtx();
  ctx.toggleSwitch(true, () => {}, { danger: true });
  assert.equal(ctx.confirms.length, 1);
  assert.equal(ctx.confirms[0].danger, true);
  ctx.toggleSwitch(false, () => {}, { danger: true });
  assert.equal(ctx.confirms.length, 1);
});

test('a switch cell is rebuilt only when its state changes, and says so when the switch does not report it', () => {
  const ctx = settingsCtx();
  assert.equal(ctx.toggleCell(true, () => {}).sig, 'sw:1');
  assert.equal(ctx.toggleCell(false, () => {}).sig, 'sw:0');
  assert.deepEqual(JSON.parse(JSON.stringify(ctx.toggleCell(null, () => {}))), { v: 'Not reported' });
});

test('setting rows are a header-less keyed table of a label cell and a control', () => {
  const ctx = settingsCtx();
  const row = ctx.settingRow('k', 'Guest VLAN', 'Where devices go.', { v: 'None' });
  assert.equal(row.key, 'k');
  assert.deepEqual(JSON.parse(JSON.stringify(row.cells[0])), { setting: { title: 'Guest VLAN', desc: 'Where devices go.' } });
  const args = ctx.mountSettings('body', 's', 'p', 'id', [row]);
  assert.deepEqual(JSON.parse(JSON.stringify(args[4])), ['', '']);
  assert.deepEqual(JSON.parse(JSON.stringify(args[6])), { cls: 'set-table' });
  const kt = read('05-keyed-table.js');
  assert.match(kt, /if \(c && c\.setting\) \{/);
  assert.match(kt, /if \(c\.setting\) return 's:'/);
});

test('a select setting keeps Set off until the choice differs', () => {
  const ctx = settingsCtx();
  let applied = null;
  const w = ctx.selectSet([{ label: 'None', value: '0' }, { label: '999', value: '999' }], '0', (v) => { applied = v; });
  const [sel, btn] = w.children;
  assert.equal(btn.disabled, true);
  sel.value = '999';
  for (const f of sel.listeners.change) f();
  assert.equal(btn.disabled, false);
  btn.click();
  assert.equal(applied, '999');
});

test('a VLAN reads as its number and its name, unless the name says nothing', () => {
  const ctx = settingsCtx();
  const s = { health: { vlans: [{ index: '999', name: { value: 'guest' } }, { index: '1', name: { value: '(unnamed)' } }, { index: '10', name: { value: 'VLAN0010' } }] } };
  assert.equal(ctx.vlanLabel(s, 999), '999  guest');
  assert.equal(ctx.vlanLabel(s, 1), '1');
  assert.equal(ctx.vlanLabel(s, 10), '10');
});

test('Security holds 802.1X and sign-in servers, then Access Control; DHCP snooping sits with DHCP Relay, ARP inspection and IP source guard on their own Security pages, and Multicast is its own chapter', () => {
  const src = read('04-health.js');
  const order = ['aaa', 'security', 'acl'].map((k) => src.indexOf("{ key: '" + k + "'"));
  assert.ok(order[0] < order[1] && order[1] < order[2]);
  assert.match(src, /\{ key: 'aaa', title: '802\.1X and sign-in servers', page: 'dot1x'/);
  assert.match(src, /\{ key: 'security', title: 'DHCP Snooping', page: 'dhcpsrv'/);
  for (const [pg, title] of [['arpinsp', 'ARP Inspection Properties'], ['arpif', 'ARP Inspection Interface Settings'], ['arpacl', 'ARP Access Control'],
    ['arpvlan', 'ARP Inspection VLAN Settings'], ['ipsg', 'IP Source Guard Properties'], ['ipsgif', 'IP Source Guard Interface Settings'], ['ipsgdb', 'IP Source Guard Binding Database']]) {
    assert.ok(src.includes(pg + ": { title: '" + title + "', sections: ['" + title + "'] }"), pg);
  }
  assert.match(src, /tacacs: \{ title: 'TACACS\+ Client', sections: \['TACACS\+ Server Table', 'Accounting'\]/);
  assert.match(src, /radius: \{ title: 'RADIUS Client', sections: \['RADIUS Table', 'Accounting'\] \}/);
  assert.match(src, /\{ key: 'multicast', title: 'IGMP and MLD Snooping', page: 'mcast'/);
  // A page shows its cards in BUILTIN's order; only Health can be arranged.
  assert.match(read('06-panels.js'), /if \(page !== 'home'\) visible = visible\.sort\(\(a, b\) => at\(a\) - at\(b\)\);/);
});

test('Multicast snooping draws from the security reader, and a write there repaints both', () => {
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const SHARES_READER = \{ multicast: \['security'\], dos: \['security'\], reboot: \['maint'\], everyport: \['portfeatures', 'stpsettings', 'security', 'qos'\], mirror: \['portfeatures'\], rmon: \['monitor'\], sflow: \['monitor'\], swlog: \['logs'\], logservers: \['logs'\], restarts: \['logs', 'flash'\], signins: \['logs'\], conns: \['logs'\], qdrops: \['watch'\], stormdrops: \['watch'\], tcam: \['watch'\], poedetail: \['portfeatures'\], poemain: \['phonepower'\], medpolicy: \['phonepower'\], nbchecks: \['neighbours'\], acldenies: \['watch'\], fhspol: \['fhs'\], fhsattvlan: \['fhs'\], fhsattport: \['fhs'\], fhsbind: \['fhs'\], fhsstatus: \['fhs'\], fhsstats: \['fhs'\], ifstats: \['stats'\], etherlike: \['stats'\], gvrpstats: \['stats'\], eapstats: \['stats'\], rmonstats: \['stats'\], sflowstats: \['stats'\], bufstats: \['capture'\], singlepol: \['stats', 'qos'\], aggpol: \['stats', 'qos'\], sysset: \['admin'\], consoleset: \['admin'\], timerange: \['admin'\], recurring: \['admin'\], macaging: \['mactables'\], macreserved: \['mactables'\], cdpif: \['cdpsettings'\], cdplocal: \['cdpsettings'\], cdpstats: \['cdpsettings'\], sptprops: \['smartport'\], spttypes: \['smartport'\], sptif: \['smartport'\], mstpprops: \['stpsettings'\], mstpinst: \['stpsettings'\], mstpif: \['stpsettings'\], mstpvlan: \['stpsettings'\], bluetooth: \['adminextras'\], cbd: \['adminextras'\], bonjour: \['adminextras'\], asvgen: \['asv'\], asvif: \['asv'\], qosbw: \['qos'\], qosqshape: \['qos'\], snmpfilter: \['snmpfilters'\], ripprops: \['iprouting'\], ripset: \['iprouting'\], ripstats: \['iprouting'\], rippeers: \['iprouting'\], stdacl: \['iprouting'\], stdaclsrc: \['iprouting'\], arpproxy: \['iprouting'\], arpset: \['iprouting'\], routemaps: \['iprouting'\], rmbind: \['iprouting'\], pbroutes: \['iprouting'\], ipdtmap: \['iprouting'\], ipdtset: \['iprouting'\], dhcpsprops: \['dhcpserver'\], dhcpspools: \['dhcpserver'\], dhcpsexcl: \['dhcpserver'\], dhcpshosts: \['dhcpserver'\], dhcpsopts: \['dhcpserver'\], dhcpsbind: \['dhcpserver'\], opt82: \['dhcpserver'\], udprelay: \['dhcpserver'\] \};/);
  assert.match(fc, /for \(const \[other, readers\] of Object\.entries\(SHARES_READER\)\) if \(readers\.includes\(key\)\) sideRepaintOne\(s, other\);/);
  assert.match(read('04-health.js'), /const readerKeys = p\.key === 'everyport' \? epView\(s\)\.readers : \(SHARES_READER\[p\.key\] \|\| \[p\.key\]\);/);
  assert.match(read('11-panel-bodies.js'), /if \(key === 'multicast'\) \{ paintMulticastPanel\(s, body, p\); return; \}/);
  assert.match(read('06-panels.js'), /'security', 'multicast', 'qos', 'everyport', 'mirror', 'portchannels', 'flash', 'reboot', 'voice', 'dhcp', 'dos', 'fhs', 'fhspol', 'fhsattvlan', 'fhsattport', 'fhsbind', 'fhsstatus', 'fhsstats', 'rmon', 'sflow', 'arp', 'swlog', 'logservers', 'restarts', 'signins', 'conns', 'nbchecks', 'acldenies', 'qdrops', 'stormdrops', 'tcam', 'poedetail', 'access', 'poemain', 'medpolicy', 'portutil', 'ifstats', 'etherlike', 'gvrpstats', 'eapstats', 'rmonstats', 'sflowstats', 'bufstats', 'singlepol', 'aggpol', 'sysset', 'consoleset', 'timerange', 'recurring', 'macaging', 'macreserved', 'cdpif', 'cdplocal', 'cdpstats', 'sptprops', 'spttypes', 'sptif', 'mstpprops', 'mstpinst', 'mstpif', 'mstpvlan', 'bluetooth', 'cbd', 'bonjour', 'autovoice', 'asvgen', 'asvif', 'qosbw', 'qosqshape', 'snmpfilter', 'ripprops', 'ripset', 'ripstats', 'rippeers', 'stdacl', 'stdaclsrc', 'arpproxy', 'arpset', 'routemaps', 'rmbind', 'pbroutes', 'ipdtmap', 'ipdtset', 'opt82', 'udprelay', 'dhcpsprops', 'dhcpspools', 'dhcpsexcl', 'dhcpshosts', 'dhcpsopts', 'dhcpsbind', 'dot1xhosts'\]\);/);
});

test('the switch-wide security settings are setting rows with switches, not Turn on/off tables', () => {
  const sec = read('30-switch-security.js');
  assert.doesNotMatch(sec, /'Turn off', \(e\)/);
  assert.doesNotMatch(sec, /\['Setting', 'Now', ''\]/);
  assert.match(sec, /mountSettings\(body, s, p, 'sec:sw', \[/);
  assert.match(sec, /mountSettings\(body, s, p, 'mc:sw', \[/);
  // DHCP snooping and ARP inspection ask twice to turn off (B8).
  assert.match(sec, /dhcp\.enabled, '\/api\/security\/dhcp', 'enabled', 'DHCP snooping', true\)/);
  assert.match(sec, /arp\.enabled, '\/api\/security\/arp', 'enabled', 'ARP inspection', true\)/);
  // One Change per VLAN, whose Apply asks twice when it turns anything off.
  assert.match(sec, /\['VLAN', 'DHCP snooping', ''\]/);
  assert.match(sec, /\['VLAN', 'ARP inspection', 'Fixed-address list', 'Forwarded', 'Dropped', 'Wrong MAC or IP', ''\]/);
  assert.match(sec, /\{ when: turningOff, danger: true, confirmText: 'Tap again to turn off' \}/);
});

test('802.1X is three setting rows that apply at once, and the RADIUS and TACACS+ servers are a table each', () => {
  const aaa = read('09-aaa.js');
  assert.match(aaa, /settingRow\('on', 'Port-based authentication'/);
  assert.match(aaa, /\{ danger: true, label: 'Port-based authentication'/);
  assert.match(aaa, /type: 'Gauge', value: parseInt\(val, 10\)/);   // the guest VLAN is written as a Gauge
  assert.match(aaa, /title: 'RADIUS Table'/);
  assert.match(aaa, /title: 'TACACS\+ Server Table'/);
  assert.match(aaa, /cols: \['Address', 'Used for', 'Order', 'Status', ''\]/);
  assert.match(aaa, /add: '\+ RADIUS server'/);
  assert.match(aaa, /add: '\+ TACACS\+ server'/);
  assert.match(aaa, /headBtn\(k\.add, \(\) => openAaaServer\(s, k\.kind, null\)\)/);
});

test('Access lists are a list with Open, and "+ New access list" sits in the card header', () => {
  const acl = read('14-acl.js');
  assert.match(acl, /setHeadActions\(p, s\.target \? headBtn\('\+ New access list'/);
  assert.match(acl, /\['Name', 'Kind', 'Rules', 'Used on', ''\]/);
  assert.match(acl, /s\.aclOpen = s\.aclOpen \|\| new Set\(\);/);
});

test('every card is open, and an older saved layout opens its folded cards', () => {
  const h = read('04-health.js');
  assert.match(h, /const LAYOUT_V = 6;/);
  assert.match(h, /for \(const pn of s\.panels\) pn\.collapsed = false;/);
  assert.doesNotMatch(h, /foldsByDefault/);
});

test('PoE sits on Health right under the front panel, and an older saved layout moves it there', () => {
  const h = read('04-health.js');
  const keys = Array.from(h.matchAll(/\{ key: '(\w+)', title: '([^']*)', page: '(\w+)'/g)).map((m) => m.slice(1));
  const i = keys.findIndex((k) => k[0] === 'poedetail');
  assert.deepEqual(keys[i], ['poedetail', 'PoE Statistics', 'home']);
  assert.equal(keys[i - 1][0], 'frontpanel');
  assert.doesNotMatch(h, /PoE on every port/);
  assert.match(h, /\(pn\.v \|\| 0\) < 6/);
  assert.match(h, /s\.panels\.splice\(s\.panels\.findIndex\(\(pn\) => pn\.key === 'frontpanel'\) \+ 1, 0, poe\);/);
});

// ---- v1.21: Ports (design v3) ----

function everyPortCtx() {
  const ctx = vm.createContext({ cellValue: (c) => (c && typeof c === 'object' ? (c.display !== undefined ? c.display : c.value) : c), sentenceCase: (t) => (t ? t[0].toUpperCase() + t.slice(1) : t) });
  vm.runInContext(read('35-every-port.js'), ctx);
  return ctx;
}

test('the port defaults sit before the neighbours, PoE Properties before its Settings, and Every port shows one view on each of its pages; mirroring is under Diagnostics', () => {
  const h = read('04-health.js');
  const at = (k) => h.indexOf("{ key: '" + k + "'");
  assert.ok(at('portfeatures') < at('medpolicy') && at('medpolicy') < at('connected') && at('connected') < at('poemain') && at('poemain') < at('everyport') && at('everyport') < at('portchannels'));
  assert.match(h, /\{ key: 'poemain', title: 'Properties', page: 'poe'/);
  assert.match(h, /\{ key: 'portfeatures', title: 'Port defaults', page: 'neighbors'/);
  for (const [pg, title, view] of [['ports', 'Ports', 'status'], ['poeset', 'Settings', 'poe'], ['vlanports', 'Port VLAN Membership', 'vlans'], ['portsec', 'Port Security', 'security'],
    ['storm', 'Storm Control Settings', 'storm'], ['lldpport', 'Port Settings', 'lldp'], ['udldport', 'UDLD Interface Settings', 'udld'],
    ['greenport', 'Port Settings', 'green'], ['ouiport', 'Telephony OUI Interface', 'oui']]) {
    assert.ok(h.includes(pg + ": { title: '" + title + "', view: '" + view + "' }"), pg);
  }
  assert.match(read('35-every-port.js'), /const epView = \(s\) => \{ const spec = pageSpecOf\(s, 'everyport'\);/);
  assert.doesNotMatch(read('35-every-port.js'), /ep-chips|s\.epView/);
  assert.match(h, /\{ key: 'mirror', title: 'SPAN Sessions', page: 'mirror'/);
  const pb = read('11-panel-bodies.js');
  assert.match(pb, /if \(key === 'everyport'\) \{ paintEveryPortPanel\(s, body, p\); return; \}/);
  assert.match(pb, /if \(key === 'mirror'\) \{ paintMirrorPanel\(s, body, p\); return; \}/);
  assert.doesNotMatch(pb, /buildPortChannels\(s, body, h, \(title/);
});

test('Every port has eleven views, each naming the readers it needs and its change', () => {
  const ctx = everyPortCtx();
  const views = JSON.parse(JSON.stringify(ctx.EP_VIEWS || vm.runInContext('EP_VIEWS', ctx)));
  assert.deepEqual(views.map((v) => v.label), ['Port Settings', 'VLANs', 'PoE', 'Security', 'Spanning tree', 'QoS', 'Storm control', 'LLDP', 'UDLD', 'Green Ethernet', 'Telephony OUI']);
  assert.deepEqual(JSON.parse(JSON.stringify(vm.runInContext("epColumns('security')", ctx))), ['802.1X', 'Port lock', 'Action on violation', 'DHCP snooping', 'ARP inspection']);
  assert.deepEqual(JSON.parse(JSON.stringify(vm.runInContext("epColumns('storm')", ctx))), ['Unknown unicast', 'Multicast', 'Broadcast']);
  assert.deepEqual(views.find((v) => v.key === 'stp').readers, ['stpsettings']);
  assert.equal(views.find((v) => v.key === 'stp').change, 'Change spanning tree');
  assert.deepEqual(JSON.parse(JSON.stringify(vm.runInContext("epColumns('stp')", ctx))), ['STP', 'Edge port', 'Root guard', 'BPDU guard', 'BPDU handling', 'Port role', 'Path cost']);
});

test('a speed reads in Gb/s or Mb/s, from a number or the collection’s cell', () => {
  const ctx = everyPortCtx();
  const sw = vm.runInContext('speedWords', ctx);
  assert.equal(sw(1000), '1 Gb/s');
  assert.equal(sw(2500), '2.5 Gb/s');
  assert.equal(sw({ value: 100, display: '100 Mbps' }), '100 Mb/s');
  assert.equal(sw({ display: '1,000 Mbps' }), '1 Gb/s');
  assert.equal(sw(0), '—');
});

test('a port’s VLAN and what is plugged in read as words', () => {
  const ctx = everyPortCtx();
  const vw = vm.runInContext('vlanWords', ctx);
  assert.equal(vw({ detail: { sw: { mode: 'access', untagged: ['10'] } } }), 'Access 10');
  assert.equal(vw({ detail: { sw: { mode: 'trunk', untagged: ['998'], tagged: ['998', '10', '20', '30'] } } }), 'Trunk 998 + 3');
  assert.equal(vw({ detail: { sw: { l2l3: 'L3' } } }), 'Routed');
  const pw = vm.runInContext('pluggedWords', ctx);
  const r = (alias) => ({ rlifPresentAlias: { value: alias }, rlifPresentDescr: { value: 'GigabitEthernet1/0/1' } });
  assert.equal(pw({ r: r('Camera, lobby'), st: {} }), 'Camera, lobby');
  assert.equal(pw({ r: r(''), uplink: 'sw-closet-2', st: {} }), 'Faces sw-closet-2');
  assert.equal(pw({ r: r(''), st: { cls: 'shut' } }), 'Shut down by an admin');
  assert.equal(pw({ r: r(''), st: { up: false } }), 'Nothing plugged in');
});

test('a member port names its port channel; a key of 0 or its own ifIndex is no channel', () => {
  const ctx = everyPortCtx();
  const m = vm.runInContext('lagOfPorts', ctx)({
    interfaces: [{ index: 5, rlifPresentName: { value: 'gi1/0/5' } }, { index: 1000, rlifPresentName: { value: 'Po1' } }],
    lagPortKey: [{ index: 5, dot3adAggPortActorAdminKey: { value: '1,000' } }, { index: 6, dot3adAggPortActorAdminKey: { value: 0 } }, { index: 7, dot3adAggPortActorAdminKey: { value: 7 } }]
  });
  assert.equal(m.get('5'), 'Po1');
  assert.equal(m.has('6'), false);
  assert.equal(m.has('7'), false);
});

test('changing several ports goes port by port, names the ones refused, and two-taps what can cut a link', () => {
  const ep = read('35-every-port.js');
  assert.match(ep, /failed\.push\(x\.name \+ ': ' \+ \(r\.error \|\| 'refused'\)\)/);
  assert.match(ep, /if \(good\) markConfigDirty\(s\);/);
  assert.match(ep, /\{ when: \(\) => \{ const w = picked\(\); return w\.admin === 'down' \|\| !!\(w\.autoneg \|\| w\.speed \|\| w\.duplex\); \}, danger: true,/);
  assert.match(ep, /\{ danger: true, confirmText: 'Tap again to change the VLANs', explain: 'The links on these ports may drop for a moment\.' \}/);
  assert.match(ep, /\{ label: 'Leave as it is', value: '' \}/);
});

test('the Overview Ports table has the mock-up columns, and its actions say what they do', () => {
  const pb = read('11-panel-bodies.js');
  assert.match(pb, /const headers = \['Port', 'Link', 'Speed', 'VLAN', 'Power', 'Plugged in', ''\];/);
  assert.doesNotMatch(pb, /poe-head/);
  const pp = read('07-ports.js');
  assert.match(pp, /actBtnConfirm\('Restart power'/);
  assert.match(pp, /actBtnConfirm\(down \? 'Shut down' : 'Turn on'/);
  assert.match(pp, /actBtn\('Open port'/);
});

test('port channels list only channels with members, with + New port channel in the header', () => {
  const pc = read('10-port-channels.js');
  assert.match(pc, /mountInto\(body, s, p, 'channels', \['Channel', 'Members', 'Mode', 'Status', ''\], rows\);/);
  assert.match(pc, /const used = chans\.filter\(\(x\) => x\.members\.length\);/);
  assert.match(pc, /headBtn\('\+ New port channel'/);
});

// ---- v1.22: VLANs, Spanning tree, QoS (design v3) ----

test('a number setting keeps Set off until the box holds a different whole number in range', () => {
  const { el } = fakeDom();
  const ctx = vm.createContext({ el, clear() {}, selectInput() {}, withConfirm() {}, mountInto() {}, cellValue: (c) => c });
  vm.runInContext(read('34-settings.js'), ctx);
  let sent = null;
  const w = ctx.numberSet(11, 1, 4094, (n) => { sent = n; }, 'Voice VLAN');
  const [box, btn] = w.children;
  assert.equal(btn.disabled, true);
  box.value = '5000'; for (const f of box.listeners.input) f();
  assert.equal(btn.disabled, true);
  box.value = '20'; for (const f of box.listeners.input) f();
  assert.equal(btn.disabled, false);
  btn.click();
  assert.equal(sent, 20);
});

test('a number setting says its range and the switch default, as the switch page does', () => {
  const { el } = fakeDom();
  const ctx = vm.createContext({ el, clear() {}, selectInput() {}, withConfirm() {}, mountInto() {}, cellValue: (c) => c });
  vm.runInContext(read('34-settings.js'), ctx);
  const w = ctx.numberSet(300, 30, 86400, () => {}, 'Wait', { unit: 's', dflt: 300 });
  const kids = w.children.map((c) => c.className || c.tagName);
  assert.deepEqual(kids, ['set-num', 'set-unit', 'btn head-btn', 'set-hint']);
  assert.equal(w.children[3].textContent, '(Range: 30 - 86400, Default: 300)');
  // No default known: the range alone.
  assert.equal(ctx.numberSet(1, 0, 7, () => {}, 'CoS').children[2].textContent, '(Range: 0 - 7)');
  const f = ctx.rangeHint(1, 99, null);
  assert.equal(f.textContent, '(Range: 1 - 99)');
});

test('a timer is the switch\'s pair: the preset, or User Defined, which opens the box', () => {
  const { el } = fakeDom();
  const ctx = vm.createContext({ el, clear() {}, selectInput() {}, withConfirm() {}, mountInto() {}, cellValue: (c) => c });
  vm.runInContext(read('34-settings.js'), ctx);
  let sent;
  // The switch holds Immediate (0): the preset is picked and the box is greyed.
  const w = ctx.numberSet(0, 30, 180, (n) => { sent = n; }, 'Guest VLAN timeout', { unit: 's', preset: { label: 'Immediate', value: 0 } });
  const [pair, box, , btn, hint] = w.children;
  const [preset, user] = pair.children;
  assert.equal(pair.className, 'seg set-pair');
  assert.equal(preset.textContent, 'Immediate');
  assert.equal(user.textContent, 'User Defined');
  assert.equal(preset.getAttribute('aria-pressed'), 'true');
  assert.equal(box.disabled, true);
  assert.equal(btn.disabled, true);
  assert.equal(hint.textContent, '(Range: 30 - 180)');
  user.click();
  assert.equal(box.disabled, false);
  assert.equal(user.getAttribute('aria-pressed'), 'true');
  box.value = '60'; for (const f of box.listeners.input) f();
  assert.equal(btn.disabled, false);
  btn.click();
  assert.equal(sent, 60);
  // A user value back to the preset: Set sends the preset's value.
  const w2 = ctx.numberSet(90, 30, 180, (n) => { sent = n; }, 'T', { preset: { label: 'Immediate', value: 0 } });
  assert.equal(w2.children[1].disabled, false);
  w2.children[0].children[0].click();
  assert.equal(w2.children[1].disabled, true);
  assert.equal(w2.children[2].disabled, false);
  w2.children[2].click();
  assert.equal(sent, 0);
  // Use Default names the default, and "none" presets send null.
  const w3 = ctx.numberSet(30, 5, 32768, () => {}, 'TLV', { unit: 's', dflt: 30, useDefault: true });
  assert.equal(w3.children[0].children[0].textContent, 'Use Default');
  assert.equal(w3.children[4].textContent, '(Range: 5 - 32768, Default: 30)');
  const w4 = ctx.numberSet(null, 0, 65535, (n) => { sent = n; }, 'Most', { preset: { label: 'No Limit', value: null } });
  assert.equal(w4.children[1].value, '');
  w4.children[0].children[1].click();
  assert.equal(w4.children[1].value, '0');
  w4.children[0].children[0].click();
  assert.equal(w4.children[2].disabled, true);
});

test('VLANs: + New VLAN in the header, words for none and unnamed, Voice VLAN as setting rows', () => {
  const v = read('08-vlans.js');
  assert.match(v, /setHeadActions\(p, s\.target \? headBtn\('\+ New VLAN'/);
  assert.doesNotMatch(v, /addControl\('New VLAN'/);
  assert.match(v, /\/\^\\\(none\\\)\$\/i\.test\(t\) \? 'None'/);
  assert.match(v, /mountSettings\(body, s, p, 'voice:set', vRows\);/);
  // Two active voice modes still swap through Off.
  assert.match(v, /if \(curMode !== 0 && mode !== 0\) \{/);
});

test('Spanning tree and QoS switch-wide settings are setting rows; a new STP mode asks twice', () => {
  const st = read('29-stp-settings.js');
  assert.doesNotMatch(st, /\['Setting', 'Now', ''\]/);
  assert.match(st, /mountSettings\(body, s, p, 'stp:global', \[/);
  assert.match(st, /choiceSet\(modeOpts, d\.mode \|\| '', [^\n]*'STP operation mode',\n\s*\{ confirm: \{ danger: true, confirmText: 'Tap again to change the mode', explain: 'Traffic stops for a few seconds while the switch works the tree out again\.' \} \}\);/);
  // The hint names the card that changes many ports, not the old Every port page.
  assert.match(st, /use \+ Change ports on the STP Interface Settings card\./);
  assert.doesNotMatch(st, /Ports > Every port/);
  const q = read('32-qos.js');
  assert.match(q, /mountSettings\(body, s, p, 'qos:global', \[/);
  assert.match(q, /const QOS_MODE_WORDS = \{ disable: 'Disable', basic: 'Basic', advanced: 'Advanced' \};/);
});

// ---- v1.23: IP and routing, Administration (design v3) ----

test('IP and routing: routing and DNS client are setting rows, sub-headings carry their add buttons, routes name their interface', () => {
  const ip = read('15-ipv4-addressing.js');
  assert.match(ip, /mountSettings\(body, s, p, 'ip:global', \[/);
  assert.match(ip, /subHead\(title, note, addLabel && s\.target \? headBtn\('\+ ' \+ addLabel, onAdd\) : null\)/);
  assert.match(ip, /l3Iface\(s, num\(r\.ipCidrRouteIfIndex\)\)\.name/);
  assert.doesNotMatch(ip, /\\uD83D\\uDD12/);   // no padlock emoji
  assert.match(read('31-ipv6-addressing.js'), /sub\('IPv6 Interface Table'/);
});

test('an IPv6 DNS server row index decodes to its address', () => {
  const core = read('01-core.js');
  const acl = read('14-acl.js');
  const ctx = vm.createContext({});
  vm.runInContext(slice(acl, '  function hexToIpv6(hex) {', '\n  }\n'), ctx);
  vm.runInContext(slice(core, '  function dnsV2ServerIndex(idx) {', '\n  }\n'), ctx);
  const r = vm.runInContext("dnsV2ServerIndex('1.1.1.2.16.32.1.13.184.9.153.0.0.0.0.0.0.0.0.0.83.0.1')", ctx);
  assert.equal(r.addr, '2001:db8:999::53');
  assert.equal(vm.runInContext("dnsV2ServerIndex('1.1.1.1.4.8.8.8.8.0')", ctx).addr, '8.8.8.8');
});

test('Administration: the clock, SNTP and management access are setting rows; turning a way in off asks twice', () => {
  const sys = read('27-system.js');
  assert.match(sys, /mountSettings\(body, s, p, 'system:clock', \[/);
  assert.match(sys, /mountSettings\(body, s, p, 'system:access', \[/);
  assert.match(sys, /\{ label, danger: true \}\);/);
  assert.match(sys, /if \(on && onCount === 1\) return \{ v: 'On, the only way in'/);
  assert.match(read('17-snmp-config.js'), /headBtn\('\+ ' \+ addLabel, onAdd\)/);
});

// ---- v1.24: Maintenance, Diagnostics (design v3) ----

test('Maintenance: install and reboot are setting rows; images keep their keyed table', () => {
  const m = read('26-maint.js');
  assert.match(m, /mountSettings\(body, s, p, 'maint:install', \[settingRow\('install', 'Install firmware',/);
  assert.match(m, /mountSettings\(body, s, p, 'maint:reboot', \[/);
  assert.match(m, /el\('div', 'card-sub fw-now', ''\)/);
  assert.match(m, /function paintRebootPanel\(s, body, p\)/);
  assert.match(m, /mountInto\(body, s, p, 'maint:images'/);
  assert.match(m, /actBtnConfirm\('Start this next'/);
});

test('Diagnostics: mirroring and captures put their add button in the card header', () => {
  const pf = read('28-port-features.js');
  assert.match(pf, /setHeadActions\(p, headBtn\('\+ Start mirroring'/);
  assert.match(pf, /function buildMirrorForm\(s, ports, pane, close\)/);
  const fc = read('16-flash-capture.js');
  assert.match(fc, /setHeadActions\(p, headBtn\('\+ New capture'/);
  assert.match(fc, /el\('div', 'card-sub flash-free', ''\)/);
  assert.doesNotMatch(fc, /Captures on the switch/);
});

// ---- v1.25: Overview health tiles (design v3) ----

test('Health tiles: PoE, Temperature, CPU, CPU input rate, Flash free and Clock', () => {
  const sh = read('33-shell.js');
  const ctx = vm.createContext({
    cellValue: (c) => (c == null ? c : (c.display !== undefined ? c.display : c.value)),
    latestOf: () => null,
    derivePorts: () => ({ ports: [], poeByPort: new Map() }),
    facePorts: () => ({ ports: [{ index: 3, rlifPresentName: { display: 'gi1/0/3' } }] }),
    frontPortState: () => ({ fault: true }),
    faceLabel: (n) => n.replace(/^\D+\d+\/\d+\//, ''),
    groupNum: (n) => String(n),
    durWords: (x) => x + ' seconds',
    agoWords: (x) => x + ' seconds ago',
    fmtBytes: (n) => Math.round(n / 1024) + ' KB'
  });
  vm.runInContext(slice(sh, '  const CLOCK_TILE_WORDS', '};\n'), ctx);
  vm.runInContext(slice(sh, '  function healthTiles(s, h) {', '\n  }\n'), ctx);
  const sc = (v) => ({ value: v, display: String(v) });
  ctx.h = {
    summary: { poeBudgetW: 375, poeUsedW: 13, maxTempC: 51, stpIsRoot: false, flashFreePct: 54.3, cpuInputPps: 12 },
    scalars: {
      rlCpuUtilDuringLastMinute: sc(7), dot1dStpRootPort: { value: 1000, display: 'Po1' },
      dot1dStpTopChanges: sc(4), dot1dStpTimeSinceTopologyChange: sc(900000),
      rlFileFreeSizeOfFlash: sc(162 * 1024), rlFileTotalSizeOfFlash: sc(298 * 1024),
      rlClockStatus: sc(3), rlSntpUnicastAdminState: sc(1), rlSntpTimeSinceLastSync: sc(60)
    },
    fans: [{ rlEnvMonFanState: sc(1) }], psus: [{ rlEnvMonSupplyState: sc(1) }]
  };
  const t = JSON.parse(vm.runInContext('JSON.stringify(healthTiles({ history: [] }, h))', ctx));
  assert.deepEqual(t.poe, { used: 13, budget: 375, faults: ['3'], level: 'crit' });
  assert.deepEqual(t.temp, { c: 51, note: 'Fans and power OK', ok: true, level: 'good' });
  assert.deepEqual(t.cpu, { pct: 7, note: '1 min average', level: 'good' });
  assert.equal(t.stp, undefined);
  assert.deepEqual(t.pps, { now: 12, note: 'Packets a second', level: 'good' });
  assert.deepEqual(t.flash, { pct: 54, note: '162 of 298 KB', level: 'good' });
  assert.deepEqual(t.clock, { word: 'In sync', note: 'SNTP, 60 seconds ago', level: 'good' });
  // A fan that has stopped turns the Temperature tile red.
  ctx.h.fans = [{ rlEnvMonFanState: { value: 3, display: 'critical' } }];
  const t2 = JSON.parse(vm.runInContext('JSON.stringify(healthTiles({ history: [] }, h))', ctx));
  assert.equal(t2.temp.note, '1 fan not OK');
  assert.equal(t2.temp.level, 'crit');
});

test('the Clock scalars are read but never count as a failed read', () => {
  const dir = path.join(__dirname, '..', 'go', 'internal', 'health');
  const catalog = fs.readFileSync(path.join(dir, 'catalog.go'), 'utf8');
  assert.match(catalog, /var clockScalars = \[\]string\{"rlClockStatus\.0", "rlSntpUnicastAdminState\.0", "rlSntpTimeSinceLastSync\.0"\}/);
  assert.match(catalog, /var optionalScalars = map\[string\]bool\{"rlClockStatus": true, "rlSntpUnicastAdminState": true, "rlSntpTimeSinceLastSync": true\}/);
  assert.match(fs.readFileSync(path.join(dir, 'collect.go'), 'utf8'), /if !optionalScalars\[key\] \{/);
});

// ---- v2.0: a page with more than two cards lists them as jump links ----

test('a page with more than two cards lists them as jump links under its heading', () => {
  const pg = read('36-pages.js');
  assert.match(pg, /function paintPageHead\(s, page\)/);
  assert.match(pg, /cards\.length > 2/);
});

// ---- v1.27: Voice VLAN and Reboot as their own cards; headings explain in sentences ----

test('Voice VLAN, Files on flash and Reboot are pages of their own', () => {
  const health = read('04-health.js');
  assert.match(health, /\{ key: 'voice', title: 'Properties', page: 'voice'/);
  assert.match(health, /voice: \['voiceOUI', 'voiceLocalSrc', 'scalars'\]/);
  assert.match(health, /\{ key: 'flash', title: 'File Directory', page: 'flash'/);
  assert.match(health, /\{ key: 'reboot', title: 'Reboot', page: 'reboot'/);
  const bodies = read('11-panel-bodies.js');
  assert.match(bodies, /if \(key === 'voice'\) \{ paintVoicePanel\(s, body, p\); return; \}/);
  const vl = read('08-vlans.js');
  assert.match(vl, /function paintVoicePanel\(s, body, p\)/);
  assert.doesNotMatch(vl, /Where the settings come from|the one marked In use/);
  // The local sources are the switch's Auto Voice VLAN page, not Properties.
  assert.doesNotMatch(vl, /Settings sent to phones/);
  assert.match(vl, /function paintAutoVoicePanel\(s, body, p\)/);
  assert.match(vl, /subHead\('Voice VLAN Local Source Table', ''\)/);
});

test('a sub-heading\'s explanation is a sentence on its own line; a count stays beside it', () => {
  const st = read('34-settings.js');
  const ctx = vm.createContext({});
  vm.runInContext(slice(st, '  function asSentence(text) {', '\n  }\n'), ctx);
  assert.equal(vm.runInContext("asSentence('the servers the switch asks')", ctx), 'The servers the switch asks.');
  assert.equal(vm.runInContext("asSentence('Already a sentence.')", ctx), 'Already a sentence.');
  assert.match(st, /const explains = typeof note === 'string' && note\.length > 24;/);
  assert.match(st, /if \(explains\) node\.appendChild\(el\('p', 'sub-desc', asSentence\(note\)\)\);/);
});

test('the SFP modules (Optical Module Status) are a section of Health > Health and Power, drawn from the watch reader', () => {
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const ALSO_READS = \{ hardware: \['watch'\] \};/);
  assert.match(fc, /for \(const \[other, readers\] of Object\.entries\(ALSO_READS\)\) if \(readers\.includes\(key\)\) sideRepaintOne\(s, other\);/);
  assert.match(read('04-health.js'), /for \(const k of ALSO_READS\[p\.key\] \|\| \[\]\) panelLoad\(s, k\);/);
  assert.match(read('11-panel-bodies.js'), /paintSfpSection\(s, body, p, section\);/);
  const src = read('04-health.js');
  assert.doesNotMatch(src, /key: 'sfp'/);
  assert.match(src, /s\.health\.sensors\.length \|\| s\.health\.stack\.length \|\| s\.health\.inventory\.length \|\|\n\s+sfpRows\(s\)\.length\)/);
});
