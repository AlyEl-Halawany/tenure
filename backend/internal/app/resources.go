package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type ResourceService struct {
	tx    Transactor
	store Store
	clock Clock
}

// CreateResourceCommand carries the fields a client may set when defining a
// bookable resource. Zero durations fall back to the defaults below.
type CreateResourceCommand struct {
	ActorID            uuid.UUID
	Name               string
	Kind               domain.ResourceKind
	Location           string
	Capacity           int
	HoldTTL            time.Duration
	CancellationWindow time.Duration
	MaxBooking         time.Duration
}

// Defaults applied when the client does not specify them.
const (
	DefaultHoldTTL            = 15 * time.Minute
	DefaultCancellationWindow = 2 * time.Hour
	DefaultMaxBooking         = 8 * time.Hour
)

func (s *ResourceService) Create(ctx context.Context, cmd CreateResourceCommand) (*domain.Resource, error) {
	now := s.clock.Now().UTC()
	resource := &domain.Resource{
		ID:                 uuid.New(),
		Name:               strings.TrimSpace(cmd.Name),
		Kind:               cmd.Kind,
		Location:           strings.TrimSpace(cmd.Location),
		Capacity:           cmd.Capacity,
		HoldTTL:            cmd.HoldTTL,
		CancellationWindow: cmd.CancellationWindow,
		MaxBooking:         cmd.MaxBooking,
		Active:             true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if resource.HoldTTL == 0 {
		resource.HoldTTL = DefaultHoldTTL
	}
	if resource.CancellationWindow == 0 {
		resource.CancellationWindow = DefaultCancellationWindow
	}
	if resource.MaxBooking == 0 {
		resource.MaxBooking = DefaultMaxBooking
	}
	if err := resource.Validate(); err != nil {
		return nil, err
	}

	err := s.tx.InTx(ctx, func(ctx context.Context, st Store) error {
		if err := st.CreateResource(ctx, resource); err != nil {
			return err
		}
		return recordAudit(ctx, st, now, domain.ActorUser, &cmd.ActorID, "resource.created",
			"resource", resource.ID, map[string]any{
				"name": resource.Name,
				"kind": string(resource.Kind),
			})
	})
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func (s *ResourceService) Get(ctx context.Context, id uuid.UUID) (*domain.Resource, error) {
	return s.store.GetResource(ctx, id)
}

func (s *ResourceService) List(ctx context.Context, filter ResourceFilter) ([]domain.Resource, error) {
	if filter.Kind != "" {
		if _, err := domain.ParseResourceKind(string(filter.Kind)); err != nil {
			return nil, err
		}
	}
	return s.store.ListResources(ctx, filter)
}
