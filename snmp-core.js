// @ts-check
'use strict';

/**
 * SNMP primitives shared by every route and the collector: building a
 * session, the ONE bounded walk, the ONE SET converter, value formatting,
 * and the response watchdog. Moved verbatim out of server.js.
 */

const net = require('net');
const snmp = require('net-snmp');
const log = require('./logger');
const mib = require('./mibdb');
const traps = require('./traps');
const v3crypto = require('./snmp-crypto');

// net-snmp's ObjectType by name ('OctetString' -> 4); its type declaration
// only allows the reverse lookup.
const TYPE_BY_NAME = /** @type {Record<string, number>} */ (/** @type {unknown} */ (snmp.ObjectType));

/**
 * The SNMP layer's shapes. These are the ones a port of this layer has to
 * keep: the browser and the API send targets and varbinds in them, and the
 * API contract (api/openapi.json) answers with described varbinds.
 *
 * @typedef {object} SnmpV3
 * @property {string} username
 * @property {string} [authProtocol] none | md5 | sha (sha1) | sha224 | sha256 | sha384 | sha512
 * @property {string} [authKey] secret
 * @property {string} [privProtocol] none | des | aes128 (aes) | aes192 (aes192r) | aes192b | aes256 (aes256r) | aes256b
 * @property {string} [privKey] secret
 * @property {string} [level] noAuthNoPriv | authNoPriv | authPriv, when the protocols are not given
 *
 * @typedef {object} SnmpTarget A switch as SNMP reaches it.
 * @property {string} host
 * @property {number} [port] 161 when not given
 * @property {'1' | '2c' | '3'} [version] '2c' when not given
 * @property {string} [community] secret; v1 and v2c
 * @property {SnmpV3} [v3] v3 only
 * @property {number} [retries] 0..5, 1 when not given
 * @property {number} [timeout] milliseconds, 100..30000, 3000 when not given
 * @property {string} [ref] the saved switch whose secrets fill in missing ones (credentials.js)
 *
 * @typedef {object} JsonVarbind A value to SET, as the API takes it.
 * @property {string} oid numeric, or a MIB name with any index ("sysName.0")
 * @property {string} type a net-snmp ObjectType name: Integer, OctetString, Gauge, ...
 * @property {*} [value]
 * @property {string} [valueHex] an OctetString's bytes as hex, instead of value
 *
 * @typedef {object} DescribedVarbind A value read, as the API answers it.
 * @property {string} oid
 * @property {string} type the ObjectType name
 * @property {*} value
 * @property {string} display
 * @property {string} [decoded] what an OCTET STRING's bytes mean, by its MIB type
 * @property {string} [name] MIB name with the index
 * @property {string} [column] MIB name
 * @property {string} [index]
 * @property {string} [description]
 * @property {string} [units]
 *
 * @typedef {object} WalkOptions
 * @property {number} [maxRows] per column
 * @property {number} [maxOidLength]
 * @property {number} [maxRepetitions]
 * @property {'bulk' | 'next'} [mode]
 * @property {boolean} [raw] untouched net-snmp varbinds instead of described ones
 *
 * @typedef {(error: Error | null, rows: Array<*>, truncated: string | null) => void} WalkDone
 */

// -----------------------------------------------------------------
// SNMP
// -----------------------------------------------------------------
// SNMP is a stateless, connectionless (UDP) request/response protocol,
// unlike the SSH terminal above -- there's no persistent "session" to
// maintain across requests, so each API call opens a short-lived
// net-snmp session, performs one operation, and closes it. No SNMP
// content (query results) is ever written to disk here either; the
// frontend holds results in memory and the user can export them the
// same on-demand way as SSH output.

// The rlCopyFinished trap OID. Any rlCopyTable operation (config save, capture
// -> flash, ...) emits it on completion, so every copy call site wires the same
// event-driven waiter through this one helper rather than repeating the OID.
const RL_COPY_FINISHED_OID = '1.3.6.1.4.1.9.6.1.101.0.180';
function copyFinishedWaiter(host, timeoutMs) {
  return () => traps.waitForTrap({ source: host, oid: RL_COPY_FINISHED_OID, timeoutMs: timeoutMs || 600000 }).promise;
}

// The ONE derivation of an SNMPv3 target's methods and security level, used
// to build the session and to judge whether it encrypts (keyTransportWarning),
// so the two can never disagree. An explicit method wins; an older saved
// target that only carries `level` gets the defaults it always got.
function v3SecurityOf(v3) {
  const authName = v3.authProtocol === undefined ? (v3.level === 'noAuthNoPriv' ? 'none' : 'sha') : v3.authProtocol;
  const privName = v3.privProtocol === undefined ? (v3.level === 'authPriv' ? 'aes128' : 'none') : v3.privProtocol;
  return { authName, privName, level: v3crypto.securityLevelFor(authName, privName) };
}

// ---------------------------------------------------------------
// Per-switch request limiter (MODULE-STANDARD §B5a)
// ---------------------------------------------------------------
// The ~100 pps budget is a property of the SWITCH, not of one walk: two walks,
// a panel load and the 30 s probe all land on the same CPU. The old guard was
// a pace *between* the requests of one walk, so the first request of every
// walk (every column is a walk) went out at once and a run of small tables
// burst well past the budget. Every session built here now sends through one
// spacing gate per host:port, shared by every session to that switch, so no
// mix of walks, GETs and SETs can exceed SNMP_MAX_RPS requests a second.
const MAX_REQUESTS_PER_SEC = Number(process.env.SNMP_MAX_RPS) || 100;
const nextSendAt = new Map();          // host:port -> earliest time the next request may go
const sentCount = new Map();           // host:port -> requests sent through the gate since start

// Requests sent to one switch since the app started, by every session
// (collection, panels, writes, the probe). The collector takes the difference
// across a full read to say what that read cost.
function requestsSent(host, port) { return sentCount.get(host + ':' + (port || 161)) || 0; }
const writeListeners = [];             // fn(host, varbinds), told after every successful SET

// Register a listener for successful SNMP writes: fn(host, varbinds), the
// varbinds as they were sent. The collector uses it to read back what was
// written and to re-read its settings tables on the next full collection.
function onSwitchWrite(fn) { if (typeof fn === 'function') writeListeners.push(fn); }

