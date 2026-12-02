'use strict';

/**
 * Probe: how a Cisco C1200/C1300 stores DHCP relay, the DHCP server, IP
 * source guard and DoS prevention (the security suite), and which SNMP
 * writes make the same rows.
 *
 *   node scripts/probe-dhcp-security.js <switch address> [--only=relay,server,ipsg,dos] [--read-only]
 *
 * For each area it:
 *   1. reads the area's SNMP subtrees and running-config lines as they are;
 *   2. has the switch make a reference setting itself (a few CLI lines merged
 *      into the RUNNING configuration over TFTP, as if typed at the CLI) and
 *      prints every value that changed, byte for byte;
 *   3. takes the reference back out with the matching "no" lines;
 *   4. makes the same values over SNMP (the forms a RowStatus table may want,
 *      in turn), reads each back, and compares the subtree and the running
 *      lines with what the switch made itself;
 *   5. removes them over SNMP (destroy, values put back) and compares with
 *      step 1; anything left is taken out with the CLI "no" lines.
 * It also turns each switch-wide on/off setting over and back once over
 * SNMP. --read-only does step 1 only and changes nothing.
 *
 * What it touches (TEST-NET addresses only; all of it is removed again):
 *   relay   server 192.0.2.67, relay on VLAN 999; the switch-wide relay
 *           switch is turned off and on for a few seconds (relays already
 *           set on other VLANs pause for that moment).
 *   server  network pool sbsp-net (203.0.113.100-150/24), host pool
 *           sbsp-host (203.0.113.60), excluded 203.0.113.200-210; the
 *           DHCP server switch is turned on and off (no interface is in
 *           203.0.113.0/24, so nothing is handed out).
 *   ipsg    IP source guard on for the switch and on gi1/0/4.
 *   dos     the security suite, a martian range 203.0.113.0/24, the
 *           stacheldraht rule, SYN-FIN deny, SYN protection, and on gi1/0/4
 *           an ICMP-echo deny to 203.0.113.9 and a SYN rate for
 *           203.0.113.0/24.
 * VLAN 999 is made for the relay test if it is missing, and removed again.
 * Never saves the configuration (no copy to startup), so a reload would also
 * undo anything left. Community from SBS_COMM; it is never printed. Last
 * line: CLEAN or NOT CLEAN.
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
const only = onlyArg ? onlyArg.split(',') : ['relay', 'server', 'ipsg', 'dos'];
const readOnly = args.includes('--read-only');
const community = process.env.SBS_COMM;
if (!host || !community) { console.error('Usage: SBS_COMM=<community> node scripts/probe-dhcp-security.js <address> [--only=relay,server,ipsg,dos] [--read-only]'); process.exit(2); }
const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
const session = () => core.buildSnmpSession(target);
const sess = session();
const tftpPort = Number(process.env.TFTP_PORT) || undefined;

const OT = snmp.ObjectType;
const V = '1.3.6.1.4.1.9.6.1.101';
const D = V + '.38';
const SYS_NAME = '1.3.6.1.2.1.1.5.0';
const VLAN_STATUS = '1.3.6.1.2.1.17.7.1.4.3.1.5';
const COPY = V + '.87.2.1';
const RS = { active: 1, notInService: 2, createAndGo: 4, createAndWait: 5, destroy: 6 };

// Names, access and syntax from the app's MIB database, to print and to
// tell a writable column from a read-only one.
const DB = require(path.join(root, 'public', 'mib', 'oid-db.json'));
const BY_OID = new Map(DB.entries.map((e) => [e[1], { name: e[0], access: e[2], syntax: e[3] }]));
function objectOf(oid) {
  const arcs = oid.split('.');
  for (let n = arcs.length; n > 6; n--) {
    const o = arcs.slice(0, n).join('.');
    const e = BY_OID.get(o);
    if (e) return Object.assign({ oid: o, index: arcs.slice(n).join('.') }, e);
  }
  return null;
}
const nameOf = (oid) => { const o = objectOf(oid); return o ? o.name + (o.index ? '.' + o.index : '') : oid; };

const out = [];
function say(m) { const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + m; out.push(l); console.log(l); }
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const TYPE_NAME = Object.fromEntries(Object.entries(OT).map(([k, v]) => [v, k]));
function show(vb) {
  if (!vb) return '(none)';
  if (vb.error) return 'error ' + vb.error;
  if (snmp.isVarbindError(vb)) return snmp.varbindError(vb);
  const v = vb.value;
  const t = TYPE_NAME[vb.type] || vb.type;
  if (Buffer.isBuffer(v)) {
    const printable = v.length && /^[\x20-\x7e]*$/.test(v.toString('latin1'));
    return t + ' ' + (v.length ? v.toString('hex') : '(empty)') + ' [' + v.length + ' bytes]' + (printable ? ' "' + v.toString('latin1') + '"' : '');
  }
  return t + ' ' + v;
}
const same = (a, b) => {
  if (!a || !b) return false;
  if (Buffer.isBuffer(a.value) && Buffer.isBuffer(b.value)) return a.value.equals(b.value);
  return a.type === b.type && String(a.value) === String(b.value);
};

function get(oids) {
  return new Promise((resolve) => sess.get(oids, (e, vbs) => resolve(e ? oids.map((o) => ({ oid: o, type: OT.NoSuchObject, error: e.message })) : vbs)));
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
    core.boundedWalk(sess, base, { raw: true, maxRows: max || 2000, maxOidLength: 64, maxRepetitions: 10 },
      (e, rows) => resolve({ rows: (rows || []).filter((vb) => !snmp.isVarbindError(vb)), err: e ? e.message : null }));
  });
}
const I = (oid, value) => ({ oid, type: OT.Integer, value });
const S = (oid, value) => ({ oid, type: OT.OctetString, value: Buffer.isBuffer(value) ? value : Buffer.from(String(value), 'latin1') });
const IP = (oid, value) => ({ oid, type: OT.IpAddress, value });

async function tryForm(label, steps) {
  for (let i = 0; i < steps.length; i++) {
    const r = await set(steps[i]);
    if (!r.ok) { say('  form "' + label + '": step ' + (i + 1) + ' of ' + steps.length + ' refused: ' + r.err); return false; }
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
function areaLines(text, re) {
  const keep = [];
  let block = null;
  for (const l of text.split('\n')) {
    if (/^\S/.test(l)) block = l;
    if (re.test(l) || (re.blocks && block && re.blocks.test(block) && l.trim() && !/^(exit|!)$/.test(l.trim()))) keep.push((block && block !== l && /^\s/.test(l) ? block.trim() + ' > ' : '') + l.trim());
  }
  return keep;
}

/** Merge configuration lines into the running configuration over TFTP. */
async function merge(text) {
  await tftp.start(tftpPort);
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
      const done = await configFetch.awaitCopyCompletion({ session: sess, index, donePredicate: () => tftp.wasServed(fileName), ceilingMs: 30000, pollMs: 500 });
      await wait(4000);
      const st = await get([COPY + '.' + C.operationState + '.' + index]);
      await set([I(COPY + '.' + C.rowStatus + '.' + index, RS.destroy)]);
      const served = tftp.wasServed(fileName);
      say('  merge: file ' + (served ? 'read' : 'NOT read') + ' (' + done.via + ', row state now ' + show(st[0]) + ')');
      return served;
    }
    return false;
  } finally { tftp.withdraw(fileName); }
}

