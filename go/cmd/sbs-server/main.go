// Command sbs-server is the SBS Management Tool's server, run from an
// install folder (its working folder, or -app). The starter starts it
// (-start, internal/starter): PORT and SBS_BIND say where it listens, and
// with SBS_LAUNCHED=1 it stops when its stdin closes. It answers every route
// itself. With -start it is the starter instead (internal/starter), which
// runs the update step and starts the server in bin/. With -tray it is the
// app on a Windows desktop, with an icon by the clock and no window
// (internal/desktop); a double-click is -tray -open.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/api"
	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"github.com/josvitt/sbs-management-tool/go/internal/applog"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/desktop"
	"github.com/josvitt/sbs-management-tool/go/internal/service"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/starter"
)

func main() {
	if len(os.Args) == 1 && (appfiles.Embedded() || runtime.GOOS == "windows" && !desktop.AttachConsole()) {
		// Opened with no arguments (a double-click): run the app from its
		// own folder and open the dashboard.
		os.Exit(doubleClicked())
	}
	os.Args = append(os.Args[:1], subcommand(os.Args[1:])...)
	if runtime.GOOS == "windows" && !windowless(os.Args[1:]) {
		// A windowed program (no command window of its own): write to the
		// prompt it was run from, if any. -service install and uninstall
		// say how it went in a message box when there is none.
		hasConsole = desktop.AttachConsole()
		log.SetOutput(os.Stderr)
	}
	cwd, _ := os.Getwd()
	appDir := flag.String("app", cwd, "the install folder")
	check := flag.Bool("check", false, "check that the server starts in the install folder, then exit (the updater checks a downloaded release with it)")
	routes := flag.Bool("routes", false, "print the routes it answers as one JSON line after ROUTES, then exit (cmd/api-contract)")
	start := flag.Bool("start", false, "be the starter: run the update step, start the server in bin/ and stay with it (internal/starter)")
	runHere := flag.Bool("run", false, "run the app in this window: the starter, started again after an update, until Ctrl+C; internal/service")
	tray := flag.Bool("tray", false, "run the app with no window and an icon by the clock (a double-click, the sign-in start); internal/desktop")
	trayRun := flag.Bool("tray-run", false, "what -tray hands over to: the app and its icon, from the copy in daemon\\ (internal/desktop)")
	notifier := flag.Bool("notify", false, "show a service install's notifications from an icon by the clock (the person's sign-in start; internal/desktop)")
	open := flag.Bool("open", false, "with -run or -tray: open the dashboard in the browser once it answers")
	link := flag.Bool("link", false, "print the address that opens the dashboard with its key (internal/dashkey), then exit")
	showVersion := flag.Bool("version", false, "print the version the program was built for, then exit")
	svcAct := flag.String("service", "", "the Windows service: install, uninstall (the install-service and uninstall-service words) or run (what Windows starts); internal/service")
	flag.Parse()
	if *showVersion {
		v := appfiles.Version
		if v == "" {
			v = "(a build of the source)"
		}
		fmt.Println(v)
		return
	}
	if abs, err := filepath.Abs(*appDir); err == nil {
		*appDir = abs
	}
	if *link {
		os.Exit(printLink(*appDir))
	}
	appfiles.MarkVersion(*appDir)
	if *notifier {
		if runtime.GOOS != "windows" {
			fmt.Fprintln(os.Stderr, "-notify is for Windows")
			os.Exit(2)
		}
		os.Exit(desktop.RunNotifier(*appDir))
	}
	if *tray || *trayRun {
		if runtime.GOOS != "windows" {
			os.Exit(runInWindow(*appDir, true))
		}
		if *trayRun {
			os.Exit(desktop.Run(*appDir, *open))
		}
		os.Exit(desktop.Start(*appDir, *open))
	}
	if *runHere {
		os.Exit(runInWindow(*appDir, *open))
	}
	if *svcAct != "" {
		os.Exit(serviceMain(*svcAct, *appDir))
	}
	if *start {
		os.Exit(starter.Main(starter.Options{AppDir: *appDir, Log: func(m string) {
			fmt.Printf("[%s] [INFO] [launcher] %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), m)
		}}))
	}
	log.SetFlags(log.LstdFlags | log.LUTC)
	if !*check && !*routes {
		// Every line to the console and logs/app.log, as logger.js writes it.
		applog.Setup(*appDir)
		log.SetFlags(0)
		log.SetOutput(applog.Writer{})
	}

	if err := snmpx.LoadRules(*appDir); err != nil {
		log.Fatalf("could not read rules/never-read.json: %v", err)
	}
	if *check {
		// Everything New reads at start, without starting anything.
		if _, err := fs.Stat(appfiles.FS(*appDir), "public/mib/oid-db.json"); err != nil {
			log.Fatalf("the MIB database is missing: %v", err)
		}
		fmt.Printf("sbs-server ok %s/%s\n", runtime.GOOS, runtime.GOARCH)
		return
	}
	srv := api.New(*appDir)
	if *routes {
		list := []map[string]string{}
		for _, r := range srv.Routes() {
			if m, p, ok := strings.Cut(r, " "); ok {
				list = append(list, map[string]string{"method": m, "path": p})
			}
		}
		b, _ := json.Marshal(list)
		fmt.Printf("ROUTES %s\n", b)
		return
	}

	key, err := dashkey.Load(*appDir)
	if err != nil {
		log.Fatalf("could not make the dashboard key %s: %v", filepath.Join(*appDir, dashkey.FileName), err)
	}
	srv.RequireKey(key)

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	bind := os.Getenv("SBS_BIND")
	if bind == "" {
		bind = "127.0.0.1"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(bind, port))
	if err != nil {
		log.Fatalf("could not listen: %v", err)
	}
	log.Printf("[server] SBS Management Tool running at http://localhost:%s, bind %s", port, bind)
	if ip := net.ParseIP(bind); bind != "localhost" && (ip == nil || !ip.IsLoopback()) {
		log.Printf("[server] WARNING: SBS_BIND=%s: any computer that can reach port %s can use the dashboard, and there is no sign-in. Use this only on a network you trust.", bind, port)
	}

	stop := make(chan string, 1)
	if os.Getenv("SBS_LAUNCHED") == "1" {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); stop <- "starter stopped" }()
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { stop <- (<-sig).String() }()
	go func() {
		// A client must send its request headers within 10 s, and an idle
		// keep-alive connection is closed after 2 min, so slow or abandoned
		// connections cannot pile up. No read or write timeout: firmware
		// uploads, the event streams and the terminal's WebSocket run long.
		hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
		if err := hs.Serve(ln); err != nil {
			log.Fatalf("server stopped: %v", err)
		}
	}()
	srv.StartReceivers()
	srv.StartCollector()
	srv.StartUpdater()
	code := 0
	var why string
	select {
	case why = <-stop:
	case code = <-srv.RestartRequested():
		// An update is prepared, or a rollback asked for: the starter runs
		// the update step on 75 and starts the server again.
		why = "update"
	}
	srv.Shutdown()
	log.Printf("[server] Shutting down (%s), metric history flushed", why)
	os.Exit(code)
}

