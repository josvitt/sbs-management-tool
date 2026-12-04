'use strict';
// The System panel's reader (switch-system.js) against a fake SNMP session.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const sys = require('../switch-system');

const T = snmp.ObjectType;

const { fakeSession } = require('./support/fake-snmp');

const S = sys.SCALARS;
const str = (s) => [T.OctetString, Buffer.from(s)];
const int = (n) => [T.Integer, n];

test('readSystem reads the clock, SNTP servers, users and management access', async () => {
  const idx = (s) => s.length + '.' + Array.from(Buffer.from(s)).join('.');
  const values = {
    [S.dateTime]: str('251126143005'), [S.method]: int(2), [S.zoneOffset]: str('+01:00'),
    [S.zoneCode]: str('CET'), [S.dstMode]: int(1), [S.dstOffset]: int(60), [S.clockStatus]: int(3),
    [S.sntpUnicast]: int(1), [S.sntpPoll]: int(1), [S.sntpAuth]: int(2), [S.sntpPort]: int(123),
    [S.localUsers]: int(1), [S.telnet]: int(2), [S.ssh]: int(1), [S.sshPort]: [T.Gauge, 22],
    [S.http]: int(1), [S.httpPort]: int(80), [S.https]: int(1), [S.httpsPort]: int(443),
    [S.mngAcl]: int(2), [S.mngAclActive]: str(''),
    // SNTP servers: one by name (dns 16), one IPv4.
    [sys.SNTP_SERVERS + '.3.16.' + idx('time.example')]: int(1),
    [sys.SNTP_SERVERS + '.6.16.' + idx('time.example')]: int(3),
    [sys.SNTP_SERVERS + '.3.1.4.192.0.2.1']: int(1),
    [sys.SNTP_SERVERS + '.6.1.4.192.0.2.1']: int(4),
    // A user, with a password column that must never be asked for.
    [sys.USERS + '.1.' + idx('admin')]: str('admin'),
    [sys.USERS + '.2.' + idx('admin')]: str('HASH'),
    [sys.USERS + '.3.' + idx('admin')]: int(15),
    [sys.USERS + '.5.' + idx('admin')]: int(1),
    [sys.USERS + '.6.' + idx('admin')]: [T.Counter32, 0],
    // A management ACL rule: list "mgmt", priority 10, ssh permit from 192.0.2.0/24.
    [sys.MNG_RULES + '.4.' + idx('mgmt') + '.10']: int(1),
    [sys.MNG_RULES + '.5.' + idx('mgmt') + '.10']: [T.OctetString, Buffer.from([192, 0, 2, 0])],
    [sys.MNG_RULES + '.6.' + idx('mgmt') + '.10']: [T.IpAddress, '255.255.255.0'],
    [sys.MNG_RULES + '.7.' + idx('mgmt') + '.10']: int(5),
    [sys.MNG_RULES + '.8.' + idx('mgmt') + '.10']: int(0)
  };
  const s = fakeSession(values);
  const r = await sys.readSystem(s);
  assert.equal(r.time.now, '2026-11-25 14:30:05');
  assert.equal(r.time.method, 'sntp');
  assert.equal(r.time.clock, 'synchronizedBySntp');
  assert.equal(r.time.zoneOffset, '+01:00');
  assert.equal(r.time.dst.mode, 'recurring');
  assert.deepEqual(r.time.sntp, { unicast: true, poll: true, auth: false, port: 123, sinceSyncSec: null, ownStratum: null, synced: null });
  assert.deepEqual(r.time.servers.map((x) => [x.address, x.kind, x.status]).sort(),
    [['192.0.2.1', 'ipv4', 'down'], ['time.example', 'name', 'up']]);
  assert.deepEqual(r.users.list, [{ name: 'admin', privilege: 15, locked: false, failedLogins: 0 }]);
  assert.equal(r.users.localEnabled, true);
  assert.equal(r.access.telnet, false);
  assert.equal(r.access.ssh, true);
  assert.equal(r.access.sshPort, 22);
  assert.equal(r.access.https, true);
  assert.deepEqual(r.access.mgmtAcl.rules, [{ list: 'mgmt', priority: 10, service: 'ssh', action: 'permit',
    family: 'ipv4', address: '192.0.2.0', prefix: 24, mask: '255.255.255.0', ifIndex: 0, portIfIndex: 0 }]);
  // The password, salt and hash columns are never requested, and the user
  // table is never read in bulk (a GETBULK would run on into them).
  for (const col of [2, 10, 11]) assert.equal(s.asked.some((o) => o.replace(/^\w+:/, '').startsWith(sys.USERS + '.' + col)), false);
  assert.equal(s.asked.some((o) => o.startsWith('bulk:' + sys.USERS)), false);
});

