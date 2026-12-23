  // =================================================================
  // 15-ipv4-addressing.js: IPv4 Addressing: interface addresses (VLAN SVIs
  // and routed ports, static or DHCP), IP routing and DNS.
  // =================================================================

  // =================================================================
  // IPv4 interface addresses. One editor for the address of any L3 interface
  // (a VLAN SVI or a routed port), its DHCP client, and the management lock.
  // =================================================================

  // SVI IP table (rsIpAddrTable, base 26.1), indexed by the IP address.
  const SVI_IP = {
    ifIndex: '1.3.6.1.4.1.9.6.1.101.26.1.1.2',  // rsIpAdEntIfIndex
    netmask: '1.3.6.1.4.1.9.6.1.101.26.1.1.3',  // rsIpAdEntNetMask
    status:  '1.3.6.1.4.1.9.6.1.101.26.1.1.6',  // rsIpAdEntStatus (RowStatus)
    owner:   '1.3.6.1.4.1.9.6.1.101.26.1.1.10'  // rsIpAdEntOwner static(1)/dhcp(2)/internal(3)/default(4)
  };
  const SVI_OWNER = { 1: 'static', 2: 'dhcp', 3: 'internal', 4: 'default' };
  // DHCP client action table (rlDhcpClActionTable, base 76.3), indexed by ifIndex.
  const DHCP_CL = {
    status:   '1.3.6.1.4.1.9.6.1.101.76.3.1.2',  // rlDhcpClActionStatus (RowStatus to enable)
    hostName: '1.3.6.1.4.1.9.6.1.101.76.3.1.3'
  };
  // The SET that gives an interface (SVI or routed port) a static address: the
  // rsIpAddrTable row in one PDU, status active(1), its ifIndex, and the mask.
  function ifAddressVarbinds(ip, mask, ifIndex) {
    return [
      { oid: SVI_IP.status + '.' + ip, type: 'Integer', value: 1 },
      { oid: SVI_IP.ifIndex + '.' + ip, type: 'Integer', value: parseInt(ifIndex, 10) },
      { oid: SVI_IP.netmask + '.' + ip, type: 'IpAddress', value: mask }
    ];
  }
  // A routable unicast IPv4: first octet 1-223, not loopback/link-local. Rules
  // out the 0.x / uninitialised placeholders a DHCP interface shows before it
  // has a lease.
  function isRealIp(ip) {
    const o = String(ip).split('.').map(Number);
    return o.length === 4 && o.every((n) => n >= 0 && n <= 255) && o[0] >= 1 && o[0] <= 223 && o[0] !== 127 && !(o[0] === 169 && o[1] === 254);
  }
  // Prefix length -> dotted netmask.
  function prefToMask(p) { p = Math.max(0, Math.min(32, p | 0)); const m = p === 0 ? 0 : (0xffffffff << (32 - p)) >>> 0; return [24, 16, 8, 0].map((sh) => (m >>> sh) & 0xff).join('.'); }
  // Dotted netmask -> prefix length.
  function maskToPref(mask) { const m = String(mask).split('.').map(Number); if (m.length !== 4) return null; let bits = 0; for (const o of m) bits += (o.toString(2).match(/1/g) || []).length; return bits; }


  // SVI IP editor: shows the current address (if any) and lets you set/replace
  // or remove it. Writing a management SVI wrong can cut access, so this reads
  // first and is explicit about what it will change.
  // The VLAN IPv4 (SVI) editor. Reads the address table, filters to real user
  // addresses on THIS VLAN's L3 interface (owner static/dhcp - internal/default
  // are system addresses and must be ignored, which is what produced the bogus
  // "0.193.134.170"), and offers Static or DHCP. When the VLAN has no SVI yet it
  // shows an "Add IPv4 SVI" button rather than a pre-filled form.
  //
  // The same editor serves a routed (no switchport) port: an L3 port carries its
  // address on its own ifIndex in the same rsIpAddrTable, exactly as an SVI
  // does, so only the wording differs. `iface` says what is being edited:
  // { name, noun, vlanId? } - see vlanIface() and l3Iface(). The management
  // lock below applies to both. `done` (optional) runs once a write has
  // settled - the IPv4 Addressing popouts pass their close.
  function vlanIface(vlan) { return { name: 'VLAN ' + vlan.id, noun: 'VLAN', vlanId: vlan.id, addLabel: 'Add IPv4 SVI' }; }
  async function buildSviEditor(s, iface, sviIfIndex, pane, done) {
    // The management SVI (carrying this app's connection) is read-only: changing
    // or removing its address would cut off access to the switch.
    if (isManagementIf(s, sviIfIndex)) {
      const cv = (c) => (c == null ? '' : (c.value !== undefined ? c.value : (c.display !== undefined ? c.display : c)));
      let ipLine = s.target.host;
      for (const a of ((s.health && s.health.sviAddrs) || [])) { if (String(a.index) === String(s.target.host)) { const m = String(cv(a.rsIpAdEntNetMask) || ''); const p = m ? m.split('.').reduce((n, o) => n + ((parseInt(o, 10) || 0).toString(2).match(/1/g) || []).length, 0) : null; ipLine = s.target.host + (p ? '/' + p : ''); break; } }
      pane.appendChild(el('div', 'aaa-sub', 'Management interface'));
      pane.appendChild(el('div', 'card-sub', 'This ' + iface.noun + '\u2019s IPv4 interface (' + ipLine + ') carries this app\u2019s connection to the switch. It is locked to prevent accidentally cutting off access.'));
      return;
    }
    pane.appendChild(el('div', 'card-sub', 'Reading IPv4 interface\u2026'));
    // Find any user address whose ifIndex matches this SVI, skipping system
    // (internal/default) owners.
    let cur = null;   // { ip, mask, owner }
    let dhcpOn = false;
    try {
      const [ifx, masks, owners, dhcp] = await Promise.all([
        apiPost('/api/snmp/walk', { target: s.target, oid: SVI_IP.ifIndex, mode: 'getbulk' }),
        apiPost('/api/snmp/walk', { target: s.target, oid: SVI_IP.netmask, mode: 'getbulk' }),
        apiPost('/api/snmp/walk', { target: s.target, oid: SVI_IP.owner, mode: 'getbulk' }),
        apiPost('/api/snmp/walk', { target: s.target, oid: DHCP_CL.status, mode: 'getbulk' })
      ]);
      const maskByIp = {}, ownerByIp = {};
      for (const r of ((masks.body && masks.body.results) || [])) maskByIp[String(r.index)] = String(r.display !== undefined ? r.display : r.value);
      for (const r of ((owners.body && owners.body.results) || [])) ownerByIp[String(r.index)] = parseInt(r.value, 10);
      for (const r of ((ifx.body && ifx.body.results) || [])) {
        const ip = String(r.index);
        const owner = ownerByIp[ip];
        // Only real user addresses, on this SVI. A DHCP interface without a
        // lease has a 0.x placeholder - treat that as "DHCP, no address yet"
        // (dhcpOn below handles the display) rather than a real current address.
        if (sviIfIndex != null && parseInt(r.value, 10) === parseInt(sviIfIndex, 10) && (owner === 1 || owner === 2) && isRealIp(ip)) {
          cur = { ip, mask: maskByIp[ip] || null, owner };
          break;
        }
      }
      // Is DHCP client enabled on this SVI's ifIndex?
      for (const r of ((dhcp.body && dhcp.body.results) || [])) { if (parseInt(String(r.index), 10) === parseInt(sviIfIndex, 10)) dhcpOn = true; }
    } catch (e) { /* show the add path */ }
    clear(pane);

    // No SVI yet: offer an explicit "Add IPv4 SVI" button.
    if (!cur && !dhcpOn) {
      pane.appendChild(el('div', 'card-sub', iface.name + ' has no IPv4 interface configured.'));
      if (sviIfIndex == null) pane.appendChild(errLine('Could not resolve this ' + iface.noun + '\u2019s L3 ifIndex (needed to add an address).'));
      const addRow = el('div', 'snmp-form-actions'); addRow.style.marginTop = '10px';
      const addBtn = el('button', 'btn btn-small', iface.addLabel || 'Add IPv4 address'); addBtn.type = 'button';
      addBtn.disabled = sviIfIndex == null;
      addBtn.addEventListener('click', () => { clear(pane); sviConfigForm(s, iface, sviIfIndex, pane, null, false, done); });
      addRow.appendChild(addBtn); pane.appendChild(addRow);
      return;
    }
    // Existing SVI: show the config form pre-filled.
    sviConfigForm(s, iface, sviIfIndex, pane, cur, dhcpOn, done);
  }


  // The SVI configuration form - Static (IP + prefix) or DHCP.
  function sviConfigForm(s, iface, sviIfIndex, pane, cur, dhcpOn, done) {
    const form = el('div', 'snmp-form acl-form');
    const sec = formSection('IPv4 interface');
    if (cur) sec.body.appendChild(el('div', 'card-sub', 'Current: ' + cur.ip + ' / ' + (cur.mask || '?') + ' (' + (SVI_OWNER[cur.owner] || 'static') + ')'));
    else if (dhcpOn) sec.body.appendChild(el('div', 'card-sub', 'Current: DHCP (awaiting lease)'));
    // Mode: Static or DHCP.
    const modeSel = wordsInput([{ label: 'Static', value: 'static' }, { label: 'DHCP', value: 'dhcp' }], dhcpOn ? 'dhcp' : 'static');
    sec.body.appendChild(field('Addressing', modeSel));
    const ipIn = el('input'); ipIn.type = 'text'; ipIn.placeholder = '192.168.1.1'; if (cur) ipIn.value = cur.ip;
    const ipField = field('IP address', ipIn);
    sec.body.appendChild(ipField);
    const prefIn = el('input'); prefIn.type = 'number'; prefIn.min = '1'; prefIn.max = '32'; prefIn.value = cur && cur.mask ? String(maskToPref(cur.mask) || 24) : '24';
    const prefField = field('Prefix length', prefIn);
    sec.body.appendChild(prefField);
    const syncMode = () => { const dhcp = modeSel.value === 'dhcp'; ipField.style.display = dhcp ? 'none' : ''; prefField.style.display = dhcp ? 'none' : ''; };
    modeSel.addEventListener('change', syncMode); syncMode();
    form.appendChild(sec.sec);

    const { actions, apply } = applyActions(cur || dhcpOn ? 'Update IPv4' : 'Add IPv4');
    const msg = el('div', 'port-detail-msg');
    withConfirm(apply, (ev) => {
      clear(msg);
      const mode = modeSel.value;
      if (mode === 'static' && !ipv4ToHex(ipIn.value)) { msg.appendChild(errLine('Enter a valid IPv4 address.')); return; }
      runButtonAction(ev.currentTarget, {
        failLabel: 'Set IPv4 interface',
        run: async () => {
          try {
            if (mode === 'dhcp') {
              if (cur && cur.owner === 1) { try { await snmpSet(s, { oid: SVI_IP.status + '.' + cur.ip, type: 'Integer', value: 2 }); } catch (e) { /* ignore */ } }
              await snmpSet(s, { oid: DHCP_CL.status + '.' + sviIfIndex, type: 'Integer', value: 4 });
            } else {
              if (dhcpOn) { try { await snmpSet(s, { oid: DHCP_CL.status + '.' + sviIfIndex, type: 'Integer', value: 6 }); } catch (e) { /* ignore */ } }
              const ip = (ipIn.value || '').trim();
              const mask = prefToMask(parseInt(prefIn.value, 10));
              if (cur && cur.ip !== ip) { try { await snmpSet(s, { oid: SVI_IP.status + '.' + cur.ip, type: 'Integer', value: 2 }); } catch (e) { /* ignore */ } }
              await snmpSet(s, ifAddressVarbinds(ip, mask, sviIfIndex));
            }
            return { ok: true };
          } catch (e) { return { ok: false, error: e.message }; }
        },
        ok: (r) => r && r.ok,
        error: (r) => { msg.appendChild(errLine('Could not set the IPv4 interface \u2014 ' + ((r && r.error) || 'the switch gave no reason'))); return (r && r.error) || 'the switch gave no reason'; },
        onApplied: () => { markConfigDirty(s, [modeSel, ipIn, prefIn]); if (iface.vlanId != null) s._vlanFlash = iface.vlanId; },
        settle: () => refreshSvi(s).then(() => { if (done) done(); })
      });
    }, { when: () => !!(cur || dhcpOn), confirmText: 'Tap again to change the address' });
    form.appendChild(actions); form.appendChild(msg);
    // Remove button when something is configured.
    if (cur || dhcpOn) {
      const rm = actBtnConfirm('Remove IPv4', (e) => {
        clear(msg);
        runButtonAction(e.currentTarget, {
          failLabel: 'Remove IPv4',
          run: () => removeIfAddress(s, sviIfIndex, cur, dhcpOn),
          ok: (r) => r && r.ok,
          error: (r) => { msg.appendChild(errLine('Could not remove the IPv4 interface \u2014 ' + ((r && r.error) || 'the switch gave no reason'))); return (r && r.error) || 'the switch gave no reason'; },
          onApplied: () => markConfigDirty(s),
          settle: () => refreshSvi(s).then(() => { if (done) { done(); return; } const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); })
        });
      }, 'danger', 'Remove this ' + iface.noun + '\u2019s IPv4 interface');
      const rmRow = el('div', 'snmp-form-actions'); rmRow.style.marginTop = '8px'; rmRow.appendChild(rm);
      form.appendChild(rmRow);
    }
    pane.appendChild(form);
  }

  // Remove one interface's IPv4 configuration: its DHCP client (destroy(6))
  // when dhcpOn, then its static address row cur.ip (invalid(2)) when cur.
  // Returns { ok, error } for runButtonAction. Unlike teardownSvi it stops at
  // and reports the first rejection, because the user asked for this change.
  async function removeIfAddress(s, ifIndex, cur, dhcpOn) {
    try {
      if (dhcpOn) await snmpSet(s, { oid: DHCP_CL.status + '.' + ifIndex, type: 'Integer', value: 6 });
      if (cur) await snmpSet(s, { oid: SVI_IP.status + '.' + cur.ip, type: 'Integer', value: 2 });
      return { ok: true };
    } catch (err) { return { ok: false, error: err.message }; }
  }

  // Remove an SVI's IPv4 configuration for a given ifIndex: any static address
  // (rsIpAdEntStatus = invalid(2)) and the DHCP client (rlDhcpClActionStatus =
  // destroy(6)). Used before deleting a VLAN, and before a routed port goes back to a switchport.
  async function teardownSvi(s, ifIndex) {
    const cv = (c) => (c == null ? '' : (c.value !== undefined ? c.value : (c.display !== undefined ? c.display : c)));
    // Remove any address rows that belong to this ifIndex.
    try {
      const { body } = await apiPost('/api/snmp/walk', { target: s.target, oid: SVI_IP.ifIndex, mode: 'getbulk' });
      for (const r of ((body && body.results) || [])) {
        if (parseInt(cv(r.value), 10) === parseInt(ifIndex, 10)) {
          try { await snmpSet(s, { oid: SVI_IP.status + '.' + String(r.index), type: 'Integer', value: 2 }); } catch (e) { /* ignore per-row */ }
        }
      }
    } catch (e) { /* ignore */ }
    // Disable the DHCP client on this ifIndex, if enabled.
    try { await snmpSet(s, { oid: DHCP_CL.status + '.' + ifIndex, type: 'Integer', value: 6 }); } catch (e) { /* not enabled */ }
  }

  // The ifIndex of the SVI carrying our SNMP connection: the address table row
  // whose IP equals the host we are talking to. Modifying or deleting this SVI
  // (or its VLAN) would cut the app's own connectivity, so it is protected.
  // Returns the ifIndex number, or null if not found (then nothing is locked).
  function managementIfIndex(s) {
    const host = s && s.target && s.target.host;
    if (!host) return null;
    const cv = (c) => (c == null ? '' : (c.value !== undefined ? c.value : (c.display !== undefined ? c.display : c)));
    for (const a of ((s.health && s.health.sviAddrs) || [])) {
      if (String(a.index) === String(host)) { const ix = parseInt(cv(a.rsIpAdEntIfIndex), 10); return Number.isFinite(ix) ? ix : null; }
    }
    return null;
  }
  // True if the given SVI ifIndex is the management interface.
  function isManagementIf(s, ifIndex) { const m = managementIfIndex(s); return m != null && ifIndex != null && parseInt(ifIndex, 10) === m; }
  // The VLAN whose interface holds the management address, or null.
  function managementVlan(s) {
    const m = managementIfIndex(s);
    if (m == null || !s.health) return null;
    for (const [vlan, r] of derivePorts(s, s.health).sviByVlan) if (parseInt(r.index, 10) === m) return Number(vlan);
    return null;
  }
  // What a port faces when it looks like an uplink (derivePorts), or null.
  // The app's own connection most likely runs through such a port, so a
  // write that could stop it passing that traffic is locked there (§B6).
  function uplinkOf(s, ifIndex) {
    if (!s.health) return null;
    const u = derivePorts(s, s.health).uplinks;
    return u.get(portNameOf(s, ifIndex)) || u.get(String(ifIndex)) || null;
  }

  // After an SVI/IPv4 change the switch needs a moment to create the L3
  // interface row (and, for DHCP, to obtain a lease). Refresh the VLAN + SVI
  // tables twice - soon, and again a few seconds later - so the table reflects
  // the change without the user having to reload. Light, targeted walks only.
  // Returns the first refresh's promise, so a write's runButtonAction settle
  // holds its spinner until the table shows the change (§B6).
  function refreshSvi(s) {
    setTimeout(() => refreshTables(s, ['vlans', 'interfaces', 'sviAddrs']), 4500);
    return new Promise((res) => { setTimeout(() => { refreshTables(s, ['vlans', 'interfaces', 'sviAddrs']).then(res, res); }, 1000); });
  }

  // What an L3 interface is called, from its ifIndex: a VLAN SVI (its row in
  // the interface table is named after the VLAN id, as vlanSviIfIndex reads
  // it) or a port (named like gi1/0/3). Returns an iface for buildSviEditor.
  function l3Iface(s, ifIndex) {
    const h = s.health || {};
    const cv = (c) => (c == null ? '' : String(c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const row = (h.interfaces || []).find((r) => String(r.index) === String(ifIndex));
    const nm = row ? cv(row.rlifPresentName).trim() : '';
    if (/^\d+$/.test(nm) && (h.vlans || []).some((v) => String(v.index) === nm)) return vlanIface({ id: Number(nm) });
    if (nm) return { name: 'Port ' + nm, noun: 'port' };
    return { name: 'ifIndex ' + ifIndex, noun: 'interface' };
  }

  // The user IPv4 addresses on the switch's L3 interfaces: rsIpAddrTable rows
  // owned static(1) or dhcp(2) - internal(3)/default(4) are the switch's own
  // system addresses. A DHCP interface without a lease shows a 0.x
  // placeholder, reported as no address yet. Same source and filter as the
  // VLAN table's IPv4 column and the Interfaces table's routed-port address.
  function ipv4Addresses(s) {
    const cv = (c) => (c == null ? '' : (c.value !== undefined ? c.value : (c.display !== undefined ? c.display : c)));
    const out = [];
    for (const a of ((s.health && s.health.sviAddrs) || [])) {
      const owner = parseInt(cv(a.rsIpAdEntOwner), 10);
      if (owner !== 1 && owner !== 2) continue;
      const ip = String(a.index);
      const real = isRealIp(ip);
      if (owner === 1 && !real) continue;
      const ifIndex = parseInt(cv(a.rsIpAdEntIfIndex), 10);
      if (!Number.isFinite(ifIndex)) continue;
      const mask = String(cv(a.rsIpAdEntNetMask) || '');
      out.push({ ip, real, owner, ifIndex, mask, pref: real && mask ? maskToPref(mask) : null });
    }
    return out;
  }

  // The interfaces an address can be added to: every VLAN, and every routed
  // (no switchport) port, that has no user address yet. A VLAN's SVI ifIndex
  // may not be known until it is read (ifIndex null -> vlanSviIfIndex).
  function ipv4AddCandidates(s) {
    const h = s.health || {};
    const cv = (c) => (c == null ? '' : String(c.value !== undefined ? c.value : (c.display !== undefined && c.display !== null ? c.display : c)));
    const used = new Set(ipv4Addresses(s).map((a) => a.ifIndex));
    const sviByVlan = new Map();
    for (const r of (h.interfaces || [])) {
      const nm = cv(r.rlifPresentName).trim();
      if (/^\d+$/.test(nm)) sviByVlan.set(nm, parseInt(r.index, 10));
    }
    const out = [];
    for (const v of (h.vlans || [])) {
      const ifx = sviByVlan.has(String(v.index)) ? sviByVlan.get(String(v.index)) : null;
      if (ifx != null && (used.has(ifx) || isManagementIf(s, ifx))) continue;
      out.push({ iface: vlanIface({ id: Number(v.index) }), ifIndex: ifx });
    }
    for (const r of (h.portL2L3 || [])) {
      if (parseInt(cv(r.vlanSwitchPortModeCategory), 10) !== 2) continue;   // 2 = l3 routed
      const ifx = parseInt(r.index, 10);
      if (!Number.isFinite(ifx) || used.has(ifx) || isManagementIf(s, ifx)) continue;
      out.push({ iface: l3Iface(s, ifx), ifIndex: ifx });
    }
    return out;
  }

  // Edit one interface's address: the shared editor in its own popout, which
  // closes once a change has settled (the table then shows the result).
  function openIpv4Editor(s, iface, ifIndex) {
    openTabbedPopout(s, iface.name + ' \u00b7 IPv4', [{ label: 'IPv4', fill: (pane, close) => {
      buildSviEditor(s, iface, ifIndex, pane, close);
    } }], []);
  }

  // Add an address: pick the interface, then the shared Static/DHCP form.
  function openIpv4AddForm(s) {
    const cands = ipv4AddCandidates(s);
    openTabbedPopout(s, 'Add IPv4 address', [{ label: 'Add IPv4 address', fill: (pane, close) => {
      if (!cands.length) {
        pane.appendChild(el('div', 'card-sub', 'Every VLAN and routed port already has an IPv4 address. Create a VLAN, or make a port routed on its VLANs tab, to add another.'));
        return;
      }
      const pick = el('div', 'snmp-form acl-form');
      const sec = formSection('Interface');
      const sel = selectInput(cands.map((c, i) => ({ label: c.iface.name, value: String(i) })), '0');
      sec.body.appendChild(field('Interface', sel));
      pick.appendChild(sec.sec);
      pane.appendChild(pick);
      const formWrap = el('div');
      pane.appendChild(formWrap);
      let token = 0;   // a newer pick wins over a slower ifIndex read
      const show = async () => {
        const mine = ++token;
        const c = cands[parseInt(sel.value, 10)];
        clear(formWrap);
        let ifx = c.ifIndex;
        if (ifx == null && c.iface.vlanId != null) {
          formWrap.appendChild(el('div', 'card-sub', 'Reading IPv4 interface\u2026'));
          ifx = await vlanSviIfIndex(s, c.iface.vlanId);
          if (mine !== token) return;
          clear(formWrap);
        }
        if (ifx == null) { formWrap.appendChild(errLine('Could not resolve this ' + c.iface.noun + '\u2019s L3 ifIndex (needed to add an address).')); return; }
        // A VLAN read just now may turn out to carry the management address:
        // the shared editor then shows the lock instead of a form.
        if (isManagementIf(s, ifx)) { buildSviEditor(s, c.iface, ifx, formWrap, close); return; }
        sviConfigForm(s, c.iface, ifx, formWrap, null, false, close);
      };
      sel.addEventListener('change', show);
      show();
    } }], []);
  }

  // ===========================================================================
  // IPv4 Addressing panel (panel key 'routing', kept so saved dashboard
  // layouts still place it). Read + write: the IPv4 interfaces section above
  // (every VLAN SVI and routed port address), global L3 status, the forwarding
  // table (paginated), editable static routes, DNS client status, nameservers
  // and static host mappings. Uses the keyed-table engine and runButtonAction
  // like every other module. OIDs are the standard ipForwarding/ipCidrRouteTable
  // and the Cisco rlIpStaticRoute/rlDnsCl tables (see health.js walks).
  //
  // Static route index (rlIpStaticRouteTable, plain IPv4): the row is addressed
  // by <dest>.<mask>.<tos>.<nextHop>; create via RowStatus createAndGo(4) with
  // Type set, delete via destroy(6). DNS domain/host/nameserver rows use their
  // own RowStatus with the indices documented inline below.
  // ===========================================================================
  const ROUTE_PROTO = { 1: 'other', 2: 'local', 3: 'netmgmt', 4: 'icmp', 5: 'egp',
    6: 'ggp', 7: 'hello', 8: 'rip', 9: 'isIs', 10: 'esIs', 11: 'ciscoIgrp',
    12: 'bbnSpfIgp', 13: 'ospf', 14: 'bgp' };
  const ROUTE_TYPE = { 1: 'other', 2: 'reject', 3: 'local', 4: 'remote' };
  // Where a route came from, in words.
  const ROUTE_PROTO_WORDS = { 2: 'Connected', 3: 'Static', 8: 'RIP', 13: 'OSPF', 14: 'BGP' };
  // The administrative distance a route gets from its source: the switch's
  // rlInetRoutingDistanceTable row for IPv4 (index 1), by ipCidrRouteProto.
  const ROUTE_DISTANCE_COL = { 2: 'rlInetRoutingDistanceConnected', 3: 'rlInetRoutingDistanceStatic',
    8: 'rlInetRoutingDistanceRip', 13: 'rlInetRoutingDistanceOspfInternal' };
  const CIDR_TYPE_WORDS = { 1: 'Other', 2: 'Reject', 3: 'Local', 4: 'Remote' };   // ipCidrRouteType
  // The interface a static route goes out of: the forwarding table's, once
  // the route is in use.
  function staticRouteOut(s, dest, mask, nh) {
    const r = ((s.health && s.health.routeTable) || []).find((x) => ['Dest', 'Mask', 'NextHop'].every((k, i) => String(cellValue(x['ipCidrRoute' + k])) === [dest, mask, nh][i]));
    const ifx = r ? parseInt(String(cellValue(r.ipCidrRouteIfIndex)).replace(/,/g, ''), 10) : 0;
    return ifx ? l3Iface(s, ifx).name : '\u2014';
  }
  function routeDistanceOf(h, proto) {
    const row = (h.routeDistance || []).find((d) => String(d.index) === '1');
    const col = ROUTE_DISTANCE_COL[proto];
    return row && col && row[col] != null ? cellValue(row[col]) : '\u2014';
  }
  // CISCOSB-IPROUTER rlIpStaticRouteType: reject(1), local(2), remote(3). Not
  // the RFC ipCidrRouteType numbers: the switch refuses remote = 4 (WrongValue,
  // 2026-11-25 switch test) and its own rows read remote(3).
  const STATIC_ROUTE_TYPE = { 1: 'reject', 2: 'local', 3: 'remote' };
  const DNS_ROUTE = {
    forwarding: '1.3.6.1.2.1.4.1',                       // ipForwarding scalar
    dnsEnable:  '1.3.6.1.4.1.9.6.1.101.93.2',            // rlDnsClEnable scalar
    // rlIpStaticRouteTable columns (26.17.1.1.C)
    srDest: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.1', srMask: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.2', srNextHop: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.4',
    srType: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.6', srMetric: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.5',
    srRowStatus: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.9',
    // rlDnsClDomainNameTable (93.3.1.C), indexed by the domain name as OID
    domOwner: '1.3.6.1.4.1.9.6.1.101.93.3.1.2', domRowStatus: '1.3.6.1.4.1.9.6.1.101.93.3.1.3',
    // rlDnsClNamesTable (93.6.1.C) static host mapping, indexed by name + index
    // and rlDnsClNamesInetTable (93.8.1.C), the same for an IPv6 address
    hostInet: '1.3.6.1.4.1.9.6.1.101.93.8.1', clearHosts: '1.3.6.1.4.1.9.6.1.101.93.17',
    hostAddr: '1.3.6.1.4.1.9.6.1.101.93.6.1.4', hostRowStatus: '1.3.6.1.4.1.9.6.1.101.93.6.1.5',
    // rlDnsResConfigSbeltInetTable (93.9.1.C) - the Cisco WRITABLE nameserver
    // table (the standard MIB-II sbelt at 32.2.1.1.4 is read-only on this model).
    // Index: AddrType . <len>.<addr bytes> . SubTree(root=0) . Class(IN=1).
    nsInetName:   '1.3.6.1.4.1.9.6.1.101.93.9.1.3',   // rc: DnsName
    nsInetPref:   '1.3.6.1.4.1.9.6.1.101.93.9.1.5',   // rc: preference
    nsInetStatus: '1.3.6.1.4.1.9.6.1.101.93.9.1.8',   // rc: sbelt RowStatus (add path)
    // DNS-client-v2 servers table RowStatus - the delete path the switch accepts.
    v2ServerStatus: '1.3.6.1.4.1.9.6.1.101.93.15.1.8'
  };

  function paintRoutingPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    const dv = (c, fb) => (c == null ? (fb !== undefined ? fb : '') : (c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const num = (c) => { const v = c && (c.value !== undefined ? c.value : c.display); const n = parseInt(v, 10); return Number.isFinite(n) ? n : null; };

    if (!h) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); return; }

    // Load the module's on-demand tables once per visit (standard §4). Skip while
    // reconciling (we are mid-paint) to avoid re-entrancy.
    if (!s._ktReconcile) ensureRoutingLoaded(s);

    // Scaffolding helper (standard §2): builds a section title + optional add
    // control, and is a no-op during a reconcile pass so the keyed tables diff
    // in place without the panel being torn down.
    // Design v3: a sub-heading with its add button at the right.
    const section = (title, note, addLabel, onAdd) => {
      if (s._ktReconcile) return;
      body.appendChild(subHead(title, note, addLabel && s.target ? headBtn('+ ' + addLabel, onAdd) : null).node);
    };
    const lockedCell = (why) => { const t = el('span', 'pill idle', 'Locked'); t.title = why; return { cellNode: t, sig: 'locked' }; };
    const fwd = num(h.scalars && h.scalars.ipForwarding);
    const dnsOn = num(h.scalars && h.scalars.rlDnsClEnable);

    // DNS Settings' polling comes from the ipv6 reader (ALSO_READS).
    const v6 = s._v6Set = s._v6Set || {};
    if (!s._ktReconcile && s.target && pageKey(s) === 'dns') panelEnsure(s, 'ipv6');
    const poll = (v6.data && !v6.data.error && v6.data.dns) || {};
    const pollRow = (field, title, desc, min, max, dflt, unit, useDefault) => settingRow('dns' + field, title, desc,
      { cellNode: numberSet(poll[field], min, max, (n, btn) => panelWrite('ipv6', btn, s, '/api/dns/settings', { [field]: n }, 'Set the ' + title.toLowerCase()), title, { unit, dflt, useDefault }), sig: field + ':' + poll[field] });
    const ownDomain = (h.dnsDomains || []).find((r) => num(r.rlDnsClDomainNameOwner) === 1);
    const domainWas = ownDomain ? dnsNameIndexToStr(dv(ownDomain.index)) : '';
    const domainRow = () => settingRow('dnsdomain', 'Default domain name', 'Added to a name without a dot when the switch looks it up.',
      !s.target ? { v: domainWas || 'None' } : { cellNode: textSet(domainWas, (v, btn) => setDefaultDomain(s, ownDomain, v.trim(), btn), 'Default domain name', { max: 158, size: 32 }), sig: 'dom:' + domainWas });

    if (gateMoved(s, p, 'dns', [dnsOn, domainWas])) return;

    // ---- switch-wide: routing and the DNS client, as setting rows ----
    mountSettings(body, s, p, 'ip:global', [
      settingRow('routing', 'IPv4 routing', 'Whether the switch passes traffic between its VLANs and routed ports.',
        fwd == null ? { v: 'Not reported' } : (s.target ? toggleCell(fwd === 1, (btn) => runButtonAction(btn, {
          failLabel: (fwd === 1 ? 'Turn off' : 'Turn on') + ' IPv4 routing',
          run: () => sidePost('/api/ipv4/routing', { target: s.target, on: fwd !== 1 }),
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => markConfigDirty(s), settle: () => refresh()
        }), { label: 'IPv4 routing', danger: true, explain: 'Devices on different VLANs stop reaching each other through this switch. If this app is on another VLAN than the switch\u2019s address, it is cut off too.' }) : onOffCell(fwd === 1))),
      settingRow('dns', 'DNS', 'Lets the switch look up names, for example in ping or for an NTP server given by name.',
        dnsOn == null ? { v: 'Not reported' } : (s.target ? toggleCell(dnsOn === 1, (btn) => runButtonAction(btn, {
          failLabel: (dnsOn === 1 ? 'Turn off' : 'Turn on') + ' the DNS client',
          run: () => snmpSetResult(s, { oid: DNS_ROUTE.dnsEnable + '.0', type: 'Integer', value: dnsOn === 1 ? 2 : 1 }),
          ok: (res) => res && res.ok && !(res.body && res.body.error),
          onApplied: () => markConfigDirty(s), settle: () => refresh()
        }), { label: 'DNS' }) : onOffCell(dnsOn === 1)))
    ].concat(dnsOn !== 1 || poll.retries == null ? [] : [
      pollRow('retries', 'Polling retries', 'How many times the switch asks again before it gives up.', 0, 16, 1),
      pollRow('timeoutSec', 'Polling timeout', 'How long it waits for an answer before it asks again.', 1, 60, 2, 's'),
      pollRow('pollIntervalSec', 'Polling interval', 'How long it waits after giving up before it asks for the same name anew. At least 2 \u00d7 (retries + 1) \u00d7 timeout; the switch raises it by itself when those go up.', 2, 3600, 8, 's', true)
    ], dnsOn === 1 ? [domainRow()] : []));
    // Hidden until on (A5): polling and the domain name with DNS off.
    if (dnsOn === 2 && !s._ktReconcile && pageKey(s) === 'dns') body.appendChild(offNote('Turn on DNS to see its polling and default domain name', [domainWas && 'domain ' + domainWas]));
    const emptyNote = (msg) => { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', msg)); };
    const refresh = () => routingRefresh(s);   // single shared refresh (standard §5)

    // ---- IPv4 interfaces: the address of every VLAN SVI and routed port ----
    // From sviAddrs (periodic walk), so nothing extra is fetched. A row opens
    // that interface's editor (static or DHCP); Delete removes the address or
    // turns its DHCP client off. The management interface is locked (§B6).
    const addrs = ipv4Addresses(s);
    section('IPv4 Interface Table', 'The switch\u2019s own address on each VLAN or routed port.', 'Add address', () => openIpv4AddForm(s));
    if (addrs.length) {
      const arows = addrs.map((a) => {
        const iface = l3Iface(s, a.ifIndex);
        const cells = [
          { v: iface.name, click: s.target ? { open: () => openIpv4Editor(s, iface, a.ifIndex) } : undefined },
          { v: a.owner === 2 ? 'DHCP' : 'Static' },
          { v: a.real ? a.ip : '\u2014', mono: a.real }, { v: a.real ? a.mask : '\u2014', mono: a.real },
          a.real ? { pill: 'good', v: 'Valid' } : { pill: 'idle', v: 'Not received' } ];
        if (s.target) {
          if (isManagementIf(s, a.ifIndex)) {
            cells.push(lockedCell('This address carries this app\u2019s connection to the switch. Changing or removing it could cut this PC off, so it is locked.'));
          } else {
            const dhcp = a.owner === 2;
            const del = actGroup([actBtn('Edit', () => openIpv4Editor(s, iface, a.ifIndex), '', 'Change the address of ' + iface.name), actBtnConfirm('Delete', (e) => {
              runButtonAction(e.currentTarget, {
                failLabel: 'Delete address',
                run: () => removeIfAddress(s, a.ifIndex, dhcp ? null : { ip: a.ip }, dhcp),
                ok: (r) => r && r.ok,
                error: (r) => (r && r.error) || 'the switch rejected it',
                onApplied: () => markConfigDirty(s),
                settle: () => refreshSvi(s)
              });
            }, 'danger', dhcp ? 'Turn off DHCP on ' + iface.name : 'Delete ' + a.ip + ' from ' + iface.name)]);
            cells.push({ cellNode: del, sig: 'del' });
          }
        }
        return { key: 'ip:' + a.ip + '@' + a.ifIndex, cells: cells };
      });
      mountInto(body, s, p, 'ipv4Addrs', ['Interface', 'IP address type', 'IP address', 'Mask', 'Status'].concat(s.target ? [''] : []), arows);
    } else { emptyNote('The switch has no IPv4 address.'); }

    // ---- Routing table (read-only, paginated) ----
    const routes = (h.routeTable || []);
    section('IPv4 Forwarding Table', 'The routes the switch is using now, from every source.');
    if (routes.length) {
      const rrows = routes.map((r) => {
        const dest = dv(r.ipCidrRouteDest), mask = dv(r.ipCidrRouteMask), nh = dv(r.ipCidrRouteNextHop);
        return { key: 'rt:' + dest + '/' + mask + '>' + nh, cells: [
          { v: dest, mono: true }, { v: String(maskToPref(mask) == null ? mask : maskToPref(mask)), mono: true },
          { v: CIDR_TYPE_WORDS[num(r.ipCidrRouteType)] || dv(r.ipCidrRouteType) },
          { v: nh && nh !== '0.0.0.0' ? nh : 'Direct', mono: !!(nh && nh !== '0.0.0.0') },
          { v: ROUTE_PROTO_WORDS[num(r.ipCidrRouteProto)] || sentenceCase(ROUTE_PROTO[num(r.ipCidrRouteProto)] || dv(r.ipCidrRouteProto)) },
          { v: r.ipCidrRouteMetric1 == null || num(r.ipCidrRouteMetric1) < 0 ? '\u2014' : dv(r.ipCidrRouteMetric1), mono: true },
          { v: routeDistanceOf(h, num(r.ipCidrRouteProto)), mono: true },
          { v: num(r.ipCidrRouteIfIndex) ? l3Iface(s, num(r.ipCidrRouteIfIndex)).name : '\u2014' } ] };
      });
      mountInto(body, s, p, 'routeTable',
        ['Destination IP prefix', 'Prefix length', 'Route type', 'Next hop router IP address', 'Route owner', 'Metric', 'Administrative distance', 'Outgoing interface'], rrows, { pageSize: 50 });
    } else { emptyNote('No routes reported.'); }

    // ---- Static routes (editable) ----
    const statics = (h.staticRoutes || []);
    section('IPv4 Static Routes Table', 'Routes added by hand.', 'Add route', () => openStaticRouteForm(s));
    if (statics.length) {
      const srows = statics.map((r) => {
        const dest = dv(r.rlIpStaticRouteDest), mask = dv(r.rlIpStaticRouteMask), nh = dv(r.rlIpStaticRouteNextHop);
        const cells = [
          { v: dest, mono: true }, { v: String(maskToPref(mask) == null ? mask : maskToPref(mask)), mono: true },
          { v: sentenceCase(STATIC_ROUTE_TYPE[num(r.rlIpStaticRouteType)] || dv(r.rlIpStaticRouteType)) },
          { v: nh || '\u2014', mono: !!nh },
          { v: dv(r.rlIpStaticRouteMetric), mono: true },
          { v: staticRouteOut(s, dest, mask, nh) },
          num(r.rlIpStaticRouteForwardingStatus) === 1 ? { pill: 'good', v: 'In use' } : { pill: 'idle', v: 'Not in use' } ];
        if (s.target) {
          const risk = routeDeleteRisk(s, dest, mask, nh);
          if (risk) {
            // Locked: deleting this route could cut the app's SNMP path. Show a
            // disabled control with the reason, same protection as the mgmt SVI.
            cells.push(lockedCell(risk));
          } else {
            const del = actGroup([actBtn('Edit', () => openStaticRouteForm(s, { dest, mask, nh, metric: num(r.rlIpStaticRouteMetric) }), '', 'Change the metric of the route to ' + dest), actBtnConfirm('Delete', (e) => {
              runButtonAction(e.currentTarget, {
                failLabel: 'Delete route',
                run: () => rowStatusDelete(s, DNS_ROUTE.srRowStatus + '.' + ipToOidIndex(dest) + '.' + ipToOidIndex(mask) + '.0.' + ipToOidIndex(nh)),
                ok: (res) => res && res.ok && !(res.body && res.body.error),
                onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s)
              });
            }, 'danger', 'Delete static route ' + dest)]);
            cells.push({ cellNode: del, sig: 'del' + num(r.rlIpStaticRouteMetric) });
          }
        }
        return { key: 'sr:' + dest + '/' + mask + '>' + nh, cells: cells };
      });
      const cols = ['Destination IP prefix', 'Prefix length', 'Route type', 'Next hop router IP address', 'Metric', 'Outgoing interface', 'Status'].concat(s.target ? [''] : []);
      mountInto(body, s, p, 'staticRoutes', cols, srows);
    } else { emptyNote('No static routes configured.'); }

    // The switch's DNS pages in its order: DNS Settings' server table, Search List, Host Mapping.
    // Nameservers come from the DNS-client-v2 servers table (93.15) - the table
    // the CLI "ip name-server" uses and the only one whose RowStatus delete the
    // switch accepts. Everything is in the row index (address, source 1=static /
    // 3=dhcpv6 / 4=dhcpv4, preference); only RowStatus is a readable value.
    // IPv4 and IPv6 servers share the one table, as on the switch.
    const serversV2 = (h.dnsServersV2 || []);
    section('DNS Server Table', 'The servers the switch asks to look up names.', 'Add server', () => openNameserverForm(s));
    if (serversV2.length) {
      const nrows = [];
      serversV2.forEach((r, i) => {
        const info = dnsV2ServerIndex(r.index);
        const addr = info ? info.addr : dv(r.index);
        const isStatic = info ? info.source === 1 : true;    // 1=static, 3/4=dhcp
        const source = !info || info.source === 1 ? 'Static' : info.source === 3 ? 'DHCPv6' : 'DHCPv4';
        // The switch's page counts preferences from 1; the table from 0.
        const cells = [{ v: addr, mono: true }, { v: info ? String(info.pref + 1) : '\u2014', mono: true }, { v: source },
          { v: info && info.source !== 1 && info.ifIndex ? l3Iface(s, info.ifIndex).name : '\u2014' }];
        if (s.target && r.index && isStatic) {
          // Delete via the v2 RowStatus with the row's own index (rule 6: the
          // authoritative index the switch stores). This is the path the switch
          // accepts, unlike the sbelt table.
          const del = actGroup([actBtnConfirm('Delete', (e) => {
            runButtonAction(e.currentTarget, {
              failLabel: 'Delete nameserver',
              run: () => rowStatusDelete(s, DNS_ROUTE.v2ServerStatus + '.' + r.index),
              ok: (res) => res && res.ok && !(res.body && res.body.error),
              onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s)
            });
          }, 'danger', 'Delete nameserver ' + addr)]);
          cells.push({ cellNode: del, sig: 'del' });
        } else if (s.target) {
          // A dhcp-sourced server is switch-owned; no SNMP delete.
          cells.push(lockedCell('DHCP gave the switch this server. Change it on the DHCP server.'));
        }
        nrows.push({ key: 'ns:' + (r.index || addr) + ':' + i, cells: cells });
      });
      const cols = ['DNS server', 'Preference', 'Source', 'Interface'].concat(s.target ? [''] : []);
      mountInto(body, s, p, 'nameservers', cols, nrows);
    } else { emptyNote('No DNS server is set or learned.'); }

    // ---- DNS domains / search suffixes (editable) ----
    const domains = (h.dnsDomains || []);
    section('Domain Name Search List Table', domains.length ? 'added to a short name when the switch looks it up' : 'none', 'Add domain', () => openDnsDomainForm(s));
    // Where each came from (rlDnsClv2DomainNameTable, 93.14): the index is
    // source, interface, preference and the name.
    const domainFrom = new Map();
    for (const r of (h.dnsDomainsV2 || [])) {
      const at = String(dv(r.index)).split('.');
      domainFrom.set(dnsNameIndexToStr(at.slice(3).join('.')), { source: Number(at[0]), ifIndex: Number(at[1]), pref: Number(at[2]) });
    }
    if (domains.length) {
      const drows = domains.map((r) => {
        const name = dnsNameIndexToStr(dv(r.index));   // domain name is the DnsNameAsIndex
        const from = domainFrom.get(name) || { source: 1 };
        const cells = [{ v: name }, { v: from.source === 1 ? 'Static' : from.source === 3 ? 'DHCPv6' : 'DHCPv4' },
          { v: from.source !== 1 && from.ifIndex ? l3Iface(s, from.ifIndex).name : '\u2014' }, { v: from.pref == null ? '\u2014' : String(from.pref), mono: true }];
        if (s.target && r.index) {
          // Delete by the row's authoritative index (what the switch stores),
          // consistent with the host and nameserver deletes.
          const del = actGroup([actBtnConfirm('Delete', (e) => {
            runButtonAction(e.currentTarget, {
              failLabel: 'Delete domain',
              run: () => rowStatusDelete(s, DNS_ROUTE.domRowStatus + '.' + r.index),
              ok: (res) => res && res.ok && !(res.body && res.body.error),
              onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s)
            });
          }, 'danger', 'Delete domain ' + name)]);
          cells.push({ cellNode: del, sig: 'del' });
        }
        return { key: 'dom:' + (r.index || name), cells: cells };
      });
      mountInto(body, s, p, 'dnsDomains', ['Domain name', 'Source', 'Interface', 'Preference'].concat(s.target ? [''] : []), drows);
    }

    // ---- Nameservers (static sbelt + DHCP-learned) ----
    // ---- Static host mappings (editable) ----
    // Every name the switch knows (rlDnsClv2UnifiedCacheTable, 93.18): the
    // index holds the name, then source, state, address kind and a number. A
    // name set by hand that the cache does not list yet is shown from its own
    // table. Only a name set by hand has a row that Delete can remove.
    const SOURCES = { 1: 'Static', 2: 'Dynamic', 3: 'Static' };
    const STATES = { 1: 'OK', 2: 'Not found', 3: 'Not answered' };
    const mine = new Map();
    for (const r of (h.dnsHosts || [])) mine.set(dnsNameIndexToStr(dv(r.index)) + ' ' + dv(r.rlDnsClNamesAddr), DNS_ROUTE.hostRowStatus + '.' + r.index);
    for (const r of (h.dnsHostsInet || [])) {
      const at = dnsNameIndexToStr(dv(r.index)) + ' ' + inetText(r.rlDnsClNamesInetAddr);
      if (!mine.has(at)) mine.set(at, DNS_ROUTE.hostInet + '.7.' + r.index);
    }
    const seen = new Set();
    const hosts = [];
    for (const r of (h.dnsCache || [])) {
      const at = dnsNameIndexParse(dv(r.index));
      if (!at) continue;
      const [source, state, kind] = at.rest;
      const addr = state === 1 ? inetText(r.rlDnsClv2UnifiedCacheInetAddr) : '';
      seen.add(at.name + ' ' + addr);
      hosts.push({ key: String(r.index), name: at.name, addr, version: kind === 1 ? 'IPv6' : 'IPv4', type: SOURCES[source] || String(source), status: STATES[state] || String(state),
        ttl: source === 2 ? dv(r.rlDnsClv2UnifiedCacheTTL) : '', left: source === 2 ? dv(r.rlDnsClv2UnifiedCacheRemainingTTL) : '', del: source === 2 ? '' : mine.get(at.name + ' ' + addr) });
    }
    for (const [k, oid] of mine) {
      if (seen.has(k)) continue;
      const [name, addr] = k.split(' ');
      hosts.push({ key: k, name, addr, version: addr.indexOf(':') >= 0 ? 'IPv6' : 'IPv4', type: 'Static', status: 'OK', ttl: '', left: '', del: oid });
    }
    if (s.target) {
      section('Clear Table', '');
      mountSettings(body, s, p, 'dnsclear', [settingRow('clear', 'Clear table', 'Forget names: the ones set by hand, the ones the switch looked up, or both.', {
        cellNode: actGroup([['Static Only', 1], ['Dynamic Only', 2], ['All Dynamic & Static', 3]].map(([label, value]) => actBtnConfirm(label, (e) => {
          runButtonAction(e.currentTarget, {
            failLabel: 'Clear the host mapping table',
            run: () => snmpSetResult(s, { oid: DNS_ROUTE.clearHosts + '.0', type: 'Integer', value }),
            ok: (res) => res && res.ok && !(res.body && res.body.error),
            onApplied: () => { if (value !== 2) markConfigDirty(s); }, settle: () => routingRefresh(s)
          });
        }, value === 2 ? '' : 'danger', 'Clear the table: ' + label))), sig: 'clear' })]);
    }
    section('Host Mapping Table', hosts.length ? 'The names the switch knows and their addresses.' : 'none', 'Add host name', () => openDnsHostForm(s));
    if (hosts.length) {
      mountInto(body, s, p, 'dnsHosts', ['Host name', 'IP address', 'IP version', 'Type', 'Status', 'TTL', 'Remaining TTL'].concat(s.target ? [''] : []), hosts.map((x) => ({
        key: 'host:' + x.key,
        cells: [{ v: x.name }, { v: x.addr || '\u2014', mono: true }, { v: x.version }, { v: x.type }, x.status === 'OK' ? { v: 'OK' } : { pill: 'warn', v: x.status },
          { v: x.ttl === '' ? '\u2014' : x.ttl + ' s', mono: true }, { v: x.left === '' ? '\u2014' : x.left + ' s', mono: true }]
          .concat(!s.target ? [] : [!x.del ? { v: '' } : { cellNode: actGroup([actBtnConfirm('Delete', (e) => {
            runButtonAction(e.currentTarget, {
              failLabel: 'Delete host',
              run: () => rowStatusDelete(s, x.del),
              ok: (res) => res && res.ok && !(res.body && res.body.error),
              onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s)
            });
          }, 'danger', 'Delete host mapping ' + x.name)]), sig: 'del:' + x.del }])
      })));
    }
  }

  // An InetAddress cell as text: the server sends the bytes as hex or as an address.
  function inetText(c) {
    const v = String(cellValue(c) == null ? '' : cellValue(c)).trim();
    const hex = v.replace(/^0x/i, '').replace(/\s*\(hex\)$/i, '').replace(/[: -]/g, '');
    if (/^[0-9a-f]{8}$/i.test(hex) && v.indexOf('.') < 0) return hex.match(/../g).map((x) => parseInt(x, 16)).join('.');
    if (/^[0-9a-f]{32}$/i.test(hex)) return hexToIpv6(hex);
    // Bytes that all happen to be letters come as text.
    if (v.length === 4) return Array.from(v).map((x) => x.charCodeAt(0)).join('.');
    return v;
  }

  // --- Add-forms for the routing/DNS writes ---
  // The single refresh for the routing/DNS module. Delegates to refreshTables -
  // the canonical table-refresh path every other module uses - so it inherits
  // the proven behavior: it captures/restores scroll around the reconcile (no
  // bounce), defers when a full collection or a write is already in flight (no
  // colliding double-walk), reconciles the keyed panel in place, and returns a
  // promise that resolves once the UI has reflected the change (so a button
  // action spins until then). The module's tables are on-demand, which only
  // means they are not in the periodic walk; an explicit refreshTables request
  // fetches them normally. Marking _routingFetchedAt keeps the panel's lazy-load
  // guard from firing a redundant fetch on the reconcile paint.
  // Includes 'scalars' so the global L3 status and DNS-client status (both read
  // from scalars, not tables) update after a toggle - refreshTables merges the
  // scalar batch and the reconcile below repaints the scalar sections.
  const ROUTING_TABLES = ['routeTable', 'staticRoutes', 'dnsDomains', 'dnsDomainsV2', 'dnsServersV2', 'dnsHosts', 'dnsHostsInet', 'dnsCache', 'scalars'];
  function routingRefresh(s) {
    if (!s.target) return Promise.resolve();
    s._routingFetchedAt = Date.now();
    return refreshTables(s, ROUTING_TABLES);
  }
  // One-per-visit on-demand loader (standard §4): guard with both an in-flight
  // flag and a 30s timestamp so an empty result does not re-fetch every repaint.
  function ensureRoutingLoaded(s) {
    if (s._routingFetching || !s.target) return;
    if (s.health && s.health.complete) return;      // the full collection carries the route table
    if (Date.now() - (s._routingFetchedAt || 0) < 30000) return;
    s._routingFetching = true;
    routingRefresh(s).then(() => { s._routingFetching = false; },
                          () => { s._routingFetching = false; });
  }

  // Would deleting this static route risk cutting the app's own SNMP path to the
  // switch? True for the default route (0.0.0.0/0) - the usual way off-subnet
  // traffic (including ours, when the app is not on the switch's local subnet)
  // leaves the switch - and for any route whose destination network contains the
  // management IP we are talking to. Those routes get their Delete locked, the
  // same protection VLAN delete gives the management SVI. Returns a reason string
  // to show, or '' if the route is safe to delete.
  function routeDeleteRisk(s, dest, mask, nextHop) {
    const host = s && s.target && s.target.host;
    if (!host) return '';
    const toInt = (ip) => { const o = String(ip || '').split('.').map((n) => parseInt(n, 10)); return (o.length === 4 && o.every((n) => n >= 0 && n <= 255)) ? ((o[0] << 24) | (o[1] << 16) | (o[2] << 8) | o[3]) >>> 0 : null; };
    const d = toInt(dest), m = toInt(mask), h = toInt(host);
    // The default route: destination and mask both 0.0.0.0.
    if (d === 0 && m === 0) return 'the default route (0.0.0.0/0) carries this app\u2019s traffic to the switch; deleting it could cut off SNMP access, so it is locked.';
    // A route whose network contains the management IP (dest == host & mask).
    if (d != null && m != null && h != null && (h & m) === (d & m) && m !== 0) {
      return 'this route covers the management IP (' + host + ') this app uses to reach the switch; deleting it could cut off access, so it is locked.';
    }
    return '';
  }

  // The SET that adds a nameserver (rlDnsResConfigSbeltInetTable, 93.9). Its
  // rc columns go in the same PDU as createAndGo, because a bare RowStatus set
  // returns InconsistentValue. Preference 0, name = root ".". Null for a bad IP.
  function nameserverVarbinds(addr, pref) {
    const nsIdx = nameserverIndex(addr);
    if (!nsIdx) return null;
    return [
      { oid: DNS_ROUTE.nsInetName + '.' + nsIdx, type: 'OctetString', value: '.' },
      { oid: DNS_ROUTE.nsInetPref + '.' + nsIdx, type: 'Integer', value: pref || 0 },
      { oid: DNS_ROUTE.nsInetStatus + '.' + nsIdx, type: 'Integer', value: 4 }   // createAndGo
    ];
  }
  // The SET that adds a search domain (rlDnsClDomainNameTable, 93.3). Owner
  // static(1) goes WITH createAndGo; a bare RowStatus set returns NotWritable.
  function dnsDomainVarbinds(name) {
    const suffix = dnsNameIndex(name);
    return [
      { oid: DNS_ROUTE.domOwner + '.' + suffix, type: 'Integer', value: 1 },
      { oid: DNS_ROUTE.domRowStatus + '.' + suffix, type: 'Integer', value: 4 }
    ];
  }
  // The SET that adds a static host mapping (rlDnsClNamesTable, 93.6). Index is
  // DnsNameAsIndex . Owner . Index, as decoded from a switch-made row (<name>.1.0).
  // Another address of the same name takes the next number.
  function dnsHostIndex(name) { return dnsNameIndex(name) + '.1.0'; }
  function dnsHostVarbinds(name, addrs) {
    const vbs = [];
    [].concat(addrs).forEach((addr, i) => {
      const suffix = dnsNameIndex(name) + '.1.' + i;
      vbs.push({ oid: DNS_ROUTE.hostAddr + '.' + suffix, type: 'IpAddress', value: addr },
        { oid: DNS_ROUTE.hostRowStatus + '.' + suffix, type: 'Integer', value: 4 });
    });
    return vbs;
  }
  // The same for IPv6 (rlDnsClNamesInetTable, 93.8): a fourth index, the
  // record type AAAA (28).
  function dnsHostVarbinds6(name, addrs) {
    const vbs = [];
    addrs.forEach((addr, i) => {
      const suffix = dnsNameIndex(name) + '.1.' + i + '.28';
      vbs.push({ oid: DNS_ROUTE.hostInet + '.5.' + suffix, type: 'Integer', value: 2 },
        { oid: DNS_ROUTE.hostInet + '.6.' + suffix, type: 'OctetString', valueHex: ipv6ToHex(addr) },
        { oid: DNS_ROUTE.hostInet + '.7.' + suffix, type: 'Integer', value: 4 });
    });
    return vbs;
  }

  // The SET that adds a static route (rlIpStaticRouteTable, base 26.17).
  // Index = dest.mask.tos(0).nextHop; type remote(3) or reject(1), the metric, and
  // RowStatus createAndGo(4), in one PDU.
  function staticRouteVarbinds(dest, mask, nh, metric, type) {
    const suffix = ipToOidIndex(dest) + '.' + ipToOidIndex(mask) + '.0.' + ipToOidIndex(nh);
    return [
      { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.6.' + suffix, type: 'Integer', value: type || 3 },
      { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.5.' + suffix, type: 'Integer', value: metric },
      { oid: '1.3.6.1.4.1.9.6.1.101.26.17.1.1.9.' + suffix, type: 'Integer', value: 4 }
    ];
  }

  // DNS Settings' Default Domain Name: the one domain set by hand. The old
  // one goes first; if the new one is refused, the old one comes back.
  function setDefaultDomain(s, old, name, btn) {
    if (name && !/^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/.test(name)) { toast('Enter a domain name such as example.com.', 'error'); return null; }
    const good = (res) => res && res.ok && !(res.body && res.body.error);
    return runButtonAction(btn, {
      failLabel: 'Set the default domain name',
      run: async () => {
        if (old) { const gone = await rowStatusDelete(s, DNS_ROUTE.domRowStatus + '.' + old.index); if (!good(gone) || !name) return gone; }
        const made = await snmpSetResult(s, dnsDomainVarbinds(name));
        if (!good(made) && old) await snmpSetResult(s, dnsDomainVarbinds(dnsNameIndexToStr(String(cellValue(old.index)))));
        return made;
      },
      ok: good, onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s)
    });
  }

  // Add, and Edit of a route there is (its metric; the rest is its key).
  function openStaticRouteForm(s, r) {
    const dest = textInput('', '10.1.0.0'), nh = textInput('', '192.0.2.1');
    const how = choicePick([{ label: 'Network Mask', value: 'mask' }, { label: 'Prefix Length', value: 'len' }], 'mask', 'Mask');
    const mask = textInput('', '255.255.0.0'), len = numberBox('', 0, 32, 'Prefix length');
    const type = choicePick([{ label: 'Reject', value: '1' }, { label: 'Remote', value: '3' }], '3', 'Route type');
    const own = choicePick([{ label: 'Use Default', value: '' }, { label: 'User Defined', value: 'own' }], r ? 'own' : '', 'Metric');
    const metric = numberBox(r ? String(r.metric) : '4', 1, 255, 'Metric');
    const text = (v) => el('span', 'mono', v);
    // As on the switch's page: a box opens with the choice beside it.
    const sync = () => { mask.disabled = how.value() !== 'mask'; len.disabled = how.value() !== 'len'; nh.disabled = type.value() === '1'; metric.disabled = !own.value(); };
    for (const x of [how, type, own]) x.onChange(sync);
    sync();
    fieldsDialog(s, r ? 'Edit static route' : 'Add static route', r
      ? [['Destination IP prefix', text(r.dest)], ['Mask', text(r.mask)], ['Next hop router IP address', text(r.nh)], ['Metric', own.node], ['User defined metric', metric, rangeHint(1, 255, 4)]]
      : [['Destination IP prefix', dest], ['Mask', how.node], ['Network mask', mask], ['Prefix length', len, rangeHint(0, 32)], ['Route type', type.node],
        ['Next hop router IP address', nh], ['Metric', own.node], ['User defined metric', metric, rangeHint(1, 255, 4)]], (btn) => {
      const m = own.value() ? Number(metric.value) : 4;
      if (own.value() && (!metric.value || !metric.checkValidity())) { toast('The metric is 1 to 255.', 'error'); return; }
      if (r) {
        if (m === r.metric) { toast('Nothing changed.', 'ok'); return; }
        dnsWrite(s, btn, 'Edit static route', () => snmpSetResult(s, { oid: DNS_ROUTE.srMetric + '.' + ipToOidIndex(r.dest) + '.' + ipToOidIndex(r.mask) + '.0.' + ipToOidIndex(r.nh), type: 'Integer', value: m }));
        return;
      }
      const reject = type.value() === '1';
      const to = dest.value.trim(), at = reject ? '0.0.0.0' : nh.value.trim();
      const net = how.value() === 'len' ? (len.value !== '' && len.checkValidity() ? prefToMask(Number(len.value)) : '') : mask.value.trim();
      if (!V4_TEXT.test(to) || !V4_TEXT.test(net) || !V4_TEXT.test(at)) { toast('Enter the destination, its mask and the next hop as IPv4 addresses.', 'error'); return; }
      dnsWrite(s, btn, 'Add static route', () => snmpSetResult(s, staticRouteVarbinds(to, net, at, m, reject ? 1 : 3)));
    });
  }

  function openDnsDomainForm(s) {
    const tabs = [{ label: 'Add domain', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const { sec, body } = formSection('Domain / search suffix');
      const nameIn = el('input'); nameIn.type = 'text'; nameIn.placeholder = 'example.com';
      body.appendChild(field('Domain name', nameIn));
      form.appendChild(sec);
      const msg = el('div', 'port-detail-msg');
      const { actions, apply } = applyActions('Add domain');
      apply.addEventListener('click', (e) => {
        const name = nameIn.value.trim();
        if (!name) { clear(msg); msg.appendChild(errLine('Enter a domain name.')); return; }
        runButtonAction(e.currentTarget, {
          failLabel: 'Add domain',
          // .253 answers the SET with no error yet may not add the domain
          // (16 Dec 2026, a domain learned by DHCP already listed), so the
          // row must read back before the page says it was added.
          run: async () => {
            const res = await snmpSetResult(s, dnsDomainVarbinds(name));
            if (!res || !res.ok || (res.body && res.body.error)) return res;
            const got = await snmpGet(s, DNS_ROUTE.domRowStatus + '.' + dnsNameIndex(name)).catch(() => []);
            const v = got[0];
            if (!v || v.error || v.value == null) {
              return { ok: false, body: { error: 'the switch said yes but did not add ' + name + ' to the list' } };
            }
            return res;
          },
          ok: (res) => res && res.ok && !(res.body && res.body.error),
          onApplied: () => markConfigDirty(s),
          settle: () => routingRefresh(s).then(() => close())
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
    } }];
    openTabbedPopout(s, 'Add domain', tabs, []);
  }

  // Both forms: the write, then the tables read again.
  function dnsWrite(s, btn, label, run) {
    return runButtonAction(btn, { failLabel: label, run, ok: (res) => res && res.ok && !(res.body && res.body.error) && !res.error,
      onApplied: () => markConfigDirty(s), settle: () => routingRefresh(s) });
  }
  const V4_TEXT = /^\d+\.\d+\.\d+\.\d+$/;

  function openNameserverForm(s) {
    const addr = textInput('', '192.0.2.53 or 2001:db8::53'); addr.size = 28;
    const pref = selectInput([1, 2, 3, 4, 5, 6, 7, 8].map((n) => ({ label: String(n), value: String(n) })), '1');
    fieldsDialog(s, 'Add DNS server', [['DNS server IP address', addr], ['Preference', pref, 'The switch asks the lowest first.']], (btn) => {
      const a = addr.value.trim(), n = Number(pref.value) - 1;
      const v4 = V4_TEXT.test(a) && nameserverVarbinds(a, n);
      if (!v4 && !ipv6ToHex(a)) { toast('Enter the DNS server\u2019s IPv4 or IPv6 address.', 'error'); return; }
      dnsWrite(s, btn, 'Add DNS server', () => (v4 ? snmpSetResult(s, v4) : sidePost('/api/ipv6/dns/add', { target: s.target, address: a, preference: n })));
    });
  }

  function openDnsHostForm(s) {
    const name = textInput('', 'printer.example.com'); name.size = 28; name.maxLength = 158;
    const version = choicePick([{ label: 'Version 6', value: '6' }, { label: 'Version 4', value: '4' }], '4', 'IP version');
    const addrs = textInput('', '192.0.2.5'); addrs.size = 34;
    fieldsDialog(s, 'Add host mapping', [['IP version', version.node], ['Host name', name], ['IP addresses', addrs, 'Up to 8, separated by commas.']], (btn) => {
      const n = name.value.trim(), v6 = version.value() === '6';
      const list = addrs.value.split(/[\s,]+/).filter(Boolean);
      if (!/^[A-Za-z0-9_]([A-Za-z0-9._-]*[A-Za-z0-9])?$/.test(n)) { toast('Enter a host name such as printer.example.com.', 'error'); return; }
      if (!list.length || list.length > 8 || !list.every((a) => (v6 ? ipv6ToHex(a) : V4_TEXT.test(a)))) {
        toast('Enter one to eight ' + (v6 ? 'IPv6' : 'IPv4') + ' addresses.', 'error'); return;
      }
      dnsWrite(s, btn, 'Add host mapping', () => snmpSetResult(s, v6 ? dnsHostVarbinds6(n, list) : dnsHostVarbinds(n, list)));
    });
  }
