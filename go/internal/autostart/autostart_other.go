//go:build !windows

package autostart

import "errors"

// The sign-in start is Windows'; elsewhere there is none.

func On(string) bool                 { return false }
func Get(string) (string, bool)      { return "", false }
func Repoint(string, string) bool    { return false }
func Set(string, string, bool) error { return errors.New("the sign-in start is Windows only") }