// ---- subtrees --------------------------------------------------------------
async function snapshot(bases) {
  const m = new Map();
  for (const b of bases) {
    if (/\.0$/.test(b)) { const r = await get([b]); if (!r[0].error && !snmp.isVarbindError(r[0])) m.set(b, r[0]); continue; }
    const w = await walk(b, 2000);
    if (w.err) say('  walk of ' + nameOf(b) + ' stopped: ' + w.err);
    for (const vb of w.rows) m.set(vb.oid, vb);
    // The pool table showed only its name column on a walk (run 1): ask
    // for every column of each row it has.
    if (b === D + '.46') {
      const idx = w.rows.filter((vb) => vb.oid.startsWith(b + '.1.1.')).map((vb) => vb.oid.slice((b + '.1.1.').length));
      for (const i of idx) {
        const oids = []; for (let c = 2; c <= 16; c++) oids.push(b + '.1.' + c + '.' + i);
        const r = await get(oids);
        r.forEach((vb) => { if (!vb.error && !snmp.isVarbindError(vb)) m.set(vb.oid, vb); else say('  ' + nameOf(vb.oid) + ': ' + show(vb)); });
      }
    }
  }
  return m;
}
function printSnap(label, m) {
  say('  ' + label + ': ' + m.size + ' value(s)');
  for (const [oid, vb] of m) say('    ' + nameOf(oid) + ' = ' + show(vb));
}
function diff(a, b) {
  const added = [], removed = [], changed = [];
  for (const [oid, vb] of b) { if (!a.has(oid)) added.push(vb); else if (!same(a.get(oid), vb)) changed.push({ from: a.get(oid), to: vb }); }
  for (const [oid, vb] of a) if (!b.has(oid)) removed.push(vb);
  return { added, removed, changed, none: !added.length && !removed.length && !changed.length };
}
function printDiff(label, d, skip) {
  const sk = (vb) => skip && skip.test(nameOf(vb.oid));
  const add = d.added.filter((v) => !sk(v)), rem = d.removed.filter((v) => !sk(v)), chg = d.changed.filter((c) => !sk(c.to));
  say('  ' + label + ': ' + (add.length + rem.length + chg.length ? add.length + ' added, ' + chg.length + ' changed, ' + rem.length + ' gone' : 'no difference'));
  for (const vb of add) say('    + ' + nameOf(vb.oid) + ' = ' + show(vb));
  for (const c of chg) say('    ~ ' + nameOf(c.to.oid) + ': ' + show(c.from) + ' -> ' + show(c.to));
  for (const vb of rem) say('    - ' + nameOf(vb.oid) + ' (was ' + show(vb) + ')');
  return add.length + rem.length + chg.length === 0;
}

