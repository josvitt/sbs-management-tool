package cfgcopy

import (
	"crypto/md5"
	"errors"
	"fmt"
	"log"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
)

// The copies of the switch's Firmware Operations and File Operations pages:
// its files to or from this computer, a TFTP or SCP server, a USB drive or
// its own flash. What each page offers, and how each file and place is
// written in a copy row, is the data below, which the page reads too. It
// follows the switch's own page (firmware_file_operations_functions.js and
// its template, read off .253 by the lab test file-pages-gui).

// Choice is one choice of a page, by the switch's name for it.
type Choice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// FileKinds are File Operations' files, in the switch's order.
var FileKinds = []Choice{
	{"running", "Running Configuration"},
	{"startup", "Startup Configuration"},
	{"mirror", "Mirror Configuration"},
	{"logging", "Logging File"},
	{"language", "Language File"},
	{"dashboard", "Dashboard Info File"},
}

// fileTypes are the files' RlCopyFileType.
var fileTypes = map[string]int{
	"running": FileRunningConfig, "startup": FileStartupConfig, "mirror": FileMirrorConfig,
	"logging": FileLogging, "language": FileLanguage, "dashboard": FileDashboard, "image": FileImage,
}

// runningImage is the image the switch runs, as its own page names it for
// Backup Firmware.
const runningImage = "system/images/active-image"

// CopyMethods are the switch's Copy Methods in its order. "app" stands
// where the switch has HTTP/HTTPS, which is a browser's upload to or
// download from the switch's own web server and no copy row: here the file
// is the same, of the computer the browser runs on, moved by this app's
// TFTP server.
var CopyMethods = []Choice{
	{"app", "This computer"},
	{"usb", "USB"},
	{"flash", "Internal Flash"},
	{"tftp", "TFTP"},
	{"scp", "SCP (File transfer via SSH)"},
}

// CopyOperation is one Operation Type: the files it takes and the copy
// methods of each, or for Duplicate what each can be copied to.
type CopyOperation struct {
	Choice
	Files map[string][]string `json:"files,omitempty"`
}

var (
	allMethods      = []string{"app", "usb", "flash", "tftp", "scp"}
	firmwareMethods = []string{"app", "usb", "tftp", "scp"}
)

// FileOperations are File Operations' Operation Types. The switch takes the
// Dashboard info file only onto USB.
var FileOperations = []CopyOperation{
	{Choice{"update", "Update File"}, map[string][]string{"running": allMethods, "startup": allMethods, "language": allMethods}},
	{Choice{"backup", "Backup File"}, map[string][]string{"running": allMethods, "startup": allMethods, "mirror": allMethods, "logging": allMethods, "dashboard": {"usb"}}},
	{Choice{"duplicate", "Duplicate"}, map[string][]string{"running": {"startup"}, "startup": {"running"}, "mirror": {"running", "startup"}}},
}

// FirmwareOperations are Firmware Operations' Operation Types; Swap Image
// is /api/maint/next-boot, not a copy.
var FirmwareOperations = []CopyOperation{
	{Choice{"update", "Update Firmware"}, map[string][]string{"image": firmwareMethods}},
	{Choice{"backup", "Backup Firmware"}, map[string][]string{"image": firmwareMethods}},
	{Choice{"swap", "Swap Image"}, nil},
}

// SensitiveChoice is one way a backup writes passwords and keys, and the
// copy methods it goes with.
type SensitiveChoice struct {
	Choice
	Methods []string `json:"methods"`
}

// Sensitive are the ways a backup writes a configuration's passwords and
// keys, in the switch's order; it starts at the first. Plaintext over TFTP,
// which is also how a file comes to this computer, the switch refuses:
// "Copy not permitted according to security directive for "insecure"
// channel" (.253, 4.1.9.94, 23 Dec 2026). To flash and SCP its SSD rules
// decide: with the default ones it is refused over SNMPv2c too.
var Sensitive = []SensitiveChoice{
	{Choice{"exclude", "Exclude"}, allMethods},
	{Choice{"encrypted", "Encrypt"}, allMethods},
	{Choice{"plaintext", "Plaintext"}, []string{"usb", "flash", "scp"}},
}

// sensitiveAccess is rlCopyOptionsRequestedSsdAccess for each, and
// sensitiveWord what the file's own "file SSD indicator" line then says.
var (
	sensitiveAccess = map[string]int{"exclude": 1, "encrypted": 2, "plaintext": 3}
	sensitiveWord   = map[string]string{"exclude": "excluded", "encrypted": "encrypted", "plaintext": "plaintext"}
)

