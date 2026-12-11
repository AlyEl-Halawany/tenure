package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

// AppendAudit writes one event and advances the chain head. It must run inside
// a transaction: the head row is locked FOR UPDATE, which serialises audit
// writers until the transaction commits. The event hash therefore covers the
// hash of the event that was committed immediately before it.
func (s *Store) AppendAudit(ctx context.Context, e *domain.AuditEvent) error {
	var (
		prevSeq  int64
		prevHash []byte
	)
	if err := s.q.QueryRow(ctx, `SELECT seq, hash FROM audit_head WHERE id = 1 FOR UPDATE`).
		Scan(&prevSeq, &prevHash); err != nil {
		return fmt.Errorf("lock audit head: %w", err)
	}

	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	detailJSON, err := json.Marshal(e.Detail)
	if err != nil {
		return fmt.Errorf("marshal audit detail: %w", err)
	}
	e.OccurredAt = e.OccurredAt.UTC().Truncate(time.Microsecond)
	e.PrevHash = prevHash
	e.Hash = ChainHash(prevHash, ChainFields{
		OccurredAt:  e.OccurredAt,
		ActorKind:   string(e.ActorKind),
		ActorID:     e.ActorID,
		Action:      e.Action,
		SubjectType: e.SubjectType,
		SubjectID:   e.SubjectID,
		DetailJSON:  detailJSON,
	})

	if err := s.q.QueryRow(ctx, `
		INSERT INTO audit_events (occurred_at, actor_kind, actor_id, action,
			subject_type, subject_id, detail, prev_hash, hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING seq`,
		e.OccurredAt, string(e.ActorKind), e.ActorID, e.Action,
		e.SubjectType, e.SubjectID, detailJSON, e.PrevHash, e.Hash,
	).Scan(&e.Seq); err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}

	if _, err := s.q.Exec(ctx, `UPDATE audit_head SET seq = $1, hash = $2 WHERE id = 1`, e.Seq, e.Hash); err != nil {
		return fmt.Errorf("advance audit head: %w", err)
	}
	return nil
}

// ChainFields is the canonical input to a hash. Fields are length-prefixed so
// that no rearrangement of values can produce the same digest.
type ChainFields struct {
	OccurredAt  time.Time
	ActorKind   string
	ActorID     *uuid.UUID
	Action      string
	SubjectType string
	SubjectID   *uuid.UUID
	DetailJSON  []byte
}

// ChainHash computes the next hash in the chain.
func ChainHash(prev []byte, f ChainFields) []byte {
	h := sha256.New()
	writeField := func(b []byte) {
		h.Write([]byte(strconv.Itoa(len(b))))
		h.Write([]byte(":"))
		h.Write(b)
	}
	writeField(prev)
	// PostgreSQL keeps microseconds, so the hash covers the timestamp at that
	// precision. Hashing nanoseconds would make every event fail verification
	// as soon as it was read back from the database.
	writeField([]byte(f.OccurredAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)))
	writeField([]byte(f.ActorKind))
	if f.ActorID != nil {
		writeField([]byte(f.ActorID.String()))
	} else {
		writeField(nil)
	}
	writeField([]byte(f.Action))
	writeField([]byte(f.SubjectType))
	if f.SubjectID != nil {
		writeField([]byte(f.SubjectID.String()))
	} else {
		writeField(nil)
	}
	writeField(f.DetailJSON)
	return h.Sum(nil)
}

func (s *Store) ListAuditForSubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]domain.AuditEvent, error) {
	rows, err := s.q.Query(ctx, `
		SELECT seq, occurred_at, actor_kind, actor_id, action, subject_type,
		       subject_id, detail, prev_hash, hash
		  FROM audit_events
		 WHERE subject_type = $1 AND subject_id = $2
		 ORDER BY seq`, subjectType, subjectID)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()

	var out []domain.AuditEvent
	for rows.Next() {
		var (
			e          domain.AuditEvent
			actorKind  string
			detailJSON []byte
		)
		if err := rows.Scan(&e.Seq, &e.OccurredAt, &actorKind, &e.ActorID, &e.Action,
			&e.SubjectType, &e.SubjectID, &detailJSON, &e.PrevHash, &e.Hash); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		e.ActorKind = domain.ActorKind(actorKind)
		if len(detailJSON) > 0 {
			if err := json.Unmarshal(detailJSON, &e.Detail); err != nil {
				return nil, fmt.Errorf("decode audit detail: %w", err)
			}
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	return out, nil
}
