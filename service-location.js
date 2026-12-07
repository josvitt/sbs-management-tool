'use strict';

/**
 * The old Windows service (node-windows, before 2.73.0): its restart wait.
 * Used by launcher.js; nothing here acts on load.
 *
 * Since 2.73.0 install-service.bat installs the service in Go
 * (go/internal/service), which checks the install folder and reads its own
 * log. A PC still on the node-windows service keeps running through
 * server.js until install-service.bat is run once; until then the launcher
 * keeps that service's restart wait fixed, as below.
 */

const fs = require('fs');
const path = require('path');
const { writeFileAtomic } = require('./rotate');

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

module.exports = { restartWaitXml, fixServiceRestartWait, RESTART_WAIT_S, RESTART_GROW };