// HasSensitive says a backup of the file offers the choice: the switch does
// for running and startup alone.
func HasSensitive(file string) bool { return file == "running" || file == "startup" }

// CopyRequest is one copy as a page asks for it.
type CopyRequest struct {
	Op     string // update, backup or duplicate
	File   string // the switch's file: a key of fileTypes
	Method string // app, usb, flash, tftp or scp; none for duplicate
	To     string // duplicate: running or startup
	// Name is the file's name on the server, the USB drive or flash.
	Name string
	// The TFTP or SCP server (reads.HostFrom).
	HostKind int
	HostAddr []byte
	// User and Password sign in to the SCP server; OwnLogin uses the
	// switch's own SSH client credentials instead.
	User, Password string
	OwnLogin       bool
	Sensitive      string
	// Buffer is the file an update from this computer sends, FileName its name.
	Buffer   []byte
	FileName string
	Unit     int
}

// CopyResult is what a copy did.
type CopyResult struct {
	File []byte  // what a backup to this computer brought
	Info reads.M // for the page: what the switch did not take as sent
}

func has(list []string, k string) bool {
	for _, x := range list {
		if x == k {
			return true
		}
	}
	return false
}

// The switch's own limits: a whole path with its usb:// or tftp:// and
// server, and which signs a name and a path may not hold.
var (
	maxPath = map[string]int{"usb": 153, "flash": 151, "tftp": 152, "scp": 153}
	badLeaf = regexp.MustCompile(`[\\:*?"<>|()]`)
	badPath = regexp.MustCompile(`[\\*?"<>|]|[^ -~]`)
)

func (q CopyRequest) checkName() error {
	n := q.Name
	leaf := n[strings.LastIndex(n, "/")+1:]
	most := 160
	if q.Method == "tftp" {
		most = 62
	}
	local := q.Method == "usb" || q.Method == "flash"
	whole := len(n)
	if q.Method == "tftp" || q.Method == "scp" {
		whole += len(net.IP(q.HostAddr).String()) + 1
	}
	switch {
	case leaf == "" || strings.TrimSpace(n) != n:
		return errors.New("A file name is required.")
	case badPath.MatchString(n) || badLeaf.MatchString(leaf) || local && strings.Contains(n, ":"):
		return errors.New(`The file name must be without \ : * ? " < > | ( ) and accented letters.`)
	case len(leaf) > most:
		return fmt.Errorf("The file name must be at most %d characters.", most)
	case whole > maxPath[q.Method]:
		return fmt.Errorf("The file name with its path must be at most %d characters.", maxPath[q.Method])
	}
	if local {
		// The way to a file is written out, so what it leads into is known.
		for _, dir := range strings.Split(n, "/") {
			if dir == "." || dir == ".." {
				return errors.New("The file name must be without . and .. folders.")
			}
		}
	}
	// Nothing is written into the folder the switch keeps its images in.
	if low := strings.ToLower(strings.TrimLeft(n, "/")); q.Method == "flash" && q.Op == "backup" && (low == "system" || strings.HasPrefix(low, "system/")) {
		return errors.New("The file name must be outside the switch's own system folder.")
	}
	return nil
}

// Check refuses a request no page offers, before anything goes to the switch.
func (q CopyRequest) Check() error {
	ops := FileOperations
	if q.File == "image" {
		ops = FirmwareOperations
	}
	var ways []string
	for _, o := range ops {
		if o.Key == q.Op {
			ways = o.Files[q.File]
		}
	}
	switch {
	case ways == nil:
		return errors.New("The operation and file must be ones the switch has.")
	case q.Op == "duplicate":
		if !has(ways, q.To) {
			return errors.New("The destination must be one the switch copies this file to.")
		}
		return nil
	case !has(ways, q.Method):
		return errors.New("The copy method must be one the switch has for this file.")
	}
	if q.Op == "backup" && HasSensitive(q.File) {
		if sensitiveAccess[q.Sensitive] == 0 {
			return errors.New("Sensitive data must be excluded, encrypted or plaintext.")
		}
		for _, x := range Sensitive {
			if x.Key == q.Sensitive && !has(x.Methods, q.Method) {
				return errors.New("Sensitive data must be excluded or encrypted: the switch sends no plaintext passwords over TFTP.")
			}
		}
	}
	if q.Method == "app" {
		if q.Op == "update" && len(q.Buffer) == 0 {
			return errors.New("A file is required.")
		}
		return nil
	}
	if (q.Method == "tftp" || q.Method == "scp") && len(q.HostAddr) == 0 {
		return errors.New("The server's address is required.")
	}
	if q.Method == "scp" && !q.OwnLogin {
		if q.User == "" || q.Password == "" {
			return errors.New("The user name and password of the SCP server are required.")
		}
		if strings.Contains(q.User, ":") {
			return errors.New("The user name must be without a colon.")
		}
	}
	return q.checkName()
}

// scpInfo is the SCP server's sign-in as rlCopyInetSpecificCopyInfo holds
// it. The switch's own page sends user:password, which over SNMP is refused
// with "character '@' is expected after password"; with the @ and nothing
// after it the switch signs in (.253, 4.1.9.94, 23 Dec 2026).
func scpInfo(user, password string) string { return user + ":" + password + "@" }

// ---- the row ----

// rowTable is a copy table's columns: rlCopyTable, or rlCopyInetTable,
// which has the same with address types and the SCP sign-in. The history
// columns are its history row's state, error text and RowStatus.
type rowTable struct {
	entry                             string
	src, dst                          [6]int // location, address type, address, unit, file, type
	state, rowStatus, history, info   int
	histEntry                         string
	histState, histError, histRowStat int
}

var (
	classicTable = rowTable{entry: copyEntry,
		src:   [6]int{colSourceLocation, 0, colSourceIP, colSourceUnit, colSourceFileName, colSourceFileType},
		dst:   [6]int{colDestLocation, 0, colDestIP, colDestUnit, colDestFileName, colDestFileType},
		state: colOperationState, rowStatus: colRowStatus, history: 18,
		histEntry: "1.3.6.1.4.1.9.6.1.101.87.4.1", histState: 14, histError: 18, histRowStat: 17}
	inetTable = rowTable{entry: "1.3.6.1.4.1.9.6.1.101.87.8.1",
		src: [6]int{3, 4, 5, 6, 7, 8}, dst: [6]int{9, 10, 11, 12, 13, 14},
		state: 16, rowStatus: 19, history: 20, info: 23,
		histEntry: "1.3.6.1.4.1.9.6.1.101.87.9.1", histState: 16, histError: 20, histRowStat: 19}
)

const (
	locSCP           = 5
	freeHistoryIndex = "1.3.6.1.4.1.9.6.1.101.87.3.0"
	optionsSSD       = "1.3.6.1.4.1.9.6.1.101.87.12.1.2" // rlCopyOptionsRequestedSsdAccess, by the row's index
)

func (t rowTable) col(col, index int) string { return fmt.Sprintf("%s.%d.%d", t.entry, col, index) }

// hist is a column of the history row.
func (t rowTable) hist(col, index int) string {
	return fmt.Sprintf("%s.%d.%d", t.histEntry, col, index)
}

// status is the row's RowStatus; the zero table is rlCopyTable.
func (t rowTable) status(index int) string {
	if t.entry == "" {
		t = classicTable
	}
	return t.col(t.rowStatus, index)
}

// rowEnd is one side of a copy.
type rowEnd struct {
	loc      int
	hostKind int
	host     []byte
	unit     int // 0 leaves it out
	file     string
	typ      int
}

// columns are the row without its RowStatus.
func (t rowTable) columns(index int, src, dst rowEnd, info string) []snmpx.SetVB {
	var out []snmpx.SetVB
	side := func(c [6]int, e rowEnd) {
		out = append(out, ii(t.col(c[0], index), e.loc))
		if len(e.host) > 0 {
			if c[1] > 0 {
				out = append(out, ii(t.col(c[1], index), e.hostKind), reads.OCT(t.col(c[2], index), e.host))
			} else {
				out = append(out, ip(t.col(c[2], index), net.IP(e.host).String()))
			}
		}
		if e.unit > 0 {
			out = append(out, ii(t.col(c[3], index), e.unit))
		}
		if e.file != "" {
			out = append(out, oct(t.col(c[4], index), e.file))
		}
		out = append(out, ii(t.col(c[5], index), e.typ))
	}
	side(t.src, src)
	side(t.dst, dst)
	if info != "" {
		out = append(out, oct(t.col(t.info, index), info))
	}
	return out
}

type rowSpec struct {
	what     string // for the log
	src, dst rowEnd
	info     string // the SCP sign-in: never logged
	ssd      int    // rlCopyOptionsRequestedSsdAccess, 0 to leave it
	timeout  time.Duration
	// file, when the copy comes to this app: its arrival is the proof.
	file <-chan tftp.Got
}

