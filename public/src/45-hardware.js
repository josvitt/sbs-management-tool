  // =================================================================
  // 45-hardware.js: Administration > Hardware Resources and Watch >
  // Statistics > Health and Power, as the switch's own pages have them.
  // Drawn from one server-side reader (SERVER_PANELS `hardware`,
  // reads/hardware.go).
  // =================================================================

  // s._hw = { data, ... }
  // data = { limits: { ipv4Policy, ipv6Policy, vlanMapping: { now, afterRestart } },
  //   routing: 'active' | 'recovering' | 'suspended' | null,
  //   dyingGasp: { syslog, snmp, primary } | null,
  //   power: { nowMw, maxMw, greenWh, greenYearWh, poeNowW, poeWh, poeYearWh },
  //   units: [{ unit, fan, redundantFan, sensor, temperatureC }] }

  const hwWrite = (s, btn, url, payload, failLabel, onApplied) => panelWrite('hardware', btn, s, url, payload, failLabel, onApplied);

  /** A button that opens another page of this switch. */
  function openPageBtn(s, key) {
    const b = el('button', 'link-btn', 'Open ' + pageName(key)); b.type = 'button';
    b.addEventListener('click', () => showPage(s, key));
    return b;
  }

  /** A line about the room for VLAN mapping, with the way to the page that sets it. */
  function hardwareRoomNote(s, cls, text) {
    const n = el('div', cls, text + ' ');
    n.appendChild(openPageBtn(s, 'hwres'));
    return n;
  }

  // ---- Hardware Resources ----

  // [the route's field, the switch's name for it, what it does, most, default]
  const HW_LIMITS = [
    ['ipv4Policy', 'Maximum IPv4 Policy Based Routes', 'Room kept for IPv4 policy based routes.', 32, 12],
    ['ipv6Policy', 'Maximum IPv6 Policy Based Routes', 'Room kept for IPv6 policy based routes.', 32, 12],
    ['vlanMapping', 'Maximum VLAN Mapping Entries', 'Room kept for VLAN mapping. VLAN Mapping and Protocol Handling need some.', 228, 0]
  ];
  const HW_ROUTING_WORDS = { active: 'Active', recovering: 'Recovering', suspended: 'Suspended' };

  function paintHardwareResourcesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'hardware', 'the hardware resources');
    if (!d) return;
    const waits = HW_LIMITS.some(([k]) => { const x = d.limits[k]; return x.now != null && x.afterRestart != null && x.now !== x.afterRestart; });
    if (gateMoved(s, p, 'hwres', [waits])) return;
    mountSettings(body, s, p, 'hwres:rows', HW_LIMITS.map(([k, title, desc, max, dflt]) => {
      const x = d.limits[k];
      const moved = x.now != null && x.now !== x.afterRestart;
      return settingRow(k, title, desc + (moved ? ' ' + x.now + ' until the switch restarts, then ' + x.afterRestart + '.' : ''),
        x.afterRestart == null ? { v: 'Not reported' } : {
          cellNode: numberSet(x.afterRestart, 0, max, (n, btn) => hwWrite(s, btn, '/api/hardware/limits', { [k]: n }, 'Set ' + title), title, { dflt, useDefault: true }),
          sig: k + ':' + x.afterRestart });
    }).concat([
      settingRow('routing', 'Hardware Based Routing', 'Whether the switch routes in hardware. It is suspended when the routes no longer fit.',
        d.routing == null ? { v: 'Not reported' } : { pill: d.routing === 'active' ? 'good' : 'warn', v: HW_ROUTING_WORDS[d.routing] || d.routing })
    ]));
    if (!s._ktReconcile) {
      const foot = el('div', 'card-sub set-foot', waits
        ? 'The switch forgets the new numbers if it is only saved and rebooted. This button saves them with the rest of the configuration and restarts the switch. '
        : 'New numbers count once the switch restarts. A button to save them and restart comes up here after Apply. ');
      if (waits) {
        const go = el('button', 'btn head-btn btn-danger', 'Save and Restart');
        go.type = 'button';
        withConfirm(go, (e) => rebootAction(e.currentTarget, s, { seconds: 0 }, '/api/hardware/limits/restart'),
          { danger: true, explain: 'Everything through ' + switchLabel(s) + ' stops for two to three minutes.' });
        foot.appendChild(go);
      }
      body.appendChild(foot);
    }
  }

  // ---- Health and Power ----

  const HP_FAN_WORDS = { normal: 'OK', warning: 'Warning', critical: 'Critical', shutdown: 'Shut down', notFunctioning: 'Failed', backingUp: 'Backing up', readingFailed: 'No reading' };
  const HP_SPARE_WORDS = { ready: 'Ready', active: 'Active', failure: 'Failed', notPresent: 'Not present' };
  const HP_SENSOR_WORDS = { ok: 'OK', warning: 'Warning', critical: 'Critical', unavailable: 'Unavailable', nonoperational: 'Not working' };
  const HP_GOOD = ['normal', 'ready', 'active', 'ok', 'backingUp'];
  const hpCell = (words, v) => (v == null ? { v: 'N/A' } : { pill: HP_GOOD.includes(v) ? 'good' : (v === 'warning' ? 'warn' : (v === 'notPresent' || v === 'unavailable' ? 'idle' : 'crit')), v: words[v] || v });
  const hpWh = (n) => (n == null ? 'Not reported' : grouped(n) + ' Wh');

  function paintHealthPowerPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'hardware', 'health and power');
    if (!d) return;
    const w = d.power || {}, units = d.units || [], g = d.dyingGasp;
    if (gateMoved(s, p, 'healthpower', [units.length > 0, !!g])) return;
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    sub('Power Savings', 'Projections are based on what was saved during the last week.');
    const saved = w.nowMw != null && w.maxMw ? Math.max(0, w.maxMw - w.nowMw) : null;
    const year = (n) => (n == null ? 'N/A' : grouped(n) + ' Wh');
    mountSettings(body, s, p, 'hp:power', [
      settingRow('gnow', 'Current Green Ethernet and Port Power Savings', 'What the ports save now, out of the most they could use.',
        { v: saved == null ? 'Not reported' : Math.floor(saved * 100 / w.maxMw) + '% (' + watts(saved) + ' of ' + watts(w.maxMw) + ')' }),
      settingRow('gsum', 'Cumulative Green Ethernet and Port Power Savings', 'Saved so far.', { v: hpWh(w.greenWh) }),
      settingRow('gyear', 'Projected Annual Green Ethernet and Port Power Savings', 'N/A until the switch has a week of savings to go on.', { v: year(w.greenYearWh) }),
      settingRow('pnow', 'Current PoE Power Savings', 'What time ranges on PoE save now.', { v: w.poeNowW == null ? 'Not reported' : grouped(w.poeNowW) + ' W' }),
      settingRow('psum', 'Cumulative PoE Power Savings', 'Saved so far.', { v: hpWh(w.poeWh) }),
      settingRow('pyear', 'Projected Annual PoE Power Savings', 'N/A until the switch has a week of savings to go on.', { v: year(w.poeYearWh) })
    ]);
    if (!s._ktReconcile) {
      const foot = el('div', 'card-sub set-foot', 'A time range that turns ports or PoE off out of hours saves more. ');
      foot.appendChild(openPageBtn(s, 'timerange'));
      body.appendChild(foot);
    }
    if (units.length) {
      sub('Health Table', '');
      mountInto(body, s, p, 'hp:units', ['Unit No.', 'Fan Status', 'Redundant Fan Status', 'Sensor Status', 'Temperature'], units.map((u) => ({
        key: 'u:' + u.unit,
        cells: [{ v: String(u.unit) }, hpCell(HP_FAN_WORDS, u.fan), hpCell(HP_SPARE_WORDS, u.redundantFan), hpCell(HP_SENSOR_WORDS, u.sensor),
          { v: u.temperatureC == null ? 'N/A' : u.temperatureC + ' \u00b0C' }]
      })));
    }
    if (!g) return;
    sub('Dying Gasp', 'A last message the switch sends as it loses power, to the log servers and SNMP recipients set on it.');
    const sys = enableBox(g.syslog, 'Dying Gasp via Syslog'), snmp = enableBox(g.snmp, 'Dying Gasp via SNMP');
    const first = choicePick([{ label: 'Syslog', value: 'syslog' }, { label: 'SNMP', value: 'snmp' }], g.primary, 'Primary Dying Gasp Method');
    // Which goes first is a choice only while both are on, as on the switch.
    const gate = () => {
      const both = sys.on() && snmp.on();
      if (!both && (sys.on() || snmp.on())) first.set(sys.on() ? 'syslog' : 'snmp');
      for (const r of first.node.querySelectorAll('input')) r.disabled = !both;
    };
    sys.onChange(gate); snmp.onChange(gate);
    stagedTogether([sys.node, snmp.node, first.node], {
      value: () => ({ syslog: sys.on(), snmp: snmp.on(), primary: first.value() }),
      send: (v, btn) => hwWrite(s, btn, '/api/hardware/dying-gasp', v, 'Set Dying Gasp'),
      reset: () => { sys.set(g.syslog); snmp.set(g.snmp); first.set(g.primary); gate(); }
    });
    const sig = 'dg:' + JSON.stringify(g);
    mountSettings(body, s, p, 'hp:gasp', [
      settingRow('dgsys', 'Dying Gasp via Syslog', 'Send it to the remote log servers.', { cellNode: sys.node, sig }),
      settingRow('dgsnmp', 'Dying Gasp via SNMP', 'Send it to the SNMP notification recipients.', { cellNode: snmp.node, sig }),
      settingRow('dgfirst', 'Primary Dying Gasp Method', 'Which is sent first when both are on.', { cellNode: first.node, sig })
    ]);
  }
