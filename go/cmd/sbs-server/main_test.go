package main

import "testing"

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
