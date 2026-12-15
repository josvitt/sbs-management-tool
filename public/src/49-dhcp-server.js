  // =================================================================
  // 49-dhcp-server.js: the switch's IPv4 Configuration pages for its own
  // DHCP server (DHCP Server: Properties, Network Pools, Excluded
  // Addresses, Static Hosts, DHCP Options, Address Binding), DHCP
  // Snooping/Relay's Option 82 Settings and UDP Relay/IP Helper. Eight
  // cards drawn from one server-side reader (SERVER_PANELS `dhcpserver`,
  // reads/dhcpserver.go).
  // =================================================================

  // s._dhcpServer = { data, ... }
  // data = { server: { enabled, supported, maxClients },
  //   pools: [{ name, start, end, mask, lease (seconds, null infinite), leased, options }],
  //   excluded: [{ key, start, end }],
  //   hosts: [{ ip, name, mask, idType: 'mac' | 'client-id', id, clientName, options }],
  //   options: [{ pool, code, type, value, description }],
  //   bindings: [{ ip, idType, id, type: 'static' | 'automatic' | 'dynamic', state, lease, age }],
  //   relays: [{ source, port, destination }],
  //   option82: { insertion, tokenFormat: 'hex' | 'ascii', circuitId, remoteId, circuitIdLength, remoteIdLength } }
  // options = { routers, autoRouter, timeServers, dns, domain, netbios, nodeType, nextServer, nextServerName, bootfile }

  const DHCPS = 'dhcpserver';
  const NODE_TYPES = [['hybrid', 'Hybrid'], ['mixed', 'Mixed'], ['peer-to-peer', 'Peer-to-Peer'], ['broadcast', 'Broadcast']];
  const OPTION_TYPES = [['boolean', 'Boolean'], ['integer', 'Integer'], ['ascii', 'ASCII'], ['ip', 'IP Address'], ['ip-list', 'IP Address List'], ['hex', 'Hexadecimal']];
  const O82_TOKENS = ['$int-abrvname$', '$int-desc-16$', '$int-desc-32$', '$int-desc-64$', '$int-ifindex$', '$int-mac$', '$int-name$', '$int-portid$',
    '$switch-hostname-16$', '$switch-hostname-32$', '$switch-hostname-58$', '$switch-mac$', '$switch-moduleid$', '$vlan-id$', '$vlan-name-16$', '$vlan-name-32$'];
  const O82_DEFAULT_CIRCUIT = '$vlan-id$$switch-moduleid$$int-portid$';
  const O82_DEFAULT_REMOTE = '$switch-mac$';

  const ipv4Ok = (a) => /^\d{1,3}(\.\d{1,3}){3}$/.test(a) && a.split('.').every((x) => Number(x) <= 255);
  const ipToNum = (a) => a.split('.').reduce((n, x) => n * 256 + Number(x), 0);
  const numToIp = (n) => [24, 16, 8, 0].map((b) => Math.floor(n / Math.pow(2, b)) % 256).join('.');
  const maskOfPrefix = (n) => numToIp(n === 0 ? 0 : (Math.pow(2, 32) - Math.pow(2, 32 - n)));
  const prefixOfMask = (m) => { if (!ipv4Ok(m)) return null; const b = ipToNum(m).toString(2).padStart(32, '0'); return /^1*0*$/.test(b) ? b.indexOf('0') < 0 ? 32 : b.indexOf('0') : null; };
  // A pool's network: its first address with the mask applied.
  const networkOf = (ip, mask) => (ipv4Ok(ip) && ipv4Ok(mask) ? ip.split('.').map((x, i) => Number(x) & Number(mask.split('.')[i])).join('.') : '');

  // A lease in the switch's words: "Infinite", or days, hours and minutes.
  function leaseWords(sec) {
    if (sec == null) return 'Infinite';
    const d = Math.floor(sec / 86400), h = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60);
    return [d && nOf(d, 'day'), h && nOf(h, 'hour'), m && nOf(m, 'minute')].filter(Boolean).join(', ') || '0 minutes';
  }
  // A MAC address (12 hex digits) with colons; a client identifier stays as it is.
  const idWords = (h) => (h.idType === 'mac' && /^[0-9a-f]{12}$/.test(h.id) ? h.id.match(/../g).join(':') : h.id);
  const dsData = (s) => (s._dhcpServer && s._dhcpServer.data) || {};

  // ---- Properties ----

  function paintDhcpSrvPropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the DHCP server settings');
    if (!d) return;
    const sv = d.server || {};
    if (sv.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch says it cannot be a DHCP server.')); return; }
    mountSettings(body, s, p, 'dhcpsrv:props', [
      settingRow('on', 'DHCP Server Status', 'Hands out addresses from the network pools to devices on the switch’s IP interfaces whose subnet a pool covers. Default: off.',
        toggleCell(sv.enabled, (btn) => panelWrite(DHCPS, btn, s, '/api/dhcp-server/enable', { enabled: !sv.enabled }, (sv.enabled ? 'Turn off' : 'Turn on') + ' the DHCP server'),
          { danger: true, label: 'DHCP Server Status', confirmText: 'Tap again to turn off', explain: 'Devices stop getting addresses from this switch when their lease runs out.' }))
    ]);
  }

  // ---- the options a network pool or static host hands out ----

  // The option fields every pool and host form shares, in the switch's
  // order. Returns read(), the fields for the request.
  function dhcpOptionFields(sec, o) {
    o = o || {};
    const routers = o.routers || [];
    const router = textInput(routers[0] || '', '192.0.2.1'); router.maxLength = 15; router.size = 16;
    router.setAttribute('aria-label', 'Default router IP address');
    const routerPick = radioPick([{ value: 'auto', label: 'Auto' }, { value: 'disable', label: 'Disable' }, { value: 'user', label: 'User Defined', extra: router }],
      routers.length ? 'user' : (o.autoRouter === false ? 'disable' : 'auto'), 'Default Router IP Address (Option 3)');
    sec.body.appendChild(field('Default Router IP Address (Option 3)', routerPick.node));
    // None or Other, then the address (the switch's DNS servers are Other too).
    const noneOr = (title, list, sample) => {
      const box = textInput((list || [])[0] || '', sample); box.maxLength = 15; box.size = 16; box.setAttribute('aria-label', title + ', address');
      const sel = selectInput([{ label: 'None', value: 'none' }, { label: 'Other', value: 'other' }], (list || []).length ? 'other' : 'none');
      sel.setAttribute('aria-label', title);
      const sync = () => { box.disabled = sel.value !== 'other'; };
      sel.addEventListener('change', sync); sync();
      const wrap = el('span', 'set-ctl'); wrap.appendChild(sel); wrap.appendChild(box);
      sec.body.appendChild(field(title, wrap));
      return () => (sel.value === 'other' ? box.value.trim() : '');
    };
    const dns = noneOr('Domain Name Server IP Address (Option 6)', o.dns, '192.0.2.53');
    const domain = textInput(o.domain || '', 'example.com'); domain.maxLength = 32; domain.size = 32;
    sec.body.appendChild(field('Domain Name (Option 15) (up to 32 characters)', domain));
    const wins = textInput((o.netbios || [])[0] || ''); wins.maxLength = 15; wins.size = 16;
    sec.body.appendChild(field('NetBIOS WINS Server IP Address (Option 44)', wins));
    const node = radioPick(NODE_TYPES.map(([value, label]) => ({ value, label })), o.nodeType || 'hybrid', 'NetBIOS Node Type (Option 46)');
    sec.body.appendChild(field('NetBIOS Node Type (Option 46)', node.node));
    const sntp = noneOr('SNTP Server IP Address (Option 4)', o.timeServers, '192.0.2.123');
    const next = textInput(o.nextServer || ''); next.maxLength = 15; next.size = 16;
    sec.body.appendChild(field('File Server IP Address (siaddr)', next));
    const nextName = textInput(o.nextServerName || ''); nextName.maxLength = 64; nextName.size = 40;
    sec.body.appendChild(field('File Server Host Name (sname/Option 66) (up to 64 characters)', nextName));
    const boot = textInput(o.bootfile || ''); boot.maxLength = 128; boot.size = 40;
    sec.body.appendChild(field('Configuration File Name (file/Option 67) (up to 128 characters)', boot));
    return () => ({ router: routerPick.value(), routerIp: router.value.trim(), dns: dns(), domain: domain.value.trim(), netbios: wins.value.trim(),
      nodeType: node.value(), timeServer: sntp(), nextServer: next.value.trim(), nextServerName: nextName.value.trim(), bootfile: boot.value.trim() });
  }

  // Mask: a network mask or a prefix length, as the switch offers them.
  function maskField(sec, mask) {
    const m = textInput(mask || '', '255.255.255.0'); m.maxLength = 15; m.size = 16; m.setAttribute('aria-label', 'Network mask');
    const pre = textInput(mask ? String(prefixOfMask(mask) || '') : '', '24'); pre.maxLength = 2; pre.size = 3; pre.setAttribute('aria-label', 'Prefix length, 8 to 30');
    const pick = radioPick([{ value: 'mask', label: 'Network Mask', extra: m }, { value: 'prefix', label: 'Prefix Length (Range: 8 - 30)', extra: pre }], 'mask', 'Mask');
    sec.body.appendChild(field('Mask', pick.node));
    return () => (pick.value() === 'prefix' ? (/^\d{1,2}$/.test(pre.value.trim()) && Number(pre.value) >= 8 && Number(pre.value) <= 30 ? maskOfPrefix(Number(pre.value)) : '') : m.value.trim());
  }

  // ---- Network Pools ----

  function poolTab(s, pool) {
    return { label: 'Network Pool', fill: (pane) => {
      const sec = formSection(pool ? 'Network pool ' + pool.name : 'New network pool');
      const name = textInput(pool ? pool.name : '', 'office'); name.maxLength = 32; name.size = 32;
      if (pool) name.disabled = true;
      sec.body.appendChild(field('Pool Name (up to 32 characters)', name));
      const subnet = textInput(pool ? networkOf(pool.start, pool.mask) : '', '192.0.2.0'); subnet.maxLength = 15; subnet.size = 16;
      sec.body.appendChild(field('Subnet IP Address', subnet));
      const mask = maskField(sec, pool && pool.mask);
      const start = textInput(pool ? pool.start : '', '192.0.2.10'); start.maxLength = 15; start.size = 16;
      sec.body.appendChild(field('Address Pool Start', start));
      const end = textInput(pool ? pool.end : '', '192.0.2.200'); end.maxLength = 15; end.size = 16;
      sec.body.appendChild(field('Address Pool End', end));
      const lease = pool ? pool.lease : 86400;
      const days = textInput(lease == null ? '1' : String(Math.floor(lease / 86400))); days.maxLength = 5; days.size = 5; days.setAttribute('aria-label', 'Days');
      const hours = selectInput(Array.from({ length: 24 }, (_, i) => ({ label: String(i).padStart(2, '0'), value: String(i) })), lease == null ? '0' : String(Math.floor(lease % 86400 / 3600)));
      hours.setAttribute('aria-label', 'Hours');
      const mins = selectInput(Array.from({ length: 60 }, (_, i) => ({ label: String(i).padStart(2, '0'), value: String(i) })), lease == null ? '0' : String(Math.floor(lease % 3600 / 60)));
      mins.setAttribute('aria-label', 'Minutes');
      const leasePick = radioPick([{ value: 'infinite', label: 'Infinite' },
        { value: 'time', label: 'Days, hours and minutes (Default: 1 day)', extra: [days, hours, mins] }], lease == null ? 'infinite' : 'time', 'Lease Duration');
      sec.body.appendChild(field('Lease Duration', leasePick.node));
      const opts = dhcpOptionFields(sec, pool && pool.options);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(pool ? 'Change network pool' : 'Add network pool');
      apply.addEventListener('click', (e) => {
        const m = mask();
        if (!m) { toast('Give the mask as an address like 255.255.255.0, or a prefix length from 8 to 30.', 'error'); return; }
        const l = leasePick.value() === 'infinite' ? null : Number(days.value || 0) * 86400 + Number(hours.value) * 3600 + Number(mins.value) * 60;
        if (l !== null && (!/^\d+$/.test(days.value.trim() || '0') || l <= 0)) { toast('Give the lease as whole days, hours and minutes, more than 0.', 'error'); return; }
        panelWrite(DHCPS, e.currentTarget, s, pool ? '/api/dhcp-server/pool/change' : '/api/dhcp-server/pool',
          Object.assign({ name: pool ? pool.name : name.value.trim(), subnet: subnet.value.trim(), mask: m, start: start.value.trim(), end: end.value.trim(), lease: l }, opts()),
          pool ? 'Change network pool ' + pool.name : 'Add a network pool', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The switch hands out addresses from a pool only on an IP interface whose subnet the pool covers, and only while the DHCP server is on (' + PAGES.dhcpsprops.title + ').'));
    } };
  }

  function paintDhcpPoolsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the network pools');
    if (!d) return;
    const list = d.pools || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Network Pool Table', '', s.target ? [headBtn('+ Add network pool', () => openTabbedPopout(s, 'Add network pool', [poolTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'dhcppools:list', ['Pool Name', 'Network', 'Mask', 'Address Pool Start', 'Address Pool End', 'Lease Duration', 'Number of Leased Addresses', ''], list.map((r) => ({
      key: 'pool:' + r.name,
      cells: [{ v: r.name }, { v: networkOf(r.start, r.mask), mono: true }, { v: r.mask, mono: true }, { v: r.start, mono: true }, { v: r.end, mono: true },
        { v: leaseWords(r.lease) }, { v: r.leased == null ? '' : String(r.leased) },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Network pool ' + r.name, [poolTab(s, r)], []), null, 'Change this pool'),
          actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/pool/delete', { name: r.name }, 'Delete network pool ' + r.name), 'danger', 'Delete this pool',
            { confirmText: 'Tap again to delete', explain: 'Devices with an address from it keep it until the lease runs out, then get none from this switch.' })]), sig: 'pool:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._poolNone = el('div', 'card-sub', 'No network pool yet. Add one for each subnet the switch should hand out addresses on.'); body.appendChild(p._poolNone); }
    if (p._poolNone) p._poolNone.hidden = list.length > 0;
  }

  // ---- Excluded Addresses ----

  function excludedTab(s) {
    return { label: 'Excluded Addresses', fill: (pane) => {
      const sec = formSection('New excluded range');
      const start = textInput('', '192.0.2.1'); start.maxLength = 15; start.size = 16;
      sec.body.appendChild(field('Start IP Address', start));
      const end = textInput('', '192.0.2.9'); end.maxLength = 15; end.size = 16;
      sec.body.appendChild(field('End IP Address', end));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add excluded range');
      apply.addEventListener('click', (e) => {
        const a = start.value.trim(), b = end.value.trim() || a;
        if (!ipv4Ok(a) || !ipv4Ok(b)) { toast('Give each address as an IPv4 address like 192.0.2.1.', 'error'); return; }
        panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/excluded', { start: a, end: b }, 'Add an excluded range', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The DHCP server never hands out these addresses: keep the ones routers, servers and printers have.'));
    } };
  }

  function paintDhcpExcludedPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the excluded addresses');
    if (!d) return;
    const list = d.excluded || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Excluded Addresses Table', '', s.target ? [headBtn('+ Add excluded range', () => openTabbedPopout(s, 'Add excluded range', [excludedTab(s)], []))] : []).node);
    }
    mountInto(body, s, p, 'dhcpexcl:list', ['Start IP Address', 'End IP Address', ''], list.map((r) => ({
      key: 'ex:' + r.start + '-' + r.end,
      cells: [{ v: r.start, mono: true }, { v: r.end, mono: true },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/excluded/delete', { start: r.start, end: r.end },
          'Delete excluded range ' + r.start), 'danger', 'Delete this range')]), sig: 'ex:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._exNone = el('div', 'card-sub', 'No excluded addresses. Every address in a pool’s range can be handed out.'); body.appendChild(p._exNone); }
    if (p._exNone) p._exNone.hidden = list.length > 0;
  }

  // ---- Static Hosts ----

  function hostTab(s, host) {
    return { label: 'Static Host', fill: (pane) => {
      const sec = formSection(host ? 'Static host ' + host.name : 'New static host');
      const ip = textInput(host ? host.ip : '', '192.0.2.20'); ip.maxLength = 15; ip.size = 16;
      sec.body.appendChild(field('IP Address', ip));
      const name = textInput(host ? host.name : '', 'printer'); name.maxLength = 32; name.size = 32;
      if (host) name.disabled = true;
      sec.body.appendChild(field('Host Name (up to 32 characters)', name));
      const mask = maskField(sec, host && host.mask);
      const cid = textInput(host && host.idType !== 'mac' ? host.id : '', '01aabbccddeeff'); cid.maxLength = 65; cid.size = 32;
      cid.setAttribute('aria-label', 'Client identifier, 2 to 32 pairs of hexadecimal characters');
      const mac = textInput(host && host.idType === 'mac' ? idWords(host) : '', '00:11:22:33:44:55'); mac.maxLength = 17; mac.size = 18;
      mac.setAttribute('aria-label', 'MAC address');
      const idPick = radioPick([{ value: 'client-id', label: 'Client Identifier (2-32 pairs of hexadecimal characters)', extra: cid },
        { value: 'mac', label: 'MAC Address', extra: mac }], host ? host.idType : 'mac', 'Identifier Type');
      sec.body.appendChild(field('Identifier Type', idPick.node));
      const client = textInput(host ? host.clientName : ''); client.maxLength = 32; client.size = 32;
      sec.body.appendChild(field('Client Name (up to 32 characters)', client));
      const opts = dhcpOptionFields(sec, host && host.options);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(host ? 'Change static host' : 'Add static host');
      apply.addEventListener('click', (e) => {
        const m = mask();
        if (!m) { toast('Give the mask as an address like 255.255.255.0, or a prefix length from 8 to 30.', 'error'); return; }
        const isMac = idPick.value() === 'mac';
        panelWrite(DHCPS, e.currentTarget, s, host ? '/api/dhcp-server/host/change' : '/api/dhcp-server/host',
          Object.assign({ name: host ? host.name : name.value.trim(), ip: ip.value.trim(), mask: m, idType: isMac ? 'mac' : 'client-id',
            id: (isMac ? mac : cid).value.trim(), clientName: client.value.trim() }, opts()),
          host ? 'Change static host ' + host.name : 'Add a static host', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The device with this MAC address or client identifier always gets this address.'));
    } };
  }

  function paintDhcpHostsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the static hosts');
    if (!d) return;
    const list = d.hosts || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Static Host Table', '', s.target ? [headBtn('+ Add static host', () => openTabbedPopout(s, 'Add static host', [hostTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'dhcphosts:list', ['IP Address', 'Host Name', 'Network Mask', 'Identifier Type', 'MAC Address/Client Identifier', 'Client Name', ''], list.map((r) => ({
      key: 'host:' + r.name,
      cells: [{ v: r.ip, mono: true }, { v: r.name }, { v: r.mask, mono: true }, { v: r.idType === 'mac' ? 'MAC Address' : 'Client Identifier' }, { v: idWords(r), mono: true }, { v: r.clientName },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Static host ' + r.name, [hostTab(s, r)], []), null, 'Change this host'),
          actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/host/delete', { name: r.name, ip: r.ip }, 'Delete static host ' + r.name), 'danger', 'Delete this host')]),
        sig: 'host:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._hostNone = el('div', 'card-sub', 'No static host yet. Add one to give a device the same address every time.'); body.appendChild(p._hostNone); }
    if (p._hostNone) p._hostNone.hidden = list.length > 0;
  }

  // ---- DHCP Options ----

  // codeTypes: the one type the switch takes for some codes (150: ip-list).
  function optionTab(s, pools, codeTypes) {
    return { label: 'DHCP Option', fill: (pane) => {
      const sec = formSection('New DHCP option');
      const pool = selectInput(pools.map((n) => ({ label: n, value: n })), (s._dhcpOptPool && pools.includes(s._dhcpOptPool)) ? s._dhcpOptPool : pools[0]);
      sec.body.appendChild(field('DHCP Server Pool Name', pool));
      const code = textInput('', '66'); code.maxLength = 3; code.size = 4;
      sec.body.appendChild(field('Code (Range: 0 - 255)', code));
      const type = selectInput(OPTION_TYPES.map(([value, label]) => ({ value, label })), 'ip');
      sec.body.appendChild(field('Type', type));
      // A code the switch ties to one type picks it, and no other can be chosen.
      const fit = () => {
        const want = (codeTypes || {})[String(Number(code.value))];
        for (const o of type.options) o.disabled = !!want && o.value !== want;
        if (want) type.value = want;
      };
      code.addEventListener('input', fit);
      const value = textInput('', '192.0.2.10, 192.0.2.11'); value.maxLength = 160; value.size = 40;
      sec.body.appendChild(field('Value', value));
      const desc = textInput(''); desc.maxLength = 160; desc.size = 40;
      sec.body.appendChild(field('Description', desc));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add DHCP option');
      apply.addEventListener('click', (e) => {
        if (!/^\d{1,3}$/.test(code.value.trim()) || Number(code.value) > 255) { toast('Give the code as a number from 0 to 255.', 'error'); return; }
        panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/option', { pool: pool.value, code: Number(code.value), type: type.value, value: value.value.trim(), description: desc.value.trim() },
          'Add a DHCP option', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A pool’s options go to every device that gets an address from it. A list of addresses takes commas between them.'));
    } };
  }

  function paintDhcpOptionsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the DHCP options');
    if (!d) return;
    const pools = (d.pools || []).map((x) => x.name).concat((d.hosts || []).map((x) => x.name));
    const shown = s._dhcpOptPool && pools.includes(s._dhcpOptPool) ? s._dhcpOptPool : '';
    const list = (d.options || []).filter((o) => !shown || o.pool === shown);
    if (gateMoved(s, p, 'dhcpopt', [pools, shown])) return;
    if (!s._ktReconcile) {
      body.appendChild(subHead('DHCP Server Option Table', '', s.target && pools.length ? [headBtn('+ Add DHCP option', () => openTabbedPopout(s, 'Add DHCP option', [optionTab(s, pools, d.codeTypes)], []))] : []).node);
      if (pools.length) {
        const sel = selectInput([{ label: 'All pools', value: '' }].concat(pools.map((n) => ({ label: n, value: n }))), shown);
        sel.setAttribute('aria-label', 'DHCP Server Pool Name equals to');
        sel.addEventListener('change', () => { s._dhcpOptPool = sel.value; repaintPanel(s, p.key); });
        body.appendChild(field('Filter: DHCP Server Pool Name equals to', sel));
      }
    }
    mountInto(body, s, p, 'dhcpopt:list', ['Pool', 'Code', 'Type', 'Value', 'Description', ''], list.map((r) => ({
      key: 'opt:' + r.pool + ':' + r.code,
      cells: [{ v: r.pool }, { v: String(r.code) }, { v: (OPTION_TYPES.find((x) => x[0] === r.type) || [r.type, r.type || ''])[1] }, { v: r.value, mono: true }, { v: r.description },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/option/delete', { pool: r.pool, code: r.code },
          'Delete option ' + r.code + ' of ' + r.pool), 'danger', 'Delete this option')]), sig: 'opt:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) {
      p._optNone = el('div', 'card-sub', pools.length ? 'No DHCP option of its own yet: a pool hands out the ones set on ' + PAGES.dhcpspools.title + ' and ' + PAGES.dhcpshosts.title + '.'
        : 'No pools exist. Add a network pool or a static host first; its options are set here.');
      body.appendChild(p._optNone);
    }
    if (p._optNone) p._optNone.hidden = list.length > 0;
  }

  // ---- Address Binding ----

  const BIND_TYPES = { static: 'Static', automatic: 'Automatic', dynamic: 'Dynamic' };
  const BIND_STATES = { 'pre-allocated': 'Pre-allocated', valid: 'Allocated', expired: 'Expired', declined: 'Declined' };

  function paintDhcpBindingPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the address bindings');
    if (!d) return;
    const list = d.bindings || [];
    if (!s._ktReconcile) body.appendChild(subHead('Address Binding Table', list.length ? nOf(list.length, 'address', 'addresses') : '').node);
    mountInto(body, s, p, 'dhcpbind:list', ['IP Address', 'Address Type', 'MAC Address/Client Identifier', 'Lease Expiration', 'Type', 'State', ''], list.map((r) => ({
      key: 'bind:' + r.ip,
      cells: [{ v: r.ip, mono: true }, { v: r.idType === 'mac' ? 'MAC Address' : 'Client Identifier' }, { v: idWords(r), mono: true },
        { v: r.lease == null ? 'Infinite' : (r.age == null ? leaseWords(r.lease) : leaseWords(Math.max(0, r.lease - r.age)) + ' left') },
        { v: BIND_TYPES[r.type] || r.type || '' }, { pill: r.state === 'valid' ? 'ok' : (r.state === 'declined' ? 'warn' : 'idle'), v: BIND_STATES[r.state] || r.state || '' },
        r.type === 'static' ? { v: '' } : { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/binding/delete', { ip: r.ip },
          'Delete the binding of ' + r.ip), 'danger', 'Free this address', { confirmText: 'Tap again to free it', explain: 'The device may be handed another address when it next asks.' })]), sig: 'bind:del' }]
    })));
    if (!s._ktReconcile) { p._bindNone = el('div', 'card-sub', 'No address handed out yet.'); body.appendChild(p._bindNone); }
    if (p._bindNone) p._bindNone.hidden = list.length > 0;
  }

  // ---- Option 82 Settings ----

  // A Circuit-ID or Remote-ID template: Use Default, or User Defined with
  // the tokens the switch knows to put in.
  function o82TemplateTab(s, which, o) {
    const circuit = which === 'circuit';
    const title = circuit ? 'Circuit-ID Template' : 'Remote-ID Template';
    const cur = (circuit ? o.circuitId : o.remoteId) || '';
    return { label: title, fill: (pane) => {
      const sec = formSection(title);
      const box = el('textarea'); box.value = cur; box.maxLength = 160; box.rows = 3; box.cols = 50; box.setAttribute('aria-label', title + ', up to 160 characters');
      const tok = selectInput(O82_TOKENS.map((t) => ({ label: t, value: t })), O82_TOKENS[0]); tok.setAttribute('aria-label', 'Token to insert');
      const add = el('button', 'btn head-btn', 'Insert'); add.type = 'button';
      add.addEventListener('click', () => { if (!box.disabled && box.value.length + tok.value.length <= 160) { box.value += tok.value; box.dispatchEvent(new Event('input')); } });
      const count = el('div', 'card-sub');
      const sync = () => { count.textContent = '(' + box.value.length + '/160 characters used)'; };
      box.addEventListener('input', sync); sync();
      const ed = el('div', 'o82-editor'); ed.appendChild(box); const row = el('span', 'set-ctl'); row.appendChild(tok); row.appendChild(add); ed.appendChild(row); ed.appendChild(count);
      const pick = radioPick([{ value: 'default', label: 'Use Default (' + (circuit ? O82_DEFAULT_CIRCUIT : O82_DEFAULT_REMOTE) + ')' },
        { value: 'user', label: 'User Defined', extra: [] }], cur ? 'user' : 'default', title);
      pick.onChange((v) => { box.disabled = v !== 'user'; tok.disabled = add.disabled = v !== 'user'; });
      sec.body.appendChild(field(title, pick.node));
      sec.body.appendChild(ed);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set ' + title.toLowerCase());
      apply.addEventListener('click', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/dhcp-server/option82',
        { [circuit ? 'circuitId' : 'remoteId']: pick.value() === 'user' ? box.value : '' }, 'Set the ' + title.toLowerCase(), closePopoutOf(pane)));
      pane.appendChild(actions);
    } };
  }

  function paintOpt82Panel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the option 82 settings');
    if (!d) return;
    const o = d.option82;
    if (!o) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch did not report its option 82 settings.')); return; }
    const tmplRow = (which, title, desc, value, dflt) => settingRow(which, title, desc, { cellNode: actGroup([el('span', 'set-value mono', value || dflt + ' (default)'),
      actBtn('Change', () => openTabbedPopout(s, title, [o82TemplateTab(s, which, o)], []), null, 'Change the ' + title.toLowerCase())]), sig: which + ':' + value });
    mountSettings(body, s, p, 'opt82:rows', [
      settingRow('ins', 'Option 82 Insertion', 'Adds the port and switch a DHCP request came in on (option 82) before passing it on, so a DHCP server can tell where each device is. Default: off.',
        toggleCell(o.insertion, (btn) => panelWrite(DHCPS, btn, s, '/api/dhcp-server/option82', { insertion: !o.insertion }, (o.insertion ? 'Turn off' : 'Turn on') + ' option 82 insertion'))),
      settingRow('fmt', 'Numeric Token Format', 'How numbers in the templates below are written. Default: Hexadecimal.',
        o.tokenFormat == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ value: 'hex', label: 'Hexadecimal' }, { value: 'ascii', label: 'Ascii' }], o.tokenFormat,
          (v, btn) => panelWrite(DHCPS, btn, s, '/api/dhcp-server/option82', { tokenFormat: v }, 'Set the numeric token format'), 'Numeric Token Format'), sig: 'fmt:' + o.tokenFormat }),
      tmplRow('circuit', 'Circuit-ID Template', 'What option 82 says about the port the request came in on.', o.circuitId, O82_DEFAULT_CIRCUIT),
      tmplRow('remote', 'Remote-ID Template', 'What option 82 says about this switch.', o.remoteId, O82_DEFAULT_REMOTE),
      settingRow('total', 'Total Sub-Option Payload', 'The room the two templates take in a DHCP packet, of the 247 bytes there are.',
        { v: o.circuitIdLength == null || o.remoteIdLength == null ? 'Not reported' : (Number(o.circuitIdLength) + Number(o.remoteIdLength)) + ' of 247 bytes' })
    ]);
  }

  // ---- UDP Relay/IP Helper ----

  function relayTab(s) {
    return { label: 'UDP Relay', fill: (pane) => {
      const sec = formSection('New UDP relay');
      const addrs = typeof ipv4Addresses === 'function' ? ipv4Addresses(s).filter((a) => a.real) : [];
      const src = selectInput([{ label: 'All', value: '255.255.255.255' }].concat(addrs.map((a) => ({ label: a.ip, value: a.ip }))), '255.255.255.255');
      sec.body.appendChild(field('Source IP Interface', src));
      const port = textInput('', '69'); port.maxLength = 5; port.size = 6;
      sec.body.appendChild(field('UDP Destination Port (Range: 1 - 65535)', port));
      const dst = textInput('', '192.0.2.69'); dst.maxLength = 15; dst.size = 16;
      sec.body.appendChild(field('Destination IP Address', dst));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add UDP relay');
      apply.addEventListener('click', (e) => {
        if (!/^\d{1,5}$/.test(port.value.trim()) || Number(port.value) < 1 || Number(port.value) > 65535) { toast('Give the port as a number from 1 to 65535.', 'error'); return; }
        if (!ipv4Ok(dst.value.trim())) { toast('Give the destination as an IPv4 address like 192.0.2.69.', 'error'); return; }
        panelWrite(DHCPS, e.currentTarget, s, '/api/udp-relay', { source: src.value, port: Number(port.value), destination: dst.value.trim() }, 'Add a UDP relay', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Broadcasts to this UDP port that reach the source interface (All: any IP interface) are sent on to the destination, so a service on another network answers them. DHCP uses DHCP Relay instead.'));
    } };
  }

  function paintUdpRelayPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, DHCPS, 'the UDP relays');
    if (!d) return;
    const list = d.relays || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('UDP Relay Table', '', s.target ? [headBtn('+ Add UDP relay', () => openTabbedPopout(s, 'Add UDP relay', [relayTab(s)], []))] : []).node);
    }
    mountInto(body, s, p, 'udprelay:list', ['Source IP Interface', 'UDP Destination Port', 'Destination IP Address', ''], list.map((r) => ({
      key: 'ur:' + r.port + ':' + r.source + ':' + r.destination,
      cells: [{ v: r.source === '255.255.255.255' ? 'All' : r.source, mono: r.source !== '255.255.255.255' }, { v: String(r.port) }, { v: r.destination, mono: true },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite(DHCPS, e.currentTarget, s, '/api/udp-relay/delete', r,
          'Delete the UDP relay to ' + r.destination), 'danger', 'Delete this relay')]), sig: 'ur:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._urNone = el('div', 'card-sub', 'No UDP relay yet. UDP broadcasts stay on the network they were sent on.'); body.appendChild(p._urNone); }
    if (p._urNone) p._urNone.hidden = list.length > 0;
  }
