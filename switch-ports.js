'use strict';

/**
 * Port features over SNMP: PoE settings, port security, storm control,
 * errdisable recovery, LLDP, CDP, Energy Efficient Ethernet, port
 * mirroring (SPAN) and cable test results.
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101 unless noted):
 *   pethPsePortTable 1.3.6.1.2.1.105.1.1.1 (index group.port):
 *     .3 AdminEnable (1/2), .6 DetectionStatus, .7 PowerPriority (critical 1,
 *     high 2, low 3), .10 PowerClassifications (class0 1 .. class4 5)
 *   rlPethPsePortTable V.108.1.1 (same index): .5 OutputPower (mW),
 *     .6 PowerLimit (mW, rw), .9 OperPowerLimit (mW), .13 SupportPoeType
 *   rlPethPseBtPortTable V.151.1.1 (same index), 802.3bt per pair set:
 *     pair set A .2 Detection, .3 MeasuredClass, .4 AssignedClass,
 *     .5 AllocPower (mW), .6 InvalidSignature, .7 PowerDenied, .8 Overload,
 *     .9 MPSAbsent counters; pair set B .11 to .18 the same; .19 class
 *     method (regular 1, autoclass 2); .20/.21 status words, A and B.
 *     Class is noClass 1, class1 2 .. class8 9.
 *   swIfTable V.43.1.1 (ifIndex): .8 LockAdminStatus (locked 1, unlocked 2),
 *     .9 LockOperStatus, .37 LockLimitationMode (disabled 1, dynamic 2,
 *     secure-permanent 3, secure-delete-on-reset 4), .38 LockMaxMacAddresses,
 *     .39 LockMacAddressesCount
 *   rlStormCtrlRateLimCfgTable V.77.12.1 (ifIndex, traffic: broadcast 1,
 *     multicastRegistered 2, multicastUnregistered 3, multicastAll 4,
 *     unknownUnicast 5, all 6): .2 Rate, .3 Unit, .4 Action. (The older
 *     rlStormCtrlTable, V.77.8, is empty on a C1300 on 4.1.9.92.)
 *   rlifPresentType V.54.43.1.3 (ifIndex): which interfaces exist. Most
 *     per-port tables carry a row for every possible ifIndex (416 on a
 *     24-port C1300), so the present Ethernet ports are read with a GET each.
 *   rlErrdisableRecovery V.128: .1 Interval (s), .2.1 cause table
 *     (.2 Enable), .3.1 per-port table (.1 Reason, .2 Enable, .3 TimeToRecover)
 *   lldpPortConfigTable 1.0.8802.1.1.2.1.1.6.1 (port number): .2 AdminStatus
 *     (txOnly 1, rxOnly 2, txAndRx 3, disabled 4), .4 TLVsTxEnable (BITS,
 *     bit 0 the MSB: portDesc, sysName, sysDesc, sysCap); rlLldpEnabled
 *     V.110.1.1.1
 *   What LLDP sends beyond the basic TLVs (v2.25), per port number (the
 *     ifIndex on a C1300), each BITS with bit 0 the MSB of the first byte:
 *     lldpXdot3PortConfigTLVsTxEnable 1.0.8802.1.1.2.1.5.4623.1.1.1.1.1
 *       (macPhyConfigStatus, powerViaMDI, linkAggregation, maxFrameSize);
 *     lldpXMedPortConfigTable 1.0.8802.1.1.2.1.5.1.1.1.2.1 (the C1300 MIB
 *       puts LLDP-MED here, not under 4795): .1 CapSupported (ro), .2
 *       TLVsTxEnable (capabilities, networkPolicy, location, extendedPSE,
 *       extendedPD, inventory).
 *     .253 (4.1.9.92), 3 Dec 2026, every port: 802.3 0x40 (power only), MED
 *       supported 0xf4, sent 0xc0 (capabilities and network policy).
 *   lldpXMedLocLocationTable 1.0.8802.1.1.2.1.5.1.1.2.9.1 (v2.26), index
 *     port number . LocationSubtype (coordinateBased 2, civicAddress 3,
 *     elin 4): .2 Info, OCTET STRING 0..256. Empty on .253 until set. A civic
 *     address is LCI length, what, country, then type/length/value parts
 *     (RFC 4776); an ELIN is ASCII digits; a coordinate is the 16-byte LCI.
 *   cdpGlobalRun 1.3.6.1.4.1.9.9.23.1.3.1; cdpInterfaceEnable
 *     1.3.6.1.4.1.9.9.23.1.1.1.1.2 (ifIndex)
 *   rlEee V.149: .1 Enable; .2.1 per-port (.1 Admin, .3 Remote, .4 Oper)
 *   rlSpan V.219: .2.1 destinations (session; .2 ifIndex, .3 reflector,
 *     .4 port type, .5 RSPAN VLAN, .6 row status); .3.1 sources (session,
 *     type, index; .4 direction rx 1, tx 2, both 3, .5 row status)
 *   rlPhyTestGetTable V.90.1.2.1 (ifIndex, test type): .2 Status, .3 Result,
 *     .4 Units, .6 TimeStamp
 *   rlLbd V.127 (loopback detection): .1 Enable (TruthValue), .2
 *     DetectionInterval (5..60 s), .3 Mode; rlLbdPortTable .4.1 (ifIndex):
 *     .1 AdminStatus (enabled 1, disabled 2), .2 OperStatus (inactive 1,
 *     active 2, loopDetected 3)
 *   dot3StatsTable 1.3.6.1.2.1.10.7.2.1 and rlInterfaceQueueStatisticsTable
 *     V.233.2.1: one port's error detail and queues, read when its popout's
 *     Counters tab opens (readPortErrors)
 *   rlJumboFrames V.91: .1 CurrentStatus, .2 StatusAfterReset (enable 1,
 *     disable 2); the change takes effect when the switch restarts
 */

const snmp = require('net-snmp');
const { getChunk, getScalars, num, truth, text } = require('./switch-read');
const { setVarbinds, tryForms, getBytes, I, OCT, checkIfIndex } = require('./snmp-write');
const { bufferToBigInt } = require('./snmp-core');
const checkFront = (i) => checkIfIndex(i, { frontPanel: true });

const V = '1.3.6.1.4.1.9.6.1.101';
const PETH = '1.3.6.1.2.1.105.1.1.1';
const RL_PETH = V + '.108.1.1';
const BT_PORTS = V + '.151.1.1';
const SWIF = V + '.43.1.1';
const STORM = V + '.77.12.1';
const PRESENT_TYPE = V + '.54.43.1.3';
const IF_ENTRY = '1.3.6.1.2.1.2.2.1';   // IF-MIB ifEntry: .3 ifType, .8 ifOperStatus
const ERRDIS = V + '.128';
const LLDP_PORTS = '1.0.8802.1.1.2.1.1.6.1';
const LLDP_DOT3_PORTS = '1.0.8802.1.1.2.1.5.4623.1.1.1.1';
const LLDP_MED_PORTS = '1.0.8802.1.1.2.1.5.1.1.1.2.1';
// The bits of each TLV set, in order from bit 0 (the MSB of the first byte).
const LLDP_TLVS = {
  basic: ['portDesc', 'sysName', 'sysDesc', 'sysCap'],
  dot3: ['macPhy', 'power', 'linkAggregation', 'maxFrameSize'],
  med: ['capabilities', 'networkPolicy', 'location', 'extendedPSE', 'extendedPD', 'inventory']
};
const CDP_IF = '1.3.6.1.4.1.9.9.23.1.1.1.1';
// lldpXMedLocLocationTable: index port number (the ifIndex) . subtype, .2 Info.
const LLDP_MED_LOCATION = '1.0.8802.1.1.2.1.5.1.1.2.9.1';
const LOCATION_KIND = { coordinate: 2, civic: 3, elin: 4 };
// RFC 4776 civic address types the panel names. Others read back as `other`.
const CIVIC_TYPES = {
  state: 1, county: 2, city: 3, district: 4, street: 6, streetSuffix: 18, number: 19,
  numberSuffix: 20, landmark: 21, extra: 22, name: 23, postcode: 24, building: 25,
  unit: 26, floor: 27, room: 28
};
const EEE_PORTS = V + '.149.2.1';
const SPAN_DEST = V + '.219.2.1';
const SPAN_SRC = V + '.219.3.1';
const PHY_GET = V + '.90.1.2.1';
const LBD = V + '.127';
const LBD_PORTS = LBD + '.4.1';
const JUMBO = V + '.91';
const PROTECTED = V + '.132.1.1';   // rlProtectedPortsTable: .1 type (not-protected 1, protected 2), index ifIndex
const UDLD = V + '.218';
const UDLD_PORTS = UDLD + '.1.1';    // rlUdldPortTable: .2 admin, .3 oper, .5 state, .6 neighbours, index ifIndex
const GREEN = V + '.134';
const GREEN_PORTS = GREEN + '.8.1';  // rlGreenEthPortTable: index ifIndex.type (energyDetect 1, shortReach 2)

