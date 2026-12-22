  // =================================================================
  // 35-every-port.js: every port on the switch in one table, with a port
  // picker drawn like the front panel. Ports picked there or ticked in the
  // table can be changed together. Each page that shows it names one view
  // (BUILTIN `pages`): Port Settings, PoE, Port VLAN Membership and Port
  // Security, as the switch's own web page splits them. The Spanning tree
  // and QoS views are their pages' Ports cards (FEATURE_CARDS).
  // =================================================================

  // The views. `readers` are the settings readers (SERVER_PANELS) a view
  // needs; Status and VLANs come from the collection itself.
  const EP_VIEWS = [
    { key: 'status', label: 'Port Settings', change: 'Change settings', readers: [] },
    { key: 'vlans', label: 'VLANs', change: 'Change VLANs', readers: [] },
    { key: 'poe', label: 'PoE', change: 'Change PoE', readers: ['portfeatures'] },
    { key: 'security', label: 'Security', change: 'Change security', readers: ['portfeatures', 'security'] },
    { key: 'stp', label: 'Spanning tree', change: 'Change spanning tree', readers: ['stpsettings'] },
    { key: 'qos', label: 'QoS', change: 'Change QoS', readers: ['qos'] },
    // The per-port settings the switch's own web page has on a page of
    // their own: Storm Control Settings, LLDP Port Settings, UDLD Interface
    // Settings, Green Ethernet Port Settings and Telephony OUI Interface.
    { key: 'storm', label: 'Storm control', change: 'Change storm control', readers: ['portfeatures'] },
    { key: 'lldp', label: 'LLDP', change: 'Change LLDP', readers: ['portfeatures'] },
    { key: 'udld', label: 'UDLD', change: 'Change UDLD', readers: ['portfeatures'] },
    { key: 'green', label: 'Green Ethernet', change: 'Change Green Ethernet', readers: ['portfeatures'] },
    { key: 'oui', label: 'Telephony OUI', change: 'Change Telephony OUI', readers: [] }
  ];
  // The view the card shows: the one its page names (BUILTIN `pages`).
  const epView = (s) => { const spec = pageSpecOf(s, 'everyport'); return EP_VIEWS.find((v) => v.key === (spec && spec.view)) || EP_VIEWS[0]; };

  /** A link speed in Mb/s (a number, or the collection's cell) as the tables say it: "1 Gb/s", "100 Mb/s". */
  function speedWords(mbps) {
    const raw = mbps && typeof mbps === 'object' ? (mbps.value != null ? mbps.value : mbps.display) : mbps;
    const n = Number(String(raw == null ? '' : raw).replace(/[,\s]|mbps/gi, ''));
    if (!Number.isFinite(n) || n <= 0) return '\u2014';
    return n >= 1000 ? (n / 1000) + ' Gb/s' : n + ' Mb/s';
  }

  // The 802.1X port control as words (dot1xAuthAuthControlledPortControl).
  const D1X_CONTROL_WORDS = { 'force-unauthorized': 'Never allow', forceUnauthorized: 'Never allow', auto: 'Ask', 'force-authorized': 'Off', forceAuthorized: 'Off' };

  /**
   * The port channel each member port is in: ifIndex -> the channel's name
   * ("Po1"). A member's actor key names its aggregator's ifIndex; a key of
   * 0 or the port's own ifIndex means no channel.
   */
  function lagOfPorts(h) {
    const dv = cellValue;
    const out = new Map();
    const names = new Map((h.interfaces || []).map((r) => [String(r.index), String(dv(r.rlifPresentName) || '')]));
    for (const r of h.lagPortKey || []) {
      const k = String(dv(r.dot3adAggPortActorAdminKey) || '').replace(/[,\s]/g, '');
      if (!k || k === '0' || k === String(r.index) || !names.get(k)) continue;
      out.set(String(r.index), names.get(k));
    }
    return out;
  }

  // A port channel's ifIndex: LAG 1 is 1000. The switch has other
  // interfaces above 1000 (1800 and up) that are not LAGs.
  const isLagIfx = (i) => Number(i) >= 1000 && Number(i) < 1100;

  /**
   * Every port channel the switch has, used or not: LAG 1 (1000) on for
   * rlDot3adAggNumOfTrunks of them, and any it lists. The switch's own pages
   * offer them all, so a channel can be set up before it has members.
   */
  function lagIfxs(s) {
    const h = s.health || {};
    const out = new Set((h.interfaces || []).map((r) => Number(r.index)).filter(isLagIfx));
    const n = parseInt(cellValue(h.scalars && h.scalars.rlDot3adAggNumOfTrunks), 10);
    if (n > 0 && n <= 100) for (let i = 0; i < n; i++) out.add(1000 + i);
    return Array.from(out).sort((a, b) => a - b);
  }

  /**
   * The interfaces the switch lists below 2000 (front ports and the like),
   * with every port channel (lagIfxs) in place of only the listed ones.
   */
  function portLagIfxs(s) {
    const own = ((s.health && s.health.interfaces) || []).map((r) => Number(r.index)).filter((i) => i > 0 && i < 2000 && !isLagIfx(i));
    return own.concat(lagIfxs(s)).sort((a, b) => a - b);
  }

  /**
   * The front-panel ports, then every port channel, as picker options: the
   * interfaces a page offers where the switch's own web page says "Port"
   * or "LAG".
   */
  function portLagOptions(s) {
    const ports = ((s.health && s.health.interfaces) || []).map((r) => Number(r.index)).filter((i) => i > 0 && i < 1000);
    return ports.concat(lagIfxs(s)).sort((a, b) => a - b).map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  /** What a port looks like to every view: its row, name, state and settings rows from each reader. */
  function epPorts(s) {
    const dv = cellValue;
    const h = s.health;
    const D = derivePorts(s, h);
    const face = facePorts(D);
    const pf = (s._ports && s._ports.data && !s._ports.data.error) ? s._ports.data : null;
    const stp = (s._stpSet && s._stpSet.data && !s._stpSet.data.error) ? s._stpSet.data : null;
    const sec = (s._secSet && s._secSet.data && !s._secSet.data.error) ? s._secSet.data : null;
    const qos = (s._qosSet && s._qosSet.data && !s._qosSet.data.error) ? s._qosSet.data : null;
    const lag = lagOfPorts(h);
    // One interface's settings from the readers, the same for a port and a
    // port channel.
    const settingsOf = (ifx) => ({
      stp: stp && (stp.ports || []).find((x) => x.ifIndex === ifx),
      trust: sec && { dhcp: (sec.dhcp && sec.dhcp.trusted || []).includes(ifx), arp: (sec.arp && sec.arp.trusted || []).includes(ifx) },
      qos: qos && (qos.ports || []).find((x) => x.ifIndex === ifx)
    });
    const list = face.ports.map((r) => {
      const ifx = Number(r.index);
      const name = String(dv(r.rlifPresentName) || r.index);
      const poe = D.poeByPort.get(name);
      return Object.assign({
        r, ifx, name, poe, lag: lag.get(String(r.index)) || null,
        st: frontPortState(r, poe),
        detail: portDetail(D, r, poe),
        uplink: D.uplinks.get(name) || D.uplinks.get(String(r.index)) || null,
        pf: pf && {
          poe: (pf.poe || []).find((x) => x.port === ifx) || null,
          lock: (pf.security || []).find((x) => x.ifIndex === ifx) || null,
          storm: (pf.storm || []).find((x) => x.ifIndex === ifx) || null,
          lldp: ((pf.lldp && pf.lldp.ports) || []).find((x) => x.port === ifx) || null,
          cdp: ((pf.cdp && pf.cdp.ports) || []).find((x) => x.ifIndex === ifx) || null,
          udld: ((pf.udld && pf.udld.ports) || []).find((x) => x.ifIndex === ifx) || null,
          green: ((pf.green && pf.green.ports) || []).find((x) => x.ifIndex === ifx) || null,
          eee: ((pf.eee && pf.eee.ports) || []).find((x) => x.ifIndex === ifx) || null
        },
        voice: (h.voicePorts || []).find((v) => String(v.index) === String(ifx)) || null
      }, settingsOf(ifx));
    });
    // The port channels, for the cards whose switch page offers a LAG as
    // well as a port (FEATURE_CARDS `lags`). A channel opens the same
    // popout its Port Channels row does.
    // Every channel, used or not; one the switch doesn't list has no row.
    const lags = lagIfxs(s).map((ifx) => {
      const r = (h.interfaces || []).find((x) => Number(x.index) === ifx) || { index: ifx };
      const name = portNameOf(s, ifx);
      return Object.assign({
        r, ifx, name, isLag: true, lag: null, poe: null,
        st: frontPortState(r, null),
        detail: buildChannelDetail(s, h, ifx, name),
        uplink: D.uplinks.get(name) || D.uplinks.get(String(ifx)) || null,
        pf: null, voice: null
      }, settingsOf(ifx));
    });
    return { D, face, list, lags, ready: { portfeatures: !!pf, stpsettings: !!stp, security: !!sec, qos: !!qos } };
  }

  /**
   * What is plugged into a port, in a few words. linkShown: the table has a
   * Link column already, so a bare "something is / nothing is" would only
   * repeat it and the cell stays empty.
   */
  function pluggedWords(x, linkShown) {
    const dv = cellValue;
    // The description an admin gave the port says it best; the interface's
    // own descr is only its long name ("GigabitEthernet1/0/1").
    const said = String(dv(x.r.rlifPresentAlias) || '').trim();
    if (said) return said;
    if (x.uplink) return 'Faces ' + x.uplink;
    if (x.st.cls === 'shut') return 'Shut down by an admin';
    if (x.st.fault) return 'PoE fault: the switch cut power';
    if (linkShown) return '';
    return x.st.up ? 'Something is plugged in' : 'Nothing plugged in';
  }

  /** The VLAN a port is in, in words: "Access 10", "Trunk 998 + 3", "Routed". */
  function vlanWords(x) {
    const sw = x.detail.sw || {};
    if (sw.l2l3 === 'L3') return 'Routed';
    if (sw.mode === 'trunk') {
      const nat = (sw.untagged || [])[0];
      const more = (sw.tagged || []).filter((v) => String(v) !== String(nat)).length;
      return 'Trunk ' + (nat != null ? nat : '') + (more ? ' + ' + more : '');
    }
    if ((sw.untagged || []).length) return 'Access ' + sw.untagged[0];
    return sentenceCase(sw.mode || '') || '\u2014';
  }

  // The columns and cells of each view. A reader that has not answered yet
  // shows "Reading\u2026" rather than an empty cell.
  function epColumns(view) {
    return {
      status: ['Link', 'Speed', 'VLAN', 'Plugged in'],
      vlans: ['Mode', 'VLAN', 'Tagged VLANs'],
      poe: ['PoE', 'Drawing', 'Priority', 'Limit'],
      security: ['802.1X', 'Port lock', 'Action on violation', 'DHCP snooping', 'ARP inspection'],
      stp: ['STP', 'Edge port', 'Root guard', 'BPDU guard', 'BPDU handling', 'Port role', 'Path cost'],
      qos: ['QoS state (trust)', 'Ingress rate limit', 'Egress shaping rate'],
      storm: ['Unknown unicast', 'Multicast', 'Broadcast'],
      lldp: ['LLDP', 'LLDP sends', 'CDP'],
      udld: ['UDLD', 'Now'],
      green: ['Energy detect', 'Short reach', 'Energy saving (EEE)'],
      oui: ['Telephony OUI', 'QoS mode', 'In the voice VLAN now']
    }[view];
  }
  function epCells(s, view, x) {
    const dv = cellValue;
    const wait = { v: 'Reading\u2026' };
    const none = { v: '\u2014' };
    const sw = x.detail.sw || {};
    switch (view) {
      case 'status': return [
        { pill: x.st.up ? 'good' : (x.st.fault ? 'crit' : 'idle'), v: x.st.cls === 'shut' ? 'Shut down' : (x.st.up ? 'Up' : 'No link') },
        { v: x.st.up ? speedWords(x.r.rlifPresentHighSpeed) : '\u2014', mono: true },
        { v: vlanWords(x) },
        { v: pluggedWords(x, true) }];
      case 'vlans': return [
        { v: sw.l2l3 === 'L3' ? 'Routed' : sentenceCase(sw.mode || '') || '\u2014' },
        { v: sw.l2l3 === 'L3' ? '\u2014' : String((sw.untagged || [])[0] || '\u2014') },
        { v: sw.mode === 'trunk' ? rangeOf((sw.tagged || []).filter((v) => String(v) !== String((sw.untagged || [])[0]))) || 'None' : '\u2014' }];
      case 'poe': {
        if (!x.pf) return [wait, wait, wait, wait];
        const p = x.pf.poe;
        if (!p) return [{ v: 'No PoE' }, none, none, none];
        const fault = poeFaultAt(p.detection, x.st.up);
        return [
          { pill: !p.admin ? 'idle' : (fault ? 'crit' : (p.detection === 'deliveringPower' ? 'good' : 'idle')),
            v: !p.admin ? 'Off' : sentenceCase(poeStatusWords(p.detection, x.st.up)) },
          { v: p.powerMw ? watts(p.powerMw) : '\u2014' },
          { v: sentenceCase(p.priority || '') || '\u2014' },
          { v: p.limitMw ? watts(p.limitMw) : 'By class' }];
      }
      case 'security': {
        const d1 = x.detail.dot1x || {};
        const ctl = d1.control ? (D1X_CONTROL_WORDS[d1.control] || sentenceCase(d1.control)) : '\u2014';
        const lock = !x.pf ? wait : (x.pf.lock ? { pill: x.pf.lock.locked ? 'warn' : 'idle', v: x.pf.lock.locked ? 'Locked' : 'Off' } : none);
        const act = !x.pf ? wait : (x.pf.lock && x.pf.lock.locked ? { v: (LOCK_ACTION_WORDS[x.pf.lock.action] || '\u2014') + (x.pf.lock.trap ? ', trap' : '') } : none);
        return [
          { v: ctl + (d1.status ? ', ' + String(d1.status).toLowerCase() : '') },
          lock, act,
          !x.trust ? wait : { v: x.trust.dhcp ? 'Trusted' : 'Not trusted' },
          !x.trust ? wait : { v: x.trust.arp ? 'Trusted' : 'Not trusted' }];
      }
      case 'stp': {
        if (x.stp === null) return [wait, wait, wait, wait, wait, wait, wait];
        const r = x.stp;
        if (!r) return [{ v: 'Not in the tree' }, none, none, none, none, none, none];
        return [
          onOffCell(r.enabled !== false),
          { v: r.edge ? 'On' : (r.autoEdge ? 'Automatic' : 'Off') },
          onOffCell(!!r.rootGuard),
          onOffCell(!!r.bpduGuard),
          { v: STP_BPDU_WORDS[r.bpduHandling] || '\u2014' },
          { v: x.st.up ? sentenceCase(STP_ROLE_WORDS[r.role] || r.role || '') || '\u2014' : 'No link' },
          { v: r.cost == null ? '\u2014' : String(r.cost) + (r.adminCost ? '' : ' (auto)'), mono: true }];
      }
      case 'storm': {
        if (!x.pf) return [wait, wait, wait];
        const st = x.pf.storm;
        if (!st) return [none, none, none];
        const rate = (...ks) => {
          const k = ks.find((n) => ((st.traffic || {})[n] || {}).rate > 0) || ks[0];
          const t = (st.traffic || {})[k];
          if (!(t && t.rate > 0)) return { v: 'Off' };
          const acts = STORM_ACTION_WORDS[t.action];
          return { v: grouped(t.rate) + (t.unit === 'percent' ? '%' : ' kb/s') + (ks.length > 1 && k !== ks[0] ? ' (' + STORM_MCAST_WORDS[k] + ')' : '') + (acts ? ', ' + acts : '') };
        };
        return [rate('unknownUnicast'), rate('multicastAll', 'multicastRegistered', 'multicastUnregistered'), rate('broadcast')];
      }
      case 'lldp': {
        if (!x.pf) return [wait, wait, wait];
        const l = x.pf.lldp, c = x.pf.cdp;
        const sends = l && l.sends ? ['basic', 'dot3', 'med'].reduce((n, k) => n + ((l.sends[k] || []).length), 0) : null;
        return [l ? { v: sentenceCase(LLDP_WORDS[l.admin] || l.admin || '') || '\u2014' } : none,
          sends == null ? none : { v: sends ? nOf(sends, 'item') : 'Nothing extra' },
          c ? onOffCell(!!c.on) : none];
      }
      case 'udld': {
        if (!x.pf) return [wait, wait];
        const u = x.pf.udld;
        if (!u) return [{ v: 'No UDLD' }, none];
        return [{ v: UDLD_WORDS[u.admin] || sentenceCase(u.admin || '') || '\u2014' },
          { v: u.state ? sentenceCase(UDLD_STATE_WORDS[u.state] || u.state) : '\u2014', pill: u.state === 'shutdown' ? 'crit' : undefined }];
      }
      case 'green': {
        if (!x.pf) return [wait, wait, wait];
        const g = x.pf.green, e = x.pf.eee;
        const kind = (k) => (g && g[k] ? { v: (g[k].admin ? 'On' : 'Off') + (g[k].admin && g[k].oper ? ', running' : '') } : none);
        return [kind('energyDetect'), kind('shortReach'), e ? { v: (e.admin ? 'On' : 'Off') + (e.admin && e.oper ? ', running' : '') } : none];
      }
      case 'oui': {
        const v = x.voice;
        if (!v) return [none, none, none];
        const on = Number(cellValue(v.vlanVoiceOUIBasedPortEnable)) === 1 || /true/i.test(String(cellValue(v.vlanVoiceOUIBasedPortEnable)));
        const qos = Number(String(cellValue(v.vlanVoiceOUIBasedPortQosMode)).replace(/\D/g, ''));
        const inNow = Number(String(cellValue(v.vlanVoiceOUIBasedPortCurrentMembership)).replace(/\D/g, ''));
        return [onOffCell(on), { v: !on ? '\u2014' : (qos === 2 ? 'All traffic' : 'Phone traffic only') },
          { v: !on ? '\u2014' : (inNow === 1 ? 'Yes' : 'No') }];
      }
      case 'qos': {
        if (x.qos === null) return [wait, wait, wait];
        const q = x.qos;
        if (!q) return [none, none, none];
        return [onOffCell(!!q.trust),
          { v: q.rateLimit ? qosRate(q.rateLimit) : 'Off' },
          { v: q.shaper && q.shaper.on ? qosRate(q.shaper.cir) : 'Off' }];
      }
    }
    return [];
  }

  // ---- the panel ----

  function paintEveryPortPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h || !(h.interfaces || []).length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for the switch\u2019s ports\u2026')); p._epShape = 'wait'; return; }
    const view = epView(s);
    if (!s._ktReconcile && s.target) for (const k of view.readers) panelEnsure(s, k);
    const E = epPorts(s);
    const shape = view.key + ':' + view.readers.map((k) => (E.ready[k] ? 1 : 0)).join('');
    if (s._ktReconcile && p._epShape !== shape) { s._ktStructural = true; return; }
    p._epShape = shape;
    s.epSel = s.epSel || new Set();
    // A port that is gone is no longer picked.
    for (const k of Array.from(s.epSel)) if (!E.list.some((x) => String(x.ifx) === k)) s.epSel.delete(k);

    if (!s._ktReconcile) {
      // Find, in the card's header.
      const find = el('input', 'ep-find');
      find.type = 'search';
      find.placeholder = 'Find a port or device';
      find.setAttribute('aria-label', 'Find a port or device');
      find.value = s.epFind || '';
      find.addEventListener('input', () => { s.epFind = find.value; reconcilePanelInPlace(s, p); });
      setHeadActions(p, find);

      // The picker, drawn as the ports sit on the switch.
      p._epBtns = new Map();
      const face = el('div', 'fp-face ep-face');
      for (const list of E.face.blocks) {
        const block = el('div', 'fp-block');
        for (const r of list) {
          const x = E.list.find((y) => y.r === r);
          // Drawn as on Health (faceClass); a picked port is filled blue over that.
          const b = el('button', faceClass(x.st, x.uplink) + ' ep-pick', faceLabel(x.name));
          b.type = 'button';
          b.title = [x.name, x.st.word].concat(x.st.fault ? ['PoE fault'] : []).concat(x.uplink ? ['Faces ' + x.uplink] : []).join(', ');
          b.setAttribute('aria-label', 'Pick ' + x.name);
          placeOnFace(b, x.name, list, r);
          b.addEventListener('click', () => { epToggle(s, p, String(x.ifx)); });
          p._epBtns.set(String(x.ifx), b);
          block.appendChild(b);
        }
        face.appendChild(block);
      }
      body.appendChild(face);
      body.appendChild(faceLegend());

      // The picked ports and what can be done to them.
      p._epBar = el('div', 'ep-bar');
      body.appendChild(p._epBar);

      p._epAll = el('input');
      p._epAll.type = 'checkbox';
      p._epAll.setAttribute('aria-label', 'Pick every port shown');
      p._epAll.addEventListener('change', () => {
        const shown = p._epShown || [];
        if (p._epAll.checked) for (const k of shown) s.epSel.add(k); else for (const k of shown) s.epSel.delete(k);
        epSync(s, p);
      });
    }

    const q = String(s.epFind || '').trim().toLowerCase();
    const shown = E.list.filter((x) => !q || [x.name, faceLabel(x.name), pluggedWords(x), cellValue(x.r.rlifPresentAlias)].some((t) => String(t || '').toLowerCase().includes(q)));
    p._epShown = shown.map((x) => String(x.ifx));
    p._epList = E.list;
    mountInto(body, s, p, 'ep:' + view.key, [p._epAll, 'Port'].concat(epColumns(view.key)), shown.map((x) => {
      const k = String(x.ifx);
      const box = el('input');
      box.type = 'checkbox';
      box.checked = s.epSel.has(k);
      box.setAttribute('aria-label', 'Pick ' + x.name);
      box.addEventListener('change', () => epToggle(s, p, k, box.checked));
      return { key: 'p:' + k, cells: [{ cellNode: box, sig: 'c' + (s.epSel.has(k) ? 1 : 0) },
        { v: x.name, click: { open: () => openPortDetail(s, x.detail, { focus: view.key }) }, tag: x.lag ? 'In ' + x.lag : undefined }].concat(epCells(s, view.key, x)) };
    }));
    if (!shown.length && !s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port matches \u201c' + s.epFind + '\u201d.'));
    epSync(s, p);
  }

  // Pick or unpick one port (on = undefined toggles), then show it everywhere.
  function epToggle(s, p, k, on) {
    const want = on === undefined ? !s.epSel.has(k) : on;
    if (want) s.epSel.add(k); else s.epSel.delete(k);
    epSync(s, p);
  }

  // Bring the picker, the ticks, the select-all box and the bar in line with s.epSel.
  function epSync(s, p) {
    if (!p._epBar) return;
    for (const [k, b] of p._epBtns || []) {
      const on = s.epSel.has(k);
      b.classList.toggle('sel', on);
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
    }
    const kt = p._kt && p._kt['ep:' + epView(s).key];
    if (kt) {
      for (const tr of kt.node.querySelectorAll('tbody tr')) {
        const k = String(tr._ktKey || '').replace(/^p:/, '');
        const on = s.epSel.has(k);
        tr.classList.toggle('is-picked', on);
        const box = tr.querySelector('input[type=checkbox]');
        if (box) box.checked = on;
      }
    }
    const shown = p._epShown || [];
    const n = shown.filter((k) => s.epSel.has(k)).length;
    if (p._epAll) { p._epAll.checked = !!shown.length && n === shown.length; p._epAll.indeterminate = n > 0 && n < shown.length; }
    const picked = (p._epList || []).filter((x) => s.epSel.has(String(x.ifx)));
    clear(p._epBar);
    p._epBar.classList.toggle('open', picked.length > 0);
    if (!picked.length) return;
    const view = epView(s);
    const what = el('div', 'ep-bar-what');
    what.appendChild(el('strong', null, picked.length + (picked.length === 1 ? ' port picked' : ' ports picked')));
    const names = picked.slice(0, 5).map((x) => x.name).join(', ') + (picked.length > 5 ? ' and ' + (picked.length - 5) + ' more' : '');
    what.appendChild(el('span', 'mono', names));
    p._epBar.appendChild(what);
    const clr = el('button', 'btn head-btn', 'Clear');
    clr.type = 'button';
    clr.addEventListener('click', () => { s.epSel.clear(); epSync(s, p); });
    const go = el('button', 'btn head-btn primary', view.change + ' on ' + picked.length + (picked.length === 1 ? ' port' : ' ports'));
    go.type = 'button';
    go.disabled = !s.target;
    go.addEventListener('click', () => openBulkChange(s, view, picked));
    p._epBar.appendChild(clr);
    p._epBar.appendChild(go);
  }

  // ---- changing several ports at once ----

  /**
   * Run one change on each picked port in turn, through runButtonAction. A
   * port the switch refuses is named in the error and the rest still go;
   * whatever went through marks the config unsaved and is re-read.
   */
  function bulkRun(s, btn, label, ports, perPort, settle, done) {
    return runButtonAction(btn, {
      failLabel: label,
      run: async () => {
        s.writeBusy = true;
        const failed = [];
        let good = 0;
        try {
          for (const x of ports) {
            let r;
            try { r = await perPort(x); } catch (e) { r = { ok: false, error: e.message }; }
            if (r && r.skip) continue;
            if (r && r.ok === false) failed.push(x.name + ': ' + (r.error || 'refused')); else good += 1;
          }
        } finally { s.writeBusy = false; }
        if (good) markConfigDirty(s);
        if (failed.length && good) Promise.resolve(settle()).catch(() => {});
        return failed.length ? { ok: false, error: failed.join('; ') } : { ok: true, good };
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch refused it',
      settle,
      onDone: done
    });
  }
  // A write's reply as { ok, error }, whichever helper sent it.
  const bulkOk = (res) => {
    if (!res) return { ok: false, error: 'no answer' };
    if (res.body !== undefined) {
      const b = res.body || {};
      const bad = (b.results || []).find((v) => v.error);
      if (!res.ok || b.error || bad) return { ok: false, error: b.error || (bad && bad.error) || 'refused' };
      return { ok: true };
    }
    return res.ok ? { ok: true } : { ok: false, error: res.error || 'refused' };
  };
  // A select whose first choice leaves the setting as each port has it.
  const leaveSelect = (options) => selectInput([{ label: 'Leave as it is', value: '' }].concat(options), '');

  // The switch's Port Settings Edit dialog, field by field, in its order and
  // with its labels (docs/GUI-PAGES.md, Port Management > Port Settings).
  // Only the fields this app can write are listed; each starts at "Leave as
  // it is", so a field left alone is not sent. With one port picked, each
  // choice's first line says what the port has now, and the read-only
  // Operational lines sit under their settings, as in the switch's dialog.
  const PORT_EDIT_FIELDS = [
    { id: 'alias', label: 'Port Description', one: true },
    { id: 'admin', label: 'Administrative Status', opts: [['up', 'Up'], ['down', 'Down']], live: 'Operational Status' },
    { id: 'linkTrap', label: 'Link Status SNMP Traps', opts: [['1', 'Enable'], ['2', 'Disable']] },
    { id: 'autoneg', label: 'Auto Negotiation', opts: [['1', 'Enable'], ['2', 'Disable']] },
    { id: 'speed', label: 'Administrative Port Speed', opts: [['100', '100M'], ['1000', '1000M'], ['2500', '2.5G'], ['5000', '5G'], ['10', '10G']], live: 'Operational Port Speed' },
    { id: 'duplex', label: 'Administrative Duplex Mode', opts: [['2', 'Half'], ['3', 'Full']] },
    { id: 'msPref', label: 'Preference Mode', opts: [['2', 'Slave'], ['1', 'Master']] },
    { id: 'backPressure', label: 'Back Pressure', opts: [['1', 'Enable'], ['2', 'Disable']] },
    { id: 'flow', label: 'Flow Control', opts: [['1', 'Enable'], ['2', 'Disable']] },
    { id: 'mdix', label: 'MDI/MDIX', opts: [['1', 'MDIX'], ['2', 'MDI'], ['3', 'Auto']] },
    { id: 'protected', label: 'Protected Port', opts: [['1', 'Enable'], ['0', 'Disable']] }
  ];
  // The fields written to the port's swIfTable columns (IFSET, 07-ports.js), auto negotiation first.
  const PORT_EDIT_IF = ['autoneg', 'speed', 'duplex', 'flow', 'mdix'];
  // The link fields written to their own columns (LINK_OIDS, 07-ports.js).
  // Auto Advertisement depends on each port's speeds, so it stays on the
  // port's own editor.
  const PORT_EDIT_LINK = ['linkTrap', 'msPref', 'backPressure'];

  function portSettingsForm(s, ports, sec, note, apply, nothing, finish, done) {
    const one = ports.length === 1 ? ports[0] : null;
    const ctl = {};
    sec.body.classList.add('form-col');
    for (const f of PORT_EDIT_FIELDS) {
      if (f.one && !one) continue;
      if (f.id === 'alias') {
        ctl.alias = textInput(String(cellValue(one.r.rlifPresentAlias) || ''), 'what is plugged in here');
        ctl.alias.maxLength = 64;
        sec.body.appendChild(field(f.label, ctl.alias));
        continue;
      }
      ctl[f.id] = leaveSelect(f.opts.map(([value, label]) => ({ value, label })));
      sec.body.appendChild(field(f.label, ctl[f.id]));
      if (f.live && one) {
        const now = f.id === 'admin' ? (one.st.cls === 'shut' ? 'Down (shut down)' : (one.st.up ? 'Up' : 'Down (no link)'))
          : (one.st.up ? speedWords(one.r.rlifPresentHighSpeed) : '—');
        sec.body.appendChild(field(f.live, el('span', 'set-value', now)));
      }
    }
    // A fixed speed and duplex only apply with auto negotiation off: greyed
    // while Enable is picked, as in the switch's dialog.
    const syncAuto = () => { const on = ctl.autoneg.value === '1'; ctl.speed.disabled = on; ctl.duplex.disabled = on; };
    ctl.autoneg.addEventListener('change', syncAuto);
    // One port: say what it has now on each "Leave as it is".
    if (one) {
      fetchIfSettings(s, one.ifx).then((st) => {
        for (const k of PORT_EDIT_IF.concat(PORT_EDIT_LINK)) {
          const f = PORT_EDIT_FIELDS.find((x) => x.id === k);
          const hit = f.opts.find(([v]) => Number(v) === st[k]);
          if (hit && ctl[k].options && ctl[k].options[0]) ctl[k].options[0].textContent = 'Leave as it is: ' + hit[1];
        }
        if (st.autoneg === 1 && !ctl.autoneg.value) { ctl.speed.disabled = true; ctl.duplex.disabled = true; }
      }).catch(() => {});
    }
    const up = ports.filter((x) => x.uplink);
    note('A port set Down drops whatever is plugged in until it is set Up again. A new speed, duplex or auto negotiation makes the link drop for a moment. ' +
      'A protected port sends nothing to other protected ports. The switch takes back pressure only on a port with energy saving (EEE) off. ' +
      'Auto Advertisement is on each port\'s own settings.' +
      (up.length ? ' ' + up.map((x) => x.name).join(', ') + (up.length === 1 ? ' faces' : ' face') + ' another switch: setting it Down may cut this PC off, and it is not made a protected port here.' : ''));
    const picked = () => {
      const out = {};
      for (const k of Object.keys(ctl)) if (k !== 'alias' && ctl[k].value && !ctl[k].disabled) out[k] = ctl[k].value;
      if (ctl.alias && ctl.alias.value !== String(cellValue(one.r.rlifPresentAlias) || '')) out.alias = ctl.alias.value;
      return out;
    };
    withConfirm(apply, (e) => {
      const want = picked();
      if (!Object.keys(want).length) { nothing(); return; }
      if (want.admin || want.autoneg || want.speed || want.duplex) s._ifWriteUntil = Date.now() + 12000;
      bulkRun(s, e.currentTarget, 'Change port settings', ports, async (x) => {
        const step = async (what, res) => { const r = bulkOk(await res); return r.ok ? null : { ok: false, error: what + ' ' + r.error }; };
        let bad;
        if (want.alias != null && (bad = await step('description', snmpSetResult(s, { oid: IFSET.alias.oid + '.' + x.ifx, type: 'OctetString', value: want.alias })))) return bad;
        if (want.admin && (bad = await step('status', apiPost('/api/port/admin', { target: s.target, ifIndex: x.ifx, action: want.admin })))) return bad;
        // Auto negotiation first: it decides whether a speed and duplex hold.
        for (const k of PORT_EDIT_IF) {
          if (!want[k]) continue;
          const label = PORT_EDIT_FIELDS.find((f) => f.id === k).label.toLowerCase();
          if ((bad = await step(label, snmpSetResult(s, { oid: IFSET[k].oid + '.' + x.ifx, type: 'Integer', value: Number(want[k]) })))) return bad;
        }
        for (const k of PORT_EDIT_LINK) {
          if (!want[k]) continue;
          const label = PORT_EDIT_FIELDS.find((f) => f.id === k).label.toLowerCase();
          if ((bad = await step(label, snmpSetResult(s, { oid: LINK_OIDS[k] + '.' + x.ifx, type: 'Integer', value: Number(want[k]) })))) return bad;
        }
        if (want.protected) {
          if (want.protected === '1' && x.uplink) return { ok: false, error: 'faces ' + x.uplink + ', so it is not made a protected port here' };
          if ((bad = await step('protected port', sidePost('/api/ports/protected', { target: s.target, ifIndex: x.ifx, on: want.protected === '1' })))) return bad;
        }
        return { ok: true };
      }, () => Promise.all([refreshTables(s, ['interfaces']), want.protected ? panelLoad(s, 'portfeatures') : null]), done);
    }, { when: () => { const w = picked(); return w.admin === 'down' || !!(w.autoneg || w.speed || w.duplex); }, danger: true,
      confirmText: () => (picked().admin === 'down' ? 'Tap again to set them Down' : 'Tap again to apply'),
      explain: 'The links on these ports drop while the change is made.' });
    return finish();
  }

  function openBulkChange(s, view, ports) {
    const title = view.change + ' on ' + ports.length + (ports.length === 1 ? ' port' : ' ports');
    openTabbedPopout(s, title, [{ label: view.label, fill: (pane, close) => buildBulkForm(s, view.key, ports, pane, close) }], []);
  }

  function buildBulkForm(s, key, ports, pane, close) {
    const done = () => { if (close) close(); else { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); } };
    const sec = formSection(ports.map((x) => x.name).join(', '));
    pane.appendChild(sec.sec);
    const note = (t) => sec.body.appendChild(el('div', 'card-sub', t));
    const what = ports.some((x) => x.isLag) ? ['interface', 'interfaces'] : ['port', 'ports'];
    const { actions, apply, msg } = applyActions('Apply to ' + ports.length + ' ' + (ports.length === 1 ? what[0] : what[1]));
    const finish = () => { sec.body.appendChild(actions); sec.body.appendChild(msg); };
    const nothing = () => { toast('Nothing to change: every choice is "Leave as it is".', 'ok'); };

    if (key === 'status') return portSettingsForm(s, ports, sec, note, apply, nothing, finish, done);

    if (key === 'vlans') {
      const vids = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter(Number.isFinite).sort((a, b) => a - b);
      const vOpts = vids.map((v) => ({ label: vlanLabel(s, v), value: String(v) }));
      const mode = selectInput([{ label: 'Access: one VLAN, untagged', value: 'access' }, { label: 'Trunk: several VLANs, tagged', value: 'trunk' }], 'access');
      const acc = selectInput(vOpts, vOpts.length ? vOpts[0].value : '');
      const nat = selectInput(vOpts, vOpts.length ? vOpts[0].value : '');
      const tag = checkPick(vOpts, [], 'Tagged VLANs');
      const fAcc = field('VLAN', acc), fNat = field('Native VLAN (untagged)', nat), fTag = field('Tagged VLANs', tag.node);
      const sync = () => { const t = mode.value === 'trunk'; fAcc.style.display = t ? 'none' : ''; fNat.style.display = t ? '' : 'none'; fTag.style.display = t ? '' : 'none'; };
      mode.addEventListener('change', sync);
      sec.body.appendChild(field('Mode', mode));
      sec.body.appendChild(fAcc); sec.body.appendChild(fNat); sec.body.appendChild(fTag);
      sync();
      const routed = ports.filter((x) => (x.detail.sw || {}).l2l3 === 'L3');
      note('Each port changes on its own: if the switch refuses one, that port goes back as it was and the others still change.' +
        (routed.length ? ' ' + routed.map((x) => x.name).join(', ') + (routed.length === 1 ? ' is a routed port and is' : ' are routed ports and are') + ' left out: change those on IPv4 Interface.' : ''));
      withConfirm(apply, (e) => {
        const cfgOf = (x) => {
          const sw = x.detail.sw || {};
          const before = { mode: sw.mode, access: Number((sw.untagged || [])[0]), native: Number((sw.untagged || [])[0]), tagged: (sw.tagged || []).map(Number) };
          return mode.value === 'trunk'
            ? { ifIndex: x.ifx, mode: 'trunk', native: Number(nat.value), tagged: tag.values().map(Number), wasRouted: false, before }
            : { ifIndex: x.ifx, mode: 'access', access: Number(acc.value), wasRouted: false, before };
        };
        bulkRun(s, e.currentTarget, 'Change VLANs', ports, (x) => {
          if ((x.detail.sw || {}).l2l3 === 'L3') return Promise.resolve({ skip: true });
          return applySwitchportConfig(s, cfgOf(x)).then((r) => (r.ok ? { ok: true } : { ok: false, error: (r.restored ? 'put back as it was. ' : '') + (r.log || []).slice(-1)[0] }));
        }, () => refreshTables(s, ['interfaces', 'portModes', 'portL2L3', 'vlansCurrent', 'vlans', 'portAccessVlan', 'portNativeVlan']), done);
      }, { danger: true, confirmText: 'Tap again to change the VLANs', explain: 'The links on these ports may drop for a moment.' });
      return finish();
    }

    if (key === 'poe') {
      const adm = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }, { label: 'Restart: off, then on', value: 'bounce' }]);
      const pri = leaveSelect([{ label: 'Critical', value: 'critical' }, { label: 'High', value: 'high' }, { label: 'Low', value: 'low' }]);
      sec.body.appendChild(field('Power', adm));
      sec.body.appendChild(field('Priority', pri));
      const without = ports.filter((x) => !(x.pf && x.pf.poe));
      note('When the switch runs short of power it cuts low-priority ports first.' +
        (without.length ? ' ' + without.map((x) => x.name).join(', ') + ' cannot give power and ' + (without.length === 1 ? 'is' : 'are') + ' left out.' : ''));
      withConfirm(apply, (e) => {
        if (!adm.value && !pri.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change PoE', ports, (x) => {
          const row = x.pf && x.pf.poe;
          if (!row) return Promise.resolve({ skip: true });
          if (adm.value === 'bounce') {
            // A power restart is its own write; the priority, if picked, follows it.
            s._ifWriteUntil = Date.now() + 12000;
            return apiPost('/api/port/poe', { target: s.target, group: row.group, port: row.port, action: 'bounce' }).then(bulkOk)
              .then((r) => (r.ok && pri.value ? sidePost('/api/ports/poe', { target: s.target, group: row.group, port: row.port, priority: pri.value }).then(bulkOk) : r));
          }
          const b = { target: s.target, group: row.group, port: row.port };
          if (adm.value) b.admin = adm.value === '1';
          if (pri.value) b.priority = pri.value;
          return sidePost('/api/ports/poe', b).then(bulkOk);
        }, () => panelLoad(s, 'portfeatures'), done);
      }, { when: () => adm.value === '0' || adm.value === 'bounce', danger: true, confirmText: () => (adm.value === 'bounce' ? 'Tap again to restart their power' : 'Tap again to cut their power') });
      return finish();
    }

    // Security, or just its 802.1X or its trust part (the Ports cards on
    // Security's pages, 36-pages.js).
    if (key === 'security' || key === 'dot1x' || key === 'trust') {
      const ctl = leaveSelect([{ label: 'Ask: devices sign in (auto)', value: '2' }, { label: 'Off: let every device in', value: '3' }, { label: 'Never allow', value: '1' }]);
      const lock = leaveSelect([{ label: 'Locked', value: '1' }, { label: 'Not locked', value: '0' }]);
      const dhcp = leaveSelect([{ label: 'Trusted', value: '1' }, { label: 'Not trusted', value: '0' }]);
      const arp = leaveSelect([{ label: 'Trusted', value: '1' }, { label: 'Not trusted', value: '0' }]);
      if (key !== 'trust') sec.body.appendChild(field('802.1X', ctl));
      if (key === 'security') sec.body.appendChild(field('Port lock', lock));
      if (key !== 'dot1x') sec.body.appendChild(field('DHCP snooping', dhcp));
      if (key !== 'dot1x') sec.body.appendChild(field('ARP inspection', arp));
      note(key === 'trust' ? 'Trust the ports toward your DHCP server and your other switches.'
        : (key === 'dot1x' ? 'Don\u2019t ask 802.1X on the port this PC reaches the switch through. A port\u2019s host mode is on its 802.1X tab.'
          : 'Trust the ports toward your DHCP server and your other switches. Don\u2019t lock, or ask 802.1X on, the port this PC reaches the switch through.'));
      withConfirm(apply, (e) => {
        if (!ctl.value && !lock.value && !dhcp.value && !arp.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change security', ports, async (x) => {
          if (ctl.value) {
            const r = bulkOk(await snmpSetResult(s, { oid: DOT1X_CONTROL_OID + '.' + x.ifx, type: 'Integer', value: Number(ctl.value) }));
            if (!r.ok) return { ok: false, error: '802.1X ' + r.error };
          }
          if (lock.value) {
            const r = bulkOk(await sidePost('/api/ports/security', { target: s.target, ifIndex: x.ifx, locked: lock.value === '1' }));
            if (!r.ok) return { ok: false, error: 'port lock ' + r.error };
          }
          if (dhcp.value) {
            const r = bulkOk(await sidePost('/api/security/dhcp-trust', { target: s.target, ifIndex: x.ifx, on: dhcp.value === '1' }));
            if (!r.ok) return { ok: false, error: 'DHCP trust ' + r.error };
          }
          if (arp.value) {
            const r = bulkOk(await sidePost('/api/security/arp-trust', { target: s.target, ifIndex: x.ifx, on: arp.value === '1' }));
            if (!r.ok) return { ok: false, error: 'ARP trust ' + r.error };
          }
          return { ok: true };
        }, () => Promise.all([panelLoad(s, 'portfeatures'), panelLoad(s, 'security'), refreshTables(s, ['dot1xPortCfg', 'dot1xHostMode'])]), done);
      }, { when: () => !!ctl.value || lock.value === '1', danger: true, confirmText: 'Tap again to apply', explain: 'Devices on these ports may lose access.' });
      return finish();
    }

    // Storm control: the rate each kind of flood may reach (kb/s, 0 = off).
    if (key === 'storm') {
      const kinds = [['unknownUnicast', 'Unknown unicast'], ['multicastAll', 'Multicast'], ['broadcast', 'Broadcast']];
      const boxes = {};
      for (const [k, label] of kinds) { boxes[k] = textInput('', 'leave as it is'); boxes[k].size = 12; sec.body.appendChild(field(label + ' (kb/s, 0 = off)', boxes[k])); }
      note('Traffic of that kind above the rate is dropped. Leave a box empty to leave each port’s rate as it is.');
      apply.addEventListener('click', (e) => {
        const set = kinds.map(([k]) => [k, boxes[k].value.trim()]).filter(([, v]) => v !== '');
        if (set.some(([, v]) => !/^\d+$/.test(v))) { toast('A rate must be a whole number of kb/s.', 'error'); return; }
        if (!set.length) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change storm control', ports, async (x) => {
          if (!(x.pf && x.pf.storm)) return { skip: true };
          for (const [k, v] of set) {
            const r = bulkOk(await sidePost('/api/ports/storm', { target: s.target, ifIndex: x.ifx, traffic: k, rate: Number(v) }));
            if (!r.ok) return r;
          }
          return { ok: true };
        }, () => panelLoad(s, 'portfeatures'), done);
      });
      return finish();
    }

    // LLDP and CDP on the port.
    if (key === 'lldp') {
      const lldp = leaveSelect(Object.keys(LLDP_WORDS).map((k) => ({ label: sentenceCase(LLDP_WORDS[k]), value: k })));
      const cdp = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      sec.body.appendChild(field('LLDP', lldp));
      sec.body.appendChild(field('CDP', cdp));
      note('Phones and other switches learn about this switch over LLDP and CDP. What LLDP sends on a port, and the location it gives phones, are on the port’s own Discovery tab.');
      apply.addEventListener('click', (e) => {
        if (!lldp.value && !cdp.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change LLDP', ports, (x) => {
          const b = { target: s.target, ifIndex: x.ifx };
          if (lldp.value && x.pf && x.pf.lldp) b.lldp = lldp.value;
          if (cdp.value && x.pf && x.pf.cdp) b.cdp = cdp.value === '1';
          if (Object.keys(b).length === 2) return Promise.resolve({ skip: true });
          return sidePost('/api/ports/discovery', b).then(bulkOk);
        }, () => panelLoad(s, 'portfeatures'), done);
      });
      return finish();
    }

    // UDLD on the port.
    if (key === 'udld') {
      const mode = leaveSelect(['default', 'normal', 'aggressive', 'disabled'].map((k) => ({ label: UDLD_WORDS[k], value: k })));
      sec.body.appendChild(field('UDLD', mode));
      note('Aggressive shuts the port down when the other end stops answering; normal only reports it. The other end must run UDLD too.');
      apply.addEventListener('click', (e) => {
        if (!mode.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change UDLD', ports, (x) => {
          if (!(x.pf && x.pf.udld)) return Promise.resolve({ skip: true });
          return sidePost('/api/ports/udld/port', { target: s.target, ifIndex: x.ifx, mode: mode.value }).then(bulkOk);
        }, () => panelLoad(s, 'portfeatures'), done);
      });
      return finish();
    }

    // Green Ethernet on the port: energy detect, short reach and EEE.
    if (key === 'green') {
      const onOff = () => leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      const ed = onOff(), sr = onOff(), eee = onOff();
      sec.body.appendChild(field('Energy detect', ed));
      sec.body.appendChild(field('Short reach', sr));
      sec.body.appendChild(field('Energy saving (EEE)', eee));
      note('Energy detect powers a port down while nothing is plugged in; short reach uses less power on a short cable, and a port takes it or EEE, not both. Each also needs turning on for the whole switch, under Properties.');
      apply.addEventListener('click', (e) => {
        if (!ed.value && !sr.value && !eee.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change Green Ethernet', ports, async (x) => {
          const g = x.pf && x.pf.green;
          let did = false;
          // A port takes short reach or EEE, not both: EEE goes off before
          // short reach comes on, and on after it is off.
          const setEee = async () => {
            if (!eee.value || !x.pf || !x.pf.eee) return null;
            const r = bulkOk(await sidePost('/api/ports/discovery', { target: s.target, ifIndex: x.ifx, eee: eee.value === '1' }));
            if (!r.ok) return { ok: false, error: 'energy saving ' + r.error };
            did = true;
            return null;
          };
          const early = eee.value === '0' ? await setEee() : null;
          if (early) return early;
          for (const [k, sel] of [['energyDetect', ed], ['shortReach', sr]]) {
            if (!sel.value || !(g && g[k])) continue;
            const r = bulkOk(await sidePost('/api/ports/green/port', { target: s.target, ifIndex: x.ifx, kind: k, on: sel.value === '1' }));
            if (!r.ok) return r;
            did = true;
          }
          const late = eee.value === '1' ? await setEee() : null;
          if (late) return late;
          return did ? { ok: true } : { skip: true };
        }, () => panelLoad(s, 'portfeatures'), done);
      });
      return finish();
    }

    // Telephony OUI on the port (vlanVoiceOUIBasedPortTable), written as
    // the port's Voice VLAN editor writes it: the whole row in one PDU.
    if (key === 'oui') {
      const on = leaveSelect([{ label: 'Enabled', value: '1' }, { label: 'Disabled', value: '2' }]);
      const qos = leaveSelect([{ label: 'Phone traffic only', value: '1' }, { label: 'All traffic', value: '2' }]);
      sec.body.appendChild(field('Telephony OUI', on));
      sec.body.appendChild(field('QoS mode', qos));
      note('A port with Telephony OUI joins the voice VLAN when a phone whose maker is on the Telephony OUI list plugs in.');
      apply.addEventListener('click', (e) => {
        if (!on.value && !qos.value) { nothing(); return; }
        const vid = parseInt((s.health && s.health.scalars && (s.health.scalars.vlanVoiceAdminVid || {}).value), 10);
        bulkRun(s, e.currentTarget, 'Change Telephony OUI', ports, (x) => {
          if (!x.voice) return Promise.resolve({ skip: true });
          const ix = x.ifx;
          const wasOn = Number(String(cellValue(x.voice.vlanVoiceOUIBasedPortEnable)).replace(/\D/g, '')) === 1 || /true/i.test(String(cellValue(x.voice.vlanVoiceOUIBasedPortEnable)));
          const enabling = on.value === '1' && !wasOn;
          const vb = [];
          if (enabling && Number.isFinite(vid) && vid >= 1 && vid <= 4094) vb.push({ oid: IFSET.voiceVlanIdx.oid + '.' + ix, type: 'Gauge', value: vid });
          if (enabling) vb.push({ oid: IFSET.voiceSecure.oid + '.' + ix, type: 'Integer', value: 2 });
          if (qos.value || enabling) vb.push({ oid: IFSET.voiceQos.oid + '.' + ix, type: 'Integer', value: Number(qos.value || 1) });
          if (on.value && (on.value === '1') !== wasOn) vb.push({ oid: IFSET.voiceEnable.oid + '.' + ix, type: 'Integer', value: Number(on.value) });
          if (!vb.length) return Promise.resolve({ skip: true });
          return snmpSetResult(s, vb).then(bulkOk);
        }, () => refreshTables(s, ['voicePorts']), done);
      });
      return finish();
    }

    if (key === 'stp') {
      const on = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      const edge = leaveSelect([{ label: 'On', value: 'on' }, { label: 'Automatic', value: 'auto' }, { label: 'Off', value: 'off' }]);
      const guard = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      sec.body.appendChild(field('STP', on));
      sec.body.appendChild(field('Edge port', edge));
      const rootGuard = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      const bpdu = leaveSelect(Object.keys(STP_BPDU_WORDS).map((k) => ({ label: STP_BPDU_WORDS[k], value: k })));
      sec.body.appendChild(field('Root guard', rootGuard));
      sec.body.appendChild(field('BPDU guard', guard));
      sec.body.appendChild(field('BPDU handling', bpdu));
      note('An edge port (PortFast) and BPDU guard are for ports with a computer, phone or printer on them. Leave both off on links to other switches. ' +
        'Root guard goes on ports toward switches that must never become the root. BPDU handling applies while STP is off on the port.');
      apply.addEventListener('click', (e) => {
        if (!on.value && !edge.value && !guard.value && !rootGuard.value && !bpdu.value) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change spanning tree', ports, (x) => {
          if (!x.stp) return Promise.resolve({ skip: true });
          const b = { target: s.target, port: x.stp.port };
          if (on.value) b.enabled = on.value === '1';
          if (edge.value) { b.edge = edge.value === 'on'; b.autoEdge = edge.value === 'auto'; }
          if (guard.value) b.bpduGuard = guard.value === '1';
          if (rootGuard.value) b.rootGuard = rootGuard.value === '1';
          if (bpdu.value) b.bpduHandling = bpdu.value;
          return sidePost('/api/stp/port', b).then(bulkOk);
        }, () => panelLoad(s, 'stpsettings'), done);
      });
      return finish();
    }

    if (key === 'qos') {
      const trust = leaveSelect([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }]);
      const limit = textInput('', 'leave as it is'); limit.size = 12;
      sec.body.appendChild(field('QoS state (trust)', trust));
      sec.body.appendChild(field('Ingress rate limit (kb/s, 0 = off)', limit));
      note('The rate limit drops what comes in above the rate. Rates are 64 kb/s or more. Leave the box empty to leave each port\u2019s limit as it is.');
      apply.addEventListener('click', (e) => {
        const lv = limit.value.trim();
        if (lv && !/^\d+$/.test(lv)) { toast('The rate limit must be a whole number.', 'error'); return; }
        if (!trust.value && !lv) { nothing(); return; }
        bulkRun(s, e.currentTarget, 'Change QoS', ports, async (x) => {
          if (trust.value) {
            const r = bulkOk(await sidePost('/api/qos/port-trust', { target: s.target, ifIndex: x.ifx, on: trust.value === '1' }));
            if (!r.ok) return { ok: false, error: 'trust ' + r.error };
          }
          if (lv && x.isLag) return { ok: false, error: 'a LAG has no ingress rate limit: set it on its member ports' };
          if (lv) {
            const r = bulkOk(await sidePost('/api/qos/rate-limit', { target: s.target, ifIndex: x.ifx, rate: Number(lv) }));
            if (!r.ok) return { ok: false, error: 'rate limit ' + r.error };
          }
          return { ok: true };
        }, () => panelLoad(s, 'qos'), done);
      });
      return finish();
    }
  }
