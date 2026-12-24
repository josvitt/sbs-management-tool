package reads

import (
	"bytes"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The advanced Security pages' writes (advsec.go). Every change is read
// back before it counts. A key or a password is written, never read: its
// read-back is the MD5 digest the switch keeps for it changing (or the row
// existing), and no answer ever carries it.

// secInetIdx is an address as an InetAddressType and length-prefixed
// InetAddress index: "1.4.a.b.c.d" for IPv4, "2.16...." for IPv6, and
// "16.n...." for a host name when names are allowed.
func secInetIdx(v any, names bool) (string, string, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	if ip := net.ParseIP(s); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return "1.4." + joinInts(bytesToInts(v4), "."), v4.String(), nil
		}
		return "2.16." + joinInts(bytesToInts(ip.To16()), "."), ip.String(), nil
	}
	if names && hostNameRe.MatchString(s) {
		return "16." + NameIndex(s), s, nil
	}
	if names {
		return "", "", Fail("Give an IPv4 or IPv6 address, or a host name.")
	}
	return "", "", Fail("Give an IPv4 or IPv6 address.")
}

// secretText is a key or password as given: up to max characters, with no
// character outside printable ASCII. "" when absent.
func secretText(v any, what string, max int) (string, error) {
	s := jsOrEmpty(v)
	if len(s) > max {
		return "", Fail(what + " must be at most " + strconv.Itoa(max) + " characters.")
	}
	for _, c := range []byte(s) {
		if c < 0x20 || c > 0x7e {
			return "", Fail(what + " must be printable characters only.")
		}
	}
	return s, nil
}

// rowName is a table name the switch keys a row by: 1 to max characters,
// no spaces.
func rowName(v any, what string, max int) (string, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	if s == "" || len(s) > max || strings.ContainsAny(s, " \t\"'?") {
		return "", Fail(what + " must be 1 to " + strconv.Itoa(max) + " characters, with no spaces or quotes.")
	}
	for _, c := range []byte(s) {
		if c < 0x21 || c > 0x7e {
			return "", Fail(what + " must be printable characters only.")
		}
	}
	return s, nil
}

// setScalars writes each given scalar in its own form and reads it back.
// sets are name → (oid, value).
func (r *R) setScalars(sets []struct {
	name, oid string
	v         int
}) (M, error) {
	out := M{"refused": L{}}
	for _, x := range sets {
		x := x
		t, err := r.TryForms([]Form{{x.name, [][]SetVBAlias{{I(x.oid, x.v)}}}}, func() (bool, error) {
			return IntIs(r.Int(x.oid), float64(x.v)), nil
		}, nil, false)
		if err != nil {
			return nil, Fail(x.name + ": " + err.Error())
		}
		out["via"] = t.Via
	}
	return out, nil
}

type scalarSet = struct {
	name, oid string
	v         int
}

func port1to(v any, what string, lo, hi int) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, Fail(what + " must be " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), nil
}

// ---- RADIUS Server ----

// SetRadiusServerGlobal sets the RADIUS server's status, ports and traps.
// Only the fields given change.
func (r *R) SetRadiusServerGlobal(b map[string]any) (M, error) {
	var sets []scalarSet
	if v, ok := b["enabled"]; ok && v != nil {
		sets = append(sets, scalarSet{"RADIUS Server Status", radServ + ".1.0", tv(Truthy(v))})
	}
	for _, p := range []struct{ k, oid, what string }{{"authPort", radServ + ".3.0", "The authentication port"}, {"acctPort", radServ + ".2.0", "The accounting port"}} {
		if v, ok := b[p.k]; ok && v != nil {
			n, err := port1to(v, p.what, 1, 59999)
			if err != nil {
				return nil, err
			}
			sets = append(sets, scalarSet{p.what, p.oid, n})
		}
	}
	for _, p := range []struct{ k, oid, what string }{{"trapAccounting", radServ + ".6.0", "RADIUS Accounting Traps"},
		{"trapAuthFailure", radServ + ".7.0", "RADIUS Authentication Failure Traps"}, {"trapAuthSuccess", radServ + ".8.0", "RADIUS Authentication Success Traps"}} {
		if v, ok := b[p.k]; ok && v != nil {
			sets = append(sets, scalarSet{p.what, p.oid, tv(Truthy(v))})
		}
	}
	if len(sets) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return r.setScalars(sets)
}

