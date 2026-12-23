package reads

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// switch-logs.js readLogs: the Switch log and Failed sign-ins cards.

var (
	syslogT    = V + ".82.2"
	logT       = syslogT + ".8.1"
	restartsT  = syslogT + ".26.1"
	sevCounts  = syslogT + ".21.1"
	failedT    = V + ".79.86.1"
	tcpT       = "1.3.6.1.2.1.6.16.1"
	udpT       = V + ".42.3.1"
	snmpAuthKV = []KV{{"badCommunity", "1.3.6.1.2.1.11.4.0"}, {"badCommunityUse", "1.3.6.1.2.1.11.5.0"}, {"parseErrors", "1.3.6.1.2.1.11.6.0"},
		{"badSecurityLevel", "1.3.6.1.6.3.15.1.1.1.0"}, {"notInTime", "1.3.6.1.6.3.15.1.1.2.0"}, {"unknownUser", "1.3.6.1.6.3.15.1.1.3.0"},
		{"unknownEngine", "1.3.6.1.6.3.15.1.1.4.0"}, {"wrongDigest", "1.3.6.1.6.3.15.1.1.5.0"}, {"decryption", "1.3.6.1.6.3.15.1.1.6.0"}}
	logScalars = []KV{{"console", syslogT + ".2.0"}, {"flash", syslogT + ".3.0"}, {"buffer", syslogT + ".4.0"},
		{"fileIgnored", syslogT + ".11.0"}, {"fileLogged", syslogT + ".12.0"}, {"restarted", syslogT + ".27.0"},
		// Log Settings: logging as a whole (off leaves only the console), the syslog aggregator and its time, the flash
		// threshold (0 is off), the originator and the timestamp.
		{"logging", syslogT + ".1.0"}, {"aggregator", syslogT + ".14.0"}, {"aggregationSec", syslogT + ".15.0"}, {"flashThreshold", syslogT + ".29.0"},
		{"origin", syslogT + ".18.0"}, {"originText", syslogT + ".19.0"}, {"msec", syslogT + ".32.0"},
		{"showZone", syslogT + ".33.0"}, {"timeMode", syslogT + ".34.0"}}
	logOrigin   = map[int]string{1: "none", 2: "hostname", 3: "ipv4", 4: "ipv6", 5: "text"}
	logTimeMode = map[int]string{1: "local", 2: "utc"}
	severities  = []string{"emergency", "alert", "critical", "error", "warning", "notice", "info", "debug"}
	severity    = map[int]string{0: "emergency", 1: "alert", 2: "critical", 3: "error", 4: "warning", 5: "notice", 6: "info", 7: "debug", 8: "off"}
	logService  = map[int]string{0: "any", 1: "Telnet", 2: "HTTP", 3: "SSH", 4: "HTTPS", 5: "SNMP", 6: "SSH key", 7: "debug"}
	tcpState    = map[int]string{1: "closed", 2: "listening", 3: "opening", 4: "opening", 5: "open", 6: "closing", 7: "closing", 8: "closing", 9: "closing", 10: "closing", 11: "closing"}
	months      = map[string]time.Month{"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "May": 5, "Jun": 6, "Jul": 7, "Aug": 8, "Sep": 9, "Oct": 10, "Nov": 11, "Dec": 12}
	crlfRe      = regexp.MustCompile(`[\r\n]+`)
	logTimeRe   = regexp.MustCompile(`^(\d{1,2})-([A-Za-z]{3})-(\d{4}) (\d{1,2}):(\d{2}):(\d{2})`)
	nulToEndRe  = regexp.MustCompile(`\x00[\s\S]*$`)
)

func (r *R) readEntries(table string) L {
	rows := noErr(r.WalkColumns(table, seq(1, 12)))
	type e struct {
		index int
		m     M
	}
	var list []e
	for _, w := range rows {
		var msg strings.Builder
		for c := 6; c <= 12; c++ {
			msg.WriteString(Text(w.Cols[c]))
		}
		list = append(list, e{w.Index[0], M{"index": w.Index[0], "counter": Num(w.Cols[1]), "time": Text(w.Cols[2]), "app": Text(w.Cols[3]),
			"severity": Named(severity, w.Cols[4]), "mnemonic": Text(w.Cols[5]), "text": jsTrim(crlfRe.ReplaceAllString(msg.String(), " "))}})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].index < list[j].index })
	out := L{}
	for _, x := range list {
		out = append(out, x.m)
	}
	return out
}

func (r *R) readCounts() any {
	rows := noErr(r.WalkColumns(sevCounts, seq(2, 8)))
	if len(rows) == 0 {
		return nil
	}
	out := M{}
	for i, w := range severities {
		out[w] = Num(rows[0].Cols[i+2])
	}
	return out
}

func latin1Ints(b []int) string {
	r := make([]rune, len(b))
	for i, x := range b {
		r[i] = rune(x & 0xff)
	}
	return string(r)
}

