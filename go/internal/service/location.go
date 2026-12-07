package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Where the service can run from (what service-location.js checked for
// node-windows). The service runs as LocalService, which gets rights on the
// app folder only, not on the folders above it, and a profile such as
// C:\Users\Administrator (with its Desktop, Documents and Downloads) is open
// only to its owner, Administrators and SYSTEM. So the install refuses any
// folder under the Users folder and asks for one outside it, rather than
// widening the rights on somebody's profile.

var driveRe = regexp.MustCompile(`^[A-Za-z]:`)

// winClean is a Windows path cleaned by Windows' rules on any machine:
// backslashes, no trailing one, no . or .. parts.
func winClean(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	drive := ""
	if driveRe.MatchString(p) {
		drive, p = p[:2], p[2:]
	}
	parts := []string{}
	for _, s := range strings.Split(p, `\`) {
		switch s {
		case "", ".":
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, s)
		}
	}
	return drive + `\` + strings.Join(parts, `\`)
}

func winDir(p string) string {
	p = winClean(p)
	i := strings.LastIndex(p, `\`)
	if i <= 2 && driveRe.MatchString(p) {
		return p[:3]
	}
	if i <= 0 {
		return `\`
	}
	return p[:i]
}

// UserProfileFolder is the profile folder dir is inside ("C:\Users\joe"),
// in dir's own spelling, when dir is inside the Users folder (the parent of
// %PUBLIC%, else %SystemDrive%\Users) or inside the parent of %USERPROFILE%;
// "" otherwise. Case-insensitive, as Windows paths are.
func UserProfileFolder(dir string, env func(string) string) string {
	if env == nil {
		env = os.Getenv
	}
	target := winClean(dir)
	roots := []string{}
	if pub := env("PUBLIC"); pub != "" {
		roots = append(roots, winDir(pub))
	} else {
		sd := env("SystemDrive")
		if sd == "" {
			sd = "C:"
		}
		roots = append(roots, winClean(sd+`\Users`))
	}
	if up := env("USERPROFILE"); up != "" {
		roots = append(roots, winDir(up))
	}
	for _, root := range roots {
		prefix := strings.ToLower(strings.TrimSuffix(root, `\`)) + `\`
		if !strings.HasPrefix(strings.ToLower(target), prefix) {
			continue
		}
		rest := target[len(prefix):]
		if rest == "" {
			continue
		}
		first, _, _ := strings.Cut(rest, `\`)
		return target[:len(prefix)+len(first)]
	}
	return ""
}

// LogTail is the last count lines of daemon/LogName, "" when there is none.
func LogTail(appDir string, count int) string { return LogTailNamed(appDir, LogName, count) }

// LogTailNamed is LogTail of another log in daemon/ (RunLogName).
func LogTailNamed(appDir, name string, count int) string {
	b, err := os.ReadFile(filepath.Join(appDir, "daemon", name))
	if err != nil {
		return ""
	}
	lines := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}

// OldService is node-windows' service of an install folder: the files it
// keeps in daemon/ (WinSW and its definition) while it is installed.
const OldService = "sbsmanagementtool"

// NeedsReinstall says the folder still runs under the node-windows service,
// which needs Node: install-service.bat moves it to the Go one.
func NeedsReinstall(appDir string) bool {
	_, err := os.Stat(filepath.Join(appDir, "daemon", OldService+".xml"))
	return err == nil
}
