package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/labtests"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

func repoRoot(t *testing.T) string {
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func namesOf(p []picked) []string {
	var n []string
	for _, x := range p {
		n = append(n, x.name)
	}
	return n
}

func TestAllLeavesOutTheTestsThatCannotBeUndone(t *testing.T) {
	all := labtests.All()
	have := map[string]bool{}
	notInAll := 0
	for _, x := range all {
		have[x.Name] = true
		if x.NotInAll != "" {
			notInAll++
		}
	}
	for _, n := range []string{"vlans", "routed-port", "acl", "aaa", "dhcp-security", "ssh-host-key"} {
		if !have[n] {
			t.Errorf("no test %s", n)
		}
	}
	got, unknown := selectTests("all")
	if len(unknown) > 0 || len(got) != len(all)-notInAll || notInAll == 0 {
		t.Errorf("all: %d of %d (%d not in all), unknown %v", len(got), len(all), notInAll, unknown)
	}
	for _, p := range got {
		if p.test.NotInAll != "" {
			t.Errorf("all has %s", p.name)
		}
	}
}

func TestTestsArePickedByNameWithFlags(t *testing.T) {
	got, unknown := selectTests("vlans, switch-test-ports.js ssh-host-key nope")
	if strings.Join(namesOf(got), ",") != "vlans,ports,ssh-host-key" || strings.Join(unknown, ",") != "nope" {
		t.Errorf("picked %v, unknown %v", namesOf(got), unknown)
	}
	got, unknown = selectTests("maint:roundtrip, maint:Bad, maint:roundtrip")
	if len(got) != 1 || got[0].name != "maint:roundtrip" || strings.Join(got[0].flags, " ") != "--roundtrip" || strings.Join(unknown, ",") != "maint:Bad" {
		t.Errorf("flags: %+v, unknown %v", got, unknown)
	}
	if e := defaultExtra(labtests.Test{Name: "routed-port"}); strings.Join(e, " ") != "4" {
		t.Errorf("routed-port runs on %v", e)
	}
}

// The live workflow, read as text: what matters is what a fork or a
// package cannot reach.
func TestTheLiveWorkflowStartsOnlyByHandAndGivesTheSecretToNoBuild(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "live-switch-tests.yml"))
	if err != nil {
		t.Fatal(err)
	}
	live := string(raw)
	between := func(a, b string) string {
		i := strings.Index(live, a)
		j := strings.Index(live[i+1:], b)
		if i < 0 || j < 0 {
			t.Fatalf("no %q .. %q in the workflow", a, b)
		}
		return live[i : i+1+j]
	}
	on := between("\non:", "\npermissions:")
	if !strings.Contains(on, "workflow_dispatch:") || regexp.MustCompile(`pull_request|push:|issue|workflow_run|schedule`).MatchString(on) {
		t.Errorf("starts on: %s", on)
	}
	for _, want := range []string{"runs-on: [self-hosted, sbs-lab]", "SBS_LAB_HOST: 192.168.98.253",
		"if: always() && steps.backup.outcome == 'success'", "concurrency:\n  group: lab-switch\n  cancel-in-progress: false"} {
		if !strings.Contains(live, want) {
			t.Errorf("the workflow lacks %q", want)
		}
	}
	// The community is only in step env, never the job's, and not before
	// the program is built.
	if strings.Contains(between("    env:\n", "    steps:"), "secrets.") {
		t.Error("the job's env has a secret")
	}
	if strings.Contains(between("    steps:", "- name: Check the community"), "secrets.") {
		t.Error("a secret reaches the checkout or the build")
	}
	// Inputs reach the program through env, never pasted into a command line.
	if regexp.MustCompile(`run:.*\$\{\{ *(inputs|github\.event)`).MatchString(live) {
		t.Error("an input is pasted into a command")
	}
	if regexp.MustCompile(`(?i)setup-node|npm |node `).MatchString(live) {
		t.Error("the workflow still uses Node")
	}
}

func TestNoOtherWorkflowCanReachTheSelfHostedRunner(t *testing.T) {
	dir := filepath.Join(repoRoot(t), ".github", "workflows")
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !regexp.MustCompile(`\.ya?ml$`).MatchString(e.Name()) || e.Name() == "live-switch-tests.yml" {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if regexp.MustCompile(`self-hosted|sbs-lab`).Match(raw) {
			t.Errorf("%s names the lab runner", e.Name())
		}
	}
}

func TestTheRunnerGuardRefusesPullRequestsForksAndOtherWorkflows(t *testing.T) {
	root := repoRoot(t)
	if runtime.GOOS == "windows" {
		t.Skip("a bash test")
	}
	guard := filepath.Join(root, "lab-runner", "job-started-guard.sh")
	const wf = "josvitt/sbs-management-tool/.github/workflows/live-switch-tests.yml@refs/heads/main"
	run := func(env map[string]string) int {
		cmd := exec.Command("bash", guard)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GITHUB_REPOSITORY=josvitt/sbs-management-tool", "GITHUB_WORKFLOW_REF=" + wf}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		if err := cmd.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			t.Fatal(err)
		}
		return 0
	}
	for _, ev := range []string{"workflow_dispatch", "push"} {
		if c := run(map[string]string{"GITHUB_EVENT_NAME": ev}); c != 0 {
			t.Errorf("%s refused (%d)", ev, c)
		}
	}
	for _, ev := range []string{"pull_request", "pull_request_target", "issue_comment", "workflow_run", ""} {
		if c := run(map[string]string{"GITHUB_EVENT_NAME": ev}); c != 1 {
			t.Errorf("%q let through (%d)", ev, c)
		}
	}
	if run(map[string]string{"GITHUB_EVENT_NAME": "workflow_dispatch", "GITHUB_REPOSITORY": "someone/sbs-management-tool"}) != 1 {
		t.Error("another repository let through")
	}
	if run(map[string]string{"GITHUB_EVENT_NAME": "push", "GITHUB_WORKFLOW_REF": "josvitt/sbs-management-tool/.github/workflows/ci.yml@refs/heads/x"}) != 1 {
		t.Error("another workflow let through")
	}
	ev := filepath.Join(t.TempDir(), "event.json")
	b, _ := json.Marshal(map[string]any{"repository": map[string]any{"fork": true}})
	os.WriteFile(ev, b, 0o644)
	if run(map[string]string{"GITHUB_EVENT_NAME": "push", "GITHUB_EVENT_PATH": ev}) != 1 {
		t.Error("a fork let through")
	}
	// The PowerShell guard says the same.
	ps, _ := os.ReadFile(filepath.Join(root, "lab-runner", "job-started-guard.ps1"))
	for _, want := range []string{`@('push', 'workflow_dispatch', 'schedule') -notcontains $env:GITHUB_EVENT_NAME`, `$Repo = 'josvitt/sbs-management-tool'`, `live-switch-tests.yml@`} {
		if !strings.Contains(string(ps), want) {
			t.Errorf("the PowerShell guard lacks %q", want)
		}
	}
}

// Node was removed in 2.84.0: no workflow sets it up or runs npm, and the
// repository has no package.json of its own (the bundle's is generated).
func TestNoWorkflowUsesNode(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, ".github", "workflows")
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if regexp.MustCompile(`setup-node|\bnpm (ci|test|run|install)\b|\bnode --test\b`).Match(raw) {
			t.Errorf("%s uses Node", e.Name())
		}
	}
	for _, f := range []string{"package.json", "package-lock.json", "tsconfig.json"} {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			t.Errorf("%s is back", f)
		}
	}
}