const SCALARS = {
  errdisInterval: ERRDIS + '.1.0',
  lldp: V + '.110.1.1.1.0',
  cdp: '1.3.6.1.4.1.9.9.23.1.3.1.0',
  eee: V + '.149.1.0',
  lbd: LBD + '.1.0',
  lbdInterval: LBD + '.2.0',
  lbdMode: LBD + '.3.0',
  jumboNow: JUMBO + '.1.0',
  jumboAfterRestart: JUMBO + '.2.0',
  udldMode: UDLD + '.3.0',
  udldMessageTime: UDLD + '.4.0',
  greenEnergyDetect: GREEN + '.1.0',
  greenShortReach: GREEN + '.2.0',
  greenPowerNowMw: GREEN + '.3.0',
  greenPowerWithoutMw: GREEN + '.4.0',
  greenSavedWh: GREEN + '.5.0'
};

const POE_PRIORITY = { 1: 'critical', 2: 'high', 3: 'low' };
// rlPethPseBtPortTable (CISCOSB-poebt): detection and class per pair set.
const BT_DETECT = { 1: 'disabled', 2: 'searching', 3: 'deliveringPower', 4: 'fault' };
const BT_CLASS = { 1: 'none', 2: '1', 3: '2', 4: '3', 5: '4', 6: '5', 7: '6', 8: '7', 9: '8' };
const BT_METHOD = { 1: 'regular', 2: 'autoclass' };
const POE_DETECT = { 1: 'disabled', 2: 'searching', 3: 'deliveringPower', 4: 'fault', 5: 'test', 6: 'otherFault' };
const POE_TYPE = { 1: 'none', 2: 'poe', 3: 'poeplus', 4: 'poe60w', 5: 'poeBTtype3', 6: 'poeBTtype4', 7: 'poeBTtype32pair' };
const LOCK_MODE = { 1: 'disabled', 2: 'dynamic', 3: 'secure-permanent', 4: 'secure-delete-on-reset' };
const LLDP_ADMIN = { 1: 'txOnly', 2: 'rxOnly', 3: 'txAndRx', 4: 'disabled' };
const CAUSES = { 1: 'loopback-detection', 2: 'port-security', 3: 'dot1x-src-address', 4: 'acl-deny',
  5: 'stp-bpdu-guard', 6: 'stp-loopback-guard', 7: 'pcb-overheat', 8: 'udld', 9: 'storm-control',
  10: 'link-flapping', 11: 'link-state-group' };
const REFLECTOR = { 1: 'span', 2: 'rspan-start', 3: 'rspan-final' };
const SPAN_PORT_TYPE = { 1: 'monitor-only', 2: 'network' };
const SRC_TYPE = { 1: 'port', 2: 'vlan', 3: 'flow', 4: 'remote-vlan' };
const DIRECTION = { 1: 'rx', 2: 'tx', 3: 'both' };
const PHY_TYPE = { 2: 'cableStatus', 3: 'cableFault', 4: 'cableLength',
  13: 'pair1', 14: 'pair2', 15: 'pair3', 16: 'pair4',
  17: 'polarity1', 18: 'polarity2', 19: 'polarity3', 20: 'polarity4',
  21: 'skew1', 22: 'skew2', 23: 'skew3', 24: 'skew4' };
const PHY_SET = V + '.90.1.1.1.1';   // rlPhyTestSetType, index ifIndex
const TRAFFIC = { 1: 'broadcast', 2: 'multicastRegistered', 3: 'multicastUnregistered', 4: 'multicastAll', 5: 'unknownUnicast', 6: 'all' };
const LBD_MODE = { 1: 'source-mac-addr', 2: 'base-mac-addr', 3: 'broadcast-mac-addr', 4: 'predefined-multicast-mac-addr', 5: 'user-defined-mac-addr' };
const LBD_OPER = { 1: 'inactive', 2: 'active', 3: 'loopDetected' };
// UDLD (CISCOSB-udld): the switch-wide mode, a port's mode and what it found.
const UDLD_GLOBAL = { 1: 'normal', 2: 'aggressive', 3: 'disabled' };
const UDLD_PORT = { 1: 'normal', 2: 'aggressive', 3: 'disabled', 4: 'default' };
const UDLD_STATE = { 1: 'shutdown', 2: 'idle', 3: 'detection', 4: 'undetermined', 5: 'bidirectional' };
// Green Ethernet (CISCOSB-greeneth): a port's two kinds of saving, and why
// one is not running (NonOperReasonType).
const GREEN_KIND = { 1: 'energyDetect', 2: 'shortReach' };
const GREEN_REASON = { 1: 'np', 2: 'lt', 3: 'lu', 4: 'ls', 5: 'll', 6: 'er', 7: 'ld', 8: 'unknown' };
const CABLE_LENGTH = { 0: null, 1: 'under50m', 2: '50to80m', 3: '80to110m', 4: '110to140m', 5: 'over140m' };
const PHY_STATUS = { 1: 'none', 2: 'success', 3: 'inProgress', 4: 'notSupported', 5: 'unableToRun', 6: 'aborted', 7: 'failed' };

const named = (map, v) => (v == null ? null : (map[Number(v)] || String(v)));

async function walk(session, base) {
  const { boundedWalkPromise } = require('./collection');
  const rows = await boundedWalkPromise(session, base, 'getbulk', { maxRows: 600 });
  return rows.filter((vb) => !snmp.isVarbindError(vb) && String(vb.oid).indexOf(base + '.') === 0);
}

/**
 * Some columns of a table, walked together: one GETBULK stream carries every
 * column still open (snmp-core walks each to its own boundary, and falls back
 * to one column at a time if the switch rejects the combined request). Only
 * the named columns, never the whole row: a whole-table walk of a wide table
 * like swIfTable would run to thousands of rows. Resolves
 * [{ index: [arcs], key: 'a.b', cols: { n: value } }] in index order.
 */
async function walkColumns(session, table, cols) {
  const bases = cols.map((c) => table + '.' + c);
  const { boundedWalkPromise } = require('./collection');
  let vbs = [];
  try { vbs = await boundedWalkPromise(session, bases.length === 1 ? bases[0] : bases, 'getbulk', { maxRows: 600 }); } catch (e) {
    // Nothing came back at all (a timeout, say, which the combined walk does
    // not retry column by column): walk the columns one at a time, as before,
    // so one column the switch chokes on cannot empty the whole table.
    vbs = [];
    if (bases.length > 1) {
      for (const base of bases) {
        try { for (const vb of await walk(session, base)) vbs.push(vb); } catch (err) { /* that column only */ }
      }
    }
  }
  const rows = new Map();
  for (const vb of vbs) {
    if (!vb || snmp.isVarbindError(vb)) continue;
    const at = bases.findIndex((b) => String(vb.oid).indexOf(b + '.') === 0);
    if (at < 0) continue;
    const key = vb.oid.slice(bases[at].length + 1);
    if (!rows.has(key)) rows.set(key, { index: key.split('.').map(Number), key, cols: {} });
    rows.get(key).cols[cols[at]] = vb.value;
  }
  // Index order, as one walk per column gave when the first column held
  // every row.
  const cmp = (a, b) => { for (let i = 0; i < Math.max(a.length, b.length); i++) { const x = a[i] === undefined ? -1 : a[i], y = b[i] === undefined ? -1 : b[i]; if (x !== y) return x - y; } return 0; };
  return Array.from(rows.values()).sort((a, b) => cmp(a.index, b.index));
}

