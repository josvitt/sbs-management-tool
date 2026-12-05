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

// NameIndex is snmp-write.js nameIndex: a string as length.bytes.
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

func ip4Of(vbs []VB, i int) any {
	if i >= len(vbs) {
		return nil
	}
	if b, ok := vbs[i].Value.([]byte); ok && len(b) == 4 {
		return joinInts(bytesToInts(b), ".")
	}
	return nil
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
	address := ip4Of(head, 5)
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
					at = ip4Of(vbs, p*3)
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
