package reads

import (
	"strings"
	"testing"
)

// The IPv6 Configuration pages against the recording of .253, which has
// IPv6 on VLAN 1 (100000) with its router advertisement row and default
// prefix row, and no tunnel, neighbors, lists or relay.
func TestIpv6ConfigReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadIpv6Config()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	if m["tunnel"] != nil {
		t.Errorf("tunnel %v", m["tunnel"])
	}
	ra := m["routerAdvert"].(L)
	if len(ra) != 2 {
		t.Fatalf("router advertisement %v", ra)
	}
	x := ra[0].(M)
	if x["ifIndex"] != 100000 || x["suppress"] != false || x["maxInterval"] != 600.0 || x["minInterval"] != 198.0 || x["lifetime"] != 1800.0 ||
		x["hopLimit"] != 64.0 || x["managed"] != false || x["preference"] != "medium" || x["intervalOption"] != false {
		t.Errorf("VLAN 1 %v", x)
	}
	p := m["prefixes"].(L)
	if len(p) != 2 || p[0].(M)["isDefault"] != true || p[0].(M)["valid"] != 2592000.0 || p[0].(M)["status"] != "onlink" {
		t.Errorf("prefixes %v", p)
	}
}

func TestIpv6ConfigWritesAndReadsBack(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	read := func() M { v, _ := r.ReadIpv6Config(); return v.(M) }
	must := func(_ M, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sent(sw)

	// The tunnel: made as ISATAP with an automatic source, then renamed.
	must(r.CreateIsatapTunnel(M{"source": "auto"}))
	if got := strings.Join(sent(sw), "|"); got != V+".122.11.1.1.5.3000=4 "+V+".122.11.1.1.1.3000=13 "+V+".122.11.1.1.2.3000=2" {
		t.Errorf("tunnel %s", got)
	}
	must(r.SetIsatapTunnel(M{"routerName": "SBSLAB", "robustness": 4}))
	tn := read()["tunnel"].(M)
	if tn["number"] != 1 || tn["isatap"] != true || tn["source"] != "auto" || tn["routerName"] != "SBSLAB" {
		t.Errorf("tunnel %v", tn)
	}
	if _, err := r.CreateIsatapTunnel(M{"source": "manual", "address": "300.1.1.1"}); err == nil {
		t.Error("a bad manual address accepted")
	}
	must(r.DeleteIsatapTunnel())
	if read()["tunnel"] != nil {
		t.Error("tunnel still there")
	}

	// Router advertisement: the hop limit goes with its user-configured flag.
	sent(sw)
	must(r.SetRouterAdvert(M{"ifIndex": 100000, "preference": "high", "hopLimit": 60, "maxInterval": 700, "minInterval": "default"}))
	got := strings.Join(sent(sw), "|")
	if !strings.Contains(got, V+".129.7.1.2.100000=3") || !strings.Contains(got, V+".129.7.1.3.100000=1 1.3.6.1.2.1.4.39.1.10.100000=60") ||
		!strings.Contains(got, "1.3.6.1.2.1.4.39.1.4.100000=231") {
		t.Errorf("router advertisement %s", got)
	}
	if _, err := r.SetRouterAdvert(M{"ifIndex": 100000, "maxInterval": 3}); err == nil {
		t.Error("a maximum interval of 3 accepted")
	}
	if _, err := r.SetRouterAdvert(M{"ifIndex": 100997, "suppress": true}); err == nil || !strings.Contains(err.Error(), "There is no") {
		t.Errorf("an interface without IPv6: %v", err)
	}

	// A prefix, with an infinite valid lifetime.
	must(r.AddRaPrefix(M{"ifIndex": 100000, "prefix": "2001:db8:6::", "length": 64, "advertise": true, "valid": "infinite", "preferred": 1800, "autoconfig": false, "status": "no-onlink"}))
	var px M
	for _, x := range read()["prefixes"].(L) {
		if x.(M)["prefix"] == "2001:db8:6::" {
			px = x.(M)
		}
	}
	if px == nil || px["length"] != 64 || px["valid"] != float64(V6Infinite) || px["status"] != "no-onlink" || px["autoconfig"] != false {
		t.Errorf("prefix %v", px)
	}
	if _, err := r.DeleteRaPrefix(M{"ifIndex": 100000, "isDefault": true}); err == nil {
		t.Error("the default row deleted")
	}
	must(r.DeleteRaPrefix(M{"ifIndex": 100000, "prefix": "2001:db8:6::", "length": 64}))

	// Default routers: a link-local one is indexed with its zone.
	sent(sw)
	must(r.AddIpv6DefaultRouter(M{"ifIndex": 100000, "address": "fe80::1", "metric": 300}))
	want := V + ".26.28.1.10.2.16.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.4.20.254.128.0.0.0.0.0.0.0.0.0.0.0.0.0.1.0.1.134.160.100000=4"
	if got := sent(sw); len(got) == 0 || !strings.HasPrefix(got[0], want) {
		t.Errorf("default router %v", got)
	}
	rs := read()["defaultRouters"].(L)
	if len(rs) != 1 || rs[0].(M)["address"] != "fe80::1" || rs[0].(M)["metric"] != 300.0 || rs[0].(M)["ifIndex"] != 100000 {
		t.Fatalf("default routers %v", rs)
	}
	if _, err := r.AddIpv6DefaultRouter(M{"address": "fe80::1"}); err == nil {
		t.Error("a link-local router with no interface accepted")
	}
	must(r.RemoveIpv6Route(rs[0].(M)["key"]))

	// A static neighbor: link-local, so type ipv6z with the zone.
	must(r.AddIpv6Neighbor(M{"ifIndex": 100000, "address": "fe80::98", "mac": "00:11:22:33:44:98"}))
	nb := read()["neighbors"].(L)
	if len(nb) != 1 {
		t.Fatalf("neighbors %v; sent %v", nb, sent(sw))
	}
	if len(nb) != 1 || nb[0].(M)["address"] != "fe80::98" || nb[0].(M)["type"] != "static" || nb[0].(M)["mac"] != "00:11:22:33:44:98" {
		t.Fatalf("neighbors %v", nb)
	}
	must(r.DeleteIpv6Neighbor(nb[0].(M)["key"]))

	// A prefix list with a rule and a description.
	must(r.SetPrefixListRule(M{"name": "sbs-lab", "action": "permit", "prefix": "2001:db8::", "length": 32, "ge": 48, "le": 64}, false))
	must(r.SetPrefixListDescription(M{"name": "sbs-lab", "description": "lab list"}))
	pl := read()["prefixLists"].(L)
	if len(pl) != 1 {
		t.Fatalf("prefix lists %v", pl)
	}
	l := pl[0].(M)
	rule := l["rules"].(L)[0].(M)
	if l["description"] != "lab list" || rule["seq"] != 5 || rule["action"] != "permit" || rule["prefix"] != "2001:db8::" || rule["ge"] != 48 || rule["le"] != 64 {
		t.Errorf("list %v", l)
	}
	if _, err := r.SetPrefixListRule(M{"name": "sbs-lab", "action": "permit", "prefix": "2001:db8::", "length": 32, "ge": 16}, false); err == nil {
		t.Error("ge below the length accepted")
	}
	must(r.DeletePrefixListEntries(M{"name": "sbs-lab"}))
	if len(read()["prefixLists"].(L)) != 0 {
		t.Error("list still there")
	}

	// An access list: a prefix rule at the free index, then deleted.
	must(r.AddIpv6AccessRule(M{"name": "sbs-acl", "action": "deny", "prefix": "2001:db8:1::", "length": 48}))
	al := read()["accessLists"].(L)
	if len(al) != 1 || al[0].(M)["aces"].(L)[0].(M)["prefix"] != "2001:db8:1::" {
		t.Fatalf("access lists %v", al)
	}
	must(r.DeleteIpv6AccessRules(M{"name": "sbs-acl"}))

	// The relay: a global destination, and an interface with its own.
	must(r.AddRelayGlobal(M{"address": "2001:db8::547"}))
	if _, err := r.AddRelayGlobal(M{"address": "fe80::547"}); err == nil {
		t.Error("a link-local destination with no interface accepted")
	}
	must(r.AddRelayInterface(M{"ifIndex": 100998, "address": "2001:db8::548"}))
	rel := read()["relay"].(M)
	gl, ifs := rel["global"].(L), rel["interfaces"].(L)
	if len(gl) != 1 || gl[0].(M)["address"] != "2001:db8::547" || len(ifs) != 1 || ifs[0].(M)["listed"] != true || len(ifs[0].(M)["destinations"].(L)) != 1 {
		t.Fatalf("relay %v", rel)
	}
	must(r.DeleteRelayGlobal(gl[0].(M)["key"]))
	must(r.DeleteRelayInterface(M{"ifIndex": 100998}))
	rel = read()["relay"].(M)
	if len(rel["global"].(L)) != 0 || len(rel["interfaces"].(L)) != 0 {
		t.Errorf("relay after %v", rel)
	}
}
