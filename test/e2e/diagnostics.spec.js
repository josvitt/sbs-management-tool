'use strict';

const { test, expect, openSection } = require('./fixtures');

// ARP rows in the shape .253 answered (index ifIndex.a.b.c.d), on VLAN 998's
// interface. 00:00:5E:00:53:00 is in the recording's MAC table on VLAN 998.
const ARP = '1.3.6.1.2.1.4.22.1';
const arp = (ip, mac, type) => [
  [ARP + '.1.100997.' + ip, 2, 100997], [ARP + '.2.100997.' + ip, 4, { $buf: mac }],
  [ARP + '.3.100997.' + ip, 64, ip], [ARP + '.4.100997.' + ip, 2, type]];

test.describe('ARP table', () => {
  test.use({ onSwitch: { varbinds: [].concat(arp('192.0.2.254', '00005e005300', 3), arp('192.0.2.77', '00005e005399', 4)) } });

  test('lists each address with its MAC, VLAN, port and type', async ({ page }) => {
    await openSection(page, 'IP and routing', 'ARP table');
    await expect(page.getByText(/^2 addresses the switch has talked to/)).toBeVisible();
    await expect(page.getByRole('row', { name: /^192\.0\.2\.77 00:00:5E:00:53:99 998.* — Static$/ })).toBeVisible();
    const learned = page.getByRole('row', { name: /^192\.0\.2\.254 00:00:5E:00:53:00 998/ });
    await expect(learned).toContainText('Learned');
    await expect(learned).not.toContainText('—');
  });
});

test.describe('Ping from the switch', () => {
  test('shows how many pings came back and how long they took', async ({ page }) => {
    await openSection(page, 'Diagnostics', 'Ping and traceroute');
    const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Ping from the switch' }) });
    await card.getByRole('textbox', { name: 'Address' }).fill('192.0.2.20');
    await card.getByRole('button', { name: 'Ping', exact: true }).click();
    await expect(card.getByText('4 of 4 pings')).toBeVisible();
    await expect(card.getByText('1 ms fastest, 2 ms on average, 3 ms slowest')).toBeVisible();
    await expect(card.getByText(/^Every ping was answered\./)).toBeVisible();
  });

  test('a host name is refused before anything is sent', async ({ page }) => {
    await openSection(page, 'Diagnostics', 'Ping and traceroute');
    const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Ping from the switch' }) });
    await card.getByRole('textbox', { name: 'Address' }).fill('gateway.example');
    await card.getByRole('button', { name: 'Ping', exact: true }).click();
    await expect(page.getByText(/must be an IPv4 address/)).toBeVisible();
  });
});

test.describe('Traceroute from the switch', () => {
  test('lists each hop with its probe times and says the address was reached', async ({ page }) => {
    await openSection(page, 'Diagnostics', 'Ping and traceroute');
    const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Traceroute from the switch' }) });
    await card.getByRole('textbox', { name: 'Address' }).fill('192.0.2.254');
    await card.getByRole('button', { name: 'Trace', exact: true }).click();
    await expect(card.getByRole('row', { name: /^1 192\.0\.2\.254 10 ms\s+90 ms\s+30 ms$/ })).toBeVisible();
    await expect(card.getByText(/^Reached 192\.0\.2\.254 in 1 hop\./)).toBeVisible();
  });
});
