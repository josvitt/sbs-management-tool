'use strict';

/**
 * Probe: how a Cisco C1200/C1300 encodes summer time, the management access
 * list and per-VLAN spanning tree, and which SNMP forms write them.
 *
 *   node scripts/probe-half-built.js <switch address> [--only=dst,mng,pvst]
 *
 * For each area it first has the switch make a reference setting itself (a
 * few configuration lines merged into the RUNNING configuration over TFTP,
 * the same as typing them at the CLI), decodes the rows the switch made byte
 * for byte, then tries the SNMP forms that should make the same setting and
 * reads each back, and puts everything back. Never saves the configuration
 * (no copy to startup), so a reload would also undo anything left.
 *
 * Touched, then removed:
 *   summer time (put back to what it was), management access lists
 *   sbsp-cli, sbsp-snmp, sbsp-all (TEST-NET addresses only), the
 *   spanning-tree priority of VLAN 1 (set to its current value, then +4096
 *   for a moment) and the per-VLAN cost and priority of gi1/0/4.
 * The management access list sbsp-all permits everything; it is made the
 * active list for a few seconds to prove activation. Before that a reboot is
 * scheduled 20 minutes out as a safety net (it is cancelled straight after),
 * so a lock-out would undo itself.
 *
 * --only=pvst2 works on per-VLAN rows the switch made itself (set on its web
 * page first): changes them, makes and removes a row, and puts them back.
 *
 * --only=pvst3 makes, changes and removes per-VLAN rows for VLAN 10 and
 * gi1/0/4 in VLAN 10.
 *
 * --only=...,restore also runs the config-restore test (writes startup, then
 * puts it back; Joe approved one run on 1 Dec 2026).
 *
 * Community from SBS_COMM; it is never printed. Last line: CLEAN or NOT CLEAN.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const path = require('path');
const crypto = require('crypto');
const root = path.resolve(__dirname, '..');
const snmp = require(path.join(root, 'node_modules', 'net-snmp'));
const core = require(path.join(root, 'snmp-core'));
const tftp = require(path.join(root, 'tftp'));
const configFetch = require(path.join(root, 'config-fetch'));

const args = process.argv.slice(2);
const host = args.find((a) => !a.startsWith('--'));
const onlyArg = (args.find((a) => a.startsWith('--only=')) || '').slice(7);
const only = onlyArg ? onlyArg.split(',') : ['dst', 'mng', 'pvst'];
// 'restore' writes the startup configuration and runs only when named:
// --only=dst,mng,pvst,restore (Joe's OK of 1 Dec 2026 for one test).
const community = process.env.SBS_COMM;
if (!host || !community) { console.error('Usage: SBS_COMM=<community> node scripts/probe-half-built.js <address> [--only=dst,mng,pvst]'); process.exit(2); }
const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
const session = () => core.buildSnmpSession(target);
const sess = session();
const tftpPort = Number(process.env.TFTP_PORT) || undefined;

const OT = snmp.ObjectType;
const V = '1.3.6.1.4.1.9.6.1.101';
const TIME = V + '.92.1';
const DST = { mode: TIME + '.8.0', start: TIME + '.9.0', end: TIME + '.10.0', offset: TIME + '.11.0', code: TIME + '.12.0',
  zone: TIME + '.6.0', zoneCode: TIME + '.7.0', total: TIME + '.13.0', name: TIME + '.14.0' };
const TZ_TABLE = TIME + '.15.1';
const MNG = V + '.89';
const MNG_S = { enable: MNG + '.2.0', active: MNG + '.3.0', audit: MNG + '.5.0', dflt: MNG + '.7.0' };
const MNG_INET = MNG + '.6.1';
const MNG_V4 = MNG + '.4.1';
const PVST_VLAN = V + '.57.9.1.1';
const PVST_PORT = V + '.57.9.3.1';
const PVST_OPER = V + '.57.9.2.1';
const STP_VLAN_PORT = V + '.57.2.7.1';
const REBOOT_DELAY = V + '.1.10.0';
const NO_REBOOT = 4294967295;
const SYS_NAME = '1.3.6.1.2.1.1.5.0';
const COPY = V + '.87.2.1';
const RS = { active: 1, createAndGo: 4, createAndWait: 5, destroy: 6 };

const out = [];
function say(m) { const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + m; out.push(l); console.log(l); }
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const TYPE_NAME = Object.fromEntries(Object.entries(OT).map(([k, v]) => [v, k]));
function show(vb) {
  if (!vb) return '(none)';
  if (snmp.isVarbindError(vb)) return snmp.varbindError(vb);
  const v = vb.value;
  const t = TYPE_NAME[vb.type] || vb.type;
  if (Buffer.isBuffer(v)) {
    const printable = v.length && /^[\x20-\x7e]*$/.test(v.toString('latin1'));
    return t + ' ' + (v.length ? v.toString('hex') : '(empty)') + ' [' + v.length + ' bytes]' + (printable ? ' "' + v.toString('latin1') + '"' : '');
  }
  return t + ' ' + v;
}
const idxStr = (s) => s.length + '.' + Array.from(Buffer.from(s)).join('.');

function get(oids) {
  return new Promise((resolve) => sess.get(oids, (e, vbs) => resolve(e ? oids.map((o) => ({ oid: o, type: OT.NoSuchObject, error: e.message })) : vbs)));
}
async function getMap(obj) {
  const keys = Object.keys(obj);
  const vbs = await get(keys.map((k) => obj[k]));
  const m = {};
  keys.forEach((k, i) => { m[k] = vbs[i]; });
  return m;
}
function set(vbs) {
  return new Promise((resolve) => sess.set(vbs, (e, res) => {
    if (e) return resolve({ ok: false, err: e.message });
    const bad = (res || []).find((vb) => snmp.isVarbindError(vb));
    resolve(bad ? { ok: false, err: snmp.varbindError(bad) } : { ok: true });
  }));
}
function walk(base, max) {
  return new Promise((resolve) => {
    const rows = [];
    sess.subtree(base, 20, (vbs) => {
      for (const vb of vbs) { if (!snmp.isVarbindError(vb)) rows.push(vb); }
      if (rows.length >= (max || 500)) return true;
    }, (e) => resolve({ rows, err: e ? e.message : null }));
  });
}
const I = (oid, value) => ({ oid, type: OT.Integer, value });
const G = (oid, value) => ({ oid, type: OT.Gauge, value });
const S = (oid, value) => ({ oid, type: OT.OctetString, value: Buffer.isBuffer(value) ? value : Buffer.from(String(value), 'latin1') });
const IP = (oid, value) => ({ oid, type: OT.IpAddress, value });

async function tryForm(label, steps) {
  for (let i = 0; i < steps.length; i++) {
    const r = await set(steps[i]);
    if (!r.ok) { say('  form "' + label + '": step ' + (i + 1) + ' refused: ' + r.err); return false; }
  }
  say('  form "' + label + '": accepted');
  return true;
}

// ---- configuration text ----------------------------------------------------
async function running() {
  let r;
  try { r = await configFetch.fetchConfig(session, { host, kind: 'running', tftpPort, timeoutMs: 30000 }); }
  catch (e) { say('  reading running stalled (' + e.message.slice(0, 60) + '); once more'); await wait(3000); r = await configFetch.fetchConfig(session, { host, kind: 'running', tftpPort }); }
  return r.text.replace(/\r\n?/g, '\n');
}
/** Lines of a configuration that belong to the areas probed, as text. */
function areaLines(text, re) {
  const lines = text.split('\n');
  const keep = [];
  let block = null;
  for (const l of lines) {
    if (/^\S/.test(l)) block = l;
    if (re.test(l)) keep.push((block && block !== l && /^\s/.test(l) ? block.trim() + ' > ' : '') + l.trim());
  }
  return keep;
}
const AREA = {
  restore: /^$/,
  dst: /^clock /,
  mng: /^(management |\s*(permit|deny)\b)/,
  pvst: /spanning-tree/,
  pvst2: /spanning-tree/,
  pvst3: /spanning-tree/
};

