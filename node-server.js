/**
 * SBS Management Tool - backend
 *
 * A browser can't open a raw SSH/TCP socket, so this small local server
 * does the actual SSH connection (via ssh2) and streams the terminal
 * session to the browser over a WebSocket. It also proxies SNMP
 * requests (via net-snmp), since browsers can't send raw UDP either.
 * The HTML page in /public is the entire user-facing frontend, and
 * supports multiple concurrent sessions as browser tabs -- SSH tabs
 * each get their own WebSocket here (independent SSH client, stream,
 * and state per connection); SNMP "tabs" are stateless request/response
 * calls to the REST endpoint below, so no per-tab backend state is
 * needed for those at all.
 *
 * All errors -- backend and frontend -- are logged with timestamps to
 * both the console and logs/app.log. See logger.js. This is metadata
 * only (host, username, error text) for troubleshooting the tool
 * itself -- never the actual content of an SSH session or SNMP query.
 *
 * Session output is NEVER written to disk automatically. The only way
 * to save it is the "Save Output" button in the browser, which
 * downloads what's currently on screen on demand -- there is no
 * separate always-on recording path to keep in sync with it.
 *
 * Run with:  start.bat  (Windows)  or  npm install && npm start
 * Then open: http://localhost:3000
 *
 * It is not started directly: server.js (the launcher, launcher.js) runs the
 * self-update's start-up step and then starts this file as a child process,
 * the way it will start the Go server (docs/UPDATE-PROTOCOL.md section 6).
 */

// The launcher (server.js) has already finished or undone any self-update
// (update-boot.js) and started this file as its own process; see launcher.js.
// The test servers (test/e2e/support/serve.js) load it in their own process.

const http = require('http');
const { WebSocketServer } = require('ws');
const log = require('./logger');
const configFetch = require('./config-fetch');
const syslog = require('./syslog');
const vault = require('./vault');
const history = require('./history');
const events = require('./events');
const configHistory = require('./config-history');
const collector = require('./collector');
const guard = require('./request-guard');
const { buildSnmpSession, onSwitchWrite, requestsSent } = require('./snmp-core');
const { SETTINGS_TABLES, buildAlerts } = require('./health');
const checks = require('./checks');
const { collectModulesFor, readBack, scalarsFromModules } = require('./module-collection');
const { probeSwitch, collectHealthFor, readPortRows } = require('./collection');

// Catch anything that would otherwise silently kill the process.
process.on('uncaughtException', (err) => {
  log.error('process', 'Uncaught exception', { message: err.message, stack: err.stack });
});
process.on('unhandledRejection', (reason) => {
  log.error('process', 'Unhandled promise rejection', {
    message: reason && reason.message ? reason.message : String(reason)
  });
});


const app = require('./web');

// Exit code 75 asks whatever started the app to start it again (update-boot.js).
const RESTART = 75;
// Started by the launcher (server.js): it stops this server by closing the
// server's stdin, and when the launcher itself is killed the pipe closes too,
// so the server never outlives it holding the port.
const launched = process.env.SBS_LAUNCHED === '1';
if (launched) {
  // A pipe closed by the launcher ends; on Windows, one whose launcher was
  // killed may report an error or just close instead.
  process.stdin.on('end', () => shutdown('launcher stopped'));
  process.stdin.on('error', () => shutdown('launcher gone'));
  process.stdin.on('close', () => shutdown('launcher gone'));
  process.stdin.resume();
}

const updater = require('./updater').create({ log, restart: () => shutdown('update', RESTART),
  // Under the launcher, the launcher marks an updated version good (launcher.js).
  confirmHere: !launched });
const server = http.createServer(app);
const wss = new WebSocketServer({ server, verifyClient: guard.verifyClient(log) });
// Behind the Go server (docs/GO-PILOT.md "Go in front"), the Go collector
// pulls the running config through this server's TFTP receiver. Only the Go
// server has the token, made when it started this one.
const INTERNAL_TOKEN = process.env.SBS_INTERNAL_TOKEN || '';
if (process.env.SBS_COLLECTOR_URL && INTERNAL_TOKEN) {
  const crypto = require('crypto');
  const tokenOk = (v) => {
    const a = Buffer.from(String(v || '')), b = Buffer.from(INTERNAL_TOKEN);
    return a.length === b.length && crypto.timingSafeEqual(a, b);
  };
  app.post('/internal/config/fetch', async (req, res) => {
    if (!tokenOk(req.get('X-SBS-Internal'))) return res.status(404).json({ error: 'Not found.' });
    const target = req.body && req.body.target;
    if (!target || !target.host) return res.status(400).json({ error: 'target.host is required.' });
    try {
      const r = await configFetch.fetchConfig(() => buildSnmpSession(target), {
        host: target.host, kind: 'running',
        tftpPort: Number(process.env.TFTP_PORT) || undefined
      });
      const text = r && r.text;
      if (text == null) return res.json({ text: null });
      // Every pull is offered to the config history, as collector.js does.
      let stored = null;
      try { stored = configHistory.record(target.host, text); }
      catch (e) { log.warn('collector', 'Could not store the config version', { host: target.host, message: e.message }); }
      res.json({ text: String(text), version: stored ? stored.id : null });
    } catch (e) {
      res.status(502).json({ error: e.message });
    }
  });
}
// Every route, in one list (routes/index.js; the API contract test reads it too).
require('./routes')(app, { updater, wss });

