/**
 * The server-side collector: the app's own heartbeat, independent of any
 * browser.
 *
 * Before this existed, a browser tab drove collection on a setInterval, so
 * closing the tab (or the OS throttling a background tab's timers) stopped or
 * stretched the polling. The authoritative poll loop now lives here, on the
 * server: on a wall-clock cadence it loads every saved switch and runs the
 * same full health collection the UI used to trigger, then persists what
 * changed. A browser is a viewer of this data, never the thing that makes it
 * happen.
 *
 * This module owns the LOOP and the CHANGE DETECTION; it owns no SNMP wiring.
 * Everything that touches the switch or the vault is injected (`collect`,
 * `loadSwitches`, `fetchConfig`), exactly as config-fetch.js takes a session
 * builder — so the scheduler is testable without a switch and there is no
 * circular require back into server.js.
 *
 * Budget (MODULE-STANDARD §B5a): each switch still sees only its own full
 * walk once per interval — the same traffic the periodic walk always was, so
 * the per-switch ~100 pps budget is unchanged. Switches are polled
 * sequentially with a small gap so N switches do not burst from the server at
 * once; that paces the SERVER's fan-out, not any one switch's load. The
 * server-side panels (deps.modules) ride along with the full collection.
 *
 * Writes: every write route calls holdForWrite first (write-hold.js), so no
 * full collection of that switch runs while a change is being written.
 */

const crypto = require('crypto');

// Each switch is polled on ITS OWN interval (the per-switch control drives the
// server's poll rate for that switch). DEFAULT_INTERVAL_MS applies to a switch
// with no interval set; MIN/MAX clamp it to the same bounds the UI enforces.
// Two cadences, exactly as the app had before the server took over collection:
//  - METRIC_PROBE_MS: a cheap single-PDU probe (CPU, PoE, cpu-pps, uptime,
//    config-saved) every ~30s. It feeds the fine-grained metric graph and
//    decides reachability/reboot. This is the fast pulse the graph needs.
//  - the per-switch interval (DEFAULT_INTERVAL_MS default): the FULL collection
//    (every table, alerts, temperature, fan state, the config gate). Heavier,
//    so it runs far less often. Each tick is a probe; every interval the tick
//    also does the full collection.
const METRIC_PROBE_MS = Number(process.env.METRIC_PROBE_MS) || 30000;            // fast metric/reachability pulse
const DEFAULT_INTERVAL_MS = Number(process.env.COLLECT_INTERVAL_MS) || 300000;   // full-collection cadence (5 min)
const MIN_INTERVAL_MS = 5000;
const MAX_INTERVAL_MS = 3600000;
const SWITCH_PACE_MS = Number(process.env.COLLECT_PACE_MS) || 1500;              // stagger between switches so N don't fire at once
const CONFIG_PULL_MIN_GAP_MS = Number(process.env.CONFIG_PULL_MIN_GAP_MS) || 60000;
const INITIAL_DELAY_MS = Number(process.env.COLLECT_INITIAL_DELAY_MS) || 3000;
// Settings tables (deps.settingsTables) are carried from the last full read
// between collections, and re-read after a config change, a reboot, an app
// write, a manual Refresh, or at the latest this often.
const SETTINGS_MAX_AGE_MS = Number(process.env.SETTINGS_MAX_AGE_MS) || 3600000;
// Write hold. This firmware has crashed when a full multi-table read lands on
// top of a config-touching SET, and a change from the dashboard is several
// SETs in a row. So every write route holds that switch's full collection
// (holdForWrite): no full collection starts until WRITE_QUIET_MS after the
// last write, and a write waits (at most WRITE_WAIT_MAX_MS) for a poll that
// is already running. The cheap probe still runs, so reachability holds.
const WRITE_QUIET_MS = Number(process.env.WRITE_QUIET_MS) || 15000;
const WRITE_WAIT_MAX_MS = Number(process.env.WRITE_WAIT_MAX_MS) || 30000;
// A write route can run for minutes (a firmware push, a config restore, a
// capture export, a ping): the hold stands for as long as the route is still
// working (writeStarted), and WRITE_QUIET_MS after it ends. This cap only
// stops a route that never answers from holding the switch for good.
const WRITE_ACTIVE_MAX_MS = Number(process.env.WRITE_ACTIVE_MAX_MS) || 30 * 60000;

let deps = null;         // { probe, collect, loadSwitches, fetchConfig, history, events, log }
let running = false;
const timers = new Map();       // key -> timeout id for the next scheduled tick
const inflight = new Map();     // key -> promise of the poll in progress (never poll one switch twice at once)

// key -> { at, host, target, data? , error? }   latest snapshot per switch
const snapshots = new Map();
// key -> per-switch change-detection state (see freshState)
const state = new Map();
// hosts for which an external signal (config trap, app-driven write) asks the
// next poll to re-check the running config even if the saved flag didn't move
const pendingConfigHosts = new Set();
// host -> time until which full collections of that switch are held (writes)
const writeHolds = new Map();
// host -> Set of { at } for write routes still working on that switch
const activeWrites = new Map();

const keyOf = (target) => `${target.host}:${target.port || 161}`;
const sha256 = (s) => crypto.createHash('sha256').update(s).digest('hex');

function freshState() {
  return {
    reachable: null,
    sysUpTime: null,
    lastConfigEqual: null,     // last saved/unsaved flag seen by the fast probe
    configHash: null,
    lastConfigPullAt: 0,
    configTripPending: false,
    alertSigs: new Map(),      // sig -> alert, the alerts standing as of last full poll
    lastFullAt: 0,             // when the full collection last ran
    lastData: null,            // last full-collection data, kept for the snapshot between full polls
    moduleRaw: {},             // what the switch answered for each module's last read (readBack replays it)
    settingsGen: 1,            // bumped by anything that may have changed the switch's settings
    settingsReadGen: 0,        // the settingsGen the settings tables were last read at
    lastSettingsAt: 0,         // when the settings tables were last read
    fullAlerts: [],            // the findings of the last full read, as it made them
    errBase: null,             // { at, map }: error counters at the last read of interfaces (30-second port errors)
    checks: null,              // { at, sig, alerts, scalars, tables }: the latest 30-second judgement, for the page
    checksSig: ''              // what the page was last told
  };
}

