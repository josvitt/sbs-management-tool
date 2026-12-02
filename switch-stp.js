'use strict';

/**
 * Spanning tree settings over SNMP: the mode, the bridge priority (for the
 * whole switch and per VLAN under PVST; per MSTP instance it is only read)
 * and, per port, the cost, priority, edge (PortFast) and BPDU guard, and
 * under PVST a port's own cost and priority in one VLAN.
 *
 * The health reader (health.js) already shows the running tree; this module
 * reads the settings behind it and writes them.
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101 unless noted):
 *   dot1dStp 1.3.6.1.2.1.17.2: .2 Priority (rw), .16 Version (rw:
 *     stpCompatible 0, rstp 2, mstp 3, pvst 6, rpvst 8), .12-.14 the bridge
 *     max age, hello and forward delay (centiseconds)
 *   dot1dStpPortTable 17.2.15.1 (bridge port): .2 Priority, .4 Enable,
 *     .5 PathCost
 *   dot1dStpExtPortTable 17.2.19.1 (bridge port): .2 AdminEdgePort,
 *     .3 OperEdgePort, .4 AdminPointToPoint, .6 AdminPathCost (0 = auto)
 *   dot1dBasePortTable 17.1.4.1 (bridge port): .2 IfIndex
 *   rldot1dStp V.57.2: .3 Enable, .2 Type, .19 SupportedType, .21 FilterBpdu,
 *     .25 LoopbackGuardEnable; rldot1dStpPortTable .13.1 (bridge port):
 *     .4 FilterBpdu, .7 Role, .9 RestrictedRole, .10 AutoEdgePort,
 *     .12 BpduOperStatus, .13 TcnGuardEnable; rldot1dStpPortBpduGuardTable
 *     .24.1: .1 Enable
 *   rlBrgPvst V.57.9: .1.1 VLAN settings (VLAN; .2 hello, .3 forward delay,
 *     .4 max age, .5 Priority, .6 row status), .3.1 port settings per VLAN
 *     (VLAN, port; .3 PathCost, .4 Priority, .5 row status)
 *   rldot1sMstp V.57.6: .1.1 instances (.12 Priority), .2.1 instance ports
 *     (instance, port; .3 Priority, .12 AdminPathCost)
 */

const snmp = require('net-snmp');
const { getChunk, getScalars, num, truth } = require('./switch-read');
const { setVarbinds, I } = require('./snmp-write');
const { walkColumns, getRows, PRESENT_TYPE } = require('./switch-ports');

const V = '1.3.6.1.4.1.9.6.1.101';
const DOT1D = '1.3.6.1.2.1.17.2';
const STP_PORT = DOT1D + '.15.1';
const STP_EXT = DOT1D + '.19.1';
const BASE_PORT = '1.3.6.1.2.1.17.1.4.1';
const RL_STP = V + '.57.2';
const RL_PORT = RL_STP + '.13.1';
const BPDU_GUARD = RL_STP + '.24.1';
const PVST_VLAN = V + '.57.9.1.1';
const PVST_PORT = V + '.57.9.3.1';
const MSTP_INST = V + '.57.6.1.1';
const MSTP_PORT = V + '.57.6.2.1';

const SCALARS = {
  enable: RL_STP + '.3.0',
  version: DOT1D + '.16.0',
  priority: DOT1D + '.2.0',
  type: RL_STP + '.2.0',
  supportedType: RL_STP + '.19.0',
  filterBpdu: RL_STP + '.21.0',
  loopbackGuard: RL_STP + '.25.0',
  maxAge: DOT1D + '.12.0',
  helloTime: DOT1D + '.13.0',
  forwardDelay: DOT1D + '.14.0',
  pathCostDefault: DOT1D + '.18.0'
};

const MODE = { 0: 'stp', 2: 'rstp', 3: 'mstp', 6: 'pvst', 8: 'rapid-pvst' };
const ROW = { createAndGo: 4, destroy: 6 };
const ROLE = { 1: 'disabled', 2: 'alternate', 3: 'backup', 4: 'root', 5: 'designated', 6: 'master' };
const P2P = { 0: 'on', 1: 'off', 2: 'auto' };

const named = (map, v) => (v == null ? null : (map[Number(v)] || String(v)));

/**
 * The present front-panel Ethernet ports and port channels, by ifIndex,
 * from rlifPresentType (6 Ethernet, 161 port channel). The out-of-band
 * management port (an Ethernet row at 1800 on a C1300) is not bridged.
 */
