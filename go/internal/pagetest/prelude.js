// What the page-code tests (js/*.test.js) were written against, in the
// engine: node:test's test(), node:assert/strict, and the little of fs,
// path and vm they use. vm contexts are emulated (see __runIn).
var __tests = [];
function test(name, opts, fn) {
  if (typeof opts === 'function') { fn = opts; opts = {}; }
  __tests.push({ name: name, skip: opts && opts.skip, fn: fn });
}

function AssertionError(message) { this.name = 'AssertionError'; this.message = message; this.stack = message; }
AssertionError.prototype = Object.create(Error.prototype);
AssertionError.prototype.constructor = AssertionError;

var assert = (function () {
  function show(v) {
    if (typeof v === 'string') return JSON.stringify(v);
    if (typeof v === 'function') return '[function ' + (v.name || 'anonymous') + ']';
    if (v instanceof RegExp) return String(v);
    if (v instanceof Map) return 'Map ' + show(Array.from(v.entries()));
    if (v instanceof Set) return 'Set ' + show(Array.from(v));
    try { var s = JSON.stringify(v); return s === undefined ? String(v) : s; } catch (e) { return String(v); }
  }
  function fail(m, dflt) { throw new AssertionError(m ? (m instanceof Error ? m.message : String(m)) + '\n' + dflt : dflt); }
  // Node's strict deep equality: Object.is for primitives, the same
  // prototype, the same own enumerable keys, Maps and Sets by content.
  function deep(a, b, seen) {
    if (Object.is(a, b)) return true;
    if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) return false;
    if (Object.getPrototypeOf(a) !== Object.getPrototypeOf(b)) return false;
    if (a instanceof Date) return a.getTime() === b.getTime();
    if (a instanceof RegExp) return String(a) === String(b);
    for (var i = 0; i < seen.length; i++) if (seen[i][0] === a && seen[i][1] === b) return true;
    seen = seen.concat([[a, b]]);
    if (a instanceof Map) {
      if (a.size !== b.size) return false;
      var ok = true;
      a.forEach(function (v, k) { if (ok && (!b.has(k) || !deep(v, b.get(k), seen))) ok = false; });
      return ok;
    }
    if (a instanceof Set) {
      if (a.size !== b.size) return false;
      var all = true;
      a.forEach(function (v) {
        if (!all || b.has(v)) return;
        var found = false;
        b.forEach(function (w) { if (!found && deep(v, w, seen)) found = true; });
        if (!found) all = false;
      });
      return all;
    }
    if (Array.isArray(a) && a.length !== b.length) return false;
    var ka = Object.keys(a), kb = Object.keys(b);
    if (ka.length !== kb.length) return false;
    for (var j = 0; j < ka.length; j++) {
      if (!Object.prototype.hasOwnProperty.call(b, ka[j])) return false;
      if (!deep(a[ka[j]], b[ka[j]], seen)) return false;
    }
    return true;
  }
  function matches(err, expected) {
    if (expected === undefined) return true;
    if (expected instanceof RegExp) { expected.lastIndex = 0; return expected.test(err && err.message !== undefined ? err.message : String(err)) || (expected.lastIndex = 0, expected.test(String(err))); }
    if (typeof expected === 'function') {
      if (expected.prototype !== undefined && err instanceof expected) return true;
      if (Error.isPrototypeOf(expected) || expected === Error) return false;
      return expected(err) === true;
    }
    if (typeof expected === 'object') {
      return Object.keys(expected).every(function (k) {
        var want = expected[k], got = err[k];
        if (want instanceof RegExp && typeof got === 'string') { want.lastIndex = 0; return want.test(got); }
        return deep(got, want, []);
      });
    }
    return false;
  }
  var a = {
    ok: function (v, m) { if (!v) fail(m, 'expected a truthy value, got ' + show(v)); },
    equal: function (x, y, m) { if (!Object.is(x, y)) fail(m, show(x) + ' !== ' + show(y)); },
    notEqual: function (x, y, m) { if (Object.is(x, y)) fail(m, 'both are ' + show(x)); },
    deepEqual: function (x, y, m) { if (!deep(x, y, [])) fail(m, 'not deep-equal:\n  got  ' + show(x) + '\n  want ' + show(y)); },
    notDeepEqual: function (x, y, m) { if (deep(x, y, [])) fail(m, 'deep-equal: ' + show(x)); },
    match: function (s, re, m) {
      re.lastIndex = 0;
      if (typeof s !== 'string' || !re.test(s)) fail(m, 'no match for ' + re + ' in ' + show(s));
    },
    doesNotMatch: function (s, re, m) {
      re.lastIndex = 0;
      if (typeof s !== 'string' || re.test(s)) fail(m, re + ' matches ' + show(s));
    },
    throws: function (fn, expected, m) {
      try { fn(); } catch (e) {
        if (!matches(e, expected)) fail(typeof expected === 'string' ? expected : m, 'threw the wrong error: ' + (e && e.message));
        return;
      }
      fail(typeof expected === 'string' ? expected : m, 'expected it to throw');
    },
    rejects: function (p, expected, m) {
      return Promise.resolve(typeof p === 'function' ? p() : p).then(
        function () { fail(m, 'expected a rejection'); },
        function (e) { if (!matches(e, expected)) fail(m, 'rejected with the wrong error: ' + (e && e.message)); });
    },
    fail: function (m) { fail(m, 'failed'); }
  };
  a.strictEqual = a.equal;
  a.notStrictEqual = a.notEqual;
  a.deepStrictEqual = a.deepEqual;
  a.notDeepStrictEqual = a.notDeepEqual;
  a.AssertionError = AssertionError;
  return a;
})();

