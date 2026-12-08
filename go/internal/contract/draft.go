package contract

import (
	"regexp"
	"sort"
)

// Drafting a schema from samples. What a drafted schema promises: each
// answer's JSON types, and the keys an object always had in the samples
// (required). It never forbids an extra key, so adding a field to an
// answer is not a contract change; removing or retyping one is. An object
// keyed by data (switch addresses, port numbers, OIDs) is drafted as a map
// (additionalProperties), not as fixed keys.

var mapKey = regexp.MustCompile(`(?i)^(\d+(\.\d+)*|[0-9a-f]{0,4}(:[0-9a-f]{0,4}){2,7}|\d+\.\d+\.\d+\.\d+(:\d+)?)$`)

const mapMinKeys = 40

type schema = map[string]any

// Infer is a schema for one value.
func Infer(v any) schema {
	t := typeOf(v)
	switch t {
	case "array":
		var items schema
		for _, x := range v.([]any) {
			items = Merge(items, Infer(x))
		}
		if items != nil {
			return schema{"type": "array", "items": items}
		}
		return schema{"type": "array"}
	case "object":
		obj := v.(map[string]any)
		keys := sortedKeys(obj)
		allMap := len(keys) > 0
		for _, k := range keys {
			if !mapKey.MatchString(k) {
				allMap = false
			}
		}
		if len(keys) > 0 && (len(keys) >= mapMinKeys || allMap) {
			var ap schema
			for _, k := range keys {
				ap = Merge(ap, Infer(obj[k]))
			}
			return schema{"type": "object", "additionalProperties": ap}
		}
		props := schema{}
		req := []any{}
		for _, k := range keys {
			props[k] = Infer(obj[k])
			req = append(req, k)
		}
		return schema{"type": "object", "properties": props, "required": req}
	}
	return schema{"type": t}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func types(s schema) []string {
	switch t := s["type"].(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			out = append(out, x.(string))
		}
		return out
	case []string:
		return t
	}
	return nil
}

func has(l []string, x string) bool {
	for _, e := range l {
		if e == x {
			return true
		}
	}
	return false
}

func asSchema(v any) schema {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func strings_(v any) []string {
	var out []string
	switch l := v.(type) {
	case []any:
		for _, x := range l {
			out = append(out, x.(string))
		}
	case []string:
		out = l
	}
	return out
}

// Merge is the narrowest schema both a and b fit (nil stands for "no
// sample yet").
func Merge(a, b schema) schema {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a["type"] == nil || b["type"] == nil {
		return schema{}
	}
	var t []string
	for _, x := range append(types(a), types(b)...) {
		if !has(t, x) {
			t = append(t, x)
		}
	}
	if has(t, "number") && has(t, "integer") {
		var nt []string
		for _, x := range t {
			if x != "integer" {
				nt = append(nt, x)
			}
		}
		t = nt
	}
	out := schema{}
	if len(t) == 1 {
		out["type"] = t[0]
	} else {
		sort.Strings(t)
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = x
		}
		out["type"] = l
	}
	if has(t, "array") {
		if items := Merge(asSchema(a["items"]), asSchema(b["items"])); items != nil {
			out["items"] = items
		}
	}
	if has(t, "object") {
		am := asSchema(a["additionalProperties"]) != nil
		bm := asSchema(b["additionalProperties"]) != nil
		aObj, bObj := has(types(a), "object"), has(types(b), "object")
		pick := func(ok bool, s schema) schema {
			if ok {
				return asSchema(s["additionalProperties"])
			}
			return nil
		}
		orEmpty := func(s schema) schema {
			if s == nil {
				return schema{}
			}
			return s
		}
		switch {
		case (am || !aObj) && (bm || !bObj):
			out["additionalProperties"] = orEmpty(Merge(pick(am, a), pick(bm, b)))
		case am || bm:
			// A map in one sample and fixed keys in another: the keys were data.
			vals := []schema{pick(am, a), pick(bm, b)}
			for _, s := range []schema{a, b} {
				if asSchema(s["additionalProperties"]) == nil {
					p := asSchema(s["properties"])
					for _, k := range sortedKeys(p) {
						vals = append(vals, asSchema(p[k]))
					}
				}
			}
			var m schema
			for _, v := range vals {
				m = Merge(m, v)
			}
			out["additionalProperties"] = orEmpty(m)
		default:
			var pa, pb schema
			if aObj {
				pa = asSchema(a["properties"])
			}
			if bObj {
				pb = asSchema(b["properties"])
			}
			props := schema{}
			for k := range pa {
				props[k] = nil
			}
			for k := range pb {
				props[k] = nil
			}
			for k := range props {
				props[k] = Merge(asSchema(pa[k]), asSchema(pb[k]))
			}
			// Required only where both had the object and both always had the key.
			var req []string
			ra, rb := strings_(a["required"]), strings_(b["required"])
			switch {
			case aObj && bObj:
				for _, k := range ra {
					if has(rb, k) {
						req = append(req, k)
					}
				}
			case aObj:
				req = ra
			case bObj:
				req = rb
			}
			if len(props) >= mapMinKeys {
				// Too many keys for fixed ones: they were data after all.
				var m schema
				for _, k := range sortedKeys(props) {
					m = Merge(m, asSchema(props[k]))
				}
				out["additionalProperties"] = orEmpty(m)
			} else {
				out["properties"] = props
				if len(req) > 0 {
					sort.Strings(req)
					l := make([]any, len(req))
					for i, x := range req {
						l[i] = x
					}
					out["required"] = l
				}
			}
		}
	}
	return out
}

// LoosenNullOnly leaves open a field every sample had as null: its schema
// says nothing about its type ({} with a note) rather than "always null",
// which the first real value would break. It stays required.
func LoosenNullOnly(s schema) schema {
	if s == nil {
		return s
	}
	if s["type"] == "null" {
		return schema{"description": "Only seen as null in the samples, so its type is not described yet."}
	}
	for _, k := range []string{"items", "additionalProperties"} {
		if x := asSchema(s[k]); x != nil {
			s[k] = LoosenNullOnly(x)
		}
	}
	if p := asSchema(s["properties"]); p != nil {
		for k, x := range p {
			p[k] = LoosenNullOnly(asSchema(x))
		}
	}
	return s
}