test('readSystem tolerates a switch that answers none of it', async () => {
  const r = await sys.readSystem(fakeSession({}));
  assert.equal(r.time.method, null);
  assert.deepEqual(r.time.servers, []);
  assert.deepEqual(r.users.list, []);
  assert.equal(r.access.ssh, null);
});

test('switchDateTime reads ddmmyyhhmmss', () => {
  assert.equal(sys.switchDateTime('010226235959'), '2026-02-01 23:59:59');
  assert.equal(sys.switchDateTime('junk'), '');
});

const idx = (str) => str.length + '.' + Array.from(Buffer.from(str)).join('.');
const userValues = (users) => {
  const v = {};
  for (const [name, priv] of users) {
    v[sys.USERS + '.1.' + idx(name)] = str(name);
    v[sys.USERS + '.3.' + idx(name)] = int(priv);
    v[sys.USERS + '.4.' + idx(name)] = int(1);
    v[sys.USERS + '.5.' + idx(name)] = int(1);
  }
  return v;
};

test('time zone, SNTP and clock writes', async () => {
  const s = fakeSession({});
  assert.deepEqual(await sys.setTimeZone(s, '-7:00', 'MST'), { zoneOffset: '-07:00', zoneCode: 'MST' });
  assert.deepEqual(s.sets[0], [{ oid: S.zoneOffset, type: T.OctetString, value: '-07:00' }, { oid: S.zoneCode, type: T.OctetString, value: 'MST' }]);
  await assert.rejects(sys.setTimeZone(s, '+15:00'), /between/);
  await assert.rejects(sys.setTimeZone(s, '+05:10'), /15 minutes/);
  await sys.setSntp(s, false);
  assert.deepEqual(s.sets[1], [{ oid: S.sntpUnicast, type: T.Integer, value: 2 }]);
  await sys.setClock(s, '2026-11-25 15:30:05');
  assert.deepEqual(s.sets[2], [{ oid: S.dateTime, type: T.OctetString, value: '251126153005' }]);
  await assert.rejects(sys.setClock(s, 'tomorrow'), /must look like/);
});

test('users: change privilege, delete, and keep the last admin', async () => {
  const s = fakeSession(userValues([['admin', 15], ['tech', 1]]));
  await sys.setUserPrivilege(s, 'tech', 7);
  assert.deepEqual(s.sets[0], [{ oid: sys.USERS + '.3.' + idx('tech'), type: T.Integer, value: 7 }]);
  await assert.rejects(sys.setUserPrivilege(s, 'tech', 5), /privilege/);
  await assert.rejects(sys.deleteUser(s, 'admin'), /only admin/);
  await assert.rejects(sys.setUserPrivilege(s, 'admin', 1), /only admin/);
  await sys.deleteUser(s, 'tech');
  assert.deepEqual(s.sets[1], [{ oid: sys.USERS + '.4.' + idx('tech'), type: T.Integer, value: 6 }]);
  assert.equal(s.sets.length, 2);
  // Two admins: either may go.
  const two = fakeSession(userValues([['admin', 15], ['root', 15]]));
  await sys.deleteUser(two, 'admin');
  assert.deepEqual(two.sets[0], [{ oid: sys.USERS + '.4.' + idx('admin'), type: T.Integer, value: 6 }]);
});

test('a management service can be turned off only while another stays on', async () => {
  const s = fakeSession({ [S.ssh]: int(1), [S.telnet]: int(2), [S.http]: int(2), [S.https]: int(2) });
  await assert.rejects(sys.setService(s, 'ssh', false), /no way to sign in/);
  assert.equal(s.sets.length, 0);
  await sys.setService(s, 'https', true);
  assert.deepEqual(s.sets[0], [{ oid: S.https, type: T.Integer, value: 1 }]);
  await sys.setService(s, 'ssh', false);
  assert.deepEqual(s.sets[1], [{ oid: S.ssh, type: T.Integer, value: 2 }]);
  await assert.rejects(sys.setService(s, 'ftp', true), /service must be/);
});

