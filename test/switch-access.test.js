'use strict';

// Sign-in and access (switch-access.js) against a fake SNMP session, seeded
// with what .253 (C1300-24MGP-4X, 4.1.9.92) answered on 3 Dec 2026: no
// banner text, every banner shown on SSH, Telnet and the console; the
// lockout off (window, failures and block all 0, enable false), the access
// list during a block 'console-only'; two self-signed RSA 2048 certificates,
// HTTPS on port 443 with certificate 1.
// The host-key tests trust keys: keep them out of the app's known-hosts.json.
process.env.SBS_KNOWN_HOSTS_FILE = require('path').join(require('os').tmpdir(), 'sbs-access-test-known-hosts-' + process.pid + '.json');
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const access = require('../switch-access');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const str = (t) => [T.OctetString, Buffer.from(t, 'latin1')];
const hexb = (h) => [T.OctetString, Buffer.from(h, 'hex')];

function sample() {
  const v = {};
  for (const type of [1, 2, 3]) for (const way of [1, 2, 3]) v[access.BANNER_SHOW + '.' + way + '.' + type] = int(1);
  v[access.BANNER_CLEAR] = int(1);
  const Q = access.QUIET;
  v[Q + '.1.1'] = int(1);
  for (const c of [2, 3, 4, 5, 6]) v[Q + '.' + c + '.1'] = int(0);
  v[Q + '.7.1'] = int(2);
  const S = access.SCALARS;
  v[S.quietAcl] = str('console-only');
  v[S.quietMode] = int(2);
  v[S.quietRemain] = int(0);
  v[S.httpsPort] = int(443);
  v[S.https] = int(1);
  v[S.httpsCert] = int(1);
  const C = access.CERTS;
  const cert = (id, serial, from, to, fp) => {
    const name = 'C=  , ST= , L= , CN=192.0.2.253, O= , OU= ';
    v[C + '.6.' + id + '.0'] = hexb(serial);
    v[C + '.7.' + id + '.0'] = str(name);
    v[C + '.8.' + id + '.0'] = str(name);
    v[C + '.9.' + id + '.0'] = str(from);
    v[C + '.10.' + id + '.0'] = str(to);
    v[C + '.11.' + id + '.0'] = int(1);
    v[C + '.12.' + id + '.0'] = int(0);
    v[C + '.13.' + id + '.0'] = str('sha256WithRSAEncryption');
    v[C + '.15.' + id + '.0'] = str('SHA1');
    v[C + '.16.' + id + '.0'] = hexb(fp);
    v[C + '.17.' + id + '.0'] = int(2048);
  };
  cert(1, '50ab749ebcc1a8cf95fc8649bbefa636', '23102162170037', '22102164170037', '8984fb020f664c7021cae0aa5f00c22d33029083');
  cert(2, '4dabc21f8d456b16a2ba15986b8959b6', '23102162170041', '22102164170041', '2c521487a488beaf41210543a2f308e627415ea7');
  return v;
}

// The switch as an agent: clearing a banner removes its sections, and
// asking for a certificate makes a new serial in that slot.
function agent(v) {
  return {
    afterSet(vbs, values) {
      for (const vb of vbs) {
        if (vb.oid === access.BANNER_CLEAR) {
          for (const k of Object.keys(values)) if (k.startsWith(access.BANNER_TEXT + '.3.' + vb.value + '.')) delete values[k];
        }
        if (vb.oid === access.CERT_GEN + '.12.1') {
          const id = Number((values[access.CERT_GEN + '.2.1'] || [0, 1])[1]);
          values[access.CERTS + '.6.' + id + '.0'] = hexb('0123456789abcdef');
          values[access.CERTS + '.9.' + id + '.0'] = str('03122026200000');
        }
      }
    }
  };
}

test('readAccess reads banners, lockout and certificates as .253 answered them', async () => {
  const r = await access.readAccess(fakeSession(sample()));
  assert.deepEqual(r.banners.login, { text: '', ssh: true, telnet: true, console: true });
  assert.deepEqual(r.lockout, { on: false, attempts: 0, withinSec: 0, blockSec: 0, windowLeftSec: 0, failuresNow: 0,
    blocking: false, blockLeftSec: 0, accessList: 'console-only' });
  assert.deepEqual(r.https, { on: true, port: 443, certificate: 1 });
  assert.equal(r.certificates.length, 2);
  const c = r.certificates[0];
  assert.equal(c.id, 1);
  assert.deepEqual(c.subject, { CN: '192.0.2.253' });
  assert.equal(c.selfSigned, true);
  assert.equal(c.validFrom, '2162-10-23 17:00:37');
  assert.equal(c.validTo, '2164-10-22 17:00:37');
  assert.equal(c.keyBits, 2048);
  assert.match(c.fingerprint, /^SHA1 89:84:fb/);
});

test('readAccess never reads the generation row, which holds the key passphrase', async () => {
  const s = fakeSession(sample());
  await access.readAccess(s);
  assert.ok(!s.asked.some((o) => o.replace(/^(next|bulk):/, '').startsWith(access.CERT_GEN)), 'asked for ' + s.asked.find((o) => o.includes(access.CERT_GEN)));
});

