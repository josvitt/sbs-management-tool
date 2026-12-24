package reads

import (
	"net"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The MAC Group Address and IP Multicast Group Address writes
// (mcastgroups.go says how each table is indexed).

// mcGroupPorts is the static and forbidden ports of a body, checked.
func (r *R) mcGroupPorts(p M) ([]int, []int, error) {
	pres, err := r.presentBridgePorts()
	if err != nil {
		return nil, nil, err
	}
	present := map[int]bool{}
	for _, x := range pres {
		present[x] = true
	}
	st, err := mcPortsOf(p["static"], "The static ports", present)
	if err != nil {
		return nil, nil, err
	}
	fb, err := mcPortsOf(p["forbidden"], "The forbidden ports", present)
	if err != nil {
		return nil, nil, err
	}
	for _, a := range st {
		for _, b := range fb {
			if a == b {
				return nil, nil, Fail("A port can't be both static and forbidden in one group.")
			}
		}
	}
	return st, fb, nil
}

// mcVlanOf is the body's VLAN, one the switch has.
func (r *R) mcVlanOf(v any) (int, error) {
	vlan, err := CheckVlan(v)
	if err != nil {
		return 0, err
	}
	have, err := r.switchVlans()
	if err != nil {
		return 0, err
	}
	if !contains(have, vlan) {
		return 0, Fail("There is no VLAN " + strconv.Itoa(vlan) + " on the switch.")
	}
	return vlan, nil
}

// mcSetGroup makes the row (cols, then status, in one PDU) or changes the
// port lists of the row there, then reads it back. statusCol, made and
// gone are the row status column and its make and remove values.
func (r *R) mcSetGroup(base, idx string, stCol, fbCol, statusCol, made, gone int, st, fb []int) (M, error) {
	col := func(c int) string { return base + "." + strconv.Itoa(c) + "." + idx }
	cur, err := r.getAll([]string{col(stCol), col(fbCol), col(statusCol)})
	if err != nil {
		return nil, err
	}
	exists := cur[col(statusCol)] != nil && int(Number(cur[col(statusCol)])) != 2
	vbs := []snmpx.SetVB{}
	if !exists || !samePorts(portsOfList(cur[col(stCol)]), st) {
		vbs = append(vbs, OCT(col(stCol), mcPortList(st)))
	}
	if !exists || !samePorts(portsOfList(cur[col(fbCol)]), fb) {
		vbs = append(vbs, OCT(col(fbCol), mcPortList(fb)))
	}
	if !exists {
		vbs = append(vbs, I(col(statusCol), made))
	}
	if len(vbs) == 0 {
		return M{"changed": false}, nil
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	after, err := r.getAll([]string{col(stCol), col(fbCol), col(statusCol)})
	if err == nil && after[col(statusCol)] != nil && samePorts(portsOfList(after[col(stCol)]), st) && samePorts(portsOfList(after[col(fbCol)]), fb) {
		return M{"changed": true, "made": !exists}, nil
	}
	if !exists {
		_ = r.SetVarbinds(I(col(statusCol), gone))
	} else {
		_ = r.SetVarbinds(OCT(col(stCol), mcPortList(portsOfList(cur[col(stCol)]))), OCT(col(fbCol), mcPortList(portsOfList(cur[col(fbCol)]))))
	}
	return nil, Fail("The switch did not keep that group's ports.")
}

// mcRemoveGroup removes a row and reads that it is gone.
func (r *R) mcRemoveGroup(base, idx string, statusCol, gone int) error {
	oid := base + "." + strconv.Itoa(statusCol) + "." + idx
	cur, err := r.getAll([]string{oid})
	if err != nil {
		return err
	}
	if cur[oid] == nil || int(Number(cur[oid])) == 2 {
		return Fail("There is no such group on the switch.")
	}
	if err := r.SetVarbinds(I(oid, gone)); err != nil {
		return err
	}
	after, err := r.getAll([]string{oid})
	if err == nil && (after[oid] == nil || int(Number(after[oid])) == 2) {
		return nil
	}
	return Fail("The switch still has that group.")
}

// macGroupIndex is vlan . MAC . receive port 0.
func macGroupIndex(vlan int, mac []byte) string {
	parts := []string{strconv.Itoa(vlan)}
	for _, b := range mac {
		parts = append(parts, strconv.Itoa(int(b)))
	}
	return strings.Join(append(parts, "0"), ".")
}

// SetMacGroup adds a MAC group (vlan, mac) or changes its static and
// forbidden ports (lists of ifIndexes).
func (r *R) SetMacGroup(p M) (M, error) {
	mac, err := mcMacOf(p["mac"])
	if err != nil {
		return nil, err
	}
	vlan, err := r.mcVlanOf(p["vlan"])
	if err != nil {
		return nil, err
	}
	st, fb, err := r.mcGroupPorts(p)
	if err != nil {
		return nil, err
	}
	out, err := r.mcSetGroup(mcStaticMac, macGroupIndex(vlan, mac), 3, 4, 5, 3, 2, st, fb)
	if err != nil {
		return nil, err
	}
	out["vlan"], out["mac"] = vlan, secMacOf(mac)
	return out, nil
}

// RemoveMacGroup removes a MAC group (vlan, mac): status invalid(2).
func (r *R) RemoveMacGroup(p M) (M, error) {
	mac, err := mcMacOf(p["mac"])
	if err != nil {
		return nil, err
	}
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return nil, err
	}
	if err := r.mcRemoveGroup(mcStaticMac, macGroupIndex(vlan, mac), 5, 2); err != nil {
		return nil, err
	}
	return M{"vlan": vlan, "mac": secMacOf(mac)}, nil
}

// inetIndex is type . length . octets.
func inetIndex(ip net.IP) string {
	b, t := ip.To4(), 1
	if b == nil {
		b, t = ip.To16(), 2
	}
	parts := []string{strconv.Itoa(t), strconv.Itoa(len(b))}
	for _, x := range b {
		parts = append(parts, strconv.Itoa(int(x)))
	}
	return strings.Join(parts, ".")
}

// ipGroupIndex is vlan . group . source from a body: group an IPv4 or IPv6
// multicast address, source empty or a unicast address of the same family.
func ipGroupIndex(p M) (int, string, string, string, error) {
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return 0, "", "", "", err
	}
	g := net.ParseIP(strings.TrimSpace(jsOrEmpty(p["group"])))
	if g == nil || !g.IsMulticast() {
		return 0, "", "", "", Fail("The IP multicast group address must be a multicast address, such as 239.255.0.250 or ff15::1.")
	}
	v4 := g.To4() != nil
	src := net.IPv4zero
	if !v4 {
		src = net.IPv6unspecified
	}
	if s := strings.TrimSpace(jsOrEmpty(p["source"])); s != "" {
		src = net.ParseIP(s)
		if src == nil || src.IsMulticast() || src.IsUnspecified() || (src.To4() != nil) != v4 {
			return 0, "", "", "", Fail("The source IP address must be a unicast address of the same IP version as the group.")
		}
	}
	srcText := ""
	if !src.IsUnspecified() {
		srcText = src.String()
	}
	return vlan, strconv.Itoa(vlan) + "." + inetIndex(g) + "." + inetIndex(src), g.String(), srcText, nil
}

