'use strict';

/**
 * Writes rules/proven-reads.json: for each product line, the MIB objects the
 * app has read on a real switch of that line without harm, with the
 * recordings that prove it.
 *
 *   node scripts/proven-reads.js           write the file
 *   node scripts/proven-reads.js --check   exit 1 if the file is out of date
 *
 * The evidence is the read-only recordings in test/fixtures/live
 * (<name>-agent.json): every varbind a real switch answered while the app
 * ran its full collection and its panel reads, plus the read-only walks each
 * recording's note lists. Each varbind is named by the deepest object of the
 * recorded product's own MIB database (products.json `db`) that holds it, so
 * a C1300X recording is read with the C1300X MIB. The file is the reverse of
 * rules/never-read.json: never-read lists what must not be read anywhere;
 * this lists what is known to be safe on each line. test/proven-reads.test.js
 * holds the app to it. rules/README.md says what each field means.
 */

const fs = require('fs');
const path = require('path');
const products = require('../products');
const { replayAgent } = require('./lib/replay');

const ROOT = path.join(__dirname, '..');
const LIVE = path.join(ROOT, 'test', 'fixtures', 'live');
const FILE = path.join(ROOT, 'rules', 'proven-reads.json');

const text = (v) => (v && typeof v === 'object' && typeof v.$buf === 'string'
  ? Buffer.from(v.$buf, 'hex').toString('latin1') : (v == null ? '' : String(v)));

// A scrubbed value is not evidence of anything: leave it out rather than
// record it. The scrubber (scripts/lib/scrub-recording.js) puts documentation
// and benchmarking addresses where it saw something address-shaped (a
// firmware version among them) and pads a name it hides with x.
const SCRUBBED = /^(192\.0\.2|198\.51\.100|203\.0\.113|198\.1[89]\.\d+)\.\d+$|^[A-Za-z0-9]{1,3}x{3,}$/;

function mibOf(db) {
  const raw = JSON.parse(fs.readFileSync(path.join(ROOT, 'public', db), 'utf8'));
  const byOid = new Map();
  for (const row of raw.entries) if (!byOid.has(row[1])) byOid.set(row[1], row);
  return {
    // The deepest object that holds oid: [name, its oid], or null. When that
    // is a branch, not a scalar or a column (the MIB set does not define
    // the object the switch answered for), the object is the OID itself,
    // named from the branch: only that one instance is proven.
    holder(oid) {
      const parts = oid.split('.');
      while (parts.length) {
        const at = parts.join('.');
        const row = byOid.get(at);
        if (row && row[2]) return [row[0], at];
        if (row) return [row[0] + oid.slice(at.length), oid];
        parts.pop();
      }
      return null;
    },
    named(name) {
      const row = raw.entries.find((r) => r[0] === name);
      // (by name, for the evidence fields)
      return row ? row[1] : null;
    }
  };
}

function firstValue(varbinds, oid) {
  if (!oid) return null;
  const vb = varbinds.find((v) => v[0].startsWith(oid + '.'));
  const s = vb ? text(vb[2]).trim() : '';
  return s && !SCRUBBED.test(s) ? s : null;
}

function evidenceFor(name) {
  const rec = JSON.parse(fs.readFileSync(path.join(LIVE, name + '-agent.json'), 'utf8'));
  const vbs = rec.varbinds;
  const generic = mibOf('mib/oid-db.json');
  const sysDescr = firstValue(vbs, generic.named('sysDescr'));
  const model = firstValue(vbs, generic.named('rlPhdStackProductID')) ||
    firstValue(vbs, generic.named('entPhysicalModelName'));
  // A scrubbed recording may have lost its model number; its sysDescr still
  // names the line ("Catalyst 1300X Series ..."), longest label first.
  const product = products.detect([model, sysDescr]) || products.list()
    .sort((a, b) => b.label.length - a.label.length)
    .find((p) => sysDescr && sysDescr.indexOf(p.label + ' ') >= 0);
  if (!product) throw new Error(name + ': no product line matches its model or sysDescr');
  const mib = mibOf(product.db);
  const objects = new Map();
  const unnamed = [];
  for (const [oid] of vbs) {
    const h = mib.holder(oid);
    if (h) objects.set(h[1], h[0]); else unnamed.push(oid);
  }
  if (unnamed.length) throw new Error(name + ': ' + unnamed.length + ' OIDs have no MIB object, first ' + unnamed[0]);
  return {
    line: product.line,
    mib,
    varbinds: vbs,
    evidence: {
      recording: 'test/fixtures/live/' + name + '-agent.json',
      recordedAt: rec.recordedAt || null,
      model,
      firmware: firstValue(vbs, generic.named('entPhysicalSoftwareRev')) ||
        firstValue(vbs, generic.named('rndImage1Version')),
      varbinds: vbs.length
    },
    objects
  };
}

