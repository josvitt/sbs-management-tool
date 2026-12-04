'use strict';
// The switch log reader and the log-level write (switch-logs.js) against a
// fake SNMP session seeded with what 192.168.98.253 (C1300-24MGP-4X,
// 4.1.9.92) answered on 2 Dec 2026, user name and address scrubbed.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const logs = require('../switch-logs');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const int = (n) => [T.Integer, n];
const u32 = (n) => [T.Gauge, n];
const c32 = (n) => [T.Counter, n];
const str = (s) => [T.OctetString, Buffer.from(s)];

// A failed sign-in row's index as the switch makes it:
// insertion.len.name.type.len.address.service
const failedKey = (ins, user, ip, service) => [ins, user.length].concat(Array.from(Buffer.from(user)), [1, 4], ip.split('.').map(Number), [service]).join('.');

function sample() {
  const v = {};
  const S = logs.SCALARS;
  v[S.console] = int(6);
  v[S.flash] = int(3);
  v[S.buffer] = int(6);
  v[S.fileIgnored] = c32(15862);
  v[S.fileLogged] = c32(116);
  // Two messages: the newest has the lower index.
  const L = logs.LOG;
  for (const [ix, ctr, time, app, sev, mn, txt] of [
    [2147324076, 4294807724, '02-Dec-2026 18:00:02 ', 'TFTP', 1, 'TftpRxERROR', '%TFTP-A-TftpRxERROR: An error message was received: 5 <Unknown transfer>\r\n'],
    [2147324084, 4294807732, '02-Dec-2026 17:59:23 ', 'TFTP', 1, 'TftpRxERROR', '%TFTP-A-TftpRxERROR: An error message was received: 5 <Unknown transfer>\r\n']]) {
    v[L + '.1.' + ix] = u32(ctr);
    v[L + '.2.' + ix] = str(time);
    v[L + '.3.' + ix] = str(app);
    v[L + '.4.' + ix] = int(sev);
    v[L + '.5.' + ix] = str(mn);
    v[L + '.6.' + ix] = str(txt);
    for (let c = 7; c <= 12; c++) v[L + '.' + c + '.' + ix] = str('');
  }
  // Counted since the switch started: 19 notice, 974 info.
  [0, 0, 0, 0, 0, 19, 974, 0].forEach((n, i) => { v[logs.SEV_COUNTS + '.' + (i + 2) + '.1'] = c32(n); });
  const F = logs.FAILED;
  for (const [ins, user, when, n] of [[2147483624, 'Rcxxxxx', '01-Dec-2026 18:52:10', 3], [2147483627, 'Rdxxxxxx', '01-Dec-2026 18:35:24', 21]]) {
    const k = failedKey(ins, user, '203.0.113.101', 3);
    v[F + '.1.' + k] = u32(ins);
    v[F + '.6.' + k] = str(when);
    v[F + '.7.' + k] = u32(n);
  }
  return v;
}

test('readLogs reads the levels, the counts, the messages newest first and the failed sign-ins', async () => {
  const r = await logs.readLogs(fakeSession(sample()));
  assert.deepEqual(r.levels, { buffer: 'info', flash: 'error', console: 'info' });
  assert.deepEqual(r.file, { logged: 116, ignored: 15862 });
  assert.deepEqual(r.counts, { emergency: 0, alert: 0, critical: 0, error: 0, warning: 0, notice: 19, info: 974, debug: 0 });
  assert.deepEqual(r.entries.map((e) => [e.time, e.severity, e.app, e.mnemonic]), [
    ['02-Dec-2026 18:00:02', 'alert', 'TFTP', 'TftpRxERROR'], ['02-Dec-2026 17:59:23', 'alert', 'TFTP', 'TftpRxERROR']]);
  assert.equal(r.entries[0].text, '%TFTP-A-TftpRxERROR: An error message was received: 5 <Unknown transfer>');
  assert.deepEqual(r.failedSignins, [
    { user: 'Rcxxxxx', address: '203.0.113.101', service: 'SSH', attempts: 3, last: '01-Dec-2026 18:52:10' },
    { user: 'Rdxxxxxx', address: '203.0.113.101', service: 'SSH', attempts: 21, last: '01-Dec-2026 18:35:24' }]);
});

test('readLogs returns empty parts when the switch has none of it', async () => {
  const r = await logs.readLogs(fakeSession({}));
  assert.deepEqual(r.levels, { buffer: null, flash: null, console: null });
  assert.equal(r.counts, null);
  assert.deepEqual(r.entries, []);
  assert.deepEqual(r.failedSignins, []);
  assert.deepEqual(r.restarts, { pending: null, entries: [] });
});

