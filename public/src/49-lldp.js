  // =================================================================
  // 49-lldp.js: the LLDP pages the switch's own web page has under
  // Administration > Discovery - LLDP, now in the app too: LLDP MED Port
  // Settings (drawn from the port features and phone readers), LLDP Port
  // Status and LLDP Local Information (read when shown: /api/lldp/status
  // and /api/lldp/local, reads/lldp.go).
  // =================================================================

  // MED Port Settings draws from the ports reader (what LLDP-MED sends on
  // each port) and the phone reader (the network policies).
  SHARES_READER.lldpmedport = ['portfeatures', 'phonepower'];
  SHARES_READER.lldplocal = ['portfeatures'];
  SHARES_READER.lldpstatus = ['portfeatures'];
  SHARES_READER.lldpstatistics = ['portfeatures'];
  for (const k of ['lldpmedport', 'lldpstatus', 'lldplocal', 'lldpstatistics']) KEYED_PANELS.add(k);

  const lldpNA = (v) => (v == null || v === '' ? 'N/A' : String(v));
  const lldpYes = (v) => (v == null ? 'N/A' : (v ? 'Yes' : 'No'));
  const lldpOnOff = (v) => (v == null ? '' : (v ? 'Enabled' : 'Disabled'));
  const LLDP_ADMIN_WORDS = { txAndRx: 'Tx & Rx', txOnly: 'Tx only', rxOnly: 'Rx only', disabled: 'Disabled' };
  // The optional LLDP-MED TLVs the switch's dialog offers, by the MIB's names.
  const MED_OPTIONAL = [['location', 'Location'], ['extendedPSE', 'PoE-PSE'], ['inventory', 'Inventory']];

  // The network policies that list a port.
  const policiesOn = (pols, ifx) => (pols || []).filter((x) => (x.ports || []).includes(ifx));

  function lldpMedPortTab(s, row, name, pols, auto) {
    return { label: 'LLDP MED Port Settings', fill: (pane) => {
      const med = (row.sends && row.sends.med) || [];
      const sup = row.sends && row.sends.medSupported;
      const sec = formSection(name);
      const status = checkPick([{ value: 'on', label: 'Enable' }], med.includes('capabilities') ? ['on'] : [], 'LLDP MED Status');
      sec.body.appendChild(field('LLDP MED Status', status.node));
      const notify = checkPick([{ value: 'on', label: 'Enable' }], row.medNotify ? ['on'] : [], 'SNMP Notification');
      sec.body.appendChild(field('SNMP Notification', notify.node));
      const opts = MED_OPTIONAL.filter(([k]) => !sup || sup.includes(k));
      const optional = checkPick(opts.map(([value, label]) => ({ value, label })), opts.map(([k]) => k).filter((k) => med.includes(k)), 'Optional TLVs');
      sec.body.appendChild(field('Optional TLVs', optional.node));
      const on = policiesOn(pols, row.port).map((x) => String(x.number));
      const polPick = pols.length ? checkPick(pols.map((x) => ({ value: String(x.number),
        label: x.number + ': ' + medApp(x.app) + (x.vlan ? ', VLAN ' + x.vlan : '') })), on, 'Network Policies') : null;
      sec.body.appendChild(field('Network Policies', polPick ? polPick.node : el('span', 'card-sub', 'None made yet (LLDP MED Network Policy).')));
      const loc = row.location || {};
      const coord = textInput(loc.coordinate, '32 hex digits');
      coord.setAttribute('aria-label', 'Location Coordinate');
      sec.body.appendChild(field('Location Coordinate', coord));
      const elin = textInput(loc.elin, '10 to 25 digits');
      elin.setAttribute('aria-label', 'Location ECS ELIN'); elin.inputMode = 'numeric';
      sec.body.appendChild(field('Location ECS ELIN', elin));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const steps = [];
        const ifx = row.port;
        const wantOn = status.values().length > 0;
        const picked = polPick ? polPick.values() : on;
        const same = (a, b) => a.slice().sort().join() === b.slice().sort().join();
        // The Network Policy TLV stays as it was unless the picked policies change.
        const polTlv = picked.length > 0 || (med.includes('networkPolicy') && same(picked, on));
        const sends = !wantOn ? [] : ['capabilities'].concat(polTlv ? ['networkPolicy'] : [], optional.values())
          .filter((k) => !sup || sup.includes(k));
        if (!same(sends, med.filter((k) => k === 'capabilities' || k === 'networkPolicy' || MED_OPTIONAL.some(([o]) => o === k)))) {
          steps.push(['/api/ports/lldp-tlvs', { ifIndex: ifx, med: sends }]);
        }
        const n = notify.values().length > 0;
        if (n !== !!row.medNotify) steps.push(['/api/lldp/med-notify', { ifIndex: ifx, on: n }]);
        for (const x of pols) {
          const had = on.includes(String(x.number)); const has = picked.includes(String(x.number));
          if (had === has) continue;
          const ports = (x.ports || []).filter((p) => p !== ifx).concat(has ? [ifx] : []).sort((a, b) => a - b);
          steps.push(['/api/phonepower/policy/change', { number: x.number, app: x.app, vlan: x.vlan, priority: x.priority, dscp: x.dscp, tagged: !!x.tagged, ports }]);
        }
        if (coord.value.trim().toLowerCase() !== (loc.coordinate || '')) steps.push(['/api/ports/lldp-location', { ifIndex: ifx, kind: 'coordinate', value: coord.value.trim() || null }]);
        if (elin.value.trim() !== (loc.elin || '')) steps.push(['/api/ports/lldp-location', { ifIndex: ifx, kind: 'elin', value: elin.value.trim() || null }]);
        if (!steps.length) { closePopoutOf(pane)(); return; }
        runButtonAction(e.currentTarget, {
          failLabel: 'Change LLDP MED on ' + name,
          run: async () => {
            s.writeBusy = true;
            try {
              let r = { ok: true };
              for (const [url, payload] of steps) {
                r = await sidePost(url, Object.assign({ target: s.target }, payload));
                if (!r || !r.ok) return r;
              }
              return r;
            } finally { s.writeBusy = false; }
          },
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => { markConfigDirty(s); closePopoutOf(pane)(); },
          settle: () => Promise.all([panelLoad(s, 'portfeatures'), steps.some(([u]) => u.startsWith('/api/phonepower/')) ? panelLoad(s, 'phonepower') : null])
        });
      });
      pane.appendChild(actions);
      if (auto) pane.appendChild(el('div', 'card-sub', 'LLDP MED Network Policy for Voice Application is in Auto mode: the voice policy follows the voice VLAN.'));
      pane.appendChild(el('div', 'card-sub', 'The civic address is set on the port’s own page (Phone location). Turning LLDP MED off stops every LLDP-MED TLV on the port.'));
    } };
  }

  // The same for several ports: each TLV and each network policy on its own.
  function openLldpMedPorts(s, rows, pols) {
    const ifxs = rows.map((r) => r.port);
    const pol = (x) => 'policy' + x.number;
    editSeveral(s, 'portfeatures', 'Edit LLDP MED Port Settings', 'Port', ifxs.map((i) => portNameOf(s, i)), [
      { id: 'capabilities', label: 'LLDP MED Status', opts: ON_OFF }, { id: 'medNotify', label: 'SNMP Notification', opts: ON_OFF }]
      .concat(MED_OPTIONAL.map(([id, label]) => ({ id, label: 'Optional TLV: ' + label, opts: ON_OFF })),
        pols.map((x) => ({ id: pol(x), label: 'Network policy ' + x.number + ': ' + medApp(x.app), opts: ON_OFF })),
        [{ id: 'coordinate', label: 'Location Coordinate', text: '32 hex digits' }, { id: 'elin', label: 'Location ECS ELIN', text: '10 to 25 digits' }]), (want) => {
      const steps = [];
      for (const r of rows) {
        const med = r.sends.med, sup = r.sends.medSupported, loc = r.location || {};
        const on = (k, was) => (want[k] == null ? was : want[k] === '1');
        const had = policiesOn(pols, r.port), has = pols.filter((x) => on(pol(x), had.includes(x)));
        const same = had.length === has.length && had.every((x) => has.includes(x));
        const sends = !on('capabilities', med.includes('capabilities')) ? [] : ['capabilities']
          .concat(has.length || (same && med.includes('networkPolicy')) ? ['networkPolicy'] : [], MED_OPTIONAL.map(([k]) => k).filter((k) => on(k, med.includes(k))))
          .filter((k) => !sup || sup.includes(k));
        const now = med.filter((k) => k === 'capabilities' || k === 'networkPolicy' || MED_OPTIONAL.some(([o]) => o === k));
        const touched = want.capabilities != null || !same || MED_OPTIONAL.some(([k]) => want[k] != null);
        if (touched && sends.slice().sort().join() !== now.slice().sort().join()) steps.push(['/api/ports/lldp-tlvs', { ifIndex: r.port, med: sends }]);
        if ('medNotify' in onOffDiff(r, want, ['medNotify'])) steps.push(['/api/lldp/med-notify', { ifIndex: r.port, on: want.medNotify === '1' }]);
        for (const kind of ['coordinate', 'elin']) {
          if (want[kind] && want[kind].toLowerCase() !== (loc[kind] || '')) steps.push(['/api/ports/lldp-location', { ifIndex: r.port, kind, value: want[kind] }]);
        }
      }
      for (const x of pols) {
        if (want[pol(x)] == null) continue;
        const was = x.ports || [], rest = was.filter((n) => !ifxs.includes(n));
        const ports = (want[pol(x)] === '1' ? rest.concat(ifxs) : rest).sort((a, b) => a - b);
        if (ports.join() !== was.slice().sort((a, b) => a - b).join()) {
          steps.push(['/api/phonepower/policy/change', { number: x.number, app: x.app, vlan: x.vlan, priority: x.priority, dscp: x.dscp, tagged: !!x.tagged, ports }]);
        }
      }
      return steps;
    }, { done: () => panelLoad(s, 'phonepower') });
  }

  function paintLldpMedPortPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'portfeatures', 'the LLDP MED port settings');
    if (!d) return;
    const ph = (s._phonepower || {}).data || {};
    const pols = ph.policies || [];
    if (!s._ktReconcile && ph.voiceAuto) body.appendChild(el('div', 'card-sub', 'LLDP MED Network Policy for Voice Application is in Auto mode.'));
    const rows = ((d.lldp && d.lldp.ports) || []).filter((r) => r.port < 1000 && r.sends && r.sends.med);
    mountInto(body, s, p, 'lldp:medport', ['Port', 'LLDP MED Status', 'SNMP Notification', 'Network Policy', 'Location', 'PoE', 'Inventory', ''], rows.map((r) => {
      const name = portNameOf(s, r.port);
      const med = r.sends.med;
      const mine = policiesOn(pols, r.port);
      const loc = r.location || {};
      return {
        key: 'lm:' + r.port,
        cells: [{ v: name }, { pill: med.includes('capabilities') ? 'ok' : 'idle', v: lldpOnOff(med.includes('capabilities')) }, { v: lldpOnOff(r.medNotify) },
          { v: mine.length ? mine.map((x) => x.number + ' (' + medApp(x.app) + ')').join(', ') : 'None' },
          { v: lldpYes(med.includes('location') && !!(loc.civic || loc.elin || loc.coordinate)) }, { v: lldpYes(med.includes('extendedPSE')) }, { v: lldpYes(med.includes('inventory')) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · LLDP MED', [lldpMedPortTab(s, r, name, pols, !!ph.voiceAuto)], []), null, 'Change LLDP MED on ' + name)]),
            sig: 'lm:' + JSON.stringify([med, r.medNotify, mine.map((x) => x.number), loc]) }]
      };
    }), { editMany: (keys) => openLldpMedPorts(s, rowsOf(rows, keys, (r) => 'lm:' + r.port), pols) });
  }

  // The switch's own LLDP identity, the top of LLDP Port Status and of LLDP Local Information.
  function lldpGlobalRows(g) {
    return [['Chassis ID Subtype', lldpNA(g.chassisIdSubtype)], ['Chassis ID', lldpNA(g.chassisId)], ['System Name', lldpNA(g.sysName)],
      ['System Description', lldpNA(g.sysDesc)], ['Supported System Capabilities', (g.capSupported || []).join(', ') || 'N/A'],
      ['Enabled System Capabilities', (g.capEnabled || []).join(', ') || 'N/A'], ['Port ID Subtype', lldpNA(g.portIdSubtype)]];
  }
  const lldpPoeWords = (x) => (x ? [x.type, x.source, x.priority, x.valueW == null ? null : x.valueW + ' W'].map(lldpNA).join(', ') : 'N/A');

  // Read a page's LLDP answer once while it is shown; draw(null) on failure.
  function lldpFetch(s, p, slot, url, payload, box, words, draw) {
    const want = JSON.stringify(payload);
    if (p[slot] && p[slot].want === want) { if (!s._ktReconcile) draw(p[slot].data); return; }
    clear(box);
    box.appendChild(el('div', 'card-sub', 'Reading ' + words + '…'));
    apiPost(url, Object.assign({ target: s.target }, payload)).then(({ ok, body: b }) => {
      p[slot] = { want, data: ok ? b : null };
      if (JSON.stringify(payload) === want) draw(p[slot].data);
    }).catch(() => draw(null));
  }

  function paintLldpStatusPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'portfeatures', 'the LLDP port status');
    if (!d) return;
    if (!s._ktReconcile) { p._lldpStatusBox = el('div', 'lldp-status'); body.appendChild(p._lldpStatusBox); }
    const box = p._lldpStatusBox;
    lldpFetch(s, p, '_lldpStatus', '/api/lldp/status', {}, box, 'the LLDP port status', (x) => {
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read the LLDP port status.')); return; }
      box.appendChild(subHead('LLDP Port Status Global Information').node);
      mountSettings(box, s, p, 'lldp:status:global', lldpGlobalRows(x.global || {}).map(([label, v]) => settingRow('lg:' + label, label, '', { v })));
      box.appendChild(subHead('LLDP Port Status Table').node);
      mountInto(box, s, p, 'lldp:status', ['Interface', 'LLDP Status', 'LLDP MED Status', 'Local PoE', 'Remote PoE', '# of Neighbors', 'Neighbor Capability of 1st Device'],
        (x.ports || []).map((r) => ({
          key: 'ls:' + r.ifIndex,
          cells: [{ v: portNameOf(s, r.ifIndex) }, { v: LLDP_ADMIN_WORDS[r.admin] || lldpNA(r.admin) }, { v: lldpOnOff(r.med) },
            { v: lldpPoeWords(r.localPoe) }, { v: lldpPoeWords(r.remotePoe) }, { v: String(r.neighbours || 0) }, { v: (r.neighbourCaps || []).join(', ') }]
        })));
      box.appendChild(el('div', 'card-sub', 'PoE: power type, source, priority and value, as LLDP-MED reports them.'));
    });
  }

  // The LLDP Statistics Table (/api/lldp/statistics), read when shown.
  function paintLldpStatisticsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'portfeatures', 'the LLDP statistics');
    if (!d) return;
    if (!s._ktReconcile) { p._lldpStatsBox = el('div', 'lldp-stats'); body.appendChild(p._lldpStatsBox); }
    const box = p._lldpStatsBox;
    lldpFetch(s, p, '_lldpStats', '/api/lldp/statistics', {}, box, 'the LLDP statistics', (x) => {
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read the LLDP statistics.')); return; }
      const n = (v) => ({ v: v == null ? 'N/A' : grouped(v), mono: true });
      mountInto(box, s, p, 'lldp:stats', ['Interface', 'Tx frames total', 'Rx frames total', 'Rx frames discarded', 'Rx frames errors',
        'Rx TLVs discarded', 'Rx TLVs unrecognized', 'Neighbor\u2019s information deletion count'],
      (x.ports || []).map((r) => ({
        key: 'lst:' + r.ifIndex,
        cells: [{ v: portNameOf(s, r.ifIndex) }, n(r.txTotal), n(r.rxTotal), n(r.rxDiscarded), n(r.rxErrors), n(r.tlvsDiscarded), n(r.tlvsUnrecognized), n(r.deletions)]
      })));
      box.appendChild(el('div', 'card-sub', 'Counted since the switch started. A neighbour\u2019s information is deleted when it stops sending before its hold time runs out.'));
    });
  }

  function lldpLocalSections(x) {
    const m = x.management || {}; const mp = x.macPhy || {}; const ag = x.aggregation || {}; const ee = x.eee || {};
    const md = x.mdiPower || {}; const fw = x.fourWire || {}; const med = x.med || {}; const ps = x.pse || {};
    const inv = x.inventory || {}; const loc = x.location || {};
    const tf = (v) => (v == null ? 'N/A' : (v ? 'True' : 'False'));
    const civic = loc.civic ? Object.keys(loc.civic).filter((k) => k !== 'other').map((k) => loc.civic[k]).join(', ') : null;
    return [
      ['Global', lldpGlobalRows(x.global || {}).concat([['Port ID', lldpNA(x.portId)], ['Port Description', lldpNA(x.portDesc)]])],
      ['Management Address', [['IPv4 Address', lldpNA(m.ipv4)], ['IPv6 Global Address', lldpNA(m.ipv6Global)], ['IPv6 Link Local Address', lldpNA(m.ipv6LinkLocal)]]],
      ['MAC/PHY Details', [['Auto-Negotiation Supported', tf(mp.autonegSupported)], ['Auto-Negotiation Enabled', tf(mp.autonegEnabled)],
        ['Auto-Negotiation Advertised Capabilities', (mp.advertised || []).join(', ') || 'N/A'], ['Operational MAU Type', lldpNA(mp.mauWords || mp.mau)]]],
      ['802.3 Details', [['802.3 Maximum Frame Size', lldpNA(x.maxFrame)]]],
      ['802.3 Link Aggregation', [['Aggregation Capability', ag.capable ? 'Capable' : 'Not capable'], ['Aggregation Status', ag.enabled ? 'Aggregated' : 'Not aggregated'],
        ['Aggregation Port ID', lldpNA(ag.portId)]]],
      ['802.3 Energy Efficient Ethernet (EEE)', [['Local Tx', lldpNA(ee.tx)], ['Local Rx', lldpNA(ee.rx)], ['Remote Tx Echo', lldpNA(ee.remoteTxEcho)], ['Remote Rx Echo', lldpNA(ee.remoteRxEcho)]]],
      ['802.3 Power via MDI', [['MDI Power Support Port Class', lldpNA(md.portClass)], ['PSE MDI Power Support', lldpYes(md.supported)], ['PSE MDI Power State', lldpOnOff(md.enabled) || 'N/A'],
        ['PSE Power Pair Control Ability', lldpYes(md.pairControl)], ['PSE Power Pair', lldpNA(md.pairs)], ['PSE Power Class', lldpNA(md.class)]]],
      ['4-Wire Power via MDI', [['4-Pair PoE Supported', lldpYes(fw.supported)], ['Spare Pair Detection/Classification Required', lldpYes(fw.detectionRequired)],
        ['PD Spare Pair Desired State', fw.pdDesired ? 'Enabled' : 'Disabled'], ['PD Spare Pair Operational State', fw.pdOperational ? 'Enabled' : 'Disabled']]],
      ['MED Details', [['Capabilities Supported', (med.supported || []).join(', ') || 'N/A'], ['Current Capabilities', (med.current || []).join(', ') || 'N/A'], ['Device Class', lldpNA(med.deviceClass)]]],
      ['Extended PSE Information', [['PoE Device Type', lldpNA(ps.type)], ['PoE Power Source', lldpNA(ps.source)], ['PoE Power Priority', lldpNA(ps.priority)],
        ['PoE Power Value', ps.valueW == null ? 'N/A' : ps.valueW + ' Watts']]],
      ['Inventory Information', [['Hardware Revision', lldpNA(inv.hardware)], ['Firmware Revision', lldpNA(inv.firmware)], ['Software Revision', lldpNA(inv.software)],
        ['Serial Number', lldpNA(inv.serial)], ['Manufacturer Name', lldpNA(inv.manufacturer)], ['Model Name', lldpNA(inv.model)], ['Asset ID', lldpNA(inv.asset)]]],
      ['Location Information', [['Civic', lldpNA(civic)], ['Coordinates', lldpNA(loc.coordinate)], ['ECS ELIN', lldpNA(loc.elin)]]]
    ];
  }

  function paintLldpLocalPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'portfeatures', 'the LLDP ports');
    if (!d) return;
    const ports = ((d.lldp && d.lldp.ports) || []).filter((r) => r.port < 1000);
    if (!ports.length) { body.appendChild(el('div', 'card-sub', 'The switch reported no LLDP ports.')); return; }
    if (!p._lldpPort || !ports.some((r) => String(r.port) === p._lldpPort)) p._lldpPort = String(ports[0].port);
    if (!s._ktReconcile) {
      const sel = selectInput(ports.map((r) => ({ value: String(r.port), label: portNameOf(s, r.port) })), p._lldpPort);
      sel.setAttribute('aria-label', 'Interface');
      sel.addEventListener('change', () => { p._lldpPort = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field('Interface', sel));
      p._lldpLocalBox = el('div', 'lldp-local');
      body.appendChild(p._lldpLocalBox);
    }
    const box = p._lldpLocalBox;
    const ifx = Number(p._lldpPort);
    lldpFetch(s, p, '_lldpLocal', '/api/lldp/local', { ifIndex: ifx }, box, 'what ' + portNameOf(s, ifx) + ' advertises', (x) => {
      if (Number(p._lldpPort) !== ifx) return;
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read what this port advertises.')); return; }
      for (const [title, list] of lldpLocalSections(x)) {
        box.appendChild(subHead(title).node);
        mountSettings(box, s, p, 'lldp:local:' + title, list.map(([label, v]) => settingRow('ll:' + label, label, '', { v })));
      }
      const pol = x.policies || [];
      box.appendChild(subHead('Network Policy Table').node);
      mountInto(box, s, p, 'lldp:local:policies', ['Application Type', 'VLAN ID', 'VLAN Type', 'User Priority', 'DSCP'], pol.map((r, i) => ({
        key: 'lp:' + i, cells: [{ v: r.app }, { v: lldpNA(r.vlan) }, { v: r.vlanType }, { v: lldpNA(r.priority) }, { v: lldpNA(r.dscp) }]
      })));
    });
  }
