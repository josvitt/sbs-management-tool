package reads

import (
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The recorded .253 has IP device tracking on globally (count 3, interval
// 30, delay 0), off on every port, no auto source, ARP proxy off and RIP
// off, as the OID survey of 11-12 Dec 2026 found it.
func TestIpRoutingReadsTheRecordedSwitch(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadIpRouting()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	if m["arpProxy"] != false {
		t.Errorf("arpProxy %v", m["arpProxy"])
	}
	rip := m["rip"].(M)
	if rip["state"] != "disable" {
		t.Errorf("rip state %v", rip["state"])
	}
	ip := m["ipdt"].(M)
	if ip["enabled"] != true || Number(ip["probeCount"]) != 3 || Number(ip["probeInterval"]) != 30 || Number(ip["probeDelay"]) != 0 || ip["autoSource"] != nil {
		t.Errorf("ipdt globals %v", ip)
	}
	ports := asL(ip["ports"])
	if len(ports) != 29 {
		t.Fatalf("%d IPDT ports, want 24 + 4 + Po1", len(ports))
	}
	p1 := ipdtPort(ip, 1)
	if p1["enabled"] != false || Number(p1["maxHosts"]) != 65535 || p1["countSet"] != false || Number(p1["probeCount"]) != 3 {
		t.Errorf("port 1 %v", p1)
	}
	if pbr := m["pbr"].(M); Number(pbr["maxRoutes"]) != 12 {
		t.Errorf("PBR max routes %v", pbr["maxRoutes"])
	}
}

// The IPDT writes are the ones .253 took on 15 Dec 2026 (iprouting-probe):
// the globals one object each, a port's settings in one PDU, and -1 for a
// port's count or interval to go back to the global value.
func TestIpdtWritesSendWhatTheSwitchTook(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetIpdt(M{"probeCount": 5.0, "probeInterval": 90.0}); err != nil {
		t.Fatal(err)
	}
	want := []string{ipdtRoot + ".2.0=5", ipdtRoot + ".3.0=90"}
	if got := sent(sw); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("globals sent %q, want %q", got, want)
	}
	out, err := r.SetIpdtPort(M{"ifIndex": 1.0, "enabled": true, "maxHosts": 10.0, "probeCount": 6.0, "probeInterval": 120.0})
	if err != nil {
		t.Fatal(err)
	}
	c := ipdtIf + "."
	want = []string{c + "2.1=1 " + c + "3.1=10 " + c + "4.1=6 " + c + "6.1=120"}
	if got := sent(sw); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("port sent %q, want %q", got, want)
	}
	if out["ifIndex"] != 1 {
		t.Errorf("answer %v", out)
	}
	if _, err := r.SetIpdtPort(M{"ifIndex": 1.0, "probeCount": "global", "probeInterval": "global"}); err != nil {
		t.Fatal(err)
	}
	want = []string{c + "4.1=-1 " + c + "6.1=-1"}
	if got := sent(sw); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("global sent %q, want %q", got, want)
	}
	p := ipdtPort(ipdtOf(r.readOne()), 1)
	if p["countSet"] != false || Number(p["probeCount"]) != 5 || p["intervalSet"] != false || Number(p["probeInterval"]) != 90 {
		t.Errorf("port 1 after global %v", p)
	}
}

