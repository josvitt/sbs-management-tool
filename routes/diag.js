'use strict';

/**
 * Ping and traceroute run from the switch (switch-diag.js). Starting or
 * removing one is a SET, so those routes pass writeHold() like every other
 * write; nothing they touch is configuration.
 *
 * A traceroute runs on the switch while the page reads it. The page removes
 * it when it is done or abandoned; should the page go away first, the
 * server removes it TRACE_CLEANUP_MS after it started.
 */

const diag = require('../switch-diag');
const log = require('../logger');
const R = require('./lib/settings-route');

const USER_ERROR = /must|is required|already running|is \d+ to \d+|no longer on the switch/;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'diag', path, what, fn, USER_ERROR);

const TRACE_CLEANUP_MS = Number(process.env.TRACE_CLEANUP_MS) || 3 * 60 * 1000;
const cleanups = new Map();   // test -> timer

function cleanUpLater(target, test) {
  const timer = setTimeout(() => {
    cleanups.delete(test);
    R.withSession(target, (s) => diag.stopTrace(s, test))
      .then(() => log.info('diag', 'Removed a traceroute the page left behind', { host: target.host, test }))
      .catch(() => {});
  }, TRACE_CLEANUP_MS);
  if (timer.unref) timer.unref();
  cleanups.set(test, timer);
}

module.exports = function register(app) {
  // { address, count?, timeoutMs? }
  writeRoute(app, '/api/diag/ping', 'Ping run from the switch', (s, b) => diag.ping(s, b.address, { count: b.count, timeoutMs: b.timeoutMs }));

  // { address, maxHops? } -> { test, ... }
  writeRoute(app, '/api/diag/traceroute/start', 'Traceroute started from the switch', async (s, b) => {
    const r = await diag.startTrace(s, b.address, { maxHops: b.maxHops });
    cleanUpLater(b.target, r.test);
    return r;
  });
  // { test } -> { done, reached, hops }
  R.readRoute(app, '/api/diag/traceroute/read', (s, b) => diag.readTrace(s, b.test));
  // { test }
  writeRoute(app, '/api/diag/traceroute/stop', 'Traceroute removed from the switch', async (s, b) => {
    const r = await diag.stopTrace(s, b.test);
    clearTimeout(cleanups.get(r.test));
    cleanups.delete(r.test);
    return r;
  });
};
