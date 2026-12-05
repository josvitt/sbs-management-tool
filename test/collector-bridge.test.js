'use strict';

// The collector behind the Go server (collector-bridge.js): every call that
// reaches the Go collector, with the token, in the shape api/hybrid.go reads.

const test = require('node:test');
const assert = require('node:assert');
const http = require('http');
const bridge = require('../collector-bridge');

function fakeGo(answer) {
  const calls = [];
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (d) => { body += d; });
    req.on('end', () => {
      const call = { path: req.url, token: req.headers['x-sbs-internal'], body: body ? JSON.parse(body) : null };
      calls.push(call);
      const [status, out] = answer(call);
      res.writeHead(status, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(out));
    });
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve({ server, calls, url: 'http://127.0.0.1:' + server.address().port })));
}

const settle = () => new Promise((r) => setTimeout(r, 100));

test('the write hold, its end and the read-back reach the Go collector with the token', async () => {
  const go = await fakeGo((c) => [200, c.path.endsWith('/write-started') ? { id: '7' } : { ok: true }]);
  try {
    const c = bridge.create(go.url, 'tok');
    await c.holdForWrite('192.0.2.1');
    const end = c.writeStarted('192.0.2.1');
    end(); end();
    c.afterWrite('192.0.2.1', [{ oid: '1.3.6.1.2.1.1.6.0', value: 'x' }, { oid: '1.3.6.1.2.1.1.4.0' }, {}]);
    c.flagConfigChange('192.0.2.1');
    c.flagSettingsChange('192.0.2.1');
    c.reload();
    await settle();
    assert.deepStrictEqual(go.calls.map((x) => x.path.replace('/internal/collector/', '')).sort(),
      ['after-write', 'flag-config', 'flag-settings', 'hold', 'reload', 'write-ended', 'write-started']);
    assert.ok(go.calls.every((x) => x.token === 'tok'));
    const by = (p) => go.calls.filter((x) => x.path === '/internal/collector/' + p);
    assert.strictEqual(by('write-ended').length, 1, 'end() twice ends the write once');
    assert.deepStrictEqual(by('write-ended')[0].body, { id: '7' });
    assert.deepStrictEqual(by('after-write')[0].body, { host: '192.0.2.1', oids: ['1.3.6.1.2.1.1.6.0', '1.3.6.1.2.1.1.4.0'] });
    assert.deepStrictEqual(by('hold')[0].body, { host: '192.0.2.1' });
  } finally { go.server.close(); }
});

test('a refresh returns the Go collector\'s result', async () => {
  const go = await fakeGo((c) => [200, { result: { host: c.body.host, parts: c.body.parts } }]);
  try {
    const c = bridge.create(go.url, 'tok');
    assert.deepStrictEqual(await c.refresh('192.0.2.1', { tables: ['vlans'] }), { host: '192.0.2.1', parts: { tables: ['vlans'] } });
    assert.deepStrictEqual(await c.refreshModules('192.0.2.1', ['system']), { host: '192.0.2.1', parts: { modules: ['system'] } });
    assert.strictEqual(await c.refresh('', { full: true }), null);
  } finally { go.server.close(); }
});

test('a refused call is an error for a refresh, and only a log line otherwise', async () => {
  const go = await fakeGo(() => [404, { error: 'Not found.' }]);
  const warned = [];
  try {
    const c = bridge.create(go.url, 'wrong', { warn: (cat, msg) => warned.push(msg) });
    await assert.rejects(c.refresh('192.0.2.1', { full: true }), /HTTP 404/);
    await assert.rejects(c.holdForWrite('192.0.2.1'), /HTTP 404/);
    const end = c.writeStarted('192.0.2.1');
    end();
    c.reload();
    await settle();
    assert.ok(warned.length >= 2, 'logged: ' + warned.join('; '));
    assert.strictEqual(go.calls.filter((x) => x.path.endsWith('/write-ended')).length, 0, 'no end for a write the Go server did not take');
  } finally { go.server.close(); }
});

test('the snapshots are the Go server\'s', () => {
  const c = bridge.create('http://127.0.0.1:1', 'tok');
  assert.strictEqual(c.snapshotByHost('192.0.2.1'), null);
  assert.deepStrictEqual(c.status(), []);
});
