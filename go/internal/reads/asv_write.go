package reads

import (
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The Auto-Surveillance VLAN pages' writes (asv.go): the general settings,
// the surveillance traffic sources and each interface's membership choice.
// Every write is read back before it counts.

// asvMaxSources is how many sources the switch holds, MAC addresses and
// OUIs together (Cisco's Auto Surveillance VLAN guide for the C1200/C1300).
const asvMaxSources = 32

// SetAsvSettings sets any of the ASV VLAN (0 for none), the CoS (0 to 7)
// and the membership aging time in minutes (1 to 43200, 1 minute to 30
// days), in one PDU.
func (r *R) SetAsvSettings(b map[string]any) (M, error) {
	type field struct {
		name, oid string
		lo, hi    int
		what      string
	}
	fields := []field{
		{"vlan", asvVlan, 0, 4094, "The Auto Surveillance-VLAN ID must be None or 1 to 4094."},
		{"cos", asvCos, 0, 7, "The CoS must be 0 to 7."},
		{"aging", asvAging, 1, 43200, "The membership aging time must be 1 minute to 30 days."},
	}
	var vbs []SetVBAlias
	want := map[string]int{}
	out := M{}
	for _, f := range fields {
		v, ok := b[f.name]
		if !ok || v == nil {
			continue
		}
		n := Number(v)
		if !isWhole(n) || n < float64(f.lo) || n > float64(f.hi) {
			return nil, Fail(f.what)
		}
		vbs = append(vbs, I(f.oid, int(n)))
		want[f.oid] = int(n)
		out[f.name] = int(n)
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	forms := []Form{{"together", [][]SetVBAlias{vbs}}}
	if len(vbs) > 1 {
		one := [][]SetVBAlias{}
		for _, vb := range vbs {
			one = append(one, []SetVBAlias{vb})
		}
		forms = append(forms, Form{"one at a time", one})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		for oid, n := range want {
			if !IntIs(r.Int(oid), float64(n)) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	m := t.M()
	for k, v := range out {
		m[k] = v
	}
	return m, nil
}

// asvSourceSpec is a source as the page names it: its type, OUI (3 bytes)
// or MAC address (6), and the row's index.
func asvSourceSpec(kind, source any) (mac []byte, oui bool, index string, err error) {
	h := secMacSepRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(jsOrEmpty(source))), "")
	switch strings.ToLower(jsOrEmpty(kind)) {
	case "oui":
		if len(h) != 6 {
			return nil, false, "", Fail("An OUI prefix is 3 bytes, like 00:11:aa.")
		}
		oui = true
		h += "000000"
	case "mac":
		if len(h) != 12 {
			return nil, false, "", Fail("The MAC address must be like 00:11:aa:01:02:03.")
		}
	default:
		return nil, false, "", Fail("The source type must be oui or mac.")
	}
	mac, e := hex.DecodeString(h)
	if e != nil {
		return nil, false, "", Fail("The source must be hexadecimal, like 00:11:aa.")
	}
	flag := 2
	if oui {
		flag = 1
	}
	return mac, oui, joinInts(bytesToInts(mac), ".") + "." + strconv.Itoa(flag), nil
}

func (r *R) asvSourceAt(key string) M {
	for _, x := range r.readAsvSources() {
		if row := x.(M); row["key"] == key {
			return row
		}
	}
	return nil
}

// AddAsvSource adds a surveillance traffic source: an OUI prefix or a MAC
// address, with an optional description of up to 32 characters.
func (r *R) AddAsvSource(b map[string]any) (M, error) {
	mac, oui, ix, err := asvSourceSpec(b["type"], b["source"])
	if err != nil {
		return nil, err
	}
	desc := strings.TrimSpace(jsOrEmpty(b["description"]))
	if utf8.RuneCountInString(desc) > 32 {
		return nil, Fail("The description must be 32 characters or fewer.")
	}
	have := r.readAsvSources()
	if r.asvSourceAt(ix) != nil {
		return nil, Fail("That source is already in the table.")
	}
	if len(have) >= asvMaxSources {
		return nil, Fail("The table is full: the switch holds " + strconv.Itoa(asvMaxSources) + " sources.")
	}
	col := func(c int) string { return asvSources + "." + strconv.Itoa(c) + "." + ix }
	create := []SetVBAlias{I(col(6), RowCreateAndGo)}
	if desc != "" {
		create = append([]SetVBAlias{OCT(col(3), []byte(desc))}, create...)
	}
	forms := []Form{{"createAndGo with the description", [][]SetVBAlias{create}}}
	if desc != "" {
		forms = append(forms, Form{"createAndGo, then the description", [][]SetVBAlias{{I(col(6), RowCreateAndGo)}, {OCT(col(3), []byte(desc))}}})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		row := r.asvSourceAt(ix)
		return row != nil && row["description"] == desc, nil
	}, func() {
		if r.asvSourceAt(ix) != nil {
			_ = r.SetVarbinds(I(col(6), RowDestroy))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	kind := "mac"
	if oui {
		kind = "oui"
	}
	out["key"], out["type"], out["source"], out["description"] = ix, kind, asvSourceText(bytesToInts(mac), oui), desc
	return out, nil
}

// DeleteAsvSource removes a surveillance traffic source, named by its key
// (the row's index, as the read gives it).
func (r *R) DeleteAsvSource(b map[string]any) (M, error) {
	key := strings.TrimSpace(jsOrEmpty(b["key"]))
	ix := strings.Split(key, ".")
	n := make([]int, len(ix))
	for i, x := range ix {
		v, err := strconv.Atoi(x)
		if err != nil {
			return nil, Fail("Name the source to delete.")
		}
		n[i] = v
	}
	if _, _, ok := asvSourceOf(n); !ok {
		return nil, Fail("Name the source to delete.")
	}
	if r.asvSourceAt(key) == nil {
		return nil, Fail("There is no such source.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(asvSources+".6."+key, RowDestroy)}}}}, func() (bool, error) {
		return r.asvSourceAt(key) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["deleted"] = key, true
	return out, nil
}

// SetAsvInterface sets whether a port or port channel may join the Auto
// Surveillance VLAN (Auto Surveillance VLAN Membership).
func (r *R) SetAsvInterface(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	v, ok := b["enabled"]
	if !ok || v == nil {
		return nil, Fail("Name a setting to change.")
	}
	on := Truthy(v)
	oid := asvIfs + ".1." + strconv.Itoa(ifx)
	t, err := r.TryForms([]Form{{"membership", [][]SetVBAlias{{I(oid, tv(on))}}}}, func() (bool, error) {
		return IntIs(r.Int(oid), float64(tv(on))), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["enabled"] = ifx, on
	return out, nil
}

// SetAsvSourceDescription changes a source's description (the GUI's Edit).
func (r *R) SetAsvSourceDescription(b map[string]any) (M, error) {
	key := strings.TrimSpace(jsOrEmpty(b["key"]))
	if r.asvSourceAt(key) == nil {
		return nil, Fail("There is no such source.")
	}
	desc := strings.TrimSpace(jsOrEmpty(b["description"]))
	if utf8.RuneCountInString(desc) > 32 {
		return nil, Fail("The description must be 32 characters or fewer.")
	}
	t, err := r.TryForms([]Form{{"description", [][]SetVBAlias{{OCT(asvSources+".3."+key, []byte(desc))}}}}, func() (bool, error) {
		row := r.asvSourceAt(key)
		return row != nil && row["description"] == desc, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["description"] = key, desc
	return out, nil
}
