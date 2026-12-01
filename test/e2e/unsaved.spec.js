'use strict';

const { test, expect } = require('./fixtures');

test.describe('Unsaved changes', () => {
  test('Save to startup asks once more, saves, and the page says it is saved', async ({ page }) => {
    const bar = page.getByRole('status').filter({ hasText: 'Unsaved changes.' });
    await expect(bar).toBeVisible();
    const sections = page.getByRole('navigation', { name: 'Sections' });
    await expect(sections.getByRole('button', { name: 'Configuration Unsaved' })).toBeVisible();

    // A two-tap button: the first tap asks, the second saves.
    await bar.getByRole('button', { name: 'Save to startup' }).click();
    await bar.getByRole('button', { name: 'Tap again to overwrite startup' }).click();

    await expect(bar).toBeHidden();
    await expect(sections.getByRole('button', { name: 'Configuration', exact: true })).toBeVisible();
    const readings = page.getByRole('group', { name: 'Checked every 30 seconds' });
    await expect(readings.getByRole('button', { name: /^Configuration Unsaved/ })).toHaveCount(0);
    await expect(page.getByText(/could not save|save failed/i)).toHaveCount(0);
  });

  test('a write from the page marks the configuration unsaved again', async ({ page }) => {
    const bar = page.getByRole('status').filter({ hasText: 'Unsaved changes.' });
    await bar.getByRole('button', { name: 'Save to startup' }).click();
    await bar.getByRole('button', { name: 'Tap again to overwrite startup' }).click();
    await expect(bar).toBeHidden();

    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('textbox', { name: 'port description' }).fill('e2e desk');
    await popup.getByRole('button', { name: 'Apply', exact: true }).click();
    await popup.getByRole('button', { name: 'Confirm?' }).click();
    await expect(bar).toBeVisible();
    await expect(page.getByRole('navigation', { name: 'Sections' }).getByRole('button', { name: 'Configuration Unsaved' })).toBeVisible();
  });
});
