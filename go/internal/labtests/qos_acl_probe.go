package labtests

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// qos-acl-probe: makes the QoS and ACL rows the full OID survey of .253
// found empty (because nothing was set), so they can be decoded before the
// app reads or writes them (sbs-mib-buildout step 3). For each setting
// below it merges a few configuration lines into running (TFTP), records
// which lines running took (added.txt), walks the setting's subtrees
// (walk.jsonl, values as the switch sends them), merges the lines that
// take it out again and compares running with the copy taken first. A
// setting that leaves running different has its added lines taken out one
// by one ("no <line>"); if running still differs the run stops there with
// NOT RESTORED. Never saves to startup.
//
// Everything is made on VLAN 3999, the 198.18.99.0/24 benchmarking range
// and the test port gi1/0/4, so nothing reaches real traffic. Needs UDP 69
// free on this PC (the config copies) and SBS_LAB_HOST set.
func init() {
	register(Test{Name: "qos-acl-probe", Run: runQosAclProbe, Minutes: 30,
		Usage:    "<address> <results folder> [--only=a,b] [--port=gi1/0/4]",
		NotInAll: "turns QoS and ACL settings on and off to read their rows, not a test of the app",
		SNMP:     &labkit.Options{Timeout: 8 * time.Second, Retries: 1}})
}

const qaV = "1.3.6.1.4.1.9.6.1.101"

type qaFeature struct {
	Name string
	On   string
	Off  string
	Walk []string
}

func qosAclFeatures(port string) []qaFeature {
	acl := "ip access-list extended sbs-probe-ip\ndeny ip any 198.18.99.0 0.0.0.255\npermit ip any any\nexit"
	noAcl := "no ip access-list extended sbs-probe-ip"
	return []qaFeature{
		// Basic mode, Global settings: Override ingress DSCP and its table.
		{Name: "dscp-override",
			On:   "qos map dscp-mutation 10 to 12\nqos dscp-mutation",
			Off:  "no qos dscp-mutation\nno qos map dscp-mutation 10",
			Walk: []string{qaV + ".88.15", qaV + ".88.46"}},
		// Advanced mode, Out of profile DSCP mapping.
		{Name: "policed-dscp",
			On:   "qos map policed-dscp 10 to 8",
			Off:  "no qos map policed-dscp 10",
			Walk: []string{qaV + ".88.16"}},
		// General, iSCSI.
		{Name: "iscsi",
			On:   "iscsi enable\niscsi target port 3270 address 198.18.99.5\niscsi quality-of-service vpt 5 dscp 40 queue 7",
			Off:  "no iscsi quality-of-service\nno iscsi target port 3270 address 198.18.99.5\nno iscsi enable",
			Walk: []string{qaV + ".232"}},
		// General, TCP congestion avoidance.
		{Name: "wrtd",
			On:   "qos wrr-queue wrtd",
			Off:  "no qos wrr-queue wrtd",
			Walk: []string{qaV + ".146", qaV + ".88.14", qaV + ".88.46"}},
		// General, VLAN ingress rate limit (two spellings; running shows which took).
		{Name: "vlan-rate",
			On:   "vlan database\nvlan 3999\nexit\nrate-limit 3999 1000\nrate-limit 3999 2000 burst 3000\ninterface vlan 3999\nrate-limit 3000\nexit",
			Off:  "no rate-limit 3999\ninterface vlan 3999\nno rate-limit\nexit\nvlan database\nno vlan 3999\nexit",
			Walk: []string{qaV + ".59.6.8", qaV + ".59.6.6", qaV + ".59.16"}},
		// iSCSI frames' priority, as the CLI sets it (what VPT 0 means).
		{Name: "iscsi-qos",
			On:   "iscsi quality-of-service vpt 5\niscsi quality-of-service dscp 40\niscsi quality-of-service queue 6\niscsi quality-of-service remark",
			Off:  "no iscsi quality-of-service",
			Walk: []string{qaV + ".232"}},
		// Advanced mode with an aggregate policer used by a class, a
		// set-queue action, and the statistics counters.
		{Name: "advanced-agg",
			On: "qos advanced\n" + acl + "\nqos aggregate-policer sbs-probe-agg 2000 8192 exceed-action drop\n" +
				"class-map sbs-probe-c match-any\nmatch access-group sbs-probe-ip\nexit\n" +
				"policy-map sbs-probe-p\nclass sbs-probe-c\nset queue 3\npolice aggregate sbs-probe-agg\nexit\nexit\n" +
				"interface " + port + "\nservice-policy input sbs-probe-p\nexit\n" +
				"qos statistics aggregate-policer sbs-probe-agg\nqos statistics queues 1 all all all\nqos statistics queues 2 all all " + port,
			Off: "no qos statistics queues 2\nno qos statistics queues 1\nno qos statistics aggregate-policer sbs-probe-agg\n" +
				"interface " + port + "\nno service-policy input\nexit\nno policy-map sbs-probe-p\nno class-map sbs-probe-c\n" +
				"no qos aggregate-policer sbs-probe-agg\n" + noAcl + "\nqos basic",
			Walk: []string{qaV + ".88.9", qaV + ".88.10", qaV + ".88.11", qaV + ".88.12", qaV + ".88.13.1.3", qaV + ".88.25", qaV + ".88.26",
				qaV + ".88.35", qaV + ".88.39", qaV + ".88.47"}},
		// Access control: a standard IP ACL (IPv4 per interface ACL).
		{Name: "acl-std",
			On:   "ip access-list sbs-probe-std\npermit 198.18.99.0 0.0.0.255\nexit",
			Off:  "no ip access-list sbs-probe-std",
			Walk: []string{qaV + ".207", qaV + ".88.7", qaV + ".88.26"}},
		// Access control: an ACL bound to the test port, for the bound-to
		// table and the hit counters.
		{Name: "acl-bound",
			On:   acl + "\ninterface " + port + "\nservice-acl input sbs-probe-ip\nexit",
			Off:  "interface " + port + "\nno service-acl input\nexit\n" + noAcl,
			Walk: []string{qaV + ".88.24", qaV + ".88.42", qaV + ".88.53", qaV + ".88.26", qaV + ".88.36", qaV + ".88.13.1.14", qaV + ".88.50"}},
		// Advanced mode: class map, policy map with a policer, an aggregate
		// policer, the policy bound to the test port, and statistics.
		{Name: "advanced",
			On: "qos advanced\n" + acl + "\nclass-map sbs-probe-c match-all\nmatch access-group sbs-probe-ip\nexit\n" +
				"qos aggregate-policer sbs-probe-agg 1000 4096 exceed-action drop\n" +
				"policy-map sbs-probe-p\nclass sbs-probe-c\nset dscp 10\npolice 1000 4096 exceed-action drop\nexit\nexit\n" +
				"interface " + port + "\nservice-policy input sbs-probe-p\nexit\n" +
				"qos statistics policer " + port + " sbs-probe-p sbs-probe-c\nqos statistics policer GigabitEthernet1/0/4 sbs-probe-p sbs-probe-c",
			Off: "no qos statistics policer " + port + " sbs-probe-p sbs-probe-c\nno qos statistics policer GigabitEthernet1/0/4 sbs-probe-p sbs-probe-c\n" +
				"interface " + port + "\nno service-policy input\nexit\nno policy-map sbs-probe-p\nno qos aggregate-policer sbs-probe-agg\n" +
				"no class-map sbs-probe-c\n" + noAcl + "\nqos basic",
			Walk: []string{qaV + ".88.4", qaV + ".88.5", qaV + ".88.6", qaV + ".88.8", qaV + ".88.9", qaV + ".88.10", qaV + ".88.11", qaV + ".88.25", qaV + ".88.31",
				qaV + ".88.12", qaV + ".88.13", qaV + ".88.26", qaV + ".88.35", qaV + ".88.39", qaV + ".88.46", qaV + ".88.47", qaV + ".59"}},
	}
}

