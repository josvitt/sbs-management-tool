'use strict';

/**
 * The management access list over SNMP: which addresses, ports and
 * services may manage the switch (CISCOSB-mnginf, vendor 101.89).
 *
 * Encoded from rows the switch made itself from configuration lines on a
 * C1300 (4.1.9.92, probe of 2 Dec 2026, docs/SWITCH-NOTES.md), and proven
 * by writing the same rows back over SNMP:
 *
 *   rlMngInfEnable 89.2 (TruthValue), rlMngInfActiveListName 89.3
 *   rlMngInfListInetTable 89.6.1, index: list name (length first), priority
 *     .3 IfIndex (Unsigned32, 0: any VLAN), .4 address type (1 IPv4, 2 IPv6),
 *     .5 address (4 or 16 bytes, all zero: any address), .6 IPv4 mask
 *     (IpAddress, 255.255.255.255 when there is no IPv4 prefix), .7 service
 *     (0 any, 1 telnet, 2 snmp, 3 http, 4 https, 5 ssh), .8 action
 *     (0 permit, 1 deny), .9 row status, .10 prefix length (32 when there
 *     is none, also for IPv4), .11 port IfIndex (Unsigned32, 0: any port)
 *   The switch also mirrors IPv4 rules into rlMngInfListTable (89.4); the
 *   app reads and writes the Inet table only.
 *
 * A rule is made with all its columns and createAndGo in one PDU (the form
 * the switch took for every rule kind) and removed with destroy. A list is
 * its rules: it exists while it has one.
 *
 * Lock-out guard: a change is refused when the active list would then deny
 * SNMP from this app's own address (rules are checked in priority order,
 * first match wins, and a list ends in an implicit deny, as on the switch).
 */

const net = require('net');
const { walkSubtree, num, truth, text } = require('./switch-read');
const { setVarbinds, tryForms, getInt, I, G, OCT, ROW } = require('./snmp-write');
const snmp = require('net-snmp');

const V = '1.3.6.1.4.1.9.6.1.101';
const MNG = V + '.89';
const ENABLE = MNG + '.2.0';
const ACTIVE = MNG + '.3.0';
const RULES = MNG + '.6.1';

const SERVICE = { 0: 'any', 1: 'telnet', 2: 'snmp', 3: 'http', 4: 'https', 5: 'ssh' };
const SERVICE_CODE = { any: 0, telnet: 1, snmp: 2, http: 3, https: 4, ssh: 5 };

function stringIndex(str) {
  const b = Buffer.from(String(str), 'utf8');
  return b.length + '.' + Array.from(b).join('.');
}
const ruleOid = (col, list, priority) => RULES + '.' + col + '.' + stringIndex(list) + '.' + priority;

/** Address bytes (a Buffer, or the walk's spaced hex) as text. */
function addressText(type, v) {
  let bytes = null;
  if (Buffer.isBuffer(v)) bytes = Array.from(v);
  else if (typeof v === 'string' && /^([0-9a-f]{2})( [0-9a-f]{2})*$/i.test(v)) bytes = v.split(' ').map((h) => parseInt(h, 16));
  else if (typeof v === 'string' && net.isIP(v)) return v;
  if (!bytes || bytes.every((b) => b === 0)) return '';
  if (type === 1 && bytes.length === 4) return bytes.join('.');
  if (type === 2 && bytes.length === 16) {
    const parts = [];
    for (let i = 0; i < 16; i += 2) parts.push(((bytes[i] << 8) | bytes[i + 1]).toString(16));
    return parts.join(':').replace(/(^|:)0(:0)+(:|$)/, '::');
  }
  return '';
}

function maskToPrefix(mask) {
  const m = String(mask || '');
  if (!net.isIPv4(m)) return null;
  const bits = m.split('.').map(Number).map((n) => n.toString(2).padStart(8, '0')).join('');
  return /^1*0*$/.test(bits) ? bits.indexOf('0') === -1 ? 32 : bits.indexOf('0') : null;
}
function prefixToMask(p) {
  const bits = '1'.repeat(p) + '0'.repeat(32 - p);
  return [0, 8, 16, 24].map((i) => parseInt(bits.slice(i, i + 8), 2)).join('.');
}

