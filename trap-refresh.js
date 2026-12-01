'use strict';

/**
 * Which part of the switch a trap says changed: the one list of trap ->
 * targeted refresh, for the server and the browser alike.
 *
 * A trap is a trigger, never the value. It is UDP with no retransmission and
 * arrives only if the switch is set to send it, so polling stays the source of
 * truth; a trap decides *when* to re-read, and *what*: the tables or panels it
 * concerns, not the whole switch. The collector re-reads that part at once
 * (collector.refresh) and puts it on the snapshot, whether or not a browser is
 * open. The trap stream carries the same answer to each open page (traps.js
 * `annotate`), which joins that one read rather than starting its own.
 *
 * A rule names any of:
 *   tables  - health tables (health.js TABLE_WALKS keys), read as a partial
 *             collection;
 *   portTables - tables with a row per port. When the trap names its port
 *             (an ifIndex varbind, or "gi1/0/2" in its rndErrorDesc text),
 *             only that port's rows are read; otherwise the whole tables.
 *             'interfaces' here is the port's status and speed
 *             (collection.js readPortRows);
 *   modules - server-side panels (module-collection.js keys), or one part
 *             of one ("system.time", module-collection.js PART_READERS);
 *   full    - a full collection now, settings included (a restart, a stack
 *             change: everything on screen may be different).
 * It matches the trap's resolved name; `oids` covers a trap whose name the MIB
 * database may not resolve. The first rule that matches wins.
 *
 * Every notification in the C1200/C1300 MIBs was considered (CISCOSB-traps-mib
 * and the standard MIBs they load). What is not listed changes nothing the app
 * shows, so it only appears in Events: TFTP and copy progress (copy traps fire
 * on the app's own config pulls too, see routes/streams.js), storm control and
 * guard drops (a counter, not a state), table overflows, PPP/IPX/frame relay,
 * OSPF, PIM and VRRP (not on these switches), secure boot and I2C faults, HTTPS
 * client sessions, CDP mismatch reports and IPv6 first-hop security bindings.
 */

const STP_PORT_TABLES = ['interfaces', 'stpPorts', 'stpExtPorts'];
const STP_TABLES = ['pvstInconsistencies', 'stpxInconsistencies'];
const SESSION_TABLES = ['mgmtSessions', 'sshSessions', 'telnetSessions'];
const DOT1X_TABLES = ['dot1xHosts', 'dot1xLocked'];

