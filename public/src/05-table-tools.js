  // =================================================================
  // 05-table-tools.js: a table's buttons and filter, as the switch's own
  // web page has them. A row is chosen with the tick box (or radio button)
  // at its start, and Edit, Delete and the rest sit once, beside Add at the
  // table's heading, for the row or rows chosen. A table of every port and
  // LAG has the page's "Interface Type equals to" filter.
  // The rows still build their own actions (actGroup in the last cell);
  // keyedTable (05-keyed-table.js) hands them to the pieces here.
  // =================================================================

  // One word for one act, as the switch's page names it.
  const TOOL_WORDS = { Change: 'Edit', Open: 'Edit', Remove: 'Delete' };
  const toolWord = (label) => TOOL_WORDS[label] || label;
  const TOOL_ORDER = ['Edit', 'Delete'];
  const toolRank = (w) => { const i = TOOL_ORDER.indexOf(w); return i < 0 ? TOOL_ORDER.length : i; };

  // The heading of the column that names a port or LAG.
  const IFACE_COL = /^(Interface|Port|LAG)( Name)?$/;

  /** The act buttons in a row spec's last cell, or null when it holds something else as well. */
  function rowActsOf(row) {
    const c = row && row.cells[row.cells.length - 1];
    const g = c && c.cellNode;
    if (!g || !g.classList || !g.classList.contains('tbl-acts')) return null;
    const btns = Array.from(g.children);
    return btns.length && btns.every((b) => b.classList.contains('tbl-act-btn')) ? btns : null;
  }

  /** What a row button is called, whether or not it is waiting for a second tap. */
  const actLabelOf = (b) => toolWord(b.dataset.act || b.textContent.trim());

  /**
   * The tools of one keyed table. kt: { wrap, tb, htr, gtr (the row of group
   * headings, if any), rows() (the row specs shown), editMany(keys) (opens
   * one form for several rows; without it Edit takes one row) }.
   * Returns { on, sync(), pickCell(tr), node }.
   */
  function tableTools(kt) {
    const picked = new Set();
    const node = el('span', 'tbl-tools');
    const btns = new Map();
    let multi = false;
    let headBox = null;
    const api = { on: false, node, wrap: kt.wrap, sync, pickCell };

    const trs = () => Array.from(kt.tb.children).filter((tr) => tr._ktKey !== undefined);
    const actsIn = (tr) => { const g = tr.lastElementChild && tr.lastElementChild.querySelector('.tbl-acts'); return g ? Array.from(g.children).filter((b) => b.classList.contains('tbl-act-btn')) : []; };
    const chosen = () => trs().filter((tr) => picked.has(tr._ktKey));
    const nameOf = (tr) => { const td = Array.from(tr.children).find((x) => !x.classList.contains('tbl-pick') && x.textContent.trim()); return td ? td.textContent.trim() : 'this row'; };

    function pickCell(tr) {
      const td = el('td', 'tbl-pick');
      const box = el('input');
      box.type = multi ? 'checkbox' : 'radio';
      if (!multi) box.name = 'pick-' + (kt.wrap._pickName = kt.wrap._pickName || String(++choiceSeq));
      box.checked = picked.has(tr._ktKey);
      td.addEventListener('click', (e) => e.stopPropagation());
      box.addEventListener('change', () => {
        if (!multi) picked.clear();
        if (box.checked) picked.add(tr._ktKey); else picked.delete(tr._ktKey);
        paint();
      });
      td.appendChild(box);
      return td;
    }

    // Turn the tools on the first time a row brings an act.
    function start() {
      api.on = true;
      kt.wrap.classList.add('has-tools');
      multi = !!kt.editMany || kt.rows().some((r) => (rowActsOf(r) || []).some((b) => actLabelOf(b) === 'Delete'));
      const th = el('th', 'tbl-pick-h');
      if (multi) {
        headBox = el('input'); headBox.type = 'checkbox'; headBox.setAttribute('aria-label', 'Choose every row');
        headBox.addEventListener('change', () => { picked.clear(); if (headBox.checked) for (const tr of trs()) picked.add(tr._ktKey); paint(); });
        th.appendChild(headBox);
      } else th.appendChild(el('span', 'sr-only', 'Choose'));
      kt.htr.insertBefore(th, kt.htr.firstChild);
      if (kt.gtr) kt.gtr.insertBefore(el('th', 'th-none'), kt.gtr.firstChild);
      for (const tr of trs()) tr.insertBefore(pickCell(tr), tr.firstChild);
    }

    function sync() {
      if (!api.on) { if (!kt.rows().some(rowActsOf)) return; start(); }
      const have = new Set(trs().map((tr) => tr._ktKey));
      for (const k of Array.from(picked)) if (!have.has(k)) picked.delete(k);
      paint();
    }

    function paint() {
      const rows = trs();
      const sel = chosen();
      for (const tr of rows) {
        const box = tr.firstElementChild && tr.firstElementChild.querySelector('input');
        if (box) { box.checked = picked.has(tr._ktKey); box.setAttribute('aria-label', 'Choose ' + nameOf(tr)); }
        tr.classList.toggle('is-picked', picked.has(tr._ktKey));
      }
      if (headBox) { headBox.checked = !!rows.length && sel.length === rows.length; headBox.indeterminate = sel.length > 0 && sel.length < rows.length; headBox.disabled = !rows.length; }
      const words = Array.from(new Set(rows.flatMap((tr) => actsIn(tr).map(actLabelOf)))).concat(Array.from(btns.keys()));
      const list = Array.from(new Set(words)).sort((a, b) => toolRank(a) - toolRank(b));
      for (const w of list) if (!btns.has(w)) btns.set(w, toolBtn(w));
      list.forEach((w, i) => { const b = btns.get(w); if (node.children[i] !== b) node.insertBefore(b, node.children[i] || null); });
      for (const w of list) {
        const b = btns.get(w);
        if (b._busy) continue;
        const acts = sel.map((tr) => actsIn(tr).find((x) => actLabelOf(x) === w));
        const many = w === 'Delete' || (w === 'Edit' && !!kt.editMany);
        const ok = sel.length > 0 && acts.every((x) => x && !x.disabled) && (many || sel.length === 1);
        b.disabled = !ok;
        b.title = !sel.length ? 'Choose a row first' : (!acts.every(Boolean) ? 'Not for ' + (sel.length > 1 ? 'every row chosen' : nameOf(sel[0]))
          : (!many && sel.length > 1 ? 'Choose one row' : (acts[0].title || '')));
      }
    }

    function toolBtn(word) {
      const b = el('button', 'btn head-btn' + (word === 'Delete' ? ' danger' : ''), word);
      b.type = 'button';
      b.dataset.restLabel = word;
      const acts = () => chosen().map((tr) => ({ tr, act: actsIn(tr).find((x) => actLabelOf(x) === word) })).filter((x) => x.act);
      const first = () => acts()[0];
      withConfirm(b, async () => {
        const list = acts();
        if (!list.length) return;
        if (word === 'Edit' && list.length > 1) { kt.editMany(list.map((x) => x.tr._ktKey)); return; }
        if (!list[0].act._sure) {
          list[0].act.click();
          if (word === 'Edit') pickerIn(list[0].tr);
          return;
        }
        b._busy = true;
        await runChosen(list.map((x) => x.act), b);
        b._busy = false;
        sync();
      }, {
        label: word, when: () => { const x = first(); return !!(x && x.act._sure); },
        get danger() { const x = first(); return !!(x && x.act._sure && x.act._sure.danger); },
        confirmText: () => { const l = acts(); const o = l[0].act._sure; const t = textOf(o.confirmText); return l.length > 1 ? 'Tap again to ' + word.toLowerCase() + ' ' + l.length + ' rows' : (t || tapAgainText(word)); },
        explain: () => { const l = acts(); return l.length === 1 ? textOf(l[0].act._sure.explain) : Array.from(new Set(l.map((x) => textOf(x.act._sure.explain)).filter(Boolean))).join(' '); }
      });
      return b;
    }

    // The Edit form's own Interface picker, as the switch's has: another
    // interface of the same table without closing first.
    function pickerIn(tr) {
      const col = Array.from(kt.htr.children).findIndex((th) => IFACE_COL.test(th.textContent.trim()));
      if (col < 0) return;
      const pane = document.querySelector('.port-detail .pd-pane');
      if (!pane || pane.parentNode.querySelector('.edit-iface')) return;
      const rows = trs().filter((x) => actsIn(x).some((a) => actLabelOf(a) === 'Edit' && !a.disabled));
      if (rows.length < 2) return;
      const sel = selectInput(rows.map((x) => ({ value: x._ktKey, label: x.children[col] ? x.children[col].textContent.trim() : x._ktKey })), tr._ktKey);
      sel.addEventListener('change', () => {
        const next = trs().find((x) => x._ktKey === sel.value);
        const act = next && actsIn(next).find((a) => actLabelOf(a) === 'Edit');
        if (!act) return;
        picked.clear(); picked.add(next._ktKey); paint();
        act.click();
        pickerIn(next);
        const again = document.querySelector('.port-detail .edit-iface select');
        if (again) again.focus();
      });
      const f = field('Interface', sel, 'snmp-field edit-iface');
      // Beside the pane, not in it: a form that reads the switch first redraws its pane.
      pane.parentNode.insertBefore(f, pane);
    }

    return api;
  }

  /** Run the confirmed acts of several rows one after the other; a failure stops the rest. */
  async function runChosen(acts, btn) {
    const jobs = acts.map((a) => a._sure.run);
    buttonSpin(btn);
    applyBatch = new Map();
    let ok = true;
    try {
      for (const run of jobs) {
        lastAction = null;
        const proxy = el('button', '', btn.dataset.restLabel);
        const made = run({ currentTarget: proxy, target: proxy, stopPropagation() {}, preventDefault() {} });
        if (made && typeof made.then === 'function') await made.catch(() => null);
        ok = lastAction ? await lastAction : true;
        if (!ok) break;
      }
    } finally {
      const reads = Array.from(applyBatch.values());
      applyBatch = null;
      await Promise.all(reads.map((f) => Promise.resolve(f()).catch(() => null)));
    }
    if (ok) flashButtonOk(btn);
    else { btn.disabled = false; clear(btn); btn.appendChild(document.createTextNode(btn.dataset.restLabel)); }
    return ok;
  }

  // ---------- where the tools go ----------

  // The heading a table stands under: the nearest sub-heading before it in
  // its container, or the card's own header when it is the first.
  function toolSlotFor(wrap) {
    for (let n = wrap.previousElementSibling; n; n = n.previousElementSibling) {
      if (n.classList.contains('sub-head')) {
        let a = n.querySelector(':scope > .sub-acts');
        if (!a) { a = el('div', 'sub-acts'); n.insertBefore(a, n.querySelector(':scope > .sub-desc')); }
        return a;
      }
      if (n.classList.contains('table-scroll') && !n.querySelector('.set-table')) return null;
    }
    const card = wrap.closest('.panel-part') ? null : wrap.closest('.panel');
    const head = card && card.querySelector('.panel-head');
    if (!head) return null;
    let slot = head.querySelector('.head-acts');
    if (!slot) {
      slot = el('span', 'head-acts');
      head.insertBefore(slot, head.querySelector('.head-tag') || head.querySelector('.panel-act'));
    }
    return slot;
  }

  // Move an "+ Add" (addDialog) to the front of its heading's buttons.
  function placeAdd(slot) {
    const btn = slot.firstChild;
    let at = null;
    for (let n = slot.previousElementSibling; n && !at; n = n.previousElementSibling) {
      if (!n.classList.contains('sub-head')) continue;
      at = n.querySelector(':scope > .sub-acts');
      if (!at) { at = el('div', 'sub-acts'); n.insertBefore(at, n.querySelector(':scope > .sub-desc')); }
    }
    if (!at) at = toolSlotFor(slot);
    if (btn && at) at.insertBefore(btn, at.firstChild);
    slot.remove();
  }

  /** Put every table's tools and filter by its heading. Safe to call again. */
  function placeTableTools(root) {
    for (const slot of root.querySelectorAll('.add-slot')) placeAdd(slot);
    for (const old of root.querySelectorAll('.tbl-tools')) if (old._for && !old._for.isConnected) old.remove();
    for (const wrap of root.querySelectorAll('.table-scroll.has-tools')) {
      const t = wrap._tools;
      if (!t || !t.on) continue;
      t.node._for = wrap;
      if (t.node.isConnected && t.node.parentNode !== wrap) continue;
      const slot = toolSlotFor(wrap);
      if (slot) slot.appendChild(t.node); else wrap.insertBefore(t.node, wrap.firstChild);
    }
  }

  // ---------- the interface type filter ----------

  // "Port of Unit 1", "Port of Unit 2" or "LAG" for a cell that names an
  // interface; '' for anything else.
  function ifaceTypeOf(text) {
    const t = String(text == null ? '' : text).trim();
    if (/^(po|lag)\s*\d+/i.test(t)) return 'LAG';
    const m = /^[A-Za-z]+(\d+)\/\d+\/\d+/.exec(t);
    if (m) return 'Port of Unit ' + m[1];
    return /^[A-Za-z]{2,}\d+$/.test(t) ? 'Port of Unit 1' : '';
  }

  /**
   * The filter above a table of interfaces, or null when the table is not
   * one: "Filter: Interface Type equals to [Port of Unit 1] Go". store keeps
   * the choice across paints; onGo() redraws the rows.
   */
  function ifaceFilter(cols, rows, store, onGo) {
    const col = cols.findIndex((c) => IFACE_COL.test(c));
    if (col < 0 || rows.length < 12) return null;
    const typeOf = (r) => { const c = r.cells[col]; return ifaceTypeOf(c && typeof c === 'object' ? c.v : c); };
    const types = Array.from(new Set(rows.map(typeOf)));
    if (types.includes('') || types.length < 2) return null;
    types.sort((a, b) => (a === 'LAG') - (b === 'LAG') || a.localeCompare(b));
    if (!types.includes(store.type)) store.type = '';
    const node = el('div', 'tbl-filter');
    const sel = selectInput([{ value: '', label: 'Any' }].concat(types.map((t) => ({ value: t, label: t }))), store.type || '');
    sel.setAttribute('aria-label', 'Interface Type equals to');
    const go = el('button', 'btn head-btn', 'Go'); go.type = 'button';
    go.addEventListener('click', () => { store.type = sel.value; onGo(); });
    node.appendChild(el('span', 'tbl-filter-lab', 'Filter: Interface Type equals to'));
    node.appendChild(sel);
    node.appendChild(go);
    return { node, keep: (r) => !store.type || typeOf(r) === store.type };
  }
