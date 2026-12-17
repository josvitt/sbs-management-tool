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

  function buildSnoopVlan(s, vlan, pane) {
    const d = (s._secSet && s._secSet.data) || {};
    const v4 = ((d.igmp && d.igmp.vlans) || []).find((x) => x.vlan === vlan);
    const v6 = ((d.mld && d.mld.vlans) || []).find((x) => x.vlan === vlan);
    const q = ((d.igmp && d.igmp.queriers) || []).find((x) => x.vlan === vlan);
    if (!v4 && !v6 && !q) { pane.appendChild(el('div', 'card-sub', 'The switch reports no multicast settings for this VLAN.')); return; }
    const done = closePopoutOf(pane);

    if (v4) {
      const sec = formSection('IGMP snooping (IPv4)');
      const on = onOffSelect(v4.enabled);
      const leave = onOffSelect(v4.immediateLeave);
      const learn = onOffSelect(v4.routerLearn);
      sec.body.appendChild(field('Snooping', on));
      sec.body.appendChild(field('Immediate leave', leave));
      sec.body.appendChild(field('Learn router ports', learn));
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { family: 'ipv4', vlan };
        if ((on.value === '1') !== !!v4.enabled) body.enabled = on.value === '1';
        if ((leave.value === '1') !== !!v4.immediateLeave) body.immediateLeave = leave.value === '1';
        if ((learn.value === '1') !== !!v4.routerLearn) body.routerLearn = learn.value === '1';
        if (Object.keys(body).length === 2) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('security', e.currentTarget, s, '/api/security/snoop-vlan', body, 'Apply', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    if (q) {
      const sec = formSection('IGMP snooping querier');
      sec.body.appendChild(el('div', 'card-sub', q.active ? 'Sending queries now from ' + secQuerierAddr(q.activeAddress) + '.'
        : 'Not sending queries now.'));
      const on = onOffSelect(q.enabled);
      const addr = textInput(q.address && q.address !== '255.255.255.255' ? q.address : '', 'automatic'); addr.size = 16;
      const ver = selectInput([{ label: 'IGMPv2', value: '2' }, { label: 'IGMPv3', value: '3' }], String(q.version === 3 ? 3 : 2));
      const elect = onOffSelect(q.election);
      sec.body.appendChild(field('Querier', on));
      sec.body.appendChild(field('Source address', addr));
      sec.body.appendChild(field('Version', ver));
      sec.body.appendChild(field('Querier election', elect));
      sec.body.appendChild(el('div', 'card-sub', 'With no address the switch uses its own address on this VLAN. ' +
        'Election lets a router or another switch with a lower address take over.'));
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const a = addr.value.trim();
        if (a && !/^\d{1,3}(\.\d{1,3}){3}$/.test(a)) { toast('The address must be an IPv4 address like 192.0.2.1, or empty.', 'error'); return; }
        const body = { vlan };
        if ((on.value === '1') !== !!q.enabled) body.enabled = on.value === '1';
        if ((a || '255.255.255.255') !== (q.address || '255.255.255.255')) body.address = a;
        if (Number(ver.value) !== q.version) body.version = Number(ver.value);
        if ((elect.value === '1') !== !!q.election) body.election = elect.value === '1';
        if (Object.keys(body).length === 1) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('security', e.currentTarget, s, '/api/security/querier', body, 'Apply', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    if (v6) {
      const sec = formSection('MLD snooping (IPv6)');
      const on = onOffSelect(v6.enabled);
      const leave = onOffSelect(v6.immediateLeave);
      const learn = onOffSelect(v6.routerLearn);
      sec.body.appendChild(field('Snooping', on));
      sec.body.appendChild(field('Immediate leave', leave));
      sec.body.appendChild(field('Learn router ports', learn));
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { family: 'ipv6', vlan };
        if ((on.value === '1') !== !!v6.enabled) body.enabled = on.value === '1';
        if ((leave.value === '1') !== !!v6.immediateLeave) body.immediateLeave = leave.value === '1';
        if ((learn.value === '1') !== !!v6.routerLearn) body.routerLearn = learn.value === '1';
        if (Object.keys(body).length === 2) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('security', e.currentTarget, s, '/api/security/snoop-vlan', body, 'Apply', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }
  }

  function secVlanTab(s, vlan) {
    return { label: 'Multicast', fill: (pane) => panelLoaded(s, 'security', pane, () => buildSnoopVlan(s, vlan, pane)) };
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

  function buildSecPort(s, ifx, pane) {
    const d = (s._secSet && s._secSet.data) || {};
    const dhcpT = ((d.dhcp && d.dhcp.trusted) || []).includes(ifx);
    const arpT = ((d.arp && d.arp.trusted) || []).includes(ifx);
    const sec = formSection('Trusted port');
    const dhcp = selectInput([{ label: 'trusted', value: '1' }, { label: 'not trusted', value: '0' }], dhcpT ? '1' : '0');
    const arp = selectInput([{ label: 'trusted', value: '1' }, { label: 'not trusted', value: '0' }], arpT ? '1' : '0');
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
    sec.body.appendChild(field('DHCP snooping', dhcp));
    sec.body.appendChild(field('ARP inspection', arp));
    sec.body.appendChild(field('IP source guard', ipsg));
    sec.body.appendChild(el('div', 'card-sub', 'Trust the ports toward your DHCP server and your other switches. ' +
      'On a port that is not trusted, the switch drops DHCP server replies and checks ARP packets. ' +
      'IP source guard drops traffic from an address that DHCP snooping did not hand to the device on this port.'));
    if (uplink && !ipsgOn) sec.body.appendChild(el('div', 'card-sub', 'IP source guard is locked here: this port faces ' + uplink + ', so it likely carries this app’s connection to the switch.'));
    if (arpLocked) sec.body.appendChild(el('div', 'sw-warn', 'ARP trust is locked here: this port faces ' + uplink + ' and ARP inspection checks the management VLAN, so untrusting it could cut this app off from the switch.'));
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

  function secPortTab(s, ifx) {
    return { label: 'Trusted port', sub: '', fill: (pane) => panelLoaded(s, 'security', pane, () => buildSecPort(s, ifx, pane)) };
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
    if (gateMoved(s, p, 'sec', [dOff, aOff, dKept, aKept])) return;

    // ---- DHCP Snooping/Relay: DHCP snooping ----
    mountSettings(body, s, p, 'sec:sw', [
      secSwitchRow(s, 'd:on', 'DHCP snooping status', 'Only trusted ports may answer DHCP requests, which stops a rogue DHCP server.',
        dhcp.enabled, '/api/security/dhcp', 'enabled', 'DHCP snooping', true)
    ].concat(dOff ? [] : [
      secSwitchRow(s, 'd:mac', 'Verify MAC address', 'Drops a DHCP request whose client address does not match the sender.',
        dhcp.verifyMac, '/api/security/dhcp', 'verifyMac', 'the MAC check'),
      secSwitchRow(s, 'd:o82', 'Option 82 pass through', 'Keeps option 82 information another switch already added when passing a DHCP request on, and accepts such requests on untrusted ports.',
        dhcp.passThrough, '/api/security/dhcp', 'passThrough', 'option 82 pass through'),
      secSwitchRow(s, 'd:file', 'Backup database', 'Keeps the bindings in a file on flash, so the addresses handed out survive a restart.',
        dhcp.file, '/api/security/dhcp', 'file', 'the bindings file')
    ]));
    if (dOff && !s._ktReconcile) body.appendChild(offNote('Turn on DHCP snooping to see its options', dKept));
    const vlanChange = (v) => ({ cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, 'VLAN ' + v + ' · snooping', [secDvlanTab(s, v)], []))]), sig: 'chg' });
    const dOn = new Set(dhcp.vlans || []);
    secSub(s, body, 'By VLAN', 'DHCP snooping only applies to the VLANs turned on here.');
    mountInto(body, s, p, 'sec:dvlans', ['VLAN', 'DHCP snooping', ''], vlans.map((v) => ({
      key: 'v:' + v, cells: [{ v: vlanLabel(s, v) }, onOffCell(dOn.has(v)), vlanChange(v)]
    })));
    // DHCP Snooping Binding Database: the addresses handed out, with Add,
    // Delete and Clear Dynamic as the switch's page has them.
    const bindList = dhcp.bindings || [];
    if (s._ktReconcile && !!p._dhcpBinds !== !!bindList.length) s._ktStructural = true;
    p._dhcpBinds = bindList.length;
    secSub(s, body, 'Addresses handed out', 'The DHCP snooping bindings: the address each device got, and the port and VLAN it is on.',
      s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add a DHCP snooping binding', [secBindTab(s)], []), 'Add a binding by hand'),
        actBtnConfirm('Clear dynamic', (e) => panelWrite('security', e.currentTarget, s, '/api/security/dhcp-binding/clear', {}, 'Clear the dynamic bindings'),
          'danger', 'Clear every binding DHCP snooping learned', { confirmText: 'Tap again to clear' })] : []);
    if (!bindList.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No bindings yet.'));
    } else {
      mountInto(body, s, p, 'sec:bind', ['VLAN', 'MAC address', 'IP address', 'Port', 'Kind', 'Lease', ''], bindList.map((b) => ({
        key: 'b:' + b.vlan + ':' + b.mac,
        cells: [{ v: String(b.vlan) }, { v: b.mac }, { v: b.ip || '' }, { v: b.ifIndex ? portNameOf(s, b.ifIndex) : '' }, { v: b.type },
          { v: b.lease == null || b.lease === 4294967295 ? 'Never ends' : durWords(b.lease) },
          s.target ? { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('security', e.currentTarget, s, '/api/security/dhcp-binding/delete',
            { vlan: b.vlan, mac: b.mac }, 'Delete the binding'), 'danger', 'Delete this binding', { confirmText: 'Tap again to delete' })]), sig: 'del' } : { v: '' }]
      })));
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
        { v: arp.logInterval == null ? 'Not reported' : String(arp.logInterval) })
    ]));
    if (aOff && !s._ktReconcile) body.appendChild(offNote('Turn on ARP inspection to see its options', aKept));

    // ---- Security > ARP Inspection > Interface Settings ----
    const aTrusted = (arp.trusted || []).slice().sort((x, y) => x - y);
    if (s._ktReconcile && p._arpTrusted !== aTrusted.join()) s._ktStructural = true;
    p._arpTrusted = aTrusted.join();
    secSub(s, body, 'ARP Inspection Interface Settings', '');
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', aTrusted.length ? 'The ports trusted for ARP inspection: the ones toward your other switches and routers. ARP on any other port is checked.'
      : 'No port is trusted for ARP inspection yet. Trust the port toward your other switches and routers on that port’s Security tab.'));
    if (aTrusted.length) {
      mountInto(body, s, p, 'sec:trusted', ['Port', 'ARP inspection', ''], aTrusted.map((ifx) => ({
        key: 't:' + ifx,
        cells: [{ v: portNameOf(s, ifx) }, { v: 'Trusted' },
          { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, portNameOf(s, ifx) + ' · security', [secPortTab(s, ifx)], []))]), sig: 'chg' }]
      })));
    }

    // ---- Security > ARP Inspection > ARP Access Control ----
    secSub(s, body, 'ARP Access Control', '');
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Devices with a fixed address that pass ARP inspection without a DHCP binding.'));
    if ((arp.lists || []).length) {
      mountInto(body, s, p, 'sec:alists', ['List', 'IP address', 'MAC address', ''], arp.lists.map((r) => ({
        key: 'l:' + r.name + ':' + r.ip,
        cells: [{ v: r.name }, { v: r.ip }, { v: r.mac || '' },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('security', e.currentTarget, s, '/api/security/arp-list/remove', { name: r.name, ip: r.ip }, 'Delete'), 'danger')]), sig: 'rm' }]
      })));
    }
    if (!s._ktReconcile) {
      const row = el('div', 'maint-row');
      const name = textInput('', 'list name'); name.size = 14;
      const ip = textInput('', '192.0.2.10'); ip.size = 14;
      const mac = textInput('', '02:00:5e:10:00:01'); mac.size = 18;
      const add = el('button', 'btn', 'Add to list'); add.type = 'button';
      add.addEventListener('click', (e) => {
        if (!name.value.trim() || !ip.value.trim() || !mac.value.trim()) { toast('Enter a list name, an IP address and a MAC address.', 'error'); return; }
        panelWrite('security', e.currentTarget, s, '/api/security/arp-list/add', { name: name.value.trim(), ip: ip.value.trim(), mac: mac.value.trim() }, 'Add to list');
      });
      row.appendChild(field('List', name));
      row.appendChild(field('IP address', ip));
      row.appendChild(field('MAC address', mac));
      row.appendChild(add);
      body.appendChild(row);
    }

    // ---- Security > ARP Inspection > VLAN Settings ----
    const aBy = new Map((arp.vlans || []).map((r) => [r.vlan, r]));
    secSub(s, body, 'ARP Inspection VLAN Settings', '');
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'ARP inspection only checks the VLANs turned on here, against the fixed-address list each names.'));
    mountInto(body, s, p, 'sec:avlans', ['VLAN', 'ARP inspection', 'Fixed-address list', 'Forwarded', 'Dropped', 'Wrong MAC or IP', ''], vlans.map((v) => {
      const a = aBy.get(v);
      const n = (x) => (!a ? '' : (x == null ? 'Not reported' : String(x)));
      return {
        key: 'v:' + v,
        cells: [{ v: vlanLabel(s, v) }, onOffCell(!!a), { v: a && a.list ? a.list : 'None' },
          { v: n(a && a.forwarded) }, { v: n(a && a.dropped) }, { v: n(a && a.mismatched) }, vlanChange(v)]
      };
    }));

    // ---- Security > IP Source Guard > Properties ----
    secSub(s, body, 'IP Source Guard Properties', '');
    mountSettings(body, s, p, 'sec:ipsgsw', [
      secSwitchRow(s, 'i:on', 'IP source guard', 'Drops traffic from an address DHCP snooping did not hand out, on the ports where it is on.',
        ipsg.enabled, '/api/security/ipsg', 'enabled', 'IP source guard', true)
    ]);

    // ---- Security > IP Source Guard > Interface Settings ----
    const gPorts = ipsg.ports || [];
    // The list of ports is drawn on a full paint only.
    if (s._ktReconcile && p._ipsgPorts !== gPorts.join()) s._ktStructural = true;
    p._ipsgPorts = gPorts.join();
    secSub(s, body, 'IP Source Guard Interface Settings', '');
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', gPorts.length ? 'IP source guard is on for these ports.'
      : 'IP source guard is not on for any port yet. Turn it on for a port on that port’s Security tab.'));
    if (gPorts.length) {
      mountInto(body, s, p, 'sec:ipsgports', ['Port', 'IP source guard', ''], gPorts.map((ifx) => ({
        key: 'g:' + ifx,
        cells: [{ v: portNameOf(s, ifx) }, { v: 'On' },
          { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, portNameOf(s, ifx) + ' · security', [secPortTab(s, ifx)], []))]), sig: 'chg' }]
      })));
    }

    // ---- Security > IP Source Guard > Binding Database ----
    const binds = ipsg.bindings || [];
    if (s._ktReconcile && !!p._ipsgBinds !== !!binds.length) s._ktStructural = true;
    p._ipsgBinds = binds.length;
    secSub(s, body, 'IP Source Guard Binding Database', '');
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', binds.length ? 'The addresses each port with IP source guard lets through.' : 'No address is bound to a port yet.'));
    if (binds.length) {
      mountInto(body, s, p, 'sec:ipsg', ['Port', 'IP address', 'VLAN', 'MAC address', 'Kind', 'Passing'], binds.map((b) => ({
        key: 'i:' + b.ifIndex + ':' + b.ip + ':' + b.vlan,
        cells: [{ v: portNameOf(s, b.ifIndex) }, { v: b.ip, mono: true }, { v: vlanLabel(s, b.vlan) }, { v: b.mac || '' }, { v: b.type },
          b.active ? { pill: 'good', v: 'Yes' } : { pill: true, v: b.reason ? 'No: ' + b.reason : 'No' }]
      })));
    }
  }

  // Multicast snooping, in the VLANs section: the switch-wide settings, each
  // VLAN's, and the groups the switch has heard.
  function paintMulticastPanel(s, body, p) {
    const d = secReady(s, body, p);
    if (!d) return;
    const igmp = d.igmp || {}, mld = d.mld || {};
    const vlans = d.vlanIds || [];
    const igmpOff = igmp.enabled === false;
    if (gateMoved(s, p, 'igmp', [igmpOff, !!igmp.querier])) return;
    const mrow = (key, title, desc, on, field, word) => settingRow(key, title, desc,
      toggleCell(on, (btn) => panelWrite('security', btn, s, '/api/security/multicast', { [field]: !on }, (on ? 'Turn off ' : 'Turn on ') + word), { label: title }));
    mountSettings(body, s, p, 'mc:sw', [
      mrow('g:igmp', 'IGMP snooping (IPv4)', 'Sends multicast, such as video streams, only to the ports that asked for it.', igmp.enabled, 'enabled', 'IGMP snooping')
    ].concat(igmpOff ? [] : [
      // The querier is part of IGMP snooping: hidden until on (A5).
      mrow('g:querier', 'IGMP snooping querier', 'Asks who wants multicast when no router on the VLAN does.', igmp.querier, 'querier', 'the querier')
    ]).concat([
      mrow('g:mld', 'MLD snooping (IPv6)', 'The same as IGMP snooping, for IPv6 multicast.', mld.enabled, 'mld', 'MLD snooping')
    ]));
    if (igmpOff && !s._ktReconcile) body.appendChild(offNote('Turn on IGMP snooping to set its querier', [igmp.querier && 'the querier is on']));
    const v4By = new Map((igmp.vlans || []).map((r) => [r.vlan, r]));
    const v6By = new Map((mld.vlans || []).map((r) => [r.vlan, r]));
    const qBy = new Map((igmp.queriers || []).map((r) => [r.vlan, r]));
    secSub(s, body, 'By VLAN', 'Snooping works on a VLAN when it is on for both the switch and that VLAN.');
    mountInto(body, s, p, 'sec:mvlans', ['VLAN', 'IGMP snooping', 'Immediate leave', 'MRouter ports auto learn', 'Querier', 'MLD snooping', 'Router ports', ''], vlans
      .filter((v) => v4By.has(v) || v6By.has(v) || qBy.has(v))
      .map((v) => {
        const a = v4By.get(v) || {}, b = v6By.get(v) || {}, q = qBy.get(v);
        const qText = !q ? '' : (q.enabled ? (q.active ? 'Sending, ' + secQuerierAddr(q.activeAddress) : 'On, not sending') : 'Off');
        return {
          key: 'v:' + v,
          cells: [{ v: vlanLabel(s, v) }, onOffCell(a.enabled), { v: onOffWord(a.immediateLeave) },
            { v: onOffWord(a.routerLearn) + (b.routerLearn != null && !!b.routerLearn !== !!a.routerLearn ? ' (MLD: ' + onOffWord(b.routerLearn) + ')' : '') },
            { pill: q && q.enabled ? 'good' : true, v: qText }, onOffCell(b.enabled),
            { v: secPorts(s, (a.routerPorts || []).concat(b.routerPorts || []).filter((x, i, l) => l.indexOf(x) === i)) || 'None' },
            { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, 'VLAN ' + v + ' · multicast', [secVlanTab(s, v)], []))]), sig: 'chg' }]
        };
      }));
    const groups = (igmp.groups || []).concat(mld.groups || []);
    if (groups.length) {
      secSub(s, body, 'Groups', 'The multicast groups the switch has heard reports for.');
      // The switch's IGMP/MLD Snooping IP Multicast Group columns: the ports
      // that asked for the group, those that excluded its source (IGMPv3,
      // MLDv2), and the compatibility mode the group runs in.
      const MODE = { 1: 'IGMPv1', 2: 'IGMPv2 or MLDv1', 3: 'IGMPv3 or MLDv2' };
      mountInto(body, s, p, 'sec:groups', ['VLAN', 'Group', 'Source', 'Included ports', 'Excluded ports', 'Compatibility mode'], groups.map((g) => ({
        key: 'g:' + g.vlan + ':' + g.group + ':' + g.source,
        cells: [{ v: vlanLabel(s, g.vlan) }, { v: g.group }, { v: /^(0\.0\.0\.0|::)$/.test(g.source) ? 'Any' : g.source }, { v: secPorts(s, g.ports) },
          { v: (g.excluded || []).length ? secPorts(s, g.excluded) : 'None' }, { v: MODE[g.mode] || (g.mode == null ? '' : String(g.mode)) }]
      })));
    }
  }

  // The Add form of DHCP Snooping Binding Database.
  function secBindTab(s) {
    return { label: 'Binding', fill: (pane) => {
      const done = closePopoutOf(pane);
      const sec = formSection('Binding');
      const ports = ((s.health && s.health.interfaces) || []).map((r) => Number(r.index)).filter((i) => i > 0 && i < 1000).sort((a, b) => a - b);
      const vlan = textInput('', '1 to 4094'); vlan.size = 6;
      const mac = textInput('', '00:11:22:33:44:55'); mac.size = 18;
      const ip = textInput('', '192.0.2.10'); ip.size = 16;
      const port = selectInput(ports.map((i) => ({ label: portNameOf(s, i), value: String(i) })), String(ports[0] || ''));
      const kind = selectInput([{ label: 'Static', value: 'static' }, { label: 'Dynamic', value: 'dynamic' }], 'static');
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

  // ---- a VLAN's DHCP snooping, ARP inspection and fixed-address list ----

  function secDvlanTab(s, vlan) {
    return { label: 'Snooping', fill: (pane) => panelLoaded(s, 'security', pane, () => {
      const d = s._secSet.data;
      const dOn = ((d.dhcp && d.dhcp.vlans) || []).includes(vlan);
      const a = ((d.arp && d.arp.vlans) || []).find((x) => x.vlan === vlan);
      const names = Array.from(new Set(((d.arp && d.arp.lists) || []).map((r) => r.name)));
      const sec = formSection('VLAN ' + vlanLabel(s, vlan));
      const dSel = onOffSelect(dOn);
      const aSel = onOffSelect(!!a);
      const lSel = selectInput([{ label: 'None', value: '' }].concat(names.map((n) => ({ label: n, value: n }))), (a && a.list) || '');
      sec.body.appendChild(field('DHCP snooping', dSel));
      sec.body.appendChild(field('ARP inspection', aSel));
      sec.body.appendChild(field('Fixed-address list', lSel));
      const arpWhy = !a && vlan === managementVlan(s) ? arpLockReason(s, d, { vlanOn: true }) : null;
      if (arpWhy) {
        aSel.disabled = true;
        sec.body.appendChild(el('div', 'sw-warn', arpWhy));
      }
      sec.body.appendChild(el('div', 'card-sub', 'Devices in the fixed-address list pass ARP inspection on this VLAN without a DHCP snooping binding. ' +
        'Make a list under Fixed-address lists first.'));
      const { actions, apply } = applyActions('Apply');
      const turningOff = () => (dOn && dSel.value === '0') || (!!a && aSel.value === '0');
      withConfirm(apply, (e) => {
        const steps = [];
        const wantD = dSel.value === '1', wantA = aSel.value === '1';
        if (wantD !== dOn) steps.push(['/api/security/dhcp-vlan', { vlan, on: wantD }]);
        if (wantA !== !!a) steps.push(['/api/security/arp-vlan', { vlan, on: wantA }]);
        if (wantA && lSel.value !== ((a && a.list) || '')) steps.push(['/api/security/arp-vlan', { vlan, list: lSel.value }]);
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        panelWriteAll('security', e.currentTarget, s, steps, 'Apply', closePopoutOf(pane));
      }, { when: turningOff, danger: true, confirmText: 'Tap again to turn off' });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }) };
  }

