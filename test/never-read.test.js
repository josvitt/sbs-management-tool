'use strict';

// snmp-core's NEVER_READ guard: no request through the per-switch gate makes
// a switch read rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm, whose
// read crashed .253 (docs/SWITCH-NOTES.md). The fake switch holds one user's
// key in three fragments and its two fingerprint rows, as .253 did with an
// RSA key on 3 Dec 2026, plus the SSH session table after them.
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const core = require('../snmp-core');
const { fakeSession } = require('./support/fake-snmp');

const T = snmp.ObjectType;
const V = '1.3.6.1.4.1.9.6.1.101';
const KEYS = V + '.78.2.3.1';
const PRINTS = V + '.78.2.5.1';
const ALGORITHM = PRINTS + '.2';
const joe = '3.106.111.101';

function sshTables() {
  const v = {};
  v[V + '.78.2.2.1.3.1.0'] = [T.OctetString, Buffer.from('host-print')];
  for (const f of [0, 1, 2]) {
    v[KEYS + '.1.' + joe + '.' + f] = [T.OctetString, Buffer.from('joe')];
    v[KEYS + '.2.' + joe + '.' + f] = [T.Integer, f];
    v[KEYS + '.3.' + joe + '.' + f] = [T.OctetString, Buffer.from('part' + f)];
    v[KEYS + '.4.' + joe + '.' + f] = [T.Integer, 1];
  }
  for (const d of [0, 1]) {
    v[PRINTS + '.1.' + joe + '.' + d] = [T.OctetString, Buffer.from('joe')];
    v[ALGORITHM + '.' + joe + '.' + d] = [T.Integer, 880428628];
    v[PRINTS + '.3.' + joe + '.' + d] = [T.Integer, d];
    v[PRINTS + '.4.' + joe + '.' + d] = [T.OctetString, Buffer.from(d ? 'xabab' : 'MD5:aa:bb')];
  }
  v[V + '.78.2.6.1.1.1'] = [T.Integer, 1];
  v[V + '.78.2.101.0'] = [T.Integer, 22];
  return v;
}

async function withSwitch(fn) {
  const fake = fakeSession(sshTables());
  core.setSessionFactory(() => fake);
  try { await fn(core.buildSnmpSession({ host: '192.0.2.77', community: 'x' }), fake); }
  finally { core.setSessionFactory(null); }
}

const walk = (session, oid, mode) => new Promise((resolve) =>
  core.boundedWalk(session, oid, { mode, raw: true }, (err, rows) => resolve(rows)));
const read = (fake) => fake.answered.filter((o) => o === ALGORITHM || o.startsWith(ALGORITHM + '.'));

test('a GET of the algorithm is refused before anything is sent', async () => {
  await withSwitch(async (session, fake) => {
    const err = await new Promise((resolve) => session.get([PRINTS + '.4.' + joe + '.0', ALGORITHM + '.' + joe + '.0'], (e) => resolve(e)));
    assert.match(err.message, /never reads rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm/);
    assert.deepEqual(fake.asked, []);
  });
});

test('a walk of the SSH tables, bulk or one row at a time, skips the algorithm and keeps the rest', async () => {
  for (const mode of ['getbulk', 'next']) {
    await withSwitch(async (session, fake) => {
      const rows = await walk(session, V + '.78.2', mode);
      const oids = rows.map((r) => r.oid);
      assert.deepEqual(read(fake), [], mode + ' read the algorithm');
      assert.ok(oids.includes(KEYS + '.3.' + joe + '.2'), mode + ': the key text is there');
      assert.ok(oids.includes(PRINTS + '.4.' + joe + '.1'), mode + ': the fingerprints are there');
      assert.ok(oids.includes(V + '.78.2.101.0'), mode + ': the walk carries on past the tables');
    });
  }
});

test('a bulk walk of the key table, a column at a time or together, never runs on into the algorithm', async () => {
  for (const base of [KEYS, KEYS + '.3', KEYS + '.4', [KEYS + '.3', KEYS + '.4'], PRINTS + '.1']) {
    await withSwitch(async (session, fake) => {
      await walk(session, base, 'getbulk');
      assert.deepEqual(read(fake), [], JSON.stringify(base));
    });
  }
});

test('a GETNEXT from inside the skipped range lands on the fingerprint', async () => {
  await withSwitch(async (session, fake) => {
    const vbs = await new Promise((resolve, reject) => session.getNext([PRINTS + '.1.' + joe + '.1'], (e, x) => (e ? reject(e) : resolve(x))));
    assert.equal(vbs[0].oid, PRINTS + '.4.' + joe + '.0');
    assert.deepEqual(read(fake), []);
  });
});

test('requests elsewhere go out unchanged', () => {
  const cb = () => {};
  const args = [['1.3.6.1.2.1.2.2.1.2'], 0, 20, cb];
  assert.deepEqual(core.guardRequest('getBulk', args), args);
  assert.deepEqual(core.guardRequest('get', [['1.3.6.1.2.1.1.3.0'], cb]), [['1.3.6.1.2.1.1.3.0'], cb]);
  assert.deepEqual(core.guardRequest('getBulk', [[V + '.78.2.3.1.3'], 0, 20, cb]), [[V + '.78.2.3.1.3'], 0, 1, cb]);
});
