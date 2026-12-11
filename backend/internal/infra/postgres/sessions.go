package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
)

func (s *Store) CreateSession(ctx context.Context, session *app.SessionRecord) error {
	_, err := s.q.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, issued_at, expires_at)
		VALUES ($1, $2, $3, $4, $5)`,
		session.ID, session.UserID, session.TokenHash, session.IssuedAt, session.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

func (s *Store) LockSession(ctx context.Context, tokenHash []byte) (*app.SessionRecord, error) {
	var session app.SessionRecord
	err := s.q.QueryRow(ctx, `
		SELECT id, user_id, token_hash, issued_at, expires_at, revoked_at, replaced_by
		  FROM refresh_tokens
		 WHERE token_hash = $1
		 FOR UPDATE`, tokenHash).
		Scan(&session.ID, &session.UserID, &session.TokenHash, &session.IssuedAt,
			&session.ExpiresAt, &session.RevokedAt, &session.ReplacedBy)
	if err != nil {
		if isNoRows(err) {
			return nil, app.ErrSessionNotFound
		}
		return nil, fmt.Errorf("lock refresh token: %w", err)
	}
	return &session, nil
}

func (s *Store) RevokeSession(ctx context.Context, id uuid.UUID, replacedBy *uuid.UUID, at time.Time) error {
	tag, err := s.q.Exec(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = $2, replaced_by = $3
		 WHERE id = $1 AND revoked_at IS NULL`, id, at, replacedBy)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return app.ErrSessionNotFound
	}
	return nil
}
