'use strict';

/**
 * Live test of copying a file off the switch's flash to the app over TFTP
 * (routes/opc.js /api/opc/fetch-flash; with @go, the Go server's):
 *
 *   SBS_COMM=<community> node scripts/switch-test-flash-copy.js <address> [results folder]
 *
 * Lists the flash files through the app, picks the smallest readable file
 * that is not a folder, copies it to the app, and checks the bytes that
 * came are as many as the listing says. Then the guards: a name that is
 * not on flash is refused, and so is a request without a name. Nothing on
 * the switch changes but a copy row, which is removed. Last line:
 * RESTORED OK.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-flash-copy.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'flash-copy', host, community, outDir: args[1] || null });
const { say, check, post } = kit;

(async () => {
  await kit.refuseIfAppRunning('it also holds the TFTP port');
  const server = await kit.startApp((app) => { require('../routes/flash')(app); require('../routes/opc')(app); });
  const list = await post('/api/flash/list', {});
  const files = (list.files || []).filter((f) => !f.isDir && Number(f.size) > 0 && f.readable !== false);
  check('list the flash files through the app', list.httpOk && files.length > 0, list.error || (list.files || []).length + ' file(s)');
  files.sort((a, b) => Number(a.size) - Number(b.size));
  const f = files[0];
  if (f) {
    say('  copying ' + f.name + ' (' + f.size + ' bytes)');
    const got = await post('/api/opc/fetch-flash', { flashFileName: f.name });
    const bytes = got.fileBase64 ? Buffer.from(got.fileBase64, 'base64').length : -1;
    check('copy it to the app over TFTP', got.httpOk && got.ok === true && bytes === Number(f.size) && got.bytes === bytes,
      got.error || (bytes + ' bytes came, ' + got.bytes + ' said'));
  }
  const missing = await post('/api/opc/fetch-flash', { flashFileName: 'sbs-no-such-file-' + Date.now() + '.txt' });
  check('a file that is not on flash is refused', !missing.httpOk && !!missing.error, missing.error || JSON.stringify(missing).slice(0, 200));
  const noName = await post('/api/opc/fetch-flash', {});
  check('a request without a name is refused with 400', noName.status === 400, noName.error || '');
  return kit.finish(server, { closing: 'RESTORED OK', ok: true, note: 'Nothing on the switch was changed.' });
})().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
