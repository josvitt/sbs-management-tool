'use strict';

/**
 * System settings over SNMP: clock, time zone, summer time and SNTP
 * servers; local user accounts; and which management services are on.
 * The writes are encoded from the rows the switch itself made, recorded
 * from a C1300 on 4.1.9.92 (MODULE-STANDARD rule 5, docs/SWITCH-NOTES.md).
 * Summer time is written one value per SET, mode first, the start and
 * end as "WW DD MM hh:mm" (probe and switch test of 2 Dec 2026).
 * SNTP servers are added as polled, key 0 and createAndGo in one PDU, the
 * only form the switch takes (probe of 1 Dec 2026), and removed by destroy.
 * Local users are added and their passwords changed over SNMP. The switch
 * answers CommitFailed to both although both take (probe of 1 Dec 2026,
 * docs/SWITCH-NOTES.md), so each is decided by reading the row back.
 *
 * Objects (CISCOSB MIBs, vendor root 1.3.6.1.4.1.9.6.1.101):
 *   Auto-provisioning (v2.24), each on when the switch left the factory:
 *     rlDhcpCl V.76: .9 rlDhcpClOption67Enable (enable 1, disable 2: take a
 *       configuration file named by a DHCP server, option 67), .21 the last
 *       try's status; .17 rlDhcpClAutoUpdateEnabled (TruthValue: take a
 *       firmware image named by a DHCP server), .18 the last try's status
 *     rlPNP V.234 (Cisco Plug and Play): .4 rlPNPState (bootup 0, discovery
 *       1, discoveryWait 2, session 3, sessionWait 4, disabled 5, notReady
 *       6), .3 why not ready; rlPNPParamsTable .1.1 row 2 (current): .2/.3
 *       the server (type, address; dns 16 = a name), .28 admin state
 *       (enable 0, disable 1, read only). rlPNPStaticParamsTable .6.1, the
 *       same columns set by hand: .28 admin state, .29 who set it (static 2).
 *       Column 13 of both tables is the PnP password: never read.
 *     .253 (4.1.9.92), 3 Dec 2026: option 67 on, auto-update on (both last
 *       tries noData), PnP enabled and in discovery, server "pnpserver".
 *   rlTimeSyncMethodMode 92.1: .4 rndTimeSyncManagedDateTime (ddmmyyhhmmss),
 *     .5 rlTimeSyncMethod, .6 rlTimeZone (+hh:mm), .7 rlTimeZoneCode,
 *     .8-.12 rlDaylightSavingTime{Mode,Start,End,Offset,Code},
 *     .13 rlTZDSTOffset (s), .14 rlTimeZoneName, .16 rlClockStatus
 *   rlSntpConfig 92.2.2: .2 rlSntpUnicastAdminState, .5 rlSntpUnicastPollState,
 *     .8 rlSntpAuthenticationState, .14 rlSntpPort, .20 rlSntpTimeSinceLastSync,
 *     .17 rlSntpConfigServerInetTable (index: address type, length, address):
 *       .3 polled, .9 key id (Unsigned32, 0 none), .10 row status
 *   rlSntpNtpConfig 92.2.1: .3 rlSntpNtpConfigSysStratum (the switch's own
 *     stratum), .16 rlSntpNtpConfigSrvTable (index: 1 the primary polled
 *     server, 2 the server the clock is synced to): .2 address type
 *     (16 = a name), .3 address, .6 sync type (none 1, unicast 2, anycast 3,
 *     broadcast 4), .7 stratum. .253 (4.1.9.92, 4 Dec 2026): own stratum 3,
 *     both rows time-b.timefreq.bldrdoc.gov, unicast, stratum 1. The
 *     IpAddress scalars of the same group read 0.0.0.0 for a server named
 *     by host name, so the table is read instead.
 *   rlAAALocalUserTable 79.17.1: .1 name, .2 password, .3 privilege,
 *     .4 row status, .5 locked(0)/usable(1), .6 failed logins. The password
 *     is written as "$" and the clear text; the switch stores a salted
 *     SHA-512 hash in its place. The password (.2), salt (.10) and hash
 *     method (.11) columns are never read in bulk (see readUsers); a write
 *     reads one user's .2 with a GET only to see that it changed.
 *   rlAAALocalUserPasswordVerificationAndSettingTable 79.68.1 (index: name):
 *     .1 name, .2 old password, .3 new password, .4 confirm, in clear text
 *   rlAAALocalUserEnabled 79.5; rlAAAMinPasswordLength 79.42;
 *     rlAAAPasswordComplexity: .61 enabled, .62 minimum character classes,
 *     .64 most repeats of one character, .65 not the user name,
 *     .66 not the manufacturer's name, .88 no keyboard or counting runs;
 *     rlAAAPasswordComplexityExcludeKeywordTable 79.71.1 (index: the word),
 *     .2 row status: words a password must not contain
 *   rlTelnetEnable 58.7; rlSshServerPort 78.2.101, rlSshServerEnable 78.2.102,
 *     rlSshServerEnablePublicKeyAuthentication 78.2.103,
 *     rlSshServerEnablePasswordAuthentication 78.2.108;
 *   rlEmWebHttpPort 66.10, rlEmWebHttpEnable 66.11, rlEmWebHttpsPort 66.12,
 *     rlEmWebHttpsEnable 66.13
 *   rlMngInf 89: .2 rlMngInfEnable, .3 rlMngInfActiveListName,
 *     .6 rlMngInfListInetTable (index: list name, priority)
 */

const snmp = require('net-snmp');
const { getChunk, getScalars, walkSubtree, num, truth, text } = require('./switch-read');
const { setVarbinds, tryForms, getInt, getBytes, I, G, ROW } = require('./snmp-write');
const { walkColumns } = require('./switch-ports');
const mgmtAcl = require('./switch-mgmt-acl');

