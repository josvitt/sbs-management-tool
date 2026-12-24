package reads

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
)

// Switch-wide settings the switch's own pages have beside a table: Queue,
// QoS Properties' Default CoS, IPv4 and IPv6 routing, IPv6 Global
// Configuration, DNS Settings, Port Settings' Link Flap Prevention and LAG
// Management's Load Balance Algorithm. docs/SWITCH-NOTES.md, "Page-wide
// settings of 2.129", says what the switch took.

var (
	portDefaultCos = "1.3.6.1.2.1.17.6.1.2.1.1.1" // dot1dPortDefaultUserPriority, by ifIndex
	ipForwarding   = mib2IP + ".1.0"
	ipv6Forwarding = mib2IP + ".25.0"
	ipv6HopLimit   = V + ".129.5.0" // rlipv6MaximumHopsNumber
	icmp6Interval  = V + ".129.1.0" // rlipv6IcmpErrorRatelimitInterval, ms
	icmp6Bucket    = V + ".129.2.0" // rlipv6IcmpErrorRatelimitBucketSize
	dnsRetries     = V + ".93.4.0"  // rlDnsClMaxNumOfRetransmissions
	dnsTimeout     = V + ".93.5.0"  // rlDnsClMinRetransmissionInterval
	dnsPoll        = V + ".93.13.0" // rlDnsClMinPollingInterval
	linkFlap       = V + ".1.20.0"  // rlErrdisableLinkFlappingCause
	lagBalance     = V + ".65.2.1"  // rlDot3adAggBalanceTable, by ifIndex and bridging (1) or routing (2)
)

// Port channels are ifIndex 1000 to 1007.
const (
	firstLag = 1000
	lagCount = 8
)

func numberIn(p M, key string, lo, hi int, what string) (int, bool, error) {
	if !is(p, key) {
		return 0, false, nil
	}
	n := Number(p[key])
	if !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, false, Fail(what + " must be " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), true, nil
}