const verdicts = [];
function verdict(area, ok, what) { verdicts.push({ area, ok, what }); say((ok ? 'YES ' : 'NO  ') + area + ': ' + what); }

// ---- replay what the switch made, over SNMP -----------------------------------
/**
 * Groups the values the switch added into rows (table entry + index) and the
 * values it changed in rows or scalars that already existed.
 */
function rowsOf(d) {
  const rows = new Map();
  for (const vb of d.added) {
    const o = objectOf(vb.oid);
    if (!o || !o.index || o.index === '0') { (rows.get('scalar:' + vb.oid) || rows.set('scalar:' + vb.oid, { scalar: true, vbs: [] }).get('scalar:' + vb.oid)).vbs.push(vb); continue; }
    const entry = o.oid.split('.').slice(0, -1).join('.');
    const k = entry + '|' + o.index;
    if (!rows.has(k)) rows.set(k, { entry, index: o.index, vbs: [] });
    rows.get(k).vbs.push(Object.assign({ col: o }, vb));
  }
  return [...rows.values()];
}
const writable = (o) => o && (o.access === 'rw' || o.access === 'rc');
const isRowStatus = (o) => o && /RowStatus/.test(o.syntax);

async function makeRow(r, order) {
  const label = nameOf(r.entry) + ' ' + r.index;
  const rsCol = r.vbs.find((v) => isRowStatus(v.col));
  const cols = r.vbs.filter((v) => writable(v.col) && !isRowStatus(v.col)).map((v) => ({ oid: v.oid, type: v.type, value: v.value }));
  const readBack = async () => {
    const back = await get(r.vbs.map((v) => v.oid));
    const diffs = r.vbs.filter((v, i) => !same(v, back[i]) && !COUNTERS.test(nameOf(v.oid))).map((v) => nameOf(v.oid) + ' ' + show(back[r.vbs.indexOf(v)]) + ' (switch-made ' + show(v) + ')');
    return diffs;
  };
  // Made already by an earlier write (one setting fills two tables)?
  const pre = await readBack();
  if (!pre.length) { say('  ' + label + ': already there, the same, after the earlier writes'); return 'already made'; }
  if (!cols.length && !rsCol) {
    for (const x of pre) say('    differs: ' + x);
    say('  ' + label + ': read-only row the switch fills itself; not there after the writes above');
    return null;
  }
  if (!rsCol) {
    say('  ' + label + ': no RowStatus column; setting the writable columns');
    const ok = await tryForm(label + ': columns', [cols]) || await tryForm(label + ': one column per PDU', cols.map((c) => [c]));
    const d = await readBack();
    for (const x of d) say('    differs: ' + x);
    return ok && !d.length ? 'columns' : null;
  }
  const rs = rsCol.oid;
  // A column that repeats the index (a pool or parameter set's name) may be
  // refused (WrongValue on .253 for rlDhcpSrvConfParamsName).
  const noIdx = cols.filter((c) => !INDEX_COLS.test(nameOf(c.oid).split('.')[0]));
  const forms = [
    ['columns + createAndGo, one PDU', [cols.concat([I(rs, RS.createAndGo)])]],
    ...(noIdx.length !== cols.length ? [
      ['columns but the name + createAndGo, one PDU', [noIdx.concat([I(rs, RS.createAndGo)])]],
      ['createAndGo alone, then columns but the name', [[I(rs, RS.createAndGo)]].concat(noIdx.length ? [noIdx] : [])],
      ['createAndGo alone, then one column per PDU but the name', [[I(rs, RS.createAndGo)]].concat(noIdx.map((c) => [c]))]] : []),
    ['createAndGo + columns, one PDU', [[I(rs, RS.createAndGo)].concat(cols)]],
    ['createAndWait, columns, active', [[I(rs, RS.createAndWait)], cols.length ? cols : [], [I(rs, RS.active)]].filter((s) => s.length)],
    ['createAndWait, one column per PDU, active', [[I(rs, RS.createAndWait)]].concat(cols.map((c) => [c])).concat([[I(rs, RS.active)]])],
    ['createAndGo alone, then columns', [[I(rs, RS.createAndGo)]].concat(cols.length ? [cols] : [])]
  ];
  for (const [f, steps] of forms) {
    const acc = await tryForm(label + ': ' + f, steps);
    const d = await readBack();
    if (acc && !d.length) { say('    reads back the same'); return f; }
    for (const x of d) say('    differs: ' + x);
    await set([I(rs, RS.destroy)]);
  }
  void order;
  return null;
}