const V = '1.3.6.1.4.1.9.6.1.101';
const TIME = V + '.92.1';
const SNTP_NTP = V + '.92.2.1';
const SNTP_SYNC = SNTP_NTP + '.16.1';
const SNTP = V + '.92.2.2';
const SNTP_SERVERS = SNTP + '.17.1';
const USERS = V + '.79.17.1';
const PASSWORDS = V + '.79.68.1';
const EXCLUDED_WORDS = V + '.79.71.1';
const MNG_ACL = V + '.89';
const MNG_RULES = MNG_ACL + '.6.1';

// Cisco Plug and Play: the parameters in force (rlPNPParamsTable, row 2 =
// current) and the ones set by hand (rlPNPStaticParamsTable, the same rows).
// Column 13 of both is the PnP password: never read.
const PNP = V + '.234.1.1';
const PNP_STATIC = V + '.234.6.1';

const SCALARS = {
  dateTime: TIME + '.4.0',
  method: TIME + '.5.0',
  zoneOffset: TIME + '.6.0',
  zoneCode: TIME + '.7.0',
  dstMode: TIME + '.8.0',
  dstStart: TIME + '.9.0',
  dstEnd: TIME + '.10.0',
  dstOffset: TIME + '.11.0',
  dstCode: TIME + '.12.0',
  totalOffset: TIME + '.13.0',
  zoneName: TIME + '.14.0',
  clockStatus: TIME + '.16.0',
  sntpUnicast: SNTP + '.2.0',
  sntpPoll: SNTP + '.5.0',
  sntpAuth: SNTP + '.8.0',
  sntpPort: SNTP + '.14.0',
  sntpSinceSync: SNTP + '.20.0',
  ownStratum: SNTP_NTP + '.3.0',
  localUsers: V + '.79.5.0',
  pwMinLength: V + '.79.42.0',
  pwComplexity: V + '.79.61.0',
  pwMinClasses: V + '.79.62.0',
  pwRepeat: V + '.79.64.0',
  pwNotName: V + '.79.65.0',
  pwNotMaker: V + '.79.66.0',
  pwNotSequence: V + '.79.88.0',
  telnet: V + '.58.7.0',
  sshPort: V + '.78.2.101.0',
  ssh: V + '.78.2.102.0',
  sshPubkey: V + '.78.2.103.0',
  sshPassword: V + '.78.2.108.0',
  httpPort: V + '.66.10.0',
  http: V + '.66.11.0',
  httpsPort: V + '.66.12.0',
  https: V + '.66.13.0',
  mngAcl: MNG_ACL + '.2.0',
  mngAclActive: MNG_ACL + '.3.0',
  autoConfig: V + '.76.9.0',
  autoConfigStatus: V + '.76.21.0',
  autoUpdate: V + '.76.17.0',
  autoUpdateStatus: V + '.76.18.0',
  pnpNotReady: V + '.234.3.0',
  pnpState: V + '.234.4.0',
  pnpAdmin: PNP + '.28.2',
  pnpServerType: PNP + '.2.2',
  pnpServer: PNP + '.3.2'
};

const METHOD = { 1: 'none', 2: 'sntp', 3: 'ntp' };
const SYNC_TYPE = { 1: 'none', 2: 'unicast', 3: 'anycast', 4: 'broadcast' };
const DST_MODE = { 1: 'recurring', 2: 'date', 3: 'none' };
const CLOCK = { 1: 'invalid', 2: 'manuallySet', 3: 'synchronizedBySntp', 4: 'setByRtc', 5: 'setByPnP' };
const SERVER_STATUS = { 1: 'unknown', 2: 'inProcess', 3: 'up', 4: 'down' };

const enabled = (v) => (v == null ? null : Number(v) === 1);   // enabled(1) | disabled(2)

/** "ddmmyyhhmmss" as "20yy-mm-dd hh:mm:ss", or '' when it does not parse. */
function switchDateTime(s) {
  const m = /^(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)$/.exec(s || '');
  return m ? '20' + m[3] + '-' + m[2] + '-' + m[1] + ' ' + m[4] + ':' + m[5] + ':' + m[6] : '';
}

/** An InetAddress decoded from type and bytes. dns(16) is a host name. */
function inetText(type, bytes) {
  if (type === 1 && bytes.length === 4) return bytes.join('.');
  if (type === 2 && bytes.length === 16) {
    const parts = [];
    for (let i = 0; i < 16; i += 2) parts.push(((bytes[i] << 8) | bytes[i + 1]).toString(16));
    return parts.join(':').replace(/(^|:)0(:0)+(:|$)/, '::');
  }
  return Buffer.from(bytes).toString('utf8');
}

/**
 * An InetAddress column's value. The shared walk renders an OCTET STRING as
 * text when it is printable and as spaced hex ("c0 00 02 00") when not, so
 * both are turned back into bytes here.
 */
function inetValue(type, v) {
  if (v == null) return '';
  if (Buffer.isBuffer(v)) return inetText(type, Array.from(v));
  const s = String(v);
  if (/^([0-9a-f]{2})( [0-9a-f]{2})*$/i.test(s) && type !== 16) return inetText(type, s.split(' ').map((h) => parseInt(h, 16)));
  if (type === 1 && /^\d+\.\d+\.\d+\.\d+$/.test(s)) return s;
  return type === 16 ? s : inetText(type, Array.from(Buffer.from(s, 'utf8')));
}

/** Split an index of "type.len.b1...bn" off the front of `tail`. */
function takeInet(tail) {
  const type = tail[0], len = tail[1];
  if (!Number.isFinite(type) || !Number.isFinite(len)) return null;
  const bytes = tail.slice(2, 2 + len);
  if (bytes.length !== len) return null;
  return { type, address: inetText(type, bytes), rest: tail.slice(2 + len) };
}

