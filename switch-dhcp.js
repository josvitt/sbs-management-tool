'use strict';

/**
 * DHCP relay over SNMP (CISCOSB-dhcp, rsDHCP = V.38). Each write is encoded
 * from the rows the switch made itself from the CLI on .253 (probe run 1,
 * 2 Dec 2026; docs/SWITCH-NOTES.md, "DHCP relay and server"). Nothing here
 * saves the configuration.
 *
 * Objects (V = 1.3.6.1.4.1.9.6.1.101, D = V.38):
 *   D.25 rlDhcpRelayEnable (TruthValue), D.26 rlDhcpRelayExists,
 *   D.23 / D.24 the most and the current number of VLANs without an IP
 *   address that may relay;
 *   D.27.1 servers (index the server's IpAddress; .2 SecThreshold Unsigned32,
 *     .3 RowStatus);
 *   D.28.1 interfaces (index ifIndex; .2 UseGiaddr, .3 RowStatus): a VLAN's
 *     row is its VLAN interface, ifIndex 100000 + VLAN - 1 on a C1300;
 *   D.29.1.3..6 at index 1: the relaying VLANs as four 1024-bit lists (bit
 *     0 of byte 0 is VLAN 1). Setting a VLAN's bit makes its interface row;
 *     destroying the row clears the bit (both seen on .253).
 *
 * DHCP server (probe run 2):
 *   D.30 rlDhcpSrvEnable (TruthValue): WrongValue while relay is on; with
 *     relay off, 1 turns the server on. Relay and server never run together.
 *   D.45.1 fixed addresses, one per host pool (index the IP; .1 IP, .2 mask,
 *     .3 MAC, .4 IdentifierType 1 physAddr, .5 client name, .6 Mechanism 1
 *     manual, .8 pool name, .9 / .13 parameter set names, .10 RowStatus,
 *     .12 State): every writable column and createAndGo in one PDU works.
 *   D.46.1 address ranges (index the name as length + bytes; .2 from, .3 to,
 *     .4 mask, .7 total, .8 free) and D.47.1 pool parameters (index the
 *     name; .5 routers, .7 DNS, .8 domain): read only. The switch refused
 *     every SNMP form for both, so network pools and excluded ranges are made
 *     on the command line.
 */

const snmp = require('net-snmp');
const { getScalars, num, truth, text } = require('./switch-read');
const { setVarbinds, tryForms, rowStatusIs, I, G, OCT, getBytes, getInt } = require('./snmp-write');
const { walkColumns } = require('./switch-ports');

const V = '1.3.6.1.4.1.9.6.1.101';
const D = V + '.38';
const RELAY_SERVER = D + '.27.1';
const RELAY_IF = D + '.28.1';
const RELAY_LIST = D + '.29.1';
const SRV_HOST = D + '.45.1';
const SRV_RANGE = D + '.46.1';
const SRV_PARAMS = D + '.47.1';
const ROW = { createAndGo: 4, destroy: 6 };
const HOST_STATE = { 1: 'reserved', 2: 'in use', 3: 'expired', 4: 'declined' };

const SCALARS = {
  relayEnable: D + '.25.0',
  relayExists: D + '.26.0',
  relayMaxNonIp: D + '.23.0',
  relayNonIp: D + '.24.0',
  serverEnable: D + '.30.0',
  serverExists: D + '.31.0',
  serverMaxClients: D + '.33.0',
  serverActive: D + '.34.0'
};

/** A VLAN's interface ifIndex on a C1300 (VLAN 11 is 100010). */
const vlanIfIndex = (vlan) => 100000 + Number(vlan) - 1;

/** The relay VLAN list column holding a VLAN, and the VLAN's byte and bit in it. */
function vlanBit(vlan) {
  const v = Number(vlan);
  const part = Math.floor((v - 1) / 1024);   // 0..3: columns .3 to .6
  const off = (v - 1) % 1024;
  return { col: 3 + part, byte: Math.floor(off / 8), mask: 0x80 >> (off % 8) };
}

/** The VLANs set in the four relay VLAN lists. */
function vlansOf(lists) {
  const out = [];
  lists.forEach((buf, part) => {
    if (!Buffer.isBuffer(buf)) return;
    for (let i = 0; i < buf.length; i++) for (let b = 0; b < 8; b++) {
      if (buf[i] & (0x80 >> b)) {
        const v = part * 1024 + i * 8 + b + 1;
        if (v <= 4094) out.push(v);
      }
    }
  });
  return out;
}