// A cell as the pivoted health tables carry it: { value, display }.
function colDisp(row, name) {
  const c = row && row[name];
  if (!c) return '';
  return String(c.display != null ? c.display : (c.value != null ? c.value : ''));
}

// worst fan-state code across present fans: 0 unknown · 1 ok · 2 warn · 3 crit
function fanStateCode(data) {
  let worst = null;
  for (const f of (data.fans || [])) {
    const st = colDisp(f, 'rlEnvMonFanState');
    if (/notPresent|notAvailable/i.test(st)) continue;
    let code;
    if (!st) code = 0;
    else if (/normal|ok/i.test(st)) code = 1;
    else if (/critical|shutdown|notFunctioning|fault/i.test(st)) code = 3;
    else code = 2;
    if (worst === null || code > worst) worst = code;
  }
  return worst;
}

// Stable identity for an alert across cycles: its area + its message with the
// numbers blanked, so "CPU at 85%" and "CPU at 86%" are the SAME ongoing alert
// and don't churn raised/cleared every poll. (buildAlerts emits {severity,
// area, message}.)
function alertSig(a) {
  return (a.area || '') + '|' + String(a.message || '').replace(/\d+(?:\.\d+)?/g, '#');
}

function diffAlerts(host, st, data) {
  const now = new Map();
  for (const a of (data.alerts || [])) now.set(alertSig(a), a);
  for (const [sig, a] of now) {
    if (!st.alertSigs.has(sig)) {
      deps.events.record(host, { type: 'alert', state: 'raised', severity: a.severity, area: a.area, message: a.message });
    }
  }
  for (const [sig, a] of st.alertSigs) {
    if (!now.has(sig)) {
      deps.events.record(host, { type: 'alert', state: 'cleared', severity: a.severity, area: a.area, message: a.message });
    }
  }
  st.alertSigs = now;
}

// Gated running-config content diff, run only on a full collection. The fast
// probe owns the cheap trip signals (it sets configTripPending on a saved-flag
// flip or a reboot); here we consume that, plus the one-time baseline, and only
// then spend the expensive config pull; the pull + hash decide whether the
// content actually changed.
async function maybeConfigDiff(host, target, st, rebooted) {
  let trip = false;
  if (rebooted) trip = true;
  if (st.configTripPending) trip = true;
  if (st.configHash === null) trip = true;   // establish a baseline once

  if (!trip || !deps.fetchConfig) return;
  const nowMs = Date.now();
  if (!rebooted && (nowMs - st.lastConfigPullAt) < CONFIG_PULL_MIN_GAP_MS) return;   // debounce a flapping flag
  st.lastConfigPullAt = nowMs;
  st.configTripPending = false;

  let text;
  try {
    text = await deps.fetchConfig(target);
  } catch (e) {
    deps.log && deps.log.warn('collector', 'Config pull for change-detection failed', { host, message: e.message });
    return;
  }
  if (text == null) return;
  // Every pull is offered to the config history, the baseline included; it
  // stores a version only when the text differs from its newest one.
  let stored = null;
  if (deps.configHistory) {
    try { stored = deps.configHistory.record(host, text); }
    catch (e) { deps.log && deps.log.warn('collector', 'Could not store the config version', { host, message: e.message }); }
  }
  const hash = sha256(String(text));
  if (st.configHash && hash !== st.configHash) {
    deps.events.record(host, Object.assign(
      { type: 'config-change', hash, previousHash: st.configHash, bytes: String(text).length },
      stored ? { version: stored.id } : {}));
    deps.log && deps.log.info('collector', 'Running-config change detected', { host });
  }
  st.configHash = hash;
}

// The server-side modules (deps.modules: { everyCycle, onSettings } key lists,
// read by deps.collectModules): read with this collection when due, otherwise
// carried from the previous one, so the snapshot always holds every panel.
// onSettings modules follow the settings tables' rule (read when those are
// re-read); everyCycle modules are read on every full collection.
async function addModules(target, data, previous, settingsRead, raw) {
  const m = deps && deps.modules;
  if (!m || !deps.collectModules) return;
  const read = (m.everyCycle || []).concat(settingsRead ? (m.onSettings || []) : []);
  const carry = settingsRead ? [] : (m.onSettings || []);
  let got = {};
  try { got = await deps.collectModules(target, read, raw); }
  catch (e) { deps.log && deps.log.warn('collector', 'Module read failed', { host: target.host, message: e.message }); }
  for (const k of read) {
    if (got[k] !== undefined) data[k] = got[k];
    else if (previous && previous[k] !== undefined) data[k] = previous[k];
  }
  for (const k of carry) {
    if (previous && previous[k] !== undefined) data[k] = previous[k];
    else {
      // Never read yet (an older snapshot): read it now.
      try { const one = await deps.collectModules(target, [k], raw); if (one[k] !== undefined) data[k] = one[k]; } catch (e) { /* next cycle */ }
    }
  }
}

// The settings tables of a full collection, to carry into the next one.
function settingsFrom(data) {
  const keys = (deps && deps.settingsTables) || [];
  if (!data || !keys.length) return null;
  const out = {};
  for (const k of keys) if (Array.isArray(data[k])) out[k] = data[k];
  return Object.keys(out).length ? out : null;
}

