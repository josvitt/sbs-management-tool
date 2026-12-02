'use strict';

/**
 * Traffic monitoring over SNMP: RMON (alarms, the events they raise, the
 * event log, and per-port history) and sFlow (receivers, and each port's
 * packet and counter sampling).
 *
 * Objects:
 *   RMON (rfc1757, 1.3.6.1.2.1.16); every row has an EntryStatus (valid 1,
 *   createRequest 2, underCreation 3, invalid 4) and an OwnerString:
 *     historyControlTable .2.1.1 (index): .2 DataSource (an ifIndex OID),
 *       .3 BucketsRequested, .4 BucketsGranted, .5 Interval (s), .6 Owner,
 *       .7 Status
 *     etherHistoryTable .2.2.1 (control index, sample index): .3 IntervalStart,
 *       .4 DropEvents, .5 Octets, .6 Pkts, .7 BroadcastPkts, .8 MulticastPkts,
 *       .9 CRCAlignErrors, .10 Undersize, .11 Oversize, .12 Fragments,
 *       .13 Jabbers, .14 Collisions, .15 Utilization (hundredths of a percent)
 *     alarmTable .3.1.1 (index): .2 Interval (s), .3 Variable (OID),
 *       .4 SampleType (absolute 1, delta 2), .5 Value, .6 StartupAlarm
 *       (rising 1, falling 2, risingOrFalling 3), .7 RisingThreshold,
 *       .8 FallingThreshold, .9 RisingEventIndex, .10 FallingEventIndex,
 *       .11 Owner, .12 Status
 *     eventTable .9.1.1 (index): .2 Description, .3 Type (none 1, log 2,
 *       snmp-trap 3, log-and-trap 4), .4 Community, .5 LastTimeSent,
 *       .6 Owner, .7 Status
 *     logTable .9.2.1 (event index, log index): .3 Time, .4 Description
 *   sFlow (rfc3176, 1.3.6.1.4.1.14706.1.1):
 *     .1 Version, .2 AgentAddressType, .3 AgentAddress
 *     sFlowRcvrTable .4.1 (index): .2 Owner (empty = free), .3 Timeout,
 *       .4 MaximumDatagramSize, .5 AddressType, .6 Address, .7 Port,
 *       .8 DatagramVersion
 *     sFlowFsTable .5.1 (data source OID, instance): .3 Receiver,
 *       .4 PacketSamplingRate (1 in N; 0 off), .5 MaximumHeaderSize
 *     sFlowCpTable .6.1 (data source OID, instance): .3 Receiver,
 *       .4 Interval (s; 0 off)
 *   rlsFlowStatisticsTable V.147.1.1: .1 DataSource, .2 SampledPackets,
 *     .3 DatagramSent
 */

const mib = require('./mibdb');
const { getScalars, walkSubtree, num, text } = require('./switch-read');
const { walkColumns, getRows } = require('./switch-ports');
const { setVarbinds, tryForms, getInt, getBytes, I, OCT, OT } = require('./snmp-write');

const RMON = '1.3.6.1.2.1.16';
const HC = RMON + '.2.1.1';
const HIST = RMON + '.2.2.1';
const ALARM = RMON + '.3.1.1';
const EVENT = RMON + '.9.1.1';
const LOG = RMON + '.9.2.1';
const SF = '1.3.6.1.4.1.14706.1.1';
const RCVR = SF + '.4.1';
const FS = SF + '.5.1';
const CP = SF + '.6.1';
const V = '1.3.6.1.4.1.9.6.1.101';
const SF_STATS = V + '.147.1.1';
const IF_INDEX_OID = '1.3.6.1.2.1.2.2.1.1';

const SCALARS = {
  sflowVersion: SF + '.1.0',
  sflowAgentType: SF + '.2.0',
  sflowAgent: SF + '.3.0'
};

const ENTRY_STATUS = { 1: 'valid', 2: 'createRequest', 3: 'underCreation', 4: 'invalid' };
const EVENT_TYPE = { 1: 'none', 2: 'log', 3: 'trap', 4: 'logAndTrap' };
const SAMPLE_TYPE = { 1: 'absolute', 2: 'delta' };
const STARTUP = { 1: 'rising', 2: 'falling', 3: 'risingOrFalling' };

const named = (map, v) => (v == null ? null : (map[Number(v)] || String(v)));
const oidText = (v) => (v == null ? null : String(v));

