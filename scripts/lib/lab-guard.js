'use strict';

/**
 * Backup and restore of the lab switch around unattended live tests
 * (scripts/lab-guard.js, scripts/lab-run.js, .github/workflows/live-switch-tests.yml).
 *
 * The switch tests put back what they change and never save to startup.
 * This is the net under them:
 *
 *   backup   saves running to startup when they differ (so a reboot brings
 *            back exactly what was there), then keeps both configurations
 *            in a folder on the runner, never in the repository or the job
 *            log, since they hold the switch's secrets.
 *   compare  reads running and startup again and names what differs from
 *            the backup, ignoring the "!" separator lines.
 *   restore  waits for the switch to answer, cancels a scheduled reboot,
 *            copies the backed-up startup back when startup changed, and
 *            reboots when running differs, then compares again.
 *
 * Only the address in SBS_LAB_HOST is ever touched (assertLabHost), so a
 * mistyped address cannot reset a switch in use.
 */

const fs = require('fs');
const path = require('path');
const snmp = require('net-snmp');
const core = require('../../snmp-core');
const configFetch = require('../../config-fetch');
const maint = require('../../switch-maint');

const OID = {
  descr: '1.3.6.1.2.1.1.1.0',
  uptime: '1.3.6.1.2.1.1.3.0',
  saved: '1.3.6.1.4.1.9.6.1.101.1.13.0',      // rlRunningCDBequalToStartupCDB
  rebootDelay: maint.REBOOT_DELAY
};

// Words that mark a configuration line holding a secret. Such a line is
// never printed, only its first word.
const SECRET = /community|password|secret|key|hash|encrypted|snmp-server user|certificate|username/i;

/** Refuses any address but the lab switch named in SBS_LAB_HOST. */
function assertLabHost(host, env) {
  const allowed = String((env || process.env).SBS_LAB_HOST || '').trim();
  if (!allowed) throw new Error('SBS_LAB_HOST is not set: it names the one lab switch these scripts may change.');
  if (String(host || '').trim() !== allowed) throw new Error('Refused: ' + host + ' is not the lab switch (' + allowed + ').');
  return allowed;
}

/**
 * One configuration line as it may appear in a public job log: the first
 * two words, or the first word alone when the line holds a secret.
 */
function maskLine(line) {
  const words = String(line).trim().split(/\s+/).filter(Boolean);
  if (!words.length) return '';
  if (SECRET.test(line)) return words[0] + ' …';
  return words.slice(0, 2).join(' ') + (words.length > 2 ? ' …' : '');
}

/** Short, log-safe description of a configChanges() result. */
function describeChanges(changes) {
  const parts = [];
  if (changes.dropped.length) parts.push(changes.dropped.length + ' line(s) gone: ' + changes.dropped.slice(0, 6).map(maskLine).join('; ') + (changes.dropped.length > 6 ? '; …' : ''));
  if (changes.added.length) parts.push(changes.added.length + ' line(s) new: ' + changes.added.slice(0, 6).map(maskLine).join('; ') + (changes.added.length > 6 ? '; …' : ''));
  return parts.join(' | ') || 'no difference';
}

