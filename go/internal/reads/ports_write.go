package reads

import (
	"encoding/hex"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- switch-ports.js writes ----
//
// Nothing here saves the configuration.

// checkFront is checkIfIndex(i, { frontPanel: true }).
func checkFront(v any) (int, error) { return CheckIfIndex(v, true) }

// checkPortOrLag is a front-panel port's or a port channel's ifIndex, for a
// setting the switch's web page offers on a port or a LAG. LAG 1 is ifIndex
// 1000; the switch's other interfaces above it (1800 and up) are refused.
func checkPortOrLag(v any) (int, error) {
	n, err := CheckIfIndex(v, false)
	if err != nil {
		return 0, err
	}
	if n >= 1100 {
		return 0, Fail("ifIndex must be a front-panel port or a port channel.")
	}
	return n, nil
}

// keyOfName is Object.keys(map).find((k) => map[k] === name): the code whose
// name is name (a string, compared strictly), or 0.
func keyOfName(m map[int]string, name any) int {
	s, ok := name.(string)
	if !ok {
		return 0
	}
	best := 0
	for k, v := range m {
		// Object.keys gives integer keys in ascending order: the first match.
		if v == s && (best == 0 || k < best) {
			best = k
		}
	}
	return best
}

// SetStorm is setStorm: the storm control rate of one kind of traffic on
// one port (0 turns it off).
func (r *R) SetStorm(ifIndex, kind, rate any, p M) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	t := keyOfName(traffic, kind)
	if t == 0 {
		return nil, Fail("traffic must be broadcast, multicastRegistered, multicastUnregistered, multicastAll, unknownUnicast or all.")
	}
	ix := strconv.Itoa(ifx) + "." + strconv.Itoa(t)
	var vbs []SetVBAlias
	unit := 1
	if is(p, "unit") {
		unit = keyOfName(stormUnit, p["unit"])
		if unit == 0 {
			return nil, Fail("unit must be kbps or percent.")
		}
		vbs = append(vbs, I(storm+".3."+ix, unit))
	}
	out := M{"ifIndex": ifx, "traffic": kind}
	if rate != nil {
		n := Number(rate)
		hi := 10000000.0
		if unit == 2 {
			hi = 100
		}
		if !isWhole(n) || n < 0 || n > hi {
			return nil, Fail("The rate must be 0 to " + strconv.Itoa(int(hi)) + ".")
		}
		vbs = append(vbs, G(storm+".2."+ix, int(n)))
		out["rate"] = int(n)
	}
	if is(p, "action") {
		a := keyOfName(stormAction, p["action"])
		if a == 0 {
			return nil, Fail("action must be none, trap, shutdown or trapAndShutdown.")
		}
		vbs = append(vbs, I(storm+".4."+ix, a))
		out["action"] = p["action"]
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	if is(p, "unit") {
		out["unit"] = p["unit"]
	}
	return out, nil
}

// PickKeys is the route's { a: b.a, ... }: the keys the body has, null kept
// (JSON leaves out an undefined one, as JavaScript does).
func PickKeys(b map[string]any, keys ...string) M {
	out := M{}
	for _, k := range keys {
		if v, ok := b[k]; ok {
			out[k] = v
		}
	}
	return out
}

// numU is Number(v) where a missing value is undefined (NaN).
func numU(v any) float64 {
	if v == nil {
		return math.NaN()
	}
	return Number(v)
}

func is(p M, k string) bool { return p[k] != nil }

// SetPoe is setPoe: admin, priority and limitMw on one port.
func (r *R) SetPoe(group, port any, p M) (M, error) {
	g := Number(group)
	if !Truthy(g) {
		g = 1
	}
	n := Number(port)
	if !isWhole(n) || n < 1 {
		return nil, Fail("port is required.")
	}
	ix := NumStr(g) + "." + NumStr(n)
	vbs := []SetVBAlias{}
	if is(p, "admin") {
		vbs = append(vbs, I(peth+".3."+ix, tvOf(p["admin"])))
	}
	if is(p, "priority") {
		v := keyOfName(poePriority, p["priority"])
		if v == 0 {
			return nil, Fail("priority must be critical, high or low.")
		}
		vbs = append(vbs, I(peth+".7."+ix, v))
	}
	if is(p, "limitMw") {
		mw := Number(p["limitMw"])
		if !isWhole(mw) || mw < 0 || mw > 100000 {
			return nil, Fail("The power limit is in milliwatts, 0 to 100000.")
		}
		vbs = append(vbs, I(rlPeth+".6."+ix, int(mw)))
	}
	if is(p, "forceOn") {
		vbs = append(vbs, I(rlPeth+".29."+ix, tvOf(p["forceOn"])))
	}
	if _, ok := p["timeRange"]; ok {
		tr := strings.TrimSpace(Text(p["timeRange"]))
		if len(tr) > 32 {
			return nil, Fail("The time range name must be up to 32 characters.")
		}
		vbs = append(vbs, OCT(rlPeth+".10."+ix, tr))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	return M{"group": g, "port": n, "set": p}, nil
}

// SetPortSecurity is setPortSecurity: locked, mode and maxMacs on one port
// or port channel.
func (r *R) SetPortSecurity(ifIndex any, p M) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	s := strconv.Itoa(ifx)
	vbs := []SetVBAlias{}
	if is(p, "mode") {
		v := keyOfName(lockMode, p["mode"])
		if v == 0 {
			return nil, Fail("mode must be disabled, dynamic, secure-permanent or secure-delete-on-reset.")
		}
		vbs = append(vbs, I(swIf+".37."+s, v))
	}
	if is(p, "maxMacs") {
		m := Number(p["maxMacs"])
		if !isWhole(m) || m < 0 || m > 256 {
			return nil, Fail("The address limit is 0 to 256.")
		}
		vbs = append(vbs, I(swIf+".38."+s, int(m)))
	}
	if is(p, "action") {
		v := keyOfName(lockAction, p["action"])
		if v == 0 {
			return nil, Fail("action must be discard, forward or shutdown.")
		}
		vbs = append(vbs, I(swIf+".20."+s, v))
	}
	if is(p, "trap") {
		vbs = append(vbs, I(swIf+".22."+s, tvOf(p["trap"])))
	}
	if is(p, "trapFreqSec") {
		f := Number(p["trapFreqSec"])
		if !isWhole(f) || f < 1 || f > 1000000 {
			return nil, Fail("The trap frequency is 1 to 1000000 seconds.")
		}
		vbs = append(vbs, I(swIf+".26."+s, int(f)))
	}
	if is(p, "locked") {
		vbs = append(vbs, I(swIf+".8."+s, tvOf(p["locked"])))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "set": p}, nil
}

// SetErrdisableInterval is setErrdisableInterval.
func (r *R) SetErrdisableInterval(seconds any) (M, error) {
	n := Number(seconds)
	if !isWhole(n) || n < 30 || n > 86400 {
		return nil, Fail("The recovery interval is 30 to 86400 seconds.")
	}
	if err := r.SetVarbinds(I(errdis+".1.0", int(n))); err != nil {
		return nil, err
	}
	return M{"intervalSec": n}, nil
}

// SetErrdisableCause is setErrdisableCause: a cause by name or number.
func (r *R) SetErrdisableCause(cause any, on bool) (M, error) {
	id := 0
	for k := 1; k <= 11; k++ {
		if jsSame(errCauses[k], cause) || strconv.Itoa(k) == String(cause) {
			id = k
			break
		}
	}
	if id == 0 {
		return nil, Fail("Unknown errdisable cause.")
	}
	if err := r.SetVarbinds(I(errdis+".2.1.2."+strconv.Itoa(id), tv(on))); err != nil {
		return nil, err
	}
	return M{"cause": errCauses[id], "recover": on}, nil
}

func portScalar(name string) string {
	for _, kv := range portScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	return ""
}

// SetGlobal is setGlobal: LLDP, CDP or EEE for the whole switch.
func (r *R) SetGlobal(feature any, on bool) (M, error) {
	f, _ := feature.(string)
	if f != "lldp" && f != "cdp" && f != "eee" {
		return nil, Fail("feature must be lldp, cdp or eee.")
	}
	if err := r.SetVarbinds(I(portScalar(f), tv(on))); err != nil {
		return nil, err
	}
	return M{"feature": feature, "on": on}, nil
}

// bitsOf is bitsOf: BITS bytes from names, as long as the names need.
func bitsOf(list []any, names []string) ([]byte, error) {
	b := make([]byte, (len(names)+7)/8)
	for _, n := range list {
		i := -1
		if s, ok := n.(string); ok {
			for k, x := range names {
				if x == s {
					i = k
					break
				}
			}
		}
		if i < 0 {
			return nil, Fail("Unknown LLDP item: " + String(n) + ".")
		}
		b[i>>3] |= 0x80 >> (i & 7)
	}
	return b, nil
}

func sortedJoin(v any) string {
	out := []string{}
	switch x := v.(type) {
	case []any:
		for _, s := range x {
			out = append(out, String(s))
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// SetLldpTlvs is setLldpTlvs: what LLDP sends on one port.
func (r *R) SetLldpTlvs(ifIndex any, w M) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	s := strconv.Itoa(ifx)
	col := map[string]string{"basic": lldpPorts + ".4." + s, "dot3": lldpDot3Ports + ".1." + s, "med": lldpMedPorts + ".2." + s}
	names := map[string][]string{"basic": lldpTlvBasic, "dot3": lldpTlvDot3, "med": lldpTlvMed}
	keys := []string{"basic", "dot3", "med"}
	vbs := []SetVBAlias{}
	for _, k := range keys {
		if w[k] == nil {
			continue
		}
		list, ok := w[k].([]any)
		if !ok {
			return nil, Fail(k + " must be a list.")
		}
		b, err := bitsOf(list, names[k])
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, OCT(col[k], b))
	}
	if len(vbs) == 0 {
		return nil, Fail("Name what to send: basic, dot3 or med.")
	}
	if med, ok := w["med"].([]any); ok {
		has := false
		for _, n := range med {
			if jsSame(n, "capabilities") {
				has = true
			}
		}
		if len(med) > 0 && !has {
			return nil, Fail("LLDP-MED must send capabilities when it sends anything else.")
		}
		if sup, ok := BitNames(r.GetBytes(lldpMedPorts+".1."+s), lldpTlvMed).(L); ok {
			extra := []string{}
			for _, n := range med {
				found := false
				for _, x := range sup {
					if jsSame(x, n) {
						found = true
					}
				}
				if !found {
					extra = append(extra, String(n))
				}
			}
			if len(extra) > 0 {
				return nil, Fail("This port cannot send " + strings.Join(extra, ", ") + " over LLDP-MED.")
			}
		}
	}
	each := [][]SetVBAlias{}
	for _, v := range vbs {
		each = append(each, []SetVBAlias{v})
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}, {"one SET each", each}}, func() (bool, error) {
		for _, k := range keys {
			if w[k] == nil {
				continue
			}
			now := BitNames(r.GetBytes(col[k]), names[k])
			if now == nil || sortedJoin(now) != sortedJoin(w[k]) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	return out, nil
}

var (
	isoCC   = regexp.MustCompile(`^[A-Z]{2}$`)
	elinRe  = regexp.MustCompile(`^[0-9]{10,25}$`)
	coordRe = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
	coordSp = regexp.MustCompile(`[\s:.-]`)
)

func civicType(k string) int {
	for _, c := range civicTypes {
		if c.name == k {
			return c.t
		}
	}
	return 0
}

// civicBytes is civicBytes: the address as LLDP-MED sends it; keys are the
// object's keys in the order the page wrote them.
func civicBytes(value any, keys []string) ([]byte, error) {
	a, _ := value.(map[string]any)
	cc := strings.ToUpper(strings.TrimSpace(jsOrEmpty(a["country"])))
	if !isoCC.MatchString(cc) {
		return nil, Fail("The country must be a 2-letter code, such as US or DE.")
	}
	body := append([]byte{2}, []byte(cc)...)
	for _, k := range keys {
		v := a[k]
		if k == "country" || v == nil || strings.TrimSpace(String(v)) == "" {
			continue
		}
		t := civicType(k)
		if t == 0 {
			return nil, Fail("Unknown address part: " + k + ".")
		}
		b := []byte(strings.TrimSpace(String(v)))
		if len(b) > 255 {
			return nil, Fail("The " + k + " is too long.")
		}
		body = append(body, byte(t), byte(len(b)))
		body = append(body, b...)
	}
	if len(body)+1 > 256 {
		return nil, Fail("The address is too long (256 bytes at most).")
	}
	return append([]byte{byte(len(body))}, body...), nil
}

func locationBytes(kind string, value any, keys []string) ([]byte, error) {
	str := func() string {
		if value == nil {
			return ""
		}
		return String(value)
	}
	switch kind {
	case "civic":
		return civicBytes(value, keys)
	case "elin":
		d := strings.TrimSpace(str())
		if !elinRe.MatchString(d) {
			return nil, Fail("An emergency number (ELIN) is 10 to 25 digits.")
		}
		return []byte(d), nil
	case "coordinate":
		h := coordSp.ReplaceAllString(str(), "")
		if !coordRe.MatchString(h) {
			return nil, Fail("A coordinate location is 16 bytes, written as 32 hex digits.")
		}
		b, _ := hex.DecodeString(h)
		return b, nil
	}
	return nil, Fail("The location kind must be civic, elin or coordinate.")
}

// SetLldpLocation is setLldpLocation: the location LLDP-MED sends on one
// port; keys is Object.keys(value) for a civic address.
func (r *R) SetLldpLocation(ifIndex, kind, value any, keys []string) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	k, _ := kind.(string)
	sub := map[string]int{"coordinate": 2, "civic": 3, "elin": 4}[k]
	if sub == 0 {
		return nil, Fail("The location kind must be civic, elin or coordinate.")
	}
	empty := value == nil || jsSame(value, "")
	if m, ok := value.(map[string]any); ok && k == "civic" {
		empty = true
		for _, v := range m {
			if v != nil && strings.TrimSpace(String(v)) != "" {
				empty = false
			}
		}
	}
	want := []byte{}
	if !empty {
		if want, err = locationBytes(k, value, keys); err != nil {
			return nil, err
		}
	}
	oid := lldpMedLoc + ".2." + strconv.Itoa(ifx) + "." + strconv.Itoa(sub)
	old := r.GetBytes(oid)
	var undo func()
	if old != nil {
		undo = r.UndoPDU(OCT(oid, old))
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{OCT(oid, want)}}}}, func() (bool, error) {
		now := r.GetBytes(oid)
		if len(want) > 0 {
			return now != nil && string(now) == string(want), nil
		}
		return len(now) == 0, nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["kind"], out["location"] = ifx, kind, locationOf(k, want)
	return out, nil
}

// SetLldpPort is setLldpPort.
func (r *R) SetLldpPort(ifIndex, admin any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	v := keyOfName(lldpAdmin, admin)
	if v == 0 {
		return nil, Fail("LLDP must be txAndRx, txOnly, rxOnly or disabled.")
	}
	if err := r.SetVarbinds(I(lldpPorts+".2."+strconv.Itoa(ifx), v)); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "lldp": admin}, nil
}

