package worker

import (
	"testing"
	"time"
)

// The job window is the configured interval, not a minute: a five second
// interval has to produce a new key every five seconds or the jobs run once a
// minute whatever the configuration says.
func TestRunKeyFollowsTheInterval(t *testing.T) {
	w := &Worker{cfg: Config{Interval: 5 * time.Second}.withDefaults()}
	base := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

	same := []time.Duration{0, time.Second, 4999 * time.Millisecond}
	for _, offset := range same {
		if got := w.runKey("expire_holds", base.Add(offset)); got != w.runKey("expire_holds", base) {
			t.Fatalf("offset %s produced a different key: %s", offset, got)
		}
	}
	if w.runKey("expire_holds", base.Add(5*time.Second)) == w.runKey("expire_holds", base) {
		t.Fatal("the next window reused the previous key")
	}

	// Jobs do not share keys, so one job claiming its run cannot block another.
	if w.runKey("expire_holds", base) == w.runKey("promote_waitlist", base) {
		t.Fatal("two jobs produced the same key")
	}
}
