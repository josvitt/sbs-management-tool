'use strict';

/**
 * Supervised test of the SNMP settings changes (routes/snmp-config.js) the
 * community test in switch-test-aaa.js does not make:
 *
 *   SBS_COMM=<community> node scripts/switch-test-snmp-config.js <address> [results folder]
 *
 *   1. The location (sysLocation) changed through status-set-apply, read
 *      back, and put back.
 *   2. A notification recipient (v2c traps to 192.0.2.77, a documentation
 *      address) added with recipient-add-apply, listed, added again (which
 *      is refused), then deleted with recipient-delete-apply.
 *   3. An SNMPv3 group made with group-add-apply, listed, its views changed
 *      with group-modify-apply, then its access rows removed (all views
 *      cleared).
 *   4. A target-row reference outside snmpTargetAddrTable refused.
 *
 * Each part ends with the SNMP tables it touched as they were. The app's
 * own routes run on 127.0.0.1 (with @go, the Go server in front). Nothing is
 * saved to startup. Last line: RESTORED OK or NOT RESTORED.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const crypto = require('crypto');
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-snmp-config.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'snmp-config', host, community, outDir });
const { say, check, post, get, snapshot } = kit;

const SYS_LOCATION = '1.3.6.1.2.1.1.6.0';
const TABLES = {
  community: '1.3.6.1.6.3.18.1.1.1', access: '1.3.6.1.6.3.16.1.4.1',
  targetAddr: '1.3.6.1.6.3.12.1.2.1', targetParams: '1.3.6.1.6.3.12.1.3.1', notify: '1.3.6.1.6.3.13.1.1.1'
};
const RECIPIENT = '192.0.2.77';

const steps = (res) => ((res.applied && res.applied.log) || []).map((l) => '  ' + l.title.replace(/ \(.*$/, '') + ': ' + l.detail);
const applied = (res) => res.httpOk && res.applied && res.applied.ok === true;

async function main() {
  await kit.refuseIfAppRunning();
  const server = await kit.startApp((app) => { require('../routes/snmp-config')(app); });
  let restored = true;

  // The SNMP tables before and after a part: anything left is named.
  const same = async (before, what) => {
    const diff = kit.differences(before, await snapshot({ tables: Object.values(TABLES) }));
    for (const d of diff) say('  left behind: ' + d);
    if (!check(what, !diff.length, diff.length + ' row(s) differ')) restored = false;
  };

  // ---- 1. location ----------------------------------------------------------------
  await kit.section('location', async () => {
    const was = await get([SYS_LOCATION]);
    const old = was[0] && Buffer.isBuffer(was[0].value) ? was[0].value.toString('utf8') : '';
    say('  location now: "' + old + '"');
    const want = 'sbs-test ' + crypto.randomBytes(2).toString('hex');
    const set = await post('/api/snmp-config/status-set-apply', { cfg: { oid: SYS_LOCATION, value: want } });
    steps(set).forEach((l) => say(l));
    const now = await get([SYS_LOCATION]);
    check('changed it', applied(set) && now[0] && String(now[0].value) === want, set.error || JSON.stringify(set.applied));
    const back = await post('/api/snmp-config/status-set-apply', { cfg: { oid: SYS_LOCATION, value: old } });
    const after = await get([SYS_LOCATION]);
    if (!check('put it back', applied(back) && after[0] && String(after[0].value) === old, back.error || '')) restored = false;
    const bad = await post('/api/snmp-config/status-set-apply', { cfg: { oid: '1.3.6.1.2.1.1.1.0', value: 'x' } });
    check('a value that cannot be changed is refused with 400', bad.status === 400 && /cannot be changed/.test(bad.error || ''), bad.error || '');
  });

  // ---- 2. notification recipient ---------------------------------------------------
  await kit.section('recipient ' + RECIPIENT, async () => {
    const list = async () => ((await post('/api/snmp-config/recipients')).recipients || []);
    if ((await list()).some((r) => r.address === RECIPIENT)) { say('SKIP: ' + RECIPIENT + ' is already a recipient'); return; }
    const before = await snapshot({ tables: Object.values(TABLES) });
    const add = await post('/api/snmp-config/recipient-add-apply', { cfg: { ip: RECIPIENT, port: 162, ntype: 'trap', version: '2c', community: 'sbstest' } });
    steps(add).forEach((l) => say(l));
    const row = (await list()).find((r) => r.address === RECIPIENT);
    check('added it (v2c traps)', applied(add) && !!row, add.error || (row ? '' : 'not listed'));
    if (row) say('  listed: ' + [row.type, row.version, row.security_level, row.port].join(', '));
    const again = await post('/api/snmp-config/recipient-add-apply', { cfg: { ip: RECIPIENT, community: 'sbstest' } });
    check('adding it again is refused', again.status === 400 && /already/.test(again.error || ''), again.error || JSON.stringify(again.applied));
    if (row) {
      const del = await post('/api/snmp-config/recipient-delete-apply', { key: row.key });
      steps(del).forEach((l) => say(l));
      check('deleted it', applied(del) && !(await list()).some((r) => r.address === RECIPIENT), del.error || '');
    }
    await same(before, 'the SNMP tables are as before');
  });

  // ---- 3. SNMPv3 group --------------------------------------------------------------
  await kit.section('SNMPv3 group', async () => {
    const group = 'sbstest' + crypto.randomBytes(2).toString('hex');
    const list = async () => ((await post('/api/snmp-config/groups')).groups || []);
    const before = await snapshot({ tables: Object.values(TABLES) });
    const add = await post('/api/snmp-config/group-add-apply', { cfg: { group, levels: { authPriv: { read: 'Default', notify: 'Default' } } } });
    steps(add).forEach((l) => say(l));
    let g = (await list()).find((x) => x.group === group);
    const took = applied(add) && (add.applied.log || []).every((l) => /accepted/.test(l.detail));
    check('made it (authPriv, read Default)', took && !!g && g.views.authPriv && g.views.authPriv.read === 'Default', add.error || (g ? JSON.stringify(g.views) : 'not listed'));
    const bad = await post('/api/snmp-config/group-add-apply', { cfg: { group, levels: { authPriv: { read: 'NoSuchView' + group } } } });
    check('a view that is not there is refused with 400', bad.status === 400 && /does not exist/.test(bad.error || ''), bad.error || '');
    if (g) {
      const mod = await post('/api/snmp-config/group-modify-apply', { cfg: { group, levels: { authPriv: { read: 'Default', write: 'Default', notify: 'Default' } } } });
      steps(mod).forEach((l) => say(l));
      g = (await list()).find((x) => x.group === group);
      check('changed its views (write Default)', applied(mod) && g && g.views.authPriv && g.views.authPriv.write === 'Default', mod.error || (g ? JSON.stringify(g.views) : 'not listed'));
      const clear = await post('/api/snmp-config/group-modify-apply', { cfg: { group, levels: { authPriv: {} } } });
      steps(clear).forEach((l) => say(l));
      check('removed it (all views cleared)', applied(clear) && !(await list()).some((x) => x.group === group), clear.error || '');
    }
    await same(before, 'the SNMP tables are as before');
  });

  // ---- 4. guards -------------------------------------------------------------------
  await kit.section('guards', async () => {
    const tr = await post('/api/snmp-config/target-row-delete-apply', { key: { destroyOid: SYS_LOCATION } });
    check('a target row outside the table is refused with 400', tr.status === 400 && /Invalid target-row/.test(tr.error || ''), tr.error || '');
    const un = await post('/api/snmp-config/no-such-apply', {});
    check('an unknown change is refused with 404', un.status === 404, un.error || '');
  });

  say(restored ? 'RESTORED OK' : 'NOT RESTORED');
  return kit.finish(server);
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
