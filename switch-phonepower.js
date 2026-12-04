'use strict';

/**
 * Phones and power over SNMP: the switch-wide PoE settings and the LLDP-MED
 * network policies a switch advertises to phones (which VLAN, priority and
 * DSCP to use for voice, video and so on).
 *
 * Objects (vendor root V = 1.3.6.1.4.1.9.6.1.101):
 *   CISCOSB-POE-MIB, rlPethMainPseTable V.108.2.1 (index: PSE group):
 *     .4 HwType (nonPoe 4 on a group with no PoE), .5 PowerGuardBand (W),
 *     .6 PowerManagementMode (portlimit 0, classlimit 5, maxlimit 6),
 *     .7 disconnectMethod (lowestpriority 0, nextport 1), .8 TemperatureSensor
 *     (°C, 32767 n/a, ro), .9 InrushTestEnabled and .10 LegacyDisabled
 *     (both enabled 0, disabled 1)
 *   POWER-ETHERNET-MIB, pethMainPseTable 1.3.6.1.2.1.105.1.3.1.1 (index:
 *     group): .2 Power (W), .3 OperStatus (on 1, off 2, faulty 3), .4
 *     ConsumptionPower (W), .5 UsageThreshold (1..99 %, rw: the switch sends
 *     a notice when use passes it)
 *   CISCOSB-LLDP-MIB:
 *     rlLldpXMedLocMediaPolicyContainerTable V.110.1.2.1.1 (index: policy
 *       number; the MIB says 1..32768, the switch takes 1..32): .2 AppType, .3 VlanID (0..4095), .4 Priority
 *       (0..7), .5 Dscp (0..63), .6 Unknown, .7 Tagged (TruthValue), .8
 *       Ports (PortList), .9 RowStatus
 *     rlLldpXMedNetPolVoiceUpdateMode V.110.1.2.2.0 (manual 0, auto 1: the
 *       voice policy follows the voice VLAN)
 *   LLDP-EXT-MED-MIB, lldpXMedLocMediaPolicyTable
 *     1.0.8802.1.1.2.1.5.1.1.2.1.1 (index: port, app type as a 2-octet BITS
 *     string): .2 VlanID, .3 Priority, .4 Dscp, .5 Unknown, .6 Tagged. What
 *     each port advertises now.
 *
 * Read on 192.168.98.253 (C1300-24MGP-4X, 4.1.9.92), 3 Dec 2026: PoE group 1
 * is poeBT, 375 W, 13 W in use, threshold 95 %, class limit, next-port
 * disconnect, legacy and inrush test enabled, 49 °C; groups 2 to 8 nonPoe.
 * Voice update mode auto; the container table empty; ports 23 and 24
 * advertise voice on VLAN 11, priority 5, DSCP 46, tagged.
 *
 * Live on .253 the same day: policy 32768 was refused in every form (the
 * CLI's range is 1 to 32), and Cisco's notes say a voice policy cannot be
 * made by hand while the voice update mode is auto. Both are checked here
 * before any SET.
 */

const snmp = require('net-snmp');
const { getScalars, num, truth } = require('./switch-read');
const { walkColumns } = require('./switch-ports');
const { setVarbinds, tryForms, I, OCT, ROW } = require('./snmp-write');
const { boundedWalkRaw } = require('./snmp-core');

const V = '1.3.6.1.4.1.9.6.1.101';
const RL_PSE = V + '.108.2.1';
const PSE = '1.3.6.1.2.1.105.1.3.1.1';
const MED = V + '.110.1.2';
const MED_POLICY = MED + '.1.1';
const MED_VOICE_MODE = MED + '.2.0';
const MED_ADVERTISED = '1.0.8802.1.1.2.1.5.1.1.2.1.1';

const POE_MODE = { 0: 'port', 5: 'class', 6: 'max' };
const DISCONNECT = { 0: 'lowest-priority', 1: 'next-port' };
const PSE_OPER = { 1: 'on', 2: 'off', 3: 'faulty' };
const NON_POE = 4;
const APPS = { voice: 1, voiceSignaling: 2, guestVoice: 3, guestVoiceSignaling: 4, softPhoneVoice: 5,
  videoconferencing: 6, streamingVideo: 7, videoSignaling: 8 };
const APP_OF = Object.fromEntries(Object.entries(APPS).map(([k, v]) => [v, k]));
const MAX_PORT = 4096;
// The CLI's range (lldp med network-policy 1-32); the MIB's PolicyNumber says 1..32768.
const MAX_POLICY = 32;

const nameOf = (map, v) => (v == null ? null : (map[Number(v)] || null));
const keyOf = (map, name) => {
  const k = Object.keys(map).find((x) => map[x] === name);
  return k == null ? null : Number(k);
};

