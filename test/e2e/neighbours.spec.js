'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 (LLDP detail read on 4 Dec 2026): two phones on
// gi1/0/1 and gi1/0/2, both negotiating 1000 full; gi1/0/1 has speed
// negotiation off at the switch's end. The phone on gi1/0/1 reports voice
// and voice signalling policies it has not been given.
test.describe('Neighbour checks', () => {
  test('flags the negotiation difference and shows the phones, power and EEE', async ({ page }) => {
    await openSection(page, 'Ports', 'What is plugged in');
    await expect(page.getByRole('heading', { name: 'Neighbour checks', level: 3 })).toBeVisible();
    await expect(page.getByText('1 link differs between the two ends.', { exact: false })).toBeVisible();
    await expect(page.getByRole('row', { name: /gi1\/0\/1 .*Speed negotiation is off here and on at the other end/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /gi1\/0\/2 .*Matches/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /gi1\/0\/1 .*Voice signalling Not set/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /gi1\/0\/2 .*6\.4 W 6\.4 W/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /gi1\/0\/1 .*17 \/ 17 µs/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /^gi1\/0\/1 359 178 0 1 Off 0 \/ 0$/ })).toBeVisible();
  });
});
