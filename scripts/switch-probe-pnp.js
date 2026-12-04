'use strict';

/**
 * Probe: when does Plug and Play turned off by hand take effect? On .253
 * (4.1.9.92), 4 Dec 2026, rlPNPStaticAdminState (V.234.6.1.28) row 2
 * answered wrongValue and row 1 (next) took disable (1), but the admin
 * state in force (V.234.1.1.28.2) still read enable straight after. This
 * sets row 1 to disable, reads the state in force and rlPNPState every 3 s
 * for 30 s, then sets rlPNPResume (V.234.2, "take the agent out of its
 * waiting state now") and watches 15 s more, then puts row 1 back to what it
 * was. Nothing is saved to startup. The PnP password (column 13) is never
 * read.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-pnp.js <address> [results folder]
 *
 * Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const snmp = require('net-snmp');
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-pnp.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'pnp', host, community, outDir: args[1] || null });
const { say, check } = kit;
const V = '1.3.6.1.4.1.9.6.1.101';
const NEXT = V + '.234.6.1.28.1';
const NEXT_OWNER = V + '.234.6.1.29.1';
const IN_FORCE = V + '.234.1.1.28.2';
const IN_FORCE_NEXT = V + '.234.1.1.28.1';
const STATE = V + '.234.4.0';
const RESUME = V + '.234.2.0';

function set(oid, value) {
  const s = kit.session();
  return new Promise((res) => s.set([{ oid, type: snmp.ObjectType.Integer, value }], (e, out) => {
    s.close();
    if (e) return res(e.message);
    const bad = (out || []).find((x) => snmp.isVarbindError(x));
    res(bad ? snmp.varbindError(bad) : null);
  }));
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function watch(seconds) {
  for (let t = 0; t <= seconds; t += 3) {
    const [a, b, c, d] = await kit.get([NEXT, IN_FORCE_NEXT, IN_FORCE, STATE]);
    say('  +' + t + 's: hand-set next ' + a.value + ', in force next ' + b.value + ', in force current ' + c.value + ', state ' + d.value);
    if (Number(c.value) === 1 || Number(d.value) === 5) return true;
    if (t < seconds) await sleep(3000);
  }
  return false;
}

async function main() {
  const objects = [NEXT, NEXT_OWNER];
  const before = await kit.snapshot({ objects });
  const was = before[NEXT] ? Number(kit.enc(before[NEXT].value)) : null;
  say('hand-set next row admin state before: ' + was);
  let off = false;
  await kit.section('next row to disable, then watch', async () => {
    const e = await set(NEXT, 1);
    say('  SET: ' + (e || 'taken'));
    off = await watch(30);
    say('  ' + (off ? 'Plug and Play went off' : 'still on after 30 s'));
  });
  if (!off) {
    await kit.section('resume, then watch', async () => {
      const e = await set(RESUME, 1);
      say('  SET rlPNPResume: ' + (e || 'taken'));
      off = await watch(15);
      say('  ' + (off ? 'Plug and Play went off' : 'still on after resume'));
    });
  }
  await kit.section('put back', async () => {
    if (was != null) {
      const e = await set(NEXT, was);
      check('next row back to ' + was, !e, e || '');
    }
    await watch(9);
  });
  let diffs = kit.differences(before, await kit.snapshot({ objects }));
  if (diffs.length) {
    await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    diffs = kit.differences(before, await kit.snapshot({ objects }));
  }
  check('the hand-set rows read as before', !diffs.length, diffs.join(' | '));
  say(off ? 'TURNED OFF: yes' : 'TURNED OFF: no');
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(null);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