/**
 * Every present interface's ifIndex and rlifPresentType, read once per
 * session: the Port features, Spanning tree and QoS readers all need the list,
 * and the server's module collection runs them over one session, so they
 * share one walk instead of each making its own. A new session (the next
 * collection, or a read after a write) reads it afresh.
 */
const presentCache = new WeakMap();
function presentTypes(session) {
  if (session && presentCache.has(session)) return presentCache.get(session);
  const p = walk(session, PRESENT_TYPE).catch(() => [])
    .then((vbs) => vbs.map((vb) => ({ ifIndex: Number(vb.oid.slice(PRESENT_TYPE.length + 1)), type: Number(vb.value) })))
    .then((list) => (list.length ? list : presentFromIfMib(session)));
  // A failed read is not kept: the next reader tries again.
  if (session && typeof session === 'object') {
    presentCache.set(session, p);
    p.catch(() => presentCache.delete(session));
  }
  return p;
}

/**
 * The same list from IF-MIB, for a switch that has no rlifPresentTable (a
 * C1300X answers nothing for it; SWITCH-NOTES "Interfaces and VLANs").
 * ifType uses the same numbers as rlifPresentType (6 Ethernet, 161 port
 * channel). IF-MIB lists the whole stack's ifIndex space, so interfaces whose
 * ifOperStatus is notPresent(6) are left out, as rlifPresentTable would.
 * Without this, every reader that starts from the list of ports (Port
 * features, Spanning tree, QoS) found no ports on a C1300X.
 */
async function presentFromIfMib(session) {
  const rows = await walkColumns(session, IF_ENTRY, [3, 8]);
  return rows
    .filter((r) => r.cols[3] != null && Number(r.cols[8]) !== 6)
    .map((r) => ({ ifIndex: r.index[0], type: Number(r.cols[3]) }));
}

/**
 * The present front-panel Ethernet ports' ifIndexes, from rlifPresentType.
 * Port channels start at 1000; above that, an Ethernet row is the
 * out-of-band management port (1800 on a C1300), which has none of these
 * features.
 */
async function presentPorts(session) {
  return (await presentTypes(session))
    .filter((p) => p.type === 6 && p.ifIndex < 1000)
    .map((p) => p.ifIndex)
    .sort((a, b) => a - b);
}

/**
 * Some columns of the rows at the given indexes, by GET, 30 varbinds a
 * request. Resolves [{ index, key, cols }] for the rows that answered.
 */
async function getRows(session, table, cols, keys) {
  const oids = [];
  for (const k of keys) for (const c of cols) oids.push(table + '.' + c + '.' + k);
  const got = new Map();
  for (let i = 0; i < oids.length; i += 30) {
    const vbs = await getChunk(session, oids.slice(i, i + 30));
    for (const vb of vbs) {
      if (!vb || snmp.isVarbindError(vb) || vb.value == null) continue;
      const rest = vb.oid.slice(table.length + 1);
      const dot = rest.indexOf('.');
      const c = Number(rest.slice(0, dot)), key = rest.slice(dot + 1);
      if (!got.has(key)) got.set(key, {});
      got.get(key)[c] = vb.value;
    }
  }
  return keys.map(String).filter((k) => got.has(k))
    .map((k) => ({ index: k.split('.').map(Number), key: k, cols: got.get(k) }));
}

/**
 * The 802.3bt detail of each port that has it, by the PoE row key
 * (group.port): each pair set's state, measured and assigned class,
 * allocated power and fault counters. Empty on a switch without the table
 * (a C1300X answers nothing; .253, a C1300-24MGP-4X, answers all 24 ports).
 */
async function readPoeBt(session) {
  const rows = await walkColumns(session, BT_PORTS, [2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21]);
  // Pair sets A (from .2) and B (from .11) have the same eight columns.
  const pair = (c, at) => ({
    detection: named(BT_DETECT, c[at]),
    measuredClass: named(BT_CLASS, c[at + 1]),
    assignedClass: named(BT_CLASS, c[at + 2]),
    allocMw: num(c[at + 3]),
    invalidSignature: num(c[at + 4]),
    denied: num(c[at + 5]),
    overload: num(c[at + 6]),
    mpsAbsent: num(c[at + 7])
  });
  return new Map(rows.map((r) => {
    const c = r.cols;
    return [r.key, {
      method: named(BT_METHOD, c[19]),
      a: Object.assign(pair(c, 2), { status: text(c[20]) }),
      b: Object.assign(pair(c, 11), { status: text(c[21]) })
    }];
  }));
}

async function readPoe(session) {
  const std = await walkColumns(session, PETH, [3, 6, 7, 10]);
  const rl = new Map((await walkColumns(session, RL_PETH, [5, 6, 9, 13])).map((r) => [r.key, r.cols]));
  const bt = await readPoeBt(session).catch(() => new Map());
  return std.map((r) => {
    const x = rl.get(r.key) || {};
    return {
      bt: bt.get(r.key) || null,
      group: r.index[0], port: r.index[1],
      admin: truth(r.cols[3]),
      detection: named(POE_DETECT, r.cols[6]),
      priority: named(POE_PRIORITY, r.cols[7]),
      // pethPsePortPowerClassifications is class0(1) .. class4(5): the class is one less.
      powerClass: r.cols[10] == null ? null : num(r.cols[10]) - 1,
      powerMw: num(x[5]), limitMw: num(x[6]), operLimitMw: num(x[9]),
      poeType: named(POE_TYPE, x[13])
    };
  });
}

async function readSecurity(session, ifs) {
  return (await getRows(session, SWIF, [8, 9, 37, 38, 39], ifs)).map((r) => ({
    ifIndex: r.index[0],
    locked: r.cols[8] == null ? null : Number(r.cols[8]) === 1,
    operLocked: r.cols[9] == null ? null : Number(r.cols[9]) === 1,
    mode: named(LOCK_MODE, r.cols[37]),
    maxMacs: num(r.cols[38]),
    macCount: num(r.cols[39])
  }));
}

async function readStorm(session, ifs) {
  const keys = [];
  for (const i of ifs) for (const t of [1, 2, 3, 4, 5, 6]) keys.push(i + '.' + t);
  const rows = await getRows(session, STORM, [2, 3, 4], keys);
  const out = new Map();
  for (const r of rows) {
    const [ifIndex, t] = r.index;
    if (!out.has(ifIndex)) out.set(ifIndex, { ifIndex, traffic: {} });
    out.get(ifIndex).traffic[TRAFFIC[t] || String(t)] = { rate: num(r.cols[2]), unit: num(r.cols[3]), action: num(r.cols[4]) };
  }
  return Array.from(out.values());
}

async function readErrdisable(session, interval) {
  const causes = (await walkColumns(session, ERRDIS + '.2.1', [2])).map((r) => ({
    cause: named(CAUSES, r.index[0]), id: r.index[0], recover: truth(r.cols[2])
  }));
  const ports = (await walkColumns(session, ERRDIS + '.3.1', [1, 2, 3])).map((r) => ({
    ifIndex: r.index[0],
    reason: named(CAUSES, r.cols[1]),
    recover: truth(r.cols[2]),
    secondsLeft: num(r.cols[3])
  }));
  return { intervalSec: num(interval), causes, ports };
}

async function readMirror(session) {
  const destinations = (await walkColumns(session, SPAN_DEST, [2, 3, 4, 5, 6])).map((r) => ({
    session: r.index[0],
    ifIndex: num(r.cols[2]),
    reflector: named(REFLECTOR, r.cols[3]),
    portType: named(SPAN_PORT_TYPE, r.cols[4]),
    remoteVlan: num(r.cols[5]),
    rowStatus: num(r.cols[6])
  }));
  const sources = (await walkColumns(session, SPAN_SRC, [4, 5])).map((r) => ({
    session: r.index[0],
    type: named(SRC_TYPE, r.index[1]),
    index: r.index[2],
    direction: named(DIRECTION, r.cols[4]),
    rowStatus: num(r.cols[5])
  }));
  return { destinations, sources };
}