// The switch's answer to every write of the user table (1 Dec 2026): it
// refuses with CommitFailed and still carries the write out. A password
// write leaves a hash in column 2, never the "$" clear text.
const ROWS = { createAndGo: 4, destroy: 6 };
const V79 = '1.3.6.1.4.1.9.6.1.101.79';
function userSwitch(users, opts) {
  opts = opts || {};
  const values = Object.assign(userValues(users), {
    [S.pwMinLength]: int(8), [S.pwComplexity]: int(1), [S.pwMinClasses]: int(3),
    [S.pwRepeat]: int(3), [S.pwNotName]: int(1), [S.pwNotMaker]: int(1), [S.pwNotSequence]: int(1),
    [V79 + '.71.1.2.' + idx('acme')]: int(1)
  });
  for (const [name] of users) values[sys.USERS + '.2.' + idx(name)] = str('#OLDHASH');
  let n = 0;
  const s = fakeSession(values, {
    refuse: () => 'CommitFailed',
    carriedOut: (vbs) => !(opts.ignore && opts.ignore(vbs)),
    afterSet: (vbs, v) => {
      for (const vb of vbs) {
        const tail = vb.oid.slice(sys.USERS.length + 1);
        if (vb.oid.startsWith(sys.USERS + '.4.') && vb.value === ROWS.destroy) {
          for (const k of Object.keys(v)) if (k.startsWith(sys.USERS) && k.endsWith(tail.slice(1))) delete v[k];
        }
        if (vb.oid.startsWith(sys.USERS + '.2.')) {
          v[vb.oid] = opts.noPassword ? str('') : str('#HASH' + (++n));
        }
        if (vb.oid.startsWith(sys.PASSWORDS + '.3.') && !opts.tableIgnored) {
          v[sys.USERS + '.2.' + vb.oid.slice(sys.PASSWORDS.length + 3)] = str('#HASH' + (++n));
        }
      }
    }
  });
  return s;
}

test('add user: one createAndGo with "$" and the password, taken although the switch says CommitFailed', async () => {
  const s = userSwitch([['admin', 15]]);
  const r = await sys.addUser(s, 'tech', 'Gx7-pLm2qR', 7);
  assert.deepEqual(r, { user: 'tech', privilege: 7, via: 'createAndGo with the password' });
  assert.deepEqual(s.sets[0], [
    { oid: sys.USERS + '.2.' + idx('tech'), type: T.OctetString, value: '$Gx7-pLm2qR' },
    { oid: sys.USERS + '.3.' + idx('tech'), type: T.Integer, value: 7 },
    { oid: sys.USERS + '.4.' + idx('tech'), type: T.Integer, value: 4 }]);
  assert.equal(s.sets.length, 1);
  // The password never appears in what the route logs.
  assert.equal(JSON.stringify(r).includes('Gx7'), false);
});

test('add user: a row left without a password is removed, and the add is reported as failed', async () => {
  const s = userSwitch([['admin', 15]], { noPassword: true });
  await assert.rejects(sys.addUser(s, 'tech', 'Gx7-pLm2qR', 1), /did not add tech/);
  assert.deepEqual(s.sets[1], [{ oid: sys.USERS + '.4.' + idx('tech'), type: T.Integer, value: 6 }]);
  assert.equal(await (async () => { const v = await new Promise((r) => s.get([sys.USERS + '.3.' + idx('tech')], (e, vb) => r(vb[0]))); return snmp.isVarbindError(v); })(), true);
});

test('add user: an existing name and a password the switch would refuse are stopped before any write', async () => {
  const s = userSwitch([['admin', 15]]);
  await assert.rejects(sys.addUser(s, 'admin', 'Gx7-pLm2qR', 1), /already exists/);
  await assert.rejects(sys.addUser(s, 'tech', 'Ab1', 1), /at least 8/);
  await assert.rejects(sys.addUser(s, 'tech', 'abcdefgh1', 1), /at least 3 of/);
  await assert.rejects(sys.addUser(s, 'tech', 'Aaaaa1-bcd', 1), /more than 3 times/);
  await assert.rejects(sys.addUser(s, 'tech', 'has space1A', 1), /without spaces/);
  await assert.rejects(sys.addUser(s, 'tech', '', 1), /Enter a password/);
  await assert.rejects(sys.addUser(s, 'bad name', 'Gx7-pLm2qR', 1), /user name/);
  await assert.rejects(sys.addUser(s, 'tech', 'Gx7-pLm2qR', 3), /privilege/);
  assert.equal(s.sets.length, 0);
});

