package reads

import (
	"encoding/hex"
	"net"
	"strings"
)

// The SNMP > Engine ID page: the local engine ID (CISCOSB-snmp
// rlSnmpEngineID .98.1.3, its state rlSnmpLocalEngineIDState .98.1.9, and
// SNMP-FRAMEWORK-MIB snmpEngineID) and the remote engine IDs
// (rlInet2EngineIdTable .98.1.6, INDEX { InetAddressType, InetAddress }).
// docs/SWITCH-NOTES.md, "Engine ID", says what was proven on which
// firmware.

const (
	engLocal   = V + ".98.1.3.0"
	engState   = V + ".98.1.9.0"
	engSnmp    = "1.3.6.1.6.3.10.2.1.1.0"
	engRemote  = V + ".98.1.6.1"
	engUsmName = "1.3.6.1.6.3.15.1.2.2.1.3"
)

// engineStates are rlSnmpLocalEngineIDState's values, as the GUI's choices.
var engineStates = map[int]string{1: "none", 2: "default", 3: "user"}

// engineAddrOf reads a remote engine row's index: the address type, then
// the address with its length (IPv4 4 bytes, IPv6 16).
func engineAddrOf(ix []int) (string, bool) {
	if len(ix) < 2 || len(ix) != 2+ix[1] {
		return "", false
	}
	b := make([]byte, ix[1])
	for i := range b {
		if ix[2+i] < 0 || ix[2+i] > 255 {
			return "", false
		}
		b[i] = byte(ix[2+i])
	}
	switch {
	case ix[0] == 1 && len(b) == 4:
		return net.IP(b).String(), true
	case ix[0] == 2 && len(b) == 16:
		return net.IP(b).String(), true
	}
	return "", false
}

// ReadSnmpEngine is the Engine ID page's reader: the local engine ID and
// how it is set, the remote engine IDs, and how many SNMPv3 users there
// are (a new local engine ID makes their keys useless).
func (r *R) ReadSnmpEngine() (any, error) {
	s, err := r.GetScalars([]KV{{"local", engLocal}, {"state", engState}, {"engine", engSnmp}}, 0)
	if err != nil {
		return nil, err
	}
	hexOf := func(v any) any {
		if b, ok := Bytes(v); ok {
			return strings.ToUpper(hex.EncodeToString(b))
		}
		return nil
	}
	remote := L{}
	// The whole entry, raw, as the read-out that proved it walked it
	// (a walk from column 3 alone came back empty on .253).
	vbs, _ := r.WalkRaw(engRemote, 600)
	for _, w := range rowsOf(vbs, []string{engRemote + ".3"}, []int{3}) {
		addr, ok := engineAddrOf(w.Index)
		if !ok {
			continue
		}
		remote = append(remote, M{"key": w.Key, "address": addr, "engineId": hexOf(w.Cols[3])})
	}
	users, _ := r.Walk(engUsmName)
	return M{"state": NamedOrNil(engineStates, s["state"]), "localId": hexOf(s["local"]), "engineId": hexOf(s["engine"]),
		"remote": remote, "v3Users": len(users)}, nil
}
