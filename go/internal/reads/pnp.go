package reads

import (
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Cisco Plug and Play settings (the switch's Administration > PNP > PNP
// Settings), read from and written to rlPNPStaticParamsTable row 1
// ("next"). Proven on .253 (4.1.9.92), 9 Dec 2026 (SWITCH-NOTES, lab probe
// pnp-settings-probe): a setting made by hand is its value with its owner
// column static (2) in one PDU; back to the default (from DHCP option 43)
// is the default value with its owner delete (5) in one PDU. Each shows in
// the running configuration as the switch's own command does (pnp
// transport, pnp discovery timeout, pnp reconnect interval, pnp watchdog
// timeout). The password (column 13) is written, never read.

// pnpTimers are the PnP timers: key, value column, owner column, default
// and the MIB's range.
var pnpTimers = []struct {
	key           string
	col, owner    int
	def, min, max int
	scalar, label string
}{
	{"reconnect", 21, 22, 30, 1, 2000000, "pnpSReconnect", "The reconnection interval"},
	{"discoveryTimeout", 15, 16, 60, 1, 2000000, "pnpSDiscovery", "The discovery timeout"},
	{"factor", 17, 18, 3, 1, 9, "pnpSFactor", "The timeout exponential factor"},
	{"discoveryMax", 19, 20, 540, 1, 2000000, "pnpSDiscoveryMax", "The maximum discovery timeout"},
	{"watchdog", 26, 27, 60, 1, 180, "pnpSWatchdog", "The watchdog timeout"},
}

const (
	pnpOwnerStatic = 2
	pnpOwnerDelete = 5
)

var pnpNotReadyNames = map[int]string{0: "no server address", 1: "no certificate", 2: "the clock is not set"}

func pnpCol(col int) string { return pnpStatic + "." + strconv.Itoa(col) + ".1" }

// pnpServerText is an InetAddress as the switch shows it: an IPv4 or IPv6
// address, a link-local one with its VLAN (ipv6z: the address and the
// VLAN interface's ifIndex), or a name.
func pnpServerText(t float64, b []int) (text, kind string, vlan any) {
	switch {
	case t == 1 && len(b) == 4:
		return joinInts(b, "."), "ipv4", nil
	case t == 2 && len(b) == 16:
		return ipv6Of(b), "ipv6", nil
	case t == 4 && len(b) == 20:
		if idx := b[16]<<24 | b[17]<<16 | b[18]<<8 | b[19]; idx >= 100000 {
			vlan = idx - 99999
		}
		return ipv6Of(b[:16]), "linklocal", vlan
	case t == 16:
		return String(intsToBytes(b)), "name", nil
	}
	return "", "", nil
}

func pnpFrom(s M, on, state, server any) M {
	out := M{"on": on, "state": state, "server": server}
	if s["pnpAdmin"] != nil && on != nil && (Number(s["pnpAdmin"]) == 0) != on.(bool) {
		out["pending"] = true // the change waits for the current look to end
	}
	if s["pnpTimer"] != nil && (state == "waiting to look again" || state == "waiting between sessions") {
		out["nextTrySec"] = s["pnpTimer"]
	}
	if state == "not ready" && s["pnpNotReady"] != nil {
		out["notReady"] = NamedOrNil(pnpNotReadyNames, s["pnpNotReady"])
	}
	if s["pnpSType"] == nil {
		return out
	}
	tr := M{"manual": Number(s["pnpSType"]) != 0}
	if tr["manual"] == true {
		b, ok := s["pnpSAddr"].([]byte)
		if !ok {
			b = []byte(String(s["pnpSAddr"]))
		}
		text, kind, vlan := pnpServerText(Number(s["pnpSType"]), bytesToInts(b))
		tr["server"], tr["kind"], tr["vlan"] = text, kind, vlan
		if Number(s["pnpSProto"]) == 1 {
			tr["protocol"], tr["port"] = "https", s["pnpSHttpsPort"]
		} else {
			tr["protocol"], tr["port"] = "http", s["pnpSHttpPort"]
		}
	}
	out["transport"] = tr
	user := M{"manual": Number(s["pnpSUserOwner"]) == pnpOwnerStatic, "password": Number(s["pnpSPassOwner"]) == pnpOwnerStatic}
	if user["manual"] == true {
		user["name"] = String(s["pnpSUser"])
	}
	out["user"] = user
	timers := M{}
	for _, t := range pnpTimers {
		if s[t.scalar] != nil {
			timers[t.key] = M{"value": s[t.scalar], "manual": Number(s[t.scalar+"Owner"]) == pnpOwnerStatic, "default": t.def, "min": t.min, "max": t.max}
		}
	}
	out["timers"] = timers
	return out
}

var pnpNameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,62})(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}))*\.?$`)

// pnpServerVBs are the server address columns for a server typed as an
// address or a name; a link-local IPv6 address needs its VLAN.
func pnpServerVBs(server string, vlan any) ([]SetVBAlias, error) {
	server = strings.TrimSpace(server)
	if ip := net.ParseIP(server); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return []SetVBAlias{I(pnpCol(2), 1), OCT(pnpCol(3), []byte(v4))}, nil
		}
		if ip.IsLinkLocalUnicast() {
			v := Number(vlan)
			if !isWhole(v) || v < 1 || v > 4094 {
				return nil, Fail("A link-local server address needs the VLAN it is reached on (1 to 4094).")
			}
			idx := 100000 + int(v) - 1
			b := append([]byte(ip.To16()), byte(idx>>24), byte(idx>>16), byte(idx>>8), byte(idx))
			return []SetVBAlias{I(pnpCol(2), 4), OCT(pnpCol(3), b)}, nil
		}
		return []SetVBAlias{I(pnpCol(2), 2), OCT(pnpCol(3), []byte(ip.To16()))}, nil
	}
	if len(server) == 0 || len(server) > 158 || !pnpNameRe.MatchString(server) || dottedQuadRe.MatchString(server) {
		return nil, Fail("The server must be an IPv4 or IPv6 address or a host name.")
	}
	return []SetVBAlias{I(pnpCol(2), 16), OCT(pnpCol(3), server)}, nil
}

// pnpTransportDefault puts the transport back to its default (from DHCP
// option 43), as the switch's own "no pnp transport" leaves the row.
var pnpTransportDefault = []SetVBAlias{
	I(pnpCol(2), 16), OCT(pnpCol(3), "pnpserver"), I(pnpCol(4), pnpOwnerDelete),
	I(pnpCol(5), 0), I(pnpCol(6), pnpOwnerDelete), G(pnpCol(7), 80), I(pnpCol(8), pnpOwnerDelete),
	G(pnpCol(9), 443), I(pnpCol(10), pnpOwnerDelete),
}

// pnpTimerOf is one timer of a read-back, nil when the switch left its
// value out (pnpFrom adds a timer only when its scalar came back).
func pnpTimerOf(p M, key string) M {
	timers, _ := p["timers"].(M)
	x, _ := timers[key].(M)
	return x
}

// SetPnp changes one Plug and Play setting: b.setting is transport
// (manual, protocol, port, server, vlan), user (manual, name, password) or
// a timer (value; null or a missing value puts back the default).
func (r *R) SetPnp(b map[string]any) (M, error) {
	setting, _ := b["setting"].(string)
	manual := Truthy(b["manual"])
	var vbs []SetVBAlias
	var check func(p M) bool
	switch setting {
	case "transport":
		if !manual {
			vbs = pnpTransportDefault
			check = func(p M) bool { return p["transport"].(M)["manual"] == false }
			break
		}
		proto, _ := b["protocol"].(string)
		if proto != "http" && proto != "https" {
			return nil, Fail("The protocol must be http or https.")
		}
		port := Number(b["port"])
		if b["port"] == nil || String(b["port"]) == "" {
			port = 80
			if proto == "https" {
				port = 443
			}
		}
		if !isWhole(port) || port < 1 || port > 65535 {
			return nil, Fail("The port must be 1 to 65535.")
		}
		server, err := pnpServerVBs(String(b["server"]), b["vlan"])
		if err != nil {
			return nil, err
		}
		pv, pc, po := 0, 7, 8
		if proto == "https" {
			pv, pc, po = 1, 9, 10
		}
		vbs = append([]SetVBAlias{I(pnpCol(5), pv), I(pnpCol(6), pnpOwnerStatic), G(pnpCol(pc), int(port)), I(pnpCol(po), pnpOwnerStatic)},
			append(server, I(pnpCol(4), pnpOwnerStatic))...)
		want, _, _ := pnpServerText(Number(server[0].Value), bytesToInts(server[1].Value.([]byte)))
		check = func(p M) bool {
			t := p["transport"].(M)
			return t["manual"] == true && t["protocol"] == proto && Number(t["port"]) == port && t["server"] == want
		}
	case "user":
		if !manual {
			vbs = []SetVBAlias{OCT(pnpCol(11), ""), I(pnpCol(12), pnpOwnerDelete), OCT(pnpCol(13), ""), I(pnpCol(14), pnpOwnerDelete)}
			check = func(p M) bool { return p["user"].(M)["manual"] == false }
			break
		}
		name := strings.TrimSpace(String(b["name"]))
		if name == "" || len(name) > 64 {
			return nil, Fail("The user name must be 1 to 64 characters.")
		}
		vbs = []SetVBAlias{OCT(pnpCol(11), name), I(pnpCol(12), pnpOwnerStatic)}
		if pw := String(b["password"]); b["password"] != nil && pw != "" {
			if len(pw) > 64 {
				return nil, Fail("The password must be at most 64 characters.")
			}
			vbs = append(vbs, OCT(pnpCol(13), pw), I(pnpCol(14), pnpOwnerStatic))
		}
		check = func(p M) bool { u := p["user"].(M); return u["manual"] == true && u["name"] == name }
	default:
		idx := -1
		for i, t := range pnpTimers {
			if t.key == setting {
				idx = i
			}
		}
		if idx < 0 {
			return nil, Fail("setting must be transport, user, reconnect, discoveryTimeout, factor, discoveryMax or watchdog.")
		}
		t := pnpTimers[idx]
		if b["value"] == nil || String(b["value"]) == "" {
			vbs = []SetVBAlias{G(pnpCol(t.col), t.def), I(pnpCol(t.owner), pnpOwnerDelete)}
			check = func(p M) bool {
				x := pnpTimerOf(p, t.key)
				return x != nil && x["manual"] == false && Number(x["value"]) == float64(t.def)
			}
			break
		}
		v := Number(b["value"])
		if !isWhole(v) || v < float64(t.min) || v > float64(t.max) {
			return nil, Fail(t.label + " must be " + strconv.Itoa(t.min) + " to " + strconv.Itoa(t.max) + ".")
		}
		vbs = []SetVBAlias{G(pnpCol(t.col), int(v)), I(pnpCol(t.owner), pnpOwnerStatic)}
		check = func(p M) bool {
			x := pnpTimerOf(p, t.key)
			return x != nil && x["manual"] == true && Number(x["value"]) == v
		}
	}
	tr, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		s, err := r.GetScalars(systemScalars, 15)
		if err != nil {
			return false, err
		}
		p, _ := autoProvisionFrom(s)["pnp"].(M)
		if p == nil || p["transport"] == nil {
			return false, nil
		}
		return check(p), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := tr.M()
	out["setting"] = setting
	return out, nil
}

// rlPNPResume (CISCOSB-pnp-MIB): "take out immediately the PnP agent from
// waiting state", which rlPNPState has two of: discoveryWait(2) and
// sessionWait(4). While it was looking for its server .253 refused it
// (commitFailed, 9 Dec 2026).
const (
	pnpResumeOID = "1.3.6.1.4.1.9.6.1.101.234.2.0"
	pnpStateOID  = "1.3.6.1.4.1.9.6.1.101.234.4.0"
	pnpTimerOID  = "1.3.6.1.4.1.9.6.1.101.234.5.0"
)

// ResumePnp is the PNP Session page's Resume: Plug and Play stops waiting
// and looks for, or talks to, its server at once. The switch takes it only
// while Plug and Play waits, so it is asked only then.
func (r *R) ResumePnp() (M, error) {
	read := func() (state int, timer float64, err error) {
		vbs, err := r.GetChunk([]string{pnpStateOID, pnpTimerOID})
		if err != nil {
			return 0, 0, err
		}
		if len(vbs) < 2 || vbs[0].IsErr() {
			return 0, 0, Fail("The switch does not say what Plug and Play is doing.")
		}
		return int(Number(vbs[0].Value)), nanZero(Number(vbs[1].Value)), nil
	}
	was, left, err := read()
	if err != nil {
		return nil, err
	}
	if was != 2 && was != 4 {
		return nil, Fail("Plug and Play must be waiting to be resumed. It is " + pnpStateNames[was] + " now.")
	}
	now := was
	t, err := r.TryForms([]Form{{"resume on (1)", [][]SetVBAlias{{I(pnpResumeOID, 1)}}}}, func() (bool, error) {
		for i := 0; ; i++ {
			st, timer, err := read()
			if err != nil {
				return false, err
			}
			// Another state, or a new wait that began after the resume.
			if now = st; st != was || timer > left {
				return true, nil
			}
			if i == 7 {
				return false, nil
			}
			time.Sleep(500 * time.Millisecond)
		}
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["was"], out["state"] = pnpStateNames[was], pnpStateNames[now]
	return out, nil
}
