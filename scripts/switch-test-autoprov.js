'use strict';

/**
 * Supervised test of the auto-provisioning switches (switch-system.js
 * setAutoProvision, v2.24) on a test switch: configuration from DHCP
 * (option 67), firmware from DHCP and Cisco Plug and Play. Each is turned
 * off through the app's own route, read back, and turned on again as it
 * was. Nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-autoprov.js <address> [results folder]
 *
 * Plug and Play is shown only (the switch does not keep the change:
 * scripts/switch-probe-pnp.js); its state is read before and after. The
 * PnP password (column 13) is never read. No community is written to the results. Last line: RESTORED OK
 * or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const sys = require('../switch-system');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-autoprov.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'autoprov', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const S = sys.SCALARS;

async function state() {
  const s = kit.session();
  try { return (await sys.readSystem(s)).autoProvision; } finally { s.close(); }
}

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/system')(app));
  const objects = [S.autoConfig, S.autoUpdate, S.pnpAdmin].concat(
    ['.28.1', '.28.2', '.29.1', '.29.2'].map((c) => sys.PNP_STATIC + c));
  const before = await kit.snapshot({ objects });
  const was = await state();
  say('read before: ' + JSON.stringify(was));

  for (const what of ['config', 'firmware']) {
    if (was[what].on == null) { say('---- ' + what + ': not reported, skipped'); continue; }
    await kit.section(what + ' off and back', async () => {
      const off = await post('/api/system/auto-provision', { what, on: false });
      check('the switch took ' + what + ' off', off.httpOk, off.error || ('via ' + (off.via || '?') + (off.refused && off.refused.length ? '; refused first: ' + off.refused.join(' | ') : '')));
      const now = await state();
      check('it reads off', now[what].on === false, JSON.stringify(now[what]));
      const on = await post('/api/system/auto-provision', { what, on: was[what].on });
      check('set back to ' + (was[what].on ? 'on' : 'off'), on.httpOk, on.error || ('via ' + (on.via || '?')));
    });
  }

  let diffs = kit.differences(before, await kit.snapshot({ objects }));
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    if (refused.length) say('refused: ' + refused.join(' | '));
    diffs = kit.differences(before, await kit.snapshot({ objects }));
  }
  check('every switch reads as it did before', !diffs.length, diffs.join(' | '));
  say('read after: ' + JSON.stringify(await state()));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
