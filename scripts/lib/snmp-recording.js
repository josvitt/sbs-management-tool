'use strict';

/**
 * Recording a real switch, and serving the recording back as a switch.
 *
 * recordingSession(real) wraps a net-snmp session so every varbind the switch
 * answers with is kept (`store`), with a count of each kind of request.
 * recordedAgent(recording) serves such a recording as a switch: its
 * session() answers GET, GETNEXT and GETBULK in the order a real agent
 * would, and refuses every SET unless the agent is made writable. With
 * snmp-core's setSessionFactory, the app's own collection runs against it
 * unchanged (test/live-agent.test.js).
 *
 * In the recording file a Buffer is { "$buf": "<hex>" } and a 64-bit counter
 * is { "$bigint": "<n>" }, as in the other live fixtures.
 */

const snmp = require('net-snmp');
const { oidCompare } = require('../../snmp-core');

const enc = (v) => (Buffer.isBuffer(v) ? { $buf: v.toString('hex') }
  : (typeof v === 'bigint' ? { $bigint: v.toString() } : v));
const dec = (v) => (v && typeof v === 'object' && typeof v.$buf === 'string' ? Buffer.from(v.$buf, 'hex')
  : (v && typeof v === 'object' && typeof v.$bigint === 'string' ? BigInt(v.$bigint) : v));

// One request as a key: the method and everything it asked, bar the
// callback. The same key gets the same answer from the same switch state.
const requestKey = (method, args) => method + ' ' + JSON.stringify(args.slice(0, -1));

function recordingSession(real, rec) {
  rec.store = rec.store || new Map();
  rec.requests = rec.requests || { get: 0, getNext: 0, getBulk: 0 };
  const keep = (vbs) => {
    for (const vb of [].concat(...(vbs || []).map((x) => (Array.isArray(x) ? x : [x])))) {
      if (!vb || !vb.oid) continue;
      if (snmp.isVarbindError(vb)) continue;
      rec.store.set(vb.oid, [vb.oid, vb.type, enc(vb.value)]);
    }
  };
  for (const m of ['get', 'getNext', 'getBulk']) {
    const original = real[m].bind(real);
    real[m] = (...args) => {
      rec.requests[m]++;
      if (rec.asked) rec.asked.add(requestKey(m, args));
      const cb = args[args.length - 1];
      args[args.length - 1] = (err, vbs) => { if (!err) keep(vbs); cb(err, vbs); };
      return original(...args);
    };
  }
  real.set = (vbs, cb) => cb(new Error('The recorder never writes to the switch.'));
  return real;
}

function serialise(rec) {
  return Array.from(rec.store.values()).sort((a, b) => oidCompare(a[0], b[0]));
}

/**
 * A recorded switch as an agent: one store of varbinds that every session
 * made from it shares. session(counter) is a net-snmp session over it.
 *
 * Read-only by default: every SET is refused, as a recording is. With
 * { writable: true } a SET is carried out on the store the way an agent
 * would, so what the app writes it reads back (the browser tests,
 * test/e2e): a RowStatus of createAndGo or createAndWait stores the row as
 * active or notInService, destroy removes every column of that row, and an
 * object the MIB says is read-only is refused with NotWritable. Two hooks
 * stand in for what the switch decides itself: refuse(varbinds, agent)
 * returns an error to refuse a SET with (null to carry it out), and
 * afterSet(varbinds, agent) runs after each SET that was carried out (a
 * configuration save setting the saved flag). onRequest(key) hears every
 * read (requestKey). reset() puts the recording back, and varbinds() gives
 * the store as it is now, in the recording's form. get, put and remove
 * read and change one object, for a hook.
 */
