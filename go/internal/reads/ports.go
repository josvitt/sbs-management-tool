package reads

import (
	"encoding/hex"
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// switch-ports.js: the port features read (readPorts) and one port's error
// counters (readPortErrors).

const (
	peth          = "1.3.6.1.2.1.105.1.1.1"
	rlPeth        = V + ".108.1.1"
	btPorts       = V + ".151.1.1"
	swIf          = V + ".43.1.1"
	storm         = V + ".77.12.1"
	errdis        = V + ".128"
	lldpConfig    = "1.0.8802.1.1.2.1.1"
	lldpPorts     = lldpConfig + ".6.1"
	lldpDot3Ports = "1.0.8802.1.1.2.1.5.4623.1.1.1.1"
	// LLDP Port Settings' 802.1 items (LLDP-EXT-DOT1-MIB): the PVID per
	// port, the VLAN names per port and VLAN, the protocols per port.
	lldpDot1Port     = "1.0.8802.1.1.2.1.5.32962.1.1.1.1"
	lldpDot1Vlan     = "1.0.8802.1.1.2.1.5.32962.1.1.2.1"
	lldpDot1Proto    = "1.0.8802.1.1.2.1.5.32962.1.1.4.1"
	lldpDot1LocProto = "1.0.8802.1.1.2.1.5.32962.1.2.4.1"
	lldpMedPorts     = "1.0.8802.1.1.2.1.5.1.1.1.2.1"
	cdpIf            = "1.3.6.1.4.1.9.9.23.1.1.1.1"
	lldpMedLoc       = "1.0.8802.1.1.2.1.5.1.1.2.9.1"
	// lldpXMedFastStartRepeatCount (LLDP-EXT-MED-MIB, under the arc the
	// C1300 uses for LLDP-MED; docs/SWITCH-NOTES.md "What LLDP sends").
	lldpMedFastStart = "1.0.8802.1.1.2.1.5.1.1.1.3.0"
	eeePorts         = V + ".149.2.1"
	spanDest         = V + ".219.2.1"
	spanSrc          = V + ".219.3.1"
	// rlRspanRemoteVlan (CISCOSB-vlan): the VLAN that carries RSPAN copies
	// between switches, 0 for none (docs/SWITCH-NOTES.md, "RSPAN VLAN").
	rspanVlan = V + ".48.73.0"
	// dot1qVlanStaticRowStatus: a VLAN in the VLAN database answers it.
	vlanStaticRowStatus = "1.3.6.1.2.1.17.7.1.4.3.1.5"
	phyGet              = V + ".90.1.2.1"
	lbd                 = V + ".127"
	lbdPorts            = lbd + ".4.1"
	jumbo               = V + ".91"
	protectedT          = V + ".132.1.1"
	udld                = V + ".218"
	udldPorts           = udld + ".1.1"
	green               = V + ".134"
	greenPorts          = green + ".8.1"
	dot3                = "1.3.6.1.2.1.10.7.2.1"
	// dot3adAggPortTable (IEEE8023-LAG-MIB): each port's LACP port priority
	// (15) and actor admin state (20, bit 1 = short LACP timeout).
	lacpPorts = "1.2.840.10006.300.43.1.2.1.1"
	// dot1qPortVlanTable, by bridge port, which is the ifIndex on these
	// switches: 2 acceptable frame types, 3 ingress filtering.
	vlanPortTable = "1.3.6.1.2.1.17.7.1.4.5.1"
	// Interface Settings' Ethertype Tagging, per ifIndex
	// (vlanMappingTunnelNniPortConfigEthTypeValue; DEFVAL 8100, and .253
	// reads 0 for the default).
	portEthertype = V + ".48.76.1"
	// vlanMappingEthType: Global Ethertype Tagging.
	globalEthertype = V + ".48.74.0"
	lacpSysPrio     = V + ".65.11.0"
	queueStats      = V + ".233.2.1"
)

var portScalars = []KV{
	{"rspanVlan", rspanVlan},
	{"errdisInterval", errdis + ".1.0"},
	{"lldp", V + ".110.1.1.1.0"},
	{"lldpTxInterval", lldpConfig + ".1.0"},
	{"lldpHoldMultiplier", lldpConfig + ".2.0"},
	{"lldpReinitDelay", lldpConfig + ".3.0"},
	{"lldpTxDelay", lldpConfig + ".4.0"},
	{"lldpNotifyInterval", lldpConfig + ".5.0"},
	{"lldpFrames", V + ".110.1.1.3.0"},
	{"lldpChassisId", V + ".110.1.1.5.0"},
	{"lldpMedFastStart", lldpMedFastStart},
	{"cdp", "1.3.6.1.4.1.9.9.23.1.3.1.0"},
	// The rest of the CDP Properties page (CISCO-CDP-MIB cdpGlobal and
	// CISCOSB-CDP-MIB rlCdp, vendor .137).
	{"cdpTxRate", "1.3.6.1.4.1.9.9.23.1.3.2.0"},
	{"cdpHoldTime", "1.3.6.1.4.1.9.9.23.1.3.3.0"},
	{"cdpIdFormat", "1.3.6.1.4.1.9.9.23.1.3.7.0"},
	{"cdpVersion", V + ".137.1.0"},
	{"cdpSource", V + ".137.2.0"},
	{"cdpFrames", V + ".137.9.0"},
	{"cdpVoiceAdvert", V + ".137.17.0"},
	{"cdpValidate", V + ".137.18.0"},
	{"cdpLogVoice", V + ".137.14.0"},
	{"cdpLogNative", V + ".137.15.0"},
	{"cdpLogDuplex", V + ".137.13.0"},
	{"eee", V + ".149.1.0"},
	{"lbd", lbd + ".1.0"},
	{"lbdInterval", lbd + ".2.0"},
	{"lbdMode", lbd + ".3.0"},
	{"linkFlap", linkFlap},
	{"jumboNow", jumbo + ".1.0"},
	{"jumboAfterRestart", jumbo + ".2.0"},
	{"udldMode", udld + ".3.0"},
	{"udldMessageTime", udld + ".4.0"},
	{"greenEnergyDetect", green + ".1.0"},
	{"greenShortReach", green + ".2.0"},
	{"greenPowerNowMw", green + ".3.0"},
	{"greenPowerWithoutMw", green + ".4.0"},
	{"greenSavedWh", green + ".5.0"},
	// rlGreenEthMaskLedStatus: the Green Ethernet Properties page's Port LEDs.
	{"greenLeds", green + ".10.0"},
	{"globalEthertype", globalEthertype},
	// rlDot3adAggLacpSystemPriority: the LACP page's system priority.
	{"lacpSystemPriority", lacpSysPrio},
}

var (
	lldpTlvBasic = []string{"portDesc", "sysName", "sysDesc", "sysCap"}
	lldpTlvDot3  = []string{"macPhy", "power", "linkAggregation", "maxFrameSize"}
	lldpTlvMed   = []string{"capabilities", "networkPolicy", "location", "extendedPSE", "extendedPD", "inventory"}

	civicTypes = []struct {
		name string
		t    int
	}{{"state", 1}, {"county", 2}, {"city", 3}, {"district", 4}, {"street", 6}, {"streetSuffix", 18}, {"number", 19},
		{"numberSuffix", 20}, {"landmark", 21}, {"extra", 22}, {"name", 23}, {"postcode", 24}, {"building", 25},
		{"unit", 26}, {"floor", 27}, {"room", 28}}

	poePriority  = map[int]string{1: "critical", 2: "high", 3: "low"}
	btDetect     = map[int]string{1: "disabled", 2: "searching", 3: "deliveringPower", 4: "fault"}
	btClass      = map[int]string{1: "none", 2: "1", 3: "2", 4: "3", 5: "4", 6: "5", 7: "6", 8: "7", 9: "8"}
	btMethod     = map[int]string{1: "regular", 2: "autoclass"}
	poeDetect    = map[int]string{1: "disabled", 2: "searching", 3: "deliveringPower", 4: "fault", 5: "test", 6: "otherFault"}
	poeNegOwner  = map[int]string{0: "none", 1: "cdp", 2: "lldp", 3: "cdpExpired", 4: "lldpExpired"}
	poeType      = map[int]string{1: "none", 2: "poe", 3: "poeplus", 4: "poe60w", 5: "poeBTtype3", 6: "poeBTtype4", 7: "poeBTtype32pair"}
	lockAction   = map[int]string{1: "discard", 2: "forward", 3: "shutdown"}
	stormUnit    = map[int]string{1: "kbps", 2: "percent"}
	stormAction  = map[int]string{1: "none", 2: "trap", 3: "shutdown", 4: "trapAndShutdown"}
	lockMode     = map[int]string{1: "disabled", 2: "dynamic", 3: "secure-permanent", 4: "secure-delete-on-reset"}
	lldpAdmin    = map[int]string{1: "txOnly", 2: "rxOnly", 3: "txAndRx", 4: "disabled"}
	errCauses    = map[int]string{1: "loopback-detection", 2: "port-security", 3: "dot1x-src-address", 4: "acl-deny", 5: "stp-bpdu-guard", 6: "stp-loopback-guard", 7: "pcb-overheat", 8: "udld", 9: "storm-control", 10: "link-flapping", 11: "link-state-group"}
	reflector    = map[int]string{1: "span", 2: "rspan-start", 3: "rspan-final"}
	spanPortType = map[int]string{1: "monitor-only", 2: "network"}
	srcType      = map[int]string{1: "port", 2: "vlan", 3: "flow", 4: "remote-vlan"}
	direction    = map[int]string{1: "rx", 2: "tx", 3: "both"}
	phyType      = map[int]string{2: "cableStatus", 3: "cableFault", 4: "cableLength", 13: "pair1", 14: "pair2", 15: "pair3", 16: "pair4",
		17: "polarity1", 18: "polarity2", 19: "polarity3", 20: "polarity4", 21: "skew1", 22: "skew2", 23: "skew3", 24: "skew4"}
	traffic     = map[int]string{1: "broadcast", 2: "multicastRegistered", 3: "multicastUnregistered", 4: "multicastAll", 5: "unknownUnicast", 6: "all"}
	cdpFrames   = map[int]string{1: "filtering", 2: "bridging", 3: "flooding"}
	cdpVersion  = map[int]string{1: "v1", 2: "v2"}
	cdpIdFormat = map[int]string{1: "serialNumber", 2: "mac", 3: "hostName"}
	lbdMode     = map[int]string{1: "source-mac-addr", 2: "base-mac-addr", 3: "broadcast-mac-addr", 4: "predefined-multicast-mac-addr", 5: "user-defined-mac-addr"}
	lbdOper     = map[int]string{1: "inactive", 2: "active", 3: "loopDetected"}
	frameTypes  = map[int]string{1: "all", 2: "tagged", 3: "untagged"}
	udldGlobal  = map[int]string{1: "normal", 2: "aggressive", 3: "disabled"}
	udldPort    = map[int]string{1: "normal", 2: "aggressive", 3: "disabled", 4: "default"}
	udldState   = map[int]string{1: "shutdown", 2: "idle", 3: "detection", 4: "undetermined", 5: "bidirectional"}
	greenKind   = map[int]string{1: "energyDetect", 2: "shortReach"}
	greenReason = map[int]string{1: "np", 2: "lt", 3: "lu", 4: "ls", 5: "ll", 6: "er", 7: "ld", 8: "unknown"}
	cableLength = map[int]string{1: "under50m", 2: "50to80m", 3: "80to110m", 4: "110to140m", 5: "over140m"}
	phyStatus   = map[int]string{1: "none", 2: "success", 3: "inProgress", 4: "notSupported", 5: "unableToRun", 6: "aborted", 7: "failed"}
)

// btColsX are where the C1300X keeps the 802.3bt columns: in
// rlPethPsePortTable (rlPeth), not in a table of their own (C1300X MIB set
// 4.10.3.26; the C1300's rlPethPseBtPortTable column on the left).
var btColsX = map[int]int{2: 31, 3: 32, 4: 33, 5: 34, 6: 35, 7: 36, 8: 37, 9: 38,
	11: 40, 12: 41, 13: 42, 14: 43, 15: 44, 16: 45, 17: 46, 18: 47, 19: 48, 20: 50, 21: 51}

// btColumns are the 802.3bt columns read, in the C1300's numbering.
var btColumns = []int{2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21}

// readPoeBtRows reads the 802.3bt columns where the switch keeps them: the
// C1300's rlPethPseBtPortTable, else the C1300X's columns of
// rlPethPsePortTable, renumbered to the C1300's columns.
func (r *R) readPoeBtRows() ([]Row, error) {
	rows, err := r.WalkColumns(btPorts, btColumns)
	if err != nil || len(rows) > 0 {
		return rows, err
	}
	var xcols []int
	for _, c := range btColumns {
		xcols = append(xcols, btColsX[c])
	}
	xrows, err := r.WalkColumns(rlPeth, xcols)
	if err != nil {
		return nil, err
	}
	for i := range xrows {
		cols := map[int]any{}
		for _, c := range btColumns {
			if v, ok := xrows[i].Cols[btColsX[c]]; ok {
				cols[c] = v
			}
		}
		xrows[i].Cols = cols
	}
	return xrows, nil
}

func (r *R) readPoeBt() (map[string]M, error) {
	rows, err := r.readPoeBtRows()
	if err != nil {
		return nil, err
	}
	pair := func(c map[int]any, at int) M {
		return M{
			"detection":        Named(btDetect, c[at]),
			"measuredClass":    Named(btClass, c[at+1]),
			"assignedClass":    Named(btClass, c[at+2]),
			"allocMw":          Num(c[at+3]),
			"invalidSignature": Num(c[at+4]),
			"denied":           Num(c[at+5]),
			"overload":         Num(c[at+6]),
			"mpsAbsent":        Num(c[at+7]),
		}
	}
	out := map[string]M{}
	for _, w := range rows {
		a := pair(w.Cols, 2)
		a["status"] = Text(w.Cols[20])
		b := pair(w.Cols, 11)
		b["status"] = Text(w.Cols[21])
		out[w.Key] = M{"method": Named(btMethod, w.Cols[19]), "a": a, "b": b}
	}
	return out, nil
}

func (r *R) readPoe() (L, error) {
	std, err := r.WalkColumns(peth, []int{3, 6, 7, 10})
	if err != nil {
		return nil, err
	}
	rlRows, err := r.WalkColumns(rlPeth, []int{5, 6, 9, 10, 12, 13, 15, 17, 18, 29})
	if err != nil {
		return nil, err
	}
	rl := map[string]map[int]any{}
	for _, w := range rlRows {
		rl[w.Key] = w.Cols
	}
	bt, err := r.readPoeBt()
	if err != nil {
		bt = map[string]M{}
	}
	out := L{}
	for _, w := range std {
		x := rl[w.Key]
		if x == nil {
			x = map[int]any{}
		}
		var btv any
		if v, ok := bt[w.Key]; ok {
			btv = v
		}
		var pc any
		if w.Cols[10] != nil {
			pc = jnum(Number(w.Cols[10]) - 1)
		}
		out = append(out, M{
			"bt": btv, "group": At(w.Index, 0), "port": idx(w.Index, 1),
			"admin":       Truth(w.Cols[3]),
			"detection":   Named(poeDetect, w.Cols[6]),
			"priority":    Named(poePriority, w.Cols[7]),
			"powerClass":  pc,
			"powerMw":     Num(x[5]),
			"limitMw":     Num(x[6]),
			"operLimitMw": Num(x[9]),
			"poeType":     Named(poeType, x[13]),
			// The power the switch allocated to the port through LLDP or CDP
			// power negotiation (rlPethPsePortNegotiationAllocatedPower), and
			// which protocol did it (rlPethPsePortNegotiationProtocolOwner).
			"negotiatedMw": Num(x[17]),
			"negotiatedBy": Named(poeNegOwner, x[18]),
			// PoE Settings' Force Power (rlPethPsePortForceOn).
			"forceOn": Truth(x[29]),
			// PoE Settings' Time Range (rlPethPsePortTimeRangeName): the
			// time range that powers the port; "" for always.
			"timeRange": textOrNil(x[10]),
			// Force Four Pair (rlPethPsePortFourPairForced: 0 forced on) and
			// the most the port may be given (rlPethPsePortMaxPowerAllocAllowed).
			"fourPair": fourPairOf(x[15]), "maxMw": Num(x[12]),
		})
	}
	return out, nil
}

func fourPairOf(v any) any {
	if v == nil {
		return nil
	}
	return Number(v) == 0
}

// idx is index[i] for an answer: undefined (left out, so nil here) when short.
func idx(ix []int, i int) any {
	if i < len(ix) {
		return ix[i]
	}
	return nil
}

func eqOrNil(v any, n float64) any {
	if v == nil {
		return nil
	}
	return Number(v) == n
}

func (r *R) readSecurity(ifs []int) (L, error) {
	rows, err := r.GetRows(swIf, []int{8, 9, 20, 22, 26, 37, 38, 39}, Keys(ifs))
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		out = append(out, M{
			"ifIndex":    w.Index[0],
			"locked":     eqOrNil(w.Cols[8], 1),
			"operLocked": eqOrNil(w.Cols[9], 1),
			"mode":       Named(lockMode, w.Cols[37]),
			"maxMacs":    Num(w.Cols[38]),
			"macCount":   Num(w.Cols[39]),
			// swIfAdminLockAction, swIfAdminLockTrapEnable and
			// swIfLockAdminTrapFrequency: what a locked port does with a
			// frame from a device it has not learned.
			"action":      Named(lockAction, w.Cols[20]),
			"trap":        Truth(w.Cols[22]),
			"trapFreqSec": Num(w.Cols[26]),
		})
	}
	return out, nil
}

