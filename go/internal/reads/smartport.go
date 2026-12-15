package reads

import (
	"sort"
	"strconv"
	"strings"
)

// The Smartport pages (Smartport > Properties, Smartport Type Settings,
// Interface Settings), from CISCOSB-autosmartports-MIB rlAutoSmartportsMib
// (vendor .150). docs/SWITCH-NOTES.md, "Smartport", says what was proven on
// which firmware.

const (
	spBase      = V + ".150.1"
	spAdmin     = spBase + ".1.0" // rlAutoSmartPortAdminStatus
	spOper      = spBase + ".2.0"
	spLearning  = spBase + ".5.0" // BITS: cdp(0), lldp(1)
	spTypes     = spBase + ".6.1"
	spMacroPar  = spBase + ".7.1"
	spPorts     = spBase + ".8.1"
	spRefresh   = spBase + ".10.1"
	spBusy      = spBase + ".11.0"
	spVoiceMode = V + ".48.54.6.0" // the voice VLAN's admin state: 3 is Telephony OUI
	spLldpOn    = V + ".110.1.1.1.0"
)

// The Smartport types, by SmartPortType number, as the page names them.
var spTypeNames = map[int]string{1: "unknown", 2: "default", 3: "printer", 4: "desktop", 5: "guest", 6: "server", 7: "host",
	8: "ipCamera", 9: "ipPhone", 10: "ipPhoneDesktop", 11: "switch", 12: "router", 13: "ap"}

var (
	spAdminWords  = map[int]string{1: "enabled", 2: "disabled", 3: "controlled"}
	spStatusWords = map[int]string{1: "enabled", 2: "disabled", 3: "default"}
	spMethodWords = map[int]string{1: "default", 2: "configuration", 3: "persistency", 4: "learning"}
)

// spTypeNumber is a type's name (or number) as its SmartPortType number, 0
// when it is none.
func spTypeNumber(v any) int {
	if s, ok := v.(string); ok {
		for n, name := range spTypeNames {
			if name == s {
				return n
			}
		}
	}
	n := Number(v)
	if _, ok := spTypeNames[int(n)]; ok && n == float64(int(n)) {
		return int(n)
	}
	return 0
}

// spParamIndex splits a macro parameter row's index after the table
// (type.macroType.name bytes, the name with no length before it, as .253
// sends it) into the type, the macro type and the name.
func spParamIndex(rest string) (int, int, string, bool) {
	parts := strings.Split(rest, ".")
	if len(parts) < 3 {
		return 0, 0, "", false
	}
	t, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, "", false
	}
	b := make([]byte, 0, len(parts)-2)
	for _, p := range parts[2:] {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return 0, 0, "", false
		}
		b = append(b, byte(n))
	}
	return t, m, string(b), true
}

// spNameIndex is a macro parameter name as an index: its bytes, with no
// length before them.
func spNameIndex(name string) string {
	parts := make([]string, len(name))
	for i := 0; i < len(name); i++ {
		parts[i] = strconv.Itoa(int(name[i]))
	}
	return strings.Join(parts, ".")
}

// ReadSmartport is the Smartport pages: Auto Smartport's global settings,
// each Smartport type's macro and parameters, and each port's and LAG's type.
func (r *R) ReadSmartport() (any, error) {
	s, err := r.GetScalars([]KV{{"admin", spAdmin}, {"oper", spOper}, {"learning", spLearning}, {"busy", spBusy},
		{"voice", spVoiceMode}, {"cdp", cdpGlobalRunOn}, {"lldp", spLldpOn}}, 0)
	if err != nil {
		return nil, err
	}
	if s["admin"] == nil {
		// A switch without Auto Smartport: nothing more to ask it.
		return M{"supported": false, "types": L{}, "ports": L{}}, nil
	}
	typeKeys := []string{}
	for n := 3; n <= 13; n++ {
		typeKeys = append(typeKeys, strconv.Itoa(n))
	}
	trows, err := r.GetRows(spTypes, []int{2, 3, 6}, typeKeys)
	if err != nil {
		return nil, err
	}
	// The parameters of each type's built-in macro (macro type 1).
	params := map[int]L{}
	for _, vb := range r.WalkRawAll(spMacroPar + ".4") {
		t, m, name, ok := spParamIndex(strings.TrimPrefix(vb.OID, spMacroPar+".4."))
		if !ok || m != 1 {
			continue
		}
		params[t] = append(params[t], M{"name": name, "value": Text(vb.Value)})
	}
	types := L{}
	for _, w := range trows {
		n := w.Index[0]
		ps := params[n]
		if ps == nil {
			ps = L{}
		}
		sort.SliceStable(ps, func(i, j int) bool { return spParamRank(ps[i]) < spParamRank(ps[j]) })
		types = append(types, M{"type": spTypeNames[n], "status": NamedOrNil(spStatusWords, w.Cols[2]),
			"macro": Text(w.Cols[3]), "builtin": w.Cols[6] == nil || Number(w.Cols[6]) != 2, "params": ps})
	}
	present, err := r.presentBridgePorts()
	if err != nil {
		return nil, err
	}
	prows, err := r.GetRows(spPorts, []int{2, 3, 4, 5, 6}, Keys(present))
	if err != nil {
		return nil, err
	}
	ports := L{}
	for _, w := range prows {
		c := w.Cols
		ports = append(ports, M{"ifIndex": w.Index[0], "auto": Truth(c[2]), "type": NamedOrNil(spTypeNames, c[3]), "learnt": NamedOrNil(spTypeNames, c[5]),
			"persistent": c[4] != nil && Number(c[4]) == 1, "method": NamedOrNil(spMethodWords, c[6])})
	}
	lb := BytesOf(s["learning"])
	return M{"supported": true, "admin": NamedOrNil(spAdminWords, s["admin"]), "oper": Truth(s["oper"]), "busy": Truth(s["busy"]),
		"learning":     M{"cdp": len(lb) > 0 && lb[0]&0x80 != 0, "lldp": len(lb) > 0 && lb[0]&0x40 != 0},
		"telephonyOui": s["voice"] != nil && Number(s["voice"]) == 3,
		"cdpOn":        Truth(s["cdp"]), "lldpOn": Truth(s["lldp"]),
		"types": types, "ports": ports}, nil
}

// spParamRank orders a macro's parameters as the switch's page does:
// $native_vlan, $voice_vlan, $max_hosts, then the rest by name.
func spParamRank(p any) string {
	name, _ := p.(M)["name"].(string)
	switch name {
	case "$native_vlan":
		return "0"
	case "$voice_vlan":
		return "1"
	case "$max_hosts":
		return "2"
	}
	return "3" + name
}
