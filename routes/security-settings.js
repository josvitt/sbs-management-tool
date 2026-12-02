'use strict';

/**
 * Switching security settings (switch-security.js): IGMP and MLD snooping,
 * the IGMP snooping querier, DHCP snooping, ARP inspection, IP source guard
 * and DoS prevention. Every route
 * that changes the switch passes writeHold(), so the collector is not
 * reading while it writes.
 */

const os = require('os');
const sec = require('../switch-security');

// This PC's own IPv4 addresses: a dropped source range must not hold one.
const ownAddresses = () => Object.values(os.networkInterfaces()).flat()
  .filter((a) => a && (a.family === 'IPv4' || a.family === 4) && !a.internal).map((a) => a.address);
const R = require('./lib/settings-route');
const pick = R.pick;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'security', path, what, fn);

module.exports = function register(app) {
  // Body: { target }
  R.readRoute(app, '/api/security/status', (s) => sec.readSecurity(s));

  // { enabled?, querier?, mld? }
  writeRoute(app, '/api/security/multicast', 'Multicast snooping changed', (s, b) =>
    sec.setMulticast(s, pick(b, ['enabled', 'querier', 'mld'])));
  // { family: 'ipv4'|'ipv6', vlan, enabled?, routerLearn?, immediateLeave? }
  writeRoute(app, '/api/security/snoop-vlan', 'Snooping on a VLAN changed', (s, b) =>
    sec.setSnoopVlan(s, b.family, b.vlan, pick(b, ['enabled', 'routerLearn', 'immediateLeave'])));
  // { vlan, enabled?, address?, version?, election? }
  writeRoute(app, '/api/security/querier', 'IGMP snooping querier changed', (s, b) =>
    sec.setQuerier(s, b.vlan, pick(b, ['enabled', 'address', 'version', 'election'])));
  // { enabled?, verifyMac?, file? }
  writeRoute(app, '/api/security/dhcp', 'DHCP snooping changed', (s, b) =>
    sec.setDhcp(s, pick(b, ['enabled', 'verifyMac', 'file'])));
  // { vlan, on }
  writeRoute(app, '/api/security/dhcp-vlan', 'DHCP snooping on a VLAN changed', (s, b) => sec.setDhcpVlan(s, b.vlan, !!b.on));
  // { ifIndex, on }
  writeRoute(app, '/api/security/dhcp-trust', 'DHCP snooping trusted port changed', (s, b) => sec.setDhcpTrust(s, b.ifIndex, !!b.on));
  // { enabled?, validation?, logInterval? }
  writeRoute(app, '/api/security/arp', 'ARP inspection changed', (s, b) =>
    sec.setArp(s, pick(b, ['enabled', 'validation', 'logInterval'])));
  // { vlan, on?, list? }
  writeRoute(app, '/api/security/arp-vlan', 'ARP inspection on a VLAN changed', (s, b) =>
    sec.setArpVlan(s, b.vlan, { on: b.on == null ? null : !!b.on, list: b.list }));
  // { ifIndex, on }
  writeRoute(app, '/api/security/arp-trust', 'ARP inspection trusted port changed', (s, b) => sec.setArpTrust(s, b.ifIndex, !!b.on));
  // { name, ip, mac }
  writeRoute(app, '/api/security/arp-list/add', 'ARP inspection list entry added', (s, b) => sec.addArpListEntry(s, b.name, b.ip, b.mac));
  // { enabled }
  writeRoute(app, '/api/security/ipsg', 'IP source guard turned on or off', (s, b) => sec.setIpsg(s, !!b.enabled));
  // { ifIndex, on }
  writeRoute(app, '/api/security/ipsg-port', 'IP source guard on a port changed', (s, b) => sec.setIpsgPort(s, b.ifIndex, !!b.on));
  // { mode?, reservedMartian?, synFin?, synMode?, synThreshold?, synRecovery? }
  writeRoute(app, '/api/security/dos', 'DoS prevention changed', (s, b) =>
    sec.setDos(s, pick(b, ['mode', 'reservedMartian', 'synFin', 'synMode', 'synThreshold', 'synRecovery'])));
  // { attack, on }
  writeRoute(app, '/api/security/dos-attack', 'DoS known attack changed', (s, b) => sec.setKnownAttack(s, b.attack, !!b.on));
  // { ip, mask }
  writeRoute(app, '/api/security/martian/add', 'Dropped source range added', (s, b) => sec.addMartian(s, b.ip, b.mask, ownAddresses()));
  writeRoute(app, '/api/security/martian/remove', 'Dropped source range removed', (s, b) => sec.removeMartian(s, b.ip, b.mask));
  // { name, ip }
  writeRoute(app, '/api/security/arp-list/remove', 'ARP inspection list entry removed', (s, b) => sec.removeArpListEntry(s, b.name, b.ip));
};
