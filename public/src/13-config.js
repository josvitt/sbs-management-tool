  // =================================================================
  // 13-config.js: The Configuration page: fetch, compare, history, save and backup.
  // =================================================================

  // ---------- configuration panel ----------
  // One place to pull every file off the switch: running-config,
  // startup-config and show tech-support. Whatever has been fetched stays
  // held and selectable, so comparing does not throw away the document you
  // were reading, and switching back costs nothing.
  // Configurations only. show tech-support is collected and read on its
  // own page: it comes over SSH rather than SNMP, it is two orders of
  // magnitude larger, and it has a section browser these do not need.
  const CFG_DOCS = [
    { key: 'running', label: 'Running', how: 'snmp' },
    { key: 'startup', label: 'Startup', how: 'snmp' }
  ];

  function paintConfigPanel(s, body) {
    s.docs = s.docs || {};
    if (!s.target) {
      body.appendChild(el('div', 'empty-state',
        'Set a switch target on the Health tab first \u2014 pulling files reuses it.'));
      return;
    }

    // Versions is its own page: the stored versions and nothing else. The
    // fetch, the chips and a fetch error belong to Unsaved changes.
    if (pageKey(s) === 'cfghist') {
      const out = el('div', 'cfg-out');
      body.appendChild(out);
      renderConfigHistory(out, s);
      return;
    }

    // --- actions ---
    const bar = el('div', 'cfg-bar');
    const mk = (label, cls, fn, disabled, title) => {
      const b = el('button', 'btn ' + (cls || ''), label);
      b.type = 'button'; b.style.width = 'auto';
      if (title) b.title = title;
      if (disabled) b.disabled = true; else b.addEventListener('click', fn);
      bar.appendChild(b);
      return b;
    };
    const held = (k) => s.docs[k] && s.docs[k].text;

    // One action: pull both and diff them. Fetching one without the other
    // was never the interesting case -- what you want to know is what the
    // switch is running and whether it will survive a reload.
    const have = held('running') && held('startup');
    mk(have ? 'Refetch both' : 'Fetch configurations', '',
      () => fetchConfigs(s), s.cfgBusy,
      'Pulls running-config and startup-config, then compares them');
    body.appendChild(bar);

    // --- what is held, and which is on screen ---
    const chips = el('div', 'cfg-chips');
    const view = (key) => { s.cfgView = key; repaintConfig(s); };
    let any = false;
    for (const d of CFG_DOCS) {
      const doc = s.docs[d.key];
      if (!doc || !doc.text) continue;
      any = true;
      const chip = el('button', 'cfg-chip' + (s.cfgView === d.key ? ' active' : ''), d.label);
      chip.type = 'button';
      chip.title = doc.lines.toLocaleString() + ' lines \u00b7 fetched ' + timeOf(doc.at, true);
      chip.appendChild(el('span', 'chip-meta', doc.lines.toLocaleString() + ' lines'));
      chip.addEventListener('click', () => view(d.key));
      chips.appendChild(chip);
    }
    if (s.cfgDiff) {
      any = true;
      const chip = el('button', 'cfg-chip' + (s.cfgView === 'diff' ? ' active' : ''), 'Differences');
      chip.type = 'button';
      chip.appendChild(el('span', 'chip-meta', s.cfgDiff.filter((d) => d.t !== ' ').length + ' lines'));
      chip.addEventListener('click', () => view('diff'));
      chips.appendChild(chip);
    }
    if (any) {
      body.appendChild(chips);
    }

    // --- content ---
    const out = el('div', 'cfg-out');
    body.appendChild(out);

    if (s.cfgBusy) { out.appendChild(el('div', 'card-sub', s.cfgBusy)); return; }
    // A save the switch confirmed, said where the person pressed Save.
    if (s.cfgDone && !switchSaysUnsaved(s)) {
      const done = el('div', 'card-sub', s.cfgDone);
      done.setAttribute('role', 'status');
      out.appendChild(done);
    }
    if (s.cfgError) {
      // Say what it means first; what the switch said is one tap away.
      const saveFailed = /^(Could not save|The switch reported)/.test(s.cfgError);
      const err = el('div', 'panel-err', saveFailed ? 'The switch did not save the configuration. Its changes are still unsaved.'
        : 'The app could not fetch the configurations, so it cannot show which lines changed.');
      err.setAttribute('role', 'alert');
      out.appendChild(err);
      if (!saveFailed) out.appendChild(el('div', 'card-sub', TFTP_HELP + ' Fetch again once that is sorted.'));
      out.appendChild(switchSaid(s.cfgError));
      // The save does not need the files: offer it here, since this page
      // has no unsaved bar of its own.
      if (switchSaysUnsaved(s) && !(s.cfgView === 'diff' && s.cfgDiff)) {   // the differences carry their own
        const bar = el('div', 'cfg-sync');
        bar.appendChild(el('div', 'card-sub', 'The switch reports unsaved changes. You can still save them without seeing the lines: a restart would lose them otherwise.'));
        const go = el('button', 'btn', 'Save running to startup');
        go.type = 'button'; go.style.width = 'auto';
        go.title = 'Copies running-config over startup-config on the switch';
        withConfirm(go, () => syncConfigs(s), { danger: true });
        bar.appendChild(go);
        out.appendChild(bar);
      }
    }
    // The config changed on the switch since this diff was fetched. Rather than
    // auto-pull both configs over TFTP (a heavy switch copy op) on every change,
    // show a gentle prompt and let the user refresh on demand.
    if (s.cfgStale && s.docs && (s.docs.running || s.docs.startup)) {
      const banner = el('div', 'cfg-stale');
      banner.appendChild(el('span', '', 'The configuration changed since this was fetched.'));
      const rb = el('button', 'btn btn-small', 'Refresh comparison'); rb.type = 'button';
      rb.addEventListener('click', () => { s.cfgStale = false; fetchConfigs(s, true).then(() => { s.cfgView = 'diff'; repaintConfig(s); }); });
      banner.appendChild(rb);
      out.appendChild(banner);
    }

    if (s.cfgView === 'diff' && s.cfgDiff) { renderDiff(out, s.cfgDiff, s); return; }

    const doc = s.docs[s.cfgView];
    if (doc && doc.text) {
      const meta = el('div', 'card-sub',
        doc.label + ' \u00b7 ' + doc.lines.toLocaleString() + ' lines \u00b7 ' +
        doc.bytes.toLocaleString() + ' bytes \u00b7 ' + doc.via + ' at ' + timeOf(doc.at, true));
      out.appendChild(meta);
      const pre = document.createElement('pre');
      pre.textContent = doc.text;
      out.appendChild(pre);
      return;
    }

    if (!s.cfgError) {
      out.appendChild(el('div', 'card-sub',
        'Nothing fetched yet.'));
    }
  }

  /** Whose history: the server finds the switch by the address it answers on. */
  const historyOf = (s) => 'host=' + encodeURIComponent(s.host) + '&port=' + encodeURIComponent((s.target && s.target.port) || 161);
  const versionText = async (s, id) => getJson('/api/config/history/version?' + historyOf(s) + '&id=' + encodeURIComponent(id));

  async function loadConfigHistory(s) {
    s.cfgHist = Object.assign(s.cfgHist || {}, { busy: 'Loading stored versions\u2026', error: null, storeFailed: null });
    repaintConfig(s);
    try {
      const body = await getJson('/api/config/history?' + historyOf(s));
      s.cfgHist.versions = body.versions || [];
    } catch (e) {
      s.cfgHist.error = 'Could not load the stored versions: ' + e.message;
      appLog('error', 'Config history load failed', { host: s.host, message: e.message });
    }
    s.cfgHist.busy = null;
    repaintConfig(s);
  }

  /** Open one stored version, as text ('view') or against a baseline ('compare'). */
  async function showConfigVersion(s, v, mode) {
    const h = s.cfgHist;
    h.busy = 'Opening the version from ' + dateTimeOf(v.at) + '\u2026';
    h.error = null;
    repaintConfig(s);
    try {
      const picked = await versionText(s, v.id);
      let against = null;
      if (mode === 'compare') {
        const running = s.docs && s.docs.running;
        if (running && running.text) {
          against = { label: 'the running configuration fetched at ' + timeOf(running.at, true), text: running.text };
        } else {
          const newest = h.versions[0];
          const n = await versionText(s, newest.id);
          against = { label: 'the newest stored version (' + dateTimeOf(newest.at) + ')', text: n.text };
        }
      }
      h.shown = { version: picked, mode, against, diff: against ? diffLines(picked.text, against.text) : null };
    } catch (e) {
      h.error = 'Could not open that version: ' + e.message;
      appLog('error', 'Config history version failed', { host: s.host, id: v.id, message: e.message });
    }
    h.busy = null;
    repaintConfig(s);
  }

  // Why a version was stored, as the server names it (confighist).
  const WHY_STORED = {
    app: 'Changed in this app', outside: 'Changed outside this app', restart: 'After a restart',
    first: 'First check after the app started', fetch: 'Fetched here'
  };

  /** One stored version as a file, named by the switch and when it was stored. */
  async function downloadVersion(s, v) {
    try {
      const got = await versionText(s, v.id);
      download('running-' + safeHost(s.host) + '-' + String(v.at).replace(/[:.]/g, '-') + '.txt', got.text);
      appLog('info', 'Stored version downloaded', { host: s.host, id: v.id });
    } catch (e) {
      s.cfgHist.error = 'Could not download that version: ' + e.message;
      appLog('error', 'Config history download failed', { host: s.host, id: v.id, message: e.message });
      repaintConfig(s);
    }
  }

  /**
   * What a configuration this app fetches costs whoever counts on it: the
   * switch leaves its secrets out unless asked (cfgcopy/secrets.go), and File
   * Operations is where they can be asked for.
   */
  function leftOutWarning(s) {
    const w = el('div', 'sw-warn', 'A downloaded configuration has no passwords, SNMP communities or keys in it, so a switch rebuilt from it would be without them. ');
    const go = openPageLink(s, 'fileops');
    go.title = 'Backup File there takes them along when Sensitive data handling is Encrypt';
    w.appendChild(go);
    return w;
  }

  // Why a configuration copy fails, in the words both config pages use.
  const TFTP_HELP = 'The switch sends each file to this app over TFTP. That needs SNMP write access, and UDP port 69 on this computer open to the switch (a firewall is the usual cause).';

  /** The switch's own words for a failure, folded away under "What the switch said". */
  function switchSaid(text) {
    const more = el('details', 'update-last');
    more.appendChild(el('summary', '', 'What the switch said'));
    const raw = el('pre', '', text);
    raw.style.whiteSpace = 'pre-wrap';   // the failure lists what was tried
    more.appendChild(raw);
    return more;
  }

  function renderConfigHistory(host, s) {
    const h = s.cfgHist || {};
    if (h.busy) { host.appendChild(el('div', 'card-sub', h.busy)); return; }
    if (h.error) host.appendChild(el('div', 'panel-err', plainError(h.error)));
    const versions = h.versions || [];
    if (!versions.length) {
      if (h.storeFailed) {
        // The copy the button asked for did not arrive: say what that means,
        // keep the switch's words one tap away, and offer the button again.
        const err = el('div', 'panel-err', 'The switch did not send its configuration, so no version was stored.');
        err.setAttribute('role', 'alert');
        host.appendChild(err);
        host.appendChild(el('div', 'card-sub', TFTP_HELP + ' Try again once that is sorted.'));
        host.appendChild(switchSaid(h.storeFailed));
      } else if (!h.error) {
        host.appendChild(el('div', 'card-sub',
          'No versions are stored for ' + s.host + ' yet.'));
      }
      if (h.storeFailed || !h.error) {
        // Nothing to look at yet, so offer the one thing that makes a version.
        const now = el('button', 'btn', h.storeFailed ? 'Try again' : 'Store a version now');
        now.type = 'button'; now.style.width = 'auto'; now.style.marginTop = '10px';
        now.title = 'Fetches the running configuration and keeps it as the first version';
        now.addEventListener('click', () => {
          s.cfgHist = Object.assign(s.cfgHist || {}, { busy: 'Fetching the configuration from the switch\u2026', error: null, storeFailed: null });
          repaintConfig(s);
          fetchConfigs(s).then(() => {
            if (s.cfgError) { s.cfgHist.busy = null; s.cfgHist.storeFailed = s.cfgError; s.cfgError = null; repaintConfig(s); return; }
            loadConfigHistory(s);
          });
        });
        host.appendChild(now);
      }
      return;
    }
    const canCompareNewest = !!(s.docs && s.docs.running && s.docs.running.text);
    host.appendChild(el('div', 'card-sub', nOf(versions.length, 'stored version') + ', newest first.'));
    host.appendChild(leftOutWarning(s));
    const rows = versions.map((v, i) => [
      dateTimeOf(v.at) + (i === 0 ? ' (newest)' : ''),
      WHY_STORED[v.reason] || '',
      v.hash,
      actGroup([
        actBtn('View', () => showConfigVersion(s, v, 'view'), null, 'Show this version'),
        // The newest compared with itself says nothing unless running is held.
        (i > 0 || canCompareNewest)
          ? actBtn('Compare', () => showConfigVersion(s, v, 'compare'), null, 'What changed since this version')
          : null,
        actBtn('Download', () => downloadVersion(s, v), null, 'Save this version as a file'),
        s.target ? restoreButton(s, v) : null
      ])
    ]);
    host.appendChild(plainTable(s, ['Stored', 'Reason', 'Fingerprint', ''], rows));
    if (h.restored) host.appendChild(restoredNote(s, h.restored));

    const shown = h.shown;
    if (!shown) return;
    const when = dateTimeOf(shown.version.at);
    if (shown.mode === 'view') {
      host.appendChild(el('div', 'card-sub', 'Stored version from ' + when + ' \u00b7 ' +
        shown.version.text.split('\n').length.toLocaleString() + ' lines'));
      const pre = document.createElement('pre');
      pre.textContent = shown.version.text;
      host.appendChild(pre);
      return;
    }
    const changed = shown.diff.filter((d) => d.t !== ' ').length;
    host.appendChild(el('div', 'card-sub', changed
      ? nOf(changed, 'differing line') + ' from the version of ' + when + ' to ' + shown.against.label +
        '.'
      : 'The version of ' + when + ' is identical to ' + shown.against.label + '.'));
    if (changed) host.appendChild(diffPre(shown.diff));
  }

  // Restore one stored version to startup. The switch reads it over TFTP;
  // running is not touched, so it takes effect at the next reboot.
  function restoreButton(s, v) {
    const btn = el('button', 'btn btn-sm', 'Restore to startup'); btn.type = 'button';
    btn.title = 'Make this version the configuration the switch starts with';
    withConfirm(btn, (e) => runButtonAction(e.currentTarget, {
      failLabel: 'Restore to startup',
      spinLabel: 'Restoring…',
      run: async () => {
        s.writeBusy = true;
        try { return await sidePost('/api/config/restore', { target: s.target, id: v.id }); }
        finally { s.writeBusy = false; }
      },
      ok: (r) => r && r.ok,
      error: (r) => (r && r.error) || 'the switch gave no reason',
      onApplied: (r) => {
        appLog('warn', 'Stored configuration restored to startup', { host: s.host, id: v.id, dropped: r.dropped.length, added: r.added.length });
        markConfigDirty(s);
        s.cfgHist.restored = Object.assign({ when: dateTimeOf(v.at) }, r);
        repaintConfig(s);
      }
    }), { danger: true,
      explain: 'Replaces the startup configuration with the version of ' + dateTimeOf(v.at) + '. The running configuration stays as it is until the switch restarts. Passwords and keys are not in a stored version, so the switch keeps its present ones.' });
    return btn;
  }

  // What a restore left: the version is in startup, and any line the switch
  // did not take as sent (beyond its "!" separators) is named.
  function restoredNote(s, r) {
    const box = el('div', 'card-sub');
    const odd = r.dropped.length + r.added.length;
    box.appendChild(el('div', '', 'Startup now holds the version of ' + r.when + '. It takes effect when the switch restarts.' +
      (odd || r.secretsDiffer ? '' : ' Startup was read back and holds every line of it.')));
    if (r.secretsKept) box.appendChild(el('div', '', 'The version has no passwords and keys in it, so startup has the ones the switch uses now.'));
    if (r.secretsDiffer) box.appendChild(el('div', '', 'The switch did not take ' + nOf(r.secretsDiffer, 'line') + ' with passwords or keys as sent. Check that you can still sign in before you restart it.'));
    const banners = r.bannersLeftOut || [];
    if (banners.length) {
      box.appendChild(el('div', '', 'The switch does not take a login banner in a file copied in, so the ' +
        banners.map((b) => '"' + b + '"').join(' and ') + ' banner was left out. Once the switch has restarted with this version, ' +
        'set the banner again on the Login Settings page and save the configuration.'));
    }
    if (odd) {
      box.appendChild(el('div', '', 'Read back, startup differs from the version in ' + nOf(odd, 'line') + '. The switch leaves out an empty ' +
        '"aaa server radius dynamic-author" block from any file copied in; check anything else before restarting.'));
      const pre = document.createElement('pre');
      pre.textContent = r.dropped.map((l) => '\u2212 ' + l).concat(r.added.map((l) => '+ ' + l)).join('\n');
      box.appendChild(pre);
    }
    const actions = el('div', 'maint-row');
    const now = el('button', 'btn', 'Restart the switch now'); now.type = 'button';
    withConfirm(now, (e) => rebootAction(e.currentTarget, s, { seconds: 0 }), { danger: true });
    actions.appendChild(now);
    box.appendChild(actions);
    return box;
  }

  function storeDoc(s, key, text, via) {
    s.docs = s.docs || {};
    const label = (CFG_DOCS.find((d) => d.key === key) || {}).label || key;
    s.docs[key] = {
      key, label, text, via,
      bytes: text.length,
      lines: text.split('\n').length,
      at: new Date()
    };
    s.cfgView = key;
  }

  /**
   * Pull both configurations and diff them in one action. They are fetched
   * one after the other rather than together: each is a separate TFTP
   * transfer triggered by a row in rlCopyTable, and switches do not
   * reliably handle two in flight at once.
   */
  async function fetchConfigs(s, skipHealthReload) {
    if (!s.target) return;
    s.cfgDone = null;
    // Pause background polling while fetching configs over TFTP (the config
    // check). If saveLeft (a save) already set the flag, leave it for that caller
    // to clear; only this call owns it when it set it itself.
    const ownsBusy = !s.writeBusy;
    if (ownsBusy) s.writeBusy = true;
    s.cfgError = null;
    try {
      for (const kind of ['running', 'startup']) {
        s.cfgBusy = 'Fetching ' + kind + '-config over TFTP\u2026';
        repaintConfig(s);
        const r = await fetch('/api/config/fetch', {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ target: s.target, kind })
        });
        const body = await r.json();
        if (!r.ok || body.error) throw new Error(body.error || 'fetch failed');
        storeDoc(s, kind, body.text, 'received over TFTP');
      }
      s.cfgBusy = null;
      /**
       * Startup first, running second, so the marks read the way the
       * question is asked. The saved configuration is the baseline and
       * the running one is what the switch is doing now, which makes "+"
       * a line that is running but unsaved -- what a reload would lose --
       * and "-" a line that is saved but no longer in effect. The other
       * way round the signs are technically true and consistently read
       * backwards.
       */
      s.cfgStale = false;   // fresh pull - the diff is current again
      if (s.cfgHist) s.cfgHist.versions = null;   // the fetch may have stored a version
      s.cfgDiff = diffLines(s.docs.startup.text, s.docs.running.text);
      const changed = s.cfgDiff.filter((d) => d.t !== ' ').length;
      // Open on the comparison when there are differences, and also when
      // the switch says it has unsaved changes but the two files match --
      // that combination needs explaining, and the explanation lives on
      // the comparison view.
      s.cfgView = (changed || switchSaysUnsaved(s)) ? 'diff' : 'running';
      appLog('info', 'Configurations fetched and compared', { host: s.host, changed });
    } catch (e) {
      s.cfgBusy = null; s.cfgError = e.message;
      appLog('error', 'Configuration fetch failed', { host: s.host, message: e.message });
    }
    // Fetching configs does not change any switch state (interfaces, VLANs,
    // etc.) - it just pulls the running/startup files - so there is no reason to
    // re-walk all 44 health tables here. Refresh only the cheap saved-state
    // scalar so the "config saved" badge is current. (The auto-diff path passes
    // skipHealthReload and does its own badge refresh, so it skips even this.)
    if (ownsBusy) {
      s.writeBusy = false;
      if (!skipHealthReload) {
        refreshScalars(s, { rlRunningCDBequalToStartupCDB: '1.3.6.1.4.1.9.6.1.101.1.13' })
          .then(() => { repaintConfigBadge(s); repaintConfig(s); })   // overlay banner reflects the fresh flag too
          .catch(() => {});
      }
    }
    repaintConfig(s);
    repaintConfigBadge(s);
  }

  const SAVED_FLAG = '1.3.6.1.4.1.9.6.1.101.1.13';   // rlRunningCDBequalToStartupCDB
  /** What the page holds for the switch's saved flag: running equals startup, or not. */
  function setSavedFlag(s, saved) {
    if (!s.health || !s.health.scalars) return;
    s.health.scalars.rlRunningCDBequalToStartupCDB = { value: saved ? 1 : 2, display: String(saved), oid: SAVED_FLAG + '.0' };
  }

  /**
   * The unsaved bar while the switch saves: a "Saving…" button stands in for
   * Save to startup, whose own label and state other code sets (withConfirm,
   * paintStaleBar). The bar itself stays, as the changes are not saved yet.
   */
  function paintSaving(s) {
    const btn = s.unsavedSave;
    if (!btn) return;
    if (s._savingBtn) { s._savingBtn.remove(); s._savingBtn = null; }
    btn.hidden = !!s.cfgSaving;
    if (!s.cfgSaving) return;
    s._savingBtn = el('button', 'btn primary', 'Save to startup');
    s._savingBtn.type = 'button';
    btn.parentNode.insertBefore(s._savingBtn, btn.nextSibling);
  }

  /**
   * Save the running configuration over startup. Everything that says
   * "unsaved" goes on saying it until the switch confirms the copy: a save
   * takes seconds, and one that fails leaves the changes to be lost.
   */
  async function syncConfigs(s) {
    if (!s.target || s.cfgSaving) return;
    // Suspend background polling for the whole save: a config copy is heavy on
    // the switch and must not share the agent with health walks or probes.
    s.writeBusy = true;
    s.cfgSaving = true;
    s.cfgBusy = 'Saving the running configuration to startup\u2026';
    s.cfgError = null; s.cfgDone = null; s.cfgSaveFailed = false;
    const writes = s.cfgWrites || 0;
    paintSaving(s);
    repaintConfig(s);
    appLog('info', 'Saving running-config to startup', { host: s.host });
    let failed = null;
    try {
      await runButtonAction(s._savingBtn, {
        failLabel: 'Save to startup', spinLabel: 'Saving\u2026',
        run: () => apiPost('/api/config/sync', { target: s.target, from: 'running', to: 'startup' }),
        settle: async ({ body }) => {
          appLog('info', 'Running configuration saved to startup', { host: s.host, state: body.state, method: body.method, shape: body.shape });
          failed = await saveLeft(s, body);
        }
      }).then((r) => { if (!r.ok || (r.body && r.body.error)) throw new Error((r.body && r.body.error) || 'the switch gave no reason'); });
      // A setting changed while the switch was saving may not be in startup.
      if (!failed) setSavedFlag(s, (s.cfgWrites || 0) === writes);
    } catch (e) {
      failed = 'Could not save the configuration: ' + e.message;
      appLog('error', 'Configuration sync failed', { host: s.host, message: e.message });
    }
    s.cfgSaving = false; s.cfgBusy = null; s.writeBusy = false;
    s.cfgError = failed;
    if (!failed) s.cfgDone = 'Saved. Startup now matches running.';
    paintSaving(s);
    repaintConfigBadge(s);
    if (failed) { s.cfgSaveFailed = true; openConfigDiff(s); }
    repaintConfig(s);
    // No full health walk after a save: a save changes only the saved-vs-running
    // state (already reflected in the badge), not interfaces/VLANs/etc.
  }

  /**
   * After a copy the switch finished: null when startup holds running, else
   * what is wrong. The answer says so itself, or the switch's saved flag does
   * (one GET); only when neither does are both files fetched and compared.
   */
  async function saveLeft(s, body) {
    let saved = body.alreadyEqual || /match|equal|same/i.test(String(body.state || ''));
    if (!saved) {
      await refreshScalars(s, { rlRunningCDBequalToStartupCDB: SAVED_FLAG });
      saved = !switchSaysUnsaved(s);
    }
    if (saved) {
      if (s.docs && s.docs.running && s.docs.startup) {
        s.docs.startup = Object.assign({}, s.docs.running, { label: s.docs.startup.label, key: 'startup' });
        s.cfgDiff = diffLines(s.docs.startup.text, s.docs.running.text);
      }
      s.cfgStale = false;
      return null;
    }
    s.cfgBusy = 'Re-reading both configurations to confirm\u2026';
    repaintConfig(s);
    await fetchConfigs(s, true);
    if (s.cfgError) return 'The switch reported the copy finished, but it still reports unsaved changes.';
    s.cfgView = 'diff';
    const left = s.cfgDiff.filter((d) => d.t !== ' ').length;
    return left ? 'The switch reported the copy finished, but the two configurations still differ by ' + nOf(left, 'line') + '.' : null;
  }

  /** Fetch one configuration and save it straight to disk. */
  function backupConfig(s, kind) {
    if (!s.target) return;
    s.cfgBusy = 'Fetching ' + kind + '-config\u2026';
    s.cfgError = null;
    repaintPanel(s, 'summary'); repaintPanel(s, 'backup');
    appLog('info', 'Backing up configuration', { host: s.host, kind });
    fetch('/api/config/fetch', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target, kind })
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        s.cfgBusy = null;
        if (!ok || body.error) {
          s.cfgError = body.error || 'Configuration fetch failed.';
          appLog('error', 'Backup failed', { host: s.host, kind, message: s.cfgError });
          openConfigDiff(s);            // the error belongs where the detail is
        } else {
          storeDoc(s, kind, body.text, 'received over TFTP');
          download(kind + '-' + safeHost(s.host) + '-' + stamp() + '.txt', body.text);
          appLog('info', 'Configuration backed up', { host: s.host, kind, bytes: body.bytes });
        }
        repaintPanel(s, 'summary');
        repaintConfig(s);
      })
      .catch((e) => {
        s.cfgBusy = null; s.cfgError = e.message;
        repaintPanel(s, 'summary'); repaintPanel(s, 'backup');
      });
  }

  /** Open the configuration overlay, fetching and diffing if needed. */
  function openConfigDiff(s) {
    // Design v4: the compare is Maintain > Configuration > Unsaved changes.
    if (s.subMode === 'ready') { showPage(s, 'config', true); return; }
    openOverlay(s, 'cfgOverlay');
    repaintConfig(s);
    if (s.cfgSaveFailed) { s.cfgSaveFailed = false; return; }   // it opened to say so
    const have = s.docs && s.docs.running && s.docs.startup;
    // Always re-fetch when opening this from the "not saved" card: the whole
    // point is to show the CURRENT difference, and the configs on file may be
    // stale from a previous view (which is why the second click used to show old
    // data and force a manual Fetch). Also fetch when nothing is on file yet or
    // a tool change is pending. Skip only if a fetch/save is already running.
    if (!s.cfgBusy && !s.cfgSaving) {
      s.cfgPendingFromTool = false;
      fetchConfigs(s, true);   // show the up-to-date diff; no whole-switch walk
    } else if (!have) {
      // A fetch is in flight already; nothing to do.
    }
  }

  /** What the switch itself says about whether it has been saved. */
  function switchSaysUnsaved(s) {
    const cell = s.health && s.health.scalars && s.health.scalars.rlRunningCDBequalToStartupCDB;
    if (!cell) return false;
    // TruthValue: true(1) = equal = saved. Prefer the raw value (robust to any
    // display format), fall back to the display text.
    if (cell.value !== undefined && cell.value !== null) {
      return !(Number(cell.value) === 1 || /true|yes|equal/i.test(String(cell.value)));
    }
    return !/true|yes|equal/i.test(String(cell.display));
  }

  function repaintConfig(s) {
    // The download buttons on Backup and tech-support wait on the same
    // fetch (s.cfgBusy), so they follow it too, or they stay greyed out
    // after a fetch that ended while another page was open.
    repaintPanel(s, 'backup');
    if (!s.cfgBody) return;
    clear(s.cfgBody);
    s.cfgStatus.textContent = s.target ? s.host : '';
    /**
     * While the switch is being written to, the way out is removed rather
     * than merely discouraged. Closing mid-save looks to the operator like
     * the save was abandoned -- and they cannot tell that it was not,
     * which is the worst possible thing to be unsure about after pressing
     * a button that overwrites a configuration.
     */
    const saving = !!s.cfgSaving;
    s.cfgClose.style.display = saving ? 'none' : '';
    s.cfgOverlay.classList.toggle('busy', saving);
    paintConfigPanel(s, s.cfgBody);
  }

  /**
   * Line diff via a longest-common-subsequence table. Configurations are a
   * few hundred lines, so the quadratic table is comfortably affordable and
   * gives a genuine minimal diff rather than a naive line-by-line compare
   * that reports everything after an insertion as changed.
   */
  /**
   * Line diff, by longest common subsequence.
   *
   * The LCS table is quadratic -- two 16,000-line configurations would ask
   * for a gigabyte and take about five seconds -- so the parts that
   * obviously match are removed first. Two configurations from the same
   * switch share almost everything; trimming the common head and tail
   * leaves the handful of lines that actually differ, and the expensive
   * algorithm only ever sees those.
   */
  function diffLines(aText, bText) {
    const aAll = String(aText || '').replace(/\r/g, '').split('\n');
    const bAll = String(bText || '').replace(/\r/g, '').split('\n');

    let head = 0;
    while (head < aAll.length && head < bAll.length && aAll[head] === bAll[head]) head++;
    let tail = 0;
    while (tail < aAll.length - head && tail < bAll.length - head &&
      aAll[aAll.length - 1 - tail] === bAll[bAll.length - 1 - tail]) tail++;

    const a = aAll.slice(head, aAll.length - tail);
    const b = bAll.slice(head, bAll.length - tail);
    const n = a.length, m = b.length;
    const lcs = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) {
        lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
      }
    }
    const out = [];
    let i = 0, j = 0;
    while (i < n && j < m) {
      if (a[i] === b[j]) { out.push({ t: ' ', text: a[i] }); i++; j++; }
      else if (lcs[i + 1][j] >= lcs[i][j + 1]) { out.push({ t: '-', text: a[i] }); i++; }
      else { out.push({ t: '+', text: b[j] }); j++; }
    }
    while (i < n) out.push({ t: '-', text: a[i++] });
    while (j < m) out.push({ t: '+', text: b[j++] });

    // Put the trimmed parts back, so callers still see whole documents and
    // the block-aware context has the headers it needs.
    const result = [];
    for (let k = 0; k < head; k++) result.push({ t: ' ', text: aAll[k] });
    for (const row of out) result.push(row);
    for (let k = aAll.length - tail; k < aAll.length; k++) result.push({ t: ' ', text: aAll[k] });
    return result;
  }

  function renderDiff(host, diff, s) {
    const changed = diff.filter((d) => d.t !== ' ').length;
    const unsaved = switchSaysUnsaved(s);
    host.appendChild(el('div', 'card-sub', changed
      // Said in terms of the running configuration, because that is the
      // one being changed: a "+" is something you added and have not
      // saved, a "-" is something you removed that a reload would bring
      // back.
      ? nOf(changed, changed ? nOf(changed, 'differing line') + '.' : 'running-config and startup-config are identical.') + '. "+" was added to the running configuration; ' +
        '"\u2212" was removed from it and is still in startup.'
      : 'running-config and startup-config are identical.'));

    /**
     * The switch's "unsaved" flag and the file contents answer different
     * questions. The flag means something has been written since the last
     * save; the files can still match if a setting was changed and changed
     * back. Power-cycling a PoE port does exactly that -- it writes the
     * port's admin state twice -- so the pair can disagree without either
     * being wrong, and the disagreement is worth explaining rather than
     * leaving as a dead end.
     */
    if (!changed && unsaved) {
      host.appendChild(el('div', 'panel-note',
        'The switch still reports unsaved changes even though the two files match.'));
    }

    // Offer the save whenever the switch considers itself unsaved, whether
    // or not that shows up as differing lines.
    if ((changed || unsaved) && s) {
      const bar = el('div', 'cfg-sync');
      bar.appendChild(el('div', 'card-sub', changed
        ? 'The running configuration has not been saved. A reload would revert these ' +
          nOf(changed, 'line') + ' to the startup configuration.'
        : 'The switch reports unsaved changes. Saving clears that.'));
      const go = el('button', 'btn', 'Save running to startup');
      go.type = 'button'; go.style.width = 'auto';
      go.title = 'Copies running-config over startup-config on the switch';
      // Two taps (B8): the first arms the button, the second overwrites startup.
      withConfirm(go, () => syncConfigs(s), { danger: true });

      bar.appendChild(go);
      host.appendChild(bar);
    }
    host.appendChild(diffPre(diff));
  }

  /**
   * A diffLines result as a <pre class="diff">: "+"/"\u2212" lines with their
   * block context, unchanged runs folded. The one renderer for every diff
   * view (startup vs running, and config history).
   */
  function diffPre(diff) {
    const pre = document.createElement('pre');
    pre.className = 'diff';
    const show = visibleDiffLines(diff);
    let run = 0;
    for (let k = 0; k < diff.length; k++) {
      const d = diff[k];
      if (!show.has(k)) { run++; continue; }
      if (run) { pre.appendChild(el('span', 'diff-skip', '  \u22ef ' + nOf(run, 'unchanged line') + '\n')); run = 0; }
      pre.appendChild(el('span', d.t === '+' ? 'diff-add' : (d.t === '-' ? 'diff-del' : 'diff-same'),
        (d.t === ' ' ? '  ' : d.t + ' ') + d.text + '\n'));
    }
    if (run) pre.appendChild(el('span', 'diff-skip', '  \u22ef ' + nOf(run, 'unchanged line') + '\n'));
    return pre;
  }

  /**
   * Which lines to print around each change.
   *
   * A few lines of context is the wrong unit for a switch configuration.
   * "snmp trap link-status" added to two ports shows up as two identical
   * one-line changes, and three lines either side often does not reach the
   * `interface` header -- so the diff tells you *what* changed and leaves
   * you to work out *where*, which is the part you actually needed.
   *
   * A configuration is made of blocks: an unindented header with indented
   * lines under it. So a change inside a block shows the whole block, and
   * the header names the interface, the VLAN, the line. Changes outside
   * any block keep the usual few lines of context.
   */
  function visibleDiffLines(diff, contextLines) {
    const context = contextLines === undefined ? 3 : contextLines;
    const show = new Set();
    const isHeader = (text) => /^\S/.test(text) && !/^!/.test(text);
    const isBlank = (text) => !String(text).trim();

    for (let k = 0; k < diff.length; k++) {
      if (diff[k].t === ' ') continue;

      // Walk back to the header of the block this line sits in.
      let start = k;
      let inBlock = false;
      for (let i = k; i >= 0; i--) {
        const text = diff[i].text;
        if (isBlank(text)) break;
        if (isHeader(text)) {
          // A header only opens a block if the changed line is indented
          // under it; otherwise the change *is* a top-level line.
          if (i < k && /^\s/.test(diff[k].text)) { start = i; inBlock = true; }
          else if (i === k) { start = i; }
          break;
        }
        start = i;
      }

      if (!inBlock) {
        for (let i = Math.max(0, k - context); i <= Math.min(diff.length - 1, k + context); i++) {
          show.add(i);
        }
        continue;
      }

      // Forward to the end of the block: the next unindented line, or a
      // blank, whichever comes first.
      let end = k;
      for (let i = start + 1; i < diff.length; i++) {
        const text = diff[i].text;
        if (isBlank(text) || isHeader(text)) break;
        end = i;
      }
      for (let i = start; i <= end; i++) show.add(i);
    }
    return show;
  }