// table is rlCopyTable unless the copy needs what only the newer one has.
func (p rowSpec) table() rowTable {
	if p.src.loc == locSCP || p.dst.loc == locSCP || p.ssd > 0 || p.src.hostKind > 1 || p.dst.hostKind > 1 {
		return inetTable
	}
	return classicTable
}

// rowPoll is how often a running copy is looked at; rowGrace how long after
// the row is gone its file or its history may still come.
var rowPoll, rowGrace = 1500 * time.Millisecond, 10 * time.Second

// historyWait is the pause before the free history index is asked for again.
var historyWait = 2 * time.Second

// errUnsaid is a copy whose row went with no word of how it ended. Neither
// that nor a copy-finished trap, which names no copy, says it was made.
var errUnsaid = errors.New("The switch did not say how the copy ended.")

// rowOut is what a copy left behind: the file it brought here, and for one
// into a configuration the lines the switch did not take. partly says it
// took the rest: it ends such a copy as copyFailed with "Copy completed
// with errors.", most lines applied (.253, 23 Dec 2026).
type rowOut struct {
	file     []byte
	partly   bool
	notTaken []string
}

func (o rowOut) info() reads.M {
	if !o.partly {
		return nil
	}
	return reads.M{"partly": true, "notTaken": append([]string{}, o.notTaken...)}
}

var errPartly = errors.New("the copy completed with errors")

const (
	copyMessageText  = "1.3.6.1.4.1.9.6.1.101.87.6.1.3" // rlCopyMessagesMessageText, by copy and message
	copyMessagesGone = "1.3.6.1.4.1.9.6.1.101.87.7.0"   // rlCopyMessagesTableRemoveEntries
)

var messageLine = regexp.MustCompile(`Line:\s*(\d+)\s+Command:\s*(.*)`)

// clearCopyMessages empties rlCopyMessagesTable: messages stay in it, and
// under the index of an earlier copy, so a copy's own can only be told from
// the ones before by starting empty. What is left all the same is returned.
func clearCopyMessages(r *reads.R) map[string]bool {
	vbs, err := r.WalkSubtree(copyMessageText, 200)
	if err != nil || len(vbs) == 0 {
		return nil
	}
	done := map[string]bool{}
	for _, vb := range vbs {
		ix, _, _ := strings.Cut(strings.TrimPrefix(vb.OID, copyMessageText+"."), ".")
		if n := int(reads.Number(ix)); n > 0 && !done[ix] {
			done[ix] = true
			_ = r.SetVarbinds(ii(copyMessagesGone, n))
		}
	}
	left := map[string]bool{}
	vbs, _ = r.WalkSubtree(copyMessageText, 200)
	for _, vb := range vbs {
		left[vb.OID+reads.Text(vb.Value)] = true
	}
	return left
}

// copyMessages are the lines a copy into a configuration did not take, as
// "Line 8: ssd config", and leaves the table empty. They are configuration
// text: for the page, never the log.
func (c *Copier) copyMessages(r *reads.R, old map[string]bool) []string {
	vbs, err := r.WalkSubtree(copyMessageText, 200)
	if err != nil {
		return nil
	}
	var out []string
	for _, vb := range vbs {
		text := reads.Text(vb.Value)
		if old[vb.OID+text] {
			continue
		}
		cut := ""
		if len(text) >= 80 {
			cut = "\u2026" // the switch keeps 80 characters
		}
		if m := messageLine.FindStringSubmatch(text); m != nil {
			text = "Line " + m[1] + ": " + m[2]
		}
		out = append(out, strings.TrimSpace(text)+cut)
	}
	if len(vbs) > 0 {
		clearCopyMessages(r)
	}
	return out
}

// historyIndex is a free index for a history row, 0 when the switch gives
// none; a switch that does not answer is asked again.
func historyIndex(r *reads.R) (int, error) {
	for try := 1; ; try++ {
		v, err := getValue(r, freeHistoryIndex)
		if err == nil && reads.Number(v) > 0 {
			return int(reads.Number(v)), nil
		}
		if err != nil && !isTimeout(err) {
			return 0, nil // the switch has no such object
		}
		if try == 3 {
			return 0, err
		}
		time.Sleep(historyWait)
	}
}

// intoConfig says the copy goes into running or startup.
func (p rowSpec) intoConfig() bool {
	return p.dst.loc == locLocal && (p.dst.typ == FileRunningConfig || p.dst.typ == FileStartupConfig)
}

