'use strict';

/**
 * A recorded switch that takes writes the way .253 does: the recording
 * (test/fixtures/live/<name>-agent.json) as a writable agent, with the
 * hooks that stand in for what the switch decides itself after a SET.
 * The browser tests' app (test/e2e/support/serve-go.js) and the SNMP agent
 * for a server in any language (scripts/snmp-agent.js) both use it, so
 * both answer the same.
 *
 *   const sw = recordedSwitch('switch-253');
 *   sw.agent           the recordedAgent (scripts/lib/snmp-recording.js)
 *   sw.reset(varbinds) the recording again, with varbinds put on top
 */

const fs = require('fs');
const path = require('path');
const { recordedAgent, dec } = require('./snmp-recording');

const SRC = path.join(__dirname, '..', '..');

// The switch's own answer to a save of running to startup: a copy row of
// running (2) to startup (3) set going marks the configuration saved, and
// the row finished (5). (config-fetch.js copyConfig reads both.)
const COPY = '1.3.6.1.4.1.9.6.1.101.87.2.1';
const SAVED = '1.3.6.1.4.1.9.6.1.101.1.13.0';
// The recording sends no files: a copy to or from TFTP (3) is refused at
// once, as a switch that cannot reach this machine would fail it, rather
// than left for the app's 90-second wait.
function refuse(vbs) {
  const tftp = vbs.some((vb) => /^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.87\.2\.1\.(3|8)\.\d+$/.test(vb.oid) && vb.value === 3);
  return tftp ? 'InconsistentValue: the recorded switch sends no files over TFTP' : null;
}
// DHCP relay on a VLAN, as .253 did it: setting a VLAN's bit in the relay
// list makes the VLAN interface's relay row (ifIndex 100000 + VLAN - 1), and
// destroying that row clears the bit (switch-dhcp.js).
const RELAY_IF = '1.3.6.1.4.1.9.6.1.101.38.28.1';
const RELAY_LIST = '1.3.6.1.4.1.9.6.1.101.38.29.1';
function relayAfterSet(vb, agent) {
  const list = vb.oid.match(/^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.38\.29\.1\.([3-6])\.1$/);
  if (list && Buffer.isBuffer(vb.value)) {
    const part = Number(list[1]) - 3;
    for (let i = 0; i < vb.value.length; i++) for (let b = 0; b < 8; b++) {
      if (vb.value[i] & (0x80 >> b)) agent.put(RELAY_IF + '.3.' + (100000 + part * 1024 + i * 8 + b), 2, 1);
    }
  }
  const row = vb.oid.match(/^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.38\.28\.1\.3\.(\d+)$/);
  if (row && vb.value === 6) {
    const off = Number(row[1]) - 100000;
    const oid = RELAY_LIST + '.' + (3 + Math.floor(off / 1024)) + '.1';
    const cur = agent.get(oid);
    if (cur && Buffer.isBuffer(cur.value)) {
      const buf = Buffer.from(cur.value);
      buf[Math.floor((off % 1024) / 8)] &= ~(0x80 >> (off % 8));
      agent.put(oid, 4, buf);
    }
  }
}
// SSH user keys (switch-access.js): the switch lists a fingerprint for a
// user once the user's key fragments, joined, are a key it can read. The
// fingerprint table is made again from the fragments after every SET there.
const SSH_KEYS = '1.3.6.1.4.1.9.6.1.101.78.2.3.1';
const SSH_PRINTS = '1.3.6.1.4.1.9.6.1.101.78.2.5.1';
// As .253 did on 3 Dec 2026: Ed25519 reported as ec (3), the hex form "MD5:aa:bb:...".
const KEY_ALGORITHM = { 'ssh-rsa': 1, 'ssh-dss': 2, 'ssh-ed25519': 3 };
function sshKeysAfterSet(vbs, agent) {
  if (!vbs.some((vb) => vb.oid.startsWith(SSH_KEYS + '.'))) return;
  const all = agent.varbinds().map(([oid]) => oid);
  for (const oid of all) if (oid.startsWith(SSH_PRINTS + '.')) agent.remove(oid);
  const users = {};
  for (const oid of all) {
    if (!oid.startsWith(SSH_KEYS + '.3.')) continue;
    const a = oid.slice(SSH_KEYS.length + 3).split('.').map(Number);
    const ix = a.slice(0, 1 + a[0]).join('.');
    (users[ix] = users[ix] || []).push([a[1 + a[0]], String(agent.get(oid).value)]);
  }
  for (const [ix, list] of Object.entries(users)) {
    const m = /^(\S+) ([A-Za-z0-9+/]+=*)$/.exec(list.sort((x, y) => x[0] - y[0]).map((x) => x[1]).join(''));
    if (!m || !(m[1] in KEY_ALGORITHM)) continue;
    const md5 = require('crypto').createHash('md5').update(Buffer.from(m[2], 'base64')).digest('hex').match(/../g).join(':');
    agent.put(SSH_PRINTS + '.2.' + ix + '.0', 2, KEY_ALGORITHM[m[1]]);
    agent.put(SSH_PRINTS + '.4.' + ix + '.0', 4, Buffer.from('MD5:' + md5));
  }
}
// HTTPS certificates (switch-access.js, v2.27): the export table keeps a
// slot's signing request (type 1) and certificate (type 2) as PEM in
// 160-character fragments from 0, as .253 did on 4 Dec 2026. Generation
// action 4 leaves a request (a fixed lab CSR); rlSslCertificateSave or Save2
// copies the slot's import rows into its certificate.
const V_SSL = '1.3.6.1.4.1.9.6.1.101.100';
function putPem(agent, id, type, text) {
  const base = V_SSL + '.2.1.4.' + id + '.' + type + '.';
  for (const [oid] of agent.varbinds()) if (oid.startsWith(base)) agent.remove(oid);
  text.match(/[\s\S]{1,160}/g).forEach((t, f) => agent.put(base + f, 4, Buffer.from(t, 'latin1')));
}
function certsAfterSet(vbs, agent) {
  for (const vb of vbs) {
    if (vb.oid === V_SSL + '.1.1.12.1' && Number(vb.value) === 4) {
      const id = Number((agent.get(V_SSL + '.1.1.2.1') || {}).value) || 1;
      putPem(agent, id, 1, fs.readFileSync(path.join(SRC, 'test', 'fixtures', 'certs', 'sw.csr'), 'latin1'));
    }
    // Save (slot 1) or Save2 (slot 2), as .253 took Save2 = 2.
    if (vb.oid === V_SSL + '.3.0' || vb.oid === V_SSL + '.9.0') {
      const pre = V_SSL + '.6.1.4.' + vb.value + '.1.';
      const frags = agent.varbinds().map(([oid]) => oid).filter((o) => o.startsWith(pre))
        .sort((a, b) => Number(a.slice(pre.length)) - Number(b.slice(pre.length)));
      if (frags.length) putPem(agent, vb.value, 2, frags.map((o) => Buffer.from(agent.get(o).value).toString('latin1')).join(''));
    }
  }
}
// A ping from the switch (switch-diag.js): .253 filled the rsPingInetTable
// row as it went and ended with completion ok (1). The recording finishes it
// at once, every echo answered in 1 to 3 ms.
const PING = '1.3.6.1.4.1.9.6.1.101.35.4.2.1';
function afterSet(vbs, agent) {
  sshKeysAfterSet(vbs, agent);
  certsAfterSet(vbs, agent);
  for (const vb of vbs) {
    relayAfterSet(vb, agent);
    const p = vb.oid.match(/^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.35\.4\.2\.1\.15\.(.+)$/);
    // A traceroute (switch-diag.js): finished at once, as .253 reported one
    // to its gateway: one hop, three probes answered.
    const t = vb.oid.match(/^1\.3\.6\.1\.2\.1\.81\.1\.2\.1\.27\.(.+)$/);
    if (t && vb.value === 4) {
      const TR = '1.3.6.1.2.1.81.1';
      const target = agent.get(TR + '.2.1.4.' + t[1]);
      agent.put(TR + '.3.1.1.' + t[1], 2, 2);
      agent.put(TR + '.3.1.2.' + t[1], 66, 1);
      agent.put(TR + '.3.1.7.' + t[1], 66, 3);
      [10, 90, 30].forEach((ms, i) => {
        const k = '.' + t[1] + '.' + (i + 1) + '.1.' + (i + 1);
        agent.put(TR + '.4.1.4' + k, 2, 1);
        agent.put(TR + '.4.1.5' + k, 4, target ? target.value : Buffer.from([192, 0, 2, 254]));
        agent.put(TR + '.4.1.6' + k, 66, ms);
        agent.put(TR + '.4.1.7' + k, 2, 1);
      });
    }
    if (p && vb.value === 4) {
      const n = Number((agent.get(PING + '.3.' + p[1]) || {}).value) || 1;
      for (const [c, t, v] of [[8, 65, n], [9, 65, n], [10, 2, 1], [11, 2, 2], [12, 2, 3], [13, 2, 1]]) agent.put(PING + '.' + c + '.' + p[1], t, v);
    }
    const m = vb.oid.match(/^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.87\.2\.1\.17\.(\d+)$/);
    if (!m || !(vb.value === 4 || vb.value === 1)) continue;
    const col = (c) => { const v = agent.get(COPY + '.' + c + '.' + m[1]); return v ? Number(v.value) : null; };
    if (col(7) === 2 && col(12) === 3) {
      agent.put(COPY + '.14.' + m[1], 2, 5);
      agent.put(SAVED, 2, 1);
    }
  }
}

function recordedSwitch(name) {
  const rec = JSON.parse(fs.readFileSync(path.join(SRC, 'test', 'fixtures', 'live', name + '-agent.json'), 'utf8'));
  const agent = recordedAgent(rec.varbinds, { writable: true, refuse, afterSet });
  return {
    agent,
    reset(varbinds) {
      agent.reset();
      // A value may carry bytes as { $buf: hex }, as the recordings do.
      for (const [oid, type, value] of varbinds || []) agent.put(oid, type, dec(value));
    }
  };
}

module.exports = { recordedSwitch };