/** Split a length-prefixed string index off the front of `tail`. */
function takeString(tail) {
  const len = tail[0];
  if (!Number.isFinite(len)) return null;
  const chars = tail.slice(1, 1 + len);
  if (chars.length !== len) return null;
  return { value: Buffer.from(chars).toString('utf8'), rest: tail.slice(1 + len) };
}

function columns(vbs, base) {
  const rows = new Map();
  for (const vb of vbs) {
    const tail = vb.oid.slice(base.length + 1).split('.').map(Number);
    const col = tail.shift();
    const key = tail.join('.');
    if (!rows.has(key)) rows.set(key, { index: tail, cols: {} });
    rows.get(key).cols[col] = vb.value;
  }
  return Array.from(rows.values());
}

/**
 * The server the clock is synced to now: { address, type, stratum }, or
 * null when it is synced to none (sync type none, or no row).
 */
async function readSynced(session) {
  const rows = await walkColumns(session, SNTP_SYNC, [2, 3, 6, 7]);
  const r = rows.find((x) => x.index[0] === 2);
  if (!r || Number(r.cols[6]) === 1 || r.cols[3] == null) return null;
  const type = num(r.cols[2]);
  const address = inetValue(type, r.cols[3]);
  return address ? { address, type: SYNC_TYPE[Number(r.cols[6])] || null, stratum: num(r.cols[7]) } : null;
}

async function readServers(session) {
  const out = [];
  for (const r of columns(await walkSubtree(session, SNTP_SERVERS), SNTP_SERVERS)) {
    const a = takeInet(r.index);
    if (!a) continue;
    out.push({
      address: a.address,
      kind: a.type === 16 ? 'name' : (a.type === 2 ? 'ipv6' : 'ipv4'),
      polled: truth(r.cols[3]),
      stratum: num(r.cols[4]),
      status: SERVER_STATUS[Number(r.cols[6])] || (r.cols[6] == null ? '' : String(r.cols[6]))
    });
  }
  return out;
}

async function readUsers(session) {
  // The privilege column is walked one GETNEXT at a time: a GETBULK runs on
  // past the end of a column, and the columns after it are the password
  // hash (.2) and its salt (.10). The step past the last privilege lands on
  // the row status column (.4), which is harmless. The name, lock state and
  // failed logins are then read with a GET per user.
  const privs = await walkSubtree(session, USERS + '.3', { mode: 'next' });
  const out = [];
  for (const vb of privs) {
    const idx = vb.oid.slice(USERS.length + 3);
    const [nameVb, lockVb, failVb] = await getChunk(session, [1, 5, 6].map((c) => USERS + '.' + c + '.' + idx));
    const ok = (x) => x && !snmp.isVarbindError(x);
    out.push({
      name: ok(nameVb) ? text(nameVb.value) : ((takeString(idx.split('.').map(Number)) || {}).value || idx),
      privilege: num(vb.value),
      locked: ok(lockVb) ? Number(lockVb.value) === 0 : null,
      failedLogins: ok(failVb) ? num(failVb.value) : null
    });
  }
  return out.sort((a, b) => a.name.localeCompare(b.name));
}

// The scalars Clock and time servers' time part reads (readTime).
const TIME_SCALARS = {};
for (const k of ['dateTime', 'method', 'zoneOffset', 'zoneCode', 'dstMode', 'dstStart', 'dstEnd', 'dstOffset', 'dstCode',
  'totalOffset', 'zoneName', 'clockStatus', 'sntpUnicast', 'sntpPoll', 'sntpAuth', 'sntpPort', 'sntpSinceSync', 'ownStratum']) TIME_SCALARS[k] = SCALARS[k];

const port = (v) => (v == null ? null : Number(v));

// The `time` part of readSystem from its scalars and the time servers.
function timeFrom(s, servers, synced) {
  return {
    now: switchDateTime(text(s.dateTime)),
    method: METHOD[Number(s.method)] || null,
    clock: CLOCK[Number(s.clockStatus)] || null,
    zoneOffset: s.zoneOffset == null ? null : text(s.zoneOffset),
    zoneCode: s.zoneCode == null ? null : text(s.zoneCode),
    zoneName: s.zoneName == null ? null : text(s.zoneName),
    totalOffsetSec: num(s.totalOffset),
    dst: {
      mode: DST_MODE[Number(s.dstMode)] || null,
      start: s.dstStart == null ? null : text(s.dstStart),
      end: s.dstEnd == null ? null : text(s.dstEnd),
      rule: dstRule(Number(s.dstMode), s.dstStart == null ? '' : text(s.dstStart), s.dstEnd == null ? '' : text(s.dstEnd)),
      offsetMin: num(s.dstOffset),
      code: s.dstCode == null ? null : text(s.dstCode)
    },
    sntp: {
      unicast: enabled(s.sntpUnicast),
      poll: truth(s.sntpPoll),
      auth: enabled(s.sntpAuth),
      port: port(s.sntpPort),
      sinceSyncSec: num(s.sntpSinceSync),
      ownStratum: num(s.ownStratum),
      synced  // null: following no server; left out when the switch did not answer
    },
    servers
  };
}

/**
 * Only the clock and the time servers (readSystem's `time`), for a clock
 * trap: local users and management access are not read.
 */
async function readTime(session) {
  const s = await getScalars(session, TIME_SCALARS, 15);
  const servers = await readServers(session).catch(() => []);
  const synced = await readSynced(session).catch(() => undefined);
  return timeFrom(s, servers, synced);
}

/**
 * The switch's password rules, from its scalars. complexity is null when the
 * switch did not say; the other limits then do not apply.
 */