// .253 had no unexpected-restart rows on 2 Dec 2026, so this row is laid out
// as the MIB gives it: the same columns as the log table.
test('readLogs reads the unexpected restarts newest first, and whether one is not yet cleared', async () => {
  const v = sample();
  const R = logs.RESTARTS;
  for (const [ix, time, txt] of [[2147483646, '28-Nov-2026 03:12:40', '%SYSLOG-F-OSFATAL: Watchdog expired\r\n'], [2147483647, '02-Oct-2026 11:02:09', '%SYSLOG-F-OSFATAL: Exception in task\r\n']]) {
    v[R + '.1.' + ix] = u32(4294967295 - ix);
    v[R + '.2.' + ix] = str(time);
    v[R + '.3.' + ix] = str('SYSLOG');
    v[R + '.4.' + ix] = int(0);
    v[R + '.5.' + ix] = str('OSFATAL');
    v[R + '.6.' + ix] = str(txt);
    for (let c = 7; c <= 12; c++) v[R + '.' + c + '.' + ix] = str('');
  }
  v[logs.SCALARS.restarted] = int(1);
  const r = await logs.readLogs(fakeSession(v));
  assert.equal(r.restarts.pending, true);
  assert.deepEqual(r.restarts.entries.map((e) => [e.time, e.severity, e.app, e.text]), [
    ['28-Nov-2026 03:12:40', 'emergency', 'SYSLOG', '%SYSLOG-F-OSFATAL: Watchdog expired'],
    ['02-Oct-2026 11:02:09', 'emergency', 'SYSLOG', '%SYSLOG-F-OSFATAL: Exception in task']]);
  // The log's own messages stay apart from the restarts.
  assert.equal(r.entries.length, 2);
  assert.ok(r.entries.every((e) => e.app === 'TFTP'));
});

test('a failed sign-in index with an IPv6 address decodes', () => {
  const a = [7, 2, 97, 98, 2, 16, 32, 1, 13, 184, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 4];
  assert.deepEqual(logs.failedIndex(a), { user: 'ab', address: '2001:db8::1', service: 'HTTPS' });
});

test('setLevels sends both levels in one PDU and reads them back', async () => {
  const s = fakeSession(sample());
  const r = await logs.setLevels(s, { buffer: 'warning', flash: 'off' });
  assert.deepEqual(s.sets, [[
    { oid: logs.SCALARS.buffer, type: T.Integer, value: 4 },
    { oid: logs.SCALARS.flash, type: T.Integer, value: 8 }]]);
  assert.deepEqual(r, { levels: { buffer: 'warning', flash: 'off' } });
});

test('setLevels refuses an unknown level and an empty change before sending anything', async () => {
  const s = fakeSession(sample());
  await assert.rejects(logs.setLevels(s, { buffer: 'loud' }), /must be one of/);
  await assert.rejects(logs.setLevels(s, {}), /Nothing to change/);
  assert.equal(s.sets.length, 0);
});

test('setLevels says so when the switch answers but the level does not read back', async () => {
  const v = sample();
  const s = fakeSession(v, { afterSet: (vbs, vals) => { vals[logs.SCALARS.buffer] = int(6); } });
  await assert.rejects(logs.setLevels(s, { buffer: 'debug' }), /reads back as info/);
});

// What .253 answered on 4 Dec 2026: SSH listening on IPv4 and IPv6 (12
// bytes, NUL padded), SNMP on UDP 161, NTP with no name. One connection is
// added as the MIB lays it out (no session was open while it was walked).
test('readConnections reads the connections and the listening ports, names NUL-trimmed', async () => {
  const v = {};
  const pad = (s) => [T.OctetString, Buffer.concat([Buffer.from(s), Buffer.alloc(12 - s.length)])];
  const any4 = '1.4.0.0.0.0', any6 = '2.16.' + Array(16).fill(0).join('.');
  v[logs.TCP + '.7.' + any4 + '.22.' + any4 + '.0'] = int(2);
  v[logs.TCP + '.8.' + any4 + '.22.' + any4 + '.0'] = pad('SSH');
  v[logs.TCP + '.7.' + any6 + '.22.' + any6 + '.0'] = int(2);
  v[logs.TCP + '.8.' + any6 + '.22.' + any6 + '.0'] = pad('SSH');
  v[logs.TCP + '.7.1.4.192.0.2.253.443.1.4.203.0.113.5.51544'] = int(5);
  v[logs.TCP + '.8.1.4.192.0.2.253.443.1.4.203.0.113.5.51544'] = pad('HTTPS');
  v[logs.UDP + '.5.1.4.0.0.0.0.161.1'] = str('SNMP');
  v[logs.UDP + '.5.1.4.0.0.0.0.123.1'] = str('');
  const c = await logs.readConnections(fakeSession(v));
  assert.deepEqual(c.tcp, [
    { local: '0.0.0.0', localPort: 22, remote: '0.0.0.0', remotePort: 0, state: 'listening', app: 'SSH' },
    { local: '192.0.2.253', localPort: 443, remote: '203.0.113.5', remotePort: 51544, state: 'open', app: 'HTTPS' },
    { local: '::', localPort: 22, remote: '::', remotePort: 0, state: 'listening', app: 'SSH' }]);
  assert.deepEqual(c.udp, [{ local: '0.0.0.0', localPort: 123, app: '' }, { local: '0.0.0.0', localPort: 161, app: 'SNMP' }]);
});

test('an application name shown as spaced hex is turned back into its characters', () => {
  assert.equal(logs.appName('43 57 41 20 48 54 54 50 00 00 00 00'), 'CWA HTTP');
  assert.equal(logs.appName('VSDP,Bonjour'), 'VSDP,Bonjour');
});

test('readSnmpAuth reads the SNMP refusal counters, null when the switch answers none', async () => {
  const v = {};
  for (const [k, oid] of Object.entries(logs.SNMP_AUTH)) v[oid] = c32(k === 'badCommunity' ? 12 : 0);
  const a = await logs.readSnmpAuth(fakeSession(v));
  assert.equal(a.badCommunity, 12);
  assert.equal(a.wrongDigest, 0);
  assert.equal(await logs.readSnmpAuth(fakeSession({})), null);
  const r = await logs.readLogs(fakeSession({}));
  assert.equal(r.snmpAuth, null);
  assert.deepEqual(r.connections, { tcp: [], udp: [] });
});
