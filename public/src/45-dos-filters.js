  // =================================================================
  // 45-dos-filters.js: the switch's per-port DoS filter pages, Security >
  // Denial of Service Prevention > SYN Filtering, SYN Rate Protection,
  // ICMP Filtering and IP Fragments Filtering. Each is a table of filters
  // with Add and Delete, drawn from the `security` reader (dos.denyRules and
  // dos.synRates) and written with /api/security/dos-filter/add and
  // /remove (go/internal/reads/dos_filters_write.go).
  // =================================================================

  // Each page, by its card key: the switch's names for the page and its
  // table, the filter kind the server takes, and what the filter does.
  const DOS_FILTERS = {
    dossyn: { kind: 'syn', add: 'Add SYN filter', page: 'SYN Filtering', table: 'SYN Filtering Table', what: 'Drops TCP connection requests (SYN) arriving on the interface for these addresses and TCP ports.' },
    dosrate: { kind: 'rate', add: 'Add SYN rate limit', page: 'SYN Rate Protection', table: 'SYN Rate Protection Table', what: 'Limits how many TCP connection requests (SYN) a second the interface passes on to these addresses.' },
    dosicmp: { kind: 'icmp', add: 'Add ICMP filter', page: 'ICMP Filtering', table: 'ICMP Filtering Table', what: 'Drops ping requests (ICMP echo) arriving on the interface for these addresses.' },
    dosfrag: { kind: 'fragmented', add: 'Add IP fragments filter', page: 'IP Fragments Filtering', table: 'IP Fragments Filtering Table', what: 'Drops fragmented IPv4 packets arriving on the interface for these addresses.' }
  };
  // Each page draws from the security reader (a write there repaints them all).
  for (const k of Object.keys(DOS_FILTERS)) { SHARES_READER[k] = ['security']; KEYED_PANELS.add(k); }

  // The switch's Known ports, in its order.
  const DOS_KNOWN_PORTS = [['HTTP', 80], ['FTP-Control', 21], ['FTP-Data', 20], ['SSH', 22], ['Telnet', 23], ['SMTP', 25]];

  // The filters of one kind, from the reader.
  function dosFiltersOf(dos, kind) {
    if (kind === 'rate') return (dos.synRates || []).map((r) => Object.assign({ kind }, r));
    return (dos.denyRules || []).filter((r) => r.type === kind).map((r) => Object.assign({ kind }, r));
  }

  // The interfaces a filter can go on: front ports, then LAGs.
  function dosInterfaces(s) {
    return ((s.health && s.health.interfaces) || []).map((r) => Number(r.index)).filter((i) => i > 0 && i < 2000)
      .sort((a, b) => a - b).map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  const dosAddrWords = (r) => (r.ip === '0.0.0.0' && r.mask === '0.0.0.0' ? 'All addresses' : r.ip);
  const dosMaskWords = (r) => (r.ip === '0.0.0.0' && r.mask === '0.0.0.0' ? '' : r.mask);
  const dosPortWords = (n) => {
    if (!n) return 'All ports';
    const k = DOS_KNOWN_PORTS.find((x) => x[1] === n);
    return k ? n + ' (' + k[0] + ')' : String(n);
  };

  // A mask from "255.255.255.0" or a prefix length ("24" or "/24").
  function dosMaskOf(text) {
    const t = String(text || '').trim().replace(/^\//, '');
    if (/^\d{1,2}$/.test(t) && Number(t) <= 32) {
      const n = Number(t);
      const bits = n === 0 ? 0 : (0xffffffff << (32 - n)) >>> 0;
      return [24, 16, 8, 0].map((sh) => (bits >>> sh) & 255).join('.');
    }
    return t;
  }

  function paintDosFilterPanel(s, body, p, key) {
    const def = DOS_FILTERS[key];
    const d = secReady(s, body, p);
    if (!d) return;
    const dos = d.dos || {};
    const rows = dosFiltersOf(dos, def.kind);
    // Hidden until on (A5): the switch applies per-port filters only while
    // DoS prevention includes interface-level rules.
    const on = dos.mode === 'all' || dos.mode === 'per-port';
    const kept = on ? [] : [rows.length && nOf(rows.length, 'filter')];
    if (gateMoved(s, p, key, [on, kept, rows.length > 0])) return;
    if (!on) {
      if (!s._ktReconcile) {
        setHeadActions(p, []);
        body.appendChild(offNote('Set DoS Prevention to System-Level and Interface-Level Prevention on the Denial of Service Prevention page to add ' + def.page + ' filters', kept));
      }
      return;
    }
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, def.add,
        [{ label: def.page, fill: (pane, close) => buildDosFilterForm(s, key, pane, close) }], []), 'Add a filter to the ' + def.table));
      body.appendChild(el('div', 'card-sub', def.what));
    }
    const cols = def.kind === 'syn' ? ['Interface', 'IP Address', 'Mask', 'TCP Port', '']
      : def.kind === 'rate' ? ['Interface', 'IP Address', 'Mask', 'SYN Rate Limit (PPS)', ''] : ['Interface', 'IPv4 Address', 'Mask', ''];
    if (!rows.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No filters. Add one to ' + def.what.charAt(0).toLowerCase() + def.what.slice(1, -1) + '.'));
      return;
    }
    mountInto(body, s, p, key + ':rows', cols, rows.map((r) => {
      const id = { ifIndex: r.ifIndex, kind: def.kind, ip: r.ip, mask: r.mask };
      if (def.kind === 'syn') id.port = r.port;
      const cells = [{ v: portNameOf(s, r.ifIndex) }, { v: dosAddrWords(r), mono: r.ip !== '0.0.0.0' }, { v: dosMaskWords(r), mono: true }];
      if (def.kind === 'syn') cells.push({ v: dosPortWords(r.port) });
      if (def.kind === 'rate') cells.push({ v: String(r.rate) });
      cells.push({ cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('security', e.currentTarget, s, '/api/security/dos-filter/remove', id, 'Delete'), 'danger',
        'Delete this filter', { confirmText: 'Tap again to delete' })]), sig: 'rm' });
      return { key: [r.ifIndex, r.ip, r.mask, r.port || 0].join(':'), cells };
    }));
  }

  // The Add form, as the switch's Add dialog: Interface, the address (User
  // Defined or All addresses), the mask (a mask or a prefix length) and, for
  // SYN Filtering the TCP port, for SYN Rate Protection the limit.
  function buildDosFilterForm(s, key, pane, close) {
    const def = DOS_FILTERS[key];
    const sec = formSection(def.page);
    pane.appendChild(sec.sec);
    const ifs = dosInterfaces(s);
    const iface = selectInput(ifs, ifs.length ? ifs[0].value : '');
    const addrMode = selectInput([{ label: 'User Defined', value: 'user' }, { label: 'All addresses', value: 'all' }], 'user');
    const ip = textInput('', '192.0.2.10'); ip.setAttribute('aria-label', 'IP address'); ip.size = 16;
    const mask = textInput('', '255.255.255.255 or 32'); mask.setAttribute('aria-label', 'Network mask or prefix length'); mask.size = 18;
    sec.body.appendChild(field('Interface', iface));
    sec.body.appendChild(field('IP Address', addrMode));
    const ipField = sec.body.appendChild(field('Address', ip));
    const maskField = sec.body.appendChild(field('Network Mask', mask));
    sec.body.appendChild(el('div', 'card-sub', 'A mask such as 255.255.255.0, or a prefix length from 0 to 32.'));
    addrMode.addEventListener('change', () => { ipField.hidden = maskField.hidden = addrMode.value === 'all'; });
    let portMode, port, portField, rate;
    if (def.kind === 'syn') {
      portMode = selectInput(DOS_KNOWN_PORTS.map(([n, v]) => ({ label: n + ' (' + v + ')', value: String(v) }))
        .concat([{ label: 'User Defined', value: 'user' }, { label: 'All ports', value: 'all' }]), '80');
      port = numberBox('', 1, 65535, 'TCP port');
      sec.body.appendChild(field('TCP Port', portMode));
      portField = sec.body.appendChild(field('Port (1 - 65535)', port));
      portField.hidden = true;
      portMode.addEventListener('change', () => { portField.hidden = portMode.value !== 'user'; });
    }
    if (def.kind === 'rate') {
      rate = numberBox('', 199, 1000, 'SYN rate limit');
      sec.body.appendChild(field('SYN Rate Limit (PPS, 199 - 1000)', rate));
    }
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      const body = { ifIndex: Number(iface.value), kind: def.kind };
      if (addrMode.value === 'all') { body.ip = 'any'; } else {
        const a = ip.value.trim();
        const m = dosMaskOf(mask.value) || '255.255.255.255';
        if (!isIpv4(a) || !isIpv4(m)) { toast('Enter an IPv4 address like 192.0.2.10, and a mask like 255.255.255.0 or a prefix length like 24.', 'error'); return; }
        body.ip = a; body.mask = m;
      }
      if (def.kind === 'syn') {
        if (portMode.value === 'all') body.port = 0;
        else if (portMode.value === 'user') {
          const n = Number(port.value);
          if (!Number.isInteger(n) || n < 1 || n > 65535) { toast('The TCP port is 1 to 65535.', 'error'); return; }
          body.port = n;
        } else body.port = Number(portMode.value);
      }
      if (def.kind === 'rate') {
        const n = Number(rate.value);
        if (!Number.isInteger(n) || n < 199 || n > 1000) { toast('The SYN rate limit is 199 to 1000 packets a second.', 'error'); return; }
        body.rate = n;
      }
      panelWrite('security', e.currentTarget, s, '/api/security/dos-filter/add', body, 'Apply', () => { if (close) close(); });
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }
