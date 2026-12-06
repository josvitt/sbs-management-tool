'use strict';

/**
 * Supervised write test for summer time and the management access list
 * (switch-system.js, switch-mgmt-acl.js, routes/system.js) on a test switch.
 * Every change is put back, and nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-halfbuilt.js <address> [results folder]
 *
 *   1. Summer time: the EU rule, the US rule and a rule of its own, each
 *      read back over SNMP and as the switch's own configuration line, then
 *      off, then put back as it was.
 *   2. Management access list "sbst-test": adds an IPv4, an IPv6, a port
 *      and a deny rule; checks the list is refused as the list in use while
 *      it would shut this app out; adds a permit-everything rule; puts the
 *      list in use behind a reboot scheduled 20 minutes out (cancelled as
 *      soon as the list is out of use again, so a lock-out undoes itself);
 *      checks a rule that would shut the app out cannot be removed from the
 *      list in use; takes it out of use; removes a rule; deletes the list.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the panel sends.
 * No community is written to the results file. Last line: RESTORED OK or
 * NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2);
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-halfbuilt.js <address> [results folder]');
  process.exit(2);
}

const kit = createKit({ name: 'halfbuilt', host, community, outDir });
const { say, check, wait, post } = kit;
const finish = (server, restored) => kit.finish(server, { closing: restored ? 'RESTORED OK' : 'NOT RESTORED', ok: restored });

async function main() {
  await kit.refuseIfAppRunning('it holds the TFTP port');
  const server = await kit.startApp((app) => { require('../routes/system')(app); require('../routes/maint')(app); }, { hideWarnings: true });
  const status = () => post('/api/system/status');
  const configFetch = require('../config-fetch');
  const running = async () => {
    for (let i = 0; i < 2; i++) {
      try { return (await configFetch.fetchConfig(kit.session, { host, kind: 'running', timeoutMs: 30000 })).text.replace(/\r\n?/g, '\n'); }
      catch (e) { say('  reading running stalled; once more'); await wait(3000); }
    }
    return '';
  };
  const linesOf = (text, re) => text.split('\n').map((l) => l.trim()).filter((l) => re.test(l));
  const CLOCK = /^clock summer-time/;
  const MNG = /^management |^(permit|deny) (ip-source|service|GigabitEthernet|gi)/;

  const st0 = await status();
  if (!check('read the system settings', st0.httpOk && st0.time, st0.error || '')) return finish(server, false);
  const run0 = await running();
  const dst0 = st0.time.dst;
  say('  summer time: ' + JSON.stringify(dst0) + '; running ' + JSON.stringify(linesOf(run0, CLOCK)));
  say('  management list: ' + JSON.stringify({ enabled: st0.access.mgmtAcl.enabled, active: st0.access.mgmtAcl.active, rules: st0.access.mgmtAcl.rules.length }));

  // ---- 0. per-VLAN spanning tree, read only ------------------------------------
  // If a per-VLAN priority or cost was set on the switch's own web page,
  // its rows show here byte for byte, to encode the SNMP write from.
  {
    const snmp = require('net-snmp');
    const sess = kit.session();
    for (const [name, base] of [['rlBrgPvstVlanTable', '1.3.6.1.4.1.9.6.1.101.57.9.1'], ['rlBrgPvstPortTable', '1.3.6.1.4.1.9.6.1.101.57.9.3'],
      ['rldot1sMstpInstanceTable', '1.3.6.1.4.1.9.6.1.101.57.6.1']]) {
      const rows = await new Promise((resolve) => {
        const got = [];
        sess.subtree(base, 20, (vbs) => { for (const vb of vbs) if (!snmp.isVarbindError(vb)) got.push(vb); if (got.length > 200) return true; }, () => resolve(got));
      });
      say('  ' + name + ': ' + rows.length + ' value(s)');
      for (const vb of rows.slice(0, 60)) say('    ' + vb.oid.slice(base.length + 1) + ' = ' + (Buffer.isBuffer(vb.value) ? vb.value.toString('hex') : vb.value) + ' (type ' + vb.type + ')');
    }
    say('  spanning tree lines: ' + JSON.stringify(linesOf(run0, /spanning-tree/)));
    try { sess.close(); } catch (e) {}
  }

  // ---- 1. summer time ----------------------------------------------------------
  // The same week, day, month and time, in whatever order the server lists them.
  const sameDay = (a, b) => !!a && ['week', 'day', 'month', 'time'].every((k) => a[k] === b[k]);
  const custom = { start: { week: 2, day: 1, month: 4, time: '01:30' }, end: { week: 6, day: 7, month: 9, time: '23:15' } };
  for (const [label, body, want] of [
    ['EU rule', { on: true, preset: 'eu', offsetMin: 60, code: 'TST' }, (d) => d.rule && d.rule.preset === 'eu'],
    ['US rule', { on: true, preset: 'usa', offsetMin: 60, code: 'TST' }, (d) => d.rule && d.rule.preset === 'usa'],
    ['own rule', Object.assign({ on: true, offsetMin: 45, code: 'TST' }, custom),
      (d) => d.rule && d.rule.preset === 'custom' && sameDay(d.rule.start, custom.start) && sameDay(d.rule.end, custom.end) && d.offsetMin === 45]
  ]) {
    const r = await post('/api/system/summer-time', body);
    const s = await status();
    const cfg = linesOf(await running(), CLOCK);
    check('summer time: ' + label, r.httpOk && want(s.time.dst), (r.error || '') + ' reads ' + JSON.stringify(s.time.dst.rule) + ', via ' + (r.via || '?') +
      '; the switch shows ' + JSON.stringify(cfg));
  }
  {
    const r = await post('/api/system/summer-time', { on: false });
    const s = await status();
    const cfg = linesOf(await running(), CLOCK);
    check('summer time off', r.httpOk && s.time.dst.mode === 'none' && !cfg.length, (r.error || '') + ' the switch shows ' + JSON.stringify(cfg));
  }
  if (dst0 && dst0.mode === 'recurring' && dst0.rule) {
    const r = await post('/api/system/summer-time', { on: true, start: dst0.rule.start, end: dst0.rule.end, offsetMin: dst0.offsetMin, code: dst0.code || '' });
    check('summer time put back', r.httpOk, r.error || '');
  }

  // ---- 2. management access list ----------------------------------------------
  const L = 'sbst-test';
  const add = (rule) => post('/api/system/mgmt-acl/rule/add', { list: L, rule });
  const rulesOf = async () => ((await status()).access.mgmtAcl.rules || []).filter((r) => r.list === L);
  let scheduled = false;
  try {
    const kinds = [
      ['IPv4 network, SNMP', { action: 'permit', service: 'snmp', address: '192.0.2.0/24' }],
      ['one IPv4 address, Telnet, deny', { action: 'deny', service: 'telnet', address: '198.51.100.7' }],
      ['IPv6 prefix, SSH', { action: 'permit', service: 'ssh', address: '2001:db8::/32' }],
      ['a port, HTTP', { action: 'permit', service: 'http', portIfIndex: 4 }]
    ];
    for (const [label, rule] of kinds) {
      const r = await add(rule);
      check('add rule: ' + label, r.httpOk, r.error || ('priority ' + r.priority + ' via ' + r.via));
    }
    const rs = await rulesOf();
    say('  read back: ' + JSON.stringify(rs.map((r) => [r.priority, r.action, r.service, r.address, r.prefix, r.portIfIndex])));
    check('the rules read back as sent', rs.length === 4 && rs[0].prefix === 24 && rs[1].action === 'deny' && rs[2].family === 'ipv6' && rs[2].prefix === 32 && rs[3].portIfIndex === 4);
    say('  the switch shows ' + JSON.stringify(linesOf(await running(), MNG)));

    const refused = await post('/api/system/mgmt-acl/active', { list: L });
    check('a list that would shut the app out is not put in use', refused.status === 400 && /stop this app/.test(refused.error || ''), refused.error || 'it was accepted');

    const all = await add({ action: 'permit', service: 'any' });
    check('add rule: permit everything', all.httpOk, all.error || ('priority ' + all.priority));

    const sch = await post('/api/maint/reboot', { seconds: 1200 });
    scheduled = check('safety reboot scheduled in 20 minutes', sch.httpOk, sch.error || '');
    if (scheduled) {
      const on = await post('/api/system/mgmt-acl/active', { list: L });
      const s = await status();
      check('put the list in use', on.httpOk && s.access.mgmtAcl.active === L && s.access.mgmtAcl.enabled === true, on.error || JSON.stringify({ enabled: s.access.mgmtAcl.enabled, active: s.access.mgmtAcl.active }));
      say('  the switch shows ' + JSON.stringify(linesOf(await running(), /^management access-class/)));
      const guard = await post('/api/system/mgmt-acl/rule/delete', { list: L, priority: all.priority });
      check('the rule that lets the app in cannot be removed from the list in use', guard.status === 400 && /stop this app/.test(guard.error || ''), guard.error || 'it was removed');
      const delList = await post('/api/system/mgmt-acl/list/delete', { list: L });
      check('the list in use cannot be deleted', delList.status === 400, delList.error || 'it was deleted');
      const off = await post('/api/system/mgmt-acl/active', { list: '' });
      const s2 = await status();
      const cls = linesOf(await running(), /^management access-class/);
      check('take the list out of use', off.httpOk && !s2.access.mgmtAcl.active && !cls.length, off.error || JSON.stringify({ enabled: s2.access.mgmtAcl.enabled, active: s2.access.mgmtAcl.active, cfg: cls }));
      if (!s2.access.mgmtAcl.active) {
        const c = await post('/api/maint/reboot/cancel', {});
        scheduled = !check('safety reboot cancelled', c.httpOk, c.error || '');
      }
    }
    const del = await post('/api/system/mgmt-acl/rule/delete', { list: L, priority: 2 });
    check('remove one rule', del.httpOk && !(await rulesOf()).some((r) => r.priority === 2), del.error || '');
  } finally {
    const gone = await post('/api/system/mgmt-acl/list/delete', { list: L });
    check('delete the list', gone.httpOk && !(await rulesOf()).length, gone.error || '');
    // The list the switch had in use before the test, back in use.
    const was = st0.access.mgmtAcl.enabled && st0.access.mgmtAcl.active;
    if (was && (await status()).access.mgmtAcl.active !== was) {
      const back = await post('/api/system/mgmt-acl/active', { list: was });
      check('the list in use before (' + was + ') is in use again', back.httpOk, back.error || '');
    }
  }

  // ---- put back -------------------------------------------------------------
  const run1 = await running();
  const same = (re) => JSON.stringify(linesOf(run0, re)) === JSON.stringify(linesOf(run1, re));
  const restored = same(CLOCK) && same(MNG) && same(/^management access-class/) && !scheduled;
  if (!same(CLOCK)) say('  summer time lines before ' + JSON.stringify(linesOf(run0, CLOCK)) + ', after ' + JSON.stringify(linesOf(run1, CLOCK)));
  if (!same(MNG)) say('  management lines before ' + JSON.stringify(linesOf(run0, MNG)) + ', after ' + JSON.stringify(linesOf(run1, MNG)));
  if (scheduled) say('  A REBOOT IS STILL SCHEDULED: cancel it in the app or let it undo the list.');
  finish(server, restored);
}

main().catch((e) => { console.error(e); process.exit(1); });
