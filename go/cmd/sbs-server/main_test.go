package main

import (
	"strings"
	"testing"
)

// windowless: the starts with nowhere to write, which must not take a
// command prompt's window (the tray, the service as Windows runs it).
func TestWindowless(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"-tray"}, true},
		{[]string{"-tray", "-open", "-app", `C:\sbs`}, true},
		{[]string{"-app", `C:\sbs`, "-tray-run", "-open"}, true},
		{[]string{"--tray-run"}, true},
		{[]string{"-service", "run"}, true},
		{[]string{"-service=run", "-app", `C:\sbs`}, true},
		{[]string{"-service", "install"}, false},
		{[]string{"-check", "-app", `C:\sbs`}, false},
		{[]string{"-run"}, false},
		{[]string{"-app", `C:\sbs`}, false},
		{nil, false},
	} {
		if got := windowless(c.args); got != c.want {
			t.Errorf("windowless(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestSubcommand(t *testing.T) {
	for _, c := range []struct{ in, want []string }{
		{[]string{"install-service"}, []string{"-service", "install"}},
		{[]string{"Uninstall-Service", "-app", `C:\sbs`}, []string{"-service", "uninstall", "-app", `C:\sbs`}},
		{[]string{"version"}, []string{"-version"}},
		{[]string{"-tray", "-open"}, []string{"-tray", "-open"}},
		{nil, nil},
	} {
		if got := subcommand(c.in); strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("subcommand(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
