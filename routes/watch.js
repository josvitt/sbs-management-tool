'use strict';

/**
 * Drops and hardware use (switch-watch.js): read-only, so no write route.
 */

const watch = require('../switch-watch');
const R = require('./lib/settings-route');

module.exports = function register(app) {
  R.readRoute(app, '/api/watch/status', (s) => watch.readWatch(s));
};