function passwordRules(s, excluded) {
  const complexity = s.pwComplexity == null ? null : truth(s.pwComplexity);
  return {
    minLength: num(s.pwMinLength),
    complexity,
    minClasses: complexity ? num(s.pwMinClasses) : null,
    maxRepeat: complexity ? num(s.pwRepeat) : null,
    notUserName: complexity ? truth(s.pwNotName) : null,
    notMaker: complexity ? truth(s.pwNotMaker) : null,
    notSequence: complexity ? truth(s.pwNotSequence) : null,
    excluded: complexity ? (excluded || []) : []
  };
}

// The words a password must not contain (the exclude-keyword table), from
// the index of its row status column.
async function readExcludedWords(session) {
  const out = [];
  for (const vb of await walkSubtree(session, EXCLUDED_WORDS + '.2')) {
    const w = takeString(vb.oid.slice(EXCLUDED_WORDS.length + 3).split('.').map(Number));
    if (w && w.value) out.push(w.value);
  }
  return out.sort();
}

/**
 * Everything the System panel shows.
 * Resolves { time, users, access }. A part the switch does not answer is
 * null or empty, never an error for the whole read.
 */
async function readSystem(session) {
  const s = await getScalars(session, SCALARS, 15);
  const [servers, synced, users, rules, excluded] = await Promise.all([
    readServers(session).catch(() => []),
    readSynced(session).catch(() => undefined),
    readUsers(session).catch(() => []),
    mgmtAcl.readRules(session).catch(() => []),
    readExcludedWords(session).catch(() => [])
  ]);
  return {
    time: timeFrom(s, servers, synced),
    users: { localEnabled: truth(s.localUsers), list: users, rules: passwordRules(s, excluded) },
    access: {
      telnet: truth(s.telnet),
      ssh: enabled(s.ssh), sshPort: port(s.sshPort),
      sshPassword: enabled(s.sshPassword), sshPubkey: enabled(s.sshPubkey),
      http: truth(s.http), httpPort: port(s.httpPort),
      https: truth(s.https), httpsPort: port(s.httpsPort),
      mgmtAcl: { enabled: truth(s.mngAcl), active: s.mngAclActive == null ? null : text(s.mngAclActive), rules }
    },
    autoProvision: autoProvisionFrom(s)
  };
}

const AUTO_CONFIG_STATUS = { 1: null, 8: 'downloading', 21: 'finished', 10: 'no file given', 11: 'no file found', 13: 'download failed', 19: 'save failed', 20: 'no route to the server' };
const AUTO_UPDATE_STATUS = { 1: null, 4: 'downloading', 5: 'download failed', 8: 'already up to date', 9: 'no file found', 10: 'no image found', 11: 'image not supported', 12: 'no route to the server' };
const PNP_STATE = { 0: 'starting', 1: 'looking for its server', 2: 'waiting to look again', 3: 'talking to its server', 4: 'waiting between sessions', 5: 'off', 6: 'not ready' };

/** The three ways a switch takes its configuration or firmware from the network. */
function autoProvisionFrom(s) {
  const status = (map, v) => (v == null ? null : (Number(v) in map ? map[Number(v)] : 'status ' + v));
  const pnpOn = s.pnpAdmin == null ? (s.pnpState == null ? null : Number(s.pnpState) !== 5) : Number(s.pnpAdmin) === 0;
  return {
    config: { on: enabled(s.autoConfig), last: status(AUTO_CONFIG_STATUS, s.autoConfigStatus) },
    firmware: { on: truth(s.autoUpdate), last: status(AUTO_UPDATE_STATUS, s.autoUpdateStatus) },
    pnp: {
      on: pnpOn,
      state: s.pnpState == null ? null : (PNP_STATE[Number(s.pnpState)] || 'state ' + s.pnpState),
      server: s.pnpServer == null ? null : inetText(Number(s.pnpServerType), Buffer.isBuffer(s.pnpServer) ? s.pnpServer : Buffer.from(String(s.pnpServer)))
    }
  };
}

// ---- writes ----------------------------------------------------------------

const OS = (oid, value) => ({ oid, type: snmp.ObjectType.OctetString, value: Buffer.from(String(value), 'utf8') });


/** Arcs for a length-prefixed string index. */
function stringIndex(str) {
  const b = Buffer.from(String(str), 'utf8');
  return b.length + '.' + Array.from(b).join('.');
}

/** "+hh:mm" or "-hh:mm" (the switch also accepts and shows "hh:mm" for +). */
function normaliseOffset(offset) {
  const m = /^([+-]?)(\d{1,2}):?(\d{2})$/.exec(String(offset || '').trim());
  if (!m) throw new Error('The time zone offset must look like +01:00 or -07:00.');
  const h = Number(m[2]), min = Number(m[3]);
  if (h > 14 || min > 59 || (min % 15)) throw new Error('The time zone offset must be between -12:00 and +14:00, in steps of 15 minutes.');
  const sign = m[1] === '-' ? '-' : '+';
  if (sign === '-' && h > 12) throw new Error('The time zone offset must be between -12:00 and +14:00.');
  return sign + String(h).padStart(2, '0') + ':' + String(min).padStart(2, '0');
}

/** Set the UTC offset and, optionally, its short name (up to 4 letters). */
async function setTimeZone(session, offset, code) {
  const off = normaliseOffset(offset);
  const vbs = [OS(SCALARS.zoneOffset, off)];
  if (code != null) {
    const c = String(code).trim();
    if (c && !/^[A-Za-z]{1,4}$/.test(c)) throw new Error('The time zone name must be 1 to 4 letters, such as MST.');
    vbs.push(OS(SCALARS.zoneCode, c));
  }
  await setVarbinds(session, vbs);
  return { zoneOffset: off, zoneCode: code == null ? undefined : String(code).trim() };
}

