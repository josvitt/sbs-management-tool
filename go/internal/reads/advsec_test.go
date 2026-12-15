package reads

import (
	"fmt"
	"strings"
	"testing"
)

func advsec(t *testing.T, r *R) M {
	t.Helper()
	v, err := r.ReadAdvsec()
	if err != nil {
		t.Fatal(err)
	}
	return v.(M)
}

func TestAdvsecReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	m := advsec(t, r)
	rs := m["radiusServer"].(M)
	if rs["enabled"] != false || fmt.Sprint(rs["authPort"]) != "1812" || fmt.Sprint(rs["acctPort"]) != "1813" || rs["defaultKeyMd5"] != "" {
		t.Errorf("RADIUS server %v", rs)
	}
	if st := m["radiusStats"].(M); fmt.Sprint(st["authRequests"]) != "0" || fmt.Sprint(st["acctRequests"]) != "0" {
		t.Errorf("stats %v", st)
	}
	das := m["das"].(M)
	if fmt.Sprint(das["port"]) != "1700" || das["delimiter"] != "@" || das["enforceServerKey"] != true || das["enforceTimestamp"] != false ||
		das["handleDisablePort"] != true || das["handleBouncePort"] != true || das["stripping"] != "none" {
		t.Errorf("DAS %v", das)
	}
	if m["fips"] != "disabled" {
		t.Errorf("fips %v", m["fips"])
	}
	sc := m["sshClient"].(M)
	if sc["method"] != "password" || sc["username"] != "anonymous" || sc["serverAuth"] != false {
		t.Errorf("ssh client %v", sc)
	}
	keys := sc["keys"].(L)
	if len(keys) != 2 || keys[0].(M)["type"] != "RSA" || !strings.HasPrefix(keys[0].(M)["md5"].(string), "MD5:") {
		t.Errorf("ssh client keys %v", keys)
	}
	alg := sc["algorithms"].(M)
	if mac := asStrings(alg["mac"]); len(mac) != 3 || mac[0] != "hmac-sha2-256" {
		t.Errorf("algorithms %v", alg)
	}
	if ssd := m["ssd"].(M); ssd["shared"] != false {
		t.Errorf("ssd %v", ssd)
	}
	if v, err := r.ReadCaCertificates(); err != nil || len(v.(M)["certificates"].(L)) == 0 {
		t.Errorf("CA certificates %v %v", v, err)
	}
}

func TestAdvsecRadiusServerWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetRadiusServerGlobal(M{"enabled": true, "authPort": 1645, "trapAuthFailure": true}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sent(sw), "|")
	for _, want := range []string{V + ".226.1.0=1", V + ".226.3.0=1645", V + ".226.7.0=1"} {
		if !strings.Contains(got, want) {
			t.Errorf("sent %s, want %s", got, want)
		}
	}
	if _, err := r.SetRadiusServerGlobal(M{"authPort": 70000}); err == nil {
		t.Error("port 70000 accepted")
	}
	if _, err := r.SetRadiusServerDefaultKey(M{"key": "sbslab-key"}); err != nil {
		t.Fatal(err)
	}
	if d := advsec(t, r)["radiusServer"].(M)["defaultKeyMd5"]; d == "" {
		t.Error("default key digest not shown")
	}
	if _, err := r.SetRadiusServerDefaultKey(M{"none": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRadiusServerGroup(M{"name": "sbslab", "privilege": 7, "vlan": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRadiusServerUser(M{"name": "sbsuser", "group": "sbslab", "password": "pw-sbslab"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetRadiusServerNas(M{"address": "192.0.2.10", "key": "nas-key"}); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	rs := advsec(t, r)["radiusServer"].(M)
	g, u, n := rs["groups"].(L), rs["users"].(L), rs["nas"].(L)
	if len(g) != 1 || g[0].(M)["name"] != "sbslab" || fmt.Sprint(g[0].(M)["privilege"]) != "7" || fmt.Sprint(g[0].(M)["vlan"]) != "1" {
		t.Errorf("groups %v", g)
	}
	if len(u) != 1 || u[0].(M)["name"] != "sbsuser" || u[0].(M)["group"] != "sbslab" || u[0].(M)["passwordMd5"] == "" {
		t.Errorf("users %v", u)
	}
	if len(n) != 1 || n[0].(M)["address"] != "192.0.2.10" || n[0].(M)["useDefault"] != false || n[0].(M)["keyMd5"] == "" {
		t.Errorf("nas %v", n)
	}
	if _, err := r.SetRadiusServerUser(M{"name": "newone"}); err == nil {
		t.Error("a user with no group or password accepted")
	}
	for _, del := range []func() (M, error){
		func() (M, error) { return r.DeleteRadiusServerUser(M{"name": "sbsuser"}) },
		func() (M, error) { return r.DeleteRadiusServerGroup(M{"name": "sbslab"}) },
		func() (M, error) { return r.DeleteRadiusServerNas(M{"address": "192.0.2.10"}) },
	} {
		if _, err := del(); err != nil {
			t.Fatal(err)
		}
	}
	rs = advsec(t, r)["radiusServer"].(M)
	if len(rs["groups"].(L))+len(rs["users"].(L))+len(rs["nas"].(L)) != 0 {
		t.Errorf("rows left %v", rs)
	}
	sent(sw)
	if _, err := r.ClearRadiusServer("rejected"); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".226.13.0=1" {
		t.Errorf("clear %q", got)
	}
	if _, err := r.ClearRadiusServer("everything"); err == nil {
		t.Error("unknown clear accepted")
	}
}

func TestAdvsecDasKeysSshAndSupplicants(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetDas(M{"port": 3799, "delimiter": "#"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetDasClient(M{"address": "192.0.2.11", "key": "coa-key"}); err != nil {
		t.Fatal(err)
	}
	das := advsec(t, r)["das"].(M)
	if fmt.Sprint(das["port"]) != "3799" || das["delimiter"] != "#" || len(das["clients"].(L)) != 1 {
		t.Errorf("DAS %v", das)
	}
	if _, err := r.DeleteDasClient(M{"address": "192.0.2.11"}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.AddKey(M{"chain": "sbslab", "id": 3, "key": "chainkey", "accept": M{"start": "2026-01-01 00:00:00", "end": "2027-01-01 00:00:00"}}); err != nil {
		t.Fatal(err)
	}
	kc := advsec(t, r)["keyChains"].(L)
	if len(kc) != 1 || kc[0].(M)["chain"] != "sbslab" || fmt.Sprint(kc[0].(M)["id"]) != "3" {
		t.Fatalf("key chains %v", kc)
	}
	if _, err := r.AddKey(M{"chain": "sbslab", "id": 3, "key": "chainkey", "accept": M{"start": "2026-13-01 00:00:00"}}); err == nil {
		t.Error("month 13 accepted")
	}
	if _, err := r.DeleteKey(M{"chain": "sbslab"}); err != nil {
		t.Fatal(err)
	}
	if kc := advsec(t, r)["keyChains"].(L); len(kc) != 0 {
		t.Errorf("chain left %v", kc)
	}

	sent(sw)
	if _, err := r.AddSshTrustedServer(M{"address": "192.0.2.12", "fingerprint": "00112233445566778899AABBCCDDEEFF"}); err != nil {
		t.Fatal(err)
	}
	tr := advsec(t, r)["sshClient"].(M)["trusted"].(L)
	if len(tr) != 1 || tr[0].(M)["address"] != "192.0.2.12" || tr[0].(M)["fingerprint"] != "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff" {
		t.Fatalf("trusted %v", tr)
	}
	if _, err := r.DeleteSshTrustedServer(M{"address": "192.0.2.12", "fingerprint": "00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddSshTrustedServer(M{"address": "192.0.2.12", "fingerprint": "00:11"}); err == nil {
		t.Error("short fingerprint accepted")
	}
	sent(sw)
	if _, err := r.SetSshClientAlgorithms("mac", []any{"hmac-sha2-512", "hmac-sha2-256"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, V+".78.3.13.0=") {
		t.Errorf("algorithms sent %s", got)
	}
	if mac := asStrings(advsec(t, r)["sshClient"].(M)["algorithms"].(M)["mac"]); len(mac) != 2 || mac[0] != "hmac-sha2-512" {
		t.Errorf("mac after %v", mac)
	}

	if _, err := r.SetSupplicant(M{"name": "sbslab", "username": "lab", "password": "pw", "description": "lab"}); err != nil {
		t.Fatal(err)
	}
	sp := advsec(t, r)["supplicants"].(L)
	if len(sp) != 1 || sp[0].(M)["username"] != "lab" || sp[0].(M)["passwordMd5"] == "" {
		t.Fatalf("supplicants %v", sp)
	}
	if _, err := r.DeleteSupplicant(M{"name": "sbslab"}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.AddRevocation(M{"issuer": "sbslab CA", "serial": "0A1B"}); err != nil {
		t.Fatal(err)
	}
	rv := advsec(t, r)["revocations"].(L)
	if len(rv) != 1 || rv[0].(M)["issuer"] != "sbslab CA" || rv[0].(M)["serial"] != "0a1b" {
		t.Fatalf("revocations %v", rv)
	}
	if _, err := r.DeleteRevocation(M{"issuer": "sbslab CA", "serial": "0a1b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddRevocation(M{"issuer": "x", "serial": "zz"}); err == nil {
		t.Error("serial zz accepted")
	}
}

func asStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case []string:
		return x
	case L:
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
	}
	return out
}
