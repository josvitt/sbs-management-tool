'use strict';

/**
 * Read helpers shared by the switch settings modules (switch-ports.js,
 * switch-security.js, switch-stp.js, switch-system.js, switch-maint.js,
 * switch-ipv6.js): one GET, a named map of scalars, a bounded subtree walk,
 * and the value converters for a varbind that may be missing. The write side
 * is snmp-write.js. Nothing here writes to the switch.
 */

const snmp = require('net-snmp');

/** One GET of `oids`; resolves the varbinds as the switch sent them. */
function getChunk(session, oids) {
  return new Promise((resolve, reject) => {
    session.get(oids, (error, varbinds) => (error ? reject(error) : resolve(varbinds)));
  });
}

/**
 * GET a map of name -> oid; resolves name -> value, undefined where the
 * switch has no such object. `chunk` caps the OIDs in one GET (default: all
 * in one).
 */
async function getScalars(session, map, chunk) {
  const names = Object.keys(map);
  const size = chunk || names.length || 1;
  const out = {};
  for (let i = 0; i < names.length; i += size) {
    const part = names.slice(i, i + size);
    const vbs = await getChunk(session, part.map((n) => map[n]));
    part.forEach((n, k) => { const vb = vbs[k]; out[n] = (!vb || snmp.isVarbindError(vb)) ? undefined : vb.value; });
  }
  return out;
}

/** Walk one subtree, bounded (collection.boundedWalkPromise); only rows under `base`. */
async function walkSubtree(session, base, opts) {
  const { boundedWalkPromise } = require('./collection');   // lazy: collection requires the switch modules' callers
  const o = opts || {};
  const rows = await boundedWalkPromise(session, base, o.mode || 'getbulk', { maxRows: o.maxRows || 400 });
  return rows.filter((vb) => !snmp.isVarbindError(vb) && String(vb.oid).indexOf(base + '.') === 0);
}

/** A number, or null when the switch did not answer. */
const num = (v) => (v == null ? null : Number(v));
/** A TruthValue (1 true, 2 false), or null when not answered. */
const truth = (v) => (v == null ? null : Number(v) === 1);
/** An OctetString as text, without trailing NULs or spaces. */
const text = (v) => (Buffer.isBuffer(v) ? v.toString('utf8') : (v == null ? '' : String(v))).replace(/\0+$/, '').trim();

module.exports = { getChunk, getScalars, walkSubtree, num, truth, text };
