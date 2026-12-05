// Package checks is checks.js: the Health page's checks, which preset each
// runs in (checks.json), and which findings belong to which check.
package checks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Check is one of the Health page's checks.
type Check struct {
	ID, Label, Rule, Place string
	Fixed, Required        bool
	Probe                  string
	Scalars, Tables        []string
	Owns                   func(area, message string) bool
}

var (
	reLED     = regexp.MustCompile(`(?i)LED`)
	rePort    = regexp.MustCompile(`^Port `)
	rePSE     = regexp.MustCompile(`^PSE `)
	reDot1x   = regexp.MustCompile(`(?i)^802\.1x$`)
	areaIs    = func(a string) func(string, string) bool { return func(area, _ string) bool { return area == a } }
	placeList = []string{"fast", "full", "off"}
)

// All is every check, in the order the Health page lists them.
var All = []Check{
	{ID: "reach", Label: "Answering", Rule: "Responds to SNMP", Place: "fast", Fixed: true},
	{ID: "restart", Label: "Uptime", Rule: "Time since the switch last started; amber under a day", Place: "fast", Fixed: true},
	{ID: "cpu", Label: "CPU", Rule: "Load on the switch’s processor", Place: "fast", Probe: "cpu"},
	{ID: "poe", Label: "PoE power", Rule: "Power drawn by devices", Place: "fast", Probe: "poeW"},
	{ID: "pps", Label: "CPU input rate", Rule: "Packets sent to the CPU", Place: "fast", Probe: "cpuPps"},
	{ID: "saved", Label: "Configuration saved", Rule: "Running matches startup", Place: "fast", Probe: "configSaved",
		Required: true, Owns: func(area, _ string) bool { return strings.ToLower(area) == "config" }},
	{ID: "led", Label: "Status light", Rule: "Front-panel LED not amber", Place: "full",
		Scalars: []string{"rlEnvSystemLed.0"}, Owns: func(area, m string) bool { return area == "System" && reLED.MatchString(m) }},
	{ID: "poeFaults", Label: "PoE port faults", Rule: "No powered device cut off", Place: "full",
		Tables: []string{"poePorts", "interfaces"}, Owns: func(area, m string) bool { return area == "PoE" && rePort.MatchString(m) }},
	{ID: "poeBudget", Label: "PoE budget", Rule: "Each power source under 90%", Place: "full",
		Tables: []string{"poe"}, Owns: func(area, m string) bool { return area == "PoE" && rePSE.MatchString(m) }},
	{ID: "cpu5", Label: "CPU, 5 minutes", Rule: "Under 80%", Place: "full",
		Scalars: []string{"rlCpuUtilDuringLast5Minutes.0"}, Owns: areaIs("CPU")},
	{ID: "temp", Label: "Temperature", Rule: "Every sensor under its limit", Place: "full",
		Tables: []string{"sensors"}, Owns: areaIs("Temperature")},
	{ID: "psu", Label: "Power supplies", Rule: "Each one normal", Place: "full",
		Tables: []string{"psus"}, Owns: areaIs("Power")},
	{ID: "fans", Label: "Fans", Rule: "Each one normal", Place: "full",
		Tables: []string{"fans"}, Owns: areaIs("Cooling")},
	{ID: "flash", Label: "Flash free", Rule: "More than 10% left", Place: "full",
		Scalars: []string{"rlFileTotalSizeOfFlash.0", "rlFileFreeSizeOfFlash.0"}, Owns: areaIs("Flash")},
	{ID: "stp", Label: "Spanning tree", Rule: "No churn, nothing stuck or inconsistent", Place: "full",
		Scalars: []string{"dot1dStpTimeSinceTopologyChange.0", "dot1dStpTopChanges.0"},
		Tables:  []string{"stpPorts", "pvstInconsistencies", "stpxInconsistencies"}, Owns: areaIs("Spanning tree")},
	{ID: "dot1x", Label: "802.1X lockouts", Rule: "No client locked out", Place: "full",
		Tables: []string{"dot1xLocked"}, Owns: func(area, _ string) bool { return reDot1x.MatchString(area) }},
	{ID: "portErrors", Label: "Port errors", Rule: "Error counters not growing", Place: "full",
		Tables: []string{"interfaces"}, Owns: areaIs("Interfaces")},
	{ID: "clock", Label: "Clock", Rule: "Time synchronized", Place: "full",
		Scalars: []string{"rlClockStatus.0", "rlSntpUnicastAdminState.0", "rlSntpTimeSinceLastSync.0"}},
}

