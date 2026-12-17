//go:build !windows

package desktop

// AttachConsole: elsewhere the program always has its terminal's output.
func AttachConsole() bool { return true }

// ShowMessage and Ask are Windows' message boxes; elsewhere there is no
// windowless start that needs them.
func ShowMessage(string, bool) {}
func Ask(string) bool          { return false }

// Start and Run are Windows' tray; elsewhere -tray is -run -open, and
// these are not reached.
func Start(string, bool) int { return 2 }
func Run(string, bool) int   { return 2 }

// The notifier is Windows' too (notifier_windows.go).
func RunNotifier(string) int                         { return 2 }
func InstallNotifier(string, string) (string, error) { return "", nil }
func RemoveNotifier(string) error                    { return nil }
func StartNotifier(string) error                     { return nil }
