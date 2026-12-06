'use strict';

/**
 * Live test of the syslog and trap receivers in the Go server
 * (go/internal/streams, docs/GO-PILOT.md) on the lab switch, with the Go
 * server in front as the launcher starts it.
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-receivers.js <address> [results folder]
 *
 *   1. Both receivers listen (UDP 514 and 162 on this PC).
 *   2. The switch is pointed at this app: its syslog (/api/syslog/configure,
 *      severity info) and a v2c trap recipient (snmp-config
 *      recipient-add-apply). What was already there is left as it was.
 *   3. A change the switch reports both ways: the time zone, to +01:30
 *      "TST". Its syslog message and its trap arrive, the trap names the
 *      clock as the part to re-read, the Go collector re-reads it, and both
 *      are kept under logs/ in the install folder. The live trap stream
 *      carries it too.
 *   4. The time zone is put back, and what step 2 added is taken off.
 *
 * Last line: RESTORED OK when the time zone, the syslog collectors and the
 * recipients are as they were. Nothing is saved to startup.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const http = require('http');
const path = require('path');
const { createKit } = require('./lib/switch-test-kit');
const { assertLabHost } = require('./lib/lab-guard');
const { buildPilot, installFolder, startServer, ask, waitForSnapshot } = require('./lib/go-pilot');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-receivers.js <address> [results folder]');
  process.exit(2);
}
try { assertLabHost(host); } catch (e) { console.error(e.message); process.exit(2); }

const kit = createKit({ name: 'receivers', host, community, outDir });
const { say, check } = kit;
const PORT = 4331;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function until(fn, ms) {
  const end = Date.now() + ms;
  for (;;) {
    const v = await fn();
    if (v || Date.now() > end) return v;
    await sleep(1000);
  }
}

/** The trap stream for host: every event's data, as it comes. */
function openStream(pathname) {
  const events = [];
  const req = http.get({ host: '127.0.0.1', port: PORT, path: pathname }, (res) => {
    let buf = '';
    res.setEncoding('utf8');
    res.on('data', (c) => {
      buf += c;
      let i;
      while ((i = buf.indexOf('\n\n')) >= 0) {
        const block = buf.slice(0, i);
        buf = buf.slice(i + 2);
        const data = block.split('\n').filter((l) => l.startsWith('data: ')).map((l) => l.slice(6)).join('\n');
        if (data) { try { events.push(JSON.parse(data)); } catch (e) { /* not JSON */ } }
      }
    });
  });
  req.on('error', () => {});
  return { events, close: () => req.destroy() };
}

