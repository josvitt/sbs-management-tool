package testapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The HTTP API contract (api/openapi.json, api/README.md): it names every
// route the app serves and nothing else; it is OpenAPI 3.1 whose schemas
// compile; every example request it holds, replayed against the real
// server answering from a recorded switch, gets an answer that fits it.

func loadSpec(t *testing.T) (string, contract.Spec) {
	t.Helper()
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	spec, err := contract.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, spec
}

func TestContractNamesEveryRoute(t *testing.T) {
	root, spec := loadSpec(t)
	prog, err := Program(root)
	if err != nil {
		t.Fatal(err)
	}
	routes, err := contract.Routes(prog, root)
	if err != nil {
		t.Fatal(err)
	}
	served := map[string]bool{}
	for _, r := range routes {
		served[r.Method+" "+contract.OpenAPIPath(r.Path)] = true
	}
	listed := map[string]bool{}
	for _, op := range spec.Ops() {
		listed[op.Method+" "+op.Path] = true
	}
	for r := range served {
		if !listed[r] {
			t.Errorf("%s has no entry in api/openapi.json (go run ./cmd/api-contract samples, then draft)", r)
		}
	}
	for r := range listed {
		if !served[r] {
			t.Errorf("api/openapi.json has %s, which the app no longer serves", r)
		}
	}
}

