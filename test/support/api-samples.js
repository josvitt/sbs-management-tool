'use strict';

/**
 * Express middleware that keeps every /api answer the app gives, for the API
 * contract (api/openapi.json): one JSON line per answer in `file`, with the
 * route's own path (its pattern, e.g. /api/layout/:host), the method, the
 * URL asked for, the request body, the status and the answer.
 * test/e2e/support/serve-go.js adds it when SBS_API_SAMPLES names a file;
 * `node scripts/api-contract.js draft <file>` drafts the contract's schemas
 * and examples from the lines.
 *
 * Only JSON answers are kept (res.json); streams and files are not. Secrets
 * in a request (a target's, filled in from the vault before any route sees
 * it) never reach the file. A target's are left out: the server filled them
 * in from the vault, and the page never sends them. Any other field whose
 * name says it is a secret (a new user's password, a RADIUS or TACACS+
 * shared `key`) is replaced by <redacted>: the field stays, so the contract
 * still says the request has it, and the contract test sends a lab password
 * in its place. A `key` that is an SSH public key is kept: it is public.
 */

const fs = require('fs');

const SECRET = /community|pass|secret|token|authkey|privkey/i;
const REDACTED = '<redacted>';
const SSH_PUBLIC = /^(ssh-(rsa|dss|ed25519)|ecdsa-sha2-\S+) [A-Za-z0-9+/]+=*/;
function scrub(v, inTarget) {
  if (Array.isArray(v)) return v.map((x) => scrub(x, inTarget));
  if (!v || typeof v !== 'object') return v;
  const o = {};
  for (const [k, x] of Object.entries(v)) {
    const secret = SECRET.test(k) || (/^key$/i.test(k) && !(typeof x === 'string' && SSH_PUBLIC.test(x)));
    // A target's secrets were filled in on the server (the page never sends
    // them): they go. Any other secret is a field the page does send.
    if (secret && inTarget) continue;
    o[k] = secret && typeof x === 'string' ? REDACTED : scrub(x, inTarget || k === 'target');
  }
  return o;
}

module.exports = function apiSamples(file) {
  return (req, res, next) => {
    if (!req.path.startsWith('/api/')) return next();
    const request = req.body && typeof req.body === 'object' && Object.keys(req.body).length
      ? scrub(JSON.parse(JSON.stringify(req.body))) : undefined;
    const json = res.json.bind(res);
    res.json = (body) => {
      try {
        const route = req.route ? req.baseUrl + req.route.path : null;
        if (route) {
          fs.appendFileSync(file, JSON.stringify({ method: req.method, route, url: req.originalUrl, request, status: res.statusCode, body }) + '\n');
        }
      } catch (e) { /* a sample is never worth failing the request */ }
      return json(body);
    };
    next();
  };
};

module.exports.scrub = scrub;
module.exports.REDACTED = REDACTED;
