'use strict';

/**
 * Port features (switch-ports.js): PoE settings, port security, storm
 * control, errdisable recovery, LLDP, CDP, EEE, protected ports, UDLD,
 * Green Ethernet, port mirroring and the cable test. Every route that
 * changes the switch passes writeHold(), so the collector is not reading
 * while it writes.
 */

const ports = require('../switch-ports');
const R = require('./lib/settings-route');

// The refusals switch-ports.js words as the operator's mistake (a 400).
const USER_ERROR = /must|cannot|already|is required|is in use|Nothing to change|Name what to send|Unknown|Choose|is not in session|only port in the session|already in the session|is 0 to|is 1 to|is 30 to|There is no|in milliwatts|The test is|loopback check interval|is too long|10 to 25 digits|16 bytes/;
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'ports', path, what, fn, USER_ERROR);

module.exports = function register(app) {
  R.readRoute(app, '/api/ports/status', (s) => ports.readPorts(s));
  // { ifIndex }: one port's error detail and queues, read live
  R.readRoute(app, '/api/ports/errors', (s, b) => ports.readPortErrors(s, b.ifIndex));

  // { group, port, admin?, priority?, limitMw? }
  writeRoute(app, '/api/ports/poe', 'PoE settings changed', (s, b) =>
    ports.setPoe(s, b.group, b.port, { admin: b.admin, priority: b.priority, limitMw: b.limitMw }));
  // { ifIndex, locked?, mode?, maxMacs? }
  writeRoute(app, '/api/ports/security', 'Port security changed', (s, b) =>
    ports.setPortSecurity(s, b.ifIndex, { locked: b.locked, mode: b.mode, maxMacs: b.maxMacs }));
  // { ifIndex, traffic: 'broadcast' | 'multicastAll' | 'unknownUnicast', rate }
  writeRoute(app, '/api/ports/storm', 'Storm control changed', (s, b) => ports.setStorm(s, b.ifIndex, b.traffic, b.rate));
  // { seconds }
  writeRoute(app, '/api/ports/errdisable/interval', 'Errdisable recovery interval set', (s, b) => ports.setErrdisableInterval(s, b.seconds));
  // { cause, on }
  writeRoute(app, '/api/ports/errdisable/cause', 'Errdisable recovery cause changed', (s, b) => ports.setErrdisableCause(s, b.cause, !!b.on));
  // { feature: 'lldp' | 'cdp' | 'eee', on }
  writeRoute(app, '/api/ports/global', 'Port feature turned on or off', (s, b) => ports.setGlobal(s, b.feature, !!b.on));
  // { ifIndex, lldp?: 'txAndRx' | ..., cdp?: bool, eee?: bool }
  writeRoute(app, '/api/ports/discovery', 'Port LLDP, CDP or EEE changed', async (s, b) => {
    const out = {};
    if (b.lldp != null) Object.assign(out, await ports.setLldpPort(s, b.ifIndex, b.lldp));
    if (b.cdp != null) Object.assign(out, await ports.setCdpPort(s, b.ifIndex, !!b.cdp));
    if (b.eee != null) Object.assign(out, await ports.setEeePort(s, b.ifIndex, !!b.eee));
    if (!Object.keys(out).length) throw new Error('Nothing to change.');
    return out;
  });
  // { ifIndex, basic?, dot3?, med? }: lists of LLDP items (switch-ports.js LLDP_TLVS)
  writeRoute(app, '/api/ports/lldp-tlvs', 'What LLDP sends on a port changed', (s, b) => ports.setLldpTlvs(s, b.ifIndex, R.pick(b, ['basic', 'dot3', 'med'])));
  // { ifIndex, kind: 'civic' | 'elin' | 'coordinate', value }: null clears that kind
  writeRoute(app, '/api/ports/lldp-location', 'Phone location on a port changed', (s, b) => ports.setLldpLocation(s, b.ifIndex, b.kind, b.value));
  // { session, dest, sources: [{ ifIndex, direction }] }
  writeRoute(app, '/api/ports/mirror/add', 'Mirroring session added', (s, b) => ports.addMirror(s, b.session, b.dest, b.sources));
  // { session, ifIndex, direction } / { session, ifIndex }
  writeRoute(app, '/api/ports/mirror/source/add', 'Port added to a mirroring session', (s, b) => ports.addMirrorSource(s, b.session, b.ifIndex, b.direction));
  writeRoute(app, '/api/ports/mirror/source/remove', 'Port taken out of a mirroring session', (s, b) => ports.removeMirrorSource(s, b.session, b.ifIndex));
  // { session }
  writeRoute(app, '/api/ports/mirror/remove', 'Mirroring session removed', (s, b) => ports.removeMirror(s, b.session));
  // { on?, intervalSec? }
  writeRoute(app, '/api/ports/loopback', 'Loopback detection changed', (s, b) => ports.setLoopback(s, { on: b.on, intervalSec: b.intervalSec }));
  // { ifIndex, on }
  writeRoute(app, '/api/ports/loopback/port', 'Port loopback detection changed', (s, b) => ports.setLoopbackPort(s, b.ifIndex, !!b.on));
  // { on }: after the next restart
  writeRoute(app, '/api/ports/jumbo', 'Jumbo frames set for the next restart', (s, b) => ports.setJumbo(s, !!b.on));
  // { ifIndex, on }
  writeRoute(app, '/api/ports/protected', 'Protected port changed', (s, b) => ports.setProtectedPort(s, b.ifIndex, !!b.on));
  // { mode?, messageTimeSec? }
  writeRoute(app, '/api/ports/udld', 'UDLD changed', (s, b) => ports.setUdld(s, { mode: b.mode, messageTimeSec: b.messageTimeSec }));
  // { ifIndex, mode: 'normal' | 'aggressive' | 'disabled' | 'default' }
  writeRoute(app, '/api/ports/udld/port', 'Port UDLD changed', (s, b) => ports.setUdldPort(s, b.ifIndex, b.mode));
  // { energyDetect?, shortReach? }
  writeRoute(app, '/api/ports/green', 'Green Ethernet changed', (s, b) => ports.setGreen(s, { energyDetect: b.energyDetect, shortReach: b.shortReach }));
  // { ifIndex, kind: 'energyDetect' | 'shortReach', on }
  writeRoute(app, '/api/ports/green/port', 'Port Green Ethernet changed', (s, b) => ports.setGreenPort(s, b.ifIndex, b.kind, !!b.on));
  // { ifIndex, kind: 'full' | 'length' }
  writeRoute(app, '/api/ports/cable-test', 'Cable test run', (s, b) => ports.cableTest(s, b.ifIndex, b.kind));
};
