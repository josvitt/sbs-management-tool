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
      const b = el('button', 'rail-item' + (g.key === s.cfgSection ? ' on' : ''), g.title);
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
    }
  }

  // ---------- Front panel ----------

  /** The trailing number of a port's name: gi1/0/12 is 12. */
  const portNumber = (name) => { const m = String(name).match(/(\d+)\s*$/); return m ? Number(m[1]) : 0; };
  /** The port's family (gi, te, ...), which the front panel groups by. */
  const portFamily = (name) => String(name).replace(/\d+(\/\d+)*\s*$/, '').toLowerCase() || 'port';

  const POE_ON = /deliveringPower/i;
  const POE_FAULT = /fault|denied|otherFault|test/i;

  /** One port's look on the front panel, from the same reading the Interfaces table uses. */
  function frontPortState(r, poe) {
    const dv = cellValue;
    const admin = String(dv(r.rlifPresentAdminStatus) || '');
    const oper = String(dv(r.rlifPresentOperStatus) || '');
    const poeStatus = poe ? String(dv(poe.pethPsePortDetectionStatus) || '') : '';
    if (/down|disabled/i.test(admin)) return { cls: 'shut', word: 'Shut down', poeStatus };
    if (poeStatus && POE_FAULT.test(poeStatus)) return { cls: 'fault', word: 'PoE fault', poeStatus };
    if (/^up/i.test(oper)) return { cls: 'up' + (POE_ON.test(poeStatus) ? ' poe' : ''), word: POE_ON.test(poeStatus) ? 'Up, powering a device' : 'Up', poeStatus };
    return { cls: '', word: 'Down', poeStatus };
  }

  /**
   * Every port drawn as it sits on the switch: odd numbers on the top row,
   * even below, a block per port family. Coloured by state; a click opens
   * the port's settings, exactly as a click on its Interfaces row does.
   * It uses only what the collection already read, so it costs no SNMP.
   */
  function paintFrontPanel(s, body) {
    const dv = cellValue;
    const h = s.health;
    clear(body);
    const D = derivePorts(s, h);
    // Only the ports on the box: named unit/slot/port (gi1/0/12, te1/0/1).
    // The interface list also holds loopbacks, tunnels and the out-of-band
    // port, which have no place on the face.
    const ON_FACE = /^[a-z]+\d+\/\d+\/\d+$/i;
    const onFace = D.ports.filter((r) => ON_FACE.test(String(dv(r.rlifPresentName) || '')));
    const families = new Map();
    for (const r of (onFace.length ? onFace : D.ports)) {
      const name = String(dv(r.rlifPresentName) || r.index);
      const fam = portFamily(name);
      if (!families.has(fam)) families.set(fam, []);
      families.get(fam).push(r);
    }
    const face = el('div', 'fp-face');
    let faults = 0;
    for (const [, list] of families) {
      list.sort((a, b) => portNumber(dv(a.rlifPresentName)) - portNumber(dv(b.rlifPresentName)));
      const block = el('div', 'fp-block');
      for (const r of list) {
        const name = String(dv(r.rlifPresentName) || r.index);
        const poe = D.poeByPort.get(name);
        const st = frontPortState(r, poe);
        if (/fault/.test(st.cls)) faults += 1;
        const uplink = D.uplinks.get(name) || D.uplinks.get(String(r.index)) || null;
        const b = el('button', 'fp-port ' + st.cls + (uplink ? ' uplink' : ''), String(portNumber(name) || name));
        b.type = 'button';
        const speed = dv(r.rlifPresentHighSpeed);
        const tip = [name, st.word]
          .concat(speed && /^up/i.test(String(dv(r.rlifPresentOperStatus) || '')) ? [speed + ' Mb/s'] : [])
          .concat(uplink ? ['Faces ' + uplink] : []);
        b.title = tip.join('\n');
        b.setAttribute('aria-label', tip.join(', '));
        const n = portNumber(name);
        b.style.gridRow = n % 2 ? '1' : '2';
        b.addEventListener('click', (e) => { e.stopPropagation(); openPortDetail(s, portDetail(D, r, poe)); });
        block.appendChild(b);
      }
      face.appendChild(block);
    }
    body.appendChild(face);

    const legend = el('div', 'fp-legend');
    for (const [cls, word] of [['up', 'Up'], ['', 'Down'], ['up poe', 'Powering a device'], ['shut', 'Shut down'], ['fault', 'Fault'], ['uplink', 'Faces another switch']]) {
      const item = el('span', 'leg');
      item.appendChild(el('span', 'fp-port ' + cls));
      item.appendChild(el('span', null, word));
      legend.appendChild(item);
    }
    body.appendChild(legend);
    body.appendChild(el('div', 'panel-note', 'Click a port for its settings and counters.' +
      (faults ? ' ' + faults + (faults === 1 ? ' port has' : ' ports have') + ' a PoE fault.' : '')));
  }
