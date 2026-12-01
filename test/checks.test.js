'use strict';

// The Health checks' presets (checks.js): what may go where, the file that
// keeps the choice, the route that changes it, and the collector honouring
// it - a check in the 30-second preset is read and judged every tick, one in
// the full-read preset with the full read, and one that is off not at all.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const http = require('http');

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-checks-'));
const file = path.join(dir, 'checks.json');
const checks = require('../checks');
checks.useFile(file);
const collector = require('../collector');
const { buildAlerts } = require('../health');

test.beforeEach(() => { try { fs.unlinkSync(file); } catch (e) { /* none yet */ } checks.useFile(file); });

test('the usual presets are today\'s: the probe\'s numbers every 30 seconds, the findings with the full read', () => {
  const p = checks.places();
  for (const id of ['reach', 'restart', 'cpu', 'poe', 'pps', 'saved']) assert.equal(p[id], 'fast', id);
  for (const id of ['led', 'poeFaults', 'poeBudget', 'cpu5', 'temp', 'psu', 'fans', 'flash', 'stp', 'dot1x', 'portErrors', 'clock']) assert.equal(p[id], 'full', id);
  const plan = checks.plan();
  assert.deepEqual(plan.probe, { cpu: true, poeW: true, cpuPps: true, configSaved: true });
  assert.deepEqual(plan.scalars, []);
  assert.deepEqual(plan.tables, []);
});

test('checks move between presets, are kept in checks.json, and go back with reset', () => {
  checks.update({ led: 'fast', temp: 'fast', cpu: 'full', fans: 'off' });
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')).places, { led: 'fast', temp: 'fast', cpu: 'full', fans: 'off' });
  checks.useFile(file);   // read back from disk
  const plan = checks.plan();
  assert.equal(plan.probe.cpu, false, 'CPU is no longer read by the probe');
  assert.deepEqual(plan.scalars, ['rlEnvSystemLed.0']);
  assert.deepEqual(plan.tables, ['sensors']);
  assert.ok(plan.off.has('fans'));
  // Moving a check back to its usual preset leaves nothing for it in the file.
  checks.update({ led: 'full' });
  assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).places.led, undefined);
  checks.update({}, true);
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')).places, {});
});

test('Answering and Restart stay in the 30-second preset, and the saved flag cannot be turned off', () => {
  assert.throws(() => checks.update({ reach: 'full' }), /always runs every 30 seconds/);
  assert.throws(() => checks.update({ restart: 'off' }), /always runs every 30 seconds/);
  assert.throws(() => checks.update({ saved: 'off' }), /cannot be turned off/);
  assert.throws(() => checks.update({ nope: 'fast' }), /no check called/);
  assert.throws(() => checks.update({ temp: 'hourly' }), /Unknown preset/);
  assert.equal(fs.existsSync(file), false, 'a refused change saves nothing');
  checks.update({ saved: 'full' });
  assert.equal(checks.places().saved, 'full');
});

test('every finding the full read makes has its check', () => {
  const h = baseData({ led: 'amber', cpu5: 95, temp: 90, psu: 'critical', fan: 'warning', flashFree: 1 });
  h.poePorts = [{ index: '1.3', portIndex: '3', pethPsePortDetectionStatus: { value: 4, display: 'fault' } }];
  h.poe = [{ index: '1', pethMainPsePower: { value: 100 }, pethMainPseConsumptionPower: { value: 95 } }];
  h.dot1xLocked = [{ index: '1', mac: { value: 'aa' }, port: { value: 'gi1' } }];
  h.pvstInconsistencies = [{ index: '1.1', port: { value: 'gi1' } }];
  const alerts = buildAlerts(h).filter((a) => a.severity !== 'ok');
  assert.ok(alerts.length >= 9);
  for (const a of alerts) assert.ok(checks.ownerOf(a), 'owned: ' + a.area + ' ' + a.message);
});

// ---- the collector --------------------------------------------------------

function baseData(o) {
  o = o || {};
  const cell = (v, d) => (d === undefined ? { value: v } : { value: v, display: d });
  return {
    collectedAt: 'full-1',
    scalars: {
      rlEnvSystemLed: cell(o.led === 'amber' ? 2 : 1, o.led || 'green'),
      rlCpuUtilDuringLast5Minutes: cell(o.cpu5 || 10),
      rlFileTotalSizeOfFlash: cell(100), rlFileFreeSizeOfFlash: cell(o.flashFree || 50),
      rlRunningCDBequalToStartupCDB: cell(1, 'true')
    },
    psus: [{ index: '1', rlEnvMonSupplyState: cell(1, o.psu || 'normal') }],
    fans: [{ index: '1', rlEnvMonFanState: cell(1, o.fan || 'normal') }],
    sensors: [{ index: '1', entPhySensorType: cell(8, 'celsius'), entPhySensorValue: cell(o.temp || 40) }],
    poe: [], poePorts: [], interfaces: [], dot1xLocked: [], stpPorts: [], pvstInconsistencies: [],
    summary: { poeUsedW: 12 }
  };
}

function start(over) {
  const seen = { probes: [], collects: [], events: [], samples: [] };
  collector.start(Object.assign({
    probe: async (target, plan) => { seen.probes.push(plan); return { reachable: true, uptime: 100, cpu: plan && plan.probe.cpu ? 7 : null }; },
    collect: async (target, opts) => { seen.collects.push(opts); const d = baseData(); d.alerts = buildAlerts(d); return d; },
    loadSwitches: () => [],
    events: { record: (host, e) => seen.events.push(e) },
    history: { append: (host, s) => seen.samples.push(...s) },
    checks, buildAlerts
  }, over || {}), { schedule: false });
  return seen;
}

