package reads

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// probeAdvancedRows are the advanced mode rows .253 made for qos-acl-probe
// (13 Dec 2026, 4.1.9.92): an IP ACL (index 9) matched by class map 5,
// which sets DSCP 10 and polices through single policer 3; an aggregate
// policer 2; policy map 5 holding the class at priority 1, bound in on
// gi1/0/4 (ifIndex 4).
func probeAdvancedRows() []testswitch.Varbind {
	n := func(oid string, v int64) testswitch.Varbind {
		return testswitch.Varbind{OID: oid, Value: testswitch.Value{Type: testswitch.Integer, Int: v}}
	}
	s := func(oid, v string) testswitch.Varbind {
		return testswitch.Varbind{OID: oid, Value: testswitch.Value{Type: testswitch.OctetString, Bytes: []byte(v)}}
	}
	return []testswitch.Varbind{
		s(qosAclT+".2.9", "sbs-probe-ip"), n(qosAclT+".3.9", 2), n(qosAclT+".4.9", 1),
		s(qosClassMap+".2.5", "sbs-probe-c"), n(qosClassMap+".3.5", 1), n(qosClassMap+".4.5", 3), n(qosClassMap+".5.5", 10),
		n(qosClassMap+".6.5", 3), n(qosClassMap+".7.5", 9), n(qosClassMap+".8.5", 0), n(qosClassMap+".13.5", 1), n(qosClassMap+".14.5", 0),
		s(qosPolicer+".2.2", "sbs-probe-agg"), n(qosPolicer+".3.2", 2), n(qosPolicer+".4.2", 2000), n(qosPolicer+".5.2", 4096),
		n(qosPolicer+".6.2", 2), n(qosPolicer+".7.2", 0), n(qosPolicer+".8.2", 1),
		s(qosPolicer+".2.3", "Policer-cm-5"), n(qosPolicer+".3.3", 1), n(qosPolicer+".4.3", 1000), n(qosPolicer+".5.3", 4096),
		n(qosPolicer+".6.3", 2), n(qosPolicer+".7.3", 0), n(qosPolicer+".8.3", 1),
		s(qosPolicyMap+".2.5", "sbs-probe-p"), n(qosPolicyMap+".3.5", 1), n(qosPolicyMap+".4.5", 1),
		n(qosPolicyClass+".2.1.5", 5), n(qosPolicyClass+".3.1.5", 5), n(qosPolicyClass+".4.1.5", 1),
		n(qosIfPolicy+".3.4.2", 5),
	}
}

func TestQosReadsAdvancedModeTables(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	empty, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	ea := empty.(M)["advanced"].(M)
	if len(ea["acls"].(L)) != 6 {
		t.Errorf("recording: %d ACLs, want 6", len(ea["acls"].(L)))
	}
	delete(ea, "acls")
	if b, _ := json.Marshal(ea); string(b) != `{"bindings":[],"classes":[],"policers":[],"policies":[]}` {
		t.Errorf("recording: advanced = %s", b)
	}
	sw.Reset(probeAdvancedRows())
	got, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	adv := got.(M)["advanced"].(M)
	delete(adv, "acls")
	b, _ := json.Marshal(adv)
	want := `{"bindings":[{"ifIndex":4,"policy":5}],` +
		`"classes":[{"acls":["sbs-probe-ip"],"action":"set-dscp","index":5,"matchAll":true,"name":"sbs-probe-c","policer":3,"value":10}],` +
		`"policers":[{"cbs":4096,"cir":2000,"exceed":"drop","index":2,"name":"sbs-probe-agg","remark":0,"type":"aggregate"},` +
		`{"cbs":4096,"cir":1000,"exceed":"drop","index":3,"name":"Policer-cm-5","remark":0,"type":"single"}],` +
		`"policies":[{"bound":true,"classes":[{"class":5,"priority":1}],"index":5,"name":"sbs-probe-p"}]}`
	if string(b) != want {
		t.Errorf("advanced =\n%s\nwant\n%s", b, want)
	}
}