test('a banner is cleared, then written in 160-octet sections in one PDU', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  const text = 'Authorised use only.\n' + 'x'.repeat(200);
  const r = await access.setBannerText(s, 'login', text);
  assert.equal(r.via, 'one PDU');
  assert.deepEqual(s.sets[0], [{ oid: access.BANNER_CLEAR, type: T.Integer, value: 2 }]);
  assert.deepEqual(s.sets[1].map((x) => x.oid), [access.BANNER_TEXT + '.3.2.1', access.BANNER_TEXT + '.3.2.2']);
  assert.equal(s.sets[1][0].value.length, 160);
  assert.equal(s.sets[1][0].value.slice(0, 22), 'Authorised use only.\r\n');
  const back = await access.readBanners(s);
  assert.equal(back.login.text.replace(/\r\n/g, '\n'), text);
});

test('a banner the switch takes only one section a SET at a time is written that way', async () => {
  const v = sample();
  const s = fakeSession(v, Object.assign(agent(v), { refuse: (vbs) => (vbs.length > 1 ? 'wrongLength' : null) }));
  const r = await access.setBannerText(s, 'motd', 'y'.repeat(300));
  assert.equal(r.via, 'a section per SET');
  assert.equal(r.refused.length, 1);
  assert.equal((await access.readBanners(s)).motd.text.length, 300);
});

test('an empty banner only clears it; a long one is refused before any SET', async () => {
  const v = sample();
  v[access.BANNER_TEXT + '.3.3.1'] = str('old');
  const s = fakeSession(v, agent(v));
  const r = await access.setBannerText(s, 'exec', '');
  assert.equal(r.via, 'clear');
  assert.equal((await access.readBanners(s)).exec.text, '');
  await assert.rejects(access.setBannerText(s, 'exec', 'z'.repeat(2001)), /at most 2000/);
  await assert.rejects(access.setBannerText(s, 'nope', 'x'), /banner must be one of/);
  assert.equal(s.sets.length, 1);
});

test('a banner is shown or hidden on one way in', async () => {
  const s = fakeSession(sample());
  await access.setBannerShown(s, 'login', 'telnet', false);
  assert.deepEqual(s.sets[0], [{ oid: access.BANNER_SHOW + '.2.2', type: T.Integer, value: 2 }]);
  assert.equal((await access.readBanners(s)).login.telnet, false);
});

test('the lockout is turned on in one PDU and read back, then off', async () => {
  const s = fakeSession(sample());
  const r = await access.setLockout(s, { on: true, attempts: 5, withinSec: 60, blockSec: 300 });
  assert.equal(r.via, 'one PDU');
  const Q = access.QUIET;
  assert.deepEqual(s.sets[0].map((x) => [x.oid, x.value]), [[Q + '.2.1', 60], [Q + '.3.1', 5], [Q + '.4.1', 300], [Q + '.7.1', 1]]);
  const lo = await access.readLockout(s, {});
  assert.equal(lo.on, true);
  const off = await access.setLockout(s, { on: false });
  assert.equal(off.via, 'all off in one PDU');
  assert.equal((await access.readLockout(s, {})).on, false);
});

test('lockout values out of range are refused before any SET', async () => {
  const s = fakeSession(sample());
  await assert.rejects(access.setLockout(s, { on: true, attempts: 0, withinSec: 60, blockSec: 300 }), /Failed sign-ins is 1 to 100/);
  await assert.rejects(access.setLockout(s, { on: true, attempts: 3, withinSec: 4000, blockSec: 300 }), /The window is 1 to 3600/);
  assert.equal(s.sets.length, 0);
});

test('a new certificate goes in the spare slot, and the read-back sees a new serial', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  const r = await access.generateCertificate(s, { id: 2, commonName: 'sw253.lab', organization: 'Lab', country: 'us', days: 730, keyBits: 2048 });
  assert.equal(r.via, 'one PDU');
  const G = access.CERT_GEN;
  const set = Object.fromEntries(s.sets[0].map((x) => [x.oid, x.value]));
  assert.equal(set[G + '.2.1'], 2);
  assert.equal(set[G + '.9.1'], 730);
  assert.equal(set[G + '.10.1'], 2048);
  assert.equal(set[G + '.8.1'], 'sw253.lab');
  assert.equal(set[G + '.3.1'], 'US');
  assert.equal(s.sets[0][s.sets[0].length - 1].oid, G + '.12.1');
  assert.ok(!(G + '.11.1' in set), 'the passphrase is never set');
  assert.equal(r.certificate.serial, '01:23:45:67:89:ab:cd:ef');
});

test('the certificate HTTPS uses is replaced only when confirmed', async () => {
  const v = sample();
  const s = fakeSession(v, agent(v));
  await assert.rejects(access.generateCertificate(s, { id: 1, commonName: 'x', days: 730, keyBits: 2048 }), /is the one HTTPS uses/);
  assert.equal(s.sets.length, 0);
  const r = await access.generateCertificate(s, { id: 1, commonName: 'x', days: 730, keyBits: 2048, inUse: true });
  assert.equal(r.id, 1);
});

