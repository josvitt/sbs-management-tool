'use strict';

/**
 * Probe: why does .253 refuse flow control auto and an ACL binding on port
 * gi1/0/4 (6 Dec 2026, the vlans and acl tests, with both servers)? The
 * port's running config then held "shutdown" and "traffic-shape queue 3
 * 64000" (a shape profile in its rlQosIfPolicyTable row). This tries the two
 * writes as the port is, with the port up, and with its shape profile taken
 * off, and puts every value back. Nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-probe-port-blockers.js <address> [results folder]
 *
 * Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const snmp = require('net-snmp');
const core = require('../snmp-core');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-port-blockers.js <address> [results folder]');
  process.exit(2);
}
const say = (m) => console.log('[' + new Date().toISOString().slice(11, 19) + '] ' + String(m).split(community).join('<C>'));
const V = '1.3.6.1.4.1.9.6.1.101';
const IFX = 4;
const ADMIN = '1.3.6.1.2.1.2.2.1.7.' + IFX;
const FLOW = V + '.43.1.1.14.' + IFX;
const POL = (col) => V + '.88.13.1.' + col + '.' + IFX + '.2';
const SHAPE = V + '.88.23.1';
const NAMES = V + '.88.7.1';

const s = core.buildSnmpSession({ host, port: 161, version: '2c', community, timeout: 5000, retries: 1 });
s.on('error', () => {});
const get = (oids) => new Promise((res) => s.get(oids, (e, vbs) => res(e ? oids.map(() => null) : vbs.map((vb) => (snmp.isVarbindError(vb) ? null : vb.value)))));
const setI = (pairs) => new Promise((res) => s.set(pairs.map(([oid, v]) => ({ oid, type: snmp.ObjectType.Integer, value: v })), (e) => res(e ? e.message : '')));
const walk = (oid) => new Promise((res) => { const out = []; s.subtree(oid, 20, (vbs) => { for (const vb of vbs) out.push(vb); }, () => res(out)); });

let restored = true;
async function tryFlow(label) {
  const before = Number((await get([FLOW]))[0]);
  const e = await setI([[FLOW, 3]]);
  const now = Number((await get([FLOW]))[0]);
  say('  flow control auto, ' + label + ': ' + (e || 'accepted, reads ' + now));
  if (now !== before) { const b = await setI([[FLOW, before]]); if (b) { restored = false; say('  could not put flow control back: ' + b); } }
}
async function tryAcl(label, idx) {
  if (!idx) { say('  ACL bind, ' + label + ': no list to bind'); return; }
  const before = Number((await get([POL(14)]))[0]) || 0;
  const e = await setI([[POL(14), idx]]);
  const now = Number((await get([POL(14)]))[0]) || 0;
  say('  ACL ' + idx + ' bound in, ' + label + ': ' + (e || 'accepted, reads ' + now));
  if (now !== before) { const b = await setI([[POL(14), before]]); if (b) { restored = false; say('  could not unbind: ' + b); } }
}

async function main() {
  const [admin, flow, ptr, status] = await get([ADMIN, FLOW, POL(11), POL(13)]);
  say('port ' + IFX + ': admin ' + admin + ', flow ' + flow + ', shape profile ' + ptr + ', policy row status ' + status);
  const names = (await walk(NAMES + '.2')).map((vb) => ({ idx: Number(vb.oid.split('.').pop()), name: String(vb.value) }));
  const types = new Map((await walk(NAMES + '.3')).map((vb) => [Number(vb.oid.split('.').pop()), Number(vb.value)]));
  say('lists: ' + names.map((n) => n.idx + ' ' + n.name + ' (type ' + types.get(n.idx) + ')').join(', '));
  const ipList = (names.find((n) => types.get(n.idx) === 2) || names[0] || {}).idx;

  await tryFlow('as the port is');
  await tryAcl('as the port is', ipList);

  if (Number(admin) !== 1) {
    const e = await setI([[ADMIN, 1]]);
    say('port up: ' + (e || 'accepted'));
    await tryFlow('port up');
    await tryAcl('port up', ipList);
    const b = await setI([[ADMIN, Number(admin)]]);
    if (b) { restored = false; say('could not shut the port again: ' + b); }
  }

  const p = Number(ptr) || 0;
  if (p) {
    const cols = [2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17];
    const row = await get(cols.map((c) => SHAPE + '.' + c + '.' + p));
    say('shape profile ' + p + ': ' + cols.map((c, i) => c + '=' + row[i]).join(' '));
    const e = await setI([[POL(11), 0]]);
    say('shape profile off the port: ' + (e || 'accepted, reads ' + (await get([POL(11)]))[0]));
    await tryFlow('without the shape profile');
    await tryAcl('without the shape profile', ipList);
    const b = await setI([[POL(11), p]]);
    const now = Number((await get([POL(11)]))[0]);
    say('shape profile back: ' + (b || 'reads ' + now));
    if (now !== p) restored = false;
  }
  const [a2, f2, p2] = await get([ADMIN, FLOW, POL(11)]);
  if (Number(a2) !== Number(admin) || Number(f2) !== Number(flow) || Number(p2) !== Number(ptr)) restored = false;
  say(restored ? 'RESTORED OK' : 'NOT RESTORED');
  s.close();
  process.exit(restored ? 0 : 1);
}

main().catch((e) => { say('FAIL ' + e.message); say('NOT RESTORED'); process.exit(1); });
