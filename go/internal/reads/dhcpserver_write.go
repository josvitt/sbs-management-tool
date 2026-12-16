package reads

import (
	"bytes"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

// The DHCP Server pages', Option 82 Settings' and UDP Relay/IP Helper's
// writes (dhcpserver.go). Every one is read back before it counts, and a
// change of two rows (a pool and its options) leaves nothing half made.

var (
	dsrvNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	dsrvHexRe  = regexp.MustCompile(`^(?:[0-9a-fA-F]{2}){2,32}$`)
)

// dsrvIP is an IPv4 address, or an error naming the field.
func dsrvIP(v any, what string) (string, error) {
	ip, err := checkRelayIP(v)
	if err != nil {
		return "", Fail(what + " must be an IPv4 address like 192.0.2.10.")
	}
	return ip, nil
}

func ip4(s string) uint32 {
	var n uint32
	for _, p := range strings.Split(s, ".") {
		x, _ := strconv.Atoi(p)
		n = n<<8 | uint32(x)
	}
	return n
}

func ip4Text(n uint32) string {
	return strconv.Itoa(int(n>>24)) + "." + strconv.Itoa(int(n>>16&255)) + "." + strconv.Itoa(int(n>>8&255)) + "." + strconv.Itoa(int(n&255))
}

// dsrvMask is a network mask of 8 to 30 bits.
func dsrvMask(v any) (string, error) {
	d := dottedRe.FindStringSubmatch(jsTrim(strOr(v)))
	if d == nil {
		return "", Fail("The mask must be like 255.255.255.0.")
	}
	var a [4]int
	for i := range a {
		if a[i], _ = strconv.Atoi(d[i+1]); a[i] > 255 {
			return "", Fail("The mask must be like 255.255.255.0.")
		}
	}
	m := joinInts(a[:], ".")
	n := ip4(m)
	bits := 0
	for n&0x80000000 != 0 {
		bits++
		n <<= 1
	}
	if n != 0 || bits < 8 || bits > 30 {
		return "", Fail("The mask must be from 255.0.0.0 to 255.255.255.252.")
	}
	return m, nil
}

func dsrvName(v any, what string) (string, error) {
	n := strings.TrimSpace(jsOrEmpty(v))
	if !dsrvNameRe.MatchString(n) {
		return "", Fail(what + " must be 1 to 32 letters, digits, dots, dashes or underscores.")
	}
	return n, nil
}

// dsrvText is an optional text field of at most max characters.
func dsrvText(v any, what string, max int) (string, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	if len(s) > max {
		return "", Fail(what + " must be at most " + strconv.Itoa(max) + " characters.")
	}
	for _, c := range s {
		if c < 0x20 || c > 0x7e {
			return "", Fail(what + " must be plain letters, digits and punctuation.")
		}
	}
	return s, nil
}

// dsrvOptIP is an optional address: "" when not given.
func dsrvOptIP(v any, what string) (string, error) {
	if strings.TrimSpace(jsOrEmpty(v)) == "" {
		return "", nil
	}
	return dsrvIP(v, what)
}

// confRow is the options a pool or host hands out, as rlDhcpSrvConfParams
// columns.
func confRow(b map[string]any) (map[int]SetVBAlias, error) {
	cols := map[int]SetVBAlias{}
	router := strings.ToLower(jsOrEmpty(b["router"]))
	switch router {
	case "", "auto":
		cols[5], cols[15] = OCT("5", ""), I("15", 1)
	case "disable":
		cols[5], cols[15] = OCT("5", ""), I("15", 2)
	case "user":
		ip, err := dsrvIP(b["routerIp"], "The default router")
		if err != nil {
			return nil, err
		}
		cols[5], cols[15] = OCT("5", ip), I("15", 2)
	default:
		return nil, Fail("The default router must be auto, disable or user.")
	}
	for _, f := range []struct {
		col        int
		key, words string
	}{{7, "dns", "The DNS server"}, {9, "netbios", "The NetBIOS WINS server"}, {6, "timeServer", "The SNTP server"}} {
		ip, err := dsrvOptIP(b[f.key], f.words)
		if err != nil {
			return nil, err
		}
		cols[f.col] = OCT(strconv.Itoa(f.col), ip)
	}
	next, err := dsrvOptIP(b["nextServer"], "The file server")
	if err != nil {
		return nil, err
	}
	if next == "" {
		next = "0.0.0.0"
	}
	cols[2] = ipVB("2", next)
	for _, f := range []struct {
		col        int
		key, words string
		max        int
	}{{8, "domain", "The domain name", 32}, {3, "nextServerName", "The file server host name", 64}, {4, "bootfile", "The configuration file name", 128}} {
		s, err := dsrvText(b[f.key], f.words, f.max)
		if err != nil {
			return nil, err
		}
		cols[f.col] = OCT(strconv.Itoa(f.col), s)
	}
	node := map[string]int{"": 8, "hybrid": 8, "mixed": 4, "peer-to-peer": 2, "broadcast": 1}[strings.ToLower(jsOrEmpty(b["nodeType"]))]
	if node == 0 {
		return nil, Fail("The NetBIOS node type must be hybrid, mixed, peer-to-peer or broadcast.")
	}
	cols[10] = I("10", node)
	return cols, nil
}

// confVBs are the conf params columns for the row named ix, in column order.
func confVBs(cols map[int]SetVBAlias, ix string) []SetVBAlias {
	var out []SetVBAlias
	for _, c := range []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 15} {
		if v, ok := cols[c]; ok {
			v.OID = dsrvConf + "." + strconv.Itoa(c) + "." + ix
			out = append(out, v)
		}
	}
	return out
}

