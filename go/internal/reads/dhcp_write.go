package reads

import (
	"regexp"
	"strconv"
	"strings"
)

// switch-dhcp.js writes: the DHCP relay, its servers and its VLANs.

var dhcpRelayIf = dhcpD + ".28.1"

var dottedRe = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)

func checkRelayIP(ip any) (string, error) {
	m := dottedRe.FindStringSubmatch(jsTrim(strOr(ip)))
	bad := m == nil
	var a [4]int
	if !bad {
		for i := 0; i < 4; i++ {
			a[i], _ = strconv.Atoi(m[i+1])
			if a[i] > 255 {
				bad = true
			}
		}
	}
	if bad {
		return "", Fail("The address must be an IPv4 address like 192.0.2.10.")
	}
	if a[0] == 0 || a[0] >= 224 || (a[0] == 255 && a[1] == 255 && a[2] == 255 && a[3] == 255) {
		return "", Fail("The server address must be a single host address.")
	}
	return joinInts(a[:], "."), nil
}

func dhcpRelayOID(name string) string {
	for _, kv := range dhcpScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	panic(name)
}

// SetDhcpRelay is setRelay.
func (r *R) SetDhcpRelay(on bool) (M, error) {
	if err := r.SetVarbinds(I(dhcpRelayOID("relayEnable"), tv(on))); err != nil {
		return nil, err
	}
	return M{"enabled": on}, nil
}