/** Ports as a PortList: octet 0 bit 0x80 is port 1. Ports come back sorted. */
function encodePortList(ports) {
  const list = Array.from(new Set((ports || []).map(Number))).sort((a, b) => a - b);
  for (const p of list) if (!Number.isInteger(p) || p < 1 || p > MAX_PORT) throw new Error('A port must be 1 to ' + MAX_PORT + '.');
  const buf = Buffer.alloc(list.length ? Math.floor((list[list.length - 1] - 1) / 8) + 1 : 0);
  for (const p of list) buf[Math.floor((p - 1) / 8)] |= 0x80 >> ((p - 1) % 8);
  return buf;
}
function decodePortList(buf) {
  const out = [];
  if (!Buffer.isBuffer(buf)) return out;
  buf.forEach((b, i) => { for (let bit = 0; bit < 8; bit++) if (b & (0x80 >> bit)) out.push(i * 8 + bit + 1); });
  return out;
}
/** A BITS index (length, then octets) as the app names whose bits are set. */
function appsOfBits(octets) {
  const out = [];
  octets.forEach((b, i) => { for (let bit = 0; bit < 8; bit++) if (b & (0x80 >> bit)) out.push(APP_OF[i * 8 + bit] || 'unknown'); });
  return out;
}

// ---- Reads ----

/** The PoE groups that have PoE, with their switch-wide settings and use. */
async function readPoeMain(session) {
  const rl = await walkColumns(session, RL_PSE, [4, 5, 6, 7, 8, 9, 10]);
  const std = new Map((await walkColumns(session, PSE, [2, 3, 4, 5]).catch(() => [])).map((r) => [r.key, r.cols]));
  return rl.filter((r) => r.cols[4] != null && Number(r.cols[4]) !== NON_POE).map((r) => {
    const c = r.cols, x = std.get(r.key) || {};
    const temp = num(c[8]);
    return {
      group: r.index[0],
      mode: nameOf(POE_MODE, c[6]),
      disconnect: nameOf(DISCONNECT, c[7]),
      legacy: c[10] == null ? null : Number(c[10]) === 0,
      inrushTest: c[9] == null ? null : Number(c[9]) === 0,
      guardBandW: num(c[5]),
      temperatureC: temp === 32767 ? null : temp,
      powerW: num(x[2]),
      status: nameOf(PSE_OPER, x[3]),
      usedW: num(x[4]),
      thresholdPct: num(x[5])
    };
  });
}

/** The network policies made on the switch, by number. */
async function readPolicies(session) {
  const rows = await walkColumns(session, MED_POLICY, [2, 3, 4, 5, 6, 7, 9]);
  // The port lists walked raw: a walk's printable-text check would turn some into text.
  const raw = await boundedWalkRaw(session, MED_POLICY + '.8').catch(() => []);
  const ports = new Map();
  for (const vb of raw || []) {
    if (!vb || snmp.isVarbindError(vb) || !String(vb.oid).startsWith(MED_POLICY + '.8.')) continue;
    ports.set(vb.oid.slice(MED_POLICY.length + 3), decodePortList(Buffer.isBuffer(vb.value) ? vb.value : Buffer.alloc(0)));
  }
  return rows.map((r) => ({
    number: r.index[0],
    app: nameOf(APP_OF, r.cols[2]),
    vlan: num(r.cols[3]),
    priority: num(r.cols[4]),
    dscp: num(r.cols[5]),
    unknown: truth(r.cols[6]),
    tagged: truth(r.cols[7]),
    active: r.cols[9] == null ? null : Number(r.cols[9]) === ROW.active,
    ports: ports.get(r.key) || []
  }));
}

/** What each port advertises now, one entry per port and app. */
async function readAdvertised(session) {
  const rows = await walkColumns(session, MED_ADVERTISED, [2, 3, 4, 5, 6]);
  const out = [];
  for (const r of rows) {
    const [port, len, ...octets] = r.index;
    if (octets.length !== len) continue;
    for (const app of appsOfBits(octets)) {
      out.push({ port, app, vlan: num(r.cols[2]), priority: num(r.cols[3]), dscp: num(r.cols[4]),
        unknown: truth(r.cols[5]), tagged: truth(r.cols[6]) });
    }
  }
  return out;
}

/**
 * Everything the PoE settings and Phone network policies cards show. A part
 * the switch does not answer is null or empty, never an error for the whole read.
 */
async function readPhonePower(session) {
  const safe = (p, empty) => p.catch(() => empty);
  const s = await getScalars(session, { voiceMode: MED_VOICE_MODE }).catch(() => ({}));
  return {
    poe: await safe(readPoeMain(session), []),
    voiceAuto: s.voiceMode == null ? null : Number(s.voiceMode) === 1,
    policies: await safe(readPolicies(session), []),
    advertised: await safe(readAdvertised(session), [])
  };
}

