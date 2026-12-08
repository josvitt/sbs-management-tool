// Command snmp-agent runs a recorded switch as a real SNMP agent on UDP,
// for the server's tests and for any other: it answers SNMPv2c GET,
// GETNEXT, GETBULK and SET from test/fixtures/live/<recording>-agent.json
// and takes writes the way the switch did (internal/testswitch).
//
//	go run ./cmd/snmp-agent [-port 1161] [recording]     (default: switch-253)
//
// Port + 1 takes HTTP POST /reset, GET /sets and GET /ready
// (test/parity/README.md).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

func main() {
	port := flag.Int("port", 1161, "UDP port; the control port is the next one")
	flag.Parse()
	name := "switch-253"
	if flag.NArg() > 0 {
		name = flag.Arg(0)
	}
	root, err := testswitch.Root()
	if err == nil {
		var sw *testswitch.Switch
		if sw, err = testswitch.Load(root, name); err == nil {
			var a *testswitch.Agent
			if a, err = testswitch.Start(sw, *port); err == nil {
				fmt.Printf("SNMP agent for the %s recording on udp 127.0.0.1:%d; reset on http 127.0.0.1:%d/reset\n", name, a.Port, a.Port+1)
				stop := make(chan os.Signal, 1)
				signal.Notify(stop, os.Interrupt)
				<-stop
				a.Close()
				return
			}
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