// setKeyScalar writes a default key (plaintext; "" removes it) and reads
// back its digest: gone for "", present and different from before for a key.
func (r *R) setKeyScalar(oid, md5oid string, key string) (M, error) {
	before := r.GetOne(md5oid)
	was := ""
	if before != nil && !before.IsErr() {
		was = md5Text(before.Value)
	}
	t, err := r.TryForms([]Form{{"the key", [][]SetVBAlias{{OCT(oid, []byte(key))}}}}, func() (bool, error) {
		now := r.GetOne(md5oid)
		if now == nil || now.IsErr() {
			return key == "", nil
		}
		d := md5Text(now.Value)
		if key == "" {
			return d == "", nil
		}
		return d != "" && (d != was || was != ""), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["keySet"] = key != ""
	return out, nil
}

// SetRadiusServerDefaultKey sets the RADIUS server's default key, or
// removes it (none).
func (r *R) SetRadiusServerDefaultKey(b map[string]any) (M, error) {
	key, err := secretText(b["key"], "The key", 128)
	if err != nil {
		return nil, err
	}
	if key == "" && !Truthy(b["none"]) {
		return nil, Fail("Give a key, or none to remove it.")
	}
	return r.setKeyScalar(radServ+".4.0", radServ+".5.0", key)
}

// rowWithKey creates or changes a row whose columns include a secret key
// and a use-the-default-key flag: NAS keys (RADIUS server) and CoA clients.
func (r *R) rowWithKey(table string, keyCol, statusCol, useDefCol int, ix string, key string, useDefault bool, extra []SetVBAlias, what string) (M, error) {
	col := func(c int) string { return table + "." + strconv.Itoa(c) + "." + ix }
	exists := r.RowStatusIs(col(statusCol), RowActive)
	var vbs []SetVBAlias
	if useDefCol > 0 {
		vbs = append(vbs, I(col(useDefCol), tv(useDefault)))
	}
	if !useDefault && key != "" {
		vbs = append(vbs, OCT(col(keyCol), []byte(key)))
	}
	vbs = append(vbs, extra...)
	var forms []Form
	if exists {
		if len(vbs) == 0 {
			return nil, Fail("Name a setting to change.")
		}
		forms = []Form{{"change the row", [][]SetVBAlias{vbs}}}
	} else {
		forms = []Form{
			{"createAndGo with its columns", [][]SetVBAlias{append(append([]SetVBAlias{}, vbs...), I(col(statusCol), RowCreateAndGo))}},
			{"createAndWait, columns, active", [][]SetVBAlias{{I(col(statusCol), RowCreateAndWait)}, vbs, {I(col(statusCol), RowActive)}}},
			{"createAndGo, then its columns", [][]SetVBAlias{{I(col(statusCol), RowCreateAndGo)}, vbs}},
		}
		if len(vbs) == 0 {
			forms = forms[:1]
		}
	}
	var undo func()
	if !exists {
		undo = func() { _ = r.SetVarbinds(I(col(statusCol), RowDestroy)) }
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		if !r.RowStatusIs(col(statusCol), RowActive) {
			return false, nil
		}
		if useDefCol > 0 && !IntIs(r.Int(col(useDefCol)), float64(tv(useDefault))) {
			return false, nil
		}
		return true, nil
	}, undo, false)
	if err != nil {
		return nil, Fail(what + ": " + err.Error())
	}
	out := t.M()
	out["created"] = !exists
	return out, nil
}

// deleteRow destroys a row by its RowStatus and reads that it is gone.
func (r *R) deleteRow(statusOID, what string) (M, error) {
	return r.deleteRowSeenBy(statusOID, statusOID, what)
}

// deleteRowSeenBy is deleteRow, the row looked for by another of its columns.
func (r *R) deleteRowSeenBy(statusOID, col, what string) (M, error) {
	there, err := r.There(col)
	if err == nil && !there {
		return M{"deleted": true, "via": "not there", "refused": L{}}, nil
	}
	if err == nil {
		err = r.destroySeenBy(statusOID, col)
	}
	if err != nil {
		return nil, Fail(what + ": " + err.Error())
	}
	return M{"deleted": true, "via": "destroy", "refused": L{}}, nil
}

// SetVlanAuth is the VLAN Authentication Table's Edit: on means 802.1X asks
// on that VLAN (the switch's default, no row); off adds the VLAN to
// rldot1xUnAuthenticatedVlanTable.
func (r *R) SetVlanAuth(b map[string]any) (M, error) {
	vid, err := wholeIn(b["vlan"], 1, 4094, "The VLAN")
	if err != nil {
		return nil, err
	}
	status := unauthVlans + ".1." + strconv.Itoa(vid)
	if Truthy(b["on"]) {
		out, err := r.deleteRow(status, "Authentication on VLAN "+strconv.Itoa(vid))
		if err != nil {
			return nil, err
		}
		out["vlan"], out["on"] = vid, true
		return out, nil
	}
	active := func() bool { v := r.Int(status); return v != nil && *v == RowActive }
	if active() {
		return M{"vlan": vid, "on": false, "via": "already off", "refused": L{}}, nil
	}
	t, err := r.TryForms([]Form{
		{"createAndGo", [][]SetVBAlias{{I(status, RowCreateAndGo)}}},
		{"createAndWait, then active", [][]SetVBAlias{{I(status, RowCreateAndWait)}, {I(status, RowActive)}}},
	}, func() (bool, error) { return active(), nil }, nil, false)
	if err != nil {
		return nil, Fail("Authentication off on VLAN " + strconv.Itoa(vid) + ": " + err.Error())
	}
	out := t.M()
	out["vlan"], out["on"] = vid, false
	return out, nil
}

// SetRadiusServerNas adds or changes a NAS secret key row (RADIUS Server
// Keys' Secret Key Table): its address and its key, or the default key.
func (r *R) SetRadiusServerNas(b map[string]any) (M, error) {
	ix, addr, err := secInetIdx(b["address"], false)
	if err != nil {
		return nil, err
	}
	key, err := secretText(b["key"], "The key", 128)
	if err != nil {
		return nil, err
	}
	useDef := Truthy(b["useDefault"]) || key == ""
	out, err := r.rowWithKey(radServNas, 3, 5, 6, ix, key, useDef, nil, "NAS "+addr)
	if err != nil {
		return nil, err
	}
	out["address"] = addr
	return out, nil
}

// DeleteRadiusServerNas deletes a NAS secret key row.
func (r *R) DeleteRadiusServerNas(b map[string]any) (M, error) {
	ix, _, err := secInetIdx(b["address"], false)
	if err != nil {
		return nil, err
	}
	return r.deleteRow(radServNas+".5."+ix, "Delete the NAS key")
}

// SetRadiusServerGroup adds or changes a RADIUS server group: its
// privilege level, time range and VLAN (by ID or by name, or none).
func (r *R) SetRadiusServerGroup(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The group name", 32)
	if err != nil {
		return nil, err
	}
	ix := impliedIndex(name)
	col := func(c int) string { return radServGroup + "." + strconv.Itoa(c) + "." + ix }
	exists := r.RowStatusIs(col(8), RowActive)
	var vbs []SetVBAlias
	priv := 1
	if v, ok := b["privilege"]; ok && v != nil {
		priv, err = port1to(v, "The privilege level", 1, 15)
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(col(6), priv))
	} else if !exists {
		vbs = append(vbs, I(col(6), 1))
	}
	tr := ""
	if v, ok := b["timeRange"]; ok {
		tr = strings.TrimSpace(jsOrEmpty(v))
		if len(tr) > 32 {
			return nil, Fail("The time range name must be at most 32 characters.")
		}
		vbs = append(vbs, OCT(col(7), []byte(tr)))
	}
	vlan, vlanName := 0, ""
	if v, ok := b["vlan"]; ok && v != nil && Number(v) != 0 {
		if vlan, err = CheckVlan(v); err != nil {
			return nil, err
		}
	}
	if v, ok := b["vlanName"]; ok && v != nil {
		vlanName = strings.TrimSpace(jsOrEmpty(v))
		if len(vlanName) > 32 {
			return nil, Fail("The VLAN name must be at most 32 characters.")
		}
	}
	if _, ok := b["vlan"]; ok || b["vlanName"] != nil || !exists {
		if vlan > 0 && vlanName != "" {
			return nil, Fail("Give a VLAN ID or a VLAN name, not both.")
		}
		vbs = append(vbs, I(col(2), vlan), OCT(col(3), []byte(vlanName)))
	}
	var forms []Form
	if exists {
		forms = []Form{{"change the group", [][]SetVBAlias{vbs}}, {"one column at a time", splitVBs(vbs)}}
	} else {
		forms = []Form{
			{"createAndGo with its columns", [][]SetVBAlias{append(append([]SetVBAlias{}, vbs...), I(col(8), RowCreateAndGo))}},
			{"createAndGo, then its columns", append([][]SetVBAlias{{I(col(8), RowCreateAndGo)}}, splitVBs(vbs)...)},
		}
	}
	var undo func()
	if !exists {
		undo = func() { _ = r.SetVarbinds(I(col(8), RowDestroy)) }
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		if !r.RowStatusIs(col(8), RowActive) {
			return false, nil
		}
		if v, ok := b["privilege"]; (ok && v != nil) || !exists {
			if !IntIs(r.Int(col(6)), float64(priv)) {
				return false, nil
			}
		}
		if _, ok := b["vlan"]; ok {
			got := r.Int(col(2))
			if vlan > 0 && !IntIs(got, float64(vlan)) {
				return false, nil
			}
		}
		return true, nil
	}, undo, false)
	if err != nil {
		return nil, Fail("Group " + name + ": " + err.Error())
	}
	out := t.M()
	out["name"], out["created"] = name, !exists
	return out, nil
}