const RULES = [
  {
    // A restart invalidates everything on screen.
    what: 'restart',
    names: ['coldStart', 'warmStart'],
    oids: ['1.3.6.1.6.3.1.1.5.1', '1.3.6.1.6.3.1.1.5.2'],
    full: true
  },
  {
    // A stack unit joined, left or took over: the ports, the inventory and
    // every table indexed by them change.
    what: 'stack',
    names: ['rlStackStateChange', 'rlStackUnitRemoved', 'rlStackBackupUnitRemoved', 'rlStackControllerSwitchover',
      'rlStackConfigChangedRingChain', 'rlStackLinkChange', 'rlHotSwapTrap'],
    full: true
  },
  {
    // Fans, power supplies and temperature: their alerts are worked out by a
    // full collection, so a partial read would leave the Health checks behind.
    what: 'environment',
    names: ['rlEnvMonFanStateChange', 'rlEnvMonPowerSupplyStateChange', 'rlEnvMonTemperatureRisingAlarm',
      'rlRedundantFanStateChange'],
    full: true
  },
  {
    // The clock: the operational source changed (%TIMEMANAGE-N-CLOCKSRCUPDATE,
    // e.g. RTC to SNTP), a time server was added or removed, the time zone or
    // summer time changed, or the clock was set. Clock and time servers.
    what: 'clock',
    names: ['rlSystemClockUpdate', 'rlSystemClockOperationalSourceChanged', 'rlSystemClockSummerTimeUpdate',
      'rlSystemClockTimeZoneUpdate', 'rlSystemClockSourceListUpdate'],
    oids: ['288', '289', '290', '291', '292'].map((n) => '1.3.6.1.4.1.9.6.1.101.0.' + n),
    // Only the time part: local users and access rules are not read.
    modules: ['system.time']
  },
  {
    // A link went up or down, a port was suspended (errdisable), or an SFP
    // was inserted, removed or lost its signal. (The page re-reads one port
    // for a link trap that names it; this is the switch-wide answer.)
    what: 'link',
    names: ['linkUp', 'linkDown', 'mainLinkUp', 'rlPortSuspended', 'loopbackDetectionPortSuspended',
      'sfpPortPresent', 'sfpPortNotPresent', 'sfpPortLoss', 'sfpPortNotLoss', 'sfpPortNonCompliant'],
    oids: ['1.3.6.1.6.3.1.1.5.3', '1.3.6.1.6.3.1.1.5.4'],
    // linkUp and linkDown bind ifIndex, ifAdminStatus and ifOperStatus; the
    // vendor ones name the port in their text.
    portTables: ['interfaces']
  },
  {
    // Spanning tree: a new root, a topology change, a port that started or
    // stopped forwarding, a loop or BPDU guard that blocked a port, a PVST
    // inconsistency entered or cleared.
    what: 'spanning-tree',
    names: ['newRoot', 'topologyChange', 'rldot1dStpPortStateForwarding', 'rldot1dStpPortStateNotForwarding',
      'stpLoopbackDetection', 'stpLoopbackDetectionResolved', 'bpduGuardPortSuspended',
      'rlBrgPvstInconsistencyEnterStateTrap', 'rlBrgPvstInconsistencyExitStateTrap'],
    oids: ['1.3.6.1.2.1.17.0.1', '1.3.6.1.2.1.17.0.2', '1.3.6.1.6.3.1.2.1.1', '1.3.6.1.6.3.1.2.1.2'],
    // A port's state ("%STP-W-PORTSTATUS: gi1/0/3 of vlan 10: STP status
    // Forwarding", with rldot1dStpTrapVrblifIndex) reads that port's rows;
    // a new root or topology change names no port and reads the tables.
    // (Per-VLAN and per-instance port state is read by a full collection.)
    portTables: STP_PORT_TABLES,
    tables: STP_TABLES
  },
  {
    // PoE: a port's power went on or off, the PSE crossed its usage
    // threshold, a device was refused power or detected, a power fault.
    what: 'poe',
    names: ['pethPsePortOnOffNotification', 'pethMainPowerUsageOnNotification', 'pethMainPowerUsageOffNotification',
      'pseInrushPort', 'pseOverloadPort', 'poePowerNegotiationInfo', 'poePowerNegotiation4Wire', 'poePowerHWFail',
      'poePowerNegotiationExpiredInfo', 'poeNonPOEDetected', 'poePowerPortHWFail', 'poeSSInvalidSignature',
      'poeDSInvalidSignature', 'poeDeniedPower', 'poeBTPortDetectSS', 'poeBTPortDetectDS', 'poeBTPortOnChannel',
      'poeBTPowerDemoted'],
    tables: ['poe', 'poePorts']
  },
  {
    // 802.1X and RADIUS change of authorization: a port or host authorized,
    // refused, logged out or disconnected.
    what: '802.1x',
    names: ['rldot1xPortStatusAuthorizedTrap', 'rldot1xPortStatusUnauthorizedTrap', 'rldot1xSupplicantMacAuthorizedTrap',
      'rldot1xSupplicantMacUnauthorizedTrap', 'rldot1xSupplicantLoggedOutTrap', 'rldot1xSupplicantQuietPeriodTrap',
      'rldot1xSupplicantPortAuthorizedTrap', 'rldot1xSupplicantPortUnauthorizedTrap',
      'rldot1xSupplicantPortAuthenticatedUnauthorizedTrap', 'rldot1xCredentialTrap',
      'rlCoADisconnectSession', 'rlCoADisconnectMultiSession', 'rlCoAReauthenticateSession', 'rlCoABouncePort',
      'rlCoADisablePort'],
    // The sessions are not kept per port, so they are read whole; the port's
    // authorized status is read for the port the text names ("... on port
    // gi1/0/2", "Port gi1/0/2 is Authorized").
    tables: DOT1X_TABLES,
    portTables: ['dot1xPortCfg']
  },
  {
    // A port's 802.1X control mode is no longer auto.
    what: '802.1x-port',
    names: ['rldot1xPortControlModeNotAutoTrap'],
    portTables: ['dot1xPortCfg', 'dot1xHostMode', 'dot1xPortMethod']
  },
  {
    // Management sign-ins: SSH and HTTPS sessions opened or closed, a user
    // locked out, login quiet mode on or off, a failed SNMP authentication.
    what: 'sessions',
    names: ['rlSshConnectionSetupSuccess', 'rlSshConnectionTerminated', 'rlHttpsServerConnectionSetupSuccess',
      'rlHttpsServerConnectionTerminated', 'rlHttpsServerUserAuthenticated', 'rlAAAUserLocked',
      'rlAAAloginQuietModeOn', 'rlAAAloginQuietModeOff', 'authenticationFailure'],
    oids: ['1.3.6.1.6.3.1.1.5.5'],
    tables: SESSION_TABLES
  },
  {
    // Port security locked or unlocked a port: Port features shows the lock.
    what: 'port-security',
    names: ['rlLockPortTrap', 'swIfTablePortLock', 'swIfTablePortUnLock'],
    // Only the lock settings, not the rest of Port features.
    modules: ['ports.security']
  },
  {
    // A port joined or left a port channel.
    what: 'port-channel',
    names: ['rlTrunkPortAddedTrap', 'rlTrunkPortRemovedTrap', 'rlTrunkPortNotCapableTrap'],
    tables: ['lagAgg', 'lagMembers', 'lagPortKey', 'interfaces']
  },
  {
    // A dynamic VLAN or VLAN port came or went (GVRP and the like).
    what: 'vlans',
    names: ['vlanDynVlanAdded', 'vlanDynVlanRemoved', 'vlanDynPortAdded', 'vlanDynPortRemoved',
      'vlanDynamicToStatic', 'vlanStaticToDynamic'],
    tables: ['vlans', 'vlansCurrent']
  },
  {
    // An LLDP neighbour appeared, changed or went away.
    what: 'neighbours',
    names: ['lldpRemTablesChange', 'lldpV2RemTablesChange', 'lldpXMedTopologyChangeDetected'],
    tables: ['lldp']
  },
  {
    // The hardware inventory changed (a module or unit's description).
    what: 'inventory',
    names: ['entConfigChange', 'rlPhysicalDescriptionChanged'],
    tables: ['inventory', 'stack']
  },
  {
    // A firmware image was copied or the image log changed: Reboot and
    // firmware, and the files on flash.
    what: 'firmware',
    names: ['rlCopySWFinished', 'rlCopySWToUnits', 'rlImageLogChanges'],
    modules: ['maint', 'flash']
  }
];

