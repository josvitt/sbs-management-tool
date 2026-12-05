// @ts-check
'use strict';

/**
 * Write helpers shared by the switch modules that encode SNMP row writes
 * (switch-ipv6.js, switch-qos.js): a SET that rejects on any varbind error,
 * single-value GETs, and tryForms, which tries the ways of making a change
 * in turn (docs/MODULE-STANDARD.md rule 6), and the checks of a VLAN id or
 * ifIndex from the browser. Nothing here saves the configuration.
 */

const snmp = require('net-snmp');

function setVarbinds(session, varbinds) {
  return new Promise((resolve, reject) => {
    session.set(varbinds, (error, result) => {
      if (error) return reject(error);
      const bad = (result || []).find((vb) => snmp.isVarbindError(vb));
      if (bad) return reject(new Error(snmp.varbindError(bad)));
      resolve(result);
    });
  });
}
const OT = snmp.ObjectType;
const I = (oid, value) => ({ oid, type: OT.Integer, value });
const G = (oid, value) => ({ oid, type: OT.Gauge, value });
const OCT = (oid, value) => ({ oid, type: OT.OctetString, value });
const ROW = { active: 1, notInService: 2, createAndGo: 4, createAndWait: 5, destroy: 6 };

/**
 * A string as a table index that is not IMPLIED: its length, then each
 * byte ("cap" -> "3.99.97.112"). The capture points, the management access
 * lists and the traceroute owner and test name are indexed this way.
 */
function nameIndex(str) {
  const b = Buffer.from(String(str), 'utf8');
  return [b.length].concat(Array.from(b)).join('.');
}

/**
 * Try the ways of making a change in turn until one reads back: forms is
 * [[name, [pdu, ...]], ...]. A form that fails is undone before the next:
 * undo is one PDU, or a function for an undo that takes more than one.
 * Resolves { via, refused }; when every form fails, the error names each one
 * and what the switch said.
 *
 * opts.readBackAfterRefusal: the switch is known to refuse a SET it has in
 * fact carried out (the local user table answers CommitFailed to a create
 * and a password change that both take, docs/SWITCH-NOTES.md). The read-back
 * then decides, not the answer: a refused form that reads back is taken, and
 * `answered` carries what the switch said.
 */
async function tryForms(session, forms, readsBack, undo, opts) {
  const refused = [];
  const trustReadBack = !!(opts && opts.readBackAfterRefusal);
  for (const [name, steps] of forms) {
    try {
      let answered = null;
      for (const step of steps) {
        try { await setVarbinds(session, step); }
        catch (e) { if (!trustReadBack) throw e; answered = e.message; break; }
      }
      if (!(await readsBack())) throw new Error(answered || 'the change does not read back');
      return answered ? { via: name, refused, answered } : { via: name, refused };
    } catch (e) {
      refused.push(name + ': ' + e.message);
      if (typeof undo === 'function') await Promise.resolve().then(undo).catch(() => {});
      else if (undo && undo.length) await setVarbinds(session, undo).catch(() => {});
    }
  }
  throw new Error('The switch refused every form (' + refused.join('; ') + ').');
}

async function getOne(session, oid) {
  const vbs = await new Promise((resolve, reject) => session.get([oid], (e, v) => (e ? reject(e) : resolve(v)))).catch(() => null);
  const vb = vbs && vbs[0];
  return vb && !snmp.isVarbindError(vb) ? vb : null;
}
async function getInt(session, oid) {
  const vb = await getOne(session, oid);
  return vb ? Number(vb.value) : null;
}
async function getBytes(session, oid) {
  const vb = await getOne(session, oid);
  return vb && Buffer.isBuffer(vb.value) ? vb.value : null;
}
async function rowStatusIs(session, oid, want) {
  return (await getInt(session, oid)) === want;
}

/** A VLAN id from the browser: a whole number 1 to 4094. */
function checkVlan(vlan) {
  const n = Number(vlan);
  if (!Number.isInteger(n) || n < 1 || n > 4094) throw new Error('vlan must be 1 to 4094.');
  return n;
}

/**
 * An ifIndex from the browser. `frontPanel` limits it to the switch's
 * front-panel ports (below 1000: port channels and VLANs sit above).
 */
function checkIfIndex(ifIndex, { frontPanel = false } = {}) {
  const n = Number(ifIndex);
  if (frontPanel) {
    if (!Number.isInteger(n) || n < 1 || n >= 1000) throw new Error('ifIndex must be a front-panel port.');
  } else if (!Number.isInteger(n) || n < 1) {
    throw new Error('ifIndex must be an interface number.');
  }
  return n;
}

module.exports = { setVarbinds, tryForms, getInt, getBytes, rowStatusIs, nameIndex, checkVlan, checkIfIndex, I, G, OCT, ROW, OT };