var fs = {
  readFileSync: function (p) { return __readFile(String(p)); },
  readdirSync: function (p) { return __readDir(String(p)); },
  existsSync: function (p) { return __exists(String(p)); }
};
var path = {
  join: function () { return __join(Array.prototype.slice.call(arguments).map(String)); },
  resolve: function () { return __join(Array.prototype.slice.call(arguments).map(String)); },
  dirname: function (p) { return __dirnameOf(String(p)); },
  basename: function (p) { var s = String(p).split(/[\\/]/); return s[s.length - 1]; }
};

// vm: a context is the object itself; code run in it sees its properties
// first (with), and its top-level names become its properties, as a
// script's do in a real context. __runIn is given the code with its
// top-level const and let made var, those names, and the functions it
// declares.
function __runIn(__ctx, __code, __vars, __funcs) {
  for (var i = 0; i < __vars.length; i++) if (!(__vars[i] in __ctx)) __ctx[__vars[i]] = undefined;
  // A declaration replaces what the context had under that name.
  for (var j = 0; j < __funcs.length; j++) delete __ctx[__funcs[j]];
  var __export = '';
  for (var k = 0; k < __funcs.length; k++) {
    __export += 'if (typeof ' + __funcs[k] + " === 'function') __ctx[" + JSON.stringify(__funcs[k]) + '] = ' + __funcs[k] + ';';
  }
  return (function () {
    with (__ctx) {
      var __r = eval(__code);
      eval(__export);
      return __r;
    }
  }).call(__ctx);
}
var vm = {
  createContext: function (o) { return o || {}; },
  runInContext: function (code, ctx) { return __runInContext(ctx, String(code)); },
  runInNewContext: function (code, ctx) { return __runInContext(ctx || {}, String(code)); },
  Script: function (code) { this.runInContext = function (ctx) { return __runInContext(ctx, String(code)); }; }
};

function require(name) {
  switch (name) {
    case 'node:test': return test;
    case 'node:assert/strict': case 'node:assert': case 'assert': case 'assert/strict': return assert;
    case 'fs': case 'node:fs': return fs;
    case 'path': case 'node:path': return path;
    case 'vm': case 'node:vm': return vm;
    case 'page-writes': return { loadBrowserWrites: __loadBrowserWrites };
  }
  throw new Error('no module ' + name + ' in the page-test engine');
}

// The page's own write code (labkit.PageSource "switch"), in a context
// with the given fetch.
function __loadBrowserWrites(opts) {
  var ctx = { console: console, setTimeout: setTimeout, appLog: function () {}, fetch: opts.fetch, __onSet: opts.onSet };
  return __runInContext(ctx, __switchWrites());
}

// The engine has no Intl: dates and times are written as a browser in
// en-US writes them, for the options the page uses.
(function () {
  var two = function (n) { return (n < 10 ? '0' : '') + n; };
  var MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  Date.prototype.toLocaleTimeString = function (loc, o) {
    o = o || { hour: '2-digit', minute: '2-digit', second: '2-digit' };
    var s = two(this.getHours()) + ':' + two(this.getMinutes());
    return o.second ? s + ':' + two(this.getSeconds()) : s;
  };
  Number.prototype.toLocaleString = function (loc, o) {
    var max = o && o.maximumFractionDigits !== undefined ? o.maximumFractionDigits : 3;
    var min = o && o.minimumFractionDigits !== undefined ? o.minimumFractionDigits : 0;
    var n = Number(this), neg = n < 0;
    var parts = Math.abs(n).toFixed(max).split('.');
    var frac = (parts[1] || '').replace(/0+$/, '');
    while (frac.length < min) frac += '0';
    var whole = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ',');
    return (neg ? '-' : '') + whole + (frac ? '.' + frac : '');
  };
  Date.prototype.toLocaleDateString = function (loc, o) {
    if (o && o.month === 'short') return MON[this.getMonth()] + ' ' + this.getDate() + (o.year ? ', ' + this.getFullYear() : '');
    return (this.getMonth() + 1) + '/' + this.getDate() + '/' + this.getFullYear();
  };
})();
