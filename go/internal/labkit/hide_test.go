package labkit

import "testing"

// The community never reaches a line, also as JSON writes it (16 Dec 2026:
// a lab log held one inside a route's JSON answer).
func TestHideTakesOutTheCommunityAlsoAsJSONEscapesIt(t *testing.T) {
	k := &Kit{Community: "a&b<c>"}
	for _, line := range []string{`x a&b<c> y`, JSON(map[string]any{"community": "a&b<c>"})} {
		if got := k.Hide(line); got == line || contains(got, "a&b") || contains(got, `a&b`) {
			t.Errorf("Hide(%q) = %q", line, got)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
