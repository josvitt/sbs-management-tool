  // =================================================================
  // 38-switch-log.js: the switch's own log and its unexpected restarts
  // (Events and logs; its messages show in the Events list,
  // 12-syslog-events.js), and the failed sign-ins it counts and the
  // connections it has open (Who is signed in). Four cards on one reader.
  // =================================================================

  // A keyed panel pair with a server-side reader (standard B1 family b2).
  // The reader is SERVER_PANELS.logs (no panel of its own); both cards draw
  // from it (SHARES_READER). The data rides every full server collection as
  // `logs` (module-collection.js, switch-logs.js).
  //
  // s._logs = { data, fetchedAt, loading, liveAt, collected }
  // data = { levels: { buffer, flash, console }, file: { logged, ignored },
  //   counts: { emergency .. debug } | null, entries: [{ index, time, app,
  //   severity, mnemonic, text }], restarts: { pending, entries: [same
  //   shape as entries] }, failedSignins: [{ user, address, service,
  //   attempts, last }], snmpAuth: { badCommunity, badCommunityUse,
  //   parseErrors, badSecurityLevel, notInTime, unknownUser, unknownEngine,
  //   wrongDigest, decryption } | null, connections: { tcp: [{ local,
  //   localPort, remote, remotePort, state, app }], udp: [{ local,
  //   localPort, app }] } | null }

  // The severities, most severe first, and what keeping each one means.
  const LOG_LEVELS = [
    ['emergency', 'Emergencies only'], ['alert', 'Alerts and worse'], ['critical', 'Critical and worse'],
    ['error', 'Errors and worse'], ['warning', 'Warnings and worse'], ['notice', 'Notices and worse'],
    ['info', 'Information and worse'], ['debug', 'Everything, with debug'], ['off', 'Nothing']
  ];
  const LOG_LEVEL_WORDS = Object.fromEntries(LOG_LEVELS);
  const SEVERITY_WORDS = { emergency: 'Emergency', alert: 'Alert', critical: 'Critical', error: 'Error', warning: 'Warning', notice: 'Notice', info: 'Info', debug: 'Debug' };
  const SEVERITY_PILL = { emergency: 'crit', alert: 'crit', critical: 'crit', error: 'crit', warning: 'warn', notice: 'idle', info: 'idle', debug: 'idle' };

  // A message from the log or the unexpected-restart list as a keyed row:
  // the "%APP-S-MNEMONIC:" prefix is dropped, since its own columns say it.
  const LOG_COLS = ['When', 'Severity', 'From', 'Message'];
  function logRows(entries, prefix) {
    return entries.map((e) => ({
      key: prefix + e.index,
      cells: [{ v: e.time, mono: true }, { pill: SEVERITY_PILL[e.severity] || 'idle', v: SEVERITY_WORDS[e.severity] || e.severity || '' },
        { v: [e.app, e.mnemonic].filter(Boolean).join(' ') }, { v: e.text.replace(/^%[A-Z0-9_]+-[A-Z]-[A-Za-z0-9_]+:\s*/, '') }]
    }));
  }

  // ---- The switch's own log ----

  // One box per severity, as on the switch's Log Settings page. The switch
  // keeps one lowest severity, so ticking a box ticks everything more serious
  // and clearing one clears everything less serious. apply(level, btn) gets
  // the lowest one ticked, or 'off'.
  function severitySet(level, apply, label) {
    const words = ['Emergency', 'Alert', 'Critical', 'Error', 'Warning', 'Notice', 'Informational', 'Debug'];
    const keys = LOG_LEVELS.map(([k]) => k).slice(0, words.length);
    const upTo = (k) => keys.slice(0, keys.indexOf(k) + 1);
    const set = checksSet(words.map((w, i) => ({ label: w, value: keys[i] })), upTo(level), (on, btn) => apply(on.length ? on[on.length - 1] : 'off', btn), label);
    const boxes = Array.from(set.querySelectorAll('input'));
    boxes.forEach((b, i) => b.addEventListener('change', () => {
      boxes.forEach((x, j) => { if (b.checked ? j < i : j > i) x.checked = b.checked; });
    }));
    return set;
  }

  function paintSwitchLogPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'the switch’s log');
    if (!d) return;
    const entries = d.entries || [];
    const shape = entries.length ? 'e' : '';
    if (s._ktReconcile && p._slShape !== shape) { s._ktStructural = true; return; }
    p._slShape = shape;
    // How many of each severity among the messages in memory: one line of
    // facts. The switch's own counters (rlSyslogCountersPerSeverity) leave
    // out messages it lists, such as its TFTP alerts (SWITCH-NOTES), so they
    // follow on a line of their own instead of standing in for the list.
    if (!s._ktReconcile) { p._slCounts = el('dl', 'facts pf-facts'); body.appendChild(p._slCounts); p._slSwitch = el('div', 'card-sub'); body.appendChild(p._slSwitch); }
    clear(p._slCounts);
    const inMemory = {};
    for (const e of entries) inMemory[e.severity] = (inMemory[e.severity] || 0) + 1;
    const kv = (k, v) => { const it = el('div'); it.appendChild(el('dt', null, k)); it.appendChild(el('dd', null, v)); p._slCounts.appendChild(it); };
    const worse = (c) => ['emergency', 'alert', 'critical'].reduce((n, k) => n + (c[k] || 0), 0);
    kv('Critical or worse', grouped(worse(inMemory)));
    kv('Errors', grouped(inMemory.error || 0));
    kv('Warnings', grouped(inMemory.warning || 0));
    kv('Notices', grouped(inMemory.notice || 0));
    kv('Information', grouped((inMemory.info || 0) + (inMemory.debug || 0)));
    const c = d.counts;
    const counted = c ? [[worse(c), 'critical or worse'], [c.error, 'errors'], [c.warning, 'warnings'], [c.notice, 'notices'], [c.info, 'information']]
      .filter(([n]) => n).map(([n, w]) => grouped(n) + ' ' + w) : [];
    // The messages themselves are listed under Events, with the syslog
    // and traps, so the page holds one list.
    p._slSwitch.textContent = (entries.length ? 'In memory now; the messages are listed under Events.' : 'The switch has no messages in memory.') +
      (counted.length ? ' The switch\u2019s own counters since it started: ' + counted.join(', ') + '.' : '');
  }

  /**
   * Administration > System Log > Log Settings, in the switch's order: the
   * settings, then what it keeps in RAM and in flash, a box per severity.
   */
  function paintLogSettingsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'the log settings');
    if (!d) return;
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    const lv = d.levels || {};
    const levelCell = (key, what) => (lv[key] == null ? { v: 'Not reported' } : {
      cellNode: severitySet(lv[key], (v, btn) => panelWrite('logs', btn, s, '/api/logs/levels', { [key]: v }, 'Set what the ' + what + ' keeps'), 'Severities kept in the ' + what),
      sig: 'lvl:' + key + ':' + lv[key]
    });
    // The rest of the switch's Log Settings: aggregation, the flash
    // threshold, the originator and the timestamp (reads/logs.go settings).
    const ls = d.settings || {};
    const lsWrite = (payload, what) => (btn) => panelWrite('logs', btn, s, '/api/logs/settings', payload, what);
    const lsSwitch = (key, label) => toggleCell(ls[key], (btn) => lsWrite({ [key]: !ls[key] }, (ls[key] ? 'Turn off ' : 'Turn on ') + label)(btn), { label });
    const originBox = () => {
      const pick = choicePick([{ label: 'None', value: 'none' }, { label: 'Hostname', value: 'hostname' }, { label: 'IPv4 address', value: 'ipv4' },
        { label: 'IPv6 address', value: 'ipv6' }, { label: 'User defined', value: 'text' }], ls.origin, 'Originator identifier');
      const txt = textInput(ls.originText || '');
      txt.maxLength = 160; txt.size = 32;
      txt.setAttribute('aria-label', 'User defined originator, up to 160 characters');
      const sync = () => { txt.disabled = pick.value() !== 'text'; };
      pick.onChange(sync); sync();
      const box = el('span', 'set-ctl');
      box.appendChild(pick.node); box.appendChild(txt);
      return staged(box, {
        dirty: () => pick.value() !== ls.origin || (pick.value() === 'text' && txt.value.trim() !== (ls.originText || '')),
        send: (btn) => {
          const user = pick.value() === 'text';
          if (user && !txt.value.trim()) { toast('Enter the text for the originator.', 'error'); return null; }
          return lsWrite(Object.assign({ origin: pick.value() }, user ? { originText: txt.value.trim() } : {}), 'Set the originator identifier')(btn);
        },
        reset: () => { pick.set(ls.origin); txt.value = ls.originText || ''; sync(); }
      });
    };
    const agOff = ls.aggregator === false;
    if (gateMoved(s, p, 'logagg', [agOff])) return;
    mountSettings(body, s, p, 'logs:settings', [
      settingRow('ls:on', 'Logging', 'Keeps messages in RAM and flash and sends them to the log servers. While it is off only the serial console shows them. Default: on.', lsSwitch('logging', 'logging')),
      settingRow('ls:agg', 'Syslog aggregator', 'Folds repeats of the same message into one, with a count. Default: off.', lsSwitch('aggregator', 'the syslog aggregator'))
    ].concat(agOff ? [] : [
      settingRow('ls:aggsec', 'Max. aggregation time', 'How long repeats are folded together before the message is written. Default: 300 seconds.',
        ls.aggregationSec == null ? { v: 'Not reported' } : { cellNode: numberSet(ls.aggregationSec, 15, 3600, (v, btn) => lsWrite({ aggregationSec: v }, 'Set the aggregation time')(btn), 'Max. aggregation time, seconds', { unit: 's', dflt: 300, useDefault: true }), sig: 'aggsec:' + ls.aggregationSec })
    ]).concat([
      settingRow('ls:thr', 'Flash memory logging threshold', 'Warns when the flash log file is this full. Off when not set.',
        ls.flashThreshold == null ? { v: 'Not reported' } : { cellNode: numberSet(ls.flashThreshold, 1, 99, (v, btn) => lsWrite({ flashThreshold: v }, 'Set the flash log threshold')(btn), 'Flash memory logging threshold, percent', { unit: '%', preset: { label: 'Off', value: 0 } }), sig: 'thr:' + ls.flashThreshold }),
      settingRow('ls:origin', 'Originator identifier', 'What each message sent to a log server names as its source.' + (ls.origin === 'text' && ls.originText ? ' Now: ' + ls.originText + '.' : ''),
        ls.origin == null ? { v: 'Not reported' } : { cellNode: originBox(), sig: 'origin:' + ls.origin + ':' + (ls.originText || '') }),
      settingRow('ls:tz', 'Log timestamp timezone', 'The clock the time in each message is written in. Events shows its times the same way.',
        ls.timestamp == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Local time', value: 'local' }, { label: 'UTC', value: 'utc' }], ls.timestamp, (v, btn) => lsWrite({ timestamp: v }, 'Set the log timestamp')(btn), 'Log timestamp timezone'), sig: 'tz:' + ls.timestamp }),
      settingRow('ls:ms', 'Include milliseconds', 'Adds milliseconds to each message\u2019s time. Default: off.', lsSwitch('milliseconds', 'milliseconds in the time')),
      settingRow('ls:zone', 'Show timezone', 'Adds the timezone to each message\u2019s time. Default: off.', lsSwitch('showZone', 'the timezone in the time'))
    ]));
    sub('RAM Memory Logging', '');
    mountSettings(body, s, p, 'logs:ram', [
      settingRow('lvl:buffer', 'Severities', 'The messages listed under Events. Cleared when the switch restarts. Picking one keeps everything more serious too.', levelCell('buffer', 'memory log'))
    ]);
    sub('Flash Memory Logging', '');
    mountSettings(body, s, p, 'logs:levels', [
      settingRow('lvl:flash', 'Severities', 'A log file that survives a restart' + (d.file && d.file.logged != null ? '; ' + grouped(d.file.logged) + ' messages written so far' : '') + '.', levelCell('flash', 'flash log')),
      settingRow('lvl:console', 'Console logging', 'The serial console. Set from the command line.', { v: LOG_LEVEL_WORDS[lv.console] || 'Not reported' })
    ]);
  }

  // ---- Failed sign-ins ----

  // The SNMP requests the switch turned away (SNMPv2-MIB snmpInBad*,
  // SNMP-USER-BASED-SM-MIB usmStats), as words, only the ones above 0.
  const SNMP_REFUSALS = [
    ['badCommunity', 'with a community it does not know'], ['badCommunityUse', 'asking for more than the community allows'],
    ['parseErrors', 'it could not read'], ['badSecurityLevel', 'SNMPv3 at a security level the user may not use'],
    ['notInTime', 'SNMPv3 outside the time window'], ['unknownUser', 'SNMPv3 from a user it does not know'],
    ['unknownEngine', 'SNMPv3 for another engine ID'], ['wrongDigest', 'SNMPv3 with the wrong password'],
    ['decryption', 'SNMPv3 it could not decrypt']
  ];
  function snmpRefusalWords(a) {
    const parts = SNMP_REFUSALS.filter(([k]) => a[k]).map(([k, w]) => grouped(a[k]) + ' ' + w);
    return parts.length ? 'SNMP requests the switch turned away since it started: ' + parts.join('; ') + '.'
      : 'The switch has turned away no SNMP request since it started.';
  }

  function paintLoginProtection(s, body, p) {
    s._access = s._access || {};
    if (!s._ktReconcile && s.target) panelEnsure(s, 'access');
    const lo = (s._access.data || {}).lockout;
    mountSettings(body, s, p, 'loginprot:now', !lo ? [] : [
      settingRow('quiet', 'Quiet mode status', 'While it is active the switch refuses every sign-in.',
        lo.blocking == null ? { v: 'Not reported' } : { pill: lo.blocking ? 'crit' : 'idle', v: lo.blocking ? 'Active' + (lo.blockLeftSec ? ', ' + durWords(lo.blockLeftSec) + ' left' : '') : 'Inactive' }),
      settingRow('fails', 'Login failures in last ' + (lo.withinSec || 0) + ' seconds',
        lo.on ? lo.attempts + ' start a quiet period.' : 'Counted while quiet period enforcement is on (Login Settings).', { v: String(lo.failuresNow == null ? 0 : lo.failuresNow), mono: true })
    ]);
  }

  function paintSigninsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    // The switch's Login Protection Status page has two lines over the table,
    // from the sign-in settings (40-access.js).
    const own = pageKey(s) === 'loginprot';
    if (own) paintLoginProtection(s, body, p);
    const d = readerReady(s, body, p, 'logs', 'failed sign-ins');
    if (!d) return;
    if (own && !s._ktReconcile) body.appendChild(subHead('Login Failure Table', '').node);
    const rows = d.failedSignins || [];
    const shape = (rows.length ? 'r' : '') + (d.snmpAuth ? 's' : '');
    if (s._ktReconcile && p._fsShape !== shape) { s._ktStructural = true; return; }
    p._fsShape = shape;
    if (!rows.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch has counted no failed sign-ins since it started.')); }
    else {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Sign-ins the switch refused, per user, address and way in, counted since it started. Times are the switch’s clock.'));
      mountInto(body, s, p, 'logs:failed', ['Username', 'IP address', 'Service', 'Count', 'Most recent attempt time'], rows.map((r) => ({
        key: 'fs:' + r.user + '|' + r.address + '|' + r.service,
        cells: [{ v: r.user || '(none)', mono: true }, { v: r.address, mono: true }, { v: r.service || '' },
          { v: grouped(r.attempts), mono: true }, { v: r.last, mono: true }]
      })));
    }
    if (!d.snmpAuth) return;
    if (!s._ktReconcile) { p._fsSnmp = el('div', 'card-sub'); body.appendChild(p._fsSnmp); }
    p._fsSnmp.textContent = snmpRefusalWords(d.snmpAuth);
  }

  // ---- Open connections ----

  // TCP connections into the switch and the ports it listens on
  // (rlTcpSessionTable, rlUdpSessionTable). A port the switch names no
  // application for gets its usual name.
  const PORT_WORDS = { 22: 'SSH', 23: 'Telnet', 67: 'DHCP', 69: 'TFTP', 80: 'HTTP', 123: 'NTP', 161: 'SNMP', 162: 'SNMP traps', 443: 'HTTPS', 514: 'Syslog', 546: 'DHCPv6 client', 1812: 'RADIUS', 49: 'TACACS+' };
  const hostPort = (a, port) => (String(a).indexOf(':') >= 0 ? '[' + a + ']' : a) + ':' + port;
  const anyAddr = (a) => a === '0.0.0.0' || a === '::';

  // TCP/UDP Services' two tables: every session and listening port the switch
  // names, as its page has them.
  function paintServiceTables(s, body, p, c, tcp) {
    const svc = (x) => ({ v: x.app || PORT_WORDS[x.localPort] || 'Not named' });
    const fam = (x) => (String(x.local).indexOf(':') >= 0 ? '6' : '');
    const addr = (a) => ({ v: a == null || a === '' ? '—' : (anyAddr(a) ? 'All' : a), mono: true });
    const port = (n) => ({ v: n ? String(n) : '—', mono: true });
    const udp = (c && c.udp) || [];
    if (!c) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its services.')); return; }
    mountInto(body, s, p, 'svc:tcp', ['Service name', 'Type', 'Local IP address', 'Local port', 'Remote IP address', 'Remote port', 'State'], tcp.map((t) => ({
      key: 'st:' + hostPort(t.local, t.localPort) + '<' + hostPort(t.remote, t.remotePort),
      cells: [svc(t), { v: 'TCP' + fam(t) }, addr(t.local), port(t.localPort), addr(t.remote), port(t.remotePort),
        { pill: t.state === 'open' ? 'good' : 'idle', v: sentenceCase(t.state === 'open' ? 'established' : t.state || 'unknown') }]
    })), { empty: 'The switch listed no TCP service.' });
    if (!s._ktReconcile) body.appendChild(subHead('UDP Service Table', '').node);
    mountInto(body, s, p, 'svc:udp', ['Service name', 'Type', 'Local IP address', 'Local port'], udp.map((u, i) => ({
      key: 'su:' + i + ':' + hostPort(u.local, u.localPort), cells: [svc(u), { v: 'UDP' + fam(u) }, addr(u.local), port(u.localPort)]
    })), { empty: 'The switch listed no UDP service.' });
  }

  function paintConnectionsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'open connections');
    if (!d) return;
    const c = d.connections;
    const tcp = (c && c.tcp) || [];
    if ((pageSpecOf(s, 'conns') || {}).view === 'tables') { paintServiceTables(s, body, p, c, tcp); return; }
    const open = tcp.filter((t) => t.state !== 'listening');
    // One listening row per protocol and port, with the address families it listens on.
    const listen = new Map();
    const addListen = (proto, x) => {
      const k = proto + ':' + x.localPort;
      const r = listen.get(k) || { key: 'ln:' + k, proto, port: x.localPort, app: '', where: new Set() };
      r.app = r.app || x.app || '';
      r.where.add(anyAddr(x.local) ? (x.local === '::' ? 'IPv6' : 'IPv4') : x.local);
      listen.set(k, r);
    };
    tcp.filter((t) => t.state === 'listening').forEach((t) => addListen('TCP', t));
    ((c && c.udp) || []).forEach((u) => addListen('UDP', u));
    const ports = Array.from(listen.values()).sort((a, b) => a.proto.localeCompare(b.proto) || a.port - b.port);
    const shape = !c ? 'none' : (open.length ? 'o' : '') + (ports.length ? 'l' : '');
    if (s._ktReconcile && p._cnShape !== shape) { s._ktStructural = true; return; }
    p._cnShape = shape;
    if (!c) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its connections.')); return; }
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };

    sub('Connected now', open.length ? nOf(open.length, 'connection', 'connections') + ' to the switch. This app talks SNMP, which has no connection, so it is not listed.' : '');
    if (open.length) {
      mountInto(body, s, p, 'logs:conns', ['From', 'To', 'Service', 'State'], open.map((t) => ({
        key: 'cn:' + hostPort(t.remote, t.remotePort) + '>' + hostPort(t.local, t.localPort),
        cells: [{ v: hostPort(t.remote, t.remotePort), mono: true }, { v: hostPort(t.local, t.localPort), mono: true },
          { v: t.app || PORT_WORDS[t.localPort] || '' },
          { pill: t.state === 'open' ? 'good' : 'idle', v: sentenceCase(t.state || 'unknown') }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No one is connected over SSH, Telnet or the web pages now. This app talks SNMP, which has no connection.'));

    sub('Listening', ports.length ? 'The services the switch answers on. SSH, Telnet and the web pages are turned on and off in Users and access.' : '');
    if (ports.length) {
      mountInto(body, s, p, 'logs:listen', ['Service', 'Port', 'Protocol', 'On'], ports.map((r) => ({
        key: r.key,
        cells: [{ v: r.app || PORT_WORDS[r.port] || 'Not named' }, { v: String(r.port), mono: true }, { v: r.proto },
          { v: Array.from(r.where).join(', ') }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch listed no listening ports.'));
  }

  // ---- Unexpected restarts ----

  // When the switch last started (its up-time), the restarts the switch
  // lists as unexpected (rlSyslogUnexpectedRestartTable), and the crash
  // report it writes to flash as fatal_txt, from the flash listing. On .253
  // (4.1.9.92) a crash on 3 Dec 2026 wrote fatal_txt and left the list
  // empty, so the list alone is not the whole story (SWITCH-NOTES). The
  // report is read only on request: reading a file takes a TFTP copy.
  // s._fatal = { name, text, error }
  const fatalFile = (s) => (((s._flash && s._flash.data && s._flash.data.files) || [])
    .find((f) => !f.isDir && /^fatal/i.test(String(f.name || '').replace(/^flash:(\/\/)?/i, ''))) || null);

  // ---- Remote Log Servers ----

  const FACILITIES = ['local0', 'local1', 'local2', 'local3', 'local4', 'local5', 'local6', 'local7'];
  const FACILITY_BY_CODE = { 16: 'local0', 17: 'local1', 18: 'local2', 19: 'local3', 20: 'local4', 21: 'local5', 22: 'local6', 23: 'local7' };

  function openLogServerForm(s, x) {
    openTabbedPopout(s, x ? 'Log server · ' + x.address : 'Add remote log server', [{ label: x ? 'Edit' : 'Add remote log server', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('Remote log server');
      const server = textInput(x ? x.address : '', '192.0.2.10 or logs.example.com'); server.setAttribute('aria-label', 'Log server IP address or name');
      if (x) server.disabled = true;   // the address is the row's identity
      const proto = choicePick([{ label: 'UDP', value: 'udp' }, { label: 'TCP', value: 'tcp' }], (x && x.protocol) || 'udp', 'Protocol');
      const port = numberBox(String((x && x.udpPort) || 514), 1, 65535, 'Port');
      const fac = selectInput(FACILITIES.map((f) => ({ label: f.replace('local', 'Local '), value: f })), (x && FACILITY_BY_CODE[x.facility]) || 'local7'); fac.setAttribute('aria-label', 'Facility');
      const desc = textInput((x && x.description) || '', 'optional'); desc.maxLength = 64; desc.setAttribute('aria-label', 'Description, up to 64 characters');
      const sev = selectInput(LOG_LEVELS.filter(([v]) => v !== 'off').map(([value, label]) => ({ label, value })), (x && x.severityName) || 'info'); sev.setAttribute('aria-label', 'Minimum severity');
      sec.body.appendChild(field('Log server IP address/name', server));
      sec.body.appendChild(field('Protocol', proto.node));
      sec.body.appendChild(numberField('Port', port, 514));
      sec.body.appendChild(field('Facility', fac));
      sec.body.appendChild(field('Description', desc));
      sec.body.appendChild(field('Minimum severity', sev));
      form.appendChild(sec.sec);
      const { actions, apply } = applyActions(x ? 'Apply' : 'Add server');
      const msg = el('div', 'port-detail-msg');
      apply.addEventListener('click', (e) => {
        clear(msg);
        if (!server.value.trim()) { msg.appendChild(errLine('Enter the server\u2019s IPv4 address or name.')); return; }
        const v = { protocol: proto.value(), port: Number(port.value) || 514, facility: fac.value, description: desc.value.trim(), severity: sev.value };
        if (!x) { panelWrite('logs', e.currentTarget, s, '/api/syslog/servers/add', Object.assign({ server: server.value.trim() }, v), 'Add remote log server', () => close()); return; }
        const was = { protocol: x.protocol || 'udp', port: x.udpPort, facility: FACILITY_BY_CODE[x.facility], description: x.description || '', severity: x.severityName };
        for (const k of Object.keys(v)) if (v[k] === was[k]) delete v[k];
        if (!Object.keys(v).length) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('logs', e.currentTarget, s, '/api/syslog/servers/edit', Object.assign({ index: x.index }, v), 'Change the log server', () => close());
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      server.focus();
    } }], []);
  }

  // A source interface picker (rlSourceAddressSelectionTable): Auto, or an
  // interface with an address of that version. now is { v4, v6 }, each an
  // ifIndex or 0; write(btn, payload, label) sends the choice.
  function sourceIfRow(s, key, title, app, version, now, editable, write) {
    const cur = Number((now || {})['v' + version]) || 0;
    const v6 = (s._v6Set && s._v6Set.data && s._v6Set.data.rlAddresses) || [];
    const at = version === 6 ? v6.map((a) => a.ifIndex) : ipv4Addresses(s).filter((a) => a.real).map((a) => a.ifIndex);
    const opts = [{ label: 'Auto', value: '0' }].concat(Array.from(new Set(at.concat(cur ? [cur] : []).map(Number))).sort((a, b) => a - b).map((n) => ({ label: l3Iface(s, n).name, value: String(n) })));
    return settingRow(key, title, 'The interface whose IPv' + version + ' address these messages come from. Auto uses the one each leaves by.',
      editable ? { cellNode: selectSet(opts, String(cur), (v, btn) => write(btn, { app, version, ifIndex: Number(v) }, 'Set the ' + title), title), sig: 'src:' + cur + ':' + opts.length } : { v: opts.find((o) => o.value === String(cur)).label });
  }

  function paintLogServersPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'the remote log servers');
    if (!d) return;
    setHeadActions(p, s.target ? headBtn('+ Add', () => openLogServerForm(s), 'Add a remote log server') : null);
    const src = d.sources && d.sources.syslog;
    if (src) {
      if (!s._ktReconcile && s.target) panelEnsure(s, 'ipv6');
      const write = (btn, body2, label) => panelWrite('logs', btn, s, '/api/source-interface', body2, label);
      mountSettings(body, s, p, 'logs:source', [4, 6].map((v) => sourceIfRow(s, 'src' + v, 'IPv' + v + ' source interface', 'syslog', v, src, !!s.target, write)));
    }
    const rows = (d.servers || []).filter((x) => x.table === 'snmpSyslogCollectorTable' || x.address);
    noteOrTable(s, body, p, rows, 'The switch sends its log to no server.',
      'The servers the switch sends its log messages to.',
      () => mountInto(body, s, p, 'logs:servers', ['Log server', 'Protocol', 'Port', 'Facility', 'Description', 'Minimum severity', ''], rows.map((x) => ({
        key: 'srv:' + x.table + ':' + x.index,
        cells: [{ v: x.address, mono: true }, { v: String(x.protocol || 'udp').toUpperCase() }, { v: x.udpPort != null ? String(x.udpPort) : '514', mono: true },
          { v: FACILITY_BY_CODE[x.facility] ? FACILITY_BY_CODE[x.facility].replace('local', 'Local ') : '\u2014' },
          { v: x.description || '\u2014' }, { v: SEVERITY_WORDS[x.severityName] || '\u2014' },
          { cellNode: actGroup([x.table === 'snmpSyslogCollectorTable' ? actBtn('Edit', () => openLogServerForm(s, x), '', 'Change how the log is sent to ' + x.address) : null, actBtnConfirm('Delete', (e) => panelWrite('logs', e.currentTarget, s, '/api/syslog/servers/delete', { table: x.table, index: x.index }, 'Delete ' + x.address), 'danger',
            'Stop sending the log to ' + x.address)]), sig: 'del' }]
      }))));
  }

  function paintRestartsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'the restart history');
    if (!d) return;
    const r = d.restarts || {};
    const rows = r.entries || [];
    const f = fatalFile(s);
    const shown = s._fatal && f && s._fatal.name === f.name ? s._fatal : null;
    const shape = (rows.length ? 'r' : '') + (f ? 'f' : '') + (shown ? (shown.error ? 'e' : 't') : '');
    if (s._ktReconcile && p._rsShape !== shape) { s._ktStructural = true; return; }
    p._rsShape = shape;
    if (!s._ktReconcile) { p._rsNote = el('div', 'card-sub'); body.appendChild(p._rsNote); }
    const up = uptimeTicks(s);
    p._rsNote.textContent = (up == null ? 'Up-time not reported.' : 'Last started ' + upWords(up) + ' ago.') + ' ' + (rows.length
      ? nOf(rows.length, 'restart', 'restarts') + ' the switch lists as unexpected, newest first, with what it logged as it went down. Times are the switch\u2019s clock.'
      : (r.pending ? 'The switch says it restarted unexpectedly but kept no message about it.' : 'The switch\u2019s list of unexpected restarts is empty' +
        (f ? ', but it saved a crash report.' : '. Some crashes leave it empty; the switch then saves a crash report on flash, and none is there now.')));
    if (rows.length) mountInto(body, s, p, 'logs:restarts', LOG_COLS, logRows(rows, 'rs:'), { cls: 'log-table' });
    if (!f) return;
    if (!s._ktReconcile) {
      const when = [f.date, f.time].filter(Boolean).join(' ');
      const show = actBtn(shown ? 'Read again' : 'Show report', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Show report', spinLabel: 'Reading\u2026',
        run: () => flashFetch(s, f.name),
        ok: (x) => x && x.ok,
        onApplied: (x) => { s._fatal = { name: f.name, text: new TextDecoder().decode(x.bytes) }; },
        error: (x) => (x && x.error) || 'the switch gave no reason',
        settle: () => { repaintPanel(s, 'restarts'); return Promise.resolve(); }
      }), 'primary', 'Copy the crash report off flash and show it');
      const dl = actBtn('Download', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Download', spinLabel: 'Fetching\u2026',
        run: () => flashDownload(s, f.name),
        ok: (x) => x && x.ok,
        error: (x) => (x && x.error) || 'the switch gave no reason'
      }), null, 'Save the crash report');
      body.appendChild(subHead('Crash report on flash', '', [show, dl]).node);
      body.appendChild(el('div', 'card-sub', 'The switch wrote ' + bareFlashName(f.name) + (when ? ' on ' + when : '') +
        (f.size != null ? ' (' + fmtFlashSize(Number(f.size)) + ')' : '') + '. It stays on flash until it is deleted in Firmware and files.'));
      if (shown && shown.text != null) { const pre = el('pre', 'fatal-report', shown.text.replace(/\r\n?/g, '\n')); body.appendChild(pre); }
    }
  }
