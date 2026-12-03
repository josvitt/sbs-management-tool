'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 with what it answered on 3 Dec 2026: no banner
// text, every banner shown on SSH, Telnet and the console; the lockout off;
// two self-signed certificates, HTTPS on certificate 1.
const card = (page) => page.locator('.panel').filter({ has: page.getByText('Sign-in and HTTPS', { exact: true }) });

test.describe('Sign-in and HTTPS', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'System', 'Users and access');
    await expect(card(page).getByText('Sign-in lockout', { exact: true })).toBeVisible();
  });

  test('shows the lockout off, the banners and both certificates', async ({ page }) => {
    const c = card(page);
    await expect(c.getByText('Off.', { exact: true })).toBeVisible();
    await expect(c.getByRole('row', { name: /^Before sign-in/ })).toContainText('None');
    await expect(c.getByRole('row', { name: /^1 \(in use\)/ })).toContainText('2162-10-23 17:00:37');
    await expect(c.getByRole('row', { name: /^2 / })).toContainText('2048-bit RSA');
  });

  test('turns the lockout on from its form, and it reads back', async ({ page }) => {
    const c = card(page);
    await c.getByRole('button', { name: 'Turn on', exact: true }).click();
    const pop = page.getByRole('dialog', { name: 'Sign-in lockout' });
    await pop.getByRole('spinbutton', { name: 'Failed sign-ins' }).fill('4');
    await pop.getByRole('button', { name: 'Turn lockout on' }).click();
    await expect(pop).toBeHidden();
    await expect(c.getByText(/^On: 4 failures within 60 seconds blocks sign-ins for 5 minutes\.$/)).toBeVisible();
  });

  test('hides a banner on Telnet', async ({ page }) => {
    const c = card(page);
    await c.getByRole('switch', { name: 'Before sign-in on Telnet' }).click();
    await expect(c.getByRole('switch', { name: 'Before sign-in on Telnet' })).toHaveText('Off');
  });

  test('asks twice before making a certificate', async ({ page }) => {
    const c = card(page);
    await c.getByRole('row', { name: /^2 / }).getByRole('button', { name: 'New' }).click();
    const pop = page.getByRole('dialog', { name: 'Certificate 2' });
    await pop.getByRole('button', { name: 'Make certificate' }).click();
    await expect(pop.getByText(/A new key replaces certificate 2.s for good\./)).toBeVisible();
  });
});
