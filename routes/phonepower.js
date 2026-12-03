'use strict';

/**
 * Phones and power (switch-phonepower.js): the switch-wide PoE settings and
 * the LLDP-MED network policies. Every route that changes the switch passes
 * writeHold(), so the collector is not reading while it writes.
 */

const pp = require('../switch-phonepower');
const R = require('./lib/settings-route');

// The refusals switch-phonepower.js words as the operator's mistake (a 400).
const USER_ERROR = /must be|turned off|is \d+ to \d+|already exists|does not exist|Nothing to change/;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'phonepower', path, what, fn, USER_ERROR);
const POLICY = ['number', 'app', 'vlan', 'priority', 'dscp', 'tagged', 'ports'];

module.exports = function register(app) {
  R.readRoute(app, '/api/phonepower/status', (s) => pp.readPhonePower(s));

  // { group?, mode?: 'port' | 'class' | 'max', legacy?, thresholdPct? }
  writeRoute(app, '/api/phonepower/poe', 'PoE settings set', (s, b) => pp.setPoeMain(s, b.group, R.pick(b, ['mode', 'legacy', 'thresholdPct'])));
  // { auto }
  writeRoute(app, '/api/phonepower/voice-auto', 'Voice policy mode set', (s, b) => pp.setVoiceAuto(s, !!b.auto));
  // { number, app, vlan, priority, dscp, tagged, ports: [ifIndex] }
  writeRoute(app, '/api/phonepower/policy', 'Network policy made', (s, b) => pp.addPolicy(s, R.pick(b, POLICY)));
  writeRoute(app, '/api/phonepower/policy/change', 'Network policy changed', (s, b) => pp.changePolicy(s, R.pick(b, POLICY)));
  // { number }
  writeRoute(app, '/api/phonepower/policy/delete', 'Network policy deleted', (s, b) => pp.deletePolicy(s, b.number));
};
