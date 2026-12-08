package testapp

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The parity cases (test/parity/README.md): each request, made to the real
// server with a recorded switch behind it on real SNMP, gets exactly the
// recorded answer, bar what the case's ignore names.
func TestParity(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts the server")
	}
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	all, err := LoadCases(root)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string][]CaseFile{}
	var order []string
	for _, cf := range all {
		c := cf.Case
		if c.Name == "" || c.Request.Method == "" || c.Request.URL == "" || c.Expect.Status == 0 {
			t.Errorf("%s: a case needs name, request.method, request.url and expect.status", cf.File)
		}
		if !strings.HasPrefix(cf.File, c.Recording+"/") {
			t.Errorf("%s sits under its recording (%s)", cf.File, c.Recording)
		}
		if _, ok := by[c.Recording]; !ok {
			order = append(order, c.Recording)
		}
		by[c.Recording] = append(by[c.Recording], cf)
	}
	if len(by["switch-253"]) < 150 || len(by["switch-254"]) < 30 {
		t.Fatalf("too few cases: %d for switch-253, %d for switch-254", len(by["switch-253"]), len(by["switch-254"]))
	}
	for _, rec := range order {
		cases := by[rec]
		t.Run(rec, func(t *testing.T) {
			t.Parallel()
			app, err := Start(Options{Recording: rec})
			if err != nil {
				t.Fatal(err)
			}
			defer app.Stop()
			for _, cf := range cases {
				c := cf.Case
				st, got, problems, err := app.Run(c)
				if err != nil {
					t.Errorf("%s: %v", cf.File, err)
					continue
				}
				for _, p := range problems {
					t.Errorf("%s: %s", cf.File, p)
				}
				if st != c.Expect.Status {
					t.Errorf("%s: status %d, expected %d", cf.File, st, c.Expect.Status)
					continue
				}
				if d := Differences(c.Expect.Body, got, c.Ignore); len(d) > 0 {
					more := ""
					if len(d) > 5 {
						more = fmt.Sprintf(" and %d more", len(d)-5)
						d = d[:5]
					}
					t.Errorf("%s: %s%s (go run ./cmd/parity-record after a change meant to change it)", cf.File, strings.Join(d, ", "), more)
				}
			}
		})
	}
}

func TestDifferences(t *testing.T) {
	m := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	l := func(v ...any) []any { return v }
	for _, tc := range []struct {
		a, b   any
		ignore []string
		want   []string
	}{
		{m("a", 1.0, "b", l(1.0, 2.0), "at", 5.0), m("a", 1.0, "b", l(1.0, 3.0), "at", 6.0), []string{"/at"}, []string{"/b/1"}},
		{m("rows", l(m("t", 1.0, "v", 2.0), m("t", 2.0, "v", 2.0))), m("rows", l(m("t", 9.0, "v", 2.0), m("t", 8.0, "v", 2.0))), []string{"/rows/*/t"}, nil},
		{m("a", 1.0), m("a", 1.0, "b", 2.0), nil, []string{"/b (added)"}},
		{l(1.0), l(1.0, 2.0), nil, []string{"/ (length 1 != 2)"}},
		{m("samples", l(1.0)), m("samples", l(1.0, 2.0)), []string{"/samples"}, nil},
	} {
		if got := Differences(tc.a, tc.b, tc.ignore); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Differences(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
