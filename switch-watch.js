'use strict';

/**
 * Drops and hardware use over SNMP, read-only: what each port's queues
 * dropped, what storm control dropped, which SFP modules are plugged in and
 * the readings they report about themselves, and how full the switch's
 * hardware tables are. Read with every full collection (module-collection.js
 * `watch`), since the counters move.
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101). Every shape below was
 * read on .253 (C1300-24MGP-4X, 4.1.9.92) on 3 Dec 2026; see SWITCH-NOTES
 * "Drops and hardware".
 *   rlInterfaceQueueStatisticsTable V.233.2.1 (ifIndex, queue 1..8, drop
 *     precedence 1): .4 TxPackets, .6 DroppedPackets (Counter64). Rows only
 *     for the 28 present ports, so the two columns are walked together.
 *   rlStormCtrlRateLimOperTable V.77.13.1 (ifIndex, traffic 1..6 as
 *     rlStormCtrlRateLimCfgTable): .1 PassCnt, .2 DropCnt (bytes,
 *     Counter64), .3 LastDropTime ("ddmmyyyyhhmmss"). A row for every one of
 *     the 416 ifIndex slots, so the present ports' drop counts are read by
 *     GET, and the last drop time only for a row that dropped.
 *   rlPhyTestGetTable V.90.1.2.1 (ifIndex, test type): types 5 to 9 are the
 *     transceiver's temperature, supply voltage, laser bias current, light
 *     sent and light received; .3 Result, .4 Units, .5 Alarm. .253 with a
 *     cabled SFP-10G-SR in te1/0/1: a walk gave only the copper cable-test
 *     rows, but a GET of 49.5 to 49.9 answered 37 (degree), 3298500
 *     (microVolt), 3326 (microAmper), -2315 and -9868 (milidbm), alarm 2
 *     (none), as `show fiber-ports optical-transceiver` printed. So the rows
 *     of each plugged-in module are also asked for by GET.
 *   rlSysmngTcamAllocationsTable V.204.1.1.1 (profile name, length-prefixed;
 *     pool: router 1, iscsi 2, voip 3, misc 4): .3 MinRequired, .4
 *     StaticConfig, .5 InUse, .6 PoolSize. .253: tcam0/misc 122 of 938,
 *     tcam1/router 8 of 132.
 *   rlSysmngResourceTable V.204.2.1.1 (route type 1..9): .2 CurrentUse,
 *     .3 CurrentUseHw, .4 CurrentMax, .5 CurrentMaxHw.
 *   rlComponentMapperTable V.243.1.1 (unit, component type, index): the
 *     switch's parts, an SFP module (type 5) among them, indexed by the
 *     port's ifIndex and listed only while one is plugged in: .4 VendorID,
 *     .5 DeviceID (the kind, "10G BASE-SR"), .10 SerialNumber, each padded
 *     with spaces. .9 ProductNumber and .11 PartNumber came back as a few raw
 *     bytes, not text, so they are not read. .253 with a Cisco SFP-10G-SR in
 *     te1/0/1 and no cable, 3 Dec 2026: the module listed here, no rows for it
 *     in rlPhyTestGetTable, and nothing in ENTITY-MIB or MAU-MIB.
 *   rlQosDenyAceStatisticsTable V.88.42.1 (ifIndex): .2 IfCounter, packets
 *     an access list's deny rule dropped on that port; a row for each
 *     ifIndex slot (425 on .253, all 0 on 4 Dec 2026), so the present ports
 *     are read by GET. rlQosDenyAceStatisticsOtherFlowCounter V.88.43.0:
 *     denies the switch could not put on a port.
 */

const snmp = require('net-snmp');
const { getChunk, num, text } = require('./switch-read');
const { presentPorts, walkColumns, getRows, counterValue, QUEUE_STATS, PHY_GET, TRAFFIC } = require('./switch-ports');

const V = '1.3.6.1.4.1.9.6.1.101';
const STORM_OPER = V + '.77.13.1';
const TCAM = V + '.204.1.1.1';
const RESOURCE = V + '.204.2.1.1';
const COMPONENTS = V + '.243.1.1';
const ACL_DENY = V + '.88.42.1';
const ACL_DENY_OTHER = V + '.88.43.0';
const COMPONENT_SFP = 5;