// .253 refuses a wildcard mask for the auto source ("The mask must be
// contiguous from the high order bit", 15 Dec 2026), so the app refuses it
// before the switch; a network mask goes in one createAndGo, with only the
// address's host part, which is all the switch keeps.
func TestIpdtAutoSourceTakesANetworkMask(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetIpdt(M{"autoSource": M{"ip": "198.18.99.5", "mask": "0.0.0.255"}}); err == nil {
		t.Error("a wildcard mask was taken")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a wildcard mask reached the switch: %q", got)
	}
	if _, err := r.SetIpdt(M{"autoSource": M{"ip": "198.18.99.5", "mask": "255.255.255.0"}}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || !strings.HasSuffix(got[0], ipdtAuto+".6.1=4") {
		t.Errorf("auto source sent %q", got)
	}
	a, _ := ipdtOf(r.readOne())["autoSource"].(M)
	if a == nil || a["ip"] != "0.0.0.5" || a["mask"] != "255.255.255.0" {
		t.Errorf("auto source read back %v", a)
	}
	if _, err := r.SetIpdt(M{"autoSource": nil}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != ipdtAuto+".6.1=6" {
		t.Errorf("auto source removal sent %q", got)
	}
}

// ARP proxy is one object, rsArpProxy: 1 on, 2 off (set on .253, 15 Dec 2026).
func TestArpProxySendsOneObject(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetArpProxy(true); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != arpProxyOID+"=1" {
		t.Errorf("sent %q", got)
	}
	if _, err := r.SetArpProxy(false); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != arpProxyOID+"=2" {
		t.Errorf("sent %q", got)
	}
}

// Bad bodies never reach the switch.
func TestBadIpRoutingBodiesAreRefusedBeforeTheSwitch(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for name, do := range map[string]func() (M, error){
		"count 0":     func() (M, error) { return r.SetIpdt(M{"probeCount": 0.0}) },
		"interval 29": func() (M, error) { return r.SetIpdt(M{"probeInterval": 29.0}) },
		"delay 121":   func() (M, error) { return r.SetIpdt(M{"probeDelay": 121.0}) },
		"no port":     func() (M, error) { return r.SetIpdtPort(M{"ifIndex": 999.0, "enabled": true}) },
		"hosts":       func() (M, error) { return r.SetIpdtPort(M{"ifIndex": 1.0, "maxHosts": 65536.0}) },
		"rip metric":  func() (M, error) { return r.SetRipProperties(M{"defaultMetric": 16.0}) },
		"rule address": func() (M, error) {
			return r.AddAccessRule(M{"name": "a", "action": "permit", "source": "10.0.0.300/8"})
		},
		"rule action": func() (M, error) { return r.AddAccessRule(M{"name": "a", "action": "allow", "source": "any"}) },
		"rule name":   func() (M, error) { return r.AddAccessRule(M{"name": "", "action": "permit", "source": "any"}) },
		"route map seq": func() (M, error) {
			return r.AddRouteMap(M{"name": "m", "seq": 0.0, "acl": "a", "nextHop": "192.0.2.1"})
		},
		"nothing to set": func() (M, error) { return r.SetIpdt(M{}) },
	} {
		if _, err := do(); err == nil {
			t.Errorf("%s was taken", name)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%s reached the switch: %q", name, got)
		}
	}
}

// The RIP rows .253 made for "router rip / network 198.18.99.1" with
// "ip rip offset 3", "ip rip passive-interface" and "ip rip
// default-information originate 2" on 15 Dec 2026 (iprouting-probe),
// written on top of the recording, read as the page shows them.
func TestRipReadsTheRowsTheSwitchMade(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	ip := ".198.18.99.1"
	c, x := rip2Conf+".", rsRip2Conf+"."
	if err := r.SetVarbinds(I(ripEnable, 1), G(ripDefMet, 3), I(ripDefInf, 2),
		OCT(c+"2"+ip, []byte{0, 0}), I(c+"3"+ip, 1), OCT(c+"4"+ip, []byte{}),
		I(c+"5"+ip, 1), I(c+"6"+ip, 2), I(c+"7"+ip, 2), I(c+"8"+ip, 1), IPA(c+"9"+ip, "198.18.99.1"),
		I(x+"2"+ip, 3), OCT(x+"3"+ip, []byte{}), I(x+"4"+ip, 1), I(x+"5"+ip, 1),
		I(x+"6"+ip, 1), OCT(x+"7"+ip, []byte{}), OCT(x+"8"+ip, []byte{}), I(x+"9"+ip, 3)); err != nil {
		t.Fatal(err)
	}
	rip := r.readOne()["rip"].(M)
	if rip["state"] != "enable" || rip["defaultRoute"] != "enabled" || Number(rip["defaultMetric"]) != 3 {
		t.Errorf("globals %v", rip)
	}
	ifs := asL(rip["interfaces"])
	if len(ifs) != 1 {
		t.Fatalf("interfaces %v", ifs)
	}
	got := ifs[0].(M)
	if got["ip"] != "198.18.99.1" || got["passive"] != true || got["shutdown"] != false || Number(got["offset"]) != 3 {
		t.Errorf("interface %v", got)
	}
	if d := got["defaultRoute"].(M); d["state"] != "enabled" || Number(d["metric"]) != 2 {
		t.Errorf("default route %v", d)
	}
	if a := got["auth"].(M); a["mode"] != "none" {
		t.Errorf("auth %v", a)
	}
	if in := got["in"].(M); in["type"] != "none" {
		t.Errorf("in %v", in)
	}
}

// IPA is an IpAddress varbind, for seeding rows in these tests.
func IPA(oid, ip string) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 64, Value: ip} }

