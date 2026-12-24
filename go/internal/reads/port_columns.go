package reads

import (
	"strconv"
	"strings"
)

// The rest of the switch's own port tables: Port Settings, LAG Settings,
// Port Authentication, Host and Session Authentication, LLDP Port Settings,
// Green Ethernet and PoE Settings, and the settings their Edit dialogs add.
// docs/SWITCH-NOTES.md, "Port table columns of 2.129".

const (
	ifTrapCol    = "1.3.6.1.2.1.31.1.1.1" // ifLinkUpDownTrapEnable is column 14
	dot1xAuthCfg = "1.0.8802.1.1.1.1.2.1.1"
	dot1xPortCfg = V + ".95.10.1"
	// dot1xPaePortReauthenticate: true signs the port's devices in again
	// now; it always reads false.
	dot1xReauthNow = "1.0.8802.1.1.1.1.1.2.1.5"
	// The port as a supplicant: the credential it signs in to the switch
	// above it with, and its own timers. The two of the IEEE table are the
	// page's EAP Max Retries and Supplicant Held Timeout by their defaults
	// (2 and 60), which no other object of the port has.
	dot1xSuppCfg = V + ".95.34.1"
	dot1xSuppPae = "1.3.111.2.802.1.1.15.1.4.1.1"
	lldpMgmtMode = V + ".110.1.1.6.1"
	eeeLldp      = V + ".149.3.1"
)

var (
	duplexOper  = map[int]string{1: "half", 2: "full"}
	onOffOper   = map[int]string{1: "on", 2: "off"}
	flowOper    = map[int]string{1: "on", 2: "off", 3: "enabledRx", 4: "enabledTx"}
	portTypes   = map[int]string{1: "10M", 2: "100M", 3: "1000M", 4: "2500M", 5: "5G", 6: "10G", 7: "20G", 8: "40G", 9: "100G"}
	paeStates   = map[int]string{1: "initialize", 2: "disconnected", 3: "connecting", 4: "authenticating", 5: "authenticated", 6: "aborting", 7: "held", 8: "forceAuthorized", 9: "forceUnauthorized", 10: "restart"}
	dot1xDir    = map[int]string{1: "in", 2: "both"}
	mgmtAdvert  = map[int]string{0: "manual", 1: "none", 2: "auto"}
	transceiver = map[int]string{1: "copper", 2: "fiber", 3: "comboCopper", 4: "comboFiber"}
)

// readLinks is what Port Settings and LAG Settings show of each port and
// port channel beside its state and speed.
func (r *R) readLinks(ifs []int) L {
	traps := map[int]any{}
	for _, w := range orEmpty(r.GetRows(ifTrapCol, []int{14}, Keys(ifs))) {
		traps[w.Index[0]] = Truth(w.Cols[14])
	}
	ranges := r.readPortTimeRanges()
	out := L{}
	for _, w := range orEmpty(r.GetRows(swIf, []int{4, 7, 10, 17, 18}, Keys(ifs))) {
		out = append(out, M{
			"ifIndex": w.Index[0], "trap": traps[w.Index[0]],
			"duplex": NamedOrNil(duplexOper, orNone(w.Cols[4])), "medium": NamedOrNil(transceiver, orNone(w.Cols[7])),
			"type":    NamedOrNil(portTypes, orNone(w.Cols[10])),
			"flow":    NamedOrNil(flowOper, orNone(w.Cols[17])),
			"autoneg": NamedOrNil(onOffOper, orNone(w.Cols[18])),
			// Time Range: the port is up only inside it.
			"timeRange": ranges[w.Index[0]]["name"], "timeRangeActive": ranges[w.Index[0]]["active"],
		})
	}
	return out
}

// orNone keeps a value the switch did not give from reading as a number.
func orNone(v any) any {
	if v == nil {
		return -1
	}
	return v
}

// radiusVlanOf is Port Authentication's RADIUS VLAN Assignment: off, or on
// and what happens when the RADIUS server names no VLAN: the device is
// refused (reject), or stays in the port's own VLAN (static).
func radiusVlanOf(on, vid any) any {
	switch {
	case on == nil:
		return nil
	case Number(on) != 1:
		return "disable"
	case vid != nil && Number(vid) != 0:
		return "static"
	}
	return "reject"
}

