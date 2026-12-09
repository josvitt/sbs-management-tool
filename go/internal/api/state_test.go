package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

func roundJSON(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// testdata/credentials-cases.json was made by credentials.js publicState
// and mergeForSave, so the port is checked against Node's own answers.
func TestCredentialsAsNode(t *testing.T) {
	raw, err := os.ReadFile("testdata/credentials-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Stored      map[string]any `json:"stored"`
		PublicState any            `json:"publicState"`
		Merges      []struct {
			Name     string `json:"name"`
			Incoming []any  `json:"incoming"`
			Expect   []any  `json:"expect"`
		} `json:"merges"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	st := &vault.State{Doc: cases.Stored}
	b, _ := json.Marshal(cases.Stored)
	_ = json.Unmarshal(b, st)
	if got := roundJSON(t, publicState(cases.Stored)); !reflect.DeepEqual(got, cases.PublicState) {
		t.Errorf("publicState:\n got %v\nwant %v", got, cases.PublicState)
	}
	if strings.Contains(string(mustJSON(publicState(cases.Stored))), "secretA") {
		t.Error("a secret left the server")
	}
	for _, c := range cases.Merges {
		if got := roundJSON(t, mergeForSave(c.Incoming, st)); !reflect.DeepEqual(got, c.Expect) {
			t.Errorf("%s:\n got %v\nwant %v", c.Name, got, c.Expect)
		}
	}
	// A switch with no id and none saved gets a new one.
	got := mergeForSave([]any{map[string]any{"target": map[string]any{"host": "198.51.100.1"}}}, st)
	if id, _ := got[0].(map[string]any)["id"].(string); len(id) != 16 {
		t.Errorf("new id %q", id)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestStateRoutes(t *testing.T) {
	s := New(t.TempDir())
	if w := call(s, "PUT", "/api/state", "", map[string]any{"switches": "no"}); w.Code != 400 || !strings.Contains(w.Body.String(), "switches must be an array.") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	sw := map[string]any{"id": "a1", "target": map[string]any{"host": "192.0.2.1", "community": "c-secret"}, "ssh": map[string]any{"username": "admin", "password": "p-secret"}}
	w := call(s, "PUT", "/api/state", "", map[string]any{"switches": []any{sw}, "activeId": "a1"})
	var put map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &put)
	if w.Code != 200 || put["saved"] != true || put["storage"].(map[string]any)["stored"] != true || put["storage"].(map[string]any)["key"] != "key file (new)" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if fi, err := os.Stat(filepath.Join(s.AppDir, ".state-key")); err != nil || fi.Size() != 32 {
		t.Fatalf("key file %v", err)
	}
	w = call(s, "GET", "/api/state", "", nil)
	if strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("secrets in %s", w.Body)
	}
	var got struct {
		State      map[string]any `json:"state"`
		Unreadable bool           `json:"unreadable"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	one := got.State["switches"].([]any)[0].(map[string]any)
	if got.State["activeId"] != "a1" || !reflect.DeepEqual(one["saved"], map[string]any{"community": true, "sshPassword": true}) || got.Unreadable {
		t.Fatalf("%s", w.Body)
	}
	// The page sends it back without the secrets: they are kept.
	call(s, "PUT", "/api/state", "", map[string]any{"switches": []any{one}})
	st, _ := s.Vault.Load()
	if st.Switches[0]["target"].(map[string]any)["community"] != "c-secret" || st.Switches[0]["ssh"].(map[string]any)["password"] != "p-secret" || st.Doc["activeId"] != nil {
		t.Fatalf("%v", st.Doc)
	}
	// A file that cannot be read is kept aside, not overwritten.
	_ = os.WriteFile(filepath.Join(s.AppDir, "state.enc"), []byte("not encrypted, and long enough to try"), 0o600)
	w = call(s, "GET", "/api/state", "", nil)
	if !strings.Contains(w.Body.String(), `"unreadable":true`) || !strings.Contains(w.Body.String(), `"state":null`) {
		t.Fatalf("%s", w.Body)
	}
	call(s, "PUT", "/api/state", "", map[string]any{"switches": []any{}})
	kept, _ := filepath.Glob(filepath.Join(s.AppDir, "state.enc.unreadable-*"))
	if len(kept) != 1 {
		t.Fatalf("kept %v", kept)
	}
	if w := call(s, "DELETE", "/api/state", "", nil); strings.TrimSpace(w.Body.String()) != `{"cleared":true}` {
		t.Fatalf("%s", w.Body)
	}
	if _, err := os.Stat(filepath.Join(s.AppDir, "state.enc")); !os.IsNotExist(err) {
		t.Fatal("state.enc still there")
	}
	if w := call(s, "GET", "/api/state", "", nil); !strings.Contains(w.Body.String(), `"state":null`) || !strings.Contains(w.Body.String(), `"stored":false`) {
		t.Fatalf("%s", w.Body)
	}
}

func TestLayoutRoutes(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "layouts.json"), []byte(`{"old":{"panels":[1]}}`), 0o644)
	s := New(dir)
	if w := call(s, "GET", "/api/layout/old", "", nil); strings.TrimSpace(w.Body.String()) != `{"layout":{"panels":[1]}}` {
		t.Fatalf("the saved file was not read: %s", w.Body)
	}
	if w := call(s, "PUT", "/api/layout/sw1", "", map[string]any{"panels": "x"}); w.Code != 400 || !strings.Contains(w.Body.String(), "panels array required") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w := call(s, "PUT", "/api/layout/192.0.2.1", "", map[string]any{"panels": []any{map[string]any{"id": "cpu<1>"}}, "console": map[string]any{"path": "COM3", "baudRate": "9600", "password": "no"}})
	if strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatalf("%s", w.Body)
	}
	var got struct {
		Layout map[string]any `json:"layout"`
	}
	_ = json.Unmarshal(call(s, "GET", "/api/layout/192.0.2.1", "", nil).Body.Bytes(), &got)
	if !reflect.DeepEqual(got.Layout["console"], map[string]any{"path": "COM3", "baudRate": 9600.0}) || !reflect.DeepEqual(got.Layout["refresh"], map[string]any{}) || got.Layout["savedAt"] == nil {
		t.Fatalf("%v", got.Layout)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "layouts.json"))
	if !strings.Contains(string(b), "\n  \"192.0.2.1\": {") || !strings.Contains(string(b), "cpu<1>") {
		t.Fatalf("%s", b)
	}
	call(s, "DELETE", "/api/layout/192.0.2.1", "", nil)
	if w := call(s, "GET", "/api/layout/192.0.2.1", "", nil); strings.TrimSpace(w.Body.String()) != `{"layout":null}` {
		t.Fatalf("%s", w.Body)
	}
	if w := call(s, "GET", "/api/layout/__proto__", "", nil); strings.TrimSpace(w.Body.String()) != `{"layout":null}` {
		t.Fatalf("%s", w.Body)
	}
}

