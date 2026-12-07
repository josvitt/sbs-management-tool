package updater

import (
	"os/exec"
	"syscall"
)

// hideWindow is execFile's windowsHide: no console window for a console
// program run from the windowless app.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
