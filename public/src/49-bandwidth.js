  // =================================================================
  // 49-bandwidth.js: the switch's Quality of Service > General pages
  // Bandwidth (each port's ingress rate limit and egress shaping rate) and
  // Egress Shaping Per Queue (each port's eight queue shapers). Both are
  // drawn from the QoS reader (SERVER_PANELS `qos`, reads/qos.go) and change
  // through its routes, as the port popout's QoS tab does (32-qos.js).
  // =================================================================

  // A port's row in s._qosSet.data.ports: { ifIndex, rateLimit, rateBurst,
  //   shaper: { on, cir, cbs }, queueShaper: { profile, queues: [{ queue, cir, cbs }] } }

  const BW_DEF_CBS = 128000;
  const bwNum = (n) => (n == null || n === '' ? '' : Number(n).toLocaleString());

  // A number box for a form, with its unit and the switch's range under it.
  function bwBox(value, label) {
    const b = el('input'); b.type = 'number'; b.step = '1'; b.className = 'set-num';
    b.value = value == null ? '' : String(value);
    b.setAttribute('aria-label', label);
    return b;
  }
  function bwOk(box, lo, hi, what) {
    const n = Number(box.value);
    if (box.value.trim() === '' || !Number.isInteger(n) || n < lo || n > hi) {
      toast(what + ' must be a whole number from ' + lo.toLocaleString() + ' to ' + hi.toLocaleString() + '.', 'error');
      return false;
    }
    return true;
  }
  // An Enable box whose number boxes are on only while it is ticked.
  function bwEnable(sec, title, on, boxes) {
    const pick = checkPick([{ value: 'on', label: 'Enable' }], on ? ['on'] : [], title);
    sec.body.appendChild(field(title, pick.node));
    const box = pick.node.querySelector('input');
    const sync = () => { for (const b of boxes) b.disabled = !box.checked; };
    box.addEventListener('change', sync);
    sync();
    return () => box.checked;
  }

  // The port's link speed in kb/s, for the rate limit's share of it, or 0.
  function bwPortKbps(s, ifx) {
    const r = ((s.health && s.health.interfaces) || []).find((x) => String(x.index) === String(ifx));
    const mbps = r ? Number((r.rlifPresentHighSpeed || {}).value) : 0; // the number itself: the text of 1000 is "1,000 Mbps"
    return Number.isFinite(mbps) && mbps > 0 ? mbps * 1000 : 0;
  }

  function bandwidthTab(s, row, name) {
    return { label: 'Bandwidth', fill: (pane) => {
      const sec = formSection(name);
      const rate = bwBox(row.rateLimit || 100, 'Ingress Rate Limit, KBits/sec');
      const ibs = bwBox(row.rateBurst || BW_DEF_CBS, 'Ingress Committed Burst Size, bytes');
      const inOn = bwEnable(sec, 'Ingress Rate Limit', !!row.rateLimit, [rate, ibs]);
      sec.body.appendChild(field('Ingress Rate Limit (KBits/sec)', rate));
      sec.body.appendChild(el('div', 'card-sub', 'Range: 100 to 10,000,000. Default: 100.'));
      sec.body.appendChild(field('Ingress Committed Burst Size (CBS) (Bytes)', ibs));
      sec.body.appendChild(el('div', 'card-sub', 'Range: 3,000 to 19,173,960. Default: 128,000.'));
      const sh = row.shaper || {};
      const cir = bwBox(sh.on ? sh.cir : 64, 'Committed Information Rate, KBits/sec');
      const ebs = bwBox(sh.cbs || BW_DEF_CBS, 'Egress Committed Burst Size, bytes');
      const outOn = bwEnable(sec, 'Egress Shaping Rate', !!sh.on, [cir, ebs]);
      sec.body.appendChild(field('Committed Information Rate (CIR) (KBits/sec)', cir));
      sec.body.appendChild(el('div', 'card-sub', 'Range: 64 to 10,000,000. Default: 64.'));
      sec.body.appendChild(field('Egress Committed Burst Size (CBS) (Bytes)', ebs));
      sec.body.appendChild(el('div', 'card-sub', 'Range: 4,096 to 16,670,940. Default: 128,000.'));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const steps = [];
        if (inOn()) {
          if (!bwOk(rate, 100, 10000000, 'The ingress rate limit') || !bwOk(ibs, 3000, 19173960, 'The ingress burst size')) return;
          if (Number(rate.value) !== row.rateLimit || Number(ibs.value) !== row.rateBurst) {
            steps.push(['/api/qos/rate-limit', { ifIndex: row.ifIndex, rate: Number(rate.value), burst: Number(ibs.value) }]);
          }
        } else if (row.rateLimit) steps.push(['/api/qos/rate-limit', { ifIndex: row.ifIndex, rate: 0 }]);
        if (outOn()) {
          if (!bwOk(cir, 64, 10000000, 'The CIR') || !bwOk(ebs, 4096, 16670940, 'The egress burst size')) return;
          if (!sh.on || Number(cir.value) !== sh.cir || Number(ebs.value) !== sh.cbs) {
            steps.push(['/api/qos/port-shaper', { ifIndex: row.ifIndex, cir: Number(cir.value), cbs: Number(ebs.value) }]);
          }
        } else if (sh.on) steps.push(['/api/qos/port-shaper', { ifIndex: row.ifIndex, cir: 0 }]);
        if (!steps.length) { closePopoutOf(pane)(); return; }
        panelWriteAll('qos', e.currentTarget, s, steps, 'Change the bandwidth of ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The ingress rate limit drops what comes in above the rate. The egress shaping rate holds what goes out to the rate.'));
    } };
  }

  // The same for several ports. A port that is off gets the switch's own
  // default for a box left blank.
  function openBandwidthPorts(s, rows) {
    const ing = (w) => w.ingress === '1', eg = (w) => w.egress === '1';
    editSeveral(s, 'qos', 'Edit Bandwidth', 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), [
      { id: 'ingress', label: 'Ingress Rate Limit', opts: ON_OFF }, { id: 'rate', label: 'Ingress Rate Limit (KBits/sec)', min: 100, max: 10000000, dflt: 100, when: ing },
      { id: 'burst', label: 'Ingress Committed Burst Size (CBS) (Bytes)', min: 3000, max: 19173960, dflt: BW_DEF_CBS, when: ing },
      { id: 'egress', label: 'Egress Shaping Rate', opts: ON_OFF }, { id: 'cir', label: 'Committed Information Rate (CIR) (KBits/sec)', min: 64, max: 10000000, dflt: 64, when: eg },
      { id: 'cbs', label: 'Egress Committed Burst Size (CBS) (Bytes)', min: 4096, max: 16670940, dflt: BW_DEF_CBS, when: eg }], (want) => rows.flatMap((r) => {
      const sh = r.shaper || {}, steps = [];
      if (ing(want)) {
        const rate = want.rate || r.rateLimit || 100, burst = want.burst || r.rateBurst || BW_DEF_CBS;
        if (rate !== r.rateLimit || burst !== r.rateBurst) steps.push(['/api/qos/rate-limit', { ifIndex: r.ifIndex, rate, burst }]);
      } else if (want.ingress === '0' && r.rateLimit) steps.push(['/api/qos/rate-limit', { ifIndex: r.ifIndex, rate: 0 }]);
      if (eg(want)) {
        const cir = want.cir || (sh.on && sh.cir) || 64, cbs = want.cbs || sh.cbs || BW_DEF_CBS;
        if (!sh.on || cir !== sh.cir || cbs !== sh.cbs) steps.push(['/api/qos/port-shaper', { ifIndex: r.ifIndex, cir, cbs }]);
      } else if (want.egress === '0' && sh.on) steps.push(['/api/qos/port-shaper', { ifIndex: r.ifIndex, cir: 0 }]);
      return steps;
    }));
  }

  function paintBandwidthPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'qos', 'the bandwidth settings');
    if (!d) return;
    if (!s._ktReconcile) body.appendChild(subHead('Bandwidth Table', '').node);
    mountInto(body, s, p, 'bw:list', ['Interface', 'Ingress Rate Limit', 'Rate Limit (KBits/sec)', '%', 'Ingress CBS (Bytes)',
      'Egress Shaping Rates', 'CIR (KBits/sec)', 'Egress CBS (Bytes)', ''], (d.ports || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      const sh = r.shaper || {};
      const kbps = bwPortKbps(s, r.ifIndex);
      return {
        key: 'bw:' + r.ifIndex,
        cells: [{ v: name }, { pill: r.rateLimit ? 'ok' : 'idle', v: r.rateLimit ? 'Enabled' : 'Disabled' },
          { v: r.rateLimit ? bwNum(r.rateLimit) : '' }, { v: r.rateLimit && kbps ? String(Math.max(1, Math.round(100 * r.rateLimit / kbps))) : '' },
          { v: r.rateLimit ? bwNum(r.rateBurst) : '' },
          { pill: sh.on ? 'ok' : 'idle', v: sh.on ? 'Enabled' : 'Disabled' }, { v: sh.on ? bwNum(sh.cir) : '' }, { v: sh.on ? bwNum(sh.cbs) : '' },
          { cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · Bandwidth', [bandwidthTab(s, r, name)], []), null, 'Change the bandwidth of ' + name)]),
            sig: 'bw:' + JSON.stringify([r.rateLimit, r.rateBurst, sh]) }]
      };
    }), { editMany: (keys) => openBandwidthPorts(s, rowsOf(d.ports, keys, (r) => 'bw:' + r.ifIndex)) });
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', '% is the rate limit as a share of the port’s link speed now; it is blank while the port is down.'));
  }

  // ---- Egress Shaping Per Queue ----

  function queueShapeTab(s, row, name) {
    return { label: 'Egress Shaping Per Queue', fill: (pane) => {
      const had = {};
      for (const q of (row.queueShaper && row.queueShaper.queues) || []) had[q.queue] = q;
      const qs = [1, 2, 3, 4, 5, 6, 7, 8].map((n) => {
        const sec = formSection('Queue ' + n);
        const cur = had[n];
        const cir = bwBox(cur ? cur.cir : '', 'Queue ' + n + ' Committed Information Rate, kbits/sec');
        const cbs = bwBox(cur ? cur.cbs : BW_DEF_CBS, 'Queue ' + n + ' Committed Burst Size, bytes');
        const on = bwEnable(sec, 'Queue ' + n, !!cur, [cir, cbs]);
        sec.body.appendChild(field('Committed Information Rate (CIR) (kbits/sec)', cir));
        sec.body.appendChild(field('Committed Burst Size (CBS) (Bytes)', cbs));
        pane.appendChild(sec.sec);
        return { n, cur, cir, cbs, on };
      });
      pane.appendChild(el('div', 'card-sub', 'CIR: 64 to 1,000,000 kbits/sec. CBS: 4,096 to 16,670,940 bytes.'));
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const steps = [];
        for (const q of qs) {
          if (q.on()) {
            if (!bwOk(q.cir, 64, 1000000, 'Queue ' + q.n + '’s CIR') || !bwOk(q.cbs, 4096, 16670940, 'Queue ' + q.n + '’s CBS')) return;
            if (!q.cur || Number(q.cir.value) !== q.cur.cir || Number(q.cbs.value) !== q.cur.cbs) {
              steps.push(['/api/qos/queue-shaper', { ifIndex: row.ifIndex, queue: q.n, cir: Number(q.cir.value), cbs: Number(q.cbs.value) }]);
            }
          } else if (q.cur) steps.push(['/api/qos/queue-shaper', { ifIndex: row.ifIndex, queue: q.n, cir: 0 }]);
        }
        if (!steps.length) { closePopoutOf(pane)(); return; }
        panelWriteAll('qos', e.currentTarget, s, steps, 'Change the queue shaping of ' + name, closePopoutOf(pane));
      });
      pane.appendChild(actions);
    } };
  }

  function openQueueShapePorts(s, rows) {
    const qs = [1, 2, 3, 4, 5, 6, 7, 8], on = (n) => (w) => w['q' + n] === '1';
    const curOf = (r, n) => ((r.queueShaper && r.queueShaper.queues) || []).find((q) => q.queue === n);
    editSeveral(s, 'qos', 'Edit Egress Shaping Per Queue', 'Interface', rows.map((r) => portNameOf(s, r.ifIndex)), qs.flatMap((n) => [
      { id: 'q' + n, label: 'Queue ' + n, opts: ON_OFF }, { id: 'cir' + n, label: 'Queue ' + n + ' CIR (kbits/sec)', min: 64, max: 1000000, when: on(n) },
      { id: 'cbs' + n, label: 'Queue ' + n + ' CBS (Bytes)', min: 4096, max: 16670940, dflt: BW_DEF_CBS, when: on(n) }]), (want) => rows.flatMap((r) => qs.flatMap((n) => {
      const cur = curOf(r, n), base = { ifIndex: r.ifIndex, queue: n };
      if (on(n)(want)) {
        const cir = want['cir' + n] || cur.cir, cbs = want['cbs' + n] || (cur && cur.cbs) || BW_DEF_CBS;
        return cur && cir === cur.cir && cbs === cur.cbs ? [] : [['/api/qos/queue-shaper', Object.assign(base, { cir, cbs })]];
      }
      return want['q' + n] === '0' && cur ? [['/api/qos/queue-shaper', Object.assign(base, { cir: 0 })]] : [];
    })), { check: (want) => { const n = qs.find((q) => on(q)(want) && !want['cir' + q] && rows.some((r) => !curOf(r, q))); return n ? 'Enter a CIR for queue ' + n + ': it is off on some of these ports.' : ''; } });
  }

  function paintQueueShapePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'qos', 'the queue shapers');
    if (!d) return;
    if (!s._ktReconcile) body.appendChild(subHead('Egress Shaping Per Queue Table', 'Each queue a port sends from can be held to its own rate.').node);
    const cols = ['Interface'].concat([1, 2, 3, 4, 5, 6, 7, 8].map((n) => 'Queue ' + n + ' Egress Shaping'), ['']);
    mountInto(body, s, p, 'qshape:list', cols, (d.ports || []).map((r) => {
      const name = portNameOf(s, r.ifIndex);
      const by = {};
      for (const q of (r.queueShaper && r.queueShaper.queues) || []) by[q.queue] = q;
      return {
        key: 'qs:' + r.ifIndex,
        cells: [{ v: name }].concat([1, 2, 3, 4, 5, 6, 7, 8].map((n) => (by[n]
          ? { pill: 'ok', v: 'CIR ' + bwNum(by[n].cir) + ', CBS ' + bwNum(by[n].cbs) }
          : { v: 'Disabled' }))).concat([{ cellNode: actGroup([actBtn('Edit', () => openTabbedPopout(s, name + ' · Egress Shaping Per Queue', [queueShapeTab(s, r, name)], []), null,
          'Change the queue shaping of ' + name)]), sig: 'qs:' + JSON.stringify(r.queueShaper || null) }])
      };
    }), { editMany: (keys) => openQueueShapePorts(s, rowsOf(d.ports, keys, (r) => 'qs:' + r.ifIndex)) });
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'CIR in kbits/sec, CBS in bytes.'));
  }
