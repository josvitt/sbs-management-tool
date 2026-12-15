// Command test-app runs the app the way the tests run it
// (internal/testapp): the Go server from this module, in a copy of the app
// folder, with a recorded switch behind it on real SNMP, saved as
// 192.0.2.10.
//
//	go run ./cmd/test-app [-port 3917] [-control 3918] [recording]   (default: switch-253)
//
// The control port takes POST /reset with {"varbinds": [[oid, type, value], ...]}:
// the recording back (with those values on top), the Health checks back to
// the usual ones, the switch saved again and read afresh. With
// SBS_API_SAMPLES naming a file, every JSON answer under /api/ is kept
// there for the API contract (go/cmd/api-contract).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

func main() {
	port := flag.Int("port", 3917, "the app's port")
	control := flag.Int("control", 0, "the control port (default: the app's port + 1)")
	flag.Parse()
	if *control == 0 {
		*control = *port + 1
	}
	name := "switch-253"
	if flag.NArg() > 0 {
		name = flag.Arg(0)
	}
	app, err := testapp.Start(testapp.Options{Recording: name, Port: *port, Samples: os.Getenv("SBS_API_SAMPLES")})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Varbinds []json.RawMessage `json:"varbinds"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		var extra []testswitch.Varbind
		for _, raw := range body.Varbinds {
			vb, err := testswitch.ParseRecorded(raw)
			if err != nil {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			extra = append(extra, vb)
		}
		if err := app.Reset(extra); err != nil {
			w.WriteHeader(500)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		fmt.Fprint(w, `{"reset":true}`)
	})
	go func() {
		if err := http.ListenAndServe("127.0.0.1:"+strconv.Itoa(*control), mux); err != nil {
			fmt.Fprintln(os.Stderr, err)
			app.Stop()
			os.Exit(1)
		}
	}()
	fmt.Printf("Test app on %d, answering from %s; reset on %d. Copy: %s\n", app.Port, name, *control, app.Dir)
	// The dashboard needs the app's key (dashkey): open this link.
	fmt.Println("Open: " + dashkey.Link("http://localhost:"+strconv.Itoa(app.Port)+"/", app.Key))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	app.Stop()
}
