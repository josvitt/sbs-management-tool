package health

import (
	"fmt"
	"log"
	"math"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Previous is the last full collection of a switch, kept to turn error
// counters into a rate and byte counters into each port's utilization.
type Previous struct {
	At         time.Time
	Interfaces []PrevIf
	Stp        []CountSample // topology change counts over the last reads (StpRecent)
}

// PrevIf is one interface's error and byte counters then (nil: not read).
type PrevIf struct {
	Index               string
	InErrors, OutErrors any
	InOctets, OutOctets any
}

// Opts are health.collect's options besides get and walk.
type Opts struct {
	Only      []string
	OnlyPorts []string
	Known     map[string]any
	Reuse     map[string]any
	Previous  *Previous
	// Stop, closed, ends the collection's reads (snmpx.Session.Stop).
	Stop <-chan struct{}
	// Background: the collector's own read, which gives way to a page's
	// read or a write on the same switch (snmpx.Session.Background).
	Background bool
}

// collector is one collection in progress.
type collector struct {
	c     *conn
	key   string                // the switch, host:port
	extra func() (*conn, error) // a second session for the second worker
	o     Opts

	mu     sync.Mutex
	h      map[string]any
	failed []any

	stpHist    []CountSample // the history StpRecent kept, for the next Previous
	carried    []string
	present    []string
	bridgeList []string
	bridgeSet  bool
	stackRead  []Row
	stackSet   bool
	ifMibTried bool
}

func (k *collector) set(key string, v any) {
	k.mu.Lock()
	k.h[key] = v
	k.mu.Unlock()
}

func (k *collector) fail(what, err string) {
	k.mu.Lock()
	k.failed = append(k.failed, map[string]any{"what": what, "error": err})
	k.mu.Unlock()
}

func (k *collector) rows(key string) []Row {
	k.mu.Lock()
	defer k.mu.Unlock()
	r, _ := k.h[key].([]Row)
	return r
}

func (k *collector) scalars() map[string]Cell {
	s, _ := k.h["scalars"].(map[string]Cell)
	return s
}

func wo(s spec) walkOpts { return walkOpts{MaxRows: s.MaxRows, MaxRepetitions: s.MaxRepetitions} }

// fetchTable is one table, by columns where they are named.
func (k *collector) fetchTable(c *conn, s spec) ([]Row, error) {
	if s.Raw {
		out := []Row{}
		if rows, err := c.walk([]string{s.OID}, wo(s)); err == nil {
			out = append(out, rows...)
		}
		return out, nil
	}
	if len(s.Columns) == 0 {
		rows, err := c.walk([]string{s.OID}, wo(s))
		if err != nil {
			return nil, err
		}
		return pivot(rows), nil
	}
	rows, err := c.walk(s.Columns, wo(s))
	if err != nil {
		return []Row{}, nil
	}
	return pivot(rows), nil
}

// fetchPorts is a per-port table's columns for these ports, by GET.
func (k *collector) fetchPorts(c *conn, s spec, ports []string) ([]Row, error) {
	if len(ports) == 0 || len(s.Columns) == 0 {
		return k.fetchTable(c, s)
	}
	var oids []string
	for _, col := range s.Columns {
		for _, p := range ports {
			oids = append(oids, col+"."+p)
		}
	}
	var results []Row
	for i := 0; i < len(oids); i += getBatch {
		if r, err := c.get(oids[i:min(len(oids), i+getBatch)]); err == nil {
			results = append(results, r...)
		}
	}
	rows := pivot(results)
	if len(rows) > 0 {
		return rows, nil
	}
	return k.fetchTable(c, s)
}

// resolveBridgePorts settles the bridge ports of the present interfaces.
func (k *collector) resolveBridgePorts(c *conn, present []string) ([]string, error) {
	s := tableSpec("bridgePorts")
	rows, err := k.fetchPorts(c, s, present)
	if err != nil {
		return nil, err
	}
	identity := len(rows) > 0
	for _, r := range rows {
		if jsString(valUndef(r, "dot1dBasePortIfIndex")) != indexOf(r) {
			identity = false
			break
		}
	}
	if !identity {
		if rows, err = k.fetchTable(c, s); err != nil {
			return nil, err
		}
	}
	k.set("bridgePorts", rows)
	exists := map[string]bool{}
	for _, p := range present {
		exists[p] = true
	}
	out := []string{}
	for _, r := range rows {
		if exists[jsString(valUndef(r, "dot1dBasePortIfIndex"))] {
			out = append(out, indexOf(r))
		}
	}
	return out, nil
}

// valUndef is val() for String(): "undefined" when not there.
func valUndef(row Row, col string) any {
	if v, ok := val(row, col); ok {
		return v
	}
	return "undefined"
}

// readTable is one table by the cheapest read that gives the same rows.
func (k *collector) readTable(c *conn, key string, s spec) ([]Row, error) {
	if s.Settings && k.o.Reuse != nil {
		if r, ok := k.o.Reuse[key].([]Row); ok {
			k.mu.Lock()
			k.carried = append(k.carried, key)
			k.mu.Unlock()
			return r, nil
		}
	}
	if s.PerPort == "ifIndex" && len(k.present) > 0 {
		return k.fetchPorts(c, s, k.present)
	}
	if s.PerPort == "bridgePort" && len(k.present) > 0 {
		if !k.bridgeSet {
			bl, err := k.resolveBridgePorts(c, k.present)
			if err != nil {
				return nil, err
			}
			k.bridgeList, k.bridgeSet = bl, true
		}
		if len(k.bridgeList) > 0 {
			return k.fetchPorts(c, s, k.bridgeList)
		}
	}
	return k.fetchTable(c, s)
}

// readTableSafely is readTable for the workers of readTables, which run on
// goroutines of their own: an answer the app cannot take fails that table,
// not the whole app.
func (k *collector) readTableSafely(c *conn, key string, s spec) (rows []Row, err error) {
	defer func() {
		if e := recover(); e != nil {
			log.Printf("[collector] Reading %s failed: %v\n%s", key, e, debug.Stack())
			rows, err = nil, fmt.Errorf("the switch's answer could not be read: %v", e)
		}
	}()
	rows, err = k.readTable(c, key, s)
	hideKeys(rows)
	return rows, err
}

// keyColumns are the keys shared with sign-in servers. A switch may answer
// them in clear text, and the page only says whether one is set.
var keyColumns = []string{"rlRadiusServerInetKey", "rlTacacsServerInetKey"}

// hideKeys puts "set" in place of each key, so none is kept, sent to the
// page or written to a report. An empty one, or all zeros, stays as it is.
func hideKeys(rows []Row) {
	for _, r := range rows {
		for _, col := range keyColumns {
			c, ok := r[col].(Cell)
			if ok && strings.Trim(jsString(c["value"]), "0 :.-") != "" && c["value"] != nil {
				r[col] = Cell{"value": "set"}
			}
		}
	}
}

// portsOf is the indexes of the interfaces that the per-port tables (VLAN
// port mode, bridge ports, 802.1X, LACP) have rows for: ports (type 6 below
// ifIndex 1000) and port channels (type 161). A VLAN interface, loopback,
// tunnel, stack-port or the Bluetooth interface (1800, type 6) has none, and
// asking for one gets only noSuchInstance. An interface of unknown type is
// kept.
func portsOf(rows []Row) []string {
	out := []string{}
	for _, r := range rows {
		i := indexOf(r)
		if i == "" {
			continue
		}
		if t := num(r, "rlifPresentType"); !math.IsNaN(t) {
			n, _ := strconv.Atoi(i)
			if !(t == 6 && n > 0 && n < 1000) && t != 161 {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}

func indexesOf(rows []Row) []string {
	out := []string{}
	for _, r := range rows {
		if i := indexOf(r); i != "" {
			out = append(out, i)
		}
	}
	return out
}

func ifMibColumn(oid string) string {
	for _, f := range ifMibFallback {
		if strings.HasPrefix(oid, f.OID+".") {
			return f.Col
		}
	}
	return ""
}

var (
	notPresentRe = regexp.MustCompile(`(?i)notPresent|\(6\)`)
	unitRe       = regexp.MustCompile(`(?i)^[a-z]+(\d+)/\d+/\d+$`)
)

// interfacesFromIfMib rebuilds the interface table from IF-MIB when
// rlifPresentTable came back empty.
func (k *collector) interfacesFromIfMib() {
	if len(k.rows("interfaces")) > 0 || k.ifMibTried {
		return
	}
	k.ifMibTried = true
	rebuilt := map[string]Row{}
	var order []string
	put := func(r Row) {
		if r == nil || truthy(r["error"]) {
			return
		}
		ix, hasIx := r["index"]
		oid, _ := r["oid"].(string)
		if !hasIx || oid == "" {
			return
		}
		column := ifMibColumn(oid)
		if column == "" {
			return
		}
		idx := jsString(ix)
		row, ok := rebuilt[idx]
		if !ok {
			row = Row{"index": idx}
			rebuilt[idx] = row
			order = append(order, idx)
		}
		if column == "rlifPresentName" && (r["value"] == "" || r["value"] == nil) {
			return
		}
		c := Cell{"value": r["value"]}
		if d, ok := r["display"]; ok && jsString(d) != jsString(r["value"]) {
			c["display"] = d
		}
		row[column] = c
	}
	list := make([]string, len(ifMibList))
	for i, c := range ifMibList {
		for _, f := range ifMibFallback {
			if f.Col == c {
				list[i] = f.OID
			}
		}
	}
	if rows, err := k.c.walk(list, walkOpts{MaxRows: 4000}); err == nil {
		for _, r := range rows {
			put(r)
		}
	}
	if len(rebuilt) == 0 {
		return
	}
	stackRows := k.rows("stack")
	if len(stackRows) == 0 {
		if r, err := k.fetchTable(k.c, tableSpec("stack")); err == nil {
			k.stackRead, k.stackSet = r, true
			stackRows = r
		} else {
			stackRows = nil
		}
	}
	fitted := map[string]bool{}
	for _, row := range stackRows {
		if u, ok := val(row, "rlPhdStackUnit"); ok {
			fitted[jsString(u)] = true
		} else {
			fitted[indexOf(row)] = true
		}
	}
	before := len(rebuilt)
	dropped := 0
	var kept []Row
	for _, idx := range order {
		row := rebuilt[idx]
		statusText := ""
		if st := cellOf(row, "rlifPresentOperStatus"); st != nil {
			statusText = cellText(st)
		}
		if notPresentRe.MatchString(statusText) {
			dropped++
			continue
		}
		named := cellOf(row, "rlifPresentName")
		if named == nil {
			named = cellOf(row, "rlifPresentDescr")
		}
		name := ""
		if named != nil {
			name = cellText(named)
		}
		if m := unitRe.FindStringSubmatch(name); m != nil && len(fitted) > 0 && !fitted[m[1]] {
			dropped++
			continue
		}
		kept = append(kept, row)
	}
	rows := kept
	if len(kept) == 0 {
		rows = []Row{}
		for _, idx := range order {
			rows = append(rows, rebuilt[idx])
		}
	}
	var oids []string
	for _, f := range ifMibFallback {
		in := false
		for _, l := range ifMibList {
			in = in || l == f.Col
		}
		if in {
			continue
		}
		for _, row := range rows {
			oids = append(oids, f.OID+"."+indexOf(row))
		}
	}
	for i := 0; i < len(oids); i += getBatch {
		if r, err := k.c.get(oids[i:min(len(oids), i+getBatch)]); err == nil {
			for _, x := range r {
				put(x)
			}
		}
	}
	for _, row := range rows {
		if cellOf(row, "rlifPresentName") == nil && cellOf(row, "rlifPresentDescr") != nil {
			row["rlifPresentName"] = row["rlifPresentDescr"]
		}
	}
	k.set("interfaces", rows)
	if dropped > 0 && len(kept) > 0 {
		k.h["interfacesDropped"] = dropped
		k.h["interfacesNote"] = itoa(dropped) + " of " + itoa(before) + " IF-MIB entries ignored: not physically " +
			"present, or on a stack unit that is not fitted"
	}
	k.h["interfacesFrom"] = "IF-MIB (rlifPresentTable was empty)"
}

// cellText is String(cell.display || cell.value).
func cellText(c Cell) string {
	if d, ok := c["display"]; ok && truthyJS(d) {
		return jsString(d)
	}
	return jsString(c["value"])
}

func truthyJS(v any) bool {
	switch x := v.(type) {
	case float64:
		return x != 0 && x == x
	case int:
		return x != 0
	case int64:
		return x != 0
	case uint64:
		return x != 0
	}
	return truthy(v)
}

func itoa(n int) string { return numStr(float64(n)) }

func newHealth() map[string]any {
	h := map[string]any{
		"collectedAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"scalars":     map[string]Cell{},
	}
	for _, k := range []string{"psus", "fans", "fanData", "sensors", "stack", "poe", "poePorts",
		"interfaces", "inventory", "vlans", "vlansCurrent", "cdp", "lldp", "lldpMed",
		"macTable", "arpTable", "bridgePorts", "stpPorts", "stpExtPorts",
		"mgmtSessions", "sshSessions", "telnetSessions", "dot1xHosts", "dot1xLocked",
		"mstpInstances", "mstpPorts", "pvstVlans", "pvstPorts", "pvstInconsistencies", "stpxInconsistencies"} {
		h[k] = []Row{}
	}
	h["stpPortsOmitted"], h["mstpPortsOmitted"], h["pvstPortsOmitted"] = 0, 0, 0
	return h
}

// putScalars stores a GET's answers as scalars.
func (k *collector) putScalars(res []Row) {
	sc := k.scalars()
	for _, r := range res {
		if truthy(r["error"]) {
			continue
		}
		name := r["column"]
		if !truthy(name) {
			name = r["name"]
		}
		sc[trimZero(jsString(name))] = Cell{"value": r["value"], "display": r["display"], "oid": r["oid"]}
	}
}

// modeDetail walks the spanning-tree detail of the mode in use.
func (k *collector) modeDetail(mode string) {
	walks, ok := modeWalks[mode]
	if !ok {
		return
	}
	for _, s := range walks {
		if rows, err := k.fetchTable(k.c, s); err != nil {
			k.fail(s.OID, err.Error())
		} else {
			k.h[s.Key] = rows
		}
	}
	if mode == "mstp" {
		if res, err := k.c.get(mstpScalars); err == nil {
			k.putScalars(res)
		}
	}
}

// collect is health.collect.
func (k *collector) collect() map[string]any {
	k.h = newHealth()
	if len(k.o.Only) > 0 {
		return k.partial()
	}
	for _, batch := range [][]string{systemOIDs, healthScalars, stpScalars, clockScalars} {
		res, err := k.c.get(batch)
		if err != nil {
			k.fail(strings.Join(batch, ","), err.Error())
			continue
		}
		sc := k.scalars()
		for _, r := range res {
			name := r["column"]
			if !truthy(name) {
				name = r["name"]
			}
			if !truthy(name) {
				name = r["oid"]
			}
			key := trimZero(jsString(name))
			if truthy(r["error"]) && optionalSystem[key] {
				continue
			}
			if truthy(r["error"]) {
				if !optionalScalars[key] {
					k.fail(key, jsString(r["error"]))
				}
			} else {
				sc[key] = Cell{"value": r["value"], "display": r["display"], "oid": r["oid"]}
			}
		}
	}

	if rows, err := k.fetchTable(k.c, tableSpec("interfaces")); err != nil {
		k.fail("rlifPresentTable", err.Error())
		k.h["interfaces"] = []Row{}
	} else {
		k.h["interfaces"] = rows
	}
	k.interfacesFromIfMib()
	if k.stackSet {
		k.h["stack"] = k.stackRead
	}
	k.present = portsOf(k.rows("interfaces"))
	if len(k.present) > 0 {
		if bl, err := k.resolveBridgePorts(k.c, k.present); err != nil {
			k.fail("dot1dBasePortTable", err.Error())
			k.bridgeList, k.bridgeSet = []string{}, true
		} else {
			k.bridgeList, k.bridgeSet = bl, true
		}
	}
	var jobs []spec
	for _, s := range tableWalks {
		if s.Key == "interfaces" || (s.Key == "bridgePorts" && k.bridgeSet) || (s.Key == "stack" && k.stackSet) {
			continue
		}
		jobs = append(jobs, s)
	}
	k.runJobs(jobs)

	mode := stpFamily(k.h)
	k.modeDetail(mode)
	k.h["stpMode"] = mode
	k.stackDetail()

	if mode == "pvst" || mode == "mstp" {
		target := "pvstPorts"
		if mode == "mstp" {
			target = "mstpPorts"
		}
		rows, stats := k.fetchPortInstances(mode)
		k.h[target] = rows
		k.h["stpPortFetch"] = stats
	}

	var prevErrors map[string]float64
	if p := k.o.Previous; p != nil {
		prevErrors = map[string]float64{}
		for _, r := range p.Interfaces {
			prevErrors[r.Index] = orZero(jsNumber(r.InErrors)) + orZero(jsNumber(r.OutErrors))
		}
		k.h["previousElapsedMs"] = float64(time.Since(p.At).Milliseconds())
		k.h["portUtilization"] = portUtilization(k.rows("interfaces"), p, time.Since(p.At))
	}

	decorateDiscovered(k.h)

	sc := k.scalars()
	stack := k.rows("stack")
	var stackProduct any
	if len(stack) > 0 {
		stackProduct = valOr(stack[0], "rlPhdStackProductID")
	}
	model := detectModel([]any{scValue(sc, "sysDescr"), stackProduct})
	if model != "" {
		k.h["model"] = model
		if m, ok := modelPoe()[model]; ok {
			k.h["modelPoe"] = map[string]any{"watts": m.Watts, "ports": m.Ports}
		} else {
			k.h["modelPoe"] = nil
		}
	} else {
		k.h["model"] = nil
		k.h["modelPoe"] = nil
	}
	hay := []any{scValue(sc, "sysDescr"), stackProduct, k.h["model"]}
	for _, r := range k.rows("inventory") {
		c := cellOf(r, "entPhysicalModelName")
		if c == nil {
			hay = append(hay, nil)
		} else if v, ok := c["value"]; ok {
			hay = append(hay, v)
		} else {
			hay = append(hay, c["display"])
		}
	}
	if p := detectProduct(hay); p != nil {
		features := p.Features
		if features == nil {
			features = map[string]any{}
		}
		k.h["product"] = map[string]any{"line": p.Line, "label": p.Label, "features": features, "detected": true}
	} else {
		k.h["product"] = map[string]any{"line": nil, "label": nil, "features": map[string]any{}, "detected": false}
	}

	dropSmallPse(k.h)

	trimmed := []Row{}
	for _, row := range k.rows("interfaces") {
		out := Row{"index": row["index"]}
		for _, c := range ifaceColumns {
			if x := cellOf(row, c); x != nil {
				out[c] = x
			}
		}
		trimmed = append(trimmed, out)
	}
	k.h["interfaces"] = trimmed

	if len(k.carried) > 0 {
		k.h["carried"] = k.carried
	}
	k.h["complete"] = true
	if n := scNum(k.h, "dot1dStpTopChanges"); finite(n) {
		var hist []CountSample
		if p := k.o.Previous; p != nil {
			hist = p.Stp
		}
		var changes float64
		var span time.Duration
		k.stpHist, changes, span = StpRecent(hist, time.Now(), n)
		noteStpChurn(k.h, changes, span)
	}
	now := time.Now()
	notePoeDenied(k.key, k.rows("poePorts"), now)
	k.h["poeDeniedRecent"] = poeDenied(k.key, now)
	alerts := buildAlerts(k.h, prevErrors)
	delete(k.h, "poeDeniedRecent")
	delete(k.h, "stpRecentChanges")
	delete(k.h, "stpRecentMs")
	k.h["alerts"] = alerts
	k.h["summary"] = summarise(k.h, alerts)
	k.h["failed"] = k.failedList()
	return k.h
}

func (k *collector) failedList() []any {
	if k.failed == nil {
		return []any{}
	}
	return k.failed
}

func orZero(f float64) float64 {
	if f != f {
		return 0
	}
	return f
}

func scValue(sc map[string]Cell, k string) any {
	if c, ok := sc[k]; ok && c != nil {
		return c["value"]
	}
	return nil
}

// runJobs reads the tables two at a time, the second on a session of its own.
func (k *collector) runJobs(jobs []spec) {
	var next int
	var nmu sync.Mutex
	take := func() (spec, bool) {
		nmu.Lock()
		defer nmu.Unlock()
		if next >= len(jobs) {
			return spec{}, false
		}
		next++
		return jobs[next-1], true
	}
	worker := func(c *conn) {
		for {
			s, ok := take()
			if !ok {
				return
			}
			rows, err := k.readTableSafely(c, s.Key, s)
			if err != nil {
				k.fail(s.OID, err.Error())
				rows = []Row{}
			}
			k.set(s.Key, rows)
		}
	}
	var second *conn
	if len(jobs) > 1 && k.extra != nil {
		if c, err := k.extra(); err == nil {
			second = c
			defer c.s.Close()
		}
	}
	if second == nil {
		worker(k.c)
		return
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); worker(k.c) }()
	go func() { defer wg.Done(); worker(second) }()
	wg.Wait()
}

// partial is a collection of only some tables (no scalars or findings).
func (k *collector) partial() map[string]any {
	only := k.o.Only
	portsOnly := len(k.o.OnlyPorts) > 0
	wanted := newSet()
	for _, key := range only {
		wanted.add(key)
	}
	if !portsOnly {
		for _, key := range only {
			for _, dep := range decorationDeps[key] {
				wanted.add(dep)
			}
		}
	}
	var catalogue []spec
	catalogue = append(catalogue, tableWalks...)
	catalogue = append(catalogue, modeWalks["mstp"]...)
	catalogue = append(catalogue, modeWalks["pvst"]...)
	var jobs []spec
	for _, s := range catalogue {
		if wanted.has[s.Key] {
			jobs = append(jobs, s)
		}
	}
	needsPorts := false
	for _, s := range jobs {
		needsPorts = needsPorts || s.PerPort != ""
	}
	known := k.o.Known
	if portsOnly {
		k.present = append([]string{}, k.o.OnlyPorts...)
		k.h["onlyPorts"] = append([]string{}, k.present...)
		for _, key := range only {
			for _, dep := range decorationDeps[key] {
				if !wanted.has[dep] && known != nil {
					if r, ok := known[dep].([]Row); ok {
						k.h[dep] = r
					}
				}
			}
		}
		if wanted.has["stpPorts"] && !wanted.has["stpExtPorts"] && known != nil {
			if r, ok := known["stpExtPorts"].([]Row); ok {
				k.h["stpExtPorts"] = r
			}
		}
	} else if needsPorts {
		if wanted.has["interfaces"] {
			if rows, err := k.fetchTable(k.c, tableSpec("interfaces")); err != nil {
				k.fail("rlifPresentTable", err.Error())
			} else {
				k.h["interfaces"] = rows
			}
			k.interfacesFromIfMib()
			k.present = portsOf(k.rows("interfaces"))
		} else if p := k.o.Previous; p != nil && len(p.Interfaces) > 0 {
			k.present = nil
			for _, r := range p.Interfaces {
				if r.Index != "" {
					k.present = append(k.present, r.Index)
				}
			}
		} else if rows, err := k.c.walk([]string{"rlifPresentName"}, walkOpts{MaxRows: 1000}); err == nil {
			k.present = indexesOf(rows)
		} else {
			k.present = []string{}
		}
	}
	bridgeRead := false
	if needsPorts && wanted.has["bridgePorts"] && len(k.present) > 0 {
		if bl, err := k.resolveBridgePorts(k.c, k.present); err == nil {
			k.bridgeList, k.bridgeSet, bridgeRead = bl, true, true
		}
	}
	for _, s := range jobs {
		if needsPorts && s.Key == "interfaces" {
			continue
		}
		if s.Key == "bridgePorts" && bridgeRead {
			continue
		}
		if s.Key == "stack" && k.stackSet {
			k.h["stack"] = k.stackRead
			continue
		}
		rows, err := k.readTableSafely(k.c, s.Key, s)
		if err != nil {
			k.fail(s.OID, err.Error())
			rows = []Row{}
		}
		k.h[s.Key] = rows
	}
	if wanted.has["interfaces"] {
		k.interfacesFromIfMib()
	}
	mode := stpFamily(k.h)
	k.modeDetail(mode)
	if wanted.has["scalars"] {
		if res, err := k.c.get(healthScalars); err == nil {
			k.putScalars(res)
		}
	}
	decorateDiscovered(k.h)
	if wanted.has["poe"] {
		dropSmallPse(k.h)
	}
	notePoeDenied(k.key, k.rows("poePorts"), time.Now())
	k.h["partial"] = true
	keys := []string{}
	for _, s := range jobs {
		keys = append(keys, s.Key)
	}
	if wanted.has["scalars"] {
		keys = append(keys, "scalars")
	}
	k.h["keys"] = keys
	k.h["failed"] = k.failedList()
	return k.h
}

// fetchPortInstances is the per-port spanning-tree state, by instance.
func (k *collector) fetchPortInstances(mode string) ([]Row, map[string]any) {
	pvst := mode == "pvst"
	cols, base := mstpPortColumns, mstpPortBase
	instRows := k.rows("mstpInstances")
	if pvst {
		cols, base = pvstPortColumns, pvstPortBase
		instRows = k.rows("pvstVlans")
	}
	var ids []string
	for _, r := range instRows {
		if id := indexOf(r); id != "" {
			ids = append(ids, id)
		}
	}
	ifs := k.rows("interfaces")
	present := map[string]bool{}
	for _, r := range ifs {
		present[indexOf(r)] = true
	}
	var ports []string
	for _, row := range k.rows("bridgePorts") {
		if c := cellOf(row, "dot1dBasePortIfIndex"); c != nil {
			ifx := jsString(c["value"])
			if ifx != "" && present[ifx] {
				ports = append(ports, indexOf(row))
			}
		}
	}
	portList := ports
	if len(portList) == 0 {
		src := ifs
		if len(src) == 0 {
			src = k.rows("bridgePorts")
		}
		if len(src) == 0 {
			src = k.rows("stpPorts")
		}
		for _, r := range src {
			portList = append(portList, indexOf(r))
		}
	}
	stats := map[string]any{"instances": len(ids), "ports": len(portList), "requested": 0, "truncated": false}
	if len(ids) == 0 || len(portList) == 0 {
		return []Row{}, stats
	}
	var pairs []string
	truncated := false
	for _, id := range ids {
		for _, p := range portList {
			if len(pairs) >= maxPortInstances {
				truncated = true
				break
			}
			pairs = append(pairs, id+"."+p)
		}
		if truncated {
			break
		}
	}
	stats["truncated"] = truncated
	var oids []string
	for _, suffix := range pairs {
		for _, c := range cols {
			oids = append(oids, base+"."+itoa(c)+"."+suffix)
		}
	}
	stats["requested"] = len(oids)
	var results []Row
	errs := 0
	for i := 0; i < len(oids); i += getBatch {
		r, err := k.c.get(oids[i:min(len(oids), i+getBatch)])
		if err != nil {
			errs++
			continue
		}
		results = append(results, r...)
	}
	if errs > 0 {
		stats["errors"] = errs
	}
	return pivot(results), stats
}

// portUtilization is Status and Statistics > Port Utilization: how much of
// each interface's speed it received and sent, as a percentage, averaged
// over the time since the previous full collection (the byte counters
// rlifPresentHCInOctets/HCOutOctets, or IF-MIB's ifHCIn/OutOctets, against
// rlifPresentHighSpeed in Mb/s), with the bits a second each way (rxBps,
// txBps) and the speed (Mb/s) the port history keeps. An interface that is
// down, has no speed,
// was not read both times, or whose counters went back (cleared, or the
// switch restarted) has no figure.
func portUtilization(rows []Row, p *Previous, since time.Duration) map[string]any {
	secs := since.Seconds()
	out := []any{}
	if secs <= 0 {
		return map[string]any{"seconds": 0, "ports": out}
	}
	before := map[string]PrevIf{}
	for _, x := range p.Interfaces {
		before[x.Index] = x
	}
	for _, r := range rows {
		b, ok := before[indexOf(r)]
		speed := jsNumber(valOr(r, "rlifPresentHighSpeed"))
		if !ok || !finite(speed) || speed <= 0 {
			continue
		}
		// bps is the bits a second moved; nil when it can't be told.
		bps := func(now, then any) any {
			n, t := jsNumber(now), jsNumber(then)
			if now == nil || then == nil || !finite(n) || !finite(t) || n < t {
				return nil
			}
			return math.Round((n - t) * 8 / secs)
		}
		pct := func(rate any) any {
			v, ok := rate.(float64)
			if !ok {
				return nil
			}
			return math.Round(math.Min(v/(speed*1e6)*100, 100)*100) / 100
		}
		rxBps := bps(valOr(r, "rlifPresentHCInOctets"), b.InOctets)
		txBps := bps(valOr(r, "rlifPresentHCOutOctets"), b.OutOctets)
		if rxBps == nil && txBps == nil {
			continue
		}
		out = append(out, map[string]any{"index": indexOf(r), "rx": pct(rxBps), "tx": pct(txBps),
			"rxBps": rxBps, "txBps": txBps, "speed": speed})
	}
	return map[string]any{"seconds": math.Round(secs), "ports": out}
}
