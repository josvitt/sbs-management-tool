  // =================================================================
  // 33-shell.js: The switch page's frame (design v3): the header with the
  // switch's facts and when it was last read, the unsaved-changes bar, the
  // not-answering bar, the Configuration section list and the Front panel.
  // =================================================================

  const scalarText = (s, k) => {
    const c = s.health && s.health.scalars && s.health.scalars[k];
    const v = c ? c.display : null;
    return v && v !== '(empty)' ? String(v) : null;
  };

  /** A time as the operator's clock shows it, hours and minutes. */
  const clockTime = (t) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

  /** The state word a tab and the header both show: "OK", "1 fault", "2 warnings". */
  function stateWords(s) {
    if (s.reachable === false) return { sev: 'critical', text: 'Not answering' };
    if (!s.health) return { sev: '', text: '' };
    const real = liveAlerts(s).filter((x) => x.severity !== 'ok' && x.severity !== 'info');
    const crit = real.filter((x) => x.severity === 'critical').length;
    if (crit) return { sev: 'critical', text: crit + (crit === 1 ? ' fault' : ' faults') };
    if (real.length) return { sev: 'warning', text: real.length + (real.length === 1 ? ' warning' : ' warnings') };
    return { sev: 'ok', text: 'OK' };
  }

  /** The header: the switch's name, its state, and the facts about it. */
  function paintSwitchHeader(s) {
    if (!s.shName) return;
    const h = s.health;
    s.shName.textContent = s.sysName || scalarText(s, 'sysName') || s.host || 'New switch';
    const st = stateWords(s);
    s.shState.className = 'tag' + (st.sev ? ' ' + (st.sev === 'critical' ? 'crit' : (st.sev === 'warning' ? 'warn' : 'ok')) : '');
    s.shState.textContent = st.text;
    if (s.shEdit) s.shEdit.style.display = s.target && h ? '' : 'none';
    s.shState.style.display = st.text ? '' : 'none';
    if (s.tabState) {
      s.tabState.textContent = st.text;
      s.tabState.className = 'tab-state' + (st.sev ? ' ' + st.sev : '');
    }

    clear(s.shFacts);
    const fact = (label, value) => {
      if (!value) return;
      const d = el('div');
      d.appendChild(el('dt', null, label));
      d.appendChild(el('dd', null, value));
      s.shFacts.appendChild(d);
    };
    if (h) {
      fact('Model', h.summary && h.summary.model);
      fact('Address', s.host);
      const chassis = (h.inventory || []).find((r) => /chassis/i.test((r.entPhysicalClass && r.entPhysicalClass.display) || ''));
      const fw = chassis && chassis.entPhysicalSoftwareRev &&
        (chassis.entPhysicalSoftwareRev.display !== undefined ? chassis.entPhysicalSoftwareRev.display : chassis.entPhysicalSoftwareRev.value);
      fact('Firmware', fw);
      fact('Up for', scalarText(s, 'sysUpTime'));
      fact('Location', scalarText(s, 'sysLocation'));
    } else if (s.host) {
      fact('Address', s.host);
    }
  }

  /**
   * The unsaved-changes bar: running differs from startup. One place on
   * every page that says so, with the same compare and the same save as the
   * Details panel and Files and firmware (openConfigDiff, syncConfigs).
   */
  function paintUnsavedBar(s) {
    if (!s.unsavedBar) return;
    const show = !!s.health && switchSaysUnsaved(s) && s.reachable !== false;
    s.unsavedBar.classList.toggle('open', show);
  }

  /** The not-answering bar: what is on screen is the last reading, not now. */
  function paintStaleBar(s) {
    if (!s.staleBar) return;
    const down = s.reachable === false && !!s.health;
    s.staleBar.classList.toggle('open', down);
    s.pane.classList.toggle('is-stale', down);
    if (down) {
      const at = (s.health && s.health.collectedAt) || s.snapshotAt;
      s.staleText.textContent = (s.sysName || s.host) + ' has not answered since ' +
        (at ? clockTime(at) : 'the last reading') + '. What you see is that reading.';
    }
    if (s.unsavedSave) s.unsavedSave.disabled = down;
  }

  /** Repaint the frame: called whenever the health verdict is applied. */
  function paintShell(s) {
    paintSwitchHeader(s);
    paintUnsavedBar(s);
    paintStaleBar(s);
  }

  function initShell(s) {
    if (s.unsavedReview) s.unsavedReview.addEventListener('click', () => openConfigDiff(s));
    if (s.unsavedSave) {
      withConfirm(s.unsavedSave, () => syncConfigs(s), { danger: true, confirmText: 'Tap again to overwrite startup' });
    }
    if (s.staleRetry) s.staleRetry.addEventListener('click', () => refreshAll(s));
    if (s.shEdit) s.shEdit.addEventListener('click', () => editSysIdentity(s));
  }

  /**
   * Configuration shows one section at a time, picked from the list down
   * its left. The list names only the sections with a panel to show.
   */
  function configSection(s, visible) {
    const groupOf = (p) => { const d = builtinDef(p.key); return d && d.group; };
    const present = CONFIG_GROUPS.filter((g) => visible.some((p) => groupOf(p) === g.key));
    if (!present.some((g) => g.key === s.cfgSection)) s.cfgSection = present.length ? present[0].key : null;
    paintConfigRail(s, present);
    return CONFIG_GROUPS.find((g) => g.key === s.cfgSection) || null;
  }

  function paintConfigRail(s, present) {
    if (!s.cfgRail) return;
    clear(s.cfgRail);
    for (const g of present) {
      const b = el('button', 'rail-item' + (g.key === s.cfgSection ? ' on' : ''));
      b.appendChild(el('span', 'rail-title', g.title));
      if (g.sub) b.appendChild(el('span', 'rail-sub', g.sub));
      b.type = 'button';
      if (g.key === s.cfgSection) b.setAttribute('aria-current', 'true');
      b.addEventListener('click', () => {
        if (s.cfgSection === g.key) return;
        s.cfgSection = g.key;
        s.renderedIds = null;
        renderSwitch(s);
        const box = s.grid && s.grid.closest ? s.grid.closest('.scroll-body') : null;
        if (box) box.scrollTop = 0;
      });
      s.cfgRail.appendChild(b);
      // Under the open section: a link to each card and each part inside
      // one, so a long section is one click from any of its settings.
      if (g.key === s.cfgSection) {
        s._railJumps = el('div', 'rail-jumps');
        s._railJumps.setAttribute('aria-label', 'Jump to');
        s._railSig = null;
        s.cfgRail.appendChild(s._railJumps);
      }
    }
    watchRailJumps(s);
  }

  /** The cards in the open section and the sub-headings inside them, in page order. */
  function railTargets(s) {
    const out = [];
    if (!s.grid) return out;
    for (const panel of s.grid.querySelectorAll('.panel')) {
      if (panel.parentElement && panel.parentElement.closest('.panel')) continue;
      const t = panel.querySelector('.panel-title');
      const label = t ? t.textContent.trim() : '';
      if (!label) continue;
      out.push({ node: panel, label, depth: 0 });
      for (const h of panel.querySelectorAll('.panel-body .sub-head .sub-title strong, .panel-body .section-title')) {
        const text = (h.classList.contains('section-title') ? (h.firstChild && h.firstChild.textContent) : h.textContent) || '';
        if (!text.trim()) continue;
        out.push({ node: h.closest('.sub-head') || h, label: text.trim(), depth: 1 });
      }
    }
    return out;
  }

  function paintRailJumps(s) {
    const box = s._railJumps;
    if (!box || !box.isConnected) return;
    const targets = railTargets(s);
    const sig = targets.map((x) => x.depth + x.label).join('|');
    s._railTargets = targets;
    if (sig === s._railSig) { spyRailJumps(s); return; }
    s._railSig = sig;
    clear(box);
    // One card with nothing inside it to jump to needs no list.
    box.hidden = targets.length < 2;
    targets.forEach((x, i) => {
      const a = el('button', 'rail-jump d' + x.depth, x.label);
      a.type = 'button';
      a.dataset.i = String(i);
      a.addEventListener('click', () => {
        const still = s._railTargets && s._railTargets[i];
        const node = still && still.label === x.label ? still.node : x.node;
        if (!node || !node.isConnected) return;
        const calm = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        node.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
        s._railPinned = i;
        markRailJump(s, i);
      });
      box.appendChild(a);
    });
    spyRailJumps(s);
  }

  function markRailJump(s, i) {
    if (!s._railJumps) return;
    for (const a of s._railJumps.children) {
      const on = Number(a.dataset.i) === i;
      a.classList.toggle('on', on);
      if (on) a.setAttribute('aria-current', 'location'); else a.removeAttribute('aria-current');
    }
  }

  /** Light the link for the part at the top of the page as it scrolls. */
  function spyRailJumps(s) {
    const targets = s._railTargets || [];
    const box = s.grid && s.grid.closest ? s.grid.closest('.scroll-body') : null;
    if (!targets.length || !box) return;
    const top = box.getBoundingClientRect().top + 48;
    let at = 0;
    targets.forEach((x, i) => { if (x.node.isConnected && x.node.getBoundingClientRect().top <= top) at = i; });
    // At the very bottom the last parts can never reach the top: keep the clicked one.
    if (box.scrollTop + box.clientHeight >= box.scrollHeight - 2 && s._railPinned != null) at = s._railPinned;
    markRailJump(s, at);
  }

  /** Repaint the jump list when the section's cards paint, and follow the scroll. Set up once per switch. */
  function watchRailJumps(s) {
    if (s._railWatch || !s.grid || typeof MutationObserver === 'undefined') { paintRailJumps(s); return; }
    let queued = false;
    const later = () => {
      if (queued) return;
      queued = true;
      requestAnimationFrame(() => { queued = false; paintRailJumps(s); });
    };
    s._railWatch = new MutationObserver(later);
    s._railWatch.observe(s.grid, { childList: true, subtree: true });
    const box = s.grid.closest ? s.grid.closest('.scroll-body') : null;
    if (box) {
      let spying = false;
      box.addEventListener('scroll', () => {
        if (spying) return;
        spying = true;
        requestAnimationFrame(() => { spying = false; spyRailJumps(s); });
      }, { passive: true });
      box.addEventListener('wheel', () => { s._railPinned = null; }, { passive: true });
    }
    later();
  }

  // ---------- Overview layout ----------

  // The Overview's right-hand column. Everything else that is open sits in
  // the main column; a folded panel is a row in "More about this switch".
  const OV_SIDE = new Set(['metrics']);

  /**
   * Overview as the design draws it: the Front panel across the top, then
   * two columns. The main column holds the open panels (Ports first); the
   * side holds Health, Recent events and a list of the folded panels, each
   * with a one-line summary, that opens it when clicked.
   */
  function layoutOverview(s, visible) {
    const open = visible.filter((p) => !p.collapsed);
    const fp = open.find((p) => p.key === 'frontpanel');
    if (fp) s.grid.appendChild(buildPanel(s, fp));
    const cols = el('div', 'ov-cols');
    const main = el('div', 'ov-main');
    const side = el('div', 'ov-side');
    for (const p of open) {
      if (p === fp) continue;
      (OV_SIDE.has(p.key) ? side : main).appendChild(buildPanel(s, p));
    }
    s._recentCard = open.some((p) => p.key === 'events') ? null : recentEventsCard(s);
    if (s._recentCard) side.appendChild(s._recentCard);
    s._moreCard = el('section', 'panel side-card more-card');
    side.appendChild(s._moreCard);
    cols.appendChild(main);
    cols.appendChild(side);
    s.grid.appendChild(cols);
    paintOverviewSide(s, visible);
  }

  /** The parts of the side column that follow the data: tags, events, the list. */
  function paintOverviewSide(s, visible) {
    const health = s.panels.find((p) => p.key === 'metrics' && p._box && p._box.isConnected);
    if (health) {
      const st = stateWords(s);
      const first = liveAlerts(s).find((x) => x.severity === st.sev);
      setHeadTag(health, st.text + (first && st.sev !== 'ok' ? ': ' + first.area : ''),
        st.sev === 'critical' ? 'crit' : (st.sev === 'warning' ? 'warn' : 'ok'));
    }
    if (s._recentCard && s._recentCard.isConnected) paintRecentEvents(s);
    if (s._moreCard && s._moreCard.isConnected) paintMoreAbout(s, visible.filter((p) => p.collapsed));
  }

  /** A tag at the right of a panel's header (Health's verdict, say). */
  function setHeadTag(p, text, cls) {
    const head = p._box && p._box.querySelector('.panel-head');
    if (!head) return;
    let tag = head.querySelector('.head-tag');
    if (!tag) {
      tag = el('span', 'head-tag');
      head.insertBefore(tag, head.querySelector('.panel-act'));
    }
    tag.className = 'head-tag tag ' + (cls || '');
    tag.textContent = text || '';
    tag.style.display = text ? '' : 'none';
  }

  /** Open a folded panel from the side list, in the main column. */
  function openFoldedPanel(s, p) {
    p.collapsed = false;
    s.renderedIds = null;
    saveLayout(s);
    renderSwitch(s);
  }

  function sideHead(title, extra) {
    const head = el('div', 'panel-head side-head');
    head.appendChild(el('h2', 'panel-title', title));
    if (extra) head.appendChild(extra);
    return head;
  }

  // Severity words a syslog message carries, as tag colours.
  const EV_TAG = { emerg: 'crit', alert: 'crit', crit: 'crit', critical: 'crit', err: 'crit', error: 'crit', warning: 'warn', warn: 'warn' };

  /** The last few messages the switch logged, from this app's receiver (no SNMP). */
  function recentEventsCard(s) {
    const card = el('section', 'panel side-card');
    const all = el('button', 'link-btn', 'All events');
    all.type = 'button';
    all.addEventListener('click', () => {
      const ev = s.panels.find((x) => x.key === 'events');
      if (ev) openFoldedPanel(s, ev);
    });
    card.appendChild(sideHead('Recent events', all));
    card.appendChild(el('div', 'side-body'));
    return card;
  }

  function paintRecentEvents(s) {
    const body = s._recentCard.querySelector('.side-body');
    const fresh = s._recent && Date.now() - s._recent.at < 30000;
    if (!fresh && !s._recentLoading && s.host) {
      s._recentLoading = true;
      fetch('/api/syslog/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ host: s.host, limit: 5 })
      }).then((r) => r.json()).then((b) => { s._recent = { at: Date.now(), list: (b && b.messages) || [] }; })
        .catch(() => { s._recent = { at: Date.now(), list: [], error: true }; })
        .then(() => { s._recentLoading = false; if (s._recentCard && s._recentCard.isConnected) paintRecentEvents(s); });
    }
    clear(body);
    if (!s._recent) { body.appendChild(el('div', 'card-sub side-empty', 'Reading events…')); return; }
    const list = s._recent.list.slice().sort((a, b) => new Date(b.at) - new Date(a.at)).slice(0, 5);
    if (!list.length) {
      body.appendChild(el('div', 'card-sub side-empty', s._recent.error
        ? 'Could not read the event log.' : 'Nothing logged yet. The switch sends its log here once logging points at this PC.'));
      return;
    }
    for (const m of list) {
      const row = el('div', 'ev');
      row.appendChild(el('span', 'ev-time', clockTime(m.at)));
      const sev = String(m.severityName || 'info');
      row.appendChild(el('span', 'tag ' + (EV_TAG[sev.toLowerCase()] || 'off'), sev.charAt(0).toUpperCase() + sev.slice(1)));
      row.appendChild(el('span', 'ev-text', m.message || m.mnemonic || ''));
      body.appendChild(row);
    }
  }

  /** What a folded panel holds, in a few words, for the side list. */
  function foldedSummary(s, p) {
    const h = s.health || {};
    const n = (a) => (Array.isArray(a) ? a.length : 0);
    switch (p.key) {
      case 'summary': return 'Name, findings, tech-support, config files';
      case 'metrics': return 'CPU, temperature, PoE, flash';
      case 'interfaces': return n(h.interfaces) + ' interfaces';
      case 'events': return 'Syslog and traps';
      case 'hardware': return [n(h.psus) && n(h.psus) + ' PSUs', n(h.fans) && n(h.fans) + ' fans', n(h.sensors) && n(h.sensors) + ' sensors'].filter(Boolean).join(', ') || 'Power, fans, sensors';
      case 'connected': return (n(h.cdp) + n(h.lldp)) + ' neighbours, ' + n(h.macTable) + ' MACs';
      case 'stp': return (h.summary && h.summary.stpIsRoot ? 'Root bridge' : 'Not root') + ', ' + String((h.summary && h.summary.stpMode) || 'mode not reported').toUpperCase();
      case 'auth': return 'Sessions and 802.1X hosts';
      case 'frontpanel': return 'Every port as on the switch';
      default: return p.oid || '';
    }
  }

  function paintMoreAbout(s, folded) {
    const card = s._moreCard;
    clear(card);
    card.appendChild(sideHead('More about this switch'));
    if (!folded.length) {
      card.appendChild(el('div', 'card-sub side-empty', 'Everything is open on the page.'));
      return;
    }
    for (const p of folded) {
      const row = el('button', 'more-row');
      row.type = 'button';
      row.appendChild(el('span', 'more-name', p.key === 'connected' ? 'Neighbours and MAC table' : p.title));
      row.appendChild(el('span', 'more-sum', foldedSummary(s, p)));
      row.addEventListener('click', () => openFoldedPanel(s, p));
      card.appendChild(row);
    }
  }

  // ---------- Front panel ----------

  /** The trailing number of a port's name: gi1/0/12 is 12. */
  const portNumber = (name) => { const m = String(name).match(/(\d+)\s*$/); return m ? Number(m[1]) : 0; };
  /** The port's family (gi, te, ...). */
  const portFamily = (name) => String(name).replace(/\d+(\/\d+)*\s*$/, '').toLowerCase() || 'port';
  /** The fibre (SFP+) cages are numbered X1, X2... on the box. */
  const isFibre = (name) => /^(te|xe|xg|tengig)/i.test(String(name));
  const faceLabel = (name) => (isFibre(name) ? 'X' : '') + (portNumber(name) || name);

  const POE_ON = /deliveringPower/i;
  const POE_FAULT = /fault|denied|otherFault|test/i;

  /** One port's look on the front panel, from the same reading the Interfaces table uses. */
  function frontPortState(r, poe) {
    const dv = cellValue;
    const admin = String(dv(r.rlifPresentAdminStatus) || '');
    const oper = String(dv(r.rlifPresentOperStatus) || '');
    const poeStatus = poe ? String(dv(poe.pethPsePortDetectionStatus) || '') : '';
    const up = /^up/i.test(oper);
    if (/down|disabled/i.test(admin)) return { cls: 'shut', word: 'Shut down', up: false, poeStatus };
    if (poeStatus && POE_FAULT.test(poeStatus)) return { cls: 'fault', word: up ? 'Up' : 'No link', fault: true, up, poeStatus };
    if (up) return { cls: 'up' + (POE_ON.test(poeStatus) ? ' poe' : ''), word: 'Up', up: true, poeStatus };
    return { cls: '', word: 'No link', up: false, poeStatus };
  }

  // rlClockStatus: where the switch's time came from.
  const CLOCK_TILE_WORDS = { 1: 'Not set', 2: 'Set by hand', 3: 'In sync', 4: 'From its own clock', 5: 'Set at start-up' };

  /**
   * What the six Health tiles say, from the last collection: PoE power,
   * Temperature, CPU, Spanning tree, Flash free and Clock. Each is the
   * headline, one line under it, and a level (good, warn or crit). A tile
   * with nothing to read from is left out rather than drawn empty.
   */
  function healthTiles(s, h) {
    const dv = cellValue;
    const sm = h.summary || {};
    const scv = (k) => (h.scalars && h.scalars[k] ? h.scalars[k].value : null);
    const n = (k) => { const v = Number(scv(k)); return scv(k) === null || !Number.isFinite(v) ? null : v; };
    const out = {};

    if (sm.poeBudgetW) {
      const latest = latestOf(s.history, 'poeW');
      const used = latest === null ? Number(sm.poeUsedW) || 0 : latest;
      const faults = [];
      try {
        const D = derivePorts(s, h);
        for (const r of facePorts(D).ports) {
          const name = String(dv(r.rlifPresentName) || r.index);
          if (frontPortState(r, D.poeByPort.get(name)).fault) faults.push(faceLabel(name));
        }
      } catch (e) { /* no port data yet: the tile still shows the load */ }
      const pct = (used / sm.poeBudgetW) * 100;
      out.poe = { used, budget: sm.poeBudgetW, faults,
        level: faults.length || pct >= 90 ? 'crit' : (pct >= 75 ? 'warn' : 'good') };
    }

    if (sm.maxTempC != null) {
      const c = sm.maxTempC;
      // rlEnvMonState: normal(1), warning(2), critical(3), shutdown(4),
      // notPresent(5), notFunctioning(6). An empty bay is not a fault.
      const sick = (rows, k) => (rows || []).filter((r) => {
        const c = r[k] || {};
        const v = c.value !== undefined ? Number(c.value) : NaN;
        return [2, 3, 4, 6].includes(v) || /warning|critical|shutdown|notFunctioning/i.test(String(c.display || ''));
      }).length;
      const fanBad = sick(h.fans, 'rlEnvMonFanState');
      const psuBad = sick(h.psus, 'rlEnvMonSupplyState');
      const led = String(dv(h.scalars && h.scalars.rlEnvSystemLed) || '');
      let note = (h.fans || []).length || (h.psus || []).length ? 'Fans and power OK' : '';
      let ok = true;
      if (fanBad || psuBad) {
        ok = false;
        note = [fanBad ? fanBad + (fanBad === 1 ? ' fan' : ' fans') : '', psuBad ? psuBad + (psuBad === 1 ? ' power supply' : ' power supplies') : '']
          .filter(Boolean).join(' and ') + ' not OK';
      } else if (/amber|red/i.test(led)) {
        ok = false; note = 'The status light is ' + led.replace(/\(\d+\)/, '').toLowerCase();
      }
      out.temp = { c, note, ok,
        level: c >= 80 || !ok ? 'crit' : (c >= 65 ? 'warn' : 'good') };
    }

    const cpu = n('rlCpuUtilDuringLastMinute') ?? n('rlCpuUtilDuringLast5Minutes');
    if (cpu !== null) {
      const pps = sm.cpuInputPps;
      const busy = pps != null && pps >= 5000;
      out.cpu = { pct: cpu,
        note: n('rlCpuUtilDuringLastMinute') !== null ? '1 min average' : '5 min average',
        level: cpu >= 80 || (pps != null && pps >= 20000) ? 'crit' : (cpu >= 60 || busy ? 'warn' : 'good') };
      if (busy) out.cpu.note += ', ' + groupNum(pps) + ' packets a second';
    }

    if (sm.stpIsRoot !== null && sm.stpIsRoot !== undefined) {
      const since = n('dot1dStpTimeSinceTopologyChange');
      const changes = n('dot1dStpTopChanges');
      const recent = since !== null && changes ? since / 100 < 300 : false;
      const settled = recent ? 'changed ' + durWords(Math.round(since / 100)) + ' ago' : 'stable';
      let via = '';
      if (!sm.stpIsRoot) {
        const rp = h.scalars.dot1dStpRootPort;
        const name = rp ? String(rp.display || rp.value || '') : '';
        if (name && !/^0$|none/i.test(name)) via = 'Root via ' + (lagOfName(h, name) || name) + ', ';
      }
      out.stp = { word: sm.stpIsRoot ? 'Root' : 'Not root',
        note: via + settled,
        level: recent ? 'warn' : 'good' };
      if (!via) out.stp.note = settled.charAt(0).toUpperCase() + settled.slice(1);
    }

    if (sm.flashFreePct != null) {
      const pct = Math.round(sm.flashFreePct);
      const free = scv('rlFileFreeSizeOfFlash'), total = scv('rlFileTotalSizeOfFlash');
      let note = '';
      if (total) {
        const a = fmtBytes(free), b = fmtBytes(total);
        const unit = (x) => x.replace(/^[\d.]+\s*/, '');
        note = unit(a) === unit(b) ? a.replace(/\s*\S+$/, '') + ' of ' + b : a + ' of ' + b;
      }
      out.flash = { pct, note, level: pct < 10 ? 'crit' : (pct < 25 ? 'warn' : 'good') };
    }

    const clock = n('rlClockStatus');
    if (clock !== null) {
      const sntpOn = n('rlSntpUnicastAdminState') === 1;
      const ago = n('rlSntpTimeSinceLastSync');
      let note;
      if (clock === 3) note = 'SNTP' + (ago !== null ? ', ' + agoWords(ago) : '');
      else if (sntpOn) note = 'SNTP is on, not synchronized yet';
      else note = 'SNTP is off';
      out.clock = { word: CLOCK_TILE_WORDS[clock] || 'Unknown', note,
        level: clock === 1 || (sntpOn && clock !== 3) ? 'warn' : 'good' };
    }
    return out;
  }

  /** "Po1" when the interface name or number is a port channel's, else null. */
  function lagOfName(h, name) {
    const m = /^(?:po|port-?channel)\s*(\d+)$/i.exec(String(name).trim());
    return m ? 'Po' + m[1] : null;
  }

  /**
   * The ports on the box, in the blocks they sit in: named unit/slot/port
   * (gi1/0/12, te1/0/1). The interface list also holds loopbacks, tunnels
   * and the out-of-band port, which have no place on the face. Copper
   * families that reuse numbers keep their own blocks; the fibre cages are
   * the last block. Used by the Front panel and the port picker.
   */
  function facePorts(D) {
    const dv = cellValue;
    const ON_FACE = /^[a-z]+\d+\/\d+\/\d+$/i;
    const onFace = D.ports.filter((r) => ON_FACE.test(String(dv(r.rlifPresentName) || '')));
    const ports = onFace.length ? onFace : D.ports;
    const nameOf = (r) => String(dv(r.rlifPresentName) || r.index);
    const byNum = (a, b) => portNumber(nameOf(a)) - portNumber(nameOf(b));
    const copper = ports.filter((r) => !isFibre(nameOf(r))).sort(byNum);
    const fibre = ports.filter((r) => isFibre(nameOf(r))).sort(byNum);
    const nums = copper.map((r) => portNumber(nameOf(r)));
    const blocks = new Set(nums).size === nums.length ? [copper] :
      [...new Set(copper.map((r) => portFamily(nameOf(r))))].map((f) => copper.filter((r) => portFamily(nameOf(r)) === f));
    if (fibre.length) blocks.push(fibre);
    return { ports: [].concat(...blocks), blocks };
  }
  /** Where a port's button sits in its block: copper odd numbers on top; fibre X1, X2 on top, X3, X4 below. */
  function placeOnFace(b, name, list, r) {
    if (isFibre(name)) {
      const i = list.indexOf(r), half = Math.ceil(list.length / 2);
      b.style.gridRow = i < half ? '1' : '2';
      b.style.gridColumn = String((i % half) + 1);
    } else {
      b.style.gridRow = portNumber(name) % 2 ? '1' : '2';
    }
  }

  /**
   * Every port drawn as it sits on the switch: odd numbers on the top row,
   * even below, the copper ports in one run and the fibre cages (X1...) in
   * another. A click shows what is on the port in a strip under it, with a
   * way into its settings. It uses only what the collection already read,
   * so it costs no SNMP.
   */
  function paintFrontPanel(s, body) {
    const dv = cellValue;
    const h = s.health;
    clear(body);
    const D = derivePorts(s, h);
    const { ports, blocks } = facePorts(D);
    const nameOf = (r) => String(dv(r.rlifPresentName) || r.index);

    let upCount = 0, faults = 0;
    const picked = { r: null, poe: null, st: null };
    const face = el('div', 'fp-face');
    for (const list of blocks) {
      const block = el('div', 'fp-block');
      for (const r of list) {
        const name = nameOf(r);
        const poe = D.poeByPort.get(name);
        const st = frontPortState(r, poe);
        if (st.up) upCount += 1;
        if (st.fault) faults += 1;
        const uplink = D.uplinks.get(name) || D.uplinks.get(String(r.index)) || null;
        const isPick = String(s.fpPick) === String(r.index);
        if (isPick) Object.assign(picked, { r, poe, st, uplink });
        const b = el('button', 'fp-port ' + st.cls + (uplink ? ' uplink' : ''), faceLabel(name));
        b.type = 'button';
        b.setAttribute('aria-pressed', isPick ? 'true' : 'false');
        const tip = [name, st.word].concat(st.fault ? ['PoE fault'] : []).concat(uplink ? ['Faces ' + uplink] : []);
        b.title = tip.join(', ');
        b.setAttribute('aria-label', tip.join(', '));
        placeOnFace(b, name, list, r);
        b.addEventListener('click', (e) => {
          e.stopPropagation();
          s.fpPick = isPick ? null : r.index;
          paintFrontPanel(s, body);
        });
        block.appendChild(b);
      }
      face.appendChild(block);
    }
    // What the ports that face other switches face, beside the face.
    const notes = el('div', 'fp-notes');
    for (const r of ports) {
      const up = D.uplinks.get(nameOf(r)) || D.uplinks.get(String(r.index));
      if (!up || notes.children.length >= 3) continue;
      const line = el('span');
      line.appendChild(el('span', 'mono', faceLabel(nameOf(r))));
      line.appendChild(document.createTextNode(' faces ' + up));
      notes.appendChild(line);
    }
    if (notes.children.length) face.appendChild(notes);
    body.appendChild(face);

    if (picked.r) body.appendChild(frontPick(s, D, picked, body));
    else body.appendChild(el('div', 'card-sub fp-hint', 'Select a port to see what is plugged in and open its settings.' +
      (faults ? ' ' + faults + (faults === 1 ? ' port has' : ' ports have') + ' a PoE fault.' : '')));

    // The count and the legend sit in the card's header, as drawn.
    const head = body.parentNode && body.parentNode.querySelector('.panel-head');
    if (head) {
      const old = head.querySelector('.head-extra');
      if (old) old.remove();
      const extra = el('span', 'head-extra');
      extra.appendChild(el('span', 'fp-count', upCount + ' of ' + ports.length + ' ports up'));
      const legend = el('span', 'fp-legend');
      for (const [cls, word] of [['up', 'Link up'], ['', 'No link'], ['up poe', 'Powering a device'], ['fault', 'Fault'], ['shut', 'Shut down'], ['uplink', 'Faces another switch']]) {
        const item = el('span', 'leg');
        item.appendChild(el('span', 'fp-port ' + cls));
        item.appendChild(el('span', null, word));
        legend.appendChild(item);
      }
      extra.appendChild(legend);
      head.insertBefore(extra, head.querySelector('.panel-act'));
    }
  }

  /** The strip under the face for the selected port: what is on it, and a way in. */
  function frontPick(s, D, picked, body) {
    const dv = cellValue;
    const r = picked.r;
    const detail = portDetail(D, r, picked.poe);
    const strip = el('div', 'fp-pick');
    const what = el('div', 'fp-pick-what');
    what.appendChild(el('strong', 'mono', String(dv(r.rlifPresentName) || r.index)));
    const plugged = [dv(r.rlifPresentAlias), dv(r.rlifPresentDescr)].find((x) => x && String(x).trim()) ||
      (picked.uplink ? 'Faces ' + picked.uplink : (picked.st.up ? 'Something is plugged in' : 'Nothing plugged in'));
    what.appendChild(el('span', null, String(plugged) +
      (picked.st.fault ? ': the switch cut power to this port' : '')));
    strip.appendChild(what);
    const tags = el('div', 'fp-pick-tags');
    tags.appendChild(el('span', 'tag ' + (picked.st.up ? 'ok' : 'off'), picked.st.word));
    const sw = detail.sw || {};
    if (sw.l2l3 === 'L3') tags.appendChild(el('span', 'tag off', 'Routed'));
    else if (sw.mode === 'access' && sw.untagged && sw.untagged.length) tags.appendChild(el('span', 'tag off', 'Access ' + sw.untagged[0]));
    else if (sw.mode === 'trunk') tags.appendChild(el('span', 'tag off', 'Trunk'));
    if (picked.st.fault) tags.appendChild(el('span', 'tag crit', 'PoE fault'));
    else if (POE_ON.test(picked.st.poeStatus)) tags.appendChild(el('span', 'tag ok', 'PoE on'));
    strip.appendChild(tags);
    const acts = el('div', 'fp-pick-acts');
    const open = el('button', 'btn', 'Open its settings');
    open.type = 'button';
    open.addEventListener('click', (e) => { e.stopPropagation(); openPortDetail(s, detail); });
    const close = el('button', 'btn', 'Close');
    close.type = 'button';
    close.setAttribute('aria-label', 'Close port details');
    close.addEventListener('click', (e) => { e.stopPropagation(); s.fpPick = null; paintFrontPanel(s, body); });
    acts.appendChild(open);
    acts.appendChild(close);
    strip.appendChild(acts);
    return strip;
  }
