package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

const resourceColumns = `id, name, kind, location, capacity, hold_ttl, cancellation_window,
	max_booking, active, created_at, updated_at`

func (s *Store) CreateResource(ctx context.Context, r *domain.Resource) error {
	_, err := s.q.Exec(ctx, `
		INSERT INTO resources (id, name, kind, location, capacity, hold_ttl,
			cancellation_window, max_booking, active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		r.ID, r.Name, string(r.Kind), r.Location, r.Capacity,
		r.HoldTTL, r.CancellationWindow, r.MaxBooking, r.Active, r.CreatedAt, r.UpdatedAt,
	)
	if err != nil {
		if code := pgErrorCode(err); code == codeUniqueViolation && constraintName(err) == "resources_name_key" {
			return domain.Invalid("name", "a resource with that name already exists")
		}
		return fmt.Errorf("insert resource: %w", err)
	}
	return nil
}

func (s *Store) GetResource(ctx context.Context, id uuid.UUID) (*domain.Resource, error) {
	row := s.q.QueryRow(ctx, `SELECT `+resourceColumns+` FROM resources WHERE id = $1`, id)
	r, err := scanResource(row)
	if err != nil {
		if isNoRows(err) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get resource: %w", err)
	}
	return r, nil
}

func (s *Store) ListResources(ctx context.Context, filter app.ResourceFilter) ([]domain.Resource, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := `SELECT ` + resourceColumns + ` FROM resources WHERE true`
	args := []any{}
	if filter.Kind != "" {
		args = append(args, string(filter.Kind))
		query += fmt.Sprintf(" AND kind = $%d", len(args))
	}
	if filter.ActiveOnly {
		query += " AND active"
	}
	args = append(args, limit)
	query += fmt.Sprintf(" ORDER BY name LIMIT $%d", len(args))

	rows, err := s.q.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list resources: %w", err)
	}
	defer rows.Close()

	var out []domain.Resource
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, fmt.Errorf("scan resource: %w", err)
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list resources: %w", err)
	}
	return out, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanResource(row rowScanner) (*domain.Resource, error) {
	var (
		r          domain.Resource
		kind       string
		holdTTL    time.Duration
		cancelWin  time.Duration
		maxBooking time.Duration
	)
	err := row.Scan(&r.ID, &r.Name, &kind, &r.Location, &r.Capacity,
		&holdTTL, &cancelWin, &maxBooking, &r.Active, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	r.Kind = domain.ResourceKind(kind)
	r.HoldTTL = holdTTL
	r.CancellationWindow = cancelWin
	r.MaxBooking = maxBooking
	return &r, nil
}
