'use strict';

// docs/STORAGE.md and docs/UPDATE-PROTOCOL.md describe the files on disk for
// a server in another language. These checks read and write those files the
// way the pages say, with nothing but Node's crypto, against the app's own
// code, so the pages cannot drift from what the app does.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const crypto = require('crypto');

// A passphrase, so the vault derives its key and writes no key file here.
process.env.SBS_PASSPHRASE = 'storage-spec-passphrase';
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-storage-'));
process.env.SBS_CONFIG_HISTORY_DIR = path.join(tmp, 'config-history');

const vault = require('../vault');
const configHistory = require('../config-history');
const knownHosts = require('../known-hosts');
const boot = require('../update-boot');

const ROOT = path.join(__dirname, '..');
const storage = fs.readFileSync(path.join(ROOT, 'docs', 'STORAGE.md'), 'utf8');
const protocol = fs.readFileSync(path.join(ROOT, 'docs', 'UPDATE-PROTOCOL.md'), 'utf8');

// The key as STORAGE.md gives it for a passphrase.
const salt = crypto.createHash('sha256').update('switch-console-v1').digest().subarray(0, 16);
const KEY = crypto.scryptSync(process.env.SBS_PASSPHRASE, salt, 32, { N: 16384, r: 8, p: 1 });

// iv (12) | tag (16) | ciphertext, AES-256-GCM.
function specDecrypt(buf) {
  const d = crypto.createDecipheriv('aes-256-gcm', KEY, buf.subarray(0, 12));
  d.setAuthTag(buf.subarray(12, 28));
  return Buffer.concat([d.update(buf.subarray(28)), d.final()]).toString('utf8');
}
function specEncrypt(text) {
  const iv = crypto.randomBytes(12);
  const c = crypto.createCipheriv('aes-256-gcm', KEY, iv);
  const body = Buffer.concat([c.update(text, 'utf8'), c.final()]);
  return Buffer.concat([iv, c.getAuthTag(), body]);
}

test.after(() => fs.rmSync(tmp, { recursive: true, force: true }));

test('the vault is AES-256-GCM, iv | tag | ciphertext, under the key STORAGE.md gives', () => {
  const state = { switches: [{ id: '9f2c4e1a7b3d5c60', host: '192.0.2.10' }], activeId: null };
  assert.deepEqual(JSON.parse(specDecrypt(vault.encrypt(JSON.stringify(state)))), state);
  assert.deepEqual(JSON.parse(vault.decrypt(specEncrypt(JSON.stringify(state)))), state);
});

test('a config-history version is <time>-<hash>.enc, encrypted like the vault', () => {
  const text = 'hostname sw1\n';
  const v = configHistory.record('192.0.2.10', text);
  const file = path.join(process.env.SBS_CONFIG_HISTORY_DIR, '192.0.2.10', v.id + '.enc');
  assert.match(path.basename(file), /^\d{8}T\d{9}Z-[0-9a-f]{12}\.enc$/);
  assert.equal(v.id.slice(20), crypto.createHash('sha256').update(text).digest('hex').slice(0, 12));
  assert.equal(specDecrypt(fs.readFileSync(file)), text);
  assert.equal(configHistory.record('192.0.2.10', text), null, 'the same text is not stored twice');
});

test('a host key fingerprint is SHA256: and base64 without padding', () => {
  const key = Buffer.from('a host key');
  assert.equal(knownHosts.fingerprint(key),
    'SHA256:' + crypto.createHash('sha256').update(key).digest('base64').replace(/=+$/, ''));
});

test('UPDATE-PROTOCOL.md lists exactly the names an update never touches', () => {
  const section = protocol.slice(protocol.indexOf('## 5.'), protocol.indexOf('## 6.'));
  const block = section.slice(section.indexOf('```') + 3, section.indexOf('```', section.indexOf('```') + 3));
  const listed = block.split(/\s+/).filter(Boolean);
  const literal = listed.filter((n) => !n.includes('*'));
  assert.deepEqual(literal.slice().sort(), Array.from(boot.PROTECTED).sort());
  for (const n of listed) assert.ok(boot.isProtected(n.replace('*', 'x')), n);
  assert.ok(boot.isProtected('history.json.tmp-12-ab'), 'a name holding .tmp- is protected');
});

test('every store STORAGE.md lists is out of an update\'s reach', () => {
  const table = storage.slice(0, storage.indexOf('## How a file is written'));
  const names = [...table.matchAll(/^\| `([^`]+)`/gm)].map((m) => m[1]);
  assert.ok(names.length >= 10, 'the table was read');
  for (const n of names) {
    const top = n.split('/')[0].replace(/<[^>]+>/g, 'x');
    assert.ok(boot.isProtected(top), n + ' (' + top + ') is not protected');
  }
});
