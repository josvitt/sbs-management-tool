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

// ---- the switch's syslog collectors ----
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

var SyslogSeverityNames = []string{"emergency", "alert", "critical", "error", "warning", "notice", "info", "debug"}

var (
	dottedQuad = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)
	notHex     = regexp.MustCompile(`(?i)[^0-9a-f]`)
	rowTail    = regexp.MustCompile(`^(\d+)\.(\d+)$`)
)

// decodeInetAddress is four bytes as an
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

// syslogRows is the table's rows by index, in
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
				if b, isBytes := vb.Value.([]byte); isBytes && Number(row["addressType"]) == 16 {
					row["address"] = strings.TrimRight(utf8Text(b), "\x00") // a DNS name, even of four letters
				} else {
					row["address"] = decodeInetAddress(vb.Value)
				}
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
	if t.Name == SyslogTables[0].Name && len(rows) > 0 {
		keys := make([]string, len(rows))
		for i, row := range rows {
			keys[i] = String(row["index"])
		}
		for _, w := range orEmpty(r.GetRows(syslogTransport, []int{1}, keys)) {
			byIndex[w.Key]["protocol"] = NamedOrNil(syslogProtocols, orNone(w.Cols[1]))
		}
	}
	return rows
}

// syslogTransport is rlSyslogCollectorTransportEntry: a row beside each
// snmpSyslogCollectorTable row, column 1 the protocol.
const syslogTransport = V + ".82.2.35.1"

var syslogProtocols = map[int]string{1: "udp", 2: "tcp"}

