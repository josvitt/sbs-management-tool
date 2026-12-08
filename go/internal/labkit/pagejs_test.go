package labkit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The page's write code loads in the engine, its pure helpers answer as in
// the browser, and its fetch reaches the app with the page's own request.
func TestPageWrites(t *testing.T) {
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		got["path"], got["method"], got["type"] = r.URL.Path, r.Method, r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[{"oid":"1.2.3","ok":true}]}`))
	}))
	defer srv.Close()
	k := &Kit{Root: root, Base: srv.URL}
	for _, kind := range []string{"switch", "acl", "vlan"} {
		p, err := k.LoadPageWrites(kind, "")
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if kind == "vlan" {
			v, err := p.Call("setPortBit", "00", 4, true)
			if err != nil || v != "10" {
				t.Errorf("setPortBit: %v %v", v, err)
			}
			if p.S("VLAN_LIST_OIDS.0") == "" {
				t.Errorf("VLAN_LIST_OIDS not read")
			}
			s := p.Obj(map[string]any{"target": map[string]any{"host": "192.0.2.10"}, "host": "192.0.2.10"})
			r, err := p.Call("apiPost", "/api/snmp/set", map[string]any{"x": 1})
			if err != nil || (J{V: r}).G("status").I() != 200 || got["path"] != "/api/snmp/set" || got["method"] != "POST" || got["x"] != 1.0 {
				t.Errorf("apiPost: %v %v %v", r, err, got)
			}
			if _, err := p.Call("(async function (s) { s.health = { a: 1 }; })", s); err != nil {
				t.Fatal(err)
			}
			if p.Export(s).G("health", "a").I() != 1 {
				t.Errorf("a kept object lost its change: %v", p.Export(s))
			}
			if _, err := p.Call("(async function () { throw new Error('refused'); })"); err == nil || err.Error() != "refused" {
				t.Errorf("a thrown error: %v", err)
			}
		}
		p.Close()
	}
}
