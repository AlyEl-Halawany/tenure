// Package worker runs the background jobs: expiring holds, promoting the
// waitlist, and draining the notification outbox. Each job is idempotent for a
// given time bucket, retries with exponential backoff, and claims work with
// SELECT ... FOR UPDATE SKIP LOCKED so several workers can run at once.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
	"github.com/AlyEl-Halawany/tenure/backend/internal/push"
)

type Config struct {
	// Interval is how often the job loop ticks.
	Interval time.Duration
	// Batch caps how many rows one job claims per run.
	Batch int
	// MaxAttempts is how many times one job run is retried before it is
	// recorded as failed.
	MaxAttempts int
	// BaseBackoff is the delay before the first retry; it doubles per attempt.
	BaseBackoff time.Duration
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = 5 * time.Second
	}
	if c.Batch <= 0 {
		c.Batch = 100
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 3
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 250 * time.Millisecond
	}
	return c
}

type Worker struct {
	tx     app.Transactor
	store  app.Store
	clock  app.Clock
	pusher push.Sender
	log    *slog.Logger
	cfg    Config
}

func New(tx app.Transactor, store app.Store, clock app.Clock, pusher push.Sender, log *slog.Logger, cfg Config) *Worker {
	if log == nil {
		log = slog.Default()
	}
	return &Worker{tx: tx, store: store, clock: clock, pusher: pusher, log: log, cfg: cfg.withDefaults()}
}

// Run ticks until the context is cancelled. It returns nil on a clean stop.
func (w *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()

	w.log.InfoContext(ctx, "worker started", "interval", w.cfg.Interval.String(), "batch", w.cfg.Batch)
	for {
		select {
		case <-ctx.Done():
			w.log.InfoContext(context.WithoutCancel(ctx), "worker stopping")
			return nil
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

// tick runs one pass of every job. A failing job does not stop the others.
func (w *Worker) tick(ctx context.Context) {
	if _, err := w.runJob(ctx, "expire_holds", w.ExpireHolds); err != nil {
		w.log.ErrorContext(ctx, "expire_holds failed", "error", err.Error())
	}
	if _, err := w.runJob(ctx, "promote_waitlist", w.PromoteWaitlist); err != nil {
		w.log.ErrorContext(ctx, "promote_waitlist failed", "error", err.Error())
	}
	if _, err := w.runJob(ctx, "deliver_notifications", w.DeliverNotifications); err != nil {
		w.log.ErrorContext(ctx, "deliver_notifications failed", "error", err.Error())
	}
}

// runJob retries one job with exponential backoff.
func (w *Worker) runJob(ctx context.Context, name string, job func(context.Context) (int, error)) (int, error) {
	var lastErr error
	for attempt := 1; attempt <= w.cfg.MaxAttempts; attempt++ {
		n, err := job(ctx)
		if err == nil {
			if n > 0 {
				w.log.InfoContext(ctx, "job completed", "job", name, "rows", n, "attempt", attempt)
			}
			return n, nil
		}
		lastErr = err
		w.log.WarnContext(ctx, "job attempt failed", "job", name, "attempt", attempt, "error", err.Error())

		delay := w.cfg.BaseBackoff << (attempt - 1)
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(delay):
		}
	}
	return 0, fmt.Errorf("%s failed after %d attempts: %w", name, w.cfg.MaxAttempts, lastErr)
}

// ExpireHolds releases holds whose TTL has passed. The update is guarded by
// status = 'pending', so a hold that was confirmed in the meantime is left
// alone even if this run read it a moment earlier.
func (w *Worker) ExpireHolds(ctx context.Context) (int, error) {
	now := w.clock.Now().UTC()
	runKey := w.runKey("expire_holds", now)

	var expired []domain.Booking
	err := w.tx.InTx(ctx, func(ctx context.Context, st app.Store) error {
		claimed, err := st.BeginJobRun(ctx, "expire_holds", runKey, now)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}
		expired, err = st.ExpireDueHolds(ctx, now, w.cfg.Batch)
		if err != nil {
			return err
		}
		for _, booking := range expired {
			bookingID := booking.ID
			if err := st.AppendAudit(ctx, &domain.AuditEvent{
				OccurredAt:  now,
				ActorKind:   domain.ActorWorker,
				Action:      "booking.expired",
				SubjectType: "booking",
				SubjectID:   &bookingID,
				Detail: map[string]any{
					"resource_id": booking.ResourceID.String(),
					"during":      booking.During.String(),
				},
			}); err != nil {
				return err
			}
		}
		return st.FinishJobRun(ctx, "expire_holds", runKey, "succeeded", now, "")
	})
	if err != nil {
		return 0, err
	}
	return len(expired), nil
}

// PromoteWaitlist offers freed slots to queued users in order. Each attempt to
// place a hold runs in a savepoint, so an entry that loses the race does not
// abort the batch: the next entry in the queue is tried immediately.
func (w *Worker) PromoteWaitlist(ctx context.Context) (int, error) {
	now := w.clock.Now().UTC()
	runKey := w.runKey("promote_waitlist", now)

	promoted := 0
	err := w.tx.InTx(ctx, func(ctx context.Context, st app.Store) error {
		claimed, err := st.BeginJobRun(ctx, "promote_waitlist", runKey, now)
		if err != nil {
			return err
		}
		if !claimed {
			return nil
		}

		entries, err := st.ClaimWaitingEntries(ctx, now, w.cfg.Batch)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			resource, err := st.GetResource(ctx, entry.ResourceID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					entry.Expire(now)
					if err := st.UpdateWaitlistEntry(ctx, &entry); err != nil {
						return err
					}
					continue
				}
				return err
			}
			if !resource.Active {
				entry.Expire(now)
				if err := st.UpdateWaitlistEntry(ctx, &entry); err != nil {
					return err
				}
				continue
			}

			hold, err := domain.NewHold(resource.ID, entry.UserID, entry.Desired, resource.HoldTTL, now)
			if err != nil {
				return err
			}
			won, err := st.TryCreateBooking(ctx, hold)
			if err != nil {
				return err
			}
			if !won {
				// Still taken. Leave the entry queued for the next pass.
				continue
			}

			if err := entry.Promote(hold.ID, now); err != nil {
				return err
			}
			if err := st.UpdateWaitlistEntry(ctx, &entry); err != nil {
				return err
			}

			entryID := entry.ID
			bookingID := hold.ID
			if err := st.AppendAudit(ctx, &domain.AuditEvent{
				OccurredAt:  now,
				ActorKind:   domain.ActorWorker,
				Action:      "waitlist.promoted",
				SubjectType: "waitlist_entry",
				SubjectID:   &entryID,
				Detail: map[string]any{
					"resource_id": resource.ID.String(),
					"booking_id":  bookingID.String(),
					"desired":     entry.Desired.String(),
				},
			}); err != nil {
				return err
			}

			if err := st.EnqueueNotification(ctx, &domain.Notification{
				ID:        newID(),
				UserID:    entry.UserID,
				Kind:      domain.NotificationWaitlistPromoted,
				DedupeKey: "waitlist_promoted:" + entryID.String(),
				Payload: map[string]any{
					"waitlist_entry_id": entryID.String(),
					"booking_id":        bookingID.String(),
					"resource_id":       resource.ID.String(),
					"resource_name":     resource.Name,
					"starts_at":         entry.Desired.Start.Format(time.RFC3339),
					"ends_at":           entry.Desired.End.Format(time.RFC3339),
					"hold_expires_at":   hold.HoldExpiresAt.Format(time.RFC3339),
				},
				CreatedAt: now,
			}); err != nil {
				return err
			}
			promoted++
		}
		return st.FinishJobRun(ctx, "promote_waitlist", runKey, "succeeded", now, "")
	})
	if err != nil {
		return 0, err
	}
	return promoted, nil
}

