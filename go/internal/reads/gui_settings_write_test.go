package reads

import (
	"strings"
	"testing"
)

// The STP Status & Global Settings writes against the recording of .253:
// what each sends, the timers' 802.1D rule checked before anything is
// sent, and the read-back.
func TestStpGlobalWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	cases := []struct {
		body M
		want string
	}{
		{M{"loopbackGuard": true}, rlStp + ".25.0=1"},
		{M{"filterBpdu": true}, rlStp + ".21.0=1"},
		{M{"pathCost": "short"}, dot1d + ".18.0=1"},
		{M{"helloTime": 3}, dot1d + ".13.0=300"},
		{M{"maxAge": 18, "forwardDelay": 12}, dot1d + ".12.0=1800 " + dot1d + ".14.0=1200"},
	}
	for _, c := range cases {
		out, err := r.SetStpGlobal(c.body)
		if err != nil {
			t.Fatalf("%v: %v", c.body, err)
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%v sent %q, want %q", c.body, got, c.want)
		}
		for k, v := range c.body {
			if !jsSame(out[k], v) && Number(out[k]) != Number(v) {
				t.Errorf("%v read back %v = %v", c.body, k, out[k])
			}
		}
	}
	// Hello 3 s, Max Age 18 s, Forward Delay 12 s now. 2 x (12 - 1) = 22
	// >= 18 >= 2 x (3 + 1) = 8.
	for _, bad := range []M{
		{"maxAge": 30},         // > 2 x (12 - 1)
		{"helloTime": 10},      // 18 < 2 x 11
		{"forwardDelay": 4},    // 18 > 2 x 3
		{"helloTime": 0},       // range
		{"maxAge": 41},         // range
		{"pathCost": "medium"}, // not a choice
		{},                     // nothing
	} {
		if _, err := r.SetStpGlobal(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a refused change sent %q", got)
	}
	d, err := r.ReadStp()
	if err != nil {
		t.Fatal(err)
	}
	m := d.(M)
	tm := m["timers"].(M)
	if m["loopbackGuard"] != true || m["filterBpdu"] != true || m["pathCost"] != "short" ||
		Number(tm["helloTime"]) != 3 || Number(tm["maxAge"]) != 18 || Number(tm["forwardDelay"]) != 12 {
		t.Errorf("read %v %v %v %v", m["loopbackGuard"], m["filterBpdu"], m["pathCost"], tm)
	}
}

func TestStpTimersFit(t *testing.T) {
	if why := StpTimersFit(2, 20, 15); why != "" {
		t.Errorf("the defaults do not fit: %s", why)
	}
	if why := StpTimersFit(2, 20, 10); !strings.Contains(why, "at most 18") {
		t.Errorf("max age over the forward delay: %q", why)
	}
	if why := StpTimersFit(10, 20, 15); !strings.Contains(why, "at least 22") {
		t.Errorf("max age under the hello time: %q", why)
	}
}

// Root guard and BPDU handling on one port (rldot1dStpPortTable columns 9
// and 4, indexed by bridge port).
func TestStpPortGuards(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetStpPort(4, M{"rootGuard": true, "bpduHandling": "filtering"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 2 || got[0] != rlStpPort+".9.4=1" || got[1] != rlStpPort+".4.4=1" {
		t.Errorf("sent %q", got)
	}
	if _, err := r.SetStpPort(4, M{"bpduHandling": "global"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != rlStpPort+".4.4=2" {
		t.Errorf("sent %q", got)
	}
	if _, err := r.SetStpPort(4, M{"bpduHandling": "drop"}); err == nil {
		t.Error("an unknown BPDU handling was taken")
	}
	d, _ := r.ReadStp()
	for _, p := range d.(M)["ports"].(L) {
		pm := p.(M)
		if Number(pm["port"]) == 4 && (pm["rootGuard"] != true || pm["bpduHandling"] != "global") {
			t.Errorf("port 4 reads %v", pm)
		}
	}
}

// The LLDP Properties page's writes: one PDU, the fast start count as a
// Gauge (Unsigned32), and Transmit Delay held to a quarter of the
// interval before anything is sent.
func TestLldpGlobalWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	out, err := r.SetLldpGlobal(M{"txInterval": 60, "holdMultiplier": 3, "reinitDelay": 4, "txDelay": 10, "notifyInterval": 30,
		"frames": "flooding", "chassisId": "hostName", "medFastStart": 5})
	if err != nil {
		t.Fatal(err)
	}
	got := sent(sw)
	want := V + ".110.1.1.3.0=2 " + V + ".110.1.1.5.0=7 " + lldpConfig + ".1.0=60 " + lldpConfig + ".5.0=30 " + lldpConfig + ".2.0=3 " +
		lldpConfig + ".3.0=4 " + lldpConfig + ".4.0=10 " + lldpMedFastStart + "=5"
	if len(got) != 1 || got[0] != want {
		t.Errorf("sent %q\nwant %q", got, want)
	}
	if out["frames"] != "flooding" || out["chassisId"] != "hostName" || Number(out["medFastStart"]) != 5 || Number(out["txDelay"]) != 10 {
		t.Errorf("read back %v", out)
	}
	for _, bad := range []M{{"txDelay": 16}, {"txInterval": 36}, {"holdMultiplier": 11}, {"txInterval": 4}, {"frames": "drop"}, {"chassisId": "ip"}, {}} {
		if _, err := r.SetLldpGlobal(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a refused change sent %q", got)
	}
	d, err := r.ReadPorts()
	if err != nil {
		t.Fatal(err)
	}
	l := d.(M)["lldp"].(M)
	if Number(l["txInterval"]) != 60 || l["frames"] != "flooding" || l["chassisId"] != "hostName" || Number(l["medFastStart"]) != 5 {
		t.Errorf("ReadPorts lldp %v", l)
	}
}