test('a certificate whose serial does not change is not taken as made', async () => {
  const s = fakeSession(sample());
  await assert.rejects(access.generateCertificate(s, { id: 2, commonName: 'x', days: 730, keyBits: 2048 }), /refused every form/);
});

// ---- SSH keys ----
// The fake switch acts as .253 did on 3 Dec 2026: fragment rows made with
// createAndGo, numbered from 0, and a fingerprint row once the joined
// fragments are the key line.

const crypto = require('node:crypto');
/** An OpenSSH "ssh-rsa AAAA..." line for a fresh 2048-bit key. */
function rsaPublicLine() {
  const { publicKey } = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 });
  const jwk = publicKey.export({ format: 'jwk' });
  const mp = (b64u) => { let b = Buffer.from(b64u, 'base64url'); if (b[0] & 0x80) b = Buffer.concat([Buffer.from([0]), b]); return b; };
  const part = (b) => { const l = Buffer.alloc(4); l.writeUInt32BE(b.length); return Buffer.concat([l, b]); };
  const blob = Buffer.concat([part(Buffer.from('ssh-rsa')), part(mp(jwk.e)), part(mp(jwk.n))]);
  return 'ssh-rsa ' + blob.toString('base64') + ' joe@pc';
}
const userIx = (u) => [u.length].concat(Array.from(Buffer.from(u))).join('.');

// A switch that parses the key once its fragments join into `wants(text)`.
function keySwitch(v, wants) {
  return (vbs, vals) => {
    for (const vb of vbs) {
      if (!vb.oid.startsWith(access.SSH_KEYS + '.4.')) continue;
      const ix = vb.oid.slice(access.SSH_KEYS.length + 3);
      if (vb.value === 6) { delete vals[access.SSH_KEYS + '.3.' + ix]; delete vals[vb.oid]; } else vals[vb.oid] = int(1);
    }
    // Rebuild the fingerprints from the fragments left.
    for (const k of Object.keys(vals)) if (k.startsWith(access.SSH_PRINTS + '.')) delete vals[k];
    const users = {};
    for (const k of Object.keys(vals)) {
      if (!k.startsWith(access.SSH_KEYS + '.3.')) continue;
      const a = k.slice(access.SSH_KEYS.length + 3).split('.').map(Number);
      const name = Buffer.from(a.slice(1, 1 + a[0])).toString();
      (users[name] = users[name] || []).push([a[1 + a[0]], vals[k][1].toString()]);
    }
    for (const [name, list] of Object.entries(users)) {
      const t = list.sort((x, y) => x[0] - y[0]).map((x) => x[1]).join('');
      if (!wants(t)) continue;
      vals[access.SSH_PRINTS + '.2.' + userIx(name) + '.0'] = int(1);
      vals[access.SSH_PRINTS + '.4.' + userIx(name) + '.0'] = str('aa:bb:cc');
      vals[access.SSH_PRINTS + '.2.' + userIx(name) + '.1'] = int(1);
      vals[access.SSH_PRINTS + '.4.' + userIx(name) + '.1'] = str('xabab-cdcd');
    }
  };
}

test('a public key is checked before anything is sent', () => {
  assert.throws(() => access.parsePublicKey('-----BEGIN OPENSSH PRIVATE KEY-----'), /private key/);
  assert.throws(() => access.parsePublicKey('hello'), /Paste the public key/);
  // Labelled RSA, but the blob says otherwise.
  assert.throws(() => access.parsePublicKey('ssh-rsa ' + Buffer.from('\0\0\0\x0bssh-ed25519xxxx').toString('base64')), /cut off/);
  const line = rsaPublicLine();
  assert.equal(access.parsePublicKey('  ' + line + '\n').type, 'ssh-rsa');
});

test('a key goes in 160-character fragments, made with createAndGo in one PDU, and the fingerprint decides', async () => {
  const v = sample();
  const line = rsaPublicLine();
  const want = line.split(' ').slice(0, 2).join(' ');
  const s = fakeSession(v, { afterSet: keySwitch(v, (t) => t === want) });
  const r = await access.addSshKey(s, 'joe', line);
  assert.equal(r.via, 'one PDU');
  assert.equal(s.sets.length, 1);
  const pdu = s.sets[0];
  assert.equal(pdu.length, 2 * Math.ceil(want.length / 160));
  assert.equal(pdu[0].oid, access.SSH_KEYS + '.3.3.106.111.101.0');
  assert.equal(pdu[0].value, want.slice(0, 160));
  assert.deepEqual(pdu[1], { oid: access.SSH_KEYS + '.4.3.106.111.101.0', type: T.Integer, value: 4 });
  assert.deepEqual(r.key, { user: 'joe', algorithm: 'RSA', fingerprint: 'aa:bb:cc', bubble: 'xabab-cdcd', fragments: pdu.length / 2, type: 'ssh-rsa' });
  const read = await access.readAccess(s);
  assert.deepEqual(read.ssh.keys.map((k) => k.user), ['joe']);
});

