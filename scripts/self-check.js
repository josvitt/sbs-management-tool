'use strict';

/**
 * Checks a release without starting it: no port is opened, nothing is read.
 * The updater runs this inside a downloaded release
 * (updates/staging/<version>/) and swaps the release in only when it prints
 * "self-check ok", so a release that would not start never replaces a
 * working install (docs/UPDATE-PROTOCOL.md sections 1 and 6). Since 2.68.0
 * the release holds no Node server: Node only runs the launcher.
 *
 *   node scripts/self-check.js
 *
 * 1. The launcher's files load (server.js runs them: update-boot.js and
 *    launcher.js, and what launcher.js loads on Windows).
 * 2. The server program the launcher starts is there and runs on this
 *    machine (the Go server's -check).
 * 3. The packages the install needs are there, in the release's own
 *    node_modules: node-windows, which the Windows service runs.
 * 4. Everything loaded came from this folder, not from the running app's
 *    node_modules above it.
 * 5. The page's script is the one built from public/src.
 */

const fs = require('fs');
const path = require('path');

const ROOT = path.join(__dirname, '..');

function fail(msg) {
  console.error('self-check failed: ' + msg);
  process.exit(1);
}

// 1. server.js itself acts when loaded (it starts the app), so the files
//    it runs are loaded instead.
const modules = ['update-boot.js', 'launcher.js', 'service-location.js', 'rotate.js'];
for (const m of modules) {
  try {
    require(path.join(ROOT, m));
  } catch (e) {
    fail(m + ': ' + e.message);
  }
}
if (!fs.existsSync(path.join(ROOT, 'server.js'))) fail('server.js is missing');

// 2. The program the launcher starts (server.js -> launcher.js).
const prog = require(path.join(ROOT, 'launcher')).program(ROOT);
if (!prog) fail('no server program is built for ' + process.platform + ' ' + process.arch);
if (!fs.existsSync(prog.file)) fail('the server program ' + prog.name + ' is missing');
let said = '';
try {
  said = require('child_process').execFileSync(prog.command, prog.check, { encoding: 'utf8', timeout: 60000, windowsHide: true });
} catch (e) {
  fail('the server program ' + prog.name + ' did not run: ' + e.message);
}
if (!/sbs-server ok/.test(said)) fail('the server program ' + prog.name + ' said: ' + said.trim());

// 3. The Windows service wrapper (node_modules/node-windows/lib/wrapper.js),
//    and any runtime dependency a release lists.
const pkg = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8'));
if (!fs.existsSync(path.join(ROOT, 'node_modules', 'node-windows', 'lib', 'wrapper.js'))) fail('node-windows is missing');
for (const dep of Object.keys(pkg.dependencies || {})) {
  try {
    require(dep);
  } catch (e) {
    fail('dependency ' + dep + ': ' + e.message);
  }
}

// 4. A release is checked inside the running app's folder, and Node looks
//    for a package in every parent folder's node_modules: without this, a
//    file missing from the release would be found in the running app's.
const outside = Object.keys(require.cache).filter((f) => { const r = path.relative(ROOT, f); return r.startsWith('..') || path.isAbsolute(r); });
if (outside.length) fail('loaded from outside the release: ' + outside.slice(0, 3).join(', '));

// 5. The client bundle must be the one built from public/src (as npm test checks).
const { build } = require('./build-app');
const built = fs.readFileSync(path.join(ROOT, 'public', 'app.js'), 'utf8').replace(/\r\n/g, '\n');
if (built !== build()) fail('public/app.js does not match public/src/');

console.log('self-check ok (' + prog.name + ')');
process.exit(0);
