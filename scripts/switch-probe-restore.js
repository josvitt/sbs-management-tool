'use strict';

/**
 * Probe: which line of startup stops the switch from taking it back over
 * TFTP. Every TFTP packet is logged (TFTP_TRACE).
 *
 *   SBS_COMM=<community> node scripts/switch-probe-restore.js <address> [results folder]
 *
 * Reads startup, then copies it back into startup with one group of global
 * lines left out at a time (the banner, the IGMP lines, the DHCP lines, the
 * ARP lines), stopping at the first copy the switch takes. A copy the
 * switch refuses changes nothing. One it takes is put back by saving
 * running to startup, which is only tried when the two were equal at the
 * start (otherwise the lab guard's restore puts startup back).
 * Lines are shown by their first two words only. Last line: RESTORED OK
 * when startup reads back as it was.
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
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const shape = (l) => l.trim().split(/\s+/).slice(0, 2).join(' ').replace(/[^\x20-\x7e]/g, '?');
const norm = (t) => t.replace(/\r/g, '').split('\n').filter((l) => l.trim() !== '!').join('\n');

(async () => {
  const tftpPort = Number(process.env.TFTP_PORT) || undefined;
  const session = kit.session;
  const a = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  const run = await configFetch.fetchConfig(session, { host, kind: 'running', tftpPort });
  const savedAtStart = norm(a.text) === norm(run.text);
  say('startup read: ' + a.lines + ' lines; running ' + (savedAtStart ? 'is the same' : 'differs'));
  const lines = a.text.split('\n');
  // Global (unindented) lines after the last interface block.
  const tail = lines.map((l, i) => i).filter((i) => i > lines.findIndex((l) => /^exit\b/.test(l)));
  const groups = [
    ['the banner', (i) => /^banner\b/.test(lines[i]) ? [i, i + 1, i + 2] : []],
    ['the IGMP lines', (i) => /^(no )?ip igmp\b/.test(lines[i]) || /^no ip\b/.test(lines[i]) ? [i] : []],
    ['the DHCP lines', (i) => /^ip dhcp\b/.test(lines[i]) ? [i] : []],
    ['the ARP lines', (i) => /^ip arp\b/.test(lines[i]) ? [i] : []]
  ];
  let took = null;
  for (const [label, pick] of groups) {
    const drop = new Set(tail.flatMap(pick));
    if (!drop.size) { say('  ' + label + ': none'); continue; }
    say('  without ' + label + ': ' + [...drop].map((i) => shape(lines[i])).join(' | '));
    const text = lines.filter((l, i) => !drop.has(i)).join('\n');
    try {
      const pushed = await maint.pushFile(session, { host, dest: 'startup', buffer: Buffer.from(text, 'utf8'), tftpPort, timeoutMs: 45000 });
      took = label;
      check('the switch takes startup without ' + label, pushed.finished, JSON.stringify(pushed));
      break;
    } catch (e) {
      say('  refused: ' + e.message);
    }
    await sleep(20000);
  }
  check('one of the groups is the one the switch refuses', !!took);
  await sleep(10000);
  let b = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  if (took && norm(b.text) !== norm(a.text) && savedAtStart) {
    say('  putting startup back: saving running to startup');
    await configFetch.copyConfig(session, { host, from: 'running', to: 'startup' });
    b = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  }
  const ok = norm(b.text) === norm(a.text);
  check('startup reads back as it was', ok, a.lines + ' lines before, ' + b.lines + ' after');
  return kit.finish(null, { closing: ok ? 'RESTORED OK' : 'NOT RESTORED', ok });
})().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
