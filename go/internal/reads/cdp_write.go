package reads

import (
	"bytes"
	"strconv"
)

// The CDP pages' writes (cdp.go): a port's CDP status and its three
// mismatch syslog choices (CDP Interface Settings), and clearing the CDP
// counters (CDP Statistics). Every write is read back.

// SetCdpInterface sets a port's CDP status and whether the switch logs a
// voice VLAN, native VLAN or duplex mismatch with a CDP neighbour on it.
// Only the fields given change. A mismatch choice is the port's bit in a
// PortList the whole switch shares: the list is read, the bit changed and
// the list written back.
func (r *R) SetCdpInterface(b map[string]any) (M, error) {
	ifx, err := checkFront(b["ifIndex"])
	if err != nil {
		return nil, err
	}
	out := M{"ifIndex": ifx, "refused": L{}}
	changed := false
	if v, ok := b["enabled"]; ok && v != nil {
		oid := cdpIf + ".2." + strconv.Itoa(ifx)
		on := Truthy(v)
		t, err := r.TryForms([]Form{{"CDP status", [][]SetVBAlias{{I(oid, tv(on))}}}}, func() (bool, error) {
			return IntIs(r.Int(oid), float64(tv(on))), nil
		}, nil, false)
		if err != nil {
			return nil, Fail("CDP status: " + err.Error())
		}
		out["enabled"], out["via"] = on, t.Via
		changed = true
	}
	for _, kv := range cdpLogLists {
		v, ok := b[kv.Name]
		if !ok || v == nil {
			continue
		}
		on := Truthy(v)
		vb := r.GetOne(kv.OID)
		if vb == nil || vb.IsErr() {
			return nil, Fail("The switch did not answer its mismatch list (" + kv.Name + ").")
		}
		list := append([]byte{}, BytesOf(vb.Value)...)
		i := (ifx - 1) / 8
		if i >= len(list) {
			return nil, Fail("The port is outside the switch's mismatch list.")
		}
		if on {
			list[i] |= 0x80 >> ((ifx - 1) % 8)
		} else {
			list[i] &^= 0x80 >> ((ifx - 1) % 8)
		}
		before := BytesOf(vb.Value)
		_, err := r.TryForms([]Form{{"the port's bit in the list", [][]SetVBAlias{{OCT(kv.OID, list)}}}}, func() (bool, error) {
			now := r.GetOne(kv.OID)
			return now != nil && !now.IsErr() && portBit(now.Value, ifx) == on, nil
		}, func() {
			if now := r.GetOne(kv.OID); now != nil && !bytes.Equal(BytesOf(now.Value), before) {
				_ = r.SetVarbinds(OCT(kv.OID, before))
			}
		}, false)
		if err != nil {
			return nil, Fail(kv.Name + ": " + err.Error())
		}
		out[kv.Name] = on
		changed = true
	}
	if !changed {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// ClearCdpCounters clears the CDP counters of one port, or of every port
// when ifIndex is 0 or missing.
func (r *R) ClearCdpCounters(ifIndex any) (M, error) {
	if ifIndex == nil || Number(ifIndex) == 0 {
		if err := r.SetVarbinds(I(cdpClearAll, 1)); err != nil {
			return nil, err
		}
		return M{"ifIndex": 0, "cleared": true}, nil
	}
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(cdpClearPort, ifx)); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "cleared": true}, nil
}
