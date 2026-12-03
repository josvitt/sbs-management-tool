'use strict';

/**
 * Supervised test of the PoE settings and the LLDP-MED network policies
 * (switch-phonepower.js, routes/phonepower.js) on a test switch, through
 * the app's own routes on 127.0.0.1. Everything is put back exactly as it
 * was read. Nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-phonepower.js <address> [results folder] [--port=<ifIndex>]
 *
 *   1. Read the PoE settings, the voice mode, the policies and what ports send.
 *   2. PoE: the warning threshold down 5 %, then back; older devices
 *      flipped, then back; the power limit to port limit (or class limit
 *      when it is already port limit), then back. Powered devices keep
 *      their power: the budget is far from used.
 *   3. The voice mode flipped, then back. While it is manual for a second,
 *      phones may hear no voice policy.
 *   4. A network policy for video conferencing made on the highest free
 *      number (the switch takes 1 to 32) with the test port only (gi1/0/4
 *      by default), read back; its VLAN changed; then deleted. Not voice:
 *      the switch takes no voice policy by hand while voice is automatic.
 *
 * No community is written to the results. Last line: RESTORED OK or
 * NOT RESTORED.
 *
 * Before the snapshot, a policy that an earlier run made and could not
 * delete (video conferencing, priority 4, DSCP 34, the test's own values,
 * on the test port alone) is deleted.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const pp = require('../switch-phonepower');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const portArg = process.argv.find((a) => a.startsWith('--port='));
const PORT = portArg ? Number(portArg.slice(7)) : 4;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-phonepower.js <address> [results folder] [--port=<ifIndex>]');
  process.exit(2);
}
const kit = createKit({ name: 'phonepower', host, community, outDir });
const { say, check, post } = kit;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => require('../routes/phonepower')(app));
  const spec = {
    objects: [pp.MED_VOICE_MODE].concat([6, 7, 9, 10].map((c) => pp.RL_PSE + '.' + c + '.1'), [pp.PSE + '.5.1']),
    tables: [pp.MED_POLICY]
  };
  // A policy an earlier run of this test made and could not delete (the
  // test's own values on the test port alone) is deleted first, and said so.
  const st0 = await post('/api/phonepower/status');
  for (const x of (st0.policies || []).filter((q) => q.app === 'videoconferencing' && q.priority === 4 && q.dscp === 34 &&
    q.ports.length === 1 && q.ports[0] === PORT)) {
    const d = await post('/api/phonepower/policy/delete', { number: x.number });
    check('policy ' + x.number + ' left by an earlier run deleted', d.httpOk, d.error || JSON.stringify(d));
    say('  taken as: ' + (d.via || '?') + (d.refused && d.refused.length ? '; refused before: ' + d.refused.join('; ') : ''));
  }
  const before = await kit.snapshot(spec);

  // ---- 1. read ----------------------------------------------------------------
  const r0 = await post('/api/phonepower/status');
  if (!check('read PoE settings, voice mode and policies', r0.httpOk && Array.isArray(r0.poe) && Array.isArray(r0.policies), r0.error || '')) return kit.finish(server);
  say('  poe: ' + JSON.stringify(r0.poe));
  say('  voice from the voice VLAN: ' + r0.voiceAuto + '; policies: ' + JSON.stringify(r0.policies));
  say('  ports send: ' + r0.advertised.map((a) => a.port + ' ' + a.app + ' vlan ' + a.vlan + ' pri ' + a.priority + ' dscp ' + a.dscp + (a.tagged ? ' tagged' : '')).join('; '));
  const g0 = r0.poe[0];

  // ---- 2. PoE -------------------------------------------------------------------
  if (!g0) say('  No PoE group: the PoE steps are skipped.');
  else {
    await kit.section('PoE settings', async () => {
      const step = async (what, change, back) => {
        const a = await post('/api/phonepower/poe', Object.assign({ group: g0.group }, change));
        check(what + ' set', a.httpOk, a.error || JSON.stringify(a));
        say('  taken as: ' + (a.via || '?') + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
        const b = await post('/api/phonepower/poe', Object.assign({ group: g0.group }, back));
        check(what + ' put back', b.httpOk, b.error || JSON.stringify(b));
      };
      if (g0.thresholdPct != null) await step('warning threshold ' + (g0.thresholdPct - 5) + ' %', { thresholdPct: g0.thresholdPct - 5 }, { thresholdPct: g0.thresholdPct });
      if (g0.legacy != null) await step('older devices ' + (g0.legacy ? 'off' : 'on'), { legacy: !g0.legacy }, { legacy: g0.legacy });
      if (g0.mode) {
        const other = g0.mode === 'port' ? 'class' : 'port';
        await step('power limit ' + other, { mode: other }, { mode: g0.mode });
      }
      const st = await post('/api/phonepower/status');
      say('  after: ' + JSON.stringify(st.poe && st.poe[0]));
    });
  }

  // ---- 3. voice mode ------------------------------------------------------------
  if (r0.voiceAuto != null) {
    await kit.section('voice policy mode', async () => {
      const a = await post('/api/phonepower/voice-auto', { auto: !r0.voiceAuto });
      check('voice mode ' + (r0.voiceAuto ? 'manual' : 'auto'), a.httpOk && a.voiceAuto === !r0.voiceAuto, a.error || JSON.stringify(a));
      const b = await post('/api/phonepower/voice-auto', { auto: r0.voiceAuto });
      check('voice mode put back', b.httpOk && b.voiceAuto === r0.voiceAuto, b.error || JSON.stringify(b));
    });
  }

  // ---- 4. a network policy -------------------------------------------------------
  const used = new Set(r0.policies.map((x) => x.number));
  let number = pp.MAX_POLICY;
  while (used.has(number)) number--;
  await kit.section('network policy ' + number + ' on port ' + PORT, async () => {
    const pol = { number, app: 'videoconferencing', vlan: 0, priority: 4, dscp: 34, tagged: false, ports: [PORT] };
    const a = await post('/api/phonepower/policy', pol);
    check('policy made', a.httpOk, a.error || JSON.stringify(a));
    say('  taken as: ' + (a.via || '?') + (a.refused && a.refused.length ? '; refused before: ' + a.refused.join('; ') : ''));
    const st = await post('/api/phonepower/status');
    const got = (st.policies || []).find((x) => x.number === number);
    say('  read back: ' + JSON.stringify(got));
    check('it reads back with port ' + PORT, !!got && got.ports.length === 1 && got.ports[0] === PORT);
    if (got) {
      const c = await post('/api/phonepower/policy/change', Object.assign({}, pol, { tagged: true, vlan: 4000 }));
      check('policy changed to tagged VLAN 4000', c.httpOk, c.error || JSON.stringify(c));
      say('  taken as: ' + (c.via || '?') + (c.refused && c.refused.length ? '; refused before: ' + c.refused.join('; ') : ''));
    }
    const d = await post('/api/phonepower/policy/delete', { number });
    check('policy deleted', d.httpOk, d.error || JSON.stringify(d));
    say('  taken as: ' + (d.via || '?') + (d.refused && d.refused.length ? '; refused before: ' + d.refused.join('; ') : ''));
  });

  // ---- put back -------------------------------------------------------------------
  let diffs = kit.differences(before, await kit.snapshot(spec));
  if (diffs.length) {
    say('  differences before put-back: ' + diffs.join(' | '));
    // A policy row left behind is deleted; values are set as they were.
    const left = diffs.map((d) => d.split(':')[0]).filter((oid) => oid.startsWith(pp.MED_POLICY + '.') && !before[oid]);
    for (const n of new Set(left.map((oid) => oid.split('.').pop()))) await post('/api/phonepower/policy/delete', { number: Number(n) });
    const refused = await kit.putBack(before, diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid]));
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  const final = kit.differences(before, await kit.snapshot(spec));
  check('every value read as it did before', !final.length, final.join(' | '));
  return kit.finish(server, { closing: !final.length ? 'RESTORED OK' : 'NOT RESTORED' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
