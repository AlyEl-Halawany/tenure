package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func holdFor(t *testing.T, start, end time.Time, ttl time.Duration, now time.Time) *Booking {
	t.Helper()
	r, err := NewTimeRange(start, end)
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	b, err := NewHold(uuid.New(), uuid.New(), r, ttl, now)
	if err != nil {
		t.Fatalf("build hold: %v", err)
	}
	return b
}

func TestConfirmTurnsAHoldIntoABooking(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)

	if !b.HoldActive(now.Add(14 * time.Minute)) {
		t.Fatal("hold should still be active just before its expiry")
	}
	if b.HoldActive(now.Add(15 * time.Minute)) {
		t.Fatal("hold should be inactive at its expiry instant")
	}

	if err := b.Confirm(now.Add(time.Minute)); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if b.Status != StatusConfirmed {
		t.Fatalf("status = %s, want confirmed", b.Status)
	}
	if b.HoldExpiresAt != nil {
		t.Fatal("a confirmed booking must not carry a hold expiry")
	}
	if b.ConfirmedAt == nil {
		t.Fatal("confirmed_at was not set")
	}
}

func TestConfirmRefusesAnExpiredHold(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)
	if err := b.Confirm(now.Add(16 * time.Minute)); !errors.Is(err, ErrHoldExpired) {
		t.Fatalf("err = %v, want ErrHoldExpired", err)
	}
}

func TestConfirmRefusesANonPendingBooking(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)
	if err := b.Confirm(now.Add(time.Minute)); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if err := b.Confirm(now.Add(2 * time.Minute)); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("err = %v, want ErrIllegalTransition", err)
	}
}

func TestCancelPendingHoldIsAlwaysAllowed(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)
	// Even one minute before the booking starts, releasing a hold is fine: it
	// was never confirmed.
	if err := b.Cancel(at(10).Add(-time.Minute), 2*time.Hour, "no longer needed"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if b.Status != StatusCancelled {
		t.Fatalf("status = %s, want cancelled", b.Status)
	}
	if b.HoldExpiresAt != nil {
		t.Fatal("a cancelled booking must not carry a hold expiry")
	}
	if b.CancellationReason != "no longer needed" {
		t.Fatalf("reason = %q", b.CancellationReason)
	}
}

func TestCancelConfirmedBookingRespectsTheWindow(t *testing.T) {
	now := at(8)
	b := holdFor(t, at(12), at(13), 15*time.Minute, now)
	if err := b.Confirm(now); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	window := 2 * time.Hour
	if err := b.Cancel(at(10).Add(-time.Second), window, "earlier"); err != nil {
		t.Fatalf("cancel outside the window: %v", err)
	}

	second := holdFor(t, at(12), at(13), 15*time.Minute, now)
	if err := second.Confirm(now); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	// At exactly start-window the window has closed: the boundary belongs to
	// the closed side.
	if err := second.Cancel(at(10), window, "too late"); !errors.Is(err, ErrCancellationClosed) {
		t.Fatalf("err = %v, want ErrCancellationClosed", err)
	}
}

func TestCancelRefusesTerminalStates(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)
	if err := b.Cancel(now, time.Hour, ""); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := b.Cancel(now, time.Hour, ""); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("err = %v, want ErrIllegalTransition", err)
	}
}

func TestExpireIsIdempotentAndLeavesLiveHoldsAlone(t *testing.T) {
	now := at(9)
	b := holdFor(t, at(10), at(11), 15*time.Minute, now)

	if err := b.Expire(now.Add(time.Minute)); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("err = %v, want ErrIllegalTransition for a live hold", err)
	}

	if err := b.Expire(now.Add(16 * time.Minute)); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if b.Status != StatusExpired {
		t.Fatalf("status = %s, want expired", b.Status)
	}
	// A second sweep must not fail on the row it already expired.
	if err := b.Expire(now.Add(17 * time.Minute)); err != nil {
		t.Fatalf("second expire: %v", err)
	}
}

func TestLiveStatuses(t *testing.T) {
	for _, status := range []BookingStatus{StatusPending, StatusConfirmed} {
		if !status.Live() {
			t.Fatalf("%s should occupy its slot", status)
		}
	}
	for _, status := range []BookingStatus{StatusCancelled, StatusExpired} {
		if status.Live() {
			t.Fatalf("%s must not occupy its slot", status)
		}
	}
}
