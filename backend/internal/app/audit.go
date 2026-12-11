package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

// recordAudit appends one audit event inside the caller's transaction, so the
// audit trail and the change it describes commit together or not at all.
func recordAudit(
	ctx context.Context,
	s Store,
	now time.Time,
	actorKind domain.ActorKind,
	actorID *uuid.UUID,
	action string,
	subjectType string,
	subjectID uuid.UUID,
	detail map[string]any,
) error {
	event := &domain.AuditEvent{
		OccurredAt:  now,
		ActorKind:   actorKind,
		ActorID:     actorID,
		Action:      action,
		SubjectType: subjectType,
		SubjectID:   &subjectID,
		Detail:      detail,
	}
	return s.AppendAudit(ctx, event)
}
