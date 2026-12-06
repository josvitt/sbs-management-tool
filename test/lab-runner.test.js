'use strict';

// The unattended lab runner (docs/LAB-RUNNER.md), offline: the scripts touch
// only the lab switch, never print a secret line, pick the tests asked for,
// and the workflow and the runner's guard keep fork pull requests off the
// self-hosted runner.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const { assertLabHost, maskLine, describeChanges, runDir, pruneBackups } = require('../scripts/lib/lab-guard');
const { listTests, selectTests, NOT_IN_ALL } = require('../scripts/lab-run');

const ROOT = path.join(__dirname, '..');
const WF_DIR = path.join(ROOT, '.github', 'workflows');
const LIVE = fs.readFileSync(path.join(WF_DIR, 'live-switch-tests.yml'), 'utf8');

test('only the lab switch named in SBS_LAB_HOST is accepted', () => {
  const env = { SBS_LAB_HOST: '192.168.98.253' };
  assert.equal(assertLabHost('192.168.98.253', env), '192.168.98.253');
  assert.throws(() => assertLabHost('192.168.98.254', env), /not the lab switch/);
  assert.throws(() => assertLabHost('192.168.98.25', env), /not the lab switch/);
  assert.throws(() => assertLabHost('192.168.98.253', {}), /SBS_LAB_HOST is not set/);
});

test('a configuration line with a secret is never printed past its first word', () => {
  const secrets = [
    'snmp-server community s3cr3t rw view Default',
    'username admin password encrypted 0123abcd privilege 15',
    'radius-server key Sup3rKey',
    'enable password level 15 encrypted abcdef',
    'tacacs-server host 10.0.0.1 key k3y',
    'crypto certificate 1 import'
  ];
  for (const l of secrets) {
    const m = maskLine(l);
    assert.equal(m, l.split(' ')[0] + ' …', l);
  }
  assert.equal(maskLine('interface GigabitEthernet1/0/4'), 'interface GigabitEthernet1/0/4');
  assert.equal(maskLine('vlan database'), 'vlan database');
  assert.equal(maskLine('description "test port here"'), 'description "test …');
  const d = describeChanges({ dropped: ['snmp-server community s3cr3t ro'], added: ['vlan 1001'] });
  assert.doesNotMatch(d, /s3cr3t/);
  assert.match(d, /1 line\(s\) gone: snmp-server …/);
  assert.match(d, /1 line\(s\) new: vlan 1001/);
  assert.equal(describeChanges({ dropped: [], added: [] }), 'no difference');
});

test('the backup folder is per run, or given by hand', () => {
  assert.equal(runDir({ SBS_LAB_BACKUP_DIR: '/b', GITHUB_RUN_ID: '42', GITHUB_RUN_ATTEMPT: '2' }), path.join('/b', 'run-42-2'));
  assert.equal(runDir({}, '/x/y'), path.resolve('/x/y'));
  assert.throws(() => runDir({}), /--dir/);
});

test('old backup folders are pruned, newest kept', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'lab-'));
  for (let i = 0; i < 5; i++) {
    const d = path.join(root, 'run-' + i + '-1');
    fs.mkdirSync(d);
    const t = new Date(Date.now() - (5 - i) * 60000);
    fs.utimesSync(d, t, t);
  }
  fs.mkdirSync(path.join(root, 'keep-me'));
  assert.deepEqual(pruneBackups(root, 2).sort(), ['run-0-1', 'run-1-1', 'run-2-1']);
  assert.deepEqual(fs.readdirSync(root).sort(), ['keep-me', 'run-3-1', 'run-4-1']);
  fs.rmSync(root, { recursive: true, force: true });
});

test('the test list covers every live test script, and "all" leaves out probes and the ones that cannot be undone', () => {
  const all = listTests();
  const files = fs.readdirSync(path.join(ROOT, 'scripts')).filter((f) => /^switch-(test|probe).*\.js$/.test(f));
  assert.equal(all.length, files.length);
  const names = all.map((t) => t.name);
  assert.ok(names.includes('vlans') && names.includes('routed-port') && names.includes('probe-pnp'));
  const { tests } = selectTests('all', all);
  assert.ok(tests.every((t) => !t.probe && !NOT_IN_ALL[t.name]));
  assert.equal(tests.length, all.filter((t) => !t.probe).length - Object.keys(NOT_IN_ALL).length);
  const pick = selectTests('vlans, switch-test-ports.js ssh-host-key nope', all);
  assert.deepEqual(pick.tests.map((t) => t.name), ['vlans', 'ports', 'ssh-host-key']);
  assert.deepEqual(pick.unknown, ['nope']);
  // name@go runs the same script with the Go server in front.
  const go = selectTests('system@go, system', all);
  assert.deepEqual(go.tests.map((t) => [t.name, t.file, t.server || null]),
    [['system@go', 'switch-test-system.js', 'go'], ['system', 'switch-test-system.js', null]]);
  assert.deepEqual(selectTests('nope@go', all).unknown, ['nope@go']);
  // name:flag adds --flag to the test's arguments.
  const fl = selectTests('maint:roundtrip@go, maint:Bad', all);
  assert.deepEqual(fl.tests.map((t) => [t.name, t.file, t.server || null, t.flags]),
    [['maint:roundtrip@go', 'switch-test-maint.js', 'go', ['--roundtrip']]]);
  assert.deepEqual(fl.unknown, ['maint:Bad']);
});

