// Package labtests holds the supervised tests run on a real switch
// (cmd/lab test, and cmd/lab run on the lab switch). Each one records the
// switch's state, makes its writes through the app's own routes (the Go
// server on 127.0.0.1) or its page's own write code, reads them back and
// puts everything back. None saves the configuration.
// docs/SWITCH-NOTES.md says what each one proved.
package labtests

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Args are what a test is run with.
type Args struct {
	Host, OutDir string
	// Extra are the arguments between the address and the results folder
	// (routed-port takes the port number).
	Extra []string
	// Pos are every positional argument after the address.
	Pos []string
	// Flags are --name or --name=value flags.
	Flags map[string]string
}

// Flag says whether --name was given.
func (a Args) Flag(name string) bool { _, ok := a.Flags[name]; return ok }

// Test is one supervised test.
type Test struct {
	Name string
	// Usage is the line after the program name: "<address> [results folder]" when empty.
	Usage string
	// ExtraArgs is how many positional arguments come between the address
	// and the results folder.
	ExtraArgs int
	// Minutes a run may take before cmd/lab run stops it (default 15).
	Minutes int
	// NotInAll leaves it out of "all", with the reason; it still runs when named.
	NotInAll string
	// SNMP sets the raw reads' timeout and retries (default 5 s, 1 retry).
	SNMP *labkit.Options
	// Run does the test and returns the exit code (k.Finish's).
	Run func(k *labkit.Kit, a Args) int
}

var tests = map[string]Test{}

func register(t Test) {
	if _, dup := tests[t.Name]; dup {
		panic("two tests named " + t.Name)
	}
	tests[t.Name] = t
}

// All is every test, by name.
func All() []Test {
	var out []Test
	for _, t := range tests {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Get is the test called name.
func Get(name string) (Test, bool) { t, ok := tests[name]; return t, ok }

// Main runs one test from the command line: <address> [extra...] [results folder] [--flags].
func Main(t Test, args []string) int {
	a := Args{Flags: map[string]string{}}
	var pos []string
	for _, s := range args {
		if strings.HasPrefix(s, "--") {
			k, v, _ := strings.Cut(s[2:], "=")
			a.Flags[k] = v
		} else {
			pos = append(pos, s)
		}
	}
	comm := os.Getenv("SBS_COMM")
	if len(pos) < 1+t.ExtraArgs || comm == "" {
		u := t.Usage
		if u == "" {
			u = "<address> [results folder]"
		}
		fmt.Fprintln(os.Stderr, "Usage: SBS_COMM=<community> lab test "+t.Name+" "+u)
		return 2
	}
	a.Host = pos[0]
	a.Pos = pos[1:]
	a.Extra = pos[1 : 1+t.ExtraArgs]
	if len(pos) > 1+t.ExtraArgs {
		a.OutDir = pos[1+t.ExtraArgs]
	}
	var k *labkit.Kit
	if t.SNMP != nil {
		k = labkit.New(t.Name, a.Host, comm, a.OutDir, *t.SNMP)
	} else {
		k = labkit.New(t.Name, a.Host, comm, a.OutDir)
	}
	code := 1
	func() {
		defer func() {
			if r := recover(); r != nil {
				k.Check("the test ran to the end", false, fmt.Sprint(r))
				code = k.Finish("", false, "-")
			}
		}()
		code = t.Run(k, a)
	}()
	return code
}
