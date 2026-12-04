'use strict';
// Neighbour checks (switch-neighbours.js) against the .253 recording: what
// its two phones and this end said over LLDP on 4 Dec 2026.
process.env.SNMP_MAX_RPS = '100000';
const test = require('node:test');
const assert = require('node:assert/strict');
const nb = require('../switch-neighbours');
const { recordedAgent } = require('../scripts/lib/snmp-recording');
const fx = require('./fixtures/live/switch-253-agent.json');

test('the advertised speeds come from the 2-byte bitmap, top bit first', () => {
  assert.deepEqual(nb.capWords(Buffer.from([0x6c, 0x01])), ['10 half', '10 full', '100 half', '100 full', '1000 full']);
  assert.deepEqual(nb.capWords('8c 01'), ['100 half', '100 full', '1000 full']);
  assert.equal(nb.mauWords(30), '1000 full');
  assert.equal(nb.mauWords(0), null);
  assert.equal(nb.mauWords(113), 'type 113');
});

test('readNeighbours sets each end of a phone link side by side', async () => {
  const counter = {};
  const d = await nb.readNeighbours(recordedAgent(fx.varbinds).session(counter));
  const p1 = d.neighbours.find((n) => n.port === 1);
  assert.equal(p1.remIndex, 9);
  assert.equal(p1.remote.autoneg.enabled, true);
  assert.equal(p1.local.autoneg.enabled, false, 'port 1 has negotiation off at this end');
  assert.equal(p1.remote.mau, '1000 full');
  assert.equal(p1.local.pvid, 11);
  assert.equal(p1.remote.pvid, undefined, 'the phone sent no PVID');
  assert.deepEqual(p1.remote.power, { requestedW: 6, allocatedW: 6 });
  assert.deepEqual(p1.local.eee, { tx: 17, rx: 17 });
  assert.deepEqual(p1.policies.map((x) => [x.app, x.priority, x.dscp, x.unknown, x.tagged]),
    [['voice signalling', 3, 24, true, false], ['voice', 5, 46, true, false]]);
  assert.deepEqual(d.ports.find((x) => x.port === 1).lldp, { sent: 359, received: 178, discarded: 0, errors: 0, agedOut: 1 });
  assert.deepEqual(d.ports.find((x) => x.port === 1).pause, { mode: 'off', received: 0, sent: 0 });
  // This end is read only for the ports with a neighbour: no GET names port 3's local rows.
  assert.ok(d.neighbours.every((n) => n.port === 1 || n.port === 2));
});

test('readNeighbours on a switch that answers none of it is empty, not an error', async () => {
  const d = await nb.readNeighbours(recordedAgent([]).session({}));
  assert.deepEqual(d, { neighbours: [], ports: [], lacp: [] });
});

// .253 had no LACP channel on 4 Dec 2026; two members laid out as
// IEEE8023-LAG-MIB gives them.
test('readNeighbours lists LACP members with their PDUs, state and changes', async () => {
  const S = nb.T.lacpStats, D = nb.T.lacpDebug;
  const vb = [];
  for (const [ix, rx, tx, mux, pc] of [[5, 120, 121, 6, 0], [6, 3, 118, 2, 4]]) {
    vb.push([S + '.1.' + ix, 65, rx], [S + '.5.' + ix, 65, 0], [S + '.6.' + ix, 65, tx]);
    vb.push([D + '.3.' + ix, 2, mux], [D + '.11.' + ix, 65, 1], [D + '.12.' + ix, 65, pc]);
  }
  const d = await nb.readNeighbours(recordedAgent(vb).session({}));
  assert.deepEqual(d.lacp, [
    { port: 5, received: 120, illegal: 0, sent: 121, state: 'in use', actorChanges: 1, partnerChanges: 0 },
    { port: 6, received: 3, illegal: 0, sent: 118, state: 'waiting', actorChanges: 1, partnerChanges: 4 }]);
});
