package reads

import (
	"bytes"
	"maps"
	"net"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The address a notification recipient or an SNMP management station is
// given by: IPv4, IPv6 or link-local IPv6 with its interface. What
// of each row is proven on the switch, and what only follows from the MIBs,
// is in docs/SWITCH-NOTES.md, "Recipients, stations and profile rules by
// every kind of address".

const (
	// rlSNMPv3IpAddrToIndexMappedIndex (CISCOSB-snmp.mib): the 4 bytes that
	// stand for an address that is not IPv4 in SNMPv3 row names and tags. It
	// is read before the row is made, and handed back in the row's
	// rlTargetAddrMagicUsedInIndex.
	scIPToIndex  = "1.3.6.1.4.1.9.6.1.101.98.1.4.1.3"
	scUDP6Domain = "1.3.6.1.2.1.100.1.2"
	scUDP6zDom   = "1.3.6.1.2.1.100.1.4"
	// ownStation is the address inside the switch that its own community
	// "innerFromLinux" is for; the switch's pages do not list it either.
	ownStation = "\xa9\xfe\x00\x02"
)

// scDest is one such address as the SNMP tables hold it.
type scDest struct {
	diagHost
	id    []byte // the 4 bytes in row names: the IPv4 address, or its number
	magic []byte // rlTargetAddrMagicUsedInIndex: none for IPv4
}

func (d scDest) v4() bool { return d.kind == 1 }

func (d scDest) domain() string {
	switch d.kind {
	case 2:
		return scUDP6Domain
	case 4:
		return scUDP6zDom
	}
	return scUDPDomain
}

// taddress is the TAddress: the address and the port in 2 bytes.
func (d scDest) taddress(port int) []byte {
	return cat(d.bytes, []byte{byte(port >> 8), byte(port)})
}

// octetTag is the switch's own form of a tag: 8 zero bytes, then each of
// the four bytes as 8 big-endian ones.
func octetTag(id []byte) []byte {
	out := make([]byte, 8)
	for _, o := range id {
		out = append(out, 0, 0, 0, 0, 0, 0, 0, o)
	}
	return out
}

// destOf reads { ip, ipVersion, ifIndex } of a request, and asks the
// switch for the number that stands for an address that is not IPv4.
func (b *scBundle) destOf(r map[string]any) (scDest, error) {
	if Number(r["ipVersion"]) != 6 {
		ip, err := ipv4Packed(prop(r, "ip"))
		if err != nil {
			return scDest{}, err
		}
		return scDest{diagHost: diagHost{1, ip, idxStr(ip)}, id: ip}, nil
	}
	h, err := diagTarget(M{"address": r["ip"], "version": r["ipVersion"], "ifIndex": r["ifIndex"]})
	if err != nil {
		return scDest{}, err
	}
	if h.kind == 2 && (isMulticast(bytesToInts(h.bytes)) || net.IP(h.bytes).IsUnspecified()) {
		return scDest{}, Fail("The address must be one device's IPv6 address.")
	}
	vbs, err := b.get([]string{scIPToIndex + "." + h.index()})
	if err != nil {
		return scDest{}, err
	}
	if len(vbs) == 0 || len(BytesOf(vbs[0].Value)) != 4 {
		return scDest{}, Fail("The switch did not give the number that stands for " + h.text + " in its SNMP tables, so nothing was changed.")
	}
	id := BytesOf(vbs[0].Value)
	return scDest{diagHost: h, id: id, magic: id}, nil
}

// The switch's two tables of names and their addresses: every address, and
// the IPv4 ones the app's Host Mapping page writes.
const (
	hostNamesInet = "1.3.6.1.4.1.9.6.1.101.93.8.1" // rlDnsClNamesInetTable
	hostNames     = "1.3.6.1.4.1.9.6.1.101.93.6.1" // rlDnsClNamesTable
)

// mappedHost is a name's address in the switch's own host mapping, an IPv4
// one first; "" for none. A row's index is the length of the name as DNS
// sends one, that name (its labels, each after its length, and a 0), then
// its owner and number.
func (b *scBundle) mappedHost(name string) string {
	six := ""
	for _, t := range []struct {
		base         string
		addr, status int
	}{{hostNamesInet, 6, 7}, {hostNames, 4, 5}} {
		for _, row := range tableRows(b.walk(t.base), t.base) {
			var labels []string
			raw := bufOf(row.idx)
			if len(raw) > 0 {
				raw = raw[1:]
			}
			for len(raw) > 0 && raw[0] > 0 && int(raw[0]) < len(raw) {
				labels = append(labels, string(raw[1:1+raw[0]]))
				raw = raw[1+raw[0]:]
			}
			if !strings.EqualFold(strings.Join(labels, "."), name) || !row.has(t.addr) || !row.has(t.status) || !valInt(row.cols[t.status]).is(1) {
				continue
			}
			a := valBytes(row.cols[t.addr])
			if s, ok := row.cols[t.addr].(string); ok && ipv4Bytes(s) != nil {
				a = ipv4Bytes(s)
			}
			switch {
			case len(a) == 4:
				return net.IP(a).String()
			case len(a) == 16 && six == "" && !net.IP(a).IsLinkLocalUnicast(): // its interface is not known
				six = net.IP(a).String()
			}
		}
	}
	return six
}

// recipientByName turns a request by name into one by its address, as the
// switch's own page does before it adds a recipient: the switch keeps no
// name. The switch's host mapping is asked first, then this computer's DNS;
// the page has no IP version to pick for a name, so IPv4 goes before IPv6.
// found says what was used.
func (b *scBundle) recipientByName(r map[string]any) (cfg map[string]any, found M, err error) {
	h, err := diagTarget(M{"address": r["ip"], "by": "name"})
	if err != nil {
		return nil, nil, err
	}
	name, from := h.text, "the switch's host mapping"
	ip := b.mappedHost(name)
	for _, six := range []bool{false, true} {
		if ip == "" {
			from = "this computer's DNS"
			if at, err := lookUpHost(name, six); err == nil {
				ip = net.IP(at.bytes).String()
			}
		}
	}
	if ip == "" {
		return nil, nil, Fail("No address was found for " + name + ". It is not in the switch's host mapping, and this computer's DNS does not know it.")
	}
	cfg = maps.Clone(r)
	delete(cfg, "by")
	delete(cfg, "ifIndex")
	cfg["ip"], cfg["ipVersion"] = ip, 4.0
	if strings.Contains(ip, ":") {
		cfg["ipVersion"] = 6.0
	}
	return cfg, M{"name": name, "address": ip, "from": from}, nil
}

// readDest is a target row's address as the page shows it: the address, its
// port, and a link-local address's interface.
func readDest(domain string, ta []byte) (address, port string, ifIndex any) {
	portAt := func(i int) string { return itoa(int(ta[i])<<8 | int(ta[i+1])) }
	switch {
	case domain == scUDP6Domain && len(ta) == 18, domain == scUDP6zDom && len(ta) == 18:
		return v6Text(bytesToInts(ta[:16])), portAt(16), nil
	case domain == scUDP6zDom && len(ta) == 22:
		return v6Text(bytesToInts(ta[:16])), portAt(20), int(ta[16])<<24 | int(ta[17])<<16 | int(ta[18])<<8 | int(ta[19])
	case len(ta) == 6:
		return idxStr(ta[:4]), portAt(4), nil
	}
	a, p, _ := strings.Cut(ipPort6(ta), ":")
	return a, p, nil
}

// scPlan is one way to make a change: its steps, and what must read back.
type scPlan struct {
	name  string
	steps []scStep
	check func() error
}

// runPlans tries each way until one takes and reads back; what a refused
// way had made is taken out before the next. The answer names the way that
// took (via) where there was a choice.
func (b *scBundle) runPlans(plans []scPlan) M {
	refused := L{}
	var out M
	for _, p := range plans {
		out = b.applyPlan(p.steps)
		if out["ok"] == true && p.check != nil {
			if err := p.check(); err != nil {
				log := append(out["log"].(L), M{"title": "Read the change back", "ok": false, "detail": err.Error()})
				out = M{"ok": false, "log": append(log, b.undoSteps(p.steps)...)}
			}
		}
		if out["ok"] == true {
			if len(plans) > 1 {
				out["via"], out["refused"] = p.name, refused
			}
			return out
		}
		why := ""
		for _, x := range out["log"].(L) {
			if e := x.(M); e["ok"] == false {
				why = String(e["detail"])
				break
			}
		}
		refused = append(refused, p.name+": "+why)
		if noWriteView.MatchString(why) {
			return out
		}
	}
	if len(plans) > 1 {
		words := make([]string, len(refused))
		for i, w := range refused {
			words[i] = String(w)
		}
		log := L{M{"title": "Make the change", "ok": false, "detail": "The switch refused every form (" + strings.Join(words, "; ") + ")."}}
		out = M{"ok": false, "log": append(log, out["log"].(L)...), "refused": refused}
	}
	return out
}

// undoSteps puts back what steps made, last first; what could not be put
// back is said.
func (b *scBundle) undoSteps(done []scStep) L {
	log := L{}
	for i := len(done) - 1; i >= 0; i-- {
		if len(done[i].undo) == 0 {
			continue
		}
		e := M{"title": "Undo: " + done[i].title, "ok": true, "detail": "Put back"}
		vbs := done[i].undo
		if done[i].lateUndo != nil {
			vbs = done[i].lateUndo(vbs)
		}
		if err, _ := b.set(vbs); err != nil {
			e["ok"], e["detail"] = false, "Could not be put back: "+err.Error()
		}
		log = append(log, e)
	}
	return log
}

// rowActive says the row whose status is oid is there and in use.
func (b *scBundle) rowActive(oid, what string) error {
	vbs, err := b.get([]string{oid})
	if err != nil {
		return err
	}
	if len(vbs) == 0 || vbs[0].Value == nil || !valInt(vbs[0].Value).is(1) {
		return Fail("The switch took the change but " + what + " does not read back in use.")
	}
	return nil
}

func (b *scBundle) octetsAre(oid string, want []byte, what string) error {
	vbs, err := b.get([]string{oid})
	if err != nil {
		return err
	}
	if len(vbs) == 0 || vbs[0].Value == nil || !bytes.Equal(valBytes(vbs[0].Value), want) {
		return Fail("The switch took the change but " + what + " does not read back.")
	}
	return nil
}

// ---- notification filter of a recipient ----

// filterName is the filter a request names, one the switch has; "" for none.
func (b *scBundle) filterName(v any) (string, error) {
	s, ok := textOr(v)
	if !ok {
		return "", Fail("The filter must be a name.")
	}
	name := jsTrim(s)
	if name == "" {
		return "", nil
	}
	for _, row := range tableRows(b.walk(snmpFilter), snmpFilter) {
		if n, _, ok := snmpFilterOf(row.idx); ok && n == name {
			return name, nil
		}
	}
	return "", Fail("No notification filter called " + name + " is on the switch. Add it on the Notification Filter page first.")
}

// filterStep links a parameters row to a filter (snmpNotifyFilterProfileTable,
// RFC 3413: its index is the parameters row's name, IMPLIED).
func filterStep(idx, filter string) scStep {
	return scStep{title: "Use the notification filter (snmpNotifyFilterProfileTable)", required: true,
		vbs:  []snmpx.SetVB{vbOctet(scFilterProfile+".1."+idx, []byte(filter)), vbInt(scFilterProfile+".2."+idx, 3), vbInt(scFilterProfile+".3."+idx, 4)},
		undo: destroy(scFilterProfile + ".3." + idx)}
}

// ---- communities: the station, and Basic or Advanced ----

// SnmpSelf is what this app signs in to the switch with: the community (none
// with SNMPv3) and its own address towards the switch, so that a change
// cannot shut the app out.
type SnmpSelf struct {
	Community string
	Address   *string
}

const stopFirst = " Connect with another credential first."

// stationIsSelf says a station is this computer.
func (self SnmpSelf) stationIsSelf(d scDest) bool {
	if self.Address == nil {
		return false
	}
	ip := net.ParseIP(*self.Address)
	return ip != nil && ip.Equal(net.IP(sliceBytes(d.bytes, 0, map[int]int{1: 4, 2: 16, 4: 16}[d.kind])))
}

// guard refuses a change of the community the app itself uses that would
// take away what it needs.
func (self SnmpSelf) guard(b *scBundle, r map[string]any, name string, station *scDest) error {
	if self.Community == "" || name != self.Community {
		return nil
	}
	def, writes := accessMode(or(prop(r, "access"), "read-only"))
	advanced := r["type"] == "advanced"
	view, _ := communityViews(r)
	switch {
	case station != nil && self.Address == nil:
		return Fail("This app is connected with this community and could not work out its own address, so the community cannot be limited to a station." + stopFirst)
	case station != nil && !self.stationIsSelf(*station):
		return Fail("This app is connected with this community, so it cannot be limited to a station that is not this computer (" + *self.Address + ")." + stopFirst)
	case advanced:
		return Fail("This app is connected with this community, so its access cannot be handed to a group." + stopFirst)
	case !writes:
		return Fail("This app is connected with this community, so it cannot be made read only." + stopFirst)
	case view != def && !b.usesView(name, view):
		// Another view can hide what the app must read back, or undo.
		return Fail("This app is connected with this community, so its view can only stay as it is or be " + def + "." + stopFirst)
	}
	return nil
}

// usesView says a community has a view already, to read and to write.
func (b *scBundle) usesView(name, view string) bool {
	groups := map[string]bool{}
	for _, c := range tableRows(b.walk(scCommunity), scCommunity) {
		if snmpx.JSUTF8(valBytes(c.cols[2])) != name {
			continue
		}
		for _, model := range []int{1, 2} {
			if m := rowAt(tableRows(b.walk(scVacmS2G), scVacmS2G), lenIdx([]int{model}, valBytes(c.cols[3]))); m != nil {
				groups[m.latin1(3)] = true
			}
		}
	}
	for _, a := range tableRows(b.walk(scVacmAccess), scVacmAccess) {
		if groups[latin1Str(prefixName(a.idx))] && a.latin1(5) == view && a.latin1(6) == view {
			return true
		}
	}
	return false
}

// builtInGroup: the switch's own SNMPv1/2 groups, which its pages keep to
// themselves (v1v2SuperGroup is the one notification recipients are in).
func builtInGroup(g string) bool { return strings.HasPrefix(g, "v1v2") || strings.HasPrefix(g, "V_") }

// communityGroups is the groups an Advanced community can be in: those with
// an access row for SNMPv1, SNMPv2 or any model. A group with SNMPv3 access
// only is not offered, as VACM gives a community in it no view.
func (b *scBundle) communityGroups() []string {
	var out []string
	for _, a := range tableRows(b.walk(scVacmAccess), scVacmAccess) {
		g := latin1Str(prefixName(a.idx))
		if g != "" && !builtInGroup(g) && At(a.idx, len(a.idx)-2) != 3 && !containsStr(out, g) {
			out = append(out, g)
		}
	}
	return out
}

func (b *scBundle) groupPick(v any) ([]byte, error) {
	s, _ := textOr(v)
	name := jsTrim(s)
	for _, g := range b.communityGroups() {
		if name != "" && (g == name || g == "G_"+name) {
			return latin1Of(g), nil
		}
	}
	if name == "" {
		return nil, Fail("An Advanced community must have a group.")
	}
	return nil, Fail("No group called " + strings.TrimPrefix(name, "G_") + " that takes SNMPv1 or SNMPv2 is on the switch.")
}

// scCommunityRow is one community's names in the tables.
type scCommunityRow struct {
	name, sec []byte
	id        []byte
}

func (c scCommunityRow) ownGroup() []byte { return cat([]byte("V_"), c.sec) }

// groupSteps maps the security name to a group for SNMPv1 and v2c, making
// the mapping or changing the one that is there.
func (b *scBundle) groupSteps(sec, group []byte) []scStep {
	var steps []scStep
	rows := tableRows(b.walk(scVacmS2G), scVacmS2G)
	for _, model := range []int{1, 2} {
		gi := lenIdx([]int{model}, sec)
		v := map[int]string{1: "v1", 2: "v2c"}[model]
		if was := rowAt(rows, gi); was != nil && was.has(3) {
			steps = append(steps, scStep{title: "Change the security name's group, SNMP " + v + " (vacmSecurityToGroupTable)", required: true,
				vbs: []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, group)}, undo: []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, valBytes(was.cols[3]))}})
			continue
		}
		steps = append(steps, scStep{title: "Map security name to group, SNMP " + v + " (vacmSecurityToGroupTable)", required: true,
			vbs:  []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, group), vbInt(scVacmS2G+".4."+gi, 3), vbInt(scVacmS2G+".5."+gi, 4)},
			undo: destroy(scVacmS2G + ".5." + gi)})
	}
	return steps
}

