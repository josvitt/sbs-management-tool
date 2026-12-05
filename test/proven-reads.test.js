'use strict';

// rules/proven-reads.json: the reads proven safe on each product line, from
// the read-only recordings (scripts/proven-reads.js). It must match what the
// recordings and the app's own collection give today, so a new read the app
// makes appears in the file's diff, and it must not list anything
// rules/never-read.json forbids.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const { derive, serialise, FILE, under } = require('../scripts/proven-reads');
const NEVER_READ = require('../rules/never-read.json').rules;
const products = require('../products');

const file = JSON.parse(fs.readFileSync(FILE, 'utf8'));

test('proven-reads.json is what the recordings and the app\'s reads give', async () => {
  const want = await derive();
  for (const line of Object.keys(want.products)) {
    const have = file.products[line];
    assert.ok(have, line + ' is missing: run node scripts/proven-reads.js');
    for (const key of ['objects', 'notProven']) {
      const h = new Set(have[key].map((x) => x[0]));
      const w = new Set(want.products[line][key].map((x) => x[0]));
      const added = [...w].filter((n) => !h.has(n));
      const gone = [...h].filter((n) => !w.has(n));
      assert.deepEqual({ added, gone }, { added: [], gone: [] },
        line + ' ' + key + ' changed: run node scripts/proven-reads.js and read the diff');
    }
  }
  assert.equal(fs.readFileSync(FILE, 'utf8'), serialise(want), 'run node scripts/proven-reads.js');
});

test('no object on a list is one the app must never read', () => {
  for (const [line, p] of Object.entries(file.products)) {
    for (const [name, oid] of p.objects.concat(p.notProven)) {
      for (const rule of NEVER_READ) {
        assert.ok(!under(oid, rule.column) && !under(rule.column, oid),
          line + ' lists ' + name + ', which holds or is ' + rule.name);
      }
    }
  }
});

test('every product line with a recording is a line products.json knows', () => {
  const known = new Set(products.list().map((p) => p.line));
  for (const line of Object.keys(file.products)) assert.ok(known.has(line), line);
  for (const p of Object.values(file.products)) {
    assert.ok(p.evidence.length > 0);
    for (const e of p.evidence) assert.ok(fs.existsSync(require('path').join(__dirname, '..', e.recording)), e.recording);
  }
});
