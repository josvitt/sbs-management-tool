'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 (LLDP detail read on 4 Dec 2026): two phones on
// gi1/0/1 and gi1/0/2, both negotiating 1000 full; gi1/0/1 has speed
// negotiation off at the switch's end. The phone on gi1/0/1 reports voice
// and voice signalling policies it has not been given.
test.describe('Neighbour checks', () => {
  test('flags the negotiation difference and shows the phones, power and EEE', async ({ page }) => {
    await openSection(page, 'Administration', 'Discovery - LLDP and CDP');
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

// .253 had no LACP channel and no denies on 4 Dec 2026; added here as the
// MIBs lay them out.
const LACP_S = '1.2.840.10006.300.43.1.2.2.1', LACP_D = '1.2.840.10006.300.43.1.2.3.1';
test.describe('with an LACP member and a denied packet', () => {
  test.use({ onSwitch: { varbinds: [[LACP_S + '.1.5', 65, 120], [LACP_S + '.5.5', 65, 0], [LACP_S + '.6.5', 65, 121],
    [LACP_D + '.3.5', 2, 2], [LACP_D + '.11.5', 65, 1], [LACP_D + '.12.5', 65, 4],
    ['1.3.6.1.4.1.9.6.1.101.88.42.1.2.3', 2, 37]] } });

  test('the member shows as waiting with its partner changes, and the deny on its port', async ({ page }) => {
    await openSection(page, 'Administration', 'Discovery - LLDP and CDP');
    await expect(page.getByRole('row', { name: /^gi1\/0\/5 Waiting 120 \/ 121 0 1 4$/ })).toBeVisible();
    await openSection(page, 'Access Control');
    await expect(page.getByRole('heading', { name: 'Packets denied', level: 3 })).toBeVisible();
    await expect(page.getByRole('row', { name: /^gi1\/0\/3 37$/ })).toBeVisible();
  });
});