test('checkPassword follows the switch rules it reads', () => {
  const rules = { minLength: 8, complexity: true, minClasses: 3, maxRepeat: 3, notUserName: true, notMaker: true };
  assert.equal(sys.checkPassword('Gx7-pLm2qR', 'tech', rules), 'Gx7-pLm2qR');
  assert.throws(() => sys.checkPassword('Techuser1', 'techuser1', rules), /user name/);
  assert.throws(() => sys.checkPassword('Ocsic', 'x', Object.assign({}, rules, { minLength: 1, minClasses: 1 })), /cisco/);
  // Complexity off: only the length counts.
  assert.equal(sys.checkPassword('aaaaaaaa', 'x', { minLength: 8, complexity: false }), 'aaaaaaaa');
});

test('change password: the password table first, taken when the stored hash changes', async () => {
  const s = userSwitch([['admin', 15], ['tech', 1]]);
  const r = await sys.setUserPassword(s, 'tech', 'Nw5+kTr8zQ');
  assert.deepEqual(r, { user: 'tech', via: 'the password table' });
  assert.deepEqual(s.sets[0], [
    { oid: sys.PASSWORDS + '.1.' + idx('tech'), type: T.OctetString, value: 'tech' },
    { oid: sys.PASSWORDS + '.3.' + idx('tech'), type: T.OctetString, value: 'Nw5+kTr8zQ' },
    { oid: sys.PASSWORDS + '.4.' + idx('tech'), type: T.OctetString, value: 'Nw5+kTr8zQ' }]);
  assert.equal(s.sets.length, 1);
});

test('change password: falls back to the user table, and fails when nothing changes', async () => {
  const s = userSwitch([['admin', 15], ['tech', 1]], { tableIgnored: true });
  assert.deepEqual(await sys.setUserPassword(s, 'tech', 'Nw5+kTr8zQ'), { user: 'tech', via: 'the user table' });
  assert.deepEqual(s.sets[1], [{ oid: sys.USERS + '.2.' + idx('tech'), type: T.OctetString, value: '$Nw5+kTr8zQ' }]);
  const none = userSwitch([['admin', 15], ['tech', 1]], { ignore: () => true });
  await assert.rejects(sys.setUserPassword(none, 'tech', 'Nw5+kTr8zQ'), /did not change the password of tech/);
  await assert.rejects(sys.setUserPassword(none, 'ghost', 'Nw5+kTr8zQ'), /no user called ghost/);
});

test('readSystem reports the password rules', async () => {
  const r = await sys.readSystem(userSwitch([['admin', 15]]));
  assert.deepEqual(r.users.rules, { minLength: 8, complexity: true, minClasses: 3, maxRepeat: 3, notUserName: true, notMaker: true,
    notSequence: true, excluded: ['acme'] });
});

test('checkPassword: look-alike cisco, counting and keyboard runs, excluded words (the C!sc0123 refusal)', () => {
  const rules = { minLength: 8, complexity: true, minClasses: 3, maxRepeat: 3, notUserName: true, notMaker: true, notSequence: true, excluded: ['acme'] };
  assert.throws(() => sys.checkPassword('C!sc0123', 'example', rules), /cisco/);
  assert.throws(() => sys.checkPassword('C!sc0482', 'example', rules), /cisco/);
  assert.throws(() => sys.checkPassword('X0c$!c-9Q', 'example', rules), /cisco/);
  assert.throws(() => sys.checkPassword('Tqmr0123!', 'example', rules), /4 characters in a row.*0123/);
  assert.throws(() => sys.checkPassword('Pq7!dcba', 'example', rules), /dcba/);
  assert.throws(() => sys.checkPassword('7!QwErTz', 'example', rules), /QwEr/);
  assert.throws(() => sys.checkPassword('My-Acme-9x', 'example', rules), /acme/);
  assert.equal(sys.checkPassword('Gx7-pLm2qR', 'example', rules), 'Gx7-pLm2qR');
  assert.equal(sys.checkPassword('Tqmr0124!', 'example', rules), 'Tqmr0124!');
});

