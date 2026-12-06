//go:build !windows

package updater

import (
	"errors"
	"syscall"
)

// isBusy: the file is busy.
func isBusy(err error) bool { return errors.Is(err, syscall.EBUSY) }
