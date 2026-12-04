'use strict';

/**
 * Sign-in and access over SNMP: the login banners, the sign-in lockout
 * (the switch's "quiet mode": after N failed sign-ins within a window, it
 * refuses sign-ins for a while) and the HTTPS certificates.
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101):
 *   CISCOSB-BANNER-MIB, rlBanner V.133:
 *     rlBannerMessageTable .1.1 (index: type, section 1..13): .3 text, up to
 *       160 octets a section, 2000 in all. "Overwriting is not supported":
 *       a banner is cleared (rlBannerMessageClear) and written again.
 *     rlBannerManageTable .2.1 (index: type): .1 SSH, .2 Telnet, .3 console
 *       (EnabledStatus: 1 shown, 2 hidden)
 *     rlBannerMessageClear .3 (BannerMessageType: setting it clears that banner)
 *     BannerMessageType: rlBannerMOTD(1), rlBannerLogin(2), rlBannerExec(3)
 *   CISCOSB-AAA, V.79:
 *     rlAAALoginFailedAttemptsQuietTable .85.1 (one row, index 1):
 *       .2 SamplingPeriod (0..3600 s, the window), .3 SamplingNumber (0..100,
 *       the failures), .4 QuietPeriod (0..65535 s, how long sign-ins are
 *       refused), .5 SamplingRemainPeriod (ro), .6 SamplingCurrentNumber (ro),
 *       .7 SamplingEnable (TruthValue)
 *     .81 QuietActiveAccessClassName (the management access list the switch
 *       applies while it refuses sign-ins), .82 QuietActiveMode (1 active,
 *       2 inactive, ro), .83 QuietActiveRemainTime (ro), .84
 *       QuietActiveTerminateAction (TruthValue: true ends it now)
 *   CISCOSB-SSL, V.100:
 *     rlSslCertificateChainDisplayTable .16.1 (index: certificate id,
 *       chain index 0): .6 serial, .7 issuer, .8 subject, .9 not before,
 *       .10 not after ("DDMMYYYYHHmmSS"), .11 valid, .12 why not valid,
 *       .13 signature algorithm, .15 fingerprint algorithm, .16 fingerprint,
 *       .17 key size
 *     rlSslCertificateGenerationTable .1.1 (index 1, always): .2 id (which
 *       certificate), .3 country (2 letters), .4 state, .5 locality, .6 org,
 *       .7 unit, .8 common name, .9 valid days, .10 RSA key bits, .11
 *       passphrase (never read here), .12 action
 *       (generateRsaKeyAndSelfSignedCertificate 1, generateSelfSignedCertificate 2)
 *   CISCOSB-SSH-MIB, rlSsh V.78.2:
 *     rlSshServerAuthorizedUsersPublicKeyTable .3.1 (index: user name as
 *       length + characters, fragment id): .3 FragmentText (a part of the
 *       key's readable text), .4 FragmentStatus (RowStatus; "a user is
 *       deleted if it has no remaining fragments")
 *     rlSshServerAuthorizedUsersPublicKeyFingerprintTable .5.1 (index: user
 *       name as length + characters, digest format hex 0 / bubbleBabble 1):
 *       .2 algorithm (rsa1 0, rsa 1, dsa 2, ec 3, none 999), .4 fingerprint.
 *       The switch fills it from a key it has parsed.
 *     rlSshServerEnablePublicKeyAuthentication .103 (enable 1, disable 2):
 *       SSH tries a user's key before the password.
 *     rlSshServerEnablePublicKeyAuthAutoLogin .107 (enable 1, disable 2): a
 *       user whose key matched and who is in the local user list is signed
 *       in without a password.
 *   CISCOSB-EMBWEB, V.66: .12 HTTPS port, .13 HTTPS on, .26 the certificate
 *     HTTPS uses (rlEmWebHttpsActiveCertificateId)
 *
 *   Sign-in settings (v2.23), scalars, each 0 = off:
 *     CISCOSB-LCLI V.74: .2 rlLCliTimeout (console), .6 SSH, .7 Telnet
 *       (Unsigned32, seconds without input before the CLI signs out)
 *     CISCOSB-EMBWEB V.66: .7 rlEmWebMaxIdleTimeout (HTTP) and .29 HTTPS
 *       (seconds without a request), .31 rlEmWebMaxHardTimeout (HTTP) and .32
 *       HTTPS (seconds after sign-in, however busy; at most 168 hours)
 *     CISCOSB-AAA V.79: .67 rlAAAPasswordGlobalAgingTime (0..365 days),
 *       .79 rlAAALoginAttemptsDelay (0..10 s between failed sign-ins), .80
 *       the delay in force now (read only here)
 *   Sign-in methods (read only), CISCOSB-AAA V.79:
 *     rlAAAMethodListTable .15.1 (index: name as length + characters): .2 to
 *       .8 MethodType1..7 (RlAAAMethodtype: deny 0, line password 1, enable
 *       password 2, local users 3, RADIUS 4, TACACS+ 5, none 6, already
 *       signed in 7), tried in order until one answers.
 *     rlAAALineTable .16.1 (index: port type (network 1, console 2), ifIndex
 *       0, service (telnet 1, http 2, ssh 3, https 4, ... debug 7)): .4 the
 *       method list for level 1 (signing in) ... .18 for level 15 (enable).
 *       Column 19 is the line password and 25 its salt: never read. Column 4
 *       is walked (the walk's read-ahead lands in column 5) and column 18 is
 *       asked for by GET, row by row, so no request comes near column 19.
 *     rlAAACommandsMethodListTable .93.1 (index: action (authorization 1,
 *       accounting 2), level, name): .4 to .10 method types.
 *     rlAAACommandsLineTable .94.1 (index: action, level, port type, ifIndex,
 *       service): .6 the method list name.
 *
 * Read on 192.168.98.253 (C1300-24MGP-4X, 4.1.9.92), 3 Dec 2026: no banner
 * text, every banner shown on SSH, Telnet and console; lockout off (all 0,
 * enable false), access list during a block 'console-only'; certificates 1
 * and 2, both self-signed RSA 2048, HTTPS on certificate 1. The per-user
 * lockout scalar rlAAAMaxNumLogAttmpts (V.79.50) did not answer.
 */

const snmp = require('net-snmp');
const crypto = require('node:crypto');
const { APP_SSH_ALGORITHMS } = require('./ssh-algorithms');
const { getChunk, getScalars, num, truth, text } = require('./switch-read');
const { walkColumns, getRows } = require('./switch-ports');
const { setVarbinds, tryForms, nameIndex, I, G, OCT } = require('./snmp-write');
const sshHostKey = require('./ssh-hostkey');
const knownHosts = require('./known-hosts');
const { boundedWalkRaw } = require('./snmp-core');