func runQosAclProbe(k *labkit.Kit, a Args) int {
	if _, err := labkit.AssertLabHost(a.Host, os.Getenv); !k.Check("this is the lab switch", err == nil, errText(err)) {
		return k.Finish("", false, "-")
	}
	if !k.Check("a results folder was given", a.OutDir != "") {
		return k.Finish("", false, "-")
	}
	port := a.Flags["port"]
	if port == "" {
		port = "gi1/0/4"
	}
	only := map[string]bool{}
	for _, n := range strings.Split(a.Flags["only"], ",") {
		if n = strings.TrimSpace(n); n != "" {
			only[n] = true
		}
	}
	const unsaved = qaV + ".1.13.0"
	if v, ok := k.Num(unsaved); ok {
		k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %d", v)
	}
	before, err := k.FetchConfig("running", 60*time.Second)
	if !k.Check("running copied to this PC", err == nil && before != "", errText(err)) {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	if !k.Check("running does not use VLAN 3999, 198.18.99.0/24 or sbs-probe names",
		!strings.Contains(before, "198.18.99.") && !strings.Contains(before, "vlan 3999") && !strings.Contains(before, "sbs-probe"),
		"pick another VLAN and range") {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	os.MkdirAll(a.OutDir, 0o755)
	os.WriteFile(filepath.Join(a.OutDir, "running-qos-before.txt"), []byte(qaQosLines(before)), 0o644)
	k.Sayf("  running has %d lines, %d of them QoS, ACL or iSCSI", strings.Count(before, "\n"), strings.Count(qaQosLines(before), "\n")-1)
	same := func(label string) (bool, []string, []string) {
		now, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Check(label+": running copied back", false, errText(err))
			return false, nil, nil
		}
		gone, added := cfgcopy.ConfigChanges(before, now)
		return len(gone) == 0 && len(added) == 0, gone, added
	}
	report := []map[string]any{}
	save := func() {
		b, _ := json.MarshalIndent(report, "", " ")
		os.WriteFile(filepath.Join(a.OutDir, "features.json"), b, 0o644)
	}
	for _, f := range qosAclFeatures(port) {
		if len(only) > 0 && !only[f.Name] {
			continue
		}
		k.Say("== " + f.Name)
		dir := filepath.Join(a.OutDir, "feature", f.Name)
		os.MkdirAll(dir, 0o755)
		row := map[string]any{"feature": f.Name}
		if err := k.MergeRunning(f.On); err != nil {
			row["on"] = k.Hide(err.Error())
			k.Sayf("  the switch refused part of it: %s", k.Hide(err.Error()))
		}
		time.Sleep(3 * time.Second)
		if now, err := k.FetchConfig("running", 60*time.Second); err == nil {
			gone, added := cfgcopy.ConfigChanges(before, now)
			os.WriteFile(filepath.Join(dir, "added.txt"), []byte("+ "+strings.Join(added, "\n+ ")+"\n- "+strings.Join(gone, "\n- ")+"\n"), 0o644)
			row["added"] = added
			row["gone"] = gone
			k.Sayf("  running took %d lines, lost %d", len(added), len(gone))
			for _, l := range added {
				k.Say("    + " + strings.TrimSpace(l))
			}
		}
		n := qaWalk(k, dir, f.Walk)
		row["objects"] = n
		k.Sayf("  walked %d objects under %d subtrees", n, len(f.Walk))
		if err := k.MergeRunning(f.Off); err != nil {
			row["off"] = k.Hide(err.Error())
		}
		ok, gone, added := same(f.Name)
		if !ok && (len(gone) > 0 || len(added) > 0) {
			for i := len(added) - 1; i >= 0; i-- {
				l := strings.TrimSpace(added[i])
				if l != "" && !strings.HasPrefix(l, "!") && !strings.HasPrefix(l, "exit") {
					k.MergeRunning("no " + l)
				}
			}
			for _, l := range gone {
				if strings.TrimSpace(l) != "" && !strings.HasPrefix(strings.TrimSpace(l), "!") {
					k.MergeRunning(l)
				}
			}
			ok, gone, added = same(f.Name + " (second put-back)")
		}
		row["restored"] = ok
		report = append(report, row)
		save()
		if !k.Check(f.Name+": running is as it was", ok, labkit.DescribeChanges(labkit.Changes{Dropped: gone, Added: added})) {
			return k.Finish("NOT RESTORED", false, "Stopped after "+f.Name+". Nothing was saved to startup.")
		}
	}
	if v, ok := k.Num(unsaved); ok {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %d", v)
	}
	return k.Finish("RESTORED OK", true, labkit.PutBacks)
}

// qaQosLines keeps the QoS, ACL and iSCSI lines of a configuration.
func qaQosLines(cfg string) string {
	var out []string
	for _, l := range strings.Split(cfg, "\n") {
		t := strings.TrimSpace(l)
		for _, p := range []string{"qos", "iscsi", "access-list", "service-acl", "service-policy", "class-map", "policy-map", "rate-limit", "wrr-queue", "priority-queue", "traffic-shape"} {
			if strings.HasPrefix(t, p) || strings.HasPrefix(t, "no "+p) {
				out = append(out, l)
				break
			}
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// qaWalk walks each base (GETBULK, at most 2000 objects a base) into
// dir/walk.jsonl, values as the switch sends them, and returns the count.
func qaWalk(k *labkit.Kit, dir string, bases []string) int {
	f, err := os.Create(filepath.Join(dir, "walk.jsonl"))
	if err != nil {
		return 0
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	s, err := k.Session()
	if err != nil {
		return 0
	}
	defer s.Close()
	total := 0
	for _, base := range bases {
		cur, n := base, 0
	walk:
		for n < 2000 {
			vbs, err := s.GetBulk([]string{cur}, 20)
			if err != nil || len(vbs) == 0 {
				break
			}
			for _, v := range vbs {
				if v.Type == snmpx.EndOfMibView || !strings.HasPrefix(v.OID, base+".") || snmpx.OIDCompare(v.OID, cur) <= 0 {
					break walk
				}
				line := map[string]any{"o": v.OID, "t": snmpx.TypeName(v.Type)}
				if b, ok := v.Value.([]byte); ok {
					line["x"] = hex.EncodeToString(b)
					if printable(b) {
						line["s"] = string(b)
					}
				} else {
					line["v"] = v.Value
				}
				bs, _ := json.Marshal(line)
				w.Write(bs)
				w.WriteByte('\n')
				cur = v.OID
				n++
			}
		}
		total += n
	}
	return total
}
