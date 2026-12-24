package reads

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The SNMP > Views page: SNMP-VIEW-BASED-ACM-MIB's vacmViewTreeFamilyTable,
// INDEX { vacmViewTreeFamilyViewName, vacmViewTreeFamilySubtree }, both with
// their length first. Columns: .3 mask, .4 type (included 1, excluded 2),
// .5 storage type (readOnly 5 on the switch's own Default and DefaultSuper),
// .6 RowStatus. docs/SWITCH-NOTES.md, "SNMP views", says what was proven.

const viewReadOnly = 5

// The switch's page takes 1, then numbers or a star for any number.
var viewOidRe = regexp.MustCompile(`^1(\.(\d+|\*))*$`)

// viewRow is one row of the table, its index read.
type viewRow struct {
	name     []byte
	arcs     []int
	mask     []byte
	included bool
	readOnly bool
	index    string
}

// subtree is the row's OID as the switch's page shows it: a star for each
// number the mask leaves open.
func (v viewRow) subtree() string {
	parts := make([]string, len(v.arcs))
	for i, n := range v.arcs {
		parts[i] = strconv.Itoa(n)
		if i/8 < len(v.mask) && v.mask[i/8]&(0x80>>(i%8)) == 0 {
			parts[i] = "*"
		}
	}
	return strings.Join(parts, ".")
}

func (b *scBundle) viewRows() []viewRow {
	var out []viewRow
	for _, v := range tableRows(b.walk(scVacmViews), scVacmViews) {
		name := prefixName(v.idx)
		if len(name) == 0 || len(v.idx) <= 2+len(name) {
			continue
		}
		row := viewRow{name: name, arcs: v.idx[2+len(name):], included: Number(v.cols[4]) != 2,
			readOnly: Number(v.cols[5]) == viewReadOnly, index: joinIdx(v.idx)}
		if v.has(3) {
			row.mask = valBytes(v.cols[3])
		}
		out = append(out, row)
	}
	return out
}

// viewUsers is each view's groups and communities, by name, and the views
// the credential this app connects with reads, writes or is sent traps by.
func (b *scBundle) viewUsers(meta SnmpMeta) (users map[string][]string, own map[string]bool) {
	users, own = map[string][]string{}, map[string]bool{}
	mine := b.ownGroups(meta)
	for _, a := range tableRows(b.walk(scVacmAccess), scVacmAccess) {
		group := prefixName(a.idx)
		if len(group) == 0 {
			continue
		}
		who := "group " + strings.TrimPrefix(showName(group), "G_")
		if name := ownGroupCommunity(group); name != nil {
			who = "community " + showName(name)
		}
		for c := 5; c <= 7; c++ {
			if !a.has(c) {
				continue
			}
			view := latin1Str(valBytes(a.cols[c]))
			if view == "" {
				continue
			}
			if !containsStr(users[view], who) {
				users[view] = append(users[view], who)
			}
			for _, g := range mine {
				if bytes.Equal(g, group) {
					own[view] = true
				}
			}
		}
	}
	return users, own
}

// ownGroupCommunity is the community whose own group this is, or nil: V_SNR-
// or, for a management station on IPv6, V_SNV6R-, then the community and 4
// bytes (zeros for every station, an IPv4 address, or an IPv6 one's number).
func ownGroupCommunity(group []byte) []byte {
	for _, p := range []string{"V_SNR-", "V_SNV6R-"} {
		if rest, ok := bytes.CutPrefix(group, []byte(p)); ok && len(rest) > 4 {
			return rest[:len(rest)-4]
		}
	}
	return nil
}

// ownGroups is the VACM groups the credential in use belongs to.
func (b *scBundle) ownGroups(meta SnmpMeta) [][]byte {
	v3 := metaStr(meta.Version) == "3"
	want := [][]byte{latin1Of(orStr(meta.User))}
	if !v3 {
		name := orStr(meta.Community)
		if name == "" {
			return nil
		}
		want = [][]byte{cat([]byte("SNR-"), latin1Of(name), make([]byte, 4))}
		for _, c := range tableRows(b.walk(scCommunity), scCommunity) {
			if c.has(2) && c.has(3) && bytes.Equal(valBytes(c.cols[2]), latin1Of(name)) {
				want = append(want, valBytes(c.cols[3]))
			}
		}
	}
	var out [][]byte
	for _, g := range tableRows(b.walk(scVacmS2G), scVacmS2G) {
		raw := bufOf(g.idx)
		if len(raw) < 3 || (raw[0] == 3) != v3 || !g.has(3) {
			continue
		}
		for _, w := range want {
			if bytes.Equal(raw[2:], w) {
				out = append(out, valBytes(g.cols[3]))
				break
			}
		}
	}
	return out
}

