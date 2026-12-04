  // =================================================================
  // 42-neighbours.js: Neighbour checks (Devices on the ports page). What
  // each end of a link told the other over LLDP, set side by side, with the
  // differences that make a link that is up misbehave; the policy each
  // phone says it uses; the power and EEE the two ends agreed; and per port
  // the LLDP and pause frames counted.
  // =================================================================

  // Standard B1 family b2: a read-only card on a server-side reader
  // (SERVER_PANELS.neighbours, switch-neighbours.js), drawn with readerReady.
  //
  // s._nbr = { data, fetchedAt, loading, liveAt, collected }
  // data = { neighbours: [{ key, port, remIndex, remote, local, policies }],
  //   ports: [{ port, lldp: { sent, received, discarded, errors, agedOut },
  //   pause: { mode, received, sent } }] }; remote and local hold autoneg
  //   { supported, enabled, advertised: [words] }, mau, maxFrame, pvid,
  //   power { requestedW, allocatedW }, eee { tx, rx }; remote also
  //   medPowerW, medPriority. policies: [{ app, vlan, priority, dscp,
  //   unknown, tagged }]. lacp: [{ port, received, sent, illegal, state,
  //   actorChanges, partnerChanges }].

  // The LLDP neighbour this row is about, by port and neighbour number (the
  // health read's lldpRemTable index is timeMark.port.remIndex).
  function lldpNeighbourName(s, port, rem) {
    const r = ((s.health && s.health.lldp) || []).find((x) => {
      const a = String(x.index).split('.');
      return a.length >= 3 && Number(a[1]) === port && Number(a[2]) === rem;
    });
    return r ? (String(dvc(r.lldpRemSysName) || '').trim() || String(dvc(r.lldpRemChassisId) || '').trim()) : '';
  }

  const nbWatts = (w) => (w == null ? '—' : (Math.round(w * 10) / 10).toFixed(1) + ' W');

  /**
   * What differs between the two ends of one link, worst first:
   * [{ level: 'crit' | 'warn', words }]. Only what both ends reported is
   * compared.
   */
  function neighbourIssues(n) {
    const l = n.local || {}, r = n.remote || {};
    const out = [];
    if (l.mau && r.mau && l.mau !== r.mau) out.push({ level: 'crit', words: 'Runs ' + l.mau + ' here and ' + r.mau + ' at the other end' });
    const la = l.autoneg, ra = r.autoneg;
    if (la && ra && la.enabled != null && ra.enabled != null && la.enabled !== ra.enabled) {
      out.push({ level: 'warn', words: 'Speed negotiation is ' + (la.enabled ? 'on' : 'off') + ' here and ' + (ra.enabled ? 'on' : 'off') +
        ' at the other end, which can leave one end at half duplex' });
    }
    if (l.pvid && r.pvid && l.pvid !== r.pvid) out.push({ level: 'warn', words: 'Native VLAN ' + l.pvid + ' here, ' + r.pvid + ' at the other end' });
    if (l.maxFrame && r.maxFrame && l.maxFrame !== r.maxFrame) out.push({ level: 'warn', words: 'Largest frame ' + l.maxFrame + ' bytes here, ' + r.maxFrame + ' at the other end' });
    const p = r.power || l.power;
    if (p && p.requestedW != null && p.allocatedW != null && p.allocatedW < p.requestedW) {
      out.push({ level: 'warn', words: 'Asked for ' + nbWatts(p.requestedW) + ' of power, given ' + nbWatts(p.allocatedW) });
    }
    return out;
  }

  function paintNeighbourChecksPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'neighbours', 'the neighbour checks');
    if (!d) return;
    const nbs = d.neighbours || [];
    const phones = nbs.filter((n) => (n.policies || []).length);
    const powered = nbs.filter((n) => (n.remote && n.remote.power) || (n.local && n.local.power) || (n.remote && n.remote.medPowerW != null));
    const eee = nbs.filter((n) => (n.local && n.local.eee && (n.local.eee.tx || n.local.eee.rx)) || (n.remote && n.remote.eee));
    const counted = (d.ports || []).filter((x) => (x.lldp && (x.lldp.sent || x.lldp.received || x.lldp.discarded || x.lldp.errors || x.lldp.agedOut)) ||
      (x.pause && (x.pause.mode !== 'off' || x.pause.received || x.pause.sent)));
    const lacp = d.lacp || [];
    const shape = [nbs.length, phones.length, powered.length, eee.length, counted.length, lacp.length].map((n) => (n ? '1' : '0')).join('');
    if (s._ktReconcile && p._nbShape !== shape) { s._ktStructural = true; return; }
    p._nbShape = shape;
    const sub = (title, note) => { if (!s._ktReconcile) body.appendChild(subHead(title, note).node); };
    const name = (n) => lldpNeighbourName(s, n.port, n.remIndex) || 'LLDP neighbour';

    // ---- Links ----
    const issues = nbs.map((n) => ({ n, list: neighbourIssues(n) }));
    const bad = issues.filter((x) => x.list.length).length;
    if (!s._ktReconcile) { p._nbNote = el('div', 'card-sub'); body.appendChild(p._nbNote); }
    p._nbNote.textContent = !nbs.length
      ? 'No neighbour sent link details over LLDP. Phones, access points and other switches usually do.'
      : (bad ? nOf(bad, 'link differs', 'links differ') + ' between the two ends. ' : 'Both ends agree on every link that sent details. ') +
        'Compared from what each end said over LLDP; a detail one end did not send is not compared.';
    if (nbs.length) {
      mountInto(body, s, p, 'nb:links', ['Port', 'Neighbour', 'Here', 'Other end', 'Check'], issues.map(({ n, list }) => {
        const l = n.local || {}, r = n.remote || {};
        const side = (x) => [x.mau, x.autoneg && x.autoneg.enabled != null ? 'negotiation ' + (x.autoneg.enabled ? 'on' : 'off') : '',
          x.pvid ? 'VLAN ' + x.pvid : '', x.maxFrame ? x.maxFrame + ' bytes' : ''].filter(Boolean).join(', ') || '—';
        const worst = list.some((i) => i.level === 'crit') ? 'crit' : (list.length ? 'warn' : 'good');
        return {
          key: 'nb:' + n.key,
          cells: [{ v: portNameOf(s, n.port), mono: true }, { v: name(n) }, { v: side(l) }, { v: side(r) },
            { pill: worst, v: list.length ? list.map((i) => i.words).join('. ') + '.' : 'Matches' }]
        };
      }));
    }

    // ---- Phones ----
    if (phones.length) {
      sub('What each phone says it uses', 'The network policy a phone reports back. "Not set" means the phone has no policy for that traffic and uses its own default.');
      const rows = [];
      for (const n of phones) {
        for (const x of n.policies) {
          rows.push({
            key: 'ph:' + n.key + ':' + x.app,
            cells: [{ v: portNameOf(s, n.port), mono: true }, { v: name(n) }, { v: sentenceCase(x.app) },
              x.unknown ? { pill: 'warn', v: 'Not set' } : { v: x.vlan ? 'VLAN ' + x.vlan + (x.tagged ? ', tagged' : ', untagged') : 'Untagged' },
              { v: x.unknown ? '—' : String(x.priority), mono: true }, { v: x.unknown ? '—' : String(x.dscp), mono: true }]
          });
        }
      }
      mountInto(body, s, p, 'nb:phones', ['Port', 'Device', 'Traffic', 'VLAN', 'Priority', 'DSCP'], rows);
    }

    // ---- Power ----
    if (powered.length) {
      sub('Power agreed over LLDP', 'What the device asked for and what the switch set aside for it.');
      mountInto(body, s, p, 'nb:power', ['Port', 'Device', 'Asked for', 'Given', 'Device priority'], powered.map((n) => {
        const pw = (n.remote && n.remote.power) || (n.local && n.local.power) || {};
        const asked = pw.requestedW != null ? pw.requestedW : n.remote.medPowerW;
        const short = asked != null && pw.allocatedW != null && pw.allocatedW < asked;
        return {
          key: 'pw:' + n.key,
          cells: [{ v: portNameOf(s, n.port), mono: true }, { v: name(n) }, { v: nbWatts(asked), mono: true },
            short ? { pill: 'warn', v: nbWatts(pw.allocatedW) } : { v: nbWatts(pw.allocatedW), mono: true },
            { v: n.remote && n.remote.medPriority && n.remote.medPriority !== 'unknown' ? sentenceCase(n.remote.medPriority) : 'Not said' }]
        };
      }));
    }

    // ---- EEE ----
    if (eee.length) {
      sub('Energy Efficient Ethernet agreed', 'How long, in microseconds, each end gives the other to wake from low power. Shorter wakes faster and saves less.');
      mountInto(body, s, p, 'nb:eee', ['Port', 'Device', 'Agreed (send / receive)', 'Other end asked'], eee.map((n) => {
        const l = (n.local && n.local.eee) || {}, r = n.remote && n.remote.eee;
        return {
          key: 'ee:' + n.key,
          cells: [{ v: portNameOf(s, n.port), mono: true }, { v: name(n) }, { v: (l.tx || 0) + ' / ' + (l.rx || 0) + ' µs', mono: true },
            { v: r ? r.tx + ' / ' + r.rx + ' µs' : 'Not sent', mono: !!r }]
        };
      }));
    }

    // ---- Counters ----
    if (!s._ktReconcile) {
      const lldpPorts = counted.filter((x) => x.lldp && (x.lldp.sent || x.lldp.received)).map((x) => x.port);
      body.appendChild(subHead('LLDP and pause frames', counted.length ? 'Per port, since the switch started or the LLDP counters were reset. Ports with nothing counted are left out.' : '',
        s.target && lldpPorts.length ? [resetBtn(s, 'neighbours', { what: 'lldp', ports: lldpPorts }, 'the LLDP counters')] : []).node);
    }
    if (counted.length) {
      mountInto(body, s, p, 'nb:counts', ['Port', 'LLDP sent', 'LLDP received', 'Bad or dropped', 'Neighbours timed out', 'Flow control', 'Pause frames in / out'], counted.map((x) => {
        const l = x.lldp || {}, pz = x.pause || {};
        const badN = (l.discarded || 0) + (l.errors || 0);
        return {
          key: 'ct:' + x.port,
          cells: [{ v: portNameOf(s, x.port), mono: true }, { v: grouped(l.sent || 0), mono: true }, { v: grouped(l.received || 0), mono: true },
            badN ? { pill: 'warn', v: grouped(badN) } : { v: '0', mono: true }, { v: grouped(l.agedOut || 0), mono: true },
            { v: pz.mode ? sentenceCase(pz.mode) : '—' }, { v: grouped(pz.received || 0) + ' / ' + grouped(pz.sent || 0), mono: true }]
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port has sent or received an LLDP frame.'));

    // ---- LACP ----
    if (lacp.length) {
      sub('Port channel members (LACP)', 'LACP messages each member sent and received, and how often each end changed its mind. A member that is not in use, or a partner that keeps changing, points at a cabling or setting difference.');
      mountInto(body, s, p, 'nb:lacp', ['Port', 'State', 'LACP in / out', 'Bad', 'This end changed', 'Partner changed'], lacp.map((x) => ({
        key: 'la:' + x.port,
        cells: [{ v: portNameOf(s, x.port), mono: true },
          { pill: x.state === 'in use' ? 'good' : (x.state ? 'warn' : 'idle'), v: sentenceCase(x.state || 'not reported') },
          { v: grouped(x.received || 0) + ' / ' + grouped(x.sent || 0), mono: true },
          x.illegal ? { pill: 'warn', v: grouped(x.illegal) } : { v: '0', mono: true },
          { v: grouped(x.actorChanges || 0), mono: true }, x.partnerChanges ? { pill: 'warn', v: grouped(x.partnerChanges) } : { v: '0', mono: true }]
      })));
    }
  }
