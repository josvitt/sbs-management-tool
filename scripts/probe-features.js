'use strict';

/**
 * Read-only check of the newer features on a switch the app was not built on
 * (first used for the C1300X). It never sends a SET: the recorder refuses
 * them, and every reader it runs is the app's own.
 *
 *   SBS_COMM=<community> node scripts/probe-features.js <switch address> <out folder>
 *
 * 1. Asks the switch what it is (sysDescr, sysObjectID).
 * 2. Asks for the first row of each table the newer features read, so a
 *    table the switch lacks shows up by name.
 * 3. Runs the app's full collection, every module, and the port errors read
 *    for the first two ports, recording every answer.
 * 4. Writes the recording, scrubbed (addresses, MACs, names, secrets), to
 *    <out folder>/probe-features-agent.json, and prints a summary of what
 *    each newer reader made of it. Nothing secret is printed.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '100';
const fs = require('fs');
const path = require('path');
const snmp = require('net-snmp');
const { setSessionFactory, buildSnmpSession } = require('../snmp-core');
const { collectHealthFor } = require('../collection');
const { collectModulesFor } = require('../module-collection');
const { readPortErrors, presentPorts } = require('../switch-ports');
const { recordingSession, serialise } = require('./lib/snmp-recording');
const { scrub } = require('./lib/scrub-recording');

const V = '1.3.6.1.4.1.9.6.1.101';
const TABLES = [
  ['switch log (rlSyslogLogTable)', V + '.82.2.8'],
  ['log counters per severity', V + '.82.2.21'],
  ['unexpected restarts', V + '.82.2.26'],
  ['restart flag', V + '.82.2.27'],
  ['failed sign-ins', V + '.79.86'],
  ['LLDP-MED remote inventory', '1.0.8802.1.1.2.1.5.1.1.3.3'],
  ['PoE 802.3bt ports', V + '.151.1'],
  ['dot3StatsTable', '1.3.6.1.2.1.10.7.2'],
  ['queue statistics', V + '.233.2'],
  ['protected ports', V + '.132.1'],
  ['UDLD ports', V + '.218.1'],
  ['green ethernet', V + '.134'],
  ['storm control oper', V + '.77.13'],
  ['TCAM', V + '.204.1.1'],
  ['resource (routes)', V + '.204.4.1'],
  ['parts list (SFP modules)', V + '.243.1.1'],
  ['phy test (SFP readings)', V + '.90.1.2.1'],
  ['banners', V + '.133'],
  ['sign-in lockout', V + '.79.85'],
  ['SSL certificates', V + '.100.16'],
  ['SSL cert generation', V + '.100.1.1'],
  ['PoE main (rl)', V + '.108.2.1'],
  ['PoE main (standard)', '1.3.6.1.2.1.105.1.3.1.1'],
  ['LLDP-MED policy container', V + '.110.1.2.1.1'],
  ['LLDP-MED voice mode', V + '.110.1.2.2'],
  ['LLDP-MED local policy', '1.0.8802.1.1.2.1.5.1.1.2.1'],
  ['SSH user keys', V + '.78.2.3.1'],
  ['SSH key fingerprints (col 4)', V + '.78.2.5.1.4'],
  ['interface present list', V + '.54.43.1']
];

const mask = (t) => String(t).replace(/\b\d{1,3}(\.\d{1,3}){3}\b/g, 'x.x.x.x');
const p = (session, method, ...args) => new Promise((resolve) => {
  session[method](...args, (err, vbs) => resolve(err ? { err } : { vbs }));
});

async function identify(session) {
  const r = await p(session, 'get', ['1.3.6.1.2.1.1.1.0', '1.3.6.1.2.1.1.2.0']);
  if (r.err) throw new Error('The switch did not answer: ' + r.err.message);
  return r.vbs.map((vb) => (snmp.isVarbindError(vb) ? '?' : String(vb.value)));
}

async function tablePresence(session) {
  const out = [];
  for (const [name, root] of TABLES) {
    const r = await p(session, 'getNext', [root]);
    let state;
    if (r.err) state = 'error ' + r.err.message;
    else {
      const vb = r.vbs[0];
      if (snmp.isVarbindError(vb)) state = 'none (' + snmp.varbindError(vb).replace(/:.*$/, '') + ')';
      else if (!(vb.oid === root || vb.oid.startsWith(root + '.'))) state = 'none (empty or missing)';
      else state = 'yes';
    }
    out.push([name, state]);
  }
  return out;
}

function count(x) {
  if (x == null) return 'nothing';
  if (Array.isArray(x)) return x.length + ' rows';
  if (typeof x === 'object') return Object.keys(x).length + ' keys';
  return mask(JSON.stringify(x)).slice(0, 40);
}

function summarise(mod) {
  if (!mod) return 'not read';
  if (mod.ok === false || mod.error) return 'FAILED: ' + mask(mod.error || 'unknown');
  return Object.keys(mod).filter((k) => k !== 'ok').map((k) => k + '=' + count(mod[k])).join(', ');
}

async function main() {
  const host = process.argv[2];
  const outDir = process.argv[3];
  const community = process.env.SBS_COMM;
  if (!host || !outDir || !community) {
    console.error('Usage: SBS_COMM=<community> node scripts/probe-features.js <address> <out folder>');
    process.exit(2);
  }
  const target = { host, port: 161, version: '2c', community };
  const rec = {};
  setSessionFactory((t, buildReal) => recordingSession(buildReal(), rec));

  const s = buildSnmpSession(target);
  s.on('error', () => {});
  const [descr, objectId] = await identify(s);
  console.log('Switch: ' + mask(descr).replace(/\s+/g, ' ').slice(0, 120));
  console.log('Object ID: ' + objectId);
  console.log('\nTables the newer features read:');
  for (const [name, state] of await tablePresence(s)) console.log('  ' + name.padEnd(32) + state);
  let ports = [];
  try { ports = await presentPorts(s); } catch (e) { console.log('Present ports: FAILED ' + e.message); }
  const firstTwo = (ports || []).map((x) => (typeof x === 'object' ? x.ifIndex : x)).filter(Number.isFinite).slice(0, 2);
  const errs = [];
  for (const i of firstTwo) {
    try { errs.push(await readPortErrors(s, i)); } catch (e) { errs.push({ ifIndex: i, error: e.message }); }
  }
  try { s.close(); } catch (e) { /* closed */ }

  let t0 = Date.now();
  const health = await collectHealthFor(target, {});
  const healthMs = Date.now() - t0;
  t0 = Date.now();
  const modules = await collectModulesFor(target, ['snmpConfig', 'flash', 'captures', 'maint', 'system', 'ports', 'stp', 'security', 'ipv6', 'qos', 'monitor', 'logs', 'watch', 'access', 'phonepower']);
  const modulesMs = Date.now() - t0;
  setSessionFactory(null);

  console.log('\nPort errors (first two ports):');
  for (const e of errs) {
    console.log('  ifIndex ' + e.ifIndex + ': ' + (e.error ? 'FAILED ' + mask(e.error)
      : Object.keys(e.errors || {}).length + ' error counters, ' + (e.queues || []).length + ' queues'));
  }
  console.log('\nHealth: ' + Object.keys(health).length + ' tables in ' + healthMs + ' ms');
  for (const k of ['lldpMed', 'poe', 'lldp']) console.log('  ' + k + ': ' + count(health[k]));
  console.log('\nModules (' + modulesMs + ' ms):');
  for (const k of Object.keys(modules)) console.log('  ' + k.padEnd(12) + summarise(modules[k]));
  console.log('\nRequests: ' + JSON.stringify(rec.requests));

  const raw = serialise(rec);
  const { varbinds, counts } = scrub(raw, [community, host]);
  fs.mkdirSync(outDir, { recursive: true });
  const file = path.join(outDir, 'probe-features-agent.json');
  fs.writeFileSync(file, JSON.stringify({
    note: 'Read-only recording for scripts/probe-features.js, scrubbed.',
    recordedAt: new Date().toISOString().slice(0, 10),
    model: mask(descr).replace(/\s+/g, ' ').slice(0, 120),
    objectId,
    varbinds
  }) + '\n');
  console.log('Scrubbed: ' + JSON.stringify(counts));
  console.log('Wrote ' + file);
  console.log('PROBE DONE');
}

main().catch((e) => { console.error('Probe failed: ' + mask(e.message)); process.exit(1); });
