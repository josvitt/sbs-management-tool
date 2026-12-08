// Command api-contract keeps the HTTP API contract (api/openapi.json,
// api/README.md):
//
//	go run ./cmd/api-contract samples [file]       keep real answers (default: ../api-samples.jsonl)
//	go run ./cmd/api-contract draft <samples>...   redraft api/openapi.json from them
//	go run ./cmd/api-contract check <samples>...   check them against it; exit 1 on any that break it
//
// samples runs the browser tests keeping every answer, then a sweep of
// every route that only reads and every example write in api/examples.json,
// each against the real server answering from a recorded switch
// (internal/testapp, a copy of the app in a temp folder, so nothing here
// touches this checkout or a real switch). -no-browser leaves out the
// browser tests.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

func main() {
	noBrowser := flag.Bool("no-browser", false, "samples: leave out the browser tests")
	flag.Parse()
	root, err := testswitch.Root()
	if err != nil {
		fail(err)
	}
	args := flag.Args()
	if len(args) == 0 {
		usage()
	}
	switch args[0] {
	case "check":
		if len(args) < 2 {
			usage()
		}
		spec, err := contract.Load(root)
		if err != nil {
			fail(err)
		}
		samples, err := contract.ReadSamples(args[1:]...)
		if err != nil {
			fail(err)
		}
		if bad := spec.Check(samples); len(bad) > 0 {
			for _, b := range bad {
				fmt.Fprintln(os.Stderr, b)
			}
			os.Exit(1)
		}
		fmt.Printf("Every sample (%d) fits api/openapi.json\n", len(samples))
	case "draft":
		if len(args) < 2 {
			usage()
		}
		prog, err := testapp.Program(root)
		if err != nil {
			fail(err)
		}
		routes, err := contract.Routes(prog, root)
		if err != nil {
			fail(err)
		}
		samples, err := contract.ReadSamples(args[1:]...)
		if err != nil {
			fail(err)
		}
		ops, verified, err := contract.Draft(root, routes, samples)
		if err != nil {
			fail(err)
		}
		fmt.Printf("api/openapi.json: %d operations, %d with a described answer\n", ops, verified)
	case "samples":
		out := filepath.Join(root, "api-samples.jsonl")
		if len(args) > 1 {
			out, _ = filepath.Abs(args[1])
		}
		if err := testapp.CollectSamples(root, out, !*noBrowser); err != nil {
			fail(err)
		}
		rel, _ := filepath.Rel(root, out)
		fmt.Println("Samples in " + rel)
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: api-contract [-no-browser] samples [file] | draft <samples.jsonl>... | check <samples.jsonl>...")
	os.Exit(2)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