test('the live workflow can only be started by hand and gives the secret to no install step', () => {
  const on = LIVE.slice(LIVE.indexOf('\non:'), LIVE.indexOf('\npermissions:'));
  assert.match(on, /workflow_dispatch:/);
  assert.doesNotMatch(on, /pull_request|push:|issue|workflow_run|schedule/);
  assert.match(LIVE, /runs-on: \[self-hosted, sbs-lab\]/);
  assert.match(LIVE, /SBS_LAB_HOST: 192\.168\.98\.253/);
  // The community is only in step env, never the job's (npm ci would see it).
  const jobEnv = LIVE.slice(LIVE.indexOf('    env:\n'), LIVE.indexOf('    steps:'));
  assert.doesNotMatch(jobEnv, /secrets\./);
  const ci = LIVE.slice(LIVE.indexOf('- run: npm ci'), LIVE.indexOf('- name: Check the community'));
  assert.doesNotMatch(ci, /secrets\./);
  // Inputs reach the scripts through env, never pasted into a command line.
  assert.doesNotMatch(LIVE, /run:.*\$\{\{ *(inputs|github\.event)/);
  // The restore runs even after a failure or a cancel.
  assert.match(LIVE, /if: always\(\) && steps\.backup\.outcome == 'success'/);
  assert.match(LIVE, /concurrency:\n {2}group: lab-switch\n {2}cancel-in-progress: false/);
});

test('no other workflow can reach the self-hosted runner', () => {
  for (const f of fs.readdirSync(WF_DIR).filter((n) => /\.ya?ml$/.test(n) && n !== 'live-switch-tests.yml')) {
    assert.doesNotMatch(fs.readFileSync(path.join(WF_DIR, f), 'utf8'), /self-hosted|sbs-lab/, f);
  }
});

test('the runner guard refuses pull requests, forks and other workflows', { skip: process.platform === 'win32' && 'bash test' }, () => {
  const guard = path.join(ROOT, 'lab-runner', 'job-started-guard.sh');
  const wf = 'josvitt/sbs-management-tool/.github/workflows/live-switch-tests.yml@refs/heads/main';
  const run = (env) => spawnSync('bash', [guard], { env: Object.assign({ PATH: process.env.PATH }, env), encoding: 'utf8' }).status;
  const base = { GITHUB_REPOSITORY: 'josvitt/sbs-management-tool', GITHUB_WORKFLOW_REF: wf };
  assert.equal(run(Object.assign({ GITHUB_EVENT_NAME: 'workflow_dispatch' }, base)), 0);
  assert.equal(run(Object.assign({ GITHUB_EVENT_NAME: 'push' }, base)), 0);
  for (const ev of ['pull_request', 'pull_request_target', 'issue_comment', 'workflow_run', '']) {
    assert.equal(run(Object.assign({ GITHUB_EVENT_NAME: ev }, base)), 1, ev);
  }
  assert.equal(run(Object.assign({}, base, { GITHUB_EVENT_NAME: 'workflow_dispatch', GITHUB_REPOSITORY: 'someone/sbs-management-tool' })), 1);
  assert.equal(run(Object.assign({}, base, { GITHUB_EVENT_NAME: 'push', GITHUB_WORKFLOW_REF: 'josvitt/sbs-management-tool/.github/workflows/ci.yml@refs/heads/x' })), 1);
  const ev = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'ev-')), 'event.json');
  fs.writeFileSync(ev, JSON.stringify({ repository: { fork: true } }));
  assert.equal(run(Object.assign({ GITHUB_EVENT_NAME: 'push', GITHUB_EVENT_PATH: ev }, base)), 1);
  // The PowerShell guard says the same.
  const ps = fs.readFileSync(path.join(ROOT, 'lab-runner', 'job-started-guard.ps1'), 'utf8');
  assert.match(ps, /@\('push', 'workflow_dispatch', 'schedule'\) -notcontains \$env:GITHUB_EVENT_NAME/);
  assert.match(ps, /\$Repo = 'josvitt\/sbs-management-tool'/);
  assert.match(ps, /live-switch-tests\.yml@/);
});