test('add user: WrongValue on the password reads as the switch turning the password down', async () => {
  const s = userSwitch([['admin', 15]]);
  const wrong = fakeSession({ [sys.USERS + '.3.' + idx('admin')]: int(15) }, { refuse: () => 'WrongValue: ' + sys.USERS + '.2' });
  await assert.rejects(sys.addUser(wrong, 'tech', 'Gx7-pLm2qR', 1), /turned down this password/);
  assert.ok(s);
});

// SNTP servers: the switch takes a new row only as polled, key 0 (Unsigned32)
// and createAndGo in one PDU (probe of 1 Dec 2026, docs/SWITCH-NOTES.md).
const sntpIdx = (a) => sys.sntpServerIndex(a);
const sntpSwitch = (rows, hooks) => {
  const values = {};
  for (const a of rows) values[sys.SNTP_SERVERS + '.10.' + sntpIdx(a)] = int(1);
  return fakeSession(values, Object.assign({
    afterSet: (vbs, v) => {
      for (const vb of vbs) {
        if (!vb.oid.startsWith(sys.SNTP_SERVERS + '.10.')) continue;
        if (vb.value === 4) v[vb.oid] = int(1);
        if (vb.value === 6) delete v[vb.oid];
      }
    }
  }, hooks));
};

test('time servers: indexed by address type, length and address, as the switch-made rows are', () => {
  assert.equal(sntpIdx('pool.ntp.org'), '16.12.112.111.111.108.46.110.116.112.46.111.114.103');
  assert.equal(sntpIdx('192.0.2.11'), '1.4.192.0.2.11');
  assert.equal(sntpIdx('2001:db8::1'), '2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1');
});

test('add time server: polled, key 0 as Unsigned32 and createAndGo in one PDU, taken when the row reads active', async () => {
  const s = sntpSwitch(['pool.ntp.org']);
  const r = await sys.addSntpServer(s, ' 192.0.2.11 ');
  assert.deepEqual(r, { server: '192.0.2.11', via: 'polled, key 0 and createAndGo' });
  const o = (c) => sys.SNTP_SERVERS + '.' + c + '.1.4.192.0.2.11';
  assert.deepEqual(s.sets, [[
    { oid: o(3), type: T.Integer, value: 1 },
    { oid: o(9), type: T.Gauge, value: 0 },
    { oid: o(10), type: T.Integer, value: 4 }]]);
  await sys.addSntpServer(s, 'time.example.net');
  assert.equal(s.sets[1][2].oid, sys.SNTP_SERVERS + '.10.' + sntpIdx('time.example.net'));
});

test('add time server: a refusal or a row that does not read active is undone and reported', async () => {
  const refused = sntpSwitch([], { refuse: () => 'InconsistentValue' });
  await assert.rejects(sys.addSntpServer(refused, '192.0.2.11'), /did not add 192.0.2.11.*InconsistentValue/);
  const half = sntpSwitch([], { afterSet: (vbs, v) => { for (const vb of vbs) if (vb.oid.includes('.10.') && vb.value === 4) v[vb.oid] = int(2); else if (vb.value === 6) delete v[vb.oid]; } });
  await assert.rejects(sys.addSntpServer(half, '192.0.2.11'), /did not add/);
  assert.deepEqual(half.sets[1], [{ oid: sys.SNTP_SERVERS + '.10.1.4.192.0.2.11', type: T.Integer, value: 6 }]);
});

test('add time server: a duplicate, IPv6 and a bad address are stopped before any write', async () => {
  const s = sntpSwitch(['pool.ntp.org']);
  await assert.rejects(sys.addSntpServer(s, 'pool.ntp.org'), /already a time server/);
  await assert.rejects(sys.addSntpServer(s, '2001:db8::1'), /IPv6 time servers are not supported/);
  await assert.rejects(sys.addSntpServer(s, '10.1.2'), /not a valid IPv4/);
  await assert.rejects(sys.addSntpServer(s, '239.1.1.1'), /not a valid time server/);
  await assert.rejects(sys.addSntpServer(s, 'bad_name'), /not a valid host name/);
  await assert.rejects(sys.addSntpServer(s, ''), /Enter a time server/);
  assert.equal(s.sets.length, 0);
});

