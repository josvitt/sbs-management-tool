  // =================================================================
  // 48-cdp.js: the CDP pages the switch's own web page has
  // (Administration > Discovery - CDP): Interface Settings,
  // CDP Local Information and CDP Statistics. Drawn from one server-side
  // reader (SERVER_PANELS `cdpsettings`, reads/cdp.go); CDP Local Information reads
  // one port's TLVs when it is shown (/api/cdp/local).
  // =================================================================

  // s._cdp = { data, ... }
  // data = { enabled, logGlobal: { voice, native, duplex }, ports: [{ ifIndex,
  //   enabled, logVoice, logNative, logDuplex, stats: { in: { v1, v2, total },
  //   out: { v1, v2, total }, badChecksum, otherErrors, overMax } }] }

  const CDP_LOGS = [['logVoice', 'Voice VLAN'], ['logNative', 'Native VLAN'], ['logDuplex', 'Duplex']];
  const onOff = (v) => (v == null ? '' : (v ? 'Enabled' : 'Disabled'));

  // CDP neighbours each port has, from the health read's CDP cache (its
  // index is ifIndex.deviceIndex).
  function cdpNeighbourCounts(s) {
    const n = {};
    for (const r of (s.health && s.health.cdp) || []) {
      const ifx = parseInt(String(r.index || '').split('.')[0], 10);
      if (ifx) n[ifx] = (n[ifx] || 0) + 1;
    }
    return n;
  }

  function cdpInterfaceTab(s, row, name) {
    return { label: 'Interface Settings', fill: (pane) => {
      const sec = formSection(name);
      const status = checkPick([{ value: 'on', label: 'Enable' }], row.enabled ? ['on'] : [], 'CDP Status');
      sec.body.appendChild(field('CDP Status', status.node));
      const logs = CDP_LOGS.map(([k, word]) => {
        const c = checkPick([{ value: 'on', label: 'Enable' }], row[k] ? ['on'] : [], 'Syslog ' + word + ' Mismatch');
        sec.body.appendChild(field('Syslog ' + word + ' Mismatch', c.node));
        return [k, c];
      });
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: row.ifIndex };
        const on = status.values().length > 0;
        if (on !== !!row.enabled) body.enabled = on;
        for (const [k, c] of logs) { const v = c.values().length > 0; if (v !== !!row[k]) body[k] = v; }
        if (Object.keys(body).length === 1) { closePopoutOf(pane)(); return; }
        panelWrite('cdpsettings', e.currentTarget, s, '/api/cdp/interface', body, 'Change CDP on ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A mismatch is logged when a CDP neighbour on this port reports a different voice VLAN, native VLAN or duplex.'));
    } };
  }

  function openCdpPorts(s, rows) {
    const ids = [['enabled', 'CDP Status'], ['logVoice', 'Syslog Voice VLAN Mismatch'], ['logNative', 'Syslog Native VLAN Mismatch'], ['logDuplex', 'Syslog Duplex Mismatch']];
    editSeveral(s, 'cdpsettings', 'Edit CDP Interface Settings', 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), ids.map(([id, label]) => ({ id, label, opts: ON_OFF })),
      (want) => rows.map((r) => [r, onOffDiff(r, want, ids.map(([id]) => id))]).filter(([, b]) => Object.keys(b).length)
        .map(([r, b]) => ['/api/cdp/interface', Object.assign({ ifIndex: r.ifIndex }, b)]));
  }

  function paintCdpIfPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'cdpsettings', 'the CDP interface settings');
    if (!d) return;
    if (!s._ktReconcile && d.enabled === false) body.appendChild(el('div', 'card-sub', 'CDP is off for the whole switch (Discovery - CDP, Properties). These settings take effect when it is on.'));
    const counts = cdpNeighbourCounts(s);
    mountInto(body, s, p, 'cdp:if', ['Interface', 'CDP Status', 'Voice VLAN', 'Native VLAN', 'Duplex', 'No. of Neighbors', ''], (d.ports || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      return {
        key: 'ci:' + r.ifIndex,
        cells: [{ v: name }, { pill: r.enabled ? 'ok' : 'idle', v: onOff(r.enabled) },
          { v: onOff(r.logVoice) }, { v: onOff(r.logNative) }, { v: onOff(r.logDuplex) }, { v: String(counts[r.ifIndex] || 0) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · CDP', [cdpInterfaceTab(s, r, name)], []), null, 'Change CDP on ' + name)]),
            sig: 'ci:' + JSON.stringify([r.enabled, r.logVoice, r.logNative, r.logDuplex]) }]
      };
    }), { editMany: (keys) => openCdpPorts(s, rowsOf(d.ports, keys, (r) => 'ci:' + r.ifIndex)) });
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Reporting conflicts with CDP neighbours: the switch writes a syslog message for each mismatch that is enabled.'));
  }

  // CDP Local Information: what the switch sends by CDP on the chosen port.
  const CDP_POWER_NO_PREFERENCE = 4294967295;
  function cdpLocalRows(x) {
    const na = (v) => (v == null || v === '' ? 'N/A' : String(v));
    const yes = (v) => (v ? 'Yes' : 'No');
    const addr = x.addresses || [];
    const pw = x.power || {};
    const sp = x.sparePair || {};
    return [
      ['Device ID TLV', [['Device ID Type', na(x.deviceIdType)], ['Device ID', na(x.deviceId)]]],
      ['System Name TLV', [['System Name', na(x.sysName)]]],
      ['Address TLV', [['Address 1', na(addr[0])], ['Address 2', na(addr[1])], ['Address 3', na(addr[2])]]],
      ['Port TLV', [['Port ID', na(x.portId)]]],
      ['Capabilities TLV', [['Capabilities', (x.capabilities || []).join(', ') || 'N/A']]],
      ['Version TLV', [['Version', na(x.version)]]],
      ['Platform TLV', [['Platform', na(x.platform)]]],
      ['Native VLAN TLV', [['Native VLAN', na(x.nativeVlan)]]],
      ['Full/Half Duplex TLV', [['Duplex', x.duplex ? x.duplex.charAt(0).toUpperCase() + x.duplex.slice(1) : 'N/A']]],
      ['Appliance TLV', [['Appliance ID', x.applianceId ? String(x.applianceId) : 'N/A'], ['Appliance VLAN ID', x.applianceVlan ? String(x.applianceVlan) : 'N/A']]],
      ['Extended Trust TLV', [['Extended Trust', x.extendedTrust === 'extended trust' ? 'Extended trust' : 'No extended trust']]],
      ['CoS for Untrusted Ports TLV', [['CoS for Untrusted Ports', na(x.cosUntrusted)]]],
      ['Power Available TLV', [['Request ID', na(pw.requestId)], ['Power Management ID', na(pw.managementId)],
        ['Available Power', pw.availableMw == null ? 'N/A' : pw.availableMw + ' milliwatts'],
        ['Management Power Level', pw.managementLevel == null || pw.managementLevel === CDP_POWER_NO_PREFERENCE ? 'No preference' : pw.managementLevel + ' milliwatts']]],
      ['4-Wire Power via MDI (UPOE) TLV', [['4-Pair PoE Supported', yes(sp.supported)], ['Spare Pair Detection/Classification Required', yes(sp.detectionRequired)],
        ['PD Spare Pair Desired State', sp.pdDesired ? 'Enabled' : 'Disabled'], ['PD Spare Pair Operational State', sp.pdOperational ? 'Enabled' : 'Disabled']]]
    ];
  }

  function paintCdpLocalPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'cdpsettings', 'the CDP ports');
    if (!d) return;
    const ports = d.ports || [];
    if (!ports.length) { body.appendChild(el('div', 'card-sub', 'The switch reported no CDP ports.')); return; }
    if (!p._cdpPort || !ports.some((r) => String(r.ifIndex) === p._cdpPort)) p._cdpPort = String(ports[0].ifIndex);
    if (!s._ktReconcile) {
      const sel = selectInput(ports.map((r) => ({ value: String(r.ifIndex), label: portNameOf(s, r.ifIndex) })), p._cdpPort);
      sel.setAttribute('aria-label', 'Interface');
      sel.addEventListener('change', () => { p._cdpPort = sel.value; p._cdpLocal = null; repaintPanel(s, p.key); });
      body.appendChild(field('Interface', sel));
      p._cdpLocalBox = el('div', 'cdp-local');
      body.appendChild(p._cdpLocalBox);
    }
    const box = p._cdpLocalBox;
    const want = p._cdpPort;
    const draw = (x) => {
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read what this port sends.')); return; }
      const rows = [settingRow('cdpstate', 'CDP State', '', { v: x.enabled ? 'Enabled' : 'Disabled' })];
      mountSettings(box, s, p, 'cdp:local:state', rows);
      for (const [title, list] of cdpLocalRows(x)) {
        box.appendChild(subHead(title).node);
        mountSettings(box, s, p, 'cdp:local:' + title, list.map(([label, v]) => settingRow('cl:' + label, label, '', { v })));
      }
    };
    if (p._cdpLocal && p._cdpLocal.port === want) { if (!s._ktReconcile) draw(p._cdpLocal.data); return; }
    clear(box);
    box.appendChild(el('div', 'card-sub', 'Reading what ' + portNameOf(s, Number(want)) + ' sends…'));
    apiPost('/api/cdp/local', { target: s.target, ifIndex: Number(want) }).then(({ ok, body: b }) => {
      if (p._cdpPort !== want) return;
      p._cdpLocal = { port: want, data: ok ? b : null };
      draw(p._cdpLocal.data);
    }).catch(() => draw(null));
  }

  function paintCdpStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'cdpsettings', 'the CDP counters');
    if (!d) return;
    if (!s._ktReconcile) {
      body.appendChild(subHead('CDP Statistics Table', 'Counted since the switch started or the counters were last cleared.', s.target ? [
        headBtn('Clear all counters', (e) => panelWrite('cdpsettings', e.currentTarget, s, '/api/cdp/clear-counters', {}, 'Clear the CDP counters'))] : []).node);
    }
    const n = (v) => (v == null ? '' : String(v));
    mountInto(body, s, p, 'cdp:stats', ['Interface', 'Received V1', 'Received V2', 'Received Total', 'Sent V1', 'Sent V2', 'Sent Total',
      'Illegal Checksum', 'Other Errors', 'Neighbors Over Maximum', ''], (d.ports || []).filter((r) => r.stats).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      const t = r.stats;
      return {
        key: 'cs:' + r.ifIndex,
        cells: [{ v: name }, { v: n(t.in.v1) }, { v: n(t.in.v2) }, { v: n(t.in.total) }, { v: n(t.out.v1) }, { v: n(t.out.v2) }, { v: n(t.out.total) },
          { v: n(t.badChecksum) }, { v: n(t.otherErrors) }, { v: n(t.overMax) },
          { cellNode: actGroup([actBtnConfirm('Clear', (e) => panelWrite('cdpsettings', e.currentTarget, s, '/api/cdp/clear-counters', { ifIndex: r.ifIndex },
            'Clear the CDP counters of ' + name), '', 'Clear ' + name + '’s CDP counters')]), sig: 'cs:' + JSON.stringify(t) }]
      };
    }));
  }