// SetCdpPort is setCdpPort.
func (r *R) SetCdpPort(ifIndex any, on bool) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(cdpIf+".2."+strconv.Itoa(ifx), tv(on))); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "cdp": on}, nil
}

// SetEeePort is setEeePort.
func (r *R) SetEeePort(ifIndex any, on bool) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(eeePorts+".1."+strconv.Itoa(ifx), tv(on))); err != nil {
		return nil, greenRefusal(err)
	}
	return M{"ifIndex": ifx, "eee": on}, nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// SetLoopback is setLoopback: on and/or intervalSec, read back.
func (r *R) SetLoopback(p M) (M, error) {
	vbs := []SetVBAlias{}
	if is(p, "intervalSec") {
		n := Number(p["intervalSec"])
		if !isWhole(n) || n < 5 || n > 60 {
			return nil, Fail("The loopback check interval is 5 to 60 seconds.")
		}
		vbs = append(vbs, I(lbd+".2.0", int(n)))
	}
	if is(p, "on") {
		vbs = append(vbs, I(lbd+".1.0", tvOf(p["on"])))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"lbd", lbd + ".1.0"}, {"lbdInterval", lbd + ".2.0"}}, 0)
	if err != nil {
		return nil, err
	}
	on := Truth(back["lbd"])
	if is(p, "on") && !jsSame(on, Truthy(p["on"])) {
		return nil, Fail("The switch took the change but loopback detection reads " + onOff(Truthy(on)) + ".")
	}
	if is(p, "intervalSec") && !jsSame(Num(back["lbdInterval"]), Number(p["intervalSec"])) {
		return nil, Fail("The switch took the change but the interval reads " + String(Num(back["lbdInterval"])) + " s.")
	}
	return M{"on": on, "intervalSec": Num(back["lbdInterval"])}, nil
}

