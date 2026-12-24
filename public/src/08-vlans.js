  // =================================================================
  // 08-vlans.js: VLANs: create, delete, edit, the VLANs card and the Voice VLAN card.
  // =================================================================

  // Create a VLAN via the standard Q-BRIDGE dot1qVlanStaticTable (the same
  // table the app reads). RowStatus createAndGo(4) and the name go in one SET,
  // keyed by the VLAN id. Returns { ok, error }.
  // This switch does not create VLANs through the standard Q-BRIDGE
  // dot1qVlanStaticRowStatus (that returns InconsistentValue). Cisco Small
  // Business switches create VLANs by setting the VLAN's bit in the static
  // VLAN-list bitmap (rldot1qVlanStaticList*, under the static(0) list index).
  // The 4094 VLAN space is split across four 1024-bit bitmaps.
  const VLAN_LIST_OIDS = [
    '1.3.6.1.4.1.9.6.1.101.48.69.1.2',  // 1..1024
    '1.3.6.1.4.1.9.6.1.101.48.69.1.3',  // 1025..2048
    '1.3.6.1.4.1.9.6.1.101.48.69.1.4',  // 2049..3072
    '1.3.6.1.4.1.9.6.1.101.48.69.1.5'   // 3073..4094
  ];
  const VLAN_LIST_STATIC = 0;   // rldot1qVlanStaticListIndex = static(0)
  // Robustly pull hex bytes out of a varbind cell whose display may be
  // "0A 00 .. (hex)", a plain hex string, or a byte string.
  function normalizeHex(cell) {
    const s = String(cell && (cell.display !== undefined && cell.display !== null ? cell.display : cell.value) || '');
    const hex = s.replace(/0x|\s|\(hex\)|:|"/gi, '');
    return /^[0-9a-f]*$/i.test(hex) ? hex.toLowerCase() : '';
  }

  async function createVlan(s, vlanId, name) {
    if (!s.target) return { ok: false, error: 'Not connected.' };
    if (!Number.isFinite(vlanId) || vlanId < 2 || vlanId > 4094) return { ok: false, error: 'VLAN id must be 2-4094.' };
    const clash = vlanNameTaken(s, name, vlanId);
    if (clash) return { ok: false, error: clash };
    const ownsBusy = !s.writeBusy;
    if (ownsBusy) s.writeBusy = true;
    let out;
    try {
      // Which 1024-block, and the VLAN's position within it (1-based for the bit
      // helper, which treats bit 1 as the top bit of byte 0).
      const block = Math.floor((vlanId - 1) / 1024);
      const posInBlock = ((vlanId - 1) % 1024) + 1;
      const listOid = VLAN_LIST_OIDS[block] + '.' + VLAN_LIST_STATIC;
      // Read the current bitmap for this block, set the VLAN's bit, write back
      // at full width (matches what the switch holds).
      let curHex = '';
      try { const r = await snmpGet(s, [listOid]); const cell = r[0]; curHex = cell ? normalizeHex(cell) : ''; } catch (e) { curHex = ''; }
      curHex = curHex.padEnd(256, '0');
      const newHex = setPortBit(curHex, posInBlock, true);
      await snmpSet(s, { oid: listOid, type: 'OctetString', valueHex: newHex });
      // Name it (best-effort; the VLAN now exists so the name SET is accepted).
      if (name && name.length) { try { await snmpSet(s, { oid: 'dot1qVlanStaticName.' + vlanId, type: 'OctetString', value: name }); } catch (e) { /* VLAN created; name optional */ } }
      out = { ok: true };
    } catch (e) { out = { ok: false, error: e.message }; }
    if (ownsBusy) s.writeBusy = false;
    appLog(out.ok ? 'info' : 'error', 'Create VLAN', { host: s.host, vlanId, ok: out.ok });
    return out;
  }

  // Delete a VLAN: RowStatus destroy(6) on its row.
  async function deleteVlan(s, vlanId) {
    if (!s.target) return { ok: false, error: 'Not connected.' };
    if (vlanId === 1) return { ok: false, error: 'The default VLAN cannot be deleted.' };
    // Never delete the VLAN that carries our own connection to the switch.
    const sviIfx = await vlanSviIfIndex(s, vlanId);
    if (sviIfx != null && isManagementIf(s, sviIfx)) {
      return { ok: false, error: 'this is the management VLAN (it carries this app\u2019s connection to the switch). Deleting it would cut off access, so it is locked.' };
    }
    const ownsBusy = !s.writeBusy;
    if (ownsBusy) s.writeBusy = true;
    let out;
    try {
      // A VLAN with an IPv4 SVI cannot be removed from the static list while the
      // SVI exists, so tear the SVI down first (static address and/or DHCP
      // client), then clear the VLAN bit. This is safe here - the management SVI
      // was already excluded above.
      if (sviIfx != null) { try { await teardownSvi(s, sviIfx); } catch (e) { /* best effort; the bitmap write will report if it still blocks */ } }
      // Clear the VLAN's bit in the static list. Read the CURRENT full bitmap
      // first and write it back at the same width (the switch rejects a bitmap
      // whose length does not match what it holds - that is the InconsistentValue).
      const block = Math.floor((vlanId - 1) / 1024);
      const posInBlock = ((vlanId - 1) % 1024) + 1;
      const listOid = VLAN_LIST_OIDS[block] + '.' + VLAN_LIST_STATIC;
      let curHex = '';
      try { const r = await snmpGet(s, [listOid]); const cell = r[0]; curHex = cell ? normalizeHex(cell) : ''; } catch (e) { curHex = ''; }
      // Pad to the full 128-byte (1024-bit) width the switch expects for this
      // list, so clearing one bit returns a same-width bitmap.
      curHex = curHex.padEnd(256, '0');
      const newHex = setPortBit(curHex, posInBlock, false);
      await snmpSet(s, { oid: listOid, type: 'OctetString', valueHex: newHex });
      out = { ok: true };
    } catch (e) {
      // InconsistentValue on delete usually means the VLAN is still in use
      // (member ports, or an IPv4 SVI). Make that actionable.
      let msg = e.message;
      if (/InconsistentValue/i.test(msg)) msg = 'the switch refused it - the VLAN may still have member ports or an IPv4 address. Remove those first (its address on IPv4 Interface, its ports on Port VLAN Membership), then delete.';
      out = { ok: false, error: msg };
    }
    if (ownsBusy) s.writeBusy = false;
    appLog(out.ok ? 'info' : 'error', 'Delete VLAN', { host: s.host, vlanId, ok: out.ok });
    return out;
  }

  // Two VLANs cannot share a name: the switch refuses the second with
  // WrongValue (C1300 4.1.9.92, scripts/switch-test-vlans.js). Say so before
  // sending anything. Returns the message, or '' when the name is free.
  function vlanNameTaken(s, name, vlanId) {
    const want = String(name || '').trim();
    if (!want) return '';
    const dv = (c) => (c == null ? '' : String(c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const other = ((s.health && s.health.vlans) || []).find((v) => Number(v.index) !== Number(vlanId) && dv(v.name).trim() === want);
    return other ? 'VLAN ' + other.index + ' already has the name \u201c' + want + '\u201d. Two VLANs can\u2019t share a name, so pick another one.' : '';
  }

  // Rename a VLAN (dot1qVlanStaticName). Returns { ok, error }.
  async function renameVlan(s, vlanId, name) {
    const clash = vlanNameTaken(s, name, vlanId);
    if (clash) return { ok: false, error: clash };
    try {
      await snmpSet(s, { oid: 'dot1qVlanStaticName.' + vlanId, type: 'OctetString', value: String(name || '').trim() });
      return { ok: true };
    } catch (e) {
      return { ok: false, error: /WrongValue/i.test(e.message) ? 'the switch refused that name. Another VLAN may already have it.' : e.message };
    }
  }

  // Look up a VLAN's SVI (L3) ifIndex. On this platform the SVI appears in the
  // interface table (rlifPresentTable) as a row whose NAME is the VLAN id, and
  // that row's index IS the real ifIndex (e.g. 100997) that rsIpAddrTable keys
  // on - vlanNameTable is empty here, so we read it from the interface table.
  // Prefer the already-loaded health data; fall back to a targeted walk.
  async function vlanSviIfIndex(s, vlanId) {
    const want = String(vlanId);
    // 1. From the in-memory interface list (no switch traffic). Interface cells
    // are { value, display } objects; read the display/value defensively.
    const cellStr = (c) => (c == null ? '' : String(c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const ifs = (s.health && s.health.interfaces) || [];
    for (const r of ifs) {
      const nm = cellStr(r.rlifPresentName).trim();
      if (nm === want) { const ix = parseInt(r.index, 10); if (Number.isFinite(ix)) return ix; }
    }
    // 2. Fall back to walking the name column and matching.
    try {
      const { body } = await apiPost('/api/snmp/walk', { target: s.target, oid: '1.3.6.1.2.1.31.1.1.1.1', mode: 'getbulk' });  // ifName
      for (const r of ((body && body.results) || [])) {
        if (String(r.display !== undefined ? r.display : r.value).trim() === want) { const ix = parseInt(String(r.index), 10); if (Number.isFinite(ix)) return ix; }
      }
    } catch (e) { /* fall through */ }
    return null;
  }

  // "Open <page>" under a hint that names another page, so the page a
  // sentence sends the reader to is one tap away. Closes the popout it is in.
  function openPageLink(s, key, close) {
    const go = el('button', 'link-btn', 'Open ' + pageName(key)); go.type = 'button';
    go.addEventListener('click', () => { if (close) close(); showPage(s, key); });
    return go;
  }

  // Edit a VLAN: rename, its ports, and ACL binding (no direction). Its ports
  // are set on Port VLAN Membership and its IPv4 address on IPv4 Interface,
  // as on the switch's own pages; the editor says so and opens them.
  function openVlanEditor(s, vlan, startTab) {
    const tabs = [];
    const portsOf = (t) => { t = String(t == null ? '' : t).trim(); return !t || /^\(none\)$/i.test(t) ? 'None' : t; };

    // ---- General tab: rename ----
    tabs.push({ label: 'General', fill: (pane) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('VLAN ' + vlan.id);
      const nameIn = el('input'); nameIn.type = 'text'; nameIn.maxLength = 32; nameIn.value = vlan.name || '';
      sec.body.appendChild(field('VLAN name', nameIn));
      const trap = (((s._ports && s._ports.data) || {}).vlanTraps || []).find((t) => t.vlan === Number(vlan.id));
      const trapBox = trap ? enableBox(trap.on, 'Link status SNMP traps') : null;
      if (trapBox) sec.body.appendChild(field('Link status SNMP traps', trapBox.node));
      form.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      const msg = el('div', 'port-detail-msg');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        runButtonAction(ev.currentTarget, {
          failLabel: 'Change VLAN ' + vlan.id,
          run: async () => {
            if (trapBox && trapBox.on() !== trap.on) {
              const r = bulkOk(await snmpSetResult(s, { oid: LINK_OIDS.linkTrap + '.' + trap.ifIndex, type: 'Integer', value: trapBox.on() ? 1 : 2 }));
              if (!r.ok) return r;
              trap.on = trapBox.on();
            }
            return nameIn.value === (vlan.name || '') ? { ok: true } : renameVlan(s, vlan.id, nameIn.value);
          },
          ok: (r) => r && r.ok,
          error: (r) => { msg.appendChild(errLine('Could not save \u2014 ' + ((r && r.error) || 'the switch gave no reason'))); return (r && r.error) || 'the switch gave no reason'; },
          onApplied: () => { markConfigDirty(s, nameIn); s._vlanFlash = vlan.id; },
          settle: () => refreshVlanPanels(s, { vlansOnly: true })
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
    } });

    // ---- Ports tab: which ports carry the VLAN, and where to change that ----
    tabs.push({ label: 'Ports', fill: (pane, close) => {
      const dl = el('dl', 'port-detail-grid');
      dl.appendChild(el('dt', '', 'Untagged ports')); dl.appendChild(el('dd', '', portsOf(vlan.untagged)));
      dl.appendChild(el('dt', '', 'Tagged ports')); dl.appendChild(el('dd', '', portsOf(vlan.tagged)));
      pane.appendChild(dl);
      pane.appendChild(el('div', 'card-sub', 'A port joins VLAN ' + vlan.id + ' from the port\u2019s side: make it an access port in this VLAN, or a trunk that carries it. Port VLAN Membership lists every port; pick one there, or several at once.'));
      pane.appendChild(openPageLink(s, 'vlanports', close));
    } });

    // ---- ACL tab: bind an ACL to the VLAN (default action only, no direction) ----
    tabs.push({ label: 'ACL', fill: async (pane, close) => {
      pane.appendChild(el('div', 'card-sub', 'Reading ACL binding\u2026'));
      const ifx = await vlanSviIfIndex(s, vlan.id);
      clear(pane);
      if (ifx != null) buildIfAclBinding(s, { ifIndex: ifx }, pane, { ifType: IFTYPE_VLAN, noDirection: true });
      else {
        pane.appendChild(el('div', 'card-sub', 'An ACL can be bound to this VLAN once it has an IPv4 address. Give it one on IPv4 Interface (Configure, IPv4 Configuration).'));
        pane.appendChild(openPageLink(s, 'ipv4', close));
      }
    } });

    const out = openTabbedPopout(s, 'VLAN ' + vlan.id + (vlan.name ? ' \u00b7 ' + vlan.name : ''), tabs, []);
    const at = tabs.findIndex((t) => t.label === startTab);
    if (at > 0) out.showTab(at);
  }

  // Refresh only the tables the VLAN view needs (the VLAN table, and the
  // interface table for SVI/membership changes) via a targeted partial walk,
  // rather than a full panel reload that re-walks everything. Keeps the switch
  // CPU impact minimal. opts.vlansOnly skips the heavier interface walk for a
  // rename (which changes nothing in the interface table).
  function refreshVlanPanels(s, opts) {
    opts = opts || {};
    // Always include sviAddrs so the VLAN table's IPv4 column reflects an SVI
    // that was just added/changed. A rename skips the heavier interface walk; a
    // Voice VLAN edit only needs the voice tables + scalars.
    const voice = ['voiceOUI', 'voiceLocalSrc', 'scalars'];
    const tables = opts.voiceOnly ? voice
      : opts.vlansOnly ? ['vlans', 'sviAddrs']
      : ['vlans', 'interfaces', 'sviAddrs'].concat(voice);
    // Return a promise that resolves once the (delayed) walk completes, so a
    // button action can spin until the VLAN table actually updates.
    return new Promise((res) => { setTimeout(() => { refreshTables(s, tables).then(res, res); }, 900); });
  }

  // The "add VLAN" control shown above the VLAN table.
  // Create-VLAN popout: id + name, then (after creation) the editor opens so the
  // ACL tab is available.
  function openVlanCreate(s) {
    const tabs = [{ label: 'New VLAN', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('VLAN');
      const idIn = el('input'); idIn.type = 'number'; idIn.min = '2'; idIn.max = '4094'; idIn.placeholder = '2-4094';
      sec.body.appendChild(field('VLAN ID', idIn));
      const nameIn = el('input'); nameIn.type = 'text'; nameIn.maxLength = 32; nameIn.placeholder = 'optional';
      sec.body.appendChild(field('VLAN name', nameIn));
      sec.body.appendChild(el('div', 'card-sub', 'After the VLAN is created, its editor opens: from there you add its ports, give it an IPv4 address and bind an ACL.'));
      form.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      const msg = el('div', 'port-detail-msg');
      apply.addEventListener('click', (ev) => {
        const id = parseInt(idIn.value, 10);
        clear(msg);
        if (!Number.isFinite(id) || id < 2 || id > 4094) { msg.appendChild(errLine('Enter a VLAN id between 2 and 4094.')); return; }
        if ((s.health && s.health.vlans || []).some((v) => Number(v.index) === id)) { msg.appendChild(errLine('VLAN ' + id + ' already exists.')); return; }
        const nm = (nameIn.value || '').trim();
        runButtonAction(ev.currentTarget, {
          failLabel: 'Create VLAN', spinLabel: 'Creating\u2026',
          run: () => createVlan(s, id, nm),
          ok: (res) => res && res.ok,
          error: (res) => { msg.appendChild(errLine('Could not create VLAN: ' + ((res && res.error) || 'the switch gave no reason'))); return (res && res.error) || 'the switch gave no reason'; },
          onApplied: () => {
            markConfigDirty(s); s._vlanFlash = id;
            close();
            setTimeout(() => openVlanEditor(s, { id, name: nm }, 'Ports'), 250);
          },
          settle: () => new Promise((res) => setTimeout(() => refreshVlanPanels(s).then(res, res), 1200))
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
    } }];
    openTabbedPopout(s, 'Add VLAN', tabs, []);
  }

  // Add a Telephony OUI entry. The prefix (3-byte OUI) is the row index; set the
  // Description + RowStatus createAndGo in one PDU (a bare RowStatus set is
  // rejected, the lesson from the DNS tables).
  function openVoiceOuiForm(s) {
    const tabs = [{ label: 'Add OUI', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('Telephony OUI');
      const ouiIn = el('input'); ouiIn.type = 'text'; ouiIn.placeholder = 'AA-BB-CC (first 3 MAC bytes)';
      sec.body.appendChild(field('OUI prefix', ouiIn));
      const descIn = el('input'); descIn.type = 'text'; descIn.maxLength = 32; descIn.placeholder = 'e.g. Acme_phone';
      sec.body.appendChild(field('Description', descIn));
      form.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add OUI');
      const msg = el('div', 'port-detail-msg');
      apply.addEventListener('click', (e) => {
        clear(msg);
        const idx = ouiToOidIndex(ouiIn.value);
        if (!idx) { msg.appendChild(errLine('Enter an OUI as 3 hex octets, e.g. 00-11-22.')); return; }
        const descr = (descIn.value || '').trim();
        runButtonAction(e.currentTarget, {
          failLabel: 'Add OUI',
          run: () => snmpSetResult(s, [
            { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.2.' + idx, type: 'OctetString', value: descr },
            { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.3.' + idx, type: 'Integer', value: 4 }   // createAndGo
          ]),
          ok: (res) => res && res.ok && !(res.body && res.body.error),
          error: (res) => (res && res.body && res.body.error) || 'the switch rejected it',
          onApplied: () => markConfigDirty(s),
          settle: () => refreshVlanPanels(s, { voiceOnly: true }).then(() => close())
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
    } }];
    openTabbedPopout(s, 'Add Telephony OUI', tabs, []);
  }

  // Per-row delete control. VLAN 1 (the default VLAN) cannot be removed.
  function buildVlanDeleteCell(s, td, info) {
    if (info.id === 1) { td.appendChild(el('span', 'card-sub', '\u2014')); return; }
    const paint = () => {
      clear(td);
      // Two-tap confirm: first tap arms ("Tap again to delete"), second deletes. The title
      // carries the warning about ports losing the VLAN.
      td.appendChild(actGroup([actBtnConfirm('Delete', () => {
        clear(td); td.appendChild(el('span', 'card-sub', 'Deleting\u2026'));
        deleteVlan(s, info.id).then((res) => {
          // On success the VLAN row disappears on refresh - the change made visible.
          if (res.ok) { markConfigDirty(s); refreshVlanPanels(s); }
          else { clear(td); const e = errLine(res.error); td.appendChild(e); td.appendChild(actGroup([actBtn('Back', paint)])); }
        });
      }, 'danger', 'Delete VLAN ' + info.id + (info.name ? ' (' + info.name + ')' : '') + ' — ports using it will lose this VLAN')]));
    };
    paint();
  }


  // The VLANs card (design v3): the VLAN list with "+ New VLAN" in the
  // header. Voice VLAN is its own card (paintVoicePanel).
  function paintVlanPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h || !h.vlans || !h.vlans.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No VLANs reported.')); return; }
    const dv = (c, fb) => (c == null ? (fb !== undefined ? fb : '') : (c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    if (!s._ktReconcile) setHeadActions(p, s.target ? headBtn('+ Add VLAN', () => openVlanCreate(s), 'Make a new VLAN') : null);

    // Map the VLAN id -> its SVI interface row (named after the VLAN id in the
    // interface table), for oper status and IPv4.
    const vlanIds = new Set(h.vlans.map((v) => String(v.index)));
    const sviByVlan = new Map();
    for (const r of (h.interfaces || [])) {
      const nm = String(dv(r.rlifPresentName) || '').trim();
      if (/^\d+$/.test(nm) && vlanIds.has(nm)) sviByVlan.set(nm, r);
    }

    const anySvi = sviByVlan.size > 0;
    // "(none)" and "(unnamed)" read as words.
    const ports = (t) => { t = String(t == null ? '' : t).trim(); return !t || /^\(none\)$/i.test(t) ? 'None' : t; };
    const nameOf = (t) => { t = String(t == null ? '' : t).trim(); return !t || /^\(unnamed\)$/i.test(t) ? '—' : t; };

    // Link Status SNMP Traps comes with the port settings read.
    const traps = new Map((((s._ports && s._ports.data) || {}).vlanTraps || []).map((t) => [t.vlan, t]));
    const cols = ['VLAN ID', 'VLAN name', 'Originators']
      .concat(anySvi ? ['VLAN interface state'] : [], ['Link status SNMP traps', 'Untagged ports', 'Tagged ports'])
      .concat(s.target ? [''] : []);
    // VLANs that just changed should flash (one-shot).
    const flashVids = new Set();
    if (s._vlanFlash != null) flashVids.add(Number(s._vlanFlash));
    if (s._vlanFlashSet) for (const v of s._vlanFlashSet) flashVids.add(Number(v));
    s._vlanFlash = null; s._vlanFlashSet = null;

    const krows = h.vlans.map((r) => {
      const vid = Number(r.index);
      const svi = sviByVlan.get(String(r.index)) || null;
      const open = s.target ? () => openVlanEditor(s, { id: vid, name: dv(r.name), svi, untagged: dv(r.untagged), tagged: dv(r.tagged) }) : null;
      let cells = [
        { v: String(r.index), click: open ? { open } : undefined },
        { v: nameOf(dv(r.name)) }, { v: vid === 1 ? 'Default' : 'Static' }
      ];
      if (anySvi) {
        const op = svi ? String(dv(svi.rlifPresentOperStatus) || '') : '';
        cells = cells.concat([svi ? { pill: /^up/i.test(op) ? 'good' : 'idle', v: /^up/i.test(op) ? 'Up' : 'Down' } : { v: '—' }]);
      }
      const trap = traps.get(vid);
      cells.push({ v: trap ? onOffWord(trap.on) : '' }, { v: ports(dv(r.untagged)), mono: true }, { v: ports(dv(r.tagged)), mono: true });
      if (s.target) {
        const acts = [actBtn('Edit', open, '', 'Name, ports and address of VLAN ' + vid)];
        if (vid !== 1) {
          acts.push(actBtnConfirm('Delete', (e) => {
            runButtonAction(e.currentTarget, {
              failLabel: 'Delete VLAN',
              run: () => deleteVlan(s, vid).then((res) => ({ ok: res.ok, body: { error: res.error } })),
              error: (res) => (res && res.body && res.body.error) || 'the switch rejected it',
              onApplied: () => markConfigDirty(s),
              settle: () => refreshVlanPanels(s)
            });
          }, 'danger', 'Delete VLAN ' + vid + ': the ports in it lose it'));
        }
        cells = cells.concat([{ cellNode: actGroup(acts), sig: 'del' + (vid === 1 ? '0' : '1') }]);
      }
      if (flashVids.has(vid) && cells[0]) cells[0] = Object.assign({}, cells[0], { _flash: true });
      return { key: 'vlan:' + r.index, cells: cells };
    });
    mountInto(body, s, p, 'vlans', cols, krows);

  }

  /**
   * The switch's Auto Voice VLAN page: what Auto Voice VLAN chose and from
   * where (Operational Status), the local sources it chose among, and its
   * Restart. Read with the VLAN tables, like the Properties card (the voice
   * scalars and vlanVoiceUcDeviceTable, CISCOSB-vlanvoice.mib).
   */
  const AUTO_VOICE_SOURCE = { 0: 'Static', 1: 'Static (inactive)', 2: 'UC', 3: 'UC (inactive)', 6: 'Default', 10: 'Disabled' };
  const VOICE_LOCAL_TYPE = { 0: 'Default', 1: 'Static', 2: 'UC' };
  // vlanVoiceAutoAgreedVlanLastChange is DDMMYYHHMMSS.
  function autoVoiceChangeTime(t) {
    const m = /^(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)$/.exec(String(t || '').trim());
    // The switch answers 000000000000 before the first change (.253, 4.1.9.92).
    return m && Number(m[1]) ? m[1] + '/' + m[2] + '/' + m[3] + ' ' + m[4] + ':' + m[5] + ':' + m[6] : 'N/A';
  }
  function paintAutoVoicePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h || !h.scalars || !h.scalars.vlanVoiceAdminState) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no voice VLAN settings.'));
      return;
    }
    const raw = (c) => (c == null ? null : (c.value !== undefined ? c.value : (c.display !== undefined ? c.display : c)));
    const num = (c) => { const n = parseInt(raw(c), 10); return Number.isFinite(n) ? n : null; };
    const text = (c) => { const v = c == null ? '' : (c.display != null ? c.display : raw(c)); return v == null ? '' : String(v); };
    const mac = (c) => { const t = text(c); return !t || /^[0:\s-]*$/.test(t) ? 'N/A' : t; };
    const sc = h.scalars;
    const op = num(sc.vlanVoiceOperState);
    const autoOn = op === 1 || op === 2;
    if (!s._ktReconcile) {
      setHeadActions(p, s.target ? [headBtn('Restart Auto Voice VLAN', (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Restart Auto Voice VLAN',
        run: () => snmpSetResult(s, { oid: '1.3.6.1.4.1.9.6.1.101.48.54.11.3.0', type: 'Integer', value: 1 }),
        ok: (res) => res && res.ok && !(res.body && res.body.error),
        error: (res) => (res && res.body && res.body.error) || 'the switch rejected it',
        settle: () => refreshVlanPanels(s, { voiceOnly: true })
      }), 'Choose the voice VLAN again from the sources the switch knows now')] : []);
      body.appendChild(subHead('Operational Status', '').node);
    }
    const val = (v) => ({ v: v == null || v === '' ? 'N/A' : String(v) });
    mountSettings(body, s, p, 'autovoice:status', [
      settingRow('status', 'Auto Voice VLAN Status', 'Whether the switch runs Auto Voice VLAN now. Turn it on under Voice VLAN, Properties.', val(autoOn ? 'Enabled' : 'Disabled')),
      settingRow('vid', 'Voice VLAN ID', '', val(num(sc.vlanVoiceOperVid))),
      settingRow('source', 'Source Type', 'Where the voice VLAN in use came from.', val(AUTO_VOICE_SOURCE[num(sc.vlanVoiceAutoOperPriority)])),
      settingRow('cos', 'CoS/802.1p', '', val(num(sc.vlanVoiceAutoOperVpt))),
      settingRow('dscp', 'DSCP', '', val(num(sc.vlanVoiceAutoOperDscp))),
      settingRow('root', 'Root Switch MAC Address', 'The switch whose voice VLAN this one follows.', { v: mac(sc.vlanVoiceAutoOperSource), mono: true }),
      settingRow('mine', 'Switch MAC Address', '', { v: mac(sc.dot1dBaseBridgeAddress), mono: true }),
      settingRow('when', 'Voice VLAN ID Change Time', '', val(autoVoiceChangeTime(text(sc.vlanVoiceAutoAgreedVlanLastChange))))
    ]);
    if (!s._ktReconcile) body.appendChild(subHead('Voice VLAN Local Source Table', '').node);
    const dv = (c) => text(c);
    mountInto(body, s, p, 'voiceLocalSrc', ['Interface', 'Source MAC Address', 'Source Type', 'Voice VLAN ID', 'CoS/802.1p', 'DSCP', 'Best Local Source'],
      (h.voiceLocalSrc || []).map((r) => {
        const ifx = num(r.vlanVoiceUcDeviceInterface);
        return { key: 'vsrc:' + r.index, cells: [
          { v: ifx ? portNameOf(s, ifx) : 'N/A' }, { v: mac(r.vlanVoiceUcDeviceMacAddress), mono: true },
          { v: VOICE_LOCAL_TYPE[num(r.vlanVoiceUcDeviceType)] || sentenceCase(enumWord(dv(r.vlanVoiceUcDeviceType))) },
          { v: dv(r.vlanVoiceUcDeviceVid) }, { v: dv(r.vlanVoiceUcDeviceVpt) }, { v: dv(r.vlanVoiceUcDeviceDscp) },
          num(r.vlanVoiceUcDeviceIsBest) === 1 ? { pill: 'good', v: 'Yes' } : { v: 'No' }] };
      }));
  }

  /**
   * The Voice VLAN card: the mode, VLAN and priorities as setting rows, the
   * settings phones are being sent, and in OUI mode the phone makers. Read
   * with the VLAN tables; a card of its own, like Multicast snooping.
   */
  function paintVoicePanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!h || !h.scalars || !h.scalars.vlanVoiceAdminState) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no voice VLAN settings.'));
      return;
    }
    const dv = (c, fb) => (c == null ? (fb !== undefined ? fb : '') : (c.display !== undefined && c.display !== null ? c.display : (c.value !== undefined ? c.value : c)));
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    // Voice VLAN (CISCOSB-vlanvoice.mib)
    const num = (c) => { const v = c && (c.value !== undefined ? c.value : c.display); const n = parseInt(v, 10); return Number.isFinite(n) ? n : null; };
    const sc = h.scalars || {};
    const scn = (name) => num(sc[name]);
    const VOICE = {
      adminState: '1.3.6.1.4.1.9.6.1.101.48.54.6',
      adminVid:   '1.3.6.1.4.1.9.6.1.101.48.54.8',
      autoVpt:    '1.3.6.1.4.1.9.6.1.101.48.54.11.1.1',
      autoDscp:   '1.3.6.1.4.1.9.6.1.101.48.54.11.1.2',
      ouiPriority:'1.3.6.1.4.1.9.6.1.101.48.54.12.1',
      ouiRemark:  '1.3.6.1.4.1.9.6.1.101.48.54.12.2',
      ouiAging:   '1.3.6.1.4.1.9.6.1.101.48.54.12.6',
      ouiRowStatus:'1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.3',
      ouiDescr:   '1.3.6.1.4.1.9.6.1.101.48.54.12.4.1.2',
      portEnable: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.1'   // per-port Enable (for the OUI->auto guard)
    };
    const VOICE_MODE = { 0: 'Off', 1: 'Automatic', 2: 'Automatic, when a phone asks', 3: 'By phone maker (OUI)' };
    const voiceRefresh = () => refreshVlanPanels(s, { voiceOnly: true });
    const okRes = (res) => res && res.ok && !(res.body && res.body.error);
    const voiceWrite = (btn, failLabel, run) => runButtonAction(btn, {
      failLabel, run, ok: okRes,
      error: (res) => (res && res.body && res.body.error) || 'the switch rejected it',
      onApplied: () => markConfigDirty(s), settle: () => voiceRefresh()
    });
    // Changing the mode: leaving OUI for an automatic mode needs no port still
    // set for the voice VLAN, and two active modes swap through Off.
    const setVoiceMode = (mode, btn) => voiceWrite(btn, 'Change the voice VLAN mode', async () => {
      const curMode = scn('vlanVoiceAdminState');
      if (curMode === 3 && (mode === 1 || mode === 2)) {
        const walk = await apiPost('/api/snmp/walk', { target: s.target, oid: VOICE.portEnable, mode: 'getbulk' }).catch(() => null);
        const rows = (walk && walk.body && walk.body.results) || [];
        const enabled = rows.filter((r) => { const v = r.value && (r.value.value !== undefined ? r.value.value : r.value); return parseInt(v, 10) === 1; }).length;
        if (enabled > 0) return { ok: false, body: { error: 'take ' + nOf(enabled, 'port') + ' off the voice VLAN first (each port’s VLANs tab), then change the mode' } };
      }
      if (curMode !== 0 && mode !== 0) {
        const r0 = await snmpSetResult(s, { oid: VOICE.adminState + '.0', type: 'Integer', value: 0 });
        if (!okRes(r0)) return r0;
      }
      return snmpSetResult(s, { oid: VOICE.adminState + '.0', type: 'Integer', value: mode });
    });
    const setScalar = (oid, label) => (n, btn) => voiceWrite(btn, label, () => snmpSetResult(s, { oid: oid + '.0', type: 'Integer', value: n }));

    const adm = scn('vlanVoiceAdminState'), op = scn('vlanVoiceOperState');
    const vid = scn('vlanVoiceAdminVid'), opvid = scn('vlanVoiceOperVid');
    const ocos = scn('vlanVoiceAutoOperVpt'), odscp = scn('vlanVoiceAutoOperDscp');
    const running = op == null ? '' : 'now running ' + (VOICE_MODE[op] || 'unknown').toLowerCase() +
      (opvid != null ? ', VLAN ' + opvid : '') + (ocos != null ? ', CoS ' + ocos : '') + (odscp != null ? ', DSCP ' + odscp : '');
    if (!s._ktReconcile) { p._voiceNote = el('div', 'card-sub voice-now', ''); body.appendChild(p._voiceNote); }
    if (p._voiceNote) { p._voiceNote.textContent = running ? sentenceCase(running) + '.' : ''; p._voiceNote.hidden = !running; }
    // The switch's Properties page: Voice VLAN Settings (ID, CoS/802.1p
    // and DSCP, the last two as lists of their values), then Dynamic Voice
    // VLAN Settings as its radio buttons. The MIB's one mode holds both of
    // its choices: 1 and 2 are Auto Voice VLAN, immediate or by trigger.
    const span = (n) => Array.from({ length: n }, (_, k) => ({ label: String(k), value: String(k) }));
    const vcos = scn('vlanVoiceAutoAdminVpt'), vdscp = scn('vlanVoiceAutoAdminDscp');
    sub('Voice VLAN Settings', '');
    const vRows = [
      settingRow('vid', 'Voice VLAN ID', 'The VLAN phones put their calls on.',
        s.target ? { cellNode: numberSet(vid, 1, 4094, setScalar(VOICE.adminVid, 'Set the voice VLAN'), 'Voice VLAN ID', { dflt: 1 }), sig: 'vv:' + vid } : { v: vid == null ? 'Not reported' : String(vid) }),
      settingRow('cos', 'CoS/802.1p', 'The priority the switch tells phones to mark calls with. The switch\u2019s default is 5.',
        s.target ? { cellNode: selectSet(span(8), vcos == null ? '' : String(vcos), (v, btn) => setScalar(VOICE.autoVpt, 'Set the voice CoS')(Number(v), btn), 'CoS/802.1p'), sig: 'vc:' + vcos } : { v: String(vcos) }),
      settingRow('dscp', 'DSCP', 'The IP priority for the same calls. The switch\u2019s default is 46.',
        s.target ? { cellNode: selectSet(span(64), vdscp == null ? '' : String(vdscp), (v, btn) => setScalar(VOICE.autoDscp, 'Set the voice DSCP')(Number(v), btn), 'DSCP'), sig: 'vd:' + vdscp } : { v: String(vdscp) })
    ];
    mountSettings(body, s, p, 'voice:set', vRows);
    sub('Dynamic Voice VLAN Settings', '');
    const dyn = adm === 1 || adm === 2 ? 'auto' : (adm === 3 ? 'oui' : (adm === 0 ? 'off' : ''));
    const dRows = [
      settingRow('mode', 'Dynamic voice VLAN', 'How phones find the voice VLAN: told by the switch (Auto Voice VLAN) or known by their maker (Telephony OUI).',
        s.target ? { cellNode: choiceSet([{ label: 'Enable Auto Voice VLAN', value: 'auto' }, { label: 'Enable Telephony OUI', value: 'oui' }, { label: 'Disable', value: 'off' }], dyn,
          (v, btn) => setVoiceMode(v === 'auto' ? (adm === 2 ? 2 : 1) : (v === 'oui' ? 3 : 0), btn), 'Dynamic voice VLAN'), sig: 'vm:' + adm } : { v: VOICE_MODE[adm] || 'Not reported' })
    ];
    if (dyn === 'auto') {
      dRows.push(settingRow('activation', 'Auto voice VLAN activation', 'Immediate starts it now; by trigger waits until a phone asks for it.',
        s.target ? { cellNode: choiceSet([{ label: 'Immediate', value: '1' }, { label: 'By external Voice VLAN trigger', value: '2' }], String(adm),
          (v, btn) => setVoiceMode(Number(v), btn), 'Auto voice VLAN activation'), sig: 'va:' + adm } : { v: VOICE_MODE[adm] }));
    }
    mountSettings(body, s, p, 'voice:dyn', dRows);

    // ---- Telephony OUIs: only in OUI mode (adminState=3) ----
    // The OUI sections are structural, so a mode change that crosses the
    // OUI boundary rebuilds the card.
    const ouiMode = (adm === 3);
    if (s._ktReconcile && p._voiceOuiShown !== ouiMode) { s._ktStructural = true; return; }
    p._voiceOuiShown = ouiMode;
    if (!ouiMode) return;
    const ouis = (h.voiceOUI || []);
    sub('Telephony OUI', '');
    if (s.target) {
      const remark = scn('vlanVoiceOUIBasedAdminRemark');
      mountSettings(body, s, p, 'voice:oui', [
        settingRow('ouistatus', 'Telephony OUI operational status', '', { v: op === 3 ? 'Enabled' : 'Disabled' }),
        settingRow('ouicos', 'CoS/802.1p', 'The priority calls from these phones get.',
          { cellNode: selectSet(span(8), String(scn('vlanVoiceOUIBasedAdminPriority')), (v, btn) => setScalar(VOICE.ouiPriority, 'Set the OUI CoS')(Number(v), btn), 'Telephony OUI CoS/802.1p'), sig: 'oc:' + scn('vlanVoiceOUIBasedAdminPriority') }),
        settingRow('ouiremark', 'Remark CoS/802.1p', 'Replace whatever priority the phone marks with the one above.',
          toggleCell(remark === 1, (btn) => voiceWrite(btn, 'Remark CoS/802.1p', () => snmpSetResult(s, { oid: VOICE.ouiRemark + '.0', type: 'Integer', value: remark === 1 ? 2 : 1 })), { label: 'Remark CoS/802.1p' })),
        settingRow('ouiage', 'Auto membership aging time', 'Minutes without traffic before a port leaves the voice VLAN.',
          { cellNode: numberSet(scn('vlanVoiceOUIBasedAgingTimeout'), 1, 43200, setScalar(VOICE.ouiAging, 'Set the aging time'), 'Aging, minutes', { unit: 'min', dflt: 1440 }), sig: 'oa:' + scn('vlanVoiceOUIBasedAgingTimeout') })
      ]);
    }
    sub('Telephony OUI Table', 'A phone whose MAC address starts with one of these goes on the voice VLAN.',
      s.target ? [headBtn('+ Add OUI', () => openVoiceOuiForm(s)), restoreBtn('Restore Default OUIs', 'Removes every OUI added by hand and puts back the switch’s own.',
        (e) => voiceWrite(e.currentTarget, 'Restore the default OUIs', () => sidePost('/api/vlan-more/voice-oui/restore-defaults', { target: s.target })))] : null);
    if (ouis.length) {
      const orows = ouis.map((r) => {
        // Index is the 3-byte OUI prefix (OctetString). Decode to AA-BB-CC.
        const prefix = ouiIndexToStr(r.index);
        const cells = [{ v: prefix, mono: true }, { v: dv(r.vlanVoiceOUIBasedDescription) }];
        if (s.target && r.index) {
          cells.push({ cellNode: actGroup([actBtnConfirm('Delete', (e) => voiceWrite(e.currentTarget, 'Delete OUI',
            () => rowStatusDelete(s, VOICE.ouiRowStatus + '.' + r.index)), 'danger', 'Delete OUI ' + prefix)]), sig: 'del' });
        }
        return { key: 'oui:' + (r.index || prefix), cells: cells };
      });
      mountInto(body, s, p, 'voiceOUI', ['Telephony OUI', 'Description'].concat(s.target ? [''] : []), orows);
    } else if (!s._ktReconcile) { body.appendChild(el('div', 'card-sub', 'No phone maker is listed.')); }
  }
