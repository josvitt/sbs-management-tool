// Command sbs-server is the Go pilot of the SBS Management Tool's server: a
// few read-only routes, answering exactly as the Node server does, run from
// an install folder (its working folder, or -app). It is started by the
// launcher the same way node-server.js is (launcher.js): PORT and SBS_BIND
// say where it listens, and with SBS_LAUNCHED=1 it stops when its stdin
// closes. It is not shipped in a release yet.
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/josvitt/sbs-management-tool/go/internal/api"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

func main() {
	cwd, _ := os.Getwd()
	appDir := flag.String("app", cwd, "the install folder")
	flag.Parse()
	log.SetFlags(log.LstdFlags | log.LUTC)

	if err := snmpx.LoadRules(*appDir); err != nil {
		log.Fatalf("could not read rules/never-read.json: %v", err)
	}
	srv := api.New(*appDir)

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
	srv.StartCollector()
	why := <-stop
	srv.Shutdown()
	log.Printf("[server] Shutting down (%s), metric history flushed", why)
}