/** The ifIndex an "ifIndex OID" data source names (1.3.6.1.2.1.2.2.1.1.<ifIndex>), else null. */
function ifIndexOfSource(oid) {
  const s = oidText(oid);
  if (!s || s.indexOf(IF_INDEX_OID + '.') !== 0) return null;
  const n = Number(s.slice(IF_INDEX_OID.length + 1));
  return Number.isInteger(n) ? n : null;
}

/**
 * An sFlow sampler's index: the data source OID (as a length, then its
 * arcs, the way SNMP encodes an OBJECT IDENTIFIER index), then the
 * instance. Resolves { source, ifIndex, instance }.
 */
function samplerIndex(index) {
  const a = index.map(Number);
  let source, instance;
  if (a.length > 2 && a[0] === a.length - 2) { source = a.slice(1, a.length - 1).join('.'); instance = a[a.length - 1]; }
  else { source = a.slice(0, a.length - 1).join('.'); instance = a[a.length - 1]; }
  return { source, ifIndex: ifIndexOfSource(source), instance };
}
/** The index of a port's sampler: <length>.<1.3.6.1.2.1.2.2.1.1.ifIndex>.<instance>. */
function samplerKey(ifIndex, instance) {
  const src = IF_INDEX_OID + '.' + Number(ifIndex);
  return src.split('.').length + '.' + src + '.' + (instance || 1);
}

/** An InetAddress as text (IPv4, IPv6 or a DNS name). */
function inetText(type, v) {
  if (!Buffer.isBuffer(v) || !v.length) return '';
  const t = Number(type);
  if (t === 1 && v.length === 4) return Array.from(v).join('.');
  if (t === 2 && v.length === 16) {
    const parts = [];
    for (let i = 0; i < 16; i += 2) parts.push(v.readUInt16BE(i).toString(16));
    return parts.join(':').replace(/(^|:)0(:0)+(:|$)/, '::');
  }
  return v.toString('latin1');
}

/** What an alarm watches, in MIB words: { name, instance } ("ifInOctets", "4"). */
function variableWords(oid) {
  const s = oidText(oid);
  if (!s) return { name: '', instance: '' };
  const at = mib.entryForOid(s);
  if (!at) return { name: s, instance: '' };
  return { name: at.entry.name, instance: at.index || '' };
}

async function readRmon(session) {
  const events = (await walkColumns(session, EVENT, [2, 3, 4, 5, 6, 7])).map((r) => ({
    index: r.index[0],
    description: text(r.cols[2]),
    type: named(EVENT_TYPE, r.cols[3]),
    community: text(r.cols[4]),
    lastSent: num(r.cols[5]),
    owner: text(r.cols[6]),
    status: named(ENTRY_STATUS, r.cols[7])
  }));
  const alarms = (await walkColumns(session, ALARM, [2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12])).map((r) => {
    const w = variableWords(r.cols[3]);
    return {
      index: r.index[0],
      intervalSec: num(r.cols[2]),
      variable: oidText(r.cols[3]),
      variableName: w.name,
      variableInstance: w.instance,
      sampleType: named(SAMPLE_TYPE, r.cols[4]),
      value: num(r.cols[5]),
      startup: named(STARTUP, r.cols[6]),
      rising: num(r.cols[7]),
      falling: num(r.cols[8]),
      risingEvent: num(r.cols[9]),
      fallingEvent: num(r.cols[10]),
      owner: text(r.cols[11]),
      status: named(ENTRY_STATUS, r.cols[12])
    };
  });
  const history = (await walkColumns(session, HC, [2, 3, 4, 5, 6, 7])).map((r) => ({
    index: r.index[0],
    source: oidText(r.cols[2]),
    ifIndex: ifIndexOfSource(r.cols[2]),
    bucketsRequested: num(r.cols[3]),
    bucketsGranted: num(r.cols[4]),
    intervalSec: num(r.cols[5]),
    owner: text(r.cols[6]),
    status: named(ENTRY_STATUS, r.cols[7])
  }));
  const log = (await walkColumns(session, LOG, [3, 4])).map((r) => ({
    event: r.index[0], index: r.index[1], time: num(r.cols[3]), description: text(r.cols[4])
  }));
  return { events, alarms, history, log };
}