// confReadsBack says whether the conf params row reads as written.
func (r *R) confReadsBack(cols map[int]SetVBAlias, ix string) bool {
	if !r.RowStatusIs(dsrvConf+".14."+ix, RowActive) {
		return false
	}
	want := Text(cols[5].Value)
	got := r.GetOne(dsrvConf + ".5." + ix)
	return got != nil && Text(got.Value) == want
}

// ensureConf makes the conf params row named name when there is none, on
// its own: the switch takes the options (routers above all) only once the
// pool or host they belong to exists ("Pool name ... is not exist"). It
// says whether it made the row.
func (r *R) ensureConf(name string) (bool, error) {
	status := dsrvConf + ".14." + NameIndex(name)
	if r.RowStatusIs(status, RowActive) {
		return false, nil
	}
	_, err := r.TryForms([]Form{{"createAndGo", [][]SetVBAlias{{I(status, RowCreateAndGo)}}}},
		func() (bool, error) { return r.RowStatusIs(status, RowActive), nil }, r.UndoPDU(I(status, RowDestroy)), false)
	return err == nil, err
}

// applyConf sets the options of the conf params row named name, once its
// pool or host exists.
func (r *R) applyConf(name string, cols map[int]SetVBAlias) (Tried, error) {
	ix := NameIndex(name)
	vbs := confVBs(cols, ix)
	return r.TryForms([]Form{{"the options together", [][]SetVBAlias{vbs}}, {"one option a request", splitVBs(vbs)}},
		func() (bool, error) { return r.confReadsBack(cols, ix), nil }, nil, false)
}

func splitVBs(vbs []SetVBAlias) [][]SetVBAlias {
	out := make([][]SetVBAlias, len(vbs))
	for i, v := range vbs {
		out[i] = []SetVBAlias{v}
	}
	return out
}

