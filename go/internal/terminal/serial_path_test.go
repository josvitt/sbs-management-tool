package terminal

import "testing"

func TestOnlySerialPortPathsOpen(t *testing.T) {
	for _, c := range []struct {
		goos, path string
		ok         bool
	}{
		{"windows", "COM3", true},
		{"windows", "com12", true},
		{"windows", `\\.\COM10`, true},
		{"windows", `\\attacker\share\x`, false},
		{"windows", `\\?\UNC\attacker\share`, false},
		{"windows", `C:\Windows\win.ini`, false},
		{"windows", "COM3:..\\x", false},
		{"linux", "/dev/ttyUSB0", true},
		{"linux", "/dev/serial/by-id/usb-FTDI_123-if00-port0", true},
		{"linux", "/etc/passwd", false},
		{"linux", "/dev/../etc/passwd", false},
		{"linux", "ttyUSB0", false},
		{"darwin", "/dev/cu.usbserial-A10", true},
	} {
		if got := isPortPath(c.goos, c.path); got != c.ok {
			t.Errorf("%s %q: %v", c.goos, c.path, got)
		}
	}
}
