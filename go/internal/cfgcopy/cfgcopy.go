// Package cfgcopy is the rlCopyTable half of config-fetch.js and
// switch-maint.js: the switch copies a configuration to this app's TFTP
// receiver (FetchConfig), one configuration over another on the switch
// (CopyConfig, "sync"), and a file from this app into startup or
// running (PushFile, RestoreStartup).
//
// There is no MIB object that returns configuration text, so SNMP can only
// trigger a file transfer: a row in rlCopyTable tells the switch to copy,
// and the file lands on (or is read from) the TFTP server embedded in this
// app (internal/tftp). The switch has to reach this machine, so the
// address is worked out per request from the route to that switch.
package cfgcopy

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	mrand "math/rand"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
)

const copyEntry = "1.3.6.1.4.1.9.6.1.101.87.2.1" // rlCopyEntry

// ConfigEqual is rlRunningCDBequalToStartupCDB: the switch's own answer to
// "is the running configuration saved?".
const ConfigEqual = "1.3.6.1.4.1.9.6.1.101.1.13.0"

// The rlCopyEntry columns.
const (
	colSourceLocation = 3
	colSourceIP       = 4
	colSourceUnit     = 5
	colSourceFileName = 6
	colSourceFileType = 7
	colDestLocation   = 8
	colDestIP         = 9
	colDestUnit       = 10
	colDestFileName   = 11
	colDestFileType   = 12
	colOperationState = 14
	colRowStatus      = 17
)

const (
	locLocal = 1
	locTFTP  = 3
)

// File types (rlCopySourceFileType / rlCopyDestinationFileType).
const (
	FileOther         = 1
	FileRunningConfig = 2
	FileStartupConfig = 3
	FileBackupConfig  = 4
	FileImage         = 8
	FileLogging       = 11
	FileMirrorConfig  = 12
	FileUSB           = 13
	FileDashboard     = 14 // findit-tech-support
	FileLanguage      = 16
)

var stateNames = map[int]string{1: "uploadInProgress", 2: "downloadInProgress", 3: "copyFailed", 4: "copyTimedout", 5: "copyFinished"}

// Kinds are the configurations by name.
var Kinds = map[string]int{"running": FileRunningConfig, "startup": FileStartupConfig, "backup": FileBackupConfig}

func oid(col, index int) string {
	return copyEntry + "." + strconv.Itoa(col) + "." + strconv.Itoa(index)
}

func stateName(st int) string {
	if n, ok := stateNames[st]; ok {
		return n
	}
	return strconv.Itoa(st)
}

func randIndex() int { return mrand.Intn(900) + 100 }

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func base36Now() string { return strconv.FormatInt(time.Now().UnixMilli(), 36) }

// LocalAddressFor is localAddressFor: this machine's address towards host.
func LocalAddressFor(host string) (string, error) {
	c, err := net.Dial("udp4", net.JoinHostPort(host, "9"))
	if err == nil {
		defer c.Close()
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok && a.IP != nil && !a.IP.IsUnspecified() {
			return a.IP.String(), nil
		}
	}
	return "", errors.New("Could not determine a local address reachable from " + host)
}

// SendsFrom is the switch's own address on this machine's network
// (localIP), when it has one and it is not host: a switch that routes for
// that network sends its TFTP copies from that interface, so a firewall
// rule that lets in UDP 69 from host alone drops them (lab .254, 15 Dec
// 2026). "" when the switch has no interface there, or it is host.
func SendsFrom(r *reads.R, host, localIP string) string {
	rows, err := r.WalkSubtree(ipAdEntNetMask, 64)
	if err != nil {
		return ""
	}
	var ifs []Iface
	for _, vb := range rows {
		addr := net.ParseIP(strings.TrimPrefix(vb.OID, ipAdEntNetMask+"."))
		mask := asIP(vb.Value)
		if addr != nil && mask != nil {
			ifs = append(ifs, Iface{Addr: addr, Mask: mask})
		}
	}
	return sendsFrom(ifs, host, localIP)
}

// onFlashNamed says whether flash lists a file whose name or full name holds
// name (without its .pcap: the switch may keep it otherwise).
func onFlashNamed(r *reads.R, name string) bool {
	l, err := r.ListFlash()
	if err != nil {
		return false
	}
	files, _ := l["files"].(reads.L)
	for _, f := range files {
		m, _ := f.(reads.M)
		for _, k := range []string{"name", "fullName"} {
			if v := reads.String(m[k]); v != "" && strings.Contains(v, strings.TrimSuffix(name, ".pcap")) {
				return true
			}
		}
	}
	return false
}

// FlashFileStatusOID is rlFileRowStatus of a file on flash, indexed by its
// name's bytes (latin1), as /api/flash/delete destroys it.
func FlashFileStatusOID(name string) string {
	units := utf16.Encode([]rune(name))
	parts := make([]string, len(units))
	for i, u := range units {
		parts[i] = strconv.Itoa(int(u & 0xff))
	}
	return "1.3.6.1.4.1.9.6.1.101.96.2.1.6." + strings.Join(parts, ".")
}

// ipAdEntNetMask is ipAddrTable's mask column, indexed by the address.
const ipAdEntNetMask = "1.3.6.1.2.1.4.20.1.3"

// Iface is one of the switch's IP interfaces.
type Iface struct{ Addr, Mask net.IP }

func sendsFrom(ifs []Iface, host, localIP string) string {
	local := net.ParseIP(localIP).To4()
	if local == nil {
		return ""
	}
	for _, f := range ifs {
		a, m := f.Addr.To4(), f.Mask.To4()
		// 0.x.x.x ("this network") and loopback addresses are the switch's
		// internal ones (.253 lists 0.255.255.1, 16 Dec 2026), and a mask
		// of 0.0.0.0 would take in every address.
		if a == nil || m == nil || a.Equal(local) || a[0] == 0 || a.IsLoopback() || a.IsLinkLocalUnicast() || net.IPMask(m).String() == "00000000" {
			continue
		}
		n := &net.IPNet{IP: a.Mask(net.IPMask(m)), Mask: net.IPMask(m)}
		if n.Contains(local) {
			if a.String() == host {
				return ""
			}
			return a.String()
		}
	}
	return ""
}

func asIP(v any) net.IP {
	switch x := v.(type) {
	case string:
		return net.ParseIP(x)
	case []byte:
		if len(x) == 4 {
			return net.IP(x)
		}
		return net.ParseIP(string(x))
	case net.IP:
		return x
	}
	return nil
}

// reachHint is the end of a copy's error when the switch's file never
// came or it never read ours: what must reach this machine, and from where.
func (c *Copier) reachHint(r *reads.R, localIP string, port int) string {
	msg := "The switch must be able to reach this machine on UDP " + strconv.Itoa(port) + "."
	if r == nil {
		return msg
	}
	if from := SendsFrom(r, c.Host, localIP); from != "" {
		msg += " It sends from " + from + ", its own address on this machine's network, not from " + c.Host +
			": a firewall rule must let in UDP " + strconv.Itoa(port) + " from " + from + "."
	}
	return msg
}

