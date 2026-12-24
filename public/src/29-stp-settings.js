  // =================================================================
  // 29-stp-settings.js: The Spanning tree settings panel and the port
  // popout's Spanning tree tab: on or off, the mode, the bridge priority
  // (switch, and per VLAN under PVST) and per port the cost, priority,
  // PortFast and BPDU guard, and under PVST a port's own cost and priority
  // in one VLAN. The Spanning tree panel (11-panel-bodies.js)
  // shows the running tree; this one changes it.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Port features. The data rides the server collection as `stp`
  // (module-collection.js, switch-stp.js).
  //
  // s._stpSet = { data, fetchedAt, loading, liveAt, collected }

  // The switch's own names for the modes, in its order (STP Operation Mode).
  const STP_MODE_WORDS = { stp: 'Classic STP', rstp: 'Rapid STP', mstp: 'Multiple STP', pvst: 'Per VLAN STP', 'rapid-pvst': 'Rapid Per VLAN STP' };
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
  // A bridge priority, typed as on the switch's page. The switch takes
  // multiples of 4096 only (802.1t: the low 12 bits carry the VLAN).
  const BRIDGE_PRI_MAX = 61440, BRIDGE_PRI_STEP = 4096;
  const bridgePriorityBox = (value, label) => {
    const box = numberBox(String(value == null ? 32768 : value), 0, BRIDGE_PRI_MAX, label);
    box.step = String(BRIDGE_PRI_STEP);
    return box;
  };
  /** Says so and returns false when the box holds no bridge priority. */
  const bridgePriorityOk = (box) => {
    if (box.value !== '' && box.checkValidity()) return true;
    toast('The priority must be a multiple of ' + BRIDGE_PRI_STEP + ' from 0 to ' + BRIDGE_PRI_MAX + '.', 'error'); box.focus();
    return false;
  };
  const portPriorityOptions = () => Array.from({ length: 16 }, (_, k) => ({ label: String(k * 16), value: String(k * 16) }));
  const stpPerVlan = (mode) => mode === 'pvst' || mode === 'rapid-pvst';
  // A port's BPDU Handling (rldot1dStpPortFilterBpdu), in the switch's words.
  const STP_BPDU_WORDS = { global: 'Use Global Settings', filtering: 'Filtering', flooding: 'Flooding' };
  const edgeWord = (r) => (r.edge ? 'on' : (r.autoEdge ? 'auto' : 'off'));

  // ---- the port popout's Spanning tree tab ----

  function buildStpPort(s, ifx, pane, part) {
    const d = (s._stpSet && s._stpSet.data) || {};
    const r = (d.ports || []).find((x) => x.ifIndex === ifx);
    if (!r) { pane.appendChild(el('div', 'card-sub', 'The switch reports no spanning tree settings for this port.')); return; }
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    const sec = formSection('This port');
    sec.body.appendChild(el('div', 'card-sub', 'Role ' + (STP_ROLE_WORDS[r.role] || r.role || 'not reported') +
      ', cost in use ' + (r.cost == null ? 'not reported' : r.cost) + (r.operEdge ? ', running as an edge port' : '') + '.'));
    const on = wordsInput([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }], r.enabled === false ? '0' : '1');
    const pri = selectInput(portPriorityOptions(), String(r.priority == null ? 128 : r.priority));
    const cost = textInput(r.adminCost == null ? '0' : String(r.adminCost), '0'); cost.size = 10;
    const edge = wordsInput([{ label: 'Enable', value: 'on' }, { label: 'Auto', value: 'auto' }, { label: 'Disable', value: 'off' }], edgeWord(r));
    const guard = wordsInput([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }], r.bpduGuard ? '1' : '0');
    const rootGuard = wordsInput([{ label: 'On', value: '1' }, { label: 'Off', value: '0' }], r.rootGuard ? '1' : '0');
    // RSTP Interface Settings' Point to Point Administrative Status
    // (dot1dStpPortAdminPointToPoint).
    const p2p = r.p2p ? wordsInput([{ label: 'Enabled', value: 'on' }, { label: 'Disabled', value: 'off' }, { label: 'Auto', value: 'auto' }], r.p2p) : null;
    const bpdu = r.bpduHandling ? wordsInput(Object.keys(STP_BPDU_WORDS).map((k) => ({ label: STP_BPDU_WORDS[k], value: k })), r.bpduHandling) : null;
    // In the switch's order (STP Interface Settings); point to point is on
    // RSTP Interface Settings.
    if (part !== 'rstp') {
    sec.body.appendChild(field('STP', on));
    sec.body.appendChild(field('Edge port', edge));
    sec.body.appendChild(field('Root guard', rootGuard));
    sec.body.appendChild(field('BPDU guard', guard));
    if (bpdu) sec.body.appendChild(field('BPDU handling', bpdu));
    sec.body.appendChild(field('Path cost (0 = automatic)', cost));
    sec.body.appendChild(field('Priority', pri));
    }
    if (p2p && part !== 'stp') sec.body.appendChild(field('Point to point administrative status', p2p));
    if (part !== 'rstp') sec.body.appendChild(el('div', 'card-sub', 'An edge port (PortFast) is for a computer, phone or printer. ' +
      'BPDU guard shuts the port down if a switch is plugged into it. Root guard keeps the root of the tree from being reached through this port. ' +
      'BPDU handling says what the port does with STP frames while STP is off on it.'));
    if (p2p && part !== 'stp') sec.body.appendChild(el('div', 'card-sub', 'Point to point tells RSTP the port links straight to one other switch, so it can start forwarding at once; Auto decides from the duplex.'));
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
      if ((rootGuard.value === '1') !== !!r.rootGuard) body.rootGuard = rootGuard.value === '1';
      if (bpdu && bpdu.value !== r.bpduHandling) body.bpduHandling = bpdu.value;
      if (p2p && p2p.value !== r.p2p) body.p2p = p2p.value;
      if (Object.keys(body).length === 1) { toast('Nothing changed.', 'ok'); return; }
      panelWrite('stpsettings', e.currentTarget, s, '/api/stp/port', body, 'Apply', done);
    });
    sec.body.appendChild(actions);
    pane.appendChild(sec.sec);

    if (part === 'rstp') return;
    if (d.mode === 'mstp') pane.appendChild(el('div', 'card-sub', 'These settings apply in every instance. ' +
      'A cost or priority for one instance is set on the switch\'s own web page for now.'));
    if (stpPerVlan(d.mode)) pane.appendChild(stpPortVlans(s, d, r, done));
  }

  // Under PVST a port can have its own cost and priority in one VLAN
  // (switch-stp.js, setVlanPort). VLAN 1 uses the port's settings above.
  function stpPortVlans(s, d, r, done) {
    const sec = formSection('In one VLAN');
    sec.body.appendChild(el('div', 'card-sub', 'The settings above apply in every VLAN, and always in VLAN 1. ' +
      'Here the port can have its own cost and priority in another VLAN.'));
    const own = [];
    // VLAN 1's rows mirror the port's own settings above, so they are left out.
    for (const v of d.vlans || []) if (Number(v.vlan) !== 1) for (const x of v.ports || []) if (x.port === r.port) own.push({ vlan: v.vlan, cost: x.cost, priority: x.priority });
    if (own.length) {
      sec.body.appendChild(plainTable(s, ['VLAN', 'Cost', 'Priority', ''], own.map((x) => [
        { v: 'VLAN ' + x.vlan, mono: true }, { v: x.cost == null ? '\u2014' : String(x.cost), mono: true }, { v: x.priority == null ? '\u2014' : String(x.priority), mono: true },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('stpsettings', e.currentTarget, s, '/api/stp/vlan-port',
          { vlan: x.vlan, port: r.port, clear: true }, 'Remove', done), 'danger', 'Use the port\'s settings above in this VLAN')]) }
      ])));
    }
    const vlans = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => Number.isInteger(n) && n > 1).sort((a, b) => a - b);
    if (!vlans.length) { sec.body.appendChild(el('div', 'card-sub', 'There is no VLAN other than VLAN 1.')); return sec.sec; }
    const vSel = selectInput(vlans.map((n) => ({ label: 'VLAN ' + n, value: String(n) })), String(vlans[0]));
    const pri = selectInput(portPriorityOptions(), String(r.priority == null ? 128 : r.priority));
    const cost = textInput(r.cost == null ? '' : String(r.cost), 'e.g. 20000'); cost.size = 10;
    const fill = () => {
      const x = own.find((o) => o.vlan === Number(vSel.value));
      if (x) { cost.value = String(x.cost == null ? '' : x.cost); pri.value = String(x.priority == null ? 128 : x.priority); }
    };
    vSel.setAttribute('aria-label', 'VLAN');
    cost.setAttribute('aria-label', 'Cost in this VLAN');
    pri.setAttribute('aria-label', 'Port priority in this VLAN');
    vSel.addEventListener('change', fill);
    fill();
    sec.body.appendChild(field('VLAN', vSel));
    sec.body.appendChild(field('Cost', cost));
    sec.body.appendChild(field('Port priority', pri));
    const { actions, apply } = applyActions('Set for this VLAN');
    apply.addEventListener('click', (e) => {
      const c = Number(cost.value);
      if (!Number.isInteger(c) || c < 1) { toast('The cost is a whole number, 1 or more.', 'error'); return; }
      panelWrite('stpsettings', e.currentTarget, s, '/api/stp/vlan-port', { vlan: Number(vSel.value), port: r.port, cost: c, priority: Number(pri.value) }, 'Set for this VLAN', done);
    });
    sec.body.appendChild(actions);
    return sec.sec;
  }

  function stpPortTab(s, ifx, part) {
    return { label: 'Spanning tree', fill: (pane) => panelLoaded(s, 'stpsettings', pane, () => buildStpPort(s, ifx, pane, part)) };
  }

  // ---- the panel ----

  // PVST VLAN Settings' Edit.
  function openPvstVlan(s, vlan, now) {
    const pri = bridgePriorityBox(now.priority, 'Priority');
    const hello = numberBox(String(now.helloTime || 2), 1, 10, 'Hello time, in seconds');
    const age = numberBox(String(now.maxAge || 20), 6, 40, 'Max age, in seconds');
    const fwd = numberBox(String(now.forwardDelay || 15), 4, 30, 'Forward delay, in seconds');
    fieldsDialog(s, vlanLabel(s, vlan) + ' · PVST', [['VLAN ID', el('span', null, String(vlan))], ['Priority', pri, rangeHint(0, BRIDGE_PRI_MAX, 32768)], ['Hello time (sec)', hello, rangeHint(1, 10, 2)],
      ['Max age (sec)', age, rangeHint(6, 40, 20)], ['Forward delay (sec)', fwd, rangeHint(4, 30, 15)]], (btn) => {
      if (!bridgePriorityOk(pri)) return;
      const want = { priority: pri, helloTime: hello, maxAge: age, forwardDelay: fwd }, b = {};
      for (const [k, box] of Object.entries(want)) {
        if (!box.value || !box.checkValidity()) { toast('Enter each time within its range.', 'error'); return; }
        if (Number(box.value) !== Number(now[k])) b[k] = Number(box.value);
      }
      if (!Object.keys(b).length) { toast('Nothing changed.', 'ok'); return; }
      panelWrite('stpsettings', btn, s, '/api/stp/vlan-settings', Object.assign({ vlan }, b), 'Apply');
    });
  }

  // The same for several VLANs (never VLAN 1, which has none of its own).
  function openPvstVlans(s, rows) {
    editSeveral(s, 'stpsettings', 'Edit PVST VLAN Settings', 'VLAN ID', rows.map((r) => String(r.vlan)), [
      { id: 'priority', label: 'Priority', min: 0, max: BRIDGE_PRI_MAX, step: BRIDGE_PRI_STEP, dflt: 32768 }, { id: 'helloTime', label: 'Hello time (sec)', min: 1, max: 10, dflt: 2 },
      { id: 'maxAge', label: 'Max age (sec)', min: 6, max: 40, dflt: 20 }, { id: 'forwardDelay', label: 'Forward delay (sec)', min: 4, max: 30, dflt: 15 }],
    (want) => rows.map((r) => [r.vlan, Object.fromEntries(Object.entries(want).filter(([k, v]) => v !== Number(r.now[k])))])
      .filter(([, b]) => Object.keys(b).length).map(([vlan, b]) => ['/api/stp/vlan-settings', Object.assign({ vlan }, b)]));
  }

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
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the spanning tree settings: ' + d.error))); return; }

    // ---- switch-wide (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const modeOpts = Object.keys(STP_MODE_WORDS).map((k) => ({ label: STP_MODE_WORDS[k], value: k }));
    // The switch's radio buttons, in its order. A new mode rebuilds every
    // switch's tree: Set asks twice.
    const modeCtl = choiceSet(modeOpts, d.mode || '', (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/mode', { mode: v }, 'Change the mode'), 'STP operation mode',
      { confirm: { danger: true, confirmText: 'Tap again to change the mode', explain: 'Traffic stops for a few seconds while the switch works the tree out again.' } });
    // Hidden until on (A5): with spanning tree off, its mode and bridge
    // priorities are not drawn. The ports stay: BPDU guard works without it.
    const stpOff = d.enabled === false;
    const ownPri = (d.vlans || []).filter((v) => v.priority != null).length;
    const stpKept = !stpOff ? [] : [d.mode && d.mode !== 'rstp' && 'mode ' + (STP_MODE_WORDS[d.mode] || d.mode),
      d.priority != null && d.priority !== 32768 && 'bridge priority ' + d.priority, ownPri && nOf(ownPri, 'VLAN') + ' with its own priority',
      d.loopbackGuard && 'loopback guard on', d.pathCost === 'short' && 'short path costs',
      ...[['helloTime', 'hello time', 2], ['maxAge', 'max age', 20], ['forwardDelay', 'forward delay', 15]]
        .filter(([k, , def]) => (d.timers || {})[k] != null && d.timers[k] !== def).map(([k, w]) => w + ' ' + d.timers[k] + ' s')];
    if (gateMoved(s, p, 'stp', [stpOff, stpKept])) return;
    const onRow = settingRow('on', 'Spanning tree state', 'Stops loops when two cables join the same switches. Leave it on unless you know there is no loop.',
      d.enabled == null ? { v: 'Not reported' } : toggleCell(d.enabled, (btn) => panelWrite('stpsettings', btn, s, '/api/stp/enabled', { on: !d.enabled },
        (d.enabled ? 'Turn off' : 'Turn on') + ' spanning tree'), { danger: true, label: 'Spanning tree state' }));
    // BPDU Handling: what the switch does with BPDUs while spanning tree
    // is off, so it shows only then (the switch's own page greys it while
    // spanning tree is on).
    const bpduRow = settingRow('bpdu', 'BPDU handling', 'With spanning tree off, Filtering drops the spanning tree frames other switches send; Flooding passes them on like any other frame.',
      d.filterBpdu == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Filtering', value: '1' }, { label: 'Flooding', value: '0' }], d.filterBpdu ? '1' : '0',
        (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/global', { filterBpdu: v === '1' }, 'Set BPDU handling'), 'BPDU handling'), sig: 'fb:' + d.filterBpdu });
    if (stpOff) {
      mountSettings(body, s, p, 'stp:global', [onRow, bpduRow]);
      if (!s._ktReconcile) body.appendChild(offNote('Turn on spanning tree to set its mode, bridge priority, loopback guard, path costs and timers', stpKept));
    } else {
      // In the switch's order: Global Settings, then Bridge Settings.
      mountSettings(body, s, p, 'stp:global', [
        onRow,
        settingRow('lbg', 'STP loopback guard', 'A port that stops hearing the switch on the other end is held blocked instead of forwarding, so a one-way link cannot make a loop. Off by default.',
          toggleCell(d.loopbackGuard, (btn) => panelWrite('stpsettings', btn, s, '/api/stp/global', { loopbackGuard: !d.loopbackGuard },
            (d.loopbackGuard ? 'Turn off' : 'Turn on') + ' loopback guard'), { label: 'STP loopback guard' })),
        settingRow('mode', 'STP operation mode', 'Changing it makes every switch rebuild its tree, which stops traffic for a few seconds.',
          { cellNode: modeCtl, sig: 'm:' + d.mode }),
        settingRow('cost', 'Path cost default values', 'How an automatic port cost is worked out from its speed. Long (the default) tells 1, 10 and 25 Gb/s apart; Short is for a network of older switches that use it.',
          d.pathCost == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Short', value: 'short' }, { label: 'Long', value: 'long' }], d.pathCost,
            (v, btn) => panelWrite('stpsettings', btn, s, '/api/stp/global', { pathCost: v }, 'Set the path cost'), 'Path cost default values'), sig: 'pc:' + d.pathCost })
      ]);
      // ---- Bridge Settings: the priority, and the timers this switch hands
      // out while it is the root. 802.1D holds them to 2 x (Forward Delay - 1)
      // >= Max Age >= 2 x (Hello Time + 1); the server checks that before sending.
      const tm = d.timers || {};
      const timer = (key, title, desc, min, max, dflt) => settingRow('t:' + key, title, desc,
        tm[key] == null ? { v: 'Not reported' } : { cellNode: numberSet(tm[key], min, max,
          (n, btn) => panelWrite('stpsettings', btn, s, '/api/stp/global', { [key]: n }, 'Set ' + title.toLowerCase()), title, { unit: 's', dflt }), sig: key + ':' + tm[key] });
      sub('Bridge Settings', 'Used by every switch in the tree while this one is the root.');
      mountSettings(body, s, p, 'stp:bridge', [
        settingRow('pri', per === 'none' ? 'Priority' : (per === 'vlan' ? 'Priority (the switch)' : 'Priority (every instance)'),
          'The switch with the lowest priority becomes the root bridge. It goes in steps of 4096.' + (per === 'vlan' ? ' VLAN 1, and every VLAN without its own priority below, uses it.' : ''),
          { cellNode: numberSet(d.priority, 0, BRIDGE_PRI_MAX,
            (n, btn) => panelWrite('stpsettings', btn, s, '/api/stp/priority', { priority: n }, 'Set the priority'), 'Priority', { dflt: 32768, step: BRIDGE_PRI_STEP }), sig: 'p:' + d.priority }),
        timer('helloTime', 'Hello time', 'How often the root sends its spanning tree frames.', 1, 10, 2),
        timer('maxAge', 'Max age', 'How long a switch keeps the root\u2019s last frame before it looks for a new path. At least 2 \u00d7 (hello time + 1).', 6, 40, 20),
        timer('forwardDelay', 'Forward delay', 'How long a port listens, then learns, before it forwards. Max age is at most 2 \u00d7 (forward delay \u2212 1).', 4, 30, 15)
      ]);
    }

    // ---- per VLAN or per instance ----
    // Per VLAN (PVST): a VLAN's own priority is a row of its own, made and
    // removed over SNMP (switch-stp.js, setVlanPriority). VLAN 1 has none:
    // its priority is the switch's, above. Per MSTP instance it is not
    // written: there was no switch-made row to encode from.
    if (stpOff) { /* the priorities are hidden with the mode (A5) */ } else if (per === 'vlan') {
      sub('PVST VLAN Table', 'VLAN 1 uses the general STP parameter values. A VLAN with none of its own does too.');
      const own = new Map((d.vlans || []).map((v) => [Number(v.vlan), v]));
      const ids = Array.from(new Set([...((s.health && s.health.vlans) || []).map((v) => Number(v.index)), ...own.keys()]))
        .filter((n) => Number.isInteger(n) && n >= 1).sort((a, b) => a - b);
      const mac = scalarText(s, 'dot1dBaseBridgeAddress');
      const t = d.timers || {};
      const nowOf = (v) => ({ priority: v.priority == null ? d.priority : v.priority, helloTime: v.helloTime || t.helloTime, maxAge: v.maxAge || t.maxAge, forwardDelay: v.forwardDelay || t.forwardDelay });
      mountInto(body, s, p, 'stp:vlans', ['VLAN ID', 'Priority', 'Address', 'Hello time (sec)', 'Max age (sec)', 'Forward delay (sec)', ''], ids.map((id) => {
        const v = (id !== 1 && own.get(id)) || {};
        const now = nowOf(v);
        const cell = (n) => ({ v: n == null ? '' : String(n), mono: true });
        const acts = id === 1 ? [] : [actBtn('Edit', () => openPvstVlan(s, id, now), '', 'Priority and timers of VLAN ' + id)]
          .concat(v.priority == null && v.helloTime == null ? [] : [actBtnConfirm('Restore defaults', (e) => panelWrite('stpsettings', e.currentTarget, s, '/api/stp/vlan-priority', { vlan: id, priority: null }, 'Restore defaults'), 'danger', 'VLAN ' + id + ' goes back to the general STP values')]);
        return { key: 'v:' + id, cells: [{ v: vlanLabel(s, id), mono: true }, cell(now.priority), { v: mac || '', mono: true }, cell(now.helloTime), cell(now.maxAge), cell(now.forwardDelay),
          { cellNode: actGroup(acts), sig: 'pv' + acts.length }] };
      }), { editMany: (keys) => openPvstVlans(s, ids.filter((id) => id !== 1 && keys.includes('v:' + id)).map((id) => ({ vlan: id, now: nowOf(own.get(id) || {}) }))) });
    } else if (per === 'instance' && !s._ktReconcile) {
      body.appendChild(el('div', 'card-sub set-foot', 'Under MSTP each instance can have its own bridge priority. The app does not set it yet; ' +
        'set it on the switch\'s own web page. The Spanning tree panel shows what each one is running with.'));
    }

    // ---- per port ----
    sub('STP Interface Settings', 'To change STP, edge port or BPDU guard on many ports at once, use + Change ports on the STP Interface Settings card.');
    const ports = d.ports || [];
    mountInto(body, s, p, 'stp:ports', ['Interface', 'STP', 'Edge port', 'Root guard', 'BPDU guard', 'BPDU handling', 'Path cost', 'Priority', ''], ports.map((r) => {
      const name = r.ifIndex == null ? 'port ' + r.port : portNameOf(s, r.ifIndex);
      return {
        key: 'p:' + r.port,
        cells: [{ v: name, mono: true }, onOffCell(r.enabled),
          { v: r.edge ? 'On' : (r.autoEdge ? 'Automatic' : 'Off') },
          onOffCell(r.rootGuard), onOffCell(r.bpduGuard), { v: STP_BPDU_WORDS[r.bpduHandling] || '\u2014' },
          { v: r.adminCost ? String(r.adminCost) : (r.cost == null ? 'Automatic' : r.cost + ' (auto)'), mono: true },
          { v: r.priority == null ? '\u2014' : String(r.priority), mono: true },
          r.ifIndex == null ? { v: '' } : { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · spanning tree', [stpPortTab(s, r.ifIndex)], []))]), sig: 'chg' }]
      };
    }));
  }
