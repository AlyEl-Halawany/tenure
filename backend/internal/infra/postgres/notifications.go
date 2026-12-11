package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

func (s *Store) EnqueueNotification(ctx context.Context, n *domain.Notification) error {
	payload := n.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal notification payload: %w", err)
	}
	_, err = s.q.Exec(ctx, `
		INSERT INTO notifications (id, user_id, kind, dedupe_key, payload, created_at, next_attempt_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		ON CONFLICT (dedupe_key) DO NOTHING`,
		n.ID, n.UserID, n.Kind, n.DedupeKey, body, n.CreatedAt)
	if err != nil {
		return fmt.Errorf("enqueue notification: %w", err)
	}
	return nil
}

// ClaimDueNotifications returns undelivered notifications that are due, with
// their rows locked for the rest of the transaction.
func (s *Store) ClaimDueNotifications(ctx context.Context, now time.Time, limit int) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.q.Query(ctx, `
		SELECT id, user_id, kind, dedupe_key, payload, created_at, delivered_at,
		       attempts, next_attempt_at, last_error
		  FROM notifications
		 WHERE delivered_at IS NULL AND next_attempt_at <= $1
		 ORDER BY next_attempt_at
		 FOR UPDATE SKIP LOCKED
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim notifications: %w", err)
	}
	defer rows.Close()

	var out []domain.Notification
	for rows.Next() {
		var (
			n       domain.Notification
			payload []byte
			lastErr *string
		)
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.DedupeKey, &payload,
			&n.CreatedAt, &n.DeliveredAt, &n.Attempts, &n.NextAttemptAt, &lastErr); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &n.Payload); err != nil {
				return nil, fmt.Errorf("decode notification payload: %w", err)
			}
		}
		if lastErr != nil {
			n.LastError = *lastErr
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claim notifications: %w", err)
	}
	return out, nil
}

func (s *Store) MarkNotificationDelivered(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := s.q.Exec(ctx, `UPDATE notifications SET delivered_at = $2, last_error = NULL WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("mark notification delivered: %w", err)
	}
	return nil
}

func (s *Store) MarkNotificationFailed(ctx context.Context, id uuid.UUID, attempts int, nextAttemptAt time.Time, reason string) error {
	_, err := s.q.Exec(ctx, `
		UPDATE notifications
		   SET attempts = $2, next_attempt_at = $3, last_error = $4
		 WHERE id = $1`, id, attempts, nextAttemptAt, nullString(reason))
	if err != nil {
		return fmt.Errorf("mark notification failed: %w", err)
	}
	return nil
}

func (s *Store) UpsertDeviceToken(ctx context.Context, d *domain.DeviceToken) error {
	_, err := s.q.Exec(ctx, `
		INSERT INTO device_tokens (id, user_id, token, platform, created_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (token) DO UPDATE
		   SET user_id = EXCLUDED.user_id,
		       platform = EXCLUDED.platform,
		       last_seen_at = EXCLUDED.last_seen_at`,
		d.ID, d.UserID, d.Token, d.Platform, d.CreatedAt)
	if err != nil {
		return fmt.Errorf("upsert device token: %w", err)
	}
	return nil
}

func (s *Store) DeleteDeviceToken(ctx context.Context, userID uuid.UUID, token string) error {
	_, err := s.q.Exec(ctx, `DELETE FROM device_tokens WHERE user_id = $1 AND token = $2`, userID, token)
	if err != nil {
		return fmt.Errorf("delete device token: %w", err)
	}
	return nil
}

func (s *Store) ListDeviceTokens(ctx context.Context, userID uuid.UUID) ([]domain.DeviceToken, error) {
	rows, err := s.q.Query(ctx, `
		SELECT id, user_id, token, platform, created_at, last_seen_at
		  FROM device_tokens WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	defer rows.Close()

	var out []domain.DeviceToken
	for rows.Next() {
		var d domain.DeviceToken
		if err := rows.Scan(&d.ID, &d.UserID, &d.Token, &d.Platform, &d.CreatedAt, &d.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan device token: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	return out, nil
}

func (s *Store) ListNotifications(ctx context.Context, userID uuid.UUID, limit int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.q.Query(ctx, `
		SELECT id, user_id, kind, dedupe_key, payload, created_at, delivered_at,
		       attempts, next_attempt_at, last_error
		  FROM notifications
		 WHERE user_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	var out []domain.Notification
	for rows.Next() {
		var (
			n       domain.Notification
			payload []byte
			lastErr *string
		)
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.DedupeKey, &payload,
			&n.CreatedAt, &n.DeliveredAt, &n.Attempts, &n.NextAttemptAt, &lastErr); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &n.Payload); err != nil {
				return nil, fmt.Errorf("decode notification payload: %w", err)
			}
		}
		if lastErr != nil {
			n.LastError = *lastErr
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	return out, nil
}
