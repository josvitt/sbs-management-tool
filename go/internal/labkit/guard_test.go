package labkit

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestOnlyTheLabSwitchIsAccepted(t *testing.T) {
	env := envOf(map[string]string{"SBS_LAB_HOST": "192.168.98.253"})
	if h, err := AssertLabHost("192.168.98.253", env); err != nil || h != "192.168.98.253" {
		t.Fatalf("the lab switch: %q %v", h, err)
	}
	for _, h := range []string{"192.168.98.254", "192.168.98.25"} {
		if _, err := AssertLabHost(h, env); err == nil || !strings.Contains(err.Error(), "not the lab switch") {
			t.Errorf("%s: %v", h, err)
		}
	}
	if _, err := AssertLabHost("192.168.98.253", envOf(nil)); err == nil || !strings.Contains(err.Error(), "SBS_LAB_HOST is not set") {
		t.Errorf("no SBS_LAB_HOST: %v", err)
	}
}

func TestASecretLineIsNeverPrintedPastItsFirstWord(t *testing.T) {
	for _, l := range []string{
		"snmp-server community s3cr3t rw view Default",
		"username admin password encrypted 0123abcd privilege 15",
		"radius-server key Sup3rKey",
		"enable password level 15 encrypted abcdef",
		"tacacs-server host 10.0.0.1 key k3y",
		"crypto certificate 1 import",
	} {
		if m, want := MaskLine(l), strings.Fields(l)[0]+" …"; m != want {
			t.Errorf("%q: %q, want %q", l, m, want)
		}
	}
	for l, want := range map[string]string{
		"interface GigabitEthernet1/0/4": "interface GigabitEthernet1/0/4",
		"vlan database":                  "vlan database",
		`description "test port here"`:   `description "test …`,
	} {
		if m := MaskLine(l); m != want {
			t.Errorf("%q: %q, want %q", l, m, want)
		}
	}
	d := DescribeChanges(Changes{Dropped: []string{"snmp-server community s3cr3t ro"}, Added: []string{"vlan 1001"}})
	if strings.Contains(d, "s3cr3t") || !strings.Contains(d, "1 line(s) gone: snmp-server …") || !strings.Contains(d, "1 line(s) new: vlan 1001") {
		t.Errorf("changes: %q", d)
	}
	if d := DescribeChanges(Changes{}); d != "no difference" {
		t.Errorf("no changes: %q", d)
	}
}

func TestTheBackupFolderIsPerRunOrGivenByHand(t *testing.T) {
	d, err := RunDir(envOf(map[string]string{"SBS_LAB_BACKUP_DIR": "/b", "GITHUB_RUN_ID": "42", "GITHUB_RUN_ATTEMPT": "2"}), "")
	if err != nil || d != filepath.Join("/b", "run-42-2") {
		t.Errorf("in Actions: %q %v", d, err)
	}
	want, _ := filepath.Abs("/x/y")
	if d, err := RunDir(envOf(nil), "/x/y"); err != nil || d != want {
		t.Errorf("by hand: %q %v", d, err)
	}
	if _, err := RunDir(envOf(nil), ""); err == nil || !strings.Contains(err.Error(), "--dir") {
		t.Errorf("neither: %v", err)
	}
}

func TestOldBackupFoldersArePrunedNewestKept(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		d := filepath.Join(root, "run-"+string(rune('0'+i))+"-1")
		os.Mkdir(d, 0o755)
		at := time.Now().Add(-time.Duration(5-i) * time.Minute)
		os.Chtimes(d, at, at)
	}
	os.Mkdir(filepath.Join(root, "keep-me"), 0o755)
	gone := PruneBackups(root, 2)
	sort.Strings(gone)
	if strings.Join(gone, ",") != "run-0-1,run-1-1,run-2-1" {
		t.Errorf("pruned %v", gone)
	}
	ents, _ := os.ReadDir(root)
	var left []string
	for _, e := range ents {
		left = append(left, e.Name())
	}
	sort.Strings(left)
	if strings.Join(left, ",") != "keep-me,run-3-1,run-4-1" {
		t.Errorf("left %v", left)
	}
}
