package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres/pgtest"
)

func appendEvent(t *testing.T, db *postgres.DB, actor, subject uuid.UUID, action string, at time.Time) {
	t.Helper()
	err := db.InTx(context.Background(), func(ctx context.Context, store app.Store) error {
		return store.AppendAudit(ctx, &domain.AuditEvent{
			OccurredAt:  at,
			ActorKind:   domain.ActorUser,
			ActorID:     &actor,
			Action:      action,
			SubjectType: "booking",
			SubjectID:   &subject,
			Detail:      map[string]any{"action": action},
		})
	})
	if err != nil {
		t.Fatalf("append %s: %v", action, err)
	}
}

// tamper simulates someone with write access to the database. The append-only
// trigger blocks ordinary updates and deletes, so it is dropped out of the way
// first; an attacker with the same access could do the same.
func tamper(t *testing.T, db *postgres.DB, stmt string, args ...any) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.Pool().Exec(ctx, `ALTER TABLE audit_events DISABLE TRIGGER audit_events_no_mutation`); err != nil {
		t.Fatalf("disable trigger: %v", err)
	}
	_, err := db.Pool().Exec(ctx, stmt, args...)
	if _, enableErr := db.Pool().Exec(ctx, `ALTER TABLE audit_events ENABLE TRIGGER audit_events_no_mutation`); enableErr != nil {
		t.Fatalf("enable trigger: %v", enableErr)
	}
	if err != nil {
		t.Fatalf("tamper: %v", err)
	}
}

func TestVerifyAuditChain(t *testing.T) {
	db := pgtest.Setup(t)
	ctx := context.Background()

	subject, actor := uuid.New(), uuid.New()
	base := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

	appendEvent(t, db, actor, subject, "booking.created", base)
	appendEvent(t, db, actor, subject, "booking.confirmed", base.Add(time.Minute))
	appendEvent(t, db, actor, subject, "booking.cancelled", base.Add(2*time.Minute))

	status, err := db.VerifyAuditChain(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !status.Intact() || status.Events != 3 {
		t.Fatalf("expected an intact chain of 3, got %+v", status)
	}

	var original string
	if err := db.Pool().QueryRow(ctx, `SELECT detail::text FROM audit_events WHERE seq = 2`).Scan(&original); err != nil {
		t.Fatalf("read detail: %v", err)
	}

	t.Run("an edited row breaks its own hash", func(t *testing.T) {
		tamper(t, db, `UPDATE audit_events SET detail = '{"action":"booking.created"}'::jsonb WHERE seq = 2`)
		status, err := db.VerifyAuditChain(ctx)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		if status.Intact() || status.BrokenAt != 2 {
			t.Fatalf("expected the chain to break at 2, got %+v", status)
		}
		tamper(t, db, `UPDATE audit_events SET detail = $1::jsonb WHERE seq = 2`, original)
		status, err = db.VerifyAuditChain(ctx)
		if err != nil {
			t.Fatalf("verify after restore: %v", err)
		}
		if !status.Intact() {
			t.Fatalf("expected the restored chain to verify, got %+v", status)
		}
	})

	t.Run("a deleted row breaks the next event", func(t *testing.T) {
		tamper(t, db, `DELETE FROM audit_events WHERE seq = 2`)
		status, err := db.VerifyAuditChain(ctx)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		// The gap is caught before the hash link is: seq 2 is missing, so the
		// next event does not sit where the chain says it should.
		if status.Intact() || status.BrokenAt != 2 {
			t.Fatalf("expected the chain to break at 2, got %+v", status)
		}
		if status.Reason != "sequence jumps to 3" {
			t.Fatalf("unexpected reason: %q", status.Reason)
		}
	})
}

func TestVerifyAuditChainDetectsTruncation(t *testing.T) {
	db := pgtest.Setup(t)
	ctx := context.Background()

	subject, actor := uuid.New(), uuid.New()
	base := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	appendEvent(t, db, actor, subject, "a.one", base)
	appendEvent(t, db, actor, subject, "a.two", base.Add(time.Minute))

	// Dropping the tail row leaves the remaining events self-consistent. Only
	// the head row still remembers the event that went missing.
	tamper(t, db, `DELETE FROM audit_events WHERE seq = 2`)
	status, err := db.VerifyAuditChain(ctx)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if status.Intact() {
		t.Fatalf("expected the missing tail to be detected, got %+v", status)
	}
	if status.Reason != "audit head does not match the last event" {
		t.Fatalf("unexpected reason: %q", status.Reason)
	}
}
