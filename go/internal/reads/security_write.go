package reads

import (
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

// ---- switch-security.js writes ----
//
// Each is encoded from the rows the switch made (docs/SWITCH-NOTES.md,
// "Switching security"). Nothing here saves the configuration.

var (
	secV       = "1.3.6.1.4.1.9.6.1.101"
	secIGMP    = secV + ".55.2"
	secMLD     = secV + ".55.5"
	secDHCP    = secV + ".112.1"
	secARP     = secV + ".112.3"
	secQuerier = secIGMP + ".12.1"
	secSnoopV  = secMLD + ".5.1"
	secDhcpV   = secDHCP + ".12.1"
	secDhcpT   = secDHCP + ".13.1"
	secArpList = secARP + ".5.1"
	secArpV    = secARP + ".6.1"
	secArpT    = secARP + ".7.1"
	secIPSG    = secV + ".112.2"
	secIpsgP   = secIPSG + ".5.1"
	secDOS     = secV + ".120"
	secDosKn   = secDOS + ".2.1"
	secDosMart = secDOS + ".6.1"

	secScalar = map[string]string{
		"igmpEnable":        secIGMP + ".2.0",
		"igmpQuerierEnable": secIGMP + ".13.0",
		"mldEnable":         secMLD + ".1.0",
		"dhcpEnable":        secDHCP + ".2.0",
		"dhcpFile":          secDHCP + ".3.0",
		"dhcpVerifyMac":     secDHCP + ".6.0",
		// rlIpDhcpOpt82RxOnUntrustedEnable: Option 82 Pass Through.
		"dhcpPassThrough":    secDHCP + ".9.0",
		"arpEnable":          secARP + ".2.0",
		"arpLogInterval":     secARP + ".3.0",
		"arpValidation":      secARP + ".4.0",
		"ipsgEnable":         secIPSG + ".2.0",
		"dosMode":            secDOS + ".1.0",
		"dosReservedMartian": secDOS + ".4.0",
		"dosSynFin":          secDOS + ".9.0",
		"dosSynMode":         secDOS + ".10.0",
		"dosSynThreshold":    secDOS + ".11.0",
		"dosSynRecovery":     secDOS + ".12.0",
	}
	secFamily     = map[string]int{"ipv4": 1, "ipv6": 2}
	secDosModeC   = map[string]int{"off": 3, "switch-wide": 1, "per-port": 4, "all": 2}
	secSynModeC   = map[string]int{"off": 1, "report": 2, "block": 3}
	secKnownAtk   = map[int]bool{1: true, 2: true, 3: true}
	secIPRe       = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)
	secMacSepRe   = regexp.MustCompile(`[:.-]`)
	secMacRe      = regexp.MustCompile(`^[0-9a-fA-F]{12}$`)
	secListNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
)

// jsOrEmpty is String(v || ”).
func jsOrEmpty(v any) string {
	if Truthy(v) {
		return String(v)
	}
	return ""
}

// tvOf is TV(on) for a body value: 1 when truthy, else 2.
func tvOf(on any) int { return tv(Truthy(on)) }

// setEach is setEach: one SET each, so a refused column names itself and
// leaves the others.
func (r *R) setEach(vbs []SetVBAlias) error {
	if len(vbs) == 0 {
		return Fail("Nothing to change.")
	}
	done := []string{}
	for _, vb := range vbs {
		if err := r.SetVarbinds(vb); err != nil {
			extra := ""
			if len(done) > 0 {
				extra = "; already set: " + strings.Join(done, ", ")
			}
			return Fail(err.Error() + " (" + vb.OID + extra + ")")
		}
		done = append(done, vb.OID)
	}
	return nil
}

func ipVB(oid, v string) SetVBAlias { return SetVBAlias{OID: oid, Type: 64, Value: v} }

func secCheckIP(ip any) (string, error) {
	m := secIPRe.FindStringSubmatch(strings.TrimSpace(jsOrEmpty(ip)))
	if m == nil {
		return "", Fail("The address must be an IPv4 address like 192.0.2.10.")
	}
	for _, x := range m[1:] {
		if Number(x) > 255 {
			return "", Fail("The address must be an IPv4 address like 192.0.2.10.")
		}
	}
	return strings.Join(m[1:], "."), nil
}

