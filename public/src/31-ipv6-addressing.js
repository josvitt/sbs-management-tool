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
  // The address this app reaches the switch at, when that is IPv6: removing
  // it, or turning IPv6 off where it lives, would cut the app off.
  const v6Mgmt = (s) => { const h = String((s.target && s.target.host) || '').replace(/^\[|\]$/g, '').toLowerCase(); return h.includes(':') ? h : ''; };

  const V6_DAD = { 1: 'Active', 2: 'Deprecated', 3: 'Invalid', 4: 'Inaccessible', 5: 'Unknown', 6: 'Tentative', 7: 'Duplicate', 8: 'Optimistic' };
  // Whether an address is in a prefix whose length is a multiple of 16, as
  // the /64 of a router's announcement is.
  // An IPv6 address as its eight 16-bit words, and whether two are one address.
  const v6Words = (t) => { const [a, b] = String(t).split('::'); const l = a ? a.split(':') : [], r = b ? b.split(':') : [];
    return b === undefined ? l : l.concat(Array(Math.max(0, 8 - l.length - r.length)).fill('0'), r); };
  const v6Same = (a, b) => { const x = v6Words(a), y = v6Words(b); return x.length === y.length && x.every((w, i) => parseInt(w, 16) === parseInt(y[i], 16)); };
  function v6SamePrefix(prefix, address) {
    const [net, len] = String(prefix).split('/');
    const n = Math.floor(Number(len) / 16), x = v6Words(net), y = v6Words(v6NoZone(address));
    return n > 0 && x.slice(0, n).every((w, i) => parseInt(w, 16) === parseInt(y[i], 16));
  }

  // Unique Identifier Format: an enterprise DUID is type 2, the number in
  // four octets, then the identifier (RFC 8415); the link-layer one is type 3.
  function duidCtl(s, duid) {
    const hex = String(duid).replace(/[^0-9a-f]/gi, '').toLowerCase(), en = hex.startsWith('0002');
    const was = { num: en ? String(parseInt(hex.slice(4, 12), 16)) : '', id: en ? hex.slice(12) : '' };
    const num = numberBox(was.num, 0, 4294967295, 'Enterprise number'); num.placeholder = 'Number';
    const id = textInput(was.id, 'Identifier, in hex'); id.maxLength = 64; id.size = 24; id.setAttribute('aria-label', 'Identifier, up to 64 hexadecimal characters');
    const own = el('span', 'set-ctl'); own.appendChild(num); own.appendChild(id); own.appendChild(el('span', 'set-hint', '(Up to 64 hexadecimal characters)'));
    const start = en ? 'en' : 'll';
    const pick = radioPick([{ value: 'll', label: 'Link-Layer' }, { value: 'en', label: 'Enterprise Number', extra: own }], start, 'Unique identifier (DUID) format');
    const node = el('span', 'set-ctl'); node.appendChild(pick.node);
    return staged(node, {
      dirty: () => pick.value() !== start || (pick.value() === 'en' && (num.value !== was.num || id.value.trim().toLowerCase() !== was.id)),
      send: (btn) => {
        const b = { duid: 'link-layer' };
        if (pick.value() === 'en') {
          if (num.value === '' || !num.checkValidity()) { toast('The enterprise number must be a whole number from 0 to 4294967295.', 'error'); num.focus(); return null; }
          const v = id.value.trim();
          if (!/^([0-9a-f]{2}){1,32}$/i.test(v)) { toast('The identifier must be 2 to 64 hexadecimal characters, in pairs.', 'error'); id.focus(); return null; }
          Object.assign(b, { duid: 'enterprise', enterprise: Number(num.value), identifier: v });
        }
        return panelWrite('ipv6', btn, s, '/api/ipv6/global', b, 'Set the DUID format');
      },
      reset: () => { pick.set(start); num.value = was.num; id.value = was.id; }
    });
  }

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
    const on = wordsInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.on ? '1' : '0');
    const auto = wordsInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.autoconfig ? '1' : '0');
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
    const eui = wordsInput([{ label: 'No', value: '0' }, { label: 'Yes', value: '1' }], '0');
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
      const yn = (v) => wordsInput([{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }], v ? '1' : '0');
      const unr = yn(rl.unreachables), red = yn(rl.redirects);
      const mld = wordsInput([{ label: 'Version 1', value: '1' }, { label: 'Version 2', value: '2' }], String(rl.mld || 2));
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
    if (d.duid != null || d.llZone != null || d.icmpBucket != null) {
      sub('IPv6 Global Configuration', '');
      const zoneOpts = [{ label: 'None', value: '0' }].concat(summary.filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) })));
      if (d.llZone && !zoneOpts.some((o) => o.value === String(d.llZone))) zoneOpts.push({ label: v6Name(s, d.llZone) || String(d.llZone), value: String(d.llZone) });
      const v6Set = (field, what) => (n, btn) => panelWrite('ipv6', btn, s, '/api/ipv6/global', { [field]: n }, what);
      const v6Num = (field, title, desc, min, max, dflt, unit) => settingRow(field, title, desc,
        { cellNode: numberSet(d[field], min, max, v6Set(field, 'Set the ' + title), title, { unit, dflt }), sig: field + ':' + d[field] });
      mountSettings(body, s, p, 'v6:global', [
        settingRow('forwarding', 'IPv6 routing', 'Passes IPv6 traffic between the VLANs and routed ports that have IPv6 on.',
          toggleCell(d.forwarding, (btn) => panelWrite('ipv6', btn, s, '/api/ipv6/global', { forwarding: !d.forwarding }, (d.forwarding ? 'Turn off' : 'Turn on') + ' IPv6 routing'),
            { label: 'IPv6 routing', danger: true, explain: 'Devices on different VLANs stop reaching each other over IPv6 through this switch.' }))
      ].concat(d.icmpIntervalMs == null ? [] : [v6Num('icmpIntervalMs', 'ICMPv6 rate limit interval', 'How often the switch may send one more ICMPv6 error message. 0 sets no limit.', 0, 2147483647, 100, 'ms')],
      d.icmpBucket == null ? [] : [v6Num('icmpBucket', 'ICMPv6 rate limit bucket size', 'How many ICMPv6 error messages may go out in one burst.', 1, 200, 10, 'messages')],
      d.hopLimit == null ? [] : [v6Num('hopLimit', 'IPv6 hop limit', 'How many routers a packet from the switch may pass.', 1, 255, 64)],
      [
        settingRow('zone', 'Link local default zone', 'The interface a link-local address with no zone is sent out of.',
          d.llZone == null ? { v: 'Not reported' } : { cellNode: selectSet(zoneOpts, String(d.llZone), (v, btn) => panelWrite('ipv6', btn, s, '/api/ipv6/ll-zone', { ifIndex: Number(v) }, 'Set the link local default zone'), 'Link local default zone'),
            sig: 'z:' + d.llZone + ':' + zoneOpts.map((o) => o.value).join(',') })
      ]));
      if (d.duid != null) {
        if (!s._ktReconcile) body.appendChild(el('div', 'set-title set-sub', 'DHCPv6 Client Settings'));
        mountSettings(body, s, p, 'v6:duid', [
          settingRow('duidfmt', 'Unique identifier (DUID) format', 'What the switch builds its name for DHCPv6 servers from: its MAC address, or a number and identifier of your own.', { cellNode: duidCtl(s, d.duid), sig: 'du:' + d.duid }),
          settingRow('duid', 'DHCPv6 unique identifier (DUID)', 'How this switch names itself to DHCPv6 servers.', { v: d.duid || 'Not reported', mono: !!d.duid })
        ]);
      }
    }
    sub('IPv6 Interface Table', 'The switch answers on IPv6 only where it is turned on. ' + (d.forwarding ? 'It routes IPv6 between them.' : 'It does not route IPv6 between them.'), turnOn);
    const rlBy = new Map((d.rlInterfaces || []).map((x) => [x.ifIndex, x]));
    const dcBy = new Map((d.dhcpClients || []).map((x) => [x.ifIndex, x]));
    const secs = (n) => (n == null ? '' : (n >= 4294967295 ? 'Infinite' : n.toLocaleString('en-US')));
    const yes = (v) => ({ v: v == null ? '' : onOffWord(v) });
    mountInto(body, s, p, 'v6:ifs', ['Interface', 'IPv6', 'Tunnel type', 'State', 'Rapid commit', 'Reconfiguration', 'Minimum information refresh time (sec)', 'Information refresh time (sec)',
      'Auto configuration', 'DAD attempts', 'Send ICMPv6 messages', 'MLD version', 'IPv6 redirects', ''], summary.map((r) => {
      const rl = rlBy.get(r.ifIndex) || {}, dc = dcBy.get(r.ifIndex);
      const runs = !!dc && r.dhcp !== 'off' && r.dhcp !== 'autoconfig';
      return { key: 'i:' + r.ifIndex,
        cells: [{ v: v6cName(s, r.ifIndex) }, onOffCell(r.on), { v: r.ifIndex === V6C_TUNNEL ? 'ISATAP' : 'N/A' },
          yes(runs), yes(dc && dc.rapid), yes(dc && dc.reconfigure === 1), { v: secs(dc && dc.refreshMinSec) }, { v: secs(dc && dc.refreshSec) },
          onOffCell(r.autoconfig), { v: rl.dad == null ? '' : String(rl.dad) }, yes(rl.unreachables), { v: rl.mld == null ? '' : String(rl.mld) }, yes(rl.redirects),
          { cellNode: actGroup([actBtn('Edit', () => open(r.ifIndex))]), sig: 'chg' }] };
    }), { groups: [['', 3], ['DHCPv6 Client', 5], ['', 6]] });
    // IPv6 Address Table, as the switch lists it: its own link-local and
    // multicast addresses with those set by hand.
    const addrRows = d.rlAddresses || [];
    if (addrRows.length) {
      sub('IPv6 Address Table', 'The addresses the switch answers on. To add one, use Edit on IPv6 Interfaces or Add address here.');
      const preOf = (a) => (d.prefixes || []).find((x) => x.ifIndex === a.ifIndex && x.origin === 5 && v6SamePrefix(x.prefix, a.address));
      mountInto(body, s, p, 'v6:addrs', ['Interface', 'Address source', 'IPv6 address type', 'IPv6 address', 'Prefix length', 'DAD status', 'Preferred lifetime', 'Valid lifetime', ''], addrRows.map((a) => {
        const addr = v6NoZone(a.address);
        const from = { 2: 'manual', 8: 'eui64' }[String(a.rest).split('.')[0]] || '';
        const ll = /^fe[89ab]/i.test(addr), mc = /^ff/i.test(addr);
        const pre = !from && !ll && !mc ? preOf(a) : null;
        const life = (n) => ({ v: n == null ? 'N/A' : secs(n) });
        const locked = mgmt && addr === mgmt;
        const eui = from === 'eui64' && ((summary.find((r) => r.ifIndex === a.ifIndex) || {}).global || []).find((g) => g.address === a.address);
        return {
          key: 'a:' + a.index,
          cells: [{ v: v6Name(s, a.ifIndex) }, { v: from ? (from === 'eui64' ? 'Static, EUI-64' : 'Static') : (pre ? 'Autoconfig' : 'System') },
            { v: ll ? 'Link local' : (mc ? 'Multicast' : (a.extdType === 2 ? 'Anycast' : 'Global')) }, { v: (eui && eui.complete) || addr, mono: true },
            { v: a.prefixLength == null ? '' : String(a.prefixLength), mono: true }, { v: V6_DAD[a.status] || '' },
            life(pre && pre.preferredSec), life(pre && pre.validSec),
            !from || ll || mc ? { v: '' } : locked ? { pill: 'idle', v: 'In use by this app' } : {
              cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/address/remove',
                { address: a.address, eui64: from === 'eui64' }, 'Delete'), 'danger')]), sig: 'rm'
            }]
        };
      }), { filter: [{ label: 'Interface Name', kind: 'select', col: 'Interface' }] });
      if (!s._ktReconcile) {
        const ifs = summary.filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) }));
        if (ifs.length) {
          const via = selectInput(ifs, ifs[0].value); via.setAttribute('aria-label', 'IPv6 interface');
          const addr = textInput('', '2001:db8::1'); addr.size = 24; addr.setAttribute('aria-label', 'IPv6 address');
          const len = numberBox('64', 3, 128, 'Prefix length');
          const eui = wordsInput([{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }], '0');
          addDialog(s, body, 'Add address', [['IPv6 interface', via], ['IPv6 address', addr], ['Prefix length', len, rangeHint(3, 128)], ['EUI-64', eui]], (btn) => {
            if (!addr.value.trim() || !len.value || !len.checkValidity()) { toast('Enter the IPv6 address and a prefix length from 3 to 128.', 'error'); return; }
            panelWrite('ipv6', btn, s, '/api/ipv6/address/add', { ifIndex: Number(via.value), address: addr.value.trim(), prefixLength: Number(len.value), eui64: eui.value === '1' }, 'Add address');
          });
        }
      }
    }
    // ---- static routes ----
    const routes = d.staticRoutes || [];
    sub('IPv6 Forwarding Table', routes.length ? 'set by hand; a route is used once its next hop answers' : 'none yet');
    if (routes.length) {
      mountInto(body, s, p, 'v6:routes', ['IPv6 prefix', 'Prefix length', 'Outgoing interface', 'Next hop', 'Metric', 'Lifetime', 'Route type', 'Status', ''], routes.map((r) => ({
        key: 'r:' + r.index,
        cells: [{ v: r.dest.split('/')[0], mono: true }, { v: r.dest.split('/')[1] || '', mono: true }, { v: v6Name(s, r.ifIndex) || 'Auto' }, { v: v6NoZone(r.nextHop), mono: true },
          { v: r.cost == null ? '\u2014' : String(r.cost), mono: true }, { v: 'Infinite' }, { v: 'Static' + (r.type ? ', ' + r.type : '') }, r.active ? { pill: 'good', v: 'In use' } : { pill: 'idle', v: 'Not in use' },
          mgmt && r.dest === '::/0' ? { pill: 'idle', v: 'In use by this app' } : {
            cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('ipv6', e.currentTarget, s, '/api/ipv6/route/remove', { index: r.index }, 'Delete'), 'danger')]), sig: 'rm'
          }]
      })));
    }
    if (!s._ktReconcile) {
      const ifs = summary.filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) }));
      if (ifs.length) {
        const dest = textInput('', '2001:db8:1::'); dest.size = 24; dest.setAttribute('aria-label', 'IPv6 prefix');
        const len = numberBox('64', 0, 128, 'Prefix length');
        const nh = textInput('', '2001:db8::fe'); nh.size = 24; nh.setAttribute('aria-label', 'Next hop router IPv6 address');
        const via = selectInput(ifs, ifs[0].value); via.setAttribute('aria-label', 'Outgoing interface');
        const metric = numberBox('1', 1, 65535, 'Metric');
        addDialog(s, body, 'Add route', [['IPv6 prefix', dest], ['Prefix length', len, rangeHint(0, 128)], ['Next hop router IPv6 address', nh], ['Outgoing interface', via],
          ['Metric', metric, rangeHint(1, 65535, 1)]], (btn) => {
          if (!dest.value.trim() || !len.value || !len.checkValidity()) { toast('Enter the prefix and its length, such as 2001:db8:1:: and 48, or :: and 0 for the default route.', 'error'); return; }
          if (!nh.value.trim()) { toast('Enter the next hop address.', 'error'); return; }
          panelWrite('ipv6', btn, s, '/api/ipv6/route/add', { dest: dest.value.trim(), prefixLength: Number(len.value), nextHop: nh.value.trim(), ifIndex: Number(via.value), cost: Number(metric.value) }, 'Add route');
        });
      } else {
        body.appendChild(el('div', 'card-sub', 'Turn IPv6 on for an interface before adding a route.'));
      }
    }
  }
