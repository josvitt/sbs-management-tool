package reads

import (
	"slices"
	"sort"
	"time"
)

// The Restore Default buttons of the switch's own pages: Telephony OUI,
// iSCSI and SSH User Authentication. docs/SWITCH-NOTES.md, "Restore
// defaults and the port layer", says which object each one uses.

const (
	voiceOuis        = V + ".48.54.12.4.1" // INDEX { the OUI's three bytes }: .2 description, .3 RowStatus
	voiceOuiDefaults = V + ".48.54.12.3.0" // vlanVoiceOUIBasedSetToDefault, an action; reads 2
)

type ouiRow struct{ Index, Description string }

// The OUIs a C1300 comes with, as the switch's own page and .253's table
// list them (4.1.9.92).
var defaultVoiceOuis = []ouiRow{
	{"0.1.227", "Siemens_AG_phone"}, {"0.3.107", "Cisco_phone"}, {"0.9.110", "Avaya"}, {"0.15.226", "H3C_Aolynk"},
	{"0.96.185", "Philips_and_NEC_AG_phone"}, {"0.208.30", "Pingtel_phone"}, {"0.224.117", "Polycom/Veritel_phone"}, {"0.224.187", "3Com_phone"},
}

// How long the switch gets to fill the table after the action.
var voiceOuiWaits = []time.Duration{0, 500 * time.Millisecond, time.Second, time.Second}

func (r *R) voiceOuiRows() ([]ouiRow, error) {
	rows, err := r.WalkColumns(voiceOuis, []int{2, 3})
	if err != nil {
		return nil, err
	}
	var out []ouiRow
	for _, w := range rows {
		out = append(out, ouiRow{w.Key, Text(w.Cols[2])})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out, nil
}

func (r *R) addVoiceOuis(rows []ouiRow) error {
	for _, x := range rows {
		if err := r.SetVarbinds(OCT(voiceOuis+".2."+x.Index, []byte(x.Description)), I(voiceOuis+".3."+x.Index, RowCreateAndGo)); err != nil {
			return err
		}
	}
	return nil
}

func (r *R) clearVoiceOuis() error {
	rows, err := r.voiceOuiRows()
	if err != nil {
		return err
	}
	return r.removeVoiceOuis(rows)
}

func (r *R) removeVoiceOuis(rows []ouiRow) error {
	for _, x := range rows {
		if err := r.SetVarbinds(I(voiceOuis+".3."+x.Index, RowDestroy)); err != nil {
			return err
		}
	}
	return nil
}

// putVoiceOuisBack makes the table hold exactly the rows in want.
func (r *R) putVoiceOuisBack(want []ouiRow) error {
	now, err := r.voiceOuiRows()
	if err != nil {
		return err
	}
	in := func(list []ouiRow) func(ouiRow) bool {
		return func(x ouiRow) bool { return slices.Contains(list, x) }
	}
	if err := r.removeVoiceOuis(slices.DeleteFunc(slices.Clone(now), in(want))); err != nil {
		return err
	}
	return r.addVoiceOuis(slices.DeleteFunc(slices.Clone(want), in(now)))
}

// RestoreVoiceOuis puts the switch's own Telephony OUIs back. The MIB wants
// the table emptied first, then vlanVoiceOUIBasedSetToDefault set to true.
// Where that leaves the table empty, the default rows are made one by one.
// When neither works, the table gets back the rows it had.
func (r *R) RestoreVoiceOuis() (M, error) {
	before, err := r.voiceOuiRows()
	if err != nil {
		return nil, err
	}
	putBack := func(err error) (M, error) {
		msg := "The switch did not put its default Telephony OUIs back. " + err.Error()
		if r.putVoiceOuisBack(before) != nil {
			return nil, Fail(msg + " The list it had could not be put back either; check the Telephony OUI Table.")
		}
		return nil, Fail(msg + " The list is as it was.")
	}
	if err := r.clearVoiceOuis(); err != nil {
		return putBack(err)
	}
	via, refused := "vlanVoiceOUIBasedSetToDefault", L{}
	now := []ouiRow{}
	if err := r.SetVarbinds(I(voiceOuiDefaults, 1)); err != nil {
		refused = append(refused, via+": "+err.Error())
	} else {
		for _, d := range voiceOuiWaits {
			time.Sleep(d)
			if now, err = r.voiceOuiRows(); err != nil {
				return putBack(err)
			}
			if len(now) >= len(defaultVoiceOuis) {
				break
			}
		}
		if len(now) == 0 {
			refused = append(refused, via+": the table stayed empty")
		}
	}
	if len(now) == 0 {
		via = "each default OUI on its own"
		if err := r.addVoiceOuis(defaultVoiceOuis); err != nil {
			return putBack(err)
		}
		if now, err = r.voiceOuiRows(); err != nil {
			return putBack(err)
		}
		if len(now) != len(defaultVoiceOuis) {
			return putBack(Fail("The default OUIs did not all read back."))
		}
	}
	return M{"count": len(now), "via": via, "refused": refused}, nil
}

// The targets iSCSI comes with: TCP 860 and 3260 at any address.
var defaultIscsiFlows = []string{"860.1.1.4.0.0.0.0", "3260.1.1.4.0.0.0.0"}

// RestoreIscsiFlows leaves only the two default targets. CISCOSB-qosappl has
// no object for it, so missing defaults are added first and every other
// target is then removed; a step the switch refuses undoes the ones before.
func (r *R) RestoreIscsiFlows() (M, error) {
	rows, err := r.WalkColumns(iscsiFlows, []int{5})
	if err != nil {
		return nil, err
	}
	have, want := map[string]bool{}, map[string]bool{}
	for _, w := range rows {
		have[w.Key] = true
	}
	type step struct {
		ix  string
		add bool
	}
	var steps []step
	for _, ix := range defaultIscsiFlows {
		want[ix] = true
		if !have[ix] {
			steps = append(steps, step{ix, true})
		}
	}
	for _, w := range rows {
		if !want[w.Key] {
			steps = append(steps, step{w.Key, false})
		}
	}
	set := func(x step) error {
		v := RowDestroy
		if x.add {
			v = RowCreateAndGo
		}
		st := iscsiFlows + ".5." + x.ix
		if err := r.SetVarbinds(I(st, v)); err != nil {
			return err
		}
		if (r.Int(st) != nil) != x.add {
			return Fail("The change did not read back.")
		}
		return nil
	}
	added, removed := 0, 0
	for i, x := range steps {
		if err := set(x); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = set(step{steps[j].ix, !steps[j].add})
			}
			return nil, Fail("The switch did not put its default iSCSI flows back. " + err.Error())
		}
		if x.add {
			added++
		} else {
			removed++
		}
	}
	return M{"added": added, "removed": removed}, nil
}

// RestoreSshClientCredentials gives the SSH client the user name and
// password it comes with, both "anonymous", in one PDU. The MIB has no
// restore object. The password is write only, so the user name is what is
// read back.
func (r *R) RestoreSshClientCredentials() (M, error) {
	def := []byte("anonymous")
	if err := r.SetVarbinds(OCT(sshClient+".1.0", def), OCT(sshClient+".6.0", def)); err != nil {
		return nil, Fail("The switch did not put its default SSH client credentials back. " + err.Error())
	}
	if u := Text(r.valueOf(sshClient + ".1.0")); u != string(def) {
		return nil, Fail("The default user name did not read back.")
	}
	return M{"username": string(def)}, nil
}