/** Every rule of every list, sorted by list then priority. */
async function readRules(session) {
  const rows = new Map();
  for (const vb of await walkSubtree(session, RULES)) {
    const tail = vb.oid.slice(RULES.length + 1).split('.').map(Number);
    const col = tail.shift();
    const key = tail.join('.');
    if (!rows.has(key)) rows.set(key, { index: tail, cols: {} });
    rows.get(key).cols[col] = vb.value;
  }
  const out = [];
  for (const { index, cols: c } of rows.values()) {
    const len = index[0];
    if (!Number.isFinite(len) || index.length !== len + 2) continue;
    const type = Number(c[4]);
    const address = addressText(type, c[5]);
    const prefix = num(c[10]);
    out.push({
      list: Buffer.from(index.slice(1, 1 + len)).toString('utf8'),
      priority: index[1 + len],
      action: Number(c[8]) === 1 ? 'deny' : 'permit',
      service: SERVICE[Number(c[7])] || (c[7] == null ? '' : String(c[7])),
      family: type === 2 ? 'ipv6' : 'ipv4',
      address,
      prefix: address ? (type === 1 ? (maskToPrefix(text(c[6])) ?? prefix) : prefix) : null,
      mask: type === 1 && address ? text(c[6]) || '' : '',
      ifIndex: num(c[3]) || 0,
      portIfIndex: num(c[11]) || 0
    });
  }
  return out.sort((a, b) => a.list.localeCompare(b.list) || a.priority - b.priority);
}

/** { enabled, active, lists: [{ name, rules }] } */
async function readMgmtAcl(session, scalars) {
  const rules = await readRules(session);
  const lists = [];
  for (const r of rules) {
    let l = lists.find((x) => x.name === r.list);
    if (!l) lists.push(l = { name: r.list, rules: [] });
    l.rules.push(r);
  }
  const s = scalars || {};
  return { enabled: truth(s.enable), active: s.active == null ? null : text(s.active), rules, lists };
}

// ---- checks ----------------------------------------------------------------

function checkListName(name) {
  const n = String(name == null ? '' : name).trim();
  if (!/^[A-Za-z0-9._-]{1,32}$/.test(n)) throw new Error('A list name must be 1 to 32 letters, digits, dots, dashes or underscores.');
  return n;
}

/** A rule from the browser, checked and in the switch's terms. */
function checkRule(r) {
  const action = r.action === 'deny' ? 'deny' : (r.action === 'permit' ? 'permit' : null);
  if (!action) throw new Error('The action must be permit or deny.');
  const service = String(r.service || 'any');
  if (!(service in SERVICE_CODE)) throw new Error('The service must be any, telnet, snmp, http, https or ssh.');
  let address = String(r.address || '').trim();
  let prefix = r.prefix == null || r.prefix === '' ? null : Number(r.prefix);
  const m = /^(.+)\/(\d{1,3})$/.exec(address);
  if (m) { address = m[1]; prefix = Number(m[2]); }
  let family = 'ipv4';
  if (address) {
    if (net.isIPv4(address)) family = 'ipv4';
    else if (net.isIPv6(address)) family = 'ipv6';
    else throw new Error(address + ' is not a valid IPv4 or IPv6 address.');
    const max = family === 'ipv4' ? 32 : 128;
    if (prefix == null) prefix = max;
    if (!Number.isInteger(prefix) || prefix < 0 || prefix > max) throw new Error('The prefix length must be 0 to ' + max + '.');
  } else prefix = null;
  const portIfIndex = Number(r.portIfIndex) || 0;
  if (portIfIndex < 0 || !Number.isInteger(portIfIndex)) throw new Error('That port is not a valid interface.');
  return { action, service, family, address, prefix, portIfIndex };
}

function ipv6Bytes(a) {
  const [head, tail] = a.includes('::') ? a.split('::') : [a, null];
  const parts = (x) => (x ? x.split(':') : []);
  const h = parts(head), t = parts(tail);
  const groups = tail === null ? h : [...h, ...Array(8 - h.length - t.length).fill('0'), ...t];
  const bytes = [];
  for (const g of groups) { const n = parseInt(g, 16); bytes.push(n >> 8, n & 255); }
  return bytes;
}

