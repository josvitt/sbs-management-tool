'use strict';

/**
 * Writes the parity cases (test/parity/<recording>/*.json): for every
 * example request in the API contract (api/openapi.json x-example), what
 * the app answers with a recorded switch behind it. See test/parity/README.md.
 *
 *   node scripts/parity-record.js            all recordings
 *   node scripts/parity-record.js switch-253 one
 *
 * Each recording is replayed twice, by two separate runs of the app. A
 * value that differs between them (a time, a temp folder) is listed in the
 * case's `ignore`; a case whose status differs is left out and reported.
 * The switch is behind real SNMP (scripts/snmp-agent.js), as it is for a
 * server in another language. Run it after a change that is meant to change
 * an answer, and read the diff: every changed line is a changed answer.
 */

const fs = require('fs');
const path = require('path');
const contract = require('./api-contract');
const { DIR, startApp, runCase, differences } = require('./lib/parity');

const RECORDINGS = {
  // The examples were made on .253: every one, writes included.
  'switch-253': () => true,
  // .254 answers the reads that need no setup.
  'switch-254': (method, op, ex) => !op['x-writes-switch'] && (method === 'GET' || /\/(read|list|status|get|walk|history|summary|snapshot)\b/.test(ex.url))
    && !ex.varbinds && !ex.before
};

// What two runs on one machine can agree on and another machine need not:
// history grows with the time the app has run, an update check depends on
// GitHub, a ping's time is the network's, the serial ports and the app's own
// address are the machine's, and how many requests a collection made
// depends on how many collections ran.
const UPDATE_CHECK = ['/available', '/checkError', '/checkedAt', '/current', '/latest'];
const ALWAYS_IGNORE = {
  'GET /api/history': ['/samples'],
  'GET /api/history/hosts': ['/hosts/*/samples'],
  'GET /api/update/status': UPDATE_CHECK,
  'POST /api/update/settings': UPDATE_CHECK,
  'POST /api/ping': ['/ms'],
  'GET /api/serial/ports': ['/error', '/ports'],
  'POST /api/syslog/collectors': ['/ourAddress'],
  'POST /api/syslog/configure': ['/address'],
  // How many requests a full read took counts every request the switch saw
  // while it ran, so a read that happens to overlap it (seen once on CI's
  // Node 22 run: not the recorded 548) adds its own. That depends
  // on timing, not on the switch.
  'GET /api/collector/snapshot': ['/data/readStats'],
  'POST /api/collect/now': ['/data/readStats']
};

// Keys that hold a time or a duration wherever they appear: what they hold
// depends on the clock and the machine, not on the switch.
const VOLATILE_KEYS = new Set(['ms', 'durationMs', 'elapsedMs', 'previousElapsedMs', 'at', 'now',
  'checkedAt', 'collectedAt', 'savedAt', 'readAt']);
// The app's own version, wherever an answer names it, changes with every release.
const VERSION = require('../package.json').version;
function volatilePointers(v, at, out) {
  at = at || [];
  out = out || [];
  if (Array.isArray(v)) v.forEach((x, i) => volatilePointers(x, at.concat(i), out));
  else if (v && typeof v === 'object') {
    for (const [k, x] of Object.entries(v)) {
      if ((VOLATILE_KEYS.has(k) && (typeof x === 'number' || typeof x === 'string')) || x === VERSION) out.push('/' + at.concat(k).join('/'));
      else volatilePointers(x, at.concat(k), out);
    }
  }
  return out;
}

const slug = (method, p) => method.toLowerCase() + p.replace(/^\/api/, '').replace(/[{}]/g, '').replace(/[^A-Za-z0-9]+/g, '-').replace(/-+$/, '');

/** Pointers that differ, with the array indices of a repeated path folded to *. */
function fold(pointers) {
  const byPattern = new Map();
  for (const p of pointers) {
    const pattern = p.replace(/\/\d+(?=\/|$)/g, '/*');
    if (!byPattern.has(pattern)) byPattern.set(pattern, []);
    byPattern.get(pattern).push(p);
  }
  const out = [];
  for (const [pattern, list] of byPattern) out.push(...(list.length > 2 ? [pattern] : list));
  return out.sort();
}

async function recordOnce(recording, cases, port) {
  const app = await startApp(recording, port);
  const results = [];
  try {
    for (const c of cases) {
      try { results.push(await runCase(app, c)); } catch (e) { results.push({ status: 0, body: e.message, problems: [e.message] }); }
    }
  } finally { app.stop(); }
  return results;
}

async function main() {
  const spec = JSON.parse(fs.readFileSync(contract.SPEC, 'utf8'));
  const only = process.argv[2];
  for (const [recording, wanted] of Object.entries(RECORDINGS)) {
    if (only && only !== recording) continue;
    const cases = [];
    for (const [p, byMethod] of Object.entries(spec.paths)) {
      for (const [m, op] of Object.entries(byMethod)) {
        const ex = op['x-example'];
        if (!ex || !wanted(m.toUpperCase(), op, ex)) continue;
        const setup = {};
        if (ex.varbinds) setup.varbinds = ex.varbinds;
        if (ex.before) setup.before = ex.before;
        cases.push({
          name: m.toUpperCase() + ' ' + p,
          file: slug(m, p) + '.json',
          recording,
          setup: Object.keys(setup).length ? setup : undefined,
          request: { method: m.toUpperCase(), url: ex.url, body: ex.body || undefined }
        });
      }
    }
    console.log(recording + ': ' + cases.length + ' cases, two runs...');
    const first = await recordOnce(recording, cases, 3880);
    const second = await recordOnce(recording, cases, 3940);
    const dir = path.join(DIR, recording);
    fs.rmSync(dir, { recursive: true, force: true });
    fs.mkdirSync(dir, { recursive: true });
    let written = 0;
    for (let i = 0; i < cases.length; i++) {
      const c = cases[i], a = first[i], b = second[i];
      if (a.status !== b.status || a.problems.length || b.problems.length) {
        console.log('  left out ' + c.name + ': ' + (a.status !== b.status ? 'status ' + a.status + ' then ' + b.status : a.problems.concat(b.problems).join('; ')));
        continue;
      }
      const ignore = [...new Set([...(ALWAYS_IGNORE[c.name] || []),
        ...fold(differences(a.body, b.body, ALWAYS_IGNORE[c.name] || []).map((d) => d.replace(/ \(.*\)$/, ''))
          .concat(volatilePointers(a.body)))])].sort();
      const file = c.file;
      delete c.file;
      const out = Object.assign({}, c, { expect: { status: a.status, body: a.body } });
      if (ignore.length) out.ignore = ignore;
      fs.writeFileSync(path.join(dir, file), JSON.stringify(out, null, 1) + '\n');
      written++;
    }
    console.log('  wrote ' + written + ' cases to ' + path.relative(process.cwd(), dir));
  }
}

main().then(() => process.exit(0), (e) => { console.error(e); process.exit(1); });