// Names are matched without regard to case (the browser lower-cases them).
const BY_NAME = new Map();
const BY_OID = new Map();
for (const rule of RULES) {
  for (const n of rule.names) BY_NAME.set(n.toLowerCase(), rule);
  for (const o of rule.oids || []) BY_OID.set(o, rule);
}

// The ports a trap is about. ifIndexes from its varbinds: IF-MIB ifIndex (or
// the instance of ifAdminStatus / ifOperStatus / ifDescr) and the vendor
// rldot1dStpTrapVrblifIndex. Port names from the text of rndErrorDesc
// ("%SEC-I-PORTAUTHORIZED: Port gi1/0/2 is Authorized"); the collector turns
// a name into its ifIndex from the interfaces it holds.
const IF_ENTRY = '1.3.6.1.2.1.2.2.1.';
const STP_TRAP_IFINDEX = '1.3.6.1.4.1.9.6.1.101.57.2.';   // rldot1dStpTrapVariable...
const PORT_NAME = /\b((?:gi|te|fa|tw|fo|hu|xe)\d+\/\d+\/\d+|po\d+)\b/gi;

function trapPorts(message) {
  const ifIndexes = new Set();
  const names = new Set();
  for (const vb of (message && message.varbinds) || []) {
    const oid = String(vb.oid || '');
    const name = String(vb.name || '');
    if (oid.startsWith(IF_ENTRY)) {
      const [col, ix] = oid.slice(IF_ENTRY.length).split('.');
      const v = parseInt(vb.value, 10);
      if (col === '1' && Number.isInteger(v) && v > 0) ifIndexes.add(v);
      else if (['1', '2', '7', '8'].includes(col) && /^\d+$/.test(ix || '')) ifIndexes.add(Number(ix));
    } else if (/^rldot1dStpTrapVrblifIndex\b/.test(name) || (oid.startsWith(STP_TRAP_IFINDEX) && /ifIndex/i.test(name))) {
      const v = parseInt(vb.value, 10);
      if (Number.isInteger(v) && v > 0) ifIndexes.add(v);
    } else if (/^rndErrorDesc\b/.test(name) || oid === '1.3.6.1.4.1.9.6.1.101.2.3.1.0') {
      for (const m of String(vb.value || '').matchAll(PORT_NAME)) names.add(m[1].toLowerCase());
    }
  }
  return { ifIndexes: Array.from(ifIndexes), names: Array.from(names) };
}

/**
 * What a trap makes stale, or null when it concerns nothing the app shows.
 * Resolves { what, tables, modules, full, ports, portNames, portTables }:
 * when the trap names its port, `portTables` are read for `ports` (ifIndexes)
 * and `portNames` only; otherwise they are folded into `tables`.
 */
function refreshFor(message) {
  if (!message) return null;
  const name = String(message.name || '').replace(/\.\d+$/, '').toLowerCase();
  const rule = BY_OID.get(String(message.oid || '')) || BY_NAME.get(name);
  if (!rule) return null;
  const portTables = (rule.portTables || []).slice();
  const found = portTables.length ? trapPorts(message) : { ifIndexes: [], names: [] };
  const named = found.ifIndexes.length > 0 || found.names.length > 0;
  return {
    what: rule.what,
    tables: (rule.tables || []).concat(named ? [] : portTables),
    modules: (rule.modules || []).slice(),
    ports: named ? found.ifIndexes : [],
    portNames: named ? found.names : [],
    portTables: named ? portTables : [],
    full: !!rule.full
  };
}

module.exports = { refreshFor, trapPorts, RULES };
