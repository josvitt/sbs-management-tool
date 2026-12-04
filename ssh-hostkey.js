'use strict';

/**
 * The SSH host key a switch presents, read without signing in: the app opens
 * an SSH connection, takes the key the switch offers in the key exchange, and
 * closes it before any user name or password is sent. switch-access.js uses
 * it to see a new host key take effect and to update known-hosts.js, so the
 * app's own terminal is not refused after the app itself changed the key.
 */

const { Client } = require('ssh2');
const { APP_SSH_ALGORITHMS } = require('./ssh-algorithms');
const knownHosts = require('./known-hosts');

let connector = () => new Client();
/** Tests swap in a stand-in client (connect(opts), on('error'), end()). */
function setConnector(fn) { connector = fn || (() => new Client()); }

/** Resolves to the fingerprint ("SHA256:...") the switch presents. */
function presentedFingerprint(host, port, timeoutMs) {
  return new Promise((resolve, reject) => {
    const conn = connector();
    let done = false;
    const finish = (err, fp) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      try { conn.end(); } catch (e) { /* already closed */ }
      if (err) reject(err); else resolve(fp);
    };
    const timer = setTimeout(() => finish(new Error('The switch did not answer on SSH within ' + Math.round((timeoutMs || 15000) / 1000) + ' seconds.')), timeoutMs || 15000);
    conn.on('error', (e) => finish(new Error('SSH: ' + e.message)));
    conn.connect({
      host,
      port: Number(port) || 22,
      username: 'host-key-check',
      readyTimeout: timeoutMs || 15000,
      algorithms: APP_SSH_ALGORITHMS,
      // Refusing the key ends the connection before authentication.
      hostVerifier: (key) => { finish(null, knownHosts.fingerprint(key)); return false; }
    });
  });
}

module.exports = { presentedFingerprint, setConnector };
