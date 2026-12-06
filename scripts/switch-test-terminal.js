'use strict';

/**
 * Live test of the SSH terminal in the Go server (go/internal/terminal,
 * docs/GO-PILOT.md) on the lab switch, with the Go server in front as the
 * launcher starts it, over the page's own WebSocket.
 *
 *   SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-terminal.js <address> [results folder]
 *
 *   1. A throwaway local user "sbsterm" (privilege 1, a random password)
 *      is added through the app (/api/system/user/add).
 *   2. A terminal signs in as it: the switch's host key is remembered on
 *      first use, the shell opens, the session shows in /api/sessions, and
 *      a sign-in the switch asks for again in the shell is answered.
 *   3. show version is captured in that session (keepOpen) and the prompt
 *      ends it; then a second capture without keepOpen closes the session
 *      by itself, as the tech-support button does.
 *   4. A second connection finds the key it remembered; a wrong password
 *      is refused with SSH's own words.
 *   5. The user is deleted.
 *
 * Last line: RESTORED OK when the user is gone. Nothing is saved to startup.
 * The password is never written to the output.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const WebSocket = require('ws');
const { createKit } = require('./lib/switch-test-kit');
const { assertLabHost } = require('./lib/lab-guard');
const { buildServer, installFolder, startServer, ask } = require('./lib/go-server');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const outDir = args[1] || null;
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_LAB_HOST=<lab switch> SBS_COMM=<community> node scripts/switch-test-terminal.js <address> [results folder]');
  process.exit(2);
}
try { assertLabHost(host); } catch (e) { console.error(e.message); process.exit(2); }

const kit = createKit({ name: 'terminal', host, community, outDir });
const { say, check } = kit;
const PORT = 4332;
const NAME = 'sbsterm';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// As scripts/switch-test-users.js: any complexity setting takes it.
function strongPassword() {
  const sets = ['ABCDEFGHJKMNPQRSTUVWXYZ', 'abcdefghjkmnpqrstuvwxyz', '23456789', '!%*+-_=.'];
  for (;;) {
    let p = '';
    for (let i = 0; i < 16; i++) { const set = sets[i % 4]; p += set[crypto.randomInt(set.length)]; }
    const ok = p.split('').every((c, i) => i === 0 || Math.abs(c.charCodeAt(0) - p.charCodeAt(i - 1)) > 1);
    if (ok && new Set(p).size >= 14) return p;
  }
}

/** A terminal socket: frames as they come, and waits on them. */
async function terminal() {
  const sock = new WebSocket('ws://127.0.0.1:' + PORT + '/', { headers: { Origin: 'http://127.0.0.1:' + PORT } });
  const frames = [];
  let text = '';
  sock.on('message', (d) => {
    const f = JSON.parse(String(d));
    frames.push(f);
    if (f.type === 'data') text += f.data;
  });
  await new Promise((resolve, reject) => { sock.once('open', resolve); sock.once('error', reject); });
  const t = {
    frames,
    text: () => text,
    send: (m) => sock.send(JSON.stringify(m)),
    async until(pred, ms) {
      const end = Date.now() + (ms || 30000);
      for (;;) {
        const f = frames.find(pred);
        if (f || Date.now() > end) return f || null;
        await sleep(100);
      }
    },
    close: () => sock.close()
  };
  return t;
}

