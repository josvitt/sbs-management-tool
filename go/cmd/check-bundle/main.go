// Command check-bundle checks a release bundle (scripts/build-bundle.sh) the
// way the PC will use it, with no network: CI runs it on Linux and on
// Windows before a bundle can be released.
//
//		cd go && go run ./cmd/check-bundle ../dist/sbs-management-tool-v<version>.tar.gz
//
//	 1. Its SHA-256 matches the .sha256 file beside it.
//	 2. The updater's own reader (updater.ExtractTarGz) unpacks it whole:
//	    nothing skipped, so no file is lost on the PC.
//	 3. package.json says the version the file name says.
//	 4. It holds only what a release needs: package.json and the program
//	    for each machine in bin/.
//	 5. The program for this machine passes -check in the unpacked folder, as
//	    the updater checks a release, and says the version.
//	 6. That program runs there, answers the page and /api/state, and stops
//	    when its stdin closes, as the starter stops it.
//	 7. The Windows program is a windowed one with the app's icon, so Windows
//	    opens no command window for it (go/internal/desktop).
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "check-bundle failed: "+format+"\n", a...)
	os.Exit(1)
}

var nameRe = regexp.MustCompile(`^sbs-management-tool-v(\d+\.\d+\.\d+)\.tar\.gz$`)

// programs are the programs every bundle carries in bin/.
var programs = []string{"sbs-server-linux-amd64", "sbs-server-linux-arm64", "sbs-server-windows-amd64.exe"}

