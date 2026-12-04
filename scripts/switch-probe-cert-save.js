'use strict';

/**
 * Probe for v2.27: which save step makes the switch take an imported
 * certificate? On .253 (4.1.9.92), 4 Dec 2026, the fragments went in (one
 * SET each) but rlSslCertificateSave (V.100.3.0) = 2, with SaveFormat 1,
 * answered commitFailed for the slot's own self-signed certificate.
 *
 * On the spare certificate 2 only (HTTPS must be on certificate 1). The
 * probe makes a throwaway CA in memory and signs a certificate for the key
 * certificate 2 already holds (its public key, read from its certificate;
 * the private key is never read). Then, for each way in turn, it writes the
 * fragments to the import table (id 2, x509, from 0, one SET each), sets the
 * save objects, waits, and reads certificate 2 back:
 *   1. CA-signed, SaveFormat 1 then Save = 2
 *   2. CA-signed, SaveFormat 1 then Save2 = 2
 *   3. CA-signed, Save2 = 2 alone
 *   4. CA-signed, SaveFormat 1 then Save = 1
 * It stops at the first that reads back. Then, if one worked, it installs
 * the certificate 2 held at the start the same way, to put it back.
 * The import rows it made are destroyed afterwards. Also printed: the save
 * objects before and after, and the length of the import row 1.1.0 the
 * switch already held (public certificate text; the start only).
 *
 *   SBS_COMM=<community> node scripts/switch-probe-cert-save.js <address> [results folder]
 *
 * Nothing is saved to startup. Certificate 1 and HTTPS are never written.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const crypto = require('node:crypto');
const snmp = require('net-snmp');
const { createKit } = require('./lib/switch-test-kit');
const access = require('../switch-access');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-cert-save.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'cert-save', host, community, outDir: args[1] || null });
const { say, check } = kit;
const ID = 2;
const V = '1.3.6.1.4.1.9.6.1.101';
const IMP = access.CERT_IMPORT;
const SAVE = access.CERT_SAVE, SAVE2 = V + '.100.9.0', FORMAT = access.CERT_SAVE_FORMAT;

// ---- a minimal DER writer, enough for one X.509 v3 certificate (no extensions) ----
const len = (n) => (n < 128 ? Buffer.from([n]) : (() => { const b = []; while (n) { b.unshift(n & 255); n >>= 8; } return Buffer.from([0x80 | b.length].concat(b)); })());
const tlv = (tag, body) => Buffer.concat([Buffer.from([tag]), len(body.length), body]);
const seq = (...x) => tlv(0x30, Buffer.concat(x));
const set = (...x) => tlv(0x31, Buffer.concat(x));
const oid = (s) => { const a = s.split('.').map(Number); const out = [40 * a[0] + a[1]];
  for (const v of a.slice(2)) { const b = [v & 127]; let n = v >> 7; while (n) { b.unshift((n & 127) | 128); n >>= 7; } out.push(...b); }
  return tlv(0x06, Buffer.from(out)); };
const intb = (b) => tlv(0x02, b[0] & 0x80 ? Buffer.concat([Buffer.from([0]), b]) : b);
const utf8 = (s) => tlv(0x0c, Buffer.from(s, 'utf8'));
const utc = (d) => tlv(0x17, Buffer.from(d.toISOString().replace(/[-:T]/g, '').slice(2, 14) + 'Z'));
const name = (cn) => seq(set(seq(oid('2.5.4.3'), utf8(cn))));
const SHA256_RSA = seq(oid('1.2.840.113549.1.1.11'), Buffer.from([5, 0]));

function caSigned(spkiDer, cn) {
  const ca = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 });
  const now = Date.now();
  const tbs = seq(tlv(0xa0, intb(Buffer.from([2]))), intb(crypto.randomBytes(12)), SHA256_RSA, name('SBS probe CA'),
    seq(utc(new Date(now - 86400000)), utc(new Date(now + 365 * 86400000))), name(cn), spkiDer);
  const sig = crypto.sign('sha256', tbs, ca.privateKey);
  const der = seq(tbs, SHA256_RSA, tlv(0x03, Buffer.concat([Buffer.from([0]), sig])));
  const pem = '-----BEGIN CERTIFICATE-----\n' + der.toString('base64').match(/.{1,64}/g).join('\n') + '\n-----END CERTIFICATE-----\n';
  const x = new crypto.X509Certificate(pem);
  if (!x.verify(ca.publicKey)) throw new Error('the probe CA certificate does not verify');
  return pem;
}

async function pem() {
  const s = kit.session();
  try { return await access.readCertificatePem(s, ID, 'certificate'); } finally { s.close(); }
}
function setVbs(vbs) {
  const s = kit.session();
  return new Promise((res) => s.set(vbs, (e, out) => {
    s.close();
    if (e) return res(e.message);
    const bad = (out || []).find((x) => snmp.isVarbindError(x));
    res(bad ? snmp.varbindError(bad) : null);
  }));
}
const I = (o, v) => ({ oid: o, type: snmp.ObjectType.Integer, value: v });
const T = (o, t) => ({ oid: o, type: snmp.ObjectType.OctetString, value: Buffer.from(t, 'latin1') });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const flat = (p) => p.replace(/\s+/g, '');

async function clearRows() {
  const rows = await kit.walk(IMP + '.5').catch(() => []);
  for (const r of rows) {
    const ix = r.oid.slice((IMP + '.5.').length).split('.').map(Number);
    if (ix[0] === ID && ix[1] === 1) await setVbs([I(r.oid, 6)]);
  }
}
async function writeRows(text) {
  await clearRows();
  const parts = text.match(/[\s\S]{1,160}/g);
  for (let f = 0; f < parts.length; f++) {
    const err = await setVbs([T(IMP + '.4.' + ID + '.1.' + f, parts[f]), I(IMP + '.5.' + ID + '.1.' + f, 4)]);
    if (err) return 'fragment ' + f + ': ' + err;
  }
  return null;
}
async function install(text, steps) {
  const e = await writeRows(text);
  if (e) return e;
  for (const vb of steps) { const err = await setVbs([vb]); if (err) return err; }
  for (let i = 0; i < 6; i++) { await sleep(1000); if (flat(await pem() || '') === flat(text)) return null; }
  return 'took the SETs, but certificate ' + ID + ' did not change';
}

async function main() {
  const httpsCert = await kit.num(access.SCALARS.httpsCert);
  if (httpsCert === ID) { say('HTTPS uses certificate ' + ID + '. Stopped before any write.'); return kit.finish(null, { ok: false, note: 'Nothing was written.' }); }
  const show = async () => say('save objects: Save ' + await kit.num(SAVE) + ', SaveFormat ' + await kit.num(FORMAT) + ', Save2 ' + await kit.num(SAVE2));
  await show();
  const old = await kit.text(IMP + '.4.1.1.0');
  say('import row 1.1.0: ' + (old == null ? 'none' : old.length + ' chars, starts "' + JSON.stringify(old.slice(0, 30)).slice(1, -1) + '"'));
  const start = await pem();
  check('certificate ' + ID + ' reads as PEM', !!start);
  if (!start) return kit.finish(null);
  const spki = new crypto.X509Certificate(start).publicKey.export({ type: 'spki', format: 'der' });
  const C = caSigned(spki, 'sbs-test.invalid');
  say('a CA-signed certificate for certificate ' + ID + '’s key: ' + C.length + ' chars');

  const ways = [
    ['SaveFormat 1, then Save = 2', [I(FORMAT, 1), I(SAVE, ID)]],
    ['SaveFormat 1, then Save2 = 2', [I(FORMAT, 1), I(SAVE2, ID)]],
    ['Save2 = 2 alone', [I(SAVE2, ID)]],
    ['SaveFormat 1, then Save = 1', [I(FORMAT, 1), I(SAVE, 1)]]
  ];
  let worked = null;
  for (const [label, steps] of ways) {
    const err = await install(C, steps);
    say('---- ' + label + ': ' + (err ? 'no: ' + err : 'YES, certificate ' + ID + ' is the CA-signed one'));
    if (!err) { worked = [label, steps]; break; }
  }
  check('one way installed a CA-signed certificate', !!worked, worked ? worked[0] : 'none of the four');
  if (worked) {
    const err = await install(start, worked[1]);
    check('the starting certificate went back the same way', !err, err || 'self-signed accepted too');
  }
  await clearRows();
  await show();
  const end = await pem();
  say('certificate ' + ID + ' at the end: ' + (flat(end || '') === flat(start) ? 'as at the start' : 'serial ' + (end ? new crypto.X509Certificate(end).serialNumber : 'none') + ' (same key)'));
  check('HTTPS still uses certificate ' + httpsCert, (await kit.num(access.SCALARS.httpsCert)) === httpsCert);
  return kit.finish(null);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
