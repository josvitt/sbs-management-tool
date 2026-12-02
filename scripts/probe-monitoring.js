'use strict';

/**
 * Probe: how a Cisco C1200/C1300 stores loopback detection, jumbo frames,
 * RMON (alarms, events, history) and sFlow, and which SNMP forms write them.
 *
 *   node scripts/probe-monitoring.js <switch address> [--only=lbd,jumbo,rmon,sflow]
 *
 * For each area it reads what is there, has the switch make a reference
 * setting itself where the area has rows (a few configuration lines merged
 * into the RUNNING configuration over TFTP, the same as typing them at the
 * CLI), decodes those rows byte for byte, then tries the SNMP forms that
 * should make the same setting, reads each back, and puts everything back.
 * Never saves the configuration (no copy to startup) and never reboots.
 *
 * Touched, then put back:
 *   lbd    the detection interval and mode (each changed for a moment),
 *          detection on gi1/0/4, and the switch-wide switch for about six
 *          seconds. Before that, detection is turned off on every other
 *          port (it does nothing while the switch-wide setting is off), so
 *          only the empty test port is watched; they are turned back on.
 *   jumbo  the "after reset" setting, flipped and put back. It takes effect
 *          only at a reboot, and none is done.
 *   rmon   event, alarm and history rows at free indexes from 21 up, owner
 *          "sbsp...", made by CLI and over SNMP, then deleted. Events only
 *          log; the alarm watches gi1/0/4's received bytes.
 *   sflow  one unclaimed receiver (the TEST-NET address 192.0.2.50/.51,
 *          which goes nowhere) and gi1/0/4's flow and counter samplers.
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
const only = onlyArg ? onlyArg.split(',') : ['lbd', 'jumbo', 'rmon', 'sflow'];
const community = process.env.SBS_COMM;
if (!host || !community) { console.error('Usage: SBS_COMM=<community> node scripts/probe-monitoring.js <address> [--only=lbd,jumbo,rmon,sflow]'); process.exit(2); }
const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
const session = () => core.buildSnmpSession(target);
const sess = session();
const tftpPort = Number(process.env.TFTP_PORT) || undefined;
const TEST_IF = 4;   // gi1/0/4

const OT = snmp.ObjectType;
const V = '1.3.6.1.4.1.9.6.1.101';
const LBD = V + '.127';
const LBD_S = { enable: LBD + '.1.0', interval: LBD + '.2.0', mode: LBD + '.3.0' };
const JUMBO_S = { current: V + '.91.1.0', afterReset: V + '.91.2.0' };
const PRESENT_MTU = V + '.54.43.1.4';
const RMON = '1.3.6.1.2.1.16';
const ES_ENTRY = RMON + '.1.1.1';
const HC_ENTRY = RMON + '.2.1.1';
const HIST_ENTRY = RMON + '.2.2.1';
const AL_ENTRY = RMON + '.3.1.1';
const EV_ENTRY = RMON + '.9.1.1';
const LOG_ENTRY = RMON + '.9.2.1';
const RMON_S = {
  rlRmonMibVersion: V + '.49.1.0', rlRmonQuotaBucket: V + '.49.2.0', rlRmonMaxGlobalBuckets: V + '.49.3.0',
  maxLogEntries: V + '.29.8.13.1.0', maxLogAfterReset: V + '.29.8.13.2.0',
  maxHistoryEntries: V + '.29.8.13.3.0', maxHistoryAfterReset: V + '.29.8.13.4.0'
};
const SF = '1.3.6.1.4.1.14706.1.1';
const SFLOW_S = { version: SF + '.1.0', agentAddrType: SF + '.2.0', agentAddr: SF + '.3.0' };
const RCVR = SF + '.4.1';
const FS = SF + '.5.1';
const CP = SF + '.6.1';
const RLSFLOW = V + '.147';
const SYS_NAME = '1.3.6.1.2.1.1.5.0';
const SYS_DESCR = '1.3.6.1.2.1.1.1.0';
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
  lbd: /loopback-detection/,
  jumbo: /jumbo/,
  rmon: /^\s*(no )?rmon\b/,
  sflow: /sflow/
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

const OCT = S;

// ---- small helpers -----------------------------------------------------------
const val = (vb) => (vb && !snmp.isVarbindError(vb) && !vb.error ? vb.value : undefined);
const numOf = (vb) => { const v = val(vb); return v === undefined ? null : Number(v); };
const bufEq = (vb, s) => { const v = val(vb); return Buffer.isBuffer(v) && v.equals(Buffer.isBuffer(s) ? s : Buffer.from(String(s), 'latin1')); };
const OIDV = (oid, value) => ({ oid, type: OT.OID, value });
const ipHex = (ip) => Buffer.from(ip.split('.').map(Number));
const IF_OID = (ifx) => '1.3.6.1.2.1.2.2.1.1.' + ifx;
/** The rows of a table as Map(index -> Map(column -> varbind)). */
async function tableRows(entry, max) {
  const w = await walk(entry, max || 3000);
  const rows = new Map();
  for (const vb of w.rows) {
    const rest = vb.oid.slice(entry.length + 1);
    const dot = rest.indexOf('.');
    const col = Number(rest.slice(0, dot)), idx = rest.slice(dot + 1);
    if (!rows.has(idx)) rows.set(idx, new Map());
    rows.get(idx).set(col, vb);
  }
  return { rows, err: w.err };
}
function sayRow(label, entry, idx, cols) {
  if (!cols) { say('  ' + label + ' [' + idx + ']: (no row)'); return; }
  say('  ' + label + ' [' + idx + ']:');
  for (const [c, vb] of Array.from(cols.entries()).sort((a, b) => a[0] - b[0])) say('    .' + c + ' = ' + show(vb));
}
async function rowAt(entry, idx, colList) {
  const vbs = await get(colList.map((c) => entry + '.' + c + '.' + idx));
  const m = new Map();
  colList.forEach((c, i) => { if (val(vbs[i]) !== undefined) m.set(c, vbs[i]); });
  return m.size ? m : null;
}
async function runningArea(key) { return areaLines(await running(), AREA[key]); }
/** Try forms in turn; each is [label, steps]; readsBack decides; undo between forms. */
async function forms(what, list, readsBack, undo) {
  for (const [label, steps] of list) {
    const accepted = await tryForm(label, steps);
    const back = await readsBack();
    say('    reads back: ' + (back ? 'yes' : 'no'));
    if (accepted && back) return label;
    if (undo) await undo();
  }
  return null;
}

