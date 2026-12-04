'use strict';

const { test, expect, openSection } = require('./fixtures');

// The switch's password rules (CISCOSB rlPassword*, switch-system.js
// PASSWORD_SCALARS). The recording has a minimum length of 8 and no
// complexity rules; these turn them on: 3 kinds of character, no character
// more than 3 times in a row, not the user name, no "cisco", no runs.
const INTEGER = 2;
const RULES = [
  ['1.3.6.1.4.1.9.6.1.101.79.61.0', INTEGER, 1],
  ['1.3.6.1.4.1.9.6.1.101.79.62.0', INTEGER, 3],
  ['1.3.6.1.4.1.9.6.1.101.79.64.0', INTEGER, 3],
  ['1.3.6.1.4.1.9.6.1.101.79.65.0', INTEGER, 1],
  ['1.3.6.1.4.1.9.6.1.101.79.66.0', INTEGER, 1],
  ['1.3.6.1.4.1.9.6.1.101.79.88.0', INTEGER, 1]
];

async function addUser(page, name, password, again) {
  await page.getByRole('textbox', { name: 'user name' }).fill(name);
  await page.getByRole('textbox', { name: 'password', exact: true }).fill(password);
  await page.getByRole('textbox', { name: 'again', exact: true }).fill(again === undefined ? password : again);
  await page.getByRole('button', { name: 'Add user' }).click();
}

const users = (page) => page.getByRole('table').filter({ has: page.getByRole('columnheader', { name: 'Failed sign-ins' }) });

test.describe('User Accounts', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Administration', 'User Accounts');
    await expect(page.getByText('Passwords need at least 8 characters')).toBeVisible();
  });

  test('adds a local user, who then shows in the list', async ({ page }) => {
    await addUser(page, 'e2e-tech', 'Fine-pass7');
    await expect(users(page).getByRole('row', { name: /^e2e-tech 1: read-only/ })).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'user name' })).toHaveValue('');
  });

  test('says why a password is refused, and adds nobody', async ({ page }) => {
    await addUser(page, 'e2e-tech', 'short');
    await expect(page.getByText('Add user failed: A password must be at least 8 characters on this switch.')).toBeVisible();

    await addUser(page, 'e2e-tech', 'Fine-pass7', 'Fine-pass8');
    await expect(page.getByText('The two passwords are not the same.')).toBeVisible();

    await expect(users(page).getByRole('row', { name: /^e2e-tech / })).toHaveCount(0);
  });

  test.describe('on a switch with password complexity on', () => {
    test.use({ onSwitch: { varbinds: RULES } });

    test('the note lists the rules, and each broken rule is named', async ({ page }) => {
      await expect(page.getByText('from 3 of: lowercase, capitals, digits and symbols')).toBeVisible();
      const cases = [
        ['alllowercase', 'A password must mix at least 3 of: lowercase letters, capitals, digits and symbols.'],
        ['Abcd-xyz-1', 'A password cannot have 4 characters in a row in counting or keyboard order, such as Abcd.'],
        ['C!sc0-Wins7', 'A password cannot contain cisco, even written with look-alike characters such as C!sc0.'],
        ['Zaaaa-Good-7', 'A password cannot have the same character more than 3 times in a row.']
      ];
      for (const [password, why] of cases) {
        await addUser(page, 'e2e-tech', password);
        await expect(page.getByText('Add user failed: ' + why), password).toBeVisible();
      }
    });

    test('Change password names the broken rule, then takes a good password', async ({ page }) => {
      const admin = users(page).getByRole('row', { name: /the only admin/ });
      await admin.getByRole('button', { name: 'Password' }).click();
      const popup = page.getByRole('dialog').filter({ hasText: /New password for/ });
      await expect(popup).toBeVisible();
      const [pw, again] = await popup.locator('input[type=password]').all();

      await pw.fill('qwer-Tyui-5');
      await again.fill('qwer-Tyui-5');
      await popup.getByRole('button', { name: 'Change password' }).click();
      await expect(page.getByText(/Change password failed: A password cannot have 4 characters in a row in counting or keyboard order, such as qwer/)).toBeVisible();
      await expect(popup).toBeVisible();

      await pw.fill('Plain-Tea-58');
      await again.fill('Plain-Tea-58');
      await popup.getByRole('button', { name: 'Change password' }).click();
      await expect(popup).toBeHidden();
      await expect(page.getByText(/Change password failed/)).toBeHidden();
    });
  });
});
