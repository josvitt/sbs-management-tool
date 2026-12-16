// Package labkit is what every supervised switch test shares (cmd/switch-test):
// the log and PASS/FAIL lines, the app (the Go server) on 127.0.0.1, raw
// reads straight from the switch (exact type and bytes, so a before/after
// compare and a put-back are exact), and the results file. Nothing here
// writes to the switch except PutBack, which sets values exactly as they
// were read, and EnsureVlan.
package labkit

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
)

// M is a JSON object.
type M = map[string]any

// Result is one check.
type Result struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Kit is one test's run against one switch.
type Kit struct {
	Name, Host, Community, OutDir string
	Target                        snmpx.Target
	// Base is the app's address once StartApp has run.
	Base string
	// Key is the app's dashboard key once StartApp has run: every request
	// to the app carries it (Authorize).
	Key     string
	App     *testapp.App
	Root    string
	Lines   []string
	Results []Result
	// AppEnv is added last to the app's environment (StartApp): an empty
	// value leaves the app its own default, as installed.
	AppEnv map[string]string

	db *mib.DB
}

// Options tune the SNMP target: Timeout (default 5 s) and Retries (default 1).
type Options struct {
	Timeout time.Duration
	Retries int
}

// New is a kit for the test name on host. An empty name writes the
// results to switch-test-<address>.txt.
func New(name, host, community, outDir string, o ...Options) *Kit {
	opt := Options{Timeout: 5 * time.Second, Retries: 1}
	if len(o) > 0 {
		if o[0].Timeout > 0 {
			opt.Timeout = o[0].Timeout
		}
		opt.Retries = o[0].Retries
	}
	k := &Kit{Name: name, Host: host, Community: community, OutDir: outDir,
		Target: snmpx.Target{Host: host, Port: 161, Version: "2c", Community: community, TimeoutMs: int(opt.Timeout / time.Millisecond), Retries: opt.Retries}}
	if root, err := testswitch.Root(); err == nil {
		k.Root = root
		_ = snmpx.LoadRules(root)
	}
	return k
}

// Hide takes the community out of a line, so it never reaches the screen or a file.
func (k *Kit) Hide(s string) string {
	if k.Community == "" {
		return s
	}
	s = strings.ReplaceAll(s, k.Community, "<C>")
	// As it appears inside JSON, where &, < and > and quotes are escaped.
	if raw, err := json.Marshal(k.Community); err == nil {
		if esc := string(raw[1 : len(raw)-1]); esc != k.Community {
			s = strings.ReplaceAll(s, esc, "<C>")
		}
	}
	return s
}

// Sayf logs a formatted line.
func (k *Kit) Sayf(format string, a ...any) { k.Say(fmt.Sprintf(format, a...)) }

// Say logs a line.
func (k *Kit) Say(msg string) {
	l := "[" + time.Now().UTC().Format("15:04:05") + "] " + k.Hide(msg)
	k.Lines = append(k.Lines, l)
	fmt.Println(l)
}

// Check records a PASS or FAIL and returns ok.
func (k *Kit) Check(label string, ok bool, detail ...string) bool {
	var parts []string
	for _, x := range detail {
		if x != "" {
			parts = append(parts, x)
		}
	}
	d := strings.Join(parts, " ")
	k.Results = append(k.Results, Result{label, ok, k.Hide(d)})
	v := "FAIL "
	if ok {
		v = "PASS "
	}
	if d != "" {
		k.Say(v + label + ": " + d)
	} else {
		k.Say(v + label)
	}
	return ok
}

// Failed is how many checks have failed so far.
func (k *Kit) Failed() int {
	n := 0
	for _, r := range k.Results {
		if !r.OK {
			n++
		}
	}
	return n
}

// Wait sleeps.
func Wait(d time.Duration) { time.Sleep(d) }

// RefuseIfAppRunning stops the run (exit 3) while the app answers on port
// 3000 on this PC: it polls the switch too. SBS_SERVICE_RUNNING_OK lets it be.
func (k *Kit) RefuseIfAppRunning(extra string) {
	if os.Getenv("SBS_SERVICE_RUNNING_OK") != "" {
		return
	}
	c := http.Client{Timeout: 1500 * time.Millisecond}
	if r, err := c.Get("http://127.0.0.1:3000/"); err == nil {
		r.Body.Close()
		if extra != "" {
			extra = " (" + extra + ")"
		}
		fmt.Fprintln(os.Stderr, "The SBS Management Tool is running on this PC (port 3000). Stop it first"+extra+", then run this again.")
		os.Exit(3)
	}
}

