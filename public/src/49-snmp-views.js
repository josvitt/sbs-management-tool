  // =================================================================
  // 49-snmp-views.js: the switch's SNMP > Views page: its table's rows and
  // the Add window. The data comes with the SNMP configuration
  // (17-snmp-config.js draws the page; reads/snmpviews.go reads and writes).
  // =================================================================

  // A view's rows. The switch's own (Default and DefaultSuper) cannot be
  // deleted, as on its page; nor a part this app connects through.
  function snmpViewRows(s, table, editable) {
    return table.map((v) => {
      const cells = [{ v: v.view, mono: true }, { v: v.subtree, mono: true }, { v: v.included ? 'Included' : 'Excluded' }];
      if (editable) {
        const why = v.readOnly ? 'This view is the switch\u2019s own and cannot be deleted.'
          : (v.inUse && v.included ? 'This app connects to the switch through this view, so it cannot be deleted here.' : '');
        if (why) {
          const b = actBtn('Delete', () => {}, 'danger', why);
          b.disabled = true;
          cells.push({ cellNode: actGroup([b]), sig: 'locked' });
        } else {
          const users = v.usedBy || [];
          const del = snmpDeleteCell(s, 'Delete view', 'view-delete-apply', { key: v.key }, ['views'], 'Delete this part of the view',
            users.length ? { explain: 'Used by ' + users.join(', ') + ': what they may ' + (v.included ? 'see or change' : 'not see or change') + ' in this subtree changes at once.' } : null);
          del.sig = 'del:' + users.join('|') + v.included;
          cells.push(del);
        }
      }
      return { key: 'view:' + (v.key ? v.key.index : v.view + ':' + v.subtree), cells };
    });
  }

  // Add, with the fields of the switch's window in its order.
  function openSnmpViewForm(s) {
    snmpForm(s, 'Add view', 'View', (pane, close) => {
      const form = el('div', 'snmp-form acl-form');
      const sec = formSection('View');
      const name = textInput('', '');
      name.maxLength = 30; name.size = 30; name.setAttribute('aria-label', 'View Name');
      sec.body.appendChild(field('View Name', name));
      const list = selectInput(SNMP_FILTER_SUBTREES.map(([n, oid]) => ({ value: oid, label: n })), '1.3.6.1.2.1.1');
      list.setAttribute('aria-label', 'Select from list');
      const oid = textInput('', '1.3.6.1.2.1.1');
      oid.maxLength = 69; oid.size = 30; oid.setAttribute('aria-label', 'User Defined');
      const how = radioPick([{ value: 'list', label: 'Select from list', extra: list }, { value: 'oid', label: 'User Defined', extra: oid }], 'list', 'Object ID Subtree');
      sec.body.appendChild(field('Object ID Subtree', how.node));
      const inc = checkPick([{ value: 'on', label: 'Include in view' }], ['on'], 'Include in view');
      sec.body.appendChild(field('', inc.node));
      form.appendChild(sec.sec);
      const { actions, apply, msg } = applyActions('Add view');
      apply.addEventListener('click', (ev) => {
        clear(msg);
        const view = name.value.trim();
        const subtree = how.value() === 'list' ? list.value : oid.value.trim();
        if (!view || /\s/.test(view)) { msg.appendChild(errLine('Enter a view name, with no spaces.')); return; }
        if (!/^\.?1(\.(\d+|\*))*$/.test(subtree)) { msg.appendChild(errLine('Enter an object ID that starts with 1, like 1.3.6.1.2.1.1. A * stands for any number.')); return; }
        snmpSubmit(s, ev, msg, 'Add view', 'Adding\u2026', 'view-add-apply', { cfg: { view, subtree, included: inc.values().length > 0 } }, ['views'], close);
      });
      form.appendChild(actions); form.appendChild(msg);
      pane.appendChild(form);
      pane.appendChild(el('div', 'card-sub', 'A view is one or more object ID subtrees, each included or excluded. To change a view, add the same name with another subtree. A group or community then reads and writes only what its views include.'));
      name.focus();
    });
  }