async function readSflow(session) {
  const s = await getScalars(session, SCALARS).catch(() => ({}));
  const rows = await walkColumns(session, RCVR, [2, 3, 4, 5, 7, 8]);
  // A walk gives an octet string as text (hex when it is not printable), so
  // the address bytes are read exactly with a GET of the few rows.
  const addr = new Map((await getRows(session, RCVR, [6], rows.map((r) => r.key)).catch(() => [])).map((r) => [r.key, r.cols[6]]));
  const receivers = rows.map((r) => ({
    index: r.index[0],
    owner: text(r.cols[2]),
    timeout: num(r.cols[3]),
    maxDatagram: num(r.cols[4]),
    address: inetText(r.cols[5], addr.get(r.key)),
    port: num(r.cols[7]),
    version: num(r.cols[8])
  }));
  const samplers = (await walkColumns(session, FS, [3, 4, 5])).map((r) => Object.assign(samplerIndex(r.index), {
    key: r.key, receiver: num(r.cols[3]), rate: num(r.cols[4]), headerSize: num(r.cols[5])
  }));
  const pollers = (await walkColumns(session, CP, [3, 4])).map((r) => Object.assign(samplerIndex(r.index), {
    key: r.key, receiver: num(r.cols[3]), intervalSec: num(r.cols[4])
  }));
  const stats = (await walkColumns(session, SF_STATS, [1, 2, 3]).catch(() => [])).map((r) => ({
    ifIndex: ifIndexOfSource(r.cols[1]), samples: num(r.cols[2]), datagrams: num(r.cols[3])
  })).filter((x) => x.ifIndex != null);
  const v = s.sflowVersion == null ? '' : text(s.sflowVersion);
  return {
    version: v,
    agent: inetText(s.sflowAgentType, s.sflowAgent),
    receivers, samplers, pollers, stats
  };
}

/**
 * Everything the RMON and sFlow panels show. A part the switch does not
 * answer is empty, never an error for the whole read.
 */
async function readMonitor(session) {
  const empty = { events: [], alarms: [], history: [], log: [] };
  const rmon = await readRmon(session).catch(() => empty);
  const sflow = await readSflow(session).catch(() => ({ version: '', agent: '', receivers: [], samplers: [], pollers: [], stats: [] }));
  return { rmon, sflow };
}

/** One history row's samples, newest first: the panel's "Show samples" read. */
async function readHistory(session, index) {
  const n = Number(index);
  if (!Number.isInteger(n) || n < 1 || n > 65535) throw new Error('The history index is 1 to 65535.');
  const cols = [3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15];
  const rows = [];
  // One walk per column of this control's rows only (HIST.<col>.<index>).
  const byKey = new Map();
  for (const c of cols) {
    const base = HIST + '.' + c + '.' + n;
    const vbs = await walkSubtree(session, base, { maxRows: 400 }).catch(() => []);
    for (const vb of vbs) {
      const sample = Number(vb.oid.slice(base.length + 1));
      if (!byKey.has(sample)) byKey.set(sample, { sample });
      byKey.get(sample)[c] = vb.value;
    }
  }
  for (const r of byKey.values()) {
    rows.push({
      sample: r.sample, start: num(r[3]), drops: num(r[4]), octets: num(r[5]), packets: num(r[6]),
      broadcast: num(r[7]), multicast: num(r[8]), crc: num(r[9]), undersize: num(r[10]), oversize: num(r[11]),
      fragments: num(r[12]), jabbers: num(r[13]), collisions: num(r[14]), utilization: num(r[15])
    });
  }
  rows.sort((a, b) => b.sample - a.sample);
  return { index: n, samples: rows };
}

// ---- writes ----------------------------------------------------------------
// Encoded from the rows the switch made itself (docs/SWITCH-NOTES.md, "RMON
// and sFlow"). Nothing here saves the configuration.

const OWNER = 'sbs-management-tool';
const RCVR_OWNER = 'local';
const RCVR_TIMEOUT = 2147483647;
const portWords = (ifx) => 'ifIndex ' + ifx;
const ES = { valid: 1, createRequest: 2, underCreation: 3, invalid: 4 };

/** The lowest index from 1 that none of the given tables' rows use. */
function freeIndex(...lists) {
  const used = new Set();
  for (const l of lists) for (const x of l) used.add(x.index);
  let i = 1;
  while (used.has(i)) i++;
  if (i > 65535) throw new Error('The switch has no free RMON index.');
  return i;
}

