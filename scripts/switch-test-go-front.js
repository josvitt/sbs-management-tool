'use strict';

/**
 * Live test of "Go in front, Node behind" (docs/GO-PILOT.md) on the lab
 * switch: the Go server started as the launcher starts it, with the switch
 * saved in its install folder, and node-server.js behind it.
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-go-front.js <address> [results folder]
 *
 *   1. The Go server starts Node behind itself; Go answers its own routes,
 *      Node the page and the rest, and the routes between them refuse a
 *      caller without the token.
 *   2. The Go collector reads the switch, and its first full read pulls the
 *      running config through the Go server's TFTP receiver into the config history.
 *   3. A write the Go server makes itself (the time zone, to +01:30 "TST")
 *      holds its collector, which reads it back onto its snapshot; then it
 *      is put back.
 *   4. Closing the Go server's stdin stops both servers.
 *
 * TFTP needs UDP port 69 free on this PC. The Go server is built with
 * `go build` unless SBS_GO_SERVER names a built one. Last line: RESTORED OK
 * when the time zone was put back.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const { createKit } = require('./lib/switch-test-kit');
const { assertLabHost } = require('./lib/lab-guard');
const { buildPilot, installFolder, startServer, ask, waitForSnapshot } = require('./lib/go-pilot');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-go-front.js <address> [results folder]');
  process.exit(2);
}
try { assertLabHost(host); } catch (e) { console.error(e.message); process.exit(2); }

const kit = createKit({ name: 'go-front', host, community, outDir });
const { say, check } = kit;
const PORT = 4330;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/** Wait until fn() resolves truthy, or ms pass; returns its last value. */
async function until(fn, ms) {
  const end = Date.now() + ms;
  for (;;) {
    const v = await fn();
    if (v || Date.now() > end) return v;
    await sleep(1000);
  }
}

function filesUnder(dir) {
  try {
    return fs.readdirSync(dir, { withFileTypes: true }).reduce((n, e) => n + (e.isDirectory() ? filesUnder(path.join(dir, e.name)) : 1), 0);
  } catch (e) { return 0; }
}

(async () => {
  let go = null, dir = null, closing = 'NOT RESTORED', zone0 = null;
  const zone = () => ask(PORT, { method: 'POST', url: '/api/system/status', body: { target: { host } } })
    .then((r) => (r.status === 200 && r.body.time ? r.body.time : null));
  try {
    const built = process.env.SBS_GO_SERVER || buildPilot();
    dir = installFolder([{ id: 'a1b2c3d4e5f60718', host, target: { host, port: 161, version: '2c', community }, interval: 3600 }]);
    // Where the release puts it, so the launcher picks it (launcher.js program).
    const prog = require('../launcher').goProgram(dir, process.platform, process.arch);
    fs.mkdirSync(path.dirname(prog.file), { recursive: true });
    fs.copyFileSync(built, prog.file);
    fs.chmodSync(prog.file, 0o755);
    const picked = require('../launcher').program(dir, {});
    check('the launcher picks the Go server in a release that has one', picked.file === prog.file, picked.name);

    // ---- 1. Go in front ------------------------------------------------------
    // TFTP on its own port 69 (TFTP_PORT empty), as installed.
    go = await startServer(prog.command, prog.args, dir, PORT,
      Object.assign({}, prog.env, { TFTP_PORT: '', COLLECT_INITIAL_DELAY_MS: '200' }));
    const nodeUp = await until(() => ask(PORT, { method: 'GET', url: '/api/state' }).then((r) => r.status === 200).catch(() => false), 60000);
    check('the Go server started Node behind itself', nodeUp && /Node server started behind the Go server/.test(go.output()));
    const page = await ask(PORT, { method: 'GET', url: '/' });
    check('the page comes from Node through Go', page.status === 200 && /<html/i.test(String(page.body)), 'status ' + page.status);
    const internal = await ask(PORT, { method: 'POST', url: '/internal/collector/reload', body: {} });
    check('the routes between the servers refuse a caller without the token', internal.status === 404, 'status ' + internal.status);

    // ---- 2. The Go collector, and the config pull through Node -----------------
    const t0 = Date.now();
    const snap = await waitForSnapshot(PORT, host, 300000);
    check('the Go collector read the switch', !!(snap && snap.data && snap.data.collectedAt), Math.round((Date.now() - t0) / 1000) + ' s');
    const pulled = await until(() => filesUnder(path.join(dir, 'config-history')) > 0, 180000);
    check('its first full read pulled the running config through the Go server\'s TFTP receiver', pulled,
      pulled ? 'a version is in the config history' : 'no version stored; ' + (go.output().match(/Config pull[^\n]*/) || ['no log line'])[0]);

    // ---- 3. A write through Go, read back by its collector ---------------------
    zone0 = await zone();
    if (!check('read the time zone', !!zone0)) throw new Error('no time zone');
    say('  zone ' + zone0.zoneOffset + ' ' + (zone0.zoneCode || ''));
    const w = await ask(PORT, { method: 'POST', url: '/api/system/timezone', body: { target: { host }, offset: '+01:30', code: 'TST' } });
    check('the Go server wrote the time zone itself', w.status === 200 && /\[system\] Time zone set: /.test(go.output()),
      w.status === 200 ? (go.output().match(/\[system\] Time zone set[^\n]*/) || ['not in the Go server\'s log'])[0] : JSON.stringify(w.body).slice(0, 200));
    const readBack = await until(async () => {
      const s = await ask(PORT, { method: 'GET', url: '/api/collector/snapshot?host=' + encodeURIComponent(host) });
      return /Read back after a write: host/.test(go.output()) && s.status === 200 && /"TST"/.test(JSON.stringify((s.body.data || {}).system || {}));
    }, 90000);
    check('the Go collector read the write back onto its snapshot', readBack,
      (go.output().match(/Read back after a write[^\n]*/) || ['no read-back logged'])[0]);
    const back = await ask(PORT, { method: 'POST', url: '/api/system/timezone', body: { target: { host },
      offset: /^[+-]/.test(zone0.zoneOffset) ? zone0.zoneOffset : '+' + zone0.zoneOffset, code: zone0.zoneCode || '' } });
    const z2 = await zone();
    const same = back.status === 200 && z2 && String(z2.zoneOffset).replace(/^\+/, '') === String(zone0.zoneOffset).replace(/^\+/, '') &&
      (z2.zoneCode || '') === (zone0.zoneCode || '');
    check('put the time zone back', same, z2 ? 'reads ' + z2.zoneOffset + ' ' + (z2.zoneCode || '') : 'no read');
    if (same) closing = 'RESTORED OK';

    // ---- 4. Stopping -----------------------------------------------------------
    const proc = go.proc;
    await go.stop();
    go = null;
    const gone = await until(() => ask(PORT, { method: 'GET', url: '/api/mib/stats', timeoutMs: 2000 }).then(() => false).catch(() => true), 15000);
    check('closing the Go server\'s stdin stops both servers', proc.exitCode === 0 && gone, 'exit ' + proc.exitCode);
  } catch (e) {
    check('the test ran to the end', false, e.message);
    if (go) say(go.output().split('\n').slice(-30).join('\n'));
  } finally {
    if (go) await go.stop();
    if (dir) { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ } }
  }
  kit.finish(null, { closing, note: 'The time zone was set to +01:30 TST and put back; nothing was saved to startup.' });
})();
