package autostart

import "testing"

func TestQuoteArg(t *testing.T) {
	for in, want := range map[string]string{
		`C:\sbs-management-tool`:         `"C:\sbs-management-tool"`,
		`C:\`:                            `"C:\."`,
		`D:\apps\sbs tool\`:              `"D:\apps\sbs tool\."`,
		`C:\sbs\sbs-management-tool.exe`: `"C:\sbs\sbs-management-tool.exe"`,
	} {
		if got := QuoteArg(in); got != want {
			t.Errorf("QuoteArg(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestFolderKey(t *testing.T) {
	a, b := FolderKey(`C:\sbs-management-tool`), FolderKey(`c:\SBS-Management-Tool`)
	if a != b {
		t.Errorf("the key depends on the spelling's case: %s %s", a, b)
	}
	if len(a) != 12 {
		t.Errorf("key %q is not 12 hex digits", a)
	}
	if a == FolderKey(`C:\other`) {
		t.Error("two folders have the same key")
	}
}

func TestCommand(t *testing.T) {
	got := Command(`C:\sbs\sbs-management-tool.exe`, `C:\sbs`)
	if want := `"C:\sbs\sbs-management-tool.exe" -tray -app "C:\sbs"`; got != want {
		t.Errorf("Command = %s, want %s", got, want)
	}
}
