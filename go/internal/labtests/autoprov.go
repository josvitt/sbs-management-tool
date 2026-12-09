package labtests

import (
	"encoding/base64"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// DHCP auto-configuration and auto-update: each turned off and set back,
// read through the app's system status, then Cisco Plug and Play the same
// way, with the running configuration showing "no pnp enable" while it is
// off (so a save keeps it).
func init() {
	register(Test{Name: "autoprov", Run: runAutoprov})
	register(Test{Name: "flash-copy", Run: runFlashCopy})
}

func runAutoprov(k *labkit.Kit, a Args) int {
	objects := []string{vendor + ".76.9.0", vendor + ".76.17.0", vendor + ".234.1.1.28.2", vendor + ".234.4.0"}
	for _, c := range []string{".28.1", ".28.2", ".29.1", ".29.2"} {
		objects = append(objects, vendor+".234.6.1"+c)
	}
	spec := labkit.Spec{Objects: objects}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	state := func() labkit.J { return k.Post("/api/system/status", nil).J("autoProvision") }
	was := state()
	k.Say("read before: " + was.String())
	for _, what := range []string{"config", "firmware", "pnp"} {
		if was.G(what, "on").Nil() {
			k.Say("---- " + what + ": not reported, skipped")
			continue
		}
		k.Section(what+" off and back", func() error {
			off := k.Post("/api/system/auto-provision", labkit.M{"what": what, "on": false})
			d := off.Error()
			if d == "" {
				d = "via " + via(off)
			}
			k.Check("the switch took "+what+" off", off.HTTPOK, d)
			now := state()
			k.Check("it reads off", now.G(what, "on").IsFalse(), now.G(what).String())
			if what == "pnp" {
				labkit.Wait(5 * time.Second)
				now = state()
				k.Check("still off 5 s later", now.G(what, "on").IsFalse(), now.G(what).String())
				t, err := k.FetchConfig("running", 60*time.Second)
				k.Check("running configuration has \"no pnp enable\"", err == nil && strings.Contains(t, "no pnp enable"), errText(err))
			}
			on := k.Post("/api/system/auto-provision", labkit.M{"what": what, "on": was.G(what, "on").V})
			d = on.Error()
			if d == "" {
				d = "via " + via(on)
			}
			k.Check("set back to "+onOff(was.G(what, "on").B()), on.HTTPOK, d)
			return nil
		})
	}
	final := k.PutBackChanged(before, spec)
	k.Check("every switch reads as it did before", len(final) == 0, strings.Join(final, " | "))
	k.Say("read after: " + state().String())
	if len(final) == 0 {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return k.Finish("", true, "")
}

// Copying a file off the switch's flash to the app over TFTP: the
// smallest readable file is copied and its bytes counted, then the guards
// (a name not on flash, no name). Nothing changes but a copy row, which is
// removed.
func runFlashCopy(k *labkit.Kit, a Args) int {
	k.RefuseIfAppRunning("it also holds the TFTP port")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	list := k.Post("/api/flash/list", labkit.M{})
	var files []labkit.J
	for _, f := range list.J("files").L() {
		if !f.G("isDir").B() && f.G("size").N() > 0 && !f.G("readable").IsFalse() {
			files = append(files, f)
		}
	}
	d := list.Error()
	if d == "" {
		d = strconv.Itoa(list.J("files").Len()) + " file(s)"
	}
	k.Check("list the flash files through the app", list.HTTPOK && len(files) > 0, d)
	sort.SliceStable(files, func(i, j int) bool { return files[i].G("size").N() < files[j].G("size").N() })
	if len(files) > 0 {
		f := files[0]
		k.Say("  copying " + f.G("name").S() + " (" + f.G("size").S() + " bytes)")
		got := k.Post("/api/opc/fetch-flash", labkit.M{"flashFileName": f.G("name").V})
		n := -1
		if b, err := base64.StdEncoding.DecodeString(got.J("fileBase64").S()); err == nil && got.J("fileBase64").B() {
			n = len(b)
		}
		d := got.Error()
		if d == "" {
			d = strconv.Itoa(n) + " bytes came, " + got.J("bytes").S() + " said"
		}
		k.Check("copy it to the app over TFTP", got.HTTPOK && got.J("ok").IsTrue() && float64(n) == f.G("size").N() && got.J("bytes").Eq(n), d)
	}
	missing := k.Post("/api/opc/fetch-flash", labkit.M{"flashFileName": "sbs-no-such-file-" + strconv.FormatInt(time.Now().UnixMilli(), 10) + ".txt"})
	k.Check("a file that is not on flash is refused", !missing.HTTPOK && missing.Error() != "", detail(missing))
	noName := k.Post("/api/opc/fetch-flash", labkit.M{})
	k.Check("a request without a name is refused with 400", noName.Status == 400, noName.Error())
	return k.Finish("RESTORED OK", true, "Nothing on the switch was changed.")
}
