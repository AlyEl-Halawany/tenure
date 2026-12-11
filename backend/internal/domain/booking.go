package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type BookingStatus string

const (
	// StatusPending is a hold: the slot is reserved but the booking is not yet
	// confirmed, and it will be released when HoldExpiresAt passes.
	StatusPending BookingStatus = "pending"
	// StatusConfirmed is a booking the user has committed to.
	StatusConfirmed BookingStatus = "confirmed"
	StatusCancelled BookingStatus = "cancelled"
	StatusExpired   BookingStatus = "expired"
)

// Live reports whether the booking occupies its slot. Only live bookings are
// covered by the database exclusion constraint.
func (s BookingStatus) Live() bool {
	return s == StatusPending || s == StatusConfirmed
}

type Booking struct {
	ID                 uuid.UUID
	ResourceID         uuid.UUID
	UserID             uuid.UUID
	During             TimeRange
	Status             BookingStatus
	HoldExpiresAt      *time.Time
	CreatedAt          time.Time
	ConfirmedAt        *time.Time
	CancelledAt        *time.Time
	CancellationReason string
}

// NewHold creates a pending booking whose slot is held until now+ttl.
func NewHold(resourceID, userID uuid.UUID, during TimeRange, ttl time.Duration, now time.Time) (*Booking, error) {
	if ttl <= 0 {
		return nil, Invalid("hold_ttl", "hold ttl must be positive")
	}
	expires := now.Add(ttl)
	return &Booking{
		ID:            uuid.New(),
		ResourceID:    resourceID,
		UserID:        userID,
		During:        during,
		Status:        StatusPending,
		HoldExpiresAt: &expires,
		CreatedAt:     now,
	}, nil
}

// HoldActive reports whether the hold is still within its expiry window.
func (b *Booking) HoldActive(now time.Time) bool {
	return b.Status == StatusPending && b.HoldExpiresAt != nil && now.Before(*b.HoldExpiresAt)
}

// Confirm turns a live hold into a confirmed booking.
func (b *Booking) Confirm(now time.Time) error {
	if b.Status != StatusPending {
		return fmt.Errorf("%w: cannot confirm a %s booking", ErrIllegalTransition, b.Status)
	}
	if !b.HoldActive(now) {
		return ErrHoldExpired
	}
	b.Status = StatusConfirmed
	b.ConfirmedAt = &now
	b.HoldExpiresAt = nil
	return nil
}

// Cancel releases the slot. A confirmed booking can only be cancelled before
// its cancellation window closes; a pending hold can always be released.
func (b *Booking) Cancel(now time.Time, window time.Duration, reason string) error {
	switch b.Status {
	case StatusPending:
		b.Status = StatusCancelled
		b.HoldExpiresAt = nil
	case StatusConfirmed:
		if !now.Before(b.During.Start.Add(-window)) {
			return ErrCancellationClosed
		}
		b.Status = StatusCancelled
	default:
		return fmt.Errorf("%w: cannot cancel a %s booking", ErrIllegalTransition, b.Status)
	}
	b.CancelledAt = &now
	b.CancellationReason = reason
	return nil
}

// Expire releases a hold that was never confirmed. It is a no-op for any
// booking that is no longer pending, which keeps the expiry worker idempotent.
func (b *Booking) Expire(now time.Time) error {
	if b.Status != StatusPending {
		return nil
	}
	if b.HoldActive(now) {
		return fmt.Errorf("%w: hold expires at %s", ErrIllegalTransition, b.HoldExpiresAt.Format(time.RFC3339))
	}
	b.Status = StatusExpired
	b.HoldExpiresAt = nil
	return nil
}

// CancellableUntil is the last instant at which the booking may be cancelled.
func (b *Booking) CancellableUntil(window time.Duration) time.Time {
	return b.During.Start.Add(-window)
}
