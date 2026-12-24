  // =================================================================
  // 26-maint.js: The Firmware Operations card (Reboot is in 26-reboot.js).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Flash files. Its actions are server operations, not single SETs: a
  // firmware install has the switch pull the image from this app over TFTP
  // (cfgcopy CopyFile), and a reboot can drop the app's own SNMP
  // path. The view joins the reboot schedule and two image tables per unit.
  // The data rides the server collection as `maint` (module-collection.js).
  //
  // s._maint = { data, fetchedAt, loading, liveAt, collected, file, staged }
  // data is /api/maint/status's reply; data.error is set when it failed.

  function switchLabel(s) { return s.sysName || s.host; }

  const imageWord = (slot) => (slot === 'image1' ? 'Image 1' : (slot === 'image2' ? 'Image 2' : 'Unknown'));
  const imageFile = (img) => String((img && img.name) || '').split('/').pop();

  // Swap Image's own fields: which image starts after the next reboot, on
  // each unit of a stack.
  function swapFields(s, units) {
    const unitSel = selectInput(units.map((u) => ({ label: 'Unit ' + u.unit, value: String(u.unit) })), String(units[0].unit));
    unitSel.setAttribute('aria-label', 'Unit');
    const img = el('select'); img.setAttribute('aria-label', 'Active image after reboot');
    const ver = el('span', 'set-value mono', '');
    const wrap = (n) => { const w = el('span', 'set-ctl'); w.appendChild(n); return w; };
    const unit = () => units.find((u) => String(u.unit) === unitSel.value) || units[0];
    const show = () => { const x = unit().images.find((i) => i.slot === img.value); ver.textContent = (x && x.version) || 'Not reported'; };
    const fill = () => {
      clear(img);
      for (const x of unit().images) { const o = el('option', '', imageWord(x.slot) + ': ' + (imageFile(x) || 'no name')); o.value = x.slot; img.appendChild(o); }
      if (unit().nextBoot) img.value = unit().nextBoot;
      show();
    };
    unitSel.addEventListener('change', fill); img.addEventListener('change', show); fill();
    const row = (title, n, desc) => settingRow('swap:' + title, title, desc || '', { cellNode: wrap(n), sig: 'keep' });
    return {
      rows: (units.length > 1 ? [row('Unit', unitSel)] : []).concat([row('Active image after reboot', img, 'It starts when the switch next reboots.'),
        row('Active image version number after reboot', ver)]),
      value: () => ({ unit: unit().unit, image: img.value }),
      send: (v) => (v.image === unit().nextBoot ? { ok: false, error: imageWord(v.image) + ' is already the one that starts next.' }
        : sidePost('/api/maint/next-boot', { target: s.target, unit: v.unit, image: v.image })),
      reset: () => { unitSel.value = String(units[0].unit); fill(); }
    };
  }

  // The units of a stack that do not hold the new image yet, in words.
  const unitsWithout = (r) => {
    const left = ((r && r.result) || {}).unitsWithout || [];
    return left.length ? ', but not yet on unit ' + left.join(', ') : '';
  };

  /**
   * Firmware Operations, as on the switch's page: the running image, then
   * Update, Backup or Swap Image (copyForm, 52-file-ops.js). Every image the
   * switch holds is listed under it.
   */
  function paintMaintPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the firmware.')); return; }
    s._maint = s._maint || {};
    const st = s._maint;
    if (!s._ktReconcile) panelEnsure(s, 'maint');
    const d = st.data;
    const units = (d && d.units) || [];
    const opts = d && !d.error ? copyOptionsFor(s, 'maint') : null;
    // What the form's own rows show is in the shape: when it changes the card is drawn again.
    const shape = !d ? 'wait' : (d.error ? 'error' : (!opts ? 'wait' : (opts.error ? 'no form:' : 'ready:') + units.map((u) => [u.unit, u.active, u.nextBoot].concat(u.images.map((i) => i.name + i.version)).join()).join(';')));
    if (s._ktReconcile && p._maintShape !== shape) { s._ktStructural = true; return; }
    p._maintShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the firmware and reboot state: ' + d.error))); return; }

    const multi = units.length > 1;
    if (!s._ktReconcile && opts.error) body.appendChild(copyOptionsFailed(opts));
    else if (!s._ktReconcile && units.length) {
      const u1 = units[0], run = u1.images.find((i) => i.slot === u1.active);
      copyForm(s, body, p, 'maint:copy', {
        lead: [settingRow('file', 'Active firmware file', '', { v: imageFile(run) || 'Not reported', mono: true }), settingRow('ver', 'Active firmware version', '', { v: (run && run.version) || 'Not reported', mono: true })],
        ops: opts.firmware, accept: '.bin,.ros,application/octet-stream', swap: swapFields(s, units),
        word: (v) => ({ update: 'Update firmware', backup: 'Backup firmware', swap: 'Swap image' })[v.op],
        warn: (v) => (v.op === 'update' ? { explain: 'The file goes into the image the switch is not running and starts after the next reboot. The running image stays as a fallback.' } : null),
        saveAs: () => imageFile(run) || 'image-' + safeHost(s.host) + '.bin',
        done: (v, r) => toast(v.op === 'swap' ? imageWord(v.swap.image) + ' starts after the next reboot.'
          : (v.op === 'backup' ? 'Firmware saved to ' + (v.method === 'app' ? 'this computer' : v.name) + '.' : 'Firmware installed on ' + switchLabel(s) + unitsWithout(r) + '. Check which image starts next, then reboot.'), 'ok'),
        settle: (v) => (v.op === 'backup' ? null : panelLoad(s, 'maint'))
      });
    }
    const rows = [];
    for (const u of units) {
      for (const img of u.images) {
        const running = img.slot === u.active, next = img.slot === u.nextBoot;
        const status = running && next ? 'Running, starts next' : (running ? 'Running' : (next ? 'Starts next' : 'Stored'));
        const cells = [];
        if (multi) cells.push({ v: String(u.unit) });
        cells.push({ v: imageWord(img.slot) },
          { v: img.version || '—', mono: true }, { v: img.name || '—', mono: true }, { v: img.date || '—' },
          { pill: running ? 'good' : (next ? 'warn' : 'idle'), v: status });
        rows.push({ key: 'img:' + u.unit + ':' + img.slot, cells });
      }
    }
    const cols = (multi ? ['Unit'] : []).concat(['Image', 'Version', 'File', 'Built', 'Status']);
    if (!s._ktReconcile) body.appendChild(subHead('Images on the switch', '', []).node);
    if (rows.length) mountInto(body, s, p, 'maint:images', cols, rows);
    else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list any images.'));
  }
