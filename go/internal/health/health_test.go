package health

import (
	"reflect"
	"testing"
)

func TestToFixed(t *testing.T) {
	for _, c := range []struct {
		f    float64
		d    int
		want string
	}{{12.345, 1, "12.3"}, {0.5, 0, "1"}, {2.5, 0, "3"}, {99.95, 1, "100.0"}, {1.005, 2, "1.00"}, {0, 1, "0.0"}, {7, 2, "7.00"}} {
		if got := toFixed(c.f, c.d); got != c.want {
			t.Errorf("toFixed(%v, %d) = %q, want %q", c.f, c.d, got, c.want)
		}
	}
}

func TestCompressPortNames(t *testing.T) {
	got := compressPortNames([]string{"gi1/0/1", "gi1/0/4", "gi1/0/5", "gi1/0/6", "te1/0/1", "te1/0/2", "Po1", "tw1/0/17", "tw1/0/18"})
	want := []string{"gi1/0/1", "gi1/0/4-6", "tw1/0/17-18", "te1/0/1-2", "Po1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFormatBridgeId(t *testing.T) {
	if got, _ := formatBridgeId("80 01 00 11 22 33 44 55"); got != "32769 (32768 + 1)  00:11:22:33:44:55" {
		t.Errorf("got %q", got)
	}
	if got, _ := formatBridgeId("short"); got != "short" {
		t.Errorf("got %q", got)
	}
}

func TestDecodePortList(t *testing.T) {
	if got := decodePortList("c0 01", true); !reflect.DeepEqual(got, []int{1, 2, 16}) {
		t.Errorf("got %v", got)
	}
	if got := decodePortList("", true); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestKinds(t *testing.T) {
	if k := lldpKind(Cell{"value": "24 00"}, nil); k != "phone" {
		t.Errorf("lldp %q", k)
	}
	if k := cdpKind(Cell{"value": "00 00 00 28"}); k != "switch" {
		t.Errorf("cdp %q", k)
	}
}
