package reads

import (
	"strings"
	"testing"
)

// The NTP values of rlSntpConfigServerInetTable as .253 sent them on
// 11 Dec 2026: a 32.32 timestamp since 1900, a 32.32 offset and a 16.16
// signed delay.
func TestNtpDecoding(t *testing.T) {
	if got := ntpTime([]byte{0xee, 0xc7, 0x2a, 0x72, 0xe2, 0x42, 0x7c, 0x29}); got != "2026-12-12 02:05:38" {
		t.Errorf("last response %v", got)
	}
	if got := ntpTime(make([]byte, 8)); got != nil {
		t.Errorf("zero time %v, want null (never)", got)
	}
	if got := ntpOffsetMs([]byte{0, 0, 0, 0, 0xd7, 0xc3, 0x82, 0x51}); got != 842.827 {
		t.Errorf("offset %v", got)
	}
	if got := ntpOffsetMs([]byte{0xff, 0xff, 0xff, 0xff, 0x80, 0, 0, 0}); got != -500.0 {
		t.Errorf("negative offset %v", got)
	}
	if got := ntpDelayMs([]byte{0x00, 0x00, 0x1e, 0x6b}); got != 118.82 {
		t.Errorf("delay %v", got)
	}
	if got := ntpDelayMs([]byte{0xff, 0xff, 0x8d, 0x2b}); got != -448.563 {
		t.Errorf("negative delay %v", got)
	}
	if got := ntpDelayMs([]byte{1, 2}); got != nil {
		t.Errorf("short value %v, want null", got)
	}
}

func TestTimeSettingsWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	cases := []struct {
		body M
		want string
	}{
		{M{"setting": "source", "on": false}, V + ".92.1.5.0=1"},
		{M{"setting": "pcClock", "on": true}, V + ".92.1.18.0=1"},
		{M{"setting": "dhcpZone", "on": true}, V + ".92.1.17.0=1"},
		{M{"setting": "poll", "on": false}, V + ".92.2.2.5.0=2"},
		{M{"setting": "auth", "on": true}, V + ".92.2.2.8.0=1"},
		{M{"setting": "broadcast", "ipv4": true, "ipv6": false}, V + ".92.2.2.3.0=3"},
		{M{"setting": "anycast", "ipv4": true, "ipv6": true}, V + ".92.2.2.4.0=1"},
		{M{"setting": "anycast", "ipv4": false, "ipv6": true}, V + ".92.2.2.4.0=4"},
		{M{"setting": "interval", "value": 600}, V + ".92.2.1.4.0=600"},
	}
	for _, c := range cases {
		if _, err := r.SetTimeSetting(c.body); err != nil {
			t.Fatalf("%v: %v", c.body, err)
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%v sent %q, want %q", c.body, got, c.want)
		}
	}
	for _, bad := range []M{{"setting": "interval", "value": 59}, {"setting": "interval", "value": 86401}, {"setting": "nope"}} {
		if _, err := r.SetTimeSetting(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	if len(sent(sw)) != 0 {
		t.Error("a refused setting sent a SET")
	}
	sys, err := r.ReadTime()
	if err != nil {
		t.Fatal(err)
	}
	tm := sys.(M)
	sn := tm["sntp"].(M)
	if tm["method"] != "none" || tm["pcClock"] != true || tm["dhcpZone"] != true || sn["poll"] != false || sn["auth"] != true ||
		sn["broadcast"] != "ipv4" || sn["anycast"] != "ipv6" || Number(sn["pollIntervalSec"]) != 600 {
		t.Errorf("read back %v / %v", tm, sn)
	}
}

// The key value is an OctetString, so sent() shows it as 0.
func TestSntpKeysAndServers(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	keys := V + ".92.2.2.13.1"
	if _, err := r.AddSntpKey(M{"id": 7, "key": "has space"}); err == nil {
		t.Error("a key with a space was taken")
	}
	out, err := r.AddSntpKey(M{"id": 7, "key": "Lab-Key", "algorithm": "sha1", "trusted": true})
	if err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != keys+".2.7=0 "+keys+".3.7=1 "+keys+".5.7=2 "+keys+".4.7=4" {
		t.Errorf("add key sent %q", got)
	}
	if out["via"] != "key, state, algorithm and createAndGo" {
		t.Errorf("via %v", out["via"])
	}
	if _, err := r.AddSntpKey(M{"id": 7, "key": "x"}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second key 7: %v", err)
	}
	list, err := r.readKeys()
	if err != nil || len(list) != 1 || list[0].(M)["id"] != 7 || list[0].(M)["trusted"] != true || list[0].(M)["algorithm"] != "sha1" {
		t.Errorf("keys read %v %v", list, err)
	}
	if _, err := r.AddSntpServer("192.0.2.11", 7); err != nil {
		t.Fatal(err)
	}
	srv := V + ".92.2.2.17.1"
	if got := sent(sw); len(got) != 1 || got[0] != srv+".3.1.4.192.0.2.11=1 "+srv+".9.1.4.192.0.2.11=7 "+srv+".10.1.4.192.0.2.11=4" {
		t.Errorf("add server sent %q", got)
	}
	if _, err := r.DeleteSntpKey(7); err == nil || !strings.Contains(err.Error(), "192.0.2.11") {
		t.Errorf("a key in use was removed: %v", err)
	}
	if _, err := r.SetSntpServer(M{"address": "192.0.2.11", "keyId": 0, "polled": false}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != srv+".3.1.4.192.0.2.11=2 "+srv+".9.1.4.192.0.2.11=0" {
		t.Errorf("server change sent %q", got)
	}
	if _, err := r.SetSntpKeyTrusted(7, false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteSntpKey(7); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.readKeys(); len(list) != 0 {
		t.Errorf("key still listed: %v", list)
	}
	sent(sw)
	got, err := r.RestoreSntpServers()
	if err != nil {
		t.Fatal(err)
	}
	if s := sent(sw); len(s) != 1 || s[0] != V+".92.2.2.19.0=1" {
		t.Errorf("restore sent %q", s)
	}
	if strings.Contains(String(got["servers"]), "192.0.2.11") {
		t.Errorf("the hand-made server stayed: %v", got)
	}
}
