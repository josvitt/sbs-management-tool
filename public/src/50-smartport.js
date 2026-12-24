  // =================================================================
  // 50-smartport.js: the Smartport pages the switch's own web page has
  // (Smartport): Properties, Smartport Type Settings and Interface Settings.
  // Three cards drawn from one server-side reader (SERVER_PANELS
  // `smartport`, reads/smartport.go).
  // =================================================================

  // s._smartport = { data, ... }
  // data = { admin: 'enabled'|'disabled'|'controlled', oper, busy,
  //   learning: { cdp, lldp }, telephonyOui, cdpOn, lldpOn,
  //   types: [{ type, status: 'enabled'|'disabled'|'default', macro, builtin,
  //     params: [{ name, value }] }],
  //   ports: [{ ifIndex, auto, type, learnt, persistent, method }] }
  // supported is false (and nothing else is read) on a switch without Auto Smartport.

  // The Smartport types, in the switch's order, with the switch's names.
  const SPT_TYPES = [['unknown', 'Unknown'], ['default', 'Default'], ['printer', 'Printer'], ['desktop', 'Desktop'], ['guest', 'Guest'],
    ['server', 'Server'], ['host', 'Host'], ['ipCamera', 'IP Camera'], ['ipPhone', 'IP Phone'], ['ipPhoneDesktop', 'IP Phone + Desktop'],
    ['switch', 'Switch'], ['router', 'Router'], ['ap', 'Wireless Access Point']];
  const sptWord = (t) => (SPT_TYPES.find((x) => x[0] === t) || [t, t || 'Unknown'])[1];
  // The types Auto Smartport can detect (Properties), in the page's order.
  const SPT_DETECT = ['host', 'ipPhone', 'ipPhoneDesktop', 'switch', 'router', 'ap'];
  // What each built-in macro parameter is, as the switch's page says.
  const SPT_PARAM_WORDS = {
    $native_vlan: 'The untag VLAN which will be configured on the port',
    $voice_vlan: 'The voice VLAN ID',
    $max_hosts: 'The maximum number of allowed devices on the port'
  };
  const onWord = (v) => (v == null ? 'Not reported' : (v ? 'Enabled' : 'Disabled'));
  // The same in a table cell, where a value the switch did not report is blank.
  const onCell = (v) => (v == null ? '' : (v ? 'Enabled' : 'Disabled'));
  const macroKind = (t) => (t.builtin ? 'Built-in Macro' : 'User Defined Macro');

  // How a port got its type, in the switch's words.
  function sptMethod(r) {
    if (r.method === 'configuration') return 'Static';
    if (r.auto === false) return 'Disable';
    if (r.method === 'persistency') return 'Persistent';
    return 'Auto Smartport';
  }

  // The Smartport Application a port has: auto, disable, or its static type.
  function sptApplication(r) {
    if (r.method === 'configuration' && r.type && r.type !== 'default' && r.type !== 'unknown') return r.type;
    return r.auto === false ? 'disable' : 'auto';
  }

  // The Smartport data, or null after saying why there is none.
  function sptReady(s, body, p, what) {
    const d = readerReady(s, body, p, 'smartport', what);
    if (!d) return null;
    if (d.supported === false) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch does not report Auto Smartport.')); return null; }
    return d;
  }

  function paintSmartportPropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = sptReady(s, body, p, 'the Smartport properties');
    if (!d) return;
    if (!s._ktReconcile && d.telephonyOui != null) {
      body.appendChild(el('div', 'card-sub', 'Telephony OUI is currently ' + (d.telephonyOui ? 'enabled' : 'disabled') +
        '. Auto Smartport and Telephony OUI are mutually exclusive.'));
    }
    const set = (payload, what) => (v, btn) => panelWrite('smartport', btn, s, '/api/smartport/properties', payload(v), what);
    const learning = ['cdp', 'lldp'].filter((k) => d.learning && d.learning[k]);
    const detect = SPT_DETECT.filter((t) => { const x = (d.types || []).find((y) => y.type === t); return x && x.status === 'enabled'; });
    mountSettings(body, s, p, 'spt:props', [
      settingRow('admin', 'Administrative Auto Smartport', 'Enable by Auto Voice VLAN turns Auto Smartport on while the Auto Voice VLAN is on.',
        d.admin == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Disable', value: 'disabled' }, { label: 'Enable', value: 'enabled' },
          { label: 'Enable by Auto Voice VLAN', value: 'controlled' }], d.admin, set((v) => ({ admin: v }), 'Set Auto Smartport'), 'Administrative Auto Smartport',
          { confirm: { danger: true, confirmText: 'Tap again to set it', explain: 'Turning Auto Smartport on runs a macro on every port whose device it knows, the uplink to another switch included. That can change the uplink and cut this app off from the switch.' } }), sig: 'adm:' + d.admin }),
      settingRow('oper', 'Operational Auto Smartport', '', { v: onWord(d.oper) }),
      settingRow('learning', 'Auto Smartport Device Detection Method', 'How Auto Smartport learns what is on each port.',
        { cellNode: checksSet([{ label: 'CDP', value: 'cdp' }, { label: 'LLDP', value: 'lldp' }], learning,
          set((v) => ({ learning: { cdp: v.indexOf('cdp') >= 0, lldp: v.indexOf('lldp') >= 0 } }), 'Set the detection method'), 'Auto Smartport Device Detection Method'), sig: 'learn:' + learning.join(',') }),
      settingRow('cdp', 'Operational CDP Status', '', { v: onWord(d.cdpOn) }),
      settingRow('lldp', 'Operational LLDP Status', '', { v: onWord(d.lldpOn) }),
      settingRow('detect', 'Auto Smartport Device Detection', 'The kinds of device Auto Smartport sets a port up for when it finds one.',
        { cellNode: checksSet(SPT_DETECT.map((t) => ({ label: sptWord(t), value: t })), detect,
          set((v) => { const o = {}; for (const t of SPT_DETECT) o[t] = v.indexOf(t) >= 0; return { detect: o }; }, 'Set the devices Auto Smartport detects'),
          'Auto Smartport Device Detection', { confirm: { danger: true, confirmText: 'Tap again to set it', explain: 'While Auto Smartport is on, a device type turned on here gets its macro on every port where one is found, an uplink to another switch included.' } }), sig: 'det:' + detect.join(',') })
    ]);
  }

  // The Edit form of a Smartport type: its macro and the values of its
  // macro's parameters, or Restore Defaults.
  function sptTypeTab(s, t) {
    return { label: 'Smartport Type Settings', fill: (pane) => {
      const sec = formSection(sptWord(t.type));
      sec.body.appendChild(field('Port Type', el('span', 'set-value', sptWord(t.type))));
      sec.body.appendChild(field('Macro Name', el('span', 'set-value', t.macro || 'N/A')));
      sec.body.appendChild(field('Macro Type', el('span', 'set-value', macroKind(t))));
      pane.appendChild(sec.sec);
      const ps = formSection('Macro Parameters');
      const boxes = [];
      const params = (t.params || []).slice(0, 3);
      params.forEach((x, i) => {
        ps.body.appendChild(field('Parameter ' + (i + 1) + ' Name', el('span', 'set-value', x.name)));
        const box = textInput(x.value); box.maxLength = 32; box.size = 20;
        ps.body.appendChild(field('Parameter ' + (i + 1) + ' Value', box));
        ps.body.appendChild(field('Parameter ' + (i + 1) + ' Description', el('span', 'set-value', SPT_PARAM_WORDS[x.name] || x.name), 'snmp-field field-wide'));
        boxes.push([x, box]);
      });
      if (!params.length) ps.body.appendChild(el('div', 'card-sub', 'This macro has no parameters.'));
      pane.appendChild(ps.sec);
      if (!params.length) return;
      const restore = el('button', 'btn btn-small', 'Restore Defaults'); restore.type = 'button';
      const { actions, apply } = applyActions('Apply', { extra: [restore] });
      apply.addEventListener('click', (e) => {
        const params = {};
        for (const [x, box] of boxes) if (box.value.trim() !== x.value) params[x.name] = box.value.trim();
        if (!Object.keys(params).length) { closePopoutOf(pane)(); return; }
        if (Object.values(params).some((v) => !v)) { toast('Each parameter needs a value, up to 32 characters.', 'error'); return; }
        panelWrite('smartport', e.currentTarget, s, '/api/smartport/type', { type: t.type, params }, 'Change the ' + sptWord(t.type) + ' macro parameters', closePopoutOf(pane));
      });
      restore.addEventListener('click', (e) => panelWrite('smartport', e.currentTarget, s, '/api/smartport/type', { type: t.type, restore: true },
        'Restore the ' + sptWord(t.type) + ' macro parameters', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Auto Smartport applies the macro again to the ports it gave this type. Ports set to this type by hand keep what they have.'));
    } };
  }

  function paintSmartportTypesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = sptReady(s, body, p, 'the Smartport types');
    if (!d) return;
    if (!s._ktReconcile) body.appendChild(subHead('Smartport Type Setting Table', '').node);
    const cell = (t, i, k) => { const x = (t.params || [])[i]; return { v: x ? x[k] : '' , mono: k === 'name' }; };
    mountInto(body, s, p, 'spt:types', ['Smartport Type', 'Macro Name', 'Macro Type', 'Parameter 1 Name', 'Parameter 1 Value',
      'Parameter 2 Name', 'Parameter 2 Value', 'Parameter 3 Name', 'Parameter 3 Value', ''], (d.types || []).map((t) => ({
      key: 'st:' + t.type,
      cells: [{ v: sptWord(t.type) }, { v: t.macro || '', mono: true }, { v: macroKind(t) },
        cell(t, 0, 'name'), cell(t, 0, 'value'), cell(t, 1, 'name'), cell(t, 1, 'value'), cell(t, 2, 'name'), cell(t, 2, 'value'),
        { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, sptWord(t.type) + ' · Smartport type', [sptTypeTab(s, t)], []), null, 'Change the ' + sptWord(t.type) + ' macro parameters')]),
          sig: 'st:' + JSON.stringify([t.macro, t.builtin, t.params]) }]
    })));
  }

  const SPT_APPS = [{ label: 'Auto Smartport', value: 'auto' }, { label: 'Disable', value: 'disable' }].concat(SPT_TYPES.slice(2).map(([value, label]) => ({ label, value })));

  function openSmartportPorts(s, rows) {
    editSeveral(s, 'smartport', 'Edit Smartport Interface Settings', 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), [
      { id: 'application', label: 'Smartport Application', opts: SPT_APPS, list: true }, { id: 'persistent', label: 'Persistent Status', opts: ON_OFF }],
    (want) => rows.map((r) => [r, Object.assign(want.application && want.application !== sptApplication(r) ? { application: want.application } : {}, onOffDiff(r, want, ['persistent']))])
      .filter(([, b]) => Object.keys(b).length).map(([r, b]) => ['/api/smartport/interface', Object.assign({ ifIndex: r.ifIndex }, b)]),
    { warn: farNote(s, rows.map((r) => r.ifIndex), 'faces another switch. A Smartport type runs a macro on it, which can cut this app off from the switch.'),
      confirm: { when: (want) => !!want.application, explain: 'A type’s macro runs on each of these at once and changes its VLANs.' } });
  }

  // The Edit form of a port's or LAG's Smartport settings.
  function sptInterfaceTab(s, r, name) {
    return { label: 'Interface Settings', fill: (pane) => {
      const sec = formSection(name);
      sec.body.appendChild(field('Smartport Type', el('span', 'set-value', sptWord(r.type))));
      const was = sptApplication(r);
      const app = selectInput(SPT_APPS, was);
      sec.body.appendChild(field('Smartport Application', app));
      sec.body.appendChild(field('Smartport Application Method', el('span', 'set-value', sptMethod(r))));
      const pers = checkPick([{ value: 'on', label: 'Enable' }], r.persistent ? ['on'] : [], 'Persistent Status');
      sec.body.appendChild(field('Persistent Status', pers.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: r.ifIndex };
        if (app.value !== was) body.application = app.value;
        const on = pers.values().length > 0;
        if (on !== !!r.persistent) body.persistent = on;
        if (Object.keys(body).length === 1) { closePopoutOf(pane)(); return; }
        panelWrite('smartport', e.currentTarget, s, '/api/smartport/interface', body, 'Change Smartport on ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A type picked here is applied at once and kept when the link goes down. Persistent keeps the type Auto Smartport gave the port when the device goes away.'));
    } };
  }

  const SPT_REAPPLY = [{ label: 'All Switches, Routers and Wireless Access Points', value: 'all' }, { label: 'All Switches', value: 'switch' },
    { label: 'All Routers', value: 'router' }, { label: 'All Wireless Access Points', value: 'ap' }];

  function paintSmartportIfPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = sptReady(s, body, p, 'the Smartport interface settings');
    if (!d) return;
    if (!s._ktReconcile) {
      const ctl = onceSet(SPT_REAPPLY, (v, btn) => panelWrite('smartport', btn, s, '/api/smartport/reapply', { which: v }, 'Reapply the Smartport macros'), 'Reapply Smartport Macro',
        { explain: 'The macro runs again on those ports, an uplink to another switch included, which can cut this app off from the switch.' });
      mountSettings(body, s, p, 'spt:reapply', [settingRow('reapply', 'Reapply Smartport Macro',
        'Runs the macro again on the ports of these types, so they join VLANs made since it last ran.', { cellNode: ctl, sig: 'reapply' })]);
      if (d.oper != null) body.appendChild(el('div', 'card-sub', 'The operational Auto Smartport status is ' + (d.oper ? 'enabled' : 'disabled') + '.'));
      body.appendChild(subHead('Interface Settings Table', '').node);
    }
    mountInto(body, s, p, 'spt:if', ['Interface', 'Interface Status', 'Smartport Type', 'Smartport Application Method', 'Persistent Status', ''], (d.ports || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      return {
        key: 'si:' + r.ifIndex,
        cells: [{ v: name }, r.auto == null ? { v: '' } : { pill: r.auto ? 'ok' : 'idle', v: onCell(r.auto) }, { v: sptWord(r.type) }, { v: sptMethod(r) }, { v: onCell(r.persistent) },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · Smartport', [sptInterfaceTab(s, r, name)], []), null, 'Change Smartport on ' + name)]),
            sig: 'si:' + JSON.stringify([r.auto, r.type, r.method, r.persistent]) }]
      };
    }), { filter: [{ label: 'Smartport Type', kind: 'select' }],
      editMany: (keys) => openSmartportPorts(s, rowsOf(d.ports, keys, (r) => 'si:' + r.ifIndex)) });
  }
