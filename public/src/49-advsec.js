  // =================================================================
  // 49-advsec.js: the advanced Security pages the switch's own web page
  // has: RADIUS Server (eight pages), Dynamic Authorization Server, Key
  // Management, Secure Sensitive Data Management, SSH Client, FIPS,
  // Supplicant Credentials, Locked Clients, Web Authentication
  // Customization and Certificate Settings. Drawn from one server-side
  // reader (SERVER_PANELS `advsec`, reads/advsec.go); CA Certificate
  // Settings reads its long list when it is shown
  // (/api/advsec/ca-certificates). The two SSD pages are in 49-ssd.js, Web
  // Authentication Customization in 49-webauth.js. A key or a password is only ever typed
  // here and sent: the switch shows its MD5 digest, never the key.
  // =================================================================

  // Each page's painter, by page key. Every one reads the `advsec` reader.
  const ADVSEC_PAGES = {
    radsrvglobal: (s, b, p) => paintRadSrvGlobalPanel(s, b, p), radsrvkeys: (s, b, p) => paintRadSrvKeysPanel(s, b, p),
    radsrvgroups: (s, b, p) => paintRadSrvGroupsPanel(s, b, p), radsrvusers: (s, b, p) => paintRadSrvUsersPanel(s, b, p),
    radsrvacct: (s, b, p) => paintRadSrvAcctPanel(s, b, p), radsrvrej: (s, b, p) => paintRadSrvRejPanel(s, b, p),
    radsrvunk: (s, b, p) => paintRadSrvUnkPanel(s, b, p), radsrvstats: (s, b, p) => paintRadSrvStatsPanel(s, b, p),
    das: (s, b, p) => paintDasPanel(s, b, p), keychain: (s, b, p) => paintKeyChainPanel(s, b, p),
    keysettings: (s, b, p) => paintKeySettingsPanel(s, b, p), ssdprops: (s, b, p) => paintSsdPropsPanel(s, b, p),
    ssdrules: (s, b, p) => paintSsdRulesPanel(s, b, p), sshcauth: (s, b, p) => paintSshcAuthPanel(s, b, p),
    sshcserver: (s, b, p) => paintSshcServerPanel(s, b, p), sshcpw: (s, b, p) => paintSshcPasswordPanel(s, b, p),
    sshcalg: (s, b, p) => paintSshcAlgPanel(s, b, p), fips: (s, b, p) => paintFipsPanel(s, b, p),
    supplicant: (s, b, p) => paintSupplicantPanel(s, b, p), locked: (s, b, p) => paintLockedPanel(s, b, p),
    webauth: (s, b, p) => paintWebAuthPanel(s, b, p), cacert: (s, b, p) => paintCaCertPanel(s, b, p),
    carevoke: (s, b, p) => paintCaRevokePanel(s, b, p), d1xvlan: (s, b, p) => paintVlanAuthPanel(s, b, p)
  };
  for (const k of Object.keys(ADVSEC_PAGES)) { SHARES_READER[k] = ['advsec']; KEYED_PANELS.add(k); }

  const asOn = (v) => (v == null ? 'Not reported' : (v ? 'Enabled' : 'Disabled'));
  const asOr = (v, none) => (v == null || v === '' ? (none || '') : String(v));
  const asWrite = (s, btn, url, payload, label, done) => panelWrite('advsec', btn, s, url, payload, label, done);
  const asData = (s, body, p, what) => readerReady(s, body, p, 'advsec', what);

  // A table's "nothing yet" line, kept in step with the rows.
  function asNone(body, s, p, name, text, empty) {
    if (!s._ktReconcile) { p[name] = el('div', 'card-sub', text); body.appendChild(p[name]); }
    if (p[name]) p[name].hidden = !empty;
  }

  // A secret's box: a password field that is never filled from the switch.
  function secretBox(label, max) {
    const b = el('input'); b.type = 'password'; b.autocomplete = 'new-password'; b.maxLength = max;
    b.setAttribute('aria-label', label);
    return b;
  }

  // A popout with a form section, an Apply that sends what build() returns
  // ({ url, payload, label } or null to stay), and a closing note.
  function asFormTab(s, label, title, fill, note) {
    return { label, fill: (pane) => {
      const sec = formSection(title);
      const send = fill(sec.body, pane);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const w = send();
        if (!w) return;
        asWrite(s, e.currentTarget, w.url, w.payload, w.label, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      if (note) pane.appendChild(el('div', 'card-sub', note));
    } };
  }
  const asOpen = (s, title, tab) => openTabbedPopout(s, title, [tab], []);

  // ---- RADIUS Server Global Settings ----
  function paintRadSrvGlobalPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the RADIUS server settings');
    if (!d) return;
    const g = d.radiusServer || {};
    const t = g.traps || {};
    const put = (k) => (v, btn) => asWrite(s, btn, '/api/advsec/radius-server', { [k]: v }, 'Change the RADIUS server');
    mountSettings(body, s, p, 'radsrv:global', [
      settingRow('on', 'RADIUS Server Status', 'The switch answers RADIUS requests itself, from its own users and groups.', toggleCell(g.enabled, put('enabled').bind(null, !g.enabled), { label: 'RADIUS Server Status' })),
      settingRow('auth', 'Authentication Port', 'The UDP port it takes requests on. Default: 1812.', { cellNode: numberSet(g.authPort, 1, 59999, put('authPort'), 'Authentication port'), sig: 'a:' + g.authPort }),
      settingRow('acct', 'Accounting Port', 'The UDP port it takes accounting on. Default: 1813.', { cellNode: numberSet(g.acctPort, 1, 59999, put('acctPort'), 'Accounting port'), sig: 'c:' + g.acctPort })
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('Trap Settings').node);
    mountSettings(body, s, p, 'radsrv:traps', [
      settingRow('tAcct', 'RADIUS Accounting Traps', 'A trap for each accounting start and stop.', toggleCell(t.accounting, put('trapAccounting').bind(null, !t.accounting), { label: 'RADIUS accounting traps' })),
      settingRow('tFail', 'RADIUS Authentication Failure Traps', 'A trap for each sign-in the server refuses.', toggleCell(t.authFailure, put('trapAuthFailure').bind(null, !t.authFailure), { label: 'RADIUS authentication failure traps' })),
      settingRow('tOK', 'RADIUS Authentication Success Traps', 'A trap for each sign-in it accepts.', toggleCell(t.authSuccess, put('trapAuthSuccess').bind(null, !t.authSuccess), { label: 'RADIUS authentication success traps' }))
    ]);
  }

  // The key a list falls back on, as the switch's page has it: Keep existing
  // default key, None, or a new one in plain text.
  function defaultKeySet(s, md5, title, url, noneBody) {
    const what = title.toLowerCase();
    return formSet({ fill: (pane) => {
      const key = secretBox('Key, plaintext', 128);
      const pick = radioPick([{ value: 'keep', label: md5 ? 'Keep existing default key (' + md5 + ')' : 'None' }]
        .concat(md5 ? [{ value: 'none', label: 'None' }] : [], [{ value: 'plain', label: 'Plaintext', extra: key }]), 'keep', title);
      pane.appendChild(pick.node);
      const warn = cleartextWarning(s, 'the key');
      if (warn) { warn.hidden = true; pick.onChange(() => { warn.hidden = pick.value() !== 'plain'; }); pane.appendChild(warn); }
      const { actions, apply } = applyActions();
      apply.addEventListener('click', (e) => {
        if (pick.value() === 'none') { asWrite(s, e.currentTarget, url, noneBody, 'Remove the ' + what); return; }
        if (!key.value) { toast('Enter the key.', 'error'); return; }
        asWrite(s, e.currentTarget, url, { key: key.value }, 'Set the ' + what);
      });
      pane.appendChild(actions);
    } });
  }

  // ---- RADIUS Server Keys ----
  function nasTab(s, row) {
    return asFormTab(s, 'Secret Key', row ? 'NAS ' + row.address : 'New NAS key', (form) => {
      const addr = textInput(row ? row.address : '', '192.0.2.10'); addr.maxLength = 128;
      if (row) addr.disabled = true;
      form.appendChild(field('NAS Address (IPv4 or IPv6 Address)', addr));
      const key = secretBox('Secret key, plaintext', 128);
      const pick = radioPick([{ value: 'default', label: 'Use default key' }, { value: 'plain', label: 'Plaintext', extra: key }], row && !row.useDefault ? 'plain' : 'default', 'Secret Key');
      form.appendChild(field('Secret Key', pick.node));
      const warn = cleartextWarning(s, 'the key');
      if (warn) form.appendChild(warn);
      return () => {
        const useDefault = pick.value() === 'default';
        if (!useDefault && !key.value && !row) { toast('Enter the key, or use the default key.', 'error'); return null; }
        const payload = { address: row ? row.address : addr.value.trim(), useDefault };
        if (!useDefault && key.value) payload.key = key.value;
        return { url: '/api/advsec/radius-server/nas', payload, label: row ? 'Change the key of ' + row.address : 'Add a NAS key' };
      };
    });
  }

  function paintRadSrvKeysPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the RADIUS server keys');
    if (!d) return;
    const g = d.radiusServer || {};
    mountSettings(body, s, p, 'radsrv:defkey', [
      settingRow('def', 'Default Key', 'The key a NAS uses when it has none of its own. Shown as its MD5 digest.', { cellNode: defaultKeySet(s, g.defaultKeyMd5, 'Default Key', '/api/advsec/radius-server/default-key', { none: true }),
      sig: 'k:' + g.defaultKeyMd5 })
    ]);
    const list = g.nas || [];
    if (!s._ktReconcile) body.appendChild(subHead('Secret Key Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add NAS key', nasTab(s, null)))] : []).node);
    mountInto(body, s, p, 'radsrv:nas', ['NAS Address', 'Secret Key’s MD5', ''], list.map((r) => ({
      key: 'nas:' + r.key,
      cells: [{ v: r.address, mono: true }, { v: r.useDefault ? 'Default key' : asOr(r.keyMd5, 'None'), mono: !r.useDefault },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'NAS ' + r.address, nasTab(s, r)), null, 'Change this NAS key'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/radius-server/nas/delete', { address: r.address }, 'Delete the key of ' + r.address), 'danger', 'Delete this NAS key')]),
        sig: JSON.stringify(r) }]
    })));
    asNone(body, s, p, '_nasNone', 'No NAS has a key of its own.', !list.length);
  }

  // ---- RADIUS Server Groups ----
  function groupTab(s, row) {
    return asFormTab(s, 'Group', row ? 'Group ' + row.name : 'New group', (form) => {
      const name = textInput(row ? row.name : '', 'staff'); name.maxLength = 32;
      if (row) name.disabled = true;
      form.appendChild(field('Group Name (up to 32 characters)', name));
      const priv = el('input'); priv.type = 'number'; priv.min = '1'; priv.max = '15'; priv.value = String(row ? row.privilege || 1 : 1);
      form.appendChild(field('Privilege Level (1 - 15, Default: 1)', priv));
      const ranges = ((s._admin && s._admin.data && s._admin.data.timeRanges) || []).map((t) => t.name);
      const trSel = selectInput([{ value: '', label: 'None' }].concat(ranges.concat(row && row.timeRange && !ranges.includes(row.timeRange) ? [row.timeRange] : []).map((n) => ({ value: n, label: n }))), row ? row.timeRange || '' : '');
      form.appendChild(field('Time Range', trSel));
      const vid = el('input'); vid.type = 'number'; vid.min = '1'; vid.max = '4094'; vid.setAttribute('aria-label', 'VLAN ID');
      const vname = textInput('', 'guests'); vname.maxLength = 32; vname.setAttribute('aria-label', 'VLAN name');
      const cur = row && row.vlan ? 'id' : (row && row.vlanName ? 'name' : 'none');
      if (row && row.vlan) vid.value = String(row.vlan);
      if (row && row.vlanName) vname.value = row.vlanName;
      const vpick = radioPick([{ value: 'none', label: 'None' }, { value: 'id', label: 'VLAN ID', extra: vid }, { value: 'name', label: 'VLAN Name', extra: vname }], cur, 'VLAN');
      form.appendChild(field('VLAN', vpick.node));
      return () => {
        const payload = { name: row ? row.name : name.value.trim(), privilege: Number(priv.value), timeRange: trSel.value };
        const v = vpick.value();
        payload.vlan = v === 'id' ? Number(vid.value) : 0;
        payload.vlanName = v === 'name' ? vname.value.trim() : '';
        return { url: '/api/advsec/radius-server/group', payload, label: row ? 'Change group ' + row.name : 'Add a group' };
      };
    }, 'A user the RADIUS server accepts gets its group’s privilege level and VLAN, and may sign in only within its time range.');
  }

  function paintRadSrvGroupsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the RADIUS server groups');
    if (!d) return;
    const list = (d.radiusServer || {}).groups || [];
    if (!s._ktReconcile) body.appendChild(subHead('RADIUS Server Group Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add group', groupTab(s, null)))] : []).node);
    mountInto(body, s, p, 'radsrv:groups', ['Group Name', 'Privilege Level', 'Time Range', 'VLAN ID', 'VLAN Name', ''], list.map((r) => ({
      key: 'grp:' + r.key,
      cells: [{ v: r.name, mono: true }, { v: asOr(r.privilege) }, { v: asOr(r.timeRange) }, { v: asOr(r.vlan) }, { v: asOr(r.vlanName) },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'Group ' + r.name, groupTab(s, r)), null, 'Change this group'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/radius-server/group/delete', { name: r.name }, 'Delete group ' + r.name), 'danger', 'Delete this group',
            { explain: 'The switch refuses while a user is in it.' })]), sig: JSON.stringify(r) }]
    })));
    asNone(body, s, p, '_grpNone', 'No group yet.', !list.length);
  }

  // ---- RADIUS Server Users ----
  function userTab(s, groups, row) {
    return asFormTab(s, 'User', row ? 'User ' + row.name : 'New user', (form) => {
      const name = textInput(row ? row.name : '', 'alice'); name.maxLength = 32;
      if (row) name.disabled = true;
      form.appendChild(field('User Name (up to 32 characters)', name));
      const grp = selectInput(groups.map((g) => ({ value: g, label: g })), row ? row.group : groups[0]);
      form.appendChild(field('Group Name', grp));
      const pw = secretBox('Password, plaintext', 64);
      form.appendChild(field(row ? 'Password (leave empty to keep it)' : 'Password (up to 64 characters)', pw));
      const warn = cleartextWarning(s, 'the password');
      if (warn) form.appendChild(warn);
      return () => {
        if (!row && !pw.value) { toast('Enter the user’s password.', 'error'); return null; }
        const payload = { name: row ? row.name : name.value.trim(), group: grp.value };
        if (pw.value) payload.password = pw.value;
        return { url: '/api/advsec/radius-server/user', payload, label: row ? 'Change user ' + row.name : 'Add a user' };
      };
    });
  }

  function paintRadSrvUsersPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the RADIUS server users');
    if (!d) return;
    const g = d.radiusServer || {};
    const groups = (g.groups || []).map((x) => x.name);
    if (gateMoved(s, p, 'radusers', groups.length ? 'g' : '')) return;
    if (!groups.length && !(g.users || []).length) {
      if (!s._ktReconcile) {
        const note = el('div', 'card-sub', 'No group exists. A user belongs to a group: add one first. ');
        note.appendChild(openPageLink(s, 'radsrvgroups'));
        body.appendChild(note);
      }
      return;
    }
    const list = g.users || [];
    if (!s._ktReconcile) body.appendChild(subHead('RADIUS User Table', '', s.target && groups.length ? [headBtn('+ Add', () => asOpen(s, 'Add user', userTab(s, groups, null)))] : []).node);
    mountInto(body, s, p, 'radsrv:users', ['User Name', 'Group Name', 'Password’s MD5', ''], list.map((r) => ({
      key: 'usr:' + r.key,
      cells: [{ v: r.name, mono: true }, { v: asOr(r.group) }, { v: asOr(r.passwordMd5), mono: true },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'User ' + r.name, userTab(s, groups, r)), null, 'Change this user'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/radius-server/user/delete', { name: r.name }, 'Delete user ' + r.name), 'danger', 'Delete this user')]),
        sig: JSON.stringify(r) }]
    })), { filter: [{ label: 'Group Name', kind: 'select' }] });
    asNone(body, s, p, '_usrNone', 'No user yet.', !list.length);
  }

  // ---- RADIUS Server Accounting, Rejected Users, Unknown NAS Entries ----
  function asLogPanel(s, body, p, opts) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, opts.what);
    if (!d) return;
    const list = (d.radiusServer || {})[opts.field] || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead(opts.table, '', s.target ? [headBtn('Delete all', (e) => asWrite(s, e.currentTarget, '/api/advsec/radius-server/clear', { what: opts.clear }, 'Clear the ' + opts.what))] : []).node);
    }
    mountInto(body, s, p, 'radsrv:' + opts.field, opts.cols, list.map((r) => ({ key: opts.field + ':' + r.key, cells: opts.cells(r) })), { filter: opts.cols.includes('User Name') ? [{ label: 'User Name', kind: 'select' }] : null });
    asNone(body, s, p, '_' + opts.field + 'None', opts.none, !list.length);
  }

  function paintRadSrvAcctPanel(s, body, p) {
    asLogPanel(s, body, p, { what: 'the RADIUS accounting log', field: 'accounting', clear: 'accounting', table: 'RADIUS Accounting Table',
      cols: ['User Name', 'Event Type', 'Authentication Method', 'NAS Address', 'User Address', 'Event Time'],
      cells: (r) => [{ v: asOr(r.user), mono: true }, { v: asOr(r.event) }, { v: asOr(r.method) }, { v: asOr(r.nas), mono: true }, { v: asOr(r.userAddress), mono: true }, { v: asOr(r.time) }],
      none: 'No accounting events. They appear while the RADIUS server is on and a NAS sends accounting to it.' });
  }

  function paintRadSrvRejPanel(s, body, p) {
    asLogPanel(s, body, p, { what: 'the RADIUS rejected users', field: 'rejected', clear: 'rejected', table: 'RADIUS Rejected Users Table',
      cols: ['Event Type', 'User Name', 'User Type', 'Reason', 'Time'],
      cells: (r) => [{ v: asOr(r.event) }, { v: asOr(r.user), mono: true }, { v: asOr(r.userType) }, { v: asOr(r.reason) }, { v: asOr(r.time) }],
      none: 'No user has been refused.' });
  }

  function paintRadSrvUnkPanel(s, body, p) {
    asLogPanel(s, body, p, { what: 'the unknown NAS entries', field: 'unknownNas', clear: 'unknownNas', table: 'RADIUS Unknown NAS Table',
      cols: ['Event Type', 'IP Address', 'Time'],
      cells: (r) => [{ v: asOr(r.event) }, { v: asOr(r.address), mono: true }, { v: asOr(r.time) }],
      none: 'No request has come from an unknown NAS.' });
  }

  // ---- RADIUS Server Statistics ----
  const RADSRV_STATS = [
    ['authRequests', 'Incoming Packets on Authentication Port'], ['authUnknownAddresses', 'Incoming Access-Requests from Unknown Addresses'],
    ['authDuplicates', 'Duplicate Incoming Access-Requests'], ['accepts', 'Sent Access-Accepts'], ['rejects', 'Sent Access-Rejects'],
    ['challenges', 'Sent Access-Challenges'], ['authMalformed', 'Incoming Malformed Access-Requests'],
    ['authBadAuthenticators', 'Incoming Authentication-Requests with Bad Authenticator'], ['authDropped', 'Incoming Authentication Packets with Other Mistakes'],
    ['authUnknownTypes', 'Incoming Authentication Packets of Unknown Type'], ['acctRequests', 'Incoming Packets on the Accounting Port'],
    ['acctUnknownAddresses', 'Incoming Accounting-Requests from Unknown Addresses'], ['acctDuplicates', 'Incoming Duplicate Accounting-Requests'],
    ['acctResponses', 'Accounting-Responses Sent'], ['acctMalformed', 'Incoming Malformed Accounting-Requests'],
    ['acctBadAuthenticators', 'Incoming Accounting-Requests with Bad Authenticator'], ['acctDropped', 'Incoming Accounting Packets with Other Mistakes'],
    ['acctNoRecord', 'Incoming Not Recorded Accounting-Requests'], ['acctUnknownTypes', 'Incoming Accounting Packets of Unknown Type']
  ];
  // Statistics Source: every NAS together (Global), or one of the NAS with a
  // key (RADIUS Server Keys). d.radiusNasStats = [{ address, ...the same
  // counters }]; a request from an unknown address belongs to no NAS, so
  // those two counters are only global.
  function paintRadSrvStatsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    refreshBar(s, body, p);
    const d = asData(s, body, p, 'the RADIUS server counters');
    if (!d) return;
    const nas = ((d.radiusServer || {}).nas || []).map((x) => x.address);
    if (gateMoved(s, p, 'radnas', nas)) return;
    if (!nas.includes(p._radNas)) p._radNas = '';
    if (!s._ktReconcile) {
      const bar = el('div', 'stat-bar');
      const sel = selectInput(nas.map((a) => ({ value: a, label: a })), p._radNas || nas[0]);
      sel.setAttribute('aria-label', 'NAS');
      const pick = radioPick([{ value: 'global', label: 'Global' }, { value: 'nas', label: 'Specific NAS', extra: sel }], p._radNas ? 'nas' : 'global', 'Statistics Source');
      if (!nas.length) { const r = pick.node.querySelector('input[value="nas"]'); r.disabled = true; r.title = 'No NAS has a key yet (RADIUS Server Keys)'; sel.hidden = true; }
      pick.node.addEventListener('change', () => { p._radNas = pick.value() === 'nas' ? sel.value : ''; repaintPanel(s, p.key); });
      bar.appendChild(field('Statistics Source', pick.node));
      if (s.target) {
        bar.appendChild(headBtn('Clear Counters', (e) => asWrite(s, e.currentTarget, '/api/advsec/radius-server/clear', p._radNas ? { what: 'nas', address: p._radNas } : { what: 'statistics' },
          'Clear the RADIUS server counters'), p._radNas ? 'Set the counters of ' + p._radNas + ' back to zero' : 'Set the RADIUS server’s counters back to zero'));
      }
      body.appendChild(bar);
    }
    const one = p._radNas;
    const st = (one ? (d.radiusNasStats || []).find((x) => x.address === one) : d.radiusStats) || {};
    mountSettings(body, s, p, 'radsrv:stats', RADSRV_STATS.filter(([k]) => !one || !/UnknownAddresses$/.test(k))
      .map(([k, label]) => settingRow('st:' + k, label, '', { v: asOr(st[k], 'Not reported') })));
  }

  // ---- Dynamic Authorization Server ----
  function dasClientTab(s, row) {
    return asFormTab(s, 'Client', row ? 'Client ' + row.address : 'New client', (form) => {
      const addr = textInput(row ? row.address : '', '192.0.2.20'); addr.maxLength = 128;
      if (row) addr.disabled = true;
      form.appendChild(field('IP Address (IPv4 or IPv6 Address)', addr));
      const ign = checkPick([{ value: 'on', label: 'Enable' }], row && row.ignoreNasId ? ['on'] : [], 'Ignore NAS Identifiers');
      form.appendChild(field('Ignore NAS Identifiers', ign.node));
      const key = secretBox('Server key, plaintext', 128);
      const pick = radioPick([{ value: 'default', label: 'Use default key' }, { value: 'plain', label: 'User Defined (Plaintext)', extra: key }], row && row.keyMd5 ? 'plain' : 'default', 'Server Key');
      form.appendChild(field('Server Key', pick.node));
      const warn = cleartextWarning(s, 'the key');
      if (warn) form.appendChild(warn);
      return () => {
        const payload = { address: row ? row.address : addr.value.trim(), ignoreNasId: ign.values().length > 0 };
        if (pick.value() === 'plain') {
          if (!key.value && !row) { toast('Enter the key, or use the default key.', 'error'); return null; }
          if (key.value) payload.key = key.value;
        }
        return { url: '/api/advsec/das/client', payload, label: row ? 'Change client ' + row.address : 'Add a client' };
      };
    });
  }

  const DAS_DELIMS = ['@', '-', '/', '\\', '#', '$', '%'];
  function paintDasPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the Dynamic Authorization Server settings');
    if (!d) return;
    const x = d.das || {};
    const put = (k) => (v, btn) => asWrite(s, btn, '/api/advsec/das', { [k]: v }, 'Change the Dynamic Authorization Server');
    const tog = (k, title, desc) => settingRow(k, title, desc, toggleCell(x[k], put(k).bind(null, !x[k]), { label: title }));
    const stripping = x.stripping || 'none';
    if (gateMoved(s, p, 'dasstrip', stripping === 'none')) return;
    mountSettings(body, s, p, 'das:rows', [
      tog('enforceServerKey', 'Enforce Server Key Match', 'Accept a request only when it is signed with the client’s key.'),
      tog('enforceTimestamp', 'Enforce Timestamp on Rx', 'Drop a request with no Event-Timestamp, or one more than 5 minutes off.'),
      tog('handleDisablePort', 'Handle Disable Port Commands', 'Carry out a request to shut the port a session is on.'),
      tog('handleBouncePort', 'Handle Bounce Port Commands', 'Carry out a request to take a session’s port down and up again.'),
      settingRow('key', 'Default Server Key MD5', 'The key a client uses when it has none of its own.', { cellNode: defaultKeySet(s, x.defaultKeyMd5, 'Default Server Key', '/api/advsec/das', { noKey: true }),
      sig: 'k:' + x.defaultKeyMd5 }),
      settingRow('port', 'Port', 'The UDP port requests come in on. Default: 1700.', { cellNode: numberSet(x.port, 0, 59999, put('port'), 'Port'), sig: 'p:' + x.port }),
      settingRow('strip', 'Domain Stripping', 'Drop the domain from a user name before matching it.', { cellNode: choiceSet([{ value: 'none', label: 'None' }, { value: 'left-to-right', label: 'Left to Right' },
        { value: 'right-to-left', label: 'Right to Left' }], stripping, put('stripping'), 'Domain stripping'), sig: 's:' + stripping })
    ].concat(stripping === 'none' ? [] : [
      settingRow('delim', 'Domain Delimiter', 'The character that separates the domain.', { cellNode: choiceSet(DAS_DELIMS.map((c) => ({ value: c, label: c })), x.delimiter || '@', put('delimiter'), 'Domain delimiter'), sig: 'd:' + x.delimiter })
    ]));
    const list = x.clients || [];
    if (!s._ktReconcile) body.appendChild(subHead('Client Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add client', dasClientTab(s, null)))] : []).node);
    mountInto(body, s, p, 'das:clients', ['Client Address', 'Server Key MD5', 'Ignore NAS Identifiers', ''], list.map((r) => ({
      key: 'das:' + r.key,
      cells: [{ v: r.address, mono: true }, { v: r.keyMd5 || 'Default key', mono: !!r.keyMd5 }, { v: asOn(r.ignoreNasId) },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'Client ' + r.address, dasClientTab(s, r)), null, 'Change this client'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/das/client/delete', { address: r.address }, 'Delete client ' + r.address), 'danger', 'Delete this client')]),
        sig: JSON.stringify(r) }]
    })));
    asNone(body, s, p, '_dasNone', 'No client yet. The switch takes change-of-authorization requests only from the clients listed here.', !list.length);
  }

  // ---- Key Management ----
  // A life time's form: Always Valid, or from a date and time, for ever or
  // for a duration. Returns read(): { start, end } ("" and "infinite" for
  // always) or null after saying what is wrong.
  function lifeTimeField(form, label, cur) {
    const date = el('input'); date.type = 'date'; date.min = '2000-01-01'; date.max = '2099-12-31'; date.setAttribute('aria-label', label + ', start date');
    const time = el('input'); time.type = 'time'; time.step = '1'; time.value = '00:00:00'; time.setAttribute('aria-label', label + ', start time');
    const days = el('input'); days.type = 'number'; days.min = '0'; days.max = '24000'; days.value = '1'; days.setAttribute('aria-label', label + ', duration in days');
    const always = !cur || (!cur.start && (cur.end === 'infinite' || !cur.end));
    if (!always) { date.value = cur.start.slice(0, 10); time.value = cur.start.slice(11, 19); }
    const startRow = el('span', 'set-ctl'); startRow.appendChild(date); startRow.appendChild(time);
    const endPick = radioPick([{ value: 'inf', label: 'Infinite' }, { value: 'dur', label: 'Duration, days', extra: days }], !always && cur.end && cur.end !== 'infinite' ? 'dur' : 'inf', label + ' end');
    const pick = radioPick([{ value: 'always', label: 'Always Valid' }, { value: 'user', label: 'User Defined', extra: [startRow] }], always ? 'always' : 'user', label);
    form.appendChild(field(label, pick.node));
    const endField = field(label + ' End Time', endPick.node);
    form.appendChild(endField);
    pick.onChange((v) => { endField.hidden = v !== 'user'; });
    if (!always && cur.end && cur.end !== 'infinite') {
      const a = new Date(cur.start.replace(' ', 'T')), b = new Date(cur.end.replace(' ', 'T'));
      const n = Math.round((b - a) / 86400000);
      if (n > 0) days.value = String(n);
    }
    return () => {
      if (pick.value() === 'always') return { start: '', end: 'infinite' };
      if (!date.value) { toast('Pick the ' + label.toLowerCase() + ' start date.', 'error'); return null; }
      const start = date.value + ' ' + (time.value.length === 5 ? time.value + ':00' : time.value || '00:00:00');
      if (endPick.value() === 'inf') return { start, end: 'infinite' };
      const n = Number(days.value);
      if (!(n >= 1 && n <= 24000)) { toast('The duration is 1 to 24000 days.', 'error'); return null; }
      const e = new Date(start.replace(' ', 'T'));
      e.setDate(e.getDate() + n);
      const pad = (x) => String(x).padStart(2, '0');
      return { start, end: e.getFullYear() + '-' + pad(e.getMonth() + 1) + '-' + pad(e.getDate()) + ' ' + pad(e.getHours()) + ':' + pad(e.getMinutes()) + ':' + pad(e.getSeconds()) };
    };
  }

  function keyTab(s, chains, row, chain) {
    return asFormTab(s, 'Key', row ? 'Key ' + row.id + ' of ' + row.chain : 'New key', (form) => {
      const name = textInput(row ? row.chain : (chain || ''), 'ospf-keys'); name.maxLength = 32;
      if (row) name.disabled = true;
      name.setAttribute('list', 'as-chains');
      const dl = el('datalist'); dl.id = 'as-chains';
      for (const c of chains) { const o = el('option'); o.value = c; dl.appendChild(o); }
      form.appendChild(field('Key Chain (up to 32 characters)', name));
      form.appendChild(dl);
      const id = el('input'); id.type = 'number'; id.min = '1'; id.max = '255'; id.value = row ? String(row.id) : '1';
      if (row) id.disabled = true;
      form.appendChild(field('Key Identifier (1 - 255)', id));
      const key = secretBox('Key string, plaintext', 16);
      form.appendChild(field('Key String, Plaintext (up to 16 characters)', key));
      const warn = cleartextWarning(s, 'the key');
      if (warn) form.appendChild(warn);
      const accept = lifeTimeField(form, 'Accept Life Time', row && row.accept);
      const send = lifeTimeField(form, 'Send Life Time', row && row.send);
      return () => {
        if (!key.value) { toast('Enter the key string.', 'error'); return null; }
        const a = accept(), sd = send();
        if (!a || !sd) return null;
        return { url: '/api/advsec/key', payload: { chain: row ? row.chain : name.value.trim(), id: Number(id.value), keyString: key.value, accept: a, send: sd },
          label: row ? 'Change key ' + row.id : 'Add a key' };
      };
    }, 'The switch keeps the key string encrypted and never shows it; change a key by typing it again.');
  }

  const lifeWords = (l) => (!l ? '' : (!l.start && (l.end === 'infinite' || !l.end) ? 'Always Valid' : (l.start || 'Start of time') + ' to ' + (l.end === 'infinite' ? 'Infinite' : l.end)));
  function keyChainsOf(d) {
    const by = {};
    for (const k of d.keyChains || []) (by[k.chain] = by[k.chain] || []).push(k);
    return by;
  }

  function paintKeyChainPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the key chains');
    if (!d) return;
    const by = keyChainsOf(d);
    const names = Object.keys(by).sort();
    if (!s._ktReconcile) {
      const head = subHead('Key Chain Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add key chain', keyTab(s, names, null)))] : []);
      body.appendChild(head.node);
    }
    mountInto(body, s, p, 'keys:chains', ['Key Chain', 'Keys', ''], names.map((n) => ({
      key: 'kc:' + n,
      cells: [{ v: n, mono: true }, { v: by[n].map((k) => k.id).join(', ') },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/key/delete', { chain: n }, 'Delete key chain ' + n), 'danger', 'Delete this key chain',
          { explain: 'Every key in it goes with it.' })]), sig: JSON.stringify(by[n].map((k) => k.id)) }]
    })));
    asNone(body, s, p, '_kcNone', 'No key chain yet. A key chain holds the keys RIP uses to sign its updates.', !names.length);
    if (!s._ktReconcile) { const n = el('div', 'card-sub', 'A chain’s keys, their strings and life times, are on '); n.appendChild(openPageLink(s, 'keysettings')); body.appendChild(n); }
  }

  function paintKeySettingsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the keys');
    if (!d) return;
    const list = d.keyChains || [];
    const names = Object.keys(keyChainsOf(d)).sort();
    if (gateMoved(s, p, 'keyset', names.length ? 'k' : '')) return;
    if (!names.length) {
      if (!s._ktReconcile) { const n = el('div', 'card-sub', 'No Key Chain exists. Add one on '); n.appendChild(openPageLink(s, 'keychain')); body.appendChild(n); }
      return;
    }
    if (!s._ktReconcile) body.appendChild(subHead('Key Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add key', keyTab(s, names, null, names[0])))] : []).node);
    mountInto(body, s, p, 'keys:keys', ['Key Chain', 'Key Identifier', 'Accept Life Time', 'Status', 'Send Life Time', 'Status', ''], list.map((r) => ({
      key: 'key:' + r.key,
      cells: [{ v: r.chain, mono: true }, { v: String(r.id) }, { v: lifeWords(r.accept) }, { pill: r.accept.valid ? 'ok' : 'idle', v: r.accept.valid ? 'Valid' : 'Not valid' },
        { v: lifeWords(r.send) }, { pill: r.send.valid ? 'ok' : 'idle', v: r.send.valid ? 'Valid' : 'Not valid' },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'Key ' + r.id + ' of ' + r.chain, keyTab(s, names, r)), null, 'Change this key'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/key/delete', { chain: r.chain, id: r.id }, 'Delete key ' + r.id), 'danger', 'Delete this key')]),
        sig: JSON.stringify(r) }]
    })), { filter: [{ label: 'Key Chain', kind: 'select' }] });
  }

  // ---- SSH Client ----
  const SSHC_METHODS = [{ value: 'password', label: 'By Password' }, { value: 'rsa', label: 'By RSA Public Key' }, { value: 'dsa', label: 'By DSA Public Key' }];
  const sshcTextCheck = (v) => (/[:@]/.test(v) ? 'The switch does not take “:” or “@” here.' : '');

  function paintSshcAuthPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the SSH client settings');
    if (!d) return;
    const c = d.sshClient || {};
    if (!s._ktReconcile) body.appendChild(subHead('Global Configuration').node);
    mountSettings(body, s, p, 'sshc:method', [
      settingRow('method', 'SSH User Authentication Method', 'How the switch signs in when it copies a file from or to an SSH server.', c.method == null ? { v: 'Not reported' } : {
        cellNode: choiceSet(SSHC_METHODS, c.method, (v, btn) => asWrite(s, btn, '/api/advsec/ssh-client', { method: v }, 'Set the SSH client method'), 'SSH user authentication method'), sig: 'm:' + c.method })
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('Credentials', '', s.target ? [restoreBtn('Restore Default Credentials', 'Sets the username and the password back to anonymous.',
      (e) => asWrite(s, e.currentTarget, '/api/advsec/ssh-client/restore-defaults', {}, 'Restore the default SSH client credentials'))] : []).node);
    mountSettings(body, s, p, 'sshc:cred', [
      settingRow('user', 'Username', '', { cellNode: textSet(c.username || '', (v, btn) => asWrite(s, btn, '/api/advsec/ssh-client', { username: v }, 'Set the SSH client username'),
        'Username', { max: 70, size: 32, check: sshcTextCheck }), sig: 'u:' + c.username }),
      settingRow('pw', 'Password', 'Never shown. Default: anonymous.', { cellNode: textSet('', (v, btn) => asWrite(s, btn, '/api/advsec/ssh-client', { password: v }, 'Set the SSH client password'),
        'Password', { max: 70, size: 32, secret: true, check: sshcTextCheck, warn: cleartextWarning(s, 'the password') }), sig: 'pw' })
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('SSH User Key Table').node);
    mountInto(body, s, p, 'sshc:keys', ['Key Type', 'Key Source', 'Fingerprint'], (c.keys || []).map((k) => ({
      key: 'sk:' + k.type, cells: [{ v: k.type }, { v: k.source }, { v: k.md5 || k.bubbleBabble, mono: true }]
    })));
  }


  function paintSshcServerPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the SSH client settings');
    if (!d) return;
    const c = d.sshClient || {};
    const src = c.source || {};
    const vlans = ((s.health && s.health.vlans) || []).map((v) => String(v.index)).filter(Boolean);
    const vlanOf = (ifx) => (ifx >= 100000 ? String(ifx - 99999) : '0');
    const opts = [{ value: '0', label: 'Auto' }].concat(vlans.map((v) => ({ value: v, label: 'VLAN ' + v })));
    const srcRow = (k, title, ifx) => settingRow(k, title, 'The address the switch connects from. Auto picks the interface toward the server.', ifx == null ? { v: 'Not reported' } : {
      cellNode: selectSet(opts, vlanOf(ifx), (v, btn) => asWrite(s, btn, '/api/advsec/ssh-client/server-auth', { [k]: Number(v) }, 'Set the SSH client source interface'), title), sig: k + ':' + ifx });
    mountSettings(body, s, p, 'sshc:srv', [
      settingRow('on', 'SSH Server Authentication', 'Connect only to a server whose fingerprint is in the table below.', toggleCell(c.serverAuth,
        (btn) => asWrite(s, btn, '/api/advsec/ssh-client/server-auth', { enabled: !c.serverAuth }, 'Change SSH server authentication'), { label: 'SSH server authentication' })),
      srcRow('sourceV4', 'IPv4 Source Interface', src.v4), srcRow('sourceV6', 'IPv6 Source Interface', src.v6)
    ]);
    const list = c.trusted || [];
    if (!s._ktReconcile) body.appendChild(subHead('Trusted SSH Servers Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add a trusted SSH server', trustedServerTab(s)), 'Add an SSH server this switch may connect to')] : []).node);
    mountInto(body, s, p, 'sshc:trusted', ['Server IP Address/Name', 'Fingerprint'].concat(s.target ? [''] : []), list.map((r) => ({
      key: 'ts:' + r.key, cells: [{ v: r.address, mono: true }, { v: r.fingerprint, mono: true }].concat(s.target
        ? [{ cellNode: actGroup([actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/ssh-client/trusted/delete', { address: r.address, fingerprint: r.fingerprint }, 'Delete the trusted server'), 'danger', 'Take this server out of the table')]) }] : [])
    })));
    asNone(body, s, p, '_tsNone', 'No trusted server yet.', !list.length);
  }

  function trustedServerTab(s) {
    return asFormTab(s, 'Trusted server', 'Trusted SSH server', (sec) => {
      const addr = textInput('', '192.0.2.30 or files.example.com'); addr.maxLength = 160;
      sec.appendChild(field('Server IP Address/Name', addr));
      const fp = textInput('', '00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff'); fp.maxLength = 60; fp.size = 48;
      sec.appendChild(field('Fingerprint', fp));
      return () => ({ url: '/api/advsec/ssh-client/trusted', payload: { address: addr.value.trim(), fingerprint: fp.value.trim() }, label: 'Add the trusted server' });
    }, 'The MD5 fingerprint of the server\u2019s key. On a computer with OpenSSH, \u201cssh-keygen -E md5 -lf\u201d and the key file shows it.');
  }

  function paintSshcPasswordPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { body.appendChild(el('div', 'card-sub', 'Connect with SNMP to change a password on an SSH server.')); return; }
    if (s._ktReconcile) return;
    body.appendChild(el('div', 'card-sub', 'The change affects only the remote SSH server. Reconfigure the password of the local user as needed.'));
    const addr = textInput('', '192.0.2.30 or files.example.com'); addr.maxLength = 160;
    const user = textInput('', 'backup'); user.maxLength = 70;
    const oldPw = secretBox('Old password', 70), newPw = secretBox('New password', 70), again = secretBox('Confirm password', 70);
    addr.setAttribute('aria-label', 'Server IP address/name'); user.setAttribute('aria-label', 'Username');
    const msg = el('div', 'card-sub');
    const boxes = [addr, user, oldPw, newPw, again];
    const cells = boxes.map((b) => { const c = el('span', 'set-ctl'); c.appendChild(b); b.addEventListener('input', syncApplyBars); return c; });
    staged(cells[0], {
      dirty: () => boxes.some((b) => b.value !== ''),
      reset: () => { for (const b of boxes) b.value = ''; },
      send: (btn) => {
        if (newPw.value !== again.value) { toast('The new password and its confirmation differ.', 'error'); return null; }
        return runButtonAction(btn, {
          failLabel: 'Change the password on the SSH server',
          run: () => sidePost('/api/advsec/ssh-client/change-password', { target: s.target, address: addr.value.trim(), username: user.value.trim(), oldPassword: oldPw.value, newPassword: newPw.value }),
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: (r) => { msg.textContent = r.changed ? 'The server took the new password.' : 'The server did not take it' + (r.reason ? ': ' + r.reason : '.'); }
        });
      }
    });
    mountSettings(body, s, p, 'sshc:changepw', ['Server IP address/name', 'Username', 'Old password', 'New password', 'Confirm password']
      .map((label, i) => settingRow('pw' + i, label, '', { cellNode: cells[i], sig: 'pw' + i })));
    const warn = cleartextWarning(s, 'the passwords');
    if (warn) body.appendChild(warn);
    body.appendChild(msg);
  }

  function paintSshcAlgPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the SSH client algorithms');
    if (!d) return;
    const algs = (d.sshClient || {}).algorithms || {};
    const kinds = [['hostkey', 'SSH Host Key Algorithm'], ['enc', 'SSH Encryption Algorithm'], ['mac', 'SSH Host Mac Algorithm'], ['kex', 'SSH Key-Exchange Algorithm']];
    mountSettings(body, s, p, 'sshc:algs', kinds.map(([k, label]) => settingRow('ca:' + k, label, '',
      algs[k] == null ? { v: 'Not reported' } : { cellNode: sshAlgorithmsSet(k, label.replace(/^SSH | Algorithm$/g, ''), algs[k], [], (list, btn) => asWrite(s, btn, '/api/advsec/ssh-client/algorithms',
        { kind: k, list }, 'Set the ' + label)), sig: k + ':' + algs[k].join() })));
  }

  // ---- FIPS Properties ----
  function paintFipsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the FIPS mode');
    if (!d) return;
    mountSettings(body, s, p, 'fips:rows', [
      settingRow('fips', 'FIPS Mode', 'Whether the switch runs only FIPS 140 approved ciphers. It reads it over SNMP but does not let it be changed there; turning it on or off restarts the switch’s secure services.',
        { v: d.fips == null ? 'Not reported' : (d.fips === 'enabled' ? 'Enabled' : 'Disabled') })
    ]);
  }

  // ---- 802.1X: Supplicant Credentials, Locked Clients, Web Authentication Customization ----
  function suppTab(s, row) {
    return asFormTab(s, 'Credential', row ? 'Credential ' + row.name : 'New credential', (form) => {
      const name = textInput(row ? row.name : '', 'uplink-cred'); name.maxLength = 32;
      if (row) name.disabled = true;
      form.appendChild(field('Credential Name (up to 32 characters)', name));
      const user = textInput(row ? row.username : '', 'switch-a'); user.maxLength = 32;
      form.appendChild(field('User Name (up to 32 characters)', user));
      const desc = textInput(row ? row.description : ''); desc.maxLength = 80;
      form.appendChild(field('Description (up to 80 characters)', desc));
      const pw = secretBox('Password, plaintext', 64);
      form.appendChild(field(row ? 'Password (leave empty to keep it)' : 'Password (up to 64 characters)', pw));
      const warn = cleartextWarning(s, 'the password');
      if (warn) form.appendChild(warn);
      return () => {
        if (!row && !pw.value) { toast('Enter the password.', 'error'); return null; }
        const payload = { name: row ? row.name : name.value.trim(), username: user.value.trim(), description: desc.value };
        if (pw.value) payload.password = pw.value;
        return { url: '/api/advsec/supplicant', payload, label: row ? 'Change credential ' + row.name : 'Add a credential' };
      };
    }, 'A port acting as an 802.1X supplicant signs in to the switch above it with these.');
  }

  function paintSupplicantPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the supplicant credentials');
    if (!d) return;
    const list = d.supplicants || [];
    if (!s._ktReconcile) body.appendChild(subHead('Credentials Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Add credential', suppTab(s, null)))] : []).node);
    mountInto(body, s, p, 'supp:list', ['Name', 'User Name', 'Description', 'Password’s MD5', ''], list.map((r) => ({
      key: 'supp:' + r.key,
      cells: [{ v: r.name, mono: true }, { v: asOr(r.username), mono: true }, { v: asOr(r.description) }, { v: asOr(r.passwordMd5), mono: true },
        { cellNode: actGroup([actBtn('Edit', () => asOpen(s, 'Credential ' + r.name, suppTab(s, r)), null, 'Change this credential'),
          actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/supplicant/delete', { name: r.name }, 'Delete credential ' + r.name), 'danger', 'Delete this credential')]),
        sig: JSON.stringify(r) }]
    })));
    asNone(body, s, p, '_suppNone', 'No credential yet.', !list.length);
  }

  function paintLockedPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the locked clients');
    if (!d) return;
    const list = d.locked || [];
    if (!s._ktReconcile) body.appendChild(subHead('Locked Client Table').node);
    mountInto(body, s, p, 'locked:list', ['Interface', 'MAC Address', 'Remaining Time (Sec)', ''], list.map((r) => ({
      key: 'lk:' + r.key, cells: [{ v: portNameOf(s, r.ifIndex) }, { v: asOr(r.mac), mono: true }, { v: asOr(r.remainingSec) },
        { cellNode: actGroup([actBtnEach('Unlock', (e) => asWrite(s, e.currentTarget, '/api/advsec/locked/unlock', { ifIndex: r.ifIndex, mac: r.mac }, 'Unlock ' + r.mac), 'Let this client try again now')]), sig: 'u' }]
    })));
    asNone(body, s, p, '_lkNone', 'No client is locked out. A client that fails web authentication too often waits out its quiet period here.', !list.length);
  }

  // 802.1X Properties' VLAN Authentication Table: every VLAN asks for
  // 802.1X unless the switch lists it as unauthenticated.
  function paintVlanAuthPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the VLAN authentication table');
    if (!d) return;
    if (d.vlansNoAuth == null) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch does not report its VLAN authentication table.')); return; }
    const off = new Set(d.vlansNoAuth.map(String));
    const vlans = ((s.health && s.health.vlans) || []).map((v) => ({ id: Number(v.index), name: v.name != null ? String(cellValue(v.name)).trim() : '' }))
      .filter((v) => Number.isFinite(v.id)).sort((a, b) => a.id - b.id);
    if (!s._ktReconcile) body.appendChild(subHead('VLAN Authentication Table', 'Off lets devices on that VLAN through without signing in, even on ports set to ask. The switch turns it off only on a VLAN with no untagged ports.').node);
    mountInto(body, s, p, 'd1xvlan:list', ['VLAN ID', 'VLAN Name', 'Authentication'], vlans.map((v) => {
      const on = !off.has(String(v.id));
      return { key: 'va:' + v.id, cells: [{ v: String(v.id) }, { v: v.name },
        toggleCell(on, (btn) => asWrite(s, btn, '/api/advsec/vlan-auth', { vlan: v.id, on: !on }, (on ? 'Turn off' : 'Turn on') + ' authentication on VLAN ' + v.id),
          { label: 'Authentication on VLAN ' + v.id })] };
    }));
    asNone(body, s, p, '_vaNone', 'The switch reports no VLANs yet.', !vlans.length);
  }

  // ---- Certificate Settings ----
  function caCertTab(s, done) {
    return { label: 'Add', fill: (pane) => {
      const sec = formSection('New CA certificate');
      sec.body.classList.add('form-col');
      const name = textInput('', 'example-root-ca'); name.maxLength = 160;
      const type = choicePick([{ label: 'Root', value: 'root' }, { label: 'Intermediate', value: 'intermediate' }], 'root', 'CA type');
      const pem = el('textarea', 'mono'); pem.rows = 10; pem.spellcheck = false;
      pem.placeholder = '-----BEGIN CERTIFICATE-----\n\n-----END CERTIFICATE-----';
      const put = (label, ctl, hint, cls) => { const f = field(label, ctl, cls); if (hint) f.appendChild(el('span', 'set-hint', hint)); sec.body.appendChild(f); };
      put('Certificate name', name, '(1 to 160 characters)');
      put('CA type', type.node, 'Root signs itself. An intermediate one is signed by another CA.');
      put('Certificate', pem, 'The text must contain the BEGIN and END markers.', 'snmp-field field-wide');
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        if (!name.value.trim()) { toast('Enter a certificate name.', 'error'); name.focus(); return; }
        if (!/-----BEGIN CERTIFICATE-----[\s\S]+-----END CERTIFICATE-----/.test(pem.value)) { toast('Paste the certificate with its BEGIN and END markers.', 'error'); pem.focus(); return; }
        const close = closePopoutOf(pane);
        asWrite(s, e.currentTarget, '/api/advsec/ca-certificate', { name: name.value.trim(), caType: type.value(), certificate: pem.value }, 'Add CA certificate', () => { done(); close(); });
      });
      pane.appendChild(actions);
    } };
  }

  // As on the switch's page only a static one can be deleted: the signer and
  // the dynamic ones (Plug and Play's) are the switch's own.
  function paintCaCertPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the CA certificates.')); return; }
    if (!s._ktReconcile) {
      p._caBox = el('div');
      body.appendChild(p._caBox);
      if (!p._ca) {
        p._caBox.appendChild(el('div', 'card-sub', 'Reading the CA certificates…'));
        apiPost('/api/advsec/ca-certificates', { target: s.target }).then(({ ok, body: b }) => {
          p._ca = ok && b && b.certificates ? b.certificates : [];
          p._caErr = ok ? '' : ((b && b.error) || 'no answer');
          repaintPanel(s, p.key);
        }).catch(() => { p._ca = []; p._caErr = 'no answer'; repaintPanel(s, p.key); });
        return;
      }
    }
    const box = p._caBox;
    const again = () => { p._ca = null; repaintPanel(s, p.key); };
    const deleted = () => { if (applyBatch) applyBatch.set('ca-certificates', again); else again(); };   // once, after the last of several
    if (!p._ca || !box) return;
    if (!s._ktReconcile) {
      clear(box);
      if (p._caErr) { box.appendChild(el('div', 'panel-err', plainError('Could not read the CA certificates: ' + p._caErr))); return; }
      box.appendChild(subHead('CA Certificate Table', nOf(p._ca.length, 'certificate', 'certificates'), [headBtn('+ Add', () => asOpen(s, 'Add CA certificate', caCertTab(s, again))), headBtn('Refresh', again, 'Read the certificates again')]).node);
    }
    mountInto(box, s, p, 'ca:list', ['Certificate Name', 'Type', 'CA Type', 'Owner', 'Valid From', 'Valid To', 'Status', ''], p._ca.map((c) => ({
      key: 'ca:' + c.key,
      cells: [{ v: c.name, mono: true }, { v: c.type }, { v: c.caType }, { v: c.owner }, { v: c.validFrom }, { v: c.validTo },
        { pill: c.status === 'Valid' ? 'ok' : 'warn', v: c.status },
        c.type !== 'Static' ? { cellNode: actGroup([]), sig: c.key } : { cellNode: actGroup([actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/ca-certificate/delete', { type: c.type, owner: c.owner, name: c.name }, 'Delete ' + c.name, deleted),
          'danger', 'Delete this certificate', { explain: 'The switch no longer trusts servers signed by it.' })]), sig: c.key }]
    })));
  }

  function revokeTab(s) {
    return asFormTab(s, 'Revoke', 'New revoked certificate', (form) => {
      const issuer = textInput('', 'CN=Example CA'); issuer.maxLength = 160; issuer.size = 40;
      form.appendChild(field('Issuer (up to 160 characters)', issuer));
      const serial = textInput('', '0a1b2c'); serial.maxLength = 40;
      form.appendChild(field('Serial Number (2-40 hexadecimal characters)', serial));
      return () => ({ url: '/api/advsec/revocation', payload: { issuer: issuer.value.trim(), serial: serial.value.trim() }, label: 'Revoke a CA certificate' });
    }, 'The switch stops trusting a certificate with this issuer and serial number.');
  }

  function paintCaRevokePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the revoked CA certificates');
    if (!d) return;
    const list = d.revocations || [];
    if (!s._ktReconcile) body.appendChild(subHead('Revoked CA Certificate Table', '', s.target ? [headBtn('+ Add', () => asOpen(s, 'Revoke a certificate', revokeTab(s)))] : []).node);
    mountInto(body, s, p, 'ca:revoked', ['Issuer', 'Serial Number', ''], list.map((r) => ({
      key: 'rv:' + r.key,
      cells: [{ v: r.issuer }, { v: r.serial, mono: true },
        { cellNode: actGroup([actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/revocation/delete', { issuer: r.issuer, serial: r.serial }, 'Delete the revocation'), 'danger', 'Trust this certificate again')]),
          sig: r.key }]
    })));
    asNone(body, s, p, '_rvNone', 'No certificate is revoked.', !list.length);
  }
