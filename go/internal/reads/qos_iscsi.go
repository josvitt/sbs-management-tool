package reads

import (
	"net/netip"
	"strconv"
	"strings"
)

// iSCSI QoS (CISCOSB-qosappl, rlIscsiQos): the switch's QoS > General >
// iSCSI page. Decoded from .253's own rows in the full OID survey
// (11-12 Dec 2026, firmware 4.1.9.92): the flow table holds the two
// default targets, TCP 860 and 3260 at any address, indexed
// <port>.<flow type 1 ipv4>.<InetAddressType 1>.<4>.<a.b.c.d>, with only
// the RowStatus column (.5) readable; the profile table has one row (1):
// VPT (.2), DSCP (.3), queue (.4).
var (
	iscsiEnable  = V + ".232.1.1.0"
	iscsiFlows   = V + ".232.1.2.1"
	iscsiProfile = V + ".232.1.3.1"
)

// readIscsi is the iSCSI settings: on, the targets watched and what their
// frames are given.
func (r *R) readIscsi() any {
	on := r.Int(iscsiEnable)
	if on == nil {
		return nil
	}
	flows := L{}
	for _, w := range noErr(r.WalkColumns(iscsiFlows, []int{5})) {
		if f := iscsiFlowOf(w.Index); f != nil {
			flows = append(flows, f)
		}
	}
	out := M{"on": *on == 1, "flows": flows, "vpt": nil, "dscp": nil, "queue": nil}
	if rows := noErr(r.WalkColumns(iscsiProfile, []int{2, 3, 4})); len(rows) > 0 {
		c := rows[0].Cols
		out["vpt"], out["dscp"], out["queue"] = qnum(c[2]), qnum(c[3]), qnum(c[4])
	}
	return out
}

// iscsiFlowOf decodes a flow row's index; nil for one it can't read.
func iscsiFlowOf(ix []int) M {
	if len(ix) < 4 || ix[3] != len(ix)-4 {
		return nil
	}
	f := M{"port": ix[0], "index": joinInts(ix, ".")}
	switch {
	case ix[2] == 1 && ix[3] == 4:
		a := ix[4:]
		f["address"] = strconv.Itoa(a[0]) + "." + strconv.Itoa(a[1]) + "." + strconv.Itoa(a[2]) + "." + strconv.Itoa(a[3])
		if f["address"] == "0.0.0.0" {
			f["address"] = "any"
		}
	default:
		return nil
	}
	return f
}

// SetIscsi turns iSCSI QoS on or off (rlIscsiQosEnable, TruthValue).
func (r *R) SetIscsi(on bool) (M, error) {
	want := 2
	if on {
		want = 1
	}
	if err := r.SetVarbinds(I(iscsiEnable, want)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(iscsiEnable), float64(want)) {
		return nil, Fail("iSCSI did not change.")
	}
	return M{"on": on}, nil
}

// SetIscsiProfile sets what iSCSI frames are given: the VLAN priority
// (VPT, 0-7), the DSCP (0-63) and the egress queue (1-8), one PDU to the
// profile's row 1, read back.
func (r *R) SetIscsiProfile(vpt, dscp, queue any) (M, error) {
	v, err := qosCheckInt(vpt, 0, 7, "The VPT")
	if err != nil {
		return nil, err
	}
	d, err := qosCheckInt(dscp, 0, 63, "The DSCP")
	if err != nil {
		return nil, err
	}
	q, err := qosCheckQueue(queue)
	if err != nil {
		return nil, err
	}
	col := func(c int) string { return iscsiProfile + "." + strconv.Itoa(c) + ".1" }
	if err := r.SetVarbinds(I(col(2), v), I(col(3), d), I(col(4), q)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(col(2)), float64(v)) || !IntIs(r.Int(col(3)), float64(d)) || !IntIs(r.Int(col(4)), float64(q)) {
		return nil, Fail("The iSCSI settings did not change.")
	}
	return M{"vpt": v, "dscp": d, "queue": q}, nil
}

// iscsiFlowIndex is a flow row's index for a TCP port and an IPv4 address
// ("any" or empty is 0.0.0.0), as the switch's own rows are indexed.
func iscsiFlowIndex(port, address any) (string, error) {
	p, err := qosCheckInt(port, 1, 65535, "The TCP port")
	if err != nil {
		return "", err
	}
	a := strings.TrimSpace(String(address))
	if address == nil || a == "" || strings.EqualFold(a, "any") {
		a = "0.0.0.0"
	}
	ip, perr := netip.ParseAddr(a)
	if perr != nil || !ip.Is4() {
		return "", Fail("The target address must be an IPv4 address or any.")
	}
	b := ip.As4()
	return strconv.Itoa(p) + ".1.1.4." + strconv.Itoa(int(b[0])) + "." + strconv.Itoa(int(b[1])) + "." + strconv.Itoa(int(b[2])) + "." + strconv.Itoa(int(b[3])), nil
}

// AddIscsiFlow adds a target to watch: createAndGo on the RowStatus (the
// table's only writable column), read back.
func (r *R) AddIscsiFlow(port, address any) (M, error) {
	ix, err := iscsiFlowIndex(port, address)
	if err != nil {
		return nil, err
	}
	st := iscsiFlows + ".5." + ix
	if IntIs(r.Int(st), RowActive) {
		return nil, Fail("That target is already in the list.")
	}
	if err := r.SetVarbinds(I(st, RowCreateAndGo)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(st), RowActive) {
		return nil, Fail("The switch did not add the target.")
	}
	return M{"index": ix}, nil
}

// RemoveIscsiFlow removes a watched target by its row index.
func (r *R) RemoveIscsiFlow(port, address any) (M, error) {
	ix, err := iscsiFlowIndex(port, address)
	if err != nil {
		return nil, err
	}
	st := iscsiFlows + ".5." + ix
	if r.Int(st) == nil {
		return nil, Fail("There is no such target.")
	}
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(st) != nil {
		return nil, Fail("The switch did not remove the target.")
	}
	return M{"index": ix}, nil
}