// DeleteRadiusServerGroup deletes a RADIUS server group.
func (r *R) DeleteRadiusServerGroup(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The group name", 32)
	if err != nil {
		return nil, err
	}
	return r.deleteRow(radServGroup+".8."+impliedIndex(name), "Delete group "+name)
}

// SetRadiusServerUser adds a RADIUS server user, or changes a user's group
// or password.
func (r *R) SetRadiusServerUser(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The user name", 32)
	if err != nil {
		return nil, err
	}
	ix := impliedIndex(name)
	col := func(c int) string { return radServUser + "." + strconv.Itoa(c) + "." + ix }
	exists := r.RowStatusIs(col(5), RowActive)
	pw, err := secretText(b["password"], "The password", 64)
	if err != nil {
		return nil, err
	}
	group := strings.TrimSpace(jsOrEmpty(b["group"]))
	if !exists && (group == "" || pw == "") {
		return nil, Fail("A new user needs a group and a password.")
	}
	var vbs []SetVBAlias
	if group != "" {
		vbs = append(vbs, OCT(col(4), []byte(group)))
	}
	if pw != "" {
		vbs = append(vbs, OCT(col(2), []byte(pw)))
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	var md5Before string
	if exists {
		md5Before = md5Text(r.valueOf(col(3)))
	}
	var forms []Form
	if exists {
		forms = []Form{{"change the user", [][]SetVBAlias{vbs}}}
	} else {
		forms = []Form{
			{"createAndGo with its columns", [][]SetVBAlias{append(append([]SetVBAlias{}, vbs...), I(col(5), RowCreateAndGo))}},
			{"createAndWait, columns, active", [][]SetVBAlias{{I(col(5), RowCreateAndWait)}, vbs, {I(col(5), RowActive)}}},
		}
	}
	var undo func()
	if !exists {
		undo = func() { _ = r.SetVarbinds(I(col(5), RowDestroy)) }
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		if !r.RowStatusIs(col(5), RowActive) {
			return false, nil
		}
		if group != "" && Text(r.valueOf(col(4))) != group {
			return false, nil
		}
		if exists && pw != "" {
			if d := md5Text(r.valueOf(col(3))); d != "" && md5Before != "" && d == md5Before {
				return false, nil
			}
		}
		return true, nil
	}, undo, false)
	if err != nil {
		return nil, Fail("User " + name + ": " + err.Error())
	}
	out := t.M()
	out["name"], out["created"] = name, !exists
	return out, nil
}

// valueOf is one object's value, or nil.
func (r *R) valueOf(oid string) any {
	vb := r.GetOne(oid)
	if vb == nil || vb.IsErr() {
		return nil
	}
	return vb.Value
}

// DeleteRadiusServerUser deletes a RADIUS server user.
func (r *R) DeleteRadiusServerUser(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The user name", 32)
	if err != nil {
		return nil, err
	}
	return r.deleteRow(radServUser+".5."+impliedIndex(name), "Delete user "+name)
}

// RadiusServerClears are the RADIUS server's clear actions by the page's
// words: its accounting log, rejected users, unknown NAS log and counters.
var RadiusServerClears = map[string]string{"accounting": radServ + ".12.0", "rejected": radServ + ".13.0",
	"statistics": radServ + ".14.0", "unknownNas": radServ + ".20.0"}

// ClearRadiusServer clears one of the RADIUS server's logs or its counters;
// "nas" clears the counters of the one NAS at address.
func (r *R) ClearRadiusServer(what, address any) (M, error) {
	if jsOrEmpty(what) == "nas" {
		return r.clearRadiusNas(address)
	}
	oid, ok := RadiusServerClears[jsOrEmpty(what)]
	if !ok {
		return nil, Fail("what must be accounting, rejected, unknownNas, statistics or nas.")
	}
	if err := r.SetVarbinds(I(oid, 1)); err != nil {
		return nil, err
	}
	return M{"cleared": what}, nil
}

// ---- Dynamic Authorization Server ----

