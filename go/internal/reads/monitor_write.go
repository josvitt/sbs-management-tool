package reads

import (
	"bytes"
	"strings"
)

// switch-monitor.js writes: RMON alarms and port history, sFlow collectors
// and port sampling. Encoded from the rows the switch made itself
// (docs/SWITCH-NOTES.md, "RMON and sFlow"). Nothing here saves the
// configuration.

const (
	rmonOwner   = "sbs-management-tool"
	rcvrOwner   = "local"
	rcvrTimeout = 2147483647
	esValid     = 1
	esCreate    = 2
	esInvalid   = 4
)

func freeIndex(lists ...L) (int, error) {
	used := map[int]bool{}
	for _, l := range lists {
		for _, x := range l {
			used[int(Number(x.(M)["index"]))] = true
		}
	}
	i := 1
	for used[i] {
		i++
	}
	if i > 65535 {
		return 0, Fail("The switch has no free RMON index.")
	}
	return i, nil
}

// createEntry makes an RMON row (EntryStatus): the forms in turn until the
// row reads back valid; a form that fails is undone (invalid).
func (r *R) createEntry(entry string, statusCol, ix int, cols []SetVBAlias, check func() bool) (Tried, error) {
	stOID := entry + "." + itoa(statusCol) + "." + itoa(ix)
	st := func(v int) SetVBAlias { return I(stOID, v) }
	with := func(a []SetVBAlias, b ...SetVBAlias) []SetVBAlias { return append(append([]SetVBAlias{}, a...), b...) }
	return r.TryForms([]Form{
		{"createRequest, columns, valid", [][]SetVBAlias{{st(esCreate)}, cols, {st(esValid)}}},
		{"createRequest with columns, then valid", [][]SetVBAlias{with([]SetVBAlias{st(esCreate)}, cols...), {st(esValid)}}},
		{"columns and valid in one PDU", [][]SetVBAlias{with(cols, st(esValid))}},
	}, func() (bool, error) { return IntIs(r.Int(stOID), esValid) && (check == nil || check()), nil }, r.UndoPDU(st(esInvalid)), false)
}

func (r *R) removeEntry(entry string, statusCol, ix int) error {
	return r.SetVarbinds(I(entry+"."+itoa(statusCol)+"."+itoa(ix), esInvalid))
}

func wholeNumber(v any, what string, lo, hi float64) (int, error) {
	n, ok := whole(v)
	if !ok || n < lo || n > hi {
		return 0, Fail(what + " is " + NumStr(lo) + " to " + NumStr(hi) + ".")
	}
	return int(n), nil
}

func keyOf(m map[int]string, want string) int {
	for k, v := range m {
		if v == want {
			return k
		}
	}
	return 0
}

// AddAlarm is addAlarm: the event it raises first, then the alarm pointing
// at it for both crossings; a refused alarm takes its event away again.
func (r *R) AddAlarm(p map[string]any) (M, error) {
	variable, err := r.DB.Resolve(strOr(p["variable"]))
	if err != nil || p["variable"] == nil {
		name := "(empty)"
		if Truthy(p["variable"]) {
			name = String(p["variable"])
		}
		return nil, Fail("Unknown object to watch: " + name + ".")
	}
	if e, inst := r.DB.EntryFor(variable); (e != nil && inst == "") || len(strings.Split(variable, ".")) < 4 {
		return nil, Fail("The object to watch must name one instance, such as ifInErrors.4.")
	}
	intervalSec, err := wholeNumber(p["intervalSec"], "Check every", 1, 2147483647)
	if err != nil {
		return nil, err
	}
	rising, err := wholeNumber(p["rising"], "The raise number", -2147483648, 2147483647)
	if err != nil {
		return nil, err
	}
	falling, err := wholeNumber(p["falling"], "The clear number", -2147483648, 2147483647)
	if err != nil {
		return nil, err
	}
	if falling >= rising {
		return nil, Fail("The clear number must be below the raise number.")
	}
	st := "delta"
	if Truthy(p["sampleType"]) {
		st = String(p["sampleType"])
	}
	sample := keyOf(sampleType, st)
	if sample == 0 {
		return nil, Fail("Compare must be delta or absolute.")
	}
	act := "log"
	if Truthy(p["action"]) {
		act = String(p["action"])
	}
	typ := keyOf(eventType, act)
	if typ == 0 || typ == 1 {
		return nil, Fail("Then must be log, trap or logAndTrap.")
	}
	desc := jsTrim(strOr(p["description"]))
	if u := []rune(desc); len(u) > 127 {
		desc = string(u[:127])
	}
	if desc == "" {
		return nil, Fail("A message is required.")
	}
	now := r.readRmon()
	ix, err := freeIndex(now["events"].(L), now["alarms"].(L))
	if err != nil {
		return nil, err
	}
	s := "." + itoa(ix)
	ev, err := r.createEntry(rmonEvent, 7, ix, []SetVBAlias{OCT(rmonEvent+".2"+s, desc), I(rmonEvent+".3"+s, typ), OCT(rmonEvent+".6"+s, rmonOwner)}, nil)
	if err != nil {
		return nil, err
	}
	at := func(c int) string { return rmonAlarm + "." + itoa(c) + s }
	al, err := r.createEntry(rmonAlarm, 12, ix, []SetVBAlias{I(at(2), intervalSec), {OID: at(3), Type: 6, Value: variable}, I(at(4), sample),
		I(at(6), 3), I(at(7), rising), I(at(8), falling), I(at(9), ix), I(at(10), ix), OCT(at(11), rmonOwner)},
		func() bool { return IntIs(r.Int(at(7)), float64(rising)) })
	if err != nil {
		_ = r.removeEntry(rmonEvent, 7, ix)
		return nil, Fail("The switch refused the alarm, so its event was removed again (" + err.Error() + ").")
	}
	return M{"index": ix, "variable": variable, "via": M{"event": ev.Via, "alarm": al.Via}}, nil
}

