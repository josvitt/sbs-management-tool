'use strict';

/**
 * Reset buttons (switch-clear.js): set counters back to zero, and forget a
 * port's learned MAC addresses. Each passes writeHold(), so the collector
 * is not reading while the switch clears.
 */

const clr = require('../switch-clear');
const R = require('./lib/settings-route');

const USER_ERROR = /must be|Name the ports/;

module.exports = function register(app) {
  // { what: 'queues' | 'storm' | 'poe' | 'lldp' | 'aclDenies', ifIndex?, ports? }
  R.writeRoute(app, 'clear', '/api/clear/counters', 'Counters cleared', (s, b) => clr.clearCounters(s, b.what, R.pick(b, ['ifIndex', 'ports'])), USER_ERROR);
  // { ifIndex }
  R.writeRoute(app, 'clear', '/api/clear/macs', 'MAC addresses cleared', (s, b) => clr.clearPortMacs(s, b.ifIndex), USER_ERROR);
};
