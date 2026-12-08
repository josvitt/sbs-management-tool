'use strict';

const { test, expect, openSection } = require('./fixtures');

test.describe('Management access rules', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Security', 'Mgmt Access Method');
    await expect(page.getByText('Management access rules', { exact: true })).toBeVisible();
  });

  test('adds a rule to a new list, which then shows, and removes it', async ({ page }) => {
    await page.getByRole('textbox', { name: 'list name' }).fill('e2e-mgmt');
    await page.getByRole('textbox', { name: '192.0.2.0/24 or blank for any' }).fill('192.0.2.0/24');
    await page.getByRole('button', { name: 'Add rule' }).click();
    const row = page.getByRole('row', { name: /^e2e-mgmt 1 Permit Any 192\.0\.2\.0\/24 Any/ });
    await expect(row).toBeVisible();
    await row.getByRole('button', { name: 'Remove' }).click();
    await row.getByRole('button', { name: /Remove|Tap again|Confirm/ }).click();
    await expect(page.getByRole('row', { name: /^e2e-mgmt / })).toHaveCount(0);
  });

  test('a bad address is named and nothing is added', async ({ page }) => {
    await page.getByRole('textbox', { name: 'list name' }).fill('e2e-mgmt');
    await page.getByRole('textbox', { name: '192.0.2.0/24 or blank for any' }).fill('192.0.2.300');
    await page.getByRole('button', { name: 'Add rule' }).click();
    await expect(page.getByText(/192\.0\.2\.300 is not a valid IPv4 or IPv6 address/)).toBeVisible();
    await expect(page.getByRole('row', { name: /^e2e-mgmt / })).toHaveCount(0);
  });
});

test.describe('Summer time', () => {
  test('sets the EU rule, and the clock settings say so', async ({ page }) => {
    await openSection(page, 'Administration', 'Time Settings');
    const row = page.getByRole('row', { name: /^Summer time/ });
    await expect(row).toContainText('Off');
    await row.getByRole('button', { name: 'Change' }).click();
    const popup = page.getByRole('dialog').filter({ hasText: 'Set summer time' });
    await popup.getByRole('combobox').first().selectOption('eu');
    await popup.getByRole('button', { name: 'Set summer time' }).click();
    await expect(popup).toBeHidden();
    await expect(page.getByRole('row', { name: /^Summer time/ })).toContainText('On, EU rule, 60 min');
  });
});

// The recording of .253 made on 4 Dec 2026: synced to
// time-b.timefreq.bldrdoc.gov, stratum 1.
test.describe('Time server in use', () => {
  test('the SNTP row says which server the clock follows', async ({ page }) => {
    await openSection(page, 'Administration', 'Time Settings');
    await expect(page.getByText('Following time-b.timefreq.bldrdoc.gov, stratum 1.', { exact: false })).toBeVisible();
  });
});

// .253 as it left the factory: DHCP auto-config and auto-update on, Plug and
// Play on and looking for "pnpserver".
test.describe('Auto-provisioning', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'File Management', 'DHCP Auto Update');
    await expect(page.getByRole('row', { name: /^Configuration from DHCP/ })).toBeVisible();
  });

  test('shows all three on, and turns configuration from DHCP off', async ({ page }) => {
    await expect(page.getByRole('row', { name: /^Cisco Plug and Play/ })).toContainText('Now looking for its server.');
    await expect(page.getByRole('row', { name: /^Cisco Plug and Play/ })).toContainText('Read only here');
    const sw = page.getByRole('switch', { name: 'configuration from DHCP' });
    await expect(sw).toHaveText('On');
    await sw.click();
    await expect(sw).toHaveText('Off');
  });
});
