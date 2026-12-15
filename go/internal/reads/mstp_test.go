package reads

import (
	"strings"
	"testing"
	"time"
)

func TestVlanRanges(t *testing.T) {
	v, err := ParseVlanRanges(" 5-7, 1,3,6 ")
	if err != nil || VlanRanges(v) != "1,3,5-7" {
		t.Errorf("%v %v", v, err)
	}
	for _, bad := range []string{"", "0", "4095", "7-5", "a", "1,,x"} {
		if _, err := ParseVlanRanges(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := BridgeIDText([]byte{0x80, 0, 0, 0, 0x5e, 0, 0x53, 1}); got != "32768-00:00:5e:00:53:01" {
		t.Errorf("bridge id %v", got)
	}
}

func mstpOf(t *testing.T, r *R) M {
	t.Helper()
	v, err := r.ReadStp()
	if err != nil {
		t.Fatal(err)
	}
	return v.(M)["mstp"].(M)
}

func TestMstpReadsAndWritesTheRecording(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	defer func(w time.Duration) { MstpWait = w }(MstpWait)
	MstpWait = 10 * time.Millisecond
	m := mstpOf(t, r)
	if m["name"] != "00:00:5e:00:53:01" || m["revision"] != 0.0 || m["maxHops"] != 20.0 || m["istMaster"] != "32768-00:00:5e:00:53:01" {
		t.Errorf("region %v", m)
	}
	if l := m["instances"].(L); len(l) != 0 {
		t.Errorf("instances %v", l)
	}
	if _, err := r.SetMstpProperties(M{"name": "lab", "revision": 3, "maxHops": 12}); err != nil {
		t.Fatal(err)
	}
	got := sent(sw)
	if len(got) != 4 || got[0] != V+".57.6.13.0=2" || !strings.HasSuffix(got[1], V+".57.6.12.0=3") || got[2] != V+".57.6.13.0=1" || got[3] != V+".57.6.3.0=12" {
		t.Errorf("properties %q", got)
	}
	if m := mstpOf(t, r); m["name"] != "lab" || m["revision"] != 3.0 || m["maxHops"] != 12.0 {
		t.Errorf("region now %v", m)
	}
	if _, err := r.MapMstpVlans(M{"instance": 5, "vlans": "10-11"}); err != nil {
		t.Fatal(err)
	}
	got = sent(sw)
	want := []string{V + ".57.6.18.1.3.5=4", V + ".57.6.13.0=2", V + ".57.6.6.1.3.10=5 " + V + ".57.6.6.1.3.11=5", V + ".57.6.13.0=1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("map %q", got)
	}
	in := mstpOf(t, r)["instances"].(L)
	if len(in) != 1 || in[0].(M)["id"] != 5 || in[0].(M)["internal"] != 1 || in[0].(M)["vlans"] != "10-11" || in[0].(M)["priority"] != 32768.0 || len(in[0].(M)["ports"].(L)) == 0 {
		t.Fatalf("instances %v", in)
	}
	if _, err := r.SetMstpInstancePriority(5, 4096); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".57.6.1.1.12.5=4096" {
		t.Errorf("priority %q", got)
	}
	port := in[0].(M)["ports"].(L)[0].(M)["port"].(int)
	if _, err := r.SetMstpInstancePort(M{"instance": 5, "port": port, "priority": 32, "adminCost": 20000}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || !strings.Contains(got[0], ".57.6.2.1.3.5.") || !strings.Contains(got[0], "=20000") {
		t.Errorf("port %q", got)
	}
	if _, err := r.UnmapMstpVlans(M{"instance": 5, "vlans": "10"}); err != nil {
		t.Fatal(err)
	}
	if in := mstpOf(t, r)["instances"].(L); len(in) != 1 || in[0].(M)["vlans"] != "11" {
		t.Fatalf("after one out %v", in)
	}
	sent(sw)
	if _, err := r.UnmapMstpVlans(M{"instance": 5}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); got[len(got)-1] != V+".57.6.18.1.3.5=6" {
		t.Errorf("unmap all %q", got)
	}
	if in := mstpOf(t, r)["instances"].(L); len(in) != 0 {
		t.Errorf("instance left %v", in)
	}
	for _, bad := range []M{{"name": strings.Repeat("x", 33)}, {"revision": 70000}, {"maxHops": 41}, {}} {
		if _, err := r.SetMstpProperties(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := r.MapMstpVlans(M{"instance": 0, "vlans": "10"}); err == nil {
		t.Error("instance 0 accepted")
	}
}
