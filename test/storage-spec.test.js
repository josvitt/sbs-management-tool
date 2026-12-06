'use strict';

// docs/STORAGE.md and docs/UPDATE-PROTOCOL.md describe the files on disk for
// a server in another language. These checks read and write those files the
// way the pages say, with nothing but Node's crypto, against the app's own
// code, so the pages cannot drift from what the app does.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const crypto = require('crypto');

const knownHosts = require('../known-hosts');
const boot = require('../update-boot');

const ROOT = path.join(__dirname, '..');
const storage = fs.readFileSync(path.join(ROOT, 'docs', 'STORAGE.md'), 'utf8');
const protocol = fs.readFileSync(path.join(ROOT, 'docs', 'UPDATE-PROTOCOL.md'), 'utf8');

// The vault and the config history are checked against STORAGE.md by the Go
// server's own tests (go/internal/vault, go/internal/confighist).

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
