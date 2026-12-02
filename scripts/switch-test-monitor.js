'use strict';

/**
 * Supervised write test for loopback detection and jumbo frames
 * (switch-ports.js, routes/port-features.js) and RMON and sFlow
 * (switch-monitor.js, routes/traffic-monitor.js) on a test switch. Every
 * change is put back; nothing is saved to startup and nothing restarts.
 *
 *   SBS_COMM=<community> node scripts/switch-test-monitor.js <address> [results folder]
 *
 *   1. Loopback detection: the interval, gi1/0/4 on and off, and the
 *      switch-wide switch on for about six seconds (only when no other port
 *      has detection on, so only the empty test port is watched).
 *   2. Jumbo frames for the next restart, on and back off.
 *   3. RMON: an alarm on gi1/0/4's receive errors (it only logs), removed
 *      with its event; port history on gi1/0/4, its samples read, removed.
 *      Port history made over SNMP was listed in running without its
 *      number in the probe of 2 Dec 2026, so each way of making it is
 *      checked against the running configuration.
 *   4. sFlow: a collector on the TEST-NET address 192.0.2.60 (goes
 *      nowhere), gi1/0/4 sampled to it, stopped, and the collector removed,
 *      with which way of freeing it the switch took.
 *
 * Anything a step leaves behind is removed by CLI (lines merged into the
 * running configuration over TFTP) before the end. The app's own routes run
 * on 127.0.0.1, so this tests what the panels send. No community is written
 * to the results. Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const http = require('http');
const crypto = require('crypto');
const snmp = require('net-snmp');
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-monitor.js <address> [results folder]');
  process.exit(2);
}
const P = 4;   // gi1/0/4
const kit = createKit({ name: 'monitor', host, community, outDir });
const { say, check, wait, post, num } = kit;

const V = '1.3.6.1.4.1.9.6.1.101';
const LBD = V + '.127';
const JUMBO = V + '.91';
const RMON = '1.3.6.1.2.1.16';
const HC = RMON + '.2.1.1', AL = RMON + '.3.1.1', EV = RMON + '.9.1.1';
const SF = '1.3.6.1.4.1.14706.1.1';
const RCVR = SF + '.4.1';
const KEY = '11.1.3.6.1.2.1.2.2.1.1.' + P + '.1';

const core = require('../snmp-core');
const configFetch = require('../config-fetch');
const tftp = require('../tftp');
const running = async () => {
  // A copy that stalls (the TFTP port taken, say) keeps the switch busy for a
  // while, and it answers ResourceUnavailable to writes until it gives up, so
  // wait between tries and never go on with a running read that failed.
  let last;
  for (let i = 0; i < 4; i++) {
    try { return (await configFetch.fetchConfig(() => core.buildSnmpSession(kit.target), { host, kind: 'running', timeoutMs: 30000 })).text.replace(/\r\n?/g, '\n'); }
    catch (e) { last = e; say('  reading running stalled (' + e.message + '); again in 15 s'); await wait(15000); }
  }
  throw new Error('could not read the running configuration: ' + (last && last.message));
};

/** The TFTP port must be free before anything is written, or no check of running can be made. */
const tftpPortFree = () => new Promise((resolve) => {
  const sock = require('dgram').createSocket('udp4');
  sock.once('error', (e) => resolve(e.code === 'EADDRINUSE' ? false : true));
  sock.bind(69, () => sock.close(() => resolve(true)));
});
const AREA = /loopback-detection|jumbo|^\s*rmon\b|sflow/;
const areaLines = (text) => {
  const out = [];
  let block = null;
  for (const l of text.split('\n')) {
    if (/^\S/.test(l)) block = l.trim();
    if (AREA.test(l)) out.push((/^\s/.test(l) && block ? block + ' > ' : '') + l.trim());
  }
  return out;
};

