package reads

import (
	"strconv"
	"strings"
)

// The per-port DoS filters: the switch's Security > Denial of Service
// Prevention pages SYN Filtering, ICMP Filtering and IP Fragments Filtering
// (rlSecuritySuiteDenyTypesTable, V.120.8.1) and SYN Rate Protection
// (rlSecuritySuiteDoSSynAttackTable, V.120.7.1). Encoded from the rows
// dos-filters-probe made and read back on .253 (4.1.9.92, 14 Dec 2026,
// docs/SWITCH-NOTES.md):
//
//   - a filter is .8.1.6.<ifIndex>.<type>.<ip 4>.<mask 4>.<port> = createAndGo,
//     type 1 SYN, 2 ICMP echo request, 3 fragments; "all addresses" is
//     0.0.0.0 / 0.0.0.0 and "all ports" (and the port of an ICMP or fragments
//     filter) is 0. The switch's own CLI line for port 0 is "any".
//   - a SYN rate limit is .7.1.<col>.<ifIndex>.<ip 4>.<mask 4>, the rate
//     (.4) and createAndGo (.6) in one PDU.
//   - destroy (6) on the status column removes either.

var (
	secDosRate  = secDOS + ".7.1"
	secDosDeny  = secDOS + ".8.1"
	dosDenyKind = map[string]int{"syn": 1, "icmp": 2, "fragmented": 3}
)

// DosFilter is one filter's index, checked.
type DosFilter struct {
	IfIndex   int
	Kind      string
	IP, Mask  string
	Port      int // SYN filters only; 0 is every port
	Rate      int // SYN rate limits only
	rateLimit bool
}

// dosAddr is the destination of a filter: "any" (or empty) is 0.0.0.0 /
// 0.0.0.0, else an address and a mask.
func dosAddr(ip, mask any) (string, string, error) {
	t := strings.TrimSpace(jsOrEmpty(ip))
	if t == "" || strings.EqualFold(t, "any") {
		return "0.0.0.0", "0.0.0.0", nil
	}
	a, err := secCheckIP(ip)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(jsOrEmpty(mask)) == "" {
		return a, "255.255.255.255", nil
	}
	m, err := CheckMask(mask)
	if err != nil {
		return "", "", err
	}
	return a, m, nil
}

// checkDosFilter is a filter from a body: ifIndex, kind (syn, icmp,
// fragmented or rate), ip, mask, port (syn), rate (rate).
func checkDosFilter(p M, create bool) (DosFilter, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return DosFilter{}, err
	}
	kind := jsOrEmpty(p["kind"])
	f := DosFilter{IfIndex: ifx, Kind: kind}
	if kind == "rate" {
		f.rateLimit = true
	} else if _, ok := dosDenyKind[kind]; !ok {
		return DosFilter{}, Fail("kind must be syn, icmp, fragmented or rate.")
	}
	if f.IP, f.Mask, err = dosAddr(p["ip"], p["mask"]); err != nil {
		return DosFilter{}, err
	}
	if kind == "syn" && p["port"] != nil && !strings.EqualFold(jsOrEmpty(p["port"]), "any") {
		n := Number(p["port"])
		if !isWhole(n) || n < 0 || n > 65535 {
			return DosFilter{}, Fail("The TCP port is 1 to 65535, or any.")
		}
		f.Port = int(n)
	}
	if f.rateLimit && create {
		n := Number(p["rate"])
		if !isWhole(n) || n < 199 || n > 1000 {
			return DosFilter{}, Fail("The SYN rate limit is 199 to 1000 packets a second.")
		}
		f.Rate = int(n)
	}
	return f, nil
}

// statusOID is the filter's RowStatus object.
func (f DosFilter) statusOID() string {
	if f.rateLimit {
		return secDosRate + ".6." + f.index()
	}
	return secDosDeny + ".6." + f.index()
}

func (f DosFilter) index() string {
	if f.rateLimit {
		return strconv.Itoa(f.IfIndex) + "." + f.IP + "." + f.Mask
	}
	return strconv.Itoa(f.IfIndex) + "." + strconv.Itoa(dosDenyKind[f.Kind]) + "." + f.IP + "." + f.Mask + "." + strconv.Itoa(f.Port)
}

func (f DosFilter) m() M {
	out := M{"ifIndex": f.IfIndex, "kind": f.Kind, "ip": f.IP, "mask": f.Mask}
	if f.Kind == "syn" {
		out["port"] = f.Port
	}
	if f.rateLimit && f.Rate > 0 {
		out["rate"] = f.Rate
	}
	return out
}

// needPerPortDos refuses before the write while DoS prevention leaves out
// per-port rules: .253 made no per-port rule in "switch-wide rules only"
// mode (SWITCH-NOTES), and with the mode off such a rule does nothing.
func (r *R) needPerPortDos() error {
	s, err := r.GetScalars([]KV{{"m", secScalar["dosMode"]}}, 0)
	if err != nil {
		return err
	}
	switch Num(s["m"]) {
	case 2.0, 4.0:
		return nil
	}
	return Fail("Set DoS Prevention to System-Level and Interface-Level Prevention first (Security Suite Settings): the switch applies per-port filters only then.")
}

// AddDosFilter makes one per-port filter (SYN, ICMP, fragments or a SYN
// rate limit) and reads its row back.
func (r *R) AddDosFilter(p M) (M, error) {
	f, err := checkDosFilter(p, true)
	if err != nil {
		return nil, err
	}
	if err := r.needPerPortDos(); err != nil {
		return nil, err
	}
	st := f.statusOID()
	if r.RowStatusIs(st, RowActive) {
		return nil, Fail("That filter is already on the switch.")
	}
	vbs := []SetVBAlias{}
	if f.rateLimit {
		vbs = append(vbs, I(secDosRate+".4."+f.index(), f.Rate))
	}
	vbs = append(vbs, I(st, RowCreateAndGo))
	t, err := r.TryForms([]Form{{Name: "createAndGo", Steps: [][]SetVBAlias{vbs}}},
		func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := f.m()
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// RemoveDosFilter destroys one per-port filter and checks it is gone.
func (r *R) RemoveDosFilter(p M) (M, error) {
	f, err := checkDosFilter(p, false)
	if err != nil {
		return nil, err
	}
	st := f.statusOID()
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.RowStatusIs(st, RowActive) {
		return nil, Fail("The switch still has that filter.")
	}
	return f.m(), nil
}
