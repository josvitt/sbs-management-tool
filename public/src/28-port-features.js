  // =================================================================
  // 28-port-features.js: The Port features panel and the port popout's
  // PoE tab and its per-port settings in parts (port security, storm
  // control, LLDP/CDP, EEE, protected port, UDLD, Green Ethernet, cable
  // test), each shown where the switch's page for it is, plus port mirroring
  // and errdisable recovery.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2), like
  // System. The data rides the server collection as `ports`
  // (module-collection.js, switch-ports.js).
  //
  // s._ports = { data, fetchedAt, loading, liveAt, collected }
  // data is /api/ports/status's reply; data.error is set when it failed.

  function portNameOf(s, ifx) {
    const r = ((s.health && s.health.interfaces) || []).find((x) => String(x.index) === String(ifx));
    const c = r && r.rlifPresentName;
    const nm = c == null ? '' : String(c.display != null ? c.display : (c.value != null ? c.value : c)).trim();
    if (nm) return nm;
    // A port channel the switch doesn't list (no members yet): Po1 is 1000.
    if (isLagIfx(ifx)) return 'Po' + (Number(ifx) - 999);
    return 'ifIndex ' + ifx;
  }

  const POE_WORDS = { deliveringPower: 'delivering power', searching: 'searching', disabled: 'off', fault: 'fault', otherFault: 'fault', test: 'testing' };
  const LOCK_WORDS = { disabled: 'classic lock (no new addresses)', dynamic: 'learn up to the limit',
    'secure-permanent': 'learn up to the limit, keep them', 'secure-delete-on-reset': 'learn up to the limit, forget on reboot' };
  // Port Security's Action on Violation (swIfAdminLockAction) and storm
  // control's action on a storm (rlStormCtrlRateLimCfgAction).
  const LOCK_ACTION_WORDS = { discard: 'Discard', forward: 'Forward', shutdown: 'Shutdown' };
  const STORM_ACTION_WORDS = { trap: 'trap', shutdown: 'shut down', trapAndShutdown: 'trap and shut down' };
  const STORM_MCAST_WORDS = { multicastAll: 'all', multicastRegistered: 'registered', multicastUnregistered: 'unregistered' };
  // The items of each LLDP set, as switch-ports.js LLDP_TLVS names them.
  const LLDP_ITEMS = {
    basic: [['portDesc', 'Port description'], ['sysName', 'System name'], ['sysDesc', 'System description'], ['sysCap', 'Capabilities']],
    dot3: [['macPhy', 'Speed and duplex'], ['power', 'Power (PoE)'], ['linkAggregation', 'Port channel'], ['maxFrameSize', 'Largest frame']],
    med: [['capabilities', 'Capabilities'], ['networkPolicy', 'Network policy (voice VLAN)'], ['location', 'Location'], ['extendedPSE', 'PoE detail'], ['extendedPD', 'Device power'], ['inventory', 'Inventory']]
  };
  // The parts of a civic address the Phone location section shows, as
  // switch-ports.js CIVIC_TYPES names them.
  const CIVIC_FIELDS = [['country', 'Country code', 'US'], ['state', 'State or region', ''], ['city', 'City', ''],
    ['postcode', 'Postcode', ''], ['street', 'Street', ''], ['number', 'House number', ''], ['building', 'Building', ''],
    ['floor', 'Floor', ''], ['room', 'Room', ''], ['extra', 'More detail', 'such as a desk or wing']];
  const LLDP_WORDS = { txAndRx: 'send and receive', txOnly: 'send only', rxOnly: 'receive only', disabled: 'off' };
  // The switch's names for why it shut a port down, in its order (Error
  // Recovery Settings); CAUSE_ORDER sorts the recovery rows the same way.
  const CAUSE_WORDS = {
    'port-security': 'Port security', 'dot1x-src-address': '802.1x single host violation', 'acl-deny': 'ACL deny',
    'stp-bpdu-guard': 'STP BPDU guard', 'stp-loopback-guard': 'STP loopback guard', udld: 'UDLD', 'loopback-detection': 'Loopback detection',
    'storm-control': 'Storm control', 'link-flapping': 'Link flap prevention', 'pcb-overheat': 'PCB overheat', 'link-state-group': 'Link state group'
  };
  const CAUSE_ORDER = Object.keys(CAUSE_WORDS);
  // UDLD: a port's mode ('default' follows the switch-wide one) and what it found.
  const UDLD_WORDS = { normal: 'Normal', aggressive: 'Aggressive', disabled: 'Disabled', default: 'As the switch' };
  const UDLD_STATE_WORDS = { shutdown: 'shut down: the link was found to work one way only', idle: 'idle', detection: 'checking the link',
    undetermined: 'could not tell whether the link works both ways', bidirectional: 'the link works both ways' };
  // Why a kind of Green Ethernet saving is not running on a port (the
  // switch's own legend; 'unknown' says nothing, so it is not shown).
  const GREEN_REASON_WORDS = { np: 'the port is not present', lt: 'not a copper port', lu: 'the link is up, and energy detect only works on a port with nothing plugged in',
    ld: 'the link is down, and short reach only works on a link that is up', ll: 'the cable is too long', ls: 'the link speed does not allow it', er: 'the switch reports an error' };
  const CABLE_WORDS = { under50m: 'under 50 m', '50to80m': '50 to 80 m', '80to110m': '80 to 110 m', '110to140m': '110 to 140 m', over140m: 'over 140 m' };
  const watts = (mw) => (mw == null ? '' : (Math.round(mw / 100) / 10) + ' W');
  const rowFor = (list, key, v) => (list || []).find((x) => x[key] === v);

  // VCT cable length buckets (rlPhyTestGetUnits alaskaPhyLength).
  const LENGTH_WORDS = { 0: 'under 50 m', 1: '50 to 80 m', 2: '80 to 110 m', 3: '110 to 140 m', 4: 'over 140 m' };
  function cableWords(r) {
    if (r.status !== 'success') return r.status === 'failed' ? 'could not measure' : (r.status || '');
    if (r.test === 'cableLength' && r.units === 13) return LENGTH_WORDS[r.result] || String(r.result);
    if (r.units === 6) return r.result + ' m';
    if (r.units === 14) return ({ 0: 'OK', 1: 'open', 2: 'short', 3: 'impedance mismatch' })[r.result] || String(r.result);
    return String(r.result);
  }

  const LBD_WORDS = { inactive: 'not checking', active: 'checking, no loop', loopDetected: 'loop found' };

  // ---- the port popout's PoE tab ----

  // The 802.3bt detail (switch-ports.js readPoeBt): each pair set in use,
  // its class and the power the switch set aside, and any faults counted.
  // Pair set B shows only when it carries power: a one-signature device
  // draws on A, and B then reads as a fault with no meaning. The port
  // popout's PoE tab and the PoE card on Drops and hardware both use these.
  const poeBtInUse = (x) => !!x && (x.detection === 'deliveringPower' || x.allocMw > 0);
  /** One pair set in words: "Delivering power, class 4, 25.5 W set aside". */
  function poeBtPairWords(x) {
    const cls = x.assignedClass && x.assignedClass !== 'none' ? 'class ' + x.assignedClass +
      (x.measuredClass && x.measuredClass !== x.assignedClass && x.measuredClass !== 'none' ? ' (measured ' + x.measuredClass + ')' : '') : '';
    return [POE_WORDS[x.detection] || x.detection, cls, x.allocMw ? watts(x.allocMw) + ' set aside' : ''].filter(Boolean).join(', ');
  }
  /** The faults counted on the pair sets in use: ["2 overload", ...], empty when none. */
  function poeBtFaults(bt) {
    const faults = [];
    for (const x of [bt.a, poeBtInUse(bt.b) ? bt.b : null]) {
      if (!x) continue;
      if (x.overload) faults.push(x.overload + ' overload');
      if (x.denied) faults.push(x.denied + ' power denied');
      if (x.invalidSignature) faults.push(x.invalidSignature + ' invalid signature');
      if (x.mpsAbsent) faults.push(x.mpsAbsent + ' device gone');
    }
    return faults;
  }
  function poeBtFacts(bt) {
    const dl = el('dl', 'port-detail-grid');
    const add = (k, v) => { if (!v) return; dl.appendChild(el('dt', '', k)); dl.appendChild(el('dd', '', v)); };
    add('Pair set A', bt.a ? poeBtPairWords(bt.a) : '');
    if (poeBtInUse(bt.b)) add('Pair set B', poeBtPairWords(bt.b));
    if (bt.method === 'autoclass') add('Class found by', 'Autoclass');
    const faults = poeBtFaults(bt);
    add('Faults since start', faults.length ? faults.join(', ') : 'None');
    return dl;
  }

  function buildPortPoe(s, ifx, pane) {
    const d = (s._ports && s._ports.data) || {};
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    // PoE (pethPsePortTable is indexed group.port, where port is the ifIndex).
    const poe = rowFor(d.poe, 'port', ifx);
    if (poe) {
      const sec = formSection('Power over Ethernet');
      sec.body.appendChild(el('div', 'card-sub', sentenceCase(poeStatusWords(poe.detection, portLinkUp(s, ifx))) +
        (poe.powerMw ? ', drawing ' + watts(poe.powerMw) : '') + (poe.powerClass != null ? ', class ' + poe.powerClass : '') +
        (poe.operLimitMw ? ', allowed ' + watts(poe.operLimitMw) : '')));
      if (poe.bt) sec.body.appendChild(poeBtFacts(poe.bt));
      const adm = onOffSelect(poe.admin, 'on', 'off');
      const pri = selectInput([{ label: 'critical', value: 'critical' }, { label: 'high', value: 'high' }, { label: 'low', value: 'low' }], poe.priority || 'low');
      const lim = textInput(poe.limitMw == null ? '' : String(poe.limitMw / 1000), '30'); lim.size = 6;
      sec.body.appendChild(field('Power', adm));
      sec.body.appendChild(field('Priority', pri));
      sec.body.appendChild(field('Power limit (W)', lim));
      const force = poe.forceOn == null ? null : onOffSelect(poe.forceOn, 'on', 'off');
      if (force) {
        sec.body.appendChild(field('Force power', force));
        sec.body.appendChild(el('div', 'card-sub', 'Force power sends power even when the switch does not detect a PoE device. Use it only for a device that needs it.'));
      }
      // PoE Settings' Time Range: the port gives power only inside it.
      const tr = poe.timeRange === undefined ? null : textInput(poe.timeRange || '', 'Always');
      if (tr) {
        tr.maxLength = 32;
        sec.body.appendChild(field('Time range', tr));
        sec.body.appendChild(el('div', 'card-sub', 'The name of a time range (Administration > Time Settings > Time Range). The port gives power only inside it; empty for always.'));
      }
      const { actions, apply } = applyActions('Apply PoE');
      apply.addEventListener('click', (e) => {
        const w = Number(lim.value);
        if (!Number.isFinite(w) || w < 0) { toast('The power limit is a number of watts.', 'error'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/poe', { group: poe.group, port: poe.port, admin: adm.value === '1',
          priority: pri.value, limitMw: Math.round(w * 1000), ...(force && (force.value === '1') !== !!poe.forceOn ? { forceOn: force.value === '1' } : {}),
            ...(tr && tr.value.trim() !== (poe.timeRange || '') ? { timeRange: tr.value.trim() } : {}) }, 'Apply PoE', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    } else pane.appendChild(el('div', 'card-sub', 'This port gives no power.'));
  }

  // ---- the port popout's per-port settings, one part at a time ----

  // The parts, each a section the switch's own web page has on one page:
  // portsec (Security > Port Security), storm (Storm Control), discovery
  // (LLDP and CDP on the port), lldpsends (what LLDP sends), location (the
  // LLDP-MED location), loopback, protected (Port Settings), udld, green
  // (Green Ethernet), eee (energy saving) and cable (the cable test). A
  // popout tab or a Configure page names the parts it shows.
  function buildPortFeatures(s, ifx, pane, parts, quiet) {
    const d = (s._ports && s._ports.data) || {};
    const want = (k) => !parts || parts.includes(k);
    const msg = el('div', 'port-detail-msg');
    const done = () => { const pop = pane.closest && pane.closest('.port-detail-back'); if (pop) pop.remove(); };

    // Port security (swIfLock).
    const sec0 = rowFor(d.security, 'ifIndex', ifx);
    if (want('portsec') && sec0) {
      const sec = formSection('Port security');
      sec.body.appendChild(el('div', 'card-sub', (sec0.operLocked ? 'Locked' : 'Not locked') +
        (sec0.macCount != null ? ', ' + sec0.macCount + ' address' + (sec0.macCount === 1 ? '' : 'es') + ' learned' : '')));
      const lock = onOffSelect(sec0.locked, 'locked', 'not locked');
      const mode = selectInput(Object.keys(LOCK_WORDS).map((k) => ({ label: LOCK_WORDS[k], value: k })), sec0.mode || 'disabled');
      const max = textInput(sec0.maxMacs == null ? '' : String(sec0.maxMacs), '1'); max.size = 4;
      // The GUI's Action on Violation, Trap and Trap Frequency.
      const act = selectInput(Object.keys(LOCK_ACTION_WORDS).map((k) => ({ label: LOCK_ACTION_WORDS[k], value: k })), sec0.action || 'discard');
      const trap = onOffSelect(!!sec0.trap, 'on', 'off');
      const freq = textInput(sec0.trapFreqSec == null ? '' : String(sec0.trapFreqSec), '10'); freq.size = 7;
      sec.body.appendChild(field('Lock', lock));
      sec.body.appendChild(field('Learning', mode));
      sec.body.appendChild(field('Address limit', max));
      sec.body.appendChild(field('Action on violation', act));
      sec.body.appendChild(field('Trap', trap));
      sec.body.appendChild(field('Trap frequency (s)', freq));
      sec.body.appendChild(el('div', 'card-sub', 'What a locked port does with a frame from a device it has not learned: drop it, pass it on, or shut the port down. ' +
        'With the trap on, the switch sends an SNMP notice at most once per trap frequency.'));
      // Locking an uplink would drop traffic from every device beyond it the
      // port has not learned, this app's own connection among them (§B6).
      const uplink = uplinkOf(s, ifx);
      if (uplink && !sec0.locked) lock.disabled = true;
      sec.body.appendChild(el('div', 'card-sub', 'A locked port drops traffic from any device it has not learned. ' +
        'Do not lock the port this computer reaches the switch through.'));
      if (uplink && !sec0.locked) sec.body.appendChild(el('div', 'sw-warn', 'Locking is not offered here: this port faces ' + uplink + ', so it likely carries this app’s connection to the switch.'));
      const { actions, apply } = applyActions('Apply port security');
      apply.addEventListener('click', (e) => {
        const body2 = { ifIndex: ifx, locked: lock.value === '1', mode: mode.value, maxMacs: Number(max.value), action: act.value, trap: trap.value === '1' };
        if (freq.value.trim() !== '') body2.trapFreqSec = Number(freq.value);
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/security', body2, 'Apply port security', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Storm control (rlStormCtrlRateLimCfgTable): the rate, its unit (kbit/s
    // or percent) and the action on a storm, for each kind of traffic, in the
    // order of the switch's Storm Control Settings dialog. Multicast is one
    // of all, registered or unregistered multicast (the GUI's Multicast Type).
    const storm = rowFor(d.storm, 'ifIndex', ifx);
    if (want('storm') && storm) {
      const sec = formSection('Storm control');
      const tr = storm.traffic || {};
      const mcKinds = ['multicastAll', 'multicastRegistered', 'multicastUnregistered'];
      const mcNow = mcKinds.find((k) => (tr[k] || {}).rate > 0) || 'multicastAll';
      const kinds = [['unknownUnicast', 'Unknown unicast'], ['multicast', 'Multicast'], ['broadcast', 'Broadcast']];
      const actWords = { none: 'None', trap: 'Trap', shutdown: 'Shutdown', trapAndShutdown: 'Trap and shutdown' };
      const inputs = {};
      const mcType = selectInput(mcKinds.map((k) => ({ label: sentenceCase(STORM_MCAST_WORDS[k]) + (k === 'multicastAll' ? '' : ' multicast'), value: k })), mcNow);
      for (const [k, label] of kinds) {
        const key = k === 'multicast' ? mcNow : k;
        const t = tr[key] || {};
        const rate = textInput(t.rate == null ? '' : String(t.rate), '0'); rate.size = 8;
        const unit = selectInput([{ label: 'kb/s', value: 'kbps' }, { label: '%', value: 'percent' }], t.unit || 'kbps');
        const act = selectInput(Object.keys(actWords).map((v) => ({ label: actWords[v], value: v })), t.action || 'none');
        inputs[k] = { key, t, rate, unit, act };
        sec.body.appendChild(subHead(label + ' Storm Control', '').node);
        if (k === 'multicast') sec.body.appendChild(field('Multicast type', mcType));
        sec.body.appendChild(field('Rate threshold (0 = off)', rate));
        sec.body.appendChild(field('Rate unit', unit));
        sec.body.appendChild(field('On a storm', act));
      }
      const { actions, apply } = applyActions('Apply storm control');
      apply.addEventListener('click', (e) => {
        const steps = [];
        for (const [k] of kinds) {
          const x = inputs[k];
          const key = k === 'multicast' ? mcType.value : x.key;
          const moved = key !== x.key;
          const now = moved ? (tr[key] || {}) : x.t;
          const body2 = {};
          if (moved || String(now.rate) !== x.rate.value.trim()) body2.rate = Number(x.rate.value);
          if (moved || (now.unit || 'kbps') !== x.unit.value) body2.unit = x.unit.value;
          if (moved || (now.action || 'none') !== x.act.value) body2.action = x.act.value;
          // A new multicast type takes over from the old one, which is turned off.
          if (moved && x.t.rate > 0) steps.push({ traffic: x.key, rate: 0 });
          if (Object.keys(body2).length) steps.push(Object.assign({ traffic: key }, body2));
        }
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        runButtonAction(e.currentTarget, {
          failLabel: 'Apply storm control',
          run: async () => {
            for (const st of steps) {
              const r = await sidePost('/api/ports/storm', Object.assign({ target: s.target, ifIndex: ifx }, st));
              if (!r || !r.ok) return r;
            }
            return { ok: true };
          },
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => { markConfigDirty(s); done(); }, settle: () => panelLoad(s, 'portfeatures')
        });
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // LLDP and CDP on this port.
    const lldp = rowFor(d.lldp && d.lldp.ports, 'port', ifx);
    const cdp = rowFor(d.cdp && d.cdp.ports, 'ifIndex', ifx);
    const eee = rowFor(d.eee && d.eee.ports, 'ifIndex', ifx);
    if (want('discovery') && (lldp || cdp)) {
      const sec = formSection('LLDP and CDP');
      const lldpSel = lldp ? selectInput(Object.keys(LLDP_WORDS).map((k) => ({ label: LLDP_WORDS[k], value: k })), lldp.admin || 'txAndRx') : null;
      const cdpSel = cdp ? onOffSelect(cdp.on) : null;
      if (lldpSel) sec.body.appendChild(field('LLDP', lldpSel));
      if (cdpSel) sec.body.appendChild(field('CDP', cdpSel));
      const { actions, apply } = applyActions('Apply LLDP and CDP');
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: ifx };
        if (lldpSel && lldpSel.value !== lldp.admin) body.lldp = lldpSel.value;
        if (cdpSel && (cdpSel.value === '1') !== !!cdp.on) body.cdp = cdpSel.value === '1';
        if (Object.keys(body).length === 1) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/discovery', body, 'Apply LLDP and CDP', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // What LLDP sends on this port (v2.25): the basic items, the 802.3
    // items and the LLDP-MED items, each a box; a set the switch did not
    // report is left out.
    const sends = lldp && lldp.sends;
    if (want('lldpsends') && sends && (sends.basic || sends.dot3 || sends.med)) {
      const sec = formSection('What LLDP sends');
      const boxes = {};
      for (const [set, title] of [['basic', 'About the switch'], ['dot3', 'Ethernet'], ['med', 'LLDP-MED, for phones']]) {
        if (!sends[set]) continue;
        const row = el('div', 'dot1x-method-row');
        boxes[set] = {};
        for (const [item, label] of LLDP_ITEMS[set]) {
          if (set === 'med' && sends.medSupported && !sends.medSupported.includes(item)) continue;
          const lab = el('label', 'check-label');
          const cb = el('input'); cb.type = 'checkbox'; cb.checked = sends[set].includes(item);
          cb.setAttribute('aria-label', label);
          boxes[set][item] = cb;
          lab.appendChild(cb); lab.appendChild(el('span', '', label));
          row.appendChild(lab);
        }
        sec.body.appendChild(field(title, row, 'snmp-field field-wide'));
      }
      // LLDP Port Settings' 802.1 items: the PVID, the VLAN names and the
      // protocols the port can announce.
      const d1 = sends.dot1;
      const d1Boxes = { pvid: null, vlans: {}, protocols: {} };
      if (d1 && (d1.pvid != null || (d1.vlanChoices || []).length || (d1.protocols || []).length)) {
        const row = el('div', 'dot1x-method-row');
        const box = (label, on) => {
          const lab = el('label', 'check-label');
          const cb = el('input'); cb.type = 'checkbox'; cb.checked = !!on;
          cb.setAttribute('aria-label', label);
          lab.appendChild(cb); lab.appendChild(el('span', '', label));
          row.appendChild(lab);
          return cb;
        };
        if (d1.pvid != null) d1Boxes.pvid = box('PVID', d1.pvid);
        for (const v of d1.vlanChoices || []) d1Boxes.vlans[v] = box('VLAN ' + v + ' name', (d1.vlans || []).includes(v));
        for (const x of d1.protocols || []) d1Boxes.protocols[x.index] = box(x.name || 'Protocol ' + x.index, x.on);
        sec.body.appendChild(field('802.1', row, 'snmp-field field-wide'));
      }
      sec.body.appendChild(el('div', 'card-sub', 'Phones need LLDP-MED capabilities and network policy to learn their voice VLAN. ' +
        (lldp.admin === 'rxOnly' || lldp.admin === 'disabled' ? 'LLDP does not send on this port now, so these wait until it does.' : '')));
      const { actions, apply } = applyActions('Apply what LLDP sends');
      apply.addEventListener('click', (e) => {
        const body = { ifIndex: ifx };
        for (const set of Object.keys(boxes)) {
          const list = Object.keys(boxes[set]).filter((k) => boxes[set][k].checked);
          // Items the port cannot send keep their state (none are set on .253).
          if (list.slice().sort().join() !== sends[set].filter((k) => k in boxes[set]).sort().join()) body[set] = list;
        }
        const d1Body = { ifIndex: ifx };
        if (d1Boxes.pvid && d1Boxes.pvid.checked !== !!d1.pvid) d1Body.pvid = d1Boxes.pvid.checked;
        const onOf = (m) => Object.keys(m).filter((k) => m[k].checked).map(Number);
        const vl = onOf(d1Boxes.vlans);
        if (d1 && vl.slice().sort().join() !== (d1.vlans || []).slice().sort().join()) d1Body.vlans = vl;
        const pr = onOf(d1Boxes.protocols);
        if (d1 && pr.slice().sort().join() !== (d1.protocols || []).filter((x) => x.on).map((x) => x.index).sort().join()) d1Body.protocols = pr;
        const has1 = Object.keys(d1Body).length > 1;
        const steps = [];
        if (Object.keys(body).length > 1) steps.push(['/api/ports/lldp-tlvs', body]);
        if (has1) steps.push(['/api/ports/lldp-dot1', d1Body]);
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        panelWriteAll('portfeatures', e.currentTarget, s, steps, 'Apply what LLDP sends', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // The location LLDP-MED sends for emergency calls (v2.26): a street
    // address, an emergency number (ELIN) or coordinates. Each kind is its
    // own value on the switch; an emptied one is cleared.
    const loc = lldp && lldp.location;
    if (want('location') && loc) {
      const sec = formSection('Phone location');
      const medOn = sends && sends.med && sends.med.includes('location');
      sec.body.appendChild(el('div', 'card-sub', 'Phones that make emergency calls send this location with the call. ' +
        (medOn ? '' : 'LLDP-MED does not send Location on this port now: tick Location under What LLDP sends for phones to get it.')));
      const civic = loc.civic || {};
      const inputs = {};
      for (const [k, label, ph] of CIVIC_FIELDS) {
        inputs[k] = textInput(civic[k], ph);
        inputs[k].setAttribute('aria-label', label);
        if (k === 'country') inputs[k].maxLength = 2;
        sec.body.appendChild(field(label, inputs[k]));
      }
      if (civic.other && civic.other.length) sec.body.appendChild(el('div', 'card-sub', 'The address also has ' + (civic.other.length === 1 ? 'one part' : civic.other.length + ' parts') + ' this panel does not show; applying the address drops them.'));
      const elin = textInput(loc.elin, '10 to 25 digits');
      elin.setAttribute('aria-label', 'Emergency number (ELIN)'); elin.inputMode = 'numeric';
      sec.body.appendChild(field('Emergency number (ELIN)', elin));
      const coord = textInput(loc.coordinate, '32 hex digits');
      coord.setAttribute('aria-label', 'Coordinates (hex)');
      sec.body.appendChild(field('Coordinates (hex)', coord));
      const { actions, apply } = applyActions('Apply phone location');
      apply.addEventListener('click', (e) => {
        const steps = [];
        const addr = {};
        for (const [k] of CIVIC_FIELDS) { const v = inputs[k].value.trim(); if (v) addr[k] = k === 'country' ? v.toUpperCase() : v; }
        const same = (a, b) => CIVIC_FIELDS.every(([k]) => String(a[k] || '') === String(b[k] || ''));
        if (!same(addr, civic)) steps.push(['/api/ports/lldp-location', { ifIndex: ifx, kind: 'civic', value: Object.keys(addr).length ? addr : null }]);
        if (elin.value.trim() !== (loc.elin || '')) steps.push(['/api/ports/lldp-location', { ifIndex: ifx, kind: 'elin', value: elin.value.trim() || null }]);
        if (coord.value.trim().toLowerCase() !== (loc.coordinate || '')) steps.push(['/api/ports/lldp-location', { ifIndex: ifx, kind: 'coordinate', value: coord.value.trim() || null }]);
        if (!steps.length) { toast('Nothing changed.', 'ok'); return; }
        panelWriteAll('portfeatures', e.currentTarget, s, steps, 'Apply phone location', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Loopback detection on this port.
    const lbd = rowFor(d.loopback && d.loopback.ports, 'ifIndex', ifx);
    if (want('loopback') && lbd) {
      const sec = formSection('Loopback detection');
      const on = d.loopback.enabled;
      sec.body.appendChild(el('div', 'card-sub', on ? sentenceCase(LBD_WORDS[lbd.state] || lbd.state || '') + '.' :
        'Loopback detection is off for the whole switch, so this setting waits until it is turned on (Port Management, Loopback Detection Settings).'));
      const sel = onOffSelect(lbd.on, 'on', 'off');
      sec.body.appendChild(field('On this port', sel));
      const { actions, apply } = applyActions('Apply loopback detection');
      apply.addEventListener('click', (e) => {
        if ((sel.value === '1') === !!lbd.on) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/loopback/port', { ifIndex: ifx, on: sel.value === '1' }, 'Apply loopback detection', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Protected port: forwards nothing to other protected ports.
    const prot = rowFor(d.protected, 'ifIndex', ifx);
    if (want('protected') && prot) {
      const sec = formSection('Protected port');
      sec.body.appendChild(el('div', 'card-sub', 'A protected port sends nothing to other protected ports, only to ports that are not protected, such as the uplink. ' +
        'Use it to keep guest or camera ports from reaching each other.'));
      const sel = onOffSelect(prot.on, 'protected', 'not protected');
      // Protecting the port this app reaches the switch through could cut
      // that path, if this computer sits on another protected port (§B6).
      const uplink = uplinkOf(s, ifx);
      if (uplink && !prot.on) sel.disabled = true;
      sec.body.appendChild(field('This port', sel));
      if (uplink && !prot.on) sec.body.appendChild(el('div', 'sw-warn', 'Not offered here: this port faces ' + uplink + ', so it likely carries this app\u2019s connection to the switch.'));
      const { actions, apply } = applyActions('Apply protected port');
      apply.addEventListener('click', (e) => {
        if ((sel.value === '1') === !!prot.on) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/protected', { ifIndex: ifx, on: sel.value === '1' }, 'Apply protected port', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // UDLD: checks that a link works in both directions.
    const udld = rowFor(d.udld && d.udld.ports, 'ifIndex', ifx);
    if (want('udld') && udld) {
      const sec = formSection('UDLD');
      const gm = d.udld.mode;
      sec.body.appendChild(el('div', 'card-sub', 'Checks that the link works in both directions, so a fibre that only carries traffic one way is caught. ' +
        'The other end must run UDLD too.' + (udld.state ? ' On this port now: ' + (UDLD_STATE_WORDS[udld.state] || udld.state) + '.' : '')));
      const opts = ['default', 'normal', 'aggressive', 'disabled'].map((k) => ({ label: k === 'default' ? 'As the switch (' + (UDLD_WORDS[gm] || 'not reported').toLowerCase() + ')' : UDLD_WORDS[k], value: k }));
      const sel = selectInput(opts, udld.admin || 'default');
      sec.body.appendChild(field('On this port', sel));
      sec.body.appendChild(el('div', 'card-sub', 'Aggressive shuts the port down when the other end stops answering; normal only reports it.'));
      const { actions, apply } = applyActions('Apply UDLD');
      apply.addEventListener('click', (e) => {
        if (sel.value === udld.admin) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/udld/port', { ifIndex: ifx, mode: sel.value }, 'Apply UDLD', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Green Ethernet: energy detect and short reach.
    const green = rowFor(d.green && d.green.ports, 'ifIndex', ifx);
    if (want('green') && green && (green.energyDetect || green.shortReach)) {
      const sec = formSection('Green Ethernet');
      const g = d.green;
      const kinds = [['energyDetect', 'Energy detect', 'Powers the port down while nothing is plugged in.'],
        ['shortReach', 'Short reach', 'Uses less power on a short cable. A port takes it or EEE, not both.']].filter(([k]) => green[k]);
      const sels = {};
      for (const [k, label, what] of kinds) {
        const x = green[k];
        sels[k] = onOffSelect(x.admin);
        sec.body.appendChild(field(label, sels[k]));
        const why = g[k] === false ? 'off for the whole switch, so this waits until it is turned on there' :
          (x.oper ? 'running' + (k === 'shortReach' && green.cable ? ', cable ' + CABLE_WORDS[green.cable] : '') : (GREEN_REASON_WORDS[x.reason] ? 'not running: ' + GREEN_REASON_WORDS[x.reason] : 'not running'));
        sec.body.appendChild(el('div', 'card-sub', what + ' ' + sentenceCase(why) + '.'));
      }
      const { actions, apply } = applyActions('Apply Green Ethernet');
      apply.addEventListener('click', (e) => {
        const changed = kinds.map(([k]) => k).filter((k) => (sels[k].value === '1') !== !!green[k].admin);
        if (!changed.length) { toast('Nothing changed.', 'ok'); return; }
        runButtonAction(e.currentTarget, {
          failLabel: 'Apply Green Ethernet',
          run: async () => {
            for (const k of changed) {
              const r = await sidePost('/api/ports/green/port', { target: s.target, ifIndex: ifx, kind: k, on: sels[k].value === '1' });
              if (!r || !r.ok) return r;
            }
            return { ok: true };
          },
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => { markConfigDirty(s); done(); }, settle: () => panelLoad(s, 'portfeatures')
        });
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Energy saving (EEE) on this port: the switch's Green Ethernet page has it.
    if (want('eee') && eee) {
      const sec = formSection('Energy saving (EEE)');
      const eeeSel = onOffSelect(eee.admin);
      sec.body.appendChild(field('Energy Efficient Ethernet', eeeSel));
      sec.body.appendChild(el('div', 'card-sub', 'EEE is ' + (eee.oper ? 'running' : 'not running') + ' on this link' +
        (eee.remote == null ? '.' : (eee.remote ? '; the other end supports it.' : '; the other end does not use it.'))));
      const { actions, apply } = applyActions('Apply energy saving');
      apply.addEventListener('click', (e) => {
        if ((eeeSel.value === '1') === !!eee.admin) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('portfeatures', e.currentTarget, s, '/api/ports/discovery', { ifIndex: ifx, eee: eeeSel.value === '1' }, 'Apply energy saving', done);
      });
      sec.body.appendChild(actions);
      pane.appendChild(sec.sec);
    }

    // Cable test.
    if (want('cable') && d.ports && d.ports.indexOf(ifx) >= 0) {
      const sec = formSection('Cable test');
      const out = el('div');
      const TEST_WORDS = { cableStatus: 'Cable', cableFault: 'Fault', cableLength: 'Length',
        pair1: 'Pair 1', pair2: 'Pair 2', pair3: 'Pair 3', pair4: 'Pair 4' };
      const show = (rows) => {
        clear(out);
        if (!rows.length) { out.appendChild(el('div', 'card-sub', 'No test has been run on this port.')); return; }
        // Polarity and skew only mean something to a cable tester; a pair
        // result the switch could not measure is summed up in one line.
        const shown = rows.filter((r) => TEST_WORDS[r.test] && r.status === 'success');
        const missed = rows.filter((r) => TEST_WORDS[r.test] && r.status !== 'success');
        const dl = el('dl', 'port-detail-grid');
        for (const r of shown) { dl.appendChild(el('dt', '', TEST_WORDS[r.test])); dl.appendChild(el('dd', '', cableWords(r))); }
        if (shown.length) out.appendChild(dl);
        if (missed.length) out.appendChild(el('div', 'card-sub', missed.map((r) => TEST_WORDS[r.test]).join(', ') +
          ': the switch could not measure ' + (missed.length === 1 ? 'it' : 'these') + '. A pair test needs the full test, which takes the link down.'));
        if (rows[0].at) out.appendChild(el('div', 'card-sub', 'Measured ' + rows[0].at + '.'));
      };
      show((d.cableTests || []).filter((r) => r.ifIndex === ifx));
      const run = (kind, label) => (e) => runButtonAction(e.currentTarget, {
        failLabel: label, spinLabel: 'Testing…',
        run: () => sidePost('/api/ports/cable-test', { target: s.target, ifIndex: ifx, kind }),
        ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
        onApplied: (r) => show(r.results || []), settle: () => panelLoad(s, 'portfeatures')
      });
      const len = el('button', 'btn btn-small', 'Measure length'); len.type = 'button';
      len.title = 'Estimates the cable length on a link that is up at 1 Gb/s. The link stays up.';
      len.addEventListener('click', run('length', 'Measure length'));
      const full = el('button', 'btn btn-small btn-danger', 'Full cable test'); full.type = 'button';
      full.title = 'Checks each pair for opens and shorts. The link goes down for a few seconds.';
      withConfirm(full, run('full', 'Full cable test'), { label: 'Full cable test', danger: true });
      const row = el('div', 'snmp-form-actions'); row.appendChild(len); row.appendChild(full);
      sec.body.appendChild(out);
      sec.body.appendChild(row);
      sec.body.appendChild(el('div', 'card-sub', 'The full test takes the link down for a few seconds, so a device on this port loses its connection briefly.'));
      pane.appendChild(sec.sec);
    }

    if (!pane.children.length && !quiet) pane.appendChild(el('div', 'card-sub', 'The switch reports none of these settings for this port.'));
    pane.appendChild(msg);
  }

  // A popout tab of some of those parts, for openPortDetail. Loads the data
  // first when needed.
  function portFeaturesTab(s, ifx, label, parts, quiet) {
    return { label, sub: '', fill: (pane) => panelLoaded(s, 'portfeatures', pane, () => buildPortFeatures(s, ifx, pane, parts, quiet)) };
  }
  // The PoE tab, for openPortDetail: power, priority and limit on their own.
  function portPoeTab(s, ifx) {
    return { label: 'PoE', fill: (pane) => panelLoaded(s, 'portfeatures', pane, () => buildPortPoe(s, ifx, pane)) };
  }

  // ---- the panel ----

  function portOptions(s, ports) {
    return ports.map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  // The reader's data for a panel built on it, or null after showing why
  // there is none yet (no SNMP, waiting, an error). Every panel on the
  // portfeatures reader starts here.
  function pfReady(s, body, p, what) {
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Connect with SNMP to see ' + what + '.')); return null; }
    s._ports = s._ports || {};
    if (!s._ktReconcile) panelEnsure(s, 'portfeatures');
    const d = s._ports.data;
    const shape = !d ? 'wait' : (d.error ? 'error' : 'ready');
    if (s._ktReconcile && p._portsShape !== shape) { s._ktStructural = true; return null; }
    p._portsShape = shape;
    if (shape === 'wait') { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); return null; }
    if (shape === 'error') { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', plainError('Could not read ' + what + ': ' + d.error))); return null; }
    return d;
  }

  // Switch-wide port defaults: one sub-heading for each page of the
  // switch's own web page that holds them (Discovery - LLDP, Discovery -
  // CDP, UDLD, Green Ethernet, Loopback Detection Settings, Port Settings'
  // jumbo frames, Error Recovery Settings). The card shows on each of those
  // pages (BUILTIN `pages`), and each shows only its own sub-headings.
  function paintPortFeaturesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = pfReady(s, body, p, 'the port defaults');
    if (!d) return;
    const ed = d.errdisable || { causes: [], ports: [] };
    // key: the payload field that carries the new value ('on' unless given).
    const pfSwitch = (on, label, url, payload, danger, key) => toggleCell(on, (btn) => panelWrite('portfeatures', btn, s, url,
      Object.assign({}, payload, { [key || 'on']: !on }), (on ? 'Turn off ' : 'Turn on ') + label), { label, danger });
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };
    const lb = d.loopback || { ports: [] };
    const ud = d.udld || {};
    const gr = d.green || {};
    // Hidden until on (A5): UDLD's message time and loopback detection's
    // interval show only while each is on.
    const udOff = ud.mode === 'disabled', lbOff = lb.enabled === false;
    const llGate = d.lldp && d.lldp.enabled === false;
    const cdGate = d.cdp && d.cdp.enabled === false;
    if (gateMoved(s, p, 'pf', [udOff, lbOff, udOff && ud.messageTimeSec, lbOff && lb.intervalSec, llGate, llGate && [d.lldp.txInterval, d.lldp.holdMultiplier, d.lldp.chassisId],
      cdGate, cdGate && [d.cdp.holdTime, d.cdp.txRate]])) return;

    sub('LLDP Properties', 'For every port. One port\u2019s own LLDP is on its Discovery tab.');
    // The rest of the LLDP Properties page: Frames Handling counts only
    // while LLDP is off (the switch's page greys it while on), the timers,
    // chassis ID and LLDP-MED fast start only while it is on (A5).
    const ll = d.lldp || {};
    const llOff = ll.enabled === false;
    const llWrite = (body2, label) => (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/lldp', body2(v), label);
    const llNum = (key, title, desc, min, max, def, unit) => settingRow('lldp:' + key, title, desc,
      ll[key] == null ? { v: 'Not reported' } : { cellNode: numberSet(ll[key], min, max, llWrite((n) => ({ [key]: n }), 'Set ' + title.toLowerCase()), title, { unit, dflt: def }), sig: key + ':' + ll[key] });
    mountSettings(body, s, p, 'ports:lldp', [
      settingRow('global:lldp', 'LLDP status', 'Tells the devices on each port what this switch is, and learns what they are.',
        pfSwitch(d.lldp && d.lldp.enabled, 'LLDP status', '/api/ports/global', { feature: 'lldp' }, true))
    ].concat(llOff ? [
      settingRow('lldp:frames', 'LLDP frames handling', 'With LLDP off, Filtering drops the LLDP frames devices send; Flooding passes them on to the other ports.',
        ll.frames == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Filtering', value: 'filtering' }, { label: 'Flooding', value: 'flooding' }], ll.frames,
          llWrite((v) => ({ frames: v }), 'Set LLDP frames handling'), 'LLDP frames handling'), sig: 'fr:' + ll.frames })
    ] : [
      llNum('txInterval', 'TLV advertise interval', 'How often each port sends what LLDP tells about this switch.', 5, 32768, 30, 's'),
      llNum('notifyInterval', 'Topology change SNMP notification interval', 'The least time between two SNMP notices that a port\u2019s neighbours changed.', 5, 3600, 5, 's'),
      llNum('holdMultiplier', 'Hold multiplier', 'How many intervals a neighbour keeps what this switch told it before it forgets it.', 2, 10, 4),
      llNum('reinitDelay', 'Reinitializing delay', 'How long a port waits after LLDP is turned off on it before it can start again.', 1, 10, 2, 's'),
      llNum('txDelay', 'Transmit delay', 'The least time between two LLDP frames on a port when something changes. At most a quarter of the TLV advertise interval.', 1, 8192, 2, 's'),
      settingRow('lldp:chassis', 'Chassis ID advertisement', 'What LLDP sends as this switch\u2019s ID: its MAC address (the default) or its host name.',
        ll.chassisId == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'MAC address', value: 'mac' }, { label: 'Host name', value: 'hostName' }], ll.chassisId,
          llWrite((v) => ({ chassisId: v }), 'Set the chassis ID'), 'Chassis ID advertisement'), sig: 'ch:' + ll.chassisId }),
      llNum('medFastStart', 'Fast start repeat count', 'LLDP-MED: how many frames a port sends, one a second, when a phone or other LLDP-MED device is plugged in.', 1, 10, 3, 'times')
    ]));
    if (llOff && !s._ktReconcile) body.appendChild(offNote('Turn on LLDP to set its timers, chassis ID and LLDP-MED fast start',
      [ll.txInterval != null && ll.txInterval !== 30 && 'advertise every ' + ll.txInterval + ' s', ll.holdMultiplier != null && ll.holdMultiplier !== 4 && 'hold multiplier ' + ll.holdMultiplier,
        ll.chassisId === 'hostName' && 'host name as chassis ID']));
    sub('CDP Properties', 'For every port.');
    // The rest of the CDP Properties page, in its order. Frames Handling
    // counts only while CDP is off (the switch's page greys it while on);
    // the rest only while it is on (A5).
    const cd = d.cdp || {};
    const cdOff = cd.enabled === false;
    const cdWrite = (body2, label) => (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/cdp', body2(v), label);
    const cdSwitch = (key, label) => pfSwitch(cd[key], label, '/api/ports/cdp', {}, false, key);
    const ports4 = ((s.health && s.health.interfaces) || []).filter((r) => Number(r.index) < 1000).map((r) => ({ label: portNameOf(s, r.index), value: String(r.index) }));
    mountSettings(body, s, p, 'ports:cdp', [
      settingRow('global:cdp', 'CDP status', 'The same as LLDP, in Cisco\u2019s own protocol. IP phones use it to find the voice VLAN.',
        pfSwitch(d.cdp && d.cdp.enabled, 'CDP status', '/api/ports/global', { feature: 'cdp' }, true))
    ].concat(cdOff ? [
      settingRow('cdp:frames', 'CDP frames handling', 'With CDP off: Bridging passes CDP frames on within their VLAN, Filtering drops them, Flooding sends them to every port.',
        cd.frames == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Bridging', value: 'bridging' }, { label: 'Filtering', value: 'filtering' }, { label: 'Flooding', value: 'flooding' }], cd.frames,
          cdWrite((v) => ({ frames: v }), 'Set CDP frames handling'), 'CDP frames handling'), sig: 'cfr:' + cd.frames })
    ] : [
      settingRow('cdp:voice', 'CDP voice VLAN advertisement', 'Tells Cisco IP phones the voice VLAN on the ports where the voice VLAN is set.', cdSwitch('voiceAdvert', 'CDP voice VLAN advertisement')),
      settingRow('cdp:tlv', 'CDP mandatory TLVs validation', 'Drops CDP frames that lack any of the required fields.', cdSwitch('validateTlvs', 'CDP mandatory TLVs validation')),
      settingRow('cdp:ver', 'CDP version', 'The CDP version this switch sends.',
        cd.version == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Version 1', value: 'v1' }, { label: 'Version 2', value: 'v2' }], cd.version,
          cdWrite((v) => ({ version: v }), 'Set the CDP version'), 'CDP version'), sig: 'cv:' + cd.version }),
      settingRow('cdp:hold', 'CDP hold time', 'How long a neighbour keeps what this switch told it.',
        cd.holdTime == null ? { v: 'Not reported' } : { cellNode: numberSet(cd.holdTime, 10, 255, cdWrite((n) => ({ holdTime: n }), 'Set the CDP hold time'), 'CDP hold time, seconds', { unit: 's', dflt: 180, useDefault: true }), sig: 'ch:' + cd.holdTime }),
      settingRow('cdp:rate', 'CDP transmission rate', 'How often each port sends CDP.',
        cd.txRate == null ? { v: 'Not reported' } : { cellNode: numberSet(cd.txRate, 5, 254, cdWrite((n) => ({ txRate: n }), 'Set the CDP transmission rate'), 'CDP transmission rate, seconds', { unit: 's', dflt: 60, useDefault: true }), sig: 'cr:' + cd.txRate }),
      settingRow('cdp:id', 'Device ID format', 'What CDP sends as this switch\u2019s name.',
        cd.deviceIdFormat == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'MAC address', value: 'mac' }, { label: 'Serial number', value: 'serialNumber' }, { label: 'Hostname', value: 'hostName' }], cd.deviceIdFormat,
          cdWrite((v) => ({ deviceIdFormat: v }), 'Set the device ID format'), 'Device ID format'), sig: 'cid:' + cd.deviceIdFormat }),
      settingRow('cdp:src', 'Source interface', 'Whose IP address CDP sends. Use Default lets the switch pick.',
        cd.sourceIfIndex == null ? { v: 'Not reported' } : { cellNode: selectSet([{ label: 'Use Default', value: '0' }].concat(ports4), cd.sourceIfIndex,
          cdWrite((v) => ({ sourceIfIndex: Number(v) }), 'Set the CDP source interface'), 'Source interface'), sig: 'csrc:' + cd.sourceIfIndex + ':' + ports4.length }),
      settingRow('cdp:logv', 'Syslog voice VLAN mismatch', 'Logs a message when a neighbour reports a different voice VLAN.', cdSwitch('logVoice', 'syslog voice VLAN mismatch')),
      settingRow('cdp:logn', 'Syslog native VLAN mismatch', 'Logs a message when a neighbour reports a different native VLAN.', cdSwitch('logNative', 'syslog native VLAN mismatch')),
      settingRow('cdp:logd', 'Syslog duplex mismatch', 'Logs a message when a neighbour reports a different duplex.', cdSwitch('logDuplex', 'syslog duplex mismatch'))
    ]));
    if (cdOff && !s._ktReconcile) body.appendChild(offNote('Turn on CDP to set its version, timers, device ID and syslog messages',
      [cd.holdTime != null && cd.holdTime !== 180 && 'hold time ' + cd.holdTime + ' s', cd.txRate != null && cd.txRate !== 60 && 'sent every ' + cd.txRate + ' s']));
    const udSteps = [7, 15, 30, 60];
    if (ud.messageTimeSec != null && udSteps.indexOf(ud.messageTimeSec) < 0) udSteps.push(ud.messageTimeSec);
    // The switch's UDLD Global Settings: Message Time, then Fiber Port
    // Settings with the default state as its three radio buttons.
    sub('UDLD Global Settings', 'For every port. One port\u2019s own UDLD is on its Port tab.');
    if (!udOff) {
      mountSettings(body, s, p, 'ports:udldtime', [
        settingRow('udld:time', 'Message time', 'How often each port sends its UDLD probe.',
          ud.messageTimeSec == null ? { v: 'Not reported' } : { cellNode: selectSet(udSteps.sort((a, b) => a - b).map((n) => ({ label: n + ' s', value: String(n) })), ud.messageTimeSec,
            (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/udld', { messageTimeSec: Number(v) }, 'Set the UDLD message time'), 'UDLD message time'), sig: 'udldt:' + ud.messageTimeSec })
      ]);
    } else if (!s._ktReconcile) body.appendChild(offNote('Set the fiber port UDLD default state to Normal or Aggressive to set how often it sends its probe',
      [ud.messageTimeSec != null && ud.messageTimeSec !== 15 && 'a probe every ' + ud.messageTimeSec + ' s']));
    sub('Fiber Port Settings', '');
    mountSettings(body, s, p, 'ports:udld', [
      settingRow('udld', 'Fiber port UDLD default state', 'Checks that each fibre link works in both directions. Normal reports a one-way link; aggressive also shuts the port down. Copper ports follow their own setting.',
        ud.mode == null ? { v: 'Not reported' } : { cellNode: choiceSet(['disabled', 'normal', 'aggressive'].map((k) => ({ label: UDLD_WORDS[k], value: k })), ud.mode,
          (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/udld', { mode: v }, 'Set UDLD'), 'Fiber port UDLD default state'), sig: 'udld:' + ud.mode })
    ]);
    // Reset Energy Saving Counter (rlGreenEthCumulativePowerSaveMeterReset)
    // sits in the heading, as the switch's page has it beside Apply.
    const grReset = () => {
      const b = el('button', 'btn head-btn', 'Reset energy saving counter'); b.type = 'button'; b.dataset.restLabel = 'Reset energy saving counter';
      withConfirm(b, (btn) => panelWrite('portfeatures', btn, s, '/api/ports/green', { resetSaved: true }, 'Reset energy saving counter'),
        { label: 'Reset energy saving counter', explain: 'Sets the energy saved so far back to 0 Wh.' });
      return b;
    };
    sub('Green Ethernet Properties', 'For every port. One port\u2019s own energy saving and Green Ethernet are on its Green Ethernet tab.', s.target ? [grReset()] : undefined);
    mountSettings(body, s, p, 'ports:green', [
      settingRow('green:ed', 'Energy detect mode', 'Ports with nothing plugged in power down.',
        pfSwitch(gr.energyDetect, 'energy detect mode', '/api/ports/green', {}, false, 'energyDetect')),
      settingRow('green:sr', 'Short reach', 'Ports on a short cable use less power. Each port\u2019s own setting decides where it applies.',
        pfSwitch(gr.shortReach, 'short reach', '/api/ports/green', {}, false, 'shortReach')),
      settingRow('green:leds', 'Port LEDs', 'The lights on the front ports. Off saves a little power; the ports work the same.',
        pfSwitch(gr.portLeds, 'port LEDs', '/api/ports/green', {}, false, 'portLeds')),
      settingRow('global:eee', '802.3 Energy Efficient Ethernet (EEE)', 'Copper ports sleep between packets. Turn it off if a device drops its link.',
        pfSwitch(d.eee && d.eee.enabled, '802.3 Energy Efficient Ethernet (EEE)', '/api/ports/global', { feature: 'eee' }))
    ]);
    // rlGreenEthCurrentMaxEnergyConsumption is the most the ports could use
    // without Green Ethernet, not a measurement, so no saving is worked out
    // from the two; the switch's own meter says what was saved.
    if (!s._ktReconcile && gr.powerNowMw != null) body.appendChild(el('div', 'card-sub', 'The ports use ' + watts(gr.powerNowMw) + ' now' +
      (gr.powerWithoutMw ? '; the switch puts the most they could use without Green Ethernet at ' + watts(gr.powerWithoutMw) : '') +
      (gr.savedWh != null ? '. Saved by Green Ethernet so far: ' + grouped(gr.savedWh) + ' Wh' : '') + '.'));
    sub('Loopback Detection Settings', 'For every port. One port\u2019s own loopback detection is on its Port tab.');
    mountSettings(body, s, p, 'ports:loops', [
      settingRow('lbd', 'Loopback detection', 'Each port sends a test frame now and then. A port that gets its own frame back is in a loop, and the switch shuts it down.',
        pfSwitch(lb.enabled, 'loopback detection', '/api/ports/loopback', {}, true))
    ].concat(lbOff ? [] : [
      settingRow('lbd:int', 'Detection interval', 'How often each port sends its test frame.',
        lb.intervalSec == null ? { v: 'Not reported' } : { cellNode: numberSet(lb.intervalSec, 5, 60,
          (n, btn) => panelWrite('portfeatures', btn, s, '/api/ports/loopback', { intervalSec: n }, 'Set the detection interval'), 'Detection interval, seconds', { unit: 's', dflt: 30 }), sig: 'lbdint:' + lb.intervalSec })
    ]));
    if (lbOff && !s._ktReconcile) body.appendChild(offNote('Turn on loopback detection to set how often it checks',
      [lb.intervalSec != null && lb.intervalSec !== 30 && 'a check every ' + lb.intervalSec + ' s']));
    // The Loopback Detection Port Setting Table: each port's own setting
    // (rlLbdPortAdminStatus) and what it is doing now.
    if ((lb.ports || []).length) {
      sub('Loopback Detection Port Setting Table', '');
      mountInto(body, s, p, 'ports:lbdports', ['Interface', 'Administrative', 'Operational'], lb.ports.slice().sort((a, b) => a.ifIndex - b.ifIndex).map((x) => ({
        key: 'lbd:' + x.ifIndex,
        // A port channel is set here too, as on the switch's own page.
        cells: [{ v: portNameOf(s, x.ifIndex), mono: true },
          toggleCell(x.on, (btn) => panelWrite('portfeatures', btn, s, '/api/ports/loopback/port', { ifIndex: x.ifIndex, on: !x.on },
            (x.on ? 'Turn off' : 'Turn on') + ' loopback detection on ' + portNameOf(s, x.ifIndex)), { label: 'Loopback detection on ' + portNameOf(s, x.ifIndex) }),
          { pill: x.state === 'loopDetected' ? 'crit' : (x.state === 'active' ? 'good' : 'idle'), v: sentenceCase(LBD_WORDS[x.state] || x.state || '') || '\u2014' }]
      })));
    }
    // Link Aggregation > LACP: the system priority, then each port's LACP
    // port priority and timeout (dot3adAggPortTable). The lab switch's port
    // channels are static, so these matter once a channel uses LACP.
    const lc = d.lacp || { ports: [] };
    const lcWrite = (payload, label) => (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/lacp', payload(v), label);
    sub('LACP', 'For every LACP port channel.');
    mountSettings(body, s, p, 'ports:lacp', [
      settingRow('lacp:sys', 'LACP system priority', 'Decides which switch picks the active links when the two ends of a channel disagree. Lower wins.',
        lc.systemPriority == null ? { v: 'Not reported' } : { cellNode: numberSet(lc.systemPriority, 1, 65535,
          lcWrite((n) => ({ systemPriority: n }), 'Set the LACP system priority'), 'LACP system priority', { dflt: 1 }), sig: 'lsp:' + lc.systemPriority })
    ]);
    if ((lc.ports || []).length) {
      sub('LACP Interface Table', 'Port priority picks which ports carry traffic when more ports join than a channel can use. A short timeout notices a dead link in 3 s instead of 90 s.');
      mountInto(body, s, p, 'ports:lacpports', ['Port', 'Port priority', 'LACP timeout'], lc.ports.slice().sort((a, b) => a.ifIndex - b.ifIndex).map((x) => {
        const nm = portNameOf(s, x.ifIndex);
        return {
          key: 'lacp:' + x.ifIndex,
          cells: [{ v: nm, mono: true },
            x.priority == null ? { v: 'Not reported' } : { cellNode: numberSet(x.priority, 1, 65535,
              lcWrite((n) => ({ ifIndex: x.ifIndex, priority: n }), 'Set the LACP port priority of ' + nm), 'LACP port priority of ' + nm, { dflt: 1 }), sig: 'lpp:' + x.priority },
            x.timeout == null ? { v: 'Not reported' } : { cellNode: choiceSet([{ label: 'Long', value: 'long' }, { label: 'Short', value: 'short' }], x.timeout,
              lcWrite((v) => ({ ifIndex: x.ifIndex, timeout: v }), 'Set the LACP timeout of ' + nm), 'LACP timeout of ' + nm), sig: 'lto:' + x.timeout }]
        };
      }));
    }
    // VLAN Management > Interface Settings: each port's frame type and
    // ingress filtering. Locked on a port that faces the app's own way in.
    if ((d.vlanIf || []).length) {
      sub('Interface Settings Table', 'Frame type says which frames a port takes in; ingress filtering drops frames from VLANs the port is not a member of. The switch changes them on General ports. ' +
        'Ethertype tagging is the tag type the port uses toward a provider network; 8100 (802.1Q) is the usual one.');
      const ETYPES = [{ label: 'dot1q-8100', value: '8100' }, { label: 'dot1ad-88a8', value: '88a8' }, { label: '9100', value: '9100' }, { label: '9200', value: '9200' }];
      const FRAMES = [{ label: 'Admit all', value: 'all' }, { label: 'Admit tagged only', value: 'tagged' }, { label: 'Admit untagged only', value: 'untagged' }];
      const viWrite = (body, label) => (v, btn) => panelWrite('portfeatures', btn, s, '/api/ports/vlan-if', body(v), label);
      mountInto(body, s, p, 'ports:vlanif', ['Interface', 'Frame type', 'Ingress filtering', 'Ethertype tagging'], d.vlanIf.slice().sort((a, b) => a.ifIndex - b.ifIndex).map((x) => {
        const nm = portNameOf(s, x.ifIndex);
        const up = uplinkOf(s, x.ifIndex);
        const lock = up ? { v: 'Locked: faces ' + up, sig: 'up' } : null;
        return {
          key: 'vi:' + x.ifIndex,
          cells: [{ v: nm, mono: true },
            lock || (x.frames == null ? { v: 'Not reported' } : { cellNode: selectSet(FRAMES, x.frames,
              viWrite((v) => ({ ifIndex: x.ifIndex, frames: v }), 'Set the frame type of ' + nm), 'Frame type of ' + nm), sig: 'vf:' + x.frames }),
            lock || toggleCell(x.ingressFilter, (btn) => panelWrite('portfeatures', btn, s, '/api/ports/vlan-if', { ifIndex: x.ifIndex, ingressFilter: !x.ingressFilter },
              (x.ingressFilter ? 'Turn off' : 'Turn on') + ' ingress filtering on ' + nm), { label: 'Ingress filtering on ' + nm }),
            lock || (x.ethertype == null ? { v: 'Not reported' } : { cellNode: selectSet(ETYPES, x.ethertype,
              viWrite((v) => ({ ifIndex: x.ifIndex, ethertype: v }), 'Set the Ethertype tagging of ' + nm), 'Ethertype tagging of ' + nm), sig: 've:' + x.ethertype })]
        };
      }));
    }
    const j = d.jumbo || {};
    sub('Jumbo frames', 'For every port.');
    mountSettings(body, s, p, 'ports:jumbo', [
      settingRow('jumbo', 'Jumbo frames', 'Lets every port carry frames of up to about 10,000 bytes. Takes effect when the switch restarts' +
        (j.afterRestart != null && j.now != null && j.afterRestart !== j.now ? '; it will be ' + (j.afterRestart ? 'on' : 'off') + ' after the next restart.' : '.'),
        toggleCell(j.afterRestart, (btn) => panelWrite('portfeatures', btn, s, '/api/ports/jumbo', { on: !j.afterRestart },
          (j.afterRestart ? 'Turn off' : 'Turn on') + ' jumbo frames'), { label: 'Jumbo frames after restart' }))
    ]);
    // The switch's Error Recovery Settings, in its order: the interval and
    // the causes that recover by themselves, then the shut-down ports.
    sub('Automatic ErrDisable Recovery', 'The problems a shut-down port recovers from by itself.');
    if (!s._ktReconcile) {
      p._edInt = el('input'); p._edInt.type = 'number'; p._edInt.min = '30'; p._edInt.max = '86400';
      p._edInt.value = ed.intervalSec == null ? '' : String(ed.intervalSec);
      p._edInt.setAttribute('aria-label', 'Automatic recovery interval, in seconds');
      p._edSet = el('button', 'btn head-btn', 'Set'); p._edSet.type = 'button'; p._edSet.dataset.restLabel = 'Set';
      p._edSet.addEventListener('click', (e) => panelWrite('portfeatures', e.currentTarget, s, '/api/ports/errdisable/interval', { seconds: Number(p._edInt.value) }, 'Set the interval'));
      p._edCtl = el('span', 'set-ctl'); p._edCtl.appendChild(p._edInt); p._edCtl.appendChild(el('span', 'set-unit', 's'));
      p._edCtl.appendChild(p._edSet); p._edCtl.appendChild(rangeHint(30, 86400, 300));
    }
    if (document.activeElement !== p._edInt && ed.intervalSec != null && p._edSeen !== ed.intervalSec) { p._edSeen = ed.intervalSec; p._edInt.value = String(ed.intervalSec); }
    const causeRank = (c) => { const i = CAUSE_ORDER.indexOf(c.cause); return i < 0 ? CAUSE_ORDER.length : i; };
    mountSettings(body, s, p, 'ports:causes', [settingRow('interval', 'Automatic recovery interval', 'Seconds a shut-down port waits before the switch turns it back on.',
      { cellNode: p._edCtl, sig: 'edctl' })].concat(ed.causes.slice().sort((a, b) => causeRank(a) - causeRank(b)).map((c) =>
      settingRow('cause:' + c.id, CAUSE_WORDS[c.cause] || c.cause, 'Recovers by itself after the wait.', pfSwitch(c.recover, 'recovery', '/api/ports/errdisable/cause', { cause: c.cause })))));
    // The shut-down ports: the sub-heading stays when none is, so the page says so.
    if (s._ktReconcile && p._edShape !== ed.ports.length > 0) { s._ktStructural = true; return; }
    p._edShape = ed.ports.length > 0;
    sub('Suspended (errDisabled) Interface Table', ed.ports.length ? 'Ports the switch turned off because of a problem.' : 'None: the switch has not turned off any port because of a problem.');
    if (ed.ports.length) {
      mountInto(body, s, p, 'ports:errdis', ['Interface', 'Suspension reason', 'Comes back'], ed.ports.map((x) => ({
        key: 'ed:' + x.ifIndex,
        cells: [{ v: portNameOf(s, x.ifIndex), mono: true }, { pill: 'crit', v: CAUSE_WORDS[x.reason] || x.reason || '' },
          { v: x.recover ? (x.secondsLeft == null ? 'Yes' : 'In ' + x.secondsLeft + ' s') : 'No, turn it back on by hand' }]
      })));
    }

  }

  // Port mirroring, under Diagnostics (design v3). Read with the port
  // defaults (SHARES_READER), so its writes go through that reader.
  function paintMirrorPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = pfReady(s, body, p, 'port mirroring');
    if (!d) return;
    const ports = d.ports || [];
    const mirror = d.mirror || { destinations: [], sources: [] };
    const sessions = mirror.destinations.map((x) => x.session)
      .concat(mirror.sources.map((x) => x.session)).filter((v, i, a) => a.indexOf(v) === i).sort((a, b) => a - b);
    // Design v3: + Start mirroring in the header opens the form.
    if (!s._ktReconcile) setHeadActions(p, headBtn('+ Start mirroring', () => openTabbedPopout(s, 'Start mirroring',
      [{ label: 'Mirroring', fill: (pane, close) => buildMirrorForm(s, ports, pane, close) }], []), 'Copy ports’ traffic to another port'));
    const shape = sessions.length ? 'list' : 'none';
    if (s._ktReconcile && p._mirShape !== shape) { s._ktStructural = true; return; }
    p._mirShape = shape;
    if (!sessions.length) {
      if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port is being mirrored. Mirroring copies a port’s traffic to another port, where a computer running a packet capture can see it.'));
      return;
    }
    const DIR = { both: 'both ways', rx: 'received', tx: 'sent' };
    const srcName = (x) => x.type === 'port' ? portNameOf(s, x.index) : x.type === 'remote-vlan' ? 'Remote VLAN ' + (x.vlan || x.index) : x.type === 'vlan' ? 'VLAN ' + (x.vlan || x.index) : sentenceCase(x.type) + ' ' + x.index;
    mountInto(body, s, p, 'ports:mirror', ['Session', 'Copied', 'Destination type', 'To port', 'Network traffic', ''], sessions.map((id) => {
      const dst = mirror.destinations.find((x) => x.session === id);
      const src = mirror.sources.filter((x) => x.session === id);
      const remote = dst && dst.reflector === 'rspan-start';
      return {
        key: 'mirror:' + id,
        cells: [{ v: String(id), mono: true },
          { v: src.map((x) => srcName(x) + ' (' + (DIR[x.direction] || x.direction || '') + ')').join(', ') || '—' },
          { v: !dst ? '—' : remote ? 'Remote VLAN' + (dst.remoteVlan ? ' ' + dst.remoteVlan : '') : 'Local interface' },
          { v: dst ? portNameOf(s, dst.ifIndex) : 'None', mono: !!dst },
          { v: !dst ? '—' : dst.portType === 'network' ? 'Enabled' : 'Disabled' },
          { cellNode: actGroup([actBtnConfirm('Stop', (e) => panelWrite('portfeatures', e.currentTarget, s, '/api/ports/mirror/remove', { session: id }, 'Stop mirroring'), 'danger', 'Stop this mirroring session')]), sig: 'rm' }]
      };
    }));
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub set-foot', 'The port the copies go to carries only the copies while mirroring is on.'));
  }

  // What a mirroring destination port faces when it is locked as one, or
  // null: a port facing another switch or router likely carries this app's
  // connection, and a local destination without Network traffic carries
  // only the copies, which would cut the app off (MODULE-STANDARD §B6).
  function mirrorDestLocked(s, ifx, local, network) { return local && !network ? uplinkOf(s, ifx) : null; }

  // The Start mirroring form: what to copy (ports, a VLAN, or the RSPAN VLAN
  // arriving from another switch), which way, and where the copies go (a
  // port, or the RSPAN VLAN leaving through a port), as the switch's Session
  // Sources and Session Destinations pages offer.
  function buildMirrorForm(s, ports, pane, close) {
    const sec = formSection('Copy traffic');
    pane.appendChild(sec.sec);
    const m0 = (s._ports.data && s._ports.data.mirror) || {};
    const rspan = Number(m0.rspanVlan) || 0;
    const kinds = [{ label: 'Ports', value: 'port' }, { label: 'VLAN', value: 'vlan' }];
    if (rspan) kinds.push({ label: 'Remote VLAN ' + rspan, value: 'remote' });
    const kind = selectInput(kinds, 'port');
    const src = checkPick(portOptions(s, ports), [], 'Copy these ports');
    const vlan = textInput('', '1 to 4094');
    const srcField = field('Copy these ports', src.node), vlanField = field('VLAN', vlan);
    const dst = el('select');
    for (const o of portOptions(s, ports)) {
      const b = el('option', '', o.label); b.value = o.value; dst.appendChild(b);
    }
    const dir = selectInput([{ label: 'Rx and Tx', value: 'both' }, { label: 'Rx', value: 'rx' }, { label: 'Tx', value: 'tx' }], 'both');
    const dtypes = [{ label: 'Local interface', value: 'local' }];
    if (rspan) dtypes.push({ label: 'Remote VLAN ' + rspan, value: 'remote' });
    const dtype = selectInput(dtypes, 'local');
    const net = el('input'); net.type = 'checkbox';
    const showKind = () => { srcField.hidden = kind.value !== 'port'; vlanField.hidden = kind.value !== 'vlan'; };
    kind.addEventListener('change', showKind); showKind();
    sec.body.appendChild(field('Source interface', kind));
    sec.body.appendChild(srcField);
    sec.body.appendChild(vlanField);
    sec.body.appendChild(field('Monitor type', dir));
    sec.body.appendChild(field('Destination type', dtype));
    sec.body.appendChild(field('To port', dst));
    sec.body.appendChild(field('Network traffic', net));
    if (!rspan) sec.body.appendChild(el('div', 'card-sub', 'To send copies to another switch, choose an RSPAN VLAN first.'));
    sec.body.appendChild(el('div', 'card-sub', 'Plug a computer running a packet capture into the port the copies go to. Unless Network traffic is on, it carries only the copies while mirroring is on.'));
    // A port that faces another switch or router likely carries this app's
    // connection; as a local destination without Network traffic it would
    // carry only the copies and cut the app off, so it is locked (§B6).
    const upWarn = el('div', 'card-sub sw-warn');
    sec.body.appendChild(upWarn);
    const lockedUplink = (ix) => mirrorDestLocked(s, ix, dtype.value === 'local', net.checked);
    const syncDst = () => {
      const names = [];
      for (const o of dst.options) {
        const up = lockedUplink(o.value);
        o.disabled = !!up;
        o.textContent = portNameOf(s, o.value) + (up ? ' (faces ' + up + ')' : '');
        if (up) names.push(portNameOf(s, o.value));
      }
      if (dst.selectedOptions[0] && dst.selectedOptions[0].disabled) {
        const free = Array.from(dst.options).find((o) => !o.disabled);
        if (free) dst.value = free.value;
      }
      upWarn.hidden = !names.length;
      upWarn.textContent = names.length ? 'Not offered as the port the copies go to: ' + names.join(', ') + ' faces another switch or router, so it likely carries this app\u2019s connection to the switch. Turn Network traffic on to send copies there.' : '';
    };
    dtype.addEventListener('change', syncDst); net.addEventListener('change', syncDst); syncDst();
    const { actions, apply, msg } = applyActions('Start mirroring');
    apply.addEventListener('click', (e) => {
      const m = (s._ports.data && s._ports.data.mirror) || { destinations: [], sources: [] };
      const dest = Number(dst.value);
      if (lockedUplink(dst.value)) { toast('That port faces ' + lockedUplink(dst.value) + ': turn Network traffic on to send copies there.', 'error'); return; }
      let list;
      if (kind.value === 'vlan') {
        const v = Number(vlan.value);
        if (!Number.isInteger(v) || v < 1 || v > 4094) { toast('The VLAN is 1 to 4094.', 'error'); return; }
        list = [{ vlan: v, direction: dir.value }];
      } else if (kind.value === 'remote') {
        list = [{ remoteVlan: true, direction: dir.value }];
      } else {
        list = src.values().map((v) => ({ ifIndex: Number(v), direction: dir.value }));
        if (!list.length) { toast('Choose at least one port to copy.', 'error'); return; }
        if (list.some((x) => x.ifIndex === dest)) { toast('A port cannot be copied to itself.', 'error'); return; }
      }
      const done = () => { if (close) close(); };
      // To a port that already receives copies: add the sources to its session.
      const existing = m.destinations.find((x) => x.ifIndex === dest);
      if (existing) {
        runButtonAction(e.currentTarget, {
          failLabel: 'Start mirroring',
          run: async () => {
            for (const x of list) {
              const r = await sidePost('/api/ports/mirror/source/add', Object.assign({ target: s.target, session: existing.session }, x));
              if (!r || !r.ok) return r;
            }
            return { ok: true };
          },
          ok: (r) => r && r.ok, error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: () => markConfigDirty(s), settle: () => panelLoad(s, 'portfeatures'), onDone: done
        });
        return;
      }
      const used = m.destinations.map((x) => x.session).concat(m.sources.map((x) => x.session));
      // The switch copies a VLAN only in session 1.
      const id = kind.value === 'vlan' ? (used.indexOf(1) < 0 ? 1 : null) : [1, 2, 3, 4].find((n) => used.indexOf(n) < 0);
      if (!id && kind.value === 'vlan') { toast('A VLAN can be copied only in session 1, which is in use.', 'error'); return; }
      if (!id) { toast('All four mirroring sessions are in use.', 'error'); return; }
      panelWrite('portfeatures', e.currentTarget, s, '/api/ports/mirror/add',
        { session: id, dest, sources: list, remote: dtype.value === 'remote', network: net.checked }, 'Start mirroring', done);
    });
    sec.body.appendChild(actions);
    sec.body.appendChild(msg);
  }

