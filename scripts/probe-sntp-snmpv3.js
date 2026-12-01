'use strict';

/**
 * Probe: which SNMP forms add an SNTP server and create an SNMPv3 user on a
 * Cisco C1200/C1300? Tries each form in turn on throwaway entries, reads
 * every one back whatever the switch answered (it can answer an error to a
 * write it carried out), and removes everything it made. Never saves the
 * configuration.
 *
 *   node scripts/probe-sntp-snmpv3.js <switch address>
 *
 * Credentials: the switch as saved in the installed app (state.enc in the
 * folder given, SBS_APP_DIR, C:\\sbs-management-tool or ProgramData), else a v2c
 * write community in SBS_COMM. Nothing secret is printed: the saved or typed
 * credentials never, the throwaway SNMPv3 passwords as <A>/<P>.
 *
 * Touched, then removed:
 *   SNTP servers 192.0.2.11 to 192.0.2.19 (TEST-NET, never answers),
 *     probe-sbs.example.net, and 162.159.200.1 (a real NTP server)
 *   SNMPv3 users sbsprobe1 to sbsprobe9, and group sbsprobeG if it can be made
 * The last line is CLEAN when the switch reads exactly as it did before.
 */

const path = require('path');
const crypto = require('crypto');

const fs = require('fs');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
if (!host) {
  console.error('Usage: node scripts/probe-sntp-snmpv3.js <switch address> [installed app folder]');
  process.exit(2);
}
const root = path.resolve(__dirname, '..');
const snmp = require(path.join(root, 'node_modules', 'net-snmp'));

// Credentials: the switch as saved in the installed app (its encrypted state),
// else SBS_COMM. Nothing from either is printed.
const appDirs = [args[1], process.env.SBS_APP_DIR, 'C:\\sbs-management-tool',
  path.join(process.env.ProgramData || 'C:\\ProgramData', 'sbs-management-tool'), root].filter(Boolean);
const appDir = appDirs.find((d) => fs.existsSync(path.join(d, 'state.enc')));
let target = null; let source = '';
if (appDir) {
  try {
    const state = require(path.join(fs.existsSync(path.join(appDir, 'vault.js')) ? appDir : root, 'vault.js')).load();
    const sw = ((state && state.switches) || []).find((x) => x && x.target && String(x.target.host).trim() === host);
    if (sw) { target = sw.target; source = 'saved switch in ' + appDir; }
  } catch (e) { console.log('Could not read the saved switches in ' + appDir + ': ' + e.message); }
}
// An SNMPv3 login in SBS_V3_USER / SBS_V3_AUTHKEY / SBS_V3_PRIVKEY (methods in
// SBS_V3_AUTH, default sha256, and SBS_V3_PRIV, default aes128) wins: the
// switch may change USM only for a v3 request.
if (process.env.SBS_V3_USER) {
  target = { host, version: '3', v3: { username: process.env.SBS_V3_USER, authProtocol: process.env.SBS_V3_AUTH || 'sha256',
    authKey: process.env.SBS_V3_AUTHKEY, privProtocol: process.env.SBS_V3_PRIV || 'aes128', privKey: process.env.SBS_V3_PRIVKEY } };
  source = 'SBS_V3_USER (' + process.env.SBS_V3_USER + ')';
}
if (!target && process.env.SBS_COMM) { target = { host, version: '2c', community: process.env.SBS_COMM }; source = 'SBS_COMM'; }
if (!target) {
  console.log('No saved switch for ' + host + (appDir ? ' in ' + appDir : ' (no installed app folder with saved switches found)') + ' and no SBS_COMM. Stopping.');
  process.exit(3);
}
const community = String(target.community || '');
const OT = snmp.ObjectType;

