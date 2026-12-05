package snmpx

import (
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
)

// Described is a varbind as the UI takes it (snmp-core.js describeVarbind):
// oid, type, value, display, and decoded, name, column, index, description,
// units when there are any.
type Described = map[string]any

// groupDigits puts commas between thousands: "1234567" -> "1,234,567".
func groupDigits(s string) string {
	neg := strings.HasPrefix(s, "-")
	d := strings.TrimPrefix(s, "-")
	if len(d) <= 3 {
		return s
	}
	var b strings.Builder
	for i, c := range d {
		if i > 0 && (len(d)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// FormatTimeTicks spells out hundredths of a second: "27d 16h 29m 40s".
func FormatTimeTicks(n uint64) string {
	total := n / 100
	hund := n % 100
	d, h, m, s := total/86400, (total%86400)/3600, (total%3600)/60, total%60
	var parts []string
	if d > 0 {
		parts = append(parts, fmt.Sprintf("%dd", d))
	}
	if d > 0 || h > 0 {
		parts = append(parts, fmt.Sprintf("%dh", h))
	}
	if d > 0 || h > 0 || m > 0 {
		parts = append(parts, fmt.Sprintf("%dm", m))
	}
	last := fmt.Sprintf("%d", s)
	if hund > 0 {
		last += fmt.Sprintf(".%02d", hund)
	}
	parts = append(parts, last+"s")
	return strings.Join(parts, " ")
}

// oneDecimal is JavaScript's (v / unit).toFixed(1 or 0) for a whole v.
func oneDecimal(v, unit uint64) string {
	if v%unit == 0 {
		return strconv.FormatUint(v/unit, 10)
	}
	tenths := (v*10 + unit/2) / unit
	return fmt.Sprintf("%d.%d", tenths/10, tenths%10)
}

func formatBitsPerSecond(v uint64) string {
	switch {
	case v == 0:
		return ""
	case v == 4294967295:
		return "unknown (use HighSpeed)"
	case v >= 1e9:
		return oneDecimal(v, 1e9) + " Gbps"
	case v >= 1e6:
		return oneDecimal(v, 1e6) + " Mbps"
	case v >= 1e3:
		return oneDecimal(v, 1e3) + " kbps"
	}
	return strconv.FormatUint(v, 10) + " bps"
}

var macSyntax = regexp.MustCompile(`(?i)PhysAddress|MacAddress`)
var printable = regexp.MustCompile("^[\x20-\x7e\r\n\t]*$")
var notText = regexp.MustCompile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f�]")

func octetEncoding(e *mib.Entry) string {
	if e != nil && e.Type != nil && e.Type.Encoding != "" {
		return e.Type.Encoding
	}
	if e != nil && macSyntax.MatchString(e.Syntax) {
		return "mac"
	}
	return "octets"
}

func spacedHex(b []byte) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = fmt.Sprintf("%02x", c)
	}
	return strings.Join(parts, " ")
}

func asHex(b []byte, decoded string, hasDecoded bool) map[string]any {
	if len(b) == 0 {
		return map[string]any{"value": "", "display": "(empty)"}
	}
	h := spacedHex(b)
	out := map[string]any{"value": h, "display": h + "  (hex)"}
	if hasDecoded && decoded != "" {
		out["decoded"] = decoded
	}
	return out
}

func ipv6Text(b []byte) string {
	g := make([]string, 8)
	for i := 0; i < 8; i++ {
		g[i] = strconv.FormatUint(uint64(b[2*i])<<8|uint64(b[2*i+1]), 16)
	}
	best, bestLen := -1, 1
	for i := 0; i < 8; i++ {
		j := i
		for j < 8 && g[j] == "0" {
			j++
		}
		if j-i > bestLen {
			best, bestLen = i, j-i
		}
	}
	if best < 0 {
		return strings.Join(g, ":")
	}
	return strings.Join(g[:best], ":") + "::" + strings.Join(g[best+bestLen:], ":")
}