// viewSubtree reads the object ID typed or picked: its arcs, and the mask
// for its stars (none when it has no star, as the listed choices are sent).
func viewSubtree(v string) (arcs []int, mask []byte, err error) {
	v = strings.TrimPrefix(jsTrim(v), ".")
	for _, kv := range SnmpFilterSubtrees {
		if strings.EqualFold(v, kv.Name) {
			v = kv.OID
		}
	}
	if len(v) > 69 || !viewOidRe.MatchString(v) {
		return nil, nil, Fail("The object ID subtree must start with 1, like 1.3.6.1.2.1.1, with a number or * after each dot, at most 69 characters.")
	}
	parts := strings.Split(v, ".")
	bits, open := make([]byte, (len(parts)+7)/8), false
	for i, p := range parts {
		if p == "*" {
			open, arcs = true, append(arcs, 0)
			continue
		}
		n, e := strconv.ParseUint(p, 10, 32)
		if e != nil {
			return nil, nil, Fail("Each number of the object ID must be 0 to 4294967295.")
		}
		arcs = append(arcs, int(n))
		bits[i/8] |= 0x80 >> (i % 8)
	}
	if open {
		mask = bits
	}
	return arcs, mask, nil
}

// planAddView is the page's Add: one row, a subtree included in or excluded
// from a view, which is made by its first row.
func (b *scBundle) planAddView(r map[string]any, meta SnmpMeta) ([]scStep, func() error, error) {
	view, _ := textOr(prop(r, "view"))
	name := jsTrim(view)
	if !snmpFilterNameRe.MatchString(name) {
		return nil, nil, Fail("The view name must be 1 to 30 characters with no spaces.")
	}
	sub, _ := textOr(prop(r, "subtree"))
	arcs, mask, err := viewSubtree(sub)
	if err != nil {
		return nil, nil, err
	}
	index := lenIdx(nil, []byte(name)) + "." + strconv.Itoa(len(arcs)) + "." + joinIdx(arcs)
	for _, v := range b.viewRows() {
		if v.index == index {
			return nil, nil, Fail("The view " + name + " already has this object ID subtree.")
		}
		if string(v.name) == name && v.readOnly {
			return nil, nil, Fail("The view " + name + " is the switch's own and must stay as it is.")
		}
	}
	typ := snmpFilterType(prop(r, "included"))
	if _, own := b.viewUsers(meta); typ == 2 && own[name] {
		return nil, nil, Fail("This app connects through the view " + name + ", so a part of it must be left out on the switch's web page, not here.")
	}
	vbs := []snmpx.SetVB{vbOctet(scVacmViews+".3."+index, mask), vbInt(scVacmViews+".4."+index, typ), vbInt(scVacmViews+".6."+index, RowCreateAndGo)}
	want := viewRow{arcs: arcs, mask: mask}.subtree()
	return []scStep{{title: "Add " + want + " to view " + name, required: true, vbs: vbs}}, func() error {
		for _, v := range (&scBundle{r: b.r}).viewRows() {
			if v.index == index && v.included == (typ == 1) && v.subtree() == want {
				return nil
			}
		}
		return Fail("The switch took the view but does not show it.")
	}, nil
}

// planDeleteView is the page's Delete: one row, never the switch's own, and
// never a part this app reads or writes the switch through.
func (b *scBundle) planDeleteView(key map[string]any, meta SnmpMeta) ([]scStep, func() error, error) {
	index := String(or(prop(key, "index"), ""))
	for _, v := range b.viewRows() {
		if v.index != index {
			continue
		}
		name := latin1Str(v.name)
		if v.readOnly {
			return nil, nil, Fail("The view " + name + " is the switch's own and cannot be deleted.")
		}
		if _, own := b.viewUsers(meta); v.included && own[name] {
			return nil, nil, Fail("This app connects through the view " + name + ": it must stay, or the app would lose the switch.")
		}
		return []scStep{{title: "Delete " + v.subtree() + " from view " + name, required: true, vbs: []snmpx.SetVB{vbInt(scVacmViews+".6."+index, RowDestroy)}}},
			func() error {
				for _, x := range (&scBundle{r: b.r}).viewRows() {
					if x.index == index {
						return Fail("The switch took the change but still shows the view.")
					}
				}
				return nil
			}, nil
	}
	return nil, nil, Fail("There is no such view row.")
}
