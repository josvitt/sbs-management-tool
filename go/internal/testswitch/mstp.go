package testswitch

import (
	"strconv"
	"strings"
)

// MSTP as .253 did it (4.1.9.92, 14 Dec 2026, mstp-probe and mstp-pages):
// making a row of rldot1sMstpSwInstanceTable (the instance's number) points
// it at the lowest free internal number (1 to 16, its SwInstanceId column),
// and the instance, instance port and instance VLAN tables get rows under
// the instance's number, the instance with priority 32768. A VLAN's group is
// the instance's number. Copying pending to active (PendingAction 1) makes
// each VLAN's pending group its active group, and the region name and
// revision active; copying active to pending (2) does the reverse. A group
// naming no instance, and destroying an instance that still has VLANs, are
// refused (refuseMstp).

const (
	mstpRoot   = "1.3.6.1.4.1.9.6.1.101.57.6"
	mstpSwRow  = mstpRoot + ".18.1"
	mstpInstT  = mstpRoot + ".1.1"
	mstpVlanT  = mstpRoot + ".6.1"
	mstpListsT = mstpRoot + ".15.1"
	mstpPortT  = mstpRoot + ".2.1"
)

func (s *Switch) mstpHas(sw string) bool {
	_, ok := s.get(mstpSwRow + ".2." + sw)
	return ok
}

// refuseMstp is what the switch answers to a destroy of an instance that
// still has VLANs, and to a VLAN put in an instance that does not exist.
func (s *Switch) refuseMstp(vbs []Varbind) string {
	for _, vb := range vbs {
		if sw, ok := strings.CutPrefix(vb.OID, mstpSwRow+".3."); ok && isNum(vb.Value, 6) {
			if s.mstpHas(sw) && len(s.mstpGroupVlans(2, atoi64(sw))) > 0 {
				return "GeneralError: MSTP instance " + sw + " has associated Vlans."
			}
		}
		if _, ok := strings.CutPrefix(vb.OID, mstpVlanT+".3."); ok && vb.Type == Integer {
			if vb.Int == 0 {
				continue
			}
			if !s.mstpHas(strconv.FormatInt(vb.Int, 10)) {
				return "CommitFailed: MSTP instance " + strconv.FormatInt(vb.Int, 10) + " does not exist."
			}
		}
	}
	return ""
}

// mstpGroupVlans is the VLANs whose column col (2 active, 3 pending) is n.
func (s *Switch) mstpGroupVlans(col int, n int64) []int {
	var out []int
	for v := 1; v <= 4094; v++ {
		if g, ok := s.get(mstpVlanT + "." + strconv.Itoa(col) + "." + strconv.Itoa(v)); ok && g.Num() == n {
			out = append(out, v)
		}
	}
	return out
}

