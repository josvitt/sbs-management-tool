'use strict';

/**
 * Where an update is, for the Updates window: its steps, how far each one
 * has got, a log, and a rough time left.
 *
 * The Node server's run bookkeeping, kept for the browser tests (the Go
 * server's is go/internal/updater): updater.js made one run per Install and
 * called begin / progress / end / fail / line as it worked. The run is kept in memory for the status route
 * and written to updates/last-run.json at each step boundary, so the next
 * version (after the restart) can still show the log and finish the
 * "restart" step with how long it took.
 *
 * The time left comes from how long each step took the last time an update
 * ran on this machine (updates/timings.json); before the first one it uses
 * DEFAULT_MS. A step that reports a fraction (bytes downloaded, packages
 * installed) is estimated from its own rate instead.
 *
 * Pure bookkeeping: no network, no child processes, only plain objects.
 */

const STEPS = [
  { id: 'download', label: 'Download the release' },
  { id: 'unpack', label: 'Unpack it' },
  { id: 'verify', label: 'Check it is the right version' },
  { id: 'dependencies', label: 'Check its dependencies' },
  { id: 'selfcheck', label: 'Check the new version loads' },
  { id: 'restart', label: 'Restart into the new version' }
];
// First-update guesses, from updates on a Windows service install.
const DEFAULT_MS = { download: 15000, unpack: 3000, verify: 1000, dependencies: 90000, selfcheck: 10000, restart: 30000 };
// A release bundle carries its node_modules, so that step only checks them.
const BUNDLED_DEPENDENCIES_MS = 1000;
const MAX_LOG = 400;

// estMs: step id -> estimate that wins over timings and DEFAULT_MS (a run
// from a bundle, whose dependencies step is not the last npm run's length).
function createRun({ version, from, timings, now, estMs }) {
  const clock = now || Date.now;
  const t = (timings && timings.steps) || {};
  const run = {
    version, from,
    startedAt: clock(), endedAt: null,
    state: 'running',            // running | restarting | done | failed
    basis: timings && timings.steps ? 'last' : 'guess',
    steps: STEPS.map((s) => ({
      id: s.id, label: s.label, state: 'pending',
      estMs: estMs && Number(estMs[s.id]) > 0 ? Number(estMs[s.id])
        : Number(t[s.id]) > 0 ? Number(t[s.id]) : DEFAULT_MS[s.id],
      startedAt: null, endedAt: null, fraction: null, detail: null
    })),
    log: [],
    error: null
  };
  return track(run, clock);
}

/** The run's step calls, on a new run or one read back from last-run.json. */
function track(run, clock) {
  clock = clock || Date.now;
  const step = (id) => run.steps.find((s) => s.id === id);

  function line(text) {
    const at = clock() - run.startedAt;
    for (const one of String(text).split(/\r?\n/)) {
      if (!one.trim()) continue;
      run.log.push({ at, text: one.slice(0, 500) });
    }
    if (run.log.length > MAX_LOG) run.log.splice(0, run.log.length - MAX_LOG);
  }
  function begin(id, text) {
    const s = step(id);
    s.state = 'running'; s.startedAt = clock();
    if (id === 'restart') run.state = 'restarting';
    line(text || s.label);
  }
  // fraction: 0..1 or null; detail: { bytes, total, approx } or { done, total }
  function progress(id, fraction, detail) {
    const s = step(id);
    s.fraction = fraction == null ? null : Math.max(0, Math.min(1, fraction));
    if (detail !== undefined) s.detail = detail;
  }
  function end(id, text) {
    const s = step(id);
    s.state = 'done'; s.endedAt = clock(); s.fraction = 1;
    if (text) line(text);
    if (run.steps.every((x) => x.state === 'done')) { run.state = 'done'; run.endedAt = s.endedAt; }
  }
  function fail(message) {
    const s = run.steps.find((x) => x.state === 'running');
    if (s) { s.state = 'failed'; s.endedAt = clock(); }
    run.state = 'failed'; run.endedAt = clock(); run.error = message;
    line('Stopped: ' + message);
  }
  return { run, line, begin, progress, end, fail };
}

/**
 * How far along a run is and roughly how long is left, at `now`:
 * { elapsedMs, remainingMs, fraction, slow }. remainingMs is null once the
 * run has ended. `slow` says the running step is well past its estimate and
 * reports no fraction of its own, so the time left is only a floor.
 */
function estimate(run, now) {
  if (!run) return null;
  const end = run.endedAt || now;
  const total = run.steps.reduce((a, s) => a + s.estMs, 0) || 1;
  let doneWeight = 0; let remaining = 0; let slow = false;
  for (const s of run.steps) {
    if (s.state === 'done') { doneWeight += s.estMs; continue; }
    if (s.state === 'pending') { remaining += s.estMs; continue; }
    if (s.state !== 'running') continue;
    const inStep = now - s.startedAt;
    let f = s.fraction;
    if (f != null && f > 0.05 && f < 1) {
      remaining += inStep * (1 - f) / f;
    } else {
      if (f == null) f = Math.min(0.95, inStep / s.estMs);
      remaining += Math.max(0, s.estMs - inStep);
      if (s.fraction == null && inStep > s.estMs * 1.5) slow = true;
    }
    doneWeight += s.estMs * f;
  }
  const ended = run.state === 'done' || run.state === 'failed';
  return {
    elapsedMs: end - run.startedAt,
    remainingMs: ended ? null : Math.round(remaining),
    fraction: run.state === 'done' ? 1 : Math.min(0.99, doneWeight / total),
    slow
  };
}

/** The step durations of a finished run, for the next run's estimate. */
function timingsOf(run, previous) {
  const steps = Object.assign({}, (previous && previous.steps) || {});
  for (const s of run.steps) {
    if (s.state === 'done' && s.startedAt && s.endedAt) steps[s.id] = s.endedAt - s.startedAt;
  }
  const dl = run.steps.find((s) => s.id === 'download');
  const bytes = dl && dl.detail && dl.detail.bytes ? dl.detail.bytes : (previous && previous.bytes) || null;
  return { at: new Date().toISOString(), steps, bytes };
}

module.exports = { STEPS, DEFAULT_MS, BUNDLED_DEPENDENCIES_MS, createRun, track, estimate, timingsOf };
