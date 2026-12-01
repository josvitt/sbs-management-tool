'use strict';

const { test, expect } = require('./fixtures');

test.describe('Port popup', () => {
  test('a front panel port opens its popup, and every tab shows that port', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await expect(popup).toBeVisible();
    await expect(popup.getByRole('definition').filter({ hasText: '1 Gb/s' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Apply', exact: true })).toBeVisible();

    const tabs = [
      ['PoE', 'class 1, allowed 30 W'],
      ['Switchport', 'Access VLAN'],
      ['802.1X', 'Port control'],
      ['Features', 'Port security'],
      ['Spanning tree', 'Port priority'],
      ['QoS', 'Queue shapers'],
      ['ACL', 'Input IPv4 or MAC ACL'],
      ['Counters', 'In octets']
    ];
    for (const [tab, shows] of tabs) {
      await popup.getByRole('button', { name: tab, exact: true }).click();
      await expect(popup.getByText(shows).first(), tab).toBeVisible();
    }

    await popup.getByRole('button', { name: 'Close' }).click();
    await expect(popup).toBeHidden();
  });

  // The PoE tab's Priority box: the one that offers "critical".
  const priorityOf = (popup) => popup.getByRole('combobox').filter({ has: popup.page().getByRole('option', { name: 'critical' }) });

  async function setPriority(page, value) {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'PoE', exact: true }).click();
    await expect(priorityOf(popup)).toHaveValue('low');
    await priorityOf(popup).selectOption(value);
    await popup.getByRole('button', { name: 'Apply PoE' }).click();
    // A write that took closes the popup; one that failed says so and stays.
    await expect(popup).toBeHidden();
    await expect(page.getByText('Apply PoE failed')).toHaveCount(0);
    return popup;
  }

  test('the PoE tab changes the port\'s priority, and the popup shows the new one', async ({ page }) => {
    const popup = await setPriority(page, 'high');
    // The page reads the port's settings again after the write; the popup
    // is drawn from that read when it opens.
    await expect(async () => {
      await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
      await popup.getByRole('button', { name: 'PoE', exact: true }).click();
      try {
        await expect(priorityOf(popup)).toHaveValue('high', { timeout: 500 });
      } finally {
        await popup.getByRole('button', { name: 'Close' }).click();
      }
    }).toPass({ timeout: 10000 });
  });

  // Known problem, found by this test: a page opened after a write shows the
  // server's last full read, taken before the write, until the next one (up
  // to the switch's interval, 5 minutes). The write marks the settings to be
  // read again (collector.flagSettingsChange) but does not read them, and a
  // page that opens with a snapshot there does not ask for a new read
  // (syncView). Marked as failing so it shows up the day it is fixed.
  test.fail('a page opened after a write shows the new value', async ({ page }) => {
    const popup = await setPriority(page, 'high');
    await page.reload();
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    await popup.getByRole('button', { name: 'PoE', exact: true }).click();
    await expect(priorityOf(popup)).toHaveValue('high', { timeout: 5000 });
  });
});
