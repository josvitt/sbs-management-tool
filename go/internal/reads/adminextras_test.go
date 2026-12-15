package reads

import (
	"strings"
	"testing"
)

func TestAdminExtrasReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadAdminExtras()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	bt := m["bluetooth"].(M)
	if bt["service"] != true || bt["deviceName"] != "" || bt["donglePresent"] != false || bt["state"] != "not ready" || bt["address"] != nil {
		t.Errorf("bluetooth %v", bt)
	}
	d := m["dashboard"].(M)
	mods := d["logModules"].(M)
	if d["probe"] != false || d["probeActive"] != false || d["version"] != "2.10.1.20250619" || d["logLevel"] != "info" ||
		d["connection"] != false || d["port"] != 443.0 || d["keyIdSet"] != false || mods["callHome"] != true || mods["system"] != true {
		t.Errorf("dashboard %v", d)
	}
	bj := m["bonjour"].(M)
	if bj["enabled"] != true || len(bj["interfaces"].(L)) != 1 || bj["interfaces"].(L)[0] != 100000 {
		t.Errorf("bonjour %v", bj)
	}
}

func TestBluetoothWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	sent(sw)
	if _, err := r.SetBluetooth(M{"service": false, "deviceName": "lab-bt", "description": "desk"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sent(sw), "|")
	for _, want := range []string{"1.3.6.1.2.1.2.2.1.7.1800=2", V + ".246.1.1.3.1800=", "1.3.6.1.2.1.31.1.1.1.18.1800="} {
		if !strings.Contains(got, want) {
			t.Errorf("sent %s, want %s", got, want)
		}
	}
	if _, err := r.SetBluetooth(M{"address": M{"ip": "192.0.2.77", "mask": "24"}}); err != nil {
		t.Fatal(err)
	}
	got = strings.Join(sent(sw), "|")
	if !strings.Contains(got, V+".26.1.1.6.192.0.2.77=1") || !strings.Contains(got, V+".26.1.1.2.192.0.2.77=1800") || !strings.Contains(got, V+".26.1.1.3.192.0.2.77=") {
		t.Errorf("address sent %s", got)
	}
	v, _ := r.ReadAdminExtras()
	bt := v.(M)["bluetooth"].(M)
	if bt["service"] != false || bt["deviceName"] != "lab-bt" || bt["description"] != "desk" {
		t.Errorf("after %v", bt)
	}
	if a, _ := bt["address"].(M); a == nil || a["ip"] != "192.0.2.77" || a["mask"] != "255.255.255.0" {
		t.Errorf("address after %v", bt["address"])
	}
	if _, err := r.SetBluetooth(M{"address": nil}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".26.1.1.6.192.0.2.77=2") {
		t.Errorf("remove sent %s", got)
	}
	for _, bad := range []M{{"pin": "12a4"}, {"deviceName": strings.Repeat("x", 21)}, {"address": M{"ip": "192.0.2.1", "mask": "4"}}, {}} {
		if _, err := r.SetBluetooth(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestDashboardAndBonjourWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	sent(sw)
	if _, err := r.SetDashboard(M{"probe": true, "logLevel": "debug", "logModules": M{"callHome": false}, "port": 8443.0}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sent(sw), "|")
	for _, want := range []string{V + ".235.1.0=1", V + ".82.2.24.0=1", V + ".82.2.25.0=62", V + ".235.3.1.5.1=8443"} {
		if !strings.Contains(got, want) {
			t.Errorf("sent %s, want %s", got, want)
		}
	}
	if _, err := r.SetDashboard(M{"logLevel": "loud"}); err == nil {
		t.Error("a level that is not one accepted")
	}
	if _, err := r.SetBonjour(false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddBonjourInterface(100997.0); err != nil {
		t.Fatal(err)
	}
	got = strings.Join(sent(sw), "|")
	if !strings.Contains(got, V+".114.1.0=2") || !strings.Contains(got, V+".114.4.1.2.100997=4") {
		t.Errorf("bonjour sent %s", got)
	}
	v, _ := r.ReadAdminExtras()
	if ifs := v.(M)["bonjour"].(M)["interfaces"].(L); len(ifs) != 2 {
		t.Errorf("interfaces after add %v", ifs)
	}
	if _, err := r.AddBonjourInterface(100997.0); err == nil {
		t.Error("the same interface added twice")
	}
	if _, err := r.DeleteBonjourInterface(100997.0); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".114.4.1.2.100997=6") {
		t.Errorf("delete sent %s", got)
	}
}
