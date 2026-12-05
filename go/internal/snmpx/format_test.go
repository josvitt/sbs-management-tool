package snmpx

import "testing"

// Values whose text the Node server gives, checked here where the two
// languages could part: rounding, digit grouping, time spans, addresses.
func TestFormatting(t *testing.T) {
	cases := []struct{ got, want string }{
		{groupDigits("1234567"), "1,234,567"},
		{groupDigits("-1234"), "-1,234"},
		{groupDigits("999"), "999"},
		{FormatTimeTicks(239218000), "27d 16h 29m 40s"},
		{FormatTimeTicks(105), "1.05s"},
		{FormatTimeTicks(0), "0s"},
		{FormatTimeTicks(360000), "1h 0m 0s"},
		{formatBitsPerSecond(2500000000), "2.5 Gbps"},
		{formatBitsPerSecond(2250000000), "2.3 Gbps"}, // JavaScript's toFixed rounds this half up
		{formatBitsPerSecond(1000000000), "1 Gbps"},
		{formatBitsPerSecond(10000000), "10 Mbps"},
		{formatBitsPerSecond(4294967295), "unknown (use HighSpeed)"},
		{formatBitsPerSecond(512), "512 bps"},
		{ipv6Text([]byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}), "2001:db8::1"},
		{ipv6Text([]byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1}), "fe80::1:0:0:1"},
		{bitRanges([]byte{0xf0, 0x80}), "1-4, 9"},
	}
	for i, c := range cases {
		if c.got != c.want {
			t.Errorf("case %d: got %q, want %q", i, c.got, c.want)
		}
	}
}

func TestOIDCompare(t *testing.T) {
	if OIDCompare("1.3.6.1.2", "1.3.6.1.10") >= 0 || OIDCompare("1.3", "1.3.0") >= 0 || OIDCompare("1.3.6", "1.3.6") != 0 {
		t.Fatal("OIDs must sort by their numbers")
	}
}
