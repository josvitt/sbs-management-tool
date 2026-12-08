package labtests

import (
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The SSH server's algorithm lists: hmac-sha1 dropped from the MAC list and
// ssh-dss from the host key list through the app's route, read back, and
// set back. Then four lists the app refuses must not reach the switch. The
// host keys are never read or regenerated, nothing is saved to startup and
// nothing restarts. An SSH session already open stays up: the lists apply
// to new connections.
func init() {
	register(Test{Name: "ssh-algorithms", Run: runSshAlgorithms})
}

func runSshAlgorithms(k *labkit.Kit, a Args) int {
	algs := reads.SshAlgorithms()
	lists := func() map[string][]string {
		out := map[string][]string{}
		for _, al := range algs {
			h := k.Hex(al.OID)
			if h == "" {
				out[al.Kind] = nil
				continue
			}
			b, _ := hex.DecodeString(h)
			l := []string{}
			for _, n := range b {
				if s, ok := al.Names[int(n)]; ok {
					l = append(l, s)
				} else {
					l = append(l, strconv.Itoa(int(n)))
				}
			}
			out[al.Kind] = l
		}
		return out
	}
	same := func(x, y []string) bool { return x != nil && y != nil && strings.Join(x, ",") == strings.Join(y, ",") }
	var objects []string
	for _, al := range algs {
		objects = append(objects, al.OID)
	}
	spec := labkit.Spec{Objects: objects}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	was := lists()
	for _, al := range algs {
		if was[al.Kind] == nil {
			k.Say(al.Kind + ": not answered")
		} else {
			k.Say(al.Kind + ": " + strings.Join(was[al.Kind], ", "))
		}
	}

	for _, d := range [][2]string{{"mac", "hmac-sha1"}, {"hostkey", "ssh-dss"}} {
		kind, name := d[0], d[1]
		if !contains(was[kind], name) {
			k.Say("---- " + kind + ": " + name + " not offered, skipped")
			continue
		}
		if len(was[kind]) < 2 {
			k.Say("---- " + kind + ": only " + name + " offered, skipped")
			continue
		}
		var want []string
		for _, n := range was[kind] {
			if n != name {
				want = append(want, n)
			}
		}
		k.Section(kind+": drop "+name, func() error {
			r := k.Post("/api/access/ssh-algorithms", labkit.M{"kind": kind, "list": anyList(want)})
			dt := r.Error()
			if dt == "" {
				dt = "via " + via(r)
			}
			k.Check("the switch took it", r.HTTPOK, dt)
			now := lists()[kind]
			k.Check("it reads back without "+name, same(now, want), labkit.JSON(now))
			back := k.Post("/api/access/ssh-algorithms", labkit.M{"kind": kind, "list": anyList(was[kind])})
			after := lists()[kind]
			dt = back.Error()
			if dt == "" {
				dt = labkit.JSON(after)
			}
			k.Check("set back to "+strings.Join(was[kind], ", "), back.HTTPOK && same(after, was[kind]), dt)
			return nil
		})
	}

	k.Section("refused before any SET", func() error {
		for _, c := range []struct {
			label string
			body  labkit.M
		}{
			{"an empty list is refused", labkit.M{"kind": "mac", "list": []any{}}},
			{"an unknown name is refused", labkit.M{"kind": "mac", "list": []any{"hmac-md5"}}},
			{"a name listed twice is refused", labkit.M{"kind": "enc", "list": []any{"aes128-ctr", "aes128-ctr"}}},
			{"an unknown kind is refused", labkit.M{"kind": "nope", "list": []any{"aes128-ctr"}}},
		} {
			r := k.Post("/api/access/ssh-algorithms", c.body)
			k.Check(c.label, !r.HTTPOK, r.Error())
		}
		k.Check("nothing changed", labkit.JSON(lists()) == labkit.JSON(was))
		return nil
	})

	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
