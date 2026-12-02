'use strict';

/**
 * The Express app and the middleware every request passes through, in
 * order: the request guard, security headers, JSON parsing, filling in saved
 * credentials, compression, static files, request
 * logging, and the client log sink.
 */

const express = require('express');
const fs = require('fs');
const path = require('path');
const zlib = require('zlib');
const crypto = require('crypto');
const log = require('./logger');
const guard = require('./request-guard');
const securityHeaders = require('./security-headers');
const vault = require('./vault');
const credentials = require('./credentials');

const app = express();
// First, before any asset or route: refuse cross-site and DNS-rebinding
// requests (see request-guard.js). LAN access is unaffected.
app.use(guard.middleware(log));
// Then the browser security headers, on every response (security-headers.js).
app.use(securityHeaders.middleware());
app.use(express.json());
// A request naming a saved switch arrives without its secrets (the browser is
// never given them); fill them in from the vault before any route sees the
// target. One place, so every SNMP route inherits it (credentials.js).
app.use((req, res, next) => {
  const b = req.body;
  if (b && typeof b === 'object' && b.target && typeof b.target === 'object') {
    const state = vault.load();
    try {
      b.target = credentials.resolveTarget(b.target, state && !state.unreadable ? state : null);
    } catch (e) {
      // A saved secret is never sent to another address (credentials.js).
      return res.status(400).json({ error: e.message });
    }
  }
  next();
});
/**
 * Compress static assets. The MIB database alone is 2 MB of JSON fetched
 * on every page load and gzips to about 315 KB, so this is the single
 * biggest saving available. The files never change while the server runs,
 * so each compressed body is built once and reused.
 *
 * Brotli where the browser takes it (every current browser does): about a
 * fifth smaller than gzip on app.js (293 KB -> 230 KB) and the MIB database.
 * Its best setting takes a second or more on the big files, so the first
 * request for a file is answered with gzip at once while the Brotli body is
 * built in the background (zlib's thread pool, not the event loop); later
 * requests get Brotli.
 */
const assetCache = new Map();   // filePath -> { type, etag, gzip, br, brBuilding }
const BROTLI_OPTS = { params: { [zlib.constants.BROTLI_PARAM_QUALITY]: 11 } };
app.use((req, res, next) => {
  if (!/\.(json|js|css|html|svg|map)$/i.test(req.path)) return next();
  const accepts = req.headers['accept-encoding'] || '';
  const takesBr = /\bbr\b/.test(accepts);
  const takesGzip = /\bgzip\b/.test(accepts);
  if (!takesBr && !takesGzip) return next();

  const filePath = path.join(__dirname, 'public', path.normalize(req.path).replace(/^([.][.][/\\])+/, ''));
  if (!filePath.startsWith(path.join(__dirname, 'public'))) return next();   // no path escapes

  /**
   * Serve from the cache with a validator. Without one the browser
   * re-downloads every asset on every reload -- 315 KB of compressed MIB
   * database each time, for a file that has not changed. With it the
   * second load is a handful of 304s.
   */
  const serve = (entry) => {
    const useBr = !!(takesBr && entry.br);
    // Brotli not ready yet, and the browser does not take gzip: plain file.
    if (!useBr && !takesGzip) return next();
    // Each encoding has its own validator, so a browser holding the gzip
    // copy is sent the Brotli one once it exists instead of a 304.
    const etag = useBr ? entry.etag.replace(/"$/, '-br"') : entry.etag;
    res.set({
      'Content-Encoding': useBr ? 'br' : 'gzip',
      'Content-Type': entry.type,
      Vary: 'Accept-Encoding',
      ETag: etag,
      // Must-revalidate rather than a long max-age: these files change
      // when the app is updated, and a stale UI is worse than a request.
      'Cache-Control': 'no-cache'
    });
    if (req.headers['if-none-match'] === etag) return res.status(304).end();
    return res.end(useBr ? entry.br : entry.gzip);
  };
  const buildBrotli = (entry, raw) => {
    if (entry.br || entry.brBuilding) return;
    entry.brBuilding = true;
    zlib.brotliCompress(raw, BROTLI_OPTS, (err, body) => {
      entry.brBuilding = false;
      if (err) { log.warn('http', 'Brotli compression failed; serving gzip', { path: req.path, message: err.message }); return; }
      entry.br = body;
    });
  };

  const cached = assetCache.get(filePath);
  if (cached) return serve(cached);

  fs.readFile(filePath, (err, raw) => {
    if (err) return next();                        // not ours; let express.static answer
    zlib.gzip(raw, { level: 6 }, (gzErr, gzip) => {
      if (gzErr) return next();
      const type = express.static.mime.lookup(filePath) || 'application/octet-stream';
      const entry = assetCache.get(filePath) || {
        gzip, type, br: null, brBuilding: false,
        etag: '"' + crypto.createHash('sha1').update(raw).digest('base64').slice(0, 22) + '"'
      };
      assetCache.set(filePath, entry);
      log.info('http', 'Compressed asset', {
        path: req.path, from: raw.length, to: gzip.length,
        saved: Math.round(100 - (100 * gzip.length) / raw.length) + '%'
      });
      buildBrotli(entry, raw);
      serve(entry);
    });
  });
});

/**
 * Compress API responses too. A health collection from a switch with a
 * full forwarding database is a few hundred KB of highly repetitive JSON,
 * and it is re-fetched on every auto-refresh.
 */
app.use((req, res, next) => {
  const wantsGzip = /\bgzip\b/.test(req.headers['accept-encoding'] || '');
  if (!wantsGzip) return next();
  const original = res.json.bind(res);
  res.json = (body) => {
    let text;
    try { text = JSON.stringify(body); } catch (e) { return original(body); }
    if (text.length < 8192) return original(body);      // not worth the CPU
    zlib.gzip(text, { level: 6 }, (err, buf) => {
      if (err) return original(body);
      res.set({ 'Content-Type': 'application/json; charset=utf-8',
                'Content-Encoding': 'gzip', 'Vary': 'Accept-Encoding' });
      res.end(buf);
    });
    return res;
  };
  next();
});

app.use(express.static(path.join(__dirname, 'public')));

// Basic request logging.
app.use((req, res, next) => {
  log.info('http', `${req.method} ${req.url}`, { ip: req.ip });
  next();
});

// Frontend errors get POSTed here so they land in the same log file
// as backend events -- one place to look when something breaks.
app.post('/api/log', (req, res) => {
  const { level, message, meta } = req.body || {};
  const lvl = ['info', 'warn', 'error'].includes(level) ? level : 'error';
  log[lvl]('client', message || '(no message)', meta);
  res.status(204).end();
});

module.exports = app;
