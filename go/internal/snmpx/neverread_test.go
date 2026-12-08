package snmpx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The NEVER_READ guard (rules/never-read.json): no request the app makes
// reads rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm, whose read
// crashed .253 (docs/SWITCH-NOTES.md).
func TestNoRequestReadsAnObjectThatCrashedASwitch(t *testing.T) {
	dir, _ := os.Getwd()
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "rules", "never-read.json")); err == nil {
			break
		}
		if filepath.Dir(dir) == dir {
			t.Fatal("no rules/never-read.json above the test")
		}
	}
	if err := LoadRules(dir); err != nil {
		t.Fatal(err)
	}
	const v = "1.3.6.1.4.1.9.6.1.101"
	keys, prints := v+".78.2.3.1", v+".78.2.5.1"
	const joe = ".3.106.111.101"
	algorithm := prints + ".2"

	// A GET that names the column is refused before it is sent.
	if r := neverReadHit([]string{v + ".1.0", algorithm + joe + ".0"}); r == nil || r.Name != "rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm" {
		t.Errorf("the column read: %v", r)
	}
	if _, err := (&Session{}).Get([]string{algorithm + joe + ".1"}); err == nil || !strings.Contains(err.Error(), "never reads") {
		t.Errorf("Get: %v", err)
	}
	for _, o := range []string{prints + ".4" + joe + ".0", prints + ".1" + joe + ".0", keys + ".4" + joe + ".2"} {
		if r := neverReadHit([]string{o}); r != nil {
			t.Errorf("%s refused", o)
		}
	}
	// A walk that would step into it starts after it instead: from the key
	// table's last column through the fingerprint's user name.
	for _, o := range []string{keys + ".4" + joe + ".2", prints, prints + ".1" + joe + ".1", algorithm} {
		if n := neverReadNext(o); n != prints+".4" {
			t.Errorf("next from %s: %s", o, n)
		}
	}
	for _, o := range []string{keys + ".3" + joe + ".2", prints + ".4", v + ".78.2.6.1.1.1"} {
		if n := neverReadNext(o); n != o {
			t.Errorf("next from %s moved to %s", o, n)
		}
	}
	// Near it, a bulk read asks for one row at a time.
	if !neverReadNear(v+".78.2.2.1.3.1.0") || !neverReadNear(keys+".3") || neverReadNear(prints+".4") || neverReadNear(v+".79") {
		t.Error("near")
	}
}
