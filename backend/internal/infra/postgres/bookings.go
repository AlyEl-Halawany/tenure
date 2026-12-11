package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

const bookingColumns = `id, resource_id, user_id, lower(during), upper(during), status,
	hold_expires_at, created_at, confirmed_at, cancelled_at, cancellation_reason`

// bookingColumnsQualified is the same list with the bookings alias applied. A
// RETURNING clause in an UPDATE ... FROM needs it: the joined table also has an
// id column, and an unqualified reference is ambiguous.
const bookingColumnsQualified = `b.id, b.resource_id, b.user_id, lower(b.during), upper(b.during), b.status,
	b.hold_expires_at, b.created_at, b.confirmed_at, b.cancelled_at, b.cancellation_reason`

func (s *Store) CreateBooking(ctx context.Context, b *domain.Booking) error {
	return insertBooking(ctx, s.q, b)
}

// TryCreateBooking runs the insert inside a savepoint so that a refusal by the
// exclusion constraint rolls back only the attempted insert. The surrounding
// transaction stays usable, which is what lets the promotion worker try
// several waitlist entries in one transaction.
func (s *Store) TryCreateBooking(ctx context.Context, b *domain.Booking) (bool, error) {
	if s.tx == nil {
		return false, fmt.Errorf("TryCreateBooking requires a transaction")
	}
	savepoint, err := s.tx.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin savepoint: %w", err)
	}
	if err := insertBooking(ctx, savepoint, b); err != nil {
		_ = savepoint.Rollback(ctx)
		if errors.Is(err, domain.ErrSlotTaken) {
			return false, nil
		}
		return false, err
	}
	if err := savepoint.Commit(ctx); err != nil {
		return false, fmt.Errorf("release savepoint: %w", err)
	}
	return true, nil
}

func insertBooking(ctx context.Context, q Querier, b *domain.Booking) error {
	_, err := q.Exec(ctx, `
		INSERT INTO bookings (id, resource_id, user_id, during, status, hold_expires_at, created_at)
		VALUES ($1, $2, $3, tstzrange($4, $5, '[)'), $6, $7, $8)`,
		b.ID, b.ResourceID, b.UserID, b.During.Start, b.During.End,
		string(b.Status), b.HoldExpiresAt, b.CreatedAt,
	)
	if err != nil {
		switch code := pgErrorCode(err); code {
		case codeExclusionViolation:
			// The database refused an overlapping slot. This is the invariant
			// working as intended, not a bug to work around.
			return domain.ErrSlotTaken
		case codeCheckViolation:
			return domain.Invalid("during", "booking window is not acceptable")
		}
		return fmt.Errorf("insert booking: %w", err)
	}
	return nil
}

func (s *Store) CountLiveConflicts(ctx context.Context, resourceID uuid.UUID, during domain.TimeRange) (int, error) {
	var count int
	err := s.q.QueryRow(ctx, `
		SELECT count(*)
		  FROM bookings
		 WHERE resource_id = $1
		   AND status IN ('pending', 'confirmed')
		   AND during && tstzrange($2, $3, '[)')`, resourceID, during.Start, during.End).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count live conflicts: %w", err)
	}
	return count, nil
}

func (s *Store) GetBooking(ctx context.Context, id uuid.UUID) (*domain.Booking, error) {
	return s.queryBooking(ctx, `SELECT `+bookingColumns+` FROM bookings WHERE id = $1`, id)
}

func (s *Store) LockBooking(ctx context.Context, id uuid.UUID) (*domain.Booking, error) {
	return s.queryBooking(ctx, `SELECT `+bookingColumns+` FROM bookings WHERE id = $1 FOR UPDATE`, id)
}

func (s *Store) queryBooking(ctx context.Context, query string, args ...any) (*domain.Booking, error) {
	row := s.q.QueryRow(ctx, query, args...)
	b, err := scanBooking(row)
	if err != nil {
		if isNoRows(err) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get booking: %w", err)
	}
	return b, nil
}

func (s *Store) UpdateBooking(ctx context.Context, b *domain.Booking) error {
	tag, err := s.q.Exec(ctx, `
		UPDATE bookings
		   SET status = $2,
		       hold_expires_at = $3,
		       confirmed_at = $4,
		       cancelled_at = $5,
		       cancellation_reason = $6
		 WHERE id = $1`,
		b.ID, string(b.Status), b.HoldExpiresAt, b.ConfirmedAt, b.CancelledAt, nullString(b.CancellationReason),
	)
	if err != nil {
		if code := pgErrorCode(err); code == codeExclusionViolation {
			return domain.ErrSlotTaken
		}
		return fmt.Errorf("update booking: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) ListBookingsForUser(ctx context.Context, userID uuid.UUID, from time.Time, limit int) ([]domain.Booking, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.q.Query(ctx, `
		SELECT `+bookingColumns+`
		  FROM bookings
		 WHERE user_id = $1 AND upper(during) > $2
		 ORDER BY lower(during)
		 LIMIT $3`, userID, from, limit)
	if err != nil {
		return nil, fmt.Errorf("list bookings: %w", err)
	}
	defer rows.Close()

	var out []domain.Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, fmt.Errorf("scan booking: %w", err)
		}
		out = append(out, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list bookings: %w", err)
	}
	return out, nil
}

// ExpireDueHolds claims lapsed holds with FOR UPDATE SKIP LOCKED and expires
// them. Two workers running this concurrently claim disjoint sets of rows;
// neither waits on the other and no hold is processed twice.
func (s *Store) ExpireDueHolds(ctx context.Context, now time.Time, limit int) ([]domain.Booking, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.q.Query(ctx, `
		WITH due AS (
			SELECT id
			  FROM bookings
			 WHERE status = 'pending' AND hold_expires_at <= $1
			 ORDER BY hold_expires_at
			 FOR UPDATE SKIP LOCKED
			 LIMIT $2
		)
		UPDATE bookings b
		   SET status = 'expired', hold_expires_at = NULL
		  FROM due
		 WHERE b.id = due.id
		RETURNING `+bookingColumnsQualified+``, now, limit)
	if err != nil {
		return nil, fmt.Errorf("expire holds: %w", err)
	}
	defer rows.Close()

	var out []domain.Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, fmt.Errorf("scan expired booking: %w", err)
		}
		out = append(out, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("expire holds: %w", err)
	}
	return out, nil
}

func scanBooking(row rowScanner) (*domain.Booking, error) {
	var (
		b      domain.Booking
		start  time.Time
		end    time.Time
		status string
		reason *string
	)
	err := row.Scan(&b.ID, &b.ResourceID, &b.UserID, &start, &end, &status,
		&b.HoldExpiresAt, &b.CreatedAt, &b.ConfirmedAt, &b.CancelledAt, &reason)
	if err != nil {
		return nil, err
	}
	b.During = domain.TimeRange{Start: start, End: end}
	b.Status = domain.BookingStatus(status)
	if reason != nil {
		b.CancellationReason = *reason
	}
	return &b, nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