// Tables a SET starts a test in rather than changes a setting: a ping, a
// traceroute or a cable test run from the switch. Their rows are not
// configuration, so a SET made only of them tells no write listener: the
// collector neither re-reads the settings nor reads the test rows back.
const TEST_TABLES = [
  '1.3.6.1.4.1.9.6.1.101.35.4.',      // rsPingMIB (rsPingTable, rsPingInetTable)
  '1.3.6.1.2.1.80.1.',                // DISMAN-PING-MIB
  '1.3.6.1.2.1.81.1.',                // DISMAN-TRACEROUTE-MIB
  '1.3.6.1.4.1.9.6.1.101.90.1.1.1.1.' // rlPhyTestSetType (cable test)
];
const startsATest = (varbinds) => varbinds.length > 0
  && varbinds.every((vb) => vb && TEST_TABLES.some((t) => String(vb.oid).startsWith(t)));

// ---------------------------------------------------------------
// Objects no request ever reads (docs/SWITCH-NOTES.md)
// ---------------------------------------------------------------
// Reading these has crashed a switch. The guard sits in the gate below, so
// it covers every path to a switch: the app's own reads, a write's
// read-back, and the MIB explorer's GET and walk.
//   - A GET that names one is refused before anything is sent.
//   - A GETNEXT or GETBULK that starts in [skipFrom, resumeAt) starts at
//     resumeAt instead, so the rows from skipFrom up to resumeAt (the
//     dangerous column among them) are never asked for.
//   - A GETBULK that starts under `near` and before skipFrom asks for one
//     row a column: with more, the switch works out the rows that follow,
//     however few rows the table has, and an empty table lets them run on
//     into the dangerous column. One row at a time, a walk meets skipFrom
//     first and is moved past.
// The rules, and why each object is on the list, are data:
// rules/never-read.json (rules/README.md says what each field means).
const NEVER_READ = require('./rules/never-read.json').rules;
const under = (oid, base) => oid === base || oid.startsWith(base + '.');

/** The NEVER_READ entry a GET of these OIDs would read, or null. */
function neverReadHit(oids) {
  const list = (Array.isArray(oids) ? oids : [oids]).map(String);
  return NEVER_READ.find((r) => list.some((o) => under(o, r.column))) || null;
}

/** Where a GETNEXT or GETBULK asked from `oid` starts instead (itself unless it is in a skipped range). */
function neverReadNext(oid) {
  const o = String(oid);
  for (const r of NEVER_READ) {
    if (oidCompare(o, r.skipFrom) >= 0 && oidCompare(o, r.resumeAt) < 0) return r.resumeAt;
  }
  return o;
}

/** True when a GETBULK from `oid` could run on into a NEVER_READ column. */
function neverReadNear(oid) {
  const o = String(oid);
  return NEVER_READ.some((r) => under(o, r.near) && oidCompare(o, r.skipFrom) < 0);
}

/**
 * A request's arguments with the NEVER_READ rules applied, or an Error for a
 * GET that names one of them. args are as net-snmp takes them, callback last.
 */
function guardRequest(method, args) {
  if (method === 'get') {
    const hit = neverReadHit(args[0]);
    return hit ? new Error('The app never reads ' + hit.name + ': reading it has crashed a switch (docs/SWITCH-NOTES.md).') : args;
  }
  if (method !== 'getNext' && method !== 'getBulk') return args;
  const out = args.slice();
  if (Array.isArray(out[0])) out[0] = out[0].map(neverReadNext);
  if (method === 'getBulk' && Array.isArray(out[0]) && out[0].some(neverReadNear)) {
    // getBulk(oids, [nonRepeaters, [maxRepetitions,]] callback)
    const cb = out[out.length - 1];
    const nonRepeaters = typeof out[1] === 'number' ? out[1] : 0;
    return [out[0], nonRepeaters, 1, cb];
  }
  return out;
}

// Why the switch refused a SET, in its own words (CISCOSB-tuning
// rsDiagnosticsTable V.29.4.1, index: the refused request's id; the row at
// 0xFFFFFFFF is the last request refused): .1 RequestId, .2 Code, .4 Text.
// On .253 (4.1.9.92, 4 Dec 2026) the row at 0xFFFFFFFF read 938680, 6,
// "Protocol is not enabled on the interface." After a SET the switch refuses
// with an error status, one GET of that row adds the text to the error
// (`error.switchSays`, and to the message). A request id already reported
// for this switch is not reported again, so a refusal the switch kept no
// text for never borrows an older one's; the first SET to a switch reads
// the id it holds first, so one from before the app started is not either.
const DIAG_LAST = ['1.3.6.1.4.1.9.6.1.101.29.4.1.1.4294967295', '1.3.6.1.4.1.9.6.1.101.29.4.1.4.4294967295'];
const lastDiagId = new Map();          // host:port -> the last refusal id reported
/** @returns {Promise<void>} */
function withSwitchReason(session, key, error) {
  return new Promise(/** @param {(value?: void) => void} resolve */ (resolve) => {
    try {
      session.get(DIAG_LAST, (e, vbs) => {
        try {
          const [idVb, textVb] = vbs || [];
          if (!e && idVb && textVb && !snmp.isVarbindError(idVb) && !snmp.isVarbindError(textVb)) {
            const id = String(idVb.value);
            const said = (Buffer.isBuffer(textVb.value) ? textVb.value.toString('utf8') : String(textVb.value || '')).replace(/\0+$/, '').trim();
            if (said && lastDiagId.get(key) !== id) {
              lastDiagId.set(key, id);
              error.switchSays = said;
              error.message = error.message + ' The switch says: \u201c' + said + '\u201d';
            }
          }
        } catch (_) { /* the reason is extra; the refusal stands either way */ }
        resolve();
      });
    } catch (_) { resolve(); }
  });
}