// runRow makes the copy row and waits for its end: the file here, the
// state column, or the row's history, which outlives the row and holds the
// switch's own words for a failure.
func (c *Copier) runRow(p rowSpec) (rowOut, error) {
	release, err := claim(c.Host)
	if err != nil {
		return rowOut{}, err
	}
	defer release()
	r, err := c.Open()
	if err != nil {
		return rowOut{}, err
	}
	defer closeR(r)
	t := p.table()
	trap, cancel := c.trapWait()
	defer cancel()
	var old map[string]bool
	if p.intoConfig() {
		restBeforeInto(c.Host)
		old = clearCopyMessages(r)
	}
	free, err := historyIndex(r)
	if err != nil {
		return rowOut{}, refusal(err)
	}
	// With a history row, or without when the switch gives no index for one
	// or refuses it.
	var last error
	for _, history := range []bool{true, false} {
		index, hist := randIndex(), 0
		columns := t.columns(index, p.src, p.dst, p.info)
		if history {
			if free == 0 {
				continue
			}
			hist = free
			columns = append(columns, ii(t.col(t.history, index), hist))
		}
		if p.ssd > 0 {
			if err := r.SetVarbinds(ii(fmt.Sprintf("%s.%d", optionsSSD, index), p.ssd)); err != nil {
				return rowOut{}, errors.New("The switch did not take the choice for sensitive data, so nothing was copied (" + strings.TrimRight(err.Error(), ".") + ").")
			}
		}
		log.Printf("[copy] %s: %s (row %d, history %d)", c.Host, p.what, index, hist)
		st := c.starter(r, trap, func(form string, e error) {
			if e != nil {
				log.Printf("[copy] Row refused: %s %s %s", c.Host, form, e.Error())
			}
		})
		// One form only: the others answer with their own error in place of the
		// first one's, such as "USB drive is disconnected".
		st.table, st.single = t, true
		if _, err := st.start(index, columns); err != nil {
			_ = r.SetVarbinds(ii(t.status(index), reads.RowDestroy))
			if isBusy(err) || isTimeout(err) {
				return rowOut{}, refusal(err)
			}
			last = err
			continue
		}
		buf, err := c.awaitRow(r, t, index, hist, p)
		out := rowOut{file: buf}
		if p.intoConfig() {
			out.notTaken = c.copyMessages(r, old)
			out.partly = errors.Is(err, errPartly) || err == nil && len(out.notTaken) > 0
		}
		if errors.Is(err, errPartly) {
			err = nil
		}
		_ = r.SetVarbinds(ii(t.status(index), reads.RowDestroy))
		if hist > 0 {
			_ = r.SetVarbinds(ii(t.hist(t.histRowStat, hist), reads.RowDestroy))
		}
		if err != nil {
			log.Printf("[copy] Failed: %s %s: %s", c.Host, p.what, err.Error())
		} else {
			log.Printf("[copy] Finished: %s %s (lines not taken: %d)", c.Host, p.what, len(out.notTaken))
		}
		return out, err
	}
	if m := switchSays.FindStringSubmatch(last.Error()); m != nil {
		why := ""
		if strings.Contains(m[1], "security directive") {
			why = ". Its rules for sensitive data (SSD) do not let this app's sign-in take the file that way: exclude the data or encrypt it"
		}
		return rowOut{}, errors.New("The switch refused the copy: \u201c" + m[1] + "\u201d" + why)
	}
	return rowOut{}, refusal(last)
}

// switchSays is the switch's own reason in a refused SET (snmpx).
var switchSays = regexp.MustCompile("The switch says: \u201c(.+)\u201d")