func secCheckMac(mac any) ([]byte, error) {
	h := secMacSepRe.ReplaceAllString(strings.TrimSpace(jsOrEmpty(mac)), "")
	if !secMacRe.MatchString(h) {
		return nil, Fail("The MAC address must be like 02:00:5e:10:00:01.")
	}
	b, _ := hex.DecodeString(h)
	return b, nil
}

func secCheckListName(name any) (string, error) {
	n := strings.TrimSpace(jsOrEmpty(name))
	if !secListNameRe.MatchString(n) {
		return "", Fail("The list name must be 1 to 32 letters, digits, dots, dashes or underscores.")
	}
	return n, nil
}

func secListIndex(name, ip string) string {
	a := []int{len(name)}
	for _, c := range []byte(name) {
		a = append(a, int(c))
	}
	return joinInts(a, ".") + "." + ip
}

func secMacOf(b []byte) string {
	p := make([]string, len(b))
	for i, x := range b {
		p[i] = hex.EncodeToString([]byte{x})
	}
	return strings.Join(p, ":")
}

func set(p M, k string) bool { return p[k] != nil }

// SetMulticast is setMulticast: any of enabled, querier, mld.
func (r *R) SetMulticast(p M) (M, error) {
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(secScalar["igmpEnable"], tvOf(p["enabled"])))
	}
	if set(p, "querier") {
		vbs = append(vbs, I(secScalar["igmpQuerierEnable"], tvOf(p["querier"])))
	}
	if set(p, "mld") {
		vbs = append(vbs, I(secScalar["mldEnable"], tvOf(p["mld"])))
	}
	if set(p, "mldQuerier") {
		vbs = append(vbs, I(mld+".8.0", tvOf(p["mldQuerier"])))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"set": p}, nil
}

// SetSnoopVlan is setSnoopVlan: snooping on one VLAN for ipv4 or ipv6.
func (r *R) SetSnoopVlan(family, vlan any, p M) (M, error) {
	f, ok := lookup(secFamily, family)
	if !ok {
		return nil, Fail("family must be ipv4 or ipv6.")
	}
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	k := strconv.Itoa(f) + "." + strconv.Itoa(v)
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(secSnoopV+".3."+k, tvOf(p["enabled"])))
	}
	if set(p, "routerLearn") {
		vbs = append(vbs, I(secSnoopV+".4."+k, tvOf(p["routerLearn"])))
	}
	if set(p, "immediateLeave") {
		vbs = append(vbs, I(secSnoopV+".34."+k, tvOf(p["immediateLeave"])))
	}
	// Last Member Query Counter: 0 follows the robustness.
	n, has, err := numberIn(p, "lastMember", 0, 7, "The last member query counter")
	if err != nil {
		return nil, err
	}
	if has {
		vbs = append(vbs, G(secSnoopV+".28."+k, n))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"family": family, "vlan": jnum(Number(vlan)), "set": p}, nil
}

// SetQuerier is setQuerier: the IGMP snooping querier on one VLAN.
func (r *R) SetQuerier(vlan any, p M) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	vs := strconv.Itoa(v)
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(secQuerier+".2."+vs, tvOf(p["enabled"])))
	}
	if set(p, "address") {
		a := "255.255.255.255"
		if !jsSame(p["address"], "") {
			if a, err = secCheckIP(p["address"]); err != nil {
				return nil, err
			}
		}
		vbs = append(vbs, ipVB(secQuerier+".4."+vs, a))
	}
	if set(p, "version") {
		n := Number(p["version"])
		if n != 2 && n != 3 {
			return nil, Fail("The querier version must be 2 or 3.")
		}
		vbs = append(vbs, I(secQuerier+".6."+vs, int(n)))
	}
	if set(p, "election") {
		vbs = append(vbs, I(secQuerier+".8."+vs, tvOf(p["election"])))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"vlan": v, "set": p}, nil
}