async function replay(area, ref, before, after, cfgRef, re, rowOrder) {
  const d = diff(before, after);
  const rows = rowsOf(d);
  // Rows others point at first; rows with nothing writable (a read-only
  // view the switch fills from another table) last.
  const ro = (r) => (r.scalar || r.vbs.some((v) => writable(v.col)) ? 0 : 1);
  rows.sort((a, b) => ro(a) - ro(b) || (rowOrder ? rowOrder(a) - rowOrder(b) : 0));
  const made = [];
  // Changed values (columns of rows that were there, and scalars).
  for (const c of d.changed) {
    const o = objectOf(c.to.oid);
    if (!writable(o)) { say('  ' + nameOf(c.to.oid) + ' changed but is read-only (' + show(c.from) + ' -> ' + show(c.to) + ')'); continue; }
    const ok = await tryForm('set ' + nameOf(c.to.oid) + ' to ' + show(c.to), [[{ oid: c.to.oid, type: c.to.type, value: c.to.value }]]);
    const back = (await get([c.to.oid]))[0];
    const good = ok && same(back, c.to);
    if (!good) say('    reads ' + show(back));
    verdict(area + ': ' + nameOf(c.to.oid), good, good ? 'set over SNMP, reads back' : 'not set (' + show(back) + ')');
  }
  for (const r of rows) {
    if (r.scalar) {
      for (const vb of r.vbs) {
        const ok = await tryForm('set ' + nameOf(vb.oid), [[{ oid: vb.oid, type: vb.type, value: vb.value }]]);
        verdict(area + ': ' + nameOf(vb.oid), ok, ok ? 'set' : 'refused');
      }
      continue;
    }
    const how = await makeRow(r);
    if (how) made.push(r);
    verdict(area + ': row ' + nameOf(r.entry) + ' ' + r.index, !!how, how ? 'made over SNMP via "' + how + '"' : 'no form made the switch-made row');
  }
  const now = await snapshot(SUBTREES[area]);
  printDiff('SNMP-made against switch-made', diff(after, now), COUNTERS);
  const cfg = areaLines(await running(), re);
  say('  running now: ' + JSON.stringify(cfg));
  const cfgSame = JSON.stringify(cfg) === JSON.stringify(cfgRef);
  verdict(area + ': running config from the SNMP writes', cfgSame, cfgSame ? 'matches the switch-made lines' : 'switch-made ' + JSON.stringify(cfgRef));
  return { d, made };
}