// Only switches with an SNMP host are saved, each once: a tab with no SNMP
// details is not kept, and neither is a second entry for one switch.
func TestStateKeepsOneEntryPerSwitch(t *testing.T) {
	s := New(t.TempDir())
	list := []any{
		map[string]any{"target": map[string]any{"host": "192.0.2.1", "community": "c1"}},
		map[string]any{"console": map[string]any{"path": "COM3", "baudRate": 9600}},
		map[string]any{"target": map[string]any{"host": " 192.0.2.1 ", "port": 161}},
		map[string]any{"target": map[string]any{"host": ""}},
		map[string]any{"target": map[string]any{"host": "192.0.2.1", "port": 1161}},
		"not a switch",
	}
	if w := call(s, "PUT", "/api/state", "", map[string]any{"switches": list}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	st, _ := s.Vault.Load()
	var got []string
	for _, sw := range st.Switches {
		got = append(got, snmpKey(sw["target"].(map[string]any)))
	}
	if !reflect.DeepEqual(got, []string{"192.0.2.1:161", "192.0.2.1:1161"}) {
		t.Fatalf("saved %v", got)
	} // A list saved before this, with both kinds in it, is served without them.
	if !s.Vault.Save(map[string]any{"switches": list[:5]}) {
		t.Fatal("save")
	}
	w := call(s, "GET", "/api/state", "", nil)
	var served struct {
		State struct {
			Switches []map[string]any `json:"switches"`
		} `json:"state"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &served)
	if len(served.State.Switches) != 2 || strings.Contains(w.Body.String(), "COM3") {
		t.Fatalf("served %s", w.Body)
	}
}

// An unreadable layouts.json is moved aside, not overwritten by the next
// save, so the other switches' layouts can still be got back.
func TestUnreadableLayoutsKept(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "layouts.json")
	_ = os.WriteFile(file, []byte(`{"old":{"panels":[1]`), 0o644)
	s := New(dir)
	if w := call(s, "PUT", "/api/layout/sw1", "", map[string]any{"panels": []any{}}); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	kept, _ := filepath.Glob(file + ".unreadable-*")
	if len(kept) != 1 {
		t.Fatalf("kept %v", kept)
	}
	if b, _ := os.ReadFile(kept[0]); string(b) != `{"old":{"panels":[1]` {
		t.Fatalf("kept %q", b)
	}
}

// The collector is given the same switches the page restores: one entry
// per switch, the first, whatever the host's case or spaces.
func TestCollectorSwitchesKeepable(t *testing.T) {
	got := keepableSwitches([]map[string]any{
		{"id": "a", "target": map[string]any{"host": "Switch.lan"}},
		{"id": "b", "target": map[string]any{"host": " switch.lan ", "port": 161}},
		{"id": "c", "console": map[string]any{"path": "COM3"}},
		{"id": "d", "target": map[string]any{"host": "192.0.2.1"}},
	})
	var ids []any
	for _, sw := range got {
		ids = append(ids, sw["id"])
	}
	if !reflect.DeepEqual(ids, []any{"a", "d"}) {
		t.Fatalf("kept %v", ids)
	}
}

// A saved SSH password is filled in only for the host it was saved for, read
// the same way when it is saved and when it is filled in.
func TestSavedSshPasswordFollowsOneHostRule(t *testing.T) {
	s := New(t.TempDir())
	sw := func(sshHost any) map[string]any {
		return map[string]any{"target": map[string]any{"host": "192.0.2.1"},
			"ssh": map[string]any{"host": sshHost, "username": "admin", "password": "pw"}}
	}
	for _, h := range []any{false, 0.0, nil, ""} {
		if !s.Vault.Save(map[string]any{"switches": []any{sw(h)}}) {
			t.Fatal("save")
		}
		if got := s.resolveSsh(map[string]any{"host": "192.0.2.1", "username": "admin"})["password"]; got != "pw" {
			t.Errorf("ssh.host %v: the switch's own host got %v", h, got)
		}
		for _, other := range []any{"false", "0", false, "null", ""} {
			if got := s.resolveSsh(map[string]any{"host": other, "username": "admin"})["password"]; got != nil {
				t.Errorf("ssh.host %v: host %#v got the password", h, other)
			}
		}
	}
	if !s.Vault.Save(map[string]any{"switches": []any{sw(" SW1.lan ")}}) {
		t.Fatal("save")
	}
	if got := s.resolveSsh(map[string]any{"host": "sw1.LAN", "username": "admin"})["password"]; got != "pw" {
		t.Errorf("named host got %v", got)
	}
	if sshKey(sw(false)["ssh"].(map[string]any), sw(false)["target"].(map[string]any)) != "192.0.2.1:22:admin" {
		t.Error("sshKey disagrees")
	}
}