function limitRequests(session, host, port) {
  const key = host + ':' + (port || 161);
  const gap = 1000 / MAX_REQUESTS_PER_SEC;
  for (const method of ['get', 'getNext', 'getBulk', 'set']) {
    const original = session[method];
    if (typeof original !== 'function') continue;
    session[method] = function limited(...given) {
      const args = guardRequest(method, given);
      if (args instanceof Error) {
        const cb = given[given.length - 1];
        if (typeof cb === 'function') setImmediate(() => cb(args));
        return;
      }
      const last = args.length - 1;
      // Before the first SET to a switch, note the id of the refusal it
      // already holds, so a refusal from before this app started is never
      // taken for the reason of this one.
      if (method === 'set' && !lastDiagId.has(key) && typeof session.get === 'function') {
        lastDiagId.set(key, null);
        return session.get([DIAG_LAST[0]], (e, vbs) => {
          const vb = vbs && vbs[0];
          if (!e && vb && !snmp.isVarbindError(vb) && lastDiagId.get(key) == null) lastDiagId.set(key, String(vb.value));
          limited(...args);
        });
      }
      if (method === 'set' && typeof args[last] === 'function') {
        const cb = args[last];
        const sent = Array.isArray(args[0]) ? args[0] : [];
        args[last] = (error, varbinds) => {
          if (!error && !startsATest(sent)) for (const fn of writeListeners) { try { fn(host, sent); } catch (e) { /* a listener never breaks a write */ } }
          if (error && error.status > 0 && typeof session.get === 'function') return withSwitchReason(session, key, error).then(() => cb(error, varbinds));
          cb(error, varbinds);
        };
      }
      sentCount.set(key, (sentCount.get(key) || 0) + 1);
      const now = Date.now();
      const at = Math.max(now, nextSendAt.get(key) || 0);
      nextSendAt.set(key, at + gap);
      const send = () => {
        try { original.apply(session, args); } catch (e) {
          // A session closed while this request waited its turn: answer the
          // caller rather than leaving its callback pending.
          if (typeof args[last] === 'function') args[last](e);
        }
      };
      if (at <= now) send(); else setTimeout(send, at - now);
    };
  }
  return session;
}

// A stand-in for the net-snmp session, for recording a real switch
// (scripts/record-switch.js wraps the real session) and for replaying one
// offline (test/fake-agent.js answers from the recording). factory(target,
// buildReal) returns the session to use. null restores the normal path.
/** @type {((target: SnmpTarget, buildReal: () => *) => *) | null} */
let sessionFactory = null;
/**
 * Replace how sessions are made (tests and recordings): fn(target, buildReal)
 * returns a session; null puts the real one back.
 * @param {((target: SnmpTarget, buildReal: () => *) => *) | null} fn
 */
function setSessionFactory(fn) { sessionFactory = typeof fn === 'function' ? fn : null; }

/**
 * A session to one switch, behind its request gate (pacing and NEVER_READ).
 * @param {SnmpTarget} target
 */
function buildSnmpSession(target) {
  const raw = sessionFactory ? sessionFactory(target, () => buildRawSession(target)) : buildRawSession(target);
  return limitRequests(raw, target.host, target.port);
}

function clampInt(v, lo, hi, dflt) {
  const n = Number(v);
  if (v === undefined || v === null || v === '' || !Number.isFinite(n)) return dflt;
  return Math.min(hi, Math.max(lo, Math.round(n)));
}

function buildRawSession(target) {
  const { host, port, version, community, v3 } = target;
  const commonOptions = {
    port: port || 161,
    // A caller that knows it wants a quick answer (the reachability
    // probe) can say so rather than waiting on the collection defaults.
    // Both can arrive from the browser, so they are kept in a sane range:
    // a huge timeout or retry count would hold a request (and the switch's
    // request budget) for minutes.
    retries: clampInt(target.retries, 0, 5, 1),
    timeout: clampInt(target.timeout, 100, 30000, 3000)
  };

  if (version === '3') {
    if (!v3 || !v3.username) {
      throw new Error('SNMPv3 requires a username.');
    }
    // The security level is derived from the two method choices rather
    // than asked for separately -- "authPriv with privacy None" is a
    // contradiction the user should never have to resolve.
    const { authName, privName, level } = v3SecurityOf(v3);

    const user = { name: v3.username, level: snmp.SecurityLevel[level] };
    if (level !== 'noAuthNoPriv') {
      user.authProtocol = v3crypto.resolveAuth(authName);
      user.authKey = v3.authKey;
      if (!user.authKey) throw new Error('An authentication password is required for ' + authName.toUpperCase() + '.');
    }
    if (level === 'authPriv') {
      user.privProtocol = v3crypto.resolvePriv(privName);
      user.privKey = v3.privKey;
      if (!user.privKey) throw new Error('A privacy password is required when privacy is enabled.');
    }
    return snmp.createV3Session(host, user, commonOptions);
  }

  const snmpVersion = version === '1' ? snmp.Version1 : snmp.Version2c;
  return snmp.createSession(host, community || 'public', { ...commonOptions, version: snmpVersion });
}

// Every OID that comes in from the UI or the API may be either a numeric
// OID or a MIB name from the C1200/C1300 set ("sysName", "sysName.0",
// "rlPethPsePortPowerLimit.1.5"). Resolve them all up front so a typo in a
// name is reported clearly instead of being sent to the switch as garbage.
/**
 * @param {string[]} list numeric OIDs or MIB names
 * @returns {string[]} numeric OIDs; throws (userFacing) on an unknown name
 */
function resolveOids(list) {
  return list.map((o) => {
    try {
      return mib.resolveOid(o);
    } catch (e) {
      throw Object.assign(new Error(e.message), { userFacing: true });
    }
  });
}

// Attach the MIB name to each returned varbind so the UI can show
// "ifDescr.3" next to 1.3.6.1.2.1.2.2.1.2.3.
function annotate(result) {
  const name = mib.describeOid(result.oid);
  return name ? { ...result, name } : result;
}

// ---------------------------------------------------------------
// Bounded walk
// ---------------------------------------------------------------
// net-snmp's session.walk() issues GETBULK with maxRepetitions for v2c/v3.
// At the end of a subtree the agent still has to compute the remaining
// repetitions, so it keeps producing lexicographic successors *past* the
// requested subtree -- wandering into unrelated variables. On Catalyst
// 1200/1300 firmware that can make the switch log
//   %SNMP-D-MAXOIDSINKEYREACHED: too many oids in key for variable NN
// when a successor lands on an object whose instance key is longer than
// its handler accepts.
//
// This implementation keeps the same GETBULK speed but enforces the
// subtree boundary in our own code: results outside the base OID are
// discarded and the walk stops immediately rather than requesting more.
// 'next' mode drops to one-at-a-time GETNEXT, which never speculates
// beyond the boundary at all -- slower, but the safest option for
// firmware that complains.

