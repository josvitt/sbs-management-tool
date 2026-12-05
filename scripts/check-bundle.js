'use strict';

/**
 * Checks a release bundle (scripts/build-bundle.sh) the way the PC will use
 * it, with no npm and no network: CI runs it on Linux and on Windows before
 * a bundle can be released.
 *
 *   node scripts/check-bundle.js dist/sbs-management-tool-v<version>.tar.gz
 *
 * 1. Its SHA-256 matches the .sha256 file beside it.
 * 2. The app's own reader (targz.js, what updater.js uses) unpacks it whole:
 *    nothing skipped, so no file is lost on the PC.
 * 3. package.json says the version the file name says.
 * 4. Its own scripts/self-check.js passes in the unpacked folder: every
 *    module loads from the bundled node_modules, as the updater checks.
 * 5. The bundled packages the PC needs load: the serial port's native
 *    binary for this platform, node-windows' service wrapper, ssh2.
 * 6. The server the launcher starts there runs, answers and stops
 *    (scripts/start-check.js): on Linux and Windows, the Go server built
 *    into bin/ with node-server.js behind it.
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');
const { execFileSync } = require('child_process');
const { extractTarGz } = require('../targz');

function fail(msg) { console.error('check-bundle failed: ' + msg); process.exit(1); }

const file = process.argv[2];
if (!file || !fs.existsSync(file)) fail('give the path of a sbs-management-tool-v<version>.tar.gz');
const m = path.basename(file).match(/^sbs-management-tool-v(\d+\.\d+\.\d+)\.tar\.gz$/);
if (!m) fail(path.basename(file) + ' is not named sbs-management-tool-v<version>.tar.gz');
const version = m[1];

const gz = fs.readFileSync(file);
const sum = crypto.createHash('sha256').update(gz).digest('hex');
const sumFile = file + '.sha256';
if (!fs.existsSync(sumFile)) fail(path.basename(sumFile) + ' is missing');
const listed = fs.readFileSync(sumFile, 'utf8').trim().split(/\s+/)[0];
if (listed !== sum) fail('SHA-256 is ' + sum + ', ' + path.basename(sumFile) + ' says ' + listed);
console.log('SHA-256 ' + sum);

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-bundle-'));
try {
  const out = extractTarGz(gz, dir, { strip: 1 });
  if (out.skipped) fail(out.skipped + ' entries could not be unpacked (links or devices)');
  console.log('Unpacked ' + out.files + ' files');

  const pkg = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'));
  if (pkg.version !== version) fail('package.json says ' + pkg.version + ', the file name says ' + version);

  const opts = { cwd: dir, encoding: 'utf8', timeout: 120000 };
  const check = execFileSync(process.execPath, [path.join('scripts', 'self-check.js')], opts);
  if (!/self-check ok/.test(check)) fail('self-check said: ' + check.trim());
  console.log(check.trim());

  // Loaded from the bundle's node_modules, in a child whose working folder
  // is the bundle, so nothing resolves from this checkout.
  const probe = `
    const b = require('@serialport/bindings-cpp');
    const binding = b.autoDetect();
    if (typeof binding.list !== 'function') throw new Error('no serial binding');
    require('serialport');
    require('ssh2');
    const nw = require.resolve('node-windows/lib/wrapper.js');
    if (process.platform === 'win32') require('node-windows');
    const done = (n) => console.log('packages ok' + (n == null ? '' : ' (' + n + ' serial ports)') + ', node-windows at ' + nw);
    if (process.platform === 'win32') binding.list().then((l) => done(l.length), (e) => { console.error(e); process.exit(1); });
    else done();
  `;
  console.log(execFileSync(process.execPath, ['-e', probe], opts).trim());
  // 6. The server the launcher would start runs from the bundle, answers,
  //    and stops (the Go server with Node behind it, where it is built).
  console.log(execFileSync(process.execPath, [path.join('scripts', 'start-check.js')], opts).trim());
  console.log('check-bundle ok: ' + path.basename(file));
} finally {
  fs.rmSync(dir, { recursive: true, force: true });
}