// Opener opens one SNMP session to the switch (buildSession): a read over
// it, and the close.
type Opener func() (*reads.R, error)

// Copier is what a copy needs: the switch's sessions, its address, the
// TFTP server and its port (-1: 69).
type Copier struct {
	Open     Opener
	Host     string
	TFTP     *tftp.Server
	TftpPort int
	// CopyFinished waits for the switch's rlCopyFinished trap: a channel
	// closed when it arrives, and a cancel.
	// Nil when there is no trap receiver.
	CopyFinished func() (<-chan struct{}, func())
	// GiveUp, when closed, ends a FetchConfig that is still waiting for the
	// file: its copy row is removed and it returns ErrGaveUp. The background
	// pull for change detection sets it, so a write from the page never
	// waits for a file that may not come. Nil: never.
	GiveUp <-chan struct{}
}

// ErrGaveUp is FetchConfig's error when GiveUp closed before the file came.
var ErrGaveUp = errors.New("The configuration pull was dropped to let a change through.")

// trapWait is the copy-finished trap's channel (nil: never) and its cancel.
func (c *Copier) trapWait() (<-chan struct{}, func()) {
	if c.CopyFinished == nil {
		return nil, func() {}
	}
	return c.CopyFinished()
}

// copySlots holds one slot per switch: the switch runs one copy at a time
// and refuses a second while the first runs ("The copy utility is being
// used by NMS"), so this app never asks for two at once. A stack saving
// takes long enough for the page's next fetch to land inside it.
var copySlots sync.Map // host -> chan struct{}

// slotWait is how long a copy waits for the switch's slot.
var slotWait = 4 * time.Minute

// claim takes host's copy slot, waiting for a copy already running; the
// release, or an error when the slot did not come free in time.
func claim(host string) (func(), error) {
	v, _ := copySlots.LoadOrStore(host, make(chan struct{}, 1))
	ch := v.(chan struct{})
	select {
	case ch <- struct{}{}:
	default:
		log.Printf("[config] Waiting for the copy already running on %s", host)
		select {
		case ch <- struct{}{}:
		case <-time.After(slotWait):
			return nil, errors.New("Another copy on this switch is still running (" + strconv.Itoa(int(slotWait.Minutes())) + " minutes). Try again when it has finished.")
		}
	}
	var once sync.Once
	return func() {
		once.Do(func() { <-ch })
	}, nil
}

func closeR(r *reads.R) {
	if r != nil && r.S != nil {
		r.S.Close()
	}
}

// getValue is getValue: one GET, refused on a varbind error.
func getValue(r *reads.R, o string) (any, error) {
	vbs, err := r.GetChunk([]string{o})
	if err != nil {
		return nil, err
	}
	if len(vbs) == 0 {
		return nil, errors.New("no answer")
	}
	if vbs[0].IsErr() {
		return nil, errors.New(snmpx.Varbind{Type: vbs[0].Type, OID: o}.ErrorText())
	}
	return vbs[0].Value, nil
}

func ii(o string, v int) snmpx.SetVB { return reads.I(o, v) }
func ip(o, addr string) snmpx.SetVB  { return snmpx.SetVB{OID: o, Type: 64, Value: addr} }
func oct(o, s string) snmpx.SetVB    { return reads.OCT(o, s) }

// rowEndWait is how long a copy's row gets to end before it is left to the
// switch; rowRest how long a row that says it ended gets to go by itself.
var rowEndWait, rowRest = 30 * time.Second, time.Second

// endRow clears a copy's row once the switch is done with it, and never
// before: the last byte of a file is not the end of its copy. A row
// destroyed while the switch still finishes is logged there as a failed
// copy, and with running as the source most likely crashed .253
// (SWITCH-NOTES, "crashed ending a copy"). A finished row mostly goes by
// itself. The caller holds the switch's copy slot.
func endRow(r *reads.R, t rowTable, index int) {
	var ended time.Time
	for end := time.Now().Add(rowEndWait); time.Now().Before(end); time.Sleep(rowRest / 4) {
		v, err := getValue(r, t.col(t.state, index))
		if err != nil {
			if isTimeout(err) {
				continue
			}
			return // gone
		}
		if st := int(reads.Number(v)); st < 3 || st > 5 {
			ended = time.Time{}
			continue
		}
		if ended.IsZero() {
			ended = time.Now()
		}
		if time.Since(ended) >= rowRest {
			_ = r.SetVarbinds(ii(t.status(index), reads.RowDestroy))
			return
		}
	}
	log.Printf("[config] A copy's row did not end in %v and is left to the switch (row %d)", rowEndWait, index)
}

// Done is awaitCopyCompletion's answer.
type Done struct {
	Finished, Failed bool
	Via              string
	State            *string
}

// AwaitOpts are awaitCopyCompletion's options. Trap is the completion trap,
// closed when it arrives; the state column and Saved are polled beside it.
type AwaitOpts struct {
	R     *reads.R
	Index int
	// Saved is the caller's own answer to "has it happened?" (the save's
	// rlRunningCDBequalToStartupCDB): nil when it cannot be read. When set,
	// it decides, and a trap alone does not: a stack sends one
	// rlCopyFinished for each unit, and a trap names no copy.
	Saved            func() *bool
	RowGoneMeansDone bool
	Ceiling, Poll    time.Duration
	Trap             <-chan struct{}
	// TrapGrace is how long Saved may keep answering "no" after the switch
	// said the copy finished (default 20 s). A switch that does not answer
	// Saved at all after that is taken at its word at the ceiling.
	TrapGrace time.Duration
}