// subcommands are the words the program takes in place of its flags, for
// people at a command prompt (what the .bat helpers did):
//
//	sbs-management-tool.exe install-service     -service install
//	sbs-management-tool.exe uninstall-service   -service uninstall
//	sbs-management-tool.exe version             -version
//	sbs-management-tool.exe help                -help
//
// The rest of the arguments follow (-app <folder>).
var subcommands = map[string][]string{
	"install-service":   {"-service", "install"},
	"uninstall-service": {"-service", "uninstall"},
	"version":           {"-version"},
	"help":              {"-help"},
}

// subcommand is args with a subcommand word first turned into its flags.
func subcommand(args []string) []string {
	if len(args) > 0 {
		if f, ok := subcommands[strings.ToLower(args[0])]; ok {
			return append(append([]string{}, f...), args[1:]...)
		}
	}
	return args
}

// hasConsole: the program has somewhere to write (always, but on Windows
// when started with no command prompt or output).
var hasConsole = true

// windowless says the arguments start the program with nowhere to write:
// the tray, and the service as Windows runs it.
func windowless(args []string) bool {
	for i, a := range args {
		a = "-" + strings.TrimLeft(a, "-")
		if a == "-tray" || a == "-tray-run" || a == "-notify" || a == "-service=run" || a == "-service" && i+1 < len(args) && args[i+1] == "run" {
			return true
		}
	}
	return false
}

