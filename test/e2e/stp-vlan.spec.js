'use strict';

const { test, expect, openSection } = require('./fixtures');

// A write, then the settings read again after it (panelWrite settles with a fresh read).
const setAndReread = (page, button) => Promise.all([
  page.waitForResponse((r) => r.url().includes('/api/stp/status')),
  button.click()
]);

test.describe('Spanning tree per VLAN', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Spanning Tree');
    await expect(page.getByText('Priority per VLAN', { exact: true })).toBeVisible();
  });

  test('gives a VLAN its own bridge priority, then puts it back to the switch\'s', async ({ page }) => {
    const row = page.getByRole('row', { name: /^VLAN 10\b/ });
    await row.getByRole('combobox').selectOption('36864');
    await setAndReread(page, row.getByRole('button', { name: 'Set' }));
    await expect(page.getByRole('row', { name: /^VLAN 10\b/ }).getByRole('button', { name: 'Set' })).toBeDisabled();
    await expect(page.getByRole('row', { name: /^VLAN 10\b/ }).getByRole('combobox')).toHaveValue('36864');
    await page.getByRole('row', { name: /^VLAN 10\b/ }).getByRole('combobox').selectOption('');
    await setAndReread(page, page.getByRole('row', { name: /^VLAN 10\b/ }).getByRole('button', { name: 'Set' }));
    await expect(page.getByRole('row', { name: /^VLAN 10\b/ }).getByRole('combobox')).toHaveValue('');
  });

  test('VLAN 1 follows the switch and has no control of its own', async ({ page }) => {
    const row = page.getByRole('row', { name: /^VLAN 1 / });
    await expect(row).toContainText('Same as the switch');
    await expect(row.getByRole('combobox')).toHaveCount(0);
  });

  test('a port gets its own cost and priority in one VLAN, shown in its popup, and removed again', async ({ page }) => {
    const open = async () => {
      await page.getByRole('navigation', { name: 'Sections' }).getByRole('button', { name: /^Health/ }).click();
      await page.getByRole('button', { name: /^gi1\/0\/4, / }).click();
      const pop = page.getByRole('dialog', { name: 'gi1/0/4' });
      await pop.getByRole('button', { name: 'Spanning tree', exact: true }).click();
      await expect(pop.getByText('In one VLAN')).toBeVisible();
      return pop;
    };
    let pop = await open();
    await pop.getByRole('combobox', { name: 'VLAN', exact: true }).selectOption('10');
    await pop.getByRole('textbox', { name: 'Cost in this VLAN' }).fill('8');
    await pop.getByRole('combobox', { name: 'Port priority in this VLAN' }).selectOption('64');
    await setAndReread(page, pop.getByRole('button', { name: 'Set for this VLAN' }));
    await expect(pop).toBeHidden();
    pop = await open();
    const own = pop.getByRole('row', { name: /^VLAN 10 8 64/ });
    await expect(own).toBeVisible();
    await own.getByRole('button', { name: 'Remove' }).click();
    await setAndReread(page, own.getByRole('button', { name: /Remove|Tap again|Confirm/ }));
    await expect(pop).toBeHidden();
    pop = await open();
    await expect(pop.getByRole('row', { name: /^VLAN 10 / })).toHaveCount(0);
  });
});
