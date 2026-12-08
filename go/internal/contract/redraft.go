package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Version is the app's version (package.json under root).
func Version(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return "", err
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", err
	}
	return p.Version, nil
}

// MarshalFile is v as the repository keeps its JSON: one-space indents,
// keys sorted, no HTML escaping, a newline at the end.
func MarshalFile(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", " ")
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func blankSpec(version string) Spec {
	return Spec{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "SBS Management Tool HTTP API",
			"version":     version,
			"description": "The browser UI's API. Drafted from real answers by go/cmd/api-contract and checked by its tests (go/internal/testapp). See api/README.md.",
		},
		"components": map[string]any{
			"schemas": map[string]any{
				"Error": map[string]any{"type": "object", "required": []any{"error"}, "properties": map[string]any{"error": map[string]any{"type": "string"}}},
				"Target": map[string]any{
					"type": "object", "required": []any{"host"},
					"description": "The switch a request is for. A saved switch is named by its address (and ref); its secrets are filled in from the vault on the server, so the browser never sends them.",
					"properties":  map[string]any{"host": map[string]any{"type": "string"}, "port": map[string]any{"type": "integer"}, "ref": map[string]any{"type": "string"}},
				},
			},
			"responses": map[string]any{
				"Error": map[string]any{"description": "Refused (4xx: the request is wrong) or failed (5xx: the switch or the app could not do it).",
					"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}},
			},
		},
		"paths": map[string]any{},
	}
}

func requestSchema(reqs []any) schema {
	var s schema
	for _, r := range reqs {
		s = Merge(s, Infer(r))
	}
	if p := asSchema(s["properties"]); p != nil && p["target"] != nil {
		p["target"] = schema{"$ref": "#/components/schemas/Target"}
	}
	return s
}

// The recorded switch, as the page names it.
var sampleTarget = map[string]any{"host": "192.0.2.10"}

// exampleSetup is an example's setup from api/examples.json: varbinds the
// switch holds on top of the recording, and before, requests to make first,
// each named by route ("POST /api/x") and sent with that route's own
// example body (from api/examples.json, else from a sample); capture copies
// fields of its answer into the example's body.
func exampleSetup(setup map[string]any, examples map[string]any, samples []Sample) (map[string]any, error) {
	out := map[string]any{}
	if setup == nil {
		return out, nil
	}
	if v, ok := setup["varbinds"]; ok {
		out["varbinds"] = v
	}
	if before, ok := setup["before"].([]any); ok {
		var list []any
		for _, x := range before {
			b := asSchema(x)
			name, _ := b["route"].(string)
			method, route, _ := strings.Cut(name, " ")
			ownEx := asSchema(examples[name])
			own := asSchema(ownEx["body"])
			var sample *Sample
			for i := range samples {
				s := &samples[i]
				if s.Method == method && s.Route == RoutePath(route) && s.Status >= 200 && s.Status < 300 {
					sample = s
					break
				}
			}
			if own == nil && sample == nil {
				return nil, fmt.Errorf("api/examples.json: no example or sample of %s to make first", name)
			}
			e := map[string]any{"method": method}
			if own != nil {
				body := map[string]any{"target": sampleTarget}
				for k, v := range own {
					body[k] = v
				}
				e["body"] = body
				if u, _ := ownEx["url"].(string); u != "" {
					e["url"] = u
				} else {
					e["url"] = route
				}
			} else {
				e["body"] = sample.Request
				e["url"] = sample.URL
			}
			if c, ok := b["capture"]; ok {
				e["capture"] = c
			}
			list = append(list, e)
		}
		out["before"] = list
	}
	return out, nil
}

// Draft redrafts api/openapi.json under root: an operation for every route
// (and none for a route that is gone), and for each route seen answering in
// the samples a schema for its request and its answer that every sample
// fits, plus one example request the contract test replays (with its setup
// from api/examples.json when it needs one). An operation marked
// "x-hand-written": true is kept as it is.
func Draft(root string, routes []Route, samples []Sample) (ops, verified int, err error) {
	version, err := Version(root)
	if err != nil {
		return 0, 0, err
	}
	old, err := Load(root)
	if err != nil {
		old = blankSpec(version)
	}
	spec := blankSpec(version)
	rawEx, err := os.ReadFile(filepath.Join(root, "api", "examples.json"))
	if err != nil {
		return 0, 0, err
	}
	var examples map[string]any
	if err := json.Unmarshal(rawEx, &examples); err != nil {
		return 0, 0, err
	}
	byOp := map[string][]Sample{}
	for _, s := range samples {
		byOp[s.Method+" "+s.Route] = append(byOp[s.Method+" "+s.Route], s)
	}
	paths := spec.Paths()
	for _, r := range routes {
		p := OpenAPIPath(r.Path)
		m := strings.ToLower(r.Method)
		prev := asSchema(asSchema(old.Paths()[p])[m])
		if paths[p] == nil {
			paths[p] = map[string]any{}
		}
		if prev != nil && prev["x-hand-written"] == true {
			paths[p].(map[string]any)[m] = prev
			ops++
			if prev["x-verified"] == true {
				verified++
			}
			continue
		}
		seen := byOp[r.Method+" "+RoutePath(r.Path)]
		var ok []Sample
		for _, s := range seen {
			if s.Status >= 200 && s.Status < 300 {
				ok = append(ok, s)
			}
		}
		op := map[string]any{
			"operationId":     OperationID(r.Method, r.Path),
			"x-writes-switch": r.WritesSwitch || (prev != nil && prev["x-writes-switch"] == true),
		}
		var params []any
		for _, x := range braceParam.FindAllStringSubmatch(p, -1) {
			params = append(params, map[string]any{"name": x[1], "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
		}
		if params != nil {
			op["parameters"] = params
		}
		var reqs []any
		for _, s := range seen {
			if _, isObj := s.Request.(map[string]any); isObj {
				reqs = append(reqs, s.Request)
			}
		}
		if len(reqs) > 0 {
			op["requestBody"] = map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": requestSchema(reqs)}}}
		}
		var okSchema schema
		for _, s := range ok {
			okSchema = Merge(okSchema, Infer(s.Body))
		}
		okSchema = LoosenNullOnly(okSchema)
		res200 := map[string]any{"description": "OK (not yet seen in a sample: the answer is not described)"}
		if okSchema != nil {
			res200 = map[string]any{"description": "OK", "content": map[string]any{"application/json": map[string]any{"schema": okSchema}}}
		}
		op["responses"] = map[string]any{"200": res200, "default": map[string]any{"$ref": "#/components/responses/Error"}}
		op["x-verified"] = okSchema != nil
		for _, s := range ok {
			if strings.Contains(s.URL, "stream") {
				continue
			}
			ex := map[string]any{"url": s.URL, "body": s.Request, "status": s.Status}
			setup, err := exampleSetup(asSchema(examples[r.Method+" "+p]), examples, samples)
			if err != nil {
				return 0, 0, err
			}
			for k, v := range setup {
				ex[k] = v
			}
			op["x-example"] = ex
			break
		}
		paths[p].(map[string]any)[m] = op
		ops++
		if okSchema != nil {
			verified++
		}
	}
	out, err := MarshalFile(spec)
	if err != nil {
		return 0, 0, err
	}
	return ops, verified, os.WriteFile(SpecPath(root), out, 0o644)
}
