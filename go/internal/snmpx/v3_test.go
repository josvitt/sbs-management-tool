package snmpx

import "testing"

// The security level and the refusals follow snmp-core.js v3SecurityOf and
// snmp-crypto.js, word for word.
func TestV3Security(t *testing.T) {
	cases := []struct {
		v3   map[string]any
		want string // level, or the error
	}{
		{map[string]any{"username": "u"}, "authNoPriv"},
		{map[string]any{"username": "u", "level": "noAuthNoPriv"}, "noAuthNoPriv"},
		{map[string]any{"username": "u", "level": "authPriv"}, "authPriv"},
		{map[string]any{"username": "u", "authProtocol": "none", "privProtocol": "aes128"}, "Privacy requires authentication: choose an authentication method, or set privacy to None."},
		{map[string]any{"username": "u", "authProtocol": "SHA-256", "privProtocol": "AES_256"}, "authPriv"},
	}
	for _, c := range cases {
		_, _, level, err := v3Security(v3From(c.v3))
		got := level
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%v: %q, want %q", c.v3, got, c.want)
		}
	}
	for _, c := range []struct {
		v3   map[string]any
		want string
	}{
		{map[string]any{}, "SNMPv3 requires a username."},
		{map[string]any{"username": "u", "authProtocol": "md5"}, "An authentication password is required for MD5."},
		{map[string]any{"username": "u", "authProtocol": "sha", "authKey": "k", "privProtocol": "aes256"}, "A privacy password is required when privacy is enabled."},
		{map[string]any{"username": "u", "authProtocol": "sha3", "authKey": "k"}, "Unsupported authentication method: sha3. Supported: " + authLabels + "."},
		{map[string]any{"username": "u", "authProtocol": "sha", "authKey": "k", "privProtocol": "des", "privKey": "p"}, "DES is not available in this Node build (OpenSSL 3 removed it from the default provider). Use AES-128 or stronger."},
	} {
		_, err := Open(TargetFrom(map[string]any{"host": "127.0.0.1", "version": "3", "v3": c.v3}))
		if err == nil || err.Error() != c.want {
			t.Errorf("%v: %v, want %q", c.v3, err, c.want)
		}
	}
}
