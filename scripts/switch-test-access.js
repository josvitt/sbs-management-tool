'use strict';

/**
 * Supervised test of the login banners, the sign-in lockout and the HTTPS
 * certificate (switch-access.js, routes/access.js) on a test switch, through
 * the app's own routes on 127.0.0.1. Banners and lockout are put back
 * exactly as they were read. Nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-access.js <address> [results folder]
 *
 *   1. Read banners, lockout and certificates.
 *   2. The sign-in banner: a two-line text over two sections, read back;
 *      hidden on Telnet and shown again; then put back as it was.
 *   3. The lockout: on (50 failures within 10 s block sign-ins for 10 s,
 *      so a stray failure cannot block anyone), read back, then put back.
 *   4. A refusal: a new certificate in the slot HTTPS uses, unconfirmed,
 *      is refused with 400 before any SET.
 *   5. A new certificate in slot 2, the spare (Joe's go-ahead, 3 Dec 2026):
 *      its serial changes, and HTTPS still uses the certificate it used.
 *      Slot 2's old key cannot come back; that slot is left out of the
 *      before/after compare.
 *
 * No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const access = require('../switch-access');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-access.js <address> [results folder]');
  process.exit(2);
}
const SPARE = 2;
// The certificate test makes a key: the switch takes seconds to answer.
const kit = createKit({ name: 'access', host, community, outDir, timeout: 30000, retries: 0 });
const { say, check, post } = kit;
const S = access.SCALARS;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/access')(app));
  const certOf = (id) => [6, 7, 8, 9, 10, 11, 16, 17].map((c) => access.CERTS + '.' + c + '.' + id + '.0');
  const spec = {
    objects: [S.quietAcl, S.httpsCert, S.https, S.httpsPort].concat([2, 3, 4, 7].map((c) => access.QUIET + '.' + c + '.1'), certOf(1)),
    tables: ['1.3.6.1.4.1.9.6.1.101.133.1', '1.3.6.1.4.1.9.6.1.101.133.2']
  };
  const before = await kit.snapshot(spec);

  // ---- 1. read ----------------------------------------------------------------
  const r0 = await post('/api/access/status');
  if (!check('read banners, lockout and certificates', r0.httpOk && r0.banners && r0.lockout && Array.isArray(r0.certificates), r0.error || '')) return kit.finish(server);
  say('  banners: ' + Object.entries(r0.banners).map(([k, b]) => k + ' ' + (b.text ? b.text.length + ' chars' : 'empty') + ' ssh/telnet/console ' + [b.ssh, b.telnet, b.console].join('/')).join('; '));
  say('  lockout: ' + JSON.stringify(r0.lockout));
  say('  https: ' + JSON.stringify(r0.https) + '; certificates: ' + r0.certificates.map((c) => c.id + ' ' + c.keyBits + '-bit ' + c.validFrom + ' to ' + c.validTo + ' serial ' + c.serial).join('; '));
  const login0 = r0.banners.login;
  const lo0 = r0.lockout;

  // ---- 2. a banner --------------------------------------------------------------
  await kit.section('sign-in banner', async () => {
    const text = 'SBS Management Tool switch test, ' + new Date().toISOString().slice(0, 10) + '.\n' +
      'Authorised use only. This text spans two sections of 160 characters: ' + 'x'.repeat(120);
    const a = await post('/api/access/banner', { banner: 'login', text });
    check('banner written', a.httpOk, a.error || JSON.stringify(a));
    say('  taken as: ' + (a.via || '?') + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
    const st = await post('/api/access/status');
    const got = st.banners && st.banners.login.text;
    check('banner reads back the same', got != null && got.replace(/\r\n/g, '\n').trimEnd() === text, JSON.stringify(got && got.slice(0, 80)));
    say('  line ends as read: ' + JSON.stringify((got || '').match(/\r?\n/) && (got || '').match(/\r?\n/)[0]));
    say('  shown after the write: ' + JSON.stringify({ ssh: st.banners.login.ssh, telnet: st.banners.login.telnet, console: st.banners.login.console }));
    const b = await post('/api/access/banner/show', { banner: 'login', way: 'telnet', on: !login0.telnet });
    check('banner on Telnet set to ' + !login0.telnet, b.httpOk && b.on === !login0.telnet, b.error || JSON.stringify(b));
    const c = await post('/api/access/banner/show', { banner: 'login', way: 'telnet', on: login0.telnet });
    check('banner on Telnet put back to ' + login0.telnet, c.httpOk, c.error || JSON.stringify(c));
    const d = await post('/api/access/banner', { banner: 'login', text: login0.text });
    check('banner put back (' + (login0.text ? login0.text.length + ' chars' : 'empty') + ')', d.httpOk, d.error || JSON.stringify(d));
    const st2 = await post('/api/access/status');
    say('  shown after the put-back: ' + JSON.stringify(st2.banners && { ssh: st2.banners.login.ssh, telnet: st2.banners.login.telnet, console: st2.banners.login.console }));
  });

  // ---- 3. the lockout -------------------------------------------------------------
  await kit.section('sign-in lockout', async () => {
    const a = await post('/api/access/lockout', { on: true, attempts: 50, withinSec: 10, blockSec: 10 });
    check('lockout on: 50 failures within 10 s block for 10 s', a.httpOk && a.on === true, a.error || JSON.stringify(a));
    say('  taken as: ' + (a.via || '?') + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
    const st = await post('/api/access/status');
    say('  read back: ' + JSON.stringify(st.lockout));
    check('the status read shows it on', st.lockout && st.lockout.on === true && st.lockout.attempts === 50);
    const b = lo0.on
      ? await post('/api/access/lockout', { on: true, attempts: lo0.attempts, withinSec: lo0.withinSec, blockSec: lo0.blockSec })
      : await post('/api/access/lockout', { on: false });
    check('lockout put back (' + (lo0.on ? 'on' : 'off') + ')', b.httpOk, b.error || JSON.stringify(b));
    say('  taken as: ' + (b.via || '?') + (b.refused && b.refused.length ? '; refused before: ' + b.refused.join('; ') : ''));
  });

  // ---- 4. refusal -------------------------------------------------------------------
  const inUse = r0.https.certificate;
  const bad = await post('/api/access/certificate', { id: inUse, commonName: 'test', days: 730, keyBits: 2048 });
  check('a new certificate in the slot HTTPS uses, unconfirmed, is refused with 400', bad.status === 400, bad.error || '');

  // ---- 5. a new certificate in the spare slot ---------------------------------------
  if (inUse === SPARE) {
    say('  HTTPS uses certificate ' + SPARE + ': the new-certificate step is skipped.');
  } else {
    await kit.section('new certificate in slot ' + SPARE, async () => {
      const old = r0.certificates.find((c) => c.id === SPARE) || {};
      const cn = (old.subject && old.subject.CN) || host;
      const t0 = Date.now();
      const a = await post('/api/access/certificate', { id: SPARE, commonName: cn, days: 730, keyBits: 2048 });
      check('certificate ' + SPARE + ' made', a.httpOk && a.certificate && a.certificate.serial !== old.serial, a.error || JSON.stringify(a));
      say('  took ' + Math.round((Date.now() - t0) / 1000) + ' s, taken as: ' + (a.via || '?') + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
      if (a.certificate) say('  now: ' + a.certificate.validFrom + ' to ' + a.certificate.validTo + ', ' + a.certificate.keyBits + '-bit, serial ' + a.certificate.serial);
      const st = await post('/api/access/status');
      check('HTTPS still uses certificate ' + inUse, st.https && st.https.certificate === inUse, JSON.stringify(st.https));
    });
  }

  // ---- put back -------------------------------------------------------------------
  const diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    say('  differences before put-back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid] && !oid.startsWith(access.BANNER_TEXT)));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  return kit.finish(server, { closing: !final.length ? 'RESTORED OK' : 'NOT RESTORED' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