/** Merge configuration lines into the running configuration over TFTP. */
async function merge(text) {
  const port = await tftp.start(tftpPort);
  const localIp = await configFetch.localAddressFor(host);
  const fileName = 'probe-' + Date.now().toString(36) + '-' + crypto.randomBytes(6).toString('hex') + '.cfg';
  tftp.offer(fileName, Buffer.from(text.replace(/\n/g, '\r\n') + '\r\n', 'utf8'), 180000);
  const C = configFetch.COPY_COL;
  try {
    for (const srcType of [1, 2]) {
      const index = Math.floor(Math.random() * 900) + 100;
      const cols = [
        I(COPY + '.' + C.sourceLocation + '.' + index, 3),
        IP(COPY + '.' + C.sourceIp + '.' + index, localIp),
        S(COPY + '.' + C.sourceFileName + '.' + index, fileName),
        I(COPY + '.' + C.sourceFileType + '.' + index, srcType),
        I(COPY + '.' + C.destLocation + '.' + index, 1),
        I(COPY + '.' + C.destUnit + '.' + index, 1),
        I(COPY + '.' + C.destFileType + '.' + index, 2),
        I(COPY + '.' + C.rowStatus + '.' + index, RS.createAndGo)
      ];
      const r = await set(cols);
      if (!r.ok) { say('  merge: copy row (source type ' + srcType + ') refused: ' + r.err); continue; }
      // A few lines merge so fast the copy row is gone before the first
      // poll, so the file having been read decides; then the switch is given
      // a moment to apply it.
      const done = await configFetch.awaitCopyCompletion({ session: sess, index, donePredicate: () => tftp.wasServed(fileName), ceilingMs: 30000, pollMs: 500 });
      await wait(3000);
      const st = await get([COPY + '.' + C.operationState + '.' + index]);
      await set([I(COPY + '.' + C.rowStatus + '.' + index, RS.destroy)]);
      const served = tftp.wasServed(fileName);
      say('  merge: file ' + (served ? 'read' : 'NOT read') + ' (' + done.via + ', row state now ' + show(st[0]) + ')');
      return served;
    }
    return false;
  } finally { tftp.withdraw(fileName); void port; }
}

// ---- rows ------------------------------------------------------------------
async function dumpRows(base, filter, label) {
  const w = await walk(base, 2000);
  const hits = w.rows.filter((vb) => !filter || filter(vb.oid.slice(base.length + 1)));
  say('  ' + label + ': ' + hits.length + ' value(s)' + (w.err ? ' (walk stopped: ' + w.err + ')' : ''));
  for (const vb of hits) say('    ' + vb.oid.slice(base.length + 1) + ' = ' + show(vb));
  return hits;
}

const verdicts = [];
function verdict(area, ok, what) { verdicts.push({ area, ok, what }); say((ok ? 'YES ' : 'NO  ') + area + ': ' + what); }

// ============================================================================
async function probeDst(before) {
  say('== Summer time ==');
  const orig = await getMap(DST);
  for (const k of Object.keys(orig)) say('  ' + k + ' = ' + show(orig[k]));
  const t = await walk(TZ_TABLE, 100);
  say('  rlTimeZoneTable: ' + t.rows.length + ' value(s)');
  for (const vb of t.rows) say('    ' + vb.oid.slice(TZ_TABLE.length + 1) + ' = ' + show(vb));
  say('  running: ' + JSON.stringify(areaLines(before, AREA.dst)));

  const refs = {};
  const cases = [
    ['eu', 'clock summer-time SBSP recurring eu'],
    ['usa', 'clock summer-time SBSP recurring usa'],
    ['custom', 'clock summer-time SBSP recurring 2 sun mar 02:15 last sat oct 03:45 offset 45'],
    ['custom2', 'clock summer-time SBSP recurring first mon apr 01:00 4 fri sep 23:30 offset 120'],
    ['date', 'clock summer-time SBSP date 14 mar 2027 02:15 7 nov 2027 03:45 offset 30'],
    ['date2', 'clock summer-time SBSP date 1 apr 2028 00:00 31 oct 2028 23:59 offset 60']
  ];
  for (const [key, line] of cases) {
    say('-- switch-made: ' + line);
    if (!(await merge(line))) say('  the switch did not read the file');
    const r = await getMap(DST);
    for (const k of ['mode', 'start', 'end', 'offset', 'code', 'total']) say('  ' + k + ' = ' + show(r[k]));
    const cfg = areaLines(await running(), AREA.dst);
    say('  running: ' + JSON.stringify(cfg));
    if (Number(r.mode && r.mode.value) !== 3) refs[key] = { r, cfg };
  }

  // Back to off over SNMP, then write each reference over SNMP and compare.
  const off = async () => {
    for (const [label, pdus] of [['mode none(3)', [[I(DST.mode, 3)]]]]) {
      if (await tryForm(label, pdus)) break;
    }
    const m = await getMap({ mode: DST.mode });
    say('  mode now ' + show(m.mode) + '; running: ' + JSON.stringify(areaLines(await running(), AREA.dst)));
  };
  say('-- SNMP: summer time off');
  await off();
  for (const key of Object.keys(refs)) {
    const { r, cfg } = refs[key];
    if (!r.mode || snmp.isVarbindError(r.mode)) continue;
    const want = { mode: Number(r.mode.value), start: r.start.value, end: r.end.value, offset: Number(r.offset.value), code: r.code.value };
    say('-- SNMP: write the "' + key + '" reference');
    const pdus = [
      ['one PDU, mode first', [[I(DST.mode, want.mode), S(DST.start, want.start), S(DST.end, want.end), I(DST.offset, want.offset), S(DST.code, want.code)]]],
      ['one PDU, mode last', [[S(DST.start, want.start), S(DST.end, want.end), I(DST.offset, want.offset), S(DST.code, want.code), I(DST.mode, want.mode)]]],
      ['one value per PDU, mode first', [[I(DST.mode, want.mode)], [S(DST.start, want.start)], [S(DST.end, want.end)], [I(DST.offset, want.offset)], [S(DST.code, want.code)]]],
      ['one value per PDU, mode last', [[S(DST.start, want.start)], [S(DST.end, want.end)], [I(DST.offset, want.offset)], [S(DST.code, want.code)], [I(DST.mode, want.mode)]]]
    ];
    let took = null;
    for (const [label, steps] of pdus) {
      const accepted = await tryForm(label, steps);
      const now = await getMap(DST);
      const same = ['start', 'end'].every((k) => Buffer.isBuffer(now[k].value) && now[k].value.equals(want[k])) &&
        Number(now.mode.value) === want.mode && Number(now.offset.value) === want.offset;
      const c = areaLines(await running(), AREA.dst);
      const cfgSame = JSON.stringify(c) === JSON.stringify(cfg);
      say('    reads back ' + (same ? 'the same' : 'DIFFERENT (start ' + show(now.start) + ', end ' + show(now.end) + ', mode ' + show(now.mode) + ', offset ' + show(now.offset) + ')') +
        '; running ' + (cfgSame ? 'matches the switch-made line' : 'is ' + JSON.stringify(c)));
      if (accepted && same && cfgSame) { took = label; break; }
      await off();
    }
    verdict('summer time ' + key, !!took, took ? 'written over SNMP via "' + took + '"' : 'no form matched');
    await off();
  }

  // Put back what was there.
  say('-- put summer time back');
  const o = orig;
  if (o.mode && !snmp.isVarbindError(o.mode) && Number(o.mode.value) !== 3) {
    await tryForm('original values', [[I(DST.mode, Number(o.mode.value)), S(DST.start, o.start.value), S(DST.end, o.end.value), I(DST.offset, Number(o.offset.value)), S(DST.code, o.code.value)]]);
  } else {
    await tryForm('mode none(3)', [[I(DST.mode, 3)]]);
  }
  const back = areaLines(await running(), AREA.dst);
  if (JSON.stringify(back) !== JSON.stringify(areaLines(before, AREA.dst))) {
    say('  running differs from the start: ' + JSON.stringify(back) + '; merging the original lines');
    const lines = areaLines(before, AREA.dst).filter((l) => /^clock summer-time/.test(l));
    await merge(lines.length ? lines.join('\n') : 'no clock summer-time');
  }
}

