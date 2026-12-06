// Command sbs-server is the Go pilot of the SBS Management Tool's server: a
// few read-only routes, answering exactly as the Node server does, run from
// an install folder (its working folder, or -app). It is started by the
// launcher the same way node-server.js is (launcher.js): PORT and SBS_BIND
// say where it listens, and with SBS_LAUNCHED=1 it stops when its stdin
// closes. It answers every route itself. With SBS_NODE naming the Node
// program and SBS_HYBRID not "0" it also starts node-server.js behind itself
// and hands it any route it does not answer (api/hybrid.go), the fallback
// SBS_SERVER=hybrid gives.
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

	"github.com/josvitt/sbs-management-tool/go/internal/api"
	"github.com/josvitt/sbs-management-tool/go/internal/applog"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

func main() {
	cwd, _ := os.Getwd()
	appDir := flag.String("app", cwd, "the install folder")
	check := flag.Bool("check", false, "check that the server starts in the install folder, then exit (scripts/self-check.js)")
	routes := flag.Bool("routes", false, "print the routes it answers as one JSON line after ROUTES, then exit (scripts/api-contract.js)")
	flag.Parse()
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
	log.Printf("[server] SBS Management Tool (Go pilot) running at http://localhost:%s, bind %s", port, bind)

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
	if err := srv.StartNode(port); err != nil {
		log.Fatalf("could not start the Node server: %v", err)
	}
	srv.StartCollector()
	srv.StartUpdater()
	code := 0
	var why string
	select {
	case why = <-stop:
	case code = <-srv.NodeExited():
		// The Node server stopped on its own: an update to install (75) or
		// a failure. The launcher reads the code, so it is passed on.
		why = "the Node server exited"
	case code = <-srv.RestartRequested():
		// An update is prepared, or a rollback asked for: the launcher runs
		// the update step on 75 and starts the server again.
		why = "update"
	}
	srv.StopNode()
	srv.Shutdown()
	log.Printf("[server] Shutting down (%s), metric history flushed", why)
	os.Exit(code)
}
