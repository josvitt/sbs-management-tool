'use strict';

/**
 * The HTTP API contract (api/openapi.json): what every route takes and
 * answers, written down as data, so that any server (this one, or one
 * written in another language later) can be checked against the same file.
 *
 *   node scripts/api-contract.js routes
 *       Print every route the app registers (routes/index.js), as JSON:
 *       [{ method, path, writesSwitch }]. Run in a child process by the
 *       contract test, since loading the routes starts the trap receiver.
 *
 *   node scripts/api-contract.js draft <samples.jsonl> ...
 *       Redraft api/openapi.json: an operation for every route (and none for
 *       a route that is gone), and for each route seen answering in the
 *       samples a schema for its request and its answer that every sample
 *       fits, plus one example request the contract test replays (with its
 *       setup from api/examples.json when it needs one). Samples come
 *       from scripts/api-samples.js (npm run api:samples). An operation
 *       marked "x-hand-written": true is kept as it is.

 *   node scripts/api-contract.js check <samples.jsonl> ...
 *       Check every sample against the contract; exit 1 on the first
 *       answers that break it, listing them.
 *
 * What a drafted schema promises: each answer's JSON types, and the keys an
 * object always had in the samples (required). It never forbids an extra
 * key, so adding a field to an answer is not a contract change; removing or
 * retyping one is. An object keyed by data (switch addresses, port numbers,
 * OIDs) is drafted as a map (additionalProperties), not as fixed keys.
 */

const fs = require('fs');
const path = require('path');

const ROOT = path.join(__dirname, '..');
const SPEC = path.join(ROOT, 'api', 'openapi.json');
const EXAMPLES = path.join(ROOT, 'api', 'examples.json');

// ---- the routes ----

function listRoutes() {
  // Loading the routes starts the trap receiver: on a port of its own here.
  process.env.TRAP_PORT = process.env.TRAP_PORT || String(20000 + (process.pid % 20000));
  const express = require('express');
  const app = express();
  const stub = { on() {}, clients: new Set() };
  require(path.join(ROOT, 'routes'))(app, { updater: { status() { return {}; } }, wss: stub });
  const out = [];
  for (const layer of app._router.stack) {
    if (!layer.route) continue;
    const writesSwitch = layer.route.stack.some((l) => l.name === 'holdWrites');
    for (const m of Object.keys(layer.route.methods)) out.push({ method: m.toUpperCase(), path: layer.route.path, writesSwitch });
  }
  return out;
}

/** listRoutes() in a child process, which exits once it has answered. */
function routesInChild() {
  const out = require('child_process').execFileSync(process.execPath, [__filename, 'routes'], { encoding: 'utf8', timeout: 60000 });
  const line = out.split('\n').find((l) => l.startsWith('ROUTES '));
  if (!line) throw new Error('scripts/api-contract.js routes printed no route list');
  return JSON.parse(line.slice('ROUTES '.length));
}

/** /api/layout/:host -> /api/layout/{host} */
const openApiPath = (p) => p.replace(/:([A-Za-z0-9_]+)/g, '{$1}');
const operationId = (method, p) => method.toLowerCase() + p.replace(/[^A-Za-z0-9]+/g, '_').replace(/_$/, '');

// ---- drafting a schema from samples ----

const MAP_KEY = /^(\d+(\.\d+)*|[0-9a-f]{0,4}(:[0-9a-f]{0,4}){2,7}|\d+\.\d+\.\d+\.\d+(:\d+)?)$/i;
const MAP_MIN_KEYS = 40;

function typeOf(v) {
  if (v === null) return 'null';
  if (Array.isArray(v)) return 'array';
  if (typeof v === 'number') return Number.isInteger(v) ? 'integer' : 'number';
  return typeof v;   // string, boolean, object
}

