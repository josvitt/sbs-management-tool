  // =================================================================
  // 49-snmp-engine.js: the switch's SNMP > Engine ID page: the local
  // engine ID (the switch's own, none, or one typed in) and the remote
  // engine IDs of the servers it sends SNMPv3 informs to. One card from a
  // server-side reader (SERVER_PANELS `snmpengine`, reads/snmpengine.go).
  // =================================================================

  // data = { state: 'default'|'none'|'user', localId, engineId,
  //          remote: [{ key, address, engineId }], v3Users }
  const ENGINE_STATES = { default: 'Use Default', none: 'None', user: 'User Defined' };

  function engineHexInput(value) {
    const i = textInput(value || '', '800000090300AABBCCDDEEFF');
    i.maxLength = 64; i.size = 40; i.spellcheck = false; i.autocomplete = 'off';
    i.classList.add('mono');
    return i;
  }

  function localEngineTab(s, d) {
    return { label: 'Local Engine ID', fill: (pane) => {
      const sec = formSection('Local Engine ID');
      const id = engineHexInput(d.state === 'user' ? d.localId : '');
      id.setAttribute('aria-label', 'User Defined engine ID');
      const pick = radioPick([{ value: 'default', label: 'Use Default' }, { value: 'none', label: 'None' },
        { value: 'user', label: 'User Defined', extra: id }], d.state || 'default', 'Local Engine ID');
      sec.body.appendChild(field('Local Engine ID', pick.node));
      sec.body.appendChild(el('div', 'card-sub', '10 to 64 hexadecimal characters. The default is made from the switch’s MAC address.' +
        ' With None the switch has no engine ID, which SNMPv3 needs.'));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const mode = pick.value();
        if (mode === d.state && mode !== 'user') { closePopoutOf(pane)(); return; }
        panelWrite('snmpengine', e.currentTarget, s, '/api/snmp/engine/local', { mode, engineId: id.value.trim() }, 'Set the local engine ID', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'SNMPv3 users and SNMPv3 notification recipients are tied to the engine ID: after a change, ' +
        (d.v3Users ? 'the switch’s ' + d.v3Users + ' SNMPv3 user' + (d.v3Users === 1 ? '' : 's') + ' must be made again.' : 'any made before must be made again.')));
    } };
  }

  function remoteEngineTab(s, row) {
    return { label: 'Remote Engine ID', fill: (pane) => {
      const sec = formSection(row ? 'Remote engine ' + row.address : 'New remote engine ID');
      const addr = textInput(row ? row.address : '', '192.0.2.20 or 2001:db8::20');
      addr.maxLength = 39; addr.size = 30; addr.setAttribute('aria-label', 'Server IP Address');
      if (row) addr.disabled = true;
      sec.body.appendChild(field('Server IP Address', addr));
      const id = engineHexInput(row ? row.engineId : '');
      id.setAttribute('aria-label', 'Engine ID');
      sec.body.appendChild(field('Engine ID', id));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Add');
      apply.addEventListener('click', (e) => {
        const engineId = id.value.trim();
        if (row) {
          if (engineId.toUpperCase() === row.engineId) { closePopoutOf(pane)(); return; }
          panelWrite('snmpengine', e.currentTarget, s, '/api/snmp/engine/remote/change', { key: row.key, engineId }, 'Change the engine ID of ' + row.address, closePopoutOf(pane));
          return;
        }
        panelWrite('snmpengine', e.currentTarget, s, '/api/snmp/engine/remote', { address: addr.value.trim(), engineId }, 'Add a remote engine ID', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The engine ID of an SNMPv3 server the switch sends informs to, 10 to 64 hexadecimal characters. A global IPv4 or IPv6 address.'));
    } };
  }

  function paintSnmpEnginePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'snmpengine', 'the engine ID');
    if (!d) return;
    const word = ENGINE_STATES[d.state] || 'Not reported';
    mountSettings(body, s, p, 'snmpengine:local', [
      settingRow('local', 'Local Engine ID', word + (d.engineId && d.state !== 'none' ? ': ' + d.engineId : '') + '.',
        s.target ? { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, 'Local Engine ID', [localEngineTab(s, d)], []), null, 'Change the local engine ID')]),
          sig: [d.state, d.engineId, d.v3Users].join('|') } : { v: '' })
    ]);
    const list = d.remote || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Remote Engine ID Table', '', s.target ? [headBtn('+ Add', () => openTabbedPopout(s, 'Add remote engine ID', [remoteEngineTab(s, null)], []), 'Add a remote engine ID')] : []).node);
    }
    mountInto(body, s, p, 'snmpengine:remote', ['IP Address', 'Engine ID', ''], list.map((r) => ({
      key: 're:' + r.key,
      cells: [{ v: r.address, mono: true }, { v: r.engineId || '', mono: true },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Remote engine ' + r.address, [remoteEngineTab(s, r)], []), null, 'Change this server’s engine ID'),
          actBtnConfirm('Delete', (e) => panelWrite('snmpengine', e.currentTarget, s, '/api/snmp/engine/remote/delete', { key: r.key }, 'Delete the engine ID of ' + r.address), 'danger', 'Delete this row')]),
          sig: 're:' + JSON.stringify(r) }]
    })), { cls: 'wrap-mono' });
    if (!s._ktReconcile) { p._reNone = el('div', 'card-sub', 'No remote engine ID yet.'); body.appendChild(p._reNone); }
    if (p._reNone) p._reNone.hidden = list.length > 0;
  }
  SHARES_READER.snmpengine = ['snmpengine']; KEYED_PANELS.add('snmpengine');
