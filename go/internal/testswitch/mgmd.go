package testswitch

import "strings"

// What .253 did on 15 Dec 2026 with MGMD-STD-MIB's router interface
// table (the IGMP and MLD Interface Settings and Proxy pages): a row made
// with createAndGo holds the defaults, its rlMgmdInterfaceExt row with it,
// and a destroyed row takes its ext row along.
const (
	mgmdRouter    = "1.3.6.1.2.1.185.1.2.1"
	mgmdRouterExt = "1.3.6.1.4.1.9.6.1.101.225.1.1"
)

// The defaults by column: query interval 125 s, version 3, max response
// 100 tenths, no proxy, robustness 2, last member 10 tenths.
var mgmdDefaults = map[string]Value{"4": gauge(125), "6": gauge(3), "7": gauge(100), "12": integer(0), "14": gauge(2), "15": gauge(10)}

func (s *Switch) mgmdAfterSet(vbs []Varbind) {
	set := map[string]bool{}
	for _, vb := range vbs {
		set[vb.OID] = true
	}
	for _, vb := range vbs {
		key, ok := strings.CutPrefix(vb.OID, mgmdRouter+".5.")
		if !ok {
			continue
		}
		switch {
		case isNum(vb.Value, 4):
			for col, v := range mgmdDefaults {
				oid := mgmdRouter + "." + col + "." + key
				if _, had := s.get(oid); !had && !set[oid] {
					s.put(oid, v)
				}
			}
			for col, v := range map[string]Value{"15": integer(2), "18": integer(-1)} {
				if _, had := s.get(mgmdRouterExt + "." + col + "." + key); !had {
					s.put(mgmdRouterExt+"."+col+"."+key, v)
				}
			}
		case isNum(vb.Value, 6):
			for _, col := range []string{"15", "18"} {
				s.remove(mgmdRouterExt + "." + col + "." + key)
			}
		}
	}
}
