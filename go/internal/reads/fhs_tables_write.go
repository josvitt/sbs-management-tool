package reads

import (
	"strconv"
	"strings"
)

// Neighbor Binding Table and Neighbor Prefix Table: Add, Edit and Delete of
// the static rows, and Clear Table (docs/SWITCH-NOTES.md, "The last settings
// of the switch's own pages").

var (
	nbRow     = fhsOID(4, "7.1")  // rlIpv6NbBindingTable, by VLAN and address
	nbClear   = fhsOID(4, "8.1")  // createAndGo in .7.1 clears the ones learned the way .8.1 says: 1 NDP, 2 DHCP
	prefixRow = fhsOID(4, "18.1") // rlIpv6NbPrefixTable, by VLAN, prefix and length
	prefixClr = fhsOID(4, "19.1.6.1")
)

func fhsRowAddr(vlan, address any, what string) (int, []int, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		if v = int(Number(vlan)); v != 1 {
			return 0, nil, Fail("The VLAN must be 1 to 4094.")
		}
	}
	b := v6Bytes(address)
	if b == nil {
		return 0, nil, Fail("The " + what + " must be an IPv6 address, such as 2001:db8::1.")
	}
	return v, b, nil
}

// fhsTableRow writes one static row: made when there is none, else its
// columns changed, or the row made again when the switch takes no change to
// one that is there.
func (r *R) fhsTableRow(status string, cols []SetVBAlias, same func() bool) (Tried, error) {
	create := append(append([]SetVBAlias{}, cols...), I(status, RowCreateAndGo))
	forms := []Form{{Name: "the row's columns and createAndGo in one PDU", Steps: [][]SetVBAlias{create}}}
	there := r.Int(status) != nil
	if there {
		forms = []Form{{Name: "the row's columns alone", Steps: [][]SetVBAlias{cols}},
			{Name: "destroy, then createAndGo", Steps: [][]SetVBAlias{{I(status, RowDestroy)}, create}}}
	}
	var undo func()
	if !there {
		undo = r.UndoPDU(I(status, RowDestroy))
	}
	return r.TryForms(forms, func() (bool, error) { return r.RowStatusIs(status, RowActive) && same(), nil }, undo, false)
}

// SetFhsBinding adds or changes a static binding: { vlan, address, ifIndex, mac }.
func (r *R) SetFhsBinding(p M) (M, error) {
	v, b, err := fhsRowAddr(p["vlan"], p["address"], "address")
	if err != nil {
		return nil, err
	}
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, Fail("Name the interface the address is on.")
	}
	mac, err := secCheckMac(p["mac"])
	if err != nil {
		return nil, err
	}
	ix := "." + strconv.Itoa(v) + "." + v6InetIdx(b)
	t, err := r.fhsTableRow(nbRow+".9"+ix, []SetVBAlias{I(nbRow+".4"+ix, ifx), OCT(nbRow+".5"+ix, mac)}, func() bool {
		got := r.Int(nbRow + ".4" + ix)
		return got != nil && int(*got) == ifx
	})
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["vlan"], out["address"] = v, strings.TrimSpace(String(p["address"]))
	return out, nil
}

// RemoveFhsBinding deletes one binding: { vlan, address }.
func (r *R) RemoveFhsBinding(p M) (M, error) {
	v, b, err := fhsRowAddr(p["vlan"], p["address"], "address")
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(nbRow+".9."+strconv.Itoa(v)+"."+v6InetIdx(b), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"removed": true}, nil
}

// ClearFhsTable is Clear Table: table is bindings or prefixes; which is
// static, dynamic or all. The switch forgets the learned rows by a row of its
// own; the static ones are deleted one by one.
func (r *R) ClearFhsTable(table, which any) (M, error) {
	row, origin, status := nbRow, ".6", ".9"
	clr := [][]SetVBAlias{{I(nbClear+".8.1", 1), I(nbClear+".7.1", RowCreateAndGo)}, {I(nbClear+".8.1", 2), I(nbClear+".7.1", RowCreateAndGo)}}
	switch table {
	case "bindings":
	case "prefixes":
		row, origin, status = prefixRow, ".5", ".8"
		clr = [][]SetVBAlias{{I(prefixClr, RowCreateAndGo)}}
	default:
		return nil, Fail("The table must be bindings or prefixes.")
	}
	if which != "static" && which != "dynamic" && which != "all" {
		return nil, Fail("Clear must be static, dynamic or all.")
	}
	gone := 0
	if which != "dynamic" {
		vbs, err := r.boundedWalk([]string{row + origin}, 2000, false)
		if err != nil {
			return nil, err
		}
		for _, vb := range vbs {
			if Number(vb.Value) != 1 {
				continue
			}
			if err := r.SetVarbinds(I(row+status+strings.TrimPrefix(vb.OID, row+origin), RowDestroy)); err != nil {
				return nil, err
			}
			gone++
		}
	}
	if which != "static" {
		for _, pdu := range clr {
			if err := r.SetVarbinds(pdu...); err != nil {
				return nil, err
			}
		}
	}
	return M{"cleared": which, "staticRemoved": gone}, nil
}

func fhsPrefixIndex(p M) (string, error) {
	v, b, err := fhsRowAddr(p["vlan"], p["prefix"], "prefix")
	if err != nil {
		return "", err
	}
	n, err := intIn(p["length"], 0, 128, "The prefix length")
	if err != nil {
		return "", err
	}
	return "." + strconv.Itoa(v) + "." + v6InetIdx(b) + "." + strconv.Itoa(n), nil
}

// SetFhsPrefix adds or changes a static prefix: { vlan, prefix, length, autoconfig }.
func (r *R) SetFhsPrefix(p M) (M, error) {
	ix, err := fhsPrefixIndex(p)
	if err != nil {
		return nil, err
	}
	auto := tv(Truthy(p["autoconfig"]))
	t, err := r.fhsTableRow(prefixRow+".8"+ix, []SetVBAlias{I(prefixRow+".6"+ix, auto)}, func() bool {
		got := r.Int(prefixRow + ".6" + ix)
		return got != nil && int(*got) == auto
	})
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["prefix"], out["length"] = strings.TrimSpace(String(p["prefix"])), p["length"]
	return out, nil
}

// RemoveFhsPrefix deletes one prefix: { vlan, prefix, length }.
func (r *R) RemoveFhsPrefix(p M) (M, error) {
	ix, err := fhsPrefixIndex(p)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(prefixRow+".8"+ix, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"removed": true}, nil
}