// ownAccess is the access rows of a Basic community's own group.
func (b *scBundle) ownAccess(group []byte) []*scRow {
	var out []*scRow
	for _, a := range tableRows(b.walk(scVacmAccess), scVacmAccess) {
		if bytes.Equal(prefixName(a.idx), group) {
			out = append(out, a)
		}
	}
	return out
}

// communityAccess is the access row of a Basic community's own group. Its
// context match is by prefix (2), as the switch writes it for both models.
func communityAccess(group []byte, r map[string]any, model int) scStep {
	readV, writeV := communityViews(r)
	ag := idxStr(cat([]byte{byte(len(group))}, group, []byte{0, byte(model), 1}))
	vbs := []snmpx.SetVB{vbInt(scVacmAccess+".4."+ag, 2), vbOctet(scVacmAccess+".5."+ag, latin1Of(readV))}
	if writeV != "" {
		vbs = append(vbs, vbOctet(scVacmAccess+".6."+ag, latin1Of(writeV)))
	}
	vbs = append(vbs, vbOctet(scVacmAccess+".7."+ag, latin1Of(readV)), vbInt(scVacmAccess+".8."+ag, 3), vbInt(scVacmAccess+".9."+ag, 4))
	return scStep{title: "Grant the group its views (vacmAccessTable) — may be read-only on this switch", vbs: vbs, undo: destroy(scVacmAccess + ".9." + ag)}
}