// ============================================================================
// Loopback detection (CISCOSB-lbd.mib, rlLbd V.127)
async function probeLbd() {
  say('== Loopback detection ==');
  const g = await getMap(LBD_S);
  for (const k of Object.keys(g)) say('  ' + k + ' = ' + show(g[k]));
  const t = await tableRows(LBD + '.4.1', 2000);
  const admin = new Map(), oper = new Map();
  for (const [idx, cols] of t.rows) { admin.set(Number(idx), numOf(cols.get(1))); oper.set(Number(idx), numOf(cols.get(2))); }
  const count = (m, v) => Array.from(m.values()).filter((x) => x === v).length;
  say('  rlLbdPortTable: ' + t.rows.size + ' rows; admin enabled ' + count(admin, 1) + ', disabled ' + count(admin, 2) +
    '; oper inactive ' + count(oper, 1) + ', active ' + count(oper, 2) + ', loopDetected ' + count(oper, 3) + (t.err ? ' (walk stopped: ' + t.err + ')' : ''));
  say('  indexes: ' + Array.from(t.rows.keys()).slice(0, 60).join(','));
  sayRow('gi1/0/4', LBD + '.4.1', TEST_IF, t.rows.get(String(TEST_IF)));

  // Interval
  const curInt = numOf(g.interval);
  if (curInt != null) {
    const want = curInt === 45 ? 50 : 45;
    say('-- SNMP: detection interval ' + curInt + ' -> ' + want);
    const via = await forms('interval', [['rlLbdDetectionInterval', [[I(LBD_S.interval, want)]]]],
      async () => numOf((await getMap({ x: LBD_S.interval })).x) === want);
    const cfg = await runningArea('lbd');
    say('  running: ' + JSON.stringify(cfg));
    verdict('lbd interval', !!via && cfg.some((l) => l.indexOf('interval ' + want) >= 0), via ? 'set over SNMP; running shows ' + JSON.stringify(cfg) : 'refused');
    await tryForm('put the interval back', [[I(LBD_S.interval, curInt)]]);
  }

  // Mode: try each other value, read back, put back
  const curMode = numOf(g.mode);
  if (curMode != null) {
    for (const m of [1, 2, 3, 4]) {
      if (m === curMode) continue;
      say('-- SNMP: mode ' + curMode + ' -> ' + m);
      const ok = await tryForm('rlLbdMode ' + m, [[I(LBD_S.mode, m)]]);
      const now = numOf((await getMap({ x: LBD_S.mode })).x);
      say('    reads back ' + now);
      verdict('lbd mode ' + m, ok && now === m, ok ? 'accepted, reads ' + now : 'refused');
      if (ok) await tryForm('put the mode back', [[I(LBD_S.mode, curMode)]]);
    }
  }

  // Port admin on the test port
  const curAdmin = admin.get(TEST_IF);
  if (curAdmin != null) {
    const want = curAdmin === 1 ? 2 : 1;
    say('-- SNMP: gi1/0/4 admin ' + curAdmin + ' -> ' + want);
    const via = await forms('port admin', [['rlLbdPortAdminStatus', [[I(LBD + '.4.1.1.' + TEST_IF, want)]]]],
      async () => numOf((await get([LBD + '.4.1.1.' + TEST_IF]))[0]) === want);
    const cfg = await runningArea('lbd');
    say('  running: ' + JSON.stringify(cfg));
    verdict('lbd port admin', !!via, via ? 'set over SNMP; running ' + JSON.stringify(cfg) : 'refused');
    await tryForm('put gi1/0/4 back', [[I(LBD + '.4.1.1.' + TEST_IF, curAdmin)]]);
  }

  // Global enable, with every other port's detection off first so only
  // the empty test port is watched for those few seconds.
  if (numOf(g.enable) === 2) {
    const others = Array.from(admin.entries()).filter(([i, a]) => i !== TEST_IF && a === 1).map(([i]) => i);
    say('-- global enable: first turning detection off on ' + others.length + ' other port(s) (no effect while the switch-wide setting is off)');
    const turnedOff = [];
    let allOff = true;
    for (const i of others) {
      const r = await set([I(LBD + '.4.1.1.' + i, 2)]);
      if (r.ok) turnedOff.push(i); else { allOff = false; say('    port ' + i + ' refused: ' + r.err); break; }
    }
    const testWas = admin.get(TEST_IF);
    if (allOff) {
      if (testWas !== 1) await tryForm('gi1/0/4 on', [[I(LBD + '.4.1.1.' + TEST_IF, 1)]]);
      say('-- SNMP: rlLbdEnable true(1)');
      const ok = await tryForm('rlLbdEnable 1', [[I(LBD_S.enable, 1)]]);
      await wait(6000);
      const now = await getMap(LBD_S);
      const o = await get([LBD + '.4.1.2.' + TEST_IF]);
      say('    enable reads ' + show(now.enable) + '; gi1/0/4 oper ' + show(o[0]));
      const cfg = await runningArea('lbd');
      say('  running: ' + JSON.stringify(cfg));
      verdict('lbd global enable', ok && numOf(now.enable) === 1, ok ? 'set over SNMP; running ' + JSON.stringify(cfg) : 'refused');
      await tryForm('rlLbdEnable 2 (back off)', [[I(LBD_S.enable, 2)]]);
      say('    enable now ' + show((await getMap({ x: LBD_S.enable })).x));
      if (testWas !== 1 && testWas != null) await tryForm('gi1/0/4 back', [[I(LBD + '.4.1.1.' + TEST_IF, testWas)]]);
    } else {
      verdict('lbd global enable', false, 'not tried: a port refused having detection turned off first');
    }
    let back = 0;
    for (const i of turnedOff) { const r = await set([I(LBD + '.4.1.1.' + i, 1)]); if (r.ok) back++; else say('    port ' + i + ' NOT put back: ' + r.err); }
    say('  ' + back + ' of ' + turnedOff.length + ' port(s) put back on');
  } else {
    say('-- global enable not tried: detection is already on switch-wide, and turning it off would leave the switch unprotected');
  }
}

