  // =================================================================
  // 29-stp-settings.js: The Spanning tree settings panel and the port
  // popout's Spanning tree tab: on or off, the mode, the bridge priority
  // (switch, VLAN or MSTP instance) and per port the cost, priority,
  // PortFast and BPDU guard. The Spanning tree panel (11-panel-bodies.js)
  // shows the running tree; this one changes it.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Port features. The data rides the server collection as `stp`
  // (module-collection.js, switch-stp.js).
  //
  // s._stpSet = { data, fetchedAt, loading, liveAt, collected }

  const STP_MODE_WORDS = { stp: 'STP (802.1D)', rstp: 'RSTP (802.1w)', mstp: 'MSTP (802.1s)', pvst: 'PVST+', 'rapid-pvst': 'Rapid PVST+' };
  /**
   * The spanning-tree mode in words, the same on every card: the configured
   * mode once the settings reader has it (the Mode select shows that), else
   * `fallback`, the family the collection detected (health.js stpFamily).
   */
  function stpModeWords(s, fallback) {
    const d = s._stpSet && s._stpSet.data;
    return d && !d.error && d.mode ? (STP_MODE_WORDS[d.mode] || d.mode) : fallback;
  }
  const STP_ROLE_WORDS = { root: 'root', designated: 'designated', alternate: 'alternate', backup: 'backup', disabled: 'disabled', master: 'master' };
  const bridgePriorityOptions = () => Array.from({ length: 16 }, (_, k) => ({ label: String(k * 4096), value: String(k * 4096) }));
  const portPriorityOptions = () => Array.from({ length: 16 }, (_, k) => ({ label: String(k * 16), value: String(k * 16) }));
  const stpPerVlan = (mode) => mode === 'pvst' || mode === 'rapid-pvst';
  const edgeWord = (r) => (r.edge ? 'on' : (r.autoEdge ? 'auto' : 'off'));

  // ---- the port popout's Spanning tree tab ----

  function buildStpPort(s, ifx, pane) {
    const d = (s._stpSet && s._stpSet.data) || {};
    const r = (d.ports || []).find((x) => x.ifIndex === ifx);
    if (!r) { pane.appendChild(el('div', 'card-sub', 'The switch reports no spanning tree settings for this port.')); return; }
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    const sec = formSection('This port');
    sec.body.appendChild(el('div', 'card-sub', 'Role ' + (STP_ROLE_WORDS[r.role] || r.role || 'not reported') +
      ', cost in use ' + (r.cost == null ? 'not reported' : r.cost) + (r.operEdge ? ', running as an edge port' : '') + '.'));
    const on = selectInput([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }], r.enabled === false ? '0' : '1');
    const pri = selectInput(portPriorityOptions(), String(r.priority == null ? 128 : r.priority));
    const cost = textInput(r.adminCost == null ? '0' : String(r.adminCost), '0'); cost.size = 10;
    const edge = selectInput([{ label: 'On', value: 'on' }, { label: 'Automatic', value: 'auto' }, { label: 'Off', value: 'off' }], edgeWord(r));
    const guard = selectInput([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }], r.bpduGuard ? '1' : '0');
    sec.body.appendChild(field('Spanning tree', on));
    sec.body.appendChild(field('Port priority', pri));
    sec.body.appendChild(field('Cost (0 = automatic)', cost));
    sec.body.appendChild(field('PortFast (edge port)', edge));
    sec.body.appendChild(field('BPDU guard', guard));
    sec.body.appendChild(el('div', 'card-sub', 'PortFast is for ports with a computer, phone or printer on them. ' +
      'BPDU guard shuts the port down if a switch is plugged into it.'));
    const { actions, apply } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      const c = Number(cost.value);
      if (!Number.isInteger(c) || c < 0) { toast('The cost is a whole number; 0 means automatic.', 'error'); return; }
      const body = { port: r.port };
      if ((on.value === '1') !== (r.enabled !== false)) body.enabled = on.value === '1';
      if (Number(pri.value) !== r.priority) body.priority = Number(pri.value);
      if (c !== (r.adminCost == null ? 0 : r.adminCost)) body.cost = c;
      if (edge.value !== edgeWord(r)) { body.edge = edge.value === 'on'; body.autoEdge = edge.value === 'auto'; }
      if ((guard.value === '1') !== !!r.bpduGuard) body.bpduGuard = guard.value === '1';
      if (Object.keys(body).length === 1) { toast('Nothing changed.', 'ok'); return; }
      panelWrite('stpsettings', e.currentTarget, s, '/api/stp/port', body, 'Apply', done);
    });
    sec.body.appendChild(actions);
    pane.appendChild(sec.sec);

    if (stpPerVlan(d.mode) || d.mode === 'mstp') pane.appendChild(el('div', 'card-sub', 'These settings apply in every ' +
      (d.mode === 'mstp' ? 'instance' : 'VLAN') + '. A cost or priority for one ' + (d.mode === 'mstp' ? 'instance' : 'VLAN') +
      ' is set on the switch\'s own web page: the switch does not take it over SNMP.'));
  }

  function stpPortTab(s, ifx) {
    return { label: 'Spanning tree', fill: (pane) => panelLoaded(s, 'stpsettings', pane, () => buildStpPort(s, ifx, pane)) };
  }

  // ---- the panel ----

  function paintStpSettingsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the spanning tree settings.')); return; }
    s._stpSet = s._stpSet || {};
    const st = s._stpSet;
    if (!s._ktReconcile) panelEnsure(s, 'stpsettings');
    const d = st.data;
    const per = d && !d.error ? (stpPerVlan(d.mode) ? 'vlan' : (d.mode === 'mstp' ? 'instance' : 'none')) : '';
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready:' + per);
    if (s._ktReconcile && p._stpSetShape !== shape) { s._ktStructural = true; return; }
    p._stpSetShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read the spanning tree settings: ' + d.error)); return; }

    // ---- switch-wide (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const modeOpts = Object.keys(STP_MODE_WORDS).map((k) => ({ label: STP_MODE_WORDS[k], value: k }));
    const modeCtl = selectSet(modeOpts, d.mode || '', (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/mode', { mode: v }, 'Change the mode'), 'Spanning tree mode');
    // A new mode rebuilds every switch's tree: Set asks twice.
    const modeBtn = modeCtl.querySelector('button');
    if (modeBtn) {
      const fresh = modeBtn.cloneNode(true);
      modeBtn.replaceWith(fresh);
      const sel = modeCtl.querySelector('select');
      sel.addEventListener('change', () => { fresh.disabled = sel.value === String(d.mode || ''); });
      withConfirm(fresh, (e) => panelWrite('stpsettings', e.currentTarget, s, '/api/stp/mode', { mode: sel.value }, 'Change the mode'),
        { danger: true, confirmText: 'Tap again: traffic stops for a few seconds', label: 'Change the mode' });
    }
    mountSettings(body, s, p, 'stp:global', [
      settingRow('on', 'Spanning tree', 'Stops loops when two cables join the same switches. Leave it on unless you know there is no loop.',
        d.enabled == null ? { v: 'Not reported' } : toggleCell(d.enabled, (btn) => panelWrite('stpsettings', btn, s, '/api/stp/enabled', { on: !d.enabled },
          (d.enabled ? 'Turn off' : 'Turn on') + ' spanning tree'), { danger: true, label: 'Spanning tree' })),
      settingRow('mode', 'Mode', 'Changing it makes every switch rebuild its tree, which stops traffic for a few seconds.',
        { cellNode: modeCtl, sig: 'm:' + d.mode }),
      settingRow('pri', per === 'none' ? 'Bridge priority' : 'Bridge priority (every ' + (per === 'vlan' ? 'VLAN' : 'instance') + ')',
        'The switch with the lowest priority becomes the root bridge. 32768 is the default.',
        { cellNode: selectSet(bridgePriorityOptions(), String(d.priority == null ? '' : d.priority),
          (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/priority', { priority: Number(v) }, 'Set the priority'), 'Bridge priority'), sig: 'p:' + d.priority })
    ]);

    // ---- per VLAN or per instance ----
    // Not written: a C1300 answers NotWritable to every form of the PVST
    // tables (switch-stp.js, setBridgePriority). Their running values are on
    // the Spanning tree panel.
    if (per !== 'none' && !s._ktReconcile) {
      body.appendChild(el('div', 'card-sub set-foot', 'Under ' + (STP_MODE_WORDS[d.mode] || d.mode) + ' each ' + (per === 'vlan' ? 'VLAN' : 'instance') +
        ' can have its own bridge priority. Over SNMP the MIB supports this; the switch refuses it; cause unknown. Set it on the switch\'s own web page; ' +
        'the Spanning tree panel shows what each one is running with.'));
    }

    // ---- per port ----
    sub('Ports', 'To change PortFast, BPDU guard or on and off for many ports at once, use Ports > Every port.');
    const ports = d.ports || [];
    mountInto(body, s, p, 'stp:ports', ['Port', 'Spanning tree', 'Priority', 'Cost', 'PortFast', 'BPDU guard', ''], ports.map((r) => {
      const name = r.ifIndex == null ? 'port ' + r.port : portNameOf(s, r.ifIndex);
      return {
        key: 'p:' + r.port,
        cells: [{ v: name, mono: true }, onOffCell(r.enabled), { v: r.priority == null ? '\u2014' : String(r.priority), mono: true },
          { v: r.adminCost ? String(r.adminCost) : (r.cost == null ? 'Automatic' : r.cost + ' (auto)'), mono: true },
          { v: r.edge ? 'On' : (r.autoEdge ? 'Automatic' : 'Off') },
          onOffCell(r.bpduGuard),
          r.ifIndex == null ? { v: '' } : { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, name + ' · spanning tree', [stpPortTab(s, r.ifIndex)], []))]), sig: 'chg' }]
      };
    }));
  }