// One tick for a switch. ALWAYS does the cheap probe (reachability, reboot,
// config-flag, and a CPU/PoE/pps metric sample - the fast pulse the graph
// needs). ADDITIONALLY does the full collection (alerts, temp, fan, config
// gate, snapshot) when its per-switch interval has elapsed, or when forced
// (opts.full - a manual nudge / first open).
async function pollOnce(entry, opts) {
  const target = entry && entry.target;
  if (!target || !target.host) return null;
  const key = keyOf(target);
  const host = target.host;

  let st = state.get(key);
  if (!st) { st = freshState(); state.set(key, st); }
  if (pendingConfigHosts.has(host)) { st.configTripPending = true; pendingConfigHosts.delete(host); }

  // --- cheap probe (every tick) ---
  // Which Health checks run this tick, and so what the probe reads (checks.js).
  const plan = deps.checks ? deps.checks.plan() : null;
  let p;
  try { p = await deps.probe(target, plan); } catch (e) { p = { reachable: false, error: e.message }; }

  if (!p || !p.reachable) {
    if (st.reachable !== false) {
      deps.events.record(host, { type: 'reachability', state: 'down', error: p && p.error });
      deps.log && deps.log.warn('collector', 'Switch unreachable', { host, message: p && p.error });
    }
    st.reachable = false;
    // Keep the last good data on the snapshot so the viewer shows the last
    // known state, flagged with the error, rather than going blank.
    snapshots.set(key, { at: Date.now(), host, target, error: (p && p.error) || 'unreachable', data: st.lastData || undefined });
    return snapshots.get(key);
  }

  if (st.reachable === false) {
    deps.events.record(host, { type: 'reachability', state: 'up' });
    deps.log && deps.log.info('collector', 'Switch reachable again', { host });
    // While the switch did not answer (SNMP turned off on it, or the link
    // down) its settings may have changed, and the traps that would have said
    // so were not sent or not heard. Read the settings afresh rather than
    // carry what was read before the gap.
    st.settingsGen++;
  }
  st.reachable = true;

  // reboot (sysUpTime went backwards) - also trips the config gate
  const upNow = Number.isFinite(p.uptime) ? p.uptime : null;
  let rebooted = false;
  if (upNow != null && st.sysUpTime != null && upNow < st.sysUpTime) {
    rebooted = true;
    st.configTripPending = true;
    st.settingsGen++;
    deps.events.record(host, { type: 'reboot', fromTicks: st.sysUpTime, toTicks: upNow });
    deps.log && deps.log.info('collector', 'Reboot detected (sysUpTime reset)', { host });
  }
  if (upNow != null) st.sysUpTime = upNow;

  // config saved/unsaved flag flip (either direction) trips the config gate.
  // With "Configuration saved" in the full-read preset the probe does not
  // read the flag, and the full read's copy of it is used instead (below).
  noteConfigFlag(st, p.configSaved);

  // the fast metric point (cpu/poe/pps), built from the probe every tick
  const sample = { t: Date.now() };
  if (Number.isFinite(p.cpu)) sample.cpu = p.cpu;
  if (Number.isFinite(p.poeW)) sample.poeW = p.poeW;
  if (Number.isFinite(p.cpuPps)) sample.cpuPps = p.cpuPps;

  // --- full collection (only when due or forced, and never during a write) ---
  const now = Date.now();
  const due = !heldForWrite(host, now) &&
    (!!(opts && opts.full) || (now - (st.lastFullAt || 0)) >= intervalMsFor(entry));
  if (due) {
    let data = null;
    // Carry the settings tables forward unless something may have changed
    // them (or they are an hour old, or this is a manual Refresh).
    const gen = st.settingsGen;
    const settingsDue = !!(opts && opts.full) || !st.lastData || st.settingsReadGen !== gen ||
      (now - st.lastSettingsAt) >= SETTINGS_MAX_AGE_MS;
    const reuse = settingsDue ? null : settingsFrom(st.lastData);
    // What this read costs: its time, and the requests the switch saw
    // (snmp-core's per-switch count, so it includes the server-side panels).
    const startedAt = Date.now();
    const sentBefore = deps.requestsSent ? deps.requestsSent(target.host, target.port) : null;
    try { data = await deps.collect(target, reuse ? { reuse } : {}); }
    catch (e) { deps.log && deps.log.warn('collector', 'Collection failed after reachable probe', { host, message: e.message, ms: Date.now() - startedAt }); }
    if (data) {
      await addModules(target, data, st.lastData, settingsDue, st.moduleRaw);
      data.readStats = {
        ms: Date.now() - startedAt,
        requests: sentBefore === null ? null : deps.requestsSent(target.host, target.port) - sentBefore,
        settings: !reuse
      };
      deps.log && deps.log.info('collector', 'Full read done', Object.assign({ host }, data.readStats));
      st.lastData = data;
      st.lastFullAt = now;
      if (!reuse) { st.settingsReadGen = gen; st.lastSettingsAt = now; }
      st.fullAlerts = Array.isArray(data.alerts) ? data.alerts : [];
      noteErrorBase(st, data.interfaces);
      // A number whose check is in the full-read preset comes from here.
      if (plan) {
        const sc = data.scalars || {};
        const n = (c) => (c && Number.isFinite(Number(c.value)) ? Number(c.value) : null);
        if (plan.full.has('cpu') && n(sc.rlCpuUtilDuringLast5Minutes) != null) sample.cpu = n(sc.rlCpuUtilDuringLast5Minutes);
        if (plan.full.has('pps') && n(sc.rlSctCpuRate) != null) sample.cpuPps = n(sc.rlSctCpuRate);
        if (plan.full.has('poe') && data.summary && Number.isFinite(data.summary.poeUsedW)) sample.poeW = data.summary.poeUsedW;
        if (plan.full.has('saved') && sc.rlRunningCDBequalToStartupCDB) noteConfigFlag(st, n(sc.rlRunningCDBequalToStartupCDB) === 1);
      }
      data.alerts = placeAlerts(st, plan, null);
      // The page takes this whole collection; the 30-second judgement starts again from it.
      st.checks = { at: new Date().toISOString(), alerts: data.alerts, scalars: {}, tables: {} };
      st.checksSig = '';
      snapshots.set(key, { at: Date.now(), host, target, data, probe: p });
      diffAlerts(host, st, data);
      // add the slow-moving environment readings to this tick's point
      const sum = data.summary || {};
      if (Number.isFinite(sum.maxTempC)) sample.temp = sum.maxTempC;
      const fan = fanStateCode(data);
      if (fan != null) sample.fan = fan;
      try { await maybeConfigDiff(host, target, st, rebooted); } catch (e) { /* logged */ }
    } else {
      // reachable but the full walk failed: keep the fast pulse going
      snapshots.set(key, { at: Date.now(), host, target, probe: p, data: st.lastData || undefined });
    }
  } else {
    // fast tick: the 30-second checks, then refresh the snapshot's freshness
    if (plan && st.lastData) {
      try { await fastChecks(host, target, st, plan, p, now); }
      catch (e) { deps.log && deps.log.warn('collector', '30-second checks failed', { host, message: e.message }); }
    }
    snapshots.set(key, { at: Date.now(), host, target, data: st.lastData || undefined, probe: p });
  }
  const snap = snapshots.get(key);
  if (snap && st.checks) snap.checks = st.checks;

  if (Object.keys(sample).length > 1) deps.history.append(host, [sample]);
  return snapshots.get(key);
}

