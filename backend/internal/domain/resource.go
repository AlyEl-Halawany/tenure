package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ResourceKind string

const (
	KindRoom       ResourceKind = "room"
	KindEquipment  ResourceKind = "equipment"
	KindTechnician ResourceKind = "technician"
)

func ParseResourceKind(s string) (ResourceKind, error) {
	switch ResourceKind(s) {
	case KindRoom, KindEquipment, KindTechnician:
		return ResourceKind(s), nil
	default:
		return "", Invalid("kind", fmt.Sprintf("unknown resource kind %q", s))
	}
}

// Resource is something that can be booked in time slots.
type Resource struct {
	ID                 uuid.UUID
	Name               string
	Kind               ResourceKind
	Location           string
	Capacity           int
	HoldTTL            time.Duration
	CancellationWindow time.Duration
	MaxBooking         time.Duration
	Active             bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Validate checks the fields a client supplies when creating a resource.
func (r Resource) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return Invalid("name", "name is required")
	}
	if len(r.Name) > 120 {
		return Invalid("name", "name must be 120 characters or fewer")
	}
	if _, err := ParseResourceKind(string(r.Kind)); err != nil {
		return err
	}
	if r.Capacity < 1 {
		return Invalid("capacity", "capacity must be at least 1")
	}
	if r.HoldTTL <= 0 {
		return Invalid("hold_ttl", "hold_ttl must be positive")
	}
	if r.CancellationWindow < 0 {
		return Invalid("cancellation_window", "cancellation_window must not be negative")
	}
	if r.MaxBooking <= 0 {
		return Invalid("max_booking", "max_booking must be positive")
	}
	return nil
}

// ValidateWindow checks a requested booking window against the resource's
// rules. now is passed in rather than read from the clock so the rule is
// deterministic under test.
func (r Resource) ValidateWindow(during TimeRange, now time.Time) error {
	if !r.Active {
		return ErrResourceInactive
	}
	if during.Start.Before(now) {
		return Invalid("during", "start must not be in the past")
	}
	if during.Duration() > r.MaxBooking {
		return Invalid("during", fmt.Sprintf("duration exceeds the %s maximum for this resource", r.MaxBooking))
	}
	return nil
}