func main() {
	if len(os.Args) != 2 {
		fail("give the path of a sbs-management-tool-v<version>.tar.gz")
	}
	file, _ := filepath.Abs(os.Args[1])
	m := nameRe.FindStringSubmatch(filepath.Base(file))
	if m == nil {
		fail("%s is not named sbs-management-tool-v<version>.tar.gz", filepath.Base(file))
	}
	version := m[1]

	// 1.
	gz, err := os.ReadFile(file)
	if err != nil {
		fail("%v", err)
	}
	s := sha256.Sum256(gz)
	sum := hex.EncodeToString(s[:])
	listed, err := os.ReadFile(file + ".sha256")
	if err != nil {
		fail("%s.sha256 is missing", filepath.Base(file))
	}
	if f := strings.Fields(string(listed)); len(f) == 0 || f[0] != sum {
		fail("SHA-256 is %s, %s.sha256 says %s", sum, filepath.Base(file), strings.TrimSpace(string(listed)))
	}
	fmt.Println("SHA-256 " + sum)

	// 2.
	dir, err := os.MkdirTemp("", "sbs-bundle-")
	if err != nil {
		fail("%v", err)
	}
	defer os.RemoveAll(dir)
	out, err := updater.ExtractTarGz(gz, dir, 1)
	if err != nil {
		fail("%v", err)
	}
	if out.Skipped != 0 {
		fail("%d entries could not be unpacked (links or devices)", out.Skipped)
	}
	fmt.Printf("Unpacked %d files\n", out.Files)

	// 3.
	if v, _ := updater.ReadJSON(filepath.Join(dir, "package.json"))["version"].(string); v != version {
		fail("package.json says %q, the file name says %s", v, version)
	}

	// 4.
	want := []string{"package.json"}
	for _, p := range programs {
		want = append(want, "bin/"+p)
	}
	sort.Strings(want)
	var have []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			have = append(have, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(have)
	if strings.Join(have, " ") != strings.Join(want, " ") {
		fail("the bundle holds %v, not %v", have, want)
	}

	// 5.
	prog := filepath.Join(dir, "bin", updater.ProgramName(runtime.GOOS, runtime.GOARCH))
	if _, err := os.Stat(prog); err != nil {
		fmt.Println("No program for this machine (" + runtime.GOOS + " " + runtime.GOARCH + "): -check and the start are not run here")
	} else {
		said, err := exec.Command(prog, "-check", "-app", dir).CombinedOutput()
		if err != nil || !strings.Contains(string(said), "sbs-server ok") {
			fail("-check said: %s (%v)", strings.TrimSpace(string(said)), err)
		}
		fmt.Println(strings.TrimSpace(string(said)))
		v, err := exec.Command(prog, "-version").Output()
		if err != nil || strings.TrimSpace(string(v)) != version {
			fail("-version said %q (%v), not %s", strings.TrimSpace(string(v)), err, version)
		}
		// 6.
		startCheck(prog, dir)
	}

	// 7.
	exe, err := pe.Open(filepath.Join(dir, "bin", "sbs-server-windows-amd64.exe"))
	if err != nil {
		fail("bin/sbs-server-windows-amd64.exe is not a Windows program: %v", err)
	}
	defer exe.Close()
	opt, ok := exe.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		fail("bin/sbs-server-windows-amd64.exe is not a 64-bit Windows program")
	}
	if opt.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		fail("bin/sbs-server-windows-amd64.exe is a console program (subsystem %d), so it opens a command window", opt.Subsystem)
	}
	if exe.Section(".rsrc") == nil {
		fail("bin/sbs-server-windows-amd64.exe carries no icon (no .rsrc section)")
	}
	fmt.Println("Windows program: windowed, with its icon")
	fmt.Println("check-bundle ok: " + filepath.Base(file))
}

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fail("%v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// startCheck starts prog as the starter does (SBS_LAUNCHED=1, its stdin a
// pipe) on free ports, checks the page and /api/state (refused without
// the dashboard key, answered with it), then closes its stdin and waits for
// it to end.
func startCheck(prog, dir string) {
	port := freePort()
	kb := make([]byte, 32)
	_, _ = rand.Read(kb)
	key := hex.EncodeToString(kb)
	c := exec.Command(prog, "-app", dir)
	c.Dir = dir
	c.Env = append(os.Environ(), "PORT="+strconv.Itoa(port), "SBS_LAUNCHED=1",
		"SYSLOG_PORT="+strconv.Itoa(freePort()), "TRAP_PORT="+strconv.Itoa(freePort()), "TFTP_PORT="+strconv.Itoa(freePort()),
		"SBS_COLLECTOR=0", dashkey.EnvName+"="+key)
	var logs strings.Builder
	c.Stdout, c.Stderr = &logs, &logs
	stdin, err := c.StdinPipe()
	if err != nil {
		fail("%v", err)
	}
	if err := c.Start(); err != nil {
		fail("could not start %s: %v", prog, err)
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	get := func(p string, h ...string) (int, string) {
		cl := http.Client{Timeout: 5 * time.Second}
		req, err := http.NewRequest("GET", base+p, nil)
		if err != nil {
			return 0, ""
		}
		if len(h) == 2 {
			req.Header.Set(h[0], h[1])
		}
		r, err := cl.Do(req)
		if err != nil {
			return 0, ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	var page string
	for end := time.Now().Add(60 * time.Second); ; time.Sleep(300 * time.Millisecond) {
		if code, body := get("/"); code == 200 {
			page = body
			break
		}
		select {
		case err := <-ended:
			fail("%s ended (%v) before it answered:\n%s", filepath.Base(prog), err, logs.String())
		default:
		}
		if time.Now().After(end) {
			_ = c.Process.Kill()
			fail("%s did not answer in 60 s:\n%s", filepath.Base(prog), logs.String())
		}
	}
	if !strings.Contains(strings.ToLower(page), "<html") {
		fail("the page is not HTML")
	}
	if code, _ := get("/api/state"); code != http.StatusUnauthorized {
		fail("/api/state without the dashboard key answered %d, not 401", code)
	}
	code, body := get("/api/state", dashkey.Header, key)
	if code != 200 || !json.Valid([]byte(body)) {
		fail("/api/state answered %d", code)
	}
	_ = stdin.Close()
	select {
	case err := <-ended:
		if err != nil {
			fail("%s ended with %v when its stdin closed:\n%s", filepath.Base(prog), err, logs.String())
		}
	case <-time.After(30 * time.Second):
		_ = c.Process.Kill()
		fail("%s did not stop when its stdin closed:\n%s", filepath.Base(prog), logs.String())
	}
	fmt.Println("start-check ok: " + filepath.Base(prog) + " answered on port " + strconv.Itoa(port) + " and stopped")
}
