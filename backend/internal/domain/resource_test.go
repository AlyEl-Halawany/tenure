package domain

import (
	"errors"
	"testing"
	"time"
)

func validResource() Resource {
	return Resource{
		Name:               "Room 1",
		Kind:               KindRoom,
		Capacity:           1,
		HoldTTL:            15 * time.Minute,
		CancellationWindow: time.Hour,
		MaxBooking:         4 * time.Hour,
		Active:             true,
	}
}

func TestResourceValidate(t *testing.T) {
	if err := validResource().Validate(); err != nil {
		t.Fatalf("valid resource rejected: %v", err)
	}

	mutators := map[string]func(*Resource){
		"empty name":      func(r *Resource) { r.Name = "  " },
		"unknown kind":    func(r *Resource) { r.Kind = "spaceship" },
		"zero capacity":   func(r *Resource) { r.Capacity = 0 },
		"zero hold ttl":   func(r *Resource) { r.HoldTTL = 0 },
		"negative window": func(r *Resource) { r.CancellationWindow = -time.Minute },
		"zero max":        func(r *Resource) { r.MaxBooking = 0 },
	}
	for name, mutate := range mutators {
		t.Run(name, func(t *testing.T) {
			r := validResource()
			mutate(&r)
			if err := r.Validate(); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestValidateWindow(t *testing.T) {
	now := at(9)
	r := validResource()

	if err := r.ValidateWindow(TimeRange{at(10), at(11)}, now); err != nil {
		t.Fatalf("valid window rejected: %v", err)
	}
	if err := r.ValidateWindow(TimeRange{at(8), at(9)}, now); err == nil {
		t.Fatal("expected a past window to be rejected")
	}
	if err := r.ValidateWindow(TimeRange{at(10), at(15)}, now); err == nil {
		t.Fatal("expected a window longer than max_booking to be rejected")
	}

	inactive := validResource()
	inactive.Active = false
	if err := inactive.ValidateWindow(TimeRange{at(10), at(11)}, now); !errors.Is(err, ErrResourceInactive) {
		t.Fatalf("err = %v, want ErrResourceInactive", err)
	}
}