test('remove time server: destroy, taken when the row is gone', async () => {
  const s = sntpSwitch(['pool.ntp.org']);
  assert.deepEqual(await sys.removeSntpServer(s, 'pool.ntp.org'), { removed: 'pool.ntp.org' });
  assert.deepEqual(s.sets, [[{ oid: sys.SNTP_SERVERS + '.10.' + sntpIdx('pool.ntp.org'), type: T.Integer, value: 6 }]]);
  await assert.rejects(sys.removeSntpServer(s, 'pool.ntp.org'), /is not a time server/);
  const stuck = sntpSwitch(['pool.ntp.org'], { afterSet: () => {} });
  await assert.rejects(sys.removeSntpServer(stuck, 'pool.ntp.org'), /still lists/);
});

// Summer time, encoded from what .253 stored for "recurring eu" and "usa"
// (probe of 2 Dec 2026). The fake keeps OCTET STRINGs as text; the real
// session returns Buffers, which String() turns back into the same text.
function dstValues() {
  return { [S.dstMode]: int(3), [S.dstStart]: str('\0'.repeat(14)), [S.dstEnd]: str('\0'.repeat(14)), [S.dstOffset]: int(60), [S.dstCode]: str('') };
}

test('summer time: the switch-made EU and USA rows decode to their presets', () => {
  assert.deepEqual(sys.dstRule(1, '06 01 03 01:00', '06 01 10 01:00').preset, 'eu');
  assert.deepEqual(sys.dstRule(1, '02 01 03 02:00', '01 01 11 02:00').preset, 'usa');
  assert.deepEqual(sys.dstRule(1, '01 02 04 01:00', '04 06 09 23:30'),
    { preset: 'custom', start: { week: 1, day: 2, month: 4, time: '01:00' }, end: { week: 4, day: 6, month: 9, time: '23:30' } });
  assert.equal(sys.dstRule(3, '', ''), null);
});

test('summer time: each value in its own SET, mode first, read back', async () => {
  const values = dstValues();
  const s = fakeSession(values);
  const r = await sys.setSummerTime(s, { on: true, preset: 'eu', code: 'CEST' });
  assert.equal(r.via, 'one value per SET, mode first');
  assert.deepEqual(s.sets.map((p) => p.map((v) => [v.oid, v.value])), [
    [[S.dstMode, 1]], [[S.dstStart, '06 01 03 01:00']], [[S.dstEnd, '06 01 10 01:00']], [[S.dstOffset, 60]], [[S.dstCode, 'CEST']]]);
});

test('summer time: a custom rule is encoded WW DD MM hh:mm; off is mode none(3)', async () => {
  const values = dstValues();
  const s = fakeSession(values);
  await sys.setSummerTime(s, { on: true, start: { week: 2, day: 1, month: 3, time: '2:15' }, end: { week: 6, day: 7, month: 10, time: '03:45' }, offsetMin: 45 });
  assert.equal(String(values[S.dstStart][1]), '02 01 03 02:15');
  assert.equal(String(values[S.dstEnd][1]), '06 07 10 03:45');
  await sys.setSummerTime(s, { on: false });
  assert.equal(values[S.dstMode][1], 3);
});

test('summer time: a refused value is undone and bad input is stopped before any write', async () => {
  const values = dstValues();
  const s = fakeSession(values, { refuse: (vbs) => (vbs[0].oid === S.dstEnd ? 'WrongValue' : null) });
  await assert.rejects(sys.setSummerTime(s, { on: true, preset: 'usa' }), /did not take the summer time rule.*WrongValue/);
  assert.equal(values[S.dstMode][1], 3);
  const t = fakeSession(dstValues());
  await assert.rejects(sys.setSummerTime(t, { on: true, start: { week: 5, day: 1, month: 3, time: '02:00' }, end: { week: 1, day: 1, month: 11, time: '02:00' } }), /week must be/);
  await assert.rejects(sys.setSummerTime(t, { on: true, preset: 'eu', offsetMin: 0 }), /1 to 1440/);
  assert.equal(t.sets.length, 0);
});

