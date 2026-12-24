  // =================================================================
  // 34-edit-several.js: Edit for several ticked rows of a table (mountInto's
  // `editMany`), where the switch's own page has Copy Settings: one form
  // whose fields start at "Leave as it is", so only what is picked is sent,
  // and only to the rows where it differs.
  // =================================================================

  const LEAVE = { label: 'Leave as it is', value: '' };
  const ON_OFF = [{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }];

  /**
   * names: the rows, as the table names them; what: 'Interface' or 'VLAN ID'.
   * fields: { id, label } and one of `opts` (a choice; `list` makes it a
   * select), `min`, `max`, `step`, `dflt` (a number box) or `text` (its
   * hint); `when(want)` hides a field until another needs it (A5).
   * steps(want) gives the writes; want holds what was picked: { id: value },
   * numbers for number boxes. opts: done (after the writes), check(want)
   * (what is wrong, or ''), run(btn, want) in place of steps, warn, confirm.
   */
  function editSeveral(s, key, title, what, names, fields, steps, opts) {
    opts = opts || {};
    const made = fields.map((f) => {
      if (f.opts && !f.list) { const c = choicePick([LEAVE].concat(f.opts), '', f.label); return { f, node: c.node, value: c.value }; }
      const box = f.opts ? selectInput([LEAVE].concat(f.opts), '') : (f.text ? textInput('', '(unchanged)') : numberBox('', f.min, f.max, f.label));
      box.setAttribute('aria-label', f.label);
      if (!f.opts) box.placeholder = '(unchanged)';
      if (f.step) box.step = String(f.step);
      return { f, node: box, value: () => box.value.trim() };
    });
    const picked = () => {
      const all = {}, want = {};
      for (const m of made) if (m.value() !== '') all[m.f.id] = m.f.opts || m.f.text ? m.value() : Number(m.value());
      for (const m of made) if (m.f.id in all && (!m.f.when || m.f.when(all))) want[m.f.id] = all[m.f.id];
      return want;
    };
    const sync = () => { const w = picked(); for (const m of made) if (m.f.when) m.node.closest('.snmp-field').hidden = !m.f.when(w); };
    for (const m of made) m.node.addEventListener('change', sync);
    fieldsDialog(s, title, [[what, el('span', 'mono', names.join(', '))]].concat(made.map((m) => [m.f.label, m.node,
      m.f.text || (m.f.opts ? null : rangeHint(m.f.min, m.f.max, m.f.dflt))])), (btn) => {
      const want = picked();
      for (const m of made) {
        if (m.f.opts || m.f.text || (m.f.when && !m.f.when(want)) || m.node.checkValidity()) continue;
        toast(m.f.label + ' must be a whole number from ' + m.f.min.toLocaleString() + ' to ' + m.f.max.toLocaleString() + (m.f.step ? ', in steps of ' + m.f.step : '') + '.', 'error');
        m.node.focus();
        return;
      }
      const wrong = opts.check && opts.check(want);
      if (wrong) { toast(wrong, 'error'); return; }
      if (opts.run && Object.keys(want).length) { opts.run(btn, want); return; }
      const list = steps ? steps(want) : [];
      if (!list.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll(key, btn, s, list, title, opts.done);
    }, { ready: sync, warn: opts.warn, confirm: opts.confirm && Object.assign({ danger: true }, opts.confirm, { when: () => opts.confirm.when(picked()) }) });
  }

  /** The on/off fields of `ids` that differ from row x: { id: bool }. */
  const onOffDiff = (x, want, ids) => Object.fromEntries(ids.filter((k) => want[k] != null && (want[k] === '1') !== !!x[k]).map((k) => [k, want[k] === '1']));
  /** The rows a table's ticked keys name: keyOf(row) is the key mountInto got. */
  const rowsOf = (rows, keys, keyOf) => rows.filter((r) => keys.includes(keyOf(r)));
  /** A line over the form for the picked interfaces that face another switch. */
  const farNote = (s, ifxs, words) => {
    const far = ifxs.filter((i) => uplinkOf(s, i));
    return far.length ? el('div', 'warnline', far.map((i) => portNameOf(s, i)).join(', ') + ' ' + words) : null;
  };
