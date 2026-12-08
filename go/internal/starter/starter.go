// Package starter is the app's starter (sbs-server -start). It runs the update step at start
// (updater.StartUp), starts the server program as a child process and stays
// with it (docs/UPDATE-PROTOCOL.md section 4):
//
//   - Stopping. When its own stdin closes (under a wrapper that sets
//     SBS_LAUNCHED=1) or on Ctrl+C or SIGTERM, it closes the server's stdin,
//     the server's signal to save and exit, and waits StopWait before ending
//     it. On Windows the server is in a job object that ends it with the
//     starter, so a killed starter never leaves it holding the port.
//   - Restarting. When the server exits 75 (it prepared an update, or was
//     asked to go back), the update step runs again. When that changed the
//     files the starter exits 75 itself, so what started it runs the new
//     version's starter; otherwise it starts the server again (MaxRestarts
//     times, then it exits 75). Any other exit of the server is the
//     starter's exit, with the same code.
//   - Confirming. After an update, the new version is marked good once the
//     server has answered HTTP and kept running for ConfirmAfter.
//
// The starter must not run from inside the install folder on Windows: the
// swap renames bin/, which Windows refuses while a program in it runs. What
// starts it copies it to updates/run/ first (the service, the tray, -run).
package starter

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

const (
	ConfirmAfter = 60 * time.Second
	AnswerPoll   = 2 * time.Second
	StopWait     = 10 * time.Second
	// MaxRestarts is how often the server is started again within one
	// starter before it leaves the restart to whatever started it.
	MaxRestarts = 5
)

// Options are the starter's settings; the zero value of each is the default.
type Options struct {
	AppDir       string
	Log          func(string)
	Env          []string                               // the server's environment (os.Environ())
	Program      func(appDir string) (string, []string) // the server program and its arguments
	ConfirmAfter time.Duration
	Poll         time.Duration
	StopWait     time.Duration
	Stop         <-chan struct{} // closed to stop (the tests); stdin and signals otherwise
}

// ProgramName is the server program built for this machine, in bin/.
func ProgramName() string {
	name := "sbs-server-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// Program is the server program in the install folder and its arguments:
// bin/'s, or in a single-file install (no bin/ program) the program beside
// the data, appfiles.SingleName.
func Program(appDir string) (string, []string) {
	file := filepath.Join(appDir, "bin", ProgramName())
	if _, err := os.Stat(file); err != nil {
		if single := filepath.Join(appDir, appfiles.SingleName()); fileExists(single) {
			file = single
		}
	}
	return file, []string{"-app", appDir}
}

func fileExists(f string) bool {
	st, err := os.Stat(f)
	return err == nil && !st.IsDir()
}

func envValue(env []string, key string) string {
	v := ""
	for _, kv := range env {
		if len(kv) > len(key) && kv[:len(key)+1] == key+"=" {
			v = kv[len(key)+1:]
		}
	}
	return v
}

// AnswerURL is where to ask whether the server answers: its port, on the
// address it listens on.
func AnswerURL(env []string) string {
	port, err := strconv.Atoi(envValue(env, "PORT"))
	if err != nil || port <= 0 {
		port = 3000
	}
	host := envValue(env, "SBS_BIND")
	if host == "" || host == "0.0.0.0" || host == "::" || host == "localhost" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

// Answers says whether anything answers HTTP at url (any status).
func Answers(url string) bool {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get(url)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, r.Body)
	r.Body.Close()
	return true
}

// Main starts the server and stays with it; the result is the starter's
// exit code.
func Main(o Options) int {
	if o.Log == nil {
		o.Log = func(string) {}
	}
	if o.Env == nil {
		o.Env = os.Environ()
	}
	if o.Program == nil {
		o.Program = Program
	}
	if o.ConfirmAfter == 0 {
		o.ConfirmAfter = ConfirmAfter
	}
	if o.Poll == 0 {
		o.Poll = AnswerPoll
	}
	if o.StopWait == 0 {
		o.StopWait = StopWait
	}
	logUpdate := func(m string) { o.Log("[update] " + m) }

	if updater.StartUp(o.AppDir, logUpdate) == updater.Restart {
		o.Log("Starting the version now on disk")
		return updater.Restart
	}

	stop := make(chan struct{})
	var stopOnce sync.Once
	stopNow := func() { stopOnce.Do(func() { close(stop) }) }
	if o.Stop != nil {
		go func() { <-o.Stop; stopNow() }()
	} else {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(sig)
		go func() { <-sig; stopNow() }()
		if os.Getenv("SBS_LAUNCHED") == "1" {
			go func() { _, _ = io.Copy(io.Discard, os.Stdin); stopNow() }()
		}
	}

	job := NewJob()
	restarts := 0
	for {
		code, stopped, err := run(o, job, stop)
		if err != nil {
			o.Log("Could not start " + filepath.Base(err.file) + ": " + err.msg)
			return 1
		}
		if stopped {
			return code
		}
		if code != updater.Restart {
			return code
		}
		// The server asked to be started again: finish the update step it prepared.
		if updater.StartUp(o.AppDir, logUpdate) == updater.Restart {
			o.Log("Starting the version now on disk")
			return updater.Restart
		}
		restarts++
		if restarts > MaxRestarts {
			return updater.Restart
		}
		o.Log("Starting the server again")
	}
}

type startErr struct{ file, msg string }

// run starts the server once and waits for it: its exit code, and whether
// it ended because the starter was asked to stop.
func run(o Options, job *Job, stop <-chan struct{}) (int, bool, *startErr) {
	file, args := o.Program(o.AppDir)
	if _, err := os.Stat(file); err != nil {
		return 1, false, &startErr{file, "it is missing. In a copy of the source, build it with: cd go && go build -o ../bin/" + filepath.Base(file) + " ./cmd/sbs-server"}
	}
	c := exec.Command(file, args...)
	c.Dir = o.AppDir
	c.Env = append(append([]string{}, o.Env...), "SBS_LAUNCHED=1")
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	Hide(c)
	in, err := c.StdinPipe()
	if err != nil {
		return 1, false, &startErr{file, err.Error()}
	}
	if err := c.Start(); err != nil {
		return 1, false, &startErr{file, err.Error()}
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

	// Confirm an updated version once it answers and keeps running.
	done := make(chan struct{})
	defer close(done)
	go func() {
		a := updater.ReadJSON(updater.PathsOf(o.AppDir).Applied)
		if a == nil || a["confirmed"] == true {
			return
		}
		url := AnswerURL(o.Env)
		for !Answers(url) {
			select {
			case <-done:
				return
			case <-time.After(o.Poll):
			}
		}
		o.Log("The server answers; marking this version good after " + strconv.Itoa(int(o.ConfirmAfter/time.Second)) + " s if it keeps running")
		select {
		case <-done:
		case <-time.After(o.ConfirmAfter):
			updater.Confirm(o.AppDir, o.Log)
		}
	}()

	select {
	case code := <-exited:
		if code != updater.Restart {
			o.Log(filepath.Base(file) + " exited (code " + strconv.Itoa(code) + ")")
		}
		return code, false, nil
	case <-stop:
	}
	_ = in.Close()
	select {
	case code := <-exited:
		return code, true, nil
	case <-time.After(o.StopWait):
		o.Log(filepath.Base(file) + " did not stop; ending it")
		_ = c.Process.Kill()
		return <-exited, true, nil
	}
}
