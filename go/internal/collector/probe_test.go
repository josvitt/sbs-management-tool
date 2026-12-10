package collector

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// probeRecorded is one probe over SNMPv2c and one over SNMPv1 of a recorded switch, with extra put on top of
// the recording.
func probeRecorded(t *testing.T, name string, extra ...string) map[string]*Probe {
	t.Helper()
	t.Setenv("SNMP_MAX_RPS", "100000")
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	sw, err := testswitch.Load(root, name)
	if err != nil {
		t.Fatal(err)
	}
	var vbs []testswitch.Varbind
	for _, e := range extra {
		vb, err := testswitch.ParseRecorded(json.RawMessage(e))
		if err != nil {
			t.Fatal(err)
		}
		vbs = append(vbs, vb)
	}
	sw.Reset(vbs)
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))
	out := map[string]*Probe{}
	for _, v := range []string{"2c", "1"} {
		p := RunProbe(db, map[string]any{"host": "127.0.0.1", "port": float64(a.Port), "version": v, "community": "recorded"}, nil)
		if !p.Reachable {
			t.Fatalf("%s v%s: not reachable: %s", name, v, p.Error)
		}
		out[v] = p
	}
	return out
}

func TestProbePoeAddsEveryStackUnit(t *testing.T) {
	ps := probeRecorded(t, "switch-stack",
		`["1.3.6.1.2.1.105.1.3.1.1.4.1",66,13]`,
		`["1.3.6.1.2.1.105.1.3.1.1.4.2",66,20]`)
	for v, p := range ps {
		if p.PoeW == nil || *p.PoeW != 33 {
			t.Errorf("SNMPv%s: stack PoE %v, want 33 (13 on unit 1 and 20 on unit 2)", v, val(p.PoeW))
		}
	}
}

func TestProbePoeOnOneSwitch(t *testing.T) {
	ps := probeRecorded(t, "switch-253")
	for v, p := range ps {
		if p.PoeW == nil || *p.PoeW != 13 {
			t.Errorf("SNMPv%s: single switch PoE %v, want 13", v, val(p.PoeW))
		}
	}
}

func val(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