const WALK_DEFAULTS = {
  maxRepetitions: 10,   // deliberately below net-snmp's default of 20
  maxRows: 10000,       // stop runaway walks
  maxOidLength: 128,    // sub-identifier sanity guard
  // Milliseconds to wait between consecutive GETBULK/GETNEXT requests in a
  // single walk. Before the per-switch gate (limitRequests, MODULE-STANDARD
  // §B5a) this 20 ms pause was what kept a collection near ~100 pps. The gate
  // now enforces SNMP_MAX_RPS for every request to a switch, whatever sends
  // it, so the pause only slowed each walk below the budget: a walk went at
  // the switch's reply time PLUS 20 ms, and the settings read (one walk after
  // another over one session) ran at well under half the budget. Default 0:
  // the gate alone sets the pace. SNMP_PACE_MS still adds a pause for a
  // switch that needs gentler traffic than the gate allows.
  paceMs: Number(process.env.SNMP_PACE_MS) > 0 ? Number(process.env.SNMP_PACE_MS) : 0,
  // A safety net per request, the same one snmpResponder gives GET and SET:
  // net-snmp normally answers or times out on its own, but a reply that fails
  // to parse can leave a callback pending forever. Without this a stuck walk
  // hangs its HTTP request and, in the collector, leaves that switch marked
  // in-flight so it is never polled again until a restart. It bounds ONE
  // request, not the whole walk, so a long legitimate walk is unaffected.
  stepWatchdogMs: Number(process.env.SNMP_STEP_WATCHDOG_MS) || 12000,
  // Varbinds asked for per GETBULK when several columns are walked together
  // (shared by the open columns). A reply the switch says is too big halves it.
  maxVarbinds: Number(process.env.SNMP_BULK_VARBINDS) || 40
};

function isWithinSubtree(base, oid) {
  if (oid === base) return true;
  return oid.startsWith(base + '.');
}

// Lexicographic OID comparison, so we can detect an agent that fails to
// advance (which would otherwise loop forever).
/**
 * @param {string} a
 * @param {string} b
 * @returns {-1 | 0 | 1}
 */
function oidCompare(a, b) {
  const x = a.split('.').map(Number);
  const y = b.split('.').map(Number);
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const xi = x[i] === undefined ? -1 : x[i];
    const yi = y[i] === undefined ? -1 : y[i];
    if (xi !== yi) return xi < yi ? -1 : 1;
  }
  return 0;
}

// The ONE walk. `raw: true` returns untouched net-snmp varbinds
// ({ oid, value, type }) for callers that decode values themselves
// (snmp-config) and skips per-varbind errors; otherwise rows are described
// for the UI. onDone fires exactly once.
//
// `baseOid` may be an ARRAY of column OIDs. Over GETBULK they are then walked
// together: each request carries every column still open, so a seven-column
// table costs one stream of requests instead of seven. The subtree boundary is
// enforced per column exactly as for one OID (a column stops at the first
// varbind outside its own subtree), maxRows applies per column, and results
// come back column after column, the order separate walks gave. A column that
// ends drops out of the next request. If the switch rejects a combined request
// (an error status, not a timeout), the open columns are walked one at a time
// from the start so one awkward column cannot hide the others. Without GETBULK
// (SNMPv1 or 'next' mode) the columns are walked one after another.
/**
 * @param {*} session
 * @param {string | string[]} baseOid one subtree, or columns walked together
 * @param {WalkOptions | null | undefined} options
 * @param {WalkDone} onDone
 */
function boundedWalk(session, baseOid, options, onDone) {
  const opts = Object.assign({}, WALK_DEFAULTS, options || {});
  const useBulk = opts.mode !== 'next' && session.version !== snmp.Version1;
  if (Array.isArray(baseOid)) {
    if (baseOid.length === 1) return boundedWalk(session, baseOid[0], options, onDone);
    if (!useBulk) return walkColumnsInTurn(session, baseOid, options, onDone);
    return walkColumnsTogether(session, baseOid, opts, options, onDone);
  }
  const results = [];
  let current = baseOid;
  /** @type {string | null} */
  let truncated = null;
  let done = false;
  /** @type {NodeJS.Timeout | undefined} */
  let watchdog;
  let reps = opts.maxRepetitions;

  function finish(error) {
    if (done) return;
    done = true;
    clearTimeout(watchdog);
    onDone(error || null, results, truncated);
  }

  function handle(error, varbinds) {
    if (done) return;               // the watchdog already ended this walk
    clearTimeout(watchdog);
    if (error) {
      // A reply too big for the switch: ask for fewer rows and try again.
      if (isTooBig(error) && reps > 1) { reps = Math.max(1, Math.floor(reps / 2)); return later(step); }
      return finish(error);
    }

    for (const vb of varbinds) {
      const stop = takeVarbind(vb, baseOid, current, opts, results);
      if (stop === 'next') { current = vb.oid; continue; }
      if (stop === 'truncated') truncated = rowsTruncated(opts);
      return finish(null);
    }

    later(step);
  }

  // Pace the next request so the walk is gentle on the switch CPU rather than
  // a burst. A zero/negative paceMs fires immediately (old behaviour).
  function later(fn) {
    if (opts.paceMs > 0) setTimeout(fn, opts.paceMs);
    else fn();
  }

  function step() {
    if (done) return;
    armWatchdog();
    if (useBulk) {
      session.getBulk([current], 0, reps, (error, varbinds) => {
        // getBulk hands back an array of arrays for the repeater.
        if (error) return handle(error);
        const flat = Array.isArray(varbinds[0]) ? varbinds[0] : varbinds;
        handle(null, flat);
      });
    } else {
      session.getNext([current], handle);
    }
  }

  function armWatchdog() {
    if (opts.stepWatchdogMs > 0) {
      watchdog = setTimeout(() => {
        log.error('snmp', 'Walk request got no SNMP reply; ending the walk', { oid: current, rows: results.length });
        finish(new Error('The switch did not reply in time.'));
      }, opts.stepWatchdogMs);
    }
  }

  step();
}

const TOO_BIG = 1;   // SNMP error-status tooBig
function isTooBig(error) { return !!error && error.status === TOO_BIG; }