// ---- Writes ----

function wholeIn(v, lo, hi, what) {
  const n = Number(v);
  if (!Number.isInteger(n) || n < lo || n > hi) throw new Error(what + ' is ' + lo + ' to ' + hi + '.');
  return n;
}

/**
 * The switch-wide PoE settings of one group. p has any of mode ('port',
 * 'class', 'max'), legacy (bool: detect pre-standard devices) and
 * thresholdPct (1..99). The read-back decides.
 */
async function setPoeMain(session, group, p) {
  const g = wholeIn(group == null ? 1 : group, 1, 8, 'The PoE group');
  const vbs = [];
  const want = {};
  if (p.mode != null) {
    const v = keyOf(POE_MODE, p.mode);
    if (v == null) throw new Error('mode must be port, class or max.');
    vbs.push(I(RL_PSE + '.6.' + g, v));
    want.mode = p.mode;
  }
  if (p.legacy != null) {
    vbs.push(I(RL_PSE + '.10.' + g, p.legacy ? 0 : 1));
    want.legacy = !!p.legacy;
  }
  if (p.thresholdPct != null) {
    vbs.push(I(PSE + '.5.' + g, wholeIn(p.thresholdPct, 1, 99, 'The usage threshold')));
    want.thresholdPct = Number(p.thresholdPct);
  }
  if (!vbs.length) throw new Error('Nothing to change.');
  const r = await tryForms(session, [
    ['one PDU', [vbs]],
    ['one setting a SET', vbs.map((vb) => [vb])]
  ], async () => {
    const now = (await readPoeMain(session)).find((x) => x.group === g) || {};
    return Object.keys(want).every((k) => now[k] === want[k]);
  });
  return Object.assign({ group: g }, want, r);
}

/** Voice policy follows the voice VLAN (auto) or only the policies made here (manual). */
async function setVoiceAuto(session, auto) {
  await setVarbinds(session, [I(MED_VOICE_MODE, auto ? 1 : 0)]);
  const s = await getScalars(session, { voiceMode: MED_VOICE_MODE });
  const now = s.voiceMode == null ? null : Number(s.voiceMode) === 1;
  if (now !== !!auto) throw new Error('The switch took the change but reads back ' + (now ? 'auto' : 'manual') + '.');
  return { voiceAuto: now };
}

function checkPolicy(p) {
  const o = p || {};
  const number = wholeIn(o.number, 1, MAX_POLICY, 'The policy number');
  if (!Object.hasOwn(APPS, o.app)) throw new Error('app must be one of ' + Object.keys(APPS).join(', ') + '.');
  return {
    number,
    app: o.app,
    vlan: wholeIn(o.vlan == null ? 0 : o.vlan, 0, 4094, 'The VLAN'),
    priority: wholeIn(o.priority == null ? 0 : o.priority, 0, 7, 'The priority'),
    dscp: wholeIn(o.dscp == null ? 0 : o.dscp, 0, 63, 'The DSCP value'),
    tagged: !!o.tagged,
    ports: Array.from(new Set((o.ports || []).map(Number))).sort((a, b) => a - b)
  };
}
// A voice policy made by hand is refused while the voice policy follows the
// voice VLAN (Cisco: "you cannot manually configure a voice network policy").
async function checkVoiceManual(session, x) {
  if (x.app !== 'voice') return;
  const s = await getScalars(session, { voiceMode: MED_VOICE_MODE }).catch(() => ({}));
  if (Number(s.voiceMode) === 1) throw new Error('A voice policy must be made with the voice policy from the voice VLAN turned off.');
}
const TV = (b) => (b ? 1 : 2);
function policyColumns(x) {
  const c = (n, v) => I(MED_POLICY + '.' + n + '.' + x.number, v);
  return [c(2, APPS[x.app]), c(3, x.vlan), c(4, x.priority), c(5, x.dscp), c(7, TV(x.tagged)),
    OCT(MED_POLICY + '.8.' + x.number, encodePortList(x.ports))];
}
const samePolicy = (now, x) => !!now && now.app === x.app && now.vlan === x.vlan && now.priority === x.priority &&
  now.dscp === x.dscp && now.tagged === x.tagged && now.active !== false &&
  now.ports.length === x.ports.length && now.ports.every((p, i) => p === x.ports[i]);

/**
 * Make a network policy: { number, app, vlan, priority, dscp, tagged, ports }.
 * The MIB's way first (every column and createAndGo in one PDU), then
 * createAndWait, the columns and active. The read-back decides; a form that
 * fails is destroyed before the next.
 */
