'use strict';

/**
 * Supervised test of the phone location LLDP-MED sends on a port
 * (switch-ports.js setLldpLocation, v2.26) on a test switch, on one port
 * (gi1/0/4 unless named). Each kind is set through the app's own route,
 * read back byte for byte, then cleared, and anything left is put back as
 * it was. Nothing is saved to startup and nothing restarts. What LLDP sends
 * on the port is not changed, so no phone receives these test values.
 *
 *   SBS_COMM=<community> node scripts/switch-test-lldp-location.js <address> [results folder] [--port=N]
 *
 *   civic address: US, Austin, Main 12, floor 2
 *   ELIN: 5125550100
 *   coordinate: a 16-byte RFC 3825 LCI (30.2672 N, 97.7431 W, WGS84)
 *   Then two the app refuses before any SET: a 3-digit ELIN and a 3-letter
 *   country.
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
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-lldp-location.js <address> [results folder] [--port=N]');
  process.exit(2);
}
const P = Number(portArg || 4);
const kit = createKit({ name: 'lldp-location', host, community, outDir: args[1] || null });
const { say, check, post } = kit;
const OID = (sub) => ports.LLDP_MED_LOCATION + '.2.' + P + '.' + sub;
const COLUMN = ports.LLDP_MED_LOCATION + '.2';

// RFC 3825 LCI: LaRes 6, Latitude 34 (9.25 fixed), LoRes 6, Longitude 34,
// AT 4, AltRes 6, Altitude 30 (22.8 fixed), Datum 8 = 128 bits.
function lci(lat, lon) {
  const fx = (v) => BigInt.asUintN(34, BigInt(Math.round(v * 2 ** 25)));
  let n = 0n;
  const put = (bits, v) => { n = (n << BigInt(bits)) | BigInt(v); };
  put(6, 34); put(34, fx(lat)); put(6, 34); put(34, fx(lon)); put(4, 0); put(6, 0); put(30, 0); put(8, 1);
  return n.toString(16).padStart(32, '0');
}

// The whole column, empty values left out (a cleared kind may read as an
// empty string or as no row at all).
async function locations() {
  const snap = await kit.snapshot({ tables: [COLUMN] });
  for (const k of Object.keys(snap)) if (!snap[k].value || !snap[k].value.length) delete snap[k];
  return snap;
}

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/port-features')(app));
  const before = await locations();
  say('locations set before: ' + (Object.keys(before).length ? Object.keys(before).map((k) => k.slice(COLUMN.length + 1)).join(', ') : 'none'));

  const tries = [
    ['civic', 3, { country: 'US', city: 'Austin', street: 'Main', number: '12', floor: '2' }, ports.civicBytes({ country: 'US', city: 'Austin', street: 'Main', number: '12', floor: '2' }).toString('hex')],
    ['elin', 4, '5125550100', Buffer.from('5125550100').toString('hex')],
    ['coordinate', 2, lci(30.2672, -97.7431), lci(30.2672, -97.7431)]
  ];
  for (const [kind, sub, value, hex] of tries) {
    await kit.section(kind + ' on port ' + P, async () => {
      const r = await post('/api/ports/lldp-location', { ifIndex: P, kind, value });
      check('the switch took it', r.httpOk, r.error || ('via ' + (r.via || '?') + (r.refused && r.refused.length ? '; refused first: ' + r.refused.join(' | ') : '')));
      const now = await kit.hex(OID(sub));
      check('it reads back byte for byte', now === hex, String(now));
      const ss = kit.session();
      const app = await ports.readPorts(ss).finally(() => ss.close());
      const row = app.lldp.ports.find((x) => x.port === P);
      say('the app reads: ' + JSON.stringify(row && row.location && row.location[kind]));
      const back = await post('/api/ports/lldp-location', { ifIndex: P, kind, value: null });
      const after = await kit.hex(OID(sub));
      check('cleared', back.httpOk && (!after || after === ''), back.error || String(after));
    });
  }

  await kit.section('refused before any SET', async () => {
    const a = await post('/api/ports/lldp-location', { ifIndex: P, kind: 'elin', value: '911' });
    check('a 3-digit ELIN is refused', !a.httpOk, a.error || '');
    const b = await post('/api/ports/lldp-location', { ifIndex: P, kind: 'civic', value: { country: 'USA' } });
    check('a 3-letter country is refused', !b.httpOk, b.error || '');
  });

  let diffs = kit.differences(before, await locations());
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    if (refused.length) say('refused: ' + refused.join(' | '));
    diffs = kit.differences(before, await locations());
  }
  check('every port\'s location reads as it did before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
