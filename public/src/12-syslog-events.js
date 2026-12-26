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
   * Live tail: traps, syslog and new rows in the switches' own logs, over one
   * stream for every switch this page holds. The browser allows six
   * connections to one address, and a stream keeps its own for good, so a
   * stream per switch leaves none for anything else once a few are open.
   *
   * A stream names its switches when it opens. When they change, the new one
   * opens before the old one closes, so nothing sent in between is missed.
   * Whatever both carried is taken once (`seen`).
   */
  let live = null;        // { es, hosts, seen }: the stream in use
  let liveNext = null;    // the one opening in its place
  let liveTimer = null;

  function startLive(s) {
    if (!s.host) return;
    s.live = true;
    if (!liveTimer) liveTimer = setTimeout(() => { liveTimer = null; syncLive(); }, 100);
  }

  function syncLive() {
    const hosts = Array.from(new Set(allSwitches().filter((s) => s.live && s.host).map((s) => s.host))).sort().join(',');
    if (!hosts || hosts === (liveNext || live || {}).hosts) return;
    if (liveNext) liveNext.es.close();
    if (live) live.seen = [];
    const next = liveNext = { es: new EventSource(withPagePass('/api/live?hosts=' + encodeURIComponent(hosts))), hosts, seen: null, skip: [] };
    next.es.onopen = () => {
      if (liveNext !== next) return;   // the same stream reconnecting
      if (live) { live.es.close(); next.skip = live.seen; }
      live = next;
      liveNext = null;
      appLog('info', 'Live stream opened', { hosts });
    };
    // The browser opens a dropped stream again by itself, but gives up on
    // one the server refused.
    next.es.onerror = () => {
      if (next.es.readyState !== EventSource.CLOSED || (next !== liveNext && next !== live)) return;
      appLog('warn', 'Live stream refused; trying again', { hosts });
      if (next === liveNext) liveNext = null; else live = null;
      if (!liveTimer) liveTimer = setTimeout(() => { liveTimer = null; syncLive(); }, 3000);
    };
    next.es.onmessage = (ev) => {
      if (next.seen) next.seen.push(ev.data);
      const at = next.skip.indexOf(ev.data);
      if (at >= 0) { next.skip.splice(at, 1); return; }
      let m;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      for (const s of allSwitches()) {
        if (!s.live || s.host !== m.host) continue;
        if (m.trap || m.message) (s._lately = (s._lately || []).slice(-299)).push({ at: Date.now(), trap: !!m.trap, m: m.trap || m.message });
        if (m.trap) onTrapMessage(s, m.trap);
        else onSyslogMessage(s, m);
      }
    };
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

  /** A list of messages asked for at `from`, with the live ones that came while its answer was on its way. */
  function withLately(s, body, from, trap) {
    if (!body || !Array.isArray(body.messages)) return body;
    const has = new Set(body.messages.map((m) => JSON.stringify(m)));
    const missed = (s._lately || []).filter((x) => x.at >= from && x.trap === trap && (trap || syslogMatches(s, x.m)) && !has.has(JSON.stringify(x.m)));
    for (const x of missed) body.messages.unshift(x.m);
    body.total = (body.total || 0) + missed.length;
    if (!trap) body.matched = (body.matched || 0) + missed.length;
    return body;
  }

  function onSyslogMessage(s, payload) {
    if (payload && payload.logEntry) { onSwitchLogEntry(s, payload); return; }
    const m = payload.message;
    if (!s.syslog) s.syslog = { messages: [], total: 0, held: 0, matched: 0 };
    s.syslog.total = payload.total !== undefined ? payload.total : (s.syslog.total + 1);
    s.syslog.lastAt = m.at;
    // A message that says a part of the switch changed re-reads it, as a
    // trap of that kind does (the server named the part: refresh).
    if (m && m.refresh) onTrap(s, { name: m.mnemonic || 'syslog', refresh: m.refresh });

    if (!syslogMatches(s, m)) { paintSyslogLiveState(s); return; }

    s.syslog.messages.unshift(m);
    s.syslog.matched = (s.syslog.matched || 0) + 1;
    if (s.syslog.messages.length > 300) s.syslog.messages.pop();

    // The list pages, so a new message repaints it.
    repaintSyslog(s);
    paintSyslogLiveState(s);
  }

  /**
   * A new row in the switch's own log. The server watches the log while this
   * page is open, so a change the switch logs shows here within seconds even
   * when the switch sends no syslog or trap: into Events now, and a re-read
   * of the part it names (the server named it: refresh).
   */
  function onSwitchLogEntry(s, payload) {
    const e = payload.logEntry;
    const d = s._logs && s._logs.data;
    if (e && d && !d.error && Array.isArray(d.entries) && !d.entries.some((x) => x.index === e.index)) {
      d.entries.push(e);
      if (d.entries.length > 1000) d.entries.shift();
      repaintSyslog(s);
    }
    if (payload.refresh) onTrap(s, { name: (e && e.mnemonic) || 'switch log', refresh: payload.refresh });
  }

  /** Update just the counter and the live badge, without a repaint. */
  function paintSyslogLiveState(s) {
    if (s.syslogCountEl && s.syslogCountEl.isConnected && s.syslog) {
      s.syslogCountEl.textContent = nOf((s.syslog.total || 0).toLocaleString(), 'message') + ' from ' + s.host +
        (s.syslog.lastAt ? '  \u00b7  last ' + timeOf(s.syslog.lastAt, true) : '');
    }

  }

  /** Just the fetch, so the merged panel can await it without repainting. */
  function fetchSyslog(s, listOnly) {
    const from = Date.now();
    const body = { host: s.host, limit: 300, maxSeverity: s.syslogSeverity, search: s.syslogSearch };
    return Promise.all([
      fetch('/api/syslog/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      }).then((r) => r.json()),
      s.target && !listOnly
        ? fetch('/api/syslog/collectors', {
            method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target: s.target })
          }).then((r) => r.json()).catch((e) => ({ error: e.message }))
        : Promise.resolve(null)
    ]).then(([messages, collectors]) => {
      s.syslog = withLately(s, messages, from, false);
      if (collectors) s.syslogCollectors = collectors;
    }).catch((e) => { s.syslogError = e.message; });
  }

  function loadSyslog(s, panel) {
    const from = Date.now();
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
      s.syslog = withLately(s, messages, from, false);
      if (collectors) s.syslogCollectors = collectors;
      repaintSyslog(s);
    }).catch((e) => {
      s.syslogBusy = false;
      s.syslogError = e.message;
      repaintSyslog(s);
    });
  }

  // Messages come in bursts: one repaint a frame, and none for a page that is not open.
  function repaintSyslog(s) {
    if (s._syslogDue) return;
    s._syslogDue = requestAnimationFrame(() => { s._syslogDue = 0; repaintSyslogNow(s); });
  }
  function repaintSyslogNow(s) {
    const panel = s.panels.find((p) => p.kind === 'builtin' && p.key === 'events');
    if (panel && panel._body && !panelPutAway(s, panel)) {
      const keep = panel._body.scrollTop;
      paintPanelBody(s, panel);
      panel._body.scrollTop = keep;
    }
  }

  /**
   * Events: syslog, traps and the app's own records in one list.
   *
   * They answer the same question from three sides -- what the switch wrote
   * down, what it interrupted us about, and what this app saw happen to it
   * -- and keeping them apart meant reading several panels to reconstruct
   * one sequence. Merged by time, with a column saying which arrived how.
   */
  function loadEvents(s, p, listOnly) {
    const from = Date.now();
    // listOnly (a search, a severity) asks the app alone: where the switch
    // sends its messages has not changed.
    // Every source, then paint once they are all in: half-populated
    // repaints in quick succession are worse than one complete one.
    Promise.all([
      fetchSyslog(s, listOnly),
      fetch('/api/traps/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ host: s.host, limit: 300 })
      }).then((r) => r.json()).catch(() => null),
      s.target && !listOnly
        ? fetch('/api/traps/recipient', {
            method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target: s.target })
          }).then((r) => r.json()).catch((e) => ({ error: e.message }))
        : Promise.resolve(null),
      loadAppEvents(s)
    ]).then(([, trapData, recipient]) => {
      s.traps = withLately(s, trapData, from, true);
      if (recipient) s.trapRecipient = recipient;
      if (p._body) paintPanelBody(s, p);
    });
  }

  // What the app itself recorded about the switch (the collector's event
  // log, docs/STORAGE.md): it stopped answering, restarted, had an alert
  // raised or cleared, its configuration changed. A Windows notification is
  // gone once dismissed; this is where it can be looked up. Their times are
  // the app's, so real UTC. The newest are kept, about as many as the page
  // holds of each other source.
  const APP_EVENTS_KEPT = 300;

  // Why a switch stopped answering, when it is more than silence: worked out
  // once for each wording (plainError logs what it rewrites).
  const DOWN_REASONS = {};
  function downReason(error) {
    if (!error || /^unreachable$|timed out|no response/i.test(error)) return '';
    if (DOWN_REASONS[error] === undefined) DOWN_REASONS[error] = ' ' + sentenceCase(plainError(error));
    return DOWN_REASONS[error];
  }

  /** One of the app's records as a row, in words; null for one that is no news. */
  function appEventRow(e) {
    const row = (severity, what, detail) => ({ at: e.at, kind: 'app', severity, what, detail });
    switch (e.type) {
      case 'reachability':
        if (e.state === 'up') return row('info', 'Answering again', 'The switch answers again.');
        return row('critical', 'Not answering', 'The switch stopped answering.' + downReason(e.error));
      case 'reboot': {
        const up = uptimeNumber(e.fromTicks);
        return row('warning', 'Restarted', 'The switch restarted' + (up ? ' after ' + up.join(' ') + ' up.' : '.'));
      }
      case 'alert':
        // The first look after the app starts finds what was already there
        // (initial), and "ok" is the verdict that nothing is wrong.
        if (e.initial || e.severity === 'ok') return null;
        return e.state === 'cleared' ? row('info', e.area || 'Alert', 'Cleared: ' + e.message)
          : row(e.severity || 'warning', e.area || 'Alert', e.message);
      case 'config-change': return row('notice', 'Running config', 'The running configuration changed.');
    }
    return null;
  }

  /** Read the app's records (nothing is asked of the switch). Resolves to whether there is a new one. */
  function loadAppEvents(s) {
    const st = s._appEvents = s._appEvents || { rows: [] };
    if (st.busy) return st.busy;
    st.at = Date.now();
    st.reachable = s.reachable;
    const newest = () => !!st.loaded + ' ' + st.rows.length + JSON.stringify(st.rows[0] || null) + (st.error || '');
    const had = newest();
    // More than are kept, for the ones left out; one older file, so the list
    // does not empty when the log starts a new one.
    st.busy = fetch('/api/events?limit=1000&generations=1&host=' + encodeURIComponent(s.host))
      .then((r) => r.json())
      .then((b) => {
        if (!b || !Array.isArray(b.events)) throw new Error((b && b.error) || 'no answer.');
        st.rows = b.events.map(appEventRow).filter(Boolean).slice(-APP_EVENTS_KEPT).reverse();
        st.error = null;
      })
      .catch((e) => { st.error = e.message; })
      .then(() => { st.busy = null; st.loaded = true; return newest() !== had; });
    return st.busy;
  }

  /**
   * Keep the lists that show the app's records current: called when they are
   * drawn and with every 30-second check (paintShell), at once when the
   * switch stops answering or answers again.
   */
  function followAppEvents(s) {
    const st = s._appEvents;
    if (!s.host || (st && st.busy)) return;
    if (st && st.reachable === s.reachable && Date.now() - st.at < 10000) return;
    loadAppEvents(s).then((changed) => {
      if (!changed) return;
      repaintPanel(s, 'events');
      paintRecentEvents(s);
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
    // Which sources to show. Traps are off until the user ticks them.
    // Initialised once so the choice persists across repaints.
    if (!s.eventSources) s.eventSources = { syslog: true, app: true, trap: false };
    const rows = [];
    const most = s.syslogSeverity !== undefined && s.syslogSeverity !== null && s.syslogSeverity !== '' ? Number(s.syslogSeverity) : null;
    const search = String(s.syslogSearch || '').toLowerCase();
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
    if (s.eventSources.app) {
      for (const r of (s._appEvents && s._appEvents.rows) || []) {
        if (most !== null && SEVERITY_NUMBER[r.severity] > most) continue;
        if (search && (r.what + ' ' + r.detail).toLowerCase().indexOf(search) < 0) continue;
        rows.push(r);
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

  /** The day of a time, with the year when it is not this one. */
  function dayWords(d, utc) {
    const other = (utc ? d.getUTCFullYear() : d.getFullYear()) !== new Date().getFullYear();
    return dateForm(Object.assign({ day: 'numeric', month: 'short' }, other && { year: 'numeric' }, utc && { timeZone: 'UTC' })).format(d);
  }

  /** A time as the page shows it, in local time or UTC: the clock alone today, with the day before that. */
  function eventTime(at, utc, noSecs) {
    if (!at) return '';
    const d = new Date(at), now = new Date();
    if (isNaN(d)) return '';
    const today = utc ? d.toISOString().slice(0, 10) === now.toISOString().slice(0, 10) : d.toDateString() === now.toDateString();
    return (today ? '' : dayWords(d, utc) + ', ') + timeOf(d, !noSecs, utc);
  }

  // The search box is one box for as long as the switch is open: the list is
  // drawn again with every search and every message that arrives, and a new
  // box each time would lose what is being typed (paintPanelBody gives it the
  // cursor back).
  function eventSearch(s) {
    if (s._eventSearch) return s._eventSearch;
    const search = s._eventSearch = document.createElement('input');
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
        if (p) loadEvents(s, p, true);
      }, 250);
    });
    return search;
  }

  function paintEventsPanel(s, body) {
    startLive(s);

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
        // With a list to show already, it stays, and the search box with it.
        if (!s.syslog) { body.appendChild(el('div', 'empty-state', 'Reading events\u2026')); return; }
      }
    } else s.eventsLoading = false;
    // The switch's own log rides the logs reader; Events repaints when it
    // lands (ALSO_READS).
    if (s.target) panelEnsure(s, 'logs');
    followAppEvents(s);

    const rows = eventRows(s);
    const receiver = (s.syslog && s.syslog.receiver) || null;

    const bar = el('div', 'syslog-bar');
    const counts = [];
    if (s.syslog && s.syslog.total) counts.push(s.syslog.total.toLocaleString() + ' syslog');
    const inMemory = (s._logs && s._logs.data && s._logs.data.entries) || [];
    if (inMemory.length) counts.push(nOf(inMemory.length.toLocaleString(), 'message') + ' in the switch\u2019s log');
    if (s.traps && s.traps.total) counts.push(nOf(s.traps.total.toLocaleString(), 'trap'));
    const said = counts.length ? [counts.join('  \u00b7  ') + '  from ' + s.host] : [];
    const ours = s._appEvents || { rows: [] };
    if (ours.rows.length) said.push(nOf(ours.rows.length, 'app record'));
    bar.appendChild(el('span', 'card-sub', said.join('  \u00b7  ')));
    body.appendChild(bar);

    // The offer to point the switch at us belongs here, since this is
    // where its messages would appear.
    const cfg = s.syslogCollectors;
    if (cfg && !cfg.error && !cfg.configured && !(cfg.heard && cfg.heard.total)) {
      body.appendChild(buildSyslogOffer(s, cfg));
    }
    // Traps are how the pages follow the switch as it changes: offer to
    // point them here too when the switch does not send them.
    const tr = s.trapRecipient;
    if (tr && !tr.error && (!tr.configured || trapKindsOff(tr))) {
      body.appendChild(buildTrapOffer(s, tr));
    }
    if (ours.error) body.appendChild(errLine('Could not read the app\u2019s own records: ' + ours.error));
    if (s.trapConfigError) body.appendChild(errLine('Could not point the switch\u2019s traps here: ' + s.trapConfigError));

    const tools = el('div', 'event-tools');

    // Source selector (eventRows sets the defaults): traps opt-in.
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
    srcWrap.appendChild(srcBox('app', 'App'));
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
      if (p) loadEvents(s, p, true);
    });
    tools.appendChild(sev);

    const search = eventSearch(s);
    tools.appendChild(search);
    body.appendChild(tools);

    if (!rows.length) {
      body.appendChild(el('div', 'empty-state', receiver && receiver.listening
        ? 'No events from ' + s.host + '.'
        : 'No events from ' + s.host + '. The syslog and trap receivers are not running.'));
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
    withConfirm(go, () => configureSyslog(s, sev.value), { danger: true });
    row.appendChild(go);
    box.appendChild(row);
    return box;
  }

  /** The kinds of trap the pages use that the switch has turned off (LLDP neighbours, PoE). */
  function trapKindsOff(tr) {
    const k = tr && tr.kinds;
    return !!(k && ((k.lldpPortsOff || 0) + (k.poeGroupsOff || 0) > 0));
  }

  /**
   * The offer to make this app one of the switch's trap recipients, and to
   * turn on the traps for LLDP neighbours and PoE that the switch leaves off,
   * so the pages show those changes within seconds.
   */
  function buildTrapOffer(s, tr) {
    const box = el('div', 'cfg-sync');
    const k = tr.kinds || {};
    const off = [];
    if (k.lldpPortsOff) off.push('new or lost LLDP neighbours (' + nOf(k.lldpPortsOff, 'port') + ')');
    if (k.poeGroupsOff) off.push('PoE changes');
    box.appendChild(el('div', 'card-sub', !tr.configured ? 'This switch is not sending its traps here.'
      : 'This switch sends its traps here, but sends none for ' + off.join(' or ') + '.'));
    const row = el('div', 'cfg-confirm');
    row.style.display = 'flex';
    const label = tr.configured ? 'Turn on these traps' : 'Send traps here';
    const go = el('button', 'btn', s.trapConfigBusy ? 'Configuring\u2026' : label);
    go.type = 'button'; go.style.width = 'auto';
    go.disabled = !!s.trapConfigBusy;
    // Two taps (B8): the first arms the button, the second writes.
    withConfirm(go, () => configureTraps(s), { danger: true });
    row.appendChild(go);
    box.appendChild(row);
    return box;
  }

  function configureTraps(s) {
    s.trapConfigBusy = true; s.trapConfigError = null;
    repaintSyslog(s);
    appLog('info', 'Configuring switch to send traps here', { host: s.host });
    return fetch('/api/traps/configure', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target })
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        s.trapConfigBusy = false;
        if (!ok || !body || body.error || !body.configured || trapKindsOff(body)) {
          s.trapConfigError = (body && body.error) || 'the switch did not list this app as a recipient afterwards.';
          appLog('error', 'Trap configuration failed', { host: s.host, message: s.trapConfigError });
          repaintSyslog(s);
          return;
        }
        s.trapRecipient = body;
        markConfigDirty(s);
        appLog('info', 'Switch configured to send traps here', { host: s.host, address: body.ourAddress, port: body.port });
        repaintSyslog(s);
      })
      .catch((e) => { s.trapConfigBusy = false; s.trapConfigError = e.message; repaintSyslog(s); });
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
