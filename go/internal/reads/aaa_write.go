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
