package confighist

import (
	"os"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

func TestRecordListGet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SBS_CONFIG_HISTORY_DIR", "")
	t.Setenv("SBS_CONFIG_HISTORY_KEEP", "2")
	h := New(dir, vault.New(dir))
	v1, err := h.Record("192.0.2.1", "one")
	if err != nil || v1 == nil {
		t.Fatal(v1, err)
	}
	if again, _ := h.Record("192.0.2.1", "one"); again != nil {
		t.Fatal("the same text was stored again")
	}
	h.Record("192.0.2.1", "two")
	h.Record("192.0.2.1", "three")
	l := h.List("192.0.2.1")
	if len(l) != 2 || l[0].ID <= l[1].ID {
		t.Fatalf("%+v", l)
	}
	g := h.Get("192.0.2.1", l[0].ID)
	if g == nil || *g.Text != "three" || !strings.HasSuffix(g.At, "Z") {
		t.Fatalf("%+v", g)
	}
	if h.Get("192.0.2.1", v1.ID) != nil {
		t.Fatal("the oldest was kept")
	}
	if _, err := os.Stat(dir + "/.state-key"); err != nil {
		t.Fatal("no key file:", err)
	}
	if h.Get("..", l[0].ID) != nil || len(h.List("..")) != 0 {
		t.Fatal("dots")
	}
}