async function addPolicy(session, p) {
  const x = checkPolicy(p);
  await checkVoiceManual(session, x);
  const rs = (v) => I(MED_POLICY + '.9.' + x.number, v);
  const existing = (await readPolicies(session)).find((q) => q.number === x.number);
  if (existing) throw new Error('Policy ' + x.number + ' already exists.');
  const cols = policyColumns(x);
  const r = await tryForms(session, [
    ['createAndGo with every column', [cols.concat([rs(ROW.createAndGo)])]],
    ['createAndWait, the columns, then active', [[rs(ROW.createAndWait)], cols, [rs(ROW.active)]]],
    ['createAndGo, then the columns', [[rs(ROW.createAndGo)], cols]]
  ], async () => samePolicy((await readPolicies(session)).find((q) => q.number === x.number), x), [rs(ROW.destroy)]);
  return Object.assign({ policy: x }, r);
}

/**
 * Change a policy's values or ports. Live on .253 an active row on a port
 * refused a SET of its columns, even to the same values, in one PDU and
 * with notInService first (genErr), and took it with its ports taken off
 * first: so for a policy on a port that form goes first. The read-back decides.
 */
async function changePolicy(session, p) {
  const x = checkPolicy(p);
  await checkVoiceManual(session, x);
  const before = (await readPolicies(session)).find((q) => q.number === x.number);
  if (!before) throw new Error('Policy ' + x.number + ' does not exist.');
  const rs = (v) => I(MED_POLICY + '.9.' + x.number, v);
  const noPorts = OCT(MED_POLICY + '.8.' + x.number, Buffer.alloc(0));
  const cols = policyColumns(x);
  const values = cols.slice(0, -1), ports = cols[cols.length - 1];
  const undo = policyColumns(Object.assign({}, x, before, { tagged: !!before.tagged }));
  const forms = [
    ['one PDU', [cols]],
    ['notInService, the columns, then active', [[rs(ROW.notInService)], cols, [rs(ROW.active)]]],
    ['ports off, the values, then the ports', [[noPorts], values, [ports]]],
    ['ports off and notInService, the values, active, then the ports', [[noPorts], [rs(ROW.notInService)], values, [rs(ROW.active)], [ports]]]
  ];
  // .253 took only "ports off" for a policy on a port: try that first then.
  if (before.ports.length) forms.unshift(forms.splice(2, 1)[0]);
  const r = await tryForms(session, forms, async () => samePolicy((await readPolicies(session)).find((q) => q.number === x.number), x), async () => {
    for (const vb of undo) await setVarbinds(session, [vb]).catch(() => {});
    await setVarbinds(session, [rs(ROW.active)]).catch(() => {});
  });
  return Object.assign({ policy: x }, r);
}

/**
 * Delete a policy. .253 refused a plain destroy of a policy on a port
 * (genErr) and took it with its ports taken off first, so for a policy on a
 * port that form goes first. The read-back decides.
 */
async function deletePolicy(session, number) {
  const n = wholeIn(number, 1, MAX_POLICY, 'The policy number');
  const rs = (v) => I(MED_POLICY + '.9.' + n, v);
  const noPorts = OCT(MED_POLICY + '.8.' + n, Buffer.alloc(0));
  const before = (await readPolicies(session)).find((q) => q.number === n);
  if (!before) return { number: n, deleted: true, via: 'not there', refused: [] };
  const forms = [
    ['destroy', [[rs(ROW.destroy)]]],
    ['ports off, then destroy', [[noPorts], [rs(ROW.destroy)]]],
    ['notInService, then destroy', [[rs(ROW.notInService)], [rs(ROW.destroy)]]],
    ['ports off, notInService, then destroy', [[noPorts], [rs(ROW.notInService)], [rs(ROW.destroy)]]]
  ];
  if (before.ports.length) forms.unshift(forms.splice(1, 1)[0]);
  const r = await tryForms(session, forms, async () => !(await readPolicies(session)).some((q) => q.number === n), async () => {
    await setVarbinds(session, [rs(ROW.active)]).catch(() => {});
    await setVarbinds(session, [OCT(MED_POLICY + '.8.' + n, encodePortList(before.ports))]).catch(() => {});
  });
  return Object.assign({ number: n, deleted: true }, r);
}

module.exports = {
  readPhonePower, readPoeMain, readPolicies, readAdvertised, setPoeMain, setVoiceAuto, addPolicy, changePolicy, deletePolicy,
  encodePortList, decodePortList, appsOfBits, MAX_POLICY, RL_PSE, PSE, MED_POLICY, MED_VOICE_MODE, MED_ADVERTISED, APPS
};