// ============================================================================
// Jumbo frames (CISCOSB-jumboframes-mib.mib, V.91)
async function probeJumbo() {
  say('== Jumbo frames ==');
  const g = await getMap(JUMBO_S);
  for (const k of Object.keys(g)) say('  ' + k + ' = ' + show(g[k]));
  const mtu = await get(['1.3.6.1.2.1.2.2.1.4.' + TEST_IF, PRESENT_MTU + '.' + TEST_IF]);
  say('  ifMtu.' + TEST_IF + ' = ' + show(mtu[0]) + '; rlifPresentMtu.' + TEST_IF + ' = ' + show(mtu[1]));
  const cur = numOf(g.afterReset);
  if (cur == null) { verdict('jumbo', false, 'rlJumboFramesStatusAfterReset not answered'); return; }
  const want = cur === 1 ? 2 : 1;
  say('-- SNMP: after-reset ' + cur + ' -> ' + want + ' (takes effect only at a reboot; none is done)');
  const via = await forms('jumbo', [['rlJumboFramesStatusAfterReset', [[I(JUMBO_S.afterReset, want)]]]],
    async () => numOf((await getMap({ x: JUMBO_S.afterReset })).x) === want);
  const now = await getMap(JUMBO_S);
  say('    current ' + show(now.current) + ', after reset ' + show(now.afterReset));
  const cfg = await runningArea('jumbo');
  say('  running: ' + JSON.stringify(cfg));
  verdict('jumbo after reset', !!via, via ? 'set over SNMP; running ' + JSON.stringify(cfg) : 'refused');
  await tryForm('put after-reset back to ' + cur, [[I(JUMBO_S.afterReset, cur)]]);
  say('    after reset now ' + show((await getMap({ x: JUMBO_S.afterReset })).x));
}