const V = '1.3.6.1.4.1.9.6.1.101';
const SNTP = V + '.92.2.2';
const T17 = SNTP + '.17.1';       // rlSntpConfigServerInetTable: type.len.addr
const T12 = SNTP + '.12.1';       // rlSntpConfigServerTable: IpAddress
const T18 = SNTP + '.18.1';       // rlSntpAllServerInetTable: source.ifIndex.pref.type.len.addr
const USM = '1.3.6.1.6.3.15.1.2.2.1';
const USM_EXT = V + '.98.1.8.1'; // rlUsmUserExtTable: .1 auth password, .2 priv password
const S2G = '1.3.6.1.6.3.16.1.2.1';
const ACC = '1.3.6.1.6.3.16.1.4.1';
const VIEWS = '1.3.6.1.6.3.16.1.5.2.1';
const ENGINE_ID = '1.3.6.1.6.3.10.2.1.1.0';
const SYS_NAME = '1.3.6.1.2.1.1.5.0';
const P = { none: '1.3.6.1.6.3.10.1.1.1', sha: '1.3.6.1.6.3.10.1.1.3', sha256: '1.3.6.1.6.3.10.1.1.5' };
const X = { none: '1.3.6.1.6.3.10.1.2.1', aes: '1.3.6.1.6.3.10.1.2.4' };
const ROW = { active: 1, createAndGo: 4, createAndWait: 5, destroy: 6 };

const secrets = [];
const redact = (s) => { let t = String(s); for (const [v, n] of secrets) if (v) t = t.split(v).join(n); return community.length >= 4 ? t.split(community).join('<C>') : t; };
const log = (...a) => console.log(redact(a.map((x) => typeof x === 'string' ? x : JSON.stringify(x)).join(' ')));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function password() {
  const sets = ['ABCDEFGHJKMNPQRSTUVWXYZ', 'abcdefghjkmnpqrstuvwxyz', '23456789'];
  for (;;) {
    let s = '';
    for (let i = 0; i < 16; i++) { const set = sets[i % 3]; s += set[crypto.randomInt(set.length)]; }
    s = s.split('').sort(() => crypto.randomInt(3) - 1).join('');
    let bad = new Set(s).size < 13;
    for (let i = 1; i < s.length; i++) if (Math.abs(s.charCodeAt(i) - s.charCodeAt(i - 1)) <= 1) bad = true;
    if (!bad && /[A-Za-z]/.test(s[0])) return s;
  }
}
const AUTH = password(); const PRIV = password();
secrets.push([AUTH, '<A>'], [PRIV, '<P>']);

const I = (oid, v) => ({ oid, type: OT.Integer, value: v });
const G = (oid, v) => ({ oid, type: OT.Gauge, value: v });
const S = (oid, v) => ({ oid, type: OT.OctetString, value: Buffer.isBuffer(v) ? v : Buffer.from(String(v)) });
const O = (oid, v) => ({ oid, type: OT.OID, value: v });
const bytesIdx = (b) => b.length + '.' + Array.from(b).join('.');
const strIdx = (s) => bytesIdx(Buffer.from(s));

const session = require(path.join(root, 'snmp-core.js')).buildSnmpSession(Object.assign({}, target, { timeout: 5000, retries: 1 }));
if (target.v3) for (const k of ['authKey', 'privKey']) if (target.v3[k]) secrets.push([String(target.v3[k]), '<saved>']);

function show(vb) {
  if (snmp.isVarbindError(vb)) return snmp.varbindError(vb).replace(/:.*$/, '');
  if (Buffer.isBuffer(vb.value)) {
    const t = vb.value.toString('utf8');
    return /^[\x20-\x7e]*$/.test(t) ? JSON.stringify(t) : 'hex:' + vb.value.toString('hex');
  }
  return String(vb.value);
}
const get = (oids, s) => new Promise((res) => (s || session).get(oids, (e, vbs) => res(e ? oids.map(() => 'ERR ' + e.message) : vbs.map(show))));
const set = (vbs) => new Promise((res) => session.set(vbs, (e, out) => {
  if (e) return res('REFUSED ' + ((e.name || '') + ' ' + (e.message || '')).trim());
  const bad = (out || []).find((vb) => snmp.isVarbindError(vb));
  res(bad ? 'REFUSED ' + snmp.varbindError(bad) : 'OK');
}));
const missing = (v) => /nosuch|endofmib|^ERR/i.test(v);
async function walkNext(base, max = 300) {
  const out = []; let oid = base;
  for (let i = 0; i < max; i++) {
    const vb = await new Promise((r) => session.getNext([oid], (e, v) => r(e ? null : v[0])));
    if (!vb || snmp.isVarbindError(vb) || !vb.oid.startsWith(base + '.')) break;
    out.push(vb); oid = vb.oid;
  }
  return out;
}
/** Run PDUs in order; the first refusal stops the form. */
async function runSteps(steps) {
  const answers = [];
  for (const pdu of steps) {
    const r = await set(pdu); answers.push(r);
    if (r !== 'OK') break;
  }
  return answers.join(' / ');
}