// readDot1xPorts is Port Authentication and Host and Session Authentication.
func (r *R) readDot1xPorts(front []int) L {
	std := map[int]map[int]any{}
	for _, w := range orEmpty(r.GetRows(dot1xAuthCfg, []int{1, 7, 8, 9, 10, 11, 12, 13}, Keys(front))) {
		std[w.Index[0]] = w.Cols
	}
	host := map[int]map[int]any{}
	for _, w := range orEmpty(r.GetRows(swIf, []int{31, 33, 35, 36}, Keys(front))) {
		host[w.Index[0]] = w.Cols
	}
	supp, suppPae := map[int]map[int]any{}, map[int]map[int]any{}
	for _, w := range orEmpty(r.GetRows(dot1xSuppCfg, []int{1, 2}, Keys(front))) {
		supp[w.Index[0]] = w.Cols
	}
	for _, w := range orEmpty(r.GetRows(dot1xSuppPae, []int{4, 5}, Keys(front))) {
		suppPae[w.Index[0]] = w.Cols
	}
	out := L{}
	for _, w := range orEmpty(r.GetRows(dot1xPortCfg, []int{2, 4, 5, 6, 7, 8, 9, 11, 14}, Keys(front))) {
		p := w.Index[0]
		a, h := std[p], host[p]
		out = append(out, M{
			"ifIndex": p, "direction": Named(dot1xDir, w.Cols[14]), "radiusVlan": radiusVlanOf(w.Cols[2], w.Cols[6]),
			"openAccess": Truth(w.Cols[11]), "reauth": Truth(a[13]), "reauthSec": Num(a[12]), "state": Named(paeStates, a[1]),
			"timeRange": textOrNil(w.Cols[4]), "timeRangeActive": Truth(w.Cols[5]),
			"maxLogins": Num(w.Cols[8]), "silenceSec": Num(w.Cols[9]), "maxHosts": Num(w.Cols[7]),
			"quietSec": Num(a[7]), "txSec": Num(a[8]), "maxReq": Num(a[11]), "suppSec": Num(a[9]), "serverSec": Num(a[10]),
			"credential": Text(supp[p][1]), "eapTimeoutSec": Num(supp[p][2]), "eapRetries": Num(suppPae[p][5]), "heldSec": Num(suppPae[p][4]),
			"violation": Named(lockAction, h[31]), "violationTrap": Truth(h[33]), "violationTrapSec": Num(h[36]), "violations": Num(h[35]),
		})
	}
	return out
}

// SetDot1xPort is the Edit dialogs of Port Authentication and of Host and
// Session Authentication; only the keys given.
func (r *R) SetDot1xPort(p M) (M, error) {
	ifx, err := checkFront(p["ifIndex"])
	if err != nil {
		return nil, err
	}
	at := "." + strconv.Itoa(ifx)
	std := func(c int) string { return dot1xAuthCfg + "." + strconv.Itoa(c) + at }
	rl := func(c int) string { return dot1xPortCfg + "." + strconv.Itoa(c) + at }
	sw := func(c int) string { return swIf + "." + strconv.Itoa(c) + at }
	var vbs []SetVBAlias
	if is(p, "direction") {
		n := keyOfName(dot1xDir, p["direction"])
		if n == 0 {
			return nil, Fail("The control direction must be both or in.")
		}
		vbs = append(vbs, I(rl(14), n))
	}
	if is(p, "openAccess") {
		vbs = append(vbs, I(rl(11), tvOf(p["openAccess"])))
	}
	if is(p, "reauth") {
		vbs = append(vbs, I(std(13), tvOf(p["reauth"])))
	}
	if is(p, "violation") {
		n := keyOfName(lockAction, p["violation"])
		if n == 0 {
			return nil, Fail("The action on violation must be discard, forward or shutdown.")
		}
		vbs = append(vbs, I(sw(31), n))
	}
	if is(p, "violationTrap") {
		vbs = append(vbs, I(sw(33), tvOf(p["violationTrap"])))
	}
	for _, k := range []struct {
		key    string
		lo, hi int
		what   string
	}{{"maxLogins", 3, 10, "The maximum WBA login attempts"}, {"silenceSec", 60, 65535, "The WBA silence period (seconds)"}, {"maxHosts", 1, 2147483647, "The maximum number of hosts"}} {
		// 0 is the page's Infinite.
		if is(p, k.key) && Number(p[k.key]) != 0 {
			if _, _, err := numberIn(p, k.key, k.lo, k.hi, k.what); err != nil {
				return nil, err
			}
		}
	}
	fields := []scalarField{
		{"reauthSec", std(12), 300, 2147483647, "The reauthentication period (seconds)"},
		{"maxLogins", rl(8), 0, 10, "The maximum WBA login attempts"},
		{"silenceSec", rl(9), 0, 65535, "The WBA silence period (seconds)"},
		{"maxHosts", rl(7), 0, 2147483647, "The maximum number of hosts"},
		{"quietSec", std(7), 10, 65535, "The quiet period (seconds)"},
		{"txSec", std(8), 1, 65535, "The resending EAP period (seconds)"},
		{"maxReq", std(11), 1, 10, "The maximum EAP requests"},
		{"suppSec", std(9), 1, 65535, "The supplicant timeout (seconds)"},
		{"serverSec", std(10), 1, 65535, "The server timeout (seconds)"},
		{"eapRetries", dot1xSuppPae + ".5" + at, 1, 10, "The EAP max retries"},
		{"eapTimeoutSec", dot1xSuppCfg + ".2" + at, 1, 65535, "The EAP timeout (seconds)"},
		{"heldSec", dot1xSuppPae + ".4" + at, 1, 65535, "The supplicant held timeout (seconds)"},
		{"violationTrapSec", sw(36), 1, 1000000, "The trap frequency (seconds)"},
	}
	// The time range and the credential go out before the numbers, so
	// everything is checked first.
	if err := checkNumbers(p, fields); err != nil {
		return nil, err
	}
	timeRange := strings.TrimSpace(jsOrEmpty(p["timeRange"]))
	if timeRange != "" && r.timeRangeNamed(timeRange) == nil {
		return nil, Fail("There is no time range named " + timeRange + ".")
	}
	credential := strings.TrimSpace(jsOrEmpty(p["credential"]))
	if credential != "" && !r.credentialNamed(credential) {
		return nil, Fail("There is no credential named " + credential + ".")
	}
	again := Truthy(p["reauthNow"])
	if again && len(p) == 2 {
		if err := r.SetVarbinds(I(dot1xReauthNow+at, 1)); err != nil {
			return nil, err
		}
		return M{"ifIndex": ifx, "via": "one SET", "refused": L{}}, nil
	}
	// Time Range: the port authenticates only inside it; empty for none.
	if _, ok := p["timeRange"]; ok {
		if err := r.SetVarbinds(OCT(rl(4), timeRange)); err != nil {
			return nil, err
		}
		if len(p) == 2 {
			return M{"ifIndex": ifx, "via": "one SET", "refused": L{}}, nil
		}
	}
	// Supplicant: the port signs in with this credential; empty for off.
	if _, ok := p["credential"]; ok {
		if err := r.setPortCredential(ifx, credential); err != nil {
			return nil, err
		}
		if len(p) == 2 {
			return M{"ifIndex": ifx, "via": "one SET", "refused": L{}}, nil
		}
	}
	m, err := r.setNumbers(p, fields, vbs...)
	if err != nil {
		return nil, err
	}
	if again {
		if err := r.SetVarbinds(I(dot1xReauthNow+at, 1)); err != nil {
			return nil, err
		}
	}
	m["ifIndex"] = ifx
	return m, nil
}

