'use strict';

// The Updates window while an install runs. GitHub, npm and the restart are
// not real here: the update routes answer from a script built with the
// run bookkeeping the server's answers follow (support/update-progress.js), so the page sees the
// shapes the server sends.
const { test, expect } = require('./fixtures');
const progress = require('./support/update-progress');

const FROM = '9.0.0';
const TO = '9.1.0';

function statusOf(extra) {
  return Object.assign({
    current: FROM, repo: 'x/y', settings: { autoCheck: true },
    checkedAt: '2026-12-01T10:00:00Z', checkError: null,
    latest: { version: TO, tag: 'v' + TO, name: 'v' + TO, notes: 'Notes for ' + TO, publishedAt: '2026-12-01T09:00:00Z' },
    available: true, phase: 'idle', phaseError: null, lastOutcome: null, previous: null, progress: null, now: Date.now()
  }, extra);
}
const withEstimate = (run) => Object.assign({}, run, { estimate: progress.estimate(run, Date.now()) });

test('an install shows its steps, the download, a log, and the new version after the restart', async ({ page }) => {
  const t = progress.createRun({ version: TO, from: FROM });
  t.line('Updating from ' + FROM + ' to ' + TO);
  t.begin('download', 'Downloading v' + TO + ' from GitHub');
  t.progress('download', null, { bytes: 600000, total: null, approx: false });
  // Each status read moves the script on one step.
  const script = [
    () => statusOf({ phase: 'downloading', progress: withEstimate(t.run) }),
    () => {
      t.progress('download', 1, { bytes: 1300000, total: 1300000, approx: false }); t.end('download');
      for (const id of ['unpack', 'verify']) { t.begin(id); t.end(id); }
      t.begin('dependencies', 'Running npm ci');
      t.progress('dependencies', 0.4, { done: 42, total: 106 });
      t.line('npm http fetch GET 200 https://registry.npmjs.org/ws/-/ws-8.23.0.tgz 5ms (cache hit)');
      return statusOf({ phase: 'preparing', progress: withEstimate(t.run) });
    },
    () => {
      t.end('dependencies'); t.begin('selfcheck'); t.end('selfcheck', 'self-check ok (80 modules)');
      t.begin('restart');
      return statusOf({ phase: 'restarting', progress: withEstimate(t.run) });
    },
    'away', 'away',
    () => { t.end('restart', 'Running ' + TO); return statusOf({ current: TO, available: false, progress: withEstimate(t.run),
      lastOutcome: { kind: 'installed', version: TO, from: FROM, at: new Date().toISOString() } }); }
  ];
  let step = -1;
  let current = () => statusOf();
  await page.route('**/api/update/status', (route) => {
    if (step >= 0 && step < script.length - 1) step++;
    const s = step >= 0 ? script[step] : null;
    if (s === 'away') return route.abort('connectionrefused');
    if (s) current = s;
    return route.fulfill({ json: current() });
  });
  await page.route('**/api/update/install', (route) => { step = 0; return route.fulfill({ json: script[0]() }); });

  await page.getByRole('button', { name: /^Updates/ }).click();
  const install = page.getByRole('button', { name: 'Install ' + TO + ' and restart' });
  await install.click();
  await page.getByRole('button', { name: 'Confirm?' }).click();

  const steps = page.locator('.update-steps');
  await expect(steps.getByText('Download the release')).toBeVisible();
  await expect(page.getByText(/so far · about .* left/)).toBeVisible();
  await expect(steps.getByText('42 of 106 packages')).toBeVisible();
  await page.getByText(/^Show the log/).click();
  await expect(page.locator('.update-log-text')).toContainText('ws-8.23.0.tgz');
  await expect(steps.getByText(/The app is restarting · \d+ s/)).toBeVisible();
  await expect(page.getByText('Now running ' + TO + '. Reloading the page…')).toBeVisible();

  // After the reload the window opens again on the result.
  await expect(page.getByText('Updated from ' + FROM + ' to ' + TO, { exact: false })).toBeVisible({ timeout: 15000 });
  await page.getByText('What the last update did').click();
  await expect(page.getByText(/The update to 9\.1\.0 took/)).toBeVisible();
});

test('a restart the page did not see begin is shown on the restart step, not on the check before it', async ({ page }) => {
  // The check before the restart ends within a second, so the last answer
  // before the app goes away can still show it running.
  const t = progress.createRun({ version: TO, from: FROM });
  for (const id of ['download', 'unpack', 'verify', 'dependencies']) { t.begin(id); t.end(id); }
  t.begin('selfcheck', 'Loading every module of the new version (scripts/self-check.js)');
  // Before Install: nothing running. After it: the app is already away.
  let away = false;
  await page.route('**/api/update/status', (route) => (away
    ? route.abort('connectionrefused')
    : route.fulfill({ json: statusOf() })));
  await page.route('**/api/update/install', (route) => {
    away = true;
    return route.fulfill({ json: statusOf({ phase: 'preparing', progress: withEstimate(t.run) }) });
  });

  await page.getByRole('button', { name: /^Updates/ }).click();
  await page.getByRole('button', { name: 'Install ' + TO + ' and restart' }).click();
  await page.getByRole('button', { name: 'Confirm?' }).click();

  const steps = page.locator('.update-steps');
  const restart = steps.locator('.update-step', { hasText: 'Restart into the new version' });
  await expect(restart.getByText(/The app is restarting · \d+ s/)).toBeVisible();
  await expect(restart).toHaveClass(/running/);
  await expect(steps.locator('.update-step', { hasText: 'Check the new version loads' })).toHaveClass(/done/);
});

test('an install that fails shows where it stopped and that nothing changed', async ({ page }) => {
  const t = progress.createRun({ version: TO, from: FROM });
  t.begin('download'); t.end('download');
  t.begin('unpack'); t.end('unpack'); t.begin('verify'); t.end('verify');
  t.begin('dependencies'); t.line('npm ERR! network ETIMEDOUT');
  let failed = false;
  await page.route('**/api/update/status', (route) => {
    if (!failed) { failed = true; t.fail('Installing the new version\'s dependencies failed: ETIMEDOUT'); }
    return route.fulfill({ json: statusOf({ progress: withEstimate(t.run), phaseError: t.run.error }) });
  });
  await page.route('**/api/update/install', (route) => route.fulfill({ json: statusOf({ phase: 'preparing', progress: withEstimate(t.run) }) }));
  await page.getByRole('button', { name: /^Updates/ }).click();
  await page.getByRole('button', { name: 'Install ' + TO + ' and restart' }).click();
  await page.getByRole('button', { name: 'Confirm?' }).click();
  await expect(page.getByText(/stopped, nothing was changed: .*ETIMEDOUT/)).toBeVisible();
  await expect(page.locator('.update-step.failed')).toContainText('Check its dependencies');
  await expect(page.locator('.update-log-text')).toContainText('npm ERR!');
});
