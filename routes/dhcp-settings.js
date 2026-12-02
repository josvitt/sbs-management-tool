'use strict';

/**
 * DHCP relay settings (switch-dhcp.js). Every route that changes the switch
 * passes writeHold(), so the collector is not reading while it writes.
 */

const dhcp = require('../switch-dhcp');
const R = require('./lib/settings-route');
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'dhcp', path, what, fn);

module.exports = function register(app) {
  // Body: { target }
  R.readRoute(app, '/api/dhcp/status', (s) => dhcp.readDhcp(s));

  // { enabled }
  writeRoute(app, '/api/dhcp/relay', 'DHCP relay turned on or off', (s, b) => dhcp.setRelay(s, !!b.enabled));
  // { ip }
  writeRoute(app, '/api/dhcp/relay-server/add', 'DHCP relay server added', (s, b) => dhcp.addRelayServer(s, b.ip));
  // { ip }
  writeRoute(app, '/api/dhcp/relay-server/remove', 'DHCP relay server removed', (s, b) => dhcp.removeRelayServer(s, b.ip));
  // { vlan, on }
  writeRoute(app, '/api/dhcp/relay-vlan', 'DHCP relay on a VLAN changed', (s, b) => dhcp.setRelayVlan(s, b.vlan, !!b.on));
};
