  // =================================================================
  // 39-drops.js: Watch > Drops and hardware. Read-only views of what the
  // switch dropped and how full its hardware is: drops in each port's
  // queues, storm control drops and the hardware tables. The PoE card and
  // the SFP modules drawn here sit on Health: PoE under the front panel,
  // the SFP modules as a section of Health and Power.
  // =================================================================

  // Keyed panels with a server-side reader (standard B1 family b2). Queue
  // Statistics, Storm Control Statistics, Hardware Resource Utilization and
  // Health and Power's Optical Module Status draw from
  // SERVER_PANELS.watch (switch-watch.js), read with every full collection
  // because its counters move. PoE (on Health) draws from the Port
  // features reader (switch-ports.js readPoe), which already carries the
  // 802.3bt detail, so it costs the switch nothing more.
  //
  // s._watch = { data, fetchedAt, loading, liveAt, collected }
  // data = { queues: [{ ifIndex, queues: [{ queue, txPackets, droppedPackets }] }],
  //   storm: [{ ifIndex, traffic, droppedBytes, lastDrop }],
  //   sfp: [{ ifIndex, port (its ifName, when a module is in), module: { vendor, kind, serial } | null, temperature, supply, txBias, txPower, rxPower }],
  //     each reading { value, unit, alarm } or null,
  //   tcam: [{ profile, pool, minimum, fixed, inUse, size }] (minimum not shown),
  //   routes: [{ type, inUse, max, inUseHw, maxHw }] }

  // A card whose layout is one note or one table: a change between the two
  // is structural (B2), the rows themselves reconcile in place.
  function noteOrTable(s, body, p, rows, empty, lead, mount, reset) {
    const shape = rows.length ? 't' : '';
    if (s._ktReconcile && p._ntShape !== shape) { s._ktStructural = true; return; }
    p._ntShape = shape;
    if (!rows.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', empty)); return; }
    if (lead && !s._ktReconcile) body.appendChild(el('div', 'card-sub', lead));
    if (reset && s.target && !s._ktReconcile) body.appendChild(subHead('Counters', '', [reset()]).node);
    mount();
  }

  // A "Reset to zero" button: one SET of the switch's clear object
  // (switch-clear.js, /api/clear/*), then the card's reader again. Clearing
  // changes no setting, so the configuration is not marked unsaved.
  function resetBtn(s, key, payload, what, url) {
    return actBtnConfirm('Reset to zero', (e) => runButtonAction(e.currentTarget, {
      failLabel: 'Reset ' + what, spinLabel: 'Resetting\u2026',
      run: () => sidePost(url || '/api/clear/counters', Object.assign({ target: s.target }, payload)),
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      settle: () => panelLoad(s, key)
    }), null, 'Set ' + what + ' back to zero', { explain: 'The switch counts ' + what + ' again from zero. The old numbers are gone.' });
  }

  // Ports in the switch's order, by ifIndex.
  const byIfIndex = (a, b) => a.ifIndex - b.ifIndex;

  // ---- Queue Statistics ----

  // Every port that sent or dropped anything, with the packets each queue
  // dropped since the switch started. A port that dropped is listed first.
  function paintQueueDropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'watch', 'queue drops');
    if (!d) return;
    const rows = (d.queues || []).map((r) => {
      const dropped = r.queues.reduce((n, q) => n + (q.droppedPackets || 0), 0);
      const sent = r.queues.reduce((n, q) => n + (q.txPackets || 0), 0);
      return Object.assign({ dropped, sent }, r);
    }).filter((r) => r.sent || r.dropped)
      .sort((a, b) => (b.dropped > 0) - (a.dropped > 0) || a.ifIndex - b.ifIndex);
    noteOrTable(s, body, p, rows, 'No port has sent anything since the switch started.',
      'Packets each port sent and dropped on the way out, counted since the switch started. A drop means a queue was full: more traffic was headed out of the port than it could send. Queue 8 is the highest priority.',
      () => mountInto(body, s, p, 'watch:queues', ['Port', 'Sent', 'Dropped', 'Share dropped', 'Queues that dropped'], rows.map((r) => {
        const share = r.sent + r.dropped ? r.dropped / (r.sent + r.dropped) : 0;
        const which = r.queues.filter((q) => q.droppedPackets > 0).map((q) => 'Q' + q.queue + ' ' + grouped(q.droppedPackets));
        return {
          key: 'q:' + r.ifIndex,
          cells: [{ v: portNameOf(s, r.ifIndex) }, { v: grouped(r.sent), mono: true },
            r.dropped ? { pill: share >= 0.01 ? 'warn' : 'idle', v: grouped(r.dropped) } : { v: '0', mono: true },
            { v: r.dropped ? dropShare(share) : '\u2014', mono: true },
            { v: which.length ? which.join(', ') : 'None' }]
        };
      }), { pageSize: 30 }), () => resetBtn(s, 'watch', { what: 'queues', ifIndex: 0 }, 'queue drops'));
  }

  /** A share of packets as a percentage a person reads: "0.02%", "3.1%", "<0.01%". */
  function dropShare(f) {
    if (!f) return '0%';
    const pct = f * 100;
    if (pct < 0.01) return '<0.01%';
    return (pct < 1 ? pct.toFixed(2) : pct.toFixed(1)) + '%';
  }

  // ---- Storm Control Statistics ----

  // TRAFFIC kinds as storm control names them (switch-ports.js TRAFFIC).
  const STORM_TRAFFIC_WORDS = { broadcast: 'Broadcast', multicastRegistered: 'Known multicast', multicastUnregistered: 'Unknown multicast',
    multicastAll: 'All multicast', unknownUnicast: 'Unknown unicast', all: 'All traffic' };

  function paintStormDropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'watch', 'storm control drops');
    if (!d) return;
    const rows = (d.storm || []).filter((r) => r.droppedBytes > 0 || r.lastDrop).sort(byIfIndex);
    noteOrTable(s, body, p, rows, 'Storm control has dropped nothing since the switch started.',
      'Traffic storm control held back on each port because it came in faster than the limit set for it, counted since the switch started. The limits are set per port on Security > Port Security, or in its Security tab.',
      () => mountInto(body, s, p, 'watch:storm', ['Port', 'Traffic', 'Bytes passed', 'Dropped', 'Last drop'], rows.map((r) => ({
        key: 'st:' + r.ifIndex + ':' + r.traffic,
        cells: [{ v: portNameOf(s, r.ifIndex) }, { v: STORM_TRAFFIC_WORDS[r.traffic] || sentenceCase(r.traffic || '') },
          { v: r.passedBytes == null ? '\u2014' : fmtBytes(r.passedBytes) },
          { pill: 'warn', v: fmtBytes(r.droppedBytes) }, { v: r.lastDrop || '\u2014', mono: true }]
      }))), () => resetBtn(s, 'watch', { what: 'storm', ports: Array.from(new Set(rows.map((r) => r.ifIndex))) }, 'storm control drops'));
  }

  // ---- PoE (on Health, under the front panel) ----

  // From the Port features reader: for each PoE port drawing power or with a
  // fault, its state, the power the switch allocated to it, what it draws
  // and its class. The allocation is the one agreed with the device over
  // LLDP or CDP when there was one (rlPethPsePortNegotiationAllocatedPower),
  // otherwise the operational limit the port's class gives it. Fault
  // counters (802.3bt) show in the Status cell.
  const POE_NEG_WORDS = { cdp: 'CDP', lldp: 'LLDP', cdpExpired: 'CDP, expired', lldpExpired: 'LLDP, expired' };
  function poeAllocatedCell(x) {
    if (x.negotiatedMw > 0) return { v: watts(x.negotiatedMw) + ' (' + (POE_NEG_WORDS[x.negotiatedBy] || 'negotiated') + ')', mono: true };
    if (x.detection === 'deliveringPower' && x.operLimitMw > 0) return { v: watts(x.operLimitMw) + ' (by class)', mono: true };
    return { v: '\u2014' };
  }
  function paintPoeDetailPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'portfeatures', 'PoE');
    if (!d) return;
    const rows = (d.poe || []).filter((x) => x.powerMw > 0 || x.negotiatedMw > 0 || (x.bt && poeBtFaults(x.bt).length) || poeFaultAt(x.detection, portLinkUp(s, x.port)))
      .sort((a, b) => a.port - b.port);
    noteOrTable(s, body, p, rows, (d.poe || []).length ? 'No port is drawing PoE power, and none has counted a fault.' : 'This switch reports no PoE ports.',
      'Ports drawing power or with a fault. Allocated is the power the switch set aside for the device: agreed with it over LLDP or CDP, or by its class when there was no negotiation. Faults are counted since the switch started.',
      () => mountInto(body, s, p, 'watch:poe', ['Port', 'Status', 'Allocated (negotiated)', 'Drawing', 'Class'], rows.map((x) => {
        const fault = poeFaultAt(x.detection, portLinkUp(s, x.port));
        const faults = x.bt ? poeBtFaults(x.bt) : [];
        const status = sentenceCase(poeStatusWords(x.detection, portLinkUp(s, x.port))) + (faults.length ? ', ' + faults.join(', ') : '');
        return {
          key: 'poe:' + x.group + '.' + x.port,
          cells: [{ v: portNameOf(s, x.port) },
            { pill: fault ? 'crit' : (faults.length ? 'warn' : (x.detection === 'deliveringPower' ? 'good' : 'idle')), v: status },
            poeAllocatedCell(x),
            { v: x.powerMw ? watts(x.powerMw) : '\u2014', mono: true },
            { v: x.powerClass != null ? String(x.powerClass) : '\u2014', mono: true }]
        };
      })), rows.some((x) => x.bt && poeBtFaults(x.bt).length) ? () => resetBtn(s, 'portfeatures', { what: 'poe', ifIndex: 0 }, 'PoE fault counters') : null);
  }

  // ---- SFP modules ----

  // Each reading in words with its unit (rlPhyTestGetUnits), and whether
  // the module says it is past a warning or alarm threshold.
  const SFP_READINGS = [['temperature', 'Temperature'], ['supply', 'Supply'], ['txBias', 'Laser current'], ['txPower', 'Light sent'], ['rxPower', 'Light received']];
  const SFP_ALARM_WORDS = { lowWarning: 'low (warning)', highWarning: 'high (warning)', lowAlarm: 'too low', highAlarm: 'too high' };
  function sfpReadingCell(x) {
    if (!x || x.value == null) return { v: '\u2014' };
    const v = sfpValueWords(x);
    const bad = SFP_ALARM_WORDS[x.alarm];
    if (!bad) return { v, mono: true };
    return { pill: /alarm/i.test(x.alarm) ? 'crit' : 'warn', v: v + ', ' + bad };
  }
  /** A reading in the unit a person expects: °C, V, mA, and light in dBm with the mW the CLI shows. */
  function sfpValueWords(x) {
    const n = Number(x.value);
    const light = (dbm) => dbm.toFixed(1) + '\u00a0dBm (' + Math.pow(10, dbm / 10).toFixed(2) + '\u00a0mW)';
    switch (x.unit) {
      case 'degree': return n + '\u00a0°C';
      case 'microVolt': return (n / 1e6).toFixed(2) + '\u00a0V';
      case 'microAmper': return (n / 1000).toFixed(2) + '\u00a0mA';
      case 'microWatt': return n > 0 ? light(10 * Math.log10(n / 1000)) : 'No light';
      case 'dbm': return light(n);
      case 'decidbm': return light(n / 10);
      case 'milidbm': return light(n / 1000);
      default: return String(n);
    }
  }

  /** The module as the switch names it: "10G BASE-SR, CISCO-AVAGO, serial AVA1727A59E". */
  function sfpModuleWords(m) {
    if (!m) return '\u2014';
    const parts = [m.kind, m.vendor].filter(Boolean);
    if (m.serial) parts.push('serial ' + m.serial);
    return parts.length ? parts.join(', ') : 'Plugged in';
  }

  /** The modules the watch reader saw, in port order; none before it has read or after it failed. */
  function sfpRows(s) {
    const d = s._watch && s._watch.data;
    return d && !d.error ? (d.sfp || []).slice().sort(byIfIndex) : [];
  }

  // A section of Health > Hardware, shown only while a module is plugged in.
  // `section` is the Hardware panel's own section heading. Its rows come from
  // the watch reader (ALSO_READS), so a module appearing or going is a
  // structural change to the panel.
  function paintSfpSection(s, body, p, section) {
    if (!s.target) return;
    if (!s._ktReconcile) { s._watch = s._watch || {}; panelEnsure(s, 'watch'); }
    const rows = sfpRows(s);
    const shape = rows.length ? 't' : '';
    if (s._ktReconcile && (p._sfpShape || '') !== shape) { s._ktStructural = true; return; }
    p._sfpShape = shape;
    if (!rows.length) return;
    section('Optical Module Status', nOf(rows.length, 'module') + ' plugged in. One with no link or no diagnostics shows no readings.');
    mountInto(body, s, p, 'sfp', ['Port', 'Module'].concat(SFP_READINGS.map(([, t]) => t)), rows.map((r) => ({
      key: 'sfp:' + r.ifIndex,
      cells: [{ v: r.port || portNameOf(s, r.ifIndex) }, { v: sfpModuleWords(r.module) }].concat(SFP_READINGS.map(([k]) => sfpReadingCell(r[k])))
    })));
  }

  // ---- Hardware Resource Utilization ----

  const TCAM_POOL_WORDS = { router: 'Routing', iscsi: 'iSCSI', voip: 'Voice', misc: 'Access lists, QoS and the rest' };
  const ROUTE_TYPE_WORDS = { ipv4: 'IPv4 routes', ipv6: 'IPv6 routes', ipmv4: 'IPv4 multicast routes', ipmv6: 'IPv6 multicast routes',
    nonIp: 'Non-IP entries', ipv4Policy: 'IPv4 policy routes', ipv6Policy: 'IPv6 policy routes', vlanMapping: 'VLAN mapping', totalCount: 'All of them' };

  /** A use of a fixed space: "122 of 938" with its share, warn from 80%, crit from 95%. */
  function useCell(used, size) {
    if (used == null) return { v: '\u2014' };
    if (!size) return { v: grouped(used), mono: true };
    const f = used / size;
    const v = grouped(used) + ' of ' + grouped(size) + ' (' + Math.round(f * 100) + '%)';
    return f >= 0.95 ? { pill: 'crit', v } : (f >= 0.8 ? { pill: 'warn', v } : { v });
  }

  function paintTcamPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'watch', 'the hardware tables');
    if (!d) return;
    const pools = d.tcam || [];
    const routes = (d.routes || []).filter((r) => r.type !== 'totalCount' && (r.max || r.inUse || r.maxHw || r.inUseHw));
    const shape = (pools.length ? 'p' : '') + (routes.length ? 'r' : '');
    if (s._ktReconcile && p._hwShape !== shape) { s._ktStructural = true; return; }
    p._hwShape = shape;
    if (!pools.length && !routes.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no hardware table use.')); return; }
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    if (pools.length) {
      sub('Rule space (TCAM)', 'Access lists, QoS rules and routes are held in a fixed amount of fast memory. When a pool is full, the switch refuses a new rule.');
      mountInto(body, s, p, 'watch:tcam', ['Used for', 'In use', 'Set by configuration'], pools.map((r) => ({
        key: 'tc:' + r.profile + ':' + r.pool,
        cells: [{ v: TCAM_POOL_WORDS[r.pool] || sentenceCase(r.pool || '') }, useCell(r.inUse, r.size),
          { v: r.fixed != null ? grouped(r.fixed) : '\u2014' }]
      })));
    }
    if (routes.length) {
      sub('Routes', 'How many routes of each kind the switch holds, and the most it can.');
      mountInto(body, s, p, 'watch:routes', ['Kind', 'In use', 'In hardware'], routes.map((r) => ({
        key: 'rt:' + r.type,
        cells: [{ v: ROUTE_TYPE_WORDS[r.type] || sentenceCase(r.type || '') }, useCell(r.inUse, r.max), useCell(r.inUseHw, r.maxHw)]
      })));
    }
  }

  // ---- Access list denies ----

  // From the Drops reader (rlQosDenyAceStatisticsTable): packets a deny
  // rule of an access list dropped, per port, since the switch started or
  // the counters were last cleared. Only ports that denied something.
  function paintAclDeniesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'watch', 'access list denies');
    if (!d) return;
    const a = d.aclDenies;
    const rows = ((a && a.ports) || []).filter((r) => r.denied > 0).sort(byIfIndex);
    const other = a && a.other ? ' ' + grouped(a.other) + ' more were denied on no particular port.' : '';
    noteOrTable(s, body, p, rows, !a ? 'The switch does not report access list denies.' : 'No access list rule has denied a packet since the switch started.' + other,
      'Packets a deny rule dropped on each port, since the switch started.' + other,
      () => mountInto(body, s, p, 'watch:acldeny', ['Port', 'Denied'], rows.map((r) => ({
        key: 'ad:' + r.ifIndex,
        cells: [{ v: portNameOf(s, r.ifIndex) }, { pill: 'warn', v: grouped(r.denied) }]
      }))), () => resetBtn(s, 'watch', { what: 'aclDenies', ifIndex: 0 }, 'access list denies'));
  }
