// Package cfgcopy is the rlCopyTable half of config-fetch.js and
// switch-maint.js: the switch copies a configuration to this app's TFTP
// receiver (FetchConfig), one configuration over another on the switch
// (CopyConfig, "sync"), and a file from this app into startup or the
// inactive image slot (PushFile, RestoreStartup).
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
}

// trapWait is the copy-finished trap's channel (nil: never) and its cancel.
func (c *Copier) trapWait() (<-chan struct{}, func()) {
	if c.CopyFinished == nil {
		return nil, func() {}
	}
	return c.CopyFinished()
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

func destroyRow(r *reads.R, index int) {
	_ = r.SetVarbinds(ii(oid(colRowStatus, index), reads.RowDestroy))
}

// Done is awaitCopyCompletion's answer.
type Done struct {
	Finished, Failed bool
	Via              string
	State            *string
}

// AwaitOpts are awaitCopyCompletion's options. Trap is the completion trap,
// closed when it arrives; the state column and the predicate are polled
// beside it, and whichever answers first decides.
type AwaitOpts struct {
	R                *reads.R
	Index            int
	DonePredicate    func() bool
	RowGoneMeansDone bool
	Ceiling, Poll    time.Duration
	Trap             <-chan struct{}
}

// AwaitCopyCompletion is awaitCopyCompletion: polls the caller's predicate
// (authoritative) and rlCopyOperationState as a backstop, finished(5)
// completing and failed(3)/timedout(4) failing. A read error means the row
// is gone, which is done only with RowGoneMeansDone and once the row was
// seen.
func AwaitCopyCompletion(o AwaitOpts) Done {
	if o.Ceiling <= 0 {
		o.Ceiling = 600 * time.Second
	}
	if o.Poll <= 0 {
		o.Poll = 1500 * time.Millisecond
	}
	var last *string
	set := func(s string) { last = &s }
	deadline := time.Now().Add(o.Ceiling)
	for time.Now().Before(deadline) {
		select {
		case <-time.After(o.Poll):
		case <-o.Trap:
			return Done{Finished: true, Via: "trap", State: last}
		}
		if o.DonePredicate != nil && o.DonePredicate() {
			return Done{Finished: true, Via: "predicate", State: last}
		}
		if o.R != nil {
			v, err := getValue(o.R, oid(colOperationState, o.Index))
			if err != nil {
				if o.RowGoneMeansDone && last != nil {
					set("row removed on completion")
					return Done{Finished: true, Via: "rowGone", State: last}
				}
				continue
			}
			st := int(reads.Number(v))
			set(stateName(st))
			if st == 5 {
				return Done{Finished: true, Via: "state", State: last}
			}
			if st == 3 || st == 4 {
				return Done{Failed: true, Via: "state", State: last}
			}
		}
	}
	return Done{Via: "ceiling", State: last}
}

// createRow tries the row-creation forms in turn: one PDU with createAndGo,
// createAndGo then the columns, createAndWait then the columns then active.
// The form that took, or the last refusal.
func createRow(r *reads.R, index int, columns []snmpx.SetVB, logf func(form string, err error)) (string, error) {
	rs := func(v int) snmpx.SetVB { return ii(oid(colRowStatus, index), v) }
	forms := []struct {
		name string
		run  func() error
	}{
		{"single-PDU createAndGo", func() error {
			return r.SetVarbinds(append(append([]snmpx.SetVB{}, columns...), rs(reads.RowCreateAndGo))...)
		}},
		{"createAndGo then populate", func() error {
			if err := r.SetVarbinds(rs(reads.RowCreateAndGo)); err != nil {
				return err
			}
			return r.SetVarbinds(columns...)
		}},
		{"createAndWait then activate", func() error {
			if err := r.SetVarbinds(rs(reads.RowCreateAndWait)); err != nil {
				return err
			}
			if err := r.SetVarbinds(columns...); err != nil {
				return err
			}
			return r.SetVarbinds(rs(reads.RowActive))
		}},
	}
	var last error
	for _, f := range forms {
		err := f.run()
		logf(f.name, err)
		if err == nil {
			return f.name, nil
		}
		last = err
	}
	return "", last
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
	log.Printf("[config] Requesting configuration over TFTP: %s %s %s %s:%d (row %d)", c.Host, kind, fileName, localIP, port, index)

	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer closeR(r)
	cleanup := func() { destroyRow(r, index) }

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

	if _, err := createRow(r, index, columns, func(form string, e error) {
		if e == nil {
			log.Printf("[config] Copy row created: %s %s", c.Host, form)
		} else {
			log.Printf("[config] Row creation attempt refused: %s %s %s", c.Host, form, e.Error())
		}
	}); err != nil {
		c.TFTP.Forget(fileName)
		why := strings.TrimRight(err.Error(), ".")
		return nil, errors.New("The switch refused to create a copy request (" + why + "). This usually means the SNMP credentials are read-only.")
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
		g := <-file
		outcome = &g
	}
	cleanup()
	if outcome.Err != nil {
		ls := "unknown"
		if last != nil {
			ls = *last
		}
		return nil, fmt.Errorf("%s. Last reported copy state: %s. The switch must be able to reach this machine on UDP %d.", outcome.Err.Error(), ls, port)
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
		timeout = 15 * time.Second
	}
	// Some firmware performs a local copy only with the unit numbers set.
	shapes := []struct {
		name  string
		units bool
	}{{"with unit numbers", true}, {"without unit numbers", false}}
	var attempted []string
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
		form, err := createRow(r, index, columns, func(form string, e error) {
			if e == nil {
				log.Printf("[config] Copy row created: %s %s %s", c.Host, form, shape.name)
			} else {
				log.Printf("[config] Row creation attempt refused: %s %s %s %s", c.Host, shape.name, form, e.Error())
			}
		})
		if err != nil {
			attempted = append(attempted, shape.name+": the switch refused every row-creation form")
			continue
		}
		var pred func() bool
		if saving {
			pred = func() bool { s := readSaved(); return s != nil && *s }
		}
		trap, cancel := c.trapWait()
		done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, DonePredicate: pred, RowGoneMeansDone: !saving, Ceiling: timeout, Poll: time.Second, Trap: trap})
		cancel()
		destroyRow(r, index)
		var state any
		if done.State != nil {
			state = *done.State
		}
		if done.Finished {
			log.Printf("[config] Configuration copied: %s %s -> %s (%s, via %s)", c.Host, from, to, shape.name, done.Via)
			return reads.M{"from": from, "to": to, "state": state, "shape": shape.name, "method": form}, nil
		}
		if done.Failed {
			s := "a failure"
			if done.State != nil {
				s = *done.State
			}
			attempted = append(attempted, shape.name+": the switch reported "+s)
		} else {
			s := shape.name + ": the row was accepted but the configuration was still unsaved afterwards"
			if done.State != nil {
				s += " (last state: " + *done.State + ")"
			}
			attempted = append(attempted, s)
		}
	}
	lines := make([]string, len(attempted))
	for i, a := range attempted {
		lines[i] = "  • " + a
	}
	return nil, errors.New("The switch accepted the copy request but the configuration was not saved. What was tried:\n" +
		strings.Join(lines, "\n") + "\nSome firmware does not perform this copy over SNMP. From the CLI it is \"copy running-config startup-config\", or \"write memory\".")
}

