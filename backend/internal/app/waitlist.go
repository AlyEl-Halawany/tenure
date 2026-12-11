package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type WaitlistService struct {
	tx    Transactor
	store Store
	clock Clock
}

type JoinWaitlistCommand struct {
	UserID     uuid.UUID
	ResourceID uuid.UUID
	Desired    domain.TimeRange
	ExpiresAt  *time.Time
}

// Join queues the caller for a slot that is currently taken. Requesting a slot
// that is already free is rejected: the caller should book it directly.
func (s *WaitlistService) Join(ctx context.Context, cmd JoinWaitlistCommand) (*domain.WaitlistEntry, error) {
	now := s.clock.Now().UTC()

	var created *domain.WaitlistEntry
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		resource, err := st.GetResource(ctx, cmd.ResourceID)
		if err != nil {
			return err
		}
		if err := resource.ValidateWindow(cmd.Desired, now); err != nil {
			return err
		}
		conflicts, err := st.CountLiveConflicts(ctx, resource.ID, cmd.Desired)
		if err != nil {
			return err
		}
		if conflicts == 0 {
			return domain.ErrSlotAvailable
		}

		entry, err := domain.NewWaitlistEntry(resource.ID, cmd.UserID, cmd.Desired, now, cmd.ExpiresAt)
		if err != nil {
			return err
		}
		if err := st.CreateWaitlistEntry(ctx, entry); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &cmd.UserID, "waitlist.joined",
			"waitlist_entry", entry.ID, map[string]any{
				"resource_id": resource.ID.String(),
				"desired":     entry.Desired.String(),
			}); err != nil {
			return err
		}
		created = entry
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *WaitlistService) List(ctx context.Context, userID uuid.UUID) ([]domain.WaitlistEntry, error) {
	return s.store.ListWaitlistForUser(ctx, userID)
}

// Cancel withdraws a queued request.
func (s *WaitlistService) Cancel(ctx context.Context, userID, entryID uuid.UUID) (*domain.WaitlistEntry, error) {
	now := s.clock.Now().UTC()

	var cancelled *domain.WaitlistEntry
	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		entry, err := st.GetWaitlistEntry(ctx, entryID)
		if err != nil {
			return err
		}
		if entry.UserID != userID {
			return domain.ErrNotFound
		}
		if err := entry.Cancel(now); err != nil {
			return err
		}
		if err := st.UpdateWaitlistEntry(ctx, entry); err != nil {
			return err
		}
		if err := recordAudit(ctx, st, now, domain.ActorUser, &userID, "waitlist.cancelled",
			"waitlist_entry", entry.ID, nil); err != nil {
			return err
		}
		cancelled = entry
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cancelled, nil
}

var _ = errors.Is
