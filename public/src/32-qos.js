  // =================================================================
  // 32-qos.js: The QoS panel: the QoS mode and trust, trust, rate limit
  // and shapers per port, and the CoS and DSCP queue maps (switch-qos.js).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // IPv6 addressing. The data rides the server collection as `qos`
  // (module-collection.js).
  //
  // s._qosSet = { data, fetchedAt, loading, liveAt, collected }

  // The switch's QoS Mode and Trust Mode choices, in its order.
  const QOS_MODE_WORDS = { disable: 'Disable', basic: 'Basic', advanced: 'Advanced' };
  const QOS_TRUST_WORDS = { cos: 'CoS/802.1p', dscp: 'DSCP', 'cos-dscp': 'CoS/802.1p-DSCP' };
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

    // A port channel has no ingress rate limit: the switch keeps it in
    // storm control, which only a front-panel port has.
    const lagIf = isLagIfx(ifx);
    const sec = formSection('Trust and rates');
    const trust = selectInput([{ label: 'on', value: '1' }, { label: 'off', value: '0' }], row.trust ? '1' : '0');
    const limit = textInput(String(row.rateLimit || 0), '0'); limit.size = 10;
    const shape = textInput(String(row.shaper.on ? row.shaper.cir : 0), '0'); shape.size = 10;
    const burst = textInput(String(row.shaper.cbs || 128000), '128000'); burst.size = 10;
    sec.body.appendChild(field('QoS state (trust)', trust));
    if (!lagIf) sec.body.appendChild(field('Ingress rate limit (kb/s, 0 = off)', limit));
    sec.body.appendChild(field('Egress shaping rate (kb/s, 0 = off)', shape));
    sec.body.appendChild(field('Egress shaping burst (bytes)', burst));
    sec.body.appendChild(el('div', 'card-sub', 'Trust lets the port use the priority marked in each frame (basic mode). ' +
      (lagIf ? 'The shaper holds what goes out to the rate. Rates are 64 kb/s or more. A LAG has no ingress rate limit: set it on its member ports.'
        : 'The rate limit drops what comes in above the rate. The shaper holds what goes out to the rate. Rates are 64 kb/s or more.')));
    const { actions, apply } = applyActions('Apply');
    apply.addEventListener('click', (e) => {
      if (!qosNumOk(limit, 'The rate limit') || !qosNumOk(shape, 'The shaper rate') || !qosNumOk(burst, 'The burst size')) return;
      const steps = [];
      if ((trust.value === '1') !== !!row.trust) steps.push(['/api/qos/port-trust', { ifIndex: ifx, on: trust.value === '1' }]);
      if (!lagIf && Number(limit.value) !== (row.rateLimit || 0)) steps.push(['/api/qos/rate-limit', { ifIndex: ifx, rate: Number(limit.value) }]);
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
    // Hidden until on (A5): with iSCSI off, its priority and targets are not drawn.
    const flows = i.flows || [];
    if (gateMoved(s, p, 'iscsi', [!!i.on, flows.length])) return;
    if (!s._ktReconcile) body.appendChild(subHead('iSCSI', 'With iSCSI on, storage traffic to the targets below gets the priority set here, so it goes ahead of other traffic.').node);
    const setProf = (field) => (v, btn) => panelWrite('qos', btn, s, '/api/qos/iscsi/profile',
      Object.assign({ vpt: i.vpt, dscp: i.dscp, queue: i.queue }, { [field]: Number(v) }), 'Set');
    mountSettings(body, s, p, 'qos:iscsi', [
      settingRow('iscsi', 'iSCSI status', 'Gives storage traffic its own priority.',
        toggleCell(!!i.on, (btn) => panelWrite('qos', btn, s, '/api/qos/iscsi', { on: !i.on }, (i.on ? 'Turn off' : 'Turn on') + ' iSCSI'), { label: 'iSCSI status' }))
    ].concat(!i.on ? [] : [
      settingRow('iscsi-vpt', 'VPT assignment', 'The 802.1p priority (VPT) given to tagged iSCSI frames.',
        { cellNode: numberSet(i.vpt, 0, 7, setProf('vpt'), 'iSCSI CoS'), sig: 'v:' + i.vpt }),
      settingRow('iscsi-dscp', 'DSCP assignment', 'The DSCP value given to iSCSI frames.',
        { cellNode: numberSet(i.dscp, 0, 63, setProf('dscp'), 'iSCSI DSCP'), sig: 'd:' + i.dscp }),
      settingRow('iscsi-queue', 'Queue assignment', 'The queue iSCSI frames go out on. The switch\u2019s default is 7.',
        { cellNode: selectSet(QUEUE_OPTS, String(i.queue), setProf('queue'), 'iSCSI queue'), sig: 'q:' + i.queue })
    ]));
    if (!i.on) {
      if (!s._ktReconcile) body.appendChild(offNote('Turn on iSCSI to set its priority and the targets it serves', [flows.length && nOf(flows.length, 'target')]));
      return;
    }
    if (flows.length) {
      mountInto(body, s, p, 'qos:iscsi-flows', ['TCP port', 'Target IP address', ''], flows.map((f) => ({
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
      row.appendChild(field('Target address (blank for any)', addr));
      row.appendChild(add);
      body.appendChild(row);
    }
  }

  // ---- QoS advanced mode ----

  // Class maps sort traffic by ACL; a policy map lists class maps in order,
  // says what each does to its traffic (mark it, send it to a queue, police
  // it through an aggregate policer) and is bound to ports coming in.
  const QOS_CLASS_ACTION = { 'set-dscp': 'Set DSCP', 'set-precedence': 'Set IP precedence', 'set-queue': 'Send to queue', 'set-cos': 'Set CoS', trust: 'Trust' };
  const QOS_ACTION_OPTS = [{ label: 'Nothing', value: 'none' }, { label: 'Set DSCP', value: 'set-dscp' }, { label: 'Send to queue', value: 'set-queue' },
    { label: 'Set CoS', value: 'set-cos' }, { label: 'Trust the marks', value: 'trust' }];
  const QOS_POLICER_OVER = { none: 'Send anyway', drop: 'Drop', remark: 'Remark DSCP', 'explicit-remark': 'Remark DSCP', cascade: 'Next policer' };
  const QOS_EXCEED_OPTS = [{ label: 'Drop', value: 'drop' }, { label: 'Remark DSCP (out of profile map)', value: 'remark' }, { label: 'Send anyway', value: 'none' }];

  // One add form under a table: fields, then the button.
  function qosAddRow(body, fields, label, run) {
    const row = el('div', 'maint-row');
    for (const [name, ctl] of fields) row.appendChild(field(name, ctl));
    const btn = el('button', 'btn', label); btn.type = 'button';
    btn.addEventListener('click', (e) => run(e.currentTarget));
    row.appendChild(btn);
    body.appendChild(row);
  }
  const qosDelBtn = (s, url, body, what) => ({ cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('qos', e.currentTarget, s, url, body, 'Delete ' + what),
    'danger', 'Delete this ' + what)]), sig: 'del' });

  function qosAdvanced(s, body, p, d) {
    const a = d.advanced;
    if (!a) return;
    const mode = d.mode;
    const classes = a.classes || [], policers = a.policers || [], policies = a.policies || [], acls = a.acls || [];
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    // .253 refuses changes to these tables outside advanced mode, so the
    // forms and delete buttons show only in it.
    const edit = mode === 'advanced';
    sub('QoS Advanced Mode', edit ? 'Class maps, policers and policy maps are in use while the mode is Advanced.'
      : 'Class maps, policers and policy maps are used, and can be changed, only with the mode set to Advanced. The mode is ' + (QOS_MODE_WORDS[mode] || 'not Advanced') + ' now.');
    if (d.advancedPortsTrusted != null) {
      mountSettings(body, s, p, 'qos:adv-global', [
        settingRow('ports-trusted', 'Ports with no policy map', 'In advanced mode, a port with no policy map bound trusts the marks frames carry, or ignores them.',
          toggleCell(!!d.advancedPortsTrusted, (btn) => panelWrite('qos', btn, s, '/api/qos/ports-trusted', { on: !d.advancedPortsTrusted },
            (d.advancedPortsTrusted ? 'Stop trusting' : 'Trust') + ' ports with no policy map'),
            { label: 'Trust ports with no policy map', disabled: !edit && !d.advancedPortsTrusted }))
      ]);
    }
    const polBy = {}, classBy = {}, policyBy = {};
    for (const x of policers) polBy[x.index] = x;
    for (const c of classes) classBy[c.index] = c;
    for (const x of policies) policyBy[x.index] = x;
    const polWords = (x) => x ? qosRate(x.cir) + ', burst ' + (x.cbs || 0).toLocaleString() + ' bytes' : '';
    const aggs = policers.filter((x) => x.type === 'aggregate');

    // ---- aggregate policers ----
    sub('Aggregate Policer', 'A policer caps the traffic of the classes that use it at a rate. An aggregate policer is shared by every class it is given to.');
    if (policers.length) {
      mountInto(body, s, p, 'qos:policers', ['Policer', 'Kind', 'Rate', 'Over the rate', ''], policers.map((x) => ({
        key: 'p:' + x.index,
        cells: [{ v: x.name, mono: true }, { v: x.type === 'aggregate' ? 'Aggregate' : x.type === 'single' ? 'One class' : (x.type || '') },
          { v: polWords(x) }, { v: QOS_POLICER_OVER[x.exceed] || x.exceed || '' },
          x.type === 'aggregate' && edit ? qosDelBtn(s, '/api/qos/policer/delete', { index: x.index }, 'policer') : { v: '' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No policer is set up.'));
    if (!s._ktReconcile && edit) {
      const name = textInput('', 'voice-cap'); name.size = 16; name.autocomplete = 'off';
      const cir = textInput('', '20000'); cir.size = 9;
      const cbs = textInput('4096', 'bytes'); cbs.size = 9;
      const over = selectInput(QOS_EXCEED_OPTS, 'drop');
      qosAddRow(body, [['Name', name], ['Rate (kb/s)', cir], ['Burst (bytes)', cbs], ['Over the rate', over]], 'Add policer', (btn) => {
        if (!name.value.trim()) { toast('Enter a policer name.', 'error'); return; }
        if (!qosNumOk(cir, 'The rate') || !qosNumOk(cbs, 'The burst size')) return;
        panelWrite('qos', btn, s, '/api/qos/policer/add', { name: name.value.trim(), cir: Number(cir.value), cbs: Number(cbs.value), exceed: over.value },
          'Add policer', () => { name.value = ''; });
      });
    }

    // ---- class maps ----
    sub('Class Mapping', 'A class map picks out traffic by the ACLs it matches. ACLs are made under Access Control.');
    if (classes.length) {
      mountInto(body, s, p, 'qos:classes', ['Class map', 'Matches', ''], classes.map((c) => ({
        key: 'c:' + c.index,
        cells: [{ v: c.name, mono: true },
          { v: c.acls.length ? (c.acls.length > 1 ? (c.matchAll ? 'All of ' : 'Any of ') : '') + c.acls.join(', ') : 'Nothing' },
          edit ? qosDelBtn(s, '/api/qos/class/delete', { index: c.index }, 'class map') : { v: '' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No class map is set up.'));
    if (!s._ktReconcile && edit) {
      if (!acls.length) body.appendChild(el('div', 'card-sub', 'Make an ACL under Access Control first: a class map matches traffic by ACL.'));
      else {
        const name = textInput('', 'voice'); name.size = 16; name.autocomplete = 'off';
        const aclOpts = acls.map((x) => ({ label: x.name, value: x.name }));
        const acl1 = selectInput(aclOpts, aclOpts[0].value);
        const acl2 = selectInput([{ label: 'None', value: '' }].concat(aclOpts), '');
        const how = selectInput([{ label: 'Any of them', value: 'any' }, { label: 'All of them', value: 'all' }], 'any');
        qosAddRow(body, [['Name', name], ['ACL', acl1], ['Second ACL', acl2], ['Match', how]], 'Add class map', (btn) => {
          if (!name.value.trim()) { toast('Enter a class map name.', 'error'); return; }
          panelWrite('qos', btn, s, '/api/qos/class/add', { name: name.value.trim(), acls: [acl1.value].concat(acl2.value ? [acl2.value] : []), matchAll: how.value === 'all' },
            'Add class map', () => { name.value = ''; });
        });
      }
    }

    // ---- policy maps ----
    sub('Policy Table', 'A policy map holds class maps in order and says what to do with each one’s traffic. Bind it to ports below.');
    const portsOf = {};
    for (const b of a.bindings || []) (portsOf[b.policy] = portsOf[b.policy] || []).push(portNameOf(s, b.ifIndex));
    if (policies.length) {
      mountInto(body, s, p, 'qos:policies', ['Policy map', 'Bound to', ''], policies.map((x) => ({
        key: 'm:' + x.index,
        cells: [{ v: x.name, mono: true }, { v: (portsOf[x.index] || []).join(', ') || 'No port', mono: !!portsOf[x.index] },
          portsOf[x.index] || !edit ? { v: '' } : qosDelBtn(s, '/api/qos/policy/delete', { index: x.index }, 'policy map')]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No policy map is set up.'));
    if (!s._ktReconcile && edit) {
      const name = textInput('', 'edge-in'); name.size = 16; name.autocomplete = 'off';
      qosAddRow(body, [['Name', name]], 'Add policy map', (btn) => {
        if (!name.value.trim()) { toast('Enter a policy map name.', 'error'); return; }
        panelWrite('qos', btn, s, '/api/qos/policy/add', { name: name.value.trim() }, 'Add policy map', () => { name.value = ''; });
      });
    }

    // ---- the class maps in each policy map ----
    const members = [];
    for (const x of policies) for (const m of x.classes.slice().sort((i, j) => i.priority - j.priority)) members.push({ policy: x, m });
    if (policies.length) {
      sub('Policy Class Maps', 'The class maps in each policy map, in order, and what each does. A class map can be in one policy map.');
      if (members.length) {
        mountInto(body, s, p, 'qos:policy-classes', ['Policy map', 'Class map', 'Action', 'Policer', ''], members.map(({ policy, m }) => {
          const c = classBy[m.class] || {};
          return {
            key: 'pc:' + policy.index + ':' + m.class,
            cells: [{ v: policy.name, mono: true }, { v: c.name || 'Class ' + m.class, mono: true },
              { v: c.action && c.action !== 'none' ? (QOS_CLASS_ACTION[c.action] || c.action) + (c.action === 'trust' || c.value == null ? '' : ' ' + c.value) : 'Nothing' },
              { v: c.policer ? (polBy[c.policer] ? polBy[c.policer].name : 'Policer ' + c.policer) : 'None', mono: !!polBy[c.policer] },
              edit ? { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/policy/class/remove',
                { policy: policy.index, class: m.class }, 'Take the class map out'), 'danger', 'Take this class map out of the policy map')]), sig: 'rm' } : { v: '' }]
          };
        }));
      } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No policy map holds a class map yet.'));
      if (!s._ktReconcile && edit && classes.length) {
        const pol = selectInput(policies.map((x) => ({ label: x.name, value: String(x.index) })), String(policies[0].index));
        const cls = selectInput(classes.map((c) => ({ label: c.name, value: String(c.index) })), String(classes[0].index));
        const act = selectInput(QOS_ACTION_OPTS, 'set-dscp');
        const val = textInput('', '46'); val.size = 5;
        const lim = selectInput([{ label: 'None', value: '0' }].concat(aggs.map((x) => ({ label: x.name, value: String(x.index) }))), '0');
        const showVal = () => { val.disabled = act.value === 'none' || act.value === 'trust'; };
        act.addEventListener('change', showVal); showVal();
        qosAddRow(body, [['Policy map', pol], ['Class map', cls], ['Action', act], ['Value', val], ['Policer', lim]], 'Set', (btn) => {
          const b = { policy: Number(pol.value), class: Number(cls.value), action: act.value, policer: Number(lim.value) };
          if (!val.disabled) { if (!qosNumOk(val, 'The value')) return; b.value = Number(val.value); }
          panelWrite('qos', btn, s, '/api/qos/policy/class', b, 'Set the class map in the policy map');
        });
      }

      // ---- binding ----
      if (!s._ktReconcile && edit) {
        const ports = d.ports || [];
        if (ports.length) {
          const port = selectInput(ports.map((r) => ({ label: portNameOf(s, r.ifIndex), value: String(r.ifIndex) })), String(ports[0].ifIndex));
          const pm = selectInput([{ label: 'None', value: '0' }].concat(policies.map((x) => ({ label: x.name, value: String(x.index) }))), '0');
          const sync = () => { const r = ports.find((x) => String(x.ifIndex) === port.value); pm.value = String((r && r.policyIn) || 0); };
          port.addEventListener('change', sync); sync();
          sub('Policy Binding', 'The policy map a port applies to the traffic coming in.');
          qosAddRow(body, [['Port', port], ['Policy map', pm]], 'Bind', (btn) =>
            panelWrite('qos', btn, s, '/api/qos/policy/bind', { port: Number(port.value), policy: Number(pm.value) }, 'Bind the policy map'));
        }
      }
    }
  }

  // ---- VLAN ingress rate limit (QoS > General) ----

  function qosVlanRates(s, body, p, rates) {
    if (!rates) return;
    if (!s._ktReconcile) body.appendChild(subHead('VLAN Ingress Rate Limit', 'Caps the traffic coming in on a VLAN, across every port in it.').node);
    if (rates.length) {
      mountInto(body, s, p, 'qos:vlan-rates', ['VLAN', 'Rate', 'Burst', ''], rates.map((r) => ({
        key: 'v:' + r.vlan,
        cells: [{ v: String(r.vlan), mono: true }, { v: r.on ? qosRate(r.cir) : 'Off' }, { v: (r.cbs || 0).toLocaleString() + ' bytes' },
          { cellNode: actGroup([actBtnConfirm('Remove', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/vlan-rate', { vlan: r.vlan, cir: 0 },
            'Remove the VLAN rate limit'), 'danger', 'Remove this rate limit')]), sig: 'rm' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No VLAN has a rate limit.'));
    if (!s._ktReconcile) {
      const vlan = textInput('', '10'); vlan.size = 5;
      const cir = textInput('', '50000'); cir.size = 9;
      const cbs = textInput('4096', 'bytes'); cbs.size = 9;
      qosAddRow(body, [['VLAN', vlan], ['Rate (kb/s)', cir], ['Burst (bytes)', cbs]], 'Set rate limit', (btn) => {
        if (!qosNumOk(vlan, 'The VLAN') || !qosNumOk(cir, 'The rate') || !qosNumOk(cbs, 'The burst size')) return;
        panelWrite('qos', btn, s, '/api/qos/vlan-rate', { vlan: Number(vlan.value), cir: Number(cir.value), cbs: Number(cbs.value) }, 'Set the VLAN rate limit');
      });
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
    // The mode is in the shape: the advanced mode heading's note names it.
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready:' + d.mode);
    if (s._ktReconcile && p._qosShape !== shape) { s._ktStructural = true; return; }
    p._qosShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the QoS settings: ' + d.error))); return; }

    // ---- mode and trust (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const sched = (d.scheduling || [])[0];
    const allEf = sched && sched.queues.every((q) => q.type === 'ef');
    const nowTrust = d.mode === 'advanced' ? d.advancedTrust : d.basicTrust;
    // Hidden until on (A5): what a QoS mode uses shows only in that mode.
    // Off hides the trust and the queue maps; the DSCP override is basic
    // mode's, the class maps and policers advanced mode's. One line at the
    // end names what is hidden and what in it is not the default.
    const qosOn = d.mode != null && d.mode !== 'disable';
    const basic = d.mode === 'basic', adv = d.mode === 'advanced';
    const overrideShown = d.dscpOverride != null && (d.dscpOverride || (basic && d.basicTrust === 'dscp'));
    const cosMoved = (d.cosMap || []).filter((m) => m.default != null && m.queue !== m.default).length;
    const dscpMoved = (d.dscpMap || []).filter((m) => m.default != null && m.queue !== m.default).length;
    const ovMoved = (d.dscpOverrideMap || []).filter((m) => m.to != null && m.to !== m.dscp).length;
    const polMoved = (d.policedDscpMap || []).filter((m) => (m.exceed != null && m.exceed !== m.dscp) || (m.violate != null && m.violate !== m.dscp)).length;
    const a = d.advanced || {};
    const advKept = [(a.classes || []).length && nOf((a.classes || []).length, 'class map'), (a.policers || []).length && nOf((a.policers || []).length, 'policer'),
      (a.policies || []).length && nOf((a.policies || []).length, 'policy map'), polMoved && nOf(polMoved, 'out of profile DSCP value') + ' changed'];
    const hidden = !qosOn ? { lead: 'Set the mode to Basic or Advanced to see the trust, the queue maps and the DSCP maps',
      kept: [cosMoved && nOf(cosMoved, 'CoS value') + ' sent to another queue', dscpMoved && nOf(dscpMoved, 'DSCP value') + ' sent to another queue',
        ovMoved && nOf(ovMoved, 'DSCP override') , ...advKept] }
      : basic ? { lead: 'Set the mode to Advanced to see the class maps, policers and policy maps', kept: advKept }
        : adv ? { lead: 'Set the mode to Basic to see the DSCP override map', kept: [ovMoved && nOf(ovMoved, 'DSCP override')] } : null;
    if (gateMoved(s, p, 'qos', hidden)) return;
    if (d.mode == null) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its QoS mode.'));
    } else {
      // The switch's QoS Properties, Global Settings, Queue and TCP
      // Congestion Avoidance pages, in its order.
      sub('QoS Properties', '');
      mountSettings(body, s, p, 'qos:global', [
        settingRow('mode', 'QoS mode', 'Disable sends everything to one queue. Basic sorts each frame by the value it trusts. Advanced also uses the class maps and policy maps listed under QoS Advanced Mode.',
          { cellNode: choiceSet(Object.keys(QOS_MODE_WORDS).map((k) => ({ label: QOS_MODE_WORDS[k], value: k })), d.mode,
            (v, btn) => panelWrite('qos', btn, s, '/api/qos/mode', { mode: v }, 'Change the QoS mode'), 'QoS mode'), sig: 'm:' + d.mode })
      ]);
      if (qosOn) {
        sub('Global Settings', '');
        mountSettings(body, s, p, 'qos:trust', [
          settingRow('trust', 'Trust mode', 'Which mark in a frame picks its queue: its 802.1p priority (CoS) or its IP priority (DSCP).',
            { cellNode: choiceSet(Object.keys(QOS_TRUST_WORDS).map((k) => ({ label: QOS_TRUST_WORDS[k], value: k })), nowTrust || '',
              (v, btn) => panelWrite('qos', btn, s, '/api/qos/trust', { trust: v }, 'Change the trust mode'), 'Trust mode'), sig: 't:' + d.mode + nowTrust })
        ].concat(!overrideShown ? [] : [
          // Override works only in basic mode with the trust on DSCP (A5: shown only then, or while it is on).
          settingRow('override', 'Override ingress DSCP', 'Rewrites the DSCP value of frames coming in, using the DSCP override table below.',
            toggleCell(!!d.dscpOverride, (btn) => panelWrite('qos', btn, s, '/api/qos/dscp-override', { on: !d.dscpOverride },
              (d.dscpOverride ? 'Turn off' : 'Turn on') + ' Override ingress DSCP'), { label: 'Override ingress DSCP' }))
        ]));
        sub('Queue', '');
        mountSettings(body, s, p, 'qos:queue', [
          settingRow('queues', 'Scheduling method', 'Each frame goes to one of 8 queues on the way out. Queue 1 has the lowest priority, queue 8 the highest.',
            { v: sched ? (allEf ? 'Strict priority: queue 8 first' : 'Some queues share the line by weight (WRR)') : 'Not reported' })
        ]);
      }
      sub('TCP Congestion Avoidance', '');
      mountSettings(body, s, p, 'qos:tcp', [
        settingRow('tcp', 'TCP congestion avoidance', 'Drops TCP frames early and at random as queues fill, so TCP senders slow down before a queue overflows. A change takes effect at the next restart.' +
          (d.tcpCongestion && d.tcpCongestion.on !== d.tcpCongestion.afterReboot ? ' It is ' + (d.tcpCongestion.on ? 'on' : 'off') + ' until then.' : ''),
          !d.tcpCongestion ? { v: 'Not reported' } : toggleCell(!!d.tcpCongestion.afterReboot, (btn) => panelWrite('qos', btn, s, '/api/qos/tcp-congestion',
            { on: !d.tcpCongestion.afterReboot }, (d.tcpCongestion.afterReboot ? 'Turn off' : 'Turn on') + ' TCP congestion avoidance'), { label: 'TCP congestion avoidance' }))
      ]);
    }

    // ---- ports ----
    sub('Interface Settings', 'To change trust and rate limits on many ports at once, use + Change ports on the Interface Settings card.');
    const ports = d.ports || [];
    mountInto(body, s, p, 'qos:ports', ['Interface', 'QoS state (trust)', 'Ingress rate limit', 'Egress shaping rate', 'Egress shaping per queue', ''], ports.map((r) => {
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
    const cos = qosOn ? (d.cosMap || []) : [];
    if (qosOn) sub('CoS/802.1p to Queue', 'Which queue a frame goes to by its 802.1p priority, 0 to 7. A changed one is marked.');
    if (qosOn) mountInto(body, s, p, 'qos:cos', ['802.1p', 'Output queue', 'Default'], cos.map((m) => ({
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
    if (qosOn) sub('DSCP to Queue', !dscp.length ? 'the switch did not report its DSCP map'
      : moved.length ? 'the values sent to a queue other than the default; every other value uses its default'
        : 'every DSCP value uses its default queue');
    if (qosOn && moved.length) {
      mountInto(body, s, p, 'qos:dscp', ['Ingress DSCP', 'Output queue', 'Default'], moved.map((m) => ({
        key: 'd:' + m.dscp,
        cells: [{ v: String(m.dscp) }, { pill: 'idle', v: String(m.queue) }, { v: String(m.default) }]
      })));
    }
    if (!s._ktReconcile && qosOn && dscp.length) {
      qosMapForm(s, body, { label: 'DSCP', key: 'dscp', values: dscp.map((m) => m.dscp), rows: dscp,
        outs: [{ field: 'queue', label: 'Goes to', opts: QUEUE_OPTS }], route: '/api/qos/dscp-map', restore: 'dscp' });
    }

    // ---- VLAN ingress rate limit and iSCSI (QoS > General) ----
    qosVlanRates(s, body, p, d.vlanRates);
    qosIscsi(s, body, p, d.iscsi);

    // ---- DSCP override (basic mode) ----
    if (basic) qosDscpRemap(s, body, p, { title: 'DSCP Override Table', id: 'qos:override', map: 'override', rows: d.dscpOverrideMap,
      outs: [{ field: 'to', head: 'DSCP out', label: 'Becomes' }],
      changedNote: 'With Override ingress DSCP on, a frame coming in with one of these DSCP values leaves with the new one. Every other value is kept.',
      sameNote: 'every DSCP value is kept as it is' });

    // ---- Out of profile DSCP (advanced mode) ----
    if (adv) qosDscpRemap(s, body, p, { title: 'Out of Profile DSCP Mapping', id: 'qos:policed', map: 'policed', rows: d.policedDscpMap,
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
    if (adv) qosAdvanced(s, body, p, d);
    if (hidden && !s._ktReconcile) body.appendChild(offNote(hidden.lead, hidden.kept));
  }
