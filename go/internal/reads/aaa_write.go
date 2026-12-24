package reads

// The accounting settings of the RADIUS and TACACS+ client pages:
// which server type gets a record of each management session
// (rlAAAAccountingMngMethod) and of each 802.1X session
// (rlAAAAccountingDot1xMethod), and how often an 802.1X session sends an
// interim update (rlAAAAccountingDot1xInterimUpdateInterval, minutes).
// The method values are RlAAAAccountingMethod: none(1), radius(2), tacacs(3).

var accountingMethod = map[string]int{"none": 1, "radius": 2, "tacacs": 3}

type accountingSpec struct {
	oid     string
	methods []string
	words   string
}

var accountingSpecs = map[string]accountingSpec{
	"management": {V + ".79.55.0", []string{"none", "radius", "tacacs"}, "Management accounting"},
	"dot1x":      {V + ".79.56.0", []string{"none", "radius"}, "802.1X accounting"},
	"interim":    {V + ".79.89.0", nil, "The interim update interval"},
}

// AccountingOIDs are the accounting objects, by setting.
func AccountingOIDs() map[string]string {
	out := map[string]string{}
	for k, s := range accountingSpecs {
		out[k] = s.oid
	}
	return out
}

// SetAccounting sets one accounting setting: management or dot1x to a
// method name, or interim to 0 (off) .. 65535 minutes.
func (r *R) SetAccounting(setting, value any) (M, error) {
	key, _ := setting.(string)
	spec, ok := accountingSpecs[key]
	if !ok {
		return nil, Fail("setting must be management, dot1x or interim.")
	}
	var v int
	if key == "interim" {
		n := Number(value)
		if !isWhole(n) || n < 0 || n > 65535 {
			return nil, Fail(spec.words + " is 0 to 65535 minutes (0 is off).")
		}
		v = int(n)
	} else {
		name, _ := value.(string)
		allowed := false
		for _, m := range spec.methods {
			allowed = allowed || m == name
		}
		if !allowed {
			return nil, Fail(spec.words + " must be one of: " + joinWords(spec.methods) + ".")
		}
		v = accountingMethod[name]
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{I(spec.oid, v)}}}}, func() (bool, error) {
		s, err := r.GetScalars([]KV{{"v", spec.oid}}, 0)
		if err != nil {
			return false, err
		}
		return numIs(s["v"], v), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["setting"], out["value"] = key, value
	if key == "interim" {
		out["value"] = v
	}
	return out, nil
}

// aaaDefaultOIDs are Use Default Parameters: rlRadiusGlobalDefault* and
// rlTacacsGlobalDefault*.
var aaaDefaultOIDs = map[string]map[string]string{
	"radius": {"timeoutSec": V + ".80.2.0", "retries": V + ".80.3.0", "deadtimeMin": V + ".80.4.0", "key": V + ".80.5.0", "source": V + ".80.6.0", "source6": V + ".80.9.0"},
	"tacacs": {"timeoutSec": V + ".79.40.2.0", "key": V + ".79.40.3.0", "source": V + ".79.40.6.0", "source6": V + ".79.40.8.0"},
}

// SetAaaDefaults is RADIUS Client's and TACACS+ Client's Use Default
// Parameters; only the keys given. source is one of the switch's own IPv4
// addresses, or 0.0.0.0 for Auto; source6 one of its IPv6 addresses, or ::
// for Auto. The key is not read back: it is never shown. Every value is
// checked before the first is sent.
func (r *R) SetAaaDefaults(kind any, p M) (M, error) {
	name, _ := kind.(string)
	o, ok := aaaDefaultOIDs[name]
	if !ok {
		return nil, Fail("kind must be radius or tacacs.")
	}
	var fields []scalarField
	fields = append(fields, scalarField{"timeoutSec", o["timeoutSec"], 1, 30, "The timeout for reply (seconds)"})
	if name == "radius" {
		fields = append(fields, scalarField{"retries", o["retries"], 1, 15, "The retries"}, scalarField{"deadtimeMin", o["deadtimeMin"], 0, 2000, "The dead time (minutes)"})
	}
	if err := checkNumbers(p, fields); err != nil {
		return nil, err
	}
	did := M{"kind": name}
	var vbs []SetVBAlias
	if set(p, "key") {
		k, err := secretText(p["key"], "The key string", 128)
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, OCT(o["key"], k))
		did["key"] = true
	}
	if set(p, "source") {
		a, err := secCheckIP(p["source"])
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, ipVB(o["source"], a))
		did["source"] = a
	}
	if set(p, "source6") {
		b := v6Bytes(p["source6"])
		if b == nil {
			return nil, Fail("The source must be one of the switch's IPv6 addresses, or :: for Auto.")
		}
		oct := make([]byte, len(b))
		for i, n := range b {
			oct[i] = byte(n)
		}
		vbs = append(vbs, OCT(o["source6"], oct))
		did["source6"] = p["source6"]
	}
	for _, vb := range vbs {
		if err := r.SetVarbinds(vb); err != nil {
			return nil, err
		}
	}
	if is(p, "timeoutSec") || is(p, "retries") || is(p, "deadtimeMin") {
		out, err := r.setNumbers(p, fields)
		if err != nil {
			return nil, err
		}
		for k, v := range out {
			did[k] = v
		}
	} else if len(did) == 1 {
		return nil, Fail("Nothing to change.")
	}
	return did, nil
}

func joinWords(list []string) string {
	s := ""
	for i, w := range list {
		if i > 0 {
			s += ", "
		}
		s += w
	}
	return s
}
