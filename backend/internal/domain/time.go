package domain

import (
	"fmt"
	"time"
)

// TimeRange is a half-open interval [Start, End). Half-open bounds let two
// adjacent bookings (10:00-11:00 and 11:00-12:00) share an instant without
// overlapping, which is what a booking calendar expects.
type TimeRange struct {
	Start time.Time
	End   time.Time
}

func NewTimeRange(start, end time.Time) (TimeRange, error) {
	if !end.After(start) {
		return TimeRange{}, Invalid("during", "end must be after start")
	}
	return TimeRange{Start: start, End: end}, nil
}

func (r TimeRange) Duration() time.Duration { return r.End.Sub(r.Start) }

// Overlaps reports whether two half-open ranges share any instant.
func (r TimeRange) Overlaps(o TimeRange) bool {
	return r.Start.Before(o.End) && o.Start.Before(r.End)
}

func (r TimeRange) Contains(t time.Time) bool {
	return !t.Before(r.Start) && t.Before(r.End)
}

func (r TimeRange) String() string {
	return fmt.Sprintf("%s/%s", r.Start.UTC().Format(time.RFC3339), r.End.UTC().Format(time.RFC3339))
}
