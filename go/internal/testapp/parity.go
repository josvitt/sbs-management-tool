package testapp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The parity cases (test/parity/README.md): a request to the app with a
// recorded switch behind it, and the answer it must give.

// Redacted stands for a secret in a case's request; the recorded switch is
// sent LabSecret in its place.
const (
	Redacted  = "<redacted>"
	LabSecret = "Contract-Test-Pass-7q"
)

// Case is one test/parity/<recording>/*.json.
type Case struct {
	Name      string `json:"name"`
	Recording string `json:"recording"`
	Setup     *struct {
		Varbinds []json.RawMessage `json:"varbinds,omitempty"`
		Before   []struct {
			Method  string            `json:"method"`
			URL     string            `json:"url"`
			Body    any               `json:"body,omitempty"`
			Capture map[string]string `json:"capture,omitempty"`
		} `json:"before,omitempty"`
	} `json:"setup,omitempty"`
	Request struct {
		Method string `json:"method"`
		URL    string `json:"url"`
		Body   any    `json:"body,omitempty"`
	} `json:"request"`
	Expect struct {
		Status int `json:"status"`
		Body   any `json:"body"`
	} `json:"expect"`
	Ignore []string `json:"ignore,omitempty"`
}

// CaseFile is a case and its file under test/parity.
type CaseFile struct {
	File string
	Case Case
}

// LoadCases reads every case under root/test/parity, by recording then name.
func LoadCases(root string) ([]CaseFile, error) {
	dir := filepath.Join(root, "test", "parity")
	recs, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []CaseFile
	for _, r := range recs {
		if !r.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(dir, r.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, r.Name(), f.Name()))
			if err != nil {
				return nil, err
			}
			var c Case
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, fmt.Errorf("%s/%s: %v", r.Name(), f.Name(), err)
			}
			out = append(out, CaseFile{r.Name() + "/" + f.Name(), c})
		}
	}
	return out, nil
}

// Unredact puts LabSecret where a case holds Redacted.
func Unredact(v any) any {
	switch x := v.(type) {
	case string:
		if x == Redacted {
			return LabSecret
		}
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Unredact(e)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = Unredact(e)
		}
		return out
	}
	return v
}

// Run makes a case's setup and request, the switch reset to its recording
// first: the status, the answer (decoded JSON, or a string when it is not
// JSON), and what went wrong in the setup.
func (a *App) Run(c Case) (int, any, []string, error) {
	var extra []testswitch.Varbind
	var problems []string
	if c.Setup != nil {
		for _, raw := range c.Setup.Varbinds {
			vb, err := testswitch.ParseRecorded(raw)
			if err != nil {
				return 0, nil, nil, err
			}
			extra = append(extra, vb)
		}
	}
	if err := a.Reset(extra); err != nil {
		return 0, nil, nil, err
	}
	body := Unredact(c.Request.Body)
	if c.Setup != nil {
		for _, b := range c.Setup.Before {
			st, raw, err := a.Do(b.Method, b.URL, Unredact(b.Body))
			if err != nil {
				return 0, nil, nil, err
			}
			var answer map[string]any
			json.Unmarshal(raw, &answer)
			if st < 200 || st > 299 {
				msg, _ := answer["error"].(string)
				problems = append(problems, fmt.Sprintf("its setup %s answered %d %s", b.URL, st, msg))
			}
			if m, ok := body.(map[string]any); ok {
				for to, from := range b.Capture {
					m[to] = answer[from]
				}
			}
		}
	}
	st, raw, err := a.Do(c.Request.Method, c.Request.URL, body)
	if err != nil {
		return 0, nil, problems, err
	}
	var got any
	if json.Unmarshal(raw, &got) != nil {
		got = string(raw)
	}
	return st, got, problems, nil
}

// matches says a JSON pointer, with * for any one key or index, names at.
func matches(pointer string, at []string) bool {
	parts := strings.Split(pointer, "/")[1:]
	if len(parts) != len(at) {
		return false
	}
	for i, p := range parts {
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		if p != "*" && p != at[i] {
			return false
		}
	}
	return true
}

func pointer(at []string) string {
	parts := make([]string, len(at))
	for i, k := range at {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
	}
	return "/" + strings.Join(parts, "/")
}

func ignored(ignore []string, at []string) bool {
	for _, p := range ignore {
		if matches(p, at) {
			return true
		}
	}
	return false
}

// Differences is every place a and b differ, as JSON pointers, skipping
// what ignore names (and everything under it).
func Differences(a, b any, ignore []string) []string {
	var out []string
	var walk func(a, b any, at []string)
	walk = func(a, b any, at []string) {
		if ignored(ignore, at) {
			return
		}
		next := func(k string) []string { return append(append([]string{}, at...), k) }
		if x, ok := a.([]any); ok {
			if y, ok := b.([]any); ok {
				if len(x) != len(y) {
					out = append(out, fmt.Sprintf("%s (length %d != %d)", pointer(at), len(x), len(y)))
				}
				for i := 0; i < len(x) && i < len(y); i++ {
					walk(x[i], y[i], next(strconv.Itoa(i)))
				}
				return
			}
		}
		if x, ok := a.(map[string]any); ok {
			if y, ok := b.(map[string]any); ok {
				keys := map[string]bool{}
				for k := range x {
					keys[k] = true
				}
				for k := range y {
					keys[k] = true
				}
				sorted := make([]string, 0, len(keys))
				for k := range keys {
					sorted = append(sorted, k)
				}
				sort.Strings(sorted)
				for _, k := range sorted {
					xv, inA := x[k]
					yv, inB := y[k]
					switch {
					case inA && inB:
						walk(xv, yv, next(k))
					case !ignored(ignore, next(k)):
						if inA {
							out = append(out, pointer(next(k))+" (missing)")
						} else {
							out = append(out, pointer(next(k))+" (added)")
						}
					}
				}
				return
			}
		}
		if !reflect.DeepEqual(a, b) {
			out = append(out, pointer(at))
		}
	}
	walk(a, b, nil)
	return out
}