// ============================================================================
async function probeMng(before) {
  say('== Management access list ==');
  const orig = await getMap(MNG_S);
  for (const k of Object.keys(orig)) say('  ' + k + ' = ' + show(orig[k]));
  say('  running: ' + JSON.stringify(areaLines(before, AREA.mng)));
  await dumpRows(MNG_INET, null, 'rlMngInfListInetTable (all lists)');
  await dumpRows(MNG_V4, null, 'rlMngInfListTable (all lists)');

  say('-- switch-made list sbsp-cli');
  const ok = await merge([
    'management access-list sbsp-cli',
    'permit ip-source 192.0.2.0 mask 255.255.255.0 service snmp',
    'deny ip-source 198.51.100.7 service telnet',
    'permit ip-source 2001:db8::/32 service ssh',
    'permit gi1/0/4 service http',
    'deny ip-source 203.0.113.9 gi1/0/4 service https',
    'permit service any',
    'exit'].join('\n'));
  const pre = idxStr('sbsp-cli') + '.';
  const ref = await dumpRows(MNG_INET, (t) => t.split('.').slice(1).join('.').startsWith(pre), 'sbsp-cli rows (Inet table)');
  await dumpRows(MNG_V4, (t) => t.split('.').slice(1).join('.').startsWith(pre), 'sbsp-cli rows (IPv4 table)');
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.mng)));
  verdict('management list made from CLI lines', ok && ref.length > 0, ref.length + ' values');

  // Rebuild the same rows under another name over SNMP.
  const rows = {};
  for (const vb of ref) {
    const t = vb.oid.slice(MNG_INET.length + 1).split('.');
    const col = Number(t[0]);
    const pri = t[t.length - 1];
    (rows[pri] = rows[pri] || {})[col] = vb;
  }
  say('-- SNMP: make list sbsp-snmp with the same rules');
  const name = 'sbsp-snmp';
  const made = [];
  for (const pri of Object.keys(rows).sort((a, b) => a - b)) {
    const r = rows[pri];
    const o = (c) => MNG_INET + '.' + c + '.' + idxStr(name) + '.' + pri;
    const colVb = (c) => (r[c] ? { oid: o(c), type: r[c].type, value: r[c].value } : null);
    const cols = [3, 4, 5, 6, 7, 8, 10, 11].map(colVb).filter(Boolean);
    const forms = [
      ['columns + createAndGo, one PDU', [cols.concat([I(o(9), RS.createAndGo)])]],
      ['createAndWait, columns, active', [[I(o(9), RS.createAndWait)], cols, [I(o(9), RS.active)]]],
      ['createAndGo alone, then columns', [[I(o(9), RS.createAndGo)], cols]],
      ['columns without 10/11 + createAndGo', [cols.filter((v) => !/\.(10|11)\.\d+(\.\d+)*$/.test(v.oid.slice(MNG_INET.length))).concat([I(o(9), RS.createAndGo)])]]
    ];
    let took = null;
    for (const [label, steps] of forms) {
      if (await tryForm('priority ' + pri + ': ' + label, steps)) {
        const back = await get(cols.map((v) => v.oid).concat([o(9)]));
        const same = cols.every((v, i) => String(back[i].value) === String(v.value) || (Buffer.isBuffer(v.value) && Buffer.isBuffer(back[i].value) && v.value.equals(back[i].value)));
        say('    reads back ' + (same ? 'the same' : 'DIFFERENT: ' + back.map(show).join(' | ')));
        if (same) { took = label; break; }
      }
      await set([I(o(9), RS.destroy)]);
    }
    if (took) made.push(pri);
    verdict('management rule priority ' + pri + ' over SNMP', !!took, took || 'every form refused');
  }
  const mine = areaLines(await running(), AREA.mng);
  say('  running: ' + JSON.stringify(mine));

  // Activation with a permit-everything list, behind a scheduled reboot.
  say('-- activate a permit-everything list');
  const all = 'sbsp-all';
  const oa = (c) => MNG_INET + '.' + c + '.' + idxStr(all) + '.1';
  let allMade = await tryForm('sbsp-all: permit any, one PDU', [[G(oa(3), 0), I(oa(4), 1), S(oa(5), Buffer.from([0, 0, 0, 0])), IP(oa(6), '255.255.255.255'), I(oa(10), 32),
    I(oa(7), 0), I(oa(8), 0), G(oa(11), 0), I(oa(9), RS.createAndGo)]]);
  if (!allMade) allMade = await merge('management access-list sbsp-all\npermit\nexit');
  const allRows = await dumpRows(MNG_INET, (t) => t.split('.').slice(1).join('.').startsWith(idxStr(all) + '.'), 'sbsp-all rows');
  // Activate only a list whose every rule permits (action 0) any service
  // (0) from anywhere: a list that could deny the probe is never activated.
  const col = (c) => allRows.filter((vb) => vb.oid.slice(MNG_INET.length + 1).split('.')[0] === String(c));
  const safe = allRows.length > 0 && col(8).length > 0 && col(8).every((vb) => Number(vb.value) === 0) &&
    col(7).every((vb) => Number(vb.value) === 0) && col(5).every((vb) => !Buffer.isBuffer(vb.value) || vb.value.every((b) => b === 0)) &&
    col(3).every((vb) => Number(vb.value) === 0) && col(11).every((vb) => Number(vb.value) === 0);
  say('  sbsp-all permits everything: ' + safe);
  if (allMade && safe) {
    const sched = await set([{ oid: REBOOT_DELAY, type: OT.TimeTicks, value: 120000 }]);
    say('  safety reboot in 20 minutes: ' + (sched.ok ? 'scheduled' : 'NOT scheduled (' + sched.err + '); skipping activation'));
    if (sched.ok) {
      const forms = [
        ['active name, then enable', [[S(MNG_S.active, all)], [I(MNG_S.enable, 1)]]],
        ['active name only', [[S(MNG_S.active, all)]]],
        ['name and enable in one PDU', [[S(MNG_S.active, all), I(MNG_S.enable, 1)]]]
      ];
      let took = null;
      for (const [label, steps] of forms) {
        const acc = await tryForm(label, steps);
        const m = await getMap(Object.assign({ sys: SYS_NAME }, MNG_S));
        say('    enable ' + show(m.enable) + ', active ' + show(m.active) + ', still reachable: ' + !snmp.isVarbindError(m.sys));
        const cfg = areaLines(await running(), /^management access-class/);
        say('    running: ' + JSON.stringify(cfg));
        if (acc && cfg.some((l) => l.includes(all))) { took = label; break; }
      }
      verdict('activate a management list over SNMP', !!took, took || 'no form made it active');
      say('-- deactivate');
      const offForms = [
        ['empty active name', [[S(MNG_S.active, '')]]],
        ['enable false(2)', [[I(MNG_S.enable, 2)]]],
        ['empty name and enable false', [[S(MNG_S.active, ''), I(MNG_S.enable, 2)]]]
      ];
      let offTook = null;
      for (const [label, steps] of offForms) {
        const acc = await tryForm(label, steps);
        const cfg = areaLines(await running(), /^management access-class/);
        const m = await getMap(MNG_S);
        say('    enable ' + show(m.enable) + ', active ' + show(m.active) + '; running: ' + JSON.stringify(cfg));
        if (acc && !cfg.length) { offTook = label; break; }
      }
      verdict('deactivate over SNMP', !!offTook, offTook || 'still active');
      // Put the two scalars back as they were.
      await set([S(MNG_S.active, orig.active.value || '')]);
      await set([I(MNG_S.enable, Number(orig.enable.value) || 2)]);
      const c = await set([{ oid: REBOOT_DELAY, type: OT.TimeTicks, value: NO_REBOOT }]);
      const d = await get([REBOOT_DELAY]);
      say('  safety reboot cancelled: ' + (c.ok ? 'yes' : 'NO (' + c.err + ')') + ', reads ' + show(d[0]));
    }
  }

  // Delete the lists over SNMP.
  say('-- delete the probe lists over SNMP');
  for (const n of ['sbsp-snmp', 'sbsp-cli', 'sbsp-all']) {
    const w = await walk(MNG_INET + '.9', 500);
    const pris = w.rows.map((vb) => vb.oid.slice((MNG_INET + '.9.').length)).filter((t) => t.startsWith(idxStr(n) + '.')).map((t) => t.split('.').pop());
    for (const p of pris) {
      const r = await set([I(MNG_INET + '.9.' + idxStr(n) + '.' + p, RS.destroy)]);
      if (!r.ok) say('  ' + n + ' priority ' + p + ': destroy refused: ' + r.err);
    }
    say('  ' + n + ': ' + pris.length + ' row(s) destroyed');
  }
  let left = areaLines(await running(), AREA.mng).filter((l) => /sbsp-/.test(l));
  verdict('delete management lists over SNMP', !left.length, left.length ? 'left: ' + JSON.stringify(left) : 'all gone');
  if (left.length) { await merge('no management access-list sbsp-snmp\nno management access-list sbsp-cli\nno management access-list sbsp-all'); }
}