function createGuard(opts) {
  const host = assertLabHost(opts.host, opts.env);
  const community = opts.community;
  if (!community) throw new Error('No community: set SBS_COMM.');
  const dir = opts.dir;
  if (!dir) throw new Error('No backup folder given.');
  const tftpPort = opts.tftpPort || undefined;
  const say = opts.say || ((m) => console.log('[' + new Date().toISOString().slice(11, 19) + '] ' + String(m).split(community).join('<C>')));
  const wait = opts.wait || ((ms) => new Promise((r) => setTimeout(r, ms)));
  const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
  const buildSession = () => { const s = core.buildSnmpSession(target); s.on('error', () => {}); return s; };

  // Values, or null where the switch does not answer (it may be rebooting).
  async function read(oids) {
    const s = buildSession();
    try {
      return await new Promise((resolve) => s.get(oids, (err, vbs) => {
        if (err) return resolve(oids.map(() => null));
        resolve(vbs.map((vb) => (snmp.isVarbindError(vb) ? null : vb.value)));
      }));
    } finally { try { s.close(); } catch (e) { /* closed */ } }
  }
  async function state() {
    const [descr, uptime, saved] = await read([OID.descr, OID.uptime, OID.saved]);
    return { answers: descr != null, descr: descr == null ? null : String(descr).split('\n')[0], uptime: uptime == null ? null : Number(uptime),
      saved: saved == null ? null : Number(saved) === 1 };
  }

  /** Wait until the switch answers, up to `ms`. Resolves its state, or null. */
  async function waitForSwitch(ms) {
    const t0 = Date.now();
    for (;;) {
      const st = await state();
      if (st.answers) return st;
      if (Date.now() - t0 > ms) return null;
      await wait(10000);
    }
  }

  async function fetch(kind) {
    // Reading straight after a copy or a reboot can stall (SWITCH-NOTES): one retry.
    try { return (await configFetch.fetchConfig(buildSession, { host, kind, tftpPort, timeoutMs: 60000 })).text; }
    catch (e) {
      say('  reading ' + kind + ' failed (' + e.message + '); trying once more');
      await wait(5000);
      return (await configFetch.fetchConfig(buildSession, { host, kind, tftpPort, timeoutMs: 60000 })).text;
    }
  }

  const file = (n) => path.join(dir, n);
  function saved() {
    const s = { running: fs.readFileSync(file('running.cfg'), 'utf8'), startup: fs.readFileSync(file('startup.cfg'), 'utf8') };
    return s;
  }
  function keepDiff(label, changes) {
    fs.writeFileSync(file('diff-' + label.replace(/[^a-z0-9-]+/gi, '_') + '.txt'),
      'Gone since the backup:\n' + changes.dropped.join('\n') + '\n\nNew since the backup:\n' + changes.added.join('\n') + '\n');
  }

  /** Back up running and startup; save running first when they differ. */
  async function backup() {
    fs.mkdirSync(dir, { recursive: true });
    const st = await state();
    if (!st.answers) throw new Error('The lab switch ' + host + ' does not answer SNMP with this community.');
    say('Lab switch ' + host + ': ' + st.descr);
    const sched = await read([OID.rebootDelay]);
    if (sched[0] != null && Number(sched[0]) !== maint.NO_REBOOT) {
      say('A reboot was scheduled on the switch (in ' + Math.round(Number(sched[0]) / 100) + ' s); cancelling it before the tests.');
      await maint.cancelReboot(buildSession());
    }
    if (st.saved !== true) {
      say('Running has unsaved changes: saving running to startup first, so a reboot brings back exactly this configuration.');
      const r = await configFetch.copyConfig(buildSession, { host, from: 'running', to: 'startup' });
      say('  saved (' + (r.state || 'done') + ')');
    }
    const running = await fetch('running');
    const startup = await fetch('startup');
    fs.writeFileSync(file('running.cfg'), running);
    fs.writeFileSync(file('startup.cfg'), startup);
    fs.writeFileSync(file('state.json'), JSON.stringify({ host, at: new Date().toISOString(), descr: st.descr, savedFirst: st.saved !== true,
      runningLines: running.split('\n').length, startupLines: startup.split('\n').length }, null, 2) + '\n');
    say('Backed up running (' + running.split('\n').length + ' lines) and startup (' + startup.split('\n').length + ' lines) to ' + dir);
    return { running, startup };
  }

  /** What differs from the backup now. */
  async function compare(label) {
    const b = saved();
    const run = maint.configChanges(b.running, await fetch('running'));
    const start = maint.configChanges(b.startup, await fetch('startup'));
    const runSame = !run.dropped.length && !run.added.length;
    const startSame = !start.dropped.length && !start.added.length;
    if (!runSame) keepDiff((label || 'check') + '-running', run);
    if (!startSame) keepDiff((label || 'check') + '-startup', start);
    return { same: runSame && startSame, running: { same: runSame, changes: run }, startup: { same: startSame, changes: start } };
  }

  async function reboot() {
    const st0 = await state();
    await maint.scheduleReboot(buildSession(), 0);
    say('  rebooting the lab switch; waiting for it to come back (up to 15 minutes)');
    const t0 = Date.now();
    let down = false;
    while (Date.now() - t0 < 15 * 60000) {
      await wait(10000);
      const st = await state();
      if (!st.answers) { down = true; continue; }
      if (down || (st0.uptime != null && st.uptime < st0.uptime)) {
        say('  back after ' + Math.round((Date.now() - t0) / 1000) + ' s; letting it settle');
        await wait(opts.settleMs == null ? 45000 : opts.settleMs);
        return true;
      }
    }
    return false;
  }

  /**
   * Put the switch back to the backup. Resolves { ok, rebooted, steps }.
   * `label` names the diff files kept on the runner.
   */
  async function restore(label) {
    const steps = [];
    const st = await waitForSwitch(15 * 60000);
    if (!st) return { ok: false, rebooted: false, steps: ['the switch did not answer for 15 minutes'] };
    const sched = await read([OID.rebootDelay]);
    if (sched[0] != null && Number(sched[0]) !== maint.NO_REBOOT) {
      await maint.cancelReboot(buildSession());
      steps.push('cancelled a scheduled reboot');
    }
    let cmp = await compare(label);
    if (cmp.same) return { ok: true, rebooted: false, steps: steps.concat('running and startup match the backup') };
    const b = saved();
    const runIsBackup = cmp.running.same && !maint.configChanges(b.running, b.startup).dropped.length &&
      !maint.configChanges(b.running, b.startup).added.length;
    if (!cmp.startup.same && runIsBackup) {
      // Running is the backed-up startup: saving it puts startup back exactly,
      // login banner included (a copied-in file cannot hold one).
      say('  startup differs from the backup: ' + describeChanges(cmp.startup.changes) + '; saving running, which is the backup, to startup');
      await configFetch.copyConfig(buildSession, { host, from: 'running', to: 'startup' });
      steps.push('saved running (the backup) to startup');
      cmp = await compare((label || 'check') + '-after-save');
      if (cmp.same) return { ok: true, rebooted: false, steps: steps.concat('running and startup match the backup') };
    }
    if (!cmp.startup.same) {
      say('  startup differs from the backup: ' + describeChanges(cmp.startup.changes) + '; copying the backup back');
      const r = await maint.restoreStartup(buildSession, { host, text: b.startup, tftpPort });
      steps.push('copied the backed-up startup back' + (r.same ? '' : ' (' + (r.dropped.length + r.added.length) + ' line(s) still differ)') +
        (r.bannersLeftOut && r.bannersLeftOut.length ? '; its ' + r.bannersLeftOut.join(', ') + ' banner left out' : ''));
    }
    if (!cmp.running.same) {
      say('  running differs from the backup: ' + describeChanges(cmp.running.changes));
    }
    // A reboot loads startup, which is the backup: it undoes anything in running.
    const back = await reboot();
    steps.push(back ? 'rebooted' : 'rebooted, but the switch did not come back within 15 minutes');
    if (!back) return { ok: false, rebooted: true, steps };
    cmp = await compare((label || 'check') + '-after-reboot');
    if (!cmp.same) {
      steps.push('still different after the reboot: running ' + describeChanges(cmp.running.changes) + '; startup ' + describeChanges(cmp.startup.changes));
      return { ok: false, rebooted: true, steps };
    }
    steps.push('running and startup match the backup');
    return { ok: true, rebooted: true, steps };
  }

  return { host, state, waitForSwitch, backup, compare, restore, reboot };
}

