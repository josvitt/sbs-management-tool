'use strict';

/**
 * The collector, when the Go server runs it (docs/GO-PILOT.md "Go in front").
 *
 * The Go server starts this server behind itself with SBS_COLLECTOR_URL (its
 * own loopback address) and SBS_INTERNAL_TOKEN. There is then one collector,
 * the Go server's, and this module stands in for collector.js: the write hold,
 * a write's read-back, a trap's re-read and the rest reach it over
 * /internal/collector, with the token. The snapshots and the collector's
 * routes are the Go server's, so the calls that read them answer nothing here.
 */

const http = require('http');

function create(base, token, log) {
  const url = new URL(base);
  const agent = new http.Agent({ keepAlive: true });

  function call(name, body) {
    const data = Buffer.from(JSON.stringify(body || {}));
    return new Promise((resolve, reject) => {
      const req = http.request({
        host: url.hostname, port: url.port, path: '/internal/collector/' + name, method: 'POST', agent,
        headers: { 'Content-Type': 'application/json', 'Content-Length': data.length, 'X-SBS-Internal': token || '' }
      }, (res) => {
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => {
          const text = Buffer.concat(chunks).toString('utf8');
          if (res.statusCode !== 200) return reject(new Error('collector ' + name + ': HTTP ' + res.statusCode));
          try { resolve(text ? JSON.parse(text) : {}); } catch (e) { reject(e); }
        });
      });
      req.on('error', reject);
      req.end(data);
    });
  }

  // A call nobody waits on: a failure is logged, never thrown.
  const send = (name, body) => {
    call(name, body).catch((e) => { log && log.warn('collector', 'The Go collector did not answer', { call: name, message: e.message }); });
  };

  async function refresh(host, parts) {
    if (!host || !parts) return null;
    const r = await call('refresh', { host, parts });
    return r ? r.result || null : null;
  }

  return {
    start() {},
    stop() {},
    reload: () => send('reload', {}),
    nudge: async () => null,
    snapshotByHost: () => null,
    status: () => [],
    flagConfigChange: (host) => { if (host) send('flag-config', { host }); },
    flagSettingsChange: (host) => { if (host) send('flag-settings', { host }); },
    afterWrite(host, varbinds) {
      if (!host) return;
      const oids = Array.isArray(varbinds) ? varbinds.map((vb) => vb && vb.oid).filter(Boolean).map(String) : [];
      send('after-write', { host, oids });
    },
    refresh,
    refreshModules: (host, keys) => refresh(host, { modules: keys || [] }),
    async holdForWrite(host) {
      if (host) await call('hold', { host });
    },
    writeStarted(host) {
      if (!host) return () => {};
      const started = call('write-started', { host }).catch((e) => {
        log && log.warn('collector', 'The Go collector did not take the write hold', { host, message: e.message });
        return null;
      });
      let ended = false;
      return function end() {
        if (ended) return;
        ended = true;
        started.then((r) => { if (r && r.id) send('write-ended', { id: r.id }); });
      };
    }
  };
}

module.exports = { create };