// ============================================================================
async function probePvst(before) {
  say('== Per-VLAN spanning tree (VLAN 1, gi1/0/4) ==');
  say('  running: ' + JSON.stringify(areaLines(before, AREA.pvst)));
  await dumpRows(PVST_VLAN, null, 'rlBrgPvstVlanTable');
  await dumpRows(PVST_PORT, null, 'rlBrgPvstPortTable');
  const oper = await get([PVST_OPER + '.14.1', PVST_OPER + '.2.1']);
  say('  VLAN 1 oper priority ' + show(oper[0]) + ', enabled ' + show(oper[1]));
  const cur = Number(oper[0].value) || 32768;
  const vp = await get([STP_VLAN_PORT + '.3.1.4', STP_VLAN_PORT + '.6.1.4', STP_VLAN_PORT + '.5.1.4']);
  say('  rldot1dStpVlanPortTable 1.4: priority ' + show(vp[0]) + ', cost ' + show(vp[1]) + ', enable ' + show(vp[2]));

  say('-- switch-made rows');
  await merge('spanning-tree vlan 1 priority ' + cur + '\ninterface gi1/0/4\nspanning-tree vlan 1 cost 4\nspanning-tree vlan 1 port-priority 128\nexit');
  let vrows = await dumpRows(PVST_VLAN, null, 'rlBrgPvstVlanTable');
  await dumpRows(PVST_PORT, null, 'rlBrgPvstPortTable');
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));
  if (!vrows.length) {
    for (const line of ['spanning-tree vlan 1 priority ' + (cur + 4096), 'spanning-tree vlan 1 hello-time 3',
      'spanning-tree vlan 1 forward-time 16', 'spanning-tree vlan 1 max-age 21',
      'interface gi1/0/4\nspanning-tree vlan 1 cost 4\nexit', 'interface GigabitEthernet1/0/4\nspanning-tree vlan 1 port-priority 64\nexit']) {
      say('  merge: ' + JSON.stringify(line));
      await merge(line);
      const o = await get([PVST_OPER + '.14.1', PVST_OPER + '.12.1', PVST_OPER + '.13.1', PVST_OPER + '.11.1', V + '.57.9.4.1.4.1.4', V + '.57.9.4.1.5.1.4']);
      say('    oper: priority ' + show(o[0]) + ', hello ' + show(o[1]) + ', forward ' + show(o[2]) + ', max age ' + show(o[3]) + '; gi1/0/4 cost ' + show(o[4]) + ', priority ' + show(o[5]));
      await dumpRows(PVST_VLAN, null, 'rlBrgPvstVlanTable');
      await dumpRows(PVST_PORT, null, 'rlBrgPvstPortTable');
      say('    running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));
    }
    vrows = await dumpRows(PVST_VLAN, null, 'rlBrgPvstVlanTable');
  }

  const vo = (c) => PVST_VLAN + '.' + c + '.1';
  const po = (c) => PVST_PORT + '.' + c + '.1.4';
  const readV = async () => { const r = await get([vo(5), vo(6), PVST_OPER + '.14.1']); return { pri: r[0], rs: r[1], oper: r[2] }; };
  const readP = async () => { const r = await get([po(3), po(4), po(5), V + '.57.9.4.1.4.1.4', V + '.57.9.4.1.5.1.4']); return { cost: r[0], pri: r[1], rs: r[2], operCost: r[3], operPri: r[4] }; };
  const fmt = (o) => Object.entries(o).map(([k, v]) => k + ' ' + show(v)).join(', ');

  say('-- SNMP: change the switch-made rows');
  const tgt = cur === 61440 ? cur - 4096 : cur + 4096;
  for (const [label, vbs] of [['priority Integer', [I(vo(5), tgt)]], ['priority Gauge', [G(vo(5), tgt)]], ['priority + rs active', [I(vo(5), tgt), I(vo(6), RS.active)]]]) {
    const acc = await tryForm('VLAN 1 ' + label, [vbs]);
    const r = await readV();
    say('    ' + fmt(r));
    if (acc && Number(r.pri.value) === tgt) { verdict('per-VLAN priority on an existing row', true, label); break; }
  }
  for (const [label, vbs] of [['cost Integer', [I(po(3), 8)]], ['cost Gauge', [G(po(3), 8)]], ['priority 64', [I(po(4), 64)]]]) {
    const acc = await tryForm('gi1/0/4 VLAN 1 ' + label, [vbs]);
    say('    ' + fmt(await readP()));
    void acc;
  }
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));

  say('-- SNMP: destroy the rows');
  for (const [label, vbs] of [['port row destroy', [I(po(5), RS.destroy)]], ['VLAN row destroy', [I(vo(6), RS.destroy)]]]) {
    await tryForm(label, [vbs]);
  }
  say('    VLAN ' + fmt(await readV()) + ' / port ' + fmt(await readP()));
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));

  say('-- SNMP: create the rows from nothing');
  const vForms = [
    ['priority + createAndGo', [[I(vo(5), tgt), I(vo(6), RS.createAndGo)]]],
    ['all columns + createAndGo', [[I(vo(2), 2), I(vo(3), 15), I(vo(4), 20), I(vo(5), tgt), I(vo(6), RS.createAndGo)]]],
    ['createAndGo alone, then priority', [[I(vo(6), RS.createAndGo)], [I(vo(5), tgt)]]],
    ['createAndWait, priority, active', [[I(vo(6), RS.createAndWait)], [I(vo(5), tgt)], [I(vo(6), RS.active)]]],
    ['createAndWait with all columns, active', [[I(vo(2), 2), I(vo(3), 15), I(vo(4), 20), I(vo(5), tgt), I(vo(6), RS.createAndWait)], [I(vo(6), RS.active)]]],
    ['priority alone', [[I(vo(5), tgt)]]]
  ];
  let vTook = null;
  for (const [label, steps] of vForms) {
    const acc = await tryForm('VLAN 1 ' + label, steps);
    const r = await readV();
    say('    ' + fmt(r));
    if (acc && Number(r.pri.value) === tgt) { vTook = label; break; }
    await set([I(vo(6), RS.destroy)]);
  }
  verdict('per-VLAN priority from nothing', !!vTook, vTook || 'every form refused');
  const pForms = [
    ['cost + priority + createAndGo', [[I(po(3), 8), I(po(4), 64), I(po(5), RS.createAndGo)]]],
    ['cost + createAndGo', [[I(po(3), 8), I(po(5), RS.createAndGo)]]],
    ['createAndGo alone, then cost', [[I(po(5), RS.createAndGo)], [I(po(3), 8)]]],
    ['createAndWait, cost, active', [[I(po(5), RS.createAndWait)], [I(po(3), 8)], [I(po(5), RS.active)]]],
    ['cost alone', [[I(po(3), 8)]]],
    ['rldot1dStpVlanPortTable cost', [[I(STP_VLAN_PORT + '.6.1.4', 8)]]]
  ];
  let pTook = null;
  for (const [label, steps] of pForms) {
    const acc = await tryForm('gi1/0/4 VLAN 1 ' + label, steps);
    const r = await readP();
    say('    ' + fmt(r));
    if (acc && (Number(r.cost.value) === 8 || Number(r.operCost.value) === 8)) { pTook = label; break; }
    await set([I(po(5), RS.destroy)]);
  }
  verdict('per-VLAN port cost from nothing', !!pTook, pTook || 'every form refused');
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));

  say('-- put back');
  await set([I(po(5), RS.destroy)]);
  await set([I(vo(6), RS.destroy)]);
  let now = areaLines(await running(), AREA.pvst);
  if (JSON.stringify(now) !== JSON.stringify(areaLines(before, AREA.pvst))) {
    say('  running still has ' + JSON.stringify(now) + '; merging "no" lines');
    await merge('no spanning-tree vlan 1 priority\nno spanning-tree vlan 1 hello-time\nno spanning-tree vlan 1 forward-time\nno spanning-tree vlan 1 max-age\ninterface gi1/0/4\nno spanning-tree vlan 1 cost\nno spanning-tree vlan 1 port-priority\nexit');
    now = areaLines(await running(), AREA.pvst);
  }
  say('  running: ' + JSON.stringify(now));
}


