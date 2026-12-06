'use strict';

const { test, expect, openSection } = require('./fixtures');

// The recording of .253 with what it answered on 3 Dec 2026: no banner
// text, every banner shown on SSH, Telnet and the console; the lockout off;
// two self-signed certificates, HTTPS on certificate 1.
// One card, shown a part at a time on the pages the switch's own web page
// has each part on (BUILTIN `pages`).
const card = (page) => page.locator('#card-b_access');

test.describe('Sign-in and HTTPS', () => {
  test('shows the lockout off and the banners on Login Settings, and both certificates on SSL Server', async ({ page }) => {
    await openSection(page, 'Security', 'Login Settings');
    const c = card(page);
    await expect(c.getByText('Sign-in lockout', { exact: true })).toBeVisible();
    await expect(c.getByText('HTTPS certificates', { exact: true })).toBeHidden();
    await expect(c.getByText('Off.', { exact: true })).toBeVisible();
    await expect(c.getByRole('row', { name: /^Before sign-in/ })).toContainText('None');
    await openSection(page, 'Security', 'SSL Server');
    await expect(c.getByText('HTTPS certificates', { exact: true })).toBeVisible();
    await expect(c.getByText('Sign-in lockout', { exact: true })).toBeHidden();
    await expect(c.getByRole('row', { name: /^1 \(in use\)/ })).toContainText('2162-10-23 (later)');
    await expect(c.getByRole('row', { name: /^2 / })).toContainText('2048-bit RSA');
  });

  test('turns the lockout on from its form, and it reads back', async ({ page }) => {
    await openSection(page, 'Security', 'Login Settings');
    const c = card(page);
    await c.getByRole('button', { name: 'Turn on', exact: true }).click();
    const pop = page.getByRole('dialog', { name: 'Sign-in lockout' });
    await pop.getByRole('spinbutton', { name: 'Failed sign-ins' }).fill('4');
    await pop.getByRole('button', { name: 'Turn lockout on' }).click();
    await expect(pop).toBeHidden();
    await expect(c.getByText(/^On: 4 failures within 60 seconds blocks sign-ins for 5 minutes\.$/)).toBeVisible();
  });

  test('shows the timeouts on User Accounts and which methods each way in uses on Management Access Authentication', async ({ page }) => {
    await openSection(page, 'Administration', 'User Accounts');
    const c = card(page);
    await expect(c.getByRole('row', { name: /^SSH idle sign-out/ })).toContainText('10 minutes');
    await expect(c.getByRole('row', { name: /^Console idle sign-out/ })).toContainText('Never');
    await expect(c.getByRole('row', { name: /^Password expiry/ })).toContainText('Never expire');
    await openSection(page, 'Security', 'Management Access Authentication');
    await expect(c.getByRole('row', { name: /^Console local users enable password$/ })).toBeVisible();
    await expect(c.getByRole('row', { name: /^SSH local users No password$/ })).toBeVisible();
    await expect(c.getByText(/Command accounting: TACACS\+ \(Telnet, SSH, Console\)\./)).toBeVisible();
  });

  test('sets the SSH idle sign-out in minutes, and it reads back', async ({ page }) => {
    await openSection(page, 'Administration', 'User Accounts');
    const c = card(page);
    await c.getByRole('row', { name: /^SSH idle sign-out/ }).getByRole('button', { name: 'Change' }).click();
    const pop = page.getByRole('dialog', { name: 'SSH idle sign-out' });
    await pop.getByRole('spinbutton').fill('15');
    await pop.getByRole('button', { name: 'Set', exact: true }).click();
    await expect(pop).toBeHidden();
    await expect(c.getByRole('row', { name: /^SSH idle sign-out/ })).toContainText('15 minutes');
  });

  test('hides a banner on Telnet', async ({ page }) => {
    await openSection(page, 'Security', 'Login Settings');
    const c = card(page);
    await c.getByRole('switch', { name: 'Before sign-in on Telnet' }).click();
    await expect(c.getByRole('switch', { name: 'Before sign-in on Telnet' })).toHaveText('Off');
  });

  test('asks twice before making a certificate', async ({ page }) => {
    await openSection(page, 'Security', 'SSL Server');
    const c = card(page);
    await c.getByRole('row', { name: /^2 / }).getByRole('button', { name: 'New' }).click();
    const pop = page.getByRole('dialog', { name: 'Certificate 2' });
    await pop.getByRole('button', { name: 'Make certificate' }).click();
    await expect(pop.getByText(/A new key replaces certificate 2.s for good\./)).toBeVisible();
  });

  test('makes a signing request for certificate 2 and shows it to copy', async ({ page }) => {
    await openSection(page, 'Security', 'SSL Server');
    const c = card(page);
    await c.getByRole('row', { name: /^2 / }).getByRole('button', { name: 'New' }).click();
    const pop = page.getByRole('dialog', { name: 'Certificate 2' });
    await pop.getByRole('button', { name: 'Signing request', exact: true }).click();
    await pop.getByRole('textbox', { name: 'Common name' }).fill('sw253.lab');
    await pop.getByRole('button', { name: 'Make signing request' }).click();
    await expect(pop.getByRole('textbox', { name: 'Signing request' })).toHaveValue(/^-----BEGIN CERTIFICATE REQUEST-----/);
    await expect(pop.getByRole('button', { name: 'Save as file' })).toBeVisible();
  });

  test('installs a signed certificate in certificate 2, and refuses text that is not one', async ({ page }) => {
    await openSection(page, 'Security', 'SSL Server');
    const c = card(page);
    await c.getByRole('row', { name: /^2 / }).getByRole('button', { name: 'New' }).click();
    const pop = page.getByRole('dialog', { name: 'Certificate 2' });
    await pop.getByRole('button', { name: 'Install signed', exact: true }).click();
    await pop.getByRole('textbox', { name: 'Signed certificate' }).fill('not a certificate');
    await pop.getByRole('button', { name: 'Install certificate' }).click();
    await expect(page.getByText(/Paste the certificate in PEM form/).first()).toBeVisible();
    const pem = require('fs').readFileSync(require('path').join(__dirname, '..', 'fixtures', 'certs', 'signed.pem'), 'utf8');
    await pop.getByRole('textbox', { name: 'Signed certificate' }).fill(pem);
    await pop.getByRole('button', { name: 'Install certificate' }).click();
    await expect(pop).toBeHidden();
    await expect(page.getByText('Install the certificate failed')).toHaveCount(0);
  });
});

