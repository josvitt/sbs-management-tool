  // =================================================================
  // 32-qos.js: The QoS panel: the QoS mode and trust, trust, rate limit
  // and shapers per port, and the CoS and DSCP queue maps (switch-qos.js).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // IPv6 addressing. The data rides the server collection as `qos`
  // (module-collection.js).
  //
  // s._qosSet = { data, fetchedAt, loading, liveAt, collected }

  const QOS_MODE_WORDS = { disable: 'Off', basic: 'Basic', advanced: 'Advanced' };
  const QOS_TRUST_WORDS = { cos: 'CoS (802.1p)', dscp: 'DSCP', 'cos-dscp': 'CoS and DSCP' };
  const qosRate = (n) => (n ? n.toLocaleString() + ' kb/s' : 'off');
  const QUEUE_OPTS = [1, 2, 3, 4, 5, 6, 7, 8].map((q) => ({ label: 'Queue ' + q, value: String(q) }));

  function qosNumOk(input, what, allowEmpty) {
    const t = input.value.trim();
    if (t === '' && allowEmpty) return true;
    if (!/^\d+$/.test(t)) { toast(what + ' must be a whole number.', 'error'); return false; }
    return true;
  }

  // ---- the port popout ----

  function buildQosPort(s, ifx, pane) {
    const d = (s._qosSet && s._qosSet.data) || {};
    const row = (d.ports || []).find((x) => x.ifIndex === ifx);
    if (!row) { pane.appendChild(el('div', 'card-sub', 'The switch reported no QoS settings for this port.')); return; }
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    const sec = formSection('Trust and rates');
    const trust = selectInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.trust ? '1' : '0');
    const limit = textInput(String(row.rateLimit || 0), '0'); limit.size = 10;
    const shape = textInput(String(row.shaper.on ? row.shaper.cir : 0), '0'); shape.size = 10;
    const burst = textInput(String(row.shaper.cbs || 128000), '128000'); burst.size = 10;
    sec.body.appendChild(field('Trust', trust));
    sec.body.appendChild(field('Rate limit in (kb/s, 0 = off)', limit));
    sec.body.appendChild(field('Shaper out (kb/s, 0 = off)', shape));
    sec.body.appendChild(field('Shaper burst (bytes)', burst));
    sec.body.appendChild(el('div', 'card-sub', 'Trust lets the port use the priority marked in each frame (basic mode). ' +
      'The rate limit drops what comes in above the rate. The shaper holds what goes out to the rate. Rates are 64 kb/s or more.'));
    const { actions, apply } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      if (!qosNumOk(limit, 'The rate limit') || !qosNumOk(shape, 'The shaper rate') || !qosNumOk(burst, 'The burst size')) return;
      const steps = [];
      if ((trust.value === '1') !== !!row.trust) steps.push(['/api/qos/port-trust', { ifIndex: ifx, on: trust.value === '1' }]);
      if (Number(limit.value) !== (row.rateLimit || 0)) steps.push(['/api/qos/rate-limit', { ifIndex: ifx, rate: Number(limit.value) }]);
      const cir = Number(shape.value), was = row.shaper.on ? row.shaper.cir : 0;
      if (cir !== was || (cir && Number(burst.value) !== row.shaper.cbs)) steps.push(['/api/qos/port-shaper', { ifIndex: ifx, cir, cbs: Number(burst.value) }]);
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('qos', e.currentTarget, s, steps, 'Apply', done);
    });
    sec.body.appendChild(actions);
    pane.appendChild(sec.sec);

    const q = formSection('Queue shapers');
    const shaped = (row.queueShaper && row.queueShaper.queues) || [];
    q.body.appendChild(el('div', 'card-sub', shaped.length
      ? 'Shaped now: ' + shaped.map((x) => 'queue ' + x.queue + ' at ' + qosRate(x.cir)).join(', ') + '.'
      : 'No queue on this port is shaped.'));
    const qSel = selectInput(QUEUE_OPTS, String(shaped.length ? shaped[0].queue : 1));
    const qRate = textInput('', '0 = off'); qRate.size = 10;
    const qBurst = textInput('128000', '128000'); qBurst.size = 10;
    const fill = () => { const x = shaped.find((y) => String(y.queue) === qSel.value); qRate.value = x ? String(x.cir) : ''; if (x) qBurst.value = String(x.cbs); };
    qSel.addEventListener('change', fill); fill();
    q.body.appendChild(field('Queue', qSel));
    q.body.appendChild(field('Rate (kb/s, 0 = off)', qRate));
    q.body.appendChild(field('Burst (bytes)', qBurst));
    const a2 = applyActions('Set queue shaper');
    a2.apply.addEventListener('click', (e) => {
      if (!qosNumOk(qRate, 'The queue rate') || !qosNumOk(qBurst, 'The burst size')) return;
      panelWrite('qos', e.currentTarget, s, '/api/qos/queue-shaper', { ifIndex: ifx, queue: Number(qSel.value), cir: Number(qRate.value), cbs: Number(qBurst.value) }, 'Set queue shaper', done);
    });
    q.body.appendChild(a2.actions);
    pane.appendChild(q.sec);
  }

  function qosPortTab(s, ifx) {
    return { label: 'QoS', fill: (pane) => panelLoaded(s, 'qos', pane, () => buildQosPort(s, ifx, pane)) };
  }

  // A map row: pick the value and what it maps to, then Set; and a button
  // that puts the whole map back to the switch's defaults. spec: { label,
  // key (the value's field in the rows and the request), values, rows,
  // outs: [{ field, label, opts }], route, restore (the map's name for
  // /api/qos/restore-map) }. Used by the queue maps and the DSCP maps.
  function qosMapForm(s, body, spec) {
    const row = el('div', 'maint-row');
    const val = selectInput(spec.values.map((v) => ({ label: spec.label + ' ' + v, value: String(v) })), String(spec.values[0]));
    const outs = spec.outs.map((o) => ({ o, sel: selectInput(o.opts, o.opts[0].value) }));
    const fill = () => {
      // An out whose choices depend on the value (optsFor) gets them again.
      for (const x of outs) {
        if (!x.o.optsFor) continue;
        clear(x.sel);
        for (const op of x.o.optsFor(Number(val.value))) { const e = el('option', '', op.label); e.value = op.value; x.sel.appendChild(e); }
      }
      const m = spec.rows.find((x) => String(x[spec.key]) === val.value);
      for (const x of outs) if (m && m[x.o.field] != null) x.sel.value = String(m[x.o.field]);
    };
    val.addEventListener('change', fill); fill();
    const go = el('button', 'btn', 'Set'); go.type = 'button';
    go.addEventListener('click', (e) => {
      const req = Object.assign({ [spec.key]: Number(val.value) }, spec.extra || {});
      for (const x of outs) req[x.o.field] = Number(x.sel.value);
      panelWrite('qos', e.currentTarget, s, spec.route, req, 'Set');
    });
    row.appendChild(field(spec.label, val));
    for (const x of outs) row.appendChild(field(x.o.label, x.sel));
    row.appendChild(go);
    row.appendChild(actGroup([actBtnConfirm('Put back the defaults', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/restore-map', { map: spec.restore }, 'Put back the defaults'), 'danger')]));
    body.appendChild(row);
  }

  const DSCP_VALUES = Array.from({ length: 64 }, (_, i) => i);
  const DSCP_OPTS = DSCP_VALUES.map((v) => ({ label: String(v), value: String(v) }));

  // The DSCP to DSCP maps: the override map (basic mode) and the out of
  // profile map (advanced mode). Every value maps to itself by default, so
  // the table lists only the values that are changed.
  function qosDscpRemap(s, body, p, spec) {
    const rows = spec.rows || [];
    const moved = rows.filter((m) => spec.outs.some((o) => m[o.field] != null && m[o.field] !== m.dscp));
    if (!s._ktReconcile) body.appendChild(subHead(spec.title, !rows.length ? 'the switch did not report this map'
      : moved.length ? spec.changedNote : spec.sameNote).node);
    if (moved.length) {
      mountInto(body, s, p, spec.id, ['DSCP in'].concat(spec.outs.map((o) => o.head)), moved.map((m) => ({
        key: 'r:' + m.dscp,
        cells: [{ v: String(m.dscp) }].concat(spec.outs.map((o) => (m[o.field] !== m.dscp ? { pill: 'idle', v: String(m[o.field]) } : { v: String(m[o.field]) })))
      })));
    }
    if (!s._ktReconcile && rows.length) {
      qosMapForm(s, body, { label: 'DSCP', key: 'dscp', values: DSCP_VALUES, rows,
        outs: spec.outs.map((o) => ({ field: o.field, label: o.label, opts: DSCP_OPTS, optsFor: spec.optsFor })),
        route: '/api/qos/dscp-remap', extra: { map: spec.map }, restore: spec.map });
    }
  }

  // ---- iSCSI (QoS > General > iSCSI on the switch) ----

  // Storage traffic to the targets listed gets the VLAN priority, DSCP and
  // queue set here, ahead of other traffic, while iSCSI is on.
  function qosIscsi(s, body, p, i) {
    if (!i) return;
    if (!s._ktReconcile) body.appendChild(subHead('iSCSI', 'With iSCSI on, storage traffic to the targets below gets the priority set here, so it goes ahead of other traffic.').node);
    const setProf = (field) => (v, btn) => panelWrite('qos', btn, s, '/api/qos/iscsi/profile',
      Object.assign({ vpt: i.vpt, dscp: i.dscp, queue: i.queue }, { [field]: Number(v) }), 'Set');
    mountSettings(body, s, p, 'qos:iscsi', [
      settingRow('iscsi', 'iSCSI', 'Gives storage traffic its own priority.',
        toggleCell(!!i.on, (btn) => panelWrite('qos', btn, s, '/api/qos/iscsi', { on: !i.on }, (i.on ? 'Turn off' : 'Turn on') + ' iSCSI'), { label: 'iSCSI' })),
      settingRow('iscsi-vpt', 'VLAN priority (VPT)', 'The 802.1p priority, 0 to 7, given to tagged iSCSI frames.',
        { cellNode: numberSet(i.vpt, 0, 7, setProf('vpt'), 'iSCSI VLAN priority'), sig: 'v:' + i.vpt }),
      settingRow('iscsi-dscp', 'DSCP', 'The DSCP value, 0 to 63, given to iSCSI frames.',
        { cellNode: numberSet(i.dscp, 0, 63, setProf('dscp'), 'iSCSI DSCP'), sig: 'd:' + i.dscp }),
      settingRow('iscsi-queue', 'Queue', 'The egress queue iSCSI frames go to.',
        { cellNode: selectSet(QUEUE_OPTS, String(i.queue), setProf('queue'), 'iSCSI queue'), sig: 'q:' + i.queue })
    ]);
    const flows = i.flows || [];
    if (flows.length) {
      mountInto(body, s, p, 'qos:iscsi-flows', ['TCP port', 'Target address', ''], flows.map((f) => ({
        key: 'f:' + f.index,
        cells: [{ v: String(f.port), mono: true }, { v: f.address === 'any' ? 'Any' : f.address, mono: f.address !== 'any' },
          { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/iscsi/flow/remove',
            { port: f.port, address: f.address }, 'Remove iSCSI target'), 'danger', 'Stop treating this target as iSCSI')]), sig: 'del' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No iSCSI target is listed.'));
    if (!s._ktReconcile) {
      const row = el('div', 'maint-row');
      const port = textInput('3260', '3260'); port.size = 6;
      const addr = textInput('', 'any'); addr.size = 16; addr.autocomplete = 'off';
      const add = el('button', 'btn', 'Add target'); add.type = 'button';
      add.addEventListener('click', (e) => {
        if (!qosNumOk(port, 'The TCP port')) return;
        panelWrite('qos', e.currentTarget, s, '/api/qos/iscsi/flow/add', { port: Number(port.value), address: addr.value.trim() || 'any' }, 'Add iSCSI target',
          () => { addr.value = ''; });
      });
      row.appendChild(field('TCP port', port));
      row.appendChild(field('Target address (empty for any)', addr));
      row.appendChild(add);
      body.appendChild(row);
    }
  }

  // ---- QoS advanced mode (read only) ----

  // Class maps sort traffic by ACL and say what to do with it; a policy map
  // lists class maps in order and is bound to ports coming in. These are
  // shown as the switch has them; they are made on the switch itself.
  const QOS_CLASS_ACTION = { 'set-dscp': 'Set DSCP', 'set-precedence': 'Set IP precedence', 'set-queue': 'Send to queue', 'set-cos': 'Set CoS', trust: 'Trust' };
  const QOS_POLICER_OVER = { none: 'Send anyway', drop: 'Drop', remark: 'Remark DSCP', 'explicit-remark': 'Remark DSCP', cascade: 'Next policer' };
  function qosAdvanced(s, body, p, a, mode) {
    if (!a) return;
    const classes = a.classes || [], policers = a.policers || [], policies = a.policies || [];
    const empty = !classes.length && !policers.length && !policies.length;
    if (!s._ktReconcile) {
      body.appendChild(subHead('Advanced mode', empty
        ? 'No class map, policer or policy map is set up. They take effect only with the mode set to Advanced.'
        : 'Class maps, policers and policy maps as the switch has them. They take effect only with the mode set to Advanced' +
          (mode === 'advanced' ? '.' : ', and the mode is not Advanced now.')).node);
    }
    if (empty) return;
    const polBy = {}, classBy = {};
    for (const x of policers) polBy[x.index] = x;
    for (const c of classes) classBy[c.index] = c;
    const polWords = (x) => x ? qosRate(x.cir) + ', burst ' + (x.cbs || 0).toLocaleString() + ' bytes' : '';
    if (classes.length) {
      mountInto(body, s, p, 'qos:classes', ['Class map', 'Matches', 'Action', 'Policer'], classes.map((c) => ({
        key: 'c:' + c.index,
        cells: [{ v: c.name, mono: true },
          { v: c.acls.length ? (c.acls.length > 1 ? (c.matchAll ? 'All of ' : 'Any of ') : '') + c.acls.join(', ') : 'Nothing' },
          { v: c.action && c.action !== 'none' ? (QOS_CLASS_ACTION[c.action] || c.action) + (c.action === 'trust' || c.value == null ? '' : ' ' + c.value) : 'None' },
          { v: c.policer ? (polBy[c.policer] ? polBy[c.policer].name + ' (' + polWords(polBy[c.policer]) + ')' : 'Policer ' + c.policer) : 'None' }]
      })));
    }
    if (policers.length) {
      mountInto(body, s, p, 'qos:policers', ['Policer', 'Kind', 'Rate', 'Over the rate'], policers.map((x) => ({
        key: 'p:' + x.index,
        cells: [{ v: x.name, mono: true }, { v: x.type === 'aggregate' ? 'Shared (aggregate)' : x.type === 'single' ? 'One class' : (x.type || '') },
          { v: polWords(x) }, { v: QOS_POLICER_OVER[x.exceed] || x.exceed || '' }]
      })));
    }
    if (policies.length) {
      const portsOf = {};
      for (const b of a.bindings || []) (portsOf[b.policy] = portsOf[b.policy] || []).push(portNameOf(s, b.ifIndex));
      mountInto(body, s, p, 'qos:policies', ['Policy map', 'Class maps, in order', 'Bound to'], policies.map((x) => ({
        key: 'm:' + x.index,
        cells: [{ v: x.name, mono: true },
          { v: x.classes.length ? x.classes.slice().sort((m, n) => m.priority - n.priority).map((m) => (classBy[m.class] || {}).name || 'Class ' + m.class).join(', ') : 'None' },
          { v: (portsOf[x.index] || []).join(', ') || 'No port', mono: !!portsOf[x.index] }]
      })));
    }
  }

  // ---- the panel ----

  function paintQosPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the QoS settings.')); return; }
    s._qosSet = s._qosSet || {};
    const st = s._qosSet;
    if (!s._ktReconcile) panelEnsure(s, 'qos');
    const d = st.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._qosShape !== shape) { s._ktStructural = true; return; }
    p._qosShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read the QoS settings: ' + d.error)); return; }

    // ---- mode and trust (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const sched = (d.scheduling || [])[0];
    const allEf = sched && sched.queues.every((q) => q.type === 'ef');
    const nowTrust = d.mode === 'advanced' ? d.advancedTrust : d.basicTrust;
    if (d.mode == null) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its QoS mode.'));
    } else {
      mountSettings(body, s, p, 'qos:global', [
        settingRow('mode', 'Mode', 'Off sends everything to one queue. Basic sorts each frame by the value it trusts. Advanced also uses the class maps and policy maps listed under Advanced mode.',
          { cellNode: selectSet(Object.keys(QOS_MODE_WORDS).map((k) => ({ label: QOS_MODE_WORDS[k], value: k })), d.mode,
            (v, btn) => panelWrite('qos', btn, s, '/api/qos/mode', { mode: v }, 'Change the QoS mode'), 'QoS mode'), sig: 'm:' + d.mode }),
        settingRow('trust', 'Trust', 'Which mark in a frame picks its queue: its 802.1p priority (CoS) or its IP priority (DSCP).',
          d.mode === 'disable' ? { v: 'Not used while QoS is off' }
            : { cellNode: selectSet(Object.keys(QOS_TRUST_WORDS).map((k) => ({ label: QOS_TRUST_WORDS[k], value: k })), nowTrust || '',
              (v, btn) => panelWrite('qos', btn, s, '/api/qos/trust', { trust: v }, 'Change the trust'), 'QoS trust'), sig: 't:' + d.mode + nowTrust }),
        settingRow('override', 'Override ingress DSCP', 'In basic mode with the trust on DSCP, rewrites the DSCP value of frames coming in, using the DSCP override map below.',
          d.dscpOverride == null ? { v: 'Not reported' }
            : (d.mode !== 'basic' || d.basicTrust !== 'dscp') && !d.dscpOverride ? { v: 'Needs basic mode with the trust on DSCP' }
              : toggleCell(!!d.dscpOverride, (btn) => panelWrite('qos', btn, s, '/api/qos/dscp-override', { on: !d.dscpOverride },
                (d.dscpOverride ? 'Turn off' : 'Turn on') + ' Override ingress DSCP'), { label: 'Override ingress DSCP' })),
        settingRow('queues', 'Queues', 'Each frame goes to one of 8 queues on the way out.',
          { v: sched ? (allEf ? 'Strict priority: queue 8 first' : 'Some queues share the line by weight') : 'Not reported' })
      ]);
    }

    // ---- ports ----
    sub('Ports', 'To change trust and rate limits for many ports at once, use Ports > Every port.');
    const ports = d.ports || [];
    mountInto(body, s, p, 'qos:ports', ['Port', 'Trust', 'Rate limit in', 'Shaper out', 'Queue shapers', ''], ports.map((r) => {
      const qs = (r.queueShaper && r.queueShaper.queues) || [];
      return {
        key: 'p:' + r.ifIndex,
        cells: [{ v: portNameOf(s, r.ifIndex), mono: true },
          onOffCell(!!r.trust),
          { v: r.rateLimit ? qosRate(r.rateLimit) : 'Off' },
          { v: r.shaper.on ? qosRate(r.shaper.cir) : 'Off' },
          { v: qs.length ? qs.map((x) => 'Queue ' + x.queue + ': ' + qosRate(x.cir)).join(', ') : 'None' },
          { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, portNameOf(s, r.ifIndex) + ' · QoS', [qosPortTab(s, r.ifIndex)], []))]), sig: 'chg' }]
      };
    }));

    // ---- CoS map ----
    const cos = d.cosMap || [];
    sub('CoS to queue', 'Which queue a frame goes to by its 802.1p priority, 0 to 7. A changed one is marked.');
    mountInto(body, s, p, 'qos:cos', ['CoS', 'Queue', 'Default'], cos.map((m) => ({
      key: 'c:' + m.cos,
      cells: [{ v: String(m.cos) }, (m.queue !== m.default ? { pill: 'idle', v: String(m.queue) } : { v: String(m.queue) }), { v: m.default == null ? '' : String(m.default) }]
    })));
    if (!s._ktReconcile && cos.length) {
      qosMapForm(s, body, { label: 'CoS', key: 'cos', values: cos.map((m) => m.cos), rows: cos,
        outs: [{ field: 'queue', label: 'Goes to', opts: QUEUE_OPTS }], route: '/api/qos/cos-map', restore: 'cos' });
    }

    // ---- DSCP map ----
    const dscp = d.dscpMap || [];
    const moved = dscp.filter((m) => m.default != null && m.queue !== m.default);
    sub('DSCP to queue', !dscp.length ? 'the switch did not report its DSCP map'
      : moved.length ? 'the values sent to a queue other than the default; every other value uses its default'
        : 'every DSCP value uses its default queue');
    if (moved.length) {
      mountInto(body, s, p, 'qos:dscp', ['DSCP', 'Queue', 'Default'], moved.map((m) => ({
        key: 'd:' + m.dscp,
        cells: [{ v: String(m.dscp) }, { pill: 'idle', v: String(m.queue) }, { v: String(m.default) }]
      })));
    }
    if (!s._ktReconcile && dscp.length) {
      qosMapForm(s, body, { label: 'DSCP', key: 'dscp', values: dscp.map((m) => m.dscp), rows: dscp,
        outs: [{ field: 'queue', label: 'Goes to', opts: QUEUE_OPTS }], route: '/api/qos/dscp-map', restore: 'dscp' });
    }

    // ---- iSCSI ----
    qosIscsi(s, body, p, d.iscsi);

    // ---- DSCP override (basic mode) ----
    qosDscpRemap(s, body, p, { title: 'DSCP override', id: 'qos:override', map: 'override', rows: d.dscpOverrideMap,
      outs: [{ field: 'to', head: 'DSCP out', label: 'Becomes' }],
      changedNote: 'With Override ingress DSCP on, a frame coming in with one of these DSCP values leaves with the new one. Every other value is kept.',
      sameNote: 'every DSCP value is kept as it is' });

    // ---- Out of profile DSCP (advanced mode) ----
    qosDscpRemap(s, body, p, { title: 'Out of profile DSCP', id: 'qos:policed', map: 'policed', rows: d.policedDscpMap,
      outs: [{ field: 'exceed', head: 'When it exceeds', label: 'When it exceeds' }, { field: 'violate', head: 'When it violates', label: 'When it violates' }],
      changedNote: 'In advanced mode, a policer set to remark gives traffic over its rate the new DSCP value here. Every other value is kept.',
      sameNote: 'a policer that remarks keeps every DSCP value as it is. The switch remarks only to a value that goes to the same queue',
      // .253 refuses a remark into another queue, so offer only the values
      // in the same queue as the one picked (the DSCP to queue map).
      optsFor: (v) => {
        const qOf = {};
        for (const m of dscp) qOf[m.dscp] = m.queue;
        return DSCP_OPTS.filter((o) => qOf[v] == null || qOf[Number(o.value)] === qOf[v]);
      } });

    // ---- class maps, policers and policy maps ----
    qosAdvanced(s, body, p, d.advanced, d.mode);
  }