/** A schema for one value. */
function infer(v) {
  const t = typeOf(v);
  if (t === 'array') {
    // An empty list says nothing about its items: no `items` (any), which a
    // later sample with items narrows.
    const items = v.reduce((s, x) => merge(s, infer(x)), null);
    return items ? { type: 'array', items } : { type: 'array' };
  }
  if (t === 'object') {
    const keys = Object.keys(v);
    if (keys.length && (keys.length >= MAP_MIN_KEYS || keys.every((k) => MAP_KEY.test(k)))) {
      return { type: 'object', additionalProperties: keys.reduce((s, k) => merge(s, infer(v[k])), null) };
    }
    const properties = {};
    for (const k of keys) properties[k] = infer(v[k]);
    return { type: 'object', properties, required: keys.slice() };
  }
  return { type: t };
}

const types = (s) => (Array.isArray(s.type) ? s.type : s.type ? [s.type] : []);

/** The narrowest schema both a and b fit (null stands for "no sample yet"). */
function merge(a, b) {
  if (!a) return b;
  if (!b) return a;
  if (!a.type || !b.type) return {};   // already "anything"
  let t = [...new Set([...types(a), ...types(b)])];
  if (t.includes('number') && t.includes('integer')) t = t.filter((x) => x !== 'integer');
  const out = { type: t.length === 1 ? t[0] : t.sort() };
  if (t.includes('array')) {
    const items = merge(a.items || null, b.items || null);
    if (items) out.items = items;
  }
  if (t.includes('object')) {
    const am = a.additionalProperties && typeof a.additionalProperties === 'object';
    const bm = b.additionalProperties && typeof b.additionalProperties === 'object';
    const aObj = types(a).includes('object');
    const bObj = types(b).includes('object');
    if ((am || !aObj) && (bm || !bObj)) {
      out.additionalProperties = merge(am ? a.additionalProperties : null, bm ? b.additionalProperties : null) || {};
    } else if (am || bm) {
      // A map in one sample and fixed keys in another: the keys were data.
      const vals = [am ? a.additionalProperties : null, bm ? b.additionalProperties : null,
        ...Object.values((!am && a.properties) || {}), ...Object.values((!bm && b.properties) || {})];
      out.additionalProperties = vals.reduce((s, x) => merge(s, x), null) || {};
    } else {
      const pa = (aObj && a.properties) || {};
      const pb = (bObj && b.properties) || {};
      const props = {};
      for (const k of new Set([...Object.keys(pa), ...Object.keys(pb)])) props[k] = merge(pa[k] || null, pb[k] || null);
      // Required only where both had the object and both always had the key.
      const ra = aObj ? (a.required || []) : null;
      const rb = bObj ? (b.required || []) : null;
      const req = ra && rb ? ra.filter((k) => rb.includes(k)) : (ra || rb || []);
      // Too many keys for fixed ones: they were data after all.
      if (Object.keys(props).length >= MAP_MIN_KEYS) {
        out.additionalProperties = Object.values(props).reduce((s, x) => merge(s, x), null) || {};
      } else {
        out.properties = props;
        if (req.length) out.required = req.sort();
      }
    }
  }
  return out;
}

/** Keys sorted, so a redraft gives a small diff. */
function sortKeys(v) {
  if (Array.isArray(v)) return v.map(sortKeys);
  if (!v || typeof v !== 'object') return v;
  const o = {};
  for (const k of Object.keys(v).sort()) o[k] = sortKeys(v[k]);
  return o;
}

// ---- the spec ----

function blankSpec() {
  return {
    openapi: '3.1.0',
    info: {
      title: 'SBS Management Tool HTTP API',
      version: require(path.join(ROOT, 'package.json')).version,
      description: 'The browser UI\'s API. Drafted from real answers by scripts/api-contract.js and checked by test/api-contract.test.js. See api/README.md.'
    },
    components: {
      schemas: {
        Error: { type: 'object', required: ['error'], properties: { error: { type: 'string' } } },
        Target: {
          type: 'object', required: ['host'],
          description: 'The switch a request is for. A saved switch is named by its address (and ref); its secrets are filled in from the vault on the server, so the browser never sends them.',
          properties: { host: { type: 'string' }, port: { type: 'integer' }, ref: { type: 'string' } }
        }
      },
      responses: {
        Error: { description: 'Refused (4xx: the request is wrong) or failed (5xx: the switch or the app could not do it).', content: { 'application/json': { schema: { $ref: '#/components/schemas/Error' } } } }
      }
    },
    paths: {}
  };
}

