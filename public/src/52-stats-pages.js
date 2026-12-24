  // =================================================================
  // 52-stats-pages.js: Watch > Statistics > ACL, PoE Statistics and Optical
  // Module Status, and the bars of RMON Statistics' Graphic View. The other
  // statistics pages are in 45-statistics.js; what each page reads is in
  // go/internal/reads/stats_pages.go.
  // =================================================================

  SHARES_READER.poestats = ['stats'];
  SHARES_READER.optical = ['watch'];
  for (const k of ['poestats', 'optical']) KEYED_PANELS.add(k);

  // ---- ACL (the switch's Status and Statistics > ACL) ----

  // s._watch.data.aclDenies = { ports: [{ ifIndex, denied }] (ports and port
  // channels), vlans: [{ ifIndex, vlan, denied }], other }: packets a deny
  // rule trapped, since the switch started or the counters were cleared.
  function paintAclDeniesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'watch', 'the ACL counters');
    if (!d) return;
    const a = d.aclDenies;
    const ports = ((a && a.ports) || []).filter((r) => r.denied > 0).sort(byIfIndex);
    const vlans = ((a && a.vlans) || []).filter((r) => r.denied > 0).sort(byIfIndex);
    if (gateMoved(s, p, 'acl', [!!a, ports.length > 0, vlans.length > 0])) return;
    if (!a) { body.appendChild(el('div', 'card-sub', 'This switch does not report trapped packets.')); return; }
    if (!s._ktReconcile) {
      body.appendChild(el('div', 'card-sub', 'Packets that matched a deny rule of an access list, counted since the switch started or the counters were cleared.'));
      if (s.target) {
        const bar = el('div', 'stat-bar');
        bar.appendChild(headBtn('Clear Counters', (e) => runButtonAction(e.currentTarget, {
          failLabel: 'Clear Counters', run: () => sidePost('/api/clear/counters', { target: s.target, what: 'aclDenies', ifIndex: 0 }),
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason', settle: () => panelLoad(s, 'watch')
        }), 'Set every interface’s counter and the global one back to zero'));
        body.appendChild(bar);
      }
    }
    mountSettings(body, s, p, 'acl:global', [settingRow('global', 'Global Trapped Packet Counter', '',
      { v: a.other == null ? 'Not reported' : grouped(a.other) + ' packets trapped globally due to lack of resources' })]);
    const list = (title, id, rows, name, none) => {
      if (!s._ktReconcile) body.appendChild(subHead(title, '').node);
      if (!rows.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', none)); return; }
      mountInto(body, s, p, id, ['Interface', 'Trapped Packets'], rows.map((r) => ({ key: id + ':' + r.ifIndex, cells: [{ v: name(r) }, countCell(r.denied)] })), { pageSize: 30 });
    };
    list('Trapped Packets - Port/LAG Based', 'acl:ports', ports, (r) => portNameOf(s, r.ifIndex), 'No port or LAG has trapped a packet.');
    list('Trapped Packets - VLAN Based', 'acl:vlans', vlans, (r) => 'VLAN ' + vlanLabel(s, r.vlan), 'No VLAN has trapped a packet.');
  }

  // ---- PoE Statistics (the switch's Port Management > PoE > Statistics) ----

  // s._stats.data.poe = [{ ifIndex, hour, day, week (average watts, null
  // while the switch has none for that long), overload, denied, absent, invalidSignature }]
  const POE_AVG = [['Average Consumption over Last Hour', 'hour'], ['Average Consumption over Last Day', 'day'], ['Average Consumption over Last Week', 'week']];
  const POE_EVENTS = [['Overload Counter', 'overload'], ['Denied Counter', 'denied'], ['Absent Counter', 'absent'], ['Invalid Signature Counter', 'invalidSignature']];
  const wattsCell = (v) => (v == null ? { v: 'Not available' } : { v: grouped(v) + ' Watts', mono: true });

  /** Every port's figures added up; a figure no port has stays empty. */
  function poeTotal(rows) {
    const out = { ifIndex: 0, total: true };
    for (const [, k] of POE_AVG.concat(POE_EVENTS)) {
      const have = rows.filter((r) => r[k] != null);
      out[k] = have.length ? have.reduce((n, r) => n + Number(r[k]), 0) : null;
    }
    return out;
  }

  function paintPoeStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = readerReady(s, body, p, 'stats', 'the PoE statistics');
    if (!d) return;
    const rows = (d.poe || []).slice().sort(byIfIndex);
    statCard(s, body, p, rows, 'This switch has no PoE ports.',
      'What the devices on the PoE ports drew on average, and what went wrong while powering them. An average is not available until the switch has kept one for that long.',
      () => statSections(s, body, p, rows, [['Consumption History', '', 'poe:avg', POE_AVG, null, null, wattsCell], ['PoE Event Counters', '', 'poe:ev', POE_EVENTS]], {
        total: { row: poeTotal(rows), label: 'All ports' },
        clear: { label: 'Clear Event Counters', title: 'Set the PoE event counters shown back to zero',
          run: (ifIndex) => sidePost('/api/clear/counters', { target: s.target, what: 'poe', ifIndex }) }
      }));
  }

  // ---- Optical Module Status (the switch's Diagnostics > Optical Module Status) ----

  // From the watch reader's sfp rows, as Health and Power's section of that
  // name, with the switch page's columns. Its PID and VID are not among
  // them: the switch does not give either over SNMP (docs/SWITCH-NOTES.md).
  const yesNoCell = (v, bad) => (v == null ? { v: '—' } : (v && bad ? { pill: bad, v: 'Yes' } : { v: v ? 'Yes' : 'No' }));

  function paintOpticalPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'watch', 'the optical modules');
    if (!d) return;
    const rows = sfpRows(s);
    noteOrTable(s, body, p, rows, 'No optical module is plugged in.',
      'What each plugged-in module reports about itself. A module with no diagnostics shows a dash.',
      () => mountInto(body, s, p, 'optical', ['Port', 'Description', 'Serial Number', 'Temperature', 'Voltage', 'Current', 'Output Power', 'Input Power',
        'Transmitter Fault', 'Loss of Signal', 'Data Ready'], rows.map((r) => {
        const m = r.module || {};
        return { key: 'op:' + r.ifIndex, cells: [{ v: r.port || portNameOf(s, r.ifIndex) }, { v: [m.kind, m.vendor].filter(Boolean).join(', ') || '—' }, { v: m.serial || '—', mono: true }]
          .concat(['temperature', 'supply', 'txBias', 'txPower', 'rxPower'].map((k) => sfpReadingCell(r[k])), [yesNoCell(r.txFault, 'crit'), yesNoCell(r.los, 'warn'), yesNoCell(r.dataReady)]) };
      })));
  }

  // ---- RMON Statistics' Graphic View ----

  /**
   * One interface's counters as bars, each with its name and its number:
   * rows [label, count], drawn to the largest of them. A reconcile moves
   * the bars in place.
   */
  function statBars(s, body, p, id, rows) {
    p._bars = p._bars || {};
    if (!s._ktReconcile) {
      const box = el('div', 'stat-bars');
      p._bars[id] = rows.map(([label]) => {
        const row = el('div', 'stat-bar-row');
        const track = el('span', 'stat-bar-track');
        const fill = track.appendChild(el('i', 'stat-bar-fill'));
        row.appendChild(el('span', 'stat-bar-name', label));
        row.appendChild(track);
        const num = row.appendChild(el('span', 'stat-bar-num'));
        box.appendChild(row);
        return { fill, num };
      });
      body.appendChild(box);
    }
    const top = rows.reduce((n, r) => Math.max(n, Number(r[1]) || 0), 0);
    rows.forEach(([, v], i) => {
      const b = p._bars[id][i];
      const n = Number(v) || 0;
      // A count that is not zero always shows, however small beside the rest.
      b.fill.style.width = n ? 'max(3px, ' + (n / top * 100).toFixed(2) + '%)' : '0';
      b.num.textContent = v == null ? '—' : grouped(v);
    });
  }
