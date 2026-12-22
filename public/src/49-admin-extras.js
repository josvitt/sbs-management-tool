  // =================================================================
  // 49-admin-extras.js: three Administration pages the switch's own web
  // page has, now in the app too: Bluetooth Settings, Cisco Business
  // Dashboard Settings and Discovery - Bonjour. Drawn from one server-side
  // reader (SERVER_PANELS `adminextras`, reads/adminextras.go).
  // =================================================================

  // s._adminx = { data, ... }
  // data = { bluetooth: { ifIndex, service, deviceName, description,
  //   address: { ip, mask } | null, donglePresent, state },
  //   dashboard: { probe, probeActive, version, logLevel, logModules: { callHome,
  //   discovery, northbound, services, southbound, system }, connection,
  //   connected, errorCode, errorMessage, address, port, keyIdSet },
  //   bonjour: { enabled, include, interfaces: [ifIndex] } }
  // A part is missing when the switch does not have it.

  // The switch page's logging threshold choices and module boxes, in its order.
  const CBD_LEVELS = [{ value: 'info', label: 'Information' }, { value: 'debug', label: 'Debug' }, { value: 'warning', label: 'Warning' }, { value: 'error', label: 'Error' }];
  const CBD_MODULES = [['callHome', 'Call Home'], ['discovery', 'Discovery'], ['services', 'Services'], ['system', 'System'], ['northbound', 'Northbound'], ['southbound', 'Southbound']];

  const adminxWrite = (s, btn, url, payload, failLabel, onApplied) => panelWrite('adminextras', btn, s, url, payload, failLabel, onApplied);

  // A setting row whose value changes in a popout (adminChangeRow's shape).
  function adminxChangeRow(s, key, title, desc, words, tab, sig) {
    return settingRow(key, title, desc, { cellNode: actGroup([el('span', 'set-value', words),
      actBtn('Change', () => openTabbedPopout(s, title, [tab], []), null, 'Change the ' + title.toLowerCase())]), sig });
  }

  // A part the switch does not answer: say so in place of the card's rows.
  function adminxMissing(s, body, what) {
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch does not report ' + what + '.'));
  }

  // ---- Bluetooth Settings ----

  // The PIN: four digits, written only (the switch never reads it back).
  function btPinTab(s) {
    return { label: 'PIN', fill: (pane) => {
      const warn = cleartextWarning(s, 'the PIN');
      if (warn) pane.appendChild(warn);
      const sec = formSection('PIN');
      const box = el('input'); box.type = 'password'; box.inputMode = 'numeric'; box.maxLength = 4; box.size = 6; box.autocomplete = 'new-password';
      box.pattern = '[0-9]{4}';
      sec.body.appendChild(field('PIN (4 digits)', box));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set PIN');
      apply.addEventListener('click', (e) => {
        if (!/^[0-9]{4}$/.test(box.value)) { toast('The PIN must be 4 digits.', 'error'); return; }
        adminxWrite(s, e.currentTarget, '/api/bluetooth', { pin: box.value }, 'Set the Bluetooth PIN', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A phone or laptop pairing with the switch over Bluetooth asks for this PIN. The switch never shows it again.'));
    } };
  }

  // The device name: the switch's host name, or one set here.
  function btNameTab(s, bt) {
    return { label: 'Bluetooth device name', fill: (pane) => {
      const sec = formSection('Bluetooth device name');
      const box = textInput(bt.deviceName || '', 'switch-bt'); box.maxLength = 20; box.size = 24;
      box.setAttribute('aria-label', 'User defined name, up to 20 characters');
      const pick = radioPick([{ value: 'host', label: 'Switch Host Name' }, { value: 'user', label: 'User Defined', extra: box }],
        bt.deviceName ? 'user' : 'host', 'Bluetooth device name');
      sec.body.appendChild(pick.node);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set name');
      apply.addEventListener('click', (e) => {
        const name = pick.value() === 'user' ? box.value.trim() : '';
        if (pick.value() === 'user' && !name) { toast('Enter a name, or pick Switch Host Name.', 'error'); return; }
        adminxWrite(s, e.currentTarget, '/api/bluetooth', { deviceName: name }, 'Set the Bluetooth device name', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The name a phone or laptop sees when it looks for the switch over Bluetooth.'));
    } };
  }

  function btDescTab(s, bt) {
    return { label: 'BT interface description', fill: (pane) => {
      const sec = formSection('BT interface description');
      const box = textInput(bt.description || ''); box.maxLength = 64; box.size = 40;
      sec.body.appendChild(field('BT interface description (up to 64 characters)', box));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => adminxWrite(s, e.currentTarget, '/api/bluetooth', { description: box.value }, 'Set the BT interface description', closePopoutOf(pane)));
      pane.appendChild(actions);
    } };
  }

  // The Bluetooth interface's IPv4 address: none, or one set here with a
  // network mask or a prefix length (8 to 30), as the switch's page asks.
  function btAddressTab(s, bt) {
    return { label: 'BT IP interface', fill: (pane) => {
      const a = bt.address || {};
      const sec = formSection('BT IP interface');
      const ip = textInput(a.ip || '', '192.0.2.1'); ip.size = 16; ip.setAttribute('aria-label', 'BT IP address');
      const mask = textInput(a.mask || '', '255.255.255.0'); mask.size = 16; mask.setAttribute('aria-label', 'Network mask');
      const pref = numberBox(a.mask ? maskToPref(a.mask) : '', 8, 30, 'Prefix length');
      const maskPick = radioPick([{ value: 'mask', label: 'Network Mask', extra: mask }, { value: 'prefix', label: 'Prefix Length (8 to 30)', extra: pref }], 'mask', 'BT IP mask');
      const addrPart = el('div');
      addrPart.appendChild(field('BT IP address', ip));
      addrPart.appendChild(field('BT IP mask', maskPick.node));
      const mode = radioPick([{ value: 'none', label: 'None' }, { value: 'user', label: 'User Defined' }], bt.address ? 'user' : 'none', 'BT IP interface');
      mode.onChange(() => { addrPart.hidden = mode.value() !== 'user'; });
      sec.body.appendChild(mode.node);
      sec.body.appendChild(addrPart);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => {
        if (mode.value() === 'none') {
          adminxWrite(s, e.currentTarget, '/api/bluetooth', { address: null }, 'Take away the BT IP address', closePopoutOf(pane));
          return;
        }
        const m = maskPick.value() === 'prefix' ? String(pref.value) : mask.value.trim();
        if (!isRealIp(ip.value.trim())) { toast('Enter an IPv4 address such as 192.0.2.1.', 'error'); return; }
        adminxWrite(s, e.currentTarget, '/api/bluetooth', { address: { ip: ip.value.trim(), mask: m } }, 'Set the BT IP address', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A device paired over Bluetooth reaches the switch’s web page and command line at this address.'));
    } };
  }

  function paintBluetoothPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'adminextras', 'the Bluetooth settings');
    if (!d) return;
    const bt = d.bluetooth;
    if (!bt) { adminxMissing(s, body, 'a Bluetooth interface'); return; }
    const addr = bt.address ? bt.address.ip + ' / ' + bt.address.mask : 'None';
    mountSettings(body, s, p, 'bt:rows', [
      settingRow('service', 'Bluetooth service', 'Lets a phone or laptop manage the switch over a Bluetooth dongle plugged into its USB port.',
        toggleCell(bt.service, (btn) => adminxWrite(s, btn, '/api/bluetooth', { service: !bt.service }, (bt.service ? 'Turn off' : 'Turn on') + ' Bluetooth'),
          { label: 'Bluetooth service' })),
      adminxChangeRow(s, 'pin', 'PIN', 'The 4-digit PIN a device gives to pair with the switch.', 'Not shown', btPinTab(s), 'pin'),
      adminxChangeRow(s, 'name', 'Bluetooth device name', 'The name devices see. Default: the switch’s host name.',
        bt.deviceName || 'Switch host name', btNameTab(s, bt), 'name:' + bt.deviceName),
      adminxChangeRow(s, 'desc', 'BT interface description', 'A note on the Bluetooth interface, up to 64 characters.',
        bt.description || 'None', btDescTab(s, bt), 'desc:' + bt.description),
      adminxChangeRow(s, 'addr', 'BT IP interface', 'The switch’s IPv4 address on the Bluetooth link.', addr, btAddressTab(s, bt), 'addr:' + addr),
      settingRow('dongle', 'Dongle present', 'Whether a Bluetooth dongle is plugged into the switch.', { v: bt.donglePresent ? 'Yes' : 'No' }),
      settingRow('state', 'State', 'What the Bluetooth link is doing now.', { v: sentenceCase(bt.state || 'Not reported') })
    ]);
  }

  // ---- Cisco Business Dashboard Settings ----

  function cbdStatusWords(c) {
    if (c.connected) return 'Connected';
    const why = [c.errorCode, c.errorMessage].filter((x) => x && x !== 'no-error');
    return 'Disconnected' + (why.length ? ' (' + why.join(' - ') + ')' : '');
  }

  function cbdPortTab(s, c) {
    return { label: 'Dashboard port', fill: (pane) => {
      const sec = formSection('Dashboard port');
      const box = numberBox(c.port === 443 ? '' : c.port, 1, 65535, 'User defined port');
      const pick = radioPick([{ value: 'default', label: 'Use Default (443)' }, { value: 'user', label: 'User Defined (1 to 65535)', extra: box }],
        c.port === 443 ? 'default' : 'user', 'Dashboard port');
      sec.body.appendChild(pick.node);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set port');
      apply.addEventListener('click', (e) => adminxWrite(s, e.currentTarget, '/api/dashboard',
        { port: pick.value() === 'user' ? Number(box.value) : null }, 'Set the dashboard port', closePopoutOf(pane)));
      pane.appendChild(actions);
    } };
  }

  // The access key, written only: the switch never shows the secret again.
  function cbdKeyTab(s, c) {
    return { label: 'Access key', fill: (pane) => {
      const sec = formSection('Access key');
      const id = textInput('', '24 hex digits'); id.size = 28; id.maxLength = 24;
      sec.body.appendChild(field('Key ID', id));
      const secret = secretBox('Secret', 160);
      sec.body.appendChild(field('Secret', secret));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set key');
      apply.addEventListener('click', (e) => adminxWrite(s, e.currentTarget, '/api/dashboard',
        { key: { id: id.value.trim(), secret: secret.value } }, 'Set the access key', closePopoutOf(pane)));
      if (c.keyIdSet) actions.insertBefore(actBtnConfirm('Remove key', (e) => adminxWrite(s, e.currentTarget, '/api/dashboard',
        { key: null }, 'Remove the access key', closePopoutOf(pane)), 'danger', 'Take the access key off the switch'), actions.firstChild);
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Create the key on the dashboard, under your user profile, and enter its ID and secret here. The switch never shows the secret again.'));
    } };
  }

  // The dashboard address: the switch takes a new one over SNMP only of the
  // kind it holds (IPv4 over IPv4, a name over a name; .253, 21 Dec 2026).
  function cbdAddrTab(s, c) {
    const v4 = c.addressKind === 'ipv4';
    return { label: 'IP address/name', fill: (pane) => {
      const sec = formSection(v4 ? 'By IP address' : 'By name');
      const box = textInput(c.address || '', v4 ? '192.0.2.10' : 'dashboard.example.com'); box.size = v4 ? 16 : 40; box.maxLength = v4 ? 15 : 253;
      sec.body.appendChild(field(v4 ? 'IP address' : 'Name', box));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set address');
      apply.addEventListener('click', (e) => {
        const a = box.value.trim();
        if (!a) { toast('Enter the dashboard’s ' + (v4 ? 'IP address' : 'name') + '.', 'error'); return; }
        adminxWrite(s, e.currentTarget, '/api/dashboard', { address: a }, 'Set the dashboard address', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The switch keeps this as ' + (v4 ? 'an IP address' : 'a name') + ', so the new one must be ' + (v4 ? 'an IPv4 address' : 'a name') +
        ' too. To change to ' + (v4 ? 'a name' : 'an IP address') + ', use cbd address on the switch.'));
    } };
  }

  function paintCbdPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'adminextras', 'the Cisco Business Dashboard settings');
    if (!d) return;
    const c = d.dashboard;
    if (!c) { adminxMissing(s, body, 'a Cisco Business Dashboard probe'); return; }
    // The switch clears the probe's database only while the probe is off
    // (admin-extras-forms-probe, 15 Dec 2026), so the button follows it.
    if (gateMoved(s, p, 'cbdprobe', !!c.probe)) return;
    if (!s._ktReconcile) {
      const clearBtn = headBtn('Clear Probe Database', (e) => adminxWrite(s, e.currentTarget, '/api/dashboard/clear-probe', {}, 'Clear the probe database'),
        c.probe ? 'Turn off Probe operation first: the switch clears the database only while the probe is off' : 'Forget what the probe has learned about the network');
      clearBtn.disabled = !!c.probe;
      setHeadActions(p, [clearBtn]);
    }
    const mods = c.logModules || {};
    const allOn = CBD_MODULES.every(([k]) => mods[k]);
    const setMods = (btn, on, keys, what) => {
      const m = {};
      for (const k of keys) m[k] = on;
      return adminxWrite(s, btn, '/api/dashboard', { logModules: m }, (on ? 'Turn on ' : 'Turn off ') + what);
    };
    const rows = [
      settingRow('probe', 'Probe operation', 'The probe finds the devices on this network for Cisco Business Dashboard.',
        toggleCell(c.probe, (btn) => adminxWrite(s, btn, '/api/dashboard', { probe: !c.probe }, (c.probe ? 'Turn off' : 'Turn on') + ' the probe'), { label: 'Probe operation' })),
      settingRow('pstatus', 'Probe status', 'Whether the probe is running now.', { v: c.probeActive ? 'Active' : 'Inactive', sig: 'ps:' + c.probeActive }),
      settingRow('pver', 'Probe version', 'The probe software in this firmware.', { v: c.version || 'Not reported' }),
      settingRow('level', 'Logging threshold', 'The least severe probe message the switch logs.', { cellNode: selectSet(CBD_LEVELS, c.logLevel,
        (v, btn) => adminxWrite(s, btn, '/api/dashboard', { logLevel: v }, 'Set the logging threshold'), 'Logging threshold'), sig: 'lvl:' + c.logLevel }),
      settingRow('modall', 'All module logging', 'Logs from every part of the probe.',
        toggleCell(allOn, (btn) => setMods(btn, !allOn, CBD_MODULES.map(([k]) => k), 'logging for every module'), { label: 'All module logging' }))
    ];
    for (const [k, word] of CBD_MODULES) {
      rows.push(settingRow('mod-' + k, word + ' logging', 'Logs from the probe’s ' + word.toLowerCase() + ' module.',
        toggleCell(mods[k], (btn) => setMods(btn, !mods[k], [k], word.toLowerCase() + ' logging'), { label: word + ' logging' })));
    }
    rows.push(
      settingRow('conn', 'Dashboard connection', 'Lets the switch connect to a Cisco Business Dashboard. It needs the dashboard’s address and an access key first.',
        toggleCell(c.connection, (btn) => adminxWrite(s, btn, '/api/dashboard', { connection: !c.connection }, (c.connection ? 'Turn off' : 'Turn on') + ' the dashboard connection'),
          { label: 'Dashboard connection' })),
      settingRow('cstatus', 'Dashboard status', 'Whether the switch is talking to the dashboard now.', { v: cbdStatusWords(c) }),
      (c.addressKind === 'ipv4' || c.addressKind === 'name')
        ? adminxChangeRow(s, 'addr', 'IP address/name', 'The dashboard the switch connects to. Here it changes to another ' + (c.addressKind === 'ipv4' ? 'IPv4 address' : 'name') +
          '; to switch between an address and a name, or to remove it, use cbd address on the switch.', c.address, cbdAddrTab(s, c), 'addr:' + c.address)
        : settingRow('addr', 'IP address/name', c.address
          ? 'The dashboard the switch connects to. The switch takes an IPv6 address only from the cbd address command.'
          : 'The dashboard the switch connects to. Set the first address on the switch with cbd address; after that it can be changed here.', { v: c.address || 'Not set', sig: 'addr:' + c.address }),
      adminxChangeRow(s, 'port', 'Dashboard port', 'The dashboard’s TCP port. Default: 443.', String(c.port) + (c.port === 443 ? ' (default)' : ''), cbdPortTab(s, c), 'port:' + c.port),
      adminxChangeRow(s, 'key', 'Access key', 'The key ID and secret the switch signs in to the dashboard with. The secret is never shown.',
        c.keyIdSet ? 'Set' : 'Not set', cbdKeyTab(s, c), 'key:' + c.keyIdSet)
    );
    mountSettings(body, s, p, 'cbd:rows', rows);
  }

  // ---- Discovery - Bonjour ----

  // The IP interfaces Bonjour can advertise on: the user addresses' interfaces.
  function bonjourCandidates(s, listed) {
    const seen = new Set(listed.map(Number));
    const out = [];
    for (const a of ipv4Addresses(s)) {
      if (!a.real || seen.has(a.ifIndex) || a.ifIndex === 1800) continue;
      seen.add(a.ifIndex);
      out.push({ value: String(a.ifIndex), label: l3Iface(s, a.ifIndex).name + ' (' + a.ip + ')' });
    }
    return out;
  }

  function bonjourAddTab(s, bj) {
    return { label: 'Add', fill: (pane) => {
      const opts = bonjourCandidates(s, bj.interfaces || []);
      const sec = formSection('Add an interface');
      if (!opts.length) {
        sec.body.appendChild(el('div', 'card-sub', 'Every IP interface is already in the table. Give a VLAN an address on ' + PAGES.ipv4.title + ' to add it here.'));
        pane.appendChild(sec.sec);
        return;
      }
      const sel = selectInput(opts, opts[0].value);
      sec.body.appendChild(field('Interface', sel));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add');
      apply.addEventListener('click', (e) => adminxWrite(s, e.currentTarget, '/api/bonjour/interface', { ifIndex: Number(sel.value) },
        'Add the interface to Bonjour', closePopoutOf(pane)));
      pane.appendChild(actions);
    } };
  }

  function paintBonjourPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'adminextras', 'the Bonjour settings');
    if (!d) return;
    const bj = d.bonjour;
    if (!bj) { adminxMissing(s, body, 'Bonjour'); return; }
    mountSettings(body, s, p, 'bj:rows', [
      settingRow('on', 'Discovery', 'The switch advertises its web page, SSH and other services by Bonjour, so computers on the network find it by name.',
        toggleCell(bj.enabled, (btn) => adminxWrite(s, btn, '/api/bonjour', { enabled: !bj.enabled }, (bj.enabled ? 'Turn off' : 'Turn on') + ' Bonjour discovery'),
          { label: 'Discovery' }))
    ]);
    if (!s._ktReconcile) {
      body.appendChild(subHead('Bonjour Discovery Interface Control Table', '', s.target
        ? [headBtn('+ Add interface', () => openTabbedPopout(s, 'Add a Bonjour interface', [bonjourAddTab(s, bj)], []))] : []).node);
    }
    const addrOf = {};
    for (const a of ipv4Addresses(s)) if (!addrOf[a.ifIndex]) addrOf[a.ifIndex] = a.ip;
    mountInto(body, s, p, 'bj:list', ['Interface Name', 'IP Address', ''], (bj.interfaces || []).map((ifx) => {
      const name = l3Iface(s, ifx).name;
      return {
        key: 'bj:' + ifx,
        cells: [{ v: name }, { v: addrOf[ifx] || 'No address', mono: !!addrOf[ifx] },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => adminxWrite(s, e.currentTarget, '/api/bonjour/interface/delete', { ifIndex: ifx }, 'Take ' + name + ' out of Bonjour'),
            'danger', 'Stop advertising on ' + name)]), sig: 'bjd:' + ifx }]
      };
    }));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Bonjour will only advertise on the IP interfaces configured in the Bonjour Discovery Interface Control Table.'));
  }