func TestContractIsWellFormed(t *testing.T) {
	_, spec := loadSpec(t)
	if spec["openapi"] != "3.1.0" {
		t.Errorf("openapi is %v", spec["openapi"])
	}
	info, _ := spec["info"].(map[string]any)
	if info["title"] == nil || info["version"] == nil {
		t.Error("info needs a title and a version")
	}
	sch := contract.Schemas{Root: spec}
	for _, o := range spec.Ops() {
		name := o.Method + " " + o.Path
		if o.Op["operationId"] == nil {
			t.Errorf("%s has no operationId", name)
		}
		res, _ := o.Op["responses"].(map[string]any)
		ok, _ := res["200"].(map[string]any)
		if ok == nil || res["default"] == nil {
			t.Errorf("%s does not list its answers", name)
			continue
		}
		verified, isBool := o.Op["x-verified"].(bool)
		if !isBool || verified != (ok["content"] != nil) {
			t.Errorf("%s: x-verified must say whether the answer is described", name)
		}
		def, _ := res["default"].(map[string]any)
		if ref, _ := def["$ref"].(string); ref != "" {
			if ref != "#/components/responses/Error" {
				t.Errorf("%s: a refusal answers %s", name, ref)
			}
			def = spec["components"].(map[string]any)["responses"].(map[string]any)["Error"].(map[string]any)
		}
		if c, _ := def["content"].(map[string]any); c != nil {
			if err := sch.Compile(c["application/json"].(map[string]any)["schema"]); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if c, _ := ok["content"].(map[string]any); c != nil {
			if err := sch.Compile(c["application/json"].(map[string]any)["schema"]); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if rb, _ := o.Op["requestBody"].(map[string]any); rb != nil {
			if err := sch.Compile(rb["content"].(map[string]any)["application/json"].(map[string]any)["schema"]); err != nil {
				t.Errorf("%s request: %v", name, err)
			}
		}
	}
}

func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDraftedSchemas(t *testing.T) {
	a := decode(t, `{"n":1,"s":"x","list":[{"id":1},{"id":2,"extra":true}],"byHost":{"10.0.0.1":{"up":true},"10.0.0.2":{"up":false}}}`)
	b := decode(t, `{"n":2.5,"s":null,"list":[],"byHost":{}}`)
	s := contract.Merge(contract.Infer(a), contract.Infer(b))
	props := s["properties"].(map[string]any)
	if !reflect.DeepEqual(props["n"], map[string]any{"type": "number"}) {
		t.Errorf("n: %v", props["n"])
	}
	if !reflect.DeepEqual(props["s"], map[string]any{"type": []any{"null", "string"}}) {
		t.Errorf("s: %v", props["s"])
	}
	if req := props["list"].(map[string]any)["items"].(map[string]any)["required"]; !reflect.DeepEqual(req, []any{"id"}) {
		t.Errorf("a key some items lack is not required: %v", req)
	}
	if props["byHost"].(map[string]any)["additionalProperties"] == nil {
		t.Error("an object keyed by address is a map")
	}
	sch := contract.Schemas{}
	fits := func(schema map[string]any, v string) bool { return len(sch.Validate(schema, decode(t, v))) == 0 }
	if !fits(s, `{"n":1,"s":"x","list":[{"id":1},{"id":2,"extra":true}],"byHost":{"10.0.0.1":{"up":true}}}`) || !fits(s, `{"n":2.5,"s":null,"list":[],"byHost":{}}`) {
		t.Error("the schema refuses what it was drafted from")
	}
	if fits(s, `{"n":"one","s":"x","list":[],"byHost":{}}`) {
		t.Error("a retyped field must break the contract")
	}
	if fits(s, `{"s":"x","list":[],"byHost":{}}`) {
		t.Error("a missing field must break the contract")
	}
	if !fits(s, `{"n":1,"s":"x","list":[],"byHost":{},"added":1}`) {
		t.Error("a new field must not")
	}
	// A field only ever seen as null is left open: its first real value
	// must not break the contract.
	open := contract.LoosenNullOnly(contract.Merge(contract.Infer(decode(t, `{"at":null,"list":[{"x":null}]}`)), contract.Infer(decode(t, `{"at":null,"list":[]}`))))
	if !fits(open, `{"at":"2026-12-04T21:00:00Z","list":[{"x":3}]}`) {
		t.Error("a null-only field must be left open")
	}
	if fits(open, `{"list":[]}`) {
		t.Error("it is still required")
	}
}

func TestScrub(t *testing.T) {
	got := contract.Scrub(decode(t, `{"target":{"host":"h","community":"c","v3":{"authKey":"a"}},"password":"p","key":"k","pub":{"key":"ssh-ed25519 AAAA"},"name":"n"}`))
	want := decode(t, `{"target":{"host":"h","v3":{}},"password":"<redacted>","key":"<redacted>","pub":{"key":"ssh-ed25519 AAAA"},"name":"n"}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scrub = %v", got)
	}
}

func TestContractExamples(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts the server")
	}
	_, spec := loadSpec(t)
	app, err := Start(Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	validate := spec.Validator()
	replayed, want := 0, 0
	for _, o := range spec.Ops() {
		raw, ok := o.Op["x-example"]
		if !ok {
			continue
		}
		want++
		b, _ := json.Marshal(raw)
		var ex struct {
			URL      string            `json:"url"`
			Body     any               `json:"body"`
			Status   int               `json:"status"`
			Varbinds []json.RawMessage `json:"varbinds"`
			Before   []struct {
				Method  string            `json:"method"`
				URL     string            `json:"url"`
				Body    any               `json:"body"`
				Capture map[string]string `json:"capture"`
			} `json:"before"`
		}
		if err := json.Unmarshal(b, &ex); err != nil {
			t.Fatal(err)
		}
		name := o.Method + " " + o.Path
		var c Case
		c.Request.Method, c.Request.URL, c.Request.Body = o.Method, ex.URL, ex.Body
		if ex.Varbinds != nil || ex.Before != nil {
			b, _ := json.Marshal(map[string]any{"varbinds": ex.Varbinds, "before": ex.Before})
			json.Unmarshal(b, &c.Setup)
		}
		st, got, problems, err := app.Run(c)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		replayed++
		for _, p := range problems {
			t.Errorf("%s: %s", name, p)
		}
		if st != ex.Status {
			t.Errorf("%s: answered %d, the example got %d (%.120v)", name, st, ex.Status, got)
			continue
		}
		if why := validate(o.Method, contract.RoutePath(o.Path), st, got); why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
	if replayed < want || want == 0 {
		t.Errorf("replayed %d of %d examples", replayed, want)
	}
}

// ---- the WebSocket (api/websocket.json) ----

func wsSpec(t *testing.T, root string) (map[string]any, contract.Schemas) {
	raw, err := os.ReadFile(filepath.Join(root, "api", "websocket.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ws map[string]any
	if err := json.Unmarshal(raw, &ws); err != nil {
		t.Fatal(err)
	}
	return ws, contract.Schemas{Root: ws}
}

func frameTypes(ws map[string]any, which string) []string {
	var out []string
	for _, s := range ws["$defs"].(map[string]any)[which].(map[string]any)["oneOf"].([]any) {
		out = append(out, s.(map[string]any)["properties"].(map[string]any)["type"].(map[string]any)["const"].(string))
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(matches [][]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

func TestWebSocketContractListsEveryFrame(t *testing.T) {
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	ws, _ := wsSpec(t, root)
	raw, err := os.ReadFile(filepath.Join(root, "go", "internal", "terminal", "terminal.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	sent := uniqueSorted(regexp.MustCompile(`send\(map\[string\]any\{"type": "([a-z-]+)"`).FindAllStringSubmatch(src, -1))
	start := strings.Index(src, "func (c *conn) handle(")
	end := start + strings.Index(src[start:], "\n}\n")
	handled := uniqueSorted(regexp.MustCompile(`case "([a-z-]+)"`).FindAllStringSubmatch(src[start:end], -1))
	if got := frameTypes(ws, "server"); !reflect.DeepEqual(got, sent) {
		t.Errorf("server frames in api/websocket.json %v, the server sends %v", got, sent)
	}
	if got := frameTypes(ws, "client"); !reflect.DeepEqual(got, handled) {
		t.Errorf("client frames in api/websocket.json %v, the server handles %v", got, handled)
	}
	// And the page sends nothing the server does not handle.
	files, _ := filepath.Glob(filepath.Join(root, "public", "src", "*"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, m := range regexp.MustCompile(`\.send\(JSON\.stringify\(\{\s*type: '([a-z-]+)'`).FindAllStringSubmatch(string(b), -1) {
			found := false
			for _, h := range handled {
				if h == m[1] {
					found = true
				}
			}
			if !found {
				t.Errorf("the page sends %s, which the server does not handle", m[1])
			}
		}
	}
}

func TestWebSocketFramesFitTheContract(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts the server")
	}
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	ws, sch := wsSpec(t, root)
	if err := sch.Compile(map[string]any{"$ref": "#/$defs/client"}); err != nil {
		t.Fatal(err)
	}
	app, err := Start(Options{Env: map[string]string{"COLLECT_INITIAL_DELAY_MS": "3600000"}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Stop()
	_ = ws
	var frames []map[string]any
	open := func() *websocket.Conn {
		h := http.Header{"Origin": {app.URL("")}}
		c, _, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+strconv.Itoa(app.Port)+"/", h)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	send := func(c *websocket.Conn, m map[string]any) {
		if errs := sch.Validate(map[string]any{"$ref": "#/$defs/client"}, roundTrip(m)); len(errs) > 0 {
			t.Errorf("client frame %v: %v", m["type"], errs)
		}
		c.WriteJSON(m)
	}
	until := func(c *websocket.Conn, typ string) {
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		for {
			var f map[string]any
			if err := c.ReadJSON(&f); err != nil {
				t.Fatalf("no %s frame (%v); got %v", typ, err, frames)
			}
			frames = append(frames, f)
			if f["type"] == typ {
				return
			}
		}
	}
	// A capture with no session, a console on a port that is not there, and
	// SSH to a port nothing listens on: each answered, none needing a switch.
	a := open()
	send(a, map[string]any{"type": "exec", "command": "show version"})
	until(a, "exec-error")
	send(a, map[string]any{"type": "client-error", "message": "contract test", "meta": map[string]any{"at": "contract_test.go"}})
	a.Close()
	b := open()
	send(b, map[string]any{"type": "serial-connect", "path": "COM-not-there", "baudRate": 115200})
	until(b, "ssh-error")
	b.Close()
	free, _ := FreePort()
	c := open()
	send(c, map[string]any{"type": "connect", "host": "127.0.0.1", "port": free, "username": "contract", "password": "x", "cols": 80, "rows": 24})
	until(c, "error")
	send(c, map[string]any{"type": "disconnect"})
	c.Close()
	for _, f := range frames {
		if errs := sch.Validate(map[string]any{"$ref": "#/$defs/server"}, roundTrip(f)); len(errs) > 0 {
			t.Errorf("server frame %v: %v", f, errs)
		}
	}
}

func roundTrip(v any) any {
	b, _ := json.Marshal(v)
	var out any
	json.Unmarshal(b, &out)
	return out
}

var _ = fmt.Sprint
