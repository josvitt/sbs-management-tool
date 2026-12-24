package reads

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// Changing a notification recipient: every setting but its address, as the
// switch's own Edit window. docs/SWITCH-NOTES.md, "Recipients, stations and
// profile rules by every kind of address".

// scRecipient is one recipient as its rows hold it.
type scRecipient struct {
	recipientSet
	dest                          scDest
	target, params, notify        *scRow
	name, pIdx, address, portText string
}

// recipientAt reads the recipient whose target row is at idx.
func (b *scBundle) recipientAt(idx string) (scRecipient, error) {
	var none scRecipient
	targets := tableRows(b.walk(scTargetAddr), scTargetAddr)
	row := rowAt(targets, idx)
	if idx == "" || row == nil {
		return none, Fail("This recipient no longer exists on the switch. List the recipients again.")
	}
	c := scRecipient{target: row, name: idx, pIdx: idxStr(valBytes(row.cols[7]))}
	if row.has(7) {
		c.params = rowAt(tableRows(b.walk(scTargetParams), scTargetParams), c.pIdx)
	}
	if c.params == nil {
		return none, Fail("The recipient's parameters are missing on the switch, so it cannot be changed. Delete it and add it again.")
	}
	for _, o := range targets {
		if joinIdx(o.idx) != idx && o.has(7) && bytes.Equal(valBytes(o.cols[7]), valBytes(row.cols[7])) {
			return none, Fail("Another recipient shares this one's parameters, so it cannot be changed on its own.")
		}
	}
	taddr, tag := valBytes(row.cols[3]), row.latin1(6)
	domain := valOidStr(row.cols[2])
	c.address, c.portText, _ = readDest(domain, taddr)
	kind := map[string]int{scUDP6Domain: 2, scUDP6zDom: 4}[domain]
	d := scDest{diagHost: diagHost{kind: max(kind, 1), text: c.address}}
	d.bytes = sliceBytes(taddr, 0, max(0, len(taddr)-2))
	d.id = d.bytes
	if kind != 0 {
		if vbs, err := b.get([]string{scRlTargetAddrExt + ".1." + idx}); err == nil && len(vbs) > 0 {
			d.magic = BytesOf(vbs[0].Value)
		}
		d.id = d.magic
	}
	c.dest = d

	num := func(r *scRow, col int) int {
		if v := valInt(r.cols[col]); v.truthy() {
			return int(v.n)
		}
		return 0
	}
	port, _ := strconv.Atoi(c.portText)
	c.recipientSet = recipientSet{port: port, mp: num(c.params, 2), sm: num(c.params, 3), level: num(c.params, 5), nt: 1}
	for _, n := range tableRows(b.walk(scNotify), scNotify) {
		if n.has(2) && containsStr(tagsOf(tag), n.latin1(2)) {
			c.notify, c.nt = n, num(n, 3)
			break
		}
	}
	if c.nt == 2 {
		c.timeout, c.retries = num(row, 4), num(row, 5)
	}
	c.sec = string(valBytes(c.params.cols[4]))
	if c.community() {
		c.sec = ""
		for _, cc := range tableRows(b.walk(scCommunity), scCommunity) {
			if tag != "" && cc.latin1(6) == tag {
				c.sec = string(valBytes(cc.cols[2]))
				break
			}
		}
	}
	if f := rowAt(tableRows(b.walk(scFilterProfile), scFilterProfile), c.pIdx); f != nil {
		c.filter = string(valBytes(f.cols[1]))
	}
	return c, nil
}

// settings is the recipient as a request would give it.
func (c scRecipient) settings() map[string]any {
	out := map[string]any{"port": c.portText, "ntype": "trap", "version": map[int]string{0: "1", 1: "2c"}[c.mp]}
	if c.nt == 2 {
		out["ntype"] = "inform"
		out["timeout"] = strconv.FormatFloat(float64(c.timeout)/100, 'f', -1, 64)
		out["retries"] = strconv.Itoa(c.retries)
	}
	if c.community() {
		out["community"] = latin1Str([]byte(c.sec))
	} else {
		out["version"], out["user"] = "3", latin1Str([]byte(c.sec))
		if c.level >= 1 && c.level <= 3 {
			out["level"] = levelNames[c.level-1]
		}
	}
	return out
}

