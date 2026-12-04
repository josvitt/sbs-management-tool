'use strict';

/**
 * What each end of a link told the other over LLDP, for the Neighbour
 * checks card: speed and duplex negotiation, largest frame, native VLAN,
 * the network policy a phone says it uses, the PoE the two ends agreed, the
 * EEE wake times, and per port the LLDP frames counted and the pause
 * frames. Read only.
 *
 * Objects (LLDP-MIB 1.0.8802.1.1.2, its 802.1/802.3/MED extensions, the
 * 802.3 LLDP v2 power table, CISCOSB-EEE V.149, EtherLike-MIB):
 *   Remote tables are indexed timeMark.localPort.remIndex (the policy table
 *   adds the application as a 2-byte BITS: length 2, then the bytes; voice
 *   is 64.0, voice signalling 32.0); the local tables by port number. Port
 *   numbers are ifIndexes on these switches (health.js joins them so).
 *   lldpXdot3RemPortTable .5.4623.1.3.1 / LocPortTable .5.4623.1.2.1:
 *     .1 autoneg supported, .2 enabled (TruthValue), .3 advertised
 *     (2 bytes, ifMauAutoNegCapAdvertisedBits), .4 operational MAU type
 *   lldpXdot3RemMaxFrameSizeTable .5.4623.1.3.4 / Loc .5.4623.1.2.4: .1
 *   lldpXdot1RemTable .5.32962.1.3.1 / LocTable .5.32962.1.2.1: .1 PVID
 *     (0: not sent)
 *   lldpXMedRemMediaPolicyTable .5.1.1.3.2: .2 VLAN, .3 priority, .4 DSCP,
 *     .5 unknown (the device has no policy for it), .6 tagged
 *   lldpXMedRemXPoEPDTable .5.1.1.3.7: .1 power asked (0.1 W), .3 priority
 *   lldpV2Xdot3RemPowerTable 1.3.111.2.802.3.1.5.1.3.2 (index timeMark,
 *     ifIndex, destination MAC index, remIndex) / LocPowerTable
 *     1.3.111.2.802.3.1.5.1.2.2 (ifIndex): .10 PD requested, .11 PSE
 *     allocated (0.1 W)
 *   rlEeePortLldpLocalTable V.149.4 (ifIndex): .1 resolved Tx, .4 resolved
 *     Rx (wake time agreed, microseconds); rlEeePortLldpRemoteTable V.149.5:
 *     .1 Tx, .2 Rx (what the other end sent)
 *   lldpStatsTxPortTable .1.2.6: .2 frames sent; lldpStatsRxPortTable
 *     .1.2.7: .2 discarded, .3 errors, .4 frames, .7 neighbours aged out
 *   dot3PauseTable 1.3.6.1.2.1.10.7.10.1: .2 oper mode (disabled 1, send 2,
 *     receive 3, both 4), .3 in, .4 out pause frames
 *   IEEE8023-LAG-MIB (1.2.840.10006.300.43.1.2), by member ifIndex:
 *     dot3adAggPortStatsTable .2.1: .1 LACPDUs in, .6 out, .5 illegal in;
 *     dot3adAggPortDebugTable .3.1: .3 mux state (detached 1, waiting 2,
 *     attached 3, collecting 4, distributing 5, collecting and distributing
 *     6), .11 actor and .12 partner change counts. Empty on .253 (no LACP
 *     channel) on 4 Dec 2026, so laid out as the MIB gives it.
 *
 * Read on 192.168.98.253 (C1300-24MGP-4X, 4.1.9.92), 4 Dec 2026: two phones
 * (ports 1 and 2) sent autoneg on, 10/100 half and full and 1000 full,
 * operating 1000 full (MAU 30); this end has autoneg off on port 1. No
 * neighbour sent a PVID, a frame size or EEE. Port 1's phone has voice
 * (priority 5, DSCP 46) and voice signalling (3, 24) with VLAN 0, untagged,
 * unknown. Power asked and allocated 6.0 W and 6.4 W. EEE resolved 17 us
 * on the linked ports. Pause off everywhere, no pause frames. See
 * SWITCH-NOTES.
 */

const { walkColumns, getRows, presentPorts } = require('./switch-ports');
const { num, truth } = require('./switch-read');