/** Merge configuration lines into running over TFTP (the clean-up path only). */
async function merge(text) {
  const RS = 4;
  await tftp.start();
  const localIp = await configFetch.localAddressFor(host);
  const fileName = 'sbst-' + Date.now().toString(36) + '-' + crypto.randomBytes(6).toString('hex') + '.cfg';
  tftp.offer(fileName, Buffer.from(text.replace(/\n/g, '\r\n') + '\r\n', 'utf8'), 120000);
  const C = configFetch.COPY_COL;
  const COPY = V + '.87.2.1';
  const index = Math.floor(Math.random() * 900) + 100;
  const at = (c) => COPY + '.' + c + '.' + index;
  const OT = snmp.ObjectType;
  const s = core.buildSnmpSession(kit.target);
  try {
    await new Promise((resolve) => s.set([
      { oid: at(C.sourceLocation), type: OT.Integer, value: 3 }, { oid: at(C.sourceIp), type: OT.IpAddress, value: localIp },
      { oid: at(C.sourceFileName), type: OT.OctetString, value: fileName }, { oid: at(C.sourceFileType), type: OT.Integer, value: 1 },
      { oid: at(C.destLocation), type: OT.Integer, value: 1 }, { oid: at(C.destUnit), type: OT.Integer, value: 1 },
      { oid: at(C.destFileType), type: OT.Integer, value: 2 }, { oid: at(C.rowStatus), type: OT.Integer, value: RS }], () => resolve()));
    await configFetch.awaitCopyCompletion({ session: s, index, donePredicate: () => tftp.wasServed(fileName), ceilingMs: 30000, pollMs: 500 });
    await wait(3000);
    await new Promise((resolve) => s.set([{ oid: at(C.rowStatus), type: OT.Integer, value: 6 }], () => resolve()));
    say('  clean-up by CLI: file ' + (tftp.wasServed(fileName) ? 'read' : 'NOT read') + ': ' + JSON.stringify(text));
  } finally { tftp.withdraw(fileName); try { s.close(); } catch (e) { /* closed */ } }
}

