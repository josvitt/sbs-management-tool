// Package service is the app's Windows service in Go (sbs-server -service),
// (docs/SERVER-STANDARD.md section 9):
//
//   - `install-service` (-service install) copies the program to
//     daemon/sbs-service.exe (daemon/ is protected, so an update never moves
//     it), registers that copy as the "SBS Management Tool" service under
//     LocalService, starts it and checks the dashboard answers.
//   - Windows runs `daemon\sbs-service.exe -service run`, which is the Host
//     below: it runs the starter of the version on disk (bin/, copied to
//     updates/run/ so the swap can rename bin/) and stays with it. When the
//     starter exits 75 the files changed and the new version's starter is
//     run at once; after any other exit it waits RestartWait and runs it
//     again. A stop closes the starter's stdin and waits StopWait.
//
// The copy in daemon/ is the one from install time: updates do not change
// it, so what it does is kept small, and everything that changes with a
// version runs in the starter.
package service

import (
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/starter"
	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

const (
	// RestartWait is the wait before the starter runs again after it ended
	// with anything but 75.
	RestartWait = 5 * time.Second
	// StopWait is how long a stop waits for the starter, which itself waits
	// starter.StopWait for the server.
	StopWait = 20 * time.Second
	// QuickRuns: after this many 75s in a row, each within a minute of its
	// start, the host waits RestartWait before the next.
	QuickRuns = 3
	// LogName is the starter's output in daemon/, kept to LogMax bytes.
	LogName = "sbs-service.log"
	LogMax  = 10 << 20
	// RunLogName is the starter's output when the app runs in the tray
	// (internal/desktop), beside the service's.
	RunLogName = "sbs-run.log"
)

// Host runs the starter and stays with it; the zero value of each setting
// is the default.
type Host struct {
	AppDir string
	Log    func(string)
	// Out takes the starter's output; nil is daemon/LogName.
	Out io.Writer
	Env []string
	// Program is the starter program and its arguments; nil is bin/'s
	// program with -start.
	Program     func(appDir string) (string, []string)
	Copy        bool // run a copy in updates/run/ (Windows)
	RestartWait time.Duration
	StopWait    time.Duration
	// Quick is how long a run that ended 75 counts as quick (a minute).
	Quick time.Duration
	// Interactive ends the host with the starter's code when it exits with
	// anything but 75 (the tray, -run), as scripts/run.js did.
	Interactive bool
}

// StarterProgram is the program in bin/ run as the starter.
func StarterProgram(appDir string) (string, []string) {
	file, _ := starter.Program(appDir)
	return file, []string{"-start", "-app", appDir}
}

// StarterCopy copies file to updates/run/ under a new name and returns the
// copy, deleting the older copies nothing holds.
func StarterCopy(appDir, file string) (string, error) {
	dir := filepath.Join(appDir, "updates", "run")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if es, err := os.ReadDir(dir); err == nil {
		for _, e := range es {
			_ = os.Remove(filepath.Join(dir, e.Name())) // in use: next time
		}
	}
	copy := filepath.Join(dir, "sbs-start-"+strconv.FormatInt(time.Now().UnixMilli(), 10)+filepath.Ext(file))
	if err := copyFile(file, copy); err != nil {
		return "", err
	}
	return copy, nil
}

// CopyProgram copies the program from to to (made executable).
func CopyProgram(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return copyFile(from, to)
}

// DashboardURL is the dashboard's address for a person: localhost, the
// port and, when it can be read, the install's dashboard key, which the
// page then keeps in a cookie (internal/dashkey).
func DashboardURL(appDir string, env []string) string {
	port := "3000"
	for _, kv := range env {
		if strings.HasPrefix(kv, "PORT=") && len(kv) > 5 {
			port = kv[5:]
		}
	}
	return dashkey.Link("http://localhost:"+port+"/", dashkey.Find(appDir, env))
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(to)
		return err
	}
	return out.Close()
}

// cappedLog is daemon/LogName as a writer that moves the log aside to .old
// whenever it reaches LogMax, so it never grows past about twice that.
type cappedLog struct {
	appDir string
	mu     sync.Mutex
	f      *os.File
	size   int64
}

