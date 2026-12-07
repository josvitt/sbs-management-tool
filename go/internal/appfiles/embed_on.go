//go:build bundled

package appfiles

import (
	"embed"
	"io/fs"
)

// files is filled by the bundled build (scripts/build-bundle.sh copies
// public/ and rules/ here first); it is not in the repository.
//
//go:embed all:files
var files embed.FS

var embedded = func() fs.FS {
	sub, err := fs.Sub(files, "files")
	if err != nil {
		panic(err)
	}
	return sub
}()