async function readCableTests(session) {
  return (await walkColumns(session, PHY_GET, [2, 3, 4, 6]))
    .filter((r) => PHY_TYPE[r.index[1]])
    .map((r) => ({
      ifIndex: r.index[0],
      test: PHY_TYPE[r.index[1]],
      status: named(PHY_STATUS, r.cols[2]),
      result: num(r.cols[3]),
      units: num(r.cols[4]),
      at: r.cols[6] == null ? '' : text(r.cols[6])
    }));
}

// ---- writes ----------------------------------------------------------------
// Each is encoded from the row the switch made (docs/SWITCH-NOTES.md, "Port
// features"). Nothing here saves the configuration.

const TV = (on) => (on ? 1 : 2);
const ROW = { active: 1, createAndGo: 4, createAndWait: 5, destroy: 6 };


/**
 * PoE on one port. `p` has any of admin (bool), priority ('critical',
 * 'high', 'low') and limitMw (milliwatts, the user's power limit).
 */
async function setPoe(session, group, port, p) {
  const g = Number(group) || 1, n = Number(port);
  if (!Number.isInteger(n) || n < 1) throw new Error('port is required.');
  const idx = g + '.' + n;
  const vbs = [];
  if (p.admin != null) vbs.push(I(PETH + '.3.' + idx, TV(p.admin)));
  if (p.priority != null) {
    const v = Number(Object.keys(POE_PRIORITY).find((k) => POE_PRIORITY[k] === p.priority));
    if (!v) throw new Error('priority must be critical, high or low.');
    vbs.push(I(PETH + '.7.' + idx, v));
  }
  if (p.limitMw != null) {
    const mw = Number(p.limitMw);
    if (!Number.isInteger(mw) || mw < 0 || mw > 100000) throw new Error('The power limit is in milliwatts, 0 to 100000.');
    vbs.push(I(RL_PETH + '.6.' + idx, mw));
  }
  if (!vbs.length) throw new Error('Nothing to change.');
  await setVarbinds(session, vbs);
  return { group: g, port: n, set: p };
}

/**
 * Port security on one port: locked (bool), mode ('disabled' classic lock,
 * 'dynamic' learn up to maxMacs, 'secure-permanent', 'secure-delete-on-reset')
 * and maxMacs.
 */
async function setPortSecurity(session, ifIndex, p) {
  const ifx = checkFront(ifIndex);
  const vbs = [];
  if (p.mode != null) {
    const v = Number(Object.keys(LOCK_MODE).find((k) => LOCK_MODE[k] === p.mode));
    if (!v) throw new Error('mode must be disabled, dynamic, secure-permanent or secure-delete-on-reset.');
    vbs.push(I(SWIF + '.37.' + ifx, v));
  }
  if (p.maxMacs != null) {
    const m = Number(p.maxMacs);
    if (!Number.isInteger(m) || m < 0 || m > 256) throw new Error('The address limit is 0 to 256.');
    vbs.push(I(SWIF + '.38.' + ifx, m));
  }
  if (p.locked != null) vbs.push(I(SWIF + '.8.' + ifx, p.locked ? 1 : 2));
  if (!vbs.length) throw new Error('Nothing to change.');
  await setVarbinds(session, vbs);
  return { ifIndex: ifx, set: p };
}

/**
 * Storm control on one port: the rate for one kind of traffic ('broadcast',
 * 'multicastAll' or 'unknownUnicast'); 0 turns it off. 'all' is the port's
 * ingress rate limit: the CLI's "rate-limit" lands in this row on a C1300
 * (QoS recording, v1.16.0), not in rlQosIfPolicyTable. Only the rate column
 * is written, in kb/s. The unit (.3) and action (.4) stay as the switch has
 * them: on a C1300 on 4.1.9.92 every row reads unit 1, action 1, and the
 * switch's web page shows a rate of 10000 there as "10000 kbits/sec".
 */
async function setStorm(session, ifIndex, traffic, rate) {
  const ifx = checkFront(ifIndex);
  const t = Number(Object.keys(TRAFFIC).find((k) => TRAFFIC[k] === traffic));
  if (!t || [1, 4, 5, 6].indexOf(t) < 0) throw new Error('traffic must be broadcast, multicastAll, unknownUnicast or all.');
  const n = Number(rate);
  if (!Number.isInteger(n) || n < 0 || n > 10000000) throw new Error('The rate must be 0 to 10000000.');
  await setVarbinds(session, [{ oid: STORM + '.2.' + ifx + '.' + t, type: snmp.ObjectType.Gauge, value: n }]);
  return { ifIndex: ifx, traffic, rate: n };
}

async function setErrdisableInterval(session, seconds) {
  const n = Number(seconds);
  if (!Number.isInteger(n) || n < 30 || n > 86400) throw new Error('The recovery interval is 30 to 86400 seconds.');
  await setVarbinds(session, [I(SCALARS.errdisInterval, n)]);
  return { intervalSec: n };
}

async function setErrdisableCause(session, cause, on) {
  const id = Number(Object.keys(CAUSES).find((k) => CAUSES[k] === cause || k === String(cause)));
  if (!id) throw new Error('Unknown errdisable cause.');
  await setVarbinds(session, [I(ERRDIS + '.2.1.2.' + id, TV(on))]);
  return { cause: CAUSES[id], recover: !!on };
}

/** LLDP, CDP or EEE for the whole switch. */
async function setGlobal(session, feature, on) {
  const oid = { lldp: SCALARS.lldp, cdp: SCALARS.cdp, eee: SCALARS.eee }[feature];
  if (!oid) throw new Error('feature must be lldp, cdp or eee.');
  await setVarbinds(session, [I(oid, TV(on))]);
  return { feature, on: !!on };
}

/** LLDP on one port: 'txAndRx', 'txOnly', 'rxOnly' or 'disabled'. */
/** The names of the bits set in a BITS value (bit 0 the MSB), or null when not answered. */
function bitNames(v, names) {
  if (!Buffer.isBuffer(v)) return null;
  return names.filter((n, i) => i < v.length * 8 && (v[i >> 3] & (0x80 >> (i & 7))));
}
/** BITS bytes from names, as long as the list of names needs. */
function bitsOf(list, names) {
  const b = Buffer.alloc(Math.ceil(names.length / 8));
  for (const n of list) {
    const i = names.indexOf(n);
    if (i < 0) throw new Error('Unknown LLDP item: ' + n + '.');
    b[i >> 3] |= 0x80 >> (i & 7);
  }
  return b;
}

/**
 * What LLDP sends on one port: { basic?, dot3?, med? }, each a list of item
 * names (LLDP_TLVS). A set left out is not changed. LLDP-MED items other
 * than capabilities need capabilities on, as the standard says; an item the
 * port does not support (medSupported) is refused before any SET. The
 * read-back decides.
 */
async function setLldpTlvs(session, ifIndex, want) {
  const ifx = checkFront(ifIndex);
  const w = want || {};
  const vbs = [];
  const col = { basic: LLDP_PORTS + '.4.' + ifx, dot3: LLDP_DOT3_PORTS + '.1.' + ifx, med: LLDP_MED_PORTS + '.2.' + ifx };
  for (const k of ['basic', 'dot3', 'med']) {
    if (w[k] == null) continue;
    if (!Array.isArray(w[k])) throw new Error(k + ' must be a list.');
    vbs.push(OCT(col[k], bitsOf(w[k], LLDP_TLVS[k])));
  }
  if (!vbs.length) throw new Error('Name what to send: basic, dot3 or med.');
  if (w.med) {
    if (w.med.length && !w.med.includes('capabilities')) throw new Error('LLDP-MED must send capabilities when it sends anything else.');
    const sup = bitNames(await getBytes(session, LLDP_MED_PORTS + '.1.' + ifx), LLDP_TLVS.med);
    const extra = sup ? w.med.filter((n) => !sup.includes(n)) : [];
    if (extra.length) throw new Error('This port cannot send ' + extra.join(', ') + ' over LLDP-MED.');
  }
  const r = await tryForms(session, [['one PDU', [vbs]], ['one SET each', vbs.map((v) => [v])]], async () => {
    for (const k of ['basic', 'dot3', 'med']) {
      if (w[k] == null) continue;
      const now = bitNames(await getBytes(session, col[k]), LLDP_TLVS[k]);
      if (!now || now.slice().sort().join() !== w[k].slice().sort().join()) return false;
    }
    return true;
  });
  return Object.assign({ ifIndex: ifx }, r);
}

