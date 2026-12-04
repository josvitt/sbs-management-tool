'use strict';

// What every browser test starts from: the recorded switch as recorded,
// saved in the app, read, and its Health page open.
const base = require('@playwright/test');

const CONTROL = 'http://127.0.0.1:' + ((Number(process.env.E2E_PORT) || 3917) + 1);

/** The recorded switch back as recorded, plus any varbinds given on top. */
async function resetSwitch(varbinds) {
  const r = await fetch(CONTROL + '/reset', { method: 'POST', body: JSON.stringify({ varbinds: varbinds || [] }) });
  if (!r.ok) throw new Error('Could not reset the recorded switch: ' + await r.text());
}

const test = base.test.extend({
  // Values the switch holds on top of the recording, for one test:
  // test.use({ onSwitch: { varbinds: [[oid, type, value]] } }). (An object:
  // Playwright reads an array given to test.use as [value, options].)
  onSwitch: [{ varbinds: [] }, { option: true }],
  page: async ({ page, onSwitch }, use) => {
    await resetSwitch(onSwitch.varbinds);
    await page.goto('/');
    await base.expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await base.expect(page.getByRole('definition').filter({ hasText: 'C1300-24MGP-4X' })).toBeVisible();
    await use(page);
  }
});

/** Open a page from the side menu: section('Administration', 'User Accounts'). */
async function openSection(page, group, item) {
  const nav = page.getByRole('navigation', { name: 'Sections' });
  await nav.getByRole('button', { name: group, exact: true }).click();
  if (item) await nav.getByRole('button', { name: item, exact: true }).click();
}

module.exports = { test, expect: base.expect, openSection };
