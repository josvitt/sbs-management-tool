'use strict';

/**
 * Where the Windows service can run from, and what it said when it would not
 * start. Used by service-install.js; nothing here acts on load.
 *
 * Why a user's profile folder will not do: the service runs as LocalService
 * (SERVER-STANDARD §9). service-install.js gives that account rights on the
 * app folder, but not on the folders above it, and a profile such as
 * C:\Users\Administrator (with its Desktop, Documents and Downloads) is open
 * only to its owner, Administrators and SYSTEM. When Node starts a script it
 * resolves the script's real path by lstat-ing every folder on the way down
 * (fs.realpathSync); the first one LocalService cannot read fails with EPERM,
 * and node.exe exits with code 1 before the app runs a line. The service
 * wrapper then logs only "Child process ... finished with 1". That is the
 * failure of 1.2.0 installed on the Desktop.
 *
 * So the installer refuses any folder under the Users folder and asks for one
 * outside it (C:\sbs-management-tool), rather than widening the rights on
 * somebody's profile.
 */

const fs = require('fs');
const path = require('path');
const { writeFileAtomic } = require('./rotate');

const win = path.win32;

/**
 * The Users folder holding every profile: the parent of %PUBLIC%
 * (C:\Users\Public), else %SystemDrive%\Users.
 */
function usersRoot(env) {
  if (env.PUBLIC) return win.dirname(win.resolve(env.PUBLIC));
  return win.join((env.SystemDrive || 'C:') + '\\', 'Users');
}

/**
 * If `dir` is inside the Users folder, or inside the current user's profile
 * wherever that lives, return that profile's folder (e.g.
 * "C:\Users\Administrator"); otherwise null. Case-insensitive, as Windows
 * paths are.
 */
function userProfileFolder(dir, env = process.env) {
  const target = win.resolve(dir);
  const roots = [usersRoot(env)];
  if (env.USERPROFILE) roots.push(win.dirname(win.resolve(env.USERPROFILE)));
  for (const root of roots) {
    const rel = win.relative(root.toLowerCase(), target.toLowerCase());
    if (!rel || rel.startsWith('..') || win.isAbsolute(rel)) continue;
    const first = rel.split('\\')[0];
    // The profile's folder in its original spelling.
    return target.slice(0, win.join(root, first).length);
  }
  return null;
}

/**
 * The last `count` lines the service's Node process wrote to stderr: the
 * newest daemon\*.err.log that node-windows' wrapper keeps in the app folder.
 * Empty when there is none.
 */
function daemonErrorTail(appDir, count = 20) {
  const dir = path.join(appDir, 'daemon');
  let newest = null;
  try {
    for (const name of fs.readdirSync(dir)) {
      if (!/\.err\.log$/i.test(name)) continue;
      const file = path.join(dir, name);
      const mtime = fs.statSync(file).mtimeMs;
      if (!newest || mtime > newest.mtime) newest = { file, mtime };
    }
    if (!newest) return '';
    const lines = fs.readFileSync(newest.file, 'utf8').split(/\r?\n/).filter((l) => l.trim());
    return lines.slice(-count).join('\n');
  } catch (e) {
    return '';
  }
}

/**
 * How node-windows' wrapper (node_modules/node-windows/lib/wrapper.js) starts
 * the app again after it exits: wait RESTART_WAIT_S seconds, then multiply
 * that wait by 1 + RESTART_GROW for the next time. The wrapper never sets the
 * wait back while it runs (its reset is unreachable), so with any growth the
 * wait climbs with every exit until Windows or the service restarts: 2, 3,
 * 4.5, 6.75, 10 s ... with the old 2 s / 0.5, past 4 minutes by the 12th.
 * Every update exits once, so each update waited longer than the one before.
 * A fixed 5 s also keeps a crash loop under the wrapper's limit of 20 starts
 * a minute (maxRestarts), past which it would stop for good.
 */
const RESTART_WAIT_S = 5;
const RESTART_GROW = 0;

// The XML text with one wrapper argument's value set, e.g. `--grow` `0.5` to `0`.
function setWrapperArg(xml, flag, value) {
  const re = new RegExp('(<argument>' + flag + '</argument>\\s*<argument>)([^<]*)(</argument>)');
  return xml.replace(re, (all, open, now, close) => (Number(now) === value ? all : open + value + close));
}

/**
 * A service definition (daemon\*.xml, which node-windows wrote at install)
 * with the wrapper's restart wait set to RESTART_WAIT_S and RESTART_GROW, or
 * null when it already has them or is not the wrapper's.
 */
function restartWaitXml(xml) {
  if (!/node-windows/.test(xml) || !/<argument>--grow<\/argument>/.test(xml)) return null;
  const out = setWrapperArg(setWrapperArg(xml, '--grow', RESTART_GROW), '--wait', RESTART_WAIT_S);
  return out === xml ? null : out;
}

/**
 * Set the installed service's restart wait (restartWaitXml) in its
 * definition, for services installed before 2.17.1. The service reads it when
 * it starts, so it applies from the next service start or reboot. Returns the
 * files changed; never throws (a file it cannot write stays as it was).
 */
function fixServiceRestartWait(appDir) {
  const dir = path.join(appDir, 'daemon');
  const changed = [];
  let names = [];
  try { names = fs.readdirSync(dir).filter((n) => /\.xml$/i.test(n)); } catch (e) { return changed; }
  for (const name of names) {
    const file = path.join(dir, name);
    try {
      const out = restartWaitXml(fs.readFileSync(file, 'utf8'));
      if (out) { writeFileAtomic(file, out); changed.push(file); }
    } catch (e) { /* left as it was */ }
  }
  return changed;
}

module.exports = { userProfileFolder, daemonErrorTail, restartWaitXml, fixServiceRestartWait, RESTART_WAIT_S, RESTART_GROW };
