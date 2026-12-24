  // =================================================================
  // 49-mcast-groups.js: Multicast > MAC Group Address and IP Multicast
  // Group Address, the static multicast groups, as the switch's own web
  // page has them. One server-side reader (SERVER_PANELS `mcastgroups`,
  // reads/mcastgroups.go) and four writes (/api/mcast-groups/...).
  // =================================================================

  // d = { filtering, vlans: [{ vlan, ipv4, ipv6 }], mac: [{ vlan, mac,
  //   static: [ifIndex], forbidden: [ifIndex] }], ip: [{ vlan, family, group,
  //   source, static, forbidden }] }
  const MCAST_GROUP_PAGES = ['mcmac', 'mcip'];
  for (const k of MCAST_GROUP_PAGES) { SHARES_READER[k] = ['mcastgroups']; KEYED_PANELS.add(k); }

  const MC_METHOD_WORDS = { 'mac-group': 'MAC Group Address', 'ip-group': 'IP Group Address', 'ip-src-group': 'Source Specific IP Group Address' };

  // Port names in the switch's order, or None.
  const mcPortsText = (s, list) => ((list || []).length ? list.map((i) => portNameOf(s, i)).join(', ') : 'None');

  // Ports and LAGs, for the membership table.
  function mcPortIds(s) {
    return portLagIfxs(s);
  }

  // The group's ports: one row per port with Static, Forbidden or None, as
  // the switch's page sets them. Returns a reader of { static, forbidden }.
  function mcMembership(s, pane, g) {
    const sec = formSection('Interfaces');
    pane.appendChild(sec.sec);
    const pick = new Map();
    const rows = mcPortIds(s).map((i) => {
      const cur = (g && g.static || []).includes(i) ? 'static' : ((g && g.forbidden || []).includes(i) ? 'forbidden' : '');
      const sel = wordsInput([{ label: 'None', value: '' }, { label: 'Static', value: 'static' }, { label: 'Forbidden', value: 'forbidden' }], cur);
      sel.setAttribute('aria-label', portNameOf(s, i) + ' membership');
      pick.set(i, sel);
      return [{ v: portNameOf(s, i) }, { cellNode: sel }];
    });
    sec.body.appendChild(plainTable(s, ['Interface', 'Membership'], rows));
    sec.body.appendChild(el('div', 'card-sub', 'Static: the group is always sent out of the port. Forbidden: never, even when a host on the port joins it. None: as IGMP or MLD snooping learns.'));
    return () => {
      const out = { static: [], forbidden: [] };
      for (const [i, sel] of pick) if (sel.value) out[sel.value].push(i);
      return out;
    };
  }

  function mcVlanChoices(d) {
    return (d.vlans || []).map((v) => ({ label: String(v.vlan), value: String(v.vlan) }));
  }

  // ---- MAC Group Address ----

  function mcMacForm(s, d, g, pane) {
    const sec = formSection('MAC Group Address');
    pane.appendChild(sec.sec);
    const vlan = selectInput(mcVlanChoices(d), g ? String(g.vlan) : '');
    vlan.setAttribute('aria-label', 'VLAN ID');
    const mac = textInput(g ? g.mac : '', '01:00:5e:7f:00:fa'); mac.maxLength = 17; mac.size = 20;
    mac.setAttribute('aria-label', 'MAC Group Address');
    if (g) { vlan.disabled = true; mac.disabled = true; }
    sec.body.appendChild(field('VLAN ID', vlan));
    sec.body.appendChild(field('MAC Group Address', mac));
    const members = mcMembership(s, pane, g);
    const { actions, apply } = applyActions(g ? 'Apply' : 'Add');
    apply.addEventListener('click', (e) => {
      const m = mac.value.trim();
      if (!/^([0-9a-f]{2}[:-]?){5}[0-9a-f]{2}$/i.test(m)) { toast('The MAC group address is six octets, such as 01:00:5e:7f:00:fa.', 'error'); return; }
      if (!(parseInt(m.slice(0, 2), 16) & 1)) { toast('That is not a multicast address: its first octet must be odd, such as 01.', 'error'); return; }
      panelWrite('mcastgroups', e.currentTarget, s, '/api/mcast-groups/mac', Object.assign({ vlan: Number(vlan.value), mac: m }, members()),
        g ? 'Apply' : 'Add the MAC group', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  function paintMcMac(s, body, p, d) {
    const list = d.mac || [];
    if (!s._ktReconcile) setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, 'Add MAC Group Address',
      [{ label: 'MAC Group Address', fill: (pane) => mcMacForm(s, d, null, pane) }], []), 'Add a MAC group address'));
    if (gateMoved(s, p, 'mcmac', [list.length > 0])) return;
    if (!list.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No MAC group addresses yet. Add one to send a multicast MAC address to set ports in a VLAN.'));
      return;
    }
    mountInto(body, s, p, 'mcmac:rows', ['VLAN ID', 'MAC Group Address', 'Static Ports', 'Forbidden Ports', ''], list.map((g) => ({
      key: g.vlan + ':' + g.mac,
      cells: [{ v: String(g.vlan) }, { v: g.mac, mono: true }, { v: mcPortsText(s, g.static) }, { v: mcPortsText(s, g.forbidden) },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'MAC group ' + g.mac + ' in VLAN ' + g.vlan,
            [{ label: 'MAC Group Address', fill: (pane) => mcMacForm(s, d, g, pane) }], []), null, 'Change this group’s ports'),
          actBtnConfirm('Delete', (e) => panelWrite('mcastgroups', e.currentTarget, s, '/api/mcast-groups/mac/remove', { vlan: g.vlan, mac: g.mac }, 'Delete'),
            'danger', 'Delete this MAC group address', { confirmText: 'Tap again to delete' })]),
        sig: 'm:' + JSON.stringify([g.static, g.forbidden]) }]
    })), { filter: [{ label: 'VLAN ID', kind: 'vlan' }, { label: 'MAC Group Address', kind: 'mac' }] });
  }

  // ---- IP Multicast Group Address ----

  function mcIpForm(s, d, g, pane) {
    const sec = formSection('IP Multicast Group Address');
    pane.appendChild(sec.sec);
    const vlan = selectInput(mcVlanChoices(d), g ? String(g.vlan) : '');
    vlan.setAttribute('aria-label', 'VLAN ID');
    const group = textInput(g ? g.group : '', '239.255.0.250'); group.size = 24;
    group.setAttribute('aria-label', 'IP Multicast Group Address');
    const src = textInput(g ? g.source : '', 'Any'); src.size = 24;
    src.setAttribute('aria-label', 'Source IP Address');
    if (g) { vlan.disabled = true; group.disabled = true; src.disabled = true; }
    sec.body.appendChild(field('VLAN ID', vlan));
    sec.body.appendChild(field('IP Multicast Group Address', group));
    sec.body.appendChild(field('Source IP Address (blank for any)', src));
    sec.body.appendChild(el('div', 'card-sub', 'A source takes effect when the VLAN forwards by Source Specific IP Group Address (Multicast > Properties).'));
    const members = mcMembership(s, pane, g);
    const { actions, apply } = applyActions(g ? 'Apply' : 'Add');
    apply.addEventListener('click', (e) => {
      if (!group.value.trim()) { toast('Enter the IP multicast group address.', 'error'); return; }
      panelWrite('mcastgroups', e.currentTarget, s, '/api/mcast-groups/ip',
        Object.assign({ vlan: Number(vlan.value), group: group.value.trim(), source: src.value.trim() }, members()),
        g ? 'Apply' : 'Add the IP group', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  function paintMcIp(s, body, p, d) {
    const list = d.ip || [];
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, 'Add IP Multicast Group Address',
        [{ label: 'IP Multicast Group Address', fill: (pane) => mcIpForm(s, d, null, pane) }], []), 'Add an IP multicast group address'));
    }
    if (gateMoved(s, p, 'mcip', [list.length > 0, d.filtering])) return;
    if (!s._ktReconcile && d.filtering === false) {
      const note = el('div', 'warnline', 'Bridge Multicast Filtering is off. For IP multicast groups to take effect, turn it on in Multicast > Properties' +
        ' and set the VLAN to forward by IP Group Address. ');
      if (typeof PAGES === 'object' && PAGES.mcprops) note.appendChild(openPageLink(s, 'mcprops'));
      body.appendChild(note);
    }
    if (!list.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No IP multicast group addresses yet.'));
      return;
    }
    const method = (g) => {
      const v = (d.vlans || []).find((x) => x.vlan === g.vlan);
      return v ? (MC_METHOD_WORDS[g.family === 'ipv6' ? v.ipv6 : v.ipv4] || '') : '';
    };
    mountInto(body, s, p, 'mcip:rows', ['VLAN ID', 'IP Multicast Group Address', 'Source IP Address', 'Static Ports', 'Forbidden Ports', 'VLAN Forwards By', ''], list.map((g) => ({
      key: g.vlan + ':' + g.group + ':' + g.source, v6: g.family === 'ipv6',
      cells: [{ v: String(g.vlan) }, { v: g.group, mono: true }, { v: g.source || 'Any', mono: !!g.source },
        { v: mcPortsText(s, g.static) }, { v: mcPortsText(s, g.forbidden) }, { v: method(g) },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'IP group ' + g.group + ' in VLAN ' + g.vlan,
            [{ label: 'IP Multicast Group Address', fill: (pane) => mcIpForm(s, d, g, pane) }], []), null, 'Change this group’s ports'),
          actBtnConfirm('Delete', (e) => panelWrite('mcastgroups', e.currentTarget, s, '/api/mcast-groups/ip/remove',
            { vlan: g.vlan, group: g.group, source: g.source }, 'Delete'), 'danger', 'Delete this IP multicast group address', { confirmText: 'Tap again to delete' })]),
        sig: 'i:' + JSON.stringify([g.static, g.forbidden]) }]
    })), { filter: [{ label: 'VLAN ID', kind: 'vlan' }, { label: 'IP Version', kind: 'select', of: (r) => (r.v6 ? 'Version 6' : 'Version 4'), options: ['Version 4', 'Version 6'] },
      { label: 'IP Multicast Group Address', kind: 'text' }, { label: 'Source IP Address', kind: 'text' }] });
  }

  function paintMcastGroupsPanel(s, body, p, key) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'mcastgroups', 'the static multicast groups');
    if (!d) return;
    if (key === 'mcmac') paintMcMac(s, body, p, d);
    else paintMcIp(s, body, p, d);
  }
