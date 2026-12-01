'use strict';

/**
 * Probe: can a local user be created, and a password set, over SNMP?
 * Runs against one switch with throwaway users only, and removes them at the
 * end. Never saves the configuration (a reload would also clear them).
 *
 *   node probe-local-users.js <switch address> [app folder]
 *
 * Credentials: from the app's saved state (vault) in [app folder], else
 * C:\sbs-management-tool, else this folder; or SBS_COMM for SNMP v2c and
 * SBS_SSH_USER / SBS_SSH_PASS for an admin SSH login.
 * The SSH login is used only to test whether a created user can sign in, and
 * to make one reference user the normal way so its stored hash can be read.
 *
 * Users touched: sbsprobe (made over SNMP), sbsprobe2 (reference, made over
 * SSH). Privilege 1 only. Passwords are random, printed as <P>/<P2>.
 */

const path = require('path');
const fs = require('fs');
const crypto = require('crypto');

const host = process.argv[2];
if (!host) { console.error('Usage: node probe-local-users.js <switch address> [app folder]'); process.exit(2); }
const candidates = [process.argv[3], 'C:\\sbs-management-tool', __dirname].filter(Boolean);
const root = fs.existsSync(path.join(__dirname, 'snmp-core.js')) ? __dirname : path.resolve(__dirname, '..');
const appDir = candidates.find((d) => fs.existsSync(path.join(d, 'state.enc'))) || root;
const req = (m) => require(path.join(fs.existsSync(path.join(appDir, m)) ? appDir : root, m));
const snmp = require(path.join(root, 'node_modules', 'net-snmp'));
const { Client } = require(path.join(root, 'node_modules', 'ssh2'));

const V = '1.3.6.1.4.1.9.6.1.101';
const AAA = V + '.79';
const USERS = AAA + '.17.1';
const PWTAB = AAA + '.68.1';
const RS = { active: 1, createAndGo: 4, createAndWait: 5, destroy: 6 };

let P = '', P2 = '';
const redact = (s) => { let t = String(s); if (P) t = t.split(P).join('<P>'); if (P2) t = t.split(P2).join('<P2>'); return t; };
const log = (...a) => console.log(redact(a.map((x) => typeof x === 'string' ? x : JSON.stringify(x)).join(' ')));

function strongPassword() {
  const sets = ['ABCDEFGHJKMNPQRSTUVWXYZ', 'abcdefghjkmnpqrstuvwxyz', '23456789', '!%*+-_=.'];
  for (;;) {
    let s = '';
    for (let i = 0; i < 16; i++) { const set = sets[i % 4]; s += set[crypto.randomInt(set.length)]; }
    s = s.split('').sort(() => crypto.randomInt(3) - 1).join('');
    let bad = false;
    for (let i = 1; i < s.length; i++) {
      const d = Math.abs(s.charCodeAt(i) - s.charCodeAt(i - 1));
      if (d <= 1) bad = true;
    }
    if (new Set(s).size < 14) bad = true;
    if (!bad && /[A-Za-z0-9]/.test(s[0])) return s;
  }
}

const idx = (name) => { const b = Buffer.from(name); return b.length + '.' + Array.from(b).join('.'); };
const col = (c, name) => USERS + '.' + c + '.' + idx(name);
const pcol = (c, name) => PWTAB + '.' + c + '.' + idx(name);
const S = (oid, v) => ({ oid, type: snmp.ObjectType.OctetString, value: Buffer.isBuffer(v) ? v : Buffer.from(String(v)) });
const I = (oid, v) => ({ oid, type: snmp.ObjectType.Integer, value: v });