func addressText(b []byte, enc string) string {
	if len(b) == 4 && enc != "ipv6" {
		return fmt.Sprintf("%d.%d.%d.%d", b[0], b[1], b[2], b[3])
	}
	if len(b) == 16 && enc != "ipv4" {
		return ipv6Text(b)
	}
	return ""
}

func bitRanges(b []byte) string {
	var on []int
	for i := 0; i < len(b)*8; i++ {
		if b[i>>3]&(0x80>>(i&7)) != 0 {
			on = append(on, i+1)
		}
	}
	var out []string
	for i := 0; i < len(on); i++ {
		j := i
		for j+1 < len(on) && on[j+1] == on[j]+1 {
			j++
		}
		if j > i {
			out = append(out, fmt.Sprintf("%d-%d", on[i], on[j]))
		} else {
			out = append(out, strconv.Itoa(on[i]))
		}
		i = j
	}
	return strings.Join(out, ", ")
}

func dateAndTimeText(b []byte) (string, bool) {
	if len(b) != 8 && len(b) != 11 {
		return "", false
	}
	s := fmt.Sprintf("%d-%02d-%02d %02d:%02d:%02d", int(b[0])<<8|int(b[1]), b[2], b[3], b[4], b[5], b[6])
	if b[7] != 0 {
		s += fmt.Sprintf(".%d", b[7])
	}
	if len(b) == 11 {
		s += fmt.Sprintf(" %c%02d:%02d", b[8], b[9], b[10])
	}
	return s, true
}

// JSUTF8 decodes bytes as Node's Buffer.toString('utf8') does, with U+FFFD
// for each bad sequence.
func JSUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		sb.WriteRune(r)
		b = b[n:]
	}
	return sb.String()
}

func formatOctets(b []byte, e *mib.Entry) map[string]any {
	enc := octetEncoding(e)
	switch enc {
	case "mac":
		parts := make([]string, len(b))
		for i, c := range b {
			parts[i] = fmt.Sprintf("%02X", c)
		}
		s := strings.Join(parts, ":")
		return map[string]any{"value": s, "display": s}
	case "ipv4", "ipv6", "inet":
		if a := addressText(b, enc); a != "" {
			return asHex(b, a, true)
		}
		return formatOctets(b, &mib.Entry{Type: &mib.Type{Encoding: "octets"}})
	case "portlist":
		p := bitRanges(b)
		if p == "" {
			return asHex(b, "no ports", true)
		}
		return asHex(b, "ports "+p, true)
	case "bits":
		var names []string
		for i := 0; i < len(b)*8; i++ {
			if b[i>>3]&(0x80>>(i&7)) != 0 {
				if n, ok := e.Enum[strconv.Itoa(i)]; ok && n != "" {
					names = append(names, n)
				} else {
					names = append(names, "bit "+strconv.Itoa(i))
				}
			}
		}
		if len(names) == 0 {
			return asHex(b, "none", true)
		}
		return asHex(b, strings.Join(names, ", "), true)
	case "datetime":
		d, ok := dateAndTimeText(b)
		return asHex(b, d, ok)
	case "hex":
		return asHex(b, "", false)
	}
	full := JSUTF8(b)
	trimmed := strings.TrimRight(full, "\x00")
	var isText bool
	if enc == "text" {
		isText = !notText.MatchString(trimmed)
	} else {
		isText = printable.MatchString(full)
	}
	if isText {
		d := trimmed
		if d == "" {
			d = "(empty)"
		}
		return map[string]any{"value": trimmed, "display": d}
	}
	return asHex(b, "", false)
}

var speedName = regexp.MustCompile(`(?i)Speed$`)
var highSpeedName = regexp.MustCompile(`(?i)HighSpeed$`)

func number(v any) uint64 {
	switch x := v.(type) {
	case uint64:
		return x
	case int64:
		return uint64(x)
	case []byte:
		return new(big.Int).SetBytes(x).Uint64()
	}
	return 0
}

