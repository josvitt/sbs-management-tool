  // =================================================================
  // 47-pvst.js: Spanning Tree > PVST, the two pages the switch's own web
  // page has beside PVST VLAN Settings: PVST Interface Settings (every
  // port's spanning tree in one VLAN, read when the page shows that VLAN
  // from /api/stp/pvst-ports, reads/pvst.go) and PVST Inconsistent Ports
  // (the health read's rlBrgPvstInconsistencyPortTable).
  // =================================================================

  // s._pvstPorts = { vlan, data: { vlan, ports: [{ ifIndex, enabled,
  //   pathCost, priority, state, role, mode, designatedCost,
  //   designatedBridge, designatedPort, forwardTransitions, edge }] },
  //   loading }
  SHARES_READER.pvstif = ['stpsettings'];
  KEYED_PANELS.add('pvstif');
  KEYED_PANELS.add('pvstincon');

  // A health cell's raw value (its display is for people).
  const pvstRaw = (c) => (c == null ? '' : (typeof c === 'object' ? c.value : c));
  const PVST_MODE_WORDS = { stp: 'STP', rstp: 'RSTP', pvst: 'PVST', rpvst: 'RPVST' };

  // The VLANs PVST runs in: the switch's own list (rlBrgPvstOperVlanTable),
  // else the VLANs the switch has.
  function pvstVlanIds(s) {
    const h = s.health || {};
    let ids = (h.pvstVlans || []).map((v) => Number(pvstRaw(v.rlBrgPvstOperVlanId) || v.index));
    if (!ids.length) ids = (h.vlans || []).map((v) => Number(v.index));
    return Array.from(new Set(ids.filter((n) => Number.isInteger(n) && n >= 1))).sort((a, b) => a - b);
  }

  // One VLAN's ports, read once when the page shows it and again after a
  // change. Resolves when it lands, then repaints the card.
  function pvstPortsLoad(s, vlan) {
    const st = s._pvstPorts = s._pvstPorts && s._pvstPorts.vlan === vlan ? s._pvstPorts : { vlan };
    if (st.loading) return st.loading;
    st.loading = sidePost('/api/stp/pvst-ports', { target: s.target, vlan })
      .then((b) => { st.data = (b && !b.error) ? b : { error: (b && b.error) || 'no answer' }; })
      .finally(() => { st.loading = null; repaintPanel(s, 'pvstif'); });
    return st.loading;
  }

  // Each port's inconsistency in a VLAN, from the health read.
  function pvstInconsistencyOf(s, vlan, ifIndex) {
    for (const r of (s.health && s.health.pvstInconsistencies) || []) {
      if (Number(pvstRaw(r.vlan)) === vlan && Number(pvstRaw(r.port)) === Number(ifIndex)) return String(cellValue(r.state));
    }
    return '';
  }

  function pvstPortTab(s, d0, vlan, r, name) {
    return { label: 'Interface Settings', fill: (pane) => {
      // The settings as read now: the button may be older than the last change.
      const d = (s[SERVER_PANELS.stpsettings.state] || {}).data || d0;
      const sec = formSection(name + ' in VLAN ' + vlan);
      const set = (d.ports || []).find((x) => Number(x.ifIndex) === Number(r.ifIndex)) || {};
      const vrow = (d.vlans || []).find((v) => Number(v.vlan) === vlan);
      const own = vrow && (vrow.ports || []).find((x) => Number(x.port) === Number(set.port));
      const curPri = vlan === 1 ? set.priority : (own ? own.priority : null);
      const curCost = vlan === 1 ? set.adminCost : (own ? own.cost : null);
      const pri = selectInput(portPriorityOptions(), String(curPri == null ? (r.priority == null ? 128 : r.priority) : curPri));
      pri.setAttribute('aria-label', 'Interface priority');
      const cost = textInput(curCost ? String(curCost) : '', 'e.g. 20000'); cost.size = 10;
      cost.setAttribute('aria-label', 'Port cost');
      sec.body.appendChild(field('Interface Priority', pri));
      sec.body.appendChild(field(vlan === 1 ? 'Port Cost (0 is automatic)' : 'Port Cost', cost));
      sec.body.appendChild(el('div', 'card-sub', vlan === 1
        ? 'For VLAN 1 these are the port’s own spanning tree settings, the ones STP Interface Settings shows.'
        : (own ? 'The port has its own cost and priority in this VLAN.' : 'The port uses its own settings in this VLAN until a cost and priority are set here.')));
      const close = closePopoutOf(pane);
      const after = () => { close(); if (s._pvstPorts) s._pvstPorts.data = null; pvstPortsLoad(s, vlan); };
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const c = cost.value.trim() === '' ? 0 : Number(cost.value);
        if (vlan === 1) {
          if (!Number.isInteger(c) || c < 0 || c > 200000000) { toast('The port cost is a whole number from 0 to 200000000; 0 means automatic.', 'error'); return; }
          panelWrite('stpsettings', e.currentTarget, s, '/api/stp/port', { port: set.port, priority: Number(pri.value), cost: c }, 'Apply', after);
          return;
        }
        if (!Number.isInteger(c) || c < 1 || c > 200000000) { toast('The port cost is a whole number from 1 to 200000000.', 'error'); return; }
        panelWrite('stpsettings', e.currentTarget, s, '/api/stp/vlan-port', { vlan, port: set.port, cost: c, priority: Number(pri.value) }, 'Apply', after);
      });
      if (vlan !== 1 && own) {
        const back = actBtnConfirm('Use the port’s settings', (e) => panelWrite('stpsettings', e.currentTarget, s, '/api/stp/vlan-port',
          { vlan, port: set.port, clear: true }, 'Use the port’s settings', after), 'danger', 'Remove ' + name + '’s own cost and priority in VLAN ' + vlan);
        actions.appendChild(back);
      }
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    } };
  }

  function paintPvstIfPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'stpsettings', 'the PVST interface settings');
    if (!d) return;
    const ids = pvstVlanIds(s);
    if (ids.length && !ids.includes(p._pvstVlan)) p._pvstVlan = ids[0];
    const vlan = p._pvstVlan;
    const st = s._pvstPorts && s._pvstPorts.vlan === vlan ? s._pvstPorts : null;
    const got = st && st.data;
    const shape = !ids.length ? 'none' : ids.join(',') + '|' + vlan + '|' + (!got ? 'wait' : (got.error ? 'error' : 'ready')) + '|' + d.mode;
    if (gateMoved(s, p, 'pvstif', shape)) return;
    if (!ids.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no VLAN.')); return; }
    if (!s._ktReconcile) {
      if (d.mode !== 'pvst' && d.mode !== 'rapid-pvst') {
        const note = el('div', 'card-sub', 'The switch runs ' + (STP_MODE_WORDS[d.mode] || d.mode || 'another mode') +
          '. These settings are kept and take effect when the spanning tree mode is Per VLAN STP or Rapid Per VLAN STP. ');
        note.appendChild(openPageLink(s, 'stp'));
        body.appendChild(note);
      }
      const sel = selectInput(ids.map((n) => ({ value: String(n), label: String(n) })), String(vlan));
      sel.setAttribute('aria-label', 'VLAN ID');
      sel.addEventListener('change', () => { p._pvstVlan = Number(sel.value); repaintPanel(s, p.key); });
      body.appendChild(field('VLAN ID equals to', sel));
      if (!got || (Date.now() - (st.at || 0) > 30000 && !st.loading)) {
        if (st) st.at = Date.now(); else s._pvstPorts = { vlan, at: Date.now() };
        pvstPortsLoad(s, vlan);
      }
    }
    if (!got) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Reading VLAN ' + vlan + '’s ports…')); return; }
    if (got.error) { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read VLAN ' + vlan + '’s ports: ' + got.error))); return; }
    const n = (v) => (v == null ? '' : String(v));
    mountInto(body, s, p, 'pvst:if:' + vlan, ['Interface', 'Priority', 'Port Cost', 'State', 'Role', 'Mode', 'Inconsistency',
      'Designated Bridge ID', 'Designated Port ID', 'Designated Cost', 'Forward Transitions', ''], (got.ports || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      return {
        key: 'pv:' + vlan + ':' + r.ifIndex,
        cells: [{ v: name }, { v: n(r.priority) }, { v: n(r.pathCost) },
          { v: MSTP_STATE_WORDS[r.state] || n(r.state) }, { v: MSTP_ROLE_WORDS[r.role] || n(r.role) },
          { v: PVST_MODE_WORDS[r.mode] || n(r.mode) }, { v: pvstInconsistencyOf(s, vlan, r.ifIndex) },
          { v: n(r.designatedBridge), mono: true }, { v: n(r.designatedPort), mono: true },
          { v: n(r.designatedCost) }, { v: n(r.forwardTransitions) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · VLAN ' + vlan, [pvstPortTab(s, d, vlan, r, name)], []), null,
            'Change ' + name + ' in VLAN ' + vlan)]), sig: 'pe:' + JSON.stringify([r.priority, r.pathCost]) }]
      };
    }));
    if (!s._ktReconcile && vlan === 1) body.appendChild(el('div', 'card-sub', 'For VLAN 1, these settings use the port’s classic STP values.'));
  }

  function paintPvstInconPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const rows = (s.health && s.health.pvstInconsistencies) || [];
    if (gateMoved(s, p, 'pvstincon', rows.length ? 'rows' : 'none')) return;
    if (!rows.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port is inconsistent: PVST has blocked no port for a port type or PVID mismatch.'));
      return;
    }
    mountInto(body, s, p, 'pvst:incon', ['VLAN ID', 'Interface Name', 'Inconsistency'], rows.map((r, i) => ({
      key: 'pi:' + pvstRaw(r.vlan) + ':' + pvstRaw(r.port) + ':' + i,
      cells: [{ v: String(pvstRaw(r.vlan)) }, { v: portNameOf(s, pvstRaw(r.port)) }, { v: String(cellValue(r.state)) }]
    })));
  }
