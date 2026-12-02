'use strict';

/**
 * Supervised write test for DHCP relay (switch-dhcp.js,
 * routes/dhcp-settings.js), IP source guard and DoS prevention
 * (switch-security.js, routes/security-settings.js) on a test switch. Every
 * change is put back, and nothing is saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-dhcp-security.js <address> [port ifIndex] [--vlan=999] [results folder]
 *
 * It works on a test VLAN (default 999) that must already exist, a port
 * (default 4) with nothing plugged in, and TEST-NET addresses only.
 *
 *   1. Reads both panels.
 *   2. DHCP relay: a server 192.0.2.67 added and removed; relay on for the
 *      test VLAN and off again; relay for the whole switch off and back on
 *      (about two seconds; only when it was on).
 *   2b. DHCP server: a fixed address 192.0.2.60 added and removed; turning
 *      the server on while relay is on is refused before anything is sent.
 *   3. IP source guard: on for the port and off again; the switch-wide
 *      setting flipped and put back.
 *   4. DoS prevention: the mode, the SYN-FIN check,
 *      SYN protection's mode, threshold and recovery time, and one known
 *      attack, each changed and put back; a dropped range 203.0.113.0/24
 *      added and removed.
 *   5. Checks the relay, the port and the switch are as they were.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the panels
 * send. No community is written to the results file.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const http = require('http');

const flags = process.argv.slice(2).filter((a) => a.startsWith('--'));
const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const ifx = /^\d+$/.test(args[1] || '') ? Number(args[1]) : 4;
const outDir = /^\d+$/.test(args[1] || '') ? (args[2] || null) : (args[1] || null);
const vlanFlag = flags.find((f) => f.startsWith('--vlan='));
const VLAN = vlanFlag ? Number(vlanFlag.slice(7)) : 999;
const community = process.env.SBS_COMM;
if (!host || !community || !(VLAN >= 2 && VLAN <= 4094)) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-dhcp-security.js <address> [port ifIndex] [--vlan=999] [results folder]');
  process.exit(2);
}
const SERVER = '192.0.2.67';
const RANGE = { ip: '203.0.113.0', mask: '255.255.255.0' };

const lines = [];
function say(msg) {
  const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + msg;
  lines.push(l);
  console.log(l);
}
const results = [];
function check(name, ok, detail) {
  results.push({ name, ok: !!ok, detail: detail || '' });
  say((ok ? 'PASS ' : 'FAIL ') + name + (detail ? ': ' + detail : ''));
  return !!ok;
}

async function startApp() {
  const out = console.log;
  console.log = (...a) => { if (typeof a[0] === 'string' && /^\[[0-9T:.\-Z]+\] \[INFO\]/.test(a[0])) return; out(...a); };
  const app = require('../web');
  require('../routes/dhcp-settings')(app);
  require('../routes/security-settings')(app);
  const server = http.createServer(app);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  return server;
}

// The relay, the test port's source guard and DoS prevention, as one comparable line.
function view(dh, sec) {
  const r = dh.relay || {}, g = sec.ipsg || {}, d = sec.dos || {};
  return JSON.stringify({
    server: (dh.server || {}).enabled, hosts: ((dh.server || {}).hosts || []).map((h) => h.ip).sort(),
    relay: r.enabled, servers: (r.servers || []).slice().sort(), vlans: (r.vlans || []).slice().sort((a, b) => a - b),
    ipsg: g.enabled, ipsgPort: (g.ports || []).includes(ifx),
    dos: [d.mode, d.synFin, d.reservedMartian, d.synMode, d.synThreshold, d.synRecovery],
    known: (d.known || []).map((k) => k.id + ':' + k.on), martians: (d.martians || []).map((m) => m.ip + '/' + m.mask).sort()
  });
}

async function main() {
  const server = await startApp();
  const base = 'http://127.0.0.1:' + server.address().port;
  const target = { host, port: 161, version: '2c', community, timeout: 8000, retries: 1 };
  const post = async (p, body) => {
    const r = await fetch(base + p, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ target }, body || {})) });
    const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
    return Object.assign({ httpOk: r.ok }, b);
  };
  const both = async () => ({ dh: await post('/api/dhcp/status'), sec: await post('/api/security/status') });

  // ---- 1. read ----------------------------------------------------------------
  const s0 = await both();
  if (!check('read the DHCP settings', s0.dh.httpOk && s0.dh.relay, s0.dh.error || '')) return finish(server);
  if (!check('read the security settings', s0.sec.httpOk && s0.sec.dos && s0.sec.ipsg, s0.sec.error || '')) return finish(server);
  if (!check('VLAN ' + VLAN + ' is on the switch', (s0.sec.vlanIds || []).includes(VLAN), 'VLANs: ' + (s0.sec.vlanIds || []).join(','))) return finish(server);
  const before = view(s0.dh, s0.sec);
  say('  before: ' + before);

  const step = async (label, url, body, test) => {
    const r = await post(url, body);
    const s = await both();
    const ok = r.httpOk && test(s.dh, s.sec);
    return check(label, ok, r.error || (ok ? '' : view(s.dh, s.sec)));
  };
  const relay = (dh) => dh.relay || {};
  const dos = (_, sec) => sec.dos || {};

  // ---- 2. DHCP relay ------------------------------------------------------------
  {
    const r0 = relay(s0.dh);
    if ((r0.servers || []).includes(SERVER)) say('SKIP adding ' + SERVER + ': already a relay server');
    else {
      await step('relay server ' + SERVER + ' added', '/api/dhcp/relay-server/add', { ip: SERVER }, (dh) => relay(dh).servers.includes(SERVER));
      await step('relay server ' + SERVER + ' removed', '/api/dhcp/relay-server/remove', { ip: SERVER }, (dh) => !relay(dh).servers.includes(SERVER));
    }
    const on = (r0.vlans || []).includes(VLAN);
    await step('relay ' + (on ? 'off' : 'on') + ' for VLAN ' + VLAN, '/api/dhcp/relay-vlan', { vlan: VLAN, on: !on }, (dh) => relay(dh).vlans.includes(VLAN) === !on);
    await step('relay back ' + (on ? 'on' : 'off') + ' for VLAN ' + VLAN, '/api/dhcp/relay-vlan', { vlan: VLAN, on }, (dh) => relay(dh).vlans.includes(VLAN) === on);
    if (r0.enabled) {
      await step('relay off for the switch', '/api/dhcp/relay', { enabled: false }, (dh) => relay(dh).enabled === false);
      await step('relay on again for the switch', '/api/dhcp/relay', { enabled: true }, (dh) => relay(dh).enabled === true);
    } else say('SKIP relay for the switch: it is off');
  }

  // ---- 2b. DHCP server ----------------------------------------------------------
  {
    const sv = s0.dh.server || {};
    const HOST = { name: 'sbs-test-host', ip: '192.0.2.60', mask: '255.255.255.0', mac: '02:00:5e:10:00:60' };
    const has = (dh) => ((dh.server || {}).hosts || []).some((h) => h.ip === HOST.ip && h.mac === HOST.mac && h.name === HOST.name);
    if (has(s0.dh)) say('SKIP the fixed address: ' + HOST.ip + ' is already there');
    else {
      await step('fixed address ' + HOST.ip + ' added', '/api/dhcp/host/add', HOST, (dh) => has(dh));
      await step('fixed address ' + HOST.ip + ' removed', '/api/dhcp/host/remove', { ip: HOST.ip }, (dh) => !((dh.server || {}).hosts || []).some((h) => h.ip === HOST.ip));
    }
    if (relay(s0.dh).enabled && !sv.enabled) {
      const r = await post('/api/dhcp/server', { enabled: true });
      const after = await post('/api/dhcp/status');
      check('the server is refused while relay is on, before anything is sent', !r.httpOk && /relay off first/.test(r.error || '') && !after.server.enabled && relay(after).enabled === true, r.error || '');
    } else say('SKIP the server lock: relay is off or the server is on');
  }

  // ---- 3. IP source guard --------------------------------------------------------
  {
    const g = s0.sec.ipsg;
    const p = (g.ports || []).includes(ifx);
    await step('IP source guard ' + (p ? 'off' : 'on') + ' for port ' + ifx, '/api/security/ipsg-port', { ifIndex: ifx, on: !p }, (_, sec) => sec.ipsg.ports.includes(ifx) === !p);
    await step('IP source guard back ' + (p ? 'on' : 'off') + ' for port ' + ifx, '/api/security/ipsg-port', { ifIndex: ifx, on: p }, (_, sec) => sec.ipsg.ports.includes(ifx) === p);
    if (g.enabled != null) {
      await step('IP source guard ' + (g.enabled ? 'off' : 'on') + ' for the switch', '/api/security/ipsg', { enabled: !g.enabled }, (_, sec) => sec.ipsg.enabled === !g.enabled);
      await step('IP source guard back ' + (g.enabled ? 'on' : 'off') + ' for the switch', '/api/security/ipsg', { enabled: g.enabled }, (_, sec) => sec.ipsg.enabled === g.enabled);
    }
  }

  // ---- 4. DoS prevention ---------------------------------------------------------
  {
    const d = s0.sec.dos;
    const flip = async (field, a, b, words) => {
      if (d[field] == null) { say('SKIP ' + words + ': not reported'); return; }
      const other = d[field] === a ? b : a;
      await step(words + ' ' + other, '/api/security/dos', { [field]: other }, (...x) => dos(...x)[field] === other);
      await step(words + ' back to ' + d[field], '/api/security/dos', { [field]: d[field] }, (...x) => dos(...x)[field] === d[field]);
    };
    await flip('mode', 'off', 'switch-wide', 'DoS prevention');
    await flip('synFin', true, false, 'SYN-FIN check');
    await flip('synMode', 'block', 'report', 'SYN protection');
    await flip('synThreshold', 80, 90, 'SYN threshold');
    await flip('synRecovery', 60, 90, 'recovery time');
    const k = (d.known || []).find((x) => x.id === 3);
    if (k) {
      await step('Back Orifice blocking ' + (k.on ? 'off' : 'on'), '/api/security/dos-attack', { attack: 3, on: !k.on }, (...x) => dos(...x).known.find((y) => y.id === 3).on === !k.on);
      await step('Back Orifice blocking back ' + (k.on ? 'on' : 'off'), '/api/security/dos-attack', { attack: 3, on: k.on }, (...x) => dos(...x).known.find((y) => y.id === 3).on === k.on);
    }
    const has = (...x) => (dos(...x).martians || []).some((m) => m.ip === RANGE.ip && m.mask === RANGE.mask);
    if (has(s0.dh, s0.sec)) say('SKIP the dropped range: ' + RANGE.ip + ' is already there');
    else {
      await step('dropped range ' + RANGE.ip + '/24 added', '/api/security/martian/add', RANGE, (...x) => has(...x));
      await step('dropped range ' + RANGE.ip + '/24 removed', '/api/security/martian/remove', RANGE, (...x) => !has(...x));
    }
  }

  // ---- 5. the end state ------------------------------------------------------------
  {
    const s = await both();
    const now = view(s.dh, s.sec);
    check('relay, port ' + ifx + ' and DoS prevention are as they were', now === before, now === before ? '' : now + ' vs ' + before);
  }
  return finish(server);
}

function finish(server) {
  const failed = results.filter((r) => !r.ok).length;
  const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
  console.log(verdict);
  lines.push(verdict);
  console.log('Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these put-backs.');
  if (outDir) {
    fs.mkdirSync(outDir, { recursive: true });
    const file = path.join(outDir, 'switch-test-dhcp-security-' + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
    fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
    console.log('Wrote ' + file);
  }
  server.close();
  setTimeout(() => process.exit(failed ? 1 : 0), 200);
}

main().catch((e) => { console.error(e); process.exit(1); });
