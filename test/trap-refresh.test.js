'use strict';
// A clock trap (rlSystemClockOperationalSourceChanged, "%TIMEMANAGE-N-
// CLOCKSRCUPDATE: Operational clock source changed from RTC to SNTP") re-reads
// Clock and time servers at once: trap-refresh.js names the module, the
// collector reads it once for everyone who asks and puts it on the snapshot,
// and the browser shows that read.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const trapRefresh = require('../trap-refresh');
const collector = require('../collector');
const { clockScalars } = require('../switch-system');
const { scalarsFromModules } = require('../module-collection');

const CLOCKSRC = '1.3.6.1.4.1.9.6.1.101.0.289';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

test('the clock traps name Clock and time servers, by OID or by name; unlisted traps name nothing', () => {
  const clock = { what: 'clock', tables: [], modules: ['system.time'], ports: [], portNames: [], portTables: [], full: false };
  assert.deepEqual(trapRefresh.refreshFor({ oid: CLOCKSRC, name: CLOCKSRC }), clock);
  assert.deepEqual(trapRefresh.refreshFor({ oid: '9.9', name: 'rlSystemClockOperationalSourceChanged' }), clock);
  // A time server added or removed, and the time zone.
  assert.deepEqual(trapRefresh.refreshFor({ oid: '1.3.6.1.4.1.9.6.1.101.0.292', name: 'x' }).modules, ['system.time']);
  assert.deepEqual(trapRefresh.refreshFor({ oid: '1.3.6.1.4.1.9.6.1.101.0.291', name: 'x' }).modules, ['system.time']);
  // Copy traps fire on the app's own config pulls: deliberately nothing.
  assert.equal(trapRefresh.refreshFor({ oid: '1.3.6.1.4.1.9.6.1.101.0.180', name: 'rlCopyFinished' }), null);
  assert.equal(trapRefresh.refreshFor({ oid: '1.2.3', name: 'rlStormControlOccursTrap' }), null);
  assert.equal(trapRefresh.refreshFor(null), null);
});

test('every trap the app shows the state of names the part it changes', () => {
  const r = (name, oid) => trapRefresh.refreshFor({ name, oid: oid || '' });
  assert.deepEqual(r('linkDown', '1.3.6.1.6.3.1.1.5.3').tables, ['interfaces']);
  assert.deepEqual(r('linkUp').tables, ['interfaces']);
  assert.equal(r('coldStart', '1.3.6.1.6.3.1.1.5.1').full, true);
  assert.equal(r('rlEnvMonFanStateChange').full, true);
  assert.equal(r('rlStackUnitRemoved').full, true);
  assert.ok(r('topologyChange', '1.3.6.1.2.1.17.0.2').tables.includes('stpPorts'));
  assert.ok(r('rldot1dStpPortStateNotForwarding').tables.includes('stpPorts'));
  assert.deepEqual(r('pethPsePortOnOffNotification').tables, ['poe', 'poePorts']);
  assert.deepEqual(r('rldot1xPortStatusAuthorizedTrap').tables, ['dot1xHosts', 'dot1xLocked', 'dot1xPortCfg']);
  assert.ok(r('rlSshConnectionTerminated').tables.includes('sshSessions'));
  assert.deepEqual(r('swIfTablePortLock').modules, ['ports.security']);
  assert.ok(r('rlTrunkPortAddedTrap').tables.includes('lagMembers'));
  assert.deepEqual(r('vlanDynVlanAdded').tables, ['vlans', 'vlansCurrent']);
  assert.deepEqual(r('lldpRemTablesChange').tables, ['lldp']);
  assert.deepEqual(r('rlCopySWFinished').modules, ['maint', 'flash']);
  // A name with an instance suffix, or in another case, still matches.
  assert.deepEqual(r('rlsystemclockupdate.0').modules, ['system.time']);
});

