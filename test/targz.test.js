'use strict';
// The archive reader (targz.js), which scripts/check-bundle.js unpacks a
// release bundle with. The rest of self-update is the Go server's and the Go
// starter's (go/internal/updater, go/internal/starter), with their own tests.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const zlib = require('zlib');

const { extractTarGz } = require('../targz');

const tmpDir = () => fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-update-'));
const write = (file, text) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, text); };
const read = (file) => fs.readFileSync(file, 'utf8');

// ---- a minimal tar writer, so the tests need no tar program ----
function tarHeader(name, size, type, extra) {
  const h = Buffer.alloc(512);
  h.write(name.slice(0, 100), 0);
  h.write('0000644\0', 100); h.write('0000000\0', 108); h.write('0000000\0', 116);
  h.write(size.toString(8).padStart(11, '0') + '\0', 124);
  h.write('00000000000\0', 136);
  h.write('        ', 148);
  h.write(type, 156);
  if (extra && extra.link) h.write(extra.link, 157);
  h.write('ustar\0', 257); h.write('00', 263);
  if (extra && extra.prefix) h.write(extra.prefix, 345);
  let sum = 0; for (const b of h) sum += b;
  h.write(sum.toString(8).padStart(6, '0') + '\0 ', 148);
  return h;
}
const pad = (buf) => Buffer.concat([buf, Buffer.alloc((512 - (buf.length % 512)) % 512)]);
function makeTarGz(entries) {
  const parts = [];
  for (const e of entries) {
    if (e.pax) {
      const rec = ' path=' + e.pax + '\n';
      let len = rec.length + 3; len = String(len).length + rec.length;
      const body = Buffer.from(len + rec);
      parts.push(tarHeader('PaxHeader', body.length, 'x'), pad(body));
    }
    const data = Buffer.from(e.data || '');
    parts.push(tarHeader(e.name, e.type === '5' || e.type === '2' ? 0 : data.length, e.type || '0', e));
    if (e.type !== '5' && e.type !== '2') parts.push(pad(data));
  }
  parts.push(Buffer.alloc(1024));
  return zlib.gzipSync(Buffer.concat(parts));
}

// A release archive the way GitHub serves it: everything under one folder.
function releaseArchive(version, extra) {
  const top = 'josvitt-sbs-management-tool-abc1234/';
  return makeTarGz([
    { name: top, type: '5' },
    { name: top + 'package.json', data: JSON.stringify({ name: 'sbs-management-tool', version }) },
    { name: top + 'package-lock.json', data: '{}' },
    { name: top + 'server.js', data: '// v' + version },
    { name: top + 'scripts/self-check.js', data: '' },
    ...(extra || [])
  ]);
}

// ---- targz ----

test('targz unpacks a GitHub-style archive, stripping its top folder', () => {
  const dir = tmpDir();
  const long = 'a/' + 'deep/'.repeat(30) + 'file.txt';
  const gz = makeTarGz([
    { name: 'top/', type: '5' },
    { name: 'top/readme.md', data: 'hello' },
    { name: 'ignored-name', pax: 'top/' + long, data: 'long path' },
    { name: 'mid/file.js', prefix: 'top/public', data: 'prefixed' },
    { name: 'top/link', type: '2', link: '/etc/passwd' }
  ]);
  const out = extractTarGz(gz, dir, { strip: 1 });
  assert.equal(read(path.join(dir, 'readme.md')), 'hello');
  assert.equal(read(path.join(dir, long)), 'long path');
  assert.equal(read(path.join(dir, 'public', 'mid', 'file.js')), 'prefixed');
  assert.equal(fs.existsSync(path.join(dir, 'link')), false);
  assert.equal(out.skipped, 1);
});

test('targz refuses an entry that climbs out of the folder', () => {
  const dir = tmpDir();
  for (const bad of ['top/../../escape.txt', '/abs/file', 'top/..\\x', 'C:/x']) {
    assert.throws(() => extractTarGz(makeTarGz([{ name: bad, data: 'x' }]), path.join(dir, 'out'), { strip: 1 }), /unsafe path/);
  }
  assert.equal(fs.existsSync(path.join(dir, 'escape.txt')), false);
});
