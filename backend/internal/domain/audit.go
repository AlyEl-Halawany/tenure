package domain

import (
	"time"

	"github.com/google/uuid"
)

// ActorKind identifies who caused an audited change.
type ActorKind string

const (
	ActorUser   ActorKind = "user"
	ActorWorker ActorKind = "worker"
	ActorSystem ActorKind = "system"
)

// AuditEvent is one append-only record of a state change. PrevHash and Hash
// form a chain: Hash covers PrevHash, so any edit or deletion breaks every
// subsequent hash.
type AuditEvent struct {
	Seq         int64
	OccurredAt  time.Time
	ActorKind   ActorKind
	ActorID     *uuid.UUID
	Action      string
	SubjectType string
	SubjectID   *uuid.UUID
	Detail      map[string]any
	PrevHash    []byte
	Hash        []byte
}
