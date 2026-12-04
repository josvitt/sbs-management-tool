'use strict';

/**
 * Supervised probe of per-rule access list counts (v2.29 research) on a test
 * switch. The switch counts a rule's matches in rlQosAclCounterTable
 * (V.88.24, index ifIndex.aclIndex.aceIndex) only when the rule's accounting
 * column (rlQosAceTidxAccount, V.88.31.1.13; disable 1, enable 2) is on.
 * Every rule on .253 reads 1, and the counter table is empty.
 *
 * It makes a list of its own, sbs-probe-count, with one rule that lets
 * everything through ("permit ip any any"), and records which way of turning
 * accounting on the switch takes:
 *   a. the accounting column alone, on the working rule
 *   b. accounting with RowStatus active(1) in the same SET
 *   c. notInService(2), then accounting, then active(1)
 *   d. a second rule made the panel's way, then counted (run 2 found a
 *      raw createAndGo with accounting answered but left no row)
 * Then it binds the list to one port (gi1/0/4 unless named, --port=1 for gi1/0/1 with traffic) for input, reads
 * the counter table a few times for about 20 seconds, unbinds it, and deletes
 * the list. While it is bound the port's input default action is permit, so
 * nothing is dropped; the old default goes back with the unbind. Nothing is saved
 * to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-acl-counters.js <address> [results folder] [--port=N]
 *
 * No community is written to the results. Last line: RESTORED OK or NOT
 * RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');
const { loadAclWrites } = require('./lib/browser-writes');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
const portArg = (process.argv.find((a) => a.startsWith('--port=')) || '').split('=')[1];
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-acl-counters.js <address> [results folder] [--port=N]');
  process.exit(2);
}
const P = Number(portArg || 4);
const NAME = 'sbs-probe-count';
const V = '1.3.6.1.4.1.9.6.1.101.88';
const ACE = V + '.31.1.';
const ACCOUNT = ACE + '13';
const STATUS = ACE + '14';
const COUNTERS = V + '.24';

const kit = createKit({ name: 'acl-counters', host, community, outDir: args[1] || null, timeout: 8000 });
const { say, check } = kit;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => { require('../routes/snmp')(app); require('../routes/health')(app); });
  const base = kit.base;
  const s = { target: kit.target, host, health: {} };
  const refreshTables = async (sess, tables) => {
    const r = await fetch(base + '/api/health', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: sess.target, only: tables }) });
    const body = await r.json();
    if (!r.ok || body.error) throw new Error('reading the lists: ' + (body.error || 'HTTP ' + r.status));
    for (const k of body.keys || []) sess.health[k] = body[k];
  };
  const w = loadAclWrites({ fetch: (p, init) => fetch(base + p, init), refreshTables });
  const read = async () => { await refreshTables(s, ['aclNames', 'aclAces', 'aclTuples']); return w.aclModel(s.health); };
  const listOf = (m, name) => m.acls.find((a) => a.name === name);
  const set = async (vbs) => { try { await w.snmpSet(s, vbs); return null; } catch (e) { return e.message; } };
  const I = (oid, value) => ({ oid, type: 'Integer', value });
  // A column the switch does not answer reads null; 0 means the same (nothing bound).
  const bindKey = (b) => JSON.stringify(Object.fromEntries(Object.entries(b).map(([k, v]) => [k, v || 0])));
  const counterRows = async () => (await kit.walk(COUNTERS)).map((r) => r.oid.slice(COUNTERS.length + 1) + ' = ' + kit.enc(r.value));

  // ---- 0. what is there now --------------------------------------------------
  let m = await read();
  const old = listOf(m, NAME);
  if (old) {
    const r = await w.deleteQosAcl(s, old.idx);
    check('removed ' + NAME + ' left by an earlier run', r.ok, r.error || '');
    m = await read();
  }
  const before = { names: m.acls.map((a) => a.name).sort().join(','), tuples: m.tupleMap.size };
  say('lists: ' + before.names + '; ' + before.tuples + ' tuples');
  const rows0 = await counterRows();
  say('counter table before: ' + (rows0.length ? rows0.join(' | ') : 'empty'));
  const b0 = await w.readIfAclBinding(s, P, w.IFTYPE_PORT);
  say('port ' + P + ' binding before: ' + JSON.stringify(b0));
  if (b0.inAcl || b0.v6In) {
    say('port ' + P + ' already has a list bound; stopping before any change.');
    say('NOT STARTED');
    return kit.finish(server, { note: 'Nothing was changed.' });
  }

  let list = null;
  await kit.section('make ' + NAME + ' with permit ip any any', async () => {
    let err = null;
    try { await w.createQosAce(s, { aclName: NAME, family: 'ip', action: 1, proto: 'any', src: { any: true }, dst: { any: true } }); } catch (e) { err = e.message; }
    m = await read();
    list = listOf(m, NAME);
    check('the list and its rule are there', !err && !!list && list.aceList.length === 1, err || '');
  });

  if (list) {
    const ace = list.aceList[0].idx;
    const aces = [ace];
    const sfx = '.' + list.idx + '.' + ace;
    say('rule ' + list.idx + '.' + ace + ': accounting reads ' + await kit.num(ACCOUNT + sfx) + ', status ' + await kit.num(STATUS + sfx));
    let via = null;
    const forms = [
      ['a. accounting alone', [[I(ACCOUNT + sfx, 2)]]],
      ['b. accounting with active(1)', [[I(ACCOUNT + sfx, 2), I(STATUS + sfx, 1)]]],
      ['c. notInService, accounting, active', [[I(STATUS + sfx, 2)], [I(ACCOUNT + sfx, 2)], [I(STATUS + sfx, 1)]]]
    ];
    await kit.section('turn accounting on for the working rule', async () => {
      for (const [label, steps] of forms) {
        let err = null;
        for (const vbs of steps) { err = await set(vbs); if (err) break; }
        const now = await kit.num(ACCOUNT + sfx);
        const st = await kit.num(STATUS + sfx);
        say('  ' + label + ': ' + (err || 'taken') + '; accounting reads ' + now + ', status ' + st);
        if (st !== 1) say('  (status ' + st + ' after ' + label + ')');
        if (now === 2) { via = label; break; }
      }
      check('one way turned accounting on', !!via, via || 'refused every form');
      const st = await kit.num(STATUS + sfx);
      check('the rule is still active', st === 1, 'status ' + st);
    });

    // d. Raw creates with accounting in the createAndGo were answered
    // without error but left no row (run 2, 4 Dec 2026), so a counting rule
    // is made the panel's way and then counted with the column alone.
    await kit.section('d. a second rule made by the panel, then counted', async () => {
      let err = null;
      try { await w.createQosAce(s, { aclName: NAME, family: 'ip', action: 1, proto: 'tcp', src: { any: true }, dst: { any: true }, dstPort: { from: 443, to: 443 } }); } catch (e) { err = e.message; }
      m = await read();
      const l = listOf(m, NAME);
      const second = l && l.aceList.find((x) => String(x.idx) !== String(ace));
      if (!err && second) err = await set([I(ACCOUNT + '.' + list.idx + '.' + second.idx, 2)]);
      const now = second ? await kit.num(ACCOUNT + '.' + list.idx + '.' + second.idx) : null;
      check('a second rule made and counted', !err && now === 2, err || ('rule ' + (second && second.idx) + ' accounting ' + now));
      if (second) aces.push(second.idx);
    });

    await kit.section('bind to port ' + P + ' and read the counts', async () => {
      const bsfx = '.' + P + '.' + w.IFTYPE_PORT;
      // rlQosIfPolicyMapStatus (.13) read createAndGo(4) on gi1/0/4 after
      // the shaper tests, and that row then refused plain writes until
      // active(1) went in the same PDU (SWITCH-NOTES, QoS). The first run of
      // this probe got WrongValue on the input column alone.
      const POLSTAT = '1.3.6.1.4.1.9.6.1.101.88.13.1.13' + bsfx;
      const pst = await kit.num(POLSTAT);
      say('  port row status (.13) reads ' + pst);
      // While the list is bound the port's input default action is permit
      // (2), so nothing the list does not name (ARP, IPv6) is dropped; the
      // unbind puts the old default back in the same SET.
      const def = (v) => (v ? 2 : (b0.defIn || 1));
      const bindForms = [
        ['with RowStatus active(1)', (v) => [I(w.QOS_IFPOL.aclIn + bsfx, v), I(w.QOS_IFPOL.defIn + bsfx, def(v)), I(POLSTAT, 1)]],
        ['without RowStatus', (v) => [I(w.QOS_IFPOL.aclIn + bsfx, v), I(w.QOS_IFPOL.defIn + bsfx, def(v))]]
      ];
      const IFOPER = '1.3.6.1.2.1.2.2.1.8.' + P, IFIN = '1.3.6.1.2.1.31.1.1.1.7.' + P;
      say('  port ' + P + ' link ' + ({ 1: 'up', 2: 'down' }[await kit.num(IFOPER)] || '?') + ', unicast packets in ' + await kit.num(IFIN));
      const exact = async () => {
        const out = [];
        for (const a of aces) for (const c of [1, 2, 3, 4]) {
          const v = await kit.num(COUNTERS + '.1.' + c + '.' + P + '.' + list.idx + '.' + a);
          if (c === 4 || v != null) out.push('col ' + c + ' rule ' + a + ' = ' + v);
        }
        return out.join(', ');
      };
      let err = null, form = null;
      for (const [label, vbsOf] of bindForms) {
        err = await set(vbsOf(Number(list.idx)));
        say('  bind ' + label + ': ' + (err || 'taken'));
        if (!err) { form = vbsOf; break; }
      }
      const b = await w.readIfAclBinding(s, P, w.IFTYPE_PORT);
      check('bound to port ' + P + ' (input)', !err && b.inAcl === Number(list.idx), err || JSON.stringify(b));
      say('  port row status (.13) now reads ' + await kit.num(POLSTAT));
      if (!err) {
        for (let i = 0; i < 4; i++) {
          if (i) await kit.wait(6000);
          const rows = await counterRows();
          say('  counters after ' + (i * 6) + ' s: walk ' + (rows.length ? rows.join(' | ') : 'empty') + '; GET ' + await exact() + '; port packets in ' + await kit.num(IFIN));
        }
        const rows = await counterRows();
        const mine = rows.filter((r) => r.includes('.' + P + '.' + list.idx + '.'));
        const got = await exact();
        check('the switch counts this list on port ' + P, mine.length > 0 || /= \d/.test(got), (mine.join(' | ') || 'walk empty') + '; GET ' + got);
      }
      err = null;
      for (const [label, vbsOf] of (form ? [['as bound', form]] : []).concat(bindForms)) {
        if ((await w.readIfAclBinding(s, P, w.IFTYPE_PORT)).inAcl === 0) break;
        err = await set(vbsOf(0));
        say('  unbind ' + label + ': ' + (err || 'taken'));
        if (!err) break;
      }
      const b2 = await w.readIfAclBinding(s, P, w.IFTYPE_PORT);
      check('port ' + P + ' unbound again', !err && bindKey(b2) === bindKey(b0), err || JSON.stringify(b2));
      say('  counters after unbinding: ' + ((await counterRows()).join(' | ') || 'empty'));
    });

    await kit.section('delete ' + NAME, async () => {
      const r = await w.deleteQosAcl(s, list.idx);
      check('deleted ' + NAME, r.ok, r.error || '');
    });
  }

  m = await read();
  const after = { names: m.acls.map((a) => a.name).sort().join(','), tuples: m.tupleMap.size };
  const b9 = await w.readIfAclBinding(s, P, w.IFTYPE_PORT);
  const ok = after.names === before.names && after.tuples === before.tuples && bindKey(b9) === bindKey(b0);
  check('the lists and port ' + P + ' are as they were', ok, after.names + '; ' + after.tuples + ' tuples; ' + JSON.stringify(b9));
  say(ok ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server, { note: 'Nothing was saved to startup.' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