func byID(id string) *Check {
	for i := range All {
		if All[i].ID == id {
			return &All[i]
		}
	}
	return nil
}

// File is where the presets are kept: SBS_CHECKS_FILE, else checks.json in
// the install folder.
func File(appDir string) string {
	if f := os.Getenv("SBS_CHECKS_FILE"); f != "" {
		return f
	}
	return filepath.Join(appDir, "checks.json")
}

// Allowed says whether check id may go in place.
func Allowed(id, place string) bool {
	c := byID(id)
	ok := false
	for _, p := range placeList {
		ok = ok || p == place
	}
	if c == nil || !ok {
		return false
	}
	if c.Fixed {
		return place == c.Place
	}
	return !(c.Required && place == "off")
}

// Places is { id: place } for every check, from the file.
func Places(appDir string) map[string]string {
	saved := map[string]string{}
	var raw struct {
		Places map[string]any `json:"places"`
	}
	if data, err := os.ReadFile(File(appDir)); err == nil && json.Unmarshal(data, &raw) == nil {
		for id, p := range raw.Places {
			if s, ok := p.(string); ok && Allowed(id, s) {
				saved[id] = s
			}
		}
	}
	out := map[string]string{}
	for _, c := range All {
		if p, ok := saved[c.ID]; ok {
			out[c.ID] = p
		} else {
			out[c.ID] = c.Place
		}
	}
	return out
}

// Plan is what the collector does this tick, from the presets.
type Plan struct {
	Probe           map[string]bool
	Scalars, Tables []string
	Fast, Full, Off map[string]bool
}

// MakePlan is checks.js plan().
func MakePlan(appDir string) Plan {
	now := Places(appDir)
	p := Plan{Probe: map[string]bool{}, Scalars: []string{}, Tables: []string{}, Fast: map[string]bool{}, Full: map[string]bool{}, Off: map[string]bool{}}
	has := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	for _, c := range All {
		place := now[c.ID]
		map[string]map[string]bool{"fast": p.Fast, "full": p.Full, "off": p.Off}[place][c.ID] = true
		if c.Probe != "" {
			p.Probe[c.Probe] = place == "fast"
		}
		if place != "fast" || c.Probe != "" {
			continue
		}
		for _, s := range c.Scalars {
			if !has(p.Scalars, s) {
				p.Scalars = append(p.Scalars, s)
			}
		}
		for _, t := range c.Tables {
			if !has(p.Tables, t) {
				p.Tables = append(p.Tables, t)
			}
		}
	}
	return p
}

// OwnerOf is the check a finding belongs to, or "".
func OwnerOf(a map[string]any) string {
	area, _ := a["area"].(string)
	msg, _ := a["message"].(string)
	for _, c := range All {
		if c.Owns != nil && c.Owns(area, msg) {
			return c.ID
		}
	}
	return ""
}

// PlaceFindings is the findings as the checks are set, each tagged with
// its check; fresh (a tick's judgement) may be nil.
func PlaceFindings(full, fresh []map[string]any, p Plan) []map[string]any {
	out := []map[string]any{}
	for _, a := range full {
		if a["severity"] == "ok" {
			continue
		}
		id := OwnerOf(a)
		if id != "" && (p.Off[id] || (fresh != nil && p.Fast[id])) {
			continue
		}
		out = append(out, tagged(a, id))
	}
	for _, a := range fresh {
		if id := OwnerOf(a); id != "" && p.Fast[id] {
			out = append(out, tagged(a, id))
		}
	}
	if len(out) == 0 {
		out = append(out, map[string]any{"severity": "ok", "area": "System", "message": "No problems detected in the polled health data."})
	}
	return out
}

func tagged(a map[string]any, id string) map[string]any {
	if id == "" {
		return a
	}
	c := make(map[string]any, len(a)+1)
	for k, v := range a {
		c[k] = v
	}
	c["check"] = id
	return c
}

