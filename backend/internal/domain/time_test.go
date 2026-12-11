package domain

import (
	"testing"
	"time"
)

func at(hour int) time.Time {
	return time.Date(2026, 6, 1, hour, 0, 0, 0, time.UTC)
}

func TestNewTimeRangeRejectsEmptyAndInverted(t *testing.T) {
	if _, err := NewTimeRange(at(10), at(10)); err == nil {
		t.Fatal("expected an error for a zero-length range")
	}
	if _, err := NewTimeRange(at(11), at(10)); err == nil {
		t.Fatal("expected an error for an inverted range")
	}
}

func TestOverlaps(t *testing.T) {
	cases := []struct {
		name string
		a, b TimeRange
		want bool
	}{
		{"identical", TimeRange{at(10), at(11)}, TimeRange{at(10), at(11)}, true},
		{"contained", TimeRange{at(10), at(12)}, TimeRange{at(10).Add(time.Hour), at(11)}, true},
		{"partial", TimeRange{at(10), at(12)}, TimeRange{at(11), at(13)}, true},
		{"adjacent before", TimeRange{at(9), at(10)}, TimeRange{at(10), at(11)}, false},
		{"adjacent after", TimeRange{at(11), at(12)}, TimeRange{at(10), at(11)}, false},
		{"disjoint", TimeRange{at(8), at(9)}, TimeRange{at(12), at(13)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.Overlaps(tc.b); got != tc.want {
				t.Fatalf("Overlaps = %v, want %v", got, tc.want)
			}
			// Overlap is symmetric; a rule that is not is a bug waiting to
			// happen in one of the two call sites.
			if got := tc.b.Overlaps(tc.a); got != tc.want {
				t.Fatalf("reverse Overlaps = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestContainsUsesHalfOpenBounds(t *testing.T) {
	r := TimeRange{at(10), at(11)}
	if !r.Contains(at(10)) {
		t.Fatal("start is inside a half-open range")
	}
	if r.Contains(at(11)) {
		t.Fatal("end is outside a half-open range")
	}
}
