  // =================================================================
  // 45-admin.js: the Administration pages the switch's own web page has and
  // the app added in 2.107: System Settings, Console Settings, and Time
  // Settings' Time Range and Recurring Range. Four cards drawn from one
  // server-side reader (SERVER_PANELS `admin`, reads/admin.go).
  // =================================================================

  // s._admin = { data, ... }
  // data = { console: { auto, baud }, host: { defaultName, userDefined, name },
  //   timeRanges: [{ name, start, end, active, recurring: [{ key, days,
  //   start: { day, time }, end: { day, time } }] }] }
  // start and end are "YYYY-MM-DD HH:MM", or "" (immediate, infinite).

  const CONSOLE_BAUDS = [9600, 19200, 38400, 57600, 115200];
  const WEEK_DAYS = [['mon', 'Monday'], ['tue', 'Tuesday'], ['wed', 'Wednesday'], ['thu', 'Thursday'], ['fri', 'Friday'], ['sat', 'Saturday'], ['sun', 'Sunday']];
  const dayWord = (d) => (WEEK_DAYS.find((x) => x[0] === d) || [d, d])[1];

  // "2027-01-31 08:00" as "31 Jan 2027, 08:00" (dateTimeOf's form).
  function absoluteWords(t, none) {
    if (!t) return none;
    const m = /^(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2})$/.exec(t);
    if (!m) return t;
    return dateTimeOf(new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), Number(m[4]), Number(m[5])));
  }

  // A recurring range's start or end: "Monday 08:00", or "08:00" when the
  // days come from its list.
  const recurringWords = (x) => (x.day ? dayWord(x.day) + ' ' : '') + x.time;

  // One text setting's form (location, contact): its box and Set.
  function adminTextTab(s, key, title, value, max) {
    return { label: title, fill: (pane) => {
      const sec = formSection(title);
      const box = textInput(value || ''); box.maxLength = max; box.size = 40;
      sec.body.appendChild(field(title + ' (up to ' + max + ' characters)', box));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => panelWrite('admin', e.currentTarget, s, '/api/admin/system', { [key]: box.value },
        'Set the ' + title.toLowerCase(), () => { adoptIdentity(s, { [key === 'location' ? 'sysLocation' : 'sysContact']: box.value }); closePopoutOf(pane)(); }));
      pane.appendChild(actions);
    } };
  }

  // The host name's form: the switch's default, or one set here.
  function hostNameTab(s, host) {
    return { label: 'Host Name', fill: (pane) => {
      const sec = formSection('Host Name');
      const box = textInput(host.userDefined ? (host.name || '') : '', host.defaultName || ''); box.maxLength = 58; box.size = 32;
      box.setAttribute('aria-label', 'Host name, up to 58 letters, digits and hyphens');
      const src = radioPick([{ value: 'default', label: 'Use Default' + (host.defaultName ? ' (' + host.defaultName + ')' : '') },
        { value: 'user', label: 'User Defined', extra: box }], host.userDefined ? 'user' : 'default', 'Host Name');
      sec.body.appendChild(src.node);
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set host name');
      apply.addEventListener('click', (e) => {
        const user = src.value() === 'user';
        const payload = user ? { hostName: box.value.trim() } : { hostDefault: true };
        panelWrite('admin', e.currentTarget, s, '/api/admin/system', payload, 'Set the host name', () => {
          adoptIdentity(s, { sysName: user ? box.value.trim() : (host.defaultName || '') });
          closePopoutOf(pane)();
        });
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The host name is the switch’s name on its command line and in this app’s switch strip.'));
    } };
  }

  // A setting row whose value changes in a popout.
  function adminChangeRow(s, key, title, desc, words, tab, sig) {
    return settingRow(key, title, desc, { cellNode: actGroup([el('span', 'set-value', words),
      actBtn('Change', () => openTabbedPopout(s, title, [tab], []), null, 'Change the ' + title.toLowerCase())]), sig });
  }

  function paintSysSettingsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'admin', 'the system settings');
    if (!d) return;
    const sc = (k) => { const v = scalarText(s, k); return v && v !== '(empty)' ? v : ''; };
    const loc = sc('sysLocation'), contact = sc('sysContact'), name = sc('sysName');
    const host = d.host || {};
    mountSettings(body, s, p, 'sysset:rows', [
      settingRow('descr', 'System Description', 'What the switch says it is.', { v: sc('sysDescr') || 'Not reported' }),
      adminChangeRow(s, 'location', 'System Location', 'Where the switch is, up to 160 characters.', loc || 'Not set',
        adminTextTab(s, 'location', 'System Location', loc, 160), 'loc:' + loc),
      adminChangeRow(s, 'contact', 'System Contact', 'Who looks after the switch, up to 160 characters.', contact || 'Not set',
        adminTextTab(s, 'contact', 'System Contact', contact, 160), 'contact:' + contact),
      adminChangeRow(s, 'host', 'Host Name', 'The switch’s name. Default: ' + (host.defaultName || 'switch and the end of its MAC address') + '.',
        (name || host.name || '') + (host.userDefined ? '' : ' (default)'), hostNameTab(s, host), 'host:' + name + ':' + JSON.stringify(host))
    ]);
  }

  function paintConsolePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'admin', 'the console settings');
    if (!d) return;
    const c = d.console || {};
    const cur = c.auto ? 'auto' : String(c.baud || '');
    const opts = [{ value: 'auto', label: 'Auto Detection' }].concat(CONSOLE_BAUDS.map((b) => ({ value: String(b), label: 'Static, ' + b + ' bits/sec' })));
    mountSettings(body, s, p, 'console:rows', [
      settingRow('baud', 'Console Port Baud Rate', 'How fast the console port talks. Auto detection matches the computer plugged in; a static speed must match its terminal. Default: 115200.',
        c.auto == null ? { v: 'Not reported' } : { cellNode: selectSet(opts, cur, (v, btn) => panelWrite('admin', btn, s, '/api/admin/console',
          v === 'auto' ? { auto: true } : { auto: false, baud: Number(v) }, 'Set the console speed'), 'Console port baud rate'), sig: 'baud:' + cur })
    ]);
  }

  // The time range form: its name (when new), its absolute start and end.
  function timeRangeTab(s, tr) {
    return { label: 'Time Range', fill: (pane) => {
      const sec = formSection(tr ? 'Time range ' + tr.name : 'New time range');
      const name = textInput(tr ? tr.name : '', 'office-hours'); name.maxLength = 32;
      if (tr) name.disabled = true;
      sec.body.appendChild(field('Time Range Name (up to 32 characters)', name));
      const when = (label, value, noneLabel) => {
        const date = el('input'); date.type = 'date'; date.min = '2000-01-01'; date.max = '2099-12-31'; date.setAttribute('aria-label', label + ', date');
        const time = el('input'); time.type = 'time'; time.setAttribute('aria-label', label + ', time');
        if (value) { date.value = value.slice(0, 10); time.value = value.slice(11, 16); } else time.value = '00:00';
        const pick = radioPick([{ value: 'none', label: noneLabel }, { value: 'date', label: 'Date', extra: [date, time] }], value ? 'date' : 'none', label);
        sec.body.appendChild(field(label, pick.node));
        return () => (pick.value() === 'date' ? (date.value + ' ' + (time.value || '00:00')) : '');
      };
      const start = when('Absolute Starting Time', tr && tr.start, 'Immediate');
      const end = when('Absolute Ending Time', tr && tr.end, 'Infinite');
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(tr ? 'Change time range' : 'Add time range');
      apply.addEventListener('click', (e) => panelWrite('admin', e.currentTarget, s, tr ? '/api/admin/time-range/change' : '/api/admin/time-range',
        { name: tr ? tr.name : name.value.trim(), start: start(), end: end() }, tr ? 'Change time range ' + tr.name : 'Add a time range', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A time range limits when an ACL rule or a port’s PoE is in force. Its recurring ranges, set on ' +
        PAGES.recurring.title + ', narrow it to certain days and hours.'));
    } };
  }

  function paintTimeRangePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'admin', 'the time ranges');
    if (!d) return;
    const list = d.timeRanges || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Time Range Table', '', s.target ? [headBtn('+ Add time range', () => openTabbedPopout(s, 'Add time range', [timeRangeTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'timerange:list', ['Time Range Name', 'Absolute Starting Time', 'Absolute Ending Time', 'In force now', 'Recurring ranges', ''], list.map((tr) => ({
      key: 'tr:' + tr.name,
      cells: [{ v: tr.name, mono: true }, { v: absoluteWords(tr.start, 'Immediate') }, { v: absoluteWords(tr.end, 'Infinite') },
        tr.active == null ? { v: '' } : { pill: tr.active ? 'good' : 'idle', v: tr.active ? 'Yes' : 'No' },
        { v: tr.recurring.length ? nOf(tr.recurring.length, 'range', 'ranges') : 'None' },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Time range ' + tr.name, [timeRangeTab(s, tr)], []), null, 'Change this time range'),
          actBtnConfirm('Delete', (e) => panelWrite('admin', e.currentTarget, s, '/api/admin/time-range/delete', { name: tr.name }, 'Delete time range ' + tr.name), 'danger',
            'Delete this time range', { explain: 'Its recurring ranges go with it. The switch refuses while an ACL rule or a port uses it.' })]), sig: 'tr:' + JSON.stringify(tr) }]
    })));
    if (!s._ktReconcile) { p._trNone = el('div', 'card-sub', 'No time range yet.'); body.appendChild(p._trNone); }
    if (p._trNone) p._trNone.hidden = list.length > 0;
  }

  // The recurring range form: the time range, then from a day and time to a
  // day and time, or the same hours on chosen days.
  function recurringTab(s, names, pick) {
    return { label: 'Recurring Range', fill: (pane) => {
      const sec = formSection('New recurring range');
      const tr = selectInput(names.map((n) => ({ value: n, label: n })), pick || names[0]);
      sec.body.appendChild(field('Time Range Name', tr));
      const dayOpts = WEEK_DAYS.map(([value, label]) => ({ value, label }));
      const sd = selectInput(dayOpts, 'mon'); sd.setAttribute('aria-label', 'Starting day');
      const ed = selectInput(dayOpts, 'fri'); ed.setAttribute('aria-label', 'Ending day');
      const days = checkPick(dayOpts, ['mon', 'tue', 'wed', 'thu', 'fri'], 'Days');
      const st = el('input'); st.type = 'time'; st.value = '08:00'; st.setAttribute('aria-label', 'Starting time');
      const et = el('input'); et.type = 'time'; et.value = '17:00'; et.setAttribute('aria-label', 'Ending time');
      const startRow = el('span', 'set-ctl'); startRow.appendChild(sd); startRow.appendChild(st);
      const endRow = el('span', 'set-ctl'); endRow.appendChild(ed); endRow.appendChild(et);
      const daysField = field('Days', days.node);
      const mode = radioPick([{ value: 'span', label: 'From a day and time to a day and time' }, { value: 'days', label: 'The same hours on chosen days' }], 'span', 'Recurring by');
      sec.body.appendChild(mode.node);
      sec.body.appendChild(field('Recurring Starting Time', startRow));
      sec.body.appendChild(field('Recurring Ending Time', endRow));
      sec.body.appendChild(daysField);
      mode.onChange(() => { const byDays = mode.value() === 'days'; sd.hidden = ed.hidden = byDays; daysField.hidden = !byDays; });
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add recurring range');
      apply.addEventListener('click', (e) => panelWrite('admin', e.currentTarget, s, '/api/admin/recurring',
        Object.assign({ name: tr.value, startTime: st.value, endTime: et.value }, mode.value() === 'days' ? { days: days.values() } : { startDay: sd.value, endDay: ed.value }),
        'Add a recurring range', closePopoutOf(pane)));
      pane.appendChild(actions);
    } };
  }

  function paintRecurringPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'admin', 'the recurring ranges');
    if (!d) return;
    const list = d.timeRanges || [];
    const names = list.map((t) => t.name);
    const shape = names.length ? 'some' : 'none';
    if (gateMoved(s, p, 'recurring', shape)) return;
    if (!names.length) {
      if (!s._ktReconcile) {
        const note = el('div', 'card-sub', 'No Time Range exists. A recurring range belongs to a time range: add one first. ');
        note.appendChild(openPageLink(s, 'timerange'));
        body.appendChild(note);
      }
      return;
    }
    if (!s._ktReconcile) {
      body.appendChild(subHead('Recurring Range Table', '', s.target ? [headBtn('+ Add recurring range', () => openTabbedPopout(s, 'Add recurring range', [recurringTab(s, names)], []))] : []).node);
    }
    const rows = [];
    for (const tr of list) {
      for (const x of tr.recurring) {
        rows.push({ key: 'rr:' + x.key, cells: [{ v: tr.name, mono: true },
          { v: (x.days.length ? x.days.map(dayWord).join(', ') + ', ' : '') + recurringWords(x.start) }, { v: recurringWords(x.end) },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('admin', e.currentTarget, s, '/api/admin/recurring/delete', { name: tr.name, key: x.key },
            'Delete the recurring range'), 'danger', 'Delete this recurring range')]), sig: 'rr:' + x.key }] });
      }
    }
    mountInto(body, s, p, 'recurring:list', ['Time Range Name', 'Recurring Starting Time', 'Recurring Ending Time', ''], rows);
    if (!s._ktReconcile) { p._rrNone = el('div', 'card-sub', 'No recurring range yet. Without one, a time range holds all day from its start to its end.'); body.appendChild(p._rrNone); }
    if (p._rrNone) p._rrNone.hidden = rows.length > 0;
  }
