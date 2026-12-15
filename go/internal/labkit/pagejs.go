package labkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/eventloop"
)

// PageWrites is the page's own write code (public/src), run in an embedded
// JavaScript engine so a test sends exactly the SETs the page sends. Only
// the pieces that build and send writes are loaded; nothing that draws the
// page. Its fetch answers from the app the test started.
type PageWrites struct {
	loop *eventloop.EventLoop
	w    *goja.Object
	refs []goja.Value
	mu   sync.Mutex
}

// Ref is a JavaScript object kept by the engine (the page's session object,
// say): passed to Call as itself, so the code's changes to it stay.
type Ref struct{ id int }

// Raw is an argument passed as a JavaScript expression, evaluated as is.
type Raw string

func between(src, start, end, file string) (string, error) {
	a := strings.Index(src, start)
	if a < 0 {
		return "", fmt.Errorf("%s: cannot find %q", file, start)
	}
	b := strings.Index(src[a+1:], end)
	if b < 0 {
		return "", fmt.Errorf("%s: cannot find %q after %q", file, end, start)
	}
	return src[a : a+1+b], nil
}

// pickFunction is one top-level function's source, by name (brace-matched).
func pickFunction(src, name, file string) (string, error) {
	loc := regexp.MustCompile(`(async )?function ` + regexp.QuoteMeta(name) + `\(`).FindStringIndex(src)
	if loc == nil {
		return "", fmt.Errorf("%s: no function %s", file, name)
	}
	depth := 0
	for i := strings.Index(src[loc[0]:], "{") + loc[0]; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[loc[0] : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("%s: unbalanced %s", file, name)
}

// pageSource builds the code of one kind of writes, and the names it hands out.
func pageSource(root, kind string) (string, error) {
	files := map[string]string{}
	read := func(f string) string {
		if s, ok := files[f]; ok {
			return s
		}
		b, err := os.ReadFile(filepath.Join(root, "public", "src", f))
		if err != nil {
			panic(err)
		}
		files[f] = string(b)
		return files[f]
	}
	var parts []string
	var err error
	add := func(s string, e error) {
		if e != nil && err == nil {
			err = e
		}
		parts = append(parts, s)
	}
	b := func(f, start, end string) { add(between(read(f), start, end, f)) }
	fn := func(f, name string) { add(pickFunction(read(f), name, f)) }
	var exports string
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		const core = "01-core.js"
		b(core, "  // One place that knows how to POST JSON", "  // Interpret a snmpSetResult")
		switch kind {
		case "switch":
			// The routed port and IPv4 writes (scripts/switch-test.js's).
			b(core, "  function buildVlanListBlock", "  // ---- config history")
			b(core, "  const INET_IPV4 = 1;", "  // A titled section inside an editor form.")
			const ipv4 = "15-ipv4-addressing.js"
			b(ipv4, "  const SVI_IP = {", "  // A routable unicast IPv4")
			b(ipv4, "  // Remove one interface's IPv4 configuration", "  // The ifIndex of the SVI carrying")
			b(ipv4, "  const DNS_ROUTE = {", "  function paintRoutingPanel")
			b(ipv4, "  // The SET that adds a nameserver", "  function openStaticRouteForm")
			b("07-ports.js", "  // The SET steps that put a port", "  // 802.1X per-port editor:")
			b("07-ports.js", "  // The Port Settings page's link fields", "  // Fetch this one port's physical settings")
			// dnsV2ServerIndex reads an IPv6 nameserver with the ACL page's helper.
			fn("14-acl.js", "hexToIpv6")
			exports = `({ apiPost, snmpSet, snmpSetResult, rowStatusDelete, nameserverIndex, ipToOidIndex, dnsNameIndex,
				dnsNameIndexParse, dnsV2ServerIndex, inetIndexToIp, SVI_IP, DHCP_CL, DNS_ROUTE, ifAddressVarbinds, removeIfAddress,
				teardownSvi, nameserverVarbinds, dnsDomainVarbinds, dnsHostVarbinds, dnsHostIndex, staticRouteVarbinds,
				planSwitchportChange, applySwitchportConfig, LINK_OIDS, linkSettingsSteps, advertiseHex, advertiseWords, bitsOfHex })`
		case "acl":
			// The access-list writes (14-acl.js, loaded whole: its drawing
			// code is only ever called, never run at load).
			for _, n := range []string{"interpretSet", "snmpGet", "ipv4ToHex", "dvc"} {
				fn(core, n)
			}
			parts = append(parts, read("14-acl.js"))
			exports = `({ snmpSet, snmpGet, aclModel, aclRuleView, createQosAce, editQosAce, deleteQosAce,
				deleteQosAcl, readIfAclBinding, QOS_IFPOL, IFTYPE_PORT })`
		case "vlan":
			// The VLAN create and delete the VLANs card sends, with the bitmap
			// helpers they use, the SVI teardown a delete runs first and the
			// management-VLAN guard (it reads s.health.sviAddrs).
			fn(core, "snmpGet")
			const pc = "10-port-channels.js"
			fn(pc, "portBitSet")
			fn(pc, "setPortBit")
			fn(pc, "decodePortList")
			b("08-vlans.js", "  const VLAN_LIST_OIDS = [", "  // Edit a VLAN: rename")
			const ipv4 = "15-ipv4-addressing.js"
			b(ipv4, "  const SVI_IP = {", "  // A routable unicast IPv4")
			for _, n := range []string{"teardownSvi", "managementIfIndex", "isManagementIf"} {
				fn(ipv4, n)
			}
			exports = `({ apiPost, snmpSet, snmpSetResult, rowStatusDelete, snmpGet, portBitSet, setPortBit,
				decodePortList, normalizeHex, createVlan, deleteVlan, vlanSviIfIndex, VLAN_LIST_OIDS, SVI_IP, isManagementIf })`
		default:
			err = errors.New("no page writes named " + kind)
		}
	}()
	if err != nil {
		return "", err
	}
	code := strings.Join(parts, "\n")
	if kind == "switch" {
		// A forced failure is decided before the SET leaves: the switch
		// never sees it, and the caller gets the same shape a refused
		// varbind comes back in. __force({prefix | oid, value, error})
		// refuses the next matching SET once; __forcedOid is what it refused.
		// __onSet(vbs), when defined, refuses a SET by returning the error.
		code = strings.Replace(code, "async function snmpSetResult(", "let snmpSetResult = async function (", 1) + forceHook
	}
	return code + "\n;" + exports, nil
}