// AwaitCopyCompletion is awaitCopyCompletion: polls Saved (authoritative)
// and rlCopyOperationState as a backstop, finished(5) completing and
// failed(3)/timedout(4) failing. A read error means the row is gone, which
// is done only with RowGoneMeansDone and once the row was seen. Without
// Saved, the trap completes.
func AwaitCopyCompletion(o AwaitOpts) Done {
	if o.Ceiling <= 0 {
		o.Ceiling = 600 * time.Second
	}
	if o.Poll <= 0 {
		o.Poll = 1500 * time.Millisecond
	}
	if o.TrapGrace <= 0 {
		o.TrapGrace = 20 * time.Second
	}
	var last *string
	set := func(s string) { last = &s }
	deadline := time.Now().Add(o.Ceiling)
	// When the switch said it finished (the trap, or finished(5)) while
	// Saved decides, and how it said so.
	var trapAt time.Time
	trapVia := ""
	var falseSince time.Time // Saved first read "not saved" after that
	for time.Now().Before(deadline) {
		select {
		case <-time.After(o.Poll):
		case <-o.Trap:
			if o.Saved == nil {
				return Done{Finished: true, Via: "trap", State: last}
			}
			// Saved decides; the trap only says to look now.
			o.Trap = nil
			if trapAt.IsZero() {
				trapAt, trapVia = time.Now(), "trap"
			}
		}
		if o.Saved != nil {
			if v := o.Saved(); v != nil {
				if *v {
					return Done{Finished: true, Via: "predicate", State: last}
				}
				if !trapAt.IsZero() && falseSince.IsZero() {
					falseSince = time.Now()
				}
			}
			// Finished, the switch said, yet it answers "not saved" for
			// TrapGrace: it was not saved.
			if !falseSince.IsZero() && time.Since(falseSince) > o.TrapGrace {
				break
			}
		}
		if o.R != nil {
			v, err := getValue(o.R, oid(colOperationState, o.Index))
			if err != nil {
				if o.RowGoneMeansDone && last != nil && !isTimeout(err) {
					set("row removed on completion")
					return Done{Finished: true, Via: "rowGone", State: last}
				}
				continue
			}
			st := int(reads.Number(v))
			set(stateName(st))
			if st == 5 {
				if o.Saved == nil {
					return Done{Finished: true, Via: "state", State: last}
				}
				if trapAt.IsZero() {
					trapAt, trapVia = time.Now(), "state"
				}
			}
			if st == 3 || st == 4 {
				return Done{Failed: true, Via: "state", State: last}
			}
		}
	}
	if !trapAt.IsZero() && falseSince.IsZero() {
		// The switch said it finished and never answered Saved after:
		// taken at its word.
		return Done{Finished: true, Via: trapVia, State: last}
	}
	return Done{Via: "ceiling", State: last}
}

// isTimeout says the switch did not answer: a stack stops answering SNMP
// for many seconds while it saves (both units write flash), after taking
// the SET that started it.
func isTimeout(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Request timed out")
}

// isBusy is the switch refusing a copy while another one runs: "The copy
// utility is being used by NMS." (4.1.9.92, a two-unit stack, Dec 2026).
func isBusy(err error) bool {
	if err == nil {
		return false
	}
	t := strings.ToLower(err.Error())
	return strings.Contains(t, "copy utility is being used") || strings.Contains(t, "is being used by nms") || isTaken(t)
}

// isTaken is the switch's "Resource running CDB and backup unit currently
// not available, taken by autosmartports. Please try later" (lower case):
// it was reacting to a copy into running a moment before (.253, 23 Dec 2026).
func isTaken(t string) bool { return strings.Contains(t, "currently not available, taken by") }

// isAccessRefusal is an answer that means the credentials may not write.
func isAccessRefusal(err error) bool {
	if err == nil {
		return false
	}
	t := err.Error()
	for _, s := range []string{"NoAccess", "NotWritable", "AuthorizationError", "NoSuchName", "ReadOnly", "NoCreation"} {
		if strings.HasPrefix(t, s) {
			return true
		}
	}
	return false
}

// refusal turns the last refusal of a copy row into what to tell the user.
// Only an answer that means "not allowed" blames the credentials.
func refusal(err error) error {
	why := strings.TrimRight(err.Error(), ".")
	switch {
	case isTaken(strings.ToLower(why)):
		return errors.New("The switch is still busy (" + why + "). Wait about a minute and try again.")
	case isBusy(err):
		return errors.New("The switch is still busy with another copy (" + why + "). Wait for it to finish, about a minute on a stack, and try again.")
	case isTimeout(err):
		return errors.New("The switch did not answer the copy request (" + why + "). It may be busy (a stack does not answer while it saves), or the SNMP credentials may be read-only.")
	case isAccessRefusal(err):
		return errors.New("The switch refused to create a copy request (" + why + "). This usually means the SNMP credentials are read-only.")
	}
	return errors.New("The switch refused to create a copy request (" + why + ").")
}

// starter creates a copy row and works out what a timeout or a busy copy
// utility meant. Its functions are the switch's (a reads.R) outside tests.
type starter struct {
	set   func(vbs ...snmpx.SetVB) error
	get   func(o string) (any, error)
	sleep func(time.Duration)
	now   func() time.Time
	// trap closes when an rlCopyFinished arrives from the switch:
	// registered before the row, so one sent while the switch was silent
	// counts.
	trap <-chan struct{}
	// done is the caller's own proof the copy happened (the save's
	// rlRunningCDBequalToStartupCDB), or nil.
	done func() *bool
	// single tries only the one-PDU createAndGo (the shape the switch takes
	// for a file pulled from the app).
	single bool
	// table is the copy table the row goes in (rlCopyTable when empty).
	table rowTable
	// busyFor is how long a busy copy utility is waited for (default 2 min);
	// silentFor how long a switch that went silent after the SET is waited
	// for (default 3 min).
	busyFor, silentFor time.Duration
	logf               func(form string, err error)
}

func (c *Copier) starter(r *reads.R, trap <-chan struct{}, logf func(string, error)) starter {
	return starter{
		set:   func(vbs ...snmpx.SetVB) error { return r.SetVarbinds(vbs...) },
		get:   func(o string) (any, error) { return getValue(r, o) },
		sleep: time.Sleep,
		now:   time.Now,
		trap:  trap,
		logf:  logf,
	}
}

// waitDone polls done every 2 s: true once it reads true (or the trap came
// while it could not be read), false once it has read "no" for quiet, or
// at most until max.
func waitDone(done func() *bool, trap <-chan struct{}, sleep func(time.Duration), now func() time.Time, quiet, max time.Duration) bool {
	end := now().Add(max)
	var noSince time.Time
	for {
		v := done()
		switch {
		case v != nil && *v:
			return true
		case v != nil:
			if noSince.IsZero() {
				noSince = now()
			}
			if now().Sub(noSince) >= quiet {
				return false
			}
		case fired(trap):
			// Silent, but the switch said a copy finished: look again.
		}
		if now().After(end) {
			return false
		}
		sleep(2 * time.Second)
	}
}

