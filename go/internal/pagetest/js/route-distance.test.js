'use strict';
// The IPv4 Addressing page's route table shows each route's administrative
// distance. routeDistanceOf sits outside the panel's paint function, so it
// must not lean on a helper that only exists inside it: it once called the
// paint function's local dv() and the whole page failed with
// "dv is not defined" as soon as the switch had a route.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const SRC = path.join(__dirname, '..', 'public', 'src');
const read = (f) => fs.readFileSync(path.join(SRC, f), 'utf8');

function fnSrc(src, name) {
  const a = src.indexOf('  function ' + name + '(');
  assert.ok(a >= 0, name);
  const end = src.indexOf('\n  }\n', a);
  return src.slice(a, end + 4);
}
function constSrc(src, name) {
  const a = src.indexOf('  const ' + name + ' = ');
  assert.ok(a >= 0, name);
  const end = src.indexOf('};', a);
  return src.slice(a, end + 2);
}

test('a route shows its distance from the shared cell helper alone', () => {
  const addr = read('15-ipv4-addressing.js');
  const ctx = vm.createContext({});
  vm.runInContext([
    fnSrc(read('11-panel-bodies.js'), 'cellValue'),
    constSrc(addr, 'ROUTE_DISTANCE_COL'),
    fnSrc(addr, 'routeDistanceOf'),
    'this.routeDistanceOf = routeDistanceOf;'
  ].join('\n'), ctx);
  const h = { routeDistance: [{ index: '1',
    rlInetRoutingDistanceConnected: { value: 0 },
    rlInetRoutingDistanceStatic: { value: 1, display: '1' } }] };
  assert.equal(String(ctx.routeDistanceOf(h, 2)), '0');
  assert.equal(ctx.routeDistanceOf(h, 3), '1');
  assert.equal(ctx.routeDistanceOf(h, 8), '\u2014', 'no RIP distance read');
  assert.equal(ctx.routeDistanceOf({}, 2), '\u2014', 'no distance table yet');
});