/** Does a rule's address match `ip`? */
function addressMatches(rule, ip) {
  if (!rule.address) return true;
  const fam = net.isIPv4(ip) ? 'ipv4' : (net.isIPv6(ip) ? 'ipv6' : null);
  if (fam !== rule.family) return false;
  const bits = (bytes) => bytes.map((b) => b.toString(2).padStart(8, '0')).join('');
  const toBytes = (a) => (fam === 'ipv4' ? a.split('.').map(Number) : ipv6Bytes(a));
  const p = rule.prefix == null ? (fam === 'ipv4' ? 32 : 128) : rule.prefix;
  return bits(toBytes(ip)).slice(0, p) === bits(toBytes(rule.address)).slice(0, p);
}

/**
 * Would `rules` (one list) let `ip` manage the switch over SNMP? First match
 * by priority wins; no match is a deny. A rule tied to one VLAN or port may
 * not be the app's way in, so it counts only as a deny, never as a permit.
 */
function permitsApp(rules, ip) {
  for (const r of rules.slice().sort((a, b) => a.priority - b.priority)) {
    if (r.service !== 'any' && r.service !== 'snmp') continue;
    if (!addressMatches(r, ip)) continue;
    if (r.action === 'deny') return false;
    if (r.ifIndex || r.portIfIndex) continue;
    return true;
  }
  return false;
}

/** Refuse a change that leaves the active list denying this app. */
async function guard(session, appAddress, list, after) {
  const enabled = await getInt(session, ENABLE);
  const active = await getString(session, ACTIVE);
  if (enabled !== 1 || active !== list) return;
  if (!appAddress) throw new Error('The list ' + list + ' is in use and this app could not work out its own address, so it will not change it.');
  if (!permitsApp(after, appAddress)) {
    throw new Error('That would stop this app reaching the switch: ' + list + ' is the list in use and would then deny SNMP from ' + appAddress + '.');
  }
}

async function getString(session, oid) {
  const vbs = await new Promise((resolve) => session.get([oid], (e, v) => resolve(e ? null : v)));
  const vb = vbs && vbs[0];
  return vb && !snmp.isVarbindError(vb) ? String(Buffer.isBuffer(vb.value) ? vb.value.toString('utf8') : vb.value) : null;
}

// ---- writes ----------------------------------------------------------------

/**
 * Add a rule to a list (making the list if it is new). The priority is the
 * one given, or 1 more than the list's highest. Taken when the row reads
 * active.
 */
async function addRule(session, list, rule, appAddress) {
  const name = checkListName(list);
  const r = checkRule(rule || {});
  const all = await readRules(session);
  const mine = all.filter((x) => x.list === name);
  let priority = rule && rule.priority != null && rule.priority !== '' ? Number(rule.priority) : (mine.length ? Math.max(...mine.map((x) => x.priority)) + 1 : 1);
  if (!Number.isInteger(priority) || priority < 1 || priority > 65535) throw new Error('The priority must be 1 to 65535.');
  if (mine.some((x) => x.priority === priority)) throw new Error(name + ' already has a rule with priority ' + priority + '.');
  await guard(session, appAddress, name, mine.concat([Object.assign({ list: name, priority, ifIndex: 0 }, r)]));

  const v4 = r.family === 'ipv4';
  const bytes = !r.address ? (v4 ? [0, 0, 0, 0] : new Array(16).fill(0)) : (v4 ? r.address.split('.').map(Number) : ipv6Bytes(r.address));
  const mask = v4 && r.address ? prefixToMask(r.prefix) : '255.255.255.255';
  const o = (c) => ruleOid(c, name, priority);
  const pdu = [
    G(o(3), 0),
    I(o(4), v4 ? 1 : 2),
    OCT(o(5), Buffer.from(bytes)),
    { oid: o(6), type: snmp.ObjectType.IpAddress, value: mask },
    I(o(7), SERVICE_CODE[r.service]),
    I(o(8), r.action === 'deny' ? 1 : 0),
    I(o(10), r.address ? r.prefix : 32),
    G(o(11), r.portIfIndex),
    I(o(9), ROW.createAndGo)
  ];
  const res = await tryForms(session, [['all columns and createAndGo', [pdu]]],
    async () => (await getInt(session, o(9))) === ROW.active,
    async () => { if ((await getInt(session, o(9))) != null) await setVarbinds(session, [I(o(9), ROW.destroy)]); })
    .catch((e) => { throw new Error('The switch did not add the rule. ' + e.message); });
  return { list: name, priority, via: res.via };
}

