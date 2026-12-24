  // =================================================================
  // 17-snmp-config.js: SNMP configuration (communities, groups, users,
  // notification recipients); first-run SNMP setup.
  // =================================================================

  // SNMP configuration is a keyed panel (standard B1b) whose rows come from its
  // own loader instead of health.js. Its data is a computed view on the server
  // (/api/snmp-config joins the community, VACM and target tables and probes
  // what this credential may do), and a load is ~35 walks, about the whole pps
  // budget (B5a), so it is read on demand once per visit, never on the health
  // cycle. Everything else is the keyed-panel pattern: a B2 skeleton, mountInto
  // tables with stable keys, counts refreshed in place, and a write that
  // re-reads only its own section and reconciles.
  //
  // s._snmp = { data, fetchedAt, loading, editable }. data holds one reply per
  // action below; data.error is set when the local server could not be reached.
  // editable (a full SNMP Admin credential) is also read by the AAA panel.

  // The section reads, in load order, and where each lands in s._snmp.data.
  const SNMP_LISTS = [['recipients', 'recips'], ['communities', 'comms'], ['groups', 'groups'],
    ['users', 'users'], ['target-check', 'tcheck'], ['views', 'views']];

  async function snmpCfgPost(s, action, extra) {
    const { body } = await apiPost('/api/snmp-config/' + action, Object.assign({ target: s.target }, extra || {}));
    return body || { ok: false, error: 'no reply from the local server' };
  }

  // Load everything. The reads go ONE AT A TIME, not in parallel: each opens
  // its own SNMP session on the server and walks several tables, and a C1300's
  // agent handles concurrent sessions badly, especially right after a VACM or
  // community change. Returns the in-flight promise if a load is running.
  function snmpLoad(s) {
    s._snmp = s._snmp || {};
    const st = s._snmp;
    if (st.loading) return st.loading;
    st.fetchedAt = Date.now();
    st.liveAt = Date.now();
    st.loading = (async () => {
      const d = {};
      try { d.access = await snmpCfgPost(s, 'access'); }
      catch (e) { st.data = { error: 'Lost contact with the local server: ' + e.message }; st.editable = false; return; }
      st.editable = !!(d.access.ok && d.access.level === 'full');
      // A credential that cannot read the config tables gets only the banner.
      if (!(d.access.ok && d.access.level === 'limited')) {
        for (const [action, k] of SNMP_LISTS) d[k] = await snmpCfgPost(s, action).catch(() => null);
      }
      st.data = d;
    })().finally(() => { st.loading = null; snmpRepaint(s); });
    return st.loading;
  }
  // Once per visit: on open, unless a load is running or ran in the last 30 s.
  function ensureSnmpLoaded(s) {
    if (!s.target) return;
    const st = s._snmp || {};
    if (st.data && st.collected) return;            // the snapshot carries it (adoptCollectedModules)
    if (st.loading || Date.now() - (st.fetchedAt || 0) < 30000) return;
    snmpLoad(s);
  }
  // After a write: re-read only the sections it touched (plus the target
  // integrity check when recipients or communities changed, since those own
  // target rows), then reconcile. Returns a promise for a write's settle.
  async function snmpRefresh(s, names) {
    const st = s._snmp;
    if (!st || !st.data || st.data.error) return snmpLoad(s);
    st.liveAt = Date.now();      // newer than any snapshot taken before this write
    const want = names.slice();
    if (want.some((n) => n === 'recipients' || n === 'communities')) want.push('target-check');
    for (const [action, k] of SNMP_LISTS) {
      if (want.indexOf(action) !== -1) st.data[k] = await snmpCfgPost(s, action).catch(() => null);
    }
    snmpRepaint(s);
  }
  function snmpRepaint(s) {
    const p = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === 'snmpcfg');
    if (!p || !p._body || p.collapsed) return;
    if (!reconcilePanelInPlace(s, p)) repaintPanel(s, 'snmpcfg');
  }

  // One write: POST the apply action and normalise the reply for
  // runButtonAction. s.writeBusy holds health refreshes off the switch while
  // the write runs.
  async function snmpWrite(s, action, payload) {
    s.writeBusy = true;
    try {
      const j = await snmpCfgPost(s, action, payload);
      if (!j.ok) return { ok: false, error: j.error || 'the switch rejected it' };
      const r = j.applied;
      if (r && !r.ok) {
        const bad = (r.log || []).find((x) => !x.ok);
        return { ok: false, error: (bad && bad.detail) || 'the switch rejected it' };
      }
      return { ok: true, found: j.found };
    } catch (e) {
      return { ok: false, error: 'lost contact with the local server: ' + e.message };
    } finally { s.writeBusy = false; }
  }

  // A two-tap Delete for a table row (B6): spins until the section is re-read.
  /** Why a notification row is broken, in words: the server's reason names SNMP-TARGET-MIB parts. */
  function badTargetWords(reason) {
    const r = String(reason || '');
    if (/byte/i.test(r)) return 'The address is the wrong length for its type';
    if (/missing/i.test(r)) return 'The address has no type';
    if (/unrecognised/i.test(r)) return 'The address is of a type the switch does not know';
    return sentenceCase(r);
  }

  function snmpDeleteCell(s, label, action, payload, sections, title, confirm) {
    return { cellNode: actGroup([actBtnConfirm(label === 'Remove row' ? 'Remove' : 'Delete', (e) => {
      runButtonAction(e.currentTarget, {
        failLabel: label,
        run: () => snmpWrite(s, action, payload),
        ok: (r) => r && r.ok,
        error: (r) => (r && r.error) || 'the switch rejected it',
        onApplied: () => markConfigDirty(s),
        settle: () => snmpRefresh(s, sections)
      });
    }, 'danger', title, confirm)]), sig: 'del' };
  }

  // The panel (standard B2): scaffolding on a full paint only; keyed tables
  // through mountInto on every pass; counts and notes in stable nodes.
  function paintSnmpPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Add SNMP credentials for this switch first.')); return; }
    if (!s._ktReconcile) ensureSnmpLoaded(s);
    const d = s._snmp && s._snmp.data;
    if (!d) {
      if (!s._ktReconcile) { body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); p._snmpWaiting = true; }
      return;
    }
    // What this credential may do decides the whole layout, so a change of it
    // (or the first data arriving) is structural.
    const access = d.access || {};
    const mode = d.error ? 'error' : (access.ok ? access.level : 'unknown');
    if (s._ktReconcile && (p._snmpWaiting || p._snmpMode !== mode)) { s._ktStructural = true; return; }
    p._snmpWaiting = false;
    p._snmpMode = mode;
    if (!s._ktReconcile) { p._snmpNotes = {}; p._snmpSubs = {}; }

    if (mode === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError(d.error))); return; }
    // Access banner: shown unless the credential is a full SNMP Admin.
    if (!s._ktReconcile) {
      if (mode === 'unknown') {
        body.appendChild(errLine('Could not check what this credential may change: ' + (access.error || 'no answer') + '.'));
      } else if (mode !== 'full') {
        const banner = el('div', 'snmp-access-banner ' + (mode === 'limited' ? 'warn' : 'info'));
        banner.appendChild(el('span', 'snmp-access-icon', mode === 'limited' ? '\u26a0' : '\u2139'));
        p._snmpBanner = el('span', '', '');
        banner.appendChild(p._snmpBanner);
        body.appendChild(banner);
      }
    }
    if (p._snmpBanner) p._snmpBanner.textContent = access.summary || '';
    if (mode === 'limited') return;
    const editable = mode === 'full';

    // Design v3: a sub-heading, its note kept for updates, its add button at the right.
    const section = (name, title, addLabel, onAdd) => {
      if (s._ktReconcile) return;
      const sh = subHead(title, '', addLabel && editable ? headBtn('+ ' + addLabel, onAdd) : null);
      p._snmpNotes[name] = sh.note;
      body.appendChild(sh.node);
    };
    const note = (name, text) => { const n = p._snmpNotes[name]; if (n) n.textContent = text; };
    // A muted line under a heading, kept in a stable node.
    const sub = (name, text) => {
      if (!s._ktReconcile) { p._snmpSubs[name] = el('div', 'card-sub', ''); body.appendChild(p._snmpSubs[name]); }
      const n = p._snmpSubs[name]; if (n) { n.textContent = text || ''; n.style.display = text ? '' : 'none'; }
    };
    const emptyNote = (msg) => { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', msg)); };
    const count = (n, one, many) => n + ' ' + (n === 1 ? one : many);
    const act = editable ? [''] : [];

    // ---- Malformed target rows (only when there are any) ----
    const bad = (d.tcheck && d.tcheck.ok && d.tcheck.bad) || [];
    if (bad.length) {
      section('bad', 'Broken notification recipients');
      note('bad', count(bad.length, 'recipient', 'recipients'));
      if (!s._ktReconcile) {
        const warn = el('div', 'snmp-access-banner warn');
        warn.appendChild(el('span', '', 'These recipients have an address the switch cannot read. ' +
          'They cause the switch\u2019s %SNMP-F-BADTDOMAIN fault and can crash configuration saves. ' +
          'They are usually left behind by an interrupted write, and removing them is safe.'));
        body.appendChild(warn);
      }
      mountInto(body, s, p, 'snmp:bad', ['Recipient', 'Problem'].concat(act),
        bad.map((b) => ({ key: 'bad:' + b.index, cells: [{ v: b.name, mono: true }, { v: badTargetWords(b.reason) }]
          .concat(editable ? [snmpDeleteCell(s, 'Remove', 'target-row-delete-apply', { key: { destroyOid: b.destroyOid } }, ['target-check'], 'Remove this broken recipient')] : []) })));
    }

    // In the switch's order: Groups, Users, Communities, then Notification Recipients.
    // The credential this app connects with cannot be deleted (the switch
    // refuses, and it would cut the app off), so its row shows the standard
    // lock with the reason instead of offering Delete (B6).
    const editBtn = (open, title) => actBtn('Edit', open, null, title);
    // Edit and Delete in one group; a row this app signs in with keeps both
    // greyed with the reason.
    const rowActs = (row, edit, del) => {
      const g = del && !row.inUse ? del.cellNode : actGroup([]);
      if (row.inUse) {
        const d1 = actBtn('Delete', () => {}, 'danger', 'This app connects to the switch with this credential, so it cannot be deleted here.');
        d1.disabled = true; g.appendChild(d1);
      }
      if (edit) g.insertBefore(edit, g.firstChild);
      return { cellNode: g, sig: (row.inUse ? 'locked' : 'del') + (edit ? 'e' : '') };
    };

    // ---- Views (49-snmp-views.js) ----
    const vd = d.views;
    section('view', 'View Table', 'Add view', () => openSnmpViewForm(s));
    if (!vd || !vd.ok) { note('view', ''); emptyNote('Views unavailable.'); }
    else {
      note('view', count((vd.views || []).length, 'view', 'views'));
      mountInto(body, s, p, 'snmp:view', ['View name', 'Object ID subtree', 'Object ID subtree view'].concat(act), snmpViewRows(s, vd.table || [], editable),
        { filter: [{ label: 'View Name', kind: 'select', col: 'View name' }] });
    }

    // ---- SNMPv3 groups ----
    const gd = d.groups;
    section('grp', 'Group Table', 'Add group', () => openSnmpGroupForm(s, null));
    if (!gd || !gd.ok) { note('grp', ''); emptyNote('Groups unavailable.'); }
    else {
      const groups = gd.groups || [];
      note('grp', count(groups.length, 'group', 'groups'));
      const vcells = (views, lvl) => { const v = (views || {})[lvl] || {}; return ['read', 'write', 'notify'].map((k) => ({ v: v[k] || '\u2014' })); };
      if (!groups.length) emptyNote('No SNMPv3 groups found.');
      else mountInto(body, s, p, 'snmp:grp', ['Group name', 'Security model', 'Read', 'Write', 'Notify', 'Read', 'Write', 'Notify', 'Read', 'Write', 'Notify'].concat(act),
        groups.map((g) => ({ key: 'grp:' + g.group, cells: [
          { v: g.group, mono: true }, { v: 'SNMPv3' }, ...vcells(g.views, 'noAuthNoPriv'), ...vcells(g.views, 'authNoPriv'), ...vcells(g.views, 'authPriv')]
          .concat(editable ? [rowActs({}, editBtn(() => openSnmpGroupForm(s, g.group), 'Change this group’s views'))] : []) })),
        { groups: [['', 2], ['No Authentication Views', 3], ['Authentication Views', 3], ['Privacy Views', 3]].concat(editable ? [['', 1]] : []) });
    }

    // ---- SNMPv3 users ----
    const ud = d.users;
    section('usr', 'User Table');
    if (!ud || !ud.ok) { note('usr', ''); emptyNote('Users unavailable.'); }
    else {
      const users = ud.users || [];
      note('usr', count(users.length, 'user', 'users'));
      sub('usr', 'Add SNMPv3 users on the switch\u2019s web page; here they can be deleted.');
      if (!users.length) emptyNote('No SNMPv3 users found.');
      else mountInto(body, s, p, 'snmp:usr', ['User name', 'Group name', 'Engine ID', 'Authentication method', 'Privacy method', 'Status'].concat(act),
        users.map((u) => ({ key: 'usr:' + (u.key ? u.key.index : u.name), cells: [
          { v: u.name, mono: true }, { v: u.group || '\u2014' }, { v: String(u.engineId || '').replace(/:/g, '') || '\u2014', mono: true }, { v: sentenceCase(u.auth) }, { v: sentenceCase(u.priv) }, { v: sentenceCase(u.status) }]
          .concat(editable ? [rowActs(u, null, u.key ? snmpDeleteCell(s, 'Delete user', 'user-delete-apply', { key: u.key }, ['users'], 'Delete this user') : null)] : []) })));
    }

    // ---- Communities ----
    // Traps and Status are not shown: Traps is only filled for the legacy
    // station-restricted community table (unused here), and a community is
    // either present or deleted.
    const cd = d.comms;
    section('comm', 'Community Table', 'Add community', () => openSnmpCommunityForm(s, null));
    if (!cd || !cd.ok) { note('comm', ''); emptyNote('Communities unavailable.'); }
    else {
      const comms = cd.communities || [];
      note('comm', count(comms.length, 'community', 'communities'));
      if (!comms.length) emptyNote('No communities found.');
      else mountInto(body, s, p, 'snmp:comm', ['SNMP management station', 'Community type', 'Community string', 'Access mode', 'View name', 'Group name'].concat(act),
        comms.map((c) => {
          const key = 'comm:' + (c.key ? c.key.source + ':' + c.key.index : c.community);
          const edit = editable && c.key ? editBtn(() => openSnmpCommunityForm(s, key), 'Change this community’s access') : null;
          return { key, cells: [!c.station || c.station === 'any' ? { v: 'All' } : { v: snmpAddrText(s, c.station, c.ifIndex), mono: true }, { v: c.group ? 'Advanced' : 'Basic' }, { v: c.community, mono: true },
            { v: c.group ? '' : c.access || '\u2014' }, { v: c.group ? '' : c.view || '\u2014' }, { v: (c.group || '').replace(/^G_/, '') }]
            .concat(editable ? [rowActs(c, edit, c.key ? snmpDeleteCell(s, 'Delete community', 'community-delete-apply', { key: c.key }, ['communities'], 'Delete this community') : null)] : []) };
        }));
    }

    // ---- Trap Settings ----
    const failTraps = d.recips && d.recips.auth_failure_traps;
    const known = /^(en|dis)abled$/i.test(failTraps || '');
    const trapsOn = /^enabled$/i.test(failTraps || '');
    section('traps', 'Trap Settings');
    mountSettings(body, s, p, 'snmp:traps', [
      settingRow('authtraps', 'Authentication notifications', 'Sends a trap when someone asks the switch for SNMP with a wrong community or sign-in.',
        !known ? { v: 'Not reported' } : (!editable ? { v: trapsOn ? 'Enabled' : 'Disabled' } : toggleCell(trapsOn, (btn) => setAuthTraps(s, btn, !trapsOn), { label: 'Authentication notifications' })))
    ]);

    // ---- Notification recipients: one page for SNMPv1 and 2, one for SNMPv3 ----
    const rd = d.recips;
    if (editable && !s._ktReconcile) panelEnsure(s, 'ipv6');
    for (const v3 of [false, true]) {
      const id = v3 ? 'rcp3' : 'rcp';
      const src = rd && rd.sources;
      if (src) {
        section(id + 'src', 'Notification Recipients SNMPv' + (v3 ? '3' : '1,2'));
        const write = (btn, body2, label) => runButtonAction(btn, {
          failLabel: label,
          run: () => sidePost('/api/source-interface', Object.assign({ target: s.target }, body2)),
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => markConfigDirty(s),
          settle: () => snmpRefresh(s, ['recipients'])
        });
        mountSettings(body, s, p, 'snmp:' + id + 'src', [4, 6].flatMap((v) => [['informs', 'Informs'], ['traps', 'Traps']].map(([app, word]) =>
          sourceIfRow(s, app + v, word + ' IPv' + v + ' source interface', app, v, src[app], editable, write))));
      }
      section(id, v3 ? 'Notification Recipient Table SNMPv3' : 'Notification Recipient Table', 'Add recipient', () => openSnmpRecipientForm(s, v3));
      if (!rd || !rd.ok) { note(id, ''); emptyNote('Recipients unavailable.'); continue; }
      const recips = (rd.recipients || []).filter((r) => /3/.test(String(r.version)) === v3);
      if (s._ktReconcile && p['_' + id] !== !!recips.length) { s._ktStructural = true; return; }
      p['_' + id] = !!recips.length;
      if (!recips.length) { emptyNote('No one is sent SNMPv' + (v3 ? '3' : '1 or SNMPv2') + ' notifications.'); continue; }
      // Status only when a recipient is not working: "Active" on every row says nothing.
      const odd = recips.some((r) => r.status && !/^active$/i.test(r.status));
      mountInto(body, s, p, 'snmp:' + id, ['Recipients IP', 'UDP port', 'Notification type', 'Timeout', 'Retries'].concat(v3 ? ['User name', 'Security level'] : ['Community string', 'Notification version'], ['Filter name'], odd ? ['Status'] : [], act),
        recips.map((r) => ({ key: 'rcp:' + (r.key ? r.key.source + ':' + r.key.index : r.name), cells: [
          { v: snmpAddrText(s, r.address, r.ifIndex), mono: true }, { v: r.port, mono: true }, { v: sentenceCase(r.type) },
          ...(/inform/.test(r.type) ? [{ v: r.timeout_s == null ? '' : String(r.timeout_s), mono: true }, { v: r.retries == null ? '' : String(r.retries), mono: true }] : [{ v: 'N/A' }, { v: 'N/A' }]),
          { v: r.security_name, mono: true }]
          .concat(v3 ? [{ v: r.security_level }] : [{ v: r.version }], [{ v: r.filter || '' }], odd ? [{ v: sentenceCase(r.status) }] : [])
          .concat(editable ? [r.key ? rowActs({}, editBtn(() => openSnmpRecipientForm(s, v3, r.key), 'Change this recipient\u2019s settings'),
            snmpDeleteCell(s, 'Delete recipient', 'recipient-delete-apply', { key: r.key }, ['recipients'], 'Delete this recipient')) : { v: '' }] : []) })));
    }
  }

  // Authentication Notifications (SNMPv2-MIB snmpEnableAuthenTraps).
  function setAuthTraps(s, btn, on) {
    return runButtonAction(btn, {
      failLabel: 'Authentication notifications',
      run: () => snmpSetResult(s, { oid: '1.3.6.1.2.1.11.30.0', type: 'Integer', value: on ? 1 : 2 }),
      ok: (r) => bulkOk(r).ok,
      error: (r) => bulkOk(r).error,
      onApplied: () => markConfigDirty(s),
      settle: () => snmpRefresh(s, ['recipients'])
    });
  }

  // ---- Forms (standard A5/B6/B8) ----
  // Each opens in the tabbed pop-out (Esc closes), lays its fields out with
  // formSection + field, applies on one tap through runButtonAction, shows a
  // failure as the red line under the button, and closes once the section has
  // been re-read. Lists they offer (communities, views) come from the load.
  function snmpForm(s, title, tab, build) {
    openTabbedPopout(s, title, [{ label: tab, fill: (pane, close) => build(pane, close) }], []);
  }
  function snmpSubmit(s, ev, msg, failLabel, spinLabel, action, payload, sections, close) {
    runButtonAction(ev.currentTarget, {
      failLabel, spinLabel,
      run: () => snmpWrite(s, action, payload),
      ok: (r) => r && r.ok,
      error: (r) => { const e = (r && r.error) || 'the switch rejected it'; clear(msg); msg.appendChild(errLine(failLabel + ' failed: ' + e)); return e; },
      onApplied: (r) => {
        markConfigDirty(s);
        if (r.found) toast(r.found.name + ' is ' + r.found.address + ' in ' + r.found.from + '. The switch sends to that address.', 'ok');
      },
      settle: () => snmpRefresh(s, sections).then(() => close())
    });
  }
  const snmpView = (s) => ((s._snmp && s._snmp.data && s._snmp.data.views && s._snmp.data.views.views) || []);
  const SNMP_ACCESS = [{ label: 'Read Only', value: 'read-only' }, { label: 'Read Write', value: 'read-write' }, { label: 'SNMP Admin', value: 'snmp-admin' }];

  /** A section of these forms, one field under another on a phone. */
  const snmpSection = (title) => { const f = formSection(title); f.body.classList.add('form-col'); return f; };
  /** A field with its help line under it. */
  function snmpField(label, node, hint) {
    const f = field(label, node);
    if (hint) f.appendChild(el('span', 'set-hint', hint));
    return f;
  }

  /**
   * The address of a recipient or a management station, as the switch's
   * pages ask for it: IP version, IPv6 address type, link local interface,
   * then the address. opts: { title } the address field's label; { names }
   * adds Server definition, by IP address or by name (looked up when added).
   * Returns { nodes, box, show(on), read() } - read() gives { cfg } with the
   * server's by, ip, ipVersion and ifIndex, or { error }.
   */
  function snmpAddress(s, opts) {
    const by = wordsInput([{ label: 'By IP address', value: 'ip' }, { label: 'By name', value: 'name' }], 'ip');
    const ver = wordsInput([{ label: 'Version 6', value: '6' }, { label: 'Version 4', value: '4' }], '4');
    const type = wordsInput([{ label: 'Link Local', value: 'll' }, { label: 'Global', value: 'global' }], 'global');
    const ll = selectInput(v6Interfaces(s).map((x) => ({ label: x.name, value: String(x.ifIndex) })), '');
    const box = textInput('');
    box.maxLength = 158; box.autocomplete = 'off';
    const byF = opts.names ? field('Server definition', by) : null;
    const verF = field('IP version', ver), typeF = field('IPv6 address type', type);
    const llF = snmpField('Link local interface', ll, 'The interface the address is on.');
    const boxF = snmpField(opts.title, box, 'The switch keeps the address it finds, not the name. The name is looked up when you add it: first in the switch\u2019s host mapping, then by the computer this app runs on.');
    const nameHint = boxF.lastChild;
    let shown = true;
    const sync = () => {
      const name = by.value === 'name', six = ver.value === '6' && !name, local = six && type.value === 'll';
      if (byF) byF.hidden = !shown;
      verF.hidden = !shown || name; typeF.hidden = !shown || !six; llF.hidden = !shown || !local; boxF.hidden = !shown;
      nameHint.hidden = !name;
      box.placeholder = name ? 'nms.example.com' : (six ? (local ? 'fe80::1' : '2001:db8::1') : '192.0.2.50');
    };
    for (const x of [by, ver, type]) x.addEventListener('change', sync);
    sync();
    return {
      nodes: [byF, verF, typeF, llF, boxF].filter(Boolean), box,
      show: (on) => { shown = on; sync(); },
      read: () => {
        const ip = box.value.trim();
        if (by.value === 'name') return ip ? { cfg: { by: 'name', ip } } : { error: 'Enter the recipient\u2019s name.' };
        if (ver.value !== '6') return ipv4ToHex(ip) ? { cfg: { ip } } : { error: 'Enter a valid IPv4 address.' };
        if (!ipv6ToHex(ip)) return { error: 'Enter a valid IPv6 address.' };
        const isLocal = /^fe[89ab]/i.test(ip), local = type.value === 'll';
        if (isLocal !== local) return { error: local ? 'A link local address starts with fe80.' : 'That is a link local address: choose Link Local, and its interface.' };
        if (local && !ll.value) return { error: 'Choose the interface the link local address is on.' };
        return { cfg: Object.assign({ ip, ipVersion: 6 }, local ? { ifIndex: Number(ll.value) } : {}) };
      }
    };
  }

  /** snmpAddress for a row being edited: its address shown, not changed. */
  function snmpFixed(title, text) {
    const box = textInput(text);
    box.disabled = true;
    return { nodes: [snmpField(title, box, 'To send to another address, add a recipient.')], box, read: () => ({ cfg: {} }) };
  }

  /** An address of a row: a link-local one with its interface. */
  const snmpAddrText = (s, addr, ifIndex) => addr + (ifIndex ? ' (' + l3Iface(s, ifIndex).name + ')' : '');

  /**
   * Notification filter: Enable, then the filter's name, picked from the ones
   * on the Notification Filter page. Returns { nodes, read() }.
   */
  function snmpFilterPick(s, current) {
    const on = enableBox(!!current, 'Notification filter');
    const pick = selectInput([], '');
    const nameF = snmpField('Filter name', pick, 'Filters are made on the Notification Filter page.');
    const fill = () => {
      const all = ((s._snmpFilters && s._snmpFilters.data && s._snmpFilters.data.filters) || []).map((f) => f.name);
      const names = Array.from(new Set(all.concat(current || []))).sort();
      const keep = pick.value || current;
      clear(pick);
      for (const n of names) { const o = el('option', '', n); o.value = n; pick.appendChild(o); }
      if (names.includes(keep)) pick.value = keep;
    };
    on.onChange(() => { nameF.hidden = !on.on(); });
    fill();
    if (s.target) panelLoad(s, 'snmpfilters').then(fill);
    return {
      nodes: [snmpField('Notification filter', on.node, 'Sends the recipient only the notifications the filter lets through.'), nameF],
      read: () => {
        if (!on.on()) return { filter: '' };
        return pick.value ? { filter: pick.value } : { error: 'There is no notification filter to use. Add one on the Notification Filter page first.' };
      }
    };
  }

  // ---- Add / edit recipient ----
  // rowKey names the row to edit: everything but its address.
  function openSnmpRecipientForm(s, v3Page, rowKey) {
    const r = rowKey && s._snmp.data.recips.recipients.find((x) => x.key && x.key.index === rowKey.index);
    if (rowKey && !r) return;
    const at = r && snmpAddrText(s, r.address, r.ifIndex);
    snmpForm(s, r ? 'Recipient \u00b7 ' + at : 'Add notification recipient', 'Recipient', (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const comms = Array.from(new Set(((s._snmp.data.comms && s._snmp.data.comms.communities) || []).map((c) => c.community).concat(r && !v3Page ? r.security_name : []).filter(Boolean)));
      const addr = r ? snmpFixed('Recipient IP address/name', at) : snmpAddress(s, { title: 'Recipient IP address/name', names: true });
      const informs = !!r && /inform/.test(r.type);
      const port = numberBox((r && Number(r.port)) || 162, 1, 65535);
      const ntype = wordsInput([{ label: 'Traps', value: 'trap' }, { label: 'Informs', value: 'inform' }], informs ? 'inform' : 'trap');
      const version = wordsInput(v3Page ? [{ label: 'SNMPv3', value: '3' }] : [{ label: 'SNMPv1', value: '1' }, { label: 'SNMPv2', value: '2c' }], v3Page ? '3' : (r && /1/.test(r.version) ? '1' : '2c'));
      const community = selectInput(comms.length ? comms.map((c) => ({ label: c, value: c })) : [{ label: '(no communities found)', value: '' }], (r && r.security_name) || comms[0] || '');
      const users = (s._snmp.data.users && s._snmp.data.users.users) || [];
      const userNames = Array.from(new Set(users.map((u) => u.name).concat(r && v3Page ? r.security_name : []).filter(Boolean)));
      const user = selectInput(userNames.length ? userNames.map((u) => ({ label: u, value: u })) : [{ label: '(no SNMPv3 users found)', value: '' }], (r && v3Page && r.security_name) || userNames[0] || '');
      const level = wordsInput([{ label: 'No authentication', value: 'noAuthNoPriv' }, { label: 'Authentication', value: 'authNoPriv' }, { label: 'Privacy', value: 'authPriv' }], (r && v3Page && r.security_level) || 'authPriv');
      const timeout = numberBox(informs ? r.timeout_s : 15, 1, 300), retries = numberBox(informs ? r.retries : 3, 0, 255);
      const filter = snmpFilterPick(s, (r && r.filter) || '');

      const where = snmpSection('Recipient');
      for (const n of addr.nodes) where.body.appendChild(n);
      where.body.appendChild(numberField('UDP port', port, 162));
      where.body.appendChild(field('Notification type', ntype));
      where.body.appendChild(field('Notification version', version));
      const sec = snmpSection('Security');
      const commField = field('Community string', community);
      const userField = field('User name', user);
      const levelField = field('Security level', level);
      sec.body.appendChild(commField); sec.body.appendChild(userField); sec.body.appendChild(levelField);
      const inform = snmpSection('Inform');
      inform.body.appendChild(numberField('Timeout (sec)', timeout, 15));
      inform.body.appendChild(numberField('Retries', retries, 3));
      const filt = snmpSection('Filter');
      for (const n of filter.nodes) filt.body.appendChild(n);
      form.appendChild(where.sec); form.appendChild(sec.sec); form.appendChild(inform.sec); form.appendChild(filt.sec);
      const sync = () => {
        const v3 = version.value === '3';
        commField.style.display = v3 ? 'none' : '';
        userField.style.display = v3 ? '' : 'none';
        levelField.style.display = v3 ? '' : 'none';
        inform.sec.style.display = ntype.value === 'inform' ? '' : 'none';
        // Informs are SNMPv2's and SNMPv3's.
        const v1 = Array.from(version.options).find((o) => o.value === '1');
        if (v1) {
          if (ntype.value === 'inform' && version.value === '1') version.value = '2c';
          v1.disabled = ntype.value === 'inform';
        }
        // A level the user has no authentication or privacy for is not offered.
        const u = v3 && users.find((x) => x.name === user.value);
        const most = !u || u.priv !== 'none' ? 2 : (u.auth !== 'none' ? 1 : 0);
        Array.from(level.options).forEach((o, i) => { o.disabled = i > most; });
        if (level.selectedIndex > most) level.value = level.options[most].value;
      };
      user.addEventListener('change', sync);
      version.addEventListener('change', sync); ntype.addEventListener('change', sync); sync();

      // What the form asks for, or { error }.
      const read = () => {
        const a = addr.read();
        if (a.error) return a;
        const cfg = Object.assign({ port: port.value.trim(), ntype: ntype.value, version: version.value }, a.cfg);
        if (version.value === '3') {
          cfg.user = user.value; cfg.level = level.value;
          if (!cfg.user) return { error: 'Add an SNMPv3 user on the switch\u2019s web page first.' };
        } else {
          cfg.community = community.value;
          if (!cfg.community) return { error: 'Add a community first.' };
        }
        if (ntype.value === 'inform') { cfg.timeout = timeout.value; cfg.retries = retries.value; }
        const f = filter.read();
        if (f.error) return f;
        if (f.filter || r) cfg.filter = f.filter;
        return { cfg };
      };
      const before = r && JSON.stringify(read());
      const label = r ? 'Save recipient' : 'Add recipient';
      const { actions, apply, msg } = applyActions(r ? 'Save' : label);
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const { cfg, error } = read();
        if (error) { msg.appendChild(errLine(error)); return; }
        if (r && JSON.stringify({ cfg }) === before) { close(); return; }
        snmpSubmit(s, ev, msg, label, r ? 'Saving\u2026' : 'Adding\u2026', r ? 'recipient-modify-apply' : 'recipient-add-apply',
          r ? { key: r.key, cfg } : { cfg }, ['recipients'], close);
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      if (!r) addr.box.focus();
    });
  }

  // ---- Add / edit community ----
  // Editing changes only the access: the community string and station are
  // part of the row's identity, so they are shown but fixed.
  function openSnmpCommunityForm(s, rowKey) {
    const cd = s._snmp.data.comms || {};
    const comms = cd.communities || [];
    const c = rowKey ? comms.find((x) => 'comm:' + (x.key ? x.key.source + ':' + x.key.index : x.community) === rowKey) : null;
    if (rowKey && !c) return;
    snmpForm(s, c ? 'Community \u00b7 ' + c.community : 'Add SNMP community', 'Community', (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const views = snmpView(s);
      const where = snmpSection('SNMP management station');
      const sec = snmpSection('Community');
      const station = wordsInput([{ label: 'All', value: 'all' }, { label: 'User Defined', value: 'one' }], 'all');
      const addr = snmpAddress(s, { title: 'IP address' });
      if (c) {
        const box = textInput(c.station === 'any' ? 'All' : snmpAddrText(s, c.station, c.ifIndex)); box.disabled = true;
        where.body.appendChild(field('SNMP management station', box));
      } else {
        where.body.appendChild(snmpField('SNMP management station', station, 'Who may use the community: every device, or the one at this address.'));
        for (const n of addr.nodes) where.body.appendChild(n);
        const sync = () => addr.show(station.value === 'one');
        station.addEventListener('change', sync); sync();
      }
      const name = textInput(c ? c.community : '', 'community string');
      if (!c) name.maxLength = 32;
      // A new community string is a secret sent to the switch.
      const warn = c ? null : cleartextWarning(s, 'the community string');
      if (warn) sec.body.appendChild(warn);
      sec.body.appendChild(field('Community string', name));
      if (c) name.disabled = true;

      // Basic: its own access mode and view. Advanced: a group's.
      const curGroup = c && c.group ? c.group.replace(/^G_/, '') : '';
      const groups = Array.from(new Set((cd.groups || []).concat(curGroup || [])));
      const type = wordsInput([{ label: 'Basic', value: 'basic' }, { label: 'Advanced', value: 'advanced' }], curGroup ? 'advanced' : 'basic');
      const cur = c ? (/admin/i.test(c.access || '') ? 'snmp-admin' : (/write/i.test(c.access || '') ? 'read-write' : 'read-only')) : 'read-only';
      const access = wordsInput(SNMP_ACCESS, cur);
      const curView = c && c.view && c.view !== '\u2014' ? c.view : '';
      const viewOpts = [{ label: '(default for the mode)', value: '' }].concat(views.map((v) => ({ label: v, value: v })));
      if (curView && views.indexOf(curView) === -1) viewOpts.push({ label: curView + ' (current)', value: curView });
      const view = selectInput(viewOpts, curView);
      const group = selectInput(groups.map((g) => ({ label: g, value: g })), curGroup);
      const accessF = field('Access mode', access), viewF = field('View name', view);
      const groupF = snmpField('Group name', group, groups.length ? 'The group\u2019s views say what the community may read and change.'
        : 'No group on the switch takes SNMPv1 or SNMPv2. Add one on the switch\u2019s web page, under SNMP, Groups.');
      sec.body.appendChild(snmpField('Community type', type, 'Basic sets the access here. Advanced takes it from a group.'));
      for (const n of [accessF, viewF, groupF]) sec.body.appendChild(n);
      const sync = () => { const adv = type.value === 'advanced'; accessF.hidden = viewF.hidden = adv; groupF.hidden = !adv; };
      type.addEventListener('change', sync); sync();
      if (c) sec.body.appendChild(el('div', 'card-sub', 'To change the community string or station, delete the community and add it again.'));
      form.appendChild(where.sec); form.appendChild(sec.sec);

      const { actions, apply, msg } = applyActions(c ? 'Save' : 'Add community');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const no = (t) => msg.appendChild(errLine(t));
        const community = c ? c.community : name.value.trim();
        const cfg = { community };
        if (!c && station.value === 'one') {
          const a = addr.read();
          if (a.error) { no(a.error); return; }
          Object.assign(cfg, { station: 'one' }, a.cfg);
        }
        if (!community) { no('Enter a community string.'); return; }
        if (type.value === 'advanced') {
          if (!group.value) { no('An Advanced community needs a group.'); return; }
          Object.assign(cfg, { type: 'advanced', group: group.value });
        } else Object.assign(cfg, { access: access.value, view: view.value });
        if (c) snmpSubmit(s, ev, msg, 'Save community', 'Saving\u2026', 'community-modify-apply', { key: c.key, cfg }, ['communities'], close);
        else snmpSubmit(s, ev, msg, 'Add community', 'Adding\u2026', 'community-add-apply', { cfg }, ['communities'], close);
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      if (!c) name.focus();
    });
  }

  // ---- Add / edit group ----
  // A group sets the Read / Write / Notify view for each security level: one
  // row of three view pickers per level.
  function snmpViewSelect(views, current) {
    const opts = [{ label: '(none)', value: '' }].concat(views.map((v) => ({ label: v, value: v })));
    if (current && views.indexOf(current) === -1) opts.push({ label: current + ' (current)', value: current });
    return selectInput(opts, current || '');
  }
  function snmpLevelGrid(views, existing) {
    const wrap = el('div', 'snmp-levels');
    const cells = {};
    for (const [key, label] of [['noAuthNoPriv', 'No authentication'], ['authNoPriv', 'Authentication'], ['authPriv', 'Authentication and privacy']]) {
      const lv = (existing || {})[key] || {};
      wrap.appendChild(el('div', 'snmp-lvl-label', label));
      const row = el('div', 'snmp-lvl-row');
      const sels = { read: snmpViewSelect(views, lv.read), write: snmpViewSelect(views, lv.write), notify: snmpViewSelect(views, lv.notify) };
      row.appendChild(field('Read', sels.read));
      row.appendChild(field('Write', sels.write));
      row.appendChild(field('Notify', sels.notify));
      wrap.appendChild(row);
      cells[key] = sels;
    }
    const levels = () => {
      const out = {};
      for (const k of Object.keys(cells)) out[k] = { read: cells[k].read.value, write: cells[k].write.value, notify: cells[k].notify.value };
      return out;
    };
    return { node: wrap, levels };
  }
  function openSnmpGroupForm(s, groupName) {
    const groups = (s._snmp.data.groups && s._snmp.data.groups.groups) || [];
    const g = groupName ? groups.find((x) => x.group === groupName) : null;
    if (groupName && !g) return;
    snmpForm(s, g ? 'Group \u00b7 ' + g.group : 'Add SNMPv3 group', 'Group', (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      let name = null;
      if (!g) {
        const id = formSection('Group');
        name = textInput('', 'group name');
        id.body.appendChild(field('Group name', name));
        form.appendChild(id.sec);
      }
      const vs = formSection('Views by security level');
      vs.body.classList.add('acl-stack');
      vs.body.appendChild(el('div', 'card-sub', g
        ? 'Setting all three views of a level to (none) removes that level from the group.'
        : 'Leave a level\u2019s views as (none) to leave that level out of the group.'));
      const grid = snmpLevelGrid(snmpView(s), g ? (g.views || {}) : { authPriv: { read: 'DefaultSuper', notify: 'DefaultSuper' } });
      vs.body.appendChild(grid.node);
      form.appendChild(vs.sec);

      const { actions, apply, msg } = applyActions(g ? 'Save' : 'Add group');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const group = g ? (g.key && g.key.display) || g.group : name.value.trim();
        if (!group) { msg.appendChild(errLine('Enter a group name.')); return; }
        if (!g && groups.some((x) => x.group === group)) { msg.appendChild(errLine('A group named \u201c' + group + '\u201d already exists.')); return; }
        const cfg = { group, levels: grid.levels() };
        if (g) snmpSubmit(s, ev, msg, 'Save group', 'Saving\u2026', 'group-modify-apply', { cfg }, ['groups'], close);
        else snmpSubmit(s, ev, msg, 'Add group', 'Adding\u2026', 'group-add-apply', { cfg }, ['groups'], close);
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      if (name) name.focus();
    });
  }

  function offerSetup(s) {
    s.setupIntro.textContent = 'Connected to ' + (s.host || 'the switch') +
      '. There are no SNMP credentials for it yet. Enter SNMP credentials to use the ' +
      'dashboard, or go to the CLI.';
    showView(s, 'setup');
  }

  function initSetup(s) {
    q2(s, '.f-setup-cli').addEventListener('click', () => {
      s.wantTerminal = true;
      openOverlay(s, 'termOverlay');
    });
    q2(s, '.f-setup-snmp').addEventListener('click', () => {
      if (s.subMode !== 'ready') selectCredCard(s, 'snmp');
      showView(s, 'creds');
      s.hostInput.focus();
    });
  }
