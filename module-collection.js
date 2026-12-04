'use strict';

/**
 * The panels whose data is a server-side view rather than health tables --
 * SNMP configuration, Flash files, Packet capture, Reboot and firmware, RMON and sFlow, the switch's own log -- read for the server
 * collector (SERVER-STANDARD §3c), so they ride the snapshot like every other
 * panel instead of loading when opened.
 *
 * One session, the reads one after another (a C1300 agent handles concurrent
 * sessions badly, especially right after a VACM or community change), closed at
 * the end. Each module's reader is the same function its route uses, so the
 * snapshot and a live read can never disagree in shape. A module that fails
 * comes back as { ok: false, error } and does not stop the others.
 */

const snmp = require('net-snmp');
const mib = require('./mibdb');
const { buildSnmpSession, snmpConfigBundle, describeVarbind } = require('./snmp-core');
const { getChunk } = require('./switch-read');
const { recordingSession, serialise, recordedAgent } = require('./scripts/lib/snmp-recording');
const snmpConfig = require('./snmp-config');
const { listFlash } = require('./routes/flash');
const { listCaptures } = require('./routes/opc');
const { readMaint } = require('./switch-maint');
const { readSystem, readTime, clockScalars } = require('./switch-system');
const { readPorts, presentPorts, presentTypes, readPortSecurity } = require('./switch-ports');
const { readStp } = require('./switch-stp');
const { readSecurity } = require('./switch-security');
const { readIpv6 } = require('./switch-ipv6');
const { readQos } = require('./switch-qos');
const { readDhcp } = require('./switch-dhcp');
const { readMonitor } = require('./switch-monitor');
const { readLogs } = require('./switch-logs');
const { readWatch } = require('./switch-watch');
const { readAccess } = require('./switch-access');
const { readPhonePower } = require('./switch-phonepower');
const { readNeighbours } = require('./switch-neighbours');

const READERS = {
  snmpConfig: (session, target) => snmpConfig.readAll(snmpConfigBundle(session), {
    version: target.version, community: target.community, user: target.v3 && target.v3.username
  }),
  flash: (session) => listFlash(session),
  captures: (session) => listCaptures(session),
  maint: (session) => readMaint(session),
  system: (session) => readSystem(session),
  ports: (session) => readPorts(session),
  stp: (session) => readStp(session),
  security: (session) => readSecurity(session),
  ipv6: (session) => readIpv6(session),
  qos: (session) => readQos(session),
  dhcp: (session) => readDhcp(session),
  monitor: (session) => readMonitor(session),
  logs: (session) => readLogs(session),
  watch: (session) => readWatch(session),
  access: (session) => readAccess(session),
  phonepower: (session) => readPhonePower(session),
  neighbours: (session) => readNeighbours(session)
};

const MODULE_KEYS = Object.keys(READERS);

// One part of a module, read on its own when a trap concerns only that part
// ("module.part": the collector puts the result at data[module][part]). Never
// read by a full collection, which reads the whole module.
const PART_READERS = {
  // The clock traps: the clock and time servers, not users and access.
  'system.time': (session) => readTime(session),
  // Port security locked or unlocked a port: the lock settings, not PoE,
  // storm control, LLDP and the rest of Port features.
  'ports.security': async (session) => readPortSecurity(session, await presentPorts(session))
};

/**
 * Read modules (or parts) over one session. `raw`, when given, is filled
 * with what the switch answered for each whole module that read cleanly:
 * raw[key] = { varbinds, asked } (scripts/lib/snmp-recording.js), the
 * material readBack() replays after a write.
 */
