package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func entry(t *testing.T, now time.Time, expiresAt *time.Time) *WaitlistEntry {
	t.Helper()
	desired, err := NewTimeRange(at(10), at(11))
	if err != nil {
		t.Fatalf("build range: %v", err)
	}
	e, err := NewWaitlistEntry(uuid.New(), uuid.New(), desired, now, expiresAt)
	if err != nil {
		t.Fatalf("build entry: %v", err)
	}
	return e
}

func TestWaitlistExpiryMustFollowTheRequestedStart(t *testing.T) {
	now := at(8)
	// An entry that expires before the slot it is queuing for even starts can
	// never be served, so it is refused at construction.
	expires := at(10)
	if _, err := NewWaitlistEntry(uuid.New(), uuid.New(),
		TimeRange{at(10), at(11)}, now, &expires); err == nil {
		t.Fatal("expected an error when the entry expires at its own start")
	}
}

func TestClaimableHonoursExpiry(t *testing.T) {
	now := at(8)
	expires := at(10).Add(30 * time.Minute)
	e := entry(t, now, &expires)

	if !e.Claimable(now) {
		t.Fatal("a fresh entry is claimable")
	}
	if e.Claimable(expires) {
		t.Fatal("an entry is not claimable at its expiry instant")
	}
}

func TestPromoteMovesAWaitingEntryOnce(t *testing.T) {
	now := at(8)
	e := entry(t, now, nil)
	bookingID := uuid.New()

	if err := e.Promote(bookingID, now); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if e.Status != WaitlistPromoted || e.PromotedBookingID == nil || *e.PromotedBookingID != bookingID {
		t.Fatalf("entry = %+v, want promoted with the booking id", e)
	}
	if err := e.Promote(uuid.New(), now); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("err = %v, want ErrIllegalTransition", err)
	}
}

func TestCancelAndExpireOnlyTouchWaitingEntries(t *testing.T) {
	now := at(8)
	cancelled := entry(t, now, nil)
	if err := cancelled.Cancel(now); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := cancelled.Expire(now); err != nil {
		t.Fatalf("expire after cancel: %v", err)
	}
	if cancelled.Status != WaitlistCancelled {
		t.Fatalf("status = %s, want cancelled to win over a later expire", cancelled.Status)
	}
}