// ---- summer time ----
//
// Encoded from what the switch stored for "clock summer-time ... recurring
// eu" and "... usa" (probe of 2 Dec 2026, docs/SWITCH-NOTES.md): in
// recurring mode start and end are 14 characters, "WW DD MM hh:mm": the
// week of the month (1 first ... 4 fourth, 6 last), the weekday (1 Sunday
// ... 7 Saturday) and the month (1 to 12). EU reads "06 01 03 01:00" to
// "06 01 10 01:00"; USA "02 01 03 02:00" to "01 01 11 02:00". Each value is
// written in its own SET, mode first: the switch refuses start in the same
// PDU as the mode (NotWritable), and took the single-value SETs for every
// rule it was given. Summer time on set dates (mode 2) is not offered: no
// date-mode row was seen to encode from.

const DST_PRESETS = {
  eu: { start: { week: 6, day: 1, month: 3, time: '01:00' }, end: { week: 6, day: 1, month: 10, time: '01:00' } },
  usa: { start: { week: 2, day: 1, month: 3, time: '02:00' }, end: { week: 1, day: 1, month: 11, time: '02:00' } }
};

/** "WW DD MM hh:mm" as { week, day, month, time }, or null. */
function dstPoint(str) {
  const m = /^(\d\d) (\d\d) (\d\d) (\d\d:\d\d)$/.exec(String(str || ''));
  if (!m) return null;
  const p = { week: Number(m[1]), day: Number(m[2]), month: Number(m[3]), time: m[4] };
  return p.month >= 1 && p.month <= 12 && p.day >= 1 && p.day <= 7 ? p : null;
}
function dstText(p) {
  const two = (n) => String(n).padStart(2, '0');
  return two(p.week) + ' ' + two(p.day) + ' ' + two(p.month) + ' ' + p.time;
}
/** The recurring rule as { preset: 'eu' | 'usa' | 'custom', start, end }, or null. */
function dstRule(mode, start, end) {
  if (mode !== 1) return null;
  const a = dstPoint(start), b = dstPoint(end);
  if (!a || !b) return null;
  const preset = Object.keys(DST_PRESETS).find((k) => dstText(DST_PRESETS[k].start) === dstText(a) && dstText(DST_PRESETS[k].end) === dstText(b));
  return { preset: preset || 'custom', start: a, end: b };
}

function checkDstPoint(p, which) {
  const x = p || {};
  const week = Number(x.week), day = Number(x.day), month = Number(x.month);
  const time = String(x.time || '').trim();
  if (![1, 2, 3, 4, 6].includes(week)) throw new Error('The ' + which + ' week must be first, second, third, fourth or last.');
  if (!(day >= 1 && day <= 7)) throw new Error('The ' + which + ' day must be Sunday to Saturday.');
  if (!(month >= 1 && month <= 12)) throw new Error('The ' + which + ' month must be January to December.');
  const t = /^(\d{1,2}):(\d\d)$/.exec(time);
  if (!t || Number(t[1]) > 23 || Number(t[2]) > 59) throw new Error('The ' + which + ' time must look like 02:00.');
  return { week, day, month, time: t[1].padStart(2, '0') + ':' + t[2] };
}

/**
 * Summer time: { on: false } turns it off; { on: true, preset: 'eu' | 'usa' }
 * or { on: true, start, end } (each { week, day, month, time }) sets a rule
 * that repeats every year, with offsetMin (default 60) and an optional code.
 */
async function setSummerTime(session, opts) {
  const o = opts || {};
  if (!o.on) {
    await setVarbinds(session, [I(SCALARS.dstMode, 3)]);
    if ((await getInt(session, SCALARS.dstMode)) !== 3) throw new Error('The switch still has summer time on.');
    return { mode: 'none' };
  }
  const rule = o.preset ? DST_PRESETS[o.preset] : { start: checkDstPoint(o.start, 'start'), end: checkDstPoint(o.end, 'end') };
  if (!rule) throw new Error('The summer time rule must be eu, usa or a start and end.');
  const offset = o.offsetMin == null || o.offsetMin === '' ? 60 : Number(o.offsetMin);
  if (!Number.isInteger(offset) || offset < 1 || offset > 1440) throw new Error('The summer time offset must be 1 to 1440 minutes.');
  const code = o.code == null ? '' : String(o.code).trim();
  if (code && !/^[A-Za-z]{1,4}$/.test(code)) throw new Error('The summer time name must be 1 to 4 letters, such as MDT.');
  const start = dstText(rule.start), end = dstText(rule.end);

  const was = {
    mode: await getInt(session, SCALARS.dstMode), start: await getBytes(session, SCALARS.dstStart),
    end: await getBytes(session, SCALARS.dstEnd), offset: await getInt(session, SCALARS.dstOffset), code: await getBytes(session, SCALARS.dstCode)
  };
  const steps = [[I(SCALARS.dstMode, 1)], [OS(SCALARS.dstStart, start)], [OS(SCALARS.dstEnd, end)], [I(SCALARS.dstOffset, offset)], [OS(SCALARS.dstCode, code)]];
  const readsBack = async () => (await getInt(session, SCALARS.dstMode)) === 1 &&
    String(await getBytes(session, SCALARS.dstStart)) === start && String(await getBytes(session, SCALARS.dstEnd)) === end &&
    (await getInt(session, SCALARS.dstOffset)) === offset && String((await getBytes(session, SCALARS.dstCode)) || '') === code;
  const undo = async () => {
    if (was.mode === 1 && was.start && was.end) {
      for (const pdu of [[I(SCALARS.dstMode, 1)], [{ oid: SCALARS.dstStart, type: snmp.ObjectType.OctetString, value: was.start }],
        [{ oid: SCALARS.dstEnd, type: snmp.ObjectType.OctetString, value: was.end }], [I(SCALARS.dstOffset, was.offset || 60)]]) await setVarbinds(session, pdu).catch(() => {});
    } else if (was.mode != null) await setVarbinds(session, [I(SCALARS.dstMode, was.mode)]).catch(() => {});
  };
  const r = await tryForms(session, [['one value per SET, mode first', steps]], readsBack, undo)
    .catch((e) => { throw new Error('The switch did not take the summer time rule. ' + e.message); });
  return { mode: 'recurring', start, end, offsetMin: offset, code, via: r.via };
}

