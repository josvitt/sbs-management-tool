package reads

import (
	"strings"
	"testing"
)

func spPort(t *testing.T, r *R, ifx int) M {
	t.Helper()
	v, err := r.ReadSmartport()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.(M)["ports"].(L) {
		if p.(M)["ifIndex"] == ifx {
			return p.(M)
		}
	}
	t.Fatalf("no Smartport row for %d", ifx)
	return nil
}

func TestSmartportReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadSmartport()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	if m["admin"] != "disabled" || m["oper"] != false || m["telephonyOui"] != false || m["lldpOn"] != true || m["cdpOn"] != false {
		t.Errorf("globals %v", m)
	}
	if l := m["learning"].(M); l["cdp"] != true || l["lldp"] != true {
		t.Errorf("learning %v", l)
	}
	types := m["types"].(L)
	if len(types) != 11 {
		t.Fatalf("types %d", len(types))
	}
	ph := types[6].(M)
	ps := ph["params"].(L)
	if ph["type"] != "ipPhone" || ph["macro"] != "ip_phone" || ph["status"] != "enabled" || ph["builtin"] != true || len(ps) != 3 ||
		ps[0].(M)["name"] != "$native_vlan" || ps[1].(M)["name"] != "$voice_vlan" || ps[2].(M)["name"] != "$max_hosts" || ps[2].(M)["value"] != "10" {
		t.Errorf("ip phone %v", ph)
	}
	if h := types[4].(M); h["type"] != "host" || h["status"] != "disabled" {
		t.Errorf("host %v", h)
	}
	ports := m["ports"].(L)
	if len(ports) != 29 {
		t.Fatalf("ports %d", len(ports))
	}
	if po := ports[28].(M); po["ifIndex"] != 1000 || po["learnt"] != "switch" || po["type"] != "default" || po["auto"] != true || po["persistent"] != true || po["method"] != "default" {
		t.Errorf("Po1 %v", po)
	}
}

func TestSmartportWritesSendWhatTheSwitchTook(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	sent(sw)
	if _, err := r.SetSmartportInterface(M{"ifIndex": 4, "application": "printer"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".150.1.8.1.3.4=3") {
		t.Errorf("printer sent %s", got)
	}
	if p := spPort(t, r, 4); p["type"] != "printer" || p["method"] != "configuration" {
		t.Errorf("after printer %v", p)
	}
	// Back to Auto Smartport: the learnt type alone (the switch refuses
	// Default). The port's Auto Smartport is on already, and .253 refuses
	// a write to it while the no_printer macro runs.
	if _, err := r.SetSmartportInterface(M{"ifIndex": 4, "application": "auto"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".150.1.8.1.9.4=1") || strings.Contains(got, V+".150.1.8.1.3.4=") || strings.Contains(got, V+".150.1.8.1.2.4=") {
		t.Errorf("auto sent %s", got)
	}
	if p := spPort(t, r, 4); p["type"] != "default" || p["method"] == "configuration" {
		t.Errorf("after auto %v", p)
	}
	if _, err := r.SetSmartportInterface(M{"ifIndex": 4, "application": "disable", "persistent": false}); err != nil {
		t.Fatal(err)
	}
	if p := spPort(t, r, 4); p["auto"] != false || p["persistent"] != false {
		t.Errorf("after disable %v", p)
	}
	if _, err := r.SetSmartportInterface(M{"ifIndex": 4, "application": "unknown"}); err == nil {
		t.Error("unknown accepted")
	}
	if _, err := r.SetSmartportInterface(M{"ifIndex": 4}); err == nil {
		t.Error("nothing to change accepted")
	}
	sent(sw)
	if _, err := r.SetSmartportProperties(M{"learning": M{"cdp": false}, "detect": M{"host": true}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".150.1.5.0=") || !strings.Contains(got, V+".150.1.6.1.2.7=1") || strings.Contains(got, V+".150.1.1.0") {
		t.Errorf("properties sent %s", got)
	}
	if _, err := r.SetSmartportProperties(M{"admin": "on"}); err == nil {
		t.Error("admin on accepted")
	}
	if _, err := r.SetSmartportType(M{"type": "printer", "params": M{"$native_vlan": "11"}}); err != nil {
		t.Fatal(err)
	}
	v, _ := r.ReadSmartport()
	if p := v.(M)["types"].(L)[0].(M)["params"].(L)[0].(M); p["value"] != "11" {
		t.Errorf("printer param %v", p)
	}
	if _, err := r.SetSmartportType(M{"type": "printer", "params": M{"$voice_vlan": "5"}}); err == nil {
		t.Error("a parameter the macro does not have accepted")
	}
	sent(sw)
	if _, err := r.SetSmartportType(M{"type": "printer", "restore": true}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".150.1.6.1.5.3=1" {
		t.Errorf("restore %q", got)
	}
	if _, err := r.ReapplySmartport("switch"); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".150.1.10.1.3.11.0=4" {
		t.Errorf("reapply %q", got)
	}
}