// DeliverNotifications drains the outbox. Delivery is at-least-once: a crash
// between sending and committing re-sends on the next pass, so clients dedupe
// on the notification id.
func (w *Worker) DeliverNotifications(ctx context.Context) (int, error) {
	now := w.clock.Now().UTC()

	delivered := 0
	err := w.tx.InTx(ctx, func(ctx context.Context, st app.Store) error {
		due, err := st.ClaimDueNotifications(ctx, now, w.cfg.Batch)
		if err != nil {
			return err
		}
		for _, notification := range due {
			tokens, err := st.ListDeviceTokens(ctx, notification.UserID)
			if err != nil {
				return err
			}
			if len(tokens) == 0 {
				// Nothing to push to; the row is still in the user's in-app
				// inbox, so this is delivered as far as the system is concerned.
				if err := st.MarkNotificationDelivered(ctx, notification.ID, now); err != nil {
					return err
				}
				continue
			}

			raw := make([]string, 0, len(tokens))
			for _, t := range tokens {
				raw = append(raw, t.Token)
			}
			msg := push.Message{
				Title: "A slot opened up",
				Body:  notificationBody(notification.Payload),
				Data:  map[string]string{"notification_id": notification.ID.String(), "kind": notification.Kind},
			}
			if err := w.pusher.Send(ctx, raw, msg); err != nil {
				attempts := notification.Attempts + 1
				next := now.Add(w.backoff(attempts))
				if markErr := st.MarkNotificationFailed(ctx, notification.ID, attempts, next, err.Error()); markErr != nil {
					return markErr
				}
				w.log.WarnContext(ctx, "push delivery failed",
					"notification", notification.ID.String(), "attempts", attempts, "error", err.Error())
				continue
			}
			if err := st.MarkNotificationDelivered(ctx, notification.ID, now); err != nil {
				return err
			}
			delivered++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return delivered, nil
}

// runKey names one run of a job for the current tick window. Two workers
// ticking inside the same window agree on the key, so only one of them runs the
// job; the next window gets a new key and the job runs again. The window is the
// configured interval, so the effective cadence matches what the configuration
// says. Bucketing by the minute instead would quietly turn a five second
// interval into a one minute one.
func (w *Worker) runKey(name string, now time.Time) string {
	window := int64(w.cfg.Interval)
	return fmt.Sprintf("%s:%d", name, now.UnixNano()/window)
}

func (w *Worker) backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 6 {
		attempts = 6
	}
	return w.cfg.BaseBackoff << (attempts - 1)
}

func notificationBody(payload map[string]any) string {
	name, _ := payload["resource_name"].(string)
	start, _ := payload["starts_at"].(string)
	if name == "" {
		return "A slot you were waiting for is free. Confirm it before the hold expires."
	}
	if t, err := time.Parse(time.RFC3339, start); err == nil {
		return fmt.Sprintf("%s is free at %s. Confirm before the hold expires.", name, t.Format("Mon 15:04"))
	}
	return fmt.Sprintf("%s is free. Confirm before the hold expires.", name)
}

func newID() uuid.UUID { return uuid.New() }
