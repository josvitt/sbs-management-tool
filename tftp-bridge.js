'use strict';

/**
 * The TFTP server, when the Go server runs it (docs/GO-PILOT.md "Go in
 * front"). One process holds the TFTP port: the Go server's. This module
 * stands in for tftp.js and reaches it over /internal/tftp with the token
 * (SBS_COLLECTOR_URL, SBS_INTERNAL_TOKEN), for the file transfers the Node
 * server still makes. A received file comes back as the response body; a
 * file to offer goes as the request body.
 */

const http = require('http');

function create(base, token) {
  const url = new URL(base);
  const agent = new http.Agent({ keepAlive: true });

  // One call: { status, body (Buffer) }.
  function request(path, body, type) {
    const data = Buffer.isBuffer(body) ? body : Buffer.from(JSON.stringify(body || {}));
    return new Promise((resolve, reject) => {
      const req = http.request({
        host: url.hostname, port: url.port, path: '/internal/tftp/' + path, method: 'POST', agent,
        headers: { 'Content-Type': type || 'application/json', 'Content-Length': data.length, 'X-SBS-Internal': token || '' }
      }, (res) => {
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => resolve({ status: res.statusCode, body: Buffer.concat(chunks) }));
      });
      req.on('error', reject);
      req.end(data);
    });
  }
  const json = (r) => { try { return JSON.parse(r.body.toString('utf8') || '{}'); } catch (e) { return {}; } };
  async function call(path, body) {
    const r = await request(path, body);
    const out = json(r);
    if (r.status !== 200) throw new Error(out.error || ('TFTP ' + path + ': HTTP ' + r.status));
    return out;
  }
  const q = (o) => Object.entries(o).map(([k, v]) => k + '=' + encodeURIComponent(String(v))).join('&');

  async function upload(name, buffer, ttlMs) {
    const r = await request('offer?' + q({ name, ttlMs: ttlMs || 15 * 60000 }), buffer, 'application/octet-stream');
    if (r.status !== 200) throw new Error(json(r).error || 'TFTP offer: HTTP ' + r.status);
  }

  return {
    DEFAULT_PORT: 69,
    async start(port) { return (await call('start', { port: port === 0 ? 0 : (port || undefined) })).port; },
    async expect(name, timeoutMs) {
      const r = await request('expect', { name, timeoutMs: timeoutMs || 60000 });
      if (r.status !== 200) throw new Error(json(r).error || 'TFTP expect: HTTP ' + r.status);
      return r.body;
    },
    forget(name) { call('forget', { name }).catch(() => {}); },
    /** Offer a file; resolves once a client read the whole of it (as tftp.js offer). */
    offer(name, buffer, ttlMs) {
      return upload(name, buffer, ttlMs).then(async () => {
        const r = await request('served?' + q({ name }), {});
        if (r.status !== 200) return new Promise(() => {});   // withdrawn first: never served
        return json(r);
      });
    },
    /** Offer a file; resolves once it can be read (the switch may be told to fetch it). */
    offerReady: upload,
    withdraw(name) { call('withdraw', { name }).catch(() => {}); },
    async wasServed(name) { return (await call('was-served', { name })).served === true; },
    status: () => call('status', {})
  };
}

module.exports = { create };
