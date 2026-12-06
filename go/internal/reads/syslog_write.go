package reads

import (
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- syslog-config.js: the switch's syslog collectors ----
//
// The firmware carries three collector tables, and which one a build takes
// writes in varies, so all three are read and a write tries each in turn.

const syslogGlobalEnable = "1.3.6.1.4.1.9.6.1.101.82.2.1.0"

// SyslogTable is one of syslog-config.js TABLES.
type SyslogTable struct {
	Name, Entry, NextIndex string
	Cols                   map[string]int
	order                  []string // the columns in syslog-config.js's order
}

// SyslogTables is syslog-config.js TABLES, most standard first.
var SyslogTables = []SyslogTable{
	{Name: "snmpSyslogCollectorTable", Entry: "1.3.6.1.4.1.9.6.1.101.82.1.2.4.1", NextIndex: "1.3.6.1.4.1.9.6.1.101.82.1.2.3.0",
		Cols:  map[string]int{"description": 2, "addressType": 3, "address": 4, "udpPort": 5, "facility": 6, "severity": 7, "rowStatus": 9},
		order: []string{"description", "addressType", "address", "udpPort", "facility", "severity", "rowStatus"}},
	{Name: "rlsnmpSyslogCollectorTable", Entry: "1.3.6.1.4.1.9.6.1.101.82.2.22.1",
		Cols: map[string]int{"addressType": 2, "address": 3, "rowStatus": 4}, order: []string{"addressType", "address", "rowStatus"}},
	{Name: "rlRegisteredLogsSyslogCollectorTable", Entry: "1.3.6.1.4.1.9.6.1.101.82.2.30.1",
		Cols: map[string]int{"addressType": 2, "address": 3, "udpPort": 4, "rowStatus": 5}, order: []string{"addressType", "address", "udpPort", "rowStatus"}},
}

// SyslogSeverityNames is syslog-config.js SEVERITY_NAMES.
var SyslogSeverityNames = []string{"emergency", "alert", "critical", "error", "warning", "notice", "info", "debug"}

var (
	dottedQuad = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)
	notHex     = regexp.MustCompile(`(?i)[^0-9a-f]`)
	rowTail    = regexp.MustCompile(`^(\d+)\.(\d+)$`)
)

// decodeInetAddress is syslog-config.js decodeInetAddress: four bytes as an
// IPv4 address, other bytes as text, and the shapes a formatter may give.
func decodeInetAddress(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		if len(x) == 4 {
			return fmt.Sprintf("%d.%d.%d.%d", x[0], x[1], x[2], x[3])
		}
		return strings.TrimRight(utf8Text(x), "\x00")
	}
	s := String(v)
	if dottedQuad.MatchString(s) {
		return s
	}
	if hex := notHex.ReplaceAllString(s, ""); len(hex) == 8 {
		parts := make([]string, 4)
		for i := 0; i < 4; i++ {
			n, _ := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
			parts[i] = strconv.FormatUint(n, 10)
		}
		return strings.Join(parts, ".")
	}
	return s
}

