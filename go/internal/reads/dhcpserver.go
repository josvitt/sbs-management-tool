package reads

import (
	"encoding/hex"
	"strings"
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

// dsrvInfinite is the lease time the MIB gives an infinite lease.
const dsrvInfinite = 0xFFFFFFFF

var (
	dsrvNodeTypes  = map[int]string{1: "broadcast", 2: "peer-to-peer", 4: "mixed", 8: "hybrid"}
	dsrvOptTypes   = map[int]string{1: "boolean", 2: "integer", 3: "ascii", 4: "ip", 5: "hex", 6: "ip-list"}
	dsrvMechanisms = map[int]string{1: "static", 2: "automatic", 3: "dynamic"}
	dsrvStates     = map[int]string{1: "pre-allocated", 2: "valid", 3: "expired", 4: "declined"}
	o82TokenFormat = map[int]string{1: "hex", 2: "ascii"}
)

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
	for _, w := range noErr(r.WalkColumns(dsrvConf, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 15})) {
		conf[dsrvIndexName(w.Index)] = w.Cols
	}
	pools, excluded := L{}, L{}
	for _, w := range noErr(r.WalkColumns(dsrvDynamic, []int{2, 3, 4, 5, 9, 13})) {
		name := dsrvIndexName(w.Index)
		from, to := ipText(w.Cols[2]), ipText(w.Cols[3])
		if w.Cols[5] != nil && Number(w.Cols[5]) == 0 {
			excluded = append(excluded, M{"key": name, "start": from, "end": to})
			continue
		}
		cp := Text(w.Cols[9])
		if cp == "" {
			cp = name
		}
		p := M{"name": name, "start": from, "end": to, "mask": ipText(w.Cols[4]), "lease": leaseSeconds(w.Cols[5]), "leased": Num(w.Cols[13])}
		p["options"] = confParams(conf[cp])
		pools = append(pools, p)
	}
	hosts, bindings := L{}, L{}
	for _, w := range noErr(r.WalkColumns(dsrvIPAddr, []int{2, 3, 4, 5, 6, 7, 8, 9, 11, 12})) {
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
	for _, w := range noErr(r.WalkColumns(dsrvOption, []int{3, 4, 5})) {
		if len(w.Index) < 2 {
			continue
		}
		options = append(options, M{"pool": dsrvIndexName(w.Index[:len(w.Index)-1]), "code": w.Index[len(w.Index)-1], "type": NamedOrNil(dsrvOptTypes, w.Cols[3]),
			"value": Text(w.Cols[4]), "description": Text(w.Cols[5])})
	}
	relays := L{}
	for _, w := range noErr(r.WalkColumns(udpRelay, []int{4})) {
		if len(w.Index) != 9 {
			continue
		}
		relays = append(relays, M{"port": w.Index[0], "source": joinInts(w.Index[1:5], "."), "destination": joinInts(w.Index[5:9], ".")})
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
		"pools": pools, "excluded": excluded, "hosts": hosts, "options": options, "bindings": bindings, "relays": relays, "option82": o82}, nil
}
