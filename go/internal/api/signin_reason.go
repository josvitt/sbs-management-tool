package api

import (
	"errors"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Why a switch did not answer the add-switch check, in words that say what
// to fix. SNMPv3 says why it refused (the user, the authentication or the
// privacy is wrong). SNMPv1 and v2c say nothing to a wrong community, which
// looks just like a wrong address; so the app knocks on the switch’s own
// web and SSH ports: an answer there, even a refusal, means the address is
// right and SNMP is what to check.

// v3Refusals are gosnmp's report errors, by what the person should fix.
var v3Refusals = []struct{ said, why string }{
	{"unknown username", "The switch has no SNMPv3 user by that name. Check the user name, or add the user in the switch’s own web page, under SNMP > Users."},
	{"wrong digest", "The switch knows the user, but the authentication password or method is wrong."},
	{"decryption error", "The switch knows the user, but the privacy password or method is wrong."},
	{"unknown security level", "That user is not set up for this security level. Pick the level the user has on the switch."},
	{"not in time window", "The switch’s SNMPv3 clock check failed. Try again; if it keeps failing, restart the app."},
}

// knockPorts are the switch’s management ports the app tries, in order.
var knockPorts = []int{443, 80, 22, 23}

// knockWait is how long each knock waits; knockDial makes the knock.
var (
	knockWait = 1500 * time.Millisecond
	knockDial = net.DialTimeout
)

// hostAnswers says whether anything at host answers on a management port:
// a connection, or a refusal (the host is there, the port is shut).
func hostAnswers(host string) bool {
	// All ports at once, so a host that answers nothing costs one wait.
	got := make(chan bool, len(knockPorts))
	for _, p := range knockPorts {
		go func(p int) {
			c, err := knockDial("tcp", net.JoinHostPort(host, strconv.Itoa(p)), knockWait)
			if err == nil {
				c.Close()
			}
			got <- err == nil || isRefused(err)
		}(p)
	}
	for range knockPorts {
		if <-got {
			return true
		}
	}
	return false
}

// signInReason is the sentence the add-switch form shows when the check
// failed with err (the probe's error text).
func signInReason(host string, version any, err string) string {
	low := strings.ToLower(err)
	for _, r := range v3Refusals {
		if strings.Contains(low, r.said) {
			return r.why
		}
	}
	// The address sent back "port closed" for SNMP (ICMP port unreachable).
	// Windows reports that on a UDP socket as a reset (WSAECONNRESET).
	if strings.Contains(low, "connection refused") || strings.Contains(low, "forcibly closed by the remote host") {
		return "Something answered at " + host + ", but not SNMP. Turn SNMP on for the switch, or check that " + host + " is the switch’s address."
	}
	if hostAnswers(host) {
		what := "the community"
		if fmt.Sprint(version) == "3" {
			what = "the SNMPv3 user and passwords"
		}
		return "The switch at " + host + " is on the network but did not answer SNMP. Check " + what +
			", that SNMP is turned on, and that the switch lets this computer use SNMP."
	}
	return "Nothing answered at " + host + ". Check the address, that the switch is on, and that this computer can reach it."
}

// isRefused says whether err is a refused connection, on any system.
// Windows calls it WSAECONNREFUSED (10061), which syscall.ECONNREFUSED does
// not match there.
func isRefused(err error) bool {
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var en syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &en) && en == 10061
}