/**
 * Make an RMON row (EntryStatus): the forms are tried in turn until the row
 * reads back valid; a form that fails is undone (invalid).
 */
function createEntry(session, entry, statusCol, idx, cols, check) {
  const st = (v) => I(entry + '.' + statusCol + '.' + idx, v);
  return tryForms(session, [
    ['createRequest, columns, valid', [[st(ES.createRequest)], cols, [st(ES.valid)]]],
    ['createRequest with columns, then valid', [[st(ES.createRequest)].concat(cols), [st(ES.valid)]]],
    ['columns and valid in one PDU', [cols.concat([st(ES.valid)])]]
  ], async () => (await getInt(session, entry + '.' + statusCol + '.' + idx)) === ES.valid && (!check || (await check())), [st(ES.invalid)]);
}
const removeEntry = (session, entry, statusCol, idx) => setVarbinds(session, [I(entry + '.' + statusCol + '.' + idx, ES.invalid)]);

function wholeNumber(v, what, min, max) {
  const n = Number(v);
  if (!Number.isInteger(n) || n < min || n > max) throw new Error(what + ' is ' + min + ' to ' + max + '.');
  return n;
}

/**
 * An alarm on one MIB object (a name such as "ifInErrors.4", or an OID):
 * the event it raises (log, trap or both, with the description) first, then
 * the alarm pointing at it for both crossings. If the alarm is refused, the
 * event is removed again.
 */
async function addAlarm(session, p) {
  let variable;
  try { variable = mib.resolveOid(p.variable); } catch (e) { throw new Error('Unknown object to watch: ' + (p.variable || '(empty)') + '.'); }
  const at0 = mib.entryForOid(variable);
  if ((at0 && !at0.index) || variable.split('.').length < 4) throw new Error('The object to watch must name one instance, such as ifInErrors.4.');
  const intervalSec = wholeNumber(p.intervalSec, 'Check every', 1, 2147483647);
  const rising = wholeNumber(p.rising, 'The raise number', -2147483648, 2147483647);
  const falling = wholeNumber(p.falling, 'The clear number', -2147483648, 2147483647);
  if (falling >= rising) throw new Error('The clear number must be below the raise number.');
  const sampleType = Number(Object.keys(SAMPLE_TYPE).find((k) => SAMPLE_TYPE[k] === (p.sampleType || 'delta')));
  if (!sampleType) throw new Error('Compare must be delta or absolute.');
  const type = Number(Object.keys(EVENT_TYPE).find((k) => EVENT_TYPE[k] === (p.action || 'log')));
  if (!type || type === 1) throw new Error('Then must be log, trap or logAndTrap.');
  const description = String(p.description || '').trim().slice(0, 127);
  if (!description) throw new Error('A message is required.');
  const now = await readRmon(session);
  const idx = freeIndex(now.events, now.alarms);
  const ev = await createEntry(session, EVENT, 7, idx, [OCT(EVENT + '.2.' + idx, description), I(EVENT + '.3.' + idx, type), OCT(EVENT + '.6.' + idx, OWNER)]);
  const at = (c) => ALARM + '.' + c + '.' + idx;
  let al;
  try {
    al = await createEntry(session, ALARM, 12, idx, [I(at(2), intervalSec), { oid: at(3), type: OT.OID, value: variable }, I(at(4), sampleType),
      I(at(6), 3), I(at(7), rising), I(at(8), falling), I(at(9), idx), I(at(10), idx), OCT(at(11), OWNER)],
      async () => (await getInt(session, at(7))) === rising);
  } catch (e) {
    await removeEntry(session, EVENT, 7, idx).catch(() => {});
    throw new Error('The switch refused the alarm, so its event was removed again (' + e.message + ').');
  }
  return { index: idx, variable, via: { event: ev.via, alarm: al.via } };
}

/** Remove an alarm, and the events it raised that no other alarm uses. */
async function removeAlarm(session, index) {
  const idx = wholeNumber(index, 'The alarm index', 1, 65535);
  const now = await readRmon(session);
  const a = now.alarms.find((x) => x.index === idx);
  if (!a) throw new Error('There is no alarm ' + idx + '.');
  await removeEntry(session, ALARM, 12, idx);
  const others = now.alarms.filter((x) => x.index !== idx);
  const removed = [];
  for (const e of [a.risingEvent, a.fallingEvent].filter((v, i, l) => v && l.indexOf(v) === i)) {
    if (others.some((x) => x.risingEvent === e || x.fallingEvent === e)) continue;
    if (!now.events.some((x) => x.index === e)) continue;
    await removeEntry(session, EVENT, 7, e).catch(() => {});
    removed.push(e);
  }
  return { removed: idx, events: removed };
}

