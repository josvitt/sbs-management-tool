package labtests

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
	"golang.org/x/crypto/nacl/box"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// stack-record: a read-only recording of the switch for the recorded-switch
// tests, made the way test/fixtures/live was made: every varbind the switch
// answers while the app does one full collection and every route that only
// reads, plus walks of the stack, unit, entity and PoE tables. The app's SNMP
// goes through a local relay that keeps each answer.
//
// The recording holds the switch's own names and addresses, so it is never
// written in the clear: it is sealed (NaCl anonymous box) to the public key
// given as --seal-<64 hex digits>, and only whoever holds the private key can
// open it and scrub it before it becomes a fixture. The log says only what a
// stack looks like (units, models, port names per unit, ifIndex ranges).
func init() {
	register(Test{Name: "stack-record", Usage: "<address> [results folder] --seal-<public key hex>", Minutes: 30,
		NotInAll: "a one-off read-only recording, sealed to a key given when it is run",
		SNMP:     &labkit.Options{Timeout: 10 * time.Second, Retries: 1}, Run: runStackRecord})
}

// The extra tables walked straight from the switch (through the relay).
var stackRecordWalks = []string{
	"1.3.6.1.2.1.1",            // system
	"1.3.6.1.2.1.2.2.1",        // ifTable
	"1.3.6.1.2.1.31.1.1.1",     // ifXTable
	"1.3.6.1.2.1.47.1.1.1",     // entPhysicalTable
	"1.3.6.1.2.1.47.1.3",       // entity mapping
	"1.3.6.1.2.1.17.1.4.1",     // dot1dBasePortTable
	"1.3.6.1.2.1.105",          // POWER-ETHERNET-MIB
	vendor + ".53",             // rlPhd: stack, units, stack ports, unit-port mapping
	vendor + ".107",            // rlStack
	vendor + ".83",             // rlEnv: fans, supplies, sensors
	vendor + ".108",            // rlPoe
	vendor + ".54.43",          // rlifPresentTable
	"1.3.6.1.4.1.9.9.91.1.1.1", // entSensorValueTable
}

type relay struct {
	sw   *net.UDPAddr
	ln   *net.UDPConn
	mu   sync.Mutex
	up   map[string]*net.UDPConn
	got  map[string]testswitch.Varbind
	pdus int
}

func startRelay(host string) (*relay, error) { return startRelayTo(host, "161") }

func startRelayTo(host, port string) (*relay, error) {
	sw, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	ln, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	r := &relay{sw: sw, ln: ln, up: map[string]*net.UDPConn{}, got: map[string]testswitch.Varbind{}}
	go r.serve()
	return r, nil
}

func (r *relay) port() int { return r.ln.LocalAddr().(*net.UDPAddr).Port }

func (r *relay) serve() {
	buf := make([]byte, 65536)
	for {
		n, from, err := r.ln.ReadFromUDP(buf)
		if err != nil {
			return
		}
		r.mu.Lock()
		c := r.up[from.String()]
		if c == nil {
			c, err = net.DialUDP("udp4", nil, r.sw)
			if err != nil {
				r.mu.Unlock()
				continue
			}
			r.up[from.String()] = c
			go r.back(c, from)
		}
		r.mu.Unlock()
		c.Write(append([]byte(nil), buf[:n]...))
	}
}

func (r *relay) back(c *net.UDPConn, to *net.UDPAddr) {
	buf := make([]byte, 65536)
	dec := &gosnmp.GoSNMP{Version: gosnmp.Version2c, Logger: gosnmp.NewLogger(nil)}
	for {
		n, err := c.Read(buf)
		if err != nil {
			return
		}
		pkt := append([]byte(nil), buf[:n]...)
		r.ln.WriteToUDP(pkt, to)
		p, err := dec.SnmpDecodePacket(pkt)
		if err != nil || p.PDUType != gosnmp.GetResponse || p.Error != gosnmp.NoError {
			continue
		}
		r.mu.Lock()
		r.pdus++
		for _, v := range p.Variables {
			if vb, ok := recordedOf(v); ok {
				r.got[vb.OID] = vb
			}
		}
		r.mu.Unlock()
	}
}

func (r *relay) close() {
	r.ln.Close()
	r.mu.Lock()
	for _, c := range r.up {
		c.Close()
	}
	r.mu.Unlock()
}

// recordedOf is a gosnmp varbind as a recording holds it.
func recordedOf(v gosnmp.SnmpPDU) (testswitch.Varbind, bool) {
	vb := testswitch.Varbind{OID: strings.TrimPrefix(v.Name, ".")}
	vb.Type = int(v.Type)
	switch v.Type {
	case gosnmp.Integer:
		vb.Int = int64(gosnmp.ToBigInt(v.Value).Int64())
	case gosnmp.Counter32, gosnmp.Gauge32, gosnmp.TimeTicks, gosnmp.Uinteger32:
		vb.Uint = gosnmp.ToBigInt(v.Value).Uint64()
	case gosnmp.Counter64:
		vb.Bytes = new(big.Int).Set(gosnmp.ToBigInt(v.Value)).Bytes()
	case gosnmp.OctetString, gosnmp.Opaque, gosnmp.BitString:
		b, _ := v.Value.([]byte)
		vb.Bytes = append([]byte{}, b...)
		if v.Type == gosnmp.BitString {
			vb.Type = testswitch.OctetString
		}
	case gosnmp.ObjectIdentifier, gosnmp.IPAddress:
		s, _ := v.Value.(string)
		vb.Str = strings.TrimPrefix(s, ".")
	default:
		return vb, false
	}
	return vb, true
}

