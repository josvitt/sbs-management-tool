'use strict';

/**
 * The Health page's checks: the one list of them, which of the two presets
 * each one runs in, and the file that keeps that choice (checks.json).
 *
 * Two presets, the collector's two cadences (SERVER-STANDARD §3):
 *  - 'fast': every tick of the collector, about every 30 seconds;
 *  - 'full': with the full read, each switch's own interval (5 minutes by
 *    default).
 * A check may also be 'off': it is not read for and raises nothing.
 *
 * Two kinds of check:
 *  - probe checks (`probe`): a number the 30-second probe reads in its one
 *    GET. The page judges them (pulseReadings); the server only reads them,
 *    every tick ('fast') or from the full read ('full'), and samples them
 *    into the metric history.
 *  - finding checks (`owns`): the findings buildAlerts (health.js) makes from
 *    the full read. In 'fast' they are judged every tick as well, from the
 *    scalars the probe reads beside its own (`scalars`) and the tables a
 *    small partial read brings (`tables`).
 *
 * The collector asks plan() each tick, so a change applies from the next
 * tick on. The page reads list() and changes the presets through
 * routes/checks.js.
 */

const fs = require('fs');
const path = require('path');
const rotate = require('./rotate');

const PLACES = ['fast', 'full', 'off'];

/**
 * Every check, in the order the Health page lists them.
 *  fixed    - always in this preset: the probe cannot run without it.
 *  required - may move between the presets, but not be turned off.
 *  probe    - the probe field this check reads (collection.js PROBE_FIELDS).
 *  scalars  - scalars a finding check needs when it runs every 30 seconds.
 *  tables   - health tables it needs then (health.collect `only`).
 *  owns     - which buildAlerts findings belong to it.
 */
const CHECKS = [
  { id: 'reach', label: 'Answering', rule: 'Responds to SNMP', place: 'fast', fixed: true },
  { id: 'restart', label: 'Uptime', rule: 'Time since the switch last started; amber under a day', place: 'fast', fixed: true },
  { id: 'cpu', label: 'CPU', rule: 'Load on the switch’s processor', place: 'fast', probe: 'cpu' },
  { id: 'poe', label: 'PoE power', rule: 'Power drawn by devices', place: 'fast', probe: 'poeW' },
  { id: 'pps', label: 'CPU input rate', rule: 'Packets sent to the CPU', place: 'fast', probe: 'cpuPps' },
  { id: 'saved', label: 'Configuration saved', rule: 'Running matches startup', place: 'fast', probe: 'configSaved',
    required: true, owns: (a) => String(a.area).toLowerCase() === 'config' },

  { id: 'led', label: 'Status light', rule: 'Front-panel LED not amber', place: 'full',
    scalars: ['rlEnvSystemLed.0'], owns: (a) => a.area === 'System' && /LED/i.test(a.message) },
  { id: 'poeFaults', label: 'PoE port faults', rule: 'No powered device cut off', place: 'full',
    tables: ['poePorts', 'interfaces'], owns: (a) => a.area === 'PoE' && /^Port /.test(a.message) },
  { id: 'poeBudget', label: 'PoE budget', rule: 'Each power source under 90%', place: 'full',
    tables: ['poe'], owns: (a) => a.area === 'PoE' && /^PSE /.test(a.message) },
  { id: 'cpu5', label: 'CPU, 5 minutes', rule: 'Under 80%', place: 'full',
    scalars: ['rlCpuUtilDuringLast5Minutes.0'], owns: (a) => a.area === 'CPU' },
  { id: 'temp', label: 'Temperature', rule: 'Every sensor under its limit', place: 'full',
    tables: ['sensors'], owns: (a) => a.area === 'Temperature' },
  { id: 'psu', label: 'Power supplies', rule: 'Each one normal', place: 'full',
    tables: ['psus'], owns: (a) => a.area === 'Power' },
  { id: 'fans', label: 'Fans', rule: 'Each one normal', place: 'full',
    tables: ['fans'], owns: (a) => a.area === 'Cooling' },
  { id: 'flash', label: 'Flash free', rule: 'More than 10% left', place: 'full',
    scalars: ['rlFileTotalSizeOfFlash.0', 'rlFileFreeSizeOfFlash.0'], owns: (a) => a.area === 'Flash' },
  { id: 'stp', label: 'Spanning tree', rule: 'No churn, nothing stuck or inconsistent', place: 'full',
    scalars: ['dot1dStpTimeSinceTopologyChange.0', 'dot1dStpTopChanges.0'],
    tables: ['stpPorts', 'pvstInconsistencies', 'stpxInconsistencies'], owns: (a) => a.area === 'Spanning tree' },
  { id: 'dot1x', label: '802.1X lockouts', rule: 'No client locked out', place: 'full',
    tables: ['dot1xLocked'], owns: (a) => /^802\.1x$/i.test(a.area) },
  { id: 'portErrors', label: 'Port errors', rule: 'Error counters not growing', place: 'full',
    tables: ['interfaces'], owns: (a) => a.area === 'Interfaces' },
  { id: 'clock', label: 'Clock', rule: 'Time synchronized', place: 'full',
    scalars: ['rlClockStatus.0', 'rlSntpUnicastAdminState.0', 'rlSntpTimeSinceLastSync.0'] }
];
const BY_ID = new Map(CHECKS.map((c) => [c.id, c]));

