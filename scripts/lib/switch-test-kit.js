'use strict';

/**
 * The pieces every supervised switch test shares: the log and PASS/FAIL
 * lines, the app's own routes on 127.0.0.1, raw reads straight from the
 * switch (exact type and bytes, so a before/after compare and a put-back are
 * exact), and the results file. Nothing here writes to the switch except
 * putBack, which sets values exactly as they were read.
 *
 *   const kit = createKit({ name: 'vlans', host, community, outDir });
 *   const server = await kit.startApp((app) => require('../routes/snmp')(app));
 *   ...
 *   kit.finish(server);                                  // exit 1 if a check failed
 *   kit.finish(server, { closing: 'RESTORED OK', ok: restored });
 *
 * Options: timeout and retries for the SNMP target (default 5000 ms, 1).
 * An empty name writes the results to switch-test-<address>.txt.
 */

const fs = require('fs');
const path = require('path');
const http = require('http');
const snmp = require('net-snmp');
const core = require('../../snmp-core');

function createKit(opts) {
  const { name, host, community, outDir } = opts;
  const target = { host, port: 161, version: '2c', community, timeout: opts.timeout || 5000, retries: opts.retries != null ? opts.retries : 1 };
  const lines = [];
  const results = [];

  // The community never reaches the screen or the results file, even inside an error.
  function say(msg) {
    const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + (community ? String(msg).split(community).join('<C>') : msg);
    lines.push(l);
    console.log(l);
  }
  function check(label, ok, detail) {
    results.push({ name: label, ok: !!ok, detail: detail || '' });
    say((ok ? 'PASS ' : 'FAIL ') + label + (detail ? ': ' + detail : ''));
    return !!ok;
  }
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));

  // The dashboard service on this PC polls the switch too, and an older one
  // does not hold its reads during a write. Stop (exit 3) while it answers
  // on port 3000, unless SBS_SERVICE_RUNNING_OK is set.
  async function refuseIfAppRunning(extra) {
    if (process.env.SBS_SERVICE_RUNNING_OK) return;
    const up = await new Promise((r) => {
      const req = http.get({ host: '127.0.0.1', port: 3000, path: '/', timeout: 1500 }, (res) => { res.resume(); r(true); });
      req.on('error', () => r(false));
      req.on('timeout', () => { req.destroy(); r(false); });
    });
    if (up) {
      console.error('The SBS Management Tool is running on this PC (port 3000). Stop it first' + (extra ? ' (' + extra + ')' : '') + ', then run this again.');
      process.exit(3);
    }
  }

  // The app's routes in this process. Its own INFO lines (and WARN lines,
  // with { hideWarnings: true }) stay in logs/app.log, off the screen.
  async function startApp(register, o) {
    if (process.env.SBS_TEST_SERVER === 'go') return startGo();
    const out = console.log;
    const quiet = o && o.hideWarnings ? /^\[[0-9T:.\-Z]+\] \[(INFO|WARN)\]/ : /^\[[0-9T:.\-Z]+\] \[INFO\]/;
    console.log = (...a) => { if (typeof a[0] === 'string' && quiet.test(a[0])) return; out(...a); };
    const app = require('../../web');
    register(app);
    const server = http.createServer(app);
    await new Promise((r) => server.listen(0, '127.0.0.1', r));
    const base = 'http://127.0.0.1:' + server.address().port;
    kit.base = base;
    kit.server = server;
    return server;
  }
  // SBS_TEST_SERVER=go (lab-run.js name@go): the Go server as the launcher
  // runs it, in a copy of the app, with node-server.js behind it for the
  // routes Go does not have; the requests are the test's own, so it is the
  // Go writes that reach the switch. Its collector is held off, so the
  // switch is read only when the test asks.
  async function startGo() {
    const goPilot = require('./go-pilot');
    const bin = process.env.SBS_GO_SERVER || goPilot.buildPilot();
    const dir = goPilot.installFolder([]);
    const port = 4400 + Math.floor(Math.random() * 400);
    // Node behind it keeps the trusted SSH keys in the file this test reads
    // (known-hosts.js), not in the copy's own.
    const knownHostsFile = process.env.SBS_KNOWN_HOSTS_FILE || path.join(__dirname, '..', '..', 'known-hosts.json');
    // TFTP on the port the switch uses (69, or TFTP_PORT), as installed: the
    // switch cannot be told another. A test with @go then leaves it to the app.
    const go = await goPilot.startServer(bin, [], dir, port, { SBS_NODE: process.execPath, COLLECT_INITIAL_DELAY_MS: '3600000',
      SBS_KNOWN_HOSTS_FILE: knownHostsFile, TFTP_PORT: process.env.TFTP_PORT || '' });
    for (let i = 0; i < 300; i++) {
      const up = await fetch('http://127.0.0.1:' + port + '/api/state').then((r) => r.ok).catch(() => false);
      if (up) break;
      await wait(200);
    }
    say('The Go server is in front (port ' + port + '), Node behind it');
    kit.base = 'http://127.0.0.1:' + port;
    const server = { close: () => go.stop().then(() => { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ } }) };
    kit.server = server;
    return server;
  }
  // POST to the app as a panel does: { target, ...body } -> { httpOk, status, ...reply }.
  async function post(p, body) {
    const r = await fetch(kit.base + p, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ target }, body || {})) });
    const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
    return Object.assign({ httpOk: r.ok, status: r.status }, b);
  }

  // ---- raw reads ----
  // A session on the target; its socket errors are reported by the request that hit them.
  const session = () => { const s = core.buildSnmpSession(target); s.on('error', () => {}); return s; };
  // [{ oid, type, value }] with value a Buffer or a number; a missing object has error set.
  const get = (oids) => new Promise((resolve, reject) => {
    const s = session();
    s.get(core.resolveOids(oids), (err, vbs) => {
      s.close();
      if (err) return reject(new Error('GET failed: ' + err.message));
      resolve(vbs.map((vb) => (snmp.isVarbindError(vb) ? { oid: vb.oid, type: null, value: null, error: snmp.varbindError(vb) } : { oid: vb.oid, type: vb.type, value: vb.value })));
    });
  });
  const walk = (oid) => new Promise((resolve, reject) => {
    const s = session();
    core.boundedWalk(s, core.resolveOids([oid])[0], { raw: true, maxRows: 4000 }, (err, rows) => {
      s.close();
      if (err) return reject(new Error('walk ' + oid + ' failed: ' + err.message));
      resolve(rows.map((vb) => ({ oid: vb.oid, type: vb.type, value: vb.value })));
    });
  });
  const enc = (v) => (v == null ? null : Buffer.isBuffer(v) ? 'hex:' + v.toString('hex') : String(v));
  const num = async (oid) => { const [r] = await get([oid]); return r.error ? null : Number(r.value); };
  const hex = async (oid) => { const [r] = await get([oid]); return r.error || !Buffer.isBuffer(r.value) ? null : r.value.toString('hex'); };
  const text = async (oid) => { const [r] = await get([oid]); return r.error ? null : Buffer.isBuffer(r.value) ? r.value.toString('latin1').replace(/\0+$/, '') : String(r.value); };

  // A snapshot of single objects and whole tables: { oid -> { type, value } }.
  async function snapshot(spec) {
    const out = {};
    if (spec.objects && spec.objects.length) {
      for (let i = 0; i < spec.objects.length; i += 20) {
        for (const r of await get(spec.objects.slice(i, i + 20))) if (!r.error) out[r.oid] = { type: r.type, value: r.value };
      }
    }
    for (const t of spec.tables || []) for (const r of await walk(t)) out[r.oid] = { type: r.type, value: r.value };
    return out;
  }
  const show = (v) => (v == null ? '(none)' : String(enc(v.value)).replace(/(00)+$/, '..').slice(0, 60));
  function differences(a, b) {
    const out = [];
    for (const k of new Set(Object.keys(a).concat(Object.keys(b)))) {
      if (!a[k] || !b[k] || enc(a[k].value) !== enc(b[k].value)) out.push(k + ': ' + show(a[k]) + ' -> ' + show(b[k]));
    }
    return out;
  }
  // Set objects back exactly as they were read (same type, same bytes), one
  // PDU each, in the order given. Returns the ones the switch refused.
  async function putBack(before, oids) {
    const refused = [];
    const s = session();
    try {
      for (const oid of oids) {
        const v = before[oid];
        if (!v) continue;
        const err = await new Promise((res) => s.set([{ oid, type: v.type, value: v.value }], (e, vbs) => {
          if (e) return res(e.message);
          const bad = (vbs || []).find((x) => snmp.isVarbindError(x));
          res(bad ? snmp.varbindError(bad) : null);
        }));
        if (err) refused.push(oid + ': ' + err);
      }
    } finally { s.close(); }
    return refused;
  }

  // The test VLAN, made when the switch does not have it (the lab switch
  // may not keep VLAN 999 between runs), as the VLANs page makes one: the
  // VLAN's bit set in the static VLAN-list bitmap (rldot1qVlanStaticList,
  // 1024 VLANs a column; dot1qVlanStaticRowStatus is refused). Resolves
  // { made, undo }; undo() clears the bit again when it was set here.
  async function ensureVlan(vlan) {
    const [vb] = await get(['1.3.6.1.2.1.17.7.1.4.3.1.5.' + vlan]);
    if (vb && !vb.error && vb.value != null) return { made: false, undo: async () => {} };
    const list = '1.3.6.1.4.1.9.6.1.101.48.69.1.' + (2 + Math.floor((vlan - 1) / 1024)) + '.0';
    const bit = (vlan - 1) % 1024;
    const flip = async (on) => {
      const [cur] = await get([list]);
      // Without the list as it is, writing one would drop every other VLAN.
      if (!cur || !Buffer.isBuffer(cur.value)) return [list + ': the VLAN list could not be read'];
      const b = Buffer.alloc(128);
      cur.value.copy(b);
      if (on) b[bit >> 3] |= 0x80 >> (bit & 7); else b[bit >> 3] &= ~(0x80 >> (bit & 7));
      return putBack({ [list]: { type: snmp.ObjectType.OctetString, value: b } }, [list]);
    };
    const refused = await flip(true);
    if (refused.length) throw new Error('VLAN ' + vlan + ' could not be made: ' + refused[0]);
    say('  made VLAN ' + vlan + ' for the test; it is removed at the end');
    return {
      made: true,
      undo: async () => {
        const r = await flip(false);
        say(r.length ? '  VLAN ' + vlan + ' could not be removed: ' + r[0] : '  removed VLAN ' + vlan + ', made for the test');
      }
    };
  }

  // The verdict, an optional closing line (RESTORED OK, NOT RESTORED, NOT
  // STARTED, ...), the note about startup, and the results file. The run
  // fails (exit 1) when a check failed or when opts.ok is false.
  const PUT_BACKS = 'Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these put-backs.';
  function finish(server, opts) {
    const o = opts || {};
    const failed = results.filter((r) => !r.ok).length;
    const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
    say(verdict);
    if (o.closing) say(o.closing);
    if (o.note !== null) say(o.note || PUT_BACKS);
    if (outDir) {
      fs.mkdirSync(outDir, { recursive: true });
      const tag = name && process.env.SBS_TEST_SERVER === 'go' ? name + '-go' : name;
      const file = path.join(outDir, 'switch-test-' + (tag ? tag + '-' : '') + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
      fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
      console.log('Wrote ' + file);
    }
    // The Go server's close is a promise: wait for it and Node behind it to stop.
    const closed = server ? server.close() : null;
    Promise.resolve(closed && closed.then ? closed : null).catch(() => {}).then(() =>
      setTimeout(() => process.exit(failed || o.ok === false ? 1 : 0), 200));
  }

  // Run one section; an exception is a FAIL of that section, never the end of the run.
  async function section(title, fn) {
    say('---- ' + title);
    try { await fn(); } catch (e) { check(title + ' ran to the end', false, e.message); }
  }

  const kit = { target, say, check, wait, refuseIfAppRunning, startApp, post, session, get, walk, ensureVlan, num, hex, text, enc, snapshot, differences, putBack, finish, section, results, lines };
  return kit;
}

// One bit of a PortList / VLAN-list bitmap: bit 1 is the top bit of byte 0.
function bitOf(hexStr, n) {
  const bit = n - 1, i = Math.floor(bit / 8);
  if (!hexStr || hexStr.length < i * 2 + 2) return false;
  return !!((parseInt(hexStr.substr(i * 2, 2), 16) >> (7 - (bit % 8))) & 1);
}

module.exports = { createKit, bitOf };