const PORT = process.env.PORT || 3000;
// Start the syslog receiver alongside the web server. A failure to bind
// is logged and surfaced in the UI rather than being fatal: everything
// else in the app still works without it.
syslog.start(Number(process.env.SYSLOG_PORT) || undefined).then((r) => {
  if (!r.listening) {
    log.warn('syslog', 'Syslog receiver did not start', { port: r.port, error: r.error });
  }
});

// A build marker so the running build can be confirmed (the last captures were
// taken against a stale process/cache). Bumped when polling behaviour changes.
const BUILD_MARKER = 'sbs-22 (Writes read back; side menu says Saved at once; browser tests)';

// The collector runs collection THROUGH collectHealthFor (the one path) for
// every saved switch, on a wall-clock cadence, whether or not a browser is
// open. SNMP/vault/TFTP wiring is injected so collector.js stays free of it.
function startCollector() {
  collector.start({
    probe: (target, plan) => probeSwitch(target, plan),
    // Which Health checks run every 30 seconds and which with the full read
    // (checks.json), and the judge for the 30-second ones.
    checks, buildAlerts,
    collect: (target, opts) => collectHealthFor(target, opts),
    // Requests sent to a switch so far, for each full read's cost ("Full read done").
    requestsSent: (host, port) => requestsSent(host, port),
    // One port's interface row, after a link trap that names the port.
    readPorts: (target, ifIndexes) => readPortRows(target, ifIndexes),
    loadSwitches: () => {
      const st = vault.load();
      return (st && !st.unreadable && Array.isArray(st.switches)) ? st.switches : [];
    },
    // Gated config content-diff: pull the running-config over the built-in
    // TFTP path (same mechanism as /api/config/fetch) and return its text.
    fetchConfig: async (target) => {
      const r = await configFetch.fetchConfig(() => buildSnmpSession(target), {
        host: target.host, kind: 'running',
        tftpPort: Number(process.env.TFTP_PORT) || undefined
      });
      return r && r.text;
    },
    // Tables the collector carries between full reads (health.js `settings`).
    settingsTables: SETTINGS_TABLES,
    // The server-side panels (module-collection.js): the capture list and
    // the switch's own log are read with every full collection; SNMP configuration, Flash files and Reboot
    // and firmware follow the settings rule (after a change, a reboot, a
    // Refresh, or hourly).
    modules: { everyCycle: ['captures', 'logs', 'watch'], onSettings: ['snmpConfig', 'flash', 'maint', 'system', 'ports', 'stp', 'security', 'ipv6', 'qos', 'dhcp', 'monitor', 'access', 'phonepower', 'neighbours'] },
    collectModules: (target, keys, raw) => collectModulesFor(target, keys, raw),
    // After a write: one GET of what was written, and the modules worked
    // out again from it (module-collection.js readBack).
    readBack: (target, written, raw) => readBack(target, written, raw),
    // A module re-read on its own (a trap, refreshModules) carries health
    // scalars it also read, so the Overview follows it.
    scalarsFromModules: (got) => scalarsFromModules(got),
    history, events, log, configHistory
  });
  // Any successful SNMP write from the app is read back at once, just the
  // values written, and marks that switch's settings for a fresh read on its
  // next full collection.
  onSwitchWrite((host, varbinds) => collector.afterWrite(host, varbinds));
}

// Only this PC can open the dashboard: the web server listens on the
// loopback address unless SBS_BIND says otherwise (SBS_BIND=0.0.0.0 opens it
// to the LAN again; there is no sign-in, see README "Security"). The
// receivers the switches send to (TFTP, syslog, traps) are UDP sockets of
// their own and still listen on every interface.
const BIND = process.env.SBS_BIND || '127.0.0.1';
server.listen(PORT, BIND, () => {
  log.info('server', `SBS Management Tool running at http://localhost:${PORT}`, { bind: BIND, logFile: log.LOG_FILE, build: BUILD_MARKER });
  if (BIND !== '127.0.0.1' && BIND !== '::1' && BIND !== 'localhost') {
    log.warn('server', 'The dashboard is reachable from the network, with no sign-in', { bind: BIND });
  }
  // Also print plainly so it's obvious in the console which build is live.
  console.log('BUILD:', BUILD_MARKER);
  // A Windows service installed before 2.17.1 waits longer after every
  // restart; set it to a fixed wait, from its next start (service-location.js).
  if (process.platform === 'win32') {
    const serviceLocation = require('./service-location');
    const fixed = serviceLocation.fixServiceRestartWait(__dirname);
    if (fixed.length) {
      log.info('server', 'Set the Windows service to start the app again ' + serviceLocation.RESTART_WAIT_S +
        ' s after it exits, every time; this applies from the next service start or reboot', { files: fixed });
    }
  }
  startCollector();
  // Daily update check (it never installs on its own), and, after an update,
  // marking the new version good once it has stayed up for a minute.
  updater.start();
});

// Persist any pending metric history before the process exits, so a restart
// (or Ctrl-C) never loses the last batch of samples. flush() is synchronous and
// safe to call more than once.
let shuttingDown = false;
function shutdown(signal, exitCode) {
  if (shuttingDown) return;
  shuttingDown = true;
  try { collector.stop(); } catch (e) { /* best effort */ }
  try { updater.stop(); } catch (e) { /* best effort */ }
  try { history.flush(); } catch (e) { /* best effort */ }
  log.info('server', 'Shutting down, metric history flushed', { signal });
  // Give the log a tick to write, then exit.
  setTimeout(() => process.exit(exitCode || 0), 50);
}
process.on('SIGINT', () => shutdown('SIGINT'));
process.on('SIGTERM', () => shutdown('SIGTERM'));
// A last-chance synchronous flush if the process exits some other way.
process.on('exit', () => { try { history.flush(); } catch (e) {} });
