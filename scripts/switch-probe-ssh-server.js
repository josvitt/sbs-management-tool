'use strict';

/**
 * Read-only probe for v2.28 (SSH server security). GETs the SSH server
 * scalars rlSshServerPort .. rlSshServerAlgorithmsHostkey (V.78.2.101 to
 * .113), one object a GET, and prints each value raw (numbers as numbers,
 * octet strings as hex). No walk runs, and nothing under the key tables
 * (V.78.2.1 to .5) is asked for: reading the authorized-key fingerprint
 * algorithm crashed .253 on 3 Dec 2026, and snmp-core's NEVER_READ guard
 * stays in front of every request anyway.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-ssh-server.js <address> [results folder]
 *
 * Nothing is written to the switch.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '10';
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-ssh-server.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'ssh-server', host, community, outDir: args[1] || null });
const S = '1.3.6.1.4.1.9.6.1.101.78.2';
const NAMES = {
  101: 'Port', 102: 'Enable', 103: 'EnablePublicKeyAuthentication', 104: 'RegenerateHostKey', 105: 'DefaultKeyFlag',
  106: 'DeleteSelfKey', 107: 'EnablePublicKeyAuthAutoLogin', 108: 'EnablePasswordAuthentication', 109: 'LoggingEnable',
  110: 'AlgorithmsMac', 111: 'AlgorithmsEnc', 112: 'AlgorithmsKex', 113: 'AlgorithmsHostkey'
};

async function main() {
  for (const n of Object.keys(NAMES)) {
    const [r] = await kit.get([S + '.' + n + '.0']);
    const v = r.error ? r.error : Buffer.isBuffer(r.value) ? 'hex ' + r.value.toString('hex') + ' (' + r.value.length + ' bytes: ' + Array.from(r.value).join(',') + ')' : String(r.value);
    kit.say('rlSshServer' + NAMES[n] + ' (.' + n + '): ' + v);
  }
  return kit.finish(null, { note: 'Nothing was written to the switch.' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
