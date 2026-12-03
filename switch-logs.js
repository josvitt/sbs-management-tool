'use strict';

/**
 * The switch's own log over SNMP: the messages it keeps in memory, how many
 * of each severity it has logged, which severities it keeps in memory, in
 * the flash log file and on the console, and the failed sign-ins it counts.
 *
 * Objects (CISCOSB-syslog, rlSyslog = V.82.2; CISCOSB-aaa, V.79):
 *   rlSyslogMinLogToConsoleSeverity .2.0, rlSyslogMinLogToFileSeverity .3.0,
 *     rlSyslogMinLogToCacheSeverity .4.0 (RlSyslogSeverity, rw: emergency 0,
 *     alert 1, critical 2, error 3, warning 4, notice 5, info 6, debug 7,
 *     notActive 8 = keep none there)
 *   rlSyslogFileMessagesIgnored .11.0, rlSyslogFileMessagesLogged .12.0
 *   rlSyslogLogTable .8.1 (index: a running number that falls as messages
 *     arrive, so the newest message has the lowest index): .1 Counter,
 *     .2 DateTime ("02-Dec-2026 18:00:02 "), .3 AppMnemonic ("TFTP"),
 *     .4 Severity, .5 MessageMnemonic, .6 to .12 Text1..Text7 (the message,
 *     in parts of up to 160 characters; on .253 the whole message is in
 *     Text1, ending in CR LF, and the rest are empty)
 *   rlSyslogCountersPerSeverityTable .21.1 (one row, index 1): .2 emergency
 *     .. .9 debug, counted since the switch started
 *   rlSyslogUnexpectedRestartTable .26.1 (index: a running number, like the
 *     log's): the same columns as rlSyslogLogTable, .1 Counter, .2 DateTime,
 *     .3 AppMnemonic, .4 Severity, .5 MessageMnemonic, .6 to .12 Text1..7.
 *     The message the switch logged when it restarted on its own (a crash,
 *     a watchdog). rlSyslogUnexpectedRestartOccured .27.0 (TruthValue): an
 *     unexpected restart happened and has not been cleared. Read only here;
 *     rlSyslogUnexpectedRestartClear .28.0 would delete the rows.
 *   rlAAALoginFailedAttemptsUserTable V.79.86.1 (index: insertion number,
 *     user name as length + characters, address type, address as length +
 *     bytes, service): .6 DateTime of the last failure, .7 AttemptsCounter
 *
 * Read on 192.168.98.253 (C1300-24MGP-4X, 4.1.9.92), 2 Dec 2026: 73 log
 * messages, 974 info and 19 notice counted, buffer kept from info, flash
 * from error, console from info; two failed sign-in rows (SSH).
 */

const { getScalars, num, text, truth } = require('./switch-read');
const { walkColumns } = require('./switch-ports');
const { setVarbinds, I } = require('./snmp-write');

const V = '1.3.6.1.4.1.9.6.1.101';
const SYSLOG = V + '.82.2';
const LOG = SYSLOG + '.8.1';
const RESTARTS = SYSLOG + '.26.1';
const SEV_COUNTS = SYSLOG + '.21.1';
const FAILED = V + '.79.86.1';

const SCALARS = {
  console: SYSLOG + '.2.0',
  flash: SYSLOG + '.3.0',
  buffer: SYSLOG + '.4.0',
  fileIgnored: SYSLOG + '.11.0',
  fileLogged: SYSLOG + '.12.0',
  restarted: SYSLOG + '.27.0'
};

const SEVERITIES = ['emergency', 'alert', 'critical', 'error', 'warning', 'notice', 'info', 'debug'];
const SEVERITY = Object.assign({ 8: 'off' }, Object.fromEntries(SEVERITIES.map((w, i) => [i, w])));
const SERVICE = { 0: 'any', 1: 'Telnet', 2: 'HTTP', 3: 'SSH', 4: 'HTTPS', 5: 'SNMP', 6: 'SSH key', 7: 'debug' };
// The levels the app may set: a severity, or off (notActive).
const LEVEL_OF = Object.assign({ off: 8 }, Object.fromEntries(SEVERITIES.map((w, i) => [w, i])));

const named = (map, v) => (v == null ? null : (map[Number(v)] || String(v)));

/**
 * The messages in a table laid out like rlSyslogLogTable (the log, and the
 * unexpected restarts), newest first.
 */
async function readEntries(session, table) {
  const rows = await walkColumns(session, table || LOG, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]);
  return rows.map((r) => {
    let msg = '';
    for (let c = 6; c <= 12; c++) msg += text(r.cols[c]);
    return {
      index: r.index[0],
      counter: num(r.cols[1]),
      time: text(r.cols[2]),
      app: text(r.cols[3]),
      severity: named(SEVERITY, r.cols[4]),
      mnemonic: text(r.cols[5]),
      text: msg.replace(/[\r\n]+/g, ' ').trim()
    };
  }).sort((a, b) => a.index - b.index);
}

