package reads

import (
	"encoding/json"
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
	if b, _ := json.Marshal(empty.(M)["advanced"]); string(b) != `{"bindings":[],"classes":[],"policers":[],"policies":[]}` {
		t.Errorf("recording: advanced = %s", b)
	}
	sw.Reset(probeAdvancedRows())
	got, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got.(M)["advanced"])
	want := `{"bindings":[{"ifIndex":4,"policy":5}],` +
		`"classes":[{"acls":["sbs-probe-ip"],"action":"set-dscp","index":5,"matchAll":true,"name":"sbs-probe-c","policer":3,"value":10}],` +
		`"policers":[{"cbs":4096,"cir":2000,"exceed":"drop","index":2,"name":"sbs-probe-agg","remark":0,"type":"aggregate"},` +
		`{"cbs":4096,"cir":1000,"exceed":"drop","index":3,"name":"Policer-cm-5","remark":0,"type":"single"}],` +
		`"policies":[{"bound":true,"classes":[{"class":5,"priority":1}],"index":5,"name":"sbs-probe-p"}]}`
	if string(b) != want {
		t.Errorf("advanced =\n%s\nwant\n%s", b, want)
	}
}
