package labtests

import (
	"encoding/hex"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The LLDP-MED location of one front port: a civic address, an ELIN and a
// coordinate (a 16-byte RFC 3825 LCI, 30.2672 N, 97.7431 W, WGS84) each set
// through the app's route, read back byte for byte, read with the app's own
// reader and cleared. Then two the app refuses before any SET: a 3-digit
// ELIN and a 3-letter country. Nothing is saved to startup.
func init() {
	register(Test{Name: "lldp-location", Usage: "[--port=N]", Run: runLldpLocation})
}

// lci is an RFC 3825 LCI: LaRes 6, Latitude 34 (9.25 fixed), LoRes 6,
// Longitude 34, AT 4, AltRes 6, Altitude 30 (22.8 fixed), Datum 8 = 128 bits.
func lci(lat, lon float64) string {
	n := new(big.Int)
	mask34 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 34), big.NewInt(1))
	fx := func(v float64) *big.Int {
		x := big.NewInt(int64(math.Round(v * (1 << 25))))
		return x.And(x, mask34) // two's complement in 34 bits
	}
	put := func(bits uint, v *big.Int) { n.Lsh(n, bits).Or(n, v) }
	put(6, big.NewInt(34))
	put(34, fx(lat))
	put(6, big.NewInt(34))
	put(34, fx(lon))
	put(4, big.NewInt(0))
	put(6, big.NewInt(0))
	put(30, big.NewInt(0))
	put(8, big.NewInt(1))
	s := n.Text(16)
	return strings.Repeat("0", 32-len(s)) + s
}

func runLldpLocation(k *labkit.Kit, a Args) int {
	p := 4
	if n, err := strconv.Atoi(a.Flags["port"]); err == nil {
		p = n
	}
	column := reads.LldpMedLocation + ".2"
	oid := func(sub int) string { return column + "." + strconv.Itoa(p) + "." + strconv.Itoa(sub) }
	// The whole column, empty values left out (a cleared kind may read as
	// an empty string or as no row at all).
	spec := labkit.Spec{Tables: []string{column}}
	locations := func() (labkit.Snapshot, error) {
		s, err := k.Snapshot(spec)
		if err != nil {
			return nil, err
		}
		for o, v := range s {
			if b, ok := v.Value.([]byte); !ok || len(b) == 0 {
				delete(s, o)
			}
		}
		return s, nil
	}
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	before, err := locations()
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	var set []string
	for o := range before {
		set = append(set, strings.TrimPrefix(o, column+"."))
	}
	if len(set) == 0 {
		k.Say("locations set before: none")
	} else {
		k.Say("locations set before: " + strings.Join(set, ", "))
	}

	civic := labkit.M{"country": "US", "city": "Austin", "street": "Main", "number": "12", "floor": "2"}
	// The order the request carries the parts in: a Go map is sent with its keys sorted.
	cb, _ := reads.CivicBytes(civic, []string{"city", "country", "floor", "number", "street"})
	coord := lci(30.2672, -97.7431)
	tries := []struct {
		kind  string
		sub   int
		value any
		hex   string
	}{
		{"civic", 3, civic, hex.EncodeToString(cb)},
		{"elin", 4, "5125550100", hex.EncodeToString([]byte("5125550100"))},
		{"coordinate", 2, coord, coord},
	}
	for _, t := range tries {
		k.Section(t.kind+" on port "+strconv.Itoa(p), func() error {
			r := k.Post("/api/ports/lldp-location", labkit.M{"ifIndex": p, "kind": t.kind, "value": t.value})
			d := r.Error()
			if d == "" {
				d = "via " + via(r)
			}
			k.Check("the switch took it", r.HTTPOK, d)
			now := k.Hex(oid(t.sub))
			k.Check("it reads back byte for byte", now == t.hex, now)
			if rd, done, err := k.Reader(); err == nil {
				app, _ := rd.ReadPorts()
				done()
				row, _ := labkit.J{V: app}.G("lldp", "ports").Find(func(x labkit.J) bool { return x.G("port").I() == p })
				k.Say("the app reads: " + row.G("location", t.kind).String())
			}
			back := k.Post("/api/ports/lldp-location", labkit.M{"ifIndex": p, "kind": t.kind, "value": nil})
			after := k.Hex(oid(t.sub))
			d = back.Error()
			if d == "" {
				d = after
			}
			k.Check("cleared", back.HTTPOK && after == "", d)
			return nil
		})
	}

	k.Section("refused before any SET", func() error {
		x := k.Post("/api/ports/lldp-location", labkit.M{"ifIndex": p, "kind": "elin", "value": "911"})
		k.Check("a 3-digit ELIN is refused", !x.HTTPOK, x.Error())
		y := k.Post("/api/ports/lldp-location", labkit.M{"ifIndex": p, "kind": "civic", "value": labkit.M{"country": "USA"}})
		k.Check("a 3-letter country is refused", !y.HTTPOK, y.Error())
		return nil
	})

	now, err := locations()
	if err != nil {
		k.Restored([]string{err.Error()})
		return k.Finish("", true, "")
	}
	if diffs := labkit.Differences(before, now); len(diffs) > 0 {
		k.Say("putting back: " + strings.Join(diffs, " | "))
		var oids []string
		for _, d := range diffs {
			o, _, _ := strings.Cut(d, ":")
			oids = append(oids, o)
		}
		if refused := k.PutBack(before, oids...); len(refused) > 0 {
			k.Say("refused: " + strings.Join(refused, " | "))
		}
		now, _ = locations()
	}
	k.Restored(labkit.Differences(before, now))
	return k.Finish("", true, "")
}
