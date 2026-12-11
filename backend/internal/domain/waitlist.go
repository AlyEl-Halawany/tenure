package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type WaitlistStatus string

const (
	WaitlistWaiting   WaitlistStatus = "waiting"
	WaitlistPromoted  WaitlistStatus = "promoted"
	WaitlistExpired   WaitlistStatus = "expired"
	WaitlistCancelled WaitlistStatus = "cancelled"
)

// WaitlistEntry is a standing request for a slot that is currently taken.
// Entries are served in creation order for a given resource.
type WaitlistEntry struct {
	ID                uuid.UUID
	ResourceID        uuid.UUID
	UserID            uuid.UUID
	Desired           TimeRange
	Status            WaitlistStatus
	CreatedAt         time.Time
	ExpiresAt         *time.Time
	PromotedBookingID *uuid.UUID
	PromotedAt        *time.Time
	CancelledAt       *time.Time
}

func NewWaitlistEntry(resourceID, userID uuid.UUID, desired TimeRange, now time.Time, expiresAt *time.Time) (*WaitlistEntry, error) {
	if expiresAt != nil && !expiresAt.After(now) {
		return nil, Invalid("expires_at", "expires_at must be in the future")
	}
	if expiresAt != nil && !expiresAt.After(desired.Start) {
		return nil, Invalid("expires_at", "expires_at must be after the requested start")
	}
	return &WaitlistEntry{
		ID:         uuid.New(),
		ResourceID: resourceID,
		UserID:     userID,
		Desired:    desired,
		Status:     WaitlistWaiting,
		CreatedAt:  now,
		ExpiresAt:  expiresAt,
	}, nil
}

// Claimable reports whether the worker may still act on the entry.
func (e *WaitlistEntry) Claimable(now time.Time) bool {
	if e.Status != WaitlistWaiting {
		return false
	}
	return e.ExpiresAt == nil || e.ExpiresAt.After(now)
}

func (e *WaitlistEntry) Promote(bookingID uuid.UUID, now time.Time) error {
	if e.Status != WaitlistWaiting {
		return fmt.Errorf("%w: cannot promote a %s waitlist entry", ErrIllegalTransition, e.Status)
	}
	e.Status = WaitlistPromoted
	e.PromotedBookingID = &bookingID
	e.PromotedAt = &now
	return nil
}

func (e *WaitlistEntry) Cancel(now time.Time) error {
	if e.Status != WaitlistWaiting {
		return fmt.Errorf("%w: cannot cancel a %s waitlist entry", ErrIllegalTransition, e.Status)
	}
	e.Status = WaitlistCancelled
	e.CancelledAt = &now
	return nil
}

func (e *WaitlistEntry) Expire(now time.Time) error {
	if e.Status != WaitlistWaiting {
		return nil
	}
	e.Status = WaitlistExpired
	return nil
}
