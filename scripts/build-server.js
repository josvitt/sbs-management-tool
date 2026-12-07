'use strict';

/**
 * Builds the Go server for this machine into bin/, where the launcher looks
 * for it (launcher.js program): what a copy of the source needs before
 * `npm start` or start.bat. A release bundle has it built already
 * (scripts/build-bundle.sh). Needs Go (go/go.mod's version).
 *
 *   npm run build:server
 */

const path = require('path');
const { execFileSync } = require('child_process');

const ROOT = path.join(__dirname, '..');
const prog = require(path.join(ROOT, 'launcher')).program(ROOT);
if (!prog) {
  console.error('No server program is built for ' + process.platform + ' ' + process.arch);
  process.exit(1);
}
// On Windows a windowed program, as a release builds it (scripts/build-bundle.sh).
const gui = process.platform === 'win32' ? ['-ldflags=-H windowsgui'] : [];
execFileSync('go', ['build', '-trimpath', ...gui, '-o', prog.file, './cmd/sbs-server'], {
  cwd: path.join(ROOT, 'go'), stdio: 'inherit', env: Object.assign({}, process.env, { CGO_ENABLED: '0' })
});
console.log('Built ' + path.relative(ROOT, prog.file));
