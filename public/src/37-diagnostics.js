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
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'unknown error',
        onApplied: (r) => { s._swPing = Object.assign({ at: Date.now() }, r); showSwitchPing(area, s._swPing); }
      });
    });
    if (s._swPing) showSwitchPing(out, s._swPing);
  }