/** Keep one port's history: a sample every intervalSec, `buckets` kept. */
async function addHistory(session, p) {
  const ifx = wholeNumber(p.ifIndex, 'The port', 1, 999);
  const intervalSec = wholeNumber(p.intervalSec, 'The interval', 1, 3600);
  const buckets = wholeNumber(p.buckets, 'Samples to keep', 1, 65535);
  const now = await readRmon(session);
  const idx = freeIndex(now.history);
  const at = (c) => HC + '.' + c + '.' + idx;
  const r = await createEntry(session, HC, 7, idx, [{ oid: at(2), type: OT.OID, value: IF_INDEX_OID + '.' + ifx }, I(at(3), buckets), I(at(5), intervalSec), OCT(at(6), OWNER)]);
  return { index: idx, ifIndex: ifx, via: r.via };
}

async function removeHistory(session, index) {
  const idx = wholeNumber(index, 'The history index', 1, 65535);
  const now = await readRmon(session);
  if (!now.history.some((x) => x.index === idx)) throw new Error('There is no history ' + idx + '.');
  await removeEntry(session, HC, 7, idx);
  return { removed: idx };
}

// ---- sFlow ----

const IPV4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

/** Point one receiver row at a collector: address (IPv4), UDP port, largest datagram. */
async function setReceiver(session, p) {
  const idx = wholeNumber(p.index, 'The collector number', 1, 65535);
  const m = IPV4.exec(String(p.address || '').trim());
  if (!m || m.slice(1).some((x) => Number(x) > 255)) throw new Error('The collector address must be an IPv4 address.');
  const port = wholeNumber(p.port == null ? 6343 : p.port, 'The UDP port', 1, 65535);
  const max = wholeNumber(p.maxDatagram == null ? 1400 : p.maxDatagram, 'The largest datagram', 200, 9116);
  const addr = Buffer.from(m.slice(1).map(Number));
  const at = (c) => RCVR + '.' + c + '.' + idx;
  // The owner and timeout as the switch makes them for "sflow receiver"
  // (owner "local", timeout 2147483647, probe of 2 Dec 2026), then the rest.
  const owner = [OCT(at(2), RCVR_OWNER), I(at(3), RCVR_TIMEOUT)];
  const rest = [I(at(4), max), I(at(5), 1), OCT(at(6), addr), I(at(7), port)];
  const r = await tryForms(session, [
    ['owner and timeout as the switch makes them, then the rest', [owner, rest]],
    ['every column in one PDU', [owner.concat(rest)]]
  ], async () => { const b = await getBytes(session, at(6)); return !!b && b.equals(addr) && (await getInt(session, at(7))) === port; },
  () => releaseReceiver(session, idx).catch(() => {}));
  return { index: idx, address: m[0], port, maxDatagram: max, via: r.via, refused: r.refused };
}

/**
 * Free a receiver row. An empty owner, which RFC 3176 says releases it, is
 * refused with WrongValue on a C1300 (4.1.9.x, probe of 2 Dec 2026), so the
 * other ways the MIB allows are tried in turn: the timeout run out at once,
 * then the owner and timeout together, then the address cleared first. The
 * owner reading back empty decides.
 */
async function releaseReceiver(session, idx) {
  const at = (c) => RCVR + '.' + c + '.' + idx;
  return tryForms(session, [
    ['timeout 0', [[I(at(3), 0)]]],
    ['owner empty and timeout 0 in one PDU', [[OCT(at(2), ''), I(at(3), 0)]]],
    ['address 0.0.0.0, then owner empty', [[I(at(5), 1), OCT(at(6), Buffer.alloc(4))], [OCT(at(2), '')]]],
    ['owner empty', [[OCT(at(2), '')]]]
  ], async () => { const b = await getBytes(session, at(2)); return !!b && b.length === 0; });
}

