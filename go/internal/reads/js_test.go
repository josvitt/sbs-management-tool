package reads

import (
	"math"
	"testing"
)

func TestNumberIsJavaScripts(t *testing.T) {
	cases := []struct {
		in   any
		want float64
	}{
		{nil, 0}, {int64(-3), -3}, {uint64(7), 7}, {"", 0}, {" 12 ", 12}, {"0x1f", 31}, {"1e3", 1000},
		{[]byte("42"), 42}, {true, 1},
	}
	for _, c := range cases {
		if got := Number(c.in); got != c.want {
			t.Errorf("Number(%#v) = %v, want %v", c.in, got, c.want)
		}
	}
	for _, in := range []any{"abc", []byte{5}, "1,500"} {
		if got := Number(in); !math.IsNaN(got) {
			t.Errorf("Number(%#v) = %v, want NaN", in, got)
		}
	}
}

func TestNumStrIsJavaScripts(t *testing.T) {
	for f, want := range map[float64]string{0: "0", 1.5: "1.5", -2: "-2", 1e21: "1e+21", 1e-7: "1e-7", 123456789: "123456789"} {
		if got := NumStr(f); got != want {
			t.Errorf("NumStr(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestHelpers(t *testing.T) {
	m := map[int]string{1: "one", 0: "zero"}
	if Named(m, nil) != nil || Named(m, int64(1)) != "one" || Named(m, int64(9)) != "9" {
		t.Error("Named")
	}
	if Truth(int64(1)) != true || Truth(int64(2)) != false || Truth(nil) != nil {
		t.Error("Truth")
	}
	if Text([]byte(" abc \x00\x00")) != "abc" || Text([]byte("abc\x00 ")) != "abc\x00" {
		t.Error("Text")
	}
	if dn, _ := dnum("down (2)"); dn != 2 {
		t.Error("dnum display")
	}
	if dn, _ := dnum("1,500"); dn != 1500 {
		t.Error("dnum commas")
	}
	if got := ipv6Of([]int{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}); got != "fe80::1" {
		t.Errorf("ipv6Of = %q", got)
	}
	if LocaleCompare("admin", "Bob") >= 0 {
		t.Error("LocaleCompare puts admin before Bob")
	}
}

func TestPortListIsReadToALimit(t *testing.T) {
	if n := len(PortList(make([]byte, 0))); n != 0 {
		t.Fatal(n)
	}
	b := make([]byte, 64*1024)
	for i := range b {
		b[i] = 0xff
	}
	if n := len(PortList(b)); n != maxPortListBytes*8 {
		t.Fatalf("got %d ports", n)
	}
	if got := PortList([]byte{0x80, 0x01}); len(got) != 2 || got[0] != 1 || got[1] != 16 {
		t.Fatalf("got %v", got)
	}
}