// The saved/unsaved flag, from the probe or the full read: a flip in either
// direction trips the config gate and marks the settings as possibly changed.
function noteConfigFlag(st, saved) {
  const configEqual = (saved === true || saved === false) ? saved : null;
  if (st.lastConfigEqual !== null && configEqual !== null && configEqual !== st.lastConfigEqual) {
    st.configTripPending = true;
    st.settingsGen++;
  }
  if (configEqual !== null) st.lastConfigEqual = configEqual;
}

// Error counters per interface at this read, the baseline the next 30-second
// port-errors check turns into a rate (buildAlerts' previousErrors).
function noteErrorBase(st, interfaces) {
  if (!Array.isArray(interfaces)) return;
  const map = new Map();
  for (const r of interfaces) {
    const n = (c) => (r[c] ? Number(r[c].value) || 0 : 0);
    map.set(String(r.index), n('rlifPresentInErrors') + n('rlifPresentOutErrors'));
  }
  st.errBase = { at: Date.now(), map };
}

// The findings as the Health checks are set: checks.placeFindings. With no
// checks module, the full read's findings are passed through as they are.
function placeAlerts(st, plan, fresh) {
  if (!plan || !deps.checks) return st.fullAlerts;
  return deps.checks.placeFindings(st.fullAlerts, fresh, plan);
}

/**
 * A tick between full reads: judge the checks in the 30-second preset. The
 * probe already read their scalars (plan.scalars); their tables come from one
 * partial read through the one collection path (deps.collect `only`), which
 * waits while a change is being written (§3d) - the judgement then uses the
 * tables as last read. What was read goes on the data the snapshot carries;
 * the findings are judged by buildAlerts over that data, and only the
 * 30-second checks' findings are taken from it.
 */
async function fastChecks(host, target, st, plan, p, now) {
  const data = st.lastData;
  const tables = {};
  if (plan.tables.length && !heldForWrite(host, now)) {
    const body = await deps.collect(target, { only: plan.tables });
    for (const k of (body && body.keys) || []) {
      if (k !== 'scalars' && Array.isArray(body[k])) tables[k] = body[k];
    }
  }
  const scalars = Object.assign({}, p.scalars || {});
  Object.assign(data, tables);
  if (Object.keys(scalars).length) data.scalars = Object.assign({}, data.scalars, scalars);

  // Judge over the data as it now stands. The probe's saved/unsaved flag
  // stands in for the scalar; it is not written to the data, because the
  // page keeps its own rule for that flag after a write.
  const judged = Object.assign({}, data);
  if (p.configSaved === true || p.configSaved === false) {
    judged.scalars = Object.assign({}, data.scalars, {
      rlRunningCDBequalToStartupCDB: { value: p.configSaved ? 1 : 2, display: p.configSaved ? 'true' : 'false' }
    });
  }
  if (tables.interfaces) {
    if (st.errBase) { judged.previousErrors = st.errBase.map; judged.previousElapsedMs = Date.now() - st.errBase.at; }
    noteErrorBase(st, tables.interfaces);
  }
  const fresh = deps.buildAlerts ? deps.buildAlerts(judged) : [];
  data.alerts = placeAlerts(st, plan, fresh);
  diffAlerts(host, st, data);

  // What the page needs to show this judgement without downloading the
  // whole collection again (GET /api/collector/snapshot's `checks`).
  const sig = JSON.stringify([data.alerts, scalars, tables]);
  if (!st.checks || sig !== st.checksSig) {
    st.checksSig = sig;
    st.checks = { at: new Date().toISOString(), alerts: data.alerts, scalars, tables };
  }
}

// Drop snapshot/state for switches no longer saved, so a removed switch stops
// consuming memory and its stale snapshot can't be served.
function pruneTo(entries) {
  const live = new Set(entries.filter((e) => e && e.target && e.target.host).map((e) => keyOf(e.target)));
  for (const key of Array.from(snapshots.keys())) if (!live.has(key)) snapshots.delete(key);
  for (const key of Array.from(state.keys())) if (!live.has(key)) state.delete(key);
}

// The saved switches as a key->entry map, each with its SNMP target.
function entriesByKey() {
  let entries = [];
  try { entries = deps.loadSwitches() || []; } catch (e) { entries = []; }
  const map = new Map();
  for (const e of entries) if (e && e.target && e.target.host) map.set(keyOf(e.target), e);
  return map;
}

// A switch's poll interval in ms: its own `interval` (seconds), clamped to the
// UI's bounds, else the default.
function intervalMsFor(entry) {
  const sec = Number(entry && entry.interval);
  if (!Number.isFinite(sec) || sec <= 0) return DEFAULT_INTERVAL_MS;
  return Math.max(MIN_INTERVAL_MS, Math.min(MAX_INTERVAL_MS, Math.round(sec * 1000)));
}

// Tick one switch (cheap probe + a full collection when due), then schedule the
// next tick at the fast metric cadence. The per-switch interval is read live
// inside pollOnce to decide whether this tick also does the full collection, so
// an interval change takes effect on the next tick with no rescheduling.
async function tickAndReschedule(key) {
  if (!running) return;
  const entry = entriesByKey().get(key);
  if (!entry) { timers.delete(key); return; }   // removed meanwhile
  if (!inflight.has(key)) {
    const run = pollOnce(entry, {});
    inflight.set(key, run);
    try { await run; }
    catch (e) { deps.log && deps.log.error('collector', 'Tick failed', { message: e.message }); }
    inflight.delete(key);
  }
  if (!running) return;
  timers.set(key, setTimeout(() => tickAndReschedule(key), METRIC_PROBE_MS));
}