const macOf = (v) => {
  const b = Buffer.isBuffer(v) ? v : (typeof v === 'string' && /^[0-9a-f]{2}([ :-]?[0-9a-f]{2}){5}$/i.test(v.trim()) ? Buffer.from(v.trim().replace(/[ :-]/g, ''), 'hex') : null);
  return b && b.length === 6 ? Array.from(b).map((x) => x.toString(16).padStart(2, '0')).join(':') : null;
};
/** A name index (length + bytes) as text. */
const nameAt = (arcs) => Buffer.from(arcs.slice(1, 1 + arcs[0])).toString('utf8');
const nameIndex = (name) => { const b = Buffer.from(name, 'utf8'); return b.length + '.' + Array.from(b).join('.'); };
const ipOf = (v) => (Buffer.isBuffer(v) && v.length === 4 ? Array.from(v).join('.') : (v == null ? null : String(v)));

/** Everything the DHCP panel shows. A table the switch does not answer comes back empty. */
async function readDhcp(session) {
  const s = await getScalars(session, SCALARS);
  const safe = async (fn) => { try { return await fn(); } catch (e) { return []; } };
  const servers = (await safe(() => walkColumns(session, RELAY_SERVER, [3]))).map((r) => r.index.join('.'))
    .filter((ip) => /^\d+\.\d+\.\d+\.\d+$/.test(ip));
  const lists = [];
  for (let c = 3; c <= 6; c++) {
    let b = null;
    try { b = await getBytes(session, RELAY_LIST + '.' + c + '.1'); } catch (e) { b = null; }
    lists.push(b);
  }
  const hosts = (await safe(() => walkColumns(session, SRV_HOST, [2, 3, 8, 10, 12]))).filter((r) => r.index.length === 4).map((r) => ({
    ip: r.index.join('.'), mask: ipOf(r.cols[2]), mac: macOf(r.cols[3]), name: text(r.cols[8]), state: HOST_STATE[num(r.cols[12])] || ''
  }));
  const ranges = (await safe(() => walkColumns(session, SRV_RANGE, [2, 3, 4, 7, 8]))).map((r) => ({
    name: nameAt(r.index), from: ipOf(r.cols[2]), to: ipOf(r.cols[3]), mask: ipOf(r.cols[4]), total: num(r.cols[7]), free: num(r.cols[8])
  }));
  const pools = (await safe(() => walkColumns(session, SRV_PARAMS, [5, 7, 8]))).map((r) => ({
    name: nameAt(r.index), routers: text(r.cols[5]), dns: text(r.cols[7]), domain: text(r.cols[8])
  }));
  return {
    relay: {
      enabled: truth(s.relayEnable),
      supported: s.relayExists == null ? null : truth(s.relayExists),
      maxNonIpVlans: num(s.relayMaxNonIp),
      nonIpVlans: num(s.relayNonIp),
      servers,
      vlans: vlansOf(lists)
    },
    server: {
      enabled: truth(s.serverEnable),
      supported: s.serverExists == null ? null : truth(s.serverExists),
      maxClients: num(s.serverMaxClients),
      active: num(s.serverActive),
      pools, ranges, hosts
    }
  };
}

function checkIp(ip) {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(String(ip || '').trim());
  if (!m || m.slice(1).some((x) => Number(x) > 255)) throw new Error('The address must be an IPv4 address like 192.0.2.10.');
  const a = m.slice(1).map(Number);
  if (a[0] === 0 || a[0] >= 224 || a.every((x) => x === 255)) throw new Error('The server address must be a single host address.');
  return a.join('.');
}
function checkVlan(vlan) {
  const n = Number(vlan);
  if (!Number.isInteger(n) || n < 1 || n > 4094) throw new Error('vlan must be 1 to 4094.');
  return n;
}

/** DHCP relay on or off for the whole switch. */
async function setRelay(session, on) {
  await setVarbinds(session, [I(SCALARS.relayEnable, on ? 1 : 2)]);
  return { enabled: !!on };
}

/** Add a DHCP server the switch relays to: the switch's own row shape, one PDU. */
async function addRelayServer(session, ip) {
  const a = checkIp(ip);
  const rs = RELAY_SERVER + '.3.' + a;
  const r = await tryForms(session, [['threshold and createAndGo, one PDU', [[G(RELAY_SERVER + '.2.' + a, 0), I(rs, ROW.createAndGo)]]]],
    () => rowStatusIs(session, rs, 1), [I(rs, ROW.destroy)]);
  return { server: a, via: r.via };
}

async function removeRelayServer(session, ip) {
  const a = checkIp(ip);
  await setVarbinds(session, [I(RELAY_SERVER + '.3.' + a, ROW.destroy)]);
  if ((await getInt(session, RELAY_SERVER + '.3.' + a)) != null) throw new Error('The switch still lists ' + a + ' as a relay server.');
  return { server: a };
}

