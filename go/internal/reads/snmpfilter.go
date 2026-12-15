package reads

import (
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The SNMP > Notification Filter page: SNMP-NOTIFICATION-MIB's
// snmpNotifyFilterTable (RFC 3413), INDEX { snmpNotifyFilterProfileName,
// IMPLIED snmpNotifyFilterSubtree }: the filter's name with its length,
// then the subtree's arcs. Columns: .2 mask, .3 type (included 1,
// excluded 2), .4 storage type, .5 RowStatus. docs/SWITCH-NOTES.md,
// "Notification Filter", says what was proven on which firmware.

const snmpFilter = "1.3.6.1.6.3.13.1.3.1"

// SnmpFilterSubtrees are the GUI's "Select from List" choices, in its
// order, by the OID each names (the MIB-2 groups and MIBs under it).
var SnmpFilterSubtrees = []KV{
	{"system", "1.3.6.1.2.1.1"}, {"interfaces", "1.3.6.1.2.1.2"}, {"ip", "1.3.6.1.2.1.4"}, {"icmp", "1.3.6.1.2.1.5"},
	{"tcp", "1.3.6.1.2.1.6"}, {"udp", "1.3.6.1.2.1.7"}, {"transmission", "1.3.6.1.2.1.10"}, {"snmp", "1.3.6.1.2.1.11"},
	{"rmon", "1.3.6.1.2.1.16"}, {"dot1dBridge", "1.3.6.1.2.1.17"}, {"rip2", "1.3.6.1.2.1.23"}, {"ifMIB", "1.3.6.1.2.1.31"},
	{"dns", "1.3.6.1.2.1.32"}, {"entityMIB", "1.3.6.1.2.1.47"}, {"radiusMIB", "1.3.6.1.2.1.67"}, {"traceRouteMIB", "1.3.6.1.2.1.81"},
	{"powerEthernetMIB", "1.3.6.1.2.1.105"}, {"ipMcastMIB", "1.3.6.1.2.1.168"}, {"mgmdStdMIB", "1.3.6.1.2.1.185"},
}

// snmpFilterOf reads a row's index: the name and the subtree.
func snmpFilterOf(ix []int) (name, subtree string, ok bool) {
	if len(ix) < 2 || ix[0] < 1 || ix[0] > 32 || len(ix) < 1+ix[0]+1 {
		return "", "", false
	}
	b := make([]byte, ix[0])
	for i := range b {
		if ix[1+i] < 0 || ix[1+i] > 255 {
			return "", "", false
		}
		b[i] = byte(ix[1+i])
	}
	return string(b), joinInts(ix[1+ix[0]:], "."), true
}

func subtreeLabel(oid string) any {
	for _, kv := range SnmpFilterSubtrees {
		if kv.OID == oid {
			return kv.Name
		}
	}
	return nil
}

// ReadSnmpFilters is the Notification Filter page's reader: every filter
// row, by name and subtree.
func (r *R) ReadSnmpFilters() (any, error) {
	rows, err := r.WalkColumns(snmpFilter, []int{2, 3, 5})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		name, sub, ok := snmpFilterOf(w.Index)
		if !ok {
			continue
		}
		mask := ""
		if b := BytesOf(w.Cols[2]); len(b) > 0 {
			mask = hex.EncodeToString(b)
		}
		out = append(out, M{"key": w.Key, "name": name, "subtree": sub, "subtreeName": subtreeLabel(sub),
			"included": Number(w.Cols[3]) != 2, "mask": mask})
	}
	return M{"filters": out}, nil
}

var (
	snmpFilterNameRe = regexp.MustCompile(`^[\x21-\x7e]{1,30}$`)
	snmpOidRe        = regexp.MustCompile(`^\d+(\.\d+)+$`)
)

// snmpFilterIndex is a row's index for a name and a subtree.
func snmpFilterIndex(name, subtree string) string {
	return strconv.Itoa(len(name)) + "." + joinInts(bytesToInts([]byte(name)), ".") + "." + subtree
}