func (r *R) readStorm(ifs []int) (L, error) {
	var keys []string
	for _, i := range ifs {
		for t := 1; t <= 6; t++ {
			keys = append(keys, strconv.Itoa(i)+"."+strconv.Itoa(t))
		}
	}
	rows, err := r.GetRows(storm, []int{2, 3, 4}, keys)
	if err != nil {
		return nil, err
	}
	out := L{}
	at := map[int]M{}
	for _, w := range rows {
		ifIndex, t := w.Index[0], At(w.Index, 1)
		p, ok := at[ifIndex]
		if !ok {
			p = M{"ifIndex": ifIndex, "traffic": M{}}
			at[ifIndex] = p
			out = append(out, p)
		}
		name := traffic[t]
		if name == "" {
			name = strconv.Itoa(t)
		}
		// rlStormCtrlRateLimCfgUnit and ...Action (RADLAN-STORMCTRL-MIB):
		// kbit/s or percent, and none, trap, shutdown or both.
		p["traffic"].(M)[name] = M{"rate": Num(w.Cols[2]), "unit": Named(stormUnit, w.Cols[3]), "action": Named(stormAction, w.Cols[4])}
	}
	return out, nil
}

func (r *R) readErrdisable(interval any) (M, error) {
	cr, err := r.WalkColumns(errdis+".2.1", []int{2})
	if err != nil {
		return nil, err
	}
	causes := L{}
	for _, w := range cr {
		causes = append(causes, M{"cause": Named(errCauses, w.Index[0]), "id": w.Index[0], "recover": Truth(w.Cols[2])})
	}
	pr, err := r.WalkColumns(errdis+".3.1", []int{1, 2, 3})
	if err != nil {
		return nil, err
	}
	ports := L{}
	for _, w := range pr {
		ports = append(ports, M{"ifIndex": w.Index[0], "reason": Named(errCauses, w.Cols[1]), "recover": Truth(w.Cols[2]), "secondsLeft": Num(w.Cols[3])})
	}
	return M{"intervalSec": Num(interval), "causes": causes, "ports": ports}, nil
}

