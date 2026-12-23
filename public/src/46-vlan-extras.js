  // =================================================================
  // 46-vlan-extras.js: the switch's VLAN Management pages GVRP Settings and
  // VLAN Groups (MAC-Based, Subnet-Based and Protocol-Based Groups, and each
  // kind's Groups to VLAN). All draw from the `vlanextras` reader
  // (/api/vlan-extras/status) and write through /api/vlan-extras/*
  // (go/internal/reads/vlanextras_write.go).
  // =================================================================

  // The six VLAN Groups pages, by card key: the group kind, whether the page
  // is the groups or their mapping to VLANs, and the switch's names.
  const VLAN_GROUP_PAGES = {
    vgmac: { kind: 'mac', page: 'MAC-Based Groups', table: 'MAC-Based Group Table', add: 'Add MAC-based group' },
    vgmacmap: { kind: 'mac', map: true, page: 'MAC-Based Groups to VLAN', table: 'Mapping Group to VLAN Table', add: 'Map a MAC-based group to a VLAN', groups: 'vgmac' },
    vgsub: { kind: 'subnet', page: 'Subnet-Based Groups', table: 'Subnet-Based Group Table', add: 'Add subnet-based group' },
    vgsubmap: { kind: 'subnet', map: true, page: 'Subnet-Based Groups to VLAN', table: 'Mapping Group to VLAN Table', add: 'Map a subnet-based group to a VLAN', groups: 'vgsub' },
    vgproto: { kind: 'protocol', page: 'Protocol-Based Groups', table: 'Protocol-Based Group Table', add: 'Add protocol-based group' },
    vgprotomap: { kind: 'protocol', map: true, page: 'Protocol-Based Groups to VLAN', table: 'Mapping Group to VLAN Table', add: 'Map a protocol-based group to a VLAN', groups: 'vgproto' }
  };
  // Every page draws from the one reader (a write there repaints them all).
  for (const k of ['gvrp'].concat(Object.keys(VLAN_GROUP_PAGES))) { SHARES_READER[k] = ['vlanextras']; KEYED_PANELS.add(k); }

  // What each kind of group matches, for the empty state and the page.
  const VLAN_GROUP_WHAT = {
    mac: 'Untagged frames from these MAC addresses go to the VLAN their group is mapped to on the port they arrive on.',
    subnet: 'Untagged IPv4 frames from these subnets go to the VLAN their group is mapped to on the port they arrive on.',
    protocol: 'Untagged frames of these protocols go to the VLAN their group is mapped to on the port they arrive on.'
  };

  // The switch's encapsulations and its Ethernet types, in its order.
  const VG_FRAMES = [['ethernet', 'Ethernet V2'], ['rfc1042', 'LLC-SNAP (rfc1042)'], ['llc', 'LLC']];
  const VG_ETHER_TYPES = [['0800', 'IP'], ['8137', 'IPX'], ['86dd', 'IPv6'], ['0806', 'ARP']];
  const vgFrameWords = (f) => { const x = VG_FRAMES.find((v) => v[0] === f); return x ? x[1] : f; };

  function vlanExtrasReady(s, body, p, what) {
    if (!s._ktReconcile) clear(body);
    return readerReady(s, body, p, 'vlanextras', what);
  }

  // The interfaces a setting can go on: ports, then LAGs.
  function vgInterfaces(s) {
    return portLagIfxs(s).map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  // ---- GVRP Settings ----

  function paintGvrpPanel(s, body, p) {
    const d = vlanExtrasReady(s, body, p, 'the GVRP settings');
    if (!d) return;
    const g = d.gvrp || {};
    const ports = g.ports || [];
    mountSettings(body, s, p, 'gvrp:global', [
      settingRow('on', 'GVRP Global Status', 'Lets the switch learn and announce VLANs with neighbouring switches over GVRP.',
        toggleCell(g.on, (btn) => panelWrite('vlanextras', btn, s, '/api/vlan-extras/gvrp', { on: !g.on }, g.on ? 'On' : 'Off'),
          { label: 'GVRP Global Status', danger: true, confirmText: 'Tap again to turn GVRP off', explain: 'VLANs learned over GVRP are dropped.' }))
    ]);
    // Hidden until on (A5): the per-port settings do nothing while GVRP is off.
    const on = g.on === true;
    const gvrpPorts = ports.filter((x) => x.gvrp).length;
    const kept = on || !gvrpPorts ? [] : [nOf(gvrpPorts, 'port with GVRP on', 'ports with GVRP on')];
    if (gateMoved(s, p, 'gvrp', [on, kept])) return;
    if (!on) {
      if (!s._ktReconcile) body.appendChild(offNote('Turn on GVRP Global Status to set GVRP on each port', kept));
      return;
    }
    if (!s._ktReconcile) body.appendChild(subHead('GVRP Setting Table', 'Dynamic VLAN Creation lets a port add VLANs it learns; GVRP Registration lets it join them.').node);
    const row = (x) => ({ key: 'gv:' + x.ifIndex, cells: [{ v: portNameOf(s, x.ifIndex) }, { v: onWord(x.gvrp) }, { v: onWord(x.dynamicCreation) }, { v: onWord(x.registration) },
      { cellNode: actGroup([actBtn('Edit', () => openGvrpPorts(s, [x]), '', 'Edit ' + portNameOf(s, x.ifIndex))]), sig: 'e' }] });
    mountInto(body, s, p, 'gvrp:ports', ['Interface', 'GVRP State', 'Dynamic VLAN Creation', 'GVRP Registration', ''], ports.map(row),
      { editMany: (keys) => openGvrpPorts(s, ports.filter((x) => keys.includes('gv:' + x.ifIndex))) });
  }

  /** The Edit window of the GVRP Setting Table, for one interface or several. */
  function openGvrpPorts(s, xs) {
    const one = xs.length === 1;
    const f = [['gvrp', 'GVRP State'], ['dynamicCreation', 'Dynamic VLAN Creation'], ['registration', 'GVRP Registration']].map(([key, label]) => {
      if (one) { const b = enableBox(xs[0][key], label); return { key, label, node: b.node, on: b.on }; }
      const c = choicePick([{ label: 'Leave as it is', value: '' }, { label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }], '', label);
      return { key, label, node: c.node, on: () => (c.value() === '' ? null : c.value() === '1') };
    });
    fieldsDialog(s, 'Edit GVRP Setting', [!one && ['Interfaces', el('span', 'mono', xs.map((x) => portNameOf(s, x.ifIndex)).join(', '))],
      ...f.map((x) => [x.label, x.node])], (btn) => {
      const steps = [];
      for (const x of xs) {
        const set = {};
        for (const k of f) if (k.on() != null && k.on() !== !!x[k.key]) set[k.key] = k.on();
        if (Object.keys(set).length) steps.push(['/api/vlan-extras/gvrp-port', { ifIndex: x.ifIndex, set }]);
      }
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('vlanextras', btn, s, steps, 'Edit GVRP Setting');
    });
  }

  // ---- VLAN Groups ----

  function paintVlanGroupPanel(s, body, p, key) {
    const def = VLAN_GROUP_PAGES[key];
    const d = vlanExtrasReady(s, body, p, 'the VLAN groups');
    if (!d) return;
    const groups = ((d.groups || {})[def.kind]) || [];
    const maps = ((d.mappings || {})[def.kind]) || [];
    if (def.map) { paintVlanGroupMaps(s, body, p, key, def, groups, maps); return; }
    if (!s._ktReconcile) {
      setHeadActions(p, headBtn('+ Add', () => openTabbedPopout(s, def.add,
        [{ label: def.page, fill: (pane, close) => buildVlanGroupForm(s, def, pane, close) }], []), 'Add a row to the ' + def.table));
      body.appendChild(el('div', 'card-sub', VLAN_GROUP_WHAT[def.kind]));
    }
    if (gateMoved(s, p, key, [groups.length > 0])) return;
    if (!groups.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'empty-state', 'No groups yet. Add one, then map it to a VLAN on a port on the ' + def.page + ' to VLAN page.'));
      return;
    }
    const cols = def.kind === 'mac' ? ['MAC Address', 'Prefix Mask', 'Group ID', '']
      : def.kind === 'subnet' ? ['IP Address', 'Prefix Mask', 'Group ID', ''] : ['Encapsulation', 'Protocol value (Hex)', 'Group ID', ''];
    mountInto(body, s, p, key + ':rows', cols, groups.map((g) => {
      const id = def.kind === 'mac' ? { kind: 'mac', mac: g.mac, mask: g.mask }
        : def.kind === 'subnet' ? { kind: 'subnet', ip: g.ip, prefix: g.prefix } : { kind: 'protocol', frame: g.frame, value: g.value };
      const cells = def.kind === 'mac' ? [{ v: g.mac, mono: true }, { v: g.mask === 48 ? 'Host (48)' : String(g.mask) }]
        : def.kind === 'subnet' ? [{ v: g.ip, mono: true }, { v: String(g.prefix) }]
        : [{ v: vgFrameWords(g.frame) }, { v: '0x' + g.value, mono: true }];
      cells.push({ v: String(g.group) });
      cells.push({ cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('vlanextras', e.currentTarget, s, '/api/vlan-extras/group/remove', id, 'Delete'), 'danger',
        'Delete this group row', { confirmText: 'Tap again to delete' })]), sig: 'rm' });
      return { key: Object.values(id).join(':'), cells };
    }));
  }

  function paintVlanGroupMaps(s, body, p, key, def, groups, maps) {
    const ids = [...new Set(groups.map((g) => g.group))].sort((a, b) => a - b);
    if (gateMoved(s, p, key, [ids.length > 0, maps.length > 0])) return;
    if (!s._ktReconcile) {
      setHeadActions(p, ids.length ? headBtn('+ Add', () => openTabbedPopout(s, def.add,
        [{ label: def.page, fill: (pane, close) => buildVlanGroupMapForm(s, def, ids, null, pane, close) }], []), 'Map a group to a VLAN on a port') : []);
      body.appendChild(el('div', 'card-sub', VLAN_GROUP_WHAT[def.kind]));
    }
    if (!maps.length) {
      if (!s._ktReconcile) {
        body.appendChild(el('div', 'empty-state', ids.length ? 'No group is mapped to a VLAN yet. Add a mapping to use the groups on a port.'
          : 'There are no groups to map yet. Add one on the ' + VLAN_GROUP_PAGES[def.groups].page + ' page first.'));
      }
      return;
    }
    mountInto(body, s, p, key + ':rows', ['Interface', 'Group ID', 'VLAN ID', ''], maps.map((m) => {
      const id = { kind: def.kind, ifIndex: m.ifIndex, group: m.group };
      return {
        key: m.ifIndex + ':' + m.group,
        cells: [{ v: portNameOf(s, m.ifIndex) }, { v: String(m.group) }, { v: String(m.vlan) },
          { cellNode: actGroup([
            actBtn('Edit', () => openTabbedPopout(s, 'Change the VLAN of group ' + m.group + ' on ' + portNameOf(s, m.ifIndex),
              [{ label: def.page, fill: (pane, close) => buildVlanGroupMapForm(s, def, ids, m, pane, close) }], []), null, 'Change the VLAN of this mapping'),
            actBtnConfirm('Delete', (e) => panelWrite('vlanextras', e.currentTarget, s, '/api/vlan-extras/map/remove', id, 'Delete'), 'danger',
              'Delete this mapping', { confirmText: 'Tap again to delete' })]), sig: 'acts' }]
      };
    }));
  }

  // The Add form of a groups page, as the switch's Add dialog.
  function buildVlanGroupForm(s, def, pane, close) {
    const sec = formSection(def.page);
    pane.appendChild(sec.sec);
    const group = numberBox('', 1, 2147483647, 'Group ID');
    const body = { kind: def.kind };
    let check;
    if (def.kind === 'mac') {
      const mac = textInput('', '00:00:5e:00:53:00'); mac.setAttribute('aria-label', 'MAC address'); mac.size = 18;
      const maskMode = wordsInput([{ label: 'Host (48)', value: 'host' }, { label: 'Length', value: 'len' }], 'host');
      const len = numberBox('', 9, 48, 'Prefix mask length');
      sec.body.appendChild(field('MAC Address', mac));
      sec.body.appendChild(field('Prefix Mask', maskMode));
      const lenField = sec.body.appendChild(field('Length (9 - 48)', len));
      lenField.hidden = true;
      maskMode.addEventListener('change', () => { lenField.hidden = maskMode.value !== 'len'; });
      check = () => {
        if (!/^([0-9a-f]{2}[:-]?){5}[0-9a-f]{2}$/i.test(mac.value.trim())) return 'Enter a MAC address like 00:00:5e:00:53:00.';
        const n = maskMode.value === 'host' ? 48 : Number(len.value);
        if (!Number.isInteger(n) || n < 9 || n > 48) return 'The prefix mask is 9 to 48.';
        body.mac = mac.value.trim(); body.mask = n;
        return '';
      };
    } else if (def.kind === 'subnet') {
      const ip = textInput('', '192.0.2.0'); ip.setAttribute('aria-label', 'IP address'); ip.size = 16;
      const prefix = numberBox('', 1, 32, 'Prefix mask');
      sec.body.appendChild(field('IP Address', ip));
      sec.body.appendChild(field('Prefix Mask (1 - 32)', prefix));
      check = () => {
        const n = Number(prefix.value);
        if (!isIpv4(ip.value.trim())) return 'Enter an IPv4 address like 192.0.2.0.';
        if (!Number.isInteger(n) || n < 1 || n > 32) return 'The prefix mask is 1 to 32.';
        body.ip = ip.value.trim(); body.prefix = n;
        return '';
      };
    } else {
      const frame = selectInput(VG_FRAMES.map(([v, l]) => ({ label: l, value: v })), 'ethernet');
      const type = selectInput(VG_ETHER_TYPES.map(([v, l]) => ({ label: l + ' (0x' + v + ')', value: v })).concat([{ label: 'User Defined', value: 'user' }]), '0800');
      const value = textInput('', '0x0800'); value.setAttribute('aria-label', 'Protocol value'); value.size = 8;
      sec.body.appendChild(field('Encapsulation', frame));
      const typeField = sec.body.appendChild(field('Ethernet Type', type));
      const valueField = sec.body.appendChild(field('Protocol Value (0x0600 - 0xFFFF)', value));
      const sync = () => {
        typeField.hidden = frame.value !== 'ethernet';
        valueField.hidden = frame.value === 'ethernet' && type.value !== 'user';
      };
      sync();
      frame.addEventListener('change', sync);
      type.addEventListener('change', sync);
      check = () => {
        const h = (frame.value === 'ethernet' && type.value !== 'user' ? type.value : value.value.trim().replace(/^0x/i, '')).toLowerCase();
        if (!/^[0-9a-f]{4}$/.test(h)) return 'The protocol value is four hex digits, like 0x0800.';
        if (frame.value !== 'llc' && parseInt(h, 16) < 0x600) return 'The protocol value is 0x0600 to 0xFFFF.';
        body.frame = frame.value; body.value = h;
        return '';
      };
    }
    sec.body.appendChild(field('Group ID (1 - 2147483647)', group));
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      const bad = check();
      const n = Number(group.value);
      if (bad) { toast(bad, 'error'); return; }
      if (!Number.isInteger(n) || n < 1 || n > 2147483647) { toast('The group ID is 1 to 2147483647.', 'error'); return; }
      body.group = n;
      panelWrite('vlanextras', e.currentTarget, s, '/api/vlan-extras/group/add', body, 'Apply', () => { if (close) close(); });
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }

  // The Add (and Edit) form of a Groups to VLAN page: Interface, Group ID
  // and VLAN ID; Edit changes only the VLAN.
  function buildVlanGroupMapForm(s, def, ids, m, pane, close) {
    const sec = formSection(def.page);
    pane.appendChild(sec.sec);
    const ifs = vgInterfaces(s);
    const iface = selectInput(ifs, m ? String(m.ifIndex) : (ifs.length ? ifs[0].value : ''));
    const group = selectInput(ids.map((g) => ({ label: String(g), value: String(g) })), m ? String(m.group) : String(ids[0]));
    const vlan = numberBox(m ? m.vlan : 1, 1, 4094, 'VLAN ID');
    if (m) { iface.disabled = true; group.disabled = true; }
    sec.body.appendChild(field('Interface', iface));
    sec.body.appendChild(field('Group ID', group));
    sec.body.appendChild(field('VLAN ID (1 - 4094)', vlan));
    const { actions, apply, msg } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      const v = Number(vlan.value);
      if (!Number.isInteger(v) || v < 1 || v > 4094) { toast('The VLAN ID is 1 to 4094.', 'error'); return; }
      panelWrite('vlanextras', e.currentTarget, s, '/api/vlan-extras/map',
        { kind: def.kind, ifIndex: Number(iface.value), group: Number(group.value), vlan: v }, 'Apply', () => { if (close) close(); });
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }
