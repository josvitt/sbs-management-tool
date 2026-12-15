package labtests

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// acl-use-probe: for each access list, is it bound, who made it, and where
// do the binding table and the sign-in table say it is used? The IPv4-Based
// ACL page names the ports and VLANs from the binding table; a bound list
// missing from it read only "A port or VLAN" in the recording (flow audit,
// 15 Dec 2026). Reads only.
func init() {
	register(Test{Name: "acl-use-probe", Run: runAclUseProbe, Minutes: 1, NotInAll: "a read-out for where each access list is used, not a test of the app"})
}

const aclTbl = vendor + ".88.7.1"

func runAclUseProbe(k *labkit.Kit, a Args) int {
	col := func(oid string) map[string]string {
		out := map[string]string{}
		vbs, err := k.Walk(oid)
		if err != nil {
			k.Say("  walk " + oid + ": " + err.Error())
		}
		for _, v := range vbs {
			out[strings.TrimPrefix(v.OID, oid+".")] = labkit.Str(v.Value)
		}
		return out
	}
	names, bound, origin := col(aclTbl+".2"), col(aclTbl+".6"), col(aclTbl+".8")
	where := map[string][]string{}
	for _, c := range []struct{ oid, label string }{{vendor + ".88.13.1.14", "in"}, {vendor + ".88.13.1.15", "out"}, {vendor + ".88.13.1.20", "v6 in"}, {vendor + ".88.13.1.21", "v6 out"}} {
		for idx, acl := range col(c.oid) {
			if acl != "0" && acl != "" {
				where[acl] = append(where[acl], idx+" "+c.label)
			}
		}
	}
	dyn := map[string][]string{}
	for idx, acl := range col(vendor + ".249.2.1.6") {
		if acl != "0" && acl != "" {
			dyn[acl] = append(dyn[acl], idx)
		}
	}
	k.Say("origin: 1 static, 2 dynamic, 3 system; bound: 1 true, 2 false")
	for idx, n := range names {
		k.Sayf("  ACL %s %q bound=%s origin=%s binding-table=%v sign-in-table=%v", idx, n, bound[idx], origin[idx], where[idx], dyn[idx])
	}
	k.Check("the ACL table read", len(names) > 0)
	return k.Finish("RESTORED OK", true, "Read-only: nothing was changed.")
}
