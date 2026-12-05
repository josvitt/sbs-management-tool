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
