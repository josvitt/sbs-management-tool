  // =================================================================
  // 47-vlan-more.js: the switch's VLAN Management pages VLAN Translation
  // (VLAN Mapping, Protocol Handling), Private VLAN Settings, Access Port
  // Multicast TV VLAN and Customer Port Multicast TV VLAN. All draw from the
  // `vlanmore` reader (/api/vlan-more/status) and write through
  // /api/vlan-more/* (go/internal/reads/vlanmore_write.go).
  // =================================================================

  const VLAN_MORE_PAGES = ['vmap', 'vproto', 'pvlan', 'tvgroups', 'tvaccess', 'cpevlan', 'tvcustomer'];
  for (const k of VLAN_MORE_PAGES) { SHARES_READER[k] = ['vlanmore']; KEYED_PANELS.add(k); }

  function vlanMoreReady(s, body, p, what) {
    if (!s._ktReconcile) clear(body);
    return readerReady(s, body, p, 'vlanmore', what);
  }

  // VLANs as the switch's range text: 3003,3005-3007.
  function vlanRangeText(list) {
    const v = [...new Set((list || []).map(Number))].sort((a, b) => a - b);
    const out = [];
    for (let i = 0; i < v.length; i++) {
      let j = i;
      while (j + 1 < v.length && v[j + 1] === v[j] + 1) j++;
      out.push(j > i ? v[i] + '-' + v[j] : String(v[i]));
      i = j;
    }
    return out.join(',');
  }

  // The switch's VLANs as select options, with an optional first choice.
  function vlanChoices(d, first, skip) {
    const out = first ? [first] : [];
    for (const v of (d.vlans || [])) if (!(skip || []).includes(v)) out.push({ label: String(v), value: String(v) });
    return out;
  }

  function paintVlanMorePanel(s, body, p, key) {
    const d = vlanMoreReady(s, body, p, 'the VLAN settings');
    if (!d) return;
    if (key === 'vmap') paintVlanMapping(s, body, p, d);
    else if (key === 'vproto') paintProtocolHandling(s, body, p, d);
    else if (key === 'pvlan') paintPrivateVlans(s, body, p, d);
    else if (key === 'tvgroups') paintTvGroups(s, body, p, d);
    else if (key === 'tvaccess') paintTvAccess(s, body, p, d);
    else if (key === 'cpevlan') paintCpeVlans(s, body, p, d);
    else if (key === 'tvcustomer') paintTvCustomer(s, body, p, d);
  }

  // ---- VLAN Translation ----

  function paintVlanMapping(s, body, p, d) {
    const m = d.mapping || {};
    const rows = (m.oneToOne || []).map((r) => ({ type: 'One to One', ...r })).concat((m.tunnel || []).map((r) => ({ type: 'Tunnel Mapping', ...r })));
    if (gateMoved(s, p, 'vmap', [m.max > 0, rows.length > 0])) return;
    if (s._ktReconcile) return;
    if (!(m.max > 0)) {
      body.appendChild(el('div', 'empty-state', 'The switch has no hardware room for VLAN mapping: Maximum VLAN Mapping Entries is ' +
        (m.max == null ? 'not reported' : m.max) + (m.maxAfterReset > 0 ? ' (' + m.maxAfterReset + ' after the next reboot)' : '') +
        '. VLAN Mapping also cannot be on while IPv4 or IPv6 routing is.'));
      return;
    }
    if (!rows.length) { body.appendChild(el('div', 'empty-state', 'No VLAN mapping yet.')); return; }
    mountInto(body, s, p, 'vmap:rows', ['Interface', 'Mapping Type', 'Source VLAN', 'Translated VLAN'], rows.map((r) => ({
      key: r.type + ':' + r.ifIndex + ':' + r.source,
      cells: [{ v: portNameOf(s, r.ifIndex) }, { v: r.type }, { v: String(r.source) }, { v: String(r.translated) }]
    })));
  }

  function paintProtocolHandling(s, body, p, d) {
    const m = d.mapping || {};
    mountSettings(body, s, p, 'vproto:cos', [
      settingRow('cos', 'Default Tunneling CoS', 'The class of service put in the outer VLAN tag of Layer 2 protocol frames sent through a tunnel. 0 to 7; the default is 5.',
        m.cos == null ? { v: 'Not reported' } : {
          cellNode: actGroup([el('span', 'set-value', String(m.cos)),
            actBtn('Change', () => openTabbedPopout(s, 'Default Tunneling CoS', [{ label: 'Setting', fill: (pane) => {
              const sec = formSection('Default Tunneling CoS');
              const box = numberBox(m.cos, 0, 7, 'Default Tunneling CoS');
              sec.body.appendChild(field('CoS (0 - 7)', box));
              pane.appendChild(sec.sec);
              const { actions, apply } = applyActions('Set');
              apply.addEventListener('click', (e) => {
                const n = Number(box.value);
                if (!Number.isInteger(n) || n < 0 || n > 7) { toast('The CoS is 0 to 7.', 'error'); return; }
                panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/tunnel-cos', { cos: n }, 'Set the default tunneling CoS', closePopoutOf(pane));
              });
              pane.appendChild(actions);
            } }], []), null, 'Change the default tunneling CoS')]),
          sig: 'cos:' + m.cos
        })
    ]);
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub set-foot', 'Per-port protocol handling needs hardware room for VLAN mapping, which this switch has ' + (m.max > 0 ? 'for ' + nOf(m.max, 'entry', 'entries') : 'none of') + '.'));
  }

  // ---- Private VLAN Settings ----

  function paintPrivateVlans(s, body, p, d) {
    const list = ((d.private || {}).vlans) || [];
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, 'Add private VLAN',
        [{ label: 'Private VLAN', fill: (pane, close) => buildPrivateVlanForm(s, d, null, pane, close) }], []), 'Add a private VLAN'));
      body.appendChild(el('div', 'card-sub', 'Ports join a private VLAN on the Port VLAN Membership page: Private VLAN - Host for the isolated and community VLANs, Private VLAN - Promiscuous for the primary.'));
    }
    if (gateMoved(s, p, 'pvlan', [list.length > 0])) return;
    if (!list.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No private VLANs yet. Add one to keep ports of the same VLAN apart.'));
      return;
    }
    mountInto(body, s, p, 'pvlan:rows', ['Primary VLAN ID', 'Isolated VLAN ID', 'Community VLAN Range', ''], list.map((v) => ({
      key: String(v.primary),
      cells: [{ v: String(v.primary) }, { v: v.isolated ? String(v.isolated) : 'None' }, { v: vlanRangeText(v.shared) || 'None' },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Change private VLAN ' + v.primary,
            [{ label: 'Private VLAN', fill: (pane, close) => buildPrivateVlanForm(s, d, v, pane, close) }], []), null, 'Change this private VLAN'),
          actBtnConfirm('Delete', (e) => panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/private/remove', { primary: v.primary }, 'Delete'), 'danger',
            'Delete this private VLAN (the VLANs stay)', { confirmText: 'Tap again to delete' })]), sig: 'acts:' + v.isolated + ':' + v.shared.join(',') }]
    })));
  }

  // The Add (and Edit) form: Primary VLAN ID, Isolated VLAN ID and the
  // community VLANs. The VLAN that carries this app's connection is left
  // out: making it private could cut the app off from the switch.
  function buildPrivateVlanForm(s, d, v, pane, close) {
    const sec = formSection('Private VLAN');
    pane.appendChild(sec.sec);
    const mgmt = typeof managementVlan === 'function' ? managementVlan(s) : null;
    // VLANs already in another private VLAN are not offered either.
    const used = [];
    for (const o of ((d.private || {}).vlans) || []) {
      if (v && o.primary === v.primary) continue;
      used.push(o.primary);
      if (o.isolated) used.push(o.isolated);
      used.push(...(o.shared || []));
    }
    const skip = [1].concat(mgmt != null ? [mgmt] : [], used);
    const prim = selectInput(vlanChoices(d, null, skip), v ? String(v.primary) : '');
    const iso = selectInput(vlanChoices(d, { label: 'None', value: '' }, skip), v && v.isolated ? String(v.isolated) : '');
    const comm = textInput(v ? vlanRangeText(v.shared) : '', '3003,3005-3007'); comm.setAttribute('aria-label', 'Community VLANs'); comm.size = 20;
    if (v) prim.disabled = true;
    sec.body.appendChild(field('Primary VLAN ID', prim));
    sec.body.appendChild(field('Isolated VLAN ID', iso));
    sec.body.appendChild(field('Community VLANs (such as 3003,3005-3007)', comm));
    if (mgmt != null) sec.body.appendChild(el('div', 'card-sub', 'VLAN ' + mgmt + ' is not offered: it carries this app’s connection to the switch.'));
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      if (!prim.value) { toast('Pick the primary VLAN. Add a VLAN on the VLAN Settings page first if there is none.', 'error'); return; }
      if (!/^\s*(\d+(\s*-\s*\d+)?\s*(,\s*\d+(\s*-\s*\d+)?\s*)*)?$/.test(comm.value)) { toast('Enter the community VLANs as a list, such as 3003,3005-3007.', 'error'); return; }
      panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/private',
        { primary: Number(prim.value), isolated: iso.value ? Number(iso.value) : null, shared: comm.value.trim() }, 'Apply', () => { if (close) close(); });
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }

  // ---- Access Port Multicast TV VLAN ----

  function paintTvGroups(s, body, p, d) {
    const groups = ((d.tv || {}).groups) || [];
    const have = new Set(d.vlans || []);
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, 'Map multicast groups to a VLAN',
        [{ label: 'Multicast Group to VLAN', fill: (pane, close) => buildTvGroupForm(s, d, pane, close) }], []), 'Map a range of multicast groups to a multicast TV VLAN'));
      body.appendChild(el('div', 'card-sub', 'Access ports that join the multicast TV VLAN receive these groups without being members of the VLAN.'));
    }
    if (gateMoved(s, p, 'tvgroups', [groups.length > 0])) return;
    if (!groups.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No multicast groups are mapped to a VLAN yet.'));
      return;
    }
    mountInto(body, s, p, 'tvgroups:rows', ['Multicast TV VLAN', 'Multicast Group Start', 'Group End', 'Group Size', ''], groups.map((g) => ({
      key: g.vlan + ':' + g.start,
      cells: [{ v: have.has(g.vlan) ? String(g.vlan) : g.vlan + ' *', title: have.has(g.vlan) ? '' : 'Inactive: there is no VLAN ' + g.vlan + ' on the switch' },
        { v: g.start, mono: true }, { v: g.end, mono: true }, { v: String(g.size) },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/tv-group/remove', { vlan: g.vlan, start: g.start }, 'Delete'), 'danger',
          'Delete this group range', { confirmText: 'Tap again to delete' })]), sig: 'rm' }]
    })));
    if (!s._ktReconcile && groups.some((g) => !have.has(g.vlan))) body.appendChild(el('div', 'card-sub set-foot', 'An * marks a group whose multicast TV VLAN is not on the switch. Add the VLAN on the VLAN Settings page.'));
  }

  function buildTvGroupForm(s, d, pane, close) {
    const sec = formSection('Multicast Group to VLAN');
    pane.appendChild(sec.sec);
    const vlan = selectInput(vlanChoices(d), String((d.vlans || [1])[0]));
    const start = textInput('', '239.255.0.1'); start.setAttribute('aria-label', 'Multicast group start'); start.size = 16;
    const how = selectInput([{ label: 'By group size', value: 'size' }, { label: 'By range', value: 'end' }], 'size');
    const size = numberBox(1, 1, 268435456, 'Group size');
    const end = textInput('', '239.255.0.4'); end.setAttribute('aria-label', 'Multicast group end'); end.size = 16;
    sec.body.appendChild(field('Multicast TV VLAN', vlan));
    sec.body.appendChild(field('Multicast Group Start', start));
    sec.body.appendChild(field('Group Definition', how));
    const sizeField = sec.body.appendChild(field('Group size (1 - 268435456)', size));
    const endField = sec.body.appendChild(field('Group End', end));
    const sync = () => { sizeField.hidden = how.value !== 'size'; endField.hidden = how.value !== 'end'; };
    sync();
    how.addEventListener('change', sync);
    const mcast = (a) => isIpv4(a) && Number(a.split('.')[0]) >= 224 && Number(a.split('.')[0]) <= 239;
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      const b = { vlan: Number(vlan.value), start: start.value.trim() };
      if (!mcast(b.start)) { toast('The group start is a multicast address, 224.0.0.0 to 239.255.255.255.', 'error'); return; }
      if (how.value === 'size') {
        const n = Number(size.value);
        if (!Number.isInteger(n) || n < 1 || n > 268435456) { toast('The group size is 1 to 268435456.', 'error'); return; }
        b.size = n;
      } else {
        if (!mcast(end.value.trim())) { toast('The group end is a multicast address.', 'error'); return; }
        b.end = end.value.trim();
      }
      panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/tv-group/add', b, 'Apply', () => { if (close) close(); });
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }

  // Each access port with the multicast TV VLAN it receives.
  function paintTvAccess(s, body, p, d) {
    const ports = (((d.tv || {}).ports) || []).filter((x) => x.mode === 11);
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'An access port can receive one multicast TV VLAN, as well as its own VLAN. The groups each VLAN carries are on the Multicast Group to VLAN page.'));
    if (gateMoved(s, p, 'tvaccess', [ports.length > 0])) return;
    if (!ports.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No port is an access port. Set a port’s mode to Access on the Port VLAN Membership page.'));
      return;
    }
    mountInto(body, s, p, 'tvaccess:rows', ['Interface', 'Multicast TV VLAN', ''], ports.map((x) => ({
      key: String(x.ifIndex),
      cells: [{ v: portNameOf(s, x.ifIndex) }, { v: x.tvVlan ? String(x.tvVlan) : 'None' },
        { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'Multicast TV VLAN of ' + portNameOf(s, x.ifIndex),
          [{ label: 'Port Multicast VLAN Membership', fill: (pane, close) => {
            const sec = formSection('Port Multicast VLAN Membership');
            pane.appendChild(sec.sec);
            const v = selectInput(vlanChoices(d, { label: 'None', value: '0' }), String(x.tvVlan || 0));
            sec.body.appendChild(field('Multicast TV VLAN', v));
            const { actions, apply, msg } = applyActions('Apply');
            apply.addEventListener('click', (e) => panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/tv-access',
              { ifIndex: x.ifIndex, vlan: Number(v.value) }, 'Apply', () => { if (close) close(); }));
            sec.body.appendChild(actions);
            sec.body.appendChild(msg);
          } }], []), null, 'Change the multicast TV VLAN of this port')]), sig: 'edit:' + x.tvVlan }]
    })));
  }

  // ---- Customer Port Multicast TV VLAN ----

  function paintCpeVlans(s, body, p, d) {
    const rows = ((d.tv || {}).cpe) || [];
    const have = new Set(d.vlans || []);
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, 'Map a CPE VLAN to a VLAN',
        [{ label: 'CPE VLAN to VLAN', fill: (pane, close) => {
          const sec = formSection('CPE VLAN to VLAN');
          pane.appendChild(sec.sec);
          const cpe = numberBox('', 1, 4094, 'CPE VLAN');
          const vlan = selectInput(vlanChoices(d), String((d.vlans || [1])[0]));
          sec.body.appendChild(field('CPE VLAN (1 - 4094)', cpe));
          sec.body.appendChild(field('Multicast TV VLAN', vlan));
          const { actions, apply, msg } = applyActions('Apply');
          apply.addEventListener('click', (e) => {
            const n = Number(cpe.value);
            if (!Number.isInteger(n) || n < 1 || n > 4094) { toast('The CPE VLAN is 1 to 4094.', 'error'); return; }
            panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/cpe/add', { cpe: n, vlan: Number(vlan.value) }, 'Apply', () => { if (close) close(); });
          });
          sec.body.appendChild(actions);
          sec.body.appendChild(msg);
        } }], []), 'Map a CPE VLAN to a multicast TV VLAN'));
      body.appendChild(el('div', 'card-sub', 'Multicast joins that a customer port receives tagged with the CPE VLAN are answered from the multicast TV VLAN.'));
    }
    if (gateMoved(s, p, 'cpevlan', [rows.length > 0])) return;
    if (!rows.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No CPE VLAN is mapped yet.'));
      return;
    }
    mountInto(body, s, p, 'cpevlan:rows', ['CPE VLAN', 'Multicast TV VLAN', ''], rows.map((r) => ({
      key: String(r.cpe),
      cells: [{ v: String(r.cpe) }, { v: have.has(r.vlan) ? String(r.vlan) : r.vlan + ' *' },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/cpe/remove', { cpe: r.cpe }, 'Delete'), 'danger',
          'Delete this mapping', { confirmText: 'Tap again to delete' })]), sig: 'rm:' + r.vlan }]
    })));
    if (!s._ktReconcile && rows.some((r) => !have.has(r.vlan))) body.appendChild(el('div', 'card-sub set-foot', 'An * marks a multicast TV VLAN that is not on the switch. Add the VLAN on the VLAN Settings page.'));
  }

  // Each customer port with the multicast TV VLANs it receives.
  function paintTvCustomer(s, body, p, d) {
    const ports = (((d.tv || {}).ports) || []).filter((x) => x.mode === 15);
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'A customer port can receive several multicast TV VLANs. Which CPE VLAN maps to which is on the CPE VLAN to VLAN page.'));
    if (gateMoved(s, p, 'tvcustomer', [ports.length > 0])) return;
    if (!ports.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No port is in customer mode. A port joins here once its mode is Customer on the switch.'));
      return;
    }
    mountInto(body, s, p, 'tvcustomer:rows', ['Interface', 'Multicast TV VLANs', ''], ports.map((x) => ({
      key: String(x.ifIndex),
      cells: [{ v: portNameOf(s, x.ifIndex) }, { v: vlanRangeText(x.tvVlans) || 'None' },
        { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'Multicast TV VLANs of ' + portNameOf(s, x.ifIndex),
          [{ label: 'Port Multicast VLAN Membership', fill: (pane, close) => {
            const sec = formSection('Port Multicast VLAN Membership');
            pane.appendChild(sec.sec);
            const v = textInput(vlanRangeText(x.tvVlans), '10,20-22'); v.setAttribute('aria-label', 'Multicast TV VLANs'); v.size = 20;
            sec.body.appendChild(field('Multicast TV VLANs (such as 10,20-22; empty for none)', v));
            const { actions, apply, msg } = applyActions('Apply');
            apply.addEventListener('click', (e) => panelWrite('vlanmore', e.currentTarget, s, '/api/vlan-more/tv-customer',
              { ifIndex: x.ifIndex, vlans: v.value.trim() }, 'Apply', () => { if (close) close(); }));
            sec.body.appendChild(actions);
            sec.body.appendChild(msg);
          } }], []), null, 'Change the multicast TV VLANs of this port')]), sig: 'edit:' + (x.tvVlans || []).join(',') }]
    })));
  }