const V = '1.3.6.1.4.1.9.6.1.101';
const BANNER = V + '.133';
const BANNER_TEXT = BANNER + '.1.1';
const BANNER_SHOW = BANNER + '.2.1';
const BANNER_CLEAR = BANNER + '.3.0';
const QUIET = V + '.79.85.1';
const CERTS = V + '.100.16.1';
const CERT_GEN = V + '.100.1.1';
// rlSslCertificateExportTable (index id . type . fragment): only types 1
// (signing request, PEM) and 2 (certificate, PEM) are ever asked for; type 4
// holds the private key. rlSslCertificateImportTable (index id . format .
// fragment, x509 = 1): 4 text, 5 RowStatus. Setting rlSslCertificateSave
// (slot 1) or rlSslCertificateSave2 (slot 2) to the slot copies its import
// rows in: on .253, 4 Dec 2026, Save = 2 answered commitFailed and Save2 = 2
// installed certificate 2.
const CERT_EXPORT_TEXT = V + '.100.2.1.4';
const CERT_IMPORT = V + '.100.6.1';
const CERT_SAVE = V + '.100.3.0';
const CERT_SAVE_FORMAT = V + '.100.4.0';
const CERT_SAVE2 = V + '.100.9.0';
const CERT_FRAGMENT = 160;
const SSH_KEYS = V + '.78.2.3.1';
const SSH_PRINTS = V + '.78.2.5.1';

const SCALARS = {
  quietAcl: V + '.79.81.0',
  quietMode: V + '.79.82.0',
  quietRemain: V + '.79.83.0',
  httpsPort: V + '.66.12.0',
  https: V + '.66.13.0',
  httpsCert: V + '.66.26.0',
  sshKeyAuth: V + '.78.2.103.0',
  sshKeyAlone: V + '.78.2.107.0',
  sshPort: V + '.78.2.101.0',
  sshOn: V + '.78.2.102.0',
  sshDefaultKeys: V + '.78.2.105.0',
  sshPassword: V + '.78.2.108.0',
  sshLogging: V + '.78.2.109.0',
  sshMac: V + '.78.2.110.0',
  sshEnc: V + '.78.2.111.0',
  sshKex: V + '.78.2.112.0',
  sshHostkey: V + '.78.2.113.0'
};
// The SSH server's algorithm lists (CISCOSB-ssh.mib, v2.28): one octet per
// algorithm, in the switch's order of preference. `app` is the list in
// ssh-algorithms.js the same algorithms go by, with ssh2's names.
const SSH_ALGORITHMS = {
  mac: { scalar: 'sshMac', app: 'hmac', names: { 1: 'hmac-sha1', 2: 'hmac-sha2-256', 3: 'hmac-sha2-512' } },
  enc: { scalar: 'sshEnc', app: 'cipher', names: { 1: 'aes128-ctr', 2: 'aes192-ctr', 3: 'aes256-ctr', 4: 'chacha20-poly1305@openssh.com', 5: 'aes128-gcm@openssh.com', 6: 'aes256-gcm@openssh.com' } },
  kex: { scalar: 'sshKex', app: 'kex', names: { 1: 'diffie-hellman-group16-sha512', 2: 'diffie-hellman-group14-sha1' } },
  hostkey: { scalar: 'sshHostkey', app: 'serverHostKey', names: { 1: 'ssh-dss', 2: 'ssh-rsa', 3: 'rsa-sha2-256', 4: 'rsa-sha2-512' } }
};
// The ones that lean on SHA-1 or DSA, which current OpenSSH turns off.
const SSH_OLD = ['hmac-sha1', 'diffie-hellman-group14-sha1', 'ssh-rsa', 'ssh-dss'];
// rlSshServerDefaultKeyFlag: which host keys are still the switch's own
// automatically made ones (CISCOSB-ssh.mib: rsa 1, dsa 2, rsa-dsa 3, ec 4,
// all 99, none 100).
const SSH_KEY_ALGORITHM = { 1: 'rsa', 2: 'dsa', 3: 'rsa and dsa', 4: 'ec', 99: 'all', 100: 'none' };
const RSA_IS_DEFAULT = [1, 3, 99];
const SSH_REGENERATE = V + '.78.2.104.0';
const SSH_DELETE_SELF = V + '.78.2.106.0';
const algorithmList = (kind, v) => (Buffer.isBuffer(v) ? Array.from(v).map((n) => SSH_ALGORITHMS[kind].names[n] || String(n)) : null);
const QUIET_END = V + '.79.84.0';

// The banners, by BannerMessageType, and where each is shown.
const BANNERS = { motd: 1, login: 2, exec: 3 };
const BANNER_OF = { 1: 'motd', 2: 'login', 3: 'exec' };
const WAYS = { ssh: 1, telnet: 2, console: 3 };
const SECTION = 160;
const SECTIONS = 13;
const BANNER_MAX = 2000;

const CERT_INVALID = { 0: null, 1: 'starts later', 2: 'expired', 3: 'revoked', 4: 'clock not set', 5: 'unknown' };

/** One banner's text from its sections, in order. */
function bannerText(sections) {
  return sections.sort((a, b) => a.n - b.n).map((x) => x.text).join('');
}

/** Every banner's text and where it is shown: { motd: { text, ssh, telnet, console }, ... }. */
async function readBanners(session) {
  const out = {};
  for (const [name] of Object.entries(BANNERS)) out[name] = { text: '', ssh: null, telnet: null, console: null };
  // Walked raw: the text keeps its line ends, which the shared walk's
  // printable-text check would turn into hex.
  const texts = await boundedWalkRaw(session, BANNER_TEXT + '.3').catch(() => []);
  const parts = {};
  for (const vb of texts) {
    if (snmp.isVarbindError(vb) || !String(vb.oid).startsWith(BANNER_TEXT + '.3.')) continue;
    const [type, n] = vb.oid.slice(BANNER_TEXT.length + 3).split('.').map(Number);
    const name = BANNER_OF[type];
    if (!name) continue;
    (parts[name] = parts[name] || []).push({ n, text: Buffer.isBuffer(vb.value) ? vb.value.toString('utf8') : String(vb.value || '') });
  }
  for (const [name, list] of Object.entries(parts)) out[name].text = bannerText(list);
  const show = await walkColumns(session, BANNER_SHOW, [1, 2, 3]).catch(() => []);
  for (const r of show) {
    const name = BANNER_OF[r.index[0]];
    if (!name) continue;
    const on = (v) => (v == null ? null : Number(v) === 1);
    Object.assign(out[name], { ssh: on(r.cols[1]), telnet: on(r.cols[2]), console: on(r.cols[3]) });
  }
  return out;
}