function rowsTruncated(opts) {
  return opts._truncatedBy === 'depth' ? 'Stopped: OID depth exceeded the safety limit.' : `Stopped after ${opts.maxRows} rows.`;
}

// Apply the walk's rules to one varbind of one column. Returns 'next' when the
// row was kept and the column goes on, 'end' when the column has finished
// cleanly, 'truncated' when a safety limit stopped it.
function takeVarbind(vb, base, current, opts, results) {
  // endOfMibView / noSuchObject terminate the walk cleanly.
  if (vb.type === snmp.ObjectType.EndOfMibView ||
      vb.type === snmp.ObjectType.NoSuchObject ||
      vb.type === snmp.ObjectType.NoSuchInstance) return 'end';
  // The boundary check: anything outside the requested subtree is an
  // over-fetch, not a result. Drop it and stop.
  if (!isWithinSubtree(base, vb.oid)) return 'end';
  // Agent did not advance -- bail out instead of looping forever.
  if (oidCompare(vb.oid, current) <= 0) return 'end';
  if (vb.oid.split('.').length > opts.maxOidLength) { opts._truncatedBy = 'depth'; return 'truncated'; }

  if (opts.raw) {
    if (!snmp.isVarbindError(vb)) results.push({ oid: vb.oid, value: vb.value, type: vb.type });
  } else if (snmp.isVarbindError(vb)) {
    results.push(annotate({ oid: vb.oid, error: snmp.varbindError(vb) }));
  } else {
    results.push(describeVarbind(vb));
  }
  if (results.length >= opts.maxRows) return 'truncated';
  return 'next';
}

// Columns one after another (no GETBULK). A column that fails is skipped, as
// separate walks always were; the walk errors only if every column did.
function walkColumnsInTurn(session, bases, options, onDone) {
  const all = [];
  /** @type {string | null} */
  let truncated = null;
  /** @type {Error | null} */
  let lastError = null;
  let any = false;
  let i = 0;
  const nextColumn = () => {
    if (i >= bases.length) return onDone(any || !lastError ? null : lastError, all, truncated);
    boundedWalk(session, bases[i++], options, (error, rows, trunc) => {
      if (error && !rows.length) lastError = error; else any = true;
      for (const r of rows) all.push(r);
      if (trunc) truncated = trunc;
      nextColumn();
    });
  };
  nextColumn();
}

function walkColumnsTogether(session, bases, opts, options, onDone) {
  const cols = bases.map((base) => ({ base, current: base, rows: [], open: true }));
  let budget = opts.maxVarbinds;   // varbinds per reply, shared by the open columns
  /** @type {string | null} */
  let truncated = null;
  let done = false;
  /** @type {NodeJS.Timeout | undefined} */
  let watchdog;

  const gather = () => [].concat(...cols.map((c) => c.rows));
  function finish(error) {
    if (done) return;
    done = true;
    clearTimeout(watchdog);
    onDone(error || null, gather(), truncated);
  }

  function later(fn) {
    if (opts.paceMs > 0) setTimeout(fn, opts.paceMs);
    else fn();
  }

  function step() {
    if (done) return;
    const open = cols.filter((c) => c.open);
    if (!open.length) return finish(null);
    const reps = Math.max(1, Math.floor(budget / open.length));
    if (opts.stepWatchdogMs > 0) {
      watchdog = setTimeout(() => {
        log.error('snmp', 'Walk request got no SNMP reply; ending the walk', { oid: open[0].current, columns: open.length });
        finish(new Error('The switch did not reply in time.'));
      }, opts.stepWatchdogMs);
    }
    session.getBulk(open.map((c) => c.current), 0, reps, (error, varbinds) => {
      if (done) return;
      clearTimeout(watchdog);
      if (error) {
        if (isTooBig(error) && reps > 1) { budget = Math.max(open.length, Math.floor(budget / 2)); return later(step); }
        // Timeouts end the walk; an error status from the switch falls back
        // to one walk per remaining column, from the start of each.
        if (error instanceof snmp.RequestFailedError) return fallBack(open);
        return finish(error);
      }
      open.forEach((col, j) => {
        const list = Array.isArray(varbinds[j]) ? varbinds[j] : [varbinds[j]];
        for (const vb of list) {
          if (!vb) break;
          const res = takeVarbind(vb, col.base, col.current, opts, col.rows);
          if (res === 'next') { col.current = vb.oid; continue; }
          if (res === 'truncated') truncated = rowsTruncated(opts);
          col.open = false;
          break;
        }
      });
      if (cols.some((c) => c.open)) later(step); else finish(null);
    });
  }

  function fallBack(open) {
    let i = 0;
    const nextColumn = () => {
      if (i >= open.length) return finish(null);
      const col = open[i++];
      col.rows.length = 0;
      boundedWalk(session, col.base, options, (error, rows, trunc) => {
        for (const r of rows) col.rows.push(r);
        if (trunc) truncated = trunc;
        col.open = false;
        nextColumn();
      });
    };
    nextColumn();
  }

  step();
}

// ---------------------------------------------------------------
// Value formatting
// ---------------------------------------------------------------
// Each result carries both `value` (machine-readable) and `display`
// (what a human should read). The raw form is kept so the UI can sort,
// graph or export without re-parsing prose.

// net-snmp hands back Counter64 as a Buffer of big-endian bytes. Decoding
// it as text -- which is what a naive printable-ASCII check does -- turns
// 0x32 0x78 0x59 into the string "2xY" instead of 3307609, so counters
// must be read as an integer, never as a string.
function bufferToBigInt(buf) {
  if (!buf || buf.length === 0) return 0n;
  return BigInt('0x' + (buf.toString('hex') || '0'));
}

function groupDigits(value) {
  const s = String(value);
  return s.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}