// SetMldQuerier is the MLD snooping querier on one VLAN: enabled, version
// (1 or 2) and election; only the keys given.
func (r *R) SetMldQuerier(vlan any, p M) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	vs := strconv.Itoa(v)
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(mldQuerier+".2."+vs, tvOf(p["enabled"])))
	}
	n, has, err := numberIn(p, "version", 1, 2, "The MLD querier version")
	if err != nil {
		return nil, err
	}
	if has {
		vbs = append(vbs, I(mldQuerier+".8."+vs, n))
	}
	if set(p, "election") {
		vbs = append(vbs, I(mldQuerier+".10."+vs, tvOf(p["election"])))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"family": "ipv6", "vlan": v, "set": p}, nil
}

// SetSecDhcp is setDhcp: DHCP snooping for the whole switch.
func (r *R) SetSecDhcp(p M) (M, error) {
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(secScalar["dhcpEnable"], tvOf(p["enabled"])))
	}
	if set(p, "verifyMac") {
		vbs = append(vbs, I(secScalar["dhcpVerifyMac"], tvOf(p["verifyMac"])))
	}
	if set(p, "passThrough") {
		vbs = append(vbs, I(secScalar["dhcpPassThrough"], tvOf(p["passThrough"])))
	}
	if set(p, "file") {
		vbs = append(vbs, I(secScalar["dhcpFile"], tvOf(p["file"])))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"set": p}, nil
}

// setRow is setRow: on makes the row with createAndGo, off destroys it.
func (r *R) setRow(statusOid string, on bool) error {
	v := RowDestroy
	if on {
		// The switch refuses createAndGo on a row it already has
		// (CommitFailed, lab-interfaces 18 Dec 2026), so turning on what is
		// already on writes nothing.
		if r.RowStatusIs(statusOid, RowActive) {
			return nil
		}
		v = RowCreateAndGo
	}
	return r.SetVarbinds(I(statusOid, v))
}

// SetDhcpVlan is setDhcpVlan.
func (r *R) SetDhcpVlan(vlan any, on bool) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	if err := r.setRow(secDhcpV+".2."+strconv.Itoa(v), on); err != nil {
		return nil, err
	}
	return M{"vlan": v, "on": on}, nil
}

func (r *R) secPortRow(table string, ifIndex any, on bool) (M, error) {
	n, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	if err := r.setRow(table+".2."+strconv.Itoa(n), on); err != nil {
		return nil, err
	}
	return M{"ifIndex": n, "on": on}, nil
}

// SetDhcpTrust is setDhcpTrust.
func (r *R) SetDhcpTrust(ifIndex any, on bool) (M, error) { return r.secPortRow(secDhcpT, ifIndex, on) }

// SetArpTrust is setArpTrust.
func (r *R) SetArpTrust(ifIndex any, on bool) (M, error) { return r.secPortRow(secArpT, ifIndex, on) }

// SetIpsgPort is setIpsgPort.
func (r *R) SetIpsgPort(ifIndex any, on bool) (M, error) { return r.secPortRow(secIpsgP, ifIndex, on) }

// SetArp is setArp: any of enabled, validation, logInterval.
func (r *R) SetArp(p M) (M, error) {
	vbs := []SetVBAlias{}
	if set(p, "enabled") {
		vbs = append(vbs, I(secScalar["arpEnable"], tvOf(p["enabled"])))
	}
	if set(p, "validation") {
		vbs = append(vbs, I(secScalar["arpValidation"], tvOf(p["validation"])))
	}
	if set(p, "logInterval") {
		n := Number(p["logInterval"])
		// 4294967295 is the MIB's value for "never log".
		if !isWhole(n) || n < 0 || (n > 86400 && n != 4294967295) {
			return nil, Fail("The log interval is 0 to 86400 seconds.")
		}
		vbs = append(vbs, G(secScalar["arpLogInterval"], int(n)))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"set": p}, nil
}