// Reconcile the scheduled set against the saved switches: drop removed ones and
// add new ones (first tick soon, staggered so several don't fire at once). The
// first tick does a full collection immediately (lastFullAt is 0). `initial`
// only lengthens the first stagger so startup doesn't thundering-herd.
function ensureScheduled(initial) {
  const map = entriesByKey();
  for (const key of Array.from(timers.keys())) {
    if (!map.has(key)) { clearTimeout(timers.get(key)); timers.delete(key); }
  }
  pruneTo(Array.from(map.values()));
  let i = 0;
  const base = initial ? INITIAL_DELAY_MS : 800;
  for (const key of map.keys()) {
    if (!timers.has(key)) {
      timers.set(key, setTimeout(() => tickAndReschedule(key), base + i * SWITCH_PACE_MS));
      i++;
    }
  }
}

// ---- public API ----------------------------------------------------------

function start(d, opts) {
  deps = d;
  if (running) return;
  running = true;
  // A test harness drives pollOnce directly via nudge and suppresses the timers.
  if (!opts || opts.schedule !== false) ensureScheduled(true);
  deps.log && deps.log.info('collector', 'Server-side collector started',
    { metricProbeMs: METRIC_PROBE_MS, defaultIntervalMs: DEFAULT_INTERVAL_MS, paceMs: SWITCH_PACE_MS });
}

function stop() {
  running = false;
  for (const t of timers.values()) clearTimeout(t);
  timers.clear();
  for (const t of targeted.values()) {
    if (t.timer) clearTimeout(t.timer);
    for (const w of t.waiters) w(null);
  }
  targeted.clear();
  for (const rb of readbacks.values()) if (rb.timer) clearTimeout(rb.timer);
  readbacks.clear();
}

// A saved-switch change (add/remove/interval edit): reconcile the schedule now
// rather than at the next poll boundary, so a new switch starts collecting
// promptly and an interval change takes effect quickly.
function reload() {
  if (!running || !deps) return;
  ensureScheduled(false);
}

// Manual "Refresh" (MODULE-STANDARD manual-refresh = nudge server to poll now):
// force a FULL poll of one switch out of cycle and return its fresh snapshot.
// Respects the in-flight guard so it never double-polls a switch mid-tick: if
// a poll is already running it waits for that one, and returns it when it was
// a full collection; after a probe-only tick it then runs the full poll. (It
// used to return the previous snapshot at once, so a click could show old data.)
async function nudge(target) {
  if (!running || !deps || !target || !target.host) return null;
  const key = keyOf(target);
  // A Refresh pressed while a change is being written waits for the change
  // to finish rather than reading the switch in the middle of it.
  await waitForHold(target.host);
  if (!running) return snapshots.get(key) || null;
  const fullBefore = st0(key);
  while (inflight.has(key)) {
    try { await inflight.get(key); } catch (e) { /* that poll's failure is logged by its owner */ }
    if (!running) return snapshots.get(key) || null;
    if (st0(key) !== fullBefore) return snapshots.get(key) || null;   // a full collection just landed
  }
  const run = pollOnce({ target }, { full: true });
  inflight.set(key, run);
  try { return await run; }
  finally { inflight.delete(key); }
}
const st0 = (key) => { const st = state.get(key); return st ? st.lastFullAt : 0; };

// An external signal (a config-related trap, or an app-driven config write)
// asks the next poll of this host to re-check the running config.
function flagConfigChange(host) {
  if (!host) return;
  for (const [key, st] of state) {
    // keyOf is host:port; split at the LAST colon so an IPv6 host survives.
    if (key.slice(0, key.lastIndexOf(':')) === host) { st.configTripPending = true; st.settingsGen++; return; }
  }
  pendingConfigHosts.add(host);
}

// The app wrote to this switch (snmp-core's write listener): read the settings
// tables afresh on the next full collection. Does not pull the config; the
// saved/unsaved flag the probe reads already covers that.
function flagSettingsChange(host) {
  if (!host) return;
  for (const [key, st] of state) {
    if (key.slice(0, key.lastIndexOf(':')) === host) st.settingsGen++;
  }
}

// ---- targeted refresh (a trap) --------------------------------------------

// A trap says one part of a switch changed (trap-refresh.js decides which).
// Re-read just that part now, rather than at the next full collection or the
// hourly settings read, and put it on the snapshot. A part is health tables
// (health.js TABLE_WALKS keys, read as a partial collection), server-side
// modules (module-collection.js keys), or `full`: a full collection now.
//
// One read serves everyone who asks about the same change: the trap handler
// asks, and so does each open browser that saw the trap. Requests that arrive
// while one is waiting to run join it; a request for parts read in the last
// TARGETED_FLOOR_MS is answered from what that read found. The read waits for
// a write hold and for a poll of that switch that is running, and is itself
// in `inflight`, so it never overlaps another read of the switch (a C1300
// handles concurrent sessions badly).
const TARGETED_DELAY_MS = Number(process.env.TRAP_REFRESH_DELAY_MS) || 1500;    // let the burst arrive and the switch settle
const TARGETED_FLOOR_MS = Number(process.env.TRAP_REFRESH_FLOOR_MS) || 10000;   // at most one read per switch this often
const TARGETED_PORTS_MAX = 8;   // more ports than this at once (a reload's burst of linkUps): read the table
const targeted = new Map();   // key -> { want, waiters, timer, running, lastAt, lastWant, lastResult }

function entryForHost(host) {
  for (const [key, e] of entriesByKey()) if (key.slice(0, key.lastIndexOf(':')) === host) return e;
  return null;
}

// The modules a refresh may name: the server-side panels the collection reads.
function moduleKeys() {
  const m = (deps && deps.modules) || {};
  return (m.everyCycle || []).concat(m.onSettings || []);
}

const emptyWant = () => ({ tables: new Set(), modules: new Set(), ports: new Set(), portNames: new Set(), portTables: new Set(), full: false });
// Whether a read of `had` already holds everything `want` asks for.
const covers = (had, want) => had.full ||
  (!want.full && want.tables.every((k) => had.tables.has(k)) && want.modules.every((k) => had.modules.has(k)) &&
    want.portTables.every((k) => had.tables.has(k) ||
      (had.portTables.has(k) && want.ports.every((p) => had.ports.has(p)) && want.portNames.every((n) => had.portNames.has(n)))));