test('when one PDU is refused, the fragments go one SET each, after the first try is undone', async () => {
  const v = sample();
  const line = rsaPublicLine();
  const want = line.split(' ').slice(0, 2).join(' ');
  const s = fakeSession(v, { afterSet: keySwitch(v, (t) => t === want), refuse: (vbs) => (vbs.length > 2 ? 'GeneralError' : null) });
  const r = await access.addSshKey(s, 'joe', line);
  assert.equal(r.via, 'a fragment per SET');
  assert.equal(r.refused.length, 1);
  const frags = Object.keys(v).filter((k) => k.startsWith(access.SSH_KEYS + '.3.')).sort((a, b) => Number(a.split('.').pop()) - Number(b.split('.').pop()));
  assert.equal(frags.map((k) => v[k][1].toString()).join(''), want);
});

test('an ECDSA key is refused before anything is sent: it crashed .253', async () => {
  const s = fakeSession(sample());
  const j = crypto.generateKeyPairSync('ec', { namedCurve: 'P-256' }).publicKey.export({ format: 'jwk' });
  const part = (b) => { const l = Buffer.alloc(4); l.writeUInt32BE(b.length); return Buffer.concat([l, b]); };
  const blob = Buffer.concat([part(Buffer.from('ecdsa-sha2-nistp256')), part(Buffer.from('nistp256')), part(Buffer.concat([Buffer.from([4]), Buffer.from(j.x, 'base64url'), Buffer.from(j.y, 'base64url')]))]);
  await assert.rejects(access.addSshKey(s, 'joe', 'ecdsa-sha2-nistp256 ' + blob.toString('base64')), /ECDSA key crashed/);
  assert.equal(s.sets.length, 0);
});

test('a user who already has a key is refused; delete removes every fragment', async () => {
  const v = sample();
  const line = rsaPublicLine();
  const want = line.split(' ').slice(0, 2).join(' ');
  const s = fakeSession(v, { afterSet: keySwitch(v, (t) => t === want) });
  await access.addSshKey(s, 'joe', line);
  await assert.rejects(access.addSshKey(s, 'joe', line), /already has a key/);
  const sent = s.sets.length;
  const r = await access.deleteSshKey(s, 'joe');
  assert.equal(r.via, 'every fragment in one PDU');
  assert.ok(s.sets[sent].every((vb) => vb.value === 6));
  assert.deepEqual((await access.readSshKeys(s)), []);
  await assert.rejects(access.deleteSshKey(s, 'joe'), /has no key/);
});

test('when the switch reads none of the forms, nothing is left behind', async () => {
  const v = sample();
  const s = fakeSession(v, { afterSet: keySwitch(v, () => false) });
  await assert.rejects(access.addSshKey(s, 'joe', rsaPublicLine()), /refused every form/);
  assert.deepEqual(Object.keys(v).filter((k) => k.startsWith(access.SSH_KEYS + '.')), []);
});

test('key sign-in and no password after a key are enable(1)/disable(2) and read back', async () => {
  const v = sample();
  v[access.SCALARS.sshKeyAuth] = int(2);
  const s = fakeSession(v);
  assert.deepEqual(await access.setSshKeyOption(s, 'keyAuth', true), { option: 'keyAuth', on: true });
  assert.deepEqual(s.sets[0], [{ oid: access.SCALARS.sshKeyAuth, type: T.Integer, value: 1 }]);
  await access.setSshKeyOption(s, 'keyAlone', false);
  assert.deepEqual(s.sets[1], [{ oid: access.SCALARS.sshKeyAlone, type: T.Integer, value: 2 }]);
  await assert.rejects(access.setSshKeyOption(s, 'other', true), /must be one of/);
  const r = await access.readAccess(s);
  assert.deepEqual([r.ssh.keyAuth, r.ssh.keyAlone], [true, false]);
});

test('the key list never reads the fingerprint algorithm: reading it for an ECDSA key crashed .253', async () => {
  const v = sample();
  const line = rsaPublicLine();
  const want = line.split(' ').slice(0, 2).join(' ');
  const s = fakeSession(v, { afterSet: keySwitch(v, (t) => t === want) });
  await access.addSshKey(s, 'joe', line);
  s.asked.length = 0;
  const keys = await access.readSshKeys(s);
  assert.equal(keys[0].algorithm, 'RSA');
  assert.ok(!s.asked.some((o) => String(o).replace(/^(bulk|next):/, '').startsWith(access.SSH_PRINTS + '.2')), 'asked for the algorithm column');
  await access.readAccess(s);
  assert.ok(!s.asked.some((o) => String(o).replace(/^(bulk|next):/, '').startsWith(access.SSH_PRINTS + '.2')));
});