// formatValue is snmp-core.js formatVarbind: value and display (and
// decoded) for one varbind's value.
func formatValue(db *mib.DB, vb Varbind, e *mib.Entry) map[string]any {
	units := ""
	if e != nil {
		units = e.Units
	}
	withUnits := func(s string) string {
		if units != "" {
			return s + " " + units
		}
		return s
	}
	switch vb.Type {
	case 70: // Counter64
		var s string
		if b, ok := vb.Value.([]byte); ok {
			s = new(big.Int).SetBytes(b).String()
		} else {
			s = strconv.FormatUint(number(vb.Value), 10)
		}
		return map[string]any{"value": s, "display": withUnits(groupDigits(s))}
	case 65: // Counter32
		s := strconv.FormatUint(number(vb.Value), 10)
		return map[string]any{"value": s, "display": withUnits(groupDigits(s))}
	case 67: // TimeTicks
		n := number(vb.Value)
		return map[string]any{"value": n, "display": FormatTimeTicks(n)}
	case 66: // Gauge32
		n := number(vb.Value)
		name := ""
		if e != nil {
			name = e.Name
		}
		ns := strconv.FormatUint(n, 10)
		if speedName.MatchString(name) && !highSpeedName.MatchString(name) {
			if r := formatBitsPerSecond(n); r != "" {
				return map[string]any{"value": n, "display": r + "  (" + groupDigits(ns) + ")"}
			}
		}
		if highSpeedName.MatchString(name) {
			if n == 0 {
				return map[string]any{"value": n, "display": "0"}
			}
			return map[string]any{"value": n, "display": groupDigits(ns) + " Mbps"}
		}
		return map[string]any{"value": n, "display": withUnits(groupDigits(ns))}
	case 2: // Integer
		var n int64
		switch x := vb.Value.(type) {
		case int64:
			n = x
		case uint64:
			n = int64(x)
		}
		ns := strconv.FormatInt(n, 10)
		if e != nil && e.Enum != nil {
			if label, ok := e.Enum[ns]; ok && label != "" {
				return map[string]any{"value": n, "display": label + " (" + ns + ")"}
			}
		}
		return map[string]any{"value": n, "display": withUnits(groupDigits(ns))}
	case 4: // OctetString
		if b, ok := vb.Value.([]byte); ok {
			return formatOctets(b, e)
		}
		s := fmt.Sprint(vb.Value)
		d := s
		if d == "" {
			d = "(empty)"
		}
		return map[string]any{"value": s, "display": d}
	case 6: // OID
		s, _ := vb.Value.(string)
		if named := db.Describe(s); named != "" {
			return map[string]any{"value": s, "display": named + "  (" + s + ")"}
		}
		return map[string]any{"value": s, "display": s}
	case 64: // IpAddress
		s, _ := vb.Value.(string)
		return map[string]any{"value": s, "display": s}
	}
	if b, ok := vb.Value.([]byte); ok {
		return formatOctets(b, e)
	}
	if vb.Value == nil {
		return map[string]any{"value": nil, "display": "null"}
	}
	return map[string]any{"value": vb.Value, "display": fmt.Sprint(vb.Value)}
}

// Describe is describeVarbind.
func Describe(db *mib.DB, vb Varbind) Described {
	e, index := db.EntryFor(vb.OID)
	f := formatValue(db, vb, e)
	out := Described{"oid": vb.OID, "type": TypeName(vb.Type), "value": f["value"], "display": f["display"]}
	if d, ok := f["decoded"]; ok {
		out["decoded"] = d
	}
	if e != nil {
		if index != "" {
			out["name"] = e.Name + "." + index
		} else {
			out["name"] = e.Name
		}
		out["column"] = e.Name
		out["index"] = index
		if e.Description != "" {
			out["description"] = e.Description
		}
		if e.Units != "" {
			out["units"] = e.Units
		}
	}
	return out
}

// Annotate is annotate: an error row with the MIB name when there is one.
func Annotate(db *mib.DB, oid, errText string) Described {
	out := Described{"oid": oid, "error": errText}
	if n := db.Describe(oid); n != "" {
		out["name"] = n
	}
	return out
}
