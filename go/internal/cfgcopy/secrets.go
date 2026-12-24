package cfgcopy

import (
	"errors"
	"regexp"
	"strings"
)

// FetchConfig's configurations have no passwords or keys in them ("file SSD
// indicator excluded"): one sent to startup as it is leaves the switch
// without its SNMP community, sign-ins and keys after a restart. What is
// sent back therefore goes with them, encrypted by the switch
// (docs/SWITCH-NOTES.md, "Hardware and statistics pages"). Such a text is
// never logged, stored or shown.

const (
	ssdLine      = "file SSD indicator "
	ssdExcluded  = ssdLine + "excluded"
	ssdEncrypted = ssdLine + "encrypted"
)

// FetchWithSecrets is the running or startup configuration with its
// passwords and keys, encrypted by the switch: File Operations' backup.
func (c *Copier) FetchWithSecrets(kind string) (string, error) {
	out, err := c.CopyFile(CopyRequest{Op: "backup", File: kind, Method: "app", Sensitive: "encrypted"})
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(string(out.File), "\r\n", "\n"), nil
}

// headerEnd is the index of the first line after a configuration's header.
func headerEnd(lines []string) int {
	at := 0
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if f[0] == "ssd-control-end" || f[0] == "@" && i < 12 || strings.HasPrefix(l, ssdLine) {
			at = i + 1
		}
		if f[0] == "interface" {
			break
		}
	}
	return at
}

// carried is a run of lines only the configuration with secrets has, and
// the block it stands in ("" at the top level).
type carried struct {
	block string
	lines []string
}

// secretLines are the runs of lines in secret that plain, the same
// configuration without its passwords and keys, does not have.
func secretLines(plain, secret []string) []carried {
	left := map[string]int{}
	for _, l := range secret {
		left[l]++
	}
	var out []carried
	block, j, open := "", 0, false
	for _, l := range secret {
		left[l]--
		// A line of plain that secret says otherwise is passed over.
		for j < len(plain) && plain[j] != l && left[plain[j]] <= 0 {
			j++
		}
		inside := strings.HasPrefix(l, " ")
		if j < len(plain) && plain[j] == l {
			j++
			open = false
			if !inside {
				block = l
			}
			continue
		}
		in := ""
		if inside {
			in = block
		}
		if !open || out[len(out)-1].block != in {
			out = append(out, carried{block: in})
			open = true
		}
		out[len(out)-1].lines = append(out[len(out)-1].lines, l)
	}
	return out
}

// CarrySecrets is version, a configuration without passwords and keys, with
// those of the switch as it is now: plain and secret are its running
// configuration without and with them. A line inside a block goes into the
// same block, and is left out when version does not have it; the others go
// last. It returns the text and the lines carried.
func CarrySecrets(version, plain, secret string) (string, []string) {
	v, p, s := normLines(version, false), normLines(plain, true), normLines(secret, true)
	sRaw := normLines(secret, false)
	body := append([]string{}, v[headerEnd(v):]...)
	var last, all []string
	for _, c := range secretLines(p[headerEnd(p):], s[headerEnd(s):]) {
		if c.block == "" {
			last = append(last, c.lines...)
			all = append(all, c.lines...)
			continue
		}
		for i, l := range body {
			if l == c.block {
				body = append(body[:i+1:i+1], append(append([]string{}, c.lines...), body[i+1:]...)...)
				all = append(all, c.lines...)
				break
			}
		}
	}
	for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
		body = body[:len(body)-1]
	}
	out := append(append([]string{}, sRaw[:headerEnd(sRaw)]...), body...)
	return strings.Join(append(out, last...), "\n") + "\n", all
}

// withSecrets is text ready for startup: as it is when nothing was left out
// of it, else with the switch's present passwords and keys.
func (c *Copier) withSecrets(text string) (string, []string, error) {
	if !strings.Contains(text, ssdExcluded) {
		return text, nil, nil
	}
	cannot := func(err error) error {
		return errors.New("That version was stored without passwords and keys, and the switch's present ones could not be read to go with it, so nothing was changed. " + err.Error())
	}
	plain, err := c.FetchConfig("running", 0)
	if err != nil {
		return "", nil, cannot(err)
	}
	secret, err := c.FetchWithSecrets("running")
	if err != nil {
		return "", nil, cannot(err)
	}
	out, lines := CarrySecrets(text, plain["text"].(string), secret)
	return out, lines, nil
}

var (
	hasSecret = regexp.MustCompile(`(?i)community|password|secret|key|encrypted|user|certificate|^-----`)
	oneWord   = regexp.MustCompile(`^[a-z0-9-]{1,30}$|^[!@]$`)
)

// MaySay says a line can be shown: it is a command and holds no secret.
func MaySay(l string) bool {
	l = strings.TrimSpace(l)
	return !hasSecret.MatchString(l) && l != "." && (strings.Contains(l, " ") || oneWord.MatchString(l))
}

// showable are the lines that can be shown.
func showable(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		if MaySay(l) {
			out = append(out, l)
		}
	}
	return out
}

// missing is how many of the lines text does not have.
func missing(lines []string, text string) int {
	have := map[string]int{}
	for _, l := range normLines(text, true) {
		have[strings.TrimSpace(l)]++
	}
	n := 0
	for _, l := range lines {
		if l = strings.TrimSpace(l); have[l] > 0 {
			have[l]--
		} else {
			n++
		}
	}
	return n
}
