'use strict';

/**
 * Neighbour checks (switch-neighbours.js): read-only, so no write route.
 */

const nb = require('../switch-neighbours');
const R = require('./lib/settings-route');

module.exports = function register(app) {
  R.readRoute(app, '/api/neighbours/status', (s) => nb.readNeighbours(s));
};
