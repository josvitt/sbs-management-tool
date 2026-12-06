'use strict';

/**
 * A recorded switch as a real SNMP agent on UDP, for a server written in any
 * language: it answers SNMPv2c GET, GETNEXT, GETBULK and SET from
 * test/fixtures/live/<recording>-agent.json and takes writes the way the
 * switch did (scripts/lib/recorded-switch.js, the same store and hooks the
 * browser tests use).
 *
 *   node scripts/snmp-agent.js [recording] [--port 1161]
 *
 * Any community is accepted. Port + 1 takes HTTP POST /reset with
 * { "varbinds": [[oid, type, value], ...] }: the recording again, with those
 * values on top (a value's bytes as { "$buf": "<hex>" }). The parity cases
 * (test/parity/README.md) say what a server must answer with this switch
 * behind it. GET /sets gives every SET PDU received since the last one,
 * [[oid, type, value], ...] each, so two servers' writes can be compared.
 *
 * The BER here is the small part of SNMP a v2c agent needs (RFC 3416), with
 * no dependency: a message is SEQUENCE { version, community, PDU }.
 */

const dgram = require('dgram');
const http = require('http');
const snmp = require('net-snmp');
const { recordedSwitch } = require('./lib/recorded-switch');

const T = snmp.ObjectType;
const PDU = { get: 0xa0, getNext: 0xa1, response: 0xa2, set: 0xa3, getBulk: 0xa5 };
const ERROR_STATUS = snmp.ErrorStatus;

// ---- BER ----

function lengthBytes(n) {
  if (n < 0x80) return Buffer.from([n]);
  const out = [];
  for (let x = n; x > 0; x = Math.floor(x / 256)) out.unshift(x & 0xff);
  return Buffer.from([0x80 | out.length, ...out]);
}
const tlv = (tag, body) => Buffer.concat([Buffer.from([tag]), lengthBytes(body.length), body]);

function signedBytes(n) {
  let v = BigInt(n);
  const out = [];
  for (;;) {
    const b = Number(v & 0xffn);
    out.unshift(b);
    v >>= 8n;
    if ((v === 0n && !(b & 0x80)) || (v === -1n && (b & 0x80))) break;
  }
  return Buffer.from(out);
}
function unsignedBytes(n) {
  let v = BigInt(n);
  const out = [];
  do { out.unshift(Number(v & 0xffn)); v >>= 8n; } while (v > 0n);
  if (out[0] & 0x80) out.unshift(0);
  return Buffer.from(out);
}
function oidBytes(oid) {
  const arcs = String(oid).replace(/^\./, '').split('.').map(Number);
  const out = [];
  const push = (n) => {
    const b = [n & 0x7f];
    for (n = Math.floor(n / 128); n > 0; n = Math.floor(n / 128)) b.unshift((n & 0x7f) | 0x80);
    out.push(...b);
  };
  push(arcs[0] * 40 + (arcs[1] || 0));
  for (const a of arcs.slice(2)) push(a);
  return Buffer.from(out);
}

function encodeValue(type, value) {
  switch (type) {
    case T.Integer: return tlv(0x02, signedBytes(value));
    case T.OctetString: case T.Opaque:
      return tlv(type, Buffer.isBuffer(value) ? value : Buffer.from(String(value == null ? '' : value), 'latin1'));
    case T.Null: return tlv(0x05, Buffer.alloc(0));
    case T.OID: return tlv(0x06, oidBytes(value));
    case T.IpAddress: return tlv(0x40, Buffer.from(String(value).split('.').map(Number)));
    case T.Counter: case T.Gauge: case T.TimeTicks: return tlv(type, unsignedBytes(value));
    case T.Counter64: {
      const n = Buffer.isBuffer(value) ? BigInt('0x' + (value.toString('hex') || '0')) : BigInt(value);
      return tlv(0x46, unsignedBytes(n));
    }
    case T.NoSuchObject: case T.NoSuchInstance: case T.EndOfMibView: return tlv(type, Buffer.alloc(0));
    default: throw new Error('cannot encode type ' + type);
  }
}