const forceHook = `
var __forced = null, __forcedOid = null;
function __force(f) { __forced = f; __forcedOid = null; }
const __realSetResult = snmpSetResult;
snmpSetResult = async function (s, varbinds) {
  const vbs = Array.isArray(varbinds) ? varbinds : [varbinds];
  const refuse = typeof __onSet === 'function' ? __onSet(vbs) : null;
  if (refuse) return { ok: true, status: 200, body: { results: [{ oid: vbs[0].oid, error: refuse }] } };
  const f = __forced;
  if (f && (f.prefix ? vbs[0].oid.startsWith(f.prefix) : vbs[0].oid === f.oid && (f.value === undefined || vbs[0].value === f.value))) {
    __forced = null; __forcedOid = vbs[0].oid;
    return { ok: true, status: 200, body: { results: [{ oid: vbs[0].oid, error: f.error }] } };
  }
  return __realSetResult(s, vbs);
};`

// The engine's own helpers: a fetch answer as the page reads one, and a
// call that settles a promise into done(error, JSON).
const pagePrelude = `
var __refs = [];
function __response(status, text) {
  return { ok: status >= 200 && status < 300, status: status,
    json: function () { return Promise.resolve().then(function () { return JSON.parse(text); }); },
    text: function () { return Promise.resolve(text); } };
}
function __call(f, args, done) {
  Promise.resolve().then(function () { return f.apply(null, args); }).then(
    function (v) { done(null, v === undefined ? undefined : JSON.stringify(v)); },
    function (e) { done(String(e && e.message !== undefined ? e.message : e), undefined); });
}
var appLog = function () {};
var console = { log: function () {}, warn: function () {}, error: function () {}, info: function () {}, debug: function () {} };
`

