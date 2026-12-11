package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

const waitlistColumns = `id, resource_id, user_id, lower(desired), upper(desired), status,
	created_at, expires_at, promoted_booking_id, promoted_at, cancelled_at`

func (s *Store) CreateWaitlistEntry(ctx context.Context, e *domain.WaitlistEntry) error {
	_, err := s.q.Exec(ctx, `
		INSERT INTO waitlist_entries (id, resource_id, user_id, desired, status, created_at, expires_at)
		VALUES ($1, $2, $3, tstzrange($4, $5, '[)'), $6, $7, $8)`,
		e.ID, e.ResourceID, e.UserID, e.Desired.Start, e.Desired.End,
		string(e.Status), e.CreatedAt, e.ExpiresAt,
	)
	if err != nil {
		switch code := pgErrorCode(err); code {
		case codeUniqueViolation:
			if constraintName(err) == "waitlist_one_live_entry" {
				return domain.ErrDuplicateWaitlistEntry
			}
		case codeCheckViolation:
			return domain.Invalid("desired", "requested window is not acceptable")
		case codeForeignKeyViolation:
			return domain.ErrNotFound
		}
		return fmt.Errorf("insert waitlist entry: %w", err)
	}
	return nil
}

func (s *Store) GetWaitlistEntry(ctx context.Context, id uuid.UUID) (*domain.WaitlistEntry, error) {
	return s.queryWaitlist(ctx, `SELECT `+waitlistColumns+` FROM waitlist_entries WHERE id = $1`, id)
}

func (s *Store) queryWaitlist(ctx context.Context, query string, args ...any) (*domain.WaitlistEntry, error) {
	row := s.q.QueryRow(ctx, query, args...)
	e, err := scanWaitlist(row)
	if err != nil {
		if isNoRows(err) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get waitlist entry: %w", err)
	}
	return e, nil
}

func (s *Store) ListWaitlistForUser(ctx context.Context, userID uuid.UUID) ([]domain.WaitlistEntry, error) {
	rows, err := s.q.Query(ctx, `
		SELECT `+waitlistColumns+`
		  FROM waitlist_entries
		 WHERE user_id = $1
		 ORDER BY created_at DESC
		 LIMIT 200`, userID)
	if err != nil {
		return nil, fmt.Errorf("list waitlist: %w", err)
	}
	defer rows.Close()

	var out []domain.WaitlistEntry
	for rows.Next() {
		e, err := scanWaitlist(rows)
		if err != nil {
			return nil, fmt.Errorf("scan waitlist entry: %w", err)
		}
		out = append(out, *e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list waitlist: %w", err)
	}
	return out, nil
}

// ClaimWaitingEntries returns live entries in queue order with their rows
// locked until the surrounding transaction ends. SKIP LOCKED lets a second
// worker take the next entries instead of blocking behind the first.
func (s *Store) ClaimWaitingEntries(ctx context.Context, now time.Time, limit int) ([]domain.WaitlistEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.q.Query(ctx, `
		SELECT `+waitlistColumns+`
		  FROM waitlist_entries
		 WHERE status = 'waiting'
		   AND (expires_at IS NULL OR expires_at > $1)
		   AND lower(desired) > $1
		 ORDER BY created_at, id
		 FOR UPDATE SKIP LOCKED
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("claim waitlist entries: %w", err)
	}
	defer rows.Close()

	var out []domain.WaitlistEntry
	for rows.Next() {
		e, err := scanWaitlist(rows)
		if err != nil {
			return nil, fmt.Errorf("scan waitlist entry: %w", err)
		}
		out = append(out, *e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claim waitlist entries: %w", err)
	}
	return out, nil
}

func (s *Store) UpdateWaitlistEntry(ctx context.Context, e *domain.WaitlistEntry) error {
	tag, err := s.q.Exec(ctx, `
		UPDATE waitlist_entries
		   SET status = $2,
		       promoted_booking_id = $3,
		       promoted_at = $4,
		       cancelled_at = $5
		 WHERE id = $1`,
		e.ID, string(e.Status), e.PromotedBookingID, e.PromotedAt, e.CancelledAt,
	)
	if err != nil {
		return fmt.Errorf("update waitlist entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanWaitlist(row rowScanner) (*domain.WaitlistEntry, error) {
	var (
		e      domain.WaitlistEntry
		start  time.Time
		end    time.Time
		status string
	)
	err := row.Scan(&e.ID, &e.ResourceID, &e.UserID, &start, &end, &status,
		&e.CreatedAt, &e.ExpiresAt, &e.PromotedBookingID, &e.PromotedAt, &e.CancelledAt)
	if err != nil {
		return nil, err
	}
	e.Desired = domain.TimeRange{Start: start, End: end}
	e.Status = domain.WaitlistStatus(status)
	return &e, nil
}
