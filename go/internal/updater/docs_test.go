package updater

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// docs/UPDATE-PROTOCOL.md and docs/STORAGE.md describe the files on disk
// for a server in another language; these checks hold them to IsProtected.
func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateProtocolListsExactlyTheNamesAnUpdateNeverTouches(t *testing.T) {
	doc := readDoc(t, "UPDATE-PROTOCOL.md")
	sec := doc[strings.Index(doc, "## 5."):]
	if end := strings.Index(sec[1:], "\n## "); end >= 0 {
		sec = sec[:end+1]
	}
	start := strings.Index(sec, "```") + 3
	start += strings.Index(sec[start:], "\n")
	block := sec[start : start+strings.Index(sec[start:], "```")]
	var literal []string
	for _, n := range strings.Fields(block) {
		if !IsProtected(strings.Replace(n, "*", "x", 1)) {
			t.Errorf("%s is listed but not protected", n)
		}
		if !strings.Contains(n, "*") {
			literal = append(literal, n)
		}
	}
	var want []string
	for n := range protected {
		want = append(want, n)
	}
	sort.Strings(literal)
	sort.Strings(want)
	if strings.Join(literal, " ") != strings.Join(want, " ") {
		t.Errorf("the page lists %v, boot.go protects %v", literal, want)
	}
	if !IsProtected("history.json.tmp-12-ab") {
		t.Error("a name holding .tmp- is protected")
	}
}

func TestEveryStoreStorageListsIsOutOfAnUpdatesReach(t *testing.T) {
	doc := readDoc(t, "STORAGE.md")
	table := doc[:strings.Index(doc, "## How a file is written")]
	names := regexp.MustCompile("(?m)^\\| `([^`]+)`").FindAllStringSubmatch(table, -1)
	if len(names) < 10 {
		t.Fatalf("the table was not read: %d names", len(names))
	}
	for _, m := range names {
		top := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(strings.Split(m[1], "/")[0], "x")
		if !IsProtected(top) {
			t.Errorf("%s (%s) is not protected", m[1], top)
		}
	}
}
