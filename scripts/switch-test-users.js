'use strict';

/**
 * Supervised write test for adding local users and changing their
 * passwords over SNMP (switch-system.js addUser, setUserPassword) on a test
 * switch. One throwaway user, privilege 1, removed at the end; nothing is
 * saved to startup.
 *
 *   SBS_COMM=<community> node scripts/switch-test-users.js <address> [results folder]
 *
 *   1. Reads the switch's password rules and its users.
 *   2. Adds "sbstest" with a random password the rules allow, then signs in
 *      as it over SSH with that password.
 *   3. Changes its password, then signs in with the new one and checks the
 *      old one no longer works.
 *   4. Deletes it, and checks it is gone.
 *
 * The app's own routes run on 127.0.0.1, so this tests what the panel sends.
 * No community or password is written to the output.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const http = require('http');
const crypto = require('crypto');
const { Client } = require('ssh2');

const args = process.argv.slice(2);
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-test-users.js <address> [results folder]');
  process.exit(2);
}

const NAME = 'sbstest';
const lines = [];
function say(msg) {
  const l = '[' + new Date().toISOString().slice(11, 19) + '] ' + msg;
  lines.push(l);
  console.log(l);
}
const results = [];
function check(name, ok, detail) {
  results.push({ name, ok: !!ok, detail: detail || '' });
  say((ok ? 'PASS ' : 'FAIL ') + name + (detail ? ': ' + detail : ''));
  return !!ok;
}

// 16 characters from all four classes, no character next to itself or to
// its neighbour in the alphabet, so any complexity setting takes it.
function strongPassword() {
  const sets = ['ABCDEFGHJKMNPQRSTUVWXYZ', 'abcdefghjkmnpqrstuvwxyz', '23456789', '!%*+-_=.'];
  for (;;) {
    let p = '';
    for (let i = 0; i < 16; i++) { const set = sets[i % 4]; p += set[crypto.randomInt(set.length)]; }
    const ok = p.split('').every((c, i) => i === 0 || Math.abs(c.charCodeAt(0) - p.charCodeAt(i - 1)) > 1);
    if (ok && new Set(p).size >= 14) return p;
  }
}

// Same algorithm lists as the app's terminal (routes/terminal.js).
const ALGORITHMS = {
  kex: ['curve25519-sha256', 'curve25519-sha256@libssh.org', 'ecdh-sha2-nistp256', 'diffie-hellman-group14-sha256', 'diffie-hellman-group14-sha1', 'diffie-hellman-group-exchange-sha1', 'diffie-hellman-group1-sha1'],
  cipher: ['aes128-gcm@openssh.com', 'aes128-ctr', 'aes256-ctr', 'aes128-cbc', 'aes256-cbc', '3des-cbc'],
  serverHostKey: ['ssh-ed25519', 'ecdsa-sha2-nistp256', 'rsa-sha2-512', 'rsa-sha2-256', 'ssh-rsa', 'ssh-dss'],
  hmac: ['hmac-sha2-256', 'hmac-sha2-512', 'hmac-sha1', 'hmac-md5']
};

/**
 * Resolves true when the switch lets user/pass in over SSH. The switch checks
 * the password in the SSH handshake; if it asks again inside the shell
 * ("User Name:"), the sign-in is finished there.
 */
function signsIn(user, pass) {
  return new Promise((resolve) => {
    const c = new Client();
    let done = false, out = '';
    const finish = (ok) => { if (done) return; done = true; clearTimeout(timer); try { c.end(); } catch (e) { /* closing */ } resolve(ok); };
    const timer = setTimeout(() => finish(false), 30000);
    c.on('ready', () => {
      c.shell({ term: 'vt100' }, (err, st) => {
        if (err) return finish(true);
        st.on('data', (d) => { out += d.toString(); });
        setTimeout(() => {
          if (!/User ?Name:/i.test(out)) return finish(true);
          st.write(user + '\r');
          setTimeout(() => { st.write(pass + '\r'); setTimeout(() => finish(!/fail|incorrect|denied|User ?Name:\s*$/i.test(out.slice(-200))), 4000); }, 1500);
        }, 2500);
      });
    });
    c.on('error', () => finish(false));
    c.on('keyboard-interactive', (n, i, l, prompts, cb) => cb(prompts.map(() => pass)));
    c.connect({ host, port: 22, username: user, password: pass, tryKeyboard: true, readyTimeout: 20000, algorithms: ALGORITHMS, hostVerifier: () => true });
  });
}

