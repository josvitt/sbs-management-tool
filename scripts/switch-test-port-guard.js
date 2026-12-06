'use strict';

/**
 * Supervised test of protected ports, UDLD and Green Ethernet
 * (switch-ports.js, routes/port-features.js) on a test switch, through the
 * app's own routes on 127.0.0.1. Every value it changes is put back exactly
 * as it was read. Nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-port-guard.js <address> [results folder]
 *
 *   1. Read the port defaults: protected ports, UDLD, Green Ethernet.
 *   2. gi1/0/4: protected on, read back, off.
 *   3. gi1/0/4: UDLD normal, then aggressive, read back, then back to
 *      what it was.
 *   4. gi1/0/4: Green Ethernet energy detect and short reach each turned
 *      the other way, read back, put back.
 *   5. Switch-wide: UDLD normal with a 30 s message time, Green Ethernet
 *      energy detect and short reach the other way; read back; put back.
 *   6. A bad UDLD mode is refused with 400.
 *
 * No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const ports = require('../switch-ports');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-port-guard.js <address> [results folder]');
  process.exit(2);
}
const P = 4;   // gi1/0/4
const kit = createKit({ name: 'port-guard', host, community, outDir });
const { say, check, post } = kit;
const S = ports.SCALARS;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/port-features')(app));
  const spec = {
    objects: [S.udldMode, S.udldMessageTime, S.greenEnergyDetect, S.greenShortReach,
      ports.PROTECTED + '.1.' + P, ports.UDLD_PORTS + '.2.' + P,
      ports.GREEN_PORTS + '.2.' + P + '.1', ports.GREEN_PORTS + '.2.' + P + '.2', ports.EEE_PORTS + '.1.' + P]
  };
  const before = await kit.snapshot(spec);

  // ---- 1. read ----------------------------------------------------------------
  const r0 = await post('/api/ports/status');
  if (!check('read the port defaults', r0.httpOk && r0.udld && r0.green && Array.isArray(r0.protected), r0.error || '')) return kit.finish(server);
  const prot0 = r0.protected.find((x) => x.ifIndex === P);
  const udld0 = r0.udld.ports.find((x) => x.ifIndex === P);
  const green0 = r0.green.ports.find((x) => x.ifIndex === P);
  say('  protected ' + r0.protected.filter((x) => x.on).length + ' of ' + r0.protected.length + '; UDLD ' + r0.udld.mode + ', every ' + r0.udld.messageTimeSec + ' s; ' +
    'Green Ethernet energy detect ' + r0.green.energyDetect + ', short reach ' + r0.green.shortReach + ', ' + r0.green.powerNowMw + ' of ' + r0.green.powerWithoutMw + ' mW');
  say('  gi1/0/' + P + ': ' + JSON.stringify({ prot0, udld0, green0 }));
  check('gi1/0/' + P + ' has a row in each', !!(prot0 && udld0 && green0 && green0.energyDetect && green0.shortReach));

  // ---- 2. protected -------------------------------------------------------------
  await kit.section('gi1/0/' + P + ' protected', async () => {
    const a = await post('/api/ports/protected', { ifIndex: P, on: !prot0.on });
    check('protected set to ' + !prot0.on, a.httpOk && a.protected === !prot0.on, a.error || JSON.stringify(a));
    const b = await post('/api/ports/protected', { ifIndex: P, on: prot0.on });
    check('protected put back to ' + prot0.on, b.httpOk && b.protected === prot0.on, b.error || JSON.stringify(b));
  });

  // ---- 3. UDLD on the port -------------------------------------------------------
  await kit.section('gi1/0/' + P + ' UDLD', async () => {
    for (const mode of ['normal', 'aggressive']) {
      const a = await post('/api/ports/udld/port', { ifIndex: P, mode });
      check('port UDLD set to ' + mode, a.httpOk && a.udld === mode, a.error || JSON.stringify(a));
    }
    const st = await post('/api/ports/status');
    const row = st.udld && st.udld.ports.find((x) => x.ifIndex === P);
    say('  read back: ' + JSON.stringify(row));
    check('the status read shows aggressive', !!row && row.admin === 'aggressive');
    const b = await post('/api/ports/udld/port', { ifIndex: P, mode: udld0.admin });
    check('port UDLD put back to ' + udld0.admin, b.httpOk && b.udld === udld0.admin, b.error || JSON.stringify(b));
  });

  // ---- 4. Green Ethernet on the port -----------------------------------------------
  // The switch refuses short reach on a port with EEE on ("EEE Enable
  // prevents executing Green Short Reach Enable", 6 Dec 2026), so EEE is
  // off on the port for sections 4 and 5b and put back after them.
  const eee0 = (r0.eee && r0.eee.ports || []).find((x) => x.ifIndex === P);
  if (eee0 && eee0.admin) {
    const e = await post('/api/ports/discovery', { ifIndex: P, eee: false });
    check('EEE off on gi1/0/' + P + ' for short reach', e.httpOk && e.eee === false, e.error || JSON.stringify(e));
  }
  await kit.section('gi1/0/' + P + ' Green Ethernet', async () => {
    for (const kind of ['energyDetect', 'shortReach']) {
      const was = green0[kind].admin;
      const a = await post('/api/ports/green/port', { ifIndex: P, kind, on: !was });
      check(kind + ' set to ' + !was, a.httpOk && a.on === !was, a.error || JSON.stringify(a));
      const b = await post('/api/ports/green/port', { ifIndex: P, kind, on: was });
      check(kind + ' put back to ' + was, b.httpOk && b.on === was, b.error || JSON.stringify(b));
    }
  });

  // ---- 5. switch-wide ---------------------------------------------------------------
  await kit.section('switch-wide UDLD and Green Ethernet', async () => {
    const a = await post('/api/ports/udld', { mode: 'normal', messageTimeSec: 30 });
    check('UDLD normal, every 30 s', a.httpOk && a.mode === 'normal' && a.messageTimeSec === 30, a.error || JSON.stringify(a));
    const b = await post('/api/ports/udld', { mode: r0.udld.mode, messageTimeSec: r0.udld.messageTimeSec });
    check('UDLD put back to ' + r0.udld.mode + ', every ' + r0.udld.messageTimeSec + ' s', b.httpOk && b.mode === r0.udld.mode && b.messageTimeSec === r0.udld.messageTimeSec, b.error || JSON.stringify(b));
    const want = { energyDetect: !r0.green.energyDetect, shortReach: !r0.green.shortReach };
    const c = await post('/api/ports/green', want);
    check('Green Ethernet set to ' + JSON.stringify(want), c.httpOk && c.energyDetect === want.energyDetect && c.shortReach === want.shortReach, c.error || JSON.stringify(c));
    const d = await post('/api/ports/green', { energyDetect: r0.green.energyDetect, shortReach: r0.green.shortReach });
    check('Green Ethernet put back', d.httpOk && d.energyDetect === r0.green.energyDetect && d.shortReach === r0.green.shortReach, d.error || JSON.stringify(d));
  });

  // ---- 5b. short reach on the port with short reach on switch-wide ---------------
  // On 2 Dec 2026 the switch answered GeneralError to short reach on
  // gi1/0/4 while short reach was off switch-wide (and the port admin down).
  // Try it once more with it on switch-wide, to tell the two apart.
  await kit.section('gi1/0/' + P + ' short reach with short reach on switch-wide', async () => {
    const a = await post('/api/ports/green', { shortReach: true });
    check('short reach on switch-wide', a.httpOk && a.shortReach === true, a.error || JSON.stringify(a));
    const b = await post('/api/ports/green/port', { ifIndex: P, kind: 'shortReach', on: !green0.shortReach.admin });
    say('  port short reach to ' + !green0.shortReach.admin + ': ' + (b.httpOk ? 'taken' : 'refused: ' + b.error));
    if (b.httpOk) await post('/api/ports/green/port', { ifIndex: P, kind: 'shortReach', on: green0.shortReach.admin });
    const c = await post('/api/ports/green', { shortReach: r0.green.shortReach });
    check('short reach put back switch-wide', c.httpOk && c.shortReach === r0.green.shortReach, c.error || JSON.stringify(c));
  });
  if (eee0 && eee0.admin) {
    const e = await post('/api/ports/discovery', { ifIndex: P, eee: true });
    check('EEE put back on gi1/0/' + P, e.httpOk && e.eee === true, e.error || JSON.stringify(e));
  }

  // ---- 6. refusal ------------------------------------------------------------------
  const bad = await post('/api/ports/udld', { mode: 'loud' });
  check('an unknown UDLD mode is refused with 400', bad.status === 400, bad.error || '');

  // ---- put back -------------------------------------------------------------------
  const diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    say('  differences before put-back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid]));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  return kit.finish(server, { closing: !final.length ? 'RESTORED OK' : 'NOT RESTORED' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
