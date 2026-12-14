package reads

import (
	"strconv"
	"strings"
)

// The MAC Address Tables pages the app added in 2.107: Dynamic Address
// Settings (BRIDGE-MIB dot1dTpAgingTime, with the switch's range from
// rldot1dTpAgingTimeMin/Max) and Reserved MAC Addresses
// (CISCOSB-SpecialBpdu-MIB rlSpecialBpduTable, vendor .144).
// docs/SWITCH-NOTES.md, "MAC Address Tables pages", says what was proven.

const (
	agingTimeOID = "1.3.6.1.2.1.17.4.2.0"
	agingMinOID  = V + ".57.7.1.0"
	agingMaxOID  = V + ".57.7.2.0"
	// rlSpecialBpduTable: INDEX { MAC (6), encapsulation, protocol id
	// (5 bytes) }; columns 4 action (1 bridge, 2 discard), 5 RowStatus.
	reservedTable = V + ".144.1.1"
)

// ReservedFrameTypes are rlSpecialBpduEncap's values by the page's words:
// all (none, the MAC address alone), ethernet-v2, llc and llc-snap.
var ReservedFrameTypes = map[string]int{"all": 1, "ethernet-v2": 2, "llc": 3, "llc-snap": 4}

// reservedProtoBytes is how many of the five protocol bytes each frame type
// uses: an EtherType (2), an LLC DSAP and SSAP (2), a SNAP OUI and PID (5).
var reservedProtoBytes = map[int]int{1: 0, 2: 2, 3: 2, 4: 5}

func frameTypeName(code int) string {
	for k, v := range ReservedFrameTypes {
		if v == code {
			return k
		}
	}
	return "type " + strconv.Itoa(code)
}

// reservedProtocol is the protocol id as the page shows it: 0x and the
// bytes the frame type uses (0x88cc, 0x4242, 0x00000c2000), or nil for all.
// A two-byte id sits in the first two of the five bytes (the switch answers
// "The protocol ID is out of range" to one in the last two, 4.1.9.92), but
// one in the last two is read too.
func reservedProtocol(encap int, b []int) any {
	n := reservedProtoBytes[encap]
	if n == 0 || len(b) < n {
		return nil
	}
	use := b[len(b)-n:]
	if n < len(b) && (b[0] != 0 || b[1] != 0) {
		use = b[:n]
	}
	var sb strings.Builder
	sb.WriteString("0x")
	for _, x := range use {
		h := strconv.FormatInt(int64(x), 16)
		if len(h) < 2 {
			h = "0" + h
		}
		sb.WriteString(h)
	}
	return sb.String()
}

// reservedOfIndex reads a row's index: the MAC address, the encapsulation
// and the protocol id, which the switch may send with or without a length
// byte in front of its five bytes.
func reservedOfIndex(ix []int) (mac any, encap int, proto []int, ok bool) {
	if len(ix) < 7 {
		return nil, 0, nil, false
	}
	mac, encap, proto = macOfInts(ix[:6]), ix[6], ix[7:]
	if len(proto) == 6 && proto[0] == 5 {
		proto = proto[1:]
	}
	return mac, encap, proto, mac != nil && len(proto) == 5
}

func (r *R) readReserved() L {
	out := L{}
	rows, _ := r.WalkColumns(reservedTable, []int{4, 5})
	for _, w := range rows {
		mac, encap, proto, ok := reservedOfIndex(w.Index)
		if !ok {
			continue
		}
		action := "bridge"
		if Number(w.Cols[4]) == 2 {
			action = "discard"
		}
		out = append(out, M{"key": w.Key, "mac": mac, "frameType": frameTypeName(encap),
			"protocol": reservedProtocol(encap, proto), "action": action})
	}
	return out
}

// ReadMacTables is the MAC Address Tables pages' reader: the aging time
// and its range, and the reserved MAC addresses.
func (r *R) ReadMacTables() (any, error) {
	s, err := r.GetScalars([]KV{{"aging", agingTimeOID}, {"min", agingMinOID}, {"max", agingMaxOID}}, 0)
	if err != nil {
		return nil, err
	}
	num := func(v any) any {
		if v == nil {
			return nil
		}
		return Number(v)
	}
	return M{"aging": M{"seconds": num(s["aging"]), "min": num(s["min"]), "max": num(s["max"])},
		"reserved": r.readReserved()}, nil
}
