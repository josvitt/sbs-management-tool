package reads

import (
	"errors"
	"regexp"
)

// switch-diag.js readTrace: where a traceroute the app started has got to.

var (
	traceCtl  = "1.3.6.1.2.1.81.1.2.1"
	traceRes  = "1.3.6.1.2.1.81.1.3.1"
	traceHist = "1.3.6.1.2.1.81.1.4.1"
	testName  = regexp.MustCompile(`^sbs-[0-9a-z]{4,24}$`)
)

// NameIndex is a string as length.bytes.
func NameIndex(s string) string {
	b := []byte(s)
	return joinInts(append([]int{len(b)}, bytesToInts(b)...), ".")
}

func numOf(vbs []VB, i int) any {
	if i >= len(vbs) || vbs[i].IsErr() || vbs[i].Value == nil {
		return nil
	}
	return jnum(Number(vbs[i].Value))
}

// inetOf is an address the switch answered with, IPv4 or IPv6, or a name.
func inetOf(vbs []VB, i int) any {
	if i >= len(vbs) {
		return nil
	}
	b, ok := vbs[i].Value.([]byte)
	switch {
	case !ok || len(b) == 0:
		return nil
	case len(b) == 4:
		return joinInts(bytesToInts(b), ".")
	case len(b) == 16, len(b) == 20 && b[0] == 0xfe:
		return inetText(2, bytesToInts(b[:16]))
	}
	return Text(b)
}

func numOr(v any, d float64) float64 {
	if f, ok := v.(float64); ok && f != 0 {
		return f
	}
	return d
}

// ReadTrace is readTrace.
func (r *R) ReadTrace(test any) (any, error) {
	t := ""
	if test != nil {
		t = String(test)
	}
	if !testName.MatchString(t) {
		return nil, errors.New("The test must be one this app started.")
	}
	idx := NameIndex("sbs-tool") + "." + NameIndex(t)
	head, err := r.GetChunk([]string{traceRes + ".1." + idx, traceRes + ".2." + idx, traceRes + ".7." + idx,
		traceCtl + ".10." + idx, traceCtl + ".8." + idx, traceCtl + ".4." + idx})
	if err != nil {
		return nil, err
	}
	maxTtl := numOf(head, 3)
	if maxTtl == nil {
		return nil, errors.New("That traceroute is no longer on the switch.")
	}
	done := numOf(head, 0) == 2.0
	probes := int(numOr(numOf(head, 4), 3))
	upTo := int(min(numOr(numOf(head, 1), 0), maxTtl.(float64)))
	address := inetOf(head, 5)
	hops := L{}
	for hop := 1; hop <= upTo; hop++ {
		var oids []string
		for p := 1; p <= probes; p++ {
			hist := (hop-1)*probes + p
			for _, c := range []int{5, 6, 7} {
				oids = append(oids, traceHist+"."+itoa(c)+"."+idx+"."+itoa(hist)+"."+itoa(hop)+"."+itoa(p))
			}
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			return nil, err
		}
		times := L{}
		var at any
		sent, answered := 0, 0
		for p := 0; p < probes; p++ {
			st := numOf(vbs, p*3+2)
			if st == nil {
				continue
			}
			sent++
			ok := st == 1.0
			if ok {
				ms := numOf(vbs, p*3+1)
				times = append(times, ms)
				if ms != nil {
					answered++
				}
				if at == nil {
					at = inetOf(vbs, p*3)
				}
			} else {
				times = append(times, nil)
			}
		}
		if sent == 0 {
			break
		}
		hops = append(hops, M{"hop": hop, "address": at, "sent": sent, "answered": answered, "times": times})
	}
	reached := numOr(numOf(head, 2), 0) > 0
	if !reached && address != nil {
		for _, h := range hops {
			if h.(M)["address"] == address {
				reached = true
			}
		}
	}
	return M{"test": t, "address": address, "done": done, "reached": reached, "hops": hops}, nil
}