/** The lockout row and its state now. */
async function readLockout(session, s) {
  const [period, attempts, quiet, remain, current, enable] = await getChunk(session, [2, 3, 4, 5, 6, 7].map((c) => QUIET + '.' + c + '.1'));
  const v = (vb) => (!vb || snmp.isVarbindError(vb) ? null : vb.value);
  const on = truth(v(enable));
  return {
    on: on == null ? null : on && Number(v(attempts)) > 0 && Number(v(quiet)) > 0,
    attempts: num(v(attempts)),
    withinSec: num(v(period)),
    blockSec: num(v(quiet)),
    windowLeftSec: num(v(remain)),
    failuresNow: num(v(current)),
    blocking: s.quietMode == null ? null : Number(s.quietMode) === 1,
    blockLeftSec: num(s.quietRemain),
    accessList: s.quietAcl == null ? null : text(s.quietAcl)
  };
}

/** "DDMMYYYYHHmmSS" as "YYYY-MM-DD hh:mm:ss", or the text as it came. */
function certTime(t) {
  const m = /^(\d{2})(\d{2})(\d{4})(\d{2})(\d{2})(\d{2})$/.exec(String(t || '').trim());
  return m ? m[3] + '-' + m[2] + '-' + m[1] + ' ' + m[4] + ':' + m[5] + ':' + m[6] : String(t || '').trim();
}

/** "C=  , ST= , L= , CN=x, O= , OU= " -> { C, ST, L, CN, O, OU }, blanks dropped. */
function certName(t) {
  const out = {};
  for (const part of String(t || '').split(/,\s*/)) {
    const m = /^([A-Za-z]+)=(.*)$/.exec(part.trim());
    if (m && m[2].trim()) out[m[1]] = m[2].trim();
  }
  return out;
}

// Bytes as "89:84:fb"; a walk hands them over already as "89 84 fb".
const hex = (v) => (Buffer.isBuffer(v) ? Array.from(v).map((b) => b.toString(16).padStart(2, '0')).join(':')
  : (v == null ? '' : String(v).trim().replace(/\s+/g, ':')));

/** The certificates the switch holds, by id. */
async function readCertificates(session) {
  const rows = await walkColumns(session, CERTS, [6, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17]);
  return rows.filter((r) => r.index[1] === 0 || r.index.length === 1).map((r) => ({
    id: r.index[0],
    subject: certName(text(r.cols[8])),
    issuer: certName(text(r.cols[7])),
    selfSigned: text(r.cols[7]) === text(r.cols[8]),
    validFrom: certTime(text(r.cols[9])),
    validTo: certTime(text(r.cols[10])),
    valid: truth(r.cols[11]),
    whyNot: CERT_INVALID[num(r.cols[12])] || null,
    signature: text(r.cols[13]),
    keyBits: num(r.cols[17]),
    serial: hex(r.cols[6]),
    fingerprint: (text(r.cols[15]) ? text(r.cols[15]) + ' ' : '') + hex(r.cols[16])
  }));
}

/**
 * Everything the Sign-in and certificates card shows. A part the switch does
 * not answer is null or empty, never an error for the whole read.
 */
async function readAccess(session) {
  const s = await getScalars(session, SCALARS).catch(() => ({}));
  const safe = (p, empty) => p.catch(() => empty);
  return {
    banners: await safe(readBanners(session), null),
    lockout: await safe(readLockout(session, s), null),
    https: { on: truth(s.https), port: num(s.httpsPort), certificate: num(s.httpsCert) },
    certificates: await safe(readCertificates(session), []),
    ssh: { keyAuth: enabled(s.sshKeyAuth), keyAlone: enabled(s.sshKeyAlone), keys: await safe(readSshKeys(session), []), server: sshServerOf(s) },
    signIn: await safe(readSignInSettings(session), null),
    methods: await safe(readSignInMethods(session), null)
  };
}

// ---- SSH keys ----

// The SSH server's switches are enable(1)/disable(2), not TruthValue.
const enabled = (v) => (v == null ? null : Number(v) === 1);
// A key's type in words, from the key's own text.
const KEY_NAME = { 'ssh-rsa': 'RSA', 'ssh-dss': 'DSA', 'ssh-ed25519': 'Ed25519', 'ecdsa-sha2-nistp256': 'ECDSA', 'ecdsa-sha2-nistp384': 'ECDSA', 'ecdsa-sha2-nistp521': 'ECDSA' };
const KEY_FRAGMENT = 160;
const USER_MAX = 48;

/**
 * A row index that starts with a user name as length + characters:
 * { user, rest } (rest: the index parts after the name).
 */
function userIndex(a) {
  const n = a[0];
  return { user: Buffer.from(a.slice(1, 1 + n)).toString('utf8'), rest: a.slice(1 + n) };
}

/**
 * The fragment rows the switch holds, by user: { user: [{ id, text }] }.
 *
 * Only the text column (.3) is read, one row a request (GETNEXT). The
 * fingerprint table's algorithm column, whose read crashed .253, comes two
 * columns after this one in the switch's order (.3.1.4, the fingerprint
 * table's user name .5.1.1, then .5.1.2). A GETBULK asks the switch for the
 * rows after the last one it is given, so a bulk walk of a short key table
 * asked for the algorithm too, even though the app threw those rows away.
 * The last GETNEXT here lands on the status column (.3.1.4) of the first
 * row. snmp-core's NEVER_READ guard keeps every other request out as well.
 */
async function readKeyFragments(session) {
  const { boundedWalkPromise } = require('./collection');
  const base = SSH_KEYS + '.3';
  const vbs = await boundedWalkPromise(session, base, 'next', { maxRows: 600, raw: true });
  const out = {};
  for (const vb of vbs) {
    if (!vb || snmp.isVarbindError(vb) || !String(vb.oid).startsWith(base + '.')) continue;
    const { user, rest } = userIndex(vb.oid.slice(base.length + 1).split('.').map(Number));
    (out[user] = out[user] || []).push({ id: rest[0], text: Buffer.isBuffer(vb.value) ? vb.value.toString('utf8') : String(vb.value == null ? '' : vb.value) });
  }
  for (const list of Object.values(out)) list.sort((a, b) => a.id - b.id);
  return out;
}

/**
 * The users with a key, by name: the key's type from its own text, its
 * fingerprints (OpenSSH's MD5 form, "MD5:aa:bb:...", and bubble-babble),
 * and how many fragments it is in. A user appears from either table.
 *
 * Only the fingerprint column (.4) of the fingerprint table is read, never
 * the algorithm (.2): on .253 (4.1.9.92), 3 Dec 2026, reading the algorithm
 * of an ECDSA key crashed the switch ("Range error ... field =
 * rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm, value =
 * 880428628", a fatal error in the SNMP task, and a restart).
 */
