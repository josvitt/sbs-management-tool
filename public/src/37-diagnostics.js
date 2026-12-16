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
    }), { pageSize: 50 });
  }

  // ---------- Ping from the switch ----------

  // rsPingInetCompletionStatus in words (switch-diag.js COMPLETION).
  const PING_RESULT_WORDS = {
    ok: 'Every ping was answered.', timeout: 'Some pings got no answer in time.', 'net-unreachable': 'The switch has no route to that network.',
    'host-unreachable': 'A router said it cannot reach that address.', 'protocol-unreachable': 'The address refused the ping.',
    'time-to-live-exceeded': 'The ping ran out of hops on the way.', 'reassembly-time-exceeded': 'A reply came back in pieces that never arrived.',
    'unable-to-send': 'The switch could not send the ping.', 'bad-reply-data': 'A reply came back damaged.'
  };

  /** One address box, its button and the result area: the shape both test cards share. */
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

  /** A result as a two-column list of facts. */
  function diagFacts(out, rows, note) {
    clear(out);
    const dl = el('dl', 'port-detail-grid');
    for (const [k, v] of rows) { dl.appendChild(el('dt', '', k)); dl.appendChild(el('dd', '', v)); }
    out.appendChild(dl);
    if (note) out.appendChild(el('div', 'card-sub', note));
  }

  function showSwitchPing(out, r) {
    const times = r.received ? r.minMs + ' ms fastest, ' + r.avgMs + ' ms on average, ' + r.maxMs + ' ms slowest' : '—';
    diagFacts(out, [
      ['Address', r.address],
      ['Answered', r.received + ' of ' + nOf(r.sent, 'ping')],
      ['Time', times]
    ], (r.result === 'timeout' && !r.received ? 'Nothing answered in time.' : PING_RESULT_WORDS[r.result] || sentenceCase(camelWords(String(r.result || '')))) + ' Sent from the switch at ' + timeOf(r.at) + '.');
  }

  /**
   * Ping from the switch: the switch sends the echoes (switch-diag.js), so
   * this answers "can the switch reach it", which the SNMP check below (from
   * this app's PC) does not.
   */
  function paintSwitchPing(s, body) {
    if (body.firstChild) return;
    body.appendChild(el('div', 'card-sub', 'The switch sends four pings and reports how many came back. Use it to see whether the switch can reach a device or a gateway.'));
    const out = diagForm(s, body, 'Ping', '192.0.2.1', s._swPing && s._swPing.address, (go, address, area) => {
      runButtonAction(go, {
        failLabel: 'Ping', spinLabel: 'Pinging…', minSpinMs: 0,
        run: () => sidePost('/api/diag/ping', { target: s.target, address, count: 4 }),
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
        onApplied: (r) => { s._swPing = Object.assign({ at: Date.now() }, r); showSwitchPing(area, s._swPing); }
      });
    });
    if (s._swPing) showSwitchPing(out, s._swPing);
  }

  // ---------- Traceroute from the switch ----------

  const TRACE_MAX_HOPS = 15;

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
      : t.reached ? 'Reached ' + t.address + ' in ' + nOf(t.hops.length, 'hop') + '.'
      : 'Did not reach ' + t.address + ' within ' + nOf(t.maxHops, 'hop') + '.';
    out.appendChild(el('div', 'card-sub', words + (t.done && t.at ? ' Traced from the switch at ' + timeOf(t.at) + '.' : '')));
  }

  /**
   * Traceroute from the switch (switch-diag.js): started, then read every
   * 2 s so each hop shows as it comes in, then removed from the switch. The
   * server removes a trace the page leaves behind (routes/diag.js).
   */
  function paintTraceroute(s, body) {
    if (body.firstChild) return;
    body.appendChild(el('div', 'card-sub', 'The switch sends three probes to each router on the way, up to ' + TRACE_MAX_HOPS + ' hops. Use it to see where the path from the switch stops.'));
    const out = diagForm(s, body, 'Trace', '192.0.2.1', s._swTrace && s._swTrace.address, (go, address, area) => {
      runButtonAction(go, {
        failLabel: 'Traceroute', spinLabel: 'Tracing…', minSpinMs: 0,
        run: async () => {
          const r = await sidePost('/api/diag/traceroute/start', { target: s.target, address, maxHops: TRACE_MAX_HOPS });
          if (!r || !r.ok) return r;
          const t = { address: r.address, maxHops: r.maxHops, hops: [], done: false };
          s._swTrace = t;
          showTrace(s, area, t);
          const until = Date.now() + 150000;
          try {
            while (!t.done) {
              await new Promise((res) => setTimeout(res, 2000));
              const now = await sidePost('/api/diag/traceroute/read', { target: s.target, test: r.test });
              if (now && now.error) { t.done = true; t.error = now.error; break; }
              t.hops = now.hops || [];
              t.reached = now.reached;
              t.done = !!now.done;
              if (!t.done && Date.now() > until) { t.done = true; t.error = 'the switch did not finish it in time.'; }
              if (t.done) t.at = Date.now();
              showTrace(s, area, t);
            }
          } finally {
            await sidePost('/api/diag/traceroute/stop', { target: s.target, test: r.test });
          }
          t.done = true;
          if (!t.at) t.at = Date.now();
          showTrace(s, area, t);
          return { ok: true };
        },
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason'
      });
    });
    if (s._swTrace && s._swTrace.done) showTrace(s, out, s._swTrace);
  }