/**
 * The folder this run's backup lives in: SBS_LAB_BACKUP_DIR (default
 * ~/sbs-lab-backups) / run-<GitHub run id>-<attempt>, or --dir given by hand.
 */
function runDir(env, given) {
  if (given) return path.resolve(given);
  const e = env || process.env;
  const root = e.SBS_LAB_BACKUP_DIR || path.join(require('os').homedir(), 'sbs-lab-backups');
  if (!e.GITHUB_RUN_ID) throw new Error('Outside GitHub Actions, give the backup folder with --dir=<folder>.');
  return path.join(root, 'run-' + e.GITHUB_RUN_ID + '-' + (e.GITHUB_RUN_ATTEMPT || '1'));
}

/** Keep the newest `keep` run folders under `root`, remove the rest. */
function pruneBackups(root, keep) {
  if (!fs.existsSync(root)) return [];
  const dirs = fs.readdirSync(root, { withFileTypes: true }).filter((d) => d.isDirectory() && /^run-/.test(d.name))
    .map((d) => ({ name: d.name, t: fs.statSync(path.join(root, d.name)).mtimeMs })).sort((a, b) => b.t - a.t);
  const gone = dirs.slice(keep).map((d) => d.name);
  for (const n of gone) fs.rmSync(path.join(root, n), { recursive: true, force: true });
  return gone;
}

module.exports = { createGuard, runDir, assertLabHost, maskLine, describeChanges, pruneBackups, SECRET };
