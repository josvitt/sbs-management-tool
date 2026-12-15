'use strict';
// The Stack Management picture draws the units along their stack cables
// (stackDrawOrder in 43-stack.js), not by unit number.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const src = fs.readFileSync(path.join(__dirname, '..', 'public', 'src', '43-stack.js'), 'utf8');
const a = src.indexOf('  function stackDrawOrder(');
const ctx = vm.createContext({});
vm.runInContext(src.slice(a, src.indexOf('\n  }\n', a) + 4), ctx);
const order = (nums, pairs, o) => Array.from(ctx.stackDrawOrder(nums, pairs.map(([x, y]) => ({ a: x, b: y })), o || {}));

test('two units in a chain are drawn 1 then 2, whichever is active', () => {
  assert.deepEqual(order([1, 2], [[1, 2], [2, 1]]), [1, 2]);
  assert.deepEqual(order([2, 1], [[2, 1]]), [1, 2]);
});

test('a chain cabled 1-3-2 is drawn 1, 3, 2', () => {
  assert.deepEqual(order([1, 2, 3], [[1, 3], [3, 1], [3, 2], [2, 3]]), [1, 3, 2]);
  assert.deepEqual(order([1, 2, 3], [[2, 1], [1, 3]]), [2, 1, 3]);
});

test('a ring starts at the lowest unit and goes to its lower neighbour', () => {
  assert.deepEqual(order([1, 2, 3, 4], [[1, 3], [3, 2], [2, 4], [4, 1]]), [1, 3, 2, 4]);
});

test('a top unit the switch holds starts the picture; a bottom unit alone turns it round', () => {
  assert.deepEqual(order([1, 2], [[1, 2]], { top: 2, bottom: 1 }), [2, 1]);
  assert.deepEqual(order([1, 2, 3], [[1, 2], [2, 3]], { top: 0, bottom: 1 }), [3, 2, 1]);
});

test('a unit on no cable follows the others', () => {
  assert.deepEqual(order([1, 2, 3], [[3, 2]]), [2, 3, 1]);
});
