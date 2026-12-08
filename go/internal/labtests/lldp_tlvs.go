package labtests

import (
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// What LLDP sends on one front port (the LLDP TLV checkboxes): each group
// (basic, 802.3, LLDP-MED) set to another choice through the app's route,
// read back straight from the switch, then set back. Two choices the app
// refuses must not reach the switch. Nothing is saved to startup.
func init() {
	register(Test{Name: "lldp-tlvs", Usage: "[--port=N]", Run: runLldpTlvs})
}

func names(v any) []string {
	var out []string
	for _, x := range labkit.Arr(v) {
		out = append(out, labkit.Str(x))
	}
	return out
}

func sameSet(a, b []string) bool {
	x, y := append([]string{}, a...), append([]string{}, b...)
	sort.Strings(x)
	sort.Strings(y)
	return strings.Join(x, ",") == strings.Join(y, ",")
}

func addNames(list []string, more ...string) []string {
	out := append([]string{}, list...)
	for _, m := range more {
		if !contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func anyList(list []string) []any {
	out := make([]any, len(list))
	for i, s := range list {
		out[i] = s
	}
	return out
}

func runLldpTlvs(k *labkit.Kit, a Args) int {
	p := 4
	if n, err := strconv.Atoi(a.Flags["port"]); err == nil {
		p = n
	}
	ps := strconv.Itoa(p)
	col := map[string]string{"basic": reads.LldpPorts + ".4." + ps, "dot3": reads.LldpDot3Ports + ".1." + ps, "med": reads.LldpMedPorts + ".2." + ps}
	groups := []string{"basic", "dot3", "med"}
	sends := func() map[string][]string {
		out := map[string][]string{}
		read := func(key, oid, group string) {
			if h := k.Hex(oid); h != "" {
				b, _ := hex.DecodeString(h)
				out[key] = append([]string{}, names(reads.BitNames(b, reads.LldpTlvNames[group]))...)
			} else {
				out[key] = nil
			}
		}
		for _, g := range groups {
			read(g, col[g], g)
		}
		read("medSupported", reads.LldpMedPorts+".1."+ps, "med")
		return out
	}
	spec := labkit.Spec{Objects: []string{col["basic"], col["dot3"], col["med"]}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	was := sends()
	k.Say("port " + ps + " sends: " + labkit.JSON(was))

	tries := map[string][]string{}
	if b := was["basic"]; b != nil {
		if contains(b, "sysDesc") {
			var x []string
			for _, n := range b {
				if n != "sysDesc" {
					x = append(x, n)
				}
			}
			tries["basic"] = append([]string{}, x...)
		} else {
			tries["basic"] = addNames(b, "sysDesc")
		}
	}
	if d := was["dot3"]; d != nil {
		tries["dot3"] = addNames(d, "macPhy", "maxFrameSize")
	}
	if was["med"] != nil && contains(was["medSupported"], "location") {
		tries["med"] = addNames(addNames([]string{"capabilities"}, was["med"]...), "location")
	}
	for _, g := range groups {
		want, okw := tries[g]
		if !okw {
			k.Say("---- " + g + ": not answered (or location not supported), skipped")
			continue
		}
		if sameSet(want, was[g]) {
			k.Say("---- " + g + ": already " + strings.Join(want, ", ") + ", skipped")
			continue
		}
		k.Section(g+": "+strings.Join(want, ", "), func() error {
			r := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": p, g: anyList(want)})
			d := r.Error()
			if d == "" {
				d = "via " + via(r)
			}
			k.Check("the switch took it", r.HTTPOK, d)
			now := sends()[g]
			k.Check("it reads back", now != nil && sameSet(now, want), labkit.JSON(now))
			back := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": p, g: anyList(was[g])})
			label := strings.Join(was[g], ", ")
			if label == "" {
				label = "nothing"
			}
			k.Check("set back to "+label, back.HTTPOK && sameSet(sends()[g], was[g]), back.Error())
			return nil
		})
	}

	k.Section("refused before any SET", func() error {
		x := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": p, "med": []any{"networkPolicy"}})
		k.Check("LLDP-MED without capabilities is refused", !x.HTTPOK, x.Error())
		y := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": p, "med": []any{"capabilities", "extendedPD"}})
		k.Check("an item the port cannot send is refused", !y.HTTPOK, y.Error())
		return nil
	})

	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
