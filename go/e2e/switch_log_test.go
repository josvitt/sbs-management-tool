package e2e

import (
	"strconv"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The recording of .253 made on 2 Dec 2026: 73 messages in memory, info kept
// in memory and on the console, error in flash, two failed SSH sign-ins.
func TestSwitchLogCountsLevelsMessages(t *testing.T) {
	p := open(t)
	openSection(p, "Events and logs", "")
	p.GetByRole("heading", Name("Switch log"), Level(3)).ToBeVisible()
	p.GetByText("73 messages, newest first.").ToBeVisible()
	// 71 alert or emergency messages in memory, which the switch's own counters leave out
	p.GetByRole("definition").Filter(HasText(R(`^71$`))).ToBeVisible()
	p.GetByText("The switch’s own counters since it started: 19 notices, 974 information.").ToBeVisible()
	p.GetByRole("combobox", Name("Severities kept in the memory log")).ToHaveValue("info")
	p.GetByRole("combobox", Name("Severities kept in the flash log")).ToHaveValue("error")
}

func TestSwitchLogSetsTheMemoryLog(t *testing.T) {
	p := open(t)
	openSection(p, "Events and logs", "")
	memory := p.GetByRole("combobox", Name("Severities kept in the memory log"))
	memory.SelectOption("warning")
	p.GetByRole("row", Name(R(`^RAM memory logging`))).GetByRole("button", Name("Set")).Click()
	memory.ToHaveValue("warning")
	p.GetByText(R(`Set what the memory log keeps failed`)).ToHaveCount(0)
}

func TestFailedSignIns(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Who is signed in")
	p.GetByRole("heading", Name("Failed sign-ins"), Level(3)).ToBeVisible()
	p.GetByRole("row", Name(R(`SSH.*21`))).ToBeVisible()
}

// Port errors are read when the popup opens, so the recording has none:
// gi1/0/3's dot3 errors and queue 1 as .253 answered them on 2 Dec 2026
// (all zero, alignment unanswered), with 12 FCS errors and 5 drops on top.
func TestPortPopupDiagnosticsErrors(t *testing.T) {
	const dot3, q = "1.3.6.1.2.1.10.7.2.1", vendor + ".233.2.1"
	var vb []testswitch.Varbind
	for _, c := range []int{3, 4, 5, 7, 8, 9, 10, 11, 13, 16, 18} {
		n := 0
		if c == 3 {
			n = 12
		}
		vb = append(vb, v(dot3+"."+strconv.Itoa(c)+".3", tC64, n))
	}
	for _, c := range []int{4, 5, 6, 7} {
		n := 0
		if c == 6 {
			n = 5
		}
		vb = append(vb, v(q+"."+strconv.Itoa(c)+".3.1.1", tC64, n))
	}
	p := open(t, vb...)
	popup := openPort3(p)
	popup.GetByRole("button", Name("Diagnostics"), Exact()).Click()
	popup.GetByText("Errors in detail").ToBeVisible()
	popup.GetByText("CRC (FCS) errors").ToBeVisible()
	popup.GetByRole("definition").Filter(HasText(R(`^12$`))).ToBeVisible()
	popup.GetByText("5 packets dropped because a queue was full.").ToBeVisible()
}

func restartsCard(p *Page) Locator {
	return p.Locator(".panel").Filter(Has(p.GetByRole("heading", Name("Unexpected restarts"), Level(3))))
}

func TestRestartsNoneRecorded(t *testing.T) {
	p := open(t)
	openSection(p, "Events and logs", "")
	p.GetByRole("heading", Name("Unexpected restarts"), Level(3)).ToBeVisible()
	p.GetByText(R(`^Last started .+ ago\. The switch.s list of unexpected restarts is empty\. Some crashes leave it empty`)).ToBeVisible()
}

// .253 had no unexpected restarts on 2 Dec 2026; one is added here, laid
// out as the MIB gives it (the log table's columns).
func TestRestartsOneRecorded(t *testing.T) {
	const rs, at = vendor + ".82.2.26.1", ".2147483646"
	p := open(t, v(rs+".1"+at, tGauge, 1), v(rs+".2"+at, tStr, "28-Nov-2026 03:12:40"), v(rs+".3"+at, tStr, "SYSLOG"),
		v(rs+".4"+at, tInt, 0), v(rs+".5"+at, tStr, "OSFATAL"), v(rs+".6"+at, tStr, "%SYSLOG-F-OSFATAL: Watchdog expired\r\n"),
		v(vendor+".82.2.27.0", tInt, 1))
	openSection(p, "Events and logs", "")
	card := restartsCard(p)
	card.GetByText(R(`1 restart the switch lists as unexpected`)).ToBeVisible()
	card.GetByRole("row", Name(R(`28-Nov-2026 03:12:40`))).ToContainText("Watchdog expired")
	card.GetByRole("row", Name(R(`28-Nov-2026 03:12:40`))).ToContainText("Emergency")
}

// .253 after its crash on 3 Dec 2026: an empty restart list, and the crash
// report fatal_txt (716 bytes) on flash.
func TestRestartsCrashReportOnFlash(t *testing.T) {
	f := vendor + ".96.2.1"
	var arcs []string
	for _, b := range []byte("fatal_txt") {
		arcs = append(arcs, strconv.Itoa(int(b)))
	}
	fx := "." + strings.Join(arcs, ".")
	p := open(t, v(f+".2"+fx, tStr, []byte{3}), v(f+".3"+fx, tInt, 716), v(f+".4"+fx, tStr, "03-Dec-2026"),
		v(f+".5"+fx, tStr, "14:44:10"), v(f+".6"+fx, tInt, 1), v(f+".7"+fx, tInt, 716), v(f+".8"+fx, tStr, "flash://fatal_txt"))
	openSection(p, "Events and logs", "")
	card := restartsCard(p)
	card.GetByText(R(`list of unexpected restarts is empty, but it saved a crash report\.`)).ToBeVisible()
	card.GetByText("Crash report on flash").ToBeVisible()
	card.GetByText(R(`The switch wrote fatal_txt on 03-Dec-2026 14:44:10`)).ToBeVisible()
	card.GetByRole("button", Name("Show report")).ToBeVisible()
}

// The recording of .253 made on 4 Dec 2026: SSH, HTTP, HTTPS and the CWA
// ports listening on IPv4 and IPv6, six UDP ports, no connection open.
func TestOpenConnectionsListening(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Who is signed in")
	p.GetByRole("heading", Name("Open connections"), Level(3)).ToBeVisible()
	p.GetByText("No one is connected over SSH, Telnet or the web pages now.").ToBeVisible()
	p.GetByRole("row", Name(R(`^SSH 22 TCP IPv4, IPv6$`))).ToBeVisible()
	p.GetByRole("row", Name(R(`^CWA HTTPS 40004 TCP`))).ToBeVisible()
	p.GetByRole("row", Name(R(`^NTP 123 UDP IPv4$`))).ToBeVisible()
	p.GetByText("The switch has turned away no SNMP request since it started.").ToBeVisible()
}

// One HTTPS connection, laid out as the MIB gives it.
func TestOpenConnectionsOneOpen(t *testing.T) {
	const tcp, conn = "1.3.6.1.2.1.6.16.1", ".1.4.192.0.2.253.443.1.4.203.0.113.5.51544"
	p := open(t, v(tcp+".7"+conn, tInt, 5), v(tcp+".8"+conn, tStr, "HTTPS"))
	openSection(p, "Security", "Who is signed in")
	p.GetByRole("row", Name(R(`203\.0\.113\.5:51544 192\.0\.2\.253:443 HTTPS Open`))).ToBeVisible()
}