// SSH keys: .253 had none on 2 Dec 2026. The recorded switch lists a
// fingerprint once the fragments the app writes join into a key
// (test/e2e/support/serve-go.js), as the MIB says the switch does.
const crypto = require('crypto');
function rsaLine() {
  const j = crypto.generateKeyPairSync('rsa', { modulusLength: 2048 }).publicKey.export({ format: 'jwk' });
  const part = (b) => { const l = Buffer.alloc(4); l.writeUInt32BE(b.length); return Buffer.concat([l, b]); };
  const mp = (s) => { let b = Buffer.from(s, 'base64url'); if (b[0] & 0x80) b = Buffer.concat([Buffer.from([0]), b]); return b; };
  const blob = Buffer.concat([part(Buffer.from('ssh-rsa')), part(mp(j.e)), part(mp(j.n))]);
  return { line: 'ssh-rsa ' + blob.toString('base64') + ' joe@pc', md5: crypto.createHash('md5').update(blob).digest('hex').match(/../g).join(':') };
}

test.describe('SSH keys', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Security', 'SSH Server');
    await expect(card(page).getByText('SSH keys', { exact: true })).toBeVisible();
  });

  test('says no user has a key', async ({ page }) => {
    await expect(card(page).getByText('No user has a key on the switch.')).toBeVisible();
  });

  test('adds a key, shows its fingerprint, and deletes it after two taps', async ({ page }) => {
    const c = card(page);
    const k = rsaLine();
    await c.getByRole('button', { name: '+ Add key' }).click();
    const pop = page.getByRole('dialog', { name: 'SSH key' });
    await pop.getByRole('textbox', { name: 'user name' }).fill('joe');
    await pop.getByRole('textbox', { name: 'Public key' }).fill(k.line);
    await pop.getByRole('button', { name: 'Add key' }).click();
    await expect(pop).toBeHidden();
    const row = c.getByRole('row', { name: /^joe/ });
    await expect(row).toContainText(k.md5);
    await expect(row).toContainText('RSA');
    await row.getByRole('button', { name: 'Delete' }).click();
    await expect(c.getByText('joe will need a password to sign in over SSH.')).toBeVisible();
    await row.getByRole('button', { name: 'Confirm?' }).click();
    await expect(c.getByText('No user has a key on the switch.')).toBeVisible();
  });

  test('refuses a private key before sending anything', async ({ page }) => {
    await card(page).getByRole('button', { name: '+ Add key' }).click();
    const pop = page.getByRole('dialog', { name: 'SSH key' });
    await pop.getByRole('textbox', { name: 'user name' }).fill('joe');
    await pop.getByRole('textbox', { name: 'Public key' }).fill('-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaA==\n-----END OPENSSH PRIVATE KEY-----');
    await pop.getByRole('button', { name: 'Add key' }).click();
    await expect(page.getByText(/That is a private key/)).toBeVisible();
  });
});

