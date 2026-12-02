'use strict';

/**
 * RMON and sFlow (switch-monitor.js). Every route that changes the switch
 * passes writeHold(), so the collector is not reading while it writes.
 */

const mon = require('../switch-monitor');
const R = require('./lib/settings-route');

// The refusals switch-monitor.js words as the operator's mistake (a 400).
const USER_ERROR = /must|is required|Nothing to change| is -?\d+ to |There is no|Unknown object|is not set up|Choose|no free/;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'monitor', path, what, fn, USER_ERROR);

module.exports = function register(app) {
  R.readRoute(app, '/api/monitor/status', (s) => mon.readMonitor(s));
  // { index }: one history row's samples, newest first.
  R.readRoute(app, '/api/monitor/history/samples', (s, b) => mon.readHistory(s, b.index));

  // { variable, intervalSec, sampleType, rising, falling, action, description }
  writeRoute(app, '/api/monitor/alarm/add', 'RMON alarm added', (s, b) => mon.addAlarm(s, b));
  // { index }
  writeRoute(app, '/api/monitor/alarm/remove', 'RMON alarm removed', (s, b) => mon.removeAlarm(s, b.index));
  // { ifIndex, intervalSec, buckets }
  writeRoute(app, '/api/monitor/history/add', 'RMON port history added', (s, b) => mon.addHistory(s, b));
  // { index }
  writeRoute(app, '/api/monitor/history/remove', 'RMON port history removed', (s, b) => mon.removeHistory(s, b.index));
  // { index, address, port, maxDatagram }
  writeRoute(app, '/api/monitor/sflow/receiver', 'sFlow collector set', (s, b) => mon.setReceiver(s, b));
  // { index }
  writeRoute(app, '/api/monitor/sflow/receiver/remove', 'sFlow collector removed', (s, b) => mon.removeReceiver(s, b.index));
  // { ifIndexes, receiver, rate, intervalSec }
  writeRoute(app, '/api/monitor/sflow/port', 'sFlow sampling set', (s, b) => mon.setPortSampling(s, b));
  // { ifIndex }
  writeRoute(app, '/api/monitor/sflow/port/stop', 'sFlow sampling stopped', (s, b) => mon.stopPortSampling(s, b.ifIndex));
};
