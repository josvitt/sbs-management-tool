package reads

import (
	"encoding/hex"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// The Engine ID page's writes. The local engine ID is rlSnmpEngineID: five
// zero bytes ask for the switch's own (made from its MAC address), any
// other 5 to 32 bytes set it. The remote engine IDs are rows of
// rlInet2EngineIdTable, made by createAndGo with the ID in one PDU.

var engineHexRE = regexp.MustCompile(`^[0-9a-fA-F]*$`)

// engineIDOf checks an engine ID typed as hexadecimal: 10 to 64
// characters (5 to 32 bytes), not all zeros and not all ff, as the MIB says.
func engineIDOf(v any) ([]byte, error) {
	s := strings.ReplaceAll(strings.ReplaceAll(jsTrim(strOr(v)), ":", ""), " ", "")
	if s == "" {
		return nil, Fail("Enter the engine ID: 10 to 64 hexadecimal characters.")
	}
	if !engineHexRE.MatchString(s) || len(s)%2 != 0 || len(s) < 10 || len(s) > 64 {
		return nil, Fail("The engine ID must be 10 to 64 hexadecimal characters (0-9, A-F), an even number of them.")
	}
	b, _ := hex.DecodeString(s)
	if strings.Trim(s, "0") == "" || strings.TrimLeft(s, "0") == "1" || strings.Trim(strings.ToLower(s), "f") == "" {
		return nil, Fail("The engine ID cannot be all zeros, 0000000001 (none) or all F.")
	}
	return b, nil
}

func (r *R) engineNow() (state any, local string) {
	s, err := r.GetScalars([]KV{{"local", engLocal}, {"state", engState}}, 0)
	if err != nil {
		return nil, ""
	}
	if b, ok := Bytes(s["local"]); ok {
		local = strings.ToUpper(hex.EncodeToString(b))
	}
	return NamedOrNil(engineStates, s["state"]), local
}

// SetLocalEngineID is the Local Engine ID: 'default' (the switch's own),
// 'none' (00 00 00 00 01, what the switch reads with none) or 'user' with
// an ID; the state read back decides. The
// app refuses outright when it reaches the switch over SNMPv3 itself: a
// new engine ID would make its own user's keys useless.
func (r *R) SetLocalEngineID(mode, id any, overV3 bool) (M, error) {
	if overV3 {
		return nil, Fail("The app reaches this switch over SNMPv3, and a new engine ID would cut it off. Change the engine ID on the switch's own web page.")
	}
	var want []byte
	switch mode {
	case "default":
		want = make([]byte, 5)
	case "user":
		b, err := engineIDOf(id)
		if err != nil {
			return nil, err
		}
		want = b
	case "none":
		// What the switch reads with no local engine ID (an empty ID is
		// refused as the wrong length).
		want = []byte{0, 0, 0, 0, 1}
	default:
		return nil, Fail("mode must be default, none or user.")
	}
	wantHex := strings.ToUpper(hex.EncodeToString(want))
	t, err := r.TryForms([]Form{{"rlSnmpEngineID", [][]SetVBAlias{{OCT(engLocal, want)}}}}, func() (bool, error) {
		state, local := r.engineNow()
		switch mode {
		case "default":
			return state == "default", nil
		case "none":
			return state == "none", nil
		}
		return state == "user" && local == wantHex, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["state"], out["localId"] = r.engineNow()
	return out, nil
}

// engineIndex is a remote engine row's index for an IPv4 or IPv6 address.
func engineIndex(addrIn any) (string, string, error) {
	a := jsTrim(strOr(addrIn))
	ip := net.ParseIP(a)
	if ip == nil {
		return "", "", Fail("Enter the server's IPv4 or IPv6 address.")
	}
	typ, b := 2, []byte(ip.To16())
	if v4 := ip.To4(); v4 != nil {
		typ, b = 1, []byte(v4)
	} else if ip.IsLinkLocalUnicast() {
		return "", "", Fail("A link local IPv6 address is not taken here; use a global one.")
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLoopback() {
		return "", "", Fail("Enter a server's unicast address.")
	}
	parts := []string{strconv.Itoa(typ), strconv.Itoa(len(b))}
	for _, x := range b {
		parts = append(parts, strconv.Itoa(int(x)))
	}
	return strings.Join(parts, "."), ip.String(), nil
}

func (r *R) remoteEngineAt(key string) any {
	if key == "" {
		return nil
	}
	v, err := r.GetScalars([]KV{{"id", engRemote + ".3." + key}}, 0)
	if err != nil || v["id"] == nil {
		return nil
	}
	if b, ok := Bytes(v["id"]); ok {
		return strings.ToUpper(hex.EncodeToString(b))
	}
	return nil
}

// AddRemoteEngine adds a Remote Engine ID Table row: a server's address
// and its engine ID.
func (r *R) AddRemoteEngine(b map[string]any) (M, error) {
	ix, addr, err := engineIndex(b["address"])
	if err != nil {
		return nil, err
	}
	id, err := engineIDOf(b["engineId"])
	if err != nil {
		return nil, err
	}
	if r.remoteEngineAt(ix) != nil {
		return nil, Fail("That server already has an engine ID; edit its row.")
	}
	want := strings.ToUpper(hex.EncodeToString(id))
	t, err := r.TryForms([]Form{{"ID and createAndGo", [][]SetVBAlias{{OCT(engRemote+".3."+ix, id), I(engRemote+".4."+ix, RowCreateAndGo)}}}},
		func() (bool, error) { return r.remoteEngineAt(ix) == want, nil },
		func() {
			if r.remoteEngineAt(ix) != nil {
				_ = r.SetVarbinds(I(engRemote+".4."+ix, RowDestroy))
			}
		}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["address"], out["engineId"] = ix, addr, want
	return out, nil
}

// SetRemoteEngine changes a remote server's engine ID (the GUI's Edit).
func (r *R) SetRemoteEngine(b map[string]any) (M, error) {
	key := jsTrim(strOr(b["key"]))
	was := r.remoteEngineAt(key)
	if was == nil {
		return nil, Fail("There is no such remote engine ID row.")
	}
	id, err := engineIDOf(b["engineId"])
	if err != nil {
		return nil, err
	}
	want := strings.ToUpper(hex.EncodeToString(id))
	if was == want {
		return M{"key": key, "engineId": want, "ok": true, "via": "unchanged", "refused": L{}}, nil
	}
	oldID, _ := hex.DecodeString(was.(string))
	// .253 refuses a new ID on an existing row ("SNMP IP to engine id
	// mapping already exists", 15 Dec 2026): the row is made again. If the
	// new row is refused, the old one is put back.
	t, err := r.TryForms([]Form{{"destroy, then ID and createAndGo", [][]SetVBAlias{
		{I(engRemote+".4."+key, RowDestroy)},
		{OCT(engRemote+".3."+key, id), I(engRemote+".4."+key, RowCreateAndGo)}}}},
		func() (bool, error) { return r.remoteEngineAt(key) == want, nil },
		func() {
			if r.remoteEngineAt(key) == nil {
				_ = r.SetVarbinds(OCT(engRemote+".3."+key, oldID), I(engRemote+".4."+key, RowCreateAndGo))
			}
		}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["engineId"] = key, want
	return out, nil
}

// DeleteRemoteEngine removes a remote engine ID row.
func (r *R) DeleteRemoteEngine(b map[string]any) (M, error) {
	key := jsTrim(strOr(b["key"]))
	if r.remoteEngineAt(key) == nil {
		return nil, Fail("There is no such remote engine ID row.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(engRemote+".4."+key, RowDestroy)}}}},
		func() (bool, error) { return r.remoteEngineAt(key) == nil, nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["deleted"] = key, true
	return out, nil
}
