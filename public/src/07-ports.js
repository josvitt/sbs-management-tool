  // =================================================================
  // 07-ports.js: Per-port editors: interface settings, voice VLAN, switchport, 802.1X per port, counters and port actions; static MAC entries.
  // =================================================================

  // ---- static MAC entries (dot1qStaticUnicastTable) ----
  // Index: { dot1qFdbId (VLAN), MAC (6 bytes), ReceivePort (0 = any) }.
  // Create: Status = permanent(3) + AllowedToGoTo (bridge-port bitmap).
  // Delete: Status = invalid(2). The standard learned FDB (dot1qTpFdbStatus)
  // is read-only, so only static entries can be removed via SNMP; a learned
  // entry is cleared by bouncing its port or letting it age out.
  const STATIC_MAC = {
    allowedToGoTo: '1.3.6.1.2.1.17.7.1.3.1.1.3',  // dot1qStaticUnicastAllowedToGoTo (PortList)
    status:        '1.3.6.1.2.1.17.7.1.3.1.1.4'   // dot1qStaticUnicastStatus (INTEGER)
  };
  // "AA:BB:CC:DD:EE:FF" -> "170.187.204.221.238.255" (dotted decimal, for the OID index).
  function macToOidBytes(mac) {
    const parts = String(mac).trim().split(/[:\-.]/).map((h) => parseInt(h, 16));
    if (parts.length !== 6 || parts.some((n) => !Number.isFinite(n) || n < 0 || n > 255)) return null;
    return parts.join('.');
  }
  // Validate a MAC address string.
  function isValidMac(mac) { return /^([0-9a-f]{2}[:\-]){5}[0-9a-f]{2}$/i.test(String(mac).trim()); }

  // Voice VLAN Telephony OUI prefix = OCTET STRING(SIZE 3). On this firmware the
  // index is the 3 raw bytes with NO length prefix (e.g. OUI AA-BB-CC indexes as
  // "170.187.204", not "3.170.187.204" - verified against a switch-created row).
  // Encode "AA-BB-CC" (3 hex octets) to "b1.b2.b3", or null if invalid; decode back.
  function ouiToOidIndex(oui) {
    const parts = String(oui || '').trim().split(/[:\-.\s]+/).map((h) => parseInt(h, 16));
    if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n) || n < 0 || n > 255)) return null;
    return parts.join('.');
  }
  function ouiIndexToStr(idx) {
    const p = String(idx || '').split('.').map((n) => parseInt(n, 10));
    if (p.length !== 3 || p.some((n) => !Number.isFinite(n) || n < 0 || n > 255)) return String(idx || '');
    return p.map((n) => n.toString(16).padStart(2, '0')).join('-');
  }

  // Build the static-table index suffix: <vlan>.<mac bytes>.<receivePort>.
  function staticMacSuffix(vlan, mac, receivePort) {
    const mb = macToOidBytes(mac);
    if (mb === null) return null;
    return vlan + '.' + mb + '.' + (receivePort || 0);
  }

  // Create a static MAC entry. Verified against a real entry the switch made:
  // the PORT is encoded in the index as the ReceivePort (last arc), and the only
  // thing written is Status = permanent(3). dot1qStaticUnicastAllowedToGoTo is
  // NOT set (writing it was the WrongValue). Index: <vlan>.<mac bytes>.<port>.
  async function addStaticMac(s, vlan, mac, bridgePort, status) {
    const suffix = staticMacSuffix(vlan, mac, parseInt(bridgePort, 10));
    if (!suffix) throw new Error('invalid MAC address');
    // status: permanent(3) default, deleteOnReset(4), deleteOnTimeout(5),
    // secure(1). Any of these creates the entry; writing invalid(2) deletes.
    const st = [1, 3, 4, 5].indexOf(parseInt(status, 10)) !== -1 ? parseInt(status, 10) : 3;
    await snmpSet(s, { oid: STATIC_MAC.status + '.' + suffix, type: 'Integer', value: st });
  }
  // Delete a static MAC entry: Status = invalid(2) at the same index (the port
  // is part of the index, so the caller passes the entry's receive port).
  async function deleteStaticMac(s, vlan, mac, bridgePort) {
    const suffix = staticMacSuffix(vlan, mac, parseInt(bridgePort, 10) || 0);
    if (!suffix) throw new Error('invalid MAC address');
    await snmpSet(s, { oid: STATIC_MAC.status + '.' + suffix, type: 'Integer', value: 2 }); // invalid = delete
  }

  // The add-static-MAC form (popout): MAC, VLAN, and the port to map it to.
  function openStaticMacForm(s, h) {
    // Port options: each bridge port -> its interface name. AllowedToGoTo is a
    // bridge-port bitmap, so we offer bridge-port numbers labelled by name.
    const cv = (c) => (c == null ? '' : (c.value !== undefined ? c.value : c.display));
    const nameByIfx = new Map();
    for (const r of (h.interfaces || [])) { const nm = String(cv(r.rlifPresentName) || '').trim(); if (nm) nameByIfx.set(String(r.index), nm); }
    const portOpts = [];
    for (const r of (h.bridgePorts || [])) {
      const bp = String(r.index);
      const ifx = String(cv(r.dot1dBasePortIfIndex) || '');
      const nm = nameByIfx.get(ifx);
      if (nm && !/^\d+$/.test(nm)) portOpts.push({ label: nm + ' (bridge ' + bp + ')', value: bp, sort: nm });
    }
    portOpts.sort((a, b) => String(a.sort).localeCompare(String(b.sort), undefined, { numeric: true }));
    const vlanOpts = (h.vlans || []).map((v) => ({ label: 'VLAN ' + v.index, value: String(v.index) }));

    const tabs = [{ label: 'Add static MAC', fill: (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('Static MAC entry');
      const macIn = el('input'); macIn.type = 'text'; macIn.placeholder = 'AA:BB:CC:DD:EE:FF'; macIn.maxLength = 17;
      sec.body.appendChild(field('MAC address', macIn));
      const vlanSel = vlanOpts.length ? selectInput(vlanOpts, vlanOpts[0].value) : (() => { const i = el('input'); i.type = 'number'; i.min = '1'; i.max = '4094'; i.value = '1'; return i; })();
      sec.body.appendChild(field('VLAN', vlanSel));
      const portSel = portOpts.length ? selectInput(portOpts, portOpts[0].value) : (() => { const i = el('input'); i.type = 'number'; i.min = '1'; i.placeholder = 'bridge port #'; return i; })();
      sec.body.appendChild(field('Port', portSel));
      // Status matches the switch's own dialog (dot1qStaticUnicastStatus):
      // Permanent(3), Delete on reset(4), Delete on timeout(5), Secure(1=other).
      const statusSel = selectInput([
        { label: 'Permanent', value: '3' },
        { label: 'Delete on reset', value: '4' },
        { label: 'Delete on timeout', value: '5' },
        { label: 'Secure', value: '1' }
      ], '3');
      sec.body.appendChild(field('Status', statusSel));
      form.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add static MAC');
      const msg = el('div', 'port-detail-msg');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const mac = (macIn.value || '').trim();
        if (!isValidMac(mac)) { msg.appendChild(errLine('Enter a MAC like AA:BB:CC:DD:EE:FF.')); return; }
        const vlan = parseInt(vlanSel.value, 10);
        const bp = parseInt(portSel.value, 10);
        if (!Number.isFinite(vlan) || !Number.isFinite(bp)) { msg.appendChild(errLine('Choose a VLAN and port.')); return; }
        const status = parseInt(statusSel.value, 10) || 3;
        runButtonAction(ev.currentTarget, {
          failLabel: 'Add static MAC', spinLabel: 'Adding\u2026',
          run: () => addStaticMac(s, vlan, mac, bp, status).then(() => ({ ok: true }), (e) => ({ ok: false, error: e.message })),
          ok: (r) => r && r.ok,
          error: (r) => { msg.appendChild(errLine('Could not add static MAC \u2014 ' + ((r && r.error) || 'the switch gave no reason'))); return (r && r.error) || 'the switch gave no reason'; },
          onApplied: () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); markConfigDirty(s); s._macFetchedAt = 0; },
          settle: () => new Promise((res) => setTimeout(() => refreshTables(s, ['macTable']).then(res, res), 800))
        });
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
    } }];
    openTabbedPopout(s, 'Add static MAC', tabs, []);
  }

  // Physical interface settings editor: speed, duplex, auto-negotiation, flow
  // control, MDI/MDIX, and the port description (ifAlias). All are SNMP SETs to
  // swIfTable columns (and ifAlias). Speed/duplex only take effect when auto-neg
  // is disabled, so those two are disabled in the UI while auto-neg is on.
  const IFSET = {
    speed:  { oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.15' },
    duplex: { oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.3' },
    autoneg:{ oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.16' },
    flow:   { oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.14' },
    mdix:   { oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.28' },
    alias:  { oid: '1.3.6.1.2.1.31.1.1.1.18' },
    caps:   { oid: '1.3.6.1.4.1.9.6.1.101.43.1.1.46' },  // swIfPortCapabilities (BITS)
    // Per-port Voice VLAN table. The diagnostic showed the GUI-added port lives in
    // vlanVoiceOUIBasedPortTable (.12.5) - the .4 table is empty on this firmware.
    // A working port has VlanIndex (.2) set to the voice VLAN BEFORE Enable (.1);
    // VlanIndex is Unsigned32 ('Gauge'), not Integer.
    voiceEnable: { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.1' },  // Enable (TruthValue)
    voiceVlanIdx: { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.2' }, // VlanIndex (Unsigned32)
    voiceSecure: { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.3' },  // Secure (TruthValue)
    voiceMembership: { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.4' }, // CurrentMembership (ro)
    voiceQos: { oid: '1.3.6.1.4.1.9.6.1.101.48.54.12.5.1.5' }      // QosMode (src(1)/all(2))
  };
  // AutoNegCapabilitiesBits positions -> the speeds they imply.
  const CAP_BITS = {
    2: 10, 3: 10,          // tenHalf / tenFull -> 10 Mb/s
    4: 100, 5: 100,        // fastHalf / fastFull -> 100 Mb/s
    6: 1000, 7: 1000,      // gigaHalf / gigaFull -> 1 Gb/s
    8: '10g',              // tenGigaFull -> 10 Gb/s (admin value 10)
    9: 5000,               // fiveGigaFull
    10: 2500,              // twoPointFiveGigaFull
    11: 25000, 12: 40000, 13: 50000, 14: 100000, 15: 200000
  };
  // swIfSpeedAdminMode values. The MIB says "bits per second" but the switch
  // rejects bps values with WrongValue, and notes "A value of 10 is returned
  // for 10G" - so the encoding is Mb/s, with 10G special-cased as the literal
  // 10. On a port that runs at 10 Mb/s the same 10 is 10 Mb/s ("speed 10" in
  // the configuration, .253, 24 Dec 2026): tenIsMegabits says which.
  const SPEED_OPTS = [{ label: 'Not set', value: 0 },
    { label: '100 Mb/s', value: 100 }, { label: '1 Gb/s', value: 1000 },
    { label: '2.5 Gb/s', value: 2500 }, { label: '5 Gb/s', value: 5000 }, { label: '10 Gb/s', value: 10 }];
  /** Whether an admin speed of 10 is 10 Mb/s on this port (gigabit copper), not 10 Gb/s. */
  const tenIsMegabits = (speeds, name) => (speeds instanceof Set ? !!speeds.tenMegabit : /^gi|^ge\d/i.test(String(name || '')));
  /** The speeds to offer for one port, 10 named for what it means there. */
  function speedOptsFor(speeds, name) {
    if (!tenIsMegabits(speeds, name)) return SPEED_OPTS;
    return [SPEED_OPTS[0], { label: '10 Mb/s', value: 10 }].concat(SPEED_OPTS.slice(1).filter((o) => o.value !== 10));
  }
  const DUPLEX_OPTS = [{ label: 'Half', value: 2 }, { label: 'Full', value: 3 }, { label: 'None', value: 1 }];
  const AUTONEG_OPTS = [{ label: 'Enable', value: 1 }, { label: 'Disable', value: 2 }];
  const FLOW_OPTS = [{ label: 'Enable', value: 1 }, { label: 'Disable', value: 2 }, { label: 'Auto Negotiation', value: 3 }];
  const MDIX_OPTS = [{ label: 'MDIX', value: 1 }, { label: 'MDI', value: 2 }, { label: 'Auto', value: 3 }];

  // The Port Settings page's link fields beyond speed, duplex, flow control
  // and MDI/MDIX (docs/GUI-PAGES.md, Port Management > Port Settings > Edit):
  // Link Status SNMP Traps (ifLinkUpDownTrapEnable), Auto Advertisement
  // (swIfAdminSpeedDuplexAutoNegotiationLocalCapabilities, BITS), Preference
  // Mode (swIfAutoNegotiationMasterSlavePreference) and Back Pressure
  // (swIfBackPressureMode). Encoded from what .253 holds (SWITCH-NOTES,
  // "Port Settings link fields").
  const LINK_OIDS = {
    linkTrap: '1.3.6.1.2.1.31.1.1.1.14',               // enabled(1) / disabled(2)
    advertise: '1.3.6.1.4.1.9.6.1.101.43.1.1.40',      // AutoNegCapabilitiesBits
    advertiseOper: '1.3.6.1.4.1.9.6.1.101.43.1.1.41',  // read only
    msPref: '1.3.6.1.4.1.9.6.1.101.43.1.1.45',         // preferMaster(1) / preferSlave(2)
    backPressure: '1.3.6.1.4.1.9.6.1.101.43.1.1.5'     // enable(1) / disable(2)
  };
  // AutoNegCapabilitiesBits positions, in the switch's page's order. Bit 0
  // (default) is Max Capability: the port offers every speed it has.
  const ADV_BITS = [[3, '10 Full'], [5, '100 Full'], [2, '10 Half'], [4, '100 Half'], [7, '1000 Full'], [10, '2500 Full'], [9, '5000 Full'], [8, '10G Full']];
  const ADV_MAX = 0;

  /** The bit positions set in a BITS value given as hex ("bd0000"). */
  function bitsOfHex(hex) {
    const out = new Set();
    const h = String(hex || '').replace(/[^0-9a-f]/gi, '');
    for (let i = 0; i + 1 < h.length; i += 2) {
      const b = parseInt(h.substr(i, 2), 16);
      for (let k = 0; k < 8; k++) if (b & (0x80 >> k)) out.add((i / 2) * 8 + k);
    }
    return out;
  }

  /** A BITS value as hex, `bytes` long (the switch's are 3 bytes). */
  function hexOfBits(bits, bytes) {
    const b = new Array(bytes).fill(0);
    for (const k of bits) if (k >> 3 < bytes) b[k >> 3] |= 0x80 >> (k & 7);
    return b.map((x) => x.toString(16).padStart(2, '0')).join('');
  }

  /**
   * The value Auto Advertisement sends: Max Capability is the default bit
   * with every speed the port has (what the switch holds for it, "bd0000"
   * on a 1G copper port); otherwise only the speeds chosen. `caps` is the
   * port's swIfPortCapabilities as hex.
   */
  function advertiseHex(max, chosen, caps) {
    const bytes = Math.max(3, String(caps || '').replace(/[^0-9a-f]/gi, '').length / 2);
    if (max) { const all = bitsOfHex(caps); all.add(ADV_MAX); return hexOfBits(all, bytes); }
    return hexOfBits(chosen, bytes);
  }

  /** The advertisement in words: "Max Capability" or "100 Full, 1000 Full". */
  function advertiseWords(hex) {
    const bits = bitsOfHex(hex);
    if (bits.has(ADV_MAX)) return 'Max Capability';
    if (bits.has(1)) return 'not known while the link is down';
    const w = ADV_BITS.filter(([k]) => bits.has(k)).map(([, label]) => label);
    return w.length ? w.join(', ') : 'none';
  }

  /**
   * The SETs for the link fields that changed, one varbind a step, in the
   * order the editor applies them: [name, varbind]. was and want hold
   * linkTrap, msPref and backPressure (numbers) and advertise (hex).
   */
  function linkSettingsSteps(ix, was, want) {
    const steps = [];
    for (const k of ['linkTrap', 'msPref', 'backPressure']) {
      if (want[k] != null && want[k] !== was[k]) steps.push([k, { oid: LINK_OIDS[k] + '.' + ix, type: 'Integer', value: want[k] }]);
    }
    if (want.advertise != null && want.advertise !== was.advertise) steps.push(['advertise', { oid: LINK_OIDS.advertise + '.' + ix, type: 'OctetString', valueHex: want.advertise }]);
    return steps;
  }

  // Fetch this one port's physical settings + alias on demand (not polled in
  // bulk). Returns { speed, duplex, autoneg, flow, mdix, alias }.
  // Decode a swIfPortCapabilities BITS varbind into a Set of supported speed
  // values (matching the SPEED_OPTS values: 100, 1000, 2500, 5000, and '10' for
  // 10G). BITS are MSB-first: byte 0 bit 7 is bit position 0. Returns null if
  // the value can't be decoded (so the caller offers all speeds rather than
  // wrongly hiding them).
  function decodeCapsToSpeeds(vb) {
    let bytes = null;
    const raw = vb && (vb.value !== undefined ? vb.value : vb.display);
    if (raw == null) return null;
    if (Array.isArray(raw)) bytes = raw;
    else if (typeof raw === 'string') {
      const hex = raw.replace(/0x/gi, '').replace(/[^0-9a-fA-F]/g, '');
      if (hex.length >= 2 && hex.length % 2 === 0) {
        bytes = []; for (let i = 0; i < hex.length; i += 2) bytes.push(parseInt(hex.substr(i, 2), 16));
      } else {
        // Maybe a plain integer rendered as a string.
        const n = parseInt(raw, 10);
        if (Number.isFinite(n)) bytes = [(n >> 8) & 0xff, n & 0xff];
      }
    } else if (typeof raw === 'number') {
      bytes = [(raw >> 8) & 0xff, raw & 0xff];
    }
    if (!bytes || !bytes.length) return null;
    const speeds = new Set();
    for (let byteIdx = 0; byteIdx < bytes.length; byteIdx++) {
      for (let bit = 0; bit < 8; bit++) {
        const pos = byteIdx * 8 + bit;                 // BITS position
        const set = (bytes[byteIdx] >> (7 - bit)) & 1; // MSB-first
        if (set && CAP_BITS[pos] !== undefined) {
          const sp = CAP_BITS[pos];
          speeds.add(sp === '10g' ? 10 : sp);          // 10G admin value is 10
          if (sp === 10) speeds.tenMegabit = true;
        }
      }
    }
    return speeds.size ? speeds : null;
  }

  async function fetchIfSettings(s, ifx, fields) {
    // fields: optional list of keys to read (speed/duplex/autoneg/flow/mdix/
    // alias). Omitted = all. Keeping the GET to only the fields that matter
    // keeps the control-plane load minimal after a targeted edit.
    const want = fields && fields.length ? new Set(fields) : null;
    const all = { speed: IFSET.speed.oid, duplex: IFSET.duplex.oid, autoneg: IFSET.autoneg.oid,
      flow: IFSET.flow.oid, mdix: IFSET.mdix.oid, alias: IFSET.alias.oid, caps: IFSET.caps.oid,
      voiceEnable: IFSET.voiceEnable.oid, voiceSecure: IFSET.voiceSecure.oid,
      voiceMembership: IFSET.voiceMembership.oid, voiceQos: IFSET.voiceQos.oid,
      linkTrap: LINK_OIDS.linkTrap, advertise: LINK_OIDS.advertise, advertiseOper: LINK_OIDS.advertiseOper,
      msPref: LINK_OIDS.msPref, backPressure: LINK_OIDS.backPressure };
    const oids = Object.entries(all).filter(([k]) => !want || want.has(k)).map(([, oid]) => oid + '.' + ifx);
    const { body: b } = await apiPost('/api/snmp/get', { target: s.target, oids });
    const out = { speed: null, duplex: null, autoneg: null, flow: null, mdix: null, alias: '', speeds: null,
      voiceEnable: null, voiceSecure: null, voiceMembership: null, voiceQos: null,
      linkTrap: null, advertise: null, advertiseOper: null, msPref: null, backPressure: null, capsHex: null };
    const col = (oid) => oid.split('.').slice(0, -1).join('.');
    const map = { [IFSET.speed.oid]: 'speed', [IFSET.duplex.oid]: 'duplex', [IFSET.autoneg.oid]: 'autoneg',
      [IFSET.flow.oid]: 'flow', [IFSET.mdix.oid]: 'mdix', [IFSET.alias.oid]: 'alias', [IFSET.caps.oid]: 'caps',
      [IFSET.voiceEnable.oid]: 'voiceEnable', [IFSET.voiceSecure.oid]: 'voiceSecure',
      [IFSET.voiceMembership.oid]: 'voiceMembership', [IFSET.voiceQos.oid]: 'voiceQos' };
    for (const k of ['linkTrap', 'advertise', 'advertiseOper', 'msPref', 'backPressure']) map[LINK_OIDS[k]] = k;
    const hexOf = (v) => String(v == null ? '' : v).replace(/[^0-9a-f]/gi, '').toLowerCase();
    for (const vb of ((b && b.results) || [])) {
      if (vb.error) continue;
      const k = map[col(String(vb.oid || ''))];
      if (!k) continue;
      if (k === 'alias') out.alias = vb.value != null ? String(vb.value) : '';
      else if (k === 'caps') {
        // Decode the BITS value into the set of supported speeds. The value may
        // arrive as a hex string, a byte array, or a number; handle each.
        out.speeds = decodeCapsToSpeeds(vb);
        out.capsHex = hexOf(vb.value);
      } else if (k === 'advertise' || k === 'advertiseOper') out[k] = hexOf(vb.value);
      else { const n = parseInt(vb.value, 10); out[k] = Number.isFinite(n) ? n : null; }
    }
    return out;
  }

  const rangeStateWords = (l) => (!l || !l.timeRange ? 'N/A' : (l.timeRangeActive ? 'Active' : 'Inactive'));

  function buildInterfaceSettings(s, detail, st, page) {
    const box = el('div', 'port-detail-settings');
    detail.alias = st.alias;   // used by the Apply diff
    const sel = (opts, cur) => { const e = el('select'); e._words = opts.length <= 6; for (const o of opts) { const op = el('option', '', o.label); op.value = String(o.value); if (o.value === cur) op.selected = true; e.appendChild(op); } return e; };
    const grid = el('div', 'snmp-form-grid');
    // LAG Settings' dialog has no duplex, preference, back pressure or MDI/MDIX.
    const lag = isLagIfx(detail.ifIndex);

    const aliasIn = el('input'); aliasIn.type = 'text'; aliasIn.maxLength = 64;
    aliasIn.value = detail.alias != null ? detail.alias : '';
    aliasIn.placeholder = 'port description';
    grid.appendChild(field(lag ? 'Description' : 'Port Description', aliasIn));
    const onOffOpts = [{ label: 'Enable', value: 1 }, { label: 'Disable', value: 2 }];
    // Port Settings' own Administrative Status and Protected Port, in the same
    // form there; elsewhere they are buttons and a section of their own.
    const adminNow = page && page.admin;
    const adminSel = adminNow ? sel([{ label: 'Up', value: 'up' }, { label: 'Down', value: 'down' }], adminNow) : null;
    if (adminSel) {
      grid.appendChild(field('Administrative Status', adminSel));
      if (page.words) grid.appendChild(field('Operational Status', el('span', 'set-value', page.words)));
    }
    const trapSel = st.linkTrap == null ? null : sel(onOffOpts, st.linkTrap);
    if (trapSel) grid.appendChild(field('Link Status SNMP Traps', trapSel));

    // Time Range: the port is up only inside it.
    const rng = page && page.range ? timeRangeFields(s, page.range.timeRange, (l, n) => grid.appendChild(field(l === 'Time range' ? 'Time Range' : 'Time Range Name', n))) : null;
    if (rng) grid.appendChild(field('Operational Time Range State', el('span', 'set-value', rangeStateWords(page.range))));

    const autoSel = sel(AUTONEG_OPTS, st.autoneg);
    grid.appendChild(field(lag ? 'Administrative Auto Negotiation' : 'Auto Negotiation', autoSel));
    // Offer only speeds the port actually supports (from swIfPortCapabilities).
    // Always keep 'auto/unset' (0) and the current value, even if the caps read
    // failed or didn't include it, so the dropdown never hides the real state.
    const supported = st.speeds instanceof Set ? st.speeds : null;
    const speedOpts = speedOptsFor(supported, detail.name || detail.title).filter((o) => o.value === 0 || o.value === st.speed ||
      !supported || supported.has(o.value));
    const speedSel = sel(speedOpts, st.speed);
    const speedField = field(lag ? 'Administrative Speed' : 'Administrative Port Speed', speedSel); grid.appendChild(speedField);
    const duplexSel = sel(DUPLEX_OPTS, st.duplex);
    const duplexField = field('Administrative Duplex Mode', duplexSel); if (!lag) grid.appendChild(duplexField);
    // Speed/duplex only apply when auto-neg is disabled.
    const syncAuto = () => {
      const on = parseInt(autoSel.value, 10) === 1;
      speedSel.disabled = on; duplexSel.disabled = on;
      speedField.title = on ? 'Disable auto-negotiation to set a fixed speed' : '';
      duplexField.title = on ? 'Disable auto-negotiation to set a fixed duplex' : '';
    };
    autoSel.addEventListener('change', syncAuto); syncAuto();
    // Has the user changed a setting that bounces the link? (Apply asks first.)
    let linkTouched = false;
    for (const c of [autoSel, speedSel, duplexSel]) c.addEventListener('change', () => { linkTouched = true; });

    // Auto Advertisement: Max Capability, or the speeds the port offers when
    // it negotiates (only those it has, from swIfPortCapabilities). Greyed
    // while auto-negotiation is off, as on the switch's own page.
    const capBits = bitsOfHex(st.capsHex);
    const advNow = bitsOfHex(st.advertise);
    const advOpts = [{ label: 'Max Capability', value: 'max' }].concat(ADV_BITS.filter(([k]) => capBits.has(k) || advNow.has(k)).map(([k, label]) => ({ label, value: String(k) })));
    const adv = st.advertise == null ? null : checkPick(advOpts, advNow.has(ADV_MAX) ? ['max'] : Array.from(advNow).map(String), 'Auto Advertisement');
    const advBoxes = adv ? Array.from(adv.node.querySelectorAll('input')) : [];
    const syncAdv = () => {
      if (!adv) return;
      const neg = parseInt(autoSel.value, 10) === 1;
      const max = advBoxes[0].checked;
      advBoxes.forEach((b, i) => { b.disabled = !neg || (i > 0 && max); });
    };
    if (adv) {
      const f = field(lag ? 'Administrative Advertisement' : 'Auto Advertisement', adv.node);
      if (st.advertiseOper != null) f.appendChild(el('div', 'card-sub', 'Operational Advertisement: ' + advertiseWords(st.advertiseOper)));
      grid.appendChild(f);
      advBoxes[0].addEventListener('change', syncAdv);
      autoSel.addEventListener('change', syncAdv);
      syncAdv();
    }
    const advWant = () => {
      if (!adv) return null;
      const v = adv.values();
      if (v.indexOf('max') >= 0) return advertiseHex(true, null, st.capsHex);
      return advertiseHex(false, new Set(v.map(Number)), st.capsHex);
    };
    const prefSel = st.msPref == null || lag ? null : sel([{ label: 'Slave', value: 2 }, { label: 'Master', value: 1 }], st.msPref);
    if (prefSel) grid.appendChild(field('Preference Mode', prefSel));
    const bpSel = st.backPressure == null || lag ? null : sel(onOffOpts, st.backPressure);
    if (bpSel) {
      // The switch refuses back pressure while Energy Efficient Ethernet is
      // on for the port (SWITCH-NOTES, "Port Settings link fields").
      const eee = ((((s._ports || {}).data || {}).eee || {}).ports || []).find((x) => x.ifIndex === detail.ifIndex);
      const f = field('Back Pressure', bpSel);
      if (eee && eee.admin && st.backPressure !== 1) {
        bpSel.disabled = true;
        f.appendChild(el('div', 'card-sub', 'Turn off energy saving (EEE) on this port first: the switch takes back pressure only without it.'));
      }
      grid.appendChild(f);
    }

    // Flow control "auto-negotiation" (3) is in the MIB, but the switch
    // refuses it with WrongValue (C1300 4.1.9.92, scripts/switch-test-vlans.js;
    // on and off both work). Offered only on a port that already holds it.
    const flowSel = sel(FLOW_OPTS.filter((o) => o.value !== 3 || st.flow === 3), st.flow);
    flowSel._radios = true;   // the switch has Enable and Disable buttons here, not a box
    grid.appendChild(field(lag ? 'Administrative Flow Control' : 'Flow Control', flowSel));
    const mdixSel = sel(MDIX_OPTS, st.mdix);
    if (!lag) grid.appendChild(field('MDI/MDIX', mdixSel));
    const prot = page && page.prot;
    const protSel = prot ? sel([{ label: 'Enable', value: 1 }, { label: 'Disable', value: 0 }], prot.on ? 1 : 0) : null;
    if (protSel) {
      const f = field(lag ? 'Protected LAG' : 'Protected Port', protSel);
      const up = uplinkOf(s, detail.ifIndex);
      // Protecting the port this app reaches the switch through could cut
      // that path, if this computer sits on another protected port (§B6).
      if (up && !prot.on) { protSel.disabled = true; f.appendChild(el('div', 'card-sub', 'Not offered here: this port faces ' + up + ', so it likely carries this app’s connection to the switch.')); }
      grid.appendChild(f);
    }
    box.appendChild(grid);

    const { actions, apply, msg } = applyActions('Apply interface settings');
    const setOne = (oid, type, value) => snmpSet(s, type === 'OctetString' && oid.startsWith(LINK_OIDS.advertise + '.') ? { oid, type, valueHex: value } : { oid, type, value });
    // Build the ordered diff of changed fields -> SET steps. Returns [] when
    // nothing changed. Kept as a function so the no-changes case can short-circuit
    // before the action runs.
    const buildSteps = (ix) => {
      const newAuto = parseInt(autoSel.value, 10);
      const newSpeed = parseInt(speedSel.value, 10);
      const newDuplex = parseInt(duplexSel.value, 10);
      const newFlow = parseInt(flowSel.value, 10);
      const newMdix = parseInt(mdixSel.value, 10);
      const newAlias = aliasIn.value;
      const steps = [];
      const post = (url, body) => async () => { const r = await apiPost(url, Object.assign({ target: s.target, ifIndex: ix }, body)); const b = (r && r.body) || {}; if (!r || !r.ok || b.error || b.ok === false) throw new Error(b.error || 'the switch gave no reason'); };
      if (protSel && (protSel.value === '1') !== !!prot.on) steps.push(['protected port', post('/api/ports/protected', { on: protSel.value === '1' })]);
      if (rng && rng.value() !== (page.range.timeRange || '')) steps.push(['time range', post('/api/ports/time-range', { name: rng.value() })]);
      if (adminSel && adminSel.value !== adminNow) steps.push(['status', post('/api/port/admin', { action: adminSel.value })]);
      // Order: set auto-neg first (it gates speed/duplex), then the rest.
      if (newAuto !== st.autoneg) steps.push(['autoneg', IFSET.autoneg.oid + '.' + ix, 'Integer', newAuto, newAuto]);
      if (newAuto === 2) {   // only meaningful when auto-neg disabled
        if (newSpeed !== st.speed) steps.push(['speed', IFSET.speed.oid + '.' + ix, 'Integer', newSpeed, newSpeed]);
        if (newDuplex !== st.duplex) steps.push(['duplex', IFSET.duplex.oid + '.' + ix, 'Integer', newDuplex, newDuplex]);
      }
      if (newFlow !== st.flow) steps.push(['flow', IFSET.flow.oid + '.' + ix, 'Integer', newFlow, newFlow]);
      if (newMdix !== st.mdix) steps.push(['mdix', IFSET.mdix.oid + '.' + ix, 'Integer', newMdix, newMdix]);
      if (newAlias !== (detail.alias != null ? detail.alias : '')) steps.push(['alias', IFSET.alias.oid + '.' + ix, 'OctetString', newAlias, newAlias]);
      // The link fields: one varbind each (linkSettingsSteps), as
      // [name, oid, type, value, newState] like the rest.
      const want = { linkTrap: trapSel && parseInt(trapSel.value, 10), msPref: prefSel && parseInt(prefSel.value, 10),
        backPressure: bpSel && parseInt(bpSel.value, 10), advertise: parseInt(autoSel.value, 10) === 1 ? advWant() : null };
      if (want.advertise === '' || (want.advertise != null && !bitsOfHex(want.advertise).size)) want.advertise = null;
      for (const [name, vb] of linkSettingsSteps(ix, st, want)) {
        steps.push([name, vb.oid, vb.type, vb.valueHex != null ? vb.valueHex : vb.value, vb.valueHex != null ? vb.valueHex : vb.value]);
      }
      return steps;
    };
    const ctlByName = { autoneg: autoSel, speed: speedSel, duplex: duplexSel, flow: flowSel, mdix: mdixSel, alias: aliasIn,
      linkTrap: trapSel, msPref: prefSel, backPressure: bpSel, advertise: adv && adv.node };
    // The write button: a change to auto-negotiation, speed or duplex bounces
    // the link, so that asks for a second tap and says why; a description,
    // flow control or MDI/MDIX change applies on the first tap. Then runButtonAction owns the spinner->done/revert lifecycle (standard B6).
    // run() performs the ordered batch; settle() does the computed re-read and the
    // delayed row refreshes. The detailed per-field failure list still goes to the
    // inline msg div (more useful than a generic toast for a multi-field apply).
    withConfirm(apply, (ev) => {
      const ix = detail.ifIndex;
      clear(msg);
      const steps = buildSteps(ix);
      if (!steps.length) { msg.appendChild(el('div', 'card-sub', 'No changes.')); return; }
      runButtonAction(ev.currentTarget, {
        failLabel: 'Apply',
        run: async () => {
          s.writeBusy = true;
          // Suppress the reactive link-trap refresh for a short window - we
          // re-read what we need ourselves after the port bounces.
          s._ifWriteUntil = Date.now() + 12000;
          const failures = [];
          for (const [name, oid, type, value] of steps) {
            try { if (typeof oid === 'function') await oid(); else await setOne(oid, type, value); }
            catch (e) { failures.push(name + ': ' + e.message); }
          }
          s.writeBusy = false;
          const changed = new Set(steps.map((x) => x[0]));
          // A successful SET tells us the new value, so local state is taken from
          // what we set; we only RE-READ fields the switch may have coerced as a
          // side effect (toggling auto-neg can change effective speed/duplex, a
          // speed the port can't do may be rounded).
          if (changed.has('autoneg')) st.autoneg = steps.find((x) => x[0] === 'autoneg')[4];
          if (changed.has('speed')) st.speed = steps.find((x) => x[0] === 'speed')[4];
          if (changed.has('duplex')) st.duplex = steps.find((x) => x[0] === 'duplex')[4];
          if (changed.has('flow')) st.flow = steps.find((x) => x[0] === 'flow')[4];
          if (changed.has('mdix')) st.mdix = steps.find((x) => x[0] === 'mdix')[4];
          if (changed.has('alias')) { const a = steps.find((x) => x[0] === 'alias')[4]; st.alias = a; detail.alias = a; }
          for (const k of ['linkTrap', 'msPref', 'backPressure', 'advertise']) if (changed.has(k)) st[k] = steps.find((x) => x[0] === k)[4];

          const reread = new Set();
          if (changed.has('autoneg')) { reread.add('speed'); reread.add('duplex'); }
          if (changed.has('speed')) reread.add('speed');
          if (changed.has('duplex')) reread.add('duplex');
          // What the port advertises now follows a new advertisement or preference.
          if (changed.has('advertise') || changed.has('msPref') || changed.has('autoneg')) { reread.add('advertise'); reread.add('advertiseOper'); }
          if (changed.has('backPressure')) reread.add('backPressure');
          return { ok: failures.length === 0, failures: failures,
            changedControls: steps.map((x) => ctlByName[x[0]]).filter(Boolean),
            reread: Array.from(reread), ix: ix };
        },
        ok: (res) => res && res.ok,
        error: (res) => {
          const list = (res && res.failures) || [];
          const text = 'Some changes were rejected \u2014 ' + list.join('; ');
          msg.appendChild(errLine(text));
          return text;
        },
        onApplied: (res) => markConfigDirty(s, res.changedControls),
        settle: async (res) => {
          if (res.reread.length) {
            try {
              const fresh = await fetchIfSettings(s, res.ix, res.reread);
              for (const k of res.reread) if (fresh[k] !== null && fresh[k] !== undefined) st[k] = fresh[k];
            } catch (e) { /* non-fatal */ }
          }
          // Reflect local state in the controls (no further reads).
          autoSel.value = String(st.autoneg); speedSel.value = String(st.speed);
          duplexSel.value = String(st.duplex); flowSel.value = String(st.flow);
          mdixSel.value = String(st.mdix); aliasIn.value = st.alias || '';
          if (trapSel) trapSel.value = String(st.linkTrap);
          if (prefSel) prefSel.value = String(st.msPref);
          if (bpSel) bpSel.value = String(st.backPressure);
          if (adv) {
            const now = bitsOfHex(st.advertise);
            advBoxes.forEach((b, i) => { b.checked = i === 0 ? now.has(ADV_MAX) : (!now.has(ADV_MAX) && now.has(Number(b.value))); });
            syncAdv();
            const op = adv.node.parentNode && adv.node.parentNode.querySelector('.card-sub');
            if (op && st.advertiseOper != null) op.textContent = 'Operational Advertisement: ' + advertiseWords(st.advertiseOper);
          }

          syncAuto();
          if (protSel || rng) panelLoad(s, 'portfeatures');
          // The description shows in the port tables at once.
          const row = s.health && (s.health.interfaces || []).find((x) => String(x.index) === String(res.ix));
          if (row) { row.rlifPresentAlias = { value: st.alias || '' }; portRowChanged(s, res.ix); }
          // Update just this port's row in the main table. A short delay lets the
          // link settle; a second read a few seconds later catches the final
          // negotiated speed after renegotiation.
          setTimeout(() => refreshOnePort(s, res.ix), 2500);
          setTimeout(() => refreshOnePort(s, res.ix), 6000);
        }
      });
    }, {
      when: () => buildSteps(detail.ifIndex).some((x) => (linkTouched && (x[0] === 'autoneg' || x[0] === 'speed' || x[0] === 'duplex')) || x[0] === 'advertise' || x[0] === 'msPref'),
      explain: 'The link on ' + detail.name + ' drops for a moment while the port settles on the new speed.'
    });
    box.appendChild(actions); box.appendChild(msg);
    return box;
  }

  // Per-port Voice VLAN editor (vlanVoicePortTable .4), on its own tab. Secure
  // mode is a REQUIRED choice when enabling a port (the switch needs it set), so
  // it has no silent default - the user picks Off/Secure. QoS mode is a dropdown.
  // Enabling also sets the companion VlanIndex (Unsigned32) to the current Voice
  // VLAN. One Apply diffs all the voice columns, via runButtonAction.
  function buildVoiceVlanEditor(s, detail, st) {
    const box = el('div', 'port-detail-settings');
    const ix = detail.ifIndex;
    const grid = el('div', 'snmp-form-grid');
    const voiceSel = wordsInput([{ label: 'Disabled', value: 2 }, { label: 'Enabled', value: 1 }], (st.voiceEnable === 1 ? 1 : 2));
    const memb = (st.voiceMembership === 1) ? ' (active)' : '';
    grid.appendChild(field('Voice VLAN' + memb, voiceSel));
    // Secure mode is not exposed; a port is always added in standard (off) mode.
    // It is still set (to off) as part of the atomic row write when enabling.
    const voiceQosSel = wordsInput([{ label: 'Telephony source MAC', value: 1 }, { label: 'All', value: 2 }], (st.voiceQos === 2 ? 2 : 1));
    grid.appendChild(field('QoS mode', voiceQosSel));
    box.appendChild(grid);

    const { actions, apply, msg } = applyActions('Apply');
    const voiceVid = () => parseInt((s.health && s.health.scalars && (s.health.scalars.vlanVoiceAdminVid || {}).value), 10);
    apply.addEventListener('click', (ev) => {
      clear(msg);
      const newVoice = parseInt(voiceSel.value, 10);
      const newQos = parseInt(voiceQosSel.value, 10);
      const newSecure = 2;   // always standard (off); secure mode is not exposed
      // Build the ordered diff. When enabling: VlanIndex (Gauge) -> Secure -> QoS
      // -> Enable. Secure/QoS also apply on their own when already enabled.
      const steps = [];
      const curSecure = (st.voiceSecure === 1 ? 1 : (st.voiceSecure === 2 ? 2 : null));
      const curQos = (st.voiceQos === 2 ? 2 : 1);
      const curVoice = (st.voiceEnable === 1 ? 1 : 2);
      const enabling = (newVoice === 1 && curVoice !== 1);
      if (enabling) {
        const vid = voiceVid();
        if (Number.isFinite(vid) && vid >= 1 && vid <= 4094) steps.push(['vlan', IFSET.voiceVlanIdx.oid + '.' + ix, 'Gauge', vid]);
      }
      if (Number.isFinite(newSecure) && (newSecure !== curSecure || enabling)) steps.push(['secure', IFSET.voiceSecure.oid + '.' + ix, 'Integer', newSecure]);
      if (Number.isFinite(newQos) && (newQos !== curQos || enabling)) steps.push(['qos', IFSET.voiceQos.oid + '.' + ix, 'Integer', newQos]);
      if (newVoice !== curVoice) steps.push(['enable', IFSET.voiceEnable.oid + '.' + ix, 'Integer', newVoice]);
      if (!steps.length) { msg.appendChild(el('div', 'card-sub', 'No changes.')); return; }
      runButtonAction(ev.currentTarget, {
        failLabel: 'Apply',
        run: async () => {
          // Send the whole row in ONE PDU. Setting Enable in its own PDU returns
          // WrongValue even when the companion columns already hold a working
          // port's exact values - the firmware validates the row atomically, the
          // way the GUI sets it. One multi-varbind SET matches that.
          const vb = steps.map(([, oid, type, value]) => ({ oid, type, value }));
          try {
            const res = await snmpSetResult(s, vb);
            const err = res && res.body && res.body.error;
            return { ok: res && res.ok && !err, failures: err ? [err] : [] };
          } catch (e) { return { ok: false, failures: [e.message] }; }
        },
        ok: (res) => res && res.ok,
        error: (res) => { const t = 'Some changes were rejected \u2014 ' + ((res && res.failures) || []).join('; '); msg.appendChild(errLine(t)); return t; },
        onApplied: () => markConfigDirty(s),
        settle: () => fetchIfSettings(s, ix, ['voiceEnable', 'voiceSecure', 'voiceQos', 'voiceMembership']).then((fresh) => {
          for (const k of ['voiceEnable', 'voiceSecure', 'voiceQos', 'voiceMembership']) if (fresh[k] !== null && fresh[k] !== undefined) st[k] = fresh[k];
          voiceSel.value = String(st.voiceEnable === 1 ? 1 : 2);
          voiceQosSel.value = String(st.voiceQos === 2 ? 2 : 1);
        }).catch(() => {})
      });
    });
    box.appendChild(actions); box.appendChild(msg);
    return box;
  }

  // The port as it is now, for the undo of a switchport change: its mode and
  // VLANs, and (for a routed port) its IPv4 addresses.
  function switchportBefore(s, detail) {
    const sw = detail.sw;
    const ifx = parseInt(detail.ifIndex, 10);
    return {
      mode: sw.mode,
      access: sw.mode === 'access' ? sw.untagged[0] : undefined,
      native: sw.mode === 'trunk' ? sw.untagged[0] : undefined,
      tagged: sw.mode === 'trunk' ? (sw.tagged || []).slice() : [],
      addrs: sw.l2l3 === 'L3' ? ipv4Addresses(s).filter((a) => a.ifIndex === ifx).map((a) => ({ ip: a.ip, mask: a.mask, owner: a.owner })) : []
    };
  }

  // The switchport mode/VLAN editor inside the port dialog. Shows the current
  // configuration and an inline form: mode (access / trunk / routed), the
  // access VLAN, or the trunk native + tagged VLANs — all chosen from VLANs
  // that already exist on the switch. Writes use the SNMP SET sequence proven
  // against this firmware (VlanIndex objects as Gauge, native folded into the
  // allowed bitmap, mode flipped last).
  //
  // "routed" is the port's L2/L3 category, not a switchport mode: CISCOSB-vlan
  // vlanSwitchPortModeCategory (read-write, 1 = l2 "switchport", 2 = l3 "no
  // switchport"). It is offered only where the switch reports that category
  // for the port. A routed port has no VLANs; its IPv4 address is set in the
  // IPv4 Addressing panel, like every other interface address.
  function buildSwitchportEditor(s, detail) {
    const sw = detail.sw;
    const box = el('div', 'sw-editor');
    const knowsCategory = sw.l2l3 === 'L2' || sw.l2l3 === 'L3';
    const wasRouted = sw.l2l3 === 'L3';

    // Management protection (MODULE-STANDARD B6): a routed port that holds the
    // address this app talks to the switch on cannot go back to a switchport
    // (that removes the address), and a port flagged as the uplink cannot be
    // made routed (that takes it out of the VLAN the app reaches the switch
    // through). Both are locked with the reason, not just cautioned.
    const holdsMgmtIp = wasRouted && isManagementIf(s, detail.ifIndex);
    const lockReason = holdsMgmtIp
      ? 'This routed port holds ' + s.target.host + ', the address this app uses to reach the switch. Turning it back into a switchport would remove that address and cut off access, so it is locked.'
      : (!wasRouted && sw.uplink)
        ? 'Routed is locked: this port is ' + sw.uplink + ', so it likely carries this app’s connection to the switch. Making it routed would take it out of that VLAN.'
        : '';

    const vlans = sw.allVlans.length ? sw.allVlans : [1];
    const grid = el('div', 'snmp-form-grid');

    // Mode selector — shown immediately, no edit button.
    const modeSel = el('select');
    const MODES = [['access', 'access'], ['trunk', 'trunk']].concat(knowsCategory ? [['routed', 'routed (no switchport)']] : []);
    const curMode = wasRouted ? 'routed' : sw.mode;
    for (const [v, label] of MODES) {
      const o = el('option', '', label); o.value = v;
      if (v === curMode) o.selected = true;
      // Lock whichever direction would cut the management path.
      if (lockReason && (holdsMgmtIp ? v !== 'routed' : v === 'routed')) o.disabled = true;
      modeSel.appendChild(o);
    }
    grid.appendChild(field('Mode', modeSel));

    // Access VLAN (single).
    const accSel = el('select');
    for (const v of vlans) { const o = el('option', '', String(v)); o.value = String(v); accSel.appendChild(o); }
    if (sw.mode === 'access' && sw.untagged[0]) accSel.value = String(sw.untagged[0]);
    const accField = field('Access VLAN', accSel);
    grid.appendChild(accField);

    // Trunk native (single).
    const natSel = el('select');
    for (const v of vlans) { const o = el('option', '', String(v)); o.value = String(v); natSel.appendChild(o); }
    if (sw.mode === 'trunk' && sw.untagged[0]) natSel.value = String(sw.untagged[0]);
    const natField = field('Native (untagged)', natSel);
    grid.appendChild(natField);

    // Trunk tagged (multi).
    const tagPick = checkPick(vlans.map((v) => ({ label: vlanLabel(s, v), value: String(v) })),
      sw.mode === 'trunk' ? sw.tagged : [], 'Tagged VLANs');
    const tagField = field('Tagged VLANs', tagPick.node);
    grid.appendChild(tagField);

    box.appendChild(grid);

    // What the chosen mode means, in one line, shown under the fields.
    const modeNote = el('div', 'card-sub');
    box.appendChild(modeNote);

    const syncMode = () => {
      const m = modeSel.value;
      accField.style.display = m === 'access' ? '' : 'none';
      natField.style.display = m === 'trunk' ? '' : 'none';
      tagField.style.display = m === 'trunk' ? '' : 'none';
      modeNote.textContent = m === 'routed'
        ? (wasRouted ? 'Routed port: it has no VLANs. Set its address on IPv4 Interface (Configure, IPv4 Configuration).'
          : 'Applying makes this a routed port (no switchport): it leaves its VLANs, and its address is then set on IPv4 Interface (Configure, IPv4 Configuration).')
        : (wasRouted ? 'Applying makes this a switchport again and removes the port’s IPv4 address.' : '');
      modeNote.style.display = modeNote.textContent ? '' : 'none';
    };
    modeSel.addEventListener('change', syncMode); syncMode();

    if (lockReason) box.appendChild(el('div', 'sw-warn', lockReason));
    // Inline, non-blocking uplink caution (no browser prompt).
    else if (sw.uplink) {
      box.appendChild(el('div', 'sw-warn',
        'Caution: this port is ' + sw.uplink + '. Changing its mode or VLANs may cut your management connection to the switch.'));
    }

    const { actions, apply: save, msg } = applyActions('Apply', { msgClass: 'sw-msg' });
    box.appendChild(actions);
    box.appendChild(msg);

    // A change of category (switchport <-> routed) takes something away, so
    // Apply asks first and names what goes; an ordinary mode/VLAN change
    // applies on the first tap, as before.
    const categoryChanges = () => (modeSel.value === 'routed') !== (sw.l2l3 === 'L3');
    const confirmText = () => {
      return modeSel.value !== 'routed' ? 'Tap again to make it a switchport' : 'Tap again to make it routed';
    };
    const confirmExplain = () => {
      if (modeSel.value !== 'routed') return 'This removes the IPv4 address from ' + detail.name + '.';
      const vl = Array.from(new Set([].concat(sw.untagged || [], sw.tagged || []).map(String))).filter(Boolean);
      return 'This removes ' + detail.name + (vl.length ? ' from VLAN ' + vl.join(', ') : ' from its VLANs') + '.';
    };
    withConfirm(save, (ev) => {
      const cfg = { ifIndex: detail.ifIndex, mode: modeSel.value, wasRouted: sw.l2l3 === 'L3', before: switchportBefore(s, detail) };
      clear(msg);
      if (cfg.mode === 'routed' && cfg.wasRouted) { msg.appendChild(el('div', 'card-sub', 'No changes.')); return; }
      if (cfg.mode === 'trunk') {
        cfg.native = parseInt(natSel.value, 10);
        cfg.tagged = tagPick.values().map((v) => parseInt(v, 10)).filter(Number.isFinite);
      } else if (cfg.mode === 'access') {
        cfg.access = parseInt(accSel.value, 10);
      }
      runButtonAction(ev.currentTarget, {
        failLabel: 'Save switchport', spinLabel: 'Saving…',
        run: () => applySwitchportConfig(s, cfg),
        ok: (res) => res && res.ok,
        error: (res) => {
          const box2 = el('div', 'sw-err');
          box2.appendChild(el('div', '', res && res.restored === true
            ? 'The switch refused the change, so the port was put back as it was:'
            : res && res.restored === false
              ? 'The switch refused the change, and putting the port back failed too. Check this port:'
              : 'Some steps failed:'));
          const pre = el('pre'); pre.className = 'diff'; pre.textContent = (res && res.log ? res.log.join('\n') : 'The switch gave no reason.');
          box2.appendChild(pre); msg.appendChild(box2);
          return 'some steps failed';
        },
        onApplied: () => {
          markConfigDirty(s, [modeSel].concat(cfg.mode === 'access' ? [accSel] : cfg.mode === 'trunk' ? [natSel] : []));
          const nowRouted = cfg.mode === 'routed';
          if (nowRouted !== cfg.wasRouted) {
            sw.l2l3 = nowRouted ? 'L3' : 'L2';
            syncMode();
          }
          if (nowRouted) return;
          sw.mode = cfg.mode;
          if (cfg.mode === 'access') { sw.untagged = [cfg.access]; sw.tagged = []; }
          else {
            sw.untagged = [cfg.native];
            sw.tagged = Array.from(new Set([cfg.native].concat(cfg.tagged))).sort((a, b) => a - b);
          }
          s._vlanFlashSet = new Set();
          if (cfg.mode === 'access') { if (cfg.access) s._vlanFlashSet.add(Number(cfg.access)); }
          else { if (cfg.native) s._vlanFlashSet.add(Number(cfg.native)); for (const t of (cfg.tagged || [])) s._vlanFlashSet.add(Number(t)); }
        },
        settle: () => new Promise((res) => setTimeout(() => refreshTables(s, ['interfaces', 'portModes', 'portL2L3', 'vlansCurrent', 'vlans', 'sviAddrs', 'portAccessVlan', 'portNativeVlan']).then(res, res), 1200))
      });
    }, { when: categoryChanges, confirmText, explain: confirmExplain, danger: true });

    return box;
  }

  // The SET steps that put a port into one switchport state. VlanIndex as
  // Gauge, native always in the allowed bitmap (all four blocks, so the list is
  // exact), mode flipped last so a rejected VLAN write can't leave a port in a
  // new mode with no membership. state: { mode: 'access'|'trunk', access,
  // native, tagged }. Each step is [title, varbinds], with an optional { waitBefore: ms }.
  function switchportSteps(if_, st) {
    const steps = [];
    if (st.mode === 'trunk') {
      steps.push(['native', [{ oid: 'vlanTrunkPortModeNativeVlanId.' + if_, type: 'Gauge', value: st.native }]]);
      const allowed = Array.from(new Set([st.native].concat(st.tagged || []))).filter(Number.isFinite).sort((a, b) => a - b);
      for (const [name, hex] of vlanListBlocks(allowed)) {
        steps.push([name, [{ oid: name + '.' + if_, type: 'OctetString', valueHex: hex }]]);
      }
      steps.push(['mode=trunk', [{ oid: 'vlanPortModeState.' + if_, type: 'Integer', value: 12 }]]);
    } else if (st.mode === 'access') {
      steps.push(['access-vlan', [{ oid: 'vlanAccessPortModeVlanId.' + if_, type: 'Gauge', value: st.access }]]);
      steps.push(['mode=access', [{ oid: 'vlanPortModeState.' + if_, type: 'Integer', value: 11 }]]);
    }
    return steps;
  }

  // The SET steps that give a routed port back the addresses it had: a static
  // row (address, ifIndex, mask, active) or the DHCP client (createAndGo).
  function addressRestoreSteps(if_, addrs) {
    const steps = [];
    for (const a of (addrs || [])) {
      if (a.owner === 2) steps.push(['DHCP client', [{ oid: DHCP_CL.status + '.' + if_, type: 'Integer', value: 4 }]]);
      else if (a.owner === 1 && a.ip && a.mask) {
        steps.push(['address ' + a.ip, ifAddressVarbinds(a.ip, a.mask, if_)]);
      }
    }
    // One DHCP step is enough however many rows the lease shows.
    return steps.filter((st, i) => st[0] !== 'DHCP client' || steps.findIndex((x) => x[0] === 'DHCP client') === i);
  }

  // The whole change as two lists of steps: the change itself, and the undo
  // that puts the port back as it was (cfg.before), run when a step fails.
  //   cfg: { ifIndex, mode: 'access'|'trunk'|'routed', access, native, tagged,
  //          wasRouted, before: { mode, access, native, tagged, addrs } }
  // Category changes go through vlanSwitchPortModeCategory: routed = 2 ("no
  // switchport"); back to a switchport = the port's IPv4 address and DHCP
  // client come off first (teardown, run by the caller), then 1
  // ("switchport"), then the usual access/trunk steps.
  const ROUTED_SETTLE_MS = 2500;
  function planSwitchportChange(cfg) {
    const if_ = cfg.ifIndex;
    const CATEGORY = 'vlanSwitchPortModeCategory.' + if_;
    const before = cfg.before || {};
    const forward = [];
    const undo = [];
    if (cfg.mode === 'routed') {
      forward.push(['no switchport', [{ oid: CATEGORY, type: 'Integer', value: 2 }]]);
      undo.push(['switchport', [{ oid: CATEGORY, type: 'Integer', value: 1 }]]);
      undo.push(...switchportSteps(if_, before));
    } else {
      if (cfg.wasRouted) {
        forward.push(['switchport', [{ oid: CATEGORY, type: 'Integer', value: 1 }]]);
        undo.push(['no switchport', [{ oid: CATEGORY, type: 'Integer', value: 2 }]]);
        // The switch refuses an address for about 2 s after the category
        // changes, so the first address step waits.
        const back = addressRestoreSteps(if_, before.addrs);
        if (back.length) back[0] = [back[0][0], back[0][1], { waitBefore: ROUTED_SETTLE_MS }];
        undo.push(...back);
      } else {
        undo.push(...switchportSteps(if_, before));
      }
      forward.push(...switchportSteps(if_, cfg));
    }
    // The undo can only put back a state it knows: an access port with its
    // VLAN, or a trunk with its native VLAN. Anything else (a mode this
    // editor doesn't offer) is reported as not restorable.
    const knownBefore = cfg.wasRouted ||
      (before.mode === 'access' && Number.isFinite(before.access)) ||
      (before.mode === 'trunk' && Number.isFinite(before.native));
    return { forward, undo, undoComplete: knownBefore, teardownFirst: !!cfg.wasRouted && cfg.mode !== 'routed' };
  }

  // Send steps in order through snmpSetResult. stopOnFail: the first failure
  // ends the run. Returns { ok, sent, log }; `sent` counts the steps that
  // reached the switch and succeeded.
  async function runSetSteps(s, steps, log, prefix, stopOnFail) {
    let ok = true, sent = 0;
    for (const [title, vbs, opt] of steps) {
      if (opt && opt.waitBefore) await new Promise((r) => setTimeout(r, opt.waitBefore));
      let stepOk = true;
      try {
        const { ok: rOk, status, body } = await snmpSetResult(s, vbs);
        if (!rOk || (body && body.error)) { stepOk = false; log.push(prefix + title + ': ERROR ' + ((body && body.error) || ('HTTP ' + status))); }
        else {
          const bad = (body.results || []).find((v) => v.error);
          if (bad) { stepOk = false; log.push(prefix + title + ': ' + bad.oid + ' ' + bad.error); }
          else log.push(prefix + title + ': ok');
        }
      } catch (e) { stepOk = false; log.push(prefix + title + ': ' + e.message); }
      if (stepOk) sent++;
      else { ok = false; if (stopOnFail) break; }
    }
    return { ok, sent };
  }

  // The production write. Returns { ok, restored, log:[] }. It stops at the
  // first rejected step and then puts the port back the way it was (the undo
  // of planSwitchportChange), so a change is either whole or undone, never
  // left half-applied. `restored` is true when the undo went through, false
  // when it failed (the port needs checking), undefined when nothing failed.
  async function applySwitchportConfig(s, cfg) {
    const log = [];
    if (!s.target) return { ok: false, log: ['Not connected.'] };
    // Hold the browser's own refreshes during the write: this firmware has
    // crashed when a full multi-table walk lands on top of a config-touching
    // SNMP write. (The server holds its collection too: write-hold.js.)
    const ownsBusy = !s.writeBusy;
    if (ownsBusy) s.writeBusy = true;
    const plan = planSwitchportChange(cfg);
    let res, restored;
    try {
      if (plan.teardownFirst) {
        // teardownSvi is best-effort per row and never throws; if an address
        // survives it, the category step below is the one that reports it.
        await teardownSvi(s, cfg.ifIndex);
        log.push('remove IPv4 address: sent');
      }
      res = await runSetSteps(s, plan.forward, log, '', true);
      if (!res.ok && (res.sent > 0 || plan.teardownFirst)) {
        log.push('Putting the port back as it was:');
        const back = await runSetSteps(s, plan.undo, log, '  undo ', false);
        restored = back.ok && plan.undoComplete;
        if (!plan.undoComplete) log.push('  The port was in a mode this editor cannot put back.');
        log.push(restored ? 'The port is back as it was.' : 'The undo failed too. Check this port on the switch.');
      } else if (!res.ok) {
        restored = true;   // the first step was refused: nothing changed
      }
    } finally {
      if (ownsBusy) s.writeBusy = false;
    }
    appLog(res && res.ok ? 'info' : 'error', 'Switchport config applied', { host: s.host, ifIndex: cfg.ifIndex, mode: cfg.mode, ok: !!(res && res.ok), restored });
    return { ok: !!(res && res.ok), restored, log };
  }

  // 802.1X per-port editor: shows current port-control, status, and host-mode,
  // and lets a write-capable session change port-control and host-mode. These
  // are SNMP SETs to dot1xAuthAuthControlledPortControl and swIfHostMode.
  const DOT1X_CONTROL_OID = '1.0.8802.1.1.1.1.2.1.1.6';   // dot1xAuthAuthControlledPortControl
  const SWIF_HOSTMODE_OID = '1.3.6.1.4.1.9.6.1.101.43.1.1.30'; // swIfHostMode
  const GUEST_VLAN_PORTS_OID = '1.3.6.1.4.1.9.6.1.101.95.5';   // rldot1xGuestVlanPorts (PortList scalar)
  const PORT_METHOD_OID = '1.3.6.1.4.1.9.6.1.101.95.10.1.1';   // rldot1xAuthenticationPortMethod (per-port)
  // The switch's names for a port's 802.1X control and its host mode.
  const CONTROL_OPTS = [{ label: 'Force Unauthorized', value: 1 }, { label: 'Auto', value: 2 }, { label: 'Force Authorized', value: 3 }];
  const HOSTMODE_OPTS = [{ label: 'Single Host', value: 1 }, { label: 'Multiple Host (802.1X)', value: 2 }, { label: 'Multiple Sessions', value: 3 }];

  function buildDot1xEditor(s, detail, part) {
    // part: 'port' is Port Authentication, 'host' is Host and Session
    // Authentication; without it, both.
    const shows = (k) => !part || part === k;
    const box = el('div', 'port-detail-dot1x');
    const d = detail.dot1x;
    // Current state, always shown.
    const dl = el('dl', 'port-detail-grid');
    const row = (k, v) => { if (v) { dl.appendChild(el('dt', '', k)); dl.appendChild(el('dd', '', enumWord(v))); } };
    // Port control and host mode are the two selects below; only the state is said here.
    row('Current port control', camelWords(enumWord(d.status || 'unknown')));
    box.appendChild(dl);

    // The editor is always shown (like the switchport editor in this same
    // popout); a write without sufficient access fails with a clear error from
    // the switch rather than being hidden. Only shown for ports the switch
    // actually reports 802.1X config for.
    const grid = el('div', 'snmp-form-grid');
    const ctlSel = el('select'); ctlSel._words = true;
    for (const o of CONTROL_OPTS) { const op = el('option', '', o.label); op.value = String(o.value); if (o.value === d.controlCode) op.selected = true; ctlSel.appendChild(op); }
    if (shows('port')) grid.appendChild(field('Administrative port control', ctlSel));
    // The rest of the page's dialog (the portfeatures read), one control a
    // setting: more.<key> says what to send, or undefined when it is unchanged.
    const now = (((s._ports && s._ports.data) || {}).dot1x || []).find((x) => x.ifIndex === Number(detail.ifIndex)) || null;
    const more = {};
    const addOn = (key, label) => {
      const cb = el('input'); cb.type = 'checkbox'; cb.checked = !!now[key];
      more[key] = () => (cb.checked === !!now[key] ? undefined : cb.checked);
      return field(label, enableWrap(cb, label));
    };
    const addWords = (key, label, words) => {
      const pick = wordsInput(Object.keys(words).map((k) => ({ label: words[k], value: k })), now[key]);
      more[key] = () => (pick.value === now[key] ? undefined : pick.value);
      return field(label, pick);
    };
    const addNumber = (f) => {
      const box = textInput(now[f.id] == null ? '' : String(now[f.id])); box.size = 11; box.inputMode = 'numeric'; box.setAttribute('aria-label', f.label);
      more[f.id] = () => {
        const v = box.value.trim(), n = Number(v);
        if (v === '' || n === now[f.id]) return undefined;
        if (!/^\d+$/.test(v) || !((f.zero && n === 0) || (n >= f.min && n <= f.max))) throw new Error(f.label + ' takes ' + (f.zero ? '0, or ' : '') + f.min + ' to ' + f.max + '.');
        return n;
      };
      return field(f.label, numberHint(box, f.hint));
    };
    if (shows('port') && now) grid.appendChild(addWords('direction', 'Control direction', D1X_DIRECTION));
    const hmSel = el('select'); hmSel._words = true;
    for (const o of HOSTMODE_OPTS) { const op = el('option', '', o.label); op.value = String(o.value); if (o.value === d.hostModeCode) op.selected = true; hmSel.appendChild(op); }
    if (shows('host')) grid.appendChild(field('Host authentication', hmSel));

    // Authentication methods on this port (802.1X / MAC / Web). MAC = MAB (MAC
    // Authentication Bypass). The switch stores this as one enum encoding the
    // combination (rldot1xAuthenticationPortMethod), same scheme as the global
    // trap matrix. Decode it into three checkboxes; re-encode on apply.
    const PORT_METHOD_ENUM = { 1: ['eapol'], 2: ['mac', 'eapol'], 3: ['mac'], 4: ['web'], 5: ['web', 'eapol'], 6: ['web', 'mac'], 7: ['web', 'mac', 'eapol'] };
    const methodToEnum = (set) => {
      for (const v of Object.keys(PORT_METHOD_ENUM)) { const ms = PORT_METHOD_ENUM[v]; if (ms.length === set.size && ms.every((m) => set.has(m))) return Number(v); }
      return null;
    };
    const curMethodSet = new Set(PORT_METHOD_ENUM[d.methodCode] || (d.methodCode == null ? ['eapol'] : []));
    const methodCbs = {};
    const guestAt = [];
    for (const [m, label] of [['eapol', '802.1x based authentication'], ['mac', 'MAC based authentication'], ['web', 'Web based authentication']]) {
      const cb = el('input'); cb.type = 'checkbox'; cb.checked = curMethodSet.has(m);
      methodCbs[m] = cb;
      if (shows('port')) guestAt.push([label, cb]);
    }

    // Guest VLAN enable for this port. Driven by the rldot1xGuestVlanPorts
    // PortList bitmap (a scalar): this port's bit set = guest VLAN enabled.
    const gvBitmap = (s.health && s.health.scalars && s.health.scalars.rldot1xGuestVlanPorts) || null;
    const gvHex = gvBitmap ? String(gvBitmap.value !== undefined ? gvBitmap.value : gvBitmap.display || '').replace(/0x|\s|\(hex\)|"/gi, '') : '';
    const portNum = Number(detail.ifIndex);
    const gvWasOn = portBitSet(gvHex, portNum);
    const gvCb = el('input'); gvCb.type = 'checkbox'; gvCb.checked = gvWasOn;
    if (shows('port')) for (const [label, cb] of [['Guest VLAN', gvCb], null].concat(guestAt)
      .map((x) => x || ['', null])) grid.appendChild(cb ? field(label, enableWrap(cb, label)) : (now ? addOn('openAccess', 'Open access') : el('span')));
    if (shows('port') && now) {
      grid.appendChild(addOn('reauth', 'Periodic reauthentication'));
      grid.appendChild(addNumber(D1X_NUMBERS[0]));
      if (part) {
        const again = el('input'); again.type = 'checkbox';
        more.reauthNow = () => (again.checked ? true : undefined);
        grid.appendChild(field('Reauthenticate now', enableWrap(again, 'Reauthenticate now')));
      }
      grid.appendChild(field('Authenticator state', el('span', 'set-value', camelWords(now.state || '') || '\u2014')));
      const tr = timeRangeFields(s, now.timeRange, (l, n) => grid.appendChild(field(l, n)));
      more.timeRange = () => (tr.value() === (now.timeRange || '') ? undefined : tr.value());
      for (const f of D1X_NUMBERS.slice(1)) {
        // The port as a supplicant itself: its credential stands before its held timeout.
        if (f.id === 'heldSec') {
          const sp = supplicantFields(s, now.credential, ctlSel, (l, n) => grid.appendChild(field(l, n)));
          more.credential = () => (sp.value() === (now.credential || '') ? undefined : sp.value());
        }
        grid.appendChild(addNumber(f));
      }
    }
    // Only while Host authentication is Single Host: the switch refuses them otherwise.
    const VIOLATION_KEYS = ['violation', 'violationTrap', 'violationTrapSec'];
    if (shows('host') && now && now.violation != null) {
      const nodes = [subHead('Single Host Violation Settings', '').node, addWords('violation', 'Action on violation', D1X_VIOLATION), addOn('violationTrap', 'Traps'),
        addNumber({ id: 'violationTrapSec', label: 'Trap frequency', min: 1, max: 1000000, hint: 'sec (Range: 1 - 1000000, Default: 10)' })];
      const show = () => { for (const n of nodes) n.hidden = hmSel.value !== '1'; };
      nodes.forEach((n) => grid.appendChild(n));
      hmSel.addEventListener('change', show);
      show();
    }
    box.appendChild(grid);

    const { actions, apply, msg } = applyActions('Apply');
    const ctlOid = DOT1X_CONTROL_OID + '.' + detail.ifIndex;
    const hmOid = SWIF_HOSTMODE_OID + '.' + detail.ifIndex;
    const setOne = (oid, value) => snmpSet(s, { oid, type: 'Integer', value });
    // Re-read the live port-control and host-mode for this port and refresh the
    // popout's display, so it reflects what the switch actually holds now.
    const reread = async () => {
      try {
        const { ok, body } = await apiPost('/api/snmp/get', { target: s.target, oids: [ctlOid, hmOid] });
        if (ok && body && !body.error) {
          const CTL = { 1: 'force-unauth', 2: 'auto', 3: 'force-auth' };
          const HM = { 1: 'single', 2: 'multiple', 3: 'multiple-auth' };
          for (const vb of (body.results || [])) {
            if (vb.error) continue;
            const n = parseInt(vb.value, 10);
            if (!Number.isFinite(n)) continue;
            // Distinguish by the OID: the port-control OID is the IEEE arc
            // (1.0.8802…); host-mode is the Cisco arc. Match on the oid field,
            // which carries the numeric OID (the name field does not).
            const oidStr = String(vb.oid || vb.name || '');
            if (oidStr.indexOf('1.0.8802') >= 0) { d.controlCode = n; d.control = CTL[n] || d.control; }
            else { d.hostModeCode = n; d.hostMode = HM[n] || d.hostMode; }
          }
          // Reflect the re-read values in the dropdowns.
          ctlSel.value = String(d.controlCode); hmSel.value = String(d.hostModeCode);
        }
      } catch (e) { /* non-fatal: the table refresh still runs */ }
    };

    withConfirm(apply, (ev) => {
      clear(msg);
      const newCtl = parseInt(ctlSel.value, 10);
      const newHm = parseInt(hmSel.value, 10);
      const ctlChanged = newCtl !== d.controlCode;
      const hmChanged = newHm !== d.hostModeCode;
      const gvChanged = gvCb.checked !== gvWasOn;
      const newMethodSet = new Set(['eapol', 'mac', 'web'].filter((m) => methodCbs[m].checked));
      const newMethod = methodToEnum(newMethodSet);
      const methodChanged = newMethod != null && newMethod !== d.methodCode;
      const extra = {};
      try { for (const k of Object.keys(more)) { const v = more[k](); if (v !== undefined) extra[k] = v; } } catch (e) { toast(e.message, 'error'); return; }
      if (newHm !== 1) for (const k of VIOLATION_KEYS) delete extra[k];
      const extraChanged = Object.keys(extra).length > 0;
      if (!ctlChanged && !hmChanged && !gvChanged && !methodChanged && !extraChanged) { msg.appendChild(el('div', 'card-sub', 'No changes.')); return; }
      runButtonAction(ev.currentTarget, {
        failLabel: '802.1X change',
        run: async () => {
          s.writeBusy = true;
          try {
            if (hmChanged) {
              if (d.controlCode !== 3) await setOne(ctlOid, 3);
              await setOne(hmOid, newHm);
              if (newCtl !== 3) await setOne(ctlOid, newCtl);
            } else if (ctlChanged) {
              await setOne(ctlOid, newCtl);
            }
            // After the host mode: the switch takes the violation settings only in Single Host.
            if (extraChanged) {
              const r = await sidePost('/api/ports/dot1x', Object.assign({ target: s.target, ifIndex: Number(detail.ifIndex) }, extra));
              if (!r || !r.ok) throw new Error((r && r.error) || 'the switch gave no reason');
            }
            if (methodChanged) await setOne(PORT_METHOD_OID + '.' + detail.ifIndex, newMethod);
            if (gvChanged) {
              const newHex = setPortBit(gvHex, portNum, gvCb.checked);
              try { await snmpSet(s, { oid: GUEST_VLAN_PORTS_OID + '.0', type: 'OctetString', valueHex: newHex }); }
              catch (e) { throw new Error('guest VLAN: ' + e.message); }
            }
            s.writeBusy = false;
            const changedControls = [];
            if (ctlChanged) changedControls.push(ctlSel);
            if (hmChanged) changedControls.push(hmSel);
            if (methodChanged) for (const m of ['eapol', 'mac', 'web']) changedControls.push(methodCbs[m]);
            if (gvChanged) changedControls.push(gvCb);
            return { ok: true, changedControls: changedControls, gvChanged: gvChanged };
          } catch (e) { s.writeBusy = false; return { ok: false, error: e.message }; }
        },
        ok: (r) => r && r.ok,
        error: (r) => { msg.appendChild(errLine('802.1X change failed: ' + ((r && r.error) || 'the switch gave no reason'))); reread(); return (r && r.error) || 'the switch gave no reason'; },
        onApplied: (r) => markConfigDirty(s, r.changedControls),
        settle: async (r) => {
          await reread();
          if (r.gvChanged) { await refreshScalars(s, { rldot1xGuestVlanPorts: GUEST_VLAN_PORTS_OID }); }
          return Promise.all([refreshTables(s, ['dot1xPortCfg', 'dot1xHostMode', 'dot1xPortMethod']), extraChanged ? panelLoad(s, 'portfeatures') : null]);
        }
      });
    });

    box.appendChild(actions); box.appendChild(msg);
    return box;
  }

  // Build a minimal q-bridge PortList octet string with a single port's bit
  // set. Encoding (same MSB-first scheme as the VLAN-list bitmaps): octet 0
  // covers ports 1-8, MSB = lowest port. Only as many octets as needed to reach
  // the port are emitted; the agent treats missing trailing octets as zero.
  function buildPortListBit(portNum) {
    const byteCount = Math.floor((portNum - 1) / 8) + 1;
    const buf = new Uint8Array(byteCount);
    const bit = portNum - 1;
    buf[Math.floor(bit / 8)] |= (0x80 >> (bit % 8));
    let hex = '';
    for (const b of buf) hex += b.toString(16).padStart(2, '0');
    return hex;
  }

  // Reset one port's MIB counters via rlIfClearPortMibCounters (a read-write
  // PortList scalar: each set bit = a port whose counters are cleared). A
  // PortList bit is a bridge port number. On the C1200/C1300 a physical port's
  // bridge port equals its ifIndex (the recorded C1300-24MGP-4X: gi1/0/1-24 =
  // 1-24, te1/0/1-4 = 49-52 in both dot1dBasePortTable and rlifPresentTable),
  // so the ifIndex is the bit position, as in the port-channel member lists.
  async function clearPortCounters(s, ifIndex) {
    if (!s.target) return { ok: false, error: 'Not connected.' };
    const ownsBusy = !s.writeBusy;
    if (ownsBusy) s.writeBusy = true;
    let out;
    try {
      const { ok, status, body } = await snmpSetResult(s, { oid: 'rlIfClearPortMibCounters.0', type: 'OctetString', valueHex: buildPortListBit(ifIndex) });
      if (!ok || (body && body.error)) out = { ok: false, error: (body && body.error) || ('HTTP ' + status) };
      else {
        const bad = (body.results || []).find((v) => v.error);
        out = bad ? { ok: false, error: bad.error } : { ok: true };
      }
    } catch (e) { out = { ok: false, error: e.message }; }
    if (ownsBusy) s.writeBusy = false;
    appLog(out.ok ? 'info' : 'error', 'Clear port counters', { host: s.host, ifIndex, ok: out.ok });
    return out;
  }

  async function fetchPortCounters(s, ifIndex, wrap) {
    if (!s.target) { clear(wrap); wrap.appendChild(el('div', 'card-sub', 'Not connected.')); return; }
    // Build the full OID list (preferred 64-bit plus 32-bit fallback), then
    // fetch in small batches. A single 22-OID GET can produce a reply the SNMP
    // library fails to parse, which never resolves — small PDUs avoid that and
    // also let partial data show if one batch fails.
    const oids = [];
    for (const row of PORT_COUNTERS) for (let i = 1; i < row.length; i++) oids.push(row[i] + '.' + ifIndex);
    const BATCH = 6;
    const byName = new Map();
    let anyError = null;
    for (let i = 0; i < oids.length; i += BATCH) {
      const slice = oids.slice(i, i + BATCH);
      try {
        const { ok, status, body } = await apiPost('/api/snmp/get', { target: s.target, oids: slice });
        if (!ok || (body && body.error)) { anyError = (body && body.error) || ('HTTP ' + status); continue; }
        for (const vb of ((body && body.results) || [])) {
          if (vb.error) continue;
          const col = vb.column || (vb.name ? String(vb.name).split('.')[0] : '');
          if (col && !byName.has(col)) byName.set(col, vb);
        }
      } catch (e) { anyError = e.message; }
    }
    clear(wrap);
    const dlg = el('dl', 'port-detail-grid');
    for (const row of PORT_COUNTERS) {
      let vb = null;
      for (let i = 1; i < row.length; i++) { vb = byName.get(row[i]); if (vb) break; }
      if (!vb) continue;
      const val = vb.display !== undefined && vb.display !== null && vb.display !== String(vb.value)
        ? vb.display : vb.value;
      dlg.appendChild(el('dt', '', row[0]));
      dlg.appendChild(el('dd', '', enumWord(String(val === undefined || val === null ? '' : val))));
    }
    if (dlg.children.length) {
      wrap.appendChild(dlg);
      wrap.appendChild(el('div', 'card-sub', 'Read live at ' + timeOf(Date.now(), true) + '.'));
    } else {
      wrap.appendChild(el('div', 'card-sub',
        anyError ? ('Could not read counters: ' + anyError) : 'No counter values returned.'));
    }
  }

  // One port's error detail (EtherLike-MIB) and its egress queues, read live
  // by the server (/api/ports/errors, switch-ports.js readPortErrors), for
  // the Counters tab under the interface counters.
  const PORT_ERROR_ROWS = [
    ['fcs', 'CRC (FCS) errors'], ['alignment', 'Alignment errors'], ['symbol', 'Symbol errors'],
    ['tooLong', 'Frames too long'], ['lateCollision', 'Late collisions'], ['excessiveCollision', 'Excessive collisions'],
    ['singleCollision', 'Single collisions'], ['multipleCollision', 'Multiple collisions'], ['deferred', 'Deferred sends'],
    ['carrierSense', 'Carrier sense errors'], ['macReceive', 'Internal receive errors'], ['macTransmit', 'Internal send errors']
  ];
  async function fetchPortErrors(s, ifIndex, wrap) {
    if (!s.target) return;
    let r;
    try { r = await apiPost('/api/ports/errors', { target: s.target, ifIndex: Number(ifIndex) }); } catch (e) { r = { ok: false, body: { error: e.message } }; }
    clear(wrap);
    const b = r && r.body;
    if (!r || !r.ok || !b || b.error) { wrap.appendChild(el('div', 'card-sub', 'Could not read the error detail: ' + ((b && b.error) || 'no answer'))); return; }
    const errs = b.errors || {};
    const got = PORT_ERROR_ROWS.filter(([k]) => errs[k] != null);
    if (got.length) {
      wrap.appendChild(el('div', 'port-detail-sub', 'Errors in detail'));
      const dl = el('dl', 'port-detail-grid');
      for (const [k, label] of got) { dl.appendChild(el('dt', '', label)); dl.appendChild(el('dd', '', Number(errs[k]).toLocaleString('en-US'))); }
      wrap.appendChild(dl);
    }
    const qs = b.queues || [];
    if (qs.length) {
      const drops = qs.reduce((n, q) => n + (q.droppedPackets || 0), 0);
      wrap.appendChild(el('div', 'port-detail-sub', 'Queues'));
      wrap.appendChild(el('div', 'card-sub', drops ? Number(drops).toLocaleString('en-US') + ' packets dropped because a queue was full.' : 'No packets dropped for a full queue.'));
      wrap.appendChild(plainTable(s, ['Queue', 'Packets sent', 'Bytes sent', 'Packets dropped'], qs.map((q) => [
        { v: String(q.queue) }, { v: Number(q.txPackets || 0).toLocaleString('en-US'), mono: true },
        { v: Number(q.txBytes || 0).toLocaleString('en-US'), mono: true },
        q.droppedPackets ? { pill: 'warn', v: Number(q.droppedPackets).toLocaleString('en-US') } : { v: '0', mono: true }])));
    }
  }

  function portActionsCell(s, info) {
    const td = document.createElement('td');
    td.className = 'tbl-act';

    const done = (message) => {
      clear(td);
      td.appendChild(el('span', 'card-sub', message));
      setTimeout(paint, 4000);
    };

    const post = (url, body, describe, btn) => {
      // Port actions (PoE bounce, admin up/down) bounce the port; suppress the
      // reactive link-trap refresh while we do our own targeted update.
      s._ifWriteUntil = Date.now() + 12000;
      const hasIf = info.ifIndex !== null && info.ifIndex !== undefined;
      runButtonAction(btn, {
        failLabel: info.name,
        run: () => apiPost(url, Object.assign({ target: s.target }, body)),
        ok: (res) => res && res.ok && !(res.body && res.body.error),
        error: (res) => (res && res.body && res.body.error) || 'unknown',
        onApplied: (res) => {
          appLog('info', 'Port action complete', Object.assign({ host: s.host, port: info.name }, res.body || {})); markConfigDirty(s);
          if (hasIf && url === '/api/port/admin') adoptPortAdmin(s, info.ifIndex, res.body);
        },
        settle: () => hasIf ? refreshOnePort(s, info.ifIndex).then(() => { setTimeout(() => refreshOnePort(s, info.ifIndex), 3000); }) : Promise.resolve(),
        // When there is no button to flash (shouldn't happen here) or the action
        // wasn't on the keyed table, fall back to the inline text summary.
        onDone: (res) => { if (!btn) done(describe(res.body || {})); if (info.onDone) info.onDone(); }
      }).catch(() => { /* toast already shown by the helper */ });
    };

    function paint() {
      clear(td);
      const group = [];
      // Bounce PoE and shut/no-shut only make sense for a port that has an L2 or
      // L3 mode defined. A port whose L2/L3 mode is blank (unconfigured /
      // non-switching) does not get these controls. If the switch reports no
      // L2/L3 data at all (hasL2L3Data false), the controls are allowed since we
      // cannot tell - we only withhold them when we positively know the mode is
      // absent for that port.
      const showControls = (info.l2l3 === 'L2' || info.l2l3 === 'L3') ||
        (info.hasL2L3Data === false);
      // A port with a fault leads with Open port: its settings say why.
      if (info.fault && info.detail) group.push(actBtn('Open port', () => openPortDetail(s, info.detail), '', 'Open ' + info.name + '\u2019s settings'));
      if (info.poePort && showControls) {
        // Two-tap confirm (like every other action); the uplink warning, when
        // relevant, rides in the button title.
        const b = actBtnConfirm('Restart power',
          (e) => post('/api/port/poe', { port: info.poePort, action: 'bounce' },
            (out) => (out.enabled ? 'power restored' : 'still off') +
              (out.configRestored === false ? ' \u00b7 config left unsaved' : ''), e.currentTarget),
          'danger',
          'Turn the power on ' + info.name + ' off and on, to restart whatever it powers' + (info.uplink ? ' (it faces ' + info.uplink + ')' : ''));
        group.push(b);
      }
      // In a table a port with a fault offers its settings and a power
      // restart; inside its own popup (no detail) it offers Shut down too.
      if (info.ifIndex && showControls && !(info.fault && info.detail)) {
        const down = info.adminUp;
        const risky = down && info.uplink;
        const b = actBtnConfirm(down ? 'Shut down' : 'Turn on',
          (e) => post('/api/port/admin', { ifIndex: info.ifIndex, action: down ? 'down' : 'up' },
            (out) => 'admin ' + (out.admin === 1 ? 'up' : 'down'), e.currentTarget),
          down ? 'danger' : '',
          (down ? 'Shut down ' : 'Turn on ') + info.name,
          risky ? {
            confirmText: 'Tap again to shut down the uplink',
            explain: info.name + ' faces ' + info.uplink + '. If this PC reaches the switch through it, the app loses the switch, and only the console or someone at the switch can turn the port back on.'
          } : null);
        group.push(b);
        // Forget the addresses this port learned (rlIfClearPortMacAddresses),
        // after moving a device. No setting changes, so nothing is unsaved.
        if (info.inPopup && info.l2l3 !== 'L3') {
          group.push(actBtnConfirm('Forget MACs', (e) => runButtonAction(e.currentTarget, {
            failLabel: info.name, spinLabel: 'Clearing\u2026',
            run: () => apiPost('/api/clear/macs', { target: s.target, ifIndex: info.ifIndex }),
            ok: (res) => res && res.ok && !(res.body && res.body.error),
            error: (res) => (res && res.body && res.body.error) || 'unknown',
            onApplied: () => appLog('info', 'MAC addresses cleared', { host: s.host, port: info.name })
          }).catch(() => {}), '', 'Forget the MAC addresses ' + info.name + ' learned, so the switch learns them again',
          { explain: 'Traffic to those devices floods every port in their VLAN until the switch hears from them again, usually within a second.' }));
        }
      }
      if (group.length) td.appendChild(actGroup(group));
      else td.appendChild(el('span', 'card-sub', '\u2014'));
    }

    paint();
    return td;
  }

  /** Collapse a list of numbers into ranges: 1,2,3,7 -> "1-3, 7". */
  function rangeOf(list) {
    const nums = list.map(Number).filter((n) => Number.isFinite(n)).sort((a, b) => a - b);
    if (!nums.length) return '';
    const out = [];
    let start = nums[0], prev = nums[0];
    for (let i = 1; i <= nums.length; i++) {
      const n = nums[i];
      if (n === prev + 1) { prev = n; continue; }
      out.push(start === prev ? String(start) : start + '-' + prev);
      start = prev = n;
    }
    return out.join(', ');
  }
