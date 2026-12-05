package reads

// One part of a module, read on its own when a trap concerns only that part
// (module-collection.js PART_READERS), and the health scalars a module read
// also holds (switch-system.js clockScalars).

var timeScalars = func() []KV {
	want := map[string]bool{}
	for _, k := range []string{"dateTime", "method", "zoneOffset", "zoneCode", "dstMode", "dstStart", "dstEnd", "dstOffset", "dstCode",
		"totalOffset", "zoneName", "clockStatus", "sntpUnicast", "sntpPoll", "sntpAuth", "sntpPort", "sntpSinceSync", "ownStratum"} {
		want[k] = true
	}
	var out []KV
	for _, kv := range systemScalars {
		if want[kv.Name] {
			out = append(out, kv)
		}
	}
	return out
}()

// ReadTime is readTime: the clock and time servers.
func (r *R) ReadTime() (any, error) {
	s, err := r.GetScalars(timeScalars, 15)
	if err != nil {
		return nil, err
	}
	servers, err := r.readServers()
	if err != nil {
		servers = L{}
	}
	synced, err := r.readSynced()
	return timeFrom(s, servers, synced, err == nil), nil
}

// ReadPortSecurity is readPortSecurity: port security alone.
func (r *R) ReadPortSecurity() (any, error) {
	ifs, err := r.PresentPorts()
	if err != nil {
		return nil, err
	}
	return r.readSecurity(ifs)
}

// ClockScalars is clockScalars: the Overview's clock scalars from a System
// read's time. { name: { value, display, oid } }.
func ClockScalars(system any) M {
	sys, _ := system.(M)
	t, _ := sys["time"].(M)
	out := M{}
	if t == nil {
		return out
	}
	for code := 1; code <= 5; code++ {
		if clockStatus[code] == t["clock"] {
			out["rlClockStatus"] = M{"value": code, "display": t["clock"], "oid": sysTime + ".16.0"}
			break
		}
	}
	sn, _ := t["sntp"].(M)
	if u, ok := sn["unicast"]; ok && u != nil {
		on := Truthy(u)
		disp, val := "disabled", 2
		if on {
			disp, val = "enabled", 1
		}
		out["rlSntpUnicastAdminState"] = M{"value": val, "display": disp, "oid": sntp + ".2.0"}
	}
	if v, ok := sn["sinceSyncSec"]; ok && v != nil {
		out["rlSntpTimeSinceLastSync"] = M{"value": v, "display": String(v), "oid": sntp + ".20.0"}
	}
	return out
}
