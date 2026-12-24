package reads

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// switch-maint.js readMaint: the reboot schedule and the firmware images.

const (
	maintMng     = "1.3.6.1.4.1.9.6.1.101.1"
	rebootDelay  = maintMng + ".10.0"
	noReboot     = 4294967295
	activeImageT = "1.3.6.1.4.1.9.6.1.101.2.13.1.1"
	imageInfoT   = "1.3.6.1.4.1.9.6.1.101.2.16.1.1"
	unitParamT   = "1.3.6.1.4.1.9.6.1.101.53.14.1" // rlPhdUnitGenParamEntry
	md5Image1Col = 13                              // rlPhdUnitGenParamMd5ChksumImage1, Image2 after it
)

var imageNames = map[int]string{1: "image1", 2: "image2", 3: "invalidImage"}
var noInfoRe = regexp.MustCompile(`(?i)^no info$`)

func presentInfo(s string, ok bool) bool { return ok && s != "" && !noInfoRe.MatchString(s) }

// jsRound is Math.round.
func jsRound(f float64) float64 { return math.Floor(f + 0.5) }

// ReadMaint is readMaint.
func (r *R) ReadMaint() (any, error) {
	reboot, err := r.readReboot()
	if err != nil {
		return nil, err
	}
	type unit struct {
		n int
		m M
	}
	var units []*unit
	unitOf := func(n int) *unit {
		for _, u := range units {
			if u.n == n {
				return u
			}
		}
		u := &unit{n, M{"unit": n, "active": nil, "nextBoot": nil, "images": L{}}}
		units = append(units, u)
		return u
	}
	act, err := r.WalkSubtree(activeImageT, 200)
	if err != nil {
		return nil, err
	}
	for _, vb := range act {
		tail := strings.Split(vb.OID[len(activeImageT)+1:], ".")
		col, n := int(strNumber(tail[0])), 0
		if len(tail) > 1 {
			n = int(strNumber(tail[1]))
		}
		name := NamedOrNil(imageNames, vb.Value)
		if name == nil {
			name = String(vb.Value)
		}
		if col == 2 {
			unitOf(n).m["active"] = name
		}
		if col == 3 {
			unitOf(n).m["nextBoot"] = name
		}
	}
	infoRows, err := r.WalkSubtree(imageInfoT, 200)
	if err != nil {
		return nil, err
	}
	type info struct {
		n    int
		cols map[int]string
	}
	var infos []*info
	for _, vb := range infoRows {
		tail := strings.Split(vb.OID[len(imageInfoT)+1:], ".")
		col, n := int(strNumber(tail[0])), 0
		if len(tail) > 1 {
			n = int(strNumber(tail[1]))
		}
		var in *info
		for _, x := range infos {
			if x.n == n {
				in = x
			}
		}
		if in == nil {
			in = &info{n, map[int]string{}}
			infos = append(infos, in)
		}
		in.cols[col] = Text(vb.Value)
	}
	for _, in := range infos {
		u := unitOf(in.n)
		sums := r.imageMD5s(in.n)
		for _, slot := range []int{1, 2} {
			name, okN := in.cols[1+slot]
			version, okV := in.cols[3+slot]
			if !presentInfo(name, okN) && !presentInfo(version, okV) {
				continue
			}
			var date []string
			for _, c := range []int{5 + slot, 7 + slot} {
				if v, ok := in.cols[c]; presentInfo(v, ok) {
					date = append(date, v)
				}
			}
			if !presentInfo(name, okN) {
				name = ""
			}
			if !presentInfo(version, okV) {
				version = ""
			}
			u.m["images"] = append(u.m["images"].(L), M{"slot": "image" + itoa(slot), "name": name, "version": version, "date": strings.Join(date, " "), "md5": sums[slot-1]})
		}
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].n < units[j].n })
	out := L{}
	for _, u := range units {
		out = append(out, u.m)
	}
	return M{"reboot": reboot, "units": out}, nil
}

var md5Re = regexp.MustCompile(`^[0-9a-f]{32}$`)

// imageMD5s is System Summary's Firmware MD5 Checksum for a unit's image 1
// and image 2, "" for one the switch does not give (blank or all zeros).
func (r *R) imageMD5s(unit int) [2]string {
	var out [2]string
	vbs, err := r.GetChunk([]string{unitParamT + "." + itoa(md5Image1Col) + "." + itoa(unit), unitParamT + "." + itoa(md5Image1Col+1) + "." + itoa(unit)})
	if err != nil {
		return out
	}
	for i := range out {
		if i >= len(vbs) || vbs[i].IsErr() {
			continue
		}
		if s := strings.ToLower(Text(vbs[i].Value)); md5Re.MatchString(s) && strings.Trim(s, "0") != "" {
			out[i] = s
		}
	}
	return out
}
