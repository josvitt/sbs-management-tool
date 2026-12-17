//go:build windows

package desktop

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/josvitt/sbs-management-tool/go/internal/autostart"
	"github.com/josvitt/sbs-management-tool/go/internal/service"
	"github.com/josvitt/sbs-management-tool/go/internal/starter"
	"golang.org/x/sys/windows"
)

const (
	// Title is the name on the icon's tooltip and on message boxes.
	Title = "SBS Management Tool"
	// RunName is the program's copy in daemon/ that runs the tray.
	RunName = "sbs-run.exe"
	// AnswerWait is how long -open waits for the dashboard to answer.
	AnswerWait = 60 * time.Second
)

var (
	pAttachConsole  = kernel.NewProc("AttachConsole")
	pShellExecuteEx = shell32.NewProc("ShellExecuteExW")
	errCancelled    = errors.New("cancelled")
)

// ---- the command prompt and message boxes ----

func stdHandleOK(which uint32) bool {
	h, err := windows.GetStdHandle(which)
	if err != nil || h == 0 || h == windows.InvalidHandle {
		return false
	}
	t, _ := windows.GetFileType(h)
	return t != windows.FILE_TYPE_UNKNOWN
}

// AttachConsole gives the program somewhere to write: the output it was
// given (a pipe or a file), else the window of the command prompt it was
// run from. False when it has neither (started from Explorer, the tray or
// Windows).
func AttachConsole() bool {
	if stdHandleOK(windows.STD_OUTPUT_HANDLE) {
		return true
	}
	if r, _, _ := pAttachConsole.Call(uintptr(^uint32(0))); r == 0 { // ATTACH_PARENT_PROCESS
		return false
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = f, f
		// The prompt has its line already; start on a new one.
		_, _ = f.WriteString("\r\n")
	}
	if !stdHandleOK(windows.STD_INPUT_HANDLE) {
		if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
			os.Stdin = f
		}
	}
	return true
}

const (
	mbOK            = 0x0
	mbYesNo         = 0x4
	mbIconError     = 0x10
	mbIconQuestion  = 0x20
	mbIconWarning   = 0x30
	mbIconInfo      = 0x40
	mbSetForeground = 0x10000
	mbTopmost       = 0x40000
	idYes           = 6
)

func messageBox(text string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n"))
	c, _ := windows.UTF16PtrFromString(Title)
	r, _ := windows.MessageBox(0, t, c, flags|mbSetForeground|mbTopmost)
	return r
}

// ShowMessage shows text in a message box, as an error when bad.
func ShowMessage(text string, bad bool) {
	icon := uint32(mbIconInfo)
	if bad {
		icon = mbIconError
	}
	messageBox(text, mbOK|icon)
}

// Ask asks a yes or no question; true for Yes.
func Ask(text string) bool { return messageBox(text, mbYesNo|mbIconQuestion) == idYes }

// ---- -tray: hand over to the copy in daemon\ ----

func selfPath() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	return exe, err
}

// Start is -tray: when the app already answers (running in the tray or as
// the service) it opens the dashboard; otherwise it starts a copy of this
// program in daemon\ with -tray-run and ends.
func Start(appDir string, open bool) int {
	env := os.Environ()
	if starter.Answers(starter.AnswerURL(env)) {
		if open {
			OpenBrowser(service.DashboardURL(appDir, env))
		}
		return 0
	}
	// Private before the program is copied into it and run (-tray-run
	// says any warning in its log).
	if err := service.PrivateFolder(appDir, func(string) {}); err != nil {
		ShowMessage(err.Error(), true)
		return 1
	}
	exe, err := selfPath()
	if err != nil {
		ShowMessage("Could not start: "+err.Error(), true)
		return 1
	}
	run := filepath.Join(appDir, "daemon", RunName)
	if !strings.EqualFold(filepath.Clean(exe), filepath.Clean(run)) {
		if err := service.CopyProgram(exe, run); err != nil {
			// In use: the app is starting already.
			if open && service.Answers(env, 30*time.Second) {
				OpenBrowser(service.DashboardURL(appDir, env))
				return 0
			}
			ShowMessage("Could not copy the program to\n"+run+"\n("+err.Error()+").\n\n"+
				"Is the app already running? Look for its icon in the notification area, beside the clock.", true)
			return 1
		}
	}
	args := []string{"-tray-run", "-app", appDir}
	if open {
		args = append(args, "-open")
	}
	c := exec.Command(run, args...)
	c.Dir = appDir
	if err := c.Start(); err != nil {
		ShowMessage("Could not start "+run+": "+err.Error(), true)
		return 1
	}
	_ = c.Process.Release()
	return 0
}

