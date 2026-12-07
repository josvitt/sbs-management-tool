//go:build !bundled

package appfiles

import "io/fs"

// A build of the source carries nothing: the files are on disk.
var embedded fs.FS
