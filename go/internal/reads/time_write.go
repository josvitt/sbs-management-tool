package reads

import (
	"strconv"
	"strings"
)

// The Time Settings writes beyond the time zone, summer time and the server
// list (system_write.go): the clock source, the clock from the browser, the
// time zone from DHCP, unicast polling and its interval, the broadcast and
// anycast clients, SNTP authentication and its keys, each server's polling
// and key, and the default servers put back.

// TimeSetting is one on/off or number setting of the Time Settings pages:
// its system scalar, and what a value means to it.
type timeSetting struct {
	scalar string
	label  string
}

var timeSettings = map[string]timeSetting{
	"source":    {"method", "the clock source"},
	"pcClock":   {"pcClock", "setting the clock from the browser"},
	"dhcpZone":  {"dhcpZone", "the time zone from DHCP"},
	"poll":      {"sntpPoll", "unicast polling"},
	"auth":      {"sntpAuth", "SNTP authentication"},
	"broadcast": {"sntpBroadcast", "the broadcast client"},
	"anycast":   {"sntpAnycast", "the anycast client"},
	"interval":  {"sntpPollInterval", "the poll interval"},
}

// clientModeValue is rlSntp{Broadcast,Anycast}AdminState for IPv4 and IPv6
// on or off: enabled(1) is both, disabled(2) neither.
func clientModeValue(v4, v6 bool) int {
	switch {
	case v4 && v6:
		return 1
	case v4:
		return 3
	case v6:
		return 4
	}
	return 2
}

// SetTimeSetting is one setting of b["setting"]: source (true is SNTP,
// false the switch's own clock), pcClock, dhcpZone, poll and auth (on or
// off in b["on"]), broadcast and anycast (b["ipv4"], b["ipv6"]), and
// interval (seconds in b["value"], 60 to 86400).
func (r *R) SetTimeSetting(b map[string]any) (M, error) {
	name, _ := b["setting"].(string)
	ts, ok := timeSettings[name]
	if !ok {
		return nil, Fail("setting must be source, pcClock, dhcpZone, poll, auth, broadcast, anycast or interval.")
	}
	oid := sysOID(ts.scalar)
	var v int
	out := M{"setting": name}
	switch name {
	case "source":
		on := Truthy(b["on"])
		v = 1 // none: the switch's own clock
		if on {
			v = 2 // sntp
		}
		out["on"] = on
	case "broadcast", "anycast":
		v4, v6 := Truthy(b["ipv4"]), Truthy(b["ipv6"])
		v = clientModeValue(v4, v6)
		out["ipv4"], out["ipv6"] = v4, v6
	case "interval":
		n := Number(b["value"])
		if !isWhole(n) || n < 60 || n > 86400 {
			return nil, Fail("The poll interval must be a whole number of seconds, 60 to 86400.")
		}
		v = int(n)
		out["value"] = v
	default:
		on := Truthy(b["on"])
		v = 2
		if on {
			v = 1
		}
		out["on"] = on
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{I(oid, v)}}}},
		func() (bool, error) { return IntIs(r.Int(oid), float64(v)), nil }, nil, false)
	if err != nil {
		return nil, Fail("The switch did not change " + ts.label + ". " + err.Error())
	}
	for k, x := range t.M() {
		out[k] = x
	}
	return out, nil
}

// ---- each server's polling and key ----

func (r *R) checkKnownServer(address any) (string, error) {
	a := jsTrim(strOr(address))
	if a == "" {
		return "", Fail("Enter a time server address or host name.")
	}
	if r.Int(sntpOID(10, a)) == nil {
		return "", Fail(a + " is not a time server on this switch.")
	}
	return a, nil
}

// checkKeyID is a key number, 1 to 4294967295 (0 too when zero is allowed,
// meaning no key).
func checkKeyID(v any, zero bool) (int, error) {
	n := Number(v)
	if v == nil || !isWhole(n) || n < 0 || n > 4294967295 || (n == 0 && !zero) {
		if zero {
			return 0, Fail("The key number must be 0 (no key) or 1 to 4294967295.")
		}
		return 0, Fail("The key number must be 1 to 4294967295.")
	}
	return int(n), nil
}

// SetSntpServer changes one server: b["polled"] (whether the switch asks
// it) and b["keyId"] (the key it signs with, 0 for none), either or both.
func (r *R) SetSntpServer(b map[string]any) (M, error) {
	a, err := r.checkKnownServer(b["address"])
	if err != nil {
		return nil, err
	}
	var vbs []SetVBAlias
	out := M{"server": a}
	if p, ok := b["polled"]; ok && p != nil {
		v := 2
		if Truthy(p) {
			v = 1
		}
		vbs = append(vbs, I(sntpOID(3, a), v))
		out["polled"] = v == 1
	}
	key := -1
	if k, ok := b["keyId"]; ok {
		if key, err = checkKeyID(k, true); err != nil {
			return nil, err
		}
		vbs = append(vbs, G(sntpOID(9, a), key))
		out["keyId"] = key
	}
	if len(vbs) == 0 {
		return nil, Fail("Say whether the switch polls the server, or which key it uses.")
	}
	readsBack := func() (bool, error) {
		for _, vb := range vbs {
			if !IntIs(r.Int(vb.OID), float64(vb.Value.(int64))) {
				return false, nil
			}
		}
		return true, nil
	}
	forms := []Form{{"one SET", [][]SetVBAlias{vbs}}}
	if key >= 0 {
		// A row that refuses a change while active: out of service, the
		// change, active again.
		forms = append(forms, Form{"notInService, the change, active", [][]SetVBAlias{
			{I(sntpOID(10, a), RowNotInService)}, vbs, {I(sntpOID(10, a), RowActive)}}})
	}
	t, err := r.TryForms(forms, readsBack, func() {
		if IntIs(r.Int(sntpOID(10, a)), RowNotInService) {
			_ = r.SetVarbinds(I(sntpOID(10, a), RowActive))
		}
	}, false)
	if err != nil {
		return nil, Fail("The switch did not change " + a + ". " + err.Error())
	}
	for k, x := range t.M() {
		out[k] = x
	}
	return out, nil
}