const oidCmp = (a, b) => {
  const x = a.split('.').map(Number), y = b.split('.').map(Number);
  for (let i = 0; i < Math.min(x.length, y.length); i++) if (x[i] !== y[i]) return x[i] - y[i];
  return x.length - y.length;
};

const under = (oid, base) => oid === base || oid.startsWith(base + '.');

// Where each read of the app's own collection starts, replayed against the
// recording: the OIDs a GET names and a GETNEXT or GETBULK starts from.
async function readsOf(r, name) {
  const starts = new Set();
  await replayAgent(r.varbinds, 'proven-' + name, {
    onRequest(key) {
      const args = JSON.parse(key.slice(key.indexOf(' ') + 1));
      for (const oid of args[0]) starts.add(oid);
    }
  });
  return starts;
}

async function derive() {
  const names = fs.readdirSync(LIVE).filter((f) => f.endsWith('-agent.json'))
    .map((f) => f.slice(0, -'-agent.json'.length)).sort();
  const lines = {};
  for (const name of names) {
    const r = evidenceFor(name);
    const l = lines[r.line] || (lines[r.line] = { evidence: [], objects: new Map(), reads: [] });
    l.evidence.push(r.evidence);
    for (const [oid, n] of r.objects) l.objects.set(oid, n);
    l.reads.push({ mib: r.mib, starts: await readsOf(r, name) });
  }
  // A read is proven when it starts at, under or above (a walk of the table
  // holding) an object a recording of the line answered. The rest are listed
  // as not proven: an empty table answers nothing, and a read added after the
  // recording has no answer in it. A new read the app makes shows up here.
  for (const line of Object.keys(lines)) {
    const l = lines[line];
    const proven = Array.from(l.objects.keys());
    l.notProven = new Map();
    for (const { mib, starts } of l.reads) {
      for (const oid of starts) {
        if (proven.some((b) => under(oid, b) || under(b, oid))) continue;
        const h = mib.holder(oid);
        if (!h) throw new Error(line + ': the app reads ' + oid + ', which has no MIB object');
        l.notProven.set(h[1], h[0]);
      }
    }
  }
  const out = {
    _about: 'For each product line: `objects`, the MIB objects a real switch of that line answered while the app read it, so reading them is proven safe there; `notProven`, the objects the app reads on that line that no recording holds an answer for (an empty table, or a read added after the recording); and `evidence`, the read-only recordings. Derived by scripts/proven-reads.js from test/fixtures/live and the app\'s own collection replayed against them; test/proven-reads.test.js checks that it is up to date and that no object here is one rules/never-read.json forbids (rules/README.md).',
    products: {}
  };
  for (const line of Object.keys(lines).sort()) {
    const l = lines[line];
    out.products[line] = {
      evidence: l.evidence,
      objects: Array.from(l.objects.keys()).sort(oidCmp).map((oid) => [l.objects.get(oid), oid]),
      notProven: Array.from(l.notProven.keys()).sort(oidCmp).map((oid) => [l.notProven.get(oid), oid])
    };
  }
  return out;
}

// One object a line: readable diffs, and an object found is a line added.
function serialise(o) {
  const lines = ['{', ' "_about": ' + JSON.stringify(o._about) + ',', ' "products": {'];
  const keys = Object.keys(o.products);
  keys.forEach((line, i) => {
    const p = o.products[line];
    lines.push('  ' + JSON.stringify(line) + ': {');
    lines.push('   "evidence": [');
    p.evidence.forEach((e, j) => lines.push('    ' + JSON.stringify(e) + (j < p.evidence.length - 1 ? ',' : '')));
    lines.push('   ],');
    for (const key of ['objects', 'notProven']) {
      lines.push('   ' + JSON.stringify(key) + ': [');
      p[key].forEach((x, j) => lines.push('    ' + JSON.stringify(x) + (j < p[key].length - 1 ? ',' : '')));
      lines.push('   ]' + (key === 'objects' ? ',' : ''));
    }
    lines.push('  }' + (i < keys.length - 1 ? ',' : ''));
  });
  lines.push(' }', '}', '');
  return lines.join('\n');
}

module.exports = { derive, serialise, FILE, oidCmp, under };

async function main() {
  const want = serialise(await derive());
  if (process.argv.includes('--check')) {
    const have = fs.existsSync(FILE) ? fs.readFileSync(FILE, 'utf8') : '';
    if (have !== want) { console.error('rules/proven-reads.json is out of date: run node scripts/proven-reads.js'); process.exit(1); }
    console.log('rules/proven-reads.json matches the recordings');
  } else {
    fs.writeFileSync(FILE, want);
    const o = JSON.parse(want);
    for (const [line, p] of Object.entries(o.products)) {
      console.log(line + ': ' + p.objects.length + ' objects proven, ' + p.notProven.length + ' read but not proven, from ' +
        p.evidence.map((e) => path.basename(e.recording)).join(', '));
    }
  }
}

if (require.main === module) main().catch((e) => { console.error(e.stack || e); process.exit(1); });
