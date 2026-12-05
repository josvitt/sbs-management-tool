package snmpx

import "testing"

func TestNodeOID(t *testing.T) {
	for in, want := range map[string]string{
		"1.3.6.1.6.1.1":    "1.3.6.1.6.1.1",
		"2.5.4":            "2.5.4",
		"2.39":             "2.39",
		"2.7858.3.1.6.1.1": "198.18.3.1.6.1.1",
		"2.40":             "3.0",
	} {
		if got := nodeOID(in); got != want {
			t.Errorf("nodeOID(%q) = %q, want %q", in, got, want)
		}
	}
}
