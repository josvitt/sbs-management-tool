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
  // The shape of the text around where the switch stops reading: each
  // line's byte offset and its first two words only (no values, no secrets).
  let at = 0;
  for (const line of a.text.split('\n')) {
    if (at >= 3500) say('  @' + at + ' ' + line.trim().split(/\s+/).slice(0, 2).join(' ').replace(/[^\x20-\x7e]/g, '?').slice(0, 40) + (line.trim().split(/\s+/).length > 2 ? ' …' : ''));
    at += Buffer.byteLength(line, 'utf8') + 1;
  }
  const lines = a.text.split('\n');
  lines.forEach((l, i) => { if (/^banner\b/.test(l)) say('  banner at line ' + i + ': ' + JSON.stringify(l.split(' ').slice(0, 2).join(' ')) + ' then codes ' + JSON.stringify([...l.slice(l.split(' ').slice(0, 2).join(' ').length)].map((c) => c.charCodeAt(0))) + '; closing line codes ' + JSON.stringify([...(lines[i + 2] || '')].map((c) => c.charCodeAt(0)))); });
  let ok = true;
  // 512 bytes of "!" lines (which the switch drops) before the text: if the
  // switch then stops one block later, the stop is about the text.
  const PAD = process.env.PROBE_PAD === '0' ? '' : '!\n'.repeat(256);
  say('  sending ' + Buffer.byteLength(PAD + a.text) + ' bytes, ' + Math.ceil(Buffer.byteLength(PAD + a.text) / 512) + ' blocks');
  try {
    const pushed = await maint.pushFile(session, { host, dest: 'startup', buffer: Buffer.from(PAD + a.text, 'utf8'), tftpPort, timeoutMs: 60000 });
    check('copied into startup', pushed.finished, JSON.stringify(pushed));
  } catch (e) {
    check('copied into startup', false, e.message);
  }
  await new Promise((r) => setTimeout(r, 20000));
  let b = await configFetch.fetchConfig(session, { host, kind: 'startup', tftpPort });
  ok = maint.sameConfig(a.text.replace(/^!\n/gm, ''), b.text.replace(/^!\n/gm, ''));
  check('startup reads back the same', ok, a.lines + ' lines before, ' + b.lines + ' after');
  // What the switch logged about it: copy, file and configuration entries.
  await new Promise((r) => setTimeout(r, 5000));
  const logs = await require('../switch-logs').readLogs(session()).catch((e) => ({ entries: [], error: e.message }));
  if (logs.error) say('  log read failed: ' + logs.error);
  const recent = (logs.entries || []).slice(-40);
  say('  switch log, last ' + recent.length + ' entries (copy, file, config, TFTP only):');
  // Every entry of the last minute by its source; the text only for the
  // copy, file and configuration ones (others can name people).
  const last = recent.length ? Date.parse(recent[recent.length - 1].time.replace(/-/g, ' ')) : NaN;
  for (const e of recent) {
    const t = Date.parse(e.time.replace(/-/g, ' '));
    if (Number.isFinite(last) && Number.isFinite(t) && last - t > 120000) continue;
    const shown = /cop(y|ied)|tftp|config|file|startup|flash|dnld|upld|cli|parse|ssl|crypto|banner/i.test(e.app + ' ' + e.mnemonic + ' ' + e.text);
    say('    ' + e.time + ' ' + e.severity + ' ' + e.app + '/' + e.mnemonic + (shown ? ': ' + e.text.slice(0, 240) : ''));
  }
  return kit.finish(null, { closing: ok ? 'RESTORED OK' : 'NOT RESTORED', ok });
})().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
