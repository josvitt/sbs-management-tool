package reads

import "strconv"

// The multicast router's pages: IGMP and MLD Interface Settings and IGMP
// and MLD Proxy. The switch keeps a row of MGMD-STD-MIB's
// mgmdRouterInterfaceTable (INDEX { ifIndex, 1 IPv4 | 2 IPv6 }) only for
// an interface whose settings were changed or that is a proxy downstream;
// every other interface runs the defaults (mcRouterDefaults). The proxy is
// on while rlIpmRouterEnable (rlIpmv6RouterEnable for MLD) is igmp-proxy
// (3); a downstream row names its upstream interface in ProxyIfIndex, and
// its downstream protection is rlMgmdRouterInterfaceExtProxyDownProtected.
// The settings for the whole switch, the TTL thresholds and the routes are
// in multicast_proxy.go.

const (
	mcRouterTable = "1.3.6.1.2.1.185.1.2.1" // mgmdRouterInterfaceEntry
	mcRouterExt   = V + ".225.1.1"          // rlMgmdInterfaceExtEntry, same index
	mcIpm4OID     = V + ".46.1.0"           // rlIpmRouterEnable: 1 off, 2 pim, 3 igmp-proxy
	mcIpm6OID     = V + ".46.8.0"           // rlIpmv6RouterEnable
	mcProxyMode   = 3
)

// The router columns by the page's names: 4 query interval (s), 6 version,
// 7 max response (tenths of a second), 12 proxy upstream ifIndex,
// 14 robustness, 15 last member query interval (tenths of a second).
const (
	mcColQuery     = 4
	mcColStatus    = 5
	mcColVersion   = 6
	mcColMaxResp   = 7
	mcColProxy     = 12
	mcColRobust    = 14
	mcColLastMbr   = 15
	mcExtProtected = 18 // -1 use global, 1 enabled, 2 disabled
)

// mcRouterDefaults are what a row the switch makes holds (createAndGo
// alone on .253, 15 Dec 2026), the GUI's defaults.
var mcRouterDefaults = map[string]int{"ttlThreshold": 0, "version": 3, "robustness": 2, "queryInterval": 125, "maxResponse": 10, "lastMemberInterval": 1000}

// McProtection are the downstream protection values by the page's words.
var McProtection = map[string]int{"global": -1, "enabled": 1, "disabled": 2}

func mcProtectionName(v any) string {
	n := int(Number(v))
	for k, x := range McProtection {
		if x == n {
			return k
		}
	}
	return "global"
}

// mcVersionOut is the version as the page shows it. RFC 5519 keeps an
// MLD row's version in IGMP's numbers: 2 is MLDv1, 3 MLDv2 (the default
// row .253 makes reads 3).
func mcVersionOut(fam int, v int) int {
	if fam == 2 && v > 1 {
		return v - 1
	}
	return v
}

// readMcRouter is both families' settings; vlans are the switch's VLANs.
func (r *R) readMcRouter(vlans []int) M {
	s, _ := r.GetScalars([]KV{{"ipm4", mcIpm4OID}, {"ipm6", mcIpm6OID}}, 0)
	rows := noErr(r.WalkColumns(mcRouterTable, []int{mcColQuery, mcColStatus, mcColVersion, mcColMaxResp, mcColProxy, mcColRobust, mcColLastMbr}))
	prot := map[string]any{}
	if len(rows) > 0 {
		for _, w := range noErr(r.WalkColumns(mcRouterExt, []int{mcExtProtected})) {
			prot[w.Key] = w.Cols[mcExtProtected]
		}
	}
	extras := r.readMcProxyExtras(vlans)
	out := M{}
	for fam, name := range map[int]string{1: "igmp", 2: "mld"} {
		mode := s["ipm4"]
		if fam == 2 {
			mode = s["ipm6"]
		}
		ifs, proxies := L{}, L{}
		for _, w := range rows {
			if len(w.Index) != 2 || w.Index[1] != fam {
				continue
			}
			ifx := w.Index[0]
			ifs = append(ifs, M{"ifIndex": ifx, "version": mcVersionOut(fam, int(Number(w.Cols[mcColVersion]))),
				"robustness": Num(w.Cols[mcColRobust]), "queryInterval": Num(w.Cols[mcColQuery]),
				"maxResponse": jnum(Number(w.Cols[mcColMaxResp]) / 10), "lastMemberInterval": jnum(Number(w.Cols[mcColLastMbr]) * 100)})
			if up := int(Number(w.Cols[mcColProxy])); up > 0 {
				proxies = append(proxies, M{"upstream": up, "downstream": ifx, "protection": mcProtectionName(prot[w.Key])})
			}
		}
		var routing any
		if mode != nil {
			routing = int(Number(mode)) == mcProxyMode
		}
		def := M{}
		for k, v := range mcRouterDefaults {
			def[k] = v
		}
		def["version"] = mcVersionOut(fam, mcRouterDefaults["version"])
		m := M{"proxyRouting": routing, "routerMode": Num(mode), "interfaces": ifs, "proxies": proxies, "defaults": def}
		for k, v := range extras[fam] {
			m[k] = v
		}
		out[name] = m
	}
	return out
}

func mcRouterKey(ifx, fam int) string { return strconv.Itoa(ifx) + "." + strconv.Itoa(fam) }