/**
 * A civic address as LLDP-MED sends it (ANSI/TIA-1057 10.2.4.3.2, RFC 4776):
 * LCI length, what (2: the client), the 2-letter country code, then each
 * part as type, length, text. { country, state?, city?, ... } (CIVIC_TYPES).
 */
function civicBytes(addr) {
  const a = addr || {};
  const cc = String(a.country || '').trim().toUpperCase();
  if (!/^[A-Z]{2}$/.test(cc)) throw new Error('The country must be a 2-letter code, such as US or DE.');
  const parts = [Buffer.from([2]), Buffer.from(cc, 'ascii')];
  for (const k of Object.keys(a)) {
    if (k === 'country' || a[k] == null || String(a[k]).trim() === '') continue;
    const t = CIVIC_TYPES[k];
    if (!t) throw new Error('Unknown address part: ' + k + '.');
    const v = Buffer.from(String(a[k]).trim(), 'utf8');
    if (v.length > 255) throw new Error('The ' + k + ' is too long.');
    parts.push(Buffer.from([t, v.length]), v);
  }
  const body = Buffer.concat(parts);
  if (body.length + 1 > 256) throw new Error('The address is too long (256 bytes at most).');
  return Buffer.concat([Buffer.from([body.length]), body]);
}
/** The address back from civicBytes. A value it cannot parse gives null. */
function civicOf(b) {
  if (!Buffer.isBuffer(b) || !b.length) return null;
  let i = b[0] === b.length - 1 ? 1 : 0;   // the LCI length byte, when it is there
  if (b.length - i < 3) return null;
  const out = { country: b.slice(i + 1, i + 3).toString('ascii') };
  i += 3;
  const names = Object.keys(CIVIC_TYPES);
  while (i < b.length) {
    if (i + 2 > b.length || i + 2 + b[i + 1] > b.length) return null;
    const t = b[i], v = b.slice(i + 2, i + 2 + b[i + 1]).toString('utf8');
    const n = names.find((k) => CIVIC_TYPES[k] === t);
    if (n) out[n] = v; else (out.other = out.other || []).push({ type: t, value: v });
    i += 2 + b[i + 1];
  }
  return out;
}
/** Location bytes for one kind from what the panel sends. */
function locationBytes(kind, value) {
  if (kind === 'civic') return civicBytes(value);
  if (kind === 'elin') {
    const d = String(value == null ? '' : value).trim();
    if (!/^[0-9]{10,25}$/.test(d)) throw new Error('An emergency number (ELIN) is 10 to 25 digits.');
    return Buffer.from(d, 'ascii');
  }
  if (kind === 'coordinate') {
    const h = String(value == null ? '' : value).replace(/[\s:.-]/g, '');
    if (!/^[0-9a-fA-F]{32}$/.test(h)) throw new Error('A coordinate location is 16 bytes, written as 32 hex digits.');
    return Buffer.from(h, 'hex');
  }
  throw new Error('The location kind must be civic, elin or coordinate.');
}
function locationOf(kind, b) {
  if (!Buffer.isBuffer(b) || !b.length) return null;
  if (kind === 'civic') return civicOf(b) || { raw: b.toString('hex') };
  if (kind === 'elin') return b.toString('ascii');
  return b.toString('hex');
}

/**
 * The location LLDP-MED sends on one port, for phones that place emergency
 * calls: kind civic ({ country, city, ... }), elin (digits) or coordinate
 * (32 hex digits). A null or empty value clears that kind. The read-back
 * decides; a refused write puts the old value back.
 */
async function setLldpLocation(session, ifIndex, kind, value) {
  const ifx = checkFront(ifIndex);
  const sub = LOCATION_KIND[kind];
  if (!sub) throw new Error('The location kind must be civic, elin or coordinate.');
  const empty = value == null || value === '' || (kind === 'civic' && typeof value === 'object' && !Object.keys(value).some((k) => String(value[k] == null ? '' : value[k]).trim()));
  const want = empty ? Buffer.alloc(0) : locationBytes(kind, value);
  const oid = LLDP_MED_LOCATION + '.2.' + ifx + '.' + sub;
  const old = await getBytes(session, oid);
  const r = await tryForms(session, [['one SET', [[OCT(oid, want)]]]], async () => {
    const now = await getBytes(session, oid);
    return want.length ? !!now && now.equals(want) : !now || !now.length;
  }, old ? [OCT(oid, old)] : null);
  return Object.assign({ ifIndex: ifx, kind, location: locationOf(kind, want) }, r);
}

async function setLldpPort(session, ifIndex, admin) {
  const ifx = checkFront(ifIndex);
  const v = Number(Object.keys(LLDP_ADMIN).find((k) => LLDP_ADMIN[k] === admin));
  if (!v) throw new Error('LLDP must be txAndRx, txOnly, rxOnly or disabled.');
  await setVarbinds(session, [I(LLDP_PORTS + '.2.' + ifx, v)]);
  return { ifIndex: ifx, lldp: admin };
}

async function setCdpPort(session, ifIndex, on) {
  const ifx = checkFront(ifIndex);
  await setVarbinds(session, [I(CDP_IF + '.2.' + ifx, TV(on))]);
  return { ifIndex: ifx, cdp: !!on };
}

async function setEeePort(session, ifIndex, on) {
  const ifx = checkFront(ifIndex);
  await setVarbinds(session, [I(EEE_PORTS + '.1.' + ifx, TV(on))]);
  return { ifIndex: ifx, eee: !!on };
}

// ---- loopback detection and jumbo frames ----

/**
 * Loopback detection for the whole switch: `p` has on (bool) and/or
 * intervalSec (5 to 60). Each value is read back.
 */
async function setLoopback(session, p) {
  const vbs = [];
  if (p.intervalSec != null) {
    const n = Number(p.intervalSec);
    if (!Number.isInteger(n) || n < 5 || n > 60) throw new Error('The loopback check interval is 5 to 60 seconds.');
    vbs.push(I(SCALARS.lbdInterval, n));
  }
  if (p.on != null) vbs.push(I(SCALARS.lbd, TV(p.on)));
  if (!vbs.length) throw new Error('Nothing to change.');
  await setVarbinds(session, vbs);
  const back = await getScalars(session, { lbd: SCALARS.lbd, lbdInterval: SCALARS.lbdInterval });
  if (p.on != null && truth(back.lbd) !== !!p.on) throw new Error('The switch took the change but loopback detection reads ' + (truth(back.lbd) ? 'on' : 'off') + '.');
  if (p.intervalSec != null && num(back.lbdInterval) !== Number(p.intervalSec)) throw new Error('The switch took the change but the interval reads ' + num(back.lbdInterval) + ' s.');
  return { on: truth(back.lbd), intervalSec: num(back.lbdInterval) };
}

/** Loopback detection on one port (rlLbdPortAdminStatus: enabled 1, disabled 2). */
async function setLoopbackPort(session, ifIndex, on) {
  const ifx = checkFront(ifIndex);
  await setVarbinds(session, [I(LBD_PORTS + '.1.' + ifx, on ? 1 : 2)]);
  return { ifIndex: ifx, on: !!on };
}

/**
 * Jumbo frames after the next restart (rlJumboFramesStatusAfterReset:
 * enable 1, disable 2). Nothing changes until the switch restarts, and this
 * never restarts it.
 */
async function setJumbo(session, on) {
  await setVarbinds(session, [I(SCALARS.jumboAfterRestart, on ? 1 : 2)]);
  const back = await getScalars(session, { now: SCALARS.jumboNow, after: SCALARS.jumboAfterRestart });
  return { afterRestart: Number(back.after) === 1, now: back.now == null ? null : Number(back.now) === 1, restartNeeded: Number(back.after) !== Number(back.now) };
}