async function startApp() {
  const out = console.log;
  console.log = (...a) => { if (typeof a[0] === 'string' && /^\[[0-9T:.\-Z]+\] \[INFO\]/.test(a[0])) return; out(...a); };
  const app = require('../web');
  require('../routes/system')(app);
  const server = http.createServer(app);
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  return server;
}

async function main() {
  const server = await startApp();
  const base = 'http://127.0.0.1:' + server.address().port;
  const target = { host, port: 161, version: '2c', community, timeout: 10000, retries: 0 };
  const post = async (p, body) => {
    const r = await fetch(base + p, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ target }, body || {})) });
    const b = await r.json().catch(() => ({ error: 'HTTP ' + r.status }));
    return Object.assign({ httpOk: r.ok }, b);
  };
  const status = () => post('/api/system/status');
  const find = async () => ((await status()).users.list || []).find((u) => u.name === NAME);

  // ---- 1. read ----------------------------------------------------------------
  const st0 = await status();
  if (!check('read the users', st0.httpOk && st0.users, st0.error || '')) return finish(server);
  say('  ' + st0.users.list.length + ' local users; password rules ' + JSON.stringify(st0.users.rules));
  if (st0.users.list.some((u) => u.name === NAME)) {
    const r = await post('/api/system/user/delete', { name: NAME });
    say('  a ' + NAME + ' left from an earlier run was removed: ' + (r.httpOk ? 'yes' : r.error));
  }

  const P1 = strongPassword(), P2 = strongPassword();
  try {
    // ---- 2. add -----------------------------------------------------------------
    const a = await post('/api/system/user/add', { name: NAME, password: P1, privilege: 1 });
    const u = await find();
    check('add ' + NAME + ' with privilege 1', a.httpOk && u && u.privilege === 1, a.error || ('via ' + a.via));
    if (u) check('sign in as ' + NAME + ' with its password', await signsIn(NAME, P1));

    // ---- 3. change the password -------------------------------------------------
    if (u) {
      const c = await post('/api/system/user/password', { name: NAME, password: P2 });
      check('change its password', c.httpOk, c.error || ('via ' + c.via));
      check('sign in with the new password', await signsIn(NAME, P2));
      check('the old password no longer works', !(await signsIn(NAME, P1)));
    }

    // ---- refusals ---------------------------------------------------------------
    const dup = await post('/api/system/user/add', { name: NAME, password: P1, privilege: 1 });
    check('a second user with the same name is refused', !dup.httpOk || !u, dup.error || 'it was accepted');
    const weak = await post('/api/system/user/add', { name: 'sbsweak', password: 'abc', privilege: 1 });
    check('a password shorter than the rules allow is refused', !weak.httpOk && !(await status()).users.list.some((x) => x.name === 'sbsweak'), weak.error || 'it was accepted');
  } finally {
    // ---- 4. delete --------------------------------------------------------------
    for (const n of [NAME, 'sbsweak']) {
      if (((await status()).users.list || []).some((x) => x.name === n)) await post('/api/system/user/delete', { name: n });
    }
    const left = ((await status()).users.list || []).filter((x) => x.name === NAME || x.name === 'sbsweak');
    check('the test user is gone', !left.length, left.length ? 'remove it with: no username ' + NAME : '');
  }
  finish(server);
}

function finish(server) {
  const failed = results.filter((r) => !r.ok).length;
  const verdict = failed ? failed + ' CHECK(S) FAILED' : 'ALL ' + results.length + ' CHECKS PASSED';
  console.log(verdict);
  lines.push(verdict);
  console.log('Nothing was saved to startup.');
  if (outDir) {
    fs.mkdirSync(outDir, { recursive: true });
    const file = path.join(outDir, 'switch-test-users-' + host.replace(/[^0-9a-z.]/gi, '_') + '.txt');
    fs.writeFileSync(file, lines.join('\n') + '\n\n' + JSON.stringify(results, null, 2) + '\n');
    console.log('Wrote ' + file);
  }
  server.close();
  setTimeout(() => process.exit(failed ? 1 : 0), 200);
}

main().catch((e) => { console.error(e); process.exit(1); });
