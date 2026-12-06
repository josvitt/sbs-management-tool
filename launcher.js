'use strict';

/**
 * The launcher: what server.js runs. Since 2.72.0 it only starts the Go
 * starter (`bin/sbs-server-<os>-<cpu> -start`, go/internal/starter), which
 * does the rest in Go: the update step at start (what update-boot.js did),
 * starting the server and staying with it, restarting it, and confirming an
 * updated version (docs/UPDATE-PROTOCOL.md section 4). The launcher stays
 * with the starter:
 *
 *   - **On Windows it runs a copy.** The swap renames bin/, which Windows
 *     refuses while a program in it runs, so the starter is copied to
 *     updates/run/ (protected, never swapped) and the copy is run. Older
 *     copies there are deleted first, when nothing holds them.
 *   - **Stopping.** On Ctrl+C or a stop it closes the starter's stdin, which
 *     stops the server and then the starter, and waits for it (STOP_WAIT_MS,
 *     then it is killed). When the launcher itself is killed, libuv's job
 *     object on Windows, or the closed pipe elsewhere, ends the starter, and
 *     the starter's own job object or pipe ends the server.
 *   - **Handing over.** When the starter exits 75 it changed the app's files
 *     (an update, or going back): the server.js now on disk takes over in
 *     this same process (startAgain), at most MAX_START_AGAIN times, then
 *     the launcher exits 75 for the service to start it again. Any other
 *     exit is the launcher's exit too, with the same code.
 *
 * It loads nothing but Node's own modules (and, on Windows, the service
 * definition fix), so a broken file elsewhere in a release cannot stop it.
 */

const fs = require('fs');
const path = require('path');
const http = require('http');
const { spawn } = require('child_process');

const RESTART = 75;
const STOP_WAIT_MS = 20 * 1000;
const MAX_START_AGAIN = 3;

/**
 * The server program for an install folder: { command, args, start, name,
 * file, env, check }, the Go server built for this machine (bin/,
 * scripts/build-bundle.sh, or `npm run build:server` in a checkout). file is
 * what must be there for it to start, start how it is run as the starter,
 * and check is how scripts/self-check.js asks it whether it runs here. null on a machine no build is made for.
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
  return { command: file, args: ['-app', appDir], start: ['-start', '-app', appDir], name, file, env: { SBS_NODE: process.execPath }, check: ['-check', '-app', appDir] };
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
 * The starter to run: on Windows a copy of the program in updates/run/
 * (older copies deleted when nothing holds them), elsewhere the program.
 */
function starterCopy(appDir, file, platform) {
  if (platform !== 'win32') return file;
  const dir = path.join(appDir, 'updates', 'run');
  fs.mkdirSync(dir, { recursive: true });
  for (const n of fs.readdirSync(dir)) {
    try { fs.rmSync(path.join(dir, n), { force: true }); } catch (e) { /* in use: next time */ }
  }
  const copy = path.join(dir, 'sbs-start-' + Date.now() + path.extname(file));
  fs.copyFileSync(file, copy);
  return copy;
}

/**
 * Start the server program in the install folder (the starter, or a
 * stand-in given as opts.program) and stay with it. opts: { appDir,
 * mainFile (server.js, to hand over to), program, env, log, exit,
 * stopWaitMs, platform, signals (false: do not listen for SIGINT/SIGTERM),
 * fixService (false: leave the Windows service definition) }. Returns
 * { stop(), child() } for the tests.
 */
function main(opts) {
  opts = opts || {};
  const appDir = opts.appDir || __dirname;
  const log = opts.log || ((m) => console.log('[launcher] ' + m));
  const exit = opts.exit || ((code) => process.exit(code));
  const env = opts.env || process.env;
  const platform = opts.platform || process.platform;
  const stopWaitMs = opts.stopWaitMs || STOP_WAIT_MS;
  let command;
  let args;
  let name;
  const prog = opts.program || program(appDir, env);
  if (!prog || !fs.existsSync(prog.file)) {
    log(prog ? 'The server program ' + path.relative(appDir, prog.file) + ' is missing. In a copy of the source, build it with: npm run build:server'
      : 'No server program is built for ' + process.platform + ' ' + process.arch);
    setImmediate(() => exit(1));
    return { stop: () => {}, child: () => null };
  }
  name = prog.name;
  if (opts.program || !prog.start) {
    command = prog.command; args = prog.args;
  } else {
    try {
      command = starterCopy(appDir, prog.file, platform);
    } catch (e) {
      log('Could not copy the starter out of the install folder (' + e.message + '); running it where it is');
      command = prog.file;
    }
    args = prog.start;
  }

  // A Windows service installed before 2.17.1 waits longer after every
  // restart; set it to a fixed wait, from its next start. (Loaded here, not
  // above, and never fatal: the launcher must start whatever else is broken.)
  if (platform === 'win32' && opts.fixService !== false) {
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

  let stopping = false;
  const c = spawn(command, args, {
    cwd: appDir,
    env: Object.assign({}, env, prog.env || {}, { SBS_LAUNCHED: '1' }),
    stdio: ['pipe', 'inherit', 'inherit'],
    windowsHide: true
  });
  let child = c;
  // A program that has exited makes writing to (or closing) its stdin fail; that is no error here.
  c.stdin.on('error', () => {});
  c.on('error', (e) => {
    log('Could not start ' + name + ': ' + e.message);
    if (child === c) { child = null; exit(1); }
  });
  c.on('exit', (code, signal) => {
    if (child !== c) return;
    child = null;
    if (stopping || code !== RESTART) {
      if (!stopping) log(name + ' exited (' + (code == null ? 'signal ' + signal : 'code ' + code) + ')');
      exit(code == null ? (stopping ? 0 : 1) : code);
      return;
    }
    // The app's files changed: the server.js now on disk takes over.
    process.removeListener('SIGINT', stop);
    process.removeListener('SIGTERM', stop);
    if (opts.mainFile && startAgain(opts.mainFile)) return;
    exit(RESTART);
  });

  function stop() {
    if (stopping) return;
    stopping = true;
    if (!child) { exit(0); return; }
    try { c.stdin.end(); } catch (e) { /* it may be gone already */ }
    const t = setTimeout(() => { if (child === c) { log(name + ' did not stop; ending it'); c.kill(); } }, stopWaitMs);
    if (t.unref) t.unref();
  }

  if (opts.signals !== false) {
    // Ctrl+C reaches the starter too when they share a console; either way
    // it is asked to stop and the launcher waits for it.
    process.on('SIGINT', stop);
    process.on('SIGTERM', stop);
  }
  return { stop, child: () => child };
}

/**
 * Start the main script again in this process, as it now is on disk:
 * forget every module loaded so far and require it afresh. False after
 * MAX_START_AGAIN hand-overs in one process. Why not exit: every exit waits
 * for the service to start the app again, and node-windows' wrapper
 * lengthens that wait on each restart.
 */
function startAgain(mainFile) {
  const hops = (globalThis.__sbsStartAgain || 0) + 1;
  if (hops > MAX_START_AGAIN) return false;
  globalThis.__sbsStartAgain = hops;
  for (const k of Object.keys(require.cache)) delete require.cache[k];
  require(mainFile);
  return true;
}

module.exports = { main, program, goProgram, startAgain, answerUrl, answers, versionOf, starterCopy, RESTART, MAX_START_AGAIN };
