//go:build windows

package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// runKey holds what Windows starts when the person signs in.
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// On says the folder starts at this user's sign-in.
func On(appDir string) bool {
	_, ok := Get(appDir)
	return ok
}

// Get is the command the folder starts with at sign-in, if it does.
func Get(appDir string) (string, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(Name(appDir))
	return v, err == nil
}

// Set turns the sign-in start on with command, or off.
func Set(appDir, command string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(Name(appDir), command)
	}
	if err := k.DeleteValue(Name(appDir)); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// Repoint makes a sign-in start that is on run prog; true when it changed
// it. Off stays off. It reaches only the user it runs as: the tray's (the
// service's account has no sign-in start).
func Repoint(appDir, prog string) bool {
	cur, ok := Get(appDir)
	want := Command(prog, appDir)
	if !ok || cur == want {
		return false
	}
	return Set(appDir, want, true) == nil
}