// SetArpVlan is setArpVlan: on (true, false or nil) and list.
func (r *R) SetArpVlan(vlan, on, listIn any) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	vs := strconv.Itoa(v)
	var list any
	if listIn != nil {
		if jsSame(listIn, "") {
			list = ""
		} else {
			n, err := secCheckListName(listIn)
			if err != nil {
				return nil, err
			}
			list = n
		}
	}
	st := secArpV + ".3." + vs
	if on == false {
		if err := r.setRow(st, false); err != nil {
			return nil, err
		}
		return M{"vlan": v, "on": false}, nil
	}
	if on == true {
		vbs := []SetVBAlias{I(st, RowCreateAndGo)}
		if Truthy(list) {
			vbs = append(vbs, OCT(secArpV+".2."+vs, list.(string)))
		}
		if err := r.SetVarbinds(vbs...); err != nil {
			return nil, err
		}
		return M{"vlan": v, "on": true, "list": list}, nil
	}
	if list == nil {
		return nil, Fail("Nothing to change.")
	}
	if list == "" {
		// The switch refuses an empty name, so the list is cleared by making
		// the row again without one: destroy, then createAndGo.
		if err := r.setRow(st, false); err != nil {
			return nil, err
		}
		if err := r.SetVarbinds(I(st, RowCreateAndGo)); err != nil {
			return nil, err
		}
		return M{"vlan": v, "list": ""}, nil
	}
	if err := r.SetVarbinds(OCT(secArpV+".2."+vs, list.(string))); err != nil {
		return nil, err
	}
	return M{"vlan": v, "list": list}, nil
}

// AddArpListEntry is addArpListEntry.
func (r *R) AddArpListEntry(name, ip, mac any) (M, error) {
	n, err := secCheckListName(name)
	if err != nil {
		return nil, err
	}
	a, err := secCheckIP(ip)
	if err != nil {
		return nil, err
	}
	m, err := secCheckMac(mac)
	if err != nil {
		return nil, err
	}
	k := secListIndex(n, a)
	if err := r.SetVarbinds(I(secArpList+".4."+k, RowCreateAndGo), OCT(secArpList+".3."+k, m)); err != nil {
		return nil, err
	}
	return M{"name": n, "ip": a, "mac": secMacOf(m)}, nil
}

// RemoveArpListEntry is removeArpListEntry.
func (r *R) RemoveArpListEntry(name, ip any) (M, error) {
	n, err := secCheckListName(name)
	if err != nil {
		return nil, err
	}
	a, err := secCheckIP(ip)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(secArpList+".4."+secListIndex(n, a), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"name": n, "ip": a}, nil
}

// SetIpsg is setIpsg.
func (r *R) SetIpsg(on bool) (M, error) {
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(secScalar["ipsgEnable"], v)); err != nil {
		return nil, err
	}
	return M{"enabled": on}, nil
}

// SetIpsgRetry is Binding Database's Insert Inactive: how often the switch
// tries again to put a binding in the hardware that had no room, 10 to 600
// seconds, or 0 for Never.
func (r *R) SetIpsgRetry(sec any) (M, error) {
	n, err := intIn(sec, 0, 600, "The retry frequency (seconds)")
	if err != nil {
		return nil, err
	}
	if n > 0 && n < 10 {
		return nil, Fail("The retry frequency (seconds) must be 10 to 600, or 0 for never.")
	}
	return r.setNumbers(M{}, nil, I(secIPSG+".4.0", n))
}

// RetryIpsg is Binding Database's Retry Now (the object always reads 0).
func (r *R) RetryIpsg() (M, error) {
	if err := r.SetVarbinds(I(secIPSG+".3.0", 1)); err != nil {
		return nil, err
	}
	return M{"retried": true}, nil
}

func ipNum(a string) uint32 {
	var n uint32
	for _, x := range strings.Split(a, ".") {
		n = n*256 + uint32(Number(x))
	}
	return n
}

// CheckMask is checkMask: a network mask.
func CheckMask(mask any) (string, error) {
	m, err := secCheckIP(mask)
	if err != nil {
		return "", err
	}
	inv := ^ipNum(m)
	if inv&(inv+1) != 0 {
		return "", Fail("The mask must be a network mask like 255.255.255.0.")
	}
	return m, nil
}

// RangeHolds is rangeHolds: whether ip/mask holds a.
func RangeHolds(ip, mask, a string) bool {
	m := ipNum(mask)
	return ipNum(ip)&m == ipNum(a)&m
}

func intIn(v any, lo, hi int, what string) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, Fail(what + " is " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), nil
}