const LLDP = '1.0.8802.1.1.2.1';
const T = {
  remDot3: LLDP + '.5.4623.1.3.1.1',
  locDot3: LLDP + '.5.4623.1.2.1.1',
  remFrame: LLDP + '.5.4623.1.3.4.1',
  locFrame: LLDP + '.5.4623.1.2.4.1',
  remDot1: LLDP + '.5.32962.1.3.1.1',
  locDot1: LLDP + '.5.32962.1.2.1.1',
  remPolicy: LLDP + '.5.1.1.3.2.1',
  remPoePd: LLDP + '.5.1.1.3.7.1',
  remPower: '1.3.111.2.802.3.1.5.1.3.2.1',
  locPower: '1.3.111.2.802.3.1.5.1.2.2.1',
  locEee: '1.3.6.1.4.1.9.6.1.101.149.4.1',
  remEee: '1.3.6.1.4.1.9.6.1.101.149.5.1',
  tx: LLDP + '.2.6.1',
  rx: LLDP + '.2.7.1',
  pause: '1.3.6.1.2.1.10.7.10.1',
  lacpStats: '1.2.840.10006.300.43.1.2.2.1',
  lacpDebug: '1.2.840.10006.300.43.1.2.3.1'
};

// ifMauAutoNegCapAdvertisedBits, bit 0 the first byte's top bit.
const CAP_BITS = { 1: '10 half', 2: '10 full', 3: '100 T4', 4: '100 half', 5: '100 full', 6: '100 T2 half', 7: '100 T2 full',
  8: 'pause', 9: 'asymmetric pause', 10: 'symmetric pause', 11: 'both pause', 12: '1000 X half', 13: '1000 X full', 14: '1000 half', 15: '1000 full' };
// IANA MAU types the switch reports for its copper ports.
const MAU = { 10: '10 half', 11: '10 full', 15: '100 half', 16: '100 full', 29: '1000 half', 30: '1000 full' };
const PAUSE = { 1: 'off', 2: 'send', 3: 'receive', 4: 'send and receive' };
const MUX = { 1: 'detached', 2: 'waiting', 3: 'attached', 4: 'collecting', 5: 'distributing', 6: 'in use' };
const MED_PRIORITY = { 1: 'unknown', 2: 'critical', 3: 'high', 4: 'low' };
// PolicyAppType BITS, by the first byte (bit 1 voice = 0x40, and so on).
const APP = { 0x40: 'voice', 0x20: 'voice signalling', 0x10: 'guest voice', 0x08: 'guest voice signalling', 0x04: 'softphone voice',
  0x02: 'video conferencing', 0x01: 'streaming video' };

function bytesOf(v) {
  if (Buffer.isBuffer(v)) return Array.from(v);
  const s = String(v == null ? '' : v);
  if (/^([0-9a-f]{2})( [0-9a-f]{2})*$/i.test(s)) return s.split(' ').map((h) => parseInt(h, 16));
  return Array.from(Buffer.from(s, 'latin1'));
}

/** Advertised speeds and pause from the 2-byte bitmap, in words. */
function capWords(v) {
  if (v == null) return null;
  const b = bytesOf(v);
  const out = [];
  for (let bit = 0; bit < 16; bit++) if (b[bit >> 3] & (0x80 >> (bit & 7)) && CAP_BITS[bit]) out.push(CAP_BITS[bit]);
  return out;
}
const mauWords = (v) => (v == null || Number(v) === 0 ? null : (MAU[Number(v)] || 'type ' + v));
const tenths = (v) => (v == null ? null : Number(v) / 10);
const nz = (v) => (v == null || Number(v) === 0 ? null : Number(v));

const keyOf = (port, rem) => port + '.' + rem;

