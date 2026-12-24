  // =================================================================
  // 52-stats-refresh.js: Refresh Rate and Refresh, as the switch's own
  // statistics pages have them (No Refresh, 15 sec, 30 sec, 60 sec), and
  // Port Utilization worked out between two of those reads.
  // =================================================================

  const REFRESH_RATES = [{ value: '0', label: 'No Refresh' }, { value: '15', label: '15 sec' }, { value: '30', label: '30 sec' }, { value: '60', label: '60 sec' }];

  // Port Utilization is worked out from the stats reader's byte counters.
  SHARES_READER.portutil = ['stats'];

  // s._rate = { panel key: seconds }, the choice for this session;
  // s._rateTimers = { panel key: interval id }, only for cards on screen.

  /** The states of the readers a statistics card draws from. */
  const rateStates = (s, key) => SHARES_READER[key].map((k) => s[k === 'capture' ? '_capture' : SERVER_PANELS[k].state] || {});

  /** Read a statistics card's readers again; the card reconciles as they land. */
  const rateRead = (s, key) => Promise.all(SHARES_READER[key].map((k) => (k === 'capture' ? captureLoad(s) : panelLoad(s, k))));

  /** When what the card shows was read: its own last read, or the full collection it came with. */
  function rateReadAt(s, key) {
    const st = rateStates(s, key)[0];
    if (!st.data || st.data.error) return '';
    const at = isLiveRead(st) ? st.liveAt : Date.parse((s.health && s.health.collectedAt) || '');
    return at ? 'Read ' + timeOf(at, true) : '';
  }

  /** Whether a reader's data is a read of its own, not a part of a full collection (adoptCollectedModules). */
  const isLiveRead = (st) => (st.liveAt || 0) >= (st.fetchedAt || 0) && !!st.liveAt;

  /**
   * The Refresh Rate choice and the Refresh button at the top of a
   * statistics card. Call it on every paint, before the card's data is
   * asked for, so both stay when a read fails.
   */
  function refreshBar(s, body, p) {
    if (!s.target) return;
    if (!s._ktReconcile) {
      s._rate = s._rate || {};
      const bar = el('div', 'stat-bar rate-bar');
      const pick = choicePick(REFRESH_RATES, String(s._rate[p.key] || 0), 'Refresh Rate');
      pick.onChange((v) => { s._rate[p.key] = Number(v); rateStart(s, p.key); });
      bar.appendChild(field('Refresh Rate', pick.node));
      bar.appendChild(headBtn('Refresh', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Refresh', spinLabel: 'Reading…',
        run: () => rateRead(s, p.key).then(() => rateStates(s, p.key).map((st) => st.data && st.data.error).find(Boolean) || ''),
        ok: (err) => !err, error: (err) => err
      }), 'Read these numbers from the switch again'));
      p._rateAt = el('span', 'sub-note', '');
      bar.appendChild(p._rateAt);
      body.appendChild(bar);
      rateStart(s, p.key);
    }
    if (p._rateAt) p._rateAt.textContent = rateReadAt(s, p.key);
  }

  /** Stop re-reading: one card, or every card of the switch (leaving its page or its tab). */
  function rateStop(s, key) {
    for (const k of key ? [key] : Object.keys(s._rateTimers || {})) {
      if (!s._rateTimers || !s._rateTimers[k]) continue;
      clearInterval(s._rateTimers[k].id);
      delete s._rateTimers[k];
    }
  }

  /** Re-read a card at its chosen rate; a repaint of the card keeps the timer that runs. */
  function rateStart(s, key) {
    const secs = (s._rate && s._rate[key]) || 0;
    const now = s._rateTimers && s._rateTimers[key];
    if (now && now.secs === secs) return;
    rateStop(s, key);
    if (!secs) return;
    s._rateTimers = s._rateTimers || {};
    s._rateTimers[key] = { secs, id: setInterval(() => rateTick(s, key), secs * 1000) };
  }

  /** Back on a switch's tab: its open page's cards go on at their rates. */
  function rateResume(s) {
    for (const key of Object.keys(s._rate || {})) if (rateOnScreen(s, key)) rateStart(s, key);
  }

  function rateOnScreen(s, key) {
    const p = (s.panels || []).find((x) => x.kind === 'builtin' && x.key === key);
    return !!(p && p._body && p._body.isConnected && p._body.offsetParent);
  }

  // One turn of the timer: read, unless the card is no longer on screen (then
  // stop), or the switch or the person is busy (then wait for the next turn).
  // Two cards on one reader do not read it twice.
  function rateTick(s, key) {
    if (!rateOnScreen(s, key)) { rateStop(s, key); return; }
    const secs = s._rate[key];
    const p = s.panels.find((x) => x.key === key);
    if (document.hidden || s.writeBusy || s._healthInFlight || (s.refreshBtn && s.refreshBtn.disabled) || holdsChanges(p._body) ||
      document.querySelector('.port-detail-back') || s.pane.querySelector('.sw-overlay.open')) return;
    if (rateStates(s, key).some((st) => st.loading || Date.now() - (st.liveAt || 0) < secs * 800)) return;
    rateRead(s, key);
  }

  // ---- Port Utilization between two reads ----

  /**
   * How much of its speed each interface used between two reads of its byte
   * counters: the server's own sum (health.portUtilization), here for the
   * time between two of this page's reads by the switch's own clock.
   * a and b are stats reader answers; speeds is ifIndex -> Mb/s.
   */
  function utilBetween(a, b, speeds) {
    const secs = (b.upTime - a.upTime) / 100;
    const before = new Map((a.interfaces || []).map((r) => [r.ifIndex, r]));
    const ports = [];
    for (const r of b.interfaces || []) {
      const was = before.get(r.ifIndex);
      const speed = speeds[r.ifIndex];
      if (!was || !(speed > 0)) continue;
      const pct = (k) => (r[k] == null || was[k] == null || Number(r[k]) < Number(was[k]) ? null
        : Math.round(Math.min((Number(r[k]) - Number(was[k])) * 8 / secs / (speed * 1e6) * 100, 100) * 100) / 100);
      const rx = pct('rxOctets'), tx = pct('txOctets');
      if (rx !== null || tx !== null) ports.push({ index: String(r.ifIndex), rx, tx });
    }
    return { seconds: Math.round(secs), ports };
  }

  /**
   * What Port Utilization shows: between this page's last two reads once it
   * has read on its own, else between the last two full reads. Reads less
   * than 5 seconds apart say too little, so the earlier one stays the start.
   */
  function currentUtil(s) {
    const u = s._util = s._util || {};
    const st = s._stats || {};
    const d = st.data;
    if (d && !d.error && d !== u.seen) {
      u.seen = d;
      const now = { d, live: isLiveRead(st) };
      const gap = u.last ? (d.upTime - u.last.d.upTime) / 100 : 0;
      if (!u.last || !(gap >= 0)) { u.last = now; u.live = null; }     // the first read, or the switch restarted
      else if (gap >= 5) {
        const speeds = {};
        for (const r of (s.health && s.health.interfaces) || []) speeds[r.index] = Number((r.rlifPresentHighSpeed || {}).value);
        u.live = now.live || u.last.live ? utilBetween(u.last.d, d, speeds) : null;
        u.last = now;
      }
    }
    return u.live || (s.health && s.health.portUtilization) || null;
  }
