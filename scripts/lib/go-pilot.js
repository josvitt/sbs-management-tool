'use strict';

/**
 * The Go pilot (go/, docs/GO-PILOT.md) next to the Node server: an install
 * folder for it, the server started in it, and the same requests made to
 * both servers with the answers compared. Shared by the offline check
 * (scripts/go-pilot-check.js, a recorded switch) and the live test
 * (scripts/switch-test-go-pilot.js, the lab switch).
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');
const http = require('http');
const { spawn, execFileSync } = require('child_process');
const { differences } = require('./parity');

const ROOT = path.join(__dirname, '..', '..');
const EXE = process.platform === 'win32' ? '.exe' : '';

/** Build the pilot (needs Go) into a temp folder; returns the program's path. */
function buildPilot() {
  const out = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-go-')), 'sbs-server' + EXE);
  execFileSync('go', ['build', '-o', out, './cmd/sbs-server'], { cwd: path.join(ROOT, 'go'), stdio: 'inherit' });
  return out;
}

// What a copy of the app leaves out: what is not the app, and what it writes.
const SKIP = new Set(['.git', 'node_modules', 'logs', 'config-history', 'updates', 'test-results', 'playwright-report',
  'state.enc', '.state-key', 'history.json', 'layouts.json', 'checks.json', 'known-hosts.json', 'go', 'dist']);

/**
 * A copy of the app in a temp folder (node_modules linked), with these
 * switches saved in its vault as vault.js writes it (docs/STORAGE.md):
 * AES-256-GCM under a .state-key, iv | tag | ciphertext.
 */
function installFolder(switches) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-pilot-'));
  fs.cpSync(ROOT, dir, { recursive: true, filter: (src) => !SKIP.has(path.basename(src)) || src === ROOT });
  fs.symlinkSync(path.join(ROOT, 'node_modules'), path.join(dir, 'node_modules'), 'junction');
  const key = crypto.randomBytes(32);
  fs.writeFileSync(path.join(dir, '.state-key'), key, { mode: 0o600 });
  const iv = crypto.randomBytes(12);
  const c = crypto.createCipheriv('aes-256-gcm', key, iv);
  const plain = JSON.stringify({ switches, activeId: null, savedAt: new Date().toISOString() });
  const ct = Buffer.concat([c.update(plain, 'utf8'), c.final()]);
  fs.writeFileSync(path.join(dir, 'state.enc'), Buffer.concat([iv, c.getAuthTag(), ct]), { mode: 0o600 });
  return dir;
}

async function waitFor(url, ms, proc, out) {
  const end = Date.now() + ms;
  for (;;) {
    try { await fetch(url); return; } catch (e) { /* not up yet */ }
    if (proc.exitCode != null) throw new Error('the server exited (' + proc.exitCode + '):\n' + out());
    if (Date.now() > end) throw new Error('the server did not answer ' + url + ':\n' + out());
    await new Promise((r) => setTimeout(r, 200));
  }
}

/**
 * Start a server program in an install folder on a port, the way the
 * launcher does (stdin a pipe, SBS_LAUNCHED=1). Returns { port, stop, output }.
 */
async function startServer(command, args, dir, port, env) {
  let out = '';
  const p = spawn(command, args, {
    cwd: dir, stdio: ['pipe', 'pipe', 'pipe'],
    env: Object.assign({}, process.env, {
      PORT: String(port), SBS_LAUNCHED: '1',
      SYSLOG_PORT: String(port + 10), TRAP_PORT: String(port + 11), TFTP_PORT: String(port + 12)
    }, env || {})
  });
  p.stdout.on('data', (d) => { out += d; });
  p.stderr.on('data', (d) => { out += d; });
  const output = () => out;
  await waitFor('http://127.0.0.1:' + port + '/api/mib/stats', 60000, p, output);
  const stop = () => new Promise((resolve) => {
    if (p.exitCode != null) return resolve();
    p.once('exit', () => resolve());
    p.stdin.end();
    setTimeout(() => { if (p.exitCode == null) p.kill(); }, 10000).unref();
  });
  return { port, stop, output, proc: p };
}

/** One request to a server: { status, body } (text when not JSON). */
function ask(port, req) {
  return new Promise((resolve, reject) => {
    const data = req.body !== undefined ? JSON.stringify(req.body) : null;
    const headers = Object.assign({}, data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {}, req.headers || {});
    const r = http.request({ host: '127.0.0.1', port, method: req.method, path: req.url, headers, timeout: req.timeoutMs || 300000 }, (res) => {
      let text = '';
      res.setEncoding('utf8');
      res.on('data', (d) => { text += d; });
      res.on('end', () => {
        let body;
        try { body = JSON.parse(text); } catch (e) { body = text; }
        resolve({ status: res.statusCode, body });
      });
    });
    r.on('timeout', () => r.destroy(new Error('no answer from port ' + port + ' to ' + req.method + ' ' + req.url + ' in ' + Math.round((req.timeoutMs || 300000) / 1000) + ' s')));
    r.on('error', reject);
    if (data) r.write(data);
    r.end();
  });
}

/**
 * The requests both servers must answer alike, for a switch at `host`.
 * `extra` is added to each target (a community for a live switch).
 */
function requests(host, extra) {
  const t = Object.assign({ host }, extra || {});
  const t2c = Object.assign({ host, port: 161, version: '2c' }, extra || {});
  const walk = (oid, mode) => ({ method: 'POST', url: '/api/snmp/walk', body: Object.assign({ target: t, oid }, mode ? { mode } : {}) });
  const get = (oids, next) => ({ method: 'POST', url: '/api/snmp/get', body: Object.assign({ target: t2c, oids }, next ? { next: true } : {}) });
  return [
    { name: 'v3 options', method: 'GET', url: '/api/snmp/v3-options' },
    { name: 'MIB stats', method: 'GET', url: '/api/mib/stats' },
    { name: 'ping', method: 'POST', url: '/api/ping', body: { target: t } },
    { name: 'get system by name', ...get(['sysDescr.0', 'sysObjectID.0', 'sysUpTime.0', 'sysContact.0', 'sysName.0', 'sysLocation.0', 'sysServices.0']) },
    { name: 'get numbers and missing', ...get(['1.3.6.1.2.1.2.2.1.5.1', '1.3.6.1.2.1.31.1.1.1.15.1', '1.3.6.1.2.1.2.2.1.6.1', '1.3.6.1.2.1.2.2.1.10.1', '1.3.6.1.2.1.31.1.1.1.6.1', '1.3.6.1.2.1.1.99.0']) },
    { name: 'getnext', ...get(['1.3.6.1.2.1.1', 'ifDescr'], true) },
    { name: 'walk system', ...walk('1.3.6.1.2.1.1') },
    { name: 'walk system one at a time', ...walk('system', 'next') },
    { name: 'walk ifTable', ...walk('1.3.6.1.2.1.2.2') },
    { name: 'walk ifXTable', ...walk('ifXTable') },
    { name: 'walk entPhysicalTable', ...walk('1.3.6.1.2.1.47.1.1.1') },
    { name: 'walk dot1qVlanStaticTable', ...walk('1.3.6.1.2.1.17.7.1.4.3') },
    { name: 'walk ipAddrTable', ...walk('1.3.6.1.2.1.4.20') },
    { name: 'walk lldpLocalSystemData', ...walk('1.0.8802.1.1.2.1.3') },
    { name: 'walk an empty subtree', ...walk('1.3.6.1.2.1.1.99') },
    { name: 'an unknown name', ...get(['noSuchThing.0']) },
    { name: 'no oids', method: 'POST', url: '/api/snmp/get', body: { target: t, oids: [] } },
    { name: 'no target', method: 'POST', url: '/api/snmp/walk', body: { oid: '1.3.6.1.2.1.1' } },
    { name: 'never-read GET is refused', ...get(['1.3.6.1.4.1.9.6.1.101.78.2.5.1.2.1']) },
    { name: 'a foreign Host is refused', method: 'GET', url: '/api/mib/stats', headers: { Host: 'evil.example' } },
    { name: 'a cross-site Origin is refused', method: 'GET', url: '/api/mib/stats', headers: { Origin: 'http://evil.example' } }
  ].concat(statusReads(t), healthReads(t), collectorReads(t));
}

/**
 * The Health collection (routes/health.js): the whole of it, and partial
 * reads as the panels ask for them. Its time, and the time since the last
 * collection, differ by nature.
 */
const HEALTH_READS = [
  ['the whole collection', {}],
  ['VLANs only', { only: ['vlans'] }],
  ['spanning tree ports only', { only: ['stpPorts', 'pvstVlans'] }],
  ['PoE and scalars only', { only: ['poe', 'poePorts', 'scalars'] }],
  ['neighbours and addresses only', { only: ['lldp', 'cdp', 'arpTable'] }],
  ['one at a time', { mode: 'next', only: ['interfaces', 'portModes'] }]
];

// The packets a second reaching the switch's CPU, a live rate like the
// probe's cpuPps: the collections themselves are that traffic, so it is left
// out live (liveIgnore).
// The temperature sensors move a degree now and then between two reads too.
const HEALTH_LIVE_IGNORE = ['/scalars/rlSctCpuRate', '/summary/cpuInputPps',
  '/fanData/*/rlEnvFanDataTemp/value', '/fanData/*/rlEnvFanDataTemp/display', '/sensors/*/entPhySensorValue/value',
  '/sensors/*/entPhySensorValue/display', '/summary/maxTempC'];

// A switch looking for its Plug and Play server goes from the name
// "pnpserver" to Cisco's cloud (devicehelper.cisco.com) and back, so its
// current server and state move while it is in discovery.
const PNP_LIVE_IGNORE = ['/autoProvision/pnp/server', '/autoProvision/pnp/state'];

function healthReads(t) {
  return HEALTH_READS.map(([name, extra]) => ({
    name: 'health: ' + name, method: 'POST', url: '/api/health', body: Object.assign({ target: t }, extra),
    moving: true, ignore: ['/collectedAt', '/previousElapsedMs'], liveIgnore: HEALTH_LIVE_IGNORE
  })).concat([{ name: 'health without a target', method: 'POST', url: '/api/health', body: {} }]);
}

/**
 * The switch settings reads the Go server serves (routes/*.js readRoute),
 * each as the page that shows it asks.
 */
const STATUS_READS = [
  ['ports/status'], ['ports/errors', { ifIndex: 1 }], ['ports/errors', { ifIndex: 'x' }], ['system/status', null, PNP_LIVE_IGNORE], ['stp/status'], ['security/status'], ['ipv6/status'], ['qos/status'], ['dhcp/status'], ['maint/status'], ['access/status'],
  ['phonepower/status'], ['neighbours/status'], ['logs/status'], ['monitor/status'], ['monitor/history/samples', { index: 1 }],
  ['monitor/history/samples', { index: 0 }], ['watch/status'], ['diag/traceroute/read', { test: 'sbs-abcd1234' }],
  ['diag/traceroute/read', { test: 'other' }],
  ['snmp-config/access'], ['snmp-config/recipients'], ['snmp-config/recipients', { all: true }], ['snmp-config/communities'],
  ['snmp-config/groups'], ['snmp-config/users'], ['snmp-config/views'], ['snmp-config/target-check'], ['snmp-config/no-such-action'],
  // Free space moves while the switch writes its logs to flash.
  ['flash/list', null, ['/flash/free']], ['opc/list'],
  ['opc/status', { name: 'sbs-test' }], ['opc/status']
];