/**
 * Re-read part of the saved switch at `host` now. `parts` is
 * { tables, modules, ports, portNames, portTables, full } (trap-refresh.js):
 * `portTables` are read only for the ports named, by ifIndex (`ports`) or by
 * name (`portNames`, e.g. "gi1/0/2", looked up in the interfaces held);
 * 'interfaces' among them is the port's status and speed. Resolves
 * { at, host, full, keys, tables: { key: rows }, rows: { key: rows of the
 *   ports read }, modules: { key: data }, ports: { ifIndex: { column: cell } },
 *   scalars }
 * once the read lands (a full read resolves the fresh snapshot's data under
 * `data` instead), or null when the host is not a saved switch, nothing known
 * was named, or the collector is not running.
 */
function refresh(host, parts) {
  if (!running || !deps || !host || !parts) return Promise.resolve(null);
  const known = new Set(moduleKeys());
  const want = {
    tables: Array.from(new Set((parts.tables || []).map(String).filter((k) => /^[A-Za-z][A-Za-z0-9]*$/.test(k)))),
    // A module, or one part of one ("system.time"; module-collection.js
    // PART_READERS decides which parts exist).
    modules: deps.collectModules ? Array.from(new Set((parts.modules || []).map(String)
      .filter((k) => known.has(k) || (/^[A-Za-z]+\.[A-Za-z]+$/.test(k) && known.has(k.split('.')[0]))))) : [],
    ports: Array.from(new Set((parts.ports || []).map(Number).filter((n) => Number.isInteger(n) && n > 0))),
    portNames: Array.from(new Set((parts.portNames || []).map((n) => String(n).toLowerCase()).filter((n) => /^[a-z]+[\d/]+$/.test(n)))),
    portTables: Array.from(new Set((parts.portTables || []).map(String).filter((k) => /^[A-Za-z][A-Za-z0-9]*$/.test(k)))),
    full: !!parts.full
  };
  // Ports with no tables named: their interface rows.
  if ((want.ports.length || want.portNames.length) && !want.portTables.length) want.portTables = ['interfaces'];
  if (!want.ports.length && !want.portNames.length && want.portTables.length) {
    want.tables = Array.from(new Set(want.tables.concat(want.portTables))); want.portTables = [];
  }
  if (!want.full && !want.tables.length && !want.modules.length && !want.portTables.length) return Promise.resolve(null);
  const entry = entryForHost(host);
  if (!entry) return Promise.resolve(null);
  const key = keyOf(entry.target);

  let t = targeted.get(key);
  if (!t) { t = { want: emptyWant(), waiters: [], timer: null, running: null, lastAt: 0, lastWant: emptyWant(), lastResult: null }; targeted.set(key, t); }
  // Being read right now, and that read covers it: join it.
  if (t.running && covers(t.running.want, want)) {
    return new Promise((resolve) => t.running.waiters.push(resolve));
  }
  // Read moments ago and nothing waiting: that read already holds the change.
  if (!t.timer && t.lastResult && Date.now() - t.lastAt < TARGETED_FLOOR_MS && covers(t.lastWant, want)) {
    return Promise.resolve(t.lastResult);
  }
  for (const k of want.tables) t.want.tables.add(k);
  for (const k of want.modules) t.want.modules.add(k);
  for (const k of want.ports) t.want.ports.add(k);
  for (const k of want.portNames) t.want.portNames.add(k);
  for (const k of want.portTables) t.want.portTables.add(k);
  if (want.full) t.want.full = true;
  const promise = new Promise((resolve) => t.waiters.push(resolve));
  if (!t.timer) {
    const wait = Math.max(TARGETED_DELAY_MS, TARGETED_FLOOR_MS - (Date.now() - t.lastAt));
    t.timer = setTimeout(() => { runTargeted(key).catch(() => {}); }, wait);
  }
  return promise;
}

/** Only server-side modules: refresh(host, { modules: keys }). */
const refreshModules = (host, keys) => refresh(host, { modules: keys || [] });

async function runTargeted(key) {
  const t = targeted.get(key);
  if (!t) return;
  t.timer = null;
  const want = t.want;
  const waiters = t.waiters;
  t.want = emptyWant(); t.waiters = [];
  t.running = { want, waiters };   // a request this read covers joins it
  let result = null;
  try {
    const entry = entriesByKey().get(key);
    if (entry && running) {
      if (want.full) {
        // Everything may have changed (a restart, a stack change): a full
        // collection, settings included, through the manual-Refresh path,
        // which already waits for writes and joins a poll that is running.
        flagSettingsChange(entry.target.host);
        const snap = await nudge(entry.target);
        result = snap && snap.data ? { at: new Date().toISOString(), host: entry.target.host, full: true, data: snap.data } : null;
      } else {
        await waitForHold(entry.target.host);
        while (running && inflight.has(key)) {
          try { await inflight.get(key); } catch (e) { /* that poll's failure is logged by its owner */ }
        }
        if (running) {
          const ports = resolvePorts(key, want);
          const run = readPartsInto(key, entry.target, Array.from(want.tables), Array.from(want.modules), ports, Array.from(want.portTables));
          inflight.set(key, run);
          try { result = await run; } finally { inflight.delete(key); }
        }
      }
    }
  } catch (e) {
    deps && deps.log && deps.log.warn('collector', 'Targeted refresh failed', { key, message: e.message });
  }
  t.lastAt = Date.now();
  t.lastWant = result ? want : emptyWant();
  t.lastResult = result;
  t.running = null;
  for (const w of waiters) w(result);
}

// The data the switch's next full collection carries forward.
const st0data = (key) => { const st = state.get(key); return st && st.lastData; };

