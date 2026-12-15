package reads

import "strings"

// switch-phonepower.js readPhonePower: the PoE settings and phone network
// policy cards.

var (
	rlPse        = V + ".108.2.1"
	pseT         = "1.3.6.1.2.1.105.1.3.1.1"
	pseNotify    = "1.3.6.1.2.1.105.1.4.1.1"
	medPolicy    = V + ".110.1.2.1.1"
	medVoiceMode = V + ".110.1.2.2.0"
	medAdvert    = "1.0.8802.1.1.2.1.5.1.1.2.1.1"

	poeMode    = map[int]string{0: "port", 5: "class", 6: "max"}
	disconnect = map[int]string{0: "lowest-priority", 1: "next-port"}
	pseOper    = map[int]string{1: "on", 2: "off", 3: "faulty"}
	appOf      = map[int]string{1: "voice", 2: "voiceSignaling", 3: "guestVoice", 4: "guestVoiceSignaling", 5: "softPhoneVoice", 6: "videoconferencing", 7: "streamingVideo", 8: "videoSignaling"}
)

// nameOfOrNil is `v == null ? null : (map[Number(v)] || null)`.
func nameOfOrNil(m map[int]string, v any) any {
	if v == nil {
		return nil
	}
	return NamedOrNil(m, v)
}

// trimmedText is a DisplayString with its trailing NULs (the switch pads
// rlPethMainPseSwVersion to 20 bytes) and spaces dropped; nil when empty.
func trimmedText(v any) any {
	if v == nil {
		return nil
	}
	t := strings.TrimRight(String(v), "\x00 ")
	if t == "" {
		return nil
	}
	return t
}

func (r *R) readPoeMain() (L, error) {
	rl, err := r.WalkColumns(rlPse, []int{2, 3, 4, 5, 6, 7, 8, 9, 10})
	if err != nil {
		return nil, err
	}
	std := byKey(noErr(r.WalkColumns(pseT, []int{2, 3, 4, 5})))
	notify := byKey(noErr(r.WalkColumns(pseNotify, []int{2})))
	out := L{}
	for _, w := range rl {
		c := w.Cols
		if c[4] == nil || Number(c[4]) == 4 {
			continue
		}
		x := colsOr(std, w.Key)
		temp := Num(c[8])
		if f, ok := temp.(float64); ok && f == 32767 {
			temp = nil
		}
		out = append(out, M{
			"group": w.Index[0], "mode": nameOfOrNil(poeMode, c[6]), "disconnect": nameOfOrNil(disconnect, c[7]),
			"legacy": eqOrNil(c[10], 0), "inrushTest": eqOrNil(c[9], 0), "guardBandW": Num(c[5]), "temperatureC": temp,
			"powerW": Num(x[2]), "status": nameOfOrNil(pseOper, x[3]), "usedW": Num(x[4]), "thresholdPct": Num(x[5]),
			// The PoE Properties table's software version and chipset
			// (rlPethMainPseSwVersion, ...HwVersion), and the Traps setting
			// (pethNotificationControlEnable, per group).
			"swVersion": trimmedText(c[2]), "hwVersion": trimmedText(c[3]), "traps": Truth(colsOr(notify, w.Key)[2]),
		})
	}
	return out, nil
}

func (r *R) readPolicies() (L, error) {
	rows, err := r.WalkColumns(medPolicy, []int{2, 3, 4, 5, 6, 7, 9})
	if err != nil {
		return nil, err
	}
	ports := map[string]L{}
	for _, vb := range r.WalkRawAll(medPolicy + ".8") {
		if vb.IsErr() || !strings.HasPrefix(vb.OID, medPolicy+".8.") {
			continue
		}
		b, _ := vb.Value.([]byte)
		ports[vb.OID[len(medPolicy)+3:]] = PortList(b)
	}
	out := L{}
	for _, w := range rows {
		p, ok := ports[w.Key]
		if !ok {
			p = L{}
		}
		out = append(out, M{"number": w.Index[0], "app": nameOfOrNil(appOf, w.Cols[2]), "vlan": Num(w.Cols[3]),
			"priority": Num(w.Cols[4]), "dscp": Num(w.Cols[5]), "unknown": Truth(w.Cols[6]), "tagged": Truth(w.Cols[7]),
			"active": eqOrNil(w.Cols[9], 1), "ports": p})
	}
	return out, nil
}

func (r *R) readAdvertised() (L, error) {
	rows, err := r.WalkColumns(medAdvert, []int{2, 3, 4, 5, 6})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		if len(w.Index) < 2 {
			continue
		}
		port, n, octets := w.Index[0], w.Index[1], w.Index[2:]
		if len(octets) != n {
			continue
		}
		for i, b := range octets {
			for bit := 0; bit < 8; bit++ {
				if b&(0x80>>bit) == 0 {
					continue
				}
				app := appOf[i*8+bit]
				if app == "" {
					app = "unknown"
				}
				out = append(out, M{"port": port, "app": app, "vlan": Num(w.Cols[2]), "priority": Num(w.Cols[3]),
					"dscp": Num(w.Cols[4]), "unknown": Truth(w.Cols[5]), "tagged": Truth(w.Cols[6])})
			}
		}
	}
	return out, nil
}

// ReadPhonePower is readPhonePower.
func (r *R) ReadPhonePower() (any, error) {
	s, err := r.GetScalars([]KV{{"voiceMode", medVoiceMode}}, 0)
	if err != nil {
		s = M{}
	}
	poe, err := r.readPoeMain()
	if err != nil {
		poe = L{}
	}
	pol, err := r.readPolicies()
	if err != nil {
		pol = L{}
	}
	adv, err := r.readAdvertised()
	if err != nil {
		adv = L{}
	}
	return M{"poe": poe, "voiceAuto": eqOrNil(s["voiceMode"], 1), "policies": pol, "advertised": adv}, nil
}