// RemoveAlarm is removeAlarm: the alarm, and the events it raised that no
// other alarm uses.
func (r *R) RemoveAlarm(index any) (M, error) {
	ix, err := wholeNumber(index, "The alarm index", 1, 65535)
	if err != nil {
		return nil, err
	}
	now := r.readRmon()
	var a M
	var others []M
	for _, x := range now["alarms"].(L) {
		if m := x.(M); int(Number(m["index"])) == ix {
			a = m
		} else {
			others = append(others, m)
		}
	}
	if a == nil {
		return nil, Fail("There is no alarm " + itoa(ix) + ".")
	}
	if err := r.removeEntry(rmonAlarm, 12, ix); err != nil {
		return nil, err
	}
	removed := L{}
	var seen []float64
	for _, e := range []any{a["risingEvent"], a["fallingEvent"]} {
		if !Truthy(e) {
			continue
		}
		n := Number(e)
		dup := false
		for _, x := range seen {
			if x == n {
				dup = true
			}
		}
		if dup {
			continue
		}
		seen = append(seen, n)
		used := false
		for _, o := range others {
			if Number(o["risingEvent"]) == n && o["risingEvent"] != nil || Number(o["fallingEvent"]) == n && o["fallingEvent"] != nil {
				used = true
			}
		}
		if used {
			continue
		}
		have := false
		for _, x := range now["events"].(L) {
			if Number(x.(M)["index"]) == n {
				have = true
			}
		}
		if !have {
			continue
		}
		_ = r.removeEntry(rmonEvent, 7, int(n))
		removed = append(removed, n)
	}
	return M{"removed": ix, "events": removed}, nil
}

// AddHistory is addHistory: one port's samples every intervalSec, buckets kept.
func (r *R) AddHistory(p map[string]any) (M, error) {
	ifx, err := wholeNumber(p["ifIndex"], "The port", 1, 999)
	if err != nil {
		return nil, err
	}
	interval, err := wholeNumber(p["intervalSec"], "The interval", 1, 3600)
	if err != nil {
		return nil, err
	}
	buckets, err := wholeNumber(p["buckets"], "Samples to keep", 1, 65535)
	if err != nil {
		return nil, err
	}
	ix, err := freeIndex(r.readRmon()["history"].(L))
	if err != nil {
		return nil, err
	}
	at := func(c int) string { return rmonHC + "." + itoa(c) + "." + itoa(ix) }
	t, err := r.createEntry(rmonHC, 7, ix, []SetVBAlias{{OID: at(2), Type: 6, Value: ifIndexOID + "." + itoa(ifx)}, I(at(3), buckets), I(at(5), interval), OCT(at(6), rmonOwner)}, nil)
	if err != nil {
		return nil, err
	}
	return M{"index": ix, "ifIndex": ifx, "via": t.Via}, nil
}

// RemoveHistory is removeHistory.
func (r *R) RemoveHistory(index any) (M, error) {
	ix, err := wholeNumber(index, "The history index", 1, 65535)
	if err != nil {
		return nil, err
	}
	found := false
	for _, x := range r.readRmon()["history"].(L) {
		if int(Number(x.(M)["index"])) == ix {
			found = true
		}
	}
	if !found {
		return nil, Fail("There is no history " + itoa(ix) + ".")
	}
	if err := r.removeEntry(rmonHC, 7, ix); err != nil {
		return nil, err
	}
	return M{"removed": ix}, nil
}

