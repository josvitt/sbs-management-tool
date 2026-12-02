'use strict';

/**
 * DHCP relay over SNMP (CISCOSB-dhcp, rsDHCP = V.38). Each write is encoded
 * from the rows the switch made itself from the CLI on .253 (probe run 1,
 * 2 Dec 2026; docs/SWITCH-NOTES.md, "DHCP relay and server"; the app has no DHCP server). Nothing here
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
 */

const { getScalars, num, truth } = require('./switch-read');
const { setVarbinds, tryForms, rowStatusIs, I, G, OCT, getBytes, getInt } = require('./snmp-write');
const { walkColumns } = require('./switch-ports');

const V = '1.3.6.1.4.1.9.6.1.101';
const D = V + '.38';
const RELAY_SERVER = D + '.27.1';
const RELAY_IF = D + '.28.1';
const RELAY_LIST = D + '.29.1';
const ROW = { createAndGo: 4, destroy: 6 };

const SCALARS = {
  relayEnable: D + '.25.0',
  relayExists: D + '.26.0',
  relayMaxNonIp: D + '.23.0',
  relayNonIp: D + '.24.0',
  serverEnable: D + '.30.0',
  serverExists: D + '.31.0'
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
      supported: s.serverExists == null ? null : truth(s.serverExists)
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

module.exports = {
  readDhcp, setRelay, addRelayServer, removeRelayServer, setRelayVlan,
  vlanBit, vlansOf, vlanIfIndex, checkIp, SCALARS, D, RELAY_SERVER, RELAY_IF, RELAY_LIST
};
