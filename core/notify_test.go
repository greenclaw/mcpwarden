package core

import "testing"

// A running guard notifies once, when a clean server starts to drift; drift already present
// at startup is reported by the SessionStart check instead.
func TestDriftStartedOnlyOnCleanToDrift(t *testing.T) {
	cases := []struct {
		name              string
		hadLock           bool
		prevDiff, nowDiff string
		want              bool
	}{
		{"startup with drift", false, "", "~ tool", false},
		{"clean stays clean", true, "", "", false},
		{"clean turns to drift", true, "", "~ tool", true},
		{"drift stays drift", true, "~ tool", "~ tool x", false},
	}
	for _, c := range cases {
		if got := driftStarted(c.hadLock, c.prevDiff, c.nowDiff); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
