'use strict';

/**
 * Supervised test of the SSH server's algorithm lists (switch-access.js
 * setSshAlgorithms, v2.28) on a test switch. Two lists are changed through
 * the app's own route, read back, and put back byte for byte:
 *
 *   Integrity (MAC): hmac-sha1 dropped, then put back.
 *   Host key signature: ssh-dss dropped, then put back.
 *
 * Then four the app refuses before any SET: an empty list, an unknown name,
 * a name twice, and an unknown kind.
 *
 * Only the four algorithm scalars (.78.2.110 to .113) are written. The host
 * keys are never read or regenerated, nothing is saved to startup, and
 * nothing restarts. An SSH session already open stays up: the lists apply
 * to new connections.
 *
 *   SBS_COMM=<community> node scripts/switch-test-ssh-algorithms.js <address> [results folder]
 *
 * No community is written to the results. Last line: RESTORED OK or NOT
 * RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const access = require('../switch-access');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-ssh-algorithms.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'ssh-algorithms', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const A = access.SSH_ALGORITHMS;
const oidOf = (kind) => access.SCALARS[A[kind].scalar];

async function lists() {
  const out = {};
  for (const kind of Object.keys(A)) {
    const h = await kit.hex(oidOf(kind));
    out[kind] = h == null ? null : Array.from(Buffer.from(h, 'hex')).map((n) => A[kind].names[n] || String(n));
  }
  return out;
}
const same = (a, b) => !!a && !!b && a.join() === b.join();

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/access')(app));
  const objects = Object.keys(A).map(oidOf);
  const before = await kit.snapshot({ objects });
  const was = await lists();
  for (const k of Object.keys(was)) say(k + ': ' + (was[k] ? was[k].join(', ') : 'not answered'));

  const drops = [['mac', 'hmac-sha1'], ['hostkey', 'ssh-dss']];
  for (const [kind, name] of drops) {
    if (!was[kind] || !was[kind].includes(name)) { say('---- ' + kind + ': ' + name + ' not offered, skipped'); continue; }
    if (was[kind].length < 2) { say('---- ' + kind + ': only ' + name + ' offered, skipped'); continue; }
    const want = was[kind].filter((n) => n !== name);
    await kit.section(kind + ': drop ' + name, async () => {
      const r = await post('/api/access/ssh-algorithms', { kind, list: want });
      check('the switch took it', r.httpOk, r.error || ('via ' + (r.via || '?') + (r.refused && r.refused.length ? '; refused first: ' + r.refused.join(' | ') : '')));
      const now = (await lists())[kind];
      check('it reads back without ' + name, same(now, want), JSON.stringify(now));
      const back = await post('/api/access/ssh-algorithms', { kind, list: was[kind] });
      const after = (await lists())[kind];
      check('set back to ' + was[kind].join(', '), back.httpOk && same(after, was[kind]), back.error || JSON.stringify(after));
    });
  }

  await kit.section('refused before any SET', async () => {
    const a = await post('/api/access/ssh-algorithms', { kind: 'mac', list: [] });
    check('an empty list is refused', !a.httpOk, a.error || '');
    const b = await post('/api/access/ssh-algorithms', { kind: 'mac', list: ['hmac-md5'] });
    check('an unknown name is refused', !b.httpOk, b.error || '');
    const c = await post('/api/access/ssh-algorithms', { kind: 'enc', list: ['aes128-ctr', 'aes128-ctr'] });
    check('a name listed twice is refused', !c.httpOk, c.error || '');
    const d = await post('/api/access/ssh-algorithms', { kind: 'nope', list: ['aes128-ctr'] });
    check('an unknown kind is refused', !d.httpOk, d.error || '');
    check('nothing changed', JSON.stringify(await lists()) === JSON.stringify(was), '');
  });

  let diffs = kit.differences(before, await kit.snapshot({ objects }));
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    if (refused.length) say('refused: ' + refused.join(' | '));
    diffs = kit.differences(before, await kit.snapshot({ objects }));
  }
  check('the SSH lists read as they did before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