func (r *R) readMirror() (M, error) {
	dr, err := r.WalkColumns(spanDest, []int{2, 3, 4, 5, 6})
	if err != nil {
		return nil, err
	}
	dests := L{}
	for _, w := range dr {
		// The remote VLAN reads as the VLAN's ifIndex; the page shows its number.
		var rv any = Num(w.Cols[5])
		if n, ok := rv.(float64); ok {
			rv = vlanOfIfIndex(int(n))
		}
		dests = append(dests, M{"session": w.Index[0], "ifIndex": Num(w.Cols[2]), "reflector": Named(reflector, w.Cols[3]),
			"portType": Named(spanPortType, w.Cols[4]), "remoteVlan": rv, "rowStatus": Num(w.Cols[6])})
	}
	sr, err := r.WalkColumns(spanSrc, []int{4, 5})
	if err != nil {
		return nil, err
	}
	srcs := L{}
	for _, w := range sr {
		var t any
		if len(w.Index) > 1 {
			t = Named(srcType, w.Index[1])
		}
		// A VLAN source's index is the VLAN's ifIndex; "vlan" gives its number.
		var vl any
		if t == "vlan" || t == "remote-vlan" {
			if n, ok := idx(w.Index, 2).(int); ok {
				vl = vlanOfIfIndex(n)
			}
		}
		srcs = append(srcs, M{"session": w.Index[0], "type": t, "index": idx(w.Index, 2), "vlan": vl,
			"direction": Named(direction, w.Cols[4]), "rowStatus": Num(w.Cols[5])})
	}
	return M{"destinations": dests, "sources": srcs}, nil
}

