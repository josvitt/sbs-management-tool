  // =================================================================
  // 47-mstp.js: Spanning Tree > MSTP, the pages the switch's own web page
  // has, now in the app too: MSTP Properties, MSTP Instance Settings,
  // MSTP Interface Settings and VLAN to MSTP Instance. Four cards drawn from
  // the spanning tree reader (SERVER_PANELS `stpsettings`, reads/mstp.go).
  // =================================================================

  // s._stpSet.data.mstp = { name, revision, maxHops, istMaster, remainingHops,
  //   instances: [{ id, internal, vlans: '10-11', priority, designatedRoot,
  //   rootCost, rootPort, remainingHops, ports: [{ port, ifIndex, priority,
  //   state, pathCost, adminCost, role, designatedBridge, designatedPort,
  //   designatedCost, forwardTransitions }] }] }

  const MSTP_STATE_WORDS = { disabled: 'Disabled', blocking: 'Blocking', listening: 'Listening', learning: 'Learning', forwarding: 'Forwarding', broken: 'Broken' };
  const MSTP_ROLE_WORDS = { unknown: 'Unknown', disabled: 'Disabled', alternate: 'Alternate', backup: 'Backup', root: 'Root', designated: 'Designated', master: 'Master' };

  // The MSTP data, or null after saying why there is none.
  function mstpReady(s, body, p, what) {
    const d = readerReady(s, body, p, 'stpsettings', what);
    if (!d) return null;
    if (!d.mstp) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch does not report MSTP.')); return null; }
    return d;
  }

  // A line under the heading while the switch runs another mode: the settings
  // are kept, and take effect when the mode is MSTP.
  function mstpModeNote(s, body, p, d) {
    if (s._ktReconcile) { if (p._mstpNote) p._mstpNote.hidden = d.mode === 'mstp'; return; }
    const note = el('div', 'card-sub', 'The switch runs ' + (STP_MODE_WORDS[d.mode] || d.mode || 'another mode') +
      '. These settings are kept and take effect when the spanning tree mode is MSTP. ');
    note.appendChild(openPageLink(s, 'stp'));
    note.hidden = d.mode === 'mstp';
    p._mstpNote = note;
    body.appendChild(note);
  }

  function paintMstpPropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = mstpReady(s, body, p, 'the MSTP properties');
    if (!d) return;
    mstpModeNote(s, body, p, d);
    const m = d.mstp;
    const set = (key, label) => (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/mstp', { [key]: v }, 'Set the ' + label);
    mountSettings(body, s, p, 'mstp:props', [
      settingRow('name', 'Region Name', 'The MST region this switch belongs to.',
        { cellNode: textSet(m.name || '', (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/mstp', { name: v.trim() }, 'Set the region name'), 'Region Name', { max: 32 }), sig: 'name:' + m.name }),
      settingRow('revision', 'Revision', 'The region\u2019s revision number. Every switch in the region needs the same one.',
        m.revision == null ? { v: 'Not reported' } : { cellNode: numberSet(m.revision, 0, 65535, set('revision', 'revision'), 'Revision', { dflt: 0 }), sig: 'rev:' + m.revision }),
      settingRow('hops', 'Max Hops', 'How many switches the region’s BPDUs cross before they are dropped.',
        m.maxHops == null ? { v: 'Not reported' } : { cellNode: numberSet(m.maxHops, 1, 40, set('maxHops', 'max hops'), 'Max hops', { dflt: 20 }), sig: 'hops:' + m.maxHops }),
      settingRow('master', 'IST Master', 'The bridge the region’s internal spanning tree is rooted at.', { v: m.istMaster || 'Not reported', mono: true })
    ]);
  }

  // The VLANs to instance form: a new instance and its VLANs, or an
  // instance's VLANs changed (the ones added go in, the ones left out go
  // back to the CIST).
  function mstpVlanTab(s, inst) {
    return { label: 'VLAN to MSTP Instance', fill: (pane) => {
      const sec = formSection(inst ? 'MSTP instance ' + inst.id : 'New mapping');
      const id = el('input'); id.type = 'number'; id.min = '1'; id.max = '4094'; id.step = '1'; id.className = 'set-num';
      id.value = inst ? String(inst.id) : '1';
      if (inst) id.disabled = true;
      sec.body.appendChild(field('MSTP Instance ID (1 to 4094)', id));
      const vlans = textInput(inst ? inst.vlans : '', '10,20-30'); vlans.size = 30;
      sec.body.appendChild(field('VLANs (for example 1,3,5-10)', vlans));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(inst ? 'Set VLANs' : 'Add');
      apply.addEventListener('click', (e) => {
        const want = vlanListOf(vlans.value);
        if (!want) { toast('The VLANs must be a list like 1,3,5-10, each from 1 to 4094.', 'error'); return; }
        const have = inst ? vlanListOf(inst.vlans) || [] : [];
        const add = want.filter((v) => have.indexOf(v) < 0);
        const drop = have.filter((v) => want.indexOf(v) < 0);
        const steps = [];
        if (add.length) steps.push(['/api/stp/mstp/vlans', { instance: Number(id.value), vlans: vlanRangesOf(add) }]);
        if (drop.length) steps.push(['/api/stp/mstp/vlans/remove', { instance: Number(id.value), vlans: vlanRangesOf(drop) }]);
        if (!steps.length) { closePopoutOf(pane)(); return; }
        panelWriteAll('stpsettings', e.currentTarget, s, steps, inst ? 'Set the VLANs of instance ' + inst.id : 'Add the mapping', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A VLAN is in one instance at a time. A VLAN left out goes back to the CIST (instance 0); an instance left with no VLAN is deleted.'));
    } };
  }

  // "1,3,5-10" as VLAN IDs, or null when it is not such a list.
  function vlanListOf(text) {
    const out = [];
    for (const part of String(text || '').replace(/\s+/g, '').split(',')) {
      if (!part) continue;
      const m = /^(\d+)(?:-(\d+))?$/.exec(part);
      if (!m) return null;
      const a = Number(m[1]), b = m[2] ? Number(m[2]) : a;
      if (a < 1 || b > 4094 || a > b) return null;
      for (let v = a; v <= b; v++) if (out.indexOf(v) < 0) out.push(v);
    }
    return out.length ? out.sort((x, y) => x - y) : null;
  }
  function vlanRangesOf(list) {
    const v = list.slice().sort((x, y) => x - y), parts = [];
    for (let i = 0; i < v.length;) {
      let j = i;
      while (j + 1 < v.length && v[j + 1] === v[j] + 1) j++;
      parts.push(j === i ? String(v[i]) : v[i] + '-' + v[j]);
      i = j + 1;
    }
    return parts.join(',');
  }

  function paintMstpVlanPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = mstpReady(s, body, p, 'the VLAN to MSTP instance mapping');
    if (!d) return;
    mstpModeNote(s, body, p, d);
    const list = d.mstp.instances || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('VLAN to MSTP Instance Table', '', s.target ? [headBtn('+ Add mapping', () => openTabbedPopout(s, 'Add VLANs to an MSTP instance', [mstpVlanTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'mstp:vlans', ['MSTP Instance ID', 'VLANs', ''], list.map((x) => ({
      key: 'mv:' + x.id,
      cells: [{ v: String(x.id) }, { v: x.vlans || 'None', mono: true },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'MSTP instance ' + x.id, [mstpVlanTab(s, x)], []), null, 'Change the VLANs of this instance'),
          actBtnConfirm('Delete', (e) => panelWrite('stpsettings', e.currentTarget, s, '/api/stp/mstp/vlans/remove', { instance: x.id }, 'Delete MSTP instance ' + x.id),
            'danger', 'Delete this instance', { explain: 'Its VLANs go back to the CIST (instance 0).' })]), sig: 'mv:' + x.id + ':' + x.vlans }]
    })));
    if (!s._ktReconcile) { p._mvNone = el('div', 'card-sub', 'No VLAN is mapped to an instance: every VLAN is in the CIST (instance 0).'); body.appendChild(p._mvNone); }
    if (p._mvNone) p._mvNone.hidden = list.length > 0;
  }

  function mstpPriorityTab(s, x) {
    return { label: 'Bridge Priority', fill: (pane) => {
      const sec = formSection('MSTP instance ' + x.id);
      const pri = bridgePriorityBox(x.priority, 'Bridge priority');
      sec.body.appendChild(numberField('Bridge Priority', pri, 32768));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => {
        if (!bridgePriorityOk(pri)) return;
        panelWrite('stpsettings', e.currentTarget, s, '/api/stp/mstp/instance-priority',
          { instance: x.id, priority: Number(pri.value) }, 'Set the bridge priority', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The lowest priority in the region becomes this instance’s root. It goes in steps of 4096.'));
    } };
  }

  function paintMstpInstPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = mstpReady(s, body, p, 'the MSTP instances');
    if (!d) return;
    mstpModeNote(s, body, p, d);
    const list = d.mstp.instances || [];
    mountInto(body, s, p, 'mstp:inst', ['MSTP Instance ID', 'Included VLAN', 'Bridge Priority', 'Designated Root Bridge ID', 'Root Port', 'Root Path Cost', 'Remaining Hops', ''], list.map((x) => {
      const root = (x.ports || []).find((r) => r.port === x.rootPort);
      return {
        key: 'mi:' + x.id,
        cells: [{ v: String(x.id) }, { v: x.vlans || 'None', mono: true }, { v: x.priority == null ? '' : String(x.priority) },
          { v: x.designatedRoot || '', mono: true },
          { v: !x.rootPort ? 'This switch' : (root && root.ifIndex != null ? portNameOf(s, root.ifIndex) : 'port ' + x.rootPort) },
          { v: x.rootCost == null ? '' : String(x.rootCost) }, { v: x.remainingHops == null ? '' : String(x.remainingHops) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, 'MSTP instance ' + x.id, [mstpPriorityTab(s, x)], []), null, 'Change the bridge priority')]), sig: 'mi:' + JSON.stringify([x.priority, x.vlans]) }]
      };
    }));
    if (!s._ktReconcile) {
      p._miNone = el('div', 'card-sub', 'No MSTP instance yet. Map VLANs to one first. ');
      p._miNone.appendChild(openPageLink(s, 'mstpvlan'));
      body.appendChild(p._miNone);
    }
    if (p._miNone) p._miNone.hidden = list.length > 0;
  }

  function mstpPortTab(s, x, r, name) {
    return { label: 'Interface', fill: (pane) => {
      const sec = formSection(name + ' in instance ' + x.id);
      const pri = selectInput(portPriorityOptions(), String(r.priority == null ? 128 : r.priority));
      pri.setAttribute('aria-label', 'Interface priority');
      const cost = el('input'); cost.type = 'number'; cost.min = '0'; cost.max = '200000000'; cost.step = '1'; cost.className = 'set-num';
      cost.value = String(r.adminCost == null ? 0 : r.adminCost); cost.setAttribute('aria-label', 'Path cost, 0 for the switch’s own');
      sec.body.appendChild(field('Interface Priority', pri));
      sec.body.appendChild(field('Path Cost (0 = the switch’s own)', cost));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const c = Number(cost.value);
        if (!Number.isInteger(c) || c < 0 || c > 200000000) { toast('The path cost is a whole number from 0 to 200000000.', 'error'); return; }
        panelWrite('stpsettings', e.currentTarget, s, '/api/stp/mstp/port', { instance: x.id, port: r.port, priority: Number(pri.value), adminCost: c },
          'Set the interface settings', closePopoutOf(pane));
      });
      pane.appendChild(actions);
    } };
  }

  function paintMstpIfPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = mstpReady(s, body, p, 'the MSTP interface settings');
    if (!d) return;
    const list = d.mstp.instances || [];
    if (list.length && !list.some((x) => String(x.id) === p._mstpInst)) p._mstpInst = String(list[0].id);
    // The instance picked is part of the shape: another one paints afresh.
    const shape = list.length ? list.map((x) => x.id).join(',') + '|' + p._mstpInst : 'none';
    if (gateMoved(s, p, 'mstpif', shape)) return;
    if (!list.length) {
      if (!s._ktReconcile) {
        mstpModeNote(s, body, p, d);
        const none = el('div', 'card-sub', 'No MSTP instance yet. Map VLANs to one first. ');
        none.appendChild(openPageLink(s, 'mstpvlan'));
        body.appendChild(none);
      }
      return;
    }
    if (!s._ktReconcile) {
      mstpModeNote(s, body, p, d);
      const ids = list.map((x) => ({ value: String(x.id), label: 'Instance ' + x.id }));
      const sel = selectInput(ids, p._mstpInst); sel.setAttribute('aria-label', 'MSTP instance');
      sel.addEventListener('change', () => { p._mstpInst = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field('Instance equals to', sel));
    }
    const x = list.find((i) => String(i.id) === p._mstpInst) || list[0];
    mountInto(body, s, p, 'mstp:if:' + x.id, ['Interface', 'Interface Priority', 'Path Cost', 'Port State', 'Port Role', 'Designated Bridge ID', 'Designated Port ID', 'Designated Cost', 'Forward Transitions', ''],
      (x.ports || []).filter((r) => r.ifIndex != null).map((r) => {
        const name = portNameOf(s, r.ifIndex);
        return {
          key: 'mp:' + x.id + ':' + r.port,
          cells: [{ v: name }, { v: r.priority == null ? '' : String(r.priority) },
            { v: r.pathCost == null ? '' : String(r.pathCost) + (r.adminCost ? '' : ' (auto)') },
            { v: MSTP_STATE_WORDS[r.state] || r.state || '' }, { v: MSTP_ROLE_WORDS[r.role] || r.role || '' },
            { v: r.designatedBridge || '', mono: true }, { v: r.designatedPort || '', mono: true },
            { v: r.designatedCost == null ? '' : String(r.designatedCost) }, { v: r.forwardTransitions == null ? '' : String(r.forwardTransitions) },
            { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · MSTP instance ' + x.id, [mstpPortTab(s, x, r, name)], []), null, 'Change ' + name + ' in this instance')]),
              sig: 'mp:' + JSON.stringify([r.priority, r.adminCost]) }]
        };
      }), { editMany: (keys) => {
      const rows = rowsOf(x.ports, keys, (r) => 'mp:' + x.id + ':' + r.port);
      editSeveral(s, 'stpsettings', 'Edit MSTP Interface Settings, instance ' + x.id, 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), [
        { id: 'priority', label: 'Interface Priority', opts: portPriorityOptions(), list: true },
        { id: 'adminCost', label: 'Path Cost (0 = the switch’s own)', min: 0, max: 200000000, dflt: 0 }],
      (want) => rows.map((r) => ({ r, priority: Number(want.priority == null ? (r.priority == null ? 128 : r.priority) : want.priority), adminCost: want.adminCost == null ? r.adminCost || 0 : want.adminCost }))
        .filter((n) => n.priority !== (n.r.priority == null ? 128 : n.r.priority) || n.adminCost !== (n.r.adminCost || 0))
        .map((n) => ['/api/stp/mstp/port', { instance: x.id, port: n.r.port, priority: n.priority, adminCost: n.adminCost }]));
    } });
  }