test('reading the keys never makes the switch read the algorithm, not even past the end of a bulk walk', async () => {
  // A GETBULK asks the switch for the rows after the last one it is given,
  // and the algorithm column comes two columns after the key table's last
  // (.3.1.4, then the fingerprint table's user name .5.1.1, then .5.1.2): a
  // bulk walk of a one-key table ran on into it.
  const v = sample();
  const line = rsaPublicLine();
  const want = line.split(' ').slice(0, 2).join(' ');
  const s = fakeSession(v, { afterSet: keySwitch(v, (t) => t === want) });
  await access.addSshKey(s, 'joe', line);
  v[access.SSH_PRINTS + '.1.3.106.111.101.0'] = str('joe');
  v[access.SSH_PRINTS + '.1.3.106.111.101.1'] = str('joe');
  const algorithm = (o) => String(o).startsWith(access.SSH_PRINTS + '.2.');
  assert.deepEqual(s.answered.filter(algorithm), [], 'adding the key read the algorithm');
  const keys = await access.readSshKeys(s);
  assert.deepEqual(keys.map((k) => [k.user, k.algorithm, k.fingerprint]), [['joe', 'RSA', 'aa:bb:cc']]);
  await access.readAccess(s);
  await access.deleteSshKey(s, 'joe');
  assert.deepEqual(s.answered.filter(algorithm), [], 'a read ran on into the algorithm column');
});

// ---- Sign-in settings and methods (v2.23), from .253's recorded rows ----

function recorded253() {
  process.env.SNMP_MAX_RPS = '100000';
  const { recordedAgent } = require('../scripts/lib/snmp-recording');
  const fx = require('./fixtures/live/switch-253-agent.json');
  return recordedAgent(fx.varbinds).session({});
}

test('readSignInSettings reads the timeouts, password expiry and delay as .253 answered', async () => {
  assert.deepEqual(await access.readSignInSettings(recorded253()), {
    consoleIdleSec: 0, sshIdleSec: 600, telnetIdleSec: 600, webIdleSec: 600, webHttpsIdleSec: 600,
    webMaxSec: 0, webHttpsMaxSec: 0, passwordDays: 0, delaySec: 0, delayNowSec: 0
  });
});

test('readSignInMethods names each way in and what its lists try, as .253 answered', async () => {
  const m = await access.readSignInMethods(recorded253());
  assert.deepEqual(m.ways.map((w) => [w.way, w.signIn.list, w.signIn.methods.join('+'), w.enable.list, w.enable.methods.join('+')]), [
    ['console', 'login_c_default', 'local users', 'enable_c_default', 'enable password'],
    ['ssh', 'login_SSH', 'local users', 'enable_SSH', 'none'],
    ['telnet', 'login_n_default', 'local users', 'enable_n_default', 'enable password'],
    ['http', 'http', 'local users', 'http', 'local users'],
    ['https', 'https', 'local users', 'https', 'local users']]);
  assert.ok(m.commands.some((c) => c.action === 'accounting' && c.way === 'ssh' && c.methods.join() === 'TACACS+'));
  assert.ok(m.commands.filter((c) => c.action === 'authorization').every((c) => c.methods.join() === 'none'));
});

test('the sign-in methods never ask for the line password or its salt (columns 19 and 25)', async () => {
  const s = recorded253();
  const got = [], walked = [];
  for (const f of ['get', 'getNext', 'getBulk']) {
    const orig = s[f].bind(s);
    s[f] = (oids, ...rest) => {
      (f === 'get' ? got : walked).push(...oids);
      const cb = rest[rest.length - 1];
      rest[rest.length - 1] = (e, vbs) => { (vbs || []).flat().forEach((vb) => vb && got.push(vb.oid)); cb(e, vbs); };
      return orig(oids, ...rest);
    };
  }
  await access.readAccess(s);
  const L = access.LINES;
  const col = (o) => Number(o.slice(L.length + 1).split('.')[0]);
  const line = got.filter((o) => o.startsWith(L + '.'));
  assert.ok(line.some((o) => col(o) === 18), 'level 15 is asked for by GET');
  assert.deepEqual(line.filter((o) => col(o) === 19 || col(o) === 25), [], 'nothing asked for or answered from columns 19 or 25');
  assert.deepEqual(walked.filter((o) => o.startsWith(L)).map(col).filter((c) => c > 5), [], 'the line table is walked only from column 4');
});

test('a sign-in setting is one SET of its own type, read back', async () => {
  const S = access.SIGNIN;
  const v = {};
  for (const [, [oid, type]] of Object.entries(S)) v[oid] = [type === 'G' ? T.Gauge : T.Integer, 0];
  const s = fakeSession(v);
  const r = await access.setSignInSetting(s, 'sshIdleSec', 900);
  assert.equal(r.via, 'one SET');
  assert.deepEqual(s.sets[0], [{ oid: S.sshIdleSec[0], type: T.Gauge, value: 900 }]);
  await access.setSignInSetting(s, 'passwordDays', 90);
  assert.deepEqual(s.sets[1], [{ oid: S.passwordDays[0], type: T.Integer, value: 90 }]);
  assert.equal((await access.readSignInSettings(s)).passwordDays, 90);
  await access.setSignInSetting(s, 'sshIdleSec', 0);
  assert.equal((await access.readSignInSettings(s)).sshIdleSec, 0);
});

