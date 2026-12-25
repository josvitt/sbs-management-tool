  // =================================================================
  // 34-settings.js: the pieces every Configuration section is built from
  // (MODULE-STANDARD A5): setting rows whose controls wait for the page's
  // Apply, sub-headings inside a card, and actions in a card's header.
  // =================================================================

  // ---------- a page's Apply and Cancel ----------
  // As on the switch's own web page, a setting's control changes nothing by
  // itself: the change waits, and Apply at the top of the page sends every
  // change on it, in the page's order. Cancel puts the switch's values back.

  /**
   * Make `node` a control that waits for Apply. spec:
   *   dirty()    whether it differs from what the switch has (and may be sent)
   *   send(btn)  makes the change; `btn` is handed on to runButtonAction
   *   reset()    puts the switch's value back
   *   warn()     what Apply must say first ({ explain, danger }), or null
   * The bar with Apply and Cancel is drawn by paintApplyBars.
   */
  function staged(node, spec) {
    node.classList.add('staged');
    node._staged = spec;
    const moved = () => { spec.sent = false; syncApplyBars(); };
    node.addEventListener('input', moved);
    node.addEventListener('change', moved);
    return node;
  }

  const stagedIn = (root) => (root ? Array.from(root.querySelectorAll('.staged')) : []);
  const isStagedDirty = (n) => !!(n._staged && !n._staged.sent && n._staged.dirty());
  /** Whether a card holds a change that Apply has not sent: it is not repainted under the reader's hands. */
  const holdsChanges = (body) => stagedIn(body).some(isStagedDirty);

  /** The bar for one page or popout: { node, sync } over the controls in scope(). */
  function applyBar(scope, onCancel) {
    const node = el('div', 'apply-bar');
    const apply = el('button', 'btn primary', 'Apply');
    apply.type = 'button';
    apply.dataset.restLabel = 'Apply';
    const cancel = el('button', 'btn', 'Cancel');
    cancel.type = 'button';
    const waiting = () => stagedIn(scope()).filter(isStagedDirty);
    const warnings = () => waiting().map((n) => (n._staged.warn ? n._staged.warn() : null)).filter(Boolean);
    const sync = () => { if (node._busy) return; const none = !waiting().length; apply.disabled = none; cancel.disabled = none; };
    withConfirm(apply, () => {
      const list = waiting();
      if (!list.length) return;
      node._busy = true;
      cancel.disabled = true;
      sendStaged(list, apply).finally(() => { node._busy = false; syncApplyBars(); });
    }, {
      label: 'Apply', danger: true, when: () => warnings().length > 0,
      explain: () => warnings().map((w) => w.explain).filter(Boolean).join(' ')
    });
    cancel.addEventListener('click', () => {
      for (const n of stagedIn(scope())) if (n._staged.reset) n._staged.reset();
      syncApplyBars();
      if (onCancel) onCancel();
    });
    node.appendChild(apply);
    node.appendChild(cancel);
    sync();
    return { node, sync };
  }

  // ---------- leaving with changes that are not applied ----------
  // Moving to another page, closing a popout or closing the app would lose
  // them, so each asks first.

  /** Ask whether to drop the changes; go() runs only when they may be. */
  function askLeave(go) {
    if (document.querySelector('.leave-dialog')) return;
    const back = el('div', 'leave-dialog');
    const card = el('div', 'dialog-card');
    card.setAttribute('role', 'alertdialog');
    card.setAttribute('aria-modal', 'true');
    card.setAttribute('aria-label', 'Changes not applied');
    card.appendChild(el('div', 'eyebrow', 'Changes not applied'));
    card.appendChild(el('p', 'leave-text', 'You made changes here that are not on the switch yet. Leaving drops them.'));
    const row = el('div', 'row-split');
    const stay = el('button', 'btn primary', 'Keep editing'); stay.type = 'button';
    const drop = el('button', 'btn btn-danger', 'Drop changes'); drop.type = 'button';
    row.appendChild(stay); row.appendChild(drop);
    card.appendChild(row);
    back.appendChild(card);
    const from = document.activeElement;
    const shut = () => { back.remove(); document.removeEventListener('keydown', key, true); };
    const keep = () => { shut(); if (from && from.isConnected && from.focus) from.focus(); };
    // Esc keeps the changes, and Tab stays on the two buttons.
    const key = (e) => {
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); keep(); }
      else if (e.key === 'Tab') { e.preventDefault(); (document.activeElement === stay ? drop : stay).focus(); }
    };
    document.addEventListener('keydown', key, true);
    stay.addEventListener('click', keep);
    drop.addEventListener('click', () => { shut(); go(); });
    back.addEventListener('click', (e) => { if (e.target === back) keep(); });
    document.body.appendChild(back);
    stay.focus();
  }

  /**
   * Watch a popout's own forms (those without staged controls): a control
   * counts as changed while it differs from what it held before it was
   * touched. A filter, a row's tick box and the interface picker send nothing.
   */
  function watchForms(pop) {
    const was = new Map(), touched = new Set();
    const now = (c) => (c.type === 'checkbox' || c.type === 'radio' ? c.checked : c.value);
    const controls = () => Array.from(pop.querySelectorAll('input, select, textarea'))
      .filter((c) => !c.closest('.staged, .tbl-filter, .tbl-pick, .tbl-pick-h, .edit-iface'));
    const snap = () => { for (const c of controls()) if (!was.has(c)) was.set(c, now(c)); };
    const note = (e) => { if (was.has(e.target)) touched.add(e.target); };
    pop.addEventListener('focusin', snap, true);
    pop.addEventListener('pointerdown', snap, true);
    pop.addEventListener('input', note);
    pop.addEventListener('change', note);
    // Applied: what the forms of that pane hold now is on the switch.
    pop._applied = (btn) => { const pane = btn.closest('.pd-pane') || pop; for (const c of was.keys()) if (pane.contains(c)) { was.delete(c); touched.delete(c); } };
    pop._changed = () => !!pop.querySelector('.apply-btn') && !pop.querySelector('.apply-btn .spinner') &&
      Array.from(touched).some((c) => c.isConnected && now(c) !== was.get(c));
  }
  /** Whether an open popout holds changes that are not applied. */
  const popoutHolds = (pop) => !!pop && (holdsChanges(pop) || !!(pop._changed && pop._changed()));

  // What a control that waits for Apply is called: its setting row's title,
  // else its table row's first words, else its own label.
  function stagedName(n) {
    const tr = n.closest('tr');
    const td = tr && (tr.querySelector('.set-title') || Array.from(tr.children).find((x) => !x.contains(n) && !x.classList.contains('tbl-pick') && x.textContent.trim()));
    const own = n.matches('[aria-label]') ? n : n.querySelector('[aria-label]');
    const row = td ? td.textContent.trim() : '', label = (own && own.getAttribute('aria-label')) || '';
    // A row with several of them: which one, too.
    if (row && label && label !== row && tr.querySelectorAll('.staged').length > 1) return label.includes(row) ? label : row + ' (' + label + ')';
    return row || label || 'A setting';
  }

  /**
   * Send the changes one after the other. A write that fails stops the rest,
   * which stay on the page to be tried again (runInTurn). Cards read again
   * once, after the last one (applyBatch, panelWriteAll).
   */
  async function sendStaged(list, btn) {
    const jobs = list.map((n) => {
      const spec = n._staged, go = spec.send;
      return { spec, name: stagedName(n), run: () => go(el('button', '', 'Apply')), done: () => { spec.sent = true; } };
    });
    const cards = [];
    for (const s of switches.values()) for (const p of s.panels || []) if (p._body && list.some((n) => p._body.contains(n))) cards.push([s, p.key]);
    buttonSpin(btn);
    const ok = await runInTurn(jobs, { past: 'Applied', batch: true });
    // A value the switch kept as it was: the control shows it again. The
    // cards are drawn once more, since one that still held a change was left
    // alone while its write was read back.
    if (ok) {
      for (const j of jobs) { j.spec.sent = false; if (j.spec.reset) j.spec.reset(); }
      for (const [s, key] of cards) repaintPanel(s, key);
    }
    if (ok) flashButtonOk(btn);
    else { btn.disabled = false; clear(btn); btn.appendChild(document.createTextNode('Apply')); }
  }

  /**
   * Give the open page, and an open popout, its Apply and Cancel while it
   * holds a control that waits for them. Runs after every change to the page
   * (the observer in 05-keyed-table.js).
   */
  function paintApplyBars() {
    const shown = (root) => stagedIn(root).some((n) => !n.closest('[hidden]'));
    for (const s of switches.values()) {
      const head = s.grid && s.grid.querySelector(':scope > .page-head');
      if (!head) continue;
      const want = shown(s.grid);
      if (want && !head._applyBar) {
        const bar = applyBar(() => s.grid, () => { renderSwitch(s); });
        head._applyBar = bar;
        head.insertBefore(bar.node, head.children[1] || null);
      } else if (!want && head._applyBar) { head._applyBar.node.remove(); head._applyBar = null; }
      if (head._applyBar) { head._applyBar.sync(); head.classList.toggle('has-changes', holdsChanges(s.grid)); }
    }
    for (const pane of document.querySelectorAll('.pd-pane')) {
      const want = shown(pane);
      if (want && !pane._applyBar) {
        pane._applyBar = applyBar(() => pane);
        pane.appendChild(pane._applyBar.node);
      }
      if (pane._applyBar) pane._applyBar.sync();
      closeBeside(pane);
    }
  }
  // A popout's buttons are Apply and Close, side by side at its end.
  function closeBeside(pane) {
    const last = Array.from(pane.querySelectorAll('.apply-btn, .apply-bar .btn.primary')).pop();
    if (!last || pane.querySelector('.pop-close')) return;
    const shut = el('button', 'btn btn-small pop-close', 'Close');
    shut.type = 'button';
    shut.addEventListener('click', () => { const x = pane.closest('.port-detail'); const b = x && x.querySelector('.port-detail-x'); if (b) b.click(); });
    last.parentNode.appendChild(shut);
  }
  // A control on the page changed. An Apply waiting for its second tap goes
  // back to rest, since its warning was about what was picked before.
  function syncApplyBars() {
    for (const b of document.querySelectorAll('.apply-bar .btn.primary')) if (b._disarm) b._disarm();
    paintApplyBars();
  }

  /**
   * An on/off setting, as the switch's page has it: a tick box named Enable.
   * `run(btn)` makes the change when Apply sends it, and returns its promise
   * (usually panelWrite). opts.danger asks for a second tap before Apply
   * turns the setting off (B8), opts.explain says what that does, and
   * opts.disabled shows the state without letting it change. opts.bare
   * leaves the word out, for a cell whose column names the setting.
   */
  function toggleSwitch(on, run, opts) {
    opts = opts || {};
    const node = el('label', 'enable-box');
    const box = el('input');
    box.type = 'checkbox';
    box.checked = !!on;
    if (opts.label) box.setAttribute('aria-label', opts.label);
    if (opts.title) node.title = opts.title;
    node.appendChild(box);
    node.appendChild(el('span', opts.bare ? 'sr-only' : null, 'Enable'));
    node.addEventListener('click', (e) => e.stopPropagation());
    if (opts.disabled) { box.disabled = true; return node; }
    return staged(node, {
      dirty: () => box.checked !== !!on, send: run, reset: () => { box.checked = !!on; },
      warn: () => (on && opts.danger ? { danger: true, explain: opts.explain || (opts.label ? 'This turns off ' + opts.label + '.' : '') } : null)
    });
  }

  /** A keyed-table cell holding a toggleSwitch, rebuilt only when its state changes. */
  function toggleCell(on, run, opts) {
    if (on == null) return { v: 'Not reported' };
    return { cellNode: toggleSwitch(!!on, run, opts), sig: 'sw:' + (on ? 1 : 0) + (opts && opts.disabled ? 'd' : '') };
  }

  /**
   * One setting row: its name on the left, the control right beside it (under
   * it on a phone). `control` is a cell spec: toggleCell, a value ({ v }), or
   * { cellNode, sig } for a select with its Set button. A row never says what
   * the setting does (MODULE-STANDARD A5); `note` is only for live information
   * ("Last synchronized 5 minutes ago.") or a warning about risk.
   */
  function settingRow(key, title, control, note) {
    return { key, cells: [{ setting: { title, note } }, control || { v: '' }] };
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
   * place when some of them hold something other than the switch's default,
   * so hiding them never hides a surprise; otherwise it is empty and hidden.
   * A card that would be blank gives `state`, what is off:
   * offNote(['guest VLAN 20']), offNote(kept, 'Interface-Level Prevention is off.')
   */
  function offNote(kept, state) {
    const k = (kept || []).filter(Boolean);
    const n = el('div', 'card-sub set-foot off-note', [state, k.length ? 'Kept for when it is on: ' + k.join('; ') + '.' : ''].filter(Boolean).join(' '));
    n.hidden = !n.textContent;
    return n;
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

  /**
   * A quiet header or sub-heading button. One that adds a row reads "+ Add"
   * whatever it adds, as the switch's page has it: "+ New VLAN" becomes the
   * button's name for a screen reader and its tooltip.
   */
  function headBtn(label, onClick, title) {
    const adds = /^\+ (?!Add$|Add a reading$|Change )(.+)$/.exec(label);
    const b = el('button', 'btn head-btn', adds ? '+ Add' : label);
    b.type = 'button';
    if (adds) { b.setAttribute('aria-label', adds[1]); title = title || adds[1]; }
    if (title) b.title = title;
    b.addEventListener('click', (e) => { e.stopPropagation(); onClick(e); });
    return b;
  }

  // The "Restore default ..." button of a table's heading; it asks twice.
  function restoreBtn(label, explain, run) {
    const b = el('button', 'btn head-btn', label); b.type = 'button';
    return withConfirm(b, run, { label, danger: true, explain });
  }

  /**
   * Put buttons (or a short text) in a panel's header, before its refresh
   * and fold buttons. Replaces what this panel put there before, so a full
   * paint can call it every time.
   */
  /**
   * A dialog of labelled fields over Apply and Close, as the switch's Add and
   * Edit dialogs are: fields are [label, control, range or note after it].
   * run(btn) sends the form with a write that goes through runButtonAction;
   * once that is done the dialog closes. opts: warn (a node over the fields),
   * confirm (withConfirm's options for Apply), tab (the form's name), onOpen.
   */
  function fieldsDialog(s, title, fields, run, opts) {
    opts = opts || {};
    openTabbedPopout(s, title, [{ label: opts.tab || 'Settings', fill: (pane, close) => {
      if (opts.onOpen) opts.onOpen();
      if (opts.warn) pane.appendChild(opts.warn);
      const sec = el('div', 'acl-fsec-body form-col');
      for (const [name, ctl, after] of fields.filter(Boolean)) {
        const f = field(name, ctl);
        if (after) f.appendChild(typeof after === 'string' ? el('span', 'set-hint', after) : after);
        sec.appendChild(f);
      }
      pane.appendChild(sec);
      if (opts.ready) opts.ready();
      const { actions, apply } = applyActions(title);
      const go = async (e) => {
        lastAction = null;
        run(e.currentTarget);
        if (lastAction && await lastAction) close();
      };
      if (opts.confirm) withConfirm(apply, go, opts.confirm); else apply.addEventListener('click', go);
      pane.appendChild(actions);
    } }], []);
  }

  /**
   * "+ Add" beside the last heading drawn in `body` (or in the card's own
   * header), as the switch has it over a table: it opens fieldsDialog, its
   * boxes back at what they first held.
   */
  function addDialog(s, body, label, fields, run, opts) {
    if (s._ktReconcile) return;
    const boxes = fields.flatMap(([, ctl]) => (ctl.matches('input') ? [ctl] : Array.from(ctl.querySelectorAll('input')))).filter((b) => b.type !== 'checkbox' && b.type !== 'radio');
    const was = boxes.map((b) => b.value);
    const slot = el('span', 'add-slot');
    slot.appendChild(headBtn('+ ' + label, () => fieldsDialog(s, label, fields, run,
      Object.assign({ tab: 'Add', onOpen: () => boxes.forEach((b, i) => { b.value = was[i]; }) }, opts))));
    body.appendChild(slot);
  }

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
   * A list to choose from, for a setting row. It waits for Apply; `apply(value,
   * btn)` makes the change.
   */
  function selectSet(options, current, apply, label) {
    const wrap = el('span', 'set-ctl');
    const sel = selectInput(options, String(current));
    if (label) sel.setAttribute('aria-label', label);
    wrap.appendChild(sel);
    const was = sel.value;
    return staged(wrap, { dirty: () => sel.value !== was, send: (btn) => apply(sel.value, btn), reset: () => { sel.value = was; } });
  }

  /**
   * A line of text for a setting row, as the switch's page has it: the box,
   * then how much of it is used. It waits for Apply; `apply(text, btn)`
   * sends it. opts: max (characters), size (the box's width in characters),
   * secret (a password box, which shows nothing the switch keeps), check
   * (text) => what is wrong with it, or '', hint, a line beside the box, and
   * preview (text), which adds a Preview… button that shows the text typed so far.
   */
  function textSet(current, apply, label, opts) {
    opts = opts || {};
    const was = current == null ? '' : String(current);
    const wrap = el('span', 'set-ctl');
    const box = opts.lines ? el('textarea') : textInput(was);
    if (opts.lines) { box.rows = opts.lines; box.value = was; box.spellcheck = false; box.className = 'set-lines'; }
    if (opts.secret) { box.type = 'password'; box.autocomplete = 'new-password'; }
    if (opts.max) box.maxLength = opts.max;
    if (!opts.lines) box.size = opts.size || Math.min(48, Math.max(20, opts.max || 20));
    if (label) box.setAttribute('aria-label', label);
    wrap.appendChild(box);
    const used = opts.max ? wrap.appendChild(el('span', 'set-hint')) : null;
    if (opts.hint) wrap.appendChild(el('span', 'set-hint', opts.hint));
    if (opts.preview) {
      const see = el('button', 'btn btn-small', 'Preview\u2026'); see.type = 'button'; see.setAttribute('aria-label', 'Preview the ' + String(label || 'text').toLowerCase());
      see.addEventListener('click', () => opts.preview(box.value));
      wrap.appendChild(see);
    }
    if (opts.warn) wrap.appendChild(opts.warn); // shown once something is typed
    const count = () => {
      if (used) used.textContent = '(' + box.value.length + '/' + opts.max + ' characters used)';
      if (opts.warn) opts.warn.hidden = !box.value;
    };
    count();
    box.addEventListener('input', count);
    return staged(wrap, {
      dirty: () => box.value !== was,
      send: (btn) => {
        const wrong = opts.check ? opts.check(box.value) : '';
        if (wrong) { toast(wrong, 'error'); box.focus(); return null; }
        return apply(box.value, btn);
      },
      reset: () => { box.value = was; count(); }
    });
  }

  /**
   * Controls in several setting rows that are one change on the switch (a
   * tick box and the numbers it opens). The first holds the change; the rest
   * only report to it. spec: value() => what Apply would send, send(value,
   * btn), reset(). Give the rows one `sig`, so they are replaced together.
   */
  function stagedTogether(nodes, spec) {
    const was = JSON.stringify(spec.value());
    const own = { dirty: () => JSON.stringify(spec.value()) !== was, send: (btn) => spec.send(spec.value(), btn), reset: spec.reset };
    staged(nodes[0], own);
    const moved = () => { own.sent = false; syncApplyBars(); };
    for (const n of nodes.slice(1)) { n.addEventListener('input', moved); n.addEventListener('change', moved); }
  }

  /** A bare Enable tick box, for stagedTogether: { node, on(), set(on), onChange(fn) }. */
  /**
   * A dialog made of several forms keeps one Apply, as the switch's does: it
   * applies each form that was changed, one after the other. Forms drawn
   * later (once their settings are read) join when they appear.
   */
  function joinForms(pane) {
    const touched = new Set();
    const join = () => {
      const forms = Array.from(pane.querySelectorAll('.apply-btn')).filter((b) => !b._joint);
      if (forms.length < 2 || pane.querySelector('.joint-apply')) return;
      const formOf = (n) => { let at = n; while (at && at !== pane) { if (at.querySelectorAll('.apply-btn').length === 1) return at.querySelector('.apply-btn'); at = at.parentElement; } return null; };
      const note = (e) => { const b = formOf(e.target); if (b) touched.add(b); };
      pane.addEventListener('input', note); pane.addEventListener('change', note);
      for (const b of forms) b.closest('.snmp-form-actions').hidden = true;
      const { actions, apply } = applyActions('Apply');
      apply._joint = true;
      actions.classList.add('joint-apply');
      const changed = () => forms.filter((b) => touched.has(b));
      // A form by its own heading, else by what its button applies.
      const formName = (b) => {
        const t = b.closest('.acl-fsec') && b.closest('.acl-fsec').querySelector('.acl-fsec-title');
        return (t && t.textContent.trim()) || sentenceCase(b.title.replace(/^(Apply|Save|Set) /, '')) || 'A form';
      };
      // A form that asks for a second tap has it asked on this button.
      const asks = () => changed().filter((b) => b._confirm && (!b._confirm.when || b._confirm.when()));
      withConfirm(apply, async () => {
        const go = changed();
        if (!go.length) { toast('Nothing changed.', 'ok'); return; }
        buttonSpin(apply);
        // A form closes the window once it is applied. With more to send, the
        // window waits for the last one, so one that fails can be tried again.
        const pop = pane.closest('.port-detail-back');
        let shut = false;
        if (pop && go.length > 1) pop.remove = () => { shut = true; };
        const all = await runInTurn(go.map((b) => ({ name: formName(b), run: () => { if (b._confirm) b._armed = true; b.click(); },
          // Applied: a second try sends only the rest.
          done: () => { if (go.length > 1) touched.delete(b); },
          // The form's own line says the same reason.
          failed: () => { const own = ownErrLine(b.closest('.snmp-form-actions')); if (own) own.remove(); } })), { past: 'Applied', silentOk: true });
        if (pop) { delete pop.remove; if (shut && all) pop.remove(); }
        apply.disabled = false; clear(apply); apply.appendChild(document.createTextNode('Apply'));
      }, { when: () => asks().length > 0, danger: true,
        explain: () => asks().map((b) => textOf(b._confirm.explain)).filter(Boolean).join(' ') });
      pane.appendChild(actions);
      closeBeside(pane);
    };
    join();
    new MutationObserver(join).observe(pane, { childList: true, subtree: true });
  }
  function enableWrap(box, label) {
    const lab = el('label', 'enable-box');
    box.setAttribute('aria-label', label);
    lab.appendChild(box); lab.appendChild(el('span', null, 'Enable'));
    return lab;
  }
  function enableBox(on, label) {
    const node = el('label', 'enable-box');
    const box = el('input'); box.type = 'checkbox'; box.checked = !!on;
    if (label) box.setAttribute('aria-label', label);
    node.appendChild(box); node.appendChild(el('span', null, 'Enable'));
    node.addEventListener('click', (e) => e.stopPropagation());
    return { node, on: () => box.checked, set: (v) => { box.checked = !!v; }, onChange: (fn) => { box.addEventListener('change', fn); fn(); } };
  }

  /** A number box with its unit, range and default, for stagedTogether: { node, box, value() }. */
  function numberCtl(value, min, max, label, opts) {
    opts = opts || {};
    const node = el('span', 'set-ctl');
    const box = numberBox(value, min, max, label);
    box.className = 'set-num';
    node.appendChild(box);
    if (opts.unit) node.appendChild(el('span', 'set-unit', opts.unit));
    node.appendChild(rangeHint(min, max, opts.dflt));
    return { node, box, value: () => (box.value === '' ? null : Number(box.value)), ok: () => box.value !== '' && box.checkValidity() };
  }

  /**
   * The switch's pair for a number that can be off: "Password Aging: Enable",
   * then "Password Aging Time" with its box, greyed while it is off. On the
   * switch it is one value with 0 for off. first and second are the rows'
   * [title, note?]; send(n, btn) gets 0 for off.
   */
  function enableNumberRows(key, first, second, current, range, send) {
    const [min, max, dflt, unit] = range;
    const on = enableBox(current > 0, first[0]);
    const num = numberCtl(current > 0 ? current : dflt, min, max, second[0], { unit, dflt });
    on.onChange(() => { num.box.disabled = !on.on(); });
    stagedTogether([on.node, num.node], {
      value: () => (on.on() ? num.value() : 0),
      send: (n, btn) => {
        if (on.on() && !num.ok()) { toast(second[0] + ' must be a whole number from ' + min + ' to ' + max + '.', 'error'); num.box.focus(); return null; }
        return send(n, btn);
      },
      reset: () => { on.set(current > 0); num.box.value = String(current > 0 ? current : dflt); num.box.disabled = !on.on(); }
    });
    const sig = key + ':' + current;
    return [settingRow(key, first[0], { cellNode: on.node, sig }, first[1]), settingRow(key + ':n', second[0], { cellNode: num.node, sig }, second[1])];
  }

  /**
   * A setting row's control made of several fields that change together (a
   * choice and its box, a name and its password), as the switch's page has
   * them in place. `tab` is a form as a popout takes it ({ fill(pane) }, its
   * button from applyActions): here it stands in the row, and the page's
   * Apply presses that button. opts.note keeps the form's closing warning.
   */
  function formSet(tab, opts) {
    opts = opts || {};
    const wrap = el('div', 'form-set');
    let go = null;
    let was = '';
    const read = () => JSON.stringify(Array.from(wrap.querySelectorAll('input, select, textarea')).filter((c) => !c.closest('[data-aside]')).map((c) =>
      (c.type === 'checkbox' || c.type === 'radio' ? c.checked : (c.multiple ? Array.from(c.options).map((o) => o.value) : c.value))));
    const draw = () => {
      clear(wrap);
      tab.fill(wrap);
      go = wrap.querySelector('.apply-btn');
      if (go) {
        const acts = go.parentNode;
        go.hidden = true;
        if (acts.children.length === 1) acts.hidden = true;
      }
      if (!opts.note) for (const n of wrap.querySelectorAll(':scope > .card-sub')) n.remove();
      was = read();
    };
    draw();
    return staged(wrap, { dirty: () => read() !== was, send: () => { if (go) { go.disabled = false; go.click(); } }, reset: draw });
  }

  /**
   * A choice from a short fixed list, drawn as the switch's own radio
   * buttons are: every choice in view, in the switch's order, one picked.
   * Returns { node, value(), onChange(fn), set(value) }. Use it in a form
   * where the switch's page has radio buttons; choiceSet is the same for a
   * setting row, where it waits for Apply.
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
    return { node: group, value, set: (v) => { for (const r of radios) r.checked = r.value === String(v); }, onChange: (fn) => { for (const r of radios) r.addEventListener('change', () => fn(value())); } };
  }

  /**
   * choicePick for a setting row (same arguments as selectSet): it waits for
   * Apply. Use it where the switch's page offers the choices as radio
   * buttons; a long list stays a select (selectSet). `opts.confirm` makes
   * Apply ask twice ({ explain }), for a change that disturbs the network.
   */
  function choiceSet(options, current, apply, label, opts) {
    opts = opts || {};
    const wrap = el('span', 'set-ctl');
    const pick = choicePick(options, current, label);
    wrap.appendChild(pick.node);
    return staged(wrap, {
      dirty: () => pick.value() !== String(current), send: (btn) => apply(pick.value(), btn), reset: () => pick.set(current),
      warn: () => (opts.confirm ? { explain: textOf(opts.confirm.explain), danger: opts.confirm.danger } : null)
    });
  }

  /**
   * Something the switch does once when its page is applied (Clear Table,
   * Reapply Smartport Macro): its choices as radio buttons with none picked.
   * Apply sends the one picked, after asking twice, and clears the pick.
   * opts: { explain } what the second tap says; { none } a first choice that does nothing.
   */
  function onceSet(options, apply, label, opts) {
    opts = opts || {};
    const wrap = el('span', 'set-ctl');
    const pick = choicePick(options.concat(opts.none ? [{ value: '', label: opts.none }] : []), '', label);
    wrap.appendChild(pick.node);
    return staged(wrap, {
      dirty: () => pick.value() !== '', send: (btn) => apply(pick.value(), btn), reset: () => pick.set(''),
      warn: () => ({ explain: opts.explain, danger: true })
    });
  }
  const textOf = (x) => (typeof x === 'function' ? x() : x) || '';

  /**
   * Several on/off choices that share one setting row, drawn as the
   * switch's own tick boxes (checkPick), for a row where the switch's page
   * lists check boxes under one label. They wait for Apply; apply(values,
   * btn) sends the values ticked, in the options' order. `opts.confirm`
   * makes Apply ask twice, as in choiceSet.
   */
  function checksSet(options, current, apply, label, opts) {
    opts = opts || {};
    const wrap = el('span', 'set-ctl');
    const pick = checkPick(options, current, label);
    wrap.appendChild(pick.node);
    const now = () => pick.values().join(',');
    const was = now();
    return staged(wrap, {
      dirty: () => now() !== was, send: (btn) => apply(pick.values(), btn),
      reset: () => { const on = was.split(','); for (const b of pick.node.querySelectorAll('input')) b.checked = on.includes(b.value); },
      warn: () => (opts.confirm ? { explain: textOf(opts.confirm.explain), danger: opts.confirm.danger } : null)
    });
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
   * A whole number, laid out as the switch's web page has it: the box, its
   * unit, then the range and default (rangeHint). It waits for Apply, which
   * sends a number within min..max; apply(n, btn) makes the change.
   *
   * opts (all optional):
   *   unit   the unit after the box ("s", "min", "%").
   *   dflt   the switch's default, shown in the hint.
   *   preset the GUI's radio pair for a timer or a limit: a choice that
   *          stands for one fixed value, and "User Defined", which opens the
   *          box. { label: 'Use Default' | 'No Limitation' | 'Immediate',
   *          value }: value null means "none" (sent as null). With
   *          useDefault: true the preset is "Use Default", worth `dflt`.
   *          The box is greyed while the preset is picked; Apply sends the
   *          preset's value.
   *   own    the box's choice beside the preset, when it is not "User Defined".
   *   step   the number must be a multiple of this (a bridge priority: 4096).
   */
  function numberSet(current, min, max, apply, label, opts) {
    // A bare string is the unit, as callers wrote it before opts.
    opts = typeof opts === 'string' ? { unit: opts } : (opts || {});
    const preset = opts.preset || (opts.useDefault && opts.dflt != null ? { label: 'Use Default', value: opts.dflt } : null);
    const wrap = el('span', 'set-ctl');
    const step = opts.step || 1;
    const box = numberBox(null, min, max, label);
    box.step = String(step);
    box.className = 'set-num';
    const onPreset = !!preset && (current === preset.value || current == null);
    // While the preset is picked the greyed box shows the default, when the
    // switch names one, else nothing ("No Limit" is not a number to show).
    const presetShows = opts.dflt != null ? String(opts.dflt) : '';
    let pair = null;
    const usePreset = () => !!pair && pair.value() === 'preset';
    if (preset) {
      pair = choicePick([{ label: preset.label, value: 'preset' }, { label: opts.own || 'User Defined', value: 'user' }], onPreset ? 'preset' : 'user', label);
      wrap.appendChild(pair.node);
      pair.onChange(() => {
        box.disabled = usePreset();
        if (usePreset()) box.value = presetShows;
        else { if (box.value === '') box.value = String(opts.dflt != null ? opts.dflt : min); box.focus(); }
      });
    }
    const show = () => { box.value = onPreset ? presetShows : (current == null ? '' : String(current)); box.disabled = onPreset; };
    show();
    // undefined: not a value.
    const read = () => {
      if (usePreset()) return preset.value;
      if (box.value === '') return undefined;
      const n = Number(box.value);
      return Number.isInteger(n) && n >= min && n <= max && n % step === 0 ? n : undefined;
    };
    wrap.appendChild(box);
    if (opts.unit) wrap.appendChild(el('span', 'set-unit', opts.unit));
    const hint = rangeHint(min, max, opts.dflt);
    if (hint) wrap.appendChild(hint);
    const was = box.value + '|' + usePreset();
    return staged(wrap, {
      dirty: () => box.value + '|' + usePreset() !== was && read() !== current,
      send: (btn) => {
        const n = read();
        if (n === undefined) { toast((label || 'The number') + ' must be ' + (step > 1 ? 'a multiple of ' + step : 'a whole number') + ' from ' + min + ' to ' + max + '.', 'error'); box.focus(); return null; }
        return apply(n, btn);
      },
      reset: () => { if (pair) pair.set(onPreset ? 'preset' : 'user'); show(); }
    });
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
