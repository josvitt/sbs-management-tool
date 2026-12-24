  // =================================================================
  // 35-every-port.js: the port tables, one page for each of the switch's own
  // that lists every port: Port Settings, PoE Settings, LLDP Port Settings,
  // UDLD Interface Settings and the rest. Each shows that page's columns,
  // its "Interface Type equals to" filter and one Edit button. Edit opens
  // the chosen port's settings; with several ports chosen it opens one form
  // for them all, in place of the page's Copy Settings.
  // =================================================================

  // The views. `readers` are the settings readers (SERVER_PANELS) a view
  // needs; the rest comes from the collection itself. `lags`: the switch's
  // page lists the LAGs as well ('only': nothing else). `focus` is what Edit opens on one port
  // (PORT_FOCUS), `form` the form for several (buildBulkForm); both are the
  // view's own key unless named. `risky` warns about a port toward another switch.
  const EP_VIEWS = [
    { key: 'status', label: 'Port Settings', readers: ['portfeatures'] },
    { key: 'lag', label: 'LAG Settings', readers: ['portfeatures'], lags: 'only', focus: 'status', form: 'status' },
    { key: 'vlans', label: 'Port VLAN Membership', readers: [], lags: true },
    { key: 'poe', label: 'PoE Settings', readers: ['portfeatures'], only: (x) => !!(x.pf && x.pf.poe) },
    { key: 'security', label: 'Port Security', readers: ['portfeatures'], lags: true },
    { key: 'stp', label: 'STP Interface Settings', readers: ['stpsettings'], lags: true,
      risky: 'faces another switch. Turning spanning tree off or BPDU guard on there can cut this app off.' },
    { key: 'rstp', label: 'RSTP Interface Settings', readers: ['stpsettings'], lags: true },
    { key: 'qos', label: 'Interface Settings', readers: ['qos'], lags: true },
    { key: 'defcos', label: 'Interface CoS Configuration', readers: ['qos'], lags: true },
    { key: 'dhcptrust', label: 'DHCP Snooping Trusted Interfaces', readers: ['security'], lags: true },
    { key: 'arptrust', label: 'ARP Inspection Interface Settings', readers: ['security'], lags: true },
    { key: 'ipsgport', label: 'IP Source Guard Interface Settings', readers: ['security'], lags: true },
    { key: 'dot1x', label: 'Port Authentication', readers: ['portfeatures'],
      risky: 'faces another switch. If it cannot sign in, that link stops, and with it this app’s connection.' },
    { key: 'dot1xhost', label: 'Host and Session Authentication', readers: ['portfeatures'] },
    { key: 'storm', label: 'Storm Control Settings', readers: ['portfeatures'] },
    { key: 'lldp', label: 'LLDP Port Settings', readers: ['portfeatures'] },
    { key: 'udld', label: 'UDLD Interface Settings', readers: ['portfeatures'] },
    { key: 'green', label: 'Green Ethernet Port Settings', readers: ['portfeatures'] },
    { key: 'oui', label: 'Telephony OUI Interface', readers: [], lags: true }
  ];
  const COS_OPTS = Array.from({ length: 8 }, (_, i) => ({ label: String(i), value: String(i) }));
  // The view a card shows: the one its page names (BUILTIN `pages`), or its own.
  const epView = (s, p) => {
    const spec = pageSpecOf(s, p.key);
    const key = (spec && spec.view) || (builtinDef(p.key) || {}).view;
    return EP_VIEWS.find((v) => v.key === key) || EP_VIEWS[0];
  };

  /** A link speed in Mb/s (a number, or the collection's cell) as the tables say it: "1 Gb/s", "100 Mb/s". */
  function speedWords(mbps) {
    const raw = mbps && typeof mbps === 'object' ? (mbps.value != null ? mbps.value : mbps.display) : mbps;
    const n = Number(String(raw == null ? '' : raw).replace(/[,\s]|mbps/gi, ''));
    if (!Number.isFinite(n) || n <= 0) return '\u2014';
    return n >= 1000 ? (n / 1000) + ' Gb/s' : n + ' Mb/s';
  }

  // The 802.1X port control as words (dot1xAuthAuthControlledPortControl).
  const D1X_CONTROL_WORDS = { 'force-unauth': 'Force Unauthorized', 'force-auth': 'Force Authorized', 'force-unauthorized': 'Force Unauthorized', forceUnauthorized: 'Force Unauthorized', auto: 'Auto', 'force-authorized': 'Force Authorized', forceAuthorized: 'Force Authorized' };
  // rldot1xAuthenticationPortMethod's values that include each kind of check.
  const D1X_METHOD_SETS = { eapol: [1, 2, 5, 7], mac: [2, 3, 6, 7], web: [4, 5, 6, 7] };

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
   * The front-panel ports (the switch also lists an interface of its own,
   * 1800, which its web pages leave out), with every port channel (lagIfxs) in place of only the listed ones.
   */
  function portLagIfxs(s) {
    const own = ((s.health && s.health.interfaces) || []).map((r) => Number(r.index)).filter((i) => i > 0 && i < 1000);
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
      run: (h.stpPorts || []).find((x) => String(x.index) === String(ifx)) || null,
      ipsg: sec && (sec.ipsg && sec.ipsg.ports || []).includes(ifx),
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
          eee: ((pf.eee && pf.eee.ports) || []).find((x) => x.ifIndex === ifx) || null,
          prot: (pf.protected || []).find((x) => x.ifIndex === ifx) || null,
          link: (pf.links || []).find((x) => x.ifIndex === ifx) || null,
          d1: (pf.dot1x || []).find((x) => x.ifIndex === ifx) || null
        },
        voice: (h.voicePorts || []).find((v) => String(v.index) === String(ifx)) || null
      }, settingsOf(ifx));
    });
    // The port channels, for the cards whose switch page offers a LAG as
    // well as a port (the view's `lags`). A channel opens the same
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
        // Of the port settings a LAG takes, port security, protection and its link settings are read for it.
        pf: pf && { lock: (pf.security || []).find((x) => x.ifIndex === ifx) || null, link: (pf.links || []).find((x) => x.ifIndex === ifx) || null,
          prot: (pf.protected || []).find((x) => x.ifIndex === ifx) || null },
        voice: (h.voicePorts || []).find((v) => String(v.index) === String(ifx)) || null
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

  /** Every VLAN a port carries, untagged or tagged. */
  function portVlansOf(x) {
    const sw = x.detail.sw || {};
    return (sw.untagged || []).concat(sw.tagged || []);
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

  // The columns of each view, in the switch's words and order. A view with a
  // second header row names its groups: [title, how many columns].
  function epColumns(view) {
    return {
      status: { cols: ['Port Type', 'Operational Status', 'Link Status SNMP Traps', 'Time Range', 'Port Speed', 'Duplex Mode', 'LAG', 'Protection State', 'Port Description'] },
      lag: { cols: ['Description', 'Type', 'Status', 'Link Status SNMP Traps', 'Time Range', 'Auto Negotiation', 'Speed', 'Flow Control', 'Protection State'] },
      vlans: { cols: ['Mode', 'Administrative VLANs', 'Operational VLANs', 'LAG'] },
      poe: { cols: ['Administrative Status', 'Operational Status', 'Time Range', 'Priority Level', 'Administrative Power Allocation (mW)', 'Class', 'Force Power', 'Force Four Pair', 'Max Power Allocation (mW)', 'Power (mW)', 'PoE Standard'] },
      security: { cols: ['Interface Status', 'Learning Mode', 'Max No. of Addresses Allowed', 'Action on Violation', 'Trap', 'Trap Frequency (sec)'] },
      stp: { cols: ['STP', 'Edge Port', 'Root Guard', 'BPDU Guard', 'BPDU Handling', 'Port Role', 'Path Cost', 'Priority', 'Port State', 'Designated Bridge ID', 'Designated Port ID', 'Designated Cost', 'Forward Transitions', 'LAG'] },
      rstp: { cols: ['Point-to-Point Administrative Status', 'Point-to-Point Operational Status', 'Port Role', 'Mode', 'Fast Link Operational Status', 'Port Status'] },
      qos: { cols: ['QoS State'] },
      defcos: { cols: ['Default CoS'] },
      dhcptrust: { cols: ['Trusted Interface'] },
      arptrust: { cols: ['Trusted Interface'] },
      ipsgport: { cols: ['IP Source Guard', 'DHCP Snooping Trusted Interface'] },
      dot1x: { cols: ['Current Port Control', 'Administrative Port Control', 'Control Direction', 'RADIUS VLAN Assignment', 'Guest VLAN', 'Open Access', '802.1x Based Authentication', 'MAC Based Authentication', 'Web Based Authentication',
        'Periodic Reauthentication', 'Reauthentication Period', 'Authenticator State', 'Time Range', 'Supplicant', 'Credentials', 'Maximum WBA Login Attempts', 'WBA Silence Period', 'Max Hosts', 'Quiet Period', 'Resending EAP', 'Max. EAP Requests', 'Supplicant Timeout', 'Server Timeout'] },
      dot1xhost: { cols: ['Host Authentication', 'Action on Violation', 'Traps', 'Trap Frequency', 'Number of Violations'], groups: [['', 1], ['Single Host', 4]] },
      storm: { cols: ['State', 'Rate Threshold', 'Trap', 'Shutdown', 'State', 'Type', 'Rate Threshold', 'Trap', 'Shutdown', 'State', 'Rate Threshold', 'Trap', 'Shutdown'],
        groups: [['Unknown Unicast', 4], ['Multicast', 5], ['Broadcast', 4]] },
      lldp: { cols: ['Administrative Status', 'SNMP Notification', 'Selected Optional TLVs', 'Management IP Address Mode'] },
      udld: { cols: ['UDLD State', 'Bidirectional State', 'Number of Neighbors'] },
      green: { cols: ['Administrative', 'Operational', 'Reason', 'Administrative', 'Operational', 'Reason', 'Cable Length', 'Administrative', 'Operational', 'LLDP Administrative', 'LLDP Operational', 'EEE Support on Remote'],
        groups: [['Energy Detect', 3], ['Short Reach', 4], ['802.3 Energy Efficient Ethernet (EEE)', 5]] },
      oui: { cols: ['Administrative', 'Operational', 'Telephony OUI QoS Mode'], groups: [['Telephony OUI VLAN Membership', 2], ['', 1]] }
    }[view];
  }
  // The switch's names for a port's kind, its RADIUS VLAN Assignment, where
  // 802.1X blocks traffic, and the state of its authenticator.
  const portTypeWords = (l, isLag) => (l && l.type ? l.type + (isLag ? '-Eth' : (l.medium ? (/fiber/i.test(l.medium) ? '-Fiber' : '-Copper') : '')) : '—');
  const D1X_RADIUS_VLAN = { disable: 'Disable', reject: 'Reject', static: 'Static' };
  const D1X_DIRECTION = { both: 'Both', in: 'Ingress Only' };
  const D1X_VIOLATION = { discard: 'Protect (Discard)', forward: 'Restrict (Forward)', shutdown: 'Shutdown' };
  const LLDP_MGMT_WORDS = { auto: 'Auto Advertise', none: 'None', manual: 'Manual Advertise' };
  // Time Range's two columns in one: its name, and its state.
  const rangeCell = (l) => ({ v: l && l.timeRange ? l.timeRange + (l.timeRangeActive ? ', active' : ', inactive') : '' });
  const enWord = (on) => ({ v: on == null ? '—' : (on ? 'Enabled' : 'Disabled') });
  // The switch's names for a port's place in RSTP and its state.
  const STP_STATE_WORDS = { 1: 'Disabled', 2: 'Discarding', 3: 'Listening', 4: 'Learning', 5: 'Forwarding', 6: 'Broken' };
  function epCells(s, view, x) {
    const dv = cellValue;
    const wait = { v: 'Reading…' };
    const none = { v: '—' };
    const lagCell = { v: x.lag || '' };
    const all = (c) => epColumns(view).cols.map(() => c);
    const sw = x.detail.sw || {};
    switch (view) {
      case 'status': return [
        !x.pf ? wait : { v: portTypeWords(x.pf.link) },
        { pill: x.st.up ? 'good' : (x.st.fault ? 'crit' : 'idle'), v: x.st.cls === 'shut' ? 'Down (shut down)' : (x.st.up ? 'Up' : 'Down') },
        !x.pf ? wait : enWord(x.pf.link && x.pf.link.trap),
        !x.pf ? wait : rangeCell(x.pf.link),
        { v: x.st.up ? speedWords(x.r.rlifPresentHighSpeed) : '—', mono: true },
        !x.pf ? wait : { v: x.st.up && x.pf.link && x.pf.link.duplex ? sentenceCase(x.pf.link.duplex) : '—' },
        lagCell,
        !x.pf ? wait : (x.pf.prot ? { v: x.pf.prot.on ? 'Protected' : 'Unprotected' } : none),
        { v: String(dv(x.r.rlifPresentAlias) || '').trim() || (x.uplink ? 'Faces ' + x.uplink : '') }];
      case 'lag': {
        const oper = String(dv((x.r || {}).rlifPresentOperStatus) || '').toLowerCase();
        const up = x.st ? x.st.up : /up|^1$/.test(oper);
        const l = x.pf && x.pf.link;
        const cell = (c) => (!x.pf ? wait : c);
        return [{ v: String(dv((x.r || {}).rlifPresentAlias) || '').trim() }, cell({ v: portTypeWords(l, true) }), { pill: up ? 'good' : 'idle', v: up ? 'Up' : (Number(dv((x.r || {}).rlifPresentOperStatus)) === 6 || !(x.r || {}).rlifPresentOperStatus ? 'Not Present' : 'Down') },
          cell(enWord(l && l.trap)), cell(rangeCell(l)), cell({ v: l && l.autoneg ? (l.autoneg === 'on' ? 'Enabled' : 'Disabled') : '—' }),
          { v: up ? speedWords((x.r || {}).rlifPresentHighSpeed) : '—', mono: true }, cell({ v: l && l.flow ? (l.flow === 'off' ? 'Disabled' : 'Enabled') : '—' }),
          cell(x.pf && x.pf.prot ? { v: x.pf.prot.on ? 'Protected' : 'Unprotected' } : none)];
      }
      case 'vlans': {
        if (sw.l2l3 === 'L3') return [{ v: 'Layer 3' }, none, lagCell];
        const pvid = String((sw.untagged || [])[0] || '');
        const tagged = (sw.tagged || []).filter((v) => String(v) !== pvid);
        const words = (sw.untagged || []).map((v) => v + 'U' + (String(v) === pvid ? 'P' : '')).concat(tagged.length > 8 ? [rangeOf(tagged) + ' T'] : tagged.map((v) => v + 'T'));
        const oper = (words.length ? words.join(', ') : '') || '—';
        return [{ v: sentenceCase(sw.mode || '') || '—' }, { v: oper }, { v: x.st.up ? oper : '—' }, lagCell];
      }
      case 'poe': {
        if (!x.pf) return all(wait);
        const p = x.pf.poe;
        if (!p) return all(none);
        const fault = poeFaultAt(p.detection, x.st.up);
        return [enWord(!!p.admin),
          { pill: !p.admin ? 'idle' : (fault ? 'crit' : (p.detection === 'deliveringPower' ? 'good' : 'idle')), v: !p.admin ? 'Off' : sentenceCase(poeStatusWords(p.detection, x.st.up)) },
          { v: p.timeRange || '' }, { v: sentenceCase(p.priority || '') || '—' }, { v: p.limitMw ? String(p.limitMw) : '—', mono: true }, { v: p.powerClass == null ? '' : String(p.powerClass) },
          enWord(p.forceOn), enWord(p.fourPair), { v: p.maxMw || p.operLimitMw ? String(p.maxMw || p.operLimitMw) : '—', mono: true }, { v: String(p.powerMw || 0), mono: true }, { v: POE_TYPE_WORDS[p.poeType] || '—' }];
      }
      case 'security': {
        if (!x.pf) return all(wait);
        const k = x.pf.lock;
        if (!k) return all(none);
        return [{ pill: k.locked ? 'warn' : 'idle', v: k.locked ? 'Locked' : 'Unlocked' }, { v: LOCK_WORDS[k.mode] || k.mode || '—' }, { v: k.maxMacs == null ? '—' : String(k.maxMacs) },
          { v: LOCK_ACTION_WORDS[k.action] || '—' }, enWord(k.trap), { v: k.trapFreqSec == null ? '—' : String(k.trapFreqSec) }];
      }
      case 'stp': {
        if (x.stp === null) return all(wait);
        const r = x.stp;
        if (!r) return all(none);
        const n = x.run || {};
        const txt = (c) => ({ v: c == null ? '' : String(dv(c)), mono: true });
        return [enWord(r.enabled !== false), { v: r.edge ? 'Enabled' : (r.autoEdge ? 'Auto' : 'Disabled') }, enWord(!!r.rootGuard), enWord(!!r.bpduGuard),
          { v: STP_BPDU_WORDS[r.bpduHandling] || '—' }, { v: x.st.up ? sentenceCase(STP_ROLE_WORDS[r.role] || r.role || '') || '—' : 'Disabled' },
          { v: r.cost == null ? '—' : String(r.cost), mono: true }, { v: r.priority == null ? '—' : String(r.priority), mono: true },
          { v: n.dot1dStpPortState ? STP_STATE_WORDS[Number(n.dot1dStpPortState.value)] || '' : '' }, txt(n.dot1dStpPortDesignatedBridge), txt(n.dot1dStpPortDesignatedPort), txt(n.dot1dStpPortDesignatedCost), txt(n.dot1dStpPortForwardTransitions), lagCell];
      }
      case 'rstp': {
        if (x.stp === null) return all(wait);
        const r = x.stp;
        if (!r) return all(none);
        const n = x.run || {};
        const d = (s._stpSet && s._stpSet.data) || {};
        return [{ v: r.p2p === 'on' ? 'Enabled' : (r.p2p === 'off' ? 'Disabled' : 'Auto') }, enWord(n.p2p ? Number(n.p2p.value) === 1 : null),
          { v: x.st.up ? sentenceCase(STP_ROLE_WORDS[r.role] || r.role || '') || '—' : 'Disabled' }, { v: String(STP_MODE_WORDS[d.mode] || '').replace(/^Rapid STP$/, 'RSTP') },
          enWord(r.operEdge), { v: n.dot1dStpPortState ? STP_STATE_WORDS[Number(n.dot1dStpPortState.value)] || '' : '' }];
      }
      case 'storm': {
        if (!x.pf) return all(wait);
        const st = x.pf.storm;
        if (!st) return all(none);
        const kind = (...ks) => {
          const k = ks.find((n) => ((st.traffic || {})[n] || {}).rate > 0) || ks[0];
          const r = (st.traffic || {})[k] || {};
          const on = r.rate > 0;
          return [enWord(on)].concat(ks.length > 1 ? [{ v: sentenceCase(STORM_MCAST_WORDS[k]) }] : [],
            { v: on ? grouped(r.rate) + (r.unit === 'percent' ? '%' : ' kbits/sec') : '—' }, enWord(/trap/i.test(r.action || '')), enWord(/shutdown/i.test(r.action || '')));
        };
        return kind('unknownUnicast').concat(kind('multicastAll', 'multicastRegistered', 'multicastUnregistered'), kind('broadcast'));
      }
      case 'lldp': {
        if (!x.pf) return all(wait);
        const l = x.pf.lldp;
        if (!l) return all(none);
        const sends = [];
        for (const set of ['basic', 'dot3']) for (const k of (l.sends && l.sends[set]) || []) { const it = LLDP_ITEMS[set].find(([id]) => id === k); if (it) sends.push(it[1]); }
        return [{ v: LLDP_WORDS[l.admin] || l.admin || '—' }, enWord(l.notify), { v: sends.join(', ') }, { v: LLDP_MGMT_WORDS[l.mgmtAddress] || '—' }];
      }
      case 'udld': {
        if (!x.pf) return all(wait);
        const u = x.pf.udld;
        if (!u) return all(none);
        return [{ v: UDLD_WORDS[u.admin] || sentenceCase(u.admin || '') || '—' },
          { v: u.state ? sentenceCase(u.state) : '—', pill: u.state === 'shutdown' ? 'crit' : undefined }, { v: String(u.neighbours == null ? '' : u.neighbours) }];
      }
      case 'green': {
        if (!x.pf) return all(wait);
        const g = x.pf.green, e = x.pf.eee;
        const kind = (k) => (g && g[k] ? [enWord(g[k].admin), enWord(g[k].oper), { v: g[k].reason && g[k].reason !== 'unknown' ? sentenceCase(GREEN_REASON_WORDS[g[k].reason] || g[k].reason) : '' }] : [none, none, none]);
        return kind('energyDetect').concat(kind('shortReach'), { v: (g && CABLE_WORDS[g.cable]) || '—' },
          e ? [enWord(e.admin), enWord(e.oper), enWord(e.lldpAdmin), enWord(e.lldpOper), { v: e.remote ? 'Yes' : 'No' }] : [none, none, none, none, none]);
      }
      case 'oui': {
        const v = x.voice;
        if (!v) return all(none);
        const on = Number(dv(v.vlanVoiceOUIBasedPortEnable)) === 1 || /true/i.test(String(dv(v.vlanVoiceOUIBasedPortEnable)));
        const code = (c) => Number(String(dv(c)).replace(/\D/g, ''));
        return [enWord(on), { v: code(v.vlanVoiceOUIBasedPortCurrentMembership) === 1 ? 'Active' : 'Inactive' },
          { v: code(v.vlanVoiceOUIBasedPortQosMode) === 2 ? 'All' : 'Telephony Source MAC Address' }];
      }
      case 'defcos': return x.qos === null ? [wait] : [x.qos && x.qos.defaultCos != null ? { v: String(x.qos.defaultCos), mono: true } : none];
      case 'qos': return x.qos === null ? [wait] : [x.qos ? enWord(!!x.qos.trust) : none];
      case 'dhcptrust': return [x.trust ? { v: x.trust.dhcp ? 'Yes' : 'No' } : wait];
      case 'arptrust': return [x.trust ? { v: x.trust.arp ? 'Yes' : 'No' } : wait];
      case 'ipsgport': return x.trust ? [enWord(x.ipsg), { v: x.trust.dhcp ? 'Yes' : 'No' }] : [wait, wait];
      case 'dot1xhost': { const d1 = x.detail.dot1x; const o = d1 && HOSTMODE_OPTS.find((y) => y.value === Number(d1.hostModeCode)); 
        const n = x.pf && x.pf.d1;
        // The switch counts violations in Single Host mode alone.
        return [o ? { v: o.label } : none].concat(!x.pf ? [wait, wait, wait, wait] : (n ? [{ v: D1X_VIOLATION[n.violation] || '—' }, enWord(n.violationTrap), { v: n.violationTrapSec == null ? '—' : String(n.violationTrapSec), mono: true }, { v: n.violations == null ? '—' : String(n.violations), mono: true }] : [none, none, none, none])); }
      case 'dot1x': {
        const d1 = x.detail.dot1x;
        if (!d1) return all(none);
        const m = Number(d1.methodCode);
        const has = (bit) => (d1.methodCode == null ? none : enWord(D1X_METHOD_SETS[bit].includes(m)));
        const n = (x.pf && x.pf.d1) || null;
        const cell = (f) => (!x.pf ? wait : (n ? f(n) : none));
        const num = (v, zero) => ({ v: v == null ? '—' : (zero && !v ? zero : String(v)), mono: true });
        const guest = (s.health && s.health.scalars && s.health.scalars.rldot1xGuestVlanPorts) || null;
        const guestHex = guest ? String(guest.value !== undefined ? guest.value : guest.display || '').replace(/0x|\s|\(hex\)|"/gi, '') : '';
        return [{ v: sentenceCase(String(d1.status || '')) || '—' }, { v: D1X_CONTROL_WORDS[d1.control] || sentenceCase(d1.control || '') || '—' },
          cell((y) => ({ v: D1X_DIRECTION[y.direction] || '—' })), cell((y) => ({ v: D1X_RADIUS_VLAN[y.radiusVlan] || '—' })), enWord(portBitSet(guestHex, x.ifx)), cell((y) => enWord(y.openAccess)),
          has('eapol'), has('mac'), has('web'),
          cell((y) => enWord(y.reauth)), cell((y) => num(y.reauthSec)), cell((y) => ({ v: camelWords(y.state || '') || '—' })), cell((y) => ({ v: y.timeRange ? y.timeRange + (y.timeRangeActive ? ', active' : ', inactive') : '' })),
          cell((y) => enWord(!!y.credential)), cell((y) => ({ v: y.credential || '', mono: true })),
          cell((y) => num(y.maxLogins, 'Infinite')), cell((y) => num(y.silenceSec, 'Infinite')), cell((y) => num(y.maxHosts, 'Infinite')), cell((y) => num(y.quietSec)), cell((y) => num(y.txSec)), cell((y) => num(y.maxReq)), cell((y) => num(y.suppSec)), cell((y) => num(y.serverSec))];
      }
    }
    return [];
  }

  // ---- the panel ----

  function paintEveryPortPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h || !(h.interfaces || []).length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for the switch’s ports…')); p._epShape = 'wait'; return; }
    const view = epView(s, p);
    if (!s._ktReconcile && s.target) for (const k of view.readers) panelEnsure(s, k);
    const E = epPorts(s);
    const shape = view.key + ':' + view.readers.map((k) => (E.ready[k] ? 1 : 0)).join('');
    if (s._ktReconcile && p._epShape !== shape) { s._ktStructural = true; return; }
    p._epShape = shape;
    const ready = view.readers.every((k) => E.ready[k]);
    const from = (E1) => (view.lags === 'only' ? E1.lags : (view.lags ? E1.list.concat(E1.lags) : E1.list));
    const list = from(E).filter((x) => !view.only || !ready || view.only(x));
    const spec = epColumns(view.key);
    if (!s._ktReconcile && view.key === 'vlans') body.appendChild(el('p', 'lead', 'T - Tagged member, U - Untagged member, P - PVID'));
    // Opens the same form from the row and from the Edit button.
    const open = (x) => openPortDetail(s, x.detail, { focus: view.focus || view.key });
    mountInto(body, s, p, 'ep:' + view.key, [view.lags === 'only' ? 'LAG' : (view.lags ? 'Interface' : 'Port')].concat(spec.cols, s.target ? [''] : []), list.map((x) => ({
      key: 'p:' + x.ifx, vlans: portVlansOf(x),
      cells: [{ v: x.name, click: { open: () => open(x) } }].concat(epCells(s, view.key, x),
        s.target ? [{ cellNode: actGroup([actBtn('Edit', () => open(x), '', 'Edit ' + x.name)]), sig: 'e' }] : [])
    })), {
      // The switch's Port to VLAN page: the ports in one VLAN.
      filter: view.key === 'vlans' ? [{ label: 'VLAN ID', kind: 'select', of: (r) => r.vlans, options: (h.vlans || []).map((v) => String(v.index)) }] : null,
      groups: spec.groups ? [['', 1]].concat(spec.groups, s.target ? [['', 1]] : []) : null,
      editMany: (keys) => {
        const by = new Map(from(epPorts(s)).map((x) => ['p:' + x.ifx, x]));
        openBulkChange(s, view, keys.map((k) => by.get(k)).filter(Boolean));
      }
    });
    if (view.key === 'ipsgport' && !s._ktReconcile) body.appendChild(el('div', 'card-sub', 'DHCP Snooping must be enabled for IP Source Guard to operate. IP Source Guard operates only on DHCP Snooping untrusted interfaces.'));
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
  const leaveSelect = (options) => { const sel = selectInput([{ label: 'Leave as it is', value: '' }].concat(options), ''); sel._words = options.length <= 5; return sel; };
  const LEAVE_ON = [{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }];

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
    { id: 'range', label: 'Time Range Name', ranges: true },
    { id: 'autoneg', label: 'Auto Negotiation', opts: [['1', 'Enable'], ['2', 'Disable']] },
    { id: 'speed', label: 'Administrative Port Speed', opts: [['10m', '10M'], ['100', '100M'], ['1000', '1000M'], ['2500', '2.5G'], ['5000', '5G'], ['10', '10G']], live: 'Operational Port Speed' },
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
      if (f.ranges) {
        // One list for Time Range and its name: None turns it off.
        const names = ((s._ports && s._ports.data) || {}).timeRanges || [];
        ctl[f.id] = leaveSelect([{ value: '-', label: 'None' }].concat(names.map((n) => ({ value: '=' + n, label: n }))));
        sec.body.appendChild(field(f.label, ctl[f.id]));
        if (one) sec.body.appendChild(field('Operational Time Range State', el('span', 'set-value', rangeStateWords(one.pf && one.pf.link))));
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
          // 10 is 10M on a gigabit port and 10G on a faster one.
          const ten = k === 'speed' && tenIsMegabits(st.speeds, one.name);
          const hit = f.opts.find(([v]) => (st[k] === 10 && k === 'speed' ? v === (ten ? '10m' : '10') : Number(v) === st[k]));
          // Offer only the speeds this port runs at.
          if (k === 'speed' && st.speeds) for (const o of Array.from(ctl.speed.options || [])) if (o.value && !(o.value === '10m' ? ten : st.speeds.has(Number(o.value)) && !(ten && o.value === '10'))) o.remove();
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
        if (want.speed === '10m' || want.speed === '10') {
          const ten = tenIsMegabits((await fetchIfSettings(s, x.ifx, ['caps'])).speeds, x.name);
          if (ten !== (want.speed === '10m')) return { ok: false, error: 'does not run at ' + (ten ? '10G' : '10M') };
        }
        // Auto negotiation first: it decides whether a speed and duplex hold.
        for (const k of PORT_EDIT_IF) {
          if (!want[k]) continue;
          const label = PORT_EDIT_FIELDS.find((f) => f.id === k).label.toLowerCase();
          if ((bad = await step(label, snmpSetResult(s, { oid: IFSET[k].oid + '.' + x.ifx, type: 'Integer', value: parseInt(want[k], 10) })))) return bad;
        }
        for (const k of PORT_EDIT_LINK) {
          if (!want[k]) continue;
          const label = PORT_EDIT_FIELDS.find((f) => f.id === k).label.toLowerCase();
          if ((bad = await step(label, snmpSetResult(s, { oid: LINK_OIDS[k] + '.' + x.ifx, type: 'Integer', value: Number(want[k]) })))) return bad;
        }
        if (want.range) {
          const name = want.range === '-' ? '' : want.range.slice(1);
          if (name !== ((x.pf && x.pf.link && x.pf.link.timeRange) || '') && (bad = await step('time range', sidePost('/api/ports/time-range', { target: s.target, ifIndex: x.ifx, name })))) return bad;
        }
        if (want.protected) {
          if (want.protected === '1' && x.uplink) return { ok: false, error: 'faces ' + x.uplink + ', so it is not made a protected port here' };
          if ((bad = await step('protected port', sidePost('/api/ports/protected', { target: s.target, ifIndex: x.ifx, on: want.protected === '1' })))) return bad;
        }
        return { ok: true };
      }, () => Promise.all([refreshTables(s, ['interfaces']), want.protected || want.range ? panelLoad(s, 'portfeatures') : null]), done);
    }, { when: () => { const w = picked(); return w.admin === 'down' || !!(w.autoneg || w.speed || w.duplex); }, danger: true,
      confirmText: () => (picked().admin === 'down' ? 'Tap again to set them Down' : 'Tap again to apply'),
      explain: 'The links on these ports drop while the change is made.' });
    return finish();
  }

  function openBulkChange(s, view, ports) {
    const far = view.risky ? ports.filter((x) => x.uplink) : [];
    openTabbedPopout(s, view.label + ' · ' + nOf(ports.length, view.lags ? 'interface' : 'port'), [{ label: view.label, fill: (pane, close) => {
      if (far.length) pane.appendChild(el('div', 'warnline', far.map((x) => x.name).join(', ') + ' ' + view.risky));
      buildBulkForm(s, view.form || view.key, ports, pane, close);
    } }], []);
  }

  function buildBulkForm(s, key, ports, pane, close) {
    const done = () => { if (close) close(); else { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); } };
    const sec = formSection(ports.map((x) => x.name).join(', '));
    sec.sec.classList.add('says-which');   // the only place that names the ports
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
      const mode = wordsInput([{ label: 'Access: one VLAN, untagged', value: 'access' }, { label: 'Trunk: several VLANs, tagged', value: 'trunk' }], 'access');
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

    // Every other form is a list of fields (BULK_FORMS): each starts at "Leave
    // as it is", and only the ones picked are written.
    const def = BULK_FORMS[key];
    if (!def) return null;
    sec.body.classList.add('form-col');
    const ctl = {};
    for (const f of def.fields) {
      if (f.head) { sec.body.appendChild(subHead(f.head, '').node); continue; }
      if (f.num) { ctl[f.id] = textInput('', 'Leave as it is'); ctl[f.id].size = 14; ctl[f.id].inputMode = 'numeric'; sec.body.appendChild(field(f.label, numberHint(ctl[f.id], f.hint))); continue; }
      ctl[f.id] = leaveSelect(f.opts());
      sec.body.appendChild(field(f.label, ctl[f.id]));
    }
    if (def.note) note(def.note);
    const picked = () => Object.fromEntries(Object.keys(ctl).map((k) => [k, ctl[k].value.trim()]).filter(([, v]) => v !== ''));
    withConfirm(apply, (e) => {
      const v = picked();
      if (!Object.keys(v).length) { nothing(); return; }
      for (const f of def.fields) {
        if (f.num && v[f.id] != null && !(/^\d+$/.test(v[f.id]) && Number(v[f.id]) >= f.num[0] && Number(v[f.id]) <= f.num[1])) {
          toast(f.label + ' takes a whole number from ' + f.num[0] + ' to ' + f.num[1] + '.', 'error'); return;
        }
      }
      bulkRun(s, e.currentTarget, 'Change ' + def.what, ports, async (x) => def.write(s, x, v), () => def.settle(s), done);
    }, { when: () => !!(def.risky && def.risky(picked())), danger: true, confirmText: 'Tap again to apply', explain: def.risk });
    return finish();
  }

  const leaveOn = () => LEAVE_ON;
  const leaveYes = () => [{ label: 'Yes', value: '1' }, { label: 'No', value: '0' }];
  const wordOpts = (words) => () => Object.keys(words).map((k) => ({ label: words[k], value: k }));
  const sendTo = (s, path, x, body) => sidePost(path, Object.assign({ target: s.target, ifIndex: x.ifx }, body)).then(bulkOk);
  const readPorts = (s) => panelLoad(s, 'portfeatures');
  const readSec = (s) => panelLoad(s, 'security');
  // The three kinds of traffic on Storm Control Settings, in its order.
  const STORM_KINDS = [['uu', 'Unknown Unicast', ['unknownUnicast']], ['mc', 'Multicast', ['multicastAll', 'multicastRegistered', 'multicastUnregistered']], ['bc', 'Broadcast', ['broadcast']]];

  // Port Authentication's numbers, in the dialog's order: 0 is the page's Infinite.
  const D1X_NUMBERS = [
    { id: 'reauthSec', label: 'Reauthentication period', min: 300, max: 2147483647, unit: 'sec', hint: 'sec (Range: 300 - 2147483647, Default: 3600)' },
    { id: 'maxLogins', label: 'Maximum WBA login attempts', min: 3, max: 10, zero: true, hint: '(Range: 3 - 10, 0 for Infinite)' },
    { id: 'silenceSec', label: 'Maximum WBA silence period', min: 60, max: 65535, zero: true, hint: 'sec (Range: 60 - 65535, 0 for Infinite)' },
    { id: 'maxHosts', label: 'Max hosts', min: 1, max: 2147483647, zero: true, hint: '(Range: 1 - 2147483647, 0 for Infinite; needs Multiple Sessions host authentication)' },
    { id: 'quietSec', label: 'Quiet period', min: 10, max: 65535, hint: 'sec (Range: 10 - 65535, Default: 60)' },
    { id: 'txSec', label: 'Resending EAP', min: 1, max: 65535, hint: 'sec (Range: 1 - 65535, Default: 30)' },
    { id: 'maxReq', label: 'Max EAP requests', min: 1, max: 10, hint: '(Range: 1 - 10, Default: 2)' },
    { id: 'eapRetries', label: 'EAP max retries', min: 1, max: 10, hint: '(Range: 1 - 10, Default: 2)' },
    { id: 'eapTimeoutSec', label: 'EAP timeout', min: 1, max: 65535, hint: 'sec (Range: 1 - 65535, Default: 30)' },
    { id: 'suppSec', label: 'Supplicant timeout', min: 1, max: 65535, hint: 'sec (Range: 1 - 65535, Default: 30)' },
    { id: 'serverSec', label: 'Server timeout', min: 1, max: 65535, hint: 'sec (Range: 1 - 65535, Default: 30)' },
    { id: 'heldSec', label: 'Supplicant held timeout', min: 1, max: 65535, hint: 'sec (Range: 1 - 65535, Default: 60)' }
  ];
  const LLDP_MGMT_OPTS = [{ label: LLDP_MGMT_WORDS.auto, value: 'auto' }, { label: LLDP_MGMT_WORDS.none, value: 'none' }];
  // The picked 802.1X port settings as /api/ports/dot1x takes them.
  const d1xBody = (v, keys) => {
    const b = {};
    for (const k of keys) if (v[k] != null && v[k] !== '') b[k] = ['openAccess', 'reauth', 'violationTrap'].includes(k) ? v[k] === '1' : (/^\d+$/.test(v[k]) ? Number(v[k]) : v[k]);
    return b;
  };

  /**
   * One form for several ports, for each table: `fields` are the Edit
   * dialog's own, in its order and words; write(s, port, picked) sends what
   * was picked for one port and says { ok } or { skip }; risky(picked) asks
   * for a second tap.
   */
  const BULK_FORMS = {
    poe: { what: 'PoE', settle: readPorts, risk: 'Devices powered by these ports switch off.', risky: (v) => v.admin === '0' || v.admin === 'bounce',
      fields: [{ id: 'admin', label: 'Administrative status', opts: () => LEAVE_ON.concat([{ label: 'Restart: off, then on', value: 'bounce' }]) },
        { id: 'priority', label: 'Priority level', opts: () => [{ label: 'Critical', value: 'critical' }, { label: 'High', value: 'high' }, { label: 'Low', value: 'low' }] },
        { id: 'force', label: 'Force power', opts: leaveOn }],
      note: 'When the switch runs short of power it cuts low-priority ports first.',
      write: async (s, x, v) => {
        const row = x.pf && x.pf.poe;
        if (!row) return { skip: true };
        const at = { target: s.target, group: row.group, port: row.port };
        if (v.admin === 'bounce') {
          s._ifWriteUntil = Date.now() + 12000;
          const r = bulkOk(await apiPost('/api/port/poe', Object.assign({ action: 'bounce' }, at)));
          if (!r.ok) return r;
        }
        const b = {};
        if (v.admin && v.admin !== 'bounce') b.admin = v.admin === '1';
        if (v.priority) b.priority = v.priority;
        if (v.force) b.forceOn = v.force === '1';
        return Object.keys(b).length ? sidePost('/api/ports/poe', Object.assign(b, at)).then(bulkOk) : { ok: true };
      } },
    security: { what: 'port security', settle: readPorts, risk: 'Devices the switch has not learned on these ports lose access.', risky: (v) => v.locked === '1',
      fields: [{ id: 'locked', label: 'Interface status (lock)', opts: leaveOn }, { id: 'mode', label: 'Learning mode', opts: wordOpts(LOCK_WORDS) },
        { id: 'max', label: 'Max no. of addresses allowed', num: [0, 256], hint: '(Range: 0 - 256, Default: 1)' },
        { id: 'action', label: 'Action on violation', opts: wordOpts(LOCK_ACTION_WORDS) }, { id: 'trap', label: 'Trap', opts: leaveOn },
        { id: 'freq', label: 'Trap frequency', num: [1, 1000000], hint: 'sec (Range: 1 - 1000000, Default: 10)' }],
      note: 'Don\u2019t lock the port this PC reaches the switch through.',
      write: async (s, x, v) => {
        if (v.locked === '1' && x.uplink) return { ok: false, error: 'faces ' + x.uplink + ', so it is not locked here' };
        const b = {};
        if (v.locked) b.locked = v.locked === '1';
        if (v.mode) b.mode = v.mode;
        if (v.max) b.maxMacs = Number(v.max);
        if (v.action) b.action = v.action;
        if (v.trap) b.trap = v.trap === '1';
        if (v.freq) b.trapFreqSec = Number(v.freq);
        return sendTo(s, '/api/ports/security', x, b);
      } },
    dhcptrust: { what: 'trusted interfaces', settle: readSec, fields: [{ id: 'on', label: 'Trusted interface', opts: leaveYes }],
      note: 'Trust the ports toward your DHCP server and your other switches.',
      write: (s, x, v) => sendTo(s, '/api/security/dhcp-trust', x, { on: v.on === '1' }) },
    arptrust: { what: 'trusted interfaces', settle: readSec, fields: [{ id: 'on', label: 'Trusted interface', opts: leaveYes }],
      note: 'ARP packets on a trusted interface are not checked. Trust the ports toward your other switches.',
      write: (s, x, v) => sendTo(s, '/api/security/arp-trust', x, { on: v.on === '1' }) },
    ipsgport: { what: 'IP Source Guard', settle: readSec, fields: [{ id: 'on', label: 'IP Source Guard', opts: leaveOn }],
      risky: (v) => v.on === '1', risk: 'Devices on these ports without a binding lose access.',
      write: (s, x, v) => sendTo(s, '/api/security/ipsg-port', x, { on: v.on === '1' }) },
    dot1x: { what: 'port authentication', settle: (s) => Promise.all([refreshTables(s, ['dot1xPortCfg', 'dot1xPortMethod']), readPorts(s)]),
      risky: (v) => !!v.ctl, risk: 'Devices on these ports may lose access.',
      fields: [{ id: 'ctl', label: 'Administrative port control', opts: () => CONTROL_OPTS.map((o) => ({ label: o.label, value: String(o.value) })) },
        { id: 'direction', label: 'Control direction', opts: wordOpts(D1X_DIRECTION) }, { id: 'openAccess', label: 'Open access', opts: leaveOn },
        { id: 'eapol', label: '802.1x based authentication', opts: leaveOn }, { id: 'mac', label: 'MAC based authentication', opts: leaveOn }, { id: 'web', label: 'Web based authentication', opts: leaveOn },
        { id: 'reauth', label: 'Periodic reauthentication', opts: leaveOn }].concat(D1X_NUMBERS.map((f) => ({ id: f.id, label: f.label, num: [f.zero ? 0 : f.min, f.max], hint: f.hint }))),
      note: 'Don\u2019t ask 802.1X on the port this PC reaches the switch through.',
      write: async (s, x, v) => {
        const d1 = x.detail.dot1x;
        if (!d1) return { skip: true };
        const more = d1xBody(v, ['direction', 'openAccess', 'reauth'].concat(D1X_NUMBERS.map((f) => f.id)));
        if (Object.keys(more).length) { const r = await sendTo(s, '/api/ports/dot1x', x, more); if (!r.ok) return r; }
        if (v.ctl) {
          const r = bulkOk(await snmpSetResult(s, { oid: DOT1X_CONTROL_OID + '.' + x.ifx, type: 'Integer', value: Number(v.ctl) }));
          if (!r.ok) return r;
        }
        if (v.eapol || v.mac || v.web) {
          const cur = d1.methodCode == null ? 1 : Number(d1.methodCode);
          const on = (k) => (v[k] ? v[k] === '1' : D1X_METHOD_SETS[k].includes(cur));
          const code = [1, 2, 3, 4, 5, 6, 7].find((n) => Object.keys(D1X_METHOD_SETS).every((k) => D1X_METHOD_SETS[k].includes(n) === on(k)));
          if (!code) return { ok: false, error: 'needs at least one way to authenticate' };
          return bulkOk(await snmpSetResult(s, { oid: PORT_METHOD_OID + '.' + x.ifx, type: 'Integer', value: code }));
        }
        return { ok: true };
      } },
    dot1xhost: { what: 'host authentication', settle: (s) => Promise.all([refreshTables(s, ['dot1xPortCfg', 'dot1xHostMode']), readPorts(s)]),
      fields: [{ id: 'mode', label: 'Host authentication', opts: () => HOSTMODE_OPTS.map((o) => ({ label: o.label, value: String(o.value) })) },
        { head: 'Single Host Violation Settings' }, { id: 'violation', label: 'Action on violation', opts: wordOpts(D1X_VIOLATION) }, { id: 'violationTrap', label: 'Traps', opts: leaveOn },
        { id: 'violationTrapSec', label: 'Trap frequency', num: [1, 1000000], hint: 'sec (Range: 1 - 1000000, Default: 10)' }],
      // The switch takes a new host mode only while the port is force-authorized,
      // so its control is set to that and put back.
      write: async (s, x, v) => {
        const d1 = x.detail.dot1x;
        if (!d1) return { skip: true };
        const more = d1xBody(v, ['violation', 'violationTrap', 'violationTrapSec']);
        // The violation settings are the Single Host mode's: the switch refuses
        // them in another, so they go after a change to it.
        const violation = async () => (Object.keys(more).length ? sendTo(s, '/api/ports/dot1x', x, more) : { ok: true });
        if (Object.keys(more).length && String(v.mode || d1.hostModeCode) !== '1') return { ok: false, error: 'the violation settings need Single Host authentication' };
        if (!v.mode) return violation();
        const ctl = (n) => snmpSetResult(s, { oid: DOT1X_CONTROL_OID + '.' + x.ifx, type: 'Integer', value: n }).then(bulkOk);
        const was = Number(d1.controlCode);
        if (was !== 3) { const r = await ctl(3); if (!r.ok) return r; }
        const res = bulkOk(await snmpSetResult(s, { oid: SWIF_HOSTMODE_OID + '.' + x.ifx, type: 'Integer', value: Number(v.mode) }));
        if (was !== 3) { const r = await ctl(was); if (!r.ok) return { ok: false, error: 'port control not put back: ' + r.error }; }
        return res.ok ? violation() : res;
      } },
    storm: { what: 'storm control', settle: readPorts, note: 'Traffic of that kind above the rate is dropped.',
      fields: STORM_KINDS.flatMap(([k, title]) => [{ head: title + ' Storm Control' }, { id: k + 'On', label: 'Storm control state', opts: leaveOn },
        { id: k + 'Rate', label: 'Rate threshold', num: [1, 1000000], hint: 'kbits/sec (Range: 1 - 1000000)' },
        { id: k + 'Trap', label: 'Trap on storm', opts: leaveOn }, { id: k + 'Shut', label: 'Shutdown on storm', opts: leaveOn }]),
      write: async (s, x, v) => {
        const tr = x.pf && x.pf.storm && (x.pf.storm.traffic || {});
        if (!tr) return { skip: true };
        for (const [k, , names] of STORM_KINDS) {
          const name = names.find((n) => (tr[n] || {}).rate > 0) || names[0];
          const now = tr[name] || {};
          const b = {};
          if (v[k + 'On'] === '0') b.rate = 0;
          else if (v[k + 'Rate']) { b.rate = Number(v[k + 'Rate']); b.unit = 'kbps'; } else if (v[k + 'On'] === '1' && !(now.rate > 0)) { b.rate = 100000; b.unit = 'kbps'; }
          if (v[k + 'Trap'] || v[k + 'Shut']) {
            const has = (id, re) => (v[k + id] ? v[k + id] === '1' : re.test(now.action || ''));
            const t = has('Trap', /trap/i), d = has('Shut', /shutdown/i);
            b.action = t && d ? 'trapAndShutdown' : (t ? 'trap' : (d ? 'shutdown' : 'none'));
          }
          if (!Object.keys(b).length) continue;
          const r = await sendTo(s, '/api/ports/storm', x, Object.assign({ traffic: name }, b));
          if (!r.ok) return r;
        }
        return { ok: true };
      } },
    lldp: { what: 'LLDP', settle: readPorts, fields: [{ id: 'mode', label: 'Administrative status', opts: wordOpts(LLDP_WORDS) }, { id: 'notify', label: 'SNMP notification', opts: leaveOn },
        { id: 'mgmt', label: 'Advertisement mode', opts: () => LLDP_MGMT_OPTS }],
      note: 'What LLDP sends is chosen port by port. The advertisement mode says whether it includes the switch\u2019s management address.',
      write: (s, x, v) => (x.pf && x.pf.lldp ? sendTo(s, '/api/ports/discovery', x, Object.assign({}, v.mode ? { lldp: v.mode } : {}, v.notify ? { lldpNotify: v.notify === '1' } : {}, v.mgmt ? { lldpMgmt: v.mgmt } : {})) : { skip: true }) },
    udld: { what: 'UDLD', settle: readPorts, fields: [{ id: 'mode', label: 'UDLD state', opts: wordOpts(UDLD_WORDS) }],
      note: 'Aggressive shuts the port down when the other end stops answering; normal only reports it. The other end must run UDLD too.',
      write: (s, x, v) => (x.pf && x.pf.udld ? sendTo(s, '/api/ports/udld/port', x, { mode: v.mode }) : { skip: true }) },
    green: { what: 'Green Ethernet', settle: readPorts,
      fields: [{ id: 'energyDetect', label: 'Energy detect', opts: leaveOn }, { id: 'shortReach', label: 'Short reach', opts: leaveOn }, { id: 'eee', label: '802.3 Energy Efficient Ethernet (EEE)', opts: leaveOn }, { id: 'eeeLldp', label: '802.3 Energy Efficient Ethernet (EEE) LLDP', opts: leaveOn }],
      note: 'A port takes short reach or EEE, not both. Each also needs turning on for the whole switch, under Properties.',
      write: async (s, x, v) => {
        const g = (x.pf && x.pf.green) || {};
        const jobs = ['energyDetect', 'shortReach'].filter((k) => v[k] && g[k]).map((k) => ['/api/ports/green/port', { kind: k, on: v[k] === '1' }]);
        // EEE goes off before short reach comes on, and on after it is off.
        const eee = v.eee && x.pf && x.pf.eee ? [['/api/ports/discovery', { eee: v.eee === '1' }]] : [];
        const all = (v.eee === '0' ? eee.concat(jobs) : jobs.concat(eee)).concat(v.eeeLldp && x.pf && x.pf.eee ? [['/api/ports/discovery', { eeeLldp: v.eeeLldp === '1' }]] : []);
        for (const [path, b] of all) { const r = await sendTo(s, path, x, b); if (!r.ok) return r; }
        return all.length ? { ok: true } : { skip: true };
      } },
    // Telephony OUI on the port (vlanVoiceOUIBasedPortTable), written as the
    // port's own form writes it: the whole row in one PDU.
    oui: { what: 'Telephony OUI', settle: (s) => refreshTables(s, ['voicePorts']),
      fields: [{ id: 'on', label: 'Telephony OUI VLAN membership', opts: () => [{ label: 'Enable', value: '1' }, { label: 'Disable', value: '2' }] },
        { id: 'qos', label: 'Telephony OUI QoS mode', opts: () => [{ label: 'All', value: '2' }, { label: 'Telephony Source MAC Address', value: '1' }] }],
      note: 'A port with Telephony OUI joins the voice VLAN when a phone whose maker is on the Telephony OUI list plugs in.',
      write: async (s, x, v) => {
        if (!x.voice) return { skip: true };
        const vid = parseInt((s.health && s.health.scalars && (s.health.scalars.vlanVoiceAdminVid || {}).value), 10);
        const cur = String(cellValue(x.voice.vlanVoiceOUIBasedPortEnable));
        const wasOn = Number(cur.replace(/\D/g, '')) === 1 || /true/i.test(cur);
        const enabling = v.on === '1' && !wasOn;
        const vb = [];
        const add = (key, type, value) => vb.push({ oid: IFSET[key].oid + '.' + x.ifx, type, value });
        if (enabling && vid >= 1 && vid <= 4094) add('voiceVlanIdx', 'Gauge', vid);
        if (enabling) add('voiceSecure', 'Integer', 2);
        if (v.qos || enabling) add('voiceQos', 'Integer', Number(v.qos || 1));
        if (v.on && (v.on === '1') !== wasOn) add('voiceEnable', 'Integer', Number(v.on));
        return vb.length ? bulkOk(await snmpSetResult(s, vb)) : { skip: true };
      } },
    stp: { what: 'spanning tree', settle: (s) => panelLoad(s, 'stpsettings'), risky: (v) => v.on === '0', risk: 'A loop through these ports is no longer stopped.',
      fields: [{ id: 'on', label: 'STP', opts: leaveOn }, { id: 'edge', label: 'Edge port', opts: () => [{ label: 'Enable', value: 'on' }, { label: 'Auto', value: 'auto' }, { label: 'Disable', value: 'off' }] },
        { id: 'root', label: 'Root guard', opts: leaveOn }, { id: 'guard', label: 'BPDU guard', opts: leaveOn }, { id: 'bpdu', label: 'BPDU handling', opts: wordOpts(STP_BPDU_WORDS) }],
      note: 'An edge port and BPDU guard are for ports with a computer, phone or printer on them. Leave both off on links to other switches.',
      write: async (s, x, v) => {
        if (!x.stp) return { skip: true };
        const b = { target: s.target, port: x.stp.port };
        if (v.on) b.enabled = v.on === '1';
        if (v.edge) { b.edge = v.edge === 'on'; b.autoEdge = v.edge === 'auto'; }
        if (v.guard) b.bpduGuard = v.guard === '1';
        if (v.root) b.rootGuard = v.root === '1';
        if (v.bpdu) b.bpduHandling = v.bpdu;
        return sidePost('/api/stp/port', b).then(bulkOk);
      } },
    rstp: { what: 'RSTP', settle: (s) => panelLoad(s, 'stpsettings'),
      fields: [{ id: 'p2p', label: 'Point-to-point administrative status', opts: () => [{ label: 'Enable', value: 'on' }, { label: 'Disable', value: 'off' }, { label: 'Auto', value: 'auto' }] }],
      write: async (s, x, v) => (x.stp ? sidePost('/api/stp/port', { target: s.target, port: x.stp.port, p2p: v.p2p }).then(bulkOk) : { skip: true }) },
    defcos: { what: 'default CoS', settle: (s) => panelLoad(s, 'qos'), fields: [{ id: 'cos', label: 'Default CoS', opts: () => COS_OPTS }],
      note: 'The priority given to frames that arrive without a VLAN tag. 7 is the highest.',
      write: (s, x, v) => sendTo(s, '/api/qos/port-cos', x, { cos: Number(v.cos) }) },
    qos: { what: 'QoS', settle: (s) => panelLoad(s, 'qos'), fields: [{ id: 'on', label: 'QoS state', opts: leaveOn }],
      note: 'With QoS state on, the port trusts the priority marks of the traffic it gets; off sends all of it as best effort.',
      write: (s, x, v) => sendTo(s, '/api/qos/port-trust', x, { on: v.on === '1' }) }
  };
