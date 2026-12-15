package reads

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// The MAC Address Tables pages' writes (mactables.go): the aging time and
// the reserved MAC addresses. Every one is read back before it counts.

// SetAgingTime sets how long the switch keeps a learned address, in
// seconds, within the range the switch reports (10 to 375 on the C1300).
func (r *R) SetAgingTime(v any) (M, error) {
	lo, hi := 10.0, 375.0
	if p := r.Int(agingMinOID); p != nil {
		lo = *p
	}
	if p := r.Int(agingMaxOID); p != nil {
		hi = *p
	}
	sec := Number(v)
	if sec != float64(int(sec)) || sec < lo || sec > hi {
		return nil, Fail("The aging time must be a whole number of seconds from " + strconv.Itoa(int(lo)) + " to " + strconv.Itoa(int(hi)) + ".")
	}
	t, err := r.TryForms([]Form{{"aging time", [][]SetVBAlias{{I(agingTimeOID, int(sec))}}}}, func() (bool, error) {
		return IntIs(r.Int(agingTimeOID), sec), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["seconds"] = sec
	return out, nil
}

// reservedSpec is a reserved MAC address row as the page names it.
type reservedSpec struct {
	mac    []byte
	encap  int
	proto  []byte // five bytes, a shorter id at the start
	alt    []byte // the same id at the end of the five bytes, or nil
	action int    // 1 bridge, 2 discard; 0 when not given
}

func checkReserved(b map[string]any, needAction bool) (reservedSpec, error) {
	var s reservedSpec
	mac, err := secCheckMac(b["mac"])
	if err != nil {
		return s, err
	}
	if mac[0] != 0x01 || mac[1] != 0x80 || mac[2] != 0xc2 || mac[3] != 0 || mac[4] != 0 || mac[5] > 0x2f {
		return s, Fail("The MAC address must be a reserved one, 01:80:c2:00:00:00 to 01:80:c2:00:00:2f.")
	}
	s.mac = mac
	ft := strings.ToLower(strings.TrimSpace(jsOrEmpty(b["frameType"])))
	if ft == "" {
		ft = "all"
	}
	s.encap = ReservedFrameTypes[ft]
	if s.encap == 0 {
		return s, Fail("The frame type must be all, ethernet-v2, llc or llc-snap.")
	}
	s.proto = make([]byte, 5)
	if n := reservedProtoBytes[s.encap]; n > 0 {
		h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(jsOrEmpty(b["protocol"]))), "0x")
		if h == "" || len(h) > 2*n {
			return s, Fail("The protocol must be 1 to " + strconv.Itoa(2*n) + " hexadecimal digits for this frame type.")
		}
		if len(h)%2 == 1 {
			h = "0" + h
		}
		p, err := hex.DecodeString(h)
		if err != nil {
			return s, Fail("The protocol must be hexadecimal, like 0x88cc.")
		}
		if s.encap == 2 && (len(p) < 2 || p[0] < 0x06) {
			return s, Fail("An Ethernet V2 protocol must be from 0x0600 to 0xffff.")
		}
		copy(s.proto, p)
		if len(p) < 5 {
			s.alt = make([]byte, 5)
			copy(s.alt[5-len(p):], p)
		}
	}
	switch strings.ToLower(jsOrEmpty(b["action"])) {
	case "bridge":
		s.action = 1
	case "discard":
		s.action = 2
	default:
		if needAction {
			return s, Fail("The action must be bridge or discard.")
		}
	}
	return s, nil
}

// indexes are the row's index as the MIB says (five protocol bytes with no
// length), a two-byte id first at the start of the five, then at their end.
func (s reservedSpec) indexes() []string {
	head := joinInts(bytesToInts(s.mac), ".") + "." + strconv.Itoa(s.encap) + "."
	out := []string{head + joinInts(bytesToInts(s.proto), ".")}
	if s.alt != nil {
		out = append(out, head+joinInts(bytesToInts(s.alt), "."))
	}
	return out
}

// reservedRow is the row the switch holds for s, or nil.
func (r *R) reservedRow(s reservedSpec) M {
	mac := secMacOf(s.mac)
	proto := reservedProtocol(s.encap, bytesToInts(s.proto))
	for _, x := range r.readReserved() {
		row := x.(M)
		if row["mac"] == mac && row["frameType"] == frameTypeName(s.encap) && row["protocol"] == proto {
			return row
		}
	}
	return nil
}

func actionName(a int) string {
	if a == 2 {
		return "discard"
	}
	return "bridge"
}

// AddReserved adds a reserved MAC address row: its address, frame type,
// protocol (unless the frame type is all) and action.
func (r *R) AddReserved(b map[string]any) (M, error) {
	s, err := checkReserved(b, true)
	if err != nil {
		return nil, err
	}
	if r.reservedRow(s) != nil {
		return nil, Fail("That reserved MAC address and frame type are already in the table.")
	}
	var forms []Form
	for i, ix := range s.indexes() {
		col := func(c int) string { return reservedTable + "." + strconv.Itoa(c) + "." + ix }
		suffix := ""
		if i == 1 {
			suffix = ", the protocol at the end"
		}
		forms = append(forms,
			Form{"createAndGo with the action" + suffix, [][]SetVBAlias{{I(col(4), s.action), I(col(5), RowCreateAndGo)}}},
			Form{"createAndGo, then the action" + suffix, [][]SetVBAlias{{I(col(5), RowCreateAndGo)}, {I(col(4), s.action)}}})
	}
	undo := func() {
		for _, ix := range s.indexes() {
			_ = r.SetVarbinds(I(reservedTable+".5."+ix, RowDestroy))
		}
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		row := r.reservedRow(s)
		return row != nil && row["action"] == actionName(s.action), nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["mac"], out["action"] = secMacOf(s.mac), actionName(s.action)
	return out, nil
}

// SetReservedAction changes a reserved MAC address row's action.
func (r *R) SetReservedAction(b map[string]any) (M, error) {
	s, err := checkReserved(b, true)
	if err != nil {
		return nil, err
	}
	row := r.reservedRow(s)
	if row == nil {
		return nil, Fail("There is no such reserved MAC address row.")
	}
	t, err := r.TryForms([]Form{{"action", [][]SetVBAlias{{I(reservedTable+".4."+row["key"].(string), s.action)}}}}, func() (bool, error) {
		now := r.reservedRow(s)
		return now != nil && now["action"] == actionName(s.action), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["action"] = actionName(s.action)
	return out, nil
}

// DeleteReserved deletes a reserved MAC address row.
func (r *R) DeleteReserved(b map[string]any) (M, error) {
	s, err := checkReserved(b, false)
	if err != nil {
		return nil, err
	}
	row := r.reservedRow(s)
	if row == nil {
		return M{"deleted": true, "via": "not there", "refused": L{}}, nil
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(reservedTable+".5."+row["key"].(string), RowDestroy)}}}}, func() (bool, error) {
		return r.reservedRow(s) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["deleted"] = true
	return out, nil
}
