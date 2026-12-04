'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 made on 2 Dec 2026: 73 messages in memory, info kept
// in memory and on the console, error in flash, two failed SSH sign-ins.
test.describe('Switch log', () => {
  test('shows the counts, the levels and the messages, newest first', async ({ page }) => {
    await openSection(page, 'Events and logs');
    await expect(page.getByRole('heading', { name: 'Switch log', level: 3 })).toBeVisible();
    await expect(page.getByText('73 messages, newest first.', { exact: false })).toBeVisible();
    // 71 alert or emergency messages in memory, which the switch's own counters leave out
    await expect(page.getByRole('definition').filter({ hasText: /^71$/ })).toBeVisible();
    await expect(page.getByText('The switch’s own counters since it started: 19 notices, 974 information.', { exact: false })).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Severities kept in the memory log' })).toHaveValue('info');
    await expect(page.getByRole('combobox', { name: 'Severities kept in the flash log' })).toHaveValue('error');
  });

  test('sets what the memory log keeps', async ({ page }) => {
    await openSection(page, 'Events and logs');
    const memory = page.getByRole('combobox', { name: 'Severities kept in the memory log' });
    await memory.selectOption('warning');
    await page.getByRole('row', { name: /^Memory/ }).getByRole('button', { name: 'Set' }).click();
    await expect(memory).toHaveValue('warning');
    await expect(page.getByText(/Set what the memory log keeps failed/)).toHaveCount(0);
  });
});

test.describe('Failed sign-ins', () => {
  test('lists the refused sign-ins with their attempts', async ({ page }) => {
    await openSection(page, 'Security', 'Who is signed in');
    await expect(page.getByRole('heading', { name: 'Failed sign-ins', level: 3 })).toBeVisible();
    await expect(page.getByRole('row', { name: /SSH.*21/ })).toBeVisible();
  });
});

// Port errors are read when the popup opens, so the recording has none:
// gi1/0/3's dot3 errors and queue 1 as .253 answered them on 2 Dec 2026
// (all zero, alignment unanswered), with 12 FCS errors and 5 drops on top.
const DOT3 = '1.3.6.1.2.1.10.7.2.1';
const Q = '1.3.6.1.4.1.9.6.1.101.233.2.1';
const c64 = (n) => [70, { $buf: n.toString(16).padStart(2, '0') }];
const ERRORS = [3, 4, 5, 7, 8, 9, 10, 11, 13, 16, 18].map((c) => [DOT3 + '.' + c + '.3', ...c64(c === 3 ? 12 : 0)])
  .concat([4, 5, 6, 7].map((c) => [Q + '.' + c + '.3.1.1', ...c64(c === 6 ? 5 : 0)]));

test.describe('Port popup', () => {
  test.use({ onSwitch: { varbinds: ERRORS } });

  test('the Diagnostics tab shows errors in detail and the queues', async ({ page }) => {
    await page.getByRole('button', { name: 'gi1/0/3, Up' }).click();
    const popup = page.getByRole('dialog', { name: 'gi1/0/3' });
    await popup.getByRole('button', { name: 'Diagnostics', exact: true }).click();
    await expect(popup.getByText('Errors in detail')).toBeVisible();
    await expect(popup.getByText('CRC (FCS) errors')).toBeVisible();
    await expect(popup.getByRole('definition').filter({ hasText: /^12$/ })).toBeVisible();
    await expect(popup.getByText('5 packets dropped because a queue was full.')).toBeVisible();
  });
});

// .253 had no unexpected restarts on 2 Dec 2026; one is added here, laid
// out as the MIB gives it (the log table's columns).
const RS = '1.3.6.1.4.1.9.6.1.101.82.2.26.1';
const s = (t) => [4, { $buf: Buffer.from(t).toString('hex') }];
const RESTART = [[RS + '.1.2147483646', 66, 1], [RS + '.2.2147483646', ...s('28-Nov-2026 03:12:40')], [RS + '.3.2147483646', ...s('SYSLOG')],
  [RS + '.4.2147483646', 2, 0], [RS + '.5.2147483646', ...s('OSFATAL')], [RS + '.6.2147483646', ...s('%SYSLOG-F-OSFATAL: Watchdog expired\r\n')],
  ['1.3.6.1.4.1.9.6.1.101.82.2.27.0', 2, 1]];