async function unreplay(area, d, made, before) {
  // Destroy what was made, last first; put changed values back.
  for (const r of made.slice().reverse()) {
    const rsCol = r.vbs.find((v) => isRowStatus(v.col));
    if (!rsCol) { say('  ' + nameOf(r.entry) + ' ' + r.index + ': no RowStatus; left to the CLI clean-up'); continue; }
    const ok = await tryForm('destroy ' + nameOf(r.entry) + ' ' + r.index, [[I(rsCol.oid, RS.destroy)]]) ||
      await tryForm('notInService then destroy', [[I(rsCol.oid, RS.notInService)], [I(rsCol.oid, RS.destroy)]]);
    const gone = (await get([rsCol.oid]))[0];
    const isGone = gone.type === OT.NoSuchInstance || gone.type === OT.NoSuchObject || gone.error;
    verdict(area + ': remove row ' + nameOf(r.entry) + ' ' + r.index, ok && !!isGone, isGone ? 'destroyed' : 'still there: ' + show(gone));
  }
  for (const c of d.changed.slice().reverse()) {
    if (!writable(objectOf(c.from.oid))) continue;
    const ok = await tryForm('put back ' + nameOf(c.from.oid), [[{ oid: c.from.oid, type: c.from.type, value: c.from.value }]]);
    if (!ok) say('    could not put back ' + nameOf(c.from.oid));
  }
  for (const vb of d.added.filter((v) => { const o = objectOf(v.oid); return !o || !o.index || o.index === '0'; })) say('  scalar ' + nameOf(vb.oid) + ' was new; nothing to put back');
  const now = await snapshot(SUBTREES[area]);
  return printDiff('after the SNMP removal, against the start', diff(before, now), COUNTERS);
}

/** Set a number to a value and back over SNMP. */
async function nudge(area, oid, v) {
  const orig = (await get([oid]))[0];
  if (orig.error || snmp.isVarbindError(orig)) { verdict(area + ': set ' + nameOf(oid), false, 'not readable: ' + show(orig)); return; }
  const a = await tryForm('set ' + nameOf(oid) + ' ' + orig.value + ' -> ' + v, [[{ oid, type: orig.type, value: v }]]);
  const mid = (await get([oid]))[0];
  const b = await tryForm('put back ' + nameOf(oid), [[{ oid, type: orig.type, value: orig.value }]]);
  const end = (await get([oid]))[0];
  verdict(area + ': set ' + nameOf(oid), a && b && Number(mid.value) === v && Number(end.value) === Number(orig.value),
    'read ' + show(mid) + ' in between, ' + show(end) + ' after');
}

/** Every writable switch-wide value that differs from the start goes back. */
async function putBackScalars(before) {
  for (const [oid, vb] of before) {
    if (!/\.0$/.test(oid) || !writable(objectOf(oid))) continue;
    const now = (await get([oid]))[0];
    if (same(now, vb)) continue;
    const ok = await tryForm('put back ' + nameOf(oid) + ' to ' + show(vb), [[{ oid, type: vb.type, value: vb.value }]]);
    if (!ok) say('  could not put back ' + nameOf(oid));
  }
}

/**
 * The DHCP server switch with pools present (run 1: refused WrongValue
 * with none). If still refused, once more with the relay off for that
 * moment, in case the two cannot run together; the relay goes back on.
 */
async function serverEnableTest() {
  const SRV = D + '.30.0', RELAY = D + '.25.0';
  const relay = Number((await get([RELAY]))[0].value);
  const tryOn = async (label) => {
    const ok = await tryForm(label, [[I(SRV, 1)]]);
    const v = (await get([SRV]))[0];
    say('    server switch reads ' + show(v));
    if (Number(v.value) === 1) {
      say('    running: ' + JSON.stringify(areaLines(await running(), /^ip dhcp (server|relay enable)/)));
      await tryForm('server off again', [[I(SRV, 2)]]);
    }
    return ok && Number(v.value) === 1;
  };
  let on = await tryOn('DHCP server on, pools present');
  if (!on && relay === 1) {
    await tryForm('relay off for a moment', [[I(RELAY, 2)]]);
    on = await tryOn('DHCP server on, relay off');
    const back = await tryForm('relay back on', [[I(RELAY, 1)]]);
    say('    relay reads ' + show((await get([RELAY]))[0]) + (back ? '' : ' (PUT BACK FAILED)'));
    verdict('server: DHCP server on with the relay off', on, on ? 'accepted: relay and server cannot be on together' : 'refused as well');
  } else verdict('server: DHCP server on with pools present', on, on ? 'accepted' : 'refused');
}