// ---- SNTP --------------------------------------------------------------------

const ipBytes = (ip) => Buffer.from(ip.split('.').map(Number));
function sntpRow(type, addr, withLen = true) {
  const b = type === 1 ? ipBytes(addr) : Buffer.from(addr);
  const idx = type + '.' + (withLen ? bytesIdx(b) : Array.from(b).join('.'));
  return { idx, col: (c) => T17 + '.' + c + '.' + idx, all: T18 + '.6.1.1.0.' + type + '.' + bytesIdx(b) };
}
async function sntpList() {
  return (await walkNext(T17 + '.10')).map((vb) => {
    const parts = vb.oid.slice(T17.length + 4).split('.').map(Number);
    const type = parts[0]; const body = parts.slice(2);
    return (type === 1 ? body.join('.') : Buffer.from(body).toString('latin1')) + ' (type ' + type + ', status ' + vb.value + ')';
  });
}

const sntpForms = [
  ['ipv4, polled + key 0 + createAndGo in one PDU', '192.0.2.11', (r) => [[I(r.col(3), 1), G(r.col(9), 0), I(r.col(10), ROW.createAndGo)]]],
  ['ipv4, createAndGo first, then polled + key in the same PDU', '192.0.2.12', (r) => [[I(r.col(10), ROW.createAndGo), I(r.col(3), 1), G(r.col(9), 0)]]],
  ['ipv4, createAndGo alone', '192.0.2.13', (r) => [[I(r.col(10), ROW.createAndGo)]]],
  ['ipv4, createAndWait, then polled + key, then active', '192.0.2.14', (r) => [[I(r.col(10), ROW.createAndWait)], [I(r.col(3), 1), G(r.col(9), 0)], [I(r.col(10), ROW.active)]]],
  ['ipv4, polled + key + createAndWait in one PDU, then active', '192.0.2.15', (r) => [[I(r.col(3), 1), G(r.col(9), 0), I(r.col(10), ROW.createAndWait)], [I(r.col(10), ROW.active)]]],
  ['ipv4, not polled (2) + key 0 + createAndGo', '192.0.2.16', (r) => [[I(r.col(3), 2), G(r.col(9), 0), I(r.col(10), ROW.createAndGo)]]],
  ['ipv4, key sent as Integer, polled + createAndGo', '192.0.2.17', (r) => [[I(r.col(3), 1), I(r.col(9), 0), I(r.col(10), ROW.createAndGo)]]],
  ['ipv4 index without the length byte, polled + key + createAndGo', '192.0.2.18', (r) => [[I(r.col(3), 1), G(r.col(9), 0), I(r.col(10), ROW.createAndGo)]], false],
  ['real NTP server 162.159.200.1, polled + key + createAndGo', '162.159.200.1', (r) => [[I(r.col(3), 1), G(r.col(9), 0), I(r.col(10), ROW.createAndGo)]]],
  ['host name, polled + key + createAndGo', 'probe-sbs.example.net', (r) => [[I(r.col(3), 1), G(r.col(9), 0), I(r.col(10), ROW.createAndGo)]], true, 16]
];

