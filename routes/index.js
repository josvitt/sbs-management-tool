'use strict';

/**
 * Every HTTP route and the WebSocket, registered on the app in one place.
 * server.js calls it; the API contract test (test/api-contract.test.js)
 * calls it too, to list every route the app serves and compare the list with
 * api/openapi.json. The order is the order they were always registered in.
 *
 * deps: { updater, wss } - the updater (updater.js create()) and the
 * WebSocketServer the terminal uses.
 */
module.exports = function registerRoutes(app, deps) {
  require('./snmp')(app);
  require('./snmp-config')(app);
  require('./config')(app);
  require('./opc')(app);
  require('./aaa')(app);
  require('./flash')(app);
  require('./maint')(app);
  require('./system')(app);
  require('./port-features')(app);
  require('./stp-settings')(app);
  require('./security-settings')(app);
  require('./ipv6-settings')(app);
  require('./qos-settings')(app);
  require('./dhcp-settings')(app);
  require('./traffic-monitor')(app);
  require('./switch-logs')(app);
  require('./watch')(app);
  require('./access')(app);
  require('./phonepower')(app);
  require('./neighbours')(app);
  require('./clear')(app);
  require('./diag')(app);
  require('./monitoring')(app);
  require('./state')(app);
  require('./streams')(app);
  require('./ports')(app);
  require('./layouts')(app);
  require('./checks')(app);
  require('./health')(app);
  require('./update')(app, deps.updater);
  require('./terminal')(app, deps.wss);
};
