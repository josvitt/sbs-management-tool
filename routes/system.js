'use strict';

/**
 * System settings (switch-system.js): clock, SNTP servers, local users and
 * management access. Every route that changes the switch passes
 * writeHold(), so the collector is not reading while it writes.
 */

const sys = require('../switch-system');
const mgmtAcl = require('../switch-mgmt-acl');
const { localAddressFor } = require('../config-fetch');
const R = require('./lib/settings-route');

// The refusals switch-system.js words as the operator's mistake (a 400).
const USER_ERROR = /must|is shown only|cannot|already|only admin|would leave|not a valid|not supported|Enter a|no user called|turned down|is not a time server|stop this app|is the list in use|has no rule|no list called|could not work out its own address/;

// This app's own address towards the switch, for the management list's
// lock-out guard. Null when it cannot be worked out (the guard then refuses
// to change the list in use).
const appAddress = (b) => localAddressFor(b.target && b.target.host).catch(() => null);
const writeRoute = (app, path, what, fn) => R.writeRoute(app, 'system', path, what, fn, USER_ERROR);

module.exports = function register(app) {
  R.readRoute(app, '/api/system/status', (s) => sys.readSystem(s));

  // { offset: '+01:00', code: 'CET' }
  writeRoute(app, '/api/system/timezone', 'Time zone set', (s, b) => sys.setTimeZone(s, b.offset, b.code));
  // { on, preset: 'eu' | 'usa' } or { on, start, end, offsetMin, code }
  writeRoute(app, '/api/system/summer-time', 'Summer time set', (s, b) =>
    sys.setSummerTime(s, { on: !!b.on, preset: b.preset, start: b.start, end: b.end, offsetMin: b.offsetMin, code: b.code }));
  // { on: true }
  writeRoute(app, '/api/system/sntp', 'SNTP turned on or off', (s, b) => sys.setSntp(s, !!b.on));
  // { address: '192.0.2.1' | 'pool.ntp.org' }
  writeRoute(app, '/api/system/sntp/server/add', 'Time server added', (s, b) => sys.addSntpServer(s, b.address));
  writeRoute(app, '/api/system/sntp/server/delete', 'Time server removed', (s, b) => sys.removeSntpServer(s, b.address));
  // { local: 'YYYY-MM-DD hh:mm:ss' }
  writeRoute(app, '/api/system/clock', 'Clock set', (s, b) => sys.setClock(s, b.local));
  // { name, privilege }
  writeRoute(app, '/api/system/user/privilege', 'Local user privilege changed', (s, b) => sys.setUserPrivilege(s, b.name, b.privilege));
  writeRoute(app, '/api/system/user/delete', 'Local user deleted', (s, b) => sys.deleteUser(s, b.name));
  // { name, password, privilege }. The password is never logged: the log
  // line carries only what these return.
  writeRoute(app, '/api/system/user/add', 'Local user added', (s, b) => sys.addUser(s, b.name, b.password, b.privilege));
  // { name, password }
  writeRoute(app, '/api/system/user/password', 'Local user password changed', (s, b) => sys.setUserPassword(s, b.name, b.password));
  // { service: 'ssh' | 'telnet' | 'https' | 'http', on }
  writeRoute(app, '/api/system/service', 'Management service turned on or off', (s, b) => sys.setService(s, b.service, !!b.on));
  // { what: 'config' | 'firmware', on } ('pnp' is refused: shown only)
  writeRoute(app, '/api/system/auto-provision', 'Auto-provisioning turned on or off', (s, b) => sys.setAutoProvision(s, b.what, !!b.on));
  // Management access list. { list, rule: { action, service, address ('192.0.2.0/24'), portIfIndex, priority? } }
  writeRoute(app, '/api/system/mgmt-acl/rule/add', 'Management access rule added',
    async (s, b) => mgmtAcl.addRule(s, b.list, b.rule, await appAddress(b)));
  // { list, priority }
  writeRoute(app, '/api/system/mgmt-acl/rule/delete', 'Management access rule removed',
    async (s, b) => mgmtAcl.deleteRule(s, b.list, b.priority, await appAddress(b)));
  // { list } ('' for none)
  writeRoute(app, '/api/system/mgmt-acl/active', 'Management access list put in use or out of use',
    async (s, b) => mgmtAcl.setActiveList(s, b.list, await appAddress(b)));
  // { list }
  writeRoute(app, '/api/system/mgmt-acl/list/delete', 'Management access list deleted', (s, b) => mgmtAcl.deleteList(s, b.list));
};
