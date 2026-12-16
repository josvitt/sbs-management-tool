package labtests

import (
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// VLANs, the voice VLAN, port channels and a port's own settings. Every
// change is put back, and nothing is saved to startup. The port (default 4)
// should have nothing plugged in: it joins a port channel and leaves it,
// and its speed is fixed for a moment.
//
//  1. Read everything it will touch.
//  2. VLANs: two test VLANs (one in the first 1024 and one in the last
//     block of the VLAN bitmap) created with a name, renamed. They are
//     deleted at the end.
//  3. Voice VLAN: CoS, DSCP, the voice VLAN itself (moved to a test VLAN),
//     the phone-maker CoS, rewrite and aging, the mode (through Off, as the
//     card does), a phone maker added and deleted, and in phone-maker mode
//     the port's own voice VLAN on and off. Each is put back.
//  4. Port channel: the port joins a free channel as static, is switched to
//     LACP (out and back in, as the editor does), and is taken out.
//  5. The port's settings: description, flow control, MDI/MDIX, and a fixed
//     speed and duplex with auto-negotiation off, then back.
//  6. Delete the test VLANs, compare everything with step 1, put back
//     anything that still differs.
//
// Writes go through the app's routes and, where the panel builds them, the
// panel's own code (public/src, run by labkit.PageWrites).
func init() {
	register(Test{Name: "vlans", Usage: "[port ifIndex] [--vlans=1001,3999]", Run: runVlans})
}

const (
	vlanName = "1.3.6.1.2.1.17.7.1.4.3.1.1" // dot1qVlanStaticName
	voiceB   = vendor + ".48.54"
	lagAgg   = "1.2.840.10006.300.43.1.1.1.1.6"
	lagKey   = "1.2.840.10006.300.43.1.2.1.1.4"
	lagState = "1.2.840.10006.300.43.1.2.1.1.20"
	testOUI  = "AC-DE-48" // a private OUI, no real phone has it
	ouiIdx   = "172.222.72"
)

var voice = map[string]string{
	"adminState": voiceB + ".6", "adminVid": voiceB + ".8", "autoVpt": voiceB + ".11.1.1", "autoDscp": voiceB + ".11.1.2",
	"ouiPriority": voiceB + ".12.1", "ouiRemark": voiceB + ".12.2", "ouiAging": voiceB + ".12.6",
	"ouiDescr": voiceB + ".12.4.1.2", "ouiRowStatus": voiceB + ".12.4.1.3",
	"portEnable": voiceB + ".12.5.1.1", "portVlanIdx": voiceB + ".12.5.1.2", "portSecure": voiceB + ".12.5.1.3", "portQos": voiceB + ".12.5.1.5",
}

var voiceScalars = []string{"adminState", "adminVid", "autoVpt", "autoDscp", "ouiPriority", "ouiRemark", "ouiAging"}

var ifSet = []struct{ key, oid string }{
	{"speed", vendor + ".43.1.1.15"}, {"duplex", vendor + ".43.1.1.3"}, {"autoneg", vendor + ".43.1.1.16"},
	{"flow", vendor + ".43.1.1.14"}, {"mdix", vendor + ".43.1.1.28"}, {"alias", "1.3.6.1.2.1.31.1.1.1.18"},
}

// The port's switchport settings: joining a channel must leave them alone.
var portSw = []string{"vlanSwitchPortModeCategory", "vlanPortModeState", "vlanAccessPortModeVlanId",
	"vlanTrunkPortModeNativeVlanId", "vlanTrunkModeList1to1024", "vlanTrunkModeList1025to2048",
	"vlanTrunkModeList2049to3072", "vlanTrunkModeList3073to4094"}

func ifSetOID(key string) string {
	for _, x := range ifSet {
		if x.key == key {
			return x.oid
		}
	}
	return ""
}

func runVlans(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	is := itoa(ifx)
	want := []int{1001, 3999}
	if v, ok := a.Flags["vlans"]; ok {
		want = nil
		for _, p := range strings.Split(v, ",") {
			n, err := strconv.Atoi(p)
			if err != nil || n < 2 || n > 4094 {
				k.Say("--vlans takes VLANs 2 to 4094, such as --vlans=1001,3999")
				return 2
			}
			want = append(want, n)
		}
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	w, err := k.LoadPageWrites("vlan", "")
	if err != nil {
		k.Check("load the page's write code", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	defer w.Close()
	s := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host})
	setR := func(vbs any) labkit.J { return setResult(w, s, vbs) }
	num := func(oid string) (int64, bool) { return k.Num(oid) }
	numS := func(oid string) string {
		if n, ok := k.Num(oid); ok {
			return strconv.FormatInt(n, 10)
		}
		return "null"
	}
	text := func(oid string) (string, bool) { return k.Text(oid) }
	var listOIDs []string
	for _, o := range w.Get("VLAN_LIST_OIDS").L() {
		listOIDs = append(listOIDs, k.Resolve(o.S()))
	}
	sviIf := k.Resolve(w.S("SVI_IP.ifIndex"))

	var objects []string
	for _, o := range listOIDs {
		objects = append(objects, o+".0")
	}
	for _, n := range voiceScalars {
		objects = append(objects, voice[n]+".0")
	}
	for _, x := range ifSet {
		objects = append(objects, x.oid+"."+is)
	}
	for _, n := range []string{"portEnable", "portVlanIdx", "portSecure", "portQos"} {
		objects = append(objects, voice[n]+"."+is)
	}
	objects = append(objects, lagKey+"."+is, lagState+"."+is)
	var portSwOids []string
	for _, n := range portSw {
		o := k.Resolve(n + "." + is)
		portSwOids = append(portSwOids, o)
		objects = append(objects, o)
	}
	spec := labkit.Spec{Objects: objects, Tables: []string{vlanName, voice["ouiRowStatus"], lagKey}}

	// ---- 1. read
	k.Say("Switch " + k.Host + ", port ifIndex " + is + ". Reading the current state.")
	// The management-VLAN guard reads the address table, as the page has it.
	rows, _ := k.Walk(sviIf)
	var svi []any
	for _, r := range rows {
		svi = append(svi, labkit.M{"index": strings.TrimPrefix(r.OID, sviIf+"."), "rsIpAdEntIfIndex": labkit.M{"value": labkit.Str(r.Value)}})
	}
	if _, err := w.Call("(function (s, a) { s.health = { sviAddrs: a || [] }; })", s, svi); err != nil {
		return k.Finish("NOT STARTED", false, "-")
	}
	deleteVlan := func(v int) labkit.J {
		r, err := w.Call("deleteVlan", s, v)
		if err != nil {
			return labkit.J{V: map[string]any{"ok": false, "error": err.Error()}}
		}
		return labkit.J{V: r}
	}
	// VLANs an earlier run left behind (named sbs-...), removed through the card's own delete.
	names, _ := k.Walk(vlanName)
	for _, r := range names {
		nm := ""
		if b, ok := r.Value.([]byte); ok {
			nm = string(b)
		}
		if !strings.HasPrefix(nm, "sbs-") {
			continue
		}
		v, _ := strconv.Atoi(r.OID[strings.LastIndex(r.OID, ".")+1:])
		d := deleteVlan(v)
		_, still := text(vlanName + "." + itoa(v))
		dt := d.G("error").S()
		if dt == "" && still {
			dt = "it still reads back"
		}
		k.Check("remove VLAN "+itoa(v)+" ("+nm+") left by an earlier run", d.G("ok").B() && !still, dt)
	}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	ifName, ok := text("1.3.6.1.2.1.31.1.1.1.1." + is)
	if !ok || ifName == "" {
		if ifName, ok = text("1.3.6.1.2.1.2.2.1.2." + is); !ok || ifName == "" {
			ifName = "ifIndex " + is
		}
	}
	oper, _ := num("1.3.6.1.2.1.2.2.1.8." + is)
	link := "down"
	if oper == 1 {
		link = "up"
	}
	k.Say("  port " + ifName + ", link " + link + "; " + itoa(len(before)) + " objects recorded")
	if !k.Check("read the port and the VLAN list", len(before) > 20, itoa(len(before))+" objects") {
		return k.Finish("", true, "")
	}
	if oper == 1 {
		k.Say("  NOTE: the port has a link. Its speed test will bounce it.")
	}

	// Test VLANs: the wanted ids, or the next free one above each.
	vlanExists := func(v int) bool { return labkit.BitOf(k.Hex(listOIDs[(v-1)/1024]+".0"), (v-1)%1024+1) }
	var testVlans []int
	for _, v := range want {
		for v < 4094 && vlanExists(v) {
			v++
		}
		testVlans = append(testVlans, v)
	}
	var tv []string
	for _, v := range testVlans {
		tv = append(tv, itoa(v))
	}
	k.Say("  test VLANs: " + strings.Join(tv, ", "))
	var created []int

	// ---- 2. VLANs
	k.Section("VLANs: create and rename", func() error {
		for _, v := range testVlans {
			vs := itoa(v)
			listOid := listOIDs[(v-1)/1024] + ".0"
			pos := (v-1)%1024 + 1
			h0 := k.Hex(listOid)
			r, cerr := w.Call("createVlan", s, v, "sbs-test-"+vs)
			rj := labkit.J{V: r}
			if cerr != nil {
				rj = labkit.J{V: map[string]any{"ok": false, "error": cerr.Error()}}
			}
			h1 := k.Hex(listOid)
			nm, _ := text(vlanName + "." + vs)
			if rj.G("ok").B() {
				created = append(created, v)
			}
			pad := h0 + strings.Repeat("0", max(0, 256-len(h0)))
			wantHex, _ := w.Call("setPortBit", pad, pos, true)
			d := rj.G("error").S()
			if d == "" {
				d = "bit " + strconv.FormatBool(labkit.BitOf(h1, pos)) + ", name " + labkit.JSON(nm)
			}
			k.Check("create VLAN "+vs+" named sbs-test-"+vs, rj.G("ok").B() && labkit.BitOf(h1, pos) && nm == "sbs-test-"+vs, d)
			same := h1 == labkit.Str(wantHex)
			d = ""
			if !same {
				d = "bitmap differs beyond VLAN " + vs
			}
			k.Check("VLAN "+vs+": no other VLAN in that block changed", same, d)
			if !rj.G("ok").B() {
				continue
			}
			e := set(w, s, vb("dot1qVlanStaticName."+vs, "OctetString", "sbs-renamed-"+vs))
			nm2, _ := text(vlanName + "." + vs)
			if e == "" {
				e2 := "reads " + labkit.JSON(nm2)
				k.Check("rename VLAN "+vs, nm2 == "sbs-renamed-"+vs, e2)
			} else {
				k.Check("rename VLAN "+vs, false, e)
			}
		}
		// Two VLANs with one name: the first run's rename of the second VLAN
		// to the first one's name was refused (WrongValue).
		if len(created) == 2 {
			e := set(w, s, vb("dot1qVlanStaticName."+itoa(created[1]), "OctetString", "sbs-renamed-"+itoa(created[0])))
			nm3, _ := text(vlanName + "." + itoa(created[1]))
			d := "refused: " + e
			if e == "" {
				d = "accepted, reads " + labkit.JSON(nm3)
			}
			k.Check("a name another VLAN already has is refused", e != "" && nm3 == "sbs-renamed-"+itoa(created[1]), d)
		}
		return nil
	})

	// ---- 3. voice VLAN
	scal := func(key string) (int64, bool) { return num(voice[key] + ".0") }
	scalarRoundTrip := func(label, key string, next func(int64) int64) {
		was, ok := scal(key)
		if !ok {
			k.Say("SKIP " + label + ": the switch does not report it")
			return
		}
		to := next(was)
		ws, ts := strconv.FormatInt(was, 10), strconv.FormatInt(to, 10)
		r := setR(vb(voice[key]+".0", "Integer", to))
		now, _ := scal(key)
		k.Check(label+" "+ws+" -> "+ts, setOk(r) && now == to, orStr(setErr(r), "reads "+strconv.FormatInt(now, 10)))
		b := setR(vb(voice[key]+".0", "Integer", was))
		now2, _ := scal(key)
		k.Check(label+" back to "+ws, setOk(b) && now2 == was, orStr(setErr(b), "reads "+strconv.FormatInt(now2, 10)))
	}
	// The card's mode change: two modes that are both on swap through Off.
	setVoiceMode := func(mode int64) labkit.J {
		cur, _ := scal("adminState")
		if cur != 0 && mode != 0 && cur != mode {
			if r0 := setR(vb(voice["adminState"]+".0", "Integer", 0)); !setOk(r0) {
				return r0
			}
		}
		return setR(vb(voice["adminState"]+".0", "Integer", mode))
	}
	k.Section("Voice VLAN", func() error {
		mode0, hasMode := scal("adminState")
		k.Say("  voice VLAN mode " + numS(voice["adminState"]+".0") + ", VLAN " + numS(voice["adminVid"]+".0"))
		scalarRoundTrip("voice CoS", "autoVpt", func(n int64) int64 {
			if n == 7 {
				return 6
			}
			return n + 1
		})
		scalarRoundTrip("voice DSCP", "autoDscp", func(n int64) int64 {
			if n == 63 {
				return 62
			}
			return n + 1
		})
		scalarRoundTrip("phone-maker CoS", "ouiPriority", func(n int64) int64 {
			if n == 7 {
				return 6
			}
			return n + 1
		})
		scalarRoundTrip("rewrite phone-maker CoS", "ouiRemark", func(n int64) int64 {
			if n == 1 {
				return 2
			}
			return 1
		})
		scalarRoundTrip("forget a phone after (minutes)", "ouiAging", func(n int64) int64 {
			if n > 1 {
				return n - 1
			}
			return 2
		})

		// The voice VLAN itself, moved to a test VLAN and back.
		vid0, hasVid := scal("adminVid")
		if len(created) > 0 && hasVid {
			to := int64(created[0])
			r := setR(vb(voice["adminVid"]+".0", "Integer", to))
			now, _ := scal("adminVid")
			k.Check("voice VLAN "+strconv.FormatInt(vid0, 10)+" -> "+itoa(created[0]), setOk(r) && now == to, orStr(setErr(r), "reads "+strconv.FormatInt(now, 10)))
			if now != vid0 {
				b := setR(vb(voice["adminVid"]+".0", "Integer", vid0))
				now2, _ := scal("adminVid")
				k.Check("voice VLAN back to "+strconv.FormatInt(vid0, 10), setOk(b) && now2 == vid0, orStr(setErr(b), "reads "+strconv.FormatInt(now2, 10)))
			}
		} else {
			k.Say("SKIP the voice VLAN id: no test VLAN was made")
		}

		// The mode, through Off as the card does.
		if hasMode {
			ms := strconv.FormatInt(mode0, 10)
			other := int64(2)
			if mode0 == 2 {
				other = 1
			}
			r := setVoiceMode(other)
			now, _ := scal("adminState")
			k.Check("voice mode "+ms+" -> "+strconv.FormatInt(other, 10), setOk(r) && now == other, orStr(setErr(r), "reads "+strconv.FormatInt(now, 10)))

			// Phone-maker (OUI) mode: a phone maker added and deleted, and
			// the port's own voice VLAN on and off (the port editor's one-PDU row).
			// .253 refuses phone-maker mode while the voice VLAN is the
			// default VLAN ("Voice VLAN OUI cannot be enabled on Default
			// VLAN", 16 Dec 2026): it goes to the test VLAN first.
			vidOUI, _ := scal("adminVid")
			movedForOUI := false
			if vidOUI == 1 && len(created) > 0 {
				to := int64(created[0])
				mv := setR(vb(voice["adminVid"]+".0", "Integer", to))
				nowV, _ := scal("adminVid")
				movedForOUI = k.Check("voice VLAN 1 -> "+itoa(created[0])+" for phone-maker mode", setOk(mv) && nowV == to, orStr(setErr(mv), "reads "+strconv.FormatInt(nowV, 10)))
			}
			r3 := setVoiceMode(3)
			now3, _ := scal("adminState")
			if k.Check("voice mode -> 3 (phone maker)", setOk(r3) && now3 == 3, orStr(setErr(r3), "reads "+strconv.FormatInt(now3, 10))) {
				rs := voice["ouiRowStatus"] + "." + ouiIdx
				if _, exists := num(rs); exists {
					k.Say("SKIP adding phone maker " + testOUI + ": it is already listed")
				} else {
					ad := setR([]any{vb(voice["ouiDescr"]+"."+ouiIdx, "OctetString", "sbs-test"), vb(rs, "Integer", 4)})
					st, _ := num(rs)
					ds, _ := text(voice["ouiDescr"] + "." + ouiIdx)
					k.Check("add phone maker "+testOUI, setOk(ad) && st == 1 && ds == "sbs-test", orStr(setErr(ad), "status "+numS(rs)+", description "+labkit.JSON(ds)))
					d, derr := w.Call("rowStatusDelete", s, rs)
					dj := labkit.J{V: d}
					if derr != nil {
						dj = labkit.J{V: map[string]any{"ok": false, "body": map[string]any{"error": derr.Error()}}}
					}
					_, still := num(rs)
					dd := setErr(dj)
					if dd == "" && still {
						dd = "it still reads back"
					}
					k.Check("delete phone maker "+testOUI, setOk(dj) && !still, dd)
				}

				if pe, _ := num(voice["portEnable"] + "." + is); pe == 1 {
					k.Say("SKIP the port's voice VLAN: it is already on")
				} else {
					vid, _ := scal("adminVid")
					qos := int64(1)
					if q, _ := num(voice["portQos"] + "." + is); q == 2 {
						qos = 2
					}
					on := setR([]any{vb(voice["portVlanIdx"]+"."+is, "Gauge", vid), vb(voice["portSecure"]+"."+is, "Integer", 2),
						vb(voice["portQos"]+"."+is, "Integer", qos), vb(voice["portEnable"]+"."+is, "Integer", 1)})
					pe1, _ := num(voice["portEnable"] + "." + is)
					k.Check("turn on the voice VLAN on "+ifName, setOk(on) && pe1 == 1, orStr(setErr(on), "reads "+strconv.FormatInt(pe1, 10)))
					off := setR(vb(voice["portEnable"]+"."+is, "Integer", 2))
					pe2, _ := num(voice["portEnable"] + "." + is)
					k.Check("turn off the voice VLAN on "+ifName, setOk(off) && pe2 == 2, orStr(setErr(off), "reads "+strconv.FormatInt(pe2, 10)))
				}
			}
			back := setVoiceMode(mode0)
			nowB, _ := scal("adminState")
			k.Check("voice mode back to "+ms, setOk(back) && nowB == mode0, orStr(setErr(back), "reads "+strconv.FormatInt(nowB, 10)))
			if movedForOUI {
				b := setR(vb(voice["adminVid"]+".0", "Integer", vidOUI))
				nowV, _ := scal("adminVid")
				k.Check("voice VLAN back to "+strconv.FormatInt(vidOUI, 10), setOk(b) && nowV == vidOUI, orStr(setErr(b), "reads "+strconv.FormatInt(nowV, 10)))
			}
		}
		return nil
	})

	// ---- 4. port channel
	k.Section("Port channel", func() error {
		key0, _ := num(lagKey + "." + is)
		if key0 != 0 {
			k.Say("SKIP the port channel: " + ifName + " is already in one (key " + strconv.FormatInt(key0, 10) + ")")
			return nil
		}
		aggRows, _ := k.Walk(lagAgg)
		keyRows, _ := k.Walk(lagKey)
		used := map[int]bool{}
		for _, r := range keyRows {
			used[int(labkit.Num(r.Value))] = true
		}
		var aggs, free []int
		for _, r := range aggRows {
			n, _ := strconv.Atoi(r.OID[strings.LastIndex(r.OID, ".")+1:])
			aggs = append(aggs, n)
			if !used[n] {
				free = append(free, n)
			}
		}
		if len(free) == 0 {
			k.Say("SKIP the port channel: no free channel")
			return nil
		}
		sort.Sort(sort.Reverse(sort.IntSlice(free)))
		sort.Ints(aggs)
		ch := free[0]
		k.Say("  using channel ifIndex " + itoa(ch) + " (Po" + itoa(ch-aggs[0]+1) + ")")
		sw0, _ := k.Get(portSwOids...)
		state := func() (int64, string) {
			key, _ := num(lagKey + "." + is)
			return key, k.Hex(lagState + "." + is)
		}
		join := func(st string) []any { return []any{vbHex(lagState+"."+is, st), vb(lagKey+"."+is, "Integer", ch)} }
		leave := []any{vbHex(lagState+"."+is, "22"), vb(lagKey+"."+is, "Integer", 0)}
		show := func(key int64, st string) string { return "key " + strconv.FormatInt(key, 10) + ", state " + st }

		ad := setR(join("00"))
		key, st := state()
		k.Check("add "+ifName+" to the channel, static", setOk(ad) && key == int64(ch), orStr(setErr(ad), show(key, st)))
		// Static to LACP: out, then back in with the LACP state (two phases).
		p1 := setR(leave)
		labkit.Wait(400 * time.Millisecond)
		p2 := setR(join("a2"))
		key, st = state()
		k.Check("switch the channel to LACP", setOk(p1) && setOk(p2) && key == int64(ch) && strings.HasPrefix(strings.ToLower(st), "a2"),
			orStr(setErr(p1), orStr(setErr(p2), show(key, st))))
		c := setR(leave)
		key, st = state()
		k.Check("take "+ifName+" out of the channel", setOk(c) && key == 0, orStr(setErr(c), show(key, st)))
		sw1, _ := k.Get(portSwOids...)
		var changed []string
		for i, n := range portSw {
			if i < len(sw0) && i < len(sw1) && labkit.Enc(sw0[i].Value) != labkit.Enc(sw1[i].Value) {
				changed = append(changed, n)
			}
		}
		k.Check("the port's VLAN settings are as before the channel", len(changed) == 0, strings.Join(changed, ", "))
		// The state it had before (a port that once left a channel can read 00).
		if st0, ok := before[lagState+"."+is]; ok {
			if b, ok := st0.Value.([]byte); ok && hex.EncodeToString(b) != st {
				r := setR([]any{vbHex(lagState+"."+is, hex.EncodeToString(b)), vb(lagKey+"."+is, "Integer", 0)})
				res := "accepted"
				if !setOk(r) {
					res = setErr(r)
				}
				k.Say("  put the actor state back to " + hex.EncodeToString(b) + ": " + res)
			}
		}
		return nil
	})

	// ---- 5. port settings
	k.Section("Port settings", func() error {
		type port struct {
			n     map[string]int64
			has   map[string]bool
			alias string
		}
		rd := func() port {
			p := port{n: map[string]int64{}, has: map[string]bool{}}
			var oids []string
			for _, x := range ifSet {
				oids = append(oids, x.oid+"."+is)
			}
			vs, _ := k.Get(oids...)
			for i, x := range ifSet {
				if i >= len(vs) || vs[i].Missing != "" || vs[i].Value == nil {
					continue
				}
				p.has[x.key] = true
				if x.key == "alias" {
					if b, ok := vs[i].Value.([]byte); ok {
						p.alias = string(b)
					}
				} else {
					p.n[x.key] = int64(labkit.Num(vs[i].Value))
				}
			}
			return p
		}
		nv := func(p port, key string) string {
			if !p.has[key] {
				return "null"
			}
			return strconv.FormatInt(p.n[key], 10)
		}
		st := rd()
		k.Say("  speed " + nv(st, "speed") + ", duplex " + nv(st, "duplex") + ", auto-negotiation " + nv(st, "autoneg") + ", flow " + nv(st, "flow") +
			", MDI/MDIX " + nv(st, "mdix") + ", description " + labkit.JSON(st.alias))
		one := func(key, typ string, value any) string { return set(w, s, vb(ifSetOID(key)+"."+is, typ, value)) }

		e := one("alias", "OctetString", "sbs-test description")
		now := rd()
		k.Check("set the description", e == "" && now.alias == "sbs-test description", orStr(e, "reads "+labkit.JSON(now.alias)))
		e = one("alias", "OctetString", st.alias)
		now = rd()
		k.Check("put the description back", e == "" && now.alias == st.alias, orStr(e, "reads "+labkit.JSON(now.alias)))

		// Every value the editor offers, and what each port of the switch holds.
		flowAll, _ := k.Walk(ifSetOID("flow"))
		counts := map[string]int{}
		var order []string
		for _, r := range flowAll {
			v := labkit.Str(r.Value)
			if counts[v] == 0 {
				order = append(order, v)
			}
			counts[v]++
		}
		var cs []string
		for _, v := range order {
			cs = append(cs, itoa(counts[v])+" x "+v)
		}
		k.Say("  flow control on the switch's ports: " + strings.Join(cs, ", "))
		// The switch refuses flow control auto (3) on a port that does not
		// hold it (SWITCH-NOTES, port settings), so the editor offers it only there.
		if st.has["flow"] && st.n["flow"] != 3 {
			e = one("flow", "Integer", 3)
			now = rd()
			k.Say("  flow control auto on a port without it: " + orStr(e, "accepted, reads "+nv(now, "flow")))
			if e == "" && now.n["flow"] != st.n["flow"] {
				e = one("flow", "Integer", st.n["flow"])
				now = rd()
				k.Check("flow control back to "+nv(st, "flow"), e == "" && now.n["flow"] == st.n["flow"], orStr(e, "reads "+nv(now, "flow")))
			}
		}
		flowOpts := []int64{1, 2}
		if st.n["flow"] == 3 {
			flowOpts = []int64{1, 2, 3}
		}
		for _, item := range []struct {
			key, label string
			opts       []int64
		}{{"flow", "flow control", flowOpts}, {"mdix", "MDI/MDIX", []int64{2, 1, 3}}} {
			if !st.has[item.key] {
				k.Say("SKIP " + item.label + ": not reported")
				continue
			}
			was := st.n[item.key]
			for _, to := range item.opts {
				if to == was {
					continue
				}
				e = one(item.key, "Integer", to)
				now = rd()
				k.Check(item.label+" "+nv(st, item.key)+" -> "+strconv.FormatInt(to, 10), e == "" && now.n[item.key] == to, orStr(e, "reads "+nv(now, item.key)))
				if now.n[item.key] == was {
					continue
				}
				e = one(item.key, "Integer", was)
				now = rd()
				k.Check(item.label+" back to "+nv(st, item.key), e == "" && now.n[item.key] == was, orStr(e, "reads "+nv(now, item.key)))
			}
		}

		// A fixed speed: the editor sets auto-negotiation off first, then speed, then duplex.
		if !st.has["autoneg"] {
			k.Say("SKIP speed: not reported")
			return nil
		}
		type step struct {
			key string
			v   int64
		}
		var steps []step
		if st.n["autoneg"] != 2 {
			steps = append(steps, step{"autoneg", 2})
		}
		reads := func(p port) string {
			return "reads auto-negotiation " + nv(p, "autoneg") + ", speed " + nv(p, "speed") + ", duplex " + nv(p, "duplex")
		}
		for _, sp := range []int64{100, 1000} {
			e = ""
			for _, x := range append(steps, step{"speed", sp}, step{"duplex", 3}) {
				if e = one(x.key, "Integer", x.v); e != "" {
					break
				}
			}
			steps = nil
			labkit.Wait(1500 * time.Millisecond)
			now = rd()
			k.Check("fixed speed "+strconv.FormatInt(sp, 10)+" Mb/s full duplex, auto-negotiation off", e == "" && now.n["autoneg"] == 2 && now.n["speed"] == sp && now.n["duplex"] == 3,
				orStr(e, reads(now)))
		}
		// Back: speed and duplex while auto-negotiation is still off, then it.
		refused := k.PutBack(before, ifSetOID("speed")+"."+is, ifSetOID("duplex")+"."+is, ifSetOID("autoneg")+"."+is)
		labkit.Wait(1500 * time.Millisecond)
		now = rd()
		k.Check("speed, duplex and auto-negotiation back", len(refused) == 0 && now.n["speed"] == st.n["speed"] && now.n["duplex"] == st.n["duplex"] && now.n["autoneg"] == st.n["autoneg"],
			orStr(strings.Join(refused, "; "), reads(now)))
		return nil
	})

	// ---- 6. delete the test VLANs, compare, put back
	k.Section("VLANs: delete", func() error {
		for _, v := range append([]int{}, created...) {
			pos := (v-1)%1024 + 1
			r := deleteVlan(v)
			h := k.Hex(listOIDs[(v-1)/1024] + ".0")
			nm, has := text(vlanName + "." + itoa(v))
			d := r.G("error").S()
			if d == "" {
				d = "bit " + strconv.FormatBool(labkit.BitOf(h, pos)) + ", name " + labkit.JSON(nm)
			}
			if k.Check("delete VLAN "+itoa(v), r.G("ok").B() && !labkit.BitOf(h, pos) && !has, d) {
				for i, c := range created {
					if c == v {
						created = append(created[:i], created[i+1:]...)
						break
					}
				}
			}
		}
		return nil
	})

	k.Section("Everything as it was", func() error {
		after, err := k.Snapshot(spec)
		if err != nil {
			return err
		}
		diff := labkit.Differences(before, after)
		if len(diff) > 0 {
			k.Say("Differences, putting them back:")
			for _, d := range diff {
				k.Say("  " + d)
			}
			// Scalars and columns only (rows the test made were removed above).
			var order []string
			for _, n := range voiceScalars {
				order = append(order, voice[n]+".0")
			}
			for _, x := range ifSet {
				order = append(order, x.oid+"."+is)
			}
			order = append(order, portSwOids...)
			var put []string
			for _, o := range order {
				for _, d := range diff {
					if strings.HasPrefix(d, o+":") {
						put = append(put, o)
						break
					}
				}
			}
			for _, r := range k.PutBack(before, put...) {
				k.Say("  refused: " + r)
			}
			labkit.Wait(time.Second)
			if after, err = k.Snapshot(spec); err != nil {
				return err
			}
			diff = labkit.Differences(before, after)
		}
		for _, d := range diff {
			k.Say("  still differs: " + d)
		}
		label := "RESTORED OK"
		if len(diff) > 0 {
			label = "NOT RESTORED"
		}
		k.Check(label, len(diff) == 0, itoa(len(diff))+" difference(s)")
		return nil
	})
	return k.Finish("", true, "")
}

// orStr is a when it is not empty, else b.
func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
