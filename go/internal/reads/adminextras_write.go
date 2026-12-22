package reads

import (
	"net"
	"regexp"
	"strconv"
	"strings"
)

// The writes of the Bluetooth, Dashboard and Bonjour pages (adminextras.go).
// Each setting is sent on its own and read back; only the fields given
// change.

// setOne sends one setting and reads it back with ok.
func (r *R) setOne(what string, vbs []SetVBAlias, ok func() bool) (M, error) {
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}}, func() (bool, error) { return ok(), nil }, nil, false)
	if err != nil {
		return nil, Fail(what + ": " + err.Error())
	}
	return t.M(), nil
}

// textIs reads oid back as want.
func (r *R) textIs(oid, want string) bool {
	vb := r.GetOne(oid)
	return vb != nil && Text(vb.Value) == want
}

var (
	btNameRe = regexp.MustCompile(`^[\x21-\x7e]([\x20-\x7e]*[\x21-\x7e])?$`)
	btPinRe  = regexp.MustCompile(`^[0-9]{4}$`)
)

// SetBluetooth sets what Bluetooth Settings changes: the service (the
// Bluetooth interface's admin status), the device name ("" is the switch's
// host name), the interface's description, its IPv4 address (null takes it
// away) and the PIN (four digits, never read back).
func (r *R) SetBluetooth(b map[string]any) (M, error) {
	out := M{}
	if v, ok := b["service"]; ok && v != nil {
		on := Truthy(v)
		want := 2
		if on {
			want = 1
		}
		t, err := r.setOne("Bluetooth service", []SetVBAlias{I(btIfAdmin, want)}, func() bool { return IntIs(r.Int(btIfAdmin), float64(want)) })
		if err != nil {
			return nil, err
		}
		out["service"] = t
	}
	if v, ok := b["deviceName"]; ok && v != nil {
		name := strings.TrimSpace(String(v))
		if name != "" && (len(name) > 20 || !btNameRe.MatchString(name)) {
			return nil, Fail("The Bluetooth device name must be 1 to 20 printable characters, or empty for the switch's host name.")
		}
		t, err := r.setOne("Bluetooth device name", []SetVBAlias{OCT(btName, name)}, func() bool { return r.textIs(btName, name) })
		if err != nil {
			return nil, err
		}
		out["deviceName"] = t
	}
	if v, ok := b["description"]; ok && v != nil {
		d := String(v)
		if len([]rune(d)) > 64 {
			return nil, Fail("The BT interface description is more than 64 characters.")
		}
		t, err := r.setOne("BT interface description", []SetVBAlias{OCT(btIfAlias, d)}, func() bool { return r.textIs(btIfAlias, strings.TrimSpace(d)) })
		if err != nil {
			return nil, err
		}
		out["description"] = t
	}
	if v, ok := b["pin"]; ok && v != nil {
		pin := String(v)
		if !btPinRe.MatchString(pin) {
			return nil, Fail("The PIN must be 4 digits.")
		}
		// The switch answers the PIN column empty, so its answer to the SET is
		// all there is to go by.
		if err := r.SetVarbinds(OCT(btPin, pin)); err != nil {
			return nil, Fail("The PIN: " + err.Error())
		}
		out["pin"] = M{"set": true}
	}
	if v, ok := b["address"]; ok {
		t, err := r.setBtAddress(v)
		if err != nil {
			return nil, err
		}
		out["address"] = t
	}
	if len(out) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// btAddress is the Bluetooth interface's address now: ip and mask, or "".
func (r *R) btAddress() (string, string, error) {
	rows, err := r.WalkColumns(ipAdEntTable, []int{2, 3})
	if err != nil {
		return "", "", err
	}
	for _, w := range rows {
		if int(Number(w.Cols[2])) == btIfIndex && len(w.Index) == 4 {
			return ipOfIndex(w.Index), Text(w.Cols[3]), nil
		}
	}
	return "", "", nil
}

// maskOf is a network mask, or a prefix length 8 to 30, as a dotted mask.
func maskOf(v any) (string, bool) {
	s := strings.TrimSpace(String(v))
	if n, err := strconv.Atoi(strings.TrimPrefix(s, "/")); err == nil {
		if n < 8 || n > 30 {
			return "", false
		}
		return net.IP(net.CIDRMask(n, 32)).String(), true
	}
	ip := net.ParseIP(s).To4()
	if ip == nil {
		return "", false
	}
	ones, bits := net.IPMask(ip).Size()
	if bits != 32 || ones < 8 || ones > 30 {
		return "", false
	}
	return s, true
}

// setBtAddress gives the Bluetooth interface the address v ({ ip, mask }),
// or takes its address away (v null): an rsIpAddressTable row made active
// with its ifIndex and mask in one PDU, as the IPv4 Interface page makes
// one, or set invalid(2). A changed address takes the old one away first
// and puts it back if the new one is refused.
func (r *R) setBtAddress(v any) (M, error) {
	oldIP, oldMask, err := r.btAddress()
	if err != nil {
		return nil, err
	}
	remove := func(ip string) error { return r.SetVarbinds(I(ipAdEntTable+".6."+ip, 2)) }
	add := func(ip, mask string) error {
		return r.SetVarbinds(I(ipAdEntTable+".6."+ip, 1), I(ipAdEntTable+".2."+ip, btIfIndex), SetVBAlias{OID: ipAdEntTable + ".3." + ip, Type: 64, Value: mask})
	}
	if v == nil {
		if oldIP == "" {
			return M{"removed": false}, nil
		}
		if err := remove(oldIP); err != nil {
			return nil, Fail("The BT IP address: " + err.Error())
		}
		if ip, _, _ := r.btAddress(); ip != "" {
			return nil, Fail("The BT IP address: the switch still has " + ip + ".")
		}
		return M{"removed": true}, nil
	}
	m, _ := v.(map[string]any)
	ip := strings.TrimSpace(String(m["ip"]))
	if !isIPv4(ip) || net.ParseIP(ip).To4()[0] == 0 || net.ParseIP(ip).To4()[0] > 223 || net.ParseIP(ip).IsLoopback() {
		return nil, Fail("The BT IP address must be an IPv4 address such as 192.0.2.1.")
	}
	mask, ok := maskOf(m["mask"])
	if !ok {
		return nil, Fail("The BT IP mask must be a network mask, or a prefix length of 8 to 30.")
	}
	if ip == oldIP && mask == oldMask {
		return M{"unchanged": true}, nil
	}
	if oldIP != "" {
		if err := remove(oldIP); err != nil {
			return nil, Fail("The BT IP address: taking away " + oldIP + ": " + err.Error())
		}
	}
	if err := add(ip, mask); err != nil {
		if oldIP != "" {
			_ = add(oldIP, oldMask)
		}
		return nil, Fail("The BT IP address: " + err.Error())
	}
	if now, nowMask, _ := r.btAddress(); now != ip || nowMask != mask {
		return nil, Fail("The BT IP address: the switch reads back " + now + " " + nowMask + ".")
	}
	return M{"ip": ip, "mask": mask}, nil
}

// SetBonjour turns Bonjour discovery on or off (rlBonjourPublish).
func (r *R) SetBonjour(enabled any) (M, error) {
	want := 2
	if Truthy(enabled) {
		want = 1
	}
	return r.setOne("Bonjour discovery", []SetVBAlias{I(bjPublish, want)}, func() bool { return IntIs(r.Int(bjPublish), float64(want)) })
}

// bonjourIf is an interface number for the Bonjour interface table: a VLAN
// or another L3 interface (not a front-panel port's own number check).
func bonjourIf(v any) (int, error) {
	ifx, err := CheckIfIndex(v, false)
	if err != nil {
		return 0, err
	}
	return ifx, nil
}

// AddBonjourInterface adds an interface to the Bonjour Discovery Interface
// Control Table (an rlBonjourL2Table row made by createAndGo).
func (r *R) AddBonjourInterface(v any) (M, error) {
	ifx, err := bonjourIf(v)
	if err != nil {
		return nil, err
	}
	oid := bjL2 + ".2." + strconv.Itoa(ifx)
	if r.RowStatusIs(oid, RowActive) {
		return nil, Fail("That interface is already in the Bonjour table.")
	}
	t, err := r.setOne("The Bonjour interface", []SetVBAlias{I(oid, RowCreateAndGo)}, func() bool { return r.RowStatusIs(oid, RowActive) })
	if err != nil {
		return nil, err
	}
	t["ifIndex"] = ifx
	return t, nil
}

// DeleteBonjourInterface takes an interface out of the Bonjour table.
func (r *R) DeleteBonjourInterface(v any) (M, error) {
	ifx, err := bonjourIf(v)
	if err != nil {
		return nil, err
	}
	oid := bjL2 + ".2." + strconv.Itoa(ifx)
	if r.Int(oid) == nil {
		return nil, Fail("There is no such interface in the Bonjour table.")
	}
	if err := r.SetVarbinds(I(oid, RowDestroy)); err != nil {
		return nil, Fail("The Bonjour interface: " + err.Error())
	}
	if r.Int(oid) != nil {
		return nil, Fail("The Bonjour interface: the switch still lists it.")
	}
	return M{"ifIndex": ifx, "deleted": true}, nil
}

// SetDashboard sets what Cisco Business Dashboard Settings changes: the
// probe, its logging threshold and modules, the dashboard port, address and
// access key, and the dashboard connection. Only the fields given change, in that order, so a
// connection turned on comes after what it needs.
func (r *R) SetDashboard(b map[string]any) (M, error) {
	out := M{}
	if v, ok := b["probe"]; ok && v != nil {
		want := 2
		if Truthy(v) {
			want = 1
		}
		t, err := r.setOne("Probe operation", []SetVBAlias{I(fiState, want)}, func() bool { return IntIs(r.Int(fiState), float64(want)) })
		if err != nil {
			return nil, err
		}
		out["probe"] = t
	}
	if v, ok := b["logLevel"]; ok && v != nil {
		code := -1
		for _, kv := range DashboardLevels {
			if kv.Name == String(v) {
				code, _ = strconv.Atoi(kv.OID)
			}
		}
		if code < 0 {
			return nil, Fail("The logging threshold must be info, debug, warning or error.")
		}
		t, err := r.setOne("Logging threshold", []SetVBAlias{I(fiLevel, code)}, func() bool { return IntIs(r.Int(fiLevel), float64(code)) })
		if err != nil {
			return nil, err
		}
		out["logLevel"] = t
	}
	if v, ok := b["logModules"]; ok && v != nil {
		m, isMap := v.(map[string]any)
		if !isMap {
			return nil, Fail("The logging modules must be named on or off.")
		}
		cur := r.Int(fiModules)
		if cur == nil {
			return nil, Fail("The switch did not answer its logging modules.")
		}
		n := int(*cur)
		for i, name := range DashboardModules {
			if x, ok := m[name]; ok && x != nil {
				if Truthy(x) {
					n |= 1 << i
				} else {
					n &^= 1 << i
				}
			}
		}
		t, err := r.setOne("Logging modules", []SetVBAlias{G(fiModules, n)}, func() bool { return IntIs(r.Int(fiModules), float64(n)) })
		if err != nil {
			return nil, err
		}
		out["logModules"] = t
	}
	if v, ok := b["port"]; ok {
		port := 443
		if v != nil {
			port = int(Number(v))
			if Number(v) != float64(port) || port < 1 || port > 65535 {
				return nil, Fail("The dashboard port must be 1 to 65535.")
			}
		}
		t, err := r.setOne("Dashboard port", []SetVBAlias{I(fiPort, port)}, func() bool { return IntIs(r.Int(fiPort), float64(port)) })
		if err != nil {
			return nil, err
		}
		out["port"] = t
	}
	if v, ok := b["address"]; ok {
		cur, err := r.dashboardAddrNow()
		if err != nil {
			return nil, err
		}
		want, err := dashboardAddrBytes(cur, strings.TrimSpace(String(v)))
		if err != nil {
			return nil, err
		}
		t, err := r.setOne("Dashboard address", []SetVBAlias{OCT(fiAddr, want)}, func() bool {
			now, err := r.dashboardAddrNow()
			return err == nil && string(now) == string(want)
		})
		if err != nil {
			return nil, err
		}
		out["address"] = t
	}
	if v, ok := b["key"]; ok {
		t, err := r.setDashboardKey(v)
		if err != nil {
			return nil, err
		}
		out["key"] = t
	}
	if v, ok := b["connection"]; ok && v != nil {
		want := 2
		if Truthy(v) {
			want = 1
		}
		t, err := r.setOne("Dashboard connection", []SetVBAlias{I(fiConnect, want)}, func() bool { return IntIs(r.Int(fiConnect), float64(want)) })
		if err != nil {
			return nil, err
		}
		out["connection"] = t
	}
	if len(out) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// dashboardKeyID is an access key's ID: 24 hex digits.
var dashboardKeyID = regexp.MustCompile(`^[0-9a-fA-F]{24}$`)

// setDashboardKey sets the access key (an ID and its secret, in one PDU), or
// takes it away when v is nil. The switch encrypts the secret and never
// answers it, so the key ID is what is read back (refused-cbdkey-probe,
// .253, 4.1.9.92, 21 Dec 2026).
func (r *R) setDashboardKey(v any) (any, error) {
	id, secret := "", ""
	if v != nil {
		m, _ := v.(map[string]any)
		id, secret = strings.TrimSpace(jsOrEmpty(m["id"])), jsOrEmpty(m["secret"])
		if !dashboardKeyID.MatchString(id) {
			return nil, Fail("The access key ID must be 24 hexadecimal digits, as the dashboard shows it.")
		}
		if secret == "" {
			return nil, Fail("Enter the access key's secret.")
		}
		if len(secret) > 160 {
			return nil, Fail("The access key's secret must be up to 160 characters.")
		}
		for _, c := range secret {
			if c <= ' ' || c > '~' {
				return nil, Fail("The access key's secret must be letters, digits and symbols, with no spaces.")
			}
		}
		if secret[0] == '$' {
			return nil, Fail("The access key's secret must not start with $: the switch refuses it.")
		}
	}
	if IntIs(r.Int(fiConnect), 1) {
		return nil, Fail("Turn off the dashboard connection first: the switch does not change its access key while it is on.")
	}
	t, err := r.setOne("Access key", []SetVBAlias{OCT(fiKeyID, id), OCT(fiSecret, secret)}, func() bool {
		s, err := r.GetScalars([]KV{{"v", fiKeyID}}, 0)
		return err == nil && string(BytesOf(s["v"])) == id
	})
	if err != nil {
		if strings.Contains(err.Error(), "Probe Agent not updated") {
			return nil, Fail("The switch refused this access key. It does not take a secret with a quotation mark or question mark in it.")
		}
		return nil, err
	}
	return t, nil
}

// dashboardAddrNow is the dashboard address as the switch holds it.
func (r *R) dashboardAddrNow() ([]byte, error) {
	s, err := r.GetScalars([]KV{{"v", fiAddr}}, 0)
	if err != nil {
		return nil, Fail("The switch did not answer its dashboard address: " + err.Error())
	}
	return BytesOf(s["v"]), nil
}

// dashboardHost is a host name the dashboard address takes: letters,
// digits and hyphens in dot-separated labels of up to 63, 253 in all.
var dashboardHost = regexp.MustCompile(`^(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*$`)

// dashboardAddrBytes is the new dashboard address as the switch takes it
// over SNMP, given the address it holds now. The switch keeps whether the
// address is an IPv4 address or a name in a setting SNMP cannot reach
// (only "cbd address" sets it), so over SNMP an address changes only to
// another of the same kind: four bytes over four bytes, a name over a
// name. From no address, between the kinds, to IPv6 and to none it
// refuses (cbd-address-change-probe, .253, 4.1.9.92, 21 Dec 2026).
func dashboardAddrBytes(cur []byte, want string) ([]byte, error) {
	const cmd = " on the switch with the cbd address command"
	switch {
	case len(cur) == 0:
		return nil, Fail("The first dashboard address must be set" + cmd + ": the switch takes a change from here only once an address is set.")
	case len(cur) == 16:
		return nil, Fail("The switch holds an IPv6 dashboard address, which must be changed" + cmd + ".")
	case want == "":
		return nil, Fail("The dashboard address must be removed" + cmd + " (no cbd address): the switch refuses an empty address from here.")
	}
	ip := net.ParseIP(want)
	if ip != nil && ip.To4() == nil {
		return nil, Fail("An IPv6 dashboard address must be set" + cmd + ".")
	}
	if len(cur) == 4 {
		if ip == nil {
			return nil, Fail("The dashboard is set by IP address, so the new one must be an IPv4 address too. To use a name, set it" + cmd + ".")
		}
		v4 := ip.To4()
		if v4[0] == 0 || v4[0] >= 224 || v4[0] == 127 {
			return nil, Fail("The dashboard address must be a unicast IPv4 address.")
		}
		return []byte(v4), nil
	}
	if ip != nil {
		return nil, Fail("The dashboard is set by name, so the new one must be a name too. To use an IP address, set it" + cmd + ".")
	}
	if len(want) > 253 || !dashboardHost.MatchString(want) {
		return nil, Fail("The dashboard name must be letters, digits, hyphens and dots, up to 253 characters.")
	}
	return []byte(want), nil
}

// ClearProbeDatabase clears what the Dashboard probe has learned
// (rlFinditProbeMemoryClear).
func (r *R) ClearProbeDatabase() (M, error) {
	if err := r.SetVarbinds(I(fiClear, 1)); err != nil {
		return nil, Fail("Clear the probe database: " + err.Error())
	}
	return M{"cleared": true}, nil
}
