  // =================================================================
  // 37-monitor.js: RMON and sFlow, under Diagnostics (design v4). Two
  // cards on one reader: RMON alarms and port history, and sFlow.
  // =================================================================

  // A keyed panel pair with a server-side reader (standard B1 family b2).
  // The reader is SERVER_PANELS.monitor (no panel of its own); both cards
  // draw from it (SHARES_READER) and write through it. The data rides the
  // server collection as `monitor` (module-collection.js, switch-monitor.js).
  //
  // s._mon = { data, fetchedAt, loading, liveAt, collected }
  // data = { rmon: { events, alarms, history, log }, sflow: { version,
  //   agent, receivers, samplers, pollers, stats } }

  // The counters an alarm is usually set on, per port (32-bit: an RMON
  // alarm samples an INTEGER, so the 64-bit counters cannot be watched).
  const ALARM_WATCH = [
    ['ifInOctets', 'Bytes received'], ['ifOutOctets', 'Bytes sent'],
    ['ifInErrors', 'Receive errors'], ['ifOutErrors', 'Send errors'],
    ['ifInDiscards', 'Received packets dropped'], ['ifOutDiscards', 'Sent packets dropped'],
    ['ifInUcastPkts', 'Unicast packets received'], ['ifInNUcastPkts', 'Broadcast and multicast packets received']
  ];
  const ALARM_WORDS = Object.fromEntries(ALARM_WATCH);
  const EVENT_ACTION = { log: 'Log it', trap: 'Send a trap', logAndTrap: 'Log it and send a trap', none: 'Nothing' };

  // The reader's data for a card built on it, or null after showing why
  // there is none yet (no SNMP, waiting, an error).
  function monReady(s, body, p, what) {
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see ' + what + '.')); return null; }
    s._mon = s._mon || {};
    if (!s._ktReconcile) panelEnsure(s, 'monitor');
    const d = s._mon.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._monShape !== shape) { s._ktStructural = true; return null; }
    p._monShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return null; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read ' + what + ': ' + d.error))); return null; }
    return d;
  }

  // The front-panel ports, for a form's port picker.
  function monPortOptions(s) {
    const ports = ((s.health && s.health.interfaces) || []).map((x) => Number(x.index)).filter((i) => i > 0 && i < 1000).sort((x, y) => x - y);
    return ports.map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  // What an alarm watches, in words: "Bytes received on gi1/0/4", or the
  // MIB name and instance for anything else.
  function alarmWatchWords(s, a) {
    const ifx = /^\d+$/.test(a.variableInstance || '') ? Number(a.variableInstance) : null;
    if (ALARM_WORDS[a.variableName] && ifx != null) return { what: ALARM_WORDS[a.variableName], port: portNameOf(s, ifx) };
    return { what: a.variableName ? a.variableName + (a.variableInstance ? '.' + a.variableInstance : '') : (a.variable || ''), port: '' };
  }

  // A number with thousands separators.
  const grouped = (n) => (n == null ? '' : Number(n).toLocaleString('en-US'));

  // ---- RMON ----

  function paintRmonPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = monReady(s, body, p, 'RMON');
    if (!d) return;
    const r = d.rmon || { events: [], alarms: [], history: [], log: [] };
    const alarms = r.alarms.filter((a) => a.status === 'valid');
    const history = r.history.filter((h) => h.status === 'valid');
    const evBy = new Map(r.events.map((e) => [e.index, e]));
    const shape = [alarms.length ? 'a' : '', history.length ? 'h' : '', r.events.some((e) => e.status === 'valid') ? 'e' : '', r.log.length ? 'l' : ''].join('');
    if (s._ktReconcile && p._rmShape !== shape) { s._ktStructural = true; return; }
    p._rmShape = shape;
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };

    sub('Alarm Table', '',
      headBtn('+ Add alarm', () => openTabbedPopout(s, 'Add an alarm', [{ label: 'Alarm', fill: (pane, close) => buildAlarmForm(s, pane, close) }], []),
        'Watch a counter and log or send a trap when it crosses a threshold'));
    if (alarms.length) {
      mountInto(body, s, p, 'rmon:alarms', ['Alarm entry no.', 'Interface', 'Counter name', 'Counter value', 'Sample type', 'Rising threshold', 'Rising event', 'Falling threshold', 'Falling event', 'Startup alarm', 'Interval (sec)', 'Owner', ''], alarms.map((a) => {
        const w = alarmWatchWords(s, a);
        const evCell = (n) => { const ev = evBy.get(n); return { v: ev ? n + ' (' + (EVENT_ACTION[ev.type] || ev.type) + ')' : (n ? String(n) : 'None') }; };
        return {
          key: 'al:' + a.index,
          cells: [{ v: String(a.index), mono: true }, { v: w.port || '—', mono: !!w.port }, { v: w.what }, { v: grouped(a.value), mono: true },
            { v: a.sampleType === 'delta' ? 'Delta' : 'Absolute' }, { v: grouped(a.rising), mono: true }, evCell(a.risingEvent), { v: grouped(a.falling), mono: true }, evCell(a.fallingEvent),
            { v: { rising: 'Rising Alarm', falling: 'Falling Alarm', risingOrFalling: 'Rising and Falling' }[a.startup] || '—' },
            { v: a.intervalSec == null ? '' : String(a.intervalSec), mono: true }, { v: a.owner || '—' },
            { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('monitor', e.currentTarget, s, '/api/monitor/alarm/remove',
              { index: a.index }, 'Remove alarm'), 'danger', 'Remove this alarm')]), sig: 'rm' }]
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No alarm is set. An alarm checks a counter every so often and logs it, or sends a trap, when the counter passes a threshold.'));

    sub('History Control Table', '',
      headBtn('+ Add history', () => openTabbedPopout(s, 'Keep a port’s history', [{ label: 'History', fill: (pane, close) => buildHistoryForm(s, pane, close) }], []),
        'Have the switch keep a port’s traffic and errors for each interval'));
    if (history.length) {
      mountInto(body, s, p, 'rmon:history', ['History entry no.', 'Source interface', 'Max no. of samples to keep', 'Sampling interval', 'Owner', 'Current number of samples', ''], history.map((h) => ({
        key: 'hc:' + h.index,
        cells: [{ v: String(h.index), mono: true }, { v: h.ifIndex != null ? portNameOf(s, h.ifIndex) : (h.source || ''), mono: true },
          { v: h.bucketsRequested == null ? '' : String(h.bucketsRequested), mono: true }, { v: h.intervalSec == null ? '' : h.intervalSec + ' s' }, { v: h.owner || '—' },
          { v: h.bucketsGranted == null ? '' : String(h.bucketsGranted), mono: true },
          { cellNode: actGroup([actBtn('History Table', () => openHistorySamples(s, h), '', 'Show the samples the switch has kept'),
            actBtnConfirm('Delete', (e) => panelWrite('monitor', e.currentTarget, s, '/api/monitor/history/remove', { index: h.index }, 'Stop keeping history'), 'danger', 'Stop keeping this history')]), sig: 'rm' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port history is kept. The switch can keep a port’s traffic, errors and load for each interval, for looking back at.'));

    // The switch's Event Table: what each alarm does when it fires. The app
    // makes one with each alarm, so it is listed here, not edited.
    const events = r.events.filter((e) => e.status === 'valid');
    sub('Event Table', 'What each alarm does when it fires. An event is made and removed with its alarm.');
    if (events.length) {
      mountInto(body, s, p, 'rmon:events', ['Event entry no.', 'Community', 'Description', 'Notification type', 'Time', 'Owner'], events.map((e) => ({
        key: 'ev:' + e.index,
        cells: [{ v: String(e.index), mono: true }, { v: e.community || '\u2014' }, { v: e.description || '\u2014' }, { v: EVENT_ACTION[e.type] || e.type || '\u2014' },
          { v: e.lastSent ? upWords(e.lastSent) + ' after start' : 'Never' }, { v: e.owner || '\u2014' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No event is set up. Add an alarm on the Alarms page to make one.'));

    if (r.log.length) {
      sub('Event Log Table', 'What the alarms logged, newest first. Times are from when the switch last started.');
      const up = uptimeTicks(s);
      const rows = r.log.slice().sort((a, b) => (b.time || 0) - (a.time || 0)).slice(0, 25);
      mountInto(body, s, p, 'rmon:log', ['Event entry no.', 'Log time', 'Description'], rows.map((x) => ({
        key: 'log:' + x.event + '.' + x.index,
        cells: [{ v: String(x.event), mono: true }, { v: up != null && x.time != null && up >= x.time ? upWords(up - x.time) + ' ago' : (x.time != null ? upWords(x.time) + ' after start' : '') },
          { v: x.description }]
      })));
    }
  }

  function buildAlarmForm(s, pane, close) {
    const sec = formSection('Watch');
    pane.appendChild(sec.sec);
    const watch = selectInput(ALARM_WATCH.map(([v, label]) => ({ label, value: v })).concat([{ label: 'Another object (MIB name or OID)', value: '' }]), 'ifInErrors');
    const port = selectInput(monPortOptions(s), (monPortOptions(s)[0] || {}).value);
    const other = textInput('', 'e.g. rlCpuUtilDuringLastMinute.0'); other.size = 30;
    const otherField = field('Object', other);
    const sample = wordsInput([{ label: 'How much it changed since the last check', value: 'delta' }, { label: 'Its value', value: 'absolute' }], 'delta');
    const every = textInput('60', '60'); every.size = 6;
    const rising = textInput('', 'e.g. 100'); rising.size = 12;
    const falling = textInput('', 'e.g. 10'); falling.size = 12;
    const action = wordsInput(['log', 'trap', 'logAndTrap'].map((v) => ({ label: EVENT_ACTION[v], value: v })), 'log');
    const desc = textInput('', 'what to say when it fires'); desc.size = 30;
    const portField = field('Port', port);
    const sync = () => { const custom = !watch.value; otherField.hidden = !custom; portField.hidden = custom; };
    watch.addEventListener('change', sync);
    sec.body.appendChild(field('Counter', watch));
    sec.body.appendChild(portField);
    sec.body.appendChild(otherField);
    sec.body.appendChild(field('Compare', sample));
    sec.body.appendChild(field('Check every (seconds)', every));
    const th = formSection('When');
    pane.appendChild(th.sec);
    th.body.appendChild(field('Raise when above', rising));
    th.body.appendChild(field('Clear when below', falling));
    th.body.appendChild(field('Then', action));
    th.body.appendChild(field('Message', desc));
    th.body.appendChild(el('div', 'card-sub', 'A trap goes to the notification recipients set under SNMP. The alarm raises once when the counter goes above the first number, and again only after it has dropped below the second.'));
    sync();
    const { actions, apply, msg } = applyActions('Add alarm');
    apply.addEventListener('click', (e) => {
      const n = (x) => Number(String(x.value).trim());
      if (!Number.isInteger(n(every)) || n(every) < 1) { toast('Check every is a whole number of seconds.', 'error'); return; }
      if (!Number.isInteger(n(rising)) || !Number.isInteger(n(falling)) || String(rising.value).trim() === '' || String(falling.value).trim() === '') { toast('Enter both thresholds as whole numbers.', 'error'); return; }
      if (n(falling) >= n(rising)) { toast('The clear number must be below the raise number.', 'error'); return; }
      const variable = watch.value ? watch.value + '.' + port.value : other.value.trim();
      if (!variable) { toast('Enter the object to watch.', 'error'); return; }
      const what = watch.value ? ALARM_WORDS[watch.value] + ' on ' + portNameOf(s, Number(port.value)) : variable;
      panelWrite('monitor', e.currentTarget, s, '/api/monitor/alarm/add', {
        variable, intervalSec: n(every), sampleType: sample.value, rising: n(rising), falling: n(falling), action: action.value,
        description: desc.value.trim() || what
      }, 'Add alarm', () => { if (close) close(); });
    });
    pane.appendChild(actions);
    pane.appendChild(msg);
  }

  function buildHistoryForm(s, pane, close) {
    const sec = formSection('Keep history');
    pane.appendChild(sec.sec);
    const port = selectInput(monPortOptions(s), (monPortOptions(s)[0] || {}).value);
    const every = selectInput([['30', '30 seconds'], ['300', '5 minutes'], ['900', '15 minutes'], ['1800', '30 minutes'], ['3600', '1 hour']].map(([v, l]) => ({ label: l, value: v })), '1800');
    const buckets = textInput('50', '50'); buckets.size = 5;
    sec.body.appendChild(field('Port', port));
    sec.body.appendChild(field('One sample every', every));
    sec.body.appendChild(field('Samples to keep', buckets));
    sec.body.appendChild(el('div', 'card-sub', 'The switch keeps the newest samples and drops the oldest. It may keep fewer than asked when its memory for history is full.'));
    const { actions, apply, msg } = applyActions('Keep history');
    apply.addEventListener('click', (e) => {
      const b = Number(buckets.value);
      if (!Number.isInteger(b) || b < 1 || b > 65535) { toast('Samples to keep is a whole number from 1.', 'error'); return; }
      panelWrite('monitor', e.currentTarget, s, '/api/monitor/history/add', { ifIndex: Number(port.value), intervalSec: Number(every.value), buckets: b },
        'Keep history', () => { if (close) close(); });
    });
    pane.appendChild(actions);
    pane.appendChild(msg);
  }

  // A history row's samples, read when asked (one walk of that row's samples).
  function openHistorySamples(s, h) {
    const title = 'History of ' + (h.ifIndex != null ? portNameOf(s, h.ifIndex) : 'index ' + h.index);
    openTabbedPopout(s, title, [{ label: 'Samples', fill: (pane) => {
      pane.appendChild(el('div', 'card-sub', 'Reading the samples…'));
      sidePost('/api/monitor/history/samples', { target: s.target, index: h.index }).then((b) => {
        clear(pane);
        if (!b || b.error) { pane.appendChild(errLine('Could not read the samples: ' + ((b && b.error) || 'no answer'))); return; }
        if (!b.samples.length) { pane.appendChild(el('div', 'card-sub', 'No sample yet. The first one comes after one interval.')); return; }
        const up = uptimeTicks(s);
        pane.appendChild(plainTable(s, ['Ended', 'Packets', 'Bytes', 'Load', 'Errors', 'Dropped'], b.samples.slice(0, 100).map((x) => [
          up != null && x.start != null && up >= x.start ? upWords(up - x.start) + ' ago' : '',
          grouped(x.packets), grouped(x.octets), x.utilization == null ? '' : (x.utilization / 100).toFixed(2) + ' %',
          grouped((x.crc || 0) + (x.undersize || 0) + (x.oversize || 0) + (x.fragments || 0) + (x.jabbers || 0)), grouped(x.drops)
        ])));
        pane.appendChild(el('div', 'card-sub', 'Each row is one interval of ' + h.intervalSec + ' s, newest first. Load is how full the link was.'));
      });
    } }], [], { sub: 'Every ' + h.intervalSec + ' s, ' + nOf(h.bucketsGranted || 0, 'sample', 'samples') + ' kept' });
  }

  // ---- sFlow ----

  function paintSflowPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = monReady(s, body, p, 'sFlow');
    if (!d) return;
    const f = d.sflow || { receivers: [], samplers: [], pollers: [], stats: [] };
    // A receiver row is in use while it has an owner; a free row reads an
    // empty owner and the address 0.0.0.0.
    const used = f.receivers.filter((r) => r.owner);
    const free = f.receivers.filter((r) => !r.owner);
    // A port samples when its packet or counter sampler names a receiver.
    const ports = new Map();
    for (const x of f.samplers) if (x.ifIndex != null && x.receiver && x.rate) ports.set(x.ifIndex, Object.assign(ports.get(x.ifIndex) || { ifIndex: x.ifIndex }, { fs: x }));
    for (const x of f.pollers) if (x.ifIndex != null && x.receiver && x.intervalSec) ports.set(x.ifIndex, Object.assign(ports.get(x.ifIndex) || { ifIndex: x.ifIndex }, { cp: x }));
    const sampling = Array.from(ports.values()).sort((a, b) => a.ifIndex - b.ifIndex);
    const shape = [used.length ? 'r' : '', sampling.length ? 's' : '', f.receivers.length ? 'x' : ''].join('');
    if (s._ktReconcile && p._sfShape !== shape) { s._ktStructural = true; return; }
    p._sfShape = shape;
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    if (!f.receivers.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'This switch reports no sFlow receivers, so it cannot send sFlow.'));
      return;
    }

    sub('sFlow Receiver Table', '',
      free.length ? headBtn('+ Add receiver', () => openTabbedPopout(s, 'Add receiver', [{ label: 'Receiver', fill: (pane, close) => buildSflowReceiverForm(s, free, pane, close) }], []),
        'Send sFlow to a collector') : null);
    if (used.length) {
      mountInto(body, s, p, 'sflow:rcvr', ['Receiver index', 'Receiver address', 'Port', 'Maximum datagram size (bytes)', ''], used.map((r) => ({
        key: 'rc:' + r.index,
        cells: [{ v: String(r.index), mono: true }, { v: r.address, mono: true }, { v: r.port ? String(r.port) : '', mono: true },
          { v: r.maxDatagram == null ? '' : String(r.maxDatagram), mono: true },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('monitor', e.currentTarget, s, '/api/monitor/sflow/receiver/remove',
            { index: r.index }, 'Remove collector'), 'danger', 'Stop sending to this collector; its ports stop sampling')]), sig: 'rm' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No collector is set. sFlow sends samples of each port’s traffic and its counters to a collector program, which shows who talks to whom.'));

    // Every port, sampled or not, as the switch's table lists them.
    sub('sFlow Interface Table', used.length ? '' : 'Add a receiver on the sFlow Receivers page first, then turn sampling on for the ports.');
    const by = new Map(sampling.map((x) => [x.ifIndex, x]));
    const off = { v: 'Disabled' }, none = { v: '—' };
    mountInto(body, s, p, 'sflow:ports', ['Port', 'State', 'Sampling rate', 'Maximum header size (bytes)', 'Receiver index', 'State', 'Sampling interval (sec)', 'Receiver index'].concat(used.length ? [''] : []),
      monPortOptions(s).map((o) => {
        const x = by.get(Number(o.value)) || {};
        return {
          key: 'sp:' + o.value,
          cells: [{ v: o.label, mono: true }].concat(x.fs ? [{ v: 'Enabled' }, { v: '1 / ' + grouped(x.fs.rate), mono: true }, { v: x.fs.headerSize ? String(x.fs.headerSize) : '—', mono: true }, { v: String(x.fs.receiver), mono: true }] : [off, none, none, none],
            x.cp ? [{ v: 'Enabled' }, { v: String(x.cp.intervalSec), mono: true }, { v: String(x.cp.receiver), mono: true }] : [off, none, none],
            used.length ? [{ cellNode: actGroup([actBtn('Edit', () => openSflowPorts(s, used, [Number(o.value)], x), null, 'Change what ' + o.label + ' samples')]), sig: 'ed:' + used.map((r) => r.index).join() + ':' + !!(x.fs || x.cp) }] : [])
        };
      }), { groups: [['', 1], ['Flow Sampling', 4], ['Counter Sampling', 3]].concat(used.length ? [['', 1]] : []),
        editMany: !used.length ? null : (keys) => { const ids = keys.map((k) => Number(k.slice(3))); openSflowPorts(s, used, ids, by.get(ids[0]) || {}); } });
    if (!s._ktReconcile && f.agent) body.appendChild(el('div', 'card-sub set-foot', 'The samples come from ' + f.agent + '.'));
  }

  function buildSflowReceiverForm(s, free, pane, close) {
    const sec = formSection('Collector');
    pane.appendChild(sec.sec);
    const addr = textInput('', '192.0.2.10'); addr.size = 22; addr.autocomplete = 'off';
    const port = textInput('6343', '6343'); port.size = 6;
    const max = textInput('1400', '1400'); max.size = 6;
    sec.body.appendChild(field('Address', addr));
    sec.body.appendChild(field('UDP port', port));
    sec.body.appendChild(field('Largest datagram (bytes)', max));
    sec.body.appendChild(el('div', 'card-sub', 'The collector is a program such as sFlowTrend, ntopng or Elastic that listens for sFlow, usually on UDP port 6343.'));
    const { actions, apply, msg } = applyActions('Add collector');
    apply.addEventListener('click', (e) => {
      if (!addr.value.trim()) { toast('Enter the collector’s address.', 'error'); return; }
      panelWrite('monitor', e.currentTarget, s, '/api/monitor/sflow/receiver', { index: free[0].index, address: addr.value.trim(),
        port: Number(port.value), maxDatagram: Number(max.value) }, 'Add collector', () => { if (close) close(); });
    });
    pane.appendChild(actions);
    pane.appendChild(msg);
  }

  // The Edit dialog of sFlow Interface Settings, for one port or several.
  function openSflowPorts(s, receivers, ids, x) {
    const fs = enableBox(!!x.fs || !x.cp, 'Flow sampling state'), cp = enableBox(!!x.cp, 'Counter sampling state');
    const rate = numberBox(x.fs ? x.fs.rate : 4096, 1024, 16777215, 'Sampling rate');
    const head = numberBox((x.fs && x.fs.headerSize) || 128, 20, 256, 'Maximum header size');
    const every = numberBox(x.cp ? x.cp.intervalSec : 30, 15, 86400, 'Sampling interval');
    const rc = selectInput(receivers.map((r) => ({ label: r.index + '  ' + r.address, value: String(r.index) })), String((x.fs && x.fs.receiver) || (x.cp && x.cp.receiver) || receivers[0].index));
    rc.setAttribute('aria-label', 'Receiver index');
    const sync = () => { rate.disabled = head.disabled = !fs.on(); every.disabled = !cp.on(); };
    fs.onChange(sync); cp.onChange(sync);
    const names = ids.map((i) => portNameOf(s, i)).join(', ');
    fieldsDialog(s, 'sFlow on ' + (ids.length > 3 ? ids.length + ' ports' : names), [
      ['Interface', el('span', 'mono', names)],
      ['Flow sampling state', fs.node], ['Sampling rate: 1 packet in', rate, rangeHint(1024, 16777215)], ['Maximum header size (bytes)', head, rangeHint(20, 256, 128)],
      ['Counter sampling state', cp.node], ['Sampling interval (sec)', every, rangeHint(15, 86400)], ['Receiver index', rc]
    ], (btn) => {
      if (!fs.on() && !cp.on()) { panelWriteAll('monitor', btn, s, ids.map((i) => ['/api/monitor/sflow/port/stop', { ifIndex: i }]), 'Stop sampling'); return; }
      if (!fs.on()) { toast('Counter sampling runs with flow sampling here: turn flow sampling on too, or both off.', 'error'); return; }
      if (!rate.checkValidity() || !head.checkValidity() || (cp.on() && !every.checkValidity())) { toast('Enter numbers within the ranges shown.', 'error'); return; }
      panelWrite('monitor', btn, s, '/api/monitor/sflow/port', { ifIndexes: ids, receiver: Number(rc.value), rate: Number(rate.value),
        intervalSec: cp.on() ? Number(every.value) : 0, headerSize: Number(head.value) || 128 }, 'Sample ports');
    });
  }
