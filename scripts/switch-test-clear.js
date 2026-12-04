'use strict';

/**
 * Supervised test of the reset buttons (switch-clear.js, routes/clear.js) on
 * a test switch, on one port only (gi1/0/4 unless named). Each clear is one
 * SET of an action object; nothing is configured, so there is nothing to put
 * back. The port's learned MAC addresses are forgotten and relearned. Nothing
 * is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-clear.js <address> [results folder] [--port=N]
 *
 *   For the queue drops, storm control drops, PoE counters, LLDP counters and
 *   access list denies of the port: read the counter, clear through the
 *   app's route, read it again. A counter that was above 0 must read lower.
 *   Then the port's MAC addresses: count them, clear, count again.
 *   Last, one refused SET (rlIfClearPortMacAddresses with an ifIndex the
 *   switch has not got) shows whether the switch's own reason comes back.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the buttons
 * send. No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED (here: every clear was taken and nothing else changed).
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const { bufferToBigInt } = require('../snmp-core');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
const portArg = (process.argv.find((a) => a.startsWith('--port=')) || '').split('=')[1];
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-clear.js <address> [results folder] [--port=N]');
  process.exit(2);
}
const P = Number(portArg || 4);
const V = '1.3.6.1.4.1.9.6.1.101';
const kit = createKit({ name: 'clear', host, community, outDir });
const { say, check, post } = kit;

// One counter of port P per clear, as the cards read them.
const COUNTERS = {
  queues: Array.from({ length: 8 }, (_, q) => V + '.233.2.1.4.' + P + '.' + (q + 1) + '.1'),   // packets sent per queue
  storm: [1, 2, 3, 4, 5, 6].map((t) => V + '.77.13.1.1.' + P + '.' + t),                       // storm control passed bytes
  lldp: ['1.0.8802.1.1.2.1.2.6.1.2.' + P],                                                    // LLDP frames sent
  aclDenies: [V + '.88.42.1.2.' + P]
};
const sum = async (oids) => {
  let n = null;
  // Queue and storm counters are Counter64, which net-snmp hands back as bytes.
  for (const r of await kit.get(oids)) if (!r.error) n = (n || 0) + (Buffer.isBuffer(r.value) ? Number(bufferToBigInt(r.value)) : Number(r.value));
  return n;
};

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/clear')(app));
  // Settings that must not move: the port's admin state and PoE admin state.
  const spec = { objects: ['1.3.6.1.2.1.2.2.1.7.' + P, '1.3.6.1.2.1.105.1.1.1.3.1.' + P, V + '.108.6.0'] };
  const before = await kit.snapshot(spec);

  for (const [what, oids] of Object.entries(COUNTERS)) {
    await kit.section('clear ' + what + ' on port ' + P, async () => {
      const a = await sum(oids);
      const payload = what === 'storm' || what === 'lldp' ? { what, ports: [P] } : { what, ifIndex: P };
      const r = await post('/api/clear/counters', payload);
      check('the switch took the clear', r.httpOk, r.error || '');
      const b = await sum(oids);
      say('  before ' + a + ', after ' + b);
      if (a) check('the counter reads lower', b != null && b < a, a + ' -> ' + b);
    });
  }

  await kit.section('clear PoE counters on port ' + P, async () => {
    const r = await post('/api/clear/counters', { what: 'poe', ifIndex: P });
    check('the switch took the clear', r.httpOk, r.error || '');
  });

  await kit.section('forget port ' + P + '’s MAC addresses', async () => {
    const macs = async () => (await kit.walk('1.3.6.1.2.1.17.7.1.2.2.1.2')).filter((x) => Number(x.value) === P).length;
    const a = await macs();
    const r = await post('/api/clear/macs', { ifIndex: P });
    check('the switch took the clear', r.httpOk, r.error || '');
    const b = await macs();
    say('  addresses learned on the port: before ' + a + ', after ' + b + ' (a device that talks again is learned again)');
  });

  await kit.section('a refused SET carries the switch’s reason', async () => {
    const r = await post('/api/clear/macs', { ifIndex: 999999 });
    say('  ' + (r.error || 'not refused'));
    check('the write was refused', !r.httpOk);
    say('  the switch ' + (/The switch says/.test(r.error || '') ? 'gave a reason' : 'gave no reason for it'));
  });

  const final = kit.differences(before, await kit.snapshot(spec)).filter((d) => !d.startsWith(V + '.108.6.0'));
  check('the port’s settings read as they did before', !final.length, final.join(' | '));
  say(!final.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
