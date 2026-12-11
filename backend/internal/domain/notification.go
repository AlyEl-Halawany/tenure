package domain

import (
	"time"

	"github.com/google/uuid"
)

// Notification kinds carried by the outbox.
const (
	NotificationWaitlistPromoted = "waitlist_promoted"
)

// Notification is an outbox row: something a user should hear about, written
// in the same transaction as the state change that caused it, and delivered
// asynchronously.
type Notification struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Kind          string
	DedupeKey     string
	Payload       map[string]any
	CreatedAt     time.Time
	DeliveredAt   *time.Time
	Attempts      int
	NextAttemptAt time.Time
	LastError     string
}

// DeviceToken is a push registration for one device of one user.
type DeviceToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Token      string
	Platform   string
	CreatedAt  time.Time
	LastSeenAt time.Time
}
