package reads

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The requests snmp-config.js takes down a path Go does not follow go to Node.
func TestSnmpConfigUnsupported(t *testing.T) {
	m := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	for _, c := range []struct {
		action string
		body   map[string]any
		want   bool
	}{
		{"community-add-apply", m("cfg", m("community", "c")), false},
		{"community-add-apply", m("cfg", m("community", "c", "view", 5.0)), true},
		{"community-add-apply", m("cfg", m("community", "c", "access", "toString")), true},
		{"community-modify-apply", m("cfg", m("community", m())), true},
		{"status-set-apply", m("cfg", m("oid", "constructor")), true},
		{"recipient-add-apply", m("cfg", m("ip", "192.0.2.1", "version", "3")), false},
		{"recipient-add-apply", m("cfg", m("ip", "192.0.2.1", "version", "__proto__")), true},
		{"recipient-add-apply", m("cfg", m("ip", "192.0.2.1", "ntype", "inform", "timeout", "x")), true},
		{"recipient-add-apply", m("cfg", m("ip", "192.0.2.1", "ntype", "inform", "retries", 1e12)), true},
		{"recipient-add-apply", m("cfg", m("ip", "192.0.2.1", "ntype", "trap", "timeout", "x")), false},
		{"group-add-apply", m("cfg", m("group", 7.0)), true},
		{"group-modify-apply", m("cfg", m("group", "g", "levels", m("authPriv", m("read", 1.0)))), true},
		{"user-delete-apply", m("key", m("index", []any{1.0})), true},
		{"target-row-delete-apply", m("key", m("destroyOid", "1.3.6.1.6.3.12.1.2.1.9.1.2")), false},
		{"target-row-delete-apply", m("key", m("destroyOid", "1.3.6.1.6.3.12.1.2.1.9.x")), true},
		{"target-row-delete-apply", m("key", m("destroyOid", "1.3.6.1.2.1")), false},
	} {
		if got := SnmpConfigUnsupported(c.action, c.body); got != c.want {
			t.Errorf("%s %v: %v, want %v", c.action, c.body, got, c.want)
		}
	}
}

// A trap recipient is the rows "snmp-server host 192.168.10.101 traps version
// 2c" made on .253 (17 Dec 2026): the target row carries the two extension
// rows (rlTargetAddrExtTable, snmpTargetAddrExtTable) in its createAndGo PDU.
// Before them comes the group mapping: .253 sends traps only to a
// target made after its security name maps to v1v2SuperGroup.
func TestTheTrapRecipientCarriesTheExtensionRows(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	out, known, err := r.SnmpConfigApply("recipient-add-apply", map[string]any{"cfg": map[string]any{
		"ip": "192.0.2.77", "port": 162.0, "ntype": "trap", "version": "2c", "community": "sbstrap1"}})
	if !known || err != nil {
		t.Fatalf("known %v err %v", known, err)
	}
	if !out["applied"].(M)["ok"].(bool) {
		t.Fatalf("applied %v", out["applied"])
	}
	idx := idxStr(cat([]byte("TR-"), []byte{192, 0, 2, 77}))
	var target []testswitch.Varbind
	pdus := sw.TakeSets()
	gi := lenIdx([]int{2}, cat([]byte("TR-"), []byte{192, 0, 2, 77}))
	if len(pdus) == 0 || pdus[0][0].OID != scVacmS2G+".3."+gi || string(pdus[0][0].Value.Bytes) != trapGroup ||
		pdus[0][len(pdus[0])-1].OID != scVacmS2G+".5."+gi || pdus[0][len(pdus[0])-1].Num() != 4 {
		t.Errorf("the group mapping must be made first: %+v", pdus)
	}
	for _, pdu := range pdus {
		if len(pdu) > 0 && pdu[len(pdu)-1].OID == scTargetAddr+".9."+idx {
			target = pdu
		}
	}
	if target == nil {
		t.Fatal("no target address PDU")
	}
	got := map[string]testswitch.Varbind{}
	for _, vb := range target {
		got[vb.OID] = vb
	}
	if vb, ok := got[scRlTargetAddrExt+".1."+idx]; !ok || vb.Value.Type != testswitch.OctetString || len(vb.Value.Bytes) != 0 {
		t.Errorf("rlTargetAddrMagicUsedInIndex: %+v (present %v)", vb, ok)
	}
	if vb, ok := got[scTargetAddrExt+".1."+idx]; !ok || len(vb.Value.Bytes) != 0 {
		t.Errorf("snmpTargetAddrTMask: %+v (present %v)", vb, ok)
	}
	if vb, ok := got[scTargetAddrExt+".2."+idx]; !ok || vb.Num() != 484 {
		t.Errorf("snmpTargetAddrMMS: %+v (present %v)", vb, ok)
	}
	if target[len(target)-1].Num() != 4 {
		t.Errorf("the PDU must end with createAndGo: %+v", target[len(target)-1])
	}
}

// Deleting the recipient also removes its group mapping, last.
func TestTheTrapRecipientDeleteRemovesItsGroup(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if out, _, err := r.SnmpConfigApply("recipient-add-apply", map[string]any{"cfg": map[string]any{
		"ip": "192.0.2.77", "ntype": "trap", "version": "2c", "community": "sbstrap1"}}); err != nil || !out["applied"].(M)["ok"].(bool) {
		t.Fatalf("add: %v %v", out, err)
	}
	sw.TakeSets()
	idx := idxStr(cat([]byte("TR-"), []byte{192, 0, 2, 77}))
	out, _, err := r.SnmpConfigApply("recipient-delete-apply", map[string]any{"key": map[string]any{"index": idx}})
	if err != nil || !out["applied"].(M)["ok"].(bool) {
		t.Fatalf("delete: %v %v", out, err)
	}
	got := sent(sw)
	gi := lenIdx([]int{2}, cat([]byte("TR-"), []byte{192, 0, 2, 77}))
	if len(got) == 0 || got[len(got)-1] != scVacmS2G+".5."+gi+"=6" {
		t.Errorf("delete sent %q, want the group mapping destroyed last", got)
	}
}
