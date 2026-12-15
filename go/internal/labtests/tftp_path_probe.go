package labtests

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// tftp-path-probe: why a switch's configuration copy over TFTP does or does
// not reach this PC. Reads the switch's IP interfaces, routes and ARP
// entries, the copy history (with the switch's own error message), then
// asks for the running configuration once and reads the history again.
// The only write is that one copy row, which the copy removes itself.
func init() {
	register(Test{Name: "tftp-path-probe", Run: runTftpPathProbe, Minutes: 5,
		NotInAll: "a read-out for finding why a TFTP copy does not arrive, not a test of the app"})
}

const copyHist = vendor + ".87.4.1"

func ipShow(v any) string {
	switch b := v.(type) {
	case []byte:
		if len(b) == 4 {
			return net.IP(b).String()
		}
	case net.IP:
		return b.String()
	}
	return fmt.Sprint(v)
}

func vbShow(vb labkit.VB) string {
	if b, ok := vb.Value.([]byte); ok && len(b) == 4 && !printable(b) {
		return net.IP(b).String()
	}
	return asShow(vb)
}

// walkCols prints a table's columns side by side, row by row (the index).
func walkCols(k *labkit.Kit, title, entry string, cols map[int]string, order []int, last int) {
	rows := map[string][]string{}
	var idx []string
	for _, c := range order {
		base := fmt.Sprintf("%s.%d.", entry, c)
		vbs, err := k.Walk(strings.TrimSuffix(base, "."))
		if err != nil {
			k.Sayf("%s: %s", title, err.Error())
			return
		}
		for _, vb := range vbs {
			i := strings.TrimPrefix(strings.TrimPrefix(vb.OID, "."), strings.TrimPrefix(base, "."))
			if _, ok := rows[i]; !ok {
				idx = append(idx, i)
			}
			rows[i] = append(rows[i], cols[c]+"="+vbShow(vb))
		}
	}
	if last > 0 && len(idx) > last {
		idx = idx[len(idx)-last:]
	}
	k.Sayf("%s: %d row(s)", title, len(rows))
	for _, i := range idx {
		k.Sayf("  [%s] %s", i, strings.Join(rows[i], " "))
	}
}

func runTftpPathProbe(k *labkit.Kit, a Args) int {
	k.Sayf("switch: %s", textOr(k, "1.3.6.1.2.1.1.1.0"))
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %d (1 = saved, 2 = unsaved changes)", n)
	}
	local, err := cfgcopy.LocalAddressFor(k.Host)
	k.Sayf("address the app gives the switch: %s %v", local, err)

	k.Section("switch IP interfaces", func() error {
		walkCols(k, "ipAddrTable", "1.3.6.1.2.1.4.20.1", map[int]string{1: "addr", 2: "ifIndex", 3: "mask"}, []int{1, 2, 3}, 0)
		return nil
	})
	k.Section("switch routes", func() error {
		walkCols(k, "ipCidrRouteTable", "1.3.6.1.2.1.4.24.4.1", map[int]string{1: "dest", 2: "mask", 4: "nextHop", 5: "ifIndex", 7: "proto"}, []int{1, 2, 4, 5, 7}, 0)
		walkCols(k, "ipRouteTable", "1.3.6.1.2.1.4.21.1", map[int]string{1: "dest", 2: "ifIndex", 7: "nextHop", 11: "mask"}, []int{1, 2, 7, 11}, 0)
		walkCols(k, "inetCidrRouteTable", "1.3.6.1.2.1.4.24.7.1", map[int]string{7: "ifIndex", 9: "proto"}, []int{7, 9}, 0)
		return nil
	})
	k.Section("switch ARP entries", func() error {
		walkCols(k, "ipNetToMediaTable", "1.3.6.1.2.1.4.22.1", map[int]string{2: "mac", 4: "type"}, []int{2, 4}, 0)
		return nil
	})
	hist := func(label string) {
		walkCols(k, label, copyHist, map[int]string{9: "destIP", 11: "file", 14: "state", 18: "error"}, []int{9, 11, 14, 18}, 8)
	}
	k.Section("copy history before", func() error { hist("rlCopyHistoryTable"); return nil })
	k.Section("one running-config copy to this PC", func() error {
		t0 := time.Now()
		text, err := k.FetchConfig("running", 45*time.Second)
		if err != nil {
			k.Sayf("copy failed after %s: %s", time.Since(t0).Round(time.Second), err.Error())
		} else {
			k.Sayf("copy arrived after %s: %d lines", time.Since(t0).Round(time.Second), strings.Count(text, "\n"))
		}
		k.Check("the running configuration arrived over TFTP", err == nil)
		return nil
	})
	k.Section("copy history after", func() error { hist("rlCopyHistoryTable"); return nil })
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %d (1 = saved, 2 = unsaved changes)", n)
	}
	return k.Finish("RESTORED OK", true, "Nothing was changed but one copy row, which the copy removed.")
}
