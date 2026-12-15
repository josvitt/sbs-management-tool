// Command parity-record writes the parity cases
// (test/parity/<recording>/*.json, test/parity/README.md): for every
// example request in the API contract (api/openapi.json x-example), what
// the app answers with a recorded switch behind it.
//
//	go run ./cmd/parity-record              all recordings
//	go run ./cmd/parity-record switch-253   one
//
// Each recording is replayed twice, by two separate runs of the app. A
// value that differs between them (a time, a temp folder) is listed in the
// case's ignore; a case whose status differs is left out and reported. Run
// it after a change that is meant to change an answer, and read the diff:
// every changed line is a changed answer.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

var readURL = regexp.MustCompile(`/(read|list|status|get|walk|history|summary|snapshot)\b`)

// The recordings, and which examples each answers: .253 every one (the
// examples were made on it), .254 the reads that need no setup.
var recordings = []struct {
	name   string
	wanted func(method string, op, ex map[string]any) bool
}{
	{"switch-253", func(string, map[string]any, map[string]any) bool { return true }},
	{"switch-254", func(method string, op, ex map[string]any) bool {
		u, _ := ex["url"].(string)
		return op["x-writes-switch"] != true && (method == "GET" || readURL.MatchString(u)) && ex["varbinds"] == nil && ex["before"] == nil
	}},
}

// What two runs on one machine can agree on and another machine need not:
// history grows with the time the app has run, an update check depends on
// GitHub, a ping's time is the network's, the serial ports and the app's
// own address are the machine's, and how many requests a full read took
// counts every request the switch saw while it ran, and the port use is
// over the whole seconds since the previous collection (0 or 1 here).
var updateCheck = []string{"/available", "/checkError", "/checkedAt", "/current", "/latest"}
var alwaysIgnore = map[string][]string{
	"GET /api/history":            {"/samples"},
	"GET /api/history/hosts":      {"/hosts/*/samples"},
	"GET /api/update/status":      updateCheck,
	"POST /api/update/settings":   updateCheck,
	"POST /api/ping":              {"/ms"},
	"GET /api/serial/ports":       {"/error", "/ports"},
	"POST /api/syslog/collectors": {"/ourAddress"},
	"POST /api/syslog/configure":  {"/address"},
	"GET /api/collector/snapshot": {"/data/readStats", "/data/portUtilization/seconds"},
	"POST /api/collect/now":       {"/data/readStats", "/data/portUtilization/seconds"},
}

// Keys that hold a time or a duration wherever they appear.
var volatileKeys = map[string]bool{"ms": true, "durationMs": true, "elapsedMs": true, "previousElapsedMs": true, "at": true,
	"now": true, "checkedAt": true, "collectedAt": true, "savedAt": true, "readAt": true}

func volatilePointers(v any, at []string, version string, out *[]string) {
	switch x := v.(type) {
	case []any:
		for i, e := range x {
			volatilePointers(e, append(append([]string{}, at...), fmt.Sprint(i)), version, out)
		}
	case map[string]any:
		for k, e := range x {
			next := append(append([]string{}, at...), k)
			_, isNum := e.(float64)
			s, isStr := e.(string)
			if (volatileKeys[k] && (isNum || isStr)) || (isStr && s == version) {
				*out = append(*out, "/"+strings.Join(next, "/"))
			} else {
				volatilePointers(e, next, version, out)
			}
		}
	}
}

var index = regexp.MustCompile(`/\d+(/|$)`)

// fold is pointers that differ, the array indices of a repeated path
// folded to *.
func fold(pointers []string) []string {
	by := map[string][]string{}
	var order []string
	for _, p := range pointers {
		pattern := p
		for index.MatchString(pattern) {
			pattern = index.ReplaceAllString(pattern, "/*$1")
		}
		if _, ok := by[pattern]; !ok {
			order = append(order, pattern)
		}
		by[pattern] = append(by[pattern], p)
	}
	var out []string
	for _, pattern := range order {
		if len(by[pattern]) > 2 {
			out = append(out, pattern)
		} else {
			out = append(out, by[pattern]...)
		}
	}
	sort.Strings(out)
	return out
}

