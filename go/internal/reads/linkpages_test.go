package reads

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

func TestLldpOverloadingReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadLldpOverloading()
	if err != nil {
		t.Fatal(err)
	}
	ports := v["ports"].(L)
	if len(ports) != 28 {
		t.Fatalf("%d ports, want 28 (1-24, 49-52)", len(ports))
	}
	if b, _ := json.Marshal(ports[0]); string(b) != `{"ifIndex":1,"inUseBytes":83,"leftBytes":1417,"overloading":false}` {
		t.Errorf("port 1 = %s", b)
	}
	d, err := r.ReadLldpOverloadingPort(1)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d["groups"])
	want := `[{"group":"mandatory","leftBytes":1475,"order":1,"overloading":false,"sizeBytes":25},` +
		`{"group":"xDot3","leftBytes":1459,"order":2,"overloading":false,"sizeBytes":16},` +
		`{"group":"optional","leftBytes":1425,"order":3,"overloading":false,"sizeBytes":34},` +
		`{"group":"xDot1","leftBytes":1417,"order":4,"overloading":false,"sizeBytes":8}]`
	if string(b) != want {
		t.Errorf("port 1 groups\n got %s\nwant %s", b, want)
	}
	if _, err := r.ReadLldpOverloadingPort(1000); err == nil {
		t.Error("Po1 was read as a front port")
	}
}

func TestUdldNeighboursDecodesTheIndex(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	v, err := r.ReadUdldNeighbours()
	if err != nil {
		t.Fatal(err)
	}
	if len(v["neighbours"].(L)) != 0 {
		t.Errorf("recording: %v, want none", v)
	}
	// ifIndex 49, device ID "00:11:22:33:44:55", port ID "te1/0/2".
	ix := "49." + NameIndex("00:11:22:33:44:55") + "." + NameIndex("te1/0/2")
	n := func(c string, v int64) testswitch.Varbind {
		return testswitch.Varbind{OID: udldNeighbours + "." + c + "." + ix, Value: testswitch.Value{Type: testswitch.Integer, Int: v}}
	}
	sw.Reset([]testswitch.Varbind{
		{OID: udldNeighbours + ".5." + ix, Value: testswitch.Value{Type: testswitch.OctetString, Bytes: []byte("core-sw")}},
		n("6", 15), n("7", 42), n("8", 4)})
	v, _ = r.ReadUdldNeighbours()
	b, _ := json.Marshal(v["neighbours"])
	want := `[{"deviceId":"00:11:22:33:44:55","deviceName":"core-sw","expiresSec":42,"ifIndex":49,"messageTimeSec":15,"portId":"te1/0/2","state":"bidirectional"}]`
	if string(b) != want {
		t.Errorf("\n got %s\nwant %s", b, want)
	}
}

func TestRspanVlanWrite(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	rspan := func() any {
		v, err := r.ReadPorts()
		if err != nil {
			t.Fatal(err)
		}
		return v.(M)["mirror"].(M)["rspanVlan"]
	}
	if got := rspan(); got != 0.0 {
		t.Errorf("recording: rspanVlan %v, want 0", got)
	}
	sent(sw)
	if _, err := r.SetRspanVlan(998); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".48.73.0=998") {
		t.Errorf("sent %s", got)
	}
	if got := rspan(); got != 998.0 {
		t.Errorf("after: %v", got)
	}
	// One VLAN to another goes through none: the switch holds only one.
	if _, err := r.SetRspanVlan(10); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); got != V+".48.73.0=0|"+V+".48.73.0=10" {
		t.Errorf("998 to 10 sent %s", got)
	}
	if got := rspan(); got != 10.0 {
		t.Errorf("after 10: %v", got)
	}
	if _, err := r.SetRspanVlan(nil); err != nil {
		t.Fatal(err)
	}
	if got := rspan(); got != 0.0 {
		t.Errorf("after none: %v", got)
	}
	for _, bad := range []any{1, 4095, -1, 2.5, "x", 3996} {
		if _, err := r.SetRspanVlan(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
}
