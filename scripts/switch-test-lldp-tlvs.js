'use strict';

/**
 * Supervised test of what LLDP sends on a port (switch-ports.js
 * setLldpTlvs, v2.25) on a test switch, on one port (gi1/0/4 unless named).
 * Each set (the basic items, 802.3, LLDP-MED) is changed through the app's
 * own route, read back, and put back as it was. Nothing is saved to startup
 * and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-lldp-tlvs.js <address> [results folder] [--port=N]
 *
 *   basic: system description turned the other way (when the switch answers
 *     the basic set; .253's gi1/0/4 sent system name and capabilities)
 *   802.3: speed and duplex and largest frame on, beside power
 *   LLDP-MED: location on, beside capabilities and network policy
 *   Then two the app refuses before any SET: LLDP-MED without capabilities,
 *   and an item the port cannot send.
 *
 * No community is written to the results. Last line: RESTORED OK or NOT
 * RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const ports = require('../switch-ports');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
const portArg = (process.argv.find((a) => a.startsWith('--port=')) || '').split('=')[1];
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-lldp-tlvs.js <address> [results folder] [--port=N]');
  process.exit(2);
}
const P = Number(portArg || 4);
const kit = createKit({ name: 'lldp-tlvs', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const T = ports.LLDP_TLVS;
const COL = { basic: ports.LLDP_PORTS + '.4.' + P, dot3: ports.LLDP_DOT3_PORTS + '.1.' + P, med: ports.LLDP_MED_PORTS + '.2.' + P };

async function sends() {
  const out = {};
  for (const k of Object.keys(COL)) {
    const h = await kit.hex(COL[k]);
    out[k] = h == null ? null : ports.bitNames(Buffer.from(h, 'hex'), T[k]);
  }
  const h = await kit.hex(ports.LLDP_MED_PORTS + '.1.' + P);
  out.medSupported = h == null ? null : ports.bitNames(Buffer.from(h, 'hex'), T.med);
  return out;
}
const same = (a, b) => a.slice().sort().join() === b.slice().sort().join();

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/port-features')(app));
  const objects = Object.values(COL);
  const before = await kit.snapshot({ objects });
  const was = await sends();
  say('port ' + P + ' sends: ' + JSON.stringify(was));

  const tries = {
    basic: was.basic && (was.basic.includes('sysDesc') ? was.basic.filter((x) => x !== 'sysDesc') : was.basic.concat(['sysDesc'])),
    dot3: was.dot3 && Array.from(new Set(was.dot3.concat(['macPhy', 'maxFrameSize']))),
    med: was.med && was.medSupported && was.medSupported.includes('location') ? Array.from(new Set(['capabilities'].concat(was.med, ['location']))) : null
  };
  for (const [k, want] of Object.entries(tries)) {
    if (!want) { say('---- ' + k + ': not answered (or location not supported), skipped'); continue; }
    if (same(want, was[k])) { say('---- ' + k + ': already ' + want.join(', ') + ', skipped'); continue; }
    await kit.section(k + ': ' + want.join(', '), async () => {
      const r = await post('/api/ports/lldp-tlvs', { ifIndex: P, [k]: want });
      check('the switch took it', r.httpOk, r.error || ('via ' + (r.via || '?') + (r.refused && r.refused.length ? '; refused first: ' + r.refused.join(' | ') : '')));
      const now = (await sends())[k];
      check('it reads back', !!now && same(now, want), JSON.stringify(now));
      const back = await post('/api/ports/lldp-tlvs', { ifIndex: P, [k]: was[k] });
      check('set back to ' + (was[k].join(', ') || 'nothing'), back.httpOk && same((await sends())[k] || [], was[k]), back.error || '');
    });
  }

  await kit.section('refused before any SET', async () => {
    const a = await post('/api/ports/lldp-tlvs', { ifIndex: P, med: ['networkPolicy'] });
    check('LLDP-MED without capabilities is refused', !a.httpOk, a.error || '');
    const b = await post('/api/ports/lldp-tlvs', { ifIndex: P, med: ['capabilities', 'extendedPD'] });
    check('an item the port cannot send is refused', !b.httpOk, b.error || '');
  });

  let diffs = kit.differences(before, await kit.snapshot({ objects }));
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    if (refused.length) say('refused: ' + refused.join(' | '));
    diffs = kit.differences(before, await kit.snapshot({ objects }));
  }
  check('the port reads as it did before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
