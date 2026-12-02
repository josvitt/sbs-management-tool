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
 */

const fs = require('fs');
const path = require('path');
const http = require('http');
const snmp = require('net-snmp');
const core = require('../../snmp-core');

function createKit(opts) {
  const { name, host, community, outDir } = opts;
  const target = { host, port: 161, version: '2c', community, timeout: 5000, retries: 1 };
  const lines = [];
  const results = [];

  function say(msg) {
    const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + msg;
    lines.push(l);
    console.log(l);
  }
  function check(label, ok, detail) {
    results.push({ name: label, ok: !!ok, detail: detail || '' });
    say((ok ? 'PASS ' : 'FAIL ') + label + (detail ? ': ' + detail : ''));
    return !!ok;
  }
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));

  // The app's routes in this process. Its own INFO lines stay in logs/app.log.
  async function startApp(register) {
    const out = console.log;
    console.log = (...a) => { if (typeof a[0] === 'string' && /^\[[0-9T:.\-Z]+\] \[INFO\]/.test(a[0])) return; out(...a); };
    const app = require('../../web');
    register(app);
    const server = http.createServer(app);
    await new Promise((r) => server.listen(0, '127.0.0.1', r));
    const base = 'http://127.0.0.1:' + server.address().port;
    kit.base = base;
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

  function finish(server) {
    const failed = results.filter((r) => !r.ok).length;
    const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
    say(verdict);
    say('Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these put-backs.');
    if (outDir) {
      fs.mkdirSync(outDir, { recursive: true });
      const file = path.join(outDir, 'switch-test-' + name + '-' + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
      fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
      console.log('Wrote ' + file);
    }
    if (server) server.close();
    setTimeout(() => process.exit(failed ? 1 : 0), 200);
  }

  // Run one section; an exception is a FAIL of that section, never the end of the run.
  async function section(title, fn) {
    say('---- ' + title);
    try { await fn(); } catch (e) { check(title + ' ran to the end', false, e.message); }
  }

  const kit = { target, say, check, wait, startApp, post, get, walk, num, hex, text, enc, snapshot, differences, putBack, finish, section, results, lines };
  return kit;
}

// One bit of a PortList / VLAN-list bitmap: bit 1 is the top bit of byte 0.
function bitOf(hexStr, n) {
  const bit = n - 1, i = Math.floor(bit / 8);
  if (!hexStr || hexStr.length < i * 2 + 2) return false;
  return !!((parseInt(hexStr.substr(i * 2, 2), 16) >> (7 - (bit % 8))) & 1);
}

module.exports = { createKit, bitOf };
