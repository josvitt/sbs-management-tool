package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The fifth batch of settings the field-by-field GUI check found missing,
// each changed through the app's own route, read back and put back. Nothing
// is saved to startup, and nothing here touches the sign-in lockout.
//
//  1. VLAN Interface Settings on gi1/0/4: ingress filtering the other way
//     and back, then frame type "tagged only" and back (the switch may
//     take these only on a General port; a refusal is reported).
//  2. IPv6 Interfaces on the interface that has IPv6 (VLAN 1 on .253): DAD
//     attempts, ICMPv6 unreachables, redirects and the MLD version, each
//     the other way and back.
//  3. IPv6 Global Configuration: the link-local default zone set to that
//     interface and back.
//  4. DHCPv6 Client: the two information refresh times and back.
//  5. IPv6 Addresses: 2001:db8:3991::/64 with EUI-64 added to that
//     interface, read back, and deleted.
//  6. PoE Settings' Force Power on gi1/0/4 the other way and back (skipped
//     when the port powers a device).
//  7. DHCP Auto Update's download protocol and SCP file extension, each
//     changed and put back. Auto update itself is not turned on.
func init() {
	register(Test{Name: "ipv6-vlan-gaps", Usage: "", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runIpv6VlanGaps})
}

func runIpv6VlanGaps(k *labkit.Kit, a Args) int {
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

	v6 := func() labkit.J { return k.Post("/api/ipv6/status", nil).J() }
	d0 := v6()
	ifx := 0
	for _, x := range d0.G("rlInterfaces").L() {
		ifx = x.G("ifIndex").I()
		break
	}
	objs := []string{
		"1.3.6.1.2.1.17.7.1.4.5.1.2.4", "1.3.6.1.2.1.17.7.1.4.5.1.3.4",
		vendor + ".129.3.0",
		vendor + ".108.1.1.29.1.4", vendor + ".76.30.0", vendor + ".76.31.0",
	}
	if ifx > 0 {
		x := "." + itoa(ifx)
		objs = append(objs, vendor+".26.20.1.1"+x, vendor+".26.20.1.3"+x, vendor+".26.20.1.5"+x, vendor+".26.20.1.7"+x,
			vendor+".214.2.3.1.5"+x, vendor+".214.2.3.1.6"+x)
	}
	spec := labkit.Spec{Objects: objs}
	before, err := k.Snapshot(spec)
	if !k.Check("recorded the settings first", err == nil, errText(err)) {
		return k.Finish("", false, "")
	}
	var r labkit.Reply

	// ---- 1. VLAN Interface Settings on gi1/0/4
	vif := func() labkit.J {
		p, _ := k.Post("/api/ports/status", nil).J("vlanIf").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == 4 })
		return p
	}
	p0 := vif()
	k.Say("  gi1/0/4 VLAN interface settings: " + p0.String())
	if k.Check("the switch reports gi1/0/4's frame type and ingress filtering", !p0.G("frames").Nil(), p0.String()) {
		f0 := p0.G("ingressFilter").B()
		r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "ingressFilter": !f0})
		if r.HTTPOK {
			k.Check("ingress filtering "+onOff(!f0), vif().G("ingressFilter").Eq(!f0), vif().String())
			r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "ingressFilter": f0})
			k.Check("ingress filtering back "+onOff(f0), r.HTTPOK && vif().G("ingressFilter").Eq(f0), r.Error())
		} else {
			k.Say("  ingress filtering refused on this port: " + r.Error())
		}
		fr := p0.G("frames").S()
		other := map[bool]string{true: "tagged", false: "all"}[fr == "all"]
		r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "frames": other})
		if r.HTTPOK {
			k.Check("frame type "+other, vif().G("frames").S() == other, vif().String())
			r = k.Post("/api/ports/vlan-if", labkit.M{"ifIndex": 4, "frames": fr})
			k.Check("frame type back to "+fr, r.HTTPOK && vif().G("frames").S() == fr, r.Error())
		} else {
			k.Say("  frame type refused on this port: " + r.Error())
		}
	}

	if !k.Check("an interface with IPv6", ifx > 0, d0.G("rlInterfaces").String()) {
		final := k.PutBackChanged(before, spec)
		return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[k.Restored(final)], true, "")
	}
	k.Say("  IPv6 interface " + itoa(ifx))

	// ---- 2. IPv6 Interfaces
	rlOf := func() labkit.J {
		x, _ := v6().G("rlInterfaces").Find(func(y labkit.J) bool { return y.G("ifIndex").I() == ifx })
		return x
	}
	i0 := rlOf()
	k.Say("  interface settings: " + i0.String())
	for _, t := range []struct {
		key, read string
		to, back  any
	}{
		{"dad", "dad", i0.G("dad").I() + 1, i0.G("dad").I()},
		{"mldVersion", "mld", 3 - i0.G("mld").I(), i0.G("mld").I()},
		{"unreachables", "unreachables", !i0.G("unreachables").B(), i0.G("unreachables").B()},
		{"redirects", "redirects", !i0.G("redirects").B(), i0.G("redirects").B()},
	} {
		r = k.Post("/api/ipv6/interface", labkit.M{"ifIndex": ifx, t.key: t.to})
		k.Say("  taken as: " + via(r))
		k.Check(t.key+" "+labkit.JSON(t.to), r.HTTPOK && rlOf().G(t.read).Eq(t.to), r.Error()+" "+rlOf().String())
		r = k.Post("/api/ipv6/interface", labkit.M{"ifIndex": ifx, t.key: t.back})
		k.Check(t.key+" back to "+labkit.JSON(t.back), r.HTTPOK && rlOf().G(t.read).Eq(t.back), r.Error())
	}

	// ---- 3. Link-local default zone
	z0 := d0.G("llZone").I()
	k.Say("  link-local default zone: " + d0.G("llZone").S() + "; DUID " + d0.G("duid").S())
	to := ifx
	if z0 == ifx {
		to = 0
	}
	r = k.Post("/api/ipv6/ll-zone", labkit.M{"ifIndex": to})
	k.Check("link-local default zone "+itoa(to), r.HTTPOK && v6().G("llZone").I() == to, r.Error())
	r = k.Post("/api/ipv6/ll-zone", labkit.M{"ifIndex": z0})
	k.Check("link-local default zone back to "+itoa(z0), r.HTTPOK && v6().G("llZone").I() == z0, r.Error())

	// ---- 4. DHCPv6 client refresh times
	dcOf := func() labkit.J {
		x, _ := v6().G("dhcpClients").Find(func(y labkit.J) bool { return y.G("ifIndex").I() == ifx })
		return x
	}
	c0 := dcOf()
	k.Say("  DHCPv6 client: " + c0.String())
	if !c0.G("refreshSec").Nil() {
		m0, s0 := c0.G("refreshMinSec").I(), c0.G("refreshSec").I()
		r = k.Post("/api/ipv6/dhcp-refresh", labkit.M{"ifIndex": ifx, "refreshMinSec": m0 + 60, "refreshSec": s0 + 3600})
		x := dcOf()
		k.Check("DHCPv6 refresh times changed", r.HTTPOK && x.G("refreshMinSec").I() == m0+60 && x.G("refreshSec").I() == s0+3600, r.Error()+" "+x.String())
		r = k.Post("/api/ipv6/dhcp-refresh", labkit.M{"ifIndex": ifx, "refreshMinSec": m0, "refreshSec": s0})
		x = dcOf()
		k.Check("DHCPv6 refresh times back", r.HTTPOK && x.G("refreshMinSec").I() == m0 && x.G("refreshSec").I() == s0, r.Error()+" "+x.String())
	}

	// ---- 5. An EUI-64 address
	r = k.Post("/api/ipv6/address/add", labkit.M{"ifIndex": ifx, "address": "2001:db8:3991::", "prefixLength": 64, "eui64": true})
	k.Say("  taken as: " + via(r) + " " + r.Error())
	globalOf := func() labkit.J {
		x, _ := v6().G("summary").Find(func(y labkit.J) bool { return y.G("ifIndex").I() == ifx })
		return x.G("global")
	}
	g := globalOf()
	_, has := g.Find(func(y labkit.J) bool { return y.G("origin").S() == "eui64" })
	k.Check("EUI-64 address 2001:db8:3991::/64 added", r.HTTPOK && has, g.String())
	d1 := v6()
	k.Say("  rows after the add: rlAddresses " + d1.G("rlAddresses").String() + " addresses " + d1.G("addresses").String())
	e, _ := g.Find(func(y labkit.J) bool { return y.G("origin").S() == "eui64" })
	k.Check("the EUI-64 address reads with its interface ID", strings.HasPrefix(e.G("complete").S(), "2001:db8:3991:") && e.G("complete").S() != "2001:db8:3991::", e.String())
	if r.HTTPOK {
		r = k.Post("/api/ipv6/address/remove", labkit.M{"address": "2001:db8:3991::", "eui64": true})
		_, still := globalOf().Find(func(y labkit.J) bool { return y.G("origin").S() == "eui64" })
		k.Check("EUI-64 address deleted", r.HTTPOK && !still, r.Error())
	}

	// ---- 6. PoE Force Power on gi1/0/4
	poeOf := func() labkit.J {
		x, _ := k.Post("/api/ports/status", nil).J("poe").Find(func(y labkit.J) bool { return y.G("group").I() == 1 && y.G("port").I() == 4 })
		return x
	}
	pe := poeOf()
	k.Say("  gi1/0/4 PoE: " + pe.String())
	switch {
	case pe.Nil():
		k.Say("SKIP Force Power: gi1/0/4 has no PoE")
	case pe.G("detection").S() == "deliveringPower":
		k.Say("SKIP Force Power: gi1/0/4 is powering a device")
	default:
		f0 := pe.G("forceOn").B()
		r = k.Post("/api/ports/poe", labkit.M{"group": 1, "port": 4, "forceOn": !f0})
		k.Say("  taken as: " + via(r))
		k.Check("Force Power "+onOff(!f0), r.HTTPOK && poeOf().G("forceOn").Eq(!f0), r.Error()+" "+poeOf().String())
		r = k.Post("/api/ports/poe", labkit.M{"group": 1, "port": 4, "forceOn": f0})
		k.Check("Force Power back "+onOff(f0), r.HTTPOK && poeOf().G("forceOn").Eq(f0), r.Error())
	}

	// ---- 7. DHCP Auto Update download protocol and SCP extension
	apOf := func() labkit.J { return k.Post("/api/system/status", nil).J("autoProvision") }
	a0 := apOf()
	k.Say("  auto update: protocol " + a0.G("protocol").S() + ", SCP extension " + a0.G("scpExtension").S())
	if k.Check("the switch reports the download protocol", !a0.G("protocol").Nil(), a0.String()) {
		p0 := a0.G("protocol").S()
		other := map[bool]string{true: "tftp", false: "auto"}[p0 == "auto"]
		r = k.Post("/api/system/auto-update", labkit.M{"protocol": other})
		k.Say("  taken as: " + via(r))
		k.Check("download protocol "+other, r.HTTPOK && apOf().G("protocol").S() == other, r.Error()+" "+apOf().G("protocol").S())
		r = k.Post("/api/system/auto-update", labkit.M{"protocol": p0})
		k.Check("download protocol back to "+p0, r.HTTPOK && apOf().G("protocol").S() == p0, r.Error())
		e0 := a0.G("scpExtension").S()
		r = k.Post("/api/system/auto-update", labkit.M{"scpExtension": "labscp"})
		k.Check("SCP extension labscp", r.HTTPOK && apOf().G("scpExtension").S() == "labscp", r.Error()+" "+apOf().G("scpExtension").S())
		r = k.Post("/api/system/auto-update", labkit.M{"scpExtension": e0})
		k.Check("SCP extension back to "+e0, r.HTTPOK && apOf().G("scpExtension").S() == e0, r.Error()+" "+apOf().G("scpExtension").S())
	}

	final := k.PutBackChanged(before, spec)
	restored := k.Restored(final)
	k.Say("  running config after: " + unsaved())
	return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[restored], true, "")
}
