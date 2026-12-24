  // =================================================================
  // 45-statistics.js: Watch > Statistics. The counters the switch's own
  // web page shows under Status and Statistics (Port Utilization,
  // Interface, Etherlike, GVRP, 802.1x EAP, RMON > Statistics, sFlow >
  // sFlow Statistics, Onboard Packet Capture > Buffer Statistics) and
  // Quality of Service > QoS Statistics (Single and Aggregate Policer
  // Statistics). Live readings stay under Watch, so each sits here as a
  // page named after the switch's page, with the switch's labels.
  // =================================================================

  // Keyed panels drawn from server-side readers (standard B1 family b2):
  // the counters from SERVER_PANELS.stats (go/internal/reads/stats.go),
  // read with every full collection because they move. Port Utilization
  // is worked out from each port's byte counters between two reads: by
  // health.Collect between full reads (s.health.portUtilization), or by the
  // page between its own (currentUtil, 52-stats-refresh.js).
  // Buffer Statistics draws from the capture list (s._capture), the policer
  // cards also read the QoS mode (SERVER_PANELS.qos).
  //
  // s._stats = { data, fetchedAt, loading, liveAt, collected }
  // data = { interfaces: [{ ifIndex, rxOctets, rxUnicast, rxMulticast, rxBroadcast, rxErrors, txOctets, ... }],
  //   etherlike: [{ ifIndex, fcsErrors, singleCollisions, lateCollisions, excessiveCollisions, oversize, macRxErrors, pauseRx, pauseTx }],
  //   rmon: [{ ifIndex, octets, dropEvents, packets, ..., pkts64, ..., pkts1024up }],
  //   eap: { on, ports: [{ ifIndex, eapRx, ..., lastVersion, lastSource, ..., mkaNoCknTx }] },
  //   gvrp: { on, ports: [{ ifIndex, rx: {...}, tx: {...}, errors: {...} }] },
  //   sflow: [{ ifIndex, samples, datagrams }], poe: [...] (52-stats-pages.js), upTime,
  //   policers: { single: [{ ifIndex, policer, inProfile, outProfile }], aggregate: [{ policer, inProfile, outProfile }] } }

  // A counter as the switch's page shows it: the whole number, grouped.
  const countCell = (v) => ({ v: v == null ? '—' : grouped(v), mono: true });

  // The Interface cell. With history, the name opens the interface's
  // traffic history graph (the switch's "View Interface History Graph").
  const ifCell = (s, ifIndex, history) => (history
    ? { v: portNameOf(s, ifIndex), click: { open: () => openPortGraph(s, ifIndex) } }
    : { v: portNameOf(s, ifIndex) });

  // One table of counters, a row per interface: [label, field] columns.
  function statTable(s, body, p, id, rows, cols, pick, history) {
    return mountInto(body, s, p, id, ['Interface'].concat(cols.map((c) => c[0])), rows.map((r) => ({
      key: id + ':' + r.ifIndex,
      cells: [ifCell(s, r.ifIndex, history)].concat(cols.map((c) => countCell((pick ? pick(r) : r)[c[1]])))
    })), { pageSize: 30 });
  }

  /**
   * A statistics page as the switch has it: an Interface picker and that
   * interface's counters under their headings, with "View All Interfaces
   * Statistics" for the same counters as tables, a row per interface.
   * sections: [title, note, id, [[label, field]], pick, extra, cell]; `extra`
   * gives an interface's rows that are not counters ([label, value]), `cell`
   * draws a value that is not a count.
   * opts: history (View Interface History Graph), graph (Graphic View: the
   * counters as bars), total { row, label } (every interface together, first
   * in the picker), clear { label, title, run(ifIndex) } (instead of Clear
   * Interface Counters).
   */
  function statSections(s, body, p, rows, sections, opts) {
    const { history, graph, total, clear: clr } = opts || {};
    const all = !!p._statAll;
    const picks = total ? [total.row].concat(rows) : rows;
    const nameOf = (r) => (total && r === total.row ? total.label : portNameOf(s, r.ifIndex));
    if (!picks.some((r) => r.ifIndex === p._statIf)) p._statIf = picks[0].ifIndex;
    const bars = graph && !all && !!p._statGraph;
    const again = () => repaintPanel(s, p.key);
    if (!s._ktReconcile) {
      const bar = el('div', 'stat-bar');
      if (!all) {
        const sel = selectInput(picks.map((r) => ({ value: String(r.ifIndex), label: nameOf(r) })), String(p._statIf));
        sel.setAttribute('aria-label', 'Interface');
        sel.addEventListener('change', () => { p._statIf = Number(sel.value); again(); });
        bar.appendChild(field('Interface', sel));
        const wipe = clr || { label: 'Clear Interface Counters', title: 'Set this interface’s counters back to zero', run: (ifIndex) => clearPortCounters(s, ifIndex) };
        if (s.target) bar.appendChild(headBtn(wipe.label, (e) => runButtonAction(e.currentTarget, {
          failLabel: wipe.label, run: () => wipe.run(p._statIf),
          ok: (r) => r && r.ok !== false, error: (r) => (r && r.error) || 'the switch gave no reason', settle: () => panelLoad(s, 'stats')
        }), wipe.title));
        if (history) bar.appendChild(headBtn('View Interface History Graph', () => openPortGraph(s, p._statIf)));
        if (graph) bar.appendChild(headBtn(bars ? 'Table View' : 'Graphic View', () => { p._statGraph = !bars; again(); }));
      }
      bar.appendChild(headBtn(all ? 'View Interface Statistics' : 'View All Interfaces Statistics', () => { p._statAll = !all; again(); }));
      body.appendChild(bar);
    }
    const one = picks.find((r) => r.ifIndex === p._statIf);
    for (const [title, note, id, cols, pick, extra, cell] of sections) {
      const draw = cell || countCell;
      if (title && !s._ktReconcile) body.appendChild(subHead(title, note || '').node);
      const val = pick || ((r) => r);
      if (bars) {
        statBars(s, body, p, id, cols.filter(([, k]) => !graph.skip.includes(k)).map(([label, k]) => [label, val(one)[k]]));
        continue;
      }
      if (!all) {
        mountSettings(body, s, p, id + ':one', cols.map(([label, k]) => settingRow(k, label, '', draw(val(one)[k])))
          .concat(extra ? extra(one).map(([label, v]) => settingRow('x:' + label, label, '', { v })) : []));
        continue;
      }
      const more = extra ? extra(rows[0]).map((x) => x[0]) : [];
      mountInto(body, s, p, id, ['Interface'].concat(cols.map((c) => c[0]), more), rows.map((r) => ({
        key: id + ':' + r.ifIndex,
        cells: [ifCell(s, r.ifIndex, history)].concat(cols.map((c) => draw(val(r)[c[1]])), extra ? extra(r).map(([, v]) => ({ v, mono: true })) : [])
      })), { pageSize: 30 });
    }
  }

  // The rows for one card, in ifIndex order, or a note when there are none
  // (noteOrTable, 39-drops.js), with the lead that says what they count.
  function statCard(s, body, p, rows, empty, lead, tables) {
    noteOrTable(s, body, p, rows.slice().sort(byIfIndex), empty, lead, tables);
  }

  // ---- Port Utilization ----

  function paintPortUtilPanel(s, body, p) {
    if (!s._ktReconcile) { clear(body); if (s.target) { s._stats = s._stats || {}; panelEnsure(s, 'stats'); } }
    refreshBar(s, body, p);
    const u = currentUtil(s);
    const shape = !u ? 'wait' : 'ready';
    if (s._ktReconcile && p._puShape !== shape) { s._ktStructural = true; return; }
    p._puShape = shape;
    if (!u) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Port Utilization needs two reads of the switch: it is worked out from the bytes each port moved between them. It shows after the next full read, or after Refresh.'));
      return;
    }
    const rows = (u.ports || []).map((r) => Object.assign({ ifIndex: Number(r.index) }, r));
    const span = u.seconds < 90 ? nOf(u.seconds, 'second') : nOf(Math.round(u.seconds / 60), 'minute');
    const pct = (v) => (v == null ? { v: '—' } : { v: (v >= 10 ? v.toFixed(0) : v.toFixed(1)) + '%', mono: true, pill: v >= 80 ? 'warn' : undefined });
    statCard(s, body, p, rows, 'No port with a link moved traffic between the last two reads.',
      'How much of each port’s speed it sent (Tx) and received (Rx), averaged over the ' + span + ' between the last two reads. A port that is down is not listed. Select an interface to open its Interface History Graph.',
      () => mountInto(body, s, p, 'stats:util', ['Interface', 'Tx Utilization', 'Rx Utilization'], rows.sort(byIfIndex).map((r) => ({
        key: 'pu:' + r.ifIndex,
        cells: [ifCell(s, r.ifIndex, true), pct(r.tx), pct(r.rx)]
      })), { pageSize: 30 }));
  }

  // ---- Interface ----

  const IF_RX = [['Total Bytes (Octets)', 'rxOctets'], ['Unicast Packets', 'rxUnicast'], ['Multicast Packets', 'rxMulticast'], ['Broadcast Packets', 'rxBroadcast'], ['Packets with Errors', 'rxErrors']];
  const IF_TX = [['Total Bytes (Octets)', 'txOctets'], ['Unicast Packets', 'txUnicast'], ['Multicast Packets', 'txMulticast'], ['Broadcast Packets', 'txBroadcast']];

  function paintIfStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the interface counters');
    if (!d) return;
    const rows = d.interfaces || [];
    statCard(s, body, p, rows, 'The switch reports no interface counters.',
      'What each port and port channel received and sent since the switch started or its counters were cleared.',
      () => statSections(s, body, p, rows.slice().sort(byIfIndex), [['Receive Statistics', '', 'stats:ifrx', IF_RX], ['Transmit Statistics', '', 'stats:iftx', IF_TX]], { history: true }));
  }

  // ---- Etherlike ----

  const ETHERLIKE = [['Frame Check Sequence (FCS) Errors', 'fcsErrors'], ['Single Collision Frames', 'singleCollisions'],
    ['Late Collisions', 'lateCollisions'], ['Excessive Collisions', 'excessiveCollisions'], ['Oversize Packets', 'oversize'],
    ['Internal MAC Receive Errors', 'macRxErrors'], ['Pause Frames Received', 'pauseRx'], ['Pause Frames Transmitted', 'pauseTx']];

  function paintEtherlikePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the Etherlike counters');
    if (!d) return;
    const rows = d.etherlike || [];
    statCard(s, body, p, rows, 'The switch reports no Etherlike counters.',
      'Ethernet errors and pause frames on each port. FCS errors usually mean a bad cable or connector; collisions only happen at half duplex.',
      () => statSections(s, body, p, rows.slice().sort(byIfIndex), [['', '', 'stats:ether', ETHERLIKE]]));
  }

  // ---- GVRP ----

  const GVRP_MSG = [['Join Empty', 'joinEmpty'], ['Empty', 'empty'], ['Leave Empty', 'leaveEmpty'], ['Join In', 'joinIn'], ['Leave In', 'leaveIn'], ['Leave All', 'leaveAll']];
  const GVRP_ERR = [['Invalid Protocol ID', 'invalidProtocolId'], ['Invalid Attribute Type', 'invalidAttributeType'],
    ['Invalid Attribute Value', 'invalidAttributeValue'], ['Invalid Attribute Length', 'invalidAttributeLength'], ['Invalid Event', 'invalidEvent']];

  function paintGvrpStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the GVRP counters');
    if (!d) return;
    const g = d.gvrp || {};
    const rows = g.on ? (g.ports || []) : [];
    statCard(s, body, p, rows, g.on ? 'The switch reports no GVRP counters.' : 'GVRP is currently disabled, so the switch counts no GVRP messages.',
      'GVRP messages each port received and transmitted, and the bad ones it threw away.',
      () => statSections(s, body, p, rows.slice().sort(byIfIndex), [['Received', '', 'stats:gvrx', GVRP_MSG, (r) => r.rx || {}],
        ['Transmitted', '', 'stats:gvtx', GVRP_MSG, (r) => r.tx || {}], ['GVRP Error Statistics', '', 'stats:gverr', GVRP_ERR, (r) => r.errors || {}]]));
  }

  // ---- 802.1x EAP ----

  const EAP_RX = [['EAPOL EAP Frames Received', 'eapRx'], ['EAPOL Start Frames Received', 'startRx'], ['EAPOL Logoff Frames Received', 'logoffRx'],
    ['EAPOL Announcement Frames Received', 'announcementRx'], ['EAPOL Announcement Request Frames Received', 'announcementReqRx'],
    ['EAPOL Invalid Frames Received', 'invalidRx'], ['EAPOL EAP Length Error Frames Received', 'lengthErrorRx'],
    ['MKPDU Frames with unrecognized CKN Received', 'mkNoCknRx'], ['MKPDU Invalid Frames Received', 'mkInvalidRx']];
  const EAP_TX = [['EAPOL EAP Supplicant Frames Transmitted', 'suppEapTx'], ['EAPOL Start Frames Transmitted', 'startTx'],
    ['EAPOL Logoff Frames Transmitted', 'logoffTx'], ['EAPOL Announcement Frames Transmitted', 'announcementTx'],
    ['EAPOL Announcement Request Frames Transmitted', 'announcementReqTx'], ['EAPOL EAP Authenticator Frames Transmitted', 'authEapTx'],
    ['EAPOL MKA Frames with No CKN Transmitted', 'mkaNoCknTx']];

  function paintEapStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the 802.1x EAP counters');
    if (!d) return;
    const e = d.eap || {};
    const rows = e.on ? (e.ports || []) : [];
    statCard(s, body, p, rows, e.on ? 'The switch reports no EAPOL counters.' : '802.1X authentication is off on this switch, so its EAPOL counters are not read. Turn it on under Security, 802.1X Authentication.',
      'The 802.1X frames (EAPOL) each port received and transmitted.',
      () => statSections(s, body, p, rows.slice().sort(byIfIndex), [['Received', '', 'stats:eaprx', EAP_RX, null,
        (r) => [['Last EAPOL Frame Version', r.lastVersion ? String(r.lastVersion) : '—'], ['Last EAPOL Frame Source', r.lastSource || '—']]],
      ['Transmitted', '', 'stats:eaptx', EAP_TX]]));
  }

  // ---- RMON Statistics ----

  const RMON_PKTS = [['Bytes Received', 'octets'], ['Drop Events', 'dropEvents'], ['Packets Received', 'packets'],
    ['Broadcast Packets Received', 'broadcast'], ['Multicast Packets Received', 'multicast'], ['CRC & Align Errors', 'crcAlign'],
    ['Undersize Packets', 'undersize'], ['Oversize Packets', 'oversize'], ['Fragments', 'fragments'], ['Jabbers', 'jabbers'], ['Collisions', 'collisions']];
  const RMON_SIZES = [['Frames of 64 Bytes', 'pkts64'], ['Frames of 65 to 127 Bytes', 'pkts65to127'], ['Frames of 128 to 255 Bytes', 'pkts128to255'],
    ['Frames of 256 to 511 Bytes', 'pkts256to511'], ['Frames of 512 to 1023 Bytes', 'pkts512to1023'], ['Frames of 1024 Bytes or More', 'pkts1024up']];

  function paintRmonStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the RMON statistics');
    if (!d) return;
    const rows = d.rmon || [];
    statCard(s, body, p, rows, 'The switch reports no RMON statistics.',
      'What RMON counted on each port: everything received, with errors and frame sizes. History, Events and Alarms are under Maintain, Diagnostics, RMON.',
      () => statSections(s, body, p, rows.slice().sort(byIfIndex), [['Packets and errors', '', 'stats:rmon', RMON_PKTS],
        ['Frame sizes', 'Frames received and sent, by size.', 'stats:rmonsz', RMON_SIZES]], { graph: { skip: ['octets'] } }));
  }

  // ---- sFlow Statistics ----

  function paintSflowStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the sFlow statistics');
    if (!d) return;
    const rows = d.sflow || [];
    // Clear All Interfaces Counters (rlsFlowStatisticsReset) is the reset.
    noteOrTable(s, body, p, rows.slice().sort(byIfIndex), 'The switch reports no sFlow statistics.',
      'Packets each port sampled for sFlow and the datagrams it sent to the receiver. A port samples only once it is set to, under Maintain, Diagnostics, sFlow.',
      () => statTable(s, body, p, 'stats:sflow', rows.slice().sort(byIfIndex), [['Packets Sampled', 'samples'], ['Datagrams Sent to Receiver', 'datagrams']]),
      () => resetBtn(s, 'stats', { what: 'sflow' }, 'every port\u2019s sFlow counters'));
  }

  // ---- Buffer Statistics ----

  // From the capture list (16-flash-capture.js), read with every full
  // collection: the buffer size is in MB and the use in KB (the switch's
  // page shows both in KB).
  function paintBufStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the capture buffers.')); return; }
    s._capture = s._capture || {};
    if (!s._ktReconcile) sideEnsure(s, s._capture, captureLoad);
    const d = s._capture.data;
    const caps = (d && !d.error && d.captures) || [];
    const shape = !d ? 'wait' : (d.error ? 'error' : (caps.length ? 'list' : 'empty'));
    if (s._ktReconcile && p._bsShape !== shape) { s._ktStructural = true; return; }
    p._bsShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the capture buffers: ' + d.error))); return; }
    if (shape === 'empty') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No capture point is set up. Set one up under Maintain, Diagnostics, Onboard Packet Capture.')); return; }
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'How full each capture point’s buffer is and what it captured.'));
    const kb = (v, mul) => (v == null || v === '' ? { v: '—' } : { v: grouped(Number(v) * mul), mono: true });
    mountInto(body, s, p, 'stats:buf', ['Capture Point Name', 'Buffer State', 'Buffer Mode', 'Buffer Size (KB)', 'Captured Packets',
      'Buffer Used (KB)', 'Packet Capture Rate per Second', 'Packets Dropped'], caps.map((c) => ({
      key: 'bs:' + c.name,
      cells: [{ v: c.name, mono: true }, { pill: true, v: c.stateText || '' }, { v: sentenceCase(c.bufferTypeText || '') },
        kb(c.bufferSize, 1024), countCell(c.packets), kb(c.bufferUsed, 1), countCell(c.pps), countCell(c.dropped)]
    })));
  }

  // ---- QoS Statistics: Single and Aggregate Policer Statistics ----

  // The counts exist only in QoS advanced mode, for policers the switch is
  // told to count; the switch's page says so outside advanced mode.
  function policerName(qos, index) {
    const pol = ((qos && qos.advanced && qos.advanced.policers) || []).find((x) => Number(x.index) === Number(index));
    return pol && pol.name ? pol.name : 'Policer ' + index;
  }

  function paintPolicerStatsPanel(s, body, p, which) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'stats', 'the policer statistics');
    if (!d) return;
    s._qosSet = s._qosSet || {};
    if (!s._ktReconcile) panelEnsure(s, 'qos');
    const q = s._qosSet.data && !s._qosSet.data.error ? s._qosSet.data : null;
    const advanced = !!(q && q.mode === 'advanced');
    const rows = ((d.policers || {})[which] || []).map((r) => Object.assign({ ifIndex: r.ifIndex || 0 }, r));
    const shape = (advanced ? 'a' : 'b') + (rows.length ? 't' : '');
    if (s._ktReconcile && p._polShape !== shape) { s._ktStructural = true; return; }
    p._polShape = shape;
    if (!advanced && !rows.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The device is currently not in CoS/QoS Advanced mode. Policers, and their statistics, are used only in that mode (Quality of Service, Mode).'));
      return;
    }
    if (!rows.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No policer is counting traffic. The switch counts a policer once statistics are turned on for it (qos statistics).'));
      return;
    }
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Bytes each policer let through (in profile) and held back or remarked (out of profile).'));
    const head = (which === 'single' ? ['Interface'] : []).concat(['Policer', 'In-Profile Bytes', 'Out-of-Profile Bytes']);
    mountInto(body, s, p, 'stats:pol:' + which, head, rows.map((r) => ({
      key: 'pl:' + r.ifIndex + ':' + r.policer,
      cells: (which === 'single' ? [{ v: portNameOf(s, r.ifIndex) }] : []).concat([{ v: policerName(q, r.policer) }, countCell(r.inProfile), countCell(r.outProfile)])
    })), { pageSize: 30 });
  }
