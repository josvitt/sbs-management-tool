'use strict';
// Why the switch refused a SET (snmp-core.js): the row of the switch's
// diagnostics table at 0xFFFFFFFF holds the last refused request's id and
// text. On .253 (4.1.9.92, 4 Dec 2026) it read 938680 and "Protocol is not
// enabled on the interface."
const test = require('node:test');
const assert = require('node:assert/strict');
const snmp = require('net-snmp');
const core = require('../snmp-core');

const T = snmp.ObjectType;

// A session whose SETs the switch refuses (status 6, noAccess) and whose
// diagnostics row says `diag` ({ id, text }) at the time it is read.
function refusingSwitch(diag) {
  const asked = [];
  const raw = {
    get(oids, cb) {
      asked.push(oids.slice());
      setImmediate(() => cb(null, oids.map((oid) => (oid === core.DIAG_LAST[0] ? { oid, type: T.Integer, value: diag.id }
        : { oid, type: T.OctetString, value: Buffer.from(diag.text) }))));
    },
    set(vbs, cb) {
      const e = new Error('NoAccess: 1.3.6.1.2.1.1.5.0'); e.status = 6;
      if (diag.next) Object.assign(diag, diag.next);
      setImmediate(() => cb(e));
    }
  };
  return { raw, asked };
}

const setOnce = (s) => new Promise((res) => s.set([{ oid: '1.3.6.1.2.1.1.5.0', type: T.OctetString, value: 'x' }], (e) => res(e)));

test('a refused SET carries the reason the switch gives', async () => {
  const diag = { id: 938679, text: 'An older refusal', next: { id: 938680, text: 'Protocol is not enabled on the interface.' } };
  const { raw, asked } = refusingSwitch(diag);
  const s = core.limitRequests(raw, '192.0.2.61', 161);
  const e = await setOnce(s);
  assert.equal(e.switchSays, 'Protocol is not enabled on the interface.');
  assert.match(e.message, /^NoAccess: .* The switch says: “Protocol is not enabled on the interface\.”$/);
  // First the id it already held, then after the refusal the id and text.
  assert.deepEqual(asked, [[core.DIAG_LAST[0]], core.DIAG_LAST]);
});

test('a refusal never borrows the text of one already reported, or of one from before the first write', async () => {
  const diag = { id: 5, text: 'From before the app started' };
  const { raw } = refusingSwitch(diag);
  const s = core.limitRequests(raw, '192.0.2.62', 161);
  assert.equal((await setOnce(s)).switchSays, undefined);
  diag.next = { id: 6, text: 'The value is out of range.' };
  assert.equal((await setOnce(s)).switchSays, 'The value is out of range.');
  delete diag.next;
  const e = await setOnce(s);
  assert.equal(e.switchSays, undefined);
  assert.doesNotMatch(e.message, /The switch says/);
});

test('a SET that fails without an error status (a timeout) reads no reason', async () => {
  const asked = [];
  const raw = {
    get(oids, cb) { asked.push(oids); setImmediate(() => cb(null, oids.map((oid) => ({ oid, type: T.Integer, value: 1 })))); },
    set(vbs, cb) { setImmediate(() => cb(new Error('Request timed out'))); }
  };
  const s = core.limitRequests(raw, '192.0.2.63', 161);
  const e = await setOnce(s);
  assert.equal(e.message, 'Request timed out');
  assert.equal(asked.length, 1, 'only the id before the first write');
});