// lookup is map[key] for a body value used as an object key (String(v)).
func lookup(m map[string]int, v any) (int, bool) {
	k, ok := v.(string)
	if !ok {
		k = String(v)
	}
	n, ok := m[k]
	return n, ok
}

// SetDos is setDos: any of mode, reservedMartian, synFin, synMode,
// synThreshold, synRecovery.
func (r *R) SetDos(p M) (M, error) {
	vbs := []SetVBAlias{}
	if set(p, "mode") {
		c, ok := lookup(secDosModeC, p["mode"])
		if !ok {
			return nil, Fail("mode must be off, switch-wide, per-port or all.")
		}
		vbs = append(vbs, I(secScalar["dosMode"], c))
	}
	if set(p, "reservedMartian") {
		if err := r.needDosOn(p["mode"]); err != nil {
			return nil, err
		}
		vbs = append(vbs, I(secScalar["dosReservedMartian"], tvOf(p["reservedMartian"])))
	}
	if set(p, "synFin") {
		vbs = append(vbs, I(secScalar["dosSynFin"], tvOf(p["synFin"])))
	}
	if set(p, "synMode") {
		c, ok := lookup(secSynModeC, p["synMode"])
		if !ok {
			return nil, Fail("synMode must be off, report or block.")
		}
		vbs = append(vbs, I(secScalar["dosSynMode"], c))
	}
	if set(p, "synThreshold") {
		n, err := intIn(p["synThreshold"], 1, 65535, "The SYN threshold")
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(secScalar["dosSynThreshold"], n))
	}
	if set(p, "synRecovery") {
		n, err := intIn(p["synRecovery"], 1, 65535, "The recovery time")
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(secScalar["dosSynRecovery"], n))
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"set": p}, nil
}

// needDosOn is needDosOn: .253 answers GeneralError to a known attack, a new
// dropped range and the reserved-address check while DoS prevention is off.
func (r *R) needDosOn(mode any) error {
	if mode != nil && !jsSame(mode, "off") {
		return nil
	}
	if mode == nil {
		s, err := r.GetScalars([]KV{{"m", secScalar["dosMode"]}}, 0)
		if err != nil {
			return err
		}
		if !jsSame(Num(s["m"]), 3.0) {
			return nil
		}
	}
	return Fail("Turn DoS prevention on first: the switch only takes this while it is on.")
}

// SetKnownAttack is setKnownAttack.
func (r *R) SetKnownAttack(id any, on bool) (M, error) {
	n := Number(id)
	if !isWhole(n) || !secKnownAtk[int(n)] {
		return nil, Fail("attack must be 1, 2 or 3.")
	}
	if err := r.needDosOn(nil); err != nil {
		return nil, err
	}
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(secDosKn+".2."+strconv.Itoa(int(n)), v)); err != nil {
		return nil, err
	}
	return M{"attack": int(n), "on": on}, nil
}

// AddMartian is addMartian: refused when the range holds one of own (this
// app's own addresses).
func (r *R) AddMartian(ip, mask any, own []string) (M, error) {
	a, err := secCheckIP(ip)
	if err != nil {
		return nil, err
	}
	m, err := CheckMask(mask)
	if err != nil {
		return nil, err
	}
	for _, x := range own {
		if RangeHolds(a, m, x) {
			return nil, Fail("That range holds " + x + ", this app’s own address, so the switch would drop the app’s packets. Not added.")
		}
	}
	if err := r.needDosOn(nil); err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(secDosMart+".1."+a+"."+m, RowCreateAndGo)); err != nil {
		return nil, err
	}
	return M{"ip": a, "mask": m}, nil
}

// RemoveMartian is removeMartian.
func (r *R) RemoveMartian(ip, mask any) (M, error) {
	a, err := secCheckIP(ip)
	if err != nil {
		return nil, err
	}
	m, err := CheckMask(mask)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(secDosMart+".1."+a+"."+m, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"ip": a, "mask": m}, nil
}

// dhcpBindIndex is a DHCP snooping binding's index: VLAN, then the MAC's
// six octets.
func dhcpBindIndex(vlan int, mac []byte) string {
	a := []int{vlan}
	for _, x := range mac {
		a = append(a, int(x))
	}
	return joinInts(a, ".")
}