var nonWord = regexp.MustCompile(`[^A-Za-z0-9]+`)

func slug(method, p string) string {
	s := strings.TrimPrefix(p, "/api")
	s = strings.NewReplacer("{", "", "}", "").Replace(s)
	return strings.TrimRight(strings.ToLower(method)+nonWord.ReplaceAllString(s, "-"), "-")
}

type result struct {
	status   int
	body     any
	problems []string
}

func recordOnce(recording string, cases []testapp.Case) ([]result, error) {
	app, err := testapp.Start(testapp.Options{Recording: recording})
	if err != nil {
		return nil, err
	}
	defer app.Stop()
	var out []result
	for _, c := range cases {
		st, body, problems, err := app.Run(c)
		if err != nil {
			out = append(out, result{0, err.Error(), []string{err.Error()}})
			continue
		}
		out = append(out, result{st, body, problems})
	}
	return out, nil
}

func main() {
	root, err := testswitch.Root()
	if err != nil {
		fail(err)
	}
	spec, err := contract.Load(root)
	if err != nil {
		fail(err)
	}
	version, err := contract.Version(root)
	if err != nil {
		fail(err)
	}
	only := ""
	if len(os.Args) > 1 {
		only = os.Args[1]
	}
	for _, rec := range recordings {
		if only != "" && only != rec.name {
			continue
		}
		var cases []testapp.Case
		var files []string
		for _, o := range spec.Ops() {
			ex, _ := o.Op["x-example"].(map[string]any)
			if ex == nil || !rec.wanted(o.Method, o.Op, ex) {
				continue
			}
			c := map[string]any{"name": o.Method + " " + o.Path, "recording": rec.name,
				"request": map[string]any{"method": o.Method, "url": ex["url"]}}
			if ex["body"] != nil {
				c["request"].(map[string]any)["body"] = ex["body"]
			}
			setup := map[string]any{}
			for _, k := range []string{"varbinds", "before"} {
				if ex[k] != nil {
					setup[k] = ex[k]
				}
			}
			if len(setup) > 0 {
				c["setup"] = setup
			}
			raw, _ := json.Marshal(c)
			var tc testapp.Case
			if err := json.Unmarshal(raw, &tc); err != nil {
				fail(err)
			}
			cases = append(cases, tc)
			files = append(files, slug(o.Method, o.Path)+".json")
		}
		fmt.Printf("%s: %d cases, two runs...\n", rec.name, len(cases))
		first, err := recordOnce(rec.name, cases)
		if err != nil {
			fail(err)
		}
		second, err := recordOnce(rec.name, cases)
		if err != nil {
			fail(err)
		}
		dir := filepath.Join(root, "test", "parity", rec.name)
		os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(err)
		}
		written := 0
		for i, c := range cases {
			a, b := first[i], second[i]
			if a.status != b.status || len(a.problems) > 0 || len(b.problems) > 0 {
				why := strings.Join(append(a.problems, b.problems...), "; ")
				if a.status != b.status {
					why = fmt.Sprintf("status %d then %d", a.status, b.status)
				}
				fmt.Printf("  left out %s: %s\n", c.Name, why)
				continue
			}
			always := alwaysIgnore[c.Name]
			var diffs []string
			for _, d := range testapp.Differences(a.body, b.body, always) {
				if i := strings.Index(d, " ("); i >= 0 {
					d = d[:i]
				}
				diffs = append(diffs, d)
			}
			volatilePointers(a.body, nil, version, &diffs)
			seen := map[string]bool{}
			var ignore []string
			for _, p := range append(append([]string{}, always...), fold(diffs)...) {
				if !seen[p] {
					seen[p] = true
					ignore = append(ignore, p)
				}
			}
			sort.Strings(ignore)
			c.Expect.Status, c.Expect.Body = a.status, a.body
			c.Ignore = ignore
			out, err := contract.MarshalFile(c)
			if err != nil {
				fail(err)
			}
			if err := os.WriteFile(filepath.Join(dir, files[i]), out, 0o644); err != nil {
				fail(err)
			}
			written++
		}
		fmt.Printf("  wrote %d cases to test/parity/%s\n", written, rec.name)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
