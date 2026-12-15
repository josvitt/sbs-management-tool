  // =================================================================
  // 49-acl-if.js: Access Control > IPv4 per Interface ACL, as the switch's
  // own web page has it: pick a port or LAG and see the IPv4 rules in force
  // there, from the list bound to it (rlQosIfPolicyTable) and any list a
  // sign-in put on it (rlQosDynamicAclClientTable). Read-only; the lists
  // are changed on IPv4-Based ACL and bound from a port's ACL tab.
  // =================================================================

  KEYED_PANELS.add('aclif');

  const ACL_DIR_WORDS = { in: 'Ingress', out: 'Egress' };

  // The ports and LAGs, for the picker.
  function aclIfOptions(s) {
    const ids = ((s.health && s.health.interfaces) || []).map((x) => Number(x.index)).filter((i) => i > 0 && i < 2000).sort((x, y) => x - y);
    return ids.map((i) => ({ label: portNameOf(s, i), value: String(i) }));
  }

  // The IPv4 lists on one interface: [{ acl, dir, from }] where from is
  // 'bound' or 'sign-in'.
  function aclIfLists(s, ifIndex) {
    const out = [];
    for (const x of (s._aclOnIf && s._aclOnIf.get(String(ifIndex))) || []) if (!x.v6) out.push({ acl: x.acl, dir: x.dir, from: 'bound' });
    for (const a of (s._aclDynOnIf && s._aclDynOnIf.get(String(ifIndex))) || []) out.push({ acl: a, dir: 'in', from: 'sign-in' });
    return out;
  }

  function paintAclIfPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    if (!s.target) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Add SNMP credentials for this switch first.')); return; }
    if (!s._ktReconcile && (s._aclOnIf === undefined || Date.now() - (s._aclIfAt || 0) > 30000)) {
      s._aclIfAt = Date.now();
      if (!aclLoaded(s)) ensureAclLoaded(s);
      aclUseRefresh(s);
    }
    const opts = aclIfOptions(s);
    if (opts.length && !opts.some((o) => o.value === p._aclIf)) p._aclIf = opts[0].value;
    const ready = aclLoaded(s) && s._aclOnIf !== undefined;
    const lists = ready ? aclIfLists(s, p._aclIf) : [];
    const shape = (ready ? (s._aclOnIf === null ? 'error' : 'ready') : 'wait') + '|' + opts.length + '|' + p._aclIf + '|' + lists.length;
    if (gateMoved(s, p, 'aclif', shape)) return;
    if (!opts.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch reports no ports.')); return; }
    if (!s._ktReconcile) {
      const sel = selectInput(opts, p._aclIf);
      sel.setAttribute('aria-label', 'Interface');
      sel.addEventListener('change', () => { p._aclIf = sel.value; repaintPanel(s, p.key); });
      body.appendChild(field('Interface equals to', sel));
    }
    if (!ready) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Waiting for data…')); return; }
    if (s._aclOnIf === null) { if (!s._ktReconcile) body.appendChild(el('div', 'panel-err', 'Could not read which lists the ports use.')); return; }
    const name = portNameOf(s, p._aclIf);
    if (!lists.length) {
      if (!s._ktReconcile) {
        const none = el('div', 'card-sub', 'No IPv4 access list filters ' + name + '. A list is put on a port from the port’s ACL tab, or on a VLAN from VLAN Settings. ');
        none.appendChild(openPageLink(s, 'acl'));
        body.appendChild(none);
      }
      return;
    }
    const model = aclModel(s.health);
    const rows = [];
    for (const x of lists) {
      const acl = model.byIdx.get(x.acl);
      const aclName = acl ? acl.name : 'list ' + x.acl;
      const where = ACL_DIR_WORDS[x.dir] + (x.from === 'sign-in' ? ' (from a sign-in)' : '');
      if (!acl || !acl.aceList.length) {
        rows.push({ key: 'ai:' + x.acl + ':' + x.dir + ':none', cells: [{ v: aclName, mono: true }, { v: where }, { v: '' }, { v: acl ? 'No rules' : 'Not read' }, { v: '' }, { v: '' }, { v: '' }, { v: '' }] });
        continue;
      }
      for (const ace of acl.aceList) {
        const v = aclRuleView(ace, model.tupleMap);
        rows.push({ key: 'ai:' + x.acl + ':' + x.dir + ':' + ace.idx, cells: [
          { v: aclName, mono: true }, { v: where }, { v: String(ace.idx) },
          { cellNode: el('span', 'pill ' + (v.isPermit ? 'good' : 'idle'), v.action), sig: 'a:' + v.action },
          { v: v.proto }, { v: v.src }, { v: v.dst }, { v: v.extra.join(', ') || '—' }] });
      }
    }
    mountInto(body, s, p, 'aclif:' + p._aclIf, ['ACL Name', 'Direction', 'Priority', 'Action', 'Protocol', 'Source', 'Destination', 'Other'], rows);
    if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The rules are checked in priority order; a packet no rule matches gets the list’s default action. ' +
      'Change the rules on IPv4-Based ACL.'));
  }
