  // =================================================================
  // 06-panels.js: Panel layout and rendering: panel shells, popouts and the port detail dialog.
  // =================================================================

  // Reconcile a panel in place: re-run its paint logic with the reconcile flag
  // set, so its mountKeyedTable calls patch the existing tables instead of
  // rebuilding. Returns true if the panel handled it (is converted), false if it
  // has no mounted keyed tables yet (caller should fall back to a full repaint).
  // panelIsConverted lists the keys that use keyed tables for every table they
  // render; a converted panel is safe to reconcile without a full repaint.
  const KEYED_PANELS = new Set(['interfaces', 'hardware', 'auth', 'aaa', 'vlans', 'connected', 'routing', 'acl', 'ace', 'aclbind', 'stpports', 'qosports', 'trustports', 'dot1xports', 'snmpcfg', 'stp', 'capture', 'maint', 'system', 'portfeatures', 'stpsettings', 'security', 'multicast', 'qos', 'everyport', 'lagset', 'mirror', 'portchannels', 'flash', 'reboot', 'voice', 'dhcp', 'dos', 'fhs', 'fhspol', 'fhsattvlan', 'fhsattport', 'fhsbind', 'fhsstatus', 'fhsstats', 'rmon', 'sflow', 'arp', 'swlog', 'logset', 'logservers', 'restarts', 'signins', 'conns', 'nbchecks', 'acldenies', 'qdrops', 'stormdrops', 'tcam', 'poedetail', 'access', 'poemain', 'medpolicy', 'portutil', 'ifstats', 'etherlike', 'gvrpstats', 'eapstats', 'rmonstats', 'sflowstats', 'bufstats', 'singlepol', 'aggpol', 'sysset', 'consoleset', 'timerange', 'recurring', 'macaging', 'macreserved', 'cdpif', 'cdplocal', 'cdpstats', 'sptprops', 'spttypes', 'sptif', 'mstpprops', 'mstpinst', 'mstpif', 'mstpvlan', 'bluetooth', 'cbd', 'bonjour', 'hwres', 'healthpower', 'autovoice', 'asvgen', 'asvif', 'qosbw', 'qosqshape', 'snmpfilter', 'ripprops', 'ripset', 'ripstats', 'rippeers', 'stdacl', 'stdaclsrc', 'arpproxy', 'arpset', 'routemaps', 'rmbind', 'pbroutes', 'ipdtmap', 'ipdtset', 'opt82', 'udprelay', 'dhcpsprops', 'dhcpspools', 'dhcpsexcl', 'dhcpshosts', 'dhcpsopts', 'dhcpsbind', 'dot1xhosts', 'fileops']);
  // A converted panel may still have sections built on a full paint only (auth's
  // 802.1X editor). When a refresh changes a table those read, full-repaint
  // instead of reconciling.
  const PANEL_FULL_REPAINT_TABLES = {
    auth: ['radius', 'tacacs', 'dot1xPortCfg', 'dot1xPortMethod', 'dot1xHostMode']
    // (routing's scalar-driven status pills update in place during reconcile -
    // see paintRoutingPanel - so it does not need a forced full repaint.)
  };
  /** A panel of a page that is not open: opening the page paints it. (A closed switch's pane keeps its panels.) */
  function panelPutAway(s, p) {
    return !p._body.isConnected && !s.pane.contains(p._body);
  }
  function reconcilePanelInPlace(s, p) {
    if (!p || !p._body || p.collapsed) return false;
    if (panelPutAway(s, p)) return true;
    if (!KEYED_PANELS.has(p.key)) return false;
    if (holdsChanges(p._body)) return true;   // changes wait for Apply: painted once they are sent or dropped
    const prev = s._ktReconcile, prevSeen = s._ktSeen, prevStruct = s._ktStructural;
    s._ktReconcile = true;
    s._ktSeen = new Set();
    s._ktStructural = false;
    let ok = true;
    try { paintBuiltin(s, p.key, p._body, p); applyPageFilter(s, p); }
    catch (e) { ok = false; appLog('error', 'Panel reconcile failed', { panel: p.title, message: e.message }); }
    // A table mounted before but not produced this pass has disappeared - also
    // structural.
    if (ok && p._kt) {
      for (const id of Object.keys(p._kt)) {
        if (!s._ktSeen.has(id) && p._body.contains(p._kt[id].node)) { s._ktStructural = true; break; }
      }
    }
    const structural = s._ktStructural;
    s._ktReconcile = prev; s._ktSeen = prevSeen; s._ktStructural = prevStruct;
    if (!ok) return false;
    if (structural) { repaintPanel(s, p.key); return true; }
    return true;
  }

  // The dashboard reflects live SNMP only. A tech-support capture is a
  // point-in-time text dump collected on demand; mixing it in made it
  // ambiguous whether a panel was showing the switch now or an hour ago.
  // The single source of truth for "what alerts are active right now". The
  // switch's baked-in alerts (h.alerts) are a snapshot from collection time, but
  // the saved-config state changes live (a confirmed save, a light refresh) -
  // so the CONFIG alert must be re-derived from the current scalar rather than
  // trusted from the snapshot. EVERY consumer - the Attention badge severity AND
  // the findings list the user reads - goes through here, so the badge can never
  // disagree with the messages shown (the bug where "Attention" showed with no
  // reason, because the badge counted a stale CONFIG alert the findings dropped).
  function liveAlerts(s) {
    const h = s.health;
    if (!h || !Array.isArray(h.alerts)) return [];
    const list = h.alerts.slice().filter((x) => String(x.area).toLowerCase() !== 'config');
    // Unsaved changes are a step still to take, not a problem with the
    // switch: the unsaved bar says so on every page, so it is not a warning.
    if (switchSaysUnsaved(s)) {
      list.push({ severity: 'info', area: 'Config', message: 'Changes are running but not saved to startup, so they are lost if the switch restarts.' });
    }
    return list;
  }

  function overallSeverity(s) {
    if (!s.health) return 'ok';
    const real = liveAlerts(s).filter((x) => x.severity !== 'ok');
    return ['critical', 'warning', 'info'].find((x) => real.some((y) => y.severity === x)) || 'ok';
  }

  /**
   * Design v4 cards take the height of what they hold and the page scrolls
   * once (.main-col), so there is nothing to reflow. Kept as a no-op for the
   * keyed-table pager, which calls it after it shows more rows.
   */
  function reflowTallPanels() {}

  /**
   * The page picked in the section list (NAV, 36-pages.js): its heading, the
   * jump links and the fact strip, then a card for each panel on it, full
   * width or half as BUILTIN sizes it.
   */
  function renderSwitch(s) {
    if (!s.health) return;
    const sev = overallSeverity(s);
    setTab(s, sev, s.host || 'switch');
    applyHealthState(s, sev);

    // A reading kept from before the app restarted (the server's last-read/)
    // is shown at once, and says so until the first fresh read replaces it.
    const restored = s.health.restored;
    s.healthStatus.textContent = restored
      ? 'Last reading from ' + dateTimeOf(s.health.collectedAt || restored.at) + ', reading the switch now'
      : s.health.firstPart
        ? 'Read ' + clockTime(s.health.collectedAt) + ', still reading the settings'
        : 'Read ' + clockTime(s.health.collectedAt) +
        ((s.health.failed || []).length ? ', ' + nOf(s.health.failed.length, 'OID') + ' unavailable' : '');
    s.healthStatus.title = restored
      ? 'Kept from before the app restarted. A fresh read is under way and replaces it in about half a minute.'
      : s.health.firstPart
        ? 'The health readings are in. The settings pages fill in as the rest of the first read arrives, the open page first.'
      : 'SNMP last read in full ' + dateTimeOf(s.health.collectedAt);

    const page = pageKey(s);
    paintRail(s);
    // Pages with no cards of their own: the command line and the connection.
    if (PAGES[page] && PAGES[page].own) { paintOwnPage(s, page); return; }
    // BUILTIN's order; a card's `pages` entry may ask for the page's end (last).
    const at = (p) => {
      const i = BUILTIN.findIndex((b) => b.key === p.key);
      const per = i >= 0 && BUILTIN[i].pages && BUILTIN[i].pages[page];
      return per && per.last ? BUILTIN.length + i : i;
    };
    let visible = s.panels.filter((p) => {
      const def = p.kind === 'builtin' ? builtinDef(p.key) : null;
      if (!panelOnPage(p, page)) return false;
      if (page === 'home' && p.hidden) return false;           // hidden by Arrange this page
      if (def && def.needs && !def.needs(s)) return false;     // runtime: no data
      if (def && !productSupports(s, def)) return false;       // MIB: product lacks the feature
      return true;
    });
    // Settings pages keep the design's order; Health keeps the one arranged.
    if (page !== 'home') visible = visible.sort((a, b) => at(a) - at(b));

    // On a refresh the cards themselves have not changed, only their
    // contents. Rebuilding every card threw away scroll positions inside
    // tables and churned the page every 30 seconds, so repaint the bodies
    // in place when the set of cards is the same.
    const ids = [page].concat(visible.map((p) => p.id));
    const sameSet = s.renderedIds &&
      s.renderedIds.length === ids.length &&
      ids.every((id, i) => s.renderedIds[i] === id);

    if (sameSet) {
      // Keep the page's own scroll too: repainting a card body briefly
      // changes its height, which otherwise jolts the view on every refresh.
      const restoreRs = scrollKeeper(s);
      for (const p of visible) {
        if (p.kind === 'oid') continue;     // owns its own refresh cycle
        if (holdsChanges(p._body)) continue;   // changes wait for Apply
        const keepScroll = p._body ? p._body.scrollTop : 0;
        paintPanelBody(s, p);
        if (p._body) p._body.scrollTop = keepScroll;
      }
      paintPageHead(s, page);
      restoreRs();
      return;
    }

    clear(s.grid);
    s.grid.appendChild(buildPageHead(s, page));
    const cards = el('div', 'cards');
    for (const p of visible) cards.appendChild(buildPanel(s, p));
    s.grid.appendChild(cards);
    s.renderedIds = ids;
    paintPageHead(s, page);
    if (!visible.length) {
      cards.appendChild(el('div', 'empty-state', page === 'home'
        ? 'Every card on this page is hidden. Use Arrange this page to bring them back.'
        : 'The switch has not reported anything for this page yet.'));
    }
  }

  /** The title a panel's card shows on a page: the page's own name for it, else the panel's. */
  function cardTitle(s, p) {
    const def = p.kind === 'builtin' ? builtinDef(p.key) : null;
    const per = def && def.pages && def.pages[pageKey(s)];
    return (per && per.title) || p.title;
  }

  /**
   * One card: its title, the panel's own actions (setHeadActions) and a
   * refresh at the right, then the body. A reading added by hand also has
   * Edit and Remove. The six readings at the top of Health have no header.
   */
  function buildPanel(s, p) {
    const def = p.kind === 'builtin' ? builtinDef(p.key) : null;
    const box = el('section', 'panel card' + (def && def.size ? ' ' + def.size : '') + (def && def.bare ? ' bare' : ''));
    box.dataset.id = p.id;
    box.id = 'card-' + String(p.id).replace(/[^\w-]/g, '_');

    if (!(def && def.bare)) {
      const per = def && def.pages && def.pages[pageKey(s)];
      // A card named as its page (SNMP on SNMP) keeps its title for the jump
      // links and screen readers, but does not show it under the same heading.
      const pageTitle = (PAGES[pageKey(s)] || {}).title;
      const untitled = !!(def && (def.untitled || (per && per.untitled))) ||
        (!!pageTitle && cardTitle(s, p).trim().toLowerCase() === String(pageTitle).trim().toLowerCase());
      const head = el('div', 'panel-head' + (untitled ? ' untitled' : ''));
      head.appendChild(el('h3', 'panel-title', cardTitle(s, p)));
      // Refresh just this card. For most built-ins that means re-walking
      // only the tables it shows; for the whole-switch panels there is
      // nothing smaller to ask for, so it is a full collection.
      const rb = el('button', 'panel-act', '\u27F3');
      rb.type = 'button';
      rb.title = 'Read this again';
      rb.setAttribute('aria-label', 'Read ' + cardTitle(s, p) + ' again');
      rb.addEventListener('click', (e) => { e.stopPropagation(); refreshPanel(s, p, rb); });
      head.appendChild(rb);
      if (p.kind === 'oid') {
        const ed = el('button', 'panel-act', 'Edit');
        ed.type = 'button'; ed.title = 'Change this reading';
        ed.addEventListener('click', (e) => { e.stopPropagation(); openPanelDialog(s, p); });
        head.appendChild(ed);
        const rm = el('button', 'panel-act panel-remove', 'Remove');
        rm.type = 'button'; rm.title = 'Stop reading this';
        withConfirm(rm, () => {
          s.panels = s.panels.filter((x) => x.id !== p.id);
          s.renderedIds = null;
          saveLayout(s);
          renderSwitch(s);
        }, { danger: true });
        head.appendChild(rm);
      }
      box.appendChild(head);
    }

    const body = el('div', 'panel-body');
    box.appendChild(body);
    p._box = box;
    p._body = body;
    paintPanelBody(s, p);
    return box;
  }

  /**
   * The highest value seen in the samples held. A rate is a snapshot of
   * one instant, and the instant you happened to look is rarely the
   * interesting one -- a switch punting 40,000 packets per second in
   * bursts reads as idle between them.
   */
  /**
   * The most recent sample for a metric. The cards are painted from the
   * last collection, but the probe keeps reading every 30 seconds -- so
   * without this the headline figure sits at whatever it was when the
   * collection ran and looks stuck, while the graph beneath it moves.
   */
  function latestOf(history, key) {
    for (let i = (history || []).length - 1; i >= 0; i--) {
      const v = history[i][key];
      if (v !== null && v !== undefined && Number.isFinite(v)) return v;
    }
    return null;
  }

  /** "4m 12s" rather than 252. */
  function secs(n) {
    const v = Number(n) || 0;
    if (v < 60) return v + 's';
    if (v < 3600) return Math.floor(v / 60) + 'm ' + (v % 60) + 's';
    return Math.floor(v / 3600) + 'h ' + Math.floor((v % 3600) / 60) + 'm';
  }

  /**
   * The two actions worth having on a port. Both write to the switch, so
   * both ask first, name the port in the question, and report what the
   * port looked like afterwards rather than assuming it worked.
   */
  // Per-interface detail popout. Shows the static per-port fields already held
  // from the walk, then fetches the full live counter set on demand (so these
  // 17 counters are never walked for every port on every refresh — only pulled
  // for the one port the user opened).
  // Each row lists its OID variants in preference order; fetchPortCounters uses
  // the first that the switch actually answers. The vendor rlifPresent* columns
  // come first (populated on C1200/C1300), then the standard ifXTable/ifTable
  // equivalents (same ifIndex). This matters because the C1300X firmware
  // (4.10.3.26) does NOT implement the rlifPresent counter columns - it returns
  // noSuchInstance for them (confirmed on the wire) - but does populate the
  // standard interface counters. Trying both, in order, means counters show on
  // every line without branching on product (the switch decides).
  const PORT_COUNTERS = [
    ['In octets', 'rlifPresentHCInOctets', 'rlifPresentInOctets', 'ifHCInOctets', 'ifInOctets'],
    ['Out octets', 'rlifPresentHCOutOctets', 'rlifPresentOutOctets', 'ifHCOutOctets', 'ifOutOctets'],
    ['In unicast', 'rlifPresentHCInUcastPkts', 'rlifPresentInUcastPkts', 'ifHCInUcastPkts', 'ifInUcastPkts'],
    ['Out unicast', 'rlifPresentHCOutUcastPkts', 'rlifPresentOutUcastPkts', 'ifHCOutUcastPkts', 'ifOutUcastPkts'],
    ['In multicast', 'rlifPresentHCInMulticastPkts', 'rlifPresentInMulticastPkts', 'ifHCInMulticastPkts', 'ifInMulticastPkts'],
    ['Out multicast', 'rlifPresentHCOutMulticastPkts', 'rlifPresentOutMulticastPkts', 'ifHCOutMulticastPkts', 'ifOutMulticastPkts'],
    ['In broadcast', 'rlifPresentHCInBroadcastPkts', 'rlifPresentInBroadcastPkts', 'ifHCInBroadcastPkts', 'ifInBroadcastPkts'],
    ['Out broadcast', 'rlifPresentHCOutBroadcastPkts', 'rlifPresentOutBroadcastPkts', 'ifHCOutBroadcastPkts', 'ifOutBroadcastPkts'],
    ['In discards', 'rlifPresentInDiscards', 'ifInDiscards'],
    ['Out discards', 'rlifPresentOutDiscards', 'ifOutDiscards'],
    ['In errors', 'rlifPresentInErrors', 'ifInErrors'],
    ['Out errors', 'rlifPresentOutErrors', 'ifOutErrors'],
    ['Unknown protos', 'rlifPresentInUnknownProtos', 'ifInUnknownProtos'],
    ['Out queue len', 'rlifPresentOutQLen', 'ifOutQLen']
  ];

  // A read-only detail pop-out: a title, a list of [label, value] pairs, and
  // optional named sub-sections each with their own pairs (per-host 802.1X
  // counters, a port channel without write access). The standard tabbed
  // pop-out with one Details tab, so it closes with Esc like every other.
  function openDetailDialog(s, title, pairs, sections) {
    const grid = (ps) => {
      const dl = el('dl', 'port-detail-grid');
      for (const [k, v] of ps) { if (v === undefined || v === null || v === '') continue; dl.appendChild(el('dt', '', k)); dl.appendChild(el('dd', '', enumWord(String(v)))); }
      return dl;
    };
    openTabbedPopout(s, title, [{ label: 'Details', fill: (pane) => {
      pane.appendChild(grid(pairs));
      if (sections) for (const name in sections) {
        pane.appendChild(el('div', 'port-detail-sub', name));
        pane.appendChild(grid(sections[name]));
      }
    } }], []);
  }

  // A popout with any number of tabs. tabs: [{ label, fill(pane, close), onShow }].
  // Returns { close, showTab, panes }. Panes are created lazily-filled up front but only
  // the first is visible; onShow (optional) fires each time a tab is selected
  // (used by the counters tab to know when it is visible).
  // One popout tab made of several modules' tabs, one under the other: each
  // fills its own container under a sub-title (the first keeps none), so a
  // module that clears its pane while it loads clears only its own part.
  // A part whose sections carry their own titles says sub: '' and gets none.
  function stackedTab(label, parts) {
    return { label, fill: (pane, close) => parts.forEach((t, i) => {
      const sub = t.sub !== undefined ? t.sub : t.label;
      if (i && sub) pane.appendChild(el('div', 'port-detail-sub', sub));
      t.fill(pane.appendChild(el('div')), close);
    }) };
  }

  // opts.sub: a line under the title (the switch, a port's state);
  // opts.wide: the wider dialog, for the front-panel picker.
  function openTabbedPopout(s, title, tabs, popTimers, opts) {
    opts = opts || {};
    const prev = document.querySelector('.port-detail-back');
    if (prev) prev.remove();
    const back = el('div', 'port-detail-back');
    const pop = el('div', 'port-detail' + (opts.wide ? ' wide' : ''));
    pop.setAttribute('role', 'dialog');
    pop.setAttribute('aria-modal', 'true');
    pop.setAttribute('aria-label', title);
    // Esc closes it (A5). The listener goes with the pop-out however it closes,
    // so a later Esc cannot close the next one opened.
    const esc = (e) => { if (e.key === 'Escape') leave(); };
    const opener = document.activeElement;
    const close = () => {
      for (const t of (popTimers || [])) clearInterval(t);
      back.remove(); document.removeEventListener('keydown', esc);
      if (opener && opener.isConnected && opener.focus) opener.focus();
    };
    // Closed by the reader, it asks first when a change is not applied. A form
    // that closes the popout itself has sent what it held.
    const leave = () => { if (popoutHolds(pop)) askLeave(close); else close(); };
    watchForms(pop);
    back.addEventListener('click', (e) => { if (e.target === back) leave(); });
    document.addEventListener('keydown', esc);
    const head = el('div', 'port-detail-head');
    const names = el('div', 'pd-names');
    const h = names.appendChild(el('h3', '', title));
    if (opts.tag) { h.appendChild(document.createTextNode(' ')); h.appendChild(el('span', 'tag ' + opts.tag.cls, opts.tag.text)); }
    const subLine = names.appendChild(el('small', '', opts.sub || ''));
    if (!opts.sub) subLine.hidden = true;
    head.appendChild(names);
    const x = el('button', 'btn port-detail-x', '\u00d7'); x.type = 'button'; x.title = 'Close'; x.setAttribute('aria-label', 'Close');
    x.addEventListener('click', leave); head.appendChild(x);
    pop.appendChild(head);

    const strip = el('div', 'pd-tabs');
    const panes = [];
    const btns = [];
    const show = (i) => {
      panes.forEach((p, j) => { p.style.display = i === j ? '' : 'none'; });
      btns.forEach((b, j) => b.classList.toggle('active', i === j));
      const t = tabs[i]; if (t && t.onShow) t.onShow();
    };
    tabs.forEach((t, i) => {
      const b = el('button', 'pd-tab' + (i === 0 ? ' active' : ''), t.label); b.type = 'button';
      b.addEventListener('click', () => show(i));
      strip.appendChild(b); btns.push(b);
    });
    if (tabs.length < 2) strip.hidden = true;
    pop.appendChild(strip);
    tabs.forEach((t, i) => {
      const pane = el('div', 'pd-pane'); if (i !== 0) pane.style.display = 'none';
      pop.appendChild(pane); panes.push(pane);
      t.fill(pane, close);
    });
    back.appendChild(pop);
    document.body.appendChild(back);
    setTimeout(() => { if (x.isConnected) x.focus(); }, 0);
    const setSub = (text) => { subLine.textContent = text || ''; subLine.hidden = !text; };
    return { close, showTab: show, panes, setSub, pop };
  }

  // The popout's tabs follow the switch web page's chapters: Port (Port
  // Settings, Loopback Detection, UDLD), PoE, Green Ethernet, VLANs,
  // Discovery (LLDP and CDP), Spanning Tree, Security (Port Security, Storm
  // Control, 802.1X, trusted port), QoS, ACL and Diagnostics (counters,
  // cable test). opts.focus opens only one Configure page's settings for
  // the port (PORT_FOCUS), as that page's port table does.
  function openPortDetail(s, detail, opts) {
    opts = opts || {};
    const focus = opts.focus || null;
    const hasIf = detail.ifIndex !== null && detail.ifIndex !== undefined;
    const popTimers = [];
    const tabs = [];
    // Extra leading tabs (e.g. a port channel's Membership tab) go first.
    for (const t of (opts.leadingTabs || [])) tabs.push(t);
    // A front-panel port (not a VLAN or port channel) has the Features and QoS tabs.
    const front = hasIf && Number(detail.ifIndex) < 1000;
    // A port channel takes the settings its switch page offers a LAG:
    // loopback detection, port security, the trusted port and QoS.
    const lagIf = hasIf && isLagIfx(detail.ifIndex);
    const info = portActionInfo(s, detail);
    let repaintActions = null;

    // ---- Port tab: identity fields, then physical settings below ----
    tabs.push({ key: 'port', label: 'Port', fill: (pane) => {
      const defs = el('dl', 'port-detail-grid');
      const addField = (k, v) => { if (v === undefined || v === null || v === '') return; defs.appendChild(el('dt', '', k)); defs.appendChild(el('dd', '', enumWord(String(v)))); };
      for (const k in (detail.fields || {})) addField(k, detail.fields[k]);
      // PoE is read and set on the PoE tab; it is listed here only for a
      // port that has no PoE tab, so it is said in one place.
      if (detail.poe && !front) { for (const k in detail.poe) addField('PoE ' + k, detail.poe[k]); }
      if (defs.children.length) pane.appendChild(defs);
      // The port's own actions come first, before any settings: restart the power it gives, shut it down or
      // turn it on (portActionsCell, 07-ports.js).
      // Inside the popup the port is already open, so its actions leave out
      // "Open port" (detail: null) and offer Shut down even on a faulted port.
      const actOf = (i) => i && Object.assign({}, i, { detail: null, inPopup: true,
        onDone: () => { const now = portActionInfo(s, detail); if (now && repaintActions) repaintActions(now); } });
      if (info) {
        pane.appendChild(el('div', 'port-detail-sub', 'Actions'));
        const t = el('table', 'pd-acts');
        const tr = el('tr');
        tr.appendChild(portActionsCell(s, actOf(info)));
        t.appendChild(tr);
        pane.appendChild(t);
        // After a shut down or turn on, the button names the other action.
        repaintActions = (now) => { clear(tr); tr.appendChild(portActionsCell(s, actOf(now))); };
      }
      // Physical interface settings (on-demand) stacked under the identity grid.
      if (hasIf) {
        pane.appendChild(el('div', 'port-detail-sub', 'Interface settings'));
        const setWrap = el('div');
        setWrap.appendChild(el('div', 'card-sub', 'Loading settings\u2026'));
        pane.appendChild(setWrap);
        fetchIfSettings(s, detail.ifIndex).then((st) => { clear(setWrap); setWrap.appendChild(buildInterfaceSettings(s, detail, st)); })
          .catch((e) => { clear(setWrap); setWrap.appendChild(errLine('Could not read settings: ' + e.message)); });
      }
      if (!defs.children.length && !hasIf) pane.appendChild(el('div', 'card-sub', 'No port details available.'));
      // Protected port (Port Settings on the switch), then, in the full
      // popout, loopback detection and UDLD (their own pages on the switch).
      if (front) portFeaturesTab(s, Number(detail.ifIndex), '', focus ? ['protected'] : ['protected', 'loopback', 'udld'], true).fill(pane.appendChild(el('div')));
      else if (lagIf && !focus) portFeaturesTab(s, Number(detail.ifIndex), '', ['loopback'], true).fill(pane.appendChild(el('div')));
    } });


    // ---- PoE tab: power, priority and limit (28-port-features.js), for a
    // front-panel port that can give power. ----
    const ifn = Number(detail.ifIndex);
    if (front && detail.poe) tabs.push(Object.assign(portPoeTab(s, ifn), { key: 'poe' }));

    // ---- Green Ethernet tab: energy detect, short reach and energy saving (EEE). ----
    if (front) tabs.push(Object.assign(portFeaturesTab(s, ifn, 'Green Ethernet', ['green', 'eee']), { key: 'green' }));

    // ---- VLANs tab: the port's VLANs, with its Voice VLAN settings under them ----
    // A routed port's address is set in the IP addressing panel, not here.
    // Voice VLAN per-port candidacy is an OUI-mode concept (adminState=3);
    // in auto/disabled modes the port isn't configured here.
    const voiceAdmScalar = s.health && s.health.scalars && s.health.scalars.vlanVoiceAdminState;
    const voiceOuiMode = voiceAdmScalar && parseInt(voiceAdmScalar.value, 10) === 3;
    const voiceFill = (pane) => {
      const wrap = el('div');
      wrap.appendChild(el('div', 'card-sub', 'Loading Voice VLAN settings\u2026'));
      pane.appendChild(wrap);
      fetchIfSettings(s, detail.ifIndex, ['voiceEnable', 'voiceSecure', 'voiceQos', 'voiceMembership'])
        .then((st) => { clear(wrap); wrap.appendChild(buildVoiceVlanEditor(s, detail, st)); })
        .catch((e) => { clear(wrap); wrap.appendChild(errLine('Could not read Voice VLAN settings: ' + e.message)); });
    };
    if (hasIf && detail.sw) {
      tabs.push({ key: 'vlans', label: 'VLANs', fill: (pane) => {
        pane.appendChild(buildSwitchportEditor(s, detail));
        if (voiceOuiMode) { pane.appendChild(el('div', 'port-detail-sub', 'Voice VLAN')); voiceFill(pane); }
      } });
    } else if (hasIf && voiceOuiMode) {
      tabs.push({ key: 'vlans', label: 'VLANs', fill: voiceFill });
    }

    // ---- Discovery tab: LLDP and CDP on the port, what LLDP sends, and the
    // location LLDP-MED gives phones. Front-panel ports only. ----
    if (front) tabs.push(Object.assign(portFeaturesTab(s, ifn, 'Discovery', ['discovery', 'lldpsends', 'location']), { key: 'discovery' }));

    // ---- Spanning tree tab: cost, priority, PortFast, BPDU guard (29-stp-settings.js). ----
    if (hasIf) tabs.push(Object.assign(stpPortTab(s, ifn), { key: 'stp' }));

    // ---- Security tab: port security and storm control (28-port-features.js),
    // 802.1X (07-ports.js), then trusted for DHCP snooping, ARP inspection and
    // IP source guard (30-switch-security.js). ----
    const dot1xTab = detail.dot1x && hasIf ? { label: '802.1X', fill: (pane) => { pane.appendChild(buildDot1xEditor(s, detail)); } } : null;
    const secParts = [front ? portFeaturesTab(s, ifn, 'Port security', ['portsec', 'storm'], true) : (lagIf ? portFeaturesTab(s, ifn, 'Port security', ['portsec'], true) : null),
      dot1xTab, front || lagIf ? secPortTab(s, ifn) : null].filter(Boolean);
    if (secParts.length) tabs.push(Object.assign(stackedTab('Security', secParts), { key: 'security' }));

    // ---- QoS tab: trust, rate limit and shaper (32-qos.js). Front-panel ports and port channels. ----
    if (front || lagIf) tabs.push(Object.assign(qosPortTab(s, ifn), { key: 'qos' }));

    // ---- ACL tab: ACLs bound to this interface (input/output + default) ----
    if (hasIf) {
      tabs.push({ key: 'acl', label: 'ACL', fill: (pane) => { buildIfAclBinding(s, detail, pane); } });
    }

    // ---- Diagnostics tab: live counters + clear, then the cable test ----
    if (hasIf) {
      tabs.push({ key: 'diag', label: 'Diagnostics', onShow: () => {}, fill: (pane, close) => {
        const ctrWrap = el('div', 'port-detail-counters');
        ctrWrap.appendChild(el('div', 'card-sub', 'Loading live counters\u2026'));
        fetchPortCounters(s, detail.ifIndex, ctrWrap);
        pane.appendChild(ctrWrap);
        // A front-panel port's error detail and queues (07-ports.js).
        const errWrap = front ? el('div', 'port-detail-counters') : null;
        if (errWrap) fetchPortErrors(s, detail.ifIndex, errWrap);
        const ctrTimer = setInterval(() => {
          if (!document.body.contains(ctrWrap)) { clearInterval(ctrTimer); return; }
          if (pane.style.display !== 'none') {
            fetchPortCounters(s, detail.ifIndex, ctrWrap, true);
            if (errWrap) fetchPortErrors(s, detail.ifIndex, errWrap);
          }
        }, 10000);
        popTimers.push(ctrTimer);
        const cActions = el('div', 'snmp-form-actions'); cActions.style.marginTop = '8px';
        const clearBtn = el('button', 'btn btn-small btn-danger', 'Clear counters'); clearBtn.type = 'button';
        const cMsg = el('div', 'sw-msg');
        clearBtn.addEventListener('click', (ev) => {
          clear(cMsg);
          runButtonAction(ev.currentTarget, {
            failLabel: 'Clear counters', spinLabel: 'Clearing\u2026',
            run: () => clearPortCounters(s, detail.ifIndex),
            ok: (res) => res && res.ok,
            error: (res) => { cMsg.appendChild(errLine('Could not clear counters: ' + ((res && res.error) || 'the switch gave no reason'))); return (res && res.error) || 'the switch gave no reason'; },
            settle: () => { clear(ctrWrap); ctrWrap.appendChild(el('div', 'card-sub', 'Loading live counters\u2026')); setTimeout(() => fetchPortCounters(s, detail.ifIndex, ctrWrap), 800); return Promise.resolve(); }
          });
        });
        cActions.appendChild(clearBtn); pane.appendChild(cActions); pane.appendChild(cMsg);
        if (errWrap) pane.appendChild(errWrap);
        if (front) portFeaturesTab(s, Number(detail.ifIndex), '', ['cable'], true).fill(pane.appendChild(el('div')));
      } });
    }

    // A Configure page's port table opens only that page's settings: one tab,
    // or the part of one (PORT_FOCUS).
    const shown = focus ? portFocusTabs(s, detail, focus, tabs) : tabs;

    const out = openTabbedPopout(s, (opts.title || detail.name), shown, popTimers, {
      sub: info ? info.words : (opts.title ? '' : 'Interface'),
      // The uplink says so in a tag beside its name, before any action is near.
      tag: info && info.uplink ? { cls: 'warn', text: 'Uplink' } : null
    });
    // The popout follows its port: when the port's row is re-read (after a
    // shut down, a turn on, a link change), its state line and its actions
    // say the new state (portRowChanged, 04-health.js).
    if (info) {
      if (!s._portWatch) s._portWatch = new Set();
      const watch = (ifIndex) => {
        if (!out.pop.isConnected) { s._portWatch.delete(watch); return; }
        if (String(ifIndex) !== String(detail.ifIndex)) return;
        const now = portActionInfo(s, detail);
        if (!now) return;
        out.setSub(now.words);
        // Not while the pressed button is still spinning: its own onDone
        // repaints the actions when the write has settled.
        if (repaintActions && !out.pop.querySelector('.pd-acts [disabled]')) repaintActions(now);
      };
      s._portWatch.add(watch);
    }
  }

  // What each Configure page's port table opens: the popout tab with that
  // page's settings, or the parts of one. Keyed by the Every port view or
  // the feature card's form.
  const PORT_FOCUS = {
    status: { make: (s, d) => ({ label: 'Port Settings', fill: (pane) => {
      pane.appendChild(el('div', 'card-sub', 'Loading settings…'));
      const E = epPorts(s), x = E.list.concat(E.lags).find((y) => String(y.ifx) === String(d.ifIndex) && y.st);
      fetchIfSettings(s, d.ifIndex).then((st) => {
        clear(pane);
        pane.appendChild(buildInterfaceSettings(s, d, st, x ? { admin: x.st.cls === 'shut' ? 'down' : 'up', words: x.st.up ? 'Up' : 'Down', prot: x.pf && x.pf.prot, range: x.pf && x.pf.link } : null));
        closeBeside(pane);
      }).catch((e) => { clear(pane); pane.appendChild(errLine('Could not read settings: ' + e.message)); });
    } }) }, acl: { tab: 'acl' }, poe: { tab: 'poe' }, vlans: { tab: 'vlans' }, stp: { make: (s, d, i) => stpPortTab(s, i, 'stp') }, qos: { make: (s, d, i) => qosPortTab(s, i, 'trust') }, defcos: { make: (s, d, i) => qosPortTab(s, i, 'cos') },
    security: { parts: ['portsec'], label: 'Port Security' }, dot1x: { make: (s, d) => ({ label: 'Port Authentication', fill: (pane) => pane.appendChild(buildDot1xEditor(s, d, 'port')) }) },
    dot1xhost: { make: (s, d) => ({ label: 'Host and Session Authentication', fill: (pane) => pane.appendChild(buildDot1xEditor(s, d, 'host')) }) },
    dhcptrust: { make: (s, d, i) => secPortTab(s, i, 'dhcp') }, arptrust: { make: (s, d, i) => secPortTab(s, i, 'arp') }, ipsgport: { make: (s, d, i) => secPortTab(s, i, 'ipsg') },
    rstp: { make: (s, d, i) => stpPortTab(s, i, 'rstp') },
    storm: { parts: ['storm'], label: 'Storm Control' }, lldp: { parts: ['lldpport', 'lldpsends'], label: 'LLDP' }, udld: { parts: ['udld'], label: 'UDLD' },
    green: { tab: 'green' }, oui: { tab: 'vlans' }
  };
  function portFocusTabs(s, detail, focus, tabs) {
    const f = PORT_FOCUS[focus];
    if (!f) return tabs;
    const ifn = Number(detail.ifIndex);
    let t = null;
    if (f.tab) t = tabs.find((x) => x.key === f.tab);
    else if (f.parts) t = portFeaturesTab(s, ifn, f.label, f.parts);
    else if (f.make) t = f.make(s, detail, ifn);
    return t ? [Object.assign({}, t, { fill: (pane, close) => { t.fill(pane, close); joinForms(pane); } })] : tabs;
  }

  /** What the port popout's actions need about a port, from the same reading as Every port. */
  function portActionInfo(s, detail) {
    if (!s.health || detail.ifIndex === null || detail.ifIndex === undefined) return null;
    let x = null;
    try { x = epPorts(s).list.find((y) => String(y.ifx) === String(detail.ifIndex)); } catch (e) { x = null; }
    if (!x) return null;
    const l2l3 = (x.detail.sw || {}).l2l3 || '';
    return {
      name: x.name, ifIndex: x.r.index, poePort: x.poe ? cellValue(x.poe.portIndex, x.poe.index) : null,
      adminUp: x.st.cls !== 'shut', uplink: x.uplink, fault: !!x.st.fault, detail: x.detail,
      l2l3, hasL2L3Data: !!((s.health.portL2L3 || []).length),
      words: sentenceCase(x.st.word || '') + (x.uplink ? ', faces ' + x.uplink : '')
    };
  }