// The ifIndexes of the ports a refresh names, by number or by name (looked up
// in the interfaces held). When none can be found, or more than
// TARGETED_PORTS_MAX (a reload's burst of linkUps), the port tables are read
// whole instead: `want.portTables` move into `want.tables`.
function resolvePorts(key, want) {
  const ports = new Set(want.ports);
  if (want.portNames.size) {
    const rows = (st0data(key) || {}).interfaces || [];
    for (const r of rows) {
      const n = colDisp(r, 'rlifPresentName').trim().toLowerCase();
      if (n && want.portNames.has(n)) ports.add(Number(r.index));
    }
  }
  const list = Array.from(ports).filter((n) => Number.isInteger(n) && n > 0);
  if (want.portTables.size && (!list.length || list.length > TARGETED_PORTS_MAX)) {
    for (const k of want.portTables) want.tables.add(k);
    want.portTables = new Set();
    return [];
  }
  for (const k of want.tables) want.portTables.delete(k);   // read whole anyway
  return list;
}

// Read the tables and modules and put what came back on the switch's
// snapshot (and the data the next full collection carries forward). A module
// that failed keeps its previous data on the snapshot; the caller still hears
// of the failure. Derived figures (the summary, the alerts) wait for the next
// full collection: a partial read cannot compute them.
async function readPartsInto(key, target, tables, modules, ports, portTables) {
  const out = { at: new Date().toISOString(), host: target.host, full: false, keys: [], tables: {}, rows: {}, modules: {}, ports: {}, scalars: {} };
  const good = {};
  const patch = {};
  const rowPatch = {};
  if (ports && ports.length && portTables && portTables.length) {
    // The port's status and speed.
    if (portTables.includes('interfaces')) {
      if (deps.readPorts) out.ports = (await deps.readPorts(target, ports)) || {};
      else tables = tables.concat(['interfaces']);
    }
    // Its rows of the other per-port tables.
    const others = portTables.filter((k) => k !== 'interfaces');
    if (others.length) {
      const body = await deps.collect(target, { only: others, onlyPorts: ports, known: st0data(key) || undefined });
      for (const k of (body && body.keys) || []) {
        if (k === 'scalars' || !Array.isArray(body[k])) continue;
        out.rows[k] = body[k];
        rowPatch[k] = body[k];
      }
    }
  }
  if (tables.length) {
    const body = await deps.collect(target, { only: tables });
    for (const k of (body && body.keys) || []) {
      if (k === 'scalars') { Object.assign(out.scalars, body.scalars || {}); continue; }
      if (body[k] === undefined) continue;
      out.tables[k] = body[k];
      patch[k] = body[k];
      out.keys.push(k);
    }
  }
  if (modules.length) {
    const held = state.get(key);
    const got = (await deps.collectModules(target, modules, held && held.moduleRaw)) || {};
    for (const k of modules) {
      const v = got[k];
      if (v === undefined) continue;
      if (k.indexOf('.') < 0) { out.modules[k] = v; if (!(v && (v.ok === false || v.error))) good[k] = v; continue; }
      // One part of a module: put it into the module as last read, and
      // answer with the whole module so the page shows it as it always does.
      const [mod, part] = k.split('.');
      if (v && (v.ok === false || v.error)) { out.modules[mod] = v; continue; }
      good[k] = v;
      const base = (st0data(key) || {})[mod];
      if (base && !(base.ok === false || base.error)) {
        const merged = Object.assign({}, base, { [part]: v });
        out.modules[mod] = merged;
        patch[mod] = merged;
      }
    }
    if (deps.scalarsFromModules) {
      try { Object.assign(out.scalars, deps.scalarsFromModules(good) || {}); } catch (e) { /* the module data still stands */ }
    }
    for (const [k, v] of Object.entries(good)) if (k.indexOf('.') < 0) patch[k] = v;
  }
  const st = state.get(key);
  const snap = snapshots.get(key);
  for (const data of new Set([st && st.lastData, snap && snap.data])) {
    if (!data) continue;
    Object.assign(data, patch);
    for (const [ix, cols] of Object.entries(out.ports)) {
      const row = Array.isArray(data.interfaces) && data.interfaces.find((r) => String(r.index) === String(ix));
      if (row) Object.assign(row, cols);
    }
    for (const [k, rows] of Object.entries(rowPatch)) data[k] = mergeRows(data[k], rows);
    if (Object.keys(out.scalars).length) data.scalars = Object.assign({}, data.scalars, out.scalars);
  }
  deps.log && deps.log.info('collector', 'Re-read after a trap', {
    host: target.host, tables: tables.join(','), modules: modules.join(','),
    ports: (ports || []).join(','), portTables: (portTables || []).join(',')
  });
  return out;
}

// A table with some of its rows read again: each new row replaces the row of
// the same index, or is added. (A row that went away is caught by the next
// full collection.)
function mergeRows(rows, fresh) {
  const out = Array.isArray(rows) ? rows.slice() : [];
  for (const r of fresh || []) {
    const i = out.findIndex((x) => String(x.index) === String(r.index));
    if (i >= 0) out[i] = r; else out.push(r);
  }
  return out;
}

// ---- read back after a write ----------------------------------------------
//
// A write from the app changes what the snapshot should show, and a page
// opened after it (a reload, another window) shows the snapshot. So each
// successful SET is read back at once, and only what it wrote: one GET of the
// written OIDs a moment after the last SET of a burst (one change is several
// SETs in a row), patched into the health tables that hold those values and
// into the modules that hold them, which are worked out again from their last
// read with the new values (deps.readBack, module-collection.js). A module
// that cannot be worked out that way is read again (refresh). The settings
// are still flagged for the next full collection, which stays the authority.

const READBACK_DELAY_MS = Number(process.env.WRITE_READBACK_DELAY_MS) || 1000;
const readbacks = new Map();   // host -> { varbinds, timer }

function afterWrite(host, varbinds) {
  flagSettingsChange(host);
  if (!running || !deps || !deps.readBack || !host || !Array.isArray(varbinds) || !varbinds.length) return;
  let rb = readbacks.get(host);
  if (!rb) { rb = { varbinds: [], timer: null }; readbacks.set(host, rb); }
  rb.varbinds.push(...varbinds);
  if (rb.timer) clearTimeout(rb.timer);
  rb.timer = setTimeout(() => { runReadBack(host).catch(() => {}); }, READBACK_DELAY_MS);
}