// Item is one check as the page lists it (checks.js list()).
type Item struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Rule     string `json:"rule"`
	Place    string `json:"place"`
	Usual    string `json:"usual"`
	Kind     string `json:"kind"`
	Fixed    bool   `json:"fixed"`
	Required bool   `json:"required"`
}

// List is list(): the checks the page shows and edits.
func List(appDir string) []Item {
	now := Places(appDir)
	out := []Item{}
	for _, c := range All {
		kind := "reading"
		if c.Probe != "" {
			kind = "probe"
		} else if c.Owns != nil {
			kind = "finding"
		}
		out = append(out, Item{c.ID, c.Label, c.Rule, now[c.ID], c.Place, kind, c.Fixed, c.Required})
	}
	return out
}

// UserError is a change the page asked for that cannot be made.
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

// savedOrder is the file's presets, in its order, only those allowed.
func savedOrder(appDir string) ([]string, map[string]string) {
	var order []string
	saved := map[string]string{}
	data, err := os.ReadFile(File(appDir))
	if err != nil {
		return order, saved
	}
	var raw struct {
		Places json.RawMessage `json:"places"`
	}
	if json.Unmarshal(data, &raw) != nil || len(raw.Places) == 0 {
		return order, saved
	}
	dec := json.NewDecoder(strings.NewReader(string(raw.Places)))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return order, saved
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			break
		}
		id, _ := t.(string)
		var v any
		if dec.Decode(&v) != nil {
			break
		}
		if s, ok := v.(string); ok && Allowed(id, s) {
			if _, had := saved[id]; !had {
				order = append(order, id)
			}
			saved[id] = s
		}
	}
	return order, saved
}

// Update is update(): change presets, every check back to its usual one
// first when reset. A check that does not exist or may not go there is a
// UserError and nothing is saved; write is how the file is written.
func Update(appDir string, changes map[string]any, reset bool, write func(string, []byte) error) ([]Item, error) {
	var order []string
	next := map[string]string{}
	if !reset {
		order, next = savedOrder(appDir)
	}
	ids := make([]string, 0, len(changes))
	for id := range changes {
		ids = append(ids, id)
	}
	// The page's order, as near as a map allows: the checks' own.
	pos := func(id string) int {
		for i, c := range All {
			if c.ID == id {
				return i
			}
		}
		return len(All)
	}
	sortStrings(ids, func(a, b string) bool { return pos(a) < pos(b) || (pos(a) == pos(b) && a < b) })
	for _, id := range ids {
		place, _ := changes[id].(string)
		c := byID(id)
		if c == nil {
			return nil, &UserError{`There is no check called "` + id + `".`}
		}
		if !Allowed(id, place) {
			switch {
			case c.Fixed:
				return nil, &UserError{c.Label + " always runs every 30 seconds."}
			case c.Required && place == "off":
				return nil, &UserError{c.Label + " cannot be turned off; it can move between the two presets."}
			default:
				return nil, &UserError{`Unknown preset "` + jsString(changes[id]) + `".`}
			}
		}
		if place == c.Place {
			delete(next, id)
		} else {
			if _, had := next[id]; !had {
				order = append(order, id)
			}
			next[id] = place
		}
	}
	var b strings.Builder
	b.WriteString("{\n  \"places\": {")
	first := true
	for _, id := range order {
		p, ok := next[id]
		if !ok {
			continue
		}
		if !first {
			b.WriteString(",")
		}
		first = false
		k, _ := json.Marshal(id)
		v, _ := json.Marshal(p)
		b.WriteString("\n    " + string(k) + ": " + string(v))
	}
	if first {
		b.WriteString("}\n}\n")
	} else {
		b.WriteString("\n  }\n}\n")
	}
	if err := write(File(appDir), []byte(b.String())); err != nil {
		return nil, err
	}
	return List(appDir), nil
}

func sortStrings(s []string, less func(a, b string) bool) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && less(s[j], s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// jsString is String(v) for what a JSON body holds.
func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		b, _ := json.Marshal(x)
		return string(b)
	}
	if _, ok := v.([]any); ok {
		parts := []string{}
		for _, e := range v.([]any) {
			if e == nil {
				parts = append(parts, "")
			} else {
				parts = append(parts, jsString(e))
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}