/** One TLV at buf[at]: { tag, body, end }. */
function readTlv(buf, at) {
  const tag = buf[at];
  let len = buf[at + 1], p = at + 2;
  if (len & 0x80) {
    const n = len & 0x7f;
    len = 0;
    for (let i = 0; i < n; i++) len = len * 256 + buf[p + i];
    p += n;
  }
  return { tag, body: buf.subarray(p, p + len), end: p + len };
}
function children(body) {
  const out = [];
  for (let at = 0; at < body.length;) { const t = readTlv(body, at); out.push(t); at = t.end; }
  return out;
}
function readSigned(b) {
  let v = 0n;
  for (const x of b) v = (v << 8n) | BigInt(x);
  if (b.length && (b[0] & 0x80)) v -= 1n << BigInt(8 * b.length);
  return Number(v);
}
const readUnsigned = (b) => { let v = 0n; for (const x of b) v = (v << 8n) | BigInt(x); return v; };
function readOid(b) {
  const arcs = [];
  let n = 0;
  for (const x of b) {
    n = n * 128 + (x & 0x7f);
    if (!(x & 0x80)) { arcs.push(n); n = 0; }
  }
  const first = arcs.shift();
  return [Math.min(2, Math.floor(first / 40)), first - 40 * Math.min(2, Math.floor(first / 40)), ...arcs].join('.');
}
/** A value as net-snmp's client gives it, so the store holds what a real agent's answer decodes to. */
function decodeValue(t) {
  switch (t.tag) {
    case 0x02: return { type: T.Integer, value: readSigned(t.body) };
    case 0x04: return { type: T.OctetString, value: Buffer.from(t.body) };
    case 0x05: return { type: T.Null, value: null };
    case 0x06: return { type: T.OID, value: readOid(t.body) };
    case 0x40: return { type: T.IpAddress, value: Array.from(t.body).join('.') };
    case 0x41: case 0x42: case 0x43: return { type: t.tag, value: Number(readUnsigned(t.body)) };
    case 0x44: return { type: T.Opaque, value: Buffer.from(t.body) };
    case 0x46: return { type: T.Counter64, value: Buffer.from(t.body) };
    default: return { type: t.tag, value: null };
  }
}

function decodeMessage(buf) {
  const [version, community, pdu] = children(readTlv(buf, 0).body);
  const [id, a, b, list] = children(pdu.body);
  const varbinds = children(list.body).map((vb) => {
    const [oid, value] = children(vb.body);
    return Object.assign({ oid: readOid(oid.body) }, decodeValue(value));
  });
  return { version: readSigned(version.body), community: community.body, pduType: pdu.tag,
    requestId: readSigned(id.body), a: readSigned(a.body), b: readSigned(b.body), varbinds };
}

function encodeResponse(req, errorStatus, errorIndex, varbinds) {
  const list = Buffer.concat(varbinds.map((vb) => tlv(0x30, Buffer.concat([tlv(0x06, oidBytes(vb.oid)), encodeValue(vb.type, vb.value)]))));
  const pdu = tlv(PDU.response, Buffer.concat([tlv(0x02, signedBytes(req.requestId)), tlv(0x02, signedBytes(errorStatus)),
    tlv(0x02, signedBytes(errorIndex)), tlv(0x30, list)]));
  return tlv(0x30, Buffer.concat([tlv(0x02, signedBytes(req.version)), tlv(0x04, req.community), pdu]));
}

// ---- the agent ----

