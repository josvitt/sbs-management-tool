package reads

import "testing"

// The switch's refusal comes as snmpx names it, capitalised; the hint that
// the credential may only read must still be given.
func TestNoWriteViewMatchesSwitchRefusals(t *testing.T) {
	for _, e := range []string{"NotWritable: 1.3.6.1.6.3.16.1.4.1.9.5.103.0.0.3.1", "NoAccess: 1.3.6.1.2.1.1.5.0", "AuthorizationError"} {
		if !noWriteView.MatchString(e) {
			t.Errorf("%q: no hint", e)
		}
	}
	if noWriteView.MatchString("WrongValue: 1.3.6.1.2.1.1.5.0") {
		t.Error("a WrongValue is not a missing write view")
	}
}
