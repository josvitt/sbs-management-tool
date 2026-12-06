'use strict';

/**
 * The launcher: what server.js runs once the self-update's start-up step
 * (update-boot.js) is done. It starts the server program as a child process
 * and stays with it:
 *
 *   - **Stopping.** On Ctrl+C or a stop it closes the server's stdin, which
 *     is the server's signal to save what it holds and exit, and waits for it
 *     (STOP_WAIT_MS, then it is killed). When the launcher itself is killed
 *     (the Windows service stopping kills the process the service started),
 *     the server never stays behind holding the port: on Windows libuv keeps
 *     every child in a job object that ends with its parent, and elsewhere
 *     the pipe closes, which the server takes as a stop.
 *   - **Restarting.** When the server exits with 75 (it prepared an update,
 *     or was asked to go back), the update step runs again here, and then
 *     the server.js now on disk takes over in this same process
 *     (update-boot.js startAgain), or the server is started again. Any other
 *     exit is the launcher's exit too, with the same code, so the service
 *     sees a crash as before.
 *   - **Confirming.** After an update, the new version is marked good in
 *     updates/applied.json once the server has answered HTTP and then kept
 *     running for CONFIRM_AFTER_MS. Until then each start counts towards
 *     going back (docs/UPDATE-PROTOCOL.md section 4).
 *
 * The server is the Go server built for this machine (bin/; program()).
 * Since 2.68.0 there is no other: the Node server is not in the release. This path was run
 * in the field by Node releases before the Go server depended on it
 * (docs/UPDATE-PROTOCOL.md section 6). It loads nothing but Node's own
 * modules and update-boot.js, so a broken file elsewhere in a release
 * cannot stop it from going back.
 */

const fs = require('fs');
const path = require('path');
const http = require('http');
const { spawn } = require('child_process');
const boot = require('./update-boot');

const RESTART = boot.RESTART;
const CONFIRM_AFTER_MS = 60 * 1000;
const ANSWER_POLL_MS = 2000;
const STOP_WAIT_MS = 10 * 1000;
// Restarts of the server within one launcher process before it leaves the
// restart to the service instead (so a server that keeps asking cannot loop).
const MAX_RESTARTS = 5;

/**
 * The server program for an install folder: { command, args, name, file,
 * env, check }, the Go server built for this machine (bin/,
 * scripts/build-bundle.sh, or `npm run build:server` in a checkout). file is
 * what must be there for it to start, and check is how scripts/self-check.js
 * asks it whether it runs here. null on a machine no build is made for.
 * SBS_NODE is this Node, which the Go updater checks a downloaded release
 * with (scripts/self-check.js). SBS_SERVER_SCRIPT, for the tests only,
 * names a script in the folder to run with this Node instead.
 */
function program(appDir, env, platform, arch) {
  const script = (env || process.env).SBS_SERVER_SCRIPT;
  if (script) {
    const file = path.join(appDir, script);
    return { command: process.execPath, args: [file], name: script, file };
  }
  return goProgram(appDir, platform || process.platform, arch || process.arch);
}

function goProgram(appDir, platform, arch) {
  const os = { win32: 'windows', linux: 'linux', darwin: 'darwin' }[platform];
  const cpu = { x64: 'amd64', arm64: 'arm64' }[arch];
  if (!os || !cpu) return null;
  const nameOf = (c) => 'sbs-server-' + os + '-' + c + (os === 'windows' ? '.exe' : '');
  let name = nameOf(cpu);
  // Windows on Arm runs the x64 build (no Arm build is made for Windows).
  if (os === 'windows' && cpu === 'arm64' && !fs.existsSync(path.join(appDir, 'bin', name))) name = nameOf('amd64');
  const file = path.join(appDir, 'bin', name);
  return { command: file, args: ['-app', appDir], name, file, env: { SBS_NODE: process.execPath, SBS_HYBRID: '0' }, check: ['-check', '-app', appDir] };
}

function versionOf(appDir) {
  try { return JSON.parse(fs.readFileSync(path.join(appDir, 'package.json'), 'utf8')).version || null; } catch (e) { return null; }
}

/** Where to ask whether the server answers: its port, on the address it listens on. */
function answerUrl(env) {
  const port = Number(env.PORT) || 3000;
  let host = env.SBS_BIND || '127.0.0.1';
  if (host === '0.0.0.0' || host === '::' || host === 'localhost') host = '127.0.0.1';
  if (host.includes(':')) host = '[' + host + ']';
  return 'http://' + host + ':' + port + '/';
}

/** Resolves true when anything answers HTTP at url (any status), false otherwise. */
function answers(url) {
  return new Promise((resolve) => {
    const req = http.get(url, { timeout: 3000 }, (res) => { res.resume(); resolve(true); });
    req.on('timeout', () => { req.destroy(); });
    req.on('error', () => resolve(false));
  });
}

/**
 * Mark the version on disk good in updates/applied.json, when it is the one
 * the last update installed and it is not marked yet. Returns true when it
 * marked it.
 */
function confirm(appDir, log) {
  const p = boot.paths(appDir);
  const a = boot.readJson(p.applied);
  if (!a || a.confirmed || a.version !== versionOf(appDir)) return false;
  a.confirmed = true;
  a.confirmedAt = new Date().toISOString();
  boot.writeJson(p.applied, a);
  log('Updated version ' + a.version + ' is running normally (from ' + a.from + ')');
  return true;
}