// stationStep is the target row that lets a station in with a community.
func stationStep(d *scDest, name, tag, mask []byte) scStep {
	prefix, id, domain, taddr, magic := "InR-", make([]byte, 4), scUDPDomain, []byte{0, 0, 0, 0, 0, 161}, []byte(nil)
	if d != nil {
		id, domain, taddr = d.id, d.domain(), d.taddress(161)
		if !d.v4() {
			prefix, magic = "InV6R-", d.magic
		}
	}
	link := cat([]byte(prefix), id, name)
	ai := idxStr(link)
	vbs := []snmpx.SetVB{
		vbOid(scTargetAddr+".2."+ai, domain), vbOctet(scTargetAddr+".3."+ai, taddr),
		vbInt(scTargetAddr+".4."+ai, 1500), vbInt(scTargetAddr+".5."+ai, 3),
		vbOctet(scTargetAddr+".6."+ai, tag), vbOctet(scTargetAddr+".7."+ai, link), vbInt(scTargetAddr+".8."+ai, 3)}
	if d != nil {
		vbs = append(vbs, vbOctet(scRlTargetAddrExt+".1."+ai, magic))
	}
	vbs = append(vbs, vbOctet(scTargetAddrExt+".1."+ai, mask), vbInt(scTargetAddrExt+".2."+ai, 484), vbInt(scTargetAddr+".9."+ai, 4))
	return scStep{title: "Allow management stations to poll with this community (snmpTargetAddrTable InR- + mask)", required: true,
		vbs: vbs, undo: destroy(scTargetAddr + ".9." + ai)}
}