func (r *R) readCableTests() (L, error) {
	rows, err := r.WalkColumns(phyGet, []int{2, 3, 4, 6})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		t := phyType[At(w.Index, 1)]
		if t == "" {
			continue
		}
		at := ""
		if w.Cols[6] != nil {
			at = Text(w.Cols[6])
		}
		out = append(out, M{"ifIndex": w.Index[0], "test": t, "status": Named(phyStatus, w.Cols[2]),
			"result": Num(w.Cols[3]), "units": Num(w.Cols[4]), "at": at})
	}
	return out, nil
}

// BitNames is bitNames: the names of the bits set (bit 0 the MSB), or null
// when the value is not bytes.
func BitNames(v any, names []string) any {
	b, ok := v.([]byte)
	if !ok {
		return nil
	}
	out := L{}
	for i, n := range names {
		if i < len(b)*8 && b[i>>3]&(0x80>>(i&7)) != 0 {
			out = append(out, n)
		}
	}
	return out
}

// maxCivicBytes is the longest civic address read. LLDP-MED's civic LCI is
// at most 256 bytes (its length is one byte); a longer value, from a broken
// or hostile agent, is not one, and each of its two-byte entries would cost
// a map.
const maxCivicBytes = 257

func civicOf(b []byte) any {
	if len(b) == 0 || len(b) > maxCivicBytes {
		return nil
	}
	i := 0
	if int(b[0]) == len(b)-1 {
		i = 1
	}
	if len(b)-i < 3 {
		return nil
	}
	out := M{"country": latin1(b[i+1 : i+3])}
	i += 3
	for i < len(b) {
		if i+2 > len(b) || i+2+int(b[i+1]) > len(b) {
			return nil
		}
		t := int(b[i])
		v := String(b[i+2 : i+2+int(b[i+1])])
		name := ""
		for _, c := range civicTypes {
			if c.t == t {
				name = c.name
				break
			}
		}
		if name != "" {
			out[name] = v
		} else {
			o, _ := out["other"].(L)
			out["other"] = append(o, M{"type": t, "value": v})
		}
		i += 2 + int(b[i+1])
	}
	return out
}

