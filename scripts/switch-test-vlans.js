'use strict';

/**
 * Supervised write test for VLANs, the voice VLAN, port channels and a
 * port's own settings, on a test switch. Every change is put back, and
 * nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-vlans.js <address> [port ifIndex] [--vlans=1001,3999] [results folder]
 *
 * The port (default 4) should have nothing plugged in: it joins a port
 * channel and leaves it, and its speed is fixed for a moment.
 *
 *   1. Reads everything it will touch.
 *   2. VLANs: two test VLANs (one in the first 1024 and one in the last
 *      block of the VLAN bitmap) created with a name, renamed. They are
 *      deleted at the end.
 *   3. Voice VLAN: CoS, DSCP, the voice VLAN itself (moved to a test VLAN),
 *      the phone-maker CoS, rewrite and aging, the mode (through Off, as
 *      the card does), a phone maker added and deleted, and in phone-maker
 *      mode the port's own voice VLAN on and off. Each is put back.
 *   4. Port channel: the port joins a free channel as static, is switched
 *      to LACP (out and back in, as the editor does), and is taken out.
 *   5. The port's settings: description, flow control, MDI/MDIX, and a
 *      fixed speed and duplex with auto-negotiation off, then back.
 *   6. Deletes the test VLANs, compares everything with step 1, puts back
 *      anything that still differs, and ends with RESTORED OK or NOT RESTORED.
 *
 * Writes go through the app's own routes on 127.0.0.1 and, where the panel
 * builds them, the panel's own code (scripts/lib/browser-writes.js). The
 * varbinds of the panels' inline editors are the ones those editors send
 * (public/src/07-ports.js, 08-vlans.js, 10-port-channels.js).
 * No community is written to the results file.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit, bitOf } = require('./lib/switch-test-kit');
const { loadVlanWrites } = require('./lib/browser-writes');

const flags = process.argv.slice(2).filter((a) => a.startsWith('--'));
const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const ifx = /^\d+$/.test(args[1] || '') ? Number(args[1]) : 4;
const outDir = /^\d+$/.test(args[1] || '') ? (args[2] || null) : (args[1] || null);
const vlansFlag = flags.find((f) => f.startsWith('--vlans='));
const WANT_VLANS = vlansFlag ? vlansFlag.slice(8).split(',').map(Number) : [1001, 3999];
const community = process.env.SBS_COMM;
if (!host || !community || WANT_VLANS.some((v) => !(v >= 2 && v <= 4094))) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-vlans.js <address> [port ifIndex] [--vlans=1001,3999] [results folder]');
  process.exit(2);
}

const kit = createKit({ name: 'vlans', host, community, outDir });
const { say, check, wait, get, walk, num, hex, text, snapshot, putBack } = kit;

const VLAN_NAME = '1.3.6.1.2.1.17.7.1.4.3.1.1';             // dot1qVlanStaticName
const VOICE = {
  adminState: '1.3.6.1.4.1.9.6.1.101.48.54.6',
  adminVid: '1.3.6.1.4.1.9.6.1.101.48.54.8',
  autoVpt: '1.3.6.1.4.1.9.6.1.101.48.54.11.1.1',
  autoDscp: '1.3.6.1.4.1.9.6.1.101.48.54.11.1.2',
  ouiPriority: '1.3.6.1.4.1.9.6.1.101.48.54.12.1',
  ouiRemark: '1.3.6.1.4.1.9.6.1.101.48.54.12.2',
  ouiAging: '1.3.6.1.4.1.9.6.1.101.48.54.12.6',
  ouiDescr: '1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.2',
  ouiRowStatus: '1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.3',
  portEnable: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.1',
  portVlanIdx: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.2',
  portSecure: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.3',
  portQos: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.5'
};
const VOICE_SCALARS = ['adminState', 'adminVid', 'autoVpt', 'autoDscp', 'ouiPriority', 'ouiRemark', 'ouiAging'].map((k) => VOICE[k] + '.0');
const LAG = {
  aggKey: '1.2.840.10006.300.43.1.1.1.1.6',
  portKey: '1.2.840.10006.300.43.1.2.1.1.4',
  portState: '1.2.840.10006.300.43.1.2.1.1.20'
};
const IFSET = {
  speed: '1.3.6.1.4.1.9.6.1.101.43.1.1.15',
  duplex: '1.3.6.1.4.1.9.6.1.101.43.1.1.3',
  autoneg: '1.3.6.1.4.1.9.6.1.101.43.1.1.16',
  flow: '1.3.6.1.4.1.9.6.1.101.43.1.1.14',
  mdix: '1.3.6.1.4.1.9.6.1.101.43.1.1.28',
  alias: '1.3.6.1.2.1.31.1.1.1.18'
};
// The port's switchport settings: joining a channel must leave them alone.
const PORT_SW = ['vlanSwitchPortModeCategory', 'vlanPortModeState', 'vlanAccessPortModeVlanId',
  'vlanTrunkPortModeNativeVlanId', 'vlanTrunkModeList1to1024', 'vlanTrunkModeList1025to2048',
  'vlanTrunkModeList2049to3072', 'vlanTrunkModeList3073to4094'];
const TEST_OUI = 'AC-DE-48';           // a private OUI, no real phone has it
const TEST_OUI_IDX = '172.222.72';

// The panel's SET verdict: HTTP ok, no error, no per-varbind error.
const setOk = (res) => !!(res && res.ok && !(res.body && res.body.error) && !((res.body && res.body.results) || []).some((v) => v.error));
const setErr = (res) => (res && res.body && (res.body.error || ((res.body.results || []).find((v) => v.error) || {}).error)) || (res && !res.ok ? 'HTTP ' + res.status : '');

async function main() {
  const server = await kit.startApp((app) => require('../routes/snmp')(app));
  const w = loadVlanWrites({ fetch: (p, init) => fetch(kit.base + p, init) });
  const s = { target: kit.target, host };
  const setR = (vbs) => w.snmpSetResult(s, vbs);

  const portObjects = Object.values(IFSET).map((o) => o + '.' + ifx)
    .concat([VOICE.portEnable, VOICE.portVlanIdx, VOICE.portSecure, VOICE.portQos].map((o) => o + '.' + ifx))
    .concat([LAG.portKey + '.' + ifx, LAG.portState + '.' + ifx])
    .concat(PORT_SW.map((n) => n + '.' + ifx));
  const SPEC = {
    objects: w.VLAN_LIST_OIDS.map((o) => o + '.0').concat(VOICE_SCALARS, portObjects),
    tables: [VLAN_NAME, VOICE.ouiRowStatus, LAG.portKey]
  };

  // ---- 1. read ----------------------------------------------------------------
  say('Switch ' + host + ', port ifIndex ' + ifx + '. Reading the current state.');
  // The management-VLAN guard reads the address table, as the page has it.
  s.health = { sviAddrs: (await walk(w.SVI_IP.ifIndex)).map((r) => ({ index: r.oid.slice(w.SVI_IP.ifIndex.length + 1), rsIpAdEntIfIndex: { value: String(r.value) } })) };

  // VLANs an earlier run left behind (named sbs-...), removed through the card's own delete.
  for (const r of await walk(VLAN_NAME)) {
    const v = Number(r.oid.split('.').pop()), nm = Buffer.isBuffer(r.value) ? r.value.toString('latin1') : '';
    if (!/^sbs-/.test(nm)) continue;
    const d = await w.deleteVlan(s, v);
    const gone = (await text(VLAN_NAME + '.' + v)) == null;
    check('remove VLAN ' + v + ' (' + nm + ') left by an earlier run', d.ok && gone, d.error || (gone ? '' : 'it still reads back'));
  }
  const before = await snapshot(SPEC);
  const resolved = (name) => require('../snmp-core').resolveOids([name])[0];
  const portSwOids = PORT_SW.map((n) => resolved(n + '.' + ifx));
  const ifName = (await text('1.3.6.1.2.1.31.1.1.1.1.' + ifx)) || (await text('1.3.6.1.2.1.2.2.1.2.' + ifx)) || ('ifIndex ' + ifx);
  const oper = await num('1.3.6.1.2.1.2.2.1.8.' + ifx);
  say('  port ' + ifName + ', link ' + (oper === 1 ? 'up' : 'down') + '; ' + Object.keys(before).length + ' objects recorded');
  if (!check('read the port and the VLAN list', Object.keys(before).length > 20, Object.keys(before).length + ' objects')) return kit.finish(server);
  if (oper === 1) say('  NOTE: the port has a link. Its speed test will bounce it.');

  // Test VLANs: the wanted ids, or the next free one above each.
  const vlanExists = async (v) => { const b = Math.floor((v - 1) / 1024); const h = await hex(w.VLAN_LIST_OIDS[b] + '.0'); return bitOf(h, ((v - 1) % 1024) + 1); };
  const testVlans = [];
  for (let v of WANT_VLANS) { while (v < 4094 && await vlanExists(v)) v++; testVlans.push(v); }
  say('  test VLANs: ' + testVlans.join(', '));
  const created = [];

  // ---- 2. VLANs ---------------------------------------------------------------
  await kit.section('VLANs: create and rename', async () => {
    for (const v of testVlans) {
      const block = Math.floor((v - 1) / 1024), pos = ((v - 1) % 1024) + 1;
      const listOid = w.VLAN_LIST_OIDS[block] + '.0';
      const h0 = await hex(listOid);
      const r = await w.createVlan(s, v, 'sbs-test-' + v);
      const h1 = await hex(listOid);
      const nm = await text(VLAN_NAME + '.' + v);
      if (r.ok) created.push(v);
      const want = w.setPortBit((h0 || '').padEnd(256, '0'), pos, true);
      check('create VLAN ' + v + ' named sbs-test-' + v, r.ok && bitOf(h1, pos) && nm === 'sbs-test-' + v,
        r.error || ('bit ' + bitOf(h1, pos) + ', name ' + JSON.stringify(nm)));
      check('VLAN ' + v + ': no other VLAN in that block changed', h1 === want, h1 === want ? '' : 'bitmap differs beyond VLAN ' + v);
      if (!r.ok) continue;
      let err = '';
      try { await w.snmpSet(s, { oid: 'dot1qVlanStaticName.' + v, type: 'OctetString', value: 'sbs-renamed-' + v }); } catch (e) { err = e.message; }
      const nm2 = await text(VLAN_NAME + '.' + v);
      check('rename VLAN ' + v, !err && nm2 === 'sbs-renamed-' + v, err || ('reads ' + JSON.stringify(nm2)));
    }
    // Two VLANs with one name: the first run's rename of the second VLAN to
    // the first one's name was refused (WrongValue).
    if (created.length === 2) {
      let err = '';
      try { await w.snmpSet(s, { oid: 'dot1qVlanStaticName.' + created[1], type: 'OctetString', value: 'sbs-renamed-' + created[0] }); } catch (e) { err = e.message; }
      const nm3 = await text(VLAN_NAME + '.' + created[1]);
      check('a name another VLAN already has is refused', !!err && nm3 === 'sbs-renamed-' + created[1], err ? 'refused: ' + err : 'accepted, reads ' + JSON.stringify(nm3));
    }
  });

  // ---- 3. voice VLAN ------------------------------------------------------------
  const scal = async (k) => num(VOICE[k] + '.0');
  async function scalarRoundTrip(label, k, nextOf) {
    const was = await scal(k);
    if (was == null) { say('SKIP ' + label + ': the switch does not report it'); return; }
    const to = nextOf(was);
    const r = await setR({ oid: VOICE[k] + '.0', type: 'Integer', value: to });
    const now = await scal(k);
    check(label + ' ' + was + ' -> ' + to, setOk(r) && now === to, setErr(r) || ('reads ' + now));
    const b = await setR({ oid: VOICE[k] + '.0', type: 'Integer', value: was });
    const now2 = await scal(k);
    check(label + ' back to ' + was, setOk(b) && now2 === was, setErr(b) || ('reads ' + now2));
  }
  // The card's mode change: two modes that are both on swap through Off.
  async function setVoiceMode(mode) {
    const cur = await scal('adminState');
    if (cur !== 0 && mode !== 0 && cur !== mode) {
      const r0 = await setR({ oid: VOICE.adminState + '.0', type: 'Integer', value: 0 });
      if (!setOk(r0)) return r0;
    }
    return setR({ oid: VOICE.adminState + '.0', type: 'Integer', value: mode });
  }

  await kit.section('Voice VLAN', async () => {
    const mode0 = await scal('adminState');
    say('  voice VLAN mode ' + mode0 + ', VLAN ' + (await scal('adminVid')));
    await scalarRoundTrip('voice CoS', 'autoVpt', (n) => (n === 7 ? 6 : n + 1));
    await scalarRoundTrip('voice DSCP', 'autoDscp', (n) => (n === 63 ? 62 : n + 1));
    await scalarRoundTrip('phone-maker CoS', 'ouiPriority', (n) => (n === 7 ? 6 : n + 1));
    await scalarRoundTrip('rewrite phone-maker CoS', 'ouiRemark', (n) => (n === 1 ? 2 : 1));
    await scalarRoundTrip('forget a phone after (minutes)', 'ouiAging', (n) => (n > 1 ? n - 1 : 2));

    // The voice VLAN itself, moved to a test VLAN and back.
    const vid0 = await scal('adminVid');
    if (created.length && vid0 != null) {
      const r = await setR({ oid: VOICE.adminVid + '.0', type: 'Integer', value: created[0] });
      const now = await scal('adminVid');
      check('voice VLAN ' + vid0 + ' -> ' + created[0], setOk(r) && now === created[0], setErr(r) || ('reads ' + now));
      if (now !== vid0) {
        const b = await setR({ oid: VOICE.adminVid + '.0', type: 'Integer', value: vid0 });
        const now2 = await scal('adminVid');
        check('voice VLAN back to ' + vid0, setOk(b) && now2 === vid0, setErr(b) || ('reads ' + now2));
      }
    } else say('SKIP the voice VLAN id: no test VLAN was made');

    // The mode, through Off as the card does.
    if (mode0 != null) {
      const other = mode0 === 2 ? 1 : 2;
      const r = await setVoiceMode(other);
      const now = await scal('adminState');
      check('voice mode ' + mode0 + ' -> ' + other, setOk(r) && now === other, setErr(r) || ('reads ' + now));

      // Phone-maker (OUI) mode: a phone maker added and deleted, and the
      // port's own voice VLAN on and off (the port editor's one-PDU row).
      const r3 = await setVoiceMode(3);
      const now3 = await scal('adminState');
      if (check('voice mode -> 3 (phone maker)', setOk(r3) && now3 === 3, setErr(r3) || ('reads ' + now3))) {
        const exists = await num(VOICE.ouiRowStatus + '.' + TEST_OUI_IDX);
        if (exists != null) say('SKIP adding phone maker ' + TEST_OUI + ': it is already listed');
        else {
          const a = await setR([{ oid: VOICE.ouiDescr + '.' + TEST_OUI_IDX, type: 'OctetString', value: 'sbs-test' },
            { oid: VOICE.ouiRowStatus + '.' + TEST_OUI_IDX, type: 'Integer', value: 4 }]);
          const st = await num(VOICE.ouiRowStatus + '.' + TEST_OUI_IDX);
          const ds = await text(VOICE.ouiDescr + '.' + TEST_OUI_IDX);
          check('add phone maker ' + TEST_OUI, setOk(a) && st === 1 && ds === 'sbs-test', setErr(a) || ('status ' + st + ', description ' + JSON.stringify(ds)));
          const d = await w.rowStatusDelete(s, VOICE.ouiRowStatus + '.' + TEST_OUI_IDX);
          const gone = (await num(VOICE.ouiRowStatus + '.' + TEST_OUI_IDX)) == null;
          check('delete phone maker ' + TEST_OUI, setOk(d) && gone, setErr(d) || (gone ? '' : 'it still reads back'));
        }

        const pe = await num(VOICE.portEnable + '.' + ifx);
        if (pe === 1) say('SKIP the port\'s voice VLAN: it is already on');
        else {
          const vid = await scal('adminVid');
          const on = await setR([
            { oid: VOICE.portVlanIdx + '.' + ifx, type: 'Gauge', value: vid },
            { oid: VOICE.portSecure + '.' + ifx, type: 'Integer', value: 2 },
            { oid: VOICE.portQos + '.' + ifx, type: 'Integer', value: (await num(VOICE.portQos + '.' + ifx)) === 2 ? 2 : 1 },
            { oid: VOICE.portEnable + '.' + ifx, type: 'Integer', value: 1 }]);
          const pe1 = await num(VOICE.portEnable + '.' + ifx);
          check('turn on the voice VLAN on ' + ifName, setOk(on) && pe1 === 1, setErr(on) || ('reads ' + pe1));
          const off = await setR({ oid: VOICE.portEnable + '.' + ifx, type: 'Integer', value: 2 });
          const pe2 = await num(VOICE.portEnable + '.' + ifx);
          check('turn off the voice VLAN on ' + ifName, setOk(off) && pe2 === 2, setErr(off) || ('reads ' + pe2));
        }
      }
      const back = await setVoiceMode(mode0);
      const nowB = await scal('adminState');
      check('voice mode back to ' + mode0, setOk(back) && nowB === mode0, setErr(back) || ('reads ' + nowB));
    }
  });

  // ---- 4. port channel ----------------------------------------------------------
  await kit.section('Port channel', async () => {
    const key0 = await num(LAG.portKey + '.' + ifx);
    if (key0 !== 0) { say('SKIP the port channel: ' + ifName + ' is already in one (key ' + key0 + ')'); return; }
    const aggs = (await walk(LAG.aggKey)).map((r) => Number(r.oid.split('.').pop()));
    const keys = (await walk(LAG.portKey)).map((r) => Number(r.value));
    const free = aggs.filter((a) => !keys.includes(a)).sort((a, b) => b - a)[0];
    if (!free) { say('SKIP the port channel: no free channel'); return; }
    say('  using channel ifIndex ' + free + ' (Po' + (free - Math.min(...aggs) + 1) + ')');
    const sw0 = await get(portSwOids);
    const state = async () => ({ key: await num(LAG.portKey + '.' + ifx), st: await hex(LAG.portState + '.' + ifx) });
    const join = (st) => [{ oid: LAG.portState + '.' + ifx, type: 'OctetString', valueHex: st }, { oid: LAG.portKey + '.' + ifx, type: 'Integer', value: free }];
    const leave = [{ oid: LAG.portState + '.' + ifx, type: 'OctetString', valueHex: '22' }, { oid: LAG.portKey + '.' + ifx, type: 'Integer', value: 0 }];

    const a = await setR(join('00'));
    let x = await state();
    check('add ' + ifName + ' to the channel, static', setOk(a) && x.key === free, setErr(a) || ('key ' + x.key + ', state ' + x.st));
    // Static to LACP: out, then back in with the LACP state (two phases).
    const p1 = await setR(leave);
    await wait(400);
    const p2 = await setR(join('a2'));
    x = await state();
    check('switch the channel to LACP', setOk(p1) && setOk(p2) && x.key === free && /^a2/i.test(x.st || ''), setErr(p1) || setErr(p2) || ('key ' + x.key + ', state ' + x.st));
    const c = await setR(leave);
    x = await state();
    check('take ' + ifName + ' out of the channel', setOk(c) && x.key === 0, setErr(c) || ('key ' + x.key + ', state ' + x.st));
    const sw1 = await get(portSwOids);
    const changed = PORT_SW.filter((n, i) => kit.enc(sw0[i].value) !== kit.enc(sw1[i].value));
    check('the port\'s VLAN settings are as before the channel', !changed.length, changed.join(', '));
    // The state it had before (a port that once left a channel can read 00).
    const st0 = before[resolved(LAG.portState + '.' + ifx)];
    if (st0 && Buffer.isBuffer(st0.value) && st0.value.toString('hex') !== (x.st || '')) {
      const r = await setR([{ oid: LAG.portState + '.' + ifx, type: 'OctetString', valueHex: st0.value.toString('hex') }, { oid: LAG.portKey + '.' + ifx, type: 'Integer', value: 0 }]);
      say('  put the actor state back to ' + st0.value.toString('hex') + ': ' + (setOk(r) ? 'accepted' : setErr(r)));
    }
  });

  // ---- 5. port settings ---------------------------------------------------------
  await kit.section('Port settings', async () => {
    const rd = async () => { const r = await get(Object.values(IFSET).map((o) => o + '.' + ifx)); const o = {}; Object.keys(IFSET).forEach((k, i) => { o[k] = r[i].error || r[i].value == null ? null : (k === 'alias' ? r[i].value.toString('utf8') : Number(r[i].value)); }); return o; };
    const st = await rd();
    say('  speed ' + st.speed + ', duplex ' + st.duplex + ', auto-negotiation ' + st.autoneg + ', flow ' + st.flow + ', MDI/MDIX ' + st.mdix + ', description ' + JSON.stringify(st.alias));
    const one = async (k, type, value) => { try { await w.snmpSet(s, { oid: IFSET[k] + '.' + ifx, type, value }); return ''; } catch (e) { return e.message || 'refused'; } };

    let e = await one('alias', 'OctetString', 'sbs-test description');
    let now = await rd();
    check('set the description', !e && now.alias === 'sbs-test description', e || ('reads ' + JSON.stringify(now.alias)));
    e = await one('alias', 'OctetString', st.alias);
    now = await rd();
    check('put the description back', !e && now.alias === st.alias, e || ('reads ' + JSON.stringify(now.alias)));

    // Every value the editor offers, and what each port of the switch holds.
    const flowAll = await walk(IFSET.flow);
    const counts = {}; for (const r of flowAll) counts[r.value] = (counts[r.value] || 0) + 1;
    say('  flow control on the switch\'s ports: ' + Object.entries(counts).map(([v, n]) => n + ' x ' + v).join(', '));
    // The switch refuses flow control auto (3) on a port that does not hold
    // it (SWITCH-NOTES, port settings), so the editor offers it only there.
    if (st.flow != null && st.flow !== 3) {
      e = await one('flow', 'Integer', 3);
      now = await rd();
      say('  flow control auto on a port without it: ' + (e || 'accepted, reads ' + now.flow));
      if (!e && now.flow !== st.flow) {
        e = await one('flow', 'Integer', st.flow);
        now = await rd();
        check('flow control back to ' + st.flow, !e && now.flow === st.flow, e || ('reads ' + now.flow));
      }
    }
    for (const [k, label, opts] of [['flow', 'flow control', st.flow === 3 ? [1, 2, 3] : [1, 2]], ['mdix', 'MDI/MDIX', [2, 1, 3]]]) {
      if (st[k] == null) { say('SKIP ' + label + ': not reported'); continue; }
      for (const to of opts.filter((v) => v !== st[k])) {
        e = await one(k, 'Integer', to);
        now = await rd();
        check(label + ' ' + st[k] + ' -> ' + to, !e && now[k] === to, e || ('reads ' + now[k]));
        if (now[k] === st[k]) continue;
        e = await one(k, 'Integer', st[k]);
        now = await rd();
        check(label + ' back to ' + st[k], !e && now[k] === st[k], e || ('reads ' + now[k]));
      }
    }

    // A fixed speed: the editor sets auto-negotiation off first, then speed, then duplex.
    if (st.autoneg == null) { say('SKIP speed: not reported'); return; }
    const steps = [];
    if (st.autoneg !== 2) steps.push(['autoneg', 2]);
    for (const sp of [100, 1000]) {
      for (const [k, v] of steps.concat([['speed', sp], ['duplex', 3]])) {
        e = await one(k, 'Integer', v);
        if (e) break;
      }
      steps.length = 0;
      await wait(1500);
      now = await rd();
      check('fixed speed ' + sp + ' Mb/s full duplex, auto-negotiation off', !e && now.autoneg === 2 && now.speed === sp && now.duplex === 3,
        e || ('reads auto-negotiation ' + now.autoneg + ', speed ' + now.speed + ', duplex ' + now.duplex));
    }
    // Back: speed and duplex while auto-negotiation is still off, then it.
    const refused = await putBack(before, ['speed', 'duplex', 'autoneg'].map((k) => resolved(IFSET[k] + '.' + ifx)));
    await wait(1500);
    now = await rd();
    check('speed, duplex and auto-negotiation back', !refused.length && now.speed === st.speed && now.duplex === st.duplex && now.autoneg === st.autoneg,
      refused.join('; ') || ('reads auto-negotiation ' + now.autoneg + ', speed ' + now.speed + ', duplex ' + now.duplex));
  });

  // ---- 6. delete the test VLANs, compare, put back ------------------------------
  await kit.section('VLANs: delete', async () => {
    for (const v of created.slice()) {
      const block = Math.floor((v - 1) / 1024), pos = ((v - 1) % 1024) + 1;
      const r = await w.deleteVlan(s, v);
      const h = await hex(w.VLAN_LIST_OIDS[block] + '.0');
      const nm = await text(VLAN_NAME + '.' + v);
      if (check('delete VLAN ' + v, r.ok && !bitOf(h, pos) && nm == null, r.error || ('bit ' + bitOf(h, pos) + ', name ' + JSON.stringify(nm)))) created.splice(created.indexOf(v), 1);
    }
  });

  await kit.section('Everything as it was', async () => {
    let after = await snapshot(SPEC);
    let diff = kit.differences(before, after);
    if (diff.length) {
      say('Differences, putting them back:');
      for (const d of diff) say('  ' + d);
      // Scalars and columns only (rows the test made were removed above).
      const order = VOICE_SCALARS.map(resolved).concat(Object.values(IFSET).map((o) => resolved(o + '.' + ifx)), portSwOids);
      const refused = await putBack(before, order.filter((o) => diff.some((d) => d.startsWith(o + ':'))));
      for (const r of refused) say('  refused: ' + r);
      await wait(1000);
      after = await snapshot(SPEC);
      diff = kit.differences(before, after);
    }
    for (const d of diff) say('  still differs: ' + d);
    check(diff.length ? 'NOT RESTORED' : 'RESTORED OK', !diff.length, diff.length + ' difference(s)');
  });
  kit.finish(server);
}

main().catch((e) => { console.error(e); process.exit(1); });
