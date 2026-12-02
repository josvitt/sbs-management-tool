'use strict';

/**
 * Ping and traceroute run from the switch (switch-diag.js). Starting one is
 * a SET, so each route passes writeHold() like every other write; nothing
 * it touches is configuration.
 */

const diag = require('../switch-diag');
const R = require('./lib/settings-route');

const USER_ERROR = /must|is required|already running|is \d+ to \d+/;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'diag', path, what, fn, USER_ERROR);

module.exports = function register(app) {
  // { address, count?, timeoutMs? }
  writeRoute(app, '/api/diag/ping', 'Ping run from the switch', (s, b) => diag.ping(s, b.address, { count: b.count, timeoutMs: b.timeoutMs }));
};
