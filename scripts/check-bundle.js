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
 * 4. Its own scripts/self-check.js passes in the unpacked folder, as the
 *    updater checks a release.
 * 5. The bundled package the PC needs loads (node-windows' service
 *    wrapper), and the Node server and its packages are not there.
 * 6. The server the launcher starts there runs, answers and stops
 *    (scripts/start-check.js): on Linux and Windows, the Go server built
 *    into bin/, alone.
 * 7. The Windows program is a windowed one with the app's icon, so Windows
 *    opens no command window for it (go/internal/desktop).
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

  // 5. Loaded from the bundle's node_modules, in a child whose working
  //    folder is the bundle, so nothing resolves from this checkout. The
  //    Node server and its packages are not there.
  const probe = `
    const nw = require.resolve('node-windows/lib/wrapper.js');
    if (process.platform === 'win32') require('node-windows');
    for (const gone of ['express', 'net-snmp', 'ssh2', 'ws', 'serialport']) {
      let found = true;
      try { require.resolve(gone); } catch (e) { found = false; }
      if (found) throw new Error(gone + ' is in the bundle');
    }
    console.log('packages ok, node-windows at ' + nw);
  `;
  console.log(execFileSync(process.execPath, ['-e', probe], opts).trim());
  for (const f of ['node-server.js', 'web.js', 'routes', 'go', 'test']) {
    if (fs.existsSync(path.join(dir, f))) fail(f + ' is in the bundle');
  }
  // 6. The server the launcher would start runs from the bundle, answers,
  //    and stops (the Go server alone, where it is built).
  console.log(execFileSync(process.execPath, [path.join('scripts', 'start-check.js')], opts).trim());
  // 7. PE header: the subsystem (2 is windowed, 3 a console program) and
  //    the resource section that holds the icon.
  const exe = fs.readFileSync(path.join(dir, 'bin', 'sbs-server-windows-amd64.exe'));
  const pe = exe.readUInt32LE(0x3c);
  if (exe.toString('latin1', pe, pe + 4) !== 'PE\0\0') fail('bin/sbs-server-windows-amd64.exe is not a Windows program');
  const subsystem = exe.readUInt16LE(pe + 24 + 68);
  if (subsystem !== 2) fail('bin/sbs-server-windows-amd64.exe is a console program (subsystem ' + subsystem + '), so it opens a command window');
  const sections = exe.readUInt16LE(pe + 6);
  const table = pe + 24 + exe.readUInt16LE(pe + 20);
  const names = [];
  for (let i = 0; i < sections; i++) names.push(exe.toString('latin1', table + i * 40, table + i * 40 + 8).replace(/\0+$/, ''));
  if (!names.includes('.rsrc')) fail('bin/sbs-server-windows-amd64.exe carries no icon (no .rsrc section)');
  console.log('Windows program: windowed, with its icon');
  console.log('check-bundle ok: ' + path.basename(file));
} finally {
  fs.rmSync(dir, { recursive: true, force: true });
}
