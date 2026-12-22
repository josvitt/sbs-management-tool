package reads

import (
	"net"
	"strconv"
)

// The IPv4 routing pages the switch's own web page has: IPv4 Configuration
// > RIPv2 (Properties, Settings, Statistics, Peer Router Database), Access
// List (Access List Settings, Source IPv4 Address List) and ARP Proxy, and
// General IP Configuration > Policy Based Routing (Route Maps, Route Map
// Binding, Policy Based Routes) and IPDT (IP Device Tracking Mapping and
// Settings). One reader, iprouting, for all of them. RIP is RFC 1724
// RIPv2-MIB with CISCOSB-iprouter (vendor .26.3, .26.7, .26.9); the access
// lists are CISCOSB-ipstdacl (.207); the route maps CISCOSB-routemap (.227);
// their binding CISCOSB-policybasedrouting (.228); IPDT CISCOSB-iptracking
// (.251); ARP proxy CISCOSB-ip rsArpProxy. docs/SWITCH-NOTES.md, "IPv4
// routing pages", says what was proven on which firmware.

const (
	rip2Stat    = "1.3.6.1.2.1.23.2.1"
	rip2Conf    = "1.3.6.1.2.1.23.3.1"
	rip2Peer    = "1.3.6.1.2.1.23.4.1"
	rsRip2Conf  = V + ".26.3.1.1"
	ripDefMet   = V + ".26.3.3.0"  // rlRip2RedistDefaultMetric
	ripClear    = V + ".26.3.5.0"  // rlRip2ClearStatistics
	ripPassive  = V + ".26.3.6.0"  // rlRip2IfConfGlobalPassiveInterface
	ripDefInf   = V + ".26.3.7.0"  // rlRip2GlobalDefInfOriginate
	redistTable = V + ".26.27.1.1" // rlRedistTable (CISCOSB-redist)
	ripEnable   = V + ".26.9.0"    // rsRipEnable
	arpProxyOID = V + ".26.4.3.0"  // rsArpProxy
	arpAgeOID   = V + ".26.4.2.0"  // rsArpInactiveTimeOut, seconds (Unsigned32)
	arpClearOID = V + ".26.4.1.0"  // rsArpDeleteTable
	stdAclTable = V + ".207.1.1"
	stdAclFree  = V + ".207.2.0"
	routeMapTbl = V + ".227.1.1"
	pbrTable    = V + ".228.1.1"
	pbrInfo     = V + ".228.2.1"
	ipdtRoot    = V + ".251"
	ipdtAuto    = ipdtRoot + ".5.1"
	ipdtIf      = ipdtRoot + ".6.1"
	ipdtMap     = ipdtRoot + ".7.1"
	ipdtClear   = ipdtRoot + ".8.1"
	// ipdtMaxHosts is how many IPDT mapping rows a read takes at most.
	ipdtMaxHosts = 500
)

var (
	// RipStates are rsRipEnable's values by the words the page uses.
	RipStates = map[int]string{1: "enable", 2: "disable", 3: "shutdown"}
	// RipDefInf are rlRip2GlobalDefInfOriginate's values.
	ripGlobalDefInf = map[int]string{1: "disabled", 2: "enabled", 3: "passive-only"}
	// ripIfDefInf are rlRip2IfConfDefInfOriginate's values.
	ripIfDefInf = map[int]string{1: "global", 2: "disabled", 3: "enabled", 4: "passive-only"}
	// ripAuth are rip2IfConfAuthType's values.
	ripAuth = map[int]string{1: "none", 2: "text", 3: "md5"}
	// ripFilter are rlRip2IfConfIn/OutFilteringType's values.
	ripFilter = map[int]string{1: "none", 2: "access-list", 3: "prefix-list"}
	// pbrStatus are rlPBRStatus's values; pbrNextHop rlPBRInfoNexthopStatus's.
	pbrStatus  = map[int]string{1: "active", 2: "no IP address", 3: "interface down"}
	pbrNextHop = map[int]string{1: "active", 2: "not reachable", 3: "not direct"}
	// ipdtSources are rlIpTrackingIpMappingSourceApp's values.
	ipdtSources = map[int]string{1: "ARP", 2: "DHCP", 3: "static", 4: "debug"}
)

