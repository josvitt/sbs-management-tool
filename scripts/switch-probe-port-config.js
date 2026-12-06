'use strict';

/**
 * Probe, read only: what the running config holds for one port, to explain
 * a write the switch refuses on it. Prints the port's interface block and
 * every other line that names the port, with any line that could hold a
 * secret cut to its first word (lib/lab-guard SECRET). Changes nothing.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-port-config.js <address> [results folder] [--port=gi1/0/4]
 *
 * Last line: RESTORED OK (nothing was changed).
 */

const core = require('../snmp-core');
const configFetch = require('../config-fetch');
const { SECRET } = require('./lib/lab-guard');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
const portArg = (process.argv.find((a) => a.startsWith('--port=')) || '--port=gi1/0/4').slice(7);
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-port-config.js <address> [results folder] [--port=gi1/0/4]');
  process.exit(2);
}
const say = (m) => console.log('[' + new Date().toISOString().slice(11, 19) + '] ' + String(m).split(community).join('<C>'));
const safe = (l) => (SECRET.test(l) ? l.trim().split(/\s+/)[0] + ' …' : l);

async function main() {
  const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
  const buildSession = () => { const s = core.buildSnmpSession(target); s.on('error', () => {}); return s; };
  const text = (await configFetch.fetchConfig(buildSession, { host, kind: 'running', timeoutMs: 60000 })).text;
  const lines = text.split(/\r?\n/);
  const num = portArg.replace(/^[a-z]+/i, '');
  const names = new RegExp('(^|[\\s,-])(gi|GigabitEthernet|te|TenGigabitEthernet)?' + num.replace(/\//g, '\\/') + '(\\b|$)', 'i');
  say('running config: ' + lines.length + ' lines; port ' + portArg);
  let inBlock = false;
  for (const l of lines) {
    if (/^interface /i.test(l)) inBlock = names.test(l.replace(/^interface\s+/i, ' '));
    else if (/^\S/.test(l) && !/^ /.test(l)) { if (inBlock && /^exit/i.test(l)) { say('  ' + l); inBlock = false; continue; } }
    if (inBlock) say('  ' + safe(l));
  }
  say('other lines naming the port:');
  for (const l of lines) if (!/^interface /i.test(l) && /^\S/.test(l) && names.test(' ' + l)) say('  ' + safe(l));
  say('flow control, EEE and ACL lines anywhere:');
  for (const l of lines) if (/flowcontrol|flow-control|eee|service-acl|access-list|policy-map|service-policy/i.test(l)) say('  ' + safe(l));
  say('RESTORED OK');
  process.exit(0); // the TFTP receiver would keep the process open
}

main().catch((e) => { say('FAIL ' + e.message); say('RESTORED OK'); process.exit(1); });