// everyIPv6Steps is the two station rows the switch makes beside a community
// for every station: every IPv6 address, and every one with its interface
// (InV6R- and the numbers of the two empty addresses, 0 and 1 on the lab's
// switches; a mask of zeros but for the port).
func (b *scBundle) everyIPv6Steps(name, tag []byte) []scStep {
	var out []scStep
	for i, kind := range []int{2, 4} {
		h := diagHost{kind: kind, bytes: make([]byte, []int{16, 20}[i])}
		id := []byte{0, 0, 0, byte(i)}
		if vbs, err := b.get([]string{scIPToIndex + "." + h.index()}); err == nil && len(vbs) > 0 && len(BytesOf(vbs[0].Value)) == 4 {
			id = BytesOf(vbs[0].Value)
		}
		st := stationStep(&scDest{diagHost: h, id: id, magic: id}, name, tag, cat(h.bytes, []byte{0xFF, 0xFF}))
		st.title, st.required = "Allow management stations over IPv6 too (snmpTargetAddrTable InV6R- + mask)", false
		out = append(out, st)
	}
	return out
}

// planAddCommunity makes a community: for every station or one, Basic (its
// own access mode and view) or Advanced (a group's).
func (b *scBundle) planAddCommunity(r map[string]any, self SnmpSelf) ([]scPlan, error) {
	name, err := communityName(r)
	if err != nil {
		return nil, err
	}
	advanced := r["type"] == "advanced"
	var group []byte
	if advanced {
		if group, err = b.groupPick(prop(r, "group")); err != nil {
			return nil, err
		}
	}
	cb := latin1Of(name)
	c := scCommunityRow{name: cb, id: make([]byte, 4)}
	secPrefix, tag := "SNR-", cat([]byte("InR-"), cb, octetTag(c.id))
	var station *scDest
	if r["station"] == "one" {
		d, err := b.destOf(r)
		if err != nil {
			return nil, err
		}
		if d.v4() && net.IP(d.bytes).IsUnspecified() {
			return nil, Fail("The management station must be one device's address. Choose All for every station.")
		}
		station, c.id = &d, d.id
		tag = cat([]byte("InR-"), cb, octetTag(d.id))
		if !d.v4() {
			secPrefix, tag = "SNV6R-", cat([]byte("InV6R-"), cb, d.id)
		}
	}
	c.sec = cat([]byte(secPrefix), cb, c.id)
	if err := self.guard(b, r, name, station); err != nil {
		return nil, err
	}
	// Its row has the security name's own name, but for every station's.
	ci := idxStr(c.sec)
	if station == nil {
		ci = idxStr(cat([]byte("S"), c.sec))
	}
	// An earlier form of the app gave every station's community SNR-.
	was := cat([]byte("SNR-"), cb, c.id)
	for _, row := range tableRows(b.walk(scCommunity), scCommunity) {
		if sec := valBytes(row.cols[3]); joinIdx(row.idx) == ci || row.has(3) && (bytes.Equal(sec, c.sec) || bytes.Equal(sec, was)) {
			// Without its name: the server writes a refusal to its log.
			return nil, Fail("This community is already on the switch for this station.")
		}
	}
	cvb := []snmpx.SetVB{vbOctet(scCommunity+".2."+ci, cb), vbOctet(scCommunity+".3."+ci, c.sec)}
	if engine := b.engineID(); len(engine) > 0 {
		cvb = append(cvb, vbOctet(scCommunity+".4."+ci, engine))
	}
	cvb = append(cvb, vbOctet(scCommunity+".6."+ci, tag), vbInt(scCommunity+".7."+ci, 3), vbInt(scCommunity+".8."+ci, 4))
	steps := []scStep{{title: "Create the community row (snmpCommunityTable)", required: true, vbs: cvb, undo: destroy(scCommunity + ".8." + ci)}}
	if !advanced {
		group = c.ownGroup()
	}
	steps = append(steps, b.groupSteps(c.sec, group)...)
	if !advanced {
		steps = append(steps, communityAccess(group, r, 1), communityAccess(group, r, 2))
	}
	check := func() error {
		if err := b.rowActive(scCommunity+".8."+ci, "the community"); err != nil {
			return err
		}
		return b.octetsAre(scVacmS2G+".3."+lenIdx([]int{2}, c.sec), group, "the community's group")
	}
	if station == nil {
		return []scPlan{{"every station", append(append(steps, stationStep(nil, cb, tag, []byte{0, 0, 0, 0, 0xFF, 0xFF})), b.everyIPv6Steps(cb, tag)...), check}}, nil
	}
	with := func(mask []byte) []scStep {
		return append(append([]scStep{}, steps...), stationStep(station, cb, tag, mask))
	}
	full := bytes.Repeat([]byte{0xFF}, len(station.bytes))
	return []scPlan{
		{"no mask, as the switch's own station row", with([]byte{}), check},
		{"a mask of the whole address and any port", with(cat(full, []byte{0, 0})), check},
	}, nil
}

