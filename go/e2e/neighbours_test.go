package e2e

import "testing"

// The recording of .253 (LLDP detail read on 4 Dec 2026): two phones on
// gi1/0/1 and gi1/0/2, both negotiating 1000 full; gi1/0/1 has speed
// negotiation off at the switch's end. The phone on gi1/0/1 reports voice
// and voice signalling policies it has not been given.
func TestNeighbourChecks(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "LLDP Statistics")
	p.GetByRole("heading", Name("Neighbour checks"), Level(3)).ToBeVisible()
	p.GetByText("1 link differs between the two ends.").ToBeVisible()
	p.GetByRole("row", Name(R(`gi1\/0\/1 .*Speed negotiation is off here and on at the other end`))).ToBeVisible()
	p.GetByRole("row", Name(R(`gi1\/0\/2 .*Matches`))).ToBeVisible()
	p.GetByRole("row", Name(R(`gi1\/0\/1 .*Voice signalling Not set`))).ToBeVisible()
	p.GetByRole("row", Name(R(`gi1\/0\/2 .*6\.4 W 6\.4 W`))).ToBeVisible()
	p.GetByRole("row", Name(R(`gi1\/0\/1 .*17 \/ 17 µs`))).ToBeVisible()
	p.GetByRole("row", Name(R(`^gi1\/0\/1 359 178 0 1 Off 0 \/ 0$`))).ToBeVisible()
}

// .253 had no LACP channel and no denies on 4 Dec 2026; added here as the
// MIBs lay them out.
func TestNeighbourLACPMemberAndDeny(t *testing.T) {
	const s, d = "1.2.840.10006.300.43.1.2.2.1", "1.2.840.10006.300.43.1.2.3.1"
	p := open(t, v(s+".1.5", tCnt, 120), v(s+".5.5", tCnt, 0), v(s+".6.5", tCnt, 121),
		v(d+".3.5", tInt, 2), v(d+".11.5", tCnt, 1), v(d+".12.5", tCnt, 4),
		v(vendor+".88.42.1.2.3", tInt, 37))
	openSection(p, "Administration", "Discovery - LLDP", "LLDP Statistics")
	p.GetByRole("row", Name(R(`^gi1\/0\/5 Waiting 120 \/ 121 0 1 4$`))).ToBeVisible()
	openSection(p, "Access Control", "IPv4-Based ACL")
	p.GetByRole("heading", Name("Packets denied"), Level(3)).ToBeVisible()
	p.GetByRole("row", Name(R(`^gi1\/0\/3 37$`))).ToBeVisible()
}
