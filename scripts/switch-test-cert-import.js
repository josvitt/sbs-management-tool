'use strict';

/**
 * Supervised test of installing a CA-signed HTTPS certificate
 * (switch-access.js makeCertificateRequest and importCertificate, v2.27) on
 * a test switch, on the spare certificate 2 only. HTTPS must be on
 * certificate 1, or the test stops before any write.
 *
 *   SBS_COMM=<community> node scripts/switch-test-cert-import.js <address> [results folder]
 *
 *   1. A signing request for certificate 2 through the app's route: its PEM
 *      reads back, and certificate 2 itself is unchanged.
 *   2. Certificate 2's own PEM is kept (A). The switch signs a fresh
 *      certificate for the same key (generation action 2, no new key), so
 *      certificate 2 reads as B.
 *   3. A is installed through the app's import route, as a CA-signed one
 *      would be: certificate 2 must read back as A, byte for byte. This also
 *      puts the original certificate back.
 *   4. Text that is not a certificate, and certificate 1 (the one HTTPS
 *      uses) without confirming, are refused before any SET.
 *
 * The key in slot 2 is never replaced and never read. The export table is
 * read only by GET of types 1 and 2. Nothing is saved to startup. Last line:
 * RESTORED OK or NOT RESTORED.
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
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-cert-import.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'cert-import', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const ID = 2;
const G = access.CERT_GEN;

async function pem(type) {
  const s = kit.session();
  try { return await access.readCertificatePem(s, ID, type); } finally { s.close(); }
}
const keyOf = (p) => { try { return new crypto.X509Certificate(p).publicKey.export({ type: 'spki', format: 'der' }).toString('hex'); } catch (e) { return null; } };
const serialOf = (p) => { try { return new crypto.X509Certificate(p).serialNumber; } catch (e) { return null; } };
function set(vbs) {
  const s = kit.session();
  return new Promise((res) => s.set(vbs, (e, out) => {
    s.close();
    if (e) return res(e.message);
    const bad = (out || []).find((x) => snmp.isVarbindError(x));
    res(bad ? snmp.varbindError(bad) : null);
  }));
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  await kit.refuseIfAppRunning();
  const httpsCert = await kit.num(access.SCALARS.httpsCert);
  if (httpsCert === ID) { say('HTTPS uses certificate ' + ID + '; this test only works on the spare. Stopped before any write.'); return kit.finish(null, { ok: false }); }
  const server = await kit.startApp((app) => require('../routes/access')(app));
  const objects = [access.SCALARS.httpsCert].concat([6, 7, 8, 9, 10, 17].map((c) => access.CERTS + '.' + c + '.' + ID + '.0'));
  const before = await kit.snapshot({ objects });
  const A = await pem('certificate');
  check('certificate ' + ID + ' reads as PEM', !!A && !!keyOf(A), A ? A.length + ' chars, serial ' + serialOf(A) : 'none');
  if (!A || !keyOf(A)) return kit.finish(server);

  await kit.section('signing request for certificate ' + ID, async () => {
    const r = await post('/api/access/certificate/request', { id: ID, commonName: 'sbs-test.invalid', organization: 'SBS test' });
    check('the switch made it', r.httpOk, r.error || ('via ' + r.via + (r.refused && r.refused.length ? '; refused first: ' + r.refused.join(' | ') : '')));
    check('it reads back as a PEM request', /^-----BEGIN CERTIFICATE REQUEST-----/.test(r.request || ''), String(r.request || '').slice(0, 40));
    if (r.request) say('request: ' + r.request.length + ' chars');
    check('certificate ' + ID + ' is unchanged', (await pem('certificate')) === A);
  });

  let B = null;
  await kit.section('a fresh certificate for the same key (action 2)', async () => {
    const err = await set([I(G + '.2.1', ID), I(G + '.9.1', 730), OCT(G + '.8.1', 'sbs-test.invalid'), I(G + '.12.1', 2)]);
    for (let i = 0; i < 10 && !err; i++) { B = await pem('certificate'); if (B && B !== A) break; await sleep(1500); }
    check('the switch signed a new one', !err && !!B && B !== A, err || ('serial ' + serialOf(B)));
    check('with the same key', !!B && keyOf(B) === keyOf(A));
  });

  await kit.section('install the original back through the import route', async () => {
    if (!B || B === A) { check('there is a certificate to install over', false, 'step 2 did not change certificate ' + ID); return; }
    const r = await post('/api/access/certificate/import', { id: ID, certificate: A });
    check('the switch took it', r.httpOk, r.error || ('via ' + r.via + (r.refused && r.refused.length ? '; refused first: ' + r.refused.join(' | ') : '')));
    check('certificate ' + ID + ' reads back as the one sent', (await pem('certificate')) === A, 'serial ' + serialOf(await pem('certificate')));
  });

  await kit.section('refused before any SET', async () => {
    const r = await post('/api/access/certificate/import', { id: ID, certificate: 'not a certificate' });
    check('text that is not a certificate is refused', !r.httpOk, r.error || '');
    const one = await post('/api/access/certificate/import', { id: 1, certificate: A });
    check('certificate 1 (HTTPS) without confirming is refused', !one.httpOk, one.error || '');
  });

  const diffs = kit.differences(before, await kit.snapshot({ objects }));
  check('certificate ' + ID + ' and HTTPS read as before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

const I = (oid, value) => ({ oid, type: snmp.ObjectType.Integer, value });
const OCT = (oid, value) => ({ oid, type: snmp.ObjectType.OctetString, value: Buffer.from(value) });
main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
