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

test('Security holds 802.1X and sign-in servers, DHCP snooping and ARP inspection, then Access lists; multicast is with VLANs', () => {
  const src = read('04-health.js');
  const order = ['aaa', 'security', 'acl'].map((k) => src.indexOf("{ key: '" + k + "'"));
  assert.ok(order[0] < order[1] && order[1] < order[2]);
  assert.match(src, /\{ key: 'aaa', title: '802\.1X and sign-in servers', page: 'config', group: 'security'/);
  assert.match(src, /\{ key: 'security', title: 'DHCP snooping and ARP inspection', page: 'config', group: 'security'/);
  assert.match(src, /\{ key: 'multicast', title: 'Multicast snooping', page: 'config', group: 'vlans'/);
  // Configuration follows BUILTIN's order, since its cards cannot be dragged.
  assert.match(read('06-panels.js'), /\.sort\(\(a, b\) => at\(a\) - at\(b\)\);/);
});

test('Multicast snooping draws from the security reader, and a write there repaints both', () => {
  const fc = read('16-flash-capture.js');
  assert.match(fc, /const SHARES_READER = \{ multicast: 'security' \};/);
  assert.match(fc, /for \(const \[other, reader\] of Object\.entries\(SHARES_READER\)\) if \(reader === key\) sideRepaintOne\(s, other\);/);
  assert.match(read('04-health.js'), /const readerKey = SHARES_READER\[p\.key\] \|\| p\.key;/);
  assert.match(read('11-panel-bodies.js'), /if \(key === 'multicast'\) \{ paintMulticastPanel\(s, body, p\); return; \}/);
  assert.match(read('06-panels.js'), /'security', 'multicast', 'qos'\]\);/);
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
  assert.match(sec, /\['VLAN', 'DHCP snooping', 'ARP inspection', 'Fixed-address list', 'Dropped', ''\]/);
  assert.match(sec, /\{ when: turningOff, danger: true, confirmText: 'Tap again to turn off' \}/);
});

test('802.1X is three setting rows that apply at once, and the sign-in servers are one table', () => {
  const aaa = read('09-aaa.js');
  assert.match(aaa, /settingRow\('on', 'Port-based sign-in \(802\.1X\)'/);
  assert.match(aaa, /\{ danger: true, label: 'Port-based sign-in \(802\.1X\)'/);
  assert.match(aaa, /type: 'Gauge', value: parseInt\(val, 10\)/);   // the guest VLAN is written as a Gauge
  assert.match(aaa, /\['Type', 'Address', 'Used for', 'Order', 'Status', ''\]/);
  assert.match(aaa, /headBtn\('\+ RADIUS server'/);
  assert.match(aaa, /headBtn\('\+ TACACS\+ server'/);
});

test('Access lists are a list with Open, and "+ New access list" sits in the card header', () => {
  const acl = read('14-acl.js');
  assert.match(acl, /setHeadActions\(p, s\.target \? headBtn\('\+ New access list'/);
  assert.match(acl, /\['Name', 'Kind', 'Rules', 'Used on', ''\]/);
  assert.match(acl, /s\.aclOpen = s\.aclOpen \|\| new Set\(\);/);
});

test('Configuration cards open by default, and an older saved layout opens them once', () => {
  const h = read('04-health.js');
  assert.match(h, /const foldsByDefault = \(b\) => b\.page === 'overview' && !OPEN_BY_DEFAULT\.has\(b\.key\);/);
  assert.match(h, /const LAYOUT_V = 4;/);
  assert.match(h, /if \(v < 4\) \{\n\s+for \(const pn of s\.panels\) if \(pn\.kind === 'builtin' && panelPage\(pn\) === 'config'\) pn\.collapsed = false;/);
});
