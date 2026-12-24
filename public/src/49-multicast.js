  // =================================================================
  // 49-multicast.js: the switch's Multicast pages that sit beside IGMP and
  // MLD Snooping: Properties, Multicast Router Port, Forward All and
  // Unregistered Multicast (the bridge's), and IGMP and MLD Interface
  // Settings and Proxy (the multicast router's). All draw from the
  // `mcastcfg` reader (/api/multicast/status) and write through
  // /api/multicast/* (go/internal/reads/multicast_write.go,
  // multicast_router_write.go).
  // =================================================================

  // s._mcast = { data, ... }
  // data = { bridgeFiltering, unregFiltering: [ifIndex],
  //   vlans: [{ vlan, ipv4: { forwarding, routerLearned,
  //     routerStatic, routerForbidden }, ipv6: { ... },
  //     forwardAll: { static, forbidden } }],
  //   igmp: { proxyRouting, routerMode, defaults: {...},
  //     interfaces: [{ ifIndex, version, robustness, queryInterval,
  //       maxResponse, lastMemberInterval }],
  //     ttlThresholds: [{ ifIndex, ttlThreshold }],
  //     proxies: [{ upstream, downstream, protection }],
  //     downstreamProtection, ssm: 'off' | 'default' | 'list',
  //     ssmAccessList, accessLists: [name],
  //     routes: [{ group, source, incoming, outgoing: [ifIndex], since,
  //       expirySec }] }, mld: { ... } }

  const MC_PAGES = ['mcprops', 'mcrouter', 'mcfwdall', 'mcunreg', 'igmpif', 'mldif', 'igmpproxy', 'mldproxy'];
  for (const k of MC_PAGES) { SHARES_READER[k] = ['mcastcfg']; KEYED_PANELS.add(k); }

  // The forwarding methods, in the switch's order and words.
  const MC_FORWARDING = [['mac-group', 'MAC Group Address'], ['ip-group', 'IP Group Address'], ['ip-src-group', 'Source Specific IP Group Address']];
  const mcForwardingWord = (m) => (MC_FORWARDING.find((x) => x[0] === m) || [m, m == null ? 'Not reported' : m])[1];
  const MC_FAMILIES = [['ipv4', 'Version 4'], ['ipv6', 'Version 6']];

  function mcastReady(s, body, p, what) {
    if (!s._ktReconcile) clear(body);
    return readerReady(s, body, p, 'mcastcfg', what);
  }

  // A note where a page's settings wait on Bridge Multicast Filtering.
  function mcFilteringNote(body, d) {
    if (d.bridgeFiltering === false) {
      body.appendChild(el('div', 'card-sub', 'Bridge Multicast Filtering is off (Multicast, Properties). These settings take effect once it is on.'));
    }
  }

  // The filter a page keeps (VLAN ID, IP Version): a select drawn on a full
  // paint, its choice kept on the card, a change repainting the card.
  function mcFilter(s, body, p, prop, label, options) {
    if (!options.length) return null;
    if (!options.some((o) => o.value === p[prop])) p[prop] = options[0].value;
    if (!s._ktReconcile) {
      const sel = selectInput(options, p[prop]);
      sel.setAttribute('aria-label', label);
      sel.addEventListener('change', () => { p[prop] = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field(label, sel));
    }
    return p[prop];
  }
  const mcVlanOptions = (d) => (d.vlans || []).map((v) => ({ value: String(v.vlan), label: String(v.vlan) }));

  // ---- Properties ----

  function mcForwardingTab(s, v) {
    return { label: 'Properties', fill: (pane) => {
      const sec = formSection('VLAN ' + v.vlan);
      const picks = {};
      for (const [fam, word] of [['ipv6', 'IPv6'], ['ipv4', 'IPv4']]) {
        const cur = (v[fam] || {}).forwarding || 'mac-group';
        picks[fam] = { cur, pick: choicePick(MC_FORWARDING.map(([value, label]) => ({ value, label })), cur, 'Forwarding Method for ' + word) };
        sec.body.appendChild(field('Forwarding Method for ' + word, picks[fam].pick.node));
      }
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const steps = [];
        for (const fam of ['ipv6', 'ipv4']) {
          const want = picks[fam].pick.value();
          if (want !== picks[fam].cur) steps.push(['/api/multicast/forwarding', { vlan: v.vlan, family: fam, method: want }]);
        }
        if (!steps.length) { closePopoutOf(pane)(); return; }
        panelWriteAll('mcastcfg', e.currentTarget, s, steps, 'Change the forwarding method of VLAN ' + v.vlan, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'MAC Group Address forwards by the multicast MAC address alone. IP Group Address forwards by the group’s IP address; Source Specific IP Group Address by the group and its sender too, for IGMPv3 and MLDv2.'));
    } };
  }

  function paintMcPropsPanel(s, body, p) {
    const d = mcastReady(s, body, p, 'the multicast properties');
    if (!d) return;
    const on = d.bridgeFiltering;
    mountSettings(body, s, p, 'mcprops:global', [
      settingRow('bridge', 'Bridge Multicast Filtering Status', 'Sends multicast only to the ports that asked for it, by the forwarding method each VLAN uses. Off, multicast goes to every port of its VLAN.',
        toggleCell(on, (btn) => panelWrite('mcastcfg', btn, s, '/api/multicast/bridge-filtering', { enabled: !on }, on ? 'Turn off bridge multicast filtering' : 'Turn on bridge multicast filtering'),
          { label: 'Bridge Multicast Filtering Status', danger: true, confirmText: 'Tap again to turn filtering off', explain: 'Multicast floods every port of its VLAN again.' }))
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('Forwarding Method', 'How each VLAN tells multicast streams apart.').node);
    mountInto(body, s, p, 'mcprops:vlans', ['VLAN ID', 'Forwarding Method for IPv6', 'Forwarding Method for IPv4', ''], (d.vlans || []).map((v) => ({
      key: 'fv:' + v.vlan,
      cells: [{ v: String(v.vlan) }, { v: mcForwardingWord((v.ipv6 || {}).forwarding) }, { v: mcForwardingWord((v.ipv4 || {}).forwarding) },
        { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'VLAN ' + v.vlan + ' · forwarding method', [mcForwardingTab(s, v)], []), null,
          'Change how VLAN ' + v.vlan + ' forwards multicast')]), sig: 'fv:' + JSON.stringify([(v.ipv6 || {}).forwarding, (v.ipv4 || {}).forwarding]) }]
    })));
  }

  // ---- Multicast Router Port, Forward All, Unregistered Multicast ----

  // One port's row: its name, its state and the choice that changes it.
  function mcPortRows(s, ports, stateOf, choices, write, what) {
    return ports.map((x) => {
      const ifx = Number(x.value);
      const st = stateOf(ifx);
      const cur = st.choice;
      return {
        key: 'p:' + ifx,
        cells: [{ v: x.label }, { v: st.words, pill: st.pill },
          { cellNode: choiceSet(choices.map(([value, label]) => ({ value, label })), cur, (v, btn) => write(btn, ifx, v), what + ' on ' + x.label), sig: 'c:' + cur }]
      };
    });
  }
  const mcHas = (list, ifx) => (list || []).indexOf(ifx) >= 0;

  function paintMcRouterPanel(s, body, p) {
    const d = mcastReady(s, body, p, 'the multicast router ports');
    if (!d) return;
    if (!s._ktReconcile) mcFilteringNote(body, d);
    const vlan = mcFilter(s, body, p, '_mcVlan', 'VLAN ID', mcVlanOptions(d));
    const fam = mcFilter(s, body, p, '_mcFam', 'IP Version', MC_FAMILIES.map(([value, label]) => ({ value, label })));
    if (vlan == null) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reported no VLANs.')); return; }
    const row = ((d.vlans || []).find((v) => String(v.vlan) === vlan) || {})[fam] || {};
    const stateOf = (ifx) => {
      if (mcHas(row.routerStatic, ifx)) return { choice: 'static', words: 'Static', pill: 'ok' };
      if (mcHas(row.routerForbidden, ifx)) return { choice: 'forbidden', words: 'Forbidden', pill: 'warn' };
      if (mcHas(row.routerLearned, ifx)) return { choice: 'none', words: 'Dynamic', pill: 'ok' };
      return { choice: 'none', words: 'None', pill: 'idle' };
    };
    const write = (btn, ifx, state) => panelWrite('mcastcfg', btn, s, '/api/multicast/router-port', { vlan: Number(vlan), family: fam, ifIndex: ifx, state },
      'Change the multicast router port ' + portNameOf(s, ifx));
    mountInto(body, s, p, 'mcrouter:' + vlan + ':' + fam, ['Interface', 'Status', ''],
      mcPortRows(s, vgInterfaces(s), stateOf, [['static', 'Static'], ['forbidden', 'Forbidden'], ['none', 'None']], write, 'Multicast router port'));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'A multicast router port gets every multicast stream of its VLAN. Static makes the port one; Forbidden keeps it from becoming one; Dynamic means the switch learned a router there.'));
  }

  function paintMcFwdAllPanel(s, body, p) {
    const d = mcastReady(s, body, p, 'the Forward All ports');
    if (!d) return;
    if (!s._ktReconcile) mcFilteringNote(body, d);
    const vlan = mcFilter(s, body, p, '_mcVlan', 'VLAN ID', mcVlanOptions(d));
    if (vlan == null) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reported no VLANs.')); return; }
    const fa = ((d.vlans || []).find((v) => String(v.vlan) === vlan) || {}).forwardAll || {};
    const stateOf = (ifx) => {
      if (mcHas(fa.static, ifx)) return { choice: 'static', words: 'Static', pill: 'ok' };
      if (mcHas(fa.forbidden, ifx)) return { choice: 'forbidden', words: 'Forbidden', pill: 'warn' };
      return { choice: 'none', words: 'None', pill: 'idle' };
    };
    const write = (btn, ifx, state) => panelWrite('mcastcfg', btn, s, '/api/multicast/forward-all', { vlan: Number(vlan), ifIndex: ifx, state },
      'Change Forward All on ' + portNameOf(s, ifx));
    mountInto(body, s, p, 'mcfwdall:' + vlan, ['Interface', 'Status', ''],
      mcPortRows(s, vgInterfaces(s), stateOf, [['static', 'Static'], ['forbidden', 'Forbidden'], ['none', 'None']], write, 'Forward All'));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'A Static port gets every multicast stream of the VLAN, as if it had joined them all. Forbidden keeps it from getting them that way.'));
  }

  function paintMcUnregPanel(s, body, p) {
    const d = mcastReady(s, body, p, 'the unregistered multicast settings');
    if (!d) return;
    const stateOf = (ifx) => (mcHas(d.unregFiltering, ifx) ? { choice: 'filtering', words: 'Filtering', pill: 'warn' } : { choice: 'forwarding', words: 'Forwarding', pill: 'idle' });
    const write = (btn, ifx, mode) => panelWrite('mcastcfg', btn, s, '/api/multicast/unregistered', { ifIndex: ifx, mode },
      'Change unregistered multicast on ' + portNameOf(s, ifx));
    mountInto(body, s, p, 'mcunreg', ['Interface', 'Unregistered Multicast', ''],
      mcPortRows(s, vgInterfaces(s), stateOf, [['forwarding', 'Forwarding'], ['filtering', 'Filtering']], write, 'Unregistered multicast'));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Unregistered multicast is a stream no port on the switch has asked for. Forwarding sends it out of the port; Filtering keeps it off.'));
  }

  // ---- IGMP and MLD Interface Settings ----

  // The protocol's words, for the IGMP and MLD twins of a page.
  const MC_PROTO = {
    igmp: { name: 'IGMP', ip: 'IPv4', versions: ['v1', 'v2', 'v3'] },
    mld: { name: 'MLD', ip: 'IPv6', versions: ['v1', 'v2'] }
  };
  // The settings of the Edit dialog, in the GUI's order, with its ranges.
  const MC_IF_FIELDS = [
    ['robustness', 'Query Robustness', 1, 7, ''],
    ['queryInterval', 'Query Interval', 30, 18000, 'sec'],
    ['maxResponse', 'Query Max Response Interval', 5, 20, 'sec'],
    ['lastMemberInterval', 'Last Member Query Interval', 100, 25500, 'mS', 100],
    ['ttlThreshold', 'Multicast TTL Threshold', 0, 256, 'Hops']
  ];
  // An interface's settings: its row on the switch, or the defaults. The TTL
  // threshold is a table of its own with a row for every interface.
  const mcIfSettings = (fd, ifx) => {
    const own = (fd.interfaces || []).find((x) => x.ifIndex === ifx) || Object.assign({ isDefault: true }, fd.defaults || {});
    const ttl = (fd.ttlThresholds || []).find((x) => x.ifIndex === ifx);
    return Object.assign({}, own, { ttlThreshold: ttl ? ttl.ttlThreshold : null });
  };

  function mcInterfaceTab(s, fam, ifx, cur) {
    const pr = MC_PROTO[fam];
    return { label: pr.name + ' Settings', fill: (pane) => {
      const sec = formSection(mcIfName(s, ifx));
      const ver = choicePick(pr.versions.map((v, i) => ({ value: String(i + 1), label: v })), String(cur.version), 'Router ' + pr.name + ' Version');
      sec.body.appendChild(field('Router ' + pr.name + ' Version', ver.node));
      const ins = {};
      for (const [k, label, lo, hi, unit, step] of MC_IF_FIELDS) {
        if (k === 'ttlThreshold' && cur[k] == null) continue; // the switch did not report it
        const i = el('input'); i.type = 'number'; i.min = String(lo); i.max = String(hi); i.step = String(step || 1);
        i.value = cur[k] == null ? '' : String(cur[k]);
        i.setAttribute('aria-label', label);
        const def = ((((s._mcast || {}).data || {})[fam] || {}).defaults || {})[k];
        const f = field(label + (unit ? ' (' + unit + ')' : ''), i);
        f.appendChild(el('div', 'card-sub', 'Range: ' + lo + ' to ' + hi + (step ? ', in multiples of ' + step : '') + (def != null ? '. Default: ' + def + '.' : '.')));
        sec.body.appendChild(f);
        ins[k] = i;
      }
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { family: fam, ifIndex: ifx };
        if (Number(ver.value()) !== cur.version) body.version = Number(ver.value());
        for (const [k] of MC_IF_FIELDS.filter((f) => ins[f[0]])) {
          const v = ins[k].value.trim();
          if (v !== '' && Number(v) !== cur[k]) body[k] = Number(v);
        }
        if (Object.keys(body).length === 2) { closePopoutOf(pane)(); return; }
        panelWrite('mcastcfg', e.currentTarget, s, '/api/multicast/interface', body, 'Change the ' + pr.name + ' settings of ' + mcIfName(s, ifx), closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'These settings apply when the switch is the ' + pr.name + ' querier or proxy on the interface. Multicast with a TTL below the Multicast TTL Threshold is not forwarded out of it: 0 forwards everything, 256 nothing.'));
    } };
  }

  function paintMcInterfacePanel(s, body, p, fam) {
    const pr = MC_PROTO[fam];
    const d = mcastReady(s, body, p, 'the ' + pr.name + ' interface settings');
    if (!d) return;
    const fd = d[fam] || {};
    // Two pages of the switch's: Interface Settings has the ports and LAGs,
    // VLAN Settings the VLANs (interface number 99999 + the VLAN ID).
    const vlans = (pageSpecOf(s, p.key) || {}).view === 'vlan';
    const kind = vlans ? 'vlan' : 'port';
    if (!s._ktReconcile) body.appendChild(subHead(pr.name + ' Settings Table', '').node);
    const list = vlans ? (d.vlans || []).map((v) => ({ value: String(99999 + v.vlan), label: 'VLAN ' + v.vlan })) : vgInterfaces(s);
    mountInto(body, s, p, fam + 'if:' + kind, ['Interface Name', 'Router ' + pr.name + ' Version', 'Query Robustness', 'Query Interval (sec)',
      'Query Max Response Interval (sec)', 'Last Member Query Interval (msec)', 'Multicast TTL Threshold', ''], list.map((x) => {
      const ifx = Number(x.value);
      const c = mcIfSettings(fd, ifx);
      const num = (v) => (v == null ? '' : String(v));
      return {
        key: fam + ':' + ifx,
        cells: [{ v: x.label }, { v: c.version ? pr.versions[c.version - 1] || ('version ' + c.version) : '' }, { v: num(c.robustness) }, { v: num(c.queryInterval) },
          { v: num(c.maxResponse) }, { v: num(c.lastMemberInterval) }, { v: c.ttlThreshold == null ? 'Not reported' : num(c.ttlThreshold) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, x.label + ' · ' + pr.name, [mcInterfaceTab(s, fam, ifx, c)], []), null,
            'Change the ' + pr.name + ' settings of ' + x.label)]), sig: fam + 'if:' + JSON.stringify(c) }]
      };
    }), { editMany: (keys) => {
      const rows = rowsOf(list, keys, (x) => fam + ':' + Number(x.value)).map((x) => ({ label: x.label, cur: mcIfSettings(fd, Number(x.value)), ifIndex: Number(x.value) }));
      editSeveral(s, 'mcastcfg', 'Edit ' + pr.name + ' ' + (vlans ? 'VLAN' : 'Interface') + ' Settings', vlans ? 'VLAN ID' : 'Interface Name', rows.map((r) => r.label), [
        { id: 'version', label: 'Router ' + pr.name + ' Version', opts: pr.versions.map((v, i) => ({ value: String(i + 1), label: v })) }]
        .concat(MC_IF_FIELDS.map(([id, label, min, max, unit, step]) => ({ id, label: label + (unit ? ' (' + unit + ')' : ''), min, max, step, dflt: (fd.defaults || {})[id] }))),
      (want) => rows.map((r) => [r, Object.fromEntries(Object.entries(want).filter(([k, v]) => Number(v) !== r.cur[k]).map(([k, v]) => [k, Number(v)]))])
        .filter(([, b]) => Object.keys(b).length).map(([r, b]) => ['/api/multicast/interface', Object.assign({ family: fam, ifIndex: r.ifIndex }, b)]));
    } });
  }

  // ---- IGMP and MLD Proxy ----

  const MC_PROTECTION = [['global', 'Use global'], ['disabled', 'Disable'], ['enabled', 'Enable']];
  // The interfaces a proxy names: ports and LAGs, then the VLANs (whose
  // interface number is 99999 + the VLAN ID on these switches).
  function mcProxyInterfaces(s, d) {
    return vgInterfaces(s).concat((d.vlans || []).map((v) => ({ value: String(99999 + v.vlan), label: 'VLAN ' + v.vlan })));
  }
  const mcIfName = (s, ifx) => (ifx >= 100000 ? 'VLAN ' + (ifx - 99999) : portNameOf(s, ifx));

  function mcProxyTab(s, fam, d) {
    const pr = MC_PROTO[fam];
    return { label: 'Add', fill: (pane) => {
      const sec = formSection(pr.name + ' proxy');
      const opts = mcProxyInterfaces(s, d);
      const up = selectInput(opts, opts.length ? opts[0].value : '');
      up.setAttribute('aria-label', 'Upstream Interface');
      sec.body.appendChild(field('Upstream Interface', up));
      const down = selectInput(opts, opts.length > 1 ? opts[1].value : '');
      down.setAttribute('aria-label', 'Downstream Interface');
      sec.body.appendChild(field('Downstream Interface', down));
      const prot = choicePick(MC_PROTECTION.map(([value, label]) => ({ value, label })), 'global', 'Downstream Protection');
      sec.body.appendChild(field('Downstream Protection', prot.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => panelWrite('mcastcfg', e.currentTarget, s, '/api/multicast/proxy',
        { family: fam, upstream: Number(up.value), downstream: Number(down.value), protection: prot.value() },
        'Add an ' + pr.name + ' proxy downstream interface', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The proxy joins groups on the upstream interface for the hosts it hears on the downstream interface, and forwards their streams down. Downstream Protection drops multicast that hosts send up through a downstream interface.'));
    } };
  }

  // Source Specific Multicast and its access list: on the switch's page an
  // Enable box, then "Default list" or "User defined access list". One value
  // on the switch, so the two rows are one change.
  function mcSsmRows(s, fam, fd) {
    const pr = MC_PROTO[fam];
    const title = 'SSM ' + pr.ip + ' Access List';
    if (fd.ssm == null) return [settingRow('ssm', 'Source Specific Multicast', '', { v: 'Not reported' })];
    const names = (fd.accessLists || []).slice();
    if (fd.ssmAccessList && !names.includes(fd.ssmAccessList)) names.unshift(fd.ssmAccessList);
    const on = enableBox(fd.ssm !== 'off', 'Source Specific Multicast');
    const list = selectInput(names.length ? names.map((n) => ({ value: n, label: n })) : [{ value: '', label: 'No access lists' }], fd.ssmAccessList || '');
    list.setAttribute('aria-label', title);
    const pick = radioPick([{ value: 'default', label: 'Default list' }, { value: 'list', label: 'User defined access list', extra: list }],
      fd.ssm === 'list' ? 'list' : 'default', title);
    const sync = () => {
      for (const r of pick.node.querySelectorAll('input[type=radio]')) r.disabled = !on.on() || (r.value === 'list' && !names.length);
      list.disabled = !on.on() || pick.value() !== 'list' || !names.length;
    };
    pick.onChange(sync);
    on.onChange(sync);
    const was = { ssm: fd.ssm, accessList: fd.ssmAccessList || '' };
    stagedTogether([on.node, pick.node], {
      value: () => ({ ssm: on.on() ? pick.value() : 'off', accessList: on.on() && pick.value() === 'list' ? list.value : '' }),
      send: (v, btn) => panelWrite('mcastcfg', btn, s, '/api/multicast/proxy-global', Object.assign({ family: fam }, v), 'Change Source Specific Multicast'),
      reset: () => { on.set(was.ssm !== 'off'); pick.set(was.ssm === 'list' ? 'list' : 'default'); if (was.accessList) list.value = was.accessList; sync(); }
    });
    const sig = 'ssm:' + JSON.stringify([was, names]);
    return [
      settingRow('ssm', 'Source Specific Multicast', 'Lets hosts join a group from one sender only, for the groups the access list below permits.', { cellNode: on.node, sig }),
      settingRow('ssmacl', title, 'The groups it covers. Default list is the switch’s own; lists of yours are on ' +
        (fam === 'igmp' ? 'IPv4 Configuration > Access List.' : 'IPv6 Configuration > IPv6 Access List.'), { cellNode: pick.node, sig })
    ];
  }

  function paintMcRoutes(s, body, p, fam, fd) {
    const pr = MC_PROTO[fam];
    if (!s._ktReconcile) body.appendChild(subHead(pr.ip + ' MRoute Table', '').node);
    const now = uptimeTicks(s);
    const list = fd.routes || [];
    mountInto(body, s, p, fam + 'proxy:routes', ['Source Address', 'Group Address', 'Incoming Interface', 'Outgoing Interfaces', 'Uptime', 'Expiry Time'], list.map((x) => ({
      key: 'mr:' + x.group + ':' + x.source,
      cells: [{ v: x.source || 'Any', mono: !!x.source }, { v: x.group, mono: true }, { v: x.incoming ? mcIfName(s, x.incoming) : '' },
        { v: (x.outgoing || []).length ? x.outgoing.map((i) => mcIfName(s, i)).join(', ') : 'None' },
        { v: now != null && x.since != null && now >= x.since ? durWords(Math.round((now - x.since) / 100)) : '' },
        { v: x.expirySec == null ? 'Never' : durWords(Math.round(x.expirySec)) }]
    })));
    if (!s._ktReconcile) { p._mrNone = el('div', 'card-sub', 'The switch forwards no ' + pr.ip + ' multicast between interfaces now.'); body.appendChild(p._mrNone); }
    if (p._mrNone) p._mrNone.hidden = list.length > 0;
  }

  function paintMcProxyPanel(s, body, p, fam) {
    const pr = MC_PROTO[fam];
    const d = mcastReady(s, body, p, 'the ' + pr.name + ' proxy');
    if (!d) return;
    const fd = d[fam] || {};
    const on = fd.proxyRouting;
    if (!s._ktReconcile) {
      body.appendChild(el('div', 'card-sub', pr.name + ' Proxy is only operational if ' + pr.ip + ' routing is enabled.'));
      body.appendChild(subHead('Global ' + pr.name + ' Proxy Settings', '').node);
    }
    const what = pr.name + ' Multicast Routing';
    mountSettings(body, s, p, fam + 'proxy:global', [
      settingRow('routing', what, 'Runs the ' + pr.name + ' proxy, which forwards multicast between the upstream and downstream interfaces below.',
        on == null ? { v: 'Not reported' } : toggleCell(on, (btn) => panelWrite('mcastcfg', btn, s, '/api/multicast/proxy-routing', { family: fam, enabled: !on },
          (on ? 'Turn off ' : 'Turn on ') + pr.name + ' multicast routing'),
        { label: what, danger: true, confirmText: 'Tap again to turn the proxy off', explain: 'Hosts behind the downstream interfaces stop getting their streams.' })),
      settingRow('protection', 'Downstream Protection', 'Drops multicast that hosts send up through a downstream interface, for each one below set to Use global.',
        fd.downstreamProtection == null ? { v: 'Not reported' } : toggleCell(fd.downstreamProtection, (btn) => panelWrite('mcastcfg', btn, s, '/api/multicast/proxy-global',
          { family: fam, downstreamProtection: !fd.downstreamProtection }, 'Change downstream protection'), { label: 'Downstream Protection' }))
    ].concat(mcSsmRows(s, fam, fd)));
    const list = fd.proxies || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead(pr.name + ' Proxy Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add ' + pr.name + ' proxy', [mcProxyTab(s, fam, d)], []),
        'Add a downstream interface to the ' + pr.name + ' proxy')] : []).node);
    }
    const protWord = (v) => (MC_PROTECTION.find((x) => x[0] === v) || [v, 'Use global'])[1];
    mountInto(body, s, p, fam + 'proxy:list', ['Upstream Interface', 'Downstream Interface', 'Downstream Protection', ''], list.map((x) => ({
      key: 'px:' + x.downstream,
      cells: [{ v: mcIfName(s, x.upstream) }, { v: mcIfName(s, x.downstream) }, { v: protWord(x.protection) },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('mcastcfg', e.currentTarget, s, '/api/multicast/proxy/delete', { family: fam, downstream: x.downstream },
          'Remove ' + mcIfName(s, x.downstream) + ' from the ' + pr.name + ' proxy'), 'danger', 'Remove this downstream interface', { explain: 'Its hosts stop getting streams through the proxy.' })]),
        sig: 'px:' + JSON.stringify(x) }]
    })));
    if (!s._ktReconcile) { p._pxNone = el('div', 'card-sub', '0 results found.'); body.appendChild(p._pxNone); }
    if (p._pxNone) p._pxNone.hidden = list.length > 0;
    paintMcRoutes(s, body, p, fam, fd);
  }
