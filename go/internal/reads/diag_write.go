package reads

import (
	"crypto/rand"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// switch-diag.js ping, startTrace and stopTrace: a ping or traceroute run
// from the switch. Starting or removing one is a SET; nothing they touch
// is configuration.

const pingEntry = "1.3.6.1.4.1.9.6.1.101.35.4.2.1" // rsPingInetEntry

var pingCompletion = map[float64]string{1: "ok", 2: "timeout", 3: "net-unreachable", 4: "host-unreachable", 5: "protocol-unreachable",
	6: "time-to-live-exceeded", 7: "reassembly-time-exceeded", 8: "unable-to-send", 9: "bad-reply-data", 10: "incomplete"}

const pingRunning = 10

var diagIPv4 = regexp.MustCompile(`^(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}$`)

// CheckAddress is checkAddress: an IPv4 address, trimmed.
func CheckAddress(address any) (string, error) {
	a := ""
	if address != nil {
		a = strings.TrimSpace(String(address))
	}
	if !diagIPv4.MatchString(a) {
		return "", errors.New("The address must be an IPv4 address, such as 192.0.2.1.")
	}
	return a, nil
}

// diagRange is checkRange: dflt when v is absent or "".
func diagRange(v any, lo, hi int, what string, dflt int) (int, error) {
	if v == nil || v == "" {
		return dflt, nil
	}
	return intIn(v, lo, hi, what)
}

func pingOid(col int, ip string) string { return pingEntry + "." + itoa(col) + ".1.4." + ip }

// PingStep is how often a running ping is read (stepMs); tests shorten it.
var PingStep = time.Second

// Ping is ping: count echoes (1 to 10, default 4), each waited for
// timeoutMs (500 to 5000, default 2000); done when the switch says so.
func (r *R) Ping(address, count, timeoutMs any) (M, error) {
	ip, err := CheckAddress(address)
	if err != nil {
		return nil, err
	}
	n, err := diagRange(count, 1, 10, "The count", 4)
	if err != nil {
		return nil, err
	}
	to, err := diagRange(timeoutMs, 500, 5000, "The timeout", 2000)
	if err != nil {
		return nil, err
	}
	status := pingOid(15, ip)
	if r.Int(status) != nil {
		return nil, errors.New("A ping to " + ip + " is already running on the switch. Try again in a few seconds.")
	}
	tried, err := r.TryForms([]Form{{Name: "count, size, timeout and createAndGo in one PDU", Steps: [][]SetVBAlias{{
		I(pingOid(3, ip), n), I(pingOid(4, ip), 64), I(pingOid(5, ip), to), I(status, RowCreateAndGo)}}}},
		func() (bool, error) { return r.Int(status) != nil, nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.SetVarbinds(I(status, RowDestroy)) }()
	// The switch sends one echo a second or so; give each its timeout and
	// a few seconds over before calling the run lost.
	limitMs := n*(to+1000) + 5000
	until := time.Now().Add(time.Duration(limitMs) * time.Millisecond)
	cols := []int{8, 9, 10, 11, 12, 13} // sent, received, min, avg, max, completion
	oids := make([]string, len(cols))
	for i, c := range cols {
		oids[i] = pingOid(c, ip)
	}
	var v []any
	for {
		time.Sleep(PingStep)
		vbs, err := r.GetChunk(oids)
		if err != nil {
			return nil, err
		}
		v = make([]any, len(cols))
		for i := range cols {
			v[i] = numOf(vbs, i)
		}
		if c, ok := v[5].(float64); ok && c != pingRunning {
			break
		}
		if time.Now().After(until) {
			return nil, errors.New("The switch started the ping but did not finish it in " + strconv.Itoa(int(float64(limitMs)/1000+0.5)) + " s.")
		}
	}
	f := func(x any) float64 { n, _ := x.(float64); return n }
	answered := f(v[1]) > 0
	pick := func(x any) any {
		if answered {
			return x
		}
		return nil
	}
	c := v[5].(float64)
	result, ok := pingCompletion[c]
	if !ok {
		result = String(c)
	}
	return M{"address": ip, "sent": v[0], "received": v[1], "lost": f(v[0]) - f(v[1]),
		"minMs": pick(v[2]), "avgMs": pick(v[3]), "maxMs": pick(v[4]), "result": result, "via": tried.Via}, nil
}

func traceIndex(test string) string { return NameIndex("sbs-tool") + "." + NameIndex(test) }
func traceCtlOid(col int, test string) string {
	return traceCtl + "." + itoa(col) + "." + traceIndex(test)
}

func checkTest(test any) (string, error) {
	t := ""
	if test != nil {
		t = String(test)
	}
	if !testName.MatchString(t) {
		return "", errors.New("The test must be one this app started.")
	}
	return t, nil
}

// newTestName is "sbs-" + Date.now() and two random characters, base 36.
func newTestName() string {
	k, _ := rand.Int(rand.Reader, big.NewInt(1296))
	tail := strconv.FormatInt(k.Int64(), 36)
	if len(tail) < 2 {
		tail = "0" + tail
	}
	return "sbs-" + strconv.FormatInt(time.Now().UnixMilli(), 36) + tail
}

// StartTrace is startTrace: at most maxHops hops (1 to 30, default 15),
// three probes a hop, each waited for 2 s.
func (r *R) StartTrace(address, maxHops any) (M, error) {
	ip, err := CheckAddress(address)
	if err != nil {
		return nil, err
	}
	hops, err := diagRange(maxHops, 1, 30, "The number of hops", 15)
	if err != nil {
		return nil, err
	}
	test := newTestName()
	status := traceCtlOid(27, test)
	var octets []byte
	for _, p := range strings.Split(ip, ".") {
		n, _ := strconv.Atoi(p)
		octets = append(octets, byte(n))
	}
	tried, err := r.TryForms([]Form{{Name: "target, timeout, probes, hops, enabled and createAndGo in one PDU", Steps: [][]SetVBAlias{{
		I(traceCtlOid(3, test), 1), OCT(traceCtlOid(4, test), octets),
		G(traceCtlOid(7, test), 2), G(traceCtlOid(8, test), 3), G(traceCtlOid(10, test), hops),
		I(traceCtlOid(21, test), 1), I(status, RowCreateAndGo)}}}},
		func() (bool, error) { return r.Int(status) != nil, nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	return M{"test": test, "address": ip, "maxHops": hops, "via": tried.Via}, nil
}

// StopTrace is stopTrace: the row removed, its results and history with it.
func (r *R) StopTrace(test any) (M, error) {
	t, err := checkTest(test)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(traceCtlOid(27, t), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"test": t, "removed": true}, nil
}
