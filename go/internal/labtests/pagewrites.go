package labtests

import "github.com/josvitt/sbs-management-tool/go/internal/labkit"

// setResult is the page's snmpSetResult: its answer, or one standing for
// the error it threw.
func setResult(w *labkit.PageWrites, s labkit.Ref, vbs any) labkit.J {
	v, err := w.Call("snmpSetResult", s, vbs)
	if err != nil {
		return labkit.J{V: map[string]any{"ok": false, "body": map[string]any{"error": err.Error()}}}
	}
	return labkit.J{V: v}
}

// setOk is the panel's SET verdict: HTTP ok, no error, no per-varbind error.
func setOk(r labkit.J) bool {
	return r.G("ok").B() && !r.G("body", "error").B() && !r.G("body", "results").Some(func(v labkit.J) bool { return v.G("error").B() })
}

// setErr is why a SET was refused ("" when it was not).
func setErr(r labkit.J) string {
	if e := r.G("body", "error"); e.B() {
		return e.S()
	}
	if v, ok := r.G("body", "results").Find(func(v labkit.J) bool { return v.G("error").B() }); ok {
		return v.G("error").S()
	}
	if !r.G("ok").B() {
		return "HTTP " + r.G("status").S()
	}
	return ""
}

// set is the page's snmpSet: "" when taken, or the switch's reason.
func set(w *labkit.PageWrites, s labkit.Ref, vbs any) string {
	if _, err := w.Call("snmpSet", s, vbs); err != nil {
		if err.Error() == "" {
			return "refused"
		}
		return err.Error()
	}
	return ""
}

// vb is one varbind as the page writes it.
func vb(oid, typ string, value any) labkit.M {
	return labkit.M{"oid": oid, "type": typ, "value": value}
}

// vbHex is one OctetString varbind given in hex.
func vbHex(oid, hex string) labkit.M {
	return labkit.M{"oid": oid, "type": "OctetString", "valueHex": hex}
}