// latin1 is Buffer toString('ascii') (each byte & 0x7f in Node).
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c & 0x7f)
	}
	return string(r)
}

func locationOf(kind string, v any) any {
	b, ok := v.([]byte)
	if !ok || len(b) == 0 {
		return nil
	}
	switch kind {
	case "civic":
		if c := civicOf(b); c != nil {
			return c
		}
		return M{"raw": hex.EncodeToString(b)}
	case "elin":
		return latin1(b)
	}
	return hex.EncodeToString(b)
}

func ledsOf(v any) any {
	if v == nil {
		return nil
	}
	return Number(v) == 0
}

// lacpTimeoutOf reads dot3adAggPortActorAdminState's lacpTimeout bit (bit
// 1, 0x40 in the first byte): set is the short (fast) timeout.
func lacpTimeoutOf(v any) any {
	b, ok := v.([]byte)
	if !ok || len(b) == 0 {
		return nil
	}
	if b[0]&0x40 != 0 {
		return "short"
	}
	return "long"
}

func (r *R) greenOf(s M, rows []Row) M {
	ports := L{}
	at := map[int]M{}
	for _, w := range rows {
		ifIndex := w.Index[0]
		kind := greenKind[At(w.Index, 1)]
		if kind == "" {
			continue
		}
		p, ok := at[ifIndex]
		if !ok {
			p = M{"ifIndex": ifIndex, "energyDetect": nil, "shortReach": nil, "cable": nil}
			at[ifIndex] = p
			ports = append(ports, p)
		}
		var reason any
		if Number(w.Cols[3]) != 1 {
			reason = Named(greenReason, w.Cols[4])
		}
		p[kind] = M{"admin": Truth(w.Cols[2]), "oper": Truth(w.Cols[3]), "reason": reason}
		if kind == "shortReach" && w.Cols[5] != nil {
			p["cable"] = NamedOrNil(cableLength, w.Cols[5])
		}
	}
	return M{
		"energyDetect":   Truth(s["greenEnergyDetect"]),
		"shortReach":     Truth(s["greenShortReach"]),
		"powerNowMw":     Num(s["greenPowerNowMw"]),
		"powerWithoutMw": Num(s["greenPowerWithoutMw"]),
		"savedWh":        Num(s["greenSavedWh"]),
		// rlGreenEthMaskLedStatus masks the port lights: off (0) is the
		// GUI's Port LEDs enabled.
		"portLeds": ledsOf(s["greenLeds"]),
		"ports":    ports,
	}
}

func orEmpty(rows []Row, err error) []Row {
	if err != nil {
		return nil
	}
	return rows
}