// SetDhcpServerEnabled turns the DHCP server on or off.
func (r *R) SetDhcpServerEnabled(on bool) (M, error) {
	t, err := r.TryForms([]Form{{"DHCP server status", [][]SetVBAlias{{I(dsrvEnable, tv(on))}}}}, func() (bool, error) {
		return IntIs(r.Int(dsrvEnable), float64(tv(on))), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["enabled"] = on
	return out, nil
}

// SetDhcpPool adds a network pool, or changes one (change): its range,
// mask, lease (null or missing is infinite) and the options it hands out.
func (r *R) SetDhcpPool(b map[string]any, change bool) (M, error) {
	name, err := dsrvName(b["name"], "The pool name")
	if err != nil {
		return nil, err
	}
	mask, err := dsrvMask(b["mask"])
	if err != nil {
		return nil, err
	}
	m := ip4(mask)
	var net uint32
	if s := strings.TrimSpace(jsOrEmpty(b["subnet"])); s != "" {
		sub, err := dsrvIP(s, "The subnet")
		if err != nil {
			return nil, err
		}
		net = ip4(sub) & m
	}
	var start, end string
	if strings.TrimSpace(jsOrEmpty(b["start"])) == "" && strings.TrimSpace(jsOrEmpty(b["end"])) == "" {
		if net == 0 {
			return nil, Fail("Give the subnet, or the pool's first and last address.")
		}
		start, end = ip4Text(net+1), ip4Text(net|^m-1)
	} else {
		if start, err = dsrvIP(b["start"], "The address pool start"); err != nil {
			return nil, err
		}
		if end, err = dsrvIP(b["end"], "The address pool end"); err != nil {
			return nil, err
		}
	}
	if net == 0 {
		net = ip4(start) & m
	}
	if ip4(start)&m != net || ip4(end)&m != net {
		return nil, Fail("The pool's first and last address must be in the subnet " + ip4Text(net) + ".")
	}
	if ip4(end) < ip4(start) {
		return nil, Fail("The address pool end must not come before its start.")
	}
	if ip4(start) == net || ip4(end) == net|^m {
		return nil, Fail("The pool must not hold the subnet's own address or its broadcast address.")
	}
	lease := dsrvInfinite
	if v := b["lease"]; v != nil {
		n := Number(v)
		if !isWhole(n) || n < 60 || n > 99999*86400 {
			return nil, Fail("The lease must be at least a minute, at most 99999 days.")
		}
		lease = int(n)
	}
	cols, err := confRow(b)
	if err != nil {
		return nil, err
	}
	ix := NameIndex(name)
	status := dsrvDynamic + ".10." + ix
	exists := r.RowStatusIs(status, RowActive)
	if change && !exists {
		return nil, Fail("There is no network pool " + name + ".")
	}
	if !change && exists {
		return nil, Fail("There is already a network pool " + name + ".")
	}
	made, err := r.ensureConf(name)
	if err != nil {
		return nil, Fail("The pool's options: " + err.Error())
	}
	rangeVBs := []SetVBAlias{ipVB(dsrvDynamic+".2."+ix, start), ipVB(dsrvDynamic+".3."+ix, end), ipVB(dsrvDynamic+".4."+ix, mask),
		G(dsrvDynamic+".5."+ix, lease), OCT(dsrvDynamic+".9."+ix, name)}
	readsBack := func() (bool, error) {
		vb := r.GetOne(dsrvDynamic + ".2." + ix)
		return r.RowStatusIs(status, RowActive) && vb != nil && ipText(vb.Value) == start && IntIs(r.Int(dsrvDynamic+".5."+ix), float64(lease)), nil
	}
	var t Tried
	if exists {
		t, err = r.TryForms([]Form{{"the range together", [][]SetVBAlias{rangeVBs}}}, readsBack, nil, false)
	} else {
		t, err = r.TryForms([]Form{
			{"createAndGo with the range", [][]SetVBAlias{append([]SetVBAlias{I(status, RowCreateAndGo)}, rangeVBs...)}},
			{"createAndGo with the range, no options name", [][]SetVBAlias{append([]SetVBAlias{I(status, RowCreateAndGo)}, rangeVBs[:4]...)}},
		}, readsBack, r.UndoPDU(I(status, RowDestroy)), false)
	}
	if err != nil {
		if made {
			_ = r.SetVarbinds(I(dsrvConf+".14."+ix, RowDestroy))
		}
		return nil, err
	}
	conf, err := r.applyConf(name, cols)
	if err != nil {
		if !exists {
			// Nothing half made: the new pool goes with its options row.
			_ = r.SetVarbinds(I(status, RowDestroy))
			_ = r.SetVarbinds(I(dsrvConf+".14."+ix, RowDestroy))
		}
		return nil, Fail("The pool's options: " + err.Error())
	}
	out := t.M()
	out["name"], out["start"], out["end"], out["optionsVia"] = name, start, end, conf.Via
	return out, nil
}

// DeleteDhcpPool deletes a network pool and its options.
func (r *R) DeleteDhcpPool(name any) (M, error) {
	n, err := dsrvName(name, "The pool name")
	if err != nil {
		return nil, err
	}
	ix := NameIndex(n)
	status := dsrvDynamic + ".10." + ix
	if !r.RowStatusIs(status, RowActive) {
		return nil, Fail("There is no network pool " + n + ".")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}}, func() (bool, error) {
		return r.Int(status) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	r.dropOwnRows(n)
	out := t.M()
	out["name"] = n
	return out, nil
}

// dropOwnRows takes out a deleted pool's or host's conf params row and its
// options, when the switch did not take them out with it.
func (r *R) dropOwnRows(name string) {
	ix := NameIndex(name)
	for _, w := range r.looseRows(dsrvOption, 6, []int{6}) {
		if len(w.Index) > 1 && dsrvIndexName(w.Index[:len(w.Index)-1]) == name {
			_ = r.SetVarbinds(I(dsrvOption+".6."+w.Key, RowDestroy))
		}
	}
	if r.Int(dsrvConf+".14."+ix) != nil {
		_ = r.SetVarbinds(I(dsrvConf+".14."+ix, RowDestroy))
	}
}

// excludedIndex is the row an excluded range is in: the switch names it
// after its first and last address.
func excludedRows(r *R) map[string]string {
	out := map[string]string{}
	for _, w := range r.looseRows(dsrvDynamic, 10, []int{2, 3, 5}) {
		if from, to, ok := excludedOf(w); ok {
			out[from+"-"+to] = w.Key
		}
	}
	return out
}

func excludedRange(b map[string]any) (string, string, error) {
	start, err := dsrvIP(b["start"], "The start IP address")
	if err != nil {
		return "", "", err
	}
	end := start
	if strings.TrimSpace(jsOrEmpty(b["end"])) != "" {
		if end, err = dsrvIP(b["end"], "The end IP address"); err != nil {
			return "", "", err
		}
	}
	if ip4(end) < ip4(start) {
		return "", "", Fail("The end IP address must not come before the start.")
	}
	return start, end, nil
}

// AddDhcpExcluded keeps a range of addresses out of every pool.
func (r *R) AddDhcpExcluded(b map[string]any) (M, error) {
	start, end, err := excludedRange(b)
	if err != nil {
		return nil, err
	}
	if _, ok := excludedRows(r)[start+"-"+end]; ok {
		return nil, Fail("That range is already excluded.")
	}
	// The switch names an excluded range's row after it ("first-last"), as
	// its own configuration lines do.
	name := start + "-" + end
	ix := NameIndex(name)
	status := dsrvDynamic + ".10." + ix
	t, err := r.TryForms([]Form{{"createAndGo with lease 0", [][]SetVBAlias{{I(status, RowCreateAndGo), ipVB(dsrvDynamic+".2."+ix, start),
		ipVB(dsrvDynamic+".3."+ix, end), ipVB(dsrvDynamic+".4."+ix, "255.255.255.255"), G(dsrvDynamic+".5."+ix, 0)}}}},
		func() (bool, error) { _, ok := excludedRows(r)[start+"-"+end]; return ok, nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["start"], out["end"] = start, end
	return out, nil
}

// DeleteDhcpExcluded lets a range of addresses be handed out again.
func (r *R) DeleteDhcpExcluded(b map[string]any) (M, error) {
	start, end, err := excludedRange(b)
	if err != nil {
		return nil, err
	}
	key, ok := excludedRows(r)[start+"-"+end]
	if !ok {
		return nil, Fail("That range is not excluded.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(dsrvDynamic+".10."+key, RowDestroy)}}}}, func() (bool, error) {
		_, still := excludedRows(r)[start+"-"+end]
		return !still, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["start"], out["end"] = start, end
	return out, nil
}

// hostID is a static host's identifier: a MAC address (type 1) or a client
// identifier of 2 to 32 bytes in hex (type 2).
func hostID(b map[string]any) ([]byte, int, error) {
	if strings.ToLower(jsOrEmpty(b["idType"])) == "mac" {
		mac, err := secCheckMac(b["id"])
		return mac, 1, err
	}
	h := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.TrimSpace(jsOrEmpty(b["id"])))
	if !dsrvHexRe.MatchString(h) {
		return nil, 0, Fail("The client identifier must be 2 to 32 pairs of hexadecimal characters.")
	}
	id, _ := hex.DecodeString(h)
	return id, 2, nil
}

// hostRow is the static host named name: its address row's index, or "".
func (r *R) hostRow(name string) string {
	for _, w := range r.looseRows(dsrvIPAddr, 10, []int{6, 8}) {
		if Number(w.Cols[6]) == 1 && Text(w.Cols[8]) == name {
			return w.Key
		}
	}
	return ""
}

// SetDhcpHost adds a static host, or changes one (change): the address,
// mask and identifier a device always gets, and the options it gets.
func (r *R) SetDhcpHost(b map[string]any, change bool) (M, error) {
	name, err := dsrvName(b["name"], "The host name")
	if err != nil {
		return nil, err
	}
	ip, err := dsrvIP(b["ip"], "The IP address")
	if err != nil {
		return nil, err
	}
	mask, err := dsrvMask(b["mask"])
	if err != nil {
		return nil, err
	}
	if n, m := ip4(ip), ip4(mask); n&^m == 0 || n|m == 0xFFFFFFFF {
		return nil, Fail("The IP address must be a host address, not the subnet's own or its broadcast address.")
	}
	id, idType, err := hostID(b)
	if err != nil {
		return nil, err
	}
	client, err := dsrvText(b["clientName"], "The client name", 32)
	if err != nil {
		return nil, err
	}
	cols, err := confRow(b)
	if err != nil {
		return nil, err
	}
	old := r.hostRow(name)
	if change && old == "" {
		return nil, Fail("There is no static host " + name + ".")
	}
	if !change && old != "" {
		return nil, Fail("There is already a static host " + name + ".")
	}
	if old != ip && r.Int(dsrvIPAddr+".10."+ip) != nil {
		return nil, Fail("The address " + ip + " is already bound; free it on Address Binding first.")
	}
	made, err := r.ensureConf(name)
	if err != nil {
		return nil, Fail("The host's options: " + err.Error())
	}
	status := dsrvIPAddr + ".10." + ip
	vbs := []SetVBAlias{ipVB(dsrvIPAddr+".2."+ip, mask), OCT(dsrvIPAddr+".3."+ip, id), I(dsrvIPAddr+".4."+ip, idType), OCT(dsrvIPAddr+".5."+ip, client),
		I(dsrvIPAddr+".6."+ip, 1), OCT(dsrvIPAddr+".8."+ip, name), OCT(dsrvIPAddr+".9."+ip, name)}
	readsBack := func() (bool, error) {
		id3 := r.GetOne(dsrvIPAddr + ".3." + ip)
		return r.RowStatusIs(status, RowActive) && IntIs(r.Int(dsrvIPAddr+".6."+ip), 1) && id3 != nil && bytes.Equal(BytesOf(id3.Value), id), nil
	}
	var t Tried
	if old == ip {
		t, err = r.TryForms([]Form{{"the host together", [][]SetVBAlias{vbs[:4]}}}, readsBack, nil, false)
	} else {
		// The address is the row's index: a new row first, then the old one
		// goes. .253 (4.1.9.92) refuses a second row with the host's name
		// ("DHCP pool name is in use", 16 Dec 2026), so then the old row goes
		// first and, if the new one is refused, comes back as it was.
		create := append([]SetVBAlias{I(status, RowCreateAndGo)}, vbs...)
		forms := []Form{{"createAndGo with the host", [][]SetVBAlias{create}}}
		var restoreOld []SetVBAlias
		if old != "" {
			restoreOld = r.hostRowAgain(old)
			if restoreOld != nil {
				forms = append(forms, Form{"the old address out first, then createAndGo with the host",
					[][]SetVBAlias{{I(dsrvIPAddr+".10."+old, RowDestroy)}, create}})
			}
		}
		undo := func() {
			_ = r.SetVarbinds(I(status, RowDestroy))
			if restoreOld != nil && r.Int(dsrvIPAddr+".10."+old) == nil {
				_ = r.SetVarbinds(restoreOld...)
			}
		}
		t, err = r.TryForms(forms, readsBack, undo, false)
		if err == nil && old != "" && r.Int(dsrvIPAddr+".10."+old) != nil {
			_ = r.SetVarbinds(I(dsrvIPAddr+".10."+old, RowDestroy))
		}
	}
	if err != nil {
		if made {
			_ = r.SetVarbinds(I(dsrvConf+".14."+NameIndex(name), RowDestroy))
		}
		return nil, err
	}
	if _, err := r.ensureConf(name); err != nil {
		return nil, Fail("The host's options: " + err.Error())
	}
	conf, err := r.applyConf(name, cols)
	if err != nil {
		if old == "" {
			_ = r.SetVarbinds(I(status, RowDestroy))
			_ = r.SetVarbinds(I(dsrvConf+".14."+NameIndex(name), RowDestroy))
		}
		return nil, Fail("The host's options: " + err.Error())
	}
	out := t.M()
	out["name"], out["ip"], out["optionsVia"] = name, ip, conf.Via
	return out, nil
}

// hostRowAgain is the createAndGo PDU that makes a static host's row at ip
// again with the columns it has now, or nil when they can't all be read.
func (r *R) hostRowAgain(ip string) []SetVBAlias {
	col := func(c int) *VB { return r.GetOne(dsrvIPAddr + "." + strconv.Itoa(c) + "." + ip) }
	mask, id, idType, client, name := col(2), col(3), col(4), col(5), col(8)
	if mask == nil || id == nil || idType == nil || name == nil {
		return nil
	}
	m, _ := ipOf(mask.Value).(string)
	if m == "" {
		return nil
	}
	var cl []byte
	if client != nil {
		cl = BytesOf(client.Value)
	}
	n := BytesOf(name.Value)
	return []SetVBAlias{I(dsrvIPAddr+".10."+ip, RowCreateAndGo), ipVB(dsrvIPAddr+".2."+ip, m), OCT(dsrvIPAddr+".3."+ip, BytesOf(id.Value)),
		I(dsrvIPAddr+".4."+ip, int(Number(idType.Value))), OCT(dsrvIPAddr+".5."+ip, cl), I(dsrvIPAddr+".6."+ip, 1),
		OCT(dsrvIPAddr+".8."+ip, n), OCT(dsrvIPAddr+".9."+ip, n)}
}

// DeleteDhcpHost deletes a static host and its options.
func (r *R) DeleteDhcpHost(name any) (M, error) {
	n, err := dsrvName(name, "The host name")
	if err != nil {
		return nil, err
	}
	key := r.hostRow(n)
	if key == "" {
		return nil, Fail("There is no static host " + n + ".")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(dsrvIPAddr+".10."+key, RowDestroy)}}}}, func() (bool, error) {
		return r.hostRow(n) == "", nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	r.dropOwnRows(n)
	out := t.M()
	out["name"] = n
	return out, nil
}

// DeleteDhcpBinding frees an address the server handed out.
func (r *R) DeleteDhcpBinding(ip any) (M, error) {
	a, err := dsrvIP(ip, "The IP address")
	if err != nil {
		return nil, err
	}
	status := dsrvIPAddr + ".10." + a
	if r.Int(status) == nil {
		return nil, Fail("The address " + a + " is not bound.")
	}
	if IntIs(r.Int(dsrvIPAddr+".6."+a), 1) {
		return nil, Fail("The address " + a + " belongs to a static host; delete it on Static Hosts.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}}, func() (bool, error) { return r.Int(status) == nil, nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ip"] = a
	return out, nil
}

var dsrvOptTypeNums = map[string]int{"boolean": 1, "integer": 2, "ascii": 3, "ip": 4, "hex": 5, "ip-list": 6}

// optionValue checks an option's value for its type and gives it as the
// switch keeps it.
func optionValue(typ string, v any) (string, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	switch typ {
	case "boolean":
		switch strings.ToLower(s) {
		case "true", "false":
			return strings.ToLower(s), nil
		}
		return "", Fail("A boolean option's value must be true or false.")
	case "integer":
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return "", Fail("An integer option's value must be a whole number from 0 to 4294967295.")
		}
		return strconv.FormatUint(n, 10), nil
	case "ip":
		return dsrvIP(s, "An IP address option's value")
	case "ip-list":
		var out []string
		for _, f := range strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == ';' || c == ' ' }) {
			ip, err := dsrvIP(f, "Each address in the list")
			if err != nil {
				return "", err
			}
			out = append(out, ip)
		}
		if len(out) == 0 {
			return "", Fail("Give at least one address.")
		}
		return strings.Join(out, ","), nil
	case "hex":
		h := strings.NewReplacer(":", "", " ", "", ".", "").Replace(s)
		if !regexp.MustCompile(`^(?:[0-9a-fA-F]{2})+$`).MatchString(h) || len(h) > 160 {
			return "", Fail("A hexadecimal option's value must be pairs of hexadecimal characters, at most 80 bytes.")
		}
		return strings.ToLower(h), nil
	}
	return dsrvText(s, "The value", 160)
}

func optionKey(b map[string]any) (string, int, error) {
	pool, err := dsrvName(b["pool"], "The pool name")
	if err != nil {
		return "", 0, err
	}
	n := Number(b["code"])
	if !isWhole(n) || n < 0 || n > 255 {
		return "", 0, Fail("The option code must be a whole number from 0 to 255.")
	}
	return pool, int(n), nil
}

// AddDhcpOption adds an option a pool or static host hands out.
func (r *R) AddDhcpOption(b map[string]any) (M, error) {
	pool, code, err := optionKey(b)
	if err != nil {
		return nil, err
	}
	typ := strings.ToLower(jsOrEmpty(b["type"]))
	tn, ok := dsrvOptTypeNums[typ]
	if !ok {
		return nil, Fail("The option type must be boolean, integer, ascii, ip, ip-list or hex.")
	}
	if want, ok := dsrvCodeTypes[code]; ok && want != tn {
		return nil, Fail("Option " + strconv.Itoa(code) + " must be of type " + dsrvOptTypes[want] + " on this switch.")
	}
	val, err := optionValue(typ, b["value"])
	if err != nil {
		return nil, err
	}
	desc, err := dsrvText(b["description"], "The description", 160)
	if err != nil {
		return nil, err
	}
	if !r.RowStatusIs(dsrvConf+".14."+NameIndex(pool), RowActive) && r.hostRow(pool) == "" && !r.RowStatusIs(dsrvDynamic+".10."+NameIndex(pool), RowActive) {
		return nil, Fail("There is no pool or static host " + pool + ".")
	}
	ix := NameIndex(pool) + "." + strconv.Itoa(code)
	status := dsrvOption + ".6." + ix
	if r.Int(status) != nil {
		return nil, Fail(pool + " already has option " + strconv.Itoa(code) + ".")
	}
	vbs := []SetVBAlias{I(dsrvOption+".3."+ix, tn), OCT(dsrvOption+".4."+ix, val), OCT(dsrvOption+".5."+ix, desc)}
	t, err := r.TryForms([]Form{
		{"createAndGo with the option", [][]SetVBAlias{append([]SetVBAlias{I(status, RowCreateAndGo)}, vbs...)}},
		{"createAndWait, the option, active", [][]SetVBAlias{{I(status, RowCreateAndWait)}, vbs, {I(status, RowActive)}}},
	}, func() (bool, error) { return r.RowStatusIs(status, RowActive), nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["pool"], out["code"], out["value"] = pool, code, val
	return out, nil
}

// DeleteDhcpOption deletes an option of a pool or static host.
func (r *R) DeleteDhcpOption(b map[string]any) (M, error) {
	pool, code, err := optionKey(b)
	if err != nil {
		return nil, err
	}
	status := dsrvOption + ".6." + NameIndex(pool) + "." + strconv.Itoa(code)
	if r.Int(status) == nil {
		return nil, Fail(pool + " has no option " + strconv.Itoa(code) + ".")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}}, func() (bool, error) { return r.Int(status) == nil, nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["pool"], out["code"] = pool, code
	return out, nil
}

// relayIndex is a UDP relay row's index: port, source interface
// (255.255.255.255 for all, as the switch's own rows have it), destination.
func relayIndex(b map[string]any) (string, M, error) {
	n := Number(b["port"])
	if !isWhole(n) || n < 1 || n > 65535 {
		return "", nil, Fail("The UDP destination port must be a whole number from 1 to 65535.")
	}
	src := strings.TrimSpace(jsOrEmpty(b["source"]))
	if src == "" || strings.EqualFold(src, "all") || src == "0.0.0.0" || src == relayAll {
		src = relayAll
	} else {
		s, err := checkRelayIP(src)
		if err != nil {
			return "", nil, Fail("The source IP interface must be all or one of the switch's IPv4 addresses.")
		}
		src = s
	}
	dst, err := checkRelayIP(b["destination"])
	if err != nil {
		return "", nil, Fail("The destination IP address must be a single host address like 192.0.2.10.")
	}
	return strconv.Itoa(int(n)) + "." + src + "." + dst, M{"port": int(n), "source": src, "destination": dst}, nil
}

// AddUdpRelay sends a UDP port's broadcasts on to an address.
func (r *R) AddUdpRelay(b map[string]any) (M, error) {
	ix, out, err := relayIndex(b)
	if err != nil {
		return nil, err
	}
	if out["port"] == 67 || out["port"] == 68 {
		return nil, Fail("DHCP (ports 67 and 68) is relayed by DHCP Relay, not here.")
	}
	status := udpRelay + ".4." + ix
	if r.Int(status) != nil {
		return nil, Fail("That relay is already there.")
	}
	t, err := r.TryForms([]Form{
		// The switch wants rsUdpRelayUserInfo in the same request ("Incompleteness error").
		{"createAndGo with user info 0", [][]SetVBAlias{{I(status, RowCreateAndGo), I(udpRelay+".5."+ix, 0)}}},
	}, func() (bool, error) { return r.RowStatusIs(status, RowActive), nil }, r.UndoPDU(I(status, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// DeleteUdpRelay stops relaying a UDP port's broadcasts to an address.
func (r *R) DeleteUdpRelay(b map[string]any) (M, error) {
	ix, out, err := relayIndex(b)
	if err != nil {
		return nil, err
	}
	status := udpRelay + ".4." + ix
	if r.Int(status) == nil {
		return nil, Fail("There is no such relay.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}}, func() (bool, error) { return r.Int(status) == nil, nil }, nil, false)
	if err != nil {
		return nil, err
	}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// SetOption82 sets option 82 insertion, the numeric token format and the
// Circuit-ID and Remote-ID templates ("" is the switch's default). Only the
// fields given change.
func (r *R) SetOption82(b map[string]any) (M, error) {
	out := M{"refused": L{}}
	changed := false
	one := func(what, oid string, vb SetVBAlias, ok func() bool) error {
		t, err := r.TryForms([]Form{{what, [][]SetVBAlias{{vb}}}}, func() (bool, error) { return ok(), nil }, nil, false)
		if err != nil {
			return Fail(what + ": " + err.Error())
		}
		out["via"] = t.Via
		changed = true
		return nil
	}
	if v, ok := b["insertion"]; ok && v != nil {
		on := Truthy(v)
		if err := one("option 82 insertion", o82Insertion, I(o82Insertion, tv(on)), func() bool { return IntIs(r.Int(o82Insertion), float64(tv(on))) }); err != nil {
			return nil, err
		}
		out["insertion"] = on
	}
	if v, ok := b["tokenFormat"]; ok && v != nil {
		f := map[string]int{"hex": 1, "ascii": 2}[strings.ToLower(jsOrEmpty(v))]
		if f == 0 {
			return nil, Fail("The numeric token format must be hex or ascii.")
		}
		oid := o82Sub + ".6.1"
		if err := one("numeric token format", oid, I(oid, f), func() bool { return IntIs(r.Int(oid), float64(f)) }); err != nil {
			return nil, err
		}
		out["tokenFormat"] = jsOrEmpty(v)
	}
	for _, f := range []struct{ key, words, oid string }{{"circuitId", "Circuit-ID template", o82Sub + ".3.1"}, {"remoteId", "Remote-ID template", o82Sub + ".5.1"}} {
		v, ok := b[f.key]
		if !ok || v == nil {
			continue
		}
		s := jsOrEmpty(v)
		if len(s) > 160 {
			return nil, Fail("The " + f.words + " must be at most 160 characters.")
		}
		oid := f.oid
		if err := one(f.words, oid, OCT(oid, s), func() bool { vb := r.GetOne(oid); return vb != nil && Text(vb.Value) == strings.TrimSpace(s) }); err != nil {
			return nil, err
		}
		out[f.key] = s
	}
	if !changed {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}
