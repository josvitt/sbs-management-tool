  // =================================================================
  // 44-fhs.js: IPv6 First Hop Security (Security > IPv6 First Hop
  // Security on the switch), read by the server-side `fhs` reader
  // (go/internal/reads/fhs.go). Four cards on one page, as the switch's own
  // sub-pages group them: the settings of each feature with the VLANs it is
  // on for, the policies and where they are attached, the neighbor binding
  // and prefix tables, and the counters.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2):
  // s._fhs = { data, fetchedAt, loading, liveAt, collected }. The other three
  // cards draw from it through SHARES_READER.

  // The features, by the reader's keys, with the switch's names for them.
  const FHS_FEATURES = [
    { key: 'fhs', title: 'First hop security', short: 'FHS', what: 'Counts and logs IPv6 neighbor discovery and DHCPv6 messages on the VLAN, so the other checks below can act on them.' },
    { key: 'raGuard', title: 'RA guard', short: 'RA guard', what: 'Drops router advertisements from ports that should have no router behind them.' },
    { key: 'dhcpGuard', title: 'DHCPv6 guard', short: 'DHCPv6 guard', what: 'Drops DHCPv6 server replies from ports that should have no DHCPv6 server behind them.' },
    { key: 'ndInspection', title: 'ND inspection', short: 'ND inspection', what: 'Checks neighbor discovery messages before passing them on.' },
    { key: 'binding', title: 'Neighbor binding', short: 'Binding', what: 'Learns which IPv6 address is on which port and MAC, from neighbor discovery and DHCPv6.' },
    { key: 'sourceGuard', title: 'IPv6 source guard', short: 'Source guard', what: 'Drops IPv6 traffic from addresses the neighbor binding table does not hold for that port.' }
  ];
  const FHS_FLAG_OPTS = [{ label: 'Not checked', value: 'off' }, { label: 'Must be off', value: 'must-be-off' }, { label: 'Must be on', value: 'must-be-on' }];
  const FHS_PREF_OPTS = [{ label: 'Not checked', value: 'off' }, { label: 'Low', value: 'low' }, { label: 'Medium', value: 'medium' }, { label: 'High', value: 'high' }];
  const FHS_ADDR_OPTS = [
    { label: 'Autoconfiguration only', value: 'autoconfig' },
    { label: 'Autoconfiguration and manual', value: 'autoconfig-manual' },
    { label: 'DHCPv6 only', value: 'dhcp' },
    { label: 'Autoconfiguration and DHCPv6', value: 'autoconfig-dhcp' },
    { label: 'Autoconfiguration, manual and DHCPv6', value: 'all' }
  ];
  const FHS_SETTING_WORDS = { inherit: 'Switch setting', on: 'On', off: 'Off' };
  const FHS_COUNTER_WORDS = {
    ra: 'Router advertisements', rs: 'Router solicitations', na: 'Neighbor advertisements', ns: 'Neighbor solicitations', redirect: 'Redirects',
    dhcpAdvertise: 'DHCPv6 advertise', dhcpReply: 'DHCPv6 reply', dhcpReconfigure: 'DHCPv6 reconfigure', dhcpRelayReply: 'DHCPv6 relay reply',
    dhcpLeasequeryReply: 'DHCPv6 leasequery reply', dhcpRelease: 'DHCPv6 release', dhcpDecline: 'DHCPv6 decline'
  };
  const FHS_WHY_WORDS = {
    raGuardMessage: 'RA guard: not allowed from this port', raGuardHopLimit: 'RA guard: hop limit', raGuardManagedFlag: 'RA guard: managed flag',
    raGuardOtherFlag: 'RA guard: other flag', raGuardRouterPref: 'RA guard: router preference', raGuardPrefix: 'RA guard: prefix', raGuardSource: 'RA guard: source address',
    ndSourceMac: 'ND inspection: source MAC', ndUnsecure: 'ND inspection: unsecured', ndSecLevel: 'ND inspection: security level',
    dhcpGuardMessage: 'DHCPv6 guard: not allowed from this port', dhcpGuardSource: 'DHCPv6 guard: server address', dhcpGuardPref: 'DHCPv6 guard: preference',
    dhcpGuardAddress: 'DHCPv6 guard: assigned address', sourceGuardNoBinding: 'Source guard: no binding',
    bindingIcmpv6: 'Neighbor binding: ICMPv6', bindingDhcpv6: 'Neighbor binding: DHCPv6'
  };

  const fhsCount = (n) => Number(n || 0).toLocaleString();
  const fhsWhat = (key) => FHS_FEATURES.find((f) => f.key === key).what;

  // One write of switch-wide settings: { 'raGuard.hopLimitMin': 64, ... }.
  const fhsSet = (s, set, label) => (btn) => panelWrite('fhs', btn, s, '/api/fhs/settings', { set }, label);

  /** The VLAN each feature is on for, from the reader: key -> Set of VLAN ids. */
  function fhsOnVlans(d) {
    const out = {};
    for (const f of d.features || []) out[f.key] = new Set(f.vlans || []);
    return out;
  }

  // ---- Settings: the VLANs each feature is on for, and each feature's switch-wide settings ----

  function paintFhsPanel(s, body, p) {
    const d = serverPanelReady(s, body, p, 'fhs', 'IPv6 first hop security settings');
    if (!d) return;
    if (s._ktReconcile && p._fhsSupported !== d.supported) { s._ktStructural = true; return; }
    p._fhsSupported = d.supported;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    const on = fhsOnVlans(d);
    const set = d.settings || {};
    // Hidden until on (A5): a check's switch-wide settings show only while
    // it is on for at least one VLAN; IPv6 source guard works from the
    // neighbor binding table, so it shows those too.
    const used = (k) => !!(on[k] && on[k].size);
    const shown = { fhs: FHS_FEATURES.some((f) => used(f.key)), raGuard: used('raGuard'), dhcpGuard: used('dhcpGuard'),
      ndInspection: used('ndInspection'), binding: used('binding') || used('sourceGuard') };
    const ra = set.raGuard || {}, dg = set.dhcpGuard || {}, nd = set.ndInspection || {}, nb = set.binding || {};
    const notOff = (v) => v != null && v !== 'off';
    const keptOf = {
      fhs: [set.logDrop && 'dropped packets logged'],
      raGuard: [ra.hopLimitMin && 'RA guard minimum hop limit ' + ra.hopLimitMin, ra.hopLimitMax && 'RA guard maximum hop limit ' + ra.hopLimitMax,
        notOff(ra.managedFlag) && 'RA guard checks the managed address flag', notOff(ra.otherFlag) && 'RA guard checks the other configuration flag',
        (notOff(ra.prefMin) || notOff(ra.prefMax)) && 'RA guard checks the router preference'],
      dhcpGuard: [(dg.prefMin != null || dg.prefMax != null) && 'DHCPv6 guard checks the server preference'],
      ndInspection: [nd.validateMac && 'ND inspection checks the source MAC', nd.dropUnsecured && 'ND inspection drops unsecured messages',
        nd.secLevelMin != null && 'ND inspection minimum security level ' + nd.secLevelMin],
      binding: [nb.logBinding && 'binding events logged', nb.prefixValidation && 'prefix validation on',
        (nb.maxPerVlan != null || nb.maxPerPort != null || nb.maxPerMac != null) && 'limits on binding entries']
    };
    const hiddenKept = Object.keys(shown).filter((k) => !shown[k]).flatMap((k) => keptOf[k]).filter(Boolean);
    const anyHidden = Object.values(shown).some((x) => !x);
    if (gateMoved(s, p, 'fhs', [shown, hiddenKept])) return;

    // ---- the VLANs ----
    const ids = Array.from(new Set([...((s.health && s.health.vlans) || []).map((v) => Number(v.index)),
      ...Object.values(on).flatMap((x) => Array.from(x))]))
      .filter((n) => Number.isInteger(n) && n >= 1).sort((a, b) => a - b);
    sub('VLAN Settings', 'Each check works only on the VLANs it is turned on for. Turning one on changes nothing for IPv4.');
    mountInto(body, s, p, 'fhs:vlans', ['VLAN', ...FHS_FEATURES.map((f) => f.short)], ids.map((v) => ({
      key: 'v:' + v,
      cells: [{ v: vlanLabel(s, v) }, ...FHS_FEATURES.map((f) => {
        const isOn = on[f.key] ? on[f.key].has(v) : null;
        return toggleCell(isOn, (btn) => panelWrite('fhs', btn, s, '/api/fhs/vlan', { feature: f.key, vlan: v, on: !isOn }, (isOn ? 'Turn off ' : 'Turn on ') + f.title),
          { label: f.title + ' on VLAN ' + v, title: f.title + ': ' + f.what });
      })]
    })));
    if (anyHidden && !s._ktReconcile) {
      body.appendChild(offNote((shown.fhs ? 'The settings of a check show once it is on for a VLAN'
        : 'Turn a check on for a VLAN to see its settings'), hiddenKept));
    }

    if (shown.fhs) {
      // ---- FHS Settings ----
      sub('FHS Settings', fhsWhat('fhs'));
      mountSettings(body, s, p, 'fhs:fhs', [
        settingRow('logDrop', 'Log dropped packets', 'Writes a line to the switch log for each packet a check drops.',
          toggleCell(set.logDrop, fhsSet(s, { logDrop: !set.logDrop }, (set.logDrop ? 'Turn off' : 'Turn on') + ' logging'), { label: 'Log dropped packets' }))
      ]);
    }

    if (shown.raGuard) {
      // ---- RA Guard Settings ----
      sub('RA Guard Settings', fhsWhat('raGuard') + ' Where routers are allowed, an advertisement must also meet these limits.');
      mountSettings(body, s, p, 'fhs:ra', [
        settingRow('hopmin', 'Minimum hop limit', 'The lowest hop limit an advertisement may carry.',
          ra.hopLimitMin == null ? { v: 'Not reported' } : { cellNode: numberSet(ra.hopLimitMin, 1, 255, (n, btn) => fhsSet(s, { 'raGuard.hopLimitMin': n }, 'Set')(btn), 'Minimum hop limit', { preset: { label: 'No Limit', value: 0 } }), sig: 'hmin:' + ra.hopLimitMin }),
        settingRow('hopmax', 'Maximum hop limit', 'The highest hop limit an advertisement may carry.',
          ra.hopLimitMax == null ? { v: 'Not reported' } : { cellNode: numberSet(ra.hopLimitMax, 1, 255, (n, btn) => fhsSet(s, { 'raGuard.hopLimitMax': n }, 'Set')(btn), 'Maximum hop limit', { preset: { label: 'No Limit', value: 0 } }), sig: 'hmax:' + ra.hopLimitMax }),
        settingRow('managed', 'Managed address flag', 'The M flag, which tells hosts to get their address from DHCPv6.',
          ra.managedFlag == null ? { v: 'Not reported' } : { cellNode: selectSet(FHS_FLAG_OPTS, ra.managedFlag, (v, btn) => fhsSet(s, { 'raGuard.managedFlag': v }, 'Set')(btn), 'Managed address flag'), sig: 'm:' + ra.managedFlag }),
        settingRow('other', 'Other configuration flag', 'The O flag, which tells hosts to get other settings from DHCPv6.',
          ra.otherFlag == null ? { v: 'Not reported' } : { cellNode: selectSet(FHS_FLAG_OPTS, ra.otherFlag, (v, btn) => fhsSet(s, { 'raGuard.otherFlag': v }, 'Set')(btn), 'Other configuration flag'), sig: 'o:' + ra.otherFlag }),
        settingRow('prefmin', 'Minimum router preference', '',
          ra.prefMin == null ? { v: 'Not reported' } : { cellNode: selectSet(FHS_PREF_OPTS, ra.prefMin, (v, btn) => fhsSet(s, { 'raGuard.prefMin': v }, 'Set')(btn), 'Minimum router preference'), sig: 'pmin:' + ra.prefMin }),
        settingRow('prefmax', 'Maximum router preference', '',
          ra.prefMax == null ? { v: 'Not reported' } : { cellNode: selectSet(FHS_PREF_OPTS, ra.prefMax, (v, btn) => fhsSet(s, { 'raGuard.prefMax': v }, 'Set')(btn), 'Maximum router preference'), sig: 'pmax:' + ra.prefMax })
      ]);
    }

    if (shown.dhcpGuard) {
      // ---- DHCPv6 Guard Settings ----
      sub('DHCPv6 Guard Settings', fhsWhat('dhcpGuard') + ' Where servers are allowed, an advertisement must carry a server preference in this range.');
      mountSettings(body, s, p, 'fhs:dg', [
        settingRow('dgmin', 'Minimum preference', '',
          { cellNode: numberSet(dg.prefMin, 0, 255, (n, btn) => fhsSet(s, { 'dhcpGuard.prefMin': n }, 'Set')(btn), 'Minimum preference', { preset: { label: 'No Verification', value: null } }), sig: 'dmin:' + dg.prefMin }),
        settingRow('dgmax', 'Maximum preference', '',
          { cellNode: numberSet(dg.prefMax, 0, 255, (n, btn) => fhsSet(s, { 'dhcpGuard.prefMax': n }, 'Set')(btn), 'Maximum preference', { preset: { label: 'No Verification', value: null } }), sig: 'dmax:' + dg.prefMax })
      ]);
    }

    if (shown.ndInspection) {
      // ---- ND Inspection Settings ----
      sub('ND Inspection Settings', fhsWhat('ndInspection'));
      mountSettings(body, s, p, 'fhs:nd', [
        settingRow('ndmac', 'Check the source MAC', 'Drops a message whose link-layer address is not the MAC it came from.',
          toggleCell(nd.validateMac, fhsSet(s, { 'ndInspection.validateMac': !nd.validateMac }, (nd.validateMac ? 'Turn off' : 'Turn on') + ' the MAC check'), { label: 'Check the source MAC' })),
        settingRow('ndunsec', 'Drop unsecured messages', 'Drops messages without valid secure neighbor discovery (CGA and RSA) options.',
          toggleCell(nd.dropUnsecured, fhsSet(s, { 'ndInspection.dropUnsecured': !nd.dropUnsecured }, (nd.dropUnsecured ? 'Turn off' : 'Turn on') + ' dropping unsecured messages'), { label: 'Drop unsecured messages' })),
        settingRow('ndsec', 'Minimum security level', 'For messages with CGA options.',
          { cellNode: numberSet(nd.secLevelMin, 0, 7, (n, btn) => fhsSet(s, { 'ndInspection.secLevelMin': n }, 'Set')(btn), 'Minimum security level', { preset: { label: 'No Verification', value: null } }), sig: 'sl:' + nd.secLevelMin })
      ]);
    }

    if (shown.binding) {
      // ---- Neighbor Binding Settings ----
      sub('Neighbor Binding Settings', fhsWhat('binding') + ' IPv6 source guard drops what this table does not hold.');
      mountSettings(body, s, p, 'fhs:nb', [
        settingRow('life', 'Binding lifetime', 'How long a learned binding is kept without being seen again.',
          nb.lifetime == null ? { v: 'Not reported' } : { cellNode: numberSet(nb.lifetime, 60, 3600, (n, btn) => fhsSet(s, { 'binding.lifetime': n }, 'Set')(btn), 'Binding lifetime', { unit: 's', dflt: 300 }), sig: 'lt:' + nb.lifetime }),
        settingRow('log', 'Log binding events', 'Writes a line to the switch log when a binding is added, changed or removed.',
          toggleCell(nb.logBinding, fhsSet(s, { 'binding.logBinding': !nb.logBinding }, (nb.logBinding ? 'Turn off' : 'Turn on') + ' binding logging'), { label: 'Log binding events' })),
        settingRow('addr', 'Allowed address methods', 'The ways a host may get an address for the table to bind it.',
          nb.addressConfig == null ? { v: 'Not reported' } : { cellNode: selectSet(FHS_ADDR_OPTS, nb.addressConfig, (v, btn) => fhsSet(s, { 'binding.addressConfig': v }, 'Set')(btn), 'Allowed address methods'), sig: 'ac:' + nb.addressConfig }),
        settingRow('prefix', 'Prefix validation', 'Binds an address only when its prefix is in the neighbor prefix table.',
          toggleCell(nb.prefixValidation, fhsSet(s, { 'binding.prefixValidation': !nb.prefixValidation }, (nb.prefixValidation ? 'Turn off' : 'Turn on') + ' prefix validation'), { label: 'Prefix validation' })),
        settingRow('maxvlan', 'Most entries per VLAN', '',
          { cellNode: numberSet(nb.maxPerVlan, 0, 65535, (n, btn) => fhsSet(s, { 'binding.maxPerVlan': n }, 'Set')(btn), 'Most entries per VLAN', { preset: { label: 'No Limit', value: null } }), sig: 'mv:' + nb.maxPerVlan }),
        settingRow('maxport', 'Most entries per port', '',
          { cellNode: numberSet(nb.maxPerPort, 0, 65535, (n, btn) => fhsSet(s, { 'binding.maxPerPort': n }, 'Set')(btn), 'Most entries per port', { preset: { label: 'No Limit', value: null } }), sig: 'mp:' + nb.maxPerPort }),
        settingRow('maxmac', 'Most entries per MAC address', '',
          { cellNode: numberSet(nb.maxPerMac, 0, 65535, (n, btn) => fhsSet(s, { 'binding.maxPerMac': n }, 'Set')(btn), 'Most entries per MAC address', { preset: { label: 'No Limit', value: null } }), sig: 'mm:' + nb.maxPerMac })
      ]);
    }
  }

  // ---- Policies and where they are attached ----

  function fhsPolicyWords(pol) {
    const st = pol.settings || {};
    const parts = [];
    for (const [k, v] of Object.entries(st)) {
      if (v === 'inherit' || v == null || v === -1) continue;
      parts.push(k.replace(/([A-Z])/g, ' $1').toLowerCase() + ' ' + (FHS_SETTING_WORDS[v] || String(v)).toLowerCase());
    }
    return parts.length ? sentenceCase(parts.join(', ')) : 'Uses the switch settings';
  }

  function paintFhsPoliciesPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security policies');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const title = (k) => (FHS_FEATURES.find((f) => f.key === k) || { title: k }).title;
    const att = [...(d.vlanAttachments || []).map((a) => ({ key: 'v:' + a.feature + ':' + a.vlan, cells: [{ v: title(a.feature) }, { v: a.policy, mono: true }, { v: 'VLAN ' + vlanLabel(s, a.vlan) }] })),
      ...(d.portAttachments || []).map((a) => ({ key: 'p:' + a.feature + ':' + a.ifIndex + ':' + a.policy, cells: [{ v: title(a.feature) }, { v: a.policy, mono: true },
        { v: portNameOf(s, a.ifIndex) + ((a.vlans || []).length ? ', VLANs ' + a.vlans.join(', ') : '') }] }))];
    const shape = String(att.length > 0);
    if (s._ktReconcile && p._fhsAttShape !== shape) { s._ktStructural = true; return; }
    p._fhsAttShape = shape;
    mountInto(body, s, p, 'fhs:pol', ['Feature', 'Policy', 'Sets'], (d.policies || []).map((pol) => ({
      key: pol.feature + ':' + pol.name,
      cells: [{ v: title(pol.feature) }, { v: pol.name + (pol.builtin ? ' (built in)' : ''), mono: true }, { v: fhsPolicyWords(pol) }]
    })));
    if (!s._ktReconcile) body.appendChild(subHead('Policy Attachment', att.length ? nOf(att.length, 'attachment', 'attachments') : 'none: the built-in policies apply everywhere').node);
    if (att.length) mountInto(body, s, p, 'fhs:att', ['Feature', 'Policy', 'Attached to'], att);
  }

  // ---- Neighbor binding and prefix tables ----

  function paintFhsBindingsPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the neighbor binding table');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const binds = d.bindings || [];
    const prefixes = d.prefixes || [];
    const nbOn = (d.features || []).some((f) => f.key === 'binding' && (f.vlans || []).length);
    const shape = [binds.length > 0, prefixes.length > 0, nbOn].join();
    if (s._ktReconcile && p._fhsBindShape !== shape) { s._ktStructural = true; return; }
    p._fhsBindShape = shape;
    const exp = (sec) => (sec == null ? 'Never' : durWords(sec));
    if (binds.length) {
      mountInto(body, s, p, 'fhs:binds', ['VLAN', 'IPv6 address', 'Port', 'MAC address', 'Learned from', 'State', 'Expires'], binds.map((b) => ({
        key: b.vlan + ':' + b.address,
        cells: [{ v: String(b.vlan) }, { v: b.address, mono: true }, { v: b.ifIndex ? portNameOf(s, b.ifIndex) : '' }, { v: b.mac || '', mono: true },
          { v: { static: 'Set by hand', ndp: 'Neighbor discovery', dhcp: 'DHCPv6' }[b.origin] || String(b.origin || '') },
          { v: (b.state === 'tentative' ? 'Tentative' : 'Valid') + (b.tcamFull ? ', not in hardware' : '') }, { v: exp(b.expiresSec) }]
      })));
    } else if (!s._ktReconcile) {
      body.appendChild(el('div', 'empty-state', nbOn ? 'No bindings yet: the switch adds one when it sees an IPv6 host on a VLAN with neighbor binding on.'
        : 'Turn on neighbor binding for a VLAN in the settings above, and the switch lists the IPv6 hosts it sees there.'));
    }
    if (!s._ktReconcile) body.appendChild(subHead('Neighbor Prefix Table', prefixes.length ? nOf(prefixes.length, 'prefix', 'prefixes') : 'none').node);
    if (prefixes.length) {
      mountInto(body, s, p, 'fhs:prefixes', ['VLAN', 'Prefix', 'Learned from', 'Autoconfiguration', 'Expires'], prefixes.map((x) => ({
        key: x.vlan + ':' + x.prefix + '/' + x.length,
        cells: [{ v: String(x.vlan) }, { v: x.prefix + '/' + x.length, mono: true }, { v: x.origin === 'static' ? 'Set by hand' : 'Router advertisements' },
          { v: x.autoconfig ? 'Allowed' : 'Not allowed' }, { v: exp(x.expiresSec) }]
      })));
    }
  }

  // ---- FHS Statistics ----

  function paintFhsStatsPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security counters');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const anyOn = (d.features || []).some((f) => (f.vlans || []).length);
    const rows = [];
    for (const c of d.counters || []) {
      for (const [k, m] of Object.entries(c.messages || {})) {
        rows.push({ key: c.ifIndex + ':' + k, cells: [{ v: portNameOf(s, c.ifIndex) }, { v: FHS_COUNTER_WORDS[k] || k }, { v: fhsCount(m.received) }, { v: fhsCount(m.dropped) }] });
      }
      for (const [k, n] of Object.entries(c.why || {})) {
        rows.push({ key: c.ifIndex + ':why:' + k, cells: [{ v: portNameOf(s, c.ifIndex) }, { v: FHS_WHY_WORDS[k] || k }, { v: '' }, { v: fhsCount(n) }] });
      }
    }
    const shape = [anyOn, rows.length > 0].join();
    if (s._ktReconcile && p._fhsStatShape !== shape) { s._ktStructural = true; return; }
    p._fhsStatShape = shape;
    if (!s._ktReconcile) {
      setHeadActions(p, s.target ? headBtn('Clear counters', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/clear-counters', {}, 'Clear counters')) : null);
    }
    const err = d.errors || {};
    mountSettings(body, s, p, 'fhs:err', [
      settingRow('nbt', 'Binding table full', 'Times a binding could not be added because the table was full.', { v: fhsCount(err.bindingTableFull || 0) }),
      settingRow('npt', 'Prefix table full', 'Times a prefix could not be added because the table was full.', { v: fhsCount(err.prefixTableFull || 0) }),
      settingRow('tcam', 'Hardware table full', 'Times a rule could not be put in the hardware (TCAM).', { v: fhsCount(err.tcamFull || 0) })
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('Per port', rows.length ? '' : (anyOn ? 'nothing counted yet' : 'counted only on VLANs with a check turned on')).node);
    if (rows.length) mountInto(body, s, p, 'fhs:counts', ['Port', 'Message', 'Received', 'Dropped'], rows);
  }
