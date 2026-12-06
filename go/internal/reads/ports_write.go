package reads

import "strconv"

// ---- switch-ports.js writes ----
//
// Nothing here saves the configuration.

// checkFront is checkIfIndex(i, { frontPanel: true }).
func checkFront(v any) (int, error) { return CheckIfIndex(v, true) }

// keyOfName is Object.keys(map).find((k) => map[k] === name): the code whose
// name is name (a string, compared strictly), or 0.
func keyOfName(m map[int]string, name any) int {
	s, ok := name.(string)
	if !ok {
		return 0
	}
	best := 0
	for k, v := range m {
		// Object.keys gives integer keys in ascending order: the first match.
		if v == s && (best == 0 || k < best) {
			best = k
		}
	}
	return best
}

// SetStorm is setStorm: the storm control rate of one kind of traffic on
// one port (0 turns it off).
func (r *R) SetStorm(ifIndex, kind, rate any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	t := keyOfName(traffic, kind)
	if t != 1 && t != 4 && t != 5 && t != 6 {
		return nil, Fail("traffic must be broadcast, multicastAll, unknownUnicast or all.")
	}
	n := Number(rate)
	if !isWhole(n) || n < 0 || n > 10000000 {
		return nil, Fail("The rate must be 0 to 10000000.")
	}
	if err := r.SetVarbinds(G(storm+".2."+strconv.Itoa(ifx)+"."+strconv.Itoa(t), int(n))); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "traffic": kind, "rate": int(n)}, nil
}