// SetIpGroup adds an IP multicast group (vlan, group, source) or changes
// its static and forbidden ports.
func (r *R) SetIpGroup(p M) (M, error) {
	vlan, idx, g, src, err := ipGroupIndex(p)
	if err != nil {
		return nil, err
	}
	if _, err := r.mcVlanOf(vlan); err != nil {
		return nil, err
	}
	st, fb, err := r.mcGroupPorts(p)
	if err != nil {
		return nil, err
	}
	out, err := r.mcSetGroup(mcInet, idx, 6, 7, 8, RowCreateAndGo, RowDestroy, st, fb)
	if err != nil {
		return nil, err
	}
	// On 15 Dec 2026 .253 made an IPv6 group and left it out of every walk;
	// on 24 Dec it listed one. A group the pages could never show again is
	// taken back.
	if out["made"] == true && strings.Contains(g, ":") && !r.mcListed(idx) {
		_ = r.SetVarbinds(I(mcInet+".8."+idx, RowDestroy))
		return nil, Fail("The switch made that group but does not list it over SNMP, so the app can't be sure to show or remove it later. The group was removed again.")
	}
	out["vlan"], out["group"], out["source"] = vlan, g, src
	return out, nil
}

// mcListed says whether a walk of the group table lists the row.
func (r *R) mcListed(idx string) bool {
	rows, err := r.WalkColumns(mcInet, []int{8})
	for _, w := range rows {
		if err == nil && w.Key == idx {
			return true
		}
	}
	return false
}

// RemoveIpGroup removes an IP multicast group (vlan, group, source).
func (r *R) RemoveIpGroup(p M) (M, error) {
	vlan, idx, g, src, err := ipGroupIndex(p)
	if err != nil {
		return nil, err
	}
	if err := r.mcRemoveGroup(mcInet, idx, 8, RowDestroy); err != nil {
		return nil, err
	}
	return M{"vlan": vlan, "group": g, "source": src}, nil
}