test('every rule names real traps, real health tables and real server-side panels', () => {
  const health = require('../health');
  const { MODULE_KEYS, PART_KEYS } = require('../module-collection');
  const db = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'public', 'mib', 'oid-db.json'), 'utf8'));
  // newRoot and topologyChange (BRIDGE-MIB) are named by traps.js itself.
  const names = new Set(db.entries.map((e) => e[0]).concat(['newRoot', 'topologyChange']));
  const tables = new Set(Object.keys(health.TABLE_WALKS).concat(['pvstInconsistencies', 'stpxInconsistencies']));
  for (const rule of trapRefresh.RULES) {
    for (const n of rule.names) assert.ok(names.has(n), rule.what + ': no trap called ' + n);
    for (const t of rule.tables || []) assert.ok(tables.has(t), rule.what + ': no health table ' + t);
    for (const m of rule.modules || []) assert.ok(MODULE_KEYS.includes(m) || PART_KEYS.includes(m), rule.what + ': no module ' + m);
  }
});

test('the Overview clock scalars come from a Clock and time servers read', () => {
  const sys = { time: { clock: 'synchronizedBySntp', sntp: { unicast: true, sinceSyncSec: 12 } } };
  const sc = clockScalars(sys);
  assert.equal(sc.rlClockStatus.value, 3);
  assert.equal(sc.rlSntpUnicastAdminState.value, 1);
  assert.equal(sc.rlSntpTimeSinceLastSync.value, 12);
  assert.deepEqual(clockScalars({ time: { clock: null, sntp: {} } }), {});
  assert.deepEqual(scalarsFromModules({ system: { ok: false, error: 'timeout' } }), {});
  assert.equal(scalarsFromModules({ system: sys }).rlClockStatus.value, 3);
});

