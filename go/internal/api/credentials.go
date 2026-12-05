package api

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

func present(v any) bool { return v != nil && v != "" }

func numOr(v any, d float64) float64 {
	switch x := v.(type) {
	case float64:
		if x != 0 {
			return x
		}
	case string:
		var f float64
		if _, err := fmt.Sscan(strings.TrimSpace(x), &f); err == nil && f != 0 {
			return f
		}
	}
	return d
}

// snmpKey is credentials.js snmpKey: "host:port", lowercased.
func snmpKey(t map[string]any) string {
	h, _ := t["host"].(string)
	if h == "" {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(h)) + ":" + fmt.Sprint(numOr(t["port"], 161))
}

func findSaved(st *vault.State, id, key string) map[string]any {
	if st == nil {
		return nil
	}
	if id != "" {
		for _, sw := range st.Switches {
			if sw != nil && sw["id"] == id {
				return sw
			}
		}
	}
	if key != "" {
		for _, sw := range st.Switches {
			if t, ok := sw["target"].(map[string]any); ok && snmpKey(t) == key {
				return sw
			}
		}
	}
	return nil
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func fillTarget(into, from map[string]any) map[string]any {
	out := copyMap(into)
	if !present(out["community"]) && present(from["community"]) {
		out["community"] = from["community"]
	}
	iv, ok1 := out["v3"].(map[string]any)
	fv, ok2 := from["v3"].(map[string]any)
	if ok1 && ok2 {
		iv = copyMap(iv)
		for _, k := range []string{"authKey", "privKey"} {
			if !present(iv[k]) && present(fv[k]) {
				iv[k] = fv[k]
			}
		}
		out["v3"] = iv
	}
	return out
}

func missingSecret(into, from map[string]any) bool {
	if !present(into["community"]) && present(from["community"]) {
		return true
	}
	iv, ok1 := into["v3"].(map[string]any)
	fv, ok2 := from["v3"].(map[string]any)
	if ok1 && ok2 {
		for _, k := range []string{"authKey", "privKey"} {
			if !present(iv[k]) && present(fv[k]) {
				return true
			}
		}
	}
	return false
}

// resolveTarget is credentials.js resolveTarget: missing secrets filled from
// the saved switch at the same host:port, never sent to another address.
func resolveTarget(target map[string]any, st *vault.State) (map[string]any, error) {
	key := snmpKey(target)
	ref, _ := target["ref"].(string)
	var byRef map[string]any
	if ref != "" {
		byRef = findSaved(st, ref, "")
	}
	if byRef != nil {
		if bt, ok := byRef["target"].(map[string]any); ok && snmpKey(bt) != key && missingSecret(target, bt) {
			return nil, fmt.Errorf("The saved credentials belong to %v, not %v. Type the community or keys for the new address.", bt["host"], target["host"])
		}
	}
	prior := findSaved(st, "", key)
	if byRef != nil {
		if bt, ok := byRef["target"].(map[string]any); ok && snmpKey(bt) == key {
			prior = byRef
		}
	}
	var out map[string]any
	if pt, ok := prior["target"].(map[string]any); ok && prior != nil {
		out = fillTarget(target, pt)
	} else {
		out = copyMap(target)
	}
	delete(out, "ref")
	return out, nil
}

// withCredentials fills in body.target from the vault, as web.js does for
// every request. false: the answer has been sent.
func (s *Server) withCredentials(b map[string]any, fail func(int, string)) bool {
	t, ok := b["target"].(map[string]any)
	if !ok {
		return true
	}
	st, unreadable := s.Vault.Load()
	if unreadable {
		st = nil
	}
	out, err := resolveTarget(t, st)
	if err != nil {
		fail(400, err.Error())
		return false
	}
	b["target"] = out
	return true
}