async function probeSntp() {
  log('\n== SNTP servers ==');
  const [unicast, method] = await get([SNTP + '.2.0', V + '.92.1.5.0']);
  log('SNTP unicast admin state', unicast, '(1 on), time sync method', method);
  const before = await sntpList();
  log('Servers now:', before.length ? before.join('; ') : 'none');
  const results = [];
  for (const [name, addr, build, withLen = true, type = 1] of sntpForms) {
    const r = sntpRow(type, addr, withLen);
    if (!missing((await get([r.col(10)]))[0])) { log(`[skip] ${name}: ${addr} is already on the switch, left alone`); continue; }
    const answer = await runSteps(build(r));
    await sleep(800);
    const [status, polled, key] = await get([r.col(10), r.col(3), r.col(9)]);
    const [allPolled] = await get([r.all]);
    const there = !missing(status);
    log(`[${there && status === '1' ? 'TAKEN' : there ? 'PARTLY' : 'no'}] ${name}: answered ${answer}; reads status ${status}, polled ${polled}, key ${key}; all-servers table ${allPolled}`);
    results.push({ name, answer, status });
    if (there) {
      const d = await set([I(r.col(10), ROW.destroy)]);
      const [after] = await get([r.col(10)]);
      log('   removed:', d + ', then status reads', after);
    }
  }
  const r12 = (c) => T12 + '.' + c + '.192.0.2.19';
  if (!missing((await get([r12(9)]))[0])) { log('[skip] 192.0.2.19 is already in the older table'); return JSON.stringify(await sntpList()) === JSON.stringify(before); }
  const a12 = await runSteps([[I(r12(2), 1), G(r12(8), 0), I(r12(9), ROW.createAndGo)]]);
  await sleep(800);
  const [s12] = await get([r12(9)]); const v4 = sntpRow(1, '192.0.2.19'); const [s17] = await get([v4.col(10)]);
  log(`[${!missing(s12) || !missing(s17) ? 'TAKEN?' : 'no'}] older IPv4 table (12), polled + key + createAndGo for 192.0.2.19: answered ${a12}; table 12 status ${s12}, table 17 status ${s17}`);
  if (!missing(s12)) log('   removed:', await set([I(r12(9), ROW.destroy)]));
  if (!missing(s17)) log('   removed from 17:', await set([I(v4.col(10), ROW.destroy)]));
  const after = await sntpList();
  const same = JSON.stringify(after) === JSON.stringify(before);
  log('Servers after:', after.length ? after.join('; ') : 'none', same ? '(as before)' : '(DIFFERENT from before)');
  return same;
}

// ---- SNMPv3 users ------------------------------------------------------------

let engine = null;
const userIdx = (name) => bytesIdx(engine) + '.' + strIdx(name);
const ucol = (c, name) => USM + '.' + c + '.' + userIdx(name);
const xcol = (c, name) => USM_EXT + '.' + c + '.' + userIdx(name);
const s2gCol = (c, name) => S2G + '.' + c + '.3.' + strIdx(name);

async function userNames() {
  return (await walkNext(USM + '.13')).map((vb) => {
    const parts = vb.oid.slice(USM.length + 4).split('.').map(Number);
    const rest = parts.slice(1 + parts[0]);
    return Buffer.from(rest.slice(1)).toString('latin1');
  }).sort();
}

/** Sign in as the user over SNMPv3 and read sysName. */
async function signIn(name, level, authProto, authKey, privKey) {
  const user = { name, level: snmp.SecurityLevel[level] };
  if (level !== 'noAuthNoPriv') { user.authProtocol = snmp.AuthProtocols[authProto]; user.authKey = authKey; }
  if (level === 'authPriv') { user.privProtocol = snmp.PrivProtocols.aes; user.privKey = privKey; }
  let last = '';
  for (let i = 0; i < 3; i++) {
    const s = snmp.createV3Session(host, user, { timeout: 4000, retries: 0 });
    const r = await new Promise((res) => s.get([SYS_NAME], (e, vbs) => res(e ? 'ERR ' + (e.message || e.name) : show(vbs[0]))));
    try { s.close(); } catch (e) { /* closing */ }
    if (!/^ERR/.test(r)) return r === 'noSuchObject' || r === 'noSuchInstance' ? 'signed in, but its group may not read sysName (' + r + ')' : 'signed in, read sysName';
    if (/authorization|noAccess/i.test(r)) return 'signed in, but its group gives no read (' + r.slice(4, 60) + ')';
    last = r; await sleep(1500);
  }
  return 'did not sign in (' + last.slice(0, 90) + ')';
}

// The switch's own groups are named G_<name> (a user made on its web page is
// mapped to "G_TestGroup"), so the probe group follows that form.
const PROBE_GROUP = 'G_sbsprobe';
let group = null; let madeGroup = false;
async function pickGroup() {
  let view = 'Default';
  const views = (await walkNext(VIEWS + '.6', 200)).map((vb) => { const p = vb.oid.slice(VIEWS.length + 3).split('.').map(Number); return Buffer.from(p.slice(1, 1 + p[0])).toString('latin1'); });
  if (views.length && !views.includes(view)) view = views[0];
  log('Views:', [...new Set(views)].join(', ') || 'none', '- probe group reads', view);
  const g = PROBE_GROUP; let r = ''; let st = '';
  for (const lvl of [1, 2, 3]) {
    const a = (c) => ACC + '.' + c + '.' + strIdx(g) + '.0.3.' + lvl;
    r = await set([I(a(4), 1), S(a(5), view), S(a(7), view), I(a(8), 3), I(a(9), ROW.createAndGo)]);
    [st] = await get([a(9)]);
    log('Probe group ' + PROBE_GROUP + ', level', lvl, 'read', view + ':', r + ', status reads', st);
    if (!missing(st)) { group = g; madeGroup = true; }
  }
  if (madeGroup) return;
  log('Probe group could not be made:', r);
  for (const vb of await walkNext(ACC + '.9', 200)) {
    const p = vb.oid.slice(ACC.length + 3).split('.').map(Number);
    const name = Buffer.from(p.slice(1, 1 + p[0])).toString('latin1');
    if (p[p.length - 2] === 3 && !/^V_SNR-/.test(name)) { group = name; break; }
  }
  log('Using existing group', group || '(none found: sign-in checks will only show whether the user is known)');
}