// StartApp starts the Go server as the starter runs it, in a copy of the
// app, with its collector held off so the switch is read only when the
// test asks. TFTP is on the port the switch uses (69, or TFTP_PORT): the
// switch cannot be told another.
func (k *Kit) StartApp() error {
	env := map[string]string{"COLLECT_INITIAL_DELAY_MS": "3600000", "SBS_KNOWN_HOSTS_FILE": k.KnownHosts(), "TFTP_PORT": os.Getenv("TFTP_PORT")}
	if v := os.Getenv("SNMP_MAX_RPS"); v != "" {
		env["SNMP_MAX_RPS"] = v
	} else {
		env["SNMP_MAX_RPS"] = "20"
	}
	for key, v := range k.AppEnv {
		env[key] = v
	}
	app, err := testapp.Start(testapp.Options{RealSwitch: true, Env: env})
	if err != nil {
		return err
	}
	k.App = app
	k.Base = app.URL("")
	k.Key = app.Key
	k.Sayf("The Go server answers (port %d)", app.Port)
	return nil
}

// SaveSwitch saves the switch in the app as the page does (PUT /api/state),
// so its collector reads it every interval seconds.
func (k *Kit) SaveSwitch(interval int) error {
	r := k.Do("PUT", "/api/state", M{"switches": []any{M{"host": k.Host, "target": k.TargetJSON(), "interval": interval}}, "activeId": nil})
	if !r.HTTPOK {
		return fmt.Errorf("PUT /api/state: %d %s", r.Status, r.Error())
	}
	return nil
}