// TimeTicks are hundredths of a second since the counter started.
function formatTimeTicks(ticks) {
  const n = Number(ticks);
  if (!Number.isFinite(n)) return String(ticks);
  const totalSec = Math.floor(n / 100);
  const hundredths = n % 100;
  const d = Math.floor(totalSec / 86400);
  const h = Math.floor((totalSec % 86400) / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const parts = [];
  if (d) parts.push(d + 'd');
  if (d || h) parts.push(h + 'h');
  if (d || h || m) parts.push(m + 'm');
  parts.push(s + (hundredths ? '.' + String(hundredths).padStart(2, '0') : '') + 's');
  return parts.join(' ');
}

function formatBitsPerSecond(n) {
  const v = Number(n);
  if (!Number.isFinite(v) || v <= 0) return null;
  // 4294967295 is the documented "speed unknown / too large" sentinel for
  // the 32-bit Speed column; ifHighSpeed carries the real value instead.
  if (v === 4294967295) return 'unknown (use HighSpeed)';
  if (v >= 1e9) return (v / 1e9).toFixed(v % 1e9 ? 1 : 0) + ' Gbps';
  if (v >= 1e6) return (v / 1e6).toFixed(v % 1e6 ? 1 : 0) + ' Mbps';
  if (v >= 1e3) return (v / 1e3).toFixed(v % 1e3 ? 1 : 0) + ' kbps';
  return v + ' bps';
}

// How an OCTET STRING is read comes from the MIB database: each object's
// resolved type carries an `encoding` (docs/MIB-DB.md). Only an object the
// database does not know, or one its MIB leaves as a bare OCTET STRING
// ("octets"), is guessed at: text when printable, otherwise hex. A database
// from before encodings existed still gets MACs from the syntax's name.
const MAC_SYNTAX = /PhysAddress|MacAddress/i;

function looksPrintable(text) {
  // eslint-disable-next-line no-control-regex
  return /^[\x20-\x7e\r\n\t]*$/.test(text);
}

function octetEncoding(mibEntry) {
  if (mibEntry && mibEntry.type && mibEntry.type.encoding) return mibEntry.type.encoding;
  if (MAC_SYNTAX.test((mibEntry && mibEntry.syntax) || '')) return 'mac';
  return 'octets';
}

const spacedHex = (buf) => (buf.toString('hex').match(/../g) || []).join(' ');

/**
 * Bytes as hex, as value and display have always carried them (the pages
 * parse both), plus `decoded`: what the type says the bytes mean, when it
 * says ("ports 1-4", "192.0.2.1", "bridge, router").
 */
function asHex(buf, decoded) {
  const hex = spacedHex(buf);
  if (!buf.length) return { value: '', display: '(empty)' };
  const out = { value: hex, display: hex + '  (hex)' };
  if (decoded) out.decoded = decoded;
  return out;
}

function ipv6Text(buf) {
  const g = [];
  for (let i = 0; i < 16; i += 2) g.push(buf.readUInt16BE(i).toString(16));
  // The longest run of two or more zero groups becomes "::" (RFC 5952).
  let best = -1, bestLen = 1;
  for (let i = 0; i < 8; i++) {
    let j = i;
    while (j < 8 && g[j] === '0') j++;
    if (j - i > bestLen) { best = i; bestLen = j - i; }
  }
  if (best < 0) return g.join(':');
  return g.slice(0, best).join(':') + '::' + g.slice(best + bestLen).join(':');
}

function addressText(buf, encoding) {
  if (buf.length === 4 && encoding !== 'ipv6') return Array.from(buf).join('.');
  if (buf.length === 16 && encoding !== 'ipv4') return ipv6Text(buf);
  return null;
}

/** "1-4, 9" from a bitmap whose first byte's high bit is number 1. */
function bitRanges(buf) {
  const on = [];
  for (let i = 0; i < buf.length * 8; i++) if (buf[i >> 3] & (0x80 >> (i & 7))) on.push(i + 1);
  const out = [];
  for (let i = 0; i < on.length; i++) {
    let j = i;
    while (j + 1 < on.length && on[j + 1] === on[j] + 1) j++;
    out.push(j > i ? on[i] + '-' + on[j] : String(on[i]));
    i = j;
  }
  return out.join(', ');
}

/** RFC 2579 DateAndTime: 8 bytes, or 11 with the offset from UTC. */
function dateAndTimeText(buf) {
  if (buf.length !== 8 && buf.length !== 11) return null;
  const p2 = (n) => String(n).padStart(2, '0');
  let s = buf.readUInt16BE(0) + '-' + p2(buf[2]) + '-' + p2(buf[3]) + ' '
    + p2(buf[4]) + ':' + p2(buf[5]) + ':' + p2(buf[6]) + (buf[7] ? '.' + buf[7] : '');
  if (buf.length === 11) s += ' ' + String.fromCharCode(buf[8]) + p2(buf[9]) + ':' + p2(buf[10]);
  return s;
}

function formatOctetString(buf, mibEntry) {
  const encoding = octetEncoding(mibEntry);
  if (encoding === 'mac') {
    // Rendered the way it appears everywhere else in the switch UI and CLI.
    const hex = buf.toString('hex').toUpperCase().match(/../g) || [];
    return { value: hex.join(':'), display: hex.join(':') };
  }
  if (encoding === 'ipv4' || encoding === 'ipv6' || encoding === 'inet') {
    // The value stays hex, as every reader of an address column expects;
    // decoded is the address. An InetAddress whose type column says
    // dns(16) holds a name: any other length is read as a guess.
    const address = addressText(buf, encoding);
    if (address) return asHex(buf, address);
    return formatOctetString(buf, { type: { encoding: 'octets' } });
  }
  if (encoding === 'portlist') {
    const ports = bitRanges(buf);
    return asHex(buf, ports ? 'ports ' + ports : 'no ports');
  }
  if (encoding === 'bits') {
    const names = [];
    for (let i = 0; i < buf.length * 8; i++) {
      if (buf[i >> 3] & (0x80 >> (i & 7))) names.push((mibEntry.enum && mibEntry.enum[String(i)]) || 'bit ' + i);
    }
    return asHex(buf, names.length ? names.join(', ') : 'none');
  }
  if (encoding === 'datetime') return asHex(buf, dateAndTimeText(buf));
  if (encoding === 'hex') return asHex(buf);
  const trimmed = buf.toString('utf8').replace(/\0+$/, '');
  // Text by type may be UTF-8 (SnmpAdminString); a guess stays with ASCII.
  const isText = encoding === 'text'
    // eslint-disable-next-line no-control-regex
    ? !/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f\ufffd]/.test(trimmed)
    : looksPrintable(buf.toString('utf8'));
  if (isText) return { value: trimmed, display: trimmed.length ? trimmed : '(empty)' };
  return asHex(buf);
}