// Round 1 (1 Dec 2026, 4.1.9.92): nine plain creates (createAndGo or
// createAndWait, with or without storage, passwords in the same or a later
// PDU, noAuth, SHA-256) were all refused with InconsistentValue on the first
// varbind. Round 2 tries what those had in common: no group mapping yet, and
// no clone-from user.
let refUser = null; let existingGroup = null;   // index of a switch-made user, for clone-from
// Round 2: the same with a group mapping first (to "sbsprobeG") and
// clone-from: InconsistentValue, WrongValue or InconsistentName.
// A user made on the switch's web page (1 Dec 2026) is SHA-256 (10.1.1.5),
// AES, nonVolatile, and mapped to a G_-prefixed group. Round 3 maps to a
// G_ group first and uses SHA-256.
function userForms() {
  const cols = (n, auth, priv) => [O(ucol(5, n), auth), O(ucol(8, n), priv)];
  const pw = (n, a = true, p = true) => [...(a ? [S(xcol(1, n), AUTH)] : []), ...(p ? [S(xcol(2, n), PRIV)] : [])];
  const map = (n, g) => [S(s2gCol(3, n), g || group || PROBE_GROUP), I(s2gCol(4, n), 3), I(s2gCol(5, n), ROW.createAndGo)];
  const forms = [
    ['sbsprobeK', 'G_ group mapped first, then SHA-256/AES protocols + passwords + storage + createAndGo', 'authPriv', 'sha256',
      (n) => [map(n), [...cols(n, P.sha256, X.aes), ...pw(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]]],
    ['sbsprobeL', 'G_ group mapped first, then SHA/AES protocols + passwords + storage + createAndGo', 'authPriv', 'sha',
      (n) => [map(n), [...cols(n, P.sha, X.aes), ...pw(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]]],
    ['sbsprobeM', 'G_ group mapped first, then SHA-256/AES + storage + createAndGo, passwords in a second PDU', 'authPriv', 'sha256',
      (n) => [map(n), [...cols(n, P.sha256, X.aes), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)], pw(n)]],
    ['sbsprobeN', 'G_ group mapping and the SHA-256/AES user in one PDU', 'authPriv', 'sha256',
      (n) => [[...map(n), ...cols(n, P.sha256, X.aes), ...pw(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]]],
    ['sbsprobeO', 'G_ group mapped first, then noAuthNoPriv + storage + createAndGo', 'noAuthNoPriv', 'none',
      (n) => [map(n), [...cols(n, P.none, X.none), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]]],
    ['sbsprobeP', 'G_ group mapped first, then SHA-256/AES + passwords + createAndWait, then active', 'authPriv', 'sha256',
      (n) => [map(n), [...cols(n, P.sha256, X.aes), ...pw(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndWait)], [I(ucol(13, n), ROW.active)]]]
  ];
  if (existingGroup) {
    forms.push(['sbsprobeQ', 'mapped first to the switch-made group ' + existingGroup + ', then SHA-256/AES + passwords + storage + createAndGo', 'authPriv', 'sha256',
      (n) => [map(n, existingGroup), [...cols(n, P.sha256, X.aes), ...pw(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]]]);
  }
  return forms;
}

// Clone-from (RFC 3414): the new row takes the clone-from user's protocols
// and keys. Round 2 tried it over v2c only (WrongValue, InconsistentName,
// InconsistentValue). These run it over v3 with a DefaultSuper login, in the
// RFC's order and with Cisco's password columns. A clone without passwords
// signs in with the clone-from user's own passwords (the v3 login's).
function cloneForms() {
  if (!refUser) return [];
  const pw = (n) => [S(xcol(1, n), AUTH), S(xcol(2, n), PRIV)];
  const map = (n) => [S(s2gCol(3, n), group || PROBE_GROUP), I(s2gCol(4, n), 3), I(s2gCol(5, n), ROW.createAndGo)];
  const from = (n, col = 3) => O(ucol(4, n), USM + '.' + col + '.' + refUser);
  const own = target.v3 ? { a: String(target.v3.authKey || ''), p: String(target.v3.privKey || '') } : null;
  const ap = (target.v3 && target.v3.authProtocol) || 'sha256';
  return [
    ['sbsprobeR', 'RFC order: createAndWait, then cloneFrom, then active', 'authPriv', ap,
      (n) => [map(n), [I(ucol(13, n), ROW.createAndWait)], [from(n)], [I(ucol(13, n), ROW.active)]], own],
    ['sbsprobeS', 'createAndWait + cloneFrom in one PDU, then active', 'authPriv', ap,
      (n) => [map(n), [from(n), I(ucol(13, n), ROW.createAndWait)], [I(ucol(13, n), ROW.active)]], own],
    ['sbsprobeT', 'cloneFrom + createAndGo in one PDU', 'authPriv', ap,
      (n) => [map(n), [from(n), I(ucol(13, n), ROW.createAndGo)]], own],
    ['sbsprobeU', 'cloneFrom + storage + createAndGo in one PDU', 'authPriv', ap,
      (n) => [map(n), [from(n), I(ucol(12, n), 3), I(ucol(13, n), ROW.createAndGo)]], own],
    ['sbsprobeV', 'cloneFrom pointing at the row status column + createAndGo', 'authPriv', ap,
      (n) => [map(n), [from(n, 13), I(ucol(13, n), ROW.createAndGo)]], own],
    ['sbsprobeW', 'cloneFrom + Cisco passwords + createAndGo in one PDU', 'authPriv', ap,
      (n) => [map(n), [from(n), ...pw(n), I(ucol(13, n), ROW.createAndGo)]]],
    ['sbsprobeX', 'createAndWait, cloneFrom, Cisco passwords, then active', 'authPriv', ap,
      (n) => [map(n), [I(ucol(13, n), ROW.createAndWait)], [from(n)], pw(n), [I(ucol(13, n), ROW.active)]]],
    ['sbsprobeY', 'cloneFrom + createAndGo, then Cisco passwords in a second PDU', 'authPriv', ap,
      (n) => [map(n), [from(n), I(ucol(13, n), ROW.createAndGo)], pw(n)]]
  ];
}

async function removeUser(n) {
  const out = [];
  if (!missing((await get([s2gCol(5, n)]))[0])) out.push('mapping ' + await set([I(s2gCol(5, n), ROW.destroy)]));
  if (!missing((await get([ucol(13, n)]))[0])) out.push('user ' + await set([I(ucol(13, n), ROW.destroy)]));
  const [u, m] = await get([ucol(13, n), s2gCol(5, n)]);
  return (out.join(', ') || 'nothing to remove') + '; then user ' + (missing(u) ? 'gone' : 'STILL THERE ' + u) + ', mapping ' + (missing(m) ? 'gone' : 'STILL THERE ' + m);
}

async function probeUsers() {
  log('\n== SNMPv3 users ==');
  const [eid] = await get([ENGINE_ID]);
  if (!/^hex:/.test(eid)) { log('Could not read snmpEngineID:', eid); return false; }
  engine = Buffer.from(eid.slice(4), 'hex');
  log('Engine ID', eid.slice(4), '(' + engine.length + ' bytes)');
  const before = await userNames();
  log('Users now:', before.join(', ') || 'none');
  // Is the extension table there at all? Read it for the first user.
  const ext = await walkNext(USM_EXT, 4);
  log('rlUsmUserExtTable reads:', ext.length ? ext.map((vb) => vb.oid.slice(USM_EXT.length) + '=' + (Buffer.isBuffer(vb.value) ? vb.value.length + ' bytes (not shown: over v3 this holds the clear-text password)' : show(vb))).join(', ') : 'nothing (empty or write-only)');
  // The switch-made user, column by column (keys read empty), and its group.
  for (const vb of await walkNext(USM + '.13', 4)) {
    refUser = vb.oid.slice(USM.length + 4);
    const cols = await get([3, 4, 5, 8, 11, 12, 13].map((c) => USM + '.' + c + '.' + refUser));
    const ix = refUser.split('.').map(Number); const rest = ix.slice(1 + ix[0]);
    const nb = Buffer.from(rest.slice(1));
    log('Switch-made user', nb.toString('latin1') + ':', 'securityName', cols[0], 'cloneFrom', cols[1], 'auth', cols[2], 'priv', cols[3], 'usmUserPublic', cols[4], 'storage', cols[5], 'status', cols[6]);
    const [grp, gst, gsto] = await get([3, 5, 4].map((c) => S2G + '.' + c + '.3.' + bytesIdx(nb)));
    log('   its group mapping: group', grp, 'status', gst, 'storage', gsto);
    break;
  }
  for (const vb of await walkNext(ACC + '.9', 200)) {
    const p2 = vb.oid.slice(ACC.length + 3).split('.').map(Number);
    const gname = Buffer.from(p2.slice(1, 1 + p2[0])).toString('latin1');
    if (p2[p2.length - 2] === 3 && /^G_/.test(gname) && gname !== PROBE_GROUP) { existingGroup = gname; break; }
  }
  log('A switch-made v3 group:', existingGroup || 'none');
  await pickGroup();
  let wrongChecked = false;
  for (const [n, name, level, authProto, build, keys] of (process.argv.includes('--clone') ? cloneForms() : userForms())) {
    if (!missing((await get([ucol(13, n)]))[0])) { log(`[skip] ${n} already exists on the switch, left alone`); continue; }
    const answer = await runSteps(build(n));
    await sleep(800);
    const [st, ap, pp] = await get([ucol(13, n), ucol(5, n), ucol(8, n)]);
    const there = !missing(st);
    let login = '-';
    if (there) {
      if (group && missing((await get([s2gCol(5, n)]))[0])) await set([S(s2gCol(3, n), group), I(s2gCol(4, n), 3), I(s2gCol(5, n), ROW.createAndGo)]);
      login = await signIn(n, level, authProto, keys ? keys.a : AUTH, keys ? keys.p : PRIV);
      if (!wrongChecked && level === 'authPriv' && /^signed in/.test(login)) {
        wrongChecked = true;
        const bad = await signIn(n, level, authProto, AUTH, password());
        login += '; with a wrong privacy password: ' + bad;
      }
    }
    log(`[${there && st === '1' && /^signed in/.test(login) ? 'WORKS' : there ? 'MADE' : 'no'}] ${n} ${name}: answered ${answer}; reads status ${st}, auth ${ap}, priv ${pp}; sign-in: ${login}`);
    if (there || !missing((await get([s2gCol(5, n)]))[0])) log('   removed:', await removeUser(n));
  }
  if (madeGroup) {
    for (const lvl of [1, 2, 3]) {
      const a = (c) => ACC + '.' + c + '.' + strIdx(PROBE_GROUP) + '.0.3.' + lvl;
      if (missing((await get([a(9)]))[0])) continue;
      const r = await set([I(a(9), ROW.destroy)]);
      const [st] = await get([a(9)]);
      log('Probe group level', lvl, 'removed:', r + ', then status reads', st);
      if (!missing(st)) return false;
    }
  }
  const after = await userNames();
  const same = JSON.stringify(after) === JSON.stringify(before);
  log('Users after:', after.join(', ') || 'none', same ? '(as before)' : '(DIFFERENT from before)');
  return same;
}

(async () => {
  const [descr, name] = await get(['1.3.6.1.2.1.1.1.0', SYS_NAME]);
  log('Credentials from', source + ', SNMP version', String(target.version || '2c'));
  if (missing(descr)) { log('The switch did not answer with those credentials:', descr); process.exit(1); }
  log('Switch:', descr.slice(0, 80), '| name', name, '| probe', new Date().toISOString());
  let clean = true;
  if (!process.argv.includes('--only-v3')) try { clean = (await probeSntp()) && clean; } catch (e) { clean = false; log('SNTP part stopped:', e.message); }
  try { clean = (await probeUsers()) && clean; } catch (e) { clean = false; log('SNMPv3 part stopped:', e.message); }
  log(clean ? 'CLEAN: the switch reads as it did before. Nothing was saved.' : 'NOT CLEAN: see the lines above. Nothing was saved, so a reload also undoes it.');
  session.close();
  process.exit(0);
})();
