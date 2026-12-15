package reads

import "testing"

func TestOctetsOfSpacedHex(t *testing.T) {
	b := octetsOf("20 01 0d b8 39 91 00 00 e6 4e 2d ff fe 4a c3 2c")
	if got := v6Text(bytesToInts(b)); got != "2001:db8:3991:0:e64e:2dff:fe4a:c32c" {
		t.Fatalf("got %q", got)
	}
	if octetsOf("hello") != nil {
		t.Fatal("text is not octets")
	}
}
