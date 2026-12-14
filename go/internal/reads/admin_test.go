package reads

import (
	"strings"
	"testing"
)

// A time range as .253 made it (the OID survey's feature walk, 12 Dec 2026):
// "absolute start 00:00 1 jan 2030" kept as "01 01 30 00:00", no end.
func TestTimeRangeDecoding(t *testing.T) {
	if got := tbiAbsolute([]byte("01 01 30 00:00")); got != "2030-01-01 00:00" {
		t.Errorf("start %q", got)
	}
	if got := tbiAbsolute([]byte("")); got != "" {
		t.Errorf("no end %q", got)
	}
	if got, ok := tbiAbsoluteText("2027-12-31 23:59"); !ok || got != "12 31 27 23:59" {
		t.Errorf("encode %q %v", got, ok)
	}
	for _, bad := range []string{"1999-01-01 00:00", "2027-13-01 00:00", "2027-01-01", "2027-01-01 24:00"} {
		if _, ok := tbiAbsoluteText(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := weekDaysOf([]int{0x82}); len(got) != 2 || got[0] != "mon" || got[1] != "sun" {
		t.Errorf("days %v", got)
	}
	if got := periodicTime("1 8:05"); got["day"] != "mon" || got["time"] != "08:05" {
		t.Errorf("periodic %v", got)
	}
	if got := periodicTime("0 17:00"); got["day"] != "" || got["time"] != "17:00" {
		t.Errorf("periodic list %v", got)
	}
}

func TestAdminReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadAdmin()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	c := m["console"].(M)
	if c["auto"] != true || c["baud"] != 115200.0 {
		t.Errorf("console %v", c)
	}
	h := m["host"].(M)
	if h["userDefined"] != false || h["defaultName"] == nil || h["name"] != h["defaultName"] {
		t.Errorf("host %v", h)
	}
	if l := m["timeRanges"].(L); len(l) != 0 {
		t.Errorf("time ranges %v", l)
	}
}

func TestAdminWritesSendOnePDUEach(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetConsole(false, 9600); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".104.3.0=2 "+V+".104.4.0=3" {
		t.Errorf("console %q", got)
	}
	if _, err := r.SetConsole(true, nil); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".104.3.0=1" {
		t.Errorf("console auto %q", got)
	}
	if _, err := r.SetConsole(false, 1200); err == nil {
		t.Error("1200 accepted")
	}
	if _, err := r.SetTimeRange(M{"name": "office", "start": "", "end": "2027-06-30 18:00"}, false); err != nil {
		t.Fatal(err)
	}
	ix := "111.102.102.105.99.101"
	if got := sent(sw); len(got) != 1 || got[0] != V+".145.1.1.2."+ix+"=0 "+V+".145.1.1.3."+ix+"=0 "+V+".145.1.1.5."+ix+"=4" {
		t.Errorf("time range %q", got)
	}
	if _, err := r.SetTimeRange(M{"name": "office"}, false); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("a second office: %v", err)
	}
	if _, err := r.AddRecurring(M{"name": "office", "startDay": "mon", "startTime": "08:00", "endDay": "fri", "endTime": "17:00"}); err != nil {
		t.Fatal(err)
	}
	want := V + ".145.2.1.5.6." + ix + ".1.0.7.49.32.48.56.58.48.48.7.53.32.49.55.58.48.48=4"
	if got := sent(sw); len(got) != 1 || got[0] != want {
		t.Errorf("recurring %q, want %q", got, want)
	}
	tr := r.timeRangeNamed("office")
	rec := tr["recurring"].(L)
	if len(rec) != 1 || rec[0].(M)["start"].(M)["day"] != "mon" || rec[0].(M)["end"].(M)["time"] != "17:00" {
		t.Fatalf("read back %v", tr)
	}
	if _, err := r.DeleteRecurring(M{"name": "office", "key": rec[0].(M)["key"]}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteTimeRange("office"); err != nil {
		t.Fatal(err)
	}
	if r.timeRangeNamed("office") != nil {
		t.Error("office is still there")
	}
}
