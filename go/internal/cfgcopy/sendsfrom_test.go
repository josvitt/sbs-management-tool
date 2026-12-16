package cfgcopy

import (
	"net"
	"testing"
)

func TestSendsFrom(t *testing.T) {
	ip := net.ParseIP
	// Lab .254 on 15 Dec 2026: it routes for the PC's own network.
	router := []Iface{
		{ip("192.168.98.254"), ip("255.255.255.240")},
		{ip("192.168.10.1"), ip("255.255.255.0")},
		{ip("192.168.99.254"), ip("255.255.255.252")},
	}
	// Lab .253: one address, reached through a router.
	plain := []Iface{{ip("192.168.98.253"), ip("255.255.255.240")}}
	same := []Iface{{ip("192.168.10.5"), ip("255.255.255.0")}}
	// Lab .253 on 16 Dec 2026 also lists an internal 0.255.255.1 with a
	// mask that takes in every address: no network a PC is on.
	internal := []Iface{{ip("192.168.98.253"), ip("255.255.255.240")}, {ip("0.255.255.1"), ip("0.0.0.0")}, {ip("0.255.255.2"), ip("255.0.0.0")}}
	for _, c := range []struct {
		name, host, local, want string
		ifs                     []Iface
	}{
		{"routing switch sends from its interface on the PC's network", "192.168.98.254", "192.168.10.101", "192.168.10.1", router},
		{"switch behind a router sends from its own address", "192.168.98.253", "192.168.10.101", "", plain},
		{"switch on the PC's network managed by that address", "192.168.10.5", "192.168.10.101", "", same},
		{"an internal 0.x address is never where it sends from", "192.168.98.253", "192.168.10.101", "", internal},
		{"no local address", "192.168.98.254", "", "", router},
		{"PC on none of the switch's networks", "192.168.98.254", "172.16.99.104", "", router},
	} {
		if got := sendsFrom(c.ifs, c.host, c.local); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAsIP(t *testing.T) {
	for _, v := range []any{"255.255.255.0", []byte{255, 255, 255, 0}, net.IPv4(255, 255, 255, 0)} {
		if got := asIP(v); got == nil || got.String() != "255.255.255.0" {
			t.Errorf("asIP(%#v) = %v", v, got)
		}
	}
	if asIP(42) != nil {
		t.Error("asIP(42) should be nil")
	}
}
