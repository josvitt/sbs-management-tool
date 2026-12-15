package reads

import (
	"reflect"
	"testing"
)

func TestQosReadsIscsiAsTheSwitchHasIt(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	got, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	want := M{"on": false, "vpt": 0.0, "dscp": 0.0, "queue": 7.0, "flows": L{
		M{"port": 860, "address": "any", "index": "860.1.1.4.0.0.0.0"},
		M{"port": 3260, "address": "any", "index": "3260.1.1.4.0.0.0.0"},
	}}
	if g := got.(M)["iscsi"]; !reflect.DeepEqual(g, want) {
		t.Errorf("iscsi = %v\nwant %v", g, want)
	}
}

func TestIscsiWritesSendOnePDUEach(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	steps := []struct {
		name string
		do   func() (M, error)
		want string
	}{
		{"on", func() (M, error) { return r.SetIscsi(true) }, iscsiEnable + "=1"},
		{"profile", func() (M, error) { return r.SetIscsiProfile(5.0, 40.0, 8.0) },
			iscsiProfile + ".2.1=5 " + iscsiProfile + ".3.1=40 " + iscsiProfile + ".4.1=8"},
		{"add", func() (M, error) { return r.AddIscsiFlow(3270.0, "198.18.99.5") }, iscsiFlows + ".5.3270.1.1.4.198.18.99.5=4"},
		{"remove", func() (M, error) { return r.RemoveIscsiFlow(3270.0, "198.18.99.5") }, iscsiFlows + ".5.3270.1.1.4.198.18.99.5=6"},
		{"remove a default", func() (M, error) { return r.RemoveIscsiFlow(860.0, "any") }, iscsiFlows + ".5.860.1.1.4.0.0.0.0=6"},
		{"off", func() (M, error) { return r.SetIscsi(false) }, iscsiEnable + "=2"},
	}
	for _, c := range steps {
		if _, err := c.do(); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s sent %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIscsiRefusesBadInput(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetIscsiProfile(8.0, 0.0, 1.0); err == nil {
		t.Error("VPT 8 taken")
	}
	if _, err := r.SetIscsiProfile(0.0, 0.0, 9.0); err == nil {
		t.Error("queue 9 taken")
	}
	if _, err := r.AddIscsiFlow(0.0, "any"); err == nil {
		t.Error("port 0 taken")
	}
	if _, err := r.AddIscsiFlow(3260.0, "2001:db8::1"); err == nil {
		t.Error("an IPv6 address taken")
	}
	if _, err := r.AddIscsiFlow(3260.0, "any"); err == nil {
		t.Error("a target already there added again")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}