async function presentBridgePorts(session) {
  return (await walkColumns(session, PRESENT_TYPE.replace(/\.3$/, ''), [3]))
    .map((r) => ({ ifIndex: r.index[0], type: Number(r.cols[3]) }))
    .filter((p) => (p.type === 6 && p.ifIndex < 1000) || p.type === 161)
    .map((p) => p.ifIndex)
    .sort((a, b) => a - b);
}

const byKey = (rows) => new Map(rows.map((r) => [r.key, r.cols]));

/**
 * The settings. Resolves { enabled, mode, priority, timers, ports, vlans,
 * instances }: ports by bridge port with the ifIndex each maps to; vlans and
 * instances carry their own bridge priority and the per-port rows the
 * switch keeps for them.
 */
async function readStp(session) {
  const s = await getScalars(session, SCALARS);
  // Every bridge table on a C1300 carries a row for each possible port (424
  // on a 24-port switch), so the present ports are found first and only
  // their rows are read, with a GET each. A bridge port's number is its
  // ifIndex there; dot1dBasePortIfIndex is read to be sure.
  const present = await presentBridgePorts(session);
  const ifOf = byKey(await getRows(session, BASE_PORT, [2], present));
  const std = await getRows(session, STP_PORT, [2, 4, 5], present);
  // The extended, vendor and BPDU guard tables carry a row for every
  // possible port (424 on a 24-port C1300); only the bridge's own ports are
  // read, with a GET each.
  const keys = std.map((r) => r.key);
  const ext = byKey(await getRows(session, STP_EXT, [2, 3, 4, 6], keys));
  const rl = byKey(await getRows(session, RL_PORT, [4, 7, 9, 10, 12, 13], keys));
  const guard = byKey(await getRows(session, BPDU_GUARD, [1], keys));
  const ports = std.map((r) => {
    const x = ext.get(r.key) || {}, y = rl.get(r.key) || {}, g = guard.get(r.key) || {};
    const ifx = (ifOf.get(r.key) || {})[2];
    return {
      port: r.index[0],
      ifIndex: ifx == null ? null : Number(ifx),
      enabled: truth(r.cols[4]),
      priority: num(r.cols[2]),
      cost: num(r.cols[5]),
      adminCost: num(x[6]),
      edge: truth(x[2]),
      autoEdge: truth(y[10]),
      operEdge: truth(x[3]),
      p2p: named(P2P, x[4]),
      bpduGuard: truth(g[1]),
      rootGuard: truth(y[9]),
      tcnGuard: truth(y[13]),
      filterBpdu: num(y[4]),
      role: named(ROLE, y[7])
    };
  });
  const pvstPorts = await walkColumns(session, PVST_PORT, [3, 4, 5]);
  const vlanRows = await walkColumns(session, PVST_VLAN, [2, 3, 4, 5, 6]);
  // A port can have its own settings in a VLAN that has none of its own.
  for (const p of pvstPorts) {
    if (!vlanRows.some((r) => r.index[0] === p.index[0])) vlanRows.push({ index: [p.index[0]], key: String(p.index[0]), cols: {} });
  }
  vlanRows.sort((x, y) => x.index[0] - y.index[0]);
  const vlans = vlanRows.map((r) => ({
    vlan: r.index[0],
    priority: num(r.cols[5]),
    helloTime: num(r.cols[2]), forwardDelay: num(r.cols[3]), maxAge: num(r.cols[4]),
    rowStatus: num(r.cols[6]),
    ports: pvstPorts.filter((p) => p.index[0] === r.index[0])
      .map((p) => ({ port: p.index[1], cost: num(p.cols[3]), priority: num(p.cols[4]), rowStatus: num(p.cols[5]) }))
  }));
  const mstpPorts = await walkColumns(session, MSTP_PORT, [3, 12]);
  const instances = (await walkColumns(session, MSTP_INST, [12])).map((r) => ({
    instance: r.index[0],
    priority: num(r.cols[12]),
    ports: mstpPorts.filter((p) => p.index[0] === r.index[0])
      .map((p) => ({ port: p.index[1], priority: num(p.cols[3]), adminCost: num(p.cols[12]) }))
  }));
  return {
    enabled: truth(s.enable),
    mode: named(MODE, s.version),
    priority: num(s.priority),
    type: num(s.type),
    supportedType: num(s.supportedType),
    filterBpdu: truth(s.filterBpdu),
    loopbackGuard: truth(s.loopbackGuard),
    pathCostDefault: num(s.pathCostDefault),
    timers: { maxAge: num(s.maxAge), helloTime: num(s.helloTime), forwardDelay: num(s.forwardDelay) },
    ports, vlans, instances
  };
}

