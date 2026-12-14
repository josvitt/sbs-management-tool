package reads

import (
	"testing"
)

// The per-port DoS filters are encoded as the rows .253 made and read back
// (dos-filters-probe, 14 Dec 2026): one PDU each, "any" as 0.0.0.0/0.0.0.0
// and port 0, the SYN rate in the same PDU as createAndGo.
func TestTheDosFiltersSendTheProbedRows(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	deny, rate := V+".120.8.1.6.4.", V+".120.7.1."
	if err := r.SetVarbinds(I(V+".120.1.0", 2)); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	cases := []struct {
		body M
		want string
	}{
		{M{"ifIndex": 4.0, "kind": "syn", "ip": "192.0.2.10", "mask": "255.255.255.255", "port": 80.0}, deny + "1.192.0.2.10.255.255.255.255.80=4"},
		{M{"ifIndex": 4.0, "kind": "syn", "ip": "any", "port": "any"}, deny + "1.0.0.0.0.0.0.0.0.0=4"},
		{M{"ifIndex": 4.0, "kind": "icmp", "ip": "192.0.2.0", "mask": "255.255.255.0"}, deny + "2.192.0.2.0.255.255.255.0.0=4"},
		{M{"ifIndex": 4.0, "kind": "fragmented", "ip": "", "port": 80.0}, deny + "3.0.0.0.0.0.0.0.0.0=4"},
		{M{"ifIndex": 4.0, "kind": "rate", "ip": "192.0.2.20", "rate": 300.0}, rate + "4.4.192.0.2.20.255.255.255.255=300 " + rate + "6.4.192.0.2.20.255.255.255.255=4"},
	}
	for _, c := range cases {
		out, err := r.AddDosFilter(c.body)
		if err != nil {
			t.Errorf("%v: %v", c.body, err)
			continue
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%v sent %q, want %q", c.body, got, c.want)
		}
		if out["via"] != "createAndGo" {
			t.Errorf("%v: via %v", c.body, out["via"])
		}
		if _, err := r.RemoveDosFilter(c.body); err != nil {
			t.Errorf("remove %v: %v", c.body, err)
		}
		sent(sw)
	}
}

// Bad bodies never reach the switch, and neither does a filter while DoS
// prevention leaves out per-port rules.
func TestBadDosFiltersAreRefusedBeforeTheSwitch(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if err := r.SetVarbinds(I(V+".120.1.0", 2)); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	for _, b := range []M{
		{"ifIndex": 4.0, "kind": "udp"},
		{"ifIndex": 0.0, "kind": "icmp"},
		{"ifIndex": 4.0, "kind": "icmp", "ip": "192.0.2.300"},
		{"ifIndex": 4.0, "kind": "icmp", "ip": "192.0.2.0", "mask": "255.0.255.0"},
		{"ifIndex": 4.0, "kind": "syn", "port": 65536.0},
		{"ifIndex": 4.0, "kind": "rate", "rate": 198.0},
		{"ifIndex": 4.0, "kind": "rate", "rate": 1001.0},
	} {
		if _, err := r.AddDosFilter(b); err == nil {
			t.Errorf("%v was taken", b)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%v reached the switch: %q", b, got)
		}
	}
	for _, mode := range []int{1, 3} {
		if err := r.SetVarbinds(I(V+".120.1.0", mode)); err != nil {
			t.Fatal(err)
		}
		sent(sw)
		if _, err := r.AddDosFilter(M{"ifIndex": 4.0, "kind": "icmp"}); err == nil {
			t.Errorf("mode %d: a filter was taken", mode)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("mode %d: reached the switch: %q", mode, got)
		}
	}
}
