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

  function buildQosPort(s, ifx, pane, only) {
    const d = (s._qosSet && s._qosSet.data) || {};
    const row = (d.ports || []).find((x) => x.ifIndex === ifx);
    if (!row) { pane.appendChild(el('div', 'card-sub', 'The switch reported no QoS settings for this port.')); return; }
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    // A port channel has no ingress rate limit: the switch keeps it in
    // storm control, which only a front-panel port has.
    const lagIf = isLagIfx(ifx);
    const sec = formSection('Trust and rates');
    const trust = wordsInput([{ label: 'Enable', value: '1' }, { label: 'Disable', value: '0' }], row.trust ? '1' : '0');
    const limit = textInput(String(row.rateLimit || 0), '0'); limit.size = 10;
    const shape = textInput(String(row.shaper.on ? row.shaper.cir : 0), '0'); shape.size = 10;
    const burst = textInput(String(row.shaper.cbs || 128000), '128000'); burst.size = 10;
    if (only === 'cos') {
      const cos = selectInput(COS_OPTS, String(row.defaultCos == null ? 0 : row.defaultCos));
      sec.body.appendChild(field('Default CoS', cos));
      sec.body.appendChild(el('div', 'card-sub', 'The priority given to frames that arrive without a VLAN tag. 7 is the highest.'));
      const one = applyActions('Apply');
      one.apply.addEventListener('click', (e) => {
        if (Number(cos.value) === row.defaultCos) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('qos', e.currentTarget, s, '/api/qos/port-cos', { ifIndex: ifx, cos: Number(cos.value) }, 'Apply', done);
      });
      sec.body.appendChild(one.actions);
      pane.appendChild(sec.sec);
      return;
    }
    sec.body.appendChild(field('QoS state', trust));
    if (only === 'trust') {
      sec.body.appendChild(el('div', 'card-sub', 'With it on, the port uses the priority marked in each frame (basic mode).'));
      const one = applyActions('Apply');
      one.apply.addEventListener('click', (e) => {
        if ((trust.value === '1') === !!row.trust) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('qos', e.currentTarget, s, '/api/qos/port-trust', { ifIndex: ifx, on: trust.value === '1' }, 'Apply', done);
      });
      sec.body.appendChild(one.actions);
      pane.appendChild(sec.sec);
      return;
    }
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

  function qosPortTab(s, ifx, only) {
    return { label: 'QoS', fill: (pane) => panelLoaded(s, 'qos', pane, () => buildQosPort(s, ifx, pane, only)) };
  }

  // A map as the switch's page has it: one row per value, with a list for
  // what it goes to, four columns of them for the 64 DSCP values, and Restore
  // Defaults in the heading. spec: { id, title, note, label, key (the value's
  // field in the rows and the request), rows, outs: [{ field, head, opts }],
  // optsFor(value), cols, route, extra, restore (the map's name for
  // /api/qos/restore-map) }.
  function qosMapTable(s, body, p, spec) {
    if (!s._ktReconcile) {
      body.appendChild(subHead(spec.title, spec.note, !spec.rows.length || !s.target ? null : actBtnConfirm('Restore Defaults',
        (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/restore-map', { map: spec.restore }, 'Put back the defaults'), null, 'Put every value of this map back to its default')).node);
    }
    if (!spec.rows.length) return;
    const cols = spec.cols || 1;
    const deep = Math.ceil(spec.rows.length / cols);
    const cell = (m) => {
      const pick = {};
      return spec.outs.map((o) => {
        const opts = spec.optsFor ? spec.optsFor(m[spec.key]) : o.opts;
        const node = selectSet(opts, m[o.field], (v, btn) => {
          const req = Object.assign({ [spec.key]: m[spec.key] }, spec.extra || {});
          for (const x of spec.outs) req[x.field] = Number(pick[x.field].value);
          return panelWrite('qos', btn, s, spec.route, req, 'Set ' + spec.label + ' ' + m[spec.key]);
        }, spec.label + ' ' + m[spec.key] + ': ' + o.head);
        pick[o.field] = node.querySelector('select');
        return { cellNode: node, sig: 'q:' + m[o.field] + ':' + opts.map((x) => x.value).join() };
      });
    };
    const head = [spec.head].concat(spec.outs.map((o) => o.head));
    mountInto(body, s, p, spec.id, Array.from({ length: cols }, () => head).flat(), Array.from({ length: deep }, (_, r) => ({
      key: 'm:' + r,
      cells: Array.from({ length: cols }, (__, c) => spec.rows[c * deep + r]).flatMap((m) => (m ? [{ v: String(m[spec.key]) }].concat(cell(m)) : head.map(() => ({ v: '' }))))
    })), { cls: 'map-table' });
  }

  const DSCP_VALUES = Array.from({ length: 64 }, (_, i) => i);
  const DSCP_OPTS = DSCP_VALUES.map((v) => ({ label: String(v), value: String(v) }));

  // The DSCP to DSCP maps: the override map (basic mode) and the out of
  // profile map (advanced mode). Every value maps to itself by default, so
  // the table lists only the values that are changed.
  function qosDscpRemap(s, body, p, spec) {
    const rows = spec.rows || [];
    qosMapTable(s, body, p, { id: spec.id, title: spec.title, note: rows.length ? spec.note : 'the switch did not report this map', label: 'DSCP', head: 'Ingress DSCP',
      key: 'dscp', rows, cols: spec.outs.length > 1 ? 2 : 4, outs: spec.outs.map((o) => ({ field: o.field, head: o.head, opts: DSCP_OPTS })), optsFor: spec.optsFor,
      route: '/api/qos/dscp-remap', extra: { map: spec.map }, restore: spec.map });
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
        { cellNode: numberSet(i.vpt, 0, 7, setProf('vpt'), 'VPT assignment'), sig: 'v:' + i.vpt }),
      settingRow('iscsi-dscp', 'DSCP assignment', 'The DSCP value given to iSCSI frames.',
        { cellNode: numberSet(i.dscp, 0, 63, setProf('dscp'), 'DSCP assignment'), sig: 'd:' + i.dscp }),
      settingRow('iscsi-queue', 'Queue assignment', 'The queue iSCSI frames go out on. The switch\u2019s default is 7.',
        { cellNode: selectSet(QUEUE_OPTS, String(i.queue), setProf('queue'), 'iSCSI queue'), sig: 'q:' + i.queue })
    ]));
    if (!i.on) {
      if (!s._ktReconcile) body.appendChild(offNote('Turn on iSCSI to set its priority and the targets it serves', [flows.length && nOf(flows.length, 'target')]));
      return;
    }
    if (!s._ktReconcile) body.appendChild(subHead('iSCSI Flow Table', '', s.target ? [restoreBtn('Restore Default Flows', 'Removes every target added by hand and puts back the switch’s own: TCP 860 and 3260 at any address.',
      (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/iscsi/flow/restore-defaults', {}, 'Restore the default iSCSI flows'))] : []).node);
    if (flows.length) {
      mountInto(body, s, p, 'qos:iscsi-flows', ['TCP port', 'Target IP address', 'Flow type', ''], flows.map((f) => ({
        key: 'f:' + f.index,
        cells: [{ v: String(f.port), mono: true }, { v: f.address === 'any' ? 'Any' : f.address, mono: f.address !== 'any' }, { v: (f.port === 860 || f.port === 3260) && f.address === 'any' ? 'Default' : 'Static' },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/iscsi/flow/remove',
            { port: f.port, address: f.address }, 'Remove iSCSI target'), 'danger', 'Stop treating this target as iSCSI')]), sig: 'del' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No iSCSI target is listed.'));
    if (!s._ktReconcile) {
      const port = numberBox('3260', 1, 65535, 'TCP port');
      const addr = textInput('', '192.0.2.10'); addr.size = 16; addr.autocomplete = 'off'; addr.setAttribute('aria-label', 'Target IP address, user defined');
      const which = choicePick([{ label: 'Any', value: 'any' }, { label: 'User Defined', value: 'user' }], 'any', 'Target IP address');
      which.node.appendChild(addr);
      const sync = () => { addr.disabled = which.value() !== 'user'; };
      which.onChange(sync); sync();
      addDialog(s, body, 'Add iSCSI flow', [['TCP port', port, rangeHint(1, 65535)], ['Target IP address', which.node]], (btn) => {
        if (!qosNumOk(port, 'The TCP port')) return;
        if (which.value() === 'user' && !addr.value.trim()) { toast('Enter the target’s IP address, or choose Any.', 'error'); return; }
        panelWrite('qos', btn, s, '/api/qos/iscsi/flow/add', { port: Number(port.value), address: which.value() === 'user' ? addr.value.trim() : 'any' }, 'Add iSCSI flow');
      });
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
    sub('Aggregate Policer Table', 'A policer caps the traffic of the classes that use it at a rate. An aggregate policer is shared by every class it is given to.');
    if (policers.length) {
      mountInto(body, s, p, 'qos:policers', ['Aggregate policer name', 'Type', 'Ingress CIR', 'Exceed action', ''], policers.map((x) => ({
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
      addDialog(s, body, 'Add aggregate policer', [['Aggregate policer name', name], ['Ingress committed information rate (CIR), kbits/sec', cir], ['Ingress committed burst size (CBS), bytes', cbs], ['Exceed action', over]], (btn) => {
        if (!name.value.trim()) { toast('Enter a policer name.', 'error'); return; }
        if (!qosNumOk(cir, 'The rate') || !qosNumOk(cbs, 'The burst size')) return;
        panelWrite('qos', btn, s, '/api/qos/policer/add', { name: name.value.trim(), cir: Number(cir.value), cbs: Number(cbs.value), exceed: over.value },
          'Add policer', () => { name.value = ''; });
      });
    }

    // ---- class maps ----
    sub('Class Mapping Table', 'A class map picks out traffic by the ACLs it matches. ACLs are made under Access Control.');
    if (classes.length) {
      mountInto(body, s, p, 'qos:classes', ['Class map name', 'ACLs', ''], classes.map((c) => ({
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
        const how = wordsInput([{ label: 'Any of them', value: 'any' }, { label: 'All of them', value: 'all' }], 'any');
        addDialog(s, body, 'Add class map', [['Class map name', name], ['ACL', acl1], ['Second ACL', acl2], ['Match', how]], (btn) => {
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
      mountInto(body, s, p, 'qos:policies', ['Policy map name', 'Bound to', ''], policies.map((x) => ({
        key: 'm:' + x.index,
        cells: [{ v: x.name, mono: true }, { v: (portsOf[x.index] || []).join(', ') || 'No port', mono: !!portsOf[x.index] },
          portsOf[x.index] || !edit ? { v: '' } : qosDelBtn(s, '/api/qos/policy/delete', { index: x.index }, 'policy map')]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No policy map is set up.'));
    if (!s._ktReconcile && edit) {
      const name = textInput('', 'edge-in'); name.size = 16; name.autocomplete = 'off';
      addDialog(s, body, 'Add policy map', [['New policy name', name]], (btn) => {
        if (!name.value.trim()) { toast('Enter a policy map name.', 'error'); return; }
        panelWrite('qos', btn, s, '/api/qos/policy/add', { name: name.value.trim() }, 'Add policy map', () => { name.value = ''; });
      });
    }

    // ---- the class maps in each policy map ----
    const members = [];
    for (const x of policies) for (const m of x.classes.slice().sort((i, j) => i.priority - j.priority)) members.push({ policy: x, m });
    if (policies.length) {
      sub('Policy Class Map Table', 'The class maps in each policy map, in order, and what each does. A class map can be in one policy map.');
      if (members.length) {
        mountInto(body, s, p, 'qos:policy-classes', ['Policy name', 'Class map name', 'Action type', 'Aggregate policer', ''], members.map(({ policy, m }) => {
          const c = classBy[m.class] || {};
          return {
            key: 'pc:' + policy.index + ':' + m.class,
            cells: [{ v: policy.name, mono: true }, { v: c.name || 'Class ' + m.class, mono: true },
              { v: c.action && c.action !== 'none' ? (QOS_CLASS_ACTION[c.action] || c.action) + (c.action === 'trust' || c.value == null ? '' : ' ' + c.value) : 'Nothing' },
              { v: c.policer ? (polBy[c.policer] ? polBy[c.policer].name : 'Policer ' + c.policer) : 'None', mono: !!polBy[c.policer] },
              edit ? { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/policy/class/remove',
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
        addDialog(s, body, 'Add policy class map', [['Policy name', pol], ['Class map name', cls], ['Action type', act], ['New value', val], ['Aggregate policer', lim]], (btn) => {
          const b = { policy: Number(pol.value), class: Number(cls.value), action: act.value, policer: Number(lim.value) };
          if (!val.disabled) { if (!qosNumOk(val, 'The value')) return; b.value = Number(val.value); }
          panelWrite('qos', btn, s, '/api/qos/policy/class', b, 'Set the class map in the policy map');
        });
      }

      // ---- binding ----
      if (edit) {
        const ports = d.ports || [];
        if (ports.length) {
          sub('Policy Binding Table', 'The policy map a port applies to the traffic coming in.');
          const pName = (n) => (policyBy[n] ? policyBy[n].name : 'None');
          const open = (ids) => {
            const pm = choicePick([{ label: 'None', value: '0' }].concat(policies.map((x) => ({ label: x.name, value: String(x.index) }))), String((ports.find((x) => x.ifIndex === ids[0]) || {}).policyIn || 0), 'Input policy');
            fieldsDialog(s, 'Policy binding', [ids.length > 1 && ['Interface', el('span', 'mono', ids.map((i) => portNameOf(s, i)).join(', '))], ['Input policy', pm.node]], (btn) =>
              panelWriteAll('qos', btn, s, ids.map((i) => ['/api/qos/policy/bind', { port: i, policy: Number(pm.value()) }]), 'Bind the policy map'));
          };
          mountInto(body, s, p, 'qos:binding', ['Interface', 'Input policy', ''], ports.map((r) => ({
            key: 'b:' + r.ifIndex, cells: [{ v: portNameOf(s, r.ifIndex), mono: true }, { v: pName(r.policyIn) },
              { cellNode: actGroup([actBtn('Edit', () => open([r.ifIndex]), null, 'Choose the policy map for this interface')]), sig: 'ed:' + r.policyIn + ':' + policies.length }]
          })), { editMany: (keys) => open(keys.map((k) => Number(k.slice(2)))) });
        }
      }
    }
  }

  // ---- VLAN ingress rate limit (QoS > General) ----

  function qosVlanRates(s, body, p, rates) {
    if (!rates) return;
    if (gateMoved(s, p, 'vlanrates', !!rates.length)) return;
    if (!s._ktReconcile) body.appendChild(subHead('VLAN Ingress Rate Limit Table', 'Caps the traffic coming in on a VLAN, across every port in it.').node);
    const form = (r) => {
      const ids = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => n > 0);
      const vlan = r ? el('span', null, vlanLabel(s, r.vlan)) : selectInput(ids.map((v) => ({ label: vlanLabel(s, v), value: String(v) })), String(ids[0]));
      if (!r) vlan.setAttribute('aria-label', 'VLAN ID');
      const cir = numberBox(r ? r.cir : 1000, 3, 57982058, 'Committed information rate');
      const cbs = numberBox(r && r.cbs ? r.cbs : 3000, 3000, 19173960, 'Committed burst size');
      return [[['VLAN ID', vlan], ['Committed information rate (CIR), kbits/sec', cir, rangeHint(3, 57982058, 3)], ['Committed burst size (CBS), bytes', cbs, rangeHint(3000, 19173960, 3000)]], (btn) => {
        if (!cir.value || !cir.checkValidity() || !cbs.value || !cbs.checkValidity()) { toast('Enter the rate and burst size within the ranges shown.', 'error'); return; }
        panelWrite('qos', btn, s, '/api/qos/vlan-rate', { vlan: r ? r.vlan : Number(vlan.value), cir: Number(cir.value), cbs: Number(cbs.value) }, 'Set the VLAN rate limit');
      }];
    };
    addDialog(s, body, 'Add VLAN rate limit', ...form(null));
    if (rates.length) {
      mountInto(body, s, p, 'qos:vlan-rates', ['VLAN ID', 'CIR', 'CBS', ''], rates.map((r) => ({
        key: 'v:' + r.vlan,
        cells: [{ v: String(r.vlan), mono: true }, { v: r.on ? qosRate(r.cir) : 'Off' }, { v: (r.cbs || 0).toLocaleString() + ' bytes' },
          { cellNode: actGroup([actBtn('Edit', () => fieldsDialog(s, 'VLAN ' + r.vlan + ' · rate limit', ...form(r)), null, 'Change this rate limit'),
            actBtnConfirm('Delete', (e) => panelWrite('qos', e.currentTarget, s, '/api/qos/vlan-rate', { vlan: r.vlan, cir: 0 },
              'Remove the VLAN rate limit'), 'danger', 'Remove this rate limit')]), sig: 'rm:' + r.cir + ':' + r.cbs }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No VLAN has a rate limit.'));
  }

  // ---- the panel ----

  // The Queue page: each queue Strict Priority or WRR with its weight, all
  // eight one change. The share of WRR bandwidth follows the boxes.
  function qosQueueTable(s, body, p, qs) {
    const rows = qs.map((q) => {
      const name = 'choice-queue-' + s.id + '-' + q.queue;
      const radio = (value, label) => {
        const r = el('input'); r.type = 'radio'; r.name = name; r.value = value; r.checked = q.type === value;
        r.setAttribute('aria-label', 'Queue ' + q.queue + ': ' + label);
        const c = el('span', 'set-ctl'); c.appendChild(r);
        return { r, c };
      };
      const ef = radio('ef', 'Strict Priority'), wrr = radio('wrr', 'WRR');
      const weight = numberBox(q.weight == null ? q.queue : q.weight, 1, 255, 'Queue ' + q.queue + ': WRR weight');
      weight.className = 'set-num';
      const wc = el('span', 'set-ctl'); wc.appendChild(weight);
      return { q, ef, wrr, weight, wc, share: el('span', 'mono') };
    });
    const sync = () => {
      const sum = rows.reduce((n, x) => n + (x.wrr.r.checked ? Number(x.weight.value) || 0 : 0), 0);
      for (const x of rows) {
        x.weight.disabled = !x.wrr.r.checked;
        x.share.textContent = x.wrr.r.checked && sum ? (100 * Number(x.weight.value) / sum).toFixed(1) + '%' : '\u2014';
      }
    };
    const value = () => rows.map((x) => (x.wrr.r.checked ? { queue: x.q.queue, type: 'wrr', weight: Number(x.weight.value) } : { queue: x.q.queue, type: 'ef' }));
    const nodes = rows.flatMap((x) => [x.ef.c, x.wrr.c, x.wc]);
    for (const n of nodes) { n.addEventListener('change', sync); n.addEventListener('input', sync); }
    stagedTogether(nodes, {
      value,
      send: (v, btn) => {
        const bad = rows.find((x) => x.wrr.r.checked && !(x.weight.value !== '' && x.weight.checkValidity()));
        if (bad) { toast('Queue ' + bad.q.queue + '\u2019s WRR weight must be a whole number from 1 to 255.', 'error'); bad.weight.focus(); return null; }
        return panelWrite('qos', btn, s, '/api/qos/schedule', { queues: v }, 'Set the queue scheduling');
      },
      reset: () => {
        for (const x of rows) { x.ef.r.checked = x.q.type !== 'wrr'; x.wrr.r.checked = x.q.type === 'wrr'; x.weight.value = String(x.q.weight == null ? x.q.queue : x.q.weight); }
        sync();
      }
    });
    sync();
    const sig = JSON.stringify(qs);
    mountInto(body, s, p, 'qos:queue', ['Queue', 'Strict Priority', 'WRR', 'WRR weight', '% of WRR bandwidth'], rows.map((x) => ({
      key: 'q:' + x.q.queue,
      cells: [{ v: String(x.q.queue), mono: true }, { cellNode: x.ef.c, sig }, { cellNode: x.wrr.c, sig }, { cellNode: x.wc, sig }, { cellNode: x.share, sig }]
    })));
  }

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
        const qs = (sched && sched.queues) || [];
        if (!qs.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report how its queues are scheduled.')); } else {
          qosQueueTable(s, body, p, qs);
          if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Queue 1 has the lowest priority, queue 8 has the highest priority.'));
        }
      }
      sub('TCP Congestion Avoidance', '');
      mountSettings(body, s, p, 'qos:tcp', [
        settingRow('tcp', 'TCP congestion avoidance', 'Drops TCP frames early and at random as queues fill, so TCP senders slow down before a queue overflows. A change takes effect at the next restart.' +
          (d.tcpCongestion && d.tcpCongestion.on !== d.tcpCongestion.afterReboot ? ' It is ' + (d.tcpCongestion.on ? 'on' : 'off') + ' until then.' : ''),
          !d.tcpCongestion ? { v: 'Not reported' } : toggleCell(!!d.tcpCongestion.afterReboot, (btn) => panelWrite('qos', btn, s, '/api/qos/tcp-congestion',
            { on: !d.tcpCongestion.afterReboot }, (d.tcpCongestion.afterReboot ? 'Turn off' : 'Turn on') + ' TCP congestion avoidance'), { label: 'TCP congestion avoidance' }))
      ]);
    }

    // ---- the queue maps ----
    const dscp = d.dscpMap || [];
    const queueNote = 'Queue 1 has the lowest priority, queue 8 has the highest priority.';
    if (qosOn) {
      const outs = [{ field: 'queue', head: 'Output Queue', opts: QUEUE_OPTS }];
      qosMapTable(s, body, p, { id: 'qos:cos', title: 'CoS/802.1p to Queue', note: queueNote, label: '802.1p', head: '802.1p', key: 'cos', rows: d.cosMap || [], outs,
        route: '/api/qos/cos-map', restore: 'cos' });
      qosMapTable(s, body, p, { id: 'qos:dscp', title: 'DSCP to Queue', note: dscp.length ? queueNote : 'the switch did not report its DSCP map', label: 'DSCP', head: 'Ingress DSCP',
        key: 'dscp', rows: dscp, cols: 4, outs, route: '/api/qos/dscp-map', restore: 'dscp' });
    }

    // ---- VLAN ingress rate limit and iSCSI (QoS > General) ----
    qosVlanRates(s, body, p, d.vlanRates);
    qosIscsi(s, body, p, d.iscsi);

    // ---- DSCP override (basic mode) ----
    if (basic) qosDscpRemap(s, body, p, { title: 'DSCP Override Table', id: 'qos:override', map: 'override', rows: d.dscpOverrideMap,
      outs: [{ field: 'to', head: 'Egress DSCP' }],
      note: 'With Override ingress DSCP on, a frame coming in with a DSCP value leaves with the one set for it here.' });

    // ---- Out of profile DSCP (advanced mode) ----
    if (adv) qosDscpRemap(s, body, p, { title: 'Out of Profile DSCP Mapping', id: 'qos:policed', map: 'policed', rows: d.policedDscpMap,
      outs: [{ field: 'exceed', head: 'When it exceeds' }, { field: 'violate', head: 'When it violates' }],
      note: 'A policer set to remark gives traffic over its rate the DSCP value set here. The switch remarks only to a value that goes to the same queue.',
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