const POOL = { 1: 'router', 2: 'iscsi', 3: 'voip', 4: 'misc' };
const ROUTE_TYPE = { 1: 'ipv4', 2: 'ipv6', 3: 'ipmv4', 4: 'ipmv6', 5: 'nonIp', 6: 'ipv4Policy', 7: 'ipv6Policy', 8: 'vlanMapping', 9: 'totalCount' };
const SFP_TYPE = { 5: 'temperature', 6: 'supply', 7: 'txBias', 8: 'txPower', 9: 'rxPower' };
const PHY_UNITS = { 1: 'integer', 6: 'meter', 7: 'degree', 8: 'microVolt', 10: 'microAmper', 11: 'microWatt', 15: 'dbm', 16: 'decidbm', 17: 'milidbm' };
const PHY_ALARM = { 1: null, 2: null, 3: 'lowWarning', 4: 'highWarning', 5: 'lowAlarm', 6: 'highAlarm' };

const named = (map, v) => (v == null ? null : (map[Number(v)] || String(v)));

/** A length-prefixed string index ("5.116.99.97.109.48" is "tcam0") and what follows it. */
function stringIndex(arcs) {
  const n = arcs[0];
  return { text: String.fromCharCode(...arcs.slice(1, 1 + n)), rest: arcs.slice(1 + n) };
}

/** "03122026104512" (ddmmyyyyhhmmss) as "03-12-2026 10:45:12"; anything else as sent. */
function dropTime(v) {
  const t = v == null ? '' : text(v).trim();
  const m = /^(\d{2})(\d{2})(\d{4})(\d{2})(\d{2})(\d{2})$/.exec(t);
  return m ? m[1] + '-' + m[2] + '-' + m[3] + ' ' + m[4] + ':' + m[5] + ':' + m[6] : (t || null);
}

/** Each present port's queues: [{ ifIndex, queues: [{ queue, txPackets, droppedPackets }] }]. */
async function readQueues(session) {
  const by = new Map();
  for (const r of await walkColumns(session, QUEUE_STATS, [4, 6])) {
    const [ifIndex, queue] = r.index;
    if (!by.has(ifIndex)) by.set(ifIndex, { ifIndex, queues: [] });
    by.get(ifIndex).queues.push({ queue, txPackets: counterValue(r.cols[4]), droppedPackets: counterValue(r.cols[6]) });
  }
  return Array.from(by.values());
}

/** Storm control drops on the present ports: [{ ifIndex, traffic, droppedBytes, lastDrop }], every row read. */
async function readStormDrops(session, ifs) {
  const keys = [];
  for (const i of ifs) for (const t of Object.keys(TRAFFIC)) keys.push(i + '.' + t);
  const rows = (await getRows(session, STORM_OPER, [2], keys)).map((r) => ({
    ifIndex: r.index[0], traffic: TRAFFIC[r.index[1]] || String(r.index[1]),
    droppedBytes: counterValue(r.cols[2]), lastDrop: null, key: r.key
  }));
  const dropped = rows.filter((r) => r.droppedBytes > 0);
  for (let i = 0; i < dropped.length; i += 30) {
    const part = dropped.slice(i, i + 30);
    const vbs = await getChunk(session, part.map((r) => STORM_OPER + '.3.' + r.key)).catch(() => []);
    vbs.forEach((vb, n) => { if (vb && !snmp.isVarbindError(vb) && part[n]) part[n].lastDrop = dropTime(vb.value); });
  }
  return rows.map(({ key, ...r }) => r);
}

/**
 * Printable text with the padding trimmed; null for nothing or for raw bytes,
 * which the walk hands over as hex ("66 b4 0c").
 */
function moduleText(v) {
  if (v == null) return null;
  const t = (Buffer.isBuffer(v) ? v.toString('latin1') : text(v)).trim();
  return t && /^[\x20-\x7e]+$/.test(t) && !/^[0-9a-f]{2}( [0-9a-f]{2})+$/i.test(t) ? t : null;
}

/** The SFP modules the switch lists among its parts: [{ ifIndex, vendor, kind, serial }]. */
async function readModules(session) {
  const out = [];
  for (const r of await walkColumns(session, COMPONENTS, [4, 5, 10])) {
    const [, type, ifIndex] = r.index;
    if (type !== COMPONENT_SFP || !ifIndex) continue;
    out.push({ ifIndex, vendor: moduleText(r.cols[4]), kind: moduleText(r.cols[5]), serial: moduleText(r.cols[10]) });
  }
  return out;
}

