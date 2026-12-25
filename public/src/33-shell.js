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

  /** A time as the operator's clock shows it, hours and minutes, with the day when it is not today (eventTime). */
  const clockTime = (t) => eventTime(t, false, true);

  /** The state word a tab and the header both show: "OK", "1 fault", "2 warnings". */
  function stateWords(s) {
    if (s.reachable === false) return { sev: 'critical', text: 'Not answering' };
    if (!s.health) return { sev: '', text: '' };
    // The same judgement as the Health page's Checks card (checkRows), so the
    // tab, the header and "N need a look" always count the same things. Until
    // the list of checks is read, the switch's own findings stand in.
    const rows = checkRows(s);
    const levels = rows ? rows.map((r) => r.level).filter(Boolean)
      : liveAlerts(s).filter((x) => x.severity !== 'ok' && x.severity !== 'info').map((x) => (x.severity === 'critical' ? 'crit' : 'warn'));
    const crit = levels.filter((l) => l === 'crit').length;
    if (crit) return { sev: 'critical', text: crit + (crit === 1 ? ' fault' : ' faults') };
    if (levels.length) return { sev: 'warning', text: levels.length + (levels.length === 1 ? ' warning' : ' warnings') };
    return { sev: 'ok', text: 'OK' };
  }

  /**
   * The switch's tab says its state by colour: yellow with warnings, red
   * with faults or when it stops answering, plain when all is well. The
   * header beside it already says the words, so the tab does not repeat
   * them; they stay in the tab for a screen reader and in its tooltip.
   * The dot takes the same verdict, so it can never read green on a tab
   * that is yellow.
   */
  function paintTabState(s, st) {
    if (!s.tab) return;
    s.tab.classList.toggle('sev-warning', st.sev === 'warning');
    s.tab.classList.toggle('sev-critical', st.sev === 'critical');
    if (s.tabState) {
      s.tabState.textContent = st.text;
      s.tabState.className = 'tab-state' + (st.sev ? ' ' + st.sev : '');
    }
    s.tab.title = st.text && st.sev !== 'ok' ? st.text : '';
    if (s.dot && st.sev) s.dot.className = 'tab-dot ' + st.sev;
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
    // A tab that is not a switch yet has nothing to read.
    if (s.refreshBtn) s.refreshBtn.style.display = s.target ? '' : 'none';
    if (s.healthStatus) s.healthStatus.style.display = s.target ? '' : 'none';
    s.shState.style.display = st.text ? '' : 'none';
    paintTabState(s, st);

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
      // A stack: how many units, and which one is in charge.
      const units = h.stackUnits || [];
      if (units.length > 1) {
        const active = units.find((u) => cellValue(u.role) === 'Active');
        fact('Stack', units.length + ' units' + (active ? ', unit ' + cellValue(active.unit) + ' active' : ''));
      }
      fact('Address', s.host);
      const chassis = (h.inventory || []).find((r) => /chassis/i.test((r.entPhysicalClass && r.entPhysicalClass.display) || ''));
      const fw = chassis && chassis.entPhysicalSoftwareRev &&
        (chassis.entPhysicalSoftwareRev.display !== undefined ? chassis.entPhysicalSoftwareRev.display : chassis.entPhysicalSoftwareRev.value);
      fact('Firmware', fw);
      // System Summary's Base MAC Address: the bridge's own address.
      fact('Base MAC address', scalarText(s, 'dot1dBaseBridgeAddress'));
      // System Summary's System Object ID: the model's identifier.
      fact('System object ID', scalarText(s, 'sysObjectID'));
      fact('Up for', scalarText(s, 'sysUpTime'));
      fact('Location', scalarText(s, 'sysLocation'));
    } else if (s.host) {
      fact('Address', s.host);
    }
  }

  /**
   * The unsaved-changes bar: running differs from startup. One place on
   * every page that says so, with the same compare and the same save as the
   * Details panel and Maintenance (openConfigDiff, syncConfigs).
   */
  function paintUnsavedBar(s) {
    if (!s.unsavedBar) return;
    // Not on Unsaved changes itself: that page is the review and has its own Save.
    const show = !!s.health && switchSaysUnsaved(s) && s.reachable !== false && pageKey(s) !== 'config';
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
    // Every 30-second check comes through here: the app may have recorded
    // something since the open list was drawn.
    if (s.panels && s.panels.some((p) => (p.key === 'events' || p.key === 'recent') && p._body && p._body.isConnected)) followAppEvents(s);
  }

  function initShell(s) {
    if (s.unsavedReview) s.unsavedReview.addEventListener('click', () => showPage(s, 'config'));
    if (s.unsavedSave) {
      withConfirm(s.unsavedSave, () => syncConfigs(s), { danger: true });
    }
    if (s.staleRetry) s.staleRetry.addEventListener('click', () => refreshAll(s));
    if (s.shEdit) s.shEdit.addEventListener('click', () => editSysIdentity(s));
    // The state tag ("1 warning") opens what it counts: the checks on Health.
    if (s.shState) s.shState.addEventListener('click', () => openChecks(s));
  }

  /** Health, at the Checks card: where a warning or fault is explained. */
  function openChecks(s) {
    showPage(s, 'home');
    setTimeout(() => {
      const card = document.getElementById('card-b_checks');
      if (!card) return;
      card.scrollIntoView({ block: 'start' });
      const first = card.querySelector('button');
      if (first) first.focus({ preventScroll: true });
    }, 50);
  }

  /**
   * A name, location or contact the switch just accepted, shown at once: the
   * plate and the tab read them from the last collection, which a write does
   * not re-run. `values` is { sysName, sysLocation, sysContact }, any of them.
   */
  function adoptIdentity(s, values) {
    const sc = s.health && s.health.scalars;
    if (!sc) return;
    for (const k of Object.keys(values)) {
      sc[k] = Object.assign({}, sc[k], { value: values[k], display: values[k] });
    }
    if (values.sysName !== undefined) {
      s.sysName = String(values.sysName).trim();
      if (s.label) s.label.textContent = s.sysName || s.host;
    }
    paintShell(s);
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

  // Severity words a syslog message carries, as tag colours.
  const EV_TAG = { emerg: 'crit', alert: 'crit', crit: 'crit', critical: 'crit', err: 'crit', error: 'crit', warning: 'warn', warn: 'warn' };

  /** The last few messages the switch logged, from this app's receiver, and the app's own records (no SNMP): Health's Recent events card. */
  function paintRecentEvents(s, body, p) {
    if (p) {
      s._recentBody = body;
      const all = headBtn('All events', () => showPage(s, 'activity'));
      setHeadActions(p, all);
    }
    body = body || s._recentBody;
    if (!body || !body.isConnected) return;
    const fresh = s._recent && Date.now() - s._recent.at < 30000;
    if (!fresh && !s._recentLoading && s.host) {
      s._recentLoading = true;
      fetch('/api/syslog/messages', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ host: s.host, limit: 5 })
      }).then((r) => r.json()).then((b) => { s._recent = { at: Date.now(), list: (b && b.messages) || [] }; })
        .catch(() => { s._recent = { at: Date.now(), list: [], error: true }; })
        .then(() => { s._recentLoading = false; paintRecentEvents(s); });
    }
    followAppEvents(s);
    clear(body);
    const ours = s._appEvents || {};
    if (!s._recent || !ours.loaded) { body.appendChild(el('div', 'card-sub side-empty', 'Reading events…')); return; }
    const list = s._recent.list.map((m) => ({ at: m.at, severity: m.severityName, detail: m.message || m.mnemonic }))
      .concat(ours.rows).sort((a, b) => new Date(b.at) - new Date(a.at)).slice(0, 5);
    if (!list.length) {
      body.appendChild(el('div', 'card-sub side-empty', s._recent.error || ours.error
        ? 'Could not read the event log.' : 'Nothing logged yet.'));
      return;
    }
    for (const m of list) {
      const row = el('div', 'ev');
      row.appendChild(el('span', 'ev-time', clockTime(m.at)));
      const sev = String(m.severity || 'info');
      row.appendChild(el('span', 'tag ' + (EV_TAG[sev.toLowerCase()] || 'off'), sev.charAt(0).toUpperCase() + sev.slice(1)));
      row.appendChild(el('span', 'ev-text', m.detail || ''));
      body.appendChild(row);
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
  /** Whether a PoE detection status is a real fault: only on a port with no link (see frontPortState). */
  function poeFaultAt(poeStatus, linkUp) {
    return !linkUp && !!poeStatus && POE_FAULT.test(String(poeStatus));
  }

  /** A port's PoE state in words, by the same rule: a "fault" with a link is a device that takes no power. */
  function poeStatusWords(detection, linkUp) {
    if (detection && POE_FAULT.test(String(detection)) && linkUp) return 'no power drawn: the device on it takes none';
    return POE_WORDS[detection] || detection || 'unknown';
  }

  /** Whether the port with this ifIndex has a link, from the last collection. */
  function portLinkUp(s, ifx) {
    const r = ((s.health && s.health.interfaces) || []).find((i) => String(i.index) === String(ifx));
    return !!r && /^up/i.test(String(cellValue(r.rlifPresentOperStatus) || ''));
  }

  function frontPortState(r, poe) {
    const dv = cellValue;
    const admin = String(dv(r.rlifPresentAdminStatus) || '');
    const oper = String(dv(r.rlifPresentOperStatus) || '');
    const poeStatus = poe ? String(dv(poe.pethPsePortDetectionStatus) || '') : '';
    const up = /^up/i.test(oper);
    if (/down|disabled/i.test(admin)) return { cls: 'shut', word: 'Shut down', up: false, poeStatus };
    // A PoE "fault" counts only on a port with no link: a device that takes no
    // power (a PC, a printer) linked up on a PoE port reads as fault too.
    // That is the server's rule (health.js buildAlerts, from gi1/0/3 on the
    // C1300-24MGP-4X), so the front panel, the PoE reading and the PoE port
    // faults check all agree.
    if (poeFaultAt(poeStatus, up)) return { cls: 'fault', word: 'No link', fault: true, up, poeStatus };
    if (up) return { cls: 'up' + (POE_ON.test(poeStatus) ? ' poe' : ''), word: 'Up', up: true, poeStatus };
    return { cls: '', word: 'No link', up: false, poeStatus };
  }

  // rlClockStatus: where the switch's time came from.
  const CLOCK_TILE_WORDS = { 1: 'Not set', 2: 'Set by hand', 3: 'In sync', 4: 'From its own clock', 5: 'Set at start-up' };

  /**
   * What the six Health tiles say, from the last collection: PoE power,
   * Temperature, CPU, CPU input rate, Flash free and Clock. Each is the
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
      out.cpu = { pct: cpu,
        note: n('rlCpuUtilDuringLastMinute') !== null ? '1 min average' : '5 min average',
        level: cpu >= 80 ? 'crit' : (cpu >= 60 ? 'warn' : 'good') };
    }

    // Packets a second the CPU is handling: bursts are what hurt a control
    // plane, so the peak over the last 5 minutes sits under the rate now.
    if (sm.cpuInputPps != null) {
      const latest = latestOf(s.history, 'cpuPps');
      const now = latest === null ? Number(sm.cpuInputPps) || 0 : latest;
      const since = Date.now() - 5 * 60 * 1000;
      let peak = null;
      for (const x of s.history || []) {
        if (x.t >= since && Number.isFinite(x.cpuPps) && (peak === null || x.cpuPps > peak)) peak = x.cpuPps;
      }
      const off = sm.cpuInputEnabled === false;
      out.pps = { now,
        note: off ? 'Rate counting is off on the switch'
          : (peak !== null && peak > now ? 'Peak ' + groupNum(peak) + ' over 5 min' : 'Packets a second'),
        level: off ? 'good' : (now >= 20000 ? 'crit' : (now >= 5000 ? 'warn' : 'good')) };
    }

    if (sm.flashFreePct != null) {
      const pct = Math.round(sm.flashFreePct);
      const free = scv('rlFileFreeSizeOfFlash'), total = scv('rlFileTotalSizeOfFlash');
      let note = '';
      if (total) {
        const a = fmtKB(free), b = fmtKB(total);
        const unit = (x) => x.replace(/^[\d.]+\s*/, '');
        note = unit(a) === unit(b) ? a.replace(/\s*\S+$/, '') + ' of ' + b : a + ' of ' + b;
      }
      // One threshold, the Flash check's ("More than 10% left", internal/checks):
      // the tile is never yellow while Health says all is well.
      out.flash = { pct, note, level: pct < 10 ? 'warn' : 'good' };   // internal/health flashFreeWarn
    }

    const clock = n('rlClockStatus');
    if (clock !== null) {
      const sntpOn = n('rlSntpUnicastAdminState') === 1;
      const ago = n('rlSntpTimeSinceLastSync');
      let note;
      if (clock === 3) note = 'SNTP' + (ago ? ', ' + agoWords(ago) : '');
      else if (sntpOn) note = 'SNTP is on but has not synchronized yet';
      else note = 'SNTP is off';
      out.clock = { word: CLOCK_TILE_WORDS[clock] || 'Unknown', note,
        level: clock === 1 || (sntpOn && clock !== 3) ? 'warn' : 'good' };
    }
    return out;
  }


  /** The stack unit in a port's name: gi2/0/12 is 2; 0 when it names none. */
  const portUnit = (name) => { const m = String(name).match(/^[a-z]+(\d+)\/\d+\/\d+$/i); return m ? Number(m[1]) : 0; };

  /**
   * The ports on the box, in the blocks they sit in: named unit/slot/port
   * (gi1/0/12, te1/0/1). The interface list also holds loopbacks, tunnels
   * and the out-of-band port, which have no place on the face. Copper
   * families that reuse numbers keep their own blocks; the fibre cages are
   * the last block. A stack has one face per unit (units: [{ unit, blocks }],
   * in unit order), since every unit numbers its ports from 1 again
   * (gi1/0/1 and gi2/0/1); ports and blocks list them all, unit by unit.
   * Used by the Front panel and the port picker.
   */
  function facePorts(D) {
    const dv = cellValue;
    const ON_FACE = /^[a-z]+\d+\/\d+\/\d+$/i;
    const onFace = D.ports.filter((r) => ON_FACE.test(String(dv(r.rlifPresentName) || '')));
    const all = onFace.length ? onFace : D.ports;
    const nameOf = (r) => String(dv(r.rlifPresentName) || r.index);
    const byNum = (a, b) => portNumber(nameOf(a)) - portNumber(nameOf(b));
    const unitNums = [...new Set(all.map((r) => portUnit(nameOf(r))))].sort((a, b) => a - b);
    const units = unitNums.map((unit) => {
      const ports = all.filter((r) => portUnit(nameOf(r)) === unit);
      const copper = ports.filter((r) => !isFibre(nameOf(r))).sort(byNum);
      const fibre = ports.filter((r) => isFibre(nameOf(r))).sort(byNum);
      const nums = copper.map((r) => portNumber(nameOf(r)));
      const blocks = new Set(nums).size === nums.length ? [copper] :
        [...new Set(copper.map((r) => portFamily(nameOf(r))))].map((f) => copper.filter((r) => portFamily(nameOf(r)) === f));
      if (fibre.length) blocks.push(fibre);
      return { unit, blocks: blocks.filter((b) => b.length) };
    });
    const blocks = [].concat(...units.map((u) => u.blocks));
    return { ports: [].concat(...blocks), blocks, units };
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
   * A front-panel port button's classes, the same on Health and on Ports, so
   * a port looks the same wherever the face is drawn (faceLegend explains them).
   */
  function faceClass(st, uplink) {
    return 'fp-port ' + st.cls + (uplink ? ' uplink' : '');
  }
  /** The key to faceClass, for every place the face is drawn. */
  function faceLegend() {
    const legend = el('span', 'fp-legend');
    for (const [cls, word] of [['up', 'Link up'], ['', 'No link'], ['up poe', 'Powering a device'], ['fault', 'Fault'], ['shut', 'Shut down'], ['uplink', 'Faces another switch']]) {
      const item = el('span', 'leg');
      item.appendChild(el('span', 'fp-port ' + cls));
      item.appendChild(el('span', null, word));
      legend.appendChild(item);
    }
    return legend;
  }

  /**
   * Every port drawn as it sits on the switch: odd numbers on the top row,
   * even below, the copper ports in one run and the fibre cages (X1...) in
   * another. A click opens the port's popout straight away. It uses only
   * what the collection already read, so it costs no SNMP.
   */
  function paintFrontPanel(s, body) {
    const dv = cellValue;
    const h = s.health;
    clear(body);
    const D = derivePorts(s, h);
    const { ports, blocks, units } = facePorts(D);
    const nameOf = (r) => String(dv(r.rlifPresentName) || r.index);

    let upCount = 0, faults = 0;
    // A stack draws one face per unit, under the unit's number and role.
    const stacked = units.length > 1;
    const roles = new Map(((h.stackUnits) || []).map((u) => [String(u.index), String(dv(u.role) || '')]));
    let face = el('div', 'fp-face');
    let unitAt = -1;
    for (const list of blocks) {
      const unit = list.length ? portUnit(nameOf(list[0])) : 0;
      if (stacked && unit !== unitAt) {
        if (unitAt !== -1) body.appendChild(face);
        unitAt = unit;
        const title = el('div', 'section-title', 'Unit ' + unit);
        if (roles.get(String(unit))) title.appendChild(el('span', 'st-note', roles.get(String(unit))));
        body.appendChild(title);
        face = el('div', 'fp-face');
      }
      const block = el('div', 'fp-block');
      for (const r of list) {
        const name = nameOf(r);
        const poe = D.poeByPort.get(name);
        const st = frontPortState(r, poe);
        if (st.up) upCount += 1;
        if (st.fault) faults += 1;
        const uplink = D.uplinks.get(name) || D.uplinks.get(String(r.index)) || null;
        const b = el('button', faceClass(st, uplink), faceLabel(name));
        b.type = 'button';
        b.setAttribute('aria-haspopup', 'dialog');
        const tip = [name, st.word].concat(st.fault ? ['PoE fault'] : []).concat(uplink ? ['Faces ' + uplink] : []);
        b.title = tip.join(', ');
        b.setAttribute('aria-label', tip.join(', '));
        placeOnFace(b, name, list, r);
        b.addEventListener('click', (e) => {
          e.stopPropagation();
          openPortDetail(s, portDetail(D, r, poe));
        });
        block.appendChild(b);
      }
      face.appendChild(block);
    }
    body.appendChild(face);

    // The count and the legend sit in the card's header, as drawn.
    const head = body.parentNode && body.parentNode.querySelector('.panel-head');
    if (head) {
      const old = head.querySelector('.head-extra');
      if (old) old.remove();
      const extra = el('span', 'head-extra');
      extra.appendChild(el('span', 'fp-count', upCount + ' of ' + ports.length + ' ports up' +
        (faults ? ', ' + faults + ' with a PoE fault' : '')));
      extra.appendChild(faceLegend());
      head.insertBefore(extra, head.querySelector('.panel-act'));
    }
  }

