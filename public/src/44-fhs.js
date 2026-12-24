  // =================================================================
  // 44-fhs.js: IPv6 First Hop Security (Security > IPv6 First Hop
  // Security on the switch), read by the server-side `fhs` reader
  // (go/internal/reads/fhs.go). One page for each page of the switch: the
  // settings and policy table of each feature, where the policies are
  // attached, the neighbor binding and prefix tables, status and counters.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2):
  // s._fhs = { data, fetchedAt, loading, liveAt, collected }. The other three
  // cards draw from it through SHARES_READER.

  // The features, by the reader's keys, with the switch's names for them.
  const FHS_FEATURES = [
    { key: 'fhs', title: 'First hop security', what: 'Counts and logs IPv6 neighbor discovery and DHCPv6 messages on the VLAN, so the other checks below can act on them.' },
    { key: 'raGuard', title: 'RA guard', what: 'Drops router advertisements from ports that should have no router behind them.' },
    { key: 'dhcpGuard', title: 'DHCPv6 guard', what: 'Drops DHCPv6 server replies from ports that should have no DHCPv6 server behind them.' },
    { key: 'ndInspection', title: 'ND inspection', what: 'Checks neighbor discovery messages before passing them on.' },
    { key: 'binding', title: 'Neighbor binding', what: 'Learns which IPv6 address is on which port and MAC, from neighbor discovery and DHCPv6.' },
    { key: 'sourceGuard', title: 'IPv6 source guard', what: 'Drops IPv6 traffic from addresses the neighbor binding table does not hold for that port.' }
  ];
  const FHS_FLAG_OPTS = [{ label: 'No Verification', value: 'off' }, { label: 'On', value: 'must-be-on' }, { label: 'Off', value: 'must-be-off' }];
  const FHS_PREF_OPTS = [{ label: 'No Verification', value: 'off' }, { label: 'Low', value: 'low' }, { label: 'Medium', value: 'medium' }, { label: 'High', value: 'high' }];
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

  // One write of switch-wide settings: { 'raGuard.hopLimitMin': 64, ... }.
  const fhsSet = (s, set, label) => (btn) => panelWrite('fhs', btn, s, '/api/fhs/settings', { set }, label);

  /** The VLAN each feature is on for, from the reader: key -> Set of VLAN ids. */
  function fhsOnVlans(d) {
    const out = {};
    for (const f of d.features || []) out[f.key] = new Set(f.vlans || []);
    return out;
  }

  // ---- The settings pages: FHS, RA Guard, DHCPv6 Guard, ND Inspection, Neighbor Binding, IPv6 Source Guard ----

  // Each page of the switch is one feature: its VLAN list, its switch-wide
  // settings, then (paintFhsPoliciesPanel) its policy table. The page's
  // `view` in BUILTIN names the feature.
  const fhsView = (s, key) => (pageSpecOf(s, key) || {}).view || 'fhs';

  // Turn a feature on for the VLANs of a typed list and off for the rest.
  function fhsVlanListSet(s, feature, now, label) {
    return textSet(vlanRangeText(now), (text, btn) => {
      const want = text.trim() ? vlanListOf(text) : [];
      const steps = want.filter((v) => !now.includes(v)).map((v) => ['/api/fhs/vlan', { feature, vlan: v, on: true }])
        .concat(now.filter((v) => !want.includes(v)).map((v) => ['/api/fhs/vlan', { feature, vlan: v, on: false }]));
      return panelWriteAll('fhs', btn, s, steps, 'Set the ' + label);
    }, label, { size: 24, hint: '(VLAN Range; Example: 1,3,5-10)', check: (text) => (text.trim() && !vlanListOf(text) ? 'The VLAN list is VLANs 1 to 4094, such as 1,3,5-10.' : '') });
  }

  // Neighbor Binding's Global Address Binding Configuration: the switch keeps
  // both answers in one value (1 stateless, 2 manual as well, 4 DHCPv6).
  const FHS_ADDR_BITS = { autoconfig: 1, 'autoconfig-manual': 3, dhcp: 4, 'autoconfig-dhcp': 5, all: 7 };
  const fhsAddrWord = (n) => Object.keys(FHS_ADDR_BITS).find((k) => FHS_ADDR_BITS[k] === n);

  function paintFhsPanel(s, body, p) {
    const d = serverPanelReady(s, body, p, 'fhs', 'IPv6 first hop security settings');
    if (!d) return;
    if (s._ktReconcile && p._fhsSupported !== d.supported) { s._ktStructural = true; return; }
    p._fhsSupported = d.supported;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const view = fhsView(s, 'fhs');
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    const f = FHS_FEATURES.find((x) => x.key === view);
    const now = Array.from(fhsOnVlans(d)[view] || []).sort((x, y) => x - y);
    const set = d.settings || {};
    // Hidden until on (A5): a check's switch-wide settings show only while
    // it is on for at least one VLAN; IPv6 source guard works from the
    // neighbor binding table, so binding's show with it too, and packet drop
    // logging with any of them.
    const on = fhsOnVlans(d);
    const used = (k) => !!(on[k] && on[k].size);
    const shown = view === 'fhs' ? FHS_FEATURES.some((x) => used(x.key)) : (view === 'binding' ? used('binding') || used('sourceGuard') : used(view));
    const ra = set.raGuard || {}, dg = set.dhcpGuard || {}, nd = set.ndInspection || {}, nb = set.binding || {};
    const notOff = (v) => v != null && v !== 'off';
    const kept = shown ? [] : ({
      fhs: [set.logDrop && 'packet drop logging'],
      raGuard: [ra.hopLimitMin && 'minimal hop limit ' + ra.hopLimitMin, ra.hopLimitMax && 'maximal hop limit ' + ra.hopLimitMax,
        notOff(ra.managedFlag) && 'the managed configuration flag check', notOff(ra.otherFlag) && 'the other configuration flag check',
        (notOff(ra.prefMin) || notOff(ra.prefMax)) && 'the router preference check'],
      dhcpGuard: [(dg.prefMin != null || dg.prefMax != null) && 'the preference check'],
      ndInspection: [nd.validateMac && 'validate source MAC', nd.dropUnsecured && 'drop unsecure', nd.secLevelMin != null && 'minimal security level ' + nd.secLevelMin],
      binding: [nb.logBinding && 'neighbor binding logging', nb.prefixValidation && 'address prefix validation',
        (nb.maxPerVlan != null || nb.maxPerPort != null || nb.maxPerMac != null) && 'limits on binding entries'],
      sourceGuard: []
    })[view].filter(Boolean);
    if (gateMoved(s, p, 'fhs', [view, shown, kept])) return;

    const box = (key, title, desc, on1, name) => settingRow(key, title, desc, toggleCell(on1, fhsSet(s, { [name]: !on1 }, 'Set ' + title.toLowerCase()), { label: title }));
    const num = (key, title, desc, v, min, max, name, none, extra) => settingRow(key, title, desc, v === undefined ? { v: 'Not reported' }
      : { cellNode: numberSet(v, min, max, (n, btn) => fhsSet(s, { [name]: n }, 'Set ' + title.toLowerCase())(btn), title, Object.assign({ preset: none }, extra)), sig: key + ':' + v });
    const pick = (key, title, desc, v, opts, name) => settingRow(key, title, desc, v == null ? { v: 'Not reported' }
      : { cellNode: choiceSet(opts, v, (x, btn) => fhsSet(s, { [name]: x }, 'Set ' + title.toLowerCase())(btn), title), sig: key + ':' + v });
    const role = (v) => settingRow('role', 'Device role', 'What the switch takes a port to be, unless a policy on the port says otherwise.', { v });
    const word = FHS_TYPE_WORDS[view];
    mountSettings(body, s, p, 'fhs:vlans:' + view, [settingRow('vlans', word + ' VLAN list', f.what,
      { cellNode: fhsVlanListSet(s, view, now, word + ' VLAN list'), sig: 'vl:' + now.join() })]);
    if (!shown) {
      if (!s._ktReconcile && view !== 'sourceGuard') body.appendChild(offNote(view === 'fhs' ? 'The setting shows once a check is on for a VLAN' : 'The settings show once ' + word + ' is on for a VLAN', kept));
      return;
    }
    const NO_LIMIT = { label: 'No Limit', value: 0 }, NO_CHECK = { label: 'No Verification', value: null }, NO_MAX = { label: 'No Limit', value: null };
    if (view === 'fhs') {
      mountSettings(body, s, p, 'fhs:fhs', [box('logDrop', 'Packet drop logging', 'Writes a line to the switch log for each packet a check drops.', !!set.logDrop, 'logDrop')]);
    } else if (view === 'raGuard') {
      mountSettings(body, s, p, 'fhs:ra', [role('Host'),
        num('hopmin', 'Minimal hop limit', 'The lowest hop limit an advertisement may carry.', ra.hopLimitMin, 1, 255, 'raGuard.hopLimitMin', NO_LIMIT),
        num('hopmax', 'Maximal hop limit', 'The highest hop limit an advertisement may carry.', ra.hopLimitMax, 1, 255, 'raGuard.hopLimitMax', NO_LIMIT),
        pick('managed', 'Managed configuration flag', 'The M flag, which tells hosts to get their address from DHCPv6.', ra.managedFlag, FHS_FLAG_OPTS, 'raGuard.managedFlag'),
        pick('other', 'Other configuration flag', 'The O flag, which tells hosts to get other settings from DHCPv6.', ra.otherFlag, FHS_FLAG_OPTS, 'raGuard.otherFlag'),
        pick('prefmin', 'Minimal router preference', 'The lowest router preference an advertisement may carry.', ra.prefMin, FHS_PREF_OPTS, 'raGuard.prefMin'),
        pick('prefmax', 'Maximal router preference', 'The highest router preference an advertisement may carry.', ra.prefMax, FHS_PREF_OPTS, 'raGuard.prefMax')]);
    } else if (view === 'dhcpGuard') {
      mountSettings(body, s, p, 'fhs:dg', [role('Client'),
        num('dgmin', 'Minimal preference', 'The lowest server preference an advertisement may carry.', dg.prefMin, 0, 255, 'dhcpGuard.prefMin', NO_CHECK),
        num('dgmax', 'Maximal preference', 'The highest server preference an advertisement may carry.', dg.prefMax, 0, 255, 'dhcpGuard.prefMax', NO_CHECK)]);
    } else if (view === 'ndInspection') {
      mountSettings(body, s, p, 'fhs:nd', [role('Host'),
        box('ndunsec', 'Drop unsecure', 'Drops messages without valid secure neighbor discovery (CGA and RSA) options.', !!nd.dropUnsecured, 'ndInspection.dropUnsecured'),
        num('ndsec', 'Minimal security level', 'For messages with CGA options.', nd.secLevelMin, 0, 7, 'ndInspection.secLevelMin', NO_CHECK),
        box('ndmac', 'Validate source MAC', 'Drops a message whose link-layer address is not the MAC it came from.', !!nd.validateMac, 'ndInspection.validateMac')]);
    } else if (view === 'binding') {
      const life = nb.lifetime == null ? null : Math.round(nb.lifetime / 60);
      mountSettings(body, s, p, 'fhs:nb', [role('Perimeter'),
        settingRow('life', 'Neighbor binding lifetime', 'How long a learned binding is kept without being seen again.',
          life == null ? { v: 'Not reported' } : { cellNode: numberSet(life, 1, 60, (n, btn) => fhsSet(s, { 'binding.lifetime': n * 60 }, 'Set the lifetime')(btn), 'Neighbor binding lifetime', { unit: 'min', dflt: 5 }), sig: 'lt:' + nb.lifetime }),
        box('log', 'Neighbor binding logging', 'Writes a line to the switch log when a binding is added, changed or removed.', !!nb.logBinding, 'binding.logBinding'),
        box('prefix', 'Address prefix validation', 'Binds an address only when its prefix is in the neighbor prefix table.', !!nb.prefixValidation, 'binding.prefixValidation')]);
      const bits = FHS_ADDR_BITS[nb.addressConfig];
      if (bits != null) {
        sub('Global Address Binding Configuration', '');
        const ndp = bits & 2 ? 'any' : (bits & 1 ? 'stateless' : 'off');
        const ndpPick = choicePick([{ label: 'Any', value: 'any' }, { label: 'Stateless', value: 'stateless' }, { label: 'Disable', value: 'off' }], ndp, 'Binding from NDP messages');
        const dhcp = enableBox(!!(bits & 4), 'Binding from DHCPv6 messages');
        const a = el('span', 'set-ctl'), b = el('span', 'set-ctl');
        a.appendChild(ndpPick.node); b.appendChild(dhcp.node);
        stagedTogether([a, b], {
          value: () => ({ any: 3, stateless: 1, off: 0 })[ndpPick.value()] + (dhcp.on() ? 4 : 0),
          send: (n, btn) => {
            if (!fhsAddrWord(n)) { toast('The switch needs at least one way to learn an address: NDP or DHCPv6.', 'error'); return null; }
            return fhsSet(s, { 'binding.addressConfig': fhsAddrWord(n) }, 'Set the address binding')(btn);
          },
          reset: () => { ndpPick.set(ndp); dhcp.set(!!(bits & 4)); }
        });
        mountSettings(body, s, p, 'fhs:addr', [
          settingRow('ndp', 'Binding from NDP messages', 'Stateless takes addresses made from an advertised prefix; Any takes manual ones as well.', { cellNode: a, sig: 'ndp:' + bits }),
          settingRow('dhcp', 'Binding from DHCPv6 messages', 'Takes addresses a DHCPv6 server gave out.', { cellNode: b, sig: 'dh:' + bits })]);
      }
      sub('Neighbor Binding Entry Limits', '');
      mountSettings(body, s, p, 'fhs:lim', [
        num('maxvlan', 'Entries per VLAN', '', nb.maxPerVlan, 0, 65535, 'binding.maxPerVlan', NO_MAX),
        num('maxport', 'Entries per interface', '', nb.maxPerPort, 0, 65535, 'binding.maxPerPort', NO_MAX),
        num('maxmac', 'Entries per MAC address', '', nb.maxPerMac, 0, 65535, 'binding.maxPerMac', NO_MAX)]);
    } else {
      mountSettings(body, s, p, 'fhs:sg', [settingRow('trust', 'Port trust', 'A port is trusted only by a policy on it.', { v: 'Untrusted' })]);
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
      { key: 'logBinding', label: 'Neighbor binding logging', opts: FHS_ENABLE },
      { key: 'prefixValidation', label: 'Address prefix validation', opts: FHS_ENABLE },
      { key: 'addressConfig', label: 'Global address configuration', opts: [FHS_INHERIT, ...FHS_ADDR_OPTS], select: true },
      { key: 'maxPerVlan', label: 'Entries per VLAN', none: -2, noneLabel: 'No Limit', min: 0, max: 65535 },
      { key: 'maxPerPort', label: 'Entries per interface', none: -2, noneLabel: 'No Limit', min: 0, max: 65535 },
      { key: 'maxPerMac', label: 'Entries per MAC address', none: -2, noneLabel: 'No Limit', min: 0, max: 65535 }],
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
    const type = pol ? pol.feature : (feature || 'raGuard');
    const name = textInput(pol ? pol.name : '', 'e.g. router-port'); name.maxLength = 32; name.size = 24;
    name.setAttribute('aria-label', 'Policy name');
    if (pol) name.disabled = true;
    const fieldsAt = el('div', 'acl-fsec-body form-col');
    let readers = {};
    const fill = () => {
      clear(fieldsAt);
      readers = {};
      const fsec = { body: fieldsAt };
      for (const f of FHS_POLICY_FIELDS[type] || []) readers[f.key] = fhsPolicyField(fsec, f, fhsPolicyValue(f, pol && (pol.settings || {})[f.key]));
    };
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
      if (pol && !Object.keys(set).length) { toast('Nothing changed.', 'ok'); return; }
      panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy', { feature: type, name: n, set, create: !pol }, pol ? 'Apply' : 'Add the policy', closePopoutOf(pane));
    });
    pane.appendChild(actions);
  }

  function paintFhsPoliciesPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security policies');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const view = fhsView(s, 'fhspol');
    const word = FHS_TYPE_WORDS[view];
    if (!s._ktReconcile) {
      setHeadActions(p, s.target ? [headBtn('+ Add ' + word + ' policy', () => openTabbedPopout(s, 'Add ' + word + ' Policy',
        [{ label: 'Policy', fill: (pane) => fhsPolicyForm(s, null, pane, view) }], [])),
        FHS_VLAN_TYPES.includes(view) ? headBtn('Attach Policy to VLAN', () => showPage(s, 'fhsattvlan')) : null,
        headBtn('Attach Policy to Interface', () => showPage(s, 'fhsattport'))] : null);
    }
    const fields = FHS_POLICY_FIELDS[view];
    const cellOf = (f, pol) => {
      const v = fhsPolicyValue(f, (pol.settings || {})[f.key]);
      if (v === 'inherit') return { v: 'Inherited' };
      return { v: f.opts ? (f.opts.find((o) => o.value === v) || { label: v }).label : (v === 'none' ? f.noneLabel : String(v)) };
    };
    mountInto(body, s, p, 'fhs:pol:' + view, ['Policy Name', 'Policy Type', ...fields.map((f) => f.label.replace(/\b(?!per\b|MAC\b)[a-z]/g, (c) => c.toUpperCase())), ''], (d.policies || []).filter((pol) => pol.feature === view).map((pol) => {
      const del = pol.builtin ? actBtn('Delete', () => {}, 'danger', 'The switch’s own policy') : actBtnConfirm('Delete',
        (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/policy/remove', { feature: pol.feature, name: pol.name }, 'Delete'), 'danger', 'Delete this policy');
      const edit = actBtn('Edit', () => openTabbedPopout(s, 'Edit ' + word + ' Policy', [{ label: 'Policy', fill: (pane) => fhsPolicyForm(s, pol, pane) }], []), null,
        pol.builtin ? 'The switch’s own policy' : 'Change this policy’s settings');
      if (pol.builtin) { del.disabled = true; edit.disabled = true; }
      return { key: pol.feature + ':' + pol.name, cells: [{ v: pol.name, mono: true }, { v: pol.builtin ? 'Default' : 'User Defined' }, ...fields.map((f) => cellOf(f, pol)),
        { cellNode: actGroup([edit, del]), sig: 'pol:' + JSON.stringify(pol.settings) }] };
    }));
  }

  /** The lab's own policies of a feature, as choices. */
  // The user policies of a feature: the switch's built-in ones attach themselves.
  function fhsPolicyChoices(d, feature) {
    return (d.policies || []).filter((pol) => pol.feature === feature && !pol.builtin).map((pol) => ({ label: pol.name, value: pol.name }));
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
      else nameAt.appendChild(el('span', 'card-sub', 'No ' + FHS_TYPE_WORDS[type] + ' policy yet: add one on its settings page.'));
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
      if (!name) { toast('Add a ' + FHS_TYPE_WORDS[type] + ' policy first, on its settings page.', 'error'); return; }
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
    const ports = portLagIfxs(s);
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
      const opts = fhsPolicyChoices(d, type);
      name = opts.length ? selectInput(opts, a ? a.policy : opts[0].value) : null;
      if (name) { name.setAttribute('aria-label', 'Policy name'); if (a) name.disabled = true; nameAt.appendChild(name); }
      else nameAt.appendChild(el('span', 'card-sub', 'No ' + FHS_TYPE_WORDS[type] + ' policy yet: add one on its settings page.'));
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
      if (!name) { toast('Add a ' + FHS_TYPE_WORDS[type] + ' policy first, on its settings page.', 'error'); return; }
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


  function paintFhsAttachPanel(s, body, p, key) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'fhs', 'the IPv6 first hop security policy attachments');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const vlanPage = key === 'fhsattvlan';
    const rows = vlanPage
      ? (d.policies || []).filter((pol) => !pol.builtin && (pol.vlans || []).length).map((pol) => ({ feature: pol.feature, name: pol.name, vlans: pol.vlans }))
      : (d.portAttachments || []).map((a) => Object.assign({ allVlans: (a.vlans || []).length >= 4094 }, a));
    if (!s._ktReconcile) {
      const title = vlanPage ? 'Attach a policy to VLANs' : 'Attach a policy to a port';
      setHeadActions(p, s.target ? headBtn('+ Add', () => openTabbedPopout(s, 'Add Policy Attachment',
        [{ label: 'Policy Attachment', fill: (pane) => (vlanPage ? fhsAttachVlanForm : fhsAttachPortForm)(s, d, null, pane) }], []), title) : null);
    }
    if (gateMoved(s, p, key, [rows.length > 0])) return;
    if (!rows.length) {
      if (!s._ktReconcile) {
        body.appendChild(el('div', 'empty-state', vlanPage
          ? 'No policy is attached to a VLAN: the built-in vlan_default applies on every VLAN. Add a policy on FHS Settings, then attach it here.'
          : 'No policy is attached to a port: each port takes its VLAN’s policy. Add a policy on FHS Settings, then attach it here.'));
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
      })), { filter: [{ label: 'Policy Type', kind: 'select' }] });
      return;
    }
    mountInto(body, s, p, 'fhs:attport', ['Interface', 'Policy Type', 'Policy Name', 'VLAN List', ''], rows.map((a) => ({
      key: a.feature + ':' + a.ifIndex + ':' + a.policy,
      cells: [{ v: portNameOf(s, a.ifIndex) }, { v: FHS_TYPE_WORDS[a.feature] }, { v: a.policy, mono: true },
        { v: a.allVlans ? 'All VLANs' : vlanRangeText(a.vlans) },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, FHS_TYPE_WORDS[a.feature] + ' policy ' + a.policy + ' on ' + portNameOf(s, a.ifIndex),
            [{ label: 'Policy Attachment', fill: (pane) => fhsAttachPortForm(s, d, a, pane) }], []), null, 'Change the VLANs'),
          actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/port-policy/remove', { feature: a.feature, ifIndex: a.ifIndex, name: a.policy }, 'Delete'),
            'danger', 'Detach this policy from the port', { confirmText: 'Tap again to detach' })]),
        sig: 'ap:' + (a.allVlans ? 'all' : vlanRangeText(a.vlans)) }]
    })), { filter: [{ label: 'Policy Type', kind: 'select' }] });
  }

  // ---- Neighbor binding and prefix tables ----

  function paintFhsBindingsPanel(s, body, p) {
    const d = readerReady(s, body, p, 'fhs', 'the neighbor binding table');
    if (!d) return;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not answer for IPv6 first hop security.')); return; }
    const binds = d.bindings || [];
    const prefixes = d.prefixes || [];
    const nbOn = (d.features || []).some((f) => f.key === 'binding' && (f.vlans || []).length);
    const pfx = (pageSpecOf(s, 'fhsbind') || {}).view === 'prefix';
    const shape = [binds.length > 0, prefixes.length > 0, nbOn, pfx].join();
    if (s._ktReconcile && p._fhsBindShape !== shape) { s._ktStructural = true; return; }
    p._fhsBindShape = shape;
    const exp = (sec) => (sec == null ? 'Never' : String(sec));
    fhsClearRow(s, body, p, pfx ? 'prefixes' : 'bindings');
    if (!s._ktReconcile) {
      body.appendChild(subHead(pfx ? 'IPv6 Neighbor Prefix Table' : 'IPv6 Neighbor Table', '',
        s.target ? [headBtn('+ Add', () => (pfx ? openFhsPrefix(s, null) : openFhsBinding(s, null)), pfx ? 'Add a static prefix' : 'Add a static binding')] : undefined).node);
    }
    if (pfx) {
      if (prefixes.length) fhsPrefixTable(s, body, p, prefixes, exp);
      else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No prefixes. The switch learns them from router advertisements on the VLANs neighbor binding is on for.'));
    } else if (binds.length) {
      mountInto(body, s, p, 'fhs:binds', ['VLAN ID', 'IPv6 Address', 'Interface Name', 'MAC Address', 'Origin', 'State', 'Expiry Time (Sec.)', 'TCAM Overflow', ''], binds.map((b) => ({
        key: b.vlan + ':' + b.address,
        cells: [{ v: String(b.vlan) }, { v: b.address, mono: true }, { v: b.ifIndex ? portNameOf(s, b.ifIndex) : '' }, { v: (b.mac || '').toUpperCase(), mono: true },
          { v: { static: 'Static', ndp: 'NDP', dhcp: 'DHCPv6' }[b.origin] || String(b.origin || '') },
          { v: b.state === 'tentative' ? 'Tentative' : 'Valid' }, { v: exp(b.expiresSec) }, { v: b.tcamFull ? 'Yes' : 'No' },
          { cellNode: actGroup([b.origin === 'static' && actBtn('Edit', () => openFhsBinding(s, b), null, 'Change this binding'),
            actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/binding/remove', { vlan: b.vlan, address: b.address }, 'Delete'), 'danger', 'Delete this binding')].filter(Boolean)),
          sig: JSON.stringify([b.ifIndex, b.mac, b.origin]) }]
      })), { filter: [{ label: 'VLAN ID', kind: 'vlan' }, { label: 'Interface Name', kind: 'select' }, { label: 'MAC Address', kind: 'mac' }] });
    } else if (!s._ktReconcile) {
      body.appendChild(el('div', 'card-sub', nbOn ? 'No bindings yet: the switch adds one when it sees an IPv6 host on a VLAN with neighbor binding on.'
        : 'Turn on neighbor binding for a VLAN on Neighbor Binding Settings, and the switch lists the IPv6 hosts it sees there.'));
    }
  }

  // Clear Table: the switch's four choices; Apply clears the ones picked.
  function fhsClearRow(s, body, p, table) {
    const words = { static: 'static', dynamic: 'dynamic', all: 'dynamic and static' };
    mountSettings(body, s, p, 'fhs:clear', [settingRow('clear', 'Clear table', 'Dynamic rows come back when the switch next hears from the host.',
      { cellNode: choiceSet([{ label: 'None', value: 'none' }, { label: 'Static Only', value: 'static' }, { label: 'Dynamic Only', value: 'dynamic' }, { label: 'All Dynamic & Static', value: 'all' }], 'none',
        (v, btn) => panelWrite('fhs', btn, s, '/api/fhs/clear-table', { table, which: v }, 'Clear the ' + words[v] + ' rows'), 'Clear table'), sig: 'c:' + ((s._fhs || {}).fetchedAt || 0) })]);
  }

  const fhsVlanSelect = (s, now) => {
    const ids = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => n > 0).sort((a, b) => a - b);
    const sel = selectInput(ids.map((v) => ({ label: 'VLAN ' + v, value: String(v) })), String(now || ids[0] || ''));
    sel.setAttribute('aria-label', 'VLAN ID');
    return sel;
  };

  // The tables' Add and Edit windows. A row's own address names it, so Edit
  // changes only the rest.
  function openFhsBinding(s, b) {
    const vlan = fhsVlanSelect(s, b && b.vlan), addr = textInput(b ? b.address : '', '2001:db8::1'), mac = textInput(b ? b.mac : '', '00:00:5E:00:53:01');
    addr.maxLength = 45; mac.maxLength = 17;
    const port = selectInput(portLagIfxs(s).map((i) => ({ value: String(i), label: portNameOf(s, i) })), b ? String(b.ifIndex) : undefined);
    port.setAttribute('aria-label', 'Interface');
    if (b) { vlan.disabled = true; addr.disabled = true; }
    fieldsDialog(s, b ? 'Edit IPv6 neighbor' : 'Add IPv6 neighbor', [['VLAN ID', vlan], ['IPv6 Address', addr], ['Interface', port], ['MAC Address', mac]], (btn) => {
      if (!addr.value.trim()) { toast('Enter the IPv6 address.', 'error'); addr.focus(); return; }
      if (!isValidMac(mac.value.trim())) { toast('Enter a MAC address like 00:00:5E:00:53:01.', 'error'); mac.focus(); return; }
      panelWrite('fhs', btn, s, '/api/fhs/binding', { vlan: Number(vlan.value), address: addr.value.trim(), ifIndex: Number(port.value), mac: mac.value.trim() }, b ? 'Change the binding' : 'Add the binding');
    });
  }
  function openFhsPrefix(s, x) {
    const vlan = fhsVlanSelect(s, x && x.vlan), pre = textInput(x ? x.prefix : '', '2001:db8::'), len = numberBox(x ? x.length : 64, 0, 128, 'Prefix length');
    pre.maxLength = 45;
    const auto = enableBox(!!x && x.autoconfig, 'Autoconfig');
    if (x) { vlan.disabled = true; pre.disabled = true; len.disabled = true; }
    fieldsDialog(s, x ? 'Edit IPv6 neighbor prefix' : 'Add IPv6 neighbor prefix', [['VLAN ID', vlan], ['IPv6 Prefix', pre], ['Prefix Length', len, rangeHint(0, 128)], ['Autoconfig', auto.node]], (btn) => {
      if (!pre.value.trim()) { toast('Enter the IPv6 prefix.', 'error'); pre.focus(); return; }
      if (len.value === '' || !len.checkValidity()) { toast('The prefix length must be a whole number from 0 to 128.', 'error'); len.focus(); return; }
      panelWrite('fhs', btn, s, '/api/fhs/prefix', { vlan: Number(vlan.value), prefix: pre.value.trim(), length: Number(len.value), autoconfig: auto.on() }, x ? 'Change the prefix' : 'Add the prefix');
    });
  }

  // The Neighbor Prefix Table page.
  function fhsPrefixTable(s, body, p, prefixes, exp) {
    mountInto(body, s, p, 'fhs:prefixes', ['VLAN ID', 'IPv6 Prefix', 'Prefix Length', 'Origin', 'Autoconfig', 'Expiry Time (Sec.)', ''], prefixes.map((x) => ({
      key: x.vlan + ':' + x.prefix + '/' + x.length,
      cells: [{ v: String(x.vlan) }, { v: x.prefix, mono: true }, { v: String(x.length) }, { v: x.origin === 'static' ? 'Static' : 'Dynamic' },
        { v: x.autoconfig ? 'Enabled' : 'Disabled' }, { v: exp(x.expiresSec) },
        { cellNode: actGroup([x.origin === 'static' && actBtn('Edit', () => openFhsPrefix(s, x), null, 'Change this prefix'),
          actBtnConfirm('Delete', (e) => panelWrite('fhs', e.currentTarget, s, '/api/fhs/prefix/remove', { vlan: x.vlan, prefix: x.prefix, length: x.length }, 'Delete'), 'danger', 'Delete this prefix')].filter(Boolean)),
        sig: JSON.stringify([x.autoconfig, x.origin]) }]
    })), { filter: [{ label: 'VLAN ID', kind: 'vlan' }] });
  }

  // ---- FHS Statistics ----

  function paintFhsStatsPanel(s, body, p) {
    refreshBar(s, body, p);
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
    const ports = portLagIfxs(s);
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
    if (got.error) { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read ' + portNameOf(s, ifIndex) + ' in VLAN ' + vlan + ': ' + got.error))); return; }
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
