package reads

import (
	"net"
	"strconv"
)

// The Administration pages Bluetooth Settings, Cisco Business Dashboard
// Settings and Discovery - Bonjour, from CISCOSB-bluetooth (rlBlth, vendor
// .246) with the Bluetooth interface's IF-MIB rows and address,
// CISCOSB-findit (rlFindit, .235) with the probe's syslog choices
// (CISCOSB-syslog .82.2.24 and .25), and CISCOSB-bonjour (rlBonjour, .114).
// docs/SWITCH-NOTES.md, "Bluetooth, Dashboard and Bonjour pages", says what
// was proven on which firmware.

const (
	// The Bluetooth interface: ifIndex 1800 ("bluetooth 0"), one row of
	// rlBlthIfTable. Its IF-MIB admin status is "Bluetooth Service" (shutdown
	// in the running configuration), its ifAlias the "BT Interface
	// Description".
	btIfIndex    = 1800
	btTable      = V + ".246.1.1"
	btIfAdmin    = "1.3.6.1.2.1.2.2.1.7.1800"
	btIfAlias    = "1.3.6.1.2.1.31.1.1.1.18.1800"
	btName       = btTable + ".3.1800" // rlBlthDeviceName, "" for the host name
	btPin        = btTable + ".2.1800" // rlBlthPin, written only, never read
	btDongle     = btTable + ".5.1800"
	btState      = btTable + ".7.1800"
	ipAdEntTable = V + ".26.1.1" // rsIpAddressTable, indexed by the address

	fiBase    = V + ".235"
	fiState   = fiBase + ".1.0" // rlFinditState: the probe
	fiOper    = fiBase + ".2.0" // rlFinditOperState: no instance while the probe is off
	fiClear   = fiBase + ".7.0" // rlFinditProbeMemoryClear
	fiTable   = fiBase + ".3.1"
	fiAddr    = fiTable + ".4.1"
	fiPort    = fiTable + ".5.1"
	fiKeyID   = fiTable + ".6.1"
	fiSecret  = fiTable + ".7.1" // rlFinditManagerSecret, written only, never read
	fiVersion = fiTable + ".8.1"
	fiConnect = fiTable + ".9.1" // rlFinditManagerConnection: "Dashboard Connection"
	fiStatus  = fiBase + ".8.1"
	fiLevel   = V + ".82.2.24.0" // rlSyslogFindItLogLevel
	fiModules = V + ".82.2.25.0" // rlSyslogFindItLogModule, bits below

	bjPublish = V + ".114.1.0" // rlBonjourPublish: "Discovery"
	bjL2      = V + ".114.4.1" // rlBonjourL2Table, by the L2 interface's ifIndex
	bjL2Mode  = V + ".114.5.0"
)

// DashboardLevels are rlSyslogFindItLogLevel's codes, by the words the
// routes use, in the switch page's order.
var DashboardLevels = []KV{{"info", "0"}, {"debug", "1"}, {"warning", "2"}, {"error", "3"}}

// DashboardModules are rlSyslogFindItLogModule's bits (CISCOSB-syslog lists
// them in this order; 63 is every module), by the names the routes use.
var DashboardModules = []string{"callHome", "discovery", "northbound", "services", "southbound", "system"}

var btStates = map[int]string{0: "not ready", 1: "discoverable", 2: "connected", 3: "down"}

// dashboardAddr is an InetAddress with no type beside it: four bytes are IPv4,
// sixteen IPv6, anything else a name.
func dashboardAddr(v any) string {
	b := BytesOf(v)
	switch len(b) {
	case 0:
		return ""
	case 4, 16:
		return net.IP(b).String()
	}
	return string(b)
}

// dashboardAddrKind is how the address is set: "ipv4", "ipv6", "name", or
// "" when there is none. Over SNMP it changes only within its kind.
func dashboardAddrKind(v any) string {
	switch b := BytesOf(v); len(b) {
	case 0:
		return ""
	case 4:
		return "ipv4"
	case 16:
		return "ipv6"
	}
	return "name"
}