// ============================================================================
// --only=pvst2: per-VLAN rows the switch made itself (VLAN 1 priority and
// gi1/0/4's cost in VLAN 1, set on the switch's web page by Joe on 2 Dec
// 2026; earlier the tables were empty and every form was refused). Tries
// the forms on those rows, then a new row for VLAN 10, then removing and
// remaking the VLAN 1 rows the switch's way. Ends with VLAN 1 and gi1/0/4
// as they were at the start.
async function probePvst2(before) {
  say('== Per-VLAN spanning tree on switch-made rows (VLAN 1, gi1/0/4; VLAN 10) ==');
  say('  running: ' + JSON.stringify(areaLines(before, AREA.pvst)));
  const vrows = await dumpRows(PVST_VLAN, null, 'rlBrgPvstVlanTable');
  const prows = await dumpRows(PVST_PORT, null, 'rlBrgPvstPortTable');
  const vo = (c, v) => PVST_VLAN + '.' + c + '.' + (v || 1);
  const po = (c, v) => PVST_PORT + '.' + c + '.' + (v || 1) + '.4';
  const readV = async (v) => { const r = await get([vo(5, v), vo(6, v), PVST_OPER + '.14.' + (v || 1)]); return { pri: r[0], rs: r[1], oper: r[2] }; };
  const readP = async (v) => { const r = await get([po(3, v), po(4, v), po(5, v), V + '.57.9.4.1.4.' + (v || 1) + '.4', V + '.57.9.4.1.5.' + (v || 1) + '.4']); return { cost: r[0], pri: r[1], rs: r[2], operCost: r[3], operPri: r[4] }; };
  const fmt = (o) => Object.entries(o).map(([k, v]) => k + ' ' + show(v)).join(', ');
  const num = (vb) => (vb && !snmp.isVarbindError(vb) && vb.value != null ? Number(vb.value) : null);
  const v0 = await readV(1), p0 = await readP(1), v10 = await readV(10);
  say('  VLAN 1: ' + fmt(v0) + ' / gi1/0/4 in VLAN 1: ' + fmt(p0) + ' / VLAN 10: ' + fmt(v10));
  if (!vrows.length || !prows.length || num(v0.pri) == null || num(p0.cost) == null) {
    verdict('switch-made per-VLAN rows present', false, 'VLAN 1 or gi1/0/4 has no row; set them on the web page first');
    return;
  }
  const startPri = num(v0.pri), startCost = num(p0.cost), startPPri = num(p0.pri);
  const tgt = startPri === 61440 ? startPri - 4096 : startPri + 4096;
  const tgtCost = startCost === 8 ? 12 : 8;
  const tgtPPri = startPPri === 64 ? 96 : 64;

  // 1. Change a column on the row the switch made, and put it back the same way.
  async function columnForms(what, forms, read, col, want, back, rsOid) {
    for (const [label, steps, backSteps] of forms) {
      const acc = await tryForm(what + ' ' + label, steps);
      const r = await read();
      say('    ' + fmt(r));
      if (acc && num(r[col]) === want) {
        const ok = await tryForm(what + ' put back', backSteps);
        const b = await read();
        say('    ' + fmt(b));
        verdict(what + ' on a switch-made row', true, label + (ok && num(b[col]) === back ? '; put back the same way' : '; put back FAILED'));
        return label;
      }
      if (/notInService/.test(label)) await set([I(rsOid, RS.active)]);
    }
    verdict(what + ' on a switch-made row', false, 'every form refused');
    return null;
  }
  say('-- SNMP: change the switch-made rows');
  const vPri = await columnForms('VLAN 1 priority', [
    ['Integer', [[I(vo(5), tgt)]], [[I(vo(5), startPri)]]],
    ['Gauge', [[G(vo(5), tgt)]], [[G(vo(5), startPri)]]],
    ['with row status active', [[I(vo(5), tgt), I(vo(6), RS.active)]], [[I(vo(5), startPri), I(vo(6), RS.active)]]],
    ['all columns, as the row reads', [[I(vo(2), 2), I(vo(3), 15), I(vo(4), 20), I(vo(5), tgt)]], [[I(vo(2), 2), I(vo(3), 15), I(vo(4), 20), I(vo(5), startPri)]]],
    ['notInService, priority, active', [[I(vo(6), 2)], [I(vo(5), tgt)], [I(vo(6), RS.active)]], [[I(vo(6), 2)], [I(vo(5), startPri)], [I(vo(6), RS.active)]]]
  ], () => readV(1), 'pri', tgt, startPri, vo(6));
  const pCost = await columnForms('gi1/0/4 VLAN 1 cost', [
    ['Integer', [[I(po(3), tgtCost)]], [[I(po(3), startCost)]]],
    ['Gauge', [[G(po(3), tgtCost)]], [[G(po(3), startCost)]]],
    ['with row status active', [[I(po(3), tgtCost), I(po(5), RS.active)]], [[I(po(3), startCost), I(po(5), RS.active)]]],
    ['cost and priority, as the row reads', [[I(po(3), tgtCost), I(po(4), startPPri)]], [[I(po(3), startCost), I(po(4), startPPri)]]],
    ['notInService, cost, active', [[I(po(5), 2)], [I(po(3), tgtCost)], [I(po(5), RS.active)]], [[I(po(5), 2)], [I(po(3), startCost)], [I(po(5), RS.active)]]]
  ], () => readP(1), 'cost', tgtCost, startCost, po(5));
  const pPri = await columnForms('gi1/0/4 VLAN 1 port priority', [
    ['Integer', [[I(po(4), tgtPPri)]], [[I(po(4), startPPri)]]],
    ['Gauge', [[G(po(4), tgtPPri)]], [[G(po(4), startPPri)]]],
    ['with row status active', [[I(po(4), tgtPPri), I(po(5), RS.active)]], [[I(po(4), startPPri), I(po(5), RS.active)]]]
  ], () => readP(1), 'pri', tgtPPri, startPPri, po(5));
  void vPri; void pCost; void pPri;
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));

  // 2. A new row for a VLAN that has none, in the switch's own shape.
  say('-- SNMP: a new row for VLAN 10');
  const v10cur = num(v10.oper) || 32768;
  const t10 = v10cur === 61440 ? v10cur - 4096 : v10cur + 4096;
  let new10 = null;
  if (num(v10.rs) != null) say('  VLAN 10 already has a row; skipped');
  else {
    for (const [label, steps] of [
      ['all columns + createAndGo', [[I(vo(1, 10), 10), I(vo(2, 10), 2), I(vo(3, 10), 15), I(vo(4, 10), 20), I(vo(5, 10), t10), I(vo(6, 10), RS.createAndGo)]]],
      ['all but the index column + createAndGo', [[I(vo(2, 10), 2), I(vo(3, 10), 15), I(vo(4, 10), 20), I(vo(5, 10), t10), I(vo(6, 10), RS.createAndGo)]]],
      ['priority + createAndGo', [[I(vo(5, 10), t10), I(vo(6, 10), RS.createAndGo)]]],
      ['createAndGo alone, then priority', [[I(vo(6, 10), RS.createAndGo)], [I(vo(5, 10), t10)]]],
      ['createAndWait, all columns, active', [[I(vo(6, 10), RS.createAndWait)], [I(vo(2, 10), 2), I(vo(3, 10), 15), I(vo(4, 10), 20), I(vo(5, 10), t10)], [I(vo(6, 10), RS.active)]]]
    ]) {
      const acc = await tryForm('VLAN 10 ' + label, steps);
      const r = await readV(10);
      say('    ' + fmt(r));
      if (acc && num(r.pri) === t10) { new10 = label; break; }
      await set([I(vo(6, 10), RS.destroy)]);
    }
    verdict('per-VLAN priority, new row', !!new10, new10 || 'every form refused');
    if (new10) {
      const d = await tryForm('VLAN 10 destroy', [[I(vo(6, 10), RS.destroy)]]);
      const r = await readV(10);
      say('    ' + fmt(r));
      verdict('per-VLAN row removed by destroy', d && num(r.rs) == null && num(r.oper) === v10cur, 'VLAN 10 back to ' + show(r.oper));
    }
  }

  // 3. Remove the gi1/0/4 row and make it again the switch's way.
  say('-- SNMP: remove and remake the gi1/0/4 row');
  const gone = await tryForm('gi1/0/4 VLAN 1 destroy', [[I(po(5), RS.destroy)]]);
  const pg = await readP(1);
  say('    ' + fmt(pg));
  verdict('per-VLAN port row removed by destroy', gone && num(pg.rs) == null, 'oper cost now ' + show(pg.operCost));
  let remade = null;
  for (const [label, steps] of [
    ['all columns + createAndGo', [[I(po(1), 1), I(po(2), 4), I(po(3), startCost), I(po(4), startPPri), I(po(5), RS.createAndGo)]]],
    ['all but the index columns + createAndGo', [[I(po(3), startCost), I(po(4), startPPri), I(po(5), RS.createAndGo)]]],
    ['cost + createAndGo', [[I(po(3), startCost), I(po(5), RS.createAndGo)]]],
    ['createAndWait, columns, active', [[I(po(5), RS.createAndWait)], [I(po(3), startCost), I(po(4), startPPri)], [I(po(5), RS.active)]]]
  ]) {
    if (num((await readP(1)).rs) != null) break;
    const acc = await tryForm('gi1/0/4 VLAN 1 ' + label, steps);
    const r = await readP(1);
    say('    ' + fmt(r));
    if (acc && num(r.cost) === startCost) { remade = label; break; }
    await set([I(po(5), RS.destroy)]);
  }
  verdict('per-VLAN port row made over SNMP', !!remade, remade || 'every form refused; gi1/0/4 VLAN 1 cost must be set on the web page again');
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));

  // 4. Put back anything a form left changed.
  say('-- put back');
  const vEnd = await readV(1), pEnd = await readP(1);
  if (num(vEnd.pri) !== startPri) await tryForm('VLAN 1 priority back', [[I(vo(5), startPri)]]);
  if (num(pEnd.rs) != null && num(pEnd.cost) !== startCost) await tryForm('gi1/0/4 cost back', [[I(po(3), startCost)]]);
  if (num(pEnd.rs) != null && num(pEnd.pri) !== startPPri) await tryForm('gi1/0/4 priority back', [[I(po(4), startPPri)]]);
  if (num((await readV(10)).rs) != null && num(v10.rs) == null) await set([I(vo(6, 10), RS.destroy)]);
  say('  VLAN 1: ' + fmt(await readV(1)) + ' / gi1/0/4: ' + fmt(await readP(1)) + ' / VLAN 10: ' + fmt(await readV(10)));
}