async function readSshKeys(session) {
  const frags = await readKeyFragments(session);
  const prints = await walkColumns(session, SSH_PRINTS, [4]).catch(() => []);
  const users = {};
  const user = (name) => (users[name] = users[name] || { user: name, algorithm: null, fingerprint: '', bubble: '', fragments: 0, type: null });
  for (const [name, list] of Object.entries(frags)) {
    const u = user(name);
    const keyText = list.map((f) => f.text).join('');
    u.fragments = list.length;
    u.type = (/^(ssh-[a-z0-9]+|ecdsa-sha2-[a-z0-9]+)\s/.exec(keyText) || [])[1] || null;
    u.algorithm = KEY_NAME[u.type] || null;
  }
  for (const r of prints) {
    const { user: name, rest } = userIndex(r.index);
    const u = user(name);
    if (rest[0] === 0) u.fingerprint = text(r.cols[4]);
    if (rest[0] === 1) u.bubble = text(r.cols[4]);
  }
  return Object.values(users).sort((a, b) => a.user.localeCompare(b.user));
}

/** A user name for a key: 1 to 48 characters, no spaces. */
function checkKeyUser(name) {
  const u = String(name == null ? '' : name).trim();
  if (!u || u.length > USER_MAX || /[\s\x00-\x1f]/.test(u)) throw new Error('Enter a user name of 1 to ' + USER_MAX + ' characters, no spaces.');
  return u;
}

const KEY_TYPES = /^(ssh-rsa|ssh-dss|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521|ssh-ed25519)$/;
/**
 * An OpenSSH public key line ("ssh-rsa AAAA... comment"): { type, b64 }.
 * The blob must decode and name the same type it is labelled with, so a
 * pasted private key, a fingerprint or a cut-off key is caught here.
 */
function parsePublicKey(str) {
  const t = String(str == null ? '' : str).trim().replace(/\s+/g, ' ');
  if (/PRIVATE KEY/.test(t)) throw new Error('That is a private key. Paste the public key: the one line in the .pub file.');
  const m = /^(\S+) ([A-Za-z0-9+/]+={0,2})(?: .*)?$/.exec(t);
  if (!m || !KEY_TYPES.test(m[1])) throw new Error('Paste the public key: one line that starts with ssh-rsa or ssh-ed25519.');
  const blob = Buffer.from(m[2], 'base64');
  const n = blob.length >= 4 ? blob.readUInt32BE(0) : -1;
  if (n < 1 || blob.length < 4 + n || blob.slice(4, 4 + n).toString('latin1') !== m[1]) throw new Error('The key looks cut off or changed: its contents do not match its type.');
  return { type: m[1], b64: m[2] };
}

/** A string in fragments of at most `size` characters. */
function keyFragments(str, size) {
  const out = [];
  for (let i = 0; i < str.length; i += size) out.push(str.slice(i, i + size));
  return out;
}

/** Remove every fragment of a user's key, best effort (a failed form's undo). */
async function removeKeyFragments(session, user) {
  const list = (await readKeyFragments(session).catch(() => ({})))[user] || [];
  for (const f of list) await setVarbinds(session, [I(SSH_KEYS + '.4.' + nameIndex(user) + '.' + f.id, 6)]).catch(() => {});
}

/**
 * Give a user an SSH public key. The key's text ("ssh-rsa AAAA...", the
 * comment left off) goes in fragments of at most 160 characters numbered
 * from 0, each a row made with createAndGo, all in one PDU: the form .253
 * took on 3 Dec 2026 (4.1.9.92), for RSA 2048 (3 fragments) and Ed25519.
 * The same text from fragment 1, and the base64 alone, made rows the switch
 * never fingerprinted. The read-back decides: the switch lists a
 * fingerprint for the user only once it has parsed the key.
 *
 * ECDSA keys are refused before anything is sent: on .253 the app's
 * read-back of a P-256 key's algorithm crashed the switch. Whether the
 * switch takes one when that column is left alone is not yet tested
 * (docs/SWITCH-NOTES.md).
 */
async function addSshKey(session, name, keyText) {
  const user = checkKeyUser(name);
  const key = parsePublicKey(keyText);
  if (/^ecdsa-/.test(key.type)) throw new Error('An ECDSA key crashed the lab switch, so the app does not send them yet. Use an RSA or Ed25519 key.');
  const had = await readSshKeys(session);
  if (had.some((k) => k.user === user)) throw new Error(user + ' already has a key. Delete it first.');
  const ix = nameIndex(user);
  const rows = keyFragments(key.type + ' ' + key.b64, KEY_FRAGMENT).map((t, i) =>
    [OCT(SSH_KEYS + '.3.' + ix + '.' + i, Buffer.from(t, 'utf8')), I(SSH_KEYS + '.4.' + ix + '.' + i, 4)]);
  const r = await tryForms(session, [
    ['one PDU', [rows.reduce((a, x) => a.concat(x), [])]],
    ['a fragment per SET', rows]
  ], async () => (await readSshKeys(session)).some((k) => k.user === user && (k.fingerprint || k.bubble)),
  () => removeKeyFragments(session, user));
  const now = (await readSshKeys(session)).find((k) => k.user === user) || null;
  return Object.assign({ user, type: key.type, key: now }, r);
}

/** Delete a user's SSH key: every fragment. The read-back decides. */
async function deleteSshKey(session, name) {
  const user = checkKeyUser(name);
  const list = (await readKeyFragments(session))[user] || [];
  if (!list.length) throw new Error(user + ' has no key on the switch.');
  const ix = nameIndex(user);
  const destroy = list.map((f) => I(SSH_KEYS + '.4.' + ix + '.' + f.id, 6));
  const r = await tryForms(session, [
    ['every fragment in one PDU', [destroy]],
    ['a fragment per SET', destroy.map((vb) => [vb])]
  ], async () => !(await readSshKeys(session)).some((k) => k.user === user));
  return Object.assign({ user }, r);
}

const KEY_OPTIONS = { keyAuth: 'sshKeyAuth', keyAlone: 'sshKeyAlone' };
/** Turn SSH key sign-in (keyAuth) or signing in on the key alone (keyAlone) on or off. */
async function setSshKeyOption(session, option, on) {
  if (!Object.hasOwn(KEY_OPTIONS, option)) throw new Error('option must be one of ' + Object.keys(KEY_OPTIONS).join(', ') + '.');
  const oid = SCALARS[KEY_OPTIONS[option]];
  await setVarbinds(session, [I(oid, on ? 1 : 2)]);
  const back = await getScalars(session, { v: oid });
  if (enabled(back.v) !== !!on) throw new Error('The switch took the change but it reads back as ' + (enabled(back.v) ? 'on' : 'off') + '.');
  return { option, on: !!on };
}

// ---- Banners ----

function checkBanner(name) {
  if (!Object.hasOwn(BANNERS, name)) throw new Error('banner must be one of ' + Object.keys(BANNERS).join(', ') + '.');
  return BANNERS[name];
}

