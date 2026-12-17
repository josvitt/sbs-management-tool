  // =================================================================
  // 49-ipv6-config.js: the switch's IPv6 Configuration pages IPv6 Tunnel,
  // Router Advertisement, IPv6 Prefixes, IPv6 Default Router List, IPv6
  // Neighbors, IPv6 Prefix List, IPv6 Access List and both DHCPv6 Relay
  // pages (Global Destinations, Interface Settings). All draw from the
  // `ipv6cfg` reader (/api/ipv6-config/status) and write through
  // /api/ipv6-config/* (go/internal/reads/ipv6cfg_write.go).
  // =================================================================

  const V6CFG_PAGES = ['v6tunnel', 'v6ra', 'v6prefix', 'v6defrtr', 'v6nbr', 'v6preflist', 'v6acl', 'v6relayg', 'v6relayif'];
  for (const k of V6CFG_PAGES) { SHARES_READER[k] = ['ipv6cfg']; KEYED_PANELS.add(k); }

  // The ISATAP tunnel's ifIndex: tunnel 1 (the switch has only the one).
  const V6C_TUNNEL = 3000;
  const V6C_INFINITE = 4294967295;
  const v6cName = (s, ifx) => (Number(ifx) === V6C_TUNNEL ? 'ISATAP Tunnel 1' : l3Iface(s, ifx).name);
  const v6cWrite = (btn, s, path, body, label, done) => panelWrite('ipv6cfg', btn, s, '/api/ipv6-config/' + path, body, label, done);
  const v6cYes = (on, yes, no) => (on == null ? 'Not reported' : (on ? yes : no));

  function paintIpv6ConfigPanel(s, body, p, key) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'ipv6cfg', 'the IPv6 configuration');
    if (!d) return;
    if (key === 'v6tunnel') paintV6Tunnel(s, body, p, d);
    else if (key === 'v6ra') paintV6RouterAdvert(s, body, p, d);
    else if (key === 'v6prefix') paintV6Prefixes(s, body, p, d);
    else if (key === 'v6defrtr') paintV6DefaultRouters(s, body, p, d);
    else if (key === 'v6nbr') paintV6Neighbors(s, body, p, d);
    else if (key === 'v6preflist') paintV6PrefixLists(s, body, p, d);
    else if (key === 'v6acl') paintV6AccessLists(s, body, p, d);
    else if (key === 'v6relayg') paintV6RelayGlobal(s, body, p, d);
    else if (key === 'v6relayif') paintV6RelayInterfaces(s, body, p, d);
  }

  // The interfaces an IPv6 form offers: VLAN interfaces and routed ports,
  // and the ISATAP tunnel when there is one.
  function v6cIfaces(s, d, tunnel) {
    const out = v6Interfaces(s).map((x) => ({ label: x.name, value: String(x.ifIndex) }));
    if (tunnel && d.tunnel) out.push({ label: 'ISATAP Tunnel 1', value: String(V6C_TUNNEL) });
    return out;
  }

  // A popout with one tab, the form `fill(sec, pane, close)` builds into
  // a section named `title`.
  function v6cForm(s, title, tab, fill) {
    openTabbedPopout(s, title, [{ label: tab, fill: (pane, close) => {
      const sec = formSection(tab);
      pane.appendChild(sec.sec);
      fill(sec, pane, close || closePopoutOf(pane));
    } }], []);
  }
  // The form's Apply button and message line; run(btn) on a click.
  function v6cApply(sec, run) {
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => run(e.currentTarget));
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }
  // One "Enable" tick box, as the switch's forms have them.
  function v6cTick(on, label) {
    return checkPick([{ label: 'Enable', value: '1' }], on ? ['1'] : [], label);
  }
  // A radio pair as the switch's forms have it: a preset ("Use Default",
  // "Infinite", "No Limit") worth `preset`, or User Defined with a box.
  // value() is the preset, a whole number in min..max, or undefined.
  function v6cPair(label, presetLabel, preset, current, min, max, dflt) {
    const box = numberBox(current === preset || current == null ? (dflt != null ? dflt : '') : current, min, max, label);
    const pick = radioPick([{ value: 'preset', label: presetLabel }, { value: 'user', label: 'User Defined', extra: box }],
      current === preset || current == null ? 'preset' : 'user', label);
    const f = field(label, pick.node);
    const hint = rangeHint(min, max, dflt);
    if (hint) f.appendChild(hint);
    const value = () => {
      if (pick.value() === 'preset') return preset;
      const n = Number(box.value);
      return box.value !== '' && Number.isInteger(n) && n >= min && n <= max ? n : undefined;
    };
    return { node: f, value, user: () => pick.value() === 'user' };
  }
  // A list name: one of the lists there are, or a new one.
  function v6cListPick(names, current, what) {
    const sel = selectInput(names.map((n) => ({ label: n, value: n })), current || names[0] || '');
    sel.setAttribute('aria-label', 'Existing list');
    const box = textInput('', ''); box.maxLength = 32; box.size = 24; box.setAttribute('aria-label', 'New list name');
    const opts = [];
    if (names.length) opts.push({ value: 'old', label: 'Use existing list', extra: sel });
    opts.push({ value: 'new', label: 'Create new list', extra: box });
    const pick = radioPick(opts, names.length ? 'old' : 'new', what);
    return { node: pick.node, value: () => (pick.value() === 'old' ? sel.value : box.value.trim()) };
  }
  function v6cEmpty(s, body, text) { if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', text)); }

  // ---- IPv6 Tunnel ----

  function v6cTunnelSource(t) {
    if (!t) return '';
    if (t.source === 'manual') return 'Manual: ' + (t.manualAddress || t.localAddress || '');
    return 'Auto' + (t.localAddress && t.localAddress !== '0.0.0.0' ? ' (' + t.localAddress + ')' : '');
  }

  function paintV6Tunnel(s, body, p, d) {
    const t = d.tunnel;
    const isa = d.isatap || {};
    if (gateMoved(s, p, 'v6tunnel', [!!t])) return;
    const rows = [];
    if (!t) {
      rows.push(settingRow('create', 'ISATAP tunnel', 'Carries IPv6 across an IPv4 network to ISATAP hosts. The switch has one, tunnel 1; there is none yet.',
        { cellNode: actGroup([actBtn('Create ISATAP Tunnel', () => v6cTunnelForm(s, d, null), null, 'Create the ISATAP tunnel')]), sig: 'none' }));
    } else {
      const src = t.source === 'interface' ? 'Interface: ' + l3Iface(s, t.sourceIfIndex).name : v6cTunnelSource(t);
      rows.push(settingRow('num', 'Tunnel number', 'The switch has one ISATAP tunnel.', { v: '1' }));
      rows.push(settingRow('type', 'Tunnel type', 'ISATAP: IPv6 inside IPv4, to hosts that find the router by its name.', { v: 'ISATAP' }));
      rows.push(settingRow('src', 'Source IPv4 address', 'The IPv4 address the tunnel’s packets leave from: picked by the switch (Auto), typed in, or that of an interface.',
        { cellNode: actGroup([el('span', 'set-value', src), actBtn('Edit', () => v6cTunnelForm(s, d, t), null, 'Change the tunnel')]), sig: 'src:' + src }));
      rows.push(settingRow('name', 'ISATAP router name', 'The name ISATAP hosts look up in DNS to find this router.',
        { v: t.routerName || 'ISATAP', sig: 'n:' + t.routerName }));
      rows.push(settingRow('del', 'Delete tunnel', 'Removes the ISATAP tunnel and its IPv6 settings.',
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'tunnel/delete', {}, 'Delete the ISATAP tunnel'), 'danger',
          'Delete the ISATAP tunnel', { confirmText: 'Tap again to delete' })]), sig: 'del' }));
    }
    mountSettings(body, s, p, 'v6tunnel:rows', rows);
    if (!s._ktReconcile) body.appendChild(subHead('Parameters', '').node);
    mountSettings(body, s, p, 'v6tunnel:params', [
      settingRow('rs', 'ISATAP solicitation interval', 'How often the tunnel asks the ISATAP routers for router advertisements.',
        { cellNode: numberSet(isa.solicitationInterval, 10, 3600, (n, btn) => v6cWrite(btn, s, 'tunnel/change', { solicitationInterval: n }, 'Set the solicitation interval'),
          'ISATAP Solicitation Interval', { unit: 'sec', dflt: 10, useDefault: true }), sig: 'rs:' + isa.solicitationInterval }),
      settingRow('rob', 'ISATAP robustness', 'How many times a solicitation is sent before the tunnel gives up on a router.',
        { cellNode: numberSet(isa.robustness, 1, 20, (n, btn) => v6cWrite(btn, s, 'tunnel/change', { robustness: n }, 'Set the robustness'),
          'ISATAP Robustness', { dflt: 3, useDefault: true }), sig: 'rob:' + isa.robustness })
    ]);
  }

  // The Create ISATAP Tunnel form, and its Edit: source and router name.
  function v6cTunnelForm(s, d, t) {
    v6cForm(s, t ? 'ISATAP tunnel 1' : 'Create ISATAP Tunnel', 'IPv6 Tunnel', (sec, pane, close) => {
      sec.body.appendChild(field('Tunnel Number', el('span', 'set-value', '1')));
      sec.body.appendChild(field('Tunnel Type', el('span', 'set-value', 'ISATAP')));
      const manual = textInput(t && t.manualAddress ? t.manualAddress : '', '192.168.1.1'); manual.size = 16; manual.setAttribute('aria-label', 'Manual source address');
      const seen = new Set();
      const v4 = [];
      for (const a of ipv4Addresses(s)) if (!seen.has(a.ifIndex)) { seen.add(a.ifIndex); v4.push({ label: l3Iface(s, a.ifIndex).name, value: String(a.ifIndex) }); }
      const iface = selectInput(v4, t && t.sourceIfIndex ? String(t.sourceIfIndex) : (v4[0] ? v4[0].value : ''));
      iface.setAttribute('aria-label', 'Source interface');
      const opts = [{ value: 'auto', label: 'Auto' }, { value: 'manual', label: 'Manual', extra: manual }];
      if (v4.length) opts.push({ value: 'interface', label: 'Interface', extra: iface });
      const src = radioPick(opts, t ? t.source : 'auto', 'Source IPv4 Address');
      sec.body.appendChild(field('Source IPv4 Address', src.node));
      const name = textInput(t && t.routerName && t.routerName !== 'ISATAP' ? t.routerName : '', 'ISATAP'); name.maxLength = 160; name.size = 24;
      name.setAttribute('aria-label', 'ISATAP router name');
      const userName = t && t.routerName && t.routerName !== 'ISATAP';
      const np = radioPick([{ value: 'default', label: 'Use Default' }, { value: 'user', label: 'User Defined', extra: name }], userName ? 'user' : 'default', 'ISATAP Router Name');
      const nf = field('ISATAP Router Name', np.node);
      nf.appendChild(el('span', 'set-hint', '(Default: ISATAP)'));
      sec.body.appendChild(nf);
      v6cApply(sec, (btn) => {
        const b = { source: src.value() };
        if (b.source === 'manual') {
          if (!isIpv4(manual.value.trim())) { toast('Enter the source IPv4 address, such as 192.168.1.1.', 'error'); return; }
          b.address = manual.value.trim();
        }
        if (b.source === 'interface') b.sourceIfIndex = Number(iface.value);
        const rn = np.value() === 'user' ? name.value.trim() : '';
        if (np.value() === 'user' && !rn) { toast('Enter the ISATAP router name, or pick Use Default.', 'error'); return; }
        const steps = [];
        if (t) steps.push(['/api/ipv6-config/tunnel/change', Object.assign({}, b, { routerName: rn })]);
        else {
          steps.push(['/api/ipv6-config/tunnel', b]);
          if (rn) steps.push(['/api/ipv6-config/tunnel/change', { routerName: rn }]);
        }
        panelWriteAll('ipv6cfg', btn, s, steps, t ? 'Change the ISATAP tunnel' : 'Create the ISATAP tunnel', close);
      });
    });
  }

  // ---- Router Advertisement ----

  const V6C_PREF = [{ value: 'low', label: 'Low' }, { value: 'medium', label: 'Medium' }, { value: 'high', label: 'High' }];

  function paintV6RouterAdvert(s, body, p, d) {
    const list = d.routerAdvert || [];
    if (gateMoved(s, p, 'v6ra', [list.length > 0])) return;
    if (!s._ktReconcile) body.appendChild(subHead('Router Advertisement Table', '').node);
    if (!list.length) { v6cEmpty(s, body, 'No interface has IPv6 on. Turn IPv6 on for an interface on the IPv6 Interfaces page.'); return; }
    const pref = (v) => (V6C_PREF.find((x) => x.value === v) || { label: v || '' }).label;
    mountInto(body, s, p, 'v6ra:rows', ['Interface', 'Suppress Router Advertisement', 'Router Preference', 'Advertisement Interval Option', 'Hop Limit',
      'Managed Address Configuration Flag', 'Other Stateful Configuration Flag', 'Neighbor Solicitation Retransmissions Interval (mS)',
      'Maximum Router Advertisement Interval (Sec)', 'Minimum Router Advertisement Interval (Sec)', 'Router Advertisement Lifetime (Sec)', 'Reachable Time (mS)', ''],
    list.map((r) => ({
      key: String(r.ifIndex),
      cells: [{ v: v6cName(s, r.ifIndex) }, { v: v6cYes(r.suppress, 'Yes', 'No') }, { v: pref(r.preference) }, { v: v6cYes(r.intervalOption, 'Enabled', 'Disabled') },
        { v: String(r.hopLimit) }, { v: v6cYes(r.managed, 'True', 'False') }, { v: v6cYes(r.other, 'True', 'False') },
        { v: r.nsInterval ? String(r.nsInterval) : '1000' }, { v: String(r.maxInterval) }, { v: String(r.minInterval) }, { v: String(r.lifetime) }, { v: String(r.reachable) },
        { cellNode: actGroup([actBtn('Edit', () => v6cRaForm(s, r), null, 'Change the router advertisement of this interface')]), sig: 'e:' + JSON.stringify(r) }]
    })));
  }

  function v6cRaForm(s, r) {
    v6cForm(s, 'Router advertisement on ' + v6cName(s, r.ifIndex), 'Router Advertisement', (sec, pane, close) => {
      sec.body.appendChild(field('Interface', el('span', 'set-value', v6cName(s, r.ifIndex))));
      const yn = [{ value: 'true', label: 'Yes' }, { value: 'false', label: 'No' }];
      const tf = [{ value: 'true', label: 'True' }, { value: 'false', label: 'False' }];
      const sup = radioPick(yn, String(!!r.suppress), 'Suppress Router Advertisement');
      sec.body.appendChild(field('Suppress Router Advertisement', sup.node));
      const pref = radioPick(V6C_PREF, r.preference || 'medium', 'Router Preference');
      sec.body.appendChild(field('Router Preference', pref.node));
      const opt = v6cTick(r.intervalOption, 'Include Advertisement Interval Option');
      sec.body.appendChild(field('Include Advertisement Interval Option', opt.node));
      const hop = numberBox(r.hopLimit, 1, 255, 'Hop Limit');
      sec.body.appendChild(numberField('Hop Limit', hop, 64));
      const man = radioPick(tf, String(!!r.managed), 'Managed Address Configuration Flag');
      sec.body.appendChild(field('Managed Address Configuration Flag', man.node));
      const oth = radioPick(tf, String(!!r.other), 'Other Stateful Configuration Flag');
      sec.body.appendChild(field('Other Stateful Configuration Flag', oth.node));
      const ns = v6cPair('Neighbor Solicitation Retransmissions Interval (mS)', 'Use Default', 0, r.nsInterval, 1000, 3600000, 1000);
      sec.body.appendChild(ns.node);
      const max = numberBox(r.maxInterval, 4, 1800, 'Maximum Router Advertisement Interval');
      sec.body.appendChild(numberField('Maximum Router Advertisement Interval (Sec)', max, 600));
      const min = v6cPair('Minimum Router Advertisement Interval (Sec)', 'Use Default', 'default', r.minInterval, 3, 1350, '33% of Maximum Interval');
      sec.body.appendChild(min.node);
      const life = numberBox(r.lifetime, 0, 9000, 'Router Advertisement Lifetime');
      const lf = field('Router Advertisement Lifetime (Sec)', life);
      lf.appendChild(el('span', 'set-hint', '(Range: 0,4 - 9000, Default: 1800)'));
      sec.body.appendChild(lf);
      const reach = v6cPair('Reachable Time (mS)', 'Use Default', 0, r.reachable, 0, 3600000, 0);
      sec.body.appendChild(reach.node);
      v6cApply(sec, (btn) => {
        const whole = (box, lo, hi) => { const n = Number(box.value); return box.value !== '' && Number.isInteger(n) && n >= lo && n <= hi ? n : undefined; };
        const b = { ifIndex: r.ifIndex };
        const put = (k, v, was) => { if (v !== was) b[k] = v; };
        put('suppress', sup.value() === 'true', !!r.suppress);
        put('preference', pref.value(), r.preference);
        put('intervalOption', opt.values().length > 0, !!r.intervalOption);
        const h = whole(hop, 1, 255);
        if (h === undefined) { toast('The hop limit is 1 to 255.', 'error'); return; }
        put('hopLimit', h, r.hopLimit);
        put('managed', man.value() === 'true', !!r.managed);
        put('other', oth.value() === 'true', !!r.other);
        const n = ns.value();
        if (n === undefined) { toast('The neighbor solicitation interval is 1000 to 3600000 mS.', 'error'); return; }
        put('nsInterval', n, r.nsInterval);
        const mx = whole(max, 4, 1800);
        if (mx === undefined) { toast('The maximum interval is 4 to 1800 seconds.', 'error'); return; }
        put('maxInterval', mx, r.maxInterval);
        const mn = min.value();
        if (mn === undefined) { toast('The minimum interval is 3 to 1350 seconds.', 'error'); return; }
        if (mn === 'default') { if (min.user() || mx !== r.maxInterval) b.minInterval = 'default'; } else put('minInterval', mn, r.minInterval);
        const lt = whole(life, 0, 9000);
        if (lt === undefined || (lt > 0 && lt < 4)) { toast('The lifetime is 0, or 4 to 9000 seconds.', 'error'); return; }
        put('lifetime', lt, r.lifetime);
        const rc = reach.value();
        if (rc === undefined) { toast('The reachable time is 0 to 3600000 mS.', 'error'); return; }
        put('reachable', rc, r.reachable);
        if (Object.keys(b).length === 1) { close(); return; }
        v6cWrite(btn, s, 'router-advert', b, 'Change the router advertisement', close);
      });
    });
  }

  // ---- IPv6 Prefixes ----

  const V6C_STATUS = [{ value: 'onlink', label: 'Onlink' }, { value: 'no-onlink', label: 'No-Onlink' }, { value: 'offlink', label: 'Offlink' }];
  const v6cLife = (n) => (n === V6C_INFINITE ? 'Infinite' : String(n));

  function paintV6Prefixes(s, body, p, d) {
    const list = d.prefixes || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Prefix Table', '', s.target ? [headBtn('+ Add', () => v6cPrefixForm(s, d, null), 'Add a prefix to advertise')] : []).node);
    }
    if (gateMoved(s, p, 'v6prefix', [list.length > 0])) return;
    if (!list.length) { v6cEmpty(s, body, 'No interface has IPv6 on, so there is no prefix to advertise.'); return; }
    mountInto(body, s, p, 'v6prefix:rows', ['Interface', 'IPv6 Prefix', 'Prefix Length', 'Prefix Advertisement', 'Valid Lifetime (Sec)', 'Preferred Lifetime (Sec)',
      'Auto Configuration', 'Prefix Status', ''], list.map((x) => ({
      key: x.key,
      cells: [{ v: v6cName(s, x.ifIndex) }, { v: x.isDefault ? 'Default' : x.prefix, mono: !x.isDefault }, { v: x.isDefault ? 'N/A' : String(x.length) },
        { v: v6cYes(x.advertise, 'Enabled', 'Disabled') }, { v: v6cLife(x.valid) }, { v: v6cLife(x.preferred) }, { v: v6cYes(x.autoconfig, 'Enable', 'Disable') },
        { v: (V6C_STATUS.find((o) => o.value === x.status) || { label: x.status || '' }).label },
        { cellNode: actGroup([actBtn('Edit', () => v6cPrefixForm(s, d, x), null, 'Change this prefix'),
          x.isDefault ? null : actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'prefix/delete', { ifIndex: x.ifIndex, prefix: x.prefix, length: x.length },
            'Delete the prefix'), 'danger', 'Delete this prefix', { confirmText: 'Tap again to delete' })]), sig: 'a:' + JSON.stringify(x) }]
    })));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub set-foot', 'The Default row is what each interface advertises for its own addresses’ prefixes; it can be changed but not deleted.'));
  }

  function v6cPrefixForm(s, d, x) {
    v6cForm(s, x ? 'IPv6 prefix on ' + v6cName(s, x.ifIndex) : 'Add IPv6 prefix', 'IPv6 Prefixes', (sec, pane, close) => {
      const ifs = v6cIfaces(s, d, false);
      const iface = selectInput(ifs, x ? String(x.ifIndex) : (ifs[0] ? ifs[0].value : ''));
      if (x) iface.disabled = true;
      sec.body.appendChild(field('Interface', iface));
      const addr = textInput(x ? (x.isDefault ? 'Default' : x.prefix) : '', '2001:db8:1::'); addr.size = 30; addr.maxLength = 45;
      const len = numberBox(x && !x.isDefault ? x.length : 64, 0, 128, 'Prefix Length');
      if (x) { addr.disabled = true; len.disabled = true; }
      sec.body.appendChild(field('Prefix Address', addr));
      sec.body.appendChild(field('Prefix Length', len));
      const adv = v6cTick(x ? x.advertise : true, 'Prefix Advertisement');
      sec.body.appendChild(field('Prefix Advertisement', adv.node));
      const valid = v6cPair('Valid Lifetime (Sec)', 'Infinite', 'infinite', x ? (x.valid === V6C_INFINITE ? 'infinite' : x.valid) : 2592000, 1, 4294967294);
      sec.body.appendChild(valid.node);
      const pref = v6cPair('Preferred Lifetime (Sec)', 'Infinite', 'infinite', x ? (x.preferred === V6C_INFINITE ? 'infinite' : x.preferred) : 604800, 1, 4294967294);
      sec.body.appendChild(pref.node);
      const auto = v6cTick(x ? x.autoconfig : true, 'Auto Configuration');
      sec.body.appendChild(field('Auto Configuration', auto.node));
      const st = radioPick(V6C_STATUS, x ? x.status : 'onlink', 'Prefix Status');
      sec.body.appendChild(field('Prefix Status', st.node));
      v6cApply(sec, (btn) => {
        const vl = valid.value(), pl = pref.value();
        if (vl === undefined || pl === undefined) { toast('A lifetime is Infinite or 1 to 4294967294 seconds.', 'error'); return; }
        if (vl !== 'infinite' && (pl === 'infinite' || pl > vl)) { toast('The preferred lifetime cannot be longer than the valid lifetime.', 'error'); return; }
        const b = { ifIndex: Number(iface.value), advertise: adv.values().length > 0, valid: vl, preferred: pl, autoconfig: auto.values().length > 0, status: st.value() };
        if (x && x.isDefault) b.isDefault = true;
        else { b.prefix = x ? x.prefix : addr.value.trim(); b.length = x ? x.length : Number(len.value); }
        if (!b.isDefault && !b.prefix) { toast('Enter the prefix address, such as 2001:db8:1::.', 'error'); return; }
        v6cWrite(btn, s, x ? 'prefix/change' : 'prefix', b, x ? 'Change the prefix' : 'Add the prefix', close);
      });
    });
  }

  // ---- IPv6 Default Router List ----

  function paintV6DefaultRouters(s, body, p, d) {
    const list = d.defaultRouters || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('IPv6 Default Router Table', '', s.target ? [headBtn('+ Add', () => v6cDefaultRouterForm(s, d), 'Add a default router')] : []).node);
    }
    if (gateMoved(s, p, 'v6defrtr', [list.length > 0])) return;
    if (!list.length) { v6cEmpty(s, body, 'No default router yet. The switch also learns them from router advertisements; those show here as Dynamic.'); return; }
    mountInto(body, s, p, 'v6defrtr:rows', ['Outgoing Interface', 'Default Router IPv6 Address', 'Type', 'Metric', ''], list.map((r) => ({
      key: r.key,
      cells: [{ v: r.ifIndex ? v6cName(s, r.ifIndex) : 'Auto' }, { v: r.address, mono: true }, { v: r.type === 'dynamic' ? 'Dynamic' : 'Static' }, { v: r.metric == null ? '' : String(r.metric) },
        { cellNode: r.type === 'dynamic' ? el('span') : actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'default-router/delete', { key: r.key },
          'Delete the default router'), 'danger', 'Delete this default router', { confirmText: 'Tap again to delete' })]), sig: 'd:' + r.type }]
    })));
  }

  function v6cDefaultRouterForm(s, d) {
    v6cForm(s, 'Add default router', 'IPv6 Default Router List', (sec, pane, close) => {
      const type = radioPick([{ value: 'global', label: 'Global' }, { value: 'link', label: 'Link Local' }], 'global', 'Next Hop Type');
      sec.body.appendChild(field('Next Hop Type', type.node));
      const ifs = v6cIfaces(s, d, true);
      const iface = selectInput([{ label: 'Auto', value: '0' }].concat(ifs), '0');
      sec.body.appendChild(field('Outgoing Interface', iface));
      const addr = textInput('', '2001:db8::1'); addr.size = 30; addr.maxLength = 45;
      sec.body.appendChild(field('Default Router IPv6 Address', addr));
      const metric = numberBox(1, 1, 65535, 'Metric');
      sec.body.appendChild(numberField('Metric', metric, 1));
      type.onChange(() => {
        const link = type.value() === 'link';
        iface.options[0].disabled = link;
        if (link && iface.value === '0' && ifs[0]) iface.value = ifs[0].value;
        addr.placeholder = link ? 'fe80::1' : '2001:db8::1';
      });
      v6cApply(sec, (btn) => {
        const m = Number(metric.value);
        if (!Number.isInteger(m) || m < 1 || m > 65535) { toast('The metric is 1 to 65535.', 'error'); return; }
        if (!addr.value.trim()) { toast('Enter the default router’s IPv6 address.', 'error'); return; }
        v6cWrite(btn, s, 'default-router', { ifIndex: Number(iface.value), address: addr.value.trim(), metric: m }, 'Add the default router', close);
      });
    });
  }

  // ---- IPv6 Neighbors ----

  const V6C_CLEAR = [{ value: 'static', label: 'Static Only' }, { value: 'dynamic', label: 'Dynamic Only' }, { value: 'all', label: 'All Dynamic & Static' }];

  function paintV6Neighbors(s, body, p, d) {
    const list = d.neighbors || [];
    if (!s._ktReconcile) {
      const wrap = el('span', 'set-ctl');
      const pick = choicePick(V6C_CLEAR, 'dynamic', 'Clear Table');
      const btn = el('button', 'btn head-btn', 'Clear');
      btn.type = 'button';
      btn.dataset.restLabel = 'Clear';
      withConfirm(btn, () => v6cWrite(btn, s, 'neighbor/clear', { scope: pick.value() }, 'Clear the neighbor table'),
        { label: 'Clear', danger: true, confirmText: 'Tap again to clear' });
      wrap.appendChild(pick.node);
      wrap.appendChild(btn);
      mountSettings(body, s, p, 'v6nbr:clear', [settingRow('clear', 'Clear table', 'Removes neighbors from the table: the ones added by hand, the ones the switch learnt, or both.',
        { cellNode: wrap, sig: 'clear' })]);
      body.appendChild(subHead('IPv6 Neighbor Table', '', s.target ? [headBtn('+ Add', () => v6cNeighborForm(s, d), 'Add a static neighbor')] : []).node);
    }
    if (gateMoved(s, p, 'v6nbr', [list.length > 0])) return;
    if (!list.length) { v6cEmpty(s, body, 'No IPv6 neighbors yet.'); return; }
    const word = (t) => sentenceCase(String(t || ''));
    mountInto(body, s, p, 'v6nbr:rows', ['Interface', 'IPv6 Address', 'MAC Address', 'Type', 'State', 'Router', ''], list.map((n) => ({
      key: n.key,
      cells: [{ v: v6cName(s, n.ifIndex) }, { v: n.address, mono: true }, { v: n.mac || '', mono: true }, { v: word(n.type) }, { v: word(n.state) }, { v: v6cYes(n.router, 'Yes', 'No') },
        { cellNode: n.type === 'static' ? actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'neighbor/delete', { key: n.key }, 'Delete the neighbor'),
          'danger', 'Delete this neighbor', { confirmText: 'Tap again to delete' })]) : el('span'), sig: 't:' + n.type }]
    })));
  }

  function v6cNeighborForm(s, d) {
    v6cForm(s, 'Add IPv6 neighbor', 'IPv6 Neighbors', (sec, pane, close) => {
      const ifs = v6cIfaces(s, d, false);
      const iface = selectInput(ifs, ifs[0] ? ifs[0].value : '');
      sec.body.appendChild(field('Interface', iface));
      const addr = textInput('', 'fe80::2'); addr.size = 30; addr.maxLength = 45;
      sec.body.appendChild(field('IPv6 Address', addr));
      const mac = textInput('', '00:11:22:33:44:55'); mac.size = 20; mac.maxLength = 17;
      sec.body.appendChild(field('MAC Address', mac));
      v6cApply(sec, (btn) => {
        if (!iface.value) { toast('Turn IPv6 on for an interface first, on the IPv6 Interfaces page.', 'error'); return; }
        if (!addr.value.trim() || !mac.value.trim()) { toast('Enter the neighbor’s IPv6 address and MAC address.', 'error'); return; }
        v6cWrite(btn, s, 'neighbor', { ifIndex: Number(iface.value), address: addr.value.trim(), mac: mac.value.trim() }, 'Add the neighbor', close);
      });
    });
  }

  // ---- IPv6 Prefix List ----

  function paintV6PrefixLists(s, body, p, d) {
    const lists = d.prefixLists || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('IPv6 Prefix List Table', '', s.target ? [headBtn('+ Add', () => v6cPrefixListForm(s, d, null, null), 'Add a rule or a description')] : []).node);
    }
    const rows = [];
    for (const l of lists) {
      if (l.description) rows.push({ list: l, desc: true, seq: l.descriptionSeq });
      for (const r of l.rules || []) rows.push({ list: l, rule: r, seq: r.seq });
    }
    if (gateMoved(s, p, 'v6preflist', [rows.length > 0])) return;
    if (!rows.length) { v6cEmpty(s, body, 'No IPv6 prefix lists yet. Route maps and routing filters pick prefixes with them.'); return; }
    const lim = (n) => (n ? String(n) : 'No Limit');
    mountInto(body, s, p, 'v6preflist:rows', ['List Name', 'Sequence Number', 'Rule Type', 'IPv6 Prefix/Description', 'Prefix Length', 'Greater Than', 'Lower Than', ''], rows.map((x) => {
      const name = x.list.name;
      if (x.desc) {
        return { key: name + ':d', cells: [{ v: name }, { v: String(x.seq || '') }, { v: 'Description' }, { v: x.list.description }, { v: '' }, { v: '' }, { v: '' },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'prefix-list/description', { name, description: '' }, 'Delete the description'),
            'danger', 'Delete this description', { confirmText: 'Tap again to delete' })]), sig: 'd' }] };
      }
      const r = x.rule;
      return { key: name + ':' + r.seq, cells: [{ v: name }, { v: String(r.seq) }, { v: r.action === 'permit' ? 'Permit' : 'Deny' }, { v: r.prefix, mono: true }, { v: String(r.length) },
        { v: lim(r.ge) }, { v: lim(r.le) },
        { cellNode: actGroup([actBtn('Edit', () => v6cPrefixListForm(s, d, x.list, r), null, 'Change this rule'),
          actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'prefix-list/delete', { name, seq: r.seq }, 'Delete the rule'),
            'danger', 'Delete this rule', { confirmText: 'Tap again to delete' })]), sig: 'r:' + JSON.stringify(r) }] };
    }));
  }

  function v6cPrefixListForm(s, d, list, r) {
    const names = (d.prefixLists || []).map((l) => l.name);
    v6cForm(s, r ? 'Rule ' + r.seq + ' of ' + list.name : 'Add to an IPv6 prefix list', 'IPv6 Prefix List', (sec, pane, close) => {
      let name;
      if (r) sec.body.appendChild(field('List Name', el('span', 'set-value', list.name)));
      else { name = v6cListPick(names, null, 'List Name'); sec.body.appendChild(field('List Name', name.node)); }
      const seq = v6cPair('Sequence Number', 'Auto Numbering', 'auto', r ? r.seq : 'auto', 1, 4294967294);
      if (r) seq.node.querySelectorAll('input').forEach((i) => { i.disabled = true; });
      sec.body.appendChild(seq.node);
      const types = [{ value: 'permit', label: 'Permit' }, { value: 'deny', label: 'Deny' }];
      if (!r) types.push({ value: 'description', label: 'Description' });
      const type = radioPick(types, r ? r.action : 'permit', 'Rule Type');
      sec.body.appendChild(field('Rule Type', type.node));
      const prefix = textInput(r ? r.prefix : '', '2001:db8::'); prefix.size = 30; prefix.maxLength = 45;
      const pf = sec.body.appendChild(field('IPv6 Prefix', prefix));
      const len = numberBox(r ? r.length : 32, 0, 128, 'Prefix Length');
      const lf = sec.body.appendChild(numberField('Prefix Length', len));
      const ge = v6cPair('Greater Than', 'No Limit', 0, r ? r.ge : 0, 1, 128);
      const le = v6cPair('Lower Than', 'No Limit', 0, r ? r.le : 0, 1, 128);
      sec.body.appendChild(ge.node);
      sec.body.appendChild(le.node);
      const desc = textInput('', ''); desc.maxLength = 80; desc.size = 30; desc.setAttribute('aria-label', 'Description');
      const df = sec.body.appendChild(field('Description', desc));
      const sync = () => { const dsc = type.value() === 'description'; pf.hidden = dsc; lf.hidden = dsc; ge.node.hidden = dsc; le.node.hidden = dsc; df.hidden = !dsc; seq.node.hidden = dsc; };
      type.onChange(sync);
      v6cApply(sec, (btn) => {
        const nm = r ? list.name : name.value();
        if (!nm) { toast('Pick a list, or type a name for a new one.', 'error'); return; }
        if (type.value() === 'description') {
          v6cWrite(btn, s, 'prefix-list/description', { name: nm, description: desc.value.trim() }, 'Set the description', close);
          return;
        }
        const sq = seq.value(), g = ge.value(), l = le.value();
        if (sq === undefined) { toast('The sequence number is 1 to 4294967294.', 'error'); return; }
        if (g === undefined || l === undefined) { toast('Greater Than and Lower Than are 1 to 128, or No Limit.', 'error'); return; }
        const n = Number(len.value);
        if (len.value === '' || !Number.isInteger(n) || n < 0 || n > 128) { toast('The prefix length is 0 to 128.', 'error'); return; }
        if (!prefix.value.trim()) { toast('Enter the IPv6 prefix, such as 2001:db8::.', 'error'); return; }
        const b = { name: nm, action: type.value(), prefix: prefix.value.trim(), length: n, ge: g, le: l };
        if (sq !== 'auto') b.seq = sq;
        v6cWrite(btn, s, r ? 'prefix-list/change' : 'prefix-list', b, r ? 'Change the rule' : 'Add the rule', close);
      });
    });
  }

  // ---- IPv6 Access List ----

  function paintV6AccessLists(s, body, p, d) {
    const lists = d.accessLists || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('IPv6 Access List Table', '', s.target ? [headBtn('+ Add', () => v6cAccessListForm(s, d), 'Add a rule')] : []).node);
    }
    const rows = [];
    for (const l of lists) for (const a of l.aces || []) rows.push({ name: l.name, a });
    if (gateMoved(s, p, 'v6acl', [rows.length > 0])) return;
    if (!rows.length) { v6cEmpty(s, body, 'No IPv6 access lists yet. They pick the IPv6 sources other settings allow, such as SNMP or route maps.'); return; }
    mountInto(body, s, p, 'v6acl:rows', ['Access List Name', 'Source IPv6 Address', 'Prefix Length', 'Action', ''], rows.map((x) => ({
      key: x.name + ':' + x.a.ace,
      cells: [{ v: x.name }, { v: x.a.any ? 'Any' : x.a.prefix, mono: !x.a.any }, { v: x.a.any ? '' : String(x.a.length) }, { v: x.a.action === 'permit' ? 'Permit' : 'Deny' },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'access-list/delete', { name: x.name, ace: x.a.ace }, 'Delete the rule'),
          'danger', 'Delete this rule', { confirmText: 'Tap again to delete' })]), sig: 'a:' + JSON.stringify(x.a) }]
    })));
  }

  function v6cAccessListForm(s, d) {
    const names = (d.accessLists || []).map((l) => l.name);
    v6cForm(s, 'Add to an IPv6 access list', 'IPv6 Access List', (sec, pane, close) => {
      const name = v6cListPick(names, null, 'Access List Name');
      sec.body.appendChild(field('Access List Name', name.node));
      const addr = textInput('', '2001:db8::'); addr.size = 30; addr.maxLength = 45; addr.setAttribute('aria-label', 'Source IPv6 address');
      const src = radioPick([{ value: 'any', label: 'Any' }, { value: 'user', label: 'User Defined', extra: addr }], 'any', 'Source IPv6 Address');
      sec.body.appendChild(field('Source IPv6 Address', src.node));
      const len = numberBox(64, 1, 128, 'Prefix length');
      const lf = sec.body.appendChild(numberField('Prefix length', len));
      src.onChange(() => { len.disabled = src.value() === 'any' });
      const act = radioPick([{ value: 'permit', label: 'Permit' }, { value: 'deny', label: 'Deny' }], 'permit', 'Action');
      sec.body.appendChild(field('Action', act.node));
      v6cApply(sec, (btn) => {
        const nm = name.value();
        if (!nm) { toast('Pick a list, or type a name for a new one.', 'error'); return; }
        const b = { name: nm, action: act.value() };
        if (src.value() === 'any') b.any = true;
        else {
          const n = Number(len.value);
          if (!addr.value.trim()) { toast('Enter the source IPv6 address, or pick Any.', 'error'); return; }
          if (!Number.isInteger(n) || n < 1 || n > 128) { toast('The prefix length is 1 to 128.', 'error'); return; }
          b.prefix = addr.value.trim(); b.length = n;
        }
        v6cWrite(btn, s, 'access-list', b, 'Add the rule', close);
      });
    });
  }

  // ---- DHCPv6 Relay ----

  const V6C_ADDR_TYPES = [{ value: 'link', label: 'Link Local' }, { value: 'global', label: 'Global' }, { value: 'multicast', label: 'Multicast' }];

  // The address type, server address and interface fields both relay forms
  // share. value() is { address, outIfIndex } or a message to show.
  function v6cRelayDest(s, d, sec, labels) {
    const type = radioPick(V6C_ADDR_TYPES, 'global', 'IPv6 Address Type');
    const tf = sec.body.appendChild(field('IPv6 Address Type', type.node));
    const addr = textInput('', '2001:db8::547'); addr.size = 30; addr.maxLength = 45;
    const af = sec.body.appendChild(field('DHCPv6 Server IP Address', addr));
    const ifs = v6cIfaces(s, d, false);
    const iface = selectInput(ifs, ifs[0] ? ifs[0].value : '');
    const iff = sec.body.appendChild(field(labels.iface, iface));
    type.onChange(() => {
      const g = type.value() === 'global';
      iface.disabled = g;
      addr.placeholder = g ? '2001:db8::547' : (type.value() === 'link' ? 'fe80::547' : 'ff02::1:2');
    });
    return {
      fields: [tf, af, iff],
      value: () => {
        const a = addr.value.trim();
        if (!a) return 'Enter the DHCPv6 server’s IPv6 address.';
        if (type.value() === 'global') return { address: a };
        if (!iface.value) return 'Turn IPv6 on for an interface first: a link-local or multicast server is reached through one.';
        return { address: a, outIfIndex: Number(iface.value) };
      }
    };
  }

  function paintV6RelayGlobal(s, body, p, d) {
    const list = (d.relay || {}).global || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('DHCPv6 Relay Server Table', '', s.target ? [headBtn('+ Add', () => v6cForm(s, 'Add DHCPv6 relay destination', 'Global Destinations', (sec, pane, close) => {
        const dest = v6cRelayDest(s, d, sec, { iface: 'IPv6 Interface' });
        v6cApply(sec, (btn) => {
          const v = dest.value();
          if (typeof v === 'string') { toast(v, 'error'); return; }
          v6cWrite(btn, s, 'relay/global', v, 'Add the relay destination', close);
        });
      }), 'Add a DHCPv6 server every relaying interface forwards to')] : []).node);
    }
    if (gateMoved(s, p, 'v6relayg', [list.length > 0])) return;
    if (!list.length) { v6cEmpty(s, body, 'No global DHCPv6 relay destinations yet. Interfaces set to relay on the Interface Settings page forward to these.'); return; }
    mountInto(body, s, p, 'v6relayg:rows', ['DHCPv6 Server IP Address', 'Destination IPv6 Interface', ''], list.map((r) => ({
      key: r.key,
      cells: [{ v: r.address, mono: true }, { v: r.ifIndex ? v6cName(s, r.ifIndex) : '' },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'relay/global/delete', { key: r.key }, 'Delete the relay destination'),
          'danger', 'Delete this destination', { confirmText: 'Tap again to delete' })]), sig: 'd' }]
    })));
  }

  function paintV6RelayInterfaces(s, body, p, d) {
    const ifs = (d.relay || {}).interfaces || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('DHCPv6 Relay Interface Settings Table', '', s.target ? [headBtn('+ Add', () => v6cRelayIfForm(s, d), 'Relay DHCPv6 on an interface')] : []).node);
    }
    const rows = [];
    for (const x of ifs) {
      if (!(x.destinations || []).length) rows.push({ x, dst: null });
      for (const dst of x.destinations || []) rows.push({ x, dst });
    }
    if (gateMoved(s, p, 'v6relayif', [rows.length > 0])) return;
    if (!rows.length) { v6cEmpty(s, body, 'No interface relays DHCPv6 yet.'); return; }
    mountInto(body, s, p, 'v6relayif:rows', ['Interface', 'DHCPv6 Server IP Address', 'Destination IPv6 Interface', ''], rows.map(({ x, dst }) => ({
      key: dst ? dst.key : String(x.ifIndex),
      cells: [{ v: v6cName(s, x.ifIndex) }, { v: dst ? dst.address : 'Global destinations only', mono: !!dst }, { v: dst && dst.ifIndex ? v6cName(s, dst.ifIndex) : '' },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => v6cWrite(e.currentTarget, s, 'relay/interface/delete', dst ? { key: x.ifIndex + '.' + dst.key } : { ifIndex: x.ifIndex },
          'Delete the relay setting'), 'danger', dst ? 'Delete this destination' : 'Stop relaying on this interface', { confirmText: 'Tap again to delete' })]), sig: 'd' }]
    })));
  }

  function v6cRelayIfForm(s, d) {
    v6cForm(s, 'Relay DHCPv6 on an interface', 'Interface Settings', (sec, pane, close) => {
      const ifs = v6cIfaces(s, d, true);
      const src = selectInput(ifs, ifs[0] ? ifs[0].value : '');
      sec.body.appendChild(field('Source Interface', src));
      const only = v6cTick(false, 'Use Global Destinations Only');
      sec.body.appendChild(field('Use Global Destinations Only', only.node));
      const dest = v6cRelayDest(s, d, sec, { iface: 'Destination IPv6 Interface' });
      only.node.addEventListener('change', () => { const on = only.values().length > 0; for (const f of dest.fields) f.hidden = on; });
      v6cApply(sec, (btn) => {
        if (!src.value) { toast('Turn IPv6 on for an interface first, on the IPv6 Interfaces page.', 'error'); return; }
        const b = { ifIndex: Number(src.value) };
        if (only.values().length) b.globalOnly = true;
        else {
          const v = dest.value();
          if (typeof v === 'string') { toast(v, 'error'); return; }
          Object.assign(b, v);
        }
        v6cWrite(btn, s, 'relay/interface', b, 'Relay DHCPv6 on the interface', close);
      });
    });
  }
