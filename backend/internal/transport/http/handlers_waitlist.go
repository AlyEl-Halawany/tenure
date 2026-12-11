package http

import (
	"encoding/hex"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
	"github.com/AlyEl-Halawany/tenure/backend/internal/domain"
)

type waitlistDTO struct {
	ID                string  `json:"id"`
	ResourceID        string  `json:"resource_id"`
	StartsAt          string  `json:"starts_at"`
	EndsAt            string  `json:"ends_at"`
	Status            string  `json:"status"`
	CreatedAt         string  `json:"created_at"`
	ExpiresAt         *string `json:"expires_at"`
	PromotedBookingID *string `json:"promoted_booking_id"`
}

func newWaitlistDTO(e domain.WaitlistEntry) waitlistDTO {
	dto := waitlistDTO{
		ID:         e.ID.String(),
		ResourceID: e.ResourceID.String(),
		StartsAt:   e.Desired.Start.Format(time.RFC3339),
		EndsAt:     e.Desired.End.Format(time.RFC3339),
		Status:     string(e.Status),
		CreatedAt:  e.CreatedAt.Format(time.RFC3339),
	}
	if e.ExpiresAt != nil {
		formatted := e.ExpiresAt.Format(time.RFC3339)
		dto.ExpiresAt = &formatted
	}
	if e.PromotedBookingID != nil {
		formatted := e.PromotedBookingID.String()
		dto.PromotedBookingID = &formatted
	}
	return dto
}

func (s *Server) handleJoinWaitlist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ResourceID string `json:"resource_id"`
		StartsAt   string `json:"starts_at"`
		EndsAt     string `json:"ends_at"`
		ExpiresAt  string `json:"expires_at"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	resourceID, during, err := intervalRequest{
		ResourceID: req.ResourceID,
		StartsAt:   req.StartsAt,
		EndsAt:     req.EndsAt,
	}.parse()
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, req.ExpiresAt)
		if err != nil {
			writeDomainError(w, r, domain.Invalid("expires_at", "expires_at must be RFC 3339"))
			return
		}
		expiresAt = &parsed
	}
	userID, _ := UserID(r.Context())
	entry, err := s.services.Waitlist.Join(r.Context(), app.JoinWaitlistCommand{
		UserID:     userID,
		ResourceID: resourceID,
		Desired:    during,
		ExpiresAt:  expiresAt,
	})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newWaitlistDTO(*entry))
}

func (s *Server) handleListWaitlist(w http.ResponseWriter, r *http.Request) {
	userID, _ := UserID(r.Context())
	entries, err := s.services.Waitlist.List(r.Context(), userID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	out := make([]waitlistDTO, 0, len(entries))
	for _, entry := range entries {
		out = append(out, newWaitlistDTO(entry))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

func (s *Server) handleCancelWaitlist(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	userID, _ := UserID(r.Context())
	entry, err := s.services.Waitlist.Cancel(r.Context(), userID, id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newWaitlistDTO(*entry))
}

func parseUUIDParam(r *http.Request, name string) (uuid.UUID, error) {
	raw := r.PathValue(name)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.Invalid(name, name+" must be a UUID")
	}
	return id, nil
}

func hexEncode(b []byte) string { return hex.EncodeToString(b) }