/**
 * A banner's text in sections of at most 160 octets, cut between characters.
 * Line ends become CR LF, as a terminal shows them.
 */
function bannerSections(str) {
  const t = String(str == null ? '' : str).replace(/\r\n?/g, '\n').replace(/\n/g, '\r\n');
  if (Buffer.byteLength(t, 'utf8') > BANNER_MAX) throw new Error('A banner must be at most ' + BANNER_MAX + ' characters.');
  const out = [];
  let cur = '';
  for (const ch of t) {
    if (Buffer.byteLength(cur + ch, 'utf8') > SECTION) { out.push(cur); cur = ''; }
    cur += ch;
  }
  if (cur) out.push(cur);
  if (out.length > SECTIONS) throw new Error('A banner must be at most ' + BANNER_MAX + ' characters.');
  return out;
}
// Compared without regard to how lines end.
const sameText = (a, b) => String(a).replace(/\r\n?/g, '\n').replace(/\s+$/, '') === String(b).replace(/\r\n?/g, '\n').replace(/\s+$/, '');

/**
 * Replace a banner's text: clear it, then write its sections in order.
 * An empty text only clears it. The read-back decides.
 */
async function setBannerText(session, name, str) {
  const type = checkBanner(name);
  const sections = bannerSections(str);
  const readsBack = async () => sameText(((await readBanners(session))[name] || {}).text || '', sections.join(''));
  await setVarbinds(session, [I(BANNER_CLEAR, type)]);
  if (!sections.length) {
    if (!(await readsBack())) throw new Error('The banner still reads back after clearing it.');
    return { banner: name, chars: 0, via: 'clear' };
  }
  const vb = (n, t) => OCT(BANNER_TEXT + '.3.' + type + '.' + n, Buffer.from(t, 'utf8'));
  const r = await tryForms(session, [
    ['one PDU', [sections.map((t, i) => vb(i + 1, t))]],
    ['a section per SET', sections.map((t, i) => [vb(i + 1, t)])]
  ], readsBack, [I(BANNER_CLEAR, type)]);
  return Object.assign({ banner: name, chars: sections.join('').length }, r);
}

/** Show or hide a banner on one way in: ssh, telnet or console. */
async function setBannerShown(session, name, way, on) {
  const type = checkBanner(name);
  if (!Object.hasOwn(WAYS, way)) throw new Error('way must be one of ' + Object.keys(WAYS).join(', ') + '.');
  await setVarbinds(session, [I(BANNER_SHOW + '.' + WAYS[way] + '.' + type, on ? 1 : 2)]);
  return { banner: name, way, on: !!on };
}

// ---- Sign-in lockout ----

function wholeIn(v, lo, hi, what) {
  const n = Number(v);
  if (!Number.isInteger(n) || n < lo || n > hi) throw new Error(what + ' is ' + lo + ' to ' + hi + '.');
  return n;
}

/**
 * Turn the lockout on: after `attempts` failures within `withinSec`, refuse
 * sign-ins for `blockSec`. Or off (all three back to 0). The read-back decides.
 */
async function setLockout(session, p) {
  const col = (c, v) => I(QUIET + '.' + c + '.1', v);
  const now = async () => readLockout(session, {});
  if (!p.on) {
    const r = await tryForms(session, [
      ['all off in one PDU', [[col(7, 2), col(2, 0), col(3, 0), col(4, 0)]]],
      ['values, then the switch', [[col(2, 0), col(3, 0), col(4, 0)], [col(7, 2)]]],
      ['the switch only', [[col(7, 2)]]]
    ], async () => (await now()).on === false);
    return Object.assign({ on: false }, r);
  }
  const attempts = wholeIn(p.attempts, 1, 100, 'Failed sign-ins');
  const withinSec = wholeIn(p.withinSec, 1, 3600, 'The window');
  const blockSec = wholeIn(p.blockSec, 1, 65535, 'The block');
  const values = [col(2, withinSec), col(3, attempts), col(4, blockSec)];
  const r = await tryForms(session, [
    ['one PDU', [values.concat([col(7, 1)])]],
    ['values, then the switch', [values, [col(7, 1)]]]
  ], async () => {
    const x = await now();
    return x.on === true && x.attempts === attempts && x.withinSec === withinSec && x.blockSec === blockSec;
  });
  return Object.assign({ on: true, attempts, withinSec, blockSec }, r);
}

/** End a block that is running now. */
async function endBlock(session) {
  await setVarbinds(session, [I(QUIET_END, 1)]);
  const s = await getScalars(session, { quietMode: SCALARS.quietMode });
  return { blocking: s.quietMode == null ? null : Number(s.quietMode) === 1 };
}

// ---- Sign-in settings: idle timeouts, password expiry, delay ----

// key: [oid, SNMP type, lowest non-zero value, highest, refused]. 0 turns
// each off. 'refused': read only here. The web session limits (V.66.31,
// .32) answered commitFailed on .253 (4.1.9.92), 4 Dec 2026, to every value
// tried (1, 24, 3600, 86400, and 86400 with the idle time in the same PDU):
// the MIB supports the write, the switch refuses it, cause unknown.
// The lowest is the app's floor, not the switch's: a CLI or web session
// that signs out within a minute locks the operator out of fixing it.
const SIGNIN = {
  consoleIdleSec: [V + '.74.2.0', 'G', 60, 3932159],
  sshIdleSec: [V + '.74.6.0', 'G', 60, 3932159],
  telnetIdleSec: [V + '.74.7.0', 'G', 60, 3932159],
  webIdleSec: [V + '.66.7.0', 'I', 60, 3932159],
  webHttpsIdleSec: [V + '.66.29.0', 'I', 60, 3932159],
  webMaxSec: [V + '.66.31.0', 'I', 300, 604800, 'refused'],
  webHttpsMaxSec: [V + '.66.32.0', 'I', 300, 604800, 'refused'],
  passwordDays: [V + '.79.67.0', 'I', 1, 365],
  delaySec: [V + '.79.79.0', 'I', 1, 10]
};
const SIGNIN_WORDS = {
  consoleIdleSec: 'The console idle time', sshIdleSec: 'The SSH idle time', telnetIdleSec: 'The Telnet idle time',
  webIdleSec: 'The web idle time', webHttpsIdleSec: 'The HTTPS idle time', webMaxSec: 'The web session limit',
  webHttpsMaxSec: 'The HTTPS session limit', passwordDays: 'Password expiry', delaySec: 'The sign-in delay'
};
const DELAY_NOW = V + '.79.80.0';
const METHOD_LISTS = V + '.79.15.1';
const LINES = V + '.79.16.1';
const CMD_LISTS = V + '.79.93.1';
const CMD_LINES = V + '.79.94.1';
const METHOD = { 0: 'deny', 1: 'line password', 2: 'enable password', 3: 'local users', 4: 'RADIUS', 5: 'TACACS+', 6: 'none', 7: 'already signed in' };
// rlAAALineTable rows by port type and service; the debug line is not a way in.
const LINE_WAY = { '1.0.1': 'telnet', '1.0.2': 'http', '1.0.3': 'ssh', '1.0.4': 'https', '2.0.0': 'console' };
const WAY_ORDER = ['console', 'ssh', 'telnet', 'http', 'https'];