// Push is what PushFile sends: to "startup", "image", or "running" (the
// lines merged into the running configuration, as the lab tests clean up).
type Push struct {
	Dest     string
	Buffer   []byte
	FileName string // an image keeps its uploaded name; a configuration never does
	Timeout  time.Duration
	Unit     int
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)
var leadDots = regexp.MustCompile(`^[._]+`)

// PushFile is pushFile: the switch copies Buffer from this app's TFTP
// server into startup or its inactive image slot. Returns { finished,
// shape, state, served, via }.
func (c *Copier) PushFile(p Push) (reads.M, error) {
	destType := 0
	switch p.Dest {
	case "startup":
		destType = FileStartupConfig
	case "running":
		destType = FileRunningConfig
	case "image":
		destType = FileImage
	default:
		return nil, errors.New("dest must be startup, running or image.")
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
	given := ""
	if p.Dest == "image" && p.FileName != "" {
		given = leadDots.ReplaceAllString(unsafeName.ReplaceAllString(p.FileName, "_"), "")
		if len(given) > 120 {
			given = given[:120]
		}
	}
	fileName := given
	if fileName == "" {
		if p.Dest != "image" {
			fileName = "restore-" + base36Now() + "-" + randHex(6) + ".cfg"
		} else {
			fileName = "image-" + base36Now() + "-" + randHex(6) + ".bin"
		}
	}
	timeout := p.Timeout
	if timeout <= 0 {
		if p.Dest == "image" {
			timeout = 20 * time.Minute
		} else {
			timeout = 120 * time.Second
		}
	}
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
			ii(oid(colRowStatus, index), reads.RowCreateAndGo),
		}
		log.Printf("[maint] Copying a file to the switch over TFTP: %s %s (%s, %d bytes, %s:%d, row %d)", c.Host, p.Dest, shape.name, len(p.Buffer), localIP, port, index)
		if err := r.SetVarbinds(columns...); err != nil {
			refused = append(refused, shape.name+": "+err.Error())
			log.Printf("[maint] Copy row refused: %s %s %s", c.Host, shape.name, err.Error())
			continue
		}
		// A vanished row is only "done" once the switch has read the whole file.
		trap, cancel := c.trapWait()
		done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, RowGoneMeansDone: true, Ceiling: timeout, Poll: 2 * time.Second, Trap: trap})
		cancel()
		destroyRow(r, index)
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
				msg += ". It never read the file: it must reach this machine on UDP " + strconv.Itoa(port)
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
		var st any
		if done.State != nil {
			st = *done.State
		}
		return reads.M{"finished": true, "shape": shape.name, "state": st, "served": served, "via": done.Via}, nil
	}
	return nil, errors.New("The switch refused the copy request. " + strings.TrimRight(strings.Join(refused, "; "), ".") +
		". This usually means the SNMP credentials are read-only.")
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
// startup over TFTP, then startup read back and compared.
func (c *Copier) RestoreStartup(text string, settle time.Duration) (reads.M, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("That version is empty.")
	}
	if len(text) > 4*1024*1024 {
		return nil, errors.New("That version is too large to be a switch configuration.")
	}
	sent, banners := WithoutBanners(text)
	pushed, err := c.PushFile(Push{Dest: "startup", Buffer: []byte(sent)})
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
	dropped, added := ConfigChanges(sent, back["text"].(string))
	return reads.M{"restored": true, "shape": pushed["shape"], "lines": back["lines"], "dropped": dropped, "added": added,
		"same": len(dropped) == 0 && len(added) == 0, "bannersLeftOut": banners}, nil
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
	if _, err := createRow(r, index, columns, func(string, error) {}); err != nil {
		c.TFTP.Forget(destName)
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
			destroyRow(r, index)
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
	destroyRow(r, index)
	if outcome.Err != nil {
		ls := "unknown"
		if last != nil {
			ls = *last
		}
		return nil, nil, fmt.Errorf("%s. Last copy state: %s. The switch must be able to reach this machine on UDP %d.", outcome.Err.Error(), ls, port)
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
		ii(oid(colRowStatus, index), reads.RowCreateAndGo),
	}
	log.Printf("[opc] copy-capture-to-flash via rlCopyTable: %s %s -> %s (row %d)", c.Host, captureName, flashName, index)
	if err := r.SetVarbinds(columns...); err != nil {
		steps = append(steps, "createAndGo copy row: "+err.Error())
		return reads.M{"ok": false, "steps": steps, "flashFileName": flashName, "error": err.Error()}
	}
	steps = append(steps, "createAndGo copy row (pcap source -> flash): ok")
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	trap, cancel := c.trapWait()
	done := AwaitCopyCompletion(AwaitOpts{R: r, Index: index, Ceiling: timeout, Poll: 2 * time.Second, Trap: trap})
	cancel()
	via := "completion via: " + done.Via
	var state any
	if done.State != nil {
		via += " (last state: " + *done.State + ")"
		state = *done.State
	}
	steps = append(steps, via)
	destroyRow(r, index)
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