async function main() {
  const up = await new Promise((r) => {
    const req = http.get({ host: '127.0.0.1', port: 3000, path: '/', timeout: 1500 }, (res) => { res.resume(); r(true); });
    req.on('error', () => r(false));
    req.on('timeout', () => { req.destroy(); r(false); });
  });
  if (up && !process.env.SBS_SERVICE_RUNNING_OK) {
    console.error('The SBS Management Tool is running on this PC (port 3000). Stop it first (it holds the TFTP port), then run this again.');
    process.exit(3);
  }
  const server = await kit.startApp((app) => { require('../routes/port-features')(app); require('../routes/traffic-monitor')(app); });
  const spec = {
    objects: [LBD + '.1.0', LBD + '.2.0', LBD + '.3.0', LBD + '.4.1.1.' + P, JUMBO + '.2.0',
      SF + '.5.1.3.' + KEY, SF + '.5.1.4.' + KEY, SF + '.5.1.5.' + KEY, SF + '.6.1.3.' + KEY, SF + '.6.1.4.' + KEY],
    tables: [HC, AL, EV, RCVR]
  };
  if (!(await tftpPortFree())) {
    console.error('Another program on this PC holds UDP port 69 (TFTP). Close it, then run this again. Nothing was changed.');
    return kit.finish(server);
  }
  const before = await kit.snapshot(spec);
  let run0;
  try { run0 = await running(); } catch (e) {
    console.error('Stopped before any change: ' + e.message + '. Nothing was changed.');
    return kit.finish(server);
  }
  const area0 = areaLines(run0);
  say('running, these areas: ' + JSON.stringify(area0));

  const ports0 = await post('/api/ports/status');
  if (!check('read the port features', ports0.httpOk && ports0.loopback && ports0.jumbo, ports0.error || '')) return kit.finish(server);
  say('  loopback ' + JSON.stringify(Object.assign({}, ports0.loopback, { ports: (ports0.loopback.ports || []).filter((x) => x.on).map((x) => x.ifIndex) })) + '; jumbo ' + JSON.stringify(ports0.jumbo));
  const mon0 = await post('/api/monitor/status');
  if (!check('read RMON and sFlow', mon0.httpOk && mon0.rmon && mon0.sflow, mon0.error || '')) return kit.finish(server);
  say('  rmon: ' + mon0.rmon.alarms.length + ' alarm(s), ' + mon0.rmon.events.length + ' event(s), ' + mon0.rmon.history.length + ' history row(s); sflow: ' +
    mon0.sflow.receivers.filter((r) => r.owner).length + ' collector(s) in use of ' + mon0.sflow.receivers.length);

  // ---- 1. loopback detection --------------------------------------------------
  await kit.section('loopback detection', async () => {
    const lb = ports0.loopback;
    const want = lb.intervalSec === 45 ? 50 : 45;
    const r1 = await post('/api/ports/loopback', { intervalSec: want });
    check('interval set to ' + want + ' s', r1.httpOk && r1.intervalSec === want, r1.error || '');
    check('running shows the interval', areaLines(await running()).includes('loopback-detection interval ' + want));
    const r2 = await post('/api/ports/loopback', { intervalSec: lb.intervalSec });
    check('interval put back', r2.httpOk && r2.intervalSec === lb.intervalSec, r2.error || '');
    const p0 = (lb.ports.find((x) => x.ifIndex === P) || {}).on;
    const r3 = await post('/api/ports/loopback/port', { ifIndex: P, on: !p0 });
    const s3 = await post('/api/ports/status');
    check('gi1/0/' + P + ' ' + (p0 ? 'off' : 'on'), r3.httpOk && (s3.loopback.ports.find((x) => x.ifIndex === P) || {}).on === !p0, r3.error || '');
    const others = lb.ports.filter((x) => x.on && x.ifIndex !== P);
    if (lb.enabled === false && !others.length) {
      if (!p0) await post('/api/ports/loopback/port', { ifIndex: P, on: true });
      const r4 = await post('/api/ports/loopback', { on: true });
      await wait(6000);
      const s4 = await post('/api/ports/status');
      check('switch-wide on (only gi1/0/' + P + ' watched)', r4.httpOk && s4.loopback.enabled === true, r4.error || ('gi1/0/' + P + ' ' + ((s4.loopback.ports.find((x) => x.ifIndex === P) || {}).state)));
      const r5 = await post('/api/ports/loopback', { on: false });
      check('switch-wide back off', r5.httpOk && r5.on === false, r5.error || '');
    } else say('  switch-wide test skipped: ' + (lb.enabled ? 'detection is already on' : others.length + ' other port(s) have detection on'));
    const r6 = await post('/api/ports/loopback/port', { ifIndex: P, on: !!p0 });
    check('gi1/0/' + P + ' put back', r6.httpOk, r6.error || '');
  });

  // ---- 2. jumbo frames ------------------------------------------------------------
  await kit.section('jumbo frames', async () => {
    const j = ports0.jumbo;
    const r1 = await post('/api/ports/jumbo', { on: !j.afterRestart });
    check('after restart ' + (j.afterRestart ? 'off' : 'on'), r1.httpOk && r1.afterRestart === !j.afterRestart && r1.now === j.now, r1.error || JSON.stringify(r1));
    const lines = areaLines(await running());
    check('running follows it at once', lines.includes('port jumbo-frame') === !j.afterRestart, JSON.stringify(lines.filter((l) => /jumbo/.test(l))));
    const r2 = await post('/api/ports/jumbo', { on: !!j.afterRestart });
    check('put back', r2.httpOk && r2.afterRestart === !!j.afterRestart && !r2.restartNeeded === (j.afterRestart === j.now), r2.error || '');
  });

  // ---- 3. RMON ----------------------------------------------------------------------
  await kit.section('RMON alarm', async () => {
    const r1 = await post('/api/monitor/alarm/add', { variable: 'ifInErrors.' + P, intervalSec: 60, sampleType: 'delta', rising: 1000, falling: 10, action: 'log', description: 'sbst receive errors' });
    if (!check('alarm added', r1.httpOk && r1.index, r1.error || JSON.stringify(r1.via))) return;
    say('  via ' + JSON.stringify(r1.via));
    const s1 = await post('/api/monitor/status');
    const a = s1.rmon.alarms.find((x) => x.index === r1.index);
    const e = s1.rmon.events.find((x) => x.index === r1.index);
    check('alarm and event read back', a && a.status === 'valid' && a.variableName === 'ifInErrors' && a.risingEvent === r1.index && e && e.type === 'log' && e.description === 'sbst receive errors',
      JSON.stringify({ a, e }));
    const lines = areaLines(await running());
    say('  running: ' + JSON.stringify(lines.filter((l) => /rmon/.test(l))));
    check('running lists the alarm and its event by number', lines.some((l) => l.startsWith('rmon alarm ' + r1.index + ' ')) && lines.some((l) => l.startsWith('rmon event ' + r1.index + ' ')));
    const r2 = await post('/api/monitor/alarm/remove', { index: r1.index });
    const s2 = await post('/api/monitor/status');
    check('alarm and its event removed', r2.httpOk && !s2.rmon.alarms.some((x) => x.index === r1.index) && !s2.rmon.events.some((x) => x.index === r1.index), r2.error || '');
  });
  await kit.section('RMON port history', async () => {
    const r1 = await post('/api/monitor/history/add', { ifIndex: P, intervalSec: 30, buckets: 5 });
    if (!check('history added', r1.httpOk && r1.index, r1.error || '')) return;
    say('  index ' + r1.index + ' via ' + r1.via);
    const lines = areaLines(await running()).filter((l) => /rmon collection/.test(l));
    say('  running: ' + JSON.stringify(lines));
    // The switch lists a history row made over SNMP under its interface
    // without its number (SWITCH-NOTES, RMON); the row is found by its owner.
    check('running lists the history under gi1/0/' + P, lines.some((l) => l.startsWith('interface GigabitEthernet1/0/' + P + ' > rmon collection stats') && l.includes('owner sbs-management-tool')), JSON.stringify(lines));
    say('  waiting 35 s for a sample');
    await wait(35000);
    const smp = await post('/api/monitor/history/samples', { index: r1.index });
    check('its samples read', smp.httpOk && Array.isArray(smp.samples), smp.error || (smp.samples.length + ' sample(s); newest ' + JSON.stringify(smp.samples[0] || null)));
    const r2 = await post('/api/monitor/history/remove', { index: r1.index });
    const s2 = await post('/api/monitor/status');
    check('history removed', r2.httpOk && !s2.rmon.history.some((x) => x.index === r1.index), r2.error || '');
  });

  // ---- 4. sFlow ------------------------------------------------------------------------
  await kit.section('sFlow', async () => {
    const free = mon0.sflow.receivers.filter((r) => !r.owner);
    if (!check('a free collector row', free.length > 0)) return;
    const idx = free[free.length - 1].index;
    const r1 = await post('/api/monitor/sflow/receiver', { index: idx, address: '192.0.2.60', port: 6343, maxDatagram: 1400 });
    check('collector ' + idx + ' set', r1.httpOk && r1.address === '192.0.2.60', r1.error || ('via ' + r1.via + (r1.refused && r1.refused.length ? '; refused first: ' + r1.refused.join('; ') : '')));
    const r2 = await post('/api/monitor/sflow/port', { ifIndexes: [P], receiver: idx, rate: 4096, intervalSec: 30 });
    const s2 = await post('/api/monitor/status');
    const fsx = s2.sflow.samplers.find((x) => x.ifIndex === P), cpx = s2.sflow.pollers.find((x) => x.ifIndex === P);
    check('gi1/0/' + P + ' samples to it', r2.httpOk && fsx && fsx.receiver === idx && fsx.rate === 4096 && cpx && cpx.receiver === idx && cpx.intervalSec === 30, r2.error || JSON.stringify({ fsx, cpx }));
    const lines = areaLines(await running());
    say('  running: ' + JSON.stringify(lines.filter((l) => /sflow/.test(l))));
    check('running lists the collector and the sampling', lines.some((l) => l.startsWith('sflow receiver ' + idx + ' 192.0.2.60')) && lines.filter((l) => /sflow (flow|counters)-sampling/.test(l)).length === 2);
    const r3 = await post('/api/monitor/sflow/port/stop', { ifIndex: P });
    check('sampling stopped', r3.httpOk, r3.error || '');
    const r4 = await post('/api/monitor/sflow/receiver/remove', { index: idx });
    check('collector removed over SNMP', r4.httpOk, r4.error || ('via ' + r4.via + (r4.refused && r4.refused.length ? '; refused first: ' + r4.refused.join('; ') : '')));
    const after = areaLines(await running()).filter((l) => /sflow/.test(l));
    check('running no longer lists them', !after.some((l) => /192\.0\.2\.60|sampling/.test(l)), JSON.stringify(after));
  });

  // ---- put back -----------------------------------------------------------------------
  say('---- put back');
  let area1 = areaLines(await running());
  const extra = area1.filter((l) => area0.indexOf(l) < 0);
  if (extra.length) {
    say('  left over: ' + JSON.stringify(extra));
    const cli = [];
    for (const l of extra) {
      let m;
      if ((m = /^rmon alarm (\d+)/.exec(l))) cli.push('no rmon alarm ' + m[1]);
      else if ((m = /^rmon event (\d+)/.exec(l))) cli.push('no rmon event ' + m[1]);
      else if ((m = /^sflow receiver (\d+)/.exec(l))) cli.push('no sflow receiver ' + m[1]);
      else if (/> sflow flow-sampling/.test(l)) cli.push('interface gi1/0/' + P + '\nno sflow flow-sampling\nexit');
      else if (/> sflow counters-sampling/.test(l)) cli.push('interface gi1/0/' + P + '\nno sflow counters-sampling\nexit');
      else if ((m = /> rmon collection stats (\d+)/.exec(l))) cli.push('interface gi1/0/' + P + '\nno rmon collection stats ' + m[1] + '\nexit');
    }
    // Alarms before the events they point at; sampling before its collector.
    cli.sort((a, b) => (/alarm|sampling/.test(b) ? 1 : 0) - (/alarm|sampling/.test(a) ? 1 : 0));
    if (cli.length) { await merge(cli.join('\n')); area1 = areaLines(await running()); }
  }
  const after = await kit.snapshot(spec);
  const diffs = kit.differences(before, after);
  // RMON rows and collectors go by CLI above; single settings are set back exactly.
  const putBack = diffs.map((d) => d.split(':')[0]).filter((oid) => before[oid] && !oid.startsWith(RMON + '.') && !oid.startsWith(RCVR + '.'));
  if (putBack.length) {
    const refused = await kit.putBack(before, putBack);
    if (refused.length) say('  put-back refused: ' + refused.join('; '));
  }
  // Values that move by themselves: an alarm's last sample, an event's last
  // time sent, a collector's remaining time.
  const moving = [AL + '.5.', EV + '.5.', RCVR + '.3.'];
  const final = kit.differences(before, await kit.snapshot(spec)).filter((d) => !moving.some((m) => d.startsWith(m)));
  // The single values were set back after area1 was read, so read running again.
  if (putBack.length) area1 = areaLines(await running());
  const areaSame = JSON.stringify(area1) === JSON.stringify(area0);
  check('every value read as it did before', !final.length, final.join(' | '));
  check('the running configuration of these areas is as before', areaSame, JSON.stringify(area1));
  say(!final.length && areaSame ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error(e); process.exit(1); });
