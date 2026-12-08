'use strict';

const { test, expect } = require('./fixtures');

test.describe('Health', () => {
  test('shows the switch, its readings, the front panel and the checks', async ({ page }) => {
    await expect(page.getByRole('heading', { name: 'Health', level: 2 })).toBeVisible();
    const readings = page.getByRole('group', { name: 'Checked every 30 seconds' });
    // A switch that answers and has not restarted today gets no tile saying so.
    await expect(readings.getByText('Answering')).toHaveCount(0);
    await expect(readings.getByText('Uptime')).toHaveCount(0);
    await expect(readings.getByRole('button', { name: /^CPU \d+ %/ })).toBeVisible();
    await expect(readings.getByRole('button', { name: /^PoE power \d+ W of 375 W/ })).toBeVisible();
    await expect(readings.getByRole('button', { name: /^Configuration Unsaved/ })).toBeVisible();

    await expect(page.getByRole('heading', { name: 'Front panel', level: 3 })).toBeVisible();
    await expect(page.getByText('4 of 28 ports up')).toBeVisible();

    await expect(page.getByRole('heading', { name: 'Checks', level: 3 })).toBeVisible();
    await expect(page.getByText('1 needs a look')).toBeVisible();
    await expect(page.getByText('Expected: time synchronized')).toBeVisible();
  });

  test('every front panel port is drawn whole inside the panel', async ({ page }) => {
    const ports = page.getByRole('button', { name: /^(gi|tw|te)1\/0\/\d+, / });
    await expect(ports).toHaveCount(28);
    const card = page.locator('#card-b_frontpanel');
    const box = await card.boundingBox();
    for (const port of await ports.all()) {
      const b = await port.boundingBox();
      const name = await port.getAttribute('aria-label') || await port.textContent();
      expect(b.x, name).toBeGreaterThanOrEqual(box.x);
      expect(b.y, name).toBeGreaterThanOrEqual(box.y);
      expect(b.x + b.width, name).toBeLessThanOrEqual(box.x + box.width);
      expect(b.y + b.height, name).toBeLessThanOrEqual(box.y + box.height);
    }
  });

  test('Edit checks moves a check to the full read, keeps it after a reload, and puts the usual ones back', async ({ page }) => {
    await page.getByRole('button', { name: 'Edit checks' }).click();
    const dialog = page.getByRole('dialog', { name: 'Edit checks' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText('6 checks')).toBeVisible();
    await expect(dialog.getByText('12 checks')).toBeVisible();

    // The CPU row: its name and its buttons share one parent.
    await dialog.getByText('CPU', { exact: true }).locator('..').getByRole('button', { name: 'Move to full read' }).click();
    await expect(dialog.getByText('5 checks')).toBeVisible();
    await expect(dialog.getByText('13 checks')).toBeVisible();

    await page.reload();
    await page.getByRole('button', { name: 'Edit checks' }).click();
    await expect(dialog.getByText('5 checks')).toBeVisible();
    await expect(dialog.getByText('13 checks')).toBeVisible();

    // A two-tap button: the first tap asks, the second does it.
    await dialog.getByRole('button', { name: 'Put back the usual checks' }).click();
    await dialog.getByRole('button', { name: 'Tap again: every check goes back to its usual preset' }).click();
    await expect(dialog.getByText('6 checks')).toBeVisible();
    await expect(dialog.getByText('12 checks')).toBeVisible();
  });
});
