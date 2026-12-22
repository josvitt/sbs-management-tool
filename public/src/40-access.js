  // =================================================================
  // 40-access.js: Sign-in and HTTPS (Users and access): the sign-in
  // lockout, timeouts and password expiry, sign-in methods, the login
  // banners and the switch's HTTPS certificates.
  // =================================================================

  // A keyed panel with a server-side reader (standard B1 family b2). The
  // data rides every settings read of the server collection as `access`
  // (module-collection.js, switch-access.js).
  //
  // s._access = { data, fetchedAt, loading, liveAt, collected }
  // data = { banners: { motd|login|exec: { text, ssh, telnet, console } } | null,
  //   lockout: { on, attempts, withinSec, blockSec, blocking, blockLeftSec,
  //   accessList, failuresNow } | null, https: { on, port, certificate },
  //   certificates: [{ id, subject, issuer, selfSigned, validFrom, validTo,
  //   valid, whyNot, keyBits, signature, serial, fingerprint }],
  //   ssh: { keyAuth, keyAlone, keys: [{ user, algorithm, type, fingerprint,
  //   bubble, fragments }] },
  //   signIn: { consoleIdleSec, sshIdleSec, telnetIdleSec, webIdleSec,
  //   webHttpsIdleSec, webMaxSec, webHttpsMaxSec, passwordDays, delaySec,
  //   passwordHistory, delayNowSec } | null (each 0 = off),
  //   methods: { ways: [{ way, signIn: { list, methods }, enable }],
  //   commands: [{ action, level, way, list, methods }],
  //   authorizeConsole, authorizeConfig } | null }

  // The sign-in settings, each one number with 0 for off: key, title, what it
  // does, the unit the box takes, seconds per unit, the box's limits (as the
  // server checks them, in the box's unit), and whether it is shown only.
  // In the switch's order: Idle Session Timeout (HTTP, HTTPS, Console,
  // Telnet, SSH), then Login Settings' password aging and history, then its
  // Login Lockdown response delay. SIGNIN_PARTS says which section each is in.
  const SIGNIN_ROWS = [
    ['webIdleSec', 'HTTP session timeout', 'Signs out of the switch\u2019s web page after this long without a click.', 'minutes', 60, 1, 65535],
    ['webHttpsIdleSec', 'HTTPS session timeout', 'The same, over HTTPS.', 'minutes', 60, 1, 65535],
    ['consoleIdleSec', 'Console session timeout', 'Signs out of the console port after this long without typing.', 'minutes', 60, 1, 65535],
    ['telnetIdleSec', 'Telnet session timeout', 'Signs out of a Telnet session after this long without typing.', 'minutes', 60, 1, 65535],
    ['sshIdleSec', 'SSH session timeout', 'Signs out of an SSH session after this long without typing.', 'minutes', 60, 1, 65535],
    ['webMaxSec', 'Web session limit (HTTP)', 'Signs out of the web page this long after signing in, however busy. Read only: the switch says it does not support a limit here (\u201cAbsolute timeout is not supported\u201d).', 'hours', 3600, 1, 168, true],
    ['webHttpsMaxSec', 'Web session limit (HTTPS)', 'The same, over HTTPS. Read only here, for the same reason.', 'hours', 3600, 1, 168, true],
    ['passwordDays', 'Password aging time', 'Local users must choose a new password after this many days.', 'days', 1, 1, 365],
    ['passwordHistory', 'Password history count', 'A new password may not be any of this many earlier ones.', 'passwords', 1, 1, 24],
    ['delaySec', 'Response delay period', 'Makes the next try wait after a failed sign-in, which slows down password guessing.', 'seconds', 1, 1, 10]
  ];
  const IDLE_CHOICES = [1, 5, 10, 30].map((m) => ({ label: m + (m === 1 ? ' minute' : ' minutes'), value: String(m * 60) })).concat([{ label: 'Never', value: '0' }]);
  const SIGNIN_PARTS = { passwordDays: 'login', passwordHistory: 'login', delaySec: 'lockdown' };
  // The switch's Application names.
  const WAY_NAME = { console: 'Console', ssh: 'Secure Telnet (SSH)', telnet: 'Telnet', http: 'HTTP', https: 'Secure HTTP (HTTPS)' };

  // A sign-in setting's value in words: "10 minutes", or what 0 means.
  function signInWords(key, v, unit, per) {
    if (v == null) return 'Not reported';
    if (!v) return key === 'passwordDays' ? 'Never expire' : (key === 'delaySec' || key === 'passwordHistory' ? 'Off' : (/Max/.test(key) ? 'No limit' : 'Never'));
    if (key === 'passwordHistory') return 'The last ' + nOf(v, 'password');
    return unit === 'days' ? nOf(v, 'day') : (v % per === 0 ? nOf(v / per, unit.slice(0, -1)) : durWords(v));
  }

  // One sign-in setting: a box in its unit, 0 for off, then Set.
  function signInTab(s, row) {
    const [key, title, desc, unit, per, min, max] = row;
    return { label: 'Setting', fill: (pane) => {
      const cur = (((s._access.data || {}).signIn) || {})[key];
      const sec = formSection(title);
      const box = numberBox(cur == null ? '' : Math.round(cur / per), 0, max, title + ', in ' + unit);
      sec.body.appendChild(numberField(unit.charAt(0).toUpperCase() + unit.slice(1) + ' (0 for off)', box));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Set');
      apply.addEventListener('click', (e) => panelWrite('access', e.currentTarget, s, '/api/access/signin',
        { setting: key, value: Number(box.value) * per }, 'Set ' + title.toLowerCase(), closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', desc + ' ' + min + ' to ' + max + ' ' + unit + ', or 0 for off.'));
    } };
  }

  // A method list in words: "local users, then RADIUS".
  function methodWords(m) {
    if (!m) return null;
    if (!m.list) return { v: 'Not set' };
    if (!m.methods) return { v: m.list + ' (not listed)', mono: true };
    const none = m.methods.length === 1 && m.methods[0] === 'none';
    return none ? { v: 'No password', pill: 'warn' } : { v: m.methods.join(', then ') };
  }

  // Management Access Authentication, laid out as the switch's page: one
  // Application at a time, its Authorization, and its methods moved between
  // Optional Methods and Selected Methods, then Apply and Cancel.
  // What is picked but not applied waits in s._mgmtAuth = { way, methods,
  // authorization, rev }: null is what the switch has, and rev counts the
  // times the picks were dropped, so the rows are drawn again.
  const MGMT_WAYS = ['console', 'telnet', 'ssh', 'http', 'https'];
  // The switch's methods in its order, by the words the server reports.
  const SIGNIN_METHODS = [['local users', 'Local'], ['RADIUS', 'RADIUS'], ['TACACS+', 'TACACS+'], ['none', 'None']];
  const methodLabel = (m) => (SIGNIN_METHODS.find(([v]) => v === m) || [m, sentenceCase(m)])[1];
  // The switch tries nothing after these two.
  const endsList = (m) => m === 'local users' || m === 'none';

  // The application on the page: what the switch has and what is picked.
  function mgmtAuthNow(s, me) {
    const ways = MGMT_WAYS.map((k) => me.ways.find((w) => w.way === k)).filter((w) => w && w.signIn);
    const pick = s._mgmtAuth || (s._mgmtAuth = { way: null, methods: null, authorization: null, rev: 0 });
    const w = ways.find((x) => x.way === pick.way) || ways[0];
    if (!w) return null;
    const has = { methods: w.signIn.methods || [], authorization: !!w.signIn.authorization };
    const methods = pick.methods || has.methods;
    const authorization = pick.authorization == null ? has.authorization : pick.authorization;
    return { ways, w, has, methods, authorization, changed: methods.join() !== has.methods.join() || authorization !== has.authorization };
  }

  function paintMgmtAuth(s, body, p, me) {
    const at = mgmtAuthNow(s, me);
    if (!at) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its sign-in methods.')); return; }
    const pick = s._mgmtAuth;
    const now = () => mgmtAuthNow(s, (s._access.data || {}).methods || me);
    const sync = () => { const n = now(); if (p._maBtns) for (const b of p._maBtns) b.disabled = !n.changed; };
    const drop = (way) => { pick.way = way; pick.methods = null; pick.authorization = null; pick.rev += 1; reconcilePanelInPlace(s, p); };

    const app = selectInput(at.ways.map((w) => ({ label: WAY_NAME[w.way], value: w.way })), at.w.way);
    app.setAttribute('aria-label', 'Application');
    app.addEventListener('change', () => drop(app.value));
    const appCtl = el('span', 'set-ctl'); appCtl.appendChild(app);

    const authz = checkPick([{ value: 'on', label: 'Enable' }], at.authorization ? ['on'] : [], 'Authorization');
    authz.node.addEventListener('change', () => { pick.authorization = authz.values().length > 0; sync(); });

    const lists = movePick('Optional Methods', 'Selected Methods', SIGNIN_METHODS.map(([v]) => v), at.methods, methodLabel, {
      // Local and None stay last, where the switch looks at them.
      add: (have, m) => { const end = have.findIndex(endsList); return endsList(m) || end < 0 ? have.concat(m) : have.slice(0, end).concat(m, have.slice(end)); },
      onChange: (list) => { pick.methods = list; sync(); }
    });

    const sig = [at.w.way, pick.rev, JSON.stringify(at.has)].join('|');
    mountSettings(body, s, p, 'access:mgmtauth', [
      settingRow('application', 'Application', 'The way of signing in that these settings are for.', { cellNode: appCtl, sig: at.ways.map((w) => w.way).join() }),
      settingRow('authorization', 'Authorization', 'The RADIUS or TACACS+ server also decides what the user may do. Off: it only checks who they are.', { cellNode: authz.node, sig: 'z' + sig }),
      settingRow('methods', 'Methods', 'Tried from the top. The switch goes on to the next one only when no server answers, and tries nothing after Local or None.' +
        (/^http/.test(at.w.way) ? '' : ' Apply also sets these for enable, where Local is the enable password.'), { cellNode: lists, sig: 'm' + sig })
    ]);

    // Apply and Cancel are made again with the rows, so an armed Apply never
    // outlives the picks it was armed for.
    if (!s._ktReconcile) { p._maActs = el('div'); p._maSig = null; body.appendChild(p._maActs); }
    if (p._maActs && p._maSig !== sig) {
      p._maSig = sig;
      clear(p._maActs);
      const cancel = el('button', 'btn btn-small', 'Cancel'); cancel.type = 'button';
      const { actions, apply } = applyActions('Apply', { extra: [cancel] });
      cancel.addEventListener('click', () => drop(now().w.way));
      const last = () => { const m = now().methods; return m[m.length - 1]; };
      withConfirm(apply, (e) => {
        const n = now();
        if (!n.methods.length) { toast('Move at least one method to Selected Methods.', 'error'); return; }
        panelWrite('access', e.currentTarget, s, '/api/access/methods', { way: n.w.way, methods: n.methods, authorization: n.authorization },
          'Set the sign-in methods', () => { pick.methods = null; pick.authorization = null; pick.rev += 1; });
      }, {
        label: 'Apply', danger: true, when: () => now().methods.length > 0 && last() !== 'local users',
        explain: () => (last() === 'none'
          ? (now().methods.length > 1 ? 'If no server answers, anyone can sign in this way without a password.' : 'Anyone can sign in this way without a password.')
          : 'If no server answers, nobody can sign in this way. Put Local last to keep a way in.') });
      p._maBtns = [apply, cancel];
      p._maActs.appendChild(actions);
    }
    sync();
  }

  // Command authorization and accounting in one line each: which methods, on
  // which ways in; then whether authorization also covers the console port
  // and configuration mode (me: the methods read).
  function commandWords(me) {
    const cmds = me.commands || [];
    const out = [];
    for (const action of ['authorization', 'accounting']) {
      const by = new Map();
      for (const c of cmds.filter((x) => x.action === action)) {
        const k = (c.methods || ['list ' + (c.list || 'not set')]).join(', then ');
        if (!by.has(k)) by.set(k, new Set());
        by.get(k).add(WAY_NAME[c.way] || c.way);
      }
      if (!by.size) continue;
      const parts = Array.from(by, ([m, ways]) => (m === 'none' ? 'none' : m) + ' (' + Array.from(ways).join(', ') + ')');
      out.push('Command ' + action + ': ' + parts.join('; ') + '.');
    }
    const also = [me.authorizeConsole && 'the console port', me.authorizeConfig && 'configuration mode'].filter(Boolean);
    // Only worth saying where authorization asks a server at all.
    const asks = cmds.some((c) => c.action === 'authorization' && c.methods && !(c.methods.length === 1 && c.methods[0] === 'none'));
    if (asks && (me.authorizeConsole != null || me.authorizeConfig != null)) {
      out.push(also.length ? 'Authorization also covers ' + also.join(' and ') + '.' : 'Authorization does not cover the console port or configuration mode.');
    }
    return out.join(' ');
  }

  const BANNER_KINDS = [
    ['login', 'Login banner', 'Shown before the user name prompt.'],
    ['motd', 'Message of the day', 'Shown as soon as someone connects, before the login banner.'],
    ['exec', 'Welcome banner', 'Shown once someone has signed in.']
  ];
  const BANNER_WAYS = [['ssh', 'SSH'], ['telnet', 'Telnet'], ['console', 'Console']];

  // The lockout's settings: failures, window and block, then Turn on.
  function lockoutTab(s) {
    return { label: 'Lockout', fill: (pane) => {
      const lo = ((s._access.data || {}).lockout) || {};
      const sec = formSection('Block sign-ins after failures');
      const attempts = numberBox(lo.on ? lo.attempts : 5, 1, 100, 'Triggering attempts');
      const within = numberBox(lo.on ? lo.withinSec : 60, 1, 3600, 'Triggering interval, in seconds');
      const block = numberBox(lo.on ? lo.blockSec : 300, 1, 65535, 'Quiet period length, in seconds');
      // In the switch's order: quiet period, then what triggers it.
      sec.body.appendChild(numberField('Quiet period length (seconds)', block, 300));
      sec.body.appendChild(numberField('Triggering attempts', attempts, 4));
      sec.body.appendChild(numberField('Triggering interval (seconds)', within, 60));
      // The GUI's Quiet Period Access Profile: who may still sign in while it blocks.
      const rules = ((((s._system || {}).data || {}).access || {}).mgmtAcl || {}).rules || [];
      const names = Array.from(new Set(['console-only'].concat(rules.map((r) => r.list), lo.accessList ? [lo.accessList] : []))).filter(Boolean);
      const profile = selectInput(names.map((n) => ({ label: n === 'console-only' ? 'console-only (the console port alone)' : n, value: n })),
        lo.accessList || 'console-only');
      sec.body.appendChild(field('Quiet period access profile', profile));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions(lo.on ? 'Change lockout' : 'Turn lockout on');
      apply.addEventListener('click', (e) => panelWrite('access', e.currentTarget, s, '/api/access/lockout',
        Object.assign({ on: true, attempts: Number(attempts.value), withinSec: Number(within.value), blockSec: Number(block.value) },
          profile.value !== (lo.accessList || 'console-only') ? { accessList: profile.value } : {}),
        'Set the sign-in lockout', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Counts failures from every user and address together. While it blocks, the switch lets in only what the quiet period access profile allows.'));
    } };
  }

  // One banner's text, with Set and Clear.
  function bannerTab(s, kind, title, desc) {
    return { label: 'Text', fill: (pane) => {
      const b = (((s._access.data || {}).banners) || {})[kind] || {};
      const sec = formSection(title + ': ' + desc.charAt(0).toLowerCase() + desc.slice(1, -1));
      const box = el('textarea'); box.rows = 8; box.value = b.text || ''; box.spellcheck = false;
      box.maxLength = 2000; box.setAttribute('aria-label', title + ' text');
      const f = field('Text, up to 2,000 characters', box, 'snmp-field field-wide');
      sec.body.appendChild(f);
      pane.appendChild(sec.sec);
      const clearBtn = el('button', 'btn btn-small', 'Clear'); clearBtn.type = 'button';
      withConfirm(clearBtn, (e) => panelWrite('access', e.currentTarget, s, '/api/access/banner', { banner: kind, text: '' }, 'Clear the banner', closePopoutOf(pane)),
        { label: 'Clear', danger: true, confirmText: 'Tap again to clear', explain: 'Removes this banner’s text from the switch.' });
      const { actions, apply } = applyActions('Set banner', { extra: [b.text ? clearBtn : null] });
      apply.addEventListener('click', (e) => panelWrite('access', e.currentTarget, s, '/api/access/banner', { banner: kind, text: box.value },
        'Set the banner', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Shown as typed, line by line. The switch replaces the whole text each time.'));
    } };
  }

  // A new self-signed certificate in one slot.
  function certificateTab(s, id, inUse) {
    return { label: 'New certificate', fill: (pane) => {
      const d = s._access.data || {};
      const cur = (d.certificates || []).find((c) => c.id === id) || {};
      const sec = formSection('Certificate ' + id);
      const cn = textInput(cur.subject && cur.subject.CN && cur.subject.CN !== '0.0.0.0' ? cur.subject.CN : (s.target && s.target.host) || '', 'switch address or name');
      const org = textInput((cur.subject && cur.subject.O) || '', 'optional');
      const country = textInput((cur.subject && cur.subject.C) || '', 'US'); country.size = 3; country.maxLength = 2;
      const days = numberBox(730, 30, 3650, 'Days valid');
      const bits = selectInput([{ label: '2048 bits', value: '2048' }, { label: '3072 bits', value: '3072' }], String(cur.keyBits === 3072 ? 3072 : 2048));
      sec.body.appendChild(field('Common name', cn));
      sec.body.appendChild(field('Organization', org));
      sec.body.appendChild(field('Country (two letters)', country));
      sec.body.appendChild(numberField('Days valid', days));
      sec.body.appendChild(field('Key size', bits));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Make certificate');
      const run = (e) => panelWrite('access', e.currentTarget, s, '/api/access/certificate', {
        id, commonName: cn.value.trim(), organization: org.value.trim(), country: country.value.trim(),
        days: Number(days.value), keyBits: Number(bits.value), inUse
      }, 'Make the certificate', closePopoutOf(pane));
      // Always two taps: the old key cannot be got back.
      withConfirm(apply, run, { label: 'Make certificate', danger: true, confirmText: 'Tap again to replace it',
        explain: 'A new key replaces certificate ' + id + '’s for good.' + (inUse ? ' HTTPS uses this one, so browsers will warn about the new certificate.' : '') });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'The switch makes a new RSA key and signs the certificate itself, which takes it a few seconds. ' +
        'The validity starts from the switch’s clock, so set the clock first.'));
    } };
  }

  // A signing request (CSR) for the key already in the slot, to take to a CA.
  // The slot's key and certificate stay as they are; the request text shows
  // here to copy or save.
  function certificateRequestTab(s, id) {
    return { label: 'Signing request', fill: (pane) => {
      const d = s._access.data || {};
      const cur = (d.certificates || []).find((c) => c.id === id) || {};
      const sec = formSection('Ask a CA to sign certificate ' + id + '’s key');
      const cn = textInput(cur.subject && cur.subject.CN && cur.subject.CN !== '0.0.0.0' ? cur.subject.CN : (s.target && s.target.host) || '', 'switch address or name');
      const org = textInput((cur.subject && cur.subject.O) || '', 'optional');
      const country = textInput((cur.subject && cur.subject.C) || '', 'US'); country.size = 3; country.maxLength = 2;
      cn.setAttribute('aria-label', 'Common name'); org.setAttribute('aria-label', 'Organization'); country.setAttribute('aria-label', 'Country');
      sec.body.appendChild(field('Common name', cn));
      sec.body.appendChild(field('Organization', org));
      sec.body.appendChild(field('Country (two letters)', country));
      pane.appendChild(sec.sec);
      const out = el('div');
      const { actions, apply } = applyActions('Make signing request');
      apply.addEventListener('click', (e) => panelWrite('access', e.currentTarget, s, '/api/access/certificate/request', {
        id, commonName: cn.value.trim(), organization: org.value.trim(), country: country.value.trim()
      }, 'Make the signing request', (r) => {
        clear(out);
        const box = el('textarea'); box.rows = 10; box.readOnly = true; box.spellcheck = false; box.value = (r && r.request) || '';
        box.setAttribute('aria-label', 'Signing request');
        out.appendChild(field('Signing request: give this to your CA', box, 'snmp-field field-wide'));
        const save = el('button', 'btn btn-small', 'Save as file'); save.type = 'button';
        save.addEventListener('click', () => download(safeHost(s.target && s.target.host) + '-certificate-' + id + '.csr', box.value));
        const copy = el('button', 'btn btn-small', 'Copy'); copy.type = 'button';
        copy.addEventListener('click', () => { if (navigator.clipboard) navigator.clipboard.writeText(box.value).then(() => toast('Copied.', 'ok'), () => {}); });
        const row = el('div', 'snmp-form-actions'); row.appendChild(save); row.appendChild(copy);
        out.appendChild(row);
      }));
      pane.appendChild(actions);
      pane.appendChild(out);
      pane.appendChild(el('div', 'card-sub', 'The request carries the public half of the key certificate ' + id + ' holds now. Nothing on the switch changes. ' +
        'Making a new certificate on the first tab replaces that key, so a request made before it can no longer be used.'));
    } };
  }

  // A certificate the CA signed, pasted in, for the key in this slot.
  function certificateImportTab(s, id, inUse) {
    return { label: 'Install signed', fill: (pane) => {
      const sec = formSection('Install a certificate your CA signed');
      const box = el('textarea'); box.rows = 10; box.spellcheck = false; box.placeholder = '-----BEGIN CERTIFICATE-----\n…\n-----END CERTIFICATE-----';
      box.setAttribute('aria-label', 'Signed certificate');
      sec.body.appendChild(field('Signed certificate (PEM)', box, 'snmp-field field-wide'));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Install certificate');
      const run = (e) => panelWrite('access', e.currentTarget, s, '/api/access/certificate/import',
        { id, certificate: box.value, inUse }, 'Install the certificate', closePopoutOf(pane));
      if (inUse) withConfirm(apply, run, { label: 'Install certificate', danger: true, confirmText: 'Tap again to install',
        explain: 'HTTPS uses certificate ' + id + ', so the switch’s web page switches to the new certificate at once.' });
      else apply.addEventListener('click', run);
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'It must be signed from this slot’s signing request: a certificate for any other key is refused. ' +
        'Only the first certificate in the text is installed; your browsers need to trust the CA that signed it.'));
    } };
  }

  // The SSH server's algorithm kinds, with every algorithm the switch knows
  // (switch-access.js SSH_ALGORITHMS), strongest first.
  const SSH_KINDS = [
    ['enc', 'Encryption', ['aes256-gcm@openssh.com', 'aes128-gcm@openssh.com', 'chacha20-poly1305@openssh.com', 'aes256-ctr', 'aes192-ctr', 'aes128-ctr']],
    ['mac', 'Integrity (MAC)', ['hmac-sha2-512', 'hmac-sha2-256', 'hmac-sha1']],
    ['kex', 'Key exchange', ['diffie-hellman-group16-sha512', 'diffie-hellman-group14-sha1']],
    ['hostkey', 'Host key signature', ['rsa-sha2-512', 'rsa-sha2-256', 'ssh-rsa', 'ssh-dss']]
  ];
  const SSH_SHORT = (n) => String(n).replace('@openssh.com', '');

  // Which algorithms of one kind the switch offers: a box each. Ones kept
  // stay in the switch's order; ones added go after them.
  function sshAlgorithmsTab(s, kind, label, now, old) {
    return { label, fill: (pane) => {
      const all = (SSH_KINDS.find(([k]) => k === kind) || [])[2] || [];
      const sec = formSection(label + ' the switch offers');
      const boxes = {};
      const row = el('div', 'dot1x-method-row');
      for (const n of now.concat(all.filter((x) => !now.includes(x)))) {
        const lab = el('label', 'check-label');
        const cb = el('input'); cb.type = 'checkbox'; cb.checked = now.includes(n);
        cb.setAttribute('aria-label', SSH_SHORT(n));
        boxes[n] = cb;
        lab.appendChild(cb); lab.appendChild(el('span', '', SSH_SHORT(n) + (old.includes(n) ? ' (old)' : '')));
        row.appendChild(lab);
      }
      sec.body.appendChild(field('Offered', row, 'snmp-field field-wide'));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Apply');
      apply.addEventListener('click', (e) => {
        const list = Object.keys(boxes).filter((n) => boxes[n].checked);
        if (list.join() === now.join()) { toast('Nothing changed.', 'ok'); return; }
        panelWrite('access', e.currentTarget, s, '/api/access/ssh-algorithms', { kind, list }, 'Set the SSH ' + label.toLowerCase() + ' algorithms', closePopoutOf(pane));
      });
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'A client connects only if it shares at least one algorithm of each kind with the switch. Keep at least one; the app’s own terminal speaks all of these.'));
    } };
  }

  // SSH Server Authentication: the switch's own host keys (RSA and DSA), as
  // its GUI lists them, each the switch's own (Auto Generated) or one made
  // on request (User Defined). Generate makes a new one; Delete drops one
  // made on request, and the switch makes a new one of its own. Neither can
  // bring an old key back, so each asks twice. After an RSA change the app
  // reads the new key over SSH without signing in and trusts it, so its
  // terminal keeps working (v2.29); the DSA key is never used by the app.
  function sshHostKeyRows(s, srv, keys) {
    const warn = ' The old key cannot be brought back. PuTTY and other SSH clients that use this key will warn that it changed the next time they connect' +
      '. Save the switch’s config to keep it after a restart.';
    const off = srv.on === false;
    return keys.map((k) => {
      const rsa = k.type === 'RSA';
      const own = k.source === 'Auto Generated';
      const done = (r) => { if (r && r.after) toast(rsa ? 'The switch now presents ' + r.after + '. The app trusts it; other SSH clients will warn once.' : 'The DSA key is now ' + r.after + '.', 'ok'); };
      const run = (action, label) => (e) => panelWrite('access', e.currentTarget, s, rsa ? '/api/access/ssh-host-key' : '/api/access/ssh-dsa-key', { action }, label, done);
      const extra = rsa ? ' The app’s own terminal is updated for you.' : '';
      const acts = !s.target || (rsa && off) || !(rsa || k.type === 'DSA') ? [] : [
        actBtnConfirm('Generate', run('new', 'Generate a new SSH ' + k.type + ' host key'), 'danger', 'Give the switch’s SSH server a new ' + k.type + ' host key',
          { label: 'Generate a new ' + k.type + ' key', confirmText: 'Tap again to replace the key', explain: 'The switch makes a new ' + k.type + ' key, which takes a few seconds.' + warn + extra }),
        own ? null : actBtnConfirm('Delete', run('default', 'Delete the SSH ' + k.type + ' host key made on request'), 'danger', 'Delete the key made on request',
          { label: 'Delete the ' + k.type + ' key', confirmText: 'Tap again to delete the key', explain: 'The switch drops the key made on request and makes a new one of its own (not the one it had before).' + warn + extra })
      ];
      return {
        key: 'hostkey:' + k.type,
        cells: [{ v: k.type }, { v: k.source || 'Not reported' }, { v: k.fingerprint || k.bubble || '', mono: true },
          { cellNode: actGroup(acts), sig: [k.source, k.fingerprint, off, !!s.target].join('|') }]
      };
    });
  }

  // A user's SSH public key: the user name and the one line from the .pub file.
  function sshKeyTab(s) {
    return { label: 'Key', fill: (pane) => {
      const sec = formSection('Sign in over SSH with a key');
      const user = textInput('', 'user name'); user.autocomplete = 'off'; user.maxLength = 48;
      const box = el('textarea'); box.rows = 5; box.spellcheck = false; box.placeholder = 'ssh-rsa AAAA… you@pc';
      box.setAttribute('aria-label', 'Public key');
      sec.body.appendChild(field('User name', user));
      sec.body.appendChild(field('Public key, the one line in the .pub file', box, 'snmp-field field-wide'));
      pane.appendChild(sec.sec);
      const { actions, apply } = applyActions('Add key');
      apply.addEventListener('click', (e) => panelWrite('access', e.currentTarget, s, '/api/access/ssh-key',
        { user: user.value.trim(), key: box.value.trim() }, 'Add the SSH key', closePopoutOf(pane)));
      pane.appendChild(actions);
      pane.appendChild(el('div', 'card-sub', 'Only the public key goes to the switch; the private key stays on your computer. ' +
        'The user name must match the name you sign in with. RSA and Ed25519 keys work; ECDSA keys are refused, since one crashed the lab switch.'));
    } };
  }

  // "2162-10-23 17:00:37" as its day.
  const day = (t) => String(t || '').slice(0, 10);

  function paintAccessPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'access', 'the sign-in settings');
    if (!d) return;
    const sub = (title, note, acts) => { if (!s._ktReconcile) body.appendChild(subHead(title, note, acts).node); };

    // ---- Login Settings, Login Lockdown and Idle Session Timeout ----
    // (the switch's Login Settings and Idle Session Timeout pages)
    const si = d.signIn;
    const signInRow = (row) => {
      const [key, title, desc, unit, per] = row;
      const v = si[key];
      const words = signInWords(key, v, unit, per) + (key === 'delaySec' && si.delayNowSec != null && si.delayNowSec !== v ? ' (' + (si.delayNowSec ? si.delayNowSec + ' seconds' : 'off') + ' in force now)' : '');
      if (row[7] && v != null) return settingRow(key, title, desc, { v: words });
      // The switch's Idle Session Timeout choices: 1, 5, 10 or 30 minutes, or
      // never; a time set elsewhere stays in the list.
      if (/IdleSec$/.test(key) && v != null) {
        const opts = IDLE_CHOICES.concat(IDLE_CHOICES.some((o) => o.value === String(v)) ? [] : [{ label: signInWords(key, v, unit, per), value: String(v) }]);
        return settingRow(key, title, desc, { cellNode: selectSet(opts, String(v), (nv, btn) => panelWrite('access', btn, s, '/api/access/signin',
          { setting: key, value: Number(nv) }, 'Set ' + title.toLowerCase()), title), sig: key + ':' + v });
      }
      return settingRow(key, title, desc, v == null ? { v: 'Not reported' } : {
        cellNode: actGroup([el('span', 'set-value', words),
          actBtn('Change', () => openTabbedPopout(s, title, [signInTab(s, row)], []), null, 'Change ' + title.toLowerCase())]),
        sig: key + ':' + v + ':' + si.delayNowSec
      });
    };
    const signInPart = (part) => SIGNIN_ROWS.filter((r) => (SIGNIN_PARTS[r[0]] || 'idle') === part).map(signInRow);
    sub('Login Settings', 'How often passwords must change, and how many earlier ones may not come back. 0 turns each off.');
    if (si) mountSettings(body, s, p, 'access:passwords', signInPart('login'));
    else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its password settings.'));

    const lo = d.lockout || {};
    sub('Login Lockdown', 'After too many failed sign-ins in a short time, the switch refuses every sign-in for a while. SNMP is not a sign-in, so this app keeps working.');
    const loWords = lo.on == null ? 'Not reported' : (lo.on
      ? 'On: ' + nOf(lo.attempts, 'failure', 'failures') + ' within ' + durWords(lo.withinSec) + ' blocks sign-ins for ' + durWords(lo.blockSec) + '.' +
        (lo.accessList ? ' While it blocks, only the access profile \u201c' + lo.accessList + '\u201d may sign in.' : '')
      : 'Off.');
    const loCtl = lo.on == null ? { v: 'Not reported' } : {
      cellNode: actGroup([
        actBtn(lo.on ? 'Change' : 'Turn on', () => openTabbedPopout(s, 'Quiet period enforcement', [lockoutTab(s)], []), null, 'Set the quiet period'),
        lo.on ? actBtnConfirm('Turn off', (e) => panelWrite('access', e.currentTarget, s, '/api/access/lockout', { on: false }, 'Turn the lockout off'), null, 'Stop blocking sign-ins after failures') : null]),
      sig: 'lo:' + JSON.stringify([lo.on, lo.attempts, lo.withinSec, lo.blockSec, lo.accessList])
    };
    const rows = (si ? signInPart('lockdown') : []).concat([settingRow('lockout', 'Quiet period enforcement', loWords, loCtl)]);
    if (lo.blocking) {
      rows.push(settingRow('blocking', 'Blocking now', 'Sign-ins are refused' + (lo.blockLeftSec ? ' for ' + durWords(lo.blockLeftSec) + ' more' : '') + '.',
        { cellNode: actGroup([actBtnConfirm('End the block', (e) => panelWrite('access', e.currentTarget, s, '/api/access/lockout/end', {}, 'End the block'), 'danger',
          'Let sign-ins in again now', { explain: 'Lets anyone try to sign in again at once.' })]), sig: 'blocking:' + lo.blockLeftSec }));
    }
    mountSettings(body, s, p, 'access:lockout', rows);

    sub('Idle Session Timeout', 'How long a session may sit idle, and how long a web session may last. 0 turns each off.');
    if (si) mountSettings(body, s, p, 'access:signin', signInPart('idle'));
    else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its timeouts.'));

    // ---- Sign-in methods per way in ----
    const me = d.methods;
    const meShape = me && me.ways.length ? 'm' : '';
    if (s._ktReconcile && p._meShape !== meShape) { s._ktStructural = true; return; }
    p._meShape = meShape;
    sub('Management Access Authentication');
    if (me && me.ways.length) paintMgmtAuth(s, body, p, me);
    else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its sign-in methods.'));

    // Every way in at once, with the enable password and command lists the
    // switch's page leaves out: on Who is signed in, a page of the app's own.
    sub('Sign-in methods', 'What each way in checks a password against, in the order the switch tries. Change them under Security, Management Access Authentication.');
    if (me && me.ways.length) {
      mountInto(body, s, p, 'access:methods', ['Application', 'Authorization', 'Selected methods', 'Enable (privileged)'], me.ways.map((w) => ({
        key: 'way:' + w.way,
        cells: [{ v: WAY_NAME[w.way] || w.way }, { v: !w.signIn || w.signIn.authorization == null ? '' : (w.signIn.authorization ? 'Enabled' : 'Disabled') },
          methodWords(w.signIn) || { v: 'Not reported' },
          /^http/.test(w.way) ? { v: '' } : (methodWords(w.enable) || { v: 'Not reported' })]
      })));
      const cw = commandWords(me);
      if (cw && !s._ktReconcile) body.appendChild(el('div', 'card-sub', cw));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its sign-in methods.'));

    // ---- Login banners ----
    sub('Custom Banner Settings', 'Text the switch shows on its command line. Each one can be shown or hidden on SSH, Telnet and the console port.');
    const banners = d.banners;
    if (banners) {
      mountInto(body, s, p, 'access:banners', ['Banner', 'Text', 'SSH', 'Telnet', 'Console', ''], BANNER_KINDS.map(([kind, title, desc]) => {
        const b = banners[kind] || {};
        const first = (b.text || '').split(/\r?\n/).find((l) => l.trim()) || '';
        return {
          key: 'banner:' + kind,
          cells: [{ v: title },
            { v: b.text ? first.slice(0, 60) + (first.length > 60 || b.text.trim() !== first.trim() ? '…' : '') : 'None', mono: !!b.text }]
            .concat(BANNER_WAYS.map(([way, label]) => toggleCell(b[way], (btn) => panelWrite('access', btn, s, '/api/access/banner/show',
              { banner: kind, way, on: !b[way] }, (b[way] ? 'Hide ' : 'Show ') + title.toLowerCase() + ' on ' + label), { label: title + ' on ' + label })))
            .concat([{ cellNode: actGroup([actBtn(b.text ? 'Edit' : 'Add', () => openTabbedPopout(s, title + ' banner', [bannerTab(s, kind, title, desc)], []), null, 'Set this banner’s text')]),
              sig: 'edit:' + (b.text ? 1 : 0) }])
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its banners.'));

    // ---- HTTPS certificates ----
    const h = d.https || {};
    const certs = d.certificates || [];
    sub('SSL Server Authentication Settings', 'The switch’s web page uses ' + (h.certificate ? 'certificate ' + h.certificate : 'one of these') +
      (h.on === false ? ', but HTTPS is off' : (h.port && h.port !== 443 ? ', on port ' + h.port : '')) + '.' +
      (certs.length && certs.every((c) => c.selfSigned) ? ' ' + (certs.length > 1 ? 'Both are' : 'It is') + ' self-signed, so browsers warn about ' + (certs.length > 1 ? 'them' : 'it') + '.' : '') +
      (certs.some((c) => Date.parse(String(c.validFrom).replace(' ', 'T') + 'Z') > Date.now()) ? ' A start date after today means the switch\u2019s clock was wrong when it was made.' : ''));
    mountSettings(body, s, p, 'access:https', [
      settingRow('httpsLog', 'HTTPS session logging', 'Writes a log message when a web session opens and closes. Default: off.',
        toggleCell(h.logging, (btn) => panelWrite('access', btn, s, '/api/access/ssh-key/option', { option: 'httpsLogging', on: !h.logging },
          (h.logging ? 'Turn off ' : 'Turn on ') + 'HTTPS session logging'), { label: 'HTTPS session logging' }))
    ]);
    if (certs.length) {
      mountInto(body, s, p, 'access:certs', ['Certificate ID', 'Common name', 'Valid from', 'Valid to', 'Key', 'Fingerprint', ''], certs.map((c) => {
        const inUse = h.certificate === c.id;
        const name = (c.subject && c.subject.CN) || '';
        // A start after today: the switch's clock was wrong when it was made.
        const later = Date.parse(String(c.validFrom).replace(' ', 'T') + 'Z') > Date.now();
        return {
          key: 'cert:' + c.id,
          cells: [{ v: String(c.id) + (inUse ? ' (in use)' : ''), pill: inUse ? 'good' : 'idle' },
            { v: name, mono: !!name },
            later ? { v: day(c.validFrom) + ' (later)', pill: 'warn' } : { v: day(c.validFrom), mono: true },
            c.whyNot ? { v: day(c.validTo) + ' (' + c.whyNot + ')', pill: 'warn' } : { v: day(c.validTo), mono: true },
            { v: (c.keyBits ? c.keyBits + '-bit ' : '') + (/rsa/i.test(c.signature) ? 'RSA' : (c.signature || '')) },
            { v: c.fingerprint, mono: true },
            { cellNode: actGroup([inUse ? null : actBtnConfirm('Make active', (e) => panelWrite('access', e.currentTarget, s, '/api/access/https-certificate', { certificate: c.id }, 'Use certificate ' + c.id),
              '', 'Use this certificate for the switch\u2019s web page', { explain: 'Browsers open to the switch see the new certificate the next time they connect.' }),
              actBtn('New', () => openTabbedPopout(s, 'Certificate ' + c.id, [certificateTab(s, c.id, inUse), certificateRequestTab(s, c.id), certificateImportTab(s, c.id, inUse)], []), null,
              'Make a new certificate, a signing request, or install one a CA signed')]), sig: 'new:' + inUse }]
        };
      }));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list any certificates.'));
  
    // ---- SSH keys ----
    const ssh = d.ssh || {};
    const keys = ssh.keys || [];
    const keyShape = keys.length ? 'k' : '';
    if (s._ktReconcile && p._skShape !== keyShape) { s._ktStructural = true; return; }
    p._skShape = keyShape;
    sub('SSH User Authentication', 'Sign in to the switch’s command line with a key instead of typing a password.',
      s.target ? [headBtn('+ Add key', () => openTabbedPopout(s, 'SSH key', [sshKeyTab(s)], []), 'Give a user an SSH public key')] : null);
    const keyOpt = (option, on, label) => toggleCell(on, (btn) => panelWrite('access', btn, s, '/api/access/ssh-key/option', { option, on: !on },
      (on ? 'Turn off ' : 'Turn on ') + label), { label });
    // Hidden until on (A5): "no password after a key" is part of key
    // sign-in. The keys stay: they are added before it is turned on.
    const keyOff = ssh.keyAuth === false;
    if (gateMoved(s, p, 'sshkey', [keyOff, !!ssh.keyAlone])) return;
    const srv0 = ssh.server || {};
    const srvOpt = (option, on, label) => toggleCell(on, (btn) => panelWrite('access', btn, s, '/api/access/ssh-key/option', { option, on: !on },
      (on ? 'Turn off ' : 'Turn on ') + label), { label });
    mountSettings(body, s, p, 'access:sshsrv', [
      settingRow('sshPw', 'SSH user authentication by password', 'Users may sign in over SSH with their password. Default: on.', srvOpt('passwordAuth', srv0.passwordAuth, 'SSH user authentication by password')),
      settingRow('sshLog', 'SSH session logging', 'Writes a log message when an SSH session opens and closes. Default: off.', srvOpt('sshLogging', srv0.logging, 'SSH session logging'))
    ]);
    mountSettings(body, s, p, 'access:sshopts', [
      settingRow('keyAuth', 'SSH user authentication by public key', 'SSH tries the user’s key first, then asks for the password.', keyOpt('keyAuth', ssh.keyAuth, 'SSH user authentication by public key'))
    ].concat(keyOff ? [] : [
      settingRow('keyAlone', 'Automatic login', 'A user whose key matches and who is a local user is signed in without the password.', keyOpt('keyAlone', ssh.keyAlone, 'Automatic login'))
    ]));
    if (keyOff && !s._ktReconcile) body.appendChild(offNote('Turn on SSH user authentication by public key to choose whether a key alone signs a user in', [ssh.keyAlone && 'a key alone signs a user in']));
    if (keys.length) {
      mountInto(body, s, p, 'access:sshkeys', ['SSH user name', 'Key type', 'Fingerprint', ''], keys.map((k) => ({
        key: 'sshkey:' + k.user,
        cells: [{ v: k.user, mono: true },
          k.fingerprint || k.bubble ? { v: k.algorithm || k.type || 'Unknown' } : { v: 'Not read by the switch', pill: 'warn' },
          { v: k.fingerprint || k.bubble || '', mono: true },
          { cellNode: actGroup([actBtnConfirm('Delete', (e) => panelWrite('access', e.currentTarget, s, '/api/access/ssh-key/delete', { user: k.user }, 'Delete the SSH key'),
            'danger', 'Remove this user’s key', { explain: k.user + ' will need a password to sign in over SSH.' })]), sig: 'del' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No user has a key on the switch.'));

    // ---- SSH Active User Table ----
    const sess = ssh.sessions || [];
    const sessShape = sess.length ? 's' : '';
    if (s._ktReconcile && p._ssShape !== sessShape) { s._ktStructural = true; return; }
    p._ssShape = sessShape;
    sub('SSH Active User Table', 'Who is signed in to the switch over SSH now.');
    if (sess.length) {
      mountInto(body, s, p, 'access:sshsess', ['IP address', 'SSH user name', 'SSH version', 'Cipher', 'Authentication code'], sess.map((x, i) => ({
        key: 'sess:' + x.address + ':' + x.user + ':' + i,
        cells: [{ v: x.address || '\u2014', mono: true }, { v: x.user || '\u2014', mono: true }, { v: x.version || '\u2014' }, { v: x.cipher || '\u2014', mono: true }, { v: x.mac || '\u2014', mono: true }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No one is signed in over SSH.'));

    // ---- SSH Server Authentication: the host keys ----
    const srv = ssh.server || {};
    const hostKeys = ssh.hostKeys || [];
    const hkShape = (hostKeys.length ? 'h' : '') + (srv.on === false ? ':off' : '');
    if (s._ktReconcile && p._hkShape !== hkShape) { s._ktStructural = true; return; }
    p._hkShape = hkShape;
    sub('SSH Server Authentication', 'The keys the switch’s SSH server proves itself with. An SSH client remembers the fingerprint and warns if it changes.' +
      (srv.on === false ? ' SSH is off.' : ''));
    if (hostKeys.length) {
      mountInto(body, s, p, 'access:hostkeys', ['Key Type', 'Key Source', 'Fingerprint', ''], sshHostKeyRows(s, srv, hostKeys), { cls: 'wrap-mono' });
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not list its host keys.'));

    // ---- SSH server algorithms (v2.28) ----
    const algs = srv.algorithms || {};
    const algShape = SSH_KINDS.some(([k]) => algs[k]) ? 'a' : '';
    if (s._ktReconcile && p._saShape !== algShape) { s._ktStructural = true; return; }
    p._saShape = algShape;
    if (algShape) {
      const old = srv.old || [];
      const anyOld = SSH_KINDS.some(([k]) => (algs[k] || []).some((n) => old.includes(n)));
      const tighten = anyOld && s.target ? headBtn('Turn off old algorithms', () => {}, 'Stop offering SHA-1 and DSA') : null;
      if (tighten) {
        withConfirm(tighten, (e) => {
          const steps = SSH_KINDS.filter(([k]) => (algs[k] || []).some((n) => old.includes(n)))
            .map(([k]) => ['/api/access/ssh-algorithms', { kind: k, list: algs[k].filter((n) => !old.includes(n)) }]);
          panelWriteAll('access', e.currentTarget, s, steps, 'Turn off old SSH algorithms');
        }, { label: 'Turn off old algorithms', confirmText: 'Tap again to turn them off',
          explain: 'SSH clients too old for SHA-2 (some from before 2016) will no longer connect. The app’s own terminal keeps working.' });
      }
      sub('SSH Server Algorithm', 'What the switch’s SSH server offers' + (srv.on === false ? ' (SSH is off)' : srv.port && srv.port !== 22 ? ' on port ' + srv.port : '') +
        ', strongest first. ' + (anyOld ? 'Old ones, which current OpenSSH no longer uses, are marked.' : 'None of the old SHA-1 or DSA ones are offered.') +
        '', tighten ? [tighten] : null);
      mountInto(body, s, p, 'access:sshalgs', ['Kind', 'Offered', ''], SSH_KINDS.map(([k, label]) => {
        const list = algs[k] || [];
        return {
          key: 'sshalg:' + k,
          cells: [{ v: label },
            { v: list.map((n) => SSH_SHORT(n) + (old.includes(n) ? ' (old)' : '')).join(', '), mono: true },
            { cellNode: actGroup([actBtn('Change', () => openTabbedPopout(s, 'SSH ' + label.toLowerCase(), [sshAlgorithmsTab(s, k, label, list, old)], []), null,
              'Choose which ' + label.toLowerCase() + ' algorithms the switch offers')]), sig: list.join() }]
        };
      }));
    }
  }
