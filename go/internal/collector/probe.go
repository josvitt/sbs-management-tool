package collector

import (
	"math"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/checks"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The probe: sysUpTime, which decides
// reachability, and four numbers, in one PDU.
const probeUptime = "1.3.6.1.2.1.1.3.0"

// poeUsedColumn is pethMainPseConsumptionPower: one row per PSE group, and a
// stack has a group for each unit (eight rows on a C1300 stack, the units not
// fitted reading 0). The GET reads group 1; pseTotal adds the others.
const poeUsedColumn = "1.3.6.1.2.1.105.1.3.1.1.4"

var probeFields = []struct{ Name, OID string }{
	{"cpu", "1.3.6.1.4.1.9.6.1.101.1.9.0"},
	{"poeW", poeUsedColumn + ".1"},
	{"configSaved", "1.3.6.1.4.1.9.6.1.101.1.13.0"},
	{"cpuPps", "1.3.6.1.4.1.9.6.1.101.203.2.0"},
}

// Probe is probeSwitch's answer.
type Probe struct {
	Reachable   bool
	Error       string
	Ms          int64
	Uptime      *float64
	Cpu, PoeW   *float64
	CpuPps      *float64
	ConfigSaved *bool
	Scalars     map[string]map[string]any
}

// JSON is the answer as the Node probe resolves it.
func (p *Probe) JSON() map[string]any {
	if p == nil {
		return nil
	}
	if !p.Reachable {
		return map[string]any{"reachable": false, "error": p.Error, "ms": p.Ms}
	}
	f := func(x *float64) any {
		if x == nil {
			return nil
		}
		return *x
	}
	out := map[string]any{"reachable": true, "ms": p.Ms, "uptime": f(p.Uptime), "cpu": f(p.Cpu), "poeW": f(p.PoeW), "cpuPps": f(p.CpuPps), "configSaved": nil}
	if p.ConfigSaved != nil {
		out["configSaved"] = *p.ConfigSaved
	}
	if p.Scalars != nil {
		out["scalars"] = p.Scalars
	}
	return out
}

// RunProbe is probeSwitch(target, plan). With a plan it reads only the
// numbers plan.Probe names, then the plan's scalars in a second GET; with no
// plan, all four numbers and no scalars. Never fails: a switch that does not
// answer is { reachable: false }. SessionError says the session could not be
// built (a credential problem; ms 0).
func RunProbe(db *mib.DB, target map[string]any, plan *checks.Plan) *Probe {
	var fields []struct{ Name, OID string }
	for _, f := range probeFields {
		if plan == nil || plan.Probe[f.Name] {
			fields = append(fields, f)
		}
	}
	started := time.Now()
	tg := map[string]any{}
	for k, v := range target {
		tg[k] = v
	}
	tg["timeout"], tg["retries"] = 2500.0, 1.0
	s, err := snmpx.Open(snmpx.TargetFrom(tg))
	if err != nil {
		return &Probe{Error: err.Error()}
	}
	defer s.Close()
	oids := []string{probeUptime}
	for _, f := range fields {
		oids = append(oids, f.OID)
	}
	vbs, err := s.Get(oids)
	ms := time.Since(started).Milliseconds()
	if err != nil {
		return &Probe{Error: err.Error(), Ms: ms}
	}
	num := func(i int) *float64 {
		if i >= len(vbs) || vbs[i].IsError() {
			return nil
		}
		n := reads.Number(rawValue(vbs[i]))
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return nil
		}
		return &n
	}
	up := num(0)
	if up == nil {
		return &Probe{Error: "no answer", Ms: ms}
	}
	p := &Probe{Reachable: true, Ms: ms, Uptime: up}
	for i, f := range fields {
		n := num(i + 1)
		switch f.Name {
		case "cpu":
			p.Cpu = n
		case "poeW":
			p.PoeW = n
			if n != nil {
				if total, ok := pseTotal(s); ok {
					p.PoeW = &total
				}
			}
		case "cpuPps":
			p.CpuPps = n
		case "configSaved":
			if n != nil {
				b := *n == 1
				p.ConfigSaved = &b
			}
		}
	}
	if plan == nil || len(plan.Scalars) == 0 {
		return p
	}
	rows, err := health.GetNames(s, db, plan.Scalars)
	if err != nil {
		return p
	}
	p.Scalars = map[string]map[string]any{}
	for _, r := range rows {
		if _, bad := r["error"]; bad {
			continue
		}
		name := ""
		for _, k := range []string{"column", "name", "oid"} {
			if v, ok := r[k].(string); ok && v != "" {
				name = v
				break
			}
		}
		name = strings.TrimSuffix(name, ".0")
		p.Scalars[name] = map[string]any{"value": r["value"], "display": r["display"], "oid": r["oid"]}
	}
	return p
}

// rawValue is a varbind's value as net-snmp gives it (Number() of a
// Counter64's bytes is what Node computes too).
func rawValue(vb snmpx.Varbind) any { return vb.Value }

// pseTotal is the power drawn on every PSE group, the whole stack's: one
// GETBULK of the column (GETNEXT on SNMPv1). Without it a stack's history
// counted unit 1 alone every 30 seconds, and both units only at the full
// read, so the PoE graph jumped between the two. ok is false when the walk
// failed or read nothing, and the group-1 number from the GET then stands.
func pseTotal(s *snmpx.Session) (float64, bool) {
	rows, _, err := snmpx.WalkRaw(s, poeUsedColumn, snmpx.WalkOpts{MaxRows: 8, MaxRepetitions: 9})
	if err != nil || len(rows) == 0 {
		return 0, false
	}
	total, seen := 0.0, false
	for _, vb := range rows {
		if vb.IsError() {
			continue
		}
		n := reads.Number(rawValue(vb))
		if math.IsNaN(n) || math.IsInf(n, 0) {
			continue
		}
		total += n
		seen = true
	}
	return total, seen
}
