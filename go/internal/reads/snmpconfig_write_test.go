package reads

import "testing"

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