// awaitRow waits for the row's end: finished in its own state or its
// history's, or the file here. A row that goes without either is errUnsaid.
func (c *Copier) awaitRow(r *reads.R, t rowTable, index, hist int, p rowSpec) ([]byte, error) {
	said := func() string {
		if hist > 0 {
			if v, err := getValue(r, t.hist(t.histError, hist)); err == nil {
				if s := strings.Join(strings.Fields(reads.Text(v)), " "); s != "" {
					return " The switch says: \u201c" + s + "\u201d"
				}
			}
		}
		return ""
	}
	came := func(wait time.Duration) (tftp.Got, bool) {
		if p.file == nil {
			time.Sleep(wait)
			return tftp.Got{}, false
		}
		select {
		case g := <-p.file:
			return g, true
		case <-time.After(wait):
			return tftp.Got{}, false
		}
	}
	var goneAt time.Time
	for end := time.Now().Add(p.timeout); time.Now().Before(end); {
		if g, ok := came(rowPoll); ok {
			return g.Buf, g.Err
		}
		v, err := getValue(r, t.col(t.state, index))
		switch {
		case err == nil:
		case isTimeout(err):
			continue
		default:
			if goneAt.IsZero() {
				goneAt = time.Now()
			}
			v = nil
			if hist > 0 {
				if v, err = getValue(r, t.hist(t.histState, hist)); isTimeout(err) {
					goneAt = time.Now()
					continue
				}
			}
		}
		st := 0
		if v != nil {
			st = int(reads.Number(v))
		}
		switch {
		case st == 4:
			return nil, errors.New("The switch gave up on the copy: no answer in time." + said())
		case st == 3:
			why := said()
			if p.intoConfig() && strings.Contains(strings.ToLower(why), "completed with errors") {
				return nil, errPartly
			}
			return nil, errors.New("The switch could not make the copy." + why)
		case p.file == nil && st == 5:
			return nil, nil
		case p.file == nil && (st == 1 || st == 2):
			continue // still copying, by the row or its history
		}
		if goneAt.IsZero() || time.Since(goneAt) <= rowGrace {
			continue
		}
		if p.file != nil {
			local, _ := LocalAddressFor(c.Host)
			port := c.TftpPort
			if port <= 0 {
				port = 69
			}
			return nil, errors.New("The file did not arrive." + said() + " " + c.reachHint(r, local, port))
		}
		return nil, fmt.Errorf("%w%s", errUnsaid, said())
	}
	return nil, fmt.Errorf("The copy did not finish in %d minutes.", int(p.timeout.Minutes()+0.5))
}

// ---- the copy ----

const (
	fileCopyTimeout  = 3 * time.Minute
	imageCopyTimeout = 20 * time.Minute
)

var ssdIndicator = regexp.MustCompile(`(?m)^file SSD indicator (\w+)`)

// CopyFile makes one copy of Firmware Operations or File Operations.
func (c *Copier) CopyFile(q CopyRequest) (CopyResult, error) {
	if err := q.Check(); err != nil {
		return CopyResult{}, err
	}
	p := rowSpec{timeout: fileCopyTimeout}
	unit := max(q.Unit, 1)
	if q.File == "image" {
		p.timeout = imageCopyTimeout
	}
	own := rowEnd{loc: locLocal, typ: fileTypes[q.File]}
	if q.Op == "duplicate" {
		if q.To == "startup" && q.File == "running" {
			// The app's save, proved by the switch's own saved flag.
			out, err := c.CopyConfig(q.File, q.To, unit, 0)
			return CopyResult{Info: out}, err
		}
		p.src, p.dst, p.what = own, rowEnd{loc: locLocal, typ: fileTypes[q.To]}, q.File+" to "+q.To
		out, err := c.runRow(p)
		return CopyResult{Info: out.info()}, err
	}
	if q.Op == "backup" {
		if q.File == "image" {
			own.file = runningImage
		}
		if HasSensitive(q.File) {
			p.ssd = sensitiveAccess[q.Sensitive]
		}
	}
	far := rowEnd{loc: locLocal, file: q.Name, typ: FileOther}
	switch q.Method {
	case "app":
		if q.Op == "update" {
			return c.fromApp(q)
		}
		p.src = own
		return c.toApp(q, p)
	case "usb":
		far.typ = FileUSB
	case "tftp":
		far.loc, far.hostKind, far.host = locTFTP, q.HostKind, q.HostAddr
	case "scp":
		far.loc, far.hostKind, far.host = locSCP, q.HostKind, q.HostAddr
		if !q.OwnLogin {
			p.info = scpInfo(q.User, q.Password)
		}
	}
	p.what = q.Op + " " + q.File + ", " + q.Method + " " + q.Name
	p.src, p.dst = own, far
	if q.Op == "update" {
		p.src, p.dst = far, own
	}
	out, err := c.runRow(p)
	if err != nil {
		return CopyResult{}, err
	}
	if q.Op == "backup" && q.Method == "flash" && !c.landed(q.Name) {
		return CopyResult{}, errors.New("The switch reported the copy finished, but " + q.Name + " is not on its flash.")
	}
	return CopyResult{Info: out.info()}, nil
}

