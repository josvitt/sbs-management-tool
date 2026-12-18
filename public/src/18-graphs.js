  // =================================================================
  // 18-graphs.js: Metric graphs.
  // =================================================================


  /**
   * One metric, at full size, over as long as it has been recorded.
   *
   * The tile on the Overview gives the number now; this answers "when
   * did it start" and "is today unusual", which needs axes, a range and
   * the numbers spelled out.
   */
  const METRICS = {
    cpu: { label: 'CPU utilisation', unit: '%', colour: 'var(--green)', max: 100 },
    poeW: { label: 'PoE load', unit: 'W', colour: 'var(--blue)' },
    cpuPps: { label: 'CPU input rate', unit: 'pps', colour: 'var(--amber)' }
  };

  // A port's traffic: what it sent (Tx) and received (Rx), in bits a
  // second, from port-history (GET /api/history/ports). The switch's own
  // GUI shows this as "View Interface History Graph" on Status and
  // Statistics > Interface.
  const PORT_SERIES = [
    { key: 'tx', label: 'Tx', colour: 'var(--blue)' },
    { key: 'rx', label: 'Rx', colour: 'var(--green)' }
  ];

  // Bits a second in the unit that fits the largest value: 1,000 at a time,
  // as link speeds are counted.
  function bitUnit(max) {
    const units = [['b/s', 1], ['Kb/s', 1e3], ['Mb/s', 1e6], ['Gb/s', 1e9]];
    let u = units[0];
    for (const x of units) if (max >= x[1]) u = x;
    return { name: u[0], div: u[1] };
  }
  function bitsText(v, unit) {
    const n = v / unit.div;
    return groupNum(n >= 100 || unit.div === 1 ? Math.round(n) : Math.round(n * 10) / 10) + ' ' + unit.name;
  }

  function initGraph(s) {
    s.graphOverlay = s.pane.querySelector('.f-graph-overlay');
    s.graphBody = s.pane.querySelector('.f-graph-body');
    s.graphTitle = s.pane.querySelector('.f-graph-title');
    s.graphStatus = s.pane.querySelector('.f-graph-status');
    s.graphRange = 24 * 60 * 60 * 1000;

    s.pane.querySelector('.f-graph-close').addEventListener('click', () => closeOverlays(s));
    for (const btn of s.pane.querySelectorAll('.graph-ranges .tr')) {
      btn.addEventListener('click', () => {
        for (const b of s.pane.querySelectorAll('.graph-ranges .tr')) b.classList.remove('active');
        btn.classList.add('active');
        s.graphRange = Number(btn.dataset.range);
        // The range decides how far back to *ask*, not only what to draw:
        // choosing "7 days" while holding one day would silently show a
        // day and label it a week.
        loadGraphData(s).then(() => drawGraph(s));
      });
    }
    s.pane.querySelector('.f-graph-save').addEventListener('click', () => {
      const rows = graphSamples(s);
      if (s.graphPort) {
        const csv = 'time,seconds,rx_bps,tx_bps,rx_peak_bps,tx_peak_bps,speed_mbps\n' + rows
          .map((r) => [new Date(r.t).toISOString(), r.secs, r.rx, r.tx, r.rxMax, r.txMax, r.speed || ''].join(','))
          .join('\n');
        download(safeHost(s.host) + '-' + safeHost(s.graphPort.name) + '-traffic-' + stamp() + '.csv', csv);
        return;
      }
      const key = s.graphMetric;
      const csv = 'time,' + key + '\n' + rows
        .map((r) => new Date(r.t).toISOString() + ',' + (r[key] === undefined ? '' : r[key]))
        .join('\n');
      download(safeHost(s.host) + '-' + key + '-' + stamp() + '.csv', csv);
    });
  }

  // The window to ask for: the range chosen, where 0 ("All") is passed
  // through rather than replaced by a default.
  function graphWindow(s) {
    return Number.isFinite(s.graphRange) ? s.graphRange : 24 * 60 * 60 * 1000;
  }

  function loadGraphData(s) {
    return s.graphPort ? loadPortHistory(s, graphWindow(s)) : loadHistory(s, graphWindow(s));
  }

  function openGraph(s, key) {
    if (!METRICS[key]) return;
    s.graphMetric = key;
    s.graphPort = null;
    s.graphTitle.textContent = METRICS[key].label + '  \u00b7  ' + (s.sysName || s.host);
    openOverlay(s, 'graphOverlay');
    // The card's own hour is in memory; everything older has to be asked
    // for, and the range decides how much.
    loadGraphData(s).then(() => drawGraph(s));
    drawGraph(s);
  }

  /** One port's traffic history, in the same overlay as the metrics. */
  function openPortGraph(s, ifIndex) {
    const name = portNameOf(s, ifIndex);
    s.graphMetric = 'port';
    s.graphPort = { ifIndex: String(ifIndex), name: name, samples: null };
    s.graphTitle.textContent = 'Interface History Graph  \u00b7  ' + name + '  \u00b7  ' + (s.sysName || s.host);
    openOverlay(s, 'graphOverlay');
    drawGraph(s);
    loadGraphData(s).then(() => drawGraph(s));
  }

  function loadPortHistory(s, windowMs) {
    const port = s.graphPort;
    if (!s.host || !port) return Promise.resolve();
    return fetch('/api/history/ports?host=' + encodeURIComponent(s.host) + '&index=' +
      encodeURIComponent(port.ifIndex) + '&since=' + windowMs)
      .then((r) => r.json().then((body) => {
        if (!r.ok) throw new Error(body.error || ('the app answered ' + r.status));
        return body;
      }))
      .then((body) => {
        if (s.graphPort !== port) return;
        port.error = null;
        port.samples = (body.samples || []).filter((x) => Number.isFinite(x.t));
      })
      .catch((e) => {
        if (s.graphPort !== port) return;
        port.error = e.message;
        port.samples = port.samples || [];
      });
  }

  function graphSamples(s) {
    const since = s.graphRange ? Date.now() - s.graphRange : 0;
    if (s.graphPort) {
      return (s.graphPort.samples || []).filter((x) => x.t >= since &&
        Number.isFinite(x.rx) && Number.isFinite(x.tx));
    }
    const key = s.graphMetric;
    return (s.history || [])
      .filter((x) => x.t >= since && x[key] !== null && x[key] !== undefined &&
        Number.isFinite(x[key]));
  }

  // What drawGraph draws: the lines, how a value reads, the top of the
  // y-axis, and the stats above the graph.
  function graphSpec(s, pts) {
    if (s.graphPort) {
      // The scale is the lines' own: the peaks inside merged stretches
      // (7 days and beyond) are named above the graph, not drawn.
      const top = pts.reduce((a, p) => Math.max(a, p.rx, p.tx), 0);
      const unit = bitUnit(top);
      const fmt = (v) => bitsText(v, unit);
      const last = pts[pts.length - 1];
      const at = (k) => pts.reduce((a, p) => ((p[k + 'Max'] || p[k]) > (a[k + 'Max'] || a[k]) ? p : a), pts[0]);
      const avg = (k) => {
        let secs = 0, sum = 0;
        for (const p of pts) { const w = p.secs || 1; secs += w; sum += p[k] * w; }
        return secs ? sum / secs : 0;
      };
      // The share of the port's speed; a trickle on a fast port reads
      // "<0.1%", not a misleading 0%.
      const util = (v, p) => {
        if (!(p.speed > 0)) return '';
        const pc = (v / (p.speed * 1e6)) * 100;
        return ' (' + (pc > 0 && pc < 0.1 ? '<0.1' : String(Math.round(pc * 10) / 10)) + '%)';
      };
      return {
        series: PORT_SERIES,
        top: top <= 0 ? unit.div : top * 1.1,
        axis: (v) => groupNum(Math.round((v / unit.div) * 10) / 10),
        axisUnit: unit.name,
        // Two lines, so it fits beside the pointer on a phone.
        readout: (p) => 'Tx ' + fmt(p.tx) + util(p.tx, p) + ' \u00b7 Rx ' + fmt(p.rx) + util(p.rx, p) + '\n' + dateTimeOf(p.t),
        // A gap longer than two and a half readings is a time the app was
        // not reading the port (stopped, or the link was down): no line.
        gap: (a, b) => b.t - a.t > 2.5 * (b.secs || 300) * 1000,
        stats: [
          ['Now', 'Tx ' + fmt(last.tx) + util(last.tx, last) + ' \u00b7 Rx ' + fmt(last.rx) + util(last.rx, last)],
          ['Tx peak', fmt(at('tx').txMax || at('tx').tx) + '  at ' + dateTimeOf(at('tx').t)],
          ['Rx peak', fmt(at('rx').rxMax || at('rx').rx) + '  at ' + dateTimeOf(at('rx').t)],
          ['Average', 'Tx ' + fmt(avg('tx')) + ' \u00b7 Rx ' + fmt(avg('rx'))]
        ]
      };
    }
    const key = s.graphMetric;
    const meta = METRICS[key] || {};
    const values = pts.map((p) => p[key]);
    const min = Math.min.apply(null, values);
    const max = Math.max.apply(null, values);
    const avg = values.reduce((a, b) => a + b, 0) / values.length;
    const peak = pts[values.indexOf(max)];
    const unit = meta.unit || '';
    return {
      series: [{ key: key, label: meta.label, colour: meta.colour || 'var(--green)' }],
      // A y-axis that starts at zero tells the truth about proportion; one
      // that starts at the minimum shows detail. Utilisation gets zero,
      // because "40% versus 45%" should not look like a doubling.
      top: meta.max ? meta.max : (max <= 0 ? 1 : max * 1.1),
      axis: (v) => groupNum(Math.round(v)),
      readout: (p) => groupNum(p[key]) + ' ' + unit + '   \u00b7   ' + dateTimeOf(p.t),
      gap: () => false,
      stats: [
        ['Now', groupNum(values[values.length - 1]) + ' ' + unit],
        ['Peak', groupNum(max) + ' ' + unit + '  at ' + dateTimeOf(peak.t)],
        ['Average', groupNum(Math.round(avg * 10) / 10) + ' ' + unit],
        ['Lowest', groupNum(min) + ' ' + unit]
      ]
    };
  }

  function drawGraph(s) {
    const host = s.graphBody;
    if (!host) return;
    clear(host);
    const pts = graphSamples(s);

    if (pts.length < 2) {
      let msg = pts.length
        ? 'Only one reading so far in this range \u2014 a line needs two.'
        : 'Nothing recorded in this range yet.';
      if (s.graphPort && !s.graphPort.samples) msg = 'Reading\u2026';
      else if (s.graphPort && s.graphPort.error) msg = 'Could not read this interface\u2019s history: ' + s.graphPort.error;
      else if (s.graphPort && !pts.length) {
        msg = 'No traffic recorded for this interface in this range yet. The app records each interface with a link at every full read of the switch.';
      }
      host.appendChild(el('div', 'empty-state', msg));
      s.graphStatus.textContent = '';
      return;
    }

    const spec = graphSpec(s, pts);
    const stats = el('div', 'graph-stats');
    for (const [label, value] of spec.stats) {
      const span = el('span', '', label);
      span.appendChild(el('b', '', value));
      stats.appendChild(span);
    }
    if (spec.series.length > 1) {
      // Which line is which, in the lines' own colours.
      for (const ser of spec.series) {
        const key = el('span', 'graph-key', '');
        const sw = el('i', 'graph-swatch', '');
        sw.style.background = ser.colour;
        key.appendChild(sw);
        key.appendChild(document.createTextNode(ser.label));
        stats.appendChild(key);
      }
    }
    host.appendChild(stats);

    // Room above the plot for the axis's unit when it has one (b/s, Mb/s).
    const W = 1000, H = 420, L = 62, R = 18, T = spec.axisUnit ? 32 : 16, B = 34;
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 ' + W + ' ' + H);
    svg.setAttribute('preserveAspectRatio', 'none');

    const t0 = pts[0].t, t1 = pts[pts.length - 1].t;
    const tspan = (t1 - t0) || 1;
    const top = spec.top;
    const bottom = 0;
    const x = (t) => L + ((t - t0) / tspan) * (W - L - R);
    const y = (v) => T + (1 - (v - bottom) / ((top - bottom) || 1)) * (H - T - B);

    const line = (x1, y1, x2, y2, cls) => {
      const el2 = document.createElementNS('http://www.w3.org/2000/svg', 'line');
      el2.setAttribute('x1', x1); el2.setAttribute('y1', y1);
      el2.setAttribute('x2', x2); el2.setAttribute('y2', y2);
      el2.setAttribute('class', cls);
      svg.appendChild(el2);
    };
    const text = (tx, ty, str, anchor) => {
      const el2 = document.createElementNS('http://www.w3.org/2000/svg', 'text');
      el2.setAttribute('x', tx); el2.setAttribute('y', ty);
      el2.setAttribute('class', 'graph-tick');
      if (anchor) el2.setAttribute('text-anchor', anchor);
      el2.textContent = str;
      svg.appendChild(el2);
    };

    for (let i = 0; i <= 4; i++) {
      const v = bottom + ((top - bottom) * i) / 4;
      const yy = y(v);
      line(L, yy, W - R, yy, 'graph-grid');
      text(L - 8, yy + 3, spec.axis(v), 'end');
    }
    if (spec.axisUnit) text(L - 8, T - 14, spec.axisUnit, 'end');
    line(L, T, L, H - B, 'graph-axis');
    line(L, H - B, W - R, H - B, 'graph-axis');

    // Time labels: a date when the range spans days, a clock when it does
    // not -- "14:05" on a week-long graph is meaningless.
    const spansDays = tspan > 36 * 60 * 60 * 1000;
    for (let i = 0; i <= 4; i++) {
      const t = t0 + (tspan * i) / 4;
      const d = new Date(t);
      text(x(t), H - B + 16,
        spansDays ? d.toLocaleDateString([], { day: 'numeric', month: 'short' })
          : timeOf(d),
        i === 0 ? 'start' : (i === 4 ? 'end' : 'middle'));
    }

    // Runs of readings with no gap between them: a line is drawn through
    // each run, never across a gap.
    const runs = [];
    for (let i = 0; i < pts.length; i++) {
      if (!i || spec.gap(pts[i - 1], pts[i])) runs.push([]);
      runs[runs.length - 1].push(pts[i]);
    }
    const dense = pts.length > 400;
    for (const ser of spec.series) {
      for (const run of runs) {
        const d = run.map((p, i) => (i ? 'L' : 'M') + x(p.t).toFixed(1) + ' ' + y(p[ser.key]).toFixed(1)).join(' ');
        if (spec.series.length === 1 && run.length > 1) {
          const area = document.createElementNS('http://www.w3.org/2000/svg', 'path');
          area.setAttribute('d', d + ' L' + x(run[run.length - 1].t).toFixed(1) + ' ' + y(bottom) +
            ' L' + x(run[0].t).toFixed(1) + ' ' + y(bottom) + ' Z');
          area.setAttribute('class', 'graph-area');
          area.setAttribute('fill', ser.colour);
          svg.appendChild(area);
        }
        const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
        path.setAttribute('d', d);
        path.setAttribute('class', 'graph-line');
        path.setAttribute('stroke', ser.colour);
        svg.appendChild(path);
      }

      /**
       * Every reading is a point. Above a few hundred they would merge into
       * a band and hide the line they belong to, so past that they are drawn
       * smaller and fainter -- still every reading, just not shouting. The
       * hover works on all of them either way.
       */
      const dots = document.createElementNS('http://www.w3.org/2000/svg', 'g');
      for (const point of pts) {
        const c = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
        c.setAttribute('cx', x(point.t).toFixed(1));
        c.setAttribute('cy', y(point[ser.key]).toFixed(1));
        c.setAttribute('r', dense ? 1 : 2.4);
        c.setAttribute('fill', ser.colour);
        c.setAttribute('opacity', dense ? 0.45 : 0.9);
        dots.appendChild(c);
      }
      svg.appendChild(dots);
    }

    // The reading under the pointer, spelled out. A crosshair rather than
    // a hit target per point: at one-pixel spacing you cannot aim at a
    // dot, but you can always aim at a moment in time.
    const marker = document.createElementNS('http://www.w3.org/2000/svg', 'g');
    marker.setAttribute('visibility', 'hidden');
    const vline = document.createElementNS('http://www.w3.org/2000/svg', 'line');
    vline.setAttribute('class', 'graph-grid');
    vline.setAttribute('y1', T); vline.setAttribute('y2', H - B);
    marker.appendChild(vline);
    const rings = spec.series.map((ser) => {
      const ring = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
      // Small enough to point at the reading rather than cover it.
      ring.setAttribute('r', 2.8);
      ring.setAttribute('fill', 'var(--bg)');
      ring.setAttribute('stroke', ser.colour);
      ring.setAttribute('stroke-width', 1.4);
      marker.appendChild(ring);
      return ring;
    });
    svg.appendChild(marker);

    const readout = el('div', 'graph-readout');
    readout.style.whiteSpace = 'pre';
    readout.style.visibility = 'hidden';
    host.appendChild(readout);

    const nearest = (time) => {
      // Binary search: at 25,000 points a linear scan on every mouse move
      // is enough to make the pointer feel sticky.
      let lo = 0, hi = pts.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (pts[mid].t < time) lo = mid + 1; else hi = mid;
      }
      const before = pts[Math.max(0, lo - 1)];
      return Math.abs(before.t - time) < Math.abs(pts[lo].t - time) ? before : pts[lo];
    };

    svg.addEventListener('mousemove', (e) => {
      const box = svg.getBoundingClientRect();
      const px = ((e.clientX - box.left) / box.width) * W;
      if (px < L || px > W - R) { marker.setAttribute('visibility', 'hidden'); readout.style.visibility = 'hidden'; return; }
      const t = t0 + ((px - L) / (W - L - R)) * tspan;
      const point = nearest(t);
      const cx = x(point.t);
      vline.setAttribute('x1', cx); vline.setAttribute('x2', cx);
      spec.series.forEach((ser, i) => {
        rings[i].setAttribute('cx', cx); rings[i].setAttribute('cy', y(point[ser.key]));
      });
      marker.setAttribute('visibility', 'visible');
      readout.textContent = spec.readout(point);
      readout.style.visibility = 'visible';
      // Beside the cursor rather than parked at the bottom: a reading you
      // have to go and look for is a reading you read less often.
      const hostBox = host.getBoundingClientRect();
      let lx = e.clientX - hostBox.left + 14;
      let ly = e.clientY - hostBox.top + 16;
      if (lx + readout.offsetWidth > hostBox.width - 6) {
        lx = e.clientX - hostBox.left - readout.offsetWidth - 14;
      }
      if (ly + readout.offsetHeight > hostBox.height - 6) {
        ly = e.clientY - hostBox.top - readout.offsetHeight - 14;
      }
      readout.style.left = Math.max(0, lx) + 'px';
      readout.style.top = Math.max(0, ly) + 'px';
    });
    svg.addEventListener('mouseleave', () => {
      marker.setAttribute('visibility', 'hidden');
      readout.style.visibility = 'hidden';
    });

    host.appendChild(svg);
    s.graphStatus.textContent = nOf(pts.length.toLocaleString(), 'reading') + ' \u00b7 ' +
      dateTimeOf(t0) + ' to ' + dateTimeOf(t1);
  }
