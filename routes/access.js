'use strict';

/**
 * Sign-in and access (switch-access.js): login banners, the sign-in
 * lockout, idle timeouts, password expiry, sign-in methods and the HTTPS
 * certificates. Every route that changes the switch
 * passes writeHold(), so the collector is not reading while it writes.
 */

const access = require('../switch-access');
const R = require('./lib/settings-route');

// The refusals switch-access.js words as the operator's mistake (a 400).
const USER_ERROR = /must be|is \d+ to \d+|\(off\) or \d+ to \d+|is shown only|Enter a|two letters|at most|is the one HTTPS uses|Paste the public key|private key|cut off|already has a key|has no key|ECDSA keys|Paste the certificate|not a certificate the app|different key|Nothing to change|Keep at least one|Unknown SSH algorithm|listed once|kind must be|Turn SSH on first|already the switch's own|presents a different key/;
const writeRoute = (app, path, what, fn, session) => R.writeRoute(app, 'access', path, what, fn, USER_ERROR, session);

module.exports = function register(app) {
  R.readRoute(app, '/api/access/status', (s) => access.readAccess(s));

  // { banner: 'motd' | 'login' | 'exec', text } ('' clears it)
  writeRoute(app, '/api/access/banner', 'Banner set', (s, b) => access.setBannerText(s, b.banner, b.text));
  // { banner, way: 'ssh' | 'telnet' | 'console', on }
  writeRoute(app, '/api/access/banner/show', 'Banner shown or hidden', (s, b) => access.setBannerShown(s, b.banner, b.way, !!b.on));
  // { on, attempts?, withinSec?, blockSec? }
  writeRoute(app, '/api/access/lockout', 'Sign-in lockout set', (s, b) =>
    access.setLockout(s, { on: !!b.on, attempts: b.attempts, withinSec: b.withinSec, blockSec: b.blockSec }));
  // { setting: a key of SIGNIN (consoleIdleSec, sshIdleSec, ..., passwordDays, delaySec), value } (0 turns it off)
  writeRoute(app, '/api/access/signin', 'Sign-in setting set', (s, b) => access.setSignInSetting(s, b.setting, b.value));
  writeRoute(app, '/api/access/lockout/end', 'Sign-in block ended', (s) => access.endBlock(s));
  // { id, commonName, organization?, unit?, locality?, state?, country?, days, keyBits, inUse? }.
  // Making a key takes the switch seconds: one try, a long wait, so it is
  // never asked twice.
  writeRoute(app, '/api/access/certificate', 'HTTPS certificate made', (s, b) => access.generateCertificate(s, R.pick(b,
    ['id', 'commonName', 'organization', 'unit', 'locality', 'state', 'country', 'days', 'keyBits', 'inUse'])), { timeout: 30000, retries: 0 });

  // { id, commonName, organization?, unit?, locality?, state?, country? }:
  // a signing request for the slot's key; the reply carries its PEM.
  writeRoute(app, '/api/access/certificate/request', 'Certificate signing request made', (s, b) => access.makeCertificateRequest(s, R.pick(b,
    ['id', 'commonName', 'organization', 'unit', 'locality', 'state', 'country'])), { timeout: 30000, retries: 0 });
  // { id, certificate: PEM text, inUse? }: a certificate a CA signed for that slot's key
  writeRoute(app, '/api/access/certificate/import', 'Signed certificate installed', (s, b) => access.importCertificate(s, R.pick(b,
    ['id', 'certificate', 'inUse'])), { timeout: 30000, retries: 0 });

  // { kind: 'mac' | 'enc' | 'kex' | 'hostkey', list: [names, in order] }
  writeRoute(app, '/api/access/ssh-algorithms', 'SSH server algorithms set', (s, b) => access.setSshAlgorithms(s, b.kind, b.list));

  // { action: 'new' | 'default' }: a new RSA host key, or back to the
  // switch's own. The app then reads the presented key over SSH (no sign-in)
  // and trusts it. Making a key takes the switch seconds: one try, long wait.
  writeRoute(app, '/api/access/ssh-host-key', 'SSH host key replaced', (s, b) =>
    access.replaceSshHostKey(s, { action: b.action, host: b.target && b.target.host }), { timeout: 30000, retries: 0 });

  // { user, key }: an OpenSSH public key line
  writeRoute(app, '/api/access/ssh-key', 'SSH key added', (s, b) => access.addSshKey(s, b.user, b.key));
  // { user }
  writeRoute(app, '/api/access/ssh-key/delete', 'SSH key deleted', (s, b) => access.deleteSshKey(s, b.user));
  // { option: 'keyAuth' | 'keyAlone', on }
  writeRoute(app, '/api/access/ssh-key/option', 'SSH key sign-in set', (s, b) => access.setSshKeyOption(s, b.option, !!b.on));
};
