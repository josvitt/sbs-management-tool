package reads

import (
	"strings"
)

// ServerAddr names a RADIUS or TACACS+ server in its row's
// index: an InetAddressType and the InetAddress octets.
type ServerAddr struct {
	Kind  int // 1 IPv4, 2 IPv6, 4 IPv6 with its zone, 16 a name
	Bytes []byte
}

// Index is the address as an index: type, length and octets.
func (a ServerAddr) Index() string {
	return joinInts(append([]int{a.Kind, len(a.Bytes)}, bytesToInts(a.Bytes)...), ".")
}

// ParseServerAddr is a server's address as the app's form gives it: an IPv4
// or global IPv6 address, a host name (type 16), or a link-local address with
// the interface it is on (fe80::1%100000), which the switch files as type 4
// with the interface's ifIndex after the address, as its own command line
// does (24 Dec 2026). A row made elsewhere may hold no interface: .253 takes
// a TACACS+ server so. Only adding asks for it.
func ParseServerAddr(v any, adding bool) (ServerAddr, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	if s == "" {
		return ServerAddr{}, Fail("Give the server's address or name.")
	}
	if b := ipv4Bytes(s); b != nil {
		return ServerAddr{Kind: 1, Bytes: b}, nil
	}
	addr, zone, zoned := strings.Cut(s, "%")
	if b := v6Bytes(addr); b != nil {
		ip := intsToBytes(b)
		if !isLinkLocal(b) {
			if zoned {
				return ServerAddr{}, Fail("Only a link-local address takes an interface.")
			}
			return ServerAddr{Kind: 2, Bytes: ip}, nil
		}
		if !zoned && !adding {
			return ServerAddr{Kind: 2, Bytes: ip}, nil
		}
		ifx, err := CheckIfIndex(zone, false)
		if err != nil {
			return ServerAddr{}, Fail("A link-local address needs the interface it is on.")
		}
		full := append(append([]byte{}, ip...), byte(ifx>>24), byte(ifx>>16), byte(ifx>>8), byte(ifx))
		return ServerAddr{Kind: 4, Bytes: full}, nil
	}
	if digitsDotsRe.MatchString(s) || strings.ContainsAny(s, ":%") {
		return ServerAddr{}, Fail(s + " is not a valid IP address.")
	}
	if len(s) > 158 || !hostNameRe.MatchString(s) {
		return ServerAddr{}, Fail(s + " is not a valid host name.")
	}
	return ServerAddr{Kind: 16, Bytes: []byte(strings.TrimSuffix(s, "."))}, nil
}
