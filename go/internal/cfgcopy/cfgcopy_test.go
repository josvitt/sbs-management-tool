package cfgcopy

import (
	"reflect"
	"testing"
)

func TestWithoutBanners(t *testing.T) {
	in := "hostname sw\nbanner motd \x03\nExample MOTD\ntwo lines\n\x03\nip igmp snooping\nbanner login %Hi there%\nbanner exec #\ntext#\nend"
	got, b := WithoutBanners(in)
	if got != "hostname sw\nip igmp snooping\nend" || !reflect.DeepEqual(b, []string{"motd", "login", "exec"}) {
		t.Fatalf("%q %v", got, b)
	}
	if got, _ := WithoutBanners("a\r\nbanner motd \x03\r\nx\r\n\x03\r\nb"); got != "a\r\nb" {
		t.Fatalf("%q", got)
	}
	if _, b := WithoutBanners("a\nb"); len(b) != 0 {
		t.Fatal(b)
	}
}

// As test/switch-maint.test.js: separators ignored, the rest named in order.
func TestConfigChanges(t *testing.T) {
	sent := "hostname a\r\n!\r\nvlan 2\r\naaa server radius dynamic-author\r\nexit\r\ninterface gi1\r\n"
	got := "hostname a\nvlan 2\ninterface gi1\n description x\n"
	d, a := ConfigChanges(sent, got)
	if !reflect.DeepEqual(d, []string{"aaa server radius dynamic-author", "exit"}) || !reflect.DeepEqual(a, []string{"description x"}) {
		t.Fatalf("%v %v", d, a)
	}
	if !SameConfig("a\r\nb  \r\n\n", "a\nb") || SameConfig("a\nb", "a\nc") {
		t.Fatal("SameConfig")
	}
}