// utf8Text is Buffer.toString('utf8').
func utf8Text(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// syslogRows is syslog-config.js walkTable: the table's rows by index, in
// the order they first appear.
func (r *R) syslogRows(t SyslogTable) []M {
	rows := []M{}
	byIndex := map[string]M{}
	for _, vb := range r.WalkRawAll(t.Entry) {
		if vb.IsErr() || !strings.HasPrefix(vb.OID, t.Entry+".") {
			continue
		}
		m := rowTail.FindStringSubmatch(vb.OID[len(t.Entry)+1:])
		if m == nil {
			continue
		}
		col, _ := strconv.Atoi(m[1])
		index := m[2]
		row := byIndex[index]
		if row == nil {
			row = M{"index": index, "table": t.Name}
			byIndex[index] = row
			rows = append(rows, row)
		}
		for _, key := range t.order {
			if t.Cols[key] != col {
				continue
			}
			switch key {
			case "address":
				row["address"] = decodeInetAddress(vb.Value)
			case "description":
				if b, ok := vb.Value.([]byte); ok {
					row["description"] = utf8Text(b)
				} else {
					row["description"] = String(vb.Value)
				}
			case "severity":
				n := Number(vb.Value)
				row["severity"] = n
				if i := int(n); float64(i) == n && i >= 0 && i < len(SyslogSeverityNames) {
					row["severityName"] = SyslogSeverityNames[i]
				} else {
					row["severityName"] = String(n)
				}
			default:
				row[key] = Number(vb.Value)
			}
		}
	}
	return rows
}

func hasAddress(row M) bool {
	a, ok := row["address"]
	if !ok || a == nil {
		return false
	}
	s, isStr := a.(string)
	return !isStr || s != ""
}

// ReadSyslogCollectors is syslog-config.js readCollectors: every collector
// table, and whether ourAddress is in one of them.
func (r *R) ReadSyslogCollectors(ourAddress string) M {
	collectors := L{}
	tablesSeen := L{}
	var ours any
	for _, t := range SyslogTables {
		rows := []M{}
		for _, row := range r.syslogRows(t) {
			if hasAddress(row) {
				rows = append(rows, row)
			}
		}
		if len(rows) > 0 {
			tablesSeen = append(tablesSeen, fmt.Sprintf("%s (%d)", t.Name, len(rows)))
		}
		for _, row := range rows {
			collectors = append(collectors, row)
			if ours == nil && ourAddress != "" && row["address"] == ourAddress {
				ours = row
			}
		}
	}
	var global any
	if vb := r.GetOne(syslogGlobalEnable); vb != nil {
		global = Number(vb.Value) == 1
	}
	return M{"collectors": collectors, "tablesSeen": tablesSeen, "configured": ours != nil, "matching": ours, "globalEnabled": global}
}

// syslogTryTable is syslog-config.js tryTable: a collector row in one table,
// by the three row-creation forms in turn.
func (r *R) syslogTryTable(t SyslogTable, host, address string, port, severity int, portType int) (M, error) {
	existing := r.syslogRows(t)
	index := 0
	if t.NextIndex != "" {
		if vb := r.GetOne(t.NextIndex); vb != nil {
			if n := Number(vb.Value); n >= 1 {
				index = int(n)
			}
		}
	}
	if index == 0 {
		used := map[string]bool{}
		for _, row := range existing {
			used[String(row["index"])] = true
		}
		for i := 1; i <= 8; i++ {
			if !used[strconv.Itoa(i)] {
				index = i
				break
			}
		}
	}
	if index == 0 {
		return nil, Fail("all eight collector slots are in use")
	}
	at := func(key string) string { return fmt.Sprintf("%s.%d.%d", t.Entry, t.Cols[key], index) }
	var addr []byte
	for _, p := range strings.Split(address, ".") {
		n, _ := strconv.Atoi(p)
		addr = append(addr, byte(n))
	}
	columns := []snmpx.SetVB{}
	add := func(key string, vb snmpx.SetVB) {
		if _, ok := t.Cols[key]; ok {
			columns = append(columns, vb)
		}
	}
	add("addressType", I(at("addressType"), 1))
	add("address", OCT(at("address"), addr))
	add("udpPort", snmpx.SetVB{OID: at("udpPort"), Type: portType, Value: int64(port)})
	add("severity", I(at("severity"), severity))
	add("description", OCT(at("description"), "sbs-management-tool"))
	rs := func(v int) snmpx.SetVB { return I(at("rowStatus"), v) }

	attempts := []struct {
		name string
		run  func() error
	}{
		{"single-PDU createAndGo", func() error { return r.SetVarbinds(append(append([]snmpx.SetVB{}, columns...), rs(RowCreateAndGo))...) }},
		{"createAndGo then populate", func() error {
			if err := r.SetVarbinds(rs(RowCreateAndGo)); err != nil {
				return err
			}
			return r.SetVarbinds(columns...)
		}},
		{"createAndWait then activate", func() error {
			if err := r.SetVarbinds(rs(RowCreateAndWait)); err != nil {
				return err
			}
			if err := r.SetVarbinds(columns...); err != nil {
				return err
			}
			return r.SetVarbinds(rs(RowActive))
		}},
	}
	tried := []string{}
	for _, a := range attempts {
		if err := a.run(); err != nil {
			tried = append(tried, a.name+": "+err.Error())
			log.Printf("[syslog] Row creation attempt refused: %s %s %s: %s", host, t.Name, a.name, err.Error())
			continue
		}
		log.Printf("[syslog] Collector row created: %s %s index %d, %s", host, t.Name, index, a.name)
		return M{"index": index, "method": a.name, "table": t.Name}, nil
	}
	return nil, Fail(strings.Join(tried, "; "))
}

var wrongType = regexp.MustCompile(`(?i)WrongType`)

// AddSyslogCollector is syslog-config.js addCollector: the switch pointed at
// address:port, trying each collector table in turn, and logging turned on
// when it is off.
func (r *R) AddSyslogCollector(host, address string, port int, severity any) (M, error) {
	if port <= 0 {
		port = 514
	}
	sev := 6
	if severity != nil {
		sev = int(Number(severity))
	}
	if address == "" {
		return nil, Fail("No local address to give the switch.")
	}
	var created M
	failures := []string{}
	for _, t := range SyslogTables {
		var tableErr error
		// Unsigned32 is what the MIBs give the port column; a build that
		// disagrees says WrongType, and INTEGER is the only other reading.
		for _, portType := range []int{66, 2} {
			m, err := r.syslogTryTable(t, host, address, port, sev, portType)
			if err == nil {
				created = m
				break
			}
			tableErr = err
			if !wrongType.MatchString(err.Error()) {
				break
			}
			log.Printf("[syslog] Retrying with INTEGER for the port column: %s %s", host, t.Name)
		}
		if created != nil {
			break
		}
		msg := "<nil>"
		if tableErr != nil {
			msg = tableErr.Error()
		}
		failures = append(failures, t.Name+" — "+msg)
	}
	if created == nil {
		lines := make([]string, len(failures))
		for i, f := range failures {
			lines[i] = "  • " + f
		}
		portText := ""
		if port != 514 {
			portText = " port " + strconv.Itoa(port)
		}
		return nil, Fail("No collector table accepted the new entry. What each returned:\n" + strings.Join(lines, "\n") +
			"\nThe same thing can be done from the CLI with \"logging host " + address + portText + "\".")
	}
	var enabledNow any
	if vb := r.GetOne(syslogGlobalEnable); vb != nil && Number(vb.Value) != 1 {
		if r.SetVarbinds(I(syslogGlobalEnable, 1)) == nil {
			enabledNow = true
			log.Printf("[syslog] Enabled global logging on the switch: %s", host)
		}
	}
	var sevName any
	if sev >= 0 && sev < len(SyslogSeverityNames) {
		sevName = SyslogSeverityNames[sev]
	}
	out := M{"address": address, "port": port, "severity": sev, "severityName": sevName, "enabledNow": enabledNow}
	for k, v := range created {
		out[k] = v
	}
	return out, nil
}
