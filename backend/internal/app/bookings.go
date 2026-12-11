package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type BookingService struct {
	tx    Transactor
	store Store
	clock Clock
}

// CreateHoldCommand asks for a slot. The result is a pending booking that
// lapses unless it is confirmed before the resource's hold TTL.
type CreateHoldCommand struct {
	UserID     uuid.UUID
	ResourceID uuid.UUID
	During     domain.TimeRange
}

// CreateHold reserves a slot for the caller. Two callers racing for the same
// slot both reach the database; the exclusion constraint lets exactly one
// insert commit and the other is reported as ErrSlotTaken.
func (s *BookingService) CreateHold(ctx context.Context, cmd CreateHoldCommand) (*domain.Booking, error) {
	now := s.clock.Now().UTC()

	var created *domain.Booking
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		resource, err := st.GetResource(ctx, cmd.ResourceID)
		if err != nil {
			return err
		}
		if err := resource.ValidateWindow(cmd.During, now); err != nil {
			return err
		}

		hold, err := domain.NewHold(resource.ID, cmd.UserID, cmd.During, resource.HoldTTL, now)
		if err != nil {
			return err
		}
		if err := st.CreateBooking(ctx, hold); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &cmd.UserID, "booking.held",
			"booking", hold.ID, map[string]any{
				"resource_id":     resource.ID.String(),
				"during":          hold.During.String(),
				"hold_expires_at": hold.HoldExpiresAt.Format(time.RFC3339),
			}); err != nil {
			return err
		}
		created = hold
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// Confirm commits a held slot.
func (s *BookingService) Confirm(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	now := s.clock.Now().UTC()

	var confirmed *domain.Booking
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		booking, err := st.LockBooking(ctx, bookingID)
		if err != nil {
			return err
		}
		if booking.UserID != userID {
			return domain.ErrForbidden
		}
		if err := booking.Confirm(now); err != nil {
			return err
		}
		if err := st.UpdateBooking(ctx, booking); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &userID, "booking.confirmed",
			"booking", booking.ID, map[string]any{"during": booking.During.String()}); err != nil {
			return err
		}
		confirmed = booking
		return nil
	})
	if err != nil {
		return nil, err
	}
	return confirmed, nil
}

// Cancel releases a slot. A confirmed booking may only be cancelled before the
// resource's cancellation window closes.
func (s *BookingService) Cancel(ctx context.Context, userID, bookingID uuid.UUID, reason string) (*domain.Booking, error) {
	now := s.clock.Now().UTC()
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		return nil, domain.Invalid("reason", "reason must be 500 characters or fewer")
	}

	var cancelled *domain.Booking
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		booking, err := st.LockBooking(ctx, bookingID)
		if err != nil {
			return err
		}
		if booking.UserID != userID {
			return domain.ErrForbidden
		}
		resource, err := st.GetResource(ctx, booking.ResourceID)
		if err != nil {
			return err
		}
		previous := booking.Status
		if err := booking.Cancel(now, resource.CancellationWindow, reason); err != nil {
			return err
		}
		if err := st.UpdateBooking(ctx, booking); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &userID, "booking.cancelled",
			"booking", booking.ID, map[string]any{
				"during":          booking.During.String(),
				"previous_status": string(previous),
				"reason":          reason,
			}); err != nil {
			return err
		}
		cancelled = booking
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

// List returns the caller's bookings from a point in time onwards.
func (s *BookingService) List(ctx context.Context, userID uuid.UUID, from time.Time) ([]domain.Booking, error) {
	if from.IsZero() {
		from = s.clock.Now().UTC().Add(-24 * time.Hour)
	}
	return s.store.ListBookingsForUser(ctx, userID, from, 200)
}

// Get returns one booking, visible only to its owner.
func (s *BookingService) Get(ctx context.Context, userID, bookingID uuid.UUID) (*domain.Booking, error) {
	booking, err := s.store.GetBooking(ctx, bookingID)
	if err != nil {
		return nil, err
	}
	if booking.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return booking, nil
}

// Audit returns the audit trail for a booking, visible only to its owner.
func (s *BookingService) Audit(ctx context.Context, userID, bookingID uuid.UUID) ([]domain.AuditEvent, error) {
	if _, err := s.Get(ctx, userID, bookingID); err != nil {
		return nil, err
	}
	return s.store.ListAuditForSubject(ctx, "booking", bookingID)
}

var _ = errors.Is
