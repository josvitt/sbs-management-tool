'use strict';

/**
 * Probe: how startup's login banner must be written for the switch to take
 * startup back over TFTP. Every TFTP packet is logged (TFTP_TRACE).
 *
 *   SBS_COMM=<community> node scripts/switch-probe-restore.js <address> [results folder]
 *
 * The switch writes a banner as "banner motd ^C", its text, and "^C" on a
 * line of its own (^C the control character), and refuses that same text
 * when it is copied back in. This copies startup back with the banner
 * written other ways, stopping at the first the switch takes. A copy the
 * switch refuses changes nothing. One it takes is put back by saving
 * running to startup, which is only tried when the two were equal at the
 * start (otherwise the lab guard's restore puts startup back). Last line:
 * RESTORED OK when startup reads back as it was.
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
  // The banner, written the ways the CLI takes it. A banner is the line
  // "banner <type> <d>", its text lines, and a line "<d>".
  const bi = lines.findIndex((l) => /^banner \S+ [\x00-\x1f]\r?$/.test(l));
  if (bi < 0) { say('  no banner in startup'); return kit.finish(null, { closing: 'RESTORED OK', ok: true }); }
  const close = lines.findIndex((l, i) => i > bi && /^[\x00-\x1f]\r?$/.test(l));
  const head = lines[bi].replace(/[\x00-\x1f]\r?$/, '');
  const body = lines.slice(bi + 1, close);
  const cr = /\r$/.test(lines[bi]) ? '\r' : '';
  say('  banner: lines ' + bi + '..' + close + ', ' + body.length + ' text line(s), line ends ' + (cr ? 'CRLF' : 'LF'));
  const forms = [
    ['on one line between %', [head + '%' + body.map((l) => l.replace(/\r$/, '')).join(' ') + '%' + cr]],
    ['between ^C typed as two characters', [head + '^C' + cr].concat(body, ['^C' + cr])],
    ['between # with the text on the first line', [head + '#' + (body[0] || '').replace(/\r$/, '')  + cr].concat(body.slice(1), ['#' + cr])]
  ];
  let took = null;
  for (const [label, block] of forms) {
    const text = lines.slice(0, bi).concat(block, lines.slice(close + 1)).join('\n');
    say('  the banner ' + label + ':');
    try {
      const pushed = await maint.pushFile(session, { host, dest: 'startup', buffer: Buffer.from(text, 'utf8'), tftpPort, timeoutMs: 45000 });
      check('the switch takes startup with the banner ' + label, pushed.finished, JSON.stringify(pushed));
      took = label;
      await sleep(5000);
      const c = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
      check('and startup then reads as before', norm(c.text) === norm(a.text), c.lines + ' lines');
      break;
    } catch (e) {
      say('  refused: ' + e.message);
    }
    await sleep(20000);
  }
  check('the switch takes one of the forms', !!took);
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