// ReadPorts is readPorts: everything the port popout's feature tabs and the
// Port mirroring panel show. A part the switch does not answer is null or
// empty, never an error for the whole read.
func (r *R) ReadPorts() (any, error) {
	s, err := r.GetScalars(portScalars, 0)
	if err != nil {
		s = M{}
	}
	ifs, err := r.PresentPorts()
	if err != nil {
		ifs = []int{}
	}
	// The settings the switch's web page offers on a LAG as well as a port
	// (Port Security, Loopback Detection Settings, VLAN Interface Settings)
	// are read for the port channels too.
	withLags, err := r.PortsAndLags()
	if err != nil {
		withLags = ifs
	}
	poe, err := r.readPoe()
	if err != nil {
		poe = L{}
	}
	security, err := r.readSecurity(withLags)
	if err != nil {
		security = L{}
	}
	stormL, err := r.readStorm(ifs)
	if err != nil {
		stormL = L{}
	}
	errd, err := r.readErrdisable(s["errdisInterval"])
	if err != nil {
		errd = M{"intervalSec": Num(s["errdisInterval"]), "causes": L{}, "ports": L{}}
	}
	lldpRows := orEmpty(r.GetRows(lldpPorts, []int{2, 3, 4}, Keys(ifs)))
	var front []int
	for _, i := range ifs {
		if i < 1000 {
			front = append(front, i)
		}
	}
	dot3Tlvs := map[int]any{}
	for _, w := range orEmpty(r.GetRows(lldpDot3Ports, []int{1}, Keys(front))) {
		dot3Tlvs[w.Index[0]] = w.Cols[1]
	}
	medTlvs := map[int]map[int]any{}
	for _, w := range orEmpty(r.GetRows(lldpMedPorts, []int{1, 2, 3}, Keys(front))) {
		medTlvs[w.Index[0]] = w.Cols
	}
	dot1 := r.readLldpDot1(front)
	locations := map[int]M{}
	locBase := lldpMedLoc + ".2"
	locRows, err := r.WalkRaw(locBase, 600)
	if err == nil {
		kinds := map[int]string{2: "coordinate", 3: "civic", 4: "elin"}
		for _, vb := range locRows {
			ix := Ints(strings.TrimPrefix(vb.OID, locBase+"."))
			kind := kinds[At(ix, 1)]
			if kind == "" {
				continue
			}
			v := locationOf(kind, vb.Value)
			if v == nil {
				continue
			}
			if locations[ix[0]] == nil {
				locations[ix[0]] = M{}
			}
			locations[ix[0]][kind] = v
		}
	}
	cdpRows := orEmpty(r.GetRows(cdpIf, []int{2}, Keys(ifs)))
	mgmtRows := map[int]any{}
	for _, w := range orEmpty(r.GetRows(lldpMgmtMode, []int{2}, Keys(front))) {
		mgmtRows[w.Index[0]] = w.Cols[2]
	}
	eeeLldpRows := map[int]map[int]any{}
	for _, w := range orEmpty(r.GetRows(eeeLldp, []int{1, 2}, Keys(front))) {
		eeeLldpRows[w.Index[0]] = w.Cols
	}
	eeeRows := orEmpty(r.GetRows(eeePorts, []int{1, 3, 4}, Keys(ifs)))
	mirror, err := r.readMirror()
	if err != nil {
		mirror = M{"destinations": L{}, "sources": L{}}
	}
	mirror["rspanVlan"] = Num(s["rspanVlan"])
	cable, err := r.readCableTests()
	if err != nil {
		cable = L{}
	}
	lbdRows := orEmpty(r.GetRows(lbdPorts, []int{1, 2}, Keys(withLags)))
	protRows := orEmpty(r.GetRows(protectedT, []int{1}, Keys(withLags)))
	udldRows := orEmpty(r.GetRows(udldPorts, []int{2, 3, 5, 6}, Keys(front)))
	greenRows := orEmpty(r.WalkColumns(greenPorts, []int{2, 3, 4, 5}))
	lacpRows := orEmpty(r.GetRows(lacpPorts, []int{15, 20}, Keys(front)))
	vlanIfRows := orEmpty(r.GetRows(vlanPortTable, []int{1, 2, 3}, Keys(withLags)))
	ethRows := map[int]any{}
	for _, w := range orEmpty(r.GetRows(portEthertype, []int{1}, Keys(withLags))) {
		ethRows[w.Index[0]] = w.Cols[1]
	}

	lldpL := L{}
	for _, w := range lldpRows {
		p := w.Index[0]
		med := medTlvs[p]
		if med == nil {
			med = map[int]any{}
		}
		loc := M{"civic": nil, "elin": nil, "coordinate": nil}
		for k, v := range locations[p] {
			loc[k] = v
		}
		lldpL = append(lldpL, M{
			"port": p, "admin": Named(lldpAdmin, w.Cols[2]),
			"notify": Truth(w.Cols[3]), "mgmtAddress": Named(mgmtAdvert, mgmtRows[p]),
			"sends": M{
				"basic":        BitNames(w.Cols[4], lldpTlvBasic),
				"dot3":         BitNames(dot3Tlvs[p], lldpTlvDot3),
				"med":          BitNames(med[2], lldpTlvMed),
				"medSupported": BitNames(med[1], lldpTlvMed),
				"dot1":         dot1[p],
			},
			"location":  loc,
			"medNotify": Truth(med[3]),
		})
	}
	cdpL := L{}
	for _, w := range cdpRows {
		cdpL = append(cdpL, M{"ifIndex": w.Index[0], "on": Truth(w.Cols[2])})
	}
	eeeL := L{}
	for _, w := range eeeRows {
		eeeL = append(eeeL, M{"ifIndex": w.Index[0], "admin": Truth(w.Cols[1]), "remote": Truth(w.Cols[3]), "oper": Truth(w.Cols[4]),
			"lldpAdmin": Truth(eeeLldpRows[w.Index[0]][1]), "lldpOper": Truth(eeeLldpRows[w.Index[0]][2])})
	}
	lbdL := L{}
	for _, w := range lbdRows {
		lbdL = append(lbdL, M{"ifIndex": w.Index[0], "on": Is12(w.Cols[1]), "state": Named(lbdOper, w.Cols[2])})
	}
	protL := L{}
	for _, w := range protRows {
		protL = append(protL, M{"ifIndex": w.Index[0], "on": Number(w.Cols[1]) == 2})
	}
	lacpL := L{}
	for _, w := range lacpRows {
		lacpL = append(lacpL, M{"ifIndex": w.Index[0], "priority": Num(w.Cols[15]), "timeout": lacpTimeoutOf(w.Cols[20])})
	}
	vlanIfL := L{}
	for _, w := range vlanIfRows {
		vlanIfL = append(vlanIfL, M{"ifIndex": w.Index[0], "pvid": Num(w.Cols[1]), "frames": Named(frameTypes, w.Cols[2]), "ingressFilter": Truth(w.Cols[3]),
			"ethertype": ethertypeOf(ethRows[w.Index[0]])})
	}
	udldL := L{}
	for _, w := range udldRows {
		udldL = append(udldL, M{"ifIndex": w.Index[0], "admin": Named(udldPort, w.Cols[2]), "oper": Named(udldPort, w.Cols[3]),
			"state": Named(udldState, w.Cols[5]), "neighbours": Num(w.Cols[6])})
	}
	return M{
		"ports": Ifs(ifs), "poe": poe, "security": security, "storm": stormL, "errdisable": errd,
		"lldp": M{"enabled": Truth(s["lldp"]), "ports": lldpL,
			// The LLDP Properties page's settings (lldpConfiguration and
			// CISCOSB-LLDP-MIB's rlLldpDuMode and rlLldpChassisIdSubtype).
			"txInterval": Num(s["lldpTxInterval"]), "holdMultiplier": Num(s["lldpHoldMultiplier"]),
			"reinitDelay": Num(s["lldpReinitDelay"]), "txDelay": Num(s["lldpTxDelay"]),
			"notifyInterval": Num(s["lldpNotifyInterval"]), "frames": Named(lldpFrames, s["lldpFrames"]),
			"chassisId": Named(lldpChassisId, s["lldpChassisId"]), "medFastStart": Num(s["lldpMedFastStart"])},
		"cdp": M{"enabled": Truth(s["cdp"]), "ports": cdpL,
			"frames": Named(cdpFrames, s["cdpFrames"]), "voiceAdvert": Truth(s["cdpVoiceAdvert"]),
			"validateTlvs": Truth(s["cdpValidate"]), "version": Named(cdpVersion, s["cdpVersion"]),
			"holdTime": Num(s["cdpHoldTime"]), "txRate": Num(s["cdpTxRate"]),
			"deviceIdFormat": Named(cdpIdFormat, s["cdpIdFormat"]), "sourceIfIndex": Num(s["cdpSource"]),
			"logVoice": Truth(s["cdpLogVoice"]), "logNative": Truth(s["cdpLogNative"]), "logDuplex": Truth(s["cdpLogDuplex"])},
		"eee":        M{"enabled": Truth(s["eee"]), "ports": eeeL},
		"mirror":     mirror,
		"cableTests": cable,
		"loopback": M{"enabled": Truth(s["lbd"]), "intervalSec": Num(s["lbdInterval"]), "mode": Named(lbdMode, s["lbdMode"]),
			"ports": lbdL},
		"jumbo":              M{"now": Is12(s["jumboNow"]), "afterRestart": Is12(s["jumboAfterRestart"])},
		"linkFlapPrevention": Is12(s["linkFlap"]), "lagBalance": r.lagBalanceWord(),
		"protected": protL,
		"udld": M{"mode": Named(udldGlobal, s["udldMode"]), "messageTimeSec": Num(s["udldMessageTime"]),
			"ports": udldL},
		"green": r.greenOf(s, greenRows),
		"lacp":  M{"systemPriority": Num(s["lacpSystemPriority"]), "ports": lacpL},
		// VLAN Interface Settings: each port's frame type and ingress filtering.
		"globalEthertype": globalEthertypeOf(s["globalEthertype"]),
		"vlanIf":          vlanIfL,
		"links":           r.readLinks(withLags),
		// The names to pick a port's Time Range from.
		"timeRanges": r.timeRangeNames(),
		// VLAN Settings: each VLAN interface's Link Status SNMP Traps.
		"vlanTraps": r.readVlanTraps(),
		"dot1x":     r.readDot1xPorts(front),
		// The names Port Authentication's Supplicant picks from.
		"credentials": r.credentialNames(),
	}, nil
}

