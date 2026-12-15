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

  // ---- Policies, and the Policy Attachment (VLAN) and (Port) pages ----

  // The switch's names for the features on its policy pages ("Policy Type").
  const FHS_TYPE_WORDS = { fhs: 'FHS', raGuard: 'RA Guard', dhcpGuard: 'DHCPv6 Guard', ndInspection: 'ND Inspection', binding: 'Neighbor Binding', sourceGuard: 'IPv6 Source Guard' };
  const FHS_INHERIT = { label: 'Inherited', value: 'inherit' };
  const FHS_ENABLE = [FHS_INHERIT, { label: 'Enable', value: 'on' }, { label: 'Disable', value: 'off' }];
  // Each feature's policy settings, as the switch's Add policy dialog has
  // them: choices (radio buttons), or a number with its "none" choice
  // (none: the reader's raw value for it) and range.
  const FHS_POLICY_FIELDS = {
    fhs: [{ key: 'logDrop', label: 'Packet drop logging', opts: FHS_ENABLE }],
    raGuard: [
      { key: 'role', label: 'Device role', opts: [FHS_INHERIT, { label: 'Host', value: 'host' }, { label: 'Router', value: 'router' }] },
      { key: 'managedFlag', label: 'Managed configuration flag', opts: [FHS_INHERIT, { label: 'No Verification', value: 'off' }, { label: 'On', value: 'must-be-on' }, { label: 'Off', value: 'must-be-off' }] },
      { key: 'otherFlag', label: 'Other configuration flag', opts: [FHS_INHERIT, { label: 'No Verification', value: 'off' }, { label: 'On', value: 'must-be-on' }, { label: 'Off', value: 'must-be-off' }] },
      { key: 'hopLimitMin', label: 'Minimal hop limit', none: 0, noneLabel: 'No Limit', min: 1, max: 255 },
      { key: 'hopLimitMax', label: 'Maximal hop limit', none: 0, noneLabel: 'No Limit', min: 1, max: 255 },
      { key: 'prefMin', label: 'Minimal router preference', opts: [FHS_INHERIT, { label: 'No Verification', value: 'off' }, { label: 'Low', value: 'low' }, { label: 'Medium', value: 'medium' }, { label: 'High', value: 'high' }] },
      { key: 'prefMax', label: 'Maximal router preference', opts: [FHS_INHERIT, { label: 'No Verification', value: 'off' }, { label: 'Low', value: 'low' }, { label: 'Medium', value: 'medium' }, { label: 'High', value: 'high' }] }],
    dhcpGuard: [
      { key: 'role', label: 'Device role', opts: [FHS_INHERIT, { label: 'Client', value: 'client' }, { label: 'Server', value: 'server' }] },
      { key: 'prefMin', label: 'Minimal preference', none: -2, noneLabel: 'No Verification', min: 0, max: 255 },
      { key: 'prefMax', label: 'Maximal preference', none: -2, noneLabel: 'No Verification', min: 0, max: 255 }],
    ndInspection: [
      { key: 'role', label: 'Device role', opts: [FHS_INHERIT, { label: 'Host', value: 'host' }, { label: 'Router', value: 'router' }] },
      { key: 'dropUnsecured', label: 'Drop unsecure', opts: FHS_ENABLE },
      { key: 'secLevelMin', label: 'Minimal security level', none: -2, noneLabel: 'No Verification', min: 0, max: 7 },
      { key: 'validateMac', label: 'Validate source MAC', opts: FHS_ENABLE }],
    binding: [
      { key: 'role', label: 'Device role', opts: [FHS_INHERIT, { label: 'Perimeter', value: 'perimeter' }, { label: 'Internal', value: 'internal' }] },
      { key: 'logBinding', label: 'Logging binding', opts: FHS_ENABLE },
      { key: 'prefixValidation', label: 'Address prefix validation', opts: FHS_ENABLE },
      { key: 'addressConfig', label: 'Global address configuration', opts: [FHS_INHERIT, ...FHS_ADDR_OPTS], select: true },
      { key: 'maxPerVlan', label: 'Max entries per VLAN', none: -2, noneLabel: 'Unlimited', min: 0, max: 65535 },
      { key: 'maxPerPort', label: 'Max entries per interface', none: -2, noneLabel: 'Unlimited', min: 0, max: 65535 },
      { key: 'maxPerMac', label: 'Max entries per MAC address', none: -2, noneLabel: 'Unlimited', min: 0, max: 65535 }],
    sourceGuard: [{ key: 'trusted', label: 'Port trust', opts: [FHS_INHERIT, { label: 'Trusted', value: 'on' }, { label: 'Untrusted', value: 'off' }] }]
  };
  // The features a policy attaches to VLANs on (the switch's Policy
  // Attachment (VLAN) page leaves IPv6 source guard out).
  const FHS_VLAN_TYPES = ['fhs', 'raGuard', 'dhcpGuard', 'ndInspection', 'binding'];

  /** A policy setting as read, for its field: 'inherit', 'none' or the value. */
  function fhsPolicyValue(f, v) {
    if (v == null || v === 'inherit' || v === -1) return 'inherit';
    if (f.opts) return String(v);
    return v === f.none ? 'none' : v;
  }

  /** A policy's settings in words, for its row: the ones it sets itself. */
  function fhsPolicyWords(pol) {
    const parts = [];
    for (const f of FHS_POLICY_FIELDS[pol.feature] || []) {
      const v = fhsPolicyValue(f, (pol.settings || {})[f.key]);
      if (v === 'inherit') continue;
      const word = f.opts ? (f.opts.find((o) => o.value === v) || { label: v }).label : (v === 'none' ? f.noneLabel : String(v));
      parts.push(f.label + ' ' + word.toLowerCase());
    }
    return parts.length ? sentenceCase(parts.join(', ').toLowerCase()) : 'Uses the switch settings';
  }

  /** One policy setting's control in the Add or Edit dialog, and its reader. */
  function fhsPolicyField(sec, f, cur) {
    if (f.opts) {
      if (f.select) {
        const sel = selectInput(f.opts, cur);
        sel.setAttribute('aria-label', f.label);
        sec.body.appendChild(field(f.label, sel));
        return () => sel.value;
      }
      const pick = choicePick(f.opts, cur, f.label);
      sec.body.appendChild(field(f.label, pick.node));
      return () => pick.value();
    }
    const mode = cur === 'inherit' || cur === 'none' ? cur : 'user';
    const pick = choicePick([FHS_INHERIT, { label: f.noneLabel, value: 'none' }, { label: 'User Defined', value: 'user' }], mode, f.label);
    const box = numberBox(mode === 'user' ? cur : '', f.min, f.max, f.label + ' value');
    box.disabled = mode !== 'user';
    pick.onChange((v) => { box.disabled = v !== 'user'; if (v === 'user') box.focus(); });
    sec.body.appendChild(field(f.label, pick.node));
    sec.body.appendChild(numberField('', box));
    return () => {
      const v = pick.value();
      if (v !== 'user') return v;
      const n = Number(box.value);
      if (box.value.trim() === '' || !Number.isInteger(n) || n < f.min || n > f.max) throw new Error(f.label + ' is a whole number from ' + f.min + ' to ' + f.max + '.');
      return n;
    };
  }

  // The Add (pol null) or Edit dialog of a policy.
  function fhsPolicyForm(s, pol, pane, feature) {
    const sec = formSection(pol ? FHS_TYPE_WORDS[pol.feature] + ' policy ' + pol.name : 'Policy');
    pane.appendChild(sec.sec);
    let type = pol ? pol.feature : (feature || 'raGuard');
    const name = textInput(pol ? pol.name : '', 'e.g. router-port'); name.maxLength = 32; name.size = 24;
    name.setAttribute('aria-label', 'Policy name');
    if (pol) name.disabled = true;
    const fieldsAt = el('div');
    let readers = {};
    const fill = () => {
      clear(fieldsAt);
      readers = {};
      const fsec = { body: fieldsAt };
      for (const f of FHS_POLICY_FIELDS[type] || []) readers[f.key] = fhsPolicyField(fsec, f, fhsPolicyValue(f, pol && (pol.settings || {})[f.key]));
    };
    if (!pol) {
      const pick = selectInput(FHS_FEATURES.map((f) => ({ label: FHS_TYPE_WORDS[f.key], value: f.key })), type);
      pick.setAttribute('aria-label', 'Policy type');
      pick.addEventListener('change', () => { type = pick.value; fill(); });
      sec.body.appendChild(field('Policy type', pick));
    }
    sec.body.appendChild(field('Policy name', name));
    sec.body.appendChild(el('div', 'card-sub', 'Letters, digits, - _ and . only, up to 32. Inherited takes the switch-wide setting, or the VLAN’s policy on a port.'));
    sec.body.appendChild(fieldsAt);
    fill();
    const { actions, apply } = applyActions(pol ? 'Apply' : 'Add');
    apply.addEventListener('click', (e) => {
      const n = name.value.trim();
      if (!/^[A-Za-z0-9_.-]{1,32}$/.test(n)) { toast('A policy name is 1 to 32 letters, digits, - _ or . only.', 'error'); return; }
      if (!pol && (n === 'port_default' || n === 'vlan_default')) { toast(n + ' is a built-in policy name.', 'error'); return; }
      const set = {};
      try { for (const [k, read] of Object.entries(readers)) set[k] = read(); } catch (err) { toast(err.message, 'error'); return; }
      if (pol) for (const f of FHS_POLICY_FIELDS[type]) if (set[f.key] === fhsPolicyValue(f, (pol.settings || {})[f.key])) delete set[f.key];
      if (pol && !Object.keys(set).length) { toast('Nothing changed.', 'error'); return; }
      panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy', { feature: type, name: n, set, create: !pol }, pol ? 'Apply' : 'Add the policy', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  function paintFhsPoliciesPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security policies');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    if (!s._ktReconcile) {
      setHeadActions(p, s.target ? headBtn('+ Add', () => openTabbedPopout(s, 'Add Policy',
        [{ label: 'Policy', fill: (pane) => fhsPolicyForm(s, null, pane) }], []), 'Add a first hop security policy') : null);
    }
    mountInto(body, s, p, 'fhs:pol', ['Policy Type', 'Policy Name', 'Policy Settings', ''], (d.policies || []).map((pol) => ({
      key: pol.feature + ':' + pol.name,
      cells: [{ v: FHS_TYPE_WORDS[pol.feature] || pol.feature }, { v: pol.name, mono: true, tag: pol.builtin ? 'Default' : '' }, { v: fhsPolicyWords(pol) },
        pol.builtin ? { v: '' } : { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, FHS_TYPE_WORDS[pol.feature] + ' policy ' + pol.name,
            [{ label: 'Policy', fill: (pane) => fhsPolicyForm(s, pol, pane) }], []), null, 'Change this policy’s settings'),
          actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy/remove', { feature: pol.feature, name: pol.name }, 'Delete'),
            'danger', 'Delete this policy', { confirmText: 'Tap again to delete' })]),
        sig: 'pol:' + JSON.stringify(pol.settings) }]
    })));
  }

  /** The lab's own policies of a feature, as choices. */
  function fhsPolicyChoices(d, feature, builtins) {
    return (d.policies || []).filter((pol) => pol.feature === feature && (builtins || !pol.builtin)).map((pol) => ({ label: pol.name, value: pol.name }));
  }

  // The Add (a null) or Edit dialog of a VLAN attachment: the policy's VLAN list.
  function fhsAttachVlanForm(s, d, a, pane) {
    const sec = formSection('Policy Attachment');
    pane.appendChild(sec.sec);
    let type = a ? a.feature : FHS_VLAN_TYPES.find((k) => fhsPolicyChoices(d, k).length) || 'raGuard';
    const typePick = choicePick(FHS_VLAN_TYPES.map((k) => ({ label: FHS_TYPE_WORDS[k], value: k })), type, 'Policy type');
    const nameAt = el('span');
    let name = null;
    const fillNames = () => {
      clear(nameAt);
      const opts = fhsPolicyChoices(d, type);
      name = opts.length ? selectInput(opts, a ? a.name : opts[0].value) : null;
      if (name) { name.setAttribute('aria-label', 'Policy name'); if (a) name.disabled = true; nameAt.appendChild(name); }
      else nameAt.appendChild(el('span', 'card-sub', 'No ' + FHS_TYPE_WORDS[type] + ' policy yet: add one on FHS Settings.'));
    };
    typePick.onChange((v) => { type = v; fillNames(); });
    if (a) for (const r of typePick.node.querySelectorAll('input')) r.disabled = true;
    const list = textInput(a ? vlanRangeText(a.vlans) : '', 'e.g. 1,3,5-10'); list.size = 24;
    list.setAttribute('aria-label', 'VLAN list');
    sec.body.appendChild(field('Policy type', typePick.node));
    sec.body.appendChild(field('Policy name', nameAt));
    sec.body.appendChild(field('VLAN list', list));
    sec.body.appendChild(el('div', 'card-sub', 'VLAN range, such as 1,3,5-10. The policy applies on these VLANs where the feature is on.'));
    fillNames();
    const { actions, apply } = applyActions(a ? 'Apply' : 'Add');
    apply.addEventListener('click', (e) => {
      if (!name) { toast('Add a ' + FHS_TYPE_WORDS[type] + ' policy first, on FHS Settings.', 'error'); return; }
      const v = list.value.trim();
      if (!/^\s*\d+(\s*-\s*\d+)?(\s*,\s*\d+(\s*-\s*\d+)?)*\s*$/.test(v)) { toast('The VLAN list is VLANs 1 to 4094, such as 1,3,5-10.', 'error'); return; }
      const pol = (d.policies || []).find((x) => x.feature === type && x.name === name.value) || {};
      const merged = a ? v : vlanRangeText([...(pol.vlans || []), ...v.split(',').flatMap((part) => {
        const m = /^\s*(\d+)\s*(?:-\s*(\d+))?\s*$/.exec(part); const lo = Number(m[1]), hi = m[2] ? Number(m[2]) : lo;
        return hi - lo > 4094 || lo > hi ? [] : Array.from({ length: hi - lo + 1 }, (_, i) => lo + i);
      })]);
      panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy/vlans', { feature: type, name: name.value, vlans: merged }, a ? 'Apply' : 'Attach', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  // The Add (a null) or Edit dialog of a port attachment.
  function fhsAttachPortForm(s, d, a, pane) {
    const sec = formSection('Policy Attachment');
    pane.appendChild(sec.sec);
    const ports = ((s.health && s.health.interfaces) || []).map((x) => Number(x.index)).filter((i) => i > 0 && i < 2000).sort((x, y) => x - y);
    const port = selectInput(ports.map((i) => ({ value: String(i), label: portNameOf(s, i) })), a ? String(a.ifIndex) : String(ports[0]));
    port.setAttribute('aria-label', 'Interface');
    if (a) port.disabled = true;
    let type = a ? a.feature : 'raGuard';
    const typePick = choicePick(FHS_FEATURES.map((f) => ({ label: FHS_TYPE_WORDS[f.key], value: f.key })), type, 'Policy type');
    if (a) for (const r of typePick.node.querySelectorAll('input')) r.disabled = true;
    const nameAt = el('span');
    let name = null;
    const fillNames = () => {
      clear(nameAt);
      const opts = fhsPolicyChoices(d, type, true);
      name = opts.length ? selectInput(opts, a ? a.policy : opts[0].value) : null;
      if (name) { name.setAttribute('aria-label', 'Policy name'); if (a) name.disabled = true; nameAt.appendChild(name); }
      else nameAt.appendChild(el('span', 'card-sub', 'No ' + FHS_TYPE_WORDS[type] + ' policy yet: add one on FHS Settings.'));
    };
    typePick.onChange((v) => { type = v; fillNames(); });
    const allNow = !a || a.allVlans;
    const scope = choicePick([{ label: 'All VLANs', value: 'all' }, { label: 'User Defined', value: 'user' }], allNow ? 'all' : 'user', 'VLAN list');
    const list = textInput(a && !a.allVlans ? vlanRangeText(a.vlans) : '', 'e.g. 1,3,5-10'); list.size = 24;
    list.setAttribute('aria-label', 'VLAN list, user defined');
    list.disabled = allNow;
    scope.onChange((v) => { list.disabled = v !== 'user'; if (v === 'user') list.focus(); });
    sec.body.appendChild(field('Interface', port));
    sec.body.appendChild(field('Policy type', typePick.node));
    sec.body.appendChild(field('Policy name', nameAt));
    sec.body.appendChild(field('VLAN list', scope.node));
    sec.body.appendChild(field('', list));
    fillNames();
    const { actions, apply } = applyActions(a ? 'Apply' : 'Add');
    apply.addEventListener('click', (e) => {
      if (!name) { toast('Add a ' + FHS_TYPE_WORDS[type] + ' policy first, on FHS Settings.', 'error'); return; }
      let vlans = 'all';
      if (scope.value() === 'user') {
        vlans = list.value.trim();
        if (!/^\s*\d+(\s*-\s*\d+)?(\s*,\s*\d+(\s*-\s*\d+)?)*\s*$/.test(vlans)) { toast('The VLAN list is VLANs 1 to 4094, such as 1,3,5-10.', 'error'); return; }
      }
      panelWrite('fhs', e.currentTarget, s, '/api/fhs/port-policy', { feature: type, ifIndex: Number(port.value), name: name.value, vlans, create: !a },
        a ? 'Apply' : 'Attach', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  // Port attachments stay read-only: on .253 (4.1.9.92) the switch applies a
  // port attachment made over SNMP but leaves it out of its running
  // configuration in every form tried, so a Save would drop it (SWITCH-NOTES).
  const FHS_PORT_WRITES = false;
  const FHS_PORT_WHY = 'Read-only here: the switch applies a port attachment made by this app but leaves it out of its configuration, so it would be lost when the switch restarts, even after Save. Attach policies to ports in the switch’s own web page or CLI. The MIB supports this write; the cause is unknown.';

  function paintFhsAttachPanel(s, body, p, key) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security policy attachments');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const vlanPage = key === 'fhsattvlan';
    const rows = vlanPage
      ? (d.policies || []).filter((pol) => !pol.builtin && (pol.vlans || []).length).map((pol) => ({ feature: pol.feature, name: pol.name, vlans: pol.vlans }))
      : (d.portAttachments || []).map((a) => Object.assign({ allVlans: (a.vlans || []).length >= 4094 }, a));
    const canWrite = vlanPage || FHS_PORT_WRITES;
    if (!s._ktReconcile) {
      const title = vlanPage ? 'Attach a policy to VLANs' : 'Attach a policy to a port';
      setHeadActions(p, s.target && canWrite ? headBtn('+ Add', () => openTabbedPopout(s, 'Add Policy Attachment',
        [{ label: 'Policy Attachment', fill: (pane) => (vlanPage ? fhsAttachVlanForm : fhsAttachPortForm)(s, d, null, pane) }], []), title) : null);
    }
    if (gateMoved(s, p, key, [rows.length > 0])) return;
    if (!canWrite && !s._ktReconcile) body.appendChild(el('div', 'card-sub', FHS_PORT_WHY));
    if (!rows.length) {
      if (!s._ktReconcile) {
        body.appendChild(el('div', 'empty-state', vlanPage
          ? 'No policy is attached to a VLAN: the built-in vlan_default applies on every VLAN. Add a policy on FHS Settings, then attach it here.'
          : 'No policy is attached to a port: each port takes its VLAN’s policy.'));
      }
      return;
    }
    if (vlanPage) {
      mountInto(body, s, p, 'fhs:attvlan', ['Policy Type', 'Policy Name', 'VLAN List', ''], rows.map((a) => ({
        key: a.feature + ':' + a.name,
        cells: [{ v: FHS_TYPE_WORDS[a.feature] }, { v: a.name, mono: true }, { v: vlanRangeText(a.vlans) },
          { cellNode: actGroup([
            actBtn('Edit', () => openTabbedPopout(s, FHS_TYPE_WORDS[a.feature] + ' policy ' + a.name,
              [{ label: 'Policy Attachment', fill: (pane) => fhsAttachVlanForm(s, d, a, pane) }], []), null, 'Change the VLANs'),
            actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy/vlans', { feature: a.feature, name: a.name, vlans: '' }, 'Delete'),
              'danger', 'Detach this policy from every VLAN', { confirmText: 'Tap again to detach' })]),
          sig: 'av:' + vlanRangeText(a.vlans) }]
      })));
      return;
    }
    mountInto(body, s, p, 'fhs:attport', ['Interface', 'Policy Type', 'Policy Name', 'VLAN List'].concat(canWrite ? [''] : []), rows.map((a) => ({
      key: a.feature + ':' + a.ifIndex + ':' + a.policy,
      cells: [{ v: portNameOf(s, a.ifIndex) }, { v: FHS_TYPE_WORDS[a.feature] }, { v: a.policy, mono: true },
        { v: a.allVlans ? 'All VLANs' : vlanRangeText(a.vlans) },
        canWrite ? { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, FHS_TYPE_WORDS[a.feature] + ' policy ' + a.policy + ' on ' + portNameOf(s, a.ifIndex),
            [{ label: 'Policy Attachment', fill: (pane) => fhsAttachPortForm(s, d, a, pane) }], []), null, 'Change the VLANs'),
          actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/port-policy/remove', { feature: a.feature, ifIndex: a.ifIndex, name: a.policy }, 'Delete'),
            'danger', 'Detach this policy from the port', { confirmText: 'Tap again to detach' })]),
        sig: 'ap:' + (a.allVlans ? 'all' : vlanRangeText(a.vlans)) } : null].filter(Boolean)
    })));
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

  // ---- FHS Status: what each check applies on one port in one VLAN ----

  // s._fhsActive = { key: 'ifIndex:vlan', data, loading, at }, read from
  // /api/fhs/active (reads/fhs_active.go) when the page shows that pair.

  // Each check's part, with the switch's own heading and labels.
  const FHS_STATUS_PARTS = [
    { key: 'fhs', head: 'FHS Status', state: 'FHS state on current VLAN', rows: [['logDrop', 'Packet drop logging']] },
    { key: 'raGuard', head: 'RA Guard Status', state: 'RA guard state on current VLAN', rows: [['role', 'Device role'], ['managedFlag', 'Managed configuration flag'],
      ['otherFlag', 'Other configuration flag'], ['raAddressList', 'RA address list'], ['raPrefixList', 'RA prefix list'], ['hopLimitMin', 'Minimal hop limit'],
      ['hopLimitMax', 'Maximal hop limit'], ['prefMin', 'Minimal router preference'], ['prefMax', 'Maximal router preference']] },
    { key: 'dhcpGuard', head: 'DHCPv6 Guard Status', state: 'DHCPv6 guard state on current VLAN', rows: [['role', 'Device role'], ['replyPrefixList', 'Match reply prefixes'],
      ['serverAddressList', 'Match server address'], ['prefMin', 'Minimal preference'], ['prefMax', 'Maximal preference']] },
    { key: 'ndInspection', head: 'ND Inspection Status', state: 'ND inspection state on current VLAN', rows: [['role', 'Device role'], ['dropUnsecured', 'Drop unsecure'],
      ['secLevelMin', 'Minimal security level'], ['validateMac', 'Validate source MAC']] },
    { key: 'binding', head: 'Neighbor Binding Status', state: 'Neighbor binding state on current VLAN', rows: [['role', 'Device role'], ['logBinding', 'Logging binding'],
      ['prefixValidation', 'Address prefix validation'], ['addressConfig', 'Global address configuration'], ['maxPerVlan', 'Max entries per VLAN'],
      ['maxPerPort', 'Max entries per interface'], ['maxPerMac', 'Max entries per MAC address'], ['lifetime', 'Binding lifetime']] },
    { key: 'sourceGuard', head: 'IPv6 Source Guard Status', state: 'IPv6 source guard state on current VLAN', rows: [['trusted', 'Port trust']] }
  ];
  const FHS_FROM_WORDS = { default: 'From default configuration', global: 'From global configuration', vlan: 'From the VLAN’s policy', port: 'From the port’s policy' };
  // What "none" reads as for each setting, as the switch's page words it.
  const FHS_NONE_WORDS = { hopLimitMin: 'No Limit', hopLimitMax: 'No Limit', maxPerVlan: 'Unlimited', maxPerPort: 'Unlimited', maxPerMac: 'Unlimited' };
  const FHS_VALUE_WORDS = { on: 'Enabled', off: 'Disabled', host: 'Host', router: 'Router', client: 'Client', server: 'Server', perimeter: 'Perimeter', internal: 'Internal' };

  /** One active setting as the switch's FHS Status page words it. */
  function fhsActiveWords(key, v) {
    if (v == null) return 'Not reported';
    if (v === 'none') return FHS_NONE_WORDS[key] || 'No Verification';
    if (key === 'trusted') return v === 'on' ? 'Trusted' : 'Untrusted';
    if (key === 'managedFlag' || key === 'otherFlag') return (FHS_FLAG_OPTS.find((o) => o.value === v) || { label: String(v) }).label;
    if (key === 'prefMin' || key === 'prefMax') { const o = FHS_PREF_OPTS.find((x) => x.value === v); if (o) return o.label; }
    if (key === 'addressConfig') return (FHS_ADDR_OPTS.find((o) => o.value === v) || { label: String(v) }).label;
    if (key === 'lifetime') return v + ' s';
    return FHS_VALUE_WORDS[v] || String(v);
  }

  // One port and VLAN, read once when the page shows the pair and again
  // after 30 s. Resolves when it lands, then repaints the card.
  function fhsActiveLoad(s, ifIndex, vlan) {
    const key = ifIndex + ':' + vlan;
    const st = s._fhsActive = s._fhsActive && s._fhsActive.key === key ? s._fhsActive : { key };
    if (st.loading) return st.loading;
    st.at = Date.now();
    st.loading = sidePost('/api/fhs/active', { target: s.target, ifIndex, vlan })
      .then((b) => { st.data = (b && !b.error) ? b : { error: (b && b.error) || 'no answer' }; })
      .finally(() => { st.loading = null; repaintPanel(s, 'fhsstatus'); });
    return st.loading;
  }

  function paintFhsStatusPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security status');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const ports = ((s.health && s.health.interfaces) || []).map((x) => Number(x.index)).filter((i) => i > 0 && i < 2000).sort((a, b) => a - b);
    const vlans = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => Number.isInteger(n) && n >= 1).sort((a, b) => a - b);
    if (ports.length && !ports.includes(p._fhsPort)) p._fhsPort = ports[0];
    if (vlans.length && !vlans.includes(p._fhsVlan)) p._fhsVlan = vlans[0];
    const ifIndex = p._fhsPort, vlan = p._fhsVlan;
    const st = s._fhsActive && s._fhsActive.key === ifIndex + ':' + vlan ? s._fhsActive : null;
    const got = st && st.data;
    const shape = [ports.join(','), vlans.join(','), ifIndex, vlan, !got ? 'wait' : (got.error ? 'error' : 'ready')].join('|');
    if (gateMoved(s, p, 'fhsstatus', shape)) return;
    if (!ports.length || !vlans.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no port or VLAN yet.')); return; }
    if (!s._ktReconcile) {
      const port = selectInput(ports.map((i) => ({ value: String(i), label: portNameOf(s, i) })), String(ifIndex));
      port.setAttribute('aria-label', 'Interface name');
      port.addEventListener('change', () => { p._fhsPort = Number(port.value); repaintPanel(s, p.key); });
      const vl = selectInput(vlans.map((n) => ({ value: String(n), label: vlanLabel(s, n) })), String(vlan));
      vl.setAttribute('aria-label', 'VLAN ID');
      vl.addEventListener('change', () => { p._fhsVlan = Number(vl.value); repaintPanel(s, p.key); });
      body.appendChild(field('Interface name equals to', port));
      body.appendChild(field('VLAN ID equals to', vl));
      if (!got || (Date.now() - (st.at || 0) > 30000 && !st.loading)) fhsActiveLoad(s, ifIndex, vlan);
    }
    if (!got) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Reading ' + portNameOf(s, ifIndex) + ' in VLAN ' + vlan + '…')); return; }
    if (got.error) { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read ' + portNameOf(s, ifIndex) + ' in VLAN ' + vlan + ': ' + got.error)); return; }
    const on = fhsOnVlans(d);
    for (const part of FHS_STATUS_PARTS) {
      const a = (got.features || []).find((f) => f.key === part.key) || {};
      const attached = [a.vlanPolicy && 'VLAN policy ' + a.vlanPolicy, a.portPolicy && 'port policy ' + a.portPolicy].filter(Boolean).join(', ');
      if (!s._ktReconcile) body.appendChild(subHead(part.head, attached ? sentenceCase(attached) : '').node);
      const isOn = on[part.key] ? on[part.key].has(vlan) : null;
      const rows = [settingRow('state', part.state, '', { v: isOn == null ? 'Not reported' : (isOn ? 'Enabled' : 'Disabled') })];
      if (a.answered === false) rows.push(settingRow('none', 'Settings', '', { v: 'The switch did not answer for this port and VLAN.' }));
      else {
        for (const [k, label] of part.rows) {
          const x = (a.settings || []).find((y) => y.key === k);
          if (!x) continue;
          rows.push(settingRow(k, label, '', { v: fhsActiveWords(k, x.value) + (FHS_FROM_WORDS[x.from] ? ' (' + FHS_FROM_WORDS[x.from] + ')' : '') }));
        }
      }
      mountSettings(body, s, p, 'fhsstatus:' + part.key, rows);
    }
  }
