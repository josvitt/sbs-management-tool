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


  function utcOffsetWords(t) {
    if (!t.zoneOffset) return 'not reported';
    return 'UTC' + (/^[+-]/.test(t.zoneOffset) ? '' : '+') + t.zoneOffset + (t.zoneCode ? ' (' + t.zoneCode + ')' : '');
  }

  function dstWords(d) {
    if (!d || !d.mode) return 'not reported';
    if (d.mode === 'none') return 'off';
    const how = d.mode === 'recurring' ? 'every year' : 'on set dates';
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
    { label: '15: admin', value: '15' },
    { label: '7: limited', value: '7' },
    { label: '1: read-only', value: '1' }
  ];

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
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read the system settings: ' + d.error)); return; }

    const t = d.time || {};
    const sntp = t.sntp || {};
    const users = (d.users && d.users.list) || [];
    const a = d.access || {};
    const acl = a.mgmtAcl || {};

    // ---- Clock (design v3: setting rows) ----
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    sub('Clock', '');
    if (!s._ktReconcile) {
      // The time zone editor and the clock button are built once and kept,
      // so typing survives a refresh.
      p._sysOff = textInput(t.zoneOffset ? ((/^[+-]/.test(t.zoneOffset) ? '' : '+') + t.zoneOffset) : '', '-07:00'); p._sysOff.size = 7;
      p._sysOff.setAttribute('aria-label', 'UTC offset');
      p._sysCode = textInput(t.zoneCode || '', 'MST'); p._sysCode.size = 5;
      p._sysCode.setAttribute('aria-label', 'Time zone name');
      p._sysZoneSeen = (t.zoneOffset || '') + '|' + (t.zoneCode || '');
      p._sysZone = el('span', 'set-ctl');
      p._sysZone.appendChild(p._sysOff); p._sysZone.appendChild(p._sysCode);
      p._sysZone.appendChild(headBtn('Set', (e) => panelWrite('system', e.currentTarget, s, '/api/system/timezone',
        { offset: p._sysOff.value.trim(), code: p._sysCode.value.trim() }, 'Set the time zone')));
      p._sysClock = el('span', 'set-ctl');
      p._sysNow = el('span', 'set-value mono', '');
      p._sysClock.appendChild(p._sysNow);
      p._sysClock.appendChild(headBtn('Set from this computer', (e) => panelWrite('system', e.currentTarget, s, '/api/system/clock',
        { local: switchLocalNow((s._system.data.time || {}).totalOffsetSec) }, 'Set the clock'), 'Sets the switch clock to this computer’s time, in the switch’s time zone'));
    }
    p._sysNow.textContent = t.now || 'Not reported';
    // Follow the switch's time zone into the boxes when it changes, unless
    // someone is typing in them.
    const zoneNow = (t.zoneOffset || '') + '|' + (t.zoneCode || '');
    if (zoneNow !== p._sysZoneSeen && document.activeElement !== p._sysOff && document.activeElement !== p._sysCode) {
      p._sysZoneSeen = zoneNow;
      p._sysOff.value = t.zoneOffset ? ((/^[+-]/.test(t.zoneOffset) ? '' : '+') + t.zoneOffset) : '';
      p._sysCode.value = t.zoneCode || '';
    }
    mountSettings(body, s, p, 'system:clock', [
      settingRow('now', 'Switch time', 'In the switch’s time zone. ' + sentenceCase(CLOCK_WORDS[t.clock] || 'source not reported') + '.',
        { cellNode: p._sysClock, sig: 'clock' }),
      settingRow('zone', 'Time zone', 'Now ' + utcOffsetWords(t) + '. The offset from UTC and a short name, such as -07:00 and MST.',
        { cellNode: p._sysZone, sig: 'zone' }),
      settingRow('dst', 'Summer time', 'Set on the switch’s web page.', { v: sentenceCase(dstWords(t.dst)) }),
      settingRow('sntp', 'SNTP', 'Keeps the clock right from the time servers below.' +
        (!sntp.sinceSyncSec ? '' : ' Last synchronized ' + agoWords(sntp.sinceSyncSec) + '.') + (sntp.auth ? ' Authentication is on.' : ''),
        sntp.unicast == null ? { v: 'Not reported' } : toggleCell(!!sntp.unicast, (btn) => panelWrite('system', btn, s, '/api/system/sntp', { on: !sntp.unicast },
          sntp.unicast ? 'Turn SNTP off' : 'Turn SNTP on'), { label: 'SNTP' }))
    ]);

    sub('Time servers', 'To add a time server, use the switch\u2019s web page (Administration > Time Settings). The switch does not accept new ones over SNMP.');
    const servers = t.servers || [];
    if (servers.length) {
      mountInto(body, s, p, 'system:sntp', ['Server', 'Asked', 'Stratum', 'Status'], servers.map((x) => ({
        key: 'sntp:' + x.address,
        cells: [{ v: x.address, mono: true }, { v: x.polled == null ? '—' : (x.polled ? 'Yes' : 'No') },
          { v: x.stratum == null ? '—' : String(x.stratum), mono: true },
          { pill: SERVER_PILL[x.status] || 'idle', v: { up: 'Answering', down: 'Not answering', inProcess: 'Asking' }[x.status] || sentenceCase(x.status || 'unknown') }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No time server is set.'));

    // ---- Users ----
    sub('Local users', 'To add a user or change a password, use the switch\u2019s web page. The switch does not accept them over SNMP.');
    if (users.length) {
      const admins = users.filter((u) => u.privilege === 15).length;
      mountInto(body, s, p, 'system:users', ['User', 'Privilege', 'Failed sign-ins', 'Status', ''], users.map((u) => {
        const last = u.privilege === 15 && admins === 1;
        return {
          key: 'user:' + u.name,
          cells: [{ v: u.name, mono: true },
            last || u.privilege == null ? { v: u.privilege == null ? '—' : (PRIVILEGES.find((x) => x.value === String(u.privilege)) || { label: String(u.privilege) }).label + (last ? ' (the only admin)' : '') }
              : { cellNode: selectSet(PRIVILEGES, String(u.privilege), (v, btn) => panelWrite('system', btn, s, '/api/system/user/privilege',
                { name: u.name, privilege: Number(v) }, 'Change the privilege'), 'Privilege of ' + u.name), sig: 'pv:' + u.privilege + ':' + admins },
            { v: u.failedLogins == null ? '—' : String(u.failedLogins), mono: true },
            { pill: u.locked ? 'crit' : 'good', v: u.locked ? 'Locked' : 'Can sign in' },
            { cellNode: actGroup([last ? null : actBtnConfirm('Delete', (e) => panelWrite('system', e.currentTarget, s,
              '/api/system/user/delete', { name: u.name }, 'Delete user'), 'danger', 'Delete this account')]), sig: last ? 'last' : 'del' }]
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list any local users.'));

    // ---- Management access (setting rows with switches) ----
    sub('Management access', 'This app uses SNMP, so turning these off does not disconnect it.');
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
    mountSettings(body, s, p, 'system:access', [
      settingRow('ssh', 'SSH', 'The command line, encrypted.' + portNote(a.ssh, a.sshPort), svcCell('ssh', 'SSH')),
      settingRow('telnet', 'Telnet', 'The command line, unencrypted: passwords cross the network as plain text.', svcCell('telnet', 'Telnet')),
      settingRow('https', 'HTTPS', 'The switch’s web page, encrypted.' + portNote(a.https, a.httpsPort), svcCell('https', 'HTTPS')),
      settingRow('http', 'HTTP', 'The web page, unencrypted: passwords cross the network as plain text.' + portNote(a.http, a.httpPort), svcCell('http', 'HTTP')),
      settingRow('acl', 'Management access list', 'Limits which addresses may manage the switch. Set on its web page.',
        acl.enabled == null ? { v: 'Not reported' } : { pill: acl.enabled ? 'good' : 'idle', v: acl.enabled ? 'On' + (acl.active ? ': ' + acl.active : '') : 'Off' })
    ]);
  }