// A policy map built end to end through the writes: an aggregate policer,
// a class map on the ACL, a policy map holding the class (set DSCP 10
// through the policer), bound to gi1/0/4; then taken apart in order.
func TestQosAdvancedWritesBuildAndTakeApartAPolicy(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	sw.Reset(append(probeAdvancedRows()[:3], advancedMode()))
	must := func(m M, err error) M {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	pol := must(r.AddQosPolicer("sbs-agg", 2000.0, 8192.0, "drop"))
	cl := must(r.AddQosClass("sbs-c", []any{"sbs-probe-ip"}, false))
	po := must(r.AddQosPolicy("sbs-p"))
	if got := sent(sw); len(got) != 3 || !strings.HasSuffix(got[0], ".88.10.1.8.2=4") || !strings.HasSuffix(got[1], ".88.9.1.13.1=4") || !strings.HasSuffix(got[2], ".88.11.1.3.1=4") {
		t.Errorf("one PDU a row, createAndGo last:\n%s", strings.Join(got, "\n"))
	}
	pc := must(r.SetQosPolicyClass(po["index"], cl["index"], "set-dscp", 10.0, pol["index"]))
	if pc["via"] != "priority.class" {
		t.Errorf("via = %v", pc["via"])
	}
	must(r.BindQosPolicy(4.0, po["index"]))
	sent(sw)
	got := qosRead(t, r)["advanced"].(M)
	b, _ := json.Marshal(M{"classes": got["classes"], "policies": got["policies"], "bindings": got["bindings"]})
	want := `{"bindings":[{"ifIndex":4,"policy":1}],` +
		`"classes":[{"acls":["sbs-probe-ip"],"action":"set-dscp","index":1,"matchAll":false,"name":"sbs-c","policer":2,"value":10}],` +
		`"policies":[{"bound":false,"classes":[{"class":1,"priority":1}],"index":1,"name":"sbs-p"}]}`
	if string(b) != want {
		t.Errorf("built:\n%s\nwant\n%s", b, want)
	}
	if _, err := r.DeleteQosPolicer(pol["index"]); err == nil || !strings.Contains(err.Error(), "sbs-c uses this policer") {
		t.Errorf("policer in use: %v", err)
	}
	if _, err := r.DeleteQosClass(cl["index"]); err == nil || !strings.Contains(err.Error(), "policy map holds") {
		t.Errorf("class in a policy: %v", err)
	}
	if _, err := r.SetQosPolicyClass(7.0, cl["index"], "none", nil, nil); err == nil {
		t.Error("a policy map that is not there was taken")
	}
	sent(sw)
	must(r.BindQosPolicy(4.0, 0.0))
	must(r.DeleteQosPolicy(po["index"]))
	must(r.DeleteQosClass(cl["index"]))
	must(r.DeleteQosPolicer(pol["index"]))
	got = qosRead(t, r)["advanced"].(M)
	if len(got["classes"].(L))+len(got["policies"].(L))+len(got["policers"].(L))+len(got["bindings"].(L)) != 0 {
		t.Errorf("left behind: %v", got)
	}
	if b, _ := json.Marshal(got["acls"]); !strings.Contains(string(b), `{"index":9,"name":"sbs-probe-ip","type":"ip"}`) {
		t.Errorf("acls = %s", b)
	}
}

// advancedMode is QoS in advanced mode (rlQosModeGlobalCfgTable mode 3).
func advancedMode() testswitch.Varbind {
	return testswitch.Varbind{OID: qosCfg(2), Value: testswitch.Value{Type: testswitch.Integer, Int: 3}}
}

// .253 refuses these tables outside advanced mode; the app says so first
// and sends nothing.
func TestQosAdvancedWritesNeedAdvancedMode(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for _, err := range []error{
		func() error { _, e := r.AddQosPolicer("x", 1000.0, 4096.0, "drop"); return e }(),
		func() error { _, e := r.AddQosClass("x", []any{"sbs-ref-ip"}, true); return e }(),
		func() error { _, e := r.AddQosPolicy("x"); return e }(),
		func() error { _, e := r.BindQosPolicy(4.0, 0.0); return e }(),
		func() error { _, e := r.SetQosPortsTrusted(true); return e }(),
	} {
		if err == nil || !strings.Contains(err.Error(), "Set the QoS mode to Advanced first") {
			t.Errorf("in basic mode: %v", err)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent in basic mode: %v", got)
	}
}

func TestQosAdvancedWritesRefuseBadInput(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	sw.Reset(append(probeAdvancedRows(), advancedMode()))
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"bad name", func() error { _, e := r.AddQosPolicy("has space"); return e }(), "1 to 32 letters"},
		{"name taken", func() error { _, e := r.AddQosPolicy("sbs-probe-p"); return e }(), "already a policy map"},
		{"no such ACL", func() error { _, e := r.AddQosClass("x", []any{"nope"}, true); return e }(), "no ACL named nope"},
		{"four ACLs", func() error { _, e := r.AddQosClass("x", []any{"a", "b", "c", "d"}, true); return e }(), "1 to 3 ACLs"},
		{"rate", func() error { _, e := r.AddQosPolicer("x", 1.0, 4096.0, "drop"); return e }(), "rate"},
		{"exceed", func() error { _, e := r.AddQosPolicer("x", 1000.0, 4096.0, "explode"); return e }(), "none, drop or remark"},
		{"bound", func() error { _, e := r.DeleteQosPolicy(5.0); return e }(), "port uses"},
		{"dscp", func() error { _, e := r.SetQosPolicyClass(5.0, 5.0, "set-dscp", 64.0, nil); return e }(), "DSCP value"},
		{"single policer", func() error { _, e := r.SetQosPolicyClass(5.0, 5.0, "none", nil, 3.0); return e }(), "no aggregate policer 3"},
	} {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, c.err, c.want)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent on refused input: %v", got)
	}
}

