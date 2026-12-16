package labtests

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Every read the app makes of a switch, once each, through the app's own
// routes: each answers 200 with data and no error, and the switch's
// configuration reads as saved or unsaved just as before (a read changes
// nothing). Errors the answer carries inside it (a table the switch did
// not give) are listed, not failed: some features are absent on purpose.
//
// readSweepRoutes is every s.readRoute in internal/api (a unit test keeps
// the two lists the same), plus the other reads the pages make.
func init() {
	register(Test{Name: "read-sweep", Minutes: 20, Run: runReadSweep})
}

// readSweepRoutes are the app's read routes, with the body each is read with.
var readSweepRoutes = []struct {
	Path string
	Body labkit.M
}{
	{"/api/access/status", nil},
	{"/api/admin-extras/status", nil},
	{"/api/admin/status", nil},
	{"/api/advsec/ca-certificates", nil},
	{"/api/advsec/status", nil},
	{"/api/asv/status", nil},
	{"/api/cdp/local", labkit.M{"ifIndex": 4}},
	{"/api/cdp/status", nil},
	{"/api/dhcp-server/status", nil},
	{"/api/dhcp/status", nil},
	{"/api/diag/traceroute/read", nil},
	{"/api/fhs/active", labkit.M{"ifIndex": 4, "vlan": 1}},
	{"/api/fhs/status", nil},
	{"/api/flash/list", nil},
	{"/api/ip-routing/status", nil},
	{"/api/ipv6-config/status", nil},
	{"/api/ipv6/status", nil},
	{"/api/lldp/local", labkit.M{"ifIndex": 4}},
	{"/api/lldp/overloading", nil},
	{"/api/lldp/overloading/port", labkit.M{"ifIndex": 4}},
	{"/api/lldp/statistics", nil},
	{"/api/lldp/status", nil},
	{"/api/logs/status", nil},
	{"/api/mac-tables/status", nil},
	{"/api/maint/status", nil},
	{"/api/mcast-groups/status", nil},
	{"/api/monitor/history/samples", labkit.M{"index": 1}},
	{"/api/monitor/status", nil},
	{"/api/multicast/status", nil},
	{"/api/neighbours/status", nil},
	{"/api/opc/list", nil},
	{"/api/phonepower/status", nil},
	{"/api/ports/errors", labkit.M{"ifIndex": 4}},
	{"/api/ports/status", nil},
	{"/api/ports/udld/neighbours", nil},
	{"/api/qos/status", nil},
	{"/api/security/status", nil},
	{"/api/smartport/status", nil},
	{"/api/snmp/engine", nil},
	{"/api/snmp/filters", nil},
	{"/api/stats/status", nil},
	{"/api/stp/pvst-ports", labkit.M{"vlan": 1}},
	{"/api/stp/status", nil},
	{"/api/system/status", nil},
	{"/api/vlan-extras/status", nil},
	{"/api/vlan-more/status", nil},
	{"/api/watch/status", nil},
}

// readSweepOther are the reads that are not s.readRoute: SNMP settings
// lists, the raw get and walk the pages use, the health
// check and the reachability ping.
var readSweepOther = []struct {
	Path string
	Body labkit.M
}{
	{"/api/snmp-config/access", nil},
	{"/api/snmp-config/recipients", labkit.M{"all": true}},
	{"/api/snmp-config/communities", nil},
	{"/api/snmp-config/groups", nil},
	{"/api/snmp-config/users", nil},
	{"/api/snmp-config/views", nil},
	{"/api/snmp-config/target-check", nil},
	{"/api/health", nil},
	{"/api/ping", nil},
	{"/api/snmp/get", labkit.M{"oids": []string{"1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.5.0"}}},
	{"/api/snmp/walk", labkit.M{"oid": "1.3.6.1.2.1.1"}},
}

// readSweepOptional are reads whose answer may say "not here": a
// traceroute that was never started, a history row that is not there.
// (opc/status, a capture's counters, is read in route-gaps with a capture.)
var readSweepOptional = map[string]bool{"/api/diag/traceroute/read": true, "/api/monitor/history/samples": true}

func runReadSweep(k *labkit.Kit, a Args) int {
	saved := vendor + ".1.13.0"
	spec := labkit.Spec{Objects: []string{saved}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	k.Sayf("  configuration saved before: %s (1 saved, 2 unsaved)", labkit.JSON(before[saved].Value))
	var inner []string
	all := append(append([]struct {
		Path string
		Body labkit.M
	}{}, readSweepRoutes...), readSweepOther...)
	for _, r := range all {
		t0 := time.Now()
		rep := k.Post(r.Path, r.Body)
		took := time.Since(t0).Round(10 * time.Millisecond)
		if readSweepOptional[r.Path] && !rep.HTTPOK {
			k.Sayf("  %s: %s in %s (%s; none to read here)", r.Path, httpText(rep), took, rep.Error())
			continue
		}
		okv, has := rep.M["ok"]
		good := rep.HTTPOK && rep.Error() == "" && len(rep.M) > 0 && (!has || okv != false)
		// The SNMP settings lists hold the switch's communities: their
		// bodies are never written out, only whether they answered.
		shown := rep.Error()
		if shown == "" && !strings.HasPrefix(r.Path, "/api/snmp-config/") {
			shown = trunc(detail(rep), 300)
		}
		k.Check(r.Path+" answers with data", good, fmt.Sprintf("%s in %s: %s", httpText(rep), took, shown))
		found := innerErrors("", map[string]any(rep.M))
		if strings.HasPrefix(r.Path, "/api/snmp-config/") {
			for i := range found {
				found[i], _, _ = strings.Cut(found[i], ":")
			}
		}
		for _, e := range found {
			inner = append(inner, r.Path+" "+e)
		}
		k.Sayf("  %s: %s in %s, %d keys, %d inner errors", r.Path, httpText(rep), took, len(rep.M), len(found))
	}
	if len(inner) > 0 {
		sort.Strings(inner)
		k.Say("Errors inside answers (a table or object the switch did not give):")
		for _, e := range inner {
			k.Say("  " + trunc(e, 300))
		}
	}
	after, _ := k.Snapshot(spec)
	return finishRestored(k, labkit.Differences(before, after))
}

func httpText(r labkit.Reply) string {
	if r.Status == 0 {
		return "no answer"
	}
	return fmt.Sprintf("HTTP %d", r.Status)
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// innerErrors are the error texts an answer holds below its top level:
// any key named error, errors, readError or unreadable that is not empty
// and not a number.
func innerErrors(path string, v any) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for key := range x {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			val := x[key]
			p := key
			if path != "" {
				p = path + "." + key
			}
			lk := strings.ToLower(key)
			if path != "" && (lk == "error" || lk == "errors" || lk == "readerror" || lk == "unreadable") && !emptyJSON(val) {
				out = append(out, p+": "+labkit.JSON(val))
				continue
			}
			out = append(out, innerErrors(p, val)...)
		}
	case []any:
		for i, e := range x {
			out = append(out, innerErrors(fmt.Sprintf("%s[%d]", path, i), e)...)
		}
	}
	return out
}

func emptyJSON(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return true // a count of errors (0 or more) is a counter, not a failed read
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}
