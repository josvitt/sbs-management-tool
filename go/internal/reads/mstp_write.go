package reads

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

// The MSTP pages' writes (mstp.go). The region and the VLAN mapping go
// through the pending configuration: copy the active one to it first, so a
// change left there by someone else is not applied with ours, then change it
// and copy it to the active one. Every write is read back.

const (
	mstpCopyPendingToActive = 1
	mstpCopyActiveToPending = 2
)

// MstpWait is how long a write waits for the switch to finish copying one
// configuration to the other: .253 answers the SET at once and copies a
// moment later (4.1.9.92, 14 Dec 2026). Tests shorten it.
var MstpWait = 6 * time.Second

// mstpUntil asks ok again every quarter second until it says yes or
// MstpWait runs out.
func mstpUntil(ok func() bool) bool {
	end := time.Now().Add(MstpWait)
	for {
		if ok() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// mstpDigestsSame says whether the active and pending configurations
// carry the same digest, which they do once a copy has finished. A switch
// that doesn't answer them isn't waited for.
func (r *R) mstpDigestsSame() bool {
	vbs, err := r.GetChunk([]string{mstpBase + ".16.0", mstpBase + ".17.0"})
	if err != nil || len(vbs) != 2 {
		return false
	}
	if vbs[0].IsErr() || vbs[1].IsErr() {
		return true
	}
	return bytes.Equal(BytesOf(vbs[0].Value), BytesOf(vbs[1].Value))
}

// mstpCopy sets PendingAction and waits for the copy to finish.
func (r *R) mstpCopy(action int) error {
	if err := r.SetVarbinds(I(mstpAction, action)); err != nil {
		return err
	}
	mstpUntil(r.mstpDigestsSame)
	return nil
}

func (r *R) mstpFreshPending() error {
	return r.mstpCopy(mstpCopyActiveToPending)
}

// mstpThroughPending copies the active configuration to the pending one,
// waits for it, makes the changes there and copies it back to the active
// one. (TryForms has no wait between steps, so these writes use
// mstpPending instead.)
func (r *R) mstpThroughPending(changes [][]SetVBAlias) error {
	if err := r.mstpCopy(mstpCopyActiveToPending); err != nil {
		return err
	}
	for _, step := range changes {
		if err := r.SetVarbinds(step...); err != nil {
			_ = r.mstpFreshPending()
			return err
		}
	}
	return r.mstpCopy(mstpCopyPendingToActive)
}

// mstpPending makes changes through the pending configuration and waits for
// them to read back, as TryForms does with one form: a refusal or a change
// that never reads back leaves the pending configuration as the active one.
func (r *R) mstpPending(name string, changes [][]SetVBAlias, readsBack func() bool) (Tried, error) {
	if err := r.mstpThroughPending(changes); err != nil {
		return Tried{}, err
	}
	if !mstpUntil(readsBack) {
		_ = r.mstpFreshPending()
		return Tried{}, Fail("The switch took the change but it does not read back.")
	}
	return Tried{Via: name, Refused: []string{}}, nil
}

// SetMstpProperties sets the region name (1 to 32 characters), the revision
// (0 to 65535) and the max hops (1 to 40). Only the fields given change.
func (r *R) SetMstpProperties(b map[string]any) (M, error) {
	out := M{}
	var pending []SetVBAlias
	name, hasName := b["name"]
	if hasName && name != nil {
		n := strings.TrimSpace(String(name))
		if n == "" || len(n) > 32 || strings.ContainsAny(n, "\x00\"") {
			return nil, Fail("The region name must be 1 to 32 characters.")
		}
		pending = append(pending, OCT(mstpPendName, n))
		name = n
	}
	rev, hasRev := b["revision"]
	if hasRev && rev != nil {
		n := Number(rev)
		if n != float64(int(n)) || n < 0 || n > 65535 {
			return nil, Fail("The revision must be a whole number from 0 to 65535.")
		}
		pending = append(pending, I(mstpPendRev, int(n)))
	}
	if len(pending) > 0 {
		t, err := r.mstpPending("pending, then copied to active", [][]SetVBAlias{pending}, func() bool {
			if hasName && name != nil {
				vb := r.GetOne(mstpName)
				if vb == nil || nameText(vb.Value) != name {
					return false
				}
			}
			return !(hasRev && rev != nil && !IntIs(r.Int(mstpRevision), Number(rev)))
		})
		if err != nil {
			return nil, Fail("The region: " + err.Error())
		}
		out["region"] = t.M()
	}
	if h, ok := b["maxHops"]; ok && h != nil {
		n := Number(h)
		if n != float64(int(n)) || n < 1 || n > 40 {
			return nil, Fail("The max hops must be a whole number from 1 to 40.")
		}
		t, err := r.TryForms([]Form{{"max hops", [][]SetVBAlias{{I(mstpMaxHops, int(n))}}}}, func() (bool, error) {
			return IntIs(r.Int(mstpMaxHops), n), nil
		}, nil, false)
		if err != nil {
			return nil, Fail("The max hops: " + err.Error())
		}
		out["maxHops"] = t.M()
	}
	if len(out) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

func checkMstInstance(v any) (int, error) {
	n := Number(v)
	if n != float64(int(n)) || n < 1 || n > 4094 {
		return 0, Fail("The MSTP instance ID must be a whole number from 1 to 4094.")
	}
	return int(n), nil
}

// mstpInternal is the instance table row an instance number points at, or 0.
func (r *R) mstpInternal(id int) int {
	if p := r.Int(mstpSwInst + ".2." + strconv.Itoa(id)); p != nil {
		return int(*p)
	}
	return 0
}

// mstpKey is the index of an instance's rows in the instance, instance port
// and instance VLAN tables: its number where the instance table has a row
// under it, else the internal row its number points at (readMstp says why),
// or 0 when the instance does not exist.
func (r *R) mstpKey(id int) int {
	internal := r.mstpInternal(id)
	if internal == 0 {
		return 0
	}
	if r.Int(mstpInst+".12."+strconv.Itoa(id)) != nil {
		return id
	}
	return internal
}

// mstpActiveGroupsAre says whether each VLAN's active group is want.
func (r *R) mstpActiveGroupsAre(vlans []int, want int) bool {
	for i := 0; i < len(vlans); i += 30 {
		var oids []string
		for _, v := range vlans[i:min(len(vlans), i+30)] {
			oids = append(oids, mstpVlanTable+".2."+strconv.Itoa(v))
		}
		vbs, err := r.GetChunk(oids)
		if err != nil || len(vbs) != len(oids) {
			return false
		}
		for _, vb := range vbs {
			if vb.IsErr() || Number(vb.Value) != float64(want) {
				return false
			}
		}
	}
	return true
}

func groupSteps(vlans []int, group int) [][]SetVBAlias {
	var steps [][]SetVBAlias
	for i := 0; i < len(vlans); i += 30 {
		var step []SetVBAlias
		for _, v := range vlans[i:min(len(vlans), i+30)] {
			step = append(step, I(mstpVlanTable+".3."+strconv.Itoa(v), group))
		}
		steps = append(steps, step)
	}
	return steps
}

// MapMstpVlans puts VLANs in an MSTP instance, making the instance first
// when it is new. A VLAN's group is the instance's number (on .253 a group
// naming the internal row is refused: "MSTP instance 1 does not exist").
func (r *R) MapMstpVlans(b map[string]any) (M, error) {
	id, err := checkMstInstance(b["instance"])
	if err != nil {
		return nil, err
	}
	vlans, err := ParseVlanRanges(jsOrEmpty(b["vlans"]))
	if err != nil {
		return nil, err
	}
	made := false
	if r.mstpInternal(id) == 0 {
		if err := r.SetVarbinds(I(mstpSwInst+".3."+strconv.Itoa(id), RowCreateAndGo)); err != nil {
			return nil, Fail("The switch did not make MSTP instance " + strconv.Itoa(id) + ": " + err.Error())
		}
		made = true
	}
	if r.mstpInternal(id) == 0 {
		return nil, Fail("The switch did not make MSTP instance " + strconv.Itoa(id) + ".")
	}
	t, err := r.mstpPending("pending group, then copied to active", groupSteps(vlans, id), func() bool { return r.mstpActiveGroupsAre(vlans, id) })
	if err != nil {
		if made {
			_ = r.SetVarbinds(I(mstpSwInst+".3."+strconv.Itoa(id), RowDestroy))
		}
		return nil, err
	}
	out := t.M()
	out["instance"], out["vlans"], out["made"] = id, VlanRanges(vlans), made
	return out, nil
}

// UnmapMstpVlans takes VLANs out of an MSTP instance, back to the CIST
// (instance 0). An instance left with no VLAN is deleted, since the switch
// keeps none without one on its page. The switch refuses to delete an
// instance while the active configuration still maps a VLAN to it, so the
// delete waits for the copy.
func (r *R) UnmapMstpVlans(b map[string]any) (M, error) {
	id, err := checkMstInstance(b["instance"])
	if err != nil {
		return nil, err
	}
	key := r.mstpKey(id)
	if key == 0 {
		return nil, Fail("There is no MSTP instance " + strconv.Itoa(id) + ".")
	}
	var vlans []int
	if s := strings.TrimSpace(jsOrEmpty(b["vlans"])); s != "" {
		if vlans, err = ParseVlanRanges(s); err != nil {
			return nil, err
		}
	} else {
		vlans = r.mstpVlansOf(key)
	}
	out := M{"instance": id, "vlans": VlanRanges(vlans), "refused": L{}}
	if len(vlans) > 0 {
		t, err := r.mstpPending("pending group 0, then copied to active", groupSteps(vlans, 0), func() bool { return r.mstpActiveGroupsAre(vlans, 0) })
		if err != nil {
			return nil, err
		}
		out = t.M()
		out["instance"], out["vlans"] = id, VlanRanges(vlans)
	}
	if len(r.mstpVlansOf(key)) == 0 {
		rs := mstpSwInst + ".3." + strconv.Itoa(id)
		var last error
		mstpUntil(func() bool {
			last = r.SetVarbinds(I(rs, RowDestroy))
			return last == nil
		})
		if last != nil {
			return nil, Fail("The VLANs left instance " + strconv.Itoa(id) + ", but the switch kept the instance: " + last.Error())
		}
		out["deleted"] = r.mstpInternal(id) == 0
	}
	return out, nil
}

// mstpVlansOf is the VLANs an instance holds in the active configuration,
// by its key (mstpKey).
func (r *R) mstpVlansOf(key int) []int {
	k := strconv.Itoa(key)
	vbs, err := r.GetChunk([]string{mstpInstVlans + ".3.1." + k, mstpInstVlans + ".4.1." + k, mstpInstVlans + ".5.1." + k, mstpInstVlans + ".6.1." + k})
	if err != nil || len(vbs) != 4 {
		return nil
	}
	cols := map[int]any{}
	for i, vb := range vbs {
		if !vb.IsErr() {
			cols[3+i] = vb.Value
		}
	}
	return mstpVlans(cols)
}

// SetMstpInstancePriority sets an instance's bridge priority (0 to 61440,
// in steps of 4096).
func (r *R) SetMstpInstancePriority(instance, priority any) (M, error) {
	id, err := checkMstInstance(instance)
	if err != nil {
		return nil, err
	}
	n, err := checkBridgePriority(priority)
	if err != nil {
		return nil, err
	}
	key := r.mstpKey(id)
	if key == 0 {
		return nil, Fail("There is no MSTP instance " + strconv.Itoa(id) + ".")
	}
	oid := mstpInst + ".12." + strconv.Itoa(key)
	t, err := r.TryForms([]Form{{"priority", [][]SetVBAlias{{I(oid, n)}}}}, func() (bool, error) { return IntIs(r.Int(oid), float64(n)), nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["instance"], out["priority"] = id, n
	return out, nil
}

// SetMstpInstancePort sets a port's priority (0 to 240, in steps of 16) and
// path cost (0 for the switch's own, up to 200000000) in one instance.
func (r *R) SetMstpInstancePort(b map[string]any) (M, error) {
	id, err := checkMstInstance(b["instance"])
	if err != nil {
		return nil, err
	}
	port := Number(b["port"])
	if port != float64(int(port)) || port < 1 || port > 4096 {
		return nil, Fail("The port must be a bridge port number.")
	}
	row := r.mstpKey(id)
	if row == 0 {
		return nil, Fail("There is no MSTP instance " + strconv.Itoa(id) + ".")
	}
	key := strconv.Itoa(row) + "." + strconv.Itoa(int(port))
	var vbs []SetVBAlias
	want := map[string]float64{}
	if v, ok := b["priority"]; ok && v != nil {
		n := Number(v)
		if n != float64(int(n)) || n < 0 || n > 240 || int(n)%16 != 0 {
			return nil, Fail("The interface priority must be 0 to 240, in steps of 16.")
		}
		vbs = append(vbs, I(mstpPort+".3."+key, int(n)))
		want[mstpPort+".3."+key] = n
	}
	if v, ok := b["adminCost"]; ok && v != nil {
		n := Number(v)
		if n != float64(int(n)) || n < 0 || n > 200000000 {
			return nil, Fail("The path cost must be 0 (the switch's own) to 200000000.")
		}
		vbs = append(vbs, I(mstpPort+".12."+key, int(n)))
		want[mstpPort+".12."+key] = n
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	forms := []Form{{"one PDU", [][]SetVBAlias{vbs}}}
	if len(vbs) > 1 {
		forms = append(forms, Form{"one at a time", [][]SetVBAlias{{vbs[0]}, {vbs[1]}}})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		for oid, n := range want {
			if !IntIs(r.Int(oid), n) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["instance"], out["port"] = id, int(port)
	return out, nil
}
