  // =================================================================
  // 30-switch-security.js: The Switching security panel and the port
  // popout's Security tab: IGMP and MLD snooping with the IGMP snooping
  // querier, DHCP snooping and ARP inspection (switch-security.js).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Spanning tree settings. The data rides the server collection as
  // `security` (module-collection.js).
  //
  // s._secSet = { data, fetchedAt, loading, liveAt, collected }

  const secQuerierAddr = (a) => (!a || a === '255.255.255.255' ? 'automatic' : a);
  const secPorts = (s, list) => (list && list.length ? list.map((n) => portNameOf(s, n)).join(', ') : '');
  const closePopoutOf = (pane) => () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

  // ---- the multicast VLAN popout ----

  // The Edit dialog of IGMP Snooping or MLD Snooping, for one VLAN.
  function openSnoopVlan(s, vlan, fam) {
    const d = (s._secSet && s._secSet.data) || {}, v4 = fam === 'IGMP';
    const v = (((v4 ? d.igmp : d.mld) || {}).vlans || []).find((x) => x.vlan === vlan);
    const q = (((v4 ? d.igmp : d.mld) || {}).queriers || []).find((x) => x.vlan === vlan);
    const last = v && v.lastMember != null ? choicePick([{ label: 'Use Query Robustness (' + (v.lastMemberInUse || 2) + ')', value: '0' }, { label: 'User Defined', value: 'user' }], v.lastMember ? 'user' : '0', 'Last member query counter') : null;
    const lastBox = numberBox(String((v && v.lastMember) || ''), 1, 7, 'Last member query counter, user defined');
    const fields = [['VLAN ID', el('span', null, vlanLabel(s, vlan))]];
    const box = {};
    const add = (key, title, on) => { box[key] = enableBox(on, title); fields.push([title, box[key].node]); };
    if (v) {
      add('enabled', fam + ' snooping status', v.enabled);
      add('routerLearn', 'MRouter ports auto learn', v.routerLearn);
      add('immediateLeave', 'Immediate leave', v.immediateLeave);
      if (last) {
        last.node.appendChild(lastBox);
        const sync = () => { lastBox.disabled = last.value() !== 'user'; };
        last.onChange(sync); sync();
        fields.push(['Last member query counter', last.node, rangeHint(1, 7)]);
      }
    }
    let ver, from, addr;
    if (q) {
      add('q', fam + ' querier status', q.enabled);
      add('election', fam + ' querier election', q.election);
      const [lo, hi] = v4 ? [2, 3] : [1, 2];
      ver = choicePick([lo, hi].map((n) => ({ label: 'v' + n, value: String(n) })), String(q.version === hi ? hi : lo), fam + ' querier version');
    }
    if (q && !v4) fields.push(['MLD querier version', ver.node]);
    if (q && v4) {
      const own = q.address && q.address !== '255.255.255.255' ? q.address : '';
      from = choicePick([{ label: 'Auto', value: 'auto' }, { label: 'User Defined', value: 'user' }], own ? 'user' : 'auto', 'Querier source IP address');
      addr = textInput(own, '192.0.2.1'); addr.size = 16; addr.setAttribute('aria-label', 'Querier source IP address, user defined');
      from.node.appendChild(addr);
      const sync = () => { addr.disabled = from.value() !== 'user'; };
      from.onChange(sync); sync();
      fields.push(['IGMP querier version', ver.node], ['Querier source IP address', from.node, q.active ? 'Sending queries now from ' + secQuerierAddr(q.activeAddress) + '.' : 'Not sending queries now.']);
    }
    fieldsDialog(s, 'VLAN ' + vlan + ' · ' + fam + ' snooping', fields, (btn) => {
      const steps = [];
      if (v) {
        const b = {};
        for (const k of ['enabled', 'routerLearn', 'immediateLeave']) if (box[k].on() !== !!v[k]) b[k] = box[k].on();
        if (last) {
          const n = last.value() === 'user' ? Number(lastBox.value) : 0;
          if (last.value() === 'user' && (!lastBox.value || !lastBox.checkValidity())) { toast('The last member query counter must be 1 to 7.', 'error'); return; }
          if (n !== v.lastMember) b.lastMember = n;
        }
        if (Object.keys(b).length) steps.push(['/api/security/snoop-vlan', Object.assign({ family: v4 ? 'ipv4' : 'ipv6', vlan }, b)]);
      }
      if (q) {
        const b = {}, a = from && from.value() === 'user' ? addr.value.trim() : '';
        if (from && from.value() === 'user' && !isIpv4(a)) { toast('The address must be an IPv4 address like 192.0.2.1, or choose Auto.', 'error'); return; }
        if (box.q.on() !== !!q.enabled) b.enabled = box.q.on();
        if (from && (a || '255.255.255.255') !== (q.address || '255.255.255.255')) b.address = a;
        if (Number(ver.value()) !== q.version) b.version = Number(ver.value());
        if (box.election.on() !== !!q.election) b.election = box.election.on();
        if (Object.keys(b).length) steps.push(['/api/security/querier', Object.assign({ family: v4 ? 'ipv4' : 'ipv6', vlan }, b)]);
      }
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('security', btn, s, steps, 'Apply');
    });
  }

  // The same for several VLANs.
  function openSnoopVlans(s, vlans, fam) {
    const v4 = fam === 'IGMP', x = ((s._secSet.data || {})[v4 ? 'igmp' : 'mld']) || {}, family = v4 ? 'ipv4' : 'ipv6';
    const snoop = (x.vlans || []).filter((r) => vlans.includes(r.vlan)), asks = (x.queriers || []).filter((r) => vlans.includes(r.vlan));
    const flags = ['enabled', 'routerLearn', 'immediateLeave'], ownAddr = (a) => a || '255.255.255.255';
    editSeveral(s, 'security', 'Edit ' + fam + ' Snooping', 'VLAN ID', vlans.map(String), [
      { id: 'enabled', label: fam + ' snooping status', opts: ON_OFF }, { id: 'routerLearn', label: 'MRouter ports auto learn', opts: ON_OFF }, { id: 'immediateLeave', label: 'Immediate leave', opts: ON_OFF },
      { id: 'lastMember', label: 'Last member query counter', list: true, opts: [{ label: 'Use Query Robustness', value: '0' }].concat([1, 2, 3, 4, 5, 6, 7].map((n) => ({ label: String(n), value: String(n) }))) },
      { id: 'querier', label: fam + ' querier status', opts: ON_OFF }, { id: 'election', label: fam + ' querier election', opts: ON_OFF },
      { id: 'version', label: fam + ' querier version', opts: (v4 ? [2, 3] : [1, 2]).map((n) => ({ label: 'v' + n, value: String(n) })) }]
      .concat(v4 ? [{ id: 'address', label: 'Querier source IP address', text: 'An IPv4 address, or Auto' }] : []), (want) => {
      const steps = [];
      for (const r of snoop) {
        const b = onOffDiff(r, want, flags);
        if (want.lastMember != null && Number(want.lastMember) !== r.lastMember) b.lastMember = Number(want.lastMember);
        if (Object.keys(b).length) steps.push(['/api/security/snoop-vlan', Object.assign({ family, vlan: r.vlan }, b)]);
      }
      for (const r of asks) {
        const b = onOffDiff(r, { enabled: want.querier, election: want.election }, ['enabled', 'election']);
        if (want.version != null && Number(want.version) !== r.version) b.version = Number(want.version);
        if (want.address != null) { const a = /^auto$/i.test(want.address) ? '' : want.address; if (ownAddr(a) !== ownAddr(r.address)) b.address = a; }
        if (Object.keys(b).length) steps.push(['/api/security/querier', Object.assign({ family, vlan: r.vlan }, b)]);
      }
      return steps;
    }, { check: (want) => (want.address != null && !/^auto$/i.test(want.address) && !isIpv4(want.address) ? 'The address must be an IPv4 address like 192.0.2.1, or Auto.' : '') });
  }

  // ---- lock-out guards (MODULE-STANDARD §B6) ----

  // Does ARP inspection (on, or about to be) check the management VLAN?
  function arpInspectsManagement(s, d, opts) {
    const arp = (d && d.arp) || {};
    const mv = managementVlan(s);
    if (mv == null) return false;
    const enabled = opts && opts.enabled != null ? opts.enabled : !!arp.enabled;
    const inVlan = opts && opts.vlanOn != null ? opts.vlanOn : (arp.vlans || []).some((x) => x.vlan === mv);
    return enabled && inVlan;
  }
  // Is some uplink port trusted for ARP inspection?
  const arpTrustsAnUplink = (s, d) => ((d && d.arp && d.arp.trusted) || []).some((ifx) => !!uplinkOf(s, ifx));
  // Why turning ARP inspection on (globally, or on `vlan`) is locked, or null.
  function arpLockReason(s, d, change) {
    if (!arpInspectsManagement(s, d, change) || arpTrustsAnUplink(s, d)) return null;
    return 'ARP inspection would check the management VLAN with no uplink port trusted, which could cut this app off from the switch. Trust the uplink port for ARP inspection first.';
  }

  // ---- the port popout's trusted port, on its Security tab: DHCP snooping, ARP inspection, IP source guard ----

  function buildSecPort(s, ifx, pane, only) {
    const d = (s._secSet && s._secSet.data) || {};
    const dhcpT = ((d.dhcp && d.dhcp.trusted) || []).includes(ifx);
    const arpT = ((d.arp && d.arp.trusted) || []).includes(ifx);
    const sec = formSection('Trusted port');
    const show = (k) => !only || only === k;
    const dhcp = wordsInput([{ label: 'Yes', value: '1' }, { label: 'No', value: '0' }], dhcpT ? '1' : '0');
    const arp = wordsInput([{ label: 'Yes', value: '1' }, { label: 'No', value: '0' }], arpT ? '1' : '0');
    const ipsgOn = ((d.ipsg && d.ipsg.ports) || []).includes(ifx);
    const ipsg = onOffSelect(ipsgOn);
    // Locked on a port that faces another switch or router: its traffic is
    // not from DHCP clients, and it likely carries this app's connection.
    const uplink = uplinkOf(s, ifx);
    if (uplink && !ipsgOn) ipsg.disabled = true;
    // Untrusting an uplink for ARP while ARP inspection checks the
    // management VLAN would drop the ARP this app's connection needs.
    const arpLocked = uplink && arpT && arpInspectsManagement(s, d);
    if (arpLocked) arp.disabled = true;
    dhcp._radios = arp._radios = true;
    if (show('dhcp')) sec.body.appendChild(field(only ? 'Trusted interface' : 'DHCP snooping trusted interface', dhcp));
    if (show('arp')) sec.body.appendChild(field(only ? 'Trusted interface' : 'ARP inspection trusted interface', arp));
    if (show('ipsg')) sec.body.appendChild(field('IP source guard', ipsg));
    if (only !== 'ipsg') sec.body.appendChild(el('div', 'card-sub', 'Trust the ports toward your DHCP server and your other switches. On a port that is not trusted, the switch ' +
      (only === 'dhcp' ? 'drops DHCP server replies.' : (only === 'arp' ? 'checks ARP packets.' : 'drops DHCP server replies and checks ARP packets.'))));
    if (show('ipsg')) sec.body.appendChild(el('div', 'card-sub', 'IP source guard drops traffic from an address that DHCP snooping did not hand to the device on this port.'));
    if (show('ipsg') && uplink && !ipsgOn) sec.body.appendChild(el('div', 'card-sub', 'IP source guard is locked here: this port faces ' + uplink + ', so it likely carries this app’s connection to the switch.'));
    if (show('arp') && arpLocked) sec.body.appendChild(el('div', 'sw-warn', 'ARP trust is locked here: this port faces ' + uplink + ' and ARP inspection checks the management VLAN, so untrusting it could cut this app off from the switch.'));
    const { actions, apply } = applyActions('Apply');
    withConfirm(apply, (e) => {
      const steps = [];
      const wantD = dhcp.value === '1', wantA = arp.value === '1', wantI = ipsg.value === '1';
      if (wantD !== dhcpT) steps.push(['/api/security/dhcp-trust', { ifIndex: ifx, on: wantD }]);
      if (wantA !== arpT) steps.push(['/api/security/arp-trust', { ifIndex: ifx, on: wantA }]);
      if (wantI !== ipsgOn) steps.push(['/api/security/ipsg-port', { ifIndex: ifx, on: wantI }]);
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('security', e.currentTarget, s, steps, 'Apply', closePopoutOf(pane));
    }, { when: () => !ipsgOn && ipsg.value === '1', danger: true,
      confirmText: 'Tap again to apply', explain: 'Devices on this port with a fixed address lose their connection.' });
    sec.body.appendChild(actions);
    pane.appendChild(sec.sec);
    if (d.dhcp && !d.dhcp.enabled && d.arp && !d.arp.enabled) {
      pane.appendChild(el('div', 'card-sub', 'DHCP snooping and ARP inspection are both off, so trust has no effect until one is turned on.'));
    }
  }

  function secPortTab(s, ifx, only) {
    return { label: only ? 'Interface Settings' : 'Trusted port', sub: '', fill: (pane) => panelLoaded(s, 'security', pane, () => buildSecPort(s, ifx, pane, only)) };
  }

  // ---- the panels ----

  // The security reader's data, or null after saying why there is none yet.
  // Shared by the DHCP snooping and ARP inspection panel and Multicast
  // snooping, which both draw from s._secSet.
  function secReady(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the switching security settings.')); return null; }
    s._secSet = s._secSet || {};
    if (!s._ktReconcile) panelEnsure(s, 'security');
    const d = s._secSet.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._secShape !== shape) { s._ktStructural = true; return null; }
    p._secShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return null; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the switching security settings: ' + d.error))); return null; }
    return d;
  }

  // A switch-wide setting with its switch: turning it on or off writes
  // `field` to `url` at once (B8: a danger setting asks twice to turn off).
  function secSwitchRow(s, key, title, desc, on, url, field, word, danger) {
    return settingRow(key, title, desc, toggleCell(on, (btn) => panelWrite('security', btn, s, url, { [field]: !on }, (on ? 'Turn off ' : 'Turn on ') + word),
      { danger, label: title }));
  }

  // A sub-heading, built on a full paint only.
  const secSub = (s, body, title, note, actions) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, actions).node); };

  // One reader, shown a part at a time (BUILTIN `pages`, 04-health.js) on
  // the pages the switch's own web page has each part on: DHCP snooping on
  // IPv4 Configuration > DHCP Snooping/Relay, ARP inspection on Security >
  // ARP Inspection and IP source guard on Security > IP Source Guard. Each
  // part is a sub-heading named as the switch's page for it.
  // rlIpArpInspectLogInterval's value for no message at all.
  const ARP_LOG_NEVER = 4294967295;
  function paintSecurityPanel(s, body, p) {
    const d = secReady(s, body, p);
    if (!d) return;
    const dhcp = d.dhcp || {}, arp = d.arp || {}, ipsg = d.ipsg || {};
    const vlans = d.vlanIds || [];
    const page = pageKey(s);

    // The trusted ports, in the header: the one thing to get right first.
    // On the DHCP page they are DHCP snooping's, on the ARP pages ARP
    // inspection's; IP source guard has none.
    const trusted = /^arp/.test(page) ? (arp.trusted || []) : (/^ipsg/.test(page) ? null : (dhcp.trusted || []));
    if (trusted) {
      const tp = el('span');
      tp.appendChild(document.createTextNode(trusted.length === 1 ? 'Trusted port: ' : 'Trusted ports: '));
      tp.appendChild(el('span', 'mono', trusted.length ? trusted.slice().sort((x, y) => x - y).map((x) => portNameOf(s, x)).join(', ') : 'none'));
      setHeadActions(p, tp);
    } else setHeadActions(p);

    // Hidden until on (A5): DHCP snooping's and ARP inspection's own
    // options show only while each is on. The fixed-address lists stay:
    // they are made before ARP inspection is turned on, or it cuts those
    // devices off.
    const dOff = dhcp.enabled === false, aOff = arp.enabled === false;
    const dKept = [dOff && dhcp.verifyMac === false && 'the client MAC is not checked', dOff && dhcp.file && 'bindings kept in a file on flash', dOff && dhcp.passThrough && 'option 82 passed through'];
    const aKept = [aOff && arp.validation && 'MAC and IP checked in each ARP packet'];
    const relay = ((s[SERVER_PANELS.dhcp.state] || {}).data || {}).relay || {};
    const servers = page === 'dhcpsrv' && relay.enabled ? relay.servers || [] : null;
    if (gateMoved(s, p, 'sec', [dOff, aOff, dKept, aKept, servers && servers.length])) return;

    // ---- DHCP Snooping/Relay: DHCP snooping ----
    mountSettings(body, s, p, 'sec:sw', [
      secSwitchRow(s, 'd:on', 'DHCP snooping status', 'Only trusted ports may answer DHCP requests, which stops a rogue DHCP server.',
        dhcp.enabled, '/api/security/dhcp', 'enabled', 'DHCP snooping', true)
    ].concat(dOff ? [] : [
      secSwitchRow(s, 'd:o82', 'Option 82 pass through', 'Keeps option 82 information another switch already added when passing a DHCP request on, and accepts such requests on untrusted ports.',
        dhcp.passThrough, '/api/security/dhcp', 'passThrough', 'option 82 pass through'),
      secSwitchRow(s, 'd:mac', 'Verify MAC address', 'Drops a DHCP request whose client address does not match the sender.',
        dhcp.verifyMac, '/api/security/dhcp', 'verifyMac', 'the MAC check'),
      secSwitchRow(s, 'd:file', 'Backup database', 'Keeps the bindings in a file on flash, so the addresses handed out survive a restart.',
        dhcp.file, '/api/security/dhcp', 'file', 'the bindings file')
    ]));
    if (dOff && !s._ktReconcile) body.appendChild(offNote('Turn on DHCP snooping to see its options', dKept));
    if (servers) paintDhcpServers(s, body, p, servers);
    // ---- DHCP Snooping/Relay: Interface Settings ----
    // The VLANs that relay DHCP (the dhcp reader) or snoop on it, in one
    // table as on the switch: Add names a VLAN, Delete turns both off.
    if (page === 'dhcpif' && !s._ktReconcile) { s[SERVER_PANELS.dhcp.state] = s[SERVER_PANELS.dhcp.state] || {}; panelEnsure(s, 'dhcp'); }
    const dOn = new Set(dhcp.vlans || []), rOn = new Set(relay.vlans || []);
    const svi = new Map(ipv4Addresses(s).map((a) => [Number(a.ifIndex), a.pref ? a.ip + '/' + a.pref : a.ip]));
    const dvSteps = (v, r, d1) => [].concat(r !== rOn.has(v) ? [['/api/dhcp/relay-vlan', { vlan: v, on: r }]] : [], d1 !== dOn.has(v) ? [['/api/security/dhcp-vlan', { vlan: v, on: d1 }]] : []);
    const both = (btn, steps, what) => panelWriteAll('security', btn, s, steps, what, () => panelLoad(s, 'dhcp'));
    secSub(s, body, 'DHCP Interfaces Table', 'The VLANs the switch relays DHCP requests from, and those DHCP snooping watches.');
    const dvForm = (v, title) => {
      const pick = v == null ? selectInput(vlans.map((x) => ({ label: vlanLabel(s, x), value: String(x) })), String(vlans[0])) : el('span', null, vlanLabel(s, v));
      const r = enableBox(v != null && rOn.has(v), 'DHCP relay'), d1 = enableBox(v != null && dOn.has(v), 'DHCP snooping');
      const read = () => (v == null ? Number(pick.value) : v);
      const show = () => { r.set(rOn.has(read())); d1.set(dOn.has(read())); };
      if (v == null) { pick.setAttribute('aria-label', 'Interface'); pick.addEventListener('change', show); }
      return [title, [['Interface', pick], ['DHCP relay', r.node], ['DHCP snooping', d1.node]], (btn) => {
        const steps = dvSteps(read(), r.on(), d1.on());
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        both(btn, steps, 'Apply');
      }, { confirm: { when: () => (rOn.has(read()) && !r.on()) || (dOn.has(read()) && !d1.on()), danger: true, confirmText: 'Tap again to turn off', explain: 'Devices on a VLAN that stops relaying get no address from a server on another network.' } }];
    };
    if (vlans.length) addDialog(s, body, ...dvForm(null, 'Add interface'));
    const dv = vlans.filter((v) => rOn.has(v) || dOn.has(v));
    if (gateMoved(s, p, 'dvlans', !!dv.length)) return;
    if (dv.length) {
      mountInto(body, s, p, 'sec:dvlans', ['Interface', 'Interface IP address', 'DHCP relay', 'DHCP snooping', ''], dv.map((v) => ({
        key: 'v:' + v,
        cells: [{ v: vlanLabel(s, v) }, { v: svi.get(99999 + v) || 'None', mono: svi.has(99999 + v) }, onOffCell(rOn.has(v)), onOffCell(dOn.has(v)),
          { cellNode: actGroup([actBtn('Edit', () => fieldsDialog(s, ...dvForm(v, 'VLAN ' + v)), null, 'Change DHCP on this VLAN'),
            actBtnConfirm('Delete', (e) => both(e.currentTarget, dvSteps(v, false, false), 'Delete'), 'danger', 'Turn DHCP relay and snooping off on this VLAN',
              { confirmText: 'Tap again to turn off', explain: 'Devices on a VLAN that stops relaying get no address from a server on another network.' })]), sig: 'chg:' + rOn.has(v) + dOn.has(v) }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No VLAN relays or snoops on DHCP.'));
    // DHCP Snooping Binding Database: the addresses handed out, with Add,
    // Delete and Clear Dynamic as the switch's page has them.
    const bindList = dhcp.bindings || [];
    if (s._ktReconcile && !!p._dhcpBinds !== !!bindList.length) s._ktStructural = true;
    p._dhcpBinds = bindList.length;
    secSub(s, body, 'Binding Database Table', 'The DHCP snooping bindings: the address each device got, and the port and VLAN it is on.',
      s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add a DHCP snooping binding', [secBindTab(s)], []), 'Add a binding by hand'),
        actBtnConfirm('Clear dynamic', (e) => panelWrite('security', e.currentTarget, s, '/api/security/dhcp-binding/clear', {}, 'Clear the dynamic bindings'),
          'danger', 'Clear every binding DHCP snooping learned', { confirmText: 'Tap again to clear' })] : []);
    if (!bindList.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No bindings yet.'));
    } else {
      mountInto(body, s, p, 'sec:bind', ['VLAN ID', 'MAC address', 'IP address', 'Interface', 'Type', 'Lease time', ''], bindList.map((b) => ({
        key: 'b:' + b.vlan + ':' + b.mac,
        cells: [{ v: String(b.vlan) }, { v: b.mac }, { v: b.ip || '' }, { v: b.ifIndex ? portNameOf(s, b.ifIndex) : '' }, { v: sentenceCase(b.type || '') },
          { v: b.lease == null || b.lease === 4294967295 ? 'Never ends' : durWords(b.lease) },
          s.target ? { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('security', e.currentTarget, s, '/api/security/dhcp-binding/delete',
            { vlan: b.vlan, mac: b.mac }, 'Delete the binding'), 'danger', 'Delete this binding', { confirmText: 'Tap again to delete' })]), sig: 'del' } : { v: '' }]
      })), { filter: [{ label: 'VLAN ID', kind: 'vlan' }, { label: 'MAC Address', kind: 'mac', col: 'MAC address' }, { label: 'IP Address', kind: 'text', col: 'IP address' }, { label: 'Interface', kind: 'select' }] });
    }

    // ---- Security > ARP Inspection > Properties ----
    secSub(s, body, 'ARP Inspection Properties', '');
    mountSettings(body, s, p, 'sec:arp', [
      (() => {
        const why = !arp.enabled ? arpLockReason(s, d, { enabled: true }) : null;
        if (!why) return secSwitchRow(s, 'a:on', 'ARP inspection status', 'Drops ARP that claims an address the device wasn’t given.',
          arp.enabled, '/api/security/arp', 'enabled', 'ARP inspection', true);
        return settingRow('a:on', 'ARP inspection status', 'Drops ARP that claims an address the device wasn’t given. ' + why,
          toggleCell(arp.enabled, () => {}, { disabled: true, title: why, label: 'ARP inspection status' }));
      })()
    ].concat(aOff ? [] : [
      secSwitchRow(s, 'a:val', 'ARP packet validation', 'Also drops ARP whose addresses don’t match the packet around it.',
        arp.validation, '/api/security/arp', 'validation', 'the packet check'),
      settingRow('a:log', 'Log buffer interval', 'Seconds between the log messages about the ARP packets the switch drops.',
        arp.logInterval == null ? { v: 'Not reported' } : { cellNode: numberSet(arp.logInterval, 0, 86400,
          (n, btn) => panelWrite('security', btn, s, '/api/security/arp', { logInterval: n }, 'Log buffer interval'),
          'Log buffer interval', { unit: 'sec', dflt: 5, preset: { label: 'Never', value: ARP_LOG_NEVER }, own: 'Retry Frequency' }), sig: 'al:' + arp.logInterval })
    ]));
    if (aOff && !s._ktReconcile) body.appendChild(offNote('Turn on ARP inspection to see its options', aKept));

    // ---- Security > ARP Inspection > ARP Access Control ----
    const lists = arp.lists || [];
    const names = Array.from(new Set(lists.map((r) => r.name)));
    if (gateMoved(s, p, 'arplists', !!lists.length)) return;
    // The list a VLAN uses cannot go while the VLAN names it.
    const usedBy = (n) => (arp.vlans || []).filter((v) => v.list === n).map((v) => v.vlan);
    const ruleForm = (title, name) => {
      const ip = textInput('', '192.0.2.10'); ip.size = 16;
      const mac = textInput('', '02:00:5e:10:00:01'); mac.size = 18;
      name.setAttribute('aria-label', 'ARP access control name'); ip.setAttribute('aria-label', 'IP address'); mac.setAttribute('aria-label', 'MAC address');
      addDialog(s, body, title, [['ARP access control name', name], ['IP address', ip], ['MAC address', mac]], (btn) => {
        if (!name.value.trim() || !ip.value.trim() || !mac.value.trim()) { toast('Enter a name, an IP address and a MAC address.', 'error'); return; }
        panelWrite('security', btn, s, '/api/security/arp-list/add', { name: name.value.trim(), ip: ip.value.trim(), mac: mac.value.trim() }, title);
      });
    };
    secSub(s, body, 'ARP Access Control Table', 'Lists of devices with a fixed address, which pass ARP inspection without a DHCP binding.');
    if (!s._ktReconcile) { const name = textInput('', ''); name.size = 20; name.maxLength = 32; ruleForm('Add ARP access control', name); }
    if (names.length) {
      mountInto(body, s, p, 'sec:anames', ['ARP access control name', 'Rules', ''], names.map((n) => {
        const on = usedBy(n);
        const del = actBtnConfirm('Delete', (e) => panelWriteAll('security', e.currentTarget, s, lists.filter((r) => r.name === n).map((r) => ['/api/security/arp-list/remove', { name: n, ip: r.ip }]), 'Delete'),
          'danger', on.length ? 'In use on VLAN ' + on.join(', ') + ': take it off there first' : 'Delete this list and its rules');
        if (on.length) del.disabled = true;
        return { key: 'n:' + n, cells: [{ v: n, mono: true }, { v: String(lists.filter((r) => r.name === n).length), mono: true }, { cellNode: actGroup([del]), sig: 'rm:' + on.join() }] };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No list is set up.'));
    secSub(s, body, 'ARP Access Control Rule Table', '');
    if (names.length) {
      if (!s._ktReconcile) ruleForm('Add rule', selectInput(names.map((n) => ({ label: n, value: n })), names[0]));
      mountInto(body, s, p, 'sec:alists', ['ARP access control name', 'IP address', 'MAC address', ''], lists.map((r) => ({
        key: 'l:' + r.name + ':' + r.ip,
        cells: [{ v: r.name, mono: true }, { v: r.ip, mono: true }, { v: r.mac || '', mono: true },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('security', e.currentTarget, s, '/api/security/arp-list/remove', { name: r.name, ip: r.ip }, 'Delete'), 'danger', 'Delete this rule')]), sig: 'rm' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No rule is set up. Add a list on the ARP Access Control page first.'));

    // ---- Security > ARP Inspection > VLAN Settings ----
    const aBy = new Map((arp.vlans || []).map((r) => [r.vlan, r]));
    secSub(s, body, 'VLAN Settings Table', 'ARP inspection only checks the VLANs turned on here, against the ARP access control each names.');
    const vlanChange = (v) => ({ cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'VLAN ' + v + ' · ARP inspection', [secDvlanTab(s, v)], []), null, 'Change ARP inspection on this VLAN')]), sig: 'chg' });
    mountInto(body, s, p, 'sec:avlans', ['VLAN', 'ARP inspection', 'ARP access control name', 'Forwarded', 'Dropped', 'Wrong MAC or IP', ''], vlans.map((v) => {
      const a = aBy.get(v);
      const n = (x) => (!a ? '' : (x == null ? 'Not reported' : String(x)));
      return {
        key: 'v:' + v,
        cells: [{ v: vlanLabel(s, v) }, onOffCell(!!a), { v: a && a.list ? a.list : 'None' },
          { v: n(a && a.forwarded) }, { v: n(a && a.dropped) }, { v: n(a && a.mismatched) }, vlanChange(v)]
      };
    }));

    // ---- Security > IP Source Guard > Properties ----
    secSub(s, body, 'IP Source Guard Properties', dOff ? 'DHCP snooping must be on for IP source guard to operate. It is off now.' : '');
    mountSettings(body, s, p, 'sec:ipsgsw', [
      secSwitchRow(s, 'i:on', 'IP source guard status', 'Drops traffic from an address DHCP snooping did not hand out, on the ports where it is on.',
        ipsg.enabled, '/api/security/ipsg', 'enabled', 'IP source guard', true)
    ]);

    // ---- Security > IP Source Guard > Binding Database ----
    const binds = ipsg.bindings || [];
    if (s._ktReconcile && !!p._ipsgBinds !== !!binds.length) s._ktStructural = true;
    p._ipsgBinds = binds.length;
    const retryNow = headBtn('Retry Now', (e) => panelWrite('security', e.currentTarget, s, '/api/security/ipsg', { retryNow: true }, 'Retry now'), 'Try again to put the inactive addresses in the hardware');
    secSub(s, body, 'IP Source Guard Binding Database', '', s.target ? [retryNow] : undefined);
    mountSettings(body, s, p, 'sec:ipsgdb', [
      settingRow('i:fmt', 'Supported IP format', '', { v: 'Version 4' }),
      settingRow('i:tcam', 'TCAM resources consumed', 'The hardware rules IP source guard uses now.', { v: grouped(ipsg.rules || 0), mono: true }),
      settingRow('i:retry', 'Insert inactive', 'How often the switch tries again to add an address that had no room in the hardware.',
        ipsg.retrySec == null ? { v: 'Not reported' } : { cellNode: numberSet(ipsg.retrySec, 10, 600, (n, btn) => panelWrite('security', btn, s, '/api/security/ipsg', { retrySec: n }, 'Set the retry frequency'),
          'Retry frequency', { unit: 'sec', dflt: 60, preset: { label: 'Never', value: 0 }, own: 'Retry Frequency' }), sig: 'ir:' + ipsg.retrySec })
    ]);
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', binds.length ? 'The addresses each port with IP source guard lets through.' : 'No address is bound to a port yet.'));
    if (binds.length) {
      mountInto(body, s, p, 'sec:ipsg', ['VLAN ID', 'MAC address', 'IP address', 'Interface', 'Status', 'Type', 'Reason'], binds.map((b) => ({
        key: 'i:' + b.ifIndex + ':' + b.ip + ':' + b.vlan, vlan: b.vlan,
        cells: [{ v: vlanLabel(s, b.vlan) }, { v: b.mac || '', mono: true }, { v: b.ip, mono: true }, { v: portNameOf(s, b.ifIndex), mono: true },
          b.active ? { pill: 'good', v: 'Active' } : { pill: true, v: 'Inactive' }, { v: sentenceCase(b.type || '') }, { v: b.active ? '' : (b.reason || '') }]
      })), { filter: [{ label: 'VLAN ID', kind: 'vlan', of: (r) => r.vlan }, { label: 'MAC Address', kind: 'mac', col: 'MAC address' }, { label: 'IP Address', kind: 'text', col: 'IP address' }, { label: 'Interface', kind: 'select' }] });
    }
  }

  // Multicast > IGMP Snooping, MLD Snooping and IGMP/MLD Snooping IP Multicast
  // Group: one reader, one page each (BUILTIN `pages`, by `view`).
  function paintMulticastPanel(s, body, p) {
    const d = secReady(s, body, p);
    if (!d) return;
    const view = (pageSpecOf(s, 'multicast') || {}).view || 'IGMP';
    if (view === 'groups') { paintMcGroups(s, body, p, d); return; }
    const v4 = view === 'IGMP', x = (v4 ? d.igmp : d.mld) || {};
    const off = x.enabled === false;
    if (gateMoved(s, p, 'snoop', [off, !!x.querier])) return;
    const row = (key, title, desc, on, field, word) => settingRow(key, title, desc,
      toggleCell(on, (btn) => panelWrite('security', btn, s, '/api/security/multicast', { [field]: !on }, (on ? 'Turn off ' : 'Turn on ') + word), { label: title }));
    mountSettings(body, s, p, 'mc:' + view, [v4
      ? row('g:igmp', 'IGMP snooping status', 'Sends IPv4 multicast, such as video streams, only to the ports that asked for it. It works while Bridge Multicast Filtering is on.', x.enabled, 'enabled', 'IGMP snooping')
      : row('g:mld', 'MLD snooping status', 'Sends IPv6 multicast only to the ports that asked for it. It works while Bridge Multicast Filtering is on.', x.enabled, 'mld', 'MLD snooping')
    ].concat(off ? [] : [
      // The querier is part of snooping: hidden until on (A5).
      row('g:querier', view + ' querier status', 'Asks who wants multicast when no router on the VLAN does.', x.querier, v4 ? 'querier' : 'mldQuerier', 'the querier')
    ]));
    if (off && !s._ktReconcile) body.appendChild(offNote('Turn on ' + view + ' snooping to set its querier', [x.querier && 'the querier is on']));
    const by = new Map((x.vlans || []).map((r) => [r.vlan, r]));
    const qBy = new Map((x.queriers || []).map((r) => [r.vlan, r]));
    secSub(s, body, view + ' Snooping Table', 'Snooping works on a VLAN when it is on for both the switch and that VLAN. Operational is what the switch does now.');
    const pair = ['Administrative', 'Operational'];
    mountInto(body, s, p, 'sec:mvlans:' + view, ['VLAN ID'].concat(pair, ['MRouter ports auto learn', 'Immediate leave'], pair, pair, [view + ' querier election'], pair, v4 ? pair : [], ['Router ports', '']),
      (d.vlanIds || []).filter((v) => by.has(v) || qBy.has(v)).map((v) => {
        const a = by.get(v) || {}, q = qBy.get(v) || {};
        const num = (n, zero) => ({ v: n == null ? '' : (n === 0 && zero ? zero : String(n)) });
        const ver = (n) => ({ v: n ? 'v' + n : '' });
        return {
          key: 'v:' + v,
          cells: [{ v: vlanLabel(s, v) }, onOffCell(a.enabled), onOffCell(a.enabled && x.enabled && d.bridgeFiltering !== false), { v: onOffWord(a.routerLearn) }, { v: onOffWord(a.immediateLeave) },
            num(a.lastMember, 'Use Query Robustness'), num(a.lastMemberInUse), onOffCell(q.enabled), onOffCell(q.active), { v: q.election == null ? '' : onOffWord(q.election) }, ver(q.version), ver(q.activeVersion)]
            .concat(v4 ? [{ v: q.address && q.address !== '255.255.255.255' ? q.address : 'Auto', mono: true }, { v: q.active ? secQuerierAddr(q.activeAddress) : 'None', mono: true }] : [],
              [{ v: secPorts(s, a.routerPorts || []) || 'None', mono: true },
                { cellNode: actGroup([actBtn('Edit', () => openSnoopVlan(s, v, view), null, 'Change ' + view + ' snooping on VLAN ' + v)]), sig: 'chg' }])
        };
      }), { editMany: (keys) => openSnoopVlans(s, (d.vlanIds || []).filter((v) => keys.includes('v:' + v)), view), groups: [['', 1], [view + ' snooping status', 2], ['', 2], ['Last member query counter', 2], [view + ' querier status', 2], ['', 1], [view + ' querier version', 2]].concat(v4 ? [['Querier IP address', 2]] : [], [['', 2]]) });
  }

  // The switch's IGMP/MLD Snooping IP Multicast Group columns: the ports that
  // asked for the group, those that excluded its source (IGMPv3, MLDv2), and
  // the compatibility mode the group runs in.
  function paintMcGroups(s, body, p, d) {
    const groups = (((d.igmp || {}).groups) || []).concat(((d.mld || {}).groups) || []);
    if (gateMoved(s, p, 'mcgroups', !!groups.length)) return;
    secSub(s, body, 'IGMP/MLD IP Multicast Group Table', 'The multicast groups the switch has heard reports for.');
    if (!groups.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No group is known: nothing has asked for multicast while snooping is on.')); return; }
    const MODE = { 1: 'IGMPv1', 2: 'IGMPv2 or MLDv1', 3: 'IGMPv3 or MLDv2' };
    mountInto(body, s, p, 'sec:groups', ['VLAN', 'Group address', 'Source address', 'Included ports', 'Excluded ports', 'Compatibility mode'], groups.map((g) => ({
      key: 'g:' + g.vlan + ':' + g.group + ':' + g.source, vlan: g.vlan, group: g.group,
      cells: [{ v: vlanLabel(s, g.vlan) }, { v: g.group, mono: true }, { v: /^(0\.0\.0\.0|::)$/.test(g.source) ? '*' : g.source, mono: true }, { v: secPorts(s, g.ports), mono: true },
        { v: (g.excluded || []).length ? secPorts(s, g.excluded) : 'None' }, { v: MODE[g.mode] || (g.mode == null ? '' : String(g.mode)) }]
    })), { filter: [{ label: 'Dynamic IP Group Type', kind: 'select', of: (r) => (/:/.test(r.group) ? 'MLD' : 'IGMP'), options: ['IGMP', 'MLD'] },
      { label: 'Group Address', kind: 'text', col: 'Group address' }, { label: 'Source Address', kind: 'text', col: 'Source address' }, { label: 'VLAN ID', kind: 'select', of: (r) => r.vlan }] });
  }

  // The Add form of DHCP Snooping Binding Database.
  function secBindTab(s) {
    return { label: 'Binding', fill: (pane) => {
      const done = closePopoutOf(pane);
      const sec = formSection('Binding');
      // A binding is on a port or a LAG, as on the switch's own Add dialog.
      const ports = portLagOptions(s).map((o) => Number(o.value));
      const vlan = textInput('', '1 to 4094'); vlan.size = 6;
      const mac = textInput('', '00:11:22:33:44:55'); mac.size = 18;
      const ip = textInput('', '192.0.2.10'); ip.size = 16;
      const port = selectInput(ports.map((i) => ({ label: portNameOf(s, i), value: String(i) })), String(ports[0] || ''));
      const kind = wordsInput([{ label: 'Static', value: 'static' }, { label: 'Dynamic', value: 'dynamic' }], 'static');
      const lease = textInput('', 'Infinite'); lease.size = 10;
      sec.body.appendChild(field('VLAN ID', vlan));
      sec.body.appendChild(field('MAC address', mac));
      sec.body.appendChild(field('IP address', ip));
      sec.body.appendChild(field('Interface', port));
      sec.body.appendChild(field('Type', kind));
      sec.body.appendChild(field('Lease time, in seconds', lease));
      sec.body.appendChild(el('div', 'card-sub', 'A static binding never ends. A dynamic one ends after its lease time; leave the time empty for no end.'));
      const { actions, apply } = applyActions('Add');
      apply.addEventListener('click', (e) => {
        const body = { vlan: Number(vlan.value), mac: mac.value.trim(), ip: ip.value.trim(), ifIndex: Number(port.value), kind: kind.value };
        if (kind.value === 'dynamic' && lease.value.trim()) body.leaseSec = Number(lease.value);
        panelWrite('security', e.currentTarget, s, '/api/security/dhcp-binding/add', body, 'Add the binding', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    } };
  }

  // ---- a VLAN's ARP inspection and the access control it uses ----

  function secDvlanTab(s, vlan) {
    return { label: 'VLAN Settings', fill: (pane) => panelLoaded(s, 'security', pane, () => {
      const d = s._secSet.data;
      const a = ((d.arp && d.arp.vlans) || []).find((x) => x.vlan === vlan);
      const names = Array.from(new Set(((d.arp && d.arp.lists) || []).map((r) => r.name)));
      const sec = formSection('VLAN ' + vlanLabel(s, vlan));
      const aSel = onOffSelect(!!a);
      const lSel = selectInput([{ label: 'None', value: '' }].concat(names.map((n) => ({ label: n, value: n }))), (a && a.list) || '');
      sec.body.appendChild(field('ARP inspection', aSel));
      sec.body.appendChild(field('ARP access control name', lSel));
      const arpWhy = !a && vlan === managementVlan(s) ? arpLockReason(s, d, { vlanOn: true }) : null;
      if (arpWhy) {
        aSel.disabled = true;
        sec.body.appendChild(el('div', 'sw-warn', arpWhy));
      }
      sec.body.appendChild(el('div', 'card-sub', 'Devices in the access control pass ARP inspection on this VLAN without a DHCP snooping binding. ' +
        'Make one on the ARP Access Control page first.'));
      const { actions, apply } = applyActions('Apply');
      const turningOff = () => !!a && aSel.value === '0';
      withConfirm(apply, (e) => {
        const steps = [];
        const wantA = aSel.value === '1';
        if (wantA !== !!a) steps.push(['/api/security/arp-vlan', { vlan, on: wantA }]);
        if (wantA && lSel.value !== ((a && a.list) || '')) steps.push(['/api/security/arp-vlan', { vlan, list: lSel.value }]);
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        panelWriteAll('security', e.currentTarget, s, steps, 'Apply', closePopoutOf(pane));
      }, { when: turningOff, danger: true, confirmText: 'Tap again to turn off' });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }) };
  }

