package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

var labelChars = regexp.MustCompile(`(?i)[^a-z0-9-]`)

func guardStep(verb string, args []string) int {
	host := positional(args)
	if host == "" {
		usage()
	}
	dirFlag := flag(args, "dir")
	label := labelChars.ReplaceAllString(flag(args, "label"), "")
	dir, err := labkit.RunDir(os.Getenv, dirFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	root, err := testswitch.Root()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	g, err := labkit.NewGuard(host, os.Getenv("SBS_COMM"), dir, labkit.TftpPortFromEnv(), root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	switch verb {
	case "backup":
		if err := g.Backup(); err != nil {
			return failed(verb, err)
		}
		if dirFlag == "" {
			keep, _ := strconv.Atoi(os.Getenv("SBS_LAB_KEEP"))
			if keep <= 0 {
				keep = 30
			}
			if gone := labkit.PruneBackups(filepath.Dir(dir), keep); len(gone) > 0 {
				fmt.Printf("Removed %d old backup folder(s).\n", len(gone))
			}
		}
		return 0
	case "compare":
		if _, up := g.WaitForSwitch(15 * time.Minute); !up {
			fmt.Println("DIFFERS: the switch does not answer")
			return 1
		}
		if label == "" {
			label = "compare"
		}
		c, err := g.Compare(label)
		if err != nil {
			return failed(verb, err)
		}
		if c.Same() {
			fmt.Println("SAME AS THE BACKUP")
			return 0
		}
		fmt.Println("DIFFERS: running " + labkit.DescribeChanges(c.Running) + "; startup " + labkit.DescribeChanges(c.Startup))
		return 1
	}
	if label == "" {
		label = "final"
	}
	ok, steps := g.Restore(label)
	for _, s := range steps {
		fmt.Println("  " + g.Hide(s))
	}
	if ok {
		fmt.Println("RESTORED OK")
		return 0
	}
	fmt.Println("NOT RESTORED (the diff files are in " + dir + " on this machine)")
	return 1
}

func failed(verb string, err error) int {
	msg := err.Error()
	if c := os.Getenv("SBS_COMM"); c != "" {
		msg = regexp.MustCompile(regexp.QuoteMeta(c)).ReplaceAllString(msg, "<C>")
	}
	fmt.Fprintln(os.Stderr, "lab "+verb+" failed: "+msg)
	return 1
}