// ---- writes ----------------------------------------------------------------
// Each is encoded from the rows the switch made (docs/SWITCH-NOTES.md,
// "Spanning tree"). Nothing here saves the configuration.

const TV = (on) => (on ? 1 : 2);

function checkPort(port) {
  const n = Number(port);
  if (!Number.isInteger(n) || n < 1 || n > 4096) throw new Error('port must be a bridge port number.');
  return n;
}

function checkBridgePriority(priority) {
  const n = Number(priority);
  if (!Number.isInteger(n) || n < 0 || n > 61440 || n % 4096) throw new Error('The bridge priority is 0 to 61440, in steps of 4096.');
  return n;
}

function checkPortPriority(priority) {
  const n = Number(priority);
  if (!Number.isInteger(n) || n < 0 || n > 240 || n % 16) throw new Error('The port priority is 0 to 240, in steps of 16.');
  return n;
}

function checkCost(cost) {
  const n = Number(cost);
  if (!Number.isInteger(n) || n < 0 || n > 200000000) throw new Error('The cost is 0 (automatic) to 200000000.');
  return n;
}

/** Spanning tree on or off for the whole switch. */
async function setEnabled(session, on) {
  await setVarbinds(session, [I(SCALARS.enable, TV(on))]);
  return { enabled: !!on };
}

/** The mode: 'stp', 'rstp', 'mstp', 'pvst' or 'rapid-pvst'. */
async function setMode(session, mode) {
  const v = Object.keys(MODE).find((k) => MODE[k] === mode);
  if (v == null) throw new Error('mode must be stp, rstp, mstp, pvst or rapid-pvst.');
  await setVarbinds(session, [I(SCALARS.version, Number(v))]);
  return { mode };
}

/**
 * The bridge priority for the whole switch (STP, RSTP, and the common
 * instance under MSTP or PVST). Under PVST this is also VLAN 1's priority:
 * the switch shows it as VLAN 1's row in rlBrgPvstVlanTable, which is
 * read-only (probe of 2 Dec 2026, docs/SWITCH-NOTES.md, "Spanning tree").
 */
async function setBridgePriority(session, priority) {
  const n = checkBridgePriority(priority);
  await setVarbinds(session, [I(SCALARS.priority, n)]);
  return { priority: n };
}

function checkVlan(vlan) {
  const n = Number(vlan);
  if (!Number.isInteger(n) || n < 1 || n > 4094) throw new Error('vlan must be 1 to 4094.');
  return n;
}

/**
 * One VLAN's own bridge priority under PVST, or null to go back to the
 * switch's priority. Written as the switch takes it (probes of 2 Dec 2026,
 * docs/SWITCH-NOTES.md): a VLAN with no row gets one made with the
 * priority and createAndGo in one PDU; a VLAN with a row has its priority
 * column set; destroy removes the row. VLAN 1 has no row of its own to
 * write: its priority is the switch's (setBridgePriority).
 */
async function setVlanPriority(session, vlan, priority) {
  const v = checkVlan(vlan);
  const n = priority == null ? null : checkBridgePriority(priority);
  if (v === 1) {
    if (n == null) throw new Error('VLAN 1 uses the switch\'s bridge priority; set that instead.');
    await setBridgePriority(session, n);
    return { vlan: 1, priority: n, viaSwitch: true };
  }
  const col = (c) => PVST_VLAN + '.' + c + '.' + v;
  const has = num((await getScalars(session, { status: col(6) })).status) != null;
  if (n == null) {
    if (has) await setVarbinds(session, [I(col(6), ROW.destroy)]);
    if (num((await getScalars(session, { status: col(6) })).status) != null) throw new Error('The switch kept VLAN ' + v + '\'s own priority.');
    return { vlan: v, priority: null };
  }
  await setVarbinds(session, has ? [I(col(5), n)] : [I(col(5), n), I(col(6), ROW.createAndGo)]);
  const got = num((await getScalars(session, { priority: col(5) })).priority);
  if (got !== n) throw new Error('The switch did not keep VLAN ' + v + '\'s priority (it reads ' + got + ').');
  return { vlan: v, priority: n };
}