// SSH server algorithms: .253 offered every one the switch knows on 4 Dec
// 2026, the old SHA-1 and DSA ones among them.
test.describe('SSH server', () => {
  test.beforeEach(async ({ page }) => {
    await openSection(page, 'Security', 'SSH Server');
    await expect(card(page).getByText('SSH server', { exact: true })).toBeVisible();
  });

  test('lists what the switch offers and turns the old ones off after two taps', async ({ page }) => {
    const c = card(page);
    const kex = c.getByRole('row', { name: /^Key exchange / });
    await expect(kex).toContainText('diffie-hellman-group14-sha1 (old)');
    await c.getByRole('button', { name: 'Turn off old algorithms' }).click();
    await expect(page.getByText(/SSH clients too old for SHA-2/)).toBeVisible();
    await c.getByRole('button', { name: 'Turn them off?' }).click();
    await expect(kex).not.toContainText('(old)');
    await expect(c.getByRole('row', { name: /^Host key signature / })).toHaveText(/rsa-sha2-512, rsa-sha2-256\s*Change/);
  });

  test('changes one kind in its popup, and refuses an empty list', async ({ page }) => {
    const c = card(page);
    await c.getByRole('row', { name: /^Integrity/ }).getByRole('button', { name: 'Change' }).click();
    const pop = page.getByRole('dialog', { name: /SSH integrity/ });
    for (const n of ['hmac-sha2-256', 'hmac-sha2-512', 'hmac-sha1']) await pop.getByRole('checkbox', { name: n }).uncheck();
    await pop.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByText(/Keep at least one algorithm/).first()).toBeVisible();
    await pop.getByRole('checkbox', { name: 'hmac-sha2-512' }).check();
    await pop.getByRole('button', { name: 'Apply' }).click();
    await expect(pop).toBeHidden();
    await expect(c.getByRole('row', { name: /^Integrity/ })).toContainText('hmac-sha2-512');
    await expect(c.getByRole('row', { name: /^Integrity/ })).not.toContainText('hmac-sha1');
  });

  // The host key itself is changed only on the switch (switch-test-ssh-host-key.js):
  // here, the row and the two-tap warning before anything is sent.
  test('the RSA host key row warns twice before a new key is made', async ({ page }) => {
    const c = card(page);
    const row = c.getByRole('row', { name: /^RSA host key / });
    await expect(row).toContainText('The switch’s own, made automatically');
    await expect(row.getByRole('button', { name: 'Use the switch’s own' })).toHaveCount(0);
    await row.getByRole('button', { name: 'Make new' }).click();
    await expect(page.getByText(/The old key cannot be brought back/)).toBeVisible();
    await expect(row.getByRole('button', { name: 'Replace the key?' })).toBeVisible();
  });
});
