  // =================================================================
  // 46-mactables.js: the MAC Address Tables pages the switch's own web page
  // has and the app added in 2.107: Dynamic Address Settings (the aging
  // time) and Reserved MAC Addresses. Two cards drawn from one server-side
  // reader (SERVER_PANELS `mactables`, reads/mactables.go).
  // =================================================================

  // s._mactables = { data, ... }
  // data = { aging: { seconds, min, max }, reserved: [{ key, mac,
  //   frameType: 'all' | 'ethernet-v2' | 'llc' | 'llc-snap', protocol, action }] }

  const FRAME_TYPES = [['ethernet-v2', 'Ethernet V2', 4], ['llc', 'LLC', 4], ['llc-snap', 'LLC-SNAP', 10], ['all', 'All', 0]];
  const frameWord = (t) => (FRAME_TYPES.find((x) => x[0] === t) || [t, t])[1];
  // The reserved addresses the switch takes: 01:80:c2:00:00:00 to :2f.
  const RESERVED_MACS = Array.from({ length: 48 }, (_, i) => '01:80:c2:00:00:' + (i < 16 ? '0' : '') + i.toString(16));

  function paintAgingPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'mactables', 'the aging time');
    if (!d) return;
    const a = d.aging || {};
    const lo = a.min == null ? 10 : a.min, hi = a.max == null ? 375 : a.max;
    mountSettings(body, s, p, 'aging:rows', [
      settingRow('aging', 'Aging Time', 'How long the switch keeps a learned address that sends nothing. Range: ' + lo + ' to ' + hi + ' seconds. Default: 300.',
        a.seconds == null ? { v: 'Not reported' } : { cellNode: numberSet(a.seconds, lo, hi, (v, btn) => panelWrite('mactables', btn, s, '/api/mac-tables/aging',
          { seconds: Number(v) }, 'Set the aging time'), 'Aging time', 'sec'), sig: 'aging:' + a.seconds + ':' + lo + ':' + hi })
    ]);
  }

  // The reserved address form: a new row's address, frame type and protocol,
  // or an existing row's action alone.
  function reservedTab(s, row) {
    return { label: 'Reserved MAC Address', fill: (pane) => {
      const sec = formSection(row ? 'Reserved MAC address ' + row.mac : 'New reserved MAC address');
      const mac = selectInput(RESERVED_MACS.map((m) => ({ value: m, label: m })), row ? row.mac : '01:80:c2:00:00:0f');
      mac.setAttribute('aria-label', 'MAC Address');
      if (row) mac.disabled = true;
      sec.body.appendChild(field('MAC Address', mac));
      const proto = textInput(row && row.protocol ? row.protocol : '', '0x88cc');
      proto.setAttribute('aria-label', 'Protocol, in hexadecimal'); proto.size = 14;
      const frame = radioPick(FRAME_TYPES.map(([value, label]) => ({ value, label })), row ? row.frameType : 'all', 'Frame Type');
      const protoField = field('Protocol (hexadecimal)', proto);
      const fit = () => {
        const t = FRAME_TYPES.find((x) => x[0] === frame.value());
        protoField.hidden = !t || !t[2];
        if (t) proto.maxLength = t[2] + 2;
      };
      frame.onChange(fit);
      sec.body.appendChild(field('Frame Type', frame.node));
      sec.body.appendChild(protoField);
      if (row) { frame.node.querySelectorAll('input').forEach((i) => { i.disabled = true; }); proto.disabled = true; }
      fit();
      const action = radioPick([{ value: 'bridge', label: 'Bridge' }, { value: 'discard', label: 'Discard' }], row ? row.action : 'discard', 'Action');
      sec.body.appendChild(field('Action', action.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Set action' : 'Add reserved MAC address');
      apply.addEventListener('click', (e) => {
        const body = { mac: mac.value, frameType: frame.value(), action: action.value() };
        if (!protoField.hidden) body.protocol = proto.value.trim();
        panelWrite('mactables', e.currentTarget, s, row ? '/api/mac-tables/reserved/change' : '/api/mac-tables/reserved', body,
          row ? 'Change the reserved MAC address' : 'Add a reserved MAC address', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Bridge forwards these frames like any other; discard drops them at every port. Frames of a protocol the switch runs itself, such as LLDP or STP, still reach that protocol.'));
    } };
  }

  function paintReservedPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'mactables', 'the reserved MAC addresses');
    if (!d) return;
    const list = d.reserved || [];
    if (!s._ktReconcile) {
      body.appendChild(subHead('Reserved MAC Address Table', '', s.target ? [headBtn('+ Add reserved MAC address', () => openTabbedPopout(s, 'Add reserved MAC address', [reservedTab(s, null)], []))] : []).node);
    }
    mountInto(body, s, p, 'reserved:list', ['MAC Address', 'Frame Type', 'Protocol', 'Action', ''], list.map((r) => ({
      key: 'rm:' + r.key,
      cells: [{ v: r.mac, mono: true }, { v: frameWord(r.frameType) }, { v: r.protocol || '', mono: true },
        { pill: r.action === 'discard' ? 'warn' : 'idle', v: r.action === 'discard' ? 'Discard' : 'Bridge' },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Reserved MAC address ' + r.mac, [reservedTab(s, r)], []), null, 'Change this row’s action'),
          actBtnConfirm('Delete', (e) => panelWrite('mactables', e.currentTarget, s, '/api/mac-tables/reserved/delete',
            { mac: r.mac, frameType: r.frameType, protocol: r.protocol }, 'Delete reserved MAC address ' + r.mac), 'danger', 'Delete this row')]), sig: 'rm:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._rmNone = el('div', 'card-sub', 'No reserved MAC address rule yet. Frames to these addresses get the switch’s default handling.'); body.appendChild(p._rmNone); }
    if (p._rmNone) p._rmNone.hidden = list.length > 0;
  }