// AddRelayServer is addRelayServer: the switch's own row shape, one PDU.
func (r *R) AddRelayServer(ip any) (M, error) {
	a, err := checkRelayIP(ip)
	if err != nil {
		return nil, err
	}
	rs := dhcpRelaySrv + ".3." + a
	t, err := r.TryForms([]Form{{"threshold and createAndGo, one PDU", [][]SetVBAlias{{G(dhcpRelaySrv+".2."+a, 0), I(rs, RowCreateAndGo)}}}},
		func() (bool, error) { return r.RowStatusIs(rs, 1), nil }, r.UndoPDU(I(rs, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	return M{"server": a, "via": t.Via}, nil
}

// RemoveRelayServer is removeRelayServer.
func (r *R) RemoveRelayServer(ip any) (M, error) {
	a, err := checkRelayIP(ip)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(dhcpRelaySrv+".3."+a, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(dhcpRelaySrv+".3."+a) != nil {
		return nil, Fail("The switch still lists " + a + " as a relay server.")
	}
	return M{"server": a}, nil
}

// SetRelayVlan is setRelayVlan: on sets the VLAN's bit in its list (the
// switch makes the interface row), off destroys the interface row.
func (r *R) SetRelayVlan(vlan any, on bool) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	part, off := (v-1)/1024, (v-1)%1024
	col, byt, mask := 3+part, off/8, byte(0x80>>(off%8))
	oid := dhcpRelayList + "." + itoa(col) + ".1"
	ifRow := dhcpRelayIf + ".3." + itoa(100000+v-1)
	bitIs := func(want bool) bool {
		b := r.GetBytes(oid)
		return b != nil && len(b) > byt && (b[byt]&mask != 0) == want
	}
	if !on {
		if err := r.SetVarbinds(I(ifRow, RowDestroy)); err != nil {
			return nil, err
		}
		if !bitIs(false) {
			return nil, Fail("The switch still relays on VLAN " + itoa(v) + ".")
		}
		return M{"vlan": v, "on": false}, nil
	}
	cur := r.GetBytes(oid)
	if cur == nil || len(cur) <= byt {
		return nil, Fail("The switch did not report its relay VLAN list.")
	}
	next := append([]byte{}, cur...)
	next[byt] |= mask
	t, err := r.TryForms([]Form{{"the VLAN list with its bit set", [][]SetVBAlias{{OCT(oid, next)}}}},
		func() (bool, error) { return bitIs(true) && r.RowStatusIs(ifRow, 1), nil }, r.UndoPDU(OCT(oid, cur)), false)
	if err != nil {
		return nil, err
	}
	return M{"vlan": v, "on": true, "via": t.Via}, nil
}

// ---- switch-logs.js setLevels ----

func logOID(name string) string {
	for _, kv := range logScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	panic(name)
}

// SetLogSettings is the rest of Log Settings: logging and aggregator (on/off),
// aggregationSec (15-3600), flashThreshold (0 off, 1-99 percent), origin
// (none, hostname, ipv4, ipv6, text) with originText, timestamp (local,
// utc), milliseconds and showZone. One PDU, then the read-back decides.
func (r *R) SetLogSettings(p M) (M, error) {
	var vbs []SetVBAlias
	var keys []string
	var wants []any
	add := func(key string, vb SetVBAlias, want any) {
		vbs, keys, wants = append(vbs, vb), append(keys, key), append(wants, want)
	}
	num := func(key string, lo, hi float64) (int, error) {
		n, ok := whole(p[key])
		if !ok || n < lo || n > hi {
			return 0, Fail(key + " must be " + itoa(int(lo)) + " to " + itoa(int(hi)) + ".")
		}
		return int(n), nil
	}
	if is(p, "logging") {
		add("logging", I(logOID("logging"), tvOf(p["logging"])), tvOf(p["logging"]))
	}
	if is(p, "aggregator") {
		add("aggregator", I(logOID("aggregator"), tvOf(p["aggregator"])), tvOf(p["aggregator"]))
	}
	if is(p, "aggregationSec") {
		n, err := num("aggregationSec", 15, 3600)
		if err != nil {
			return nil, err
		}
		add("aggregationSec", G(logOID("aggregationSec"), n), n)
	}
	if is(p, "flashThreshold") {
		n, err := num("flashThreshold", 0, 99)
		if err != nil {
			return nil, err
		}
		add("flashThreshold", I(logOID("flashThreshold"), n), n)
	}
	if is(p, "originText") {
		t := jsTrim(String(p["originText"]))
		if len(t) > 160 {
			return nil, Fail("The originator text is at most 160 characters.")
		}
		add("originText", OCT(logOID("originText"), t), t)
	}
	if is(p, "origin") {
		c := keyOfName(logOrigin, p["origin"])
		if c == 0 {
			return nil, Fail("origin must be none, hostname, ipv4, ipv6 or text.")
		}
		add("origin", I(logOID("origin"), c), c)
	}
	if is(p, "timestamp") {
		c := keyOfName(logTimeMode, p["timestamp"])
		if c == 0 {
			return nil, Fail("timestamp must be local or utc.")
		}
		add("timeMode", I(logOID("timeMode"), c), c)
	}
	if is(p, "milliseconds") {
		add("msec", I(logOID("msec"), tvOf(p["milliseconds"])), tvOf(p["milliseconds"]))
	}
	if is(p, "showZone") {
		add("showZone", I(logOID("showZone"), tvOf(p["showZone"])), tvOf(p["showZone"]))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	var kv []KV
	for _, k := range keys {
		kv = append(kv, KV{k, logOID(k)})
	}
	back, err := r.GetScalars(kv, 0)
	if err != nil {
		return nil, err
	}
	for i, k := range keys {
		want, got := wants[i], back[k]
		if t, isText := want.(string); isText {
			if Text(got) != t {
				return nil, Fail("The switch took the change but the originator text reads " + Text(got) + ".")
			}
			continue
		}
		if got == nil || Number(got) != float64(want.(int)) {
			return nil, Fail("The switch took the change but " + k + " reads " + String(got) + ".")
		}
	}
	return M{"set": p}, nil
}

// SetLogLevels is setLevels: the lowest severity kept in memory (buffer)
// and in the flash file (flash), or 'off'; one PDU, then read back.
func (r *R) SetLogLevels(levels map[string]any) (M, error) {
	type kv struct {
		k string
		v int
	}
	var want []kv
	for _, k := range []string{"buffer", "flash"} {
		x := levels[k]
		if x == nil || x == "" {
			continue
		}
		lv := -1
		if String(x) == "off" {
			lv = 8
		}
		for i, w := range severities {
			if String(x) == w {
				lv = i
			}
		}
		if lv < 0 {
			return nil, Fail("The " + k + " level must be one of off, " + strings.Join(severities, ", ") + ".")
		}
		want = append(want, kv{k, lv})
	}
	if len(want) == 0 {
		return nil, Fail("Nothing to change.")
	}
	var vbs []SetVBAlias
	for _, w := range want {
		vbs = append(vbs, I(logOID(w.k), w.v))
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"buffer", logOID("buffer")}, {"flash", logOID("flash")}}, 0)
	if err != nil {
		return nil, err
	}
	for _, w := range want {
		if back[w.k] == nil || Number(back[w.k]) != float64(w.v) {
			return nil, Fail("The switch took the change but the " + w.k + " level reads back as " + String(Named(severity, back[w.k])) + ".")
		}
	}
	return M{"levels": M{"buffer": Named(severity, back["buffer"]), "flash": Named(severity, back["flash"])}}, nil
}

// ---- switch-clear.js ----

const (
	clearQueues       = V + ".233.1.0"
	clearStormTraffic = V + ".77.14.1.2.1"
	clearStormPort    = V + ".77.14.1.3.1"
	clearPoe          = V + ".108.6.0"
	clearLldp         = V + ".110.1.1.8.0"
	// LLDP Neighbor Information's Delete (rlLldpClearRx, by port list) and
	// CDP Neighbor Information's Clear Table (rlCdpCacheClear).
	clearLldpHeard = V + ".110.1.1.2.0"
	clearCdpHeard  = V + ".137.6.0"
	clearACLDenies = V + ".88.44.0"
	clearMacs      = V + ".54.17.0"
	// rlsFlowStatisticsReset: clear(2) zeroes every port's sFlow counters.
	clearSflow = V + ".147.2.0"
	poeAll     = 0x0FFFFFFF
)

func clearPort(ifx any, allOk bool) (int, error) {
	if (ifx == nil || ifx == 0.0 || ifx == "0") && allOk {
		return 0, nil
	}
	return CheckIfIndex(ifx, false)
}

func EncodePortList(ports []any) ([]byte, error) {
	seen := map[float64]bool{}
	var list []float64
	for _, p := range ports {
		n := Number(p)
		if p == nil {
			n = 0
		}
		if !seen[n] {
			seen[n] = true
			list = append(list, n)
		}
	}
	sortFloats(list)
	for _, p := range list {
		if !isWhole(p) || p < 1 || p > 4096 {
			return nil, Fail("A port must be 1 to 4096.")
		}
	}
	if len(list) == 0 {
		return []byte{}, nil
	}
	buf := make([]byte, int(list[len(list)-1]-1)/8+1)
	for _, p := range list {
		i := int(p) - 1
		buf[i/8] |= 0x80 >> (i % 8)
	}
	return buf, nil
}

func sortFloats(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// ClearCounters is clearCounters: what is queues, storm, poe, lldp, sflow
// (every port), aclDenies (none: also the global counter), or the neighbours LLDP or CDP heard (lldpNeighbors,
// cdpNeighbors); ifIndex one port, or 0 / none for every port (storm and LLDP
// take a list: ports).
func (r *R) ClearCounters(what any, o map[string]any) (M, error) {
	w, _ := what.(string)
	portsOf := func() ([]int, error) {
		list, ok := o["ports"].([]any)
		if o["ports"] == nil {
			list = []any{o["ifIndex"]}
		} else if !ok {
			return nil, Fail("Name the ports to clear.")
		}
		out := []int{}
		for _, x := range list {
			p, err := clearPort(x, false)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		if len(out) == 0 {
			return nil, Fail("Name the ports to clear.")
		}
		return out, nil
	}
	switch w {
	case "queues", "aclDenies":
		p, err := clearPort(o["ifIndex"], true)
		if err != nil {
			return nil, err
		}
		if w == "aclDenies" {
			err = r.clearAclDenies(p)
		} else {
			err = r.SetVarbinds(I(clearQueues, p))
		}
		if err != nil {
			return nil, err
		}
	case "sflow":
		if err := r.SetVarbinds(I(clearSflow, 2)); err != nil {
			return nil, err
		}
	case "poe":
		p, err := clearPort(o["ifIndex"], true)
		if err != nil {
			return nil, err
		}
		if p == 0 {
			p = poeAll
		}
		if err := r.SetVarbinds(I(clearPoe, p)); err != nil {
			return nil, err
		}
	case "storm":
		ports, err := portsOf()
		if err != nil {
			return nil, err
		}
		for _, p := range ports {
			if err := r.SetVarbinds(I(clearStormTraffic, 6), I(clearStormPort, p)); err != nil {
				return nil, err
			}
		}
	case "cdpNeighbors":
		if err := r.SetVarbinds(I(clearCdpHeard, 1)); err != nil {
			return nil, err
		}
	case "lldp", "lldpNeighbors":
		ports, err := portsOf()
		if err != nil {
			return nil, err
		}
		list := make([]any, len(ports))
		for i, p := range ports {
			list[i] = float64(p)
		}
		buf, err := EncodePortList(list)
		if err != nil {
			return nil, err
		}
		oid := clearLldp
		if w == "lldpNeighbors" {
			oid = clearLldpHeard
		}
		if err := r.SetVarbinds(OCT(oid, buf)); err != nil {
			return nil, err
		}
	default:
		return nil, Fail("what must be queues, storm, poe, lldp, lldpNeighbors, cdpNeighbors or aclDenies.")
	}
	return M{"cleared": w}, nil
}

// ClearPortMacs is clearPortMacs.
func (r *R) ClearPortMacs(ifIndex any) (M, error) {
	p, err := clearPort(ifIndex, false)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(clearMacs, p)); err != nil {
		return nil, err
	}
	return M{"cleared": "macs", "ifIndex": p}, nil
}