// credentialNames are the Supplicant Credentials' names.
func (r *R) credentialNames() L {
	out := L{}
	rows, _ := r.WalkColumns(suppActive, []int{2})
	for _, w := range rows {
		if name, _, ok := lenString(w.Index, 0); ok {
			out = append(out, name)
		}
	}
	return out
}

func (r *R) credentialNamed(name string) bool {
	for _, x := range r.credentialNames() {
		if x == name {
			return true
		}
	}
	return false
}

// setPortCredential makes a port sign in to the switch above it with a
// credential of the Supplicant Credentials page, or with none.
func (r *R) setPortCredential(ifx int, name string) error {
	oid := dot1xSuppCfg + ".1." + strconv.Itoa(ifx)
	was := Text(r.valueOf(oid))
	_, err := r.TryForms([]Form{{"the credential's name", [][]SetVBAlias{{OCT(oid, name)}}}}, func() (bool, error) {
		return Text(r.valueOf(oid)) == name, nil
	}, r.UndoPDU(OCT(oid, was)), false)
	return err
}

// SetLldpPortExtras is LLDP Port Settings' SNMP Notification and its
// management address Advertisement Mode (auto or none: a manual address
// needs the address too, which this app does not write).
func (r *R) SetLldpPortExtras(ifIndex any, p M) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	at := "." + strconv.Itoa(ifx)
	var vbs []SetVBAlias
	if is(p, "lldpNotify") {
		vbs = append(vbs, I(lldpPorts+".3"+at, tvOf(p["lldpNotify"])))
	}
	if is(p, "lldpMgmt") {
		n := keyOfName(mgmtAdvert, p["lldpMgmt"])
		if n == 0 {
			return nil, Fail("The management address must be sent as auto or none.")
		}
		vbs = append(vbs, I(lldpMgmtMode+".2"+at, n))
	}
	if is(p, "eeeLldp") {
		vbs = append(vbs, I(eeeLldp+".1"+at, tvOf(p["eeeLldp"])))
	}
	m, err := r.setNumbers(M{}, nil, vbs...)
	if err != nil {
		return nil, err
	}
	m["ifIndex"] = ifx
	return m, nil
}

// firstVlanIf is VLAN 1's ifIndex; a VLAN's is 99999 more than its number.
const firstVlanIf = 100000

// readVlanTraps is VLAN Settings' Link Status SNMP Traps, by VLAN.
func (r *R) readVlanTraps() L {
	ids, _ := r.switchVlans()
	ifs := make([]int, len(ids))
	for i, v := range ids {
		ifs[i] = firstVlanIf + v - 1
	}
	out := L{}
	for _, w := range orEmpty(r.GetRows(ifTrapCol, []int{14}, Keys(ifs))) {
		if w.Cols[14] != nil {
			out = append(out, M{"vlan": w.Index[0] - firstVlanIf + 1, "ifIndex": w.Index[0], "on": Truth(w.Cols[14])})
		}
	}
	return out
}
