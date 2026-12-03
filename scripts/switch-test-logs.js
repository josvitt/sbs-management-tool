'use strict';

/**
 * Supervised test of the switch log (switch-logs.js, routes/switch-logs.js)
 * and the port error detail (switch-ports.js readPortErrors) on a test
 * switch. The one write is which severities the switch keeps in memory and
 * in flash; both are put back exactly as they were read. Nothing is saved to
 * startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-logs.js <address> [results folder]
 *
 *   1. Read the log through the app's own route: levels, counts, messages,
 *      failed sign-ins, unexpected restarts.
 *   2. Memory and flash levels set to other values in one PDU, read back
 *      through the route and straight from the switch, then put back.
 *   3. gi1/0/4's error detail and queues read through the route (read only).
 *
 * The app's own routes run on 127.0.0.1, so this tests what the panels
 * send. No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const logs = require('../switch-logs');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-logs.js <address> [results folder]');
  process.exit(2);
}
const P = 4;   // gi1/0/4
const kit = createKit({ name: 'logs', host, community, outDir });
const { say, check, post } = kit;

// A level other than `now`, to set and then put back.
const other = (now) => (now === 'warning' ? 'notice' : 'warning');

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => { require('../routes/switch-logs')(app); require('../routes/port-features')(app); });
  const S = logs.SCALARS;
  const spec = { objects: [S.buffer, S.flash, S.console] };
  const before = await kit.snapshot(spec);

  // ---- 1. read ----------------------------------------------------------------
  const r0 = await post('/api/logs/status');
  if (!check('read the switch log', r0.httpOk && r0.levels && Array.isArray(r0.entries), r0.error || '')) return kit.finish(server);
  say('  levels ' + JSON.stringify(r0.levels) + '; counts ' + JSON.stringify(r0.counts) + '; ' + r0.entries.length + ' message(s); ' +
    r0.failedSignins.length + ' failed sign-in row(s)');
  if (r0.entries[0]) say('  newest: ' + r0.entries[0].time + ' ' + r0.entries[0].severity + ' ' + r0.entries[0].app + ' ' + r0.entries[0].mnemonic);
  check('the messages are newest first', r0.entries.length < 2 || logs.logTime(r0.entries[0].time) >= logs.logTime(r0.entries[r0.entries.length - 1].time));
  check('every message has a time, a severity and text', r0.entries.every((e) => e.time && e.severity && e.text));
  check('the unexpected restarts are read', r0.restarts && Array.isArray(r0.restarts.entries), JSON.stringify(r0.restarts));
  say('  unexpected restarts: pending ' + (r0.restarts && r0.restarts.pending) + ', ' + ((r0.restarts && r0.restarts.entries) || []).length + ' row(s)' +
    (((r0.restarts && r0.restarts.entries) || [])[0] ? '; newest ' + r0.restarts.entries[0].time + ' ' + r0.restarts.entries[0].text : ''));

  // ---- 2. levels ----------------------------------------------------------------
  await kit.section('memory and flash levels', async () => {
    const want = { buffer: other(r0.levels.buffer), flash: other(r0.levels.flash) };
    const r1 = await post('/api/logs/levels', want);
    check('levels set to ' + JSON.stringify(want), r1.httpOk && r1.levels && r1.levels.buffer === want.buffer && r1.levels.flash === want.flash, r1.error || JSON.stringify(r1.levels));
    const r2 = await post('/api/logs/status');
    check('the status read shows them', r2.httpOk && r2.levels.buffer === want.buffer && r2.levels.flash === want.flash, JSON.stringify(r2.levels));
    const r3 = await post('/api/logs/levels', { buffer: r0.levels.buffer, flash: r0.levels.flash });
    check('levels put back through the route', r3.httpOk && r3.levels.buffer === r0.levels.buffer && r3.levels.flash === r0.levels.flash, r3.error || JSON.stringify(r3.levels));
    const r4 = await post('/api/logs/levels', { buffer: 'loud' });
    check('an unknown level is refused with 400', r4.status === 400, r4.error || '');
  });

  // ---- 3. port errors (read only) -----------------------------------------------
  await kit.section('gi1/0/' + P + ' error detail and queues', async () => {
    const e = await post('/api/ports/errors', { ifIndex: P });
    check('read the error detail', e.httpOk && e.errors && Array.isArray(e.queues), e.error || '');
    say('  errors ' + JSON.stringify(e.errors) + '; queues ' + JSON.stringify(e.queues));
  });

  // ---- put back ---------------------------------------------------------------
  const diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid]));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  say(!final.length ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