// The collector with a fake switch: one saved switch, reads counted.
function startCollector(opts) {
  const reads = [];
  const o = opts || {};
  const host = o.host || '192.0.2.80';
  let n = 0;
  collector.start({
    probe: o.probe || (async () => ({ reachable: true, uptime: 100 })),
    collect: async () => ({ collectedAt: String(++n), alerts: [], summary: {}, scalars: { rlClockStatus: { value: 4 } } }),
    collectModules: async (target, keys) => {
      reads.push(keys.slice().sort().join(','));
      if (o.slowRead) await sleep(o.slowRead);
      const out = {};
      for (const k of keys) {
        out[k] = k === 'system'
          ? { time: { clock: 'synchronizedBySntp', sntp: { unicast: true, sinceSyncSec: 5 }, servers: [{ address: '192.0.2.1', status: 'up' }] }, read: reads.length }
          : { ok: true, read: reads.length };
      }
      return out;
    },
    scalarsFromModules,
    modules: { everyCycle: ['captures'], onSettings: ['system', 'flash'] },
    loadSwitches: () => [{ target: { host, port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
  return reads;
}

test('a clock trap re-reads Clock and time servers once, onto the snapshot, for every asker', async (t) => {
  process.env.TRAP_REFRESH_DELAY_MS = '';   // defaults: 1.5 s delay
  const reads = startCollector();
  t.after(() => collector.stop());
  const entry = { target: { host: '192.0.2.80', port: 161 } };
  const first = await collector._internals.pollOnce(entry, {});
  assert.equal(first.data.system.read, 1);
  reads.length = 0;

  // The server's trap handler and an open browser ask about the same trap.
  const fromTrap = collector.refreshModules('192.0.2.80', ['system']);
  const fromBrowser = collector.refreshModules('192.0.2.80', ['system', 'not-a-module']);
  const [a, b] = await Promise.all([fromTrap, fromBrowser]);
  assert.deepEqual(reads, ['system'], 'one read of the switch');
  assert.equal(a, b);
  assert.equal(a.modules.system.time.servers[0].status, 'up');
  assert.equal(a.scalars.rlClockStatus.value, 3);

  // On the snapshot, and what the next full collection carries.
  const snap = collector.snapshotByHost('192.0.2.80');
  assert.equal(snap.data.system, a.modules.system);
  assert.equal(snap.data.scalars.rlClockStatus.value, 3, 'the Overview clock follows');

  // Asked again moments later: answered from that read.
  const again = await collector.refreshModules('192.0.2.80', ['system']);
  assert.equal(again, a);
  assert.equal(reads.length, 1);
});

test('nothing is read for an unknown switch or an unknown module', async (t) => {
  const reads = startCollector();
  t.after(() => collector.stop());
  assert.equal(await collector.refreshModules('192.0.2.99', ['system']), null);
  assert.equal(await collector.refreshModules('192.0.2.80', ['nope']), null);
  assert.equal(await collector.refreshModules('192.0.2.80', []), null);
  assert.deepEqual(reads, []);
});

test('the trap read waits for a poll of that switch that is running', async (t) => {
  const reads = startCollector({ slowRead: 300, host: '192.0.2.81' });
  t.after(() => collector.stop());
  const entry = { target: { host: '192.0.2.81', port: 161 } };
  const key = '192.0.2.81:161';
  const poll = collector._internals.pollOnce(entry, {});
  collector._internals.inflight.set(key, poll);
  const refreshed = collector.refreshModules('192.0.2.81', ['system']);
  await poll;
  collector._internals.inflight.delete(key);
  const r = await refreshed;
  assert.ok(r);
  // The full collection's module read finished before the trap read began.
  assert.deepEqual(reads, ['captures,flash,system', 'system']);
});

test('after the switch stops answering (SNMP turned off) and comes back, its settings are read afresh', async (t) => {
  let up = true;
  const reads = startCollector({ host: '192.0.2.82', probe: async () => (up ? { reachable: true, uptime: 100 } : { reachable: false, error: 'timeout' }) });
  t.after(() => collector.stop());
  const realNow = Date.now;
  let skew = 0;
  Date.now = () => realNow() + skew;
  t.after(() => { Date.now = realNow; });
  const entry = { target: { host: '192.0.2.82', port: 161 } };
  const poll = collector._internals.pollOnce;
  await poll(entry, {});
  up = false; skew += 6 * 60 * 1000; await poll(entry, {});
  up = true; skew += 6 * 60 * 1000; await poll(entry, {});
  // First read, then (no full read while down) the read on its return
  // includes the settings modules, though the hour is not up.
  assert.deepEqual(reads, ['captures,flash,system', 'captures,flash,system']);
});

// ---- the browser side --------------------------------------------------

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

test('the browser shows the server\'s re-read and updates the Overview clock', async () => {
  const calls = [];
  const repaints = [];
  const reply = {
    at: 'now', host: '10.0.0.2',
    modules: { system: { time: { clock: 'synchronizedBySntp', servers: [{ address: '192.0.2.1', status: 'up' }] } } },
    scalars: { rlClockStatus: { value: 3 } }
  };
  const ctx = {
    console, Date, Promise, setInterval: () => 1, clearInterval: () => {},
    document: { body: { contains: () => true } },
    apiPost: async (url, payload) => { calls.push([url, payload]); return { ok: true, body: reply }; },
    reconcilePanelInPlace: (s, p) => { repaints.push(p.key); return true; },
    repaintPanel: (s, key) => { repaints.push('full:' + key); }
  };
  vm.createContext(ctx);
  const api = vm.runInContext(read('16-flash-capture.js') + '\n;({ modulesApply })', ctx);
  const s = {
    target: { host: '10.0.0.2' },
    health: { scalars: { rlClockStatus: { value: 4 }, sysName: { value: 'sw' } } },
    _system: { data: { time: { servers: [{ address: '192.0.2.1', status: 'unknown' }] } } },
    panels: [{ kind: 'builtin', key: 'system', _body: {} }, { kind: 'builtin', key: 'checks', _body: {} }]
  };
  api.modulesApply(s, reply.modules, reply.scalars);
  assert.equal(s._system.data.time.servers[0].status, 'up');
  assert.ok(s._system.liveAt, 'a later snapshot of the same collection does not undo it');
  assert.equal(s.health.scalars.rlClockStatus.value, 3);
  assert.equal(s.health.scalars.sysName.value, 'sw', 'other scalars kept');
  assert.ok(repaints.includes('system'));
  assert.ok(repaints.includes('full:checks'));
});

test('a link trap re-reads the interfaces as a partial collection, and a request during that read joins it', async (t) => {
  const collects = [];
  collector.start({
    probe: async () => ({ reachable: true, uptime: 100 }),
    collect: async (target, opts) => {
      collects.push(opts && opts.only ? opts.only.join(',') : 'full');
      if (opts && opts.only) {
        await sleep(200);
        return { partial: true, keys: ['interfaces', 'scalars'], interfaces: [{ index: 1, up: true }], scalars: { x: { value: 1 } } };
      }
      return { collectedAt: '1', alerts: [], summary: {}, interfaces: [{ index: 1, up: false }], scalars: {} };
    },
    modules: { everyCycle: [], onSettings: [] },
    loadSwitches: () => [{ target: { host: '192.0.2.83', port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.83', port: 161 } }, {});
  const first = collector.refresh('192.0.2.83', { tables: ['interfaces'] });
  await sleep(1600);   // the server's read has started
  const second = collector.refresh('192.0.2.83', { tables: ['interfaces'] });
  const [a, b] = await Promise.all([first, second]);
  assert.equal(a, b, 'joined the running read');
  assert.deepEqual(collects, ['full', 'interfaces']);
  assert.deepEqual(a.keys, ['interfaces']);
  assert.equal(collector.snapshotByHost('192.0.2.83').data.interfaces[0].up, true, 'on the snapshot');
});

test('a restart trap runs a full collection, settings included', async (t) => {
  const reads = startCollector({ host: '192.0.2.84' });
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.84', port: 161 } }, {});
  const r = await collector.refresh('192.0.2.84', { full: true });
  assert.equal(r.full, true);
  assert.ok(r.data.collectedAt);
  assert.deepEqual(reads, ['captures,flash,system', 'captures,flash,system']);
});

test('a link trap that names its port re-reads only that port; one that does not, the table', () => {
  const vb = (oid, value) => ({ oid, name: oid, value });
  const down = trapRefresh.refreshFor({ name: 'linkDown', oid: '1.3.6.1.6.3.1.1.5.3',
    varbinds: [vb('1.3.6.1.2.1.2.2.1.1.5', '5'), vb('1.3.6.1.2.1.2.2.1.7.5', 'up (1)'), vb('1.3.6.1.2.1.2.2.1.8.5', 'down (2)')] });
  assert.deepEqual(down.ports, [5]);
  assert.deepEqual(down.tables, []);
  // Only the instance of ifOperStatus, no ifIndex varbind.
  assert.deepEqual(trapRefresh.refreshFor({ name: 'linkUp', varbinds: [vb('1.3.6.1.2.1.2.2.1.8.49', '1')] }).ports, [49]);
  const bare = trapRefresh.refreshFor({ name: 'linkUp', varbinds: [] });
  assert.deepEqual(bare.ports, []);
  assert.deepEqual(bare.tables, ['interfaces']);
  // A rule with no per-port tables ignores a port it names.
  assert.deepEqual(trapRefresh.refreshFor({ name: 'pethPsePortOnOffNotification', varbinds: [vb('1.3.6.1.2.1.2.2.1.1.5', '5')] }).ports, []);
});

function portCollector(host, readPortsLog, collects) {
  collector.start({
    probe: async () => ({ reachable: true, uptime: 100 }),
    collect: async (target, opts) => {
      collects.push(opts && opts.only ? opts.only.join(',') : 'full');
      if (opts && opts.only) return { partial: true, keys: ['interfaces'], interfaces: [{ index: 5 }, { index: 6 }] };
      return { collectedAt: '1', alerts: [], summary: {}, scalars: {},
        interfaces: [{ index: 5, rlifPresentOperStatus: { value: 1 } }, { index: 6, rlifPresentOperStatus: { value: 1 } }] };
    },
    readPorts: async (target, ixs) => {
      readPortsLog.push(ixs.slice().sort((a, b) => a - b).join(','));
      const out = {};
      for (const ix of ixs) out[ix] = { rlifPresentOperStatus: { value: 2, display: 'down' } };
      return out;
    },
    modules: { everyCycle: [], onSettings: [] },
    loadSwitches: () => [{ target: { host, port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
}

test('the collector reads just the named port and patches its row on the snapshot', async (t) => {
  const reads = [], collects = [];
  portCollector('192.0.2.85', reads, collects);
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.85', port: 161 } }, {});
  const r = await collector.refresh('192.0.2.85', { ports: [5] });
  assert.deepEqual(reads, ['5']);
  assert.deepEqual(collects, ['full'], 'no table walk');
  assert.equal(r.ports['5'].rlifPresentOperStatus.value, 2);
  const rows = collector.snapshotByHost('192.0.2.85').data.interfaces;
  assert.equal(rows[0].rlifPresentOperStatus.value, 2);
  assert.equal(rows[1].rlifPresentOperStatus.value, 1, 'other ports untouched');
});

test('a burst of link traps for many ports reads the table once instead', async (t) => {
  const reads = [], collects = [];
  portCollector('192.0.2.86', reads, collects);
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.86', port: 161 } }, {});
  const asks = [];
  for (let ix = 1; ix <= 12; ix++) asks.push(collector.refresh('192.0.2.86', { ports: [ix] }));
  await Promise.all(asks);
  assert.deepEqual(reads, []);
  assert.deepEqual(collects, ['full', 'interfaces']);
});

test('one port\'s row reads from a recorded switch, and an unknown port is left out', async (t) => {
  const { setSessionFactory } = require('../snmp-core');
  const { recordedAgent } = require('../scripts/lib/snmp-recording');
  const { readPortRows } = require('../collection');
  const rec = require('./fixtures/live/switch-253-agent.json');
  const agent = recordedAgent(rec.varbinds);
  setSessionFactory(() => agent.session());
  t.after(() => setSessionFactory(null));
  const rows = await readPortRows({ host: '192.0.2.87', version: '2c', community: 'public' }, [1, 99999]);
  assert.deepEqual(Object.keys(rows), ['1']);
  assert.equal(rows['1'].rlifPresentOperStatus.value, 1);
  assert.ok(rows['1'].rlifPresentHighSpeed);
});

test('a clock trap reads only the time part and the page still gets all of Clock and time servers', async (t) => {
  const asked = [];
  collector.start({
    probe: async () => ({ reachable: true, uptime: 100 }),
    collect: async () => ({ collectedAt: '1', alerts: [], summary: {}, scalars: {} }),
    collectModules: async (target, keys) => {
      asked.push(keys.join(','));
      const out = {};
      for (const k of keys) {
        if (k === 'system') out.system = { time: { clock: 'setByRtc', servers: [{ address: '192.0.2.1', status: 'unknown' }] }, users: { list: ['admin'] } };
        if (k === 'system.time') out[k] = { clock: 'synchronizedBySntp', sntp: { unicast: true }, servers: [{ address: '192.0.2.1', status: 'up' }] };
      }
      return out;
    },
    scalarsFromModules,
    modules: { everyCycle: [], onSettings: ['system'] },
    loadSwitches: () => [{ target: { host: '192.0.2.88', port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.88', port: 161 } }, {});
  const r = await collector.refresh('192.0.2.88', trapRefresh.refreshFor({ oid: CLOCKSRC, name: 'rlSystemClockOperationalSourceChanged' }));
  assert.deepEqual(asked, ['system', 'system.time'], 'users and access were not read again');
  assert.equal(r.modules.system.time.servers[0].status, 'up');
  assert.deepEqual(r.modules.system.users.list, ['admin'], 'the rest of the panel kept');
  assert.equal(r.scalars.rlClockStatus.value, 3);
  const snap = collector.snapshotByHost('192.0.2.88').data.system;
  assert.equal(snap.time.clock, 'synchronizedBySntp');
  assert.deepEqual(snap.users.list, ['admin']);
});

// Traps as a C1300 sent them (Joe's trap log, 2026-11-25).
const DESC = '1.3.6.1.4.1.9.6.1.101.2.3.1.0';
const real = (name, oid, desc, extra) => ({ name, oid, varbinds: [{ oid: DESC, name: 'rndErrorDesc.0', value: desc + '\r\n' },
  { oid: '1.3.6.1.4.1.9.6.1.101.2.3.2.0', name: 'rndErrorSeverity.0', value: 'warning (1)' }].concat(extra || []) });

test('real switch traps: the port in the text, or the STP ifIndex varbind, narrows the read', () => {
  const unauth = trapRefresh.refreshFor(real('rldot1xSupplicantMacUnauthorizedTrap', '1.3.6.1.4.1.9.6.1.101.0.204',
    '%SEC-W-SUPPLICANTUNAUTHORIZED: username DP-9841-SEP0CD5D39E9C4E with MAC 0c:d5:d3:9e:9c:4e was rejected on port gi1/0/2 because Radius server does not respond'));
  assert.deepEqual(unauth.portNames, ['gi1/0/2']);
  assert.deepEqual(unauth.portTables, ['dot1xPortCfg']);
  assert.deepEqual(unauth.tables, ['dot1xHosts', 'dot1xLocked']);
  assert.deepEqual(trapRefresh.refreshFor(real('rldot1xPortStatusAuthorizedTrap', '1.3.6.1.4.1.9.6.1.101.0.184',
    '%SEC-I-PORTAUTHORIZED: Port gi1/0/2 is Authorized')).portNames, ['gi1/0/2']);
  const stp = trapRefresh.refreshFor(real('rldot1dStpPortStateForwarding', '1.3.6.1.4.1.9.6.1.101.0.151',
    '%STP-W-PORTSTATUS: gi1/0/3 of vlan 10: STP status Forwarding',
    [{ oid: '1.3.6.1.4.1.9.6.1.101.57.2.24.1.0', name: 'rldot1dStpTrapVrblifIndex.0', value: '3' },
      { oid: '1.3.6.1.4.1.9.6.1.101.57.2.24.2.0', name: 'rldot1dStpTrapVrblVID.0', value: '10' }]));
  assert.deepEqual(stp.ports, [3]);
  assert.deepEqual(stp.portTables, ['interfaces', 'stpPorts', 'stpExtPorts']);
  // A CoA re-authentication names a host, not a port: the 802.1X tables.
  const coa = trapRefresh.refreshFor(real('rlCoAReauthenticateSession', '1.3.6.1.4.1.9.6.1.101.0.325',
    '%SEC-W-COAREAUTHSESSN: 802.1x re-authentication initiated for host 0c:d5:d3:9e:9c:4e by CoA Request "reauthenticate"'));
  assert.deepEqual(coa.portNames, []);
  assert.ok(coa.tables.includes('dot1xPortCfg'));
  // The clock-source trap also arrives carrying a time zone update.
  assert.deepEqual(trapRefresh.refreshFor(real('rlSystemClockOperationalSourceChanged', CLOCKSRC,
    '%TIMEMANAGE-N-TZONEUPDATE: Time zone updated: previous: acronym UTC offset 00:00; new: acronym TST offset 01:30')).modules, ['system.time']);
  // Copy traps: nothing.
  assert.equal(trapRefresh.refreshFor(real('rlCopyFinished', '1.3.6.1.4.1.9.6.1.101.0.180', '%COPY-N-TRAP: The copy operation was completed successfully')), null);
});

test('a port named in the text is found in the interfaces held, and only its rows are read and merged', async (t) => {
  const collects = [];
  collector.start({
    probe: async () => ({ reachable: true, uptime: 100 }),
    collect: async (target, opts) => {
      collects.push(opts && opts.only ? opts.only.join(',') + (opts.onlyPorts ? ' @' + opts.onlyPorts.join(',') : '') : 'full');
      if (opts && opts.onlyPorts) return { partial: true, keys: ['dot1xPortCfg'], dot1xPortCfg: [{ index: '2', status: 'authorized' }] };
      if (opts && opts.only) return { partial: true, keys: opts.only, dot1xHosts: [], dot1xLocked: [] };
      return { collectedAt: '1', alerts: [], summary: {}, scalars: {},
        interfaces: [{ index: '1', rlifPresentName: { value: 'gi1/0/1' } }, { index: '2', rlifPresentName: { value: 'gi1/0/2' } }],
        dot1xPortCfg: [{ index: '1', status: 'authorized' }, { index: '2', status: 'unauthorized' }] };
    },
    modules: { everyCycle: [], onSettings: [] },
    loadSwitches: () => [{ target: { host: '192.0.2.89', port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.89', port: 161 } }, {});
  const part = trapRefresh.refreshFor(real('rldot1xPortStatusAuthorizedTrap', '1.3.6.1.4.1.9.6.1.101.0.184', '%SEC-I-PORTAUTHORIZED: Port gi1/0/2 is Authorized'));
  const r = await collector.refresh('192.0.2.89', part);
  assert.deepEqual(collects, ['full', 'dot1xPortCfg @2', 'dot1xHosts,dot1xLocked']);
  assert.deepEqual(r.rows.dot1xPortCfg, [{ index: '2', status: 'authorized' }]);
  const cfg = collector.snapshotByHost('192.0.2.89').data.dot1xPortCfg;
  assert.deepEqual(cfg.map((x) => x.status), ['authorized', 'authorized'], 'port 2 replaced, port 1 kept');
});

test('a port name the switch does not have reads the port tables whole', async (t) => {
  const collects = [];
  collector.start({
    probe: async () => ({ reachable: true, uptime: 100 }),
    collect: async (target, opts) => {
      collects.push(opts && opts.only ? opts.only.join(',') + (opts.onlyPorts ? ' @' : '') : 'full');
      return opts && opts.only ? { partial: true, keys: opts.only } : { collectedAt: '1', alerts: [], summary: {}, scalars: {}, interfaces: [] };
    },
    modules: { everyCycle: [], onSettings: [] },
    loadSwitches: () => [{ target: { host: '192.0.2.90', port: 161 } }],
    settingsTables: [],
    events: { record: () => {} },
    history: { append: () => {} }
  }, { schedule: false });
  t.after(() => collector.stop());
  await collector._internals.pollOnce({ target: { host: '192.0.2.90', port: 161 } }, {});
  await collector.refresh('192.0.2.90', { portNames: ['gi9/0/9'], portTables: ['dot1xPortCfg'], tables: ['dot1xHosts'] });
  assert.deepEqual(collects, ['full', 'dot1xHosts,dot1xPortCfg']);
});

test('rows read for single ports match the rows a full collection reads (recorded switch)', async (t) => {
  const { setSessionFactory } = require('../snmp-core');
  const { recordedAgent } = require('../scripts/lib/snmp-recording');
  const { collectHealthFor } = require('../collection');
  const rec = require('./fixtures/live/switch-253-agent.json');
  const agent = recordedAgent(rec.varbinds);
  setSessionFactory(() => agent.session());
  t.after(() => setSessionFactory(null));
  const target = { host: '192.0.2.91', version: '2c', community: 'public' };
  const all = await collectHealthFor(target, {});
  const only = ['stpPorts', 'stpExtPorts', 'dot1xPortCfg', 'dot1xHostMode', 'dot1xPortMethod'];
  const one = await collectHealthFor(target, { only, onlyPorts: [2, 3], known: all });
  assert.deepEqual(one.keys.slice().sort(), only.slice().sort(), 'the interfaces were not read again');
  for (const k of only) {
    assert.equal(one[k].length, 2, k);
    for (const r of one[k]) assert.deepEqual(r, all[k].find((x) => String(x.index) === String(r.index)), k + ' ' + r.index);
  }
});