// ============================================================================
// --only=pvst3: per-VLAN settings for a VLAN other than 1. pvst2 (2 Dec 2026)
// showed VLAN 1's rows mirror the whole-switch priority and a port's own
// cost (the web page wrote "spanning-tree priority" and "spanning-tree
// cost"), and are read-only; a new VLAN 10 row took all columns but the
// index with createAndGo, and destroy removed it. This checks how that reads
// in the configuration, how a value is changed, and the port table for
// gi1/0/4 in VLAN 10. Every row it makes is removed.
async function probePvst3(before) {
  say('== Per-VLAN spanning tree, VLAN 10 and gi1/0/4 in VLAN 10 ==');
  say('  running: ' + JSON.stringify(areaLines(before, AREA.pvst)));
  const VL = 10;
  const vo = (c) => PVST_VLAN + '.' + c + '.' + VL;
  const po = (c) => PVST_PORT + '.' + c + '.' + VL + '.4';
  const num = (vb) => (vb && !snmp.isVarbindError(vb) && vb.value != null ? Number(vb.value) : null);
  const readV = async () => { const r = await get([vo(2), vo(3), vo(4), vo(5), vo(6), PVST_OPER + '.14.' + VL]); return { hello: r[0], fwd: r[1], age: r[2], pri: r[3], rs: r[4], oper: r[5] }; };
  const readP = async () => { const r = await get([po(3), po(4), po(5), V + '.57.9.4.1.4.' + VL + '.4', V + '.57.9.4.1.5.' + VL + '.4']); return { cost: r[0], pri: r[1], rs: r[2], operCost: r[3], operPri: r[4] }; };
  const fmt = (o) => Object.entries(o).map(([k, v]) => k + ' ' + show(v)).join(', ');
  const v0 = await readV(), p0 = await readP();
  say('  VLAN 10: ' + fmt(v0) + ' / gi1/0/4 in VLAN 10: ' + fmt(p0));
  if (num(v0.rs) != null || num(p0.rs) != null) { verdict('VLAN 10 has no per-VLAN rows to start', false, 'rows already there; nothing tried'); return; }
  const make = (pri) => [[I(vo(2), 2), I(vo(3), 15), I(vo(4), 20), I(vo(5), pri), I(vo(6), RS.createAndGo)]];

  say('-- VLAN 10 priority 36864');
  if (await tryForm('VLAN 10 create', make(36864))) {
    say('    ' + fmt(await readV()));
    say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));
    say('-- change it to 40960');
    let how = null;
    for (const [label, steps] of [['priority alone', [[I(vo(5), 40960)]]], ['priority with active', [[I(vo(5), 40960), I(vo(6), RS.active)]]],
      ['destroy, then createAndGo', [[I(vo(6), RS.destroy)], ...make(40960)]]]) {
      const acc = await tryForm('VLAN 10 ' + label, steps);
      const r = await readV();
      say('    ' + fmt(r));
      if (acc && num(r.pri) === 40960 && num(r.oper) === 40960) { how = label; break; }
    }
    verdict('per-VLAN priority changed', !!how, how || 'every form refused');
    say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));
    say('-- only the priority column with createAndGo, timers left out');
    await set([I(vo(6), RS.destroy)]);
    const short = await tryForm('VLAN 10 priority + createAndGo', [[I(vo(5), 36864), I(vo(6), RS.createAndGo)]]);
    say('    ' + fmt(await readV()));
    verdict('per-VLAN priority with only the priority column', short, short ? 'accepted' : 'refused');
    await set([I(vo(6), RS.destroy)]);
    const r = await readV();
    say('    after destroy: ' + fmt(r));
  } else verdict('per-VLAN priority on VLAN 10', false, 'the pvst2 form was refused this time');

  say('-- gi1/0/4 in VLAN 10: cost 8, port priority 64');
  let made = null;
  for (const [label, steps] of [
    ['cost + priority + createAndGo', [[I(po(3), 8), I(po(4), 64), I(po(5), RS.createAndGo)]]],
    ['cost + createAndGo', [[I(po(3), 8), I(po(5), RS.createAndGo)]]],
    ['all columns + createAndGo', [[I(po(1), VL), I(po(2), 4), I(po(3), 8), I(po(4), 64), I(po(5), RS.createAndGo)]]],
    ['createAndWait, columns, active', [[I(po(5), RS.createAndWait)], [I(po(3), 8), I(po(4), 64)], [I(po(5), RS.active)]]]
  ]) {
    const acc = await tryForm('gi1/0/4 VLAN 10 ' + label, steps);
    const r = await readP();
    say('    ' + fmt(r));
    if (acc && num(r.cost) === 8) { made = label; break; }
    await set([I(po(5), RS.destroy)]);
  }
  verdict('per-VLAN port cost on VLAN 10', !!made, made || 'every form refused');
  if (made) {
    say('  running: ' + JSON.stringify(areaLines(await running(), AREA.pvst)));
    const ch = await tryForm('gi1/0/4 VLAN 10 cost alone', [[I(po(3), 12)]]);
    say('    ' + fmt(await readP()));
    verdict('per-VLAN port cost changed in place', ch, ch ? 'accepted' : 'refused');
    const d = await tryForm('gi1/0/4 VLAN 10 destroy', [[I(po(5), RS.destroy)]]);
    const r = await readP();
    say('    after destroy: ' + fmt(r));
    verdict('per-VLAN port row removed by destroy', d && num(r.rs) == null, 'oper cost now ' + show(r.operCost));
  }

  say('-- put back');
  await set([I(po(5), RS.destroy)]);
  await set([I(vo(6), RS.destroy)]);
  say('  VLAN 10: ' + fmt(await readV()) + ' / gi1/0/4 in VLAN 10: ' + fmt(await readP()));
}


