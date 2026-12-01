  // =================================================================
  // 36-pages.js: design v4's frame. The section list down the left (NAV)
  // and its pages (PAGES); each page's heading, jump links and fact strip;
  // the six 30-second readings and the Checks card on Health; a Ports card
  // in each category with "+ Change ports" and the front-panel picker;
  // Find (Ctrl K); the light and dark themes.
  // =================================================================

  // The section list: Watch, Configure, Maintain. An entry with kids opens
  // to show its pages while one of them is open (an accordion).
  const NAV = [
    { group: 'Watch', items: [
      { key: 'home', title: 'Health' },
      { key: 'activity', title: 'Events and logs' }] },
    { group: 'Configure', items: [
      { title: 'System', kids: [['system', 'Name and time'], ['users', 'Users and access'], ['snmp', 'SNMP']] },
      { title: 'Ports', kids: [['ports', 'Every port'], ['neighbors', 'What is plugged in'], ['lag', 'Port channels'], ['portset', 'Discovery and recovery']] },
      { key: 'stp', title: 'Spanning tree' },
      { title: 'VLANs', kids: [['vlans', 'All VLANs'], ['voice', 'Voice VLAN'], ['mcast', 'Multicast snooping']] },
      { title: 'IP and routing', kids: [['ipv4', 'IPv4'], ['ipv6', 'IPv6'], ['dns', 'DNS']] },
      { title: 'Security', kids: [['dot1x', '802.1X and servers'], ['dhcp', 'DHCP and ARP protection'], ['acl', 'Access lists'], ['who', 'Who is signed in']] },
      { key: 'qos', title: 'QoS' }] },
    { group: 'Maintain', items: [
      { title: 'Configuration', kids: [['config', 'Unsaved changes'], ['cfghist', 'Versions'], ['cfgdl', 'Backup and tech-support']] },
      { title: 'Firmware and files', kids: [['firmware', 'Firmware'], ['flash', 'Files on flash']] },
      { key: 'reboot', title: 'Reboot' },
      { title: 'Diagnostics', kids: [['capture', 'Packet capture'], ['mirror', 'Port mirroring'], ['ping', 'Ping']] },
      { key: 'cli', title: 'Command line' },
      { key: 'connection', title: 'Connection' }] }
  ];

  // Each page's heading and the sentence under it. `own` pages are not
  // cards in the grid: the command line and the sign-in form.
  const PAGES = {
    home: { title: 'Health', desc: 'What the switch reports right now. The six readings below are checked every 30 seconds; pick one to see it over time.' },
    activity: { title: 'Events and logs', desc: 'Everything the switch told this app: its own event log, syslog it sent, and SNMP traps.' },
    system: { title: 'Name and time', desc: 'How the switch keeps its clock. Its name, location and contact are the pencil by its name.' },
    users: { title: 'Users and access', desc: 'Who may sign in to the switch, and over what.' },
    snmp: { title: 'SNMP', desc: 'Who may read or change the switch over SNMP, and where it sends notifications.' },
    ports: { title: 'Every port', desc: 'Every port, one view at a time. Pick several to change them together, or pick a port’s name for all of its settings.' },
    neighbors: { title: 'What is plugged in', desc: 'Devices the switch has found on its ports.' },
    lag: { title: 'Port channels', desc: 'Several ports joined into one link to another switch.' },
    portset: { title: 'Discovery and recovery', desc: 'Settings for every port at once. One port’s own LLDP and energy saving are on its Features tab.' },
    stp: { title: 'Spanning tree', desc: 'How the switch avoids loops, and what the tree looks like right now.' },
    vlans: { title: 'All VLANs', desc: 'The VLANs on the switch and which ports carry them.' },
    voice: { title: 'Voice VLAN', desc: 'Puts phones on their own VLAN.' },
    mcast: { title: 'Multicast snooping', desc: 'Sends multicast only to the ports that asked for it, instead of every port.' },
    ipv4: { title: 'IPv4', desc: 'The switch’s own IPv4 addresses and the routes it uses.' },
    ipv6: { title: 'IPv6', desc: 'Where the switch answers on IPv6, its addresses, and its IPv6 routes.' },
    dns: { title: 'DNS', desc: 'The name servers the switch asks, and the names it knows by itself.' },
    dot1x: { title: '802.1X and sign-in servers', desc: 'Devices sign in before a port lets them through, on the ports you pick below.' },
    dhcp: { title: 'DHCP and ARP protection', desc: 'Stops rogue DHCP servers and spoofed addresses on the VLANs you turn it on for.' },
    acl: { title: 'Access lists', desc: 'Rules that permit or deny traffic, bound to a port or a VLAN. Rules run in order; the first match wins.' },
    who: { title: 'Who is signed in', desc: 'Everyone using the switch now: this app, management sessions and devices signed in by 802.1X.' },
    qos: { title: 'QoS', desc: 'How the switch sorts traffic into queues on the way out.' },
    config: { title: 'Unsaved changes', desc: 'What runs now but is lost at the next restart. Save it to startup to keep it.' },
    cfghist: { title: 'Versions', desc: 'Every configuration this app has read from the switch, so you can see what changed and when.' },
    cfgdl: { title: 'Backup and tech-support', desc: 'Copies of the configuration to keep, and the report Cisco support asks for.' },
    firmware: { title: 'Firmware', desc: 'The software the switch runs. It holds two images and starts from one of them.' },
    flash: { title: 'Files on flash', desc: 'The files stored on the switch: configurations, captures and logs.' },
    reboot: { title: 'Reboot', desc: 'Restart the switch now or at a quieter time. Every port drops for a few minutes while it starts again.' },
    capture: { title: 'Packet capture', desc: 'The switch records the traffic on a port to a file you can open in Wireshark.' },
    mirror: { title: 'Port mirroring', desc: 'Copies a port’s traffic to another port, where a computer can record it.' },
    ping: { title: 'Ping', desc: 'Checks whether an address answers SNMP, from this app’s computer, with this switch’s sign-in.' },
    cli: { title: 'Command line', desc: 'A terminal on the switch, over SSH or the console cable.', own: true },
    connection: { title: 'Connection', desc: 'How this app signs in to the switch and how often it reads it.', own: true }
  };

  /** The page open on a switch: its own, or Health. */
  function pageKey(s) { return s && PAGES[s.page] ? s.page : 'home'; }

  /** The NAV entry (and its group) a page sits under. */
  function navOf(page) {
    for (const g of NAV) for (const it of g.items) {
      if (it.key === page) return { group: g.group, item: it, label: it.title };
      const kid = (it.kids || []).find((k) => k[0] === page);
      if (kid) return { group: g.group, item: it, label: it.title + ', ' + kid[1] };
    }
    return null;
  }

  // ---------- the section list ----------

  /** Draw the section list for the open page: groups, entries, and the open entry's pages. */
  function paintRail(s) {
    const rail = s.rail;
    if (!rail) return;
    const page = pageKey(s);
    const keep = rail.scrollTop;
    clear(rail);
    const st = stateWords(s);
    const unsaved = !!s.health && switchSaysUnsaved(s);
    const item = (key, title, cls, count) => {
      const b = el('button', 'rail-item' + (cls ? ' ' + cls : ''));
      b.type = 'button';
      b.dataset.page = key;
      b.appendChild(el('span', 'rail-title', title));
      if (count) b.appendChild(el('span', 'count ' + (count.cls || ''), count.text));
      if (key === page) b.setAttribute('aria-current', 'true');
      b.addEventListener('click', () => showPage(s, key));
      return b;
    };
    for (const g of NAV) {
      const sec = el('div', 'rail-group');
      sec.appendChild(el('h2', null, g.group));
      const nav = el('div', 'rail-list');
      for (const it of g.items) {
        let count = null;
        if (it.key === 'home' && st.sev && st.sev !== 'ok') count = { text: st.text.replace(/ (faults?|warnings?)$/, ''), cls: st.sev === 'critical' ? 'crit' : 'warn' };
        if (it.title === 'Configuration' && unsaved) count = { text: 'Unsaved', cls: 'warn' };
        if (!it.kids) { nav.appendChild(item(it.key, it.title, null, count)); continue; }
        const open = it.kids.some((k) => k[0] === page);
        const parent = item(it.kids[0][0], it.title, open ? 'open' : '', count);
        parent.setAttribute('aria-expanded', open ? 'true' : 'false');
        parent.dataset.pages = it.kids.map((k) => k[0]).join(' ');
        delete parent.dataset.page;
        if (parent.getAttribute('aria-current')) parent.removeAttribute('aria-current');
        nav.appendChild(parent);
        if (open) for (const [k, t] of it.kids) nav.appendChild(item(k, t, 'sub'));
      }
      sec.appendChild(nav);
      rail.appendChild(sec);
    }
    rail.scrollTop = keep;
  }

  // ---------- each page's heading, jump links and fact strip ----------

  /** The heading of a page: its name, what it is for, and Health's own actions. */
  function buildPageHead(s, page) {
    const P = PAGES[page] || PAGES.home;
    const wrap = el('div', 'page-head');
    const head = el('div', 'sec-head');
    head.appendChild(el('h2', null, P.title));
    if (P.desc) head.appendChild(el('p', null, P.desc));
    if (page === 'home') {
      const acts = el('div', 'sec-acts');
      acts.appendChild(headBtn('+ Add a reading', () => openPanelDialog(s), 'Read any SNMP value with the full read and show it on this page'));
      acts.appendChild(headBtn('Arrange this page', () => openArrange(s)));
      head.appendChild(acts);
    }
    wrap.appendChild(head);
    s._jump = el('nav', 'jump');
    s._jump.setAttribute('aria-label', 'On this page');
    wrap.appendChild(s._jump);
    s._strip = el('div', 'strip');
    wrap.appendChild(s._strip);
    return wrap;
  }

  /** Fill the jump links and the fact strip from what the page holds now. */
  function paintPageHead(s, page) {
    if (s._jump && s._jump.isConnected) {
      const cards = Array.from(s.grid.querySelectorAll('.cards > .card:not(.bare)'));
      const sig = cards.map((c) => c.id).join('|');
      if (sig !== s._jumpSig) {
        s._jumpSig = sig;
        clear(s._jump);
        if (cards.length > 2) {
          for (const c of cards) {
            const t = c.querySelector('.panel-title');
            const a = el('a', null, t ? t.textContent : '');
            a.href = '#' + c.id;
            a.addEventListener('click', (e) => {
              e.preventDefault();
              const calm = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
              c.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
            });
            s._jump.appendChild(a);
          }
        }
        s._jump.hidden = cards.length <= 2;
      }
    }
    if (s._strip && s._strip.isConnected) {
      let cells = [];
      try { cells = pageStrip(s, page).filter((c) => c && c[1] != null && c[1] !== ''); } catch (e) { cells = []; }
      clear(s._strip);
      for (const [k, v, small, cls] of cells) {
        const d = el('div', cls || null);
        d.appendChild(el('span', null, k));
        d.appendChild(el('b', null, String(v)));
        if (small) d.appendChild(el('small', null, small));
        s._strip.appendChild(d);
      }
      s._strip.hidden = !cells.length;
    }
  }

  /** A count and what it counts: "3 VLANs", "1 port". */
  const nOf = (n, one, many) => n + ' ' + (n === 1 ? one : (many || one + 's'));
  /** Up-time from sysUpTime's hundredths of a second, as "27 days 16 h". */
  function upWords(ticks) {
    const sec = Math.floor(Number(ticks) / 100);
    if (!Number.isFinite(sec) || sec < 0) return null;
    const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
    if (d) return d + (d === 1 ? ' day ' : ' days ') + h + ' h';
    if (h) return h + ' h ' + m + ' min';
    return m + ' min';
  }
  function uptimeTicks(s) {
    const c = s.health && s.health.scalars && s.health.scalars.sysUpTime;
    const fromCollect = c ? Number(c.value) : NaN;
    return Number.isFinite(s.probeUptime) ? s.probeUptime : (Number.isFinite(fromCollect) ? fromCollect : null);
  }

  /**
   * The facts at the top of a page: three short readings that say how the
   * thing stands before you read the cards. Read-only: every setting is in
   * its card. A fact the switch has not reported is left out.
   */
  function pageStrip(s, page) {
    const h = s.health;
    if (!h) return [];
    const sm = h.summary || {};
    const sc = (k) => (h.scalars && h.scalars[k] ? h.scalars[k] : null);
    const num = (k) => { const c = sc(k); const n = c ? Number(c.value) : NaN; return Number.isFinite(n) ? n : null; };
    const onOff = (n) => (n === 1 ? 'On' : (n === 2 || n === 0 ? 'Off' : null));
    const sys = s._system && s._system.data && !s._system.data.error ? s._system.data : null;
    switch (page) {
      case 'system': {
        const t = (sys && sys.time) || {};
        return [['Switch time', t.now || null, sentenceCase(CLOCK_WORDS[t.clock] || '')],
          ['Time zone', t.zoneOffset ? (/^[+-]/.test(t.zoneOffset) ? '' : '+') + t.zoneOffset + (t.zoneCode ? ' ' + t.zoneCode : '') : null, sentenceCase(dstWords(t.dst) || '')],
          ['SNTP', t.sntp && t.sntp.unicast != null ? (t.sntp.unicast ? 'On' : 'Off') : null, 'Keeps the clock right']];
      }
      case 'users': {
        const a = (sys && sys.access) || {};
        const web = [a.https ? 'HTTPS on' : (a.https === false ? 'HTTPS off' : null), a.http ? 'HTTP on' : (a.http === false ? 'HTTP off' : null)].filter(Boolean).join(', ');
        return [['SSH', a.ssh == null ? null : (a.ssh ? 'On' : 'Off'), a.ssh && a.sshPort ? 'Port ' + a.sshPort : 'The command line, encrypted'],
          ['Telnet', a.telnet == null ? null : (a.telnet ? 'On' : 'Off'), 'Unencrypted'],
          ['Web page', web || null, a.https && a.httpsPort ? 'Port ' + a.httpsPort : null],
          ['Local users', sys && sys.users ? String(((sys.users.list) || []).length) : null, 'Added on the switch’s web page']];
      }
      case 'snmp': {
        const t = s.target || {};
        return [['This app reads with', t.version === '3' ? 'SNMPv3' : 'SNMP v' + (t.version || '2c'), t.version === '3' ? (t.username || '') : 'A community string'],
          ['Answering', s.reachable === false ? 'No' : 'Yes', s.probeMs != null ? s.probeMs + ' ms' : null]];
      }
      case 'ports': return [['Ports up', sm.interfacesTotal ? sm.interfacesUp + ' of ' + sm.interfacesTotal : null, 'Counting every interface'],
        ['Shut down by an admin', sm.interfacesAdminDown != null ? String(sm.interfacesAdminDown) : null, null],
        ['PoE in use', sm.poeBudgetW ? Math.round(sm.poeUsedW || 0) + ' W of ' + sm.poeBudgetW + ' W' : null, null]];
      case 'neighbors': return [['Neighbors', String(sm.neighbourCount || 0), [sm.cdpCount ? sm.cdpCount + ' by CDP' : '', sm.lldpCount ? sm.lldpCount + ' by LLDP' : ''].filter(Boolean).join(', ') || 'By CDP and LLDP'],
        ['MAC addresses learned', String(sm.macCount || 0), 'In the forwarding table']];
      case 'stp': return [['Mode', sm.stpMode ? String(sm.stpMode).toUpperCase() : null, sm.stpIsRoot ? 'This switch is the root' : (sm.stpIsRoot === false ? 'Another switch is the root' : null)],
        ['Ports forwarding', sm.stpPorts ? (sm.stpForwarding || 0) + ' of ' + sm.stpPorts : null, sm.stpBlocked ? sm.stpBlocked + ' blocked' : 'None blocked'],
        ['Topology changes', sm.stpTopologyChanges != null ? groupNum(sm.stpTopologyChanges) + ' since boot' : null, null]];
      case 'vlans': {
        const ids = (h.vlans || []).map((v) => Number(v.index)).filter(Number.isFinite).sort((a, b) => a - b);
        return [['VLANs', String(ids.length), rangeOf(ids)], ['This app connects to', s.host, null]];
      }
      case 'voice': {
        const v = num('vlanVoiceAdminState');
        return [['Mode', { 1: 'Off', 2: 'Automatic', 3: 'By maker (OUI)' }[v] || null, 'How phones find the voice VLAN'],
          ['Voice VLAN', num('vlanVoiceAdminVid') != null ? String(num('vlanVoiceAdminVid')) : null, null]];
      }
      case 'ipv4': {
        const fwd = num('ipForwarding');
        const def = (h.routeTable || []).find((r) => cellValue(r.ipCidrRouteDest) === '0.0.0.0' && cellValue(r.ipCidrRouteMask) === '0.0.0.0');
        return [['This app connects to', s.host, null],
          ['Default gateway', def ? cellValue(def.ipCidrRouteNextHop) : 'None', def ? null : 'No default route'],
          ['IP routing', fwd === 1 ? 'On' : (fwd === 2 ? 'Off' : null), 'Passes traffic between VLANs and routed ports']];
      }
      case 'dns': return [['DNS client', onOff(num('rlDnsClEnable')), 'Lets the switch look up names'],
        ['Name servers', String((h.dnsServersV2 || []).length), null], ['Search domains', String((h.dnsDomains || []).length), null]];
      case 'who': return [['Signed in to the switch', String(sm.mgmtSessionCount || 0), 'SSH, Telnet and web'],
        ['802.1X devices', String(sm.dot1xHostCount || 0), sm.dot1xLockedCount ? sm.dot1xLockedCount + ' locked out' : 'None locked out']];
      case 'config': return [['Running and startup', switchSaysUnsaved(s) ? 'Differ' : 'The same', switchSaysUnsaved(s) ? 'Save to startup to keep the changes' : 'Nothing to save', switchSaysUnsaved(s) ? 'warn' : '']];
      case 'cfghist': {
        const v = (s.cfgHist && s.cfgHist.versions) || null;
        return [['Versions kept', v ? String(v.length) : null, 'A version is kept when the configuration changes'],
          ['Newest', v && v.length ? new Date(v[0].at).toLocaleString() : null, null]];
      }
      case 'flash': {
        const free = num('rlFileFreeSizeOfFlash'), total = num('rlFileTotalSizeOfFlash');
        return [['Flash free', sm.flashFreePct != null ? Math.round(sm.flashFreePct) + '%' : null, total ? fmtBytes(free) + ' of ' + fmtBytes(total) : null]];
      }
      case 'reboot': case 'firmware': {
        const up = upWords(uptimeTicks(s));
        return [['Up for', up, null], ['Configuration', switchSaysUnsaved(s) ? 'Unsaved changes' : 'Saved', switchSaysUnsaved(s) ? 'A restart loses them' : 'A restart keeps everything', switchSaysUnsaved(s) ? 'warn' : '']];
      }
    }
    return [];
  }

  /**
   * A panel that sits on several pages shows on each only what that page
   * is for (BUILTIN `pages`): its parts (paintParts) and the sub-headings
   * inside them, and none of the setting rows it names in hideRows.
   * Run after every paint and reconcile, so a refresh never brings back
   * what the page leaves out.
   */
  function applyPageFilter(s, p) {
    const def = p && p.kind === 'builtin' ? builtinDef(p.key) : null;
    const spec = def && def.pages && def.pages[pageKey(s)];
    if (!spec || !p._body) return;
    const titleOf = (node) => { const t = node.querySelector('.sub-title strong'); return t ? t.textContent.trim() : ''; };
    const filterSections = (box, keep) => {
      let cur = '';
      for (const c of Array.from(box.children)) {
        if (c.classList.contains('sub-head')) cur = titleOf(c);
        const show = keep === true ? !(spec.hide || []).includes(cur) : keep.includes(cur);
        c.hidden = !show;
      }
    };
    if (spec.parts) {
      let cur = null;
      for (const c of Array.from(p._body.children)) {
        if (c.classList.contains('part-title')) { cur = c.textContent.trim(); c.hidden = true; continue; }
        const keep = spec.parts[cur];
        c.hidden = !keep;
        if (keep) filterSections(c, keep);
      }
    } else if (spec.sections) filterSections(p._body, spec.sections);
    else if (spec.hide) filterSections(p._body, true);
    if (spec.hideRows) for (const tr of p._body.querySelectorAll('tr')) { if (spec.hideRows.includes(String(tr._ktKey))) tr.hidden = true; }
  }

  // ---------- the pages' own cards ----------

  /** Built-in cards drawn here rather than in paintBuiltin's switch. */
  function paintPagePart(s, key, body, p) {
    switch (key) {
      case 'metrics': paintPulse(s, body); return true;
      case 'checks': paintChecks(s, body, p); return true;
      case 'recent': paintRecentEvents(s, body, p); return true;
      case 'stpports': case 'qosports': case 'trustports': case 'dot1xports': paintFeatureCard(s, body, p); return true;
      case 'cfgfiles': paintCfgFiles(s, body, p); return true;
      case 'backup': paintBackup(s, body, p); return true;
      case 'ping': paintPing(s, body, p); return true;
    }
    return false;
  }

  /** The pages that are not cards in the grid: the command line and the connection. */
  function paintOwnPage(s, page) {
    if (s.renderedIds && s.renderedIds[0] === page) return;
    s.renderedIds = [page];
    clear(s.grid);
    s.grid.appendChild(buildPageHead(s, page));
    if (page === 'cli') {
      const cards = el('div', 'cards');
      const card = el('section', 'panel card');
      const head = el('div', 'panel-head');
      head.appendChild(el('h3', 'panel-title', 'Terminal'));
      card.appendChild(head);
      const body = el('div', 'panel-body');
      body.appendChild(el('p', 'lead', 'The terminal opens over this page. Close it to come back here; the session stays open until you disconnect.'));
      const go = el('button', 'btn primary', 'Open the command line');
      go.type = 'button';
      go.addEventListener('click', () => openCli(s));
      body.appendChild(go);
      card.appendChild(body);
      cards.appendChild(card);
      s.grid.appendChild(cards);
    }
    paintPageHead(s, page);
  }

  // ---------- Health: the six 30-second readings ----------

  /** A little line of the last readings, for a reading's corner. */
  function sparkSvg(values, w, hgt) {
    const svgNs = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(svgNs, 'svg');
    svg.setAttribute('width', w); svg.setAttribute('height', hgt);
    svg.setAttribute('viewBox', '0 0 ' + w + ' ' + hgt);
    svg.setAttribute('class', 'spark');
    svg.setAttribute('aria-hidden', 'true');
    const v = values.filter(Number.isFinite);
    if (v.length < 2) return svg;
    const max = Math.max.apply(null, v.concat([1])), min = Math.min.apply(null, v.concat([0]));
    const pts = v.map((x, i) => [(i * (w - 4) / (v.length - 1) + 2).toFixed(1), (hgt - 3 - (x - min) / ((max - min) || 1) * (hgt - 6)).toFixed(1)]);
    const path = document.createElementNS(svgNs, 'path');
    path.setAttribute('d', 'M' + pts.map((q) => q.join(',')).join('L'));
    path.setAttribute('fill', 'none'); path.setAttribute('stroke', 'currentColor'); path.setAttribute('stroke-width', '1.5');
    svg.appendChild(path);
    const dot = document.createElementNS(svgNs, 'circle');
    dot.setAttribute('cx', pts[pts.length - 1][0]); dot.setAttribute('cy', pts[pts.length - 1][1]);
    dot.setAttribute('r', '2.2'); dot.setAttribute('fill', 'currentColor');
    svg.appendChild(dot);
    return svg;
  }

  /** What the six readings say now: [key, label, value, unit, line, level, graph]. */
  function pulseReadings(s) {
    const h = s.health;
    const t = h ? healthTiles(s, h) : {};
    const last = (k) => (s.history || []).slice(-20).map((x) => x[k]);
    const unsaved = !!h && switchSaysUnsaved(s);
    const up = uptimeTicks(s);
    const out = [];
    // A number taken out of both presets is not read (checks.js).
    const off = (id) => checkPlace(id) === 'off';
    out.push({ key: 'reach', label: 'Answering', value: s.reachable === false ? 'No' : (s.probeMs != null ? String(s.probeMs) : 'Yes'),
      unit: s.reachable !== false && s.probeMs != null ? 'ms' : '', line: s.reachable === false ? 'Not answering SNMP' : 'Responds to SNMP',
      level: s.reachable === false ? 'crit' : '' });
    if (off('cpu')) out.push({ key: 'cpu', label: 'CPU', value: '—', line: 'Not checked' });
    else if (t.cpu) out.push({ key: 'cpu', label: 'CPU', value: String(latestOf(s.history, 'cpu') ?? t.cpu.pct), unit: '%', line: t.cpu.note,
      level: t.cpu.level === 'good' ? '' : t.cpu.level, graph: 'cpu', spark: last('cpu') });
    else out.push({ key: 'cpu', label: 'CPU', value: '—', line: 'Not reported' });
    if (off('poe')) out.push({ key: 'poe', label: 'PoE power', value: '—', line: 'Not checked' });
    else if (t.poe) out.push({ key: 'poe', label: 'PoE power', value: String(Math.round(t.poe.used)), unit: 'W',
      line: 'of ' + t.poe.budget + ' W' + (t.poe.faults.length ? ', fault on port ' + t.poe.faults.join(', ') : ''),
      level: t.poe.level === 'good' ? '' : t.poe.level, graph: 'poeW', spark: last('poeW') });
    else out.push({ key: 'poe', label: 'PoE power', value: 'None', line: 'This switch gives no power' });
    if (off('pps')) out.push({ key: 'pps', label: 'CPU input rate', value: '—', line: 'Not checked' });
    else if (t.pps) out.push({ key: 'pps', label: 'CPU input rate', value: groupNum(t.pps.now), unit: 'pps', line: t.pps.note,
      level: t.pps.level === 'good' ? '' : t.pps.level, graph: 'cpuPps', spark: last('cpuPps') });
    else out.push({ key: 'pps', label: 'CPU input rate', value: '—', line: 'Not reported' });
    out.push({ key: 'saved', label: 'Configuration', value: h ? (unsaved ? 'Unsaved' : 'Saved') : '—',
      line: unsaved ? 'Running differs from startup' : 'Running matches startup', level: unsaved ? 'warn' : '', go: 'config' });
    const fresh = up != null && up < 24 * 3600 * 100;
    out.push({ key: 'uptime', label: 'Restarts', value: up == null ? '—' : (fresh ? 'Today' : 'None'),
      line: up == null ? 'Up-time not reported' : 'Up ' + upWords(up), level: fresh ? 'warn' : '', go: 'reboot' });
    return out;
  }

  function paintPulse(s, body) {
    if (!body) return;
    const readings = pulseReadings(s);
    const sig = JSON.stringify(readings.map((r) => [r.value, r.unit, r.line, r.level, (r.spark || []).join(',')]));
    if (body._pulseSig === sig && body.firstChild) return;
    const changed = body._pulseSig ? JSON.parse(body._pulseSig) : null;
    body._pulseSig = sig;
    clear(body);
    const wrap = el('div', 'pulse');
    wrap.setAttribute('role', 'group');
    wrap.setAttribute('aria-label', 'Checked every 30 seconds');
    readings.forEach((r, i) => {
      const clickable = !!(r.graph || r.go);
      const b = el(clickable ? 'button' : 'div', 'reading' + (r.level ? ' ' + r.level : ''));
      if (clickable) {
        b.type = 'button';
        b.title = r.graph ? 'Open ' + r.label.toLowerCase() + ' over time' : 'Open ' + PAGES[r.go].title;
        b.addEventListener('click', () => (r.graph ? openGraph(s, r.graph) : showPage(s, r.go)));
      }
      const k = el('div', 'k');
      if (r.key === 'reach') k.appendChild(el('span', 'led' + (r.level ? ' ' + r.level : '')));
      k.appendChild(document.createTextNode(r.label));
      b.appendChild(k);
      const v = el('div', 'v', r.value);
      if (r.unit) v.appendChild(el('small', null, r.unit));
      if (r.spark) v.appendChild(sparkSvg(r.spark, 60, 22));
      b.appendChild(v);
      b.appendChild(el('div', 's', r.line));
      // A reading that changed since the last paint flashes once.
      if (changed && changed[i] && changed[i][0] !== r.value) b.classList.add('tick');
      wrap.appendChild(b);
    });
    body.appendChild(wrap);
  }

  // ---------- Health: every check, with its rule and its reading ----------

  /**
   * The checks and the preset each runs in: every 30 seconds ('fast'), with
   * the full read ('full') or not at all ('off'). The server owns the list
   * and the choice (checks.js, /api/checks) and its collector runs them that
   * way; the page reads them once at start and after every change, and tags
   * nothing itself: a finding arrives with its check (`alert.check`).
   */
  // `var`, not `let`: start-up (24-init.js, an earlier file) can paint
  // Health before this file's top level has run, and a `let` is not readable
  // until then. They start undefined (not read yet), and carry no
  // initialiser, so that top level does not undo a read start-up began.
  var healthChecks;
  var healthChecksLoading;
  function loadHealthChecks() {
    if (healthChecksLoading) return healthChecksLoading;
    healthChecksLoading = getJson('/api/checks')
      .then((b) => setHealthChecks(b.checks))
      .catch((e) => appLog('warn', 'Could not read the Health checks', { message: e.message }))
      .finally(() => { healthChecksLoading = null; });
    return healthChecksLoading;
  }
  /** Take the server's list and repaint what shows it, on every open switch. */
  function setHealthChecks(list) {
    if (!Array.isArray(list)) return;
    healthChecks = list;
    for (const s of switches.values()) {
      for (const p of s.panels || []) {
        if (p.kind === 'builtin' && p._body && (p.key === 'checks' || p.key === 'metrics')) repaintPanel(s, p.key);
      }
    }
  }
  // Read at start, so the readings know a number taken out of both presets
  // even when the Checks card is hidden.
  loadHealthChecks();

  /** The preset check `id` runs in, or null before the list is read. */
  function checkPlace(id) {
    const c = healthChecks && healthChecks.find((x) => x.id === id);
    return c ? c.place : null;
  }

  /** The full read's cadence in words: "every 5 minutes". */
  function fullReadWords(s) {
    const sec = s.interval || DEFAULT_INTERVAL;
    const min = Math.round(sec / 60);
    return 'every ' + (min >= 1 ? nOf(min, 'minute') : sec + ' seconds');
  }

  function paintChecks(s, body, p) {
    clear(body);
    if (!healthChecks) {
      body.appendChild(el('div', 'card-sub', 'Reading the checks…'));
      loadHealthChecks();
      return;
    }
    const h = s.health;
    const t = h ? healthTiles(s, h) : {};
    const sm = (h && h.summary) || {};
    const alerts = liveAlerts(s).filter((a) => a.severity !== 'ok');
    const lvl = (sev) => (sev === 'critical' ? 'crit' : (sev === 'warning' || sev === 'info' ? 'warn' : ''));
    const row = (list, label, rule, reading, level) => {
      const r = el('div', 'check' + (level ? ' ' + level : ''));
      r.appendChild(el('span', 'm'));
      const mid = el('div');
      mid.appendChild(el('b', null, label));
      mid.appendChild(el('div', 'd', rule));
      r.appendChild(mid);
      r.appendChild(el('span', 'r', reading == null ? '—' : String(reading)));
      list.appendChild(r);
      return level ? 1 : 0;
    };
    let need = 0;
    const cadence = (title, note) => {
      const c = el('div', 'cadence');
      c.appendChild(el('h4', null, title));
      c.appendChild(el('span', null, note));
      body.appendChild(c);
      const list = el('div', 'checks');
      body.appendChild(list);
      return list;
    };

    // What each check reads now: the probe's numbers as the readings show
    // them, a finding check's worst finding or what it found when it passes.
    const R = {};
    for (const r of pulseReadings(s)) R[r.key] = r;
    const withUnit = (r) => r.value + (r.unit ? (r.key === 'cpu' ? '' : ' ') + r.unit : '');
    const passing = {
      led: String(cellValue(h && h.scalars && h.scalars.rlEnvSystemLed) || '').replace(/\(\d+\)/, '') || 'Not amber',
      poeFaults: t.poe ? 'None' : 'No PoE',
      poeBudget: sm.poeBudgetW ? Math.round(((sm.poeUsedW || 0) / sm.poeBudgetW) * 100) + '%' : 'No PoE',
      cpu5: h && h.scalars && h.scalars.rlCpuUtilDuringLast5Minutes ? cellValue(h.scalars.rlCpuUtilDuringLast5Minutes) + '%' : 'OK',
      temp: sm.maxTempC != null ? sm.maxTempC + ' °C' : 'Not reported',
      psu: h ? nOf((h.psus || []).length, 'supply', 'supplies') + ' normal' : null,
      fans: h ? nOf((h.fans || []).length, 'fan') + ' normal' : null,
      flash: sm.flashFreePct != null ? Math.round(sm.flashFreePct) + '%' : 'Not reported',
      stp: sm.stpPorts ? 'Stable' : 'Not running',
      dot1x: 'None',
      portErrors: 'None growing'
    };
    const reading = (c) => {
      switch (c.id) {
        case 'reach': return [withUnit(R.reach), R.reach.level];
        case 'restart': return [R.uptime.line.replace(/^Up /, ''), R.uptime.level];
        case 'cpu': return [withUnit(R.cpu), R.cpu.level];
        case 'poe': return [t.poe ? Math.round(t.poe.used) + ' W of ' + t.poe.budget + ' W' : 'No PoE',
          R.poe.level === 'crit' && t.poe && !t.poe.faults.length ? 'crit' : (R.poe.level === 'warn' ? 'warn' : '')];
        case 'pps': return [withUnit(R.pps), R.pps.level];
        case 'saved': return [R.saved.value, R.saved.level];
        case 'clock': return t.clock ? [t.clock.word + (t.clock.note ? ', ' + t.clock.note : ''), t.clock.level === 'good' ? '' : t.clock.level] : ['Not reported', ''];
        default: {
          const mine = alerts.filter((a) => a.check === c.id);
          const worst = mine.find((a) => a.severity === 'critical') || mine[0];
          return worst ? [worst.message.replace(/\.$/, ''), lvl(worst.severity)] : [passing[c.id], ''];
        }
      }
    };
    const rule = (c) => (c.id === 'cpu' && t.cpu ? t.cpu.note : c.rule);

    const quick = cadence('Every 30 seconds', 'One small SNMP read. It also decides whether the switch is answering and whether it restarted.');
    for (const c of healthChecks.filter((x) => x.place === 'fast')) {
      const [v, l] = reading(c);
      need += row(quick, c.label, rule(c), v, l);
    }
    const full = cadence(sentenceCase(fullReadWords(s)), 'The full read. Change how often on the Connection page.');
    for (const c of healthChecks.filter((x) => x.place === 'full')) {
      const [v, l] = reading(c);
      need += row(full, c.label, rule(c), v, l);
    }
    // Anything the switch flagged that no check owns still shows.
    for (const a of alerts) {
      if (a.check || String(a.area).toLowerCase() === 'config') continue;
      need += row(full, a.area, 'Reported by the full read', a.message.replace(/\.$/, ''), lvl(a.severity));
    }
    const off = healthChecks.filter((x) => x.place === 'off');
    if (off.length) body.appendChild(el('div', 'card-sub', 'Not checked: ' + off.map((c) => c.label).join(', ') + '.'));
    if (p) {
      const meta = need ? nOf(need, 'needs a look', 'need a look') : 'All passing';
      setHeadActions(p, [el('span', 'head-meta' + (need ? ' warn' : ''), meta), headBtn('Edit checks', () => openEditChecks(s))]);
    }
  }

  /**
   * Add and remove the checks in each preset. A change is saved on the
   * server at once (POST /api/checks) and applies to every switch from its
   * next 30-second tick.
   */
  function openEditChecks(s) {
    openTabbedPopout(s, 'Edit checks', [{ label: 'Checks', fill: (pane) => {
      pane.appendChild(el('p', 'lead', 'Choose which checks run every 30 seconds and which with the full read. ' +
        'A check you remove from both is not read and raises nothing. This applies to every switch.'));
      const list = el('div', 'arrange');
      pane.appendChild(list);
      const save = (btn, payload, failLabel) => runButtonAction(btn, {
        failLabel,
        run: () => apiPost('/api/checks', payload),
        settle: (res) => { setHealthChecks(res.body.checks); paint(); }
      });
      const move = (c, place, label) => {
        const b = actBtn(label, () => save(b, { places: { [c.id]: place } }, label + ': ' + c.label));
        return b;
      };
      const where = { fast: 'Every 30 seconds', full: 'With the full read, ' + fullReadWords(s), off: 'Not checked' };
      const paint = () => {
        clear(list);
        for (const place of ['fast', 'full', 'off']) {
          const mine = (healthChecks || []).filter((c) => c.place === place);
          if (place === 'off' && !mine.length) continue;
          list.appendChild(subHead(where[place], nOf(mine.length, 'check')).node);
          for (const c of mine) {
            const r = el('div', 'arrange-row');
            r.appendChild(el('div', 'arrange-name', c.label));
            const acts = [];
            if (c.fixed) acts.push(el('span', 'pill idle', 'Always'));
            if (!c.fixed && place !== 'fast') acts.push(move(c, 'fast', place === 'off' ? 'Add to 30 seconds' : 'Move to 30 seconds'));
            if (!c.fixed && place !== 'full') acts.push(move(c, 'full', place === 'off' ? 'Add to full read' : 'Move to full read'));
            if (!c.fixed && !c.required && place !== 'off') acts.push(move(c, 'off', 'Remove'));
            r.appendChild(actGroup(acts));
            list.appendChild(r);
          }
        }
      };
      paint();
      if (!healthChecks) loadHealthChecks().then(paint);
      const reset = el('button', 'btn danger', 'Put back the usual checks');
      reset.type = 'button';
      withConfirm(reset, (e) => save(e.currentTarget, { reset: true }, 'Put back the usual checks'),
        { danger: true, confirmText: 'Tap again: every check goes back to its usual preset' });
      const foot = el('div', 'pd-foot');
      foot.appendChild(reset);
      pane.appendChild(foot);
    } }], []);
  }

  // ---------- Health: Arrange this page ----------

  /** Reorder and hide Health's cards, or put them back as they were. */
  function openArrange(s) {
    const pop = openTabbedPopout(s, 'Arrange this page', [{ label: 'Cards', fill: (pane) => {
      const list = el('div', 'arrange');
      pane.appendChild(el('p', 'lead', 'Show or hide each card on Health, and move it up or down. Settings pages keep a fixed order.'));
      pane.appendChild(list);
      const mine = () => s.panels.filter((p) => panelOnPage(p, 'home') && !(builtinDef(p.key) || {}).bare);
      const changed = () => { s.renderedIds = null; saveLayout(s); renderSwitch(s); paint(); };
      const move = (p, by) => {
        const cards = mine();
        const i = cards.indexOf(p), j = i + by;
        if (j < 0 || j >= cards.length) return;
        const a = s.panels.indexOf(cards[i]), b = s.panels.indexOf(cards[j]);
        s.panels[a] = cards[j]; s.panels[b] = cards[i];
        changed();
      };
      const paint = () => {
        clear(list);
        const cards = mine();
        cards.forEach((p, i) => {
          const r = el('div', 'arrange-row');
          const lab = el('label', 'check-label');
          const box = el('input'); box.type = 'checkbox'; box.checked = !p.hidden;
          box.addEventListener('change', () => { p.hidden = !box.checked; changed(); });
          lab.appendChild(box);
          lab.appendChild(el('span', null, p.title + (p.kind === 'oid' ? ' (added by you)' : '')));
          r.appendChild(lab);
          const up = el('button', 'ibtn', '↑'); up.type = 'button'; up.disabled = i === 0;
          up.setAttribute('aria-label', 'Move ' + p.title + ' up'); up.addEventListener('click', () => move(p, -1));
          const dn = el('button', 'ibtn', '↓'); dn.type = 'button'; dn.disabled = i === cards.length - 1;
          dn.setAttribute('aria-label', 'Move ' + p.title + ' down'); dn.addEventListener('click', () => move(p, 1));
          r.appendChild(up); r.appendChild(dn);
          list.appendChild(r);
        });
      };
      paint();
      const reset = el('button', 'btn danger', 'Reset this page');
      reset.type = 'button';
      withConfirm(reset, () => { resetLayout(s); if (pop) pop.close(); }, { danger: true, confirmText: 'Tap again: readings you added are removed' });
      const foot = el('div', 'pd-foot');
      foot.appendChild(reset);
      pane.appendChild(foot);
    } }], []);
  }

  // ---------- Ports cards in each category ----------

  // A category's Ports card: the ports using the feature (or all of them),
  // and "+ Change ports", which opens the front panel to pick any port and
  // the same change form as Ports > Every port (buildBulkForm).
  const FEATURE_CARDS = {
    stpports: { view: 'stp', form: 'stp', has: 'With a link', inUse: (x) => x.st.up, add: 'Change ports', verb: 'Change',
      title: 'Change spanning tree on ports', lead: 'The tree as each port sees it. Change PortFast or BPDU guard, or turn spanning tree off, on any port.',
      risky: 'faces another switch. Turning spanning tree off or BPDU guard on there can cut this app off.' },
    qosports: { view: 'qos', form: 'qos', has: 'Changed from default', inUse: (x) => !!(x.qos && (x.qos.trust === false || x.qos.rateLimit || (x.qos.shaper && x.qos.shaper.on))),
      add: 'Change ports', verb: 'Change', title: 'Change QoS on ports', lead: 'Ports whose trust or rate limits differ from the switch default. Every port trusts the marks unless it is turned off here.' },
    trustports: { view: 'security', form: 'trust', has: 'Trusted', inUse: (x) => !!(x.trust && (x.trust.dhcp || x.trust.arp)), add: 'Trust ports', verb: 'Change',
      title: 'Trust ports for DHCP and ARP', lead: 'Trust the ports toward your DHCP server and your other switches. Untrusted ports have their DHCP and ARP checked.',
      cols: ['DHCP', 'ARP', 'Plugged in'],
      cells: (s, x) => [!x.trust ? { v: 'Reading…' } : { v: x.trust.dhcp ? 'Trusted' : 'Not trusted' }, !x.trust ? { v: 'Reading…' } : { v: x.trust.arp ? 'Trusted' : 'Not trusted' }, { v: pluggedWords(x) }] },
    dot1xports: { view: 'security', form: 'dot1x', has: 'Asking', inUse: (x) => /^auto$/i.test(String((x.detail.dot1x || {}).control || '')), add: 'Add ports', verb: 'Change',
      title: 'Make ports ask devices to sign in', lead: 'Only these ports check devices with 802.1X. Every other port lets devices straight in.',
      cols: ['802.1X', 'Plugged in'],
      cells: (s, x) => { const d1 = x.detail.dot1x || {}; return [{ v: (d1.control ? (D1X_CONTROL_WORDS[d1.control] || sentenceCase(d1.control)) : '—') + (d1.status ? ', ' + String(d1.status).toLowerCase() : '') }, { v: pluggedWords(x) }]; },
      risky: 'faces another switch. If it cannot sign in, that link stops, and with it this app’s connection.' }
  };

  function paintFeatureCard(s, body, p) {
    const cfg = FEATURE_CARDS[p.key];
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!cfg || !h || !(h.interfaces || []).length) return;
    const view = EP_VIEWS.find((v) => v.key === cfg.view) || EP_VIEWS[0];
    if (!s._ktReconcile && s.target) for (const k of view.readers) panelEnsure(s, k);
    const E = epPorts(s);
    const ready = view.readers.every((k) => E.ready[k]);
    s._fcAll = s._fcAll || {};
    const all = !!s._fcAll[p.key];
    const using = ready ? E.list.filter(cfg.inUse) : [];
    const rows = all ? E.list : using;
    const shape = [ready ? 1 : 0, all ? 1 : 0, using.length, rows.length ? 1 : 0].join(':');
    if (s._ktReconcile && p._fcShape !== shape) { s._ktStructural = true; return; }
    p._fcShape = shape;
    if (!s._ktReconcile) {
      const seg = el('div', 'seg');
      [cfg.has + (ready ? ' (' + using.length + ')' : ''), 'All ports'].forEach((t, i) => {
        const b = el('button', null, t);
        b.type = 'button';
        b.setAttribute('aria-pressed', String(all === (i === 1)));
        b.addEventListener('click', () => { if (s._fcAll[p.key] !== (i === 1)) { s._fcAll[p.key] = i === 1; repaintPanel(s, p.key); } });
        seg.appendChild(b);
      });
      const add = headBtn('+ ' + cfg.add, () => openPortPicker(s, cfg));
      add.classList.add('primary');
      add.disabled = !s.target;
      setHeadActions(p, [seg, add]);
      if (cfg.lead) body.appendChild(el('p', 'lead', cfg.lead));
    }
    if (!ready) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Reading the ports’ settings…')); return; }
    if (!rows.length) {
      if (!s._ktReconcile) {
        const e = el('div', 'empty');
        e.appendChild(document.createTextNode('No port is ' + cfg.has.toLowerCase() + ' yet. '));
        const b = el('button', 'btn small primary', '+ ' + cfg.add);
        b.type = 'button';
        b.disabled = !s.target;
        b.addEventListener('click', () => openPortPicker(s, cfg));
        e.appendChild(b);
        body.appendChild(e);
      }
      return;
    }
    const cols = cfg.cols || epColumns(cfg.view);
    mountInto(body, s, p, 'fc:' + p.key, ['Port'].concat(cols, s.target ? [''] : []), rows.map((x) => {
      const cells = [{ v: x.name, click: x.detail, tag: x.lag ? 'In ' + x.lag : undefined }]
        .concat(cfg.cells ? cfg.cells(s, x) : epCells(s, cfg.view, x));
      if (s.target) cells.push({ cellNode: actGroup([actBtn(cfg.inUse(x) ? 'Edit' : cfg.verb, () => openPortPicker(s, cfg, [x.ifx]), '', cfg.title + ': ' + x.name)]), sig: cfg.inUse(x) ? 'e' : 'a' });
      return { key: 'p:' + x.ifx, cells };
    }));
  }

  /**
   * The front-panel picker: every port drawn as it sits on the switch,
   * outlined when it already uses the feature. Pick any ports, then set
   * them with the change form below, which follows the picked ports.
   */
  function openPortPicker(s, cfg, pre) {
    const view = EP_VIEWS.find((v) => v.key === cfg.view) || EP_VIEWS[0];
    if (s.target) for (const k of view.readers) panelEnsure(s, k);
    const picked = new Set((pre || []).map(String));
    openTabbedPopout(s, cfg.title, [{ label: cfg.title, fill: (pane, close) => {
      const E = epPorts(s);
      pane.appendChild(el('div', 'step', '1. Pick the ports'));
      const legend = el('div', 'pick-legend');
      for (const [cls, t] of [['has', cfg.has], ['on', 'Picked'], ['up', 'Link up']]) {
        const sp = el('span');
        sp.appendChild(el('i', 'lg-' + cls));
        sp.appendChild(document.createTextNode(t));
        legend.appendChild(sp);
      }
      pane.appendChild(legend);
      const face = el('div', 'fp-face ep-face pickgrid');
      const btns = new Map();
      for (const list of E.face.blocks) {
        const block = el('div', 'fp-block');
        for (const r of list) {
          const x = E.list.find((y) => y.r === r);
          if (!x) continue;
          const has = cfg.inUse(x);
          const b = el('button', 'fp-port ep-pick' + (x.st.fault ? ' st-fault' : (x.st.cls === 'shut' ? ' st-shut' : (x.st.up ? ' st-up' : ''))) + (has ? ' has' : ''), faceLabel(x.name));
          b.type = 'button';
          b.title = x.name + ', ' + x.st.word + (has ? ', ' + cfg.has.toLowerCase() : '');
          b.setAttribute('aria-label', x.name);
          placeOnFace(b, x.name, list, r);
          b.addEventListener('click', () => { const k = String(x.ifx); if (picked.has(k)) picked.delete(k); else picked.add(k); paint(); });
          btns.set(String(x.ifx), b);
          block.appendChild(b);
        }
        face.appendChild(block);
      }
      pane.appendChild(face);
      const tools = el('div', 'pick-tools');
      const summary = el('span', 'grow');
      tools.appendChild(summary);
      const quick = (label, test) => { const b = el('button', 'btn small', label); b.type = 'button'; b.addEventListener('click', () => { E.list.filter(test).forEach((x) => picked.add(String(x.ifx))); paint(); }); tools.appendChild(b); };
      quick('Ports with a link', (x) => x.st.up);
      if (!/^with a link$/i.test(cfg.has)) quick(cfg.has, cfg.inUse);
      quick('Copper ports', (x) => !/^te|^xe/i.test(x.name));
      const clr = el('button', 'btn small', 'Clear'); clr.type = 'button';
      clr.addEventListener('click', () => { picked.clear(); paint(); });
      tools.appendChild(clr);
      pane.appendChild(tools);
      const warn = el('div', 'warnline');
      pane.appendChild(warn);
      pane.appendChild(el('div', 'step', '2. Set them'));
      const form = el('div', 'pick-form');
      pane.appendChild(form);
      const paint = () => {
        for (const [k, b] of btns) b.setAttribute('aria-pressed', picked.has(k) ? 'true' : 'false');
        const list = E.list.filter((x) => picked.has(String(x.ifx)));
        summary.textContent = list.length
          ? nOf(list.length, 'port') + ': ' + (list.length > 6 ? list.slice(0, 6).map((x) => x.name).join(', ') + ' and ' + (list.length - 6) + ' more' : list.map((x) => x.name).join(', '))
          : 'No ports picked yet. Click ports above.';
        const risky = cfg.risky ? list.filter((x) => x.uplink) : [];
        warn.hidden = !risky.length;
        warn.textContent = risky.length ? risky.map((x) => x.name).join(', ') + ' ' + cfg.risky : '';
        clear(form);
        if (!list.length) { form.appendChild(el('div', 'card-sub', 'Pick at least one port above.')); return; }
        buildBulkForm(s, cfg.form, list, form, close);
      };
      paint();
    } }], [], { wide: true, sub: s.sysName || s.host });
  }

  // ---------- Maintain: the configuration files ----------

  /** Unsaved changes and Versions: the configuration compare (13-config.js) in a card. */
  function paintCfgFiles(s, body, p) {
    if (s.cfgBody && s.cfgBody.parentNode !== body) { clear(body); body.appendChild(s.cfgBody); }
    const page = pageKey(s);
    const acts = [];
    if (page === 'config' && s.target) {
      const save = el('button', 'btn head-btn primary', 'Save to startup');
      save.type = 'button';
      save.disabled = !switchSaysUnsaved(s) || s.reachable === false;
      withConfirm(save, () => syncConfigs(s), { danger: true, confirmText: 'Tap again to overwrite startup' });
      acts.push(save);
    }
    setHeadActions(p, acts);
  }

  /** Opening Unsaved changes or Versions: show the right view, and fetch what it needs. */
  function loadConfigPage(s) {
    if (!s.target) return;
    if (s.page === 'cfghist') {
      s.cfgView = 'history';
      loadConfigHistory(s);
      return;
    }
    if (s.page !== 'config') return;
    if (s.cfgView === 'history') s.cfgView = s.cfgDiff ? 'diff' : 'running';
    const have = s.docs && s.docs.running && s.docs.startup;
    if (!s.cfgBusy && !s.cfgSaving && (!have || s.cfgStale || switchSaysUnsaved(s))) {
      s.cfgPendingFromTool = false;
      fetchConfigs(s, true).then(() => { if (s.cfgDiff) { s.cfgView = 'diff'; repaintConfig(s); } });
    } else repaintConfig(s);
  }

  /** Backup and tech-support: download running or startup, collect and read show tech-support. */
  function paintBackup(s, body) {
    clear(body);
    const h = s.health;
    const row = (title, desc, btns) => {
      const r = el('div', 'act-row');
      const t = el('div', 'act-text');
      t.appendChild(el('b', null, title));
      t.appendChild(el('div', 'd', desc));
      r.appendChild(t);
      const a = el('div', 'act-btns');
      for (const b of btns) if (b) a.appendChild(b);
      r.appendChild(a);
      body.appendChild(r);
    };
    const mk = (label, fn, cls, busy, title) => {
      const b = el('button', 'btn ' + (cls || ''), busy || label);
      b.type = 'button';
      if (title) b.title = title;
      if (busy || !s.target) b.disabled = true; else b.addEventListener('click', fn);
      return b;
    };
    const unsaved = !!h && switchSaysUnsaved(s);
    row('Download the configuration', unsaved
      ? 'Reads the file from the switch over TFTP and saves it on this computer. Running and startup differ, so there are two.'
      : 'Reads the file from the switch over TFTP and saves it on this computer. Running and startup are the same.', unsaved
      ? [mk('Download running-config', () => backupConfig(s, 'running'), 'primary', s.cfgBusy), mk('Download startup-config', () => backupConfig(s, 'startup'), '', s.cfgBusy)]
      : [mk('Download config', () => backupConfig(s, 'running'), 'primary', s.cfgBusy)]);
    row('show tech-support', 'Everything the switch can report about itself, in one long text, read over SSH. Opens in a viewer you can search.',
      [mk(s.tech ? 'Read again' : 'Read and open', () => startTechCollect(s), s.tech ? '' : 'primary', s.techBusy, 'Runs show tech-support over SSH'),
        s.tech ? mk('Open', () => openOverlay(s, 'techOverlay'), 'primary') : null]);
  }

  // ---------- Diagnostics: Ping ----------

  function paintPing(s, body) {
    if (body.firstChild) return;
    const box = el('div', 'set-ctl');
    const addr = textInput((s._ping && s._ping.addr) || '', '10.0.0.1');
    addr.setAttribute('aria-label', 'Address');
    const go = el('button', 'btn primary', 'Ping');
    go.type = 'button';
    box.appendChild(addr);
    box.appendChild(go);
    body.appendChild(field('Address', box));
    const out = el('div', 'ping-out');
    body.appendChild(out);
    const run = async () => {
      const a = addr.value.trim();
      if (!a || !s.target) return;
      s._ping = { addr: a };
      clear(out);
      const t = el('table', 'data-table');
      t.innerHTML = '<thead><tr><th>Try</th><th>Answer</th><th>Time</th></tr></thead>';
      const tb = el('tbody');
      t.appendChild(tb);
      out.appendChild(t);
      go.disabled = true;
      for (let i = 1; i <= 3; i++) {
        let r;
        try { r = await apiPost('/api/ping', { target: Object.assign({}, s.target, { host: a }) }); } catch (e) { r = { ok: false, body: { error: e.message } }; }
        const b = (r && r.body) || {};
        const tr = el('tr');
        tr.appendChild(el('td', null, String(i)));
        tr.appendChild(el('td', null, b.reachable ? 'Answered' : 'No answer' + (b.error ? ': ' + b.error : '')));
        tr.appendChild(el('td', 'mono', b.ms != null ? b.ms + ' ms' : '—'));
        tb.appendChild(tr);
      }
      go.disabled = false;
    };
    go.addEventListener('click', run);
    addr.addEventListener('keydown', (e) => { if (e.key === 'Enter') run(); });
  }

  // ---------- Connection: how often the full read runs ----------

  function initPages(s) {
    const sel = s.pane.querySelector('.f-reading');
    if (!sel) return;
    s.readingSelect = sel;
    for (const [v, t] of [[60, 'Every minute'], [300, 'Every 5 minutes'], [900, 'Every 15 minutes'], [1800, 'Every 30 minutes'], [3600, 'Every hour']]) {
      const o = el('option', null, t); o.value = String(v); sel.appendChild(o);
    }
    sel.value = String(s.interval || DEFAULT_INTERVAL);
    sel.addEventListener('change', () => {
      s.interval = Number(sel.value) || DEFAULT_INTERVAL;
      saveLayout(s);
      saveState();
      toast('The switch is now read in full ' + sel.options[sel.selectedIndex].text.toLowerCase() + '.', 'ok');
    });
  }

  // ---------- Find (Ctrl K) ----------

  /** Everything Find can go to on the open switch: pages, cards, ports and VLANs. */
  function findIndex(s) {
    const out = [];
    for (const g of NAV) for (const it of g.items) {
      const pages = it.kids ? it.kids : [[it.key, it.title]];
      for (const [k, t] of pages) {
        out.push({ label: t, where: g.group + (it.kids ? ', ' + it.title : ''), go: () => showPage(s, k) });
      }
    }
    for (const b of BUILTIN) {
      const pages = b.pages ? Object.keys(b.pages) : [b.page];
      for (const pg of pages) {
        const t = (b.pages && b.pages[pg] && b.pages[pg].title) || b.title;
        if (!PAGES[pg] || t === PAGES[pg].title) continue;
        out.push({ label: t, where: (navOf(pg) || {}).label || PAGES[pg].title, go: () => { showPage(s, pg); setTimeout(() => { const c = document.getElementById('card-b_' + b.key); if (c) c.scrollIntoView({ block: 'start' }); }, 50); } });
      }
    }
    const extra = [['Save to startup', 'config'], ['Download the configuration', 'cfgdl'], ['show tech-support', 'cfgdl'], ['Install firmware', 'firmware'],
      ['Time zone', 'system'], ['SNTP', 'system'], ['Local users', 'users'], ['SSH and Telnet', 'users'], ['Communities', 'snmp'], ['Notification recipients', 'snmp'],
      ['RADIUS', 'dot1x'], ['TACACS+', 'dot1x'], ['PortFast', 'stp'], ['BPDU guard', 'stp'], ['Static routes', 'ipv4'], ['Default gateway', 'ipv4'],
      ['Name servers', 'dns'], ['LLDP', 'portset'], ['CDP', 'portset'], ['Energy saving (EEE)', 'portset'], ['Error recovery', 'portset'], ['MAC address table', 'neighbors'],
      ['IGMP snooping', 'mcast'], ['MLD snooping', 'mcast'], ['Phone makers (OUI)', 'voice'], ['Trusted ports', 'dhcp'], ['ARP inspection', 'dhcp'], ['DHCP snooping', 'dhcp'],
      ['CoS to queue', 'qos'], ['DSCP to queue', 'qos'], ['Rate limit', 'qos'], ['Reboot later', 'reboot'], ['Wireshark capture', 'capture'], ['SSH', 'connection'], ['Console cable', 'connection'],
      ['SNMP sign-in', 'connection'], ['How often the switch is read', 'connection'], ['PoE', 'ports'], ['Shut down a port', 'ports']];
    for (const [t, pg] of extra) {
      const where = (navOf(pg) || {}).label || PAGES[pg].title;
      if (!out.some((o) => o.label === t && o.where === where)) out.push({ label: t, where, go: () => showPage(s, pg) });
    }
    if (s.health && (s.health.interfaces || []).length) {
      try {
        for (const x of epPorts(s).list) {
          const said = String(cellValue(x.r.rlifPresentAlias) || '').trim();
          out.push({ label: x.name + (said ? '  ' + said : ''), where: 'Port, ' + x.st.word, go: () => openPortDetail(s, x.detail) });
        }
      } catch (e) { /* no ports yet */ }
      for (const v of s.health.vlans || []) out.push({ label: 'VLAN ' + vlanLabel(s, v.index), where: 'VLANs, All VLANs', go: () => showPage(s, 'vlans') });
    }
    return out;
  }

  const findEl = (() => {
    const back = el('div', 'palette');
    back.setAttribute('role', 'dialog');
    back.setAttribute('aria-label', 'Find');
    const box = el('div', 'box');
    const input = el('input');
    input.type = 'text';
    input.placeholder = 'Type a setting, a port like gi1/0/3, or a VLAN';
    input.setAttribute('autocomplete', 'off');
    input.setAttribute('aria-label', 'Find');
    const list = el('ul');
    list.setAttribute('role', 'listbox');
    box.appendChild(input);
    box.appendChild(list);
    back.appendChild(box);
    document.body.appendChild(back);
    return { back, input, list };
  })();

  function openFind() {
    const s = activeId && switches.get(activeId);
    const all = s && s.subMode === 'ready' ? findIndex(s) : [];
    let shown = [], at = 0;
    const paint = () => {
      const q = findEl.input.value.trim().toLowerCase();
      shown = (q ? all.filter((x) => (x.label + ' ' + x.where).toLowerCase().includes(q)) : all.filter((x) => !/^Port,/.test(x.where))).slice(0, 40);
      at = Math.min(at, Math.max(0, shown.length - 1));
      clear(findEl.list);
      if (!shown.length) { findEl.list.appendChild(el('li', 'none', all.length ? 'Nothing matches.' : 'Add a switch first.')); return; }
      shown.forEach((x, i) => {
        const li = el('li', i === at ? 'on' : null);
        li.setAttribute('role', 'option');
        li.appendChild(el('b', null, x.label));
        li.appendChild(el('span', null, x.where));
        li.addEventListener('click', () => pick(i));
        findEl.list.appendChild(li);
      });
    };
    const close = () => { findEl.back.classList.remove('open'); document.removeEventListener('keydown', key, true); };
    const pick = (i) => { const x = shown[i]; close(); if (x) x.go(); };
    const key = (e) => {
      if (e.key === 'Escape') { e.preventDefault(); close(); return; }
      if (e.key === 'ArrowDown') { e.preventDefault(); at = Math.min(shown.length - 1, at + 1); paint(); return; }
      if (e.key === 'ArrowUp') { e.preventDefault(); at = Math.max(0, at - 1); paint(); return; }
      if (e.key === 'Enter') { e.preventDefault(); pick(at); }
    };
    findEl.input.value = '';
    findEl.input.oninput = () => { at = 0; paint(); };
    findEl.back.onclick = (e) => { if (e.target === findEl.back) close(); };
    document.addEventListener('keydown', key, true);
    findEl.back.classList.add('open');
    paint();
    setTimeout(() => findEl.input.focus(), 0);
  }
  document.getElementById('find-open').addEventListener('click', openFind);
  document.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && String(e.key).toLowerCase() === 'k') { e.preventDefault(); openFind(); }
  });

  // ---------- light and dark ----------

  // The page follows the computer's light or dark setting until someone
  // picks one; the pick is remembered in this browser only.
  (() => {
    const root = document.documentElement;
    let saved = null;
    try { saved = localStorage.getItem('sbs-theme'); } catch (e) { saved = null; }
    if (saved === 'light' || saved === 'dark') root.dataset.theme = saved;
    document.getElementById('theme-toggle').addEventListener('click', () => {
      const dark = root.dataset.theme ? root.dataset.theme === 'dark' : !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
      root.dataset.theme = dark ? 'light' : 'dark';
      try { localStorage.setItem('sbs-theme', root.dataset.theme); } catch (e) { /* this browser keeps nothing */ }
      if (typeof topoRebuild === 'function' && topoTabActive) topoRebuild(false);
    });
  })();