// SetReceiver is setReceiver: one receiver row pointed at a collector.
func (r *R) SetReceiver(p map[string]any) (M, error) {
	ix, err := wholeNumber(p["index"], "The collector number", 1, 65535)
	if err != nil {
		return nil, err
	}
	addrText := jsTrim(strOr(p["address"]))
	a, err := checkRelayIP(addrText)
	if err != nil && !strings.Contains(err.Error(), "single host") {
		return nil, Fail("The collector address must be an IPv4 address.")
	}
	_ = a
	m := dottedRe.FindStringSubmatch(addrText)
	port := p["port"]
	if port == nil {
		port = 6343.0
	}
	pt, err := wholeNumber(port, "The UDP port", 1, 65535)
	if err != nil {
		return nil, err
	}
	md := p["maxDatagram"]
	if md == nil {
		md = 1400.0
	}
	mx, err := wholeNumber(md, "The largest datagram", 200, 9116)
	if err != nil {
		return nil, err
	}
	var addr []byte
	for _, x := range m[1:] {
		addr = append(addr, byte(Number(x)))
	}
	at := func(c int) string { return sfRcvr + "." + itoa(c) + "." + itoa(ix) }
	owner := []SetVBAlias{OCT(at(2), rcvrOwner), I(at(3), rcvrTimeout)}
	rest := []SetVBAlias{I(at(4), mx), I(at(5), 1), OCT(at(6), addr), I(at(7), pt)}
	t, err := r.TryForms([]Form{
		{"owner and timeout as the switch makes them, then the rest", [][]SetVBAlias{owner, rest}},
		{"every column in one PDU", [][]SetVBAlias{append(append([]SetVBAlias{}, owner...), rest...)}},
	}, func() (bool, error) {
		b := r.GetBytes(at(6))
		return b != nil && bytes.Equal(b, addr) && IntIs(r.Int(at(7)), float64(pt)), nil
	}, func() { _, _ = r.releaseReceiver(ix) }, false)
	if err != nil {
		return nil, err
	}
	return M{"index": ix, "address": m[0], "port": pt, "maxDatagram": mx, "via": t.Via, "refused": strs(t.Refused)}, nil
}

// releaseReceiver frees a receiver row; the owner reading back empty decides.
func (r *R) releaseReceiver(ix int) (Tried, error) {
	at := func(c int) string { return sfRcvr + "." + itoa(c) + "." + itoa(ix) }
	return r.TryForms([]Form{
		{"timeout 0", [][]SetVBAlias{{I(at(3), 0)}}},
		{"owner empty and timeout 0 in one PDU", [][]SetVBAlias{{OCT(at(2), ""), I(at(3), 0)}}},
		{"address 0.0.0.0, then owner empty", [][]SetVBAlias{{I(at(5), 1), OCT(at(6), make([]byte, 4))}, {OCT(at(2), "")}}},
		{"owner empty", [][]SetVBAlias{{OCT(at(2), "")}}},
	}, func() (bool, error) { b := r.GetBytes(at(2)); return b != nil && len(b) == 0, nil }, nil, false)
}

// RemoveReceiver is removeReceiver: every port sampling to it stops first.
func (r *R) RemoveReceiver(index any) (M, error) {
	ix, err := wholeNumber(index, "The collector number", 1, 65535)
	if err != nil {
		return nil, err
	}
	f := r.readSflow()
	found := false
	for _, x := range f["receivers"].(L) {
		if int(Number(x.(M)["index"])) == ix {
			found = true
		}
	}
	if !found {
		return nil, Fail("There is no collector " + itoa(ix) + ".")
	}
	for _, x := range f["samplers"].(L) {
		if m := x.(M); m["receiver"] != nil && Number(m["receiver"]) == float64(ix) {
			if err := r.SetVarbinds(I(sfFS+".3."+String(m["key"]), 0)); err != nil {
				return nil, err
			}
		}
	}
	for _, x := range f["pollers"].(L) {
		if m := x.(M); m["receiver"] != nil && Number(m["receiver"]) == float64(ix) {
			if err := r.SetVarbinds(I(sfCP+".3."+String(m["key"]), 0)); err != nil {
				return nil, err
			}
		}
	}
	t, err := r.releaseReceiver(ix)
	if err != nil {
		return nil, err
	}
	return M{"removed": ix, "via": t.Via, "refused": strs(t.Refused)}, nil
}

func samplerKey(ifx int) string {
	src := ifIndexOID + "." + itoa(ifx)
	return itoa(len(strings.Split(src, "."))) + "." + src + ".1"
}

