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
   * The switch's own hint beside a number box, as its web page prints it:
   * "(Range: 5 - 32768, Default: 30)". `dflt` is left out when the switch
   * names none. Shared by numberSet and numberField, so every number box in
   * the app says its limits the same way.
   */
  function rangeHint(min, max, dflt) {
    const parts = [];
    if (min != null && max != null) parts.push('Range: ' + min + ' - ' + max);
    if (dflt != null && dflt !== '') parts.push('Default: ' + dflt);
    return parts.length ? el('span', 'set-hint', '(' + parts.join(', ') + ')') : null;
  }

  /**
   * A whole number with Set, laid out as the switch's web page has it: the
   * box, its unit, Set, then the range and default (rangeHint). The box
   * shows the switch's value, and Set turns on once it holds a different
   * number within min..max. apply(n, btn) sends it.
   *
   * opts (all optional):
   *   unit   the unit after the box ("s", "min", "%").
   *   dflt   the switch's default, shown in the hint.
   *   preset the GUI's radio pair for a timer or a limit: a choice that
   *          stands for one fixed value, and "User Defined", which opens the
   *          box. { label: 'Use Default' | 'No Limitation' | 'Immediate',
   *          value }: value null means "none" (sent as null). With
   *          useDefault: true the preset is "Use Default", worth `dflt`.
   *          The box is greyed while the preset is picked; Set sends the
   *          preset's value.
   */
  function numberSet(current, min, max, apply, label, opts) {
    // A bare string is the unit, as callers wrote it before opts.
    opts = typeof opts === 'string' ? { unit: opts } : (opts || {});
    const preset = opts.preset || (opts.useDefault && opts.dflt != null ? { label: 'Use Default', value: opts.dflt } : null);
    const wrap = el('span', 'set-ctl');
    const box = el('input');
    box.type = 'number'; box.min = String(min); box.max = String(max); box.step = '1';
    box.className = 'set-num';
    if (label) box.setAttribute('aria-label', label);
    const btn = el('button', 'btn head-btn', 'Set');
    btn.type = 'button';
    btn.dataset.restLabel = 'Set';
    btn.disabled = true;
    // The pair: which of its two choices the switch's value is.
    let usePreset = !!preset && (current === preset.value || current == null);
    // While the preset is picked the greyed box shows the default, when the
    // switch names one, else nothing ("No Limit" is not a number to show).
    const presetShows = () => (opts.dflt != null ? String(opts.dflt) : '');
    box.value = usePreset ? presetShows() : (current == null ? '' : String(current));
    // undefined: not a value.
    const read = () => {
      if (usePreset) return preset.value;
      if (box.value === '') return undefined;
      const n = Number(box.value);
      return Number.isInteger(n) && n >= min && n <= max ? n : undefined;
    };
    const sync = () => { const n = read(); btn.disabled = n === undefined || n === current; };
    if (preset) {
      const seg = el('span', 'seg set-pair');
      seg.setAttribute('role', 'group');
      if (label) seg.setAttribute('aria-label', label);
      const pick = (on) => {
        usePreset = on;
        box.disabled = on;
        presetBtn.setAttribute('aria-pressed', String(on));
        userBtn.setAttribute('aria-pressed', String(!on));
        if (on) box.value = presetShows();
        if (!on && box.value === '') box.value = String(opts.dflt != null ? opts.dflt : min);
        sync();
      };
      const presetBtn = el('button', null, preset.label);
      const userBtn = el('button', null, 'User Defined');
      for (const b of [presetBtn, userBtn]) { b.type = 'button'; seg.appendChild(b); }
      presetBtn.addEventListener('click', () => pick(true));
      userBtn.addEventListener('click', () => { pick(false); box.focus(); });
      wrap.appendChild(seg);
      presetBtn.setAttribute('aria-pressed', String(usePreset));
      userBtn.setAttribute('aria-pressed', String(!usePreset));
      box.disabled = usePreset;
    }
    box.addEventListener('input', sync);
    btn.addEventListener('click', () => { const n = read(); if (n !== undefined && n !== current) apply(n, btn); });
    wrap.appendChild(box);
    if (opts.unit) wrap.appendChild(el('span', 'set-unit', opts.unit));
    wrap.appendChild(btn);
    const hint = rangeHint(min, max, opts.dflt);
    if (hint) wrap.appendChild(hint);
    return wrap;
  }

  /**
   * A whole number box for a popout form, with its limits (min, max) and
   * the switch's range and default hint under it, as numberSet has them.
   */
  function numberBox(value, min, max, label) {
    const i = el('input'); i.type = 'number'; i.min = String(min); i.max = String(max); i.step = '1';
    if (label) i.setAttribute('aria-label', label);
    i.value = value == null ? '' : String(value);
    return i;
  }
  /** field() for a numberBox: its label, the box, and the range and default hint. */
  function numberField(labelText, box, dflt) {
    const f = field(labelText, box);
    const hint = rangeHint(box.min === '' ? null : box.min, box.max === '' ? null : box.max, dflt);
    if (hint) f.appendChild(hint);
    return f;
  }

  /** A phrase with its first letter in capitals ("delivering power" -> "Delivering power"). */
  function sentenceCase(t) { t = String(t == null ? '' : t); return t ? t.charAt(0).toUpperCase() + t.slice(1) : t; }