function readSamples(files) {
  const out = [];
  for (const f of files) {
    for (const line of fs.readFileSync(f, 'utf8').split('\n')) if (line.trim()) out.push(JSON.parse(line));
  }
  return out;
}

/**
 * A field every sample had as null says nothing about its type: the update
 * status's checkedAt is null until the first check, then a time. Its schema
 * is left open ({}) rather than "always null", which the first real value
 * would break. It stays in `required` when every sample had it.
 */
function loosenNullOnly(schema) {
  if (!schema || typeof schema !== 'object') return schema;
  if (schema.type === 'null') return { description: 'Only seen as null in the samples, so its type is not described yet.' };
  for (const k of ['items', 'additionalProperties']) {
    if (schema[k] && typeof schema[k] === 'object') schema[k] = loosenNullOnly(schema[k]);
  }
  if (schema.properties) for (const k of Object.keys(schema.properties)) schema.properties[k] = loosenNullOnly(schema.properties[k]);
  return schema;
}

function requestSchema(samples) {
  const s = samples.reduce((acc, x) => merge(acc, infer(x)), null);
  if (s && s.properties && s.properties.target) {
    s.properties.target = { $ref: '#/components/schemas/Target' };
  }
  return s;
}

/**
 * An example's setup from api/examples.json: `varbinds` the switch holds on
 * top of the recording, and `before`, requests to make first, each named by
 * route ("POST /api/x") and sent with that route's own example body (from
 * api/examples.json, else from a sample); `capture` copies fields of its
 * answer into the example's body.
 */
// The recorded switch, as the page names it.
const SAMPLE_TARGET = { host: '192.0.2.10' };

function exampleSetup(setup, examples, samples) {
  if (!setup) return {};
  const out = {};
  if (setup.varbinds) out.varbinds = setup.varbinds;
  if (setup.before) {
    out.before = setup.before.map((b) => {
      const [method, route] = b.route.split(' ');
      const own = examples[b.route] && examples[b.route].body;
      const s = samples.find((x) => x.method === method && x.route === route.replace(/\{([^}]+)\}/g, ':$1') && x.status >= 200 && x.status < 300);
      if (!own && !s) throw new Error('api/examples.json: no example or sample of ' + b.route + ' to make first');
      const body = own ? Object.assign({ target: SAMPLE_TARGET }, own) : s.request || null;
      const url = own ? examples[b.route].url || route : s.url;
      return Object.assign({ method, url, body }, b.capture ? { capture: b.capture } : {});
    });
  }
  return out;
}

