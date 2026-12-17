  // =================================================================
  // 31-ipv6-addressing.js: The IPv6 Addressing panel: IPv6 and stateless
  // autoconfig per interface, global addresses, static routes and DNS
  // servers (switch-ipv6.js).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Switching security. The data rides the server collection as `ipv6`
  // (module-collection.js).
  //
  // s._v6Set = { data, fetchedAt, loading, liveAt, collected }

  const v6Name = (s, ifx) => (ifx ? l3Iface(s, ifx).name : '');
  const v6NoZone = (a) => String(a || '').replace(/%\d+$/, '');
  const V6_DHCP_WORDS = { dhcp: 'DHCPv6', off: 'off', autoconfig: 'off', both: 'DHCPv6' };
  // The address this app reaches the switch at, when that is IPv6: removing
  // it, or turning IPv6 off where it lives, would cut the app off.
  const v6Mgmt = (s) => { const h = String((s.target && s.target.host) || '').replace(/^\[|\]$/g, '').toLowerCase(); return h.includes(':') ? h : ''; };

  // The switch's VLAN interfaces and routed ports, for the IPv6 forms.
  function v6Interfaces(s) {
    const h = s.health || {};
    const cv = (c) => (c == null ? '' : String(c.value !== undefined ? c.value : (c.display !== undefined && c.display !== null ? c.display : c)));
    const out = [];
    for (const r of (h.interfaces || [])) {
      const nm = cv(r.rlifPresentName).trim();
      const ifx = parseInt(r.index, 10);
      if (/^\d+$/.test(nm) && (h.vlans || []).some((v) => String(v.index) === nm)) out.push({ ifIndex: ifx, name: l3Iface(s, ifx).name });
    }
    for (const r of (h.portL2L3 || [])) {
      if (parseInt(cv(r.vlanSwitchPortModeCategory), 10) !== 2) continue;   // 2 = l3 routed
      const ifx = parseInt(r.index, 10);
      if (Number.isFinite(ifx)) out.push({ ifIndex: ifx, name: l3Iface(s, ifx).name });
    }
    return out;
  }

  // ---- the interface popout ----

  function buildV6Iface(s, ifx, pane) {
    const d = (s._v6Set && s._v6Set.data) || {};
    const row = (d.summary || []).find((x) => x.ifIndex === ifx) || { ifIndex: ifx, on: false, global: [] };
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };
    const mgmt = v6Mgmt(s);

    const sec = formSection('IPv6 on ' + v6Name(s, ifx));
    const on = selectInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.on ? '1' : '0');
    const auto = selectInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.autoconfig ? '1' : '0');
    sec.body.appendChild(field('IPv6', on));
    sec.body.appendChild(field('Autoconfig', auto));
    sec.body.appendChild(el('div', 'card-sub', 'With IPv6 on, the interface has a link-local address. ' +
      'Autoconfig also takes an address from the prefix a router announces on this network. ' +
      'Autoconfig keeps IPv6 on, so turning IPv6 off turns autoconfig off too.'));
    const { actions, apply } = applyActions('Apply');
    apply.addEventListener('click', async (e) => {
      const btn = e.currentTarget;
      const wantOn = on.value === '1', wantAuto = auto.value === '1';
      if (wantOn === !!row.on && wantAuto === !!row.autoconfig) { toast('Nothing changed.', 'ok'); return; }
      if (!wantOn && mgmt && row.global.some((g) => g.address === mgmt)) { toast('This app reaches the switch at ' + mgmt + ' on this interface, so IPv6 stays on here.', 'error'); return; }
      if (wantOn !== !!row.on && wantAuto !== !!row.autoconfig) {
        const r = await sidePost('/api/ipv6/autoconfig', { target: s.target, ifIndex: ifx, on: wantAuto });
        if (!r || !r.ok) { toast('Autoconfig failed: ' + ((r && r.error) || 'the switch gave no reason'), 'error'); return; }
      }
      if (wantOn !== !!row.on) panelWrite('ipv6', btn, s, '/api/ipv6/enabled', { ifIndex: ifx, on: wantOn }, 'Apply', done);
      else panelWrite('ipv6', btn, s, '/api/ipv6/autoconfig', { ifIndex: ifx, on: wantAuto }, 'Apply', done);
    });
    sec.body.appendChild(actions);
    pane.appendChild(sec.sec);

    const add = formSection('Add a global address');
    const addr = textInput('', '2001:db8::1'); addr.size = 28;
    const len = textInput('64', '64'); len.size = 4;
    const eui = selectInput([{ label: 'No', value: '0' }, { label: 'Yes', value: '1' }], '0');
    add.body.appendChild(field('Address', addr));
    add.body.appendChild(field('Prefix length', len));
    add.body.appendChild(field('EUI-64', eui));
    add.body.appendChild(el('div', 'card-sub', 'With EUI-64, give the prefix (like 2001:db8::); the switch makes the rest of the address from its MAC address.'));
    const a2 = applyActions('Add address');
    a2.apply.addEventListener('click', (e) => {
      if (!addr.value.trim()) { toast('Enter an IPv6 address.', 'error'); return; }
      panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/address/add', { ifIndex: ifx, address: addr.value.trim(), prefixLength: Number(len.value), eui64: eui.value === '1' }, 'Add address', done);
    });
    add.body.appendChild(a2.actions);
    pane.appendChild(add.sec);

    // IPv6 Interfaces' own settings, in the switch's order.
    const rl = (d.rlInterfaces || []).find((x) => x.ifIndex === ifx);
    if (rl) {
      const more = formSection('Interface settings');
      const dad = numberBox(rl.dad == null ? 1 : rl.dad, 0, 600, 'DAD attempts');
      const yn = (v) => selectInput([{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }], v ? '1' : '0');
      const unr = yn(rl.unreachables), red = yn(rl.redirects);
      const mld = selectInput([{ label: 'Version 1', value: '1' }, { label: 'Version 2', value: '2' }], String(rl.mld || 2));
      more.body.appendChild(numberField('DAD attempts', dad, 1));
      more.body.appendChild(field('Send ICMPv6 messages', unr));
      more.body.appendChild(field('ICMPv6 redirects', red));
      more.body.appendChild(field('MLD version', mld));
      const a3 = applyActions('Apply');
      a3.apply.addEventListener('click', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/interface',
        { ifIndex: ifx, dad: Number(dad.value), unreachables: unr.value === '1', redirects: red.value === '1', mldVersion: Number(mld.value) }, 'Apply', done));
      more.body.appendChild(a3.actions);
      pane.appendChild(more.sec);
    }
    // DHCPv6 Client's information refresh times, where the client runs.
    const dc = (d.dhcpClients || []).find((x) => x.ifIndex === ifx);
    if (dc && dc.refreshSec != null) {
      const ref = formSection('DHCPv6 client');
      const minB = numberBox(dc.refreshMinSec, 600, 4294967295, 'Minimum information refresh time, in seconds');
      const refB = numberBox(dc.refreshSec, 86400, 4294967295, 'Information refresh time, in seconds');
      ref.body.appendChild(numberField('Minimum information refresh time (seconds)', minB, 86400));
      ref.body.appendChild(numberField('Information refresh time (seconds)', refB, 86400));
      const a4 = applyActions('Apply');
      a4.apply.addEventListener('click', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/dhcp-refresh',
        { ifIndex: ifx, refreshMinSec: Number(minB.value), refreshSec: Number(refB.value) }, 'Apply', done));
      ref.body.appendChild(a4.actions);
      pane.appendChild(ref.sec);
    }
  }

  function v6IfaceTab(s, ifx) {
    return { label: 'IPv6', fill: (pane) => panelLoaded(s, 'ipv6', pane, () => buildV6Iface(s, ifx, pane)) };
  }

  // ---- the panel ----

  function paintIpv6Panel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the IPv6 settings.')); return; }
    s._v6Set = s._v6Set || {};
    const st = s._v6Set;
    if (!s._ktReconcile) panelEnsure(s, 'ipv6');
    const d = st.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._v6Shape !== shape) { s._ktStructural = true; return; }
    p._v6Shape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the IPv6 settings: ' + d.error))); return; }

    const summary = d.summary || [];
    const mgmt = v6Mgmt(s);
    const open = (ifx) => openTabbedPopout(s, v6Name(s, ifx) + ' · IPv6', [v6IfaceTab(s, ifx)], []);

    // ---- interfaces (design v3: sub-headings, Turn on in the heading) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    let turnOn = null;
    if (!s._ktReconcile) {
      const have = new Set(summary.filter((r) => r.on).map((r) => r.ifIndex));
      const cands = v6Interfaces(s).filter((c) => !have.has(c.ifIndex));
      if (cands.length) {
        turnOn = el('span', 'set-ctl');
        const sel = selectInput(cands.map((c) => ({ label: c.name, value: String(c.ifIndex) })), String(cands[0].ifIndex));
        sel.setAttribute('aria-label', 'Interface to turn IPv6 on for');
        const go = headBtn('Turn on IPv6', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/enabled', { ifIndex: Number(sel.value), on: true }, 'Turn on IPv6'));
        turnOn.appendChild(sel); turnOn.appendChild(go);
      }
    }
    // IPv6 Global Configuration: the DUID and the link-local default zone.
    if (d.duid != null || d.llZone != null) {
      sub('IPv6 Global Configuration', '');
      const zoneOpts = [{ label: 'None', value: '0' }].concat(summary.filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) })));
      if (d.llZone && !zoneOpts.some((o) => o.value === String(d.llZone))) zoneOpts.push({ label: v6Name(s, d.llZone) || String(d.llZone), value: String(d.llZone) });
      mountSettings(body, s, p, 'v6:global', [
        settingRow('duid', 'DHCPv6 unique identifier (DUID)', 'How this switch names itself to DHCPv6 servers. Read only here.', { v: d.duid || 'Not reported', mono: !!d.duid }),
        settingRow('zone', 'Link local default zone', 'The interface a link-local address with no zone is sent out of.',
          d.llZone == null ? { v: 'Not reported' } : { cellNode: selectSet(zoneOpts, String(d.llZone), (v, btn) => panelWrite('ipv6', btn, s, '/api/ipv6/ll-zone', { ifIndex: Number(v) }, 'Set the link local default zone'), 'Link local default zone'),
            sig: 'z:' + d.llZone + ':' + zoneOpts.map((o) => o.value).join(',') })
      ]);
    }
    sub('IPv6 Interface Table', 'The switch answers on IPv6 only where it is turned on. ' + (d.forwarding ? 'It routes IPv6 between them.' : 'It does not route IPv6 between them.'), turnOn);
    const addrRows = [];
    mountInto(body, s, p, 'v6:ifs', ['Interface', 'IPv6', 'Link-local address', 'Global addresses', 'Autoconfig', 'DHCPv6', ''], summary.map((r) => ({
      key: 'i:' + r.ifIndex,
      cells: [{ v: v6Name(s, r.ifIndex) }, onOffCell(r.on), { v: r.linkLocal ? v6NoZone(r.linkLocal) : '\u2014', mono: !!r.linkLocal },
        { v: r.global.map((g) => g.address + '/' + g.prefixLength).join(', ') || '\u2014', mono: !!r.global.length }, onOffCell(r.autoconfig),
        { v: r.dhcp ? sentenceCase(V6_DHCP_WORDS[r.dhcp] || r.dhcp) : '\u2014' },
        { cellNode: actGroup([actBtn('Change', () => open(r.ifIndex))]), sig: 'chg' }]
    })));
    for (const r of summary) for (const g of r.global) addrRows.push(Object.assign({ ifIndex: r.ifIndex }, g));
    if (addrRows.length) {
      sub('IPv6 Address Table', 'The switch\u2019s own global addresses.');
      mountInto(body, s, p, 'v6:addrs', ['Interface', 'Address', 'From', ''], addrRows.map((a) => {
        const locked = mgmt && a.address === mgmt;
        return {
          key: 'a:' + a.address,
          cells: [{ v: v6Name(s, a.ifIndex) }, { v: (a.complete || a.address) + (a.prefixLength == null ? '' : '/' + a.prefixLength), mono: true },
            { v: a.origin === 'manual' ? 'Set by hand' : (a.origin === 'eui64' ? 'Set by hand, EUI-64' : 'Autoconfig') },
            a.origin !== 'manual' && a.origin !== 'eui64' ? { v: '' } : locked ? { pill: 'idle', v: 'In use by this app' } : {
              cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/address/remove',
                { address: a.address, eui64: a.origin === 'eui64' }, 'Delete'), 'danger')]), sig: 'rm'
            }]
        };
      }));
    }
    // ---- static routes ----
    const routes = d.staticRoutes || [];
    sub('IPv6 Forwarding Table', routes.length ? 'set by hand; a route is used once its next hop answers' : 'none yet');
    if (routes.length) {
      mountInto(body, s, p, 'v6:routes', ['Destination', 'Next hop', 'Interface', 'Metric', 'Status', ''], routes.map((r) => ({
        key: 'r:' + r.index,
        cells: [{ v: r.dest === '::/0' ? '::/0 (default route)' : r.dest, mono: true }, { v: v6NoZone(r.nextHop), mono: true }, { v: v6Name(s, r.ifIndex) },
          { v: r.cost == null ? '\u2014' : String(r.cost), mono: true }, r.active ? { pill: 'good', v: 'In use' } : { pill: 'idle', v: 'Not in use' },
          mgmt && r.dest === '::/0' ? { pill: 'idle', v: 'In use by this app' } : {
            cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/route/remove', { index: r.index }, 'Delete'), 'danger')]), sig: 'rm'
          }]
      })));
    }
    if (!s._ktReconcile) {
      const ifs = summary.filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) }));
      if (ifs.length) {
        const row = el('div', 'maint-row');
        const dest = textInput('', '2001:db8:1::/48 or ::/0'); dest.size = 22;
        const nh = textInput('', '2001:db8::fe'); nh.size = 22;
        const via = selectInput(ifs, ifs[0].value);
        const metric = textInput('1', '1'); metric.size = 4;
        const go = el('button', 'btn', 'Add route'); go.type = 'button';
        go.addEventListener('click', (e) => {
          const m = /^(.+)\/(\d+)$/.exec(dest.value.trim());
          if (!m) { toast('Enter the destination as a prefix, like 2001:db8:1::/48, or ::/0 for the default route.', 'error'); return; }
          if (!nh.value.trim()) { toast('Enter the next hop address.', 'error'); return; }
          panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/route/add', { dest: m[1], prefixLength: Number(m[2]), nextHop: nh.value.trim(), ifIndex: Number(via.value), cost: Number(metric.value) }, 'Add route');
        });
        row.appendChild(field('Destination', dest));
        row.appendChild(field('Next hop', nh));
        row.appendChild(field('Interface', via));
        row.appendChild(field('Metric', metric));
        row.appendChild(go);
        body.appendChild(row);
        body.appendChild(el('div', 'card-sub', 'The interface is the one the next hop is reached through.'));
      } else {
        body.appendChild(el('div', 'card-sub', 'Turn IPv6 on for an interface before adding a route.'));
      }
    }

    // ---- DNS servers ----
    const dns = d.dnsServers || [];
    sub('DNS Server Table (IPv6)', dns.length ? 'the switch asks these to look up names' : 'none yet');
    if (dns.length) {
      mountInto(body, s, p, 'v6:dns', ['Address', 'From', ''], dns.map((r) => ({
        key: 'd:' + r.index,
        cells: [{ v: r.address, mono: true }, { v: r.source === 'static' ? 'Set by hand' : (r.source === 'dhcpv6' ? 'DHCPv6' : String(r.source || '')) },
          r.source !== 'static' ? { v: '' } : {
            cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/dns/remove', { index: r.index }, 'Delete'), 'danger')]), sig: 'rm'
          }]
      })));
    }
    if (!s._ktReconcile) {
      const row = el('div', 'maint-row');
      const addr = textInput('', '2001:db8::53'); addr.size = 24;
      const go = el('button', 'btn', 'Add DNS server'); go.type = 'button';
      go.addEventListener('click', (e) => {
        if (!addr.value.trim()) { toast('Enter the DNS server’s IPv6 address.', 'error'); return; }
        panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/dns/add', { address: addr.value.trim() }, 'Add DNS server');
      });
      row.appendChild(field('Address', addr));
      row.appendChild(go);
      body.appendChild(row);
    }
  }