/**
 * Start the server and stay with it. opts: { appDir, mainFile (server.js, to
 * hand over to after an update), program, env, log, exit, confirmAfterMs,
 * pollMs, stopWaitMs, signals (false: do not listen for SIGINT/SIGTERM) }.
 * Returns { stop(), child() } for the tests.
 */
function main(opts) {
  opts = opts || {};
  const appDir = opts.appDir || __dirname;
  const log = opts.log || ((m) => console.log('[launcher] ' + m));
  const exit = opts.exit || ((code) => process.exit(code));
  const env = opts.env || process.env;
  const prog = opts.program || program(appDir, env);
  if (!prog || !fs.existsSync(prog.file)) {
    log(prog ? 'The server program ' + path.relative(appDir, prog.file) + ' is missing. In a copy of the source, build it with: npm run build:server'
      : 'No server program is built for ' + process.platform + ' ' + process.arch);
    setImmediate(() => exit(1));
    return { stop: () => {}, child: () => null };
  }
  const confirmAfterMs = opts.confirmAfterMs != null ? opts.confirmAfterMs : CONFIRM_AFTER_MS;
  const pollMs = opts.pollMs || ANSWER_POLL_MS;
  const stopWaitMs = opts.stopWaitMs || STOP_WAIT_MS;

  let child = null;
  let stopping = false;
  let restarts = 0;
  const timers = new Set();
  const later = (fn, ms) => { const t = setTimeout(() => { timers.delete(t); fn(); }, ms); timers.add(t); return t; };
  const clearTimers = () => { for (const t of timers) clearTimeout(t); timers.clear(); };

  function watchForConfirm(c) {
    const p = boot.paths(appDir);
    const a = boot.readJson(p.applied);
    if (!a || a.confirmed) return;
    const url = answerUrl(env);
    const poll = () => {
      if (child !== c) return;
      answers(url).then((ok) => {
        if (child !== c) return;
        if (!ok) { later(poll, pollMs); return; }
        log('The server answers; marking this version good after ' + Math.round(confirmAfterMs / 1000) + ' s if it keeps running');
        later(() => { if (child === c) confirm(appDir, log); }, confirmAfterMs);
      });
    };
    poll();
  }

  function start() {
    const c = spawn(prog.command, prog.args, {
      cwd: appDir,
      env: Object.assign({}, env, prog.env || {}, { SBS_LAUNCHED: '1' }),
      stdio: ['pipe', 'inherit', 'inherit'],
      windowsHide: true
    });
    child = c;
    // A server that has exited makes writing to (or closing) its stdin fail; that is no error here.
    c.stdin.on('error', () => {});
    c.on('error', (e) => {
      log('Could not start ' + prog.name + ': ' + e.message);
      if (child === c) { child = null; clearTimers(); exit(1); }
    });
    c.on('exit', (code, signal) => onExit(c, code, signal));
    watchForConfirm(c);
  }

  function onExit(c, code, signal) {
    if (child !== c) return;
    child = null;
    clearTimers();
    if (stopping) { exit(code == null ? 0 : code); return; }
    if (code !== RESTART) {
      log(prog.name + ' exited (' + (code == null ? 'signal ' + signal : 'code ' + code) + ')');
      exit(code == null ? 1 : code);
      return;
    }
    // The server asked to be started again: finish the update step it prepared.
    const r = boot.run({ appDir, log: (m) => log('[update] ' + m) });
    if (r === RESTART && opts.mainFile) {
      log('Starting the version now on disk');
      // The version taking over listens for the signals itself.
      process.removeListener('SIGINT', stop);
      process.removeListener('SIGTERM', stop);
      if (boot.startAgain(opts.mainFile)) return;
      exit(RESTART);
      return;
    }
    if (++restarts > MAX_RESTARTS) { exit(RESTART); return; }
    log('Starting ' + prog.name + ' again');
    start();
  }

  function stop() {
    if (stopping) return;
    stopping = true;
    clearTimers();
    const c = child;
    if (!c) { exit(0); return; }
    try { c.stdin.end(); } catch (e) { /* it may be gone already */ }
    const t = setTimeout(() => { if (child === c) { log(prog.name + ' did not stop; ending it'); c.kill(); } }, stopWaitMs);
    if (t.unref) t.unref();
  }

  // A Windows service installed before 2.17.1 waits longer after every
  // restart; set it to a fixed wait, from its next start. (Loaded here, not
  // above, and never fatal: the launcher must start whatever else is broken.)
  if ((opts.platform || process.platform) === 'win32' && opts.fixService !== false) {
    try {
      const serviceLocation = require('./service-location');
      const fixed = serviceLocation.fixServiceRestartWait(appDir);
      if (fixed.length) {
        log('Set the Windows service to start the app again ' + serviceLocation.RESTART_WAIT_S +
          ' s after it exits, every time; this applies from the next service start or reboot (' + fixed.join(', ') + ')');
      }
    } catch (e) {
      // A folder without service-location.js (the tests' stand-in installs) has nothing to fix.
      if (e.code !== 'MODULE_NOT_FOUND') log('Could not check the Windows service definition: ' + String(e.message).split('\n')[0]);
    }
  }

  if (opts.signals !== false) {
    // Ctrl+C reaches the server too when they share a console; either way the
    // server is asked to stop and the launcher waits for it.
    process.on('SIGINT', stop);
    process.on('SIGTERM', stop);
  }
  start();
  return { stop, child: () => child };
}

module.exports = { main, program, goProgram, confirm, answerUrl, answers, versionOf, CONFIRM_AFTER_MS, MAX_RESTARTS };
