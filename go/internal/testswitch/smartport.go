package testswitch

import "strings"

// Smartport as .253 did it (4.1.9.92, 15 Dec 2026, smartport-probe): a
// port set to a type by hand is acquired by configuration (2) and its last
// macro is the type's; setting the learnt type (column 9 true) gives it back
// its learnt type, acquired by default (1), and the last macro is the undo
// macro ("no_<type>"); column 9 reads false again. Turning the port's Auto
// Smartport on again marks it acquired by learning (4). A port's type can't
// be set to Unknown, nor to Default unless it is Unknown (refuseSmartport).
// The reapply row (rlAutoSmartTrunkRefreshTable) is gone once made.

const (
	spPortsT   = "1.3.6.1.4.1.9.6.1.101.150.1.8.1"
	spRefreshT = "1.3.6.1.4.1.9.6.1.101.150.1.10.1"
)

var spMacros = map[int64]string{3: "printer", 4: "desktop", 5: "guest", 6: "server", 7: "host", 8: "ip_camera", 9: "ip_phone",
	10: "ip_phone_desktop", 11: "switch", 12: "router", 13: "ap"}

func (s *Switch) refuseSmartport(vbs []Varbind) string {
	for _, vb := range vbs {
		port, ok := strings.CutPrefix(vb.OID, spPortsT+".3.")
		if !ok || vb.Type != Integer {
			continue
		}
		if vb.Int == 1 {
			return "WrongValue: Smart port type Unknown is not user configurable."
		}
		if cur, ok := s.get(spPortsT + ".3." + port); ok && vb.Int == 2 && cur.Num() != 1 {
			return "WrongValue: Only unknown type can be changed to default manually."
		}
	}
	return ""
}

func (s *Switch) smartportAfterSet(vb Varbind) {
	if strings.HasPrefix(vb.OID, spRefreshT+".") {
		s.remove(vb.OID)
		return
	}
	if port, ok := strings.CutPrefix(vb.OID, spPortsT+".3."); ok {
		s.put(spPortsT+".6."+port, integer(2))
		s.put(spPortsT+".7."+port, octets([]byte(spMacros[vb.Int])))
		return
	}
	if port, ok := strings.CutPrefix(vb.OID, spPortsT+".9."); ok && vb.Type == Integer && vb.Int == 1 {
		cur, _ := s.get(spPortsT + ".3." + port)
		learnt, _ := s.get(spPortsT + ".5." + port)
		s.put(spPortsT+".3."+port, integer(learnt.Num()))
		s.put(spPortsT+".6."+port, integer(1))
		s.put(spPortsT+".9."+port, integer(2))
		if m := spMacros[cur.Num()]; m != "" {
			s.put(spPortsT+".7."+port, octets([]byte("no_"+m)))
		}
		return
	}
	if port, ok := strings.CutPrefix(vb.OID, spPortsT+".2."); ok && vb.Type == Integer && vb.Int == 1 {
		if acq, _ := s.get(spPortsT + ".6." + port); acq.Num() != 2 {
			s.put(spPortsT+".6."+port, integer(4))
		}
	}
}