function statusReads(t) {
  return STATUS_READS.map(([route, extra, liveIgnore]) => ({
    name: route + (extra ? ' ' + JSON.stringify(extra) : ''),
    method: 'POST', url: '/api/' + route, body: Object.assign({ target: t }, extra || {}), moving: true, liveIgnore
  })).concat([{ name: 'ports/status without a target', method: 'POST', url: '/api/ports/status', body: {} }]);
}

// Values that move between two reads of a live switch.
const MOVING_TYPES = new Set(['Counter', 'Counter64', 'TimeTicks']);

/**
 * Both answers without what moves on a live switch: the probe's numbers, and
 * the value and display of rows whose type is a counter or a time. (Taken out
 * of both bodies rather than listed as ignore pointers: a walk of a big table
 * has thousands of rows.)
 */
function withoutMoving(body) {
  if (!body || typeof body !== 'object') return body;
  const out = Object.assign({}, body);
  for (const k of ['ms', 'uptime', 'cpu', 'cpuPps', 'poeW']) delete out[k];
  if (Array.isArray(out.results)) {
    out.results = out.results.map((r) => {
      if (!r || !MOVING_TYPES.has(r.type)) return r;
      const c = Object.assign({}, r);
      delete c.value;
      delete c.display;
      return c;
    });
  }
  return out;
}

