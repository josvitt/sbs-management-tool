package cfgcopy

import (
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// Some settings the switch keeps only as a line of the startup
// configuration, which its own save leaves out until the setting is in
// force (docs/SWITCH-NOTES.md, "Hardware and statistics pages"). The
// switch's page writes the line itself; this does the same: save running to
// startup, put the line in, send startup back.

// WithLine is text with line in place of any line that starts with prefix,
// after the file's header. An empty line only takes the old one out.
func WithLine(text, prefix, line string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), prefix) {
			out = append(out, l)
		}
	}
	if line == "" {
		return strings.Join(out, "\n")
	}
	at := 0
	for i, l := range out {
		switch f := strings.Fields(l); {
		case len(f) == 0:
		case f[0] == "ssd-control-end", f[0] == "unit-type-control-end", f[0] == "config-file-header":
			at = i + 1
		case strings.HasPrefix(l, "file SSD indicator"):
			at = i + 1
		}
	}
	for at < len(out) && (strings.TrimSpace(out[at]) == "@" || strings.TrimSpace(out[at]) == "!") {
		at++
	}
	if at > 0 && strings.HasSuffix(out[at-1], "\r") {
		line += "\r"
	}
	return strings.Join(append(out[:at:at], append([]string{line}, out[at:]...)...), "\n")
}

// LostLines are the dropped lines that did not come back anywhere: the
// switch files a line where it wants it, and always leaves out an empty
// dynamic-author block (docs/SWITCH-NOTES.md).
func LostLines(dropped, added []string) []string {
	moved := map[string]int{}
	for _, l := range added {
		moved[l]++
	}
	var lost []string
	for i := 0; i < len(dropped); i++ {
		switch l := dropped[i]; {
		case moved[l] > 0:
			moved[l]--
		case l == "aaa server radius dynamic-author" && i+1 < len(dropped) && dropped[i+1] == "exit":
			i++
		default:
			lost = append(lost, l)
		}
	}
	return lost
}

// SetStartupLine saves running to startup and puts line (or, when it is
// empty, no line) that starts with prefix in it, then reads startup back.
// When the switch left a line out, running is saved again and that is the
// error: a restart would run without it.
func (c *Copier) SetStartupLine(prefix, line string, settle time.Duration) (reads.M, error) {
	if _, err := c.CopyConfig("running", "startup", 0, 0); err != nil {
		return nil, err
	}
	text, err := c.FetchWithSecrets("startup")
	if err != nil {
		return nil, err
	}
	want := WithLine(text, prefix, line)
	if SameConfig(text, want) {
		return reads.M{"line": line, "changed": false}, nil
	}
	if _, banners := WithoutBanners(want); len(banners) > 0 {
		return nil, errors.New("The switch has a login banner (" + strings.Join(banners, ", ") + "), and it refuses a startup configuration sent to it with one. Clear the banner, do this, then set it again.")
	}
	back := func(why string) error {
		if _, err := c.CopyConfig("running", "startup", 0, 0); err != nil {
			return errors.New(why + " It was not restarted, and saving its configuration again failed: " + err.Error())
		}
		return errors.New(why + " It was not restarted, and its configuration is saved as it was.")
	}
	if _, err := c.PushFile(Push{Dest: "startup", Buffer: []byte(strings.ReplaceAll(want, "\n", "\r\n"))}); err != nil {
		return nil, back(err.Error())
	}
	// Reading startup straight after a copy into it can stall (SWITCH-NOTES).
	if settle < 0 {
		settle = 3 * time.Second
	}
	var got string
	for try := 0; try < 2; try++ {
		time.Sleep(settle)
		if got, err = c.FetchWithSecrets("startup"); err == nil {
			break
		}
	}
	if err != nil {
		return nil, back("The startup configuration sent to the switch could not be read back: " + err.Error())
	}
	if lost := LostLines(ConfigChanges(want, got)); len(lost) > 0 {
		first := lost[0]
		if !MaySay(first) {
			first = "one with a password or key"
		} else {
			first = "\"" + first + "\""
		}
		return nil, back("The switch left " + strconv.Itoa(len(lost)) + " line(s) out of the startup configuration sent to it, first " + first + ".")
	}
	log.Printf("[config] Startup configuration line set: %s %q", c.Host, line)
	return reads.M{"line": line, "changed": true}, nil
}