// LoadPageWrites loads one kind of the page's writes: "switch" (routed
// port, IPv4, routes, DNS), "acl" or "vlan". extra is more code to run
// after them (a test's own glue, such as the ACL page's refreshTables).
func (k *Kit) LoadPageWrites(kind, extra string) (*PageWrites, error) {
	src, err := pageSource(k.Root, kind)
	if err != nil {
		return nil, err
	}
	p := &PageWrites{loop: eventloop.NewEventLoop(eventloop.EnableConsole(false))}
	p.loop.Start()
	errc := make(chan error, 1)
	p.loop.RunOnLoop(func(rt *goja.Runtime) {
		errc <- func() error {
			rt.Set("fetch", p.fetch(rt, k))
			if _, err := rt.RunString(pagePrelude); err != nil {
				return err
			}
			v, err := rt.RunScript("page-writes-"+kind+".js", src)
			if err != nil {
				return err
			}
			p.w = v.ToObject(rt)
			rt.Set("w", p.w)
			if extra != "" {
				if _, err := rt.RunString(extra); err != nil {
					return err
				}
			}
			return nil
		}()
	})
	if err := <-errc; err != nil {
		p.loop.Stop()
		return nil, err
	}
	return p, nil
}

// fetch is the page's fetch: path on the app at base, init's method,
// headers and body.
func (p *PageWrites) fetch(rt *goja.Runtime, k *Kit) func(goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		path := call.Argument(0).String()
		method, body := "GET", ""
		headers := map[string]string{}
		if init := call.Argument(1); !goja.IsUndefined(init) && !goja.IsNull(init) {
			o := init.ToObject(rt)
			if m := o.Get("method"); m != nil && !goja.IsUndefined(m) {
				method = m.String()
			}
			if b := o.Get("body"); b != nil && !goja.IsUndefined(b) && !goja.IsNull(b) {
				body = b.String()
			}
			if h := o.Get("headers"); h != nil && !goja.IsUndefined(h) {
				ho := h.ToObject(rt)
				for _, key := range ho.Keys() {
					headers[key] = ho.Get(key).String()
				}
			}
		}
		promise, resolve, reject := rt.NewPromise()
		url := path
		if !strings.HasPrefix(path, "http") {
			url = k.Base + path
		}
		go func() {
			var rd io.Reader
			if body != "" {
				rd = bytes.NewReader([]byte(body))
			}
			req, err := http.NewRequest(method, url, rd)
			var status int
			var text string
			if err == nil {
				for key, v := range headers {
					req.Header.Set(key, v)
				}
				if strings.HasPrefix(url, k.Base) {
					k.Authorize(req)
				}
				c := http.Client{Timeout: 10 * time.Minute}
				var r *http.Response
				if r, err = c.Do(req); err == nil {
					raw, _ := io.ReadAll(r.Body)
					r.Body.Close()
					status, text = r.StatusCode, string(raw)
				}
			}
			p.loop.RunOnLoop(func(rt *goja.Runtime) {
				if err != nil {
					reject(rt.NewTypeError("fetch failed: " + err.Error()))
					return
				}
				mk, _ := goja.AssertFunction(rt.Get("__response"))
				v, _ := mk(goja.Undefined(), rt.ToValue(status), rt.ToValue(text))
				resolve(v)
			})
		}()
		return rt.ToValue(promise)
	}
}

// Close stops the engine.
func (p *PageWrites) Close() { p.loop.Stop() }