/**
 * Build { value, display } for a varbind, using the MIB definition when one
 * is known. typeName is the net-snmp ObjectType name.
 */
function formatVarbind(typeName, rawValue, mibEntry) {
  const units = (mibEntry && mibEntry.units) || '';
  const withUnits = (s) => (units ? s + ' ' + units : s);

  // Counters and Gauges: always numeric, never text.
  if (typeName === 'Counter64') {
    const n = Buffer.isBuffer(rawValue) ? bufferToBigInt(rawValue) : BigInt(rawValue || 0);
    return { value: n.toString(), display: withUnits(groupDigits(n.toString())) };
  }
  if (typeName === 'Counter' || typeName === 'Counter32') {
    const n = Buffer.isBuffer(rawValue) ? bufferToBigInt(rawValue).toString() : String(rawValue);
    return { value: n, display: withUnits(groupDigits(n)) };
  }
  if (typeName === 'TimeTicks') {
    const n = Number(rawValue);
    // The raw tick count adds nothing once the duration is spelled out.
    return { value: n, display: formatTimeTicks(n) };
  }
  if (typeName === 'Gauge' || typeName === 'Gauge32' || typeName === 'Unsigned32') {
    const n = Number(rawValue);
    const name = (mibEntry && mibEntry.name) || '';
    // Speed columns are far easier to read as a rate than as raw bits.
    if (/Speed$/i.test(name) && !/HighSpeed$/i.test(name)) {
      const rate = formatBitsPerSecond(n);
      if (rate) return { value: n, display: `${rate}  (${groupDigits(n)})` };
    }
    if (/HighSpeed$/i.test(name)) {
      return { value: n, display: n ? `${groupDigits(n)} Mbps` : '0' };
    }
    return { value: n, display: withUnits(groupDigits(n)) };
  }
  if (typeName === 'Integer' || typeName === 'Integer32') {
    const n = Number(rawValue);
    const label = mibEntry && mibEntry.enum && mibEntry.enum[String(n)];
    if (label) return { value: n, display: `${label} (${n})` };
    return { value: n, display: withUnits(groupDigits(n)) };
  }
  if (typeName === 'OctetString') {
    if (Buffer.isBuffer(rawValue)) return formatOctetString(rawValue, mibEntry);
    const s = String(rawValue);
    return { value: s, display: s.length ? s : '(empty)' };
  }
  if (typeName === 'OID') {
    const s = String(rawValue);
    const named = mib.describeOid(s);
    return { value: s, display: named ? `${named}  (${s})` : s };
  }
  if (typeName === 'IpAddress') {
    const s = String(rawValue);
    return { value: s, display: s };
  }
  if (Buffer.isBuffer(rawValue)) return formatOctetString(rawValue, mibEntry);
  return { value: rawValue, display: String(rawValue) };
}

/**
 * Wraps a raw varbind into the shape the UI consumes.
 * @param {{ oid: string, type: number, value: * }} vb
 * @returns {DescribedVarbind}
 */
function describeVarbind(vb) {
  const info = mib.entryForOid(vb.oid);
  const mibEntry = info && info.entry;
  const typeName = snmp.ObjectType[vb.type] || String(vb.type);
  const { value, display, decoded } = formatVarbind(typeName, vb.value, mibEntry);
  const out = {
    oid: vb.oid,
    type: typeName,
    value,
    display
  };
  if (decoded) out.decoded = decoded;
  if (mibEntry) {
    out.name = info.index ? `${mibEntry.name}.${info.index}` : mibEntry.name;
    out.column = mibEntry.name;
    out.index = info.index;
    if (mibEntry.description) out.description = mibEntry.description;
    if (mibEntry.units) out.units = mibEntry.units;
  }
  return out;
}

function redactTarget(target) {
  const clone = { ...target };
  if (clone.community) clone.community = '[REDACTED]';
  if (clone.v3) {
    clone.v3 = { ...clone.v3 };
    if (clone.v3.authKey) clone.v3.authKey = '[REDACTED]';
    if (clone.v3.privKey) clone.v3.privKey = '[REDACTED]';
  }
  return clone;
}

// GET or GETNEXT one or more OIDs.
// A safety net for the request/response SNMP endpoints. node-snmp normally
// fires its callback on success or after its own timeout, but a reply that
// fails to parse (seen with large multi-OID GETs) can leave the callback
// pending forever, which hangs the HTTP request and, in the UI, leaves a
// spinner stuck. finishOnce guarantees exactly one response and a watchdog
// guarantees one arrives: whichever of the SNMP callback or the timer fires
// first wins, the session is closed once, and later calls are ignored.
function snmpResponder(res, session, label, ms) {
  let done = false;
  const finish = (fn) => {
    if (done) return;
    done = true;
    clearTimeout(timer);
    try { if (session) session.close(); } catch (e) { /* already closed */ }
    fn();
  };
  const timer = setTimeout(() => {
    finish(() => {
      log.error('snmp', label + ' timed out with no SNMP reply', {});
      if (!res.headersSent) res.status(504).json({ error: 'The switch did not reply in time.' });
    });
  }, ms || 12000);
  return {
    ok: (payload) => finish(() => { if (!res.headersSent) res.json(payload); }),
    fail: (status, message) => finish(() => { if (!res.headersSent) res.status(status).json({ error: message }); })
  };
}

/**
 * The bytes a MAC or IP address written as text stands for, when the
 * column's encoding (docs/MIB-DB.md) says it holds those bytes; null when it
 * does not, or the text is not one (it is then sent as the text it is).
 */
function textToOctets(text, encoding) {
  const t = String(text).trim();
  if (encoding === 'mac') {
    const hex = /^[0-9a-f]{2}([:-]?)[0-9a-f]{2}(\1[0-9a-f]{2}){4}$/i.test(t) ? t.replace(/[:-]/g, '')
      : /^[0-9a-f]{4}\.[0-9a-f]{4}\.[0-9a-f]{4}$/i.test(t) ? t.replace(/\./g, '') : null;
    return hex ? Buffer.from(hex, 'hex') : null;
  }
  if ((encoding === 'ipv4' || encoding === 'inet') && net.isIPv4(t)) return Buffer.from(t.split('.').map(Number));
  if ((encoding === 'ipv6' || encoding === 'inet') && net.isIPv6(t) && !t.includes('.') && !t.includes('%')) {
    const [head, tail] = t.split('::');
    const groups = (x) => (x ? x.split(':') : []);
    const h = groups(head), tl = tail === undefined ? [] : groups(tail);
    const all = tail === undefined ? h : [...h, ...Array(8 - h.length - tl.length).fill('0'), ...tl];
    const buf = Buffer.alloc(16);
    all.forEach((g, i) => buf.writeUInt16BE(parseInt(g, 16), i * 2));
    return buf;
  }
  return null;
}