var sealFlag = regexp.MustCompile(`^seal-([0-9a-f]{64})$`)

func runStackRecord(k *labkit.Kit, a Args) int {
	var pub *[32]byte
	for f := range a.Flags {
		if m := sealFlag.FindStringSubmatch(f); m != nil {
			b, _ := hex.DecodeString(m[1])
			pub = new([32]byte)
			copy(pub[:], b)
		}
	}
	if pub == nil {
		k.Check("a key to seal the recording to (--seal-<hex>)", false, "none given")
		return k.Finish("NOT STARTED", false, "-")
	}
	k.RefuseIfAppRunning("")
	rl, err := startRelay(k.Host)
	if err != nil {
		k.Check("the relay started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	defer rl.close()
	k.Target.Host, k.Target.Port = "127.0.0.1", rl.port()
	k.AppEnv = map[string]string{"SBS_SNMP_REDIRECT": k.Host + "=127.0.0.1:" + strconv.Itoa(rl.port())}

	answers := map[string]any{}
	// 1. The tables a stack is in, straight from the switch.
	for _, oid := range stackRecordWalks {
		rows, err := k.Walk(oid)
		k.Check("walk "+oid, err == nil, fmt.Sprintf("%d rows %v", len(rows), errText(err)))
	}
	stackSummary(k, rl)

	// 2. The app: one full collection, then every route that only reads.
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if err := k.SaveSwitch(3600); err != nil {
		k.Check("the switch saved in the app", false, err.Error())
	}
	if r := k.Do("POST", "/api/collect/now", labkit.M{"target": k.TargetJSON()}); r.HTTPOK {
		answers["POST /api/collect/now"] = r.M
	}
	err = k.WaitForSnapshot(5 * time.Minute)
	k.Check("a full collection", err == nil, errText(err))
	if r := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil); r.HTTPOK {
		answers["GET /api/collector/snapshot"] = r.M
	}
	sweepReads(k, answers)

	// 3. Sealed to the key.
	rl.mu.Lock()
	vbs := make([]testswitch.Varbind, 0, len(rl.got))
	for _, v := range rl.got {
		vbs = append(vbs, v)
	}
	pdus := rl.pdus
	rl.mu.Unlock()
	sort.Slice(vbs, func(i, j int) bool { return testswitch.Compare(vbs[i].OID, vbs[j].OID) < 0 })
	rec := make([][]any, len(vbs))
	for i, v := range vbs {
		rec[i] = v.Recorded()
	}
	out := map[string]any{"recordedAt": time.Now().UTC().Format("2006-01-02"), "pdus": pdus, "varbinds": rec, "answers": answers}
	raw, _ := json.Marshal(out)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(raw)
	zw.Close()
	sealed, err := box.SealAnonymous(nil, gz.Bytes(), pub, nil)
	k.Check("sealed the recording", err == nil, errText(err))
	if err == nil && k.OutDir != "" {
		os.MkdirAll(k.OutDir, 0o755)
		f := filepath.Join(k.OutDir, "stack-recording.sealed")
		err = os.WriteFile(f, sealed, 0o644)
		// The sealed bytes also go in the log, for a reader that cannot
		// download the results: only the key's holder can open them.
		b64 := base64.StdEncoding.EncodeToString(sealed)
		for i := 0; i < len(b64); i += 4000 {
			fmt.Printf("SEALED %d %s\n", i/4000, b64[i:min(len(b64), i+4000)])
		}
		k.Check("wrote the sealed recording", err == nil, fmt.Sprintf("%d varbinds from %d answers, %d bytes sealed %v", len(vbs), pdus, len(sealed), errText(err)))
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// stackSummary logs what a stack looks like, without names or addresses.
func stackSummary(k *labkit.Kit, rl *relay) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	str := func(oid string) string {
		v, ok := rl.got[oid]
		if !ok {
			return ""
		}
		if v.Type == testswitch.OctetString {
			return string(v.Bytes)
		}
		return fmt.Sprint(v.JSON())
	}
	col := func(prefix string) map[string]testswitch.Varbind {
		m := map[string]testswitch.Varbind{}
		for o, v := range rl.got {
			if strings.HasPrefix(o, prefix+".") {
				m[strings.TrimPrefix(o, prefix+".")] = v
			}
		}
		return m
	}
	keys := func(m map[string]testswitch.Varbind) []string {
		var ks []string
		for x := range m {
			ks = append(ks, x)
		}
		sort.Slice(ks, func(i, j int) bool { return testswitch.Compare(ks[i], ks[j]) < 0 })
		return ks
	}
	// rlPhdStackTable: unit, product, software.
	units := col(vendor + ".53.4.1.1")
	k.Sayf("rlPhdStackTable rows: %d", len(units))
	for _, idx := range keys(units) {
		k.Sayf("  unit row %s: unit=%v product=%q software=%q", idx, units[idx].JSON(),
			str(vendor+".53.4.1.2."+idx), str(vendor+".53.4.1.3."+idx))
	}
	for _, p := range []string{vendor + ".107.3.0", vendor + ".107.6.0", vendor + ".107.7.0"} {
		k.Sayf("  %s = %s", p, str(p))
	}
	// ifName by ifIndex, grouped by the unit in the name.
	names := col("1.3.6.1.2.1.31.1.1.1.1")
	byUnit := map[string][]string{}
	var order []string
	re := regexp.MustCompile(`^([a-zA-Z-]+)(\d+)/(\d+)/(\d+)$`)
	for _, idx := range keys(names) {
		n := string(names[idx].Bytes)
		grp := "other"
		if m := re.FindStringSubmatch(n); m != nil {
			grp = "unit " + m[2] + " " + m[1]
		} else if mm := regexp.MustCompile(`^[a-zA-Z-]+`).FindString(n); mm != "" {
			grp = mm
		}
		if _, ok := byUnit[grp]; !ok {
			order = append(order, grp)
		}
		byUnit[grp] = append(byUnit[grp], idx+"="+n)
	}
	for _, g := range order {
		l := byUnit[g]
		k.Sayf("  ifName %s: %d, first %s, last %s", g, len(l), l[0], l[len(l)-1])
	}
	// entPhysicalTable: class and model name only.
	cls := col("1.3.6.1.2.1.47.1.1.1.1.5")
	for _, idx := range keys(cls) {
		c := fmt.Sprint(cls[idx].JSON())
		if c == "3" || c == "9" || c == "6" || c == "7" || c == "8" {
			k.Sayf("  entPhysical %s class=%s contained-in=%s model=%q name=%q descr=%q", idx, c,
				str("1.3.6.1.2.1.47.1.1.1.1.4."+idx), str("1.3.6.1.2.1.47.1.1.1.1.13."+idx),
				str("1.3.6.1.2.1.47.1.1.1.1.7."+idx), str("1.3.6.1.2.1.47.1.1.1.1.2."+idx))
		}
	}
	for _, t := range []struct{ name, oid string }{
		{"pethMainPse rows", "1.3.6.1.2.1.105.1.3.1.1.2"},
		{"rlPhdUnitGenParam rows", vendor + ".53.14.1.1"},
		{"rlPhdUnitEnvParam rows", vendor + ".53.15.1.1"},
		{"rlPhdUnitStackPort rows", vendor + ".53.25.1.1"},
		{"rlEnvMonFanStatus rows", vendor + ".83.1.1.1.1"},
		{"rlEnvMonSupplyStatus rows", vendor + ".83.1.2.1.1"},
		{"rlStackActiveUnitId rows", vendor + ".107.1.1.2"},
	} {
		m := col(t.oid)
		k.Sayf("  %s: %d (%s)", t.name, len(m), strings.Join(keys(m), " "))
	}
}

// sweepReads asks every route that only reads, as the API sample sweep
// does, and keeps the answers.
func sweepReads(k *labkit.Kit, answers map[string]any) {
	spec, err := contract.Load(k.Root)
	if err != nil {
		k.Check("the API contract", false, err.Error())
		return
	}
	prog, err := testapp.Program(k.Root)
	if err != nil {
		k.Check("the server program", false, err.Error())
		return
	}
	routes, err := contract.Routes(prog, k.Root)
	if err != nil {
		k.Check("the routes", false, err.Error())
		return
	}
	// Only the panels' reads: nothing that pings, stages, trusts a key or updates.
	allow := regexp.MustCompile(`^POST /api/([a-z0-9]+/status|health|ports/errors|flash/list|opc/list|monitor/history/samples|syslog/collectors|diag/traceroute/read)$|^GET /api/(checks|collector/status)$`)
	n := 0
	for _, r := range routes {
		op, _ := spec.Paths()[contract.OpenAPIPath(r.Path)].(map[string]any)
		o, _ := op[strings.ToLower(r.Method)].(map[string]any)
		if o == nil || o["x-writes-switch"] == true || !allow.MatchString(r.Method+" "+r.Path) {
			continue
		}
		var body any
		path := r.Path
		if r.Method == "POST" {
			body = labkit.M{"target": k.TargetJSON(), "host": k.Host, "ifIndex": 1, "index": 1}
		} else {
			path += "?host=" + url.QueryEscape(k.Host)
		}
		start := time.Now()
		rep := k.Do(r.Method, path, body)
		n++
		k.Sayf("  %d %s %s (%.1fs)", rep.Status, r.Method, r.Path, time.Since(start).Seconds())
		answers[r.Method+" "+r.Path] = rep.M
	}
	k.Check("asked the routes that only read", n > 0, fmt.Sprintf("%d routes", n))
}
