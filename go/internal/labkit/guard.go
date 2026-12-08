package labkit

// Backup and restore of the lab switch around unattended live tests
// (cmd/lab-guard, cmd/lab-run, .github/workflows/live-switch-tests.yml).
//
// The switch tests put back what they change and never save to startup.
// This is the net under them:
//
//	backup   saves running to startup when they differ (so a reboot brings
//	         back exactly what was there), then keeps both configurations
//	         in a folder on the runner, never in the repository or the job
//	         log, since they hold the switch's secrets.
//	compare  reads running and startup again and names what differs from
//	         the backup, ignoring the "!" separator lines.
//	restore  waits for the switch to answer, cancels a scheduled reboot,
//	         copies the backed-up startup back when startup changed, and
//	         reboots when running differs, then compares again.
//
// Only the address in SBS_LAB_HOST is ever touched (AssertLabHost), so a
// mistyped address cannot reset a switch in use.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
)

const (
	oidDescr       = "1.3.6.1.2.1.1.1.0"
	oidUptime      = "1.3.6.1.2.1.1.3.0"
	oidSaved       = "1.3.6.1.4.1.9.6.1.101.1.13.0" // rlRunningCDBequalToStartupCDB
	oidRebootDelay = "1.3.6.1.4.1.9.6.1.101.1.10.0" // rlRebootDelay (TimeTicks)
	noReboot       = 4294967295
)

// secretLine marks a configuration line holding a secret. Such a line is
// never printed, only its first word.
var secretLine = regexp.MustCompile(`(?i)community|password|secret|key|hash|encrypted|snmp-server user|certificate|username`)

// AssertLabHost refuses any address but the lab switch named in SBS_LAB_HOST.
func AssertLabHost(host string, env func(string) string) (string, error) {
	allowed := strings.TrimSpace(env("SBS_LAB_HOST"))
	if allowed == "" {
		return "", errors.New("SBS_LAB_HOST is not set: it names the one lab switch these scripts may change.")
	}
	if strings.TrimSpace(host) != allowed {
		return "", fmt.Errorf("Refused: %s is not the lab switch (%s).", host, allowed)
	}
	return allowed, nil
}

// MaskLine is one configuration line as it may appear in a public job log:
// the first two words, or the first word alone when the line holds a secret.
func MaskLine(line string) string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return ""
	}
	if secretLine.MatchString(line) {
		return words[0] + " …"
	}
	if len(words) > 2 {
		return words[0] + " " + words[1] + " …"
	}
	return strings.Join(words, " ")
}

// Changes are the lines gone and new since the backup.
type Changes struct{ Dropped, Added []string }

// Same says nothing changed.
func (c Changes) Same() bool { return len(c.Dropped) == 0 && len(c.Added) == 0 }

func changesOf(a, b string) Changes {
	d, ad := cfgcopy.ConfigChanges(a, b)
	return Changes{d, ad}
}

// DescribeChanges is a short, log-safe description of changes.
func DescribeChanges(c Changes) string {
	part := func(lines []string, what string) string {
		var m []string
		for i, l := range lines {
			if i == 6 {
				break
			}
			m = append(m, MaskLine(l))
		}
		s := fmt.Sprintf("%d line(s) %s: %s", len(lines), what, strings.Join(m, "; "))
		if len(lines) > 6 {
			s += "; …"
		}
		return s
	}
	var parts []string
	if len(c.Dropped) > 0 {
		parts = append(parts, part(c.Dropped, "gone"))
	}
	if len(c.Added) > 0 {
		parts = append(parts, part(c.Added, "new"))
	}
	if len(parts) == 0 {
		return "no difference"
	}
	return strings.Join(parts, " | ")
}

// RunDir is the folder this run's backup lives in: SBS_LAB_BACKUP_DIR
// (default ~/sbs-lab-backups) / run-<GitHub run id>-<attempt>, or the
// folder given by hand.
func RunDir(env func(string) string, given string) (string, error) {
	if given != "" {
		return filepath.Abs(given)
	}
	root := env("SBS_LAB_BACKUP_DIR")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, "sbs-lab-backups")
	}
	if env("GITHUB_RUN_ID") == "" {
		return "", errors.New("Outside GitHub Actions, give the backup folder with --dir=<folder>.")
	}
	attempt := env("GITHUB_RUN_ATTEMPT")
	if attempt == "" {
		attempt = "1"
	}
	return filepath.Join(root, "run-"+env("GITHUB_RUN_ID")+"-"+attempt), nil
}

