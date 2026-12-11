package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type bookingDTO struct {
	ID                 string  `json:"id"`
	ResourceID         string  `json:"resource_id"`
	StartsAt           string  `json:"starts_at"`
	EndsAt             string  `json:"ends_at"`
	Status             string  `json:"status"`
	HoldExpiresAt      *string `json:"hold_expires_at"`
	CreatedAt          string  `json:"created_at"`
	ConfirmedAt        *string `json:"confirmed_at"`
	CancelledAt        *string `json:"cancelled_at"`
	CancellationReason string  `json:"cancellation_reason,omitempty"`
	CancellableUntil   *string `json:"cancellable_until,omitempty"`
}

func newBookingDTO(b domain.Booking, cancellationWindow time.Duration) bookingDTO {
	dto := bookingDTO{
		ID:                 b.ID.String(),
		ResourceID:         b.ResourceID.String(),
		StartsAt:           b.During.Start.Format(time.RFC3339),
		EndsAt:             b.During.End.Format(time.RFC3339),
		Status:             string(b.Status),
		CreatedAt:          b.CreatedAt.Format(time.RFC3339),
		CancellationReason: b.CancellationReason,
	}
	if b.HoldExpiresAt != nil {
		formatted := b.HoldExpiresAt.Format(time.RFC3339)
		dto.HoldExpiresAt = &formatted
	}
	if b.ConfirmedAt != nil {
		formatted := b.ConfirmedAt.Format(time.RFC3339)
		dto.ConfirmedAt = &formatted
	}
	if b.CancelledAt != nil {
		formatted := b.CancelledAt.Format(time.RFC3339)
		dto.CancelledAt = &formatted
	}
	if b.Status == domain.StatusConfirmed {
		formatted := b.CancellableUntil(cancellationWindow).Format(time.RFC3339)
		dto.CancellableUntil = &formatted
	}
	return dto
}

type intervalRequest struct {
	ResourceID string `json:"resource_id"`
	StartsAt   string `json:"starts_at"`
	EndsAt     string `json:"ends_at"`
}

func (req intervalRequest) parse() (uuid.UUID, domain.TimeRange, error) {
	resourceID, err := uuid.Parse(req.ResourceID)
	if err != nil {
		return uuid.Nil, domain.TimeRange{}, domain.Invalid("resource_id", "resource_id must be a UUID")
	}
	start, err := time.Parse(time.RFC3339, req.StartsAt)
	if err != nil {
		return uuid.Nil, domain.TimeRange{}, domain.Invalid("starts_at", "starts_at must be RFC 3339")
	}
	end, err := time.Parse(time.RFC3339, req.EndsAt)
	if err != nil {
		return uuid.Nil, domain.TimeRange{}, domain.Invalid("ends_at", "ends_at must be RFC 3339")
	}
	during, err := domain.NewTimeRange(start, end)
	if err != nil {
		return uuid.Nil, domain.TimeRange{}, err
	}
	return resourceID, during, nil
}

func (s *Server) handleCreateBooking(w http.ResponseWriter, r *http.Request) {
	var req intervalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	resourceID, during, err := req.parse()
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	booking, err := s.services.Bookings.CreateHold(r.Context(), app.CreateHoldCommand{
		UserID:     userID,
		ResourceID: resourceID,
		During:     during,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	window := s.cancellationWindow(r, booking)
	writeJSON(w, http.StatusCreated, newBookingDTO(*booking, window))
}

func (s *Server) handleListBookings(w http.ResponseWriter, r *http.Request) {
	userID, _ := UserID(r.Context())
	var from time.Time
	if raw := r.URL.Query().Get("from"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeDomainError(w, r, domain.Invalid("from", "from must be RFC 3339"))
			return
		}
		from = parsed
	}
	bookings, err := s.services.Bookings.List(r.Context(), userID, from)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	out := make([]bookingDTO, 0, len(bookings))
	for _, booking := range bookings {
		out = append(out, newBookingDTO(booking, s.cancellationWindow(r, &booking)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"bookings": out})
}

func (s *Server) handleGetBooking(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	booking, err := s.services.Bookings.Get(r.Context(), userID, id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newBookingDTO(*booking, s.cancellationWindow(r, booking)))
}

func (s *Server) handleConfirmBooking(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	booking, err := s.services.Bookings.Confirm(r.Context(), userID, id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newBookingDTO(*booking, s.cancellationWindow(r, booking)))
}

func (s *Server) handleCancelBooking(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	// A cancel without a body is allowed; an empty body is not an error here.
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeDomainError(w, r, err)
			return
		}
	}
	userID, _ := UserID(r.Context())
	booking, err := s.services.Bookings.Cancel(r.Context(), userID, id, req.Reason)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newBookingDTO(*booking, s.cancellationWindow(r, booking)))
}

func (s *Server) handleBookingAudit(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	events, err := s.services.Bookings.Audit(r.Context(), userID, id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	type eventDTO struct {
		Seq        int64          `json:"seq"`
		OccurredAt string         `json:"occurred_at"`
		ActorKind  string         `json:"actor_kind"`
		Action     string         `json:"action"`
		Detail     map[string]any `json:"detail"`
		Hash       string         `json:"hash"`
	}
	out := make([]eventDTO, 0, len(events))
	for _, event := range events {
		out = append(out, eventDTO{
			Seq:        event.Seq,
			OccurredAt: event.OccurredAt.Format(time.RFC3339),
			ActorKind:  string(event.ActorKind),
			Action:     event.Action,
			Detail:     event.Detail,
			Hash:       hexEncode(event.Hash),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

// cancellationWindow reads the resource's window for presentation purposes.
// A missing resource cannot happen for a live booking; a zero window is a
// harmless fallback.
func (s *Server) cancellationWindow(r *http.Request, b *domain.Booking) time.Duration {
	resource, err := s.store.GetResource(r.Context(), b.ResourceID)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			s.logger.WarnContext(r.Context(), "load resource for booking", "error", err.Error())
		}
		return 0
	}
	return resource.CancellationWindow
}
