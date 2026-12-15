package api

import (
	"os"
	"strings"
	"testing"
)

// A name that merely starts with this computer's name is a DNS-rebinding
// door: "<name>.attacker.example" can be pointed at 127.0.0.1 by its owner.
func TestHostGuardRefusesRebindableNames(t *testing.T) {
	me, err := os.Hostname()
	if err != nil || me == "" {
		t.Skip("no hostname")
	}
	me = strings.ToLower(me)
	for _, h := range []string{
		me + ".attacker.example",
		me + ".attacker.example:3000",
		me + ".local.attacker.example",
		me + ".lan.evil.com",
		me + "x.local",
		"x" + me,
	} {
		if isAllowedHost(h) {
			t.Errorf("Host %q was accepted", h)
		}
	}
	for _, h := range []string{
		me, me + ":3000", me + ".local", me + ".lan:3000", me + ".home.arpa",
		"localhost:3000", "127.0.0.1:3000", "[::1]:3000", "192.168.1.5",
	} {
		if !isAllowedHost(h) {
			t.Errorf("Host %q was refused", h)
		}
	}
}

func TestHostGuardTakesExtraNamesFromEnv(t *testing.T) {
	t.Setenv("SBS_ALLOWED_HOSTS", "switches.example.com, other.lan")
	if !isAllowedHost("switches.example.com:3000") || !isAllowedHost("OTHER.LAN") {
		t.Error("a name in SBS_ALLOWED_HOSTS was refused")
	}
	if isAllowedHost("evil.switches.example.com") {
		t.Error("a name under an SBS_ALLOWED_HOSTS entry was accepted")
	}
}