// TCP congestion avoidance: .253 answers 1 (disabled) to both objects; the
// write sets the after-reboot one, 0 for on.
func TestTcpCongestionReadsAndSetsAfterReboot(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	d, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(d.(M)["tcpCongestion"]); string(b) != `{"afterReboot":false,"on":false}` {
		t.Errorf("tcpCongestion = %s", b)
	}
	if _, err := r.SetTcpCongestion(true); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != wrtdReset+"=0" {
		t.Errorf("sent %v", got)
	}
}

func TestVlanRateMakesChangesAndRemovesItsRow(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	m, err := r.SetVlanRate(10.0, 1000.0, 4096.0)
	if err != nil {
		t.Fatal(err)
	}
	if m["via"] != "createAndGo" {
		t.Errorf("via %v", m["via"])
	}
	if _, err := r.SetVlanRate(10.0, 2000.0, 4096.0); err != nil {
		t.Fatal(err)
	}
	rates := qosRead(t, r)["vlanRates"]
	if b, _ := json.Marshal(rates); string(b) != `[{"cbs":4096,"cir":2000,"on":true,"vlan":10}]` {
		t.Errorf("vlanRates = %s", b)
	}
	if _, err := r.SetVlanRate(10.0, 0.0, nil); err != nil {
		t.Fatal(err)
	}
	want := []string{vlanRate + ".2.10=1 " + vlanRate + ".3.10=1000 " + vlanRate + ".4.10=4096 " + vlanRate + ".5.10=4",
		vlanRate + ".2.10=1 " + vlanRate + ".3.10=2000 " + vlanRate + ".4.10=4096", vlanRate + ".5.10=6"}
	if got := sent(sw); !reflect.DeepEqual(got, want) {
		t.Errorf("sent\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func qosRead(t *testing.T, r *R) M {
	t.Helper()
	d, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	return d.(M)
}
