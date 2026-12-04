'use strict';

/**
 * Reset buttons: set a counter back to zero, or forget the MAC addresses a
 * port learned. Each is one SET of an action object; the switch keeps no
 * setting, so there is nothing to put back. The read-back is the counter
 * itself, read by the card's reader after the write.
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101), from the MIB; every one
 * answered a GET on .253 (C1300-24MGP-4X, 4.1.9.92) on 4 Dec 2026 with the
 * value shown:
 *   rlInterfaceQueueStatisticsClear V.233.1.0 (InterfaceIndexOrZero, 0 = all
 *     ports): the queue drop counters. Read 0.
 *   rlStormCtrlClearCountersTable V.77.14.1, one row (index 1): .2 traffic
 *     (RlStormCtrlRateLimTrafficType, all 6), .3 the port (ifIndex), set
 *     together. Read traffic 1, port 1.
 *   rlPethPseCountersClear V.108.6.0 (ifIndex, or 0x0FFFFFFF for every PoE
 *     port): the PoE fault counters. Read 268435455.
 *   rlLldpClearPortStatistics V.110.1.1.8.0 (PortList, octet 0 bit 0x80 is
 *     port 1): the LLDP frame counters of the ports given. Read empty.
 *   rlQosDenyAceStatisticsClearIfCounters V.88.44.0 (InterfaceIndexOrZero,
 *     0 = all): the access list deny counters. Read 0.
 *   rlIfClearPortMacAddresses V.54.17.0 (InterfaceIndexOrZero): the
 *     dynamic MAC addresses of a port (on a secure port, its secure ones).
 *     Read 0.
 */

const { setVarbinds, checkIfIndex, I, OCT } = require('./snmp-write');
const { encodePortList } = require('./switch-phonepower');

const V = '1.3.6.1.4.1.9.6.1.101';
const OID = {
  queues: V + '.233.1.0',
  stormTraffic: V + '.77.14.1.2.1',
  stormPort: V + '.77.14.1.3.1',
  poe: V + '.108.6.0',
  lldp: V + '.110.1.1.8.0',
  aclDenies: V + '.88.44.0',
  macs: V + '.54.17.0'
};
const POE_ALL = 0x0FFFFFFF;
const STORM_ALL_TRAFFIC = 6;

// A port's ifIndex, or 0 for every port where the object allows it.
function port(ifx, allOk) {
  if ((ifx === 0 || ifx === '0' || ifx == null) && allOk) return 0;
  return checkIfIndex(ifx);
}

/**
 * Clear one kind of counter. what: 'queues' | 'storm' | 'poe' | 'lldp' |
 * 'aclDenies'; ifIndex: one port, or 0 / null for every port (storm and
 * LLDP take a list: ports).
 */
async function clearCounters(session, what, opts) {
  const o = opts || {};
  switch (what) {
    case 'queues': await setVarbinds(session, [I(OID.queues, port(o.ifIndex, true))]); break;
    case 'aclDenies': await setVarbinds(session, [I(OID.aclDenies, port(o.ifIndex, true))]); break;
    case 'poe': {
      const p = port(o.ifIndex, true);
      await setVarbinds(session, [I(OID.poe, p === 0 ? POE_ALL : p)]);
      break;
    }
    case 'storm': {
      // One port at a time, every traffic kind: the row has no "all ports".
      const ports = (o.ports || [o.ifIndex]).map((x) => port(x, false));
      if (!ports.length) throw new Error('Name the ports to clear.');
      for (const p of ports) await setVarbinds(session, [I(OID.stormTraffic, STORM_ALL_TRAFFIC), I(OID.stormPort, p)]);
      break;
    }
    case 'lldp': {
      const ports = (o.ports || [o.ifIndex]).map((x) => port(x, false));
      if (!ports.length) throw new Error('Name the ports to clear.');
      await setVarbinds(session, [OCT(OID.lldp, encodePortList(ports))]);
      break;
    }
    default: throw new Error('what must be queues, storm, poe, lldp or aclDenies.');
  }
  return { cleared: what };
}

/** Forget the MAC addresses one port learned. */
async function clearPortMacs(session, ifIndex) {
  const p = port(ifIndex, false);
  await setVarbinds(session, [I(OID.macs, p)]);
  return { cleared: 'macs', ifIndex: p };
}

module.exports = { clearCounters, clearPortMacs, OID, POE_ALL };