var dot3Cols = map[int]string{2: "alignment", 3: "fcs", 4: "singleCollision", 5: "multipleCollision", 7: "deferred",
	8: "lateCollision", 9: "excessiveCollision", 10: "macTransmit", 11: "carrierSense", 13: "tooLong", 16: "macReceive", 18: "symbol"}
var dot3Order = []int{2, 3, 4, 5, 7, 8, 9, 10, 11, 13, 16, 18}

// CounterValue is counterValue: a Counter32 or Counter64 as a number.
func CounterValue(v any) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		f, _ := new(big.Float).SetInt(new(big.Int).SetBytes(b)).Float64()
		return f
	}
	return jnum(Number(v))
}

func CheckIfIndex(v any, frontPanel bool) (int, error) {
	n := Number(v)
	if v == nil {
		n = 0
	}
	whole := n == math.Trunc(n) && !math.IsInf(n, 0) && !math.IsNaN(n)
	if frontPanel {
		if !whole || n < 1 || n >= 1000 {
			return 0, errors.New("ifIndex must be a front-panel port.")
		}
	} else if !whole || n < 1 {
		return 0, errors.New("ifIndex must be an interface number.")
	}
	return int(n), nil
}

// ReadPortErrors is readPortErrors: one port's error counters and queues.
func (r *R) ReadPortErrors(ifIndex any) (any, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	errs := M{}
	var oids []string
	for _, c := range dot3Order {
		oids = append(oids, dot3+"."+strconv.Itoa(c)+"."+strconv.Itoa(ifx))
	}
	vbs, err := r.GetChunk(oids)
	if err == nil {
		for _, vb := range vbs {
			if vb.IsErr() || vb.Value == nil {
				continue
			}
			c, _ := strconv.Atoi(strings.SplitN(strings.TrimPrefix(vb.OID, dot3+"."), ".", 2)[0])
			name := dot3Cols[c]
			if name == "" {
				name = "undefined"
			}
			errs[name] = CounterValue(vb.Value)
		}
	}
	var keys []string
	for q := 1; q <= 8; q++ {
		keys = append(keys, strconv.Itoa(ifx)+"."+strconv.Itoa(q)+".1")
	}
	queues := L{}
	rows, err := r.GetRows(queueStats, []int{4, 5, 6, 7}, keys)
	if err == nil {
		for _, w := range rows {
			queues = append(queues, M{"queue": w.Index[1], "txPackets": CounterValue(w.Cols[4]), "txBytes": CounterValue(w.Cols[5]),
				"droppedPackets": CounterValue(w.Cols[6]), "droppedBytes": CounterValue(w.Cols[7])})
		}
	}
	return M{"ifIndex": ifx, "errors": errs, "queues": queues}, nil
}

