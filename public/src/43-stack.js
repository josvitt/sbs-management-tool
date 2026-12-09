  // =================================================================
  // 43-stack.js: Administration > Stack Management, laid out as the
  // switch's own page: the stack's status and a picture of its units (pick
  // one), then that unit's face with its stacking ports, its number after
  // the next restart and its stack connection speed. Here too: make it
  // active, restart it. Flashing a unit's lights is on Diagnostics >
  // Locate Device (paintLocatePanel, below).
  // =================================================================

  // Standard B1 family a: drawn from the collection (s.health: stackUnits,
  // stackLinks, stackTopology), repainted whole. What is picked and not yet
  // applied lives in s._stackSel = { unit, pick: { unit: ['te1', ...] } }.

  // A stack write (/api/stack/*); the snapshot is refreshed after it so the
  // roles, numbers and ports show what the stack did.
  function stackAction(btn, s, url, body, failLabel, before) {
    return runButtonAction(btn, {
      failLabel,
      run: () => Promise.resolve(before ? before() : null).then((pre) =>
        (pre && !pre.ok) ? pre : apiPost(url, Object.assign({ target: s.target }, body || {}))),
      onApplied: () => markConfigDirty(s),
      settle: () => syncView(s, { nudge: true })
    }).catch(() => { /* toast already shown by the helper */ });
  }

  /** te1/0/3 -> te3: the switch's own short name for a stacking port. */
  const stackShort = (name) => String(name).replace(/^([a-z]+)\d+\/\d+\/(\d+)$/i, '$1$2');

  /** a, b and c. */
  const listWords = (xs) => (xs.length < 2 ? xs.join('') : xs.slice(0, -1).join(', ') + ' and ' + xs[xs.length - 1]);

  function paintStackPanel(s, body) {
    const dv = cellValue;
    const h = s.health;
    clear(body);
    const units = (h && h.stackUnits) || [];
    if (!h || (h.stack || []).length < 2 || !units.length) {
      body.appendChild(el('div', 'empty-state', 'This switch is a single unit, not a stack.'));
      return;
    }
    const links = h.stackLinks || [];
    const num = (u) => Number(dv(u.unit));
    const active = units.find((u) => dv(u.role) === 'Active');
    const sel = s._stackSel || (s._stackSel = { unit: active ? num(active) : num(units[0]), pick: {} });
    let unit = units.find((u) => num(u) === sel.unit);
    if (!unit) { unit = active || units[0]; sel.unit = num(unit); }
    const n = num(unit);

    // ---- Stack Operational Status ----
    body.appendChild(el('div', 'section-title', 'Stack Operational Status'));
    const facts = el('div', 'stk-facts');
    const fact = (k, v) => { facts.appendChild(el('span', 'stk-k', k)); facts.appendChild(el('span', 'stk-v', v)); };
    fact('Stack Topology:', sentenceCase(String(h.stackTopology || 'unknown')));
    fact('Stack Active:', active ? 'Unit ' + num(active) : 'none');
    body.appendChild(facts);

    // The units, top to bottom in the stack order the switch holds
    // (stackOrder: top and bottom unit, 0 when not set; the rest by number),
    // joined where a stacking port joins them; a click picks the unit shown
    // below. The order is the switch's, so it holds whichever unit is active.
    const order = h.stackOrder || {};
    const rank = (u) => (num(u) === Number(order.top) ? -1 : num(u) === Number(order.bottom) ? 99 : num(u));
    const drawn = units.slice().sort((a, b) => rank(a) - rank(b));
    const joined = (a, b) => links.some((l) => Number(dv(l.unit)) === a && Number(dv(l.neighbourUnit)) === b && dv(l.state) === 'active');
    const diagram = el('div', 'stk-diagram');
    drawn.forEach((u, i) => {
      if (i > 0) {
        const prev = num(drawn[i - 1]);
        diagram.appendChild(el('div', 'stk-join' + (joined(prev, num(u)) || joined(num(u), prev) ? ' on' : ''),
          joined(prev, num(u)) || joined(num(u), prev) ? '↕' : ''));
      }
      const b = el('button', 'stk-unit' + (num(u) === n ? ' is-sel' : ''));
      b.type = 'button';
      b.appendChild(el('span', 'stk-num', String(num(u))));
      b.appendChild(el('span', 'stk-model', String(dv(u.model) || '')));
      b.appendChild(el('span', 'stk-role', String(dv(u.role) || '')));
      b.title = 'Show unit ' + num(u);
      b.setAttribute('aria-pressed', num(u) === n ? 'true' : 'false');
      b.addEventListener('click', () => { sel.unit = num(u); paintStackPanel(s, body); });
      diagram.appendChild(b);
    });
    body.appendChild(diagram);

    // Stack Order: which unit is drawn at the top and which at the bottom.
    // Only how the stack is shown changes; nothing restarts.
    const unitOpts = [{ label: 'Not set', value: '0' }].concat(units.map((u) => ({ label: 'Unit ' + num(u), value: String(num(u)) })));
    const orderRow = el('div', 'stk-row');
    orderRow.appendChild(el('span', 'stk-k', 'Stack Order: Top'));
    const topSel = selectInput(unitOpts, String(Number(order.top) || 0));
    topSel.className = 'sw-mini-select';
    topSel.setAttribute('aria-label', 'Unit at the top of the stack');
    orderRow.appendChild(topSel);
    orderRow.appendChild(el('span', 'stk-k', 'Bottom'));
    const botSel = selectInput(unitOpts, String(Number(order.bottom) || 0));
    botSel.className = 'sw-mini-select';
    botSel.setAttribute('aria-label', 'Unit at the bottom of the stack');
    orderRow.appendChild(botSel);
    // With two units, one end decides the other.
    if (units.length === 2) {
      const other = (v) => (v === '0' ? '0' : String(units.map(num).find((x) => String(x) !== v)));
      topSel.addEventListener('change', () => { botSel.value = other(topSel.value); });
      botSel.addEventListener('change', () => { topSel.value = other(botSel.value); });
    }
    if (s.target) {
      orderRow.appendChild(actBtn('Apply', (e) => stackAction(e.currentTarget, s, '/api/stack/order',
        { top: Number(topSel.value), bottom: Number(botSel.value) }, 'Stack order'),
        '', 'Draw the stack with this unit at the top. Nothing restarts.'));
    }
    body.appendChild(orderRow);

    // ---- Unit View and Stack Port Configuration ----
    body.appendChild(el('div', 'section-title', 'Unit View and Stack Port Configuration'));
    body.appendChild(el('div', 'stk-unit-title', 'Unit ' + n + ' (' + (dv(unit.role) || 'Member') + ') - ' + (dv(unit.model) || '')));

    // The unit's face: its copper ports as on the Front panel, then the
    // ports that can stack (in use ones are not in the port list at all),
    // each marked stacking or network; a click on one moves it between the two.
    // Only the stack-capable ports respond to a click.
    const D = derivePorts(s, h);
    const faceUnit = facePorts(D).units.find((x) => x.unit === n);
    const nameOf = (r) => String(dv(r.rlifPresentName) || r.index);
    const face = el('div', 'fp-face');
    for (const list of faceUnit ? faceUnit.blocks : []) {
      if (list.length && isFibre(nameOf(list[0]))) continue;
      const block = el('div', 'fp-block');
      for (const r of list) {
        const name = nameOf(r);
        const poe = D.poeByPort.get(name);
        const st = frontPortState(r, poe);
        // Network ports are drawn for orientation only: this page picks
        // stacking ports, and port settings live under Port Management.
        const b = el('span', faceClass(st, D.uplinks.get(name)) + ' stk-fixed', faceLabel(name));
        b.title = name + ', ' + st.word + ' (not a stacking port)';
        placeOnFace(b, name, list, r);
        block.appendChild(b);
      }
      face.appendChild(block);
    }
    const mine = links.filter((l) => Number(dv(l.unit)) === n);
    const saved = String(dv(unit.stackPortsNext) || '').split(', ').filter(Boolean).map(stackShort);
    const pick = sel.pick[n] || saved;
    if (mine.length) {
      const block = el('div', 'fp-block');
      mine.forEach((l, i) => {
        const name = String(dv(l.port));
        const short = stackShort(name);
        const stacking = pick.includes(short);
        const conn = dv(l.state) === 'active';
        const b = el('button', 'fp-port stk-port' + (stacking ? ' stk-on' : '') + (conn ? ' stk-conn' : ''), faceLabel(name));
        b.type = 'button';
        b.title = name + (stacking ? ', stacking port' : ', network port') +
          (conn ? ', connected to unit ' + dv(l.neighbourUnit) + ' ' + dv(l.neighbourPort) : '') + '. Click to change.';
        b.setAttribute('aria-pressed', stacking ? 'true' : 'false');
        placeOnFace(b, name, mine.map((x) => x), mine[i]);
        b.addEventListener('click', () => {
          const next = stacking ? pick.filter((x) => x !== short) : pick.concat([short]);
          sel.pick[n] = mine.map((x) => stackShort(dv(x.port))).filter((x) => next.includes(x));
          paintStackPanel(s, body);
        });
        block.appendChild(b);
      });
      face.appendChild(block);
    }
    body.appendChild(face);
    const legend = el('span', 'fp-legend');
    for (const [cls, word] of [['fp-port stk-port stk-on', 'Stacking port'], ['fp-port stk-port', 'Network port'], ['fp-port stk-port stk-on stk-conn', 'Active stack connection']]) {
      const item = el('span', 'leg');
      item.appendChild(el('span', cls));
      item.appendChild(el('span', null, word));
      legend.appendChild(item);
    }
    body.appendChild(legend);

    // Stacking ports picked but not applied, and ports applied that take
    // effect at the next restart.
    const now = String(dv(unit.stackPortsNow) || '').split(', ').filter(Boolean).map(stackShort);
    const changed = pick.join() !== saved.join();
    if (s.target && changed) {
      const row = el('div', 'tbl-add');
      row.appendChild(el('span', 'sw-mini-label', 'Stack ports ' + (listWords(pick) || 'none') + ' on'));
      const scope = selectInput([{ label: 'unit ' + n, value: String(n) }, { label: 'every unit', value: '0' }], String(n));
      scope.className = 'sw-mini-select';
      row.appendChild(scope);
      row.appendChild(el('span', 'sw-mini-label', ''));
      row.appendChild(actGroup([
        actBtnConfirm('Apply', (e) => stackAction(e.currentTarget, s, '/api/stack/ports', { unit: Number(scope.value), ports: pick }, 'Stack ports')
          .then(() => { delete sel.pick[n]; }), 'danger', 'The unit stacks on these ports from its next restart', {
          explain: 'The change takes effect when the unit next restarts. If the stack cables are not on these ports then, the units come up as separate switches.'
        }),
        actBtn('Cancel', () => { delete sel.pick[n]; paintStackPanel(s, body); })]));
      body.appendChild(row);
    } else if (saved.length && saved.join() !== now.join()) {
      body.appendChild(el('div', 'card-sub', 'From its next restart unit ' + n + ' stacks on ' + listWords(saved) +
        ' (now ' + (listWords(now) || 'none') + ').'));
    }

    // Unit ID After Reset: auto, or 1 to 8. Two units on one number do not
    // form a stack, so auto is every unit or none: numbering one unit by hand
    // while the others are on auto first puts every unit back on its own number.
    const next = unit.unitAfterReboot ? String(dv(unit.unitAfterReboot)) : String(n);
    const anyAuto = units.some((u) => u.unitAfterReboot && String(dv(u.unitAfterReboot)) === 'auto');
    const idRow = el('div', 'stk-row');
    idRow.appendChild(el('span', 'stk-k', 'Unit ID After Reset:'));
    const id = selectInput([{ label: 'Auto', value: 'auto' }].concat([1, 2, 3, 4, 5, 6, 7, 8].map((k) => ({ label: String(k), value: String(k) }))), next);
    id.className = 'sw-mini-select';
    id.setAttribute('aria-label', 'Unit ' + n + ' ID after reset');
    idRow.appendChild(id);
    if (s.target) {
      const apply = actBtnConfirm('Apply', (e) => {
        const to = id.value;
        if (to === 'auto') return stackAction(e.currentTarget, s, '/api/stack/renumber', { to: 'auto' }, 'Unit ID');
        const pre = anyAuto ? () => apiPost('/api/stack/renumber', { target: s.target, to: 'manual' }) : null;
        return stackAction(e.currentTarget, s, '/api/stack/renumber', { unit: n, to: Number(to) }, 'Unit ID', pre);
      }, '', 'Takes effect at the unit’s next restart', {
        explain: 'Takes effect at the next restart. Auto applies to every unit. A number applies to this unit' +
          (anyAuto ? ', and puts every other unit back on its own number, since auto is all units or none.' : '; two units may not share one.')
      });
      idRow.appendChild(apply);
    }
    body.appendChild(idRow);
    const speed = el('div', 'stk-row');
    speed.appendChild(el('span', 'stk-k', 'Unit ' + n + ' Stack Connection Speed:'));
    speed.appendChild(el('span', 'stk-v', sentenceCase(String(dv(unit.stackSpeed) || 'unknown'))));
    body.appendChild(speed);

    // The unit's own actions.
    if (s.target) {
      const acts = el('div', 'tbl-add');
      acts.appendChild(actGroup([
        dv(unit.role) === 'Active' ? null : actBtnConfirm('Make active', (e) => stackAction(e.currentTarget, s, '/api/stack/make-active', { unit: n }, 'Make active'),
          'danger', 'Make unit ' + n + ' the unit that runs the stack', {
            explain: 'The stack hands control to unit ' + n + '. The switch may stop answering for a few minutes while it does.'
          }),
        actBtnConfirm('Restart unit', (e) => stackAction(e.currentTarget, s, '/api/stack/reload-unit', { unit: n }, 'Restart unit'),
          'danger', 'Restart unit ' + n + ' only', {
            explain: dv(unit.role) === 'Active'
              ? 'Unit ' + n + ' runs the stack: the standby unit takes over while it restarts, and the switch may stop answering for a few minutes. Unsaved changes are lost.'
              : 'Every port on unit ' + n + ' goes down for a few minutes while it restarts.'
          })]));
      body.appendChild(acts);
    }
  }

  // Diagnostics > Locate Device: blink a unit's port lights green, to
  // find it in the rack. Each unit of a stack gets its own button; a single
  // switch is unit 1.
  function paintLocatePanel(s, body) {
    const dv = cellValue;
    const h = s.health;
    clear(body);
    const units = (h && h.stackUnits) || [];
    const rows = units.length
      ? units.map((u) => ({ n: Number(dv(u.unit)), label: 'Unit ' + dv(u.unit) + ' (' + (dv(u.role) || 'Member') + ')' + (dv(u.model) ? ' - ' + dv(u.model) : '') }))
      : [{ n: 1, label: 'This switch' }];
    body.appendChild(el('div', 'card-sub', 'The port lights of the unit blink green for the time chosen.'));
    const secs = selectInput([10, 30, 60].map((k) => ({ label: k + ' seconds', value: String(k) })), '30');
    secs.className = 'sw-mini-select';
    secs.setAttribute('aria-label', 'How long to flash');
    const how = el('div', 'stk-row');
    how.appendChild(el('span', 'stk-k', 'Flash for:'));
    how.appendChild(secs);
    body.appendChild(how);
    for (const r of rows) {
      const row = el('div', 'stk-row');
      row.appendChild(el('span', 'stk-v', r.label));
      if (s.target) {
        row.appendChild(actBtn('Flash lights', (e) => stackAction(e.currentTarget, s, '/api/stack/locate', { unit: r.n, seconds: Number(secs.value) }, 'Flash lights'),
          '', 'Blink ' + (units.length ? 'unit ' + r.n + '’s' : 'the switch’s') + ' lights green, to find it in the rack'));
      }
      body.appendChild(row);
    }
  }
