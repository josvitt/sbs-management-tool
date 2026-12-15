package reads

import (
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

var trailing00 = regexp.MustCompile(`(00)+$`)

// sentBytes is each SET's varbinds as oid=hex for octet strings, oid=n else.
func sentBytes(sw *testswitch.Switch) []string {
	var out []string
	for _, pdu := range sw.TakeSets() {
		var vbs []string
		for _, vb := range pdu {
			if vb.Value.Type == testswitch.OctetString {
				vbs = append(vbs, vb.OID+"="+trailing00.ReplaceAllString(hex.EncodeToString(vb.Value.Bytes), ""))
			} else {
				vbs = append(vbs, vb.OID+"="+strconv.FormatInt(vb.Num(), 10))
			}
		}
		out = append(out, strings.Join(vbs, " "))
	}
	return out
}

func TestMulticastReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadMulticast()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	if m["bridgeFiltering"] != false {
		t.Errorf("bridge filtering %v", m["bridgeFiltering"])
	}
	if l := m["unregFiltering"].(L); len(l) != 0 {
		t.Errorf("unregistered %v", l)
	}
	vl := m["vlans"].(L)
	if len(vl) != 7 {
		t.Fatalf("vlans %v", vl)
	}
	v11 := vl[2].(M)
	if v11["vlan"] != 11 || v11["ipv4"].(M)["forwarding"] != "mac-group" || v11["ipv6"].(M)["forwarding"] != "mac-group" {
		t.Errorf("VLAN 11 %v", v11)
	}
	if fa := v11["forwardAll"].(M); len(fa["static"].(L)) != 0 || len(fa["forbidden"].(L)) != 0 {
		t.Errorf("forward all %v", fa)
	}
}

func TestMulticastBridgeWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetBridgeFiltering(true); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 1 || got[0] != V+".55.1.0=1" {
		t.Errorf("filtering %q", got)
	}
	if _, err := r.SetForwardingMethod(M{"vlan": 11, "family": "ipv6", "method": "ip-src-group"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 1 || got[0] != V+".117.2.1.3.2.11=3" {
		t.Errorf("forwarding %q", got)
	}
	// Port 5 a static IPv4 router port of VLAN 11: out of forbidden, then
	// into static, each list grown from the empty one the switch sends.
	if _, err := r.SetRouterPort(M{"vlan": 11, "family": "ipv4", "ifIndex": 5, "state": "static"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 2 || got[0] != V+".55.5.5.1.12.1.11=" || got[1] != V+".55.5.5.1.11.1.11=08" {
		t.Errorf("router port %q", got)
	}
	// Then forbidden: out of static first.
	if _, err := r.SetRouterPort(M{"vlan": 11, "family": "ipv4", "ifIndex": 5, "state": "forbidden"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 2 || got[0] != V+".55.5.5.1.11.1.11=" || got[1] != V+".55.5.5.1.12.1.11=08" {
		t.Errorf("router port forbidden %q", got)
	}
	if _, err := r.SetForwardAll(M{"vlan": 10, "ifIndex": 6, "state": "static"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 2 || got[1] != "1.3.6.1.2.1.17.7.1.2.4.1.2.10=04" {
		t.Errorf("forward all %q", got)
	}
	if _, err := r.SetForwardAll(M{"vlan": 10, "ifIndex": 6, "state": "none"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 1 || got[0] != "1.3.6.1.2.1.17.7.1.2.4.1.2.10= 1.3.6.1.2.1.17.7.1.2.4.1.3.10=" {
		t.Errorf("forward all none %q", got)
	}
	if _, err := r.SetUnregistered(M{"ifIndex": 9, "mode": "filtering"}); err != nil {
		t.Fatal(err)
	}
	if got := sentBytes(sw); len(got) != 1 || got[0] != V+".55.4.1.0=0080" {
		t.Errorf("unregistered %q", got)
	}
	m, _ := r.ReadMulticast()
	if l := m.(M)["unregFiltering"].(L); len(l) != 1 || l[0] != 9 {
		t.Errorf("read back %v", l)
	}
	for _, bad := range []func() error{
		func() error { _, err := r.SetBridgeFiltering(nil); return err },
		func() error {
			_, err := r.SetForwardingMethod(M{"vlan": 11, "family": "ipv5", "method": "ip-group"})
			return err
		},
		func() error {
			_, err := r.SetForwardingMethod(M{"vlan": 11, "family": "ipv4", "method": "src"})
			return err
		},
		func() error {
			_, err := r.SetRouterPort(M{"vlan": 0, "family": "ipv4", "ifIndex": 5, "state": "static"})
			return err
		},
		func() error {
			_, err := r.SetRouterPort(M{"vlan": 11, "family": "ipv4", "ifIndex": 5, "state": "dynamic"})
			return err
		},
		func() error { _, err := r.SetForwardAll(M{"vlan": 11, "ifIndex": 0, "state": "static"}); return err },
		func() error { _, err := r.SetUnregistered(M{"ifIndex": 5, "mode": "drop"}); return err },
	} {
		if bad() == nil {
			t.Error("a bad body was taken")
		}
	}
}

func TestWithPortBitGrowsAndClears(t *testing.T) {
	if got := hex.EncodeToString(withPortBit(nil, 10, true)); got != "0040" {
		t.Errorf("grow %s", got)
	}
	if got := hex.EncodeToString(withPortBit([]byte{0xff}, 1, false)); got != "7f" {
		t.Errorf("clear %s", got)
	}
}