// ipv4Text is a 4-byte address (an IpAddress or an InetAddress) as text.
func ipv4Text(v any) any {
	b := BytesOf(v)
	if len(b) == 4 {
		return net.IP(b).String()
	}
	if s, ok := v.(string); ok && net.ParseIP(s).To4() != nil {
		return s
	}
	return nil
}

// ipIndex is the four index arcs of an IpAddress row from i, as text.
func ipIndex(ix []int, i int) (string, bool) {
	if i+4 > len(ix) {
		return "", false
	}
	for _, x := range ix[i : i+4] {
		if x < 0 || x > 255 {
			return "", false
		}
	}
	return joinInts(ix[i:i+4], "."), true
}

// ReadIpRouting is the IPv4 routing pages' data.
func (r *R) ReadIpRouting() (any, error) {
	s, err := r.GetScalars([]KV{{"rip", ripEnable}, {"passive", ripPassive}, {"defInf", ripDefInf}, {"defMetric", ripDefMet},
		{"arpProxy", arpProxyOID}, {"ipdt", ipdtRoot + ".1.0"}, {"ipdtCount", ipdtRoot + ".2.0"},
		{"ipdtInterval", ipdtRoot + ".3.0"}, {"ipdtDelay", ipdtRoot + ".4.0"}, {"pbrMax", V + ".29.8.28.9.0"}, {"arpAge", arpAgeOID}}, 0)
	if err != nil {
		return nil, err
	}
	rip, err := r.readRip(s)
	if err != nil {
		return nil, err
	}
	acls, err := r.readStdAcls()
	if err != nil {
		return nil, err
	}
	pbr, err := r.readPbr()
	if err != nil {
		return nil, err
	}
	ipdt, err := r.readIpdt(s)
	if err != nil {
		return nil, err
	}
	pbr["maxRoutes"] = Num(s["pbrMax"])
	return M{"rip": rip, "arpProxy": Named(map[int]string{1: "on", 2: "off"}, s["arpProxy"]) == "on", "arpAgeSec": Num(s["arpAge"]),
		"accessLists": acls, "pbr": pbr, "ipdt": ipdt}, nil
}

func (r *R) readRip(s M) (M, error) {
	conf, err := r.WalkColumns(rip2Conf, []int{3, 5, 6, 7})
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(conf))
	for _, w := range conf {
		keys = append(keys, w.Key)
	}
	ext, err := r.GetRows(rsRip2Conf, []int{2, 3, 4, 5, 6, 7, 8, 9}, keys)
	if err != nil {
		return nil, err
	}
	ex := byKey(ext)
	ifs := L{}
	for _, w := range conf {
		ip, ok := ipIndex(w.Index, 0)
		if !ok {
			continue
		}
		c := colsOr(ex, w.Key)
		ifs = append(ifs, M{"ip": ip,
			"shutdown":     Number(c[4]) == 2,
			"passive":      Number(w.Cols[5]) == 1,
			"send":         Num(w.Cols[5]),
			"receive":      Num(w.Cols[6]),
			"offset":       Num(c[2]),
			"defaultRoute": M{"state": NamedOrNil(ripIfDefInf, c[9]), "metric": Num(w.Cols[7])},
			"auth":         M{"mode": NamedOrNil(ripAuth, w.Cols[3]), "keyChain": Text(c[3])},
			"in":           M{"type": NamedOrNil(ripFilter, c[5]), "list": Text(c[7])},
			"out":          M{"type": NamedOrNil(ripFilter, c[6]), "list": Text(c[8])}})
	}
	stats, err := r.WalkColumns(rip2Stat, []int{2, 3, 4})
	if err != nil {
		return nil, err
	}
	st := L{}
	for _, w := range stats {
		if ip, ok := ipIndex(w.Index, 0); ok {
			st = append(st, M{"ip": ip, "badPackets": Num(w.Cols[2]), "badRoutes": Num(w.Cols[3]), "updates": Num(w.Cols[4])})
		}
	}
	peers, err := r.WalkColumns(rip2Peer, []int{3, 4, 5, 6})
	if err != nil {
		return nil, err
	}
	pl := L{}
	for _, w := range peers {
		if ip, ok := ipIndex(w.Index, 0); ok {
			pl = append(pl, M{"ip": ip, "lastUpdate": Num(w.Cols[3]), "version": Num(w.Cols[4]), "badPackets": Num(w.Cols[5]), "badRoutes": Num(w.Cols[6])})
		}
	}
	redist, err := r.readRedist()
	if err != nil {
		return nil, err
	}
	from := func(proto int) M {
		w, on := redist[proto]
		if !on {
			return M{"on": false, "metric": "default"}
		}
		return M{"on": true, "metric": w.metric}
	}
	return M{"state": NamedOrNil(RipStates, s["rip"]), "advertise": s["passive"] != nil && Number(s["passive"]) == 2,
		"defaultRoute": NamedOrNil(ripGlobalDefInf, s["defInf"]), "defaultMetric": Num(s["defMetric"]),
		"static": from(2), "connected": from(1),
		"interfaces": ifs, "stats": st, "peers": pl}, nil
}

