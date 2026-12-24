package reads

import (
	"context"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ping with every option the switch's page has (rsPingInetEntry): by address
// or by name, IPv4 or IPv6, the address it is sent from, the interval and
// the count. It is started, read while it runs, then removed, since the
// count goes to 65535.

// diagHost is a ping's or traceroute's destination as the page asks for it.
type diagHost struct {
	kind  int    // InetAddressType: 1 IPv4, 2 IPv6, 4 IPv6 with its zone, 16 a name
	bytes []byte // the address or name
	text  string
}

func (h diagHost) index() string {
	return itoa(h.kind) + "." + itoa(len(h.bytes)) + "." + joinInts(bytesToInts(h.bytes), ".")
}

var diagName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,157}[A-Za-z0-9])?$`)

// diagTarget reads { address, by, version, ifIndex }: by "name" for a host
// name; version 6 for IPv6, whose link-local addresses need the interface
// they are on.
func diagTarget(p M) (diagHost, error) {
	a := strings.TrimSpace(jsOrEmpty(p["address"]))
	if p["by"] == "name" {
		if !diagName.MatchString(a) {
			return diagHost{}, errors.New("The name must be a host name, such as server.example.com.")
		}
		return diagHost{16, []byte(a), a}, nil
	}
	if Number(p["version"]) != 6 {
		ip, err := CheckAddress(a)
		if err != nil {
			return diagHost{}, err
		}
		return diagHost{1, ipv4Bytes(ip), ip}, nil
	}
	b := v6Bytes(a)
	if b == nil {
		return diagHost{}, errors.New("The address must be an IPv6 address, such as 2001:db8::1.")
	}
	raw := intsToBytes(b)
	if !isLinkLocal(b) {
		return diagHost{2, raw, a}, nil
	}
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return diagHost{}, errors.New("A link-local address must have the interface it is on.")
	}
	return diagHost{4, append(raw, byte(ifx>>24), byte(ifx>>16), byte(ifx>>8), byte(ifx)), a}, nil
}

// lookUpHost is a name's address, from this computer's DNS.
func lookUpHost(name string, six bool) (diagHost, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	network, word := "ip4", "IPv4"
	if six {
		network, word = "ip6", "IPv6"
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, network, name)
	if err != nil || len(ips) == 0 {
		return diagHost{}, errors.New("This computer found no " + word + " address for " + name + ".")
	}
	if ip := ips[0].To4(); ip != nil && !six {
		return diagHost{1, ip, name + " (" + ip.String() + ")"}, nil
	}
	return diagHost{2, ips[0].To16(), name + " (" + ips[0].String() + ")"}, nil
}

// diagSource is the Source IP picked: one of the switch's own addresses, or
// none for Auto. A link-local one names its interface, as fe80::1%100997,
// since every interface can have the same.
func diagSource(v any) (int, []byte, error) {
	a := strings.TrimSpace(jsOrEmpty(v))
	if a == "" {
		return 0, nil, nil
	}
	if b := ipv4Bytes(a); b != nil {
		return 1, b, nil
	}
	a, zone, _ := strings.Cut(a, "%")
	if b := v6Bytes(a); b != nil {
		if isLinkLocal(b) {
			ifx, err := CheckIfIndex(zone, false)
			if err != nil {
				return 0, nil, errors.New("A link-local source must have the interface it is on.")
			}
			return 4, append(intsToBytes(b), byte(ifx>>24), byte(ifx>>16), byte(ifx>>8), byte(ifx)), nil
		}
		return 2, intsToBytes(b), nil
	}
	return 0, nil, errors.New("The source must be one of the switch's own addresses.")
}

var pingToken = regexp.MustCompile(`^(1\.4|2\.16|4\.20|16\.\d{1,3})(\.\d{1,3})+$`)

func checkPingToken(v any) (string, error) {
	t := jsOrEmpty(v)
	if !pingToken.MatchString(t) {
		return "", errors.New("The ping must be one this app started.")
	}
	return t, nil
}

// StartPing starts a ping: { address, by, version, ifIndex, source,
// intervalMs, count }. The answer's ping names it for ReadPing and StopPing.
func (r *R) StartPing(p M) (M, error) {
	h, err := diagTarget(p)
	if err != nil {
		return nil, err
	}
	n, err := diagRange(p["count"], 1, 65535, "The number of pings", 4)
	if err != nil {
		return nil, err
	}
	gap, err := diagRange(p["intervalMs"], 50, 65535, "The ping interval (ms)", 2000)
	if err != nil {
		return nil, err
	}
	srcKind, src, err := diagSource(p["source"])
	if err != nil {
		return nil, err
	}
	// The switch looks a name up itself, but takes no source with one, so
	// with a source the computer this app runs on looks it up.
	if src != nil && h.kind == 16 {
		if h, err = lookUpHost(h.text, Number(p["version"]) == 6); err != nil {
			return nil, err
		}
	}
	ix := h.index()
	at := func(c int) string { return pingEntry + "." + itoa(c) + "." + ix }
	status := at(15)
	if r.Int(status) != nil {
		return nil, errors.New("A ping to " + h.text + " is already running on the switch. Try again in a few seconds.")
	}
	// The switch's page has one number for both: how long to wait for an
	// answer, and before the next ping.
	vbs := []SetVBAlias{I(at(3), n), I(at(4), 64), I(at(5), gap), I(at(6), gap)}
	if src != nil {
		// Column 1, the address type, is the source's here: the switch
		// refuses any source without it (SWITCH-NOTES).
		vbs = append(vbs, I(at(1), srcKind), OCT(at(16), src))
	}
	vbs = append(vbs, I(status, RowCreateAndGo))
	tried, err := r.TryForms([]Form{{Name: "every option and createAndGo in one PDU", Steps: [][]SetVBAlias{vbs}}},
		func() (bool, error) { return r.Int(status) != nil, nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	return M{"ping": ix, "address": h.text, "count": n, "intervalMs": gap, "via": tried.Via}, nil
}

// ReadPing is how far a ping has got.
func (r *R) ReadPing(ping any) (M, error) {
	ix, err := checkPingToken(ping)
	if err != nil {
		return nil, err
	}
	cols := []int{8, 9, 10, 11, 12, 13} // sent, received, min, avg, max, completion
	oids := make([]string, len(cols))
	for i, c := range cols {
		oids[i] = pingEntry + "." + strconv.Itoa(c) + "." + ix
	}
	vbs, err := r.GetChunk(oids)
	if err != nil {
		return nil, err
	}
	v := make([]any, len(cols))
	for i := range cols {
		v[i] = numOf(vbs, i)
	}
	c, ok := v[5].(float64)
	if !ok {
		return nil, errors.New("That ping is no longer on the switch.")
	}
	got := numOr(v[1], 0) > 0
	pick := func(x any) any {
		if got {
			return x
		}
		return nil
	}
	word, ok := pingCompletion[c]
	if !ok {
		word = String(c)
	}
	return M{"done": c != pingRunning, "sent": v[0], "received": v[1], "lost": numOr(v[0], 0) - numOr(v[1], 0),
		"minMs": pick(v[2]), "avgMs": pick(v[3]), "maxMs": pick(v[4]), "result": word}, nil
}

// StopPing removes a ping from the switch, finished or not.
func (r *R) StopPing(ping any) (M, error) {
	ix, err := checkPingToken(ping)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(pingEntry+".15."+ix, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"ping": ix, "removed": true}, nil
}

// HostFrom is a server as a page names it ({ address, by, version, ifIndex }):
// its InetAddressType and bytes, a name looked up from this computer.
func HostFrom(p M) (kind int, addr []byte, err error) {
	h, err := diagTarget(p)
	if err == nil && h.kind == 16 {
		h, err = lookUpHost(h.text, Number(p["version"]) == 6)
	}
	return h.kind, h.bytes, err
}
