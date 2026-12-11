// Package clock provides the wall clock the application reads time from.
package clock

import "time"

// Clock reports the current time.
type Clock interface {
	Now() time.Time
}

// System is the real clock.
type System struct{}

func (System) Now() time.Time { return time.Now() }

// Fixed is a clock that returns a constant time. Tests use it to make
// hold-expiry and cancellation-window rules deterministic.
type Fixed struct {
	T time.Time
}

func (f Fixed) Now() time.Time { return f.T }