// writeInts writes integers in one PDU and reads each back.
func (r *R) writeInts(vbs []SetVBAlias) (Tried, error) {
	return r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		for _, vb := range vbs {
			if n, ok := vb.Value.(int64); !ok || !IntIs(r.Int(vb.OID), float64(n)) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
}

type scalarField struct {
	key, oid string
	lo, hi   int
	what     string
}

// unsignedCol says whether a number is Unsigned32 in the MIB: the switch
// refuses an INTEGER there with wrongType (.253, 23 December 2026).
func unsignedCol(oid string) bool {
	return strings.HasPrefix(oid, dot1xAuthCfg+".") || strings.HasPrefix(oid, dot1xPortCfg+".7.") || strings.HasPrefix(oid, dot1xSuppPae+".")
}

// checkNumbers refuses what setNumbers would, before anything is sent: for a
// change that writes something else first.
func checkNumbers(p M, fields []scalarField) error {
	for _, f := range fields {
		if _, _, err := numberIn(p, f.key, f.lo, f.hi, f.what); err != nil {
			return err
		}
	}
	return nil
}

func (r *R) setNumbers(p M, fields []scalarField, extra ...SetVBAlias) (M, error) {
	vbs := append([]SetVBAlias{}, extra...)
	for _, f := range fields {
		n, has, err := numberIn(p, f.key, f.lo, f.hi, f.what)
		if err != nil {
			return nil, err
		}
		if has {
			vb := I(f.oid, n)
			if unsignedCol(f.oid) {
				vb = G(f.oid, n)
			}
			vbs = append(vbs, vb)
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.writeInts(vbs)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

// forwardingValue is ipForwarding and ipv6IpForwarding: 1 on, 2 off.
func forwardingValue(on bool) int {
	if on {
		return 1
	}
	return 2
}

// SetIpv4Routing is IPv4 Interface's IPv4 Routing.
func (r *R) SetIpv4Routing(on bool) (M, error) {
	return r.setNumbers(M{}, nil, I(ipForwarding, forwardingValue(on)))
}

// SetIpv6Global is IPv6 Global Configuration: routing, the ICMPv6 rate limit
// and the hop limit; only the keys given.
func (r *R) SetIpv6Global(p M) (M, error) {
	if set(p, "duid") {
		return r.setDuid(p)
	}
	var on []SetVBAlias
	if is(p, "forwarding") {
		on = append(on, I(ipv6Forwarding, forwardingValue(Truthy(p["forwarding"]))))
	}
	return r.setNumbers(p, []scalarField{
		{"icmpIntervalMs", icmp6Interval, 0, 2147483647, "The ICMPv6 rate limit interval (ms)"},
		{"icmpBucket", icmp6Bucket, 1, 200, "The ICMPv6 rate limit bucket size"},
		{"hopLimit", ipv6HopLimit, 1, 255, "The IPv6 hop limit"},
	}, on...)
}

// setDuid is DHCPv6 Client Settings' Unique Identifier Format: { duid:
// "link-layer" } for the switch's own, or { duid: "enterprise", enterprise:
// its number, identifier: hexadecimal text }. The switch keeps the whole DUID
// in one object.
func (r *R) setDuid(p M) (M, error) {
	want := []byte{}
	switch p["duid"] {
	case "link-layer":
		// The switch refuses an empty value, and the form without the line is
		// this one: type 3 (link-layer), Ethernet, its own MAC address.
		mac := r.GetBytes("1.3.6.1.2.1.17.1.1.0") // dot1dBaseBridgeAddress
		if len(mac) != 6 {
			return nil, Fail("The switch did not give its MAC address, which its link-layer DUID is made of.")
		}
		want = append([]byte{0, 3, 0, 1}, mac...)
	case "enterprise":
		n := Number(p["enterprise"])
		if n != math.Trunc(n) || n < 0 || n > 4294967295 {
			return nil, Fail("The enterprise number must be a whole number from 0 to 4294967295.")
		}
		id, err := hex.DecodeString(strings.TrimSpace(String(p["identifier"])))
		if err != nil || len(id) < 1 || len(id) > 32 {
			return nil, Fail("The identifier must be 2 to 64 hexadecimal characters, in pairs.")
		}
		want = append(binary.BigEndian.AppendUint32([]byte{0, 2}, uint32(n)), id...)
	default:
		return nil, Fail("duid must be link-layer or enterprise.")
	}
	if err := r.SetVarbinds(OCT(v6DuidEn, want)); err != nil {
		return nil, err
	}
	return M{"duid": p["duid"]}, nil
}

// SetDnsSettings is DNS Settings' polling: retries, timeout and interval;
// only the keys given.
func (r *R) SetDnsSettings(p M) (M, error) {
	return r.setNumbers(p, []scalarField{
		{"retries", dnsRetries, 0, 16, "Polling retries"},
		{"timeoutSec", dnsTimeout, 1, 60, "Polling timeout (seconds)"},
		{"pollIntervalSec", dnsPoll, 2, 3600, "The polling interval (seconds)"},
	})
}

// SetLinkFlap is Port Settings' Link Flap Prevention.
func (r *R) SetLinkFlap(on bool) (M, error) {
	return r.setNumbers(M{}, nil, I(linkFlap, tv(on)))
}

// SetLagBalance is LAG Management's Load Balance Algorithm: by MAC address
// (layer 2) or by IP and MAC address (layer 3), for all port channels, since
// the switch has one setting for them.
func (r *R) SetLagBalance(by any) (M, error) {
	layer, ok := map[string]int{"mac": 2, "ip-mac": 3}[String(by)]
	if !ok {
		return nil, Fail("The load balance algorithm must be mac or ip-mac.")
	}
	was := map[string]int{}
	var all []SetVBAlias
	for i := 0; i < lagCount; i++ {
		oid := lagBalance + ".2." + strconv.Itoa(firstLag+i) + ".1"
		if n := r.Int(oid); n != nil {
			was[oid] = int(*n)
			all = append(all, I(oid, layer))
		}
	}
	if len(all) == 0 {
		return nil, Fail("The switch does not report how its port channels balance traffic.")
	}
	back := func() (bool, error) {
		for _, vb := range all {
			if !IntIs(r.Int(vb.OID), float64(layer)) {
				return false, nil
			}
		}
		return true, nil
	}
	each := [][]SetVBAlias{}
	for _, vb := range all {
		each = append(each, []SetVBAlias{vb})
	}
	undo := func() {
		for oid, v := range was {
			_ = r.SetVarbinds(I(oid, v))
		}
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{all}}, {"one PDU a port channel", each}, {"the first port channel", each[:1]}}, back, undo, false)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

// lagBalanceWord is the algorithm the first port channel reports.
func (r *R) lagBalanceWord() any {
	n := r.Int(lagBalance + ".2." + strconv.Itoa(firstLag) + ".1")
	switch {
	case IntIs(n, 2):
		return "mac"
	case IntIs(n, 3):
		return "ip-mac"
	}
	return nil
}

// ---- QoS ----

const qosDefaultProfile = "default"

// SetQosSchedule is the Queue page: each queue Strict Priority or WRR with
// its weight, on the profile every port uses.
func (r *R) SetQosSchedule(queues any) (M, error) {
	list, _ := queues.([]any)
	if len(list) == 0 {
		return nil, Fail("Nothing to change.")
	}
	ix := "." + NameIndex(qosDefaultProfile)
	col := func(c int) string { return qosQueueProfile + "." + strconv.Itoa(c) + ix }
	var types, weights, was []SetVBAlias
	for _, x := range list {
		q, _ := x.(map[string]any)
		n, err := qosCheckQueue(q["queue"])
		if err != nil {
			return nil, err
		}
		typeCol, weightCol := col(2*n), col(2*n+1)
		if v := r.Int(typeCol); v != nil {
			was = append(was, I(typeCol, int(*v)))
		}
		switch String(q["type"]) {
		case "ef":
			types = append(types, I(typeCol, 1))
		case "wrr":
			w, err := qosCheckInt(q["weight"], 1, 255, "The WRR weight")
			if err != nil {
				return nil, err
			}
			if v := r.Int(weightCol); v != nil {
				was = append(was, I(weightCol, int(*v)))
			}
			types, weights = append(types, I(typeCol, 2)), append(weights, I(weightCol, w))
		default:
			return nil, Fail("A queue's scheduling method must be ef or wrr.")
		}
	}
	want := append(append([]SetVBAlias{}, types...), weights...)
	forms := []Form{{"one PDU", [][]SetVBAlias{want}}}
	if len(weights) > 0 {
		forms = append(forms, Form{"the methods, then the weights", [][]SetVBAlias{types, weights}})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		for _, vb := range want {
			if !IntIs(r.Int(vb.OID), float64(vb.Value.(int64))) {
				return false, nil
			}
		}
		return true, nil
	}, r.UndoPDU(was...), false)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

// SetQosPortCos is QoS Properties' Default CoS on one port or port channel:
// the priority of a frame that arrives without a VLAN tag.
func (r *R) SetQosPortCos(ifIndex, cos any) (M, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	n, err := qosCheckInt(cos, 0, 7, "The default CoS")
	if err != nil {
		return nil, err
	}
	t, err := r.writeInts([]SetVBAlias{I(portDefaultCos+"."+strconv.Itoa(ifx), n)})
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["cos"] = ifx, n
	return out, nil
}
