'use strict';
// The parity cases (test/parity/README.md): each request, made to the real
// server with a recorded switch behind it on real SNMP (scripts/snmp-agent.js),
// gets exactly the recorded answer, bar what the case's `ignore` names.
// A server in another language is held to the same files.
const test = require('node:test');
const assert = require('node:assert/strict');
const { loadCases, startApp, runCase, differences } = require('../scripts/lib/parity');

const all = loadCases();
const byRecording = new Map();
for (const x of all) {
  if (!byRecording.has(x.case.recording)) byRecording.set(x.case.recording, []);
  byRecording.get(x.case.recording).push(x);
}

test('there are parity cases for both recorded switches', () => {
  assert.ok((byRecording.get('switch-253') || []).length >= 150);
  assert.ok((byRecording.get('switch-254') || []).length >= 30);
  for (const { file, case: c } of all) {
    assert.ok(c.name && c.request && c.request.method && c.request.url && c.expect && typeof c.expect.status === 'number', file);
    assert.ok(file.startsWith(c.recording + '/'), file + ' sits under its recording');
  }
});

let port = 3800 + (process.pid % 10) * 6;
for (const [recording, cases] of byRecording) {
  const p = port; port += 60;
  test(recording + ': every case gets its recorded answer', { timeout: 600000 }, async () => {
    const app = await startApp(recording, p);
    const failures = [];
    try {
      for (const { file, case: c } of cases) {
        const got = await runCase(app, c);
        if (got.problems.length) failures.push(file + ': ' + got.problems.join('; '));
        if (got.status !== c.expect.status) { failures.push(file + ': status ' + got.status + ', expected ' + c.expect.status); continue; }
        const diff = differences(c.expect.body, got.body, c.ignore || []);
        if (diff.length) failures.push(file + ': ' + diff.slice(0, 5).join(', ') + (diff.length > 5 ? ' and ' + (diff.length - 5) + ' more' : ''));
      }
    } finally { app.stop(); }
    assert.deepEqual(failures, [], 'answers that differ from test/parity (run node scripts/parity-record.js after a change meant to change them)');
  });
}

test('differences names what changed and skips what a case ignores', () => {
  assert.deepEqual(differences({ a: 1, b: [1, 2], at: 5 }, { a: 1, b: [1, 3], at: 6 }, ['/at']), ['/b/1']);
  assert.deepEqual(differences({ rows: [{ t: 1, v: 2 }, { t: 2, v: 2 }] }, { rows: [{ t: 9, v: 2 }, { t: 8, v: 2 }] }, ['/rows/*/t']), []);
  assert.deepEqual(differences({ a: 1 }, { a: 1, b: 2 }, []), ['/b (added)']);
  assert.deepEqual(differences([1], [1, 2], []), ['/ (length 1 != 2)']);
  assert.deepEqual(differences({ samples: [1] }, { samples: [1, 2] }, ['/samples']), [], 'an ignored pointer covers what is under it');
});