// landed says flash lists the file a copy should have made.
func (c *Copier) landed(name string) bool {
	r, err := c.Open()
	if err != nil {
		return false
	}
	defer closeR(r)
	l, err := r.ListFlash()
	if err != nil {
		return false
	}
	want := strings.TrimLeft(name, "/")
	files, _ := l["files"].(reads.L)
	for _, f := range files {
		m, _ := f.(reads.M)
		for _, k := range []string{"name", "fullName"} {
			if strings.TrimLeft(flashPrefix.ReplaceAllString(reads.String(m[k]), ""), "/") == want {
				return true
			}
		}
	}
	return false
}

// fromApp is an update with a file of this computer.
func (c *Copier) fromApp(q CopyRequest) (CopyResult, error) {
	if q.File == "startup" {
		// Read back and compared.
		out, err := c.RestoreStartup(string(q.Buffer), -1)
		return CopyResult{Info: out}, err
	}
	buf, banners := q.Buffer, []string{}
	if q.File == "running" {
		var text string
		text, banners = WithoutBanners(string(buf))
		if strings.TrimSpace(text) == "" {
			return CopyResult{}, errors.New("The file must hold configuration lines.")
		}
		buf = []byte(text)
	}
	port, local, err := c.appServer()
	if err != nil {
		return CopyResult{}, err
	}
	name, timeout := q.File+"-"+base36Now()+"-"+randHex(6)+".dat", fileCopyTimeout
	var before map[int]otherImage
	if q.File == "image" {
		timeout = imageCopyTimeout
		// The switch keeps the image under the name it was offered with.
		if own := leadDots.ReplaceAllString(unsafeName.ReplaceAllString(q.FileName, "_"), ""); own != "" {
			name = own[:min(len(own), 120)]
		}
		if before, err = c.otherImages(); err != nil || len(before) == 0 {
			return CopyResult{}, errors.New("The images on the switch could not be read, so nothing was sent.")
		}
	}
	c.TFTP.Offer(name, buf, timeout+slotWait)
	defer c.TFTP.Withdraw(name)
	out, err := c.runRow(rowSpec{timeout: timeout, what: fmt.Sprintf("update %s from %s:%d", q.File, local, port),
		src: rowEnd{loc: locTFTP, hostKind: 1, host: net.ParseIP(local).To4(), file: name, typ: FileOther},
		dst: rowEnd{loc: locLocal, typ: fileTypes[q.File]}})
	served := c.TFTP.WasServed(name)
	if q.File == "image" && served && (err == nil || errors.Is(err, errUnsaid)) {
		without, err := c.imageLanded(before, fmt.Sprintf("%x", md5.Sum(buf)), err)
		if err != nil {
			return CopyResult{}, err
		}
		return CopyResult{Info: reads.M{"unitsWithout": without}}, nil
	}
	if err != nil && !served {
		return CopyResult{}, errors.New(err.Error() + " It never read the file. " + c.reachHint(nil, local, port))
	} else if err != nil {
		return CopyResult{}, err
	} else if !served {
		return CopyResult{}, errors.New("The switch reported the copy finished but never read the file from this machine.")
	}
	info := out.info()
	if info == nil {
		info = reads.M{}
	}
	info["bannersLeftOut"] = banners
	return CopyResult{Info: info}, nil
}

// appServer starts the app's TFTP server and is its port and address as the
// switch reaches it.
func (c *Copier) appServer() (int, string, error) {
	port, err := c.startTFTP()
	if err != nil {
		return 0, "", err
	}
	local, err := LocalAddressFor(c.Host)
	return port, local, err
}

// toApp is a backup to this computer.
func (c *Copier) toApp(q CopyRequest, p rowSpec) (CopyResult, error) {
	port, local, err := c.appServer()
	if err != nil {
		return CopyResult{}, err
	}
	// Unguessable, as every name the receiver waits for.
	name := q.File + "-" + base36Now() + "-" + randHex(6) + ".dat"
	p.file = c.TFTP.ExpectAsync(name, p.timeout+slotWait)
	defer c.TFTP.Forget(name)
	p.what = fmt.Sprintf("backup %s to %s:%d", q.File, local, port)
	p.dst = rowEnd{loc: locTFTP, hostKind: 1, host: net.ParseIP(local).To4(), file: name, typ: FileOther}
	out, err := c.runRow(p)
	if err != nil {
		return CopyResult{}, err
	}
	buf := out.file
	if q.File == "image" {
		if err := c.checkImage(buf); err != nil {
			return CopyResult{}, err
		}
	}
	if p.ssd > 0 {
		// The file says itself how its secrets are written.
		if m := ssdIndicator.FindSubmatch(buf); m == nil || !strings.EqualFold(string(m[1]), sensitiveWord[q.Sensitive]) {
			return CopyResult{}, errors.New("The switch wrote the sensitive data another way than asked, so the file was not kept.")
		}
	}
	return CopyResult{File: buf}, nil
}

