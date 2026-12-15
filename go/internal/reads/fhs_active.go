package reads

import "strconv"

// FHS Status (the switch's Security > IPv6 First Hop Security > FHS Status
// page): what each feature applies on one port in one VLAN, and where each
// value comes from. CISCOSB-IPV6FHS-MIB's active policy tables
// (rl*ActivePolicyTable, .N.7, neighbor binding .4.9), indexed by ifIndex
// and VLAN. Each setting column is followed by its RlIpv6FhsSettingType
// column: 1 the default, 2 the switch-wide setting, 3 the VLAN's policy,
// 4 the port's policy. docs/SWITCH-NOTES.md, "IPv6 first hop security".

// fhsActiveTable is a feature's active policy table under its group.
var fhsActiveTable = map[int]string{1: "7.1", 2: "7.1", 3: "7.1", 4: "9.1", 5: "7.1", 6: "7.1"}

// fhsActiveSetting is one setting column of an active policy table, with
// its "from" column right after it.
type fhsActiveSetting struct {
	c     int
	key   string
	words map[int]string // nil: the number as it is; for text: unused
	text  bool           // a prefix list name; "" is none
	none  int            // the value that means "not checked" (-99: none)
}

const fhsNoNone = -99

var fhsOnOff = map[int]string{1: "on", 2: "off"}

// fhsActiveCols are each feature's active settings, in the order of the
// switch's FHS Status page.
var fhsActiveCols = map[int][]fhsActiveSetting{
	1: {{c: 5, key: "logDrop", words: fhsOnOff, none: fhsNoNone}},
	3: {{c: 5, key: "role", words: map[int]string{1: "host", 2: "router"}, none: fhsNoNone},
		{c: 11, key: "managedFlag", words: fhsFlagWords, none: 0},
		{c: 17, key: "otherFlag", words: fhsFlagWords, none: 0},
		{c: 13, key: "raAddressList", text: true, none: fhsNoNone},
		{c: 15, key: "raPrefixList", text: true, none: fhsNoNone},
		{c: 7, key: "hopLimitMin", none: 0}, {c: 9, key: "hopLimitMax", none: 0},
		{c: 19, key: "prefMin", words: fhsPrefWords, none: 0}, {c: 21, key: "prefMax", words: fhsPrefWords, none: 0}},
	5: {{c: 5, key: "role", words: map[int]string{1: "client", 2: "server"}, none: fhsNoNone},
		{c: 9, key: "replyPrefixList", text: true, none: fhsNoNone},
		{c: 7, key: "serverAddressList", text: true, none: fhsNoNone},
		{c: 11, key: "prefMin", none: -2}, {c: 13, key: "prefMax", none: -2}},
	2: {{c: 5, key: "role", words: map[int]string{1: "host", 2: "router"}, none: fhsNoNone},
		{c: 7, key: "dropUnsecured", words: fhsOnOff, none: fhsNoNone},
		{c: 9, key: "secLevelMin", none: -2},
		{c: 11, key: "validateMac", words: fhsOnOff, none: fhsNoNone}},
	4: {{c: 5, key: "role", words: map[int]string{1: "perimeter", 2: "internal"}, none: fhsNoNone},
		{c: 7, key: "logBinding", words: fhsOnOff, none: fhsNoNone},
		{c: 17, key: "prefixValidation", words: fhsOnOff, none: fhsNoNone},
		{c: 19, key: "addressConfig", words: fhsAddrConfigWords, none: fhsNoNone},
		{c: 9, key: "maxPerVlan", none: -2}, {c: 11, key: "maxPerPort", none: -2}, {c: 13, key: "maxPerMac", none: -2},
		{c: 15, key: "lifetime", none: fhsNoNone}},
	6: {{c: 5, key: "trusted", words: fhsOnOff, none: fhsNoNone}},
}

// fhsFromWords are RlIpv6FhsSettingType's values.
var fhsFromWords = map[int]string{1: "default", 2: "global", 3: "vlan", 4: "port"}

// ReadFhsActive is what each feature applies on one port (or LAG) in one
// VLAN: the policies attached to each and every setting with where it
// comes from. One GET per feature.
func (r *R) ReadFhsActive(ifIndex, vlan any) (any, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	ix := strconv.Itoa(ifx) + "." + strconv.Itoa(v)
	features := L{}
	answered := false
	for _, f := range FhsFeatures {
		t := fhsOID(f.N, fhsActiveTable[f.N])
		cols := fhsActiveCols[f.N]
		oids := []string{t + ".3." + ix, t + ".4." + ix}
		for _, c := range cols {
			oids = append(oids, t+"."+strconv.Itoa(c.c)+"."+ix, t+"."+strconv.Itoa(c.c+1)+"."+ix)
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			return nil, err
		}
		val := func(i int) any {
			if i < len(vbs) && !vbs[i].IsErr() {
				return vbs[i].Value
			}
			return nil
		}
		if val(0) == nil && val(2) == nil {
			features = append(features, M{"key": f.Key, "answered": false})
			continue
		}
		answered = true
		set := L{}
		for i, c := range cols {
			raw, from := val(2+2*i), val(3+2*i)
			s := M{"key": c.key, "from": fhsWords(fhsFromWords, from)}
			switch {
			case raw == nil:
				s["value"] = nil
			case c.text:
				if t := Text(raw); t != "" {
					s["value"] = t
				} else {
					s["value"] = "none"
				}
			default:
				n, ok := fhsInt(raw)
				switch {
				case !ok:
					s["value"] = nil
				case n == c.none || n == -1:
					s["value"] = "none"
				case c.words != nil:
					s["value"] = fhsWords(c.words, raw)
				default:
					s["value"] = n
				}
			}
			set = append(set, s)
		}
		features = append(features, M{"key": f.Key, "answered": true, "portPolicy": Text(val(0)), "vlanPolicy": Text(val(1)), "settings": set})
	}
	return M{"ifIndex": ifx, "vlan": v, "supported": answered, "features": features}, nil
}
