  // =================================================================
  // 34-settings.js: the pieces every Configuration section is built from
  // (design v3, MODULE-STANDARD A5): setting rows with an on/off switch,
  // sub-headings inside a card, and actions in a card's header.
  // =================================================================

  /**
   * An on/off switch for a setting that takes effect at once. It is a button
   * (role "switch") whose text is "On" or "Off"; the track is drawn by CSS
   * from aria-checked, so runButtonAction can spin and flash it like any
   * other button. `run(btn)` makes the change and returns its promise
   * (usually panelWrite). opts.danger asks for a second tap before turning
   * the setting off (B8), opts.confirmText names what that tap does (opts.explain its consequence), and
   * opts.disabled shows the state without letting it change.
   */
  function toggleSwitch(on, run, opts) {
    opts = opts || {};
    const b = el('button', 'sw-toggle', on ? 'On' : 'Off');
    b.type = 'button';
    b.setAttribute('role', 'switch');
    b.setAttribute('aria-checked', on ? 'true' : 'false');
    b.dataset.restLabel = on ? 'On' : 'Off';
    if (opts.label) b.setAttribute('aria-label', opts.label);
    if (opts.title) b.title = opts.title;
    if (opts.disabled) { b.disabled = true; return b; }
    const go = (e) => { if (e) e.stopPropagation(); run(b); };
    if (on && opts.danger) withConfirm(b, go, { label: 'On', danger: true, confirmText: opts.confirmText || 'Tap again to turn off', explain: opts.explain });
    else b.addEventListener('click', go);
    return b;
  }

  /** A keyed-table cell holding a toggleSwitch, rebuilt only when its state changes. */
  function toggleCell(on, run, opts) {
    if (on == null) return { v: 'Not reported' };
    return { cellNode: toggleSwitch(!!on, run, opts), sig: 'sw:' + (on ? 1 : 0) + (opts && opts.disabled ? 'd' : '') };
  }

  /**
   * One setting row: its name and a line on what it does on the left, the
   * control right beside it (under it on a phone). `control` is a cell spec: toggleCell, a value
   * ({ v }), or { cellNode, sig } for a select with its Set button.
   */
  function settingRow(key, title, desc, control) {
    return { key, cells: [{ setting: { title, desc } }, control || { v: '' }] };
  }

  /**
   * Mount a list of setting rows (a keyed table with no header, B2), so a
   * write or a refresh reconciles them in place.
   */
  function mountSettings(container, s, p, id, rows) {
    return mountInto(container, s, p, id, ['', ''], rows, { cls: 'set-table' });
  }

  /**
   * Hidden until on (MODULE-STANDARD A5): the settings that only work while a
   * feature is on are not drawn while it is off. This line stands in their
   * place: how to see them, and what among them still holds something other
   * than the switch's default, so hiding them never hides a surprise.
   * offNote('Turn on 802.1X to set its guest VLAN', ['guest VLAN 20'])
   */
  function offNote(lead, kept) {
    const k = (kept || []).filter(Boolean);
    return el('div', 'card-sub set-foot off-note', asSentence(lead) +
      (k.length ? ' Kept for when it is on: ' + k.join('; ') + '.' : ''));
  }

  /**
   * Whether a hidden-until-on part of the card moved since the full paint
   * (a feature turned on or off, or what offNote says changed). The parts
   * and their sub-headings are drawn on a full paint only, so a reconcile
   * that finds the gate moved asks for one (B2). Call it before mounting.
   */
  function gateMoved(s, p, name, sig) {
    const key = '_gate_' + name;
    const now = JSON.stringify(sig);
    if (s._ktReconcile && p[key] !== now) { s._ktStructural = true; return true; }
    p[key] = now;
    return false;
  }

  /**
   * A heading inside a card: a name, a short muted note beside it and, right
   * after them, an action ("+ Add server"). Built on a full paint only; returns
   * { node, note } so the caller can refresh the note in place.
   */
  function subHead(title, note, actions) {
    const node = el('div', 'sub-head');
    const t = el('div', 'sub-title');
    t.appendChild(el('strong', null, title));
    // A short note (a count, "unencrypted") sits beside the title; anything
    // that explains reads as a sentence on its own line under it.
    const explains = typeof note === 'string' && note.length > 24;
    const n = el('span', 'sub-note', explains ? '' : (note || ''));
    t.appendChild(n);
    node.appendChild(t);
    const list = (Array.isArray(actions) ? actions : [actions]).filter(Boolean);
    if (list.length) {
      const a = el('div', 'sub-acts');
      for (const x of list) a.appendChild(x);
      node.appendChild(a);
    }
    if (explains) node.appendChild(el('p', 'sub-desc', asSentence(note)));
    return { node, note: n };
  }

  /** "the servers the switch asks" -> "The servers the switch asks." */
  function asSentence(text) {
    const t = String(text || '').trim();
    if (!t) return '';
    const first = t.charAt(0).toUpperCase() + t.slice(1);
    return /[.!?)]$/.test(first) ? first : first + '.';
  }

  /** A quiet header or sub-heading button: "+ Add server", "Change". */
  function headBtn(label, onClick, title) {
    const b = el('button', 'btn head-btn', label);
    b.type = 'button';
    if (title) b.title = title;
    b.addEventListener('click', (e) => { e.stopPropagation(); onClick(e); });
    return b;
  }

  /**
   * Put buttons (or a short text) in a panel's header, before its refresh
   * and fold buttons. Replaces what this panel put there before, so a full
   * paint can call it every time.
   */
  function setHeadActions(p, nodes) {
    const head = p && p._box && p._box.querySelector('.panel-head');
    if (!head) return;
    let slot = head.querySelector('.head-acts');
    if (!slot) {
      slot = el('span', 'head-acts');
      head.insertBefore(slot, head.querySelector('.head-tag') || head.querySelector('.panel-act'));
    }
    clear(slot);
    for (const n of (Array.isArray(nodes) ? nodes : [nodes]).filter(Boolean)) slot.appendChild(n);
  }

  /** A VLAN as the tables show it: its number and, when it has one, its name. */
  function vlanLabel(s, vid) {
    const v = ((s.health && s.health.vlans) || []).find((x) => String(x.index) === String(vid));
    const name = v && v.name != null ? String(cellValue(v.name)).trim() : '';
    return name && name !== String(vid) && !/^VLAN0*\d+$|^\(?unnamed\)?$/i.test(name) ? vid + '  ' + name : String(vid);
  }

  /**
   * A select and its Set button, for a setting row whose value is chosen
   * from a list. Set stays off until the choice differs from `current`;
   * `apply(value, btn)` makes the change.
   */
  function selectSet(options, current, apply, label) {
    const wrap = el('span', 'set-ctl');
    const sel = selectInput(options, String(current));
    if (label) sel.setAttribute('aria-label', label);
    const btn = el('button', 'btn head-btn', 'Set');
    btn.type = 'button';
    btn.dataset.restLabel = 'Set';
    btn.disabled = true;
    sel.addEventListener('change', () => { btn.disabled = sel.value === String(current); });
    btn.addEventListener('click', () => { if (sel.value !== String(current)) apply(sel.value, btn); });
    wrap.appendChild(sel);
    wrap.appendChild(btn);
    return wrap;
  }

  /**
   * A choice from a short fixed list, drawn as the switch's own radio
   * buttons are: every choice in view, in the switch's order, one picked
   * (a segmented control, `.seg-pick`, of real radio buttons, so arrow keys
   * move between them). Returns { node, value(), onChange(fn) }. Use it in
   * a form where the switch's page has radio buttons; choiceSet is the
   * same with Set, for a setting row.
   */
  let choiceSeq = 0;
  function choicePick(options, current, label) {
    const group = el('span', 'seg-pick');
    group.setAttribute('role', 'radiogroup');
    if (label) group.setAttribute('aria-label', label);
    const name = 'choice-' + (++choiceSeq);
    const radios = options.map((o) => {
      const lab = el('label', 'seg-opt');
      const r = el('input');
      r.type = 'radio'; r.name = name; r.value = String(o.value);
      r.checked = String(o.value) === String(current);
      lab.appendChild(r);
      lab.appendChild(el('span', null, o.label));
      group.appendChild(lab);
      return r;
    });
    const value = () => { const r = radios.find((x) => x.checked); return r ? r.value : String(current); };
    return { node: group, value, onChange: (fn) => { for (const r of radios) r.addEventListener('change', () => fn(value())); } };
  }

  /**
   * choicePick with its Set button, for a setting row (same arguments as
   * selectSet): Set stays off until the choice differs from `current`. Use
   * it where the switch's page offers the choices as radio buttons; a long
   * list stays a select (selectSet). `opts.confirm` makes Set ask twice
   * (withConfirm's options), for a change that disturbs the network.
   */
  function choiceSet(options, current, apply, label, opts) {
    opts = opts || {};
    const wrap = el('span', 'set-ctl');
    const pick = choicePick(options, current, label);
    const btn = el('button', 'btn head-btn', 'Set');
    btn.type = 'button';
    btn.dataset.restLabel = 'Set';
    btn.disabled = true;
    pick.onChange((v) => { btn.disabled = v === String(current); });
    const go = (e) => { const v = pick.value(); if (v !== String(current)) apply(v, e && e.currentTarget ? e.currentTarget : btn); };
    if (opts.confirm) withConfirm(btn, go, Object.assign({ label: 'Set' }, opts.confirm));
    else btn.addEventListener('click', go);
    wrap.appendChild(pick.node);
    wrap.appendChild(btn);
    return wrap;
  }

  /**
   * Several on/off choices that share one setting row, drawn as the
   * switch's own tick boxes (checkPick) with Set, for a row where the
   * switch's page lists check boxes under one label. Set stays off until
   * the ticks differ from `current` (the values ticked); apply(values, btn)
   * sends the values ticked, in the options' order. `opts.confirm` makes
   * Set ask twice (withConfirm's options), as in choiceSet.
   */
  function checksSet(options, current, apply, label, opts) {
    opts = opts || {};
    const wrap = el('span', 'set-ctl');
    const pick = checkPick(options, current, label);
    const btn = el('button', 'btn head-btn', 'Set');
    btn.type = 'button';
    btn.dataset.restLabel = 'Set';
    btn.disabled = true;
    const now = () => pick.values().join(',');
    const was = options.map((o) => String(o.value)).filter((v) => (current || []).map(String).indexOf(v) >= 0).join(',');
    pick.node.addEventListener('change', () => { btn.disabled = now() === was; });
    const go = (e) => { if (now() !== was) apply(pick.values(), e && e.currentTarget ? e.currentTarget : btn); };
    if (opts.confirm) withConfirm(btn, go, Object.assign({ label: 'Set' }, opts.confirm));
    else btn.addEventListener('click', go);
    wrap.appendChild(pick.node);
    wrap.appendChild(btn);
    return wrap;
  }

  /**
   * A whole number with Set: the box shows the switch's value, and Set
   * turns on once it holds a different number within min..max.
   * apply(n, btn) sends it. With `none` (its words, "No limit"), an empty
   * box is a value too: the setting's "none", shown as the placeholder and
   * sent as null; current null means the switch has it so.
   */
  function numberSet(current, min, max, apply, label, unit, none) {
    const wrap = el('span', 'set-ctl');
    const box = el('input');
    box.type = 'number'; box.min = String(min); box.max = String(max); box.step = '1';
    box.value = current == null ? '' : String(current);
    box.className = 'set-num';
    if (label) box.setAttribute('aria-label', label);
    const btn = el('button', 'btn head-btn', 'Set');
    btn.type = 'button';
    btn.dataset.restLabel = 'Set';
    btn.disabled = true;
    if (none) box.placeholder = none;
    // undefined: not a value; null: none (only with `none`).
    const read = () => {
      if (box.value === '') return none ? null : undefined;
      const n = Number(box.value);
      return Number.isInteger(n) && n >= min && n <= max ? n : undefined;
    };
    box.addEventListener('input', () => { const n = read(); btn.disabled = n === undefined || n === current; });
    btn.addEventListener('click', () => { const n = read(); if (n !== undefined && n !== current) apply(n, btn); });
    wrap.appendChild(box);
    if (unit) wrap.appendChild(el('span', 'set-unit', unit));
    wrap.appendChild(btn);
    return wrap;
  }

  /** A phrase with its first letter in capitals ("delivering power" -> "Delivering power"). */
  function sentenceCase(t) { t = String(t == null ? '' : t); return t ? t.charAt(0).toUpperCase() + t.slice(1) : t; }