// ReadAdminExtras is the Bluetooth, Dashboard and Bonjour pages.
func (r *R) ReadAdminExtras() (any, error) {
	s, err := r.GetScalars([]KV{{"btAdmin", btIfAdmin}, {"btAlias", btIfAlias}, {"btName", btName}, {"btDongle", btDongle}, {"btState", btState},
		{"fiState", fiState}, {"fiOper", fiOper}, {"fiAddr", fiAddr}, {"fiPort", fiPort}, {"fiKeyID", fiKeyID},
		{"fiVersion", fiVersion}, {"fiConnect", fiConnect}, {"fiLevel", fiLevel}, {"fiModules", fiModules},
		{"fiStatus", fiStatus + ".2.1"}, {"fiCode", fiStatus + ".3.1"}, {"fiMessage", fiStatus + ".4.1"},
		{"bjPublish", bjPublish}, {"bjMode", bjL2Mode}}, 10)
	if err != nil {
		return nil, err
	}
	out := M{}
	if s["btAdmin"] != nil || s["btState"] != nil {
		bt := M{"ifIndex": btIfIndex, "service": IntIs(numPtr(s["btAdmin"]), 1), "deviceName": Text(s["btName"]),
			"description": Text(s["btAlias"]), "donglePresent": Number(s["btDongle"]) == 1, "state": NamedOrNil(btStates, s["btState"]), "address": nil}
		addrs, err := r.WalkColumns(ipAdEntTable, []int{2, 3})
		if err != nil {
			return nil, err
		}
		for _, w := range addrs {
			if int(Number(w.Cols[2])) == btIfIndex && len(w.Index) == 4 {
				bt["address"] = M{"ip": ipOfIndex(w.Index), "mask": Text(w.Cols[3])}
			}
		}
		out["bluetooth"] = bt
	}
	if s["fiState"] != nil {
		mods := M{}
		n := int(Number(s["fiModules"]))
		for i, name := range DashboardModules {
			mods[name] = n&(1<<i) != 0
		}
		level := ""
		for _, kv := range DashboardLevels {
			if kv.OID == strconv.Itoa(int(Number(s["fiLevel"]))) {
				level = kv.Name
			}
		}
		out["dashboard"] = M{"probe": Number(s["fiState"]) == 1, "probeActive": Number(s["fiOper"]) == 1, "version": Text(s["fiVersion"]),
			"logLevel": level, "logModules": mods, "connection": Number(s["fiConnect"]) == 1, "connected": Number(s["fiStatus"]) == 1,
			"errorCode": Text(s["fiCode"]), "errorMessage": Text(s["fiMessage"]),
			"address": dashboardAddr(s["fiAddr"]), "addressKind": dashboardAddrKind(s["fiAddr"]), "port": Num(s["fiPort"]),
			"keyIdSet": len(BytesOf(s["fiKeyID"])) > 0}
	}
	if s["bjPublish"] != nil {
		rows, err := r.WalkColumns(bjL2, []int{2})
		if err != nil {
			return nil, err
		}
		ifs := L{}
		for _, w := range rows {
			if Number(w.Cols[2]) == 1 && len(w.Index) == 1 {
				ifs = append(ifs, w.Index[0])
			}
		}
		out["bonjour"] = M{"enabled": Number(s["bjPublish"]) == 1, "include": Number(s["bjMode"]) != 2, "interfaces": ifs}
	}
	return out, nil
}

// numPtr is a scalar's value as IntIs takes it (nil when it has none).
func numPtr(v any) *float64 {
	if v == nil {
		return nil
	}
	n := Number(v)
	return &n
}

// ipOfIndex is a four-arc index as a dotted address.
func ipOfIndex(ix []int) string {
	return strconv.Itoa(ix[0]) + "." + strconv.Itoa(ix[1]) + "." + strconv.Itoa(ix[2]) + "." + strconv.Itoa(ix[3])
}