// ---- -tray-run: the app with its icon ----

type app struct {
	dir  string
	env  []string
	out  io.Writer
	open bool

	mu       sync.Mutex
	tray     *Tray
	stop     chan struct{}
	done     chan int
	busy     bool // installing the service
	quitting bool
	code     int

	watching sync.Once // the notifications watcher, started once the app answers
	notifier bool      // -notify: a service install's icon (notifier_windows.go)
}

// Run is -tray-run: the app, its icon, and the dashboard opened once it
// answers when open is set. It returns when Quit is chosen or the app
// stops on its own.
func Run(appDir string, open bool) int {
	name, _ := windows.UTF16PtrFromString(`Local\SBSManagementTool-` + autostart.FolderKey(appDir))
	lock, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		// Another one runs this folder: show its dashboard.
		if lock != 0 {
			windows.CloseHandle(lock)
		}
		if open && service.Answers(os.Environ(), 30*time.Second) {
			OpenBrowser(service.DashboardURL(appDir, os.Environ()))
		}
		return 0
	}
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	a := &app{dir: appDir, env: os.Environ(), open: open, out: io.Discard}
	if starter.Answers(starter.AnswerURL(a.env)) {
		// The service (or another program) answers already.
		if open {
			OpenBrowser(a.url())
		}
		return 0
	}
	if f, err := service.OpenLogNamed(appDir, service.RunLogName); err == nil {
		defer f.Close()
		a.out = f
	}
	a.log("Started in the notification area, " + appDir)
	if err := service.PrivateFolder(appDir, a.log); err != nil {
		a.log(err.Error())
		ShowMessage(err.Error(), true)
		return 1
	}
	a.startHost()
	go a.watchAnswer()
	err = RunTray(Title+" (starting)", a.menu, func(t *Tray) {
		t.BalloonClick = func() { OpenBrowser(a.url()) }
		a.mu.Lock()
		a.tray = t
		a.mu.Unlock()
	})
	if err != nil {
		// No notification area (no Explorer): run without the icon until
		// the app stops on its own.
		a.log("No tray icon (" + err.Error() + "); running without it")
		a.mu.Lock()
		done := a.done
		a.mu.Unlock()
		return <-done
	}
	a.stopHost()
	a.log("Quit")
	return a.code
}

func (a *app) url() string { return service.DashboardURL(a.dir, a.env) }

func (a *app) log(m string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, _ = io.WriteString(a.out, "["+time.Now().UTC().Format("2006-01-02T15:04:05.000Z")+"] [INFO] [tray] "+m+"\r\n")
}

// startHost runs the starter of the version on disk, as the service does.
func (a *app) startHost() {
	stop, done := make(chan struct{}), make(chan int, 1)
	a.mu.Lock()
	a.stop, a.done = stop, done
	a.mu.Unlock()
	h := service.Host{AppDir: a.dir, Out: lockedWriter{a}, Copy: true, Interactive: true, Env: a.env,
		Log: func(m string) { a.log(m) }}
	go func() {
		code := h.Run(stop)
		done <- code
		select {
		case <-stop: // asked to stop
		default:
			a.stoppedOnItsOwn(code)
		}
	}()
}

// lockedWriter writes the starter's output to the log between the tray's
// own lines.
type lockedWriter struct{ a *app }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.out.Write(p)
}