function draft(files) {
  const routes = routesInChild();
  const old = fs.existsSync(SPEC) ? JSON.parse(fs.readFileSync(SPEC, 'utf8')) : blankSpec();
  const spec = blankSpec();
  spec.info.version = require(path.join(ROOT, 'package.json')).version;
  const samples = readSamples(files);
  const examples = JSON.parse(fs.readFileSync(EXAMPLES, 'utf8'));
  const byOp = new Map();
  for (const s of samples) {
    const k = s.method + ' ' + s.route;
    if (!byOp.has(k)) byOp.set(k, []);
    byOp.get(k).push(s);
  }
  for (const r of routes) {
    const p = openApiPath(r.path);
    const m = r.method.toLowerCase();
    const prev = old.paths && old.paths[p] && old.paths[p][m];
    if (prev && prev['x-hand-written']) {
      (spec.paths[p] = spec.paths[p] || {})[m] = prev;
      continue;
    }
    const seen = byOp.get(r.method + ' ' + r.path) || [];
    const ok = seen.filter((s) => s.status >= 200 && s.status < 300);
    const op = {
      operationId: operationId(r.method, r.path),
      'x-writes-switch': r.writesSwitch || !!(prev && prev['x-writes-switch'])
    };
    const params = [...r.path.matchAll(/:([A-Za-z0-9_]+)/g)].map((x) => ({ name: x[1], in: 'path', required: true, schema: { type: 'string' } }));
    if (params.length) op.parameters = params;
    const reqs = seen.map((s) => s.request).filter((x) => x && typeof x === 'object');
    const reqSchema = reqs.length ? requestSchema(reqs) : null;
    if (reqSchema) op.requestBody = { content: { 'application/json': { schema: reqSchema } } };
    const okSchema = loosenNullOnly(ok.reduce((acc, s) => merge(acc, infer(s.body)), null));
    op.responses = {
      200: okSchema
        ? { description: 'OK', content: { 'application/json': { schema: okSchema } } }
        : { description: 'OK (not yet seen in a sample: the answer is not described)' },
      default: { $ref: '#/components/responses/Error' }
    };
    op['x-verified'] = !!okSchema;
    // The request the contract test replays against the recorded switch,
    // with its setup when it needs one (api/examples.json).
    const ex = ok.find((s) => !s.url.includes('stream')) || null;
    if (ex) {
      op['x-example'] = Object.assign({ url: ex.url, body: ex.request || null, status: ex.status },
        exampleSetup(examples[r.method + ' ' + p], examples, samples));
    }
    (spec.paths[p] = spec.paths[p] || {})[m] = op;
  }
  fs.mkdirSync(path.dirname(SPEC), { recursive: true });
  fs.writeFileSync(SPEC, JSON.stringify(sortKeys(spec), null, 1) + '\n');
  const ops = Object.values(spec.paths).flatMap((x) => Object.values(x));
  console.log('api/openapi.json: ' + ops.length + ' operations, ' + ops.filter((o) => o['x-verified']).length + ' with a described answer');
}

// ---- checking ----

function validatorFor(spec) {
  const Ajv2020 = require('ajv/dist/2020');
  const ajv = new Ajv2020({ strict: false, allErrors: false });
  ajv.addSchema({ $id: 'spec', components: spec.components }, 'spec');
  const cache = new Map();
  const fix = (s) => JSON.parse(JSON.stringify(s).replace(/"#\/components\//g, '"spec#/components/'));
  return function validate(method, route, status, body) {
    const op = spec.paths[openApiPath(route)] && spec.paths[openApiPath(route)][method.toLowerCase()];
    if (!op) return 'not in the contract';
    const ok = status >= 200 && status < 300;
    const res = ok ? op.responses['200'] : op.responses.default;
    const schema = res && (res.$ref ? spec.components.responses.Error : res).content;
    if (!schema) return null;   // an answer the contract does not describe yet
    const key = method + ' ' + route + ' ' + ok;
    if (!cache.has(key)) cache.set(key, ajv.compile(fix(schema['application/json'].schema)));
    const v = cache.get(key);
    if (v(body)) return null;
    return v.errors.slice(0, 3).map((e) => (e.instancePath || '(answer)') + ' ' + e.message).join('; ');
  };
}

function check(files) {
  const spec = JSON.parse(fs.readFileSync(SPEC, 'utf8'));
  const validate = validatorFor(spec);
  const bad = [];
  for (const s of readSamples(files)) {
    const err = validate(s.method, s.route, s.status, s.body);
    if (err) bad.push(s.method + ' ' + s.route + ' (' + s.status + '): ' + err);
  }
  if (bad.length) {
    console.error([...new Set(bad)].slice(0, 50).join('\n'));
    process.exit(1);
  }
  console.log('Every sample fits api/openapi.json');
}

module.exports = { listRoutes, routesInChild, infer, merge, loosenNullOnly, openApiPath, validatorFor, SPEC };

if (require.main === module) {
  const [cmd, ...rest] = process.argv.slice(2);
  // One marked line: the logger writes to stdout too.
  if (cmd === 'routes') { console.log('ROUTES ' + JSON.stringify(listRoutes())); process.exit(0); }
  else if (cmd === 'draft') draft(rest);
  else if (cmd === 'check') check(rest);
  else { console.error('usage: api-contract.js routes | draft <samples.jsonl>... | check <samples.jsonl>...'); process.exit(2); }
}
