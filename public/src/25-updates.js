  // =================================================================
  // 25-updates.js: The Updates window: the installed version, the newest
  // GitHub release and its notes, Install and Go back. The repository is
  // public, so the app checks and downloads without a token.
  // =================================================================
  // The server does the work (go/internal/updater, the starter). This window only
  // shows its status and asks it to act; nothing installs without a click.

  const updateToggleEl = document.getElementById('update-toggle');
  const updateDialogEl = document.getElementById('update-dialog');
  const updateBodyEl = updateDialogEl.querySelector('.update-body');
  let updateBusyTimer = null;

  function updateFmtTime(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    return isNaN(d) ? '' : dateTimeOf(d);
  }

  // The last thing an update did, in words (the starter writes it).
  function updateOutcomeText(o) {
    if (!o) return null;
    const when = updateFmtTime(o.at);
    if (o.kind === 'installed') return { tone: 'good', text: 'Updated from ' + o.from + ' to ' + o.version + ' on ' + when + '.' };
    // Going back on request is not a fault; going back by itself is.
    if (o.kind === 'rolled-back') return { tone: /asked/.test(o.message || '') ? '' : 'crit', text: 'Went back from ' + o.from + ' to ' + o.version + ' on ' + when + ' (' + o.message + ').' };
    if (o.kind === 'install-failed') return { tone: 'crit', text: 'The update' + (o.version ? ' to ' + o.version : '') + ' was not installed on ' + when + ': ' + o.message };
    if (o.kind === 'rollback-failed') return { tone: 'crit', text: 'Going back failed on ' + when + ': ' + o.message };
    return null;
  }

  function setUpdateBadge(st) {
    updateToggleEl.classList.toggle('has-update', !!(st && st.available));
    updateToggleEl.title = st && st.available ? 'Version ' + st.latest.version + ' is available' : 'Updates';
  }

  // ---- an update in progress ----
  // Install answers at once; the server then reports each step, the bytes
  // downloaded, the packages installed and a log in status().progress
  // (update-progress.js). The watch below polls it every second, paints it
  // in place, carries on through the restart (when the app does not answer,
  // the time keeps counting from the last answer), and once the app answers
  // as the new version, reloads the page and opens this window again on the
  // result. Go back uses the same watch with no steps.
  let updateWatch = null;
  const UPDATE_REOPEN_KEY = 'sbs-update-reopen';
  // A service installed before 2.17.1 waits longer after each restart until
  // its next start (service-location.js), so this allows for one long wait.
  const UPDATE_WAIT_MAX_MS = 10 * 60 * 1000;

  // "8 s", "1 min 05 s", "1 h 02 min".
  function updateDur(ms) {
    const t = Math.max(0, Math.round((ms || 0) / 1000));
    if (t < 60) return t + ' s';
    const m = Math.floor(t / 60);
    if (m < 60) return m + ' min ' + String(t % 60).padStart(2, '0') + ' s';
    return Math.floor(m / 60) + ' h ' + String(m % 60).padStart(2, '0') + ' min';
  }
  // "0:12" for the log's time column.
  function updateStamp(ms) {
    const t = Math.max(0, Math.round((ms || 0) / 1000));
    return Math.floor(t / 60) + ':' + String(t % 60).padStart(2, '0');
  }

  // One step's note: how far it has got while running, what it did and how
  // long it took once done.
  function updateStepNote(step, serverNow, waiting) {
    const d = step.detail || {};
    const took = step.startedAt && step.endedAt ? updateDur(step.endedAt - step.startedAt) : '';
    if (step.state === 'done') {
      if (d.bytes != null && step.id === 'download') return fmtBytes(d.bytes) + ' · ' + took;
      if (d.total != null && step.id === 'dependencies') return d.total + ' packages · ' + took;
      return took;
    }
    if (step.state === 'failed') return 'stopped' + (took ? ' after ' + took : '');
    if (step.state !== 'running') return '';
    if (step.id === 'restart' && waiting) return waiting;
    if (d.bytes != null) {
      return fmtBytes(d.bytes) + (d.total ? ' of ' + (d.approx ? 'about ' : '') + fmtBytes(d.total) + ' (' + Math.round(step.fraction * 100) + '%)' : ' so far');
    }
    if (d.done != null) return d.done + ' of ' + d.total + ' packages';
    return step.startedAt ? updateDur(serverNow - step.startedAt) : '';
  }

  // The progress block: built once, then painted in place every second so
  // the open log keeps its scroll.
  function buildUpdateProgress() {
    const box = el('div', 'update-progress');
    box.titleEl = el('div', 'section-title', '');
    box.bar = el('div', 'update-bar');
    box.fill = el('div', 'update-bar-fill');
    box.bar.appendChild(box.fill);
    box.bar.setAttribute('role', 'progressbar');
    box.bar.setAttribute('aria-valuemin', '0'); box.bar.setAttribute('aria-valuemax', '100');
    box.timeEl = el('div', 'update-msg', '');
    box.stepsEl = el('ol', 'update-steps');
    box.logBox = el('details', 'update-log');
    box.logSummary = el('summary', '', 'Show the log');
    box.logText = el('pre', 'update-notes update-log-text', '');
    box.logBox.appendChild(box.logSummary); box.logBox.appendChild(box.logText);
    box.logLines = 0;
    const sumText = () => { box.logSummary.textContent = (box.logBox.open ? 'Hide the log' : 'Show the log') + ' (' + box.logLines + ' lines)'; };
    box.sumText = sumText;
    box.logBox.addEventListener('toggle', () => {
      sumText();
      if (box.logBox.open) box.logText.scrollTop = box.logText.scrollHeight;
    });
    for (const n of [box.titleEl, box.bar, box.timeEl, box.stepsEl, box.logBox]) box.appendChild(n);
    return box;
  }

  // prog: the server's run (with estimate); age: ms since that answer;
  // waiting: the restart step's note while the app is away.
  function paintUpdateProgress(box, prog, opts) {
    opts = opts || {};
    const age = opts.age || 0;
    const serverNow = (opts.serverNow || Date.now()) + age;
    const est = prog.estimate || {};
    const ended = prog.state === 'done' || prog.state === 'failed';
    box.titleEl.textContent = (prog.state === 'failed' ? 'Update to ' : prog.state === 'done' ? 'Updated to ' : 'Updating to ') + prog.version;
    const frac = prog.state === 'done' ? 1 : (est.fraction || 0);
    box.fill.style.transform = 'scaleX(' + frac.toFixed(3) + ')';
    box.bar.classList.toggle('crit', prog.state === 'failed');
    box.bar.setAttribute('aria-valuenow', String(Math.round(frac * 100)));

    const elapsed = (est.elapsedMs || 0) + (ended ? 0 : age);
    let time = (ended ? 'Took ' : '') + updateDur(elapsed) + (ended ? '' : ' so far');
    if (!ended) {
      const left = Math.max(0, (est.remainingMs || 0) - age);
      if (est.slow) time += ' · taking longer than ' + (prog.basis === 'last' ? 'last time' : 'usual');
      else if (left < 5000) time += ' · almost done';
      else time += ' · about ' + updateDur(left) + ' left' + (prog.basis === 'last' ? '' : ' (a rough guess: no update has been timed on this computer yet)');
    }
    box.timeEl.textContent = time;
    box.timeEl.className = 'update-msg' + (prog.state === 'failed' ? ' crit' : prog.state === 'done' ? ' good' : '');
    if (prog.state === 'failed' && prog.error) box.timeEl.textContent += '. Nothing was changed: ' + prog.error;

    clear(box.stepsEl);
    for (const step of prog.steps || []) {
      const li = el('li', 'update-step ' + step.state);
      const mark = el('span', 'update-step-mark');
      if (step.state === 'running') mark.appendChild(el('span', 'spinner inline'));
      else mark.textContent = step.state === 'done' ? '✓' : step.state === 'failed' ? '✕' : '○';
      li.appendChild(mark);
      li.appendChild(el('span', 'update-step-label', step.label));
      li.appendChild(el('span', 'update-step-note', updateStepNote(step, serverNow, opts.waiting)));
      box.stepsEl.appendChild(li);
    }

    const lines = prog.log || [];
    box.logLines = lines.length; box.sumText();
    const pre = box.logText;
    const atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 4;
    pre.textContent = lines.map((l) => updateStamp(l.at) + '  ' + l.text).join('\n');
    if (atBottom) pre.scrollTop = pre.scrollHeight;
  }

  // The run as it is while the app does not answer: it is restarting. The
  // check before the restart ends within a second, often between two polls,
  // so the last answer can still show it running; shown as it was, its timer
  // would count the whole restart. `at` is the server's time at that answer.
  function restartingView(prog, at) {
    const steps = (prog.steps || []).map((s) => Object.assign({}, s));
    const restart = steps.find((s) => s.id === 'restart');
    if (!restart || restart.state === 'done' || restart.state === 'failed') return prog;
    for (const s of steps) if (s !== restart && s.state === 'running') { s.state = 'done'; s.endedAt = at; s.fraction = 1; }
    if (restart.state !== 'running') { restart.state = 'running'; restart.startedAt = at; }
    return Object.assign({}, prog, { state: 'restarting', steps });
  }

  function stopUpdateWatch() {
    if (updateWatch) clearTimeout(updateWatch.timer);
    updateWatch = null;
  }

  // Follow an install (st.progress) or a go-back until the app is back.
  function startUpdateWatch(st, before) {
    stopUpdateWatch();
    clear(updateBodyEl);
    const w = updateWatch = { before, st, at: Date.now(), lastOk: Date.now(), away: null, box: null };
    // A go-back has no steps; the progress it carries is the last install's.
    const live = st.progress && (st.progress.state === 'running' || st.progress.state === 'restarting');
    if (live) {
      w.box = buildUpdateProgress();
      updateBodyEl.appendChild(w.box);
    } else {
      w.msg = el('div', 'update-msg', 'Going back to ' + ((st.previous && st.previous.version) || 'the previous version') + ': restarting…');
      updateBodyEl.appendChild(w.msg);
    }
    updateBodyEl.appendChild(el('div', 'card-sub',
      'You can close this window: the update carries on, and opening Updates again shows where it is. Collection pauses only for the restart.'));
    const paint = () => {
      const age = Date.now() - w.at;
      let waiting = null;
      if (w.st.phase === 'restarting' || w.away) {
        waiting = w.away ? 'The app is restarting · ' + updateDur(Date.now() - w.away) : 'Stopping the running version…';
      }
      const prog = w.box && w.away ? restartingView(w.st.progress, w.st.now) : w.st.progress;
      if (w.box) paintUpdateProgress(w.box, prog, { age, serverNow: w.st.now, waiting });
      else if (waiting) w.msg.textContent = 'Going back: ' + waiting.charAt(0).toLowerCase() + waiting.slice(1);
    };
    const next = () => { if (updateWatch === w) w.timer = setTimeout(tick, 1000); };
    const tick = () => {
      getJson('/api/update/status').then((s2) => {
        if (updateWatch !== w) return;
        w.lastOk = Date.now();
        const outcomeAt = s2.lastOutcome && s2.lastOutcome.at;
        const back = s2.phase !== 'restarting' && (s2.current !== before.current || outcomeAt !== before.outcomeAt);
        if (back) {
          // The app answered again after its restart.
          stopUpdateWatch();
          setUpdateBadge(s2);
          if (s2.current !== before.current) {
            if (w.box) {
              const prog = s2.progress && s2.progress.version === w.st.progress.version ? s2.progress : w.st.progress;
              for (const step of prog.steps) if (step.id === 'restart' && step.state === 'running') { step.state = 'done'; step.endedAt = s2.now; }
              paintUpdateProgress(w.box, prog, { serverNow: s2.now, waiting: null });
              w.box.timeEl.textContent = 'Now running ' + s2.current + '. Reloading the page…';
              w.box.timeEl.className = 'update-msg good';
            }
            try { sessionStorage.setItem(UPDATE_REOPEN_KEY, '1'); } catch (e) { /* only the reopen */ }
            setTimeout(() => location.reload(), 1500);
          } else {
            renderUpdates(s2);
          }
          return;
        }
        w.away = null;
        w.st = s2; w.at = Date.now();
        if (s2.phase === 'idle' && s2.progress && s2.progress.state === 'failed') {
          // Preparing failed: nothing was changed. Show it with its log open.
          stopUpdateWatch();
          renderUpdates(s2, { logOpen: true });
          return;
        }
        paint(); next();
      }).catch(() => {
        if (updateWatch !== w) return;
        if (!w.away) w.away = Date.now();
        if (Date.now() - w.lastOk > UPDATE_WAIT_MAX_MS) {
          stopUpdateWatch();
          toast('The app has not come back after the restart. If you started it without start.bat or the service, start it again.', 'error');
          return;
        }
        paint(); next();
      });
    };
    paint();
    w.timer = setTimeout(tick, 1000);
  }

  function renderUpdates(st, opts) {
    const before = { current: st.current, outcomeAt: st.lastOutcome && st.lastOutcome.at };
    setUpdateBadge(st);
    clearTimeout(updateBusyTimer);
    // An install or a go-back running (perhaps started from another window):
    // follow it instead of offering the buttons.
    if (st.phase === 'downloading' || st.phase === 'preparing' || st.phase === 'restarting') {
      if (!updateWatch) startUpdateWatch(st, before);
      return;
    }
    stopUpdateWatch();
    clear(updateBodyEl);

    // ---- versions ----
    updateBodyEl.appendChild(el('div', 'section-title', 'Version'));
    updateBodyEl.appendChild(el('div', 'update-line', 'Installed: ' + st.current));
    if (st.latest) {
      updateBodyEl.appendChild(el('div', 'update-line',
        'Newest release: ' + st.latest.version + (st.latest.publishedAt ? ' (' + updateFmtTime(st.latest.publishedAt) + ')' : '') +
        (st.available ? '' : ' — you have it')));
    }
    updateBodyEl.appendChild(el('div', 'card-sub', st.checkedAt ? 'Last checked ' + updateFmtTime(st.checkedAt) + '.' : 'Not checked yet.'));
    if (st.checkError) updateBodyEl.appendChild(el('div', 'update-msg crit', st.checkError));
    const outcome = updateOutcomeText(st.lastOutcome);
    if (outcome) updateBodyEl.appendChild(el('div', 'update-msg ' + outcome.tone, outcome.text));
    // Still on the service that runs through Node (installed before 2.73.0).
    if (st.serviceReinstall) {
      updateBodyEl.appendChild(el('div', 'update-msg crit', 'This PC still runs the app through its old Windows service, which needs Node. ' +
        'Run install-service.bat as administrator once, from the app’s folder, to move to the new service. Your saved switches, history and logs are kept.'));
    }
    // The last install, kept across the restart: its steps and log.
    if (st.progress && st.progress.state !== 'running' && st.progress.state !== 'restarting') {
      const box = buildUpdateProgress();
      box.titleEl.remove();
      box.logBox.open = !!(opts && opts.logOpen);
      paintUpdateProgress(box, st.progress, { serverNow: st.now });
      box.timeEl.textContent = (st.progress.state === 'failed'
        ? 'The update to ' + st.progress.version + ' stopped, nothing was changed: ' + st.progress.error
        : 'The update to ' + st.progress.version + ' took ' + updateDur(st.progress.estimate && st.progress.estimate.elapsedMs) + '.');
      const more = el('details', 'update-last');
      more.appendChild(el('summary', '', 'What the last update did'));
      more.appendChild(box);
      if (st.progress.state === 'failed') { more.open = true; }
      updateBodyEl.appendChild(more);
    } else if (st.phaseError) {
      updateBodyEl.appendChild(el('div', 'update-msg crit', 'Update failed, nothing was changed: ' + st.phaseError));
    }

    const actions = el('div', 'row-split update-actions');
    const checkBtn = el('button', 'btn', 'Check now'); checkBtn.type = 'button';
    checkBtn.addEventListener('click', () => runButtonAction(checkBtn, {
      failLabel: 'Check for updates',
      run: () => apiPost('/api/update/check'),
      settle: (res) => renderUpdates(res.body)
    }));
    actions.appendChild(checkBtn);
    updateBodyEl.appendChild(actions);

    // ---- what's new + install ----
    if (st.available) {
      updateBodyEl.appendChild(el('div', 'section-title', 'What’s new in ' + st.latest.version));
      updateBodyEl.appendChild(el('pre', 'update-notes', st.latest.notes || 'No notes were published with this release.'));
      updateBodyEl.appendChild(el('div', 'card-sub',
        'Installing downloads the release, prepares it beside the running app, then restarts the app into it (collection pauses for a few seconds). ' +
        'This window shows each step as it goes. ' +
        'Your saved switches, keys, logs and history are kept. If the new version does not start, the app goes back to ' + st.current + ' by itself.'));
      const installBtn = el('button', 'btn', 'Install ' + st.latest.version + ' and restart'); installBtn.type = 'button';
      withConfirm(installBtn, (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Update',
        spinLabel: 'Starting…',
        run: () => apiPost('/api/update/install'),
        settle: (res) => startUpdateWatch(res.body, before)
      }));
      const row = el('div', 'row-split update-actions'); row.appendChild(installBtn);
      updateBodyEl.appendChild(row);
    }
    if (st.phase === 'checking') {
      updateBodyEl.appendChild(el('div', 'update-msg', 'Checking GitHub…'));
      updateBusyTimer = setTimeout(() => refreshUpdates(), 2000);
    }

    // ---- go back ----
    if (st.previous && !st.available) {
      updateBodyEl.appendChild(el('div', 'section-title', 'Previous version'));
      updateBodyEl.appendChild(el('div', 'card-sub', 'The version you updated from, ' + st.previous.version + ', is kept so you can go back to it. The app restarts.'));
      const backBtn = el('button', 'btn btn-danger', 'Go back to ' + st.previous.version); backBtn.type = 'button';
      withConfirm(backBtn, (e) => runButtonAction(e.currentTarget, {
        failLabel: 'Go back',
        run: () => apiPost('/api/update/rollback'),
        settle: (res) => startUpdateWatch(res.body, before)
      }), { danger: true });
      const row = el('div', 'row-split update-actions'); row.appendChild(backBtn);
      updateBodyEl.appendChild(row);
    }

    // ---- setting ----
    const auto = el('label', 'check-label update-auto');
    const box = el('input'); box.type = 'checkbox'; box.checked = !!st.settings.autoCheck;
    auto.appendChild(box); auto.appendChild(el('span', '', 'Check for updates once a day (never installs on its own)'));
    box.addEventListener('change', () => {
      apiPost('/api/update/settings', { autoCheck: box.checked }).then((res) => {
        if (!res.ok) { toast('Saving the setting failed: ' + ((res.body && res.body.error) || res.status), 'error'); box.checked = !box.checked; return; }
        flashValue(box.parentNode);
      }).catch((e) => { toast('Saving the setting failed: ' + e.message, 'error'); box.checked = !box.checked; });
    });
    updateBodyEl.appendChild(auto);
  }

  function refreshUpdates() {
    return getJson('/api/update/status').then((st) => {
      if (updateDialogEl.classList.contains('open')) renderUpdates(st); else setUpdateBadge(st);
      return st;
    }).catch((e) => {
      if (updateDialogEl.classList.contains('open')) {
        clear(updateBodyEl);
        updateBodyEl.appendChild(el('div', 'update-msg crit', 'Could not read the update status: ' + e.message));
      }
    });
  }

  updateToggleEl.addEventListener('click', () => { updateDialogEl.classList.add('open'); refreshUpdates(); });
  // Closing the window stops only the watching; the update carries on.
  updateDialogEl.querySelector('.update-close').addEventListener('click', () => {
    updateDialogEl.classList.remove('open'); clearTimeout(updateBusyTimer); stopUpdateWatch();
  });
  // The badge follows the server's daily check; this reads its status only.
  // After an update reloaded the page, the window opens again on its result.
  let updateReopen = false;
  try { updateReopen = sessionStorage.getItem(UPDATE_REOPEN_KEY) === '1'; sessionStorage.removeItem(UPDATE_REOPEN_KEY); } catch (e) { /* not kept */ }
  if (updateReopen) updateDialogEl.classList.add('open');
  refreshUpdates();
  setInterval(() => { if (!updateDialogEl.classList.contains('open')) refreshUpdates(); }, 60 * 60 * 1000);