func fired(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// start creates the row with the row-creation forms in turn: one PDU with
// createAndGo, createAndGo then the columns, createAndWait then the columns
// then active. Returns the form that took.
//
// A refusal moves on to the next form, but two answers do not:
//   - busy ("the copy utility is being used"): another copy is running.
//     Nothing was made; the same form is tried again every few seconds
//     until the copy utility is free.
//   - no answer: the switch may well have taken the SET and gone silent
//     while it copies (a stack does, saving). Once it answers again, the
//     row there, the trap or done say it did; only a switch that answers
//     with none of them gets the next form. A switch still silent at the
//     end is taken to be copying, for the caller's wait to decide.
func (st starter) start(index int, columns []snmpx.SetVB) (string, error) {
	if st.sleep == nil {
		st.sleep = time.Sleep
	}
	if st.now == nil {
		st.now = time.Now
	}
	if st.busyFor <= 0 {
		st.busyFor = 2 * time.Minute
	}
	if st.silentFor <= 0 {
		st.silentFor = 3 * time.Minute
	}
	logf := st.logf
	if logf == nil {
		logf = func(string, error) {}
	}
	status := st.table.status(index)
	rs := func(v int) snmpx.SetVB { return ii(status, v) }
	type form struct {
		name string
		run  func() error
	}
	forms := []form{
		{"single-PDU createAndGo", func() error {
			return st.set(append(append([]snmpx.SetVB{}, columns...), rs(reads.RowCreateAndGo))...)
		}},
		{"createAndGo then populate", func() error {
			if err := st.set(rs(reads.RowCreateAndGo)); err != nil {
				return err
			}
			return st.set(columns...)
		}},
		{"createAndWait then activate", func() error {
			if err := st.set(rs(reads.RowCreateAndWait)); err != nil {
				return err
			}
			if err := st.set(columns...); err != nil {
				return err
			}
			return st.set(rs(reads.RowActive))
		}},
	}
	if st.single {
		forms = forms[:1]
	}
	busyEnd := time.Time{}
	var last error
	for i := 0; i < len(forms); {
		f := forms[i]
		err := f.run()
		logf(f.name, err)
		if err == nil {
			return f.name, nil
		}
		last = err
		switch {
		case isBusy(err):
			// A later form may have made half a row before the refusal.
			if i > 0 {
				_ = st.set(rs(reads.RowDestroy))
			}
			if busyEnd.IsZero() {
				busyEnd = st.now().Add(st.busyFor)
			}
			if st.now().After(busyEnd) {
				return "", err
			}
			st.sleep(3 * time.Second)
			continue
		case isTimeout(err):
			if took := st.settle(index); took != "" {
				logf(f.name+" (unanswered, "+took+")", nil)
				return f.name, nil
			}
		}
		i++
	}
	return "", last
}

// settle waits for a switch that did not answer the SET to answer again and
// says whether the copy started: how it knows, or "" when it did not.
func (st starter) settle(index int) string {
	end := st.now().Add(st.silentFor)
	for {
		if fired(st.trap) {
			return "the switch sent copy-finished"
		}
		if st.done != nil {
			if v := st.done(); v != nil && *v {
				return "the switch reports it done"
			}
		}
		_, err := st.get(st.table.status(index))
		if err == nil {
			return "the row is there"
		}
		if !isTimeout(err) {
			// It answers, and the row is not there: a copy that already
			// ended removes it. Give its trap a moment, and done (a save
			// can take a while to read as done) up to 20 s of "no".
			if st.done == nil {
				st.sleep(2 * time.Second)
				if fired(st.trap) {
					return "the switch sent copy-finished"
				}
				return ""
			}
			if waitDone(st.done, st.trap, st.sleep, st.now, 20*time.Second, st.silentFor) {
				return "the switch reports it done"
			}
			return ""
		}
		if st.now().After(end) {
			return "still silent, taken to be copying"
		}
		st.sleep(2 * time.Second)
	}
}

func (c *Copier) startTFTP() (int, error) {
	port, err := c.TFTP.Start(c.TftpPort)
	if err != nil {
		shown := c.TftpPort
		if shown <= 0 {
			shown = 69
		}
		msg := "Could not start the built-in TFTP receiver on UDP " + strconv.Itoa(shown) + ": " + err.Error()
		if strings.Contains(err.Error(), "EACCES") {
			msg += ". Ports below 1024 need elevated privileges on this OS - run elevated, or set TFTP_PORT to something above 1024 (note the switch will still try port 69 unless it can be told otherwise)."
		} else {
			msg += ". Another TFTP server may already be running."
		}
		return 0, errors.New(msg)
	}
	return port, nil
}

// jsLen is a JavaScript string's length: UTF-16 code units.
func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

// FetchConfig is fetchConfig: the switch copies a configuration (running,
// startup or backup) to this app's TFTP receiver. Returns { kind, text,
// bytes, lines, via: { tftpServer, tftpPort, fileName }, state }.
func (c *Copier) FetchConfig(kind string, timeout time.Duration) (reads.M, error) {
	if kind == "" {
		kind = "running"
	}
	fileType, ok := Kinds[kind]
	if !ok {
		return nil, errors.New("Unknown configuration type: " + kind)
	}
	port, err := c.startTFTP()
	if err != nil {
		return nil, err
	}
	localIP, err := LocalAddressFor(c.Host)
	if err != nil {
		return nil, err
	}
	// Unique per attempt and unguessable: the receiver takes a write only
	// under a name it is waiting for.
	fileName := kind + "-" + base36Now() + "-" + randHex(6) + ".cfg"
	index := randIndex()
	release, err := claim(c.Host)
	if err != nil {
		return nil, err
	}
	// A pull given up hands the row, the session and the slot to the wait
	// for its end.
	handedOn := false
	defer func() {
		if !handedOn {
			release()
		}
	}()
	log.Printf("[config] Requesting configuration over TFTP: %s %s %s %s:%d (row %d)", c.Host, kind, fileName, localIP, port, index)

	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer func() {
		if !handedOn {
			closeR(r)
		}
	}()
	cleanup := func() { endRow(r, classicTable, index) }

	columns := []snmpx.SetVB{
		ii(oid(colSourceLocation, index), locLocal),
		ii(oid(colSourceFileType, index), fileType),
		ii(oid(colDestLocation, index), locTFTP),
		ip(oid(colDestIP, index), localIP),
		oct(oid(colDestFileName, index), fileName),
		ii(oid(colDestFileType, index), FileOther),
	}
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	// Registered before the copy starts: the receiver refuses a name nobody
	// is waiting for.
	file := c.TFTP.ExpectAsync(fileName, timeout)
	trap, cancel := c.trapWait()
	defer cancel()

	if _, err := c.starter(r, trap, func(form string, e error) {
		if e == nil {
			log.Printf("[config] Copy row created: %s %s", c.Host, form)
		} else {
			log.Printf("[config] Row creation attempt refused: %s %s %s", c.Host, form, e.Error())
		}
	}).start(index, columns); err != nil {
		c.TFTP.Forget(fileName)
		return nil, refusal(err)
	}

	deadline := time.Now().Add(timeout)
	var last *string
	var outcome *tftp.Got
	gaveUp := func() (reads.M, error) {
		handedOn = true
		go func() {
			defer release()
			defer closeR(r)
			cleanup()
		}()
		c.TFTP.Forget(fileName)
		log.Printf("[config] Configuration pull dropped for a write: %s %s", c.Host, kind)
		return nil, ErrGaveUp
	}
	for outcome == nil && time.Now().Before(deadline) {
		select {
		case <-c.GiveUp:
			return gaveUp()
		case <-time.After(1500 * time.Millisecond):
		}
		st := -1
		if v, err := getValue(r, oid(colOperationState, index)); err == nil {
			st = int(reads.Number(v))
			s := stateName(st)
			last = &s
		} else if last == nil {
			s := "row no longer present"
			last = &s
		}
		if st == 3 || st == 4 {
			cleanup()
			c.TFTP.Forget(fileName)
			return nil, fmt.Errorf("The switch reported %s. Check that SNMP write access is allowed and that the switch can reach %s:%d over UDP.", stateName(st), localIP, port)
		}
		select {
		case g := <-file:
			outcome = &g
		default:
		}
	}
	if outcome == nil {
		select {
		case g := <-file:
			outcome = &g
		case <-c.GiveUp:
			return gaveUp()
		}
	}
	cleanup()
	if outcome.Err != nil {
		ls := "unknown"
		if last != nil {
			ls = *last
		}
		return nil, fmt.Errorf("%s. Last reported copy state: %s. %s", outcome.Err.Error(), ls, c.reachHint(r, localIP, port))
	}
	c.TFTP.Forget(fileName)
	if len(outcome.Buf) > MaxConfigBytes {
		// A switch's configuration is tens of kilobytes. Anything this
		// large is not one, and each pull would be kept, hashed and
		// compared, and stored as a history version.
		log.Printf("[config] Configuration refused: larger than %d bytes: %s %s (%d bytes)", MaxConfigBytes, c.Host, kind, len(outcome.Buf))
		return nil, fmt.Errorf("The file the switch sent is %d bytes, larger than any configuration (%d bytes at most); it was not kept.", len(outcome.Buf), MaxConfigBytes)
	}
	text := string(outcome.Buf)
	log.Printf("[config] Configuration received: %s %s (%d bytes)", c.Host, kind, jsLen(text))
	var state any
	if last != nil {
		state = *last
	}
	return reads.M{
		"kind": kind, "text": text, "bytes": jsLen(text),
		"lines": strings.Count(text, "\n") + 1,
		"via":   reads.M{"tftpServer": localIP, "tftpPort": port, "fileName": fileName},
		"state": state,
	}, nil
}

// MaxConfigBytes is the largest configuration FetchConfig keeps: far
// above any C1200/C1300 configuration, far below what TFTP accepts for files.
const MaxConfigBytes = 8 << 20

// CopyConfig is copyConfig: one configuration over another on the switch,
// "copy running-config startup-config". Saving running to startup is
// confirmed by rlRunningCDBequalToStartupCDB, not by the row, which can
// vanish without anything having been written.
//
// A stack saving stops answering SNMP for half a minute or more while both
// units write flash, often before it answers the SET that started the
// save (.253, two units, 4.1.9.92, 10 Dec 2026). So an unanswered SET is
// waited out, not retried: a second request while the first copy runs is
// refused as busy, and the save the first one started is what counts.
func (c *Copier) CopyConfig(from, to string, unit int, timeout time.Duration) (reads.M, error) {
	fromT, ok1 := Kinds[from]
	toT, ok2 := Kinds[to]
	if !ok1 || !ok2 {
		return nil, errors.New("Unknown configuration type in copy " + from + " -> " + to)
	}
	if fromT == toT {
		return nil, errors.New("Source and destination are the same.")
	}
	saving := from == "running" && to == "startup"
	release, err := claim(c.Host)
	if err != nil {
		return nil, err
	}
	defer release()
	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer closeR(r)
	readSaved := func() *bool {
		v, err := getValue(r, ConfigEqual)
		if err != nil {
			return nil
		}
		b := reads.Number(v) == 1
		return &b
	}
	if saving {
		if s := readSaved(); s != nil && *s {
			return reads.M{"from": from, "to": to, "state": "already saved", "alreadyEqual": true}, nil
		}
	}
	if unit <= 0 {
		unit = 1
	}
	if timeout <= 0 {
		timeout = DefaultCopyTimeout
	}
	var saved func() *bool
	if saving {
		saved = readSaved
	}
	// Some firmware performs a local copy only with the unit numbers set.
	shapes := []struct {
		name  string
		units bool
	}{{"with unit numbers", true}, {"without unit numbers", false}}
	var attempted []string
	var lastRefusal error
	for _, shape := range shapes {
		index := randIndex()
		log.Printf("[config] Copying configuration on the switch: %s %s -> %s (row %d, %s)", c.Host, from, to, index, shape.name)
		columns := []snmpx.SetVB{
			ii(oid(colSourceLocation, index), locLocal),
			ii(oid(colSourceFileType, index), fromT),
			ii(oid(colDestLocation, index), locLocal),
			ii(oid(colDestFileType, index), toT),
		}
		if shape.units {
			columns = append(columns, ii(oid(colSourceUnit, index), unit), ii(oid(colDestUnit, index), unit))
		}
		// Listening before the row: a stack's trap can come while the SET
		// still waits for its answer.
		trap, cancel := c.trapWait()
		st := c.starter(r, trap, func(form string, e error) {
			if e == nil {
				log.Printf("[config] Copy row created: %s %s %s", c.Host, form, shape.name)
			} else {
				log.Printf("[config] Row creation attempt refused: %s %s %s %s", c.Host, shape.name, form, e.Error())
			}
		})
		st.done = saved
		form, err := st.start(index, columns)
		if err != nil && saving && !isBusy(err) && waitDone(saved, trap, time.Sleep, time.Now, 20*time.Second, timeout) {
			// A refused later form does not undo an earlier one the
			// switch took while silent (.253, a stack, 10 Dec 2026): the
			// saved flag is what counts.
			cancel()
			endRow(r, classicTable, index)
			log.Printf("[config] Configuration copied: %s %s -> %s (%s, via predicate, after %s)", c.Host, from, to, shape.name, err.Error())
			return reads.M{"from": from, "to": to, "state": "startup equal to running", "shape": shape.name, "method": "unanswered", "via": "predicate"}, nil
		}
		if err != nil {
			cancel()
			lastRefusal = err
			if isBusy(err) {
				// Another copy holds the switch: the other shape would be
				// refused the same way.
				return nil, refusal(err)
			}
			attempted = append(attempted, shape.name+": the switch refused every row-creation form ("+strings.TrimRight(err.Error(), ".")+")")
			continue
		}
		done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, Saved: saved, RowGoneMeansDone: !saving, Ceiling: timeout, Poll: time.Second, Trap: trap})
		cancel()
		endRow(r, classicTable, index)
		var state any
		if done.State != nil {
			state = *done.State
		}
		if done.Finished {
			log.Printf("[config] Configuration copied: %s %s -> %s (%s, via %s)", c.Host, from, to, shape.name, done.Via)
			if saving && done.Via == "predicate" {
				// The page skips re-reading both configurations when the
				// switch itself said they are equal.
				state = "startup equal to running"
			}
			return reads.M{"from": from, "to": to, "state": state, "shape": shape.name, "method": form, "via": done.Via}, nil
		}
		if done.Failed {
			s := "a failure"
			if done.State != nil {
				s = *done.State
			}
			attempted = append(attempted, shape.name+": the switch reported "+s)
		} else {
			s := shape.name + ": the row was accepted but the configuration was still unsaved after " + strconv.Itoa(int(timeout.Seconds()+0.5)) + " s"
			if done.State != nil {
				s += " (last state: " + *done.State + ")"
			}
			attempted = append(attempted, s)
		}
	}
	if len(attempted) == 2 && lastRefusal != nil && strings.Contains(attempted[0], "refused every") && strings.Contains(attempted[1], "refused every") {
		// Never started: say why as a refusal, credentials only when the
		// answer means it.
		return nil, refusal(lastRefusal)
	}
	lines := make([]string, len(attempted))
	for i, a := range attempted {
		lines[i] = "  • " + a
	}
	return nil, errors.New("The configuration was not saved. What was tried:\n" +
		strings.Join(lines, "\n") + "\nSome firmware does not perform this copy over SNMP. From the CLI it is \"copy running-config startup-config\", or \"write memory\".")
}

