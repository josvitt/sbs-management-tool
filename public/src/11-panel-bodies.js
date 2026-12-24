  // =================================================================
  // 11-panel-bodies.js: The built-in panel bodies (paintBuiltin) and system identity editing.
  // =================================================================

  function paintPanelBody(s, p) {
    if (p.collapsed) return;
    const body = p._body;
    if (!body) return;
    // A box the paint puts back (the Events search) keeps the cursor.
    const held = document.activeElement;
    const at = held && held !== body && body.contains(held) ? [held.selectionStart, held.selectionEnd] : null;
    clear(body);
    if (p.kind === 'oid') { paintOidPanel(s, p, body); return; }
    try {
      paintBuiltin(s, p.key, body, p);
      if (p._box) placeTableTools(p._box);
      applyPageFilter(s, p);
      if (at && body.contains(held)) {
        held.focus({ preventScroll: true });
        if (typeof at[0] === 'number') held.setSelectionRange(at[0], at[1]);
      }
    } catch (e) {
      body.appendChild(el('div', 'panel-err', plainError('Could not render this panel: ' + e.message)));
      appLog('error', 'Panel render failed', { panel: p.title, message: e.message });
    }
  }

  // ---------- built-in panel bodies ----------
  // A panel made of two modules' paints (PANEL_PARTS): each part gets its
  // own container under a part title, built on a full paint and kept on the
  // panel, so each paint follows §B2 inside its part exactly as it did as a
  // panel of its own. A reconcile pass that finds no parts is structural.
  function paintParts(s, body, p, parts) {
    if (!s._ktReconcile || !p._parts || !body.contains(p._parts[0])) {
      if (s._ktReconcile) { s._ktStructural = true; return; }
      p._parts = parts.map(([title]) => {
        body.appendChild(el('div', 'part-title', title));
        return body.appendChild(el('div', 'panel-part'));
      });
    }
    parts.forEach(([, paint], i) => paint(s, p._parts[i], p));
  }

  /** An LLDP neighbor's Time to Live in seconds, as text. */
  const lldpTtl = (r) => (r.rlLldpRemTtl ? String(r.rlLldpRemTtl.value) : '');

  /** A collected cell's text: `display` when the server sent one, else `value`
   *  (the server leaves `display` out when it would repeat the value). */
  function cellValue(c, fallback) {
    if (c === null || c === undefined) return fallback === undefined ? '' : fallback;
    if (typeof c !== 'object') return c;
    return c.display !== undefined ? c.display : c.value;
  }

  /**
   * What an LLDP-MED device (a phone, an access point) says it is: maker and
   * model, serial and software, from the inventory columns health.js copies
   * onto its LLDP row. '' when it sent none.
   */
  function lldpMedWords(r) {
    const t = (k) => String(cellValue(r[k]) || '').trim();
    const what = [t('lldpXMedRemMfgName').replace(/,? (Inc|Ltd|LLC|Corp)\.?$/i, ''), t('lldpXMedRemModelName')].filter(Boolean).join(' ');
    const parts = [what,
      t('lldpXMedRemSerialNum') ? 'serial ' + t('lldpXMedRemSerialNum') : '',
      t('lldpXMedRemSoftwareRev') ? 'software ' + t('lldpXMedRemSoftwareRev') : ''];
    return parts.filter(Boolean).join(', ');
  }

  /**
   * The switch's ports, read once from a collection: the port list (VLAN
   * interfaces and port channels left out) and, per port, its PoE row,
   * VLANs, switchport mode, L2/L3, 802.1X state and whether it faces another
   * switch. The Interfaces table and the Front panel both draw from this, so
   * a port means the same thing in each; portDetail turns one port into what
   * the port popout opens with.
   */
  function derivePorts(s, h) {
    const dv = cellValue;
    // Join on the port name: PoE rows carry the same identity the
    // interface list does.
    const poeByPort = new Map();
    for (const r of h.poePorts) {
      const name = dv(r.port);
      if (name) poeByPort.set(String(name), r);
    }
    const hasPoe = h.poePorts.length > 0;

    /**
     * VLAN membership, turned round. The switch reports it per VLAN as
     * a bitmap of ports; what you want when looking at a port is the
     * other direction -- which VLAN it is in, and what it trunks. So
     * the bitmaps are inverted into a per-port index once, here.
     */
    const portVlans = new Map();
    const addVlan = (raw, vlan, kind) => {
      for (const n of String(raw || '').split(',')) {
        const port = n.trim();
        if (!port) continue;
        if (!portVlans.has(port)) portVlans.set(port, { untagged: [], tagged: [] });
        portVlans.get(port)[kind].push(vlan);
      }
    };
    for (const v of h.vlans) {
      const id = String(v.index);
      addVlan(v.untagged && v.untagged.value, id, 'untagged');
      addVlan(v.tagged && v.tagged.value, id, 'tagged');
    }
    const hasVlans = h.vlans.length > 0;

    /**
     * The switch lists its VLAN interfaces in the same table as its
     * ports, named after the VLAN id -- so a VLAN appears twice on
     * screen, once as a "port" called 10 and once as VLAN 10. They are
     * the same thing seen twice, so the interface is folded into the
     * VLAN row it belongs to and dropped from the port list.
     */
    const vlanIds = new Set(h.vlans.map((v) => String(v.index)));
    const sviByVlan = new Map();
    // Port channels are shown in their own section below, not in the ports
    // list - keep them out here to avoid duplicating them.
    const IS_CHANNEL = /^(po|ch|port-?channel|lag|trunk)\s*\d+/i;
    const ports = [];
    for (const r of h.interfaces) {
      const name = String(dv(r.rlifPresentName) || '').trim();
      if (/^\d+$/.test(name) && vlanIds.has(name)) sviByVlan.set(name, r);
      else if (IS_CHANNEL.test(name)) continue;   // shown in Port channels section
      else ports.push(r);
    }

    /**
     * Which ports look like uplinks. Shutting one of these is how you
     * lose contact with the switch you are administering, so they are
     * called out in the confirmation rather than treated like any
     * other port: a switch or router that announced itself over CDP or
     * LLDP, or the port the spanning tree is using to reach the root.
     *
     * Only a neighbour whose capabilities say switch or router counts
     * (health.js lldpKind / cdpKind: `kind`). Phones and access points
     * bridge too and announce themselves the same way, and every one of
     * them used to count, so a port with a phone read as facing another
     * switch. One that does not say what it is does not count. A port with
     * several such neighbours (behind a switch that does not speak LLDP)
     * names the first and how many more.
     */
    const uplinks = new Map();
    const found = new Map();   // port name -> neighbour names, CDP first
    const isSwitch = (r) => /^(switch|router)$/.test(String(dv(r.kind) || ''));
    const note = (port, name) => {
      if (!port) return;
      const list = found.get(String(port)) || [];
      if (!list.includes(name)) list.push(name);
      found.set(String(port), list);
    };
    for (const r of h.cdp) if (isSwitch(r)) note(dv(r.localPort, r.index), dv(r.cdpCacheDeviceId) || 'a CDP neighbour');
    for (const r of h.lldp) if (isSwitch(r)) note(dv(r.localPort, r.index), dv(r.lldpRemSysName) || 'an LLDP neighbour');
    for (const [port, names] of found) {
      uplinks.set(port, names[0] + (names.length > 1 ? ' and ' + (names.length - 1) + ' more' : ''));
    }
    const rootPort = h.scalars.dot1dStpRootPort && h.scalars.dot1dStpRootPort.display;
    if (rootPort && !/none/i.test(String(rootPort))) {
      // Both reasons matter, and a port can have both: knowing it
      // faces core-sw *and* carries the path to the root is more
      // useful than either alone.
      const had = uplinks.get(String(rootPort));
      uplinks.set(String(rootPort),
        had ? had + ', and carries the spanning-tree path to the root'
          : 'the spanning-tree root port');
    }

    // Switchport mode per port, from vlanPortModeState (indexed by ifIndex).
    // Confirmed against this switch's CLI: 11 = access, 12 = trunk. Only
    // those two are labelled; any other code is shown raw ("mode N") rather
    // than guessed, so the column never asserts a mode it can't verify.
    const PORT_MODE = { 11: 'access', 12: 'trunk' };
    const modeByIf = new Map();
    for (const r of (h.portModes || [])) {
      const code = r.vlanPortModeState && (r.vlanPortModeState.value !== undefined
        ? r.vlanPortModeState.value : r.vlanPortModeState.display);
      const n = parseInt(code, 10);
      if (!Number.isNaN(n)) modeByIf.set(String(r.index), PORT_MODE[n] || ('mode ' + n));
    }
    const hasModes = modeByIf.size > 0;

    // Per-port CONFIGURED access VLAN and trunk native VLAN. These reflect
    // the switchport's configured membership even when the port is down,
    // unlike the static egress-port table (which only shows applied
    // membership once the port comes up) - so a VLAN set on a down port is
    // read correctly from here.
    const accessVlanByIf = new Map();
    for (const r of (h.portAccessVlan || [])) {
      const n = parseInt(r.vlanAccessPortModeVlanId && (r.vlanAccessPortModeVlanId.value !== undefined ? r.vlanAccessPortModeVlanId.value : r.vlanAccessPortModeVlanId.display), 10);
      if (Number.isFinite(n) && n > 0) accessVlanByIf.set(String(r.index), n);
    }
    const nativeVlanByIf = new Map();
    for (const r of (h.portNativeVlan || [])) {
      const n = parseInt(r.vlanTrunkPortModeNativeVlanId && (r.vlanTrunkPortModeNativeVlanId.value !== undefined ? r.vlanTrunkPortModeNativeVlanId.value : r.vlanTrunkPortModeNativeVlanId.display), 10);
      if (Number.isFinite(n) && n > 0) nativeVlanByIf.set(String(r.index), n);
    }

    // L2 vs L3 per port, from vlanSwitchPortModeCategory (1 = l2 switchport,
    // 2 = l3 routed). Shown as a compact L2/L3 label; unknown codes raw.
    const L2L3 = { 1: 'L2', 2: 'L3' };
    const l2l3ByIf = new Map();
    for (const r of (h.portL2L3 || [])) {
      const code = r.vlanSwitchPortModeCategory && (r.vlanSwitchPortModeCategory.value !== undefined
        ? r.vlanSwitchPortModeCategory.value : r.vlanSwitchPortModeCategory.display);
      const n = parseInt(code, 10);
      if (!Number.isNaN(n)) l2l3ByIf.set(String(r.index), L2L3[n] || ('cat ' + n));
    }
    const hasL2L3 = l2l3ByIf.size > 0;
    // A routed port's own IPv4 address(es), shown read-only in place of
    // its (empty) VLAN cells; they are set in the IPv4 Addressing panel.
    const ipByIf = new Map();
    for (const a of ipv4Addresses(s)) {
      if (!a.real) continue;
      const ifx = String(a.ifIndex);
      const text = a.ip + (a.pref != null ? '/' + a.pref : '');
      ipByIf.set(ifx, ipByIf.has(ifx) ? ipByIf.get(ifx) + ', ' + text : text);
    }

    // 802.1X per-port config: port-control (force-unauth/auto/force-auth),
    // authorized status, and host-mode (single/multiple/multiple-auth).
    const dvv = (cell) => cell && (cell.value !== undefined ? cell.value : cell.display);
    const PORT_CONTROL = { 1: 'force-unauth', 2: 'auto', 3: 'force-auth' };
    const PORT_STATUS = { 1: 'authorized', 2: 'unauthorized' };
    const HOST_MODE = { 1: 'single', 2: 'multiple', 3: 'multiple-auth' };
    const dot1xByIf = new Map();
    for (const r of (h.dot1xPortCfg || [])) {
      const ctl = parseInt(dvv(r.dot1xAuthAuthControlledPortControl), 10);
      const st = parseInt(dvv(r.dot1xAuthAuthControlledPortStatus), 10);
      dot1xByIf.set(String(r.index), {
        control: PORT_CONTROL[ctl] || (Number.isFinite(ctl) ? 'ctl ' + ctl : ''),
        controlCode: Number.isFinite(ctl) ? ctl : null,
        status: PORT_STATUS[st] || ''
      });
    }
    const hostModeByIf = new Map();
    for (const r of (h.dot1xHostMode || [])) {
      const hm = parseInt(dvv(r.swIfHostMode), 10);
      if (Number.isFinite(hm)) hostModeByIf.set(String(r.index), { mode: HOST_MODE[hm] || ('mode ' + hm), modeCode: hm });
    }
    // Per-port authentication method (for MAB): the enum encodes which
    // methods are enabled on the port (802.1X / MAC / Web combinations).
    const methodByIf = new Map();
    for (const r of (h.dot1xPortMethod || [])) {
      const m = parseInt(dvv(r.rldot1xAuthenticationPortMethod), 10);
      if (Number.isFinite(m)) methodByIf.set(String(r.index), m);
    }
    const hasDot1x = dot1xByIf.size > 0 || hostModeByIf.size > 0;

    // The set of VLANs that exist on the switch is the same for every port,
    // so compute it once rather than re-map/filter/sort it per row.
    const allVlans = (h.vlans || []).map((v) => Number(v.index))
      .filter((n) => Number.isFinite(n)).sort((a, b) => a - b);
    return { poeByPort, hasPoe, portVlans, hasVlans, sviByVlan, ports, uplinks, modeByIf, hasModes, accessVlanByIf, nativeVlanByIf, l2l3ByIf, hasL2L3, ipByIf, dot1xByIf, hostModeByIf, methodByIf, hasDot1x, allVlans };
  }

  /** One port's popout detail (see derivePorts). `poe` is its PoE row, if any. */
  function portDetail(D, r, poe) {
    const dv = cellValue;
    const { portVlans, dot1xByIf, hostModeByIf, methodByIf, modeByIf, accessVlanByIf, nativeVlanByIf, l2l3ByIf, allVlans, uplinks } = D;
    const name = dv(r.rlifPresentName);
    // detail carries everything the popout shows that we already have from
    // the walk, plus the ifIndex it needs to fetch live counters on click.
    const vlNow = portVlans.get(String(r.index)) || { untagged: [], tagged: [] };
    // 802.1X per-port state (used by both the detail object and the cell).
    const d1x = dot1xByIf.get(String(r.index));
    const hm = hostModeByIf.get(String(r.index));
    return {
      name: String(name || r.index), ifIndex: r.index,
      fields: {
        // The switch's own descr is only the port's long name. The description
        // an admin typed (ifAlias) is the editable field under these.
        'Full name': dv(r.rlifPresentDescr),
        'MAC address': dv(r.rlifPresentPhysAddress), MTU: dv(r.rlifPresentMtu),
        // The speed as Every port writes it, and only with a link: a port
        // with no link reports the speed it would run at, which read as a fact.
        Speed: /^up/i.test(String(dv(r.rlifPresentOperStatus) || '')) ? speedWords(r.rlifPresentHighSpeed) : undefined, Type: dv(r.rlifPresentType),
        'Last change': dv(r.rlifPresentLastChange)
      },
      poe: poe ? {
        Status: dv(poe.pethPsePortDetectionStatus),
        Class: dv(poe.pethPsePortPowerClassifications),
        'Denied count': dv(poe.pethPsePortPowerDeniedCounter)
      } : null,
      // 802.1X per-port config, for display and the editor. control/host
      // carry the current enum codes; present indicates the switch reports
      // dot1x for this port (so the editor only shows for real dot1x ports).
      dot1x: (d1x || hm) ? {
        control: d1x ? d1x.control : '', controlCode: d1x ? d1x.controlCode : null,
        status: d1x ? d1x.status : '',
        hostMode: hm ? hm.mode : '', hostModeCode: hm ? hm.modeCode : null,
        methodCode: methodByIf.has(String(r.index)) ? methodByIf.get(String(r.index)) : null,
        present: !!d1x
      } : null,
      // Physical interface settings (speed/duplex/auto-neg/flow/MDIX) and
      // the port alias are fetched live when the popout opens (not polled
      // in bulk), so only a marker is carried here.
      settings: 'ondemand',
      // Current switchport state and the data the editor needs. mode is
      // 'access'/'trunk' (or '' if the switch didn't report it); l2l3 flags
      // routed ports, which can't take a switchport mode. allVlans is the
      // set of VLANs that exist on the switch (the only ones offered).
      sw: (() => {
        const mode = modeByIf.get(String(r.index)) || '';
        // Prefer the per-port configured VLAN (correct even when the port
        // is down); fall back to the static egress membership.
        let untagged = vlNow.untagged.slice(), tagged = vlNow.tagged.slice();
        const accCfg = accessVlanByIf.get(String(r.index));
        const natCfg = nativeVlanByIf.get(String(r.index));
        if (mode === 'access' && accCfg != null) { untagged = [String(accCfg)]; tagged = []; }
        else if (mode === 'trunk' && natCfg != null) {
          untagged = [String(natCfg)];
          if (tagged.indexOf(String(natCfg)) === -1) tagged = [String(natCfg)].concat(tagged);
        }
        return {
        mode,
        l2l3: l2l3ByIf.get(String(r.index)) || '',
        untagged, tagged,
        allVlans,
        // Spanning-tree uplink / root-path flag, used to warn before a
        // change that could cut the path the app reaches the switch by.
        uplink: uplinks.get(String(name)) || uplinks.get(String(r.index)) || null
      };
      })()
    };
  }

  /** The Ports panel's "Show" choice, in its header: the ports that need a look, or all. */
  function portsFilterControl(s, body) {
    const head = body.parentNode && body.parentNode.querySelector('.panel-head');
    // The title says which ports are listed (design v3).
    const title = head && head.querySelector('.panel-title');
    if (title) title.textContent = s.portsShowAll ? 'All ports' : 'Ports that need a look, and active ports';
    if (!head || head.querySelector('.ports-filter')) return;
    const wrap = el('label', 'head-extra ports-filter');
    wrap.appendChild(el('span', null, 'Show'));
    const sel = selectInput([{ label: 'Problems and active ports', value: 'active' }, { label: 'All ports', value: 'all' }],
      s.portsShowAll ? 'all' : 'active');
    sel.addEventListener('click', (e) => e.stopPropagation());
    sel.addEventListener('change', () => { s.portsShowAll = sel.value === 'all'; repaintPanel(s, 'interfaces'); });
    wrap.appendChild(sel);
    wrap.addEventListener('click', (e) => e.stopPropagation());
    head.insertBefore(wrap, head.querySelector('.panel-act'));
  }

  function paintBuiltin(s, key, body, p) {
    // SNMP configuration does not depend on a health collection, so it is
    // handled before the "no data yet" gate the health panels sit behind.
    if (paintPagePart(s, key, body, p)) return;
    if (key === 'snmpcfg') { paintSnmpPanel(s, body, p); return; }
    if (key === 'acl') { paintAclPanel(s, body, p); return; }
    if (key === 'ace') { paintAcePanel(s, body, p); return; }
    if (key === 'aclbind') { paintAclBindPanel(s, body, p); return; }
    if (key === 'aclif') { paintAclIfPanel(s, body, p); return; }
    if (key === 'arp') { paintArpPanel(s, body, p); return; }
    if (key === 'routing') { paintParts(s, body, p, [['IPv4', paintRoutingPanel], ['IPv6', paintIpv6Panel]]); return; }
    if (key === 'vlans') { paintVlanPanel(s, body, p); return; }
    if (key === 'voice') { paintVoicePanel(s, body, p); return; }
    if (key === 'capture') { paintCapturePanel(s, body, p); return; }
    if (key === 'maint') { paintMaintPanel(s, body, p); return; }
    if (key === 'flash') { paintFlashPanel(s, body, p); return; }
    if (key === 'reboot') { paintRebootPanel(s, body, p); return; }
    if (key === 'dot1xhosts') { paintDot1xHostsPanel(s, body, p); return; }
    if (key === 'system') { paintSystemPanel(s, body, p); return; }
    if (key === 'portfeatures') { paintPortFeaturesPanel(s, body, p); return; }
    if (key === 'stpsettings') { paintStpSettingsPanel(s, body, p); return; }
    if (key === 'security') { paintSecurityPanel(s, body, p); return; }
    if (key === 'everyport' || key === 'lagset') { paintEveryPortPanel(s, body, p); return; }
    if (key === 'mirror') { paintMirrorPanel(s, body, p); return; }
    if (key === 'portchannels') {
      if (!s._ktReconcile) clear(body);
      if (!s.health) return;
      buildPortChannels(s, body, s.health, p);
      return;
    }
    if (key === 'multicast') { paintMulticastPanel(s, body, p); return; }
    if (key === 'qos') { paintQosPanel(s, body, p); return; }
    if (key === 'dhcp') { paintDhcpPanel(s, body, p); return; }
    if (key === 'dos') { paintDosPanel(s, body, p); return; }
    if (DOS_FILTERS[key]) { paintDosFilterPanel(s, body, p, key); return; }
    if (key === 'gvrp') { paintGvrpPanel(s, body, p); return; }
    if (VLAN_GROUP_PAGES[key]) { paintVlanGroupPanel(s, body, p, key); return; }
    if (MCAST_GROUP_PAGES.includes(key)) { paintMcastGroupsPanel(s, body, p, key); return; }
    if (VLAN_MORE_PAGES.includes(key)) { paintVlanMorePanel(s, body, p, key); return; }
    if (V6CFG_PAGES.includes(key)) { paintIpv6ConfigPanel(s, body, p, key); return; }
    if (ADVSEC_PAGES[key]) { ADVSEC_PAGES[key](s, body, p); return; }
    if (key === 'fhs') { paintFhsPanel(s, body, p); return; }
    if (key === 'fhspol') { paintFhsPoliciesPanel(s, body, p); return; }
    if (key === 'fhsattvlan' || key === 'fhsattport') { paintFhsAttachPanel(s, body, p, key); return; }
    if (key === 'fhsbind') { paintFhsBindingsPanel(s, body, p); return; }
    if (key === 'fhsstatus') { paintFhsStatusPanel(s, body, p); return; }
    if (key === 'fhsstats') { paintFhsStatsPanel(s, body, p); return; }
    if (key === 'rmon') { paintRmonPanel(s, body, p); return; }
    if (key === 'sflow') { paintSflowPanel(s, body, p); return; }
    if (key === 'swlog') { paintSwitchLogPanel(s, body, p); return; }
    if (key === 'logset') { paintLogSettingsPanel(s, body, p); return; }
    if (key === 'logservers') { paintLogServersPanel(s, body, p); return; }
    if (key === 'restarts') { paintRestartsPanel(s, body, p); return; }
    if (key === 'signins') { paintSigninsPanel(s, body, p); return; }
    if (key === 'conns') { paintConnectionsPanel(s, body, p); return; }
    if (key === 'nbchecks') { paintNeighbourChecksPanel(s, body, p); return; }
    if (key === 'stackmgmt') { paintStackPanel(s, body, p); return; }
    if (key === 'locate') { paintLocatePanel(s, body); return; }
    if (key === 'acldenies') { paintAclDeniesPanel(s, body, p); return; }
    if (key === 'access') { paintAccessPanel(s, body, p); return; }
    if (key === 'qdrops') { paintQueueDropsPanel(s, body, p); return; }
    if (key === 'stormdrops') { paintStormDropsPanel(s, body, p); return; }
    if (key === 'tcam') { paintTcamPanel(s, body, p); return; }
    if (key === 'poedetail') { paintPoeDetailPanel(s, body, p); return; }
    if (key === 'poemain') { paintPoeMainPanel(s, body, p); return; }
    if (key === 'medpolicy') { paintMedPolicyPanel(s, body, p); return; }
    if (key === 'portutil') { paintPortUtilPanel(s, body, p); return; }
    if (key === 'ifstats') { paintIfStatsPanel(s, body, p); return; }
    if (key === 'etherlike') { paintEtherlikePanel(s, body, p); return; }
    if (key === 'gvrpstats') { paintGvrpStatsPanel(s, body, p); return; }
    if (key === 'eapstats') { paintEapStatsPanel(s, body, p); return; }
    if (key === 'rmonstats') { paintRmonStatsPanel(s, body, p); return; }
    if (key === 'sflowstats') { paintSflowStatsPanel(s, body, p); return; }
    if (key === 'poestats') { paintPoeStatsPanel(s, body, p); return; }
    if (key === 'optical') { paintOpticalPanel(s, body, p); return; }
    if (key === 'bufstats') { paintBufStatsPanel(s, body, p); return; }
    if (key === 'singlepol') { paintPolicerStatsPanel(s, body, p, 'single'); return; }
    if (key === 'aggpol') { paintPolicerStatsPanel(s, body, p, 'aggregate'); return; }
    if (key === 'sysset') { paintSysSettingsPanel(s, body, p); return; }
    if (key === 'consoleset') { paintConsolePanel(s, body, p); return; }
    if (key === 'hwres') { paintHardwareResourcesPanel(s, body, p); return; }
    if (key === 'healthpower') { paintHealthPowerPanel(s, body, p); return; }
    if (key === 'macaging') { paintAgingPanel(s, body, p); return; }
    if (key === 'macreserved') { paintReservedPanel(s, body, p); return; }
    if (key === 'lldpmedport') { paintLldpMedPortPanel(s, body, p); return; }
    if (key === 'lldpstatus') { paintLldpStatusPanel(s, body, p); return; }
    if (key === 'lldpstatistics') { paintLldpStatisticsPanel(s, body, p); return; }
    if (key === 'lldplocal') { paintLldpLocalPanel(s, body, p); return; }
    if (key === 'lldpovl') { paintLldpOverloadingPanel(s, body, p); return; }
    if (key === 'udldnbr') { paintUdldNeighboursPanel(s, body, p); return; }
    if (key === 'rspan') { paintRspanPanel(s, body, p); return; }
    if (key === 'cdpif') { paintCdpIfPanel(s, body, p); return; }
    if (key === 'opt82') { paintOpt82Panel(s, body, p); return; }
    if (key === 'udprelay') { paintUdpRelayPanel(s, body, p); return; }
    if (key === 'dhcpsprops') { paintDhcpSrvPropsPanel(s, body, p); return; }
    if (key === 'dhcpspools') { paintDhcpPoolsPanel(s, body, p); return; }
    if (key === 'dhcpsexcl') { paintDhcpExcludedPanel(s, body, p); return; }
    if (key === 'dhcpshosts') { paintDhcpHostsPanel(s, body, p); return; }
    if (key === 'dhcpsopts') { paintDhcpOptionsPanel(s, body, p); return; }
    if (key === 'dhcpsbind') { paintDhcpBindingPanel(s, body, p); return; }
    if (key === 'cdplocal') { paintCdpLocalPanel(s, body, p); return; }
    if (key === 'cdpstats') { paintCdpStatsPanel(s, body, p); return; }
    if (key === 'sptprops') { paintSmartportPropsPanel(s, body, p); return; }
    if (key === 'spttypes') { paintSmartportTypesPanel(s, body, p); return; }
    if (key === 'sptif') { paintSmartportIfPanel(s, body, p); return; }
    if (key === 'autovoice') { paintAutoVoicePanel(s, body, p); return; }
    if (key === 'asvgen') { paintAsvGeneralPanel(s, body, p); return; }
    if (key === 'asvif') { paintAsvInterfacePanel(s, body, p); return; }
    if (key === 'qosbw') { paintBandwidthPanel(s, body, p); return; }
    if (key === 'qosqshape') { paintQueueShapePanel(s, body, p); return; }
    if (key === 'snmpfilter') { paintSnmpFilterPanel(s, body, p); return; }
    if (key === 'snmpengine') { paintSnmpEnginePanel(s, body, p); return; }
    if (key === 'mstpprops') { paintMstpPropsPanel(s, body, p); return; }
    if (key === 'mstpinst') { paintMstpInstPanel(s, body, p); return; }
    if (key === 'mstpif') { paintMstpIfPanel(s, body, p); return; }
    if (key === 'mstpvlan') { paintMstpVlanPanel(s, body, p); return; }
    if (key === 'pvstif') { paintPvstIfPanel(s, body, p); return; }
    if (key === 'pvstincon') { paintPvstInconPanel(s, body, p); return; }
    if (key === 'mcprops') { paintMcPropsPanel(s, body, p); return; }
    if (key === 'mcrouter') { paintMcRouterPanel(s, body, p); return; }
    if (key === 'mcfwdall') { paintMcFwdAllPanel(s, body, p); return; }
    if (key === 'mcunreg') { paintMcUnregPanel(s, body, p); return; }
    if (key === 'igmpif' || key === 'mldif') { paintMcInterfacePanel(s, body, p, key === 'igmpif' ? 'igmp' : 'mld'); return; }
    if (key === 'igmpproxy' || key === 'mldproxy') { paintMcProxyPanel(s, body, p, key === 'igmpproxy' ? 'igmp' : 'mld'); return; }
    if (key === 'timerange') { paintTimeRangePanel(s, body, p); return; }
    if (key === 'recurring') { paintRecurringPanel(s, body, p); return; }
    if (key === 'ripprops') { paintRipPropsPanel(s, body, p); return; }
    if (key === 'ripset') { paintRipSetPanel(s, body, p); return; }
    if (key === 'ripstats') { paintRipStatsPanel(s, body, p); return; }
    if (key === 'rippeers') { paintRipPeersPanel(s, body, p); return; }
    if (key === 'stdacl') { paintStdAclPanel(s, body, p); return; }
    if (key === 'stdaclsrc') { paintStdAclSrcPanel(s, body, p); return; }
    if (key === 'arpproxy') { paintArpProxyPanel(s, body, p); return; }
    if (key === 'arpset') { paintArpSettingsPanel(s, body, p); return; }
    if (key === 'routemaps') { paintRouteMapsPanel(s, body, p); return; }
    if (key === 'rmbind') { paintRmBindPanel(s, body, p); return; }
    if (key === 'pbroutes') { paintPbRoutesPanel(s, body, p); return; }
    if (key === 'ipdtmap') { paintIpdtMapPanel(s, body, p); return; }
    if (key === 'ipdtset') { paintIpdtSetPanel(s, body, p); return; }
    if (key === 'bluetooth') { paintBluetoothPanel(s, body, p); return; }
    if (key === 'cbd') { paintCbdPanel(s, body, p); return; }
    if (key === 'bonjour') { paintBonjourPanel(s, body, p); return; }
    const h = s.health;
    if (!h) { body.appendChild(el('div', 'card-sub', 'No SNMP data yet.')); return; }
    const sc = (k) => (h.scalars[k] ? h.scalars[k].display : null);
    const scv = (k) => (h.scalars[k] ? h.scalars[k].value : null);

    // A forwarding database can be thousands of rows, and putting all of
    // them in the DOM on every refresh costs more than it informs. Render a
    // first slice and let the user ask for the rest; rows go in through a
    // fragment so the browser lays out once instead of per row.
    const ROW_CAP = 250;
    // `display` is omitted by the server when it would just repeat the
    // value, so every read of a cell has to fall back.
    const dv = cellValue;
    // `index` is a plain string on the row, not a {value,display} cell.
    // Treating it like one yielded undefined, and the table then rendered
    // the wrapper object itself -- the "[object Object]" in every index
    // column.
    const cellText = (raw) => {
      if (raw === null || raw === undefined) return '';
      if (typeof raw === 'object') return raw.display !== undefined ? raw.display : raw.value;
      return raw;
    };
    // c.words: a camelCase SNMP value in words ("notPresent" -> "Not present").
    const cellsOf = (rows, cols) => rows.map((r) => cols.map((c) => {
      let v = cellText(c.key === 'index' ? r.index : r[c.key]);
      if (c.words || c.state) v = camelWords(enumWord(String(v == null ? '' : v)));
      return c.state ? { pill: true, v } : { v };
    }));

    switch (key) {
      case 'frontpanel': paintFrontPanel(s, body); return;
      // One panel for the physical box: supplies, fans, sensors, the SFP
      // modules, the stack and the identifiable hardware. They are all answers to "what is in
      // this switch and is it healthy", and as five panels they were five
      // mostly-empty boxes.
      case 'hardware': {
        const section = (title, note) => {
          if (s._ktReconcile) return;
          const st = el('div', 'section-title', title);
          if (note) st.appendChild(el('span', 'st-note', note));
          body.appendChild(st);
        };

        // Inventory leads: what the box *is* comes before how it is
        // doing. Only hardware with an identity worth recording -- ports,
        // fans, supplies and sensors are covered by the sections below,
        // and a row with no model, serial or revision identifies
        // nothing.
        const rows = h.inventory.filter((r) => {
          const cls = String((r.entPhysicalClass && r.entPhysicalClass.display) || '');
          if (/port|fan|powerSupply|sensor|container|slot|backplane/i.test(cls)) return false;
          if (!/chassis|module|stack/i.test(cls)) return false;
          const has = (k) => {
            const c = r[k];
            const v = c ? (c.display !== undefined ? c.display : c.value) : '';
            return v !== undefined && v !== null && String(v).trim() !== '' && String(v) !== '(empty)';
          };
          return has('entPhysicalModelName') || has('entPhysicalSerialNum') ||
            has('entPhysicalHardwareRev') || has('entPhysicalSoftwareRev');
        });
        if (rows.length) {
          // entPhysicalName is often just an index ("1" for the chassis),
          // in which case the description is the thing worth showing.
          const label = (r) => {
            const name = dv(r.entPhysicalName);
            const descr = dv(r.entPhysicalDescr);
            if (!name || /^\d+$/.test(String(name).trim())) return descr || name;
            return name;
          };
          section('Inventory');
          mountInto(body, s, p, 'inventory', ['Name', 'Class', 'Model', 'Serial', 'HW', 'SW'],
            keyedRowsFrom(rows.map((r) => [
              { v: label(r) }, { v: dv(r.entPhysicalClass) }, { v: dv(r.entPhysicalModelName) },
              { v: dv(r.entPhysicalSerialNum) }, { v: dv(r.entPhysicalHardwareRev) },
              { v: dv(r.entPhysicalSoftwareRev) }]), rows, (r) => r.index));
        }

        // Both firmware images and their checksums (26-reboot.js).
        paintSoftwareSection(s, body, p, section);

        if (h.psus.length) {
          section('Power supplies');
          mountInto(body, s, p, 'psus', ['Supply', 'State', 'Source'],
            keyedRowsFrom(cellsOf(h.psus, [
              { key: 'rlEnvMonSupplyStatusDescr' }, { key: 'rlEnvMonSupplyState', state: true },
              { key: 'rlEnvMonSupplySource', words: true }]), h.psus, (r) => r.index));
        }
        if (h.fans.length) {
          section('Fans');
          mountInto(body, s, p, 'fans', ['Fan', 'State'],
            keyedRowsFrom(cellsOf(h.fans, [
              { key: 'rlEnvMonFanStatusDescr' }, { key: 'rlEnvMonFanState', state: true }]), h.fans, (r) => r.index));
        }
        if (h.sensors.length) {
          section('Sensors');
          // The sensor's index is an entPhysicalIndex, not a name: number
          // them in order, and put the unit on the reading.
          const UNIT = { celsius: ' \u00b0C', watts: ' W', rpm: ' rpm', voltsDC: ' V', voltsAC: ' V', amperes: ' A' };
          mountInto(body, s, p, 'sensors', ['Sensor', 'Reading', 'Status'],
            keyedRowsFrom(h.sensors.map((r, i) => {
              const type = enumWord(String(cellText(r.entPhySensorType) || ''));
              // On a stack the server marks each sensor's unit; number them within it.
              const unit = r.unit ? dv(r.unit) : '';
              const n = unit ? h.sensors.slice(0, i + 1).filter((x) => x.unit && dv(x.unit) === unit).length : i + 1;
              const kind = type === 'celsius' ? 'temperature' : 'sensor';
              return [{ v: (unit ? 'Unit ' + unit + ' ' + kind : sentenceCase(kind)) + ' ' + n },
                { v: String(cellText(r.entPhySensorValue)) + (UNIT[type] || '') },
                { pill: true, v: camelWords(enumWord(String(cellText(r.entPhySensorOperStatus) || ''))) }];
            }), h.sensors, (r) => r.index));
        }
        // The SFP modules plugged in, with their readings (39-drops.js).
        paintSfpSection(s, body, p, section);
        // A single unit is not a stack, and saying so tells nobody
        // anything they cannot see from the model number. A stack lists its
        // units with each one's role and health (the server's stackUnits),
        // then the stacking ports and where each one goes.
        if (h.stack.length > 1) {
          const units = h.stackUnits || [];
          const topo = h.stackTopology ? ', ' + h.stackTopology : '';
          section('Stack units', h.stack.length + ' units' + topo);
          if (units.length) {
            const temp = (u) => {
              const t = Number(dv(u.tempC, NaN));
              return Number.isFinite(t) ? t + ' \u00b0C' : '';
            };
            // The role says when the unit takes another number at the next reboot.
            const role = (u) => {
              const next = u.unitAfterReboot ? String(dv(u.unitAfterReboot)) : '';
              return String(dv(u.role) || '') + (next === 'auto' ? ', auto-numbered after reboot'
                : next && next !== String(dv(u.unit)) ? ', unit ' + next + ' after reboot' : '');
            };
            const soft = (u) => dv(u.software) + (u.boot ? ' (boot ' + dv(u.boot) + ')' : '');
            const fan = (u) => {
              const rpm = Number(dv(u.fanRpm, NaN));
              return Number.isFinite(rpm) && rpm > 0 ? rpm + ' rpm' : '';
            };
            // The serials are in Inventory, one row a unit.
            mountInto(body, s, p, 'stack', ['Unit', 'Role', 'Model', 'Software', 'Ports up', 'Temperature', 'Fan', 'Up for'],
              keyedRowsFrom(units.map((u) => [
                { v: String(dv(u.unit)) }, { pill: true, v: role(u) },
                { v: dv(u.model) }, { v: soft(u) },
                { v: dv(u.portsUp) + ' of ' + dv(u.ports) }, { v: temp(u) }, { v: fan(u) },
                { v: u.uptime ? (upWords(u.uptime.value) || '') : '' }]), units, (r) => r.index));
          } else {
            mountInto(body, s, p, 'stack', ['Unit', 'Model', 'Software', 'MAC'],
              keyedRowsFrom(cellsOf(h.stack, [
                { key: 'index' }, { key: 'rlPhdStackProductID' },
                { key: 'rlPhdStackSofrwareVer' }, { key: 'rlPhdStackMacAddr' }]), h.stack, (r) => r.index));
          }
          // Only the ports set up for stacking: the ones that can stack but
          // are ordinary ports are picked on Administration > Stack Management.
          const links = (h.stackLinks || []).filter((l) => l.stacking !== false);
          if (links.length) {
            section('Stacking ports', links.filter((l) => dv(l.state) === 'active').length + ' in use');
            mountInto(body, s, p, 'stackLinks', ['Port', 'State', 'Speed', 'Goes to'],
              keyedRowsFrom(links.map((l) => [
                { v: dv(l.port) }, { pill: true, v: sentenceCase(String(dv(l.state) || '')) },
                { v: dv(l.speed) === 'auto' ? '' : dv(l.speed) },
                { v: l.neighbourPort ? 'Unit ' + dv(l.neighbourUnit) + ', ' + dv(l.neighbourPort) : '' }]), links, (r) => r.index));
          }
        }

        if (!s._ktReconcile && !body.children.length) {
          body.appendChild(el('div', 'empty-state', 'The switch reported no hardware detail.'));
        }
        return;
      }

      // Interfaces and PoE describe the same physical ports, so they are
      // one table: what the port is doing, and what it is powering. The
      // PoE columns only appear on a switch that has PoE at all.
      case 'interfaces': {
        // In reconcile mode the body is not cleared, so the fixed scaffolding
        // (notes, the PoE budget header, section titles) is already present and
        // must not be re-appended; only the keyed tables reconcile. Each
        // appendChild of fixed chrome is therefore guarded with !s._ktReconcile.
        if (h.interfacesNotPresent && !s._ktReconcile) {
          body.appendChild(el('div', 'panel-note',
            nOf(h.interfacesNotPresent, 'interface') + ' that report not present are not shown.'));
        }

        const D = derivePorts(s, h);
        const { poeByPort, uplinks, l2l3ByIf, hasL2L3 } = D;
        // The ports on the switch's face; VLAN interfaces and loopbacks are
        // under IP and routing.
        const ports = facePorts(D).ports;
        const lag = lagOfPorts(h);
        const pf = (s._ports && s._ports.data && !s._ports.data.error) ? s._ports.data : null;

        // Design v3: Port, Link, Speed, VLAN, Power, Plugged in, and the
        // port's actions. The PoE budget is on the Health card; counters open
        // on demand when a port's name is clicked.
        const headers = ['Port', 'Link', 'Speed', 'VLAN', 'Power', 'Plugged in', ''];

        // By default the table lists the ports that need a look and the ones
        // in use: up, shut down by an admin, or with a PoE fault. "All ports"
        // lists every one (the choice sits in the panel's header).
        portsFilterControl(s, body);
        const needsLook = (r) => {
          const st = frontPortState(r, poeByPort.get(String(dv(r.rlifPresentName))));
          return st.up || st.cls === 'shut' || !!st.fault;
        };
        const shownPorts = s.portsShowAll ? ports : ports.filter(needsLook);
        // A port left out by the filter is still a port: its PoE row must not
        // turn up below as a PoE-only row.
        for (const r of ports) if (shownPorts.indexOf(r) < 0) poeByPort.delete(String(dv(r.rlifPresentName)));
        // The power a port gives, in words: its draw when the port defaults
        // reader has it, else whether it is giving power at all.
        const powerCell = (poe, ifx, linkUp) => {
          if (!poe) return { v: '\u2014' };
          const det = String(dv(poe.pethPsePortDetectionStatus) || '');
          const admin = String(dv(poe.pethPsePortAdminEnable) || '');
          if (/false|disabled|^2$/i.test(admin)) return { pill: 'idle', v: 'Off' };
          if (poeFaultAt(det, linkUp)) return { pill: 'crit', v: 'Fault' };
          if (POE_ON.test(det)) {
            const row = pf && (pf.poe || []).find((x) => x.port === Number(ifx));
            return { pill: 'good', v: row && row.powerMw ? watts(row.powerMw) : 'On' };
          }
          return { v: '\u2014' };
        };
        const rowOf = (r) => {
          const name = String(dv(r.rlifPresentName) || r.index);
          const poe = poeByPort.get(name);
          if (poe) poeByPort.delete(name);
          const st = frontPortState(r, poe);
          const detail = portDetail(D, r, poe);
          const uplink = uplinks.get(name) || uplinks.get(String(r.index)) || null;
          const x = { r, name, poe, st, detail, uplink };
          const adminUp = st.cls !== 'shut';
          const poePort = poe ? dv(poe.portIndex, poe.index) : null;
          return {
            key: 'if:' + r.index,
            order: st.fault ? 0 : 1,
            cells: [
              { click: detail, v: name },
              { pill: st.up ? 'good' : (st.fault ? 'crit' : 'idle'), v: st.cls === 'shut' ? 'Shut' : (st.up ? 'Up' : 'Down') },
              { v: st.up ? speedWords(r.rlifPresentHighSpeed) : '\u2014', mono: true },
              { v: vlanWords(x) },
              poe ? powerCell(poe, r.index, st.up) : { v: '\u2014' },
              { v: pluggedWords(x, true), tag: lag.get(String(r.index)) ? 'In ' + lag.get(String(r.index)) : undefined },
              { actions: {
                name, ifIndex: r.index, poePort, adminUp, uplink, fault: !!st.fault, detail,
                l2l3: l2l3ByIf.get(String(r.index)) || '', hasL2L3Data: hasL2L3
              // The action buttons depend on admin state, PoE capability, a
              // fault and the uplink flag; sig changes exactly when they do.
              }, sig: [adminUp ? 'up' : 'down', poePort == null ? '' : poePort, uplink ? 'u' : '', st.fault ? 'f' : ''].join('|') }]
          };
        };
        // Faults first, then the ports in their order on the switch.
        const rows = shownPorts.map(rowOf).map((x, i) => Object.assign(x, { i }))
          .sort((a, b) => a.order - b.order || a.i - b.i);
        // A PoE-capable switch can have ports the interface table does not
        // list; they still belong in the table rather than nowhere.
        for (const poe of poeByPort.values()) {
          const det = String(dv(poe.pethPsePortDetectionStatus) || '');
          const detail = {
            name: String(dv(poe.port)), ifIndex: null, fields: {},
            poe: { Status: det, Class: dv(poe.pethPsePortPowerClassifications), 'Denied count': dv(poe.pethPsePortPowerDeniedCounter) }
          };
          rows.push({ key: 'poe:' + String(dv(poe.port)), cells: [{ click: detail, v: dv(poe.port) }, { v: '\u2014' }, { v: '\u2014' }, { v: '\u2014' },
            powerCell(poe, null), { v: POE_FAULT.test(det) ? 'PoE fault: the switch cut power' : '\u2014' },
            { actions: { name: String(dv(poe.port)), ifIndex: null, poePort: dv(poe.portIndex, poe.index), adminUp: true, uplink: null, l2l3: '', hasL2L3Data: hasL2L3 },
              sig: 'poe:' + dv(poe.portIndex, poe.index) }] });
        }

        // Keyed table: reconciles in place on refresh so a single row's change
        // patches only that cell - no teardown, no reflow, no scroll jump.
        mountInto(body, s, p, 'ports', headers, rows.map((x) => ({ key: x.key, cells: x.cells })), { cls: 'ports-table' });


        return;
      }

      /**
       * Who is on the switch, and who has been let onto the network
       * through it. Three sources answer that: the sessions this app is
       * holding, the switch's own view of its management sessions, and
       * 802.1x. The settings behind them are the Authentication panel.
       */
      case 'auth': {
        const section = (title, note) => {
          if (s._ktReconcile) return;
          const st = el('div', 'section-title', title);
          if (note) st.appendChild(el('span', 'st-note', note));
          body.appendChild(st);
        };

        // --- ours ---
        const mine = (s.appSessions || []).filter((x) =>
          x.target === s.host || String(x.target).indexOf(s.host) >= 0 ||
          (s.consoleTarget && String(x.target).indexOf(s.consoleTarget.path) >= 0));
        if (mine.length) {
          section('This app', mine.length + ' open');
          mountInto(body, s, p, 'appSessions', ['Kind', 'Target', 'Open for', 'State'],
            keyedRowsFrom(mine.map((x) => [
              { pill: true, v: x.kind === 'console' ? 'console' : 'ssh' },
              { v: x.target },
              { v: secs(x.seconds) },
              { v: x.capturing ? 'collecting tech-support' : 'idle' }]), mine, (x, i) => (x.id || x.target || '') + ':' + i));
        }

        // --- the switch's own ---
        if (h.mgmtSessions.length) {
          section('Logged in to the switch', nOf(h.mgmtSessions.length, 'session'));
          mountInto(body, s, p, 'mgmtSessions', ['Session', 'User', 'Level', 'Channel'],
            keyedRowsFrom(cellsOf(h.mgmtSessions, [
              { key: 'index' }, { key: 'rlSecSdMngSessionUserName' },
              { key: 'rlSecSdMngSessionUserLevel' }, { key: 'rlSecSdMngSessionChannel' }]), h.mgmtSessions, (r) => r.index));
        }
        if (h.sshSessions.length) {
          section('SSH');
          mountInto(body, s, p, 'sshSessions', ['User', 'From', 'Port', 'Cipher', 'Version'],
            keyedRowsFrom(cellsOf(h.sshSessions, [
              { key: 'rlSshServerSessionInetUsername' }, { key: 'rlSshServerSessionInetPeerAddress' },
              { key: 'rlSshServerSessionInetPeerPort' }, { key: 'rlSshServerSessionInetCipher' },
              { key: 'rlSshServerSessionInetPeerVersion' }]), h.sshSessions, (r) => r.index));
        }
        if (h.telnetSessions.length) {
          section('Telnet', 'unencrypted');
          mountInto(body, s, p, 'telnetSessions', ['Session', 'From', 'Logged in', 'Status'],
            keyedRowsFrom(cellsOf(h.telnetSessions, [
              { key: 'index' }, { key: 'rlTelnetSessionClientAddress' },
              { key: 'rlTelnetSessionLoginTime' }, { key: 'rlTelnetSessionStatus', state: true }]), h.telnetSessions, (r) => r.index));
        }

        // --- 802.1x ---
        paintDot1xHosts(s, body, p, h, section, 'hosts');

        if (!s._ktReconcile && !body.children.length) {
          body.appendChild(el('div', 'empty-state',
            'No sessions open, and the switch reported no 802.1x activity.'));
        }
        return;
      }

      // The settings behind who may log in: 802.1X global settings (an
      // editor: built on a full paint only; a change to the scalars it shows
      // repaints the panel) and the RADIUS and TACACS+ servers (keyed
      // tables, reconciled in place).
      case 'aaa': {
        buildDot1xGlobal(s, body, h, p);
        buildAaaAccounting(s, body, h, p);
        buildAaaServers(s, body, h, p);
        if (!s._ktReconcile && !body.children.length) {
          body.appendChild(el('div', 'empty-state', 'The switch reported no 802.1X or AAA server settings.'));
        }
        return;
      }

      /**
       * Everything reachable through a port, in one place: who announced
       * themselves (CDP and LLDP), and what has simply been seen (the
       * forwarding database).
       *
       * CDP and LLDP are two protocols describing the same neighbours, so
       * they are one table with a column saying which spoke. A device
       * running both would otherwise appear twice, in two panels, and
       * leave you to work out it was one device.
       */
      case 'connected': {
        // The MAC forwarding table is large and only shown here, so it is not
        // in the regular poll. Fetch it on demand - but at most once every 30s,
        // and never twice concurrently. Without the time guard, a switch that
        // returns an empty (or merely small) MAC result would leave
        // s.health.macTable falsy and the panel would re-fetch on every repaint,
        // thrashing the switch. The timestamp makes this fire once per visit.
        // Since v1.6.0 a full collection carries the MAC table (h.complete), so
        // this fetch only runs against an older snapshot that lacks it.
        if (!(s.health && s.health.complete) && !s._macFetching && (Date.now() - (s._macFetchedAt || 0) > 30000)) {
          s._macFetching = true;
          fetch('/api/health', { method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target: s.target, only: ['macTable'] }) })
            .then((r) => r.json()).then((body) => {
              s._macFetching = false; s._macFetchedAt = Date.now();
              if (body && !body.error) {
                for (const k of body.keys || []) s.health[k] = body[k];
                // Repaint with the loaded rows, then reflow so the panel grows
                // to fit the now-populated table (the MAC data arrives after the
                // first paint, so without this the panel keeps its empty height
                // and the table scrolls until the module is reopened).
                const cp = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === 'connected');
                if (!cp || !reconcilePanelInPlace(s, cp)) repaintPanel(s, 'connected');
                reflowTallPanels(s);
              }
            }).catch(() => { s._macFetching = false; s._macFetchedAt = Date.now(); });
        }
        // LLDP and CDP Neighbor Information: the protocol's own table, as the
        // switch's page has it.
        const proto = (pageSpecOf(s, 'connected') || {}).proto;
        if (proto) {
          const rows = proto === 'lldp' ? h.lldp : h.cdp;
          const mono = (x) => ({ v: dv(x) || '—', mono: true });
          // The switch's Delete (LLDP, the chosen ports) and Clear Table (CDP).
          const forget = (btn, payload, label) => runButtonAction(btn, {
            failLabel: label,
            run: () => sidePost('/api/clear/counters', Object.assign({ target: s.target }, payload)),
            ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
            settle: () => refreshTables(s, [proto])
          });
          if (!s._ktReconcile && proto === 'cdp' && s.target && rows.length) {
            setHeadActions(p, actBtnConfirm('Clear Table', (e) => forget(e.currentTarget, { what: 'cdpNeighbors' }, 'Clear Table'), 'danger',
              'Forget every CDP neighbor; the switch lists each again when it next hears from it'));
          }
          if (rows.length) {
            mountInto(body, s, p, 'nbr:' + proto, proto === 'lldp'
              ? ['Local port', 'Chassis ID subtype', 'Chassis ID', 'Port ID subtype', 'Port ID', 'System name', 'Time to live (sec)', 'Details', '']
              : ['Device ID', 'System name', 'Local interface', 'Advertisement version', 'Time to live (sec)', 'Capabilities', 'Platform', 'Neighbor interface'],
            rows.map((r) => ({ key: 'nb:' + dv(r.index), cells: proto === 'lldp'
              ? [{ v: dv(r.localPort, r.index) }, { v: LLDP_CHASSIS[enumNo(dv(r.lldpRemChassisIdSubtype))] || '—' },
                { v: chassisWords(dv(r.lldpRemChassisId)), mono: true },
                { v: LLDP_PORT[enumNo(dv(r.lldpRemPortIdSubtype))] || '—' }, mono(r.lldpRemPortId), { v: dv(r.lldpRemSysName) || '—' }, { v: lldpTtl(r) || '—', mono: true },
                { v: lldpMedWords(r) || String(dv(r.lldpRemPortDesc) || '').replace('(empty)', '') || '—' },
                { cellNode: actGroup([actBtnConfirm('Delete', (e) => forget(e.currentTarget, { what: 'lldpNeighbors', ports: [Number(r.localPort.value)] }, 'Delete'), 'danger',
                  'Forget this neighbor; the switch lists it again when it next hears from it')]), sig: 'del' }]
              : [mono(r.cdpCacheDeviceId), { v: dv(r.cdpCacheSysName) || '—' }, { v: dv(r.localPort, r.index) },
                { v: dv(r.rlCdpCacheCdpVersion) ? 'v' + dv(r.rlCdpCacheCdpVersion) : '—' }, mono(r.rlCdpCacheTimeToLive),
                { v: cdpCapWords(dv(r.cdpCacheCapabilities)) }, { v: dv(r.cdpCachePlatform) || '—' }, { v: dv(r.cdpCacheDevicePort) || '—' }] })),
            { filter: [{ label: proto === 'lldp' ? 'Local Port' : 'Local interface', kind: 'select', col: proto === 'lldp' ? 'Local port' : 'Local interface' }] });
          } else if (!s._ktReconcile) {
            body.appendChild(el('div', 'card-sub', 'No port hears a neighbor over ' + proto.toUpperCase() + '.'));
          }
          return;
        }
        const neighbours = new Map();
        const keyFor = (port, id) => String(port) + '\u0000' + String(id || '').toLowerCase();

        const addNeighbour = (port, id, via, extra) => {
          // Same port and same identity is the same neighbour. Identities
          // differ between the protocols (CDP gives a device-id, LLDP a
          // system name), so a port with one of each and no contradiction
          // is treated as one device rather than two.
          let hit = null;
          for (const [k, n] of neighbours) {
            if (n.port !== port) continue;
            const a = String(n.id || '').toLowerCase();
            const bb = String(id || '').toLowerCase();
            if (!a || !bb || a === bb || a.indexOf(bb) >= 0 || bb.indexOf(a) >= 0) { hit = n; break; }
            if (k) { /* different device on the same port: keep both */ }
          }
          if (!hit) {
            hit = { port, id, via: [], remotePort: '', descr: '', address: '', ttl: '' };
            neighbours.set(keyFor(port, id) + ':' + neighbours.size, hit);
          }
          if (!hit.id) hit.id = id;
          if (hit.via.indexOf(via) < 0) hit.via.push(via);
          for (const k of ['remotePort', 'descr', 'address', 'ttl']) {
            if (!hit[k] && extra[k]) hit[k] = extra[k];
          }
        };

        for (const r of h.cdp) {
          // CDP Neighbor Information's CDP version and Time to Live.
          const cdpV = dv(r.rlCdpCacheCdpVersion);
          const ttl = dv(r.rlCdpCacheTimeToLive);
          addNeighbour(dv(r.localPort, r.index), dv(r.cdpCacheDeviceId), cdpV ? 'CDP v' + cdpV : 'CDP', {
            ttl: ttl !== '' && ttl != null ? ttl + ' s' : '',
            remotePort: dv(r.cdpCacheDevicePort),
            descr: dv(r.cdpCachePlatform),
            address: dv(r.cdpCacheAddress)
          });
        }
        for (const r of h.lldp) {
          const ttl = lldpTtl(r);
          addNeighbour(dv(r.localPort, r.index), dv(r.lldpRemSysName) || dv(r.lldpRemChassisId), 'LLDP', {
            ttl: ttl !== '' && ttl != null ? ttl + ' s' : '',
            remotePort: dv(r.lldpRemPortId),
            descr: lldpMedWords(r) || dv(r.lldpRemPortDesc),
            address: dv(r.lldpRemChassisId)
          });
        }

        if (neighbours.size) {
          if (!s._ktReconcile) {
            const st = el('div', 'section-title', 'Neighbours');
            st.appendChild(el('span', 'st-note', nOf(neighbours.size, 'device')));
            body.appendChild(st);
          }
          const nbr = Array.from(neighbours.values());
          mountInto(body, s, p, 'neighbours', ['Local port', 'Device', 'Via', 'Remote port', 'Details', 'Time to live'],
            nbr.map((n, i) => ({ key: 'nbr:' + (n.port || '') + '|' + (n.id || '') + '|' + i, cells: [
              { v: n.port }, { v: n.id }, { v: n.via.join(' + ') }, { v: n.remotePort }, { v: n.descr || n.address }, { v: n.ttl }] })));
        }

        const macView = (pageSpecOf(s, 'connected') || {}).view;
        const isStaticMac = (r) => { const n = parseInt((r.dot1qTpFdbStatus && (r.dot1qTpFdbStatus.value !== undefined ? r.dot1qTpFdbStatus.value : r.dot1qTpFdbStatus.display)), 10); return n === 5; };
        const macRows = macView ? h.macTable.filter((r) => isStaticMac(r) === (macView === 'static')) : h.macTable;
        if (h.macTable.length || s.target) {
          if (!s._ktReconcile) {
            const st = el('div', 'section-title', macView === 'static' ? 'Static Address Table' : 'Dynamic Address Table');
            // Count + note are stable containers refreshed on every pass (incl.
            // the reconcile after the on-demand fetch finishes), so a "loading"
            // hint can turn into the real count/empty-state without a rebuild.
            p._macCount = el('span', 'st-note', '');
            st.appendChild(p._macCount);
            body.appendChild(st);
            if (s.target && macView !== 'dynamic') {
              const add = el('span', 'add-slot');
              add.appendChild(headBtn('+ Add static MAC address', () => openStaticMacForm(s, h)));
              body.appendChild(add);
            }
            if (s.target && macView === 'dynamic') {
              const slot = el('span', 'add-slot');
              slot.appendChild(actBtnConfirm('Clear Table', (e) => {
                const ports = Array.from(new Set((s.health.macTable || []).filter((r) => !isStaticMac(r))
                  .map((r) => parseInt(String(cellValue(r.dot1qTpFdbPort)).replace(/,/g, ''), 10)).filter((n) => n > 0)));
                if (!ports.length) { toast('No dynamic address to clear.', 'ok'); return; }
                runButtonAction(e.currentTarget, {
                  failLabel: 'Clear Table',
                  run: async () => {
                    for (const ifIndex of ports) {
                      const r = await sidePost('/api/clear/macs', { target: s.target, ifIndex });
                      if (!r || !r.ok) return r;
                    }
                    s._macFetchedAt = 0;
                    return { ok: true };
                  },
                  ok: (r) => r && r.ok,
                  error: (r) => (r && r.error) || 'the switch gave no reason',
                  settle: () => refreshTables(s, ['macTable'])
                });
              }, 'danger', 'Forget every learned address; the switch learns them again as devices send'));
              body.appendChild(slot);
            }
            p._macNote = el('div', 'card-sub', '');
            body.appendChild(p._macNote);
          }
          // The table is on-demand (fetched on first open), so an empty table is
          // ambiguous: still loading, or genuinely empty? Say which, so the user
          // doesn't read "loading" as "no devices".
          if (p._macCount) {
            p._macCount.textContent = (s._macFetching && !h.macTable.length)
              ? 'loading…' : nOf(macRows.length, 'entry', 'entries');
          }
          if (p._macNote) {
            p._macNote.textContent = macRows.length ? ''
              : (s._macFetching ? 'Loading MAC address table…' : (macView === 'static' ? 'No static address is set.' : 'No MAC entries learned yet.'));
          }
          if (macRows.length) {
            const cols = ['VLAN ID', 'MAC address', 'Interface'].concat(macView === 'dynamic' ? [] : ['Status'],s.target && macView !== 'dynamic' ? [''] : []);
            const krows = macRows.map((r) => {
              const statusNum = parseInt((r.dot1qTpFdbStatus && (r.dot1qTpFdbStatus.value !== undefined ? r.dot1qTpFdbStatus.value : r.dot1qTpFdbStatus.display)), 10);
              const isStatic = statusNum === 1 || statusNum === 5;
              const macStr = String(dv(r.mac) || '');
              const vlanStr = String(dv(r.vlan) || '');
              const base = [{ v: dv(r.vlan) }, { v: dv(r.mac) }, { v: dv(r.port) }].concat(macView === 'dynamic' ? [] : [{ v: dv(r.dot1qTpFdbStatus) }]);
              let cells = base;
              if (s.target && macView !== 'dynamic') {
                const bpNum = parseInt((r.dot1qTpFdbPort && (r.dot1qTpFdbPort.value !== undefined ? r.dot1qTpFdbPort.value : r.dot1qTpFdbPort.display)), 10) || 0;
                const delCell = isStatic
                  ? { cellNode: actGroup([actBtnConfirm('Delete', (e) => {
                      runButtonAction(e.currentTarget, {
                        failLabel: 'Delete MAC',
                        run: () => deleteStaticMac(s, vlanStr, macStr, bpNum).then(() => ({ ok: true, body: {} })),
                        onApplied: () => { markConfigDirty(s); s._macFetchedAt = 0; },
                        settle: () => refreshTables(s, ['macTable'])
                      });
                    }, 'danger', 'Delete this static MAC entry')]), sig: 'del' }
                  : { v: '' };
                cells = base.concat([delCell]);
              }
              return { key: 'mac:' + vlanStr + '|' + macStr, cells: cells };
            });
            // The FDB can be thousands of entries - paginate at 50 via the engine.
            mountInto(body, s, p, 'macTable' + (macView || ''), cols, krows, { pageSize: 50,
              filter: macView === 'dynamic' ? [{ label: 'VLAN ID', kind: 'vlan' }, { label: 'MAC Address', kind: 'mac', col: 'MAC address' }, { label: 'Interface', kind: 'select' }] : null });
          }
          // (empty / loading text handled by p._macNote above)
        }

        // Don't claim "nothing here" while the MAC table is still being fetched.
        if (!s._ktReconcile && !neighbours.size && !h.macTable.length && !s._macFetching) {
          body.appendChild(el('div', 'empty-state', 'No neighbours or learned addresses.'));
        }
        return;
      }

      // A complete view of spanning tree: which mode is running, who the
      // root is, how stable the topology is, and what every port is doing
      // -- plus the per-instance or per-VLAN detail for MSTP and PVST.
      // Laid out the way `show spanning-tree` reads, because that is the
      // shape the information actually has. Under PVST or MSTP the real
      // state is per VLAN or per instance -- the common dot1dStpPortTable
      // reports every port disabled and is worse than useless on its own.
      // Syslog and traps are the same question -- what has this switch
      // been telling me -- asked over two transports, so they are one
      // list, merged by time and labelled by where each line came from.
      case 'events': paintEventsPanel(s, body); return;

      case 'stp': {
        const mode = h.summary.stpMode || 'unknown';
        const MODE_LABEL = {
          stp: 'STP (802.1D)', rstp: 'RSTP (802.1w)', mstp: 'MSTP (802.1s)',
          pvst: 'Rapid-PVST / PVST', unknown: 'not reported'
        };
        const perInstance = mode === 'pvst' || mode === 'mstp';
        const isDisabled = (v) => !v || /^(dsbl|disabled|unknown|broken)/i.test(String(v));
        const detect = h.stpDetect || {};
        const instances = mode === 'pvst' ? h.pvstVlans : (mode === 'mstp' ? h.mstpInstances : []);
        const pv = mode === 'pvst';
        const instId = (inst) => String(dv(pv ? inst.rlBrgPvstOperVlanId : inst.rldot1sMstpInstanceId, inst.index));
        const showCommon = !(perInstance && instances.length);

        // Ports per instance, and which of them are participating. A port is
        // participating only if its *state* says so: switches report
        // "designated" against disabled ports and even against slots that do
        // not exist, and the CLI lists a port as active only on its Sts column.
        // Ports that did not resolve to a real interface are slots in the
        // switch's ifIndex space, not ports, and never belong in a table.
        const roleOf = (r) => dv(pv ? r.rlBrgPvstOperPortRole : r.rldot1sMStpInstancePortRole);
        const stateOf = (r) => dv(pv ? r.rlBrgPvstOperPortState : r.rldot1sMstpInstancePortState);
        const portsByKey = new Map();
        if (perInstance) {
          for (const r of (pv ? h.pvstPorts : h.mstpPorts)) {
            const k = String(dv(pv ? r.vlan : r.instance));
            if (!portsByKey.has(k)) portsByKey.set(k, []);
            portsByKey.get(k).push(r);
          }
        }
        const instPorts = (id) => {
          const everything = portsByKey.get(id) || [];
          const all = everything.filter((r) => r.realPort !== false);
          return { all, active: all.filter((r) => !isDisabled(stateOf(r))), phantom: everything.length - all.length };
        };
        const commonActive = h.stpPorts.filter((r) => !isDisabled(dv(r.dot1dStpPortState)));
        const commonHidden = showCommon && h.stpPorts.length > commonActive.length && !s._stpShowDisabled;
        const omitted = showCommon ? (h.stpPortsOmitted || 0) : 0;

        // Keyed paint (B2): the layout is built on a full paint only. Its
        // shape - the mode, the instances, which of them have a table, and
        // which notes exist - is the signature; when a refresh changes it the
        // pass is structural and the panel repaints. Otherwise tables
        // reconcile row by row and the text blocks update in their own nodes.
        const sig = JSON.stringify([mode, perInstance, showCommon, !!s._stpShowDisabled,
          instances.map((i) => instId(i) + ':' + (instPorts(instId(i)).active.length ? 't' : 'n')),
          h.pvstInconsistencies.length > 0, h.stpPorts.length > 0, commonHidden, omitted > 0]);
        if (s._ktReconcile && p._stpSig !== sig) { s._ktStructural = true; return; }
        if (!s._ktReconcile) { p._stpSig = sig; p._stpLive = {}; }
        // A block whose text changes with each refresh: built once, then
        // refilled in place only when its content differs.
        const live = (key, parent, cls, fill) => {
          const fresh = el('div', cls);
          fill(fresh);
          // An empty block (a note with nothing to say this time) is hidden.
          if (!s._ktReconcile) { fresh.hidden = !fresh.firstChild; p._stpLive[key] = fresh; parent.appendChild(fresh); return fresh; }
          const node = p._stpLive[key];
          if (node && node.innerHTML !== fresh.innerHTML) {
            clear(node);
            while (fresh.firstChild) node.appendChild(fresh.firstChild);
            node.hidden = !node.firstChild;
          }
          return node || fresh;
        };
        const kvRows = (box, pairs) => {
          for (const [k, v] of pairs) {
            if (v === undefined || v === null || v === '') continue;
            const row = el('div', 'kv-row');
            row.appendChild(el('div', 'k', k));
            row.appendChild(el('div', 'v', enumWord(v)));
            box.appendChild(row);
          }
        };
        const sectionTitle = (key, title, note) => {
          if (!s._ktReconcile) {
            const st = el('div', 'section-title', title);
            const n = el('span', 'st-note', note);
            p._stpLive[key] = n;
            st.appendChild(n);
            body.appendChild(st);
          } else if (p._stpLive[key] && p._stpLive[key].textContent !== note) {
            p._stpLive[key].textContent = note;
          }
        };

        // --- what mode, and the global picture ---
        live('head', body, 'stp-head', (head) => {
          if (!perInstance) {
            head.appendChild(el('div', 'hero-badge sev-' + (h.summary.stpIsRoot ? 'info' : 'ok'),
              h.summary.stpIsRoot ? 'This switch is root' : 'Non-root bridge'));
          }
          const facts = el('div', 'stp-facts');
          const pairs = [
            ['STP operation mode', stpModeWords(s, MODE_LABEL[mode] || mode) + (detect.disagrees && detect.reportedVersion
              ? '  ·  the switch reports "' + detect.reportedVersion + '"' : '')],
            ['Bridge ID', (sc('dot1dStpPriority') ? sc('dot1dStpPriority') + '  ' : '') + (sc('dot1dBaseBridgeAddress') || '')]
          ];
          if (mode === 'mstp') {
            pairs.push(['MST region', sc('rldot1sMstpConfigurationName')],
              ['Region digest', sc('rldot1sMstpConfigurationDigest')],
              ['Max hops', sc('rldot1sMstpDesignatedMaxHopes')]);
          }
          if (!perInstance) {
            pairs.push(['Root bridge ID', sc('dot1dStpDesignatedRoot')], ['Root port', sc('dot1dStpRootPort')],
              ['Root path cost', sc('dot1dStpRootCost')], ['Topology changes counts', sc('dot1dStpTopChanges')],
              ['Last topology change', sc('dot1dStpTimeSinceTopologyChange')],
              ['Timers in force', [sc('dot1dStpHelloTime') && 'hello ' + sc('dot1dStpHelloTime'),
                sc('dot1dStpMaxAge') && 'max age ' + sc('dot1dStpMaxAge'),
                sc('dot1dStpForwardDelay') && 'forward delay ' + sc('dot1dStpForwardDelay')].filter(Boolean).join('  ·  ')]);
          }
          if (detect.disagrees) {
            // Worth stating plainly: the mode shown was worked out from the
            // tables the switch populates, not from what it says it runs.
            pairs.push(['Detected from', (detect.pvstVlanRows ? nOf(detect.pvstVlanRows, 'per-VLAN row') : '') +
              (detect.mstpInstanceRows ? (detect.pvstVlanRows ? ', ' : '') + nOf(detect.mstpInstanceRows, 'MST instance row') : '') +
              ' returned by the switch']);
          }
          if (perInstance) {
            const rooted = instances.filter((r) => String(dv(r.isRoot)) === 'yes').length;
            pairs.push(['Instances', nOf(instances.length, pv ? 'VLAN' : 'MST instance') +
              (rooted ? ', root for ' + rooted : '')]);
          }
          kvRows(facts, pairs);
          head.appendChild(facts);
        });

        // --- per VLAN / per instance, the way the CLI prints it ---
        // Only ports doing something: a 24-port switch times five VLANs is
        // 120 rows of "Dsbl" that say nothing. Each instance is one line,
        // folded, that opens on its facts and ports: seven VLANs laid out in
        // full made the page five screens tall. Which ones are open survives
        // a repaint; a lone instance starts open.
        if (perInstance) {
          p._stpOpen = p._stpOpen || new Set(instances.length === 1 ? ['inst:' + instId(instances[0])] : []);
          for (const inst of instances) {
            const id = instId(inst);
            const k = 'inst:' + id;
            let wrap = p._stpLive[k + ':wrap'];
            let head = p._stpLive[k + ':sum'];
            if (!s._ktReconcile) {
              wrap = el('details', 'stp-instance');
              wrap.open = p._stpOpen.has(k);
              wrap.addEventListener('toggle', () => { if (wrap.open) p._stpOpen.add(k); else p._stpOpen.delete(k); reflowTallPanels(s); });
              head = el('summary', 'stp-instance-sum');
              wrap.appendChild(head);
              p._stpLive[k + ':wrap'] = wrap; p._stpLive[k + ':sum'] = head;
              body.appendChild(wrap);
            }
            const amRoot = String(dv(inst.isRoot)) === 'yes';
            const taking = instPorts(id).active;
            const forwarding = taking.filter((r) => /forward/i.test(String(stateOf(r)))).length;
            live(k + ':head', head, 'stp-instance-head', (hd) => {
              hd.appendChild(el('span', 'stp-instance-name', (pv ? 'VLAN ' : 'Instance ') + id));
              hd.appendChild(el('span', 'stp-instance-badge' + (amRoot ? ' root' : ''),
                amRoot ? 'this switch is the root' : 'root elsewhere'));
              hd.appendChild(el('span', 'stp-instance-gist', [
                amRoot ? '' : 'root port ' + (dv(inst.rootPort) || '?'),
                taking.length ? nOf(forwarding, 'port') + ' forwarding' + (taking.length > forwarding ? ', ' + (taking.length - forwarding) + ' not forwarding' : '') : 'no ports taking part'
              ].filter(Boolean).join('  \u00b7  ')));
            });
            const pick = (pvstCol, mstpCol) => dv(pv ? inst[pvstCol] : inst[mstpCol]);
            const hello = pick('rlBrgPvstOperVlanHelloTime', 'rldot1sMstpInstanceHelloTime');
            const maxAge = pick('rlBrgPvstOperVlanMaxAge', 'rldot1sMstpInstanceMaxAge');
            const fwd = pick('rlBrgPvstOperVlanForwardDelay', 'rldot1sMstpInstanceForwardDelay');
            const tc = pick('rlBrgPvstOperVlanTopChanges', 'rldot1sMstpInstanceTopChanges');
            const ts = pick('rlBrgPvstOperVlanTimeSinceTopologyChange', 'rldot1sMstpInstanceTimeSinceTopologyChange');
            live(k + ':facts', wrap, 'stp-instance-facts', (kv) => kvRows(kv, [
              ['Root bridge ID', pick('rlBrgPvstOperVlanDesignatedRoot', 'rldot1sMstpInstanceDesignatedRoot')],
              ['Root port', amRoot ? '' : dv(inst.rootPort)],
              ['Root path cost', amRoot ? '' : pick('rlBrgPvstOperVlanRootCost', 'rldot1sMstpInstanceRootCost')],
              ['Priority', pick('rlBrgPvstOperVlanPriority', 'rldot1sMstpInstancePriority')],
              ['Timers', [hello && 'hello ' + hello, maxAge && 'max age ' + maxAge, fwd && 'forward delay ' + fwd].filter(Boolean).join('  ·  ')],
              ['Topology changes counts', tc !== '' && tc !== undefined ? tc + (ts ? '  ·  last ' + ts : '') : undefined]
            ]));
            const { all, active, phantom } = instPorts(id);
            if (active.length) {
              mountInto(wrap, s, p, 'stp:' + k, ['Port', 'Role', 'State', 'Cost', 'Priority', 'Edge', 'BPDUs in', 'BPDUs out'],
                active.map((r) => ({ key: 'port:' + dv(r.port), cells: [
                  { v: dv(r.port) },
                  { pill: true, v: roleOf(r) },
                  { pill: true, v: stateOf(r) },
                  { v: dv(pv ? r.rlBrgPvstOperPortPathCost : r.rldot1sMstpInstancePortPathCost) },
                  { v: dv(pv ? r.rlBrgPvstOperPortPriority : r.rldot1sMstpInstancePortPriority) },
                  { v: dv(pv ? r.rlBrgPvstOperPortEdgePort : '') },
                  { v: dv(pv ? r.rlBrgPvstOperPortBpduReceived : r.rldot1sMStpInstancePortBpduReceived) },
                  { v: dv(pv ? r.rlBrgPvstOperPortBpduSent : r.rldot1sMStpInstancePortBpduSent) }] })));
              live(k + ':note', wrap, 'panel-note', (n) => {
                if (all.length > active.length || phantom) {
                  n.textContent = nOf((all.length - active.length), 'disabled port') + ' not shown' +
                    (phantom ? ', and ' + phantom + ' entr(y/ies) for interfaces this switch does not have' : '') + '.';
                }
              });
            } else {
              live(k + ':note', wrap, 'panel-note', (n) => {
                n.textContent = 'No ports are participating in this instance' +
                  (all.length ? ' (' + all.length + ' disabled' + (phantom ? ', ' + phantom + ' non-existent' : '') + ').' : '.');
              });
            }
          }
          if (!instances.length && !s._ktReconcile) {
            body.appendChild(el('div', 'panel-note',
              'No per-VLAN or per-instance spanning-tree rows were returned, so only the common ' +
              'instance is shown below.'));
          }
        } else {
          const probed = [];
          if (detect.pvstVlanRows !== undefined) probed.push('rlBrgPvstOperVlanTable: ' + detect.pvstVlanRows + ' rows');
          if (detect.mstpInstanceRows !== undefined) probed.push('rldot1sMstpInstanceTable: ' + detect.mstpInstanceRows + ' rows');
          live('probed', body, 'panel-note', (n) => {
            if (probed.length) {
              n.textContent = 'No per-VLAN or per-instance tables are populated on this switch (' +
                probed.join(', ') + '), so the common instance below is the whole picture.';
            }
          });
        }

        // --- inconsistencies always matter ---
        if (h.pvstInconsistencies.length) {
          sectionTitle('incons', 'Spanning-tree inconsistencies', 'ports blocked by a protection feature');
          mountInto(body, s, p, 'pvstInconsistencies', ['Port', 'VLAN', 'State'],
            h.pvstInconsistencies.map((r, i) => ({ key: 'pvst:' + (dv(r.port) || '') + '|' + (dv(r.vlan) || '') + '|' + i, cells: [
              { v: dv(r.port) }, { v: dv(r.vlan) }, { pill: true, v: dv(r.state) }] })));
        }

        // --- the common instance ---
        // Only shown when it is the answer. Under PVST or MSTP the real
        // state is per VLAN or per instance and this table reports every
        // port disabled, so it is left out entirely rather than displayed
        // with a caveat -- a table of misleading values plus an
        // explanation is still a table of misleading values.
        if (showCommon && h.stpPorts.length) {
          sectionTitle('ports', 'Ports', commonActive.length
            ? commonActive.length + ' active of ' + h.stpPorts.length
            : 'all ' + h.stpPorts.length + ' ports report disabled');
          const showList = s._stpShowDisabled ? h.stpPorts : commonActive;
          mountInto(body, s, p, 'stpPorts', ['Port', 'State', 'Enabled', 'Cost', 'Priority', 'Edge', 'P2P',
            'Designated bridge', 'Transitions'], showList.map((r) => ({ key: 'stp:' + (dv(r.port) || r.index), cells: [
            { v: dv(r.port) },
            { pill: true, v: dv(r.dot1dStpPortState) },
            { v: dv(r.dot1dStpPortEnable) },
            { v: dv(r.dot1dStpPortPathCost) },
            { v: dv(r.dot1dStpPortPriority) },
            { v: dv(r.edge) },
            { v: dv(r.p2p) },
            { v: dv(r.dot1dStpPortDesignatedBridge) },
            { v: dv(r.dot1dStpPortForwardTransitions) }] })));
          if (commonHidden) {
            live('hidden', body, 'panel-note', (n) => {
              n.appendChild(document.createTextNode(nOf((h.stpPorts.length - commonActive.length), 'disabled port') + ' hidden.  '));
              const show = el('button', 'raw-toggle', 'Show disabled ports');
              show.type = 'button';
              show.addEventListener('click', () => { s._stpShowDisabled = true; repaintPanel(s, 'stp'); });
              n.appendChild(show);
            });
          }
        } else if (showCommon && !s._ktReconcile) {
          body.appendChild(el('div', 'panel-note',
            'The switch did not return a spanning-tree port table. Either spanning tree is ' +
            'disabled, or this model does not implement dot1dStpPortTable.'));
        }

        if (omitted) {
          live('omitted', body, 'panel-note', (n) => {
            n.textContent = nOf(omitted.toLocaleString(), 'row') + ' hidden.';
          });
        }
        return;
      }

      default:
        body.appendChild(el('div', 'card-sub', 'Unknown panel: ' + key));
    }
  }

  /**
   * A session came up but SNMP was never configured, so the dashboard has
   * nothing to read. Dropping straight into a terminal assumes that is
   * what was wanted; often the reason for connecting at all is to *make*
   * the switch pollable. So ask, and offer to do it.
   */
  /**
   * A session came up but SNMP was never configured, so the dashboard has
   * nothing to read. Say so, offer the terminal, and show the commands
   * that would make the switch pollable -- driving a CLI blind proved too
   * fragile to do on the operator's behalf, but the commands themselves
   * are still the useful part.
   */
  /**
   * Build the commands from what the operator has typed, so what gets
   * pasted is theirs rather than a template with placeholders left in it.
   * Placeholders are the reason copied examples get pasted wrong.
   */
  /**
   * The devices signed in on the ports through 802.1X, and the ones locked
   * out: on Who is signed in (the quick view) and on Security > 802.1X
   * Authentication's Authenticated Hosts and Authenticated Sessions pages,
   * as the switch's own web page has them. `section` draws a sub-heading;
   * view 'sessions' lists each session's id and traffic instead of re-auth.
   */
  // What an LLDP chassis or port ID is, in the words of the switch's page.
  const enumNo = (x) => Number((/\d+/.exec(String(x)) || [0])[0]);
  const LLDP_CHASSIS = [null, 'Chassis component', 'Interface alias', 'Port component', 'MAC address', 'Network address', 'Interface name', 'Local'];
  const LLDP_PORT = [null, 'Interface alias', 'Port component', 'MAC address', 'Network address', 'Interface name', 'Agent circuit ID', 'Local'];
  // A chassis ID that is an address comes as bytes: 01 and four bytes is an IPv4 address.
  const chassisWords = (id) => {
    const raw = String(id || '').replace(/\s*\(hex\)$/, '');
    if (!/^([0-9a-f]{2}[ :])+[0-9a-f]{2}$/i.test(raw)) return raw || '—';
    const b = raw.split(/[ :]/);
    return b.length === 5 && b[0] === '01' ? b.slice(1).map((x) => parseInt(x, 16)).join('.') : b.join(':').toLowerCase();
  };
  // cdpCacheCapabilities: a 32-bit mask.
  const CDP_CAPS = [[1, 'Router'], [2, 'Trans-Bridge'], [4, 'Source-Route-Bridge'], [8, 'Switch'], [16, 'Host'], [32, 'IGMP'], [64, 'Repeater'], [128, 'VoIP phone'], [256, 'Remotely managed'], [1024, 'Two-port MAC relay']];
  const cdpCapWords = (x) => {
    const n = parseInt(String(x || '').replace(/\s*\(hex\)$/, '').replace(/[ :]/g, ''), 16);
    return CDP_CAPS.filter(([b]) => n & b).map(([, w]) => w).join(', ') || '—';
  };
  // The switch's words for how a device signed in.
  const methodName = (m) => ({ eapol: '802.1X', mac: 'MAC', web: 'Web' }[(/[a-z]+/i.exec(String(m || '')) || [''])[0].toLowerCase()] || m);
  function paintDot1xHosts(s, body, p, h, section, view) {
    const dv = cellValue;
    const hosts = h.dot1xHosts.filter((r) => dv(r.rldot1xAuthMultiSessionUserName) ||
      dv(r.rldot1xAuthMultiSessionId));
    if (hosts.length) {
      // Index the per-host counter tables by the row's own index (port+MAC)
      // so a host row can show its EAPOL/auth/session counters on click.
      const byIdx = (arr) => { const m = new Map(); for (const r of (arr || [])) m.set(String(r.index), r); return m; };
      const stats = byIdx(h.dot1xHostStats), diag = byIdx(h.dot1xHostDiag), sess = byIdx(h.dot1xHostSession);
      const dc = (cell) => (cell && (cell.display !== undefined && cell.display !== null && cell.display !== '') ? cell.display : (cell && cell.value !== undefined ? cell.value : ''));
      const hostDetail = (r) => {
        const idx = String(r.index);
        const st = stats.get(idx) || {}, dg = diag.get(idx) || {}, ss = sess.get(idx) || {};
        openDetailDialog(s, '802.1X host \u00b7 ' + (dv(r.rldot1xAuthMultiSessionUserName) || dv(r.mac) || dv(r.port)), [
          ['Port', dv(r.port)], ['MAC', dv(r.mac)], ['User', dv(r.rldot1xAuthMultiSessionUserName)],
          ['Method', dv(r.rlDot1xAuthMultiSessionMethodType)], ['Session time', dv(r.rldot1xAuthMultiSessionTime)]
        ], {
          'Session': [
            ['Session ID', dv(ss.rldot1xAuthMultiSessionId)],
            ['Accounting session ID', dv(ss.rldot1xAuthMultiSessionAcctSessionId)],
            ['Source IP', dv(ss.rldot1xAuthMultiSessionSourceIpAddress)],
            ['Assigned VLAN', dv(r.rldot1xAuthMultiSessionRadiusAttrVlan) || dv(ss.rldot1xAuthMultiSessionRadiusAttrVlan)],
            ['Filter ID', dv(ss.rldot1xAuthMultiSessionRadiusAttrFilterId)],
            ['Reauth in', dv(ss.rldot1xAuthMultiSessionReauthTimeRemain)]
          ],
          'EAPOL frames': [
            ['Rx', dc(st.rldot1xAuthMultiEapolFramesRx)], ['Tx', dc(st.rldot1xAuthMultiEapolFramesTx)],
            ['Start Rx', dc(st.rldot1xAuthMultiEapolStartFramesRx)], ['Logoff Rx', dc(st.rldot1xAuthMultiEapolLogoffFramesRx)],
            ['Invalid Rx', dc(st.rldot1xAuthMultiInvalidEapolFramesRx)]
          ],
          'Authentication': [
            ['Auth successes', dc(dg.rldot1xAuthMultiAuthSuccessWhileAuthenticating)],
            ['Auth failures', dc(dg.rldot1xAuthMultiAuthFailWhileAuthenticating)],
            ['Backend successes', dc(dg.rldot1xAuthMultiBackendAuthSuccesses)],
            ['Backend challenges', dc(dg.rldot1xAuthMultiBackendAccessChallenges)]
          ],
          'Session traffic': [
            ['Octets Rx', dc(ss.rldot1xAuthMultiSessionOctetsRx)], ['Octets Tx', dc(ss.rldot1xAuthMultiSessionOctetsTx)],
            ['Frames Rx', dc(ss.rldot1xAuthMultiSessionFramesRx)], ['Frames Tx', dc(ss.rldot1xAuthMultiSessionFramesTx)]
          ]
        });
      };
      section('802.1x authenticated hosts', nOf(hosts.length, 'host'));
      // Map a host's port NAME to its ifIndex so re-auth can target the
      // right port. Re-auth is per-port on this firmware
      // (dot1xPaePortReauthenticate, a write-true trigger), so the button
      // reauthenticates the supplicant(s) on that host's port.
      const ifxByName = new Map();
      for (const ir of (h.interfaces || [])) ifxByName.set(String(dv(ir.rlifPresentName)), ir.index);
      const reauthHost = (r) => {
        const portName = String(dv(r.port));
        const ifx = ifxByName.get(portName);
        if (ifx === undefined || ifx === null) { appLog('warn', 'Re-auth: no ifIndex for port', { port: portName }); return; }
        return snmpSetResult(s, { oid: '1.0.8802.1.1.1.1.1.2.1.5.' + ifx, type: 'Integer', value: 1 })
          .then((res) => ({ ok: res.ok, b: res.body }));
      };
      if (view === 'sessions') {
        // Each session the switch holds: its id and how long it has run
        // (rldot1xAuthMultiSessionTable); its traffic opens with the port.
        mountInto(body, s, p, 'dot1xSessions', ['Port', 'User name', 'MAC address', 'Authentication method', 'VLAN ID', 'Common session ID', 'Session time'],
          keyedRowsFrom(hosts.map((r) => {
            const ss = sess.get(String(r.index)) || {};
            return [
              { click: { open: () => hostDetail(r) }, v: dv(r.port) },
              { v: dv(r.rldot1xAuthMultiSessionUserName), mono: true },
              { v: dv(r.mac), mono: true },
              { v: methodName(dv(r.rlDot1xAuthMultiSessionMethodType)) },
              { v: dv(r.rldot1xAuthMultiSessionRadiusAttrVlan) || dv(ss.rldot1xAuthMultiSessionRadiusAttrVlan) },
              { v: dv(ss.rldot1xAuthMultiSessionId) || dv(r.rldot1xAuthMultiSessionId), mono: true },
              { v: dv(r.rldot1xAuthMultiSessionTime) }
            ];
          }), hosts, (r) => String(dv(r.port)) + '|' + String(dv(r.mac))), { filter: [{ label: 'Interface', kind: 'select', col: 'Port' }] });
        return hosts.length;
      }
      mountInto(body, s, p, 'dot1xHosts', ['User name', 'Port', 'Session time', 'Authentication method', 'MAC address', 'VLAN ID', ''],
        keyedRowsFrom(hosts.map((r) => {
          const reBtn = actBtn('Re-auth', (e) => {
            const pr = reauthHost(r);
            if (!pr) return;
            runButtonAction(e.currentTarget, {
              failLabel: 'Re-auth',
              run: () => pr.then(({ ok, b }) => ({ ok: ok, body: b })),   // normalise to {ok, body}
              error: (res) => (res && res.body && res.body.error) || 'the switch gave no reason'
              // No table to settle - re-auth has no visible row change; the
              // Done confirmation on the button is the feedback.
            });
          }, '', 'Ask the devices on this port to sign in again');
          return [
            { v: dv(r.rldot1xAuthMultiSessionUserName), mono: true },
            { click: { open: () => hostDetail(r) }, v: dv(r.port) },
            { v: dv(r.rldot1xAuthMultiSessionTime) },
            { v: methodName(dv(r.rlDot1xAuthMultiSessionMethodType)) },
            { v: dv(r.mac), mono: true },
            { v: dv(r.rldot1xAuthMultiSessionRadiusAttrVlan) },
            { cellNode: actGroup([reBtn]), sig: 'reauth' }
          ];
        }), hosts, (r) => String(dv(r.port)) + '|' + String(dv(r.mac))));
    }
    if (h.dot1xLocked.length) {
      section('Locked out', h.dot1xLocked.length);
      mountInto(body, s, p, 'dot1xLocked', ['Port', 'MAC'],
        keyedRowsFrom(h.dot1xLocked.map((r) => [
          { v: dv(r.port) }, { v: dv(r.mac) }]), h.dot1xLocked, (r) => String(dv(r.port)) + '|' + String(dv(r.mac))));
    }
    return hosts.length + h.dot1xLocked.length;
  }

  // Security > 802.1X Authentication > Authenticated Hosts and
  // Authenticated Sessions: the same devices as on Who is signed in, under
  // the switch's own names (BUILTIN `pages` names the view).
  function paintDot1xHostsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for the switch\u2019s first reading\u2026')); p._dhShape = 'wait'; return; }
    const spec = pageSpecOf(s, 'dot1xhosts');
    const view = (spec && spec.view) || 'hosts';
    const hosts = (h.dot1xHosts || []).filter((r) => cellValue(r.rldot1xAuthMultiSessionUserName) || cellValue(r.rldot1xAuthMultiSessionId));
    const shape = view + ':' + (hosts.length ? 'h' : '') + ((h.dot1xLocked || []).length && view === 'hosts' ? 'l' : '');
    if (s._ktReconcile && p._dhShape !== shape) { s._ktStructural = true; return; }
    p._dhShape = shape;
    const section = (title, note) => {
      if (s._ktReconcile) return;
      const st = el('div', 'section-title', title);
      if (note) st.appendChild(el('span', 'st-note', note));
      body.appendChild(st);
    };
    const shown = paintDot1xHosts(s, body, p, Object.assign({}, h, { dot1xHosts: h.dot1xHosts || [], dot1xLocked: view === 'hosts' ? (h.dot1xLocked || []) : [] }),
      (title, note) => { if (title !== '802.1x authenticated hosts') section(title, note); }, view);
    if (!shown && !s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No device has signed in on a port through 802.1X.'));
  }

  // Edit the switch's identity (sysName / sysLocation / sysContact) from the
  // Details panel. These three fields are the only writable ones in the
  // system group; they live in Details (not the SNMP panel) so the info is
  // shown once, and this is the edit path for them. Writing needs a
  // DefaultSuper credential — if the connected one is read-only the switch
  // returns authorizationError, which is surfaced plainly.
  const SYS_EDIT_OIDS = {
    name: '1.3.6.1.2.1.1.5.0', location: '1.3.6.1.2.1.1.6.0', contact: '1.3.6.1.2.1.1.4.0'
  };
  // Edit the system name, location and contact in the standard pop-out (A5):
  // one tap to save (B8), the failure as the red line under the button.
  function editSysIdentity(s) {
    if (!s.target) return;
    const h = s.health;
    const cur = (k) => {
      const v = h && h.scalars && h.scalars[k] ? h.scalars[k].display : '';
      return (v && v !== '(empty)') ? v : '';
    };
    openTabbedPopout(s, 'Switch identity', [{ label: 'Identity', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('Identity');
      sec.body.classList.add('acl-stack');
      const defs = [
        ['sysName', 'System name', SYS_EDIT_OIDS.name, cur('sysName')],
        ['sysLocation', 'Location', SYS_EDIT_OIDS.location, cur('sysLocation')],
        ['sysContact', 'Contact', SYS_EDIT_OIDS.contact, cur('sysContact')]
      ];
      const inputs = {};
      for (const [key, label, oid, value] of defs) {
        const inp = textInput(value);
        inputs[key] = { inp, oid, current: value, label, key };
        sec.body.appendChild(field(label, inp));
      }
      form.appendChild(sec.sec);
      const { actions, apply, msg } = applyActions('Save');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const changes = Object.values(inputs).filter((f) => f.inp.value !== f.current)
          .map((f) => ({ label: f.label, oid: f.oid, value: f.inp.value, key: f.key }));
        if (!changes.length) { close(); return; }
        runButtonAction(ev.currentTarget, {
          failLabel: 'Save identity', spinLabel: 'Saving\u2026',
          run: async () => {
            s.writeBusy = true;
            try {
              for (const ch of changes) {
                const { body: j } = await apiPost('/api/snmp-config/status-set-apply', { target: s.target, cfg: { oid: ch.oid, value: ch.value } });
                if (!j || !j.ok) return { ok: false, error: ch.label + ': ' + ((j && j.error) || 'the switch gave no reason') };
                if (!j.applied.ok) { const d = (j.applied.log && j.applied.log[0] && j.applied.log[0].detail) || 'change failed'; return { ok: false, error: ch.label + ' could not be changed: ' + d }; }
              }
              return { ok: true };
            } catch (e) { return { ok: false, error: 'lost contact with the local server: ' + e.message }; }
            finally { s.writeBusy = false; }
          },
          ok: (r) => r && r.ok,
          error: (r) => { const e = (r && r.error) || 'the switch gave no reason'; msg.appendChild(errLine('Save identity failed: ' + e)); return e; },
          onApplied: () => {
            markConfigDirty(s);
            // The switch took them: the plate and the tab say so now.
            const took = {};
            for (const ch of changes) took[ch.key] = ch.value;
            adoptIdentity(s, took);
            toast('Saved. The switch is now ' + (s.sysName || s.host) + '.', 'ok');
          },
          settle: () => {
            const panel = s.panels && s.panels.find((p) => p.kind === 'builtin' && p.key === 'summary');
            return Promise.resolve(panel ? refreshPanel(s, panel) : startHealth(s)).then(() => close());
          }
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      inputs.sysName.inp.focus();
    } }], []);
  }