// SetLoopbackPort is setLoopbackPort, on a port or a port channel.
func (r *R) SetLoopbackPort(ifIndex any, on bool) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(lbdPorts+".1."+strconv.Itoa(ifx), tv(on))); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "on": on}, nil
}

// SetJumbo is setJumbo: jumbo frames after the next restart.
func (r *R) SetJumbo(on bool) (M, error) {
	if err := r.SetVarbinds(I(jumbo+".2.0", tv(on))); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"now", jumbo + ".1.0"}, {"after", jumbo + ".2.0"}}, 0)
	if err != nil {
		return nil, err
	}
	var now any
	if back["now"] != nil {
		now = Number(back["now"]) == 1
	}
	return M{"afterRestart": numU(back["after"]) == 1, "now": now, "restartNeeded": numU(back["after"]) != numU(back["now"])}, nil
}

// SetProtectedPort is setProtectedPort.
func (r *R) SetProtectedPort(ifIndex any, on bool) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	oid := protectedT + ".1." + strconv.Itoa(ifx)
	v := 1
	if on {
		v = 2
	}
	if err := r.SetVarbinds(I(oid, v)); err != nil {
		return nil, err
	}
	vbs, err := r.GetChunk([]string{oid})
	if err != nil {
		return nil, err
	}
	var back any
	if len(vbs) > 0 && !vbs[0].IsErr() {
		back = Number(vbs[0].Value) == 2
	}
	if !jsSame(back, on) {
		w := "not protected"
		if Truthy(back) {
			w = "protected"
		}
		return nil, Fail("The switch took the change but the port reads " + w + ".")
	}
	return M{"ifIndex": ifx, "protected": back}, nil
}

// SetUdld is setUdld: mode and/or messageTimeSec, read back.
func (r *R) SetUdld(p M) (M, error) {
	vbs := []SetVBAlias{}
	if is(p, "mode") {
		v := keyOfName(udldGlobal, p["mode"])
		if v == 0 {
			return nil, Fail("UDLD must be normal, aggressive or disabled.")
		}
		vbs = append(vbs, I(udld+".3.0", v))
	}
	if is(p, "messageTimeSec") {
		n := Number(p["messageTimeSec"])
		if n != 7 && n != 15 && n != 30 && n != 60 {
			return nil, Fail("The UDLD message time must be one of 7, 15, 30, 60 seconds.")
		}
		vbs = append(vbs, I(udld+".4.0", int(n)))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"mode", udld + ".3.0"}, {"time", udld + ".4.0"}}, 0)
	if err != nil {
		return nil, err
	}
	mode := Named(udldGlobal, back["mode"])
	if is(p, "mode") && !jsSame(mode, p["mode"]) {
		return nil, Fail("The switch took the change but UDLD reads " + String(mode) + ".")
	}
	if is(p, "messageTimeSec") && !jsSame(Num(back["time"]), Number(p["messageTimeSec"])) {
		return nil, Fail("The switch took the change but the message time reads " + String(Num(back["time"])) + " s.")
	}
	return M{"mode": mode, "messageTimeSec": Num(back["time"])}, nil
}

// SetUdldPort is setUdldPort.
func (r *R) SetUdldPort(ifIndex, mode any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	v := keyOfName(udldPort, mode)
	if v == 0 {
		return nil, Fail("A port’s UDLD must be normal, aggressive, disabled or default.")
	}
	oid := udldPorts + ".2." + strconv.Itoa(ifx)
	if err := r.SetVarbinds(I(oid, v)); err != nil {
		return nil, err
	}
	vbs, err := r.GetChunk([]string{oid})
	if err != nil {
		return nil, err
	}
	var back any
	if len(vbs) > 0 && !vbs[0].IsErr() {
		back = Named(udldPort, vbs[0].Value)
	}
	if !jsSame(back, mode) {
		return nil, Fail("The switch took the change but the port’s UDLD reads " + String(back) + ".")
	}
	return M{"ifIndex": ifx, "udld": back}, nil
}

