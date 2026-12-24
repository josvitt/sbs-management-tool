package reads

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

// Multicast > MAC Group Address and IP Multicast Group Address: the static
// multicast groups, decoded from rows the switch made from config lines on
// .253 (mcast-groups-probe, 15 Dec 2026; docs/SWITCH-NOTES.md).
//
// dot1qStaticMulticastTable (Q-BRIDGE), index VLAN . MAC (6 octets) .
// receive port 0: .3 static ports, .4 forbidden ports (PortLists, bit 1 is
// ifIndex 1), .5 status, permanent(3) for every row; invalid(2) removes one.
//
// rlBrgStaticInetMulticastTable, index VLAN . group type . length . group .
// source type . length . source (source 0.0.0.0 when there is none): .6
// static ports, .7 forbidden ports, .8 RowStatus. A create carries both
// lists and createAndGo in one PDU ("Incompleteness error" otherwise).

const (
	mcStaticMac = "1.3.6.1.2.1.17.7.1.3.2.1"
	mcInet      = V + ".116.5.1"
	mcFilter    = V + ".55.1.0"
	mcInetMode  = V + ".117.2.1.3" // index: 1 IPv4 | 2 IPv6, then the VLAN
)

// mcMethod is rlBrgMulticastInetManagerAdminVlanMode.
var mcMethod = map[int]string{1: "mac-group", 2: "ip-group", 3: "ip-src-group"}

// portsOfList is the ifIndexes set in a PortList.
func portsOfList(v any) []int {
	out := []int{}
	for i, x := range BytesOf(v) {
		for b := 0; b < 8; b++ {
			if x&(0x80>>uint(b)) != 0 {
				out = append(out, i*8+b+1)
			}
		}
	}
	return out
}

// inetOfIndex reads an InetAddress (type, length, octets) from index arcs at
// i; it returns the address text, the family word and the next arc.
func inetOfIndex(ix []int, i int) (string, string, int, bool) {
	if i+1 >= len(ix) {
		return "", "", 0, false
	}
	t, n := ix[i], ix[i+1]
	if i+2+n > len(ix) {
		return "", "", 0, false
	}
	b := make([]byte, n)
	for k := 0; k < n; k++ {
		b[k] = byte(ix[i+2+k])
	}
	fam := map[int]string{1: "ipv4", 2: "ipv6"}[t]
	text := ""
	if n == 4 || n == 16 {
		text = net.IP(b).String()
	}
	return text, fam, i + 2 + n, true
}

// ReadMcastGroups is both pages: the bridge multicast filtering switch,
// each VLAN's forwarding method, and every static group.
func (r *R) ReadMcastGroups() (any, error) {
	vlans, err := r.switchVlans()
	if err != nil {
		return nil, err
	}
	oids := []string{mcFilter}
	for _, v := range vlans {
		oids = append(oids, mcInetMode+".1."+strconv.Itoa(v), mcInetMode+".2."+strconv.Itoa(v))
	}
	got, err := r.getAll(oids)
	if err != nil {
		return nil, err
	}
	vl := L{}
	for _, v := range vlans {
		x := strconv.Itoa(v)
		vl = append(vl, M{"vlan": v, "ipv4": NamedOrNil(mcMethod, got[mcInetMode+".1."+x]), "ipv6": NamedOrNil(mcMethod, got[mcInetMode+".2."+x])})
	}
	macRows, _ := r.WalkColumns(mcStaticMac, []int{3, 4, 5})
	macs := L{}
	for _, w := range macRows {
		if len(w.Index) != 8 || w.Cols[5] == nil || int(Number(w.Cols[5])) == 2 {
			continue
		}
		b := make([]byte, 6)
		for k := range b {
			b[k] = byte(w.Index[1+k])
		}
		macs = append(macs, M{"vlan": w.Index[0], "mac": secMacOf(b), "static": portsOfList(w.Cols[3]), "forbidden": portsOfList(w.Cols[4])})
	}
	ipRows, _ := r.WalkColumns(mcInet, []int{6, 7, 8})
	ips := L{}
	for _, w := range ipRows {
		if len(w.Index) < 1 || w.Cols[8] == nil {
			continue
		}
		g, fam, next, ok := inetOfIndex(w.Index, 1)
		if !ok {
			continue
		}
		src, _, _, ok := inetOfIndex(w.Index, next)
		if !ok {
			continue
		}
		if src == "0.0.0.0" || src == "::" {
			src = ""
		}
		ips = append(ips, M{"vlan": w.Index[0], "family": fam, "group": g, "source": src,
			"static": portsOfList(w.Cols[6]), "forbidden": portsOfList(w.Cols[7])})
	}
	return M{"filtering": Truth(got[mcFilter]), "vlans": vl, "mac": macs, "ip": ips}, nil
}

// mcMacOf is a multicast MAC address from a body: six octets, the group bit
// set, in any of the usual spellings.
func mcMacOf(v any) ([]byte, error) {
	s := strings.ToLower(strings.TrimSpace(jsOrEmpty(v)))
	s = strings.NewReplacer(":", "", "-", "", ".", "").Replace(s)
	if len(s) != 12 {
		return nil, Fail("The MAC group address must be six octets, such as 01:00:5e:7f:00:fa.")
	}
	b := make([]byte, 6)
	for i := range b {
		n, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil, Fail("The MAC group address must be six octets, such as 01:00:5e:7f:00:fa.")
		}
		b[i] = byte(n)
	}
	if b[0]&1 == 0 {
		return nil, Fail("The MAC group address must be a multicast address: its first octet is odd, such as 01:00:5e:7f:00:fa.")
	}
	return b, nil
}

// mcPortsOf is a list of ifIndexes from a body, each one a port or LAG
// the switch has (present).
func mcPortsOf(v any, what string, present map[int]bool) ([]int, error) {
	out := []int{}
	seen := map[int]bool{}
	list, ok := v.([]any)
	if v != nil && !ok {
		return nil, Fail(what + " must be a list of ports.")
	}
	for _, e := range list {
		ifx, err := CheckIfIndex(e, false)
		if err != nil || !present[ifx] {
			return nil, Fail(what + " can have only the switch's ports and LAGs.")
		}
		if !seen[ifx] {
			seen[ifx] = true
			out = append(out, ifx)
		}
	}
	sort.Ints(out)
	return out, nil
}

// mcPortList is a PortList with these ifIndexes set, long enough for the
// highest one (an empty list is one zero octet).
func mcPortList(ports []int) []byte {
	b := []byte{0}
	for _, p := range ports {
		b = withPortBit(b, p, true)
	}
	return b
}

func samePorts(a, b []int) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}