// DefaultCopyTimeout is how long a copy inside the switch may take: a stack
// of two saved in about 30 s on .253, silent the whole time.
const DefaultCopyTimeout = 120 * time.Second

// Push is what PushFile sends: to "startup", or to "running" (the lines
// merged into the running configuration, as the lab tests clean up). An
// image goes with CopyFile, which proves it landed.
type Push struct {
	Dest    string
	Buffer  []byte
	Timeout time.Duration
	Unit    int
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)
var leadDots = regexp.MustCompile(`^[._]+`)

// PushFile is pushFile: the switch copies Buffer from this app's TFTP
// server into startup or running. Returns { finished,
// shape, state, served, via }.
func (c *Copier) PushFile(p Push) (reads.M, error) {
	destType := 0
	switch p.Dest {
	case "startup":
		destType = FileStartupConfig
	case "running":
		destType = FileRunningConfig
	default:
		return nil, errors.New("dest must be startup or running.")
	}
	if len(p.Buffer) == 0 {
		return nil, errors.New("Nothing to send.")
	}
	port, err := c.TFTP.Start(c.TftpPort)
	if err != nil {
		shown := c.TftpPort
		if shown <= 0 {
			shown = 69
		}
		return nil, fmt.Errorf("Could not start the built-in TFTP server on UDP %d: %s", shown, err.Error())
	}
	localIP, err := LocalAddressFor(c.Host)
	if err != nil {
		return nil, err
	}
	fileName := "restore-" + base36Now() + "-" + randHex(6) + ".cfg"
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	release, err := claim(c.Host)
	if err != nil {
		return nil, err
	}
	defer release()
	c.TFTP.Offer(fileName, p.Buffer, timeout+time.Minute)
	defer c.TFTP.Withdraw(fileName)

	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer closeR(r)
	unit := p.Unit
	if unit <= 0 {
		unit = 1
	}
	shapes := []struct {
		name    string
		srcType int
	}{{"plain source", FileOther}, {"typed source", destType}}
	var refused []string
	var lastRefusal error
	for _, shape := range shapes {
		index := randIndex()
		columns := []snmpx.SetVB{
			ii(oid(colSourceLocation, index), locTFTP),
			ip(oid(colSourceIP, index), localIP),
			oct(oid(colSourceFileName, index), fileName),
			ii(oid(colSourceFileType, index), shape.srcType),
			ii(oid(colDestLocation, index), locLocal),
			ii(oid(colDestUnit, index), unit),
			ii(oid(colDestFileType, index), destType),
		}
		log.Printf("[maint] Copying a file to the switch over TFTP: %s %s (%s, %d bytes, %s:%d, row %d)", c.Host, p.Dest, shape.name, len(p.Buffer), localIP, port, index)
		trap, cancel := c.trapWait()
		st := c.starter(r, trap, func(form string, e error) {
			if e != nil {
				log.Printf("[maint] Copy row refused: %s %s %s", c.Host, shape.name, e.Error())
			}
		})
		st.single = true
		if _, err := st.start(index, columns); err != nil {
			cancel()
			if isBusy(err) || isTimeout(err) {
				return nil, refusal(err)
			}
			refused = append(refused, shape.name+": "+err.Error())
			lastRefusal = err
			continue
		}
		// A vanished row is only "done" once the switch has read the whole file.
		done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, RowGoneMeansDone: true, Ceiling: timeout, Poll: 2 * time.Second, Trap: trap})
		cancel()
		endRow(r, classicTable, index)
		served := c.TFTP.WasServed(fileName)
		state := "unknown"
		if done.State != nil {
			state = *done.State
		}
		if done.Failed {
			s := "a failure"
			if done.State != nil {
				s = *done.State
			}
			msg := "The switch reported " + s + " copying the file"
			if !served {
				return nil, errors.New(msg + ". It never read the file. " + c.reachHint(r, localIP, port))
			}
			return nil, errors.New(msg + ".")
		}
		if !done.Finished {
			return nil, fmt.Errorf("The copy did not finish in %d s (last state: %s).", int(timeout.Seconds()+0.5), state)
		}
		if !served {
			return nil, errors.New("The switch reported the copy finished but never read the file from this machine.")
		}
		log.Printf("[maint] File copied to the switch: %s %s (%s, via %s)", c.Host, p.Dest, shape.name, done.Via)
		var stateOut any
		if done.State != nil {
			stateOut = *done.State
		}
		return reads.M{"finished": true, "shape": shape.name, "state": stateOut, "served": served, "via": done.Via}, nil
	}
	msg := "The switch refused the copy request. " + strings.TrimRight(strings.Join(refused, "; "), ".") + "."
	if isAccessRefusal(lastRefusal) {
		msg += " This usually means the SNMP credentials are read-only."
	}
	return nil, errors.New(msg)
}

