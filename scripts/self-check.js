'use strict';

/**
 * Loads every module of the app without starting it: no port is opened, no
 * receiver binds, nothing is collected. The updater runs this inside a
 * downloaded release (its node_modules come in the release bundle, or from
 * `npm ci` for a release without one) and swaps the release in only when it
 * prints "self-check ok", so a release with a missing dependency or a
 * module that throws on load never replaces a working install. Every module
 * and runtime dependency must load from the release's own folder, not from
 * the running app's node_modules above it.
 *
 *   node scripts/self-check.js
 */

const fs = require('fs');
const path = require('path');

const ROOT = path.join(__dirname, '..');
// Scripts that act when loaded (they install or remove the service, or start
// the server), and the test tooling, are not part of the running app.
// (playwright.config.js needs @playwright/test, a dev dependency that a
// release's node_modules does not have.)
const SKIP = new Set(['server.js', 'node-server.js', 'service-install.js', 'service-uninstall.js', 'playwright.config.js']);

const modules = [
  ...fs.readdirSync(ROOT).filter((f) => f.endsWith('.js') && !SKIP.has(f)),
  ...fs.readdirSync(path.join(ROOT, 'routes')).filter((f) => f.endsWith('.js')).map((f) => 'routes/' + f)
];
for (const m of modules) {
  try {
    require(path.join(ROOT, m));
  } catch (e) {
    console.error('self-check failed: ' + m + ': ' + e.message);
    process.exit(1);
  }
}
// The program the launcher starts (server.js -> launcher.js) must be there.
const prog = require(path.join(ROOT, 'launcher')).program(ROOT);
if (!fs.existsSync(prog.file)) {
  console.error('self-check failed: the server program ' + prog.name + ' is missing');
  process.exit(1);
}
// A built program must run on this machine (the Go server, launcher.js).
if (prog.check) {
  let said = '';
  try {
    said = require('child_process').execFileSync(prog.command, prog.check, { encoding: 'utf8', timeout: 60000, windowsHide: true });
  } catch (e) {
    console.error('self-check failed: the server program ' + prog.name + ' did not run: ' + e.message);
    process.exit(1);
  }
  if (!/sbs-server ok/.test(said)) {
    console.error('self-check failed: the server program ' + prog.name + ' said: ' + said.trim());
    process.exit(1);
  }
}
// Every runtime dependency must be there too, including the ones only
// server.js loads (ws), which is not loaded above.
const pkg = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8'));
for (const dep of Object.keys(pkg.dependencies || {})) {
  try {
    require(dep);
  } catch (e) {
    console.error('self-check failed: dependency ' + dep + ': ' + e.message);
    process.exit(1);
  }
}
// Every module must have come from this folder. A release is checked in
// updates/staging/<version>/, inside the running app's folder, and Node
// looks for a package in every parent folder's node_modules: without this,
// a package missing from the release would be found in the running app's
// node_modules and the check would pass on the PC, then fail after the swap.
const outside = Object.keys(require.cache).filter((f) => { const r = path.relative(ROOT, f); return r.startsWith('..') || path.isAbsolute(r); });
if (outside.length) {
  console.error('self-check failed: loaded from outside the release: ' + outside.slice(0, 3).join(', '));
  process.exit(1);
}
// The client bundle must be the one built from public/src (as npm test checks).
const { build } = require('./build-app');
const built = fs.readFileSync(path.join(ROOT, 'public', 'app.js'), 'utf8').replace(/\r\n/g, '\n');
if (built !== build()) {
  console.error('self-check failed: public/app.js does not match public/src/');
  process.exit(1);
}
console.log('self-check ok (' + modules.length + ' modules)');
process.exit(0);
