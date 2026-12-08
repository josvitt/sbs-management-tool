package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/labtests"
)

// Runs the live switch tests one after another on the lab switch,
// unattended. The backup must already exist (lab backup). After each test
// the switch's running and startup configurations are compared with the
// backup. A test that left anything different is named, and the switch is
// put back (startup copied back, then a reboot) before the next test, so
// one test's leftovers never reach another. If that fails, the run stops.
//
// Test names are those of lab list; name:flag runs the test with --flag
// added. "all" is every test not marked NotInAll.

// picked is one test to run, with its flags.
type picked struct {
	name  string
	test  labtests.Test
	flags []string
}

var flagName = regexp.MustCompile(`^[a-z0-9-]+$`)

// selectTests is the tests a --tests value asks for, in the order given ("all" sorted).
func selectTests(spec string) (out []picked, unknown []string) {
	var want []string
	for _, w := range regexp.MustCompile(`[\s,]+`).Split(spec, -1) {
		if w = strings.TrimSpace(w); w != "" {
			want = append(want, w)
		}
	}
	if len(want) == 0 || (len(want) == 1 && want[0] == "all") {
		for _, t := range labtests.All() {
			if t.NotInAll == "" {
				out = append(out, picked{name: t.Name, test: t})
			}
		}
		return out, nil
	}
	seen := map[string]bool{}
	for _, w := range want {
		parts := strings.Split(w, ":")
		n := strings.TrimSuffix(strings.TrimPrefix(parts[0], "switch-test-"), ".js")
		t, ok := labtests.Get(n)
		bad := !ok
		var flags []string
		for _, f := range parts[1:] {
			if !flagName.MatchString(f) {
				bad = true
			}
			flags = append(flags, "--"+f)
		}
		if bad {
			unknown = append(unknown, w)
			continue
		}
		name := n
		for _, f := range parts[1:] {
			name += ":" + f
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, picked{name: name, test: t, flags: flags})
		}
	}
	return out, unknown
}

var closingWords = regexp.MustCompile(`\b(RESTORED OK|NOT RESTORED|NOT STARTED)\b`)

// self runs this program again with args, its output passed through.
// It returns the exit code (-1 when stopped), the last closing word seen and the last line.
func self(args []string, limit time.Duration) (code int, closing, last string) {
	exe, err := os.Executable()
	if err != nil {
		return 1, "", err.Error()
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return 1, "", err.Error()
	}
	var mu sync.Mutex
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			l := sc.Text()
			fmt.Println(l)
			mu.Lock()
			if m := closingWords.FindAllString(l, -1); len(m) > 0 {
				closing = m[len(m)-1]
			}
			if strings.TrimSpace(l) != "" {
				last = l
			}
			mu.Unlock()
		}
		io.Copy(io.Discard, out)
		close(done)
	}()
	timedOut := false
	var timer *time.Timer
	if limit > 0 {
		timer = time.AfterFunc(limit, func() { timedOut = true; cmd.Process.Kill() })
	}
	<-done
	err = cmd.Wait()
	if timer != nil {
		timer.Stop()
	}
	mu.Lock()
	defer mu.Unlock()
	if timedOut {
		return -1, "TIMED OUT", last
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), closing, last
		}
		return 1, closing, last
	}
	return 0, closing, last
}

type row struct {
	Name    string `json:"name"`
	Result  string `json:"result"`
	After   string `json:"after"`
	Seconds int    `json:"seconds"`
	OK      bool   `json:"ok"`
}

var unsafeChars = regexp.MustCompile(`[^a-z0-9-]`)