test.describe('Unexpected restarts', () => {
  test('says when the switch last started and that it recorded none', async ({ page }) => {
    await openSection(page, 'Events and logs');
    await expect(page.getByRole('heading', { name: 'Unexpected restarts', level: 3 })).toBeVisible();
    await expect(page.getByText(/^Last started .+ ago\. The switch.s list of unexpected restarts is empty\. Some crashes leave it empty/)).toBeVisible();
  });

  test.describe('with one recorded', () => {
    test.use({ onSwitch: { varbinds: RESTART } });
    test('lists it with what the switch logged', async ({ page }) => {
      await openSection(page, 'Events and logs');
      const card = page.locator('.panel').filter({ has: page.getByRole('heading', { name: 'Unexpected restarts', level: 3 }) });
      await expect(card.getByText(/1 restart the switch lists as unexpected/)).toBeVisible();
      await expect(card.getByRole('row', { name: /28-Nov-2026 03:12:40/ })).toContainText('Watchdog expired');
      await expect(card.getByRole('row', { name: /28-Nov-2026 03:12:40/ })).toContainText('Emergency');
    });
  });
});

// .253 after its crash on 3 Dec 2026: an empty restart list, and the crash
// report fatal_txt (716 bytes) on flash.
const F = '1.3.6.1.4.1.9.6.1.101.96.2.1';
const fx = Array.from(Buffer.from('fatal_txt')).join('.');
const FATAL = [[F + '.2.' + fx, 4, { $buf: '03' }], [F + '.3.' + fx, 2, 716], [F + '.4.' + fx, ...s('03-Dec-2026')],
  [F + '.5.' + fx, ...s('14:44:10')], [F + '.6.' + fx, 2, 1], [F + '.7.' + fx, 2, 716], [F + '.8.' + fx, ...s('flash://fatal_txt')]];

test.describe('Unexpected restarts with a crash report on flash', () => {
  test.use({ onSwitch: { varbinds: FATAL } });
  test('says the list is empty but a report was saved, and offers it', async ({ page }) => {
    await openSection(page, 'Events and logs');
    const card = page.locator('.panel').filter({ has: page.getByRole('heading', { name: 'Unexpected restarts', level: 3 }) });
    await expect(card.getByText(/list of unexpected restarts is empty, but it saved a crash report\./)).toBeVisible();
    await expect(card.getByText('Crash report on flash')).toBeVisible();
    await expect(card.getByText(/The switch wrote fatal_txt on 03-Dec-2026 14:44:10/)).toBeVisible();
    await expect(card.getByRole('button', { name: 'Show report' })).toBeVisible();
  });
});

// The recording of .253 made on 4 Dec 2026: SSH, HTTP, HTTPS and the CWA
// ports listening on IPv4 and IPv6, six UDP ports, no connection open. One
// HTTPS connection is added here, laid out as the MIB gives it.
const TCP = '1.3.6.1.2.1.6.16.1';
const CONN = '1.4.192.0.2.253.443.1.4.203.0.113.5.51544';
test.describe('Open connections', () => {
  test('lists the listening ports, each once, and says no one is connected', async ({ page }) => {
    await openSection(page, 'Security', 'Who is signed in');
    await expect(page.getByRole('heading', { name: 'Open connections', level: 3 })).toBeVisible();
    await expect(page.getByText('No one is connected over SSH, Telnet or the web pages now.', { exact: false })).toBeVisible();
    await expect(page.getByRole('row', { name: /^SSH 22 TCP IPv4, IPv6$/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /^CWA HTTPS 40004 TCP/ })).toBeVisible();
    await expect(page.getByRole('row', { name: /^NTP 123 UDP IPv4$/ })).toBeVisible();
    await expect(page.getByText('The switch has turned away no SNMP request since it started.')).toBeVisible();
  });

  test.describe('with a connection open', () => {
    test.use({ onSwitch: { varbinds: [[TCP + '.7.' + CONN, 2, 5], [TCP + '.8.' + CONN, 4, { $buf: Buffer.from('HTTPS').toString('hex') }]] } });
    test('shows who is connected', async ({ page }) => {
      await openSection(page, 'Security', 'Who is signed in');
      await expect(page.getByRole('row', { name: /203\.0\.113\.5:51544 192\.0\.2\.253:443 HTTPS Open/ })).toBeVisible();
    });
  });
});
