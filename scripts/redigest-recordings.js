'use strict';

/**
 * Rewrites the expected digest of each recorded switch
 * (test/fixtures/live/*-agent.json) from what the app makes of it now, and
 * says which tables changed. Run it only after a change that is meant to
 * change what the app reads (a decoder, a new column), and read the list:
 * every table it names is one test/live-agent.test.js would otherwise fail.
 *
 *   node scripts/redigest-recordings.js
 */
process.env.SNMP_MAX_RPS = '100000';
const fs = require('fs');
const path = require('path');
const { replayAgent, digestOutputs } = require('./lib/replay');

const DIR = path.join(__dirname, '..', 'test', 'fixtures', 'live');

(async () => {
  for (const file of fs.readdirSync(DIR).filter((f) => f.endsWith('-agent.json')).sort()) {
    const full = path.join(DIR, file);
    const fx = JSON.parse(fs.readFileSync(full, 'utf8'));
    const digest = digestOutputs(await replayAgent(fx.varbinds, file.replace(/-agent\.json$/, '')));
    const changed = [];
    for (const part of ['health', 'modules', 'rows']) {
      for (const k of new Set([...Object.keys(fx.digest[part] || {}), ...Object.keys(digest[part])])) {
        if ((fx.digest[part] || {})[k] !== digest[part][k]) changed.push(part + '.' + k);
      }
    }
    if (!changed.length) { console.log(file + ': unchanged'); continue; }
    fx.digest = digest;
    // As the recordings are kept: one varbind a line, so a diff reads.
    const { varbinds, ...head } = fx;
    const text = JSON.stringify(head).replace(/\}$/, ',"varbinds":[\n')
      + varbinds.map((v) => JSON.stringify(v)).join(',\n') + ']}';
    fs.writeFileSync(full, text + (fs.readFileSync(full, 'utf8').endsWith('\n') ? '\n' : ''));
    console.log(file + ': ' + changed.join(', '));
  }
  process.exit(0);
})().catch((e) => { console.error(e); process.exit(1); });