let session;
function show(vb) {
  if (snmp.isVarbindError(vb)) return snmp.varbindError(vb).replace(/:.*$/, '');
  if (Buffer.isBuffer(vb.value)) {
    const t = vb.value.toString('utf8');
    return /^[\x20-\x7e]*$/.test(t) ? JSON.stringify(t) : 'hex:' + vb.value.toString('hex');
  }
  return String(vb.value);
}
const get = (oids) => new Promise((res) => session.get(oids, (e, vbs) => res(e ? oids.map(() => 'ERR ' + e.message) : vbs.map(show))));
const set = (vbs) => new Promise((res) => session.set(vbs, (e) => {
  if (!e) return res('OK');
  const m = (e.name || '') + ' ' + (e.message || '');
  res('REFUSED ' + m.trim());
}));
async function walkNext(base) {
  const out = [];
  let oid = base;
  for (let i = 0; i < 64; i++) {
    const vb = await new Promise((r) => session.getNext([oid], (e, v) => r(e ? null : v[0])));
    if (!vb || snmp.isVarbindError(vb) || !vb.oid.startsWith(base + '.')) break;
    out.push(vb); oid = vb.oid;
  }
  return out;
}

async function rowState(name) {
  const [prv, st, lock, hm] = await get([col(3, name), col(4, name), col(5, name), col(11, name)]);
  return { privilege: prv, status: st, locked: lock, hash: hm };
}
async function destroy(name) {
  const r = await set([I(col(4, name), RS.destroy)]);
  const after = await get([col(3, name)]);
  return r + ', then privilege reads ' + after[0];
}
const exists = async (name) => !/noSuch|ERR/.test((await get([col(3, name)]))[0]);