// PruneBackups keeps the newest keep run folders under root and removes the rest.
func PruneBackups(root string, keep int) []string {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	type d struct {
		name string
		t    time.Time
	}
	var ds []d
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "run-") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			ds = append(ds, d{e.Name(), fi.ModTime()})
		}
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].t.After(ds[j].t) })
	var gone []string
	for i := keep; i < len(ds); i++ {
		os.RemoveAll(filepath.Join(root, ds[i].name))
		gone = append(gone, ds[i].name)
	}
	return gone
}

// Guard backs up and restores the lab switch.
type Guard struct {
	Host, Community, Dir string
	TftpPort             int
	Say                  func(string)
	SettleAfterReboot    time.Duration
	target               snmpx.Target
	copier               *cfgcopy.Copier
}

// NewGuard is a guard for host, which must be SBS_LAB_HOST.
func NewGuard(host, community, dir string, tftpPort int, root string) (*Guard, error) {
	h, err := AssertLabHost(host, os.Getenv)
	if err != nil {
		return nil, err
	}
	if community == "" {
		return nil, errors.New("No community: set SBS_COMM.")
	}
	if dir == "" {
		return nil, errors.New("No backup folder given.")
	}
	g := &Guard{Host: h, Community: community, Dir: dir, TftpPort: tftpPort, SettleAfterReboot: 45 * time.Second,
		target: snmpx.Target{Host: h, Port: 161, Version: "2c", Community: community, TimeoutMs: 5000, Retries: 1}}
	g.Say = func(m string) {
		fmt.Println("[" + time.Now().UTC().Format("15:04:05") + "] " + strings.ReplaceAll(m, community, "<C>"))
	}
	_ = snmpx.LoadRules(root)
	db := mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))
	port := tftpPort
	if port == 0 {
		port = -1
	}
	g.copier = &cfgcopy.Copier{Host: h, TFTP: tftp.New(), TftpPort: port, Open: func() (*reads.R, error) {
		s, err := snmpx.Open(g.target)
		if err != nil {
			return nil, err
		}
		return reads.New(s, db), nil
	}}
	return g, nil
}

// read is values, or nil where the switch does not answer (it may be rebooting).
func (g *Guard) read(oids ...string) []any {
	out := make([]any, len(oids))
	s, err := snmpx.Open(g.target)
	if err != nil {
		return out
	}
	defer s.Close()
	vbs, err := s.Get(oids)
	if err != nil {
		return out
	}
	for i, v := range vbs {
		if i < len(out) && !v.IsError() {
			out[i] = v.Value
		}
	}
	return out
}

func (g *Guard) set(v snmpx.SetVB) error {
	s, err := snmpx.Open(g.target)
	if err != nil {
		return err
	}
	defer s.Close()
	_, err = s.Set([]snmpx.SetVB{v})
	return err
}

// State is what the switch says about itself.
type State struct {
	Answers bool
	Descr   string
	Uptime  int64
	Saved   *bool
}

// State reads the switch's description, uptime and saved flag.
func (g *Guard) State() State {
	v := g.read(oidDescr, oidUptime, oidSaved)
	st := State{Answers: v[0] != nil}
	if b, ok := v[0].([]byte); ok {
		st.Descr = strings.SplitN(string(b), "\n", 2)[0]
	}
	st.Uptime = toInt(v[1])
	if v[2] != nil {
		saved := toInt(v[2]) == 1
		st.Saved = &saved
	}
	return st
}

// WaitForSwitch waits until the switch answers, up to d.
func (g *Guard) WaitForSwitch(d time.Duration) (State, bool) {
	end := time.Now().Add(d)
	for {
		if st := g.State(); st.Answers {
			return st, true
		}
		if time.Now().After(end) {
			return State{}, false
		}
		time.Sleep(10 * time.Second)
	}
}

func (g *Guard) cancelScheduledReboot() (bool, error) {
	v := g.read(oidRebootDelay)
	if v[0] == nil || toInt(v[0]) == noReboot {
		return false, nil
	}
	g.Say(fmt.Sprintf("A reboot was scheduled on the switch (in %d s); cancelling it.", toInt(v[0])/100))
	return true, g.set(snmpx.SetVB{OID: oidRebootDelay, Type: 67, Value: int64(noReboot)})
}

