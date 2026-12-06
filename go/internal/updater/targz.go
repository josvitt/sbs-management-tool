package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ---- targz.js: a .tar.gz unpacked into a folder ----
//
// Only plain files and folders are made, inside dest: links and device
// entries are skipped, and an entry whose path is absolute, has a drive
// letter or climbs out with .. stops the whole extraction. strip drops
// leading path parts.

const maxUnpacked = 300 * 1024 * 1024

var driveRe = regexp.MustCompile(`^[a-zA-Z]:`)

func safeRelative(name string, strip int) (string, error) {
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || driveRe.MatchString(name) || strings.Contains(name, "\\") {
		return "", errors.New("Archive entry has an unsafe path: " + name)
	}
	var parts []string
	for _, x := range strings.Split(name, "/") {
		if x != "" && x != "." {
			parts = append(parts, x)
		}
	}
	for _, x := range parts {
		if x == ".." {
			return "", errors.New("Archive entry has an unsafe path: " + name)
		}
	}
	if strip >= len(parts) {
		return "", nil
	}
	return strings.Join(parts[strip:], "/"), nil
}

// Unpacked is what ExtractTarGz made.
type Unpacked struct{ Files, Dirs, Skipped int }

// ExtractTarGz is extractTarGz.
func ExtractTarGz(gz []byte, dest string, strip int) (Unpacked, error) {
	out := Unpacked{}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return out, err
	}
	// Cut off past maxUnpacked, as gunzipSync's maxOutputLength does.
	limited := &capReader{r: zr, left: maxUnpacked}
	tr := tar.NewReader(limited)
	root, err := filepath.Abs(dest)
	if err != nil {
		return out, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return out, err
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if limited.over {
				return out, errors.New("Cannot create a Buffer larger than the archive allows")
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return out, errors.New("Archive is truncated")
			}
			return out, err
		}
		rel, err := safeRelative(h.Name, strip)
		if err != nil {
			return out, err
		}
		if rel == "" {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return out, errors.New("Archive entry has an unsafe path: " + h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return out, err
			}
			out.Dirs++
		case tar.TypeReg, tar.TypeCont, '\x00':
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return out, err
			}
			data, err := io.ReadAll(tr)
			if err != nil {
				if limited.over {
					return out, errors.New("Cannot create a Buffer larger than the archive allows")
				}
				return out, errors.New("Archive is truncated")
			}
			mode := os.FileMode(h.Mode&0o755) | 0o600
			if err := os.WriteFile(target, data, mode); err != nil {
				return out, err
			}
			out.Files++
		default:
			out.Skipped++
		}
	}
	return out, nil
}

type capReader struct {
	r    io.Reader
	left int64
	over bool
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		c.over = true
		return 0, errors.New("the archive unpacks to more than allowed")
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err
}
