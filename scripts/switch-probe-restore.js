'use strict';

/**
 * Probe: copying a configuration into startup over TFTP, with every TFTP
 * packet logged (TFTP_TRACE), to see where the switch stops reading.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-restore.js <address> [results folder]
 *
 * Reads startup, copies the same text back into startup, and reads it
 * again. Nothing else changes. Last line: RESTORED OK when startup reads
 * back as it was.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
process.env.TFTP_TRACE = '1';
const { createKit } = require('./lib/switch-test-kit');
const configFetch = require('../config-fetch');
const maint = require('../switch-maint');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-restore.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'restore', host, community, outDir: args[1] || null });
const { say, check } = kit;

(async () => {
  const tftpPort = Number(process.env.TFTP_PORT) || undefined;
  const session = kit.session;
  const a = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  say('startup read: ' + a.lines + ' lines, ' + Buffer.byteLength(a.text) + ' bytes');
  let ok = true;
  try {
    const pushed = await maint.pushFile(session, { host, dest: 'startup', buffer: Buffer.from(a.text, 'utf8'), tftpPort, timeoutMs: 60000 });
    check('copied into startup', pushed.finished, JSON.stringify(pushed));
  } catch (e) {
    check('copied into startup', false, e.message);
  }
  const b = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  ok = maint.sameConfig(a.text, b.text);
  check('startup reads back the same', ok, a.lines + ' lines before, ' + b.lines + ' after');
  return kit.finish(null, { closing: ok ? 'RESTORED OK' : 'NOT RESTORED', ok });
})().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