func (g *Guard) fetch(kind string) (string, error) {
	// Reading straight after a copy or a reboot can stall (SWITCH-NOTES): one retry.
	r, err := g.copier.FetchConfig(kind, 60*time.Second)
	if err != nil {
		g.Say("  reading " + kind + " failed (" + err.Error() + "); trying once more")
		time.Sleep(5 * time.Second)
		if r, err = g.copier.FetchConfig(kind, 60*time.Second); err != nil {
			return "", err
		}
	}
	return Str(r["text"]), nil
}

func (g *Guard) save() (reads.M, error) {
	return g.copier.CopyConfig("running", "startup", 1, 5*time.Minute)
}

func (g *Guard) file(n string) string { return filepath.Join(g.Dir, n) }

func (g *Guard) saved() (running, startup string, err error) {
	r, err := os.ReadFile(g.file("running.cfg"))
	if err != nil {
		return "", "", err
	}
	s, err := os.ReadFile(g.file("startup.cfg"))
	return string(r), string(s), err
}

var unsafeLabel = regexp.MustCompile(`(?i)[^a-z0-9-]+`)

func (g *Guard) keepDiff(label string, c Changes) {
	os.WriteFile(g.file("diff-"+unsafeLabel.ReplaceAllString(label, "_")+".txt"),
		[]byte("Gone since the backup:\n"+strings.Join(c.Dropped, "\n")+"\n\nNew since the backup:\n"+strings.Join(c.Added, "\n")+"\n"), 0o600)
}

func lineCount(s string) int { return strings.Count(s, "\n") + 1 }

// Backup backs up running and startup, saving running first when they differ.
func (g *Guard) Backup() error {
	if err := os.MkdirAll(g.Dir, 0o700); err != nil {
		return err
	}
	st := g.State()
	if !st.Answers {
		return fmt.Errorf("The lab switch %s does not answer SNMP with this community.", g.Host)
	}
	g.Say("Lab switch " + g.Host + ": " + st.Descr)
	if _, err := g.cancelScheduledReboot(); err != nil {
		return err
	}
	savedFirst := st.Saved == nil || !*st.Saved
	if savedFirst {
		g.Say("Running has unsaved changes: saving running to startup first, so a reboot brings back exactly this configuration.")
		r, err := g.save()
		if err != nil {
			return err
		}
		state := Str(r["state"])
		if state == "" {
			state = "done"
		}
		g.Say("  saved (" + state + ")")
	}
	running, err := g.fetch("running")
	if err != nil {
		return err
	}
	startup, err := g.fetch("startup")
	if err != nil {
		return err
	}
	os.WriteFile(g.file("running.cfg"), []byte(running), 0o600)
	os.WriteFile(g.file("startup.cfg"), []byte(startup), 0o600)
	meta, _ := json.MarshalIndent(map[string]any{"host": g.Host, "at": time.Now().UTC().Format(time.RFC3339), "descr": st.Descr, "savedFirst": savedFirst,
		"runningLines": lineCount(running), "startupLines": lineCount(startup)}, "", "  ")
	os.WriteFile(g.file("state.json"), append(meta, '\n'), 0o600)
	g.Say(fmt.Sprintf("Backed up running (%d lines) and startup (%d lines) to %s", lineCount(running), lineCount(startup), g.Dir))
	return nil
}

// Comparison is what differs from the backup now.
type Comparison struct {
	Running, Startup Changes
}

// Same says running and startup both match the backup.
func (c Comparison) Same() bool { return c.Running.Same() && c.Startup.Same() }

// Compare reads running and startup and compares them with the backup.
func (g *Guard) Compare(label string) (Comparison, error) {
	if label == "" {
		label = "check"
	}
	bRun, bStart, err := g.saved()
	if err != nil {
		return Comparison{}, err
	}
	run, err := g.fetch("running")
	if err != nil {
		return Comparison{}, err
	}
	start, err := g.fetch("startup")
	if err != nil {
		return Comparison{}, err
	}
	c := Comparison{changesOf(bRun, run), changesOf(bStart, start)}
	if !c.Running.Same() {
		g.keepDiff(label+"-running", c.Running)
	}
	if !c.Startup.Same() {
		g.keepDiff(label+"-startup", c.Startup)
	}
	return c, nil
}