// ============================================================================
// Config restore: copy startup's own text back into startup over TFTP and
// show exactly which lines the switch drops (secrets masked), then put
// startup back. Running is never touched.
const maint = require(path.join(root, 'switch-maint'));
const SAVED = V + '.1.13.0';
function mask(l) {
  return l.replace(/\b(password|secret|key|community|key-string|encrypted|hash)\b(\s+)(\S+)/gi, '$1$2<masked>')
    .replace(/(snmp-server (community|host)\s+\S+(\s+\S+)*?\s)(\S+)(\s*)$/i, '$1<masked>$5');
}
function lineDiff(aText, bText) {
  const norm = (t) => String(t).replace(/\r\n?/g, '\n').replace(/\n+$/, '').split('\n').map((l) => l.replace(/\s+$/, ''));
  const a = norm(aText), b = norm(bText);
  const n = a.length, m = b.length;
  const L = Array.from({ length: n + 1 }, () => new Int32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) L[i][j] = a[i] === b[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
  const d = [];
  let i = 0, j = 0;
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j]) { i++; j++; }
    else if (j < m && (i >= n || L[i][j + 1] >= L[i + 1][j])) { d.push('+ ' + (j + 1) + ': ' + mask(b[j])); j++; }
    else { d.push('- ' + (i + 1) + ': ' + mask(a[i]) + '   (context: ' + mask(a[i - 1] || '') + ' / ' + mask(a[i + 1] || '') + ')'); i++; }
  }
  return d;
}
async function readCfg(kind) {
  const r = await configFetch.fetchConfig(session, { host, kind, tftpPort });
  return r.text;
}
async function pushStartup(text, label) {
  const r = await maint.pushFile(session, { host, dest: 'startup', buffer: Buffer.from(text, 'utf8'), tftpPort });
  say('  ' + label + ': copied (' + r.shape + ', ' + r.via + ')');
  await wait(3000);
  // Reading startup straight after a copy can stall; retry once.
  try { return await readCfg('startup'); } catch (e) { say('  read-back stalled (' + e.message + '); retrying'); await wait(5000); return readCfg('startup'); }
}
async function probeRestore() {
  say('== Config restore to startup ==');
  const savedBefore = Number((await get([SAVED]))[0].value) === 1;
  const A = await readCfg('startup');
  const R = await readCfg('running');
  const crlf = /\r\n/.test(A);
  say('  startup ' + A.split('\n').length + ' lines (' + (crlf ? 'CRLF' : 'LF') + ' line ends), running ' + R.split('\n').length + ' lines, running saved: ' + savedBefore);
  say('  startup vs running differences: ' + lineDiff(A, R).length);
  for (const l of lineDiff(A, R)) say('    ' + l);

  const B = await pushStartup(A, 'startup text as read');
  const d1 = lineDiff(A, B);
  verdict('startup copied back into itself reads the same', d1.length === 0, d1.length + ' line(s) differ');
  for (const l of d1) say('    ' + l);
  if (d1.length) {
    // Is the switch's own output stable? Copy B back in.
    const C = await pushStartup(B, 'the switch-rewritten text');
    const d2 = lineDiff(B, C);
    verdict('the switch-rewritten startup is stable', d2.length === 0, d2.length + ' line(s) differ');
    for (const l of d2) say('    ' + l);
    // Same text with the other line ends.
    const alt = crlf ? A.replace(/\r\n/g, '\n') : A.replace(/\r?\n/g, '\r\n');
    const D = await pushStartup(alt, 'startup text with ' + (crlf ? 'LF' : 'CRLF') + ' line ends');
    const d3 = lineDiff(A, D);
    verdict('line ends change what is dropped', JSON.stringify(d3) !== JSON.stringify(d1), d3.length + ' line(s) differ');
    for (const l of d3) say('    ' + l);
  }
  // A restore of the running text: what a stored running version would lose.
  const E = await pushStartup(R, 'running text into startup (as a restore of a stored running version)');
  const d4 = lineDiff(R, E);
  verdict('a running configuration restored to startup reads the same', d4.length === 0, d4.length + ' line(s) differ');
  for (const l of d4) say('    ' + l);

  say('-- put startup back');
  let back;
  if (savedBefore) {
    await configFetch.copyConfig(session, { host, from: 'running', to: 'startup' });
    back = await readCfg('startup');
    say('  saved running to startup (startup was equal to running before)');
  } else {
    back = await pushStartup(A, 'original startup text');
  }
  const d5 = lineDiff(A, back);
  verdict('startup put back', d5.length === 0, d5.length ? d5.length + ' line(s) still differ' : 'same as at the start');
  for (const l of d5) say('    ' + l);
  restoreLeft = d5;
}
let restoreLeft = [];