// WaitForSnapshot waits for the collector's first full read of the switch.
func (k *Kit) WaitForSnapshot(d time.Duration) error {
	end := time.Now().Add(d)
	for {
		r := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil)
		if r.HTTPOK && r.M["data"] != nil {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("no snapshot of %s: %d %s", k.Host, r.Status, r.Error())
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Stop ends the app.
func (k *Kit) Stop() {
	if k.App != nil {
		k.App.Stop()
		k.App = nil
	}
}

// TargetJSON is the target as the API takes it.
func (k *Kit) TargetJSON() M {
	return M{"host": k.Host, "port": 161, "version": "2c", "community": k.Community}
}

// Reply is an answer from the app: its fields, plus HTTPOK and Status.
type Reply struct {
	M
	HTTPOK bool
	Status int
}

// Error is the answer's error text, or "".
func (r Reply) Error() string { return Str(r.M["error"]) }

// Post sends body (with the target added) as a panel does.
func (k *Kit) Post(path string, body M) Reply {
	b := M{"target": k.TargetJSON()}
	for key, v := range body {
		b[key] = v
	}
	return k.Do("POST", path, b)
}

// Authorize adds the app's dashboard key to a request to it.
func (k *Kit) Authorize(req *http.Request) {
	if k.Key != "" {
		req.Header.Set(dashkey.Header, k.Key)
	}
}

// Do is one request to the app, the body as JSON when not nil.
func (k *Kit) Do(method, path string, body any) Reply {
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, k.Base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	k.Authorize(req)
	c := http.Client{Timeout: 10 * time.Minute}
	r, err := c.Do(req)
	if err != nil {
		return Reply{M: M{"error": err.Error()}}
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	m := M{}
	if d := json.NewDecoder(bytes.NewReader(raw)); d.Decode(&m) != nil {
		var any any
		if json.Unmarshal(raw, &any) == nil {
			m = M{"value": any}
		} else {
			m = M{"error": "HTTP " + strconv.Itoa(r.StatusCode)}
		}
	}
	return Reply{M: m, HTTPOK: r.StatusCode >= 200 && r.StatusCode < 300, Status: r.StatusCode}
}

// ---- raw reads ----

// Session is a session on the target.
func (k *Kit) Session() (*snmpx.Session, error) { return snmpx.Open(k.Target) }

// VB is one object as read: Missing when the switch has no such object.
type VB struct {
	OID     string
	Type    int
	Value   any
	Missing string
}

// Get reads objects in one PDU.
func (k *Kit) Get(oids ...string) ([]VB, error) {
	s, err := k.Session()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	vbs, err := s.Get(oids)
	if err != nil {
		return nil, fmt.Errorf("GET failed: %v", err)
	}
	out := make([]VB, len(vbs))
	for i, v := range vbs {
		if v.IsError() {
			out[i] = VB{OID: v.OID, Missing: v.ErrorText()}
		} else {
			out[i] = VB{OID: v.OID, Type: v.Type, Value: v.Value}
		}
	}
	return out, nil
}

// Walk reads a table (up to 4000 rows).
func (k *Kit) Walk(oid string) ([]VB, error) {
	s, err := k.Session()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	rows, _, err := snmpx.WalkRaw(s, oid, snmpx.WalkOpts{MaxRows: 4000})
	if err != nil {
		return nil, fmt.Errorf("walk %s failed: %v", oid, err)
	}
	out := make([]VB, len(rows))
	for i, v := range rows {
		out[i] = VB{OID: v.OID, Type: v.Type, Value: v.Value}
	}
	return out, nil
}

// Num reads one number; ok is false when the switch has none.
func (k *Kit) Num(oid string) (int64, bool) {
	v, err := k.Get(oid)
	if err != nil || len(v) == 0 || v[0].Missing != "" {
		return 0, false
	}
	return toInt(v[0].Value), true
}

// Hex reads one byte string as hex, or "" when there is none.
func (k *Kit) Hex(oid string) string {
	v, err := k.Get(oid)
	if err != nil || len(v) == 0 || v[0].Missing != "" {
		return ""
	}
	b, ok := v[0].Value.([]byte)
	if !ok {
		return ""
	}
	return hex.EncodeToString(b)
}

// Text reads one string (latin1, trailing NULs dropped), or "" when there is none.
func (k *Kit) Text(oid string) (string, bool) {
	v, err := k.Get(oid)
	if err != nil || len(v) == 0 || v[0].Missing != "" {
		return "", false
	}
	if b, ok := v[0].Value.([]byte); ok {
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return strings.TrimRight(string(r), "\x00"), true
	}
	return fmt.Sprint(v[0].Value), true
}

// Enc is a value as compared: hex for bytes, the number or text otherwise.
func Enc(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return "hex:" + hex.EncodeToString(x)
	}
	return fmt.Sprint(v)
}

// Snapshot is objects and whole tables: oid -> value as read.
type Snapshot map[string]VB

// Spec is what a snapshot reads.
type Spec struct {
	Objects []string
	Tables  []string
}

// Snapshot reads spec.
func (k *Kit) Snapshot(spec Spec) (Snapshot, error) {
	out := Snapshot{}
	for i := 0; i < len(spec.Objects); i += 20 {
		end := min(i+20, len(spec.Objects))
		vbs, err := k.Get(spec.Objects[i:end]...)
		if err != nil {
			return out, err
		}
		for _, v := range vbs {
			if v.Missing == "" {
				out[v.OID] = v
			}
		}
	}
	for _, t := range spec.Tables {
		rows, err := k.Walk(t)
		if err != nil {
			return out, err
		}
		for _, v := range rows {
			out[v.OID] = v
		}
	}
	return out, nil
}

var trailingZeros = regexp.MustCompile(`(00)+$`)

func show(v VB, ok bool) string {
	if !ok {
		return "(none)"
	}
	s := trailingZeros.ReplaceAllString(Enc(v.Value), "..")
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

// Differences names what differs between two snapshots.
func Differences(a, b Snapshot) []string {
	keys := map[string]bool{}
	for o := range a {
		keys[o] = true
	}
	for o := range b {
		keys[o] = true
	}
	var sorted []string
	for o := range keys {
		sorted = append(sorted, o)
	}
	sort.Slice(sorted, func(i, j int) bool { return snmpx.OIDCompare(sorted[i], sorted[j]) < 0 })
	var out []string
	for _, o := range sorted {
		x, okA := a[o]
		y, okB := b[o]
		if !okA || !okB || Enc(x.Value) != Enc(y.Value) {
			out = append(out, o+": "+show(x, okA)+" -> "+show(y, okB))
		}
	}
	return out
}

// Set is one SET of vbs in one PDU; the error names a refused varbind too.
func (k *Kit) Set(vbs ...snmpx.SetVB) error {
	s, err := k.Session()
	if err != nil {
		return err
	}
	defer s.Close()
	got, err := s.Set(vbs)
	if err != nil {
		return err
	}
	for _, v := range got {
		if v.IsError() {
			return fmt.Errorf("%s: %s", v.OID, v.ErrorText())
		}
	}
	return nil
}

// PutBack sets objects back exactly as they were read (same type, same
// bytes), one PDU each, in the order given. It returns the ones refused.
func (k *Kit) PutBack(before Snapshot, oids ...string) []string {
	var refused []string
	for _, o := range oids {
		v, ok := before[o]
		if !ok {
			continue
		}
		if err := k.Set(snmpx.SetVB{OID: o, Type: v.Type, Value: v.Value}); err != nil {
			refused = append(refused, o+": "+err.Error())
		}
	}
	return refused
}

// EnsureVlan makes the test VLAN when the switch does not have it, as the
// VLANs page makes one: its bit set in the static VLAN-list bitmap
// (rldot1qVlanStaticList, 1024 VLANs a column). undo clears the bit again
// when it was set here.
func (k *Kit) EnsureVlan(vlan int) (made bool, undo func(), err error) {
	vb, err := k.Get("1.3.6.1.2.1.17.7.1.4.3.1.5." + strconv.Itoa(vlan))
	if err == nil && len(vb) == 1 && vb[0].Missing == "" && vb[0].Value != nil {
		return false, func() {}, nil
	}
	list := "1.3.6.1.4.1.9.6.1.101.48.69.1." + strconv.Itoa(2+(vlan-1)/1024) + ".0"
	bit := (vlan - 1) % 1024
	flip := func(on bool) []string {
		cur, err := k.Get(list)
		if err != nil || len(cur) != 1 || cur[0].Missing != "" {
			return []string{list + ": the VLAN list could not be read"}
		}
		raw, ok := cur[0].Value.([]byte)
		if !ok {
			return []string{list + ": the VLAN list could not be read"}
		}
		b := make([]byte, 128)
		copy(b, raw)
		if on {
			b[bit>>3] |= 0x80 >> (bit & 7)
		} else {
			b[bit>>3] &^= 0x80 >> (bit & 7)
		}
		return k.PutBack(Snapshot{list: {OID: list, Type: 4, Value: b}}, list)
	}
	if r := flip(true); len(r) > 0 {
		return false, nil, fmt.Errorf("VLAN %d could not be made: %s", vlan, r[0])
	}
	k.Sayf("  made VLAN %d for the test; it is removed at the end", vlan)
	return true, func() {
		if r := flip(false); len(r) > 0 {
			k.Sayf("  VLAN %d could not be removed: %s", vlan, r[0])
		} else {
			k.Sayf("  removed VLAN %d, made for the test", vlan)
		}
	}, nil
}

// Section runs one part; a panic or error in it is a FAIL of that part,
// never the end of the run.
func (k *Kit) Section(title string, fn func() error) {
	k.Say("---- " + title)
	defer func() {
		if r := recover(); r != nil {
			k.Check(title+" ran to the end", false, fmt.Sprint(r))
		}
	}()
	if err := fn(); err != nil {
		k.Check(title+" ran to the end", false, err.Error())
	}
}

// PutBacks is the usual closing note.
const PutBacks = "Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these put-backs."

// Finish is the verdict, an optional closing line (RESTORED OK, NOT
// RESTORED, ...), the note about startup (note "-" for none), and the
// results file. It stops the app and returns the exit code: 1 when a check
// failed or ok is false.
func (k *Kit) Finish(closing string, ok bool, note string) int {
	failed := k.Failed()
	if failed > 0 {
		k.Sayf("%d CHECK(S) FAILED", failed)
	} else {
		k.Sayf("ALL %d CHECKS PASSED", len(k.Results))
	}
	if closing != "" {
		k.Say(closing)
	}
	switch note {
	case "-":
	case "":
		k.Say(PutBacks)
	default:
		k.Say(note)
	}
	if k.OutDir != "" {
		os.MkdirAll(k.OutDir, 0o755)
		tag := k.Name
		if tag != "" {
			tag += "-"
		}
		host := regexp.MustCompile(`[^0-9a-zA-Z.]`).ReplaceAllString(k.Host, "_")
		file := filepath.Join(k.OutDir, "switch-test-"+tag+host+".txt")
		res, _ := json.MarshalIndent(k.Results, "", "  ")
		os.WriteFile(file, []byte(strings.Join(k.Lines, "\n")+"\n\n"+string(res)+"\n"), 0o644)
		fmt.Println("Wrote " + file)
	}
	k.Stop()
	if failed > 0 || !ok {
		return 1
	}
	return 0
}

// BitOf is one bit of a PortList / VLAN-list bitmap in hex: bit 1 is the
// top bit of byte 0.
func BitOf(hexStr string, n int) bool {
	bit := n - 1
	i := bit / 8
	if len(hexStr) < i*2+2 {
		return false
	}
	v, err := strconv.ParseUint(hexStr[i*2:i*2+2], 16, 8)
	return err == nil && (v>>(7-bit%8))&1 == 1
}

// ---- reading answers ----

// Str is a JSON value as text ("" for nil).
func Str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// JSON is v as compact JSON.
func JSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// Num is a JSON number (or numeric string) as float64.
func Num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case uint64:
		return int64(x)
	case int:
		return int64(x)
	}
	return 0
}

// Obj is v as an object (empty when it is not one).
func Obj(v any) M {
	if m, ok := v.(M); ok {
		return m
	}
	return M{}
}

// Arr is v as a list (empty when it is not one).
func Arr(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

// Truthy is JavaScript's truthiness.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

// PutBackChanged reads spec again, sets back what differs from before
// (each object that was there before, in OID order), and returns what still
// differs after.
func (k *Kit) PutBackChanged(before Snapshot, spec Spec) []string {
	now, err := k.Snapshot(spec)
	if err != nil {
		return []string{err.Error()}
	}
	if diffs := Differences(before, now); len(diffs) > 0 {
		var oids []string
		for _, d := range diffs {
			o, _, _ := strings.Cut(d, ":")
			if _, ok := before[o]; ok {
				oids = append(oids, o)
			}
		}
		if refused := k.PutBack(before, oids...); len(refused) > 0 {
			k.Say("  put-back refused: " + strings.Join(refused, "; "))
		}
	}
	after, err := k.Snapshot(spec)
	if err != nil {
		return []string{err.Error()}
	}
	return Differences(before, after)
}

// Restored checks that nothing differs and says RESTORED OK or NOT RESTORED.
func (k *Kit) Restored(final []string) bool {
	ok := k.Check("every value read as it did before", len(final) == 0, strings.Join(final, " | "))
	if ok {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return ok
}

// KnownHosts is the file of trusted SSH keys the app is given:
// SBS_KNOWN_HOSTS_FILE, or known-hosts.json in the repository.
func (k *Kit) KnownHosts() string {
	if f := os.Getenv("SBS_KNOWN_HOSTS_FILE"); f != "" || k.Root == "" {
		return f
	}
	return filepath.Join(k.Root, "known-hosts.json")
}

// MIB is the app's name database (public/mib/oid-db.json).
func (k *Kit) MIB() *mib.DB {
	if k.db == nil {
		k.db = mib.Load(filepath.Join(k.Root, "public", "mib", "oid-db.json"))
	}
	return k.db
}

// Resolve is a name such as "vlanPortModeState.4" as a numeric OID (as it is when it is one).
func (k *Kit) Resolve(name string) string {
	if o, err := k.MIB().Resolve(name); err == nil {
		return o
	}
	return name
}

// Reader is the app's own reader on a fresh session: call done when finished.
func (k *Kit) Reader() (r *reads.R, done func(), err error) {
	s, err := k.Session()
	if err != nil {
		return nil, nil, err
	}
	return reads.New(s, k.MIB()), func() { s.Close() }, nil
}

// Copy runs fn with a copier on this PC's TFTP port (TFTP_PORT, or 69),
// closed again after, so the app can take the port for its own copies.
func (k *Kit) Copy(fn func(c *cfgcopy.Copier) error) error {
	srv := tftp.New()
	defer srv.Close()
	// The copier closes each reader's session itself.
	c := &cfgcopy.Copier{Host: k.Host, TFTP: srv, TftpPort: TftpPortFromEnv(), Open: func() (*reads.R, error) {
		r, _, err := k.Reader()
		return r, err
	}}
	if c.TftpPort == 0 {
		c.TftpPort = -1
	}
	return fn(c)
}

// FetchConfig copies the switch's running or startup configuration to this
// PC over TFTP and returns its text, lines ending "\n".
func (k *Kit) FetchConfig(kind string, timeout time.Duration) (string, error) {
	var text string
	err := k.Copy(func(c *cfgcopy.Copier) error {
		m, err := c.FetchConfig(kind, timeout)
		if err == nil {
			text = strings.ReplaceAll(strings.ReplaceAll(Str(m["text"]), "\r\n", "\n"), "\r", "\n")
		}
		return err
	})
	return text, err
}

// MergeRunning merges configuration lines into the running configuration
// over TFTP (the clean-up path only).
func (k *Kit) MergeRunning(text string) error {
	return k.Copy(func(c *cfgcopy.Copier) error {
		_, err := c.PushFile(cfgcopy.Push{Dest: "running", Buffer: []byte(strings.ReplaceAll(text, "\n", "\r\n") + "\r\n"), Timeout: 30 * time.Second})
		return err
	})
}
