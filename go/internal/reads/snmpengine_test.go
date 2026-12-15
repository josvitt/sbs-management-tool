package reads

import (
	"strings"
	"testing"
	"time"
)

// The Engine ID page's writes, as .253 took them (keys-engine-pages, 15 Dec
// 2026): the remote row is made with its ID and createAndGo in one PDU.
func TestRemoteEngineWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	e := V + ".98.1.6.1."
	out, err := r.AddRemoteEngine(M{"address": "192.0.2.50", "engineId": "80000009047362736c616231"})
	if err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 1 || got[0] != e+"3.1.4.192.0.2.50 "+e+"4.1.4.192.0.2.50" {
		t.Fatalf("sent %q", got)
	}
	if out["key"] != "1.4.192.0.2.50" {
		t.Fatalf("key %v", out["key"])
	}
	d, err := r.ReadSnmpEngine()
	if err != nil {
		t.Fatal(err)
	}
	rem := d.(M)["remote"].(L)
	if len(rem) != 1 || rem[0].(M)["address"] != "192.0.2.50" || rem[0].(M)["engineId"] != "80000009047362736C616231" {
		t.Fatalf("read back %v", rem)
	}
}

// A new ID for a remote server: .253 refuses it on the existing row, so the
// row is destroyed and made again with the new ID.
func TestRemoteEngineChangeMakesTheRowAgain(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	e := V + ".98.1.6.1."
	if _, err := r.AddRemoteEngine(M{"address": "192.0.2.50", "engineId": "80000009047362736c616231"}); err != nil {
		t.Fatal(err)
	}
	sw.TakeSets()
	if _, err := r.SetRemoteEngine(M{"key": "1.4.192.0.2.50", "engineId": "80000009047362736c616232"}); err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 2 || got[0] != e+"4.1.4.192.0.2.50" || got[1] != e+"3.1.4.192.0.2.50 "+e+"4.1.4.192.0.2.50" {
		t.Fatalf("sent %q", got)
	}
	if got := r.remoteEngineAt("1.4.192.0.2.50"); got != "80000009047362736C616232" {
		t.Fatalf("read back %v", got)
	}
}

func TestEngineIDChecks(t *testing.T) {
	for _, bad := range []string{"", "0000000000", "ffffffffff", "0000000001", "123", "80000009zz", "8000000904" + "00000000000000000000000000000000000000000000000000000000"} {
		if _, err := engineIDOf(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if b, err := engineIDOf("80:00:00:09:04:73"); err != nil || len(b) != 6 {
		t.Errorf("colons: %v %v", b, err)
	}
}

// The app's own SNMPv3 user is tied to the engine ID: refused outright.
func TestLocalEngineIDRefusedOverV3(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetLocalEngineID("user", "80000009047362736c6162", true); err == nil || !strings.Contains(err.Error(), "cut it off") {
		t.Fatalf("err %v", err)
	}
	if got := sw.TakeSets(); len(got) != 0 {
		t.Fatalf("sent %v", got)
	}
}

// SSH Server Authentication: the recording's two host keys, both the
// switch's own (rlSshServerDefaultKeyFlag 99).
func TestSshHostKeysRead(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	keys := r.readSshHostKeys(99.0)
	if len(keys) != 2 || keys[0].(M)["type"] != "RSA" || keys[1].(M)["type"] != "DSA" ||
		keys[0].(M)["source"] != "Auto Generated" || !strings.HasPrefix(keys[1].(M)["fingerprint"].(string), "MD5:bc:9f") {
		t.Fatalf("keys %v", keys)
	}
	if k := r.readSshHostKeys(1.0); k[1].(M)["source"] != "User Defined" {
		t.Fatalf("flag 1: %v", k)
	}
}

// The DSA key: one SET of rlSshServerRegenerateHostKey = dsa, and the
// fingerprint decides (the recording's never changes, so it fails).
func TestSshDsaKeyWrite(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.ReplaceSshDsaKey("default", func(time.Duration) {}, 1, 1); err == nil || !strings.Contains(err.Error(), "already the switch's own") {
		t.Fatalf("default: %v", err)
	}
	if got := sw.TakeSets(); len(got) != 0 {
		t.Fatalf("default sent %v", got)
	}
	_, err := r.ReplaceSshDsaKey("new", func(time.Duration) {}, 1, 1)
	if err == nil || !strings.Contains(err.Error(), "still lists the old DSA key") {
		t.Fatalf("new: %v", err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".78.2.104.0=2" {
		t.Fatalf("new sent %q", got)
	}
}
