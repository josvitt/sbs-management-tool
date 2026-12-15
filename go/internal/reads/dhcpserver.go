package reads

import (
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The DHCP Server pages (IPv4 Configuration > DHCP Server: Properties,
// Network Pools, Excluded Addresses, Static Hosts, DHCP Options, Address
// Binding), Option 82 Settings (DHCP Snooping/Relay) and UDP Relay/IP
// Helper, from CISCOSB-dhcp rsDHCP (vendor .38), CISCOSB-udp rsUdpRelayTable
// (vendor .42.1) and CISCOSB-bridgesecurity rlIpDhcpOpt82 (vendor .112).
// docs/SWITCH-NOTES.md, "DHCP server, option 82 and UDP relay", says what
// was proven on which firmware.

var (
	dsrvEnable   = dhcpD + ".30.0" // rlDhcpSrvEnable
	dsrvExists   = dhcpD + ".31.0" // rlDhcpSrvExists
	dsrvMaxCln   = dhcpD + ".33.0" // rlDhcpSrvMaxNumOfClients
	dsrvIPAddr   = dhcpD + ".45.1" // rlDhcpSrvIpAddrEntry, index the address
	dsrvDynamic  = dhcpD + ".46.1" // rlDhcpSrvDynamicEntry, index the pool name
	dsrvConf     = dhcpD + ".47.1" // rlDhcpSrvConfParamsEntry, index its name
	dsrvOption   = dhcpD + ".57.1" // rlDhcpSrvOptionParamsEntry, index name, code
	udpRelay     = V + ".42.1.1"   // rsUdpRelayEntry, index port, source, destination
	o82Insertion = V + ".112.1.8.0"
	o82Sub       = V + ".112.5.2.1" // rlIpDhcpOpt82SuboptionConfigEntry, row 1
)

// dsrvInfinite is the lease time the MIB gives an infinite lease; relayAll
// is the source interface of a UDP relay from every interface.
const (
	dsrvInfinite = 0xFFFFFFFF
	relayAll     = "255.255.255.255"
)

// looseRows is a table's rows: the row keys by GETNEXT along keyCol, then
// the columns by GET. The DHCP server tables do not answer GETNEXT in OID
// order on 4.1.9.92 (a pool made by configuration lines came after a longer
// excluded range's name), and a walk stops at the first answer that does
// not move forward. Here an answer that goes back is kept; the walk stops
// at one already seen, at the end of the column, or after 600 rows.
func (r *R) looseRows(table string, keyCol int, cols []int) []Row {
	base := table + "." + strconv.Itoa(keyCol)
	seen := map[string]bool{}
	var keys []string
	cur := base
	for len(keys) < 600 {
		vbs, err := r.S.GetNext([]string{cur})
		if err != nil || len(vbs) == 0 || vbs[0].Type == snmpx.EndOfMibView || !strings.HasPrefix(vbs[0].OID, base+".") || seen[vbs[0].OID] {
			break
		}
		seen[vbs[0].OID] = true
		keys = append(keys, strings.TrimPrefix(vbs[0].OID, base+"."))
		cur = vbs[0].OID
	}
	if len(keys) == 0 {
		return nil
	}
	rows, _ := r.GetRows(table, cols, keys)
	sort.SliceStable(rows, func(i, j int) bool { return IndexCmp(rows[i].Index, rows[j].Index) < 0 })
	return rows
}

// rangeNameRe is the name the switch gives an excluded range's row.
var rangeNameRe = regexp.MustCompile(`^(\d+\.\d+\.\d+\.\d+)-(\d+\.\d+\.\d+\.\d+)$`)

// excludedOf says whether a dynamic row is an excluded range (lease 0, or a
// row named "first-last") and gives its first and last address.
func excludedOf(w Row) (string, string, bool) {
	from, to := ipText(w.Cols[2]), ipText(w.Cols[3])
	m := rangeNameRe.FindStringSubmatch(dsrvIndexName(w.Index))
	if w.Cols[5] != nil && Number(w.Cols[5]) == 0 || m != nil && (w.Cols[5] == nil || from == "" || from == m[1]) {
		if from == "" && m != nil {
			from, to = m[1], m[2]
		}
		return from, to, true
	}
	return "", "", false
}

var (
	dsrvNodeTypes  = map[int]string{1: "broadcast", 2: "peer-to-peer", 4: "mixed", 8: "hybrid"}
	dsrvOptTypes   = map[int]string{1: "boolean", 2: "integer", 3: "ascii", 4: "ip", 5: "hex", 6: "ip-list"}
	dsrvMechanisms = map[int]string{1: "static", 2: "automatic", 3: "dynamic"}
	dsrvStates     = map[int]string{1: "pre-allocated", 2: "valid", 3: "expired", 4: "declined"}
	o82TokenFormat = map[int]string{1: "hex", 2: "ascii"}
	// dsrvCodeTypes is the one type the switch takes for an option code
	// (rlDhcpSrvAuxOptionTable on 4.1.9.92, the same on every switch of the
	// firmware, so it is not read each time): option 150 must be an IP
	// address list. A code not here takes any type.
	dsrvCodeTypes = map[int]int{2: 2, 5: 6, 7: 6, 8: 6, 9: 6, 10: 6, 11: 6, 13: 2, 14: 3, 16: 4, 17: 3, 18: 3, 19: 1, 20: 1, 22: 2, 23: 2, 24: 2, 25: 2, 26: 2, 27: 1, 28: 4, 29: 1, 30: 1, 31: 1, 32: 4, 33: 6, 34: 1, 35: 2, 36: 1, 37: 2, 38: 2, 39: 1, 40: 3, 41: 6, 42: 6, 43: 3, 45: 6, 48: 6, 49: 6, 64: 3, 65: 6, 68: 6, 69: 6, 70: 6, 71: 6, 72: 6, 73: 6, 74: 6, 75: 6, 76: 6, 128: 4, 129: 4, 130: 3, 131: 4, 132: 2, 133: 2, 134: 2, 135: 4, 136: 4, 150: 6, 209: 3, 210: 3, 211: 2}
)

// codeTypesOut is dsrvCodeTypes for the page: code -> type name.
func codeTypesOut() M {
	out := M{}
	for c, t := range dsrvCodeTypes {
		out[strconv.Itoa(c)] = dsrvOptTypes[t]
	}
	return out
}

// dsrvName is a DisplayString index as text: length first, then the
// bytes (the switch's string indexes), or the bytes alone (IMPLIED).
func dsrvIndexName(ix []int) string {
	if len(ix) > 0 && ix[0] == len(ix)-1 {
		ix = ix[1:]
	}
	b := make([]byte, len(ix))
	for i, x := range ix {
		b[i] = byte(x)
	}
	return string(b)
}

// ipList is a DisplayString of addresses with ';' (or ',') between them.
func ipList(v any) L {
	out := L{}
	for _, f := range strings.FieldsFunc(Text(v), func(c rune) bool { return c == ';' || c == ',' || c == ' ' }) {
		out = append(out, f)
	}
	return out
}

func ipText(v any) string {
	s, _ := ipOf(v).(string)
	if s == "0.0.0.0" {
		return ""
	}
	return s
}

// confParams are the options a pool or host hands out (rlDhcpSrvConfParams).
func confParams(c map[int]any) M {
	if c == nil {
		return M{}
	}
	return M{"routers": ipList(c[5]), "autoRouter": Truth(c[15]), "timeServers": ipList(c[6]), "dns": ipList(c[7]), "domain": Text(c[8]),
		"netbios": ipList(c[9]), "nodeType": NamedOrNil(dsrvNodeTypes, c[10]), "nextServer": ipText(c[2]), "nextServerName": Text(c[3]), "bootfile": Text(c[4])}
}

// leaseSeconds is a lease time for the page: null for infinite.
func leaseSeconds(v any) any {
	if v == nil || Number(v) == dsrvInfinite {
		return nil
	}
	return Num(v)
}

// ReadDhcpServer is the DHCP Server pages, Option 82 Settings and UDP
// Relay/IP Helper.
func (r *R) ReadDhcpServer() (any, error) {
	s, err := r.GetScalars([]KV{{"enable", dsrvEnable}, {"exists", dsrvExists}, {"maxClients", dsrvMaxCln}, {"o82", o82Insertion},
		{"o82Fmt", o82Sub + ".6.1"}, {"o82Circuit", o82Sub + ".3.1"}, {"o82Remote", o82Sub + ".5.1"}, {"o82CircuitLen", o82Sub + ".2.1"}, {"o82RemoteLen", o82Sub + ".4.1"}}, 0)
	if err != nil {
		return nil, err
	}
	conf := map[string]map[int]any{}
	for _, w := range r.looseRows(dsrvConf, 14, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 15}) {
		conf[dsrvIndexName(w.Index)] = w.Cols
	}
	pools, excluded := L{}, L{}
	for _, w := range r.looseRows(dsrvDynamic, 10, []int{2, 3, 4, 5, 9, 13}) {
		name := dsrvIndexName(w.Index)
		if from, to, ok := excludedOf(w); ok {
			excluded = append(excluded, M{"start": from, "end": to})
			continue
		}
		from, to := ipText(w.Cols[2]), ipText(w.Cols[3])
		cp := Text(w.Cols[9])
		if cp == "" {
			cp = name
		}
		p := M{"name": name, "start": from, "end": to, "mask": ipText(w.Cols[4]), "lease": leaseSeconds(w.Cols[5]), "leased": Num(w.Cols[13])}
		p["options"] = confParams(conf[cp])
		pools = append(pools, p)
	}
	hosts, bindings := L{}, L{}
	for _, w := range r.looseRows(dsrvIPAddr, 10, []int{2, 3, 4, 5, 6, 7, 8, 9, 11, 12}) {
		ip := joinInts(w.Index, ".")
		idType := "client-id"
		if Number(w.Cols[4]) == 1 {
			idType = "mac"
		}
		id := strings.ToLower(hex.EncodeToString(BytesOf(w.Cols[3])))
		mech := NamedOrNil(dsrvMechanisms, w.Cols[6])
		if mech == "static" {
			cp := Text(w.Cols[9])
			if cp == "" {
				cp = Text(w.Cols[8])
			}
			hosts = append(hosts, M{"ip": ip, "name": Text(w.Cols[8]), "mask": ipText(w.Cols[2]), "idType": idType, "id": id, "clientName": Text(w.Cols[5]),
				"options": confParams(conf[cp])})
		}
		bindings = append(bindings, M{"ip": ip, "idType": idType, "id": id, "type": mech, "state": NamedOrNil(dsrvStates, w.Cols[12]),
			"lease": leaseSeconds(w.Cols[11]), "age": Num(w.Cols[7])})
	}
	options := L{}
	for _, w := range r.looseRows(dsrvOption, 6, []int{3, 4, 5}) {
		if len(w.Index) < 2 {
			continue
		}
		options = append(options, M{"pool": dsrvIndexName(w.Index[:len(w.Index)-1]), "code": float64(w.Index[len(w.Index)-1]), "type": NamedOrNil(dsrvOptTypes, w.Cols[3]),
			"value": Text(w.Cols[4]), "description": Text(w.Cols[5])})
	}
	relays := L{}
	for _, w := range r.looseRows(udpRelay, 4, []int{4}) {
		if len(w.Index) != 9 {
			continue
		}
		relays = append(relays, M{"port": float64(w.Index[0]), "source": joinInts(w.Index[1:5], "."), "destination": joinInts(w.Index[5:9], ".")})
	}
	var o82 any
	if s["o82"] != nil {
		o82 = M{"insertion": Truth(s["o82"]), "tokenFormat": NamedOrNil(o82TokenFormat, s["o82Fmt"]), "circuitId": Text(s["o82Circuit"]),
			"remoteId": Text(s["o82Remote"]), "circuitIdLength": Num(s["o82CircuitLen"]), "remoteIdLength": Num(s["o82RemoteLen"])}
	}
	supported := any(nil)
	if s["exists"] != nil {
		supported = Truth(s["exists"])
	}
	return M{"server": M{"enabled": Truth(s["enable"]), "supported": supported, "maxClients": Num(s["maxClients"])},
		"pools": pools, "excluded": excluded, "hosts": hosts, "options": options, "bindings": bindings, "relays": relays, "option82": o82, "codeTypes": codeTypesOut()}, nil
}
