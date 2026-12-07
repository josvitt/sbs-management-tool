// Command sbs-server is the SBS Management Tool's server, run from an
// install folder (its working folder, or -app). The launcher starts it
// (launcher.js): PORT and SBS_BIND say where it listens, and with
// SBS_LAUNCHED=1 it stops when its stdin closes. It answers every route
// itself. With -start it is the starter instead (internal/starter), which
// runs the update step and starts the server in bin/.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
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
	"github.com/josvitt/sbs-management-tool/go/internal/applog"
	"github.com/josvitt/sbs-management-tool/go/internal/service"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/starter"
)

func main() {
	cwd, _ := os.Getwd()
	appDir := flag.String("app", cwd, "the install folder")
	check := flag.Bool("check", false, "check that the server starts in the install folder, then exit (scripts/self-check.js)")
	routes := flag.Bool("routes", false, "print the routes it answers as one JSON line after ROUTES, then exit (scripts/api-contract.js)")
	start := flag.Bool("start", false, "be the starter: run the update step, start the server in bin/ and stay with it (internal/starter)")
	runHere := flag.Bool("run", false, "run the app in this window: the starter, started again after an update, until Ctrl+C (start.bat); internal/service")
	svcAct := flag.String("service", "", "the Windows service: install, uninstall (install-service.bat, uninstall-service.bat) or run (what Windows starts); internal/service")
	flag.Parse()
	if *runHere {
		abs, err := filepath.Abs(*appDir)
		if err != nil {
			abs = *appDir
		}
		os.Exit(runInWindow(abs))
	}
	if *svcAct != "" {
		abs, err := filepath.Abs(*appDir)
		if err != nil {
			abs = *appDir
		}
		os.Exit(serviceMain(*svcAct, abs))
	}
	if *start {
		abs, err := filepath.Abs(*appDir)
		if err != nil {
			abs = *appDir
		}
		os.Exit(starter.Main(starter.Options{AppDir: abs, Log: func(m string) {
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
		if _, err := os.Stat(filepath.Join(*appDir, "public", "mib", "oid-db.json")); err != nil {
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

	stop := make(chan string, 1)
	if os.Getenv("SBS_LAUNCHED") == "1" {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); stop <- "launcher stopped" }()
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { stop <- (<-sig).String() }()
	go func() {
		if err := http.Serve(ln, srv); err != nil {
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
		// An update is prepared, or a rollback asked for: the launcher runs
		// the update step on 75 and starts the server again.
		why = "update"
	}
	srv.Shutdown()
	log.Printf("[server] Shutting down (%s), metric history flushed", why)
	os.Exit(code)
}

// serviceMain is -service: install, uninstall or run the Windows service.
func serviceMain(act, appDir string) int {
	say := func(m string) { fmt.Println(m) }
	switch act {
	case "run":
		if err := service.RunService(appDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "uninstall":
		if err := service.Uninstall(appDir, say); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "install":
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		env := os.Environ()
		say("Installing the SBS Management Tool Windows service...")
		err = service.Install(appDir, exe, service.InstallOptions{Say: say, Env: env,
			LocalSystem: strings.EqualFold(os.Getenv("SBS_SERVICE_ACCOUNT"), "LocalSystem")})
		if err != nil {
			fmt.Fprintln(os.Stderr, "")
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		say("Service started. Checking the dashboard answers...")
		if service.Answers(env, 30*time.Second) {
			port := os.Getenv("PORT")
			if port == "" {
				port = "3000"
			}
			say("SBS Management Tool service is running.")
			say("Open the dashboard at http://localhost:" + port + " (or run open-ui.bat),")
			say("then add your switches and credentials there - the service stores them and keeps collecting across reboots.")
			return 0
		}
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "The service started, but the dashboard did not answer within 30 seconds.")
		if tail := service.LogTail(appDir, 20); tail != "" {
			fmt.Fprintln(os.Stderr, "The last lines the service wrote (daemon\\"+service.LogName+"):")
			for _, l := range strings.Split(tail, "\n") {
				fmt.Fprintln(os.Stderr, "  "+l)
			}
		} else {
			fmt.Fprintln(os.Stderr, "See daemon\\"+service.LogName+" and logs\\app.log in this folder.")
		}
		return 1
	}
	fmt.Fprintln(os.Stderr, "-service takes install, uninstall or run")
	return 2
}

// runInWindow is -run (start.bat): the starter with its output here, run
// again when it exits 75, until Ctrl+C or another exit. On Windows it runs
// from a copy in updates/run/, as the service's does.
func runInWindow(appDir string) int {
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	h := service.Host{AppDir: appDir, Out: os.Stdout, Copy: runtime.GOOS == "windows", Interactive: true,
		Log: func(m string) {
			fmt.Printf("[%s] [INFO] [launcher] %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), m)
		}}
	return h.Run(stop)
}
