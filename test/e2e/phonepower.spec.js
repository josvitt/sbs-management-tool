'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 with what it answered on 3 Dec 2026: PoE group 1 on
// class limit, older devices powered, warning at 95 %; the voice policy
// from the voice VLAN, no policies made, ports 23 and 24 telling phones
// voice VLAN 11, priority 5, DSCP 46.
const card = (page, title) => page.locator('.panel').filter({ has: page.getByText(title, { exact: true }) });

test.describe('PoE settings', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Port Management', 'PoE');
    await expect(page.locator('#card-b_poemain').getByText('Power limit', { exact: true })).toBeVisible();
  });

  test('shows the power budget and the settings', async ({ page }) => {
    const c = page.locator('#card-b_poemain');
    await expect(c.getByText('13 W of 375 W in use, 49 °C')).toBeVisible();
    await expect(c.getByRole('combobox', { name: 'PoE power limit' })).toHaveValue('class');
    await expect(c.getByRole('switch', { name: 'Older devices' })).toHaveText('On');
  });

  test('changes the power limit, and it reads back', async ({ page }) => {
    const c = page.locator('#card-b_poemain');
    await c.getByRole('combobox', { name: 'PoE power limit' }).selectOption('port');
    await c.getByRole('row', { name: /^Power limit/ }).getByRole('button', { name: 'Set' }).click();
    await expect(c.getByText('Each port may draw up to its own limit.')).toBeVisible();
  });
});

test.describe('Network policies for phones', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'VLAN Management', 'Voice VLAN');
    await expect(card(page, 'Network policies for phones').getByText('What ports tell phones now', { exact: true })).toBeVisible();
  });

  test('shows the voice policy the ports send', async ({ page }) => {
    const c = card(page, 'Network policies for phones');
    await expect(c.getByRole('switch', { name: 'Voice policy from the voice VLAN' })).toHaveText('On');
    await expect(c.getByRole('row', { name: /23/ })).toContainText('11');
    await expect(c.getByRole('row', { name: /23/ })).toContainText('46');
  });

  test('makes a policy on a port, then deletes it (voice itself is not offered while it comes from the voice VLAN)', async ({ page }) => {
    const c = card(page, 'Network policies for phones');
    await c.getByRole('button', { name: '+ Add policy' }).click();
    const pop = page.getByRole('dialog', { name: 'Network policy' });
    await pop.getByRole('spinbutton', { name: 'VLAN' }).fill('11');
    await pop.getByRole('checkbox', { name: 'gi1/0/4' }).check();
    await pop.getByRole('button', { name: 'Make policy' }).click();
    await expect(pop).toBeHidden();
    const row = c.getByRole('row', { name: /^1 Voice signaling/ });
    await expect(row).toContainText('gi1/0/4');
    await row.getByRole('button', { name: 'Delete' }).click();
    await row.getByRole('button', { name: 'Confirm?' }).click();
    await expect(c.getByText('None. The voice policy comes from the voice VLAN.')).toBeVisible();
  });
});
