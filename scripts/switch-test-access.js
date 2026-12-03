'use strict';

/**
 * Supervised test of the login banners, the sign-in lockout and the HTTPS
 * certificate (switch-access.js, routes/access.js) on a test switch, through
 * the app's own routes on 127.0.0.1. Banners and lockout are put back
 * exactly as they were read. Nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-access.js <address> [--only=ssh] [results folder]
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
 *   6. SSH keys (--only=ssh runs steps 1 and 6 alone): a throwaway RSA key
 *      made here for the user "sbs-keytest" is added; the fragment rows
 *      the switch holds are printed (public key text only) and its MD5
 *      fingerprint compared with the key's own; adding it again is refused
 *      with 400; it is deleted and reads back gone. Then an ECDSA P-256 and
 *      an Ed25519 key the same way. ECDSA is refused by the app before
 *      anything is sent (reading its fingerprint algorithm crashed .253 on
 *      3 Dec 2026), and that refusal is checked. Nothing here reads the
 *      fingerprint table's algorithm column (.2). Key sign-in and "no password after a key" are turned the
 *      other way and put back. No private key leaves this process.
 *
 * No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const crypto = require('crypto');
const access = require('../switch-access');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const only = ((process.argv.find((a) => a.startsWith('--only=')) || '').slice(7)) || null;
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
const KEY_USER = 'sbs-keytest';
const shown = (v) => (Buffer.isBuffer(v) ? v.toString('latin1') : String(v));

// A throwaway public key as an OpenSSH line, and its MD5 fingerprint as
// OpenSSH prints it ("aa:bb:..."). The private half is never kept.
function publicLine(kind) {
  const part = (b) => { const l = Buffer.alloc(4); l.writeUInt32BE(b.length); return Buffer.concat([l, b]); };
  const mp = (b64u) => { let b = Buffer.from(b64u, 'base64url'); if (b[0] & 0x80) b = Buffer.concat([Buffer.from([0]), b]); return b; };
  let type, blob;
  if (kind === 'rsa') {
    const j = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 }).publicKey.export({ format: 'jwk' });
    type = 'ssh-rsa';
    blob = Buffer.concat([part(Buffer.from(type)), part(mp(j.e)), part(mp(j.n))]);
  } else if (kind === 'ecdsa') {
    const j = crypto.generateKeyPairSync('ec', { namedCurve: 'P-256' }).publicKey.export({ format: 'jwk' });
    type = 'ecdsa-sha2-nistp256';
    blob = Buffer.concat([part(Buffer.from(type)), part(Buffer.from('nistp256')), part(Buffer.concat([Buffer.from([4]), Buffer.from(j.x, 'base64url'), Buffer.from(j.y, 'base64url')]))]);
  } else {
    const j = crypto.generateKeyPairSync('ed25519').publicKey.export({ format: 'jwk' });
    type = 'ssh-ed25519';
    blob = Buffer.concat([part(Buffer.from(type)), part(Buffer.from(j.x, 'base64url'))]);
  }
  const md5 = crypto.createHash('md5').update(blob).digest('hex').match(/../g).join(':');
  return { line: type + ' ' + blob.toString('base64') + ' sbs-switch-test', type, md5 };
}

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/access')(app));
  const certOf = (id) => [6, 7, 8, 9, 10, 11, 16, 17].map((c) => access.CERTS + '.' + c + '.' + id + '.0');
  const spec = {
    objects: [S.quietAcl, S.httpsCert, S.https, S.httpsPort, S.sshKeyAuth, S.sshKeyAlone].concat([2, 3, 4, 7].map((c) => access.QUIET + '.' + c + '.1'), certOf(1)),
    tables: ['1.3.6.1.4.1.9.6.1.101.133.1', '1.3.6.1.4.1.9.6.1.101.133.2', access.SSH_KEYS, access.SSH_PRINTS + '.4']
  };
  const before = await kit.snapshot(spec);

  // ---- 1. read ----------------------------------------------------------------
  const r0 = await post('/api/access/status');
  if (!check('read banners, lockout and certificates', r0.httpOk && r0.banners && r0.lockout && Array.isArray(r0.certificates), r0.error || '')) return kit.finish(server);
  say('  banners: ' + Object.entries(r0.banners).map(([k, b]) => k + ' ' + (b.text ? b.text.length + ' chars' : 'empty') + ' ssh/telnet/console ' + [b.ssh, b.telnet, b.console].join('/')).join('; '));
  say('  lockout: ' + JSON.stringify(r0.lockout));
  say('  https: ' + JSON.stringify(r0.https) + '; certificates: ' + r0.certificates.map((c) => c.id + ' ' + c.keyBits + '-bit ' + c.validFrom + ' to ' + c.validTo + ' serial ' + c.serial).join('; '));
  say('  ssh: key sign-in ' + (r0.ssh && r0.ssh.keyAuth) + ', no password after a key ' + (r0.ssh && r0.ssh.keyAlone) + ', ' + ((r0.ssh && r0.ssh.keys) || []).length + ' user key(s)');
  const login0 = r0.banners.login;
  const lo0 = r0.lockout;

  // ---- 2. a banner --------------------------------------------------------------
  if (!only) await kit.section('sign-in banner', async () => {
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
  if (!only) await kit.section('sign-in lockout', async () => {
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
  if (!only) {
    const bad = await post('/api/access/certificate', { id: inUse, commonName: 'test', days: 730, keyBits: 2048 });
    check('a new certificate in the slot HTTPS uses, unconfirmed, is refused with 400', bad.status === 400, bad.error || '');
  }

  // ---- 5. a new certificate in the spare slot ---------------------------------------
  if (only) {
    // not this run
  } else if (inUse === SPARE) {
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

  // ---- 6. SSH keys -------------------------------------------------------------------
  if (!only || only === 'ssh') {
    if (((r0.ssh && r0.ssh.keys) || []).some((k) => k.user === KEY_USER)) {
      check('no key for ' + KEY_USER + ' before the test', false, 'one is there from an earlier run; delete it on Users and access first');
    } else {
      for (const kind of ['rsa', 'ecdsa', 'ed25519']) {
        await kit.section('SSH key, ' + kind, async () => {
          const k = publicLine(kind);
          const a = await post('/api/access/ssh-key', { user: KEY_USER, key: k.line });
          say('  ' + (a.httpOk ? 'taken as: ' + (a.via || '?') : 'not taken: ' + (a.error || a.status)) + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
          if (kind === 'rsa') check('an RSA key is added', a.httpOk && a.key, a.error || JSON.stringify(a));
          else if (kind === 'ecdsa') { check('an ECDSA key is refused with 400 before any SET', a.status === 400, a.error || JSON.stringify(a)); return; }
          else check(kind + ' key is added', a.httpOk && a.key, a.error || JSON.stringify(a));
          const rows = await kit.walk(access.SSH_KEYS);
          for (const r of rows) say('  fragment row ' + r.oid.slice(access.SSH_KEYS.length + 1) + ' = ' + shown(r.value).slice(0, 80) + (shown(r.value).length > 80 ? '…' : ''));
          for (const r of await kit.walk(access.SSH_PRINTS + '.4')) say('  fingerprint row ' + r.oid.slice(access.SSH_PRINTS.length + 1) + ' = ' + shown(r.value));
          if (!a.httpOk) return;
          say('  switch: ' + JSON.stringify(a.key) + '; key\u2019s own MD5 ' + k.md5);
          check(kind + ': the switch\u2019s fingerprint is the key\u2019s MD5', a.key && String(a.key.fingerprint).toLowerCase().replace(/^md5:/, '').replace(/[^0-9a-f]/g, '') === k.md5.replace(/:/g, ''), a.key && a.key.fingerprint);
          if (kind === 'rsa') {
            const again = await post('/api/access/ssh-key', { user: KEY_USER, key: k.line });
            check('adding a second key for the user is refused with 400', again.status === 400, again.error || '');
          }
          const d = await post('/api/access/ssh-key/delete', { user: KEY_USER });
          check(kind + ' key deleted', d.httpOk, d.error || JSON.stringify(d));
          say('  delete taken as: ' + (d.via || '?') + (d.refused && d.refused.length ? '; refused before: ' + d.refused.join('; ') : ''));
          const st = await post('/api/access/status');
          check(kind + ' key reads back gone', st.ssh && !st.ssh.keys.some((x) => x.user === KEY_USER), JSON.stringify(st.ssh && st.ssh.keys));
        });
      }
    }
    await kit.section('SSH key options', async () => {
      for (const option of ['keyAlone', 'keyAuth']) {
        const was = r0.ssh && r0.ssh[option];
        if (was == null) { say('  ' + option + ' not reported; skipped'); continue; }
        const a = await post('/api/access/ssh-key/option', { option, on: !was });
        check(option + ' turned ' + (!was ? 'on' : 'off'), a.httpOk && a.on === !was, a.error || JSON.stringify(a));
        const b = await post('/api/access/ssh-key/option', { option, on: was });
        check(option + ' put back ' + (was ? 'on' : 'off'), b.httpOk && b.on === was, b.error || JSON.stringify(b));
      }
    });
  }

  // ---- put back -------------------------------------------------------------------
  const diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    say('  differences before put-back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid] && !oid.startsWith(access.BANNER_TEXT) && !oid.startsWith(access.SSH_KEYS) && !oid.startsWith(access.SSH_PRINTS)));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  return kit.finish(server, { closing: !final.length ? 'RESTORED OK' : 'NOT RESTORED' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