function answer(session, req) {
  return new Promise((resolve) => {
    const oids = req.varbinds.map((vb) => vb.oid);
    const ok = (err, vbs) => resolve(err ? null : vbs);
    if (req.pduType === PDU.get) session.get(oids, ok);
    else if (req.pduType === PDU.getNext) session.getNext(oids, ok);
    else if (req.pduType === PDU.getBulk) {
      // GETBULK answers non-repeaters first, then the repeaters row by row.
      session.getBulk(oids, req.a, req.b, (err, out) => {
        if (err) return resolve(null);
        const flat = out.slice(0, req.a);
        const cols = out.slice(req.a);
        const rows = Math.max(0, ...cols.map((c) => c.length));
        for (let r = 0; r < rows; r++) {
          for (const c of cols) flat.push(c[r] || c[c.length - 1]);
        }
        resolve(flat);
      });
    } else if (req.pduType === PDU.set) {
      session.set(req.varbinds, (err) => {
        if (!err) return resolve(req.varbinds);
        // "NotWritable: 1.3.6..." names the error status and, often, the object.
        const m = /^(\w+)(?::\s*(\S+))?/.exec(err.message) || [];
        const status = ERROR_STATUS[m[1]] !== undefined ? ERROR_STATUS[m[1]] : ERROR_STATUS.GenErr;
        const at = req.varbinds.findIndex((vb) => vb.oid === m[2]);
        resolve({ errorStatus: status, errorIndex: at >= 0 ? at + 1 : 1 });
      });
    } else resolve(null);
  });
}

// A SET as the SET log keeps it: [oid, type, value], bytes as { $buf: hex }.
const logValue = (v) => (Buffer.isBuffer(v) ? { $buf: v.toString('hex') } : typeof v === 'bigint' ? { $bigint: String(v) } : v);

function start(name, port) {
  const sw = recordedSwitch(name);
  const session = sw.agent.session();
  const sock = dgram.createSocket('udp4');
  // Every SET PDU received, in order (GET /sets gives them and starts again):
  // how a server's writes are compared with another's (go-pilot-check.js).
  let sets = [];
  sock.on('message', async (msg, from) => {
    let req;
    try { req = decodeMessage(msg); } catch (e) { return; }  // not SNMP: no answer, as a switch
    if (req.pduType === PDU.set) sets.push(req.varbinds.map((vb) => [vb.oid, vb.type, logValue(vb.value)]));
    const out = await answer(session, req);
    let reply;
    if (Array.isArray(out)) reply = encodeResponse(req, 0, 0, out);
    else if (out) reply = encodeResponse(req, out.errorStatus, out.errorIndex, req.varbinds);
    else reply = encodeResponse(req, ERROR_STATUS.GenErr, 1, req.varbinds);
    sock.send(reply, from.port, from.address);
  });
  const control = http.createServer((rq, rs) => {
    if (rq.method === 'GET' && rq.url === '/sets') { rs.end(JSON.stringify({ sets })); sets = []; return; }
    if (rq.method !== 'POST' || rq.url !== '/reset') { rs.statusCode = 404; return rs.end(); }
    let body = '';
    rq.on('data', (c) => { body += c; });
    rq.on('end', () => {
      try { sw.reset((body ? JSON.parse(body) : {}).varbinds); rs.end('{"reset":true}'); } catch (e) { rs.statusCode = 400; rs.end(JSON.stringify({ error: e.message })); }
    });
  });
  return new Promise((resolve) => {
    sock.bind(port, '127.0.0.1', () => control.listen(port + 1, '127.0.0.1', () => resolve({
      port: sock.address().port, close: () => { sock.close(); control.close(); }
    })));
  });
}

module.exports = { start, decodeMessage, encodeResponse, encodeValue, oidBytes, readOid };

if (require.main === module) {
  const args = process.argv.slice(2);
  const at = args.indexOf('--port');
  const port = at >= 0 ? Number(args[at + 1]) : 1161;
  const name = args.find((a, i) => !a.startsWith('--') && args[i - 1] !== '--port') || 'switch-253';
  start(name, port).then((a) => console.log('SNMP agent for the ' + name + ' recording on udp 127.0.0.1:' + a.port + '; reset on http 127.0.0.1:' + (port + 1) + '/reset'));
}