// SetGreen is setGreen: energyDetect, shortReach and portLeds, read back,
// and resetSaved, which sets the energy saving meter back to 0.
func (r *R) SetGreen(p M) (M, error) {
	vbs := []SetVBAlias{}
	if is(p, "energyDetect") {
		vbs = append(vbs, I(green+".1.0", tvOf(p["energyDetect"])))
	}
	if is(p, "shortReach") {
		vbs = append(vbs, I(green+".2.0", tvOf(p["shortReach"])))
	}
	if Truthy(p["resetSaved"]) {
		// rlGreenEthCumulativePowerSaveMeterReset: true sets the meter to 0.
		vbs = append(vbs, I(green+".7.0", 1))
	}
	if is(p, "portLeds") {
		// rlGreenEthMaskLedStatus: 1 masks (turns off) the port lights.
		v := 1
		if Truthy(p["portLeds"]) {
			v = 0
		}
		vbs = append(vbs, I(green+".10.0", v))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"ed", green + ".1.0"}, {"sr", green + ".2.0"}, {"leds", green + ".10.0"}}, 0)
	if err != nil {
		return nil, err
	}
	ed, sr := Truth(back["ed"]), Truth(back["sr"])
	if is(p, "energyDetect") && !jsSame(ed, Truthy(p["energyDetect"])) {
		return nil, Fail("The switch took the change but energy detect reads " + onOff(Truthy(ed)) + ".")
	}
	if is(p, "shortReach") && !jsSame(sr, Truthy(p["shortReach"])) {
		return nil, Fail("The switch took the change but short reach reads " + onOff(Truthy(sr)) + ".")
	}
	leds := ledsOf(back["leds"])
	if is(p, "portLeds") && !jsSame(leds, Truthy(p["portLeds"])) {
		return nil, Fail("The switch took the change but the port LEDs read " + onOff(Truthy(leds)) + ".")
	}
	return M{"energyDetect": ed, "shortReach": sr, "portLeds": leds}, nil
}

// greenRefusal says what to do about a refused short reach or EEE change. A
// port takes only one of the two, and the 2.5G ports always have short reach
// (refused-ports-probe, .253, 4.1.9.92, 21 Dec 2026).
func greenRefusal(err error) error {
	switch m := err.Error(); {
	case strings.Contains(m, "EEE Enable prevents"):
		return Fail("Turn off energy saving (EEE) on this port first: a port takes short reach or EEE, not both.")
	case strings.Contains(m, "Short Reach Enable prevents"):
		return Fail("Turn off short reach on this port first: a port takes short reach or EEE, not both.")
	case strings.Contains(m, "Short Reach is always enabled"):
		return Fail("Short reach is always on for this port; the switch does not let it change.")
	}
	return err
}

// SetGreenPort is setGreenPort.
func (r *R) SetGreenPort(ifIndex, kind any, on bool) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	k := keyOfName(greenKind, kind)
	if k == 0 {
		return nil, Fail("The kind must be energyDetect or shortReach.")
	}
	oid := greenPorts + ".2." + strconv.Itoa(ifx) + "." + strconv.Itoa(k)
	if err := r.SetVarbinds(I(oid, tv(on))); err != nil {
		return nil, greenRefusal(err)
	}
	vbs, err := r.GetChunk([]string{oid})
	if err != nil {
		return nil, err
	}
	var back any
	if len(vbs) > 0 && !vbs[0].IsErr() {
		back = Truth(vbs[0].Value)
	}
	if !jsSame(back, on) {
		return nil, Fail("The switch took the change but the port reads " + onOff(Truthy(back)) + ".")
	}
	return M{"ifIndex": ifx, "kind": kind, "on": back}, nil
}

// ---- port mirroring ----

const maxSessions = 4

const phySet = V + ".90.1.1.1.1"

func dirOf(d any) int {
	if !Truthy(d) {
		d = "both"
	}
	return keyOfName(direction, d)
}

func mirrorRows(m M, k string) []M {
	out := []M{}
	if l, ok := m[k].(L); ok {
		for _, x := range l {
			if mm, ok := x.(M); ok {
				out = append(out, mm)
			}
		}
	}
	return out
}

// mirrorSrc is one source of a mirroring session: a port (type 1), a VLAN
// (type 2) or the RSPAN VLAN arriving from another switch (type 4), as
// rlSpanSrcTable indexes it (session.type.index).
type mirrorSrc struct{ t, index, dir int }

// mirrorSourceOf reads one source from a request: {ifIndex}, {vlan} or
// {remoteVlan: true}, each with a direction (rx, tx or both).
func (r *R) mirrorSourceOf(xm map[string]any, rspan int) (mirrorSrc, error) {
	dir := dirOf(xm["direction"])
	if dir == 0 {
		return mirrorSrc{}, Fail("direction must be rx, tx or both.")
	}
	switch {
	case Truthy(xm["remoteVlan"]):
		if rspan == 0 {
			return mirrorSrc{}, Fail("Choose an RSPAN VLAN first (RSPAN VLAN page).")
		}
		return mirrorSrc{4, rspan, dir}, nil
	case xm["vlan"] != nil:
		v := Number(xm["vlan"])
		if !isWhole(v) || v < 1 || v > 4094 {
			return mirrorSrc{}, Fail("The VLAN is 1 to 4094.")
		}
		return mirrorSrc{2, int(v), dir}, nil
	}
	ifx, err := checkFront(xm["ifIndex"])
	if err != nil {
		return mirrorSrc{}, err
	}
	return mirrorSrc{1, ifx, dir}, nil
}

// key is the row's index. rlSpanSourceIndex is an ifIndex: a VLAN source
// is the VLAN's ifIndex (100000 + VLAN - 1), as for the RSPAN VLAN; the
// switch refuses the bare VLAN number ("Illegal Vlan ifIndex", 16 Dec 2026).
func (x mirrorSrc) key(ids string) string {
	ix := x.index
	if x.t != 1 {
		ix = vlanIfIndex(x.index)
	}
	return ids + "." + strconv.Itoa(x.t) + "." + strconv.Itoa(ix)
}

// vlanIfIndex is a VLAN's ifIndex on these switches; vlanOfIfIndex the way back.
func vlanIfIndex(v int) int { return 100000 + v - 1 }

func vlanOfIfIndex(ix int) int {
	if ix >= 100000 {
		return ix - 100000 + 1
	}
	return ix
}

func (x mirrorSrc) out() M {
	m := M{"type": srcType[x.t], "direction": direction[x.dir]}
	if x.t == 1 {
		m["ifIndex"] = x.index
	} else {
		m["vlan"] = x.index
	}
	return m
}

