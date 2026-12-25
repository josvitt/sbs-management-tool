package reads

import (
	"encoding/hex"
	"net"
	"strconv"
	"strings"
)

// The CDP pages (Administration > Discovery - CDP:
// Interface Settings, CDP Local Information, CDP Statistics), from
// CISCO-CDP-MIB cdpInterfaceTable and CISCOSB-CDP-MIB rlCdp (vendor .137).
// docs/SWITCH-NOTES.md, "CDP pages", says what was proven on which firmware.

const (
	cdpRl          = V + ".137"
	cdpLogDuplex   = cdpRl + ".3.0"  // rlCdpLogMismatchDuplexEnable, a PortList
	cdpLogVoice    = cdpRl + ".10.0" // rlCdpLogMismatchVoiceVlanEnable
	cdpLogNative   = cdpRl + ".11.0" // rlCdpLogMismatchNativeVlanEnable
	cdpGlobDuplex  = cdpRl + ".13.0"
	cdpGlobVoice   = cdpRl + ".14.0"
	cdpGlobNative  = cdpRl + ".15.0"
	cdpTlv         = cdpRl + ".16.1"
	cdpIfStats     = cdpRl + ".19.1"
	cdpClearAll    = cdpRl + ".5.0"
	cdpClearPort   = cdpRl + ".20.0"
	cdpGlobalRunOn = "1.3.6.1.4.1.9.9.23.1.3.1.0"
)

// cdpLogLists are the three mismatch syslog port lists, by the name the
// page and the routes use.
var cdpLogLists = []KV{{"logVoice", cdpLogVoice}, {"logNative", cdpLogNative}, {"logDuplex", cdpLogDuplex}}

// portBit says whether ifIndex's bit is set in a PortList (bit 1 of byte 0
// is port 1).
func portBit(v any, ifx int) bool {
	b := BytesOf(v)
	i := (ifx - 1) / 8
	return ifx > 0 && i < len(b) && b[i]&(0x80>>((ifx-1)%8)) != 0
}

// ReadCdp is the CDP pages: each port's CDP status, mismatch syslog choices
// and packet counters, and the global mismatch syslog switches.
func (r *R) ReadCdp() (any, error) {
	s, err := r.GetScalars([]KV{{"logVoice", cdpLogVoice}, {"logNative", cdpLogNative}, {"logDuplex", cdpLogDuplex},
		{"globVoice", cdpGlobVoice}, {"globNative", cdpGlobNative}, {"globDuplex", cdpGlobDuplex}, {"run", cdpGlobalRunOn}}, 0)
	if err != nil {
		return nil, err
	}
	// cdpInterfaceTable has a row for each of 416 ifIndexes on a C1300, most
	// of them ports that do not exist.
	ifRows, err := r.perPort(cdpIf, []int{2}, "", "")
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(ifRows))
	for i, w := range ifRows {
		keys[i] = strconv.Itoa(w.Index[0])
	}
	stats, err := r.GetRows(cdpIfStats, []int{2, 3, 4, 5, 6, 7, 8, 9, 10}, keys)
	if err != nil {
		return nil, err
	}
	st := byKey(stats)
	ports := L{}
	for _, w := range ifRows {
		ifx := w.Index[0]
		c := colsOr(st, strconv.Itoa(ifx))
		p := M{"ifIndex": ifx, "enabled": Truth(w.Cols[2])}
		for _, kv := range cdpLogLists {
			p[kv.Name] = portBit(s[kv.Name], ifx)
		}
		if len(c) > 0 {
			p["stats"] = M{"in": M{"v1": Num(c[3]), "v2": Num(c[4]), "total": Num(c[2])},
				"out":         M{"v1": Num(c[6]), "v2": Num(c[7]), "total": Num(c[5])},
				"badChecksum": Num(c[8]), "otherErrors": Num(c[9]), "overMax": Num(c[10])}
		}
		ports = append(ports, p)
	}
	return M{"enabled": Truth(s["run"]), "logGlobal": M{"voice": Truth(s["globVoice"]), "native": Truth(s["globNative"]), "duplex": Truth(s["globDuplex"])},
		"ports": ports}, nil
}

var (
	cdpDeviceIDFormat = map[int]string{1: "serial number", 2: "MAC address", 3: "other"}
	cdpDuplexWords    = map[int]string{1: "unknown", 2: "half", 3: "full"}
	cdpTrustWords     = map[int]string{0: "no extended trust", 1: "extended trust"}
	cdpCapBits        = []string{"Router", "Transparent Bridge", "Source Route Bridge", "Switch", "Host", "IGMP", "Repeater", "VoIP Phone", "Remotely Managed Device", "CVTA", "Two-port MAC Relay"}
)

// cdpCaps is CDP's capability bits (a 4-byte number, bit 0 Router) as words.
func cdpCaps(v any) L {
	b := BytesOf(v)
	n := 0
	for _, x := range b {
		n = n<<8 | int(x)
	}
	out := L{}
	for i, w := range cdpCapBits {
		if n&(1<<i) != 0 {
			out = append(out, w)
		}
	}
	return out
}

// cdpAddr is an InetAddress the TLV table holds (IPv4 or IPv6), or nil.
func cdpAddr(t, v any) any {
	b := BytesOf(v)
	if len(b) == 0 || Number(t) == 0 {
		return nil
	}
	switch {
	case len(b) == 4, len(b) == 16:
		return net.IP(b).String()
	case len(b) == 8 && Number(t) == 3, len(b) == 20 && Number(t) == 4:
		// A zoned address: the address, then a 4-byte zone index.
		return net.IP(b[:len(b)-4]).String()
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

// ReadCdpLocal is what the switch sends by CDP on one port (CDP Local
// Information), read when the page asks for that port.
func (r *R) ReadCdpLocal(ifIndex any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	k := strconv.Itoa(ifx)
	rows, err := r.GetRows(cdpTlv, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 28}, []string{k})
	if err != nil {
		return nil, err
	}
	on := r.Int(cdpIf + ".2." + k)
	out := M{"ifIndex": ifx, "enabled": on != nil && *on == 1}
	if len(rows) == 0 {
		return out, nil
	}
	c := rows[0].Cols
	out["deviceIdType"] = NamedOrNil(cdpDeviceIDFormat, c[2])
	out["deviceId"] = Text(c[3])
	out["sysName"] = Text(c[24])
	out["addresses"] = L{cdpAddr(c[4], c[5]), cdpAddr(c[6], c[7]), cdpAddr(c[8], c[9])}
	out["portId"] = Text(c[10])
	out["capabilities"] = cdpCaps(c[11])
	out["version"] = Text(c[12])
	out["platform"] = Text(c[13])
	out["nativeVlan"] = Num(c[14])
	out["duplex"] = NamedOrNil(cdpDuplexWords, c[15])
	out["applianceId"] = Num(c[16])
	out["applianceVlan"] = Num(c[17])
	out["extendedTrust"] = NamedOrNil(cdpTrustWords, c[18])
	out["cosUntrusted"] = Num(c[19])
	out["power"] = M{"requestId": Num(c[20]), "managementId": Num(c[21]), "availableMw": Num(c[22]), "managementLevel": Num(c[23])}
	out["sparePair"] = M{"supported": portBit(c[28], 1), "detectionRequired": portBit(c[28], 2), "pdDesired": portBit(c[28], 3), "pdOperational": portBit(c[28], 4)}
	return out, nil
}
