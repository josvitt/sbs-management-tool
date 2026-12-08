package testapp

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// SNMPv3 offline: the server reads through an SNMPv3 agent written apart
// from its SNMP library (testswitch.StartV3), with one user for each pair
// of methods the app offers, and refuses the targets it must.
func TestSNMPv3(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts the server")
	}
	agent, err := testswitch.StartV3(testswitch.SystemGroup(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	app, err := Start(Options{Env: map[string]string{"COLLECT_INITIAL_DELAY_MS": "3600000"}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	target := func(v3 any) map[string]any {
		return map[string]any{"host": "127.0.0.1", "port": agent.Port, "version": "3", "timeout": 1500, "retries": 0, "v3": v3}
	}
	get := func(v3 any) (int, string) {
		st, raw, err := app.Do("POST", "/api/snmp/get", map[string]any{"target": target(v3), "oids": []string{"sysName.0", "sysUpTime.0", "sysObjectID.0"}})
		if err != nil {
			t.Fatal(err)
		}
		return st, string(raw)
	}
	reads := func(st int, raw string) bool {
		var b struct {
			Results []struct {
				Value any `json:"value"`
			} `json:"results"`
		}
		json.Unmarshal([]byte(raw), &b)
		for _, r := range b.Results {
			if r.Value == "v3-switch" {
				return st == 200
			}
		}
		return false
	}
	for _, u := range agent.Users {
		if st, raw := get(u); !reads(st, raw) {
			t.Errorf("%s/%s: %d %.160s", u.AuthProtocol, u.PrivProtocol, st, raw)
		}
	}
	for _, u := range agent.Users[4:6] {
		st, raw, err := app.Do("POST", "/api/snmp/walk", map[string]any{"target": target(u), "oid": "1.3.6.1.2.1.1"})
		if err != nil || st != 200 {
			t.Errorf("walk %s/%s: %d %v %.160s", u.AuthProtocol, u.PrivProtocol, st, err, raw)
		}
	}
	// A wrong password is refused by the agent, not read.
	bad := agent.Users[3]
	bad.AuthKey = "wrong-pass-1234"
	if st, raw := get(bad); reads(st, raw) {
		t.Errorf("a wrong authentication password read: %d", st)
	}
	u0 := agent.Users[3]
	with := func(f func(*testswitch.V3User)) testswitch.V3User { u := u0; f(&u); return u }
	for name, v3 := range map[string]any{
		"no user":                        map[string]any{},
		"privacy without authentication": with(func(u *testswitch.V3User) { u.AuthProtocol = "none" }),
		"no privacy password":            with(func(u *testswitch.V3User) { u.PrivKey = "" }),
		"no authentication password":     with(func(u *testswitch.V3User) { u.AuthKey = "" }),
		"an unknown method":              with(func(u *testswitch.V3User) { u.AuthProtocol = "sha3" }),
		"DES":                            with(func(u *testswitch.V3User) { u.PrivProtocol = "des" }),
	} {
		if st, raw := get(v3); st == 200 || reads(st, raw) {
			t.Errorf("%s was not refused: %d %s", name, st, fmt.Sprintf("%.120s", raw))
		}
	}
}
