package reads

import (
	"sort"
	"strings"
)

// Onboard Packet Capture: the capture points (routes/opc.js listCaptures,
// opc.js parseCaptureList).
const opcCapturePoint = "1.3.6.1.4.1.9.6.1.101.248.1"

// opcPointIf says which way each capture point's interface is captured
// (rlOpcCapturePointInterfaceTable, by name and ifIndex: 1 in, 2 out, 3
// both). The switch's page captures at one interface, the control plane.
const opcPointIf = "1.3.6.1.4.1.9.6.1.101.248.2.1.3"

var opcDirections = map[int]string{1: "in", 2: "out", 3: "both"}

var (
	opcCol = map[int]string{
		1: "name", 2: "bufferType", 3: "bufferSize", 4: "bufferUsed",
		5: "packets", 6: "dropped", 7: "pps", 8: "filterType", 9: "aclName",
		10: "limitDuration", 11: "limitPackets", 12: "limitMaxLen",
		13: "state", 14: "rowStatus",
	}
	opcBufferType = map[float64]string{1: "linear", 2: "circular"}
	opcFilterType = map[float64]string{0: "none", 1: "any", 2: "acl"}
)

// ListCaptures is listCaptures: one object per capture point.
func (r *R) ListCaptures() (M, error) {
	rows, err := r.boundedWalk([]string{opcCapturePoint}, 2000, false)
	if err != nil {
		return nil, err
	}
	base := opcCapturePoint + ".1."
	var order []string
	byName := map[string]M{}
	for _, vb := range rows {
		if !strings.HasPrefix(vb.OID, base) {
			continue
		}
		tail := strings.Split(vb.OID[len(base):], ".")
		colName, ok := opcCol[int(Number(tail[0]))]
		if !ok || Number(tail[0]) != float64(int(Number(tail[0]))) {
			continue
		}
		// The length-prefixed name after the column.
		var name string
		if len(tail) > 1 {
			n := Number(tail[1])
			end := len(tail)
			if n == n && 2+int(n) < end {
				end = 2 + int(n)
			}
			if n == n && n >= 0 {
				name = charCodes(tail[2:max(2, end)])
			}
		}
		if name == "" {
			continue
		}
		c, ok := byName[name]
		if !ok {
			c = M{"name": name}
			byName[name] = c
			order = append(order, name)
		}
		c[colName] = vb.Value
	}
	dirs, err := r.boundedWalk([]string{opcPointIf}, 2000, false)
	if err != nil {
		return nil, err
	}
	for _, vb := range dirs {
		tail := strings.Split(strings.TrimPrefix(vb.OID, opcPointIf+"."), ".")
		if n := len(tail) - 2; n >= 0 && int(Number(tail[0])) == n {
			if c, ok := byName[charCodes(tail[1:n+1])]; ok {
				c["ifIndex"], c["direction"] = int(Number(tail[n+1])), opcDirections[int(Number(vb.Value))]
			}
		}
	}
	// FILTER_TYPE_NAME[x] || x: a column the switch left out stays out.
	named := func(c M, key, text string, m map[float64]string) {
		v, had := c[key]
		if s, ok := m[Number(v)]; ok && had {
			c[text] = s
		} else if had {
			c[text] = v
		}
	}
	out := L{}
	for _, nm := range order {
		c := byName[nm]
		named(c, "bufferType", "bufferTypeText", opcBufferType)
		named(c, "filterType", "filterText", opcFilterType)
		switch Number(c["state"]) {
		case 1:
			c["stateText"] = "active"
		case 2:
			c["stateText"] = "inactive"
		default:
			c["stateText"] = "unknown"
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return LocaleCompare(String(out[i].(M)["name"]), String(out[j].(M)["name"])) < 0
	})
	// Onboard Packet Capture's crash export destination
	// (rlOpcCrashExportDestination: 0 flash, 1 USB).
	var crash any
	if v := r.GetInt(opcCrashOID); v != nil {
		crash = map[int]string{0: "flash", 1: "usb"}[int(Number(v))]
	}
	return M{"ok": true, "captures": out, "crashExport": crash}, nil
}

const opcCrashOID = "1.3.6.1.4.1.9.6.1.101.248.5.0"

// SetCrashExport is where a capture goes when the switch crashes: flash
// or usb.
func (r *R) SetCrashExport(dest any) (M, error) {
	v, ok := map[string]int{"flash": 0, "usb": 1}[Text(dest)]
	if !ok {
		return nil, Fail("destination must be flash or usb.")
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{{I(opcCrashOID, v)}}}}, func() (bool, error) {
		got := r.GetInt(opcCrashOID)
		return got != nil && int(Number(got)) == v, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["crashExport"] = Text(dest)
	return out, nil
}
