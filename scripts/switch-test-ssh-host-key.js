'use strict';

/**
 * Supervised test of the SSH server's RSA host key (switch-access.js
 * replaceSshHostKey, v2.29) on a test switch. It CANNOT be fully undone:
 *
 *   1. A new RSA host key (rlSshServerRegenerateHostKey = rsa), through the
 *      app's own route. The switch must present a different key, the default
 *      key flag must stop naming RSA, and the app's known-hosts.json must hold
 *      the new key.
 *   2. Back to the switch's own key (rlSshServerDeleteSelfKey = rsa). The flag
 *      must name RSA again and the app must trust the key presented then.
 *      Whether that key is the same one the switch had before step 1 is
 *      recorded, not assumed.
 *
 * The keys are read by opening an SSH connection and closing it before any
 * user name or password is checked (ssh-hostkey.js). No key table is read
 * over SNMP. Nothing is saved to startup and nothing restarts. SSH clients
 * other than the app (PuTTY, OpenSSH) will warn that the key changed.
 *
 *   SBS_COMM=<community> node scripts/switch-test-ssh-host-key.js <address> [results folder]
 *
 * No community is written to the results. Last line: RESTORED OK (the flag is
 * back and the original key is presented again), KEY CHANGED (the flag is back
 * but the switch made a different key of its own), or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const access = require('../switch-access');
const sshHostKey = require('../ssh-hostkey');
const knownHosts = require('../known-hosts');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-ssh-host-key.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'ssh-host-key', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const S = access.SCALARS;
const FLAG = { 1: 'rsa', 2: 'dsa', 3: 'rsa and dsa', 4: 'ec', 99: 'all', 100: 'none' };
const rsaDefault = (f) => [1, 3, 99].includes(f);

// With the Go server in front (name@go) Node behind it trusts the key in
// another process: read the file each time, not known-hosts.js's copy in
// memory.
function trustedNow(h, port) {
  if (process.env.SBS_TEST_SERVER !== 'go') return knownHosts.remembered(h, port);
  try {
    const v = JSON.parse(require('fs').readFileSync(knownHosts.FILE, 'utf8'))[String(h).trim().toLowerCase() + ':' + (Number(port) || 22)];
    return v && v.fingerprint ? v.fingerprint : null;
  } catch (e) { return null; }
}

async function state() {
  const on = await kit.num(S.sshOn);
  const port = (await kit.num(S.sshPort)) || 22;
  const flag = await kit.num(S.sshDefaultKeys);
  const presented = await sshHostKey.presentedFingerprint(host, port).catch((e) => 'unreadable: ' + e.message);
  return { on, port, flag, presented, trusted: trustedNow(host, port) };
}
const show = (x) => 'flag ' + x.flag + ' (' + (FLAG[x.flag] || '?') + '), presents ' + x.presented + ', app trusts ' + (x.trusted || 'nothing yet');

async function main() {
  await kit.refuseIfAppRunning();
  const s0 = await state();
  say('before: SSH ' + (s0.on === 1 ? 'on' : 'off') + ' on port ' + s0.port + '; ' + show(s0));
  if (s0.on !== 1 || !/^SHA256:/.test(s0.presented)) {
    say('SSH is off or its key could not be read; stopping before any change.');
    say('NOT STARTED');
    return kit.finish(null, { note: 'Nothing was changed.' });
  }
  if (s0.trusted && s0.trusted !== s0.presented) {
    say('The app trusts a different key from the one the switch presents; review it in the app first. Stopping before any change.');
    say('NOT STARTED');
    return kit.finish(null, { note: 'Nothing was changed.' });
  }
  if (!rsaDefault(s0.flag)) say('Note: the RSA key is already one made on request; step 2 will still go back to the switch\'s own.');
  const server = await kit.startApp((app) => require('../routes/access')(app));

  let s1 = s0;
  await kit.section('1. a new RSA host key', async () => {
    const t = Date.now();
    const r = await post('/api/access/ssh-host-key', { action: 'new' });
    say('  answered in ' + Math.round((Date.now() - t) / 1000) + ' s: ' + (r.error || ('before ' + r.before + ', after ' + r.after + ', default keys ' + r.defaultKeys)));
    check('the switch took it', r.httpOk, r.error || '');
    s1 = await state();
    say('  now: ' + show(s1));
    check('the switch presents a different key', /^SHA256:/.test(s1.presented) && s1.presented !== s0.presented, s1.presented);
    check('the default key flag no longer names RSA', s1.flag != null && !rsaDefault(s1.flag), String(s1.flag));
    check('the app trusts the new key', s1.trusted === s1.presented, String(s1.trusted));
  });

  let s2 = s1;
  await kit.section('2. back to the switch\'s own key', async () => {
    const t = Date.now();
    const r = await post('/api/access/ssh-host-key', { action: 'default' });
    say('  answered in ' + Math.round((Date.now() - t) / 1000) + ' s: ' + (r.error || ('before ' + r.before + ', after ' + r.after + ', default keys ' + r.defaultKeys)));
    check('the switch took it', r.httpOk, r.error || '');
    s2 = await state();
    say('  now: ' + show(s2));
    check('the default key flag names RSA again', rsaDefault(s2.flag), String(s2.flag));
    check('the app trusts the key presented now', /^SHA256:/.test(s2.presented) && s2.trusted === s2.presented, String(s2.trusted));
    say('  the switch\'s own key is ' + (s2.presented === s0.presented ? 'the SAME one it had before step 1' : 'a DIFFERENT one from before step 1'));
  });

  await kit.section('refused before any SET', async () => {
    const a = await post('/api/access/ssh-host-key', { action: 'default' });
    check('going back when the key is already the switch\'s own is refused', !a.httpOk && /already the switch/.test(a.error || ''), a.error || 'taken');
    const b = await post('/api/access/ssh-host-key', { action: 'rotate' });
    check('an unknown action is refused', !b.httpOk, b.error || '');
  });

  const flagBack = s2.flag === s0.flag;
  check('the default key flag reads as before', flagBack, s0.flag + ' -> ' + s2.flag);
  say(!flagBack ? 'NOT RESTORED' : s2.presented === s0.presented ? 'RESTORED OK' : 'KEY CHANGED: the flag is back, the switch now presents ' + s2.presented + ' (was ' + s0.presented + ')');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