/** Remove one rule. The last rule of the list in use cannot be removed. */
async function deleteRule(session, list, priority, appAddress) {
  const name = checkListName(list);
  const p = Number(priority);
  const mine = (await readRules(session)).filter((x) => x.list === name);
  if (!mine.some((x) => x.priority === p)) throw new Error(name + ' has no rule with priority ' + priority + '.');
  await guard(session, appAddress, name, mine.filter((x) => x.priority !== p));
  const o = ruleOid(9, name, p);
  await setVarbinds(session, [I(o, ROW.destroy)]);
  if ((await getInt(session, o)) != null) throw new Error('The switch still lists that rule after removing it.');
  return { list: name, removed: p };
}

/** Delete a whole list. The list in use cannot be deleted. */
async function deleteList(session, list) {
  const name = checkListName(list);
  const enabled = await getInt(session, ENABLE);
  const active = await getString(session, ACTIVE);
  if (active === name && enabled === 1) throw new Error(name + ' is the list in use. Turn it off first.');
  const mine = (await readRules(session)).filter((x) => x.list === name);
  if (!mine.length) throw new Error('There is no list called ' + name + '.');
  for (const r of mine) await setVarbinds(session, [I(ruleOid(9, name, r.priority), ROW.destroy)]);
  const left = (await readRules(session)).filter((x) => x.list === name);
  if (left.length) throw new Error('The switch still lists ' + left.length + ' rule(s) of ' + name + ' after deleting it.');
  return { deleted: name, rules: mine.length };
}

/**
 * Put a list in use, or none (list ''). Proven on .253 (probe of 2 Dec
 * 2026): the active name first, then rlMngInfEnable true, each in its own
 * PDU; switched off by an empty active name. A list that would deny SNMP
 * from this app is refused before anything is sent.
 */
async function setActiveList(session, list, appAddress) {
  const name = list ? checkListName(list) : '';
  if (name) {
    const mine = (await readRules(session)).filter((x) => x.list === name);
    if (!mine.length) throw new Error('There is no list called ' + name + '.');
    if (!appAddress) throw new Error('This app could not work out its own address, so it will not put a list in use.');
    if (!permitsApp(mine, appAddress)) {
      throw new Error('That would stop this app reaching the switch: ' + name + ' does not permit SNMP from ' + appAddress + '. Add a rule that does first.');
    }
    const before = { active: await getString(session, ACTIVE), enabled: await getInt(session, ENABLE) };
    await tryForms(session, [['active name, then enable', [[OCT(ACTIVE, Buffer.from(name))], [I(ENABLE, 1)]]]],
      async () => (await getString(session, ACTIVE)) === name && (await getInt(session, ENABLE)) === 1,
      async () => {
        await setVarbinds(session, [OCT(ACTIVE, Buffer.from(before.active || ''))]).catch(() => {});
        if (before.enabled != null) await setVarbinds(session, [I(ENABLE, before.enabled)]).catch(() => {});
      }).catch((e) => { throw new Error('The switch did not put ' + name + ' in use. ' + e.message); });
    return { active: name, enabled: true };
  }
  await setVarbinds(session, [OCT(ACTIVE, Buffer.from(''))]);
  // The switch leaves rlMngInfEnable on after the name is cleared; turn it
  // off too so the two agree, but the empty name is what takes the list
  // out of use.
  await setVarbinds(session, [I(ENABLE, 2)]).catch(() => {});
  const now = await getString(session, ACTIVE);
  if (now) throw new Error('The switch still has ' + now + ' in use.');
  return { active: '', enabled: (await getInt(session, ENABLE)) === 1 };
}

module.exports = {
  setActiveList,
  readRules, readMgmtAcl, addRule, deleteRule, deleteList, checkRule, checkListName, permitsApp, addressMatches,
  addressText, maskToPrefix, prefixToMask, ENABLE, ACTIVE, RULES, SERVICE, SERVICE_CODE
};
