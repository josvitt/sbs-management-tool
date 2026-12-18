  // =================================================================
  // 26-maint.js: The Firmware and Reboot cards.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Flash files. Its actions are server operations, not single SETs: a
  // firmware install has the switch pull the image from this app over TFTP
  // (switch-maint.js pushFile), and a reboot can drop the app's own SNMP
  // path. The view joins the reboot schedule and two image tables per unit.
  // The data rides the server collection as `maint` (module-collection.js).
  //
  // s._maint = { data, fetchedAt, loading, liveAt, collected, file, staged }
  // data is /api/maint/status's reply; data.error is set when it failed.

  // How long until a reboot, in words.
  function inWords(secs) {
    if (secs < 90) return secs + ' seconds';
    if (secs < 5400) return Math.round(secs / 60) + ' minutes';
    const h = Math.floor(secs / 3600), m = Math.round((secs % 3600) / 60);
    return h + ' h' + (m ? ' ' + m + ' min' : '');
  }

  const REBOOT_DELAYS = [
    { label: 'In 5 minutes', value: '300' },
    { label: 'In 15 minutes', value: '900' },
    { label: 'In 30 minutes', value: '1800' },
    { label: 'In 1 hour', value: '3600' },
    { label: 'In 2 hours', value: '7200' },
    { label: 'In 4 hours', value: '14400' },
    { label: 'In 8 hours', value: '28800' }
  ];

  function switchLabel(s) { return s.sysName || s.host; }

  function rebootAction(btn, s, seconds) {
    return runButtonAction(btn, {
      failLabel: 'Reboot',
      spinLabel: seconds ? 'Scheduling…' : 'Rebooting…',
      run: async () => {
        s.writeBusy = true;
        try { return await sidePost('/api/maint/reboot', { target: s.target, seconds }); }
        finally { s.writeBusy = false; }
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      onApplied: (r) => {
        appLog('warn', 'Reboot requested', { host: s.host, inSeconds: r.inSeconds });
        toast(seconds ? switchLabel(s) + ' will reboot in ' + inWords(r.inSeconds) + '.'
          : switchLabel(s) + ' is rebooting. It is usually back in two to three minutes.', 'ok');
      },
      settle: () => (seconds ? panelLoad(s, 'maint') : null)
    });
  }

  // Upload the chosen file to this app, then have the switch pull it.
  async function installFirmware(s, file) {
    const st = s._maint;
    s.writeBusy = true;
    try {
      let staged;
      try {
        const r = await fetch('/api/firmware/stage?name=' + encodeURIComponent(file.name), {
          method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: file
        });
        staged = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
        if (!r.ok || !staged.ok) return { ok: false, error: staged.error || ('HTTP ' + r.status) };
      } catch (e) { return { ok: false, error: 'lost contact with the local server: ' + e.message }; }
      appLog('info', 'Firmware uploaded to the app', { host: s.host, name: staged.name, bytes: staged.bytes, sha256: staged.sha256 });
      const b = await sidePost('/api/firmware/install', { target: s.target, id: staged.id });
      if (b && b.ok && b.status) { st.data = b.status; st.liveAt = Date.now(); }
      return b;
    } finally { s.writeBusy = false; }
  }

  function paintMaintPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the firmware.')); return; }
    s._maint = s._maint || {};
    const st = s._maint;
    if (!s._ktReconcile) panelEnsure(s, 'maint');
    const d = st.data;
    const units = (d && d.units) || [];
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready:' + units.length + ':' + (units.length > 1 ? 'multi' : 'one'));
    if (s._ktReconcile && p._maintShape !== shape) { s._ktStructural = true; return; }
    p._maintShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the firmware and reboot state: ' + d.error))); return; }

    // ---- Firmware (design v3: sub-heading, then the install as a setting row) ----
    if (!s._ktReconcile) {
      p._maintFwNote = el('div', 'card-sub fw-now', '');
      body.appendChild(p._maintFwNote);
    }
    const multi = units.length > 1;
    const u1 = units[0] || {};
    const slotWord = (x) => (x === 'image1' ? 'image 1' : (x === 'image2' ? 'image 2' : (x || 'unknown')));
    p._maintFwNote.textContent = units.length
      ? (multi ? units.length + ' units.' : 'Running ' + slotWord(u1.active) + '. ' + sentenceCase(slotWord(u1.nextBoot)) + ' starts after the next reboot.')
      : 'The switch did not report its images.';
    const rows = [];
    for (const u of units) {
      for (const img of u.images) {
        const running = img.slot === u.active, next = img.slot === u.nextBoot;
        const status = running && next ? 'Running, starts next' : (running ? 'Running' : (next ? 'Starts next' : 'Stored'));
        const btns = [];
        if (!next) {
          btns.push(actBtnConfirm('Start this next', (e) => runButtonAction(e.currentTarget, {
            failLabel: 'Start this next',
            run: async () => { s.writeBusy = true; try { return await sidePost('/api/maint/next-boot', { target: s.target, unit: u.unit, image: img.slot }); } finally { s.writeBusy = false; } },
            ok: (r) => r && r.ok,
            error: (r) => (r && r.error) || 'the switch gave no reason',
            settle: () => panelLoad(s, 'maint')
          }), null, 'Make this the image the switch starts after its next reboot'));
        }
        const cells = [];
        if (multi) cells.push({ v: String(u.unit) });
        cells.push({ v: img.slot === 'image1' ? 'Image 1' : 'Image 2' },
          { v: img.version || '—', mono: true }, { v: img.name || '—', mono: true }, { v: img.date || '—' },
          { pill: running ? 'good' : (next ? 'warn' : 'idle'), v: status },
          { cellNode: actGroup(btns), sig: next ? 'n' : 'b' });
        rows.push({ key: 'img:' + u.unit + ':' + img.slot, cells });
      }
    }
    const cols = (multi ? ['Unit'] : []).concat(['Image', 'Version', 'File', 'Built', 'Status', '']);
    if (rows.length) mountInto(body, s, p, 'maint:images', cols, rows);
    else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list any images.'));

    if (!s._ktReconcile) {
      const ctl = el('span', 'set-ctl');
      const file = el('input'); file.type = 'file'; file.accept = '.bin,.ros,application/octet-stream';
      file.setAttribute('aria-label', 'Firmware file');
      const go = el('button', 'btn head-btn', 'Install');
      go.type = 'button'; go.disabled = true;
      file.addEventListener('change', () => { go.disabled = !file.files.length; });
      withConfirm(go, (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Install firmware',
        spinLabel: 'Installing… this takes several minutes',
        minSpinMs: 0,
        run: () => installFirmware(s, file.files[0]),
        ok: (r) => r && r.ok,
        error: (r) => (r && r.error) || 'the switch gave no reason',
        onApplied: () => { file.value = ''; go.disabled = true; toast('Firmware installed on ' + switchLabel(s) + '. Check which image starts next, then reboot.', 'ok'); },
        settle: () => { sideRepaint(s, 'maint'); return null; }
      }), { danger: false, confirmText: () => 'Tap again to install on ' + switchLabel(s) });
      ctl.appendChild(file); ctl.appendChild(go);
      p._maintInstall = ctl;
    }
    mountSettings(body, s, p, 'maint:install', [settingRow('install', 'Install firmware',
      'The switch copies the file from this computer over TFTP into the image it is not running, and starts it after the next reboot. The running image stays as a fallback.',
      { cellNode: p._maintInstall, sig: 'install' })]);
  }

  /**
   * The Reboot card: reboot now, later, and the reboot the switch has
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
    if (!s._ktReconcile) {
      p._maintUnsaved = el('div', 'sw-warn', '');
      body.appendChild(p._maintUnsaved);
      const now = el('button', 'btn head-btn btn-danger', 'Reboot now');
      now.type = 'button';
      withConfirm(now, (e) => rebootAction(e.currentTarget, s, 0),
        { danger: true, confirmText: () => 'Tap again to reboot ' + switchLabel(s) });
      p._maintNow = now;
      const when = selectInput(REBOOT_DELAYS, '3600');
      when.setAttribute('aria-label', 'Reboot in');
      const later = el('button', 'btn head-btn btn-danger', 'Schedule');
      later.type = 'button';
      withConfirm(later, (e) => rebootAction(e.currentTarget, s, Number(when.value)),
        { danger: true, confirmText: () => 'Tap again to schedule ' + switchLabel(s) });
      p._maintLater = el('span', 'set-ctl');
      p._maintLater.appendChild(when); p._maintLater.appendChild(later);
    }
    const rb = d.reboot || {};
    const cancelCell = () => {
      const b = headBtn('Cancel it', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Cancel reboot',
        run: async () => { s.writeBusy = true; try { return await sidePost('/api/maint/reboot/cancel', { target: s.target }); } finally { s.writeBusy = false; } },
        ok: (r) => r && r.ok,
        error: (r) => (r && r.error) || 'the switch gave no reason',
        settle: () => panelLoad(s, 'maint')
      }));
      const w = el('span', 'set-ctl');
      w.appendChild(el('span', 'set-value', 'In about ' + inWords(rb.inSeconds)));
      w.appendChild(b);
      return { cellNode: w, sig: 'c:' + Math.round((rb.inSeconds || 0) / 60) };
    };
    mountSettings(body, s, p, 'maint:reboot', [
      settingRow('now', 'Reboot now', 'Every port drops for a few minutes while the switch starts again.', { cellNode: p._maintNow, sig: 'now' }),
      settingRow('later', 'Reboot later', 'For a quiet hour. The switch counts down on its own.', { cellNode: p._maintLater, sig: 'later' }),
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

