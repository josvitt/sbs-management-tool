'use strict';
// Every error the page shows is in plain words: the switch's SNMP error
// status becomes a sentence and its OID goes, and an error that names a page
// carries a link that opens it.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const ROOT = path.join(__dirname, '..');
const SRC = path.join(ROOT, 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

function fnSrc(src, name) {
  const a = src.indexOf('  function ' + name + '(');
  assert.ok(a >= 0, name);
  return src.slice(a, src.indexOf('\n  }\n', a) + 4);
}

function core(pages) {
  const src = read('01-core.js');
  const a = src.indexOf('  const SNMP_STATUS_WORDS');
  const b = src.indexOf('  function plainError(');
  const logged = [];
  const ctx = vm.createContext({ PAGES: pages || {}, logged });
  vm.runInContext('var appLog = function (l, m, meta) { logged.push(meta); };\n' + src.slice(a, b).replace(/\bconst /g, 'var ') +
    fnSrc(src, 'plainError') + fnSrc(src, 'pagesNamedIn'), ctx);
  return ctx;
}

test('a refused write reads as a sentence, without the OID', () => {
  const c = core();
  const said = c.plainError('The switch refused to create a copy request (InconsistentValue: 1.3.6.1.4.1.9.6.1.101.87.2.1.3.449).');
  assert.equal(said, 'The switch refused to create a copy request — the switch refused it because it clashes with another setting.');
  assert.doesNotMatch(said, /1\.3\.6|InconsistentValue/);
  assert.equal(c.plainError('Apply failed: WrongValue: 1.3.6.1.2.1.2.2.1.7.5'), 'Apply failed: the switch does not take that value');
  assert.equal(c.plainError('NotWritable: 1.3.6.1.2.1.1.5.0'), 'The switch does not let that setting be changed');
  // The switch's own reason stays.
  assert.equal(c.plainError('Save failed: WrongValue: 1.3.6.1.4.1.9.6.1.101.48.1.1.2 The switch says: “Name too long”'),
    'Save failed: the switch does not take that value. The switch says: “Name too long”');
  assert.equal(c.plainError('Delete failed: GeneralError: MSTP instance 2 has associated Vlans.'),
    'Delete failed: the switch could not apply it: MSTP instance 2 has associated Vlans.');
  // The words the switch gave go to the app log.
  assert.ok(c.logged.some((m) => /WrongValue: 1\.3\.6/.test(m.said)));
});

test('a timeout and a lost server say what happened', () => {
  const c = core();
  assert.equal(c.plainError('Could not read settings: Request timed out'), 'Could not read settings: the switch did not answer in time.');
  assert.equal(c.plainError('Save failed: Failed to fetch'), 'Save failed: the app’s server did not answer. Is the app still running?');
  assert.equal(c.plainError('Apply failed: HTTP 502'), 'Apply failed: the app’s server could not do it');
  assert.equal(c.plainError('Could not read: error reading from socket: read udp 127.0.0.1:5->127.0.0.1:161: recvfrom: connection refused'),
    'Could not read: nothing at that address takes SNMP');
  assert.equal(c.plainError('Save failed: wrong digest'), 'Save failed: the SNMPv3 authentication password or method is wrong');
});

test('words already plain are left as they are', () => {
  const c = core();
  const plain = 'the switch refused that name. Another VLAN may already have it.';
  assert.equal(c.plainError(plain), plain);
  assert.equal(c.plainError(''), '');
  assert.equal(c.plainError(null), '');
  assert.equal(c.plainError(new Error('Request timed out')), 'The switch did not answer in time.');
});

test('an error that names a page finds that page', () => {
  const c = core({ fhsset: { title: 'FHS Settings' }, v6if: { title: 'IPv6 Interfaces' }, ipv4if: { title: 'IPv4 Interface' },
    pvm: { title: 'Port VLAN Membership' }, ifstats: { title: 'Interface' }, cli: { title: 'Command line', own: true } });
  assert.deepEqual([...c.pagesNamedIn('Add a ND Inspection policy first, on FHS Settings.')], ['fhsset']);
  assert.deepEqual([...c.pagesNamedIn('Turn IPv6 on for an interface first, on the IPv6 Interfaces page.')], ['v6if']);
  assert.deepEqual([...c.pagesNamedIn('Remove those first (its address on IPv4 Interface, its ports on Port VLAN Membership), then delete.')], ['pvm', 'ipv4if']);
  assert.deepEqual([...c.pagesNamedIn('The switch does not take that value')], []);
});

test('no notice uses a kind the page does not draw', () => {
  // toast() draws 'ok' and 'error' only; anything else came out as an error,
  // so "Firmware installed" showed with a warning sign.
  for (const f of fs.readdirSync(SRC)) {
    const src = read(f);
    for (const m of src.matchAll(/\btoast\((?:[^()]|\([^()]*\))*,\s*'([a-z]+)'\)/g)) assert.ok(['ok', 'error'].includes(m[1]), f + ': ' + m[0].slice(0, 80));
  }
});

test('an error never ends in a bare "failed" or "unknown error"', () => {
  for (const f of fs.readdirSync(SRC)) {
    assert.doesNotMatch(read(f), /\|\| '(failed|error|unknown error)'/, f);
  }
});

test('a form check asks with one word, "Enter"', () => {
  // Joe, 17 Dec 2026: not "Give", "Type" and "Enter" by turns.
  for (const f of fs.readdirSync(SRC)) {
    assert.doesNotMatch(read(f), /(toast|errLine)\('(Give|Type) /, f);
    assert.doesNotMatch(read(f), /return '(Give|Type) (a|an|the) /, f);
  }
});

test('the flash tile turns yellow where the Flash check warns', () => {
  const src = read('33-shell.js');
  assert.match(src, /out\.flash = \{ pct, note, level: pct < 10 \? 'warn' : 'good' \}/);
});
