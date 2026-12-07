//go:build !windows

package service

import "errors"

var errOnlyWindows = errors.New("the service is for Windows; on Linux use the systemd unit sbs-management-tool.service")

// RunService, Install and Uninstall are Windows only.
func RunService(string) error                      { return errOnlyWindows }
func Install(string, string, InstallOptions) error { return errOnlyWindows }
func Uninstall(string, func(string)) error         { return errOnlyWindows }