/** Run 1 left SYN-FIN deny off; it was on (1) before run 1. */
async function fixSynFin() {
  say('== fix ==');
  const oid = V + '.120.9.0';
  const v = (await get([oid]))[0];
  say('  rlSecuritySuiteDenySynFinTcp reads ' + show(v));
  if (Number(v.value) !== 1) await tryForm('SYN-FIN deny back on', [[I(oid, 1)]]);
  const after = (await get([oid]))[0];
  const cfg = areaLines(await running(), /syn-fin/);
  const ok = Number(after.value) === 1 && !cfg.some((l) => /^no /.test(l));
  verdict('fix: SYN-FIN deny back on as before run 1', ok, show(after) + '; running ' + JSON.stringify(cfg));
  return ok;
}

/** Turn a switch-wide setting over and back over SNMP. */
async function flip(area, oid, onV, offV) {
  const orig = (await get([oid]))[0];
  if (orig.error || snmp.isVarbindError(orig)) { verdict(area + ': flip ' + nameOf(oid), false, 'not readable: ' + show(orig)); return; }
  const cur = Number(orig.value);
  const other = cur === onV ? offV : onV;
  const a = await tryForm('flip ' + nameOf(oid) + ' ' + cur + ' -> ' + other, [[I(oid, other)]]);
  const mid = (await get([oid]))[0];
  await wait(1500);
  const b = await tryForm('flip back ' + nameOf(oid) + ' -> ' + cur, [[I(oid, cur)]]);
  const end = (await get([oid]))[0];
  verdict(area + ': flip ' + nameOf(oid), a && b && Number(mid.value) === other && Number(end.value) === cur,
    'read ' + show(mid) + ' in between, ' + show(end) + ' after');
}

// ---- areas --------------------------------------------------------------------
const SUBTREES = {
  relay: [D + '.23.0', D + '.24.0', D + '.25.0', D + '.26.0', D + '.27', D + '.28', D + '.29'],
  server: [D + '.30.0', D + '.31.0', D + '.32.0', D + '.33.0', D + '.34.0', D + '.36.0', D + '.37.0', D + '.38.0', D + '.39.0',
    D + '.45', D + '.46', D + '.47', D + '.57', D + '.48.0', D + '.49.0', D + '.50.0', D + '.51.0', D + '.52.0'],
  ipsg: [V + '.112.2', V + '.112.1.10'],
  dos: [V + '.120'],
  fix: []
};
// Values that move by themselves (counters, ages, free counts): not compared.
const INDEX_COLS = /^(rlDhcpSrvConfParamsName|rlDhcpSrvDynamicPoolName|rlDhcpSrvOptionParamsName)$/;
const COUNTERS = /AgeTime|NumOf|Free|Available|Counter|LastTimeAttack|PortMode|NumOfArp/;
const AREA_RE = {
  relay: /dhcp relay/,
  server: Object.assign(/^ip dhcp (server|excluded-address|pool|ping)/, { blocks: /^ip dhcp pool/ }),
  ipsg: /source-guard/,
  dos: /security-suite/,
  fix: /syn-fin/
};
let vlan999Made = false;
const REF = {
  relay: {
    make: 'ip dhcp relay address 192.0.2.67\ninterface vlan 999\nip dhcp relay enable\nexit',
    undo: 'no ip dhcp relay address 192.0.2.67\ninterface vlan 999\nno ip dhcp relay enable\nexit'
  },
  server: {
    make: ['ip dhcp excluded-address 203.0.113.200 203.0.113.210',
      'ip dhcp pool network sbsp-net',
      'address 203.0.113.0 255.255.255.0',
      'default-router 203.0.113.1',
      'dns-server 203.0.113.53',
      'domain-name sbsp.example',
      'lease 0 2 30',
      'exit',
      'ip dhcp pool host sbsp-host',
      'address 203.0.113.60 255.255.255.0 hardware-address 02:00:5e:10:00:01',
      'exit',
      'ip dhcp pool network sbsp-net2',
      'address low 198.51.100.100 high 198.51.100.150 255.255.255.0',
      'exit'].join('\n'),
    undo: 'no ip dhcp pool host sbsp-host\nno ip dhcp pool network sbsp-net\nno ip dhcp pool network sbsp-net2\nno ip dhcp excluded-address 203.0.113.200 203.0.113.210'
  },
  ipsg: {
    make: 'ip source-guard\ninterface gi1/0/4\nip source-guard\nexit',
    undo: 'interface gi1/0/4\nno ip source-guard\nexit\nno ip source-guard'
  },
  dos: {
    // Run 1 used global-rules-only and the interface lines made nothing;
    // this time all rule types, and the interface rules in the
    // address/prefix form. Switch-wide values are put back over SNMP from
    // the start state (run 1's "no security-suite deny syn-fin" turned a
    // default-on setting off).
    make: ['security-suite enable',
      'security-suite dos protect add back-orifice-trojan',
      'security-suite deny martian-addresses add 203.0.113.0 255.255.255.0',
      'interface gi1/0/4',
      'security-suite deny icmp 203.0.113.9/32',
      'security-suite deny fragmented 203.0.113.9/32',
      'security-suite deny syn 203.0.113.9/32 8080',
      'security-suite dos syn-attack 199 203.0.113.0/24',
      'exit'].join('\n'),
    undo: ['interface gi1/0/4',
      'no security-suite deny icmp 203.0.113.9/32',
      'no security-suite deny fragmented 203.0.113.9/32',
      'no security-suite deny syn 203.0.113.9/32 8080',
      'no security-suite dos syn-attack 203.0.113.0/24',
      'exit',
      'security-suite dos protect remove back-orifice-trojan',
      'security-suite deny martian-addresses remove 203.0.113.0 255.255.255.0',
      'no security-suite enable'].join('\n')
  }
};
// Rows that others point at go first (configuration parameters before the
// pool that names them).
const ORDER = {
  server: (r) => ({ '47': 1, '57': 2, '46': 3, '45': 4 }[r.entry.split('.').slice(-2, -1)[0]] || 9)
};
const FLIPS = {
  relay: [[D + '.25.0', 1, 2]],
  server: [[D + '.30.0', 1, 2]],
  ipsg: [[V + '.112.2.2.0', 1, 2]],
  dos: [[V + '.120.9.0', 1, 2], [V + '.120.4.0', 1, 2], [V + '.120.10.0', 2, 3]],
  fix: []
};
// Values set and put back over SNMP (a number, not an on/off).
const NUDGES = {
  dos: [[V + '.120.11.0', 90], [V + '.120.12.0', 90]]
};