// planModifyCommunity changes a community's access: its mode and view, its
// group, or from one kind to the other. Its string and station stay.
func (b *scBundle) planModifyCommunity(key, r map[string]any, self SnmpSelf) ([]scPlan, error) {
	name, err := communityName(r)
	if err != nil {
		return nil, err
	}
	c := scCommunityRow{name: latin1Of(name)}
	c.sec = cat([]byte("SNR-"), c.name, make([]byte, 4))
	idx := keyIndex(key)
	if idx != "" {
		row := rowAt(tableRows(b.walk(scCommunity), scCommunity), idx)
		if row == nil || !row.has(3) {
			return nil, Fail("This community no longer exists on the switch. List the communities again.")
		}
		c.name, c.sec = valBytes(row.cols[2]), valBytes(row.cols[3])
		name = snmpx.JSUTF8(c.name)
	}
	advanced := r["type"] == "advanced"
	if err := self.guard(b, r, name, nil); err != nil {
		return nil, err
	}
	own := c.ownGroup()
	access := b.ownAccess(own)
	groupIs := func(g []byte) func() error {
		return func() error {
			return b.octetsAre(scVacmS2G+".3."+lenIdx([]int{2}, c.sec), g, "the community's group")
		}
	}
	if advanced {
		group, err := b.groupPick(prop(r, "group"))
		if err != nil {
			return nil, err
		}
		steps := b.groupSteps(c.sec, group)
		for _, a := range access {
			steps = append(steps, scStep{title: "Remove the community's own access (vacmAccessTable)", vbs: destroy(scVacmAccess + ".9." + joinIdx(a.idx))})
		}
		return []scPlan{{"", steps, groupIs(group)}}, nil
	}
	mapped := rowAt(tableRows(b.walk(scVacmS2G), scVacmS2G), lenIdx([]int{2}, c.sec))
	readV, writeV := communityViews(r)
	var steps []scStep
	for _, a := range access {
		ag := joinIdx(a.idx)
		steps = append(steps, scStep{title: "Update community access mode and view (vacmAccessTable)", required: true,
			vbs:  []snmpx.SetVB{vbOctet(scVacmAccess+".5."+ag, latin1Of(readV)), vbOctet(scVacmAccess+".6."+ag, latin1Of(writeV)), vbOctet(scVacmAccess+".7."+ag, latin1Of(readV))},
			undo: []snmpx.SetVB{vbOctet(scVacmAccess+".5."+ag, valBytes(a.cols[5])), vbOctet(scVacmAccess+".6."+ag, valBytes(a.cols[6])), vbOctet(scVacmAccess+".7."+ag, valBytes(a.cols[7]))}})
	}
	if len(access) == 0 {
		for _, m := range []int{1, 2} {
			st := communityAccess(own, r, m)
			st.title, st.required = "Give the community its own access (vacmAccessTable)", true
			steps = append(steps, st)
		}
	}
	if mapped == nil || !bytes.Equal(valBytes(mapped.cols[3]), own) {
		steps = append(steps, b.groupSteps(c.sec, own)...)
	}
	return []scPlan{{"", steps, func() error {
		for _, a := range b.ownAccess(own) {
			if !bytes.Equal(valBytes(a.cols[5]), latin1Of(readV)) || !bytes.Equal(valBytes(a.cols[6]), latin1Of(writeV)) {
				return Fail("The switch took the change but the community's access does not read back.")
			}
		}
		return groupIs(own)()
	}}}, nil
}
