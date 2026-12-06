'use strict';

/**
 * Supervised test of the packet capture settings (routes/opc.js) and of
 * pointing the switch's syslog at the app and back (routes/streams.js).
 *
 *   SBS_COMM=<community> node scripts/switch-test-capture-syslog.js <address> [results folder]
 *
 *   1. A capture point "sbs-test" made through /api/opc/configure (linear,
 *      2 MB, a packet limit, both directions on the control plane), read
 *      back with /api/opc/list, changed (existing: true, inbound only),
 *      started and stopped, then deleted with /api/opc/delete.
 *   2. The switch's syslog pointed at this app (/api/syslog/configure),
 *      seen in /api/syslog/collectors, then removed (/api/syslog/remove),
 *      unless the switch already sends to this app (left alone then).
 *
 * The app's own routes run on 127.0.0.1 (with @go, the Go server in front).
 * Nothing is saved to startup. Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-capture-syslog.js <address> [results folder]');
  process.exit(2);
}
const NAME = 'sbs-test';
const kit = createKit({ name: 'capture-syslog', host, community, outDir });
const { say, check, post } = kit;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => { require('../routes/opc')(app); require('../routes/streams')(app); });
  let restored = true;

  // ---- 1. capture point ---------------------------------------------------------
  await kit.section('capture point ' + NAME, async () => {
    const l0 = await post('/api/opc/list');
    if (!check('read the capture points', l0.httpOk && Array.isArray(l0.captures), l0.error || '')) return;
    if (l0.captures.some((c) => c.name === NAME)) {
      say('SKIP: a capture point named ' + NAME + ' is already there');
      return;
    }
    const mk = await post('/api/opc/configure', { name: NAME, bufferType: 'linear', filter: 'any', bufferSizeMb: 2, limitPackets: 1000, direction: 'both' });
    check('made it', mk.httpOk && mk.ok === true, mk.error || '');
    let cap = ((await post('/api/opc/list')).captures || []).find((c) => c.name === NAME);
    check('it reads back, linear, 1000 packets', !!cap && cap.bufferTypeText === 'linear' && Number(cap.limitPackets) === 1000, JSON.stringify(cap));
    const ch = await post('/api/opc/configure', { name: NAME, existing: true, bufferType: 'linear', filter: 'any', limitPackets: 500, direction: 'in' });
    check('changed it (existing, inbound only, 500 packets)', ch.httpOk && ch.ok === true, ch.error || '');
    cap = ((await post('/api/opc/list')).captures || []).find((c) => c.name === NAME);
    check('the change reads back', !!cap && Number(cap.limitPackets) === 500, JSON.stringify(cap));
    const st = await post('/api/opc/action', { name: NAME, action: 'start' });
    say('  start: ' + (st.httpOk ? 'accepted' : st.error));
    const sp = await post('/api/opc/action', { name: NAME, action: 'stop' });
    say('  stop: ' + (sp.httpOk ? 'accepted' : sp.error));
    check('started and stopped', st.httpOk && sp.httpOk, (st.error || '') + ' ' + (sp.error || ''));
    const bad = await post('/api/opc/action', { name: NAME, action: 'pause' });
    check('an unknown action is refused with 400', bad.status === 400, bad.error || '');
    const del = await post('/api/opc/delete', { name: NAME });
    check('deleted it', del.httpOk && del.ok === true, del.error || '');
    const left = ((await post('/api/opc/list')).captures || []).some((c) => c.name === NAME);
    if (!check('it is gone', !left)) restored = false;
  });

  // ---- 2. syslog collector -------------------------------------------------------
  await kit.section('syslog to this app', async () => {
    const c0 = await post('/api/syslog/collectors');
    if (!check('read the syslog collectors', c0.httpOk && Array.isArray(c0.collectors), c0.error || '')) return;
    say('  this app: ' + c0.ourAddress + '; collectors ' + c0.collectors.map((c) => c.table + ' ' + c.index + ' ' + c.address).join(', '));
    if (c0.configured) { say('SKIP: the switch already sends to this app'); return; }
    const add = await post('/api/syslog/configure', { severity: 4 });
    check('pointed the switch at this app', add.httpOk && add.index != null, add.error || JSON.stringify(add));
    const c1 = await post('/api/syslog/collectors');
    check('the collector reads back', c1.httpOk && c1.configured, JSON.stringify(c1.matching));
    if (!c1.matching) { restored = false; return; }
    const rm = await post('/api/syslog/remove', { index: c1.matching.index, table: c1.matching.table });
    check('removed it', rm.httpOk && String(rm.removed) === String(c1.matching.index) && rm.table === c1.matching.table, rm.error || JSON.stringify(rm));
    const c2 = await post('/api/syslog/collectors');
    if (!check('it is gone', c2.httpOk && !c2.configured, JSON.stringify(c2.matching))) restored = false;
    const none = await post('/api/syslog/remove', {});
    check('no index is refused with 400', none.status === 400, none.error || '');
  });

  say(restored ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