// SetSyslogServer is Remote Log Servers' Edit: the protocol, port, facility,
// description and minimum severity of a server the switch has; only the keys
// given.
func (r *R) SetSyslogServer(index any, p M) (M, error) {
	ix := String(index)
	if !syslogIndexRe.MatchString(ix) {
		return nil, Fail("index must be a row number.")
	}
	t := SyslogTables[0]
	at := func(key string) string { return fmt.Sprintf("%s.%d.%s", t.Entry, t.Cols[key], ix) }
	vbs := []SetVBAlias{}
	n, has, err := numberIn(p, "port", 1, 65535, "The port")
	if err != nil {
		return nil, err
	}
	if has {
		vbs = append(vbs, G(at("udpPort"), n))
	}
	if set(p, "facility") {
		f := keyOfName(SyslogFacilities, p["facility"])
		if f == 0 {
			return nil, Fail("The facility must be local0 to local7.")
		}
		vbs = append(vbs, I(at("facility"), f))
	}
	if set(p, "severity") {
		sev := -1
		for i, name := range SyslogSeverityNames {
			if name == String(p["severity"]) {
				sev = i
			}
		}
		if sev < 0 {
			return nil, Fail("The minimum severity must be one of " + strings.Join(SyslogSeverityNames, ", ") + ".")
		}
		vbs = append(vbs, I(at("severity"), sev))
	}
	if set(p, "description") {
		d := jsTrim(String(p["description"]))
		if len(d) > 64 {
			return nil, Fail("The description is at most 64 characters.")
		}
		vbs = append(vbs, OCT(at("description"), d))
	}
	if set(p, "protocol") {
		v := keyOfName(syslogProtocols, p["protocol"])
		if v == 0 {
			return nil, Fail("The protocol must be udp or tcp.")
		}
		vbs = append(vbs, I(syslogTransport+".1."+ix, v))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.setEach(vbs); err != nil {
		return nil, err
	}
	return M{"index": ix, "set": p}, nil
}

func hasAddress(row M) bool {
	a, ok := row["address"]
	if !ok || a == nil {
		return false
	}
	s, isStr := a.(string)
	return !isStr || s != ""
}

// sameServer is whether a vendor-table row is the switch's own copy of a
// row already listed: the same address, and the same UDP port where the
// copy has one (rlsnmpSyslogCollectorTable keeps the address alone).
func sameServer(listed, copy M) bool {
	if String(listed["address"]) != String(copy["address"]) {
		return false
	}
	if _, has := copy["udpPort"]; has {
		if _, both := listed["udpPort"]; both && Number(listed["udpPort"]) != Number(copy["udpPort"]) {
			return false
		}
	}
	return true
}

// ReadSyslogCollectors is every collector table, one row per server, and
// whether ourAddress is in one of them. The switch keeps a server it has in
// snmpSyslogCollectorTable again in its vendor tables (address, and port in
// one); such a copy is not a server of its own, so it is folded into the row
// it copies, under "copies", and Delete takes it out with that row.
func (r *R) ReadSyslogCollectors(ourAddress string) M {
	collectors := L{}
	tablesSeen := L{}
	var listed []M
	var ours any
	for ti, t := range SyslogTables {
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
			if ti > 0 {
				if main := syslogMainOf(listed, row); main != nil {
					cp, _ := main["copies"].(L)
					main["copies"] = append(cp, M{"table": row["table"], "index": row["index"]})
					continue
				}
			}
			if ti == 0 {
				listed = append(listed, row)
			}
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

// syslogMainOf is the snmpSyslogCollectorTable row that row copies, nil
// when it copies none.
func syslogMainOf(listed []M, row M) M {
	for _, m := range listed {
		if sameServer(m, row) {
			return m
		}
	}
	return nil
}

// syslogTryTable is a collector row in one table,
// by the three row-creation forms in turn.
func (r *R) syslogTryTable(t SyslogTable, host, address string, port, severity int, portType int) (M, error) {
	var addr []byte
	for _, p := range strings.Split(address, ".") {
		n, _ := strconv.Atoi(p)
		addr = append(addr, byte(n))
	}
	return r.syslogTryRow(t, host, syslogRowSpec{addrType: 1, addr: addr, port: port, severity: severity, portType: portType, description: "sbs-management-tool"})
}

// syslogRowSpec is one collector row's columns: the address (type 1 IPv4,
// 16 a DNS name), port, severity, facility (0 leaves the switch's default)
// and description.
type syslogRowSpec struct {
	addrType, port, severity, portType, facility int
	addr                                         []byte
	description                                  string
}

// syslogTryRow is a collector row in one table, by the three row-creation
// forms in turn.
func (r *R) syslogTryRow(t SyslogTable, host string, c syslogRowSpec) (M, error) {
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
	columns := []snmpx.SetVB{}
	add := func(key string, vb snmpx.SetVB) {
		if _, ok := t.Cols[key]; ok {
			columns = append(columns, vb)
		}
	}
	add("addressType", I(at("addressType"), c.addrType))
	add("address", OCT(at("address"), c.addr))
	add("udpPort", snmpx.SetVB{OID: at("udpPort"), Type: c.portType, Value: int64(c.port)})
	add("severity", I(at("severity"), c.severity))
	if c.facility > 0 {
		add("facility", I(at("facility"), c.facility))
	}
	add("description", OCT(at("description"), c.description))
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

// AddSyslogCollector is the switch pointed at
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

// SyslogFacilities is SyslogFacility local0(16) to local7(23).
var SyslogFacilities = map[int]string{16: "local0", 17: "local1", 18: "local2", 19: "local3", 20: "local4", 21: "local5", 22: "local6", 23: "local7"}

var syslogHostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

// AddSyslogServer is Remote Log Servers' Add: any server, by IPv4 address
// or by name, with its UDP port (default 514), facility (default local7),
// description and minimum severity (default info). It goes in
// snmpSyslogCollectorTable, the one table with every column.
func (r *R) AddSyslogServer(p M) (M, error) {
	server := jsTrim(String(p["server"]))
	c := syslogRowSpec{port: 514, severity: 6, facility: 23, description: jsTrim(String(p["description"])), portType: 66}
	switch {
	case dottedQuad.MatchString(server):
		for _, part := range strings.Split(server, ".") {
			n, _ := strconv.Atoi(part)
			if n > 255 {
				return nil, Fail("The server must be an IPv4 address or a host name.")
			}
			c.addr = append(c.addr, byte(n))
		}
		c.addrType = 1
	case server != "" && len(server) <= 158 && syslogHostName.MatchString(server):
		c.addr, c.addrType = []byte(server), 16
	default:
		return nil, Fail("The server must be an IPv4 address or a host name.")
	}
	if p["port"] != nil && p["port"] != "" {
		n, ok := whole(p["port"])
		if !ok || n < 1 || n > 65535 {
			return nil, Fail("The UDP port must be 1 to 65535.")
		}
		c.port = int(n)
	}
	if p["facility"] != nil && p["facility"] != "" {
		if c.facility = keyOfName(SyslogFacilities, p["facility"]); c.facility == 0 {
			return nil, Fail("The facility must be local0 to local7.")
		}
	}
	if p["severity"] != nil && p["severity"] != "" {
		c.severity = -1
		for i, n := range SyslogSeverityNames {
			if n == String(p["severity"]) {
				c.severity = i
			}
		}
		if c.severity < 0 {
			return nil, Fail("The minimum severity must be one of " + strings.Join(SyslogSeverityNames, ", ") + ".")
		}
	}
	if len(c.description) > 64 {
		return nil, Fail("The description is at most 64 characters.")
	}
	if c.description == "" {
		c.description = server
	}
	t := SyslogTables[0]
	var created M
	var err error
	for _, pt := range []int{66, 2} {
		c.portType = pt
		if created, err = r.syslogTryRow(t, "", c); err == nil || !wrongType.MatchString(err.Error()) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	for _, row := range r.syslogRows(t) {
		if String(row["index"]) == String(created["index"]) {
			if row["address"] != server || Number(row["udpPort"]) != float64(c.port) {
				return nil, Fail("The switch made the row but it reads " + String(row["address"]) + ":" + String(row["udpPort"]) + ".")
			}
			out := M{"server": server, "port": c.port, "facility": SyslogFacilities[c.facility], "severity": SyslogSeverityNames[c.severity]}
			for k, v := range created {
				out[k] = v
			}
			if String(p["protocol"]) == "tcp" {
				if _, err := r.SetSyslogServer(created["index"], M{"protocol": "tcp"}); err != nil {
					_, _ = r.DeleteSyslogServer(nil, created["index"])
					return nil, Fail("The switch refused TCP for this server: " + err.Error())
				}
				out["protocol"] = "tcp"
			}
			return out, nil
		}
	}
	return nil, Fail("The switch took the new server but does not list it.")
}

var syslogIndexRe = regexp.MustCompile(`^\d{1,9}$`)

// DeleteSyslogServer is Remote Log Servers' Delete: the collector row in
// the named table (snmpSyslogCollectorTable when none) destroyed, then read
// again to prove it gone.
func (r *R) DeleteSyslogServer(table, index any) (M, error) {
	t := SyslogTables[0]
	if name := String(table); table != nil && name != "" {
		found := false
		for _, x := range SyslogTables {
			if x.Name == name {
				t, found = x, true
			}
		}
		if !found {
			return nil, Fail("table must be one of the switch's collector tables.")
		}
	}
	ix := String(index)
	if !syslogIndexRe.MatchString(ix) {
		return nil, Fail("index must be a row number.")
	}
	var target M
	for _, row := range r.syslogRows(t) {
		if String(row["index"]) == ix && hasAddress(row) {
			target = row
		}
	}
	if err := r.SetVarbinds(I(fmt.Sprintf("%s.%d.%s", t.Entry, t.Cols["rowStatus"], ix), RowDestroy)); err != nil {
		return nil, err
	}
	for _, row := range r.syslogRows(t) {
		if String(row["index"]) == ix && hasAddress(row) {
			return nil, Fail("The switch still lists that server.")
		}
	}
	out := M{"removed": ix, "table": t.Name}
	if target == nil || t.Name != SyslogTables[0].Name || syslogStillListed(r.syslogRows(t), target) {
		return out, nil
	}
	// The switch's own copies of that server in its vendor tables go with
	// it, so it does not stay listed (and sending) by its address alone.
	copies := L{}
	for _, vt := range SyslogTables[1:] {
		for _, row := range r.syslogRows(vt) {
			if !hasAddress(row) || !sameServer(target, row) {
				continue
			}
			// A copy the switch took out with the row is already gone; a
			// refusal here is read back below rather than reported.
			if err := r.SetVarbinds(I(fmt.Sprintf("%s.%d.%s", vt.Entry, vt.Cols["rowStatus"], String(row["index"])), RowDestroy)); err != nil {
				log.Printf("[syslog] Destroying the copy %s %s: %v", vt.Name, String(row["index"]), err)
			}
			copies = append(copies, M{"table": vt.Name, "index": row["index"]})
		}
		for _, row := range r.syslogRows(vt) {
			if hasAddress(row) && sameServer(target, row) {
				return nil, Fail("The switch still lists " + String(target["address"]) + " in " + vt.Name + ".")
			}
		}
	}
	if len(copies) > 0 {
		out["copies"] = copies
	}
	return out, nil
}

// syslogStillListed is whether rows (snmpSyslogCollectorTable) still hold
// another row for the same server as target: the copies are then that
// row's, and stay.
func syslogStillListed(rows []M, target M) bool {
	for _, row := range rows {
		if hasAddress(row) && String(row["address"]) == String(target["address"]) && Number(row["udpPort"]) == Number(target["udpPort"]) {
			return true
		}
	}
	return false
}
