  // =================================================================
  // 16-flash-capture.js: Flash files and packet capture (OPC) panels.
  // =================================================================

  // Both are keyed panels with their own loader (standard B1 family b2), like
  // SNMP configuration: the rows come from a server endpoint read on demand
  // (/api/flash/list, /api/opc/list), not from the health walk. The paint
  // follows B2: scaffolding on a full paint, mountInto tables with stable
  // keys, counts in stable nodes, and a load or a write reconciles in place.
  //
  // s._flash = { data, fetchedAt, loading, highlight }
  // s._capture = { data, fetchedAt, loading }
  // data is the endpoint's reply; data.error is set when it failed.

  // POST to the local server; resolves its reply, or { ok:false, error }.
  async function sidePost(url, payload) {
    try {
      const { body } = await apiPost(url, payload);
      return body || { ok: false, error: 'no reply from the local server' };
    } catch (e) { return { ok: false, error: 'lost contact with the local server: ' + e.message }; }
  }

  // Modules painted as a part of another panel (paintParts): module key ->
  // the panel that shows it. Their loaders reconcile that panel, and its
  // Refresh re-runs their loaders too (refreshPanel).
  const PART_OF = { ipv6: 'routing' };
  // Panels that draw from another panel's reader: panel key -> the reader's
  // keys. Multicast snooping sits with VLANs but is read with security;
  // Every port shows a column or two from each per-port reader.
  const SHARES_READER = { multicast: ['security'], vlans: ['portfeatures'], stpports: ['stpsettings'], qosports: ['qos'], trustports: ['portfeatures', 'security'], dos: ['security'], reboot: ['maint'], everyport: ['portfeatures', 'stpsettings', 'security', 'qos'], mirror: ['portfeatures'], rmon: ['monitor'], sflow: ['monitor'], swlog: ['logs'], logset: ['logs'], logservers: ['logs'], restarts: ['logs', 'flash'], signins: ['logs', 'access'], conns: ['logs'], qdrops: ['watch'], stormdrops: ['watch'], tcam: ['watch'], poedetail: ['portfeatures'], poemain: ['phonepower'], medpolicy: ['phonepower'], nbchecks: ['neighbours'], acldenies: ['watch'], fhspol: ['fhs'], fhsattvlan: ['fhs'], fhsattport: ['fhs'], fhsbind: ['fhs'], fhsstatus: ['fhs'], fhsstats: ['fhs'], ifstats: ['stats'], etherlike: ['stats'], gvrpstats: ['stats'], eapstats: ['stats'], rmonstats: ['stats'], sflowstats: ['stats'], bufstats: ['capture'], singlepol: ['stats', 'qos'], aggpol: ['stats', 'qos'], sysset: ['admin'], consoleset: ['admin'], timerange: ['admin'], recurring: ['admin'], macaging: ['mactables'], macreserved: ['mactables'], cdpif: ['cdpsettings'], cdplocal: ['cdpsettings'], cdpstats: ['cdpsettings'], sptprops: ['smartport'], spttypes: ['smartport'], sptif: ['smartport'], mstpprops: ['stpsettings'], mstpinst: ['stpsettings'], mstpif: ['stpsettings'], mstpvlan: ['stpsettings'], bluetooth: ['adminextras'], cbd: ['adminextras'], bonjour: ['adminextras'], hwres: ['hardware'], healthpower: ['hardware'], asvgen: ['asv'], asvif: ['asv'], qosbw: ['qos'], qosqshape: ['qos'], snmpfilter: ['snmpfilters'], ripprops: ['iprouting'], ripset: ['iprouting'], ripstats: ['iprouting'], rippeers: ['iprouting'], stdacl: ['iprouting'], stdaclsrc: ['iprouting'], arpproxy: ['iprouting'], arpset: ['iprouting'], routemaps: ['iprouting'], rmbind: ['iprouting'], pbroutes: ['iprouting'], ipdtmap: ['iprouting'], ipdtset: ['iprouting'], dhcpsprops: ['dhcpserver'], dhcpspools: ['dhcpserver'], dhcpsexcl: ['dhcpserver'], dhcpshosts: ['dhcpserver'], dhcpsopts: ['dhcpserver'], dhcpsbind: ['dhcpserver'], opt82: ['dhcpserver'], udprelay: ['dhcpserver'] };

  // Health-data panels that also draw a section from a reader: panel key ->
  // the reader's keys. Hardware shows the SFP modules from the watch reader
  // and the firmware images from the maint reader;
  // Events lists the switch's own log from the logs reader.
  // The panel repaints when that reader lands, and its Refresh re-reads the
  // reader as well as its own tables (refreshPanel).
  const ALSO_READS = { hardware: ['watch', 'maint'], events: ['logs'], security: ['dhcp'], access: ['system'], routing: ['ipv6'], aaa: ['ipv6'], portfeatures: ['vlanmore'], logservers: ['ipv6'], snmpcfg: ['ipv6'] };

  // Reconcile a b2 panel after its loader or a write, or repaint it when the
  // pass is structural. Does nothing when the panel is closed or collapsed.
  function sideRepaint(s, key) {
    for (const [other, readers] of Object.entries(SHARES_READER)) if (readers.includes(key)) sideRepaintOne(s, other);
    for (const [other, readers] of Object.entries(ALSO_READS)) if (readers.includes(key)) sideRepaintOne(s, other);
    sideRepaintOne(s, key);
  }
  function sideRepaintOne(s, key) {
    const host = PART_OF[key] || key;
    const p = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === host);
    if (!p || !p._body || p.collapsed || p._body.isConnected === false) return;
    if (!reconcilePanelInPlace(s, p)) repaintPanel(s, host);
  }
  // Load once per visit: on open, unless a load is running or ran in the last
  // 30 s. `st` is the panel's state object, `load` its loader.
  function sideEnsure(s, st, load) {
    if (!s.target || !st) return;
    if (st.data && st.collected) return;            // the snapshot carries it (adoptCollectedModules)
    if (st.loading || Date.now() - (st.fetchedAt || 0) < 30000) return;
    load(s);
  }
  // The settings panels whose data is a server-side reader (B1 family b2):
  // panel key -> its state on the session, its status endpoint, the field it
  // rides on a collection (adoptCollectedModules) and the words its errors
  // use. One loader, one write path and one "wait for the data" helper serve
  // them all (standard §B8).
  const SERVER_PANELS = {
    maint: { state: '_maint', url: '/api/maint/status', collected: 'maint', words: 'reboot and firmware settings' },
    system: { state: '_system', url: '/api/system/status', collected: 'system', words: 'system settings' },
    portfeatures: { state: '_ports', url: '/api/ports/status', collected: 'ports', words: 'port feature settings' },
    stpsettings: { state: '_stpSet', url: '/api/stp/status', collected: 'stp', words: 'spanning tree settings' },
    security: { state: '_secSet', url: '/api/security/status', collected: 'security', words: 'switching security settings' },
    ipv6: { state: '_v6Set', url: '/api/ipv6/status', collected: 'ipv6', words: 'IPv6 settings' },
    qos: { state: '_qosSet', url: '/api/qos/status', collected: 'qos', words: 'QoS settings' },
    dhcp: { state: '_dhcpSet', url: '/api/dhcp/status', collected: 'dhcp', words: 'DHCP settings' },
    // IPv6 First Hop Security; its policies, bindings and statistics cards draw from it too.
    fhs: { state: '_fhs', url: '/api/fhs/status', collected: 'fhs', words: 'IPv6 first hop security settings' },
    // No panel of its own: RMON and sFlow both draw from it (SHARES_READER).
    monitor: { state: '_mon', url: '/api/monitor/status', collected: 'monitor', words: 'RMON and sFlow settings' },
    // No panel of its own: Switch log and Failed sign-ins draw from it.
    logs: { state: '_logs', url: '/api/logs/status', collected: 'logs', words: 'the switch\u2019s log' },
    // No panel of its own: the Drops and hardware cards, and Hardware's SFP modules, draw from it.
    watch: { state: '_watch', url: '/api/watch/status', collected: 'watch', words: 'drops and hardware use' },
    access: { state: '_access', url: '/api/access/status', collected: 'access', words: 'the sign-in settings' },
    // No panel of its own: PoE settings and Network policies for phones draw from it.
    phonepower: { state: '_phonepower', url: '/api/phonepower/status', collected: 'phonepower', words: 'the PoE and phone settings' },
    // No panel of its own: Neighbour checks draws from it.
    neighbours: { state: '_nbr', url: '/api/neighbours/status', collected: 'neighbours', words: 'the neighbour checks' },
    // No panel of its own: the Statistics pages under Watch draw from it (45-statistics.js).
    stats: { state: '_stats', url: '/api/stats/status', collected: 'stats', words: 'the statistics' },
    // No panel of its own: GVRP Settings and the VLAN Groups pages draw from it.
    vlanextras: { state: '_vlx', url: '/api/vlan-extras/status', collected: 'vlanExtras', words: 'the GVRP and VLAN group settings' },
    // No panel of its own: System Settings, Console Settings, Time Range and Recurring Range draw from it.
    admin: { state: '_admin', url: '/api/admin/status', collected: 'admin', words: 'the administration settings' },
    mactables: { state: '_mactables', url: '/api/mac-tables/status', collected: 'mactables', words: 'the MAC address table settings' },
    // No panel of its own: the CDP Interface Settings, Local Information and Statistics pages draw from it.
    cdpsettings: { state: '_cdp', url: '/api/cdp/status', collected: 'cdpsettings', words: 'the CDP settings' },
    vlanmore: { state: '_vlm', url: '/api/vlan-more/status', collected: 'vlanMore', words: 'the private VLAN, multicast TV VLAN and VLAN translation settings' },
    mcastgroups: { state: '_mcg', url: '/api/mcast-groups/status', collected: 'mcastGroups', words: 'the static multicast groups' },
    // No panel of its own: Bluetooth Settings, Cisco Business Dashboard Settings and Discovery - Bonjour draw from it.
    adminextras: { state: '_adminx', url: '/api/admin-extras/status', collected: 'adminExtras', words: 'the Bluetooth, Dashboard and Bonjour settings' },
    // No panel of its own: Hardware Resources and Health and Power draw from it (45-hardware.js).
    hardware: { state: '_hw', url: '/api/hardware/status', collected: 'hardware', words: 'the hardware settings' },
    // No panel of its own: the Smartport Properties, Smartport Type Settings and Interface Settings pages draw from it.
    smartport: { state: '_smartport', url: '/api/smartport/status', collected: 'smartport', words: 'the Smartport settings' },
    ipv6cfg: { state: '_v6cfg', url: '/api/ipv6-config/status', collected: 'ipv6cfg', words: 'the IPv6 configuration' },
    // No panel of its own: ASV General Settings and ASV Interface Settings draw from it (49-asv.js).
    asv: { state: '_asv', url: '/api/asv/status', collected: 'asv', words: 'the Auto-Surveillance VLAN settings' },
    // No panel of its own: Notification Filter draws from it (49-snmp-filter.js).
    snmpfilters: { state: '_snmpFilters', url: '/api/snmp/filters', collected: 'snmpfilters', words: 'the notification filters' },
    // Engine ID's reader (49-snmp-engine.js).
    snmpengine: { state: '_snmpEngine', url: '/api/snmp/engine', collected: 'snmpengine', words: 'the engine ID' },
    // No panel of its own: the RIPv2, Access List, ARP Proxy, Policy Based Routing and IPDT pages draw from it.
    iprouting: { state: '_iprt', url: '/api/ip-routing/status', collected: 'iprouting', words: 'the IPv4 routing settings' },
    // No panel of its own: the Multicast pages beside IGMP and MLD Snooping draw from it (49-multicast.js).
    mcastcfg: { state: '_mcast', url: '/api/multicast/status', collected: 'mcastcfg', words: 'the multicast settings' },
    // No panel of its own: the DHCP Server pages, Option 82 Settings and UDP Relay/IP Helper draw from it (49-dhcp-server.js).
    dhcpserver: { state: '_dhcpServer', url: '/api/dhcp-server/status', collected: 'dhcpserver', words: 'the DHCP server settings' },
    advsec: { state: '_advsec', url: '/api/advsec/status', collected: 'advsec', words: 'the advanced security settings' }
  };

  // A settings reader's data for a card drawn from it (SHARES_READER), or
  // null after showing why there is none yet: no SNMP, waiting, an error.
  // The switch log, failed sign-ins and the Drops and hardware cards use it.
  function readerReady(s, body, p, key, what) {
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see ' + what + '.')); return null; }
    const def = SERVER_PANELS[key];
    s[def.state] = s[def.state] || {};
    if (!s._ktReconcile) panelEnsure(s, key);
    const d = s[def.state].data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._rdShape !== shape) { s._ktStructural = true; return null; }
    p._rdShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return null; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read ' + what + ': ' + d.error))); return null; }
    return d;
  }

  // Read a settings panel's status from the server, then reconcile the panel.
  // One read at a time per panel; resolves when it lands.
  function panelLoad(s, key) {
    const def = SERVER_PANELS[key];
    const st = s[def.state] = s[def.state] || {};
    if (st.loading) return st.loading;
    st.fetchedAt = Date.now();
    st.liveAt = Date.now();
    st.loading = sidePost(def.url, { target: s.target })
      .then((b) => { st.data = (b && !b.error) ? b : { error: (b && b.error) || 'no answer' }; })
      .finally(() => { st.loading = null; sideRepaint(s, key); });
    return st.loading;
  }

  // Show the server's re-read of server-side panels after a trap said they
  // changed (trapRefresh, 04-health.js): `modules` by their collected key
  // (e.g. { system: ... }), and the health scalars that read also covered
  // (the Overview's Clock check).
  function modulesApply(s, modules, scalars) {
    for (const [key, def] of Object.entries(SERVER_PANELS)) {
      const d = modules && modules[def.collected];
      if (d === undefined) continue;
      const st = s[def.state] = s[def.state] || {};
      if (st.loading) continue;   // a live read of its own is about to land
      if (d && (d.ok === false || d.error)) continue;   // keep what is shown
      st.data = d;
      st.fetchedAt = Date.now();
      st.liveAt = Date.now();   // a later copy of the same collection does not undo it
      if (s.health) s.health[def.collected] = d;
      sideRepaint(s, key);
    }
    // Flash files keep their own state (flashLoad).
    const fl = modules && modules.flash;
    if (fl && !fl.error && fl.ok !== false) {
      const st = s._flash = s._flash || {};
      if (!st.loading) {
        st.data = fl; st.fetchedAt = Date.now(); st.liveAt = Date.now();
        if (s.health) s.health.flash = fl;
        sideRepaint(s, 'flash');
      }
    }
    if (s.health && scalars && Object.keys(scalars).length) {
      s.health.scalars = Object.assign({}, s.health.scalars, scalars);
      for (const p of s.panels || []) {
        if (p.kind === 'builtin' && p._body && p.key === 'checks') repaintPanel(s, p.key);
      }
    }
  }

  // Writes from one Apply, one after another, through runButtonAction: steps
  // is [[url, payload, name?], ...] (name: the row, where the payload does not
  // say it by ifIndex or VLAN) and the first refusal stops them. When they land
  // the config is marked unsaved and the panel re-reads; onApplied gets the
  // last reply. Every settings write changes the running config, so every one
  // marks it unsaved - except the few in CLEAN_WRITES, which change something
  // the config does not hold (the clock, a counter or log, the dashboard probe's database).
  const CLEAN_WRITES = ['/api/system/clock', '/api/advsec/locked/unlock', '/api/advsec/radius-server/clear', '/api/dashboard/clear-probe'];
  // What went through before a refusal is on the switch, so it marks the
  // config and re-reads the panel all the same. Steps on several ports or
  // VLANs name them in the error (partialText).
  function panelWriteAll(key, btn, s, steps, failLabel, onApplied) {
    const mark = (sent) => { if (sent.some(([url]) => CLEAN_WRITES.indexOf(url) < 0)) markConfigDirty(s); };
    const settle = () => { if (!applyBatch) return panelLoad(s, key); applyBatch.set(key, () => panelLoad(s, key)); return null; };
    return runButtonAction(btn, {
      failLabel,
      run: async () => {
        s.writeBusy = true;
        try {
          let r = { ok: true };
          for (let i = 0; i < steps.length; i++) {
            const [url, payload] = steps[i];
            r = await sidePost(url, Object.assign({ target: s.target }, payload));
            if (r && r.ok) continue;
            if (i) { mark(steps.slice(0, i)); await settle(); }
            return Object.assign({}, r, { ok: false, stopped: i });
          }
          return r;
        } finally { s.writeBusy = false; }
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      failText: (r) => stoppedText(s, steps, r, failLabel),
      onApplied: (r) => { mark(steps); if (onApplied) onApplied(r); },
      settle
    });
  }
  /** The port or VLAN a step writes, in words, or ''. */
  function stepRow(s, p) {
    const ifx = p.ifIndex != null ? p.ifIndex : p.port;
    if (ifx != null) return portNameOf(s, ifx).replace(/^vlan\s*(\d+)$/i, 'VLAN $1');
    return p.vlan != null ? 'VLAN ' + p.vlan : '';
  }
  // The error of steps that stopped at step r.stopped; '' leaves the usual one.
  function stoppedText(s, steps, r, failLabel) {
    const at = r ? r.stopped : null;
    if (at == null || steps.length < 2) return '';
    const why = r.error || 'the switch gave no reason';
    const rows = steps.map(([, p, name]) => name || stepRow(s, p));
    const names = Array.from(new Set(rows));
    if (names.length > 1 && !names.includes('')) return partialText('Changed', names, names.indexOf(rows[at]), why);
    // Several settings of one thing.
    if (names[0] || !at) return '';
    return failLabel + ' failed: ' + why.replace(/[.\s]+$/, '') + '. ' + at + ' of ' + steps.length + ' changes went through.';
  }
  const panelWrite = (key, btn, s, url, payload, failLabel, onApplied) =>
    panelWriteAll(key, btn, s, [[url, payload]], failLabel, onApplied);

  // Load a settings panel once per visit (sideEnsure), on a full paint.
  const panelEnsure = (s, key) => sideEnsure(s, s[SERVER_PANELS[key].state], (x) => panelLoad(x, key));

  // Build a popout tab from a settings panel's data: at once when it is here,
  // else after one read, or say why it could not be read.
  function panelLoaded(s, key, pane, build) {
    const def = SERVER_PANELS[key];
    const ready = () => { const st = s[def.state]; return st && st.data && !st.data.error; };
    if (ready()) { build(); return; }
    pane.appendChild(el('div', 'card-sub', 'Loading ' + def.words + '…'));
    panelLoad(s, key).then(() => {
      clear(pane);
      if (ready()) build();
      else {
        const d = s[def.state].data;
        pane.appendChild(errLine('Could not read ' + def.words + ': ' + ((d && d.error) || 'no answer')));
      }
    });
  }

  // A setting that may not be reported, in words, as a pill cell, and as a select.
  const onOffWord = (v) => (v == null ? 'Not reported' : (v ? 'On' : 'Off'));
  const onOffCell = (v) => ({ pill: v ? 'good' : true, v: onOffWord(v) });
  const onOffSelect = (on, yes, no) => wordsInput([{ label: yes || 'On', value: '1' }, { label: no || 'Off', value: '0' }], on ? '1' : '0');
  /** A box in a form with the page's own range and default after it. */
  const numberHint = (box, text) => { const w = el('span', 'num-hint'); w.appendChild(box); w.appendChild(el('span', 'set-hint', text)); return w; };

  const fmtFlashSize = (n) => {
    const v = Number(n); if (!Number.isFinite(v)) return String(n);
    if (v >= 1048576) return (v / 1048576).toFixed(1) + ' MB';
    if (v >= 1024) return (v / 1024).toFixed(1) + ' KB';
    return v + ' B';
  };
  const bareFlashName = (n) => String(n || '').replace(/^(flash|usb):(\/\/)?/i, '');

  // ---- Flash files ----
  // Lists the switch's flash; any file can be downloaded (TFTP to this app,
  // then to the browser) and a writable one deleted (rlFileRowStatus destroy).
  // Delete is not offered for directories or files the switch marks read-only.
  // Drive picks whose files show, as File Directory's own Drive does: flash,
  // or the USB drive in the switch (its files are not offered for download).

  // Read the listing and reconcile. highlight (a file name) flashes that row
  // once, so a capture exported from the Packet capture panel is easy to spot.
  function flashLoad(s, highlight) {
    s._flash = s._flash || {};
    const st = s._flash;
    if (highlight) st.highlight = bareFlashName(highlight);
    if (st.loading) return st.loading;
    st.fetchedAt = Date.now();
    st.liveAt = Date.now();
    st.loading = sidePost('/api/flash/list', { target: s.target })
      .then((b) => { st.data = (b && !b.error) ? b : { error: (b && b.error) || 'no answer' }; })
      .finally(() => { st.loading = null; sideRepaint(s, 'flash'); });
    return st.loading;
  }

  // Copy a file on flash to this app (/api/opc/fetch-flash, a TFTP copy).
  // Resolves { ok, bytes (Uint8Array), error }.
  async function flashFetch(s, fileName) {
    s.writeBusy = true;
    try {
      const b = await sidePost('/api/opc/fetch-flash', { target: s.target, flashFileName: fileName });
      if (!(b && b.ok && typeof b.fileBase64 === 'string')) return { ok: false, error: (b && b.error) || 'the switch gave no reason' };
      const raw = atob(b.fileBase64);
      const bytes = new Uint8Array(raw.length);
      for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
      return { ok: true, bytes };
    } finally { s.writeBusy = false; }
  }

  // Copy a flash file to the browser as a download. Resolves { ok, error }.
  async function flashDownload(s, fileName) {
    const r = await flashFetch(s, fileName);
    if (!r.ok) return r;
    const url = URL.createObjectURL(new Blob([r.bytes], { type: 'application/octet-stream' }));
    const a = document.createElement('a');
    a.href = url; a.download = bareFlashName(fileName);
    document.body.appendChild(a); a.click(); document.body.removeChild(a); URL.revokeObjectURL(url);
    return { ok: true };
  }

  function paintFlashPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to browse flash.')); return; }
    s._flash = s._flash || {};
    if (!s._ktReconcile) sideEnsure(s, s._flash, flashLoad);
    const d = s._flash.data;
    // The shape: waiting, an error, no files, or the table.
    const usb = s._flash.drive === 'usb';
    const files = d && !d.error ? (d.files || []).filter((f) => (f.drive === 'usb') === usb) : [];
    const space = d && (usb ? d.usb : d.flash);
    const shape = !d ? 'wait' : (d.error ? 'error' : (usb ? 'usb:' : 'flash:') + (usb && !space ? 'none' : (files.length ? 'files' : 'empty')));
    if (s._ktReconcile && p._flashShape !== shape) { s._ktStructural = true; return; }
    p._flashShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not list flash: ' + d.error))); return; }

    if (!s._ktReconcile) {
      const pick = choicePick([{ label: 'Flash', value: 'flash' }, { label: 'USB', value: 'usb' }], usb ? 'usb' : 'flash', 'Drive');
      pick.onChange((v) => { s._flash.drive = v; repaintPanel(s, 'flash'); });
      p._flashDrive = pick.node;
    }
    const rows = [];
    // File Directory's Auto Mirror Configuration.
    if (d.autoMirror != null) {
      const on = !!d.autoMirror;
      rows.push(settingRow('mirror', 'Auto mirror configuration', toggleCell(on, (btn) => runButtonAction(btn, {
          failLabel: on ? 'Turn off auto mirror' : 'Turn on auto mirror',
          run: async () => { s.writeBusy = true; try { return await sidePost('/api/flash/auto-mirror', { target: s.target, on: !on }); } finally { s.writeBusy = false; } },
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => markConfigDirty(s),
          settle: () => flashLoad(s)
        }), { label: 'Auto mirror configuration' })));
    }
    if (shape !== 'usb:none') rows.push(settingRow('free', 'Free space', { v: space && space.free != null ? fmtKB(space.free) + ' of ' + fmtKB(space.total) : 'Not reported' }));
    rows.push(settingRow('drive', 'Drive', { cellNode: p._flashDrive, sig: 'drive' }));
    mountSettings(body, s, p, 'flash:settings', rows);
    if (shape === 'usb:none') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No USB drive is connected.')); return; }
    if (!files.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No files found.')); return; }

    const hl = s._flash.highlight; s._flash.highlight = null;
    mountInto(body, s, p, 'flash:files', ['File name', 'Permissions', 'Size', 'Last modified', 'Full path', ''], files.map((f) => {
      const permKnown = f.permByte !== undefined && f.permByte !== null;
      const deletable = !f.isDir && !(permKnown && f.writable === false);
      const btns = [];
      if (!f.isDir && !usb) {
        btns.push(actBtn('Download', (e) => runButtonAction(e.currentTarget, {
          failLabel: 'Download', spinLabel: 'Fetching\u2026',
          run: () => flashDownload(s, f.name),
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason'
        }), 'primary', 'Download this file'));
      }
      if (deletable) {
        btns.push(actBtnConfirm('Delete', (e) => runButtonAction(e.currentTarget, {
          failLabel: 'Delete',
          run: async () => { s.writeBusy = true; try { return await sidePost('/api/flash/delete', { target: s.target, fileName: f.name }); } finally { s.writeBusy = false; } },
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason',
          settle: () => flashLoad(s)
        }), 'danger', 'Delete this file'));
      }
      const actCell = actGroup(btns);
      if (f.isDir) actCell.appendChild(el('span', 'pill idle', 'Folder'));
      else if (!deletable) actCell.appendChild(el('span', 'pill idle', 'Read-only'));
      return { key: 'file:' + f.name, cells: [
        { v: bareFlashName(f.name) + (f.isDir ? '/' : ''), mono: true, _flash: !!hl && bareFlashName(f.name) === hl },
        { v: !permKnown ? '' : (['Read', 'Write', 'Execute'].filter((w, i) => f.permByte & (1 << i)).join(', ') || 'None') },
        { v: f.isDir ? '\u2014' : (f.size !== undefined ? fmtFlashSize(f.size) : '\u2014') },
        { v: [f.date, f.time].filter(Boolean).join(' ') }, { v: bareFlashName(f.fullName), mono: true },
        { cellNode: actCell, sig: (f.isDir ? 'd' : 'f') + (deletable ? 'w' : 'r') }] };
    }));
  }

  // ---- Packet capture ----
  // Lists the captures on the switch, each with Start/Stop, Export, Clear and
  // Delete. + New capture, or a capture's name, opens the settings in the
  // standard pop-out. While any capture is running the list re-reads every
  // 15 s, so its packet counts move without a refresh.

  function captureLoad(s) {
    s._capture = s._capture || {};
    const st = s._capture;
    if (st.loading) return st.loading;
    st.fetchedAt = Date.now();
    st.liveAt = Date.now();
    st.loading = sidePost('/api/opc/list', { target: s.target })
      .then((b) => {
        st.data = (b && !b.error) ? b : { error: (b && b.error) || 'no answer' };
        st.anyActive = !st.data.error && (st.data.captures || []).some((c) => c.stateText === 'active');
      })
      .finally(() => { st.loading = null; sideRepaint(s, 'capture'); captureTimer(s); });
    return st.loading;
  }

  // The 15 s poll runs only while a capture is active and the panel is open,
  // and skips a tick while a write is running. A capture's state does not
  // change second to second, and each read walks the capture table.
  function captureTimer(s) {
    const st = s._capture || {};
    const p = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === 'capture');
    const open = p && p._body && !p.collapsed && document.body.contains(p._body);
    if (st.anyActive && open) {
      if (!s._captureStatsTimer) {
        s._captureStatsTimer = setInterval(() => {
          if (!s.writeBusy && !(s._capture && s._capture.loading)) captureLoad(s);
        }, 15000);
      }
    } else if (s._captureStatsTimer) { clearInterval(s._captureStatsTimer); s._captureStatsTimer = null; }
  }

  // One capture action (start, stop, clear, delete, configure). Resolves
  // { ok, error, body } for runButtonAction.
  async function captureWrite(s, url, payload) {
    s.writeBusy = true;
    try {
      const b = await sidePost(url, Object.assign({ target: s.target }, payload));
      return { ok: !!(b && b.ok), error: (b && b.error) || 'the switch gave no reason', body: b };
    } finally { s.writeBusy = false; }
  }

  // Export a stopped, non-empty capture: copy it to a flash .pcap through the
  // rlCopyTable engine (sourceFileType=pcap -> capture://), the proven
  // non-crashing path, then download that file. The button spins through both
  // and says Done only once the file has downloaded.
  function captureExport(s, btn, name) {
    let copy = null;
    return runButtonAction(btn, {
      failLabel: 'Export',
      run: () => apiPost('/api/copy/capture-to-flash', { target: s.target, name, confirm: true })
        .then((res) => { copy = res.body; return res; }),
      // Success means the copy to flash finished (the server waits for it).
      ok: (res) => res && res.ok && res.body && res.body.ok && res.body.flashFileName,
      error: (res) => {
        const b = res && res.body;
        if (b && b.finished === false && !b.failed) {
          // Still being written (a capture larger than the server waits for):
          // show it in Flash files so it can be fetched once it finishes.
          if (b.flashFileName) flashLoad(s, b.flashFileName);
          return 'still writing to flash - it will appear under Maintenance, Files on flash, shortly; download it from there once it finishes';
        }
        return (b && b.error) || 'the switch gave no reason';
      },
      settle: () => {
        const fn = copy && copy.flashFileName;
        if (!fn) return Promise.resolve();
        flashLoad(s, fn);
        return flashDownload(s, fn).then((r) => { if (!r.ok) throw new Error('download from flash failed: ' + r.error); });
      }
    }).catch(() => { /* the helper has shown the failure */ });
  }

  function paintCapturePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to use packet capture.')); return; }
    s._capture = s._capture || {};
    if (!s._ktReconcile) { sideEnsure(s, s._capture, captureLoad); captureTimer(s); }
    const d = s._capture.data;
    const caps = (d && !d.error && d.captures) || [];
    const shape = !d ? 'wait' : (d.error ? 'error' : (caps.length ? 'list' : 'empty'));
    if (s._ktReconcile && p._capShape !== shape) { s._ktStructural = true; return; }
    p._capShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); return; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not list captures: ' + d.error))); return; }

    // Design v3: + New capture in the card's header.
    if (!s._ktReconcile) body.appendChild(subHead('Capture Point Settings Table', '', [headBtn('+ Add capture point', () => openCaptureForm(s, null), 'Set up a capture on the switch')]).node);
    const crashExport = () => {
      if (!s._ktReconcile) body.appendChild(subHead('Buffer File Operation', '').node);
      // Where a capture goes when the switch crashes (Onboard Packet Capture's
      // crash export).
      if (d.crashExport != null) {
        mountSettings(body, s, p, 'capture:crash', [settingRow('crash', 'Crash capture destination', { cellNode: choiceSet([{ label: 'Flash', value: 'flash' }, { label: 'USB', value: 'usb' }], d.crashExport, (v, btn) => runButtonAction(btn, {
            failLabel: 'Set the crash export destination',
            run: async () => { s.writeBusy = true; try { return await sidePost('/api/opc/crash-export', { target: s.target, destination: v }); } finally { s.writeBusy = false; } },
            ok: (r) => r && r.ok,
            error: (r) => (r && r.error) || 'the switch gave no reason',
            onApplied: () => markConfigDirty(s),
            settle: () => captureLoad(s)
          }), 'Crash capture destination'), sig: 'crash:' + d.crashExport })]);
      }
      if (s._ktReconcile) return;
      body.appendChild(subHead('Export Capture').node);
      const ready = caps.filter((c) => c.stateText !== 'active' && Number(c.packets) > 0);
      if (!ready.length) { body.appendChild(el('div', 'card-sub', 'No capture has packets to export.')); return; }
      const which = selectInput(ready.map((c) => ({ label: c.name, value: c.name })), ready[0].name); which.setAttribute('aria-label', 'Capture point name');
      const ctl = el('span', 'set-ctl');
      ctl.appendChild(which); ctl.appendChild(headBtn('Export', (e) => captureExport(s, e.currentTarget, which.value), 'Export the capture and download it'));
      mountSettings(body, s, p, 'capture:export', [settingRow('export', 'Capture point name', { cellNode: ctl, sig: 'x' })]);
    };
    if (shape === 'empty') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No capture is set up.')); crashExport(); return; }

    // Every action spins until the list has been re-read (B6).
    const act = (label, url, payload) => (e) => runButtonAction(e.currentTarget, {
      failLabel: label,
      run: () => captureWrite(s, url, payload),
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      settle: () => captureLoad(s)
    });
    mountInto(body, s, p, 'capture:list', ['Name', 'Interface', 'Capture direction', 'Buffer mode', 'Buffer size (MB)', 'Filter', 'State', 'Packets', 'Dropped', 'Buffer used', 'Packets/s', ''], caps.map((cap) => {
      const nm = cap.name;
      const active = cap.stateText === 'active';
      const empty = (Number(cap.packets) || 0) <= 0;
      const btns = [actBtn('Edit', () => openCaptureForm(s, nm), null, 'Change this capture point'), active
        ? actBtn('Stop', act('Stop', '/api/opc/action', { name: nm, action: 'stop' }), '', 'Stop capturing')
        : actBtn('Start', act('Start', '/api/opc/action', { name: nm, action: 'start' }), '', 'Start capturing')];
      const exp = actBtn('Export', (e) => captureExport(s, e.currentTarget, nm), '', 'Export to a flash .pcap and download it');
      // Clear empties the buffer so the same capture can run again without
      // being deleted and recreated; it needs a stopped capture with packets.
      const clr = actBtnConfirm('Clear', act('Clear', '/api/opc/action', { name: nm, action: 'clear' }), '', 'Empty the capture buffer so you can capture again (keeps the capture configured)');
      if (active || empty) {
        exp.disabled = true; clr.disabled = true;
        exp.title = active ? 'Stop the capture before exporting.' : 'Nothing to export yet \u2014 this capture has no packets.';
        clr.title = active ? 'Stop the capture before clearing.' : 'Nothing to clear \u2014 this capture has no packets.';
      }
      btns.push(exp, clr, actBtnConfirm('Delete', act('Delete', '/api/opc/delete', { name: nm }), 'danger', 'Delete this capture'));
      return { key: 'cap:' + nm, cells: [
        { v: nm, mono: true },
        { v: opcIfName(s, cap.ifIndex) }, { v: sentenceCase(cap.direction || '') },
        { v: sentenceCase(cap.bufferTypeText || '') }, { v: Number(cap.bufferSize) ? String(cap.bufferSize) : '', mono: true },
        { v: cap.filterText === 'acl' ? 'ACL ' + (cap.aclName || '') : sentenceCase(cap.filterText || '') },
        { pill: active ? 'good' : 'idle', v: sentenceCase(cap.stateText || '') },
        { v: cap.packets === undefined ? '' : String(cap.packets) },
        { v: cap.dropped === undefined ? '' : String(cap.dropped) },
        { v: cap.bufferUsed === undefined ? '' : String(cap.bufferUsed) },
        { v: cap.pps === undefined ? '' : String(cap.pps) },
        { cellNode: actGroup(btns), sig: (active ? 'a' : 's') + (empty ? 'e' : 'p') }] };
    }));
    crashExport();
  }

  const opcIfName = (s, ifx) => (ifx == null ? '' : (ifx === 2147483646 ? 'Control Plane (CPU)' : portNameOf(s, ifx)));

  // New or existing capture settings in the standard pop-out (A5): one tap to
  // apply (B8), the failure as a red line under the button, Esc closes.
  function openCaptureForm(s, name) {
    const caps = (s._capture && s._capture.data && s._capture.data.captures) || [];
    const cap = name ? caps.find((c) => c.name === name) : null;
    if (name && !cap) return;
    openTabbedPopout(s, cap ? 'Capture \u00b7 ' + cap.name : 'Add capture point', [{ label: 'Settings', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('Capture');
      sec.body.classList.add('acl-stack');
      const nameIn = textInput(cap ? cap.name : (s.captureName || 'capture1')); nameIn.maxLength = 32;
      if (cap) nameIn.disabled = true;
      sec.body.appendChild(field('Capture point name', nameIn));
      const bufSel = wordsInput(['linear', 'circular'].map((v) => ({ label: sentenceCase(v), value: v })), (cap && cap.bufferTypeText) || 'linear');
      sec.body.appendChild(field('Buffer mode', bufSel));
      const num = (v, ph) => { const i = el('input'); i.type = 'number'; i.min = '0'; i.placeholder = ph; if (Number(v) > 0) i.value = String(v); return i; };
      const sizeIn = numberBox(cap && Number(cap.bufferSize) ? cap.bufferSize : 5, 1, 20, 'Buffer size (MB)');
      sec.body.appendChild(field('Buffer size (MB)', numberHint(sizeIn, '(Range: 1 - 20, Default: 5)')));
      sec.body.appendChild(field('Interface', el('span', '', opcIfName(s, cap && cap.ifIndex != null ? cap.ifIndex : 2147483646))));
      const dirSel = wordsInput(['both', 'in', 'out'].map((v) => ({ label: sentenceCase(v), value: v })), (cap && cap.direction) || 'both');
      sec.body.appendChild(field('Capture direction', dirSel));
      const filterSel = wordsInput([{ label: 'Any traffic', value: 'any' }, { label: 'An ACL', value: 'acl' }], cap && cap.filterText === 'acl' ? 'acl' : 'any');
      sec.body.appendChild(field('Filter', filterSel));
      const aclIn = textInput(cap && cap.filterText === 'acl' ? (cap.aclName || '') : '', 'ACL name'); aclIn.maxLength = 32;
      const aclField = field('ACL name', aclIn);
      sec.body.appendChild(aclField);
      const syncFilter = () => { aclField.style.display = filterSel.value === 'acl' ? '' : 'none'; };
      filterSel.addEventListener('change', syncFilter); syncFilter();
      const durIn = num(cap && cap.limitDuration, 'seconds (0 = none)');
      sec.body.appendChild(field('Limit: duration', durIn));
      const pktIn = num(cap && cap.limitPackets, 'packets (0 = none)');
      sec.body.appendChild(field('Limit: packets', pktIn));
      form.appendChild(sec.sec);

      const { actions, apply, msg } = applyActions(cap ? 'Save' : 'Create capture');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const nm = (nameIn.value || '').trim();
        if (!nm) { msg.appendChild(errLine('Enter a capture name.')); return; }
        if (!cap && caps.some((c) => c.name === nm)) { msg.appendChild(errLine('A capture named \u201c' + nm + '\u201d already exists.')); return; }
        if (filterSel.value === 'acl' && !(aclIn.value || '').trim()) { msg.appendChild(errLine('Enter the ACL name to match.')); return; }
        if (sizeIn.value === '' || !sizeIn.checkValidity()) { msg.appendChild(errLine('The buffer size must be a whole number from 1 to 20 MB.')); return; }
        s.captureName = nm;
        runButtonAction(ev.currentTarget, {
          failLabel: cap ? 'Save capture' : 'Create capture', spinLabel: cap ? 'Saving\u2026' : 'Creating\u2026',
          run: () => captureWrite(s, '/api/opc/configure', {
            name: nm, direction: dirSel.value, bufferType: bufSel.value, bufferSizeMb: parseInt(sizeIn.value, 10),
            filter: filterSel.value, aclName: (aclIn.value || '').trim(),
            limitDurationSec: parseInt(durIn.value, 10), limitPackets: parseInt(pktIn.value, 10), existing: !!cap }),
          ok: (r) => r && r.ok,
          error: (r) => { const e = (r && r.error) || 'the switch gave no reason'; msg.appendChild(errLine((cap ? 'Save' : 'Create') + ' failed: ' + e)); return e; },
          settle: () => captureLoad(s).then(() => close())
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      if (!cap) nameIn.focus();
    } }], []);
  }