function recordedAgent(varbinds, opts) {
  const o = opts || {};
  let store, sorted;
  const sets = [];
  const pos = (oid) => {
    // index of the first OID greater than oid (binary search)
    let lo = 0, hi = sorted.length;
    while (lo < hi) { const mid = (lo + hi) >> 1; if (oidCompare(sorted[mid], oid) <= 0) lo = mid + 1; else hi = mid; }
    return lo;
  };
  const put = (oid, type, value) => {
    if (!store.has(oid)) sorted.splice(pos(oid), 0, oid);
    store.set(oid, { oid, type, value });
  };
  const remove = (oid) => {
    if (!store.delete(oid)) return;
    const i = pos(oid) - 1;
    if (sorted[i] === oid) sorted.splice(i, 1);
  };
  const reset = () => {
    store = new Map();
    for (const [oid, type, value] of varbinds) store.set(oid, { oid, type, value: dec(value) });
    sorted = Array.from(store.keys()).sort(oidCompare);
    sets.length = 0;
  };
  reset();
  const after = (oid) => {
    const i = pos(oid);
    return i < sorted.length ? store.get(sorted[i]) : { oid, type: snmp.ObjectType.EndOfMibView, value: null };
  };

  // One SET on the store; throws as the switch's error status would.
  const write = (vbs) => {
    const mib = require('../../mibdb');
    const plan = vbs.map((vb) => ({ vb, at: mib.entryForOid(vb.oid) }));
    const ro = plan.find((x) => x.at && x.at.entry.access && !/w|c/.test(x.at.entry.access));
    if (ro) throw new Error('NotWritable: ' + ro.vb.oid);
    for (const { vb, at } of plan) {
      const isRowStatus = at && at.entry.syntax === 'RowStatus';
      if (isRowStatus && vb.value === 6) {
        const entry = at.entry.oid.replace(/\.\d+$/, '');
        const tail = '.' + at.index;
        for (const oid of sorted.filter((x) => x.startsWith(entry + '.') && x.endsWith(tail) &&
          x.slice(entry.length + 1, x.length - tail.length).indexOf('.') < 0)) remove(oid);
      } else if (isRowStatus && (vb.value === 4 || vb.value === 5)) {
        put(vb.oid, vb.type, vb.value === 4 ? 1 : 2);
      } else {
        put(vb.oid, vb.type, vb.value);
      }
    }
  };

  const agent = {
    sets,
    reset,
    varbinds: () => sorted.map((oid) => { const v = store.get(oid); return [oid, v.type, enc(v.value)]; }),
    get: (oid) => store.get(oid),
    put,
    remove,
    session(counter) {
      const count = (m) => { if (counter) counter[m] = (counter[m] || 0) + 1; };
      const listeners = {};
      const session = {
        on(ev, fn) { listeners[ev] = fn; return session; },
        close() {},
        get(oids, cb) {
          count('get');
          if (o.onRequest) o.onRequest(requestKey('get', [oids, cb]));
          setImmediate(() => cb(null, oids.map((oid) => store.get(oid) || { oid, type: snmp.ObjectType.NoSuchInstance, value: null })));
        },
        getNext(oids, cb) {
          count('getNext');
          if (o.onRequest) o.onRequest(requestKey('getNext', [oids, cb]));
          setImmediate(() => cb(null, oids.map((oid) => after(oid))));
        },
        getBulk(oids, nonRepeaters, maxRepetitions, cb) {
          count('getBulk');
          if (o.onRequest) o.onRequest(requestKey('getBulk', [oids, nonRepeaters, maxRepetitions, cb]));
          const out = [];
          for (let i = 0; i < nonRepeaters && i < oids.length; i++) out.push(after(oids[i]));
          for (let i = nonRepeaters; i < oids.length; i++) {
            const col = [];
            let cur = oids[i];
            for (let r = 0; r < maxRepetitions; r++) {
              const vb = after(cur);
              col.push(vb);
              if (vb.type === snmp.ObjectType.EndOfMibView) break;
              cur = vb.oid;
            }
            out.push(col);
          }
          setImmediate(() => cb(null, out));
        },
        // net-snmp's subtree(oid, [maxRepetitions], feed, done): every
        // object under oid, handed to feed in one batch.
        subtree(oid, maxRepetitions, feed, done) {
          if (typeof maxRepetitions === 'function') { done = feed; feed = maxRepetitions; }
          count('getBulk');
          const out = [];
          let cur = after(oid);
          while (cur.type !== snmp.ObjectType.EndOfMibView && cur.oid.startsWith(oid + '.')) { out.push(cur); cur = after(cur.oid); }
          setImmediate(() => { if (out.length) feed(out); done(null); });
        },
        set(vbs, cb) {
          count('set');
          if (!o.writable) return setImmediate(() => cb(new Error('The recorded switch is read-only.')));
          sets.push(vbs.map((vb) => ({ oid: vb.oid, type: vb.type, value: vb.value })));
          const refused = o.refuse && o.refuse(vbs, agent);
          if (refused) return setImmediate(() => cb(new Error(refused)));
          try { write(vbs); } catch (e) { return setImmediate(() => cb(e)); }
          if (o.afterSet) o.afterSet(vbs, agent);
          setImmediate(() => cb(null, vbs));
        }
      };
      return session;
    }
  };
  return agent;
}

module.exports = { recordingSession, serialise, recordedAgent, requestKey, enc, dec };
