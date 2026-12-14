package e2e

import (
	"fmt"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// Watch > Statistics: one page per page of the switch's Status and
// Statistics, with the switch's names, from the recording of .253 (its
// counters from the OID survey of 11-12 Dec 2026).
func TestStatisticsPagesShowTheSwitchCounters(t *testing.T) {
	p := open(t)
	openSection(p, "Statistics", "Interface")
	p.GetByRole("heading", Name("Interface"), Level(2)).ToBeVisible()
	card := p.Locator("#card-b_ifstats")
	card.GetByText("Receive Statistics").ToBeVisible()
	card.GetByRole("row", Name(R(`^gi1/0/1 473,945,375 651,784 208 5,495 166,152$`))).ToBeVisible()

	openSection(p, "Statistics", "Etherlike")
	p.Locator("#card-b_etherlike").GetByRole("columnheader", Name("Frame Check Sequence (FCS) Errors")).ToBeVisible()

	openSection(p, "Statistics", "RMON Statistics")
	p.Locator("#card-b_rmonstats").GetByRole("row", Name(R(`^gi1/0/1 473,452,300 0 818,882 `))).ToBeVisible()

	openSection(p, "Statistics", "sFlow Statistics")
	p.Locator("#card-b_sflowstats").GetByRole("columnheader", Name("Datagrams Sent to Receiver")).ToBeVisible()

	// GVRP is off on .253: the switch's own words, and no table.
	openSection(p, "Statistics", "GVRP")
	p.GetByText(R(`^GVRP is currently disabled`)).ToBeVisible()

	// Policers count only in QoS advanced mode; .253 is in basic mode.
	openSection(p, "Statistics", "QoS Statistics")
	p.Locator("#card-b_singlepol").GetByText(R(`not in CoS/QoS Advanced mode`)).ToBeVisible()
	p.Locator("#card-b_aggpol").GetByText(R(`not in CoS/QoS Advanced mode`)).ToBeVisible()
}

// With GVRP on, its Received, Transmitted and error counters show per port.
func TestStatisticsGvrpWhenOn(t *testing.T) {
	gvrp := "1.3.6.1.4.1.9.6.1.101.64"
	// The switch answers every column of a port's rows; most are 0 here.
	vbs := []testswitch.Varbind{v("1.3.6.1.2.1.17.7.1.1.5.0", tInt, 1)}
	for col := 1; col <= 12; col++ {
		n := 0
		switch col {
		case 1:
			n = 12
		case 12:
			n = 4
		}
		vbs = append(vbs, v(fmt.Sprintf("%s.4.1.%d.3", gvrp, col), tCnt, n))
	}
	for _, col := range []int{1, 2, 3, 5, 6} {
		n := 0
		if col == 6 {
			n = 2
		}
		vbs = append(vbs, v(fmt.Sprintf("%s.5.1.%d.3", gvrp, col), tCnt, n))
	}
	p := open(t, vbs...)
	openSection(p, "Statistics", "GVRP")
	card := p.Locator("#card-b_gvrpstats")
	card.GetByText("GVRP Error Statistics").ToBeVisible()
	card.GetByRole("row", Name(R(`^gi1/0/3 12 0 0 0 0 0$`))).ToBeVisible()
	card.GetByRole("row", Name(R(`^gi1/0/3 0 0 0 0 0 4$`))).ToBeVisible()
	card.GetByRole("row", Name(R(`^gi1/0/3 0 0 0 0 2$`))).ToBeVisible()
}

// A capture point's buffer, in KB as the switch's page shows it (the size
// is kept in MB).
func TestStatisticsBufferOfACapturePoint(t *testing.T) {
	opc := "1.3.6.1.4.1.9.6.1.101.248.1.1"
	at := ".3.99.112.117" // "cpu"
	p := open(t, v(opc+".1"+at, tStr, "cpu"), v(opc+".2"+at, tInt, 1), v(opc+".3"+at, tCnt, 5), v(opc+".4"+at, tCnt, 2432),
		v(opc+".5"+at, tCnt, 9191), v(opc+".6"+at, tCnt, 0), v(opc+".7"+at, tCnt, 0), v(opc+".13"+at, tInt, 2), v(opc+".14"+at, tInt, 1))
	openSection(p, "Statistics", "Buffer Statistics")
	p.Locator("#card-b_bufstats").GetByRole("row", Name(R(`^cpu inactive Linear 5,120 9,191 2,432 0 0$`))).ToBeVisible()
}
