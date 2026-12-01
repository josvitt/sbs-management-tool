'use strict';

/**
 * Record what changes on a switch when someone makes an SNMPv3 user on its
 * web page (MODULE-STANDARD rule 5: encode from a row the switch made).
 *
 *   node scripts/watch-snmpv3-user.js <switch address> [user name, default sbsref]
 *
 * SBS_COMM holds the v2c community (scripts/run-with-saved-community.ps1).
 * Reads the USM, VACM and Cisco SNMP subtrees, then waits up to 15 minutes
 * for the named user to appear, reads them again and prints every object
 * that was added, removed or changed. Then it removes that user (and a
 * group mapping for it, if one appeared) and checks the user is gone.
 * Nothing is saved. Community tables are not read; the community is never
 * printed.
 */

const path = require('path');
const snmp = require(path.join(__dirname, '..', 'node_modules', 'net-snmp'));

const args = process.argv.slice(2);
const host = args[0];
const userName = args[1] || 'sbsref';
const community = process.env.SBS_COMM;
if (!host || !community) { console.error('Usage: set SBS_COMM, then node scripts/watch-snmpv3-user.js <switch address> [user name]'); process.exit(2); }

const SUBTREES = [
  '1.3.6.1.6.3.10.2.1',            // snmpEngine
  '1.3.6.1.6.3.15',                // USM
  '1.3.6.1.6.3.16',                // VACM
  '1.3.6.1.4.1.9.6.1.101.98.1',    // rlSNMPv3 (incl. rlUsmUserExtTable)
  '1.3.6.1.4.1.9.6.1.101.98.8'     // rlSnmpClient and rlEvents
];
const USM = '1.3.6.1.6.3.15.1.2.2.1';
const S2G = '1.3.6.1.6.3.16.1.2.1';
const ROW_DESTROY = 6;

const redact = (t) => (community.length >= 4 ? String(t).split(community).join('<C>') : String(t));
const log = (...a) => console.log(redact(a.join(' ')));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const session = snmp.createSession(host, community, { version: snmp.Version2c, timeout: 5000, retries: 1 });

function show(vb) {
  if (Buffer.isBuffer(vb.value)) {
    const t = vb.value.toString('latin1');
    return /^[\x20-\x7e]*$/.test(t) ? JSON.stringify(t) : 'hex:' + vb.value.toString('hex');
  }
  return String(vb.value);
}
async function walk(base, max = 4000) {
  const out = new Map(); let oid = base;
  for (let i = 0; i < max; i++) {
    const vb = await new Promise((r) => session.getNext([oid], (e, v) => r(e ? null : v[0])));
    if (!vb || snmp.isVarbindError(vb) || !vb.oid.startsWith(base + '.')) break;
    // rlUsmUserExtTable holds each user's passwords in clear text for a v3
    // reader with DefaultSuper: only their length is kept.
    const secret = vb.oid.startsWith('1.3.6.1.4.1.9.6.1.101.98.1.8.1.') && Buffer.isBuffer(vb.value);
    out.set(vb.oid, secret ? '(' + vb.value.length + ' bytes, not shown)' : show(vb)); oid = vb.oid;
  }
  return out;
}
async function snapshot() {
  const all = new Map();
  for (const b of SUBTREES) for (const [k, v] of await walk(b)) all.set(k, v);
  return all;
}
const nameIdx = (n) => Buffer.from(n).length + '.' + Array.from(Buffer.from(n)).join('.');
async function userRows() {
  const rows = [];
  for (const [oid] of await walk(USM + '.13', 200)) rows.push(oid.slice(USM.length + 4));
  return rows;
}
const isUser = (idx) => idx.endsWith('.' + nameIdx(userName));
const set = (vbs) => new Promise((res) => session.set(vbs, (e) => res(e ? 'REFUSED ' + (e.message || e.name) : 'OK')));

(async () => {
  const descr = await walk('1.3.6.1.2.1.1.1', 1);
  if (!descr.size) { log('The switch did not answer on SNMP v2c with that community.'); process.exit(1); }
  log('Switch:', [...descr.values()][0].slice(0, 80));
  if ((await userRows()).some(isUser)) { log('A user called', userName, 'already exists. Remove it first, or pass another name.'); process.exit(1); }
  const before = await snapshot();
  log('Read', before.size, 'objects. Now make an SNMPv3 user called "' + userName + '" on the switch\'s web page (Configuration > SNMP > Users, or Security > SNMP > Users).');
  log('Waiting up to 15 minutes for it to appear...');
  const until = Date.now() + 15 * 60 * 1000;
  let found = false;
  while (Date.now() < until) {
    if ((await userRows()).some(isUser)) { found = true; break; }
    await sleep(10000);
  }
  if (!found) { log('No user called', userName, 'appeared within 15 minutes. Nothing changed.'); process.exit(0); }
  await sleep(10000);   // let the switch finish writing its tables
  const after = await snapshot();
  log('\n== What changed (' + after.size + ' objects now) ==');
  let n = 0;
  for (const [k, v] of after) {
    if (!before.has(k)) { log('ADDED  ', k, '=', v); n++; } else if (before.get(k) !== v) { log('CHANGED', k, ':', before.get(k), '->', v); n++; }
  }
  for (const [k, v] of before) if (!after.has(k)) { log('REMOVED', k, '=', v); n++; }
  log(n + ' differences.');

  // Clean up: the mapping (if any) and the user.
  const idx = (await userRows()).find(isUser);
  const map = S2G + '.5.3.' + nameIdx(userName);
  const mapThere = after.has(map) && !before.has(map);
  if (mapThere) log('Removing its group mapping:', await set([{ oid: map, type: snmp.ObjectType.Integer, value: ROW_DESTROY }]));
  if (idx) log('Removing user', userName + ':', await set([{ oid: USM + '.13.' + idx, type: snmp.ObjectType.Integer, value: ROW_DESTROY }]));
  await sleep(2000);
  const left = (await userRows()).some(isUser);
  log(left ? 'NOT CLEAN: ' + userName + ' is still on the switch. Delete it on the web page.' : 'CLEAN: ' + userName + ' is removed again. Nothing was saved.');
  session.close();
  process.exit(0);
})();