// stopHost stops the starter and waits for it.
func (a *app) stopHost() {
	a.mu.Lock()
	stop, done := a.stop, a.done
	a.stop = nil
	a.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	<-done
}

func (a *app) setTip(tip string) {
	a.mu.Lock()
	t := a.tray
	a.mu.Unlock()
	if t != nil {
		t.SetTip(tip)
	}
}

func (a *app) quitTray() {
	a.mu.Lock()
	a.quitting = true
	t := a.tray
	a.mu.Unlock()
	if t != nil {
		t.Quit()
	}
}

// watchAnswer sets the tooltip once the dashboard answers, and opens it
// when asked to.
func (a *app) watchAnswer() {
	if service.Answers(a.env, AnswerWait) {
		a.setTip(Title + "\n" + a.url())
		a.watching.Do(func() { go a.watchNotifications() })
		a.mu.Lock()
		open := a.open
		a.open = false // once
		a.mu.Unlock()
		if open {
			OpenBrowser(a.url())
		}
		return
	}
	a.setTip(Title + " (not answering - see the logs)")
}

// stoppedOnItsOwn: the server could not start or stopped, and is not
// coming back; say why and end.
func (a *app) stoppedOnItsOwn(code int) {
	a.mu.Lock()
	a.code = code
	a.stop = nil
	quitting := a.quitting
	a.mu.Unlock()
	if quitting {
		return
	}
	a.log("The app stopped (code " + strconv.Itoa(code) + ")")
	text := "SBS Management Tool stopped (code " + strconv.Itoa(code) + ")."
	if tail := service.LogTailNamed(a.dir, service.RunLogName, 6); tail != "" {
		text += "\n\nThe last lines it wrote:\n" + tail
	}
	text += "\n\nThe full logs are in " + filepath.Join(a.dir, "logs") + " and " + filepath.Join(a.dir, "daemon", service.RunLogName) + "."
	ShowMessage(text, true) // before the tray ends, which ends the program
	a.quitTray()
}

func (a *app) notBusy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.busy
}

func (a *app) menu() []MenuItem {
	return []MenuItem{
		{Label: "Open the dashboard", Default: true, Do: func() { OpenBrowser(a.url()) }},
		{Label: "Open the logs folder", Do: a.openLogs},
		{},
		{Label: "Show notifications", Checked: func() bool { return notificationsOn(a.dir) },
			Do: func() { a.toggleNotifications() }},
		{Label: "Start when I sign in", Checked: func() bool { return autostartOn(a.dir) }, Enabled: a.notBusy,
			Do: func() { a.toggleAutostart() }},
		{Label: "Install as a Windows service...", Enabled: a.notBusy, Do: func() { go a.installService() }},
		{},
		{Label: "Quit", Enabled: a.notBusy, Do: func() {
			a.setTip(Title + " (stopping)")
			go func() {
				a.mu.Lock()
				a.quitting = true
				a.mu.Unlock()
				a.stopHost()
				a.quitTray()
			}()
		}},
	}
}