/** A name index (length, then characters) as text. */
function nameOf(index) {
  return index.length && index[0] === index.length - 1 ? Buffer.from(index.slice(1)).toString('latin1') : null;
}

/** The method types of a row, in order, up to the first unused slot. */
function methodsOf(cols, from, to) {
  const out = [];
  for (let c = from; c <= to; c++) {
    if (cols[c] == null) break;
    const m = Number(cols[c]);
    if (m === 0 && out.length) break;   // deny(0) after a method: the slot is unused
    out.push(METHOD[m] || 'method ' + m);
    if (m === 0) break;
  }
  return out;
}

/** The sign-in settings: idle timeouts, session limits, password expiry and the delay. */
async function readSignInSettings(session) {
  const map = {};
  for (const [k, [oid]] of Object.entries(SIGNIN)) map[k] = oid;
  map.delayNow = DELAY_NOW;
  const s = await getScalars(session, map);
  const out = {};
  for (const k of Object.keys(SIGNIN)) out[k] = num(s[k]);
  out.delayNowSec = num(s.delayNow);
  return out;
}

/**
 * Which method lists each way in uses, and what each list tries:
 * { ways: [{ way, signIn: { list, methods }, enable: { list, methods } }],
 *   commands: [{ action, level, way, list, methods }] }.
 */
async function readSignInMethods(session) {
  const lists = new Map();
  for (const r of await walkColumns(session, METHOD_LISTS, [2, 3, 4, 5, 6, 7, 8])) {
    const name = nameOf(r.index);
    if (name != null) lists.set(name, methodsOf(r.cols, 2, 8));
  }
  const level1 = await walkColumns(session, LINES, [4]);
  const keys = level1.map((r) => r.key).filter((k) => LINE_WAY[k]);
  // Column 18 by GET, row by row: never a walk, which would run on into
  // column 19, the line password.
  const level15 = new Map((await getRows(session, LINES, [18], keys)).map((r) => [r.key, r.cols[18]]));
  const entry = (v) => {
    const list = v == null ? null : text(v);
    return list == null ? null : { list: list || null, methods: list ? (lists.get(list) || null) : null };
  };
  const ways = level1.filter((r) => LINE_WAY[r.key])
    .map((r) => ({ way: LINE_WAY[r.key], signIn: entry(r.cols[4]), enable: entry(level15.get(r.key)) }))
    .sort((a, b) => WAY_ORDER.indexOf(a.way) - WAY_ORDER.indexOf(b.way));

  const cmdLists = new Map();
  for (const r of await walkColumns(session, CMD_LISTS, [4, 5, 6, 7, 8, 9, 10])) {
    const [action, level] = r.index;
    const name = nameOf(r.index.slice(2));
    if (name != null) cmdLists.set(action + '.' + level + '.' + name, methodsOf(r.cols, 4, 10));
  }
  const commands = [];
  for (const r of await walkColumns(session, CMD_LINES, [6])) {
    const [action, level, type, ifx, service] = r.index;
    const way = LINE_WAY[type + '.' + ifx + '.' + service];
    if (!way || (action !== 1 && action !== 2)) continue;
    const list = text(r.cols[6]) || null;
    commands.push({ action: action === 1 ? 'authorization' : 'accounting', level, way, list, methods: list ? (cmdLists.get(action + '.' + level + '.' + list) || null) : null });
  }
  return { ways, commands };
}

/** Set one sign-in setting (a key of SIGNIN) to `value`, 0 to turn it off. */
async function setSignInSetting(session, key, value) {
  const spec = SIGNIN[key];
  if (!spec) throw new Error('setting must be one of ' + Object.keys(SIGNIN).join(', ') + '.');
  const [oid, type, lo, hi, refused] = spec;
  if (refused) throw new Error(SIGNIN_WORDS[key] + ' is shown only: the switch refuses every value the app tried.');
  const n = Number(value);
  if (!Number.isInteger(n) || (n !== 0 && (n < lo || n > hi))) throw new Error(SIGNIN_WORDS[key] + ' is 0 (off) or ' + lo + ' to ' + hi + '.');
  const vb = (type === 'G' ? G : I)(oid, n);
  const r = await tryForms(session, [['one SET', [[vb]]]], async () => (await readSignInSettings(session))[key] === n);
  return Object.assign({ setting: key, value: n }, r);
}

// ---- HTTPS certificate ----

const CERT_FIELDS = { country: [3, 2, 2], state: [4, 1, 64], locality: [5, 1, 64], organization: [6, 1, 64], unit: [7, 1, 64], commonName: [8, 1, 64] };

const genVb = (c, v) => (typeof v === 'number' ? I(CERT_GEN + '.' + c + '.1', v) : OCT(CERT_GEN + '.' + c + '.1', Buffer.from(v, 'utf8')));
/** The subject fields of a certificate or signing request, checked. */
function subjectFields(o) {
  const out = [];
  for (const [k, [c, lo, hi]] of Object.entries(CERT_FIELDS)) {
    const v = String(o[k] == null ? '' : o[k]).trim();
    if (!v) continue;
    if (v.length < lo || v.length > hi) throw new Error(k === 'country' ? 'The country is two letters, such as US.' : 'Each name field is at most 64 characters.');
    out.push(genVb(c, k === 'country' ? v.toUpperCase() : v));
  }
  return out;
}

/**
 * Make a new self-signed certificate (and a new RSA key) in slot `id`.
 * opts: { id, commonName, organization?, unit?, locality?, state?, country?,
 * days, keyBits }. The certificate HTTPS uses is refused unless
 * opts.inUse is set, since HTTPS sessions switch to it at once. The
 * read-back decides: the slot's serial number must change.
 */
async function generateCertificate(session, opts) {
  const o = opts || {};
  const id = wholeIn(o.id, 1, 2, 'The certificate');
  const days = wholeIn(o.days, 30, 3650, 'Days valid');
  const keyBits = Number(o.keyBits);
  if (![2048, 3072].includes(keyBits)) throw new Error('The key must be 2048 or 3072 bits.');
  if (!o.commonName || !String(o.commonName).trim()) throw new Error('Enter a common name: the switch’s address or host name.');
  const s = await getScalars(session, { httpsCert: SCALARS.httpsCert });
  if (Number(s.httpsCert) === id && !o.inUse) throw new Error('Certificate ' + id + ' is the one HTTPS uses. Confirm to replace it.');
  const before = (await readCertificates(session)).find((c) => c.id === id);
  const fields = [genVb(2, id), genVb(9, days), genVb(10, keyBits)].concat(subjectFields(o));
  const action = genVb(12, 1);
  const r = await tryForms(session, [
    ['one PDU', [fields.concat([action])]],
    ['fields, then the action', [fields, [action]]]
  ], async () => {
    const now = (await readCertificates(session)).find((c) => c.id === id);
    return !!now && (!before || now.serial !== before.serial);
  });
  const now = (await readCertificates(session)).find((c) => c.id === id) || null;
  return Object.assign({ id, certificate: now }, r);
}