func run(args []string) int {
	host := positional(args)
	if host == "" {
		usage()
	}
	if _, err := labkit.AssertLabHost(host, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	dir, err := labkit.RunDir(os.Getenv, flag(args, "dir"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if _, err := os.Stat(filepath.Join(dir, "running.cfg")); err != nil {
		fmt.Fprintln(os.Stderr, "No backup in "+dir+": run lab backup first.")
		return 2
	}
	spec := flag(args, "tests")
	if spec == "" {
		spec = os.Getenv("LAB_TESTS")
	}
	tests, unknown := selectTests(spec)
	if len(unknown) > 0 {
		fmt.Fprintln(os.Stderr, "Unknown test(s): "+strings.Join(unknown, ", ")+". Known: "+strings.Join(names(), ", "))
		return 2
	}
	results := flag(args, "results")
	if results == "" {
		results = "lab-results"
	}
	results, _ = filepath.Abs(results)
	os.MkdirAll(results, 0o755)
	var list []string
	for _, t := range tests {
		list = append(list, t.name)
	}
	fmt.Printf("Running %d test(s) on %s: %s\n", len(tests), host, strings.Join(list, ", "))

	var rows []row
	stopped := ""
	for _, t := range tests {
		fmt.Println("\n======== " + t.name)
		t0 := time.Now()
		minutes := t.test.Minutes
		if minutes == 0 {
			minutes = 15
		}
		targs := append([]string{"test", t.test.Name, host}, defaultExtra(t.test)...)
		targs = append(append(targs, results), t.flags...)
		code, closing, _ := self(targs, time.Duration(minutes)*time.Minute)
		result := "PASSED"
		switch {
		case closing == "TIMED OUT":
			result = "TIMED OUT"
		case code == 0:
		case code == 3:
			result = "NOT RUN (the app is running on this machine)"
		default:
			result = "FAILED"
			if closing != "" {
				result += " (" + closing + ")"
			}
		}
		label := unsafeChars.ReplaceAllString(t.name, "")
		after := "as backed up"
		if c, _, last := self([]string{"compare", host, "--dir=" + dir, "--label=" + label}, 0); c != 0 {
			after = "left changes: " + strings.TrimPrefix(last, "DIFFERS: ")
			fmt.Println("!!! " + t.name + " " + after + "; putting the switch back before the next test")
			if rc, _, _ := self([]string{"restore", host, "--dir=" + dir, "--label=" + label}, 0); rc == 0 {
				after += "; put back"
			} else {
				after += "; NOT put back"
				stopped = t.name
			}
		}
		rows = append(rows, row{t.name, result, after, int(time.Since(t0).Seconds()), result == "PASSED"})
		fmt.Println("==> " + t.name + ": " + result + "; switch " + after)
		if stopped != "" {
			fmt.Println("STOPPED: the switch could not be put back after " + t.name + "; no further tests run.")
			break
		}
	}
	for _, t := range tests[len(rows):] {
		rows = append(rows, row{Name: t.name, Result: "NOT RUN"})
	}
	passed := 0
	for _, r := range rows {
		if r.OK {
			passed++
		}
	}
	note := fmt.Sprintf("%d of %d test(s) passed.", passed, len(rows))
	if stopped != "" {
		note = "**Stopped after " + stopped + ": the switch could not be put back.** " + note
	}
	md := "## Live switch tests on " + os.Getenv("SBS_LAB_HOST") + "\n\n| Test | Result | Switch after | Time |\n|---|---|---|---|\n"
	for _, r := range rows {
		md += fmt.Sprintf("| %s | %s | %s | %d s |\n", r.Name, r.Result, r.After, r.Seconds)
	}
	md += "\n" + note + "\n"
	if f := os.Getenv("GITHUB_STEP_SUMMARY"); f != "" {
		if fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fh.WriteString(md)
			fh.Close()
		}
	}
	sum, _ := json.MarshalIndent(map[string]any{"host": host, "rows": rows, "stopped": stopped}, "", "  ")
	os.WriteFile(filepath.Join(results, "summary.json"), append(sum, '\n'), 0o644)
	fmt.Println("\n" + note)
	if passed == len(rows) && stopped == "" {
		return 0
	}
	return 1
}

// defaultExtra is what an unattended run passes between the address and
// the results folder (routed-port: port 4).
func defaultExtra(t labtests.Test) []string {
	if t.Name == "routed-port" {
		return []string{"4"}
	}
	return nil
}