// ---- SSH: does a user sign in? ------------------------------------------------
const ALG = {
  kex: ['curve25519-sha256', 'curve25519-sha256@libssh.org', 'ecdh-sha2-nistp256', 'diffie-hellman-group14-sha256', 'diffie-hellman-group14-sha1', 'diffie-hellman-group-exchange-sha1', 'diffie-hellman-group1-sha1'],
  cipher: ['aes128-gcm@openssh.com', 'aes128-ctr', 'aes256-ctr', 'aes128-cbc', 'aes256-cbc', '3des-cbc'],
  serverHostKey: ['ssh-ed25519', 'ecdsa-sha2-nistp256', 'rsa-sha2-512', 'rsa-sha2-256', 'ssh-rsa', 'ssh-dss'],
  hmac: ['hmac-sha2-256', 'hmac-sha2-512', 'hmac-sha1', 'hmac-md5']
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/**
 * Sign in as user/pass; runs `commands` (each after a prompt) when given.
 * Resolves { ok, how, out }.
 */
function sshSession(user, pass, commands) {
  return new Promise((resolve) => {
    const c = new Client();
    let out = '', done = false;
    const finish = (r) => { if (done) return; done = true; try { c.end(); } catch (e) { /* closing */ } resolve(Object.assign(r, { out: out.replace(/\x1b\[[0-?]*[ -\/]*[@-~]/g, '') })); };
    const timer = setTimeout(() => finish({ ok: false, how: 'timeout' }), 40000);
    c.on('ready', () => {
      c.shell({ term: 'vt100' }, async (err, st) => {
        if (err) return finish({ ok: false, how: 'shell ' + err.message });
        st.on('data', (d) => { out += d.toString(); });
        const waitFor = async (re, ms) => { const t = Date.now() + ms; while (Date.now() < t) { if (re.test(out)) return true; await sleep(200); } return false; };
        await sleep(2500);
        if (/User ?Name:/i.test(out)) {          // login inside the shell
          st.write(user + '\r');
          await waitFor(/Password:/i, 5000);
          st.write(pass + '\r');
        }
        const ok = await waitFor(/[>#]\s*$/, 8000);
        const failed = /fail|incorrect|denied|invalid/i.test(out.slice(-300));
        if (!ok || failed) { clearTimeout(timer); return finish({ ok: false, how: 'no prompt after sign-in' }); }
        st.write('terminal datadump\r'); await sleep(800);
        for (const cmd of commands || []) { st.write(cmd + '\r'); await sleep(1800); if (/\(Y\/N\)|\[Y\/N\]/i.test(out.slice(-200))) { st.write('Y'); await sleep(1200); } }
        clearTimeout(timer);
        finish({ ok: true, how: 'prompt reached' });
      });
    });
    c.on('error', (e) => { clearTimeout(timer); finish({ ok: false, how: 'ssh: ' + e.message }); });
    c.connect({ host, port: 22, username: user, password: pass, tryKeyboard: true, readyTimeout: 20000, algorithms: ALG, hostVerifier: () => true });
    c.on('keyboard-interactive', (n, i, l, prompts, cb) => cb(prompts.map(() => pass)));
  });
}
const canLogin = async (user, pass) => { const r = await sshSession(user, pass); return (r.ok ? 'SIGNS IN' : 'cannot sign in') + ' (' + r.how + ')'; };

// ---- hash guessing ------------------------------------------------------------
function guessHash(pass, saltVal, hashVal) {
  const h = (alg, ...parts) => crypto.createHash(alg).update(Buffer.concat(parts.map((p) => Buffer.isBuffer(p) ? p : Buffer.from(p)))).digest();
  const salts = [];
  if (saltVal) { salts.push(['salt as read', Buffer.from(saltVal)]); if (/^[0-9a-f]+$/i.test(saltVal) && saltVal.length % 2 === 0) salts.push(['salt hex-decoded', Buffer.from(saltVal, 'hex')]); }
  const cands = { md5: h('md5', pass), sha1: h('sha1', pass), sha512: h('sha512', pass) };
  const sha1hex = h('sha1', pass).toString('hex');
  for (const [n, s] of salts) {
    cands['sha512(salt+pw) ' + n] = h('sha512', s, pass);
    cands['sha512(pw+salt) ' + n] = h('sha512', pass, s);
    cands['sha512(salt+sha1hex) ' + n] = h('sha512', s, sha1hex);
    cands['sha512(sha1hex+salt) ' + n] = h('sha512', sha1hex, s);
    cands['sha512(salt+sha1raw) ' + n] = h('sha512', s, h('sha1', pass));
  }
  cands['sha512(sha1hex)'] = h('sha512', sha1hex);
  const forms = (b) => [b.toString('hex'), b.toString('hex').toUpperCase(), b.toString('base64')];
  const hits = [];
  for (const [k, b] of Object.entries(cands)) if (forms(b).some((f) => hashVal.includes(f))) hits.push(k);
  return hits;
}

// ---- main -------------------------------------------------------------------
async function main() {
  let state = null, sw = null;
  if (fs.existsSync(path.join(appDir, 'state.enc'))) {
    try { state = req('vault.js').load(); } catch (e) { log('Could not read saved state in ' + appDir + ': ' + e.message); }
  }
  const list = (state && state.switches) || [];
  sw = list.find((s) => s.target && String(s.target.host).trim() === host) || null;
  let target = sw ? sw.target : null;
  if (!target && process.env.SBS_COMM) target = { host, version: '2c', community: process.env.SBS_COMM };
  if (!target) { log('No saved switch for ' + host + ' in ' + appDir + ' and no SBS_COMM. Stopping.'); process.exit(3); }
  target = Object.assign({}, target, { timeout: 10000, retries: 0 });
  session = req('snmp-core.js').buildSnmpSession(target);
  const ssh = sw && sw.ssh && sw.ssh.password ? sw.ssh
    : (process.env.SBS_SSH_USER && process.env.SBS_SSH_PASS ? { username: process.env.SBS_SSH_USER, password: process.env.SBS_SSH_PASS } : null);
  log('App folder: ' + appDir + '. SNMP version ' + (target.version || '2c') + (target.version === '3' ? ' (' + JSON.stringify(req('snmp-core.js').v3SecurityOf(target.v3)) + ')' : '') + '. SSH admin saved: ' + (ssh ? 'yes' : 'no'));

  P = strongPassword(); P2 = strongPassword();
  const md5hex = crypto.createHash('md5').update(P).digest('hex');
  const sha1hexP = crypto.createHash('sha1').update(P).digest('hex');

  // 0. Settings that decide what a password must look like.
  const names = { supported: '.11.0', localEnabled: '.5.0', minLength: '.42.0', complexity: '.61.0', minClasses: '.62.0', charRepeat: '.64.0', notUserName: '.65.0', notManufacturer: '.66.0' };
  const vals = await get(Object.values(names).map((s) => AAA + s));
  log('== Settings: ' + Object.keys(names).map((k, i) => k + '=' + vals[i]).join(', '));
  const users = await walkNext(USERS + '.3');
  log('== Existing users: ' + users.length);
  for (const vb of users) {
    const ix = vb.oid.slice(USERS.length + 3);
    const [nm, hm] = await get([USERS + '.1.' + ix, USERS + '.11.' + ix]);
    log('   ' + nm + ' privilege ' + vb.value + ' hash method ' + hm);
  }
  for (const n of ['sbsprobe', 'sbsprobe2']) if (await exists(n)) log('Leftover ' + n + ' removed: ' + await destroy(n));

  const N = 'sbsprobe';
  const attempts = [
    ['A  createAndGo, "$"+password, privilege, status LAST', [S(col(2, N), '$' + P), I(col(3, N), 1), I(col(4, N), RS.createAndGo)]],
    ['B  createAndGo, status FIRST', [I(col(4, N), RS.createAndGo), S(col(2, N), '$' + P), I(col(3, N), 1)]],
    ['C  createAndGo + name column + "$"+password', [S(col(1, N), N), S(col(2, N), '$' + P), I(col(3, N), 1), I(col(4, N), RS.createAndGo)]],
    ['D  createAndGo, "#"+md5 hex, hash method MD5(0)', [S(col(2, N), '#' + md5hex), I(col(3, N), 1), I(col(11, N), 0), I(col(4, N), RS.createAndGo)]],
    ['E  createAndGo, "#"+md5 hex, no hash method', [S(col(2, N), '#' + md5hex), I(col(3, N), 1), I(col(4, N), RS.createAndGo)]],
    ['F  createAndGo, "#"+sha1 hex, hash method SHA1(1)', [S(col(2, N), '#' + sha1hexP), I(col(3, N), 1), I(col(11, N), 1), I(col(4, N), RS.createAndGo)]],
    ['G  createAndGo, "$"+password, hash method SHA512(2)', [S(col(2, N), '$' + P), I(col(3, N), 1), I(col(11, N), 2), I(col(4, N), RS.createAndGo)]]
  ];
  for (const [label, vbs] of attempts) {
    log('== ' + label);
    log('   SET: ' + await set(vbs));
    log('   row: ' + JSON.stringify(await rowState(N)));
    if (await exists(N)) { log('   login: ' + await canLogin(N, P)); log('   cleanup: ' + await destroy(N)); }
  }

  // H. createAndWait, then one column per SET, then active.
  for (const [label, pw, hm] of [['H1 createAndWait steps, "$"+password', '$' + P, null], ['H2 createAndWait steps, "#"+md5, MD5', '#' + md5hex, 0]]) {
    log('== ' + label);
    log('   createAndWait: ' + await set([I(col(4, N), RS.createAndWait)]));
    log('   privilege:     ' + await set([I(col(3, N), 1)]));
    if (hm !== null) log('   hash method:   ' + await set([I(col(11, N), hm)]));
    log('   password:      ' + await set([S(col(2, N), pw)]));
    log('   active:        ' + await set([I(col(4, N), RS.active)]));
    log('   row: ' + JSON.stringify(await rowState(N)));
    if (await exists(N)) { log('   login: ' + await canLogin(N, P)); log('   cleanup: ' + await destroy(N)); }
  }

  // I. The password table on a row that exists (made by a refused create, if the switch leaves one).
  log('== I  password table (79.68) on a row with no password');
  log('   make row: ' + await set([S(col(2, N), '$' + P), I(col(3, N), 1), I(col(4, N), RS.createAndGo)]));
  if (!(await exists(N))) log('   make row (createAndWait+active): ' + await set([I(col(4, N), RS.createAndWait)]) + ' / ' + await set([I(col(3, N), 1)]) + ' / ' + await set([I(col(4, N), RS.active)]));
  if (await exists(N)) {
    for (const [label, vbs] of [
      ['old "", new, confirm', [S(pcol(2, N), ''), S(pcol(3, N), P), S(pcol(4, N), P)]],
      ['name, old "", new, confirm', [S(pcol(1, N), N), S(pcol(2, N), ''), S(pcol(3, N), P), S(pcol(4, N), P)]],
      ['new, confirm only', [S(pcol(3, N), P), S(pcol(4, N), P)]],
      ['"$"new, "$"confirm', [S(pcol(3, N), '$' + P), S(pcol(4, N), '$' + P)]]
    ]) {
      log('   ' + label + ': ' + await set(vbs));
      log('     login: ' + await canLogin(N, P));
    }
    log('   cleanup: ' + await destroy(N));
  } else log('   no row could be made; skipped');

  // J. A reference user made the normal way (SSH), to read how the switch stores it.
  if (!ssh) { log('== J skipped: no saved SSH admin login'); }
  else {
    const R = 'sbsprobe2';
    log('== J  reference user over SSH');
    const made = await sshSession(ssh.username, ssh.password, ['configure terminal', 'username ' + R + ' password ' + P + ' privilege 1', 'end']);
    log('   CLI: ' + made.how + ' | ' + made.out.split(/\r?\n/).filter((l) => /username|%|error|fail/i.test(l)).slice(-4).join(' / '));
    if (await exists(R)) {
      const [pw, salt, hm] = await get([col(2, R), col(10, R), col(11, R)]);
      log('   stored: password column ' + pw + ' (length ' + String(pw).length + '), salt ' + salt + ', hash method ' + hm);
      log('   login with <P>: ' + await canLogin(R, P));
      const raw = (v) => v.startsWith('"') ? JSON.parse(v) : v.replace(/^hex:/, '');
      const hits = guessHash(P, raw(salt), raw(pw));
      log('   hash matches: ' + (hits.length ? hits.join(', ') : 'none of the tried formulas'));

      // J2. Change its password through the password table.
      for (const [label, vbs] of [
        ['old, new, confirm', [S(pcol(2, R), P), S(pcol(3, R), P2), S(pcol(4, R), P2)]],
        ['name, old, new, confirm', [S(pcol(1, R), R), S(pcol(2, R), P), S(pcol(3, R), P2), S(pcol(4, R), P2)]]
      ]) {
        log('   password table, ' + label + ': ' + await set(vbs));
        const l2 = await canLogin(R, P2);
        log('     login with <P2>: ' + l2);
        if (/SIGNS IN/.test(l2)) break;
      }

      // J3. Copy its stored columns into a new user over SNMP.
      for (const [label, pwv] of [['as read', raw(pw)], ['"#" + as read', '#' + raw(pw)]]) {
        log('== J3 new user from the stored hash, ' + label);
        const vbs = [S(col(2, N), pwv), I(col(3, N), 1)];
        if (!/noSuch/.test(salt)) vbs.push(S(col(10, N), /^hex:/.test(salt) ? Buffer.from(raw(salt), 'hex') : raw(salt)));
        if (!/noSuch/.test(hm)) vbs.push(I(col(11, N), Number(hm)));
        vbs.push(I(col(4, N), RS.createAndGo));
        log('   SET: ' + await set(vbs));
        if (await exists(N)) { log('   row: ' + JSON.stringify(await rowState(N))); log('   login with <P>: ' + await canLogin(N, P)); log('   cleanup: ' + await destroy(N)); }
      }
      log('   reference cleanup (SNMP destroy): ' + await destroy(R));
    } else log('   reference user was not made; skipped');
  }

  for (const n of ['sbsprobe', 'sbsprobe2']) if (await exists(n)) log('FINAL cleanup ' + n + ': ' + await destroy(n));
  const left = [];
  for (const n of ['sbsprobe', 'sbsprobe2']) if (await exists(n)) left.push(n);
  log(left.length ? 'STILL PRESENT: ' + left.join(', ') + ' (remove with: no username <name>)' : 'CLEAN: no probe users left. Nothing was saved to startup.');
  session.close();
}

main().catch((e) => { log('Probe stopped: ' + (e.stack || e.message)); process.exit(1); });
