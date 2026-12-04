'use strict';

/**
 * The SSH algorithms the app's own terminal (routes/terminal.js) offers a
 * switch, by ssh2's names. switch-access.js checks a change to the switch's
 * SSH server algorithms against this list, so the app is never left with no
 * algorithm in common with the switch it manages.
 */

// Strongest first; every algorithm the list offered before is still offered.
// SSH picks the client's FIRST choice the switch also supports, so a switch
// that only speaks the old suites still connects, and one that speaks modern
// suites is no longer talked down to SHA-1 / CBC / ssh-rsa. The
// legacy entries stay because older Cisco firmware may offer nothing else
// (modern ssh2 drops them by default).
const APP_SSH_ALGORITHMS = {
  kex: [
    'curve25519-sha256', 'curve25519-sha256@libssh.org',
    'ecdh-sha2-nistp256', 'ecdh-sha2-nistp384', 'ecdh-sha2-nistp521',
    'diffie-hellman-group-exchange-sha256',
    'diffie-hellman-group14-sha256',
    // The C1200/C1300's strongest (rlSshServerAlgorithmsKex 1), so a switch
    // with the SHA-1 exchange turned off still lets the app in.
    'diffie-hellman-group16-sha512',
    // legacy
    'diffie-hellman-group14-sha1',
    'diffie-hellman-group-exchange-sha1',
    'diffie-hellman-group1-sha1'
  ],
  cipher: [
    'aes128-gcm@openssh.com', 'aes256-gcm@openssh.com', 'chacha20-poly1305@openssh.com',
    'aes128-ctr', 'aes192-ctr', 'aes256-ctr',
    // legacy
    'aes128-cbc', 'aes192-cbc', 'aes256-cbc',
    '3des-cbc'
  ],
  serverHostKey: [
    'ssh-ed25519', 'ecdsa-sha2-nistp256', 'rsa-sha2-512', 'rsa-sha2-256',
    // legacy
    'ssh-rsa', 'ssh-dss'
  ],
  hmac: [
    'hmac-sha2-256-etm@openssh.com', 'hmac-sha2-512-etm@openssh.com',
    'hmac-sha2-256', 'hmac-sha2-512',
    // legacy
    'hmac-sha1', 'hmac-md5'
  ]
};

module.exports = { APP_SSH_ALGORITHMS };
