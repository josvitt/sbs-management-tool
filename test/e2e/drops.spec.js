'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 made on 3 Dec 2026: every queue and storm control
// drop count was 0, no SFP module was in, tcam0 held 122 of 938 entries.
// The drops and the modules below are put on top of it: one in te1/0/1
// with readings, and one in te1/0/2 with no cable, which the switch lists
// among its parts (as .253 did later that day) but gives no readings for.
const V = '1.3.6.1.4.1.9.6.1.101';
const c64 = (n) => [70, { $buf: n.toString(16).padStart(n.toString(16).length + (n.toString(16).length % 2), '0') }];
const str = (s) => [4, { $buf: Buffer.from(s).toString('hex') }];
// te1/0/3 holds a cabled module with the readings .253's SFP-10G-SR gave,
// in its units (milidbm for light).
const CABLED = [[5, 37, 7], [6, 3298500, 8], [7, 3326, 10], [8, -2315, 17], [9, -9868, 17]]
  .flatMap(([t, v, unit]) => [[V + '.90.1.2.1.3.51.' + t, 2, v], [V + '.90.1.2.1.4.51.' + t, 2, unit], [V + '.90.1.2.1.5.51.' + t, 2, 2]]);
const ON_TOP = [
  [V + '.233.2.1.6.1.7.1', ...c64(5000)],      // gi1/0/1, queue 7
  [V + '.77.13.1.2.5.1', ...c64(65536)],       // gi1/0/5, broadcast
  [V + '.77.13.1.3.5.1', ...str('03122026104512')],
  [V + '.243.1.1.4.1.5.49', ...str('CISCO-AVAGO     ')],
  [V + '.243.1.1.5.1.5.49', ...str('10G BASE-SR')],
  [V + '.243.1.1.10.1.5.49', ...str('AVA1727A59E     ')],
  [V + '.243.1.1.4.1.5.50', ...str('CISCO-AVAGO     ')],
  [V + '.243.1.1.5.1.5.50', ...str('10G BASE-SR')],
  [V + '.243.1.1.10.1.5.50', ...str('AVA1727A59F     ')],
  [V + '.243.1.1.4.1.5.51', ...str('CISCO-AVAGO     ')],
  [V + '.243.1.1.5.1.5.51', ...str('10G BASE-SR')]
].concat(CABLED).concat([[5, 41, 7, 2], [6, 3300000, 8, 2], [7, 6200, 10, 2], [8, 560, 11, 2], [9, 12, 11, 5]]
  .flatMap(([t, v, unit, alarm]) => [[V + '.90.1.2.1.3.49.' + t, 2, v], [V + '.90.1.2.1.4.49.' + t, 2, unit], [V + '.90.1.2.1.5.49.' + t, 2, alarm]]));

test.describe('Drops and hardware', () => {
  test('as recorded: no drops, the hardware tables, PoE on every port', async ({ page }) => {
    await openSection(page, 'Drops and hardware');
    await expect(page.getByRole('heading', { name: 'Drops and hardware', level: 2 })).toBeVisible();
    await expect(page.getByText('Storm control has dropped nothing since the switch started.')).toBeVisible();
    await expect(page.getByText('No port has an SFP module plugged in.')).toBeVisible();
    await expect(page.getByRole('row', { name: /Access lists, QoS and the rest.*122 of 938 \(13%\)/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /IPv4 routes.*8 of 896/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /^gi1\/0\/1 .*Delivering power/i })).toBeVisible();
  });

  test.describe('with drops and an SFP module', () => {
    test.use({ onSwitch: { varbinds: ON_TOP } });

    test('Reset to zero on storm control drops asks once more, then clears', async ({ page }) => {
      await openSection(page, 'Drops and hardware');
      const storm = page.locator('#card-b_stormdrops');
      await storm.getByRole('button', { name: 'Reset to zero' }).click();
      await storm.getByRole('button', { name: 'Confirm?' }).click();
      await expect(storm.getByRole('button', { name: 'Reset to zero' })).toBeVisible();
      await expect(page.getByText(/Reset storm control drops failed/)).toHaveCount(0);
    });

    test('lists the port that dropped first, storm drops, the modules and their readings', async ({ page }) => {
      await openSection(page, 'Drops and hardware');
      const queues = page.locator('#card-b_qdrops');
      await expect(queues.getByRole('row').nth(1)).toContainText('gi1/0/1');
      await expect(queues.getByRole('row').nth(1)).toContainText('Q7 5,000');
      await expect(page.getByRole('row', { name: /gi1\/0\/5.*Broadcast.*64 KB.*03-12-2026 10:45:12/ })).toBeVisible();
      const sfp = page.getByRole('row', { name: /te1\/0\/1/ });
      await expect(sfp).toContainText('41 °C');
      await expect(sfp).toContainText('3.30 V');
      await expect(sfp).toContainText('-2.5 dBm');
      await expect(sfp).toContainText('too low');
      await expect(sfp).toContainText('10G BASE-SR, CISCO-AVAGO, serial AVA1727A59E');
      const dark = page.getByRole('row', { name: /te1\/0\/2/ });
      await expect(dark).toContainText('10G BASE-SR, CISCO-AVAGO, serial AVA1727A59F');
      await expect(dark).toContainText('\u2014');
      const cabled = page.getByRole('row', { name: /te1\/0\/3/ });
      for (const t of ['37 °C', '3.30 V', '3.33 mA', '-2.3 dBm (0.59 mW)', '-9.9 dBm (0.10 mW)']) await expect(cabled).toContainText(t);
    });
  });
});