// An SFP module's analog readings (laser bias, light levels, temperature,
// supply) wander from one read to the next, so two Node reads a second apart
// can agree while the Go read between them does not: they are left out live,
// in a settings read and in a collection's watch panel alike.
const SENSORS = /\/sfp\/\d+\/(temperature|supply|txBias|txPower|rxPower)\/value$/;
const pathOf = (d) => d.replace(/ \(.*$/, '');
const parentOf = (p) => p.replace(/\/[^/]*$/, '');

/**
 * Every request to both servers; returns the differences found, as lines.
 * `live` leaves out what moves on a live switch.
 */
async function compareServers(nodePort, goPort, list, opts) {
  const o = opts || {};
  const problems = [];
  for (const req of list) {
    let a, b, took, diff;
    // On a live switch a settings read is asked of Node, Go, then Node
    // again: a difference that also shows between the two Node answers is
    // the switch moving (a counter, the clock), not the Go port. A real
    // difference shows every time, so a read with one left is tried again
    // (three times in all) before it counts.
    for (let attempt = 1; ; attempt++) {
      const t0 = Date.now();
      a = await ask(nodePort, req);
      const t1 = Date.now();
      b = await ask(goPort, req);
      took = { node: t1 - t0, go: Date.now() - t1 };
      if (a.status !== b.status) break;
      const ignore = ['/ms'].concat(o.ignore ? o.ignore(a) : [], req.ignore || [], o.live ? req.liveIgnore || [] : []);
      diff = o.live ? differences(withoutMoving(a.body), withoutMoving(b.body), ignore) : differences(a.body, b.body, ignore);
      if (!o.live || !req.moving || !diff.length) break;
      const c = await ask(nodePort, req);
      const moved = new Set(differences(withoutMoving(a.body), withoutMoving(c.body), ignore).map(pathOf));
      diff = diff.filter((d) => !moved.has(pathOf(d)) && !moved.has(parentOf(pathOf(d))) && !SENSORS.test(pathOf(d)));
      if (!diff.length || attempt === 3) break;
    }
    if (a.status !== b.status) {
      problems.push(req.name + ': status Node ' + a.status + ', Go ' + b.status + ' ' + JSON.stringify(b.body).slice(0, 200));
      if (o.onAnswer) o.onAnswer(req, a, b, [], took);
      continue;
    }
    if (diff.length) {
      const first = diff[0].replace(/ \(.*$/, '');
      const at = (x) => first.split('/').slice(1).reduce((v, k) => (v == null ? v : v[k]), x);
      problems.push(req.name + ': ' + diff.slice(0, 4).join(', ') + (diff.length > 4 ? ' and ' + (diff.length - 4) + ' more' : '') +
        ' (Node ' + JSON.stringify(at(a.body)) + ', Go ' + JSON.stringify(at(b.body)) + ')');
    }
    if (o.onAnswer) o.onAnswer(req, a, b, diff, took);
  }
  return problems;
}

/**
 * The collector (collector.js, routes/monitoring.js): a Refresh, which runs
 * a full collection with every server-side panel, its snapshot, the status
 * and a trap's partial re-read. Times differ by nature; live, so do the
 * live rates and flash free space.
 */
// A snapshot carries the target of the collection that made it. A "collect
// now" that comes while another full collection is running is answered by
// that one (collector.js nudge), so which request's target (with its port
// and version, or the host alone) the last snapshot shows is a matter of
// timing: its port and version are not compared.
const SNAPSHOT_IGNORE = ['/at', '/checks/at', '/data/collectedAt', '/data/ports/cableTests/*/at', '/data/previousElapsedMs',
  '/data/readStats', '/data/system/time/now', '/probe/ms', '/target/port', '/target/version'];
const SNAPSHOT_LIVE_IGNORE = HEALTH_LIVE_IGNORE.map((p) => '/data' + p).concat(PNP_LIVE_IGNORE.map((p) => '/data/system' + p),
  // The MAC address table: a device is learned or ages out between two
  // collections a minute apart.
  ['/data/flash/flash/free', '/probe/uptime', '/probe/cpu', '/probe/cpuPps', '/probe/poeW', '/data/macTable']);

function collectorReads(t) {
  const q = '?host=' + encodeURIComponent(t.host);
  return [
    { name: 'collect now', method: 'POST', url: '/api/collect/now', body: { target: t }, moving: true, ignore: SNAPSHOT_IGNORE, liveIgnore: SNAPSHOT_LIVE_IGNORE },
    // Live, each server's snapshot is its own last read, taken at another
    // moment than the other's: compared on the recorded switch only.
    { name: 'the snapshot', method: 'GET', url: '/api/collector/snapshot' + q, ignore: SNAPSHOT_IGNORE, offlineOnly: true },
    { name: 'the collector status', method: 'GET', url: '/api/collector/status', moving: true, ignore: ['/switches/0/at', '/switches/0/probeMs'], liveIgnore: ['/switches/0/uptime'] },
    { name: 'a trap re-read of the VLANs', method: 'POST', url: '/api/collect/refresh', body: { target: t, tables: ['vlans'] }, moving: true, ignore: ['/at'] },
    { name: 'a re-read of nothing', method: 'POST', url: '/api/collect/refresh', body: { target: t } },
    { name: 'collect now without a target', method: 'POST', url: '/api/collect/now', body: {} },
    { name: 'the Health checks', method: 'GET', url: '/api/checks' },
    { name: 'the history hosts', method: 'GET', url: '/api/history/hosts', ignore: ['/hosts/0/samples', '/hosts/0/from'] },
    { name: 'a snapshot of no switch', method: 'GET', url: '/api/collector/snapshot?host=192.0.2.250' }
  ];
}

/**
 * The collector's routes (routes/monitoring.js, routes/checks.js), and how
 * the Go server is started for them: a quick first read and no quiet time
 * after a write, as the Node test app runs (test/e2e/support/serve.js).
 */
const COLLECTOR_ROUTES = ['GET /api/collector/status', 'GET /api/collector/snapshot', 'POST /api/collect/now', 'POST /api/collect/refresh',
  'GET /api/events', 'GET /api/history', 'POST /api/history', 'DELETE /api/history', 'GET /api/history/hosts', 'GET /api/checks', 'POST /api/checks'];
const GO_COLLECTOR_ENV = { SNMP_MAX_RPS: '100000', WRITE_QUIET_MS: '200', COLLECT_INITIAL_DELAY_MS: '200' };

/**
 * The writes the Go server makes itself (phase 3, docs/GO-PILOT.md): their
 * parity cases are run against both servers and the SET PDUs each sends
 * the recorded switch must be the same, in the same order.
 */
const WRITE_ROUTES = [
  // routes/system.js
  'timezone', 'summer-time', 'sntp', 'sntp/server/add', 'sntp/server/delete', 'clock', 'user/privilege', 'user/delete', 'user/add',
  'user/password', 'service', 'auto-provision', 'mgmt-acl/rule/add', 'mgmt-acl/rule/delete', 'mgmt-acl/active', 'mgmt-acl/list/delete'
].map((r) => 'POST /api/system/' + r).concat([
  'stp/enabled', 'stp/mode', 'stp/priority', 'stp/vlan-priority', 'stp/vlan-port', 'stp/port',
  'dhcp/relay', 'dhcp/relay-server/add', 'dhcp/relay-server/remove', 'dhcp/relay-vlan',
  'logs/levels', 'clear/counters', 'clear/macs',
  'monitor/alarm/add', 'monitor/alarm/remove', 'monitor/history/add', 'monitor/history/remove', 'monitor/sflow/receiver',
  'monitor/sflow/receiver/remove', 'monitor/sflow/port', 'monitor/sflow/port/stop',
  'phonepower/poe', 'phonepower/voice-auto', 'phonepower/policy', 'phonepower/policy/change', 'phonepower/policy/delete',
  'ipv6/enabled', 'ipv6/autoconfig', 'ipv6/address/add', 'ipv6/address/remove', 'ipv6/route/add', 'ipv6/route/remove',
  'ipv6/dns/add', 'ipv6/dns/remove',
  'security/multicast', 'security/snoop-vlan', 'security/querier', 'security/dhcp', 'security/dhcp-vlan', 'security/dhcp-trust',
  'security/arp', 'security/arp-vlan', 'security/arp-trust', 'security/arp-list/add', 'security/arp-list/remove', 'security/ipsg',
  'security/ipsg-port', 'security/dos', 'security/dos-attack', 'security/martian/add', 'security/martian/remove',
  'qos/mode', 'qos/trust', 'qos/port-trust', 'qos/port-shaper', 'qos/rate-limit', 'qos/queue-shaper', 'qos/cos-map',
  'qos/dscp-map', 'qos/restore-map',
  'ports/poe', 'ports/security', 'ports/storm', 'ports/errdisable/interval', 'ports/errdisable/cause', 'ports/global',
  'ports/discovery', 'ports/lldp-tlvs', 'ports/lldp-location', 'ports/mirror/add', 'ports/mirror/source/add',
  'ports/mirror/source/remove', 'ports/mirror/remove', 'ports/loopback', 'ports/loopback/port', 'ports/jumbo',
  'ports/protected', 'ports/udld', 'ports/udld/port', 'ports/green', 'ports/green/port', 'ports/cable-test',
  'access/banner', 'access/banner/show', 'access/lockout', 'access/signin', 'access/lockout/end', 'access/certificate',
  'access/certificate/request', 'access/certificate/import', 'access/ssh-algorithms', 'access/ssh-key',
  'access/ssh-key/delete', 'access/ssh-key/option', 'access/ssh-host-key', 'snmp/set', 'port/admin', 'port/poe',
  'aaa/radius', 'aaa/radius/delete', 'aaa/tacacs', 'aaa/tacacs/delete',
  'maint/reboot', 'maint/reboot/cancel', 'maint/next-boot', 'flash/delete',
  'opc/configure', 'opc/action', 'opc/delete', 'syslog/remove', 'snmp-config/{action}',
  'diag/ping', 'diag/traceroute/start', 'diag/traceroute/stop'
].map((r) => 'POST /api/' + r));

/**
 * More writes than the parity cases have, each made to both servers from
 * the same recorded switch: the refusals (each one's wording), the other
 * forms of a change, the guards. The answer and the SETs sent must match.
 */
function writeRequests(host) {
  const target = { host, port: 161, version: '2c', community: 'public' };
  const w = (name, route, body, before) => ({ name, method: 'POST', url: '/api/' + route, body: Object.assign({ target }, body),
    setup: before ? { before: before.map(([r, b]) => ({ method: 'POST', url: '/api/' + r, body: Object.assign({ target }, b) })) } : undefined });
  return [
    w('time zone -07:00 without a name', 'system/timezone', { offset: '-07:00' }),
    w('time zone 0530', 'system/timezone', { offset: '0530', code: 'IST' }),
    w('time zone off the 15-minute steps', 'system/timezone', { offset: '+01:10' }),
    w('time zone -13:00', 'system/timezone', { offset: '-13:00' }),
    w('time zone with a long name', 'system/timezone', { offset: '+02:00', code: 'ABCDE' }),
    w('time zone missing', 'system/timezone', {}),
    w('summer time off', 'system/summer-time', { on: false }),
    w('summer time usa', 'system/summer-time', { on: true, preset: 'usa', code: 'EDT' }),
    w('summer time custom', 'system/summer-time', { on: true, start: { week: 2, day: 1, month: 3, time: '2:00' }, end: { week: 6, day: 1, month: 10, time: '03:00' }, offsetMin: 30 }),
    w('summer time bad week', 'system/summer-time', { on: true, start: { week: 5, day: 1, month: 3, time: '02:00' }, end: { week: 6, day: 1, month: 10, time: '03:00' } }),
    w('summer time bad time', 'system/summer-time', { on: true, start: { week: 1, day: 1, month: 3, time: '24:00' }, end: { week: 6, day: 1, month: 10, time: '03:00' } }),
    w('summer time unknown preset', 'system/summer-time', { on: true, preset: 'mars' }),
    w('summer time offset 0', 'system/summer-time', { on: true, preset: 'eu', offsetMin: 0 }),
    w('summer time bad name', 'system/summer-time', { on: true, preset: 'eu', code: 'M1' }),
    w('SNTP off', 'system/sntp', { on: false }),
    w('time server by name', 'system/sntp/server/add', { address: 'pool.ntp.org.' }),
    w('time server 0.1.2.3', 'system/sntp/server/add', { address: '0.1.2.3' }),
    w('time server IPv6', 'system/sntp/server/add', { address: '2001:db8::1' }),
    w('time server bad name', 'system/sntp/server/add', { address: 'bad_name' }),
    w('time server digits', 'system/sntp/server/add', { address: '1.2.3' }),
    w('time server empty', 'system/sntp/server/add', { address: '  ' }),
    w('remove a time server not there', 'system/sntp/server/delete', { address: '192.0.2.99' }),
    w('remove no time server', 'system/sntp/server/delete', {}),
    w('clock with T and no seconds', 'system/clock', { local: '2026-12-06T10:15' }),
    w('clock bad', 'system/clock', { local: '12/06/2026' }),
    w('privilege 15', 'system/user/privilege', { name: 'cisco', privilege: 15 }),
    w('privilege 3', 'system/user/privilege', { name: 'cisco', privilege: 3 }),
    w('privilege bad name', 'system/user/privilege', { name: 'a b', privilege: 1 }),
    w('demote the only admin', 'system/user/privilege', { name: 'cisco', privilege: 1 }),
    w('delete the only admin', 'system/user/delete', { name: 'cisco' }),
    w('add a user with no password', 'system/user/add', { name: 'go-test', privilege: 1 }),
    w('add a user with a short password', 'system/user/add', { name: 'go-test', password: 'ab', privilege: 1 }),
    w('add a user with cisco in the password', 'system/user/add', { name: 'go-test', password: 'C!sc0-Pass-77x', privilege: 7 }),
    w('add a user with a run', 'system/user/add', { name: 'go-test', password: 'Xq9-abcd-Zz', privilege: 7 }),
    w('add a user with a space', 'system/user/add', { name: 'go-test', password: 'Two words', privilege: 7 }),
    w('add a user that exists', 'system/user/add', { name: 'cisco', password: 'Contract-Test-Pass-7q', privilege: 15 }),
    w('password of no user', 'system/user/password', { name: 'nobody', password: 'Contract-Test-Pass-7q' }),
    w('password the user name', 'system/user/password', { name: 'cisco', password: 'ocsic' }),
    w('SSH off', 'system/service', { service: 'ssh', on: false }),
    w('Telnet on', 'system/service', { service: 'telnet', on: true }),
    w('an unknown service', 'system/service', { service: 'ftp', on: true }),
    w('firmware auto-update off', 'system/auto-provision', { what: 'firmware', on: false }),
    w('Plug and Play', 'system/auto-provision', { what: 'pnp', on: false }),
    w('auto-provision of nothing', 'system/auto-provision', { what: 'x', on: false }),
    w('an IPv6 deny rule', 'system/mgmt-acl/rule/add', { list: 'go-v6', rule: { action: 'deny', address: '2001:db8::/32', service: 'ssh', priority: 7 } }),
    w('a rule for any address', 'system/mgmt-acl/rule/add', { list: 'go-any', rule: { action: 'permit', service: 'snmp', portIfIndex: 3 } }),
    w('a rule with a bad action', 'system/mgmt-acl/rule/add', { list: 'go-x', rule: { action: 'allow' } }),
    w('a rule with a bad service', 'system/mgmt-acl/rule/add', { list: 'go-x', rule: { action: 'permit', service: 'ftp' } }),
    w('a rule with a bad address', 'system/mgmt-acl/rule/add', { list: 'go-x', rule: { action: 'permit', address: '300.1.1.1' } }),
    w('a rule with a bad prefix', 'system/mgmt-acl/rule/add', { list: 'go-x', rule: { action: 'permit', address: '192.0.2.0/33' } }),
    w('a rule with priority 0', 'system/mgmt-acl/rule/add', { list: 'go-x', rule: { action: 'permit', priority: 0 } }),
    w('a rule in a bad list', 'system/mgmt-acl/rule/add', { list: 'bad list', rule: { action: 'permit' } }),
    w('remove a rule not there', 'system/mgmt-acl/rule/delete', { list: 'go-x', priority: 3 }),
    w('a list not there in use', 'system/mgmt-acl/active', { list: 'go-none' }),
    w('delete a list not there', 'system/mgmt-acl/list/delete', { list: 'go-none' }),
    w('a write with no target', 'system/sntp', { target: undefined, on: true }),
    w('spanning tree off', 'stp/enabled', { on: false }),
    w('spanning tree mode pvst', 'stp/mode', { mode: 'pvst' }),
    w('spanning tree mode bad', 'stp/mode', { mode: 'xstp' }),
    w('bridge priority 4096', 'stp/priority', { priority: 4096 }),
    w('bridge priority off the steps', 'stp/priority', { priority: 1000 }),
    w('VLAN 1 priority', 'stp/vlan-priority', { vlan: 1, priority: 8192 }),
    w('VLAN 1 priority back', 'stp/vlan-priority', { vlan: 1, priority: '' }),
    w('VLAN 20 priority, a new row', 'stp/vlan-priority', { vlan: 20, priority: 8192 }),
    w('VLAN 10 priority back', 'stp/vlan-priority', { vlan: 10, priority: null }),
    w('VLAN 5000 priority', 'stp/vlan-priority', { vlan: 5000, priority: 8192 }),
    w('a port in VLAN 1', 'stp/vlan-port', { vlan: 1, port: 3, cost: 4 }),
    w('a port in VLAN 20, cost only', 'stp/vlan-port', { vlan: 20, port: 3, cost: 4 }),
    w('a port in VLAN 20, both', 'stp/vlan-port', { vlan: 20, port: 3, cost: 4, priority: 32 }),
    w('a port in VLAN 20, cost 0', 'stp/vlan-port', { vlan: 20, port: 3, cost: 0, priority: 32 }),
    w('a port in VLAN 10, cleared', 'stp/vlan-port', { vlan: 10, port: 4, clear: true }),
    w('a port in VLAN 10, nothing', 'stp/vlan-port', { vlan: 10, port: 4 }),
    w('a port priority off the steps', 'stp/vlan-port', { vlan: 10, port: 4, priority: 20 }),
    w('a port, everything', 'stp/port', { port: 2, enabled: true, priority: 64, cost: 20000, edge: false, autoEdge: true, bpduGuard: true }),
    w('a port, nothing', 'stp/port', { port: 2 }),
    w('a port 0', 'stp/port', { port: 0, edge: true }),
    w('a port with a bad cost', 'stp/port', { port: 2, cost: -1 }),
    w('DHCP relay on', 'dhcp/relay', { enabled: true }),
    w('a relay server', 'dhcp/relay-server/add', { ip: '192.0.2.67' }),
    w('a relay server 0.0.0.1', 'dhcp/relay-server/add', { ip: '0.0.0.1' }),
    w('a relay server 300.1.1.1', 'dhcp/relay-server/add', { ip: '300.1.1.1' }),
    w('a relay server by name', 'dhcp/relay-server/add', { ip: 'dhcp.example' }),
    w('remove a relay server', 'dhcp/relay-server/remove', { ip: '192.0.2.67' }),
    w('relay on VLAN 1', 'dhcp/relay-vlan', { vlan: 1, on: true }),
    w('relay on VLAN 2000', 'dhcp/relay-vlan', { vlan: 2000, on: true }),
    w('relay off VLAN 1', 'dhcp/relay-vlan', { vlan: 1, on: false }),
    w('relay on VLAN 0', 'dhcp/relay-vlan', { vlan: 0, on: true }),
    w('log levels', 'logs/levels', { buffer: 'warning', flash: 'off' }),
    w('log level flash only', 'logs/levels', { flash: 'debug' }),
    w('log level bad', 'logs/levels', { buffer: 'loud' }),
    w('log levels none', 'logs/levels', { buffer: '' }),
    w('clear the queue counters', 'clear/counters', { what: 'queues' }),
    w('clear one port\'s queue counters', 'clear/counters', { what: 'queues', ifIndex: 5 }),
    w('clear the PoE counters', 'clear/counters', { what: 'poe', ifIndex: '0' }),
    w('clear one port\'s PoE counters', 'clear/counters', { what: 'poe', ifIndex: 3 }),
    w('clear the access list denies', 'clear/counters', { what: 'aclDenies' }),
    w('clear storm counters', 'clear/counters', { what: 'storm', ports: [3, 1, 2] }),
    w('clear storm counters of no port', 'clear/counters', { what: 'storm' }),
    w('clear LLDP counters', 'clear/counters', { what: 'lldp', ports: [9, 1, 9] }),
    w('clear LLDP counters, one port', 'clear/counters', { what: 'lldp', ifIndex: 12 }),
    w('clear LLDP counters, bad port', 'clear/counters', { what: 'lldp', ports: [0] }),
    w('clear nothing known', 'clear/counters', { what: 'all' }),
    w('clear a port\'s MACs', 'clear/macs', { ifIndex: 7 }),
    w('clear the MACs of no port', 'clear/macs', {}),
    w('an alarm by name', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, sampleType: 'absolute', action: 'trap', description: '  errors on 3  ' }),
    w('an alarm on no instance', 'monitor/alarm/add', { variable: 'ifInErrors', intervalSec: 30, rising: 10, falling: 1, description: 'x' }),
    w('an alarm on nothing', 'monitor/alarm/add', { intervalSec: 30, rising: 10, falling: 1, description: 'x' }),
    w('an alarm on an unknown name', 'monitor/alarm/add', { variable: 'noSuchThing.1', intervalSec: 30, rising: 10, falling: 1, description: 'x' }),
    w('an alarm with clear above raise', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 1, falling: 10, description: 'x' }),
    w('an alarm with action none', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, action: 'none', description: 'x' }),
    w('an alarm with no message', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, description: ' ' }),
    w('an alarm with a bad compare', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, sampleType: 'sum', description: 'x' }),
    w('an alarm every 0 s', 'monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 0, rising: 10, falling: 1, description: 'x' }),
    w('two alarms, the second', 'monitor/alarm/add', { variable: 'ifOutErrors.3', intervalSec: 60, rising: 5, falling: 0, description: 'second' },
      [['monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, description: 'first' }]]),
    w('remove an alarm', 'monitor/alarm/remove', { index: 1 },
      [['monitor/alarm/add', { variable: 'ifInErrors.3', intervalSec: 30, rising: 10, falling: 1, description: 'first' }]]),
    w('remove an alarm not there', 'monitor/alarm/remove', { index: 9 }),
    w('remove alarm 0', 'monitor/alarm/remove', { index: 0 }),
    w('a history on a bad port', 'monitor/history/add', { ifIndex: 1000, intervalSec: 30, buckets: 5 }),
    w('a second history', 'monitor/history/add', { ifIndex: 2, intervalSec: 30, buckets: 5 },
      [['monitor/history/add', { ifIndex: 1, intervalSec: 60, buckets: 10 }]]),
    w('remove a history not there', 'monitor/history/remove', { index: 7 }),
    w('a collector with the defaults', 'monitor/sflow/receiver', { index: 2, address: ' 192.0.2.41 ' }),
    w('a collector with a bad address', 'monitor/sflow/receiver', { index: 1, address: '192.0.2' }),
    w('a collector with a bad port', 'monitor/sflow/receiver', { index: 1, address: '192.0.2.41', port: 0 }),
    w('a collector with a small datagram', 'monitor/sflow/receiver', { index: 1, address: '192.0.2.41', maxDatagram: 100 }),
    w('remove a collector', 'monitor/sflow/receiver/remove', { index: 1 },
      [['monitor/sflow/receiver', { index: 1, address: '192.0.2.40' }], ['monitor/sflow/port', { ifIndexes: [1, 2], receiver: 1, rate: 1024, intervalSec: 20 }]]),
    w('remove a collector not there', 'monitor/sflow/receiver/remove', { index: 9 }),
    w('sample ports', 'monitor/sflow/port', { ifIndexes: [3, 4], receiver: 1, rate: 2048, intervalSec: 30 },
      [['monitor/sflow/receiver', { index: 1, address: '192.0.2.40' }]]),
    w('sample one port, no counters', 'monitor/sflow/port', { ifIndex: 5, receiver: 1, rate: 512 },
      [['monitor/sflow/receiver', { index: 1, address: '192.0.2.40' }]]),
    w('sample to a collector not set up', 'monitor/sflow/port', { ifIndexes: [3], receiver: 3, rate: 2048 }),
    w('sample no ports', 'monitor/sflow/port', { ifIndexes: [], receiver: 1, rate: 2048 }),
    w('sample a port with no sampler', 'monitor/sflow/port', { ifIndexes: [3, 998], receiver: 1, rate: 2048, intervalSec: 10 },
      [['monitor/sflow/receiver', { index: 1, address: '192.0.2.40' }]]),
    w('stop sampling a port', 'monitor/sflow/port/stop', { ifIndex: 3 },
      [['monitor/sflow/receiver', { index: 1, address: '192.0.2.40' }], ['monitor/sflow/port', { ifIndexes: [3], receiver: 1, rate: 1024, intervalSec: 20 }]]),
    w('stop sampling a bad port', 'monitor/sflow/port/stop', { ifIndex: 'x' }),
    w('PoE everything', 'phonepower/poe', { mode: 'class', legacy: true, thresholdPct: 80 }),
    w('PoE legacy off', 'phonepower/poe', { group: 1, legacy: false }),
    w('PoE bad mode', 'phonepower/poe', { mode: 'auto' }),
    w('PoE group 9', 'phonepower/poe', { group: 9, mode: 'port' }),
    w('PoE threshold 100', 'phonepower/poe', { thresholdPct: 100 }),
    w('PoE nothing', 'phonepower/poe', {}),
    w('voice policy manual', 'phonepower/voice-auto', { auto: false }),
    w('a video policy', 'phonepower/policy', { number: 3, app: 'videoconferencing', vlan: 30, priority: 4, dscp: 34, ports: [5, 2, 5] }),
    w('a policy with no ports', 'phonepower/policy', { number: 4, app: 'streamingVideo' }),
    w('a voice policy while auto', 'phonepower/policy', { number: 5, app: 'voice', vlan: 20 }, [['phonepower/voice-auto', { auto: true }]]),
    w('a policy with a bad app', 'phonepower/policy', { number: 3, app: 'music' }),
    w('a policy number 33', 'phonepower/policy', { number: 33, app: 'voice' }),
    w('a policy with a bad DSCP', 'phonepower/policy', { number: 3, app: 'voice', dscp: 64 }),
    w('a policy with a bad port', 'phonepower/policy', { number: 3, app: 'streamingVideo', ports: [0] }),
    w('a policy that exists', 'phonepower/policy', { number: 3, app: 'streamingVideo' }, [['phonepower/policy', { number: 3, app: 'videoSignaling' }]]),
    w('change a policy with no ports', 'phonepower/policy/change', { number: 3, app: 'streamingVideo', vlan: 40, ports: [1] }, [['phonepower/policy', { number: 3, app: 'videoSignaling' }]]),
    w('change a policy not there', 'phonepower/policy/change', { number: 9, app: 'streamingVideo' }),
    w('delete a policy on a port', 'phonepower/policy/delete', { number: 3 }, [['phonepower/policy', { number: 3, app: 'videoSignaling', ports: [2] }]]),
    w('delete a policy not there', 'phonepower/policy/delete', { number: 9 }),
    w('delete policy 0', 'phonepower/policy/delete', { number: 0 }),
    // routes/ipv6-settings.js
    w('IPv6 off on VLAN 1', 'ipv6/enabled', { ifIndex: 100000, on: false }),
    w('IPv6 on, after off', 'ipv6/enabled', { ifIndex: 100000, on: true }, [['ipv6/enabled', { ifIndex: 100000, on: false }]]),
    w('IPv6 on an interface that is not there', 'ipv6/enabled', { ifIndex: 100998, on: true }),
    w('IPv6 with no interface', 'ipv6/enabled', { on: true }),
    w('autoconfig off', 'ipv6/autoconfig', { ifIndex: 100000, on: false }),
    w('autoconfig on a bad ifIndex', 'ipv6/autoconfig', { ifIndex: 'x', on: true }),
    w('address without a prefix length', 'ipv6/address/add', { ifIndex: 100000, address: '2001:DB8:0:1::20' }),
    w('address with an IPv4 tail', 'ipv6/address/add', { ifIndex: 100000, address: '2001:db8::192.0.2.1', prefixLength: 96 }),
    w('address written in full', 'ipv6/address/add', { ifIndex: 100000, address: '2001:0db8:0000:0000:0000:0000:0000:0030', prefixLength: '64' }),
    w('address link-local', 'ipv6/address/add', { ifIndex: 100000, address: 'fe80::5', prefixLength: 64 }),
    w('address multicast', 'ipv6/address/add', { ifIndex: 100000, address: 'ff02::1' }),
    w('address with prefix 0', 'ipv6/address/add', { ifIndex: 100000, address: '2001:db8::40', prefixLength: 0 }),
    w('address with prefix 129', 'ipv6/address/add', { ifIndex: 100000, address: '2001:db8::40', prefixLength: 129 }),
    w('address with two ::', 'ipv6/address/add', { ifIndex: 100000, address: '2001::db8::1' }),
    w('address with a bad word', 'ipv6/address/add', { ifIndex: 100000, address: '2001:db8::12345' }),
    w('address with nine words', 'ipv6/address/add', { ifIndex: 100000, address: '1:2:3:4:5:6:7:8:9' }),
    w('address with eight words and ::', 'ipv6/address/add', { ifIndex: 100000, address: '1:2:3:4::5:6:7:8' }),
    w('address with a bad IPv4 tail', 'ipv6/address/add', { ifIndex: 100000, address: '::ffff:300.1.1.1' }),
    w('address not text', 'ipv6/address/add', { ifIndex: 100000, address: 12 }),
    w('address missing', 'ipv6/address/add', { ifIndex: 100000 }),
    w('remove an address not there', 'ipv6/address/remove', { address: '2001:db8::99' }),
    w('remove a bad address', 'ipv6/address/remove', { address: 'nope' }),
    w('default route with a metric', 'ipv6/route/add', { dest: '::', prefixLength: 0, nextHop: 'fe80::1', ifIndex: 100000, cost: 10 }),
    w('route with an empty metric', 'ipv6/route/add', { dest: '2001:db8:200::', prefixLength: 48, nextHop: 'fe80::2', ifIndex: 100000, cost: '' }),
    w('route with metric 0', 'ipv6/route/add', { dest: '2001:db8:200::', prefixLength: 48, nextHop: 'fe80::2', ifIndex: 100000, cost: 0 }),
    w('route with metric 256', 'ipv6/route/add', { dest: '2001:db8:200::', prefixLength: 48, nextHop: 'fe80::2', ifIndex: 100000, cost: 256 }),
    w('route without a prefix length', 'ipv6/route/add', { dest: '2001:db8:200::', nextHop: 'fe80::2', ifIndex: 100000 }),
    w('route with a bad next hop', 'ipv6/route/add', { dest: '2001:db8:200::', prefixLength: 48, nextHop: '10.0.0.1', ifIndex: 100000 }),
    w('route without an interface', 'ipv6/route/add', { dest: '2001:db8:200::', prefixLength: 48, nextHop: 'fe80::2' }),
    w('remove a route', 'ipv6/route/remove', { index: '2.16.32.1.13.184.1.0.0.0.0.0.0.0.0.0.0.0.48.2.16.254.128.0.0.0.0.0.0.0.0.0.0.0.0.0.1.100000' }),
    w('remove a route with a bad index', 'ipv6/route/remove', { index: '1.4.10.0.0.1' }),
    w('remove a route with no index', 'ipv6/route/remove', {}),
    w('add a DNS server', 'ipv6/dns/add', { address: '2001:db8::53' }),
    w('add a multicast DNS server', 'ipv6/dns/add', { address: 'ff05::1:3' }),
    w('add a bad DNS server', 'ipv6/dns/add', { address: '192.0.2.53' }),
    w('remove a DNS server', 'ipv6/dns/remove', { index: '1.0.1.2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.83' }),
    w('remove a DNS server with a bad index', 'ipv6/dns/remove', { index: '2.16.1' }),
    w('remove a DNS server with a number', 'ipv6/dns/remove', { index: 5 }),
    // routes/security-settings.js
    w('multicast: all three', 'security/multicast', { enabled: false, querier: 1, mld: 'yes' }),
    w('multicast: nothing', 'security/multicast', {}),
    w('multicast: nulls only', 'security/multicast', { enabled: null }),
    w('snooping on VLAN 1, IPv6, every column', 'security/snoop-vlan', { family: 'ipv6', vlan: 1, enabled: true, routerLearn: false, immediateLeave: true }),
    w('snooping, VLAN as text', 'security/snoop-vlan', { family: 'ipv4', vlan: '1', routerLearn: 0 }),
    w('snooping, bad family', 'security/snoop-vlan', { family: 'ipx', vlan: 1, enabled: true }),
    w('snooping, VLAN 4095', 'security/snoop-vlan', { family: 'ipv4', vlan: 4095, enabled: true }),
    w('snooping, a VLAN not there', 'security/snoop-vlan', { family: 'ipv4', vlan: 3999, enabled: true }),
    w('querier, every column', 'security/querier', { vlan: 1, enabled: true, address: '192.0.2.10', version: '3', election: false }),
    w('querier, the switch chooses the address', 'security/querier', { vlan: 1, address: '' }),
    w('querier, bad address', 'security/querier', { vlan: 1, address: '192.0.2.300' }),
    w('querier, version 1', 'security/querier', { vlan: 1, version: 1 }),
    w('querier, nothing', 'security/querier', { vlan: 1 }),
    w('DHCP snooping, every column', 'security/dhcp', { enabled: false, verifyMac: true, file: 0 }),
    w('DHCP snooping off on VLAN 1', 'security/dhcp-vlan', { vlan: 1, on: false }),
    w('DHCP snooping, bad VLAN', 'security/dhcp-vlan', { vlan: 'x', on: true }),
    w('DHCP trust off', 'security/dhcp-trust', { ifIndex: 2, on: false }),
    w('DHCP trust, bad port', 'security/dhcp-trust', { ifIndex: -1, on: true }),
    w('ARP, every column', 'security/arp', { enabled: true, validation: true, logInterval: '60' }),
    w('ARP, log interval too long', 'security/arp', { logInterval: 86401 }),
    w('ARP, log interval not whole', 'security/arp', { logInterval: 1.5 }),
    w('ARP on VLAN 1 with a list', 'security/arp-vlan', { vlan: 1, on: true, list: 'lab-list' }),
    w('ARP off on VLAN 1', 'security/arp-vlan', { vlan: 1, on: false }),
    w('ARP VLAN list only', 'security/arp-vlan', { vlan: 1, list: 'lab.list_2' }),
    w('ARP VLAN list cleared', 'security/arp-vlan', { vlan: 1, list: '' }),
    w('ARP VLAN nothing', 'security/arp-vlan', { vlan: 1 }),
    w('ARP VLAN bad list name', 'security/arp-vlan', { vlan: 1, list: 'no spaces' }),
    w('ARP trust off', 'security/arp-trust', { ifIndex: 3, on: 0 }),
    w('ARP list entry, MAC with dots', 'security/arp-list/add', { name: ' lab ', ip: ' 192.0.2.7 ', mac: '0011.2233.44AA' }),
    w('ARP list entry, bad MAC', 'security/arp-list/add', { name: 'lab', ip: '192.0.2.7', mac: '00:11:22' }),
    w('ARP list entry, bad address', 'security/arp-list/add', { name: 'lab', ip: '192.0.2', mac: '00:11:22:33:44:55' }),
    w('ARP list entry, long name', 'security/arp-list/add', { name: 'x'.repeat(33), ip: '192.0.2.7', mac: '00:11:22:33:44:55' }),
    w('remove an ARP list entry not there', 'security/arp-list/remove', { name: 'lab', ip: '192.0.2.8' }),
    w('IP source guard off', 'security/ipsg', { enabled: false }),
    w('IP source guard off on a port', 'security/ipsg-port', { ifIndex: 2, on: false }),
    w('DoS, every column', 'security/dos', { mode: 'all', reservedMartian: true, synFin: false, synMode: 'block', synThreshold: 100, synRecovery: '30' }),
    w('DoS off with the reserved check', 'security/dos', { mode: 'off', reservedMartian: true }),
    w('DoS reserved check alone', 'security/dos', { reservedMartian: false }),
    w('DoS reserved check, after DoS off', 'security/dos', { reservedMartian: false }, [['security/dos', { mode: 'off' }]]),
    w('DoS bad mode', 'security/dos', { mode: 'on' }),
    w('DoS bad SYN mode', 'security/dos', { synMode: 'drop' }),
    w('DoS SYN threshold 0', 'security/dos', { synThreshold: 0 }),
    w('DoS recovery 65536', 'security/dos', { synRecovery: 65536 }),
    w('DoS nothing', 'security/dos', {}),
    w('known attack off', 'security/dos-attack', { attack: '3', on: false }),
    w('known attack 4', 'security/dos-attack', { attack: 4, on: true }),
    w('known attack, DoS off', 'security/dos-attack', { attack: 2, on: true }, [['security/dos', { mode: 'off' }]]),
    w('dropped range, bad mask', 'security/martian/add', { ip: '203.0.113.0', mask: '255.0.255.0' }),
    w('dropped range, host mask', 'security/martian/add', { ip: '198.51.100.7', mask: '255.255.255.255' }),
    w('dropped range, DoS off', 'security/martian/add', { ip: '198.51.100.0', mask: '255.255.255.0' }, [['security/dos', { mode: 'off' }]]),
    w('dropped range holding this PC', 'security/martian/add', { ip: '0.0.0.0', mask: '0.0.0.0' }),
    w('remove a dropped range not there', 'security/martian/remove', { ip: '198.51.100.0', mask: '255.255.255.0' }),
    w('remove a dropped range, bad mask', 'security/martian/remove', { ip: '198.51.100.0', mask: '255.255.255.1' }),
    // routes/qos-settings.js
    w('QoS advanced', 'qos/mode', { mode: 'advanced' }),
    w('QoS off', 'qos/mode', { mode: 'disable' }),
    w('QoS bad mode', 'qos/mode', { mode: 'on' }),
    w('trust cos-dscp, advanced mode', 'qos/trust', { trust: 'cos-dscp' }, [['qos/mode', { mode: 'advanced' }]]),
    w('trust bad', 'qos/trust', { trust: 'ip' }),
    w('port trust off', 'qos/port-trust', { ifIndex: 2, on: false }),
    w('port trust on a VLAN', 'qos/port-trust', { ifIndex: 100001, on: true }),
    w('port shaper off', 'qos/port-shaper', { ifIndex: 1, cir: 0 }),
    w('port shaper off, after on', 'qos/port-shaper', { ifIndex: 1, cir: '0' }, [['qos/port-shaper', { ifIndex: 1, cir: 64 }]]),
    w('port shaper, default burst', 'qos/port-shaper', { ifIndex: 2, cir: '64000', cbs: '' }),
    w('port shaper, slow', 'qos/port-shaper', { ifIndex: 2, cir: 63 }),
    w('port shaper, no rate', 'qos/port-shaper', { ifIndex: 2 }),
    w('port shaper, null rate', 'qos/port-shaper', { ifIndex: 2, cir: null }),
    w('port shaper, burst too big', 'qos/port-shaper', { ifIndex: 2, cir: 1000, cbs: 16769021 }),
    w('rate limit off', 'qos/rate-limit', { ifIndex: 3, rate: 0 }),
    w('rate limit, no rate', 'qos/rate-limit', { ifIndex: 3 }),
    w('rate limit too fast', 'qos/rate-limit', { ifIndex: 3, rate: 10000001 }),
    w('queue shaper on queue 8, default burst', 'qos/queue-shaper', { ifIndex: 2, queue: 8, cir: 2000 }),
    w('queue shaper, second queue on the same port', 'qos/queue-shaper', { ifIndex: 1, queue: 3, cir: 500, cbs: 8192 },
      [['qos/queue-shaper', { ifIndex: 1, queue: 1, cir: 100000, cbs: 4096 }]]),
    w('queue shaper off, the last one', 'qos/queue-shaper', { ifIndex: 1, queue: 1, cir: 0 },
      [['qos/queue-shaper', { ifIndex: 1, queue: 1, cir: 100000, cbs: 4096 }]]),
    w('queue shaper off, one left', 'qos/queue-shaper', { ifIndex: 1, queue: 1, cir: 0 },
      [['qos/queue-shaper', { ifIndex: 1, queue: 1, cir: 100000 }], ['qos/queue-shaper', { ifIndex: 1, queue: 2, cir: 100000 }]]),
    w('queue shaper off with no profile', 'qos/queue-shaper', { ifIndex: 4, queue: 2, cir: 0 }),
    w('queue shaper, queue 9', 'qos/queue-shaper', { ifIndex: 1, queue: 9, cir: 100 }),
    w('queue shaper, no queue', 'qos/queue-shaper', { ifIndex: 1, cir: 100 }),
    w('CoS 0 to queue 1', 'qos/cos-map', { cos: 0, queue: 1 }),
    w('CoS missing', 'qos/cos-map', { queue: 1 }),
    w('CoS 8', 'qos/cos-map', { cos: 8, queue: 1 }),
    w('CoS to queue 0', 'qos/cos-map', { cos: 1, queue: 0 }),
    w('DSCP 63 to queue 8', 'qos/dscp-map', { dscp: '63', queue: '8' }),
    w('DSCP missing', 'qos/dscp-map', { queue: 2 }),
    w('DSCP 64', 'qos/dscp-map', { dscp: 64, queue: 2 }),
    w('restore the DSCP map', 'qos/restore-map', { map: 'dscp' }),
    w('restore the CoS map after a change', 'qos/restore-map', { map: 'cos' }, [['qos/cos-map', { cos: 0, queue: 4 }], ['qos/cos-map', { cos: 7, queue: 1 }]]),
    w('restore a bad map', 'qos/restore-map', { map: 'ip' }),
    // routes/port-features.js
    w('PoE off with a limit', 'ports/poe', { port: 3, admin: false, limitMw: 15400 }),
    w('PoE priority on group 2', 'ports/poe', { group: '2', port: '1', priority: 'critical' }),
    w('PoE null priority, nothing else', 'ports/poe', { port: 1, priority: null }),
    w('PoE bad priority', 'ports/poe', { port: 1, priority: 'top' }),
    w('PoE limit too big', 'ports/poe', { port: 1, limitMw: 100001 }),
    w('PoE limit not whole', 'ports/poe', { port: 1, limitMw: 1.5 }),
    w('PoE no port', 'ports/poe', { admin: true }),
    w('port security, every value', 'ports/security', { ifIndex: 4, locked: true, mode: 'dynamic', maxMacs: '10' }),
    w('port security unlock', 'ports/security', { ifIndex: 4, locked: 0 }),
    w('port security bad mode', 'ports/security', { ifIndex: 4, mode: 'lock' }),
    w('port security too many', 'ports/security', { ifIndex: 4, maxMacs: 257 }),
    w('port security nothing', 'ports/security', { ifIndex: 4 }),
    w('port security on a VLAN', 'ports/security', { ifIndex: 100001, locked: true }),
    w('storm multicast off', 'ports/storm', { ifIndex: 2, traffic: 'multicastAll', rate: 0 }),
    w('storm all', 'ports/storm', { ifIndex: 2, traffic: 'all', rate: '5000' }),
    w('storm no rate', 'ports/storm', { ifIndex: 2, traffic: 'broadcast' }),
    w('storm null rate', 'ports/storm', { ifIndex: 2, traffic: 'broadcast', rate: null }),
    w('storm bad traffic', 'ports/storm', { ifIndex: 2, traffic: 'unicast', rate: 1 }),
    w('storm too fast', 'ports/storm', { ifIndex: 2, traffic: 'broadcast', rate: 10000001 }),
    w('errdisable 30 s', 'ports/errdisable/interval', { seconds: '30' }),
    w('errdisable 29 s', 'ports/errdisable/interval', { seconds: 29 }),
    w('errdisable no seconds', 'ports/errdisable/interval', {}),
    w('errdisable cause by number', 'ports/errdisable/cause', { cause: 2, on: 1 }),
    w('errdisable cause unknown', 'ports/errdisable/cause', { cause: 'heat', on: true }),
    w('CDP off', 'ports/global', { feature: 'cdp', on: false }),
    w('EEE on', 'ports/global', { feature: 'eee', on: 'yes' }),
    w('global bad feature', 'ports/global', { feature: 'stp', on: true }),
    w('discovery, all three', 'ports/discovery', { ifIndex: 5, lldp: 'rxOnly', cdp: false, eee: 1 }),
    w('discovery, CDP alone', 'ports/discovery', { ifIndex: 5, cdp: true }),
    w('discovery, nothing', 'ports/discovery', { ifIndex: 5, lldp: null }),
    w('discovery, bad LLDP', 'ports/discovery', { ifIndex: 5, lldp: 'on', cdp: true }),
    w('discovery, bad port', 'ports/discovery', { ifIndex: 0, eee: true }),
    w('LLDP items, basic none', 'ports/lldp-tlvs', { ifIndex: 6, basic: [] }),
    w('LLDP items, nothing named', 'ports/lldp-tlvs', { ifIndex: 6, med: null }),
    w('LLDP items, not a list', 'ports/lldp-tlvs', { ifIndex: 6, dot3: 'macPhy' }),
    w('LLDP items, unknown', 'ports/lldp-tlvs', { ifIndex: 6, basic: ['colour'] }),
    w('LLDP-MED without capabilities', 'ports/lldp-tlvs', { ifIndex: 6, med: ['networkPolicy'] }),
    w('location ELIN', 'ports/lldp-location', { ifIndex: 7, kind: 'elin', value: ' 1234567890 ' }),
    w('location ELIN short', 'ports/lldp-location', { ifIndex: 7, kind: 'elin', value: '12345' }),
    w('location coordinate', 'ports/lldp-location', { ifIndex: 7, kind: 'coordinate', value: '00112233-44556677:8899aabb.CCDDEEFF' }),
    w('location coordinate short', 'ports/lldp-location', { ifIndex: 7, kind: 'coordinate', value: 'abcd' }),
    w('location civic, parts in the order sent', 'ports/lldp-location', { ifIndex: 7, kind: 'civic', value: { city: 'Springfield', country: 'us', state: 'IL', street: ' ' } }),
    w('location civic, bad country', 'ports/lldp-location', { ifIndex: 7, kind: 'civic', value: { country: 'USA' } }),
    w('location civic, unknown part', 'ports/lldp-location', { ifIndex: 7, kind: 'civic', value: { country: 'DE', planet: 'Earth' } }),
    w('location civic cleared', 'ports/lldp-location', { ifIndex: 7, kind: 'civic', value: { country: '', city: null } }),
    w('location cleared', 'ports/lldp-location', { ifIndex: 7, kind: 'elin', value: '' }),
    w('location bad kind', 'ports/lldp-location', { ifIndex: 7, kind: 'gps', value: '1' }),
    w('mirror session 5', 'ports/mirror/add', { session: 5, dest: 10, sources: [{ ifIndex: 11 }] }),
    w('mirror no session', 'ports/mirror/add', { dest: 10, sources: [{ ifIndex: 11 }] }),
    w('mirror no sources', 'ports/mirror/add', { session: 2, dest: 10, sources: [] }),
    w('mirror to itself', 'ports/mirror/add', { session: 2, dest: 10, sources: [{ ifIndex: 10 }] }),
    w('mirror bad direction', 'ports/mirror/add', { session: 2, dest: 10, sources: [{ ifIndex: 11, direction: 'up' }] }),
    w('mirror two sources', 'ports/mirror/add', { session: 3, dest: 12, sources: [{ ifIndex: 13, direction: 'rx' }, { ifIndex: 14, direction: 'tx' }] }),
    w('mirror source added', 'ports/mirror/source/add', { session: 3, ifIndex: 15 },
      [['ports/mirror/add', { session: 3, dest: 12, sources: [{ ifIndex: 13 }] }]]),
    w('mirror source, no session', 'ports/mirror/source/add', { session: 4, ifIndex: 15 }),
    w('mirror source, bad direction', 'ports/mirror/source/add', { session: 3, ifIndex: 15, direction: 'sideways' }),
    w('mirror source removed', 'ports/mirror/source/remove', { session: 3, ifIndex: 13 },
      [['ports/mirror/add', { session: 3, dest: 12, sources: [{ ifIndex: 13 }, { ifIndex: 14 }] }]]),
    w('mirror source, the only one', 'ports/mirror/source/remove', { session: 3, ifIndex: 13 },
      [['ports/mirror/add', { session: 3, dest: 12, sources: [{ ifIndex: 13 }] }]]),
    w('mirror source, not in it', 'ports/mirror/source/remove', { session: 3, ifIndex: 20 }),
    w('mirror removed', 'ports/mirror/remove', { session: 3 },
      [['ports/mirror/add', { session: 3, dest: 12, sources: [{ ifIndex: 13 }, { ifIndex: 14 }] }]]),
    w('mirror remove, none', 'ports/mirror/remove', { session: '4' }),
    w('loopback interval', 'ports/loopback', { intervalSec: '10' }),
    w('loopback on and interval', 'ports/loopback', { on: true, intervalSec: 60 }),
    w('loopback interval 4', 'ports/loopback', { intervalSec: 4 }),
    w('loopback nothing', 'ports/loopback', { on: null }),
    w('loopback port off', 'ports/loopback/port', { ifIndex: 8, on: false }),
    w('jumbo on', 'ports/jumbo', { on: true }),
    w('protected port', 'ports/protected', { ifIndex: 9, on: true }),
    w('protected bad port', 'ports/protected', { ifIndex: 'x', on: true }),
    w('UDLD aggressive, 30 s', 'ports/udld', { mode: 'aggressive', messageTimeSec: '30' }),
    w('UDLD bad time', 'ports/udld', { messageTimeSec: 20 }),
    w('UDLD bad mode', 'ports/udld', { mode: 'on' }),
    w('UDLD nothing', 'ports/udld', {}),
    w('port UDLD default', 'ports/udld/port', { ifIndex: 9, mode: 'default' }),
    w('port UDLD bad', 'ports/udld/port', { ifIndex: 9, mode: 'on' }),
    w('green both', 'ports/green', { energyDetect: true, shortReach: false }),
    w('green nothing', 'ports/green', { shortReach: null }),
    w('port green energy detect off', 'ports/green/port', { ifIndex: 9, kind: 'energyDetect', on: false }),
    w('port green bad kind', 'ports/green/port', { ifIndex: 9, kind: 'eee', on: true }),
    w('cable test bad kind', 'ports/cable-test', { ifIndex: 1, kind: 'quick' }),
    w('cable test bad port', 'ports/cable-test', { ifIndex: 1000 }),
    // routes/access.js (the SSH host key stays with Node)
    w('banner with line ends', 'access/banner', { banner: 'motd', text: 'Authorised use only.\nAll access is logged.\r\n' }),
    w('banner over two sections', 'access/banner', { banner: 'login', text: 'é'.repeat(100) + 'x'.repeat(100) }),
    w('banner cleared', 'access/banner', { banner: 'exec', text: '' }),
    w('banner too long', 'access/banner', { banner: 'motd', text: 'x'.repeat(2001) }),
    w('banner too long in sections', 'access/banner', { banner: 'motd', text: 'é'.repeat(990) + 'x'.repeat(19) }),
    w('banner unknown', 'access/banner', { banner: 'welcome', text: 'hi' }),
    w('banner shown on SSH', 'access/banner/show', { banner: 'login', way: 'ssh', on: 1 }),
    w('banner shown, bad way', 'access/banner/show', { banner: 'login', way: 'web', on: true }),
    w('lockout on', 'access/lockout', { on: true, attempts: 5, withinSec: '60', blockSec: 300 }),
    w('lockout off', 'access/lockout', { on: false }),
    w('lockout, no attempts', 'access/lockout', { on: true, withinSec: 60, blockSec: 300 }),
    w('lockout, too many attempts', 'access/lockout', { on: true, attempts: 101, withinSec: 60, blockSec: 300 }),
    w('lockout, long block', 'access/lockout', { on: true, attempts: 3, withinSec: 60, blockSec: 65536 }),
    w('SSH idle 10 minutes', 'access/signin', { setting: 'sshIdleSec', value: 600 }),
    w('console idle off with null', 'access/signin', { setting: 'consoleIdleSec', value: null }),
    w('sign-in delay, no value', 'access/signin', { setting: 'delaySec' }),
    w('sign-in delay 5', 'access/signin', { setting: 'delaySec', value: '5' }),
    w('password expiry 366 days', 'access/signin', { setting: 'passwordDays', value: 366 }),
    w('web session limit', 'access/signin', { setting: 'webMaxSec', value: 3600 }),
    w('sign-in setting unknown', 'access/signin', { setting: 'idle', value: 60 }),
    w('end the block', 'access/lockout/end', {}),
    w('certificate 3', 'access/certificate', { id: 3, commonName: 'sw', days: 365, keyBits: 2048 }),
    w('certificate, 10 days', 'access/certificate', { id: 2, commonName: 'sw', days: 10, keyBits: 2048 }),
    w('certificate, 1024 bits', 'access/certificate', { id: 2, commonName: 'sw', days: 365, keyBits: 1024 }),
    w('certificate, no name', 'access/certificate', { id: 2, commonName: '  ', days: 365, keyBits: 2048 }),
    w('certificate, bad country', 'access/certificate', { id: 2, commonName: 'sw', country: 'USA', days: 365, keyBits: 3072, inUse: true }),
    w('certificate made', 'access/certificate', { id: 2, commonName: 'switch.lab', organization: 'Lab', country: 'de', days: '730', keyBits: '2048', inUse: true }),
    w('certificate 1 without confirming', 'access/certificate', { id: 1, commonName: 'sw', days: 365, keyBits: 2048 }),
    w('signing request', 'access/certificate/request', { id: 2, commonName: 'switch.lab', unit: 'IT', locality: ' Berlin ' }),
    w('signing request, long name', 'access/certificate/request', { id: 2, commonName: 'x'.repeat(65) }),
    w('signing request, no slot', 'access/certificate/request', { commonName: 'sw' }),
    w('import, not PEM', 'access/certificate/import', { id: 2, certificate: 'hello' }),
    w('import, empty PEM', 'access/certificate/import', { id: 2, certificate: '-----BEGIN CERTIFICATE-----\n \n-----END CERTIFICATE-----' }),
    w('import, a certificate', 'access/certificate/import', { id: 2, certificate: '-----BEGIN CERTIFICATE-----\nMIIDBzCCAe+gAwIBAgIUeOzS/Fs680UDO0kyyXqSuEWLX6EwDQYJKoZIhvcNAQEL\nBQAwEzERMA8GA1UEAwwIc2JzLXRlc3QwHhcNMjYxMjA2MDQ1MTE3WhcNMzYxMjAz\nMDQ1MTE3WjATMREwDwYDVQQDDAhzYnMtdGVzdDCCASIwDQYJKoZIhvcNAQEBBQAD\nggEPADCCAQoCggEBAKf5KeFKIZjYWbtLjnZyWvsXkK/t9taxAuPcsS4HPxw2Ds5O\nUA+EWDMk93RpXEp3tdNaT6vZo5q9Q7/GhAnOb/ngGqCLrvVDQFEXAW+HLiGJk0Hg\n0nJY3mw6TmE+prI3BAkOFjR2ldzhR94wom/dXv+rZw9/MXtcFyMcQdGGNfUI5fah\nkYg/sOjxtLS4tu1TyIU11IqxCTv1xFzrgjJ+KzFnjVLsEUVTtOWxMDkdazHv1jkM\nauhizHwg9yMa/mM+r3vEoqjLAP//FDpFSQh/uB9F1I5U9ygpj1aHRwMKZuzuYURl\nqkSdrUUoVDhN7n8DQpiZ43IoTRs4UrU5f2Hs/8sCAwEAAaNTMFEwHQYDVR0OBBYE\nFEYLYJhTLd9dX7jOwhvA5VxLyaSiMB8GA1UdIwQYMBaAFEYLYJhTLd9dX7jOwhvA\n5VxLyaSiMA8GA1UdEwEB/wQFMAMBAf8wDQYJKoZIhvcNAQELBQADggEBABsRRlmJ\ncSCk+9XlI5D8s5ldv4VKi3g5OETfLuqklBAFNIgEgATuuTqPO/LlvsWl2lvK7Hpj\n7GjQKoX+NLUDkDfz9OBUyY/c+dgoADsxdOxEED1ziu3r5ZPb9iXa5SAlGGHl0G6E\nqmwDfVW8cKOts1iBW8aRX80raDW/K5fU1pRUNcMrnBaCH1/QL0+ehduLP8wzIO3E\nmReZwTa5OhGqiv+gQ8mLqDilQip24hGqiVhUPtw4cEVXm32xi5qWBkFHTHLKEbKA\n+XDO1NFYQhj8KEFds7NcdZpeJpG8DJ6C0sjABXq8iA8bDv3t5TV0JBej3uv/iMTB\nPw0Ht/ayFNcBSbc=\n-----END CERTIFICATE-----\n', inUse: true }),
    w('MACs', 'access/ssh-algorithms', { kind: 'mac', list: ['hmac-sha2-512', 'hmac-sha2-256'] }),
    w('host keys, old ones only', 'access/ssh-algorithms', { kind: 'hostkey', list: ['ssh-rsa'] }),
    w('algorithms, unknown', 'access/ssh-algorithms', { kind: 'enc', list: ['aes128-ctr', 'aes128-cbc'] }),
    w('algorithms, twice', 'access/ssh-algorithms', { kind: 'kex', list: ['diffie-hellman-group16-sha512', 'diffie-hellman-group16-sha512'] }),
    w('algorithms, none', 'access/ssh-algorithms', { kind: 'mac', list: [] }),
    w('algorithms, bad kind', 'access/ssh-algorithms', { kind: 'cipher', list: ['aes128-ctr'] }),
    w('SSH key Ed25519', 'access/ssh-key', { user: 'sbstest', key: '  ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPB/OZWCdFrxf7JWIZqFXP74YwV/VFmi8uTSw9zTnfaq test  ' }),
    w('SSH key ECDSA', 'access/ssh-key', { user: 'sbstest', key: 'ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBISsbOZj4OxbR2b2OfpRHAWlq+bR/4KPske+7iVJJV6YZB2kqCN1E6Wqth5Dmgum1XJn58LqScUQC98roj6yre8= test' }),
    w('SSH key private', 'access/ssh-key', { user: 'sbstest', key: '-----BEGIN OPENSSH PRIVATE KEY-----' }),
    w('SSH key cut off', 'access/ssh-key', { user: 'sbstest', key: 'ssh-rsa AAAAC3NzaC1lZDI1NTE5AAAAIPB/OZWCdFrxf7JWIZqFXP74YwV/VFmi8uTSw9zTnfaq' }),
    w('SSH key not a key', 'access/ssh-key', { user: 'sbstest', key: 'hello there' }),
    w('SSH key, user with a space', 'access/ssh-key', { user: 'sbs test', key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPB/OZWCdFrxf7JWIZqFXP74YwV/VFmi8uTSw9zTnfaq test' }),
    w('SSH key, no user', 'access/ssh-key', { key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPB/OZWCdFrxf7JWIZqFXP74YwV/VFmi8uTSw9zTnfaq test' }),
    w('SSH key delete, none', 'access/ssh-key/delete', { user: 'nobody' }),
    w('SSH key sign-in on', 'access/ssh-key/option', { option: 'keyAuth', on: true }),
    w('SSH key sign-in, bad option', 'access/ssh-key/option', { option: 'password', on: true }),
    // routes/snmp.js /api/snmp/set (an unusual type or value is Node's, behind Go)
    w('raw SET of an integer by name', 'snmp/set', { varbinds: [{ oid: 'rlLldpEnabled.0', type: 'Integer', value: '2' }] }),
    w('raw SET of two values', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'OctetString', value: 'Lab rack 2' }, { oid: '1.3.6.1.2.1.1.4.0', type: 'OCTET STRING', valueHex: '6e 6f 63' }] }),
    w('raw SET, odd hex', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'OctetString', valueHex: 'abc' }] }),
    w('raw SET, unknown type', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'String', value: 'x' }] }),
    w('raw SET, no type', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', value: 'x' }] }),
    w('raw SET, unknown name', 'snmp/set', { varbinds: [{ oid: 'noSuchThing.0', type: 'Integer', value: 1 }] }),
    w('raw SET, a MAC as text', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.17.5.1.1.1.0.17.34.51.68.85.0', type: 'OctetString', value: '00-11-22-33-44-55' }] }),
    w('raw SET, a gauge', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.4.1.9.6.1.101.74.6.0', type: 'Gauge32', value: 600 }] }),
    w('raw SET, an address', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.4.21.1.7.10.0.0.0', type: 'IpAddress', value: '10.0.0.254' }] }),
    w('raw SET, an integer that is not one', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'Integer', value: 'abc' }] }),
    w('raw SET, a gauge out of range', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'Gauge32', value: -1 }] }),
    w('raw SET, a decimal, then an unknown type', 'snmp/set', { varbinds: [{ oid: '1.3.6.1.2.1.1.6.0', type: 'Integer', value: 1.5 }, { oid: '1.3.6.1.2.1.1.6.0', type: 'Nope', value: 1 }] }),
    w('raw SET, nothing', 'snmp/set', { varbinds: [] }),
    // routes/ports.js /api/port/admin
    w('port 3 down', 'port/admin', { ifIndex: 3, action: 'down' }),
    w('port 3 up, as text', 'port/admin', { ifIndex: '3', action: 'up' }),
    w('port admin, bad action', 'port/admin', { ifIndex: 3, action: 'off' }),
    w('port admin, no port', 'port/admin', { action: 'up' }),
    w('port admin, null port', 'port/admin', { ifIndex: null, action: 'up' }),
    // routes/ports.js /api/port/poe
    w('PoE off on port 2', 'port/poe', { group: 1, port: 2, action: 'off' }),
    w('PoE on on port 2, as text, no group', 'port/poe', { port: '2', action: 'on' }),
    w('PoE bounce on port 2', 'port/poe', { group: 1, port: 2, action: 'bounce' }),
    w('PoE with no action and a null port', 'port/poe', { port: null, action: null }),
    w('PoE, no port', 'port/poe', { action: 'on' }),
    // routes/aaa.js
    w('RADIUS add with a key, not confirmed', 'aaa/radius', { address: '192.0.2.50', key: 'sbs-test' }),
    w('RADIUS add with a key, confirmed', 'aaa/radius', { address: '192.0.2.50', key: 'sbs-test', confirm: true, timeout: 5, retries: '3', deadtime: '', priority: null, usage: 'Login' }),
    w('RADIUS edit, global key, other ports', 'aaa/radius', { address: ' 192.0.2.50 ', authPort: '1645', acctPort: 1646, edit: true, useGlobalKey: true, usage: '802.1X' }),
    w('RADIUS add, a timeout that is not whole', 'aaa/radius', { address: '192.0.2.51', timeout: 2.5 }),
    w('RADIUS add, no address', 'aaa/radius', { key: 'x' }),
    w('RADIUS add, a name for an address', 'aaa/radius', { address: 'radius.example' }),
    w('RADIUS add, an address out of range', 'aaa/radius', { address: '192.0.2.256' }),
    w('RADIUS delete', 'aaa/radius/delete', { address: '192.0.2.50', authPort: 'x' }),
    w('RADIUS delete, IPv6', 'aaa/radius/delete', { address: '2001:db8::1' }),
    w('RADIUS delete, no address', 'aaa/radius/delete', {}),
    w('TACACS add, global key, port 4949', 'aaa/tacacs', { address: '192.0.2.60', useGlobalKey: 1, port: '4949', timeout: 10, priority: 2 }),
    w('TACACS add with a key, not confirmed', 'aaa/tacacs', { address: '192.0.2.60', key: 'k' }),
    w('TACACS edit, key confirmed', 'aaa/tacacs', { address: '192.0.2.60', key: 'k', confirm: 'yes', edit: 1 }),
    w('TACACS delete', 'aaa/tacacs/delete', { address: '192.0.2.60' }),
    w('TACACS delete, a name', 'aaa/tacacs/delete', { address: 'tacacs.example' }),
    // routes/maint.js
    w('reboot in an hour', 'maint/reboot', { seconds: 3600 }),
    w('reboot in 90.7 s, as text', 'maint/reboot', { seconds: '90.7' }),
    w('reboot, more than a day ahead', 'maint/reboot', { seconds: 86401 }),
    w('reboot, cancelled', 'maint/reboot/cancel', {}),
    w('next boot image2 on unit 1', 'maint/next-boot', { unit: 1, image: 'image2' }),
    w('next boot image1, no unit', 'maint/next-boot', { image: 'image1' }),
    w('next boot, an unknown image', 'maint/next-boot', { unit: 1, image: 'image3' }),
    w('maint, no target', 'maint/reboot/cancel', { target: {} }),
    // routes/flash.js
    w('flash delete', 'flash/delete', { fileName: 'sbs-test.txt' }),
    w('flash delete, a name with an accent', 'flash/delete', { fileName: 'caf\u00e9.cfg' }),
    w('flash delete, no name', 'flash/delete', { fileName: '' }),
    // routes/opc.js
    w('capture made, linear, every limit', 'opc/configure', { name: 'sbs-test', bufferType: 'linear', filter: 'any', bufferSizeMb: 2, limitDurationSec: 60, limitPackets: 1000, limitMaxLen: 128, direction: 'in' }),
    w('capture made, circular, ACL filter, limits as text', 'opc/configure', { name: 'sbs-test2', bufferType: 'circular', filter: 'acl', aclName: 'pnp', limitPackets: '50', direction: 'none' }),
    w('capture changed, existing, out', 'opc/configure', { name: 'sbs-test', existing: true, filter: 'none', direction: 'out' }),
    w('capture made, a buffer size that is not whole', 'opc/configure', { name: 'sbs-test3', bufferSizeMb: 1.5 }),
    w('capture made, no name', 'opc/configure', { bufferType: 'linear' }),
    w('capture started', 'opc/action', { name: 'sbs-test', action: 'start' }),
    w('capture, an unknown action', 'opc/action', { name: 'sbs-test', action: 'pause' }),
    w('capture, no name for the action', 'opc/action', { action: 'stop' }),
    w('capture deleted', 'opc/delete', { name: 'sbs-test' }),
    w('capture deleted, no name', 'opc/delete', {}),
    // routes/diag.js: the refusals, and a traceroute removed (a run itself
    // waits on the switch, and a started one is named by the clock)
    w('ping, no address', 'diag/ping', {}),
    w('ping, a name for the address', 'diag/ping', { address: 'switch.example' }),
    w('ping, 11 echoes', 'diag/ping', { address: '192.0.2.1', count: 11 }),
    w('ping, a timeout of 100 ms', 'diag/ping', { address: '192.0.2.1', timeoutMs: 100 }),
    w('ping, half an echo', 'diag/ping', { address: '192.0.2.1', count: 1.5 }),
    w('traceroute, a bad address', 'diag/traceroute/start', { address: '192.0.2.256' }),
    w('traceroute, 31 hops', 'diag/traceroute/start', { address: '192.0.2.1', maxHops: 31 }),
    w('traceroute removed', 'diag/traceroute/stop', { test: 'sbs-abcd1234' }),
    w('traceroute removed, not ours', 'diag/traceroute/stop', { test: 'other' }),
    // routes/streams.js /api/syslog/remove
    w('syslog collector removed', 'syslog/remove', { index: 1 }),
    w('syslog collector removed, address table', 'syslog/remove', { index: '1.4.192.0.2.9', table: 'rlsnmpSyslogCollectorTable' }),
    w('syslog collector removed, no index', 'syslog/remove', {}),
    // /api/access/ssh-host-key: the refusals made before the switch is reached over SSH
    w('SSH host key, no action', 'access/ssh-host-key', {}),
    w('SSH host key, an unknown action', 'access/ssh-host-key', { action: 'rotate' }),
    w('SSH host key back to the switch own', 'access/ssh-host-key', { action: 'default' }),
    // routes/snmp-config.js, the *-apply actions
    w('SNMP: location set', 'snmp-config/status-set-apply', { cfg: { oid: '1.3.6.1.2.1.1.6.0', value: 'Go lab é' } }),
    w('SNMP: a value not writable', 'snmp-config/status-set-apply', { cfg: { oid: '1.3.6.1.2.1.1.1.0', value: 'x' } }),
    w('SNMP: a value too long', 'snmp-config/status-set-apply', { cfg: { oid: '1.3.6.1.2.1.1.4.0', value: 'x'.repeat(256) } }),
    w('SNMP: status with no cfg', 'snmp-config/status-set-apply', {}),
    w('SNMP: community added, read-only', 'snmp-config/community-add-apply', { cfg: { community: ' go-test ' } }),
    w('SNMP: community added, admin', 'snmp-config/community-add-apply', { cfg: { community: 'go-admin', access: 'snmp-admin' } }),
    w('SNMP: community added, read-write with a view', 'snmp-config/community-add-apply', { cfg: { community: 'go-rw', access: 'read-write', view: ' Default ' } }),
    w('SNMP: community too long', 'snmp-config/community-add-apply', { cfg: { community: 'c'.repeat(33) } }),
    w('SNMP: community changed to read-write', 'snmp-config/community-modify-apply', { cfg: { community: 'R1xxxxx', access: 'read-write' } }),
    w('SNMP: community changed, no name', 'snmp-config/community-modify-apply', { cfg: {} }),
    w('SNMP: community deleted', 'snmp-config/community-delete-apply', { key: { source: 'snmpComm', index: '83.83.78.82.45.82.49.120.120.120.120.120.0.0.0.0' } }),
    w('SNMP: community deleted, a mapping row', 'snmp-config/community-delete-apply', { key: { source: 'snmpComm', index: '84.82.45.198.51.100.69' } }),
    w('SNMP: community deleted, gone', 'snmp-config/community-delete-apply', { key: { source: 'snmpComm', index: '1.2.3' } }),
    w('SNMP: community deleted, private table gone', 'snmp-config/community-delete-apply', { key: { source: 'rndInet', index: '1.2.3' } }),
    w('SNMP: community deleted, no index', 'snmp-config/community-delete-apply', { key: {} }),
    w('SNMP: recipient added, v2c trap', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.77', community: 'public' } }),
    w('SNMP: recipient added, v3 inform', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.78', port: '1162', ntype: 'inform', version: '3', user: ' R1vxxxx ', level: 'authNoPriv', timeout: '2.5', retries: 4 } }),
    w('SNMP: recipient added, version as a number', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.79', version: 3, user: 'u' } }),
    w('SNMP: recipient added, v1 inform', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.80', version: '1', ntype: 'inform', community: 'c' } }),
    w('SNMP: recipient that exists', 'snmp-config/recipient-add-apply', { cfg: { ip: '198.51.100.69', community: 'public' } }),
    w('SNMP: recipient with a bad address', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.300' } }),
    w('SNMP: recipient with a bad port', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.81', port: 70000 } }),
    w('SNMP: recipient with no community', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.82' } }),
    w('SNMP: recipient with an unknown version', 'snmp-config/recipient-add-apply', { cfg: { ip: '192.0.2.83', version: '2' } }),
    w('SNMP: recipient deleted', 'snmp-config/recipient-delete-apply', { key: { index: '84.82.45.198.51.100.69' } }),
    w('SNMP: recipient deleted, gone', 'snmp-config/recipient-delete-apply', { key: { index: '1.2' } }),
    w('SNMP: group added', 'snmp-config/group-add-apply', { cfg: { group: 'go-grp', levels: { authPriv: { read: 'Default', write: ' ', notify: 'Default' }, noAuthNoPriv: { read: '' } } } }),
    w('SNMP: group added, a view not there', 'snmp-config/group-add-apply', { cfg: { group: 'go-grp', levels: { authNoPriv: { read: 'NoSuchView' } } } }),
    w('SNMP: group added, no views', 'snmp-config/group-add-apply', { cfg: { group: 'go-grp', levels: { authNoPriv: {} } } }),
    w('SNMP: group added, levels as text', 'snmp-config/group-add-apply', { cfg: { group: 'go-grp', levels: 'ab' } }),
    w('SNMP: group changed', 'snmp-config/group-modify-apply', { cfg: { group: 'TestGroup', levels: { authPriv: { read: 'Default' }, authNoPriv: { notify: 'Default' } } } }),
    w('SNMP: group changed, views cleared', 'snmp-config/group-modify-apply', { cfg: { group: 'TestGroup', levels: { authPriv: {} } } }),
    w('SNMP: group changed, nothing', 'snmp-config/group-modify-apply', { cfg: { group: 'TestGroup', levels: { noAuthNoPriv: {} } } }),
    w('SNMP: group changed, no levels', 'snmp-config/group-modify-apply', { cfg: { group: 'TestGroup' } }),
    w('SNMP: user deleted', 'snmp-config/user-delete-apply', { key: { index: '11.128.0.0.9.3.0.0.94.0.83.1.7.82.49.118.120.120.120.120' } }),
    w('SNMP: user deleted, gone', 'snmp-config/user-delete-apply', { key: { index: '1.1.0' } }),
    w('SNMP: target row removed', 'snmp-config/target-row-delete-apply', { key: { destroyOid: '1.3.6.1.6.3.12.1.2.1.9.1.2' } }),
    w('SNMP: target row removed, bad reference', 'snmp-config/target-row-delete-apply', { key: { destroyOid: '1.3.6.1.2.1.1.5.0' } }),
    w('SNMP: an unknown change', 'snmp-config/nothing-apply', {}),
    w('SNMP: a change with no target', 'snmp-config/user-delete-apply', { target: undefined, key: { index: '1' } })
  ];
}

/** Wait for a server's first snapshot of a switch (its collector's first full read). */
async function waitForSnapshot(port, host, ms) {
  const end = Date.now() + (ms || 120000);
  for (;;) {
    const r = await ask(port, { method: 'GET', url: '/api/collector/snapshot?host=' + encodeURIComponent(host) });
    if (r.status === 200 && r.body && r.body.data) return r.body;
    if (Date.now() > end) throw new Error('no snapshot of ' + host + ' on port ' + port + ': ' + r.status + ' ' + JSON.stringify(r.body).slice(0, 200));
    await new Promise((res) => setTimeout(res, 500));
  }
}

module.exports = { writeRequests, WRITE_ROUTES, COLLECTOR_ROUTES, GO_COLLECTOR_ENV, waitForSnapshot, STATUS_READS, HEALTH_READS, ROOT, buildPilot, installFolder, startServer, ask, requests, compareServers, withoutMoving };
