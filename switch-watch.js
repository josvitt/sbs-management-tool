'use strict';

/**
 * Drops and hardware use over SNMP, read-only: what each port's queues
 * dropped, what storm control dropped, the readings SFP modules report about
 * themselves, and how full the switch's hardware tables are. Read with every
 * full collection (module-collection.js `watch`), since the counters move.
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
 *     sent and light received; .3 Result, .4 Units, .5 Alarm. .253 has no
 *     SFP module in, and answered only its copper cable-test rows, so this
 *     part is built from the MIB and not yet seen with a module.
 *   rlSysmngTcamAllocationsTable V.204.1.1.1 (profile name, length-prefixed;
 *     pool: router 1, iscsi 2, voip 3, misc 4): .3 MinRequired, .4
 *     StaticConfig, .5 InUse, .6 PoolSize. .253: tcam0/misc 122 of 938,
 *     tcam1/router 8 of 132.
 *   rlSysmngResourceTable V.204.2.1.1 (route type 1..9): .2 CurrentUse,
 *     .3 CurrentUseHw, .4 CurrentMax, .5 CurrentMaxHw.
 */

const snmp = require('net-snmp');
const { getChunk, num, text } = require('./switch-read');
const { presentPorts, walkColumns, getRows, counterValue, QUEUE_STATS, PHY_GET, TRAFFIC } = require('./switch-ports');

const V = '1.3.6.1.4.1.9.6.1.101';
const STORM_OPER = V + '.77.13.1';
const TCAM = V + '.204.1.1.1';
const RESOURCE = V + '.204.2.1.1';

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

/** What each SFP module reports: [{ ifIndex, temperature, supply, txBias, txPower, rxPower }], each { value, unit, alarm }. */
async function readSfp(session) {
  const by = new Map();
  for (const r of await walkColumns(session, PHY_GET, [3, 4, 5])) {
    const [ifIndex, type] = r.index;
    const what = SFP_TYPE[type];
    if (!what || r.cols[3] == null) continue;
    if (!by.has(ifIndex)) by.set(ifIndex, { ifIndex, temperature: null, supply: null, txBias: null, txPower: null, rxPower: null });
    by.get(ifIndex)[what] = { value: num(r.cols[3]), unit: named(PHY_UNITS, r.cols[4]), alarm: PHY_ALARM[Number(r.cols[5])] || null };
  }
  return Array.from(by.values());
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
async function readWatch(session) {
  const safe = (p) => p.catch(() => []);
  const ifs = await safe(presentPorts(session));
  return {
    queues: await safe(readQueues(session)),
    storm: await safe(readStormDrops(session, ifs)),
    sfp: await safe(readSfp(session)),
    tcam: await safe(readTcam(session)),
    routes: await safe(readRoutes(session))
  };
}

module.exports = { readWatch, stringIndex, dropTime, STORM_OPER, TCAM, RESOURCE };
