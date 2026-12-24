  // =================================================================
  // 51-link-pages.js: three pages of the switch's own web page that the
  // app lacked. RSPAN VLAN (a card on Maintain > Diagnostics > SPAN &
  // RSPAN, read with the port defaults: d.mirror.rspanVlan), LLDP
  // Overloading (Administration > Discovery - LLDP) and UDLD Neighbors
  // (Port Management > UDLD), both read when shown (/api/lldp/overloading,
  // /api/ports/udld/neighbours; reads/linkpages.go).
  // =================================================================

  SHARES_READER.rspan = ['portfeatures'];
  SHARES_READER.lldpovl = ['portfeatures'];
  SHARES_READER.udldnbr = ['portfeatures'];
  for (const k of ['rspan', 'lldpovl', 'udldnbr']) KEYED_PANELS.add(k);

  // The switch's names for the LLDPDU's TLV groups (rlLldpTxOverloadingGroupId).
  const LLDP_OVL_GROUPS = { mandatory: 'Mandatory TLVs', optional: 'LLDP Optional TLVs', medCap: 'LLDP MED Capabilities',
    medLocation: 'LLDP MED Location', medNetPolicy: 'LLDP MED Network Policy', medPoe: 'LLDP MED Extended Power via MDI',
    medInventory: 'LLDP MED Inventory', xDot3: '802.3 TLVs', xDot1: '802.1 TLVs', dcbx: 'DCBX TLVs', cisco: 'Cisco TLVs' };
  const UDLD_NBR_STATE = { disabled: 'Disabled', enabled: 'Enabled', undefined: 'Undefined', bidirectional: 'Bidirectional' };

  // RSPAN VLAN: the VLAN that carries mirrored traffic to another switch.
  // VLAN 1 and the VLAN this app reaches the switch on are not offered: an
  // RSPAN VLAN carries only mirrored copies, so the app would be cut off.
  function paintRspanPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = pfReady(s, body, p, 'the RSPAN VLAN');
    if (!d) return;
    const cur = d.mirror ? d.mirror.rspanVlan : null;
    const mgmt = typeof managementVlan === 'function' ? managementVlan(s) : null;
    const vids = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => n > 1 && n !== mgmt).sort((a, b) => a - b);
    if (cur && vids.indexOf(cur) < 0) vids.push(cur);
    const opts = [{ value: '0', label: 'None' }].concat(vids.map((v) => ({ value: String(v), label: vlanLabel(s, v) })));
    mountSettings(body, s, p, 'rspan:vlan', [
      settingRow('rspan', 'RSPAN VLAN', 'The VLAN that carries mirrored traffic between switches for a remote mirroring session. A VLAN must be in VLAN Settings before it can be chosen.' +
        (mgmt ? ' VLAN ' + mgmt + ' is left out: this app reaches the switch through it.' : ''),
        cur == null ? { v: 'Not reported' } : { cellNode: selectSet(opts, String(cur || 0),
          (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/rspan-vlan', { vlan: Number(v) }, 'Set the RSPAN VLAN'), 'RSPAN VLAN'), sig: 'rspan:' + cur + ':' + vids.join(',') })
    ]);
  }

  // Read a page's answer once while it is shown (lldpFetch, 49-lldp.js),
  // again after the card's refresh.
  function linkFetch(s, p, slot, url, box, words, draw) {
    if (!s._ktReconcile) p[slot] = null;
    lldpFetch(s, p, slot, url, {}, box, words, draw);
  }

  function paintLldpOverloadingPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = pfReady(s, body, p, 'LLDP overloading');
    if (!d) return;
    if (!s._ktReconcile) { p._lldpOvlBox = el('div', 'lldp-ovl'); body.appendChild(p._lldpOvlBox); }
    const box = p._lldpOvlBox;
    linkFetch(s, p, '_lldpOvl', '/api/lldp/overloading', box, 'the LLDP overloading table', (x) => {
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read the LLDP overloading table.')); return; }
      const ports = x.ports || [];
      mountInto(box, s, p, 'lldp:ovl', ['Interface', 'Total Bytes In-Use', 'Available Bytes Left', 'Status', ''], ports.map((r) => ({
        key: 'lo:' + r.ifIndex,
        cells: [{ v: portNameOf(s, r.ifIndex) }, { v: lldpNA(r.inUseBytes) }, { v: lldpNA(r.leftBytes) },
          { pill: r.overloading ? 'warn' : 'ok', v: r.overloading ? 'Overloading' : 'Not Overloading' },
          { cellNode: actGroup([actBtn('Details', () => openLldpOvlDetails(s, r), null, 'The TLV groups this port sends and their sizes')]), sig: 'd' }]
      })));
      box.appendChild(el('div', 'card-sub', ports.length ? 'An LLDP frame holds about 1500 bytes. When the TLVs a port is set to send do not fit, the switch leaves out the groups that come last and the port shows Overloading.'
        : 'The switch reported no ports.'));
    });
  }

  // One port's details: each TLV group in the order it goes into the frame.
  function openLldpOvlDetails(s, row) {
    const name = portNameOf(s, row.ifIndex);
    openTabbedPopout(s, 'LLDP Overloading: ' + name, [{ label: 'Details', fill: (pane) => {
      pane.appendChild(el('div', 'card-sub', 'Reading what ' + name + ' sends…'));
      apiPost('/api/lldp/overloading/port', { target: s.target, ifIndex: row.ifIndex }).then(({ ok, body: b }) => {
        clear(pane);
        if (!ok || !b) { pane.appendChild(el('div', 'card-sub', 'Could not read the TLV groups of ' + name + '.')); return; }
        const sec = formSection(name);
        sec.body.appendChild(field('Total Bytes In-Use', el('span', null, lldpNA(row.inUseBytes))));
        sec.body.appendChild(field('Available Bytes Left', el('span', null, lldpNA(row.leftBytes))));
        sec.body.appendChild(field('Status', el('span', null, row.overloading ? 'Overloading' : 'Not Overloading')));
        pane.appendChild(sec.sec);
        const groups = b.groups || [];
        pane.appendChild(groups.length ? plainTable(s, ['TLV Group', 'Size (Bytes)', 'Status'], groups.map((g) => [
          { v: LLDP_OVL_GROUPS[g.group] || lldpNA(g.group) }, { v: lldpNA(g.sizeBytes) },
          { pill: g.overloading ? 'warn' : 'ok', v: g.overloading ? 'Overloading' : 'Transmitted' }]))
          : el('div', 'card-sub', 'The switch listed no TLV groups for this port.'));
      }).catch(() => { clear(pane); pane.appendChild(el('div', 'card-sub', 'Could not read the TLV groups of ' + name + '.')); });
    } }], []);
  }

  function paintUdldNeighboursPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = pfReady(s, body, p, 'the UDLD neighbors');
    if (!d) return;
    if (!s._ktReconcile) { p._udldNbrBox = el('div', 'udld-nbr'); body.appendChild(p._udldNbrBox); }
    const box = p._udldNbrBox;
    linkFetch(s, p, '_udldNbr', '/api/ports/udld/neighbours', box, 'the UDLD neighbors', (x) => {
      clear(box);
      if (!x) { box.appendChild(el('div', 'card-sub', 'Could not read the UDLD neighbors.')); return; }
      const list = x.neighbours || [];
      mountInto(box, s, p, 'udld:nbr', ['Interface Name', 'Device ID', 'Device MAC', 'Device Name', 'Port ID', 'State', 'Neighbor Expiration Time (Sec.)', 'Neighbor Message Time (Sec.)'],
        list.map((r) => ({
          key: 'un:' + r.ifIndex + ':' + r.deviceId + ':' + r.portId,
          cells: [{ v: portNameOf(s, r.ifIndex) }, { v: r.deviceId, mono: true }, { v: r.mac || '', mono: true }, { v: r.deviceName || '' }, { v: r.portId },
            { pill: r.state === 'bidirectional' ? 'ok' : 'idle', v: UDLD_NBR_STATE[r.state] || lldpNA(r.state) },
            { v: lldpNA(r.expiresSec) }, { v: lldpNA(r.messageTimeSec) }]
        })), { filter: [{ label: 'Interface Name', kind: 'select' }] });
      if (!list.length) box.appendChild(el('div', 'card-sub', 'No UDLD neighbor. A port lists the switch at its other end once UDLD runs on both ends of the link (UDLD Interface Settings).'));
    });
  }