/**
 * Relay on or off for one VLAN. On sets the VLAN's bit in its list (the
 * switch makes the interface row); off destroys the interface row (the
 * switch clears the bit). The other VLANs' bits are written back as read.
 */
async function setRelayVlan(session, vlan, on) {
  const v = checkVlan(vlan);
  const { col, byte, mask } = vlanBit(v);
  const oid = RELAY_LIST + '.' + col + '.1';
  const bitIs = async (want) => { const b = await getBytes(session, oid); return !!b && b.length > byte && !!(b[byte] & mask) === want; };
  if (!on) {
    await setVarbinds(session, [I(RELAY_IF + '.3.' + vlanIfIndex(v), ROW.destroy)]);
    if (!(await bitIs(false))) throw new Error('The switch still relays on VLAN ' + v + '.');
    return { vlan: v, on: false };
  }
  const cur = await getBytes(session, oid);
  if (!Buffer.isBuffer(cur) || cur.length <= byte) throw new Error('The switch did not report its relay VLAN list.');
  const next = Buffer.from(cur);
  next[byte] |= mask;
  const r = await tryForms(session, [['the VLAN list with its bit set', [[OCT(oid, next)]]]],
    async () => (await bitIs(true)) && rowStatusIs(session, RELAY_IF + '.3.' + vlanIfIndex(v), 1), [OCT(oid, cur)]);
  return { vlan: v, on: true, via: r.via };
}

/**
 * The DHCP server on or off. The switch refuses it while relay is on
 * (WrongValue), so that is said first rather than tried.
 */
async function setServer(session, on) {
  if (on && truth((await getScalars(session, { r: SCALARS.relayEnable })).r)) {
    throw new Error('Turn DHCP relay off first: the switch cannot relay DHCP and be a DHCP server at once.');
  }
  await setVarbinds(session, [I(SCALARS.serverEnable, on ? 1 : 2)]);
  return { enabled: !!on };
}

function checkName(name) {
  const n = String(name || '').trim();
  if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$/.test(n)) throw new Error('The name must be 1 to 32 letters, digits, dots, dashes or underscores.');
  return n;
}
function checkMac(mac) {
  const h = String(mac || '').trim().replace(/[:.-]/g, '');
  if (!/^[0-9a-f]{12}$/i.test(h)) throw new Error('The MAC address must be like 02:00:5e:10:00:01.');
  if (parseInt(h.slice(0, 2), 16) & 1) throw new Error('The MAC address must be a single device\'s, not a group address.');
  return Buffer.from(h, 'hex');
}
function checkMask(mask) {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(String(mask || '').trim());
  const bits = m ? m.slice(1).map(Number).reduce((a, x) => (x > 255 ? NaN : a * 256 + x), 0) : NaN;
  const inv = (~bits) >>> 0;
  if (!Number.isFinite(bits) || bits === 0 || (inv & (inv + 1)) !== 0) throw new Error('The mask must be a network mask like 255.255.255.0.');
  return m.slice(1).map(Number).join('.');
}

/**
 * A fixed address: a host pool named `name` that always gives `ip` (with
 * `mask`) to the device with `mac`. The switch's own row shape, one PDU.
 */
async function addHost(session, p) {
  const name = checkName(p.name), ip = checkIp(p.ip), mask = checkMask(p.mask || '255.255.255.0'), mac = checkMac(p.mac);
  const c = (n) => SRV_HOST + '.' + n + '.' + ip;
  const IP = (oid, v) => ({ oid, type: snmp.ObjectType.IpAddress, value: v });
  const cols = [IP(c(1), ip), IP(c(2), mask), OCT(c(3), mac), I(c(4), 1), OCT(c(5), ''), I(c(6), 1),
    OCT(c(8), name), OCT(c(9), ''), OCT(c(13), ''), I(c(10), ROW.createAndGo)];
  const r = await tryForms(session, [['every column and createAndGo, one PDU', [cols]]],
    () => rowStatusIs(session, c(10), 1), [I(c(10), ROW.destroy)]);
  return { name, ip, mask, via: r.via };
}

async function removeHost(session, ip) {
  const a = checkIp(ip);
  await setVarbinds(session, [I(SRV_HOST + '.10.' + a, ROW.destroy)]);
  if ((await getInt(session, SRV_HOST + '.10.' + a)) != null) throw new Error('The switch still has a fixed address ' + a + '.');
  return { ip: a };
}

module.exports = {
  readDhcp, setRelay, addRelayServer, removeRelayServer, setRelayVlan, setServer, addHost, removeHost, nameIndex,
  SRV_HOST, SRV_RANGE, SRV_PARAMS,
  vlanBit, vlansOf, vlanIfIndex, checkIp, SCALARS, D, RELAY_SERVER, RELAY_IF, RELAY_LIST
};
