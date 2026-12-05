'use strict';

/**
 * Live test of the Go pilot (go/, docs/GO-PILOT.md) on the lab switch: the
 * Node server and the pilot run side by side from one install folder, with
 * the switch saved in one vault (written as vault.js writes it), and the
 * same requests go to both. Every answer must match, bar what moves between
 * two reads of a live switch (counters, times, the probe's CPU and PoE
 * numbers). Read only: nothing is written to the switch.
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-go-pilot.js <address> [results folder]
 *
 * The pilot is built with `go build` unless SBS_GO_SERVER names a built one.
 * Last line: RESTORED OK (nothing was changed).
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const { createKit } = require('./lib/switch-test-kit');
const { assertLabHost } = require('./lib/lab-guard');
const { buildPilot, installFolder, startServer, requests, compareServers } = require('./lib/go-pilot');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-go-pilot.js <address> [results folder]');
  process.exit(2);
}
try { assertLabHost(host); } catch (e) { console.error(e.message); process.exit(2); }

/** The two values at the first difference, for the log. */
function valuesAt(d, x, y) {
  const at = (v) => d.replace(/ \(.*$/, '').split('/').slice(1).reduce((o, k) => (o == null ? o : o[k]), v);
  return ' (Node ' + JSON.stringify(at(x)) + ', Go ' + JSON.stringify(at(y)) + ')';
}

const kit = createKit({ name: 'go-pilot', host, community, outDir });
const { say, check } = kit;

(async () => {
  let node = null, go = null, dir = null;
  try {
    const bin = process.env.SBS_GO_SERVER || buildPilot();
    dir = installFolder([{ id: 'a1b2c3d4e5f60718', host, target: { host, port: 161, version: '2c', community }, interval: 3600 }]);
    say('Install folder with ' + host + ' saved; starting the Node server and the Go pilot in it');
    // The Node server's collector would read the whole switch at once, beside
    // the test's own requests: hold it off for the length of the test.
    node = await startServer(process.execPath, ['node-server.js'], dir, 4310, { COLLECT_INITIAL_DELAY_MS: '3600000' });
    // The Go server's collector likewise: both read the switch only when a
    // request asks (a Refresh, a trap re-read).
    go = await startServer(bin, [], dir, 4320, { COLLECT_INITIAL_DELAY_MS: '3600000' });
    check('both servers started from one install folder', true);

    // The saved community is filled in by each server from the vault: the
    // requests carry only the address.
    const list = requests(host).filter((r) => !r.offlineOnly);
    await compareServers(node.port, go.port, list, {
      live: true,
      onAnswer: (req, a, b, diff, took) => {
        const same = a.status === b.status && !diff.length;
        const rows = a.body && Array.isArray(a.body.results) ? ', ' + a.body.results.length + ' rows' : '';
        check(req.name + ': Go answers as Node does', same,
          (same ? 'status ' + a.status + rows
            : a.status !== b.status ? 'status Node ' + a.status + ', Go ' + b.status : diff.slice(0, 4).join(', ') + valuesAt(diff[0], a.body, b.body)) +
          '; Node ' + took.node + ' ms, Go ' + took.go + ' ms');
      }
    });
    // The probe must really have reached the switch.
    const ping = list.find((r) => r.name === 'ping');
    const { ask } = require('./lib/go-pilot');
    const p = await ask(go.port, ping);
    check('the Go pilot reaches the switch with the saved community', p.status === 200 && p.body.reachable === true,
      'reachable ' + (p.body && p.body.reachable) + ', uptime ' + (p.body && p.body.uptime));
  } catch (e) {
    check('the test ran to the end', false, e.message);
  } finally {
    if (node) await node.stop();
    if (go) await go.stop();
    if (dir) { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ } }
  }
  kit.finish(null, { closing: 'RESTORED OK', note: 'Read only: nothing was written to the switch.' });
})();
