'use strict';
// The v2.3 design review's second half: counts, times and switch values in
// words, and text colours that stay readable (WCAG AA, 4.5:1) on the sheet.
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

function core() {
  const src = read('01-core.js');
  const ctx = vm.createContext({});
  vm.runInContext(['nOf', 'camelWords', 'timeOf', 'dateTimeOf'].map((n) => fnSrc(src, n)).join('\n'), ctx);
  return ctx;
}

test('a count reads with its noun, never "(s)"', () => {
  const c = core();
  assert.equal(c.nOf(1, 'port'), '1 port');
  assert.equal(c.nOf(3, 'port'), '3 ports');
  assert.equal(c.nOf(0, 'entry', 'entries'), '0 entries');
  assert.equal(c.nOf('1,204', 'row'), '1,204 rows');
  for (const f of fs.readdirSync(SRC)) {
    // Words, not code: fn(s) is everywhere, but "port(s) on" or "port(s)'" is text.
    const lines = fs.readFileSync(path.join(SRC, f), 'utf8').split('\n').filter((l) => !/^\s*\/\//.test(l));
    assert.doesNotMatch(lines.join('\n'), /[a-z]\(s\)( [a-z]|')/, f);
  }
});

test('a switch value in camelCase reads as words', () => {
  const c = core();
  assert.equal(c.camelWords('internalRedundant'), 'Internal redundant');
  assert.equal(c.camelWords('ok'), 'OK');
  assert.equal(c.camelWords(null), '');
});

test('times are 24-hour everywhere', () => {
  const c = core();
  assert.match(c.timeOf(new Date(2026, 11, 1, 16, 30)), /^16[:.]30$/);
  assert.match(c.dateTimeOf(new Date(2026, 11, 1, 16, 30)), /2026, 16[:.]30$/);
  assert.equal(c.timeOf('nonsense'), '');
  for (const f of fs.readdirSync(SRC)) {
    if (f === '01-core.js') continue;
    assert.doesNotMatch(fs.readFileSync(path.join(SRC, f), 'utf8'), /toLocale(Time)?String\(\[/, f);
  }
});

// Relative luminance and contrast ratio, as WCAG 2 defines them.
function lum(hex) {
  const v = hex.replace('#', '').match(/../g).map((h) => parseInt(h, 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)));
  return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
}
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };

test('text colours pass 4.5:1 on the sheet and its second shade, in both themes', () => {
  const css = fs.readFileSync(path.join(ROOT, 'public', 'styles.css'), 'utf8');
  const v4 = css.slice(css.indexOf(':root {\n  color-scheme: light;'));
  const light = v4.slice(0, v4.indexOf('}'));
  const dark = v4.slice(v4.indexOf(':root[data-theme="dark"] {'));
  const tok = (block, name) => block.match(new RegExp('--' + name + ': (#[0-9A-Fa-f]{6})'))[1];
  for (const [theme, block] of [['light', light], ['dark', dark]]) {
    for (const fg of ['ink', 'ink-2', 'ink-3', 'ok', 'warn-c', 'crit', 'cobalt']) {
      for (const bg of ['sheet', 'sheet-2']) {
        const r = ratio(tok(block, fg), tok(block, bg));
        assert.ok(r >= 4.5, theme + ' ' + fg + ' on ' + bg + ': ' + r.toFixed(2));
      }
    }
  }
});

test('the map follows the theme instead of a dark palette of its own', () => {
  const css = fs.readFileSync(path.join(ROOT, 'public', 'styles.css'), 'utf8');
  assert.match(css, /#topo-panel \{\n  --t-line: var\(--rule\);[^}]*--t-node: var\(--sheet\)/);
  const topo = read('22-topology.js');
  assert.doesNotMatch(topo, /fill: '#/);
});
