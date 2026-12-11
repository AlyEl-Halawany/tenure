package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// AuditChainStatus is the result of walking the audit chain in sequence order.
type AuditChainStatus struct {
	Events   int
	BrokenAt int64
	Reason   string
	Head     []byte
}

// Intact reports whether every event still hashes to its own stored hash and
// still names the hash of the event before it.
func (s AuditChainStatus) Intact() bool { return s.BrokenAt == 0 }

// VerifyAuditChain recomputes every event hash from the stored fields. An
// edited row fails on its own hash; a deleted row fails on the next event's
// prev_hash, and a rewritten tail fails against the head row. Reading the
// table does not prove the chain is honest on its own: the hashes are only
// evidence if the head row and the table agree, which is what this checks.
func (db *DB) VerifyAuditChain(ctx context.Context) (AuditChainStatus, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT seq, occurred_at, actor_kind, actor_id, action, subject_type,
		       subject_id, detail, prev_hash, hash
		  FROM audit_events
		 ORDER BY seq`)
	if err != nil {
		return AuditChainStatus{}, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()

	var (
		status AuditChainStatus
		prev         = make([]byte, 32) // genesis: the all-zero hash the head row starts from
		next   int64 = 1
	)
	for rows.Next() {
		var (
			seq        int64
			occurredAt time.Time
			actorKind  string
			actorID    *uuid.UUID
			action     string
			subject    string
			subjectID  *uuid.UUID
			detail     []byte
			prevHash   []byte
			hash       []byte
		)
		if err := rows.Scan(&seq, &occurredAt, &actorKind, &actorID, &action,
			&subject, &subjectID, &detail, &prevHash, &hash); err != nil {
			return AuditChainStatus{}, fmt.Errorf("scan audit event: %w", err)
		}
		status.Events++
		if seq != next {
			status.BrokenAt = next
			status.Reason = fmt.Sprintf("sequence jumps to %d", seq)
			return status, nil
		}
		next++
		if !bytes.Equal(prevHash, prev) {
			status.BrokenAt = seq
			status.Reason = "prev_hash does not match the preceding event"
			return status, nil
		}
		// jsonb normalises the stored document, so re-marshal it the way the
		// append path did before hashing.
		var detailMap map[string]any
		if len(detail) > 0 {
			if err := json.Unmarshal(detail, &detailMap); err != nil {
				status.BrokenAt = seq
				status.Reason = "detail is not valid JSON"
				return status, nil
			}
		}
		canonical, err := json.Marshal(detailMap)
		if err != nil {
			return AuditChainStatus{}, fmt.Errorf("canonicalise audit detail: %w", err)
		}
		want := ChainHash(prev, ChainFields{
			OccurredAt:  occurredAt,
			ActorKind:   actorKind,
			ActorID:     actorID,
			Action:      action,
			SubjectType: subject,
			SubjectID:   subjectID,
			DetailJSON:  canonical,
		})
		if !bytes.Equal(hash, want) {
			status.BrokenAt = seq
			status.Reason = "stored hash does not cover the stored fields"
			return status, nil
		}
		prev = hash
	}
	if err := rows.Err(); err != nil {
		return AuditChainStatus{}, fmt.Errorf("list audit events: %w", err)
	}

	status.Head = prev
	var headHash []byte
	if err := db.pool.QueryRow(ctx, `SELECT hash FROM audit_head WHERE id = 1`).Scan(&headHash); err != nil {
		return AuditChainStatus{}, fmt.Errorf("read audit head: %w", err)
	}
	if status.Events > 0 && !bytes.Equal(headHash, prev) {
		status.BrokenAt = int64(status.Events)
		status.Reason = "audit head does not match the last event"
	}
	return status, nil
}
