'use strict';

/**
 * Backup and restore of the lab switch, around the unattended live tests
 * (scripts/lib/lab-guard.js has the details; docs/LAB-RUNNER.md the setup).
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-guard.js backup  <address> [--dir=<folder>]
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-guard.js compare <address> [--dir=<folder>]
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-guard.js restore <address> [--dir=<folder>]
 *
 * --label=<name> names the diff files kept for compare and restore.
 *
 * The address must be SBS_LAB_HOST, or nothing runs. In GitHub Actions the
 * folder is SBS_LAB_BACKUP_DIR/run-<run id>-<attempt> on the runner; by hand,
 * give --dir. Configurations are written only to that folder; what is
 * printed names lines by their first words, never a secret.
 *
 * Exit 0: done (restore: the switch matches the backup). 1: it does not, or
 * the step failed. 2: usage or refused address.
 */

const { createGuard, runDir, describeChanges, pruneBackups } = require('./lib/lab-guard');
const path = require('path');

const args = process.argv.slice(2);
// Verb and address in either order, so scripts/run-with-saved-community.ps1
// (which puts the address first) can run it.
const VERBS = ['backup', 'compare', 'restore'];
const verb = args.find((a) => VERBS.includes(a));
const host = args.find((a) => !a.startsWith('--') && !VERBS.includes(a));
const dirFlag = (args.find((a) => a.startsWith('--dir=')) || '').slice(6);
const label = ((args.find((a) => a.startsWith('--label=')) || '').slice(8) || '').replace(/[^a-z0-9-]/gi, '') || null;

async function main() {
  if (!verb || !host) {
    console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/lab-guard.js backup|compare|restore <address> [--dir=<folder>] [--label=<name>]');
    return 2;
  }
  let guard;
  try {
    guard = createGuard({ host, community: process.env.SBS_COMM, dir: runDir(process.env, dirFlag), tftpPort: Number(process.env.TFTP_PORT) || undefined });
  } catch (e) { console.error(e.message); return 2; }
  const dir = runDir(process.env, dirFlag);

  if (verb === 'backup') {
    await guard.backup();
    if (!dirFlag) {
      const gone = pruneBackups(path.dirname(dir), Number(process.env.SBS_LAB_KEEP) || 30);
      if (gone.length) console.log('Removed ' + gone.length + ' old backup folder(s).');
    }
    return 0;
  }
  if (verb === 'compare') {
    if (!(await guard.waitForSwitch(15 * 60000))) { console.log('DIFFERS: the switch does not answer'); return 1; }
    const c = await guard.compare(label || 'compare');
    console.log(c.same ? 'SAME AS THE BACKUP' : 'DIFFERS: running ' + describeChanges(c.running.changes) + '; startup ' + describeChanges(c.startup.changes));
    return c.same ? 0 : 1;
  }
  const r = await guard.restore(label || 'final');
  for (const s of r.steps) console.log('  ' + s);
  console.log(r.ok ? 'RESTORED OK' : 'NOT RESTORED (the diff files are in ' + dir + ' on this machine)');
  return r.ok ? 0 : 1;
}

main().then((code) => setTimeout(() => process.exit(code), 200), (e) => {
  console.error('lab-guard ' + verb + ' failed: ' + (process.env.SBS_COMM ? String(e.message).split(process.env.SBS_COMM).join('<C>') : e.message));
  setTimeout(() => process.exit(1), 200);
});
