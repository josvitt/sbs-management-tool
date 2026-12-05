'use strict';

/**
 * A small SNMPv3 agent (net-snmp's own) with one user for each pair of
 * methods the app offers, answering the system group, for checking a
 * server's SNMPv3 offline (scripts/go-pilot-check.js). The Node server's
 * methods (snmp-crypto.js) are registered with it, so AES-192 and AES-256
 * are there with both key extensions.
 *
 *   const agent = startV3Agent(port); ... agent.users; agent.stop();
 *
 * Every user's passwords are AUTH_KEY and PRIV_KEY.
 */

const snmp = require('net-snmp');
const v3crypto = require('../../snmp-crypto');

const AUTH_KEY = 'auth-pass-1234';
const PRIV_KEY = 'priv-pass-1234';
const METHODS = [['none', 'none'], ['md5', 'none'], ['sha', 'none'], ['sha', 'aes128'], ['sha224', 'aes192'],
  ['sha256', 'aes256'], ['sha384', 'aes192b'], ['sha512', 'aes256b']];

function startV3Agent(port) {
  const agent = snmp.createAgent({ port, address: '127.0.0.1', accessControlModelType: snmp.AccessControlModelType.None }, () => {});
  const users = [];
  for (const [auth, priv] of METHODS) {
    const level = priv !== 'none' ? 'authPriv' : auth !== 'none' ? 'authNoPriv' : 'noAuthNoPriv';
    const user = { name: 'user-' + auth + '-' + priv, level: snmp.SecurityLevel[level] };
    if (auth !== 'none') Object.assign(user, { authProtocol: v3crypto.resolveAuth(auth), authKey: AUTH_KEY });
    if (priv !== 'none') Object.assign(user, { privProtocol: v3crypto.resolvePriv(priv), privKey: PRIV_KEY });
    agent.getAuthorizer().addUser(user);
    users.push({ username: user.name, authProtocol: auth, authKey: AUTH_KEY, privProtocol: priv, privKey: PRIV_KEY });
  }
  const mib = agent.getMib();
  const scalars = [['sysDescr', 1, snmp.ObjectType.OctetString, 'A switch on SNMPv3'], ['sysObjectID', 2, snmp.ObjectType.OID, '1.3.6.1.4.1.9.6.1.90.10.1'],
    ['sysUpTime', 3, snmp.ObjectType.TimeTicks, 123456], ['sysContact', 4, snmp.ObjectType.OctetString, 'lab'],
    ['sysName', 5, snmp.ObjectType.OctetString, 'v3-switch'], ['sysLocation', 6, snmp.ObjectType.OctetString, 'rack 1']];
  for (const [name, n, type, value] of scalars) {
    mib.registerProvider({ name, type: snmp.MibProviderType.Scalar, oid: '1.3.6.1.2.1.1.' + n, scalarType: type, maxAccess: snmp.MaxAccess['read-only'] });
    mib.setScalarValue(name, value);
  }
  return { users, stop: () => agent.close() };
}

module.exports = { startV3Agent, AUTH_KEY, PRIV_KEY };
