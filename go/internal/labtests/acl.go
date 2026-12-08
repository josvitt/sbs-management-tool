package labtests

import (
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The Access lists panel (public/src/14-acl.js). It makes three lists of
// its own, sbs-test-ip, sbs-test-v6 and sbs-test-mac, fills them with every
// kind of rule the panel offers, binds them to one port and unbinds them,
// and deletes them again. Nothing is saved to startup.
//
// The port (default 4) should have nothing plugged in: the lists are bound
// to it for a moment, with its default actions left as they are.
//
//	--keep     leave the lists on the switch (unbound) at the end, so "show
//	           access-lists" on the switch can be compared with what the
//	           panel shows. Run again with --cleanup to remove them.
//	--cleanup  only remove sbs-test-ip, sbs-test-v6 and sbs-test-mac.
//
// Every write goes through the panel's own code (labkit.PageWrites), over
// the app's own routes.
func init() {
	register(Test{Name: "acl", Usage: "[port ifIndex] [--keep | --cleanup]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runAcl})
}

var aclLists = []string{"sbs-test-ip", "sbs-test-v6", "sbs-test-mac"}

// The page's refreshTables, and the lists as the panel models them, with
// each rule's line (ruleText of aclRuleView).
const aclGlue = `
async function refreshTables(sess, tables) {
  const r = await fetch('/api/health', { method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ target: sess.target, only: tables }) });
  const body = await r.json();
  if (!r.ok || body.error) throw new Error('reading the lists: ' + (body.error || 'HTTP ' + r.status));
  for (const k of body.keys || []) sess.health[k] = body[k];
}
async function __readLists(s) {
  await refreshTables(s, ['aclNames', 'aclAces', 'aclTuples']);
  const m = w.aclModel(s.health);
  const text = (v) => [v.action, v.proto, 'from', v.src, 'to', v.dst].concat(v.extra).join(' ');
  return { tuples: m.tupleMap.size, acls: m.acls.map((a) => ({ name: a.name, idx: a.idx, bound: a.bound,
    rules: a.aceList.map((ace) => { const v = w.aclRuleView(ace, m.tupleMap); return { idx: ace.idx, text: text(v), unsupported: v.unsupported.length }; }) })) };
}
`

func runAcl(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	keep, cleanupOnly := a.Flag("keep"), a.Flag("cleanup")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	w, err := k.LoadPageWrites("acl", aclGlue)
	if err != nil {
		k.Check("load the page's write code", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	defer w.Close()
	const note = "Nothing was saved to startup."
	s := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host, "health": labkit.M{}})
	read := func() labkit.J {
		v, err := w.Call("(__readLists)", s)
		if err != nil {
			k.Say("  " + err.Error())
			return labkit.J{V: labkit.M{"tuples": 0, "acls": []any{}}}
		}
		return labkit.J{V: v}
	}
	listOf := func(m labkit.J, name string) (labkit.J, bool) {
		return m.G("acls").Find(func(l labkit.J) bool { return l.G("name").S() == name })
	}
	names := func(m labkit.J) string {
		var n []string
		for _, l := range m.G("acls").L() {
			n = append(n, l.G("name").S())
		}
		sort.Strings(n)
		return strings.Join(n, ",")
	}
	delList := func(idx labkit.J) labkit.J {
		v, err := w.Call("deleteQosAcl", s, idx.V)
		if err != nil {
			return labkit.J{V: labkit.M{"ok": false, "error": err.Error()}}
		}
		return labkit.J{V: v}
	}

	// ---- 0. remove what an earlier run left
	m := read()
	for _, name := range aclLists {
		l, ok := listOf(m, name)
		if !ok {
			continue
		}
		r := delList(l.G("idx"))
		k.Check("removed "+name+" left by an earlier run", r.G("ok").B(), r.G("error").S())
		m = read()
	}
	if cleanupOnly {
		return k.Finish("", true, note)
	}
	beforeNames, beforeTuples := names(m), m.G("tuples").I()
	k.Sayf("  lists on the switch: %s; %d tuples", beforeNames, beforeTuples)

	// ---- 1. rules: each is added, read back, and its text compared
	add := func(label string, cfg labkit.M, want string) labkit.J {
		var errS string
		if _, err := w.Call("createQosAce", s, cfg); err != nil {
			errS = err.Error()
		}
		m = read()
		l, _ := listOf(m, cfg["aclName"].(string))
		rules := l.G("rules").L()
		got := "(no rule)"
		var last labkit.J
		if len(rules) > 0 {
			last = rules[len(rules)-1]
			got = last.G("text").S()
		}
		detail := errS
		if detail == "" {
			if got == want {
				detail = got
			} else {
				detail = `reads "` + got + `", wanted "` + want + `"`
			}
		}
		k.Check(label, errS == "" && got == want && last.G("unsupported").I() == 0, detail)
		return last
	}
	with := func(base, o labkit.M) labkit.M {
		r := labkit.M{}
		for k, v := range base {
			r[k] = v
		}
		for k, v := range o {
			r[k] = v
		}
		return r
	}
	anyEnd := labkit.M{"any": true}
	end := func(ip string, pref int) labkit.M { return labkit.M{"any": false, "ip": ip, "pref": pref} }
	rng := func(from, to int) labkit.M { return labkit.M{"from": from, "to": to} }
	ip := func(o labkit.M) labkit.M {
		return with(labkit.M{"aclName": "sbs-test-ip", "family": "ip", "action": 1, "src": anyEnd, "dst": anyEnd}, o)
	}
	v6 := func(o labkit.M) labkit.M {
		return with(labkit.M{"aclName": "sbs-test-v6", "family": "ipv6", "action": 1, "src": anyEnd, "dst": anyEnd}, o)
	}
	mac := func(o labkit.M) labkit.M {
		return with(labkit.M{"aclName": "sbs-test-mac", "family": "mac", "action": 1, "proto": "any", "src": anyEnd, "dst": anyEnd}, o)
	}

	add("IPv4: a new list with ICMP echo request (type 8 code 0)", ip(labkit.M{"proto": "icmp", "icmpType": 8, "icmpCode": 0}), "permit icmp from any to any icmp type 8 code 0")
	add("IPv4: ICMP to one host, any type", ip(labkit.M{"proto": "icmp", "dst": end("192.0.2.10", 32)}), "permit icmp from any to 192.0.2.10/32")
	add("IPv4: deny protocol 47", ip(labkit.M{"action": 2, "proto": "num", "protoNum": 47}), "deny protocol 47 from any to any")
	add("IPv4: plain rule to a /24", ip(labkit.M{"dst": end("10.253.246.0", 24)}), "permit ip from any to 10.253.246.0/24")
	ranged := add("IPv4: TCP from a /24 to ports 8000-8080", ip(labkit.M{"proto": "tcp", "src": end("10.253.244.0", 24), "dstPort": rng(8000, 8080)}),
		"permit tcp from 10.253.244.0/24 to any destination ports 8000-8080")
	add("IPv4: UDP from source port 53", ip(labkit.M{"proto": "udp", "srcPort": rng(53, 53)}), "permit udp from any to any source port 53")
	add("IPv4: UDP to ports 5000-5010", ip(labkit.M{"proto": "udp", "dstPort": rng(5000, 5010)}), "permit udp from any to any destination ports 5000-5010")
	add("IPv4: TCP to port 22 with SYN set and ACK unset", ip(labkit.M{"action": 4, "proto": "tcp", "dstPort": rng(22, 22), "tcpFlags": labkit.M{"val": 0x02, "dc": 0x2d}}),
		"deny-log tcp from any to any destination port 22 flags -ack +syn")
	add("IPv4: TCP from source ports 1000-2000", ip(labkit.M{"proto": "tcp", "srcPort": rng(1000, 2000)}), "permit tcp from any to any source ports 1000-2000")

	// An edit keeps the rule's number and replaces its match.
	if !ranged.Nil() {
		var errS string
		l, _ := listOf(m, "sbs-test-ip")
		if _, err := w.Call("editQosAce", s, l.G("idx").V, ranged.G("idx").V, ip(labkit.M{"proto": "udp", "dstPort": rng(6000, 6001)})); err != nil {
			errS = err.Error()
		}
		m = read()
		l, _ = listOf(m, "sbs-test-ip")
		got := "(gone)"
		if r, ok := l.G("rules").Find(func(r labkit.J) bool { return r.G("idx").S() == ranged.G("idx").S() }); ok {
			got = r.G("text").S()
		}
		want := "permit udp from any to any destination ports 6000-6001"
		k.Check("IPv4: rule "+ranged.G("idx").S()+" edited in place to UDP ports 6000-6001", errS == "" && got == want, orStr(errS, got))
	}

	add("IPv6: a new list with TCP from 2001:db8::/32 to port 443", v6(labkit.M{"proto": "tcp", "src": end("2001:db8::", 32), "dstPort": rng(443, 443)}),
		"permit tcp from 2001:db8::/32 to any destination port 443")
	add("IPv6: ICMP echo request (type 128)", v6(labkit.M{"proto": "icmp", "icmpType": 128}), "permit icmp from any to any icmp type 128")
	add("IPv6: UDP to 2001:db8:1::/48 port 53", v6(labkit.M{"proto": "udp", "dst": end("2001:db8:1::", 48), "dstPort": rng(53, 53)}),
		"permit udp from any to 2001:db8:1::/48 destination port 53")
	add("IPv6: plain rule to a /64", v6(labkit.M{"action": 2, "dst": end("2001:db8:2::", 64)}), "deny ipv6 from any to 2001:db8:2::/64")
	add("IPv6: deny protocol 47", v6(labkit.M{"action": 2, "proto": "num", "protoNum": 47}), "deny protocol 47 from any to any")

	add("MAC: a new list from one device", mac(labkit.M{"src": end("02:00:5e:10:00:01", 48)}), "permit any from 02:00:5e:10:00:01/48 to any")
	add("MAC: deny to every IPv4 multicast address", mac(labkit.M{"action": 2, "dst": end("01:00:5e:00:00:00", 24)}), "deny any from any to 01:00:5e:00:00:00/24")
	add("MAC: one maker to one device on VLAN 1", mac(labkit.M{"src": end("02:00:5e:00:00:00", 24), "dst": end("02:00:5e:10:00:02", 48), "vlan": 1}),
		"permit any from 02:00:5e:00:00:00/24 to 02:00:5e:10:00:02/48 vlan 1")

	// ---- 2. binding to the port and back
	aclBinding(k, w, s, ifx, func() labkit.J { m = read(); return m }, listOf, delList)

	// ---- 3. delete, or keep for a look on the switch
	m = read()
	if keep {
		k.Say(`KEPT sbs-test-ip, sbs-test-v6 and sbs-test-mac on the switch, unbound. Compare with "show access-lists" on the switch,`)
		k.Say("then run this again with --cleanup to remove them.")
		return k.Finish("", true, note)
	}
	for _, name := range aclLists {
		l, ok := listOf(m, name)
		if !ok {
			continue
		}
		r := delList(l.G("idx"))
		k.Check("deleted "+name, r.G("ok").B(), r.G("error").S())
	}
	m = read()
	k.Check("the lists are as they were", names(m) == beforeNames, names(m))
	k.Check("no tuples left behind", m.G("tuples").I() == beforeTuples, itoa(m.G("tuples").I())+" tuples, "+itoa(beforeTuples)+" before")
	return k.Finish("", true, note)
}

// aclBinding binds the IP and IPv6 lists to the port and unbinds them,
// then tries the MAC list on its own in the forms the panel could send.
func aclBinding(k *labkit.Kit, w *labkit.PageWrites, s labkit.Ref, ifx int, read func() labkit.J,
	listOf func(labkit.J, string) (labkit.J, bool), delList func(labkit.J) labkit.J) {
	m := read()
	ipList, ok1 := listOf(m, "sbs-test-ip")
	v6List, ok2 := listOf(m, "sbs-test-v6")
	portType := w.Get("IFTYPE_PORT").V
	binding := func() labkit.J {
		v, err := w.Call("readIfAclBinding", s, ifx, portType)
		if err != nil {
			return labkit.J{V: labkit.M{"error": err.Error()}}
		}
		return labkit.J{V: v}
	}
	b0 := binding()
	k.Say("  port " + itoa(ifx) + " binding before: " + b0.String())
	sfx := "." + itoa(ifx) + "." + labkit.Str(portType)
	col := func(name string) string { return w.S("QOS_IFPOL."+name) + sfx }
	snmpSet := func(vbs []labkit.M) error { _, err := w.Call("snmpSet", s, vbs); return err }
	hasV6 := !b0.G("v6In").Nil()
	setBinding := func(inAcl, v6In any) string {
		vbs := []labkit.M{vb(col("aclIn"), "Integer", inAcl)}
		if hasV6 {
			vbs = append(vbs, vb(col("v6In"), "Integer", v6In))
		}
		err := snmpSet(vbs)
		if err == nil {
			return ""
		}
		// A half-made port row (rlQosIfPolicyMapStatus createAndGo, as a port
		// shaper leaves it) refuses the plain form: the panel then sends the
		// same SET with the row made active (SWITCH-NOTES, v2.28.1).
		err2 := snmpSet(append(vbs, vb(col("rowStatus"), "Integer", 1)))
		if err2 == nil {
			return ""
		}
		return err.Error() + "; with the row made active: " + err2.Error()
	}
	num := func(j labkit.J) int { return int(labkit.Num(j.S())) }
	if !ok1 || !ok2 || b0.G("inAcl").B() || b0.G("v6In").B() {
		k.Say("SKIP binding: port " + itoa(ifx) + " already has a list bound, or a list is missing")
		return
	}
	errS := setBinding(num(ipList.G("idx")), num(v6List.G("idx")))
	b := binding()
	k.Check("both lists bound to port "+itoa(ifx)+" (input)",
		errS == "" && b.G("inAcl").I() == num(ipList.G("idx")) && (!hasV6 || b.G("v6In").I() == num(v6List.G("idx"))), orStr(errS, b.String()))
	m = read()
	ipNow, _ := listOf(m, "sbs-test-ip")
	v6Now, _ := listOf(m, "sbs-test-v6")
	k.Check("the panel shows them as bound", ipNow.G("bound").B() && (!hasV6 || v6Now.G("bound").B()), "")
	refused := delList(ipList.G("idx"))
	k.Check("a bound list cannot be deleted from the panel", !refused.G("ok").B() && strings.Contains(refused.G("error").S(), "bound"), orStr(refused.G("error").S(), "it was deleted"))
	errS = setBinding(0, 0)
	b = binding()
	k.Check("port "+itoa(ifx)+" unbound again", errS == "" && b.String() == b0.String(), orStr(errS, b.String()))

	// A MAC list in place of the IP list in one SET was refused (WrongValue
	// on rlQosIfAclIn) on .253. Try it on the unbound port, in the forms
	// the panel could send, and record what the switch answers.
	macList, ok := listOf(m, "sbs-test-mac")
	if !ok {
		return
	}
	mi := num(macList.G("idx"))
	defIn := b0.G("defIn").I()
	if defIn == 0 {
		defIn = 1
	}
	in := vb(col("aclIn"), "Integer", mi)
	empty6 := []labkit.M{in}
	if hasV6 {
		empty6 = append(empty6, vb(col("v6In"), "Integer", 0))
	}
	forms := []struct {
		label string
		vbs   []labkit.M
	}{
		{"the input column alone", []labkit.M{in}},
		{"with the default action", []labkit.M{in, vb(col("defIn"), "Integer", defIn)}},
		{"with the row made active", []labkit.M{in, vb(col("rowStatus"), "Integer", 1)}},
		{"with an empty IPv6 column", empty6},
	}
	var tried []string
	bound := false
	for _, f := range forms {
		if err := snmpSet(f.vbs); err != nil {
			tried = append(tried, f.label+": "+err.Error())
			continue
		}
		bound = true
		k.Say("  MAC list bound with " + f.label)
		break
	}
	b = binding()
	detail := b.String()
	if !bound {
		detail = "refused every form: " + strings.Join(tried, "; ")
	}
	k.Check("the MAC list bound to port "+itoa(ifx)+" on its own", bound && b.G("inAcl").I() == mi, detail)
	if bound {
		errS = setBinding(0, 0)
		b = binding()
		k.Check("port "+itoa(ifx)+" unbound after the MAC list", errS == "" && b.String() == b0.String(), orStr(errS, b.String()))
	}
}
