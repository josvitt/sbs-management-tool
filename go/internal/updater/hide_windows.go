package updater

import (
	"os/exec"
	"syscall"
)

// hideWindow is execFile's windowsHide.
func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