// AddMirror is addMirror: a mirroring session. Its destination is a port
// (Local Interface), or the RSPAN VLAN leaving through that port (Remote
// VLAN, opts.remote: reflector rspan-start). opts.network lets the
// destination port carry its own traffic too (Network Traffic, port type 2).
func (r *R) AddMirror(sessionID, dest, sources any, opts M) (M, error) {
	id := Number(sessionID)
	if !isWhole(id) || id < 1 || id > maxSessions {
		return nil, Fail("The session is 1 to " + strconv.Itoa(maxSessions) + ".")
	}
	d, err := checkFront(dest)
	if err != nil {
		return nil, err
	}
	list, ok := sources.([]any)
	if !ok || len(list) == 0 {
		return nil, Fail("Choose at least one source to copy.")
	}
	rspan := 0
	if v := r.Int(rspanVlan); v != nil {
		rspan = int(*v)
	}
	remote := Truthy(opts["remote"])
	if remote && rspan == 0 {
		return nil, Fail("Choose an RSPAN VLAN first (RSPAN VLAN page).")
	}
	srcs := []mirrorSrc{}
	for _, x := range list {
		xm, _ := x.(map[string]any)
		sx, err := r.mirrorSourceOf(xm, rspan)
		if err != nil {
			return nil, err
		}
		if sx.t == 1 && sx.index == d {
			return nil, Fail("A port cannot be copied to itself.")
		}
		if sx.t == 2 && id != 1 {
			return nil, Fail("A VLAN can be copied only in session 1.")
		}
		srcs = append(srcs, sx)
	}
	now, err := r.readMirror()
	if err != nil {
		return nil, err
	}
	for _, x := range mirrorRows(now, "destinations") {
		if jsSame(x["session"], id) {
			return nil, Fail("Session " + NumStr(id) + " is in use.")
		}
	}
	for _, x := range mirrorRows(now, "destinations") {
		if jsSame(x["ifIndex"], d) {
			return nil, Fail("That port is already a mirroring destination.")
		}
	}
	refl, pt := 1, 1
	if remote {
		refl = 2
	}
	if Truthy(opts["network"]) {
		pt = 2
	}
	ids := NumStr(id)
	at := func(c int) string { return spanDest + "." + strconv.Itoa(c) + "." + ids }
	cols := []SetVBAlias{I(at(2), d), I(at(3), refl), I(at(4), pt)}
	if remote {
		// rlSpanDestinationRemoteVlanId is an InterfaceIndex: the VLAN's ifIndex.
		cols = append(cols, I(at(5), vlanIfIndex(rspan)))
	}
	forms := []Form{
		{"createAndGo with ifIndex, reflector, port type", [][]SetVBAlias{append([]SetVBAlias{I(at(6), RowCreateAndGo)}, cols...)}},
		{"createAndWait, columns, then active", [][]SetVBAlias{{I(at(6), RowCreateAndWait)}, cols, {I(at(6), RowActive)}}},
	}
	if !remote {
		forms = append(forms[:1], Form{"createAndGo with every column, as the switch-made row", [][]SetVBAlias{append(append([]SetVBAlias{I(at(6), RowCreateAndGo)}, cols...), I(at(5), 1))}}, forms[1])
	}
	if !remote && pt == 1 {
		forms = append(forms,
			Form{"createAndGo with the ifIndex alone", [][]SetVBAlias{{I(at(6), RowCreateAndGo), I(at(2), d)}}},
			Form{"the ifIndex alone, with no row status", [][]SetVBAlias{{I(at(2), d)}}})
	}
	tried := []string{}
	via := ""
	for _, f := range forms {
		err := func() error {
			for _, st := range f.Steps {
				if err := r.SetVarbinds(st...); err != nil {
					return err
				}
			}
			m, err := r.readMirror()
			if err != nil {
				return err
			}
			for _, x := range mirrorRows(m, "destinations") {
				if jsSame(x["session"], id) {
					if jsSame(x["ifIndex"], d) && jsSame(x["portType"], spanPortType[pt]) &&
						(!remote || jsSame(x["reflector"], reflector[refl])) {
						return nil
					}
					break
				}
			}
			return Fail("the row does not read back")
		}()
		if err == nil {
			via = f.Name
			break
		}
		tried = append(tried, f.Name+": "+err.Error())
		_ = r.SetVarbinds(I(at(6), RowDestroy))
	}
	if via == "" {
		return nil, Fail("The switch refused every form of the destination (" + strings.Join(tried, "; ") + ").")
	}
	made := []string{}
	for _, x := range srcs {
		ix := x.key(ids)
		if err := r.SetVarbinds(I(spanSrc+".5."+ix, RowCreateAndGo), I(spanSrc+".4."+ix, x.dir)); err != nil {
			for _, m := range made {
				_ = r.SetVarbinds(I(spanSrc+".5."+m, RowDestroy))
			}
			_ = r.SetVarbinds(I(spanDest+".6."+ids, RowDestroy))
			return nil, Fail("The switch refused a mirrored source, so the session was removed again (" + err.Error() + ").")
		}
		made = append(made, ix)
	}
	out := L{}
	for _, x := range srcs {
		out = append(out, x.out())
	}
	return M{"session": id, "dest": d, "remote": remote, "network": pt == 2, "via": via, "refused": strs(tried), "sources": out}, nil
}

// AddMirrorSource is addMirrorSource: a port, a VLAN ({vlan}) or the RSPAN
// VLAN ({remoteVlan: true}) added to a session.
func (r *R) AddMirrorSource(sessionID any, b map[string]any) (M, error) {
	id := Number(sessionID)
	rspan := 0
	if v := r.Int(rspanVlan); v != nil {
		rspan = int(*v)
	}
	sx, err := r.mirrorSourceOf(b, rspan)
	if err != nil {
		return nil, err
	}
	if sx.t == 2 && id != 1 {
		return nil, Fail("A VLAN can be copied only in session 1.")
	}
	now, err := r.readMirror()
	if err != nil {
		return nil, err
	}
	var dst M
	for _, x := range mirrorRows(now, "destinations") {
		if jsSame(x["session"], id) {
			dst = x
			break
		}
	}
	if dst == nil {
		return nil, Fail("There is no mirroring session " + NumStr(id) + ".")
	}
	if sx.t == 1 && jsSame(dst["ifIndex"], sx.index) {
		return nil, Fail("A port cannot be copied to itself.")
	}
	for _, x := range mirrorRows(now, "sources") {
		same := jsSame(x["index"], sx.index)
		if sx.t != 1 {
			same = jsSame(x["vlan"], sx.index)
		}
		if jsSame(x["session"], id) && jsSame(x["type"], srcType[sx.t]) && same {
			return nil, Fail("That source is already in the session.")
		}
	}
	ix := sx.key(NumStr(id))
	if err := r.SetVarbinds(I(spanSrc+".5."+ix, RowCreateAndGo), I(spanSrc+".4."+ix, sx.dir)); err != nil {
		return nil, err
	}
	out := sx.out()
	out["session"] = id
	return out, nil
}