/**
 * One port's own cost and priority in one VLAN under PVST, by bridge port
 * (its ifIndex on a C1300), or null to go back to the port's settings.
 * Written as the switch takes it (probe of 2 Dec 2026): a new row is the
 * cost, the priority and createAndGo in one PDU; a row's columns are set in
 * place; destroy removes it. Destroy leaves the port's priority in that
 * VLAN running at the removed value until a reload, so the priority is set
 * back to 128 first. VLAN 1 has no row of its own to write: there the
 * port's own cost and priority apply (setPort).
 */
async function setVlanPort(session, vlan, port, p) {
  const v = checkVlan(vlan);
  const n = checkPort(port);
  if (v === 1) throw new Error('In VLAN 1 a port uses its own cost and priority; change those instead.');
  const col = (c) => PVST_PORT + '.' + c + '.' + v + '.' + n;
  const read = async () => getScalars(session, { cost: col(3), priority: col(4), status: col(5) });
  const was = await read();
  const has = num(was.status) != null;
  if (p == null) {
    if (has) {
      if (num(was.priority) !== 128) await setVarbinds(session, [I(col(4), 128)]);
      await setVarbinds(session, [I(col(5), ROW.destroy)]);
    }
    if (num((await read()).status) != null) throw new Error('The switch kept the port\'s own settings in VLAN ' + v + '.');
    return { vlan: v, port: n, cleared: true };
  }
  const cost = p.cost == null ? null : checkCost(p.cost);
  const pri = p.priority == null ? null : checkPortPriority(p.priority);
  if (cost == null && pri == null) throw new Error('Nothing to change.');
  if (!has) {
    if (cost == null || pri == null) throw new Error('A port\'s first setting in a VLAN needs both the cost and the priority.');
    if (cost === 0) throw new Error('The cost in one VLAN is 1 to 200000000.');
    await setVarbinds(session, [I(col(3), cost), I(col(4), pri), I(col(5), ROW.createAndGo)]);
  } else {
    if (cost === 0) throw new Error('The cost in one VLAN is 1 to 200000000.');
    // One SET each, so a refused column names itself.
    if (cost != null && cost !== num(was.cost)) await setVarbinds(session, [I(col(3), cost)]);
    if (pri != null && pri !== num(was.priority)) await setVarbinds(session, [I(col(4), pri)]);
  }
  const got = await read();
  if ((cost != null && num(got.cost) !== cost) || (pri != null && num(got.priority) !== pri)) {
    throw new Error('The switch did not keep the port\'s settings in VLAN ' + v + ' (cost ' + num(got.cost) + ', priority ' + num(got.priority) + ').');
  }
  return { vlan: v, port: n, cost: num(got.cost), priority: num(got.priority) };
}

/**
 * One port's settings, by bridge port: any of enabled, priority, cost
 * (0 = automatic), edge (PortFast), autoEdge and bpduGuard.
 */
async function setPort(session, port, p) {
  const n = checkPort(port);
  const vbs = [];
  if (p.enabled != null) vbs.push(I(STP_PORT + '.4.' + n, p.enabled ? 1 : 2));
  if (p.priority != null) vbs.push(I(STP_PORT + '.2.' + n, checkPortPriority(p.priority)));
  if (p.cost != null) vbs.push(I(STP_EXT + '.6.' + n, checkCost(p.cost)));
  if (p.edge != null) vbs.push(I(STP_EXT + '.2.' + n, TV(p.edge)));
  if (p.autoEdge != null) vbs.push(I(RL_PORT + '.10.' + n, TV(p.autoEdge)));
  if (p.bpduGuard != null) vbs.push(I(BPDU_GUARD + '.1.' + n, TV(p.bpduGuard)));
  if (!vbs.length) throw new Error('Nothing to change.');
  // One SET each: a refused column then names itself and leaves the others.
  const done = [];
  for (const vb of vbs) {
    try { await setVarbinds(session, [vb]); done.push(vb.oid); }
    catch (e) { e.message = e.message + ' (' + vb.oid + (done.length ? '; already set: ' + done.join(', ') : '') + ')'; throw e; }
  }
  return { port: n, set: p };
}

module.exports = {
  readStp, setEnabled, setMode, setBridgePriority, setVlanPriority, setVlanPort, setPort, SCALARS, MODE, DOT1D, STP_PORT, STP_EXT, BASE_PORT, RL_STP, RL_PORT, BPDU_GUARD,
  PVST_VLAN, PVST_PORT, MSTP_INST, MSTP_PORT
};