// ripSources are the routes RIP can redistribute, by their protocol number
// in rlRedistTable's index.
var ripSources = []struct {
	key, what string
	proto     int
}{{"static", "static routes", 2}, {"connected", "connected routes", 1}}

type redistRow struct{ key, metric string }

// readRedist is what the switch redistributes into RIP, by the source's
// protocol number: rlRedistTable, indexed by the protocol the routes go to
// (3 is RIP), the one they come from (1 connected, 2 static), two process
// ids, a match type and a route map's name. Column 8 is the metric taken
// from the route (transparent), column 9 the metric to give it, 0 for RIP's
// default metric.
func (r *R) readRedist() (map[int]redistRow, error) {
	rows, err := r.WalkColumns(redistTable, []int{8, 9, 13})
	if err != nil {
		return nil, err
	}
	out := map[int]redistRow{}
	for _, w := range rows {
		if len(w.Index) < 6 || w.Index[0] != 3 || Number(w.Cols[13]) != RowActive {
			continue
		}
		m := "default"
		if Number(w.Cols[8]) == 1 {
			m = "transparent"
		} else if n := Number(w.Cols[9]); n > 0 {
			m = NumStr(n)
		}
		out[w.Index[1]] = redistRow{w.Key, m}
	}
	return out, nil
}

// readStdAcls is the standard IPv4 access lists (rlIpStdAclTable, indexed
// by the list's name, length first, and the rule's number), each with its
// rules in order. IPv6 rules of the same table are left out.
func (r *R) readStdAcls() (L, error) {
	rows, err := r.WalkColumns(stdAclTable, []int{3, 4, 5, 6, 11})
	if err != nil {
		return nil, err
	}
	out := L{}
	byName := map[string]M{}
	for _, w := range rows {
		name, at, ok := lenString(w.Index, 0)
		if !ok || at != len(w.Index)-1 {
			continue
		}
		cls := Number(w.Cols[3])
		if cls == 3 || cls == 4 {
			continue
		}
		list := byName[name]
		if list == nil {
			list = M{"name": name, "rules": L{}}
			byName[name] = list
			out = append(out, list)
		}
		src := "any"
		if cls == 2 {
			if ip := ipv4Text(w.Cols[5]); ip != nil {
				src = ip.(string) + "/" + strconv.Itoa(int(Number(w.Cols[6])))
			}
		}
		action := "deny"
		if Number(w.Cols[11]) == 2 {
			action = "permit"
		}
		list["rules"] = append(list["rules"].(L), M{"index": w.Index[at], "source": src, "action": action})
	}
	return out, nil
}

