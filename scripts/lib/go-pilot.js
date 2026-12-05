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
  ['flash/list', null, ['/flash/free']], ['opc/list']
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
// can agree while the Go read between them does not: they are left out live.
const SENSORS = /^\/sfp\/\d+\/(temperature|supply|txBias|txPower|rxPower)\/value$/;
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
const SNAPSHOT_IGNORE = ['/at', '/checks/at', '/data/collectedAt', '/data/ports/cableTests/*/at', '/data/previousElapsedMs',
  '/data/readStats', '/data/system/time/now', '/probe/ms'];
const SNAPSHOT_LIVE_IGNORE = HEALTH_LIVE_IGNORE.map((p) => '/data' + p).concat(PNP_LIVE_IGNORE.map((p) => '/data/system' + p),
  ['/data/flash/flash/free', '/probe/uptime', '/probe/cpu', '/probe/cpuPps', '/probe/poeW']);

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

module.exports = { COLLECTOR_ROUTES, GO_COLLECTOR_ENV, waitForSnapshot, STATUS_READS, HEALTH_READS, ROOT, buildPilot, installFolder, startServer, ask, requests, compareServers, withoutMoving };
