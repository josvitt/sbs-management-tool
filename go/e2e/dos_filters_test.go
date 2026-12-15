package e2e

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The per-port DoS filter pages (Security > SYN Filtering, SYN Rate
// Protection, ICMP Filtering, IP Fragments Filtering), with DoS prevention
// at .253's defaults and then set to all rules.

func dosAll() []testswitch.Varbind { return over(dos(), v(vendor+".120.1.0", tInt, 2)) }

// Hidden until on (MODULE-STANDARD A5): while DoS prevention leaves out
// per-port rules, the page says which mode to choose, and names a filter
// the switch keeps.
func TestDoSFilterPagesWaitForPerPortRules(t *testing.T) {
	p := open(t, append(dos(), v(vendor+".120.8.1.6.4.2.192.0.2.0.255.255.255.0.0", tInt, 1))...)
	openSection(p, "Security", "Denial of Service Prevention", "ICMP Filtering")
	p.GetByText(R(`Set DoS Prevention to System-Level and Interface-Level Prevention .* Kept for when it is on: 1 filter\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).ToHaveCount(0)
}

func TestSYNFilteringAddsAndDeletesAFilter(t *testing.T) {
	p := open(t, dosAll()...)
	openSection(p, "Security", "Denial of Service Prevention", "SYN Filtering")
	p.GetByText(R(`^No filters\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add SYN filter"))
	dlg.GetByRole("textbox", Name("IP address")).Fill("192.0.2.10")
	dlg.GetByRole("textbox", Name("Network mask or prefix length")).Fill("32")
	dlg.GetByRole("combobox", Name("TCP Port")).SelectOption("22")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`192\.0\.2\.10 255\.255\.255\.255 22 \(SSH\)`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)
}

func TestSYNRateProtectionAddsALimitForAllAddresses(t *testing.T) {
	p := open(t, dosAll()...)
	openSection(p, "Security", "Denial of Service Prevention", "SYN Rate Protection")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add SYN rate limit"))
	dlg.GetByRole("combobox", Name("IP Address")).SelectOption("all")
	dlg.GetByRole("spinbutton", Name("SYN rate limit")).Fill("150")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByText("The SYN rate limit is 199 to 1000 packets a second.").ToBeVisible()
	dlg.GetByRole("spinbutton", Name("SYN rate limit")).Fill("300")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`All addresses\s+300`))).ToBeVisible()
}

// A filter the switch holds shows on its own page only.
func TestIPFragmentsFilteringShowsTheSwitchFilters(t *testing.T) {
	p := open(t, append(dosAll(), v(vendor+".120.8.1.6.4.3.0.0.0.0.0.0.0.0.0", tInt, 1), v(vendor+".120.8.1.6.4.2.192.0.2.0.255.255.255.0.0", tInt, 1))...)
	openSection(p, "Security", "Denial of Service Prevention", "IP Fragments Filtering")
	p.GetByRole("row", Name(R(`All addresses`))).ToHaveCount(1)
	p.GetByRole("row", Name(R(`192\.0\.2\.0`))).ToHaveCount(0)
}
