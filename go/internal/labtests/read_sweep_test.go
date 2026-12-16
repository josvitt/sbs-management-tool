package labtests

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// The read sweep reads every s.readRoute the server has: a read route added
// without adding it here fails.
func TestReadSweepCoversEveryReadRoute(t *testing.T) {
	files, _ := filepath.Glob("../api/*.go")
	re := regexp.MustCompile(`s\.readRoute\("([^"]+)"`)
	want := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			want[m[1]] = true
		}
	}
	if len(want) == 0 {
		t.Fatal("found no read routes in ../api")
	}
	have := map[string]bool{}
	for _, r := range readSweepRoutes {
		have[r.Path] = true
	}
	var missing, extra []string
	for p := range want {
		if !have[p] {
			missing = append(missing, p)
		}
	}
	for p := range have {
		if !want[p] {
			extra = append(extra, p)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing)+len(extra) > 0 {
		t.Fatalf("read-sweep list differs from the server's read routes: missing %v, not a read route %v", missing, extra)
	}
}
