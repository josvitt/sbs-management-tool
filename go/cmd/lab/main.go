// Command lab runs the supervised switch tests and guards the lab switch
// around them (docs/LAB-RUNNER.md, .github/workflows/live-switch-tests.yml).
//
//	SBS_COMM=<community> lab test <name> <address> [results folder] [--flag]
//	SBS_LAB_HOST=<lab switch> SBS_COMM=<community> lab backup|compare|restore <address> [--dir=<folder>] [--label=<name>]
//	SBS_LAB_HOST=<lab switch> SBS_COMM=<community> lab run <address> [--tests=all|name,name] [--results=<folder>] [--dir=<folder>]
//	lab list
//	SBS_COMM=<community> lab check
//
// backup, compare and restore touch only the address in SBS_LAB_HOST.
// In GitHub Actions the backup folder is SBS_LAB_BACKUP_DIR/run-<run
// id>-<attempt> on the runner; by hand, give --dir. Configurations are
// written only to that folder; what is printed names lines by their first
// words, never a secret.
//
// Exit codes: 0 done (restore: the switch matches the backup; run: every
// test passed and the switch matches); 1 not; 2 usage or a refused address;
// 3 (test) the app is running on this PC.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labtests"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	verb, args := os.Args[1], os.Args[2:]
	switch verb {
	case "test":
		if len(args) < 1 {
			usage()
		}
		t, ok := labtests.Get(args[0])
		if !ok {
			fmt.Fprintln(os.Stderr, "No test called "+args[0]+". Known: "+strings.Join(names(), ", "))
			os.Exit(2)
		}
		os.Exit(labtests.Main(t, args[1:]))
	case "backup", "compare", "restore":
		os.Exit(guardStep(verb, args))
	case "run":
		os.Exit(run(args))
	case "check":
		// The live workflow's first step: the secret is there.
		if os.Getenv("SBS_COMM") == "" {
			fmt.Fprintln(os.Stderr, "The repository secret SBS_LAB_COMMUNITY is not set (docs/LAB-RUNNER.md, step 4).")
			os.Exit(1)
		}
		fmt.Println("The community secret is set.")
	case "list":
		for _, t := range labtests.All() {
			extra := ""
			if t.NotInAll != "" {
				extra = " (not in all: " + t.NotInAll + ")"
			}
			fmt.Println(t.Name + extra)
		}
	default:
		usage()
	}
}

func names() []string {
	var n []string
	for _, t := range labtests.All() {
		n = append(n, t.Name)
	}
	return n
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage:
  SBS_COMM=<community> lab test <name> <address> [results folder] [--flag]
  SBS_LAB_HOST=<lab switch> SBS_COMM=<community> lab backup|compare|restore <address> [--dir=<folder>] [--label=<name>]
  SBS_LAB_HOST=<lab switch> SBS_COMM=<community> lab run <address> [--tests=all|name,name] [--results=<folder>] [--dir=<folder>]
  lab list`)
	os.Exit(2)
}

// flag is --name=value among args.
func flag(args []string, name string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--"+name+"="); ok {
			return v
		}
	}
	return ""
}

// positional is the first argument that is not a flag.
func positional(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			return a
		}
	}
	return ""
}
