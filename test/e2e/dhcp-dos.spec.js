'use strict';

const { test, expect, openSection } = require('./fixtures');

const V = '1.3.6.1.4.1.9.6.1.101';
const D = V + '.38';
const buf = (bytes) => ({ $buf: Buffer.from(bytes).toString('hex') });
const list = (vlans) => { const b = Buffer.alloc(128); for (const v of vlans) b[Math.floor((v - 1) / 8)] |= 0x80 >> ((v - 1) % 8); return buf(b); };

// DHCP relay as .253 had it in probe run 1 (addresses changed to TEST-NET):
// relay on, one server, relaying on VLAN 11.
const RELAY = [
  [D + '.23.0', 66, 256], [D + '.24.0', 66, 1], [D + '.25.0', 2, 1], [D + '.26.0', 2, 1], [D + '.30.0', 2, 2], [D + '.31.0', 2, 1],
  [D + '.27.1.2.192.0.2.3', 66, 0], [D + '.27.1.3.192.0.2.3', 2, 1],
  [D + '.28.1.2.100010', 2, 2], [D + '.28.1.3.100010', 2, 1],
  [D + '.29.1.3.1', 4, list([11])], [D + '.29.1.4.1', 4, list([])], [D + '.29.1.5.1', 4, list([])], [D + '.29.1.6.1', 4, list([])]
];

// DoS prevention at .253's defaults.
const DOS = [
  [V + '.120.1.0', 2, 3], [V + '.120.4.0', 2, 2], [V + '.120.9.0', 2, 1], [V + '.120.10.0', 2, 3], [V + '.120.11.0', 66, 80], [V + '.120.12.0', 66, 60],
  [V + '.120.2.1.2.1', 2, 2], [V + '.120.2.1.2.2', 2, 2], [V + '.120.2.1.2.3', 2, 2]
];

test.describe('DHCP relay', () => {
  test.use({ onSwitch: { varbinds: RELAY } });

  test('shows the relay, adds a server and turns relay on for a VLAN', async ({ page }) => {
    await openSection(page, 'IP and routing', 'DHCP relay and server');
    await expect(page.getByRole('row', { name: /^192\.0\.2\.3/ })).toBeVisible();
    await page.getByRole('textbox', { name: '192.0.2.67' }).fill('192.0.2.67');
    await page.getByRole('button', { name: 'Add server' }).click();
    await expect(page.getByRole('row', { name: /^192\.0\.2\.67/ })).toBeVisible();

    const vlan12 = page.getByRole('row', { name: /^12\b/ });
    await vlan12.getByRole('switch').click();
    await expect(vlan12.getByRole('switch')).toHaveAttribute('aria-checked', 'true');
  });

  test('a bad server address is named and nothing is sent', async ({ page }) => {
    await openSection(page, 'IP and routing', 'DHCP relay and server');
    await page.getByRole('textbox', { name: '192.0.2.67' }).fill('192.0.2.300');
    await page.getByRole('button', { name: 'Add server' }).click();
    await expect(page.getByText('Give the server as an IPv4 address like 192.0.2.67.')).toBeVisible();
  });
});

test.describe('DoS protection', () => {
  test.use({ onSwitch: { varbinds: DOS } });

  test('sets the mode and adds a dropped source range', async ({ page }) => {
    await openSection(page, 'Security', 'DoS protection');
    await expect(page.getByText('DoS prevention is off, so none of these rules are applied now.')).toBeVisible();
    await page.getByRole('combobox', { name: 'DoS prevention' }).selectOption('switch-wide');
    await page.getByRole('row', { name: /^DoS prevention/ }).getByRole('button', { name: 'Set' }).click();
    await expect(page.getByText('DoS prevention is off, so none of these rules are applied now.')).toBeHidden();

    await page.getByRole('textbox', { name: '203.0.113.0' }).fill('203.0.113.0');
    await page.getByRole('textbox', { name: '255.255.255.0' }).fill('255.255.255.0');
    await page.getByRole('button', { name: 'Add range' }).click();
    await expect(page.getByRole('row', { name: /^203\.0\.113\.0 255\.255\.255\.0/ })).toBeVisible();
  });
});

test.describe('DHCP server', () => {
  test.use({ onSwitch: { varbinds: RELAY } });

  test('is locked while relay is on, and adds and removes a fixed address', async ({ page }) => {
    await openSection(page, 'IP and routing', 'DHCP relay and server');
    await expect(page.getByRole('switch', { name: 'DHCP server' })).toBeDisabled();
    await expect(page.getByText(/Locked while DHCP relay is on/)).toBeVisible();
    await page.getByRole('textbox', { name: 'printer-1' }).fill('printer-1');
    await page.getByRole('textbox', { name: '192.0.2.60' }).fill('192.0.2.60');
    await page.getByRole('textbox', { name: '02:00:5e:10:00:01' }).fill('02:00:5e:10:00:01');
    await page.getByRole('button', { name: 'Add fixed address' }).click();
    const row = page.getByRole('row', { name: /^printer-1 192\.0\.2\.60/ });
    await expect(row).toBeVisible();
    await row.getByRole('button', { name: 'Remove' }).click();
    await row.getByRole('button', { name: /Remove|Tap again|Confirm/ }).click();
    await expect(page.getByRole('row', { name: /^printer-1 / })).toHaveCount(0);
  });
});