/**
 * The Overview's clock scalars (health.js CLOCK_SCALARS) as a full collection
 * would hold them, from a readSystem result. readSystem reads the same three
 * objects, so after it re-reads Clock and time servers (a clock trap) the
 * Health page's Clock check can follow without another request. Only what was
 * reported is returned.
 */
function clockScalars(system) {
  const t = system && system.time;
  if (!t) return {};
  const out = {};
  const code = Object.keys(CLOCK).find((k) => CLOCK[k] === t.clock);
  if (code) out.rlClockStatus = { value: Number(code), display: t.clock, oid: SCALARS.clockStatus };
  const sntp = t.sntp || {};
  if (sntp.unicast != null) {
    out.rlSntpUnicastAdminState = { value: sntp.unicast ? 1 : 2, display: sntp.unicast ? 'enabled' : 'disabled', oid: SCALARS.sntpUnicast };
  }
  if (sntp.sinceSyncSec != null) out.rlSntpTimeSinceLastSync = { value: sntp.sinceSyncSec, display: String(sntp.sinceSyncSec), oid: SCALARS.sntpSinceSync };
  return out;
}

/** Turn SNTP (unicast) on or off. */
async function setSntp(session, on) {
  await setVarbinds(session, [I(SCALARS.sntpUnicast, on ? 1 : 2)]);
  return { unicast: !!on };
}

// ---- SNTP servers ----
//
// Proven on a C1300 (4.1.9.92, probe of 1 Dec 2026, docs/SWITCH-NOTES.md):
// a new row is taken only as polled, key 0 (Unsigned32) and createAndGo in
// one PDU. createAndGo alone and every createAndWait are refused; the key as
// an Integer is WrongType; the index needs its length byte.

const net = require('net');

/** The rlSntpConfigServerInetTable index for an address or host name. */
function sntpServerIndex(address) {
  const a = String(address || '').trim();
  if (net.isIPv4(a)) return '1.4.' + a.split('.').map(Number).join('.');
  if (net.isIPv6(a)) {
    const [head, tail] = a.includes('::') ? a.split('::') : [a, null];
    const parts = (x) => (x ? x.split(':') : []);
    const h = parts(head), t = parts(tail);
    const groups = tail === null ? h : [...h, ...Array(8 - h.length - t.length).fill('0'), ...t];
    const bytes = [];
    for (const g of groups) { const n = parseInt(g, 16); bytes.push(n >> 8, n & 255); }
    return '2.16.' + bytes.join('.');
  }
  return '16.' + stringIndex(a);
}

