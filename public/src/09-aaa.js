  // =================================================================
  // 09-aaa.js: 802.1X global settings and AAA (RADIUS/TACACS+) servers.
  // =================================================================

  // Global 802.1X settings for the Sessions & authentication panel: port-based
  // auth enable, guest VLAN id/timeout, and the notification (trap) toggles -
  // all scalar read-write objects. Shown always; editable controls write via
  // SNMP SET and the switch enforces access.
  const DOT1X_G = {
    sysAuth:   { oid: '1.0.8802.1.1.1.1.1.1', kind: 'enable' },        // enabled(1)/disabled(2)
    guestVid:  { oid: '1.3.6.1.4.1.9.6.1.101.95.4', kind: 'int' },     // 0 = none
    guestTime: { oid: '1.3.6.1.4.1.9.6.1.101.95.19', kind: 'int' },    // 0..180
    macSucc:   { oid: '1.3.6.1.4.1.9.6.1.101.95.20', kind: 'truth' },
    macFail:   { oid: '1.3.6.1.4.1.9.6.1.101.95.21', kind: 'truth' },
    suppSucc:  { oid: '1.3.6.1.4.1.9.6.1.101.95.29', kind: 'truth' },
    suppFail:  { oid: '1.3.6.1.4.1.9.6.1.101.95.30', kind: 'truth' },
    webQuiet:  { oid: '1.3.6.1.4.1.9.6.1.101.95.25', kind: 'truth' }
  };
  const D1XG_SCALAR = {
    sysAuth: 'dot1xPaeSystemAuthControl', guestVid: 'rldot1xGuestVlanVID', guestTime: 'rldot1xGuestVlanTimeInterval',
    macSucc: 'rldot1xMacAuthSuccessTrapEnabled', macFail: 'rldot1xMacAuthFailureTrapEnabled',
    suppSucc: 'rldot1xSupplicantSuccessTrapEnabled', suppFail: 'rldot1xSupplicantFailureTrapEnabled',
    webQuiet: 'rldot1xWebQuietFailureTrapEnabled'
  };

  // The scalars the 802.1X writes touch, re-read after a write: name -> OID.
  function d1xScalarMap() {
    const m = {};
    for (const key of Object.keys(DOT1X_G)) m[D1XG_SCALAR[key]] = DOT1X_G[key].oid;
    m.rldot1xMacWebAuthSuccessTrapEnabled = '1.3.6.1.4.1.9.6.1.101.95.26';
    m.rldot1xMacWebAuthFailureTrapEnabled = '1.3.6.1.4.1.9.6.1.101.95.27';
    m.rldot1xMacAuthEapEnabled = '1.3.6.1.4.1.9.6.1.101.95.35';
    m.rldot1xMacAuthUserGroupsize = '1.3.6.1.4.1.9.6.1.101.95.36';
    m.rldot1xMacAuthUserSeparator = '1.3.6.1.4.1.9.6.1.101.95.37';
    m.rldot1xMacAuthUserLowercase = '1.3.6.1.4.1.9.6.1.101.95.38';
    return m;
  }
  // One 802.1X setting row's write: set, mark unsaved, re-read the scalars
  // and repaint the panel, so the row shows what the switch now holds.
  // whole: re-read every scalar, for one that is not in d1xScalarMap.
  function d1xWrite(s, btn, vbs, failLabel, whole) {
    return runButtonAction(btn, {
      failLabel,
      run: () => snmpSetResult(s, vbs),
      onApplied: () => markConfigDirty(s),
      settle: () => (whole ? refreshTables(s, ['scalars']) : refreshScalars(s, d1xScalarMap()).then(() => repaintPanel(s, 'aaa')))
    });
  }

  // Authentication Method: the two methods of the switch's list "default",
  // rlAAAEapMethodType1 and 2 (0 none left to try, 1 RADIUS, 2 let in).
  const EAP_LIST = '7.100.101.102.97.117.108.116';
  const EAP_WAYS = [['1,2', 'RADIUS, None'], ['1,0', 'RADIUS'], ['2,0', 'None']];

  /**
   * MAC Authentication Password: the user name's own MAC address, or one
   * password for every device. The switch never gives it back, only its MD5
   * (none while it uses the user name).
   */
  function macAuthPasswordCtl(s, md5) {
    const box = el('input'); box.type = 'password'; box.maxLength = 32; box.autocomplete = 'new-password';
    box.setAttribute('aria-label', 'Password, plaintext');
    const start = md5 ? 'keep' : 'default';
    const pick = radioPick((md5 ? [{ value: 'keep', label: 'Keep the current password' }] : [])
      .concat([{ value: 'default', label: 'Use default (Username)' }, { value: 'plain', label: 'Plaintext', extra: box }]), start, 'Password');
    const warn = cleartextWarning(s, 'the password');
    const node = el('span', 'set-ctl'); node.appendChild(pick.node);
    if (warn) { warn.hidden = true; pick.onChange(() => { warn.hidden = pick.value() !== 'plain'; }); node.appendChild(warn); }
    return staged(node, {
      dirty: () => pick.value() !== start,
      send: (btn) => {
        const own = pick.value() === 'plain';
        if (own && !box.value) { toast('Enter the password.', 'error'); box.focus(); return null; }
        return d1xWrite(s, btn, [{ oid: '1.3.6.1.4.1.9.6.1.101.95.39.0', type: 'OctetString', value: own ? box.value : '' }], 'Set the MAC authentication password', true);
      },
      reset: () => { pick.set(start); box.value = ''; }
    });
  }

  // TruthValue is true(1)/false(2); enable objects use enabled(1)/disabled(2).
  // Decide by the leading numeric value (1 = on) when present, else by text.
  function d1xTruthy(v) {
    const str = String(v == null ? '' : v).trim();
    const m = str.match(/\((\d+)\)\s*$/) || str.match(/^(\d+)$/);   // "true (1)" or "1"
    if (m) return parseInt(m[1], 10) === 1;
    return /^(true|enabled|on|yes)$/i.test(str);
  }

  /**
   * The 802.1X switch-wide settings, one row each in the switch's order.
   * Returns whether the switch has 802.1X.
   */
  function buildDot1xGlobal(s, body, h, p) {
    const sc = (name) => (h.scalars && h.scalars[name]);
    const dvS = (name) => { const c = sc(name); return c ? (c.display !== undefined && c.display !== '' ? c.display : c.value) : undefined; };
    // Only show if the switch reports at least the global control (i.e. it
    // supports 802.1X).
    if (dvS('dot1xPaeSystemAuthControl') === undefined && dvS('rldot1xGuestVlanVID') === undefined) return false;
    const truthy = d1xTruthy;
    const isOn = truthy(dvS('dot1xPaeSystemAuthControl'));
    // The On or Off tag says 802.1X's state, on 802.1X's own page only.
    if (pageKey(s) === 'dot1x') setHeadTag(p, isOn ? 'On' : 'Off', isOn ? 'ok' : 'off'); else setHeadTag(p, '');

    const curGuest = dvS('rldot1xGuestVlanVID') != null ? String(dvS('rldot1xGuestVlanVID')) : '0';
    const voiceVid = String(dvS('vlanVoiceOperVid') || '').replace(/[^\d]/g, '');
    const vlanList = ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((n) => Number.isFinite(n) && n > 1 && String(n) !== voiceVid).sort((a, b) => a - b);
    const gOpts = [].concat(vlanList.map((v) => ({ label: vlanLabel(s, v), value: String(v) })));
    // Keep the current value visible even if it's VLAN 1 or the voice VLAN (so state is honest).
    if (curGuest !== '0' && !vlanList.some((v) => String(v) === curGuest)) gOpts.push({ label: curGuest + (curGuest === voiceVid ? ' (voice)' : (curGuest === '1' ? ' (default)' : '')), value: curGuest });
    const rawTime = dvS('rldot1xGuestVlanTimeInterval');
    const curTime = rawTime == null || !Number.isFinite(Number(rawTime)) ? null : Number(rawTime);
    // The switch's own pair: Immediate (0) or a wait of 30 to 180 seconds.
    const timeCtl = curTime == null ? null : numberSet(curTime, 30, 180,
      (n, btn) => d1xWrite(s, btn, [{ oid: DOT1X_G.guestTime.oid + '.0', type: 'Integer', value: n }], 'Set the guest VLAN timeout'),
      'Guest VLAN timeout in seconds', { unit: 's', preset: { label: 'Immediate', value: 0 } });

    // Turning port-based sign-in off opens every 802.1X port, so it asks twice (B8).
    const onRow = settingRow('on', 'Port-based authentication', 'Devices must sign in (802.1X) before the port lets traffic through, on ports set to ask.',
      toggleCell(isOn, (btn) => d1xWrite(s, btn, [{ oid: DOT1X_G.sysAuth.oid + '.0', type: 'Integer', value: isOn ? 2 : 1 }],
        isOn ? 'Turn off 802.1X' : 'Turn on 802.1X'), { danger: true, label: 'Port-based authentication', confirmText: 'Tap again to turn off 802.1X' }));
    // Hidden until on (A5): with 802.1X off, its guest VLAN, MAC
    // authentication and traps are not drawn.
    const kept = isOn ? [] : [curGuest !== '0' && 'guest VLAN ' + curGuest];
    if (gateMoved(s, p, 'd1x', [isOn, kept])) return true;
    if (!isOn) {
      mountSettings(body, s, p, 'd1x:sw', [onRow]);
      if (!s._ktReconcile) body.appendChild(offNote('Turn on port-based authentication to set its guest VLAN, MAC authentication and traps', kept));
      return true;
    }
    const gOn = enableBox(curGuest !== '0', 'Guest VLAN');
    const gId = selectInput(gOpts, curGuest !== '0' ? curGuest : (gOpts[0] || {}).value);
    gId.setAttribute('aria-label', 'Guest VLAN ID');
    const gCtl = el('span', 'set-ctl'); gCtl.appendChild(gId);
    const gSync = () => { gId.disabled = !gOn.on(); };
    gOn.onChange(gSync); gSync();
    stagedTogether([gOn.node, gCtl], {
      value: () => (gOn.on() ? gId.value : '0'),
      send: (val, btn) => d1xWrite(s, btn, [{ oid: DOT1X_G.guestVid.oid + '.0', type: 'Gauge', value: parseInt(val, 10) }], 'Set the guest VLAN'),
      reset: () => { gOn.set(curGuest !== '0'); if (curGuest !== '0') gId.value = curGuest; gSync(); }
    });
    const gSig = 'g:' + curGuest + ':' + gOpts.map((o) => o.value + o.label).join(',');
    const m1 = sc('rlAAAEapMethodType1'), m2 = sc('rlAAAEapMethodType2');
    const way = m1 ? [m1.value, (m2 && m2.value) || 0].join(',') : null;
    const ways = EAP_WAYS.map(([value, label]) => ({ value, label }));
    mountSettings(body, s, p, 'd1x:sw', [
      onRow,
      way && settingRow('method', 'Authentication method', 'Where the switch checks a sign-in. RADIUS, None lets everyone in when no RADIUS server answers. None lets everyone in without asking.',
        { cellNode: choiceSet(ways, way, (v, btn) => {
          const [a, b] = v.split(',').map(Number);
          return d1xWrite(s, btn, [2, 3].map((c, i) => ({ oid: '1.3.6.1.4.1.9.6.1.101.97.1.1.' + c + '.' + EAP_LIST, type: 'Integer', value: i ? b : a })), 'Set the authentication method', true);
        }, 'Authentication method'), sig: 'eap:' + way }),
      // rldot1xGuestVlanVID is a VlanIndex - this firmware wants it as Gauge,
      // not Integer (Integer gave WrongType), matching the switchport VLAN writes.
      settingRow('guest', 'Guest VLAN', 'Puts devices that can’t sign in on a VLAN of their own.', { cellNode: gOn.node, sig: gSig }),
      settingRow('guestid', 'Guest VLAN ID', '', { cellNode: gCtl, sig: gSig }),
      settingRow('gtime', 'Guest VLAN timeout', 'Seconds a port waits for a sign-in before it puts the device in the guest VLAN.',
        timeCtl ? { cellNode: timeCtl, sig: 't:' + curTime } : { v: 'Not reported' })
    ].filter(Boolean));
    const sub = (title) => { if (!s._ktReconcile) body.appendChild(subHead(title, '').node); };
    const numOf = (name) => { const v = String(dvS(name) == null ? '' : dvS(name)); const m = v.match(/\((\d+)\)/) || v.match(/^(\d+)$/); return m ? parseInt(m[1], 10) : 0; };

    // ---- Trap Settings ----
    // The switch keeps one value for success and one for failure, each saying
    // which sign-in methods send a trap (switch and MIB):
    //   0 none | 1 802.1X | 2 MAC and 802.1X | 3 MAC | 4 web
    //   5 web and 802.1X | 6 web and MAC | 7 all three
    // The page shows them as the switch's does, one tick box for each.
    const TRAP_METHODS = [[], ['x'], ['mac', 'x'], ['mac'], ['web'], ['web', 'x'], ['web', 'mac'], ['web', 'mac', 'x']];
    const succ = numOf('rldot1xMacWebAuthSuccessTrapEnabled'), fail = numOf('rldot1xMacWebAuthFailureTrapEnabled');
    const flags = [['suppFail', truthy(dvS(D1XG_SCALAR.suppFail))], ['suppSucc', truthy(dvS(D1XG_SCALAR.suppSucc))], ['webQuiet', truthy(dvS(D1XG_SCALAR.webQuiet))]];
    const has = (n, m) => (TRAP_METHODS[n] || []).includes(m);
    const was = { xFail: has(fail, 'x'), xSucc: has(succ, 'x'), macFail: has(fail, 'mac'), macSucc: has(succ, 'mac'), webFail: has(fail, 'web'), webSucc: has(succ, 'web') };
    for (const [k, on] of flags) was[k] = on;
    const TRAPS = [['xFail', '802.1X authentication failure traps', 'A device could not sign in with 802.1X.'], ['xSucc', '802.1X authentication success traps', 'A device signed in with 802.1X.'],
      ['macFail', 'MAC authentication failure traps', 'A device was refused by its MAC address.'], ['macSucc', 'MAC authentication success traps', 'A device was let in by its MAC address.'],
      ['suppFail', 'Supplicant authentication failure traps', 'This switch could not sign in to the switch it is plugged into.'], ['suppSucc', 'Supplicant authentication success traps', 'This switch signed in to the switch it is plugged into.'],
      ['webFail', 'Web authentication failure traps', 'Someone could not sign in on the web page.'], ['webSucc', 'Web authentication success traps', 'Someone signed in on the web page.'],
      ['webQuiet', 'Web authentication quiet traps', 'A device failed too many web sign-ins and is held off for a while.']];
    const boxes = TRAPS.map(([k, title]) => enableBox(was[k], title));
    const methodOf = (now, kind) => {
      const on = [['x', 'x'], ['mac', 'mac'], ['web', 'web']].filter(([m]) => now[m + kind]).map(([m]) => m);
      return TRAP_METHODS.findIndex((l) => l.length === on.length && on.every((m) => l.includes(m)));
    };
    stagedTogether(boxes.map((b) => b.node), {
      value: () => Object.fromEntries(TRAPS.map(([k], i) => [k, boxes[i].on()])),
      send: (now, btn) => {
        const vbs = [], base = '1.3.6.1.4.1.9.6.1.101.95.';
        const s1 = methodOf(now, 'Succ'), f1 = methodOf(now, 'Fail');
        if (s1 !== succ) vbs.push({ oid: base + '26.0', type: 'Integer', value: s1 });
        if (f1 !== fail) vbs.push({ oid: base + '27.0', type: 'Integer', value: f1 });
        for (const [k, on] of flags) if (now[k] !== on) vbs.push({ oid: DOT1X_G[k].oid + '.0', type: 'Integer', value: now[k] ? 1 : 2 });
        return d1xWrite(s, btn, vbs, 'Set the 802.1X traps');
      },
      reset: () => TRAPS.forEach(([k], i) => boxes[i].set(was[k]))
    });
    sub('Trap Settings');
    const trapSig = 'tr:' + JSON.stringify(was);
    mountSettings(body, s, p, 'd1x:traps', TRAPS.map(([k, title, desc], i) => settingRow('t:' + k, title, desc, { cellNode: boxes[i].node, sig: trapSig })));

    // ---- MAC-Based Authentication Settings ----
    // How the switch writes a device's MAC address as the user name it signs
    // the device in with.
    const mab = (oid, label, of) => (v, btn) => d1xWrite(s, btn, [{ oid: '1.3.6.1.4.1.9.6.1.101.95.' + oid + '.0', type: 'Integer', value: of ? of(v) : Number(v) }], label);
    const pick = (key, title, desc, opts, cur, send) => settingRow(key, title, desc, { cellNode: choiceSet(opts, cur, send, title), sig: key + ':' + cur });
    const eap = truthy(dvS('rldot1xMacAuthEapEnabled')) ? '1' : '2', low = truthy(dvS('rldot1xMacAuthUserLowercase')) ? '1' : '2';
    sub('MAC-Based Authentication Settings');
    mountSettings(body, s, p, 'd1x:mab', [pick('m:type', 'MAC authentication type', 'How the switch asks the RADIUS server about a device: over EAP, or as a plain RADIUS request.',
      [{ label: 'EAP', value: '1' }, { label: 'RADIUS', value: '2' }], eap, mab(35, 'Set the MAC authentication type'))]);
    sub('Username Format');
    mountSettings(body, s, p, 'd1x:mabname', [
      pick('m:group', 'Group size', 'How many characters of the MAC address stand together in the user name.',
        ['1', '2', '4', '12'].map((v) => ({ label: v, value: v })), String(numOf('rldot1xMacAuthUserGroupsize') || 2), mab(36, 'Set the group size')),
      pick('m:sep', 'Group separator', 'What stands between the groups.',
        [{ label: '-', value: '1' }, { label: ':', value: '2' }, { label: '.', value: '3' }], String(numOf('rldot1xMacAuthUserSeparator') || 1), mab(37, 'Set the group separator')),
      pick('m:case', 'Case', 'Whether letters in the user name are small or capital.',
        [{ label: 'Lowercase', value: '1' }, { label: 'Uppercase', value: '2' }], low, mab(38, 'Set the case'))
    ]);
    if (sc('rldot1xMacAuthPasswordMD5')) {
      const md5 = String(sc('rldot1xMacAuthPasswordMD5').value || '').replace(/[^0-9a-fA-F]/g, '').toLowerCase();
      sub('MAC Authentication Password');
      mountSettings(body, s, p, 'd1x:mabpass', [
        settingRow('m:pass', 'Password', 'What the switch sends the RADIUS server as a device\u2019s password.', { cellNode: macAuthPasswordCtl(s, md5), sig: 'mp:' + md5 }),
        settingRow('m:md5', 'Password MD5 digest', 'Tells two passwords apart without showing them.', { v: md5 || '\u2014', mono: true })
      ]);
    }
    return true;
  }

  // ---- AAA servers (RADIUS + TACACS+) ----
  // Keyed tables (B2/B3) in the Sessions & authentication panel, reconciled in
  // place like the rest of it. A row opens the server in the standard pop-out:
  // its settings (an editor, or read-only without write access) and, for
  // RADIUS, its RFC 4668 counters. The shared key is write-only on the switch,
  // so only whether one is set is ever shown.
  const RADIUS_USAGE = { 1: 'login', 2: '802.1X', 3: 'all', 4: 'wireless' };
  const AAA_TABLES = ['radiusServers', 'radiusStats', 'tacacsServers'];
  function aaaDv(cell) {
    return (cell && (cell.display !== undefined && cell.display !== null && cell.display !== ''))
      ? cell.display : (cell && cell.value !== undefined ? cell.value : '');
  }
  // InetAddress columns arrive as raw bytes (hex). Decode to a readable IP.
  function aaaInetAddr(cell) {
    const raw = (cell && cell.value !== undefined && cell.value !== null && cell.value !== '') ? cell.value : aaaDv(cell);
    if (raw === '' || raw === null || raw === undefined) return '';
    const str = String(raw).replace(/\s*\(hex\)\s*$/i, '');
    if (/^\d{1,3}(\.\d{1,3}){3}$/.test(str) || str.indexOf(':') >= 0) return str;
    const hex = str.replace(/0x/gi, '').replace(/[^0-9a-fA-F]/g, '');
    if (hex.length === 8) return [0, 2, 4, 6].map((i) => parseInt(hex.substr(i, 2), 16)).join('.');
    if (hex.length === 32) return (hex.match(/.{4}/g) || []).join(':').replace(/\b0+(\w)/g, '$1');
    return str;
  }
  function aaaKeyStatus(useGlobalCell, keyCell) {
    if (/true|1|yes/i.test(String(aaaDv(useGlobalCell)))) return 'global default';
    const k = aaaDv(keyCell);
    const hex = String(k).replace(/[^0-9a-fA-F]/g, '');
    return (k !== '' && k !== null && k !== undefined && !/^0+$/.test(hex)) ? 'set' : 'none';
  }
  // The servers as the table, the pop-out and the writes read them.
  function aaaModel(h) {
    h = h || {};
    const stats = new Map();
    for (const r of (h.radiusStats || [])) { const a = aaaInetAddr(r.radiusAuthServerAddress); if (a) stats.set(String(a), r); }
    const radius = (h.radiusServers || []).map((r) => {
      const addr = aaaInetAddr(r.rlRadiusServerInetAddress);
      return { addr, authPort: aaaDv(r.rlRadiusServerInetAuthPortNumber), acctPort: aaaDv(r.rlRadiusServerInetAcctPortNumber),
        priority: aaaDv(r.rlRadiusServerInetPriority),
        usage: RADIUS_USAGE[Number(aaaDv(r.rlRadiusServerInetUsage))] || aaaDv(r.rlRadiusServerInetUsage),
        timeout: aaaDv(r.rlRadiusServerInetTimeout), retries: aaaDv(r.rlRadiusServerInetRetries),
        deadtime: aaaDv(r.rlRadiusServerInetDeadtime), source: aaaDv(r.rlRadiusServerInetSource),
        forceMsgAuth: r.rlRadiusServerInetMessageAuthForceValidation == null ? null : /true|^1$/i.test(String(aaaDv(r.rlRadiusServerInetMessageAuthForceValidation))),
        key: aaaKeyStatus(r.rlRadiusServerInetUseGlobalDefaultKey, r.rlRadiusServerInetKey),
        useGlobalKey: /true|1|yes/i.test(String(aaaDv(r.rlRadiusServerInetUseGlobalDefaultKey))),
        stats: stats.get(String(addr)) || null };
    });
    const tacacs = (h.tacacsServers || []).map((r) => {
      const statusRaw = String(aaaDv(r.rlTacacsServerInetConnectionStatus));
      return { addr: aaaInetAddr(r.rlTacacsServerInetAddress), port: aaaDv(r.rlTacacsServerInetPortNumber),
        status: statusRaw, connected: /connected\(0\)|^0$|^connected$/i.test(statusRaw) && !/not/i.test(statusRaw),
        type: aaaDv(r.rlTacacsServerInetConnectionType), priority: aaaDv(r.rlTacacsServerInetPriority),
        single: r.rlTacacsServerInetConnectionType == null ? null : /single|^0$/i.test(String(aaaDv(r.rlTacacsServerInetConnectionType))),
        timeout: aaaDv(r.rlTacacsServerInetTimeout),
        key: aaaKeyStatus(r.rlTacacsServerInetUseGlobalDefaultKey, r.rlTacacsServerInetKey),
        useGlobalKey: /true|1|yes/i.test(String(aaaDv(r.rlTacacsServerInetUseGlobalDefaultKey))) };
    });
    return { radius, tacacs };
  }
  // Whether this credential may change the switch's config (a full SNMP Admin).
  // Learned from the SNMP configuration panel when it has loaded; otherwise
  // asked once here, and the panel repainted when the answer arrives.
  function aaaEditable(s) {
    const known = (s._snmp && s._snmp.editable) || s._aaaEditable;
    if (known === undefined && !s._aaaAccessPending && s.target) {
      s._aaaAccessPending = true;
      snmpCfgPost(s, 'access').then((access) => {
        s._aaaEditable = !!(access && access.ok && access.level === 'full');
        s._aaaAccessPending = false;
        repaintPanel(s, 'aaa');
      }).catch(() => { s._aaaAccessPending = false; });
    }
    return !!known;
  }
  // The session negotiates privacy, so a shared key typed here is encrypted.
  const aaaIsV3Priv = (s) => sessionHasPrivacy(s);
  function aaaRefresh(s) { return refreshTables(s, AAA_TABLES); }
  // One add/edit/delete. A 409 carries the server's warning that the shared key
  // would cross the network in cleartext; the caller asks before resending.
  async function aaaWrite(s, url, payload) {
    s.writeBusy = true;
    try {
      const { status, body } = await apiPost(url, Object.assign({ target: s.target }, payload));
      if (status === 409 && body && body.warning) return { ok: false, warning: body.warning, error: body.warning };
      if (body && body.ok) return { ok: true };
      return { ok: false, error: (body && body.error) || 'the switch rejected it' };
    } catch (e) {
      return { ok: false, error: 'lost contact with the local server: ' + e.message };
    } finally { s.writeBusy = false; }
  }

  // A RADIUS server's state from its RFC 4668 counters.
  function radiusState(stats) {
    if (!stats) return { v: 'Not asked yet', pill: 'idle' };
    let answers = 0, timeouts = 0;
    for (const [k, v] of Object.entries(stats)) {
      const n = Number(v && typeof v === 'object' ? v.value : v) || 0;
      if (/Access(Accepts|Rejects|Challenges)$/.test(k)) answers += n;
      else if (/Timeouts$/.test(k)) timeouts += n;
    }
    if (answers) return { v: 'Answering', pill: 'good' };
    if (timeouts) return { v: 'Not answering', pill: 'warn' };
    return { v: 'Not asked yet', pill: 'idle' };
  }
  const RADIUS_USED_FOR = { login: 'Admin login', '802.1X': '802.1X', all: '802.1X, admin login', wireless: 'Wireless' };

  // The sign-in servers, as the switch's own pages have them: the RADIUS
  // Table on Security > RADIUS Client and the TACACS+ Server Table on
  // Security > TACACS+ Client, each a keyed table (B2/B3) under its own
  // sub-heading. A row opens the server in the pop-out; Delete asks twice (B8).
  function buildAaaServers(s, body, h, p) {
    const editable = aaaEditable(s);
    const model = aaaModel(h);
    const sc = (k) => (h.scalars && h.scalars[k]);
    const isOn = (k) => sc(k) && /true|enable|1|yes/i.test(String(sc(k).display || sc(k).value));
    const del = (kind, url, payload, addr) => actBtnConfirm('Delete', (e) => {
      runButtonAction(e.currentTarget, {
        failLabel: 'Delete ' + (kind === 'radius' ? 'RADIUS' : 'TACACS+') + ' server',
        run: () => aaaWrite(s, url, payload),
        ok: (r) => r && r.ok,
        error: (r) => (r && r.error) || 'the switch rejected it',
        onApplied: () => markConfigDirty(s),
        settle: () => aaaRefresh(s)
      });
    }, 'danger', 'Delete server ' + addr);
    const acts = (kind, addr, delBtn) => ({ cellNode: actGroup([actBtn(editable ? 'Edit' : 'Open', () => openAaaServer(s, kind, addr)), editable ? delBtn : null]), sig: 'a' + (editable ? 1 : 0) });
    const byOrder = (x, y) => x.order - y.order;
    // 0 or none of its own: the switch-wide default stands.
    const bare = (v) => String(v == null ? '' : v).replace(/,/g, '');
    const dfl = (v) => ({ v: bare(v) === '' || bare(v) === '0' ? 'Default' : bare(v), mono: true });
    const keyCell = (r) => ({ v: r.useGlobalKey ? 'Default' : (r.key === 'set' ? 'Set' : 'None') });
    const kinds = [
      { kind: 'radius', title: 'RADIUS Table', add: '+ RADIUS server', on: 'rlAAARadiusEnabled', word: 'RADIUS',
        cols: ['Server', 'Priority', 'Key string', 'Timeout for reply', 'Authentication port', 'Accounting port', 'Retries', 'Dead time', 'Usage type', 'Force message authenticator', 'Status', ''],
        rows: model.radius.map((r) => ({ order: Number(r.priority) || 0, key: 'radius:' + r.addr, cells: [
          { v: r.addr, click: { open: () => openAaaServer(s, 'radius', r.addr) } },
          { v: bare(r.priority), mono: true }, keyCell(r), dfl(r.timeout), { v: bare(r.authPort), mono: true }, { v: bare(r.acctPort), mono: true }, dfl(r.retries), dfl(r.deadtime),
          { v: RADIUS_USED_FOR[enumWord(String(r.usage))] || r.usage }, { v: r.forceMsgAuth == null ? '' : onOffWord(r.forceMsgAuth) }, radiusState(r.stats),
          acts('radius', r.addr, del('radius', '/api/aaa/radius/delete', { address: r.addr, authPort: r.authPort, acctPort: r.acctPort }, r.addr))] })),
        none: 'No RADIUS server yet. Without one, 802.1X has no one to ask, and admin logins can only use TACACS+ or the switch’s own users.' },
      { kind: 'tacacs', title: 'TACACS+ Server Table', add: '+ TACACS+ server', on: 'rlAAATacacsEnabled', word: 'TACACS+',
        cols: ['Server', 'Priority', 'Key string', 'Timeout for reply', 'Authentication IP port', 'Single connection', 'Status', ''],
        rows: model.tacacs.map((r) => ({ order: Number(r.priority) || 0, key: 'tacacs:' + r.addr, cells: [
          { v: r.addr, click: { open: () => openAaaServer(s, 'tacacs', r.addr) } },
          { v: bare(r.priority), mono: true }, keyCell(r), dfl(r.timeout), { v: bare(r.port), mono: true }, { v: r.single == null ? '' : (r.single ? 'Enabled' : 'Disabled') }, { pill: r.connected ? 'good' : 'idle', v: r.connected ? 'Connected' : 'Not connected' },
          acts('tacacs', r.addr, del('tacacs', '/api/aaa/tacacs/delete', { address: r.addr }, r.addr))] })),
        none: 'No TACACS+ server yet. Without one, admin logins use RADIUS or the switch’s own users.' }
    ];
    // A first server added (or the last deleted) is a structural change.
    const shape = kinds.map((k) => (k.rows.length ? 1 : 0)).join('');
    if (s._ktReconcile && shape !== p._aaaShape) { s._ktStructural = true; return; }
    p._aaaShape = shape;
    p._aaaNotes = p._aaaNotes || {};
    for (const k of kinds) {
      if (!s._ktReconcile) {
        const sh = subHead(k.title, '', editable ? [headBtn(k.add, () => openAaaServer(s, k.kind, null))] : []);
        p._aaaNotes[k.kind] = sh.note;
        body.appendChild(sh.node);
      }
      if (p._aaaNotes[k.kind]) p._aaaNotes[k.kind].textContent = k.word + ' is ' + (isOn(k.on) ? 'on' : 'off');
      k.rows.sort(byOrder);
      if (k.rows.length) mountInto(body, s, p, 'aaa:' + k.kind, k.cols, k.rows);
      else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', k.none));
    }
  }

  // Accounting, from the switch's RADIUS Client and TACACS+ Client pages:
  // which server type gets a record of each management session and of each
  // 802.1X session, and how often an 802.1X session reports while it lasts
  // (rlAAAAccountingMngMethod, rlAAAAccountingDot1xMethod: none(1),
  // radius(2), tacacs(3); rlAAAAccountingDot1xInterimUpdateInterval, minutes).
  const ACCT_SCALARS = {
    rlAAAAccountingMngMethod: '1.3.6.1.4.1.9.6.1.101.79.55',
    rlAAAAccountingDot1xMethod: '1.3.6.1.4.1.9.6.1.101.79.56',
    rlAAAAccountingDot1xInterimUpdateInterval: '1.3.6.1.4.1.9.6.1.101.79.89'
  };
  const ACCT_METHOD = { 1: 'none', 2: 'radius', 3: 'tacacs' };
  // A scalar's number: "radius (2)", "2" or 2 -> 2; null when not reported.
  function acctNum(cell) {
    if (!cell) return null;
    const str = String(cell.value != null && cell.value !== '' ? cell.value : cell.display).trim();
    const m = str.match(/\((\d+)\)\s*$/) || str.match(/^(\d+)$/);
    return m ? parseInt(m[1], 10) : null;
  }
  function acctWrite(s, btn, steps, failLabel) {
    return runButtonAction(btn, {
      failLabel,
      run: async () => {
        let r = { ok: true };
        for (const [setting, value] of steps) { r = await aaaWrite(s, '/api/aaa/accounting', { setting, value }); if (!r || !r.ok) return r; }
        return r;
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch rejected it',
      onApplied: () => markConfigDirty(s),
      settle: () => refreshScalars(s, ACCT_SCALARS).then(() => repaintPanel(s, 'aaa'))
    });
  }
  function buildAaaAccounting(s, body, h, p) {
    const sc = (k) => (h.scalars && h.scalars[k]);
    const mng = ACCT_METHOD[acctNum(sc('rlAAAAccountingMngMethod'))];
    const d1x = ACCT_METHOD[acctNum(sc('rlAAAAccountingDot1xMethod'))];
    const interim = acctNum(sc('rlAAAAccountingDot1xInterimUpdateInterval'));
    if (!mng && !d1x && interim == null) return;
    const editable = aaaEditable(s);
    // ---- RADIUS Client ----
    const both = (now, btn) => {
      const steps = [];
      const wantM = now === 'mgmt' || now === 'both' ? 'radius' : (mng === 'radius' ? 'none' : mng), wantD = now === 'port' || now === 'both' ? 'radius' : 'none';
      if (mng && wantM !== mng) steps.push(['management', wantM]);
      if (d1x && wantD !== d1x) steps.push(['dot1x', wantD]);
      return acctWrite(s, btn, steps, 'Set RADIUS accounting');
    };
    const cur = mng === 'radius' ? (d1x === 'radius' ? 'both' : 'mgmt') : (d1x === 'radius' ? 'port' : 'none');
    const tac = mng === 'tacacs';
    const opts = [{ label: 'Port Based Access Control (802.1X, MAC Based, Web Authentication)', value: 'port' }]
      .concat(tac ? [] : [{ label: 'Management Access', value: 'mgmt' }, { label: 'Both Port Based Access Control and Management Access', value: 'both' }], [{ label: 'None', value: 'none' }]);
    const words = (o) => (opts.find((x) => x.value === o) || { label: 'None' }).label;
    if (!s._ktReconcile) body.appendChild(subHead('RADIUS Client', '').node);
    mountSettings(body, s, p, 'aaa:acctr', [
      settingRow('rad', 'RADIUS accounting', 'Which sessions the RADIUS servers get a record of.' + (tac ? ' Management access is recorded by TACACS+: turn TACACS+ accounting off to choose it here.' : ''),
        editable ? { cellNode: choiceSet(opts, cur, both, 'RADIUS accounting'), sig: 'rad:' + cur + tac } : { v: words(cur) })
    ].concat(interim == null ? [] : [settingRow('interim', 'Accounting period', 'Minutes between the records of a port session while it lasts. 0 sends none.',
      editable ? { cellNode: numberSet(interim, 0, 65535, (n, btn) => acctWrite(s, btn, [['interim', n]], 'Set the accounting period'), 'Accounting period, in minutes', { unit: 'min' }), sig: 'i:' + interim }
        : { v: interim ? nOf(interim, 'minute') : 'Off' })]));

    aaaDefaults(s, body, h, p, 'radius', editable);

    // ---- TACACS+ Client ----
    if (!s._ktReconcile) body.appendChild(subHead('TACACS+ Client', '').node);
    mountSettings(body, s, p, 'aaa:acctt', [settingRow('tac', 'TACACS+ accounting', 'Sends the TACACS+ servers a record of each sign-in to the switch itself.' +
      (mng === 'radius' ? ' It can only be turned on when RADIUS accounting for management access is off.' : ''),
      !mng ? { v: 'Not reported' } : (!editable || mng === 'radius' ? { v: tac ? 'Enabled' : 'Disabled' }
        : toggleCell(tac, (btn) => acctWrite(s, btn, [['management', tac ? 'none' : 'tacacs']], 'Set TACACS+ accounting'), { label: 'TACACS+ accounting' })))]);
    aaaDefaults(s, body, h, p, 'tacacs', editable);
  }

  // Use Default Parameters: what a server with none of its own uses
  // (rlRadiusGlobalDefault*, rlTacacsGlobalDefault*). The key is only ever
  // sent, never read or shown.
  const AAA_DEFAULTS = {
    radius: { word: 'RADIUS', source: 'rlRadiusGlobalDefaultSource', source6: 'rlRadiusGlobalIPv6DefaultSource', nums: [
      ['retries', 'rlRadiusGlobalDefaultRetries', 'Retries', 'How many times a server is asked before the next one is.', 1, 15, 3],
      ['timeoutSec', 'rlRadiusGlobalDefaultTimeout', 'Timeout for reply', 'How long the switch waits for an answer.', 1, 30, 3, 'sec'],
      ['deadtimeMin', 'rlRadiusGlobalDefaultDeadtime', 'Dead time', 'How long a server that did not answer is passed over. 0 never passes one over.', 0, 2000, 0, 'min']] },
    tacacs: { word: 'TACACS+', source: 'rlTacacsGlobalDefaultSourceIpInterface', source6: 'rlTacacsGlobalDefaultSourceIPv6Interface', nums: [
      ['timeoutSec', 'rlTacacsGlobalDefaultTimeout', 'Timeout for reply', 'How long the switch waits for an answer.', 1, 30, 5, 'sec']] }
  };
  function aaaDefaults(s, body, h, p, kind, editable) {
    const spec = AAA_DEFAULTS[kind], sc = (k) => (h.scalars && h.scalars[k]);
    const write = (btn, b, label) => runButtonAction(btn, {
      failLabel: label,
      run: () => aaaWrite(s, '/api/aaa/defaults', Object.assign({ kind }, b)),
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch rejected it',
      onApplied: () => markConfigDirty(s),
      settle: () => refreshTables(s, ['scalars'])
    });
    const rows = [];
    for (const [key, name, title, desc, lo, hi, dflt, unit] of spec.nums) {
      const n = acctNum(sc(name));
      if (n != null) rows.push(settingRow(key, title, desc, editable ? { cellNode: numberSet(n, lo, hi, (v, btn) => write(btn, { [key]: v }, 'Set the ' + title.toLowerCase()), title, { unit, dflt }), sig: key + n } : { v: String(n) }));
    }
    if (!rows.length) return;
    if (editable) rows.push(settingRow('key', 'Key string', 'The secret shared with servers that use the default one. The switch never shows it; a new one replaces it.' +
      (aaaIsV3Priv(s) ? '' : ' This session is not encrypted, so a key typed here is sent as plain text.'),
      { cellNode: actGroup([actBtn('Change key', () => openAaaDefaultKey(s, spec.word, write))]), sig: 'key' }));
    const src = aaaInetAddr(sc(spec.source));
    if (src) {
      const opts = [{ label: 'Auto', value: '0.0.0.0' }].concat(ipv4Addresses(s).filter((a) => a.real).map((a) => ({ label: l3Iface(s, a.ifIndex).name, value: a.ip })));
      if (!opts.some((o) => o.value === src)) opts.push({ label: src, value: src });
      rows.push(settingRow('source', 'Source IPv4 interface', 'The interface whose address the switch asks the servers from. Auto uses the one the request leaves by.',
        editable ? { cellNode: selectSet(opts, src, (v, btn) => write(btn, { source: v }, 'Set the source IPv4 interface'), 'Source IPv4 interface'), sig: 'src:' + src + opts.length } : { v: opts.find((o) => o.value === src).label }));
    }
    // The IPv6 addresses to pick from come from the ipv6 reader (ALSO_READS).
    const six = sc(spec.source6);
    if (six) {
      const v6 = s._v6Set = s._v6Set || {}, now = v6NoZone(aaaInetAddr(six)) || '::';
      if (editable && !s._ktReconcile) panelEnsure(s, 'ipv6');
      const opts = [{ label: 'Auto', value: '::' }].concat(((v6.data && v6.data.rlAddresses) || []).filter((a) => !/^f[ef]/i.test(a.address)).map((a) => ({ label: v6Name(s, a.ifIndex) + ' (' + v6NoZone(a.address) + ')', value: v6NoZone(a.address) })));
      let cur = opts.find((o) => v6Same(o.value, now));
      if (!cur) { cur = { label: now, value: now }; opts.push(cur); }
      rows.push(settingRow('source6', 'Source IPv6 interface', 'The same, for servers with an IPv6 address.',
        editable ? { cellNode: selectSet(opts, cur.value, (v, btn) => write(btn, { source6: v }, 'Set the source IPv6 interface'), 'Source IPv6 interface'), sig: 'src6:' + now + opts.length } : { v: cur.label }));
    }
    if (!s._ktReconcile) body.appendChild(el('div', 'set-title set-sub', 'Use Default Parameters'));
    mountSettings(body, s, p, 'aaa:dflt:' + kind, rows);
  }
  function openAaaDefaultKey(s, word, write) {
    const key = el('input'); key.type = 'password'; key.maxLength = 128; key.autocomplete = 'new-password'; key.setAttribute('aria-label', 'Key string');
    fieldsDialog(s, 'Default ' + word + ' key string', [['Key string', key, 'Up to 128 characters. Leave it empty for no key.']], (btn) => write(btn, { key: key.value }, 'Set the default key string'),
      { confirm: { when: () => !!key.value && !aaaIsV3Priv(s), confirmText: 'Tap again to send the key as plain text' } });
  }

  // Open a server (addr) or the add form (addr null) in the standard pop-out,
  // read from the current tables so it always shows what the switch holds now.
  function openAaaServer(s, kind, addr) {
    const model = aaaModel(s.health);
    const list = kind === 'radius' ? model.radius : model.tacacs;
    const cur = addr ? list.find((x) => x.addr === addr) : null;
    if (addr && !cur) return;
    const label = kind === 'radius' ? 'RADIUS' : 'TACACS+';
    const title = cur ? label + ' \u00b7 ' + cur.addr : 'Add ' + label + ' server';
    const tabs = [];
    if (aaaEditable(s)) tabs.push({ label: 'Server', fill: (pane, close) => aaaServerForm(s, kind, cur, pane, close) });
    else {
      tabs.push({ label: 'Server', fill: (pane) => {
        const dl = el('dl', 'port-detail-grid');
        const pairs = kind === 'radius'
          ? [['Address', cur.addr], ['Auth port', cur.authPort], ['Acct port', cur.acctPort], ['Priority', cur.priority],
            ['Usage', cur.usage], ['Timeout (s)', cur.timeout], ['Retries', cur.retries], ['Deadtime (min)', cur.deadtime],
            ['Source', cur.source], ['Shared key', cur.key]]
          : [['Address', cur.addr], ['Port', cur.port], ['Connection', cur.status], ['Type', cur.type],
            ['Priority', cur.priority], ['Timeout (s)', cur.timeout], ['Shared key', cur.key]];
        for (const [k, v] of pairs) { if (v === undefined || v === null || v === '') continue; dl.appendChild(el('dt', '', k)); dl.appendChild(el('dd', '', enumWord(String(v)))); }
        pane.appendChild(dl);
      } });
    }
    if (cur && cur.stats) {
      tabs.push({ label: 'Counters', fill: (pane) => {
        const dl = el('dl', 'port-detail-grid');
        for (const [k, v] of Object.entries(cur.stats)) {
          if (k === 'index') continue;
          const val = (v && typeof v === 'object') ? (v.display !== undefined ? v.display : v.value) : v;
          if (val === undefined || val === null || val === '') continue;
          dl.appendChild(el('dt', '', k.replace(/^radiusAuthClient/, '').replace(/^radiusAuthServer/, 'Server ').replace(/([A-Z])/g, ' $1').trim()));
          dl.appendChild(el('dd', '', enumWord(String(val))));
        }
        pane.appendChild(dl);
      } });
    }
    openTabbedPopout(s, title, tabs, []);
  }

  // The add/edit form (A5/B6/B8): one tap to save, except that a shared key
  // which would travel in cleartext asks for a second tap first.
  function aaaServerForm(s, kind, cur, pane, close) {
    const form = el('div', 'snmp-form acl-form');
    const v3Priv = aaaIsV3Priv(s);
    // A number input rejects a value it can't parse ("1,812"), so keep only
    // the numeric part of what the switch displays.
    const num = (v, ph) => {
      const i = el('input'); i.type = 'number'; if (ph) i.placeholder = ph;
      const m = v != null && v !== '' ? String(v).replace(/,/g, '').match(/-?\d+(\.\d+)?/) : null;
      if (m) i.value = m[0];
      return i;
    };
    const sec = formSection('Server');
    const addr = textInput(cur ? cur.addr : '', 'e.g. 192.168.1.3');
    if (cur) addr.disabled = true;   // the address is the row's identity
    sec.body.classList.add('form-col');
    const put = (label, ctl, hint) => { const fl = field(label, ctl); if (hint) fl.appendChild(hint); sec.body.appendChild(fl); };
    put('Server IP address', addr);
    const prio = num(cur ? cur.priority : 0); put('Priority', prio, rangeHint(0, 65535));
    if (!v3Priv) pane.appendChild(el('div', 'sw-warn', 'This session is not SNMPv3 with privacy, so a shared key entered here is sent in cleartext.'));
    const key = el('input'); key.type = 'password'; key.placeholder = cur ? '(unchanged)' : 'shared secret'; key.setAttribute('aria-label', 'Key string, user defined');
    const keyRow = el('div', 'key-row');
    const show = el('button', 'btn btn-small', 'Show'); show.type = 'button';
    show.addEventListener('click', () => { const shown = key.type === 'text'; key.type = shown ? 'password' : 'text'; show.textContent = shown ? 'Show' : 'Hide'; });
    keyRow.appendChild(key); keyRow.appendChild(show);
    const keyPick = choicePick([{ label: 'Use Default', value: 'default' }, { label: 'User Defined', value: 'user' }], cur && cur.useGlobalKey ? 'default' : 'user', 'Key string');
    keyPick.node.appendChild(keyRow);
    const gk = { get checked() { return keyPick.value() === 'default'; } };
    const syncKey = () => { key.disabled = gk.checked; show.disabled = gk.checked; };
    keyPick.onChange(syncKey); syncKey();
    put('Key string', keyPick.node);
    const timeout = num(cur ? cur.timeout : '', 'default'); put('Timeout for reply (sec)', timeout, rangeHint(1, 30));
    let authPort, acctPort, port, usageSel;
    if (kind === 'radius') {
      authPort = num(cur ? cur.authPort : 1812); put('Authentication port', authPort, rangeHint(0, 65535, 1812));
      acctPort = num(cur ? cur.acctPort : 1813); put('Accounting port', acctPort, rangeHint(0, 65535, 1813));
      const want = String((cur && cur.usage) || 'all').toLowerCase();
      const uses = [{ label: 'Login', value: 'login' }, { label: '802.1x', value: '802.1X' }, { label: 'All', value: 'all' }].concat(want === 'wireless' ? [{ label: 'Wireless', value: 'wireless' }] : []);
      const usage = choicePick(uses, (uses.find((u) => u.value.toLowerCase() === want) || uses[2]).value, 'Usage type');
      usageSel = { get value() { return usage.value(); } };
      put('Usage type', usage.node);
    } else {
      port = num(cur ? cur.port : 49); put('Authentication IP port', port, rangeHint(0, 65535, 49));
    }
    // RADIUS: Force Message Authenticator; TACACS+: Single Connection.
    const extra = enableBox(kind === 'radius' ? !!(cur && cur.forceMsgAuth) : !!(cur && cur.single), kind === 'radius' ? 'Force message authenticator' : 'Single connection');
    const extraBox = { get checked() { return extra.on(); } };
    put(kind === 'radius' ? 'Force message authenticator' : 'Single connection', extra.node);
    form.appendChild(sec.sec);

    const keyTyped = () => !gk.checked && !!key.value;
    let warned = false;   // the server said the key would go in cleartext
    const { actions, apply, msg } = applyActions('Apply');
    withConfirm(apply, (ev) => {
      clear(msg);
      const a = (addr.value || '').trim();
      if (!/^\d{1,3}(\.\d{1,3}){3}$/.test(a)) { msg.appendChild(errLine('Enter a valid IPv4 address.')); return; }
      const payload = { address: a, edit: !!cur, priority: parseInt(prio.value, 10),
        timeout: timeout.value === '' ? undefined : parseInt(timeout.value, 10),
        useGlobalKey: gk.checked, key: gk.checked ? undefined : (key.value || undefined),
        confirm: warned || (keyTyped() && !v3Priv) };
      if (kind === 'radius') Object.assign(payload, { authPort: parseInt(authPort.value, 10) || 1812, acctPort: parseInt(acctPort.value, 10) || 1813, usage: usageSel.value, forceMsgAuth: extraBox.checked });
      else Object.assign(payload, { port: parseInt(port.value, 10) || 49, singleConnection: extraBox.checked });
      const label = (cur ? 'Save ' : 'Add ') + (kind === 'radius' ? 'RADIUS' : 'TACACS+') + ' server';
      runButtonAction(ev.currentTarget, {
        failLabel: label, spinLabel: cur ? 'Saving\u2026' : 'Adding\u2026',
        run: () => aaaWrite(s, '/api/aaa/' + kind, payload),
        ok: (r) => r && r.ok,
        error: (r) => {
          if (r && r.warning) { warned = true; msg.appendChild(el('div', 'sw-warn', r.warning + ' Tap ' + apply.dataset.restLabel + ' again to send it anyway.')); return 'the key would be sent in cleartext'; }
          const e = (r && r.error) || 'the switch rejected it';
          msg.appendChild(errLine(label + ' failed: ' + e));
          return e;
        },
        onApplied: () => markConfigDirty(s),
        settle: () => aaaRefresh(s).then(() => close())
      });
    }, { when: () => keyTyped() && !v3Priv && !warned, confirmText: 'Tap again to send the key as plain text' });
    apply.dataset.restLabel = 'Apply';
    form.appendChild(actions); form.appendChild(msg);
    pane.appendChild(form);
    if (!cur) addr.focus();
  }