// ---- protected ports, UDLD and Green Ethernet ----

/**
 * A protected port (rlProtectedPortType: not-protected 1, protected 2)
 * forwards nothing to other protected ports, only to the ones that are not.
 */
async function setProtectedPort(session, ifIndex, on) {
  const ifx = checkFront(ifIndex);
  await setVarbinds(session, [I(PROTECTED + '.1.' + ifx, on ? 2 : 1)]);
  const [vb] = await getChunk(session, [PROTECTED + '.1.' + ifx]);
  const back = vb && !snmp.isVarbindError(vb) ? Number(vb.value) === 2 : null;
  if (back !== !!on) throw new Error('The switch took the change but the port reads ' + (back ? 'protected' : 'not protected') + '.');
  return { ifIndex: ifx, protected: back };
}

const UDLD_TIMES = [7, 15, 30, 60];
/**
 * UDLD for the whole switch: `p` has mode ('normal', 'aggressive',
 * 'disabled') and/or messageTimeSec (one of UDLD_TIMES). Both are read back.
 */
async function setUdld(session, p) {
  const vbs = [];
  if (p.mode != null) {
    const v = Number(Object.keys(UDLD_GLOBAL).find((k) => UDLD_GLOBAL[k] === p.mode));
    if (!v) throw new Error('UDLD must be normal, aggressive or disabled.');
    vbs.push(I(SCALARS.udldMode, v));
  }
  if (p.messageTimeSec != null) {
    const n = Number(p.messageTimeSec);
    if (UDLD_TIMES.indexOf(n) < 0) throw new Error('The UDLD message time must be one of ' + UDLD_TIMES.join(', ') + ' seconds.');
    vbs.push(I(SCALARS.udldMessageTime, n));
  }
  if (!vbs.length) throw new Error('Nothing to change.');
  await setVarbinds(session, vbs);
  const back = await getScalars(session, { mode: SCALARS.udldMode, time: SCALARS.udldMessageTime });
  const mode = named(UDLD_GLOBAL, back.mode);
  if (p.mode != null && mode !== p.mode) throw new Error('The switch took the change but UDLD reads ' + mode + '.');
  if (p.messageTimeSec != null && num(back.time) !== Number(p.messageTimeSec)) throw new Error('The switch took the change but the message time reads ' + num(back.time) + ' s.');
  return { mode, messageTimeSec: num(back.time) };
}

/** UDLD on one port: 'normal', 'aggressive', 'disabled' or 'default' (the switch-wide mode). */
async function setUdldPort(session, ifIndex, mode) {
  const ifx = checkFront(ifIndex);
  const v = Number(Object.keys(UDLD_PORT).find((k) => UDLD_PORT[k] === mode));
  if (!v) throw new Error('A port\u2019s UDLD must be normal, aggressive, disabled or default.');
  await setVarbinds(session, [I(UDLD_PORTS + '.2.' + ifx, v)]);
  const [vb] = await getChunk(session, [UDLD_PORTS + '.2.' + ifx]);
  const back = vb && !snmp.isVarbindError(vb) ? named(UDLD_PORT, vb.value) : null;
  if (back !== mode) throw new Error('The switch took the change but the port\u2019s UDLD reads ' + back + '.');
  return { ifIndex: ifx, udld: back };
}

/** Green Ethernet for the whole switch: energyDetect and/or shortReach (bool), read back. */
async function setGreen(session, p) {
  const vbs = [];
  if (p.energyDetect != null) vbs.push(I(SCALARS.greenEnergyDetect, TV(p.energyDetect)));
  if (p.shortReach != null) vbs.push(I(SCALARS.greenShortReach, TV(p.shortReach)));
  if (!vbs.length) throw new Error('Nothing to change.');
  await setVarbinds(session, vbs);
  const back = await getScalars(session, { ed: SCALARS.greenEnergyDetect, sr: SCALARS.greenShortReach });
  if (p.energyDetect != null && truth(back.ed) !== !!p.energyDetect) throw new Error('The switch took the change but energy detect reads ' + (truth(back.ed) ? 'on' : 'off') + '.');
  if (p.shortReach != null && truth(back.sr) !== !!p.shortReach) throw new Error('The switch took the change but short reach reads ' + (truth(back.sr) ? 'on' : 'off') + '.');
  return { energyDetect: truth(back.ed), shortReach: truth(back.sr) };
}

/** One kind of Green Ethernet saving on one port ('energyDetect' or 'shortReach'), read back. */
async function setGreenPort(session, ifIndex, kind, on) {
  const ifx = checkFront(ifIndex);
  const k = Number(Object.keys(GREEN_KIND).find((x) => GREEN_KIND[x] === kind));
  if (!k) throw new Error('The kind must be energyDetect or shortReach.');
  const oid = GREEN_PORTS + '.2.' + ifx + '.' + k;
  try {
    await setVarbinds(session, [I(oid, TV(on))]);
  } catch (e) {
    // The lab switch refused short reach on a port that was shut down, even
    // with short reach on switch-wide (SWITCH-NOTES); the cause is unknown.
    if (k === 2 && on) throw new Error('The switch refused short reach on this port (' + e.message + '). The cause is unknown; the lab switch refused it on a port that was shut down.');
    throw e;
  }
  const [vb] = await getChunk(session, [oid]);
  const back = vb && !snmp.isVarbindError(vb) ? truth(vb.value) : null;
  if (back !== !!on) throw new Error('The switch took the change but the port reads ' + (back ? 'on' : 'off') + '.');
  return { ifIndex: ifx, kind, on: back };
}

// ---- port mirroring ----

const MAX_SESSIONS = 4;

/**
 * A local mirroring session: copy `sources` ([{ ifIndex, direction: 'rx' |
 * 'tx' | 'both' }]) to the `dest` port. The destination row is made as the
 * switch makes it (span, monitor-only), then each source. If a source is
 * refused, the rows made so far are removed again.
 */
async function addMirror(session, sessionId, dest, sources) {
  const id = Number(sessionId);
  if (!Number.isInteger(id) || id < 1 || id > MAX_SESSIONS) throw new Error('The session is 1 to ' + MAX_SESSIONS + '.');
  const d = checkFront(dest);
  if (!Array.isArray(sources) || !sources.length) throw new Error('Choose at least one port to copy.');
  const src = sources.map((x) => {
    const ifx = checkFront(x.ifIndex);
    if (ifx === d) throw new Error('A port cannot be copied to itself.');
    const dir = Number(Object.keys(DIRECTION).find((k) => DIRECTION[k] === (x.direction || 'both')));
    if (!dir) throw new Error('direction must be rx, tx or both.');
    return { ifx, dir };
  });
  const now = await readMirror(session);
  if (now.destinations.some((x) => x.session === id)) throw new Error('Session ' + id + ' is in use.');
  if (now.destinations.some((x) => x.ifIndex === d)) throw new Error('That port is already a mirroring destination.');
  // The destination as the switch makes it: span(1), monitor-only(1),
  // RSPAN VLAN 1. The forms are tried in turn, and every one tried is kept
  // in the error (MODULE-STANDARD rule 6).
  const at = (c) => SPAN_DEST + '.' + c + '.' + id;
  const cols = [I(at(2), d), I(at(3), 1), I(at(4), 1)];
  const forms = [
    ['createAndGo with ifIndex, reflector, port type', [[I(at(6), ROW.createAndGo)].concat(cols)]],
    ['createAndGo with every column, as the switch-made row', [[I(at(6), ROW.createAndGo)].concat(cols, [I(at(5), 1)])]],
    ['createAndGo with the ifIndex alone', [[I(at(6), ROW.createAndGo), I(at(2), d)]]],
    ['createAndWait, columns, then active', [[I(at(6), ROW.createAndWait)], cols, [I(at(6), ROW.active)]]],
    ['the ifIndex alone, with no row status', [[I(at(2), d)]]]
  ];
  const tried = [];
  let ok = false;
  let via = '';
  for (const [name, steps] of forms) {
    try {
      for (const step of steps) await setVarbinds(session, step);
      const back = (await readMirror(session)).destinations.find((x) => x.session === id);
      if (!back || back.ifIndex !== d) throw new Error('the row does not read back');
      ok = true;
      via = name;
      break;
    } catch (e) {
      tried.push(name + ': ' + e.message);
      await setVarbinds(session, [I(at(6), ROW.destroy)]).catch(() => {});
    }
  }
  if (!ok) throw new Error('The switch refused every form of the destination (' + tried.join('; ') + ').');
  const made = [];
  try {
    for (const x of src) {
      const idx = id + '.1.' + x.ifx;
      await setVarbinds(session, [I(SPAN_SRC + '.5.' + idx, ROW.createAndGo), I(SPAN_SRC + '.4.' + idx, x.dir)]);
      made.push(idx);
    }
  } catch (e) {
    for (const idx of made) await setVarbinds(session, [I(SPAN_SRC + '.5.' + idx, ROW.destroy)]).catch(() => {});
    await setVarbinds(session, [I(SPAN_DEST + '.6.' + id, ROW.destroy)]).catch(() => {});
    throw new Error('The switch refused a mirrored port, so the session was removed again (' + e.message + ').');
  }
  return { session: id, dest: d, via, refused: tried, sources: src.map((x) => ({ ifIndex: x.ifx, direction: DIRECTION[x.dir] })) };
}