// ============================================================================
// RMON (rfc1757: etherStats, historyControl, alarm, event, log)
const EV_COLS = [1, 2, 3, 4, 5, 6, 7];
const AL_COLS = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];
const HC_COLS = [1, 2, 3, 4, 5, 6, 7];
const ES = { valid: 1, createRequest: 2, underCreation: 3, invalid: 4 };
async function freeIndex(entry, from) {
  const t = await tableRows(entry, 3000);
  let i = from;
  while (t.rows.has(String(i))) i++;
  return i;
}
async function probeRmon() {
  say('== RMON ==');
  const c = await getMap(RMON_S);
  for (const k of Object.keys(c)) say('  ' + k + ' = ' + show(c[k]));
  for (const [name, entry, colsToShow, max] of [
    ['etherStatsTable (control columns)', ES_ENTRY, [1, 2, 20, 21], 6],
    ['historyControlTable', HC_ENTRY, HC_COLS, 50],
    ['alarmTable', AL_ENTRY, AL_COLS, 50],
    ['eventTable', EV_ENTRY, EV_COLS, 50],
    ['logTable', LOG_ENTRY, [1, 2, 3, 4], 20]
  ]) {
    const t = await tableRows(entry, 4000);
    say('  ' + name + ': ' + t.rows.size + ' row(s)' + (t.err ? ' (walk stopped: ' + t.err + ')' : ''));
    let n = 0;
    for (const [idx, cols] of t.rows) {
      if (n++ >= max) break;
      const keep = new Map(Array.from(cols.entries()).filter(([k]) => colsToShow.indexOf(k) >= 0));
      sayRow(name.split(' ')[0], entry, idx, keep);
    }
  }
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.rmon)));

  // ---- switch-made reference rows
  const R = Math.max(await freeIndex(EV_ENTRY, 21), await freeIndex(AL_ENTRY, 21), await freeIndex(HC_ENTRY, 21));
  say('-- switch-made rows at index ' + R);
  await merge('rmon event ' + R + ' log description sbsp-probe owner sbsp');
  let ev = await rowAt(EV_ENTRY, R, EV_COLS);
  sayRow('event (log)', EV_ENTRY, R, ev);
  await merge('rmon event ' + (R + 1) + ' log-trap community sbspcomm description sbsp-probe2 owner sbsp');
  sayRow('event (log-trap with community)', EV_ENTRY, R + 1, await rowAt(EV_ENTRY, R + 1, EV_COLS));
  for (const line of [
    'rmon alarm ' + R + ' 1.3.6.1.2.1.2.2.1.10.' + TEST_IF + ' 60 1000000000 100 ' + R + ' ' + R + ' type delta startup rising-falling owner sbsp',
    'rmon alarm ' + R + ' 1.3.6.1.2.1.2.2.1.10.' + TEST_IF + ' 60 1000000000 100 ' + R + ' ' + R + ' type delta owner sbsp',
    'rmon alarm ' + R + ' 1.3.6.1.2.1.2.2.1.10.' + TEST_IF + ' 60 1000000000 100 ' + R + ' ' + R
  ]) {
    say('  merge: ' + line);
    await merge(line);
    if (await rowAt(AL_ENTRY, R, [12])) break;
  }
  const al = await rowAt(AL_ENTRY, R, AL_COLS);
  sayRow('alarm', AL_ENTRY, R, al);
  await merge('interface gi1/0/' + TEST_IF + '\nrmon collection stats ' + R + ' owner sbsp buckets 10 interval 60\nexit');
  const hc = await rowAt(HC_ENTRY, R, HC_COLS);
  sayRow('history control', HC_ENTRY, R, hc);
  const hist = await tableRows(HIST_ENTRY + '.1.' + R, 50).catch(() => null);
  say('  etherHistory rows under ' + R + ': ' + (hist ? hist.rows.size : 0));
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.rmon)));

  // ---- SNMP-made rows at S, encoded from the switch's own rows
  const S2 = R + 2;
  const OWN = 'sbsp-snmp';
  const evCols = [OCT(EV_ENTRY + '.2.' + S2, 'sbsp-snmp-event'), I(EV_ENTRY + '.3.' + S2, 2), OCT(EV_ENTRY + '.4.' + S2, ''), OCT(EV_ENTRY + '.6.' + S2, OWN)];
  const evSt = (v) => I(EV_ENTRY + '.7.' + S2, v);
  const evOk = async () => { const r = await rowAt(EV_ENTRY, S2, [2, 7]); return !!r && numOf(r.get(7)) === 1 && bufEq(r.get(2), 'sbsp-snmp-event'); };
  const evUndo = async () => { await set([evSt(ES.invalid)]); };
  say('-- SNMP: event ' + S2);
  const evVia = await forms('event', [
    ['createRequest, columns, valid', [[evSt(ES.createRequest)], evCols, [evSt(ES.valid)]]],
    ['createRequest with columns, then valid', [[evSt(ES.createRequest)].concat(evCols), [evSt(ES.valid)]]],
    ['columns and valid in one PDU', [evCols.concat([evSt(ES.valid)])]],
    ['createAndGo(4) with columns', [[evSt(4)].concat(evCols)]]
  ], evOk, evUndo);
  sayRow('event (SNMP)', EV_ENTRY, S2, await rowAt(EV_ENTRY, S2, EV_COLS));
  verdict('rmon event create', !!evVia, evVia || 'no form read back');

  const alCols = [I(AL_ENTRY + '.2.' + S2, 60), OIDV(AL_ENTRY + '.3.' + S2, '1.3.6.1.2.1.2.2.1.10.' + TEST_IF), I(AL_ENTRY + '.4.' + S2, 2),
    I(AL_ENTRY + '.6.' + S2, 3), I(AL_ENTRY + '.7.' + S2, 1000000000), I(AL_ENTRY + '.8.' + S2, 100),
    I(AL_ENTRY + '.9.' + S2, evVia ? S2 : R), I(AL_ENTRY + '.10.' + S2, evVia ? S2 : R), OCT(AL_ENTRY + '.11.' + S2, OWN)];
  const alSt = (v) => I(AL_ENTRY + '.12.' + S2, v);
  const alOk = async () => { const r = await rowAt(AL_ENTRY, S2, [7, 12]); return !!r && numOf(r.get(12)) === 1 && numOf(r.get(7)) === 1000000000; };
  say('-- SNMP: alarm ' + S2);
  const alVia = await forms('alarm', [
    ['createRequest, columns, valid', [[alSt(ES.createRequest)], alCols, [alSt(ES.valid)]]],
    ['createRequest with columns, then valid', [[alSt(ES.createRequest)].concat(alCols), [alSt(ES.valid)]]],
    ['columns and valid in one PDU', [alCols.concat([alSt(ES.valid)])]],
    ['createAndGo(4) with columns', [[alSt(4)].concat(alCols)]]
  ], alOk, async () => { await set([alSt(ES.invalid)]); });
  sayRow('alarm (SNMP)', AL_ENTRY, S2, await rowAt(AL_ENTRY, S2, AL_COLS));
  verdict('rmon alarm create', !!alVia, alVia || 'no form read back');
  if (alVia) {
    say('-- SNMP: change the rising threshold of a valid alarm');
    const chVia = await forms('alarm edit', [
      ['the column alone', [[I(AL_ENTRY + '.7.' + S2, 900000000)]]],
      ['underCreation, column, valid', [[alSt(ES.underCreation)], [I(AL_ENTRY + '.7.' + S2, 900000000)], [alSt(ES.valid)]]]
    ], async () => { const r = await rowAt(AL_ENTRY, S2, [7, 12]); return !!r && numOf(r.get(7)) === 900000000 && numOf(r.get(12)) === 1; });
    verdict('rmon alarm edit', !!chVia, chVia || 'no form read back');
  }

  const hcCols = [OIDV(HC_ENTRY + '.2.' + S2, IF_OID(TEST_IF)), I(HC_ENTRY + '.3.' + S2, 10), I(HC_ENTRY + '.5.' + S2, 60), OCT(HC_ENTRY + '.6.' + S2, OWN)];
  const hcSt = (v) => I(HC_ENTRY + '.7.' + S2, v);
  const hcOk = async () => { const r = await rowAt(HC_ENTRY, S2, [2, 7]); return !!r && numOf(r.get(7)) === 1; };
  say('-- SNMP: history control ' + S2);
  const hcVia = await forms('history', [
    ['createRequest, columns, valid', [[hcSt(ES.createRequest)], hcCols, [hcSt(ES.valid)]]],
    ['createRequest with columns, then valid', [[hcSt(ES.createRequest)].concat(hcCols), [hcSt(ES.valid)]]],
    ['columns and valid in one PDU', [hcCols.concat([hcSt(ES.valid)])]],
    ['createAndGo(4) with columns', [[hcSt(4)].concat(hcCols)]]
  ], hcOk, async () => { await set([hcSt(ES.invalid)]); });
  sayRow('history control (SNMP)', HC_ENTRY, S2, await rowAt(HC_ENTRY, S2, HC_COLS));
  verdict('rmon history create', !!hcVia, hcVia || 'no form read back');
  say('  running with both sets: ' + JSON.stringify(areaLines(await running(), AREA.rmon)));

  // ---- delete: the SNMP rows, then the switch-made rows, over SNMP
  say('-- SNMP: delete (invalid) the SNMP rows, then the switch-made rows');
  for (const [name, entry, stCol, idx] of [
    ['alarm', AL_ENTRY, 12, S2], ['history', HC_ENTRY, 7, S2], ['event', EV_ENTRY, 7, S2],
    ['alarm (switch-made)', AL_ENTRY, 12, R], ['history (switch-made)', HC_ENTRY, 7, R],
    ['event (switch-made)', EV_ENTRY, 7, R], ['event 2 (switch-made)', EV_ENTRY, 7, R + 1]
  ]) {
    if (!(await rowAt(entry, idx, [stCol]))) { say('  ' + name + ' ' + idx + ': no row'); continue; }
    const ok = await tryForm('delete ' + name + ' ' + idx, [[I(entry + '.' + stCol + '.' + idx, ES.invalid)]]);
    const gone = !(await rowAt(entry, idx, [stCol]));
    verdict('rmon delete ' + name, ok && gone, gone ? 'gone' : 'still there');
  }
  await rmonCleanup();
}
/** Anything this probe made that is still there (owner sbsp...), removed by CLI. */
async function rmonCleanup() {
  const lines = [];
  for (const [entry, ownCol, stCol, cmd] of [[AL_ENTRY, 11, 12, 'no rmon alarm '], [EV_ENTRY, 6, 7, 'no rmon event ']]) {
    const t = await tableRows(entry, 4000);
    for (const [idx, cols] of t.rows) {
      const o = val(cols.get(ownCol));
      if (Buffer.isBuffer(o) && /^sbsp/.test(o.toString('latin1'))) {
        const r = await set([I(entry + '.' + stCol + '.' + idx, ES.invalid)]);
        if (!r.ok || (await rowAt(entry, idx, [stCol]))) lines.push(cmd + idx);
      }
    }
  }
  const h = await tableRows(HC_ENTRY, 4000);
  for (const [idx, cols] of h.rows) {
    const o = val(cols.get(6));
    if (Buffer.isBuffer(o) && /^sbsp/.test(o.toString('latin1'))) {
      const r = await set([I(HC_ENTRY + '.7.' + idx, ES.invalid)]);
      if (!r.ok || (await rowAt(HC_ENTRY, idx, [7]))) lines.push('interface gi1/0/' + TEST_IF + '\nno rmon collection stats ' + idx + '\nexit');
    }
  }
  if (lines.length) { say('  cleanup by CLI: ' + JSON.stringify(lines)); await merge(lines.join('\n')); }
}

