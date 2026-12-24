package reads

import (
	"sort"
	"strings"
)

// The flash file system.
const (
	flashFileT     = "1.3.6.1.4.1.9.6.1.101.96.2.1" // rlFileEntry
	flashTotalOID  = "1.3.6.1.4.1.9.6.1.101.96.4.0"
	flashFreeOID   = "1.3.6.1.4.1.9.6.1.101.96.5.0"
	usbTotalOID    = "1.3.6.1.4.1.9.6.1.101.96.7.0"
	usbFreeOID     = "1.3.6.1.4.1.9.6.1.101.96.8.0"
	flashColPerm   = 2
	flashColSize   = 3
	flashColDate   = 4
	flashColTime   = 5
	flashColFlash  = 7
	flashColFullNm = 8
)

// charCodes is String.fromCharCode of each arc.
func charCodes(arcs []string) string {
	var b strings.Builder
	for _, a := range arcs {
		b.WriteRune(rune(int(Number(a)) & 0xFFFF))
	}
	return b.String()
}

// latin1Index is Buffer.from(s, 'latin1') joined with dots.
func latin1Index(s string) string {
	var parts []string
	for _, r := range s {
		parts = append(parts, itoa(int(r)&0xFF))
	}
	return strings.Join(parts, ".")
}

// driveOf is the File Directory drive a file is on, from its name or its
// full path (flash://a, usb://a).
func driveOf(names ...string) string {
	for _, n := range names {
		if strings.HasPrefix(strings.ToLower(n), "usb:") {
			return "usb"
		}
	}
	return "flash"
}

// ListFlash is File Directory: the files on flash and on a USB drive in the
// switch (each row says which), and the size and free space of both, in KB
// as the switch gives them. usb is nil with no drive in.
func (r *R) ListFlash() (M, error) {
	cols := []string{}
	for _, c := range []int{flashColSize, flashColDate, flashColTime, flashColFlash, flashColFullNm} {
		cols = append(cols, flashFileT+"."+itoa(c))
	}
	rows, err := r.boundedWalk(cols, 4000, false)
	if err != nil {
		return nil, err
	}
	var order []string
	byName := map[string]M{}
	base := flashFileT + "."
	for _, vb := range rows {
		if !strings.HasPrefix(vb.OID, base) {
			continue
		}
		tail := strings.Split(vb.OID[len(base):], ".")
		col := Number(tail[0])
		name := charCodes(tail[1:])
		if name == "" {
			continue
		}
		f, ok := byName[name]
		if !ok {
			f = M{"name": name}
			byName[name] = f
			order = append(order, name)
		}
		switch col {
		case flashColSize:
			f["size"] = vb.Value
		case flashColDate:
			f["date"] = vb.Value
		case flashColTime:
			f["time"] = vb.Value
		case flashColFlash:
			f["flashSize"] = vb.Value
		case flashColFullNm:
			f["fullName"] = vb.Value
		}
	}
	// The permission BITS, read raw so the bits survive (LSB-first on this
	// firmware: write is bit 1, dir is bit 3).
	for i := 0; i < len(order); i += 10 {
		slice := order[i:min(len(order), i+10)]
		oids := make([]string, len(slice))
		for k, nm := range slice {
			oids[k] = flashFileT + "." + itoa(flashColPerm) + "." + latin1Index(nm)
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			continue
		}
		for k, vb := range vbs {
			if k >= len(slice) || vb.IsErr() {
				continue
			}
			b0 := 0
			switch v := vb.Value.(type) {
			case []byte:
				if len(v) > 0 {
					b0 = int(v[0])
				}
			case int:
				b0 = v
			case int64:
				b0 = int(v)
			case uint:
				b0 = int(v)
			case uint32:
				b0 = int(v)
			case uint64:
				b0 = int(v)
			}
			f := byName[slice[k]]
			f["writable"] = b0&(1<<1) != 0
			f["isDir"] = b0&(1<<3) != 0
			f["permByte"] = b0
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return LocaleCompare(order[i], order[j]) < 0 })
	files := L{}
	for _, nm := range order {
		files = append(files, byName[nm])
	}
	usbFiles := false
	for _, nm := range order {
		f := byName[nm]
		f["drive"] = driveOf(nm, String(f["fullName"]))
		usbFiles = usbFiles || f["drive"] == "usb"
	}
	var flash, usb any
	if vbs, err := r.GetChunk([]string{flashTotalOID, flashFreeOID, usbTotalOID, usbFreeOID}); err == nil {
		num := func(k int) any {
			if k >= len(vbs) || vbs[k].IsErr() {
				return nil
			}
			return jnum(Number(vbs[k].Value))
		}
		flash = M{"total": num(0), "free": num(1)}
		// No drive in reads 0 of 0.
		if t := Number(num(2)); t > 0 || usbFiles {
			usb = M{"total": num(2), "free": num(3)}
		}
	}
	// File Directory's Auto Mirror Configuration (rlCopyMirrorEnable:
	// 1 on, 2 off): the switch copies startup to a mirror copy by itself.
	var mirror any
	if v := r.GetInt(copyMirrorOID); v != nil {
		mirror = Number(v) == 1
	}
	return M{"ok": true, "files": files, "flash": flash, "usb": usb, "autoMirror": mirror}, nil
}

const copyMirrorOID = V + ".87.13.1.0"

// SetAutoMirror is File Directory's Auto Mirror Configuration.
func (r *R) SetAutoMirror(on any) (M, error) {
	want := Truthy(on)
	v := 2
	if want {
		v = 1
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{{I(copyMirrorOID, v)}}}}, func() (bool, error) {
		return int(Number(r.GetInt(copyMirrorOID))) == v, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["autoMirror"] = want
	return out, nil
}
