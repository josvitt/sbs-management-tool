'use strict';

/**
 * The switch's own log and failed sign-ins (switch-logs.js). The level
 * write passes writeHold(), so the collector is not reading while it writes.
 */

const logs = require('../switch-logs');
const R = require('./lib/settings-route');

const USER_ERROR = /must be one of|Nothing to change/;

module.exports = function register(app) {
  R.readRoute(app, '/api/logs/status', (s) => logs.readLogs(s));
  // { buffer?, flash? }: 'emergency' .. 'debug', or 'off'
  R.writeRoute(app, 'logs', '/api/logs/levels', 'Switch log levels set', (s, b) => logs.setLevels(s, R.pick(b, ['buffer', 'flash'])), USER_ERROR);
};