test('a finding check moved to 30 seconds is read and judged on the ticks between full reads', async () => {
  checks.update({ led: 'fast', temp: 'fast' });
  let led = 'green';
  let temp = 40;
  const seen = start({
    probe: async (target, plan) => {
      seen.probes.push(plan);
      return { reachable: true, uptime: 100, configSaved: true,
        scalars: plan.scalars.includes('rlEnvSystemLed.0') ? { rlEnvSystemLed: { value: led === 'amber' ? 2 : 1, display: led } } : {} };
    },
    collect: async (target, opts) => {
      seen.collects.push(opts);
      if (opts && opts.only) return { partial: true, keys: ['sensors'], sensors: baseData({ temp }).sensors };
      const d = baseData(); d.alerts = buildAlerts(d); return d;
    }
  });
  try {
    const entry = { target: { host: '192.0.2.91', port: 161 } };
    await collector._internals.pollOnce(entry, {});          // full read
    assert.deepEqual(seen.probes[0].scalars, ['rlEnvSystemLed.0']);
    led = 'amber'; temp = 90;
    const snap = await collector._internals.pollOnce(entry, {});   // a 30-second tick
    assert.deepEqual(seen.collects[1], { only: ['sensors'] }, 'one partial read of the 30-second checks\' tables');
    const areas = snap.data.alerts.map((a) => a.check).sort();
    assert.deepEqual(areas, ['led', 'temp']);
    const raised = seen.events.filter((e) => e.type === 'alert' && e.state === 'raised' && e.severity !== 'ok').map((e) => e.area).sort();
    assert.deepEqual(raised, ['System', 'Temperature'], 'raised within the tick, not at the next full read');
    assert.equal(snap.data.collectedAt, 'full-1', 'still the same full read');
    assert.ok(snap.checks && snap.checks.alerts.length === 2, 'the page is handed the new judgement');
    assert.equal(snap.checks.tables.sensors[0].entPhySensorValue.value, 90);
    led = 'green'; temp = 40;
    const back = await collector._internals.pollOnce(entry, {});
    assert.deepEqual(back.data.alerts.map((a) => a.severity), ['ok']);
    assert.equal(seen.events.filter((e) => e.state === 'cleared' && e.severity !== 'ok').length, 2);
  } finally {
    collector.stop();
  }
});

test('a check that is off raises nothing, and a probe number in the full read is sampled from it', async () => {
  checks.update({ temp: 'off', cpu: 'full' });
  const seen = start({
    collect: async (target, opts) => {
      seen.collects.push(opts);
      const d = baseData({ temp: 90 }); d.alerts = buildAlerts(d); return d;
    }
  });
  try {
    const entry = { target: { host: '192.0.2.92', port: 161 } };
    const snap = await collector._internals.pollOnce(entry, {});
    assert.equal(seen.probes[0].probe.cpu, false, 'the probe does not read CPU');
    assert.equal(snap.data.alerts.some((a) => a.area === 'Temperature'), false);
    assert.equal(seen.events.some((e) => e.area === 'Temperature'), false);
    assert.equal(seen.samples[0].cpu, 10, 'CPU sampled from the full read');
    await collector._internals.pollOnce(entry, {});   // a 30-second tick
    assert.equal(seen.samples.length, 1, 'no CPU sample between full reads');
    assert.equal(seen.collects.length, 1, 'nothing extra read between full reads');
  } finally {
    collector.stop();
  }
});

// ---- the route ------------------------------------------------------------

test('GET and POST /api/checks, behind the request guard', async () => {
  const app = require('../web');
  require('../routes/checks')(app);
  const server = app.listen(0, '127.0.0.1');
  await new Promise((r) => server.once('listening', r));
  const base = 'http://127.0.0.1:' + server.address().port;
  const call = (p, method, body, headers) => new Promise((resolve, reject) => {
    const req = http.request(base + p, { method, headers: Object.assign({ 'Content-Type': 'application/json' }, headers), agent: false }, (res) => {
      let b = ''; res.on('data', (d) => { b += d; }); res.on('end', () => { let j = null; try { j = JSON.parse(b); } catch (e) { /* a refusal is text */ } resolve({ status: res.statusCode, body: j }); });
    });
    req.on('error', reject); req.end(body ? JSON.stringify(body) : undefined);
  });
  try {
    const got = await call('/api/checks', 'GET');
    assert.equal(got.status, 200);
    assert.equal(got.body.checks.find((c) => c.id === 'reach').fixed, true);
    const put = await call('/api/checks', 'POST', { places: { fans: 'fast' } });
    assert.equal(put.status, 200);
    assert.equal(put.body.checks.find((c) => c.id === 'fans').place, 'fast');
    assert.equal((await call('/api/checks', 'POST', { places: { reach: 'off' } })).status, 400);
    assert.equal((await call('/api/checks', 'POST', { places: { fans: 'off' } }, { Origin: 'http://evil.example' })).status, 403);
    assert.equal(checks.places().fans, 'fast', 'the refused requests changed nothing');
    const reset = await call('/api/checks', 'POST', { reset: true });
    assert.equal(reset.body.checks.find((c) => c.id === 'fans').place, 'full');
  } finally {
    server.closeAllConnections();
    await new Promise((r) => server.close(r));
  }
});