// RemoveMirrorSource is removeMirrorSource: a port ({ifIndex}), a VLAN
// ({vlan}) or the RSPAN VLAN ({remoteVlan: true}) taken out of a session.
func (r *R) RemoveMirrorSource(sessionID any, b map[string]any) (M, error) {
	id := Number(sessionID)
	t, index := 1, 0
	switch {
	case Truthy(b["remoteVlan"]):
		t = 4
	case b["vlan"] != nil:
		t, index = 2, int(Number(b["vlan"]))
	default:
		ifx, err := checkFront(b["ifIndex"])
		if err != nil {
			return nil, err
		}
		index = ifx
	}
	now, err := r.readMirror()
	if err != nil {
		return nil, err
	}
	in, count := false, 0
	for _, x := range mirrorRows(now, "sources") {
		if jsSame(x["session"], id) {
			count++
			if t == 1 && jsSame(x["type"], "port") && jsSame(x["index"], index) {
				in = true
			} else if t != 1 && jsSame(x["type"], srcType[t]) && (t == 4 || jsSame(x["vlan"], index)) {
				in = true
				index = int(Number(x["vlan"]))
			}
		}
	}
	if !in {
		return nil, Fail("That source is not in session " + NumStr(id) + ".")
	}
	if count == 1 {
		return nil, Fail("It is the only source in the session; remove the session instead.")
	}
	sx := mirrorSrc{t, index, 0}
	if err := r.SetVarbinds(I(spanSrc+".5."+sx.key(NumStr(id)), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"session": id, "removed": index, "type": srcType[t]}, nil
}

// RemoveMirror is removeMirror: its sources first, then its destination.
func (r *R) RemoveMirror(sessionID any) (M, error) {
	id := Number(sessionID)
	now, err := r.readMirror()
	if err != nil {
		return nil, err
	}
	hasDest := false
	for _, x := range mirrorRows(now, "destinations") {
		if jsSame(x["session"], id) {
			hasDest = true
		}
	}
	srcs := []M{}
	for _, x := range mirrorRows(now, "sources") {
		if jsSame(x["session"], id) {
			srcs = append(srcs, x)
		}
	}
	if !hasDest && len(srcs) == 0 {
		return nil, Fail("There is no mirroring session " + NumStr(id) + ".")
	}
	ids := NumStr(id)
	for _, x := range srcs {
		t := keyOfName(srcType, x["type"])
		if t == 0 {
			t = 1
		}
		if err := r.SetVarbinds(I(spanSrc+".5."+ids+"."+strconv.Itoa(t)+"."+String(x["index"]), RowDestroy)); err != nil {
			return nil, err
		}
	}
	if hasDest {
		if err := r.SetVarbinds(I(spanDest+".6."+ids, RowDestroy)); err != nil {
			return nil, err
		}
	}
	return M{"removed": id}, nil
}

// CableTestWait is how long a cable test waits for its results, and how
// often it looks.
// .253 (4.1.9.92) took about 30 s on a port with no link (14 Dec 2026), and
// while the test runs it may not answer SNMP for a while (16 Dec 2026).
var CableTestWait, CableTestStep = 45 * time.Second, time.Second

// CableTest is cableTest: start a test on one port and wait for new results.
func (r *R) CableTest(ifIndex, kind any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	k := kind
	if !Truthy(k) {
		k = "full"
	}
	ks, _ := k.(string)
	typ := map[string]int{"full": 2, "length": 4}[ks]
	if typ == 0 {
		return nil, Fail("The test is full or length.")
	}
	mine := func() (L, error) {
		all, err := r.readCableTests()
		if err != nil {
			return nil, err
		}
		out := L{}
		for _, x := range all {
			if m, ok := x.(M); ok && jsSame(m["ifIndex"], ifx) {
				out = append(out, m)
			}
		}
		return out, nil
	}
	stamp := func(rs L) string {
		p := []string{}
		for _, x := range rs {
			m := x.(M)
			p = append(p, String(m["test"])+"@"+String(m["at"]))
		}
		return strings.Join(p, "|")
	}
	b0, err := mine()
	if err != nil {
		return nil, err
	}
	before := stamp(b0)
	// A SET whose answer never came may still have started the test: the
	// results decide. Any other refusal is the switch's answer.
	setErr := r.SetVarbinds(I(phySet+"."+strconv.Itoa(ifx), typ))
	if setErr != nil && !strings.Contains(setErr.Error(), "timed out") {
		return nil, setErr
	}
	until := time.Now().Add(CableTestWait)
	var results L
	fresh := false
	for {
		time.Sleep(CableTestStep)
		if results, err = mine(); err != nil {
			// The switch is busy testing: look again until the wait ends.
			if strings.Contains(err.Error(), "timed out") && time.Now().Before(until) {
				continue
			}
			return nil, err
		}
		busy := false
		for _, x := range results {
			if jsSame(x.(M)["status"], "inProgress") {
				busy = true
			}
		}
		fresh = len(results) > 0 && stamp(results) != before && !busy
		if fresh || time.Now().After(until) {
			break
		}
	}
	if !fresh && setErr != nil {
		return nil, setErr
	}
	if !fresh {
		return nil, Fail("The switch took the test but gave no new results within " + strconv.Itoa(int(math.Round(CableTestWait.Seconds()))) + " s.")
	}
	return M{"ifIndex": ifx, "kind": k, "results": results}, nil
}

// The LLDP Properties page (docs/GUI-PAGES.md, Discovery - LLDP >
// Properties): LLDP Frames Handling (what the switch does with LLDP
// frames while LLDP is off), the timers, Chassis ID Advertisement and the
// LLDP-MED Fast Start Repeat Count.
var (
	lldpFrames    = map[int]string{1: "filtering", 2: "flooding"}
	lldpChassisId = map[int]string{4: "mac", 7: "hostName"}
	// lldpLimits are the page's ranges, the same as LLDP-MIB's.
	lldpLimits = []struct {
		key, scalar, name string
		lo, hi            int
	}{
		{"txInterval", "lldpTxInterval", "TLV Advertise Interval", 5, 32768},
		{"notifyInterval", "lldpNotifyInterval", "Topology Change SNMP Notification Interval", 5, 3600},
		{"holdMultiplier", "lldpHoldMultiplier", "Hold Multiplier", 2, 10},
		{"reinitDelay", "lldpReinitDelay", "Reinitializing Delay", 1, 10},
		{"txDelay", "lldpTxDelay", "Transmit Delay", 1, 8192},
		{"medFastStart", "lldpMedFastStart", "Fast Start Repeat Count", 1, 10},
	}
)

// LldpTxDelayFits is LLDP-MIB's rule for lldpTxDelay: at most a quarter of
// lldpMessageTxInterval. "" when it fits, else why not.
func LldpTxDelayFits(txInterval, txDelay int) string {
	if txDelay*4 > txInterval {
		return "Transmit Delay must be at most a quarter of the TLV Advertise Interval: with " + itoa(txInterval) + " s, at most " + itoa(txInterval/4) + " s."
	}
	return ""
}

// SetLldpGlobal changes any of the LLDP Properties settings: frames
// ("filtering" or "flooding"), chassisId ("mac" or "hostName") and the
// numbers in lldpLimits. All go in one PDU, then are read back. A new
// interval or delay is checked against the other as the switch has it.
func (r *R) SetLldpGlobal(p M) (M, error) {
	var vbs []SetVBAlias
	pick := func(key string, m map[int]string) (int, bool) {
		for k, name := range m {
			if p[key] == name {
				return k, true
			}
		}
		return 0, false
	}
	if is(p, "frames") {
		v, ok := pick("frames", lldpFrames)
		if !ok {
			return nil, Fail("frames must be filtering or flooding.")
		}
		vbs = append(vbs, I(portScalar("lldpFrames"), v))
	}
	if is(p, "chassisId") {
		v, ok := pick("chassisId", lldpChassisId)
		if !ok {
			return nil, Fail("chassisId must be mac or hostName.")
		}
		vbs = append(vbs, I(portScalar("lldpChassisId"), v))
	}
	nums := map[string]int{}
	for _, l := range lldpLimits {
		if !is(p, l.key) {
			continue
		}
		n, ok := whole(p[l.key])
		if !ok || int(n) < l.lo || int(n) > l.hi {
			return nil, Fail(l.name + " is " + itoa(l.lo) + " to " + itoa(l.hi) + ".")
		}
		nums[l.key] = int(n)
		if l.key == "medFastStart" {
			vbs = append(vbs, G(portScalar(l.scalar), int(n)))
		} else {
			vbs = append(vbs, I(portScalar(l.scalar), int(n)))
		}
	}
	_, ti := nums["txInterval"]
	_, td := nums["txDelay"]
	if ti || td {
		now, err := r.GetScalars([]KV{{"i", portScalar("lldpTxInterval")}, {"d", portScalar("lldpTxDelay")}}, 0)
		if err != nil {
			return nil, err
		}
		i, d := int(Number(now["i"])), int(Number(now["d"]))
		if ti {
			i = nums["txInterval"]
		}
		if td {
			d = nums["txDelay"]
		}
		if why := LldpTxDelayFits(i, d); why != "" {
			return nil, Fail(why)
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	kvs := []KV{{"lldpFrames", portScalar("lldpFrames")}, {"lldpChassisId", portScalar("lldpChassisId")}}
	for _, l := range lldpLimits {
		kvs = append(kvs, KV{l.scalar, portScalar(l.scalar)})
	}
	back, err := r.GetScalars(kvs, 0)
	if err != nil {
		return nil, err
	}
	out := M{"frames": Named(lldpFrames, back["lldpFrames"]), "chassisId": Named(lldpChassisId, back["lldpChassisId"])}
	for _, l := range lldpLimits {
		out[l.key] = Num(back[l.scalar])
	}
	for _, k := range []string{"frames", "chassisId"} {
		if is(p, k) && !jsSame(out[k], p[k]) {
			return nil, Fail("The switch took the change but " + k + " reads " + String(out[k]) + ".")
		}
	}
	for _, l := range lldpLimits {
		if v, ok := nums[l.key]; ok && Number(out[l.key]) != float64(v) {
			return nil, Fail("The switch took the change but " + l.name + " reads " + String(out[l.key]) + ".")
		}
	}
	return out, nil
}

// SetRspanVlan is the RSPAN VLAN page: which VLAN carries the copies of a
// remote mirroring session between switches (rlRspanRemoteVlan), 0 for
// none. The VLAN must already be in the VLAN database (the MIB says so),
// but .253 takes one that is not, so the app checks first
// (dot1qVlanStaticRowStatus). The switch holds one RSPAN VLAN and refuses a second
// while one is set (4.1.9.92), so a change from one VLAN to another goes
// through none, and a refused second step puts the first VLAN back. The
// read-back decides.
func (r *R) SetRspanVlan(vlan any) (M, error) {
	n := Number(vlan)
	if vlan == nil {
		n = 0
	}
	if !isWhole(n) || n < 0 || n > 4094 || n == 1 {
		return nil, Fail("The RSPAN VLAN must be 2 to 4094, or 0 for none.")
	}
	want := int(n)
	if want != 0 && r.Int(vlanStaticRowStatus+"."+strconv.Itoa(want)) == nil {
		return nil, Fail("There is no VLAN " + strconv.Itoa(want) + ". Add it in VLAN Settings first.")
	}
	forms := []Form{{"one PDU", [][]SetVBAlias{{I(rspanVlan, want)}}}}
	var undo func()
	if cur := r.Int(rspanVlan); cur != nil && *cur != 0 && want != 0 && int(*cur) != want {
		forms = []Form{{"through none", [][]SetVBAlias{{I(rspanVlan, 0)}, {I(rspanVlan, want)}}}}
		undo = r.UndoPDU(I(rspanVlan, int(*cur)))
	}
	t, err := r.TryForms(forms, func() (bool, error) { return IntIs(r.Int(rspanVlan), float64(want)), nil }, undo, false)
	if err != nil {
		return nil, Fail("RSPAN VLAN: " + err.Error())
	}
	out := t.M()
	out["rspanVlan"] = want
	return out, nil
}

// SetVlanPortFrames is VLAN Interface Settings' Frame Type and Ingress
// Filtering for one port or LAG (dot1qPortAcceptableFrameTypes and
// dot1qPortIngressFiltering, indexed by bridge port, which is the ifIndex
// on these switches). The read-back decides.
func (r *R) SetVlanPortFrames(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, Fail(err.Error())
	}
	ix := "." + strconv.Itoa(ifx)
	var vbs []SetVBAlias
	want := M{}
	if is(p, "frames") {
		v := keyOfName(frameTypes, p["frames"])
		if v == 0 {
			return nil, Fail("frames must be all, tagged or untagged.")
		}
		vbs = append(vbs, I(vlanPortTable+".2"+ix, v))
		want["frames"] = frameTypes[v]
	}
	if is(p, "ingressFilter") {
		vbs = append(vbs, I(vlanPortTable+".3"+ix, tvOf(p["ingressFilter"])))
		want["ingressFilter"] = Truthy(p["ingressFilter"])
	}
	if is(p, "ethertype") {
		e := strings.ToLower(Text(p["ethertype"]))
		hex, ok := map[string]int{"8100": 0x8100, "88a8": 0x88a8, "9100": 0x9100, "9200": 0x9200}[e]
		if !ok {
			return nil, Fail("ethertype must be 8100, 88a8, 9100 or 9200.")
		}
		oid := portEthertype + ".1" + ix
		forms := []Form{{"the Ethertype as a number", [][]SetVBAlias{{I(oid, hex)}}}}
		if dec, err := strconv.Atoi(e); err == nil {
			forms = append(forms, Form{"the hex digits as a decimal number", [][]SetVBAlias{{I(oid, dec)}}})
		}
		if e == "8100" {
			forms = append(forms, Form{"0, the default", [][]SetVBAlias{{I(oid, 0)}}})
		}
		t, err := r.TryForms(forms, func() (bool, error) {
			return ethertypeOf(r.GetInt(oid)) == e, nil
		}, nil, false)
		if err != nil {
			return nil, err
		}
		if len(vbs) == 0 {
			out := t.M()
			out["ifIndex"], out["ethertype"] = ifx, e
			return out, nil
		}
		want["ethertype"] = e
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		back, err := r.GetScalars([]KV{{"frames", vlanPortTable + ".2" + ix}, {"filter", vlanPortTable + ".3" + ix}}, 0)
		if err != nil {
			return false, err
		}
		if f, ok := want["frames"]; ok && Named(frameTypes, back["frames"]) != f {
			return false, nil
		}
		if f, ok := want["ingressFilter"]; ok && Truth(back["filter"]) != f {
			return false, nil
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	for k, v := range want {
		out[k] = v
	}
	return out, nil
}

// SetLacp is the LACP page: the system priority (rlDot3adAggLacpSystemPriority)
// and, for one port, its LACP port priority (dot3adAggPortActorPortPriority)
// and timeout (the lacpTimeout bit of dot3adAggPortActorAdminState, kept
// with the state's other bits). The read-back decides.
func (r *R) SetLacp(p M) (M, error) {
	var vbs []SetVBAlias
	if is(p, "systemPriority") {
		n := Number(p["systemPriority"])
		if !isWhole(n) || n < 1 || n > 65535 {
			return nil, Fail("The LACP system priority is 1 to 65535.")
		}
		vbs = append(vbs, I(lacpSysPrio, int(n)))
	}
	ix := ""
	if is(p, "priority") || is(p, "timeout") {
		ifx, err := checkFront(p["ifIndex"])
		if err != nil {
			return nil, err
		}
		ix = "." + strconv.Itoa(ifx)
	}
	if is(p, "priority") {
		n := Number(p["priority"])
		if !isWhole(n) || n < 1 || n > 65535 {
			return nil, Fail("The LACP port priority is 1 to 65535.")
		}
		vbs = append(vbs, I(lacpPorts+".15"+ix, int(n)))
	}
	if is(p, "timeout") {
		t := String(p["timeout"])
		if t != "short" && t != "long" {
			return nil, Fail("timeout must be short or long.")
		}
		vb, err := r.GetChunk([]string{lacpPorts + ".20" + ix})
		if err != nil {
			return nil, err
		}
		var state []byte
		if len(vb) > 0 && !vb[0].IsErr() {
			state, _ = vb[0].Value.([]byte)
		}
		if len(state) == 0 {
			return nil, Fail("The switch did not report this port's LACP state.")
		}
		b := append([]byte{}, state...)
		if t == "short" {
			b[0] |= 0x40
		} else {
			b[0] &^= 0x40
		}
		vbs = append(vbs, OCT(lacpPorts+".20"+ix, b))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	out := M{}
	for _, vb := range vbs {
		got, err := r.GetChunk([]string{vb.OID})
		if err != nil {
			return nil, err
		}
		if len(got) == 0 || got[0].IsErr() {
			return nil, Fail("The switch took the change but did not read it back (" + vb.OID + ").")
		}
		switch {
		case vb.OID == lacpSysPrio:
			if Number(got[0].Value) != Number(p["systemPriority"]) {
				return nil, Fail("The switch took the change but the system priority reads " + String(got[0].Value) + ".")
			}
			out["systemPriority"] = Num(got[0].Value)
		case strings.HasPrefix(vb.OID, lacpPorts+".15."):
			if Number(got[0].Value) != Number(p["priority"]) {
				return nil, Fail("The switch took the change but the port priority reads " + String(got[0].Value) + ".")
			}
			out["priority"] = Num(got[0].Value)
		default:
			now := lacpTimeoutOf(got[0].Value)
			if now != p["timeout"] {
				return nil, Fail("The switch took the change but the LACP timeout reads " + String(now) + ".")
			}
			out["timeout"] = now
		}
	}
	return out, nil
}

// SetCdpGlobal is the CDP Properties page, all but CDP Status (SetGlobal):
// frames handling, voice VLAN advertisement, mandatory TLV validation, the
// version, hold time and transmission rate, the device ID format, the source
// interface (0 for the default) and the three mismatch syslog switches. The
// read-back decides.
func (r *R) SetCdpGlobal(p M) (M, error) {
	type one struct {
		key, scalar string
		names       map[int]string
		lo, hi      int
		truth       bool
	}
	fields := []one{
		{key: "frames", scalar: "cdpFrames", names: cdpFrames},
		{key: "voiceAdvert", scalar: "cdpVoiceAdvert", truth: true},
		{key: "validateTlvs", scalar: "cdpValidate", truth: true},
		{key: "version", scalar: "cdpVersion", names: cdpVersion},
		{key: "holdTime", scalar: "cdpHoldTime", lo: 10, hi: 255},
		{key: "txRate", scalar: "cdpTxRate", lo: 5, hi: 254},
		{key: "deviceIdFormat", scalar: "cdpIdFormat", names: cdpIdFormat},
		{key: "sourceIfIndex", scalar: "cdpSource", lo: 0, hi: 1 << 30},
		{key: "logVoice", scalar: "cdpLogVoice", truth: true},
		{key: "logNative", scalar: "cdpLogNative", truth: true},
		{key: "logDuplex", scalar: "cdpLogDuplex", truth: true},
	}
	var vbs []SetVBAlias
	var asked []one
	for _, f := range fields {
		if !is(p, f.key) {
			continue
		}
		v := 0
		switch {
		case f.truth:
			v = tvOf(p[f.key])
		case f.names != nil:
			v = keyOfName(f.names, p[f.key])
			if v == 0 {
				return nil, Fail(f.key + " is not one of the switch's choices.")
			}
		default:
			n, ok := whole(p[f.key])
			if !ok || int(n) < f.lo || int(n) > f.hi {
				return nil, Fail(f.key + " is " + itoa(f.lo) + " to " + itoa(f.hi) + ".")
			}
			v = int(n)
		}
		vbs = append(vbs, I(portScalar(f.scalar), v))
		asked = append(asked, f)
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	var kv []KV
	for _, f := range asked {
		kv = append(kv, KV{f.key, portScalar(f.scalar)})
	}
	back, err := r.GetScalars(kv, 0)
	if err != nil {
		return nil, err
	}
	out := M{}
	for _, f := range asked {
		var now any
		switch {
		case f.truth:
			now = Truth(back[f.key])
		case f.names != nil:
			now = Named(f.names, back[f.key])
		default:
			now = Num(back[f.key])
		}
		want := p[f.key]
		if f.truth {
			want = Truthy(want)
		}
		if !jsSame(now, want) {
			return nil, Fail("The switch took the change but " + f.key + " reads " + String(now) + ".")
		}
		out[f.key] = now
	}
	return out, nil
}

// SetLldpDot1 is LLDP Port Settings' 802.1 items on one port: pvid (send
// the port VLAN ID), vlans (the VLAN IDs whose names it sends, from the
// VLANs the switch offers on the port) and protocols (the protocol rows,
// by index, it sends). Only the rows that change are written.
func (r *R) SetLldpDot1(ifIndex any, w M) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	now := r.readLldpDot1([]int{ifx})[ifx]
	if now == nil {
		return nil, Fail("The switch reports no 802.1 LLDP items on this port.")
	}
	s := strconv.Itoa(ifx)
	vbs := []SetVBAlias{}
	type want struct {
		oid string
		on  bool
	}
	wants := []want{}
	if is(w, "pvid") {
		on := Truthy(w["pvid"])
		vbs = append(vbs, I(lldpDot1Port+".1."+s, tvOf(on)))
		wants = append(wants, want{lldpDot1Port + ".1." + s, on})
	}
	setList := func(key, table string, choices []int, current map[int]bool) error {
		list, ok := w[key].([]any)
		if !ok {
			return Fail(key + " must be a list.")
		}
		on := map[int]bool{}
		for _, x := range list {
			n := int(Number(x))
			found := false
			for _, c := range choices {
				found = found || c == n
			}
			if !found {
				return Fail("This port does not offer " + key + " " + NumStr(Number(x)) + ".")
			}
			on[n] = true
		}
		for _, c := range choices {
			if on[c] != current[c] {
				oid := table + ".1." + s + "." + strconv.Itoa(c)
				vbs = append(vbs, I(oid, tvOf(on[c])))
				wants = append(wants, want{oid, on[c]})
			}
		}
		return nil
	}
	if is(w, "vlans") {
		choices, cur := []int{}, map[int]bool{}
		for _, v := range now["vlanChoices"].(L) {
			choices = append(choices, v.(int))
		}
		for _, v := range now["vlans"].(L) {
			cur[v.(int)] = true
		}
		if err := setList("vlans", lldpDot1Vlan, choices, cur); err != nil {
			return nil, err
		}
	}
	if is(w, "protocols") {
		choices, cur := []int{}, map[int]bool{}
		for _, v := range now["protocols"].(L) {
			m := v.(M)
			choices = append(choices, m["index"].(int))
			cur[m["index"].(int)] = Truthy(m["on"])
		}
		if err := setList("protocols", lldpDot1Proto, choices, cur); err != nil {
			return nil, err
		}
	}
	if len(vbs) == 0 {
		return M{"ok": true, "ifIndex": ifx, "via": "nothing to change", "refused": L{}}, nil
	}
	each := [][]SetVBAlias{}
	for _, v := range vbs {
		each = append(each, []SetVBAlias{v})
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}, {"one SET each", each}}, func() (bool, error) {
		for _, x := range wants {
			if Truthy(Truth(r.GetInt(x.oid))) != x.on {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	return out, nil
}