(async () => {
  let go = null, dir = null, stream = null;
  let restored = true;
  const target = { host };
  const post = (url, body) => ask(PORT, { method: 'POST', url, body: Object.assign({ target }, body || {}) });
  const cleanups = [];
  let zone0 = null;
  try {
    const built = process.env.SBS_GO_SERVER || buildPilot();
    dir = installFolder([{ id: 'a1b2c3d4e5f60719', host, target: { host, port: 161, version: '2c', community }, interval: 3600 }]);
    const prog = require('../launcher').goProgram(dir, process.platform, process.arch);
    fs.mkdirSync(path.dirname(prog.file), { recursive: true });
    fs.copyFileSync(built, prog.file);
    fs.chmodSync(prog.file, 0o755);
    // The receivers on their own ports, as installed.
    go = await startServer(prog.command, prog.args, dir, PORT, Object.assign({}, prog.env,
      { TFTP_PORT: '', SYSLOG_PORT: '', TRAP_PORT: '', COLLECT_INITIAL_DELAY_MS: '200' }));
    await until(() => ask(PORT, { method: 'GET', url: '/api/state' }).then((r) => r.status === 200).catch(() => false), 60000);

    // ---- 1. Listening ---------------------------------------------------------
    const ss = await ask(PORT, { method: 'GET', url: '/api/syslog/status' });
    const ts = await ask(PORT, { method: 'GET', url: '/api/traps/status' });
    const sysOk = check('the Go server\'s syslog receiver listens on 514', ss.status === 200 && ss.body.listening && ss.body.port === 514, JSON.stringify(ss.body));
    const trapOk = check('its trap receiver listens on 162', ts.status === 200 && ts.body.listening && ts.body.port === 162, JSON.stringify(ts.body));
    const count = (re) => (go.output().match(re) || []).length;
    check('Node behind it started no receiver of its own', count(/Syslog receiver listening/g) === 1 && count(/Trap receiver listening/g) === 1,
      count(/Syslog receiver listening/g) + ' syslog and ' + count(/Trap receiver listening/g) + ' trap receiver(s) started');
    const listening = sysOk && trapOk;
    if (!listening) throw new Error('the receivers are not listening');
    await waitForSnapshot(PORT, host, 300000);

    // ---- 2. Point the switch at this app --------------------------------------
    const c0 = await post('/api/syslog/collectors');
    if (!check('read the syslog collectors', c0.status === 200 && Array.isArray(c0.body.collectors), JSON.stringify(c0.body).slice(0, 300))) throw new Error('no collectors');
    const me = c0.body.ourAddress;
    say('  this app: ' + me);
    if (c0.body.configured) {
      say('  the switch already sends its syslog here (' + c0.body.matching.table + ' ' + c0.body.matching.index + ', severity ' + c0.body.matching.severityName + ')');
    } else {
      const add = await post('/api/syslog/configure', { severity: 6 });
      check('pointed the switch\'s syslog at this app', add.status === 200 && add.body.index != null, JSON.stringify(add.body));
      if (add.status === 200) cleanups.push(async () => {
        const rm = await post('/api/syslog/remove', { index: add.body.index, table: add.body.table });
        if (!check('took the syslog collector off', rm.status === 200, JSON.stringify(rm.body))) restored = false;
      });
    }
    const recipients = async () => ((await post('/api/snmp-config/recipients')).body.recipients || []);
    const r0 = await recipients();
    if (r0.some((r) => r.address === me)) {
      say('  this app is already a notification recipient');
    } else {
      const add = await post('/api/snmp-config/recipient-add-apply', { cfg: { ip: me, port: 162, ntype: 'trap', version: '2c', community: 'sbstest' } });
      check('made this app a v2c trap recipient', add.status === 200, JSON.stringify(add.body).slice(0, 300));
      const row = (await recipients()).find((r) => r.address === me);
      if (row) cleanups.push(async () => {
        const del = await post('/api/snmp-config/recipient-delete-apply', { key: row.key });
        if (!check('took the recipient off', del.status === 200 && !(await recipients()).some((r) => r.address === me), JSON.stringify(del.body).slice(0, 300))) restored = false;
      });
    }

    // ---- 3. A change the switch reports ----------------------------------------
    stream = openStream('/api/traps/stream?host=' + encodeURIComponent(host));
    const zone = () => post('/api/system/status').then((r) => (r.status === 200 && r.body.time ? r.body.time : null));
    zone0 = await zone();
    if (!check('read the time zone', !!zone0)) throw new Error('no time zone');
    const syslogBefore = (await post('/api/syslog/messages', { host })).body.total || 0;
    const trapsBefore = (await post('/api/traps/messages', { host })).body.total || 0;
    const w = await post('/api/system/timezone', { offset: '+01:30', code: 'TST' });
    check('set the time zone to +01:30 TST', w.status === 200, JSON.stringify(w.body));

    const sys = await until(async () => {
      const m = await post('/api/syslog/messages', { host, search: 'TZONE' });
      return m.body.total > syslogBefore && m.body.matched > 0 ? m.body.messages[0] : null;
    }, 60000);
    check('its syslog message arrived', !!sys, sys ? (sys.mnemonic + ': ' + sys.message).slice(0, 160) : 'nothing in 60 s');
    const trap = await until(async () => {
      const m = await post('/api/traps/messages', { host });
      return m.body.total > trapsBefore ? m.body.messages.find((x) => x.refresh && x.refresh.what === 'clock') || null : null;
    }, 60000);
    check('its trap arrived and names the clock', !!trap, trap ? trap.name + ' (' + trap.oid + ')' : 'no clock trap in 60 s');
    check('the live trap stream carried it', stream.events.some((e) => e.refresh && e.refresh.what === 'clock'), stream.events.length + ' event(s)');
    const reread = await until(() => /Trap re-reads part of the switch: [^\n]*clock/.test(go.output()), 10000);
    check('the Go collector re-read the clock', reread, (go.output().match(/Trap re-reads part[^\n]*/) || ['not logged'])[0]);
    const kept = (k) => { try { return fs.readFileSync(path.join(dir, 'logs', k, host + '.log'), 'utf8'); } catch (e) { return ''; } };
    check('both were kept under logs/', /TZONE/.test(kept('syslog')) && /"what":"clock"/.test(kept('traps')),
      'syslog ' + kept('syslog').length + ' bytes, traps ' + kept('traps').length + ' bytes');
  } catch (e) {
    check('the test ran to the end', false, e.message);
    if (go) say(go.output().split('\n').slice(-30).join('\n'));
  } finally {
    if (stream) stream.close();
    if (go) {
      // ---- 4. Put back ---------------------------------------------------------
      if (zone0) {
        const back = await post('/api/system/timezone', { offset: /^[+-]/.test(zone0.zoneOffset) ? zone0.zoneOffset : '+' + zone0.zoneOffset, code: zone0.zoneCode || '' });
        const z2 = await post('/api/system/status').then((r) => (r.body && r.body.time) || null);
        const same = back.status === 200 && z2 && String(z2.zoneOffset).replace(/^\+/, '') === String(zone0.zoneOffset).replace(/^\+/, '') && (z2.zoneCode || '') === (zone0.zoneCode || '');
        if (!check('put the time zone back', same, z2 ? 'reads ' + z2.zoneOffset + ' ' + (z2.zoneCode || '') : 'no read')) restored = false;
      }
      for (const fn of cleanups.reverse()) {
        try { await fn(); } catch (e) { restored = false; check('put back', false, e.message); }
      }
      await go.stop();
    }
    if (dir) { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ } }
  }
  kit.finish(null, { closing: restored ? 'RESTORED OK' : 'NOT RESTORED',
    note: 'The switch was pointed at this app and back; the time zone was set to +01:30 TST and put back; nothing was saved to startup.' });
})();