func (r *R) snmpFilterAt(key string) M {
	v, _ := r.ReadSnmpFilters()
	for _, x := range v.(M)["filters"].(L) {
		if row := x.(M); row["key"] == key {
			return row
		}
	}
	return nil
}

func checkSnmpFilter(b map[string]any) (name, subtree string, err error) {
	name = strings.TrimSpace(jsOrEmpty(b["name"]))
	if !snmpFilterNameRe.MatchString(name) {
		return "", "", Fail("The filter name must be 1 to 30 characters with no spaces.")
	}
	subtree = strings.TrimPrefix(strings.TrimSpace(jsOrEmpty(b["subtree"])), ".")
	for _, kv := range SnmpFilterSubtrees {
		if strings.EqualFold(subtree, kv.Name) {
			subtree = kv.OID
		}
	}
	if !snmpOidRe.MatchString(subtree) || utf8.RuneCountInString(subtree) > 69 {
		return "", "", Fail("The object ID subtree must be an OID like 1.3.6.1.2.1.1, at most 69 characters.")
	}
	for _, p := range strings.Split(subtree, ".") {
		if n, e := strconv.ParseUint(p, 10, 32); e != nil || n > 4294967295 {
			return "", "", Fail("Each number of the object ID must be 0 to 4294967295.")
		}
	}
	if len(strings.Split(subtree, ".")) > 128-1-len(name) {
		return "", "", Fail("The object ID subtree is too long.")
	}
	return name, subtree, nil
}

func snmpFilterType(v any) int {
	if v == nil || Truthy(v) {
		return 1
	}
	return 2
}

// AddSnmpFilter adds a subtree to a notification filter (made when it is
// the filter's first row), included or excluded.
func (r *R) AddSnmpFilter(b map[string]any) (M, error) {
	name, sub, err := checkSnmpFilter(b)
	if err != nil {
		return nil, err
	}
	typ := snmpFilterType(b["included"])
	ix := snmpFilterIndex(name, sub)
	if r.snmpFilterAt(ix) != nil {
		return nil, Fail("That filter already has this object ID subtree.")
	}
	col := func(c int) string { return snmpFilter + "." + strconv.Itoa(c) + "." + ix }
	t, err := r.TryForms([]Form{
		{"type and createAndGo", [][]SetVBAlias{{I(col(3), typ), I(col(5), RowCreateAndGo)}}},
		{"createAndGo, then the type", [][]SetVBAlias{{I(col(5), RowCreateAndGo)}, {I(col(3), typ)}}},
	}, func() (bool, error) {
		row := r.snmpFilterAt(ix)
		return row != nil && row["included"] == (typ == 1), nil
	}, func() {
		if r.snmpFilterAt(ix) != nil {
			_ = r.SetVarbinds(I(col(5), RowDestroy))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["name"], out["subtree"], out["included"] = ix, name, sub, typ == 1
	return out, nil
}

// SetSnmpFilter changes whether a filter row includes or excludes its
// subtree (the GUI's Edit, "Include in filter").
func (r *R) SetSnmpFilter(b map[string]any) (M, error) {
	key := strings.TrimSpace(jsOrEmpty(b["key"]))
	row := r.snmpFilterAt(key)
	if row == nil {
		return nil, Fail("There is no such filter row.")
	}
	typ := snmpFilterType(b["included"])
	t, err := r.TryForms([]Form{{"type", [][]SetVBAlias{{I(snmpFilter+".3."+key, typ)}}}}, func() (bool, error) {
		now := r.snmpFilterAt(key)
		return now != nil && now["included"] == (typ == 1), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["included"] = key, typ == 1
	return out, nil
}

// DeleteSnmpFilter removes one filter row, named by its key.
func (r *R) DeleteSnmpFilter(b map[string]any) (M, error) {
	key := strings.TrimSpace(jsOrEmpty(b["key"]))
	if r.snmpFilterAt(key) == nil {
		return nil, Fail("There is no such filter row.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(snmpFilter+".5."+key, RowDestroy)}}}}, func() (bool, error) {
		return r.snmpFilterAt(key) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["deleted"] = key, true
	return out, nil
}