// .253 (4.1.9.92, 4 Dec 2026): own stratum 3, row 2 (the server synced to)
// time-b.timefreq.bldrdoc.gov by name (type 16), unicast, stratum 1.
test('readTime says which time server the clock follows, and the switch’s own stratum', async () => {
  const v = {};
  v[S.ownStratum] = int(3);
  for (const row of [1, 2]) {
    v[sys.SNTP_SYNC + '.2.' + row] = int(16);
    v[sys.SNTP_SYNC + '.3.' + row] = str('time-b.timefreq.bldrdoc.gov');
    v[sys.SNTP_SYNC + '.6.' + row] = int(2);
    v[sys.SNTP_SYNC + '.7.' + row] = int(1);
  }
  const t = await sys.readTime(fakeSession(v));
  assert.equal(t.sntp.ownStratum, 3);
  assert.deepEqual(t.sntp.synced, { address: 'time-b.timefreq.bldrdoc.gov', type: 'unicast', stratum: 1 });
  // Sync type none: following no server.
  v[sys.SNTP_SYNC + '.6.2'] = int(1);
  assert.equal((await sys.readTime(fakeSession(v))).sntp.synced, null);
});

// ---- Auto-provisioning (v2.24), as .253 answered on 3 Dec 2026 ----

function autoProv() {
  return {
    [S.autoConfig]: int(1), [S.autoConfigStatus]: int(1), [S.autoUpdate]: int(1), [S.autoUpdateStatus]: int(1),
    [S.pnpState]: int(1), [S.pnpAdmin]: int(0), [S.pnpServerType]: int(16), [S.pnpServer]: str('pnpserver'),
    [sys.PNP_STATIC + '.28.2']: int(0), [sys.PNP_STATIC + '.29.2']: int(1)
  };
}

test('readSystem reports DHCP auto-config, auto-update and Plug and Play, all on as .253 left the factory', async () => {
  const r = await sys.readSystem(fakeSession(autoProv()));
  assert.deepEqual(r.autoProvision, {
    config: { on: true, last: null }, firmware: { on: true, last: null },
    pnp: { on: true, state: 'looking for its server', server: 'pnpserver' }
  });
});

test('auto-config and auto-update are one SET each, read back', async () => {
  const s = fakeSession(autoProv());
  assert.equal((await sys.setAutoProvision(s, 'config', false)).via, 'one SET');
  assert.deepEqual(s.sets[0].map((v) => [v.oid, v.value]), [[S.autoConfig, 2]]);
  await sys.setAutoProvision(s, 'firmware', false);
  assert.deepEqual(s.sets[1].map((v) => [v.oid, v.value]), [[S.autoUpdate, 2]]);
  const r = await sys.readSystem(s);
  assert.equal(r.autoProvision.config.on, false);
  assert.equal(r.autoProvision.firmware.on, false);
  await assert.rejects(sys.setAutoProvision(s, 'telnet', false), /what must be/);
});

test('Plug and Play is turned off by the form whose read-back shows it off', async () => {
  // A switch that applies the hand-set admin state only with its owner set to static.
  const s = fakeSession(autoProv(), {
    afterSet: (vbs, values) => {
      const owner = vbs.find((v) => v.oid === sys.PNP_STATIC + '.29.2');
      const admin = vbs.find((v) => v.oid === sys.PNP_STATIC + '.28.2');
      if (owner && admin) { values[S.pnpAdmin] = [T.Integer, admin.value]; values[S.pnpState] = [T.Integer, admin.value ? 5 : 1]; }
    }
  });
  const r = await sys.setAutoProvision(s, 'pnp', false);
  assert.equal(r.via, 'static row 2 with owner');
  assert.equal(r.refused.length, 1);
  assert.deepEqual(s.sets[1].map((v) => [v.oid, v.value]), [[sys.PNP_STATIC + '.28.2', 1], [sys.PNP_STATIC + '.29.2', 2]]);
  assert.equal((await sys.readSystem(s)).autoProvision.pnp.on, false);
  assert.ok(!s.asked.some((o) => o.startsWith(sys.PNP + '.13') || o.startsWith(sys.PNP_STATIC + '.13')), 'never the PnP password');
});
