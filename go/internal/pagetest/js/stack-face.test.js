'use strict';
// The front panel on a stack (public/src/33-shell.js facePorts): every unit
// numbers its ports from 1 again (gi1/0/1 and gi2/0/1, the recorded stack
// switch-stack), so each unit gets its own face, in unit order, and a
// standalone switch keeps the one face it had.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const shell = fs.readFileSync(path.join(SRC, '33-shell.js'), 'utf8');

function pick(text, start) {
  const at = text.indexOf(start);
  assert.ok(at >= 0, 'no ' + start);
  const nl = text.indexOf('\n', at);
  return text.slice(at, nl + 1);
}
function pickFunction(text, name) {
  const start = text.search(new RegExp('function ' + name + '\\('));
  assert.ok(start >= 0, 'no function ' + name);
  let i = text.indexOf('{', start), depth = 0;
  for (; i < text.length; i++) {
    if (text[i] === '{') depth++;
    else if (text[i] === '}' && --depth === 0) return text.slice(start, i + 1);
  }
  throw new Error('unbalanced ' + name);
}

const ctx = vm.createContext({});
vm.runInContext([
  'function cellValue(c) { return c && typeof c === "object" ? (c.display !== undefined ? c.display : c.value) : c; }',
  pick(shell, 'const portNumber ='), pick(shell, 'const portFamily ='), pick(shell, 'const isFibre ='),
  pick(shell, 'const portUnit ='), pickFunction(shell, 'facePorts'),
  'this.facePorts = facePorts;'
].join('\n'), ctx);

const port = (index, name) => ({ index: String(index), rlifPresentName: { value: name } });
const names = (list) => list.map((r) => r.rlifPresentName.value);

test('a stack has one face per unit, each numbered from 1', () => {
  const ports = [];
  for (const u of [2, 1]) {
    const base = (u - 1) * 52;
    for (let n = 1; n <= 16; n++) ports.push(port(base + n, 'gi' + u + '/0/' + n));
    for (let n = 17; n <= 24; n++) ports.push(port(base + n, 'tw' + u + '/0/' + n));
    for (const n of [3, 4]) ports.push(port(base + 48 + n, 'te' + u + '/0/' + n));
  }
  ports.push(port(7000, 'loopback1'));
  const face = ctx.facePorts({ ports });
  assert.deepEqual(face.units.map((u) => u.unit), [1, 2]);
  for (const u of face.units) {
    assert.equal(u.blocks.length, 2);
    assert.equal(names(u.blocks[0])[0], 'gi' + u.unit + '/0/1');
    assert.equal(names(u.blocks[0]).length, 24);
    assert.deepEqual(names(u.blocks[1]), ['te' + u.unit + '/0/3', 'te' + u.unit + '/0/4']);
  }
  assert.equal(face.ports.length, 52);
  assert.equal(names(face.ports)[0], 'gi1/0/1');
  assert.equal(names(face.ports)[26], 'gi2/0/1');
});

test('a standalone switch keeps one face', () => {
  const ports = [];
  for (let n = 1; n <= 24; n++) ports.push(port(n, 'gi1/0/' + n));
  for (let n = 1; n <= 4; n++) ports.push(port(48 + n, 'te1/0/' + n));
  const face = ctx.facePorts({ ports });
  assert.equal(face.units.length, 1);
  assert.equal(face.blocks.length, 2);
  assert.equal(face.ports.length, 28);
});
