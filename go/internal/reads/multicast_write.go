package reads

import (
	"bytes"
	"strconv"
	"strings"
)

// The Multicast pages' bridge writes (multicast.go): bridge multicast
// filtering, a VLAN's forwarding method, a port's router port, Forward All
// and unregistered multicast settings. Each is read back before it counts.

// SetBridgeFiltering turns the bridge's multicast filtering on or off.
func (r *R) SetBridgeFiltering(on any) (M, error) {
	if on == nil {
		return nil, Fail("Say whether bridge multicast filtering is on.")
	}
	want := tvOf(on)
	t, err := r.TryForms([]Form{{"bridge multicast filtering", [][]SetVBAlias{{I(mcBridgeOID, want)}}}}, func() (bool, error) {
		return IntIs(r.Int(mcBridgeOID), float64(want)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["enabled"] = want == 1
	return out, nil
}

// mcVlanFamily checks a body's vlan and family (ipv4 or ipv6).
func mcVlanFamily(b map[string]any) (int, int, string, error) {
	v, err := CheckVlan(b["vlan"])
	if err != nil {
		return 0, 0, "", Fail("The VLAN must be 1 to 4094.")
	}
	fam := strings.ToLower(jsOrEmpty(b["family"]))
	t := McFamily[fam]
	if t == 0 {
		return 0, 0, "", Fail("The IP version must be ipv4 or ipv6.")
	}
	return v, t, fam, nil
}

// SetForwardingMethod sets how a VLAN forwards IPv4 or IPv6 multicast: by
// MAC group address, IP group address or source-specific IP group address.
func (r *R) SetForwardingMethod(b map[string]any) (M, error) {
	v, t, fam, err := mcVlanFamily(b)
	if err != nil {
		return nil, err
	}
	m := McForwarding[strings.ToLower(jsOrEmpty(b["method"]))]
	if m == 0 {
		return nil, Fail("The forwarding method must be mac-group, ip-group or ip-src-group.")
	}
	oid := mcForwardTable + ".3." + strconv.Itoa(t) + "." + strconv.Itoa(v)
	tr, err := r.TryForms([]Form{{"forwarding method", [][]SetVBAlias{{I(oid, m)}}}}, func() (bool, error) {
		return IntIs(r.Int(oid), float64(m)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := tr.M()
	out["vlan"], out["family"], out["method"] = v, fam, b["method"]
	return out, nil
}

// withPortBit is list with ifx's bit set or cleared (bit 1 of byte 0 is
// port 1), grown to reach it when the switch sent a shorter list.
func withPortBit(list []byte, ifx int, on bool) []byte {
	out := append([]byte{}, list...)
	i := (ifx - 1) / 8
	for len(out) <= i {
		out = append(out, 0)
	}
	if on {
		out[i] |= 0x80 >> ((ifx - 1) % 8)
	} else {
		out[i] &^= 0x80 >> ((ifx - 1) % 8)
	}
	return out
}

// mcPortState checks a body's ifIndex and state (static, forbidden or
// none).
func mcPortState(b map[string]any) (int, string, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return 0, "", err
	}
	st := strings.ToLower(jsOrEmpty(b["state"]))
	if st != "static" && st != "forbidden" && st != "none" {
		return 0, "", Fail("The state must be static, forbidden or none.")
	}
	return ifx, st, nil
}

// setStaticForbidden puts one port in a static list, a forbidden list or
// neither, in one PDU, and reads both lists back.
func (r *R) setStaticForbidden(what, staticOID, forbiddenOID string, ifx int, st string) (Tried, error) {
	vbs, err := r.GetChunk([]string{staticOID, forbiddenOID})
	if err != nil {
		return Tried{}, err
	}
	if len(vbs) != 2 || vbs[0].IsErr() || vbs[1].IsErr() {
		return Tried{}, Fail("The switch did not answer its " + what + " port lists.")
	}
	st0, fb0 := BytesOf(vbs[0].Value), BytesOf(vbs[1].Value)
	stat, forb := withPortBit(st0, ifx, st == "static"), withPortBit(fb0, ifx, st == "forbidden")
	// A port leaves one list before it joins the other, so the switch never
	// sees it in both.
	var steps [][]SetVBAlias
	switch st {
	case "static":
		steps = [][]SetVBAlias{{OCT(forbiddenOID, forb)}, {OCT(staticOID, stat)}}
	case "forbidden":
		steps = [][]SetVBAlias{{OCT(staticOID, stat)}, {OCT(forbiddenOID, forb)}}
	default:
		steps = [][]SetVBAlias{{OCT(staticOID, stat), OCT(forbiddenOID, forb)}}
	}
	return r.TryForms([]Form{{what + " port lists", steps}}, func() (bool, error) {
		now, err := r.GetChunk([]string{staticOID, forbiddenOID})
		if err != nil || len(now) != 2 {
			return false, err
		}
		return portBit(now[0].Value, ifx) == (st == "static") && portBit(now[1].Value, ifx) == (st == "forbidden"), nil
	}, func() {
		now, err := r.GetChunk([]string{staticOID, forbiddenOID})
		if err == nil && len(now) == 2 && (!bytes.Equal(BytesOf(now[0].Value), st0) || !bytes.Equal(BytesOf(now[1].Value), fb0)) {
			_ = r.SetVarbinds(OCT(staticOID, st0))
			_ = r.SetVarbinds(OCT(forbiddenOID, fb0))
		}
	}, false)
}

// SetRouterPort makes a port a static or forbidden multicast router port
// of a VLAN for IPv4 or IPv6, or neither (learned dynamically, if at all).
func (r *R) SetRouterPort(b map[string]any) (M, error) {
	v, t, fam, err := mcVlanFamily(b)
	if err != nil {
		return nil, err
	}
	ifx, st, err := mcPortState(b)
	if err != nil {
		return nil, err
	}
	k := "." + strconv.Itoa(t) + "." + strconv.Itoa(v)
	tr, err := r.setStaticForbidden("multicast router", mcSnoopTable+".11"+k, mcSnoopTable+".12"+k, ifx, st)
	if err != nil {
		return nil, err
	}
	out := tr.M()
	out["vlan"], out["family"], out["ifIndex"], out["state"] = v, fam, ifx, st
	return out, nil
}

// SetForwardAll makes a port a static or forbidden Forward All port of a
// VLAN, or neither.
func (r *R) SetForwardAll(b map[string]any) (M, error) {
	v, err := CheckVlan(b["vlan"])
	if err != nil {
		return nil, Fail("The VLAN must be 1 to 4094.")
	}
	ifx, st, err := mcPortState(b)
	if err != nil {
		return nil, err
	}
	k := "." + strconv.Itoa(v)
	tr, err := r.setStaticForbidden("Forward All", mcFwdAllTable+".2"+k, mcFwdAllTable+".3"+k, ifx, st)
	if err != nil {
		return nil, err
	}
	out := tr.M()
	out["vlan"], out["ifIndex"], out["state"] = v, ifx, st
	return out, nil
}

// SetUnregistered sets whether a port forwards or filters unregistered
// multicast.
func (r *R) SetUnregistered(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(jsOrEmpty(b["mode"]))
	if mode != "forwarding" && mode != "filtering" {
		return nil, Fail("The mode must be forwarding or filtering.")
	}
	on := mode == "filtering"
	vb := r.GetOne(mcUnregOID)
	if vb == nil || vb.IsErr() {
		return nil, Fail("The switch did not answer its unregistered multicast port list.")
	}
	before := BytesOf(vb.Value)
	tr, err := r.TryForms([]Form{{"the port's bit in the list", [][]SetVBAlias{{OCT(mcUnregOID, withPortBit(before, ifx, on))}}}}, func() (bool, error) {
		now := r.GetOne(mcUnregOID)
		return now != nil && !now.IsErr() && portBit(now.Value, ifx) == on, nil
	}, func() {
		if now := r.GetOne(mcUnregOID); now != nil && !bytes.Equal(BytesOf(now.Value), before) {
			_ = r.SetVarbinds(OCT(mcUnregOID, before))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := tr.M()
	out["ifIndex"], out["mode"] = ifx, mode
	return out, nil
}