async function collectModulesFor(target, keys, raw) {
  const out = {};
  const reader = (k) => READERS[k] || PART_READERS[k];
  const want = (keys || MODULE_KEYS).filter((k) => reader(k));
  if (!want.length) return out;
  const session = buildSnmpSession(target);
  session.on('error', () => { /* a reply that fails to parse; the read reports it */ });
  const rec = raw ? { store: new Map(), asked: new Set() } : null;
  if (rec) recordingSession(session, rec);
  // The list of present interfaces is read once per session and shared by
  // every reader that needs it (presentTypes). Read it first, so each
  // module's recording holds those answers: otherwise only the first reader
  // to ask has them, and a later one's read-back after a write asks for
  // something its recording lacks and is re-read in full.
  let shared = null;
  if (rec) {
    try { await presentTypes(session); } catch (e) { /* each reader copes without it */ }
    shared = { store: rec.store, asked: rec.asked };
  }
  try {
    for (const key of want) {
      if (rec) { rec.store = new Map(shared.store); rec.asked = new Set(shared.asked); }
      try { out[key] = await reader(key)(session, target); }
      catch (e) { out[key] = { ok: false, error: e.message }; }
      if (rec && READERS[key] && !(out[key] && (out[key].ok === false || out[key].error))) {
        raw[key] = { varbinds: serialise(rec), asked: rec.asked };
      }
    }
  } finally {
    try { session.close(); } catch (e) { /* already closed */ }
  }
  return out;
}

/**
 * Health scalars a module read also holds, to keep the two in step when only
 * the module was re-read (collector.refreshModules): Clock and time servers
 * reads the Overview's clock scalars too. { name: { value, display, oid } }.
 */
function scalarsFromModules(got) {
  const sys = got && (got.system || (got['system.time'] && { time: got['system.time'] }));
  return sys && sys.ok !== false && !sys.error ? clockScalars(sys) : {};
}

// The column (or scalar) an OID is an instance of, by the MIB; null when the
// MIB does not know it.
function columnOf(oid) {
  const at = mib.entryForOid(oid);
  return at ? at.entry.oid : null;
}

/**
 * After a write: read back exactly what was written, nothing else, and work
 * out what the panels show from it.
 *
 * One GET of the written OIDs. Its answers are returned as `cells` (the
 * shape describeVarbind gives, for the health tables). Each module whose
 * last read holds those columns (`raw`, from collectModulesFor) is then
 * computed again by its own reader, against that read with the write and
 * the switch's answers put in (recordedAgent: a created row is added, a
 * destroyed one removed). That replay asks the switch nothing. When the
 * reader asks for anything its last read did not (a mode change that sends
 * it to other tables, rows that moved), the replay cannot answer it: the
 * module is listed in `stale` for a real read instead.
 *
 * Resolves { cells, modules, raw, stale }: modules[key] the module's data,
 * raw[key] its read with the write put in, stale the keys to read again.
 */
async function readBack(target, written, raw) {
  const vbs = [];
  const seen = new Set();
  for (const vb of written || []) if (vb && vb.oid && !seen.has(vb.oid)) { seen.add(vb.oid); vbs.push(vb); }
  const out = { cells: [], modules: {}, raw: {}, stale: [] };
  if (!vbs.length) return out;
  const session = buildSnmpSession(target);
  session.on('error', () => { /* a reply that fails to parse; the GET reports it */ });
  let got;
  try { got = await getChunk(session, vbs.map((vb) => vb.oid)); }
  finally { try { session.close(); } catch (e) { /* already closed */ } }
  const answered = got.filter((vb) => vb && !snmp.isVarbindError(vb));
  out.cells = answered.map(describeVarbind);

  const columns = new Set(vbs.map((vb) => columnOf(vb.oid)).filter(Boolean));
  for (const [key, r] of Object.entries(raw || {})) {
    if (!READERS[key] || !r || !Array.isArray(r.varbinds)) continue;
    if (!r.varbinds.some(([oid]) => columns.has(columnOf(oid)))) continue;
    let missed = false;
    const agent = recordedAgent(r.varbinds, { writable: true, onRequest: (k) => { if (!r.asked.has(k)) missed = true; } });
    try {
      await new Promise((resolve, reject) => agent.session().set(vbs, (e) => (e ? reject(e) : resolve())));
      for (const vb of answered) agent.put(vb.oid, vb.type, vb.value);
      const data = await READERS[key](agent.session(), target);
      if (missed || (data && (data.ok === false || data.error))) { out.stale.push(key); continue; }
      out.modules[key] = data;
      out.raw[key] = { varbinds: agent.varbinds(), asked: r.asked };
    } catch (e) {
      out.stale.push(key);
    }
  }
  return out;
}

module.exports = { collectModulesFor, readBack, scalarsFromModules, MODULE_KEYS, PART_KEYS: Object.keys(PART_READERS) };