// ---- SSH server algorithms (v2.28) ----

/** The SSH server settings from the scalars readAccess reads. */
function sshServerOf(s) {
  const algorithms = {};
  for (const kind of Object.keys(SSH_ALGORITHMS)) algorithms[kind] = algorithmList(kind, s[SSH_ALGORITHMS[kind].scalar]);
  return {
    on: enabled(s.sshOn), port: num(s.sshPort), passwordAuth: enabled(s.sshPassword), logging: enabled(s.sshLogging),
    defaultKeys: s.sshDefaultKeys == null ? null : (SSH_KEY_ALGORITHM[num(s.sshDefaultKeys)] || String(s.sshDefaultKeys)),
    algorithms, old: SSH_OLD
  };
}

/**
 * Which algorithms of one kind (mac, enc, kex, hostkey) the switch's SSH
 * server offers, in this order. At least one; each once; and at least one
 * the app's own terminal speaks (ssh-algorithms.js), so the app can still
 * open the switch's command line. The read-back decides.
 */
async function setSshAlgorithms(session, kind, list) {
  const def = SSH_ALGORITHMS[kind];
  if (!def) throw new Error('kind must be one of ' + Object.keys(SSH_ALGORITHMS).join(', ') + '.');
  if (!Array.isArray(list) || !list.length) throw new Error('Keep at least one algorithm of each kind.');
  const codes = list.map((n) => {
    const c = Object.keys(def.names).find((k) => def.names[k] === n);
    if (!c) throw new Error('Unknown SSH algorithm: ' + n + '.');
    return Number(c);
  });
  if (new Set(codes).size !== codes.length) throw new Error('Each algorithm can be listed once.');
  const appSpeaks = APP_SSH_ALGORITHMS[def.app];
  if (!list.some((n) => appSpeaks.includes(n))) throw new Error('Keep at least one the app can use too: ' + Object.values(def.names).filter((n) => appSpeaks.includes(n)).join(', ') + '.');
  const oid = SCALARS[def.scalar];
  const want = Buffer.from(codes);
  const r = await tryForms(session, [['one SET', [[OCT(oid, want)]]]], async () => {
    const s = await getScalars(session, { v: oid });
    return Buffer.isBuffer(s.v) && s.v.equals(want);
  });
  return Object.assign({ kind, algorithms: list }, r);
}

// ---- The SSH server's RSA host key (v2.29) ----

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let hostKeyWait = { everyMs: 2000, forMs: 60000 };
/** Tests shorten the wait for a new key to show. */
function setHostKeyWait(w) { hostKeyWait = Object.assign({ everyMs: 2000, forMs: 60000 }, w || {}); }

/**
 * Give the switch's SSH server a new RSA host key ('new',
 * rlSshServerRegenerateHostKey = rsa), or go back to the key the switch made
 * itself ('default', rlSshServerDeleteSelfKey = rsa). The old key cannot be
 * brought back, so this is one SET, never retried and never undone.
 *
 * Before: SSH must be on, and the key the switch presents must be the one the
 * app trusts (known-hosts.js), so the app never trusts a key it did not see
 * change. After: the app reads the presented key without signing in
 * (ssh-hostkey.js) until it differs, then trusts the new one, so the app's
 * terminal keeps working. Nothing is saved to startup.
 */
async function replaceSshHostKey(session, opts) {
  const o = opts || {};
  const action = o.action;
  if (action !== 'new' && action !== 'default') throw new Error('action must be new or default.');
  const host = String(o.host || '').trim();
  if (!host) throw new Error('Enter the switch address.');
  const s = await getScalars(session, { on: SCALARS.sshOn, port: SCALARS.sshPort, defaults: SCALARS.sshDefaultKeys });
  if (!enabled(s.on)) throw new Error('Turn SSH on first: the app checks the new key over SSH.');
  const port = num(s.port) || 22;
  const flag = num(s.defaults);
  if (action === 'default' && RSA_IS_DEFAULT.includes(flag)) throw new Error('Nothing to change: the RSA host key is already the switch\'s own.');

  const before = await sshHostKey.presentedFingerprint(host, port);
  const stored = knownHosts.remembered(host, port);
  if (stored && stored !== before) {
    throw new Error('The switch already presents a different key from the one the app trusts (' + before + ', trusted ' + stored + '). Review it first.');
  }

  await setVarbinds(session, [I(action === 'new' ? SSH_REGENERATE : SSH_DELETE_SELF, 1)]);

  let after = before;
  const until = Date.now() + hostKeyWait.forMs;
  while (after === before && Date.now() < until) {
    await sleep(hostKeyWait.everyMs);
    after = await sshHostKey.presentedFingerprint(host, port).catch(() => before);
  }
  if (after === before) throw new Error('The switch took the change but still presented the old key after ' + Math.round(hostKeyWait.forMs / 1000) + ' seconds.');
  knownHosts.trust(host, port, after);
  const flagAfter = num((await getScalars(session, { d: SCALARS.sshDefaultKeys }).catch(() => ({}))).d);
  return {
    action, before, after, trusted: true,
    defaultKeys: flagAfter == null ? null : (SSH_KEY_ALGORITHM[flagAfter] || String(flagAfter))
  };
}

// ---- Installing a certificate signed by a CA (v2.27) ----

/**
 * The PEM text of one slot's signing request (type 'request') or
 * certificate (type 'certificate'), joined from its fragments (numbered from
 * 0, 160 characters each, as .253 keeps them). null when there is none.
 */
async function readCertificatePem(session, id, type) {
  const t = { request: 1, certificate: 2 }[type];
  if (!t) throw new Error('type must be request or certificate.');
  const n = wholeIn(id, 1, 2, 'The certificate');
  // One fragment a GET: .253 answered tooBig to eight in one (4 Dec 2026).
  const parts = [];
  for (let f = 0; f < 40; f++) {
    const [vb] = await getChunk(session, [CERT_EXPORT_TEXT + '.' + n + '.' + t + '.' + f]);
    if (!vb || snmp.isVarbindError(vb) || vb.value == null) break;
    parts.push(Buffer.isBuffer(vb.value) ? vb.value.toString('latin1') : String(vb.value));
  }
  return parts.length ? parts.join('') : null;
}

