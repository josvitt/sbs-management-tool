  // =================================================================
  // 37-diagnostics.js: the ARP table (IP and routing > ARP table), and
  // ping and traceroute run from the switch itself (Diagnostics > Ping and
  // traceroute).
  // =================================================================

  // ---------- ARP table ----------

  // ipNetToMediaType in words: what made the entry.
  const ARP_TYPE_WORDS = { 1: 'Other', 2: 'Invalid', 3: 'Learned', 4: 'Static' };

  /** An IPv4 address as a number, for sorting. */
  const ipNumber = (ip) => String(ip).split('.').reduce((n, x) => n * 256 + (Number(x) || 0), 0);

  /**
   * The ARP table: which MAC answers for each IPv4 address on the switch's
   * own IP interfaces, with the port the MAC was learned on (health.js joins
   * it to the MAC table). Read with every full collection, so it is a keyed
   * health panel (MODULE-STANDARD §B1a).
   */
  function paintArpPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    const rows = h && h.arpTable;
    const shape = !rows ? 'wait' : rows.length ? 'rows' : 'none';
    if (s._ktReconcile && p._arpShape !== shape) { s._ktStructural = true; return; }
    p._arpShape = shape;
    if (!rows) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for the next full read of the switch…'));
      return;
    }
    if (!s._ktReconcile) { p._arpNote = el('div', 'card-sub'); body.appendChild(p._arpNote); }
    if (p._arpNote) {
      p._arpNote.textContent = rows.length
        ? nOf(rows.length, 'address', 'addresses') + ' the switch has talked to on its own IP interfaces. The port comes from the MAC table.'
        : 'The switch has no ARP entries. It learns one when it talks to a device on one of its own IP interfaces.';
    }
    if (!rows.length) return;
    const sorted = rows.slice().sort((a, b) => ipNumber(cellValue(a.ip)) - ipNumber(cellValue(b.ip)));
    mountInto(body, s, p, 'arp', ['IP address', 'MAC address', 'VLAN', 'Port', 'Type'], sorted.map((r) => {
      const type = Number(r.ipNetToMediaType && r.ipNetToMediaType.value);
      return { key: 'arp:' + r.index, cells: [
        { v: cellValue(r.ip), mono: true },
        { v: cellValue(r.mac, '—'), mono: true },
        { v: r.vlan ? vlanLabel(s, cellValue(r.vlan)) : cellValue(r.iface, '—') },
        { v: r.port ? cellValue(r.port) : '—' },
        { v: ARP_TYPE_WORDS[type] || cellValue(r.ipNetToMediaType, '—') }] };
    }), { pageSize: 50, filter: [{ label: 'Interface', kind: 'select', col: 'VLAN' }] });
  }

  // ---------- Ping from the switch ----------

  // rsPingInetCompletionStatus in words (switch-diag.js COMPLETION).
  const PING_RESULT_WORDS = {
    ok: 'Every ping was answered.', timeout: 'Some pings got no answer in time.', 'net-unreachable': 'The switch has no route to that network.',
    'host-unreachable': 'A router said it cannot reach that address.', 'protocol-unreachable': 'The address refused the ping.',
    'time-to-live-exceeded': 'The ping ran out of hops on the way.', 'reassembly-time-exceeded': 'A reply came back in pieces that never arrived.',
    'unable-to-send': 'The switch could not send the ping.', 'bad-reply-data': 'A reply came back damaged.'
  };

  /** One address box, its button and the result area: the SNMP check from this PC (36-pages.js). */
  function diagForm(s, body, label, placeholder, remembered, onRun) {
    const box = el('div', 'set-ctl');
    const addr = textInput(remembered || '', placeholder);
    addr.setAttribute('aria-label', 'Address');
    addr.inputMode = 'decimal';
    const go = el('button', 'btn primary', label);
    go.type = 'button';
    go.disabled = !s.target;
    box.appendChild(addr);
    box.appendChild(go);
    body.appendChild(field('Address', box));
    const out = el('div', 'diag-out');
    body.appendChild(out);
    const run = () => { if (!go.disabled && addr.value.trim()) onRun(go, addr.value.trim(), out); };
    go.addEventListener('click', run);
    addr.addEventListener('keydown', (e) => { if (e.key === 'Enter') run(); });
    return out;
  }

  /**
   * The fields the switch's Ping and Traceroute pages share: Host Definition,
   * IP Version, Source IP, the link local interface and the address or name.
   * was: what was sent last time; linkLocal: the page takes a link-local
   * address (Ping's does, Traceroute's does not). opts.server: the fields of a
   * copy's TFTP or SCP server, which has no Source IP. Returns { rows,
   * payload(), box, reset() }.
   */
  function diagHost(s, was, targetTitle, linkLocal, opts) {
    was = was || {};
    const server = !!(opts && opts.server);
    const definition = server ? 'Server definition' : 'Host definition', typeTitle = server ? 'IPv6 address type' : 'Destination IPv6 address type';
    const by = choicePick([{ label: 'By IP address', value: 'address' }, { label: 'By name', value: 'name' }], was.by || 'address', definition);
    const ver = choicePick([{ label: 'Version 6', value: '6' }, { label: 'Version 4', value: '4' }], String(was.version || 4), 'IP version');
    const src = selectInput([{ label: 'Auto', value: '' }], ''); src.setAttribute('aria-label', 'Source IP');
    const type = choicePick([{ label: 'Link Local', value: 'll' }, { label: 'Global', value: 'global' }], was.ifIndex ? 'll' : 'global', typeTitle);
    const ll = selectInput([], ''); ll.setAttribute('aria-label', 'Link local interface');
    const box = textInput(was.address || ''); box.maxLength = 158; box.size = 32; box.setAttribute('aria-label', targetTitle);
    const put = (n, desc, title) => { const c = el('span', 'set-ctl'); c.appendChild(n); return settingRow('d:' + title, title, desc, { cellNode: c, sig: 'keep' }); };
    // The switch's own addresses of the version picked, and its interfaces
    // with IPv6 on; the IPv6 ones are read when Version 6 is first picked.
    const fill = () => {
      const six = ver.value() === '6', d6 = (s._v6Set || {}).data || {};
      const keep = src.value || was.source || '', keepIf = ll.value || String(was.ifIndex || '');
      const own = six ? (d6.rlAddresses || []).filter((a) => !/^ff/i.test(a.address)).map((a) => ({ ip: v6NoZone(a.address), ifIndex: a.ifIndex, ll: /^fe[89ab]/i.test(a.address) })) : ipv4Addresses(s).filter((a) => a.real);
      const opts = [{ label: 'Auto', value: '' }].concat(own.map((a) => ({ label: a.ip + ' (' + l3Iface(s, a.ifIndex).name + ')', value: a.ll ? a.ip + '%' + a.ifIndex : a.ip })));
      const set = (sel, list, v) => { clear(sel); for (const o of list) { const x = el('option', '', o.label); x.value = o.value; sel.appendChild(x); } if (list.some((o) => o.value === v)) sel.value = v; };
      set(src, opts, keep);
      set(ll, (d6.summary || []).filter((r) => r.on).map((r) => ({ label: v6Name(s, r.ifIndex), value: String(r.ifIndex) })), keepIf);
      box.placeholder = by.value() === 'name' ? 'server.example.com' : (six ? '2001:db8::1' : '192.0.2.1');
      const byAddr = by.value() === 'address';
      for (const r of type.node.querySelectorAll('input')) r.disabled = !six || !byAddr;
      ll.disabled = !six || !byAddr || type.value() !== 'll';
    };
    const moved = () => {
      fill();
      if (ver.value() === '6' && !(s._v6Set && s._v6Set.data) && s.target) panelLoad(s, 'ipv6').then(fill);
    };
    for (const c of [by, ver, type]) c.onChange(moved);
    moved();
    const row = (title, node, desc) => put(node, desc || '', title);
    return {
      box,
      reset: () => { by.set('address'); ver.set('4'); type.set('global'); box.value = ''; moved(); },
      rows: [row(definition, by.node), row('IP version', ver.node), !server && row('Source IP', src, 'The address it is sent from. Auto lets the switch pick.'),
        linkLocal && row(typeTitle, type.node), linkLocal && row('Link local interface', ll), row(targetTitle, box, linkLocal && !server ? 'With a source picked, a name is looked up by the computer this app runs on.' : 'A name is looked up by the computer this app runs on.')].filter(Boolean),
      payload: () => {
        const six = ver.value() === '6', b = { address: box.value.trim(), by: by.value(), version: Number(ver.value()) };
        if (src.value) b.source = src.value;
        if (six && b.by === 'address' && type.value() === 'll') b.ifIndex = Number(ll.value) || undefined;
        return b;
      }
    };
  }

  /** The switch's "Use Default / User Defined" number on these pages. */
  function diagNumber(title, was, min, max, dflt, unit) {
    const box = numberBox(was != null && was !== dflt ? was : dflt, min, max, title); box.className = 'set-num';
    const start = was != null && was !== dflt ? 'user' : 'default';
    const pick = choicePick([{ label: 'Use Default', value: 'default' }, { label: 'User Defined', value: 'user' }], start, title);
    const wrap = el('span', 'set-ctl'); wrap.appendChild(pick.node); wrap.appendChild(box);
    if (unit) wrap.appendChild(el('span', 'set-unit', unit));
    wrap.appendChild(rangeHint(min, max, dflt));
    const sync = () => { box.disabled = pick.value() !== 'user'; };
    pick.onChange(() => { sync(); if (box.disabled) box.value = String(dflt); }); sync();
    return { row: settingRow('d:' + title, title, '', { cellNode: wrap, sig: 'keep' }), value: () => Number(box.value),
      ok: () => { if (box.disabled || (box.value !== '' && box.checkValidity())) return true; toast(title + ' must be a whole number from ' + min + ' to ' + max + '.', 'error'); box.focus(); return false; } };
  }

  /** The button over a diagnostic page's form, as the switch has it, with Stop while it runs. */
  function diagButtons(s, body, label, run) {
    const bar = el('div', 'tbl-acts diag-acts');
    const go = el('button', 'btn primary', label); go.type = 'button'; go.disabled = !s.target;
    const stop = el('button', 'btn', 'Stop'); stop.type = 'button'; stop.hidden = true;
    bar.appendChild(go); bar.appendChild(stop);
    body.appendChild(bar);
    const job = { stopped: false };
    stop.addEventListener('click', () => { job.stopped = true; stop.disabled = true; });
    go.addEventListener('click', () => {
      if (go.disabled) return;
      job.stopped = false; stop.disabled = false;
      run(go, job, () => { stop.hidden = false; }, () => { stop.hidden = true; });
    });
    return go;
  }
  const diagEnter = (box, go) => box.addEventListener('keydown', (e) => { if (e.key === 'Enter') go.click(); });

  function showSwitchPing(s, box, p, r) {
    r = r || {};
    clear(box);
    const n = (v) => ({ v: v == null ? '0' : String(v), mono: true }), ms = (v) => ({ v: (v == null ? 0 : v) + ' ms', mono: true });
    const loss = r.sent ? Math.round(100 * (r.sent - r.received) / r.sent) : 0;
    mountSettings(box, s, p, 'ping:out', [
      settingRow('sent', 'Number of sent packets', '', n(r.sent)),
      settingRow('got', 'Number of received packets', '', n(r.received)),
      settingRow('loss', 'Packet loss', '', { v: loss + ' %', mono: true }),
      settingRow('min', 'Minimum round trip time', '', ms(r.minMs)),
      settingRow('max', 'Maximum round trip time', '', ms(r.maxMs)),
      settingRow('avg', 'Average round trip time', '', ms(r.avgMs)),
      settingRow('st', 'Status', '', { v: !r.address ? 'N/A' : r.error ? 'Stopped: ' + r.error : !r.done ? 'Pinging ' + r.address + '\u2026'
        : (r.stopped ? 'Stopped.' : r.result === 'timeout' && !r.received ? 'Nothing answered in time.' : PING_RESULT_WORDS[r.result] || sentenceCase(camelWords(String(r.result || '')))) + ' Sent to ' + r.address + ' at ' + timeOf(r.at) + '.' })
    ]);
  }

  /**
   * Ping from the switch: the switch sends the echoes (reads/diag_ping.go),
   * so this answers "can the switch reach it", which the SNMP check below
   * (from this app's PC) does not. Started, read each second, then removed.
   */
  function paintSwitchPing(s, body, p) {
    if (body.firstChild) return;
    const was = s._swPingForm || {};
    const host = diagHost(s, was, 'Destination IP address/name', true);
    const gap = diagNumber('Ping interval', was.intervalMs, 50, 65535, 2000, 'ms');
    const count = diagNumber('Number of pings', was.count, 1, 65535, 4);
    const out = el('div', 'diag-out');
    const go = diagButtons(s, body, 'Activate Ping', (btn, job, running, over) => {
      if (!host.box.value.trim()) { toast('Enter the address or name to ping.', 'error'); host.box.focus(); return; }
      if (!gap.ok() || !count.ok()) return;
      const ask = Object.assign(host.payload(), { intervalMs: gap.value(), count: count.value() });
      s._swPingForm = ask;
      runButtonAction(btn, {
        failLabel: 'Ping', spinLabel: 'Pinging\u2026', minSpinMs: 0,
        run: async () => {
          const r = await sidePost('/api/diag/ping/start', Object.assign({ target: s.target }, ask));
          if (!r || !r.ok) return r;
          const t = s._swPing = { address: r.address, at: Date.now() };
          showSwitchPing(s, out, p, t);
          running();
          try {
            while (!t.done) {
              await new Promise((res) => setTimeout(res, 1000));
              const now = await sidePost('/api/diag/ping/read', { target: s.target, ping: r.ping });
              if (!now || now.error) { t.done = true; t.error = (now && now.error) || 'no answer from the switch'; break; }
              for (const k of ['sent', 'received', 'minMs', 'avgMs', 'maxMs', 'result', 'done']) t[k] = now[k];
              if (job.stopped && !t.done) { t.done = true; t.stopped = true; }
              showSwitchPing(s, out, p, t);
            }
          } finally {
            over();
            await sidePost('/api/diag/ping/stop', { target: s.target, ping: r.ping });
          }
          showSwitchPing(s, out, p, t);
          return { ok: true };
        },
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason'
      });
    });
    diagEnter(host.box, go);
    mountSettings(body, s, p, 'ping:form', host.rows.concat([gap.row, count.row]));
    body.appendChild(subHead('Ping Counters and Status', '').node);
    body.appendChild(out);
    showSwitchPing(s, out, p, s._swPing);
  }

  // ---------- Traceroute from the switch ----------

  function showTrace(s, out, t) {
    clear(out);
    if (t.hops.length) {
      // Each probe's time, as traceroute prints them; * for one that got no answer.
      out.appendChild(plainTable(s, ['Hop', 'Address', 'Times'], t.hops.map((h) => [
        { v: String(h.hop) },
        { v: h.answered ? (h.address || '—') : 'No answer', mono: !!h.answered },
        { v: (h.times || []).map((ms) => (ms == null ? '*' : ms + ' ms')).join('  '), mono: true }])));
    }
    const words = !t.done ? 'Tracing… the switch reports each hop as it gets there.'
      : t.error ? 'The trace stopped: ' + t.error
      : t.stopped ? 'Stopped after ' + nOf(t.hops.length, 'hop') + '.'
      : t.reached ? 'Reached ' + t.address + ' in ' + nOf(t.hops.length, 'hop') + '.'
      : 'Did not reach ' + t.address + ' within ' + nOf(t.maxHops, 'hop') + '.';
    out.appendChild(el('div', 'card-sub', words + (t.done && t.at ? ' Traced from the switch at ' + timeOf(t.at) + '.' : '')));
  }

  /**
   * Traceroute from the switch (reads/diag_write.go): started, then read every
   * 2 s so each hop shows as it comes in, then removed from the switch. The
   * server removes a trace the page leaves behind (api/diag.go).
   */
  function paintTraceroute(s, body, p) {
    if (body.firstChild) return;
    const was = s._swTraceForm || {};
    const host = diagHost(s, was, 'Host IP address/name');
    const ttl = diagNumber('TTL', was.maxHops, 1, 255, 30);
    const wait = diagNumber('Timeout', was.timeoutSec, 1, 60, 3, 'sec');
    const out = el('div', 'diag-out');
    const go = diagButtons(s, body, 'Activate Traceroute', (btn, job, running, over) => {
      if (!host.box.value.trim()) { toast('Enter the address or name to trace to.', 'error'); host.box.focus(); return; }
      if (!ttl.ok() || !wait.ok()) return;
      const ask = Object.assign(host.payload(), { maxHops: ttl.value(), timeoutSec: wait.value() });
      s._swTraceForm = ask;
      runButtonAction(btn, {
        failLabel: 'Traceroute', spinLabel: 'Tracing\u2026', minSpinMs: 0,
        run: async () => {
          const r = await sidePost('/api/diag/traceroute/start', Object.assign({ target: s.target }, ask));
          if (!r || !r.ok) return r;
          const t = { address: r.address, maxHops: r.maxHops, hops: [], done: false };
          s._swTrace = t;
          showTrace(s, out, t);
          running();
          try {
            while (!t.done) {
              await new Promise((res) => setTimeout(res, 2000));
              const now = await sidePost('/api/diag/traceroute/read', { target: s.target, test: r.test });
              if (!now || now.error) { t.done = true; t.error = (now && now.error) || 'no answer from the switch'; break; }
              t.hops = now.hops || [];
              t.reached = now.reached;
              t.done = !!now.done;
              if (job.stopped && !t.done) { t.done = true; t.stopped = true; }
              showTrace(s, out, t);
            }
          } finally {
            over();
            await sidePost('/api/diag/traceroute/stop', { target: s.target, test: r.test });
          }
          t.at = Date.now();
          showTrace(s, out, t);
          return { ok: true };
        },
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason'
      });
    });
    diagEnter(host.box, go);
    mountSettings(body, s, p, 'trace:form', host.rows.concat([ttl.row, wait.row]));
    body.appendChild(out);
    if (s._swTrace && s._swTrace.done) showTrace(s, out, s._swTrace);
  }