func (l *cappedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil && l.size+int64(len(p)) > LogMax {
		_ = l.f.Close() // Windows cannot rename an open file
		l.f = nil
	}
	if l.f == nil {
		f, err := OpenLog(l.appDir) // moves a full log aside
		if err != nil {
			return len(p), nil // a log that cannot be written must not stop the starter
		}
		l.f, l.size = f, 0
		if fi, err := f.Stat(); err == nil {
			l.size = fi.Size()
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	if err != nil {
		return len(p), nil
	}
	return n, nil
}

func (l *cappedLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		_ = l.f.Close()
		l.f = nil
	}
	return nil
}

// OpenLog opens daemon/LogName to add to, moving a log past LogMax to
// LogName.old first.
func OpenLog(appDir string) (*os.File, error) { return OpenLogNamed(appDir, LogName) }

// OpenLogNamed is OpenLog for another log in daemon/ (the tray's, RunLogName).
func OpenLogNamed(appDir, name string) (*os.File, error) {
	dir := filepath.Join(appDir, "daemon")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, name)
	if fi, err := os.Stat(file); err == nil && fi.Size() > LogMax {
		_ = os.Rename(file, file+".old")
	}
	return os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

func (h *Host) defaults() {
	if h.Log == nil {
		h.Log = func(string) {}
	}
	if h.Env == nil {
		h.Env = os.Environ()
	}
	if h.Program == nil {
		h.Program = StarterProgram
	}
	if h.RestartWait == 0 {
		h.RestartWait = RestartWait
	}
	if h.StopWait == 0 {
		h.StopWait = StopWait
	}
	if h.Quick == 0 {
		h.Quick = time.Minute
	}
}

// Run runs the starter until stop closes, starting it again whenever it
// ends (Interactive: only on 75); the result is 0 after a stop, 1 when the
// starter cannot be run, and the starter's code when an interactive run ends.
func (h Host) Run(stop <-chan struct{}) int {
	h.defaults()
	job := starter.NewJob()
	quick := 0
	for {
		file, args := h.Program(h.AppDir)
		if _, err := os.Stat(file); err != nil {
			h.Log("The server program " + file + " is missing; the service stops")
			return 1
		}
		if h.Copy {
			if c, err := StarterCopy(h.AppDir, file); err == nil {
				file = c
			} else {
				h.Log("Could not copy the starter out of the install folder (" + err.Error() + "); running it where it is")
			}
		}
		began := time.Now()
		code, stopped, err := h.runOnce(job, file, args, stop)
		if err != nil {
			h.Log("Could not start " + filepath.Base(file) + ": " + err.Error())
			code = 1
		}
		if stopped {
			return 0
		}
		wait := h.RestartWait
		if code == updater.Restart {
			if time.Since(began) < h.Quick {
				quick++
			} else {
				quick = 0
			}
			if quick <= QuickRuns {
				h.Log("Starting the version now on disk")
				continue
			}
			h.Log("The starter asked to start again " + strconv.Itoa(quick) + " times in a row; waiting " + wait.String())
		} else if h.Interactive {
			return code
		} else {
			quick = 0
			h.Log("The starter exited (code " + strconv.Itoa(code) + "); starting it again in " + wait.String())
		}
		select {
		case <-stop:
			return 0
		case <-time.After(wait):
		}
	}
}

// runOnce runs the starter and waits for it: its exit code, and whether it
// ended because the host was asked to stop.
func (h Host) runOnce(job *starter.Job, file string, args []string, stop <-chan struct{}) (int, bool, error) {
	out := h.Out
	if out == nil {
		// Through a writer that keeps the log to LogMax while the starter
		// runs: handed the file itself, the starter would write to it for
		// as long as it lives, and what it writes includes text from
		// switches and from UDP packets anyone can send.
		l := &cappedLog{appDir: h.AppDir}
		defer l.Close()
		out = l
	}
	c := exec.Command(file, args...)
	c.Dir = h.AppDir
	c.Env = append(append([]string{}, h.Env...), "SBS_LAUNCHED=1")
	c.Stdout, c.Stderr = out, out
	starter.Hide(c)
	in, err := c.StdinPipe()
	if err != nil {
		return 1, false, err
	}
	if err := c.Start(); err != nil {
		return 1, false, err
	}
	job.Add(c.Process)
	exited := make(chan int, 1)
	go func() {
		_ = c.Wait()
		code := 1
		if c.ProcessState != nil && c.ProcessState.Exited() {
			code = c.ProcessState.ExitCode()
		}
		exited <- code
	}()
	select {
	case code := <-exited:
		return code, false, nil
	case <-stop:
	}
	_ = in.Close()
	select {
	case code := <-exited:
		return code, true, nil
	case <-time.After(h.StopWait):
		h.Log(filepath.Base(file) + " did not stop; ending it")
		_ = c.Process.Kill()
		return <-exited, true, nil
	}
}

// InstallOptions are the install's settings.
type InstallOptions struct {
	Say func(string)
	// LocalSystem keeps the service on LocalSystem (SBS_SERVICE_ACCOUNT).
	LocalSystem bool
	// Env is what the service gets of the installer's PORT and SBS_BIND.
	Env []string
}

// Answers says whether the dashboard answers within d, for the install.
func Answers(env []string, d time.Duration) bool {
	url := starter.AnswerURL(env)
	for end := time.Now().Add(d); ; time.Sleep(time.Second) {
		if starter.Answers(url) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}
