package desktop

import "testing"

func TestQuoteArg(t *testing.T) {
	for in, want := range map[string]string{
		`C:\sbs-management-tool`:         `"C:\sbs-management-tool"`,
		`C:\`:                            `"C:\."`,
		`D:\apps\sbs tool\`:              `"D:\apps\sbs tool\."`,
		`C:\sbs\sbs-management-tool.exe`: `"C:\sbs\sbs-management-tool.exe"`,
	} {
		if got := quoteArg(in); got != want {
			t.Errorf("quoteArg(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestFolderKey(t *testing.T) {
	a, b := folderKey(`C:\sbs-management-tool`), folderKey(`c:\SBS-Management-Tool`)
	if a != b {
		t.Errorf("the key depends on the spelling's case: %s %s", a, b)
	}
	if len(a) != 12 {
		t.Errorf("key %q is not 12 hex digits", a)
	}
	if a == folderKey(`C:\other`) {
		t.Error("two folders have the same key")
	}
}