(async () => {
  let go = null, dir = null;
  let restored = true;
  let added = false;
  const target = { host };
  const post = (url, body) => ask(PORT, { method: 'POST', url, body: Object.assign({ target }, body || {}) });
  const password = strongPassword();
  try {
    const built = process.env.SBS_GO_SERVER || buildServer();
    dir = installFolder([{ id: 'a1b2c3d4e5f6071a', host, target: { host, port: 161, version: '2c', community }, interval: 3600 }]);
    const prog = require('../launcher').goProgram(dir, process.platform, process.arch);
    fs.mkdirSync(path.dirname(prog.file), { recursive: true });
    fs.copyFileSync(built, prog.file);
    fs.chmodSync(prog.file, 0o755);
    go = await startServer(prog.command, prog.args, dir, PORT, Object.assign({}, prog.env, { TFTP_PORT: '', COLLECT_INITIAL_DELAY_MS: '3600000' }));

    // ---- 1. a user to sign in as ------------------------------------------------
    const users = async () => (((await post('/api/system/status')).body.users || {}).list || []);
    if ((await users()).some((u) => u.name === NAME)) await post('/api/system/user/delete', { name: NAME });
    const add = await post('/api/system/user/add', { name: NAME, password, privilege: 1 });
    added = add.status === 200;
    if (!check('added the user ' + NAME + ' through the app', added, JSON.stringify(add.body).slice(0, 200))) throw new Error('no user');

    // ---- 2. sign in -------------------------------------------------------------
    const a = await terminal();
    a.send({ type: 'connect', host, port: 22, username: NAME, password, cols: 100, rows: 30 });
    const first = await a.until((f) => f.type === 'status' && /^First connection: remembered host key SHA256:/.test(f.message));
    check('the switch\'s host key is remembered on first use', !!first, first ? first.message : JSON.stringify(a.frames).slice(0, 300));
    const ready = await a.until((f) => f.type === 'ready' || f.type === 'error' || f.type === 'ended');
    if (!check('the shell opens', ready && ready.type === 'ready', JSON.stringify(ready))) throw new Error('no shell');
    const known = fs.readFileSync(path.join(dir, 'known-hosts.json'), 'utf8');
    check('known-hosts.json holds it', known.includes(host + ':22') && known.includes(first ? first.message.split(' ').pop() : '-'), '');
    const sessions = (await ask(PORT, { method: 'GET', url: '/api/sessions' })).body.sessions || [];
    check('the session shows in /api/sessions', sessions.some((x) => x.kind === 'ssh' && x.target === host), JSON.stringify(sessions));
    await sleep(2500);
    if (/User ?Name:/i.test(a.text())) {
      // The switch asks again in the shell: answered as a person would.
      a.send({ type: 'input', data: NAME + '\r' });
      await sleep(1500);
      a.send({ type: 'input', data: password + '\r' });
      await sleep(3000);
      say('  the switch asked for the sign-in again in the shell; answered');
    }
    a.send({ type: 'input', data: '\r' });
    const prompt = await a.until(() => /[\w.-]+[#>]\s*$/.test(a.text()), 10000);
    check('a prompt comes back', !!prompt || /[#>]\s*$/.test(a.text()), JSON.stringify(a.text().slice(-80)));

    // ---- 3. captures ------------------------------------------------------------
    a.send({ type: 'exec', command: 'show version', idleMs: 3000, keepOpen: true });
    const done = await a.until((f) => f.type === 'exec-done' || f.type === 'exec-error', 60000);
    check('show version is captured, the prompt ending it', done && done.type === 'exec-done' && done.reason === 'prompt returned' && /version/i.test(done.text) && !/\x1b/.test(done.text),
      done ? done.reason + ', ' + done.bytes + ' bytes' : 'no answer');
    check('the progress was reported', a.frames.some((f) => f.type === 'exec-started') && a.frames.some((f) => f.type === 'exec-progress'), '');
    a.send({ type: 'exec', command: 'show clock', idleMs: 2000 });
    const done2 = await a.until((f) => f.type === 'exec-done' && f.command === 'show clock', 60000);
    const ended = await a.until((f) => f.type === 'ended', 15000);
    check('a capture without keepOpen closes the session by itself', !!done2 && !!ended, ended ? ended.message : 'no end');
    a.close();

    // ---- 4. again, and a wrong password -----------------------------------------
    const b = await terminal();
    b.send({ type: 'connect', host, port: 22, username: NAME, password, cols: 100, rows: 30 });
    const rb = await b.until((f) => f.type === 'ready' || f.type === 'error' || f.type === 'hostkey-changed');
    check('a second connection finds the key it remembered', rb && rb.type === 'ready' && !b.frames.some((f) => f.type === 'status' && /First connection/.test(f.message)), JSON.stringify(rb));
    b.send({ type: 'disconnect' });
    const eb = await b.until((f) => f.type === 'ended', 15000);
    check('disconnect ends it', !!eb, eb ? eb.message : '');
    b.close();
    const c = await terminal();
    c.send({ type: 'connect', host, port: 22, username: NAME, password: password + 'x' });
    const rc = await c.until((f) => f.type === 'error' || f.type === 'ready', 40000);
    check('a wrong password is refused', rc && rc.type === 'error', rc ? rc.message : 'no answer');
    c.close();
  } catch (e) {
    check('the test ran to the end', false, e.message);
    if (go) say(go.output().split('\n').slice(-30).join('\n').split(password).join('***'));
  } finally {
    if (go) {
      // ---- 5. put back --------------------------------------------------------
      if (added) {
        await sleep(1000);
        const del = await post('/api/system/user/delete', { name: NAME });
        const left = (((await post('/api/system/status')).body.users || {}).list || []).some((u) => u.name === NAME);
        if (!check('deleted the user ' + NAME, del.status === 200 && !left, JSON.stringify(del.body).slice(0, 200))) restored = false;
      }
      await go.stop();
    }
    if (dir) { try { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 3 }); } catch (e) { /* temp */ } }
  }
  kit.finish(null, { closing: restored ? 'RESTORED OK' : 'NOT RESTORED',
    note: 'A throwaway user ' + NAME + ' was added, used over SSH and deleted; nothing was saved to startup.' });
})();