// AddDhcpBinding is DHCP Snooping Binding Database's Add: vlan, mac, ip,
// ifIndex, kind (static or dynamic) and, for dynamic, leaseSec (null or
// absent: infinite). The read-back of the binding table decides.
func (r *R) AddDhcpBinding(p M) (M, error) {
	vlan := Number(p["vlan"])
	if !isWhole(vlan) || vlan < 1 || vlan > 4094 {
		return nil, Fail("The VLAN is 1 to 4094.")
	}
	mac, err := secCheckMac(p["mac"])
	if err != nil {
		return nil, err
	}
	ip, err := secCheckIP(p["ip"])
	if err != nil {
		return nil, err
	}
	ifx, err := checkPortOrLag(p["ifIndex"])
	if err != nil {
		return nil, err
	}
	kind := Text(p["kind"])
	if kind == "" {
		kind = "static"
	}
	lease := int64(0xFFFFFFFF)
	typ := 3
	switch kind {
	case "static":
	case "dynamic":
		typ = 1
		if p["leaseSec"] != nil {
			n := Number(p["leaseSec"])
			if !isWhole(n) || n < 10 || n > 4294967294 {
				return nil, Fail("The lease time is 10 to 4294967294 seconds.")
			}
			lease = int64(n)
		}
	default:
		return nil, Fail("kind must be static or dynamic.")
	}
	ix := dhcpBindIndex(int(vlan), mac)
	at := func(c int) string { return binding + "." + strconv.Itoa(c) + "." + ix }
	cols := []SetVBAlias{I(at(3), typ), {OID: at(4), Type: 66, Value: lease}, {OID: at(5), Type: 64, Value: ip}, I(at(6), ifx)}
	forms := []Form{
		{"createAndGo with type, lease, address and port", [][]SetVBAlias{append([]SetVBAlias{I(at(7), RowCreateAndGo)}, cols...)}},
		{"createAndWait, columns, then active", [][]SetVBAlias{{I(at(7), RowCreateAndWait)}, cols, {I(at(7), RowActive)}}},
	}
	if typ == 3 {
		st := func(c int) string { return dhcpSnoop + ".10.1." + strconv.Itoa(c) + "." + ix }
		forms = append(forms, Form{"the static binding table", [][]SetVBAlias{{I(st(5), RowCreateAndGo), {OID: st(3), Type: 64, Value: ip}, I(st(4), ifx)}}})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		got, err := r.GetScalars([]KV{{"ip", at(5)}, {"port", at(6)}}, 0)
		if err != nil {
			return false, nil
		}
		return ipOf(got["ip"]) == ip && int(Number(got["port"])) == ifx, nil
	}, func() { _ = r.SetVarbinds(I(at(7), RowDestroy)) }, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["vlan"], out["mac"], out["ip"], out["ifIndex"], out["kind"] = int(vlan), secMacOf(mac), ip, ifx, kind
	return out, nil
}

// DeleteDhcpSnoopBinding deletes one DHCP snooping binding (and its static
// row, when it has one).
func (r *R) DeleteDhcpSnoopBinding(p M) (M, error) {
	vlan := Number(p["vlan"])
	if !isWhole(vlan) || vlan < 1 || vlan > 4094 {
		return nil, Fail("The VLAN is 1 to 4094.")
	}
	mac, err := secCheckMac(p["mac"])
	if err != nil {
		return nil, err
	}
	ix := dhcpBindIndex(int(vlan), mac)
	_ = r.SetVarbinds(I(dhcpSnoop+".10.1.5."+ix, RowDestroy))
	err = r.SetVarbinds(I(binding+".7."+ix, RowDestroy))
	if v := r.GetInt(binding + ".7." + ix); v != nil {
		if err != nil {
			return nil, err
		}
		return nil, Fail("The switch kept the binding.")
	}
	return M{"ok": true, "vlan": int(vlan), "mac": secMacOf(mac)}, nil
}

// ClearDhcpBindings is Clear Dynamic: rlIpDhcpSnoopClearAction clearNow.
func (r *R) ClearDhcpBindings() (M, error) {
	if err := r.SetVarbinds(I(dhcpSnoop+".4.0", 2)); err != nil {
		return nil, err
	}
	return M{"ok": true}, nil
}
