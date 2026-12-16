package labtests

import (
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The last batch of settings the field-by-field GUI check found missing,
// each changed through the app's own route, read back and put back. Nothing
// is saved to startup; Po1, Auto Smartport and the sign-in lockout are not
// touched.
//
//  1. Reads only: System object ID, CDP time to live and version, the
//     administrative distances.
//  2. LLDP Port Settings' 802.1 PVID on gi1/0/4 the other way and back.
//  3. VLAN Interface Settings' Ethertype tagging on gi1/0/4: 88a8 and back.
//  4. DHCP Snooping Binding Database: a static binding on a throwaway VLAN
//     3991 for gi1/0/4, added, read back and deleted.
//  5. Auto mirror configuration the other way and back.
//  6. Onboard packet capture export on crash: USB and back (USB may be
//     refused with no USB stick).
//  7. DHCP Auto Update's backup server and backup file names, set and back.
//  8. PoE Settings' time range on gi1/0/4: a throwaway always-on range
//     labtr7, set on the port, cleared and deleted (skipped when the port
//     powers a device).
//  9. SPAN and RSPAN on a port that is down: a VLAN source with network
//     traffic on, a Remote VLAN destination (RSPAN start) with RSPAN VLAN
//     3991, and a Remote VLAN source (RSPAN final), each removed again.
func init() {
	register(Test{Name: "field-gaps7", Usage: "", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runFieldGaps7})
}

func runFieldGaps7(k *labkit.Kit, a Args) int {
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	unsaved := func() string {
		if v, ok := k.Num(vendor + ".1.13.0"); ok {
			return map[int64]string{1: "saved", 2: "unsaved changes"}[v]
		}
		return "not read"
	}
	k.Say("  running config before: " + unsaved())
	const dot1Pvid = "1.0.8802.1.1.2.1.5.32962.1.1.1.1.1.4"
	spec := labkit.Spec{Objects: []string{
		dot1Pvid, vendor + ".48.76.1.1.4", vendor + ".87.13.1.0", vendor + ".248.5.0",
		vendor + ".76.13.0", vendor + ".76.26.1.2.1", vendor + ".76.26.1.3.1", vendor + ".76.26.1.4.1",
		vendor + ".108.1.1.10.1.4", vendor + ".48.73.0", vendor + ".112.1.2.0",
	}}
	// The run of 16 Dec 00:15 UTC left the backup server at 192.0.2.17 (the
	// switch refused the empty put-back); clear it first through the route.
	if bs := k.Post("/api/system/status", nil).J("autoProvision").G("backupServer").S(); bs == "192.0.2.17" {
		r := k.Post("/api/system/auto-update", labkit.M{"backupServer": ""})
		k.Say("  leftover backup server 192.0.2.17 cleared, taken as: " + via(r) + " " + r.Error())
		k.Check("leftover backup server cleared", r.HTTPOK, r.Error())
		if v, err := k.Get(vendor+".76.26.1.2.1", vendor+".76.26.1.3.1"); err == nil {
			for _, x := range v {
				k.Say("  " + x.OID + " = " + labkit.JSON(x.Value) + " " + x.Missing)
			}
		}
	}
	before, err := k.Snapshot(spec)
	if !k.Check("recorded the settings first", err == nil, errText(err)) {
		return k.Finish("", false, "")
	}
	var r labkit.Reply

	// ---- 1. Reads
	if v, err := k.Get("1.3.6.1.2.1.1.2.0", vendor+".26.29.1.2.1", vendor+".26.29.1.3.1"); err == nil {
		for _, x := range v {
			k.Say("  " + x.OID + " = " + labkit.JSON(x.Value) + " " + x.Missing)
		}
	}

	// ---- 2. LLDP 802.1 PVID on gi1/0/4
	dot1Of := func() labkit.J {
		x, _ := k.Post("/api/ports/status", nil).J("lldp", "ports").Find(func(y labkit.J) bool { return y.G("port").I() == 4 })
		return x.G("sends").G("dot1")
	}
	d1 := dot1Of()
	k.Say("  gi1/0/4 LLDP 802.1: " + d1.String())
	if k.Check("the switch reports gi1/0/4's 802.1 LLDP items", !d1.G("pvid").Nil(), d1.String()) {
		p0 := d1.G("pvid").B()
		r = k.Post("/api/ports/lldp-dot1", labkit.M{"ifIndex": 4, "pvid": !p0})
		k.Say("  taken as: " + via(r))
		k.Check("802.1 PVID "+onOff(!p0), r.HTTPOK && dot1Of().G("pvid").Eq(!p0), r.Error()+" "+dot1Of().String())
		r = k.Post("/api/ports/lldp-dot1", labkit.M{"ifIndex": 4, "pvid": p0})
		k.Check("802.1 PVID back "+onOff(p0), r.HTTPOK && dot1Of().G("pvid").Eq(p0), r.Error())
	}

	// ---- 3. Ethertype tagging on gi1/0/4
	vif := func() labkit.J {
		p, _ := k.Post("/api/ports/status", nil).J("vlanIf").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == 4 })
		return p
	}
	e0 := vif().G("ethertype").S()
	k.Say("  gi1/0/4 Ethertype: " + e0)
	if k.Check("the switch reports gi1/0/4's Ethertype", e0 != "", vif().String()) {
		other := map[bool]string{true: "8100", false: "88a8"}[e0 == "88a8"]
		r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "ethertype": other})
		k.Say("  taken as: " + via(r) + " " + r.Error())
		k.Check("Ethertype "+other, r.HTTPOK && vif().G("ethertype").S() == other, r.Error()+" "+vif().G("ethertype").S())
		r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "ethertype": e0})
		k.Check("Ethertype back to "+e0, r.HTTPOK && vif().G("ethertype").S() == e0, r.Error())
	}

	// ---- 4. A DHCP snooping binding on VLAN 3991
	made, undoVlan, err := k.EnsureVlan(3991)
	if k.Check("throwaway VLAN 3991 ready", err == nil, errText(err)) {
		if made {
			k.Say("  made VLAN 3991")
		}
		bindOf := func() (labkit.J, bool) {
			return k.Post("/api/security/status", nil).J("dhcp", "bindings").Find(func(y labkit.J) bool {
				return y.G("vlan").I() == 3991 && y.G("ip").S() == "192.0.2.91"
			})
		}
		r = k.Post("/api/security/dhcp-binding/add", labkit.M{"vlan": 3991, "mac": "00:11:22:33:39:91", "ip": "192.0.2.91", "ifIndex": 4, "kind": "static"})
		k.Say("  taken as: " + via(r) + " " + r.Error())
		b, has := bindOf()
		k.Check("binding 192.0.2.91 on VLAN 3991 added", r.HTTPOK && has, b.String())
		if has {
			r = k.Post("/api/security/dhcp-binding/delete", labkit.M{"vlan": 3991, "mac": "00:11:22:33:39:91"})
			_, still := bindOf()
			k.Check("binding deleted", r.HTTPOK && !still, r.Error())
		}
	}

	// ---- 5. Auto mirror
	fl := func() labkit.J { return k.Post("/api/flash/list", nil).J() }
	m0 := fl().G("autoMirror")
	k.Say("  auto mirror: " + m0.String())
	if k.Check("the switch reports auto mirror", !m0.Nil(), fl().String()) {
		r = k.Post("/api/flash/auto-mirror", labkit.M{"on": !m0.B()})
		k.Check("auto mirror "+onOff(!m0.B()), r.HTTPOK && fl().G("autoMirror").Eq(!m0.B()), r.Error())
		r = k.Post("/api/flash/auto-mirror", labkit.M{"on": m0.B()})
		k.Check("auto mirror back "+onOff(m0.B()), r.HTTPOK && fl().G("autoMirror").Eq(m0.B()), r.Error())
	}

	// ---- 6. Export on crash
	op := func() labkit.J { return k.Post("/api/opc/list", nil).J() }
	c0 := op().G("crashExport").S()
	k.Say("  export on crash: " + c0)
	if k.Check("the switch reports export on crash", c0 != "", op().String()) {
		other := map[bool]string{true: "usb", false: "flash"}[c0 == "flash"]
		r = k.Post("/api/opc/crash-export", labkit.M{"destination": other})
		if r.HTTPOK {
			k.Check("export on crash "+other, op().G("crashExport").S() == other, op().G("crashExport").S())
			r = k.Post("/api/opc/crash-export", labkit.M{"destination": c0})
			k.Check("export on crash back to "+c0, r.HTTPOK && op().G("crashExport").S() == c0, r.Error())
		} else {
			k.Say("  export on crash " + other + " refused: " + r.Error())
		}
	}

	// ---- 7. DHCP Auto Update backup server and files
	apOf := func() labkit.J { return k.Post("/api/system/status", nil).J("autoProvision") }
	a0 := apOf()
	k.Say("  auto update backup: " + a0.G("backupServer").String() + " " + a0.G("backupConfigFile").String() + " " + a0.G("backupImageFile").String())
	for _, t := range []struct{ key, to string }{{"backupServer", "192.0.2.17"}, {"backupConfigFile", "lab7.cfg"}, {"backupImageFile", "lab7.txt"}} {
		was := a0.G(t.key).S()
		r = k.Post("/api/system/auto-update", labkit.M{t.key: t.to})
		k.Say("  taken as: " + via(r))
		k.Check(t.key+" "+t.to, r.HTTPOK && apOf().G(t.key).S() == t.to, r.Error()+" "+apOf().G(t.key).String())
		r = k.Post("/api/system/auto-update", labkit.M{t.key: was})
		k.Say("  put back as: " + via(r))
		k.Check(t.key+" back to "+labkit.JSON(was), r.HTTPOK && apOf().G(t.key).S() == was, r.Error()+" "+apOf().G(t.key).String())
	}

	// ---- 8. PoE time range on gi1/0/4
	poeOf := func() labkit.J {
		x, _ := k.Post("/api/ports/status", nil).J("poe").Find(func(y labkit.J) bool { return y.G("group").I() == 1 && y.G("port").I() == 4 })
		return x
	}
	pe := poeOf()
	k.Say("  gi1/0/4 PoE: " + pe.String())
	switch {
	case pe.Nil():
		k.Say("SKIP PoE time range: gi1/0/4 has no PoE")
	case pe.G("detection").S() == "deliveringPower":
		k.Say("SKIP PoE time range: gi1/0/4 is powering a device")
	default:
		t0 := pe.G("timeRange").S()
		r = k.Post("/api/admin/time-range", labkit.M{"name": "labtr7"})
		if k.Check("time range labtr7 made", r.HTTPOK, r.Error()) {
			r = k.Post("/api/ports/poe", labkit.M{"group": 1, "port": 4, "timeRange": "labtr7"})
			k.Say("  taken as: " + via(r))
			k.Check("PoE time range labtr7", r.HTTPOK && poeOf().G("timeRange").S() == "labtr7", r.Error()+" "+poeOf().String())
			r = k.Post("/api/ports/poe", labkit.M{"group": 1, "port": 4, "timeRange": t0})
			k.Check("PoE time range back to "+labkit.JSON(t0), r.HTTPOK && poeOf().G("timeRange").S() == t0, r.Error())
			r = k.Post("/api/admin/time-range/delete", labkit.M{"name": "labtr7"})
			k.Check("time range labtr7 deleted", r.HTTPOK, r.Error())
		}
	}

	// ---- 9. SPAN and RSPAN on a port that is down
	mir := func() labkit.J { return k.Post("/api/ports/status", nil).J("mirror") }
	mm := mir()
	used := map[int]bool{}
	for _, x := range mm.G("destinations").L() {
		used[x.G("session").I()] = true
	}
	for _, x := range mm.G("sources").L() {
		used[x.G("session").I()] = true
	}
	// The switch copies a VLAN only in session 1, so use it when it is free.
	sess := 0
	for _, n := range []int{1, 4, 3, 2} {
		if !used[n] {
			sess = n
			break
		}
	}
	down := 0
	for ifx := 20; ifx >= 5 && down == 0; ifx-- {
		if v, ok := k.Num("1.3.6.1.2.1.2.2.1.8." + itoa(ifx)); ok && v == 2 {
			down = ifx
		}
	}
	k.Say("  mirroring: session " + itoa(sess) + ", destination ifIndex " + itoa(down) + ", now " + mm.String())
	if k.Check("a free session and a port that is down", sess > 0 && down > 0, "") {
		destOf := func() (labkit.J, bool) {
			return mir().G("destinations").Find(func(y labkit.J) bool { return y.G("session").I() == sess })
		}
		srcOf := func(typ string) (labkit.J, bool) {
			return mir().G("sources").Find(func(y labkit.J) bool { return y.G("session").I() == sess && y.G("type").S() == typ })
		}
		stop := func() {
			r := k.Post("/api/ports/mirror/remove", labkit.M{"session": sess})
			_, still := destOf()
			k.Check("session "+itoa(sess)+" removed", r.HTTPOK && !still, r.Error())
		}
		// a. VLAN 1 as the source, network traffic on.
		r = k.Post("/api/ports/mirror/add", labkit.M{"session": sess, "dest": down, "network": true,
			"sources": []any{labkit.M{"vlan": 1, "direction": "rx"}}})
		k.Say("  taken as: " + via(r) + " " + r.Error())
		d, has := destOf()
		s, hasSrc := srcOf("vlan")
		k.Check("VLAN 1 mirrored with network traffic on", r.HTTPOK && has && d.G("portType").S() == "network" && hasSrc, d.String()+" "+s.String())
		if has || hasSrc {
			stop()
		}
		// b. RSPAN start: port gi1/0/4 copied into RSPAN VLAN 3991 through the down port.
		rs0 := mm.G("rspanVlan").I()
		if rs0 == 0 && made {
			r = k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": 3991})
			k.Check("RSPAN VLAN 3991", r.HTTPOK, r.Error())
		}
		if mir().G("rspanVlan").I() > 0 {
			r = k.Post("/api/ports/mirror/add", labkit.M{"session": sess, "dest": down, "remote": true,
				"sources": []any{labkit.M{"ifIndex": 4, "direction": "both"}}})
			k.Say("  taken as: " + via(r) + " " + r.Error())
			d, has = destOf()
			k.Check("RSPAN start session", r.HTTPOK && has && d.G("reflector").S() == "rspan-start", d.String())
			if has {
				stop()
			}
			// c. RSPAN final: the RSPAN VLAN as the source, copied to the down port.
			r = k.Post("/api/ports/mirror/add", labkit.M{"session": sess, "dest": down,
				"sources": []any{labkit.M{"remoteVlan": true, "direction": "both"}}})
			k.Say("  taken as: " + via(r) + " " + r.Error())
			d, has = destOf()
			s, hasSrc = srcOf("remote-vlan")
			k.Check("RSPAN final session", r.HTTPOK && has && hasSrc, d.String()+" "+s.String())
			if has || hasSrc {
				stop()
			}
			if rs0 == 0 {
				r = k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": 0})
				k.Check("RSPAN VLAN back to none", r.HTTPOK && mir().G("rspanVlan").I() == 0, r.Error())
			}
		} else {
			k.Say("SKIP RSPAN: no RSPAN VLAN could be set")
		}
	}
	if made && undoVlan != nil {
		undoVlan()
	}

	final := k.PutBackChanged(before, spec)
	restored := k.Restored(final)
	k.Say("  running config after: " + unsaved())
	return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[restored], true, "")
}
