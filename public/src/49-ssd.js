  // =================================================================
  // 49-ssd.js: the switch's Security > Secure Sensitive Data Management
  // pages, Properties and SSD Rules: what each user may read of the switch's
  // passwords and keys, by the way they come in. Drawn from the `advsec`
  // reader (reads/ssd.go). The switch applies its rules to this app too: it
  // shows and changes them only when the app comes in over SNMPv3 with
  // privacy (docs/SWITCH-NOTES.md, "SSD over SNMP").
  // =================================================================

  const SSD_USERS = { user: 'Specific User', default: 'Default User (cisco)', level15: 'Level 15', all: 'All' };
  const SSD_CHANNELS = { secure: 'Secure', insecure: 'Insecure', 'secure-xml-snmp': 'Secure XML SNMP', 'insecure-xml-snmp': 'Insecure XML SNMP' };
  const SSD_PERMITS = { exclude: 'Exclude', plaintext: 'Plaintext Only', encrypted: 'Encrypted Only', both: 'Both' };
  const SSD_READS = { exclude: 'Exclude', encrypted: 'Encrypted', plaintext: 'Plaintext' };
  // What the switch's window leaves to choose: the channels by user (a rule
  // of its own holds the others) and the permissions by channel.
  const ssdChannelsFor = (user) => (user === 'level15' ? ['insecure-xml-snmp'] : (user === 'all' ? ['secure-xml-snmp'] : Object.keys(SSD_CHANNELS)));
  const ssdPermitsFor = (ch) => (/xml/.test(ch) ? ['exclude', 'plaintext'] : ['encrypted', 'both']);
  const ssdReadsFor = (permit) => (permit === 'both' ? ['encrypted', 'plaintext'] : [permit]);
  const ssdPick = (words, keys) => keys.map((k) => ({ value: k, label: words[k] }));

  // Said when a change could take these pages away from the app: a rule for
  // the channel it comes in by that lets plaintext through now and would not.
  function ssdCuts(s, rule, permission) {
    const mine = sessionHasPrivacy(s) ? 'secure-xml-snmp' : 'insecure-xml-snmp';
    if (rule.channel !== mine || permission === 'plaintext' || rule.permission !== 'plaintext') return '';
    const user = ((s.target || {}).v3 || {}).username;
    if (rule.userType === 'user' && rule.name !== user) return '';
    return 'This app comes in by ' + SSD_CHANNELS[mine] + ': it may no longer see or change the SSD pages.';
  }

  // Shut out: how to get in, in one sentence.
  function ssdNotShared(s, body) {
    const n = el('div', 'card-sub', 'The switch shows its SSD settings only to a protected connection: connect this app over SNMPv3 with authentication and privacy to see and change them here. ');
    n.appendChild(openPageLink(s, 'connection'));
    body.appendChild(n);
  }

  function paintSsdPropsPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the SSD settings');
    if (!d) return;
    const x = d.ssd || {};
    if (gateMoved(s, p, 'ssd', !!x.shared)) return;
    if (!x.shared) { if (!s._ktReconcile) ssdNotShared(s, body); return; }
    if (!s._ktReconcile) body.appendChild(subHead('Persistent Settings').node);
    const words = [{ value: 'unrestricted', label: 'Unrestricted' }, { value: 'restricted', label: 'Restricted' }];
    mountSettings(body, s, p, 'ssd:props', [
      settingRow('pass', 'Configuration File Passphrase Control', 'Unrestricted puts the passphrase in a configuration file, so another switch can read the file\u2019s encrypted passwords and keys. Restricted leaves it out.',
        x.passphraseControl == null ? { v: 'Not reported' } : {
          cellNode: choiceSet(words, x.passphraseControl, (v, btn) => asWrite(s, btn, '/api/advsec/ssd', { control: v }, 'Set the passphrase control'), 'Configuration File Passphrase Control',
            x.passphraseControl === 'unrestricted' ? { confirm: { explain: 'A configuration file saved from now on can only be restored on a switch that has the same passphrase.' } } : {}),
          sig: 'p:' + x.passphraseControl }),
      settingRow('integ', 'Configuration File Integrity Control', 'The switch checks that a configuration file was not changed. Turn it on or off on the switch\u2019s own web page.', { v: asOn(x.integrity) })
    ]);
  }

  function ssdRuleTab(s, p, row) {
    return { label: 'SSD Rule', fill: (pane) => {
      const sec = formSection(row ? 'Rule' : 'New rule');
      const name = textInput(row ? row.name : '', '');
      name.maxLength = 20; name.size = 20; name.setAttribute('aria-label', 'User name');
      const user = radioPick([{ value: 'user', label: SSD_USERS.user, extra: name }].concat(ssdPick(SSD_USERS, ['default', 'level15', 'all'])), row ? row.userType : 'user', 'User');
      sec.body.appendChild(field('User', user.node));
      // The three choices each follow from the one before, and are drawn
      // again as it moves.
      const now = { channel: row ? row.channel : 'secure', permission: row ? row.permission : 'encrypted', readMode: row ? row.readMode : 'encrypted' };
      const part = (k, words, label, next) => {
        const box = el('div');
        sec.body.appendChild(field(label, box));
        return (keys, fixed) => {
          if (keys.indexOf(now[k]) < 0) now[k] = keys[0];
          clear(box);
          const pick = radioPick(ssdPick(words, keys), now[k], label);
          if (fixed) pick.node.querySelectorAll('input').forEach((i) => { i.disabled = true; });
          box.appendChild(pick.node);
          pick.onChange(() => { now[k] = pick.value(); if (next) next(); });
        };
      };
      let permission; let readMode;
      const channel = part('channel', SSD_CHANNELS, 'Channel', () => permission(ssdPermitsFor(now.channel)));
      permission = part('permission', SSD_PERMITS, 'Read Permission', () => readMode(ssdReadsFor(now.permission)));
      readMode = part('readMode', SSD_READS, 'Default Read Mode');
      if (row) {
        user.node.querySelectorAll('input').forEach((i) => { i.disabled = true; });
        channel([row.channel], true);
      } else user.onChange(() => channel(ssdChannelsFor(user.value())));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(row ? 'Apply' : 'Add SSD rule');
      // A new rule can shut the app out as well as a changed one.
      const cuts = () => ssdCuts(s, row || { userType: user.value(), name: name.value.trim(), channel: now.channel, permission: 'plaintext' }, now.permission);
      withConfirm(apply, (e) => {
        const way = { permission: now.permission, readMode: now.readMode };
        if (row) { asWrite(s, e.currentTarget, '/api/advsec/ssd/rule/change', Object.assign({ rule: row.key }, way), 'Change the SSD rule', closePopoutOf(pane)); return; }
        const who = { userType: user.value(), channel: now.channel };
        if (who.userType === 'user') {
          who.name = name.value.trim();
          if (!who.name || /\s/.test(who.name)) { toast('Enter the user name, with no spaces.', 'error'); return; }
        }
        if ((p._ssdRules || []).some((r) => r.userType === who.userType && r.channel === who.channel && r.name === (who.name || ''))) { toast('There is a rule for this user and channel: edit that one.', 'error'); return; }
        asWrite(s, e.currentTarget, '/api/advsec/ssd/rule', Object.assign(who, way), 'Add an SSD rule', closePopoutOf(pane));
      }, { when: () => !!cuts(), explain: cuts, danger: true });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A channel is how the user comes in. Secure: the console, SSH and HTTPS. Insecure: Telnet and HTTP. Secure XML SNMP: SNMPv3 with privacy. Insecure XML SNMP: any other SNMP.'));
    } };
  }

  function paintSsdRulesPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the SSD rules');
    if (!d) return;
    const x = d.ssd || {};
    const rules = x.rules || [];
    const changed = rules.filter((r) => r.changed);
    p._ssdRules = rules;
    if (gateMoved(s, p, 'ssdr', [!!x.shared, changed.map((r) => r.key), !!x.partial])) return;
    if (!x.shared) { if (!s._ktReconcile) ssdNotShared(s, body); return; }
    const restore = (e, payload, label) => asWrite(s, e.currentTarget, '/api/advsec/ssd/rule/restore', payload, label);
    if (!s._ktReconcile) {
      let all = null;
      if (changed.length) {
        all = el('button', 'btn head-btn', 'Restore All Rules to Default'); all.type = 'button';
        withConfirm(all, (e) => restore(e, { all: true }, 'Restore the SSD rules'), { danger: true,
          explain: changed.map((r) => ssdCuts(s, r, '')).find(Boolean) || 'The switch\u2019s own rules go back to how they came. Rules you added stay.' });
      }
      body.appendChild(subHead('SSD Rules Table', '', [headBtn('+ Add rule', () => asOpen(s, 'Add SSD rule', ssdRuleTab(s, p, null))), all]).node);
      if (x.partial) body.appendChild(el('div', 'card-sub', 'The switch does not list its rules on this connection. These are the ones it comes with; a rule added for one user is not shown.'));
    }
    mountInto(body, s, p, 'ssd:rules', ['User Type', 'User Name', 'Channel', 'Read Permission', 'Default Read Mode', 'Rule Type', ''], rules.map((r) => {
      const cut = ssdCuts(s, r, '');
      return { key: 'ssd:' + r.key,
        cells: [{ v: r.userType === 'user' ? 'Specific' : SSD_USERS[r.userType] || '' }, { v: r.name || '' }, { v: SSD_CHANNELS[r.channel] || '' }, { v: SSD_PERMITS[r.permission] || '' }, { v: SSD_READS[r.readMode] || '' },
          { v: r.isDefault ? 'Default' + (r.changed ? ' *' : '') : 'User Defined' },
          { cellNode: actGroup([
            actBtn('Edit', () => asOpen(s, 'SSD rule', ssdRuleTab(s, p, r)), null, 'Change this rule'),
            r.isDefault ? null : actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/ssd/rule/delete', { rule: r.key }, 'Delete the SSD rule'), 'danger', 'Delete this rule', cut ? { explain: cut } : null),
            r.changed ? actBtnConfirm('Restore To Default', (e) => restore(e, { rule: r.key }, 'Restore the SSD rule'), 'danger', 'Put this rule back as the switch came', cut ? { explain: cut } : null) : null]),
          sig: JSON.stringify(r) + cut }] };
    }));
    if (!s._ktReconcile && changed.length) body.appendChild(el('div', 'card-sub', 'An * marks one of the switch\u2019s own rules that was changed.'));
  }
