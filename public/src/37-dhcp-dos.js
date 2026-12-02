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

  // ---- DHCP relay and server ----

  function paintDhcpPanel(s, body, p) {
    const d = serverPanelReady(s, body, p, 'dhcp', 'DHCP settings');
    if (!d) return;
    const relay = d.relay || {};
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    // The sub-headings carry counts and are drawn on a full paint only, so a
    // change in what they say repaints the panel.
    const srv = d.server || {};
    const shape = [relay.supported, (relay.servers || []).length, relay.nonIpVlans, relay.maxNonIpVlans, relay.enabled,
      srv.supported, (srv.hosts || []).length, (srv.pools || []).length, (srv.ranges || []).length].join();
    if (s._ktReconcile && p._dhcpShape !== shape) { s._ktStructural = true; return; }
    p._dhcpShape = shape;
    if (relay.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch says it cannot relay DHCP.')); }
    else paintRelay(s, body, p, relay, sub);
    if (srv.supported !== false) paintServer(s, body, p, srv, relay, sub);
  }

  function paintRelay(s, body, p, relay, sub) {
    sub('DHCP relay', 'Passes requests on to DHCP servers elsewhere.');

    mountSettings(body, s, p, 'dhcp:sw', [
      settingRow('r:on', 'DHCP relay', 'Passes DHCP requests from the VLANs below to your DHCP servers, so devices there get an address from a server on another network.',
        toggleCell(relay.enabled, (btn) => panelWrite('dhcp', btn, s, '/api/dhcp/relay', { enabled: !relay.enabled }, (relay.enabled ? 'Turn off' : 'Turn on') + ' DHCP relay'),
          { danger: true, label: 'DHCP relay', confirmText: 'Tap again: devices on relayed VLANs stop getting addresses' }))
    ]);

    // ---- servers ----
    const servers = relay.servers || [];
    sub('DHCP servers', servers.length ? nOf(servers.length, 'server', 'servers')
      : 'none yet: add the address of the server that should answer');
    mountInto(body, s, p, 'dhcp:servers', ['Server', ''], servers.map((ip) => ({
      key: 's:' + ip,
      cells: [{ v: ip, mono: true },
        { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('dhcp', e.currentTarget, s, '/api/dhcp/relay-server/remove', { ip }, 'Remove'), 'danger', null,
          { confirmText: 'Tap again to remove', explain: 'The switch stops passing requests to ' + ip + '.' })]), sig: 'rm' }]
    })));
    addRow(s, body, [['Server address', '192.0.2.67', 16]], 'Add server', (btn, [ip]) => {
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

  const DOS_MODE_OPTS = [
    { label: 'Off', value: 'off' },
    { label: 'Switch-wide rules only', value: 'switch-wide' },
    { label: 'Per-port rules only', value: 'per-port' },
    { label: 'All rules', value: 'all' }
  ];
  const SYN_MODE_OPTS = [{ label: 'Off', value: 'off' }, { label: 'Report only', value: 'report' }, { label: 'Block the port', value: 'block' }];
  const DENY_WORDS = { syn: 'TCP SYN', icmp: 'Ping (ICMP)', fragmented: 'Fragments' };

  function paintDosPanel(s, body, p) {
    const d = secReady(s, body, p);
    if (!d) return;
    const dos = d.dos || {};
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const set = (payload, label) => (btn) => panelWrite('security', btn, s, '/api/security/dos', payload, label);
    const off = dos.mode === 'off';
    // The "off" note is drawn on a full paint only, so a change of mode repaints.
    if (s._ktReconcile && p._dosOff !== off) { s._ktStructural = true; return; }
    p._dosOff = off;

    mountSettings(body, s, p, 'dos:sw', [
      settingRow('mode', 'DoS prevention', 'Which rules the switch applies. The settings below only take effect while this is not Off.',
        dos.mode == null ? { v: 'Not reported' } : { cellNode: selectSet(DOS_MODE_OPTS, dos.mode, (v, btn) => set({ mode: v }, 'Set')(btn), 'DoS prevention'), sig: 'm:' + dos.mode }),
      settingRow('synfin', 'Drop TCP packets with SYN and FIN set', 'No normal connection sends both; scanners do.',
        toggleCell(dos.synFin, set({ synFin: !dos.synFin }, (dos.synFin ? 'Turn off' : 'Turn on') + ' the SYN-FIN check'), { label: 'Drop SYN and FIN' })),
      settingRow('martian', 'Drop reserved source addresses', 'Packets from addresses no real device uses, such as 0.0.0.0/8 and 127.0.0.0/8.',
        // Read only: the switch refuses this one over SNMP (GeneralError, both ways).
        { v: dos.reservedMartian == null ? 'Not reported' : (dos.reservedMartian ? 'On' : 'Off') + ' (change on the command line)' }),
      settingRow('synmode', 'SYN flood protection', 'What the switch does when a port sends it more TCP SYN packets a second than the limit below.',
        dos.synMode == null ? { v: 'Not reported' } : { cellNode: selectSet(SYN_MODE_OPTS, dos.synMode, (v, btn) => set({ synMode: v }, 'Set')(btn), 'SYN flood protection'), sig: 'sm:' + dos.synMode }),
      settingRow('synthr', 'SYN packets a second', 'Above this, a port counts as under attack.',
        dos.synThreshold == null ? { v: 'Not reported' } : { cellNode: numberSet(dos.synThreshold, 1, 65535, (n, btn) => set({ synThreshold: n }, 'Set')(btn), 'SYN packets a second'), sig: 't:' + dos.synThreshold }),
      settingRow('synrec', 'Seconds before a blocked port opens again', 'Used when protection blocks the port.',
        dos.synRecovery == null ? { v: 'Not reported' } : { cellNode: numberSet(dos.synRecovery, 1, 65535, (n, btn) => set({ synRecovery: n }, 'Set')(btn), 'Recovery seconds', 's'), sig: 'r:' + dos.synRecovery })
    ]);
    if (!s._ktReconcile && off) body.appendChild(el('div', 'card-sub', 'DoS prevention is off, so none of these rules are applied now.'));

    // ---- known attacks ----
    const shape = [(dos.known || []).length > 0, (dos.denyRules || []).length + (dos.synRates || []).length > 0].join();
    if (s._ktReconcile && p._dosShape !== shape) { s._ktStructural = true; return; }
    p._dosShape = shape;
    if ((dos.known || []).length) {
      sub('Known attacks', 'Blocks the ports these attack tools use.');
      mountSettings(body, s, p, 'dos:known', dos.known.map((a) => settingRow('k:' + a.id, a.name, '',
        toggleCell(a.on, (btn) => panelWrite('security', btn, s, '/api/security/dos-attack', { attack: a.id, on: !a.on }, (a.on ? 'Turn off ' : 'Turn on ') + a.name), { label: a.name }))));
    }

    // ---- dropped source ranges ----
    const mars = dos.martians || [];
    sub('Dropped source ranges', 'Packets from these source addresses are dropped, as well as the reserved ones.');
    mountInto(body, s, p, 'dos:martians', ['Address', 'Mask', ''], mars.map((m) => ({
      key: 'm:' + m.ip + '/' + m.mask,
      cells: [{ v: m.ip, mono: true }, { v: m.mask, mono: true },
        { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('security', e.currentTarget, s, '/api/security/martian/remove', { ip: m.ip, mask: m.mask }, 'Remove'), 'danger', null,
          { confirmText: 'Tap again to remove' })]), sig: 'rm' }]
    })));
    addRow(s, body, [['Address', '203.0.113.0', 16], ['Mask', '255.255.255.0', 16]], 'Add range', (btn, [ip, mask]) => {
      if (!isIpv4(ip) || !isIpv4(mask)) { toast('Give the range as an address and a mask, like 203.0.113.0 and 255.255.255.0.', 'error'); return; }
      panelWrite('security', btn, s, '/api/security/martian/add', { ip, mask }, 'Add range');
    });

    // ---- per-port rules, as the switch has them ----
    const rules = (dos.denyRules || []).map((r) => ({ key: 'd:' + [r.ifIndex, r.type, r.ip, r.mask, r.port].join(':'),
      cells: [{ v: portNameOf(s, r.ifIndex) }, { v: DENY_WORDS[r.type] || r.type }, { v: r.ip === '0.0.0.0' ? 'Any' : r.ip + ' / ' + r.mask, mono: true }, { v: r.port ? String(r.port) : 'Any' }] }));
    const rates = (dos.synRates || []).map((r) => ({ key: 'r:' + [r.ifIndex, r.ip, r.mask].join(':'),
      cells: [{ v: portNameOf(s, r.ifIndex) }, { v: 'SYN limit ' + r.rate + ' a second' }, { v: r.ip === '0.0.0.0' ? 'Any' : r.ip + ' / ' + r.mask, mono: true }, { v: '' }] }));
    if (rules.length || rates.length) {
      sub('Per-port rules', 'Set on the switch for single ports. They apply while the mode includes per-port rules.');
      mountInto(body, s, p, 'dos:rules', ['Port', 'Drops', 'To', 'TCP port'], rules.concat(rates));
    }
  }

  // ---- DHCP server ----
  // The switch never relays and serves at once, so the server's switch is
  // locked while relay is on. Fixed addresses are made over SNMP; pools and
  // excluded ranges only show, as the switch refuses them over SNMP.
  function paintServer(s, body, p, srv, relay, sub) {
    sub('DHCP server', 'The switch can hand out addresses itself instead of relaying.');
    const locked = !!relay.enabled && !srv.enabled;
    mountSettings(body, s, p, 'dhcp:srv', [
      settingRow('s:on', 'DHCP server', locked ? 'Locked while DHCP relay is on: the switch cannot do both. Turn relay off first.'
        : 'Answers DHCP requests from the switch’s own address pools.' + (srv.active != null ? ' ' + nOf(srv.active, 'address', 'addresses') + ' handed out now.' : ''),
        toggleCell(srv.enabled, (btn) => panelWrite('dhcp', btn, s, '/api/dhcp/server', { enabled: !srv.enabled }, (srv.enabled ? 'Turn off' : 'Turn on') + ' the DHCP server'),
          { danger: true, label: 'DHCP server', disabled: locked, confirmText: 'Tap again: devices stop getting addresses from the switch' }))
    ]);

    const hosts = srv.hosts || [];
    sub('Fixed addresses', hosts.length ? nOf(hosts.length, 'device', 'devices') : 'none: give a device the same address every time');
    mountInto(body, s, p, 'dhcp:hosts', ['Name', 'Address', 'Mask', 'MAC address', 'State', ''], hosts.map((h) => ({
      key: 'h:' + h.ip,
      cells: [{ v: h.name }, { v: h.ip, mono: true }, { v: h.mask || '', mono: true }, { v: h.mac || '', mono: true }, { v: h.state },
        { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('dhcp', e.currentTarget, s, '/api/dhcp/host/remove', { ip: h.ip }, 'Remove'), 'danger', null,
          { confirmText: 'Tap again to remove' })]), sig: 'rm' }]
    })));
    addRow(s, body, [['Name', 'printer-1', 14], ['Address', '192.0.2.60', 14], ['Mask', '255.255.255.0', 14], ['MAC address', '02:00:5e:10:00:01', 18]], 'Add fixed address', (btn, [name, ip, mask, mac]) => {
      mask = mask || '255.255.255.0';
      if (!name || !isIpv4(ip) || !isIpv4(mask) || !mac) { toast('Give a name, an address and a MAC address (the mask is 255.255.255.0 unless you give one).', 'error'); return; }
      panelWrite('dhcp', btn, s, '/api/dhcp/host/add', { name, ip, mask, mac }, 'Add fixed address');
    });

    const pools = srv.pools || [], ranges = srv.ranges || [];
    sub('Address pools', 'Made on the command line (ip dhcp pool network); the switch does not take them over SNMP.');
    if (pools.length) {
      mountInto(body, s, p, 'dhcp:pools', ['Pool', 'Default router', 'DNS servers', 'Domain'], pools.map((x) => ({
        key: 'p:' + x.name, cells: [{ v: x.name }, { v: x.routers || '', mono: true }, { v: x.dns || '', mono: true }, { v: x.domain || '' }]
      })));
    }
    if (ranges.length) {
      mountInto(body, s, p, 'dhcp:ranges', ['Range', 'From', 'To', 'Free'], ranges.map((x) => ({
        key: 'r:' + x.name, cells: [{ v: x.name }, { v: x.from || '', mono: true }, { v: x.to || '', mono: true }, { v: x.free == null ? '' : String(x.free) }]
      })));
    }
    if (!pools.length && !ranges.length && !s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No pools yet.'));
  }
