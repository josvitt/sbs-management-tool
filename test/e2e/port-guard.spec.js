'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 with what it answered on 2 Dec 2026: no port
// protected, UDLD off switch-wide and every port on the default, Green
// Ethernet off switch-wide with short reach set on ports 17 to 24.
test.describe('Protected ports, UDLD and Green Ethernet', () => {
  test('a port\'s Port tab has protected port and UDLD, its Green Ethernet tab Green Ethernet, and it protects the port', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'Green Ethernet', exact: true }).click();
    await expect(popup.getByText(/Off for the whole switch, so this waits/).first()).toBeVisible();
    await popup.getByRole('button', { name: 'Port', exact: true }).click();
    await expect(popup.getByText('Protected port', { exact: true })).toBeVisible();
    await expect(popup.getByText('UDLD', { exact: true })).toBeVisible();
    const sel = popup.getByRole('combobox').filter({ has: page.getByRole('option', { name: 'protected', exact: true }) });
    await sel.selectOption('1');
    await popup.getByRole('button', { name: 'Apply protected port' }).click();
    await expect(popup).toBeHidden();
    await expect(page.getByText('Apply protected port failed')).toHaveCount(0);
  });

  test('UDLD and Green Ethernet each have their page, and set the whole switch there', async ({ page }) => {
    await openSection(page, 'Port Management', 'UDLD');
    await expect(page.getByRole('heading', { name: 'UDLD Global Settings', level: 3 })).toBeVisible();
    await expect(page.locator('#card-b_portfeatures').getByText('Green Ethernet', { exact: true })).toBeHidden();
    const udld = page.getByRole('combobox', { name: 'UDLD for the whole switch' });
    await expect(udld).toHaveValue('disabled');
    await udld.selectOption('normal');
    await page.getByRole('row', { name: /^UDLD Checks/ }).getByRole('button', { name: 'Set' }).click();
    await expect(udld).toHaveValue('normal');
    await openSection(page, 'Port Management', 'Green Ethernet');
    await expect(page.getByText('Energy saving (EEE)', { exact: true })).toBeVisible();
    await expect(page.getByText(/The ports use 12\.4 W now; the switch puts the most they could use without Green Ethernet at 32 W\. Saved by Green Ethernet so far: 0 Wh\./)).toBeVisible();
  });
});