async function probeArea(area, cfgStart) {
  say('== ' + area + ' ==');
  const before = await snapshot(SUBTREES[area]);
  printSnap('as found', before);
  const cfgBefore = areaLines(cfgStart, AREA_RE[area]);
  say('  running as found: ' + JSON.stringify(cfgBefore));
  if (readOnly) return true;

  say('-- switch-made reference');
  if (!(await merge(REF[area].make))) say('  the switch did not read the file');
  const after = await snapshot(SUBTREES[area]);
  const dRef = diff(before, after);
  printDiff('the switch made', dRef);
  const cfgRef = areaLines(await running(), AREA_RE[area]);
  say('  running with the reference: ' + JSON.stringify(cfgRef));
  verdict(area + ': reference made from CLI lines', !dRef.none, dRef.added.length + ' added, ' + dRef.changed.length + ' changed');
  if (area === 'server') await serverEnableTest();

  say('-- take the reference out with the CLI');
  await merge(REF[area].undo);
  const cleared = await snapshot(SUBTREES[area]);
  const clearedSame = printDiff('after the CLI "no" lines, against the start', diff(before, cleared), COUNTERS);
  if (!clearedSame) say('  (the SNMP replay starts from this state)');

  if (!dRef.none) {
    say('-- the same over SNMP');
    const { d, made } = await replay(area, null, before, after, cfgRef, AREA_RE[area], ORDER[area]);
    say('-- remove it over SNMP');
    await unreplay(area, d, made, before);
  }

  for (const [oid, on, off] of FLIPS[area] || []) await flip(area, oid, on, off);
  for (const [oid, v] of NUDGES[area] || []) await nudge(area, oid, v);

  // Switch-wide values go back to the start over SNMP.
  await putBackScalars(before);

  // Whatever is left goes with the CLI lines; the start state decides.
  let end = await snapshot(SUBTREES[area]);
  if (!diff(before, end).none) {
    say('-- clean up with the CLI');
    await merge(REF[area].undo);
    end = await snapshot(SUBTREES[area]);
  }
  const clean = printDiff('at the end, against the start', diff(before, end), COUNTERS);
  return clean;
}

