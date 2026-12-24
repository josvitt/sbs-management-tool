  // =================================================================
  // 26-reboot.js: The Reboot card, and the firmware images' MD5 checksums
  // on Health and Power.
  // =================================================================

  // Both draw from the maint reader (s._maint, 26-maint.js).
  // data.reboot = { scheduled, inSeconds, at, now, readable }: at and now
  // are "YYYY-MM-DD HH:MM:SS" on the switch's own clock.

  // How long until a reboot, in words.
  function inWords(secs) {
    if (secs < 90) return secs + ' seconds';
    if (secs < 5400) return Math.round(secs / 60) + ' minutes';
    const all = Math.round(secs / 60);
    const d = Math.floor(all / 1440), h = Math.floor(all % 1440 / 60), m = all % 60;
    if (d) return nOf(d, 'day') + (h ? ' ' + h + ' h' : '') + (m ? ' ' + m + ' min' : '');
    return h + ' h' + (m ? ' ' + m + ' min' : '');
  }

  // when: { seconds } (0 is now) or { at: { month, day, hour, minute } }.
  // route: another restart of the same kind, such as one that saves first.
  function rebootAction(btn, s, when, route) {
    const now = when.seconds === 0;
    return runButtonAction(btn, {
      failLabel: 'Reboot',
      spinLabel: now ? 'Rebooting…' : 'Scheduling…',
      run: async () => {
        if (when.error) return { ok: false, error: when.error };
        s.writeBusy = true;
        try { return await sidePost(route || '/api/maint/reboot', Object.assign({ target: s.target }, when)); }
        finally { s.writeBusy = false; }
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      onApplied: (r) => {
        appLog('warn', 'Reboot requested', { host: s.host, inSeconds: r.inSeconds, at: r.at });
        toast(now ? switchLabel(s) + ' is rebooting. It is usually back in two to three minutes.'
          : switchLabel(s) + ' will reboot in ' + inWords(Math.round(r.inSeconds)) + '.', 'ok');
      },
      settle: () => (now ? null : panelLoad(s, 'maint'))
    });
  }

  // The page's three choices as what to send: { seconds }, { at } or { error }.
  function rebootWhen(way, date, time, days, hours, minutes) {
    if (way === 'now') return { seconds: 0 };
    if (way === 'in') {
      const secs = Number(days) * 86400 + Number(hours) * 3600 + Number(minutes) * 60;
      return secs ? { seconds: secs } : { error: 'Choose how long to wait, or pick Immediate.' };
    }
    const d = /^\d{4}-(\d{2})-(\d{2})$/.exec(date || ''), t = /^(\d{2}):(\d{2})/.exec(time || '');
    if (!d || !t) return { error: 'Enter a date and a time.' };
    return { at: { month: Number(d[1]), day: Number(d[2]), hour: Number(t[1]), minute: Number(t[2]) } };
  }

  // Immediate, Date or In, as the switch's page has them, and the button.
  function rebootControl(s, now) {
    const date = el('input'); date.type = 'date'; date.setAttribute('aria-label', 'Reboot on, date');
    const time = el('input'); time.type = 'time'; time.setAttribute('aria-label', 'Reboot on, time');
    const clock = now ? Date.parse(now.replace(' ', 'T') + 'Z') : NaN;
    if (Number.isFinite(clock)) {
      const day = (n) => new Date(clock + n * 86400000).toISOString().slice(0, 10);
      date.min = day(0); date.max = day(24); date.value = day(1);
    }
    time.value = '03:00';
    const upTo = (n) => Array.from({ length: n }, (_, i) => ({ label: String(i).padStart(2, '0'), value: String(i) }));
    const part = (n, value, word) => {
      const sel = selectInput(upTo(n), value);
      sel.setAttribute('aria-label', 'Reboot in, ' + word);
      const w = el('span', 'num-hint'); w.appendChild(sel); w.appendChild(el('span', 'set-hint', word));
      return { node: w, sel };
    };
    const days = part(24, '0', 'days'), hours = part(24, '1', 'hours'), minutes = part(60, '0', 'minutes');
    const pick = radioPick([{ value: 'now', label: 'Immediate' },
      { value: 'date', label: 'Date', extra: [date, time] },
      { value: 'in', label: 'In', extra: [days.node, hours.node, minutes.node] }], 'now', 'Reboot');
    const go = el('button', 'btn head-btn btn-danger', 'Reboot');
    go.type = 'button';
    const what = () => rebootWhen(pick.value(), date.value, time.value, days.sel.value, hours.sel.value, minutes.sel.value);
    withConfirm(go, (e) => rebootAction(e.currentTarget, s, what()),
      { danger: true, confirmText: () => (pick.value() === 'now' ? 'Tap again to reboot ' : 'Tap again to schedule ') + switchLabel(s) });
    // Another choice, date, time or delay is asked about afresh.
    for (const ev of ['input', 'change']) pick.node.addEventListener(ev, () => go._disarm());
    const wrap = el('div', 'set-ctl reboot-pick');
    wrap.appendChild(pick.node); wrap.appendChild(go);
    return wrap;
  }

  /**
   * The Reboot card: when to reboot, and the reboot the switch has
   * scheduled. Read with the firmware (the maint reader); it has a card of
   * its own because restarting the switch is not a file or firmware task.
   */
  function paintRebootPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to reboot the switch.')); return; }
    s._maint = s._maint || {};
    if (!s._ktReconcile) panelEnsure(s, 'maint');
    const d = s._maint.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._rbShape !== shape) { s._ktStructural = true; return; }
    p._rbShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the reboot schedule: ' + d.error))); return; }
    const rb = d.reboot || {};
    if (!s._ktReconcile) {
      p._maintUnsaved = el('div', 'sw-warn', '');
      body.appendChild(p._maintUnsaved);
      p._maintWhen = rebootControl(s, rb.now);
    }
    const cancelCell = () => {
      const b = headBtn('Cancel it', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Cancel reboot',
        run: async () => { s.writeBusy = true; try { return await sidePost('/api/maint/reboot/cancel', { target: s.target }); } finally { s.writeBusy = false; } },
        ok: (r) => r && r.ok,
        error: (r) => (r && r.error) || 'the switch gave no reason',
        settle: () => panelLoad(s, 'maint')
      }));
      const w = el('span', 'set-ctl');
      const at = rb.at ? absoluteWords(rb.at.slice(0, 16)) : '';
      w.appendChild(el('span', 'set-value', (at ? at + ', in about ' : 'In about ') + inWords(rb.inSeconds)));
      w.appendChild(b);
      return { cellNode: w, sig: 'c:' + at + ':' + Math.round((rb.inSeconds || 0) / 60) };
    };
    mountSettings(body, s, p, 'maint:reboot', [
      settingRow('when', 'Reboot', 'Every port drops for a few minutes while the switch starts again. Date is on the switch’s own clock, within the next 24 days' +
        (rb.now ? '; it said ' + absoluteWords(rb.now.slice(0, 16)) + ' when last read.' : '.'), { cellNode: p._maintWhen, sig: 'when' }),
      settingRow('sched', 'Scheduled reboot', '', !rb.readable ? { v: 'Not reported' } : (rb.scheduled ? cancelCell() : { v: 'None' })),
      // The switch's Reboot page also offers these two (GUI-PAGES). The app
      // leaves them out: either one erases the SNMP settings the app reads
      // the switch with, so the switch would drop out of the app. Find sends
      // "factory reset" here, so the answer is on the page.
      settingRow('factory', 'Restore to factory defaults', 'The switch\u2019s own web page does this, and clears the startup configuration file, under Administration > Reboot. This app leaves both out: they erase the SNMP settings it reads the switch with, so the switch would drop out of the app.', { v: 'Not from this app', sig: 'factory' })
    ]);
    const unsaved = switchSaysUnsaved(s);
    p._maintUnsaved.textContent = unsaved
      ? 'The running configuration has unsaved changes. A reboot loses them unless you save first.' : '';
    p._maintUnsaved.hidden = !unsaved;
  }

  // ---- System Summary's Software Information, on Health and Power ----

  // Each firmware image's version and MD5 checksum, from the maint reader.
  function paintSoftwareSection(s, body, p, section) {
    const units = ((s._maint && s._maint.data) || {}).units || [];
    // A stack runs one firmware: the unit in charge, as the switch's page.
    const active = ((s.health && s.health.stackUnits) || []).find((u) => cellValue(u.role) === 'Active');
    const u = (active && units.find((x) => String(x.unit) === String(cellValue(active.unit)))) || units[0];
    const images = u ? u.images.slice().sort((a, b) => (b.slot === u.active) - (a.slot === u.active)) : [];
    const shape = images.length ? 't' : '';
    if (s._ktReconcile && (p._softShape || '') !== shape) { s._ktStructural = true; return; }
    p._softShape = shape;
    if (!images.length) return;
    section('Software information');
    mountInto(body, s, p, 'software', ['Firmware', 'Version', 'MD5 checksum'], images.map((img) => ({
      key: 'soft:' + img.slot,
      cells: [{ v: img.slot === u.active ? 'Active image' : 'Non-active image' }, { v: img.version || '—' },
        img.md5 ? { v: img.md5, mono: true } : { v: 'Not reported' }]
    })));
  }