test('a sign-in setting out of range, or one that could lock you out, is refused before any SET', async () => {
  const s = fakeSession({});
  await assert.rejects(access.setSignInSetting(s, 'sshIdleSec', 30), /0 \(off\) or 60 to/);
  await assert.rejects(access.setSignInSetting(s, 'webMaxSec', 3600), /shown only: the switch refuses/);
  await assert.rejects(access.setSignInSetting(s, 'delaySec', 11), /0 \(off\) or 1 to 10/);
  await assert.rejects(access.setSignInSetting(s, 'passwordDays', 1.5), /Password expiry/);
  await assert.rejects(access.setSignInSetting(s, 'linePassword', 1), /setting must be/);
  assert.equal(s.sets.length, 0);
});

// ---- Installing a CA-signed certificate (v2.27) ----
// The fake switch keeps each slot's certificate and signing request in the
// export table as .253 does (PEM, LF, 160-character fragments from 0).
// Fixtures: self.pem (self-signed) and signed.pem (signed by a lab CA) share
// one key; other.pem has another key. No private key is kept.

const fs = require('node:fs');
const path = require('node:path');
const PEM = (n) => fs.readFileSync(path.join(__dirname, 'fixtures', 'certs', n), 'latin1');
const putPem = (values, id, type, text) => {
  const base = access.CERT_EXPORT_TEXT + '.' + id + '.' + type + '.';
  for (const k of Object.keys(values)) if (k.startsWith(base)) delete values[k];
  text.match(/[\s\S]{1,160}/g).forEach((t, f) => { values[base + f] = [T.OctetString, Buffer.from(t, 'latin1')]; });
};
function certSwitch(v, opts) {
  const o = opts || {};
  putPem(v, 2, 2, PEM('self.pem'));
  return {
    refuse: o.refuse || ((vbs) => (vbs.some((x) => x.oid === access.CERT_SAVE && Number(x.value) === 2) ? 'CommitFailed' : null)),
    afterSet(vbs, values) {
      for (const vb of vbs) {
        if (vb.oid === access.CERT_GEN + '.12.1' && Number(vb.value) === 4) {
          const id = Number(values[access.CERT_GEN + '.2.1'][1]);
          putPem(values, id, 1, PEM('sw.csr'));
        }
        // As .253 did: Save2 installs slot 2 (Save = 2 is refused above).
        if (vb.oid === access.CERT_SAVE2 && !o.ignoreSave) {
          const id = Number(vb.value);
          const pre = access.CERT_IMPORT + '.4.' + id + '.1.';
          const frags = Object.keys(values).filter((k) => k.startsWith(pre)).sort((a, b) => Number(a.slice(pre.length)) - Number(b.slice(pre.length)));
          putPem(values, id, 2, frags.map((k) => Buffer.from(values[k][1]).toString('latin1')).join(''));
          values[access.CERTS + '.6.' + id + '.0'] = hexb('fedcba9876543210');
        }
      }
    }
  };
}

test('a signing request is the generation action 4 on the slot, and its PEM is read back', async () => {
  const v = sample();
  const s = fakeSession(v, certSwitch(v));
  const r = await access.makeCertificateRequest(s, { id: 2, commonName: '192.0.2.253', organization: 'Lab' });
  assert.equal(r.via, 'one PDU');
  const last = s.sets[0][s.sets[0].length - 1];
  assert.deepEqual([last.oid, last.value], [access.CERT_GEN + '.12.1', 4]);
  assert.ok(!s.sets[0].some((x) => x.oid === access.CERT_GEN + '.10.1' || x.oid === access.CERT_GEN + '.11.1'), 'no key size, no passphrase');
  assert.equal(r.request, PEM('sw.csr'));
  assert.ok(!s.asked.some((o) => o.startsWith(access.CERT_EXPORT_TEXT + '.2.4.') || o.startsWith(access.CERT_EXPORT_TEXT + '.1.4.')), 'never the key rows');
});

test('a CA-signed certificate goes in as 160-character fragments, then save, and reads back', async () => {
  const v = sample();
  const s = fakeSession(v, certSwitch(v));
  const r = await access.importCertificate(s, { id: 2, certificate: 'pasted:\r\n' + PEM('signed.pem') + PEM('ca.pem') });
  assert.equal(r.via, 'a fragment per SET, then format and Save2');
  const want = PEM('signed.pem');
  const n = Math.ceil(want.length / 160);
  assert.equal(s.sets.length, n + 2);
  assert.deepEqual(s.sets[0].map((x) => x.oid), [access.CERT_IMPORT + '.4.2.1.0', access.CERT_IMPORT + '.5.2.1.0']);
  assert.equal(s.sets[0][0].value, want.slice(0, 160));
  assert.equal(s.sets[0][1].value, 4);
  assert.deepEqual(s.sets.slice(n).map((p) => p.map((x) => [x.oid, x.value])), [[[access.CERT_SAVE_FORMAT, 1]], [[access.CERT_SAVE2, 2]]]);
  assert.equal(await access.readCertificatePem(s, 2, 'certificate'), want);
  assert.equal(r.certificate.serial, 'fe:dc:ba:98:76:54:32:10');
});

