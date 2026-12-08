// Package pagetest runs the tests of the page's own code (public/src) in
// the JavaScript engine the Go tests use (goja): js/*.test.js, written
// against node:test and node:assert, with the little of fs, path and vm
// they use given by prelude.js. No Node is needed.
package pagetest

import (
	_ "embed"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/eventloop"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

//go:embed prelude.js
var prelude string

var (
	// On a line indented no more than two spaces (a script's top level, or
	// the page's, whose files sit inside one function): a declaration at
	// its start or after a } or ; (pieces joined on one line).
	shallow  = regexp.MustCompile(`(?m)^ {0,2}\S.*$`)
	topFunc  = regexp.MustCompile(`(^ {0,2}|[};]\s*)(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)\s*\(`)
	topDecl  = regexp.MustCompile(`(^ {0,2}|[};]\s*)(?:const|let|var)(\s+)([A-Za-z_$][\w$]*)`)
	topDestr = regexp.MustCompile(`(^ {0,2}|[};]\s*)(?:const|let|var)(\s+)([{\[])([^}\]]*)([}\]])`)
	ident    = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
)

// contextCode is code made ready to run in a vm context: its top-level
// const and let become var (so the context gets them, as a real context
// keeps a script's top-level names for the next script), with the names
// declared and the functions declared.
func contextCode(code string) (string, []string, []string) {
	code = strings.TrimPrefix(strings.TrimSpace(code), "'use strict';")
	vars, funcs := []string{}, []string{}
	code = shallow.ReplaceAllStringFunc(code, func(line string) string {
		for _, m := range topFunc.FindAllStringSubmatch(line, -1) {
			funcs = append(funcs, m[2])
		}
		for _, m := range topDestr.FindAllStringSubmatch(line, -1) {
			for _, part := range strings.Split(m[4], ",") {
				part = strings.TrimSpace(part)
				if i := strings.Index(part, ":"); i >= 0 {
					part = strings.TrimSpace(part[i+1:])
				}
				if i := strings.Index(part, "="); i >= 0 {
					part = strings.TrimSpace(part[:i])
				}
				part = strings.TrimPrefix(part, "...")
				if ident.MatchString(part) {
					vars = append(vars, part)
				}
			}
		}
		line = topDestr.ReplaceAllString(line, "${1}var${2}${3}${4}${5}")
		for _, m := range topDecl.FindAllStringSubmatch(line, -1) {
			vars = append(vars, m[3])
		}
		return topDecl.ReplaceAllString(line, "${1}var${2}${3}")
	})
	return code, vars, funcs
}

func TestPageCode(t *testing.T) {
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join("js", "*.test.js"))
	sort.Strings(files)
	if len(files) < 10 {
		t.Fatalf("only %d test files", len(files))
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".test.js"), func(t *testing.T) { runFile(t, root, f) })
	}
}

func runFile(t *testing.T, root, file string) {
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	loop := eventloop.NewEventLoop(eventloop.EnableConsole(true))
	loop.Start()
	defer loop.Stop()
	on := func(fn func(rt *goja.Runtime) error) error {
		c := make(chan error, 1)
		loop.RunOnLoop(func(rt *goja.Runtime) {
			defer func() {
				if r := recover(); r != nil {
					c <- jsErr(r)
				}
			}()
			c <- fn(rt)
		})
		return <-c
	}
	var count int
	err = on(func(rt *goja.Runtime) error {
		thrower := func(e error) { panic(rt.NewGoError(e)) }
		rt.Set("__readFile", func(p string) string {
			b, err := os.ReadFile(p)
			if err != nil {
				thrower(err)
			}
			return string(b)
		})
		rt.Set("__readDir", func(p string) []string {
			ents, err := os.ReadDir(p)
			if err != nil {
				thrower(err)
			}
			var n []string
			for _, e := range ents {
				n = append(n, e.Name())
			}
			return n
		})
		rt.Set("__exists", func(p string) bool { _, err := os.Stat(p); return err == nil })
		rt.Set("__join", func(parts []string) string { return filepath.Join(parts...) })
		rt.Set("__dirnameOf", func(p string) string { return filepath.Dir(p) })
		rt.Set("__switchWrites", func() string {
			s, err := labkit.PageSource(root, "switch")
			if err != nil {
				thrower(err)
			}
			return s
		})
		// The tests find public/ from where they used to live, test/.
		rt.Set("__dirname", filepath.Join(root, "test"))
		rt.Set("__filename", filepath.Join(root, "test", filepath.Base(file)))
		if _, err := rt.RunScript("prelude.js", prelude); err != nil {
			return err
		}
		runIn, _ := goja.AssertFunction(rt.Get("__runIn"))
		rt.Set("__runInContext", func(ctx goja.Value, code string) goja.Value {
			c, vars, funcs := contextCode(code)
			v, err := runIn(goja.Undefined(), ctx, rt.ToValue(c), rt.ToValue(vars), rt.ToValue(funcs))
			if err != nil {
				panic(err)
			}
			return v
		})
		if _, err := rt.RunScript(filepath.Base(file), "(function () {"+string(src)+"\n})();"); err != nil {
			return err
		}
		count = int(rt.Get("__tests").ToObject(rt).Get("length").ToInteger())
		return nil
	})
	if err != nil {
		t.Fatalf("loading %s: %v", file, err)
	}
	if count == 0 {
		t.Fatal("no tests in " + file)
	}
	for i := 0; i < count; i++ {
		var name string
		var skip bool
		on(func(rt *goja.Runtime) error {
			o := rt.Get("__tests").ToObject(rt).Get(itoa(i)).ToObject(rt)
			name = o.Get("name").String()
			skip = o.Get("skip").ToBoolean()
			return nil
		})
		t.Run(name, func(t *testing.T) {
			if skip {
				t.Skip("skipped in the file")
			}
			done := make(chan error, 1)
			err := on(func(rt *goja.Runtime) error {
				o := rt.Get("__tests").ToObject(rt).Get(itoa(i)).ToObject(rt)
				fn, _ := goja.AssertFunction(o.Get("fn"))
				v, err := fn(goja.Undefined(), rt.NewObject())
				if err != nil {
					return err
				}
				if p, ok := v.Export().(*goja.Promise); ok {
					settle := func(p *goja.Promise) bool {
						switch p.State() {
						case goja.PromiseStateFulfilled:
							done <- nil
						case goja.PromiseStateRejected:
							done <- jsErr(p.Result())
						default:
							return false
						}
						return true
					}
					if !settle(p) {
						then, _ := goja.AssertFunction(v.ToObject(rt).Get("then"))
						then(v, rt.ToValue(func(goja.Value) { done <- nil }), rt.ToValue(func(e goja.Value) { done <- jsErr(e) }))
					}
					return nil
				}
				done <- nil
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("did not settle in 30 s")
			}
		})
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

// jsErr is a thrown JavaScript value as an error, with its message.
func jsErr(v any) error {
	switch x := v.(type) {
	case *goja.Exception:
		return errString(x.String())
	case goja.Value:
		if o, ok := x.(*goja.Object); ok {
			if m := o.Get("message"); m != nil && !goja.IsUndefined(m) {
				return errString(m.String())
			}
		}
		return errString(x.String())
	case error:
		return x
	}
	return errString("thrown")
}

type errString string

func (e errString) Error() string { return string(e) }