/** Add one port to an existing session's sources. */
async function addMirrorSource(session, sessionId, ifIndex, direction) {
  const id = Number(sessionId), ifx = checkFront(ifIndex);
  const dir = Number(Object.keys(DIRECTION).find((k) => DIRECTION[k] === (direction || 'both')));
  if (!dir) throw new Error('direction must be rx, tx or both.');
  const now = await readMirror(session);
  const dst = now.destinations.find((x) => x.session === id);
  if (!dst) throw new Error('There is no mirroring session ' + id + '.');
  if (dst.ifIndex === ifx) throw new Error('A port cannot be copied to itself.');
  if (now.sources.some((x) => x.session === id && x.type === 'port' && x.index === ifx)) throw new Error('That port is already in the session.');
  const idx = id + '.1.' + ifx;
  await setVarbinds(session, [I(SPAN_SRC + '.5.' + idx, ROW.createAndGo), I(SPAN_SRC + '.4.' + idx, dir)]);
  return { session: id, ifIndex: ifx, direction: DIRECTION[dir] };
}

/** Take one port out of a session's sources. */
async function removeMirrorSource(session, sessionId, ifIndex) {
  const id = Number(sessionId), ifx = checkFront(ifIndex);
  const now = await readMirror(session);
  if (!now.sources.some((x) => x.session === id && x.type === 'port' && x.index === ifx)) throw new Error('That port is not in session ' + id + '.');
  if (now.sources.filter((x) => x.session === id).length === 1) throw new Error('It is the only port in the session; remove the session instead.');
  await setVarbinds(session, [I(SPAN_SRC + '.5.' + id + '.1.' + ifx, ROW.destroy)]);
  return { session: id, removed: ifx };
}

/** Remove a mirroring session: its sources first, then its destination. */
async function removeMirror(session, sessionId) {
  const id = Number(sessionId);
  const now = await readMirror(session);
  if (!now.destinations.some((x) => x.session === id) && !now.sources.some((x) => x.session === id)) {
    throw new Error('There is no mirroring session ' + id + '.');
  }
  for (const x of now.sources.filter((y) => y.session === id)) {
    const t = Number(Object.keys(SRC_TYPE).find((k) => SRC_TYPE[k] === x.type)) || 1;
    await setVarbinds(session, [I(SPAN_SRC + '.5.' + id + '.' + t + '.' + x.index, ROW.destroy)]);
  }
  if (now.destinations.some((x) => x.session === id)) await setVarbinds(session, [I(SPAN_DEST + '.6.' + id, ROW.destroy)]);
  return { removed: id };
}

// ---- cable test ----

/**
 * Start a cable test on one port and wait for its results. 'length' (VCT
 * length, rlPhyTestTableCableLength) runs on a port whose link is up at
 * 1 Gb/s and keeps the link; 'full' (rlPhyTestTableCableStatus, TDR)
 * takes the link down for a few seconds while it measures each pair.
 */
async function cableTest(session, ifIndex, kind, opts) {
  const ifx = checkFront(ifIndex);
  const type = { full: 2, length: 4 }[kind || 'full'];
  if (!type) throw new Error('The test is full or length.');
  const waitMs = (opts && opts.waitMs) || 20000;
  const stepMs = (opts && opts.stepMs) || 1000;
  // Results from an earlier test stay in the table, so a result counts only
  // once its time stamp has changed.
  const stamp = (rs) => rs.map((r) => r.test + '@' + r.at).join('|');
  const before = stamp((await readCableTests(session)).filter((r) => r.ifIndex === ifx));
  await setVarbinds(session, [I(PHY_SET + '.' + ifx, type)]);
  const until = Date.now() + waitMs;
  let results = [];
  let fresh = false;
  for (;;) {
    await new Promise((r) => setTimeout(r, stepMs));
    results = (await readCableTests(session)).filter((r) => r.ifIndex === ifx);
    fresh = results.length > 0 && stamp(results) !== before && !results.some((r) => r.status === 'inProgress');
    if (fresh || Date.now() > until) break;
  }
  if (!fresh) throw new Error('The switch took the test but gave no new results within ' + Math.round(waitMs / 1000) + ' s.');
  return { ifIndex: ifx, kind: kind || 'full', results };
}

// ---- one port's error detail and queues (the popout's Counters tab) ----

// EtherLike-MIB dot3StatsTable 1.3.6.1.2.1.10.7.2.1 (ifIndex). On .253
// (C1300-24MGP-4X, 2 Dec 2026) these answer as Counter64 and the table
// has a row for every ifIndex slot; AlignmentErrors (.2) gives no answer.
const DOT3 = '1.3.6.1.2.1.10.7.2.1';
const DOT3_COLS = {
  2: 'alignment', 3: 'fcs', 4: 'singleCollision', 5: 'multipleCollision', 7: 'deferred',
  8: 'lateCollision', 9: 'excessiveCollision', 10: 'macTransmit', 11: 'carrierSense',
  13: 'tooLong', 16: 'macReceive', 18: 'symbol'
};
// rlInterfaceQueueStatisticsTable V.233.2.1 (ifIndex, queue 1..8, drop
// precedence: green 1): .4 TxPackets, .5 TxBytes, .6 DroppedPackets,
// .7 DroppedBytes, all Counter64. On .253 every port has queues 1 to 8,
// each with drop precedence 1 only.
const QUEUE_STATS = V + '.233.2.1';

/** A counter the switch may send as Counter32 (a number) or Counter64 (bytes), as a Number. */
function counterValue(v) {
  if (v == null) return null;
  if (Buffer.isBuffer(v)) return Number(bufferToBigInt(v));
  return Number(v);
}

/**
 * One port's error counters and its egress queues, read live: one GET of
 * the error columns, and one GET per eight queues. Resolves
 * { ifIndex, errors: { name: count }, queues: [{ queue, txPackets,
 * txBytes, droppedPackets, droppedBytes }] }; a part the switch does not
 * answer is empty.
 */
async function readPortErrors(session, ifIndex) {
  const ifx = checkIfIndex(ifIndex);
  const errors = {};
  const vbs = await getChunk(session, Object.keys(DOT3_COLS).map((c) => DOT3 + '.' + c + '.' + ifx)).catch(() => []);
  for (const vb of vbs) {
    if (!vb || snmp.isVarbindError(vb) || vb.value == null) continue;
    const c = Number(vb.oid.slice(DOT3.length + 1).split('.')[0]);
    errors[DOT3_COLS[c]] = counterValue(vb.value);
  }
  const keys = [1, 2, 3, 4, 5, 6, 7, 8].map((q) => ifx + '.' + q + '.1');
  const queues = (await getRows(session, QUEUE_STATS, [4, 5, 6, 7], keys).catch(() => [])).map((r) => ({
    queue: r.index[1],
    txPackets: counterValue(r.cols[4]), txBytes: counterValue(r.cols[5]),
    droppedPackets: counterValue(r.cols[6]), droppedBytes: counterValue(r.cols[7])
  }));
  return { ifIndex: ifx, errors, queues };
}

