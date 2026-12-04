'use strict';

const { test, expect, openSection } = require('./fixtures');

test.describe('Port popup', () => {
  test('a front panel port opens its popup, and every tab shows that port', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await expect(popup).toBeVisible();
    await expect(popup.getByRole('definition').filter({ hasText: '1 Gb/s' })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Apply', exact: true })).toBeVisible();

    // The tabs follow the switch web page's chapters.
    const tabs = [
      ['Port', 'Protected port'],
      ['PoE', 'class 0, allowed 30 W'],
      ['Green Ethernet', 'Energy saving (EEE)'],
      ['VLANs', 'Access VLAN'],
      ['Discovery', 'What LLDP sends'],
      ['Spanning tree', 'Port priority'],
      ['Security', 'Port control'],
      ['QoS', 'Queue shapers'],
      ['ACL', 'Input IPv4 or MAC ACL'],
      ['Diagnostics', 'In octets']
    ];
    for (const [tab, shows] of tabs) {
      await popup.getByRole('button', { name: tab, exact: true }).click();
      await expect(popup.getByText(shows).first(), tab).toBeVisible();
    }

    await popup.getByRole('button', { name: 'Close' }).click();
    await expect(popup).toBeHidden();
  });

  // .253 sends power over 802.3 and LLDP-MED capabilities and network policy
  // on every port; location is supported but not sent.
  test('the Discovery tab shows what LLDP sends and adds LLDP-MED location', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'Discovery', exact: true }).click();
    await expect(popup.getByRole('checkbox', { name: 'Power (PoE)' })).toBeChecked();
    await expect(popup.getByRole('checkbox', { name: 'Network policy (voice VLAN)' })).toBeChecked();
    await expect(popup.getByRole('checkbox', { name: 'Device power' })).toHaveCount(0);
    await popup.getByRole('checkbox', { name: 'Location' }).check();
    await popup.getByRole('button', { name: 'Apply what LLDP sends' }).click();
    await expect(popup).toBeHidden();
    await expect(page.getByText('Apply what LLDP sends failed')).toHaveCount(0);
  });

  // .253 has no phone location set. A street address and an ELIN go as
  // one write each, and the popup opened again shows them.
  test('the Discovery tab sets a phone location', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'Discovery', exact: true }).click();
    await expect(popup.getByText('tick Location under What LLDP sends')).toBeVisible();
    await popup.getByRole('textbox', { name: 'Country code' }).fill('us');
    await popup.getByRole('textbox', { name: 'City' }).fill('Austin');
    await popup.getByRole('textbox', { name: 'Floor' }).fill('2');
    await popup.getByRole('textbox', { name: 'Emergency number (ELIN)' }).fill('5125550100');
    await popup.getByRole('button', { name: 'Apply phone location' }).click();
    await expect(popup).toBeHidden();
    await expect(page.getByText('Apply phone location failed')).toHaveCount(0);

    // The page reads the port's settings again after the write.
    await expect(async () => {
      await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
      await popup.getByRole('button', { name: 'Discovery', exact: true }).click();
      try {
        await expect(popup.getByRole('textbox', { name: 'Country code' })).toHaveValue('US', { timeout: 500 });
        await expect(popup.getByRole('textbox', { name: 'City' })).toHaveValue('Austin', { timeout: 500 });
        await expect(popup.getByRole('textbox', { name: 'Emergency number (ELIN)' })).toHaveValue('5125550100', { timeout: 500 });
      } finally {
        await popup.getByRole('button', { name: 'Close' }).click();
      }
    }).toPass({ timeout: 10000 });
  });

  test('a short emergency number is refused with the reason', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'Discovery', exact: true }).click();
    await popup.getByRole('textbox', { name: 'Emergency number (ELIN)' }).fill('911');
    await popup.getByRole('button', { name: 'Apply phone location' }).click();
    await expect(page.getByText(/10 to 25 digits/).first()).toBeVisible();
    await expect(popup).toBeVisible();
  });

  test('a Configure page opens only its own settings for a port', async ({ page }) => {
    await openSection(page, 'Port Management', 'PoE');
    await page.getByRole('row', { name: /^Pick gi1\/0\/3 / }).getByText('gi1/0/3', { exact: true }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await expect(popup.getByText('Power over Ethernet', { exact: true })).toBeVisible();
    await expect(popup.getByRole('button', { name: 'Discovery', exact: true })).toHaveCount(0);
    await expect(popup.getByText('Port security', { exact: true })).toHaveCount(0);
    await popup.getByRole('button', { name: 'Close' }).click();

    await openSection(page, 'Security', 'Port Security');
    await page.getByRole('row', { name: /^Pick gi1\/0\/3 / }).getByText('gi1/0/3', { exact: true }).click();
    await expect(popup.getByText('Port security', { exact: true })).toBeVisible();
    await expect(popup.getByText('Storm control', { exact: true })).toBeVisible();
    await expect(popup.getByText('Power over Ethernet', { exact: true })).toHaveCount(0);
    await expect(popup.getByText('Trusted port', { exact: true })).toHaveCount(0);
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

  // The server reads back what a write changed (collector.afterWrite), so a
  // page opened after it, a reload or another window, shows the new value
  // too, not the last full read from before the write.
  test('a page opened after a write shows the new value', async ({ page }) => {
    const popup = await setPriority(page, 'high');
    await expect(async () => {
      await page.reload();
      await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
      await popup.getByRole('button', { name: 'PoE', exact: true }).click();
      await expect(priorityOf(popup)).toHaveValue('high', { timeout: 1000 });
    }).toPass({ timeout: 10000 });
  });

  test('a page opened after a write on Every port shows it in the table', async ({ page }) => {
    await setPriority(page, 'critical');
    await expect(async () => {
      await page.reload();
      await openSection(page, 'Port Management', 'PoE');
      await expect(page.getByRole('row', { name: /^Pick gi1\/0\/3 / }).getByRole('cell', { name: 'Critical', exact: true }))
        .toBeVisible({ timeout: 1000 });
    }).toPass({ timeout: 10000 });
  });
});