const DEFAULT_FILE = path.join(__dirname, 'checks.json');
let file = process.env.SBS_CHECKS_FILE || DEFAULT_FILE;
let saved = null;   // { id: place } as read from the file (only what differs from the default)

function load() {
  if (saved) return saved;
  let raw = {};
  try { raw = JSON.parse(fs.readFileSync(file, 'utf8')); } catch (e) { raw = {}; }
  saved = Object.create(null);
  const places = raw && typeof raw.places === 'object' && raw.places ? raw.places : {};
  for (const [id, place] of Object.entries(places)) {
    if (allowed(id, place)) saved[id] = place;
  }
  return saved;
}

/** May check `id` go in `place`? */
function allowed(id, place) {
  const c = BY_ID.get(id);
  if (!c || !PLACES.includes(place)) return false;
  if (c.fixed) return place === c.place;
  if (c.required && place === 'off') return false;
  return true;
}

/** { id: place } for every check. */
function places() {
  const s = load();
  const out = {};
  for (const c of CHECKS) out[c.id] = s[c.id] || c.place;
  return out;
}

/** The list the page shows and edits. */
function list() {
  const now = places();
  return CHECKS.map((c) => ({
    id: c.id, label: c.label, rule: c.rule, place: now[c.id], usual: c.place,
    kind: c.probe ? 'probe' : (c.owns ? 'finding' : 'reading'),
    fixed: !!c.fixed, required: !!c.required
  }));
}

/**
 * Change presets: `changes` is { id: place }; `reset` puts every check back
 * in its usual preset first. Throws (with a sentence) on a check that does
 * not exist or may not go there; nothing is saved then.
 */
function update(changes, reset) {
  const next = Object.assign(Object.create(null), reset ? {} : load());
  for (const [id, place] of Object.entries(changes || {})) {
    const c = BY_ID.get(id);
    if (!c) throw userError('There is no check called "' + id + '".');
    if (!allowed(id, place)) {
      throw userError(c.fixed ? c.label + ' always runs every 30 seconds.'
        : (c.required && place === 'off' ? c.label + ' cannot be turned off; it can move between the two presets.'
          : 'Unknown preset "' + place + '".'));
    }
    if (place === c.place) delete next[id]; else next[id] = place;
  }
  rotate.writeFileAtomic(file, JSON.stringify({ places: next }, null, 2) + '\n');
  saved = next;
  return list();
}

function userError(message) { const e = new Error(message); e.userError = true; return e; }

/**
 * What the collector does this tick, from the presets:
 *  probe   - { cpu, poeW, cpuPps, configSaved }: which numbers the probe reads;
 *  scalars - scalars to read beside the probe for 'fast' finding checks;
 *  tables  - tables for a partial read for 'fast' finding checks;
 *  fast, full, off - Sets of check ids.
 */
function plan() {
  const now = places();
  const out = { probe: {}, scalars: [], tables: [], fast: new Set(), full: new Set(), off: new Set() };
  for (const c of CHECKS) {
    const place = now[c.id];
    out[place].add(c.id);
    if (c.probe) out.probe[c.probe] = place === 'fast';
    if (place !== 'fast' || c.probe) continue;
    for (const s of c.scalars || []) if (!out.scalars.includes(s)) out.scalars.push(s);
    for (const t of c.tables || []) if (!out.tables.includes(t)) out.tables.push(t);
  }
  return out;
}

/** The check a finding belongs to, or null (a finding no check owns). */
function ownerOf(alert) {
  for (const c of CHECKS) if (c.owns && c.owns(alert)) return c.id;
  return null;
}

/**
 * The findings as the checks are set, each tagged with the check it belongs
 * to (`check`): a check in the full-read preset keeps what the full read
 * (`fullAlerts`) found, a 30-second one what `fresh` (a tick's judgement)
 * found when there is one, and a check that is off shows nothing. A finding
 * no check owns stays with the full read. Ends with the "no problems" line
 * when nothing is left, as buildAlerts does.
 */
function placeFindings(fullAlerts, fresh, p) {
  p = p || plan();
  const out = [];
  for (const a of fullAlerts || []) {
    if (a.severity === 'ok') continue;
    const id = ownerOf(a);
    if (id && (p.off.has(id) || (fresh && p.fast.has(id)))) continue;
    out.push(id ? Object.assign({}, a, { check: id }) : a);
  }
  for (const a of fresh || []) {
    const id = ownerOf(a);
    if (id && p.fast.has(id)) out.push(Object.assign({}, a, { check: id }));
  }
  if (!out.length) out.push({ severity: 'ok', area: 'System', message: 'No problems detected in the polled health data.' });
  return out;
}

/** Testing: read the presets from another file. */
function useFile(f) { file = f || process.env.SBS_CHECKS_FILE || DEFAULT_FILE; saved = null; }

module.exports = { CHECKS, PLACES, list, places, update, plan, ownerOf, placeFindings, allowed, useFile };