/** Everything the Neighbour checks card shows. A part the switch does not answer is empty. */
async function readNeighbours(session) {
  const safe = (p, empty) => p.catch(() => empty);
  const ports = await safe(presentPorts(session), []);
  const nb = new Map();
  const at = (port, rem) => {
    const k = keyOf(port, rem);
    if (!nb.has(k)) nb.set(k, { key: k, port, remIndex: rem, remote: {}, local: {}, policies: [] });
    return nb.get(k);
  };
  // Remote rows, v1 index timeMark.port.remIndex[.rest]
  const remote = async (table, cols, fn) => {
    for (const r of await safe(walkColumns(session, table, cols), [])) {
      if (r.index.length < 3) continue;
      fn(at(r.index[1], r.index[2]), r.cols, r.index.slice(3));
    }
  };
  await remote(T.remDot3, [1, 2, 3, 4], (n, c) => {
    n.remote.autoneg = { supported: truth(c[1]), enabled: truth(c[2]), advertised: capWords(c[3]) };
    n.remote.mau = mauWords(c[4]);
  });
  await remote(T.remFrame, [1], (n, c) => { n.remote.maxFrame = nz(c[1]); });
  await remote(T.remDot1, [1], (n, c) => { n.remote.pvid = nz(c[1]); });
  await remote(T.remPolicy, [2, 3, 4, 5, 6], (n, c, rest) => {
    const app = rest.length >= 2 ? APP[rest[1]] || 'application ' + rest.slice(1).join('.') : 'unknown';
    n.policies.push({ app, vlan: num(c[2]), priority: num(c[3]), dscp: num(c[4]), unknown: truth(c[5]), tagged: truth(c[6]) });
  });
  await remote(T.remPoePd, [1, 3], (n, c) => { n.remote.medPowerW = tenths(c[1]); n.remote.medPriority = MED_PRIORITY[Number(c[3])] || null; });
  await remote(T.remEee, [1, 2], (n, c) => { n.remote.eee = { tx: num(c[1]), rx: num(c[2]) }; });
  // v2 power: timeMark.ifIndex.destMacIndex.remIndex
  for (const r of await safe(walkColumns(session, T.remPower, [10, 11]), [])) {
    if (r.index.length < 4) continue;
    const n = at(r.index[1], r.index[3]);
    n.remote.power = { requestedW: tenths(r.cols[10]), allocatedW: tenths(r.cols[11]) };
  }

  // This end, only for the ports with a neighbour.
  const lp = Array.from(new Set(Array.from(nb.values()).map((n) => n.port))).sort((a, b) => a - b);
  const local = new Map(lp.map((p) => [p, {}]));
  const fill = async (table, cols, fn) => {
    for (const r of await safe(getRows(session, table, cols, lp), [])) if (local.has(r.index[0])) fn(local.get(r.index[0]), r.cols);
  };
  if (lp.length) {
    await fill(T.locDot3, [1, 2, 3, 4], (l, c) => {
      l.autoneg = { supported: truth(c[1]), enabled: truth(c[2]), advertised: capWords(c[3]) };
      l.mau = mauWords(c[4]);
    });
    await fill(T.locFrame, [1], (l, c) => { l.maxFrame = nz(c[1]); });
    await fill(T.locDot1, [1], (l, c) => { l.pvid = nz(c[1]); });
    await fill(T.locPower, [10, 11], (l, c) => { l.power = { requestedW: tenths(c[10]), allocatedW: tenths(c[11]) }; });
    await fill(T.locEee, [1, 4], (l, c) => { l.eee = { tx: num(c[1]), rx: num(c[4]) }; });
  }
  for (const n of nb.values()) n.local = local.get(n.port) || {};

  // Per port: LLDP frames and pause frames.
  const per = new Map(ports.map((p) => [p, { port: p }]));
  const each = async (table, cols, fn) => {
    for (const r of await safe(getRows(session, table, cols, ports), [])) if (per.has(r.index[0])) fn(per.get(r.index[0]), r.cols);
  };
  if (ports.length) {
    await each(T.tx, [2], (p, c) => { p.lldp = Object.assign(p.lldp || {}, { sent: num(c[2]) }); });
    await each(T.rx, [2, 3, 4, 7], (p, c) => {
      p.lldp = Object.assign(p.lldp || {}, { received: num(c[4]), discarded: num(c[2]), errors: num(c[3]), agedOut: num(c[7]) });
    });
    await each(T.pause, [2, 3, 4], (p, c) => { p.pause = { mode: PAUSE[Number(c[2])] || null, received: num(c[3]), sent: num(c[4]) }; });
  }

  // LACP, per port channel member.
  const lacp = new Map();
  const member = (ix) => { if (!lacp.has(ix)) lacp.set(ix, { port: ix }); return lacp.get(ix); };
  for (const r of await safe(walkColumns(session, T.lacpStats, [1, 5, 6]), [])) {
    Object.assign(member(r.index[0]), { received: num(r.cols[1]), illegal: num(r.cols[5]), sent: num(r.cols[6]) });
  }
  for (const r of await safe(walkColumns(session, T.lacpDebug, [3, 11, 12]), [])) {
    Object.assign(member(r.index[0]), { state: MUX[Number(r.cols[3])] || null, actorChanges: num(r.cols[11]), partnerChanges: num(r.cols[12]) });
  }

  return {
    neighbours: Array.from(nb.values()).sort((a, b) => a.port - b.port || a.remIndex - b.remIndex),
    ports: Array.from(per.values()).filter((p) => p.lldp || p.pause),
    lacp: Array.from(lacp.values()).sort((a, b) => a.port - b.port)
  };
}

module.exports = { readNeighbours, capWords, mauWords, T };