func (a *app) openLogs() {
	dir := filepath.Join(a.dir, "logs")
	_ = os.MkdirAll(dir, 0o755)
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(dir)
	_ = windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// ---- Start when I sign in ----

// AutostartCommand is what Windows runs at sign-in: the program of the
// version on disk (bin\'s, or the single program) with -tray, which hands
// over to daemon\ as a double-click does, without opening the browser.
// An update that changes which program that is points the sign-in start
// at the new one (autostart.Repoint).
func AutostartCommand(appDir string) string {
	prog, _ := starter.Program(appDir)
	return autostart.Command(prog, appDir)
}

func autostartOn(appDir string) bool { return autostart.On(appDir) }

func setAutostart(appDir string, on bool) error {
	return autostart.Set(appDir, AutostartCommand(appDir), on)
}

func (a *app) toggleAutostart() {
	on := !autostartOn(a.dir)
	if err := setAutostart(a.dir, on); err != nil {
		ShowMessage("Could not change the sign-in start: "+err.Error(), true)
		return
	}
	if on {
		a.log("Starts when " + os.Getenv("USERNAME") + " signs in: " + AutostartCommand(a.dir))
	} else {
		a.log("No longer starts at sign-in")
	}
}

// ---- Install as a Windows service ----

type shellExecuteInfo struct {
	size          uint32
	mask          uint32
	hwnd          uintptr
	verb          *uint16
	file          *uint16
	params        *uint16
	dir           *uint16
	show          int32
	instApp       uintptr
	idList        uintptr
	class         *uint16
	keyClass      uintptr
	hotKey        uint32
	iconOrMonitor uintptr
	process       windows.Handle
}

// runElevated runs file with params as administrator (Windows asks the
// person) and waits for it: its exit code, or errCancelled when the person
// said no.
func runElevated(file, params, dir string) (uint32, error) {
	info := shellExecuteInfo{mask: 0x40 | 0x100} // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC
	info.size = uint32(unsafe.Sizeof(info))
	info.verb, _ = windows.UTF16PtrFromString("runas")
	info.file, _ = windows.UTF16PtrFromString(file)
	info.params, _ = windows.UTF16PtrFromString(params)
	info.dir, _ = windows.UTF16PtrFromString(dir)
	info.show = windows.SW_HIDE
	if r, _, err := pShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, errCancelled
		}
		return 0, err
	}
	if info.process == 0 {
		return 0, errors.New("Windows gave no process to wait for")
	}
	defer windows.CloseHandle(info.process)
	_, _ = windows.WaitForSingleObject(info.process, windows.INFINITE)
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return 0, err
	}
	return code, nil
}

// installService moves this folder's app from the tray to the Windows
// service: it stops the app here, runs -service install as administrator
// (which says how it went in a message box), and on success ends the tray
// and the sign-in start. Otherwise the app starts here again.
func (a *app) installService() {
	if p := service.UserProfileFolder(a.dir, nil); p != "" {
		ShowMessage("The service can't run from this folder, because it is inside the user profile "+p+":\n"+a.dir+
			"\n\nQuit the app, move the whole folder somewhere outside C:\\Users (for example C:\\sbs-management-tool), "+
			"start it from there and choose Install as a Windows service again. Your switches, history and logs move with the folder.", true)
		return
	}
	if !Ask("Install SBS Management Tool as a Windows service?\n\n" +
		"The service starts with Windows, before anyone signs in, and keeps collecting from your switches with no icon here. " +
		"Windows asks for administrator permission.\n\n" +
		"Installing makes this folder private: only administrators and the service can open it.\n\n" +
		"The app stops here while it installs.") {
		return
	}
	exe, err := selfPath()
	if err != nil {
		ShowMessage("Could not install: "+err.Error(), true)
		return
	}
	a.mu.Lock()
	a.busy = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()
	a.setTip(Title + " (installing the service)")
	a.log("Installing the Windows service")
	a.stopHost()
	code, err := runElevated(exe, "-service install -app "+autostart.QuoteArg(a.dir), a.dir)
	switch {
	case err == nil && code == 0:
		a.log("The service is installed; the tray ends")
		_ = setAutostart(a.dir, false)
		// The install kept a copy of the dashboard key for this user
		// (the folder is closed to them now): open the dashboard with it.
		OpenBrowser(a.url())
		// The icon that shows the service's notifications, as this user
		// (the install ran as administrator and set it up for sign-in).
		if err := StartNotifier(a.dir); err != nil {
			a.log("Could not start the notifications icon: " + err.Error())
		}
		a.quitTray()
		return
	case errors.Is(err, errCancelled):
		a.log("Service install cancelled")
	case err != nil:
		a.log("Service install failed: " + err.Error())
		ShowMessage("Could not run the install: "+err.Error(), true)
	default:
		a.log("Service install failed (code " + strconv.FormatUint(uint64(code), 10) + ")")
	}
	a.setTip(Title + " (starting)")
	a.startHost()
	go a.watchAnswer()
}