const (
	activeImages = "1.3.6.1.4.1.9.6.1.101.2.13.1.1.2" // rndActiveSoftwareFile: 1 or 2, by unit
	imageMD5     = "1.3.6.1.4.1.9.6.1.101.53.14.1"    // rlPhdUnitGenParamMd5ChksumImage1 is column 13, Image2 14
)

// checkImage holds a firmware backup against the MD5 the switch gives for
// the image it runs. A switch that gives none is taken at its word.
func (c *Copier) checkImage(buf []byte) error {
	r, err := c.Open()
	if err != nil {
		return err
	}
	defer closeR(r)
	act, err := r.WalkSubtree(activeImages, 20)
	if err != nil {
		return errors.New("The firmware's checksum could not be read from the switch, so the file was not kept (" + strings.TrimRight(err.Error(), ".") + ").")
	}
	sum := fmt.Sprintf("%x", md5.Sum(buf))
	known := false
	for _, vb := range act {
		unit := vb.OID[strings.LastIndex(vb.OID, ".")+1:]
		v, err := getValue(r, fmt.Sprintf("%s.%d.%s", imageMD5, 12+int(reads.Number(vb.Value)), unit))
		if isTimeout(err) {
			return errors.New("The firmware's checksum could not be read from the switch, so the file was not kept.")
		}
		if want := strings.ToLower(strings.TrimSpace(reads.Text(v))); err == nil && len(want) == 32 {
			known = true
			if want == sum {
				return nil
			}
		}
	}
	if known {
		return errors.New("The firmware that arrived is not the switch's own: its MD5 differs, so the file was not kept.")
	}
	log.Printf("[copy] %s gives no MD5 for its firmware: the backup was not checked", c.Host)
	return nil
}

// otherImage is the image a unit is not running: its row in the switch's
// list, and its MD5.
type otherImage struct{ row, md5 string }

// otherImages are the images an update replaces, by unit.
func (c *Copier) otherImages() (map[int]otherImage, error) {
	r, err := c.Open()
	if err != nil {
		return nil, err
	}
	defer closeR(r)
	v, err := r.ReadMaint()
	if err != nil {
		return nil, err
	}
	out := map[int]otherImage{}
	units, _ := v.(reads.M)["units"].(reads.L)
	for _, x := range units {
		u, _ := x.(reads.M)
		// With no other image yet, its first is a change.
		o := otherImage{}
		images, _ := u["images"].(reads.L)
		for _, y := range images {
			if i, _ := y.(reads.M); i["slot"] != u["active"] {
				o = otherImage{row: fmt.Sprint(i["name"], " ", i["version"], " ", i["date"]), md5: reads.String(i["md5"])}
			}
		}
		if u["active"] != nil {
			out[int(reads.Number(u["unit"]))] = o
		}
	}
	return out, nil
}

// imageProof is how long an installed image may take to show in the
// switch's list, and on every unit of a stack.
var imageProof = 90 * time.Second

// imageLanded holds the switch's own list of images against the file sent:
// the image it does not run has the file's MD5, or, when the switch said
// the copy finished (ended is nil), changed while its MD5 is still the old
// one or none. The units of a stack without it are returned.
func (c *Copier) imageLanded(before map[int]otherImage, sum string, ended error) ([]int, error) {
	without, read := []int{}, false
	for end := time.Now().Add(imageProof); ; time.Sleep(rowPoll) {
		last := time.Now().After(end)
		now, err := c.otherImages()
		if err == nil && len(now) > 0 {
			read, without = true, []int{}
			proven := 0
			for unit, was := range before {
				is := now[unit]
				changed := ended == nil && is.row != "" && is.row != was.row && (is.md5 == was.md5 || is.md5 == "")
				switch {
				case is.md5 == sum:
					proven++
				case !(last && changed):
					without = append(without, unit)
				}
			}
			sort.Ints(without)
			if proven == len(before) || last && len(without) < len(before) {
				return without, nil
			}
		}
		if last {
			break
		}
	}
	switch {
	case ended != nil:
		return nil, fmt.Errorf("%s Its other image does not have the file's MD5: check it before a reboot.", ended.Error())
	case !read:
		return nil, errors.New("The switch reported the copy finished, but its images could not be read back: check them before a reboot.")
	}
	return nil, errors.New("The switch reported the copy finished, but it does not hold the image that was sent: check its images before a reboot.")
}