func failedIndex(a []int) M {
	n := At(a, 1)
	if n < 0 {
		n = 0
	}
	user := String(intsToBytes(sliceInts(a, 2, 2+n)))
	t, ln := At(a, 2+n), At(a, 3+n)
	if ln < 0 {
		ln = 0
	}
	bytes := sliceInts(a, 4+n, 4+n+ln)
	address := ""
	if t == 1 && ln == 4 {
		address = joinInts(bytes, ".")
	} else if t == 2 && ln == 16 {
		address = ipv6Of(append(bytes, make([]int, 16-len(bytes))...))
	} else if ln > 0 {
		address = latin1Ints(bytes)
	}
	var service any
	if 4+n+ln < len(a) {
		service = Named(logService, a[4+n+ln])
	}
	return M{"user": user, "address": address, "service": service}
}

func logTime(t string) int64 {
	m := logTimeRe.FindStringSubmatch(jsTrim(t))
	if m == nil {
		return 0
	}
	mo, ok := months[m[2]]
	if !ok {
		return 0
	}
	n := func(s string) int { x, _ := strconv.Atoi(s); return x }
	return time.Date(n(m[3]), mo, n(m[1]), n(m[4]), n(m[5]), n(m[6]), 0, time.UTC).UnixMilli()
}

func (r *R) readFailedSignins() L {
	type f struct {
		at int64
		m  M
	}
	var list []f
	for _, w := range noErr(r.WalkColumns(failedT, []int{6, 7})) {
		m := failedIndex(w.Index)
		last := Text(w.Cols[6])
		m["attempts"], m["last"] = Num(w.Cols[7]), last
		list = append(list, f{logTime(last), m})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].at > list[j].at })
	out := L{}
	for _, x := range list {
		out = append(out, x.m)
	}
	return out
}

func appName(v any) string {
	s := Text(v)
	if !spacedHexRe.MatchString(s) {
		return s
	}
	return jsTrim(nulToEndRe.ReplaceAllString(latin1Ints(hexInts(s)), ""))
}

func (r *R) readConnections() M {
	tcp := L{}
	for _, w := range noErr(r.WalkColumns(tcpT, []int{7, 8})) {
		l := takeInet(w.Index)
		if l == nil || len(l.rest) == 0 {
			continue
		}
		rem := takeInet(l.rest[1:])
		if rem == nil {
			continue
		}
		tcp = append(tcp, M{"local": l.address, "localPort": l.rest[0], "remote": rem.address, "remotePort": idx(rem.rest, 0),
			"state": Named(tcpState, w.Cols[7]), "app": appName(w.Cols[8])})
	}
	udp := L{}
	for _, w := range noErr(r.WalkColumns(udpT, []int{5})) {
		l := takeInet(w.Index)
		if l == nil || len(l.rest) == 0 {
			continue
		}
		udp = append(udp, M{"local": l.address, "localPort": l.rest[0], "app": appName(w.Cols[5])})
	}
	return M{"tcp": tcp, "udp": udp}
}

func (r *R) readSnmpAuth() (any, error) {
	s, err := r.GetScalars(snmpAuthKV, 0)
	if err != nil {
		return nil, err
	}
	out := M{}
	any := false
	for _, kv := range snmpAuthKV {
		out[kv.Name] = Num(s[kv.Name])
		if out[kv.Name] != nil {
			any = true
		}
	}
	if !any {
		return nil, nil
	}
	return out, nil
}

// ReadLogs is readLogs.
func (r *R) ReadLogs() (any, error) {
	s, err := r.GetScalars(logScalars, 0)
	if err != nil {
		s = M{}
	}
	auth, err := r.readSnmpAuth()
	if err != nil {
		auth = nil
	}
	return M{
		"levels": M{"buffer": Named(severity, s["buffer"]), "flash": Named(severity, s["flash"]), "console": Named(severity, s["console"])},
		"file":   M{"logged": Num(s["fileLogged"]), "ignored": Num(s["fileIgnored"])},
		"settings": M{"logging": Truth(s["logging"]), "aggregator": Truth(s["aggregator"]), "aggregationSec": Num(s["aggregationSec"]), "flashThreshold": Num(s["flashThreshold"]),
			"origin": Named(logOrigin, s["origin"]), "originText": textOrNil(s["originText"]), "milliseconds": Truth(s["msec"]),
			"showZone": Truth(s["showZone"]), "timestamp": Named(logTimeMode, s["timeMode"])},
		"counts":        r.readCounts(),
		"entries":       r.readEntries(logT),
		"restarts":      M{"pending": Truth(s["restarted"]), "entries": r.readEntries(restartsT)},
		"failedSignins": r.readFailedSignins(),
		"snmpAuth":      auth,
		"connections":   r.readConnections(),
		// Remote Log Servers: every collector row the switch lists.
		"servers": r.ReadSyslogCollectors("")["collectors"],
		"sources": r.readSourceIfs("syslog"),
	}, nil
}
