  // =================================================================
  // 37-dhcp-dos.js: DHCP relay (switch-dhcp.js, the `dhcp` reader) and DoS
  // prevention (switch-security.js, read with the `security` reader).
  // =================================================================

  // Both are keyed panels with a server-side reader (standard B1 family
  // b2). s._dhcpSet = { data, fetchedAt, loading, liveAt, collected }; DoS
  // prevention draws from s._secSet (SHARES_READER).

  // The reader's data for `key`, or null after saying why there is none yet.
  function serverPanelReady(s, body, p, key, words) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the ' + words + '.')); return null; }
    const def = SERVER_PANELS[key];
    const st = s[def.state] = s[def.state] || {};
    if (!s._ktReconcile) panelEnsure(s, key);
    const d = st.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._srvShape !== shape) { s._ktStructural = true; return null; }
    p._srvShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return null; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read the ' + words + ': ' + d.error)); return null; }
    return d;
  }

  // An add row under a list: labelled boxes and one button. Full paint only.
  function addRow(s, body, fields, label, onAdd) {
    if (s._ktReconcile) return;
    const row = el('div', 'maint-row');
    const boxes = fields.map(([title, placeholder, size]) => {
      const b = textInput('', placeholder); b.size = size || 16;
      row.appendChild(field(title, b));
      return b;
    });
    const btn = el('button', 'btn', label); btn.type = 'button';
    btn.addEventListener('click', (e) => onAdd(e.currentTarget, boxes.map((b) => b.value.trim())));
    row.appendChild(btn);
    body.appendChild(row);
  }

  const isIpv4 = (a) => /^\d{1,3}(\.\d{1,3}){3}$/.test(a) && a.split('.').every((x) => Number(x) <= 255);

  // ---- DHCP relay ----

  function paintDhcpPanel(s, body, p) {
    const d = serverPanelReady(s, body, p, 'dhcp', 'DHCP settings');
    if (!d) return;
    const relay = d.relay || {};
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    // The sub-headings carry counts and are drawn on a full paint only, so a
    // change in what they say repaints the panel.
    const shape = [relay.supported, relay.enabled, (relay.servers || []).length, (relay.vlans || []).length, relay.nonIpVlans, relay.maxNonIpVlans].join();
    if (s._ktReconcile && p._dhcpShape !== shape) { s._ktStructural = true; return; }
    p._dhcpShape = shape;
    if (relay.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch says it cannot relay DHCP.')); return; }

    mountSettings(body, s, p, 'dhcp:sw', [
      settingRow('r:on', 'DHCP relay', 'Passes DHCP requests from the VLANs below to your DHCP servers, so devices there get an address from a server on another network.',
        toggleCell(relay.enabled, (btn) => panelWrite('dhcp', btn, s, '/api/dhcp/relay', { enabled: !relay.enabled }, (relay.enabled ? 'Turn off' : 'Turn on') + ' DHCP relay'),
          { danger: true, label: 'DHCP relay', confirmText: 'Tap again to turn off', explain: 'Devices on relayed VLANs stop getting addresses.' }))
    ]);
    // Hidden until on (A5): with relay off, its servers and VLANs are not drawn.
    if (relay.enabled === false) {
      if (!s._ktReconcile) body.appendChild(offNote('Turn on DHCP relay to choose its servers and the VLANs it relays from',
        [(relay.servers || []).length && nOf(relay.servers.length, 'server'), (relay.vlans || []).length && nOf(relay.vlans.length, 'VLAN') + ' set to relay']));
      return;
    }

    // ---- servers ----
    const servers = relay.servers || [];
    sub('DHCP Relay Server Table', servers.length ? nOf(servers.length, 'server', 'servers')
      : 'none yet: add the address of the server that should answer');
    mountInto(body, s, p, 'dhcp:servers', ['DHCP server IP address', ''], servers.map((ip) => ({
      key: 's:' + ip,
      cells: [{ v: ip, mono: true },
        { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('dhcp', e.currentTarget, s, '/api/dhcp/relay-server/remove', { ip }, 'Remove'), 'danger', null,
          { confirmText: 'Tap again to remove', explain: 'The switch stops passing requests to ' + ip + '.' })]), sig: 'rm' }]
    })));
    addRow(s, body, [['DHCP server IP address', '192.0.2.67', 16]], 'Add server', (btn, [ip]) => {
      if (!isIpv4(ip)) { toast('Give the server as an IPv4 address like 192.0.2.67.', 'error'); return; }
      panelWrite('dhcp', btn, s, '/api/dhcp/relay-server/add', { ip }, 'Add server');
    });

    // ---- VLANs ----
    const on = new Set(relay.vlans || []);
    const ids = Array.from(new Set([...((s.health && s.health.vlans) || []).map((v) => Number(v.index)), ...on]))
      .filter((n) => Number.isInteger(n) && n >= 1).sort((a, b) => a - b);
    const limit = relay.maxNonIpVlans != null && relay.nonIpVlans != null
      ? ' A VLAN without an IP address on the switch can relay too; ' + relay.nonIpVlans + ' of ' + relay.maxNonIpVlans + ' such VLANs are in use.' : '';
    sub('VLANs that relay', 'Requests are relayed from the VLANs turned on here.' + limit);
    mountInto(body, s, p, 'dhcp:vlans', ['VLAN', 'Relay'], ids.map((v) => ({
      key: 'v:' + v,
      cells: [{ v: vlanLabel(s, v) },
        toggleCell(on.has(v), (btn) => panelWrite('dhcp', btn, s, '/api/dhcp/relay-vlan', { vlan: v, on: !on.has(v) }, (on.has(v) ? 'Turn off' : 'Turn on') + ' relay'),
          { danger: true, label: 'Relay on VLAN ' + v, confirmText: 'Tap again to stop relaying' })]
    })));
  }

  // ---- DoS prevention ----

  // The switch's DoS Prevention and SYN Protection Mode choices, in its
  // order; interface-level alone is one more the MIB has, last.
  const DOS_MODE_OPTS = [
    { label: 'Disable', value: 'off' },
    { label: 'System-level prevention', value: 'switch-wide' },
    { label: 'System-level and interface-level prevention', value: 'all' },
    { label: 'Interface-level prevention', value: 'per-port' }
  ];
  const SYN_MODE_OPTS = [{ label: 'Disable', value: 'off' }, { label: 'Report', value: 'report' }, { label: 'Block and report', value: 'block' }];
  const DENY_WORDS = { syn: 'TCP SYN', icmp: 'Ping (ICMP)', fragmented: 'Fragments' };

  function paintDosPanel(s, body, p) {
    const d = secReady(s, body, p);
    if (!d) return;
    const dos = d.dos || {};
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const set = (payload, label) => (btn) => panelWrite('security', btn, s, '/api/security/dos', payload, label);
    // Hidden until on (A5): with DoS prevention off, only its mode shows.
    const off = dos.mode === 'off';
    const rules = (dos.denyRules || []).map((r) => ({ key: 'd:' + [r.ifIndex, r.type, r.ip, r.mask, r.port].join(':'),
      cells: [{ v: portNameOf(s, r.ifIndex) }, { v: DENY_WORDS[r.type] || r.type }, { v: r.ip === '0.0.0.0' ? 'Any' : r.ip + ' / ' + r.mask, mono: true }, { v: r.port ? String(r.port) : 'Any' }] }));
    const rates = (dos.synRates || []).map((r) => ({ key: 'r:' + [r.ifIndex, r.ip, r.mask].join(':'),
      cells: [{ v: portNameOf(s, r.ifIndex) }, { v: 'SYN limit ' + r.rate + ' a second' }, { v: r.ip === '0.0.0.0' ? 'Any' : r.ip + ' / ' + r.mask, mono: true }, { v: '' }] }));
    const mars = dos.martians || [];
    // What the switch keeps that is not its default (.253 out of the box,
    // SWITCH-NOTES): SYN-FIN dropped, SYN flood blocks at 80 a second for 60 s.
    const kept = !off ? [] : [
      dos.synFin === false && 'TCP packets with SYN and FIN are let through',
      dos.reservedMartian && 'reserved source addresses dropped',
      dos.synMode && dos.synMode !== 'block' && 'SYN protection mode ' + ((SYN_MODE_OPTS.find((o) => o.value === dos.synMode) || {}).label || dos.synMode).toLowerCase(),
      dos.synThreshold != null && dos.synThreshold !== 80 && dos.synThreshold + ' SYN packets a second',
      dos.synRecovery != null && dos.synRecovery !== 60 && 'blocked ports open after ' + dos.synRecovery + ' s',
      ...(dos.known || []).filter((a) => a.on).map((a) => a.name + ' blocked'),
      mars.length && nOf(mars.length, 'dropped source range'),
      rules.length + rates.length && nOf(rules.length + rates.length, 'per-port rule')
    ];
    if (gateMoved(s, p, 'dos', [off, kept, (dos.known || []).length > 0, rules.length + rates.length > 0])) return;

    const modeRow = settingRow('mode', 'DoS prevention', 'Which rules the switch applies: switch-wide ones, and those set for single ports.',
      dos.mode == null ? { v: 'Not reported' } : { cellNode: choiceSet(DOS_MODE_OPTS, dos.mode, (v, btn) => set({ mode: v }, 'Set')(btn), 'DoS prevention'), sig: 'm:' + dos.mode });
    if (off) {
      mountSettings(body, s, p, 'dos:sw', [modeRow]);
      if (!s._ktReconcile) body.appendChild(offNote('Choose which rules DoS prevention applies to see and change them', kept));
      return;
    }
    // The switch's Security Suite Settings, then its SYN Protection and
    // Martian Addresses pages, in that order.
    mountSettings(body, s, p, 'dos:sw', [modeRow]);
    if ((dos.known || []).length) {
      sub('Denial of Service Protection', 'Blocks the ports these attack tools use.');
      mountSettings(body, s, p, 'dos:known', dos.known.map((a) => settingRow('k:' + a.id, a.name, '',
        toggleCell(a.on, (btn) => panelWrite('security', btn, s, '/api/security/dos-attack', { attack: a.id, on: !a.on }, (a.on ? 'Turn off ' : 'Turn on ') + a.name), { label: a.name }))));
    }

    sub('SYN Protection', '');
    mountSettings(body, s, p, 'dos:syn', [
      settingRow('synfin', 'Block SYN-FIN packets', 'No normal connection sends TCP packets with both SYN and FIN set; scanners do.',
        toggleCell(dos.synFin, set({ synFin: !dos.synFin }, (dos.synFin ? 'Turn off' : 'Turn on') + ' the SYN-FIN check'), { label: 'Block SYN-FIN packets' })),
      settingRow('synmode', 'SYN protection mode', 'What the switch does when a port sends it more TCP SYN packets a second than the threshold below.',
        dos.synMode == null ? { v: 'Not reported' } : { cellNode: choiceSet(SYN_MODE_OPTS, dos.synMode, (v, btn) => set({ synMode: v }, 'Set')(btn), 'SYN protection mode'), sig: 'sm:' + dos.synMode }),
      settingRow('synthr', 'SYN protection threshold', 'SYN packets a second above which a port counts as under attack. The switch\u2019s default is 80.',
        dos.synThreshold == null ? { v: 'Not reported' } : { cellNode: numberSet(dos.synThreshold, 1, 65535, (n, btn) => set({ synThreshold: n }, 'Set')(btn), 'SYN protection threshold', 'pps'), sig: 't:' + dos.synThreshold }),
      settingRow('synrec', 'SYN protection period', 'Seconds before a port blocked for it opens again. The switch\u2019s default is 60.',
        dos.synRecovery == null ? { v: 'Not reported' } : { cellNode: numberSet(dos.synRecovery, 1, 65535, (n, btn) => set({ synRecovery: n }, 'Set')(btn), 'SYN protection period', 's'), sig: 'r:' + dos.synRecovery })
    ]);

    sub('Martian Addresses', 'Packets from these source addresses are dropped.');
    mountSettings(body, s, p, 'dos:reserved', [
      settingRow('martian', 'Reserved Martian addresses', 'Also drops packets from addresses no real device uses, such as 0.0.0.0/8 and 127.0.0.0/8.',
        toggleCell(dos.reservedMartian, set({ reservedMartian: !dos.reservedMartian }, (dos.reservedMartian ? 'Turn off' : 'Turn on') + ' the reserved-address check'), { label: 'Reserved Martian addresses' }))
    ]);
    mountInto(body, s, p, 'dos:martians', ['IP address', 'Mask', ''], mars.map((m) => ({
      key: 'm:' + m.ip + '/' + m.mask,
      cells: [{ v: m.ip, mono: true }, { v: m.mask, mono: true },
        { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('security', e.currentTarget, s, '/api/security/martian/remove', { ip: m.ip, mask: m.mask }, 'Remove'), 'danger', null,
          { confirmText: 'Tap again to remove' })]), sig: 'rm' }]
    })));
    addRow(s, body, [['IP address', '203.0.113.0', 16], ['Mask', '255.255.255.0', 16]], 'Add range', (btn, [ip, mask]) => {
      if (!isIpv4(ip) || !isIpv4(mask)) { toast('Give the range as an address and a mask, like 203.0.113.0 and 255.255.255.0.', 'error'); return; }
      panelWrite('security', btn, s, '/api/security/martian/add', { ip, mask }, 'Add range');
    });

    // ---- per-port rules, as the switch has them ----
    if (rules.length || rates.length) {
      sub('Per-port rules', 'Set on the switch for single ports. They apply while the mode includes per-port rules.');
      mountInto(body, s, p, 'dos:rules', ['Port', 'Drops', 'To', 'TCP port'], rules.concat(rates));
    }
  }