// SetPortSampling is setPortSampling: each port's flow sampler and, when
// intervalSec is above 0, its counter poller; a port that fails puts back
// the ports done before it.
func (r *R) SetPortSampling(p map[string]any) (M, error) {
	list, ok := p["ifIndexes"].([]any)
	if !ok {
		list = []any{p["ifIndex"]}
	}
	var ifs []int
	for _, v := range list {
		n, err := wholeNumber(v, "The port", 1, 999)
		if err != nil {
			return nil, err
		}
		ifs = append(ifs, n)
	}
	if len(ifs) == 0 {
		return nil, Fail("Choose at least one port.")
	}
	receiver, err := wholeNumber(p["receiver"], "The collector number", 1, 65535)
	if err != nil {
		return nil, err
	}
	rate, err := wholeNumber(p["rate"], "The sampling rate", 1, 16777215)
	if err != nil {
		return nil, err
	}
	iv := p["intervalSec"]
	if iv == nil {
		iv = 0.0
	}
	interval, err := wholeNumber(iv, "The counter interval", 0, 86400)
	if err != nil {
		return nil, err
	}
	header := 0
	if p["headerSize"] != nil && p["headerSize"] != "" {
		if header, err = wholeNumber(p["headerSize"], "The maximum header size", 20, 256); err != nil {
			return nil, err
		}
	}
	f := r.readSflow()
	var rc M
	for _, x := range f["receivers"].(L) {
		if int(Number(x.(M)["index"])) == receiver {
			rc = x.(M)
			break
		}
	}
	if rc == nil || !Truthy(rc["owner"]) {
		return nil, Fail("Collector " + itoa(receiver) + " is not set up.")
	}
	before, beforeCp := map[string]M{}, map[string]M{}
	for _, x := range f["samplers"].(L) {
		before[String(x.(M)["key"])] = x.(M)
	}
	for _, x := range f["pollers"].(L) {
		beforeCp[String(x.(M)["key"])] = x.(M)
	}
	done := L{}
	var failure error
	for _, ifx := range ifs {
		k := samplerKey(ifx)
		if _, ok := before[k]; !ok {
			failure = Fail("ifIndex " + itoa(ifx) + " has no sFlow sampler on this switch.")
			break
		}
		vbs := []SetVBAlias{I(sfFS+".3."+k, receiver), I(sfFS+".4."+k, rate)}
		if header != 0 {
			vbs = append(vbs, I(sfFS+".5."+k, header))
		}
		if err := r.SetVarbinds(vbs...); err != nil {
			failure = err
			break
		}
		done = append(done, ifx)
		if interval != 0 {
			if err := r.SetVarbinds(I(sfCP+".3."+k, receiver), I(sfCP+".4."+k, interval)); err != nil {
				failure = err
				break
			}
		}
	}
	if failure != nil {
		for _, d := range done {
			k := samplerKey(d.(int))
			was, wasCp := before[k], beforeCp[k]
			if header != 0 && was != nil && Number(was["headerSize"]) > 0 {
				_ = r.SetVarbinds(I(sfFS+".5."+k, int(Number(was["headerSize"]))))
			}
			if was != nil && Truthy(was["receiver"]) {
				_ = r.SetVarbinds(I(sfFS+".3."+k, int(Number(was["receiver"]))), I(sfFS+".4."+k, int(Number(was["rate"]))))
			} else {
				_ = r.SetVarbinds(I(sfFS+".3."+k, 0))
			}
			if interval != 0 {
				if wasCp != nil && Truthy(wasCp["receiver"]) {
					_ = r.SetVarbinds(I(sfCP+".3."+k, int(Number(wasCp["receiver"]))), I(sfCP+".4."+k, int(Number(wasCp["intervalSec"]))))
				} else {
					_ = r.SetVarbinds(I(sfCP+".3."+k, 0))
				}
			}
		}
		return nil, Fail("The switch refused sampling, so the ports set before it were put back (" + failure.Error() + ").")
	}
	out := M{"ifIndexes": done, "receiver": receiver, "rate": rate, "intervalSec": interval}
	if header != 0 {
		out["headerSize"] = header
	}
	return out, nil
}

// StopPortSampling is stopPortSampling.
func (r *R) StopPortSampling(ifIndex any) (M, error) {
	ifx, err := wholeNumber(ifIndex, "The port", 1, 999)
	if err != nil {
		return nil, err
	}
	k := samplerKey(ifx)
	f := r.readSflow()
	for _, x := range f["samplers"].(L) {
		if m := x.(M); m["key"] == k && Truthy(m["receiver"]) {
			if err := r.SetVarbinds(I(sfFS+".3."+k, 0)); err != nil {
				return nil, err
			}
			break
		}
	}
	for _, x := range f["pollers"].(L) {
		if m := x.(M); m["key"] == k && Truthy(m["receiver"]) {
			if err := r.SetVarbinds(I(sfCP+".3."+k, 0)); err != nil {
				return nil, err
			}
			break
		}
	}
	return M{"ifIndex": ifx}, nil
}
