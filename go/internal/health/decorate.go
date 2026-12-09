package health

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func rowsOf(h map[string]any, key string) []Row {
	r, _ := h[key].([]Row)
	return r
}

func scalarsOf(h map[string]any) map[string]Cell {
	s, _ := h["scalars"].(map[string]Cell)
	return s
}

var (
	reMstp       = regexp.MustCompile(`(?i)mstp`)
	rePvst       = regexp.MustCompile(`(?i)rpvst|pvst`)
	reRstp       = regexp.MustCompile(`(?i)rstp`)
	reStpCompat  = regexp.MustCompile(`(?i)stpCompatible`)
	reIeee8021d  = regexp.MustCompile(`(?i)ieee8021d`)
	reDisagreeA  = regexp.MustCompile(`(?i)mstp|rstp|stpCompatible`)
	rePvstOnly   = regexp.MustCompile(`(?i)pvst`)
	reNotPresent = regexp.MustCompile(`(?i)notpresent`)
	reSix        = regexp.MustCompile(`\(6\)`)
	reHex        = regexp.MustCompile(`(?i)^([0-9a-f]{2}[\s:]*)+$`)
	reNonHex     = regexp.MustCompile(`(?i)[^0-9a-f]`)
	reMac        = regexp.MustCompile(`^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)
	reDigits     = regexp.MustCompile(`^\d+$`)
	rePortName   = regexp.MustCompile(`^([a-zA-Z]+)(.*?)(\d+)$`)
	reCapHex     = regexp.MustCompile(`(?i)^[0-9a-f]{2}( [0-9a-f]{2})*$`)
)

// scDisplay is `(h.scalars.X && h.scalars.X.display) || ”`.
func scDisplay(sc map[string]Cell, k string) string {
	if c, ok := sc[k]; ok && c != nil && truthyJS(c["display"]) {
		return jsString(c["display"])
	}
	return ""
}

// stpFamily decides which spanning-tree family is running, on evidence.
func stpFamily(h map[string]any) string {
	sc := scalarsOf(h)
	version := scDisplay(sc, "dot1dStpVersion")
	spec := scDisplay(sc, "dot1dStpProtocolSpecification")
	pv, ms := len(rowsOf(h, "pvstVlans")), len(rowsOf(h, "mstpInstances"))
	hasPvst, hasMstp := pv > 0, ms > 0
	var chosen string
	switch {
	case hasPvst && hasMstp:
		if reMstp.MatchString(version) {
			chosen = "mstp"
		} else {
			chosen = "pvst"
		}
	case hasPvst:
		chosen = "pvst"
	case hasMstp:
		chosen = "mstp"
	case rePvst.MatchString(version):
		chosen = "pvst"
	case reMstp.MatchString(version):
		chosen = "mstp"
	case reRstp.MatchString(version):
		chosen = "rstp"
	case reStpCompat.MatchString(version):
		chosen = "stp"
	case reIeee8021d.MatchString(spec):
		chosen = "stp"
	default:
		chosen = "unknown"
	}
	orNil := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	h["stpDetect"] = map[string]any{
		"reportedVersion":       orNil(version),
		"protocolSpecification": orNil(spec),
		"pvstVlanRows":          pv,
		"mstpInstanceRows":      ms,
		"chosen":                chosen,
		"disagrees":             (hasPvst && reDisagreeA.MatchString(version)) || (hasMstp && rePvstOnly.MatchString(version)),
	}
	return chosen
}

// formatBridgeId is priority and MAC of an eight-byte bridge ID; ok false
// for undefined.
func formatBridgeId(raw any) (string, bool) {
	if raw == nil {
		return "", false
	}
	hex := reNonHex.ReplaceAllString(jsString(raw), "")
	if len(hex) < 16 {
		return jsString(raw), true
	}
	p, _ := strconv.ParseInt(hex[:4], 16, 64)
	var pairs []string
	for i := 4; i < 16; i += 2 {
		pairs = append(pairs, hex[i:i+2])
	}
	mac := strings.ToUpper(strings.Join(pairs, ":"))
	base, ext := p&0xf000, p&0x0fff
	s := strconv.FormatInt(p, 10)
	if ext != 0 {
		s += " (" + strconv.FormatInt(base, 10) + " + " + strconv.FormatInt(ext, 10) + ")"
	}
	return s + "  " + mac, true
}

// bridgeCell is cell(raw, formatBridgeId(raw)).
func bridgeCell(raw any) Cell {
	if f, ok := formatBridgeId(raw); ok {
		return cell(raw, f)
	}
	return cell(raw)
}

// secondsFromTimeout is hundredths of a second as "20 sec".
func secondsFromTimeout(raw any) (string, bool) {
	n := jsNumber(raw)
	if !finite(n) {
		return "", false
	}
	secs := n / 100
	if secs == float64(int64(secs)) {
		return numStr(secs) + " sec", true
	}
	return toFixed(secs, 2) + " sec", true
}

// decodePortList is a PortList's ports, from text or a hex dump.
// maxPortBitmapBytes is the longest port bitmap read: 4096 ports, far more
// than any switch this app manages has. A longer value, from a broken or
// hostile agent, is read only that far, since each set bit becomes a port
// name in every list built from it.
const maxPortBitmapBytes = 512

func decodePortList(value any, ok bool) []int {
	if !ok || value == nil {
		return nil
	}
	s := strings.TrimSpace(jsString(value))
	var bytes []byte
	hex := reNonHex.ReplaceAllString(s, "")
	if reHex.MatchString(s) && len(hex)%2 == 0 {
		for i := 0; i < len(hex); i += 2 {
			b, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
			bytes = append(bytes, byte(b))
		}
	} else {
		bytes = latin1(s)
	}
	bytes = bytes[:min(len(bytes), maxPortBitmapBytes)]
	var ports []int
	for i, b := range bytes {
		for bit := 0; bit < 8; bit++ {
			if b&(0x80>>bit) != 0 {
				ports = append(ports, i*8+bit+1)
			}
		}
	}
	return ports
}

var portTypeOrder = map[string]int{"gi": 0, "tw": 1, "te": 2, "fo": 3, "hu": 4, "po": 9}

type parsedName struct {
	typ, path, raw string
	num            int
}

// compressPortNames groups names by type and path, runs collapsed.
func compressPortNames(names []string) []string {
	var parsed []parsedName
	for _, nm := range names {
		if m := rePortName.FindStringSubmatch(nm); m != nil {
			n, _ := strconv.Atoi(m[3])
			if len(m[3]) > 15 {
				n = int(jsNumber(m[3]))
			}
			parsed = append(parsed, parsedName{strings.ToLower(m[1]), m[2], nm, n})
		} else {
			parsed = append(parsed, parsedName{"zzz", "", nm, 0})
		}
	}
	ord := func(t string) int {
		if o, ok := portTypeOrder[t]; ok {
			return o
		}
		return 50
	}
	groups := map[string][]parsedName{}
	var keys []string
	for _, p := range parsed {
		k := p.typ + "|" + p.path
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], p)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		ga, gb := groups[keys[i]][0], groups[keys[j]][0]
		if d := ord(ga.typ) - ord(gb.typ); d != 0 {
			return d < 0
		}
		if c := compareWith(collNum, ga.path, gb.path); c != 0 {
			return c < 0
		}
		return compareWith(collPlain, ga.typ, gb.typ) < 0
	})
	var out []string
	for _, k := range keys {
		items := groups[k]
		sort.SliceStable(items, func(i, j int) bool { return items[i].num < items[j].num })
		first := items[0]
		prefix := first.raw[:max(0, len(first.raw)-len(strconv.Itoa(first.num)))]
		for i := 0; i < len(items); {
			j := i
			for j+1 < len(items) && items[j+1].num == items[j].num+1 {
				j++
			}
			if j == i {
				out = append(out, items[i].raw)
			} else {
				out = append(out, prefix+strconv.Itoa(items[i].num)+"-"+strconv.Itoa(items[j].num))
			}
			i = j + 1
		}
	}
	return out
}

func hexByte(n string) string {
	v, err := strconv.ParseInt(n, 10, 64)
	if err != nil {
		return "NaN"
	}
	return strconv.FormatInt(v, 16)
}

// macFromIndex is the last six arcs as AA:BB:...
func macFromIndex(parts []string) string {
	tail := parts[max(0, len(parts)-6):]
	out := make([]string, len(tail))
	for i, n := range tail {
		x := strings.ToUpper(hexByte(n))
		if len(x) < 2 {
			x = "0" + x
		}
		out[i] = x
	}
	return strings.Join(out, ":")
}

// capBytes is the bytes of a capabilities bitmap, hex or text.
func capBytes(c any) []byte {
	var v any = c
	if cl, ok := c.(Cell); ok {
		if x, ok := cl["value"]; ok {
			v = x
		}
	}
	if v == nil || v == "" {
		return nil
	}
	if cl, ok := v.(Cell); ok && cl == nil {
		return nil
	}
	t := jsString(v)
	if reCapHex.MatchString(t) {
		var out []byte
		for _, x := range strings.Split(t, " ") {
			b, _ := strconv.ParseUint(x, 16, 8)
			out = append(out, byte(b))
		}
		return out
	}
	return latin1(t)
}

// lldpKind is what an LLDP neighbour is, from its capabilities.
func lldpKind(enabled, supported Cell) string {
	b := capBytes(cellArg(enabled))
	if b == nil {
		b = capBytes(cellArg(supported))
	}
	x := byte(0)
	if len(b) > 0 {
		x = b[0]
	}
	switch {
	case x == 0:
		return ""
	case x&0x04 != 0:
		return "phone"
	case x&0x10 != 0:
		return "access point"
	case x&0x20 != 0:
		return "switch"
	case x&0x08 != 0:
		return "router"
	case x&0x01 != 0:
		return "station"
	}
	return "other"
}

// cellArg is a cell as an argument (nil when the row has none).
func cellArg(c Cell) any {
	if c == nil {
		return nil
	}
	return c
}

// cdpKind is what a CDP neighbour is, from its capabilities.
func cdpKind(c Cell) string {
	b := capBytes(cellArg(c))
	if len(b) == 0 {
		return ""
	}
	var x uint32
	for _, y := range b {
		x = (x << 8) | uint32(y)
	}
	switch {
	case x == 0:
		return ""
	case x&0x80 != 0:
		return "phone"
	case x&(0x08|0x02|0x04) != 0:
		return "switch"
	case x&0x01 != 0:
		return "router"
	case x&0x10 != 0:
		return "station"
	}
	return "other"
}

// decorateDiscovered names ports, decodes VLAN membership and the
// spanning-tree tables, from the tables already collected.
func decorateDiscovered(h map[string]any) {
	notPresent := func(row Row) bool {
		c := cellOf(row, "rlifPresentOperStatus")
		if c == nil {
			return false
		}
		var text string
		if d, ok := c["display"]; ok {
			text = jsString(d)
		} else {
			text = jsString(c["value"])
		}
		return reNotPresent.MatchString(text) || strings.TrimSpace(text) == "6" || reSix.MatchString(text)
	}
	ifaces := rowsOf(h, "interfaces")
	kept := []Row{}
	for _, r := range ifaces {
		if !notPresent(r) {
			kept = append(kept, r)
		}
	}
	if len(kept) != len(ifaces) {
		h["interfacesNotPresent"] = len(ifaces) - len(kept)
	}
	h["interfaces"] = kept

	ifName := map[string]string{}
	for _, row := range kept {
		n := valOr(row, "rlifPresentName")
		if !truthyJS(n) {
			n = valOr(row, "rlifPresentDescr")
		}
		if truthyJS(n) {
			ifName[indexOf(row)] = jsString(n)
		}
	}
	bridgeToIf := map[string]string{}
	for _, row := range rowsOf(h, "bridgePorts") {
		if ifx, ok := val(row, "dot1dBasePortIfIndex"); ok {
			bridgeToIf[indexOf(row)] = jsString(ifx)
		}
	}
	portLabel := func(ifIndex string) string {
		if n, ok := ifName[ifIndex]; ok && n != "" {
			return n
		}
		return "ifIndex " + ifIndex
	}

	for _, row := range rowsOf(h, "cdp") {
		local := strings.Split(indexOf(row), ".")[0]
		row["localPort"] = cell(local, portLabel(local))
		row["kind"] = cell(cdpKind(cellOf(row, "cdpCacheCapabilities")))
	}
	medByIndex := map[string]Row{}
	for _, r := range rowsOf(h, "lldpMed") {
		medByIndex[indexOf(r)] = r
	}
	for _, row := range rowsOf(h, "lldp") {
		if med, ok := medByIndex[indexOf(row)]; ok {
			for k, v := range med {
				if strings.HasPrefix(k, "lldpXMedRem") {
					row[k] = v
				}
			}
		}
		parts := strings.Split(indexOf(row), ".")
		local := parts[0]
		if len(parts) >= 2 {
			local = parts[1]
		}
		row["localPort"] = cell(local, portLabel(local))
		row["kind"] = cell(lldpKind(cellOf(row, "lldpRemSysCapEnabled"), cellOf(row, "lldpRemSysCapSupported")))
	}
	macTable := rowsOf(h, "macTable")
	for _, row := range macTable {
		parts := strings.Split(indexOf(row), ".")
		row["vlan"] = cell(parts[0], parts[0])
		if len(parts) >= 7 {
			tail := parts[len(parts)-6:]
			hs := make([]string, 6)
			for i, x := range tail {
				s := hexByte(x)
				for len(s) < 2 {
					s = "0" + s
				}
				hs[i] = s
			}
			mac := strings.ToUpper(strings.Join(hs, ":"))
			if len(mac) == 17 {
				row["mac"] = cell(mac, mac)
			}
		}
		if bp, ok := val(row, "dot1qTpFdbPort"); ok {
			if ifx, ok := bridgeToIf[jsString(bp)]; ok && ifx != "" {
				row["port"] = cell(bp, portLabel(ifx))
			} else {
				row["port"] = cell(bp, "bridge port "+jsString(bp))
			}
		}
	}
	// 'vlan|MAC' and 'MAC' -> port cell; a MAC on two ports: nil.
	type portRef struct{ c Cell }
	macPorts := map[string]*portRef{}
	for _, row := range macTable {
		mc, pc := cellOf(row, "mac"), cellOf(row, "port")
		if mc == nil || pc == nil {
			continue
		}
		m := jsString(mc["value"])
		macPorts[jsString(cellOf(row, "vlan")["value"])+"|"+m] = &portRef{pc}
		seen, has := macPorts[m]
		if has && !(seen != nil && jsString(seen.c["value"]) == jsString(pc["value"])) {
			macPorts[m] = nil
		} else {
			macPorts[m] = &portRef{pc}
		}
	}
	for _, row := range rowsOf(h, "arpTable") {
		parts := strings.Split(indexOf(row), ".")
		if len(parts) != 5 {
			continue
		}
		ifx := parts[0]
		ip := strings.Join(parts[1:], ".")
		row["ip"] = cell(ip, ip)
		row["iface"] = cell(ifx, portLabel(ifx))
		name := ifName[ifx]
		vlan := ""
		if jsNumber(ifx) >= 100000 && reDigits.MatchString(name) {
			vlan = name
		}
		if vlan != "" {
			row["vlan"] = cell(vlan, vlan)
		}
		pa := valOr(row, "ipNetToMediaPhysAddress")
		mac := ""
		if truthyJS(pa) {
			mac = strings.ToUpper(jsString(pa))
		}
		if reMac.MatchString(mac) {
			row["mac"] = cell(mac, mac)
			var port *portRef
			if vlan != "" {
				port = macPorts[vlan+"|"+mac]
			}
			if port == nil {
				port = macPorts[mac]
			}
			if port != nil {
				row["port"] = port.c
			}
		}
	}

	// ---- VLANs ----
	staticByVlan := map[string]Row{}
	vlansStatic := rowsOf(h, "vlans")
	for _, row := range vlansStatic {
		staticByVlan[indexOf(row)] = row
	}
	cvNum := func(row Row, col string) (int, bool) {
		c := cellOf(row, col)
		if c == nil {
			return 0, false
		}
		v, ok := c["value"]
		if !ok {
			v = c["display"]
		}
		return parseInt(v)
	}
	portModeByIf := map[string]int{}
	for _, row := range rowsOf(h, "portModes") {
		if m, ok := cvNum(row, "vlanPortModeState"); ok {
			portModeByIf[indexOf(row)] = m
		}
	}
	configuredByVlan := map[string]*orderedSet{}
	addCfg := func(vlanId int, ok bool, ifx string, wantMode int) {
		if !ok || vlanId <= 0 {
			return
		}
		if _, ok := ifName[ifx]; !ok {
			return
		}
		if m, ok := portModeByIf[ifx]; !ok || m != wantMode {
			return
		}
		k := strconv.Itoa(vlanId)
		if configuredByVlan[k] == nil {
			configuredByVlan[k] = newSet()
		}
		configuredByVlan[k].add(ifx)
	}
	for _, row := range rowsOf(h, "portAccessVlan") {
		n, ok := cvNum(row, "vlanAccessPortModeVlanId")
		addCfg(n, ok, indexOf(row), 11)
	}
	for _, row := range rowsOf(h, "portNativeVlan") {
		n, ok := cvNum(row, "vlanTrunkPortModeNativeVlanId")
		addCfg(n, ok, indexOf(row), 12)
	}
	nameSort := func(list []string) {
		sort.SliceStable(list, func(i, j int) bool { return compareWith(collNumBase, list[i], list[j]) < 0 })
	}
	buildVlan := func(vlanId string, egress any, egOK bool, untagged any, unOK bool, nameRow Row) Row {
		eg := decodePortList(egress, egOK)
		un := decodePortList(untagged, unOK)
		unSet := map[int]bool{}
		for _, n := range un {
			unSet[n] = true
		}
		name := ""
		if nc := cellOf(nameRow, "dot1qVlanStaticName"); nc != nil {
			if d, ok := nc["display"]; ok {
				name = jsString(d)
			} else {
				name = jsString(nc["value"])
			}
		}
		bpToIfx := func(bp int) string {
			s := strconv.Itoa(bp)
			if x, ok := bridgeToIf[s]; ok && x != "" {
				return x
			}
			return s
		}
		unIfx, tagIfx := newSet(), newSet()
		for _, n := range un {
			unIfx.add(bpToIfx(n))
		}
		for _, n := range eg {
			if !unSet[n] {
				tagIfx.add(bpToIfx(n))
			}
		}
		if cfg := configuredByVlan[vlanId]; cfg != nil {
			for _, ifx := range cfg.list {
				if !unIfx.has[ifx] && !tagIfx.has[ifx] {
					unIfx.add(ifx)
				}
			}
		}
		for _, ifx := range unIfx.list {
			tagIfx.del(ifx)
		}
		labels := func(s *orderedSet) []string {
			out := make([]string, len(s.list))
			for i, x := range s.list {
				out[i] = portLabel(x)
			}
			nameSort(out)
			return compressPortNames(out)
		}
		unNames, tagNames := labels(unIfx), labels(tagIfx)
		orNone := func(s string) string {
			if s == "" {
				return "(none)"
			}
			return s
		}
		named := name != "" && name != "(empty)"
		nv, nd := "", "(unnamed)"
		if named {
			nv, nd = name, name
		}
		return Row{
			"index":         vlanId,
			"name":          cell(nv, nd),
			"untagged":      cell(strings.Join(unIfx.list, ","), orNone(strings.Join(unNames, ", "))),
			"tagged":        cell(strings.Join(tagIfx.list, ","), orNone(strings.Join(tagNames, ", "))),
			"untaggedNames": cell(orNone(strings.Join(unNames, ", "))),
			"taggedNames":   cell(orNone(strings.Join(tagNames, ", "))),
			"memberCount":   cell(unIfx.size() + tagIfx.size()),
		}
	}
	merged := []Row{}
	seen := map[string]bool{}
	for _, row := range rowsOf(h, "vlansCurrent") {
		parts := strings.Split(indexOf(row), ".")
		vlanId := parts[0]
		if len(parts) > 1 {
			vlanId = parts[1]
		}
		if seen[vlanId] {
			continue
		}
		seen[vlanId] = true
		e, eok := val(row, "dot1qVlanCurrentEgressPorts")
		u, uok := val(row, "dot1qVlanCurrentUntaggedPorts")
		merged = append(merged, buildVlan(vlanId, e, eok, u, uok, staticByVlan[vlanId]))
	}
	for _, row := range vlansStatic {
		if seen[indexOf(row)] {
			continue
		}
		e, eok := val(row, "dot1qVlanStaticEgressPorts")
		u, uok := val(row, "dot1qVlanStaticUntaggedPorts")
		merged = append(merged, buildVlan(indexOf(row), e, eok, u, uok, row))
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return jsNumber(merged[i]["index"]) < jsNumber(merged[j]["index"])
	})
	h["vlans"] = merged

	// ---- authentication ----
	for _, row := range rowsOf(h, "dot1xHosts") {
		parts := strings.Split(indexOf(row), ".")
		row["port"] = cell(parts[0], portLabel(parts[0]))
		if len(parts) >= 7 {
			row["mac"] = cell(macFromIndex(parts))
		}
	}
	for _, row := range rowsOf(h, "dot1xLocked") {
		parts := strings.Split(indexOf(row), ".")
		row["port"] = cell(parts[0], portLabel(parts[0]))
		if len(parts) >= 7 {
			row["mac"] = cell(macFromIndex(parts))
		}
	}

	// ---- spanning tree ----
	bridgeLabel := func(bp string) string {
		if ifx, ok := bridgeToIf[bp]; ok && ifx != "" {
			return portLabel(ifx)
		}
		if _, ok := ifName[bp]; ok {
			return portLabel(bp)
		}
		return "bridge port " + bp
	}
	resolves := func(bp string) bool {
		if len(ifName) == 0 {
			return true
		}
		if ifx, ok := bridgeToIf[bp]; ok && ifx != "" {
			_, ok := ifName[ifx]
			return ok
		}
		_, ok := ifName[bp]
		return ok
	}
	hasSubstance := func(row Row, cols []string) bool {
		for _, c := range cols {
			if _, ok := val(row, c); ok {
				return true
			}
		}
		return false
	}
	for _, row := range rowsOf(h, "poePorts") {
		parts := strings.Split(indexOf(row), ".")
		portNum := parts[0]
		if len(parts) > 1 {
			portNum = parts[1]
		}
		row["portIndex"] = portNum
		row["port"] = cell(portNum, portLabel(portNum))
	}
	extByPort := map[string]Row{}
	for _, row := range rowsOf(h, "stpExtPorts") {
		extByPort[indexOf(row)] = row
	}
	stpKept := []Row{}
	omitted := 0
	for _, row := range rowsOf(h, "stpPorts") {
		if resolves(indexOf(row)) && hasSubstance(row, []string{"dot1dStpPortState", "dot1dStpPortEnable", "dot1dStpPortPathCost"}) {
			stpKept = append(stpKept, row)
		} else {
			omitted++
		}
	}
	h["stpPorts"] = stpKept
	h["stpPortsOmitted"] = omitted
	for _, row := range stpKept {
		ix := indexOf(row)
		row["port"] = cell(row["index"], bridgeLabel(ix))
		row["realPort"] = resolves(ix)
		for _, col := range []string{"dot1dStpPortDesignatedRoot", "dot1dStpPortDesignatedBridge"} {
			if raw, ok := val(row, col); ok {
				row[col] = bridgeCell(raw)
			}
		}
		if ext, ok := extByPort[ix]; ok {
			if c, ok := ext["dot1dStpPortOperEdgePort"]; ok {
				row["edge"] = c
			}
			if c, ok := ext["dot1dStpPortOperPointToPoint"]; ok {
				row["p2p"] = c
			}
		}
	}

	sc := scalarsOf(h)
	if c, ok := sc["dot1dStpDesignatedRoot"]; ok && c != nil {
		if f, ok := formatBridgeId(c["value"]); ok && f != "" {
			c["display"] = f
		}
	}
	if c, ok := sc["dot1dBaseBridgeAddress"]; ok && c != nil {
		if p := cellText(c); p != "" {
			c["display"] = p
		}
	}
	for _, key := range timerScalars {
		if c, ok := sc[key]; ok && c != nil {
			if p, ok := secondsFromTimeout(c["value"]); ok {
				c["display"] = p
			}
		}
	}
	for _, list := range [][]Row{rowsOf(h, "pvstVlans"), rowsOf(h, "mstpInstances")} {
		for _, row := range list {
			for _, col := range timerColumnsSeconds {
				c := cellOf(row, col)
				if c == nil {
					continue
				}
				n := jsNumber(c["value"])
				if finite(n) {
					row[col] = Cell{"value": n, "display": numStr(n) + " sec"}
				}
			}
		}
	}
	if rp, ok := sc["dot1dStpRootPort"]; ok && rp != nil {
		if jsNumber(rp["value"]) > 0 {
			rp["display"] = bridgeLabel(jsString(rp["value"]))
		} else {
			rp["display"] = "none (this switch is the root)"
		}
	}

	for _, row := range rowsOf(h, "mstpPorts") {
		parts := strings.Split(indexOf(row), ".")
		p1 := partAt(parts, 1)
		row["instance"] = cell(parts[0])
		row["port"] = cell(p1, bridgeLabel(p1))
		row["realPort"] = resolves(p1)
		for _, col := range []string{"rldot1sMstpInstancePortDesignatedRoot", "rldot1sMstpInstancePortDesignatedBridge"} {
			if raw, ok := val(row, col); ok {
				row[col] = bridgeCell(raw)
			}
		}
	}
	ourMac := ""
	if c, ok := sc["dot1dBaseBridgeAddress"]; ok && c != nil {
		if truthyJS(c["display"]) {
			ourMac = strings.ToUpper(jsString(c["display"]))
		} else if truthyJS(c["value"]) {
			ourMac = strings.ToUpper(jsString(c["value"]))
		}
	}
	rootedHere := func(raw any) bool {
		if ourMac == "" {
			return false
		}
		f, _ := formatBridgeId(raw)
		return strings.Contains(strings.ToUpper(f), ourMac)
	}
	rootCells := func(row Row, rootCol, portCol string) {
		if raw, ok := val(row, rootCol); ok {
			if rootedHere(raw) {
				row["isRoot"] = cell(1, "yes")
			} else {
				row["isRoot"] = cell(0, "no")
			}
			row[rootCol] = bridgeCell(raw)
		}
		if rp, ok := val(row, portCol); ok {
			if jsNumber(rp) > 0 {
				row["rootPort"] = cell(rp, bridgeLabel(jsString(rp)))
			} else {
				row["rootPort"] = cell(rp, "—")
			}
		}
	}
	for _, row := range rowsOf(h, "mstpInstances") {
		rootCells(row, "rldot1sMstpInstanceDesignatedRoot", "rldot1sMstpInstanceRootPort")
	}
	for _, row := range rowsOf(h, "pvstPorts") {
		parts := strings.Split(indexOf(row), ".")
		p1 := partAt(parts, 1)
		row["vlan"] = cell(parts[0])
		row["port"] = cell(p1, bridgeLabel(p1))
		row["realPort"] = resolves(p1)
		for _, col := range []string{"rlBrgPvstOperPortDesignatedRoot", "rlBrgPvstOperPortDesignatedBridge"} {
			if raw, ok := val(row, col); ok {
				row[col] = bridgeCell(raw)
			}
		}
	}
	for _, row := range rowsOf(h, "pvstVlans") {
		rootCells(row, "rlBrgPvstOperVlanDesignatedRoot", "rlBrgPvstOperVlanRootPort")
	}
	incons := rowsOf(h, "pvstInconsistencies")
	for _, row := range incons {
		if bp, ok := val(row, "rlBrgPvstInconsistencyPort"); ok {
			row["port"] = cell(bp, bridgeLabel(jsString(bp)))
		} else {
			parts := strings.Split(indexOf(row), ".")
			if len(parts) >= 2 {
				row["vlan"] = cell(parts[0])
				row["port"] = cell(parts[1], bridgeLabel(parts[1]))
			}
		}
		if _, ok := row["vlan"]; !ok {
			if v, ok := val(row, "rlBrgPvstInconsistencyVlanId"); ok {
				row["vlan"] = cell(v)
			}
		}
		if c, ok := row["rlBrgPvstInconsistencyState"]; ok {
			row["state"] = c
		}
	}
	for _, row := range rowsOf(h, "stpxInconsistencies") {
		parts := strings.Split(indexOf(row), ".")
		p1 := partAt(parts, 1)
		entry := Row{"index": row["index"], "vlan": cell(parts[0]), "port": cell(p1, bridgeLabel(p1))}
		if c, ok := row["stpxInconsistentState"]; ok {
			entry["state"] = c
		}
		incons = append(incons, entry)
	}
	h["pvstInconsistencies"] = incons
}

func partAt(parts []string, i int) string {
	if i < len(parts) {
		return parts[i]
	}
	return "undefined"
}