// ============================================================================
// sFlow (rfc3176, 1.3.6.1.4.1.14706.1.1)
async function probeSflow() {
  say('== sFlow ==');
  const g = await getMap(SFLOW_S);
  for (const k of Object.keys(g)) say('  ' + k + ' = ' + show(g[k]));
  const rc = await tableRows(RCVR, 500);
  say('  sFlowRcvrTable: ' + rc.rows.size + ' row(s)');
  for (const [idx, cols] of rc.rows) sayRow('receiver', RCVR, idx, cols);
  const fs0 = await tableRows(FS, 3000);
  const cp0 = await tableRows(CP, 3000);
  say('  sFlowFsTable: ' + fs0.rows.size + ' row(s); first keys ' + JSON.stringify(Array.from(fs0.rows.keys()).slice(0, 4)));
  say('  sFlowCpTable: ' + cp0.rows.size + ' row(s); first keys ' + JSON.stringify(Array.from(cp0.rows.keys()).slice(0, 4)));
  const mine = (t) => Array.from(t.rows.keys()).filter((k) => k.indexOf(IF_OID(TEST_IF) + '.') >= 0 || k.endsWith(IF_OID(TEST_IF)));
  for (const k of mine(fs0)) sayRow('flow sampler gi1/0/4', FS, k, fs0.rows.get(k));
  for (const k of mine(cp0)) sayRow('counter poller gi1/0/4', CP, k, cp0.rows.get(k));
  const st = await walk(RLSFLOW, 200);
  say('  rlsFlow: ' + st.rows.length + ' value(s)');
  for (const vb of st.rows.slice(0, 12)) say('    ' + vb.oid.slice(RLSFLOW.length + 1) + ' = ' + show(vb));
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.sflow)));

  const free = Array.from(rc.rows.entries()).filter(([, cols]) => { const o = val(cols.get(2)); return !o || (Buffer.isBuffer(o) && !o.length); }).map(([i]) => Number(i));
  if (!free.length) { verdict('sflow', false, 'no unclaimed receiver row to test with'); return; }
  const R = free[free.length - 1];
  const RCOLS = [2, 3, 4, 5, 6, 7, 8];

  // ---- switch-made
  say('-- switch-made receiver ' + R + ' and gi1/0/4 samplers');
  await merge('sflow receiver ' + R + ' 192.0.2.50 port 6344 max-datagram-size 1200');
  let ref = await rowAt(RCVR, R, RCOLS);
  sayRow('receiver (switch-made)', RCVR, R, ref);
  await merge('interface gi1/0/' + TEST_IF + '\nsflow flow-sampling 1024 ' + R + ' max-header-size 128\nsflow counters-sampling 120 ' + R + '\nexit');
  const fs1 = await tableRows(FS, 3000);
  const cp1 = await tableRows(CP, 3000);
  const fsKeys = mine(fs1), cpKeys = mine(cp1);
  for (const k of fsKeys) sayRow('flow sampler (switch-made)', FS, k, fs1.rows.get(k));
  for (const k of cpKeys) sayRow('counter poller (switch-made)', CP, k, cp1.rows.get(k));
  const newFs = Array.from(fs1.rows.keys()).filter((k) => !fs0.rows.has(k));
  const newCp = Array.from(cp1.rows.keys()).filter((k) => !cp0.rows.has(k));
  if (newFs.length || newCp.length) say('  rows that appeared: fs ' + JSON.stringify(newFs) + ', cp ' + JSON.stringify(newCp));
  say('  running: ' + JSON.stringify(areaLines(await running(), AREA.sflow)));

  // ---- removed over SNMP (tests the clear path on switch-made rows)
  say('-- SNMP: release the switch-made samplers and receiver');
  for (const k of fsKeys) await tryForm('fs ' + k + ' receiver 0', [[I(FS + '.3.' + k, 0)]]);
  for (const k of cpKeys) await tryForm('cp ' + k + ' receiver 0', [[I(CP + '.3.' + k, 0)]]);
  await tryForm('receiver ' + R + ' owner empty', [[OCT(RCVR + '.2.' + R, '')]]);
  for (const k of fsKeys) sayRow('flow sampler after', FS, k, await rowAt(FS, k, [3, 4, 5]));
  for (const k of cpKeys) sayRow('counter poller after', CP, k, await rowAt(CP, k, [3, 4]));
  sayRow('receiver after', RCVR, R, await rowAt(RCVR, R, RCOLS));
  const cfgCleared = areaLines(await running(), AREA.sflow);
  say('  running: ' + JSON.stringify(cfgCleared));
  verdict('sflow release over SNMP', JSON.stringify(cfgCleared) === JSON.stringify(sflowBefore), 'running after: ' + JSON.stringify(cfgCleared));

  // ---- made over SNMP, encoded from the switch-made row
  const refOwner = ref && val(ref.get(2));
  const refTimeout = ref ? numOf(ref.get(3)) : null;
  say('-- SNMP: receiver ' + R + ' (switch-made owner ' + (refOwner ? JSON.stringify(refOwner.toString('latin1')) : '?') + ', timeout ' + refTimeout + ')');
  const at = (c) => RCVR + '.' + c + '.' + R;
  const rest = [I(at(4), 1200), I(at(5), 1), OCT(at(6), ipHex('192.0.2.51')), I(at(7), 6344)];
  const ownerAs = (o, t) => [OCT(at(2), o), I(at(3), t)];
  const list = [];
  if (refOwner && refOwner.length) list.push(['owner and timeout as the switch made them, then the rest', [ownerAs(refOwner, refTimeout == null ? -1 : refTimeout), rest]]);
  list.push(['every column in one PDU, timeout -1', [ownerAs('sbsp-snmp', -1).concat(rest)]]);
  list.push(['every column in one PDU, timeout 2147483647', [ownerAs('sbsp-snmp', 2147483647).concat(rest)]]);
  list.push(['owner and timeout -1, then the rest', [ownerAs('sbsp-snmp', -1), rest]]);
  list.push(['the address alone, then owner', [rest, ownerAs('sbsp-snmp', -1)]]);
  const rOk = async () => { const r = await rowAt(RCVR, R, [2, 6, 7]); return !!r && bufEq(r.get(6), ipHex('192.0.2.51')) && numOf(r.get(7)) === 6344; };
  const rVia = await forms('receiver', list, rOk, async () => { await set([OCT(at(2), '')]); });
  sayRow('receiver (SNMP)', RCVR, R, await rowAt(RCVR, R, RCOLS));
  verdict('sflow receiver', !!rVia, rVia || 'no form read back');
  if (rVia) {
    const fk = fsKeys[0], ck = cpKeys[0];
    if (fk) {
      say('-- SNMP: flow sampler ' + fk);
      const f = (c, v) => I(FS + '.' + c + '.' + fk, v);
      const fVia = await forms('fs', [
        ['receiver, rate, header in one PDU', [[f(3, R), f(4, 2048), f(5, 128)]]],
        ['rate and header, then receiver', [[f(4, 2048), f(5, 128)], [f(3, R)]]],
        ['receiver, then rate and header', [[f(3, R)], [f(4, 2048), f(5, 128)]]]
      ], async () => { const r = await rowAt(FS, fk, [3, 4]); return !!r && numOf(r.get(3)) === R && numOf(r.get(4)) === 2048; },
      async () => { await set([f(3, 0)]); });
      sayRow('flow sampler (SNMP)', FS, fk, await rowAt(FS, fk, [3, 4, 5]));
      verdict('sflow flow sampler', !!fVia, fVia || 'no form read back');
    } else say('  no flow-sampler row for gi1/0/4 to write');
    if (ck) {
      say('-- SNMP: counter poller ' + ck);
      const p = (c, v) => I(CP + '.' + c + '.' + ck, v);
      const pVia = await forms('cp', [
        ['receiver and interval in one PDU', [[p(3, R), p(4, 60)]]],
        ['interval, then receiver', [[p(4, 60)], [p(3, R)]]],
        ['receiver, then interval', [[p(3, R)], [p(4, 60)]]]
      ], async () => { const r = await rowAt(CP, ck, [3, 4]); return !!r && numOf(r.get(3)) === R && numOf(r.get(4)) === 60; },
      async () => { await set([p(3, 0)]); });
      sayRow('counter poller (SNMP)', CP, ck, await rowAt(CP, ck, [3, 4]));
      verdict('sflow counter poller', !!pVia, pVia || 'no form read back');
    } else say('  no counter-poller row for gi1/0/4 to write');
    say('  running with the SNMP-made setup: ' + JSON.stringify(areaLines(await running(), AREA.sflow)));
    await wait(3000);
    const stats = await walk(RLSFLOW, 200);
    for (const vb of stats.rows.filter((v) => v.oid.indexOf(IF_OID(TEST_IF)) >= 0)) say('    stats ' + vb.oid.slice(RLSFLOW.length + 1) + ' = ' + show(vb));
    say('-- SNMP: release again');
    if (fk) await tryForm('fs receiver 0', [[I(FS + '.3.' + fk, 0)]]);
    if (ck) await tryForm('cp receiver 0', [[I(CP + '.3.' + ck, 0)]]);
    await tryForm('receiver owner empty', [[OCT(at(2), '')]]);
    sayRow('receiver after', RCVR, R, await rowAt(RCVR, R, RCOLS));
  }
  // Whatever is left of this probe's setup goes by CLI.
  const left = areaLines(await running(), AREA.sflow);
  const before = sflowBefore;
  if (JSON.stringify(left) !== JSON.stringify(before)) {
    say('  running differs from the start: ' + JSON.stringify(left) + '; removing by CLI');
    await merge('interface gi1/0/' + TEST_IF + '\nno sflow flow-sampling\nno sflow counters-sampling\nexit\nno sflow receiver ' + R);
  }
}
let sflowBefore = [];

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
  const sys = await get([SYS_NAME, SYS_DESCR]);
  if (snmp.isVarbindError(sys[0]) || sys[0].error) { say('Switch not answering: ' + (sys[0].error || show(sys[0]))); process.exit(4); }
  say('Switch answers (' + show(sys[1]).slice(0, 120) + '); probing ' + only.join(', '));
  const before = await running();
  say('running configuration read: ' + before.split('\n').length + ' lines');
  sflowBefore = areaLines(before, AREA.sflow);
  const steps = { lbd: probeLbd, jumbo: probeJumbo, rmon: probeRmon, sflow: probeSflow };
  for (const k of only) {
    try { await steps[k](); } catch (e) { say('ERROR in ' + k + ': ' + (e.stack || e.message)); }
  }
  if (only.indexOf('rmon') >= 0) { try { await rmonCleanup(); } catch (e) { say('rmon cleanup: ' + e.message); } }
  const after = await running();
  const diffs = [];
  for (const k of only) {
    const a = JSON.stringify(areaLines(before, AREA[k]));
    const b = JSON.stringify(areaLines(after, AREA[k]));
    if (a !== b) diffs.push(k + ': before ' + a + ' after ' + b);
  }
  const lbdNow = await getMap(LBD_S);
  const jNow = await getMap(JUMBO_S);
  say('  end state: lbd enable ' + show(lbdNow.enable) + ', interval ' + show(lbdNow.interval) + ', mode ' + show(lbdNow.mode) + '; jumbo after reset ' + show(jNow.afterReset));
  say('== Summary ==');
  for (const v of verdicts) say((v.ok ? 'YES ' : 'NO  ') + v.area + ': ' + v.what);
  say(diffs.length ? 'NOT CLEAN: ' + diffs.join(' | ') : 'CLEAN: the probed areas read as they did before; nothing saved to startup');
  try { sess.close(); } catch (e) {}
  setTimeout(() => process.exit(0), 300);
}

main().catch((e) => { console.error(e); process.exit(1); });