/** An IPv4 address or a host name the switch can look up; IPv6 is not proven yet. */
function checkSntpServer(address) {
  const a = String(address || '').trim();
  if (!a) throw new Error('Enter a time server address or host name.');
  if (net.isIPv6(a)) throw new Error('IPv6 time servers are not supported here yet. Use an IPv4 address or a host name.');
  if (net.isIPv4(a)) {
    const first = Number(a.split('.')[0]);
    if (first === 0 || first >= 224 || a === '255.255.255.255') throw new Error(a + ' is not a valid time server address.');
    return a;
  }
  if (/^[\d.]+$/.test(a)) throw new Error(a + ' is not a valid IPv4 address.');
  if (a.length > 158 || !/^(?=.{1,158}$)([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*\.?$/.test(a)) {
    throw new Error(a + ' is not a valid host name.');
  }
  return a.replace(/\.$/, '');
}

const sntpOid = (col, address) => SNTP_SERVERS + '.' + col + '.' + sntpServerIndex(address);

/** Add a time server the switch polls. Taken when its row reads active. */
async function addSntpServer(session, address) {
  const a = checkSntpServer(address);
  if ((await getInt(session, sntpOid(10, a))) != null) throw new Error(a + ' is already a time server.');
  const r = await tryForms(session, [
    ['polled, key 0 and createAndGo', [[I(sntpOid(3, a), 1), G(sntpOid(9, a), 0), I(sntpOid(10, a), ROW.createAndGo)]]]
  ], async () => (await getInt(session, sntpOid(10, a))) === ROW.active,
  async () => { if ((await getInt(session, sntpOid(10, a))) != null) await setVarbinds(session, [I(sntpOid(10, a), ROW.destroy)]); })
    .catch((e) => { throw new Error('The switch did not add ' + a + '. ' + e.message); });
  return { server: a, via: r.via };
}

/** Remove a time server. Taken when its row is gone. */
async function removeSntpServer(session, address) {
  const a = String(address || '').trim();
  if (!a) throw new Error('Enter a time server address or host name.');
  if ((await getInt(session, sntpOid(10, a))) == null) throw new Error(a + ' is not a time server on this switch.');
  await setVarbinds(session, [I(sntpOid(10, a), ROW.destroy)]);
  if ((await getInt(session, sntpOid(10, a))) != null) throw new Error('The switch still lists ' + a + ' after removing it.');
  return { removed: a };
}

/** Set the clock. `local` is the switch's local time as "YYYY-MM-DD hh:mm:ss". */
async function setClock(session, local) {
  const m = /^20(\d\d)-(\d\d)-(\d\d)[ T](\d\d):(\d\d)(?::(\d\d))?$/.exec(String(local || '').trim());
  if (!m) throw new Error('The time must look like 2026-11-25 15:30:00.');
  const v = m[3] + m[2] + m[1] + m[4] + m[5] + (m[6] || '00');
  await setVarbinds(session, [OS(SCALARS.dateTime, v)]);
  return { set: switchDateTime(v) };
}

// ---- local users ----

function checkUserName(name) {
  const n = String(name || '');
  if (!/^[A-Za-z0-9._@-]{1,20}$/.test(n)) throw new Error('A user name is 1 to 20 letters, digits, dots, dashes, underscores or @.');
  return n;
}

function checkPrivilege(priv) {
  const n = Number(priv);
  if (!(n === 1 || n === 7 || n === 15)) throw new Error('The privilege must be 1 (read-only), 7 (limited) or 15 (admin).');
  return n;
}

const userOid = (col, name) => USERS + '.' + col + '.' + stringIndex(name);

// The last admin (privilege 15) cannot be removed or demoted: without one,
// nobody can sign in to the switch's CLI or web pages to manage it.
async function guardLastAdmin(session, name) {
  const admins = (await readUsers(session)).filter((u) => u.privilege === 15);
  if (admins.length === 1 && admins[0].name === name) {
    throw new Error(name + ' is the only admin (privilege 15). Add another admin first.');
  }
}

async function setUserPrivilege(session, name, privilege) {
  const n = checkUserName(name), pr = checkPrivilege(privilege);
  if (pr !== 15) await guardLastAdmin(session, n);
  await setVarbinds(session, [I(userOid(3, n), pr)]);
  return { user: n, privilege: pr };
}

const PASSWORD_SCALARS = {};
for (const k of ['pwMinLength', 'pwComplexity', 'pwMinClasses', 'pwRepeat', 'pwNotName', 'pwNotMaker', 'pwNotSequence']) PASSWORD_SCALARS[k] = SCALARS[k];

// Cisco's look-alike swaps for the manufacturer's-name rule: 1, | or ! for
// i, 0 for o, $ for s.
const unswap = (t) => t.toLowerCase().replace(/[1|!]/g, 'i').replace(/0/g, 'o').replace(/\$/g, 's');

// The longest run of 4 or more characters that follow each other in
// counting order or along a keyboard row, either way round ('0123',
// 'dcba', 'qwer'); '' when there is none.
const SEQUENCES = ['abcdefghijklmnopqrstuvwxyz', '01234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'];
function sequenceIn(pw) {
  const low = pw.toLowerCase();
  for (let i = 0; i + 4 <= low.length; i++) {
    const four = low.slice(i, i + 4);
    const rev = four.split('').reverse().join('');
    if (SEQUENCES.some((q) => q.includes(four) || q.includes(rev))) return four;
  }
  return '';
}

/**
 * Check a new password against the switch's own rules, so a password it
 * would not take is refused here with the reason, not by a silent no-op.
 * Printable ASCII without spaces, at most 64 characters.
 */
function checkPassword(password, name, rules) {
  const pw = String(password == null ? '' : password);
  const r = rules || {};
  if (!pw) throw new Error('Enter a password.');
  if (!/^[\x21-\x7e]+$/.test(pw)) throw new Error('A password must be letters, digits and symbols, without spaces.');
  if (pw.length > 64) throw new Error('A password must be at most 64 characters.');
  const min = Math.max(1, Number(r.minLength) || 0);
  if (pw.length < min) throw new Error('A password must be at least ' + min + ' characters on this switch.');
  if (!r.complexity) return pw;
  const classes = [/[a-z]/, /[A-Z]/, /[0-9]/, /[^A-Za-z0-9]/].filter((re) => re.test(pw)).length;
  if (r.minClasses && classes < r.minClasses) {
    throw new Error('A password must mix at least ' + r.minClasses + ' of: lowercase letters, capitals, digits and symbols.');
  }
  if (r.maxRepeat) {
    const run = new RegExp('(.)\\1{' + r.maxRepeat + '}');
    if (run.test(pw)) throw new Error('A password cannot have the same character more than ' + r.maxRepeat + ' times in a row.');
  }
  // The switch refuses a password that is the user name, or holds the
  // manufacturer's name even with look-alike characters (C!sc0), either way
  // round; a run such as 0123 or qwer; or a word from its excluded list.
  const low = pw.toLowerCase();
  const same = (word) => low === word || low === word.split('').reverse().join('');
  if (r.notUserName && name && same(String(name).toLowerCase())) throw new Error('A password cannot be the user name.');
  if (r.notMaker && /cisco|ocsic/.test(unswap(pw))) throw new Error('A password cannot contain cisco, even written with look-alike characters such as C!sc0.');
  const run = r.notSequence ? sequenceIn(pw) : '';
  if (run) throw new Error('A password cannot have 4 characters in a row in counting or keyboard order, such as ' + pw.substr(low.indexOf(run), 4) + '.');
  const word = (r.excluded || []).find((w) => low.includes(String(w).toLowerCase()));
  if (word) throw new Error('A password cannot contain ' + word + ', a word excluded on this switch.');
  return pw;
}

async function readPasswordRules(session) {
  const [s, excluded] = await Promise.all([getScalars(session, PASSWORD_SCALARS, 15), readExcludedWords(session).catch(() => [])]);
  return passwordRules(s, excluded);
}

// WrongValue on the password means the switch turned the password itself
// down (a rule the app does not know), not the write.
function passwordRefusal() {
  return new Error('The switch turned down this password: it breaks one of the switch\u2019s password rules. Try another.');
}

// One user's stored password (its hash) as hex, '' when it has none, null
// when the user is not there. Only ever compared, never returned or logged.
async function storedPassword(session, name) {
  const b = await getBytes(session, userOid(2, name));
  if (b) return b.toString('hex');
  return (await getInt(session, userOid(3, name))) == null ? null : '';
}

/**
 * Add a local user with a password and a privilege. One createAndGo with
 * "$" and the clear text, as the MIB's form a. The switch answers
 * CommitFailed and still creates the user with that password, so the user
 * is read back: there, with the privilege and a stored password. A row left
 * without a password is removed.
 */
async function addUser(session, name, password, privilege) {
  const n = checkUserName(name), pr = checkPrivilege(privilege);
  if ((await getInt(session, userOid(3, n))) != null) throw new Error('A user called ' + n + ' already exists.');
  const pw = checkPassword(password, n, await readPasswordRules(session));
  const r = await tryForms(session, [
    ['createAndGo with the password', [[OS(userOid(2, n), '$' + pw), I(userOid(3, n), pr), I(userOid(4, n), ROW.createAndGo)]]]
  ], async () => (await getInt(session, userOid(3, n))) === pr && !!(await storedPassword(session, n)),
  async () => { if ((await getInt(session, userOid(3, n))) != null) await setVarbinds(session, [I(userOid(4, n), ROW.destroy)]); },
  { readBackAfterRefusal: true }).catch((e) => {
    if (/WrongValue/.test(e.message)) throw passwordRefusal(e);
    throw new Error('The switch did not add ' + n + '. ' + e.message);
  });
  return { user: n, privilege: pr, via: r.via };
}

/**
 * Change a user's password. First through the password table (name, new,
 * confirm), then by writing "$" and the clear text into the user table.
 * Either is taken only when the stored password then differs: the switch
 * salts each hash, so even the same password reads back changed.
 */
async function setUserPassword(session, name, password) {
  const n = checkUserName(name);
  const before = await storedPassword(session, n);
  if (before == null) throw new Error('There is no user called ' + n + '.');
  const pw = checkPassword(password, n, await readPasswordRules(session));
  const pwOid = (col) => PASSWORDS + '.' + col + '.' + stringIndex(n);
  const r = await tryForms(session, [
    ['the password table', [[OS(pwOid(1), n), OS(pwOid(3), pw), OS(pwOid(4), pw)]]],
    ['the user table', [[OS(userOid(2, n), '$' + pw)]]]
  ], async () => { const now = await storedPassword(session, n); return !!now && now !== before; }, null,
  { readBackAfterRefusal: true }).catch((e) => {
    if (/WrongValue/.test(e.message)) throw passwordRefusal(e);
    throw new Error('The switch did not change the password of ' + n + '. ' + e.message);
  });
  return { user: n, via: r.via };
}

async function deleteUser(session, name) {
  const n = checkUserName(name);
  await guardLastAdmin(session, n);
  await setVarbinds(session, [I(userOid(4, n), ROW.destroy)]);
  return { deleted: n };
}

// ---- management services ----

// value(on) for each service's object: TruthValue true(1)/false(2), or the
// SSH server's enable(1)/disable(2).
const SERVICES = {
  ssh: { oid: SCALARS.ssh, label: 'SSH' },
  telnet: { oid: SCALARS.telnet, label: 'Telnet' },
  https: { oid: SCALARS.https, label: 'HTTPS' },
  http: { oid: SCALARS.http, label: 'HTTP' }
};

/**
 * Turn a management service on or off. Turning off the last of SSH, Telnet,
 * HTTPS and HTTP is refused: the switch could then only be managed from its
 * console port and over SNMP.
 */
async function setService(session, service, on) {
  const svc = SERVICES[service];
  if (!svc) throw new Error('service must be ssh, telnet, https or http.');
  if (!on) {
    const now = await getScalars(session, SCALARS, 15);
    const stillOn = Object.keys(SERVICES).filter((k) => k !== service && Number(now[k]) === 1);
    if (!stillOn.length) throw new Error('Turning off ' + svc.label + ' would leave no way to sign in except the console port. Turn on another service first.');
  }
  await setVarbinds(session, [I(svc.oid, on ? 1 : 2)]);
  return { service, on: !!on };
}

// ---- auto-provisioning ----

/**
 * Turn one way of provisioning from the network on or off: 'config' (a
 * configuration file from DHCP option 67), 'firmware' (a firmware image
 * named by DHCP) or 'pnp' (Cisco Plug and Play). The read-back decides.
 */
async function setAutoProvision(session, what, on) {
  const want = !!on;
  const now = async () => autoProvisionFrom(await getScalars(session, SCALARS, 15))[what].on;
  let forms;
  if (what === 'config') forms = [['one SET', [[I(SCALARS.autoConfig, want ? 1 : 2)]]]];
  else if (what === 'firmware') forms = [['one SET', [[I(SCALARS.autoUpdate, want ? 1 : 2)]]]];
  else if (what === 'pnp') {
    // The admin state set by hand, on the current row, then on the next,
    // each alone and then with its owner set to static (2).
    const v = want ? 0 : 1;
    forms = [
      ['static row 2', [[I(PNP_STATIC + '.28.2', v)]]],
      ['static row 2 with owner', [[I(PNP_STATIC + '.28.2', v), I(PNP_STATIC + '.29.2', 2)]]],
      ['static row 1', [[I(PNP_STATIC + '.28.1', v)]]],
      ['static row 1 with owner', [[I(PNP_STATIC + '.28.1', v), I(PNP_STATIC + '.29.1', 2)]]]
    ];
  } else throw new Error('what must be config, firmware or pnp.');
  const r = await tryForms(session, forms, async () => (await now()) === want);
  return Object.assign({ what, on: want }, r);
}

module.exports = { readSystem, setAutoProvision, autoProvisionFrom, PNP, PNP_STATIC, readTime, clockScalars, setTimeZone, setSummerTime, dstRule, dstText, DST_PRESETS, setSntp, setClock, addSntpServer, removeSntpServer, sntpServerIndex, checkSntpServer,
  setUserPrivilege, deleteUser, addUser, setUserPassword, checkPassword, setService, normaliseOffset, stringIndex, switchDateTime, takeInet, inetText, SCALARS, SNTP_SERVERS, SNTP_SYNC, USERS, PASSWORDS, MNG_RULES };