test('a certificate for another key, junk, or the one HTTPS uses unconfirmed is refused before any SET', async () => {
  const v = sample();
  const s = fakeSession(v, certSwitch(v));
  await assert.rejects(access.importCertificate(s, { id: 2, certificate: PEM('other.pem') }), /different key/);
  await assert.rejects(access.importCertificate(s, { id: 2, certificate: 'hello' }), /PEM form/);
  await assert.rejects(access.importCertificate(s, { id: 2, certificate: '-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----' }), /not a certificate/);
  await assert.rejects(access.importCertificate(s, { id: 2, certificate: PEM('self.pem') }), /already this one/);
  await assert.rejects(access.importCertificate(s, { id: 1, certificate: PEM('signed.pem') }), /is the one HTTPS uses/);
  assert.equal(s.sets.length, 0);
});

test('an import the switch does not keep is cleaned out of the import table', async () => {
  const v = sample();
  const s = fakeSession(v, certSwitch(v, { ignoreSave: true }));
  await assert.rejects(access.importCertificate(s, { id: 2, certificate: PEM('signed.pem') }), /refused every form/);
  const left = Object.keys(v).filter((k) => k.startsWith(access.CERT_IMPORT + '.5.2.1.') && Number(v[k][1]) !== 6);
  assert.deepEqual(left, [], 'every fragment row it made is destroyed');
});

// ---- SSH server algorithms (v2.28), as .253 answered on 4 Dec 2026 ----

function sshSample() {
  const v = sample();
  const S = access.SCALARS;
  v[S.sshPort] = [T.Gauge32, 22];
  v[S.sshOn] = int(1);
  v[S.sshDefaultKeys] = int(99);
  v[S.sshPassword] = int(1);
  v[S.sshLogging] = int(2);
  v[S.sshMac] = hexb('020301');
  v[S.sshEnc] = hexb('010203040506');
  v[S.sshKex] = hexb('0102');
  v[S.sshHostkey] = hexb('04030201');
  return v;
}

test('readAccess names the SSH server algorithms in the switch’s order', async () => {
  const r = await access.readAccess(fakeSession(sshSample()));
  assert.deepEqual(r.ssh.server.algorithms, {
    mac: ['hmac-sha2-256', 'hmac-sha2-512', 'hmac-sha1'],
    enc: ['aes128-ctr', 'aes192-ctr', 'aes256-ctr', 'chacha20-poly1305@openssh.com', 'aes128-gcm@openssh.com', 'aes256-gcm@openssh.com'],
    kex: ['diffie-hellman-group16-sha512', 'diffie-hellman-group14-sha1'],
    hostkey: ['rsa-sha2-512', 'rsa-sha2-256', 'ssh-rsa', 'ssh-dss']
  });
  assert.equal(r.ssh.server.on, true);
  assert.equal(r.ssh.server.port, 22);
  assert.equal(r.ssh.server.defaultKeys, 'all');
  assert.equal(r.ssh.server.logging, false);
});

test('an SSH algorithm list is one SET of octets, and the read-back decides', async () => {
  const s = fakeSession(sshSample());
  const r = await access.setSshAlgorithms(s, 'kex', ['diffie-hellman-group16-sha512']);
  assert.equal(r.via, 'one SET');
  assert.deepEqual(s.sets[0].map((x) => x.oid), [access.SCALARS.sshKex]);
  assert.deepEqual(Array.from(s.sets[0][0].value, (c) => c.charCodeAt(0)), [1]);
  assert.deepEqual((await access.readAccess(s)).ssh.server.algorithms.kex, ['diffie-hellman-group16-sha512']);
  await access.setSshAlgorithms(s, 'hostkey', ['rsa-sha2-512', 'rsa-sha2-256']);
  assert.deepEqual((await access.readAccess(s)).ssh.server.algorithms.hostkey, ['rsa-sha2-512', 'rsa-sha2-256']);
});

test('an SSH algorithm list that is empty, unknown or repeated is refused before any SET, and the app speaks every one', async () => {
  const s = fakeSession(sshSample());
  await assert.rejects(access.setSshAlgorithms(s, 'kex', []), /at least one/);
  await assert.rejects(access.setSshAlgorithms(s, 'enc', ['aes128-cbc']), /Unknown SSH algorithm/);
  await assert.rejects(access.setSshAlgorithms(s, 'mac', ['hmac-sha1', 'hmac-sha1']), /listed once/);
  await assert.rejects(access.setSshAlgorithms(s, 'cipher', ['aes128-ctr']), /kind must be/);
  const { APP_SSH_ALGORITHMS } = require('../ssh-algorithms');
  for (const kind of Object.keys(access.SSH_ALGORITHMS)) {
    const app = APP_SSH_ALGORITHMS[access.SSH_ALGORITHMS[kind].app];
    for (const n of Object.values(access.SSH_ALGORITHMS[kind].names)) assert.ok(app.includes(n), 'the terminal speaks ' + n);
  }
  assert.equal(s.sets.length, 0);
});

