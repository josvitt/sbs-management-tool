package testswitch

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// What .253 (4.1.9.92) did itself around the IPv6 first hop security
// policies, read with fhs-attach-probe on 15 Dec 2026:
//   - a policy made over SNMP has empty VLAN lists (.N.5);
//   - a port attachment (.N.2) made with createAndGo alone is on every VLAN;
//   - a policy's VLAN lists and the per-VLAN rows (.N.4) are one record: a
//     VLAN in a list has a .N.4 row naming the policy, and a VLAN takes one
//     policy of a kind, so putting it in one policy's list takes it out of
//     the one it had;
//   - a built-in policy is never attached to a port.

const fhsBase = "1.3.6.1.4.1.9.6.1.101.215."

var (
	fhsPolicyStatusRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.215\.([1-6])\.1\.1\.(\d+)\.([\d.]+)$`)
	fhsPortStatusRe   = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.215\.([1-6])\.2\.1\.7\.(\d+)\.([\d.]+)$`)
	fhsVlanListRe     = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.215\.([1-6])\.5\.1\.([2-5])\.([\d.]+)$`)
	fhsStatusCol      = map[string]string{"1": "3", "2": "6", "3": "13", "4": "7", "5": "9", "6": "3"}
)

// fhsIxName is an IMPLIED name index as text.
func fhsIxName(ix string) string {
	var b []byte
	for _, p := range strings.Split(ix, ".") {
		n, _ := strconv.Atoi(p)
		b = append(b, byte(n))
	}
	return string(b)
}

func fhsRefuse(vbs []Varbind) string {
	for _, vb := range vbs {
		if m := fhsPortStatusRe.FindStringSubmatch(vb.OID); m != nil && isNum(vb.Value, 4) {
			if n := fhsIxName(m[3]); n == "vlan_default" || n == "port_default" {
				return "WrongValue: Policy " + n + " cannot be attached"
			}
		}
	}
	return ""
}

func (s *Switch) fhsAfterSet(vbs []Varbind) {
	set := map[string]bool{}
	for _, vb := range vbs {
		set[vb.OID] = true
	}
	for _, vb := range vbs {
		if m := fhsPolicyStatusRe.FindStringSubmatch(vb.OID); m != nil && m[2] == fhsStatusCol[m[1]] {
			lists := fhsBase + m[1] + ".5.1."
			switch {
			case isNum(vb.Value, 4) || isNum(vb.Value, 5):
				for c := 2; c <= 5; c++ {
					if _, ok := s.get(lists + strconv.Itoa(c) + "." + m[3]); !ok {
						s.put(lists+strconv.Itoa(c)+"."+m[3], octets(make([]byte, 128)))
					}
				}
			case isNum(vb.Value, 6):
				for c := 2; c <= 5; c++ {
					s.remove(lists + strconv.Itoa(c) + "." + m[3])
				}
				s.fhsSyncVlanRows(m[1])
			}
		}
		if m := fhsPortStatusRe.FindStringSubmatch(vb.OID); m != nil && (isNum(vb.Value, 4) || isNum(vb.Value, 5)) {
			for c := 3; c <= 6; c++ {
				oid := fhsBase + m[1] + ".2.1." + strconv.Itoa(c) + "." + m[2] + "." + m[3]
				if !set[oid] {
					all := bytes.Repeat([]byte{0xff}, 128)
					if c == 6 {
						all[127] = 0xfc
					}
					s.put(oid, octets(all))
				}
			}
		}
		if m := fhsVlanListRe.FindStringSubmatch(vb.OID); m != nil {
			// The VLANs now in this list leave every other policy's list.
			for _, oid := range append([]string{}, s.sorted...) {
				o := fhsVlanListRe.FindStringSubmatch(oid)
				if o == nil || o[1] != m[1] || o[2] != m[2] || o[3] == m[3] {
					continue
				}
				v, _ := s.get(oid)
				b := append([]byte{}, v.Bytes...)
				for i := range b {
					if i < len(vb.Value.Bytes) {
						b[i] &^= vb.Value.Bytes[i]
					}
				}
				s.put(oid, octets(b))
			}
			s.fhsSyncVlanRows(m[1])
		}
	}
}

// fhsSyncVlanRows makes a feature's per-VLAN rows (.N.4) match its
// policies' VLAN lists (the built-in vlan_default stands for "no row").
func (s *Switch) fhsSyncVlanRows(group string) {
	rows := fhsBase + group + ".4.1."
	for _, oid := range append([]string{}, s.sorted...) {
		if strings.HasPrefix(oid, rows) {
			s.remove(oid)
		}
	}
	used := map[int][]byte{2: make([]byte, 128), 3: make([]byte, 128), 4: make([]byte, 128), 5: make([]byte, 128)}
	defer func() {
		// vlan_default is on every VLAN no policy of the lab's has.
		dflt := fhsBase + group + ".5.1.%d.118.108.97.110.95.100.101.102.97.117.108.116"
		for part, b := range used {
			oid := strings.Replace(dflt, "%d", strconv.Itoa(part), 1)
			if _, ok := s.get(oid); !ok {
				continue
			}
			out := make([]byte, 128)
			for i := range out {
				out[i] = ^b[i]
			}
			if part == 5 {
				out[127] &= 0xfc
			}
			s.put(oid, octets(out))
		}
	}()
	for _, oid := range append([]string{}, s.sorted...) {
		o := fhsVlanListRe.FindStringSubmatch(oid)
		if o == nil || o[1] != group {
			continue
		}
		name := fhsIxName(o[3])
		if name == "vlan_default" || name == "port_default" {
			continue
		}
		part, _ := strconv.Atoi(o[2])
		v, _ := s.get(oid)
		for i := range used[part] {
			if i < len(v.Bytes) {
				used[part][i] |= v.Bytes[i]
			}
		}
		for i, x := range v.Bytes {
			for k := 0; k < 8; k++ {
				if x&(0x80>>k) != 0 {
					vlan := strconv.Itoa((part-2)*1024 + i*8 + k + 1)
					s.put(rows+"2."+vlan, octets([]byte(name)))
					s.put(rows+"3."+vlan, integer(1))
				}
			}
		}
	}
}