// RestoreSntpServers is rlSntpRestoreDefaultServers: every server made by
// hand removed and the switch's default servers made again.
func (r *R) RestoreSntpServers() (M, error) {
	if err := r.SetVarbinds(I(sntp+".19.0", 1)); err != nil {
		return nil, Fail("The switch did not put its default time servers back. " + err.Error())
	}
	servers, err := r.readServers()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range servers {
		names = append(names, String(s.(M)["address"]))
	}
	return M{"servers": strs(names)}, nil
}

// ---- authentication keys ----

func keyOID(col, id int) string { return sntpKeys + "." + strconv.Itoa(col) + "." + strconv.Itoa(id) }

var keyAlgorithmValue = map[string]int{"md5": 1, "sha1": 2, "sha2-256": 3, "hmac-sha2-256": 4}

// AddSntpKey makes an authentication key: b["id"], b["key"] (1 to 32
// printable characters, never read back), b["algorithm"] (md5 unless
// given) and b["trusted"].
func (r *R) AddSntpKey(b map[string]any) (M, error) {
	id, err := checkKeyID(b["id"], false)
	if err != nil {
		return nil, err
	}
	key, _ := b["key"].(string)
	if len(key) < 1 || len(key) > 32 {
		return nil, Fail("The key must be 1 to 32 characters.")
	}
	for _, c := range key {
		if c < 0x21 || c > 0x7e {
			return nil, Fail("The key must be letters, digits and symbols, without spaces.")
		}
	}
	alg := "md5"
	if a, ok := b["algorithm"].(string); ok && a != "" {
		alg = a
	}
	algV, ok := keyAlgorithmValue[alg]
	if !ok {
		return nil, Fail("The algorithm must be md5, sha1, sha2-256 or hmac-sha2-256.")
	}
	trusted := Truthy(b["trusted"])
	state := 2
	if trusted {
		state = 1
	}
	if r.Int(keyOID(4, id)) != nil {
		return nil, Fail("Key " + strconv.Itoa(id) + " is already on the switch.")
	}
	t, err := r.TryForms([]Form{
		{"key, state, algorithm and createAndGo", [][]SetVBAlias{{OCT(keyOID(2, id), key), I(keyOID(3, id), state), I(keyOID(5, id), algV), I(keyOID(4, id), RowCreateAndGo)}}},
		{"key and createAndGo, then state and algorithm", [][]SetVBAlias{{OCT(keyOID(2, id), key), I(keyOID(4, id), RowCreateAndGo)}, {I(keyOID(3, id), state)}, {I(keyOID(5, id), algV)}}},
	}, func() (bool, error) {
		return IntIs(r.Int(keyOID(4, id)), RowActive) && IntIs(r.Int(keyOID(3, id)), float64(state)) && IntIs(r.Int(keyOID(5, id)), float64(algV)), nil
	}, func() {
		if r.Int(keyOID(4, id)) != nil {
			_ = r.SetVarbinds(I(keyOID(4, id), RowDestroy))
		}
	}, false)
	if err != nil {
		return nil, Fail("The switch did not add key " + strconv.Itoa(id) + ". " + err.Error())
	}
	out := t.M()
	out["id"], out["algorithm"], out["trusted"] = id, alg, trusted
	return out, nil
}

// SetSntpKeyTrusted trusts a key, or stops trusting it.
func (r *R) SetSntpKeyTrusted(idV any, trusted bool) (M, error) {
	id, err := checkKeyID(idV, false)
	if err != nil {
		return nil, err
	}
	if r.Int(keyOID(4, id)) == nil {
		return nil, Fail("Key " + strconv.Itoa(id) + " is not on the switch.")
	}
	state := 2
	if trusted {
		state = 1
	}
	if err := r.SetVarbinds(I(keyOID(3, id), state)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(keyOID(3, id)), float64(state)) {
		return nil, Fail("The switch did not change key " + strconv.Itoa(id) + ".")
	}
	return M{"id": id, "trusted": trusted}, nil
}

// DeleteSntpKey removes a key. A server still signing with it is refused
// first, so no server is left naming a key that is gone.
func (r *R) DeleteSntpKey(idV any) (M, error) {
	id, err := checkKeyID(idV, false)
	if err != nil {
		return nil, err
	}
	if r.Int(keyOID(4, id)) == nil {
		return nil, Fail("Key " + strconv.Itoa(id) + " is not on the switch.")
	}
	servers, err := r.readServers()
	if err != nil {
		return nil, err
	}
	var using []string
	for _, s := range servers {
		if Number(s.(M)["keyId"]) == float64(id) {
			using = append(using, String(s.(M)["address"]))
		}
	}
	if len(using) > 0 {
		return nil, Fail("Key " + strconv.Itoa(id) + " cannot be removed while " + strings.Join(using, ", ") + " uses it.")
	}
	if err := r.SetVarbinds(I(keyOID(4, id), RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(keyOID(4, id)) != nil {
		return nil, Fail("The switch still lists key " + strconv.Itoa(id) + " after removing it.")
	}
	return M{"removed": id}, nil
}
