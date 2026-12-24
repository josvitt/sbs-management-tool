  // =================================================================
  // 52-file-ops.js: File Operations, and the form it shares with Firmware
  // Operations (26-maint.js): one copy of one of the switch's files, picked
  // as on the switch's own two pages and sent by the page's Apply.
  // =================================================================

  // What the switch offers (/api/files/options, go/internal/cfgcopy/filecopy.go):
  // { files, methods, sensitive, operations, firmware }, or { error }, which
  // is asked again when the page is next opened. Null while it is read.
  let copyOptions = null, copyOptionsRead = null;
  function copyOptionsFor(s, key) {
    if (copyOptions && !(copyOptions.error && Date.now() - copyOptions.at > 5000)) return copyOptions;
    copyOptionsRead = copyOptionsRead || fetch('/api/files/options')
      .then(async (r) => { const b = await r.json().catch(() => null); if (!r.ok || !b || b.error) throw new Error((b && b.error) || 'HTTP ' + r.status); return b; })
      .catch((e) => ({ error: e.message, at: Date.now() }))
      .then((b) => { copyOptions = b; copyOptionsRead = null; });
    copyOptionsRead.then(() => repaintPanel(s, key));
    return null;
  }
  const copyOptionsFailed = (opts) => el('div', 'panel-err', plainError('Could not read what can be copied: ' + opts.error));

  // Where a copied file is, by copy method: what its name is called and what to say of it.
  const COPY_NAME_HINT = {
    usb: 'On the USB drive in the switch. A file in a folder is written folder/name.',
    flash: 'On the switch\u2019s flash. A file in a folder is written folder/name.'
  };

  /** POST a copy: the reply, or for a backup to this computer { ok, blob }. */
  async function postCopy(payload) {
    try {
      const r = await fetch('/api/files/copy', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
      if (r.ok && /octet-stream/.test(r.headers.get('Content-Type') || '')) return { ok: true, blob: await r.blob() };
      return await r.json().catch(() => ({ ok: false, error: 'HTTP ' + r.status }));
    } catch (e) { return { ok: false, error: 'lost contact with the local server: ' + e.message }; }
  }

  function saveBlob(name, blob) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url; a.download = name;
    document.body.appendChild(a); a.click(); a.remove();
    // Later, not at once: a firmware image is large and the browser reads it from this address.
    setTimeout(() => URL.revokeObjectURL(url), 60000);
  }

  /** Stage a file of this computer with the app; { ok, id } or { ok: false, error }. */
  async function stageFile(file) {
    try {
      const r = await fetch('/api/files/stage?name=' + encodeURIComponent(file.name), { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: file });
      const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
      return r.ok && b.ok ? b : { ok: false, error: b.error || ('HTTP ' + r.status) };
    } catch (e) { return { ok: false, error: 'lost contact with the local server: ' + e.message }; }
  }

  /**
   * The rows of a copy: Operation Type, the file, Copy Method and only the
   * fields that method needs. spec:
   *   ops        the operations, as /api/files/options gives them
   *   word(op, file)     the copy in words, for messages
   *   warn(v)    what Apply says first, or null
   *   saveAs(v)  the name a file saved to this computer gets
   *   done(v, r) after a copy that worked
   *   lead       rows above the operation
   *   swap       { rows, value(), send(v), reset() }: Swap Image's own fields
   * The form is built on a full paint and left alone after.
   */
  function copyForm(s, body, p, id, spec) {
    const opts = copyOptions;
    const pickOf = (list, title, current) => choicePick(list.map((c) => ({ label: c.label, value: c.key })), current || list[0].key, title);
    const wrapOf = (node) => { const w = el('span', 'set-ctl'); w.appendChild(node); return w; };
    const byOp = (k) => spec.ops.find((o) => o.key === k) || {};
    const filesOf = (k) => opts.files.filter((f) => (byOp(k).files || {})[f.key]);
    const rows = (spec.lead || []).slice(), shown = new Map();
    // A row, and when it shows: when(op) says so for the picks as they stand.
    const add = (title, desc, node, when) => {
      const ctl = node.classList.contains('set-ctl') ? node : wrapOf(node);
      rows.push(settingRow('c:' + rows.length, title, desc || '', { cellNode: ctl, sig: 'keep' }));
      if (when) shown.set(ctl, when);
      return ctl;
    };

    const op = pickOf(spec.ops, 'Operation type');
    const head = add('Operation type', '', op.node);
    const pick = {};
    const fileRow = (k, title) => {
      if (!filesOf(k).length) return;
      pick[k] = pickOf(filesOf(k), title);
      add(title, '', pick[k].node, (o) => o === k);
    };
    fileRow('update', 'Destination file type');
    fileRow('backup', 'Source file type');
    fileRow('duplicate', 'Source file name');
    const to = pick.duplicate && pickOf(opts.files.filter((f) => f.key === 'running' || f.key === 'startup'), 'Destination file name', 'startup');
    if (to) add('Destination file name', '', to.node, (o) => o === 'duplicate');
    const fileNow = () => (pick[op.value()] ? pick[op.value()].value() : 'image');
    const waysOf = () => (byOp(op.value()).files || {})[fileNow()] || [];
    const copies = (o) => o === 'update' || o === 'backup';
    const by = (...ways) => (o) => copies(o) && ways.includes(method.value());

    const all = spec.ops.flatMap((o) => Object.values(o.files || {}).flat());
    const method = pickOf(opts.methods.filter((m) => all.includes(m.key)), 'Copy method');
    add('Copy method', '', method.node, copies);
    const file = el('input'); file.type = 'file'; file.setAttribute('aria-label', 'File name');
    if (spec.accept) file.accept = spec.accept;
    add('File name', '', file, (o) => o === 'update' && method.value() === 'app');
    const box = (title, max) => { const b = textInput(''); b.maxLength = max; b.size = 44; b.setAttribute('aria-label', title); return b; };
    const near = { usb: box('File name', 153), flash: box('File name', 151) };
    for (const k of ['usb', 'flash']) add('File name', COPY_NAME_HINT[k], near[k], by(k));

    // SCP: how the switch knows the server, and how it signs in to it.
    const checks = el('span', 'set-value', ''), checksCtl = wrapOf(checks);
    checksCtl.appendChild(openPageLink(s, 'sshcserver'));
    add('Remote SSH server authentication', 'Whether the switch checks the server\u2019s fingerprint first.', checksCtl, by('scp'));
    // Read with the SSH client's own pages, once SCP is picked.
    const showChecks = () => {
      if (!by('scp')(op.value())) return;
      s._advsec = s._advsec || {};
      panelEnsure(s, 'advsec');
      const say = () => { const d = s._advsec.data; checks.textContent = !d ? 'Waiting for data\u2026' : asOn((d.sshClient || {}).serverAuth); };
      say();
      if (s._advsec.loading) s._advsec.loading.then(say, say);
    };
    const login = choicePick([{ label: 'Use SSH client system credentials', value: 'own' }, { label: 'Use SSH client one-time credentials', value: 'once' }], 'own', 'SSH client authentication');
    const loginCtl = wrapOf(login.node); loginCtl.appendChild(openPageLink(s, 'sshcauth'));
    add('SSH client authentication', '', loginCtl, by('scp'));
    const once = (o) => by('scp')(o) && login.value() === 'once';
    const user = box('Username', 70), pw = box('Password', 70);
    for (const b of [user, pw]) b.size = 24;
    pw.type = 'password'; pw.autocomplete = 'new-password'; user.autocomplete = 'off';
    const pwCtl = wrapOf(pw), clearText = cleartextWarning(s);
    if (clearText) pwCtl.appendChild(clearText);
    add('Username', '', user, once); add('Password', 'Used for this copy and not kept.', pwCtl, once);
    const host = diagHost(s, null, 'Server IP address/name', true, { server: true });
    for (const r of host.rows) { rows.push(r); shown.set(r.cells[1].cellNode, by('tftp', 'scp')); }
    const far = { update: box('Source file name', 62), backup: box('Destination file name', 62) };
    add('Source file name', '', far.update, (o) => o === 'update' && by('tftp', 'scp')(o));
    add('Destination file name', '', far.backup, (o) => o === 'backup' && by('tftp', 'scp')(o));

    const secret = pickOf(opts.sensitive, 'Sensitive data handling');
    const hasSecrets = () => op.value() === 'backup' && ['running', 'startup'].includes(fileNow());
    add('Sensitive data handling', 'How passwords and keys are written in the file. The switch sends no plaintext over TFTP, which a copy to this computer uses too.', secret.node, hasSecrets);
    if (spec.swap) for (const r of spec.swap.rows) { rows.push(r); shown.set(r.cells[1].cellNode, (o) => o === 'swap'); }

    mountSettings(body, s, p, id, rows);
    const note = el('div', 'card-sub', ''); note.setAttribute('role', 'status'); note.hidden = true;
    body.appendChild(note);

    const nameBox = () => near[method.value()] || far[op.value()];
    const value = () => {
      const o = op.value(), v = { op: o, file: fileNow() };
      if (o === 'swap') return Object.assign(v, { swap: spec.swap.value() });
      if (o === 'duplicate') return Object.assign(v, { to: to.value() });
      v.method = method.value();
      if (hasSecrets()) v.sensitive = secret.value();
      if (v.method !== 'app') v.name = nameBox().value.trim();
      else if (o === 'update') v.chosen = file.files.length ? file.files[0].name : '';
      if (by('tftp', 'scp')(o)) v.server = host.payload();
      if (once(o)) v.login = { user: user.value.trim(), password: pw.value };
      return v;
    };
    // What is missing, and the box it goes in.
    const missing = (v) => {
      if (v.op === 'update' && v.method === 'app' && !v.chosen) return ['Choose the file to copy to the switch first.', file];
      if (v.login && !v.login.user) return ['Enter the user name for the SCP server.', user];
      if (v.login && !v.login.password) return ['Enter the password for the SCP server.', pw];
      if (v.server && !v.server.address) return ['Enter the server\u2019s address or name.', host.box];
      if (v.name === '') return ['Enter the file name.', nameBox()];
      return null;
    };

    // A backup onto the switch's own drives writes over a file of that name.
    const ontoDrive = (v) => v.op === 'backup' && (v.method === 'usb' || v.method === 'flash');
    const writesOver = (v) => {
      if (!ontoDrive(v)) return '';
      const d = (s._flash || {}).data;
      if (!d || d.error) return 'The files there have not been read. One of the same name is written over.';
      const same = (n) => bareFlashName(n).replace(/^\/+/, '').toLowerCase() === v.name.replace(/^\/+/, '').toLowerCase();
      return (d.files || []).some((f) => !f.isDir && (f.drive === 'usb') === (v.method === 'usb') && (same(f.name) || same(f.fullName)))
        ? 'There is already a file named ' + v.name + ' there, and this writes over it.' : '';
    };
    const warnings = (v) => {
      const own = spec.warn(v), say = [own && own.explain, writesOver(v), v.login && clearText && clearText.textContent].filter(Boolean);
      return say.length ? { danger: true, explain: say.join(' ') } : null;
    };

    // The switch's page: only what a file can do is open to pick.
    const sync = () => {
      const o = op.value();
      if (o === 'duplicate') {
        const can = waysOf();
        if (!can.includes(to.value())) to.set(can[0]);
        for (const r of to.node.querySelectorAll('input')) r.disabled = !can.includes(r.value);
      } else if (copies(o)) {
        const can = waysOf();
        if (!can.includes(method.value())) method.set(can[0]);
        for (const r of method.node.querySelectorAll('input')) r.disabled = !can.includes(r.value);
      }
      if (hasSecrets()) {
        const can = opts.sensitive.filter((x) => x.methods.includes(method.value())).map((x) => x.key);
        if (!can.includes(secret.value())) secret.set(can[0]);
        for (const r of secret.node.querySelectorAll('input')) r.disabled = !can.includes(r.value);
      }
      for (const [ctl, when] of shown) { const tr = ctl.closest('tr'); if (tr) tr.hidden = !when(o); }
      showChecks();
      if (o === 'backup' && ['usb', 'flash'].includes(method.value())) { s._flash = s._flash || {}; sideEnsure(s, s._flash, flashLoad); }
    };
    for (const c of [op, method, login].concat(Object.values(pick))) c.onChange(sync);
    sync();
    const first = JSON.stringify(value());

    const own = {
      dirty: () => JSON.stringify(value()) !== first,
      warn: () => { const v = value(); return missing(v) ? null : warnings(v); },
      reset: () => startAgain(),
      send: (btn) => {
        const v = value(), gap = missing(v);
        if (gap) { toast(gap[0], 'error'); gap[1].focus(); return null; }
        const what = spec.word(v);
        return runButtonAction(btn, {
          failLabel: what, minSpinMs: 0,
          run: async () => {
            s.writeBusy = true;
            note.textContent = v.op === 'swap' ? '' : what + ': the switch is copying the file.' + (v.file === 'image' ? ' An image takes several minutes.' : '');
            note.hidden = !note.textContent;
            try {
              if (v.op === 'swap') return await spec.swap.send(v.swap);
              const send = Object.assign({ target: s.target }, v);
              delete send.chosen;
              if (v.chosen) {
                const up = await stageFile(file.files[0]);
                if (!up.ok) return up;
                send.id = up.id;
              }
              return await postCopy(send);
            } finally { s.writeBusy = false; note.hidden = true; }
          },
          ok: (r) => r && r.ok,
          error: (r) => (r && r.error) || 'the switch gave no reason',
          onApplied: (r) => {
            appLog('info', what, { host: s.host });
            if (r.blob) saveBlob(spec.saveAs(v), r.blob);
            spec.done(v, r);
          },
          settle: () => Promise.all([ontoDrive(v) && flashLoad(s), spec.settle && spec.settle(v)])
        });
      }
    };
    // Cancel, and after a copy: the form as the page opens it.
    const startAgain = () => {
      for (const c of [op, method, login, secret, to].concat(Object.values(pick)).filter(Boolean)) c.set(c.node.querySelector('input').value);
      if (to) to.set('startup');
      file.value = '';
      for (const b of [near.usb, near.flash, far.update, far.backup, user, pw]) b.value = '';
      host.reset();
      if (spec.swap) spec.swap.reset();
      sync();
    };
    staged(head, own);
    const moved = () => { own.sent = false; syncApplyBars(); };
    for (const r of rows) {
      const n = r.cells[1].cellNode;
      if (n && n !== head) { n.addEventListener('input', moved); n.addEventListener('change', moved); }
    }
    syncApplyBars();
  }

  // Startup or running changed: whether the two still match, asked again.
  const configSavedAgain = (s) => refreshScalars(s, { rlRunningCDBequalToStartupCDB: '1.3.6.1.4.1.9.6.1.101.1.13.0' }).then(() => repaintConfigBadge(s));

  // After a copy into a configuration that the switch took only in part: the
  // lines it did not take, in its own words.
  function notTakenNote(name, lines) {
    const box = el('div', 'card-sub');
    box.appendChild(el('div', '', name + ' was updated, but the switch did not take ' +
      (lines.length ? (lines.length === 1 ? 'this line' : 'these ' + lines.length + ' lines') + ' of the file:' : 'every line of the file, and named none of the rest.')));
    if (lines.length) { const out = el('div', 'cfg-out'); out.appendChild(el('pre', 'diff', lines.join('\n'))); box.appendChild(out); }
    return box;
  }

  /**
   * File Operations: a configuration, the log, a language file or the
   * Dashboard info file copied to or from the switch, or one configuration
   * over another (the switch's File Management > File Operations).
   */
  function paintFileOps(s, body, p) {
    if (s._ktReconcile) return;
    clear(body);
    if (!s.target) { body.appendChild(el('div', 'card-sub', 'Connect with SNMP to copy the switch\u2019s files.')); return; }
    const opts = copyOptionsFor(s, 'fileops');
    if (!opts) { body.appendChild(el('div', 'card-sub', 'Waiting for data\u2026')); return; }
    if (opts.error) { body.appendChild(copyOptionsFailed(opts)); return; }
    if (s._fileSaid) body.appendChild(s._fileSaid);
    const label = (k) => (opts.files.find((f) => f.key === k) || {}).label || k;
    const into = (v) => (v.op === 'update' ? v.file : (v.op === 'duplicate' ? v.to : ''));
    copyForm(s, body, p, 'files:copy', {
      ops: opts.operations,
      word: (v) => (v.op === 'update' ? 'Update ' : (v.op === 'backup' ? 'Backup ' : 'Duplicate ')) + label(v.file),
      warn: (v) => ({
        startup: { danger: true, explain: 'This replaces the startup configuration. It takes effect when the switch restarts.' +
          // Only a file of this computer passes through the app, which can
          // send the passwords and keys along.
          (v.op !== 'update' ? '' : (v.method === 'app' ? ' A file saved without its sensitive data takes the switch\u2019s present passwords and keys.'
            : ' A file saved without its sensitive data can lose the switch\u2019s passwords and keys.')) },
        running: { danger: true, explain: 'These lines go into the running configuration at once. A wrong one can cut this computer off from the switch.' }
      })[into(v)] || null,
      saveAs: (v) => v.file + '-' + safeHost(s.host) + '-' + stamp() + '.txt',
      done: (v, r) => {
        const res = r.result || {};
        s._fileSaid = res.partly ? notTakenNote(label(into(v)), res.notTaken || [])
          : (v.op === 'update' && v.file === 'startup' && res.restored ? restoredNote(s, Object.assign({ when: v.chosen }, res)) : null);
        toast(v.op === 'backup' ? label(v.file) + ' saved to ' + (v.method === 'app' ? 'this computer' : v.name) + '.' : label(into(v)) + (res.partly ? ' updated, but not every line.' : ' updated.'), 'ok');
        if (into(v) === 'running') markConfigDirty(s);
        if (into(v) === 'startup') configSavedAgain(s);
      }
    });
  }