// refuseBytes refuses any SET that writes these bytes to oid.
func refuseBytes(oid string, b []byte) func([]testswitch.Varbind) string {
	return func(vbs []testswitch.Varbind) string {
		for _, vb := range vbs {
			if vb.OID == oid && string(vb.Bytes) == string(b) {
				return "WrongValue: refused for the test"
			}
		}
		return ""
	}
}

// A replace keeps what was there (MODULE-STANDARD §B6): when the switch
// refuses a new auto source, after the destroy-and-make-again form took the
// old row away, the old auto source is put back.
func TestIpdtAutoSourceRefusedKeepsTheOldOne(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetIpdt(M{"autoSource": M{"ip": "198.18.99.5", "mask": "255.255.255.0"}}); err != nil {
		t.Fatal(err)
	}
	sw.Refuse = refuseBytes(ipdtAuto+".3.1", []byte{0, 0, 0, 7})
	if _, err := r.SetIpdt(M{"autoSource": M{"ip": "198.18.99.7", "mask": "255.255.255.0"}}); err == nil {
		t.Fatal("a refused auto source was reported as set")
	}
	a, _ := ipdtOf(r.readOne())["autoSource"].(M)
	if a == nil || a["ip"] != "0.0.0.5" || a["mask"] != "255.255.255.0" {
		t.Errorf("auto source after the refusal %v, want the old 0.0.0.5/255.255.255.0", a)
	}
}

// The same for a route map binding: a refused new route map leaves the old
// one bound.
func TestRouteMapBindingRefusedKeepsTheOldOne(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetRouteMapBinding(M{"ifIndex": 100000.0, "ipv4": "mapA"}); err != nil {
		t.Fatal(err)
	}
	sw.Refuse = refuseBytes(pbrTable+".3.100000.1", []byte("mapB"))
	if _, err := r.SetRouteMapBinding(M{"ifIndex": 100000.0, "ipv4": "mapB"}); err == nil {
		t.Fatal("a refused route map was reported as bound")
	}
	if b := pbrBinding(r.readOne(), 100000, 1); b == nil || b["routeMap"] != "mapA" {
		t.Errorf("binding after the refusal %v, want mapA", b)
	}
}

// A RIP text password is checked as every other key the app sends is
// (secretText): printable characters only, so a control character or a
// letter outside ASCII never reaches the switch's configuration.
func TestRipTextPasswordIsPrintableOnly(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	ip := ".198.18.99.1"
	c, x := rip2Conf+".", rsRip2Conf+"."
	if err := r.SetVarbinds(I(ripEnable, 1),
		OCT(c+"2"+ip, []byte{0, 0}), I(c+"3"+ip, 1), OCT(c+"4"+ip, []byte{}),
		I(c+"5"+ip, 1), I(c+"6"+ip, 2), I(c+"7"+ip, 2), I(c+"8"+ip, 1), IPA(c+"9"+ip, "198.18.99.1"),
		I(x+"2"+ip, 3), OCT(x+"3"+ip, []byte{}), I(x+"4"+ip, 1), I(x+"5"+ip, 1),
		I(x+"6"+ip, 1), OCT(x+"7"+ip, []byte{}), OCT(x+"8"+ip, []byte{}), I(x+"9"+ip, 3)); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	for _, bad := range []string{"pass\nword", "café", "tab\there"} {
		if _, err := r.SetRipInterface(M{"ip": "198.18.99.1", "auth": M{"mode": "text", "key": bad}}); err == nil {
			t.Errorf("%q was taken", bad)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%q reached the switch: %q", bad, got)
		}
	}
}