// Reboot reboots the switch now and waits (up to 15 minutes) for it to come back.
func (g *Guard) Reboot() bool {
	st0 := g.State()
	if err := g.set(snmpx.SetVB{OID: oidRebootDelay, Type: 67, Value: int64(200)}); err != nil {
		g.Say("  rlRebootDelay refused (" + err.Error() + "); rebooting with rndAction reset")
		g.set(reads.I("1.3.6.1.4.1.9.6.1.101.1.2.0", 1))
	}
	g.Say("  rebooting the lab switch; waiting for it to come back (up to 15 minutes)")
	t0 := time.Now()
	down := false
	for time.Since(t0) < 15*time.Minute {
		time.Sleep(10 * time.Second)
		st := g.State()
		if !st.Answers {
			down = true
			continue
		}
		if down || (st0.Answers && st.Uptime < st0.Uptime) {
			g.Say(fmt.Sprintf("  back after %d s; letting it settle", int(time.Since(t0).Seconds())))
			time.Sleep(g.SettleAfterReboot)
			return true
		}
	}
	return false
}

// Restore puts the switch back to the backup. label names the diff files kept on the runner.
func (g *Guard) Restore(label string) (ok bool, steps []string) {
	if label == "" {
		label = "check"
	}
	if _, up := g.WaitForSwitch(15 * time.Minute); !up {
		return false, []string{"the switch did not answer for 15 minutes"}
	}
	if c, err := g.cancelScheduledReboot(); err != nil {
		steps = append(steps, "could not cancel a scheduled reboot: "+err.Error())
	} else if c {
		steps = append(steps, "cancelled a scheduled reboot")
	}
	cmp, err := g.Compare(label)
	if err != nil {
		return false, append(steps, "could not read the configurations: "+err.Error())
	}
	if cmp.Same() {
		return true, append(steps, "running and startup match the backup")
	}
	bRun, bStart, _ := g.saved()
	if !cmp.Startup.Same() && cmp.Running.Same() && changesOf(bRun, bStart).Same() {
		// Running is the backed-up startup: saving it puts startup back
		// exactly, login banner included (a copied-in file cannot hold one).
		g.Say("  startup differs from the backup: " + DescribeChanges(cmp.Startup) + "; saving running, which is the backup, to startup")
		if _, err := g.save(); err != nil {
			steps = append(steps, "saving running to startup failed: "+err.Error())
		} else {
			steps = append(steps, "saved running (the backup) to startup")
		}
		if cmp, err = g.Compare(label + "-after-save"); err == nil && cmp.Same() {
			return true, append(steps, "running and startup match the backup")
		}
	}
	if !cmp.Startup.Same() {
		g.Say("  startup differs from the backup: " + DescribeChanges(cmp.Startup) + "; copying the backup back")
		r, err := g.copier.RestoreStartup(bStart, 0)
		if err != nil {
			steps = append(steps, "copying the backed-up startup back failed: "+err.Error())
		} else {
			s := "copied the backed-up startup back"
			if same, _ := r["same"].(bool); !same {
				s += fmt.Sprintf(" (%d line(s) still differ)", len(asStrings(r["dropped"]))+len(asStrings(r["added"])))
			}
			if left := asStrings(r["bannersLeftOut"]); len(left) > 0 {
				s += "; its " + strings.Join(left, ", ") + " banner left out"
			}
			steps = append(steps, s)
		}
	}
	if !cmp.Running.Same() {
		g.Say("  running differs from the backup: " + DescribeChanges(cmp.Running))
	}
	// A reboot loads startup, which is the backup: it undoes anything in running.
	if !g.Reboot() {
		return false, append(steps, "rebooted, but the switch did not come back within 15 minutes")
	}
	steps = append(steps, "rebooted")
	cmp, err = g.Compare(label + "-after-reboot")
	if err != nil {
		return false, append(steps, "could not read the configurations after the reboot: "+err.Error())
	}
	if !cmp.Same() {
		return false, append(steps, "still different after the reboot: running "+DescribeChanges(cmp.Running)+"; startup "+DescribeChanges(cmp.Startup))
	}
	return true, append(steps, "running and startup match the backup")
}

func asStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
		return out
	}
	return nil
}

// TftpPortFromEnv is TFTP_PORT, or 0 for the switch's 69.
func TftpPortFromEnv() int {
	n, _ := strconv.Atoi(os.Getenv("TFTP_PORT"))
	return n
}

// Hide takes the community out of a line.
func (g *Guard) Hide(s string) string { return strings.ReplaceAll(s, g.Community, "<C>") }
