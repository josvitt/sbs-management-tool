package contract

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Spec is api/openapi.json, decoded.
type Spec map[string]any

// SpecPath is api/openapi.json under root.
func SpecPath(root string) string { return filepath.Join(root, "api", "openapi.json") }

// Load reads api/openapi.json under root.
func Load(root string) (Spec, error) {
	raw, err := os.ReadFile(SpecPath(root))
	if err != nil {
		return nil, err
	}
	var s Spec
	return s, json.Unmarshal(raw, &s)
}

// Paths is the spec's paths.
func (s Spec) Paths() map[string]any { return asSchema(s["paths"]) }

// Op is one operation: its method (upper case), OpenAPI path, and object.
type Op struct {
	Method string
	Path   string
	Op     map[string]any
}

// Ops is every operation, by path then method.
func (s Spec) Ops() []Op {
	var out []Op
	paths := s.Paths()
	for _, p := range sortedKeys(paths) {
		byMethod := asSchema(paths[p])
		for _, m := range sortedKeys(byMethod) {
			out = append(out, Op{strings.ToUpper(m), p, asSchema(byMethod[m])})
		}
	}
	return out
}

var colonParam = regexp.MustCompile(`:([A-Za-z0-9_]+)`)
var braceParam = regexp.MustCompile(`\{([^}]+)\}`)

// OpenAPIPath is /api/layout/:host as /api/layout/{host}.
func OpenAPIPath(p string) string { return colonParam.ReplaceAllString(p, "{$1}") }

// RoutePath is /api/layout/{host} as /api/layout/:host.
func RoutePath(p string) string { return braceParam.ReplaceAllString(p, ":$1") }

var nonWord = regexp.MustCompile(`[^A-Za-z0-9]+`)

// OperationID names an operation: post_api_layout_host.
func OperationID(method, p string) string {
	return strings.TrimSuffix(strings.ToLower(method)+nonWord.ReplaceAllString(p, "_"), "_")
}

// Validator checks an answer against the spec: "" when it fits (or the
// contract does not describe that answer yet), else why not.
func (s Spec) Validator() func(method, route string, status int, body any) string {
	sch := Schemas{Root: s}
	return func(method, route string, status int, body any) string {
		op := asSchema(asSchema(s.Paths()[OpenAPIPath(route)])[strings.ToLower(method)])
		if op == nil {
			return "not in the contract"
		}
		ok := status >= 200 && status < 300
		res := asSchema(asSchema(op["responses"])["default"])
		if ok {
			res = asSchema(asSchema(op["responses"])["200"])
		}
		if ref, _ := res["$ref"].(string); ref != "" {
			r, err := sch.resolve(ref)
			if err != nil {
				return err.Error()
			}
			res = r
		}
		content := asSchema(asSchema(res["content"])["application/json"])
		if content == nil {
			return ""
		}
		return strings.Join(sch.Validate(content["schema"], body), "; ")
	}
}

// Route is one route the server serves, from sbs-server -routes.
type Route struct {
	Method       string `json:"method"`
	Path         string `json:"path"`
	WritesSwitch bool   `json:"writesSwitch"`
}

// Routes is the server's own list of /api/ routes (POST /api/log, the
// page's error report, is not part of the contract), from prog run in a
// copy of what it reads at start.
func Routes(prog, root string) ([]Route, error) {
	dir, err := os.MkdirTemp("", "sbs-routes-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, d := range []string{"public", "rules"} {
		if err := os.CopyFS(filepath.Join(dir, d), os.DirFS(filepath.Join(root, d))); err != nil {
			return nil, err
		}
	}
	out, err := exec.Command(prog, "-routes", "-app", dir).Output()
	if err != nil {
		return nil, fmt.Errorf("sbs-server -routes: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if rest, ok := strings.CutPrefix(line, "ROUTES "); ok {
			var all []Route
			if err := json.Unmarshal([]byte(rest), &all); err != nil {
				return nil, err
			}
			var api []Route
			for _, r := range all {
				if strings.HasPrefix(r.Path, "/api/") && r.Path != "/api/log" {
					api = append(api, r)
				}
			}
			return api, nil
		}
	}
	return nil, errors.New("sbs-server -routes printed no route list")
}

// Sample is one kept answer (a line of a samples file).
type Sample struct {
	Method  string `json:"method"`
	Route   string `json:"route"`
	URL     string `json:"url"`
	Request any    `json:"request,omitempty"`
	Status  int    `json:"status"`
	Body    any    `json:"body"`
}

// ReadSamples reads samples files, one JSON object a line.
func ReadSamples(files ...string) ([]Sample, error) {
	var out []Sample
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 1<<20), 1<<28)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var s Sample
			if err := json.Unmarshal([]byte(line), &s); err != nil {
				return nil, fmt.Errorf("%s: %v", f, err)
			}
			out = append(out, s)
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Check is every sample that breaks the contract, at most 50, each once.
func (s Spec) Check(samples []Sample) []string {
	validate := s.Validator()
	seen := map[string]bool{}
	var bad []string
	for _, x := range samples {
		if err := validate(x.Method, x.Route, x.Status, x.Body); err != "" {
			line := fmt.Sprintf("%s %s (%d): %s", x.Method, x.Route, x.Status, err)
			if !seen[line] && len(bad) < 50 {
				seen[line] = true
				bad = append(bad, line)
			}
		}
	}
	sort.Strings(bad)
	return bad
}

// Secrets in a kept request: a target's are left out (the server filled
// them in from the vault; the page never sends them). Any other field whose
// name says it is a secret (a new user's password, a RADIUS or TACACS+
// shared key) is replaced by Redacted, so the contract still says the
// request has it. A key that is an SSH public key is kept: it is public.
var (
	secretName = regexp.MustCompile(`(?i)community|pass|secret|token|authkey|privkey`)
	keyName    = regexp.MustCompile(`(?i)^key$`)
	sshPublic  = regexp.MustCompile(`^(ssh-(rsa|dss|ed25519)|ecdsa-sha2-\S+) [A-Za-z0-9+/]+=*`)
)

// Redacted stands for a secret in a kept request.
const Redacted = "<redacted>"

// Scrub is a request with its secrets out, as a samples file keeps it.
func Scrub(v any) any { return scrub(v, false) }

func scrub(v any, inTarget bool) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = scrub(e, inTarget)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			str, isStr := e.(string)
			secret := secretName.MatchString(k) || (keyName.MatchString(k) && !(isStr && sshPublic.MatchString(str)))
			if secret && inTarget {
				continue
			}
			if secret && isStr {
				out[k] = Redacted
			} else {
				out[k] = scrub(e, inTarget || k == "target")
			}
		}
		return out
	}
	return v
}