/**
 * One certificate from pasted text: the first BEGIN CERTIFICATE block,
 * rewrapped at 64 characters with LF line ends, as the switch writes its own.
 */
function certificatePem(textIn) {
  const m = /-----BEGIN CERTIFICATE-----([A-Za-z0-9+/=\s]+?)-----END CERTIFICATE-----/.exec(String(textIn || ''));
  if (!m) throw new Error('Paste the certificate in PEM form: the text from -----BEGIN CERTIFICATE----- to -----END CERTIFICATE-----.');
  const b64 = m[1].replace(/\s+/g, '');
  const pem = '-----BEGIN CERTIFICATE-----\n' + b64.match(/.{1,64}/g).join('\n') + '\n-----END CERTIFICATE-----\n';
  let x509;
  try { x509 = new crypto.X509Certificate(pem); } catch (e) { throw new Error('That is not a certificate the app can read (' + e.message + ').'); }
  return { pem, x509 };
}
const spki = (x509) => x509.publicKey.export({ type: 'spki', format: 'der' });
const samePem = (a, b) => !!a && !!b && a.replace(/\s+/g, '') === b.replace(/\s+/g, '');

/**
 * Ask the switch for a signing request (CSR) for the key in slot `id`, to
 * have a CA sign: { id, commonName, organization?, unit?, locality?, state?,
 * country? }. The key and the certificate in the slot stay as they are.
 * Returns the request's PEM text, which is public.
 */
async function makeCertificateRequest(session, opts) {
  const o = opts || {};
  const id = wholeIn(o.id, 1, 2, 'The certificate');
  if (!o.commonName || !String(o.commonName).trim()) throw new Error('Enter a common name: the switch’s address or host name.');
  const fields = [genVb(2, id)].concat(subjectFields(o));
  const action = genVb(12, 4);
  const before = await readCertificatePem(session, id, 'request');
  const r = await tryForms(session, [
    ['one PDU', [fields.concat([action])]],
    ['fields, then the action', [fields, [action]]]
  ], async () => {
    const now = await readCertificatePem(session, id, 'request');
    return !!now && now !== before;
  });
  return Object.assign({ id, request: await readCertificatePem(session, id, 'request') }, r);
}

/** The import table's x509 rows for one slot, by fragment number. */
async function importRows(session, id) {
  const rows = await walkColumns(session, CERT_IMPORT, [5]).catch(() => []);
  return rows.filter((r) => r.index[0] === id && r.index[1] === 1).map((r) => r.index[2]);
}
async function clearImportRows(session, id) {
  const frags = await importRows(session, id);
  if (frags.length) await setVarbinds(session, frags.map((f) => I(CERT_IMPORT + '.5.' + id + '.1.' + f, 6)));
}

/**
 * Install a certificate a CA signed into slot `id`: the PEM goes into the
 * import table in 160-character fragments (createAndGo, from 0, one SET
 * each), then SaveFormat x509 and the slot's save object copy it in. It must be for the key the
 * slot holds (made from its signing request): one for another key is
 * refused before anything is sent. The certificate HTTPS uses is replaced
 * only when opts.inUse is set. The read-back decides: the slot's
 * certificate must read back as the PEM sent.
 */
async function importCertificate(session, opts) {
  const o = opts || {};
  const id = wholeIn(o.id, 1, 2, 'The certificate');
  const { pem, x509 } = certificatePem(o.certificate);
  const s = await getScalars(session, { httpsCert: SCALARS.httpsCert });
  if (Number(s.httpsCert) === id && !o.inUse) throw new Error('Certificate ' + id + ' is the one HTTPS uses. Confirm to replace it.');
  const current = await readCertificatePem(session, id, 'certificate');
  if (current) {
    let have = null;
    try { have = spki(new crypto.X509Certificate(current)); } catch (e) { /* unreadable: let the switch decide */ }
    if (have && !have.equals(spki(x509))) {
      throw new Error('This certificate is for a different key than certificate ' + id + ' holds. Make the signing request on certificate ' + id + ' and have that signed.');
    }
  }
  if (samePem(current, pem)) throw new Error('Certificate ' + id + ' is already this one. Nothing to change.');
  await clearImportRows(session, id);
  const chunks = pem.match(new RegExp('[\\s\\S]{1,' + CERT_FRAGMENT + '}', 'g'));
  const rows = chunks.map((t, f) => [OCT(CERT_IMPORT + '.4.' + id + '.1.' + f, Buffer.from(t, 'latin1')), I(CERT_IMPORT + '.5.' + id + '.1.' + f, 4)]);
  // A fragment per SET: all of them in one PDU answered tooBig on .253.
  // Save2 for slot 2 is proven; Save for slot 1 follows the same pattern
  // (Save read 1 and Save2 read 2), and each slot tries the other after.
  const own = id === 2 ? CERT_SAVE2 : CERT_SAVE;
  const other = id === 2 ? CERT_SAVE : CERT_SAVE2;
  const r = await tryForms(session, [
    ['a fragment per SET, then format and ' + (id === 2 ? 'Save2' : 'Save'), rows.concat([[I(CERT_SAVE_FORMAT, 1)], [I(own, id)]])],
    ['a fragment per SET, then format and ' + (id === 2 ? 'Save' : 'Save2'), rows.concat([[I(CERT_SAVE_FORMAT, 1)], [I(other, id)]])]
  ], async () => {
    for (let i = 0; i < 5; i++) {
      if (samePem(await readCertificatePem(session, id, 'certificate'), pem)) return true;
      await new Promise((res) => setTimeout(res, i ? 1000 : 0));
    }
    return false;
  }, () => clearImportRows(session, id));
  const now = (await readCertificates(session)).find((c) => c.id === id) || null;
  return Object.assign({ id, certificate: now }, r);
}

module.exports = {
  readAccess, readBanners, readLockout, readSignInSettings, readSignInMethods, setSignInSetting, readCertificates, readSshKeys, addSshKey, deleteSshKey, setSshKeyOption, parsePublicKey, setBannerText, setBannerShown, setLockout, endBlock, generateCertificate, setSshAlgorithms, SSH_ALGORITHMS, replaceSshHostKey, setHostKeyWait, SSH_REGENERATE, SSH_DELETE_SELF, makeCertificateRequest, importCertificate, readCertificatePem, certificatePem,
  bannerSections, certTime, certName, BANNER_TEXT, BANNER_SHOW, BANNER_CLEAR, QUIET, QUIET_END, CERTS, CERT_GEN, CERT_EXPORT_TEXT, CERT_IMPORT, CERT_SAVE, CERT_SAVE2, CERT_SAVE_FORMAT, SSH_KEYS, SSH_PRINTS, SCALARS, BANNERS, WAYS, SIGNIN, LINES, METHOD_LISTS, CMD_LISTS, CMD_LINES, DELAY_NOW
};
