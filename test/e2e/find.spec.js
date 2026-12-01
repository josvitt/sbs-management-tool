'use strict';

const { test, expect } = require('./fixtures');

test.describe('Find (Ctrl K)', () => {
  test('Ctrl K opens Find, and a page found there opens', async ({ page }) => {
    await page.keyboard.press('Control+k');
    const find = page.getByRole('dialog', { name: 'Find' });
    const box = find.getByRole('textbox', { name: 'Find' });
    await expect(box).toBeFocused();
    await box.fill('users');
    await expect(find.getByRole('option').first()).toHaveAccessibleName(/^Users and access/);
    await box.press('Enter');
    await expect(find).toBeHidden();
    await expect(page.getByRole('heading', { name: 'Users and access', level: 2 })).toBeVisible();
  });

  test('a port typed into Find opens that port', async ({ page }) => {
    await page.getByRole('button', { name: 'Find a setting or port' }).click();
    const find = page.getByRole('dialog', { name: 'Find' });
    await find.getByRole('textbox', { name: 'Find' }).fill('gi1/0/3');
    await expect(find.getByRole('option', { name: 'gi1/0/3 Port, Up' })).toBeVisible();
    await find.getByRole('option', { name: 'gi1/0/3 Port, Up' }).click();
    await expect(page.getByRole('dialog', { name: 'gi1/0/3' })).toBeVisible();
  });

  test('Escape closes Find', async ({ page }) => {
    await page.keyboard.press('Control+k');
    const find = page.getByRole('dialog', { name: 'Find' });
    await expect(find).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(find).toBeHidden();
  });
});
