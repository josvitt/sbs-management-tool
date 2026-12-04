'use strict';

/**
 * Supervised test of the sign-in settings (switch-access.js, v2.23) on a
 * test switch: the idle timeouts, web session limits, password expiry and
 * the delay after a failed sign-in. Each is set to a test value through the
 * app's own route, read back, and put back as it was. Nothing is saved to
 * startup and nothing restarts. The web session limits are left out: .253
 * refused every value (scripts/switch-probe-web-limit.js).
 *
 *   SBS_COMM=<community> node scripts/switch-test-signin.js <address> [results folder]
 *
 *   First the sign-in methods are read with the app's reader (shown only;
 *   it never asks for the line password, rlAAALineTable column 19, or its
 *   salt, column 25). Then, one setting at a time: read it, set the test
 *   value, read it back, set it back. Password expiry is tried at 365 days,
 *   the longest, so no password can fall due in the moment it is on.
 *   Last, two values the app refuses (an idle time under a minute, a delay
 *   of 11 s) must not reach the switch.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the buttons
 * send. No community is written to the results. Last line: RESTORED OK or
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
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-signin.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'signin', host, community, outDir });
const { say, check, post } = kit;

// The test value of each setting: within the app's limits, and harmless
// for the moment it is on.
const TRY = {
  consoleIdleSec: 1800, sshIdleSec: 1200, telnetIdleSec: 1200, webIdleSec: 1200, webHttpsIdleSec: 1200,
  passwordDays: 365, delaySec: 2
};

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/access')(app));
  const oids = Object.values(access.SIGNIN).map(([oid]) => oid);
  const before = await kit.snapshot({ objects: oids });
  say('read before: ' + Object.keys(access.SIGNIN).map((k) => k + ' ' + (before[access.SIGNIN[k][0]] ? kit.enc(before[access.SIGNIN[k][0]].value) : '(none)')).join(', '));

  await kit.section('the sign-in methods, read with the app’s reader', async () => {
    const s = kit.session();
    try {
      const m = await access.readSignInMethods(s);
      for (const w of m.ways) say('  ' + w.way + ': sign in ' + (w.signIn ? (w.signIn.list || '-') + ' = ' + (w.signIn.methods || []).join(', ') : '?') +
        '; enable ' + (w.enable ? (w.enable.list || '-') + ' = ' + (w.enable.methods || []).join(', ') : '?'));
      say('  command rows: ' + m.commands.length);
      check('every way in has a sign-in list', m.ways.length > 0 && m.ways.every((w) => w.signIn && w.signIn.list));
    } finally { s.close(); }
  });

  for (const [key, value] of Object.entries(TRY)) {
    const oid = access.SIGNIN[key][0];
    if (!before[oid]) { say('---- ' + key + ': the switch did not answer it, skipped'); continue; }
    await kit.section(key + ' to ' + value + ' and back', async () => {
      const was = Number(kit.enc(before[oid].value));
      const r = await post('/api/access/signin', { setting: key, value });
      check('the switch took ' + key + ' ' + value, r.httpOk, r.error || ('via ' + (r.via || '?')));
      check('it reads back ' + value, (await kit.num(oid)) === value);
      const back = await post('/api/access/signin', { setting: key, value: was });
      check('set back to ' + was, back.httpOk && (await kit.num(oid)) === was, back.error || '');
    });
  }

  await kit.section('values the app refuses never reach the switch', async () => {
    const a = await post('/api/access/signin', { setting: 'sshIdleSec', value: 30 });
    check('an SSH idle time of 30 s is refused', !a.httpOk, a.error || '');
    const b = await post('/api/access/signin', { setting: 'delaySec', value: 11 });
    check('a delay of 11 s is refused', !b.httpOk, b.error || '');
  });

  let diffs = kit.differences(before, await kit.snapshot({ objects: oids }));
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    if (refused.length) say('refused: ' + refused.join(' | '));
    diffs = kit.differences(before, await kit.snapshot({ objects: oids }));
  }
  check('every setting reads as it did before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