// run runs fn on the engine and waits for it.
func (p *PageWrites) run(fn func(rt *goja.Runtime) (any, error)) (any, error) {
	type res struct {
		v   any
		err error
	}
	c := make(chan res, 1)
	p.loop.RunOnLoop(func(rt *goja.Runtime) {
		defer func() {
			if r := recover(); r != nil {
				c <- res{nil, fmt.Errorf("%v", r)}
			}
		}()
		v, err := fn(rt)
		c <- res{v, err}
	})
	r := <-c
	return r.v, r.err
}

func (p *PageWrites) toJS(rt *goja.Runtime, a any) (goja.Value, error) {
	switch x := a.(type) {
	case Ref:
		return p.refs[x.id], nil
	case Raw:
		return rt.RunString("(" + string(x) + ")")
	case nil:
		return goja.Null(), nil
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	parse, _ := goja.AssertFunction(rt.Get("JSON").ToObject(rt).Get("parse"))
	return parse(goja.Undefined(), rt.ToValue(string(raw)))
}

// Obj keeps v (as JSON) as a JavaScript object, to pass to Call.
func (p *PageWrites) Obj(v any) Ref {
	r, err := p.run(func(rt *goja.Runtime) (any, error) {
		jv, err := p.toJS(rt, v)
		if err != nil {
			return nil, err
		}
		p.refs = append(p.refs, jv)
		return len(p.refs) - 1, nil
	})
	if err != nil {
		panic(err)
	}
	return Ref{r.(int)}
}

// Call calls the write code's function name (or a function given as a
// JavaScript expression, when name starts with "(") with args, waits for
// it to settle, and returns its result as JSON values (nil for undefined).
// A thrown error comes back as the error, with its message.
func (p *PageWrites) Call(name string, args ...any) (any, error) {
	type res struct {
		raw  any
		msg  any
		done bool
	}
	c := make(chan res, 1)
	_, err := p.run(func(rt *goja.Runtime) (any, error) {
		fv := p.w.Get(name)
		if strings.HasPrefix(name, "(") {
			v, err := rt.RunString(name)
			if err != nil {
				return nil, err
			}
			fv = v
		}
		if _, ok := goja.AssertFunction(fv); !ok {
			return nil, errors.New("no function " + name)
		}
		var jsArgs []any
		for _, a := range args {
			v, err := p.toJS(rt, a)
			if err != nil {
				return nil, err
			}
			jsArgs = append(jsArgs, v)
		}
		call, _ := goja.AssertFunction(rt.Get("__call"))
		done := func(msg, raw goja.Value) {
			c <- res{raw: raw.Export(), msg: msg.Export(), done: true}
		}
		_, err := call(goja.Undefined(), fv, rt.NewArray(jsArgs...), rt.ToValue(done))
		return nil, err
	})
	if err != nil {
		return nil, err
	}
	r := <-c
	if r.msg != nil {
		return nil, errors.New(Str(r.msg))
	}
	if r.raw == nil {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal([]byte(Str(r.raw)), &v); err != nil {
		return nil, err
	}
	return v, nil
}

// Get is a value of the write code, by dotted path ("SVI_IP.ifIndex"), as
// JSON values.
func (p *PageWrites) Get(path string) J {
	keys := strings.Split(path, ".")
	v, err := p.Call("(function () { return w[" + strconvQuote(keys[0]) + "]; })")
	if err != nil {
		return J{}
	}
	return J{v}.G(keys[1:]...)
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

// S is a string value of the write code, by dotted path.
func (p *PageWrites) S(path string) string { return p.Get(path).S() }

// Export is a kept object as JSON values.
func (p *PageWrites) Export(r Ref) J {
	v, _ := p.Call("(function (x) { return x; })", r)
	return J{v}
}

// PageSource is the code of one kind of the page's writes (as
// LoadPageWrites runs it), ending in an expression that is the object of
// the names it hands out.
func PageSource(root, kind string) (string, error) { return pageSource(root, kind) }
