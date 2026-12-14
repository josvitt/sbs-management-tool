package reads

import (
	"strings"
	"testing"
)

func TestMacTablesReadTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadMacTables()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	a := m["aging"].(M)
	if a["seconds"] != 300.0 || a["min"] != 10.0 || a["max"] != 375.0 {
		t.Errorf("aging %v", a)
	}
	if l := m["reserved"].(L); len(l) != 0 {
		t.Errorf("reserved %v", l)
	}
}

func TestReservedIndexDecoding(t *testing.T) {
	ix := []int{1, 128, 194, 0, 0, 15, 2, 0, 0, 0, 136, 204}
	mac, encap, proto, ok := reservedOfIndex(ix)
	if !ok || mac != "01:80:c2:00:00:0f" || encap != 2 || reservedProtocol(encap, proto) != "0x88cc" {
		t.Errorf("%v %v %v %v", mac, encap, proto, ok)
	}
	if p := reservedProtocol(3, []int{66, 66, 0, 0, 0}); p != "0x4242" {
		t.Errorf("llc first %v", p)
	}
	// With a length byte before the five protocol bytes.
	_, encap, proto, ok = reservedOfIndex([]int{1, 128, 194, 0, 0, 15, 4, 5, 0, 0, 12, 32, 0})
	if !ok || encap != 4 || reservedProtocol(encap, proto) != "0x00000c2000" {
		t.Errorf("snap %v %v %v", encap, proto, ok)
	}
	if _, _, _, ok = reservedOfIndex([]int{1, 128, 194, 0, 0, 15, 1, 0, 0, 0, 0, 0}); !ok {
		t.Error("all")
	}
}

func TestMacTablesWritesSendOnePDUEach(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetAgingTime(120); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != "1.3.6.1.2.1.17.4.2.0=120" {
		t.Errorf("aging %q", got)
	}
	for _, bad := range []any{9, 376, 12.5, "x"} {
		if _, err := r.SetAgingTime(bad); err == nil {
			t.Errorf("aging %v accepted", bad)
		}
	}
	add := M{"mac": "01:80:C2:00:00:0F", "frameType": "ethernet-v2", "protocol": "0x88cc", "action": "discard"}
	if _, err := r.AddReserved(add); err != nil {
		t.Fatal(err)
	}
	ix := "1.128.194.0.0.15.2.136.204.0.0.0"
	if got := sent(sw); len(got) != 1 || got[0] != V+".144.1.1.4."+ix+"=2 "+V+".144.1.1.5."+ix+"=4" {
		t.Errorf("add %q", got)
	}
	l := r.readReserved()
	if len(l) != 1 || l[0].(M)["protocol"] != "0x88cc" || l[0].(M)["action"] != "discard" || l[0].(M)["frameType"] != "ethernet-v2" {
		t.Fatalf("read back %v", l)
	}
	if _, err := r.AddReserved(add); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second add: %v", err)
	}
	add["action"] = "bridge"
	if _, err := r.SetReservedAction(add); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".144.1.1.4."+ix+"=1" {
		t.Errorf("change %q", got)
	}
	if _, err := r.DeleteReserved(M{"mac": "01:80:c2:00:00:0f", "frameType": "ethernet-v2", "protocol": "88CC"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".144.1.1.5."+ix+"=6" {
		t.Errorf("delete %q", got)
	}
	if _, err := r.AddReserved(M{"mac": "01:80:c2:00:00:21", "frameType": "all", "action": "bridge"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || !strings.Contains(got[0], ".144.1.1.5.1.128.194.0.0.33.1.0.0.0.0.0=4") {
		t.Errorf("all %q", got)
	}
	for _, bad := range []M{
		{"mac": "01:80:c2:00:00:30", "action": "bridge"},
		{"mac": "00:11:22:33:44:55", "action": "bridge"},
		{"mac": "01:80:c2:00:00:01", "frameType": "ethernet-v2", "protocol": "0x0500", "action": "bridge"},
		{"mac": "01:80:c2:00:00:01", "frameType": "llc", "protocol": "0x123456", "action": "bridge"},
		{"mac": "01:80:c2:00:00:01", "frameType": "ipx", "action": "bridge"},
		{"mac": "01:80:c2:00:00:01", "action": "forward"},
	} {
		if _, err := r.AddReserved(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