/** Messages logged since the switch started, per severity, or null. */
async function readCounts(session) {
  const rows = await walkColumns(session, SEV_COUNTS, [2, 3, 4, 5, 6, 7, 8, 9]);
  const r = rows[0];
  if (!r) return null;
  const out = {};
  SEVERITIES.forEach((w, i) => { out[w] = num(r.cols[i + 2]); });
  return out;
}

/**
 * A failed sign-in row's index: insertion.len.name.type.len.address.service.
 * Resolves { user, address, service } (address as text for IPv4 and IPv6).
 */
function failedIndex(a) {
  const n = a[1];
  const user = Buffer.from(a.slice(2, 2 + n)).toString('utf8');
  const type = a[2 + n], len = a[3 + n];
  const bytes = a.slice(4 + n, 4 + n + len);
  let address = '';
  if (type === 1 && len === 4) address = bytes.join('.');
  else if (type === 2 && len === 16) {
    const parts = [];
    for (let i = 0; i < 16; i += 2) parts.push(((bytes[i] << 8) | bytes[i + 1]).toString(16));
    address = parts.join(':').replace(/(^|:)0(:0)+(:|$)/, '::');
  } else if (len) address = Buffer.from(bytes).toString('latin1');
  return { user, address, service: named(SERVICE, a[4 + n + len]) };
}

/** The failed sign-ins the switch counts, latest first. */
async function readFailedSignins(session) {
  const rows = await walkColumns(session, FAILED, [6, 7]);
  return rows.map((r) => Object.assign(failedIndex(r.index), {
    attempts: num(r.cols[7]),
    last: text(r.cols[6])
  })).sort((a, b) => logTime(b.last) - logTime(a.last));
}

const MONTHS = { Jan: 0, Feb: 1, Mar: 2, Apr: 3, May: 4, Jun: 5, Jul: 6, Aug: 7, Sep: 8, Oct: 9, Nov: 10, Dec: 11 };
/** "02-Dec-2026 18:00:02" as a number that sorts, or 0. The switch's own clock, no time zone. */
function logTime(t) {
  const m = /^(\d{1,2})-([A-Za-z]{3})-(\d{4}) (\d{1,2}):(\d{2}):(\d{2})/.exec(String(t || '').trim());
  if (!m || MONTHS[m[2]] === undefined) return 0;
  return Date.UTC(Number(m[3]), MONTHS[m[2]], Number(m[1]), Number(m[4]), Number(m[5]), Number(m[6]));
}

/**
 * Everything the Switch log and Failed sign-ins cards show. A part the
 * switch does not answer is null or empty, never an error for the whole read.
 */
async function readLogs(session) {
  const s = await getScalars(session, SCALARS).catch(() => ({}));
  const safe = (p, empty) => p.catch(() => empty);
  return {
    levels: { buffer: named(SEVERITY, s.buffer), flash: named(SEVERITY, s.flash), console: named(SEVERITY, s.console) },
    file: { logged: num(s.fileLogged), ignored: num(s.fileIgnored) },
    counts: await safe(readCounts(session), null),
    entries: await safe(readEntries(session, LOG), []),
    restarts: { pending: truth(s.restarted), entries: await safe(readEntries(session, RESTARTS), []) },
    failedSignins: await safe(readFailedSignins(session), [])
  };
}

/**
 * Which severities the switch keeps in memory (`buffer`) and in the flash
 * log file (`flash`): the lowest severity kept, or 'off'. Only the ones
 * given are set, in one PDU, then read back.
 */
async function setLevels(session, levels) {
  const want = {};
  for (const k of ['buffer', 'flash']) {
    if (levels[k] == null || levels[k] === '') continue;
    if (!Object.hasOwn(LEVEL_OF, levels[k])) throw new Error('The ' + k + ' level must be one of ' + Object.keys(LEVEL_OF).join(', ') + '.');
    want[k] = LEVEL_OF[levels[k]];
  }
  if (!Object.keys(want).length) throw new Error('Nothing to change.');
  await setVarbinds(session, Object.entries(want).map(([k, v]) => I(SCALARS[k], v)));
  const back = await getScalars(session, { buffer: SCALARS.buffer, flash: SCALARS.flash });
  for (const [k, v] of Object.entries(want)) {
    if (Number(back[k]) !== v) throw new Error('The switch took the change but the ' + k + ' level reads back as ' + named(SEVERITY, back[k]) + '.');
  }
  return { levels: { buffer: named(SEVERITY, back.buffer), flash: named(SEVERITY, back.flash) } };
}

module.exports = { readLogs, setLevels, failedIndex, logTime, SCALARS, LOG, RESTARTS, SEV_COUNTS, FAILED, SEVERITIES };