// normLines is configChanges' norm: line ends and trailing spaces gone,
// blank and "!" lines dropped.
func normLines(t string, dropBlank bool) []string {
	t = strings.ReplaceAll(strings.ReplaceAll(t, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimRightFunc(l, unicode.IsSpace)
		if dropBlank {
			tl := strings.TrimSpace(l)
			if tl == "" || tl == "!" {
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

// SameConfig is sameConfig: equal but for line ends and trailing blanks.
func SameConfig(a, b string) bool {
	n := func(t string) string { return strings.TrimRight(strings.Join(normLines(t, false), "\n"), "\n") }
	return n(a) == n(b)
}

// ConfigChanges is configChanges: the lines of sent that did not arrive
// (dropped) and the lines that came instead (added), ignoring "!" lines.
func ConfigChanges(sent, got string) (dropped, added []string) {
	a, b := normLines(sent, true), normLines(got, true)
	n, m := len(a), len(b)
	L := make([][]int32, n+1)
	for i := range L {
		L[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				L[i][j] = L[i+1][j+1] + 1
			} else if L[i+1][j] > L[i][j+1] {
				L[i][j] = L[i+1][j]
			} else {
				L[i][j] = L[i][j+1]
			}
		}
	}
	dropped, added = []string{}, []string{}
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && a[i] == b[j] {
			i++
			j++
		} else if j < m && (i >= n || L[i][j+1] >= L[i+1][j]) {
			added = append(added, strings.TrimSpace(b[j]))
			j++
		} else {
			dropped = append(dropped, strings.TrimSpace(a[i]))
			i++
		}
	}
	return dropped, added
}

var bannerRe = regexp.MustCompile(`^banner\s+(\S+)\s+(\S)(.*)$`)

// WithoutBanners is withoutBanners: the configuration without its login
// banners, which the switch refuses in a file copied in, and their types.
func WithoutBanners(text string) (string, []string) {
	lines := strings.Split(text, "\n")
	out := []string{}
	banners := []string{}
	for i := 0; i < len(lines); i++ {
		m := bannerRe.FindStringSubmatch(strings.TrimSuffix(lines[i], "\r"))
		if m == nil {
			out = append(out, lines[i])
			continue
		}
		banners = append(banners, m[1])
		if strings.Contains(m[3], m[2]) {
			continue // on one line
		}
		for i+1 < len(lines) && !strings.Contains(lines[i+1], m[2]) {
			i++
		}
		i++ // the closing line
	}
	return strings.Join(out, "\n"), banners
}

// RestoreStartup is restoreStartup: text, without its banners, copied into
// startup over TFTP, then startup read back and compared. A text stored
// without its passwords and keys takes the switch's present ones along
// (CarrySecrets); when they don't arrive, startup is put back.
func (c *Copier) RestoreStartup(text string, settle time.Duration) (reads.M, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("That version is empty.")
	}
	if len(text) > 4*1024*1024 {
		return nil, errors.New("That version is too large to be a switch configuration.")
	}
	sent, banners := WithoutBanners(text)
	whole, secrets, err := c.withSecrets(sent)
	if err != nil {
		return nil, err
	}
	if secrets != nil {
		whole = strings.ReplaceAll(whole, "\n", "\r\n")
	}
	pushed, err := c.PushFile(Push{Dest: "startup", Buffer: []byte(whole)})
	if err != nil {
		return nil, err
	}
	// Reading startup straight after a copy into it can stall (SWITCH-NOTES):
	// give it a moment, and try a second time.
	if settle < 0 {
		settle = 3 * time.Second
	}
	time.Sleep(settle)
	back, err := c.FetchConfig("startup", 45*time.Second)
	if err != nil {
		if settle == 3*time.Second {
			time.Sleep(5 * time.Second)
		} else {
			time.Sleep(settle)
		}
		if back, err = c.FetchConfig("startup", 0); err != nil {
			return nil, err
		}
	}
	if len(secrets) > 0 {
		now, err := c.FetchWithSecrets("startup")
		if n := missing(secrets, now); err != nil || n > 0 {
			why := "The switch left out some of its passwords and keys."
			if err != nil {
				why = "Startup could not be read back with its passwords and keys: " + err.Error()
			}
			if _, err := c.CopyConfig("running", "startup", 0, 0); err != nil {
				return nil, errors.New(why + " Do not restart the switch: saving the running configuration in its place failed: " + err.Error())
			}
			return nil, errors.New(why + " So the restore was undone: the running configuration is saved to startup.")
		}
	}
	res := reads.M{"restored": true, "shape": pushed["shape"], "lines": back["lines"], "bannersLeftOut": banners,
		"secretsKept": len(secrets) > 0, "secretsDiffer": 0}
	got := back["text"].(string)
	if strings.Contains(sent, ssdEncrypted) {
		// It brought its own: compared with them, and any that differ counted,
		// not shown.
		if got, err = c.FetchWithSecrets("startup"); err != nil {
			return nil, errors.New("Startup was replaced but could not be read back with its passwords and keys, so check it before you restart the switch. " + err.Error())
		}
	}
	dropped, added := ConfigChanges(sent, got)
	for _, l := range LostLines(dropped, added) {
		if !MaySay(l) {
			res["secretsDiffer"] = res["secretsDiffer"].(int) + 1
		}
	}
	dropped, added = showable(dropped), showable(added)
	res["dropped"], res["added"] = dropped, added
	res["same"] = len(dropped) == 0 && len(added) == 0 && res["secretsDiffer"] == 0
	return res, nil
}

const filePcap = 15

var flashPrefix = regexp.MustCompile(`(?i)^flash:(//)?`)
var extRe = regexp.MustCompile(`\.[A-Za-z0-9]{1,8}$`)
var pcapName = regexp.MustCompile(`(?i)\.pcap(ng)?$`)

// FetchFlashFile is fetchFlashFile: a named file on flash (a .pcap export,
// the crash report fatal_txt, anything the Flash files list shows) copied
// to this app's TFTP receiver, as the CLI "copy flash://<name> tftp://..."
// does: both ends plain files (type other). A name ending .pcap or .pcapng
// must start with a capture's magic number. Returns the bytes and
// { bytes, via: { tftpServer, tftpPort, destName }, state }.
func (c *Copier) FetchFlashFile(flashFileName string, unit int, timeout time.Duration) ([]byte, reads.M, error) {
	if flashFileName == "" {
		return nil, nil, errors.New("flashFileName is required.")
	}
	port, err := c.TFTP.Start(c.TftpPort)
	if err != nil {
		shown := c.TftpPort
		if shown <= 0 {
			shown = 69
		}
		return nil, nil, fmt.Errorf("Could not start the built-in TFTP receiver on UDP %d: %s", shown, err.Error())
	}
	localIP, err := LocalAddressFor(c.Host)
	if err != nil {
		return nil, nil, err
	}
	// The name made unguessable: the receiver takes a file only under a name
	// it is waiting for.
	bareName := flashPrefix.ReplaceAllString(flashFileName, "")
	bare := unsafeName.ReplaceAllString(bareName, "_")
	if bare == "" {
		bare = "file"
	}
	isCapture := pcapName.MatchString(bare)
	ext := extRe.FindString(bare)
	destName := bare[:len(bare)-len(ext)] + "-" + randHex(6) + ext
	index := randIndex()
	release, err := claim(c.Host)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	log.Printf("[opc] Requesting a flash file over TFTP: %s %s as %s (%s:%d, row %d)", c.Host, flashFileName, destName, localIP, port, index)

	r, err := c.Open()
	if err != nil {
		return nil, nil, err
	}
	defer closeR(r)
	if unit <= 0 {
		unit = 1
	}
	// The local source needs its unit; the bare name (the copy row's source
	// location already says local); type other, or the switch looks for a
	// capture point by that name.
	columns := []snmpx.SetVB{
		ii(oid(colSourceLocation, index), locLocal),
		ii(oid(colSourceUnit, index), unit),
		oct(oid(colSourceFileName, index), bareName),
		ii(oid(colSourceFileType, index), FileOther),
		ii(oid(colDestLocation, index), locTFTP),
		ip(oid(colDestIP, index), localIP),
		oct(oid(colDestFileName, index), destName),
		ii(oid(colDestFileType, index), FileOther),
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	file := c.TFTP.ExpectAsync(destName, timeout)
	trap, cancel := c.trapWait()
	defer cancel()
	if _, err := c.starter(r, trap, nil).start(index, columns); err != nil {
		c.TFTP.Forget(destName)
		if isBusy(err) {
			return nil, nil, refusal(err)
		}
		return nil, nil, errors.New("The switch refused to create the copy request for " + bare + ". Last error: " + err.Error())
	}
	deadline := time.Now().Add(timeout)
	var last *string
	var outcome *tftp.Got
	for outcome == nil && time.Now().Before(deadline) {
		time.Sleep(1500 * time.Millisecond)
		st := -1
		if v, err := getValue(r, oid(colOperationState, index)); err == nil {
			st = int(reads.Number(v))
			s := stateName(st)
			last = &s
		} else if last == nil {
			s := "row no longer present"
			last = &s
		}
		if st == 3 || st == 4 {
			endRow(r, classicTable, index)
			c.TFTP.Forget(destName)
			return nil, nil, fmt.Errorf("The switch reported %s copying %s. Check the file exists on flash and that the switch can reach %s:%d.", stateName(st), bare, localIP, port)
		}
		select {
		case g := <-file:
			outcome = &g
		default:
		}
	}
	if outcome == nil {
		g := <-file
		outcome = &g
	}
	endRow(r, classicTable, index)
	if outcome.Err != nil {
		ls := "unknown"
		if last != nil {
			ls = *last
		}
		return nil, nil, fmt.Errorf("%s. Last copy state: %s. %s", outcome.Err.Error(), ls, c.reachHint(r, localIP, port))
	}
	c.TFTP.Forget(destName)
	buf := outcome.Buf
	head := hex.EncodeToString(buf[:min(4, len(buf))])
	magic := map[string]bool{"d4c3b2a1": true, "a1b2c3d4": true, "4d3cb2a1": true, "a1b23c4d": true, "0a0d0d0a": true}
	if isCapture && (len(buf) < 24 || !magic[head]) {
		return nil, nil, fmt.Errorf("The downloaded capture is not a valid pcap (header %s, %d bytes) - the transfer was incomplete. Please try the export again.", head, len(buf))
	}
	log.Printf("[opc] flash file received: %s %s (%d bytes)", c.Host, bare, len(buf))
	var state any
	if last != nil {
		state = *last
	}
	return buf, reads.M{"bytes": len(buf), "via": reads.M{"tftpServer": localIP, "tftpPort": port, "destName": destName}, "state": state}, nil
}

// CopyCaptureToFlash is copyCaptureToFlash: a stopped capture copied to a
// .pcap on flash through rlCopyTable (source a pcap(15) file), the path that
// does not crash the switch. Always answers { ok, steps, flashFileName, ... }.
func (c *Copier) CopyCaptureToFlash(captureName, flashFileName string, unit int, timeout time.Duration) reads.M {
	flashName := flashFileName
	if flashName == "" {
		flashName = unsafeName.ReplaceAllString("cap_"+captureName+"_"+base36Now()+".pcap", "_")
	}
	steps := []string{}
	index := randIndex()
	release, err := claim(c.Host)
	if err != nil {
		return reads.M{"ok": false, "steps": steps, "flashFileName": flashName, "error": err.Error()}
	}
	defer release()
	r, err := c.Open()
	if err != nil {
		return reads.M{"ok": false, "steps": steps, "flashFileName": flashName, "error": err.Error()}
	}
	defer closeR(r)
	if unit <= 0 {
		unit = 1
	}
	columns := []snmpx.SetVB{
		ii(oid(colSourceLocation, index), locLocal),
		ii(oid(colSourceUnit, index), unit),
		ii(oid(colSourceFileType, index), filePcap),
		oct(oid(colSourceFileName, index), captureName),
		ii(oid(colDestLocation, index), locLocal),
		ii(oid(colDestUnit, index), unit),
		ii(oid(colDestFileType, index), FileOther),
		oct(oid(colDestFileName, index), flashName),
	}
	log.Printf("[opc] copy-capture-to-flash via rlCopyTable: %s %s -> %s (row %d)", c.Host, captureName, flashName, index)
	trap, cancel := c.trapWait()
	st := c.starter(r, trap, nil)
	st.single = true
	if _, err := st.start(index, columns); err != nil {
		cancel()
		steps = append(steps, "createAndGo copy row: "+err.Error())
		return reads.M{"ok": false, "steps": steps, "flashFileName": flashName, "error": err.Error()}
	}
	steps = append(steps, "createAndGo copy row (pcap source -> flash): ok")
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	// .253 (4.1.9.92, 16 Dec 2026) removes the copy row when the capture
	// is on flash, and may do so before the first poll: then the file on
	// flash says it finished.
	onFlash := func() *bool {
		yes := true
		if v := r.GetOne(oid(colOperationState, index)); v != nil {
			if int(reads.Number(v.Value)) == 5 { // finished
				return &yes
			}
			return nil
		}
		// The file list, not a GET of the file's row: the name the switch
		// keeps may not be the one asked for byte for byte.
		if onFlashNamed(r, flashName) {
			return &yes
		}
		return nil
	}
	done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, Ceiling: timeout, Poll: 2 * time.Second, Trap: trap, Saved: onFlash})
	cancel()
	via := "completion via: " + done.Via
	var state any
	if done.State != nil {
		via += " (last state: " + *done.State + ")"
		state = *done.State
	}
	steps = append(steps, via)
	endRow(r, classicTable, index)
	out := reads.M{"ok": done.Finished, "finished": done.Finished, "failed": done.Failed, "steps": steps, "flashFileName": flashName, "state": state}
	if done.Failed {
		s := "failed"
		if done.State != nil {
			s = *done.State
		}
		out["error"] = "copy to flash " + s
	} else if !done.Finished {
		out["error"] = "copy to flash did not finish in time"
	}
	return out
}