// ============================================================================
async function main() {
  const http = require('http');
  const up = await new Promise((r) => {
    const req = http.get({ host: '127.0.0.1', port: 3000, path: '/', timeout: 1500 }, (res) => { res.resume(); r(true); });
    req.on('error', () => r(false));
    req.on('timeout', () => { req.destroy(); r(false); });
  });
  if (up && !process.env.SBS_SERVICE_RUNNING_OK) {
    console.error('The SBS Management Tool is running on this PC (port 3000). Stop it first (it holds the TFTP port), then run this again.');
    process.exit(3);
  }
  const sys = await get([SYS_NAME]);
  if (snmp.isVarbindError(sys[0]) || sys[0].error) { say('Switch not answering: ' + (sys[0].error || show(sys[0]))); process.exit(4); }
  say('Switch answers; probing ' + only.join(', '));
  const before = await running();
  say('running configuration read: ' + before.split('\n').length + ' lines');
  const steps = { dst: probeDst, mng: probeMng, pvst: probePvst, pvst2: probePvst2, pvst3: probePvst3, restore: probeRestore };
  for (const k of only) {
    try { await steps[k](before); } catch (e) { say('ERROR in ' + k + ': ' + (e.stack || e.message)); }
  }
  const after = await running();
  const diffs = [];
  if (restoreLeft.length) diffs.push('restore: startup differs from the start by ' + restoreLeft.length + ' line(s)');
  for (const k of only.filter((x) => x !== 'restore')) {
    const a = JSON.stringify(areaLines(before, AREA[k]).filter((l) => !/sbsp/i.test(l) || true));
    const b = JSON.stringify(areaLines(after, AREA[k]));
    if (a !== b) diffs.push(k + ': before ' + a + ' after ' + b);
  }
  const reboot = await get([REBOOT_DELAY]);
  if (Number(reboot[0].value) !== NO_REBOOT) diffs.push('a reboot is still scheduled: ' + show(reboot[0]));
  say('== Summary ==');
  for (const v of verdicts) say((v.ok ? 'YES ' : 'NO  ') + v.area + ': ' + v.what);
  say(diffs.length ? 'NOT CLEAN: ' + diffs.join(' | ') : 'CLEAN: the probed areas read as they did before; nothing saved to startup');
  try { sess.close(); } catch (e) {}
  setTimeout(() => process.exit(0), 300);
}

main().catch((e) => { console.error(e); process.exit(1); });
