  // =================================================================
  // 49-asv.js: the Auto-Surveillance VLAN pages the switch's own web page
  // has (VLAN Management > Auto-Surveillance VLAN): ASV General Settings and
  // ASV Interface Settings. Two cards drawn from one server-side reader
  // (SERVER_PANELS `asv`, reads/asv.go).
  // =================================================================

  // s._asv = { data, ... }
  // data = { vlan (0 = none), cos, aging (minutes), sources: [{ key,
  //   type: 'oui' | 'mac', source, description, active, interfaces: [ifIndex] }],
  //   interfaces: [{ ifIndex, enabled, active }] }

  const ASV_TYPES = [{ value: 'oui', label: 'OUI Prefix' }, { value: 'mac', label: 'MAC Address' }];

  // A time in minutes as the switch's page takes it: days, hours, minutes.
  function asvAgingCtl(min, apply) {
    const wrap = el('span', 'set-ctl');
    const boxes = [['Days', Math.floor(min / 1440), 30], ['Hours', Math.floor((min % 1440) / 60), 23], ['Minutes', min % 60, 59]].map(([unit, v, max]) => {
      const box = numberBox(v, 0, max, 'Membership aging time, ' + unit.toLowerCase());
      box.className = 'set-num';
      wrap.appendChild(box); wrap.appendChild(el('span', 'set-unit', unit));
      return [box, v];
    });
    wrap.appendChild(el('span', 'set-hint', '(Range: 1 min - 30 days, Default: 1 day)'));
    const total = () => Number(boxes[0][0].value) * 1440 + Number(boxes[1][0].value) * 60 + Number(boxes[2][0].value);
    return staged(wrap, {
      dirty: () => total() !== min,
      send: (btn) => {
        if (!(total() >= 1 && total() <= 43200)) { toast('Enter a time from 1 minute to 30 days.', 'error'); return null; }
        return apply(total(), btn);
      },
      reset: () => { for (const [b, v] of boxes) b.value = String(v); }
    });
  }

  function paintAsvGeneralPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'asv', 'the Auto-Surveillance VLAN settings');
    if (!d) return;
    // The VLAN list: None, then the static VLANs the switch has (the MIB:
    // the VLAN must exist in the static VLAN table).
    const vids = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => n > 0).sort((a, b) => a - b);
    if (d.vlan && vids.indexOf(d.vlan) < 0) vids.push(d.vlan);
    const vlanOpts = [{ value: '0', label: 'None' }].concat(vids.map((v) => ({ value: String(v), label: vlanLabel(s, v) })));
    const set = (field, what) => (v, btn) => panelWrite('asv', btn, s, '/api/asv/settings', { [field]: Number(v) }, what);
    mountSettings(body, s, p, 'asv:gen', [
      settingRow('vlan', 'Auto Surveillance-VLAN ID', 'The VLAN cameras and recorders are put on when their traffic is seen on a port that allows it. None turns ASV off.',
        { cellNode: selectSet(vlanOpts, String(d.vlan || 0), set('vlan', 'Set the Auto Surveillance-VLAN ID'), 'Auto Surveillance-VLAN ID'), sig: 'av:' + d.vlan + ':' + vids.join(',') }),
      settingRow('cos', 'CoS', 'The priority given to surveillance traffic.',
        d.cos == null ? { v: 'Not reported' } : { cellNode: numberSet(d.cos, 0, 7, set('cos', 'Set the surveillance CoS'), 'CoS', { dflt: 5 }), sig: 'ac:' + d.cos }),
      settingRow('aging', 'Membership aging time', 'How long a port stays in the VLAN after the last surveillance device on it goes quiet.',
        d.aging == null ? { v: 'Not reported' } : { cellNode: asvAgingCtl(d.aging, set('aging', 'Set the membership aging time')), sig: 'aa:' + d.aging })
    ]);

    const list = d.sources || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Surveillance Traffic Source Table', 'Traffic from these OUI prefixes or MAC addresses is surveillance traffic. The switch holds up to 32.',
        s.target ? [headBtn('+ Add source', () => openTabbedPopout(s, 'Add surveillance traffic source', [asvSourceTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'asv:sources', ['Source Address/Prefix', 'Description', 'Active Interfaces', ''], list.map((r) => ({
      key: 'as:' + r.key,
      cells: [{ v: r.source, mono: true }, { v: r.description || '' },
        { v: (r.interfaces || []).map((x) => portNameOf(s, x)).join(', ') },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Surveillance traffic source ' + r.source, [asvSourceTab(s, r)], []), null, 'Change this source’s description'),
          actBtnConfirm('Delete', (e) => panelWrite('asv', e.currentTarget, s, '/api/asv/source/delete', { key: r.key }, 'Delete source ' + r.source), 'danger', 'Delete this source')]),
          sig: 'as:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._asvNone = el('div', 'card-sub', 'No surveillance traffic source yet.'); body.appendChild(p._asvNone); }
    if (p._asvNone) p._asvNone.hidden = list.length > 0;
  }

  // The source form: a new source's type, address and description, or an
  // existing one's description alone.
  function asvSourceTab(s, row) {
    return { label: 'Surveillance Traffic Source', fill: (pane) => {
      const sec = formSection(row ? 'Source ' + row.source : 'New source');
      const type = radioPick(ASV_TYPES, row ? row.type : 'oui', 'Source Type');
      sec.body.appendChild(field('Source Type', type.node));
      const src = textInput(row ? row.source : '', '00:11:aa');
      src.setAttribute('aria-label', 'Source'); src.size = 20;
      const srcField = field('Source', src);
      sec.body.appendChild(srcField);
      const hint = el('div', 'card-sub', '');
      sec.body.appendChild(hint);
      type.onChange((t) => {
        src.placeholder = t === 'mac' ? '00:11:aa:01:02:03' : '00:11:aa';
        hint.textContent = t === 'mac' ? 'A whole MAC address, 6 bytes.' : 'The first 3 bytes of a MAC address, the maker’s OUI.';
      });
      if (row) { type.node.querySelectorAll('input').forEach((i) => { i.disabled = true; }); src.disabled = true; }
      const desc = textInput(row ? row.description : '', 'optional');
      desc.maxLength = 32; desc.setAttribute('aria-label', 'Description');
      sec.body.appendChild(field('Description', desc));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Add source');
      apply.addEventListener('click', (e) => {
        if (row) {
          panelWrite('asv', e.currentTarget, s, '/api/asv/source/change', { key: row.key, description: desc.value.trim() }, 'Change the description', closePopoutOf(pane));
          return;
        }
        panelWrite('asv', e.currentTarget, s, '/api/asv/source', { type: type.value(), source: src.value.trim(), description: desc.value.trim() },
          'Add a surveillance traffic source', closePopoutOf(pane));
      });
      pane.appendChild(actions);
    } };
  }

  function asvInterfaceTab(s, row, name) {
    return { label: 'ASV Interface Settings', fill: (pane) => {
      const sec = formSection(name);
      const on = checkPick([{ value: 'on', label: 'Enable' }], row.enabled ? ['on'] : [], 'Auto Surveillance VLAN Membership');
      sec.body.appendChild(field('Auto Surveillance VLAN Membership', on.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const want = on.values().length > 0;
        if (want === !!row.enabled) { closePopoutOf(pane)(); return; }
        panelWrite('asv', e.currentTarget, s, '/api/asv/interface', { ifIndex: row.ifIndex, enabled: want }, 'Change ASV membership on ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'An enabled port joins the Auto Surveillance VLAN when traffic from a listed source arrives on it.'));
    } };
  }

  function paintAsvInterfacePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'asv', 'the ASV interface settings');
    if (!d) return;
    if (!s._ktReconcile && !d.vlan) body.appendChild(el('div', 'card-sub', 'No Auto Surveillance VLAN is set (ASV General Settings), so no port joins one yet.'));
    const yes = (v) => (v ? 'Enabled' : 'Disabled');
    mountInto(body, s, p, 'asv:if', ['Interface', 'Administrative membership', 'Operational membership', ''], (d.interfaces || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      return {
        key: 'ai:' + r.ifIndex,
        cells: [{ v: name }, { pill: r.enabled ? 'ok' : 'idle', v: yes(r.enabled) }, { v: yes(r.active) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · ASV', [asvInterfaceTab(s, r, name)], []), null, 'Change ASV membership on ' + name)]),
            sig: 'ai:' + JSON.stringify([r.enabled, r.active]) }]
      };
    }), { editMany: (keys) => {
      const rows = rowsOf(d.interfaces, keys, (r) => 'ai:' + r.ifIndex);
      editSeveral(s, 'asv', 'Edit ASV Interface Settings', 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), [{ id: 'enabled', label: 'Auto Surveillance VLAN Membership', opts: ON_OFF }],
        (want) => rows.filter((r) => 'enabled' in onOffDiff(r, want, ['enabled'])).map((r) => ['/api/asv/interface', { ifIndex: r.ifIndex, enabled: want.enabled === '1' }]));
    } });
  }
