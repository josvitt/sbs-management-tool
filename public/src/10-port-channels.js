  // =================================================================
  // 10-port-channels.js: Port lists and LAG/port-channel panels.
  // =================================================================

  // Is a given port's bit set in a PortList hex bitmap? (octet 0 = ports 1-8,
  // MSB = lowest port.)
  function portBitSet(hex, portNum) {
    if (!hex || !Number.isFinite(portNum) || portNum < 1) return false;
    const bit = portNum - 1;
    const byteIdx = Math.floor(bit / 8);
    if (byteIdx * 2 + 2 > hex.length) return false;
    const byte = parseInt(hex.substr(byteIdx * 2, 2), 16);
    return !!((byte >> (7 - (bit % 8))) & 1);
  }
  // Return a new PortList hex bitmap with one port's bit set or cleared,
  // preserving all other bits. Grows the bitmap if needed to reach the port.
  function setPortBit(hex, portNum, on) {
    const bit = portNum - 1;
    const needBytes = Math.floor(bit / 8) + 1;
    const bytes = [];
    for (let i = 0; i < Math.max(needBytes, hex.length / 2); i++) {
      bytes.push(i * 2 + 2 <= hex.length ? parseInt(hex.substr(i * 2, 2), 16) : 0);
    }
    const mask = 0x80 >> (bit % 8);
    if (on) bytes[Math.floor(bit / 8)] |= mask; else bytes[Math.floor(bit / 8)] &= ~mask;
    return bytes.map((b) => (b & 0xff).toString(16).padStart(2, '0')).join('');
  }

  // Decode a PortList bitmap (hex string or bytes) into the list of member port
  // numbers. Octet 0 covers ports 1-8, MSB = the lowest port (same scheme as
  // buildPortListBit / the VLAN bitmaps).
  function decodePortList(raw) {
    if (raw == null) return [];
    let hex = String(raw).replace(/0x/gi, '').replace(/[^0-9a-fA-F]/g, '');
    if (hex.length % 2) hex = '0' + hex;
    const ports = [];
    for (let i = 0; i < hex.length; i += 2) {
      const byte = parseInt(hex.substr(i, 2), 16);
      const base = (i / 2) * 8;
      for (let bit = 0; bit < 8; bit++) {
        if ((byte >> (7 - bit)) & 1) ports.push(base + bit + 1);
      }
    }
    return ports;
  }

  // Port channels (LAGs) section for the Interfaces panel: lists every
  // aggregator the switch supports, its mode (static/LACP), members, key and
  // aggregating state - and lets a channel be created/edited (mode + members)
  // or cleared. Members join by setting their port's actor admin key to the
  // aggregator's key; a static trunk / LACP is set on the creation table.
  // Build an interface-detail object for a port channel so it can open the same
  // tabbed popout a physical port uses. The channel's ifIndex is its aggregator
  // index; switchport mode/VLAN come from the per-port mode and configured-VLAN
  // tables (same source the port table uses), so the VLANs tab is prefilled.
  function buildChannelDetail(s, h, chIfx, chName, extra) {
    const cvn = (c) => { const v = c && (c.value !== undefined ? c.value : c.display); const n = parseInt(v, 10); return Number.isFinite(n) ? n : null; };
    const key = String(chIfx);
    const ifRow = (h.interfaces || []).find((r) => String(r.index) === key) || null;
    const dvc = (c) => (c && (c.display !== undefined && c.display !== null ? c.display : c.value)) || '';
    // Switchport mode (11=access, 12=trunk) and configured VLAN.
    let modeStr = '';
    const mRow = (h.portModes || []).find((r) => String(r.index) === key);
    const mCode = mRow ? cvn(mRow.vlanPortModeState) : null;
    if (mCode === 11) modeStr = 'access'; else if (mCode === 12) modeStr = 'trunk';
    const accRow = (h.portAccessVlan || []).find((r) => String(r.index) === key);
    const natRow = (h.portNativeVlan || []).find((r) => String(r.index) === key);
    const accV = accRow ? cvn(accRow.vlanAccessPortModeVlanId) : null;
    const natV = natRow ? cvn(natRow.vlanTrunkPortModeNativeVlanId) : null;
    const allVlans = (h.vlans || []).map((v) => Number(v.index)).filter(Boolean).sort((a, b) => a - b);
    const sw = {
      mode: modeStr,
      l2l3: '',
      untagged: modeStr === 'access' && accV ? [String(accV)] : (modeStr === 'trunk' && natV ? [String(natV)] : []),
      tagged: [],
      allVlans,
      uplink: null
    };
    const fields = {};
    if (ifRow) {
      fields['Admin status'] = dvc(ifRow.rlifPresentAdminStatus);
      fields['Oper status'] = dvc(ifRow.rlifPresentOperStatus);
      if (extra && extra.mode) fields['LAG mode'] = extra.mode;
      if (extra && extra.memNames) fields['Members'] = extra.memNames;
    }
    return { name: chName, ifIndex: chIfx, fields, sw, dot1x: null };
  }

  function buildPortChannels(s, body, h, p) {
    const dv2 = (c) => (c && (c.display !== undefined && c.display !== null && c.display !== '') ? c.display : (c && c.value !== undefined ? c.value : ''));
    const dv = dv2;   // local alias (the interfaces-case dv is out of scope here)
    const truthy = (c) => /true|1|yes|enabled/i.test(String(dv2(c)));

    // Enumerate EVERY port-channel slot, configured or not, by unioning all
    // sources: the interface table (configured channels appear as present
    // interfaces named Po#/ch#/LAG# etc.), the creation table, and the standard
    // dot3ad aggregator table - then synthesising any remaining slots up to the
    // switch's supported count so empty channels still show.
    const CH_NAME = /^(po|ch|port-?channel|lag|trunk)\s*\d+/i;
    const creationByIdx = new Map(); for (const r of (h.lagCreation || [])) creationByIdx.set(String(r.index), r);
    const nameOfIf = new Map();
    for (const r of (h.interfaces || [])) nameOfIf.set(String(r.index), dv(r.rlifPresentName) || '');

    // Collect candidate aggregator ifIndexes from every source.
    const slotIdx = new Map();   // ifIndex -> display name
    for (const r of (h.interfaces || [])) {
      const nm = String(dv(r.rlifPresentName) || '');
      if (CH_NAME.test(nm)) slotIdx.set(String(r.index), nm);
    }
    for (const r of (h.lagCreation || [])) if (!slotIdx.has(String(r.index))) slotIdx.set(String(r.index), nameOfIf.get(String(r.index)) || null);
    for (const r of (h.lagAgg || [])) if (!slotIdx.has(String(r.index))) slotIdx.set(String(r.index), nameOfIf.get(String(r.index)) || null);

    // Synthesise the full slot set. The aggregator ifIndexes form a contiguous
    // block; derive its base/stride from the known slots and extend to the
    // supported count so empty channels appear too.
    const scN = (h.scalars && h.scalars.rlDot3adAggNumOfTrunks);
    const supported = scN ? parseInt(dv2(scN), 10) : 0;
    const known = Array.from(slotIdx.keys()).map(Number).filter(Number.isFinite).sort((a, b) => a - b);
    if (supported > 0 && known.length) {
      // Stride between consecutive aggregator ifIndexes (usually 1); extend from
      // the lowest known slot up to the supported count so empty slots appear.
      const stride = known.length >= 2 ? Math.max(1, known[1] - known[0]) : 1;
      for (let i = 0; i < supported; i++) {
        const idx = String(known[0] + i * stride);
        if (!slotIdx.has(idx)) slotIdx.set(idx, null);
      }
    }
    // The aggregator ifIndexes form a contiguous block. Derive the base (the
    // lowest slot = channel 1) so an unnamed/synthesised slot can be labelled
    // "Po<N>" by its position, rather than "Po/<ifIndex>".
    const aggBase = known.length ? known[0] : null;
    const chLabel = (idx) => {
      const nm = slotIdx.get(String(idx)) || nameOfIf.get(String(idx));
      if (nm) return nm;                                   // the switch's own name
      if (aggBase != null) return 'Po' + (Number(idx) - aggBase + 1);   // derived number
      return 'Po/' + idx;
    };
    // The set of real LAG aggregator ifIndexes (for the "already a member"
    // check): only these count as "another channel".
    const lagSlots = new Set(Array.from(slotIdx.keys()).map(String));

    // Build the channel list, ordered by ifIndex, merging the creation row.
    let lagCreate = Array.from(slotIdx.keys()).map(Number).filter(Number.isFinite).sort((a, b) => a - b)
      .map((idx) => Object.assign(
        { index: idx, _name: chLabel(idx) },
        creationByIdx.get(String(idx)) || {}));
    if (!lagCreate.length) return;   // nothing to show at all

    // Index the supporting tables by aggregator ifIndex.
    const aggByIdx = new Map(); for (const r of (h.lagAgg || [])) aggByIdx.set(String(r.index), r);
    const memByIdx = new Map(); for (const r of (h.lagMembers || [])) memByIdx.set(String(r.index), r);
    // Map agg key -> agg ifIndex, and gather each port's actor key.
    const portKey = new Map();   // portIfIndex -> actor admin key
    const portAttached = new Map(); // portIfIndex -> attached agg id
    const portState = new Map();  // portIfIndex -> actor admin state (hex; a2=LACP, empty=static)
    // LacpState is BITS, lacpActivity(0) first: the first byte's high bit. A
    // port that is not running LACP still has other bits set (0x22 is
    // Aggregation + Defaulted), so "not zero" is not the test.
    const lacpActive = (st) => {
      const hex = String(st == null ? '' : st).replace(/0x|\s|\(hex\)/gi, '');
      return /^[0-9a-f]{2}/i.test(hex) && (parseInt(hex.slice(0, 2), 16) & 0x80) !== 0;
    };
    for (const r of (h.lagPortKey || [])) {
      portKey.set(String(r.index), dv2(r.dot3adAggPortActorAdminKey));
      portAttached.set(String(r.index), dv2(r.dot3adAggPortAttachedAggID));
      portState.set(String(r.index), String(dv2(r.dot3adAggPortActorAdminState) || '').trim());
    }
    // Interface names by ifIndex, for showing member/port names.
    const nameByIdx = new Map();
    for (const r of (h.interfaces || [])) nameByIdx.set(String(r.index), dv(r.rlifPresentName) || String(r.index));

    const sc = (k) => (h.scalars && h.scalars[k]);
    const maxPorts = sc('rlDot3adAggMaxPortsInTrunks') ? dv2(sc('rlDot3adAggMaxPortsInTrunks')) : '';


    const OIDS = {
      createTrunk: '1.3.6.1.4.1.9.6.1.101.65.6.1.1',
      createLacp: '1.3.6.1.4.1.9.6.1.101.65.6.1.2',
      aggAdminKey: '1.2.840.10006.300.43.1.1.1.1.6',
      portActorKey: '1.2.840.10006.300.43.1.2.1.1.4',
      portActorState: '1.2.840.10006.300.43.1.2.1.1.20',
      balanceLayer: '1.3.6.1.4.1.9.6.1.101.65.2.1.2'
    };

    const setVb = (varbinds) => snmpSetResult(s, varbinds).then((res) => ({ ok: res.ok, b: res.body }));

    // Take a port out of its channel. Tested on a C1300 (firmware 4.1.9.92):
    // the switch refuses (WrongValue) a key change on its own, whether to 0
    // or to the port's own ifIndex; it takes the key and the actor admin
    // state together in one SET. 0x22 (Aggregation + Defaulted) is the state
    // every standalone port reads back, so the port ends exactly as a port
    // that was never in a channel. Adding already sends state + key together.
    const STANDALONE_STATE = '22';
    const leaveChannel = (pIdx) => [
      { oid: OIDS.portActorState + '.' + pIdx, type: 'OctetString', valueHex: STANDALONE_STATE },
      { oid: OIDS.portActorKey + '.' + pIdx, type: 'Integer', value: 0 }
    ];

    // The channel table (design v3): only channels with members, as
    // Channel, Members, Mode, Status and Open / Shut down / Clear. An empty
    // channel is reached through "+ New port channel" in the card header.
    const ifRowOf = (idx) => (h.interfaces || []).find((x) => String(x.index) === String(idx)) || null;
    const chans = lagCreate.map((c) => {
      const aggIdx = String(c.index);
      const agg = aggByIdx.get(aggIdx);
      const mem = memByIdx.get(aggIdx);
      // A port is a CONFIGURED member when its actor admin key equals this
      // aggregator's key (= the aggregator ifIndex). The bitmap
      // (dot3adAggPortListPorts) only lists ACTIVELY aggregated ports, so a
      // configured-but-down member would be missed. Prefer the key match, and
      // fall back to the bitmap if no key matches.
      const keyMembers = [];
      const normKey = (v) => String(v == null ? '' : v).replace(/[,\s]/g, '');
      for (const [pIdx, k] of portKey) { if (normKey(k) === aggIdx && pIdx !== aggIdx) keyMembers.push(Number(pIdx)); }
      const bitMembers = mem ? decodePortList(mem.dot3adAggPortListPorts && (mem.dot3adAggPortListPorts.value !== undefined ? mem.dot3adAggPortListPorts.value : mem.dot3adAggPortListPorts.display)) : [];
      const members = keyMembers.length ? keyMembers.sort((a, b) => a - b) : bitMembers;
      // Mode from the members' actual actor state (the creation-table flags are
      // not writable/reliable): a member running LACP has LACP_Activity set
      // (e.g. "a2"); a static member's state lacks it ("22", "00" or empty).
      const anyLacp = members.some((p) => lacpActive(portState.get(String(p))));
      const mode = !members.length ? '\u2014' : (anyLacp ? 'LACP' : 'static');
      const memNames = members.map((p) => nameByIdx.get(String(p)) || ('if' + p)).join(', ') || '\u2014';
      const chName = c._name || nameByIdx.get(aggIdx) || ('Po/' + aggIdx);
      const memberKeyInfo = members.map((p) => (nameByIdx.get(String(p)) || ('if' + p)) + ' key=' + (portKey.get(String(p)) || '?')).join(', ') || '\u2014';
      const chIfxNum = parseInt(aggIdx, 10);
      // Row-click and Open show the channel as the interface it is (its
      // aggregator ifIndex), with a leading Membership tab.
      const openIt = () => {
        if (!Number.isFinite(chIfxNum)) { openTabbedPopout(s, 'Port channel ' + chName, [{ label: 'Membership', fill: (pane, close) => editChannel(c, agg, members, pane, close) }], []); return; }
        const chDetail = buildChannelDetail(s, h, chIfxNum, chName, { mode, memNames, memberKeyInfo });
        const membershipTab = { label: 'Membership', fill: (pane, close) => { editChannel(c, agg, members, pane, close); } };
        openPortDetail(s, chDetail, { title: 'Port channel ' + chName, leadingTabs: [membershipTab] });
      };
      return { c, aggIdx, agg, members, bitMembers, anyLacp, mode, memNames, chName, chIfxNum, openIt };
    });
    const used = chans.filter((x) => x.members.length);
    const free = chans.find((x) => !x.members.length);
    if (p) setHeadActions(p, s.target && free ? headBtn('+ New port channel', () => free.openIt(),
      'Make ' + free.chName + ' a port channel' + (maxPorts ? ', of up to ' + maxPorts + ' ports' : '')) : null);
    const shape = used.length ? 'list' : 'none';
    if (s._ktReconcile && p && p._pcShape !== shape) { s._ktStructural = true; return; }
    if (p) p._pcShape = shape;
    if (!used.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port channel is set up. A port channel joins two or more links to the same switch into one, for more speed and a spare if one link fails.'));
      return;
    }
    const rows = used.map((x) => {
      const chRow = ifRowOf(x.chIfxNum);
      const adminUp = chRow ? !/down|disabled/i.test(String(dv(chRow.rlifPresentAdminStatus) || '')) : true;
      const operUp = chRow ? /^up|^1$/i.test(String(dv(chRow.rlifPresentOperStatus) || '')) : false;
      const active = x.bitMembers.filter((m) => x.members.includes(m)).length;
      const swMode = Number.isFinite(x.chIfxNum) ? buildChannelDetail(s, h, x.chIfxNum, x.chName).sw.mode : '';
      const status = !adminUp ? { pill: 'idle', v: 'Shut down' }
        : (operUp ? { pill: active < x.members.length ? 'warn' : 'good', v: 'Up, ' + active + ' of ' + x.members.length + ' active' }
          : { pill: 'crit', v: 'Down, 0 of ' + x.members.length + ' active' });
      const acts = [actBtn('Open', () => x.openIt(), '', 'Members, mode and the channel\u2019s port settings')];
      if (Number.isFinite(x.chIfxNum)) {
        acts.push(actBtnConfirm(adminUp ? 'Shut down' : 'Turn on', (e) => {
          runButtonAction(e.currentTarget, {
            failLabel: adminUp ? 'Shut down' : 'Turn on',
            run: () => apiPost('/api/port/admin', { target: s.target, ifIndex: x.chIfxNum, action: adminUp ? 'down' : 'up' }),
            onApplied: () => markConfigDirty(s),
            settle: () => refreshTables(s, ['interfaces', 'lagAgg', 'lagMembers', 'lagCreation', 'lagPortKey'])
          });
        }, adminUp ? 'danger' : '', (adminUp ? 'Shut down ' : 'Turn on ') + x.chName));
      }
      acts.push(actBtnConfirm('Clear', (e) => clearChannel(e.currentTarget, x.members), 'danger', 'Take every port out of ' + x.chName));
      return {
        key: 'ch:' + x.aggIdx,
        cells: [{ click: { open: x.openIt }, v: x.chName },
          { v: x.memNames, mono: true },
          { v: (x.anyLacp ? 'LACP' : 'Static') + (swMode ? ', ' + swMode : '') },
          status,
          { cellNode: actGroup(acts), sig: (adminUp ? 'up' : 'down') + '|' + x.members.length }]
      };
    });
    mountInto(body, s, p, 'channels', ['Channel', 'Members', 'Mode', 'Status', ''], rows);
    // The Membership editor: a tab in the channel's pop-out (A5).
    function editChannel(c, agg, currentMembers, host, popClose) {
      const aggIdx = String(c.index);
      const form = el('div', 'snmp-form acl-form');
      const modeSec = formSection('Mode');
      const grid = modeSec.body;
      // Mode: static or LACP - the only two modes a port channel has here
      // (CLI "channel-group N mode on|auto"). There is no "off": a channel with
      // no members is simply empty, and the members' actor state is written as
      // either LACP (a2) or static (00).
      const modeSel = el('select');
      for (const m of [['static', 'static'], ['lacp', 'LACP']]) { const o = el('option', '', m[1]); o.value = m[0]; modeSel.appendChild(o); }
      // Current mode from members' actor state (not the unreliable creation flags).
      // An empty channel starts on static, which is what the old "off" choice
      // wrote when members were added under it.
      modeSel.value = currentMembers.some((p) => lacpActive(portState.get(String(p)))) ? 'lacp' : 'static';
      grid.appendChild(field('Mode', modeSel));
      form.appendChild(modeSec.sec);

      // Members: picked on the front panel, as on the other port pages, with
      // the current members picked. A port in a different channel can't be
      // picked. Each pick is { checked, disabled, dataset.port } for Save.
      const memSec = formSection('Member ports');
      memSec.body.classList.add('acl-stack');
      const memWrap = el('div', 'ch-face');
      const cur = new Set(currentMembers.map(String));
      const D = derivePorts(s, h);
      const face = el('div', 'fp-face ep-face');
      const picked = el('div', 'card-sub');
      picked.setAttribute('aria-live', 'polite');
      const checks = [];
      const sayPicked = () => {
        const names = checks.filter((c) => c.checked).map((c) => c.name);
        picked.textContent = names.length ? 'Members: ' + names.join(', ') : 'No member ports picked.';
      };
      for (const list of facePorts(D).blocks) {
        const block = el('div', 'fp-block');
        for (const r of list) {
          const name = String(dv(r.rlifPresentName) || r.index);
          if (!(/^(gi|te|fa|fo|tw|fi|hu)/i.test(name) || /ethernet/i.test(name))) continue;   // physical ports only
          const pIdx = String(r.index);
          // A port is only unavailable if it is a member of a DIFFERENT real LAG
          // slot. The standard dot3adAggPortAttachedAggID returns a port's own
          // individual aggregator (its own ifIndex) when it is standalone - that
          // is NOT another channel, so only disable when the attached id is one of
          // our LAG aggregator slots and isn't this one.
          const att = String(portAttached.get(pIdx) || '');
          const inOtherLag = att && att !== '0' && att !== aggIdx && lagSlots.has(att) && !cur.has(pIdx);
          const poe = D.poeByPort.get(name);
          const btn = el('button', faceClass(frontPortState(r, poe), D.uplinks.get(name) || D.uplinks.get(pIdx)) + ' ep-pick', faceLabel(name));
          btn.type = 'button';
          btn.setAttribute('aria-label', 'Pick ' + name);
          btn.title = inOtherLag ? name + ', in another channel' : name;
          placeOnFace(btn, name, list, r);
          const pick = { name, checked: cur.has(pIdx), disabled: !!inOtherLag, dataset: { port: pIdx } };
          const show = () => { btn.classList.toggle('sel', pick.checked); btn.setAttribute('aria-pressed', pick.checked ? 'true' : 'false'); };
          if (inOtherLag) btn.disabled = true;
          btn.addEventListener('click', () => { pick.checked = !pick.checked; show(); sayPicked(); });
          show();
          checks.push(pick);
          block.appendChild(btn);
        }
        if (block.childNodes.length) face.appendChild(block);
      }
      memWrap.appendChild(face);
      memWrap.appendChild(picked);
      sayPicked();
      memSec.body.appendChild(memWrap);
      form.appendChild(memSec.sec);

      // Changing membership or mode re-forms a live link, so Save asks for a
      // second tap (B8: the click is drastic).
      const { actions, apply: save, msg } = applyActions('Save');
      withConfirm(save, (ev) => {
        clear(msg);
        const mode = modeSel.value;
        // The creation-table flags (rlDot3adAggCreationTrunk/Lacp) are NotWritable
        // on this firmware - they describe capability, not config. Channel
        // membership is driven entirely by the port's actor admin KEY: setting a
        // port's key to the aggregator's key (= its ifIndex here, e.g. 1000 for
        // Po1), together with its state, joins it; leaveChannel removes it. Static vs LACP is the LACP_Activity
        // bit of the actor admin STATE (bit 0): LACP = active, static = cleared.
        const want = new Set(checks.filter((cb) => cb.checked).map((cb) => cb.dataset.port));
        // CONFIRMED from CLI-configured members in BOTH modes (LAG debug):
        //   - key is always the aggregator ifIndex (1000 for Po1), in both modes.
        //   - LACP ("mode auto"): ActorAdminState = 0xa2 (LACP_Activity +
        //     Aggregation + Defaulted).
        //   - static ("mode on"): ActorAdminState = empty / all-zero (LACP off).
        // So the ONLY mode difference is the state octet; the key is identical.
        const keyVal = parseInt(aggIdx, 10);
        const stateHex = (mode === 'lacp') ? 'a2' : '00';   // confirmed: LACP=a2, static=0
        // The switch will NOT change a member's mode in place (WrongValue). So
        // the mode is changed by BREAKING the port out of the LAG (key->0) and
        // RE-ADDING it with the new state. We therefore split the writes into
        // two sequential phases: remove first, then add. A member whose mode is
        // unchanged is left alone.
        const curMode = (pIdx) => (lacpActive(portState.get(String(pIdx))) ? 'lacp' : 'static');
        const removeSteps = [];   // phase 1: key -> 0
        const addSteps = [];      // phase 2: state + key
        const rollbackSteps = [];  // restore phase-1 ports if phase 2 fails
        // The original state hex of a currently-LACP member is 0xa2; a static
        // member's is empty/00. Used to restore a mode-changed member on rollback.
        const origStateHex = (pIdx) => (curMode(pIdx) === 'lacp' ? 'a2' : '00');
        for (const cb of checks) {
          const pIdx = cb.dataset.port;
          const was = cur.has(pIdx);
          const now = want.has(pIdx);
          const modeChanged = was && now && (curMode(pIdx) !== mode);
          if (now && !was) {
            // New member: add with the chosen mode.
            addSteps.push({ oid: OIDS.portActorState + '.' + pIdx, type: 'OctetString', valueHex: stateHex });
            addSteps.push({ oid: OIDS.portActorKey + '.' + pIdx, type: 'Integer', value: keyVal });
          } else if (!now && was) {
            // Removed member: break out (intended removal - not rolled back).
            removeSteps.push(...leaveChannel(pIdx));
          } else if (modeChanged) {
            // Staying, but mode changed: break out (phase 1) then re-add (phase 2).
            // Capture how to restore it if the re-add fails.
            removeSteps.push(...leaveChannel(pIdx));
            addSteps.push({ oid: OIDS.portActorState + '.' + pIdx, type: 'OctetString', valueHex: stateHex });
            addSteps.push({ oid: OIDS.portActorKey + '.' + pIdx, type: 'Integer', value: keyVal });
            rollbackSteps.push({ oid: OIDS.portActorState + '.' + pIdx, type: 'OctetString', valueHex: origStateHex(pIdx) });
            rollbackSteps.push({ oid: OIDS.portActorKey + '.' + pIdx, type: 'Integer', value: keyVal });
          }
        }
        if (!removeSteps.length && !addSteps.length) { msg.appendChild(el('div', 'card-sub', 'No changes.')); return; }
        runButtonAction(ev.currentTarget, {
          failLabel: 'Save channel', spinLabel: 'Saving\u2026',
          run: async () => {
            try {
              let failed = null;
              let phase1Done = false;
              if (removeSteps.length) { const r = await setVb(removeSteps); if (!r.ok || r.b.error) failed = r.b.error || 'remove failed'; else phase1Done = true; }
              if (!failed && addSteps.length) {
                await new Promise((res) => setTimeout(res, 400));
                const r2 = await setVb(addSteps); if (!r2.ok || r2.b.error) failed = r2.b.error || 'add failed';
              }
              if (failed && phase1Done && rollbackSteps.length) {
                try {
                  await new Promise((res) => setTimeout(res, 300));
                  const rb = await setVb(rollbackSteps);
                  if (!rb.ok || rb.b.error) toast('The mode change failed, and putting the member ports back failed too. Check each member port\u2019s LACP setting on LAG Management: ' + (rb.b.error || failed), 'error');
                  else toast('The mode change failed, so the member ports were put back as they were.', 'error');
                } catch (e) { toast('The mode change failed, and putting the member ports back failed too. Check each member port\u2019s LACP setting on LAG Management: ' + e.message, 'error'); }
              }
              return failed ? { ok: false, error: failed } : { ok: true };
            } catch (e) { return { ok: false, error: e.message }; }
          },
          ok: (r) => r && r.ok,
          error: (r) => { msg.appendChild(errLine('Change failed: ' + ((r && r.error) || 'the switch gave no reason'))); return (r && r.error) || 'the switch gave no reason'; },
          onApplied: () => { markConfigDirty(s, modeSel); },
          // LACP takes a few seconds to re-form the channel, so the spinner
          // holds for the first read-back; a short-handed channel is read once
          // more a little later.
          settle: () => {
            const expect = want.size;
            return new Promise((res) => setTimeout(res, 4000)).then(() => refreshLagTables(s)).then((memCount) => {
              if (memCount < expect) setTimeout(() => refreshLagTables(s), 5000);
            });
          }
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      host.appendChild(form);
    }

    // Clear: take every member out (leaveChannel: state + key in one SET).
    // The two-tap Delete-style button already confirmed it (B6).
    function clearChannel(btn, members) {
      const steps = [];
      for (const pIdx of members) steps.push(...leaveChannel(pIdx));
      runButtonAction(btn, {
        failLabel: 'Clear port channel',
        run: () => setVb(steps),
        ok: (r) => r && r.ok && !(r.b && r.b.error),
        error: (r) => (r && r.b && r.b.error) || 'the switch rejected it',
        onApplied: () => markConfigDirty(s),
        settle: () => new Promise((res) => setTimeout(res, 2000)).then(() => refreshLagTables(s))
      });
    }
  }