func (s *Switch) mstpAfterSet(vb Varbind) {
	if sw, ok := strings.CutPrefix(vb.OID, mstpSwRow+".3."); ok && vb.Type == Integer {
		switch vb.Int {
		case 4, 5:
			used := map[int64]bool{}
			for oid, v := range s.store {
				if strings.HasPrefix(oid, mstpSwRow+".2.") {
					used[v.Num()] = true
				}
			}
			n := int64(1)
			for used[n] {
				n++
			}
			ns := sw
			s.put(mstpSwRow+".1."+sw, integer(atoi64(sw)))
			s.put(mstpSwRow+".2."+sw, integer(n))
			s.put(mstpSwRow+".3."+sw, integer(1))
			for c, v := range map[int]Value{1: integer(atoi64(sw)), 2: integer(1), 6: integer(0), 7: integer(0), 12: integer(32768), 13: integer(20), 14: integer(n),
				5: octets([]byte{0x80, 0, 0, 0, 0x5e, 0, 0x53, 0x01})} {
				s.put(mstpInstT+"."+strconv.Itoa(c)+"."+ns, v)
			}
			// A row for each spanning tree port, as the CIST has it.
			for oid := range s.store {
				port, ok := strings.CutPrefix(oid, "1.3.6.1.2.1.17.2.15.1.2.")
				if !ok {
					continue
				}
				k := ns + "." + port
				state, _ := s.get("1.3.6.1.2.1.17.2.15.1.3." + port)
				cost, _ := s.get("1.3.6.1.2.1.17.2.15.1.5." + port)
				for c, v := range map[int]Value{1: integer(atoi64(sw)), 2: integer(atoi64(port)), 3: integer(128), 4: integer(state.Num()), 5: integer(1),
					6: integer(cost.Num()), 8: integer(0), 9: octets([]byte{0x80, 0, 0, 0, 0x5e, 0, 0x53, 0x01}), 10: octets([]byte{128, byte(atoi64(port))}),
					11: counter(0), 12: integer(0), 13: integer(5)} {
					s.put(mstpPortT+"."+strconv.Itoa(c)+"."+k, v)
				}
			}
			s.mstpLists()
		case 6:
			if s.mstpHas(sw) {
				for c := 1; c <= 14; c++ {
					s.remove(mstpInstT + "." + strconv.Itoa(c) + "." + sw)
				}
				prefix := mstpPortT + "."
				for oid := range s.store {
					if rest, ok := strings.CutPrefix(oid, prefix); ok {
						if f := strings.Split(rest, "."); len(f) == 3 && f[1] == sw {
							s.remove(oid)
						}
					}
				}
			}
			for c := 1; c <= 3; c++ {
				s.remove(mstpSwRow + "." + strconv.Itoa(c) + "." + sw)
			}
			s.mstpLists()
		}
	}
	if vb.OID == mstpRoot+".13.0" && vb.Type == Integer && (vb.Int == 1 || vb.Int == 2) {
		from, to := 3, 2
		names := [2]string{".11.0", ".4.0"}
		revs := [2]string{".12.0", ".5.0"}
		if vb.Int == 2 {
			from, to = 2, 3
			names[0], names[1] = names[1], names[0]
			revs[0], revs[1] = revs[1], revs[0]
		}
		for v := 1; v <= 4094; v++ {
			if g, ok := s.get(mstpVlanT + "." + strconv.Itoa(from) + "." + strconv.Itoa(v)); ok {
				s.put(mstpVlanT+"."+strconv.Itoa(to)+"."+strconv.Itoa(v), g)
			}
		}
		if n, ok := s.get(mstpRoot + names[0]); ok {
			s.put(mstpRoot+names[1], n)
		}
		if r, ok := s.get(mstpRoot + revs[0]); ok {
			s.put(mstpRoot+revs[1], r)
		}
		s.mstpLists()
	}
}

// mstpLists makes rldot1sMstpInstanceVlanTable again from the VLAN table:
// rows (1 active, 2 pending) by instance row, 0 for the CIST.
func (s *Switch) mstpLists() {
	insts := []int64{0}
	prefix := mstpListsT + ".2."
	for oid := range s.store {
		if rest, ok := strings.CutPrefix(oid, prefix); ok {
			if f := strings.Split(rest, "."); len(f) == 2 && f[1] != "0" && !s.mstpHas(f[1]) {
				for c := 1; c <= 6; c++ {
					s.remove(mstpListsT + "." + strconv.Itoa(c) + "." + rest)
				}
			}
		}
	}
	for oid := range s.store {
		if sw, ok := strings.CutPrefix(oid, mstpSwRow+".2."); ok {
			insts = append(insts, atoi64(sw))
		}
	}
	for db := 1; db <= 2; db++ {
		col := 2
		if db == 2 {
			col = 3
		}
		for _, n := range insts {
			lists := make([][]byte, 4)
			for i := range lists {
				lists[i] = make([]byte, 128)
			}
			for _, v := range s.mstpGroupVlans(col, n) {
				off := v - 1
				lists[off/1024][(off%1024)/8] |= 0x80 >> (off % 8)
			}
			k := strconv.Itoa(db) + "." + strconv.FormatInt(n, 10)
			s.put(mstpListsT+".1."+k, integer(int64(db)))
			s.put(mstpListsT+".2."+k, integer(n))
			for i, l := range lists {
				s.put(mstpListsT+"."+strconv.Itoa(3+i)+"."+k, octets(l))
			}
		}
	}
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
