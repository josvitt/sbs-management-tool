  // =================================================================
  // 12-syslog-events.js: Syslog and Events panels.
  // =================================================================

  // ---------- syslog panel ----------
  // Two things at once: what has arrived from this switch, and whether the
  // switch is actually configured to send it. A log view that is silently
  // empty because nobody pointed the switch at it is worse than useless,
  // so the state of the plumbing is shown alongside the messages.
  const SEV_CLASS = {
    Emergency: 'crit', Alert: 'crit', Critical: 'crit', Error: 'crit',
    Warning: 'warn', Notice: 'good', Info: 'good', Debug: 'idle', Unknown: 'idle'
  };

  /**
   * Live tail. Server-sent events rather than polling: messages arrive as
   * the switch emits them, and the browser reconnects on its own if the
   * link drops. New rows are inserted into the existing table rather than
   * repainting the panel, so a busy switch does not make the page flicker
   * or fight whatever the user is reading.
   */
  function startSyslogStream(s) {
    if (!s.host || s.syslogStream) return;
    try {
      const es = new EventSource('/api/syslog/stream?host=' + encodeURIComponent(s.host));
      s.syslogStream = es;
      es.onopen = () => { s.syslogLive = true; paintSyslogLiveState(s); };
      es.onerror = () => { s.syslogLive = false; paintSyslogLiveState(s); };
      es.onmessage = (ev) => {
        let payload;
        try { payload = JSON.parse(ev.data); } catch (e) { return; }
        onSyslogMessage(s, payload);
      };
      appLog('info', 'Syslog live stream opened', { host: s.host });
    } catch (e) {
      appLog('warn', 'Could not open the syslog stream', { message: e.message });
    }
  }

  /** Does an incoming message survive the filters currently on screen? */
  function syslogMatches(s, m) {
    if (s.syslogSeverity !== undefined && s.syslogSeverity !== null && s.syslogSeverity !== '') {
      if (m.severity !== null && m.severity > Number(s.syslogSeverity)) return false;
    }
    if (s.syslogSearch) {
      if (String(m.raw || '').toLowerCase().indexOf(String(s.syslogSearch).toLowerCase()) < 0) return false;
    }
    return true;
  }

  function onSyslogMessage(s, payload) {
    const m = payload.message;
    if (!s.syslog) s.syslog = { messages: [], total: 0, held: 0, matched: 0 };
    s.syslog.total = payload.total !== undefined ? payload.total : (s.syslog.total + 1);
    s.syslog.lastAt = m.at;

    if (!syslogMatches(s, m)) { paintSyslogLiveState(s); return; }

    s.syslog.messages.unshift(m);
    s.syslog.matched = (s.syslog.matched || 0) + 1;
    if (s.syslog.messages.length > 300) s.syslog.messages.pop();

    // The list pages, so a new message repaints it.
    repaintSyslog(s);
    paintSyslogLiveState(s);
  }

  /** Update just the counter and the live badge, without a repaint. */
  function paintSyslogLiveState(s) {
    if (s.syslogCountEl && s.syslogCountEl.isConnected && s.syslog) {
      s.syslogCountEl.textContent = nOf((s.syslog.total || 0).toLocaleString(), 'message') + ' from ' + s.host +
        (s.syslog.lastAt ? '  \u00b7  last ' + timeOf(s.syslog.lastAt, true) : '');
    }

  }

  /** Just the fetch, so the merged panel can await it without repainting. */
  function fetchSyslog(s) {
    const body = { host: s.host, limit: 300, maxSeverity: s.syslogSeverity, search: s.syslogSearch };
    return Promise.all([
      fetch('/api/syslog/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      }).then((r) => r.json()),
      s.target
        ? fetch('/api/syslog/collectors', {
            method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target: s.target })
          }).then((r) => r.json()).catch((e) => ({ error: e.message }))
        : Promise.resolve(null)
    ]).then(([messages, collectors]) => {
      s.syslog = messages;
      if (collectors) s.syslogCollectors = collectors;
    }).catch((e) => { s.syslogError = e.message; });
  }

  function loadSyslog(s, panel) {
    s.syslogBusy = true;
    repaintSyslog(s);
    const body = { host: s.host, limit: 300, maxSeverity: s.syslogSeverity, search: s.syslogSearch };
    Promise.all([
      fetch('/api/syslog/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      }).then((r) => r.json()),
      s.target
        ? fetch('/api/syslog/collectors', {
            method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target: s.target })
          }).then((r) => r.json()).catch((e) => ({ error: e.message }))
        : Promise.resolve(null)
    ]).then(([messages, collectors]) => {
      s.syslogBusy = false;
      s.syslog = messages;
      if (collectors) s.syslogCollectors = collectors;
      repaintSyslog(s);
    }).catch((e) => {
      s.syslogBusy = false;
      s.syslogError = e.message;
      repaintSyslog(s);
    });
  }

  function repaintSyslog(s) {
    const panel = s.panels.find((p) => p.kind === 'builtin' && p.key === 'events');
    if (panel && panel._body) {
      const keep = panel._body.scrollTop;
      paintPanelBody(s, panel);
      panel._body.scrollTop = keep;
    }
  }

  /**
   * Events: syslog and traps in one list.
   *
   * They answer the same question over two transports -- one is what the
   * switch wrote down, the other what it interrupted us about -- and
   * keeping them apart meant reading two panels to reconstruct one
   * sequence. Merged by time, with a column saying which arrived how.
   */
  function loadEvents(s, p) {
    // Both sources, then paint once they are both in: two half-populated
    // repaints in quick succession is worse than one complete one.
    Promise.all([
      fetchSyslog(s),
      fetch('/api/traps/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ host: s.host, limit: 300 })
      }).then((r) => r.json()).catch(() => null)
    ]).then(([, trapData]) => {
      s.traps = trapData;
      if (p._body) paintPanelBody(s, p);
    });
  }

  // The switch's own log (the logs reader, 38-switch-log.js) in the same
  // list: what it holds in memory is the syslog it sent, so Events is the
  // one place to read either. Its time is the switch's clock,
  // "02-Dec-2026 18:00:02"; a message that also came in over syslog shows
  // once, as syslog.
  const SEVERITY_NUMBER = { emergency: 0, alert: 1, critical: 2, error: 3, warning: 4, notice: 5, info: 6, debug: 7 };
  const MONTHS = { jan: 0, feb: 1, mar: 2, apr: 3, may: 4, jun: 5, jul: 6, aug: 7, sep: 8, oct: 9, nov: 10, dec: 11 };
  function switchLogTime(t, utc) {
    const m = /^(\d{1,2})-([A-Za-z]{3})-(\d{4})\s+(\d{1,2}):(\d{2}):(\d{2})/.exec(String(t || '').trim());
    if (!m || MONTHS[m[2].toLowerCase()] === undefined) return null;
    const parts = [+m[3], MONTHS[m[2].toLowerCase()], +m[1], +m[4], +m[5], +m[6]];
    return utc ? new Date(Date.UTC(...parts)) : new Date(...parts);
  }
  // Log Settings > Log timestamp timezone: the switch writes its log in UTC
  // or its local time, and Events shows every time the same way.
  const eventsInUTC = (s) => !!(s._logs && s._logs.data && s._logs.data.settings && s._logs.data.settings.timestamp === 'utc');
  const bareText = (t) => String(t || '').replace(/^.*?%[A-Za-z0-9_]+-[A-Z]-[A-Za-z0-9_]+:\s*/, '').replace(/\s+/g, ' ').trim().toLowerCase();

  /** One row shape for every source, so the list reads as a single sequence. */
  function eventRows(s) {
    // Which sources to show. Default: syslog only — traps are off until the
    // user ticks them. Initialised once so the choice persists across repaints.
    if (!s.eventSources) s.eventSources = { syslog: true, trap: false };
    const rows = [];
    if (s.eventSources.syslog) {
      const sys = (s.syslog && s.syslog.messages) || [];
      const heard = [];
      for (const m of sys) {
        rows.push({
          at: m.at, kind: 'syslog', severity: m.severityName || 'info',
          what: m.mnemonic || m.severityName || 'message',
          detail: m.message
        });
        heard.push({ t: new Date(m.at).getTime(), text: bareText(m.message) });
      }
      const log = (s._logs && s._logs.data && !s._logs.data.error && s._logs.data.entries) || [];
      const most = s.syslogSeverity !== undefined && s.syslogSeverity !== null && s.syslogSeverity !== '' ? Number(s.syslogSeverity) : null;
      const search = String(s.syslogSearch || '').toLowerCase();
      for (const e of log) {
        const at = switchLogTime(e.time, eventsInUTC(s));
        const text = String(e.text || '').replace(/^%[A-Z0-9_]+-[A-Z]-[A-Za-z0-9_]+:\s*/, '');
        if (most !== null && SEVERITY_NUMBER[e.severity] !== undefined && SEVERITY_NUMBER[e.severity] > most) continue;
        if (search && (e.text + ' ' + e.app + ' ' + e.mnemonic).toLowerCase().indexOf(search) < 0) continue;
        const bare = bareText(e.text);
        // One syslog message stands for one log entry: the same text repeats
        // (a TFTP alert every 40 s on .253), so each one is matched once.
        const twin = at ? heard.find((h) => !h.used && h.text === bare && Math.abs(h.t - at.getTime()) < 120000) : null;
        if (twin) { twin.used = true; continue; }
        rows.push({
          at: at ? at.toISOString() : null, kind: 'switch log', severity: e.severity || 'info',
          what: e.mnemonic || e.app || e.severity || 'message',
          detail: text, key: 'log:' + e.index
        });
      }
    }
    if (s.eventSources.trap) {
      const traps = (s.traps && s.traps.messages) || [];
      for (const m of traps) {
        rows.push({
          at: m.at, kind: 'trap', severity: m.severity,
          what: m.name,
          detail: m.varbinds.map((v) => v.name.replace(/\.\d+$/, '') + ' ' + v.value).join('  \u00b7  ')
        });
      }
    }
    rows.sort((a, b) => (b.at ? new Date(b.at) : 0) - (a.at ? new Date(a.at) : 0));
    return rows;
  }

  /** The time of an event, in UTC or local time as the switch's Log timestamp timezone says: the clock alone today, with the day before that. */
  function eventTime(at, utc) {
    if (!at) return '';
    const d = new Date(at);
    if (isNaN(d)) return '';
    const zone = utc ? { timeZone: 'UTC' } : {};
    const day = (x) => x.toLocaleDateString([], Object.assign({ day: 'numeric', month: 'short', year: 'numeric' }, zone));
    const clock = timeOf(d, true, utc);
    return day(d) === day(new Date()) ? clock : d.toLocaleDateString([], Object.assign({ day: 'numeric', month: 'short' }, zone)) + ', ' + clock;
  }

  function paintEventsPanel(s, body) {
    startSyslogStream(s);
    startTrapStream(s);

    // Painting is not fetching. Expanding the panel calls straight in
    // here, so without this it draws an empty list from data nobody asked
    // for -- and then looks broken until the next refresh.
    // Either source missing is enough: a trap that arrived while this
    // panel was folded clears the held copy precisely so the next paint
    // goes and gets it.
    if ((!s.syslog || !s.traps) && !s.eventsLoading) {
      s.eventsLoading = true;
      const panel = s.panels.find((x) => x.key === 'events');
      if (panel) {
        loadEvents(s, panel);
        body.appendChild(el('div', 'empty-state', 'Reading events\u2026'));
        return;
      }
    }
    s.eventsLoading = false;
    // The switch's own log rides the logs reader; Events repaints when it
    // lands (ALSO_READS).
    if (s.target) panelEnsure(s, 'logs');

    const rows = eventRows(s);
    const receiver = (s.syslog && s.syslog.receiver) || null;

    const bar = el('div', 'syslog-bar');
    const counts = [];
    if (s.syslog && s.syslog.total) counts.push(s.syslog.total.toLocaleString() + ' syslog');
    const inMemory = (s._logs && s._logs.data && s._logs.data.entries) || [];
    if (inMemory.length) counts.push(nOf(inMemory.length.toLocaleString(), 'message') + ' in the switch\u2019s log');
    if (s.traps && s.traps.total) counts.push(nOf(s.traps.total.toLocaleString(), 'trap'));
    bar.appendChild(el('span', 'card-sub', counts.length
      ? counts.join('  \u00b7  ') + '  from ' + s.host : ''));
    body.appendChild(bar);

    // The offer to point the switch at us belongs here, since this is
    // where its messages would appear.
    const cfg = s.syslogCollectors;
    if (cfg && !cfg.error && !cfg.configured && !(cfg.heard && cfg.heard.total)) {
      body.appendChild(buildSyslogOffer(s, cfg));
    }

    const tools = el('div', 'event-tools');

    // Source selector: syslog on by default, traps opt-in.
    if (!s.eventSources) s.eventSources = { syslog: true, trap: false };
    const srcWrap = el('span', 'event-sources');
    const srcBox = (key, labelText) => {
      const lab = el('label', 'check-label');
      const cb = el('input'); cb.type = 'checkbox'; cb.checked = !!s.eventSources[key];
      cb.addEventListener('change', () => {
        s.eventSources[key] = cb.checked;
        s.eventsPage = 0;
        const p = s.panels.find((x) => x.key === 'events');
        if (p) paintPanelBody(s, p);   // re-render with the new source set
      });
      lab.appendChild(cb); lab.appendChild(el('span', '', labelText));
      return lab;
    };
    srcWrap.appendChild(srcBox('syslog', 'Syslog'));
    srcWrap.appendChild(srcBox('trap', 'Traps'));
    tools.appendChild(srcWrap);

    const sev = document.createElement('select');
    for (const [value, label] of [['', 'All severities'], ['3', 'Error and worse'],
      ['4', 'Warning and worse'], ['5', 'Notice and worse'], ['6', 'Info and worse']]) {
      const o = document.createElement('option');
      o.value = value; o.textContent = label;
      sev.appendChild(o);
    }
    sev.setAttribute('aria-label', 'Show severities');
    sev.value = s.syslogSeverity || '';
    sev.addEventListener('change', () => {
      s.syslogSeverity = sev.value;
      s.eventsPage = 0;
      const p = s.panels.find((x) => x.key === 'events');
      if (p) loadEvents(s, p);
    });
    tools.appendChild(sev);

    const search = document.createElement('input');
    search.type = 'search';
    search.className = 'search-input';
    search.placeholder = 'Search events\u2026';
    search.setAttribute('aria-label', 'Search events');
    search.value = s.syslogSearch || '';
    search.addEventListener('input', () => {
      s.syslogSearch = search.value;
      s.eventsPage = 0;
      clearTimeout(s.eventSearchTimer);
      s.eventSearchTimer = setTimeout(() => {
        const p = s.panels.find((x) => x.key === 'events');
        if (p) loadEvents(s, p);
      }, 250);
    });
    tools.appendChild(search);
    body.appendChild(tools);

    if (!rows.length) {
      body.appendChild(el('div', 'empty-state', receiver && receiver.listening
        ? 'Nothing from ' + s.host + ' yet \u2014 syslog and traps appear here as they arrive.'
        : 'Neither receiver is running, so nothing can arrive.'));
      return;
    }

    // 30 a page: the switch's log alone holds hundreds of messages. The
    // list repaints whole as messages arrive, so it keeps its page in
    // s.eventsPage; a new filter, search or source starts at page 1.
    const utc = eventsInUTC(s);
    body.appendChild(keyedTable(s, [utc ? 'Time (UTC)' : 'Time', 'Via', 'What', 'Detail'], rows.map((r, i) => ({
      key: r.key || (r.kind + ':' + r.at + ':' + i),
      cells: [{ v: eventTime(r.at, utc), mono: true }, { pill: r.kind === 'trap' ? 'info' : 'idle', v: r.kind },
        { pill: severityClass(r.severity), v: r.what }, { v: r.detail }]
    })), { pageSize: 30, cls: 'log-table', page: s.eventsPage || 0, onPage: (n) => { s.eventsPage = n; } }).node);
  }

  function severityClass(sev) {
    if (/emerg|alert|crit/i.test(sev)) return 'crit';
    if (/err|warn/i.test(sev)) return 'warn';
    return 'ok';
  }

  /** The offer to point the switch at us. Writes to the device, so it asks. */
  function buildSyslogOffer(s, cfg) {
    const box = el('div', 'cfg-sync');
    box.appendChild(el('div', 'card-sub',
      'This switch is not sending syslog here. ' + cfg.ourAddress +
      ' is not listed among its collectors' +
      (cfg.collectors && cfg.collectors.length
        ? ' (it has ' + nOf(cfg.collectors.length, 'other collector') + ' configured).'
        : ' (it has none configured).')));

    const row = el('div', 'cfg-confirm');
    row.style.display = 'flex';
    const sev = document.createElement('select');
    sev.className = 'interval-input';
    sev.style.width = 'auto';
    for (const [value, label] of [['3', 'Error and worse'], ['4', 'Warning and worse'],
      ['5', 'Notice and worse'], ['6', 'Info and worse'], ['7', 'Everything, including debug']]) {
      const o = document.createElement('option');
      o.value = value; o.textContent = label;
      sev.appendChild(o);
    }
    sev.value = '6';
    sev.setAttribute('aria-label', 'Send which severities');
    row.appendChild(el('span', 'card-sub', 'Send'));
    row.appendChild(sev);

    const go = el('button', 'btn', 'Configure this switch');
    go.type = 'button'; go.style.width = 'auto';
    // Two taps (B8): the first arms the button, the second writes.
    withConfirm(go, () => configureSyslog(s, sev.value), {
      danger: true,
      confirmText: () => 'Tap again to add ' + cfg.ourAddress + ':' + ((cfg.receiver && cfg.receiver.port) || 514) + ' to ' + s.host
    });
    row.appendChild(go);
    box.appendChild(row);
    return box;
  }

  function configureSyslog(s, severity) {
    s.syslogBusy = true; s.syslogError = null;
    repaintSyslog(s);
    appLog('info', 'Configuring switch to send syslog here', { host: s.host, severity });
    fetch('/api/syslog/configure', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target, severity: Number(severity) })
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        s.syslogBusy = false;
        if (!ok || body.error) {
          s.syslogError = body.error || 'Could not configure the switch.';
          appLog('error', 'Syslog configuration failed', { host: s.host, message: s.syslogError });
          repaintSyslog(s);
          return;
        }
        appLog('info', 'Switch configured to send syslog here', {
          host: s.host, address: body.address, port: body.port, severity: body.severityName
        });
        // Re-read so the panel proves the change rather than asserting it.
        loadSyslog(s);
      })
      .catch((e) => { s.syslogBusy = false; s.syslogError = e.message; repaintSyslog(s); });
  }