// The ONE conversion from the JSON varbind shape the UI and the plan builders
// use ({ oid, type, value | valueHex }) to what net-snmp's session.set takes.
// Every SET path goes through it: /api/snmp/set, snmp-config's bundle, and the
// OPC / AAA / flash step runners. Numeric types become numbers; an OctetString
// may arrive as a hex string (VLAN bitmaps and other binary values cannot
// travel through JSON as raw bytes) and becomes a Buffer; anything else, a
// Buffer included, passes through unchanged. Throws on an unknown type or an
// odd-length hex string rather than sending a corrupted value.
/**
 * @param {JsonVarbind[]} varbinds
 * @returns {Array<{ oid: string, type: number, value: * }>}
 */
function mapSetVarbinds(varbinds) {
  return varbinds.map((vb) => {
    const type = TYPE_BY_NAME[vb.type];
    if (type === undefined) throw new Error(`Unknown SNMP type: ${vb.type}`);
    let value;
    if (type === snmp.ObjectType.Integer || type === snmp.ObjectType.Counter
      || type === snmp.ObjectType.Gauge || type === snmp.ObjectType.TimeTicks) {
      value = Number(vb.value);
    } else if (type === snmp.ObjectType.OctetString && vb.valueHex !== undefined) {
      // Whitespace is tolerated so "00 60 .." pastes work.
      const hex = String(vb.valueHex).replace(/[^0-9a-fA-F]/g, '');
      if (hex.length % 2 !== 0) throw new Error('valueHex must have an even number of hex digits');
      value = Buffer.from(hex, 'hex');
    } else {
      value = vb.value;
    }
    const oid = mib.resolveOid(vb.oid);
    if (type === snmp.ObjectType.OctetString && typeof value === 'string') {
      // A MAC or an address typed as text, for a column whose type says it
      // holds the bytes: sent as the bytes, as a read shows them.
      const info = mib.entryForOid(oid);
      const bytes = textToOctets(value, info && info.entry && info.entry.type && info.entry.type.encoding);
      if (bytes) value = bytes;
    }
    return { oid, type, value };
  });
}

// Raw SNMP primitives for snmp-config: values stay as net-snmp gives them
// (Buffer / number / OID string), which is what the module decodes.
function snmpConfigBundle(session) {
  return {
    get: (oids) => new Promise((resolve, reject) => {
      session.get(resolveOids(oids), (error, vbs) => {
        if (error) return reject(error);
        resolve(vbs.map((vb) => snmp.isVarbindError(vb)
          ? { oid: vb.oid, value: null, error: snmp.varbindError(vb) }
          : { oid: vb.oid, value: vb.value, type: vb.type }));
      });
    }),
    walk: (base) => boundedWalkRaw(session, mib.resolveOid(base)),
    set: (varbinds) => new Promise((resolve) => {
      let mapped;
      try {
        mapped = mapSetVarbinds(varbinds);
      } catch (e) { return resolve(e.message); }
      session.set(mapped, (error, resultVarbinds) => {
        if (error) return resolve(error.message);
        for (const vb of resultVarbinds || []) {
          if (snmp.isVarbindError(vb)) return resolve(snmp.varbindError(vb));
        }
        resolve(null);
      });
    })
  };
}

// A walk that returns RAW varbinds (oid + untouched net-snmp value + type),
// which snmp-config decodes itself: the shared boundedWalk in raw mode, with
// the tighter limits the config tables have always used. GETBULK for v2c/v3
// keeps a small switch (C1300) stable: a config table like snmpTargetAddrTable
// is ~120 varbinds, ~12 frames instead of ~120. A table the model doesn't
// implement (or any error) resolves to the rows read so far rather than
// rejecting, so one hidden table never blocks the rest.
/**
 * @param {*} session
 * @param {string | string[]} baseOid
 * @returns {Promise<Array<{ oid: string, type: number, value: * }>>}
 */
function boundedWalkRaw(session, baseOid) {
  return new Promise((resolve) => {
    boundedWalk(session, baseOid, { raw: true, maxRows: 4000, maxOidLength: 64, maxRepetitions: 10 },
      (error, rows) => resolve(rows));
  });
}

// Map opc plan varbinds ({oid,type,value|valueHex}) to net-snmp varbinds,
// resolving type names and hex octet strings the same way /api/snmp/set does.
/**
 * @param {*} session
 * @param {Array<{ oid: string, type: number, value: * }>} varbinds
 * @returns {Promise<Array<*>>}
 */
function snmpSetPromise(session, varbinds) {
  return new Promise((resolve, reject) => {
    session.set(varbinds, (error, result) => {
      if (error) return reject(error);
      const bad = (result || []).find((vb) => snmp.isVarbindError(vb));
      if (bad) return reject(new Error(snmp.varbindError(bad)));
      resolve(result);
    });
  });
}

module.exports = {
  copyFinishedWaiter,
  v3SecurityOf,
  buildSnmpSession,
  setSessionFactory,
  limitRequests,
  requestsSent,
  guardRequest,
  NEVER_READ,
  onSwitchWrite,
  startsATest,
  MAX_REQUESTS_PER_SEC,
  resolveOids,
  annotate,
  WALK_DEFAULTS,
  isWithinSubtree,
  oidCompare,
  boundedWalk,
  bufferToBigInt,
  groupDigits,
  formatTimeTicks,
  formatBitsPerSecond,
  formatOctetString,
  formatVarbind,
  describeVarbind,
  redactTarget,
  snmpResponder,
  mapSetVarbinds,
  textToOctets,
  snmpConfigBundle,
  boundedWalkRaw,
  snmpSetPromise,
  RL_COPY_FINISHED_OID,
  DIAG_LAST
};