// serviceMain is -service: install, uninstall or run the Windows service.
// With no command prompt to write to (installed from the tray), what install
// and uninstall say is shown in a message box at the end.
func serviceMain(act, appDir string) (code int) {
	if !hasConsole && act != "run" {
		var said strings.Builder
		out = &said
		errOut = &said
		defer func() { desktop.ShowMessage(strings.TrimSpace(said.String()), code != 0) }()
	}
	say := func(m string) { fmt.Fprintln(out, m) }
	switch act {
	case "run":
		if err := service.RunService(appDir); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	case "uninstall":
		if err := service.Uninstall(appDir, say); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if err := desktop.RemoveNotifier(appDir); err != nil {
			say("Could not take away the notifications icon's sign-in start: " + err.Error())
		}
		return 0
	case "install":
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		env := os.Environ()
		// The key is made now, before the folder is closed to everyone but
		// administrators and the service, with a copy in this person's own
		// settings for the tray and -link to open it with.
		key, err := dashkey.Load(appDir)
		if err != nil {
			fmt.Fprintln(errOut, "Could not make the dashboard key: "+err.Error())
			return 1
		}
		if err := dashkey.SaveUserCopy(appDir, key); err != nil {
			say("Could not keep a copy of the dashboard key for this user: " + err.Error())
		}
		say("Installing the SBS Management Tool Windows service...")
		err = service.Install(appDir, exe, service.InstallOptions{Say: say, Env: env,
			LocalSystem: strings.EqualFold(os.Getenv("SBS_SERVICE_ACCOUNT"), "LocalSystem")})
		if err != nil {
			fmt.Fprintln(errOut, "")
			fmt.Fprintln(errOut, err)
			return 1
		}
		if runtime.GOOS == "windows" {
			// The service has no desktop: an icon of the person's own shows
			// its notifications from their next sign-in (the tray starts it
			// at once when it did the install).
			if _, err := desktop.InstallNotifier(appDir, exe); err != nil {
				say("Could not set up Windows notifications for this user: " + err.Error())
			} else {
				say("Windows notifications come from a small icon by the clock, which starts each time you sign in.")
			}
		}
		say("Service started. Checking the dashboard answers...")
		if service.Answers(env, 30*time.Second) {
			port := os.Getenv("PORT")
			if port == "" {
				port = "3000"
			}
			say("SBS Management Tool service is running.")
			say("Open the dashboard at " + dashkey.Link("http://localhost:"+port+"/", key) + ",")
			say("then add your switches and credentials there - the service stores them and keeps collecting across reboots.")
			return 0
		}
		fmt.Fprintln(errOut, "")
		fmt.Fprintln(errOut, "The service started, but the dashboard did not answer within 30 seconds.")
		if tail := service.LogTail(appDir, 20); tail != "" {
			fmt.Fprintln(errOut, "The last lines the service wrote (daemon\\"+service.LogName+"):")
			for _, l := range strings.Split(tail, "\n") {
				fmt.Fprintln(errOut, "  "+l)
			}
		} else {
			fmt.Fprintln(errOut, "See daemon\\"+service.LogName+" and logs\\app.log in this folder.")
		}
		return 1
	}
	fmt.Fprintln(errOut, "-service takes install, uninstall or run")
	return 2
}

// out and errOut are where -service writes: the console, or what a message
// box shows.
var out, errOut io.Writer = stdout{}, stderr{}

type stdout struct{}
type stderr struct{}

func (stdout) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stderr) Write(p []byte) (int, error) { return os.Stderr.Write(p) }

// runInWindow is -run: the starter with its output here, run
// again when it exits 75, until Ctrl+C or another exit. On Windows it runs
// from a copy in updates/run/, as the service's does.
func runInWindow(appDir string, open bool) int {
	if err := service.PrivateFolder(appDir, func(m string) { fmt.Fprintln(os.Stderr, m) }); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	h := service.Host{AppDir: appDir, Out: os.Stdout, Copy: runtime.GOOS == "windows", Interactive: true,
		Log: func(m string) {
			fmt.Printf("[%s] [INFO] [launcher] %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), m)
		}}
	if open {
		go func() {
			if service.Answers(os.Environ(), 60*time.Second) {
				u := service.DashboardURL(appDir, os.Environ())
				fmt.Println("Open the dashboard at " + u)
				desktop.OpenBrowser(u)
			}
		}()
	}
	return h.Run(stop)
}

// printLink is -link: the dashboard's address with its key, for a browser
// the tray does not open (another PC, when SBS_BIND lets it in).
func printLink(appDir string) int {
	u := service.DashboardURL(appDir, os.Environ())
	if !strings.Contains(u, "?"+dashkey.Query+"=") {
		fmt.Fprintln(os.Stderr, "Could not read the dashboard key in "+appDir+
			". Start the app once so that it makes one; for a Windows service, run this as administrator.")
		return 1
	}
	fmt.Println(u)
	return 0
}

// doubleClicked runs the app from the program's own folder and opens the
// dashboard. On Windows that is -tray (no window, an icon by the clock); a
// program in bin\ runs its install folder, bin\'s parent. Elsewhere it runs
// in the terminal.
func doubleClicked() int {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		desktop.ShowMessage(err.Error(), true)
		return 1
	}
	dir := filepath.Dir(exe)
	if !appfiles.Embedded() && strings.EqualFold(filepath.Base(dir), "bin") {
		dir = filepath.Dir(dir)
	}
	appfiles.MarkVersion(dir)
	if runtime.GOOS == "windows" {
		return desktop.Start(dir, true)
	}
	fmt.Println("SBS Management Tool " + appfiles.Version + " in " + dir)
	fmt.Println("The dashboard opens in your browser. Press Ctrl+C to stop the app.")
	fmt.Println()
	return runInWindow(dir, true)
}
