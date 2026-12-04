'use strict';

const { test, expect, openSection } = require('./fixtures');

// Every port shows one view on each page that has it: the port status on
// Port Settings, the PoE settings on PoE, and so on. There are no view chips.
test.describe('Every port', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Port Management', 'Port Settings');
    await expect(page.getByRole('heading', { name: 'Port Settings', level: 2 })).toBeVisible();
  });

  test('shows the one view of its page, with no view chips', async ({ page }) => {
    await expect(page.getByRole('tab', { name: 'PoE' })).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'Ports', level: 3 })).toBeVisible();
  });

  test('ports picked on the panel and in the table are the same pick', async ({ page }) => {
    await page.getByRole('checkbox', { name: 'Pick gi1/0/6' }).check();
    await page.getByRole('button', { name: 'Pick gi1/0/7' }).click();
    await expect(page.getByText('2 ports picked')).toBeVisible();
    await expect(page.getByRole('checkbox', { name: 'Pick gi1/0/7' })).toBeChecked();

    await page.getByRole('button', { name: 'Clear', exact: true }).click();
    await expect(page.getByText('2 ports picked')).toBeHidden();
    await expect(page.getByRole('checkbox', { name: 'Pick gi1/0/6' })).not.toBeChecked();
  });

  test('changes PoE priority on two ports at once on the PoE page', async ({ page }) => {
    await openSection(page, 'Port Management', 'PoE');
    await expect(page.getByRole('heading', { name: 'Settings', level: 3 })).toBeVisible();
    await page.getByRole('checkbox', { name: 'Pick gi1/0/6' }).check();
    await page.getByRole('checkbox', { name: 'Pick gi1/0/7' }).check();
    const row = (port) => page.getByRole('row', { name: new RegExp('^Pick ' + port + ' ') });
    await expect(row('gi1/0/6').getByRole('cell', { name: 'Low', exact: true })).toBeVisible();

    await page.getByRole('button', { name: 'Change PoE on 2 ports' }).click();
    const editor = page.getByRole('dialog', { name: 'Change PoE on 2 ports' });
    await expect(editor.getByText('gi1/0/6, gi1/0/7')).toBeVisible();
    // The editor's second box is Priority (its first is Power).
    await editor.getByRole('combobox').nth(1).selectOption({ label: 'High' });
    await editor.getByRole('button', { name: 'Apply to 2 ports' }).click();
    await expect(editor).toBeHidden();

    await expect(row('gi1/0/6').getByRole('cell', { name: 'High', exact: true })).toBeVisible();
    await expect(row('gi1/0/7').getByRole('cell', { name: 'High', exact: true })).toBeVisible();
    // A port that was not picked is left as it was.
    await expect(row('gi1/0/8').getByRole('cell', { name: 'Low', exact: true })).toBeVisible();
  });
});
