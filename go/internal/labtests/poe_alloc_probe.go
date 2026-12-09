package labtests

import (
	"sort"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// poe-alloc-probe: prints, for every PoE port, the power columns of
// rlPethPsePortTable as the switch answers them (output power, power limit,
// operational limit, max allocation allowed, the power allocated by LLDP or
// CDP negotiation and the protocol that did it, static allocation, class
// limit), then checks that the app's port read carries the negotiated power
// and protocol for each PoE port. Read only.
func init() {
	register(Test{Name: "poe-alloc-probe", Run: runPoeAllocProbe, Minutes: 5,
		NotInAll: "a read-out of the PoE power allocation, not a test of the app"})
}

func runPoeAllocProbe(k *labkit.Kit, a Args) int {
	base := vendor + ".108.1.1"
	cols := []struct {
		n    string
		name string
	}{{"5", "output"}, {"6", "limit"}, {"9", "operLimit"}, {"12", "maxAlloc"}, {"17", "negotiated"},
		{"18", "negOwner"}, {"22", "static"}, {"24", "classLimit"}, {"25", "negotiation"}}
	rows := map[string]map[string]string{}
	for _, c := range cols {
		vbs, err := k.Walk(base + "." + c.n)
		k.Check("walk rlPethPsePortTable column "+c.n+" ("+c.name+")", err == nil, errText(err))
		for _, v := range vbs {
			port := strings.TrimPrefix(v.OID, base+"."+c.n+".")
			if rows[port] == nil {
				rows[port] = map[string]string{}
			}
			rows[port][c.name] = valueWords(v.Value)
		}
	}
	ports := make([]string, 0, len(rows))
	for p := range rows {
		ports = append(ports, p)
	}
	sort.Slice(ports, func(i, j int) bool { return portOrder(ports[i]) < portOrder(ports[j]) })
	for _, p := range ports {
		var parts []string
		for _, c := range cols {
			if v, ok := rows[p][c.name]; ok {
				parts = append(parts, c.name+"="+v)
			}
		}
		k.Sayf("  %s: %s", p, strings.Join(parts, " "))
	}

	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	d := k.Post("/api/ports/status", nil)
	if k.Check("read the port features", d.HTTPOK && d.J("poe").IsArr(), d.Error()) {
		all, missing := 0, 0
		for _, x := range d.J("poe").L() {
			all++
			keys := strings.Join(x.Keys(), ",")
			if !strings.Contains(keys, "negotiatedMw") || !strings.Contains(keys, "negotiatedBy") {
				missing++
			}
			if x.G("powerMw").N() > 0 || x.G("negotiatedMw").N() > 0 {
				k.Sayf("  app port %s: %s, drawing %s mW, class %s, negotiated %s mW by %s, oper limit %s mW",
					x.G("port").S(), x.G("detection").S(), x.G("powerMw").S(), x.G("powerClass").S(),
					x.G("negotiatedMw").S(), x.G("negotiatedBy").S(), x.G("operLimitMw").S())
			}
		}
		k.Check("every PoE port carries negotiatedMw and negotiatedBy", all > 0 && missing == 0,
			itoa(missing)+" of "+itoa(all)+" without them")
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}

// portOrder sorts "group.port" index strings by port number.
func portOrder(ix string) int {
	f := strings.Split(ix, ".")
	n := 0
	for _, ch := range f[len(f)-1] {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int(ch-'0')
	}
	return n
}
