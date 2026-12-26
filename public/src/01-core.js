  // =================================================================
  // 01-core.js: Logging, small helpers, runButtonAction and the shared building blocks every module uses (writes, confirm, table actions, index codecs).
  // =================================================================

  // =================================================================
  // The page's pass
  // =================================================================
  // The app takes a call only with two halves of its key (go/internal/dashkey):
  // the browser's cookie, and this page's pass. The browser sends the cookie to
  // every web server on this PC, but the pass is kept in this page's own
  // storage, which only pages of this same address and port can read. It comes
  // once, after the # of the address the dashboard is opened with.
  const PAGE_PASS_KEY = 'sbs-page-pass';
  let pagePass = '';
  (() => {
    const hash = (window.location && window.location.hash) || '';
    const given = /^#pass=([0-9a-f]{64})$/.exec(hash);
    try {
      if (given) localStorage.setItem(PAGE_PASS_KEY, given[1]);
      pagePass = localStorage.getItem(PAGE_PASS_KEY) || '';
    } catch (e) { /* this browser keeps nothing: the pass lasts until the page closes */ }
    if (given) {
      pagePass = given[1];
      window.history.replaceState(null, '', window.location.pathname + window.location.search);
    }
  })();
  /** The app's own address for path with the pass in it, for what takes no headers. */
  const withPagePass = (path) => pagePass ? path + (path.includes('?') ? '&' : '?') + 'pass=' + pagePass : path;
  /** fetch, with the pass on calls to the app itself. */
  const fetch = (path, options) => {
    if (!pagePass || !/^\/api\//.test(path)) return window.fetch(path, options);
    const o = Object.assign({}, options);
    o.headers = Object.assign({}, o.headers, { 'X-SBS-Page': pagePass });
    return window.fetch(path, o);
  };

  // =================================================================
  // Logging
  // =================================================================
  // The page has no log view: each line goes to the browser console and to
  // the server's app.log (POST /api/log, logger.js), which keeps it on disk.
  function appLog(level, message, meta) {
    const ts = new Date().toISOString();
    const fn = level === 'error' ? console.error : (level === 'warn' ? console.warn : console.log);
    fn('[' + ts + ']', message, meta || '');

    try {
      fetch('/api/log', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ level, message, meta: sanitizeMeta(meta) })
      }).catch(() => {});
    } catch (e) { /* ignore */ }
  }
  function sanitizeMeta(meta) {
    if (!meta || typeof meta !== 'object') return meta;
    const c = {};
    for (const k in meta) c[k] = /pass(word)?|secret|token|community|authkey|privkey/i.test(k) ? '[REDACTED]' : meta[k];
    return c;
  }

  window.addEventListener('error', (e) => appLog('error', e.message || 'Uncaught error',
    { source: e.filename, line: e.lineno, col: e.colno, stack: e.error && e.error.stack }));
  window.addEventListener('unhandledrejection', (e) => appLog('error', 'Unhandled promise rejection',
    { reason: e.reason && e.reason.message ? e.reason.message : String(e.reason) }));

  const librariesLoaded = () =>
    typeof window.Terminal === 'function' && typeof window.FitAddon === 'object';

  // The terminal library (xterm, about 280 KB) is loaded the first time an
  // SSH or console session starts, not with every page: most visits never
  // open the command line. One load serves every tab; a failed load is
  // forgotten so the next Connect tries again.
  let terminalLoading = null;
  function loadTerminalLibrary() {
    if (librariesLoaded()) return Promise.resolve();
    if (terminalLoading) return terminalLoading;
    const script = (src) => new Promise((resolve, reject) => {
      const tag = document.createElement('script');
      tag.src = src;
      tag.onload = () => resolve();
      tag.onerror = () => reject(new Error('Could not load ' + src));
      document.head.appendChild(tag);
    });
    terminalLoading = script('vendor/xterm/xterm.js')
      .then(() => script('vendor/xterm/xterm-addon-fit.js'))
      .then(() => { if (!librariesLoaded()) throw new Error('The terminal library loaded but did not start.'); })
      .catch((e) => {
        terminalLoading = null;
        appLog('error', 'Terminal library failed to load from vendor/xterm/. SSH cannot start.', { message: e.message });
        throw e;
      });
    return terminalLoading;
  }

  // =================================================================
  // Small helpers
  // =================================================================
  // Sentinel for "show the whole capture" in the section rail.
  const FULL_OUTPUT = '__full__';

  function el(tag, cls, text, title) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined && text !== null) e.textContent = String(text);
    if (title) e.title = title;
    return e;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }

  // One consistent row-action button, used for Edit/Delete/etc. across every
  // table so they look and behave identically. `variant`: '' (neutral),
  // 'danger' (red on hover), or 'primary' (blue). onClick receives the event.
  // ---- action feedback ----
  // A completed action is shown, not announced: the button briefly morphs to a
  // check with a success tint then settles back, and (optionally) the value
  // that changed gets a soft highlight that fades. No "Applied" text.
  // Put an inline spinner in an action button and disable it, remembering the
  // resting label so flashButtonOk can restore it. Used for the "click -> spin
  // while applying AND refreshing -> Done" flow, so the button only says Done
  // once the UI actually reflects the change.
  function buttonSpin(btn, label) {
    if (!btn) return;
    if (btn.dataset && !btn.dataset.restLabel) {
      const t = (btn.textContent || '').trim();
      if (t && !/\u2026$/.test(t)) btn.dataset.restLabel = t;
    }
    btn._okOriginal = (btn.dataset && btn.dataset.restLabel) || btn._okOriginal || (btn.textContent || '').trim();
    clearTimeout(btn._okTimer);
    btn.classList.remove('is-ok');
    clear(btn);
    btn.appendChild(el('span', 'spinner inline'));
    if (label) btn.appendChild(document.createTextNode(label));
    btn.disabled = true;
  }

  function flashButtonOk(btn, holdMs) {
    if (!btn) return;
    const pop = btn.closest('.port-detail');
    if (pop && pop._applied) pop._applied(btn);
    // The original label must be the button's RESTING label, not whatever it
    // shows mid-action ("Applying…"). Prefer an explicit one stored at creation
    // (dataset.restLabel), fall back to a previously captured one, else the
    // current text - and never capture a transient "…" label.
    let original = btn.dataset && btn.dataset.restLabel;
    if (!original) original = btn._okOriginal;
    if (!original) {
      const t = btn.textContent || '';
      original = /\u2026$/.test(t) ? t.replace(/\u2026$/, '').replace(/ing$/, '') : t;
    }
    btn._okOriginal = original;
    clearTimeout(btn._okTimer);
    clear(btn);
    const check = el('span', 'ok-check', '\u2713');
    btn.appendChild(check);
    btn.appendChild(document.createTextNode('Done'));
    btn.classList.add('is-ok');
    btn.disabled = false;
    clearTimeout(btn._okTimer);
    btn._okTimer = setTimeout(() => {
      btn.classList.remove('is-ok');
      btn.textContent = original;
    }, holdMs || 1400);
  }

  // ===========================================================================
  // runButtonAction - the single, reusable flow for any action button.
  // ---------------------------------------------------------------------------
  // Every button that performs a change should go through this so the behavior
  // is identical everywhere: the button shows a spinner the instant it is
  // clicked, keeps spinning through BOTH the write AND the UI refresh, and only
  // resolves once the interface actually reflects the change - never a premature
  // "Done" ahead of the table catching up. The caller declares WHAT happens, not
  // how to sequence it:
  //
  //   runButtonAction(btn, {
  //     run:    () => apiPost('/api/port/admin', {...}),  // the write; returns a promise
  //     settle: () => refreshOnePort(s, ifIndex),         // the UI refresh; returns a promise
  //     ok:     (res) => true,          // optional: did it succeed? (default: res.ok && !res.body.error)
  //     error:  (res) => 'message',     // optional: error text for a toast
  //     failText: (res) => 'sentence',  // optional: the whole error, in place of "<failLabel> failed: <error>"
  //     find:   () => theNewButton,     // optional: locate the button after a reconcile replaced it
  //     spinLabel, doneHoldMs, onDone   // optional extras
  //   })
  //
  // After settle(), if the original button is still in the DOM it flashes Done;
  // if a reconcile replaced it (e.g. a shut flips the label), find() locates the
  // fresh button to flash, or - if there is none - the flipped button already on
  // screen is itself the confirmation. On failure the button is restored and a
  // toast shown. Returns the flow's promise.
  // ===========================================================================
  // While a page's Apply sends its changes one by one (sendStaged): the cards
  // to read again at the end, each once. lastAction is how the newest action
  // went (true or false once it is over), for a caller that was not handed
  // its promise.
  let applyBatch = null;
  let lastAction = null;
  let heldErrors = null;   // errors kept back while one press makes several changes (runInTurn)
  function runButtonAction(btn, spec) {
    const okOf = (spec && spec.ok) || ((res) => res && res.ok && !(res.body && res.body.error));
    const made = runButtonActionNow(btn, spec);
    lastAction = made.then((res) => !!okOf(res), () => false);
    return made;
  }
  function runButtonActionNow(btn, spec) {
    spec = spec || {};
    const restLabel = (btn && btn.dataset && btn.dataset.restLabel) || (btn && (btn.textContent || '').trim()) || '';
    const okOf = spec.ok || ((res) => res && res.ok && !(res.body && res.body.error));
    const errOf = spec.error || ((res) => (res && res.body && res.body.error) || 'the switch rejected it');
    const restore = () => { if (btn) { btn.disabled = false; btn.classList.remove('is-ok'); clear(btn); btn.appendChild(document.createTextNode(restLabel)); } };

    if (btn) buttonSpin(btn, spec.spinLabel);
    // Floor the spinner's visible duration so a near-instant write (a single fast
    // SET resolves in ~15ms) still shows a perceptible "working" moment rather
    // than flashing straight to Done. Only the SUCCESS path waits this out - a
    // failure should surface immediately. Overridable (or 0 to disable) via
    // spec.minSpinMs; default 250ms is enough to register without feeling slow.
    const spinStart = Date.now();
    const minSpinMs = applyBatch ? 0 : (spec.minSpinMs != null ? spec.minSpinMs : 250);
    const waitMinSpin = () => {
      const remaining = minSpinMs - (Date.now() - spinStart);
      return remaining > 0 ? new Promise((r) => setTimeout(r, remaining)) : Promise.resolve();
    };
    let runPromise;
    try { runPromise = Promise.resolve(spec.run ? spec.run() : null); }
    catch (e) { runPromise = Promise.reject(e); }

    return runPromise.then((res) => {
      if (!okOf(res)) {
        toast((spec.failText && spec.failText(res)) || (spec.failLabel || restLabel || 'Action') + ' failed: ' + errOf(res), 'error');
        restore();
        return res;
      }
      if (spec.onApplied) { try { spec.onApplied(res); } catch (e) { /* non-fatal */ } }
      // Wait for the UI to actually reflect the change before confirming, and for
      // the minimum spin floor, so the spinner is always perceptible.
      const settle = spec.settle ? Promise.resolve(spec.settle(res)) : Promise.resolve();
      return Promise.all([settle, waitMinSpin()]).then(() => {
        let target = btn && btn.isConnected ? btn : null;
        if (!target && spec.find) { try { target = spec.find(); } catch (e) { target = null; } }
        if (target) flashButtonOk(target, spec.doneHoldMs);
        // else: a reconcile replaced the button with its new correct label, which
        // is itself the confirmation.
        if (spec.onDone) { try { spec.onDone(res); } catch (e) { /* non-fatal */ } }
        return res;
      });
    }).catch((e) => {
      toast((spec.failLabel || restLabel || 'Action') + ' failed: ' + (e && e.message ? e.message : e), 'error');
      restore();
      throw e;
    });
  }

  // ---- one press that makes several changes ----
  // The first that fails stops the rest, and one error says what was done,
  // what failed and what was not tried: "Deleted 2 of 5. VLAN 12 failed:
  // <the switch's reason>. Not tried: VLAN 13, 14."

  /** Names in a line: a kind the next one shares is said once ("VLAN 13, 14"), and a long list ends in "and 7 more". */
  function nameList(names) {
    const shown = names.length > 6 ? names.slice(0, 5) : names;
    let kind = '';
    const words = shown.map((n) => {
      const m = /^(\S+ )(\d+)$/.exec(n);
      const again = !!m && m[1] === kind;
      kind = m ? m[1] : '';
      return again ? m[2] : n;
    });
    return words.join(', ') + (shown.length < names.length ? ' and ' + (names.length - shown.length) + ' more' : '');
  }
  /**
   * The error for a change of several things that stopped part way. past: what
   * was done to them ("Deleted"); names: all of them, in order; done: how many
   * went through, so names[done] is the one that failed; why: the reason, or
   * the whole message it came in ("Delete failed: ...").
   */
  function partialText(past, names, done, why) {
    const text = String(why || 'the switch gave no reason').trim();
    const at = text.indexOf(' failed: ');
    const name = names[done];
    const failed = at < 0 && text.includes(name) ? text : name + ' failed: ' + (at < 0 ? text : text.slice(at + 9));
    const left = names.slice(done + 1);
    return past + ' ' + done + ' of ' + names.length + '. ' + failed.replace(/[.\s]+$/, '') + '.' + (left.length ? ' Not tried: ' + nameList(left) + '.' : '');
  }
  /**
   * Run the changes of one press one after the other. jobs: [{ name, run(),
   * done() }]; run goes through runButtonAction, done (optional) hears that it
   * went through. opts: past ("Deleted"); silentOk, whether a job that started
   * no runButtonAction counts as done; batch, to read the cards again once,
   * at the end (applyBatch). Resolves to whether all went. The errors of several are held
   * and said as one (partialText), under the button that was pressed; a lone
   * change says its own.
   */
  async function runInTurn(jobs, opts) {
    const many = jobs.length > 1;
    const pressed = lastPressed;
    const others = [];   // said by a change that went through all the same
    let done = 0, why = '';
    if (opts.batch) applyBatch = new Map();
    try {
      for (const j of jobs) {
        lastAction = null;
        const held = heldErrors = many ? [] : null;
        const made = j.run();
        if (made && typeof made.then === 'function') await made.catch(() => null);
        const ok = lastAction ? await lastAction : !!opts.silentOk && !(held && held.length);
        if (!ok) { why = (held && held.pop()) || ''; break; }
        if (held) others.push(...held);
        if (j.done) j.done();
        done += 1;
      }
    } finally {
      heldErrors = null;
      if (opts.batch) {
        const reads = Array.from(applyBatch.values());
        applyBatch = null;
        await Promise.all(reads.map((f) => Promise.resolve(f()).catch(() => null)));
      }
    }
    if (many) {
      // A form's own button is pressed for it on the way: the error goes under the one the person pressed.
      lastPressed = pressed; lastPressedAt = Date.now();
      for (const m of others) toast(m, 'error');
      if (done < jobs.length) {
        if (jobs[done].failed) jobs[done].failed();
        toast(partialText(opts.past, jobs.map((j) => j.name), done, why), 'error');
      }
    }
    return done === jobs.length;
  }

  // Highlight an element (a table cell, a display value) so a change is felt as
  // it lands. Re-triggers cleanly if called again.
  // Briefly highlight a changed value so the user sees the change land. Works
  // on a display cell (dd/span) or a form control (input/select) - the CSS
  // targets both. Pass the control itself; a null/undefined node is ignored.
  function flashValue(node) {
    if (!node) return;
    node.classList.remove('value-changed');
    // Force reflow so the animation restarts even on a repeated change.
    void node.offsetWidth;
    node.classList.add('value-changed');
    setTimeout(() => { node.classList.remove('value-changed'); }, 1700);
  }
  // Highlight several controls at once (convenience for an editor's apply).
  function flashValues(nodes) { for (const n of nodes || []) flashValue(n); }

  // ---- apply/save button lifecycle ----
  // The scaffold every editor shares: an actions row holding a primary (blue)
  // Apply/Save button, and a message element for inline status/errors. Returns
  // { actions, apply, msg } so the caller wires its own handler and placement.
  // opts: { extra: [buttons beside the primary], msgClass: 'port-detail-msg' }.
  function applyActions(label, opts) {
    opts = opts || {};
    const actions = el('div', 'snmp-form-actions');
    // Every form's button reads Apply, as the switch's do; what it applies is its tooltip.
    const apply = el('button', 'btn btn-small apply-btn', opts.plain ? label : 'Apply'); apply.type = 'button';
    if (label && label !== 'Apply' && !opts.plain) apply.title = label;
    const msg = el('div', opts.msgClass || 'port-detail-msg');
    actions.appendChild(apply);
    for (const b of opts.extra || []) if (b) actions.appendChild(b);
    // In a popout, Close stands beside it (closeBeside, 06-panels.js).
    return { actions, apply, msg };
  }

  // ---- shared building blocks (used by every module) ----
  // A labelled form field: <div class="FIELDCLASS"><label>..</label><control></div>.
  // The default class suits the form grids; pass another for a different layout.
  /**
   * Does this switch's SNMP session encrypt what it sends (SNMPv3 with a
   * privacy method)? The browser's target names the methods
   * (authProtocol/privProtocol); an older saved one may carry only `level`.
   * The same rule as the server's v3SecurityOf (snmp-core.js).
   */
  function sessionHasPrivacy(s) {
    const t = (s && s.target) || {};
    if (String(t.version) !== '3' || !t.v3) return false;
    const priv = t.v3.privProtocol;
    return priv !== undefined ? !!priv && priv !== 'none' : String(t.v3.level) === 'authPriv';
  }

  // The warning shown where a secret is typed (a password, a community, a
  // shared key) when the session would carry it as plain text; null otherwise.
  function cleartextWarning(s, what) {
    if (sessionHasPrivacy(s)) return null;
    return el('div', 'sw-warn', 'This connection is not SNMPv3 with privacy, so ' + (what || 'the password') + ' would cross the network as plain text.');
  }

  // The label is tied to its control (for/id), so a click on the label goes
  // to the control and a screen reader says the label as the control's name.
  let fieldSeq = 0;
  function tieLabel(lab, control) {
    const ctl = !control ? null : (control.matches && control.matches('input, select, textarea') ? control
      : (control.querySelectorAll && control.querySelectorAll('input, select, textarea').length === 1 ? control.querySelector('input, select, textarea') : null));
    if (!lab || !ctl || lab.htmlFor || ctl.getAttribute('aria-label')) return;
    if (!ctl.id) { fieldSeq += 1; ctl.id = 'fld-' + fieldSeq; }
    lab.htmlFor = ctl.id;
  }
  function field(labelText, control, cls) {
    const f = el('div', cls || 'snmp-field');
    const lab = el('label', '', labelText);
    tieLabel(lab, control);
    f.appendChild(lab);
    f.appendChild(control && control._words ? wordsControl(control, labelText) : control);
    return f;
  }
  // A pair that only says on or off, whatever words the caller has for it.
  const ON_WORD = /^(on|yes|enabled?)$/i;
  const OFF_WORD = /^(off|no|disabled?)$/i;
  /**
   * A field of fixed words (wordsInput) as the switch's page draws it: one
   * check box "Enable" for on and off, radio buttons for anything else. The
   * select stays in the form, hidden, and holds the value, so a form reads,
   * sets, disables and listens to it as to any other select.
   */
  function wordsControl(sel, label) {
    const node = el('span', 'seg-pick words-pick');
    const name = 'words-' + (++fieldSeq);
    const native = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value');
    let marks = [];
    const paint = () => { for (const m of marks) { m.box.checked = m.on(); m.box.disabled = sel.disabled || m.opt.disabled; if (m.text) m.text.textContent = m.opt.textContent; } };
    const choose = (v) => { native.set.call(sel, v); paint(); sel.dispatchEvent(new Event('change', { bubbles: true })); };
    const build = () => {
      for (const m of marks) m.lab.remove();
      const opts = Array.from(sel.options);
      const on = !sel._radios && opts.length === 2 && opts.find((o) => ON_WORD.test(o.textContent.trim()));
      const off = on && opts.find((o) => OFF_WORD.test(o.textContent.trim()));
      const mark = (type, opt, isOn, text) => {
        const lab = el('label', 'seg-opt');
        const box = el('input'); box.type = type; box.dataset.words = '1';
        if (type === 'radio') box.name = name;
        const t = el('span', null, text || opt.textContent);
        lab.appendChild(box); lab.appendChild(t);
        node.appendChild(lab);
        return { box, lab, opt, on: isOn, text: text ? null : t };
      };
      if (on && off) {
        const m = mark('checkbox', on, () => sel.value === on.value, 'Enable');
        m.box.setAttribute('aria-label', label);
        m.box.addEventListener('change', (e) => { e.stopPropagation(); choose(m.box.checked ? on.value : off.value); });
        marks = [m];
      } else {
        node.setAttribute('role', 'radiogroup'); node.setAttribute('aria-label', label);
        marks = opts.map((o) => {
          const m = mark('radio', o, () => sel.value === o.value);
          m.box.addEventListener('change', (e) => { e.stopPropagation(); if (m.box.checked) choose(o.value); });
          return m;
        });
      }
      paint();
    };
    Object.defineProperty(sel, 'value', { configurable: true, get() { return native.get.call(sel); }, set(v) { native.set.call(sel, v); paint(); } });
    sel.addEventListener('change', paint);
    sel.classList.add('words-sel');
    sel.tabIndex = -1;
    sel.setAttribute('aria-hidden', 'true');
    node.appendChild(sel);
    build();
    new MutationObserver((list) => { if (list.some((m) => m.type === 'childList' && m.target === sel)) build(); else paint(); })
      .observe(sel, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['disabled'] });
    return node;
  }
  /** A select whose options are a few fixed words: field() draws it as the switch's page does, with radio buttons or a check box. */
  function wordsInput(options, value) { const sel = selectInput(options, value); sel._words = true; return sel; }
  // Pick several of a list: a group of tick boxes, one per option, so a tap
  // adds or removes one without touching the rest (a multi-select list needs
  // Ctrl held, and a slip of the finger drops every other choice).
  // options: [{ label, value }]; selected: the values ticked to start with.
  // Returns { node, values() } - values() is the ticked values, in order.
  function checkPick(options, selected, groupLabel) {
    const node = el('div', 'ch-members');
    node.setAttribute('role', 'group');
    if (groupLabel) node.setAttribute('aria-label', groupLabel);
    const on = new Set((selected || []).map(String));
    const boxes = [];
    for (const o of options) {
      const lab = el('label', 'ch-member');
      const cb = el('input'); cb.type = 'checkbox'; cb.value = String(o.value); cb.checked = on.has(String(o.value));
      lab.appendChild(cb); lab.appendChild(el('span', '', o.label));
      node.appendChild(lab); boxes.push(cb);
    }
    return { node, values: () => boxes.filter((b) => b.checked).map((b) => b.value) };
  }
  // Two lists side by side with arrows between them, as the switch's page
  // moves what is on offer to what is chosen, in order. all: every value on
  // offer; chosen: the ones chosen, in order; labelOf(value) names one.
  // opts.add(chosen, value) is the chosen list with value put in (at the end
  // when left out); opts.onChange(chosen) runs after each move. Returns the
  // node. A double-click moves a choice too.
  function movePick(offTitle, onTitle, all, chosen, labelOf, opts) {
    opts = opts || {};
    let on = chosen.slice();
    const node = el('div', 'move-pick');
    const list = (title) => {
      const sel = el('select'); sel.multiple = true; sel.size = Math.max(4, all.length);
      node.appendChild(field(title, sel, 'move-col'));
      return sel;
    };
    const off = list(offTitle);
    const mid = el('div', 'move-btns');
    node.appendChild(mid);
    const sel = list(onTitle);
    const arrow = (sign, title, run) => {
      const b = el('button', 'btn head-btn', sign); b.type = 'button'; b.title = title;
      b.setAttribute('aria-label', title);
      b.addEventListener('click', run);
      mid.appendChild(b);
      return b;
    };
    const picked = (x) => Array.from(x.selectedOptions).map((o) => o.value);
    const fill = (x, values, keep) => {
      clear(x);
      for (const v of values) { const o = el('option', '', labelOf(v)); o.value = v; o.selected = keep.includes(v); x.appendChild(o); }
    };
    const draw = (keep) => {
      fill(off, all.concat(chosen.filter((v) => !all.includes(v))).filter((v) => !on.includes(v)), keep);
      fill(sel, on, keep);
      gate();
    };
    const move = (values, next) => { if (!values.length) return; on = next; draw(values); if (opts.onChange) opts.onChange(on.slice()); };
    const put = () => { const v = picked(off); move(v, v.reduce(opts.add || ((have, x) => have.concat(x)), on)); };
    const take = () => { const v = picked(sel); move(v, on.filter((x) => !v.includes(x))); };
    const add = arrow('\u203a', 'Move to ' + onTitle, put);
    const back = arrow('\u2039', 'Move to ' + offTitle, take);
    const gate = () => { add.disabled = !off.selectedOptions.length; back.disabled = !sel.selectedOptions.length; };
    off.addEventListener('change', gate); sel.addEventListener('change', gate);
    off.addEventListener('dblclick', put); sel.addEventListener('dblclick', take);
    draw([]);
    return node;
  }
  // Pick one of a few fixed choices, as the switch's own page offers them
  // with radio buttons ("Use Default" or "User Defined"): one per line, in
  // the switch's order. options: [{ label, value, extra }], where extra is a
  // control that belongs to that choice (a box, a date) and is on only
  // while it is picked. Returns { node, value(), onChange(fn) }.
  let radioSeq = 0;
  function radioPick(options, value, groupLabel) {
    radioSeq += 1;
    const name = 'rp-' + radioSeq;
    const node = el('div', 'radio-list');
    node.setAttribute('role', 'radiogroup');
    if (groupLabel) node.setAttribute('aria-label', groupLabel);
    const items = [];
    const subs = [];
    const sync = () => { for (const it of items) for (const c of it.extras) c.disabled = !it.r.checked; for (const f of subs) f(); };
    for (const o of options) {
      const lab = el('label', 'radio-item');
      const r = el('input'); r.type = 'radio'; r.name = name; r.value = String(o.value); r.checked = String(o.value) === String(value);
      r.addEventListener('change', sync);
      lab.appendChild(r); lab.appendChild(el('span', '', o.label));
      const extras = [];
      for (const x of [].concat(o.extra || [])) {
        lab.appendChild(x);
        for (const c of (x.matches && x.matches('input, select') ? [x] : Array.from(x.querySelectorAll('input, select')))) extras.push(c);
      }
      node.appendChild(lab);
      items.push({ r, extras });
    }
    sync();
    return { node, value: () => { const it = items.find((x) => x.r.checked); return it ? it.r.value : null; },
      set: (v) => { for (const it of items) it.r.checked = it.r.value === String(v); sync(); },
      onChange: (fn) => { subs.push(fn); fn(); } };
  }
  // A text input, optionally pre-filled, with a placeholder.
  function textInput(value, placeholder) {
    const i = el('input'); i.type = 'text'; if (value != null) i.value = value; if (placeholder) i.placeholder = placeholder;
    return i;
  }
  // A <select> from [{ label, value }], with `value` selected.
  function selectInput(options, value) {
    const sel = el('select');
    for (const o of options) {
      const opt = el('option', '', o.label); opt.value = o.value;
      if (o.value === value) opt.selected = true;
      sel.appendChild(opt);
    }
    return sel;
  }

  // One place that knows how to POST JSON to the local API and parse the reply.
  // Returns { ok, body } (never throws on HTTP status); throws only on a network
  // failure. Every module should go through this instead of hand-rolling fetch.
  async function apiPost(path, payload) {
    const r = await fetch(path, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload || {})
    });
    let body = null;
    try { body = await r.json(); } catch (e) { body = null; }
    return { ok: r.ok, status: r.status, body };
  }

  // The single SNMP write path. Accepts one varbind ({oid,type,value|valueHex})
  // or an array of them, sends them in ONE atomic SET PDU, and THROWS on any
  // failure (so callers can try/catch uniformly). Returns the parsed body on
  // success. Every write in the app should use this rather than its own fetch.
  async function snmpSet(s, varbinds) {
    const vbs = Array.isArray(varbinds) ? varbinds : [varbinds];
    const { ok, status, body } = await apiPost('/api/snmp/set', { target: s.target, varbinds: vbs });
    if (!ok || (body && body.error)) throw new Error((body && body.error) || ('HTTP ' + status));
    return body;
  }
  // Non-throwing variant for callers that want to branch on the result instead
  // of catching - returns { ok, body } like the raw fetch used to.
  async function snmpSetResult(s, varbinds) {
    const vbs = Array.isArray(varbinds) ? varbinds : [varbinds];
    return apiPost('/api/snmp/set', { target: s.target, varbinds: vbs });
  }

  // Delete a conceptual-row by its RowStatus column OID (already including the
  // row index). Some Cisco tables reject a direct destroy(6) with CommitFailed
  // when the row is active - they require it be moved to notInService(2) first.
  // This tries the direct destroy, and on failure falls back to
  // notInService -> destroy, so one helper handles both kinds of table. Returns
  // the { ok, body } of the set that settled it.
  async function rowStatusDelete(s, statusOid) {
    const DESTROY = 6, NOT_IN_SERVICE = 2;
    const first = await snmpSetResult(s, { oid: statusOid, type: 'Integer', value: DESTROY });
    if (first && first.ok && !(first.body && first.body.error)) return first;
    // Fallback: suspend the row, then destroy it.
    const suspend = await snmpSetResult(s, { oid: statusOid, type: 'Integer', value: NOT_IN_SERVICE });
    if (!suspend || !suspend.ok || (suspend.body && suspend.body.error)) return first; // report the original failure
    return snmpSetResult(s, { oid: statusOid, type: 'Integer', value: DESTROY });
  }

  // Interpret a snmpSetResult into the common { ok, error } shape many callers
  // return, checking both the top-level error and any per-varbind error.
  function interpretSet(res) {
    const { ok, status, body } = res;
    if (!ok || (body && body.error)) return { ok: false, error: (body && body.error) || ('HTTP ' + status) };
    const bad = (body && (body.results || []).find((v) => v.error)) || null;
    return bad ? { ok: false, error: bad.error } : { ok: true };
  }

  // The single SNMP read path for ad-hoc GETs. Returns the array of result
  // varbinds (possibly empty); throws on network/HTTP/agent error.
  async function snmpGet(s, oids) {
    const { ok, status, body } = await apiPost('/api/snmp/get', { target: s.target, oids: Array.isArray(oids) ? oids : [oids] });
    if (!ok || (body && body.error)) throw new Error((body && body.error) || ('HTTP ' + status));
    return (body && body.results) || [];
  }

  // ---- an error in plain words ----
  // The switch refuses a write with an SNMP error status and the OID it
  // refused ("WrongValue: 1.3.6.1.4.1.9.6.1.101.87.2.1.3.449"); a read can
  // time out; the browser can lose the app's own server. None of that means
  // anything to the person reading it, so every error the page shows goes
  // through plainError: each status becomes a sentence, the OID goes, and the
  // switch's own reason (" The switch says: “...”") stays. The words as the
  // switch gave them go to the app log, so nothing is lost for a diagnosis.
  const SNMP_STATUS_WORDS = {
    WrongValue: 'the switch does not take that value',
    BadValue: 'the switch does not take that value',
    WrongType: 'the switch does not take that kind of value',
    WrongLength: 'that value is too long or too short for the switch',
    WrongEncoding: 'the switch does not take that value',
    InconsistentValue: 'the switch refused it because it clashes with another setting',
    InconsistentName: 'the switch cannot add that entry',
    NoCreation: 'the switch cannot add that entry',
    NotWritable: 'the switch does not let that setting be changed',
    ReadOnly: 'the switch does not let that setting be changed',
    NoAccess: 'this SNMP credential may not change that; connect with a read-write one',
    AuthorizationError: 'this SNMP credential may not change that; connect with a read-write one',
    ResourceUnavailable: 'the switch is busy or has no room for it; try again in a moment',
    CommitFailed: 'the switch could not apply it',
    UndoFailed: 'the switch could not apply it, and could not put the old setting back',
    GeneralError: 'the switch could not apply it',
    TooBig: 'the answer was too large for one message',
    NoSuchName: 'the switch does not have that setting',
    NoSuchObject: 'the switch does not have that setting',
    NoSuchInstance: 'the switch does not have that entry',
    EndOfMibView: 'the switch does not have that setting'
  };
  const SNMP_STATUS_RE = new RegExp('\\b(' + Object.keys(SNMP_STATUS_WORDS).join('|') + ')(?::\\s*\\.?\\d+(?:\\.\\d+)+)?', 'g');
  function plainError(text) {
    const raw = text == null ? '' : String(text && text.message ? text.message : text);
    let out = raw
      .replace(SNMP_STATUS_RE, (m, name) => SNMP_STATUS_WORDS[name])
      .replace(/\bRequest timed out\b\.?/gi, 'the switch did not answer in time.')
      .replace(/error reading from socket:[^)]*?connection refused/gi, 'nothing at that address takes SNMP')
      .replace(/\bunknown username\b/gi, 'the switch has no SNMPv3 user by that name')
      .replace(/\bwrong digest\b/gi, 'the SNMPv3 authentication password or method is wrong')
      .replace(/\bdecryption error\b/gi, 'the SNMPv3 privacy password or method is wrong')
      .replace(/\b(Failed to fetch|NetworkError when attempting to fetch resource\.?|Load failed)\b/g, 'the app’s server did not answer. Is the app still running?')
      .replace(/\bHTTP 5\d\d\b/g, 'the app’s server could not do it')
      .replace(/\bHTTP 4\d\d\b/g, 'the app refused the request');
    // Words that were inside brackets lose them when they become a sentence:
    // "(the switch does not take that value)" reads as an aside.
    out = out.replace(/\(\s*(the switch [^()]*|this SNMP credential [^()]*|that value [^()]*)\)/g, '— $1')
      .replace(/([a-z])( The switch says:)/g, '$1.$2')
      .replace(/\.\s*\./g, '.').replace(/\s{2,}/g, ' ').trim();
    // A message that is only the plain words starts as a sentence.
    if (out && out !== raw) out = out.charAt(0).toUpperCase() + out.slice(1);
    if (out !== raw && typeof appLog === 'function') appLog('warn', 'Error as the switch gave it', { said: raw.slice(0, 400) });
    return out;
  }
  // An error line under a form: the shared red line, in plain words.
  function errLine(text) {
    const line = el('div', 'sw-err', plainError(text));
    for (const go of pageLinksFor(text)) { line.appendChild(document.createTextNode(' ')); line.appendChild(go); }
    return line;
  }

  // The pages an error sends the reader to ("Add a VLAN on the VLAN Settings
  // page first"): each page whose name follows "on" or "on the", longest
  // name first, so the notice can carry a link that opens it.
  function pagesNamedIn(text) {
    if (typeof PAGES === 'undefined' || !text) return [];
    const t = String(text), found = [];
    const keys = Object.keys(PAGES).filter((k) => !PAGES[k].own && PAGES[k].title && /\s/.test(PAGES[k].title))
      .sort((a, b) => PAGES[b].title.length - PAGES[a].title.length);
    let rest = t;
    for (const k of keys) {
      const title = PAGES[k].title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      const re = new RegExp('\\b[Oo]n (the )?' + title + '(?![\\w-])');
      if (re.test(rest)) { found.push(k); rest = rest.replace(re, ''); }
    }
    return found.slice(0, 2);
  }
  // "Open <page>" buttons for the pages an error names, on the open switch.
  function pageLinksFor(text) {
    let s = null;
    try { s = activeId ? switches.get(activeId) : null; } catch (e) { s = null; } // before the tabs exist
    if (!s || typeof showPage !== 'function') return [];
    return pagesNamedIn(text).map((k) => {
      const go = el('button', 'link-btn err-go', 'Open ' + pageName(k)); go.type = 'button';
      go.addEventListener('click', (e) => { e.stopPropagation(); showPage(s, k); });
      return go;
    });
  }

  // The button the user last pressed, so an error can be said beside it.
  let lastPressed = null, lastPressedAt = 0;
  if (typeof document !== 'undefined' && document.addEventListener) {
    document.addEventListener('click', (e) => {
      const b = e.target && e.target.closest ? e.target.closest('button, [role="button"]') : null;
      if (!b) return;
      // The next press starts over: the last press's error line goes away.
      for (const old of document.querySelectorAll('.sw-err.said-here')) old.remove();
      lastPressed = b; lastPressedAt = Date.now();
    }, true);
  }

  // The error line a form wrote by itself, right after its buttons or in the
  // message box that follows them.
  function ownErrLine(host) {
    const next = host && host.nextElementSibling;
    const own = next && next.classList && (next.classList.contains('sw-err') ? next : next.querySelector && next.querySelector('.sw-err'));
    return own && !own.classList.contains('said-here') && own.textContent ? own : null;
  }

  // Say an error in place: a line under the row of buttons the user just
  // pressed, announced to a screen reader, staying until the next press.
  // Returns false when there is no such button on screen (the dialog closed,
  // the row was redrawn), so the caller falls back to the floating notice.
  function sayErrorHere(message) {
    const b = lastPressed;
    if (!b || !b.isConnected || Date.now() - lastPressedAt > 60000) return false;
    const host = b.closest('.tbl-acts, .snmp-form-actions, .maint-row, .tbl-add, .set-ctl') || b;
    if (!host.parentNode) return false;
    // The caller already wrote its own error line here: don't say it twice.
    if (ownErrLine(host)) return true;
    const line = el('div', 'sw-err said-here', plainError(message));
    for (const go of pageLinksFor(message)) { line.appendChild(document.createTextNode(' ')); line.appendChild(go); }
    line.setAttribute('role', 'alert');
    host.parentNode.insertBefore(line, host.nextSibling);
    return true;
  }

  // A notice about an action. An error is said in place, under the button
  // that was pressed (sayErrorHere), so it stays readable until the next
  // press; it floats at the bottom-right only when that button is gone.
  // A success ('ok') always floats, briefly. kind: 'error' | 'ok'. The
  // floating notice is announced to a screen reader and dismisses on a click.
  function toast(message, kind) {
    if (kind !== 'ok' && heldErrors) { heldErrors.push(String(message)); return; }
    if (kind !== 'ok') message = plainError(message);
    if (kind !== 'ok' && sayErrorHere(message)) return;
    let host = document.querySelector('.toast-host');
    if (!host) { host = el('div', 'toast-host'); document.body.appendChild(host); }
    const t = el('div', 'toast toast-' + (kind === 'ok' ? 'ok' : 'error'));
    t.setAttribute('role', kind === 'ok' ? 'status' : 'alert');
    t.appendChild(el('span', 'toast-icon', kind === 'ok' ? '\u2713' : '\u26A0'));
    const words = el('span', 'toast-msg', message);
    if (kind !== 'ok') for (const go of pageLinksFor(message)) { words.appendChild(document.createTextNode(' ')); words.appendChild(go); }
    t.appendChild(words);
    host.appendChild(t);
    void t.offsetWidth; t.classList.add('toast-in');
    const dismiss = () => { t.classList.remove('toast-in'); setTimeout(() => t.remove(), 250); };
    t.addEventListener('click', dismiss);
    // A short "Saved." goes quickly; a notice that also says what to do next
    // stays long enough to read it (about 60 ms a character, at most 9 s).
    const len = String(message || '').length;
    setTimeout(dismiss, kind === 'ok' ? Math.min(9000, Math.max(2600, len * 60)) : 9000);
  }

  // Two-tap confirmation, modern and inline: the first click arms the button
  // (it reads "Confirm", with a warning tint); a second click within a few
  // seconds runs the action; otherwise it disarms and returns to its label.
  // Wrap a click handler with this to require confirmation. `danger` tints red.
  // opts.when (optional) decides per click whether this click needs the
  // confirm at all: when it returns false the action runs on the first tap
  // (an editor whose Apply only sometimes does something drastic).
  // opts.explain (optional, string or function returning one or '') is the
  // consequence, said in words beside the armed button and announced to a
  // screen reader: a title tooltip is never seen on touch or keyboard, so a
  // risk that matters (shutting the port this PC reaches the switch through)
  // must be visible text. An explained confirm stays armed longer, so there is
  // time to read it. A control that changes what the second tap would do calls
  // btn._disarm(), so the button never does something else than was asked.
  function withConfirm(btn, run, opts) {
    opts = opts || {};
    // A form's own button is always Apply (applyActions).
    const label = btn.classList.contains('apply-btn') ? btn.textContent : (opts.label || btn.textContent);
    const explainOf = () => (typeof opts.explain === 'function' ? opts.explain() : opts.explain) || '';
    btn._confirm = opts;
    btn._armed = false;
    const disarm = () => {
      btn._armed = false;
      clearTimeout(btn._armTimer);
      btn.classList.remove('is-arming', 'is-arming-danger');
      btn.textContent = label;
      if (btn._explainEl) { btn._explainEl.remove(); btn._explainEl = null; }
    };
    btn._disarm = () => { if (btn._armed) disarm(); };
    btn.addEventListener('click', (e) => {
      e.stopPropagation();
      if (!btn._armed && opts.when && !opts.when()) { run(e); return; }
      if (!btn._armed) {
        btn._armed = true;
        btn.classList.add(opts.danger ? 'is-arming-danger' : 'is-arming');
        btn.textContent = 'Confirm';
        const why = explainOf();
        if (why && btn.parentNode) {
          btn._explainEl = el('div', 'confirm-explain' + (opts.danger ? ' danger' : ''), why);
          btn._explainEl.setAttribute('role', 'alert');
          // After the group of buttons, so the row of actions does not reflow.
          const host = btn.closest('.tbl-acts') || btn;
          host.parentNode.insertBefore(btn._explainEl, host.nextSibling);
        }
        clearTimeout(btn._armTimer);
        btn._armTimer = setTimeout(disarm, why ? 9000 : 3500);
        return;
      }
      disarm();
      run(e);
    });
    return btn;
  }

  function actBtn(label, onClick, variant, title) {
    const b = el('button', 'tbl-act-btn' + (variant ? ' ' + variant : ''), label);
    b.type = 'button';
    if (title) b.title = title;
    b.addEventListener('click', (e) => { e.stopPropagation(); onClick(e); });
    return b;
  }
  // A table action button that requires a second tap to confirm (for deletes
  // and other destructive actions). First tap -> "Confirm"; second runs it.
  // confirm (optional) is passed on to withConfirm: { explain }.
  function actBtnConfirm(label, onClick, variant, title, confirm) {
    const b = el('button', 'tbl-act-btn' + (variant ? ' ' + variant : ''), label);
    b.type = 'button';
    if (title) b.title = title;
    // The table's own buttons (05-table-tools.js) run it for the rows chosen.
    b.dataset.act = label;
    b._sure = Object.assign({ label, danger: variant === 'danger', run: onClick }, confirm || {});
    withConfirm(b, (e) => onClick(e), b._sure);
    return b;
  }
  // A table action for every row ticked (Unlock), done at the first tap: the
  // table's button runs it for each row in turn. run returns what
  // runButtonAction does, as a Delete's does.
  function actBtnEach(label, run, title) {
    const b = actBtn(label, run, null, title);
    b.dataset.act = label;
    b._sure = { label, run, oneTap: true };
    return b;
  }
  // A right-aligned group of row-action buttons, as a DOM node for a table cell.
  function actGroup(buttons) {
    const g = el('span', 'tbl-acts');
    for (const b of buttons) if (b) g.appendChild(b);
    return g;
  }

  function stripAnsi(str) {
    if (!str) return str;
    let out = str;
    out = out.replace(/\x1b\[[0-?]*[ -\/]*[@-~]/g, '');
    out = out.replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, '');
    out = out.replace(/\x1b./g, '').replace(/\x1b/g, '').replace(/\x07/g, '');
    let r = '';
    for (const ch of out) { if (ch === '\b') r = r.slice(0, -1); else r += ch; }
    return r;
  }

  function fmtBytes(n) {
    const v = Number(n);
    if (!Number.isFinite(v)) return String(n);
    if (v >= 1048576) return (v / 1048576).toFixed(1) + ' MB';
    if (v >= 1024) return (v / 1024).toFixed(0) + ' KB';
    return v + ' B';
  }
  /** A size the switch gives in KB (its flash and its USB drive). */
  const fmtKB = (n) => fmtBytes(Number(n) * 1024);
  function download(name, text) {
    const blob = new Blob([text], { type: 'text/plain' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url; a.download = name;
    document.body.appendChild(a); a.click(); document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }
  const stamp = () => new Date().toISOString().replace(/[:.]/g, '-');
  const safeHost = (h) => String(h || 'switch').replace(/[^a-zA-Z0-9.\-]/g, '_');

  // Build a CISCOSB VlanListN 128-byte bitmap for one 1024-VLAN block.
  // Encoding (confirmed against live switch data): byte 0 holds VLANs 1-8,
  // MSB = lowest VLAN. blockBase is 1, 1025, 2049 or 3073.
  function buildVlanListBlock(vlans, blockBase) {
    const buf = new Uint8Array(128);
    for (const v of vlans) {
      if (v < blockBase || v > blockBase + 1023) continue;
      const bit = v - blockBase;              // 0-based within the block
      buf[Math.floor(bit / 8)] |= (0x80 >> (bit % 8));
    }
    let hex = '';
    for (const b of buf) hex += b.toString(16).padStart(2, '0');
    return hex;
  }
  const vlanListBlocks = (vlans) => ([
    ['vlanTrunkModeList1to1024', buildVlanListBlock(vlans, 1)],
    ['vlanTrunkModeList1025to2048', buildVlanListBlock(vlans, 1025)],
    ['vlanTrunkModeList2049to3072', buildVlanListBlock(vlans, 2049)],
    ['vlanTrunkModeList3073to4094', buildVlanListBlock(vlans, 3073)]
  ]);

  // ---- config history (read-only: nothing here talks to the switch) ----

  async function getJson(url) {
    const r = await fetch(url);
    const body = await r.json().catch(() => ({}));
    if (!r.ok || body.error) throw new Error(body.error || ('HTTP ' + r.status));
    return body;
  }
  // A dotted-IPv4 string -> hex OctetString of its 4 bytes (for InetAddress).
  function ipv4ToHex(ip) {
    const m = String(ip).trim().match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/);
    if (!m) return null;
    const o = m.slice(1).map(Number);
    if (o.some((n) => n < 0 || n > 255)) return null;
    return o.map((n) => n.toString(16).padStart(2, '0')).join('');
  }
  // Raw InetAddress bytes (from a GET) -> dotted IPv4, or '' if not 4 bytes.
  function hexToIpv4(cell) {
    if (!cell) return '';
    // The value may arrive as a display string of bytes or a hex string.
    const disp = cell.display !== undefined ? cell.display : cell.value;
    const s = String(disp || '');
    // "0A 00 00 01" or "10.0.0.1" or hex "0a000001"
    if (/^\d{1,3}(\.\d{1,3}){3}$/.test(s)) return s;
    const hex = s.replace(/0x|\s|:/gi, '');
    if (/^[0-9a-f]{8}$/i.test(hex)) {
      return [0, 2, 4, 6].map((i) => parseInt(hex.substr(i, 2), 16)).join('.');
    }
    return s;
  }

  // Length-prefixed IPv4 address portion of an InetAddress OID index ("4.o.o.o.o"),
  // matching the server-side aaa.js encoder. InetAddressType ipv4 = 1.
  const INET_IPV4 = 1;
  function ipv4IndexV4(ip) {
    const m = String(ip || '').trim().match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/);
    if (!m) return null;
    const o = m.slice(1).map(Number);
    if (o.some((n) => n < 0 || n > 255)) return null;
    return '4.' + o.join('.');
  }
  // Full nameserver row index: AddrType . <len.bytes> . SubTree(root) . Class(IN).
  function nameserverIndex(ip) {
    const a = ipv4IndexV4(ip);
    return a ? (INET_IPV4 + '.' + a + '.0.1') : null;
  }
  // Inverse: pull the IPv4 address out of a nameserver row index. The index is
  // AddrType . <len> . <len address bytes> . <rest>; for ipv4(1) the four octets
  // follow the length byte. Returns '' if it does not parse as an IPv4 inet index.
  function inetIndexToIp(idx) {
    const p = String(idx || '').split('.').map((n) => parseInt(n, 10));
    if (p.length < 6 || p[0] !== INET_IPV4 || p[1] !== 4) return '';
    const octets = p.slice(2, 6);
    if (octets.some((o) => !Number.isFinite(o) || o < 0 || o > 255)) return '';
    return octets.join('.');
  }

  // Decode a DNS-client-v2 servers-table row index (93.15), whose INDEX is
  // Source . IfIndex . Preference . AddrType . InetAddr(len-prefixed) . SubTree
  // (DnsNameAsIndex) . Class. Verified against switch rows like
  // 1.1.0.1.4.192.168.1.69.0.1 (source static, if 1, pref 0, ipv4,
  // 192.168.1.69, root subtree, class IN). Returns { addr, source, pref } for
  // display, or null if it does not parse as an IPv4 server row.
  function dnsV2ServerIndex(idx) {
    const p = String(idx || '').split('.').map((n) => parseInt(n, 10));
    if (p.length < 10) return null;
    const source = p[0], ifIndex = p[1], pref = p[2], addrType = p[3], addrLen = p[4];
    // An IPv6 server (type 2, 16 bytes), as a compressed address.
    if (addrType === 2 && addrLen === 16 && p.length >= 21) {
      const bytes = p.slice(5, 21);
      if (bytes.some((o) => !Number.isFinite(o) || o < 0 || o > 255)) return null;
      return { addr: hexToIpv6(bytes.map((b) => (b < 16 ? '0' : '') + b.toString(16)).join('')), source, pref, ifIndex, v6: true };
    }
    if (addrType !== 1 || addrLen !== 4) return null;
    const octets = p.slice(5, 9);
    if (octets.some((o) => !Number.isFinite(o) || o < 0 || o > 255)) return null;
    return { addr: octets.join('.'), source: source, pref: pref, ifIndex };
  }

  // Encode a dotted IPv4 as the dot-separated OID index fragment it becomes in a
  // table keyed by an IpAddress (each octet is one sub-identifier).
  function ipToOidIndex(ip) { return String(ip || '').split('.').map((o) => parseInt(o, 10)).join('.'); }
  // Encode a string as a length-prefixed OID index fragment (DnsNameAsIndex etc).
  // DnsNameAsIndex (the real Cisco DNS table index, decoded from switch-created
  // rows): <total-length> . <DNS wire-format name>. DNS wire format is, per label,
  // <label-length><label-bytes>, terminated by a 0 byte. So "example" becomes
  // 9.7.101.120.97.109.112.108.101.0  (9 = length of "7example\0"), and
  // "internal.example.com" becomes 20.8.i..7.example.3.com.0. An earlier flat-ASCII
  // encoding (dots as literal bytes) was rejected by the switch with
  // NotWritable/NoCreation; these encode/decode the real DnsNameAsIndex format.
  function dnsNameIndex(name) {
    const labels = String(name || '').split('.').filter((l) => l.length);
    const wire = [];
    for (const lab of labels) { wire.push(lab.length); for (const ch of lab) wire.push(ch.charCodeAt(0)); }
    wire.push(0);                       // root terminator
    return [wire.length].concat(wire).join('.');   // total-length prefix + wire bytes
  }
  // Inverse: the leading DnsNameAsIndex portion of an OID index back to a name.
  // Returns { name, rest } where rest is the array of index sub-ids after the name
  // (e.g. the host table's Owner.Index), or null if it does not parse.
  function dnsNameIndexParse(idx) {
    const parts = String(idx || '').split('.').map((n) => parseInt(n, 10));
    if (parts.length < 2 || !Number.isFinite(parts[0])) return null;
    const total = parts[0];
    const wire = parts.slice(1, 1 + total);
    if (wire.length < total) return null;
    const labels = []; let i = 0;
    while (i < wire.length) {
      const l = wire[i];
      if (l === 0) break;
      if (!Number.isFinite(l) || i + 1 + l > wire.length) return null;
      labels.push(wire.slice(i + 1, i + 1 + l).map((c) => String.fromCharCode(c)).join(''));
      i += 1 + l;
    }
    return { name: labels.join('.'), rest: parts.slice(1 + total) };
  }
  function dnsNameIndexToStr(idx) { const r = dnsNameIndexParse(idx); return r ? r.name : String(idx || ''); }

  // A titled section inside an editor form.
  function formSection(title) {
    const sec = el('div', 'acl-fsec');
    sec.appendChild(el('div', 'acl-fsec-title', title));
    const body = el('div', 'acl-fsec-body');
    sec.appendChild(body);
    return { sec, body };
  }

  // Values are words, not SNMP codes (MODULE-STANDARD A3): the server writes
  // an enum as "up (1)"; on screen it reads "up". Anything else is unchanged.
  // enumCode gives the number back, for a tooltip.
  function enumWord(v) {
    if (typeof v !== 'string') return v;
    const m = /^([A-Za-z][\w-]*) \((-?\d+)\)$/.exec(v.trim());
    return m ? m[1] : v;
  }
  // Times and dates, the same everywhere: 24-hour, and the day written out so
  // no one has to know which order the numbers come in ("1 Dec 2026, 16:30").
  // The Date argument may be a Date, a time in ms or an ISO string.
  // One formatter per form: making one is what costs, and the Events list writes hundreds of times.
  const DATE_FORMS = new Map();
  function dateForm(opts) {
    const k = JSON.stringify(opts);
    if (!DATE_FORMS.has(k)) DATE_FORMS.set(k, new Intl.DateTimeFormat([], opts));
    return DATE_FORMS.get(k);
  }
  function timeOf(t, secs, utc) {
    const d = new Date(t);
    return isNaN(d) ? '' : dateForm({ hour: '2-digit', minute: '2-digit', second: secs ? '2-digit' : undefined, hourCycle: 'h23', timeZone: utc ? 'UTC' : undefined }).format(d);
  }
  function dateTimeOf(t) {
    const d = new Date(t);
    return isNaN(d) ? '' : dateForm({ day: 'numeric', month: 'short', year: 'numeric' }).format(d) + ', ' + timeOf(d);
  }
  /** A count with its noun: nOf(1, 'port') "1 port", nOf(3, 'port') "3 ports"; n may be a formatted number. */
  function nOf(n, one, many) {
    return n + ' ' + (Number(String(n).replace(/[^\d.-]/g, '')) === 1 ? one : (many || one + 's'));
  }
  /** A camelCase SNMP value in words, first letter capital: "internalRedundant" -> "Internal redundant". */
  function camelWords(v) {
    const t = String(v == null ? '' : v).replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase();
    if (t === 'ok') return 'OK';
    return t ? t.charAt(0).toUpperCase() + t.slice(1) : t;
  }
  function enumCode(v) {
    const m = typeof v === 'string' ? /^([A-Za-z][\w-]*) \((-?\d+)\)$/.exec(v.trim()) : null;
    return m ? m[2] : null;
  }

  // A cell's display text, falling back to its raw value (ACL and port-channel
  // cells). Logic parses this, so it keeps the code; show it with enumWord.
  function dvc(cell) { return cell ? (cell.display !== undefined && cell.display !== null && cell.display !== '' ? cell.display : cell.value) : ''; }

  const q2 = (s, sel) => s.pane.querySelector(sel);