// readPbr is the route maps' PBR sections, their bindings to interfaces and
// the policy based routes the switch made of them.
func (r *R) readPbr() (M, error) {
	maps, err := r.WalkColumns(routeMapTbl, []int{3, 4, 5, 6, 7})
	if err != nil {
		return nil, err
	}
	ml := L{}
	for _, w := range maps {
		name, at, ok := lenString(w.Index, 0)
		if !ok || at+2 != len(w.Index) {
			continue
		}
		ml = append(ml, M{"name": name, "seq": w.Index[at], "type": NamedOrNil(map[int]string{1: "ipv4", 2: "ipv6"}, w.Cols[3]),
			"acl": Text(w.Cols[4]), "nextHop": ipv4Text(w.Cols[6]), "ifIndex": Num(w.Cols[7])})
	}
	binds, err := r.WalkColumns(pbrTable, []int{3, 4})
	if err != nil {
		return nil, err
	}
	bl := L{}
	for _, w := range binds {
		if len(w.Index) != 2 {
			continue
		}
		bl = append(bl, M{"ifIndex": w.Index[0], "type": NamedOrNil(map[int]string{1: "ipv4", 2: "ipv6"}, w.Index[1]),
			"routeMap": Text(w.Cols[3]), "status": NamedOrNil(pbrStatus, w.Cols[4])})
	}
	info, err := r.WalkColumns(pbrInfo, []int{1, 3, 4, 5})
	if err != nil {
		return nil, err
	}
	il := L{}
	for _, w := range info {
		// type, ifIndex, the route map's name (length first), its section, ...
		if len(w.Index) < 4 {
			continue
		}
		name, at, ok := lenString(w.Index, 2)
		if !ok || at >= len(w.Index) {
			continue
		}
		il = append(il, M{"type": NamedOrNil(map[int]string{1: "ipv4", 2: "ipv6"}, w.Index[0]), "ifIndex": w.Index[1],
			"routeMap": name, "seq": w.Index[at], "acl": Text(w.Cols[1]), "nextHop": ipv4Text(w.Cols[3]),
			"nextHopIfIndex": Num(w.Cols[4]), "nextHopStatus": NamedOrNil(pbrNextHop, w.Cols[5])})
	}
	return M{"routeMaps": ml, "bindings": bl, "routes": il}, nil
}

// readIpdt is IP device tracking: its globals, the auto source, each port's
// and LAG's settings, and the hosts it tracks (at most ipdtMaxHosts).
func (r *R) readIpdt(s M) (M, error) {
	auto, err := r.GetRows(ipdtAuto, []int{2, 3, 4, 5, 6}, []string{"1"})
	if err != nil {
		return nil, err
	}
	var src any
	if len(auto) == 1 && auto[0].Cols[6] != nil {
		src = M{"ip": ipv4Text(auto[0].Cols[3]), "mask": ipv4Text(auto[0].Cols[5])}
	}
	present, err := r.PortsAndLags()
	if err != nil {
		return nil, err
	}
	keys := Keys(present)
	rows, err := r.GetRows(ipdtIf, []int{2, 3, 4, 5, 6, 7, 8}, keys)
	if err != nil {
		return nil, err
	}
	ports := L{}
	for _, w := range rows {
		apps := L{}
		if b := BytesOf(w.Cols[8]); len(b) > 0 && b[0]&0x80 != 0 {
			apps = append(apps, "802.1x")
		}
		ports = append(ports, M{"ifIndex": w.Index[0], "enabled": Number(w.Cols[2]) == 1, "maxHosts": Num(w.Cols[3]),
			"probeCount": Num(w.Cols[4]), "countSet": Number(w.Cols[5]) == 1,
			"probeInterval": Num(w.Cols[6]), "intervalSet": Number(w.Cols[7]) == 1, "apps": apps})
	}
	maps, err := r.WalkColumns(ipdtMap, []int{5, 6, 7, 8})
	if err != nil {
		return nil, err
	}
	hosts := L{}
	for _, w := range maps {
		if len(hosts) >= ipdtMaxHosts {
			break
		}
		// ifIndex, the MAC (6 arcs), the address type, its length, the address.
		ix := w.Index
		if len(ix) < 9 {
			continue
		}
		var ip any
		if ix[7] == 1 && ix[8] == 4 && len(ix) == 13 {
			ip, _ = ipIndex(ix, 9)
		} else if ix[7] == 2 && ix[8] == 16 && len(ix) == 25 {
			ip = net.IP(intsToBytes(ix[9:25])).String()
		}
		hosts = append(hosts, M{"ifIndex": ix[0], "mac": macOfInts(ix[1:7]), "ip": ip, "vlan": Num(w.Cols[5]),
			"probeTimeout": Num(w.Cols[6]), "active": Number(w.Cols[7]) == 1, "source": NamedOrNil(ipdtSources, w.Cols[8])})
	}
	return M{"enabled": Truth(s["ipdt"]), "probeCount": Num(s["ipdtCount"]), "probeInterval": Num(s["ipdtInterval"]),
		"probeDelay": Num(s["ipdtDelay"]), "autoSource": src, "ports": ports, "hosts": hosts, "hostsCapped": len(maps) > ipdtMaxHosts}, nil
}
