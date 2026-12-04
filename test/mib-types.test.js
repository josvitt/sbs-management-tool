'use strict';
// The MIB database keeps each object's full type (docs/MIB-DB.md), and an
// OCTET STRING is read by the encoding its type gives, not by a guess.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');
const mib = require('../mibdb');
const { formatOctetString, describeVarbind, mapSetVarbinds, textToOctets } = require('../snmp-core');

const ROOT = path.join(__dirname, '..');
const DBS = ['oid-db.json', 'oid-db-c1300x.json'].map((f) => path.join(ROOT, 'public', 'mib', f));
const DOC = fs.readFileSync(path.join(ROOT, 'docs', 'MIB-DB.md'), 'utf8');
const ENCODINGS = ['text', 'mac', 'ipv4', 'ipv6', 'inet', 'portlist', 'datetime', 'bits', 'hex', 'octets'];

test('each database carries a resolved type for every object that has a syntax', () => {
  for (const file of DBS) {
    const db = JSON.parse(fs.readFileSync(file, 'utf8'));
    const name = path.basename(file);
    assert.deepEqual(db.fields, ['name', 'oid', 'access', 'syntax', 'description', 'mib', 'enumId', 'units', 'typeId'], name);
    for (const t of db.types) {
      assert.ok(t.base, name + ': a type has its base type');
      const octets = t.base === 'OCTET STRING' || t.base === 'BITS';
      if (octets) assert.ok(ENCODINGS.includes(t.encoding), name + ': ' + JSON.stringify(t));
      else assert.equal(t.encoding, undefined, name + ': only octet strings and BITS have an encoding: ' + JSON.stringify(t));
    }
    for (const row of db.entries) {
      assert.equal(row.length, 9, name + ': ' + row[0]);
      if (row[3]) assert.ok(row[8] >= 0 && db.types[row[8]], name + ': ' + row[0] + ' (' + row[3] + ') has a type');
      // The syntax is whole now (it was cut at 40 characters).
      assert.ok(!/\{/.test(row[3]), name + ': ' + row[0] + ' keeps no enum body in its syntax');
    }
  }
});

test('the types the app relies on resolve as their MIBs define them', () => {
  const t = (n) => mib.lookup(n).type;
  assert.deepEqual(t('ifPhysAddress'), { base: 'OCTET STRING', tc: 'PhysAddress', hint: '1x:', encoding: 'mac' });
  assert.equal(t('dot1dTpFdbAddress').encoding, 'mac');
  assert.equal(t('dot1dTpFdbAddress').size, '6');
  assert.equal(t('sysDescr').encoding, 'text');
  assert.equal(t('sysDescr').size, '0..255');
  assert.equal(t('dot1qVlanStaticEgressPorts').encoding, 'portlist');
  assert.equal(t('ipAddressAddr').encoding, 'inet');
  assert.equal(t('lldpLocSysCapEnabled').encoding, 'bits');
  assert.equal(t('dot3adAggPortActorAdminState').encoding, 'bits');
  assert.equal(t('snmpEngineID').encoding, 'hex');
  assert.equal(t('rlAAAUserLoginDate').encoding, 'datetime');
  assert.deepEqual(t('ifInOctets'), { base: 'Counter32' });
  assert.equal(t('ifAdminStatus').base, 'INTEGER');
  assert.deepEqual(t('sysUpTime'), { base: 'TimeTicks' });
});

test('docs/MIB-DB.md describes every encoding the databases use', () => {
  const used = new Set();
  for (const file of DBS) for (const t of JSON.parse(fs.readFileSync(file, 'utf8')).types) if (t.encoding) used.add(t.encoding);
  for (const e of used) assert.match(DOC, new RegExp('`' + e + '`'), e);
  for (const e of ENCODINGS) assert.match(DOC, new RegExp('`' + e + '`'), e);
});

const entry = (name) => mib.lookup(name);
const buf = (...b) => Buffer.from(b);

test('an octet string is read by its type', () => {
  assert.deepEqual(formatOctetString(buf(0, 0x5e, 0, 0x53, 0, 1), entry('ifPhysAddress')),
    { value: '00:5E:00:53:00:01', display: '00:5E:00:53:00:01' });
  // Text: a trailing NUL is padding, and UTF-8 is text (it was hex).
  assert.deepEqual(formatOctetString(Buffer.from('sw-1\0'), entry('sysName')), { value: 'sw-1', display: 'sw-1' });
  assert.equal(formatOctetString(Buffer.from('Zürich'), entry('sysLocation')).value, 'Zürich');
  // A port list whose bytes happen to be printable stays bytes (it was text).
  assert.deepEqual(formatOctetString(buf(0x41, 0x80), entry('dot1qVlanStaticEgressPorts')),
    { value: '41 80', display: '41 80  (hex)', decoded: 'ports 2, 8-9' });
  assert.equal(formatOctetString(buf(0, 0), entry('dot1qVlanStaticEgressPorts')).decoded, 'no ports');
  // BITS: 0x28 is "(" as text; it is bridge and router.
  assert.deepEqual(formatOctetString(buf(0x28, 0), entry('lldpLocSysCapEnabled')),
    { value: '28 00', display: '28 00  (hex)', decoded: 'bridge, router' });
  assert.equal(formatOctetString(buf(0x22), entry('dot3adAggPortActorAdminState')).value, '22');
  // InetAddress: 4 bytes, 16 bytes, or a name (its type column says dns).
  assert.equal(formatOctetString(buf(192, 0, 2, 1), entry('ipAddressAddr')).decoded, '192.0.2.1');
  assert.equal(formatOctetString(buf(192, 0, 2, 1), entry('ipAddressAddr')).value, 'c0 00 02 01');
  assert.equal(formatOctetString(Buffer.from('20010db8000000000000000000000001', 'hex'), entry('ipAddressAddr')).decoded, '2001:db8::1');
  assert.equal(formatOctetString(Buffer.from('time.example'), entry('ipAddressAddr')).value, 'time.example');
  assert.equal(formatOctetString(Buffer.from('07ea0c040a1e2d00', 'hex'), entry('rlAAAUserLoginDate')).decoded, '2026-12-04 10:30:45');
  assert.equal(formatOctetString(Buffer.from('07ea0c040a1e2d052b0100', 'hex'), entry('rlAAAUserLoginDate')).decoded, '2026-12-04 10:30:45.5 +01:00');
  assert.equal(formatOctetString(Buffer.from('ab'), entry('snmpEngineID')).value, '61 62');
  assert.deepEqual(formatOctetString(Buffer.alloc(0), entry('dot1qVlanStaticEgressPorts')), { value: '', display: '(empty)' });
});

test('an object the database does not type is still guessed, as before', () => {
  assert.deepEqual(formatOctetString(Buffer.from('abc'), null), { value: 'abc', display: 'abc' });
  assert.deepEqual(formatOctetString(buf(1, 2), null), { value: '01 02', display: '01 02  (hex)' });
  // A database from before types: a MAC still comes from the syntax's name.
  assert.equal(formatOctetString(buf(1, 2, 3, 4, 5, 6), { syntax: 'MacAddress' }).value, '01:02:03:04:05:06');
});

test('describeVarbind passes what the type decodes on', () => {
  const vb = describeVarbind({ oid: mib.resolveOid('lldpLocSysCapEnabled') + '.0', type: 4, value: buf(0x20, 0) });
  assert.equal(vb.decoded, 'bridge');
  assert.equal(vb.value, '20 00');
  assert.equal(describeVarbind({ oid: '1.3.6.1.2.1.1.5.0', type: 4, value: Buffer.from('sw') }).decoded, undefined);
});

test('a SET sends a MAC or an address typed as text as the bytes its column holds', () => {
  const [mac] = mapSetVarbinds([{ oid: 'dot1dStaticAddress.0.0.94.0.83.1.0', type: 'OctetString', value: '00:00:5e:00:53:01' }]);
  assert.deepEqual(mac.value, buf(0, 0, 0x5e, 0, 0x53, 1));
  const [ip] = mapSetVarbinds([{ oid: 'diffServMFClassifierDstAddr.1', type: 'OctetString', value: '192.0.2.7' }]);
  assert.deepEqual(ip.value, buf(192, 0, 2, 7));
  // Text stays text, hex stays hex, and a string that is not an address is sent as it is.
  assert.equal(mapSetVarbinds([{ oid: 'sysName.0', type: 'OctetString', value: '00:00:5e:00:53:01' }])[0].value, '00:00:5e:00:53:01');
  assert.deepEqual(mapSetVarbinds([{ oid: 'dot1dStaticAddress.1', type: 'OctetString', valueHex: '0102' }])[0].value, buf(1, 2));
  assert.equal(mapSetVarbinds([{ oid: 'dot1dStaticAddress.1', type: 'OctetString', value: 'not a mac' }])[0].value, 'not a mac');
  assert.deepEqual(textToOctets('0000.5e00.5301', 'mac'), buf(0, 0, 0x5e, 0, 0x53, 1));
  assert.deepEqual(textToOctets('fe80::1', 'inet'), Buffer.from('fe800000000000000000000000000001', 'hex'));
  assert.deepEqual(textToOctets('2001:db8:0:0:1::', 'ipv6'), Buffer.from('20010db8000000000001000000000000', 'hex'));
  assert.equal(textToOctets('192.0.2.1', 'ipv6'), null);
  assert.equal(textToOctets('192.0.2.1', 'text'), null);
});

test('the MIB parser follows a type through its conventions to the base type', { skip: spawnSync('python3', ['--version']).status !== 0 && 'no python3' }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mib-'));
  const mibs = path.join(dir, 'mibs');
  fs.mkdirSync(mibs);
  fs.writeFileSync(path.join(mibs, 'TEST-MIB.mib'), [
    'TEST-MIB DEFINITIONS ::= BEGIN',
    'IMPORTS enterprises FROM SNMPv2-SMI;',
    'MacAddress ::= OCTET STRING (SIZE (6))',
    'Hint ::= TEXTUAL-CONVENTION',
    '    DISPLAY-HINT "255a"',
    '    STATUS current',
    '    DESCRIPTION "A name. SYNTAX in prose is not a clause."',
    '    SYNTAX OCTET STRING (SIZE (0..32))',
    'NameOf ::= TEXTUAL-CONVENTION',
    '    STATUS current',
    '    DESCRIPTION "A convention on a convention."',
    '    SYNTAX Hint (SIZE (1..8))',
    'test OBJECT IDENTIFIER ::= { enterprises 99999 }',
    'testMac OBJECT-TYPE',
    '    SYNTAX MacAddress',
    '    MAX-ACCESS read-only',
    '    STATUS current',
    '    DESCRIPTION "A MAC."',
    '    ::= { test 1 }',
    'testName OBJECT-TYPE',
    '    SYNTAX NameOf',
    '    MAX-ACCESS read-write',
    '    STATUS current',
    '    DESCRIPTION "A name."',
    '    ::= { test 2 }',
    'testState OBJECT-TYPE',
    '    SYNTAX INTEGER {',
    '        on(1),',
    '        off(2) }',
    '    MAX-ACCESS read-write',
    '    STATUS current',
    '    DESCRIPTION "On or off."',
    '    ::= { test 3 }',
    'END', ''].join('\n'));
  const r = spawnSync('python3', ['-I', path.join(ROOT, 'tools-parse-mibs.py'), mibs], { cwd: dir, encoding: 'utf8' });
  assert.equal(r.status, 0, r.stderr);
  const map = JSON.parse(fs.readFileSync(path.join(dir, 'oid-map.json'), 'utf8'));
  assert.deepEqual(map.testMac.type, { base: 'OCTET STRING', tc: 'MacAddress', hint: '', size: '6', encoding: 'mac' });
  assert.deepEqual(map.testName.type, { base: 'OCTET STRING', tc: 'NameOf', hint: '255a', size: '1..8', encoding: 'text' });
  assert.equal(map.testState.syntax, 'INTEGER { on(1), off(2) }');
  assert.deepEqual(map.testState.enum, { 1: 'on', 2: 'off' });
  assert.equal(map.testState.type.base, 'INTEGER');
  const out = path.join(dir, 'db.json');
  const c = spawnSync('python3', ['-I', path.join(ROOT, 'tools-compact-oiddb.py'), path.join(dir, 'oid-map.json'), 'test', out], { encoding: 'utf8' });
  assert.equal(c.status, 0, c.stderr);
  const db = JSON.parse(fs.readFileSync(out, 'utf8'));
  const row = db.entries.find((x) => x[0] === 'testState');
  assert.equal(row[3], 'INTEGER');
  assert.deepEqual(db.types[db.entries.find((x) => x[0] === 'testName')[8]], { base: 'OCTET STRING', tc: 'NameOf', hint: '255a', size: '1..8', encoding: 'text' });
  fs.rmSync(dir, { recursive: true, force: true });
});