async function main() {
  const http = require('http');
  const up = await new Promise((r) => {
    const req = http.get({ host: '127.0.0.1', port: 3000, path: '/', timeout: 1500 }, (res) => { res.resume(); r(true); });
    req.on('error', () => r(false));
    req.on('timeout', () => { req.destroy(); r(false); });
  });
  if (up && !readOnly && !process.env.SBS_SERVICE_RUNNING_OK) {
    console.error('The SBS Management Tool is running on this PC (port 3000). Stop it first (it holds the TFTP port), then run this again.');
    process.exit(3);
  }
  const sys = await get([SYS_NAME]);
  if (snmp.isVarbindError(sys[0]) || sys[0].error) { say('Switch not answering: ' + (sys[0].error || show(sys[0]))); process.exit(4); }
  say('Switch answers; probing ' + only.join(', ') + (readOnly ? ' (read only)' : ''));
  const ifNames = await walk('1.3.6.1.2.1.31.1.1.1.1', 200);
  const port4 = ifNames.rows.find((vb) => /^gi1\/0\/4$/i.test(String(vb.value)));
  say('gi1/0/4 is ifIndex ' + (port4 ? port4.oid.split('.').pop() : 'unknown') + '; interfaces named: ' + ifNames.rows.length);
  const vlanIf = ifNames.rows.filter((vb) => /^vlan/i.test(String(vb.value))).map((vb) => String(vb.value) + '=' + vb.oid.split('.').pop());
  say('VLAN interfaces: ' + vlanIf.join(', '));

  // The run-1 repair goes first, so the start state below is the one to
  // come back to.
  const results = {};
  if (only.includes('fix') && !readOnly) {
    try { results.fix = await fixSynFin(); } catch (e) { say('ERROR in fix: ' + (e.stack || e.message)); results.fix = false; }
  }
  const cfgStart = readOnly ? '' : await running();
  if (!readOnly) say('running configuration read: ' + cfgStart.split('\n').length + ' lines');
  const v999 = (await get([VLAN_STATUS + '.999']))[0];
  if (!readOnly && only.includes('relay') && (v999.error || snmp.isVarbindError(v999))) {
    say('VLAN 999 is missing; making it for the relay test');
    await merge('vlan database\nvlan 999\nexit');
    vlan999Made = true;
  }
  for (const a of only.filter((x) => x !== 'fix')) {
    try { results[a] = await probeArea(a, cfgStart); } catch (e) { say('ERROR in ' + a + ': ' + (e.stack || e.message)); results[a] = false; }
  }
  const diffs = [];
  if (!readOnly) {
    if (vlan999Made) { await merge('vlan database\nno vlan 999\nexit'); }
    const cfgEnd = await running();
    if (results.fix === false) diffs.push('fix: SYN-FIN deny is not back on');
    for (const a of only.filter((x) => x !== 'fix')) {
      const x = JSON.stringify(areaLines(cfgStart, AREA_RE[a]));
      const y = JSON.stringify(areaLines(cfgEnd, AREA_RE[a]));
      if (x !== y) diffs.push(a + ' running lines: before ' + x + ' after ' + y);
      if (!results[a]) diffs.push(a + ': SNMP values differ from the start (see above)');
    }
    const vl = (await get([VLAN_STATUS + '.999']))[0];
    if (Boolean(v999.error || snmp.isVarbindError(v999)) !== Boolean(vl.error || snmp.isVarbindError(vl))) diffs.push('VLAN 999 ' + (vlan999Made ? 'was not removed' : 'is gone'));
  }
  say('== Summary ==');
  for (const v of verdicts) say((v.ok ? 'YES ' : 'NO  ') + v.area + ': ' + v.what);
  if (readOnly) say('CLEAN: read only, nothing changed');
  else say(diffs.length ? 'NOT CLEAN: ' + diffs.join(' | ') : 'CLEAN: the probed areas read as they did before; nothing saved to startup');
  try { sess.close(); } catch (e) {}
  try { tftp.stop && tftp.stop(); } catch (e) {}
  setTimeout(() => process.exit(0), 300);
}

main().catch((e) => { console.error(e); process.exit(1); });