// planModifyRecipient changes what the request names of a recipient; what
// it leaves out stays. The timeout, retries and filter are changed in place;
// for the rest it is made again. The switch refuses another port for a row in
// use (lab, 24 Dec 2026), the rows' names and tag hold the type, version and
// community or user, and it sends only to a target made after its security
// name's mapping (lab, 17 Dec 2026).
func (b *scBundle) planModifyRecipient(key, r map[string]any) ([]scPlan, error) {
	was, err := b.recipientAt(keyIndex(key))
	if err != nil {
		return nil, err
	}
	filter := was.filter
	if f := prop(r, "filter"); f != Undefined {
		if s, ok := textOr(f); !ok || jsTrim(s) != filter {
			if filter, err = b.filterName(f); err != nil {
				return nil, err
			}
		}
	}
	want := was.recipientSet
	merged := was.settings()
	for _, k := range []string{"port", "ntype", "version", "community", "user", "level", "timeout", "retries"} {
		if v := prop(r, k); v != Undefined && !(Truthy(v) && String(v) == String(prop(merged, k))) {
			if n, ok := v.(float64); ok {
				v = NumStr(n) // a 0 is a number of tries, not "none given"
			}
			merged[k], want.port = v, 0
		}
	}
	if want.port == 0 { // something other than the filter was sent
		if want, err = recipientSetOf(merged); err != nil {
			return nil, err
		}
	}
	want.filter = filter
	if want == was.recipientSet {
		return nil, nil
	}
	if was.port == 0 {
		return nil, Fail("The recipient's address cannot be read, so it cannot be changed. Delete it and add it again.")
	}
	reads := func() error {
		b.walks = nil
		for _, row := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
			if a, _, _ := readDest(valOidStr(row.cols[2]), valBytes(row.cols[3])); a != was.address {
				continue
			}
			now, err := b.recipientAt(joinIdx(row.idx))
			if err == nil && bytes.Equal(now.dest.bytes, was.dest.bytes) && now.recipientSet == want {
				return b.rowActive(scTargetAddr+".9."+now.name, "the recipient")
			}
		}
		return Fail("The switch took the change but it does not read back.")
	}

	if err := b.noSuchRecipient(was.dest, want, was.name); err != nil {
		return nil, err
	}
	var again []scPlan
	for _, w := range recipientWays(was.dest, want) {
		pl, err := b.recipientAgain(key, was, w)
		if err != nil {
			return nil, err
		}
		pl.check = reads
		again = append(again, pl)
	}
	same := was.recipientSet
	same.timeout, same.retries, same.filter = want.timeout, want.retries, want.filter
	if want != same {
		return again, nil
	}
	var steps []scStep
	var set, undo []snmpx.SetVB
	put := func(vb, back snmpx.SetVB) { set, undo = append(set, vb), append(undo, back) }
	for _, x := range []struct {
		col       string
		was, want int
	}{{".4.", was.timeout, want.timeout}, {".5.", was.retries, want.retries}} {
		if x.was != x.want {
			put(vbInt(scTargetAddr+x.col+was.name, x.want), vbInt(scTargetAddr+x.col+was.name, x.was))
		}
	}
	if len(set) > 0 {
		steps = append(steps, scStep{title: "Change the target address row (snmpTargetAddrTable)", required: true, vbs: set, undo: undo})
	}
	var plans []scPlan
	for _, f := range filterPlans(was.pIdx, was.filter, want.filter) {
		plans = append(plans, scPlan{f.name, append(slices.Clone(steps), f.steps...), reads})
	}
	return append(plans, again...), nil
}

// filterPlans is a recipient's filter picked, changed or taken away.
func filterPlans(pIdx, was, want string) []scPlan {
	oid := scFilterProfile + ".1." + pIdx
	away := scStep{title: "Stop using the filter (snmpNotifyFilterProfileTable)", required: true,
		vbs: destroy(scFilterProfile + ".3." + pIdx), undo: filterStep(pIdx, was).vbs}
	switch {
	case want == was:
		return []scPlan{{name: "changed in place"}}
	case want == "":
		return []scPlan{{name: "changed in place", steps: []scStep{away}}}
	case was == "":
		return []scPlan{{name: "changed in place", steps: []scStep{filterStep(pIdx, want)}}}
	}
	return []scPlan{
		{name: "changed in place", steps: []scStep{{title: "Use another notification filter (snmpNotifyFilterProfileTable)", required: true,
			vbs: []snmpx.SetVB{vbOctet(oid, []byte(want))}, undo: []snmpx.SetVB{vbOctet(oid, []byte(was))}}}},
		{name: "changed in place, the filter's row made again", steps: []scStep{away, filterStep(pIdx, want)}},
	}
}

