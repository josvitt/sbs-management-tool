package labtests

import (
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// admin-extras-pages: the Bluetooth Settings, Cisco Business Dashboard
// Settings and Discovery - Bonjour pages, through the app's routes. Nothing
// is saved and nothing restarts.
//
//  1. Bluetooth: the service off, a device name, a description and a test
//     address (192.0.2.77/24) on the Bluetooth interface, each read back and
//     put back. The PIN is left alone: the switch never reads it back, so a
//     changed PIN could not be put back.
//  2. Dashboard: the probe on, Clear Probe Database refused while it runs,
//     the probe off, the database cleared, the logging threshold, one log
//     module and the dashboard port changed and put back.
//  3. Bonjour: discovery off and back, VLAN 998 added to the interface
//     control table and taken out.
//
// Every setting is compared with the snapshot at the end, and anything
// still different is written back.
func init() {
	register(Test{Name: "admin-extras-pages", Run: runAdminExtrasPages, Minutes: 5})
}

// The objects are named in admin_extras_probe.go.
const (
	axBjIf    = 100997 // VLAN 998
	axBtIP    = axTestIP
	axBtIPRow = axIpAd + ".6." + axBtIP
)

func runAdminExtrasPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{
		"1.3.6.1.2.1.2.2.1.7.1800", "1.3.6.1.2.1.31.1.1.1.18.1800", axBt + ".3.1800",
		axFi + ".1.0", vendor + ".82.2.24.0", vendor + ".82.2.25.0", axFi + ".3.1.5.1",
		vendor + ".114.1.0",
	}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	status := func() labkit.J { return k.Post("/api/admin-extras/status", nil).J() }
	st := status()
	bt, cbd, bj := st.G("bluetooth"), st.G("dashboard"), st.G("bonjour")
	if !k.Check("read the three pages", !bt.Nil() && !cbd.Nil() && !bj.Nil(), st.String()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  bluetooth as read: " + bt.String())
	k.Say("  dashboard as read (address and key not shown): probe " + cbd.G("probe").String() + ", level " + cbd.G("logLevel").S() +
		", modules " + cbd.G("logModules").String() + ", port " + cbd.G("port").String() + ", connection " + cbd.G("connection").String())
	k.Say("  bonjour as read: " + bj.String())

	k.Section("1. Bluetooth Settings", func() error {
		x := k.Post("/api/bluetooth", labkit.M{"service": !bt.G("service").B()})
		k.Check("Bluetooth service changed", x.HTTPOK && status().G("bluetooth", "service").B() != bt.G("service").B(), detail(x))
		y := k.Post("/api/bluetooth", labkit.M{"service": bt.G("service").B()})
		k.Check("Bluetooth service put back", y.HTTPOK, detail(y))

		x = k.Post("/api/bluetooth", labkit.M{"deviceName": "sbs-lab-bt", "description": "sbs lab test"})
		b := status().G("bluetooth")
		k.Check("device name and description set and read back", x.HTTPOK && b.G("deviceName").S() == "sbs-lab-bt" && b.G("description").S() == "sbs lab test", detail(x)+" "+b.String())
		k.Say("  running: " + runningWith(k, "bluetooth device-name", "description sbs lab test"))
		y = k.Post("/api/bluetooth", labkit.M{"deviceName": bt.G("deviceName").S(), "description": bt.G("description").S()})
		k.Check("device name and description put back", y.HTTPOK, detail(y))

		if bt.G("address").Nil() {
			x = k.Post("/api/bluetooth", labkit.M{"address": labkit.M{"ip": axBtIP, "mask": "24"}})
			ad := status().G("bluetooth", "address")
			k.Check("BT IP address set and read back", x.HTTPOK && ad.G("ip").S() == axBtIP && ad.G("mask").S() == "255.255.255.0", detail(x)+" "+ad.String())
			k.Say("  running: " + runningWith(k, "ip address "+axBtIP))
			y = k.Post("/api/bluetooth", labkit.M{"address": nil})
			k.Check("BT IP address taken away", y.HTTPOK && status().G("bluetooth", "address").Nil(), detail(y))
		} else {
			k.Say("  the Bluetooth interface already has an address: the address write is skipped")
		}
		p := k.Post("/api/bluetooth", labkit.M{"pin": "12"})
		k.Check("a PIN that is not 4 digits refused by the app", p.Status == 400, detail(p))
		return nil
	})

	k.Section("2. Cisco Business Dashboard Settings", func() error {
		probe := cbd.G("probe").B()
		if !probe {
			x := k.Post("/api/dashboard", labkit.M{"probe": true})
			k.Check("probe on", x.HTTPOK && status().G("dashboard", "probe").B(), detail(x))
		}
		c := k.Post("/api/dashboard/clear-probe", nil)
		k.Check("Clear Probe Database refused while the probe runs", !c.HTTPOK, detail(c))
		x := k.Post("/api/dashboard", labkit.M{"probe": false})
		k.Check("probe off", x.HTTPOK && !status().G("dashboard", "probe").B(), detail(x))
		c = k.Post("/api/dashboard/clear-probe", nil)
		k.Check("probe database cleared with the probe off", c.HTTPOK, detail(c))
		if probe {
			y := k.Post("/api/dashboard", labkit.M{"probe": true})
			k.Check("probe put back on", y.HTTPOK, detail(y))
		}

		level := "debug"
		if cbd.G("logLevel").S() == "debug" {
			level = "warning"
		}
		mods := cbd.G("logModules")
		x = k.Post("/api/dashboard", labkit.M{"logLevel": level, "logModules": labkit.M{"callHome": !mods.G("callHome").B()}, "port": 8443})
		d := status().G("dashboard")
		k.Check("logging threshold, Call Home logging and port set and read back", x.HTTPOK && d.G("logLevel").S() == level &&
			d.G("logModules", "callHome").B() != mods.G("callHome").B() && d.G("port").N() == 8443 &&
			d.G("logModules", "system").B() == mods.G("system").B(), detail(x)+" "+d.G("logModules").String())
		k.Say("  running: " + runningWith(k, "logging cbd", "cbd "))
		var port any = cbd.G("port").V
		if cbd.G("port").N() == 443 {
			port = nil
		}
		y := k.Post("/api/dashboard", labkit.M{"logLevel": cbd.G("logLevel").S(), "logModules": labkit.M{"callHome": mods.G("callHome").B()}, "port": port})
		k.Check("put back", y.HTTPOK, detail(y))
		return nil
	})

	k.Section("3. Discovery - Bonjour", func() error {
		on := bj.G("enabled").B()
		x := k.Post("/api/bonjour", labkit.M{"enabled": !on})
		k.Check("Bonjour discovery changed", x.HTTPOK && status().G("bonjour", "enabled").B() != on, detail(x))
		y := k.Post("/api/bonjour", labkit.M{"enabled": on})
		k.Check("Bonjour discovery put back", y.HTTPOK, detail(y))
		if bj.G("interfaces").Some(func(j labkit.J) bool { return j.I() == axBjIf }) {
			k.Say("  VLAN 998 is already in the table: the add is skipped")
			return nil
		}
		x = k.Post("/api/bonjour/interface", labkit.M{"ifIndex": axBjIf})
		k.Check("VLAN 998 added", x.HTTPOK && status().G("bonjour", "interfaces").Some(func(j labkit.J) bool { return j.I() == axBjIf }), detail(x))
		k.Say("  running: " + runningWith(k, "bonjour interface"))
		d := k.Post("/api/bonjour/interface", labkit.M{"ifIndex": axBjIf})
		k.Check("adding it twice refused", !d.HTTPOK, detail(d))
		y = k.Post("/api/bonjour/interface/delete", labkit.M{"ifIndex": axBjIf})
		k.Check("VLAN 998 taken out", y.HTTPOK && !status().G("bonjour", "interfaces").Some(func(j labkit.J) bool { return j.I() == axBjIf }), detail(y))
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if bt.G("address").Nil() {
		if v, err := k.Get(axBtIPRow); err == nil && len(v) == 1 && v[0].Missing == "" {
			k.Say("the test address is still on the Bluetooth interface: taking it away")
			_ = k.Post("/api/bluetooth", labkit.M{"address": nil})
			final = append(final, "BT IP address "+axBtIP)
		}
	}
	if v, err := k.Get(axBjL2 + ".2." + itoa(axBjIf)); err == nil && len(v) == 1 && v[0].Missing == "" && !bj.G("interfaces").Some(func(j labkit.J) bool { return j.I() == axBjIf }) {
		k.Say("VLAN 998 is still a Bonjour interface: taking it out")
		_ = k.Post("/api/bonjour/interface/delete", labkit.M{"ifIndex": axBjIf})
		final = append(final, "Bonjour interface VLAN 998")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
