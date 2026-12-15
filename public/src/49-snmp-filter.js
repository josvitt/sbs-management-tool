  // =================================================================
  // 49-snmp-filter.js: the switch's SNMP > Notification Filter page: which
  // parts of the MIB a notification filter lets through to the recipients
  // that use it. One card from a server-side reader (SERVER_PANELS
  // `snmpfilters`, reads/snmpfilter.go).
  // =================================================================

  // s._snmpFilters = { data, ... }
  // data = { filters: [{ key, name, subtree, subtreeName, included, mask }] }

  // The switch's "Select from List" choices, in its order (reads.SnmpFilterSubtrees).
  const SNMP_FILTER_SUBTREES = [['system', '1.3.6.1.2.1.1'], ['interfaces', '1.3.6.1.2.1.2'], ['ip', '1.3.6.1.2.1.4'], ['icmp', '1.3.6.1.2.1.5'],
    ['tcp', '1.3.6.1.2.1.6'], ['udp', '1.3.6.1.2.1.7'], ['transmission', '1.3.6.1.2.1.10'], ['snmp', '1.3.6.1.2.1.11'], ['rmon', '1.3.6.1.2.1.16'],
    ['dot1dBridge', '1.3.6.1.2.1.17'], ['rip2', '1.3.6.1.2.1.23'], ['ifMIB', '1.3.6.1.2.1.31'], ['dns', '1.3.6.1.2.1.32'], ['entityMIB', '1.3.6.1.2.1.47'],
    ['radiusMIB', '1.3.6.1.2.1.67'], ['traceRouteMIB', '1.3.6.1.2.1.81'], ['powerEthernetMIB', '1.3.6.1.2.1.105'], ['ipMcastMIB', '1.3.6.1.2.1.168'],
    ['mgmdStdMIB', '1.3.6.1.2.1.185']];

  function snmpFilterTab(s, row) {
    return { label: 'Notification Filter', fill: (pane) => {
      const sec = formSection(row ? 'Filter ' + row.name : 'New filter row');
      const name = textInput(row ? row.name : '', '');
      name.maxLength = 30; name.size = 30; name.setAttribute('aria-label', 'Filter Name');
      if (row) name.disabled = true;
      sec.body.appendChild(field('Filter Name', name));
      const pickList = selectInput(SNMP_FILTER_SUBTREES.map(([n, oid]) => ({ value: oid, label: n })), '1.3.6.1.2.1.1');
      pickList.setAttribute('aria-label', 'Select from List');
      const oid = textInput(row ? row.subtree : '', '1.3.6.1.2.1.1');
      oid.maxLength = 69; oid.size = 30; oid.setAttribute('aria-label', 'Object ID');
      const listed = !row || SNMP_FILTER_SUBTREES.some(([, o]) => o === row.subtree);
      if (row && listed) pickList.value = row.subtree;
      const how = radioPick([{ value: 'list', label: 'Select from List', extra: pickList }, { value: 'oid', label: 'Object ID', extra: oid }],
        listed ? 'list' : 'oid', 'Object ID Subtree');
      if (row) { how.node.querySelectorAll('input, select').forEach((i) => { i.disabled = true; }); }
      sec.body.appendChild(field('Object ID Subtree', how.node));
      const inc = checkPick([{ value: 'on', label: 'Include in filter' }], !row || row.included ? ['on'] : [], 'Include in filter');
      sec.body.appendChild(field('', inc.node));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Add filter row');
      apply.addEventListener('click', (e) => {
        const included = inc.values().length > 0;
        if (row) {
          if (included === !!row.included) { closePopoutOf(pane)(); return; }
          panelWrite('snmpfilters', e.currentTarget, s, '/api/snmp/filter/change', { key: row.key, included }, 'Change filter ' + row.name, closePopoutOf(pane));
          return;
        }
        const subtree = how.value() === 'list' ? pickList.value : oid.value.trim();
        panelWrite('snmpfilters', e.currentTarget, s, '/api/snmp/filter', { name: name.value.trim(), subtree, included }, 'Add a notification filter row', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A filter is one or more object ID subtrees, each included or excluded. A notification recipient that uses the filter gets only the notifications it lets through.'));
    } };
  }

  function paintSnmpFilterPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'snmpfilters', 'the notification filters');
    if (!d) return;
    const all = d.filters || [];
    const names = Array.from(new Set(all.map((r) => r.name))).sort();
    if (p._sfName && names.indexOf(p._sfName) < 0) p._sfName = '';
    if (s._ktReconcile && p._sfNames !== names.join('\n')) { s._ktStructural = true; return; }
    p._sfNames = names.join('\n');
    if (!s._ktReconcile) {
      body.appendChild(subHead('Notification Filter Table', '', s.target ? [headBtn('+ Add filter row', () => openTabbedPopout(s, 'Add notification filter row', [snmpFilterTab(s, null)], []))] : []).node);
      if (names.length > 1) {
        const sel = selectInput([{ value: '', label: 'All filters' }].concat(names.map((n) => ({ value: n, label: n }))), p._sfName || '');
        sel.addEventListener('change', () => { p._sfName = sel.value; repaintPanel(s, p.key); });
        body.appendChild(field('Filter Name equals to', sel));
      }
    }
    const list = all.filter((r) => !p._sfName || r.name === p._sfName);
    mountInto(body, s, p, 'snmpfilter:list', ['Filter Name', 'Object ID Subtree', 'Object ID Subtree Filter', ''], list.map((r) => ({
      key: 'sf:' + r.key,
      cells: [{ v: r.name }, { v: r.subtree + (r.subtreeName ? ' (' + r.subtreeName + ')' : ''), mono: true },
        { pill: r.included ? 'ok' : 'idle', v: r.included ? 'Included' : 'Excluded' },
        { cellNode: actGroup([
          actBtn('Edit', () => openTabbedPopout(s, 'Filter ' + r.name, [snmpFilterTab(s, r)], []), null, 'Include or exclude this subtree'),
          actBtnConfirm('Delete', (e) => panelWrite('snmpfilters', e.currentTarget, s, '/api/snmp/filter/delete', { key: r.key }, 'Delete this filter row'), 'danger', 'Delete this filter row')]),
          sig: 'sf:' + JSON.stringify(r) }]
    })));
    if (!s._ktReconcile) { p._sfNone = el('div', 'card-sub', 'No notification filter yet. Recipients get every notification.'); body.appendChild(p._sfNone); }
    if (p._sfNone) p._sfNone.hidden = list.length > 0;
  }
