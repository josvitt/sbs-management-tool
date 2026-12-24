  // =================================================================
  // 27-system.js: The System panel (clock, users, management access).
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // Reboot and firmware. The data rides the server collection as `system`
  // (module-collection.js, switch-system.js).
  //
  // s._system = { data, fetchedAt, loading, liveAt, collected }
  // data is /api/system/status's reply; data.error is set when it failed.

  const CLOCK_WORDS = {
    invalid: 'not set', manuallySet: 'set by hand', synchronizedBySntp: 'synchronized by SNTP',
    setByRtc: 'from the built-in clock', setByPnP: 'set by Plug and Play'
  };
  const SERVER_PILL = { up: 'good', down: 'crit', inProcess: 'warn' };


  // The switch's Time Zone Offset choices, in its order, as "+HH:MM".
  const TZ_OFFSETS = ['-12:00', '-11:00', '-10:00', '-09:30', '-09:00', '-08:00', '-07:00', '-06:00', '-05:00', '-04:30', '-04:00', '-03:30',
    '-03:00', '-02:00', '-01:00', '+00:00', '+01:00', '+02:00', '+03:00', '+03:30', '+04:00', '+04:30', '+05:00', '+05:30', '+05:45', '+06:00',
    '+06:30', '+07:00', '+08:00', '+08:45', '+09:00', '+09:30', '+10:00', '+10:30', '+11:00', '+12:00', '+12:45', '+13:00', '+14:00'];
  /** A reported offset ("-07:00", "7:00") as the list writes it ("+07:00"), or ''. */
  function tzOffsetKey(off) {
    const m = /^([+-]?)(\d{1,2}):(\d{2})$/.exec(String(off || '').trim());
    return m ? (m[1] === '-' ? '-' : '+') + m[2].padStart(2, '0') + ':' + m[3] : '';
  }
  /** "+05:30" as the switch's list shows it: "UTC +5:30". */
  function tzOffsetLabel(k) { return 'UTC ' + k.charAt(0) + String(Number(k.slice(1, 3))) + ':' + k.slice(4); }
  /** The Time Zone Offset choices, keeping a reported offset the list lacks. */
  function tzOffsetOptions(cur) {
    const keys = cur && !TZ_OFFSETS.includes(cur) ? TZ_OFFSETS.concat([cur]).sort((a, b) => tzMinutes(a) - tzMinutes(b)) : TZ_OFFSETS;
    return keys.map((k) => ({ label: tzOffsetLabel(k), value: k }));
  }
  function tzMinutes(k) { return (k.charAt(0) === '-' ? -1 : 1) * (Number(k.slice(1, 3)) * 60 + Number(k.slice(4))); }

  function utcOffsetWords(t) {
    if (!t.zoneOffset) return 'not reported';
    return 'UTC' + (/^[+-]/.test(t.zoneOffset) ? '' : '+') + t.zoneOffset + (t.zoneCode ? ' (' + t.zoneCode + ')' : '');
  }

  function dstWords(d) {
    if (!d || !d.mode) return 'not reported';
    if (d.mode === 'none') return 'off';
    const how = d.mode === 'recurring' ? (d.rule && d.rule.preset === 'eu' ? 'EU rule' : (d.rule && d.rule.preset === 'usa' ? 'US rule' : 'every year'))
      : (d.dates ? 'from ' + d.dates.start + ' to ' + d.dates.end : 'on set dates');
    return 'on, ' + how + (d.offsetMin ? ', ' + d.offsetMin + ' min' : '') + (d.code ? ' (' + d.code + ')' : '');
  }

  // The switch's local time now, from this computer's clock and the
  // switch's total UTC offset, as "YYYY-MM-DD hh:mm:ss".
  function switchLocalNow(offsetSec) {
    const d = new Date(Date.now() + (Number(offsetSec) || 0) * 1000);
    const p2 = (n) => String(n).padStart(2, '0');
    return d.getUTCFullYear() + '-' + p2(d.getUTCMonth() + 1) + '-' + p2(d.getUTCDate()) + ' ' +
      p2(d.getUTCHours()) + ':' + p2(d.getUTCMinutes()) + ':' + p2(d.getUTCSeconds());
  }

  // A time box leaves the seconds off when they are 0.
  const clockSeconds = (v) => (/^\d\d:\d\d$/.test(v) ? v + ':00' : v);

  // A length of time in words: "90 seconds", "5 minutes", "3 hours", "2 days".
  function durWords(secs) {
    if (secs == null) return '';
    if (secs < 120) return secs + ' seconds';
    if (secs < 7200) return Math.round(secs / 60) + ' minutes';
    if (secs < 172800) return Math.round(secs / 3600) + ' hours';
    return Math.round(secs / 86400) + ' days';
  }
  function agoWords(secs) {
    return secs == null ? '' : durWords(secs) + ' ago';
  }

  const PRIVILEGES = [
    // The switch's User Level choices, in its order.
    { label: 'Read-Only CLI Access (1)', value: '1' },
    { label: 'Read/Limited Write CLI Access (7)', value: '7' },
    { label: 'Read/Write Management Access (15)', value: '15' }
  ];

  // The switch's password rules as one sentence, for the Local users note.
  function passwordRulesWords(r) {
    if (!r || !r.minLength) return 'Passwords follow the switch’s own rules.';
    let t = 'Passwords need at least ' + r.minLength + ' characters';
    if (r.complexity && r.minClasses > 1) t += ' from ' + r.minClasses + ' of: lowercase, capitals, digits and symbols';
    t += '.';
    if (r.complexity && r.maxRepeat) t += ' No character more than ' + r.maxRepeat + ' times in a row.';
    if (r.complexity && r.notSequence) t += ' No runs such as 1234 or qwer.';
    if (r.complexity && r.notMaker) t += ' Not containing cisco, even as C!sc0.';
    if (r.complexity && r.excluded && r.excluded.length) t += ' Not containing ' + r.excluded.join(', ') + '.';
    if (r.complexity && r.notOld) t += ' Not the same as the current one.';
    return t;
  }

  // When a user's password was set, and when it expires with password expiry on.
  function passwordSetCell(u) {
    if (!u.passwordSet) return { v: '—' };
    if (!u.passwordExpires) return { v: u.passwordSet, mono: true };
    const past = Date.parse(u.passwordExpires + 'T00:00:00Z') <= Date.now();
    return past ? { v: u.passwordSet + ', expired ' + u.passwordExpires, pill: 'warn' } : { v: u.passwordSet + ', expires ' + u.passwordExpires, mono: true };
  }

  // ---- Cisco Plug and Play settings (reads/pnp.go) ----
  // The timers of the switch's PNP Settings page: key, name, unit.
  const PNP_TIMERS = [
    ['reconnect', 'Reconnection interval', 'seconds'],
    ['discoveryTimeout', 'Discovery timeout', 'seconds'],
    ['factor', 'Timeout exponential factor', ''],
    ['discoveryMax', 'Max discovery timeout', 'seconds'],
    ['watchdog', 'Watchdog timeout', 'seconds']
  ];
  const PNP_DESC = {
    transport: 'How the switch reaches its Plug and Play server: HTTP or HTTPS, the port, and the server’s address or name.',
    user: 'The user name (and password) the switch gives its Plug and Play server.',
    reconnect: 'How long it waits between sessions with its server.',
    discoveryTimeout: 'How long it waits before looking for its server again after it could not find it.',
    factor: 'Each failed look multiplies the wait by this, up to the maximum.',
    discoveryMax: 'The longest the wait between looks for its server can grow.',
    watchdog: 'How long it waits for an answer from the Plug and Play server or a file server.'
  };

  // Plug and Play's state in a sentence: what it is doing now.
  function pnpStateWords(pnp) {
    if (pnp.on === false && pnp.pending) return 'Turning off: the switch stops once it has finished its current look for its server' + (pnp.state ? ' (now ' + pnp.state + ')' : '') + '.';
    if (pnp.on === false) return 'Off: the switch does not ask a Plug and Play server for anything.';
    if (pnp.pending) return 'Turning on: the switch starts asking its Plug and Play server' + (pnp.server ? ' (\u201c' + pnp.server + '\u201d)' : '') + ' for its configuration and firmware.';
    let t = 'Asks its Plug and Play server' + (pnp.server ? ' (“' + pnp.server + '”)' : '') + ' for its configuration and firmware.';
    if (pnp.state) t += ' Now ' + pnp.state + (pnp.notReady ? ' (' + pnp.notReady + ')' : '') + (pnp.nextTrySec != null ? ', next try in ' + durWords(pnp.nextTrySec) : '') + '.';
    return t;
  }

  /**
   * The switch's PNP Session page: what Plug and Play is doing, how it
   * reaches its server, and Resume, which ends a wait at once. The switch
   * takes Resume only while Plug and Play waits, so it is greyed otherwise.
   */
  function paintPnpSession(s, body, p, pnp, sub) {
    sub('PNP Session', 'What Cisco Plug and Play is doing now. While it waits, Resume makes it try at once.');
    const tr = pnp.transport || {}, u = pnp.user || {};
    const waiting = pnp.on !== false && /^waiting/.test(pnp.state || '');
    const btn = actBtn('Resume', (e) => panelWrite('system', e.currentTarget, s, '/api/system/pnp/resume', {}, 'Resume Plug and Play'), 'primary',
      waiting ? 'Stop waiting and try now' : 'Only while Plug and Play is waiting');
    btn.disabled = !waiting;
    const from = 'From DHCP option 43';
    mountSettings(body, s, p, 'system:pnpsession', [
      settingRow('resume', 'Resume', waiting ? 'Ends the wait: the switch tries its Plug and Play server now.' : 'Can be used only while Plug and Play is waiting to try again.', { cellNode: btn, sig: 'resume:' + waiting }),
      settingRow('admin', 'Administrative status', 'Whether Plug and Play is turned on, on PNP Settings.', { v: pnp.on == null ? 'Not reported' : (pnp.on ? 'Enabled' : 'Disabled') }),
      settingRow('oper', 'Operational status', 'Whether it is running.', { v: !pnp.state ? 'Not reported' : (pnp.state === 'off' ? 'Disabled' : (pnp.state === 'not ready' ? 'Not ready' + (pnp.notReady ? ': ' + pnp.notReady : '') : 'Enabled')) }),
      settingRow('agent', 'PNP agent state', 'The step it is at.', { v: (sentenceCase(pnp.state) || 'Not reported') + (pnp.nextTrySec != null ? ', next try in ' + durWords(pnp.nextTrySec) : '') }),
      settingRow('proto', 'Transport protocol', 'How it reaches its server.', { v: tr.manual ? String(tr.protocol || '').toUpperCase() : from }),
      settingRow('tcp', 'TCP port', 'The server’s port.', { v: tr.manual ? String(tr.port) : from, mono: !!tr.manual }),
      settingRow('srv', 'Server IP address', 'The server’s address or name.', { v: (tr.manual ? tr.server : pnp.server) || 'None yet', mono: !!(tr.manual ? tr.server : pnp.server) }),
      settingRow('usr', 'Username', 'The user name it gives its server.', { v: u.manual ? u.name : from })
    ]);
  }

  // "HTTPS to pnp.example.com, port 8443", or where it comes from by default.
  function pnpTransportWords(tr) {
    if (!tr.manual) return 'From DHCP option 43';
    return String(tr.protocol || '').toUpperCase() + ' to ' + tr.server + (tr.kind === 'linklocal' && tr.vlan ? ' on VLAN ' + tr.vlan : '') + ', port ' + tr.port;
  }

  function pnpTimerWords(v, unit) {
    return unit ? nOf(v, unit.slice(0, -1)) : String(v);
  }

  // The transport: default (DHCP option 43) or set here, protocol, port, server.
  function pnpTransportTab(s) {
    return { label: 'Transport', fill: (pane) => {
      const tr = (((s._system.data || {}).autoProvision || {}).pnp || {}).transport || {};
      const sec = formSection('Transport');
      const mode = wordsInput([{ label: 'Default Settings (From DHCP option 43)', value: 'default' }, { label: 'Manual Settings', value: 'manual' }], tr.manual ? 'manual' : 'default');
      mode.setAttribute('aria-label', 'Transport settings');
      const proto = wordsInput([{ label: 'HTTP', value: 'http' }, { label: 'HTTPS', value: 'https' }], tr.protocol || 'http');
      proto.setAttribute('aria-label', 'Protocol');
      const port = numberBox(tr.port || 80, 1, 65535, 'TCP port');
      const server = textInput(tr.server || '', 'pnp.example.com or 192.0.2.10'); server.size = 28; server.autocomplete = 'off';
      server.setAttribute('aria-label', 'Server address or name');
      const vlan = numberBox(tr.vlan || '', 1, 4094, 'VLAN for a link-local address');
      proto.addEventListener('change', () => { if (port.value === '80' || port.value === '443' || !port.value) port.value = proto.value === 'https' ? '443' : '80'; });
      const manualOnly = [field('Protocol', proto), field('TCP port', port), field('Server address or name', server), field('VLAN (only for a link-local IPv6 address)', vlan)];
      const show = () => { for (const f of manualOnly) f.hidden = mode.value !== 'manual'; };
      mode.addEventListener('change', show);
      sec.body.appendChild(field('Settings', mode));
      for (const f of manualOnly) sec.body.appendChild(f);
      show();
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => {
        const manual = mode.value === 'manual';
        if (manual && !server.value.trim()) { toast('Enter the server’s address or name.', 'error'); return; }
        panelWrite('system', e.currentTarget, s, '/api/system/pnp', manual
          ? { setting: 'transport', manual: true, protocol: proto.value, port: Number(port.value), server: server.value.trim(), vlan: vlan.value ? Number(vlan.value) : null }
          : { setting: 'transport', manual: false }, 'Set the Plug and Play transport', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'By default the switch uses what DHCP option 43 gives it, or else the server named “pnpserver” over HTTP on port 80.'));
    } };
  }

  // The user name and password the switch gives its server.
  function pnpUserTab(s) {
    return { label: 'User', fill: (pane) => {
      const u = (((s._system.data || {}).autoProvision || {}).pnp || {}).user || {};
      const warn = cleartextWarning(s);
      if (warn) pane.appendChild(warn);
      const sec = formSection('User');
      const mode = wordsInput([{ label: 'Default Settings (From DHCP option 43)', value: 'default' }, { label: 'Manual Settings', value: 'manual' }], u.manual ? 'manual' : 'default');
      mode.setAttribute('aria-label', 'User settings');
      const name = textInput(u.name || '', 'user name'); name.size = 20; name.autocomplete = 'off';
      name.setAttribute('aria-label', 'User name');
      const pw = passwordBox(u.password ? 'unchanged' : 'none');
      pw.input.setAttribute('aria-label', 'Password');
      const manualOnly = [field('User name', name), field('Password', pw.row)];
      const show = () => { for (const f of manualOnly) f.hidden = mode.value !== 'manual'; };
      mode.addEventListener('change', show);
      sec.body.appendChild(field('Settings', mode));
      for (const f of manualOnly) sec.body.appendChild(f);
      show();
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => {
        const manual = mode.value === 'manual';
        if (manual && !name.value.trim()) { toast('Enter a user name.', 'error'); return; }
        const body = manual ? { setting: 'user', manual: true, name: name.value.trim() } : { setting: 'user', manual: false };
        if (manual && pw.input.value) body.password = pw.input.value;
        panelWrite('system', e.currentTarget, s, '/api/system/pnp', body, 'Set the Plug and Play user', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Up to 64 characters each. The password is never read back; leave it empty to keep the one the switch has.'));
    } };
  }

  // A password box with a Show button; returns { row, input, show(on) }.
  function passwordBox(placeholder) {
    const input = el('input'); input.type = 'password'; input.autocomplete = 'new-password';
    if (placeholder) input.placeholder = placeholder;
    const row = el('div', 'key-row');
    const show = el('button', 'btn btn-small', 'Show'); show.type = 'button';
    const set = (on) => { input.type = on ? 'text' : 'password'; show.textContent = on ? 'Hide' : 'Show'; };
    show.addEventListener('click', () => set(input.type !== 'text'));
    row.appendChild(input); row.appendChild(show);
    return { row, input, show: set };
  }

  // Both boxes filled and the same, else a toast saying which.
  function passwordsMatch(a, b) {
    if (!a.value) { toast('Enter a password.', 'error'); return false; }
    if (a.value !== b.value) { toast('The two passwords are not the same.', 'error'); return false; }
    return true;
  }

  // A time in milliseconds: "12 ms", "-0.4 ms", "1.25 s".
  function msWords(ms) {
    if (ms == null) return '—';
    const a = Math.abs(ms);
    if (a >= 1000) return (ms / 1000).toFixed(2).replace(/\.?0+$/, '') + ' s';
    return (a >= 10 ? Math.round(ms) : Number(ms.toFixed(1))) + ' ms';
  }

  // When a server last answered, as time ago by the switch's own clock (UTC
  // on both sides), else "Never".
  function lastAnswerWords(utc, t) {
    if (!utc) return 'Never';
    const at = Date.parse(utc.replace(' ', 'T') + 'Z');
    const nowLocal = t.now ? Date.parse(t.now.replace(' ', 'T') + 'Z') : NaN;
    const nowUtc = nowLocal - (Number(t.totalOffsetSec) || 0) * 1000;
    if (isNaN(at) || isNaN(nowUtc)) return utc + ' UTC';
    const secs = Math.round((nowUtc - at) / 1000);
    return secs < 0 ? utc + ' UTC' : agoWords(secs);
  }

  // Add a time server: an IPv4 address or a host name, and the key it signs with.
  function addServerRow(s, p, body, keyOptions) {
    const addr = textInput('', 'time.example.com'); addr.size = 24; addr.autocomplete = 'off';
    addr.setAttribute('aria-label', 'SNTP server IP address or name');
    const key = selectInput(keyOptions, '0');
    key.setAttribute('aria-label', 'Authentication key ID');
    p._sysServerKey = key; p._sysServerKeySeen = keyOptions.map((o) => o.value).join(',');
    addDialog(s, body, 'Add SNTP server', [['SNTP server IP address or name', addr], ['Authentication key ID', key]], (btn) => {
      if (!addr.value.trim()) { toast('Enter a time server address or host name.', 'error'); return; }
      panelWrite('system', btn, s, '/api/system/sntp/server/add', { address: addr.value.trim(), keyId: Number(key.value) }, 'Add time server');
    });
  }

  // Edit a time server: whether it is polled and the key it signs with.
  function openSntpServer(s, x, keyOptions) {
    const poll = enableBox(!!x.polled, 'Poll interval');
    const has = keyOptions.some((o) => o.value === String(x.keyId || 0));
    const key = selectInput(has ? keyOptions : keyOptions.concat([{ label: 'Key ' + x.keyId, value: String(x.keyId) }]), String(x.keyId || 0));
    key.setAttribute('aria-label', 'Authentication key ID');
    fieldsDialog(s, 'Edit SNTP server', [['SNTP server IP address or name', el('span', 'mono', x.address)], ['Poll interval', poll.node], ['Authentication key ID', key]], (btn) => {
      const b = { address: x.address };
      if (poll.on() !== !!x.polled) b.polled = poll.on();
      const steps = b.polled == null ? [] : [['/api/system/sntp/server/set', b]];
      if (Number(key.value) !== Number(x.keyId || 0)) steps.push(['/api/system/sntp/server/set', { address: x.address, keyId: Number(key.value) }]);
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('system', btn, s, steps, 'Edit SNTP server');
    });
  }

  // Add an SNTP authentication key: its number, the key, the algorithm, trusted.
  const KEY_ALGORITHMS = [{ label: 'MD5', value: 'md5' }, { label: 'SHA-1', value: 'sha1' },
    { label: 'SHA-256', value: 'sha2-256' }, { label: 'HMAC-SHA-256', value: 'hmac-sha2-256' }];
  function addKeyRow(s, body) {
    const id = numberBox('', 1, 4294967295, 'Authentication key ID'); id.placeholder = '1';
    const key = passwordBox('');
    key.input.maxLength = 32; key.input.setAttribute('aria-label', 'Authentication key');
    key.row.querySelector('button').setAttribute('aria-label', 'Show the authentication key');
    const alg = selectInput(KEY_ALGORITHMS, 'md5'); alg.setAttribute('aria-label', 'Authentication method');
    const trusted = enableBox(true, 'Trusted key');
    addDialog(s, body, 'Add SNTP key', [['Authentication key ID', id, rangeHint(1, 4294967295)], ['Authentication key', key.row, '(1 to 32 characters)'],
      ['Authentication method', alg], ['Trusted key', trusted.node]], (btn) => {
      if (!id.value) { toast('Enter a key number.', 'error'); return; }
      if (!key.input.value) { toast('Enter the key.', 'error'); return; }
      panelWrite('system', btn, s, '/api/system/sntp/key/add',
        { id: Number(id.value), key: key.input.value, algorithm: alg.value, trusted: trusted.on() }, 'Add key');
      // A key typed without SNMPv3 privacy takes a second tap (B8).
    }, { warn: cleartextWarning(s, 'the key'), confirm: { when: () => !sessionHasPrivacy(s), confirmText: 'Tap again to send it as plain text' } });
  }

  // An algorithm's name as the add row shows it.
  function keyAlgorithmWords(v) {
    return (KEY_ALGORITHMS.find((a) => a.value === v) || { label: v ? String(v).toUpperCase() : '—' }).label;
  }

  // Add a local user: name, password twice, privilege.
  function addUserRow(s, body) {
    const name = textInput('', ''); name.size = 20; name.maxLength = 20; name.autocomplete = 'off'; name.setAttribute('aria-label', 'User name');
    const pw = passwordFields(s, () => name.value.trim());
    name.addEventListener('input', pw.paint);
    const priv = choicePick(PRIVILEGES, '1', 'User level');
    addDialog(s, body, 'Add user account', [['User name', name, '(1 to 20 characters)'], ...pw.rows, ['User level', priv.node]], (btn) => {
      if (!name.value.trim()) { toast('Enter a user name.', 'error'); return; }
      if (!passwordsMatch(pw.input, pw.again)) return;
      panelWrite('system', btn, s, '/api/system/user/add',
        { name: name.value.trim(), password: pw.input.value, privilege: Number(priv.value()) }, 'Add user', pw.reset);
    }, { warn: cleartextWarning(s), onOpen: () => { name.value = ''; pw.reset(); } });
  }

  // Edit a user: a new password, a level, or both. The only admin keeps its level.
  function openUserEdit(s, u, only) {
    const pw = passwordFields(s, () => u.name, true);
    const priv = choicePick(PRIVILEGES, String(u.privilege), 'User level');
    if (only) for (const b of priv.node.querySelectorAll('input')) b.disabled = true;
    fieldsDialog(s, 'Edit user account', [['User name', el('span', 'mono', u.name)], ...pw.rows,
      ['User level', priv.node, only ? 'The only admin keeps its level.' : null]], (btn) => {
      const steps = [];
      if (pw.input.value || pw.again.value) {
        if (!passwordsMatch(pw.input, pw.again)) return;
        steps.push(['/api/system/user/password', { name: u.name, password: pw.input.value }]);
      }
      if (!only && Number(priv.value()) !== u.privilege) steps.push(['/api/system/user/privilege', { name: u.name, privilege: Number(priv.value()) }]);
      if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
      panelWriteAll('system', btn, s, steps, 'Edit user account');
    }, { warn: cleartextWarning(s) });
  }

  // Summer time: off, the EU or US rule, or a rule of its own, every year.
  const DST_WEEKS = [{ label: 'First', value: '1' }, { label: 'Second', value: '2' }, { label: 'Third', value: '3' },
    { label: 'Fourth', value: '4' }, { label: 'Last', value: '6' }];
  const DST_DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'].map((d, i) => ({ label: d, value: String(i + 1) }));
  const DST_MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
    .map((m, i) => ({ label: m, value: String(i + 1) }));
  function dstPointWords(p) {
    return (DST_WEEKS.find((w) => w.value === String(p.week)) || { label: 'Week ' + p.week }).label + ' ' +
      (DST_DAYS[p.day - 1] || { label: '?' }).label + ' of ' + (DST_MONTHS[p.month - 1] || { label: '?' }).label + ', ' + p.time;
  }
  function summerTimeTab(s) {
    return { label: 'Daylight savings', fill: (pane) => {
      const d = ((s._system.data || {}).time || {}).dst || {};
      const rule = d.rule || null;
      const ruleSec = el('div', 'acl-fsec acl-fsec-body');
      const on = enableBox(d.mode && d.mode !== 'none', 'Daylight savings');
      const off = numberCtl(d.offsetMin || 60, 1, 1440, 'Time set offset', { unit: 'min', dflt: 60 });
      // The switch's Daylight Savings Type choices, in its order.
      const mode = wordsInput([{ label: 'USA: second Sunday of March to first Sunday of November', value: 'usa' },
        { label: 'European: last Sunday of March to last Sunday of October', value: 'eu' }, { label: 'By dates: from one date to another', value: 'dates' },
        { label: 'Recurring: my own rule', value: 'custom' }],
      d.mode === 'date' ? 'dates' : (rule ? rule.preset : 'usa'));
      const typeField = field('Daylight savings type', mode), offField = field('Time set offset', off.node);
      ruleSec.appendChild(on.node); ruleSec.appendChild(offField); ruleSec.appendChild(typeField);
      pane.appendChild(ruleSec);
      // One section each for the start and the end, as a grid of fields.
      const point = (title, at, dflt) => {
        const sec = formSection(title);
        const p = at || dflt;
        const w = selectInput(DST_WEEKS, String(p.week));
        const dd = selectInput(DST_DAYS, String(p.day));
        const mm = selectInput(DST_MONTHS, String(p.month));
        const t = textInput(p.time, '02:00'); t.size = 5;
        sec.body.appendChild(field('Day', dd)); sec.body.appendChild(field('Week', w));
        sec.body.appendChild(field('Month', mm)); sec.body.appendChild(field('Time', t));
        pane.appendChild(sec.sec);
        return { sec: sec.sec, value: () => ({ week: Number(w.value), day: Number(dd.value), month: Number(mm.value), time: t.value.trim() }) };
      };
      // By dates: From and To, each a date and a time.
      const dates = d.dates || {};
      const datePoint = (title, at) => {
        const sec = formSection(title);
        const [dv, tv] = String(at || '').split(' ');
        const day = el('input'); day.type = 'date'; day.value = dv || ''; day.setAttribute('aria-label', title + ' date');
        const t = textInput(tv || '02:00', '02:00'); t.size = 5; t.setAttribute('aria-label', title + ' time');
        sec.body.appendChild(field('Date', day)); sec.body.appendChild(field('Time', t));
        pane.appendChild(sec.sec);
        return { sec: sec.sec, value: () => day.value + ' ' + t.value.trim() };
      };
      const dStart = datePoint('From', dates.start);
      const dEnd = datePoint('To', dates.end);
      const start = point('From', rule && rule.start, { week: 2, day: 1, month: 3, time: '02:00' });
      const end = point('To', rule && rule.end, { week: 1, day: 1, month: 11, time: '02:00' });
      const code = textInput(d.code || '', 'MDT'); code.size = 5; code.maxLength = 4;
      const codeField = field('Time zone acronym while it is on', code);
      ruleSec.appendChild(codeField);
      // Hidden until on (A5): with daylight savings off its settings are not drawn.
      const sync = () => {
        start.sec.hidden = end.sec.hidden = !on.on() || mode.value !== 'custom';
        dStart.sec.hidden = dEnd.sec.hidden = !on.on() || mode.value !== 'dates';
        typeField.hidden = offField.hidden = codeField.hidden = !on.on();
      };
      mode.addEventListener('change', sync); on.onChange(sync);
      const { actions, apply } = applyActions('Set daylight savings');
      apply.addEventListener('click', (e) => {
        if (on.on() && !off.ok()) { toast('Time set offset must be a whole number from 1 to 1440.', 'error'); off.box.focus(); return; }
        const body = !on.on() ? { on: false } : Object.assign({ on: true, offsetMin: off.value(), code: code.value.trim() },
          mode.value === 'custom' ? { start: start.value(), end: end.value() }
            : (mode.value === 'dates' ? { dates: { start: dStart.value(), end: dEnd.value() } } : { preset: mode.value }));
        panelWrite('system', e.currentTarget, s, '/api/system/summer-time', body, 'Set daylight savings', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Times are the switch’s local time. By dates applies once, between the two dates; the other types repeat every year.'));
    } };
  }

  function paintSystemPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see the system settings.')); return; }
    s._system = s._system || {};
    const st = s._system;
    if (!s._ktReconcile) panelEnsure(s, 'system');
    const d = st.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._systemShape !== shape) { s._ktStructural = true; return; }
    p._systemShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read the system settings: ' + d.error))); return; }

    const t = d.time || {};
    const sntp = t.sntp || {};
    const users = (d.users && d.users.list) || [];
    const a = d.access || {};
    const acl = a.mgmtAcl || {};

    // ---- Clock (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    // The switch's System Time page: its four sections, in its order.
    if (!s._ktReconcile) {
      // The Date and Local Time boxes are built once and kept, so typing
      // survives a refresh. Together they are one change on the switch.
      const date = p._sysDate = el('input'); date.type = 'date'; date.min = '2000-01-01'; date.max = '2037-12-31'; date.setAttribute('aria-label', 'Date');
      const time = p._sysTime = el('input'); time.type = 'time'; time.step = 1; time.setAttribute('aria-label', 'Local time');
      p._sysWas = ['', ''];
      const moved = () => date.value !== p._sysWas[0] || clockSeconds(time.value) !== clockSeconds(p._sysWas[1]);
      p._sysDirty = moved;
      p._sysDateCtl = el('span', 'set-ctl'); p._sysDateCtl.appendChild(date);
      p._sysTimeCtl = el('span', 'set-ctl'); p._sysTimeCtl.appendChild(time);
      staged(p._sysDateCtl, {
        dirty: moved,
        reset: () => { [date.value, time.value] = p._sysWas; },
        send: (btn) => {
          if (!date.value || !time.value) { toast('Enter both the date and the local time.', 'error'); return null; }
          return panelWrite('system', btn, s, '/api/system/clock', { local: date.value + ' ' + clockSeconds(time.value) }, 'Set the clock');
        }
      });
      time.addEventListener('input', syncApplyBars); time.addEventListener('change', syncApplyBars);
      p._sysTimeCtl.appendChild(headBtn('Set from this computer', (e) => panelWrite('system', e.currentTarget, s, '/api/system/clock',
        { local: switchLocalNow((s._system.data.time || {}).totalOffsetSec) }, 'Set the clock'), 'Sets the switch clock to this computer’s time, in the switch’s time zone'));
    }
    if (!p._sysDirty()) {
      p._sysWas = String(t.now || ' ').split(' ').slice(0, 2);
      [p._sysDate.value, p._sysTime.value] = p._sysWas;
    }
    mountSettings(body, s, p, 'system:now', [
      settingRow('now', 'Actual time', 'In the switch’s time zone. ' + sentenceCase(CLOCK_WORDS[t.clock] || 'source not reported') + '.', { v: t.now || 'Not reported' })
    ]);
    sub('Clock Source Settings', '');
    mountSettings(body, s, p, 'system:source', [
      settingRow('source', 'Main clock source (SNTP servers)', 'SNTP servers keep the clock right. Off, the switch runs on its own clock.',
        t.method == null ? { v: 'Not reported' } : toggleCell(t.method === 'sntp', (btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'source', on: t.method !== 'sntp' },
          t.method === 'sntp' ? 'Stop using SNTP as the clock source' : 'Use SNTP as the clock source'), { label: 'Main clock source (SNTP servers)' })),
      settingRow('pcClock', 'Alternate clock source (PC via active HTTP/HTTPS sessions)', 'When the clock has no other source, the switch takes the time from the computer that signs in to its own web page.',
        toggleCell(t.pcClock, (btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'pcClock', on: !t.pcClock },
          t.pcClock ? 'Stop setting the clock from a browser' : 'Set the clock from a browser'), { label: 'Alternate clock source (PC via active HTTP/HTTPS sessions)' }))
    ]);
    sub('Manual Settings', '');
    mountSettings(body, s, p, 'system:clock', [
      settingRow('date', 'Date', 'Set the date and time by hand, or take them from this computer.', { cellNode: p._sysDateCtl, sig: 'date' }),
      settingRow('time', 'Local time', '', { cellNode: p._sysTimeCtl, sig: 'time' })
    ]);
    sub('Time Zone Settings', '');
    const offNow = tzOffsetKey(t.zoneOffset);
    mountSettings(body, s, p, 'system:zone', [
      settingRow('dhcpZone', 'Get time zone from DHCP', 'Takes the time zone and summer time from the DHCP server (option 100) instead of the settings below.' +
        (t.dhcpZoneLearned ? ' Learned ' + utcOffsetWords({ zoneOffset: t.dhcpZoneLearned.offset, zoneCode: t.dhcpZoneLearned.code }) + '.' : ''),
        toggleCell(t.dhcpZone, (btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'dhcpZone', on: !t.dhcpZone },
          t.dhcpZone ? 'Stop taking the time zone from DHCP' : 'Take the time zone from DHCP'), { label: 'Get time zone from DHCP' })),
      settingRow('zone', 'Time zone offset', 'The switch’s difference from UTC, without summer time.',
        { cellNode: selectSet(tzOffsetOptions(offNow), offNow, (v, btn) => panelWrite('system', btn, s, '/api/system/timezone',
          { offset: v, code: (s._system.data.time || {}).zoneCode || '' }, 'Set the time zone offset'), 'Time zone offset'), sig: 'off:' + offNow }),
      settingRow('zoneCode', 'Time zone acronym', 'A short name for the zone, up to 4 letters, such as MST.',
        { cellNode: textSet(t.zoneCode || '', (v, btn) => panelWrite('system', btn, s, '/api/system/timezone',
          { offset: tzOffsetKey((s._system.data.time || {}).zoneOffset) || '+00:00', code: v.trim() }, 'Set the time zone acronym'), 'Time zone acronym', { max: 4, size: 6 }), sig: 'zone:' + (t.zoneCode || '') })
    ]);
    sub('Daylight Savings Settings', '');
    mountSettings(body, s, p, 'system:dst', [
      settingRow('dst', 'Daylight savings', sentenceCase(dstWords(t.dst)) + '.' +
        (t.dst && t.dst.rule && t.dst.rule.preset === 'custom' ? ' From ' + dstPointWords(t.dst.rule.start) + ' to ' + dstPointWords(t.dst.rule.end) + '.' : ''),
        { cellNode: formSet(summerTimeTab(s)),
          sig: 'dst:' + JSON.stringify(t.dst || {}) })
    ]);

    // ---- SNTP Unicast (the switch's SNTP Unicast page) ----
    if (!s._ktReconcile) {
      const restore = restoreBtn('Restore default servers', 'Removes every time server added by hand and puts back the switch’s own.',
        (e) => panelWrite('system', e.currentTarget, s, '/api/system/sntp/restore-defaults', {}, 'Restore the default time servers'));
      sub('SNTP Unicast', '');
      p._sntpRestore = restore;
    }
    // Hidden until on (A5): with the SNTP client off, its polling and its
    // servers are not drawn; the servers it keeps are named instead.
    const sntpOff = sntp.unicast === false;
    const keptSntp = !sntpOff ? [] : [(t.servers || []).length && nOf((t.servers || []).length, 'time server'),
      sntp.pollIntervalSec != null && sntp.pollIntervalSec !== 1024 && 'poll every ' + sntp.pollIntervalSec + ' s'];
    if (gateMoved(s, p, 'sntp', [sntpOff, keptSntp])) return;
    mountSettings(body, s, p, 'system:unicast', [
      settingRow('sntp', 'SNTP client unicast', 'Asks the time servers below.' +
        (!sntp.sinceSyncSec ? '' : ' Last synchronized ' + agoWords(sntp.sinceSyncSec) + '.') +
        (sntp.synced ? ' Following ' + sntp.synced.address + (sntp.synced.stratum ? ', stratum ' + sntp.synced.stratum : '') + '.'
          : (sntp.unicast && sntp.synced === null ? ' Not following any server now.' : '')),
        sntp.unicast == null ? { v: 'Not reported' } : toggleCell(!!sntp.unicast, (btn) => panelWrite('system', btn, s, '/api/system/sntp', { on: !sntp.unicast },
          sntp.unicast ? 'Turn SNTP off' : 'Turn SNTP on'), { label: 'SNTP client unicast' }))
    ].concat(sntpOff ? [] : [
      settingRow('poll', 'Polling', 'Asks the servers again every poll interval. Off, it asks once, when the switch starts.',
        toggleCell(sntp.poll, (btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'poll', on: !sntp.poll }, sntp.poll ? 'Turn polling off' : 'Turn polling on'), { label: 'Polling' })),
      settingRow('interval', 'Poll interval', 'Seconds between polls.',
        sntp.pollIntervalSec == null ? { v: 'Not reported' } : { cellNode: numberSet(sntp.pollIntervalSec, 60, 86400,
          (n, btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'interval', value: n }, 'Set the poll interval'), 'Poll interval, seconds', { unit: 's', dflt: 1024 }), sig: 'iv:' + sntp.pollIntervalSec })
    ]));

    const keys = sntp.keys || [];
    const keyOptions = [{ label: 'None', value: '0' }].concat(keys.map((k) => ({ label: 'Key ' + k.id, value: String(k.id) })));
    if (sntpOff) { if (!s._ktReconcile) body.appendChild(offNote('Turn on the SNTP client to see and change its time servers', keptSntp)); } else {
      const servers = t.servers || [];
      sub('Unicast SNTP Server Table', 'An IPv4 address or a host name for each server. The switch asks each one it polls.', s._ktReconcile ? null : p._sntpRestore);
      if (servers.length) {
        mountInto(body, s, p, 'system:sntp', ['SNTP server', 'Poll interval', 'Authentication key ID', 'Stratum level', 'Status', 'Last response', 'Offset · delay', ''], servers.map((x) => ({
          key: 'sntp:' + x.address,
          cells: [{ v: x.address, mono: true },
            { v: onOffWord(x.polled) },
            { v: x.keyId ? String(x.keyId) : 'None', mono: !!x.keyId },
            { v: x.stratum == null ? '—' : String(x.stratum), mono: true },
            { pill: SERVER_PILL[x.status] || 'idle', v: { up: 'Answering', down: 'Not answering', inProcess: 'Asking' }[x.status] || sentenceCase(x.status || 'unknown') },
            { v: lastAnswerWords(x.lastResponse, t) },
            { v: x.offsetMs == null || !x.lastResponse ? '—' : msWords(x.offsetMs) + ' · ' + msWords(x.delayMs), mono: true },
            { cellNode: actGroup([actBtn('Edit', () => openSntpServer(s, x, keyOptions), null, 'Change how this server is asked'), actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s,
              '/api/system/sntp/server/delete', { address: x.address }, 'Remove time server'), 'danger', 'Stop using this time server')]), sig: 'del:' + x.polled + x.keyId + keyOptions.length }]
        })));
      } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No time server is set.'));
      if (!s._ktReconcile) addServerRow(s, p, body, keyOptions);
      else if (p._sysServerKey && p._sysServerKeySeen !== keyOptions.map((o) => o.value).join(',')) {
        // A key added or removed since the full paint: the new server's choices follow.
        const was = p._sysServerKey.value;
        clear(p._sysServerKey);
        for (const o of keyOptions) { const opt = el('option', null, o.label); opt.value = o.value; p._sysServerKey.appendChild(opt); }
        p._sysServerKey.value = keyOptions.some((o) => o.value === was) ? was : '0';
        p._sysServerKeySeen = keyOptions.map((o) => o.value).join(',');
      }
    }

    // ---- SNTP Multicast/Anycast ----
    sub('SNTP Multicast/Anycast', 'Time the switch takes from servers that send to the whole network, without asking.');
    const clientRow = (mode, fam, title, desc) => {
      const cur = sntp[mode];
      if (cur == null) return settingRow(mode + fam, title, desc, { v: 'Not reported' });
      const v4 = cur === 'both' || cur === 'ipv4';
      const v6 = cur === 'both' || cur === 'ipv6';
      const on = fam === '4' ? v4 : v6;
      const want = fam === '4' ? { ipv4: !v4, ipv6: v6 } : { ipv4: v4, ipv6: !v6 };
      return settingRow(mode + fam, title, desc, toggleCell(on, (btn) => panelWrite('system', btn, s, '/api/system/time', Object.assign({ setting: mode }, want),
        (on ? 'Turn off ' : 'Turn on ') + title.toLowerCase()), { label: title }));
    };
    mountSettings(body, s, p, 'system:multicast', [
      clientRow('broadcast', '4', 'SNTP IPv4 multicast client mode', 'Takes the time from SNTP broadcasts on IPv4.'),
      clientRow('broadcast', '6', 'SNTP IPv6 multicast client mode', 'Takes the time from SNTP multicasts on IPv6.'),
      clientRow('anycast', '4', 'SNTP IPv4 anycast client mode', 'Finds a time server by asking the whole IPv4 network, then follows the first that answers.'),
      clientRow('anycast', '6', 'SNTP IPv6 anycast client mode', 'Finds a time server by asking the whole IPv6 network, then follows the first that answers.')
    ]);

    // ---- SNTP Authentication ----
    sub('SNTP Authentication', 'Only trusts time from servers that sign it with one of these keys. Give a server its key on SNTP Unicast.');
    mountSettings(body, s, p, 'system:auth', [
      settingRow('auth', 'SNTP authentication', keys.some((k) => k.trusted) ? 'Time from a server without a trusted key is ignored.' : 'Add a trusted key before turning this on, or no server is trusted.',
        toggleCell(sntp.auth, (btn) => panelWrite('system', btn, s, '/api/system/time', { setting: 'auth', on: !sntp.auth }, sntp.auth ? 'Turn SNTP authentication off' : 'Turn SNTP authentication on'),
          { label: 'SNTP authentication' }))
    ]);
    sub('SNTP Authentication Key Table', '');
    if (keys.length) {
      mountInto(body, s, p, 'system:keys', ['Authentication key ID', 'Trusted key', 'Authentication method', ''], keys.map((k) => ({
        key: 'key:' + k.id,
        cells: [{ v: String(k.id), mono: true },
          onOffCell(k.trusted),
          { v: keyAlgorithmWords(k.algorithm) },
          { cellNode: actGroup([actBtn('Edit', () => {
            const trusted = enableBox(!!k.trusted, 'Trusted key');
            fieldsDialog(s, 'Edit SNTP key', [['Authentication key ID', el('span', 'mono', String(k.id))], ['Trusted key', trusted.node]], (btn) => {
              if (trusted.on() === !!k.trusted) { toast('Nothing changed.', 'ok'); return; }
              panelWrite('system', btn, s, '/api/system/sntp/key/trust', { id: k.id, trusted: trusted.on() }, (trusted.on() ? 'Trust key ' : 'Stop trusting key ') + k.id);
            });
          }, null, 'Change whether this key is trusted'), actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s,
            '/api/system/sntp/key/delete', { id: k.id }, 'Remove key'), 'danger', 'Delete this key')]), sig: 'del:' + k.trusted }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No authentication key is set.'));
    if (!s._ktReconcile) addKeyRow(s, body);

    // ---- User Accounts: the switch's page, Password Recovery Service first ----
    sub('User Accounts', '');
    // Password recovery: on the switch's User Accounts page (rlAAAPasswordRecoveryDisable).
    const rec = d.users ? d.users.passwordRecovery : null;
    if (rec != null) {
      mountSettings(body, s, p, 'system:pwrecovery', [settingRow('recovery', 'Password recovery service',
        rec ? 'Someone at the console port can reset the passwords while the switch starts, and keep its configuration.'
          : 'A password reset at the console port while the switch starts erases the whole configuration.',
        toggleCell(rec, (btn) => panelWrite('system', btn, s, '/api/system/password-recovery', { on: !rec },
          rec ? 'Turn password recovery off' : 'Turn password recovery on'), { label: 'Password recovery service' }))]);
    }

    sub('User Account Table', passwordRulesWords(d.users && d.users.rules));
    if (users.length) {
      const admins = users.filter((u) => u.privilege === 15).length;
      mountInto(body, s, p, 'system:users', ['User name', 'User level', 'Password set', 'Failed sign-ins', 'Status', ''], users.map((u) => {
        const last = u.privilege === 15 && admins === 1;
        return {
          key: 'user:' + u.name,
          cells: [{ v: u.name, mono: true },
            { v: u.privilege == null ? '—' : (PRIVILEGES.find((x) => x.value === String(u.privilege)) || { label: String(u.privilege) }).label + (last ? ' (the only admin)' : '') },
            passwordSetCell(u),
            { v: u.failedLogins == null ? '—' : String(u.failedLogins), mono: true },
            { pill: u.locked ? 'crit' : 'good', v: u.locked ? 'Locked' : 'Can sign in' },
            { cellNode: actGroup([actBtn('Edit', () => openUserEdit(s, u, last), null, 'Change this account’s password or level'),
              last ? null : actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s,
              '/api/system/user/delete', { name: u.name }, 'Delete user'), 'danger', 'Delete this account')]), sig: last ? 'last' : 'del' }]
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list any local users.'));
    if (!s._ktReconcile) addUserRow(s, body);
    // ---- Management access (setting rows with switches) ----
    sub('TCP/UDP Services', 'This app uses SNMP, so turning these off does not disconnect it.');
    const svcOn = { ssh: a.ssh, telnet: a.telnet, https: a.https, http: a.http };
    const onCount = Object.values(svcOn).filter(Boolean).length;
    const svcCell = (svc, label) => {
      const on = svcOn[svc];
      if (on == null) return { v: 'Not reported' };
      if (on && onCount === 1) return { v: 'On, the only way in', sig: 'only' };
      return toggleCell(!!on, (btn) => panelWrite('system', btn, s, '/api/system/service', { service: svc, on: !on }, (on ? 'Turn off ' : 'Turn on ') + label),
        { label, danger: true });
    };
    const portNote = (on, n) => (on && n ? ' On port ' + n + '.' : '');
    // The switch's order: HTTP, HTTPS, SNMP, Telnet, SSH.
    mountSettings(body, s, p, 'system:access', [
      settingRow('http', 'HTTP service', 'The web page, unencrypted: passwords cross the network as plain text.' + portNote(a.http, a.httpPort), svcCell('http', 'HTTP service')),
      settingRow('https', 'HTTPS service', 'The switch’s web page, encrypted.' + portNote(a.https, a.httpsPort), svcCell('https', 'HTTPS service')),
      settingRow('snmp', 'SNMP service', 'This app reads and changes the switch over SNMP, so it is not turned off here.', { v: 'Enabled' }),
      settingRow('telnet', 'Telnet service', 'The command line, unencrypted: passwords cross the network as plain text.', svcCell('telnet', 'Telnet service')),
      settingRow('ssh', 'SSH service', 'The command line, encrypted.' + portNote(a.ssh, a.sshPort), svcCell('ssh', 'SSH service'))
    ]);
    sub('Access Profiles', '');
    mountSettings(body, s, p, 'system:profile', [
      settingRow('acl', 'Active access profile', 'Limits which addresses may manage the switch. The rules are on Profile Rules; ' +
        'a profile that would shut this app out cannot be put in use.', mgmtListCell(s, acl))
    ]);
    // Access Profile Table: each profile and how many rules it holds.
    const profiles = Array.from(new Set((acl.rules || []).map((r) => r.list)));
    sub('Access Profile Table', '');
    if (!s._ktReconcile) addMgmtRuleRow(s, body, [], 'Add access profile');
    if (profiles.length) {
      mountInto(body, s, p, 'system:profiles', ['Access profile name', 'Rules', ''], profiles.map((n) => {
        const inUse = !!acl.enabled && acl.active === n;
        // console-only is the switch's own list (deny everything except the console).
        const why = n === 'console-only' ? 'The switch’s own profile' : (inUse ? 'In use: choose another active access profile first' : '');
        const del = actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s, '/api/system/mgmt-acl/list/delete',
          { list: n }, 'Delete access profile'), 'danger', why || 'Delete every rule of this profile');
        if (why) del.disabled = true;
        return { key: 'prof:' + n, cells: [{ v: n + (inUse ? ' (in use)' : ''), mono: true },
          { v: String(acl.rules.filter((r) => r.list === n).length), mono: true }, { cellNode: actGroup([del]), sig: 'del:' + why }] };
      }));
    }

    // ---- Auto-provisioning ----
    const ap = d.autoProvision;
    if (s._ktReconcile && p._apShape !== !!ap) { s._ktStructural = true; return; }
    p._apShape = !!ap;
    const apCell = (what, x, label) => (x.on == null ? { v: 'Not reported' }
      : toggleCell(!!x.on, (btn) => panelWrite('system', btn, s, '/api/system/auto-provision', { what, on: !x.on }, (x.on ? 'Turn off ' : 'Turn on ') + label), { label }));
    if (ap) {
      sub('DHCP Auto Update', 'Ways the switch takes a configuration or firmware from the network by itself, as it does out of the box. ' +
        'Handy for a new switch; once it is set up, anyone who can answer it on the network could push it a configuration.');
      const last = (x) => (x.last ? ' Last try: ' + x.last + '.' : '');
      // The text box of one DHCP Auto Update value.
      const apText = (key, label, max) => ({ cellNode: textSet(ap[key] || '', (v, btn) => panelWrite('system', btn, s, '/api/system/auto-update',
        { [key]: v.trim() }, 'Set the ' + label.toLowerCase()), label, { max }), sig: key + ':' + (ap[key] || '') });
      mountSettings(body, s, p, 'system:autoprov', [
        settingRow('config', 'Auto configuration via DHCP', 'Loads a configuration file a DHCP server names (option 67), then saves it.' + last(ap.config), apCell('config', ap.config, 'Auto configuration via DHCP')),
        settingRow('firmware', 'Image auto update via DHCP', 'Loads a firmware image a DHCP server names.' + last(ap.firmware), apCell('firmware', ap.firmware, 'Image auto update via DHCP')),
        ...(ap.protocol == null ? [] : [
          settingRow('protocol', 'Download protocol', 'How the switch fetches the file. Auto picks SCP for a file name ending in the SCP extension below, TFTP for any other.',
            { cellNode: selectSet([{ label: 'Auto by file extension', value: 'auto' }, { label: 'TFTP only', value: 'tftp' }, { label: 'SCP only', value: 'scp' }], ap.protocol,
              (v, btn) => panelWrite('system', btn, s, '/api/system/auto-update', { protocol: v }, 'Set the download protocol'), 'Download protocol'), sig: 'proto:' + ap.protocol }),
          settingRow('scpExt', 'SCP file extension', 'With Auto, a file name ending in this is fetched over SCP. Letters and digits, without the dot.',
            apText('scpExtension', 'SCP file extension', 128)),
          // Backup Server Definition and the backup file names: used when
          // the DHCP server names no server or file.
          settingRow('backupServer', 'Backup server', 'The server to fetch from when the DHCP server names none: an IP address or a host name. Empty for none.',
            apText('backupServer', 'Backup server', 158)),
          settingRow('backupConfig', 'Backup configuration file name', 'The configuration file to fetch when the DHCP server names none.',
            apText('backupConfigFile', 'Backup configuration file name', 160)),
          settingRow('backupImage', 'Backup indirect image file name', 'A file on the server that names the firmware image to fetch, when the DHCP server names none.',
            apText('backupImageFile', 'Backup indirect image file name', 160)),
          settingRow('lastServer', 'Last auto configuration server', 'The server the switch fetched from last.', { v: ap.lastServer || 'None yet' }),
          settingRow('lastConfig', 'Last auto configuration file name', 'The configuration file the switch fetched last.', { v: ap.lastConfigFile || 'None yet' })
        ])
      ]);
    }

    // ---- Cisco Plug and Play (the switch's PNP Settings page) ----
    const pnp = ap && ap.pnp;
    // Hidden until on (A5): with Plug and Play off, its transport, user and
    // timers are not drawn; any set here rather than by DHCP is named.
    const pnpOff = !!pnp && pnp.on === false;
    const pnpKept = !pnpOff ? [] : [pnp.transport && pnp.transport.manual && 'transport ' + pnpTransportWords(pnp.transport),
      pnp.user && pnp.user.manual && 'user ' + pnp.user.name,
      ...PNP_TIMERS.filter(([key]) => ((pnp.timers || {})[key] || {}).manual).map(([key, title, unit]) => title.toLowerCase() + ' ' + pnpTimerWords(pnp.timers[key].value, unit))];
    const pnpShape = !pnp ? '' : (pnpOff ? 'off:' + JSON.stringify(pnpKept) : (pnp.transport ? 'full' : 'onoff'));
    if (s._ktReconcile && p._pnpShape !== pnpShape) { s._ktStructural = true; return; }
    p._pnpShape = pnpShape;
    if (pnp) {
      sub('PNP Settings', 'Cisco Plug and Play: the switch asks a Plug and Play server for its configuration and firmware. ' +
        'On out of the box. Each setting below comes from DHCP option 43 unless it is set here.');
      const rows = [settingRow('pnp', 'PNP state', pnpStateWords(pnp), apCell('pnp', pnp, 'PNP state'))];
      if (pnp.transport && !pnpOff) {
        const change = (key, title, tab, sig) => settingRow(key, title, PNP_DESC[key], {
          cellNode: formSet(tab, { note: true }), sig });
        const tr = pnp.transport;
        rows.push(change('transport', 'PNP transport', pnpTransportTab(s), 'tr:' + JSON.stringify(tr)));
        const u = pnp.user || {};
        rows.push(change('user', 'PNP user', pnpUserTab(s), 'user:' + JSON.stringify(u)));
        // The timers as the switch's PNP Settings page has them: a box with
        // its range and default, and for the reconnection interval the
        // switch's Use Default / User Defined pair (Use Default sends null).
        for (const [key, title, unit] of PNP_TIMERS) {
          const t = (pnp.timers || {})[key];
          if (!t) continue;
          const send = (n, btn) => panelWrite('system', btn, s, '/api/system/pnp', { setting: key, value: n },
            n == null ? 'Set ' + title.toLowerCase() + ' to its default' : 'Set ' + title.toLowerCase());
          const pair = key === 'reconnect';
          rows.push(settingRow(key, title, PNP_DESC[key], { cellNode: numberSet(pair && !t.manual ? null : t.value, t.min, t.max, send,
            title + (unit ? ', in ' + unit : ''), { unit: unit === 'seconds' ? 's' : unit, dflt: t.default, preset: pair ? { label: 'Use Default', value: null } : null }),
          sig: key + ':' + t.value + ':' + t.manual }));
        }
      }
      mountSettings(body, s, p, 'system:pnp', rows);
      if (pnpOff && !s._ktReconcile) body.appendChild(offNote('Turn on Plug and Play to set its transport, user and timers', pnpKept));
      paintPnpSession(s, body, p, pnp, sub);
    }

    // ---- Management access list rules ----
    sub('Profile Rule Table', 'Checked in order, top first; the first rule that matches decides, and anything no rule permits is refused. ' +
      'The app will not make a change that would stop it reaching the switch.');
    const rules = acl.rules || [];
    const lists = Array.from(new Set(rules.map((r) => r.list)));
    if (rules.length) {
      mountInto(body, s, p, 'system:mgmtacl', ['Access profile name', 'Priority', 'Management method', 'Action', 'Interface', 'Source IP address', 'Prefix length', ''], rules.map((r) => {
        const inUse = !!acl.enabled && acl.active === r.list;
        return {
          key: 'mng:' + r.list + ':' + r.priority, list: r.list,
          cells: [{ v: r.list + (inUse ? ' (in use)' : ''), mono: true }, { v: String(r.priority), mono: true },
            { v: r.service === 'any' ? 'Any' : r.service.toUpperCase() },
            { pill: r.action === 'deny' ? 'crit' : 'good', v: sentenceCase(r.action) },
            { v: ruleIface(r) ? ruleIfaceName(s, ruleIface(r)) : 'Any', mono: !!ruleIface(r) },
            { v: r.address || 'Any address', mono: !!r.address }, { v: r.address && r.prefix != null ? String(r.prefix) : '', mono: true },
            r.list === 'console-only' ? { v: 'The switch’s own list' }
              : { cellNode: actGroup([actBtn('Edit', () => editMgmtRule(s, r), '', 'Change this rule'), actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s,
                '/api/system/mgmt-acl/rule/delete', { list: r.list, priority: r.priority }, 'Remove profile rule'), 'danger', 'Remove this rule')]), sig: 'del:' + JSON.stringify(r) }]
        };
      }), { filter: [{ label: 'Access Profile Name', kind: 'select', of: (r) => r.list }] });
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No access profile is set up.'));
    if (!s._ktReconcile) addMgmtRuleRow(s, body, lists);
  }

  // The list in use, with a picker to change it. "In use" is the switch's
  // enable flag and an active name together: clearing the name takes a list
  // out of use even while the flag reads on.
  function mgmtListCell(s, acl) {
    if (acl.enabled == null) return { v: 'Not reported' };
    const current = acl.enabled && acl.active ? acl.active : '';
    const names = Array.from(new Set((acl.rules || []).map((r) => r.list))).filter((n) => n !== 'console-only');
    if (current && !names.includes(current)) names.unshift(current);
    if (!names.length) return { v: 'Off', pill: 'idle' };
    const opts = [{ label: 'None', value: '' }].concat(names.map((n) => ({ label: n, value: n })));
    return { cellNode: selectSet(opts, current, (v, btn) => panelWrite('system', btn, s, '/api/system/mgmt-acl/active', { list: v },
      v ? 'Put ' + v + ' in use' : 'Turn the access profile off'), 'Active access profile'), sig: 'acl:' + current + ':' + names.join(',') };
  }

  /**
   * Applies to interface, as the switch's rule pages ask for it: All, or a
   * port, any port channel (used or not) or a VLAN. now: the ifIndex the
   * rule has, 0 for All. Returns { node, value() } - the ifIndex, 0 for All,
   * or null with nothing to pick.
   */
  function ruleIfacePick(s, now) {
    now = Number(now) || 0;
    const kindOf = (i) => (!i ? 'all' : i >= 100000 ? 'vlan' : isLagIfx(i) ? 'lag' : 'port');
    const opts = {
      port: portLagOptions(s).filter((o) => !isLagIfx(o.value)),
      lag: lagIfxs(s).map((i) => ({ label: portNameOf(s, i), value: String(i) })),
      vlan: ((s.health && s.health.vlans) || []).map((v) => Number(v.index)).filter((v) => v > 0).sort((x, y) => x - y)
        .map((v) => ({ label: 'VLAN ' + vlanLabel(s, v), value: String(99999 + v) }))
    };
    if (now && !opts[kindOf(now)].some((o) => Number(o.value) === now)) opts[kindOf(now)].push({ label: ruleIfaceName(s, now), value: String(now) });
    const kind = choicePick([{ label: 'All', value: 'all' }, { label: 'Port', value: 'port' }, { label: 'LAG', value: 'lag' }, { label: 'VLAN', value: 'vlan' }], kindOf(now), 'Applies to interface');
    const sels = {};
    for (const [k, word] of [['port', 'Port'], ['lag', 'LAG'], ['vlan', 'VLAN']]) {
      sels[k] = selectInput(opts[k], String(now)); sels[k].setAttribute('aria-label', word);
      kind.node.appendChild(sels[k]);
    }
    const sync = () => { for (const k of Object.keys(sels)) sels[k].hidden = kind.value() !== k; };
    kind.onChange(sync); sync();
    return { node: kind.node, value: () => (kind.value() === 'all' ? 0 : Number(sels[kind.value()].value) || null) };
  }

  /** A rule's interface by name: a port, a port channel or a VLAN. */
  const ruleIfaceName = (s, ifx) => (Number(ifx) >= 100000 ? 'VLAN ' + (Number(ifx) - 99999) : portNameOf(s, ifx));
  const ruleIface = (r) => Number(r.portIfIndex) || Number(r.ifIndex) || 0;

  /**
   * The fields of a profile rule, for Add and Edit: { fields, read() }.
   * r: the rule to change, none for a new one. read() gives { list, rule }
   * or { error }.
   */
  function mgmtRuleFields(s, r, lists) {
    const list = textInput(r ? r.list : lists.filter((n) => n !== 'console-only')[0] || '', ''); list.size = 20; list.maxLength = 32; list.autocomplete = 'off'; list.setAttribute('aria-label', 'Access profile name');
    if (r) list.disabled = true;
    const rulesOf = (n) => (((((s._system || {}).data || {}).access || {}).mgmtAcl || {}).rules || []).filter((x) => x.list === n);
    const prio = numberBox(r ? r.priority : '', 1, 65535, 'Rule priority');
    const free = () => { prio.placeholder = String(Math.max(0, ...rulesOf(list.value.trim()).map((x) => Number(x.priority))) + 1); };
    if (!r) { list.addEventListener('input', free); free(); }
    const action = choicePick([{ label: 'Permit', value: 'permit' }, { label: 'Deny', value: 'deny' }], r ? r.action : 'permit', 'Action');
    const service = choicePick([['any', 'All'], ['telnet', 'Telnet'], ['ssh', 'Secure Telnet (SSH)'], ['http', 'HTTP'], ['https', 'Secure HTTP (HTTPS)'], ['snmp', 'SNMP']].map(([value, label]) => ({ label, value })), r ? r.service : 'any', 'Management method');
    const addr = textInput(r && r.address ? r.address + (r.prefix != null ? '/' + r.prefix : '') : '', '192.0.2.0/24'); addr.size = 22; addr.autocomplete = 'off'; addr.setAttribute('aria-label', 'Source IP address, user defined');
    const from = choicePick([{ label: 'All', value: 'all' }, { label: 'User Defined', value: 'user' }], r && r.address ? 'user' : 'all', 'Applies to source IP address');
    from.node.appendChild(addr);
    const sync = () => { addr.hidden = from.value() !== 'user'; };
    from.onChange(sync); sync();
    const iface = ruleIfacePick(s, r ? ruleIface(r) : 0);
    return {
      fields: [['Access profile name', list],
        ['Rule priority', prio, r ? '1 to 65535. The rule with the lowest number is checked first.' : '1 to 65535, the lowest number checked first. Left empty, the rule goes after the others.'],
        ['Management method', service.node], ['Action', action.node],
        ['Applies to interface', iface.node], ['Applies to source IP address', from.node]],
      read: () => {
        const name = list.value.trim(), n = prio.value === '' ? null : Number(prio.value);
        if (!name) return { error: 'Enter an access profile name.' };
        if ((r && n == null) || !prio.checkValidity()) return { error: 'The rule priority must be a whole number from 1 to 65535.' };
        if (n != null && rulesOf(name).some((x) => Number(x.priority) === n && !(r && Number(r.priority) === n))) return { error: name + ' already has a rule with priority ' + n + '.' };
        if (iface.value() == null) return { error: 'Choose the interface, or All.' };
        if (from.value() === 'user' && !addr.value.trim()) return { error: 'Enter the source IP address, or choose All.' };
        const rule = { action: action.value(), service: service.value(), address: from.value() === 'user' ? addr.value.trim() : '', portIfIndex: iface.value() };
        if (n != null) rule.priority = n;
        return { list: name, rule };
      }
    };
  }

  /** Add profile rule, and Add access profile, which is its first rule. */
  function addMgmtRuleRow(s, body, lists, label) {
    if (s._ktReconcile) return;
    const slot = el('span', 'add-slot');
    slot.appendChild(headBtn('+ ' + (label || 'Add profile rule'), () => {
      const f = mgmtRuleFields(s, null, lists);
      fieldsDialog(s, label || 'Add profile rule', f.fields, (btn) => {
        const x = f.read();
        if (x.error) { toast(x.error, 'error'); return; }
        panelWrite('system', btn, s, '/api/system/mgmt-acl/rule/add', x, 'Add profile rule');
      }, { tab: 'Add' });
    }));
    body.appendChild(slot);
  }

  function editMgmtRule(s, r) {
    const f = mgmtRuleFields(s, r, []);
    fieldsDialog(s, 'Edit profile rule', f.fields, (btn) => {
      const x = f.read();
      if (x.error) { toast(x.error, 'error'); return; }
      panelWrite('system', btn, s, '/api/system/mgmt-acl/rule/set', Object.assign({ priority: r.priority }, x), 'Change profile rule');
    }, { tab: 'Rule' });
  }
