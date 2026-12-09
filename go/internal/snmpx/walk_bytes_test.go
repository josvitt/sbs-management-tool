package snmpx

import (
	"strconv"
	"testing"
)

// A walk whose rows are each a datagram long stops by bytes, well before
// its row limit.
func TestWalkStopsByBytes(t *testing.T) {
	var rows []Varbind
	size := 0
	big := make([]byte, 60000)
	current := "1.3.6.1.2.1.2.2.1.2"
	for i := 1; i <= maxRows; i++ {
		vb := Varbind{OID: "1.3.6.1.2.1.2.2.1.2." + strconv.Itoa(i), Type: 4, Value: big}
		res, note := take(vb, "1.3.6.1.2.1.2.2.1.2", current, WalkOpts{}, &rows, &size)
		if res == "truncated" {
			if len(rows) >= maxRows || size < maxWalkBytes || note == "" {
				t.Fatalf("stopped at %d rows, %d bytes: %q", len(rows), size, note)
			}
			return
		}
		current = vb.OID
	}
	t.Fatal("the walk was not stopped")
}