/** Free a receiver row; every port sampling to it stops first. */
async function removeReceiver(session, index) {
  const idx = wholeNumber(index, 'The collector number', 1, 65535);
  const f = await readSflow(session);
  if (!f.receivers.some((x) => x.index === idx)) throw new Error('There is no collector ' + idx + '.');
  for (const x of f.samplers.filter((y) => y.receiver === idx)) await setVarbinds(session, [I(FS + '.3.' + x.key, 0)]);
  for (const x of f.pollers.filter((y) => y.receiver === idx)) await setVarbinds(session, [I(CP + '.3.' + x.key, 0)]);
  const r = await releaseReceiver(session, idx);
  return { removed: idx, via: r.via, refused: r.refused };
}

/**
 * Sample ports: each port's flow sampler (1 in `rate` packets) and, when
 * intervalSec is above 0, its counter poller, both to `receiver`.
 */
async function setPortSampling(session, p) {
  const list = Array.isArray(p.ifIndexes) ? p.ifIndexes : [p.ifIndex];
  const ifs = list.map((v) => wholeNumber(v, 'The port', 1, 999));
  if (!ifs.length) throw new Error('Choose at least one port.');
  const receiver = wholeNumber(p.receiver, 'The collector number', 1, 65535);
  const rate = wholeNumber(p.rate, 'The sampling rate', 1, 16777215);
  const intervalSec = wholeNumber(p.intervalSec == null ? 0 : p.intervalSec, 'The counter interval', 0, 86400);
  const f = await readSflow(session);
  const rc = f.receivers.find((x) => x.index === receiver);
  if (!rc || !rc.owner) throw new Error('Collector ' + receiver + ' is not set up.');
  // Every port has its sampler rows already (one per ifIndex); a port that
  // fails puts back the ports done before it, so nothing is half-made.
  const before = new Map(f.samplers.map((x) => [x.key, x]));
  const beforeCp = new Map(f.pollers.map((x) => [x.key, x]));
  const done = [];
  try {
    for (const ifx of ifs) {
      const k = samplerKey(ifx, 1);
      if (!before.has(k)) throw new Error(portWords(ifx) + ' has no sFlow sampler on this switch.');
      await setVarbinds(session, [I(FS + '.3.' + k, receiver), I(FS + '.4.' + k, rate)]);
      done.push(ifx);
      if (intervalSec) await setVarbinds(session, [I(CP + '.3.' + k, receiver), I(CP + '.4.' + k, intervalSec)]);
    }
  } catch (e) {
    for (const ifx of done) {
      const k = samplerKey(ifx, 1);
      const was = before.get(k), wasCp = beforeCp.get(k);
      await setVarbinds(session, was && was.receiver ? [I(FS + '.3.' + k, was.receiver), I(FS + '.4.' + k, was.rate)] : [I(FS + '.3.' + k, 0)]).catch(() => {});
      if (intervalSec) await setVarbinds(session, wasCp && wasCp.receiver ? [I(CP + '.3.' + k, wasCp.receiver), I(CP + '.4.' + k, wasCp.intervalSec)] : [I(CP + '.3.' + k, 0)]).catch(() => {});
    }
    throw new Error('The switch refused sampling, so the ports set before it were put back (' + e.message + ').');
  }
  return { ifIndexes: done, receiver, rate, intervalSec };
}

/** Stop one port's packet and counter sampling. */
async function stopPortSampling(session, ifIndex) {
  const ifx = wholeNumber(ifIndex, 'The port', 1, 999);
  const k = samplerKey(ifx, 1);
  const f = await readSflow(session);
  if (f.samplers.some((x) => x.key === k && x.receiver)) await setVarbinds(session, [I(FS + '.3.' + k, 0)]);
  if (f.pollers.some((x) => x.key === k && x.receiver)) await setVarbinds(session, [I(CP + '.3.' + k, 0)]);
  return { ifIndex: ifx };
}

module.exports = {
  addAlarm, removeAlarm, addHistory, removeHistory, setReceiver, removeReceiver, setPortSampling, stopPortSampling, OWNER,
  readMonitor, readRmon, readSflow, readHistory, samplerIndex, samplerKey, ifIndexOfSource, inetText, variableWords,
  HC, HIST, ALARM, EVENT, LOG, RCVR, FS, CP, SF_STATS, IF_INDEX_OID, ENTRY_STATUS, EVENT_TYPE, SAMPLE_TYPE, STARTUP
};
