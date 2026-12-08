// Package contract is the HTTP API contract (api/openapi.json,
// api/README.md): checking answers against it, and drafting it from
// samples of real answers. The schemas use the part of JSON Schema 2020-12
// the contract needs: type, properties, required, items,
// additionalProperties, $ref (within the file), oneOf, anyOf, allOf, const,
// enum, minimum and maximum. Any other keyword is refused when a schema is
// compiled, so the contract cannot come to rely on one this does not check.
package contract

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// known are the keywords Validate understands, or ignores as notes.
var known = map[string]bool{
	"type": true, "properties": true, "required": true, "items": true, "additionalProperties": true,
	"$ref": true, "oneOf": true, "anyOf": true, "allOf": true, "const": true, "enum": true,
	"minimum": true, "maximum": true,
	"description": true, "title": true, "$schema": true, "$id": true, "$defs": true, "examples": true, "format": true,
}

// Schemas resolves "#/..." references within one document.
type Schemas struct{ Root map[string]any }

func (s Schemas) resolve(ref string) (map[string]any, error) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("only references within the file are followed: %s", ref)
	}
	var cur any = s.Root
	for _, p := range strings.Split(ref[2:], "/") {
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s does not resolve", ref)
		}
		if cur, ok = m[p]; !ok {
			return nil, fmt.Errorf("%s does not resolve", ref)
		}
	}
	m, ok := cur.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not a schema", ref)
	}
	return m, nil
}

// Compile checks a schema can be used: every keyword known, every
// reference resolving, every sub-schema an object.
func (s Schemas) Compile(schema any) error {
	seen := map[string]bool{}
	var walk func(v any, at string) error
	walk = func(v any, at string) error {
		if b, ok := v.(bool); ok && at != "" {
			_ = b
			return nil
		}
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: a schema must be an object", at)
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !known[k] && !strings.HasPrefix(k, "x-") {
				return fmt.Errorf("%s: the keyword %q is not checked here", at, k)
			}
		}
		if ref, ok := m["$ref"].(string); ok && !seen[ref] {
			seen[ref] = true
			r, err := s.resolve(ref)
			if err != nil {
				return fmt.Errorf("%s: %v", at, err)
			}
			if err := walk(r, ref); err != nil {
				return err
			}
		}
		if p, ok := m["properties"].(map[string]any); ok {
			for k, x := range p {
				if err := walk(x, at+"/properties/"+k); err != nil {
					return err
				}
			}
		}
		for _, k := range []string{"items", "additionalProperties"} {
			if x, ok := m[k]; ok {
				if _, isBool := x.(bool); !isBool {
					if err := walk(x, at+"/"+k); err != nil {
						return err
					}
				}
			}
		}
		for _, k := range []string{"oneOf", "anyOf", "allOf"} {
			if l, ok := m[k].([]any); ok {
				for i, x := range l {
					if err := walk(x, at+"/"+k+"/"+strconv.Itoa(i)); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return walk(schema, "#")
}

func typeOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if x == math.Trunc(x) && !math.IsInf(x, 0) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

func typeMatches(want, got string) bool {
	return want == got || (want == "number" && got == "integer")
}

// Validate is the first ways v breaks schema (at most 3), as
// "<pointer> <what>", or nil when it fits.
func (s Schemas) Validate(schema any, v any) []string {
	var errs []string
	s.check(schema, v, "", &errs)
	if len(errs) > 3 {
		errs = errs[:3]
	}
	return errs
}

func (s Schemas) check(schema any, v any, at string, errs *[]string) {
	if b, ok := schema.(bool); ok {
		if !b {
			*errs = append(*errs, where(at)+" must not be here")
		}
		return
	}
	m, _ := schema.(map[string]any)
	if m == nil {
		return
	}
	add := func(msg string) { *errs = append(*errs, where(at)+" "+msg) }
	if ref, ok := m["$ref"].(string); ok {
		r, err := s.resolve(ref)
		if err != nil {
			add(err.Error())
			return
		}
		s.check(r, v, at, errs)
	}
	if t, ok := m["type"]; ok {
		var want []string
		switch x := t.(type) {
		case string:
			want = []string{x}
		case []any:
			for _, e := range x {
				if str, ok := e.(string); ok {
					want = append(want, str)
				}
			}
		}
		got := typeOf(v)
		ok := false
		for _, w := range want {
			if typeMatches(w, got) {
				ok = true
			}
		}
		if !ok {
			add("must be " + strings.Join(want, ","))
			return
		}
	}
	if c, ok := m["const"]; ok && !reflect.DeepEqual(c, v) {
		add(fmt.Sprintf("must be %v", c))
	}
	if e, ok := m["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if reflect.DeepEqual(x, v) {
				found = true
			}
		}
		if !found {
			add("must be one of the allowed values")
		}
	}
	if n, ok := v.(float64); ok {
		if min, ok := m["minimum"].(float64); ok && n < min {
			add(fmt.Sprintf("must be >= %v", min))
		}
		if max, ok := m["maximum"].(float64); ok && n > max {
			add(fmt.Sprintf("must be <= %v", max))
		}
	}
	if obj, ok := v.(map[string]any); ok {
		if req, ok := m["required"].([]any); ok {
			for _, k := range req {
				if ks, _ := k.(string); ks != "" {
					if _, has := obj[ks]; !has {
						add("must have required property '" + ks + "'")
					}
				}
			}
		}
		props, _ := m["properties"].(map[string]any)
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if p, ok := props[k]; ok {
				s.check(p, obj[k], at+"/"+escape(k), errs)
			} else if ap, ok := m["additionalProperties"]; ok {
				s.check(ap, obj[k], at+"/"+escape(k), errs)
			}
		}
	}
	if arr, ok := v.([]any); ok {
		if it, ok := m["items"]; ok {
			for i, x := range arr {
				s.check(it, x, at+"/"+strconv.Itoa(i), errs)
			}
		}
	}
	if l, ok := m["allOf"].([]any); ok {
		for _, x := range l {
			s.check(x, v, at, errs)
		}
	}
	if l, ok := m["anyOf"].([]any); ok {
		fits := false
		for _, x := range l {
			var e []string
			s.check(x, v, at, &e)
			if len(e) == 0 {
				fits = true
			}
		}
		if !fits {
			add("must match a schema in anyOf")
		}
	}
	if l, ok := m["oneOf"].([]any); ok {
		n := 0
		for _, x := range l {
			var e []string
			s.check(x, v, at, &e)
			if len(e) == 0 {
				n++
			}
		}
		if n != 1 {
			add("must match exactly one schema in oneOf")
		}
	}
}

func escape(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

func where(at string) string {
	if at == "" {
		return "(answer)"
	}
	return at
}
