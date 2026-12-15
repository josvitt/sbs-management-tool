package reads

import (
	"strings"
	"testing"
)

func dsrvStatus(t *testing.T, r *R) M {
	t.Helper()
	v, err := r.ReadDhcpServer()
	if err != nil {
		t.Fatal(err)
	}
	return v.(M)
}

func findRow(l any, key string, want any) M {
	for _, x := range l.(L) {
		if m := x.(M); m[key] == want {
			return m
		}
	}
	return nil
}

func TestDhcpServerPoolsHostsAndOptionsRoundTrip(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	pool := M{"name": "lab", "start": "198.51.100.10", "end": "198.51.100.50", "mask": "255.255.255.0", "lease": 86400.0,
		"router": "user", "routerIp": "198.51.100.1", "dns": "198.51.100.2"}
	if _, err := r.SetDhcpPool(pool, false); err != nil {
		t.Fatal(err)
	}
	sw.TakeSets()
	p := findRow(dsrvStatus(t, r)["pools"], "name", "lab")
	if p == nil || p["start"] != "198.51.100.10" || p["end"] != "198.51.100.50" || p["lease"] != 86400.0 {
		t.Fatalf("pool read back %v", p)
	}
	if o := p["options"].(M); len(o["routers"].(L)) != 1 || o["routers"].(L)[0] != "198.51.100.1" || o["dns"].(L)[0] != "198.51.100.2" {
		t.Errorf("pool options %v", o)
	}
	if _, err := r.SetDhcpPool(pool, false); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second add: %v", err)
	}
	pool["end"], pool["lease"] = "198.51.100.60", nil
	if _, err := r.SetDhcpPool(pool, true); err != nil {
		t.Fatal(err)
	}
	if p = findRow(dsrvStatus(t, r)["pools"], "name", "lab"); p["end"] != "198.51.100.60" || p["lease"] != nil {
		t.Errorf("changed pool %v", p)
	}
	for _, bad := range []M{
		{"name": "bad", "start": "198.51.100.50", "end": "198.51.100.10", "mask": "255.255.255.0"},
		{"name": "bad", "start": "198.51.100.10", "end": "198.51.101.10", "mask": "255.255.255.0"},
		{"name": "bad", "start": "198.51.100.0", "end": "198.51.100.10", "mask": "255.255.255.0"},
		{"name": "bad name", "start": "198.51.100.10", "end": "198.51.100.20", "mask": "255.255.255.0"},
		{"name": "bad", "start": "198.51.100.10", "end": "198.51.100.20", "mask": "255.255.255.254"},
	} {
		if _, err := r.SetDhcpPool(bad, false); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	if len(sent(sw)) != 0 && findRow(dsrvStatus(t, r)["pools"], "name", "bad") != nil {
		t.Error("a refused pool was sent")
	}

	if _, err := r.AddDhcpExcluded(M{"start": "198.51.100.20", "end": "198.51.100.25"}); err != nil {
		t.Fatal(err)
	}
	if e := findRow(dsrvStatus(t, r)["excluded"], "start", "198.51.100.20"); e == nil || e["end"] != "198.51.100.25" {
		t.Errorf("excluded %v", dsrvStatus(t, r)["excluded"])
	}
	if findRow(dsrvStatus(t, r)["pools"], "name", "198.51.100.20-198.51.100.25") != nil {
		t.Error("an excluded range reads as a pool")
	}

	host := M{"name": "printer", "ip": "198.51.100.30", "mask": "255.255.255.0", "idType": "mac", "id": "00:11:22:33:44:55"}
	if _, err := r.SetDhcpHost(host, false); err != nil {
		t.Fatal(err)
	}
	h := findRow(dsrvStatus(t, r)["hosts"], "name", "printer")
	if h == nil || h["ip"] != "198.51.100.30" || h["idType"] != "mac" || h["id"] != "001122334455" {
		t.Fatalf("host %v", h)
	}
	host["ip"] = "198.51.100.31"
	if _, err := r.SetDhcpHost(host, true); err != nil {
		t.Fatal(err)
	}
	st := dsrvStatus(t, r)
	if h = findRow(st["hosts"], "name", "printer"); h == nil || h["ip"] != "198.51.100.31" || len(st["hosts"].(L)) != 1 {
		t.Errorf("moved host %v", st["hosts"])
	}

	if _, err := r.AddDhcpOption(M{"pool": "lab", "code": 150.0, "type": "ip", "value": "198.51.100.6"}); err == nil || !strings.Contains(err.Error(), "must be of type") {
		t.Errorf("option 150 as one address: %v", err)
	}
	if _, err := r.AddDhcpOption(M{"pool": "lab", "code": 150.0, "type": "ip-list", "value": "198.51.100.6", "description": "tftp"}); err != nil {
		t.Fatal(err)
	}
	o := findRow(dsrvStatus(t, r)["options"], "code", 150.0)
	if o == nil || o["pool"] != "lab" || o["type"] != "ip-list" || o["value"] != "198.51.100.6" || o["description"] != "tftp" {
		t.Errorf("option %v", o)
	}

	// Deleting the pool takes its options with it; the host and the range stay.
	if _, err := r.DeleteDhcpPool("lab"); err != nil {
		t.Fatal(err)
	}
	st = dsrvStatus(t, r)
	if len(st["pools"].(L)) != 0 || len(st["options"].(L)) != 0 || len(st["hosts"].(L)) != 1 || len(st["excluded"].(L)) != 1 {
		t.Errorf("after pool delete %v", st)
	}
	if _, err := r.DeleteDhcpHost("printer"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteDhcpExcluded(M{"start": "198.51.100.20", "end": "198.51.100.25"}); err != nil {
		t.Fatal(err)
	}
	st = dsrvStatus(t, r)
	if len(st["hosts"].(L)) != 0 || len(st["excluded"].(L)) != 0 {
		t.Errorf("after deletes %v", st)
	}
	if _, err := r.DeleteDhcpPool("lab"); err == nil || !strings.Contains(err.Error(), "There is no") {
		t.Errorf("second delete: %v", err)
	}
}

func TestUdpRelayAndOption82(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.AddUdpRelay(M{"port": 67.0, "source": "all", "destination": "198.51.100.9"}); err == nil {
		t.Error("port 67 accepted")
	}
	if _, err := r.AddUdpRelay(M{"port": 37.0, "source": "all", "destination": "198.51.100.9"}); err != nil {
		t.Fatal(err)
	}
	ix := "37.255.255.255.255.198.51.100.9"
	if got := sent(sw); len(got) != 1 || got[0] != V+".42.1.1.4."+ix+"=4 "+V+".42.1.1.5."+ix+"=0" {
		t.Errorf("relay add %q", got)
	}
	rl := dsrvStatus(t, r)["relays"].(L)
	if len(rl) != 1 || rl[0].(M)["port"] != 37.0 || rl[0].(M)["source"] != "255.255.255.255" || rl[0].(M)["destination"] != "198.51.100.9" {
		t.Errorf("relay read back %v", rl)
	}
	if _, err := r.DeleteUdpRelay(M{"port": 37.0, "source": "255.255.255.255", "destination": "198.51.100.9"}); err != nil {
		t.Fatal(err)
	}
	if rl = dsrvStatus(t, r)["relays"].(L); len(rl) != 0 {
		t.Errorf("relay left %v", rl)
	}

	if _, err := r.SetOption82(M{"insertion": true, "tokenFormat": "ascii"}); err != nil {
		t.Fatal(err)
	}
	o := dsrvStatus(t, r)["option82"].(M)
	if o["insertion"] != true || o["tokenFormat"] != "ascii" {
		t.Errorf("option 82 %v", o)
	}
	if _, err := r.SetOption82(M{"tokenFormat": "binary"}); err == nil {
		t.Error("token format binary accepted")
	}
}