// recipientAgain takes a recipient's rows out and makes them again as rows.
// A refusal puts the old rows back.
func (b *scBundle) recipientAgain(key map[string]any, was scRecipient, rows recipientRows) (scPlan, error) {
	pl := scPlan{name: "made again"}
	if rows.way != "" {
		pl.name += ", " + rows.way
	}
	gone, err := b.planDeleteRecipient(key)
	if err != nil {
		return pl, err
	}
	late := b.renumber(was.dest)
	for i := range gone {
		gone[i].required, gone[i].undo, gone[i].lateUndo = true, b.rowsBack(gone[i].vbs), late
	}
	made := b.recipientSteps(rows, gone)
	for i := range made {
		made[i].late, made[i].lateUndo = late, late
	}
	pl.steps = append(gone, made...)
	return pl, nil
}

// removes says whether one of the steps destroys the row whose status is oid.
func removes(steps []scStep, oid string) bool {
	for _, st := range steps {
		for _, vb := range st.vbs {
			if vb.OID == oid && String(vb.Value) == "6" {
				return true
			}
		}
	}
	return false
}

// renumber puts the number that stands for an IPv6 address now where the
// rows' names, tags and rlTargetAddrMagicUsedInIndex hold the one from
// before: the switch may give the address another once its row is gone.
func (b *scBundle) renumber(d scDest) func([]snmpx.SetVB) []snmpx.SetVB {
	if len(d.magic) != 4 {
		return nil
	}
	// Every name and tag has the number after its "R-".
	mark := func(id []byte) []byte { return cat([]byte("R-"), id) }
	return func(vbs []snmpx.SetVB) []snmpx.SetVB {
		got, err := b.get([]string{scIPToIndex + "." + d.index()})
		if err != nil || len(got) == 0 || len(BytesOf(got[0].Value)) != 4 {
			return vbs
		}
		now := BytesOf(got[0].Value)
		out := slices.Clone(vbs)
		for i, vb := range out {
			out[i].OID = strings.TrimSuffix(strings.Replace(vb.OID+".", "."+idxStr(mark(d.id))+".", "."+idxStr(mark(now))+".", 1), ".")
			if strings.HasPrefix(vb.OID, scRlTargetAddrExt+".1.") {
				out[i].Value = now
			} else if v, ok := vb.Value.([]byte); ok {
				out[i].Value = bytes.Replace(v, mark(d.id), mark(now), 1)
			}
		}
		return out
	}
}

// rowsBack is the varbinds that make again the rows a step destroys, as
// they are now.
func (b *scBundle) rowsBack(gone []snmpx.SetVB) []snmpx.SetVB {
	var out []snmpx.SetVB
	for _, d := range gone {
		for _, t := range []struct {
			status string
			walks  []string
		}{
			{scTargetAddr + ".9.", []string{scTargetAddr, scRlTargetAddrExt, scTargetAddrExt}}, {scTargetParams + ".7.", []string{scTargetParams}},
			{scNotify + ".5.", []string{scNotify}}, {scFilterProfile + ".3.", []string{scFilterProfile}},
			{scCommunity + ".8.", []string{scCommunity}}, {scVacmS2G + ".5.", []string{scVacmS2G}},
		} {
			idx, ok := strings.CutPrefix(d.OID, t.status)
			if !ok {
				continue
			}
			for _, base := range t.walks {
				for _, vb := range b.walk(base) {
					col, ix, _ := strings.Cut(strings.TrimPrefix(vb.OID, base+"."), ".")
					if ix == idx && base+"."+col+"." != t.status {
						out = append(out, snmpx.SetVB{OID: vb.OID, Type: vb.Type, Value: vb.Value})
					}
				}
			}
			out = append(out, vbInt(t.status+idx, RowCreateAndGo))
		}
	}
	return out
}