// SetDas sets the Dynamic Authorization Server's settings. Only the fields
// given change. Enforce and Handle are the GUI's words for the switch's
// ignore flags turned round.
func (r *R) SetDas(b map[string]any) (M, error) {
	var sets []scalarSet
	flag := func(k, oid, what string, invert bool) {
		if v, ok := b[k]; ok && v != nil {
			on := Truthy(v)
			if invert {
				on = !on
			}
			sets = append(sets, scalarSet{what, oid, tv(on)})
		}
	}
	flag("enforceServerKey", coa+".7.0", "Enforce Server Key Match", true)
	flag("enforceTimestamp", coa+".8.0", "Enforce Timestamp on Rx", false)
	flag("handleDisablePort", coa+".11.0", "Handle Disable Port Commands", true)
	flag("handleBouncePort", coa+".12.0", "Handle Bounce Port Commands", true)
	if v, ok := b["port"]; ok && v != nil {
		n, err := port1to(v, "The port", 0, 59999)
		if err != nil {
			return nil, err
		}
		sets = append(sets, scalarSet{"Port", coa + ".4.0", n})
	}
	if v, ok := b["stripping"]; ok && v != nil {
		code := -1
		for c, w := range coaStripWords {
			if w == jsOrEmpty(v) {
				code = c
			}
		}
		if code < 0 {
			return nil, Fail("Domain stripping must be none, left-to-right or right-to-left.")
		}
		sets = append(sets, scalarSet{"Domain Stripping", coa + ".9.0", code})
	}
	if v, ok := b["delimiter"]; ok && v != nil {
		code := 0
		for c, w := range CoaDelimiters {
			if w == jsOrEmpty(v) {
				code = c
			}
		}
		if code == 0 {
			return nil, Fail("The domain delimiter must be one of @ - / \\ # $ %.")
		}
		sets = append(sets, scalarSet{"Domain Delimiter", coa + ".10.0", code})
	}
	var out M
	if len(sets) > 0 {
		o, err := r.setScalars(sets)
		if err != nil {
			return nil, err
		}
		out = o
	}
	if _, ok := b["key"]; ok || Truthy(b["noKey"]) {
		key, err := secretText(b["key"], "The key", 128)
		if err != nil {
			return nil, err
		}
		o, err := r.setKeyScalar(coa+".5.0", coa+".6.0", key)
		if err != nil {
			return nil, Fail("Default Server Key: " + err.Error())
		}
		if out == nil {
			out = o
		}
		out["keySet"] = key != ""
	}
	if out == nil {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// SetDasClient adds or changes a Dynamic Authorization client: its address,
// its key (or the default key) and whether NAS identifiers are ignored.
func (r *R) SetDasClient(b map[string]any) (M, error) {
	ix, addr, err := secInetIdx(b["address"], false)
	if err != nil {
		return nil, err
	}
	key, err := secretText(b["key"], "The key", 128)
	if err != nil {
		return nil, err
	}
	var extra []SetVBAlias
	if v, ok := b["ignoreNasId"]; ok && v != nil {
		extra = append(extra, I(coaClient+".7."+ix, tv(Truthy(v))))
	}
	// The CoA client table has no use-default flag: a client with no key of
	// its own uses the default.
	out, err := r.rowWithKey(coaClient, 3, 6, 0, ix, key, key == "", extra, "Client "+addr)
	if err != nil {
		return nil, err
	}
	if v, ok := b["ignoreNasId"]; ok && v != nil && !IntIs(r.Int(coaClient+".7."+ix), float64(tv(Truthy(v)))) {
		return nil, Fail("Client " + addr + ": Ignore NAS Identifiers does not read back.")
	}
	out["address"] = addr
	return out, nil
}

// DeleteDasClient deletes a Dynamic Authorization client.
func (r *R) DeleteDasClient(b map[string]any) (M, error) {
	ix, _, err := secInetIdx(b["address"], false)
	if err != nil {
		return nil, err
	}
	return r.deleteRow(coaClient+".6."+ix, "Delete the client")
}

// ---- Key Management ----

var keyTimeRe = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?$`)

// dateAndTimeBytes is "YYYY-MM-DD HH:MM[:SS]" as an SNMP DateAndTime (8
// bytes), "" as the start of time (all zero) and "infinite" as all 0xff.
func dateAndTimeBytes(s string) ([]byte, error) {
	switch s {
	case "":
		return make([]byte, 8), nil
	case "infinite":
		return []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, nil
	}
	m := keyTimeRe.FindStringSubmatch(s)
	if m == nil {
		return nil, Fail("A time must be YYYY-MM-DD HH:MM:SS.")
	}
	n := func(i int) int { x, _ := strconv.Atoi(m[i]); return x }
	y := n(1)
	if y < 2000 || y > 2099 || n(2) < 1 || n(2) > 12 || n(3) < 1 || n(3) > 31 || n(4) > 23 || n(5) > 59 || n(6) > 59 {
		return nil, Fail("A time must be a real date from 2000 to 2099.")
	}
	return []byte{byte(y >> 8), byte(y), byte(n(2)), byte(n(3)), byte(n(4)), byte(n(5)), byte(n(6)), 0}, nil
}

// lifetime is a key's accept or send life time: start and end, "" and
// "infinite" for Always Valid.
func lifetime(v any) (start, end []byte, err error) {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	if start, err = dateAndTimeBytes(jsOrEmpty(m["start"])); err != nil {
		return nil, nil, err
	}
	e := jsOrEmpty(m["end"])
	if e == "" {
		e = "infinite"
	}
	if end, err = dateAndTimeBytes(e); err != nil {
		return nil, nil, err
	}
	return start, end, nil
}

// AddKey adds a key to a key chain (making the chain with its first key):
// the chain's name, the key's ID, its string and its accept and send life
// times. A key already there is replaced.
func (r *R) AddKey(b map[string]any) (M, error) {
	chain, err := rowName(b["chain"], "The key chain name", 32)
	if err != nil {
		return nil, err
	}
	id, err := port1to(b["id"], "The key identifier", 1, 255)
	if err != nil {
		return nil, err
	}
	key, err := secretText(b["keyString"], "The key string", 16)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, Fail("Give the key string.")
	}
	aStart, aEnd, err := lifetime(b["accept"])
	if err != nil {
		return nil, err
	}
	sStart, sEnd, err := lifetime(b["send"])
	if err != nil {
		return nil, err
	}
	ix := NameIndex(chain) + "." + strconv.Itoa(id)
	col := func(c int) string { return keyChainMng + "." + strconv.Itoa(c) + "." + ix }
	exists := r.Int(col(11)) != nil
	vbs := []SetVBAlias{OCT(col(4), []byte(key)), OCT(col(5), aStart), OCT(col(8), aEnd), OCT(col(6), sStart), OCT(col(7), sEnd)}
	var forms []Form
	if exists {
		forms = []Form{{"change the key", [][]SetVBAlias{vbs}}}
	} else {
		forms = []Form{
			{"createAndGo with its columns", [][]SetVBAlias{append(append([]SetVBAlias{}, vbs...), I(col(11), RowCreateAndGo))}},
			{"createAndGo, then its columns", [][]SetVBAlias{{I(col(11), RowCreateAndGo)}, vbs}},
		}
	}
	var undo func()
	if !exists {
		undo = func() { _ = r.SetVarbinds(I(col(11), RowDestroy)) }
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		if !r.RowStatusIs(col(11), RowActive) {
			return false, nil
		}
		return dateAndTime(r.valueOf(col(5))) == dateAndTime(aStart) && dateAndTime(r.valueOf(col(7))) == dateAndTime(sEnd), nil
	}, undo, false)
	if err != nil {
		return nil, Fail("Key " + strconv.Itoa(id) + " of " + chain + ": " + err.Error())
	}
	out := t.M()
	out["chain"], out["id"], out["created"] = chain, id, !exists
	return out, nil
}

// DeleteKey deletes one key of a chain, or every key of the chain (and so
// the chain) when no id is given.
func (r *R) DeleteKey(b map[string]any) (M, error) {
	chain, err := rowName(b["chain"], "The key chain name", 32)
	if err != nil {
		return nil, err
	}
	var ids []int
	if v, ok := b["id"]; ok && v != nil {
		id, err := port1to(v, "The key identifier", 1, 255)
		if err != nil {
			return nil, err
		}
		ids = []int{id}
	} else {
		for _, x := range r.readKeyChains() {
			if m := x.(M); m["chain"] == chain {
				ids = append(ids, m["id"].(int))
			}
		}
	}
	out := M{"deleted": true, "refused": L{}, "via": "not there"}
	for _, id := range ids {
		o, err := r.deleteRow(keyChainMng+".11."+NameIndex(chain)+"."+strconv.Itoa(id), "Delete key "+strconv.Itoa(id))
		if err != nil {
			return nil, err
		}
		out["via"] = o["via"]
	}
	out["chain"] = chain
	return out, nil
}

// ---- SSH Client ----

// SetSshClient sets the SSH client's authentication method, user name and
// password. Only the fields given change; the password is never read.
func (r *R) SetSshClient(b map[string]any) (M, error) {
	var sets []scalarSet
	if v, ok := b["method"]; ok && v != nil {
		code := 0
		for c, w := range sshClientMethods {
			if w == jsOrEmpty(v) {
				code = c
			}
		}
		if code == 0 {
			return nil, Fail("The method must be password, rsa, dsa or ec.")
		}
		sets = append(sets, scalarSet{"SSH User Authentication Method", sshClient + ".5.0", code})
	}
	out := M{"refused": L{}}
	if len(sets) > 0 {
		o, err := r.setScalars(sets)
		if err != nil {
			return nil, err
		}
		out = o
	}
	changed := len(sets) > 0
	if v, ok := b["username"]; ok && v != nil {
		u := strings.TrimSpace(jsOrEmpty(v))
		if u == "" || len(u) > 70 || strings.ContainsAny(u, ":@ ") {
			return nil, Fail("The user name must be 1 to 70 characters, without ':', '@' or spaces.")
		}
		t, err := r.TryForms([]Form{{"user name", [][]SetVBAlias{{OCT(sshClient+".1.0", []byte(u))}}}}, func() (bool, error) {
			return Text(r.valueOf(sshClient+".1.0")) == u, nil
		}, nil, false)
		if err != nil {
			return nil, Fail("Username: " + err.Error())
		}
		out["via"], changed = t.Via, true
	}
	if v, ok := b["password"]; ok && v != nil {
		pw, err := secretText(v, "The password", 70)
		if err != nil {
			return nil, err
		}
		if pw == "" || strings.ContainsAny(pw, ":@") {
			return nil, Fail("The password must be 1 to 70 characters, without ':' or '@'.")
		}
		if err := r.SetVarbinds(OCT(sshClient+".6.0", []byte(pw))); err != nil {
			return nil, Fail("Password: " + err.Error())
		}
		out["passwordSet"], changed = true, true
	}
	if !changed {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// SetSshClientServerAuth sets whether the SSH client checks a server's
// fingerprint against the trusted servers, and the source interfaces
// (0 is Auto, else a VLAN).
func (r *R) SetSshClientServerAuth(b map[string]any) (M, error) {
	var sets []scalarSet
	if v, ok := b["enabled"]; ok && v != nil {
		sets = append(sets, scalarSet{"SSH Server Authentication", sshClient + ".11.0", map[bool]int{true: 1, false: 2}[Truthy(v)]})
	}
	for _, p := range []struct {
		k   string
		col int
	}{{"sourceV4", 2}, {"sourceV6", 3}} {
		v, ok := b[p.k]
		if !ok || v == nil {
			continue
		}
		ifx := 0
		if n := Number(v); n != 0 {
			vlan, err := CheckVlan(v)
			if err != nil {
				return nil, err
			}
			ifx = 100000 + vlan - 1
		}
		sets = append(sets, scalarSet{"Source Interface", srcSelect + "." + strconv.Itoa(p.col) + ".115.115.104", ifx})
	}
	if len(sets) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return r.setScalars(sets)
}

// sshTrustedRow is the RowStatus of a trusted SSH server's row: the address
// (IPv4, IPv6 or a name) and the MD5 fingerprint as 16 bytes, each after its
// length. The fingerprint as text is refused with messages that read like an
// access rule ("SSD: ..."), which is why this table was once thought closed
// (refused-ssd-probe, .253, 4.1.9.92, 21 Dec 2026).
func sshTrustedRow(address, fingerprint any) (string, error) {
	a := strings.TrimSpace(jsOrEmpty(address))
	addr := ""
	if ip := net.ParseIP(a); ip != nil {
		addr = inetIndex(ip)
	} else if len(a) <= 160 && dashboardHost.MatchString(a) && !strings.Contains(a, "..") && strings.Trim(a, "0123456789.") != "" {
		addr = "16." + NameIndex(a)
	} else {
		return "", Fail("Enter the server's IPv4 address, IPv6 address or name.")
	}
	h := strings.ToLower(strings.TrimSpace(jsOrEmpty(fingerprint)))
	h = strings.NewReplacer(":", "", "-", "").Replace(strings.TrimPrefix(h, "md5:"))
	b, err := hex.DecodeString(h)
	if err != nil || len(b) != 16 {
		return "", Fail("The fingerprint must be the MD5 one: 16 pairs of hexadecimal digits, such as 00:11:22 and so on.")
	}
	return sshTrusted + ".4." + addr + ".16." + joinInts(bytesToInts(b), "."), nil
}

// AddSshTrustedServer adds a server to the SSH client's Trusted SSH Servers
// Table ("ip ssh-client server fingerprint").
func (r *R) AddSshTrustedServer(address, fingerprint any) (M, error) {
	row, err := sshTrustedRow(address, fingerprint)
	if err != nil {
		return nil, err
	}
	if r.Int(row) != nil {
		return nil, Fail("This server and fingerprint are in the table already.")
	}
	t, err := r.setOne("Trusted server", []SetVBAlias{I(row, RowCreateAndGo)}, func() bool { return IntIs(r.Int(row), 1) })
	if err != nil {
		return nil, err
	}
	return t, nil
}

// DeleteSshTrustedServer takes one out.
func (r *R) DeleteSshTrustedServer(address, fingerprint any) (M, error) {
	row, err := sshTrustedRow(address, fingerprint)
	if err != nil {
		return nil, err
	}
	return r.setOne("Trusted server", []SetVBAlias{I(row, RowDestroy)}, func() bool { return r.Int(row) == nil })
}

// SetSshClientAlgorithms sets one kind of the SSH client's algorithms, as
// SetSshAlgorithms does the server's.
func (r *R) SetSshClientAlgorithms(kind, list any) (M, error) {
	for _, a := range sshClientAlgs {
		if a.Name == jsOrEmpty(kind) {
			return r.setSshAlgorithmsAt(kind, list, a.OID, false)
		}
	}
	return nil, Fail("kind must be one of mac, enc, kex, hostkey.")
}

// ChangeSshServerPassword asks the switch to change a user's password on a
// remote SSH server (Change User Password on SSH Server) and waits for its
// answer: done, or the reason it failed.
func (r *R) ChangeSshServerPassword(b map[string]any) (M, error) {
	ix, addr, err := secInetIdx(b["address"], true)
	if err != nil {
		return nil, err
	}
	user := strings.TrimSpace(jsOrEmpty(b["username"]))
	if user == "" || len(user) > 70 {
		return nil, Fail("The user name must be 1 to 70 characters.")
	}
	oldPw, err := secretText(b["oldPassword"], "The old password", 70)
	if err != nil {
		return nil, err
	}
	newPw, err := secretText(b["newPassword"], "The new password", 70)
	if err != nil {
		return nil, err
	}
	if oldPw == "" || newPw == "" {
		return nil, Fail("Give the old and the new password.")
	}
	col := func(c int) string { return sshPwChange + "." + strconv.Itoa(c) + "." + ix }
	// The switch connects to the server before it answers the SET, so a
	// server that does not answer times the request out; its status
	// column still tells how it ended.
	if err := r.SetVarbinds(OCT(col(3), []byte(user)), OCT(col(4), []byte(oldPw)), OCT(col(5), []byte(newPw))); err != nil && !strings.Contains(err.Error(), "timed out") {
		return nil, Fail("The switch refused the change: " + err.Error())
	}
	// rlSshClientPasswordChangeStatus: 1 inProgress, 2 succeeded, 3 failed.
	for i := 0; i < 20; i++ {
		st := r.Int(col(6))
		if st != nil && *st != 1 {
			out := M{"address": addr, "changed": *st == 2}
			if *st != 2 {
				out["reason"] = Text(r.valueOf(col(7)))
			}
			return out, nil
		}
		time.Sleep(time.Second)
	}
	return M{"address": addr, "changed": nil, "reason": "The switch had not finished after 20 s."}, nil
}

// ---- 802.1X: Supplicant Credentials ----

// SetSupplicant adds or changes a supplicant credential: its user name,
// description and password, written to the pending table and made active.
func (r *R) SetSupplicant(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The credential name", 32)
	if err != nil {
		return nil, err
	}
	ix := NameIndex(name)
	col := func(c int) string { return suppPending + "." + strconv.Itoa(c) + "." + ix }
	exists := false
	for _, x := range r.readSupplicants() {
		if x.(M)["name"] == name {
			exists = true
		}
	}
	var vbs []SetVBAlias
	if v, ok := b["username"]; ok && v != nil {
		u := strings.TrimSpace(jsOrEmpty(v))
		if len(u) > 32 {
			return nil, Fail("The user name must be at most 32 characters.")
		}
		vbs = append(vbs, OCT(col(3), []byte(u)))
	}
	if v, ok := b["description"]; ok && v != nil {
		d := jsOrEmpty(v)
		if len(d) > 80 {
			return nil, Fail("The description must be at most 80 characters.")
		}
		vbs = append(vbs, OCT(col(2), []byte(d)))
	}
	if v, ok := b["password"]; ok && v != nil && jsOrEmpty(v) != "" {
		pw, err := secretText(v, "The password", 64)
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, OCT(col(4), []byte(pw)))
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	activate := I(suppActivate, 1)
	var forms []Form
	if exists {
		forms = []Form{{"pending columns, then activate", [][]SetVBAlias{vbs, {activate}}}}
	} else {
		forms = []Form{
			{"createAndGo pending with its columns, then activate", [][]SetVBAlias{append(append([]SetVBAlias{}, vbs...), I(col(5), RowCreateAndGo)), {activate}}},
			{"createAndGo pending, its columns, then activate", [][]SetVBAlias{{I(col(5), RowCreateAndGo)}, vbs, {activate}}},
		}
	}
	wantUser, hasUser := b["username"]
	t, err := r.TryForms(forms, func() (bool, error) {
		for _, x := range r.readSupplicants() {
			m := x.(M)
			if m["name"] == name {
				return !hasUser || wantUser == nil || m["username"] == strings.TrimSpace(jsOrEmpty(wantUser)), nil
			}
		}
		return false, nil
	}, func() {
		if !exists {
			_ = r.SetVarbinds(I(col(5), RowDestroy))
			_ = r.SetVarbinds(activate)
		}
	}, false)
	if err != nil {
		return nil, Fail("Credential " + name + ": " + err.Error())
	}
	out := t.M()
	out["name"], out["created"] = name, !exists
	return out, nil
}

// DeleteSupplicant deletes a supplicant credential.
func (r *R) DeleteSupplicant(b map[string]any) (M, error) {
	name, err := rowName(b["name"], "The credential name", 32)
	if err != nil {
		return nil, err
	}
	st := suppPending + ".5." + NameIndex(name)
	t, err := r.TryForms([]Form{{"destroy pending, then activate", [][]SetVBAlias{{I(st, RowDestroy)}, {I(suppActivate, 1)}}}}, func() (bool, error) {
		for _, x := range r.readSupplicants() {
			if x.(M)["name"] == name {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, Fail("Delete credential " + name + ": " + err.Error())
	}
	out := t.M()
	out["deleted"] = true
	return out, nil
}

// ---- Certificate Settings: CA Certificate Revocation List ----

var serialRe = regexp.MustCompile(`^[0-9a-fA-F]{2,40}$`)

// AddRevocation adds a revoked CA certificate: its issuer and serial number.
func (r *R) AddRevocation(b map[string]any) (M, error) {
	issuer := strings.TrimSpace(jsOrEmpty(b["issuer"]))
	if issuer == "" || len(issuer) > 160 {
		return nil, Fail("The issuer must be 1 to 160 characters.")
	}
	serial := strings.ToLower(strings.TrimSpace(jsOrEmpty(b["serial"])))
	if !serialRe.MatchString(serial) {
		return nil, Fail("The serial number must be 2 to 40 hexadecimal characters.")
	}
	if _, err := hex.DecodeString(map[bool]string{true: serial, false: "0" + serial}[len(serial)%2 == 0]); err != nil {
		return nil, Fail("The serial number must be hexadecimal.")
	}
	st := caRevoke + ".3." + NameIndex(issuer) + "." + NameIndex(serial)
	t, err := r.TryForms([]Form{{"createAndGo", [][]SetVBAlias{{I(st, RowCreateAndGo)}}}}, func() (bool, error) {
		return r.RowStatusIs(st, RowActive), nil
	}, func() { _ = r.SetVarbinds(I(st, RowDestroy)) }, false)
	if err != nil {
		return nil, Fail("Revoke: " + err.Error())
	}
	out := t.M()
	out["issuer"], out["serial"] = issuer, serial
	return out, nil
}

// DeleteRevocation deletes a revoked CA certificate row.
func (r *R) DeleteRevocation(b map[string]any) (M, error) {
	issuer := strings.TrimSpace(jsOrEmpty(b["issuer"]))
	serial := strings.TrimSpace(jsOrEmpty(b["serial"]))
	if issuer == "" || serial == "" {
		return nil, Fail("Give the issuer and the serial number.")
	}
	return r.deleteRow(caRevoke+".3."+NameIndex(issuer)+"."+NameIndex(serial), "Delete the revocation")
}

// ---- 802.1X: Locked Clients ----

// UnlockClient lets a client that failed web authentication too often try
// again at once: its row of the locked clients table is destroyed. A client
// whose quiet period has run out meanwhile is unlocked already.
func (r *R) UnlockClient(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	mac, err := net.ParseMAC(strings.TrimSpace(jsOrEmpty(b["mac"])))
	if err != nil || len(mac) != 6 {
		return nil, Fail("The MAC address must be six pairs of hexadecimal digits.")
	}
	ix := strconv.Itoa(ifx) + "." + joinInts(bytesToInts(mac), ".")
	// The row is looked for by the seconds it still has to wait.
	out, err := r.deleteRowSeenBy(lockedTable+".4."+ix, lockedTable+".3."+ix, "Unlock "+mac.String())
	if err != nil {
		return nil, err
	}
	delete(out, "deleted")
	out["unlocked"] = true
	return out, nil
}

// ---- Certificate Settings: CA Certificate Settings ----

const (
	caInstall  = V + ".100.12.1" // INDEX { type, owner, name, fragment }, fragments from 1
	caFragment = 160             // characters of PEM text a fragment holds
	caStatic   = 2               // RlCaCertificateInstallType: signer, static, dynamic
)

// caOwner is the owner a certificate added here is filed under. .253 took a
// root one under "static", "", its own name and "user" alike (24 Dec 2026).
const caOwner = "static"

func caIndex(kind int, owner, name string) string {
	return strconv.Itoa(kind) + "." + NameIndex(owner) + "." + NameIndex(name)
}

// caShown is whether the CA certificate table lists the row, and whether it
// lists it as an intermediate one.
func (r *R) caShown(ix string) (shown, intermediate bool, err error) {
	at := caDisplay + ".17." + ix
	if shown, err = r.There(at); !shown || err != nil {
		return false, false, err
	}
	return true, IntIs(r.Int(at), 1), nil
}

// caWait polls the table for up to 5 s until the row is there, or is gone.
func (r *R) caWait(ix string, there bool) (bool, error) {
	for i := 0; ; i++ {
		if shown, _, err := r.caShown(ix); err != nil || shown == there {
			return err == nil, err
		}
		if i == 5 {
			return false, nil
		}
		time.Sleep(time.Second)
	}
}

// caRows are the fragments of a certificate the switch holds, in order.
func (r *R) caRows(ix string) ([]int, error) {
	var out []int
	rows, err := r.Walk(caInstall + ".6." + ix)
	for _, vb := range rows {
		if n, err := strconv.Atoi(vb.OID[strings.LastIndex(vb.OID, ".")+1:]); err == nil {
			out = append(out, n)
		}
	}
	return out, err
}

// caRemove takes a certificate's fragments off the switch, and says whether
// it held any. The first fragment may take the rest with it, and an answer may
// be lost, so the answers do not decide: the table does.
func (r *R) caRemove(ix string) (was bool, err error) {
	frags, err := r.caRows(ix)
	if err != nil {
		return false, err
	}
	if len(frags) == 0 {
		if shown, _, err := r.caShown(ix); err != nil || !shown {
			return false, err
		}
		frags = []int{1}
	}
	var refused error
	for _, f := range frags {
		if err := r.SetVarbinds(I(caInstall+".6."+ix+"."+strconv.Itoa(f), RowDestroy)); err != nil && refused == nil {
			refused = err
		}
	}
	gone, err := r.caWait(ix, false)
	if err == nil {
		frags, err = r.caRows(ix)
	}
	switch {
	case err != nil:
		return true, fmt.Errorf("%w %w", err, ErrNotKnown)
	case gone && len(frags) == 0:
		return true, nil
	case refused != nil:
		return true, refused
	}
	return true, Fail("The switch took the change, but it does not read back.")
}

// AddCaCertificate adds a certificate authority the switch trusts: its name,
// whether it is a root or an intermediate one, and its PEM text, sent a
// fragment of 160 characters at a time as the switch keeps it. The switch
// checks the certificate when the last fragment comes.
func (r *R) AddCaCertificate(b map[string]any) (M, error) {
	name := strings.TrimSpace(jsOrEmpty(b["name"]))
	if name == "" || len(name) > 160 {
		return nil, Fail("The certificate name must be 1 to 160 characters.")
	}
	if _, err := secretText(name, "The certificate name", 160); err != nil {
		return nil, err
	}
	kind := jsOrEmpty(b["caType"])
	if kind != "root" && kind != "intermediate" {
		return nil, Fail("The CA type must be root or intermediate.")
	}
	text, cert, err := certificatePem(b["certificate"])
	if err != nil {
		return nil, err
	}
	// .253 refuses one that signs itself as an intermediate (24 Dec 2026).
	if kind == "intermediate" && signsItself(cert) {
		return nil, Fail("An intermediate certificate must be signed by another CA. This one signs itself, so its CA type is Root.")
	}
	rows, err := r.Walk(caDisplay + ".17." + strconv.Itoa(caStatic))
	if err != nil {
		return nil, err
	}
	for _, vb := range rows {
		if strings.HasSuffix(vb.OID, "."+NameIndex(name)) {
			return nil, Fail("The certificate name must be a new one: " + name + " is on the switch already.")
		}
	}
	truth := map[bool]int{true: 1, false: 2}
	ix := caIndex(caStatic, caOwner, name)
	frags := chunksOf(text, caFragment)
	for i, f := range frags {
		at := ix + "." + strconv.Itoa(i+1)
		if err = r.SetVarbinds(OCT(caInstall+".5."+at, []byte(f)), I(caInstall+".7."+at, truth[i == len(frags)-1]),
			I(caInstall+".8."+at, truth[kind == "intermediate"]), I(caInstall+".6."+at, RowCreateAndGo)); err != nil {
			break
		}
	}
	if err == nil {
		var shown bool
		if shown, err = r.caWait(ix, true); shown {
			var inter bool
			if _, inter, err = r.caShown(ix); err == nil && inter == (kind == "intermediate") {
				return M{"name": name, "owner": caOwner}, nil
			}
		}
		if err == nil {
			err = Fail("The switch took the certificate, but it does not read back.")
		}
	}
	err = caRefusal(name, err)
	if _, left := r.caRemove(ix); left != nil {
		err = Fail(err.Error() + " Part of it may still be on the switch.")
	}
	return nil, err
}

// caRefusal is why a certificate was not added. A root one sent as an
// intermediate one, and the reverse, answer "Validation of certificate named
// '...' failed" (24 Dec 2026).
func caRefusal(name string, err error) error {
	why := ""
	if strings.Contains(err.Error(), "Validation of certificate") {
		why = "The CA type may not match the certificate: Root is one that signs itself, Intermediate one that another CA signed. "
	}
	return Fail("Add " + name + ": " + why + err.Error())
}

// signsItself is whether a certificate is signed with its own key, as a
// root one is.
func signsItself(c *x509.Certificate) bool {
	return bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature) == nil
}

// DeleteCaCertificate takes a certificate off the switch by its type, owner
// and name. As on the switch's own page only a static one can go: the signer
// and the dynamic ones are the switch's own.
func (r *R) DeleteCaCertificate(b map[string]any) (M, error) {
	kind := 0
	for n, w := range caTypeWords {
		if strings.EqualFold(w, jsOrEmpty(b["type"])) {
			kind = n
		}
	}
	name, owner := jsOrEmpty(b["name"]), jsOrEmpty(b["owner"])
	if kind == 0 || name == "" {
		return nil, Fail("Give the certificate's type and name.")
	}
	if kind != caStatic {
		return nil, Fail("The certificate must be a static one: the signer and the dynamic ones are the switch's own.")
	}
	ix := caIndex(kind, owner, name)
	was, err := r.caRemove(ix)
	if err != nil {
		return nil, Fail("Delete " + name + ": " + err.Error())
	}
	via := "destroy each fragment"
	if !was {
		via = "not there"
	}
	return M{"deleted": true, "via": via, "refused": L{}}, nil
}
