package snmpx

import (
	"errors"
	"strings"

	"github.com/gosnmp/gosnmp"
)

// SNMPv3 (snmp-core.js buildRawSession, snmp-crypto.js): the user, its
// methods and the security level they make. The AES-192 and AES-256 keys
// are extended as Cisco does (Reeder) unless the Blumenthal variant is
// chosen, as in the Node server.

// V3 is a target's v3 object.
type V3 struct {
	Username, AuthProtocol, AuthKey, PrivProtocol, PrivKey, Level string
	authSet, privSet                                              bool
}

func v3From(m map[string]any) *V3 {
	str := func(k string) string { s, _ := m[k].(string); return s }
	v := &V3{Username: str("username"), AuthProtocol: str("authProtocol"), AuthKey: str("authKey"),
		PrivProtocol: str("privProtocol"), PrivKey: str("privKey"), Level: str("level")}
	_, v.authSet = m["authProtocol"]
	_, v.privSet = m["privProtocol"]
	return v
}

func normalise(v, fallback string) string {
	if v == "" {
		v = fallback
	}
	return strings.NewReplacer(" ", "", "\t", "", "_", "", "-", "").Replace(strings.ToLower(v))
}

var authByName = map[string]gosnmp.SnmpV3AuthProtocol{
	"none": gosnmp.NoAuth, "md5": gosnmp.MD5, "sha": gosnmp.SHA, "sha1": gosnmp.SHA, "sha224": gosnmp.SHA224,
	"sha256": gosnmp.SHA256, "sha384": gosnmp.SHA384, "sha512": gosnmp.SHA512,
}

var privByName = map[string]gosnmp.SnmpV3PrivProtocol{
	"none": gosnmp.NoPriv, "aes": gosnmp.AES, "aes128": gosnmp.AES,
	"aes192": gosnmp.AES192C, "aes192r": gosnmp.AES192C, "aes192b": gosnmp.AES192,
	"aes256": gosnmp.AES256C, "aes256r": gosnmp.AES256C, "aes256b": gosnmp.AES256,
}

const (
	authLabels = "None, MD5, SHA (SHA-1), SHA-224, SHA-256, SHA-384, SHA-512"
	privLabels = "None, AES-128, AES-192, AES-256, AES-192 (Blumenthal key extension), AES-256 (Blumenthal key extension)"
)

// v3Security is snmp-core.js v3SecurityOf with snmp-crypto.js
// securityLevelFor: the methods, and the level they make.
func v3Security(v *V3) (auth, priv, level string, err error) {
	auth = v.AuthProtocol
	if !v.authSet {
		auth = "sha"
		if v.Level == "noAuthNoPriv" {
			auth = "none"
		}
	}
	priv = v.PrivProtocol
	if !v.privSet {
		priv = "none"
		if v.Level == "authPriv" {
			priv = "aes128"
		}
	}
	a, p := normalise(auth, "none") != "none", normalise(priv, "none") != "none"
	switch {
	case !a && p:
		return "", "", "", errors.New("Privacy requires authentication: choose an authentication method, or set privacy to None.")
	case a && p:
		level = "authPriv"
	case a:
		level = "authNoPriv"
	default:
		level = "noAuthNoPriv"
	}
	return auth, priv, level, nil
}

// v3Params fills in a session's v3 user, or says why it cannot.
func v3Params(g *gosnmp.GoSNMP, v *V3) error {
	if v == nil || v.Username == "" {
		return errors.New("SNMPv3 requires a username.")
	}
	authName, privName, level, err := v3Security(v)
	if err != nil {
		return err
	}
	usm := &gosnmp.UsmSecurityParameters{UserName: v.Username, AuthenticationProtocol: gosnmp.NoAuth, PrivacyProtocol: gosnmp.NoPriv}
	g.MsgFlags = gosnmp.NoAuthNoPriv
	if level != "noAuthNoPriv" {
		p, ok := authByName[normalise(authName, "none")]
		if !ok {
			return errors.New("Unsupported authentication method: " + authName + ". Supported: " + authLabels + ".")
		}
		if v.AuthKey == "" {
			return errors.New("An authentication password is required for " + strings.ToUpper(authName) + ".")
		}
		usm.AuthenticationProtocol, usm.AuthenticationPassphrase = p, v.AuthKey
		g.MsgFlags = gosnmp.AuthNoPriv
	}
	if level == "authPriv" {
		key := normalise(privName, "none")
		if key == "des" {
			// As the Node server, whose OpenSSL 3 build has no DES.
			return errors.New("DES is not available in this Node build (OpenSSL 3 removed it from the default provider). Use AES-128 or stronger.")
		}
		p, ok := privByName[key]
		if !ok {
			return errors.New("Unsupported privacy method: " + privName + ". Supported: " + privLabels + ".")
		}
		if v.PrivKey == "" {
			return errors.New("A privacy password is required when privacy is enabled.")
		}
		usm.PrivacyProtocol, usm.PrivacyPassphrase = p, v.PrivKey
		g.MsgFlags = gosnmp.AuthPriv
	}
	g.Version = gosnmp.Version3
	g.SecurityModel = gosnmp.UserSecurityModel
	g.SecurityParameters = usm
	return nil
}

// V3Level is the level a request's v3 settings make (snmp-core.js
// v3SecurityOf(target.v3).level), or the error securityLevelFor throws.
func V3Level(m map[string]any) (string, error) {
	_, _, level, err := v3Security(v3From(m))
	return level, err
}
