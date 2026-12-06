'use strict';

/**
 * Supervised test of the Ports page's quick buttons (routes/ports.js):
 * PoE off, on and power cycle (/api/port/poe), and port up and down
 * (/api/port/admin), on gi1/0/4. Every value is put back as it was read.
 * A power cycle on a switch whose configuration was saved re-saves it (the
 * same configuration, so startup does not change); otherwise nothing is
 * saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-port-buttons.js <address> [results folder]
 *
 * The app's own routes run on 127.0.0.1 (with @go, the Go server in front),
 * so this tests what the page sends. No community is written to the
 * results. Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-port-buttons.js <address> [results folder]');
  process.exit(2);
}
const P = 4;   // gi1/0/4
const PETH = '1.3.6.1.2.1.105.1.1.1.3.1.' + P;
const ADMIN = '1.3.6.1.2.1.2.2.1.7.' + P;
const SAVED = '1.3.6.1.4.1.9.6.1.101.1.13.0';
const kit = createKit({ name: 'port-buttons', host, community, outDir });
const { say, check, post } = kit;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => { require('../routes/ports')(app); });
  const spec = { objects: [PETH, ADMIN] };
  const before = await kit.snapshot(spec);
  const poe0 = await kit.num(PETH), admin0 = await kit.num(ADMIN), saved0 = await kit.num(SAVED);
  say('  gi1/0/' + P + ': PoE admin ' + poe0 + ', port admin ' + admin0 + ', configuration saved ' + saved0);

  // ---- 1. PoE ----------------------------------------------------------------
  await kit.section('PoE on gi1/0/' + P, async () => {
    // First, while the configuration is as the test found it.
    const b = await post('/api/port/poe', { group: 1, port: P, action: 'bounce' });
    check('power cycle', b.httpOk && b.adminEnable === poe0 && b.action === 'bounce',
      b.error || JSON.stringify(b));
    say('  configuration ' + (saved0 === 1 ? 'was saved: re-saved ' + b.configRestored : 'was not saved: configRestored ' + b.configRestored));
    if (saved0 === 1) check('the saved configuration is saved again after the cycle', b.configRestored === true, String(b.configRestored));
    else check('an unsaved configuration is left unsaved', b.configRestored === null, String(b.configRestored));
    const first = poe0 === 1 ? 'off' : 'on', back = poe0 === 1 ? 'on' : 'off';
    const r1 = await post('/api/port/poe', { group: 1, port: P, action: first });
    check('PoE ' + first, r1.httpOk && r1.adminEnable === (first === 'on' ? 1 : 2) && r1.enabled === (first === 'on'), r1.error || JSON.stringify(r1));
    const r2 = await post('/api/port/poe', { port: String(P), action: back });
    check('PoE ' + back + ' again (port as text, no group)', r2.httpOk && r2.adminEnable === poe0, r2.error || JSON.stringify(r2));
    const r3 = await post('/api/port/poe', { action: 'on' });
    check('no port is refused with 400', r3.status === 400, r3.error || '');
  });

  // ---- 2. port up and down ---------------------------------------------------
  await kit.section('gi1/0/' + P + ' up and down', async () => {
    const first = admin0 === 1 ? 'down' : 'up', back = admin0 === 1 ? 'up' : 'down';
    const r1 = await post('/api/port/admin', { ifIndex: P, action: first });
    check('port ' + first, r1.httpOk && r1.admin === (first === 'up' ? 1 : 2) && r1.oper != null, r1.error || JSON.stringify(r1));
    const r2 = await post('/api/port/admin', { ifIndex: String(P), action: back });
    check('port ' + back + ' again (as text)', r2.httpOk && r2.admin === admin0, r2.error || JSON.stringify(r2));
    const r3 = await post('/api/port/admin', { ifIndex: P, action: 'off' });
    check('an unknown action is refused with 400', r3.status === 400, r3.error || '');
  });

  // ---- put back ---------------------------------------------------------------
  const diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid]));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  say(!final.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
