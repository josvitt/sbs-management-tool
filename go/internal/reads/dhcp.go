package reads

import (
	"regexp"
)

// switch-dhcp.js readDhcp, and snmp-write.js getOne/getBytes/getInt.

var (
	dhcpD          = V + ".38"
	dhcpRelaySrv   = dhcpD + ".27.1"
	dhcpRelayList  = dhcpD + ".29.1"
	dhcpScalars    = []KV{{"relayEnable", dhcpD + ".25.0"}, {"relayExists", dhcpD + ".26.0"}, {"relayMaxNonIp", dhcpD + ".23.0"}, {"relayNonIp", dhcpD + ".24.0"}, {"serverEnable", dhcpD + ".30.0"}, {"serverExists", dhcpD + ".31.0"}}
	dottedQuadOnly = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)
)

// GetOne is getOne: one OID's varbind, nil when the GET fails or it is an error.
func (r *R) GetOne(oid string) *VB {
	vbs, err := r.GetChunk([]string{oid})
	if err != nil || len(vbs) == 0 || vbs[0].IsErr() {
		return nil
	}
	return &vbs[0]
}

// GetBytes is getBytes: the value when it is bytes, else nil.
func (r *R) GetBytes(oid string) []byte {
	vb := r.GetOne(oid)
	if vb == nil {
		return nil
	}
	b, _ := vb.Value.([]byte)
	return b
}

// GetInt is getInt: Number(value), or null.
func (r *R) GetInt(oid string) any {
	vb := r.GetOne(oid)
	if vb == nil {
		return nil
	}
	return jnum(Number(vb.Value))
}

func vlansOf(lists [][]byte) L {
	out := L{}
	for part, b := range lists {
		if b == nil {
			continue
		}
		for i, x := range b {
			for k := 0; k < 8; k++ {
				if x&(0x80>>k) != 0 {
					if v := part*1024 + i*8 + k + 1; v <= 4094 {
						out = append(out, v)
					}
				}
			}
		}
	}
	return out
}

// ReadDhcp is readDhcp: everything the DHCP panel shows.
func (r *R) ReadDhcp() (any, error) {
	s, err := r.GetScalars(dhcpScalars, 0)
	if err != nil {
		return nil, err
	}
	servers := L{}
	for _, w := range noErr(r.WalkColumns(dhcpRelaySrv, []int{3})) {
		if ip := joinInts(w.Index, "."); dottedQuadOnly.MatchString(ip) {
			servers = append(servers, ip)
		}
	}
	var lists [][]byte
	for c := 3; c <= 6; c++ {
		lists = append(lists, r.GetBytes(dhcpRelayList+"."+itoa(c)+".1"))
	}
	truthOrNil := func(v any) any {
		if v == nil {
			return nil
		}
		return Truth(v)
	}
	return M{
		"relay": M{"enabled": Truth(s["relayEnable"]), "supported": truthOrNil(s["relayExists"]), "maxNonIpVlans": Num(s["relayMaxNonIp"]),
			"nonIpVlans": Num(s["relayNonIp"]), "servers": servers, "vlans": vlansOf(lists)},
		"server": M{"enabled": Truth(s["serverEnable"]), "supported": truthOrNil(s["serverExists"])},
	}, nil
}