// ---- The SSH server's RSA host key (v2.29) ----

const sshHostKey = require('../ssh-hostkey');
const knownHosts = require('../known-hosts');
const { EventEmitter } = require('node:events');

// A stand-in for the switch's SSH server: presents keys[current] to each
// connection, and replaceAfterSet makes the next key current after the SET.
function fakeSsh(keys) {
  const sw = { current: 0, connects: 0 };
  sshHostKey.setConnector(() => {
    const c = new EventEmitter();
    c.connect = (opts) => { sw.connects++; sw.lastOpts = opts; setImmediate(() => opts.hostVerifier(Buffer.from(keys[sw.current]))); };
    c.end = () => {};
    return c;
  });
  return sw;
}
const fp = (k) => knownHosts.fingerprint(Buffer.from(k));

test('a new SSH host key is one SET, the new key is read without signing in, and trusted', async () => {
  access.setHostKeyWait({ everyMs: 1, forMs: 200 });
  const ssh = fakeSsh(['old-key-a', 'new-key-a']);
  const v = sshSample();
  const s = fakeSession(v, { afterSet: () => { ssh.current = 1; v[access.SCALARS.sshDefaultKeys] = int(100); } });
  knownHosts.trust('10.0.0.5', 22, fp('old-key-a'));
  const r = await access.replaceSshHostKey(s, { action: 'new', host: '10.0.0.5' });
  assert.deepEqual(s.sets.map((p) => p.map((x) => [x.oid, x.value])), [[[access.SSH_REGENERATE, 1]]]);
  assert.equal(r.before, fp('old-key-a'));
  assert.equal(r.after, fp('new-key-a'));
  assert.equal(r.defaultKeys, 'none');
  assert.equal(knownHosts.remembered('10.0.0.5', 22), fp('new-key-a'));
  assert.equal(ssh.lastOpts.password, undefined, 'no password is sent');
  assert.equal(ssh.lastOpts.port, 22);
});

test('going back to the default key is rlSshServerDeleteSelfKey, and refused when RSA is already default', async () => {
  access.setHostKeyWait({ everyMs: 1, forMs: 200 });
  const ssh = fakeSsh(['made-key', 'default-key']);
  const v = sshSample();
  v[access.SCALARS.sshDefaultKeys] = int(100);
  const s = fakeSession(v, { afterSet: () => { ssh.current = 1; v[access.SCALARS.sshDefaultKeys] = int(99); } });
  knownHosts.trust('10.0.0.6', 22, fp('made-key'));
  const r = await access.replaceSshHostKey(s, { action: 'default', host: '10.0.0.6' });
  assert.deepEqual(s.sets.map((p) => p.map((x) => [x.oid, x.value])), [[[access.SSH_DELETE_SELF, 1]]]);
  assert.equal(r.defaultKeys, 'all');
  await assert.rejects(access.replaceSshHostKey(s, { action: 'default', host: '10.0.0.6' }), /already the switch's own/);
  assert.equal(s.sets.length, 1);
});

test('a host key change is refused before any SET when SSH is off or the key is not the trusted one', async () => {
  access.setHostKeyWait({ everyMs: 1, forMs: 50 });
  fakeSsh(['someone-else']);
  const off = sshSample();
  off[access.SCALARS.sshOn] = int(2);
  const s1 = fakeSession(off);
  await assert.rejects(access.replaceSshHostKey(s1, { action: 'new', host: '10.0.0.7' }), /Turn SSH on first/);
  const s2 = fakeSession(sshSample());
  knownHosts.trust('10.0.0.7', 22, fp('the-real-key'));
  await assert.rejects(access.replaceSshHostKey(s2, { action: 'new', host: '10.0.0.7' }), /different key from the one the app trusts/);
  await assert.rejects(access.replaceSshHostKey(s2, { action: 'rotate', host: '10.0.0.7' }), /action must be/);
  assert.equal(s1.sets.length + s2.sets.length, 0);
  assert.equal(knownHosts.remembered('10.0.0.7', 22), fp('the-real-key'));
});

test('a key that never changes is reported, and the old key stays trusted', async () => {
  access.setHostKeyWait({ everyMs: 1, forMs: 30 });
  fakeSsh(['stuck-key']);
  const s = fakeSession(sshSample());
  knownHosts.trust('10.0.0.8', 22, fp('stuck-key'));
  await assert.rejects(access.replaceSshHostKey(s, { action: 'new', host: '10.0.0.8' }), /still presented the old key/);
  assert.equal(s.sets.length, 1);
  assert.equal(knownHosts.remembered('10.0.0.8', 22), fp('stuck-key'));
  sshHostKey.setConnector(null);
});
