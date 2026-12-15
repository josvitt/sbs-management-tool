  // =================================================================
  // 38-switch-log.js: the switch's own log and its unexpected restarts
  // (Events and logs), and the failed sign-ins it counts and the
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

  function paintSwitchLogPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'the switch’s log');
    if (!d) return;
    const entries = d.entries || [];
    const shape = entries.length ? 'e' : '';
    if (s._ktReconcile && p._slShape !== shape) { s._ktStructural = true; return; }
    p._slShape = shape;
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };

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
    p._slSwitch.textContent = 'In memory now.' + (counted.length ? ' The switch\u2019s own counters since it started: ' + counted.join(', ') + '.' : '');

    sub('Log Settings', 'The lowest severity it writes to each place. Changing it changes the running configuration.');
    const lv = d.levels || {};
    const opts = LOG_LEVELS.map(([value, label]) => ({ label, value }));
    const levelCell = (key, what) => (lv[key] == null ? { v: 'Not reported' } : {
      cellNode: selectSet(opts, lv[key], (v, btn) => panelWrite('logs', btn, s, '/api/logs/levels', { [key]: v }, 'Set what the ' + what + ' keeps'), 'Severities kept in the ' + what),
      sig: 'lvl:' + key + ':' + lv[key]
    });
    mountSettings(body, s, p, 'logs:levels', [
      settingRow('lvl:buffer', 'RAM memory logging', 'The messages listed below. Cleared when the switch restarts.', levelCell('buffer', 'memory log')),
      settingRow('lvl:flash', 'Flash memory logging', 'A log file that survives a restart' + (d.file && d.file.logged != null ? '; ' + grouped(d.file.logged) + ' messages written so far' : '') + '.', levelCell('flash', 'flash log')),
      settingRow('lvl:console', 'Console logging', 'The serial console. Set from the command line.', { v: LOG_LEVEL_WORDS[lv.console] || 'Not reported' })
    ]);

    sub('Messages', entries.length ? nOf(entries.length, 'message', 'messages') + ', newest first. Times are the switch’s clock.' : '');
    if (entries.length) {
      mountInto(body, s, p, 'logs:entries', LOG_COLS, logRows(entries, 'log:'), { pageSize: 50 });
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch has no messages in memory.'));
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

  function paintSigninsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'failed sign-ins');
    if (!d) return;
    const rows = d.failedSignins || [];
    const shape = (rows.length ? 'r' : '') + (d.snmpAuth ? 's' : '');
    if (s._ktReconcile && p._fsShape !== shape) { s._ktStructural = true; return; }
    p._fsShape = shape;
    if (!rows.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch has counted no failed sign-ins since it started.')); }
    else {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Sign-ins the switch refused, per user, address and way in, counted since it started. Times are the switch’s clock.'));
      mountInto(body, s, p, 'logs:failed', ['User', 'From', 'How', 'Attempts', 'Last'], rows.map((r) => ({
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

  function paintConnectionsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'logs', 'open connections');
    if (!d) return;
    const c = d.connections;
    const tcp = (c && c.tcp) || [];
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
    if (rows.length) mountInto(body, s, p, 'logs:restarts', LOG_COLS, logRows(rows, 'rs:'));
    if (!f) return;
    if (!s._ktReconcile) {
      const when = [f.date, f.time].filter(Boolean).join(' ');
      const show = actBtn(shown ? 'Read again' : 'Show report', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Show report', spinLabel: 'Reading\u2026',
        run: () => flashFetch(s, f.name),
        ok: (x) => x && x.ok,
        onApplied: (x) => { s._fatal = { name: f.name, text: new TextDecoder().decode(x.bytes) }; },
        error: (x) => (x && x.error) || 'unknown error',
        settle: () => { repaintPanel(s, 'restarts'); return Promise.resolve(); }
      }), 'primary', 'Copy the crash report off flash and show it');
      const dl = actBtn('Download', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Download', spinLabel: 'Fetching\u2026',
        run: () => flashDownload(s, f.name),
        ok: (x) => x && x.ok,
        error: (x) => (x && x.error) || 'unknown error'
      }), null, 'Save the crash report');
      body.appendChild(subHead('Crash report on flash', '', [show, dl]).node);
      body.appendChild(el('div', 'card-sub', 'The switch wrote ' + bareFlashName(f.name) + (when ? ' on ' + when : '') +
        (f.size != null ? ' (' + fmtFlashSize(Number(f.size)) + ')' : '') + '. It stays on flash until it is deleted in Firmware and files.'));
      if (shown && shown.text != null) { const pre = el('pre', 'fatal-report', shown.text.replace(/\r\n?/g, '\n')); body.appendChild(pre); }
    }
  }