/**
 * Green Ethernet: the two switch-wide kinds of saving, the power figures,
 * and each port's two kinds as { ifIndex, energyDetect, shortReach }, each
 * { admin, oper, reason } (the reason a kind is not running), plus the
 * cable length short reach measured.
 */
function greenOf(s, rows) {
  const ports = new Map();
  for (const r of rows) {
    const [ifIndex, k] = r.index;
    const kind = GREEN_KIND[k];
    if (!kind) continue;
    if (!ports.has(ifIndex)) ports.set(ifIndex, { ifIndex, energyDetect: null, shortReach: null, cable: null });
    const p = ports.get(ifIndex);
    p[kind] = { admin: truth(r.cols[2]), oper: truth(r.cols[3]), reason: Number(r.cols[3]) === 1 ? null : named(GREEN_REASON, r.cols[4]) };
    if (kind === 'shortReach' && r.cols[5] != null) p.cable = CABLE_LENGTH[Number(r.cols[5])] || null;
  }
  return {
    energyDetect: truth(s.greenEnergyDetect),
    shortReach: truth(s.greenShortReach),
    powerNowMw: num(s.greenPowerNowMw),
    powerWithoutMw: num(s.greenPowerWithoutMw),
    savedWh: num(s.greenSavedWh),
    ports: Array.from(ports.values())
  };
}

/**
 * Everything the port popout's feature tabs and the Port mirroring panel
 * show. A part the switch does not answer is null or empty, never an error
 * for the whole read.
 */
async function readPorts(session) {
  const s = await getScalars(session, SCALARS).catch(() => ({}));
  const safe = (p, empty) => p.catch(() => empty);
  const ifs = await safe(presentPorts(session), []);
  const poe = await safe(readPoe(session), []);
  const security = await safe(readSecurity(session, ifs), []);
  const storm = await safe(readStorm(session, ifs), []);
  const errdisable = await safe(readErrdisable(session, s.errdisInterval), { intervalSec: num(s.errdisInterval), causes: [], ports: [] });
  const lldpPorts = await safe(getRows(session, LLDP_PORTS, [2, 4], ifs), []);
  const front0 = ifs.filter((i) => i < 1000);
  const dot3Tlvs = new Map((await safe(getRows(session, LLDP_DOT3_PORTS, [1], front0), [])).map((r) => [r.index[0], r.cols[1]]));
  const medTlvs = new Map((await safe(getRows(session, LLDP_MED_PORTS, [1, 2], front0), [])).map((r) => [r.index[0], r.cols]));
  const locations = new Map();
  // Raw bytes: a civic address is binary, which the described walk would turn to text.
  const { boundedWalkPromise } = require('./collection');
  const locBase = LLDP_MED_LOCATION + '.2';
  for (const vb of await safe(boundedWalkPromise(session, locBase, 'getbulk', { maxRows: 600, raw: true }), [])) {
    const [port, sub] = String(vb.oid).slice(locBase.length + 1).split('.').map(Number);
    const kind = Object.keys(LOCATION_KIND).find((k) => LOCATION_KIND[k] === sub);
    const v = kind && locationOf(kind, vb.value);
    if (v == null) continue;
    if (!locations.has(port)) locations.set(port, {});
    locations.get(port)[kind] = v;
  }
  const cdpPorts = await safe(getRows(session, CDP_IF, [2], ifs), []);
  const eeePorts = await safe(getRows(session, EEE_PORTS, [1, 3, 4], ifs), []);
  const mirror = await safe(readMirror(session), { destinations: [], sources: [] });
  const cableTests = await safe(readCableTests(session), []);
  const lbdPorts = await safe(getRows(session, LBD_PORTS, [1, 2], ifs), []);
  const front = ifs.filter((i) => i < 1000);
  const protectedPorts = await safe(getRows(session, PROTECTED, [1], front), []);
  const udldPorts = await safe(getRows(session, UDLD_PORTS, [2, 3, 5, 6], front), []);
  const greenPorts = await safe(walkColumns(session, GREEN_PORTS, [2, 3, 4, 5]), []);
  const enable12 = (v) => (v == null ? null : Number(v) === 1);
  return {
    ports: ifs, poe, security, storm, errdisable,
    lldp: { enabled: truth(s.lldp), ports: lldpPorts.map((r) => {
      const p = r.index[0];
      const med = medTlvs.get(p) || {};
      return {
        port: p, admin: named(LLDP_ADMIN, r.cols[2]),
        sends: {
          basic: bitNames(r.cols[4], LLDP_TLVS.basic),
          dot3: bitNames(dot3Tlvs.get(p), LLDP_TLVS.dot3),
          med: bitNames(med[2], LLDP_TLVS.med),
          medSupported: bitNames(med[1], LLDP_TLVS.med)
        },
        location: Object.assign({ civic: null, elin: null, coordinate: null }, locations.get(p))
      };
    }) },
    cdp: { enabled: truth(s.cdp), ports: cdpPorts.map((r) => ({ ifIndex: r.index[0], on: truth(r.cols[2]) })) },
    eee: {
      enabled: truth(s.eee),
      ports: eeePorts.map((r) => ({ ifIndex: r.index[0], admin: truth(r.cols[1]), remote: truth(r.cols[3]), oper: truth(r.cols[4]) }))
    },
    mirror, cableTests,
    loopback: {
      enabled: truth(s.lbd),
      intervalSec: num(s.lbdInterval),
      mode: named(LBD_MODE, s.lbdMode),
      ports: lbdPorts.map((r) => ({ ifIndex: r.index[0], on: enable12(r.cols[1]), state: named(LBD_OPER, r.cols[2]) }))
    },
    jumbo: { now: enable12(s.jumboNow), afterRestart: enable12(s.jumboAfterRestart) },
    protected: protectedPorts.map((r) => ({ ifIndex: r.index[0], on: Number(r.cols[1]) === 2 })),
    udld: {
      mode: named(UDLD_GLOBAL, s.udldMode),
      messageTimeSec: num(s.udldMessageTime),
      ports: udldPorts.map((r) => ({ ifIndex: r.index[0], admin: named(UDLD_PORT, r.cols[2]), oper: named(UDLD_PORT, r.cols[3]),
        state: named(UDLD_STATE, r.cols[5]), neighbours: num(r.cols[6]) }))
    },
    green: greenOf(s, greenPorts)
  };
}

module.exports = {
  setLoopback, setLoopbackPort, setJumbo, setProtectedPort, setUdld, setUdldPort, setGreen, setGreenPort,
  PROTECTED, UDLD_PORTS, GREEN_PORTS, UDLD_TIMES,
  readPorts, readPortErrors, presentPorts, presentTypes, setPoe, setPortSecurity, setStorm, setErrdisableInterval, setErrdisableCause, setGlobal,
  setLldpPort, setLldpTlvs, setLldpLocation, civicBytes, civicOf, LLDP_MED_LOCATION, CIVIC_TYPES, bitNames, bitsOf, LLDP_TLVS, LLDP_DOT3_PORTS, LLDP_MED_PORTS, setCdpPort, setEeePort, addMirror, removeMirror, addMirrorSource, removeMirrorSource, cableTest, walkColumns, getRows, counterValue, SCALARS, PRESENT_TYPE, TRAFFIC,
  PETH, RL_PETH, BT_PORTS, DOT3, QUEUE_STATS, SWIF, STORM, ERRDIS, LLDP_PORTS, CDP_IF, EEE_PORTS, SPAN_DEST, SPAN_SRC, PHY_GET, LBD, LBD_PORTS, JUMBO,
  CAUSES, LOCK_MODE, LLDP_ADMIN, POE_PRIORITY,
  readPortSecurity: readSecurity   // port security alone, for a lock trap (module-collection.js)
};
