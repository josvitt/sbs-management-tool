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
  //     forwardAll: { ports, static, forbidden } }], igmp: {...}, mld: {...} }

  const MC_PAGES = ['mcprops', 'mcrouter', 'mcfwdall', 'mcunreg'];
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
