package snmpx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// rules/proven-reads.json is a record: per product line, the objects a
// read-only recording proved safe to read. Nothing on it may be an object
// rules/never-read.json forbids, and every recording it names is here.
func TestProvenReadsNamesNothingTheAppMustNeverRead(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if err := LoadRules(root); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "rules", "proven-reads.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Products map[string]struct {
			Objects   [][2]string `json:"objects"`
			NotProven [][2]string `json:"notProven"`
			Evidence  []struct {
				Recording string `json:"recording"`
			} `json:"evidence"`
		} `json:"products"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Products) == 0 || len(neverRead) == 0 {
		t.Fatal("nothing was read")
	}
	for line, p := range f.Products {
		for _, o := range append(p.Objects, p.NotProven...) {
			for _, r := range neverRead {
				if under(o[1], r.Column) || under(r.Column, o[1]) {
					t.Errorf("%s lists %s, which holds or is %s", line, o[0], r.Name)
				}
			}
		}
		if len(p.Evidence) == 0 {
			t.Errorf("%s has no recording", line)
		}
		for _, e := range p.Evidence {
			if _, err := os.Stat(filepath.Join(root, e.Recording)); err != nil {
				t.Errorf("%s: %v", line, err)
			}
		}
	}
}