// lldpProtoName names an 802.1 protocol identity (LLDP-EXT-DOT1-MIB
// lldpXdot1LocProtocolId) by its LLC or Ethertype start.
func lldpProtoName(b []byte) string {
	h := ""
	for _, x := range b {
		h += strconv.FormatInt(int64(x)>>4, 16) + strconv.FormatInt(int64(x)&15, 16)
	}
	switch {
	case strings.Contains(h, "424203"):
		return "Spanning Tree"
	case strings.HasPrefix(h, "8809") || strings.Contains(h, "88090"):
		return "LACP"
	case strings.Contains(h, "888e"):
		return "802.1X"
	case h == "":
		return ""
	}
	return h
}

// readLldpDot1 is what LLDP sends from 802.1 on each front port: the
// PVID, the VLAN names (one row per port and VLAN the switch offers) and
// the protocol identities.
func (r *R) readLldpDot1(front []int) map[int]M {
	out := map[int]M{}
	isFront := map[int]bool{}
	for _, p := range front {
		isFront[p] = true
	}
	get := func(p int) M {
		if out[p] == nil {
			out[p] = M{"pvid": nil, "vlans": L{}, "vlanChoices": L{}, "protocols": L{}}
		}
		return out[p]
	}
	for _, w := range orEmpty(r.GetRows(lldpDot1Port, []int{1}, Keys(front))) {
		if w.Cols[1] != nil {
			get(w.Index[0])["pvid"] = Truth(w.Cols[1])
		}
	}
	for _, w := range orEmpty(r.WalkColumns(lldpDot1Vlan, []int{1})) {
		if len(w.Index) < 2 || !isFront[w.Index[0]] {
			continue
		}
		m := get(w.Index[0])
		m["vlanChoices"] = append(m["vlanChoices"].(L), w.Index[1])
		if Truthy(Truth(w.Cols[1])) {
			m["vlans"] = append(m["vlans"].(L), w.Index[1])
		}
	}
	names := map[string]string{}
	for _, w := range orEmpty(r.WalkColumns(lldpDot1LocProto, []int{2})) {
		if len(w.Index) >= 2 {
			names[strconv.Itoa(w.Index[0])+"."+strconv.Itoa(w.Index[1])] = lldpProtoName(octetsOf(w.Cols[2]))
		}
	}
	for _, w := range orEmpty(r.WalkColumns(lldpDot1Proto, []int{1})) {
		if len(w.Index) < 2 || !isFront[w.Index[0]] {
			continue
		}
		m := get(w.Index[0])
		m["protocols"] = append(m["protocols"].(L), M{"index": w.Index[1],
			"name": names[strconv.Itoa(w.Index[0])+"."+strconv.Itoa(w.Index[1])], "on": Truth(w.Cols[1])})
	}
	return out
}

// The Ethertype Tagging choices, by the name the routes use.
var ethertypes = map[string]int{"8100": 0x8100, "88a8": 0x88a8, "9100": 0x9100, "9200": 0x9200}

// ethertypeOf names an Ethertype Tagging value: "8100" (802.1Q), "88a8",
// "9100" or "9200", or "global" for an interface that uses the switch-wide
// setting (0, the default).
func ethertypeOf(v any) any {
	if v == nil {
		return nil
	}
	n := int(Number(v))
	if n == 0 {
		return "global"
	}
	for name, x := range ethertypes {
		if n == x {
			return name
		}
	}
	return strconv.FormatInt(int64(n), 16)
}
