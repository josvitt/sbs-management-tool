package api

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSignInReasonNamesWhatToFix(t *testing.T) {
	// SNMPv3 refusals say which part is wrong, without knocking.
	for err, want := range map[string]string{
		"unknown username": "no SNMPv3 user by that name",
		"wrong digest":     "authentication password or method is wrong",
		"decryption error": "privacy password or method is wrong",
	} {
		if got := signInReason("192.0.2.1", "3", err); !strings.Contains(got, want) {
			t.Errorf("%s: %q", err, got)
		}
	}

	// SNMP's port shut at the address: the host is there, SNMP is off.
	if got := signInReason("192.0.2.1", "2c", "error reading from socket: read udp 127.0.0.1:1->127.0.0.1:161: recvfrom: connection refused"); !strings.Contains(got, "but not SNMP. Turn SNMP on") {
		t.Errorf("port closed: %q", got)
	}

	// A host that answers on a management port (here a listener; a refusal
	// counts too) is on the network: SNMP is what to check.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	old := knockPorts
	knockPorts = []int{port}
	defer func() { knockPorts = old }()
	got := signInReason("127.0.0.1", "2c", "Request timed out")
	if !strings.Contains(got, "is on the network but did not answer SNMP. Check the community") {
		t.Errorf("host up: %q", got)
	}

	// A port nothing listens on is refused at once: still a host that is up.
	l2, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := l2.Addr().(*net.TCPAddr).Port
	l2.Close()
	knockPorts = []int{closed}
	if got := signInReason("127.0.0.1", "3", "Request timed out"); !strings.Contains(got, "Check the SNMPv3 user and passwords") {
		t.Errorf("refused port: %q", got)
	}

	// Nothing answering at all: the address is what to check.
	oldDial := knockDial
	knockDial = func(_, _ string, _ time.Duration) (net.Conn, error) { return nil, os.ErrDeadlineExceeded }
	defer func() { knockDial = oldDial }()
	if got := signInReason("192.0.2.1", "2c", "Request timed out"); !strings.HasPrefix(got, "Nothing answered at 192.0.2.1.") {
		t.Errorf("nothing there: %q", got)
	}
}
