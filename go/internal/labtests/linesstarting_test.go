package labtests

import "testing"

func TestLinesStartingLeavesSecretsOut(t *testing.T) {
	config := "hostname sw\nusername admin password encrypted abc privilege 15\nspanning-tree mode mst\n name region\n revision 9\nsnmp-server community x ro\nname data\n"
	got := linesStarting(config, "spanning-tree", "name ", "revision ", "username", "snmp")
	want := []string{"spanning-tree mode mst", "name region", "revision 9", "name data"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%q", got)
		}
	}
}
