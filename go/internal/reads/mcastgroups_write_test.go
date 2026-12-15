package reads

import (
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// oidsSent is each PDU's OIDs, without values (the port lists are octets).
func oidsSent(sw *testswitch.Switch) []string {
	var out []string
	for _, pdu := range sw.TakeSets() {
		var o []string
		for _, vb := range pdu {
			o = append(o, vb.OID)
		}
		out = append(out, strings.Join(o, " "))
	}
	return out
}

// A MAC group is made as .253 took it (mcast-groups-probe, 15 Dec 2026):
// both port lists and permanent(3) in one PDU; invalid(2) removes it.
func TestMacGroupWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	q := "1.3.6.1.2.1.17.7.1.3.2.1."
	idx := "1.1.0.94.127.0.250.0"
	if _, err := r.SetMacGroup(M{"vlan": 1.0, "mac": "01:00:5E:7F:00:FA", "static": []any{4.0}, "forbidden": []any{5.0}}); err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 1 || got[0] != q+"3."+idx+" "+q+"4."+idx+" "+q+"5."+idx {
		t.Fatalf("sent %q", got)
	}
	d, err := r.ReadMcastGroups()
	if err != nil {
		t.Fatal(err)
	}
	mac := d.(M)["mac"].(L)
	if len(mac) != 1 || mac[0].(M)["mac"] != "01:00:5e:7f:00:fa" || len(mac[0].(M)["static"].([]int)) != 1 || mac[0].(M)["forbidden"].([]int)[0] != 5 {
		t.Fatalf("read back %v", mac)
	}
	if d.(M)["filtering"] != false {
		t.Errorf("filtering %v", d.(M)["filtering"])
	}

	// A change sends only the list that changed.
	if _, err := r.SetMacGroup(M{"vlan": 1.0, "mac": "01:00:5e:7f:00:fa", "static": []any{4.0, 6.0}, "forbidden": []any{5.0}}); err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 1 || got[0] != q+"3."+idx {
		t.Fatalf("change sent %q", got)
	}
	if _, err := r.RemoveMacGroup(M{"vlan": 1.0, "mac": "01:00:5e:7f:00:fa"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != q+"5."+idx+"=2" {
		t.Fatalf("removal sent %q", got)
	}
}

// An IP group: both lists and createAndGo in one PDU (the switch answers
// "Incompleteness error" to a create without the forbidden list).
func TestIpGroupWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	b := V + ".116.5.1."
	idx := "10.1.4.239.255.0.251.1.4.192.0.2.10"
	if _, err := r.SetIpGroup(M{"vlan": 10.0, "group": "239.255.0.251", "source": "192.0.2.10", "static": []any{4.0}}); err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 1 || got[0] != b+"6."+idx+" "+b+"7."+idx+" "+b+"8."+idx {
		t.Fatalf("sent %q", got)
	}
	d, err := r.ReadMcastGroups()
	if err != nil {
		t.Fatal(err)
	}
	ip := d.(M)["ip"].(L)
	if len(ip) != 1 || ip[0].(M)["group"] != "239.255.0.251" || ip[0].(M)["source"] != "192.0.2.10" || ip[0].(M)["family"] != "ipv4" {
		t.Fatalf("read back %v", ip)
	}
	if _, err := r.RemoveIpGroup(M{"vlan": 10.0, "group": "239.255.0.251", "source": "192.0.2.10"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != b+"8."+idx+"=6" {
		t.Fatalf("removal sent %q", got)
	}
	// No source is 0.0.0.0, as the switch's own rows have it.
	if _, err := r.SetIpGroup(M{"vlan": 1.0, "group": "239.255.0.250"}); err != nil {
		t.Fatal(err)
	}
	if got := oidsSent(sw); len(got) != 1 || !strings.HasSuffix(got[0], b+"8.1.1.4.239.255.0.250.1.4.0.0.0.0") {
		t.Fatalf("no-source sent %q", got)
	}
}

func TestBadMulticastGroupsAreRefusedBeforeTheSwitch(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for name, do := range map[string]func() (M, error){
		"unicast MAC":  func() (M, error) { return r.SetMacGroup(M{"vlan": 1.0, "mac": "00:11:22:33:44:55"}) },
		"short MAC":    func() (M, error) { return r.SetMacGroup(M{"vlan": 1.0, "mac": "01:00:5e"}) },
		"no such VLAN": func() (M, error) { return r.SetMacGroup(M{"vlan": 3999.0, "mac": "01:00:5e:00:00:01"}) },
		"both lists": func() (M, error) {
			return r.SetMacGroup(M{"vlan": 1.0, "mac": "01:00:5e:00:00:01", "static": []any{4.0}, "forbidden": []any{4.0}})
		},
		"no such port": func() (M, error) {
			return r.SetMacGroup(M{"vlan": 1.0, "mac": "01:00:5e:00:00:01", "static": []any{777.0}})
		},
		"unicast group":     func() (M, error) { return r.SetIpGroup(M{"vlan": 1.0, "group": "10.0.0.1"}) },
		"multicast source":  func() (M, error) { return r.SetIpGroup(M{"vlan": 1.0, "group": "239.1.1.1", "source": "239.1.1.2"}) },
		"mixed families":    func() (M, error) { return r.SetIpGroup(M{"vlan": 1.0, "group": "ff15::1", "source": "192.0.2.1"}) },
		"IPv6 group":        func() (M, error) { return r.SetIpGroup(M{"vlan": 1.0, "group": "ff15::fa"}) },
		"remove what isn't": func() (M, error) { return r.RemoveMacGroup(M{"vlan": 1.0, "mac": "01:00:5e:00:00:09"}) },
	} {
		if _, err := do(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("refused changes reached the switch: %q", got)
	}
}
