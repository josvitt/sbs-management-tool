//go:build windows

package updater

import (
	"errors"
	"syscall"
)

// isBusy: a file another process holds open (sharing or lock violation).
func isBusy(err error) bool {
	var e syscall.Errno
	return errors.As(err, &e) && (e == 32 || e == 33 || e == 5)
}
