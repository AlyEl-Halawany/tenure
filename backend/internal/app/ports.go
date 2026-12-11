// Package app holds the use cases. It depends on domain types and on the
// repository interfaces below, never on a database driver or an HTTP router.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

// Transactor runs a function inside a database transaction.
type Transactor interface {
	InTx(ctx context.Context, fn func(ctx context.Context, s Store) error) error
}

// Store is the full set of repositories, bound either to a pool or to a
// transaction.
type Store interface {
	ResourceRepository
	BookingRepository
	WaitlistRepository
	UserRepository
	SessionRepository
	AuditRepository
	NotificationRepository
	DeviceRepository
	JobRepository
}

type ResourceRepository interface {
	CreateResource(ctx context.Context, r *domain.Resource) error
	GetResource(ctx context.Context, id uuid.UUID) (*domain.Resource, error)
	ListResources(ctx context.Context, filter ResourceFilter) ([]domain.Resource, error)
}

type ResourceFilter struct {
	Kind       domain.ResourceKind
	ActiveOnly bool
	Limit      int
}

type BookingRepository interface {
	// CreateBooking inserts a booking. It returns domain.ErrSlotTaken when the
	// database exclusion constraint refuses an overlap. Inside a transaction,
	// an overlap aborts the transaction; use TryCreateBooking when the caller
	// needs to carry on after a refusal.
	CreateBooking(ctx context.Context, b *domain.Booking) error
	// TryCreateBooking inserts a booking and reports whether the slot was
	// free, without aborting the surrounding transaction on a refusal. It is
	// the waitlist promotion path: several candidate entries are attempted in
	// one transaction and only one of them can win.
	TryCreateBooking(ctx context.Context, b *domain.Booking) (bool, error)
	// CountLiveConflicts reports how many pending or confirmed bookings
	// overlap the given window on a resource.
	CountLiveConflicts(ctx context.Context, resourceID uuid.UUID, during domain.TimeRange) (int, error)
	GetBooking(ctx context.Context, id uuid.UUID) (*domain.Booking, error)
	// LockBooking reads a booking and holds a row lock until the surrounding
	// transaction ends.
	LockBooking(ctx context.Context, id uuid.UUID) (*domain.Booking, error)
	UpdateBooking(ctx context.Context, b *domain.Booking) error
	ListBookingsForUser(ctx context.Context, userID uuid.UUID, from time.Time, limit int) ([]domain.Booking, error)
	// ExpireDueHolds marks up to limit pending bookings whose hold has lapsed.
	// Rows are claimed with FOR UPDATE SKIP LOCKED so concurrent workers never
	// process the same hold.
	ExpireDueHolds(ctx context.Context, now time.Time, limit int) ([]domain.Booking, error)
}

type WaitlistRepository interface {
	CreateWaitlistEntry(ctx context.Context, e *domain.WaitlistEntry) error
	GetWaitlistEntry(ctx context.Context, id uuid.UUID) (*domain.WaitlistEntry, error)
	ListWaitlistForUser(ctx context.Context, userID uuid.UUID) ([]domain.WaitlistEntry, error)
	// ClaimWaitingEntries returns up to limit live entries in queue order,
	// locking them for the rest of the transaction.
	ClaimWaitingEntries(ctx context.Context, now time.Time, limit int) ([]domain.WaitlistEntry, error)
	UpdateWaitlistEntry(ctx context.Context, e *domain.WaitlistEntry) error
}

type UserRepository interface {
	CreateUser(ctx context.Context, u *domain.User) error
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error)
}

// SessionRecord is a stored refresh token row.
type SessionRecord struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TokenHash  []byte
	IssuedAt   time.Time
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
}

type SessionRepository interface {
	CreateSession(ctx context.Context, s *SessionRecord) error
	// LockSession reads a session by token hash and holds a row lock.
	LockSession(ctx context.Context, tokenHash []byte) (*SessionRecord, error)
	RevokeSession(ctx context.Context, id uuid.UUID, replacedBy *uuid.UUID, at time.Time) error
}

type AuditRepository interface {
	// AppendAudit extends the hash chain. It must be called inside a
	// transaction; the chain head row is locked until commit.
	AppendAudit(ctx context.Context, e *domain.AuditEvent) error
	ListAuditForSubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]domain.AuditEvent, error)
}

type NotificationRepository interface {
	// EnqueueNotification writes a notification, ignoring a duplicate dedupe
	// key so retries cannot notify twice.
	EnqueueNotification(ctx context.Context, n *domain.Notification) error
	ClaimDueNotifications(ctx context.Context, now time.Time, limit int) ([]domain.Notification, error)
	MarkNotificationDelivered(ctx context.Context, id uuid.UUID, at time.Time) error
	MarkNotificationFailed(ctx context.Context, id uuid.UUID, attempts int, nextAttemptAt time.Time, reason string) error
	// ListNotifications returns the user's recent notifications, newest first.
	// The table is both the delivery outbox and the in-app inbox.
	ListNotifications(ctx context.Context, userID uuid.UUID, limit int) ([]domain.Notification, error)
}

type DeviceRepository interface {
	UpsertDeviceToken(ctx context.Context, d *domain.DeviceToken) error
	DeleteDeviceToken(ctx context.Context, userID uuid.UUID, token string) error
	ListDeviceTokens(ctx context.Context, userID uuid.UUID) ([]domain.DeviceToken, error)
}

// JobRun records one attempt at a named background job for an idempotency key.
type JobRun struct {
	Name       string
	RunKey     string
	Status     string
	Attempts   int
	StartedAt  time.Time
	FinishedAt *time.Time
	LastError  string
}

type JobRepository interface {
	// BeginJobRun inserts a run row for (name, runKey). It reports false when a
	// completed run for that key already exists, which makes the job
	// idempotent.
	BeginJobRun(ctx context.Context, name, runKey string, at time.Time) (bool, error)
	FinishJobRun(ctx context.Context, name, runKey, status string, at time.Time, lastError string) error
	RecordJobAttempt(ctx context.Context, name, runKey string, attempts int, lastError string) error
}
