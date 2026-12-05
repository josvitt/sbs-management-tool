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
)

var imageNames = map[int]string{1: "image1", 2: "image2", 3: "invalidImage"}
var noInfoRe = regexp.MustCompile(`(?i)^no info$`)

func presentInfo(s string, ok bool) bool { return ok && s != "" && !noInfoRe.MatchString(s) }

// jsRound is Math.round.
func jsRound(f float64) float64 { return math.Floor(f + 0.5) }

// ReadMaint is readMaint.
func (r *R) ReadMaint() (any, error) {
	vbs, err := r.GetChunk([]string{rebootDelay})
	if err != nil {
		return nil, err
	}
	readable := len(vbs) > 0 && !vbs[0].IsErr()
	reboot := M{"scheduled": false, "inSeconds": nil, "readable": readable}
	if readable {
		ticks := Number(vbs[0].Value)
		if !math.IsNaN(ticks) && !math.IsInf(ticks, 0) && ticks != noReboot {
			reboot = M{"scheduled": true, "inSeconds": jsRound(ticks / 100), "readable": true}
		}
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
			u.m["images"] = append(u.m["images"].(L), M{"slot": "image" + itoa(slot), "name": name, "version": version, "date": strings.Join(date, " ")})
		}
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].n < units[j].n })
	out := L{}
	for _, u := range units {
		out = append(out, u.m)
	}
	return M{"reboot": reboot, "units": out}, nil
}
