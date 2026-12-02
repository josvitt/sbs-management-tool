'use strict';

/**
 * Supervised write test for sign-in and reporting settings on a test switch:
 * RADIUS and TACACS+ servers, 802.1X (switch-wide and on one port), SNMP
 * communities and the syslog collector. Every change is put back, and
 * nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-aaa.js <address> [port ifIndex] [results folder]
 *
 * The port (default 4) should have nothing plugged in.
 *
 *   1. Reads everything it will touch.
 *   2. RADIUS: a server at 192.0.2.81 (TEST-NET, never answers) added with
 *      its own key, edited, deleted; then added with the global key and
 *      deleted. TACACS+ the same at 192.0.2.82.
 *   3. 802.1X for the switch: the guest VLAN and its timeout, then the
 *      "More 802.1X settings" form (traps and MAC authentication) as one
 *      SET, each put back. Port-based sign-in is turned off and on only
 *      when no port that asks devices to sign in has a link, so nobody is
 *      cut off.
 *   4. 802.1X on the port: port control, devices on the port (through
 *      force-authorized, as the editor does), the sign-in methods, and the
 *      port's guest VLAN, each put back.
 *   5. SNMP community: a throwaway read-only community added; it must read
 *      and must not write. Changed to read-write; it must then write (the
 *      contact, set to what it already is). Deleted; every SNMP table must
 *      be as before.
 *   6. Syslog: a collector at 192.0.2.83 (TEST-NET) added through the app's
 *      own module, read back, and removed.
 *   7. Compares everything with step 1, puts back anything that still
 *      differs, and ends with RESTORED OK or NOT RESTORED.
 *
 * Writes go through the app's own routes on 127.0.0.1 (and its syslog
 * module); the 802.1X varbinds are the ones public/src/07-ports.js and
 * 09-aaa.js send. No community or key is written to the results file.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const crypto = require('crypto');
const snmp = require('net-snmp');
const { createKit, bitOf } = require('./lib/switch-test-kit');
const { loadVlanWrites } = require('./lib/browser-writes');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const ifx = /^\d+$/.test(args[1] || '') ? Number(args[1]) : 4;
const outDir = /^\d+$/.test(args[1] || '') ? (args[2] || null) : (args[1] || null);
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-aaa.js <address> [port ifIndex] [results folder]');
  process.exit(2);
}

const kit = createKit({ name: 'aaa', host, community, outDir });
const { say, check, wait, get, walk, num, hex, text, snapshot, putBack, post } = kit;
const core = require('../snmp-core');
const aaa = require('../aaa');
const syslogConfig = require('../syslog-config');

const RAD_IP = '192.0.2.81', TAC_IP = '192.0.2.82', LOG_IP = '192.0.2.83';
const D1X = {
  sysAuth: '1.0.8802.1.1.1.1.1.1.0',
  guestVid: '1.3.6.1.4.1.9.6.1.101.95.4.0',
  guestPorts: '1.3.6.1.4.1.9.6.1.101.95.5.0',
  guestTime: '1.3.6.1.4.1.9.6.1.101.95.19.0',
  succ: '1.3.6.1.4.1.9.6.1.101.95.26.0',
  fail: '1.3.6.1.4.1.9.6.1.101.95.27.0',
  suppSucc: '1.3.6.1.4.1.9.6.1.101.95.29.0',
  suppFail: '1.3.6.1.4.1.9.6.1.101.95.30.0',
  webQuiet: '1.3.6.1.4.1.9.6.1.101.95.25.0',
  eap: '1.3.6.1.4.1.9.6.1.101.95.35.0',
  groupSize: '1.3.6.1.4.1.9.6.1.101.95.36.0',
  separator: '1.3.6.1.4.1.9.6.1.101.95.37.0',
  lowercase: '1.3.6.1.4.1.9.6.1.101.95.38.0'
};
const PORT = {
  control: '1.0.8802.1.1.1.1.2.1.1.6',          // dot1xAuthAuthControlledPortControl
  hostMode: '1.3.6.1.4.1.9.6.1.101.43.1.1.30',  // swIfHostMode
  method: '1.3.6.1.4.1.9.6.1.101.95.10.1.1'      // rldot1xAuthenticationPortMethod
};
const SNMP_TABLES = {
  community: '1.3.6.1.6.3.18.1.1.1', s2g: '1.3.6.1.6.3.16.1.2.1', access: '1.3.6.1.6.3.16.1.4.1',
  targetAddr: '1.3.6.1.6.3.12.1.2.1', targetAddrExt: '1.3.6.1.6.3.18.1.2.1'
};
const SYS_CONTACT = '1.3.6.1.2.1.1.4.0';

const setOk = (res) => !!(res && res.ok && !(res.body && res.body.error) && !((res.body && res.body.results) || []).some((v) => v.error));
const setErr = (res) => (res && res.body && (res.body.error || ((res.body.results || []).find((v) => v.error) || {}).error)) || (res && !res.ok ? 'HTTP ' + res.status : '');

// One GET or SET with another community, for the community test.
function asCommunity(comm, op, varbinds) {
  return new Promise((resolve) => {
    const s = core.buildSnmpSession(Object.assign({}, kit.target, { community: comm, timeout: 2500, retries: 0 }));
    s.on('error', () => {});
    const done = (err, vbs) => {
      s.close();
      if (err) return resolve({ error: err.message });
      const bad = (vbs || []).find((v) => snmp.isVarbindError(v));
      resolve(bad ? { error: snmp.varbindError(bad) } : { vbs });
    };
    if (op === 'get') s.get(varbinds, done); else s.set(varbinds, done);
  });
}

async function main() {
  const server = await kit.startApp((app) => {
    require('../routes/snmp')(app);
    require('../routes/aaa')(app);
    require('../routes/snmp-config')(app);
  });
  const w = loadVlanWrites({ fetch: (p, init) => fetch(kit.base + p, init) });
  const s = { target: kit.target, host };
  const setR = (vbs) => w.snmpSetResult(s, vbs);

  const radIdx = (ip) => aaa.radiusIndex(ip, 1812, 1813);
  const radCol = (c, ip) => aaa.RADIUS + '.' + c + '.' + radIdx(ip);
  const tacCol = (c, ip) => aaa.TACACS + '.' + c + '.' + aaa.tacacsIndex(ip);
  const SPEC = {
    objects: Object.values(D1X).concat(Object.values(PORT).map((o) => o + '.' + ifx), [SYS_CONTACT, '1.3.6.1.4.1.9.6.1.101.82.2.1.0']),
    tables: [aaa.RADIUS + '.13', aaa.TACACS + '.12'].concat(Object.values(SNMP_TABLES), syslogConfig.TABLES.map((t) => t.entry))
  };

  // ---- 1. read ----------------------------------------------------------------
  say('Switch ' + host + ', port ifIndex ' + ifx + '. Reading the current state.');
  const before = await snapshot(SPEC);
  const ifName = (await text('1.3.6.1.2.1.31.1.1.1.1.' + ifx)) || (await text('1.3.6.1.2.1.2.2.1.2.' + ifx)) || ('ifIndex ' + ifx);
  if (!check('read the switch', Object.keys(before).length > 20, Object.keys(before).length + ' objects')) return kit.finish(server);
  for (const ip of [RAD_IP, TAC_IP]) {
    if (before[radCol(13, ip)] || before[tacCol(12, ip)]) { say('A test server at ' + ip + ' is already on the switch. Remove it first.'); return kit.finish(server); }
  }

  // ---- 2. RADIUS and TACACS+ ----------------------------------------------------
  await kit.section('RADIUS server', async () => {
    const key = 'sbs-' + crypto.randomBytes(6).toString('hex');
    const row = async () => { const r = await get([7, 8, 12, 13, 14, 5].map((c) => radCol(c, RAD_IP))); return { deadtime: r[0].value, useGlobal: r[1].value, priority: r[2].value, status: r[3].value, usage: r[4].value, timeout: r[5].value }; };
    let r = await post('/api/aaa/radius', { address: RAD_IP, edit: false, priority: 9, timeout: 3, useGlobalKey: false, key, confirm: true, authPort: 1812, acctPort: 1813, usage: '802.1X' });
    let x = await row();
    check('add RADIUS server ' + RAD_IP + ' with its own key', r.httpOk && r.ok && x.status === 1 && x.priority === 9 && x.usage === 2 && x.useGlobal === 2 && x.timeout === 3,
      r.error || JSON.stringify(x));
    r = await post('/api/aaa/radius', { address: RAD_IP, edit: true, priority: 8, timeout: 4, useGlobalKey: false, confirm: true, authPort: 1812, acctPort: 1813, usage: 'all' });
    x = await row();
    check('edit it: priority 8, timeout 4, used for all', r.httpOk && r.ok && x.status === 1 && x.priority === 8 && x.timeout === 4 && x.usage === 3, r.error || JSON.stringify(x));
    r = await post('/api/aaa/radius/delete', { address: RAD_IP, authPort: 1812, acctPort: 1813 });
    x = await row();
    check('delete it', r.httpOk && r.ok && x.status == null, r.error || (x.status == null ? '' : 'it still reads back'));
    r = await post('/api/aaa/radius', { address: RAD_IP, edit: false, priority: 9, useGlobalKey: true, authPort: 1812, acctPort: 1813, usage: 'login' });
    x = await row();
    check('add it with the global key', r.httpOk && r.ok && x.status === 1 && x.useGlobal === 1 && x.usage === 1, r.error || JSON.stringify(x));
    r = await post('/api/aaa/radius/delete', { address: RAD_IP, authPort: 1812, acctPort: 1813 });
    x = await row();
    check('delete it again', r.httpOk && r.ok && x.status == null, r.error || (x.status == null ? '' : 'it still reads back'));
  });

  await kit.section('TACACS+ server', async () => {
    const key = 'sbs-' + crypto.randomBytes(6).toString('hex');
    const row = async () => { const r = await get([3, 6, 7, 11, 12].map((c) => tacCol(c, TAC_IP))); return { port: r[0].value, timeout: r[1].value, useGlobal: r[2].value, priority: r[3].value, status: r[4].value }; };
    let r = await post('/api/aaa/tacacs', { address: TAC_IP, edit: false, priority: 7, timeout: 5, useGlobalKey: false, key, confirm: true, port: 49 });
    let x = await row();
    check('add TACACS+ server ' + TAC_IP + ' with its own key', r.httpOk && r.ok && x.status === 1 && x.priority === 7 && x.timeout === 5 && x.port === 49 && x.useGlobal === 2, r.error || JSON.stringify(x));
    r = await post('/api/aaa/tacacs', { address: TAC_IP, edit: true, priority: 6, timeout: 6, useGlobalKey: false, confirm: true, port: 4949 });
    x = await row();
    check('edit it: priority 6, timeout 6, port 4949', r.httpOk && r.ok && x.status === 1 && x.priority === 6 && x.timeout === 6 && x.port === 4949, r.error || JSON.stringify(x));
    r = await post('/api/aaa/tacacs/delete', { address: TAC_IP });
    x = await row();
    check('delete it', r.httpOk && r.ok && x.status == null, r.error || (x.status == null ? '' : 'it still reads back'));
    r = await post('/api/aaa/tacacs', { address: TAC_IP, edit: false, priority: 7, useGlobalKey: true, port: 49 });
    x = await row();
    check('add it with the global key', r.httpOk && r.ok && x.status === 1 && x.useGlobal === 1, r.error || JSON.stringify(x));
    r = await post('/api/aaa/tacacs/delete', { address: TAC_IP });
    x = await row();
    check('delete it again', r.httpOk && r.ok && x.status == null, r.error || (x.status == null ? '' : 'it still reads back'));
  });

  // ---- 3. 802.1X for the switch -------------------------------------------------
  async function roundTrip(label, oid, type, to) {
    const was = await num(oid);
    if (was == null) { say('SKIP ' + label + ': not reported'); return; }
    if (to === was) { say('SKIP ' + label + ': already ' + to); return; }
    const r = await setR({ oid, type, value: to });
    const now = await num(oid);
    check(label + ' ' + was + ' -> ' + to, setOk(r) && now === to, setErr(r) || ('reads ' + now));
    const b = await setR({ oid, type, value: was });
    const now2 = await num(oid);
    check(label + ' back to ' + was, setOk(b) && now2 === was, setErr(b) || ('reads ' + now2));
  }

  await kit.section('802.1X for the switch', async () => {
    // The guest VLAN: another VLAN that exists (Gauge, as the card sends it).
    const vlans = (await walk('1.3.6.1.2.1.17.7.1.4.3.1.1')).map((r) => Number(r.oid.split('.').pop())).filter((v) => v > 1);
    const voice = await num('1.3.6.1.4.1.9.6.1.101.48.54.8.0');
    const g0 = await num(D1X.guestVid);
    const gTo = g0 === 0 ? vlans.find((v) => v !== voice) : 0;
    if (gTo != null) await roundTrip('guest VLAN', D1X.guestVid, 'Gauge', gTo);
    const t0 = await num(D1X.guestTime);
    await roundTrip('guest VLAN timeout', D1X.guestTime, 'Integer', t0 === 30 ? 60 : 30);

    // "More 802.1X settings": everything the form changed, in one SET.
    const cur = {};
    for (const k of ['succ', 'fail', 'suppSucc', 'suppFail', 'webQuiet', 'eap', 'groupSize', 'separator', 'lowercase']) cur[k] = await num(D1X[k]);
    const flip = (v) => (v === 1 ? 2 : 1);
    const to = {
      succ: cur.succ === 7 ? 1 : 7, fail: cur.fail === 3 ? 1 : 3, suppSucc: flip(cur.suppSucc), suppFail: flip(cur.suppFail),
      webQuiet: flip(cur.webQuiet), eap: flip(cur.eap), groupSize: cur.groupSize === 2 ? 4 : 2,
      separator: cur.separator === 1 ? 3 : 1, lowercase: flip(cur.lowercase)
    };
    const keys = Object.keys(to).filter((k) => cur[k] != null);
    const r = await setR(keys.map((k) => ({ oid: D1X[k], type: 'Integer', value: to[k] })));
    const now = {}; for (const k of keys) now[k] = await num(D1X[k]);
    const wrong = keys.filter((k) => now[k] !== to[k]);
    check('the More 802.1X settings form (' + keys.length + ' settings, one SET)', setOk(r) && !wrong.length, setErr(r) || wrong.map((k) => k + ' reads ' + now[k] + ', sent ' + to[k]).join('; '));
    const b = await setR(keys.map((k) => ({ oid: D1X[k], type: 'Integer', value: cur[k] })));
    const now2 = {}; for (const k of keys) now2[k] = await num(D1X[k]);
    const wrong2 = keys.filter((k) => now2[k] !== cur[k]);
    check('the More 802.1X settings back', setOk(b) && !wrong2.length, setErr(b) || wrong2.map((k) => k + ' reads ' + now2[k]).join('; '));

    // On and off for the whole switch, only when nobody can be cut off.
    const ctl = await walk(PORT.control);
    const askPorts = ctl.filter((x) => Number(x.value) === 2).map((x) => Number(x.oid.split('.').pop()));
    const live = [];
    for (const p of askPorts) if ((await num('1.3.6.1.2.1.2.2.1.8.' + p)) === 1) live.push(p);
    if (live.length) say('SKIP turning 802.1X off and on: ports ' + live.join(', ') + ' ask devices to sign in and have a link');
    else await roundTrip('port-based sign-in', D1X.sysAuth, 'Integer', (await num(D1X.sysAuth)) === 1 ? 2 : 1);
  });

  // ---- 4. 802.1X on the port ------------------------------------------------------
  await kit.section('802.1X on ' + ifName, async () => {
    const ctlOid = PORT.control + '.' + ifx, hmOid = PORT.hostMode + '.' + ifx, mOid = PORT.method + '.' + ifx;
    const c0 = await num(ctlOid), h0 = await num(hmOid), m0 = await num(mOid);
    say('  port control ' + c0 + ', devices ' + h0 + ', methods ' + m0);
    if (c0 == null) { say('SKIP: the port reports no 802.1X'); return; }
    await roundTrip('port control', ctlOid, 'Integer', c0 === 2 ? 3 : 2);
    // Devices on the port: the editor goes through force-authorized (3).
    const editorHostMode = async (hm) => {
      const c = await num(ctlOid);
      const out = [];
      if (c !== 3) out.push(await setR({ oid: ctlOid, type: 'Integer', value: 3 }));
      out.push(await setR({ oid: hmOid, type: 'Integer', value: hm }));
      if (c !== 3) out.push(await setR({ oid: ctlOid, type: 'Integer', value: c }));
      return out.find((x) => !setOk(x)) || out[out.length - 1];
    };
    if (h0 != null) {
      const hTo = h0 === 3 ? 2 : 3;
      let r = await editorHostMode(hTo);
      let h = await num(hmOid), c = await num(ctlOid);
      check('devices on the port ' + h0 + ' -> ' + hTo, setOk(r) && h === hTo && c === c0, setErr(r) || ('reads ' + h + ', control ' + c));
      r = await editorHostMode(h0);
      h = await num(hmOid); c = await num(ctlOid);
      check('devices on the port back to ' + h0, setOk(r) && h === h0 && c === c0, setErr(r) || ('reads ' + h + ', control ' + c));
    }
    if (m0 != null) await roundTrip('sign-in methods', mOid, 'Integer', m0 === 2 ? 1 : 2);

    // The port's guest VLAN: its bit in the switch-wide bitmap.
    const g0 = await hex(D1X.guestPorts);
    if (g0 == null) { say('SKIP the port\'s guest VLAN: not reported'); return; }
    const was = bitOf(g0, ifx);
    const r = await setR({ oid: D1X.guestPorts, type: 'OctetString', valueHex: w.setPortBit(g0, ifx, !was) });
    const g1 = await hex(D1X.guestPorts);
    check('guest VLAN on ' + ifName + ' ' + (was ? 'off' : 'on'), setOk(r) && bitOf(g1, ifx) === !was && g1 === w.setPortBit(g0, ifx, !was), setErr(r) || ('reads ' + bitOf(g1, ifx)));
    const b = await setR({ oid: D1X.guestPorts, type: 'OctetString', valueHex: g0 });
    const g2 = await hex(D1X.guestPorts);
    check('guest VLAN on ' + ifName + ' back', setOk(b) && g2 === g0, setErr(b) || (g2 === g0 ? '' : 'bitmap differs'));
  });

  // ---- 5. SNMP community ----------------------------------------------------------
  await kit.section('SNMP community', async () => {
    const name = 'sbstest' + crypto.randomBytes(3).toString('hex');
    const tables0 = await snapshot({ tables: Object.values(SNMP_TABLES) });
    const list = async () => ((await post('/api/snmp-config/communities')).communities || []);
    const contact = await get([SYS_CONTACT]);
    const contactVb = [{ oid: SYS_CONTACT, type: snmp.ObjectType.OctetString, value: contact[0].value }];

    const add = await post('/api/snmp-config/community-add-apply', { cfg: { community: name, access: 'read-only' } });
    const steps = ((add.applied && add.applied.log) || []).map((l) => l.title.replace(/ \(.*$/, '') + ': ' + l.detail);
    for (const l of steps) say('  ' + l);
    let row = (await list()).find((c) => c.community === name);
    check('add a read-only community', add.httpOk && add.applied && add.applied.ok && row && row.access === 'read-only', add.error || (row ? 'listed as ' + row.access : 'not listed'));
    if (!row && !(add.applied && add.applied.ok)) return;
    await wait(1000);
    let g = await asCommunity(name, 'get', ['1.3.6.1.2.1.1.5.0']);
    check('it can read', !g.error, g.error);
    let st = await asCommunity(name, 'set', contactVb);
    check('it cannot write', !!st.error, st.error ? 'refused: ' + st.error : 'a SET was accepted');

    const mod = await post('/api/snmp-config/community-modify-apply', { cfg: { community: name, access: 'read-write' } });
    for (const l of ((mod.applied && mod.applied.log) || [])) say('  ' + l.title.replace(/ \(.*$/, '') + ': ' + l.detail);
    row = (await list()).find((c) => c.community === name);
    const modTook = !!(mod.applied && mod.applied.log && mod.applied.log.every((l) => /accepted/.test(l.detail)));
    check('change it to read-write', mod.httpOk && modTook && row && row.access === 'read-write', mod.error || (row ? 'listed as ' + row.access : 'not listed') + (modTook ? '' : ', the switch skipped the access row'));
    await wait(1000);
    st = await asCommunity(name, 'set', contactVb);
    check('it can now write', !st.error, st.error);

    row = (await list()).find((c) => c.community === name);
    const del = row ? await post('/api/snmp-config/community-delete-apply', { key: row.key }) : { error: 'not listed' };
    for (const l of ((del.applied && del.applied.log) || [])) say('  ' + l.title.replace(/ \(.*$/, '') + ': ' + l.detail);
    row = (await list()).find((c) => c.community === name);
    check('delete it', del.httpOk && del.applied && del.applied.ok && !row, del.error || (row ? 'still listed' : ''));
    g = await asCommunity(name, 'get', ['1.3.6.1.2.1.1.5.0']);
    check('it can no longer read', !!g.error, g.error ? '' : 'it still reads');
    const tables1 = await snapshot({ tables: Object.values(SNMP_TABLES) });
    const diff = kit.differences(tables0, tables1);
    for (const d of diff) say('  left behind: ' + d);
    check('the SNMP tables are as before', !diff.length, diff.length + ' row(s) differ');
  });

  // ---- 6. syslog collector --------------------------------------------------------
  await kit.section('Syslog collector', async () => {
    const build = () => core.buildSnmpSession(kit.target);
    const info0 = await syslogConfig.readCollectors(build, {});
    say('  ' + info0.collectors.length + ' collector(s): ' + (info0.tablesSeen.join(', ') || 'none') + '; logging ' + (info0.globalEnabled === null ? 'not reported' : info0.globalEnabled ? 'on' : 'off'));
    if (info0.collectors.some((c) => c.address === LOG_IP)) { say('SKIP: ' + LOG_IP + ' is already a collector'); return; }
    let added = null, err = '';
    try { added = await syslogConfig.addCollector(build, { host, address: LOG_IP, port: 5514, severity: 4 }); } catch (e) { err = e.message; }
    const info1 = await syslogConfig.readCollectors(build, {});
    const row = info1.collectors.find((c) => c.address === LOG_IP);
    check('add collector ' + LOG_IP + ':5514' + (added ? ' (' + added.table + ', ' + added.method + ')' : ''), !!added && !!row && (row.udpPort === undefined || row.udpPort === 5514),
      err || (row ? JSON.stringify(row) : 'it does not read back'));
    if (row && row.severity !== undefined) check('its level is warning', row.severity === 4, 'reads ' + row.severity);
    const target = row || added;
    if (target) {
      let rerr = '';
      try { await syslogConfig.removeCollector(build, target.index, target.table); } catch (e) { rerr = e.message; }
      const info2 = await syslogConfig.readCollectors(build, {});
      const left = info2.collectors.some((c) => c.address === LOG_IP);
      check('remove it', !rerr && !left, rerr || (left ? 'it still reads back' : ''));
    }
    if (added && added.enabledNow) {
      const refused = await putBack(before, ['1.3.6.1.4.1.9.6.1.101.82.2.1.0']);
      check('logging switched back off, as it was', !refused.length, refused.join('; '));
    }
  });

  // ---- 7. compare and put back ----------------------------------------------------
  await kit.section('Everything as it was', async () => {
    let after = await snapshot(SPEC);
    let diff = kit.differences(before, after);
    if (diff.length) {
      say('Differences, putting them back:');
      for (const d of diff) say('  ' + d);
      const order = Object.values(D1X).concat(Object.values(PORT).map((o) => o + '.' + ifx));
      const refused = await putBack(before, order.filter((o) => diff.some((d) => d.startsWith(o + ':'))));
      for (const x of refused) say('  refused: ' + x);
      // Rows the test made and could not remove.
      for (const [base, idx] of [[aaa.RADIUS + '.13', radIdx(RAD_IP)], [aaa.TACACS + '.12', aaa.tacacsIndex(TAC_IP)]]) {
        if (after[base + '.' + idx]) await setR({ oid: base + '.' + idx, type: 'Integer', value: 6 });
      }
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