// A value as the health tables keep it (health.js cell()).
const healthCell = (c) => (c.display !== undefined && c.display !== String(c.value) ? { value: c.value, display: c.display } : { value: c.value });

async function runReadBack(host) {
  const rb = readbacks.get(host);
  if (!rb) return;
  readbacks.delete(host);
  const entry = entryForHost(host);
  if (!entry || !running) return;
  const key = keyOf(entry.target);
  const st = state.get(key);
  let r;
  try { r = await deps.readBack(entry.target, rb.varbinds, st ? st.moduleRaw : {}); }
  catch (e) {
    deps.log && deps.log.warn('collector', 'Read back after a write failed', { host, message: e.message });
    return;
  }
  const snap = snapshots.get(key);
  for (const data of new Set([st && st.lastData, snap && snap.data])) {
    if (!data) continue;
    Object.assign(data, r.modules);
    for (const c of r.cells || []) {
      if (!c.column) continue;
      if (c.index === '0' && data.scalars && data.scalars[c.column]) {
        data.scalars[c.column] = Object.assign(healthCell(c), { oid: c.oid });
        continue;
      }
      for (const rows of Object.values(data)) {
        if (!Array.isArray(rows)) continue;
        const row = rows.find((x) => x && String(x.index) === String(c.index) && x[c.column] !== undefined);
        if (row) row[c.column] = healthCell(c);
      }
    }
  }
  if (st) Object.assign(st.moduleRaw, r.raw);
  deps.log && deps.log.info('collector', 'Read back after a write', {
    host, oids: new Set(rb.varbinds.map((vb) => vb.oid)).size,
    modules: Object.keys(r.modules).join(','), reread: (r.stale || []).join(',')
  });
  if (r.stale && r.stale.length) await refresh(host, { modules: r.stale });
}

// ---- write hold ----------------------------------------------------------

function writing(host, now) {
  const set = activeWrites.get(host);
  if (!set) return false;
  const t = now || Date.now();
  for (const w of set) if (t - w.at > WRITE_ACTIVE_MAX_MS) set.delete(w);
  if (!set.size) { activeWrites.delete(host); return false; }
  return true;
}

function heldForWrite(host, now) {
  if (writing(host, now)) return true;
  const until = writeHolds.get(host);
  if (until == null) return false;
  if (until > (now || Date.now())) return true;
  writeHolds.delete(host);
  return false;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Wait until no write hold stands on this host (bounded, so a stuck hold can
// never stall a Refresh for good).
async function waitForHold(host) {
  // A write still running holds a Refresh until it ends (bounded by
  // WRITE_ACTIVE_MAX_MS in writing()); then the quiet period, bounded too.
  while (writing(host)) await sleep(250);
  const stopAt = Date.now() + WRITE_QUIET_MS + WRITE_WAIT_MAX_MS;
  while (heldForWrite(host) && Date.now() < stopAt) {
    await sleep(Math.min(500, Math.max(10, (writeHolds.get(host) || 0) - Date.now())));
  }
}

// Called by every write route before it sends its SETs (write-hold.js). Holds
// the switch's full collection until WRITE_QUIET_MS after this write, then
// waits for a poll of that switch that is already running to finish.
async function holdForWrite(host) {
  if (!host) return;
  const until = Date.now() + WRITE_QUIET_MS;
  if ((writeHolds.get(host) || 0) < until) writeHolds.set(host, until);
  const stopAt = Date.now() + WRITE_WAIT_MAX_MS;
  for (;;) {
    const busy = [];
    for (const [key, p] of inflight) if (key.slice(0, key.lastIndexOf(':')) === host) busy.push(p);
    if (!busy.length || Date.now() >= stopAt) return;
    await Promise.race([Promise.allSettled(busy), sleep(Math.max(0, stopAt - Date.now()))]);
  }
}

// Called by write-hold.js once a write route goes ahead: the switch stays
// held until the returned end() is called (the response finished or the
// connection closed), then for WRITE_QUIET_MS more. end() is safe to call
// more than once.
function writeStarted(host) {
  if (!host) return () => {};
  const w = { at: Date.now() };
  if (!activeWrites.has(host)) activeWrites.set(host, new Set());
  activeWrites.get(host).add(w);
  let ended = false;
  return function end() {
    if (ended) return;
    ended = true;
    const set = activeWrites.get(host);
    if (set) { set.delete(w); if (!set.size) activeWrites.delete(host); }
    const until = Date.now() + WRITE_QUIET_MS;
    if ((writeHolds.get(host) || 0) < until) writeHolds.set(host, until);
  };
}

function snapshotByHost(host) {
  for (const snap of snapshots.values()) if (snap.host === host) return snap;
  return null;
}
function status() {
  return Array.from(snapshots.values()).map((s) => ({
    host: s.host,
    at: s.at,
    reachable: !s.error,
    error: s.error || null,
    worst: s.data && s.data.summary ? s.data.summary.worstSeverity : null,
    alerts: s.data && s.data.alerts ? s.data.alerts.length : null,
    // The last 30-second probe: how long the switch took to answer and its
    // up-time in hundredths of a second (Health's Answering and Uptime).
    probeMs: s.probe && Number.isFinite(s.probe.ms) ? s.probe.ms : null,
    uptime: s.probe && Number.isFinite(s.probe.uptime) ? s.probe.uptime : null
  }));
}

const local = {
  start, stop, reload, nudge, refresh, refreshModules, flagConfigChange, flagSettingsChange, afterWrite, holdForWrite, writeStarted,
  snapshotByHost, status
};
// Behind the Go server, its collector is the one (collector-bridge.js).
module.exports = Object.assign({}, local, process.env.SBS_COLLECTOR_URL
  ? require('./collector-bridge').create(process.env.SBS_COLLECTOR_URL, process.env.SBS_INTERNAL_TOKEN, require('./logger'))
  : {}, {
  _internals: { alertSig, fanStateCode, colDisp, keyOf, intervalMsFor, pollOnce, heldForWrite, inflight, writeHolds, activeWrites, mergeRows, placeAlerts, state }   // for offline tests
});
