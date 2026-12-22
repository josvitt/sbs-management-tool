  // =================================================================
  // 49-iprouting.js: the IPv4 routing pages the switch's own web page has.
  // IPv4 Configuration > RIPv2 (Properties, Settings, Statistics, Peer
  // Router Database), Access List (Access List Settings, Source IPv4
  // Address List) and ARP Proxy; General IP Configuration > Policy Based
  // Routing (Route Maps, Route Map Binding, Policy Based Routes) and IPDT
  // (IP Device Tracking Mapping and Settings). Twelve cards drawn from one
  // server-side reader (SERVER_PANELS `iprouting`, reads/iprouting.go).
  // =================================================================

  // s._iprt = { data, ... }
  // data = { rip: { state, advertise, defaultRoute, defaultMetric,
  //   static: { on, metric }, connected: { on, metric }, interfaces: [{ ip,
  //   shutdown, passive, offset, defaultRoute: { state, metric }, auth: {
  //   mode, keyChain }, in: { type, list }, out: { type, list } }], stats:
  //   [{ ip, badPackets, badRoutes, updates }], peers: [{ ip, lastUpdate,
  //   version, badPackets, badRoutes }] }, arpProxy, accessLists: [{ name,
  //   rules: [{ index, source, action }] }], pbr: { maxRoutes, routeMaps:
  //   [{ name, seq, type, acl, nextHop, ifIndex }], bindings: [{ ifIndex,
  //   type, routeMap, status }], routes: [{ type, ifIndex, routeMap, seq, acl,
  //   nextHop, nextHopStatus }] }, ipdt: { enabled, probeCount, probeInterval,
  //   probeDelay, autoSource: { ip, mask } | null, ports: [{ ifIndex, enabled,
  //   maxHosts, probeCount, countSet, probeInterval, intervalSet, apps }],
  //   hosts: [{ ifIndex, mac, ip, vlan, probeTimeout, active, source }] } }

  const IPRT = 'iprouting';
  const ripWrite = (btn, s, url, payload, what, done) => panelWrite(IPRT, btn, s, url, payload, what, done);
  const yesNo = (v) => (v ? 'Enabled' : 'Disabled');
  const nOr = (v) => (v == null ? '' : String(v));
  const RIP_DEF_WORDS = { global: 'Global', disabled: 'Disabled', enabled: 'Enabled', 'passive-only': 'Passive Only' };
  const RIP_AUTH_WORDS = { none: 'None', text: 'Text', md5: 'MD5' };

  // The IPv4 interfaces (address and ifIndex) the switch has, by address.
  function ripIpInterfaces(s) {
    return ipv4Addresses(s).filter((a) => a.real).map((a) => ({ ip: a.ip, ifIndex: a.ifIndex, name: l3Iface(s, a.ifIndex).name }));
  }
  // An IP interface's address as the tables show it, with its interface.
  function ripIfLabel(s, ip) {
    const a = ripIpInterfaces(s).find((x) => x.ip === ip);
    return a ? ip + ' (' + a.name + ')' : ip;
  }
  // A list name with the switch's "*" when no list of that name exists.
  function listRef(d, name) {
    if (!name) return '';
    return (d.accessLists || []).some((l) => l.name === name) ? name : name + ' *';
  }

  // ---- RIPv2 Properties ----

  function paintRipPropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the RIP settings');
    if (!d) return;
    const r = d.rip || {};
    const props = (payload, what) => (btn) => ripWrite(btn, s, '/api/rip/properties', payload, what);
    const off = r.state === 'disable';
    // The rest works only while RIP runs or is shut down, so it is hidden
    // while RIP is off (A5).
    const kept = [r.defaultMetric > 1 && 'default metric ' + r.defaultMetric, r.static && r.static.on && 'static routes redistributed', r.connected && r.connected.on && 'connected routes redistributed'];
    if (gateMoved(s, p, 'rip', [off, kept])) return;
    const rows = [
      settingRow('state', 'RIP', 'Enable runs RIP on the interfaces set on RIPv2 Settings; Shutdown stops it and keeps its settings; Disable stops it.',
        r.state == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ value: 'enable', label: 'Enable' }, { value: 'disable', label: 'Disable' }, { value: 'shutdown', label: 'Shutdown' }],
          r.state, (v, btn) => ripWrite(btn, s, '/api/rip/properties', { state: v }, 'Set RIP'), 'RIP'), sig: 'state:' + r.state })
    ];
    // Routes RIP passes on, in two settings as the switch's page has them:
    // on or off, and once on, the metric they get.
    const redist = (key, title, desc) => {
      const v = r[key];
      if (!v) { rows.push(settingRow(key, title, desc, { v: 'Not reported' })); return; }
      const word = title.replace('Redistribute ', '').toLowerCase();
      rows.push(settingRow(key, title, desc, toggleCell(v.on, props({ [key]: { on: !v.on, metric: 'default' } }, 'Set redistribution of ' + word + 's'), { label: title })));
      if (!v.on) return;
      const num = numberBox(/^\d+$/.test(v.metric) ? v.metric : 1, 1, 15, 'User Defined Metric, 1 to 15');
      num.className = 'set-num';
      const cur = /^\d+$/.test(v.metric) ? 'own' : v.metric;
      const pick = choicePick([{ value: 'default', label: 'Default Metric' }, { value: 'transparent', label: 'Transparent' }, { value: 'own', label: 'User Defined Metric' }],
        cur, title.replace('Route', 'Metric'));
      const set = el('button', 'btn head-btn', 'Set'); set.type = 'button'; set.dataset.restLabel = 'Set';
      const sync = () => {
        const m = pick.value();
        num.disabled = m !== 'own';
        set.disabled = m === 'own' ? num.value === '' || !num.checkValidity() || num.value === v.metric : m === cur;
      };
      pick.onChange(sync); num.addEventListener('input', sync); sync();
      set.addEventListener('click', () => { const m = pick.value(); ripWrite(set, s, '/api/rip/properties', { [key]: { on: true, metric: m === 'own' ? Number(num.value) : m } }, 'Set the metric'); });
      const wrap = el('span', 'set-ctl'); for (const n of [pick.node, num, set]) wrap.appendChild(n);
      rows.push(settingRow(key + 'metric', title.replace('Route', 'Metric'), 'Transparent keeps the metric the route has in the routing table. Range: 1 to 15. Default: the default metric above.', { cellNode: wrap, sig: key + ':' + v.metric }));
    };
    if (!off) {
      rows.push(settingRow('adv', 'RIP Advertisement', 'Send RIP updates on every RIP interface. Off makes every interface passive: it listens and sends nothing.',
        toggleCell(r.advertise, props({ advertise: !r.advertise }, 'Set RIP advertisement'), { label: 'RIP Advertisement' })));
      rows.push(settingRow('defroute', 'Default Route Advertisement', 'Advertise this switch as the way to the default route.',
        toggleCell(r.defaultRoute == null ? null : r.defaultRoute === 'enabled', props({ defaultRoute: r.defaultRoute !== 'enabled' }, 'Set default route advertisement'), { label: 'Default Route Advertisement' })));
      rows.push(settingRow('defmetric', 'Default Metric', 'The metric of redistributed routes that use the default. Range: 1 to 15. Default: 1.',
        r.defaultMetric == null ? { v: 'Not reported' } : r.state === 'shutdown' ? { v: r.defaultMetric + ' (set RIP to Enable to change it)', sig: 'dmoff:' + r.defaultMetric } : { cellNode: numberSet(r.defaultMetric, 1, 15, (v, btn) => ripWrite(btn, s, '/api/rip/properties', { defaultMetric: v }, 'Set the default metric'), 'Default Metric'), sig: 'dm:' + r.defaultMetric }));
      redist('static', 'Redistribute Static Route', 'Advertise the static routes into RIP.');
      redist('connected', 'Redistribute Connected Route', 'Advertise the subnets of the switch’s own interfaces into RIP.');
    }
    mountSettings(body, s, p, 'rip:props', rows);
    if (off && !s._ktReconcile) body.appendChild(offNote('Turn on RIP to set what it advertises and redistributes', kept));
  }

  // ---- RIPv2 Settings ----

  // The RIP interface form: a new interface's address, or an existing one's settings.
  function ripIfTab(s, d, row) {
    return { label: 'RIP Settings', fill: (pane) => {
      const sec = formSection(row ? 'RIP on ' + ripIfLabel(s, row.ip) : 'Turn on RIP for an IP interface');
      const used = new Set(((d.rip || {}).interfaces || []).map((x) => x.ip));
      const free = ripIpInterfaces(s).filter((a) => row || !used.has(a.ip));
      const ip = selectInput((row ? [{ ip: row.ip, name: '' }] : free).map((a) => ({ value: a.ip, label: a.name ? a.ip + ' (' + a.name + ')' : a.ip })), row ? row.ip : (free[0] && free[0].ip));
      ip.setAttribute('aria-label', 'IP Address');
      if (row) ip.disabled = true;
      sec.body.appendChild(field('IP Address', ip));
      const r = row || { shutdown: false, passive: false, offset: 1, defaultRoute: { state: 'global', metric: 1 }, auth: { mode: 'none', keyChain: '' }, in: { type: 'none', list: '' }, out: { type: 'none', list: '' } };
      const shut = checkPick([{ value: 'on', label: 'Enable' }], r.shutdown ? ['on'] : [], 'Shutdown');
      sec.body.appendChild(field('Shutdown', shut.node));
      const passive = checkPick([{ value: 'on', label: 'Enable' }], r.passive ? ['on'] : [], 'Passive');
      sec.body.appendChild(field('Passive', passive.node));
      const offset = el('input'); offset.type = 'number'; offset.min = '1'; offset.max = '15'; offset.step = '1'; offset.className = 'set-num';
      offset.value = String(r.offset || 1);
      sec.body.appendChild(field('Offset (Range: 1 - 15, Default: 1)', offset));
      const dmetric = el('input'); dmetric.type = 'number'; dmetric.min = '1'; dmetric.max = '15'; dmetric.step = '1'; dmetric.className = 'set-num';
      dmetric.value = String((r.defaultRoute && r.defaultRoute.metric) || 1);
      dmetric.setAttribute('aria-label', 'Default route metric, 1 to 15');
      const defRoute = radioPick([{ value: 'global', label: 'Global' }, { value: 'disabled', label: 'Disable' },
        { value: 'enabled', label: 'Enable, metric', extra: dmetric }, { value: 'passive-only', label: 'Passive Only' }], (r.defaultRoute && r.defaultRoute.state) || 'global', 'Default Route Advertisement');
      sec.body.appendChild(field('Default Route Advertisement', defRoute.node));
      const chain = textInput(r.auth.keyChain || '', 'key-chain name'); chain.maxLength = 32;
      chain.setAttribute('aria-label', 'Key chain');
      const key = el('input'); key.type = 'password'; key.maxLength = 16; key.autocomplete = 'new-password';
      key.setAttribute('aria-label', 'Password, up to 16 characters');
      const auth = radioPick([{ value: 'none', label: 'None' }, { value: 'text', label: 'Text, password', extra: key }, { value: 'md5', label: 'MD5, key chain', extra: chain }],
        r.auth.mode || 'none', 'Authentication Mode');
      sec.body.appendChild(field('Authentication Mode', auth.node));
      const warn = cleartextWarning(s, 'the RIP password');
      if (warn) sec.body.appendChild(warn);
      const lists = (d.accessLists || []).map((l) => ({ value: l.name, label: l.name }));
      const listPick = (dir, cur) => {
        const opts = [{ value: '', label: 'None' }].concat(lists);
        if (cur.list && !lists.some((o) => o.value === cur.list)) opts.push({ value: cur.list, label: cur.list + ' *' });
        const sel = selectInput(opts, cur.type === 'access-list' ? cur.list : '');
        sel.setAttribute('aria-label', 'Distribute-list ' + dir + ', access list');
        sec.body.appendChild(field('Distribute-list ' + dir + ' (Access List)', sel));
        return sel;
      };
      const inSel = listPick('In', r.in || {});
      const outSel = listPick('Out', r.out || {});
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Turn on RIP');
      apply.addEventListener('click', (e) => {
        const body = { ip: ip.value };
        const sh = shut.values().length > 0, pa = passive.values().length > 0;
        if (!row || sh !== !!r.shutdown) body.shutdown = sh;
        if (!row || pa !== !!r.passive) body.passive = pa;
        if (Number(offset.value) !== Number(r.offset || 1)) body.offset = Number(offset.value);
        const dr = defRoute.value();
        if (dr !== r.defaultRoute.state || (dr === 'enabled' && Number(dmetric.value) !== Number(r.defaultRoute.metric))) {
          body.defaultRoute = { state: dr }; if (dr === 'enabled') body.defaultRoute.metric = Number(dmetric.value);
        }
        const am = auth.value();
        if (am !== r.auth.mode || (am === 'md5' && chain.value.trim() !== (r.auth.keyChain || '')) || (am === 'text' && key.value)) {
          body.auth = { mode: am }; if (am === 'md5') body.auth.keyChain = chain.value.trim(); if (am === 'text') body.auth.key = key.value;
        }
        const was = (x) => (x && x.type === 'access-list' ? x.list : '');
        if (inSel.value !== was(r.in)) body.in = { list: inSel.value };
        if (outSel.value !== was(r.out)) body.out = { list: outSel.value };
        if (row && Object.keys(body).length === 1) { closePopoutOf(pane)(); return; }
        if (!row) { delete body.shutdown; if (!pa) delete body.passive; }
        ripWrite(e.currentTarget, s, row ? '/api/rip/interface/change' : '/api/rip/interface', body, row ? 'Change RIP on ' + ip.value : 'Turn on RIP for ' + ip.value, closePopoutOf(pane));
      });
      if (!row && !free.length) apply.disabled = true;
      pane.appendChild(actions);
      if (!row && !free.length) pane.appendChild(el('div', 'card-sub', 'Every IPv4 interface already runs RIP, or the switch has none. Add an address on IPv4 Interface first.'));
      pane.appendChild(el('div', 'card-sub', 'A distribute-list takes a standard access list (Access List Settings): routes it denies are not learned (In) or not advertised (Out).'));
    } };
  }

  function paintRipSetPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the RIP interfaces');
    if (!d) return;
    const list = (d.rip && d.rip.interfaces) || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('RIP Settings Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add RIP interface', [ripIfTab(s, d, null)], []))] : []).node);
    }
    // The GUI's column groups, one cell each: Default Route Advertisement
    // (state, metric), Authentication (mode, key chain), Distribute-list In
    // and Out (state, list).
    const listCell = (f) => (f.type === 'access-list' ? listRef(d, f.list) : 'Disabled');
    mountInto(body, s, p, 'rip:if', ['IP Address', 'Shutdown', 'Passive', 'Offset', 'Default Route Advertisement', 'Authentication',
      'Distribute-list In', 'Distribute-list Out', ''], list.map((r) => {
      const dr = r.defaultRoute || {}, au = r.auth || {}, fi = r.in || {}, fo = r.out || {};
      const drWords = RIP_DEF_WORDS[dr.state] || nOr(dr.state);
      return {
        key: 'ri:' + r.ip,
        cells: [{ v: ripIfLabel(s, r.ip), mono: true }, { v: r.shutdown ? 'Yes' : 'No' }, { v: r.passive ? 'Yes' : 'No' }, { v: nOr(r.offset) },
          { v: dr.state === 'enabled' ? drWords + ', metric ' + nOr(dr.metric) : drWords },
          { v: (RIP_AUTH_WORDS[au.mode] || nOr(au.mode)) + (au.mode === 'md5' && au.keyChain ? ', key chain ' + au.keyChain : '') },
          { v: listCell(fi) }, { v: listCell(fo) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'RIP on ' + r.ip, [ripIfTab(s, d, r)], []), null, 'Change RIP on ' + r.ip),
            actBtnConfirm('Delete', (e) => ripWrite(e.currentTarget, s, '/api/rip/interface/delete', { ip: r.ip }, 'Turn off RIP for ' + r.ip), 'danger', 'Turn off RIP for ' + r.ip)]),
          sig: 'ri:' + JSON.stringify(r) }]
      };
    }));
    if (!s._ktReconcile) {
      p._riNone = el('div', 'card-sub', 'RIP is not on for any IP interface yet.');
      body.appendChild(p._riNone);
      body.appendChild(el('div', 'card-sub', 'An * indicates that the corresponding RIP configuration is inactive because the associated access list no longer exists.'));
    }
    if (p._riNone) p._riNone.hidden = list.length > 0;
  }

  // ---- RIPv2 Statistics and Peer Router Database ----

  const ripClearBtn = (s) => headBtn('Clear All Interface Counters', (e) => ripWrite(e.currentTarget, s, '/api/rip/clear-statistics', {}, 'Clear the RIP counters'));

  function paintRipStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the RIP counters');
    if (!d) return;
    const list = (d.rip && d.rip.stats) || [];
    if (!s._ktReconcile) body.appendChild(subHead('RIP Statistics Table', 'Counted since RIP started or the counters were last cleared.', s.target ? [ripClearBtn(s)] : []).node);
    mountInto(body, s, p, 'rip:stats', ['IP Interface', 'Bad Packets Received', 'Bad Routes Received', 'Update Sent'], list.map((r) => ({
      key: 'rs:' + r.ip, cells: [{ v: ripIfLabel(s, r.ip), mono: true }, { v: nOr(r.badPackets) }, { v: nOr(r.badRoutes) }, { v: nOr(r.updates) }]
    })));
    if (!s._ktReconcile) { p._rsNone = el('div', 'card-sub', 'No RIP interface is counting yet.'); body.appendChild(p._rsNone); }
    if (p._rsNone) p._rsNone.hidden = list.length > 0;
  }

  function paintRipPeersPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the RIP peers');
    if (!d) return;
    const list = (d.rip && d.rip.peers) || [];
    if (!s._ktReconcile) body.appendChild(subHead('RIPv2 Peer Router Database Table', 'The routers this switch has heard RIP updates from.', s.target ? [ripClearBtn(s)] : []).node);
    const now = uptimeTicks(s);
    mountInto(body, s, p, 'rip:peers', ['Router IP Address', 'Bad Packets Received', 'Bad Routes Received', 'Last Updated'], list.map((r) => ({
      key: 'rp:' + r.ip,
      cells: [{ v: r.ip, mono: true }, { v: nOr(r.badPackets) }, { v: nOr(r.badRoutes) },
        { v: now != null && r.lastUpdate != null && now >= r.lastUpdate ? agoWords(Math.round((now - r.lastUpdate) / 100)) : '' }]
    })));
    if (!s._ktReconcile) { p._rpNone = el('div', 'card-sub', 'No RIP router has been heard from.'); body.appendChild(p._rpNone); }
    if (p._rpNone) p._rpNone.hidden = list.length > 0;
  }

  // ---- Access List ----

  // The Add form of both Access List pages: a new list (name) or a rule for
  // an existing one (names), its source and action.
  function stdAclTab(s, d, newList) {
    return { label: newList ? 'Access List' : 'Source IPv4 Address', fill: (pane) => {
      const sec = formSection(newList ? 'New access list' : 'New source IPv4 address');
      const names = (d.accessLists || []).map((l) => ({ value: l.name, label: l.name }));
      let name;
      if (newList) { name = textInput('', 'rip-in'); name.maxLength = 32; sec.body.appendChild(field('Name (up to 32 characters)', name)); }
      else { name = selectInput(names, s._stdaclPick || (names[0] && names[0].value)); name.setAttribute('aria-label', 'Access List Name'); sec.body.appendChild(field('Access List Name', name)); }
      const addr = textInput('', '192.168.1.0'); addr.maxLength = 15; addr.setAttribute('aria-label', 'Source IPv4 address');
      const src = radioPick([{ value: 'any', label: 'Any' }, { value: 'user', label: 'User defined', extra: addr }], 'any', 'Source IPv4 Address');
      sec.body.appendChild(field('Source IPv4 Address', src.node));
      const mask = textInput('', '255.255.255.0'); mask.maxLength = 15; mask.setAttribute('aria-label', 'Network mask');
      const plen = el('input'); plen.type = 'number'; plen.min = '0'; plen.max = '32'; plen.className = 'set-num'; plen.value = '24'; plen.setAttribute('aria-label', 'Prefix length');
      const maskPick = radioPick([{ value: 'mask', label: 'Network mask', extra: mask }, { value: 'len', label: 'Prefix length', extra: plen }], 'len', 'Source IPv4 Mask');
      const maskField = field('Source IPv4 Mask', maskPick.node);
      sec.body.appendChild(maskField);
      src.onChange(() => { maskField.hidden = src.value() !== 'user'; });
      const action = radioPick([{ value: 'permit', label: 'Permit' }, { value: 'deny', label: 'Deny' }], 'permit', 'Action');
      sec.body.appendChild(field('Action', action.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(newList ? 'Add access list' : 'Add source IPv4 address');
      if (!newList && !names.length) apply.disabled = true;
      apply.addEventListener('click', (e) => {
        const n = newList ? name.value.trim() : name.value;
        const source = src.value() === 'any' ? 'any' : addr.value.trim() + '/' + (maskPick.value() === 'mask' ? mask.value.trim() : plen.value);
        ripWrite(e.currentTarget, s, '/api/access-list/rule', { name: n, source, action: action.value() }, newList ? 'Add access list ' + n : 'Add a source address to ' + n, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', newList ? 'A standard access list matches by source address alone. RIP’s distribute-lists use it. More addresses go on Source IPv4 Address List.'
        : 'The rules are checked in the order they were added; the first that matches decides.'));
    } };
  }

  function paintStdAclPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the access lists');
    if (!d) return;
    const list = d.accessLists || [];
    if (!s._ktReconcile) {
      const go = el('div', 'card-sub');
      go.appendChild(openPageLink(s, 'stdaclsrc'));
      body.appendChild(go);
      body.appendChild(subHead('Access List Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add access list', [stdAclTab(s, d, true)], []))] : []).node);
    }
    const usedBy = (name) => ((d.rip && d.rip.interfaces) || []).filter((r) => (r.in && r.in.list === name) || (r.out && r.out.list === name)).map((r) => 'RIP on ' + r.ip);
    mountInto(body, s, p, 'stdacl:list', ['Name', 'Rules', 'Used By', ''], list.map((l) => ({
      key: 'sa:' + l.name,
      cells: [{ v: l.name }, { v: String((l.rules || []).length) }, { v: usedBy(l.name).join(', ') || 'Not used' },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => ripWrite(e.currentTarget, s, '/api/access-list/delete', { name: l.name }, 'Delete access list ' + l.name), 'danger', 'Delete access list ' + l.name)]),
          sig: 'sa:' + JSON.stringify(l) }]
    })));
    if (!s._ktReconcile) { p._saNone = el('div', 'card-sub', 'No standard access list yet.'); body.appendChild(p._saNone); }
    if (p._saNone) p._saNone.hidden = list.length > 0;
  }

  function paintStdAclSrcPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the access lists');
    if (!d) return;
    const lists = d.accessLists || [];
    const names = lists.map((l) => l.name);
    if (p._saFilter && names.indexOf(p._saFilter) < 0) p._saFilter = '';
    if (gateMoved(s, p, 'stdaclnames', names)) return;
    if (!s._ktReconcile) {
      const go = el('div', 'card-sub');
      go.appendChild(openPageLink(s, 'stdacl'));
      body.appendChild(go);
      body.appendChild(subHead('Source IPv4 Address Table', '', s.target ? [headBtn('+ Add', () => { s._stdaclPick = p._saFilter; openTabbedPopout(s, 'Add source IPv4 address', [stdAclTab(s, d, false)], []); })] : []).node);
      const sel = selectInput([{ value: '', label: 'All lists' }].concat(names.map((n) => ({ value: n, label: n }))), p._saFilter || '');
      sel.setAttribute('aria-label', 'Access List Name equals to');
      sel.addEventListener('change', () => { p._saFilter = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field('Access List Name equals to', sel));
    }
    const rows = [];
    for (const l of lists) {
      if (p._saFilter && l.name !== p._saFilter) continue;
      for (const r of l.rules || []) {
        const [ip, len] = r.source === 'any' ? ['Any', ''] : r.source.split('/');
        rows.push({
          key: 'sr:' + l.name + ':' + r.index,
          cells: [{ v: l.name }, { v: ip, mono: r.source !== 'any' }, { v: len }, { pill: r.action === 'deny' ? 'warn' : 'idle', v: r.action === 'deny' ? 'Deny' : 'Permit' },
            { cellNode: actGroup([actBtnConfirm('Delete', (e) => ripWrite(e.currentTarget, s, '/api/access-list/delete', { name: l.name, index: r.index },
              'Delete the rule from ' + l.name), 'danger', 'Delete this rule')]), sig: 'sr:' + JSON.stringify(r) }]
        });
      }
    }
    mountInto(body, s, p, 'stdacl:src', ['Access List Name', 'IPv4 Address', 'Prefix Length', 'Action', ''], rows);
    if (!s._ktReconcile) { p._srNone = el('div', 'card-sub', lists.length ? 'No source address in this list.' : 'No standard access list yet. Add one on Access List Settings.'); body.appendChild(p._srNone); }
    if (p._srNone) p._srNone.hidden = rows.length > 0;
  }

  // ---- ARP Proxy ----

  function paintArpProxyPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the ARP proxy setting');
    if (!d) return;
    mountSettings(body, s, p, 'arpproxy:rows', [
      settingRow('arpproxy', 'ARP Proxy', 'Answer ARP requests for addresses in another subnet the switch can route to, with its own MAC address. Default: off.',
        toggleCell(d.arpProxy, (btn) => ripWrite(btn, s, '/api/arp-proxy', { on: !d.arpProxy }, (d.arpProxy ? 'Turn off' : 'Turn on') + ' ARP proxy'), { label: 'ARP Proxy' }))
    ]);
  }

  // ---- ARP: Entry Age Out and Clear ARP Table Entries ----

  const ARP_CLEAR_CHOICES = [{ value: 'dynamic', label: 'Dynamic' }, { value: 'static', label: 'Static' }, { value: 'all', label: 'All' }];

  function paintArpSettingsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the ARP settings');
    if (!d) return;
    const pick = selectInput(ARP_CLEAR_CHOICES, 'dynamic');
    pick.setAttribute('aria-label', 'Which ARP entries to clear');
    const go = actBtnConfirm('Clear', (e) => ripWrite(e.currentTarget, s, '/api/arp/clear', { what: pick.value }, 'Clear the ' + pick.value + ' ARP entries'), 'danger',
      'Remove ARP entries from the switch now', { explain: 'The switch asks again with ARP the next time it needs to reach a device, usually within a second. Static entries you clear are gone until you add them again.' });
    const clearBox = el('span', 'set-ctl');
    clearBox.appendChild(pick);
    clearBox.appendChild(go);
    mountSettings(body, s, p, 'arpset:rows', [
      settingRow('arpage', 'ARP entry age out', 'How long the switch keeps an ARP entry it has not heard from again. Default: 60000 seconds.',
        d.arpAgeSec == null ? { v: 'Not reported' } : { cellNode: numberSet(d.arpAgeSec, 1, 40000000, (v, btn) => ripWrite(btn, s, '/api/arp/age', { ageSec: v }, 'Set the ARP entry age out'), 'ARP entry age out, seconds', { unit: 's', dflt: 60000, useDefault: true }), sig: 'age:' + d.arpAgeSec }),
      settingRow('arpclear', 'Clear ARP table entries', 'Remove the dynamic, static or all entries from the ARP table now.', { cellNode: clearBox, sig: 'clear' })
    ]);
  }

  // ---- Policy Based Routing ----

  const pbrData = (d) => d.pbr || {};
  // The extended IPv4 access lists a route map can match (Access Control > IPv4-Based ACL).
  function ipv4AclNames(s) {
    return aclModel(s.health).acls.filter((a) => a.family === 'ip').map((a) => a.name);
  }

  function routeMapTab(s, d) {
    return { label: 'Route Map', fill: (pane) => {
      const sec = formSection('New route map entry');
      const existing = Array.from(new Set((pbrData(d).routeMaps || []).filter((m) => m.type === 'ipv4').map((m) => m.name)));
      const pickName = selectInput(existing.map((n) => ({ value: n, label: n })), existing[0]); pickName.setAttribute('aria-label', 'Existing route map');
      const newName = textInput('', 'to-isp-b'); newName.maxLength = 32; newName.setAttribute('aria-label', 'New route map name, up to 32 characters');
      const opts = [];
      if (existing.length) opts.push({ value: 'old', label: 'Use existing map', extra: pickName });
      opts.push({ value: 'new', label: 'Create new map', extra: newName });
      const how = radioPick(opts, 'new', 'Route Map Name');
      sec.body.appendChild(field('Route Map Name', how.node));
      const seq = el('input'); seq.type = 'number'; seq.min = '1'; seq.max = '4294967295'; seq.step = '1'; seq.className = 'set-num'; seq.value = '10';
      sec.body.appendChild(field('Sequence Number (Range: 1 - 4294967295)', seq));
      const acls = ipv4AclNames(s);
      const acl = selectInput(acls.map((n) => ({ value: n, label: n })), acls[0]); acl.setAttribute('aria-label', 'Match ACL');
      sec.body.appendChild(field('Match ACL', acl));
      const nh = textInput('', '192.168.2.1'); nh.maxLength = 15;
      sec.body.appendChild(field('Next Hop', nh));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add route map');
      if (!acls.length) apply.disabled = true;
      apply.addEventListener('click', (e) => {
        const name = how.value() === 'old' ? pickName.value : newName.value.trim();
        ripWrite(e.currentTarget, s, '/api/route-map', { name, seq: Number(seq.value), acl: acl.value, nextHop: nh.value.trim() }, 'Add route map ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      const note = el('div', 'card-sub', acls.length ? 'Traffic the access list permits is sent to the next hop instead of by the routing table. The route map works once it is bound to an interface (Route Map Binding).'
        : 'Make an IPv4 access list first: ');
      if (!acls.length) note.appendChild(openPageLink(s, 'acl', closePopoutOf(pane)));
      pane.appendChild(note);
    } };
  }

  function paintRouteMapsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the route maps');
    if (!d) return;
    const list = pbrData(d).routeMaps || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Route Map Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add route map', [routeMapTab(s, d)], []))] : []).node);
    }
    mountInto(body, s, p, 'pbr:maps', ['Route Map Name', 'Sequence Number', 'IP Type', 'Match ACL', 'Next Hop', ''], list.map((m) => ({
      key: 'rm:' + m.name + ':' + m.seq + ':' + m.type,
      cells: [{ v: m.name }, { v: String(m.seq) }, { v: m.type === 'ipv6' ? 'IPv6' : 'IPv4' }, { v: m.acl || '' }, { v: m.nextHop || '', mono: true },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => ripWrite(e.currentTarget, s, '/api/route-map/delete', { name: m.name, seq: m.seq }, 'Delete route map ' + m.name + ' ' + m.seq), 'danger', 'Delete this route map entry')]),
          sig: 'rm:' + JSON.stringify(m) }]
    })));
    if (!s._ktReconcile) {
      p._rmNone = el('div', 'card-sub', 'No route map yet.'); body.appendChild(p._rmNone);
      const max = pbrData(d).maxRoutes;
      if (max != null) body.appendChild(el('div', 'card-sub', 'The switch has room for ' + max + ' IPv4 policy based routes.'));
    }
    if (p._rmNone) p._rmNone.hidden = list.length > 0;
  }

  // The IP interfaces a route map can be bound to; the one carrying this
  // app's connection is left out (MODULE-STANDARD §B6).
  function pbrInterfaces(s) {
    const seen = new Set();
    const out = [];
    for (const a of ipv4Addresses(s)) {
      if (seen.has(a.ifIndex) || isManagementIf(s, a.ifIndex)) continue;
      seen.add(a.ifIndex);
      out.push({ value: String(a.ifIndex), label: l3Iface(s, a.ifIndex).name });
    }
    return out;
  }

  function rmBindTab(s, d, row) {
    return { label: 'Route Map Binding', fill: (pane) => {
      const sec = formSection(row ? 'Route maps on ' + l3Iface(s, row.ifIndex).name : 'Bind route maps to an interface');
      const bound = new Set((pbrData(d).bindings || []).map((b) => String(b.ifIndex)));
      const ifs = row ? [{ value: String(row.ifIndex), label: l3Iface(s, row.ifIndex).name }] : pbrInterfaces(s).filter((x) => !bound.has(x.value));
      const iface = selectInput(ifs, ifs[0] && ifs[0].value); iface.setAttribute('aria-label', 'Interface');
      if (row) iface.disabled = true;
      sec.body.appendChild(field('Interface', iface));
      const maps = (type) => [{ value: '', label: '[None]' }].concat(Array.from(new Set((pbrData(d).routeMaps || []).filter((m) => m.type === type).map((m) => m.name))).map((n) => ({ value: n, label: n })));
      const v4 = selectInput(maps('ipv4'), row ? row.ipv4 : ''); v4.setAttribute('aria-label', 'Bound IPv4 Route Map');
      const v6 = selectInput(maps('ipv6'), row ? row.ipv6 : ''); v6.setAttribute('aria-label', 'Bound IPv6 Route Map');
      sec.body.appendChild(field('Bound IPv4 Route Map', v4));
      sec.body.appendChild(field('Bound IPv6 Route Map', v6));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Bind');
      if (!ifs.length) apply.disabled = true;
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: Number(iface.value) };
        if (!row || v4.value !== row.ipv4) body.ipv4 = v4.value;
        if (!row || v6.value !== row.ipv6) body.ipv6 = v6.value;
        if (!row && !v4.value && !v6.value) return;
        ripWrite(e.currentTarget, s, '/api/route-map/binding', body, 'Bind route maps to ' + l3Iface(s, Number(iface.value)).name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The interface that carries this app’s connection to the switch is not offered: a route map there could send that traffic elsewhere.'));
    } };
  }

  function paintRmBindPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the route map bindings');
    if (!d) return;
    const by = new Map();
    for (const b of pbrData(d).bindings || []) {
      const r = by.get(b.ifIndex) || { ifIndex: b.ifIndex, ipv4: '', ipv6: '' };
      r[b.type === 'ipv6' ? 'ipv6' : 'ipv4'] = b.routeMap;
      by.set(b.ifIndex, r);
    }
    const list = Array.from(by.values());
    if (!s._ktReconcile) {
      body.appendChild(subHead('Route Map Binding Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add route map binding', [rmBindTab(s, d, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'pbr:bind', ['Interface Name', 'IPv4 Route Map', 'IPv6 Route Map', ''], list.map((r) => {
      const name = l3Iface(s, r.ifIndex).name;
      const acts = isManagementIf(s, r.ifIndex)
        ? (() => { const t = el('span', 'pill idle', 'Locked'); t.title = 'This interface carries this app’s connection to the switch, so its route maps are not changed here.'; return { cellNode: t, sig: 'locked' }; })()
        : { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'Route maps on ' + name, [rmBindTab(s, d, r)], []), null, 'Change the route maps on ' + name),
          actBtnConfirm('Delete', (e) => ripWrite(e.currentTarget, s, '/api/route-map/binding', { ifIndex: r.ifIndex, ipv4: '', ipv6: '' }, 'Unbind the route maps from ' + name), 'danger', 'Unbind the route maps from ' + name)]),
        sig: 'rb:' + JSON.stringify(r) };
      return { key: 'rb:' + r.ifIndex, cells: [{ v: name }, { v: r.ipv4 }, { v: r.ipv6 }, acts] };
    }));
    if (!s._ktReconcile) { p._rbNone = el('div', 'card-sub', 'No route map is bound to an interface.'); body.appendChild(p._rbNone); }
    if (p._rbNone) p._rbNone.hidden = list.length > 0;
  }

  const PBR_STATUS_WORDS = { active: 'Active', 'no IP address': 'No IP Address', 'interface down': 'Interface Down', 'not reachable': 'Not Reachable', 'not direct': 'Not Direct' };

  function paintPbRoutesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the policy based routes');
    if (!d) return;
    const pb = pbrData(d);
    const status = (r) => { const b = (pb.bindings || []).find((x) => x.ifIndex === r.ifIndex && x.type === r.type); return b ? b.status : null; };
    const list = pb.routes || [];
    if (!s._ktReconcile) body.appendChild(subHead('Policy Based Routes Table', 'What the switch made of each bound route map.').node);
    mountInto(body, s, p, 'pbr:routes', ['Interface Name', 'Route Map Name', 'Route Map Status', 'ACL Name', 'Next Hop', 'Next Hop Status'], list.map((r) => ({
      key: 'pr:' + r.type + ':' + r.ifIndex + ':' + r.routeMap + ':' + r.seq,
      cells: [{ v: l3Iface(s, r.ifIndex).name }, { v: r.routeMap + ' ' + r.seq }, { v: PBR_STATUS_WORDS[status(r)] || nOr(status(r)) }, { v: r.acl || '' },
        { v: r.nextHop || '', mono: true }, { pill: r.nextHopStatus === 'active' ? 'ok' : 'warn', v: PBR_STATUS_WORDS[r.nextHopStatus] || nOr(r.nextHopStatus) }]
    })));
    if (!s._ktReconcile) { p._prNone = el('div', 'card-sub', 'No policy based route yet. Bind a route map to an interface on Route Map Binding.'); body.appendChild(p._prNone); }
    if (p._prNone) p._prNone.hidden = list.length > 0;
  }

  // ---- IPDT ----

  const ipdtData = (d) => d.ipdt || {};

  function paintIpdtMapPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the IP device tracking table');
    if (!d) return;
    const ip = ipdtData(d);
    const hosts = ip.hosts || [];
    const ports = Array.from(new Set(hosts.map((h) => h.ifIndex))).sort((a, b) => a - b);
    if (p._idFilter && ports.indexOf(Number(p._idFilter)) < 0) p._idFilter = '';
    if (gateMoved(s, p, 'ipdtports', ports)) return;
    if (!s._ktReconcile) {
      body.appendChild(subHead('IP Device Tracking Mapping table', ip.hostsCapped ? 'The first 500 hosts.' : '', s.target ? [headBtn('Clear Table', (e) => ripWrite(e.currentTarget, s, '/api/ipdt/clear',
        p._idFilter ? { ifIndex: Number(p._idFilter) } : {}, 'Clear the IP device tracking table'))] : []).node);
      const sel = selectInput([{ value: '', label: 'All ports' }].concat(ports.map((x) => ({ value: String(x), label: portNameOf(s, x) }))), p._idFilter || '');
      sel.setAttribute('aria-label', 'Interface equals to');
      sel.addEventListener('change', () => { p._idFilter = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field('Interface equals to', sel));
    }
    const rows = hosts.filter((h) => !p._idFilter || String(h.ifIndex) === p._idFilter).map((h) => ({
      key: 'ih:' + h.ifIndex + ':' + h.mac + ':' + h.ip,
      cells: [{ v: h.ip || '', mono: true }, { v: h.mac || '', mono: true }, { v: nOr(h.vlan) }, { v: portNameOf(s, h.ifIndex) },
        { v: h.probeTimeout == null ? '' : h.probeTimeout + ' sec' }, { pill: h.active ? 'ok' : 'idle', v: h.active ? 'Active' : 'Inactive' }, { v: h.source || '' }]
    }));
    mountInto(body, s, p, 'ipdt:hosts', ['IP Address', 'MAC Address', 'VLAN', 'Port', 'Probe Interval', 'State', 'Source'], rows);
    if (!s._ktReconcile) {
      p._ihNone = el('div', 'card-sub', 'No host is tracked. Turn tracking on for the ports on IP Device Tracking Settings.');
      body.appendChild(p._ihNone);
    }
    if (p._ihNone) p._ihNone.hidden = rows.length > 0;
  }

  function ipdtAutoTab(s, ip) {
    return { label: 'Auto Source', fill: (pane) => {
      const sec = formSection('Auto Source');
      const a = ip.autoSource || {};
      const addr = textInput(a.ip || '', '0.0.0.0'); addr.maxLength = 15;
      const mask = textInput(a.mask || '', '255.255.255.0'); mask.maxLength = 15;
      sec.body.appendChild(field('Auto Source IP Address Value', addr));
      const maskField = field('Auto Source IP Wildcard Mask', mask);
      maskField.appendChild(el('div', 'panel-note', 'The switch takes a network mask that starts with ones, such as 255.255.255.0, and refuses 0.0.0.255. It keeps only the address bits outside the mask: 198.18.99.5 with 255.255.255.0 becomes 0.0.0.5, the host part each probe uses in the probed host’s own subnet.'));
      sec.body.appendChild(maskField);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const v = addr.value.trim() || mask.value.trim() ? { ip: addr.value.trim(), mask: mask.value.trim() } : null;
        ripWrite(e.currentTarget, s, '/api/ipdt', { autoSource: v }, 'Set the IPDT auto source', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The source address of the switch’s ARP probes. Leave both empty for the switch’s own choice.'));
    } };
  }

  function ipdtPortTab(s, ip, r) {
    const name = portNameOf(s, r.ifIndex);
    return { label: 'IP Device Tracking', fill: (pane) => {
      const sec = formSection(name);
      const on = checkPick([{ value: 'on', label: 'Enable' }], r.enabled ? ['on'] : [], 'Administrative Status');
      sec.body.appendChild(field('Administrative Status', on.node));
      const max = el('input'); max.type = 'number'; max.min = '0'; max.max = '65535'; max.step = '1'; max.className = 'set-num'; max.value = nOr(r.maxHosts);
      sec.body.appendChild(field('Maximum Hosts (Range: 0 - 65535, Default: 65535)', max));
      const num = (lo, hi, v, lab) => { const b = el('input'); b.type = 'number'; b.min = String(lo); b.max = String(hi); b.step = '1'; b.className = 'set-num'; b.value = nOr(v); b.setAttribute('aria-label', lab); return b; };
      const cnt = num(1, 255, r.probeCount, 'Probe count, 1 to 255');
      const cntPick = radioPick([{ value: 'global', label: 'Use Global (' + nOr(ip.probeCount) + ')' }, { value: 'user', label: 'User Defined', extra: cnt }], r.countSet ? 'user' : 'global', 'Probe Count');
      sec.body.appendChild(field('Probe Count', cntPick.node));
      const ivl = num(30, 1814400, r.probeInterval, 'Probe interval, 30 to 1814400 seconds');
      const ivlPick = radioPick([{ value: 'global', label: 'Use Global (' + nOr(ip.probeInterval) + ' sec)' }, { value: 'user', label: 'User Defined', extra: ivl }], r.intervalSet ? 'user' : 'global', 'Probe Interval');
      sec.body.appendChild(field('Probe Interval (sec)', ivlPick.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: r.ifIndex };
        const en = on.values().length > 0;
        if (en !== !!r.enabled) body.enabled = en;
        if (Number(max.value) !== Number(r.maxHosts)) body.maxHosts = Number(max.value);
        if (cntPick.value() === 'global') { if (r.countSet) body.probeCount = 'global'; } else if (!r.countSet || Number(cnt.value) !== r.probeCount) body.probeCount = Number(cnt.value);
        if (ivlPick.value() === 'global') { if (r.intervalSet) body.probeInterval = 'global'; } else if (!r.intervalSet || Number(ivl.value) !== r.probeInterval) body.probeInterval = Number(ivl.value);
        if (Object.keys(body).length === 1) { closePopoutOf(pane)(); return; }
        ripWrite(e.currentTarget, s, '/api/ipdt/port', body, 'Change IP device tracking on ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
    } };
  }

  function paintIpdtSetPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, IPRT, 'the IP device tracking settings');
    if (!d) return;
    const ip = ipdtData(d);
    const set = (key, what) => (v, btn) => ripWrite(btn, s, '/api/ipdt', { [key]: v }, 'Set the ' + what);
    const a = ip.autoSource;
    const ports = ip.ports || [];
    mountSettings(body, s, p, 'ipdt:globals', [
      settingRow('count', 'Default Probe Count', 'ARP probes sent before a silent host leaves the table. Range: 1 to 255. Default: 3.',
        ip.probeCount == null ? { v: 'Not reported' } : { cellNode: numberSet(ip.probeCount, 1, 255, set('probeCount', 'default probe count'), 'Default probe count'), sig: 'c:' + ip.probeCount }),
      settingRow('interval', 'Default Probe Interval', 'How long a host may stay silent before it is probed. Range: 30 to 1814400 seconds. Default: 30.',
        ip.probeInterval == null ? { v: 'Not reported' } : { cellNode: numberSet(ip.probeInterval, 30, 1814400, set('probeInterval', 'default probe interval'), 'Default probe interval', 'sec'), sig: 'i:' + ip.probeInterval }),
      settingRow('delay', 'Probe Delay Interval', 'How long the switch waits after a port comes up before it probes. Range: 0 to 120 seconds. Default: 0.',
        ip.probeDelay == null ? { v: 'Not reported' } : { cellNode: numberSet(ip.probeDelay, 0, 120, set('probeDelay', 'probe delay interval'), 'Probe delay interval', 'sec'), sig: 'd:' + ip.probeDelay }),
      settingRow('auto', 'Auto Source IP Address', 'The host part of the ARP probes’ source address, used in each probed host’s subnet, with its network mask; the switch’s own choice when not set.',
        { cellNode: actGroup([el('span', 'set-value', a ? a.ip + ' / ' + a.mask : 'Not set'),
          actBtn('Change', () => openTabbedPopout(s, 'Auto Source IP Address', [ipdtAutoTab(s, ip)], []), null, 'Change the auto source')]), sig: 'a:' + JSON.stringify(a) }),
      settingRow('total', 'Total number of interfaces enabled', '', { v: String(ports.filter((x) => x.enabled).length) })
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('IP Device Tracking Settings Table').node);
    mountInto(body, s, p, 'ipdt:ports', ['Port', 'Administrative Status', 'Operational Status', 'Maximum Hosts', 'Application', 'Probe Count', 'Probe Interval', ''], ports.map((r) => {
      const name = portNameOf(s, r.ifIndex);
      const oper = r.enabled || (r.apps || []).length > 0;
      return {
        key: 'ip:' + r.ifIndex,
        cells: [{ v: name }, { v: yesNo(r.enabled) }, { pill: oper ? 'ok' : 'idle', v: yesNo(oper) }, { v: nOr(r.maxHosts) }, { v: (r.apps || []).join(', ') },
          { v: r.countSet ? nOr(r.probeCount) : nOr(ip.probeCount) + ' (global)' }, { v: (r.intervalSet ? nOr(r.probeInterval) : nOr(ip.probeInterval)) + ' sec' + (r.intervalSet ? '' : ' (global)') },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · IP Device Tracking', [ipdtPortTab(s, ip, r)], []), null, 'Change IP device tracking on ' + name)]),
            sig: 'ip:' + JSON.stringify(r) + ':' + ip.probeCount + ':' + ip.probeInterval }]
      };
    }));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'A port is tracked while its tracking is on, or while 802.1X needs it (Application).'));
  }