/**
 * Each SFP module, plugged in or reporting readings: [{ ifIndex, module,
 * temperature, supply, txBias, txPower, rxPower }]. module is { vendor,
 * kind, serial } or null; each reading { value, unit, alarm } or null (a
 * module with no link, or without diagnostics, reports none).
 */
async function readSfp(session) {
  const by = new Map();
  const blank = (ifIndex) => ({ ifIndex, module: null, temperature: null, supply: null, txBias: null, txPower: null, rxPower: null });
  const put = (ifIndex, type, cols) => {
    const what = SFP_TYPE[type];
    if (!what || cols[3] == null) return;
    if (!by.has(ifIndex)) by.set(ifIndex, blank(ifIndex));
    by.get(ifIndex)[what] = { value: num(cols[3]), unit: named(PHY_UNITS, cols[4]), alarm: PHY_ALARM[Number(cols[5])] || null };
  };
  const modules = await readModules(session).catch(() => []);
  for (const m of modules) {
    by.set(m.ifIndex, Object.assign(blank(m.ifIndex), { module: { vendor: m.vendor, kind: m.kind, serial: m.serial } }));
  }
  for (const r of await walkColumns(session, PHY_GET, [3, 4, 5]).catch(() => [])) put(r.index[0], r.index[1], r.cols);
  // A module's readings are not in a walk of the table on .253 but answer a
  // GET of their own rows, so each plugged-in module the walk left without
  // readings is asked for them directly. No such row: no readings.
  const ask = modules.filter((m) => !Object.keys(SFP_TYPE).some((t) => by.get(m.ifIndex)[SFP_TYPE[t]]));
  const keys = [];
  for (const m of ask) for (const t of Object.keys(SFP_TYPE)) keys.push(m.ifIndex + '.' + t);
  if (keys.length) {
    for (const r of await getRows(session, PHY_GET, [3, 4, 5], keys).catch(() => [])) put(r.index[0], r.index[1], r.cols);
  }
  return Array.from(by.values()).sort((a, b) => a.ifIndex - b.ifIndex);
}

/** The TCAM pools: [{ profile, pool, minimum, fixed, inUse, size }]. */
async function readTcam(session) {
  return (await walkColumns(session, TCAM, [3, 4, 5, 6])).map((r) => {
    const { text: profile, rest } = stringIndex(r.index);
    return { profile, pool: named(POOL, rest[0]), minimum: num(r.cols[3]), fixed: num(r.cols[4]), inUse: num(r.cols[5]), size: num(r.cols[6]) };
  });
}

/** Routes of each kind: [{ type, inUse, max, inUseHw, maxHw }]. */
async function readRoutes(session) {
  return (await walkColumns(session, RESOURCE, [2, 3, 4, 5])).map((r) => ({
    type: named(ROUTE_TYPE, r.index[0]), inUse: num(r.cols[2]), inUseHw: num(r.cols[3]), max: num(r.cols[4]), maxHw: num(r.cols[5])
  }));
}

/**
 * Everything the Drops and hardware cards show. A part the switch does not
 * answer is empty, never an error for the whole read.
 */
/** Packets access lists denied, per port, and those on no port. */
async function readAclDenies(session, ifs) {
  const ports = (await getRows(session, ACL_DENY, [2], ifs)).map((r) => ({ ifIndex: r.index[0], denied: num(r.cols[2]) }));
  const [o] = await getChunk(session, [ACL_DENY_OTHER]).catch(() => []);
  const other = o && !snmp.isVarbindError(o) ? num(o.value) : null;
  return ports.length || other != null ? { ports, other } : null;
}

async function readWatch(session) {
  const safe = (p) => p.catch(() => []);
  const ifs = await safe(presentPorts(session));
  return {
    queues: await safe(readQueues(session)),
    storm: await safe(readStormDrops(session, ifs)),
    sfp: await safe(readSfp(session)),
    tcam: await safe(readTcam(session)),
    routes: await safe(readRoutes(session)),
    aclDenies: await readAclDenies(session, ifs).catch(() => null)
  };
}

module.exports = { readWatch, readAclDenies, ACL_DENY, ACL_DENY_OTHER, stringIndex, dropTime, STORM_OPER, TCAM, RESOURCE, COMPONENTS };
