'use strict';

/**
 * Probe: which value the web session limit (rlEmWebMaxHardTimeout V.66.31,
 * rlEmWebMaxHttpsHardTimeout V.66.32) takes. On .253 (4.1.9.92), 4 Dec 2026,
 * a SET of 86400 to either answered commitFailed. This tries other values,
 * each alone, then with the idle time in the same PDU, reads each back and
 * sets the limit back as it was. Nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-web-limit.js <address> [results folder]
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
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-web-limit.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'web-limit', host, community, outDir: args[1] || null });
const { say, check } = kit;
const V = '1.3.6.1.4.1.9.6.1.101';
const LIMITS = { http: [V + '.66.31.0', V + '.66.7.0'], https: [V + '.66.32.0', V + '.66.29.0'] };

function set(vbs) {
  const s = kit.session();
  return new Promise((res) => s.set(vbs, (e, out) => {
    s.close();
    if (e) return res(e.message);
    const bad = (out || []).find((x) => snmp.isVarbindError(x));
    res(bad ? snmp.varbindError(bad) : null);
  }));
}

async function main() {
  const all = [].concat(...Object.values(LIMITS));
  const before = await kit.snapshot({ objects: all });
  say('read before: ' + all.map((o) => o.slice(V.length + 1) + ' ' + (before[o] ? kit.enc(before[o].value) : '(none)')).join(', '));
  const took = [];
  for (const [way, [hard, idle]] of Object.entries(LIMITS)) {
    if (!before[hard]) { say(way + ': no limit object, skipped'); continue; }
    const was = Number(kit.enc(before[hard].value));
    const idleWas = before[idle] ? Number(kit.enc(before[idle].value)) : null;
    // Seconds as the MIB's range says (an hour, a day), hours as the CLI
    // takes them (1, 24), and a day with the idle time in the same PDU.
    const forms = [
      ['3600 alone', [{ oid: hard, type: snmp.ObjectType.Integer, value: 3600 }], 3600],
      ['1 alone', [{ oid: hard, type: snmp.ObjectType.Integer, value: 1 }], 1],
      ['24 alone', [{ oid: hard, type: snmp.ObjectType.Integer, value: 24 }], 24],
      ['86400 with the idle time', [{ oid: idle, type: snmp.ObjectType.Integer, value: idleWas || 600 }, { oid: hard, type: snmp.ObjectType.Integer, value: 86400 }], 86400]
    ];
    for (const [name, vbs, want] of forms) {
      await kit.section(way + ': ' + name, async () => {
        const err = await set(vbs);
        const now = await kit.num(hard);
        say('  ' + (err ? 'refused: ' + err : 'taken') + '; reads ' + now);
        if (!err && now === want) took.push(way + ' ' + name);
        if (now !== was) {
          const back = await set([{ oid: hard, type: snmp.ObjectType.Integer, value: was }]);
          check('set back to ' + was, !back && (await kit.num(hard)) === was, back || '');
        }
        if (idleWas != null && (await kit.num(idle)) !== idleWas) await set([{ oid: idle, type: snmp.ObjectType.Integer, value: idleWas }]);
      });
    }
  }
  say('forms taken: ' + (took.join(', ') || 'none'));
  let diffs = kit.differences(before, await kit.snapshot({ objects: all }));
  if (diffs.length) {
    say('putting back: ' + diffs.join(' | '));
    await kit.putBack(before, diffs.map((d) => d.split(':')[0]));
    diffs = kit.differences(before, await kit.snapshot({ objects: all }));
  }
  check('every limit reads as it did before', !diffs.length, diffs.join(' | '));
  say(!diffs.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(null);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
